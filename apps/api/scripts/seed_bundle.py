"""Seed bundle manifest: build, serialize, and verify a bundle tree."""

from __future__ import annotations

import hashlib
import json
import mimetypes
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path, PurePosixPath
from typing import Literal

SCHEMA_VERSION = 1
BUNDLE_ID_RE = r"^[a-z0-9][a-z0-9._-]*$"
VIDEO_SEED_PATH = "db/videos/seed_videos_parroto.sql"


def ielts_source_key(test_id: str) -> str:
    return f"seed_ielts_{test_id}"


@dataclass(frozen=True)
class SeedTarget:
    kind: Literal["seed", "runtime"]
    bucket: str | None = None
    key: str | None = None


@dataclass(frozen=True)
class SeedObject:
    path: str
    sha256: str
    size: int
    content_type: str
    target: SeedTarget


@dataclass(frozen=True)
class SeedImport:
    kind: Literal["toeic", "story", "ielts", "lexicon", "videos"]
    path: str
    slug: str | None = None
    source_key: str | None = None
    status: Literal["complete", "incomplete"] = "complete"


@dataclass(frozen=True)
class SeedManifest:
    schema_version: int
    bundle_id: str
    created_at: str
    git_commit: str
    objects: list[SeedObject] = field(default_factory=list)
    imports: list[SeedImport] = field(default_factory=list)


def sha256_file(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def content_type_for(path: Path) -> str:
    guessed, _ = mimetypes.guess_type(path.name)
    return guessed or "application/octet-stream"


def target_for(relative_path: str) -> SeedTarget:
    parts = PurePosixPath(relative_path).parts
    if not parts:
        raise ValueError("empty bundle path")
    if parts[0] == "stories" and len(parts) >= 4 and parts[2] == "assets":
        return SeedTarget(kind="runtime", bucket="stories", key="/".join(parts[1:]))
    if parts[0] == "lesson-audio" and len(parts) >= 2:
        return SeedTarget(kind="runtime", bucket="lesson-audio", key="/".join(parts[1:]))
    if parts[0] == "ielts" and len(parts) >= 5 and parts[3] in {"audio", "images"}:
        return SeedTarget(kind="runtime", bucket="ielts", key="/".join(parts[1:]))
    if parts[0] == "toeic" and len(parts) >= 5 and parts[3] in {"audio", "images"}:
        return SeedTarget(kind="runtime", bucket="toeic", key="/".join(parts[1:]))
    if parts[0] in {"study4", "db", "published"}:
        return SeedTarget(kind="seed")
    if parts[0] == "stories" and len(parts) == 3 and parts[2] == "story.json":
        return SeedTarget(kind="seed")
    raise ValueError(f"unknown bundle layout: {relative_path}")


def safe_relative(path: str) -> PurePosixPath:
    rel = PurePosixPath(path)
    if rel.is_absolute() or ".." in rel.parts or "\\" in path:
        raise ValueError(f"unsafe bundle path: {path}")
    return rel


def build_manifest(bundle_dir: Path, bundle_id: str, git_commit: str) -> SeedManifest:
    if not bundle_id or not __import__("re").fullmatch(BUNDLE_ID_RE, bundle_id):
        raise ValueError(f"invalid bundle id: {bundle_id}")
    root = bundle_dir.resolve()
    objects: list[SeedObject] = []
    for path in sorted(root.rglob("*")):
        if not path.is_file() or path.name == "manifest.json":
            continue
        rel = path.relative_to(root).as_posix()
        objects.append(
            SeedObject(
                path=rel,
                sha256=sha256_file(path),
                size=path.stat().st_size,
                content_type=content_type_for(path),
                target=target_for(rel),
            )
        )
    imports: list[SeedImport] = []
    for obj in objects:
        parts = PurePosixPath(obj.path).parts
        if parts[:2] == ("study4", "tests"):
            content_path = root / obj.path.replace(
                "database-named/source-manifest.json", "database-named/preview/content.json"
            )
            if obj.path.endswith("database-named/source-manifest.json") and content_path.is_file():
                content = json.loads(content_path.read_text(encoding="utf-8"))
                imports.append(
                    SeedImport(
                        kind="toeic",
                        path=f"study4/tests/{parts[2]}",
                        slug=f"toeic-lr-collection-1-test-{content['testNumber']}",
                        source_key=content["testId"],
                    )
                )
        elif parts[0] == "stories" and obj.path.endswith("/story.json"):
            story = json.loads((root / obj.path).read_text(encoding="utf-8"))
            imports.append(SeedImport(kind="story", path=obj.path, slug=story["slug"]))
        elif obj.path == "db/exams/gt-reading-1.json":
            content = json.loads((root / obj.path).read_text(encoding="utf-8"))
            imports.append(
                SeedImport(kind="ielts", path=obj.path, slug=content["testId"], source_key="seed_gt-reading-1")
            )
        elif obj.path == "db/lexicon/vocabulary.json":
            imports.append(SeedImport(kind="lexicon", path=obj.path))
        elif obj.path == VIDEO_SEED_PATH:
            imports.append(SeedImport(kind="videos", path=obj.path))
        elif obj.path.startswith("db/ielts/") and obj.path.endswith("/content.json"):
            parts = PurePosixPath(obj.path).parts
            if len(parts) != 5:
                raise ValueError(f"invalid IELTS seed path: {obj.path}")
            content = json.loads((root / obj.path).read_text(encoding="utf-8"))
            test_id = content["testId"]
            imports.append(
                SeedImport(
                    kind="ielts",
                    path=obj.path,
                    slug=test_id,
                    source_key=ielts_source_key(test_id),
                )
            )
        elif obj.path.startswith("db/toeic/") and obj.path.endswith("/content.json"):
            parts = PurePosixPath(obj.path).parts
            if len(parts) != 5:
                raise ValueError(f"invalid TOEIC seed path: {obj.path}")
            content = json.loads((root / obj.path).read_text(encoding="utf-8"))
            test_id = content.get("testId")
            if not isinstance(test_id, str) or not test_id:
                raise ValueError(f"TOEIC seed missing testId: {obj.path}")
            imports.append(
                SeedImport(
                    kind="toeic",
                    path=obj.path,
                    slug=parts[3],
                    source_key=test_id,
                )
            )
    return SeedManifest(
        schema_version=SCHEMA_VERSION,
        bundle_id=bundle_id,
        created_at=datetime.now(timezone.utc).isoformat(),
        git_commit=git_commit,
        objects=objects,
        imports=imports,
    )


def to_json(manifest: SeedManifest) -> str:
    return json.dumps(
        {
            "schemaVersion": manifest.schema_version,
            "bundleId": manifest.bundle_id,
            "createdAt": manifest.created_at,
            "gitCommit": manifest.git_commit,
            "objects": [
                {
                    "path": obj.path,
                    "sha256": obj.sha256,
                    "size": obj.size,
                    "contentType": obj.content_type,
                    "target": {
                        "kind": obj.target.kind,
                        "bucket": obj.target.bucket,
                        "key": obj.target.key,
                    },
                }
                for obj in manifest.objects
            ],
            "imports": [
                {
                    "kind": item.kind,
                    "path": item.path,
                    "slug": item.slug,
                    "sourceKey": item.source_key,
                    "status": item.status,
                }
                for item in manifest.imports
            ],
        },
        ensure_ascii=False,
        indent=2,
    )


def from_json(payload: dict) -> SeedManifest:
    return SeedManifest(
        schema_version=payload["schemaVersion"],
        bundle_id=payload["bundleId"],
        created_at=payload["createdAt"],
        git_commit=payload["gitCommit"],
        objects=[
            SeedObject(
                path=item["path"],
                sha256=item["sha256"],
                size=item["size"],
                content_type=item["contentType"],
                target=SeedTarget(**item["target"]),
            )
            for item in payload["objects"]
        ],
        imports=[
            SeedImport(
                kind=item["kind"],
                path=item["path"],
                slug=item.get("slug"),
                source_key=item.get("sourceKey"),
                status=item.get("status", "complete"),
            )
            for item in payload["imports"]
        ],
    )


def write_manifest(manifest: SeedManifest, path: Path) -> None:
    path.write_text(to_json(manifest) + "\n", encoding="utf-8")


def read_manifest(path: Path) -> SeedManifest:
    return from_json(json.loads(path.read_text(encoding="utf-8")))


def verify_manifest(bundle_dir: Path, manifest: SeedManifest) -> None:
    root = bundle_dir.resolve()
    for obj in manifest.objects:
        rel = safe_relative(obj.path)
        path = (root / rel).resolve()
        if not path.is_relative_to(root):
            raise ValueError(f"bundle path escapes root: {obj.path}")
        if not path.is_file():
            raise ValueError(f"missing bundle object: {obj.path}")
        if path.stat().st_size != obj.size:
            raise ValueError(f"size mismatch: {obj.path}")
        if sha256_file(path) != obj.sha256:
            raise ValueError(f"sha256 mismatch: {obj.path}")
        if obj.target.kind == "runtime":
            if not obj.target.bucket or not obj.target.key:
                raise ValueError(f"runtime target missing bucket/key: {obj.path}")
            safe_relative(obj.target.key)
        if target_for(obj.path) != obj.target:
            raise ValueError(f"target mismatch: {obj.path}")
