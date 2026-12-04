"""Download, verify, and apply a seed bundle from the private engflex-seed bucket."""

from __future__ import annotations

import argparse
import hashlib
import json
import subprocess
import sys
import tempfile
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle
import seed_local
from minio.commonconfig import CopySource
from minio.error import S3Error
from toeic_storage import minio_client

API_DIR = Path(__file__).resolve().parents[1]
ROOT = API_DIR.parents[1]

ONLY_ALIASES = {"stories": "story", "story": "stories"}


def normalize_only(only: set[str]) -> set[str]:
    """Expand `--only` aliases so singular/plural story spellings agree.

    Import kinds use singular `"story"` while the runtime bucket is plural
    `"stories"`; accept both spellings and enable both meanings.
    """
    normalized = set(only)
    for value in list(normalized):
        target = ONLY_ALIASES.get(value)
        if target is not None:
            normalized.add(target)
    return normalized


def resolve_bundle(client, bucket: str, ref: str) -> str:
    if ref != "latest":
        if not __import__("re").fullmatch(seed_bundle.BUNDLE_ID_RE, ref):
            raise ValueError(f"invalid bundle ref: {ref}")
        return f"bundles/{ref}/"
    response = client.get_object(bucket, "latest.json")
    try:
        payload = json.loads(response.read())
    finally:
        response.close()
        response.release_conn()
    prefix = payload["bundle"].rstrip("/") + "/"
    if ".." in PurePosixPath(prefix).parts:
        raise ValueError("unsafe latest pointer")
    return prefix


def download_bundle(client, bucket: str, prefix: str, dest: Path) -> seed_bundle.SeedManifest:
    for obj in client.list_objects(bucket, prefix=prefix, recursive=True):
        relative = obj.object_name.removeprefix(prefix)
        if not relative:
            continue
        seed_bundle.safe_relative(relative)
        target = dest / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        client.fget_object(bucket, obj.object_name, str(target))
    manifest = seed_bundle.read_manifest(dest / "manifest.json")
    seed_bundle.verify_manifest(dest, manifest)
    return manifest


def copy_runtime_objects(client, bucket: str, prefix: str, manifest, apply: bool, buckets: set[str]) -> int:
    copied = 0
    for obj in manifest.objects:
        if obj.target.kind != "runtime" or obj.target.bucket not in buckets:
            continue
        source_key = prefix + obj.path
        if not apply:
            print(f"would copy {bucket}/{source_key} -> {obj.target.bucket}/{obj.target.key}")
            continue
        try:
            existing = client.stat_object(obj.target.bucket, obj.target.key)
        except S3Error as error:
            if error.code != "NoSuchKey":
                raise
            existing = None
        if existing is not None and existing.size == obj.size:
            response = client.get_object(obj.target.bucket, obj.target.key)
            try:
                if hashlib.sha256(response.read()).hexdigest() == obj.sha256:
                    continue
            finally:
                response.close()
                response.release_conn()
        client.copy_object(
            obj.target.bucket,
            obj.target.key,
            CopySource(bucket, source_key),
        )
        copied += 1
    return copied


def plan(conn, manifest, only: set[str], allow_incomplete: bool) -> dict:
    only = normalize_only(only)
    result = {"toeic": [], "stories": [], "ielts": [], "lesson_audio": 0}
    for item in manifest.imports:
        if item.kind not in only:
            continue
        if item.kind == "toeic":
            if item.status == "incomplete" and not allow_incomplete:
                print(f"skip incomplete {item.path}")
                continue
            existing = conn.execute(
                "SELECT 1 FROM exam_tests WHERE source_key=%s OR slug=%s",
                (item.source_key, item.slug),
            ).fetchone()
            if existing is None:
                result["toeic"].append(item)
        elif item.kind == "story":
            result["stories"].append(item)
        elif item.kind == "ielts":
            result["ielts"].append(item)
    if "lesson-audio" in only:
        result["lesson_audio"] = sum(
            1 for obj in manifest.objects
            if obj.target.kind == "runtime" and obj.target.bucket == "lesson-audio"
        )
    return result


def run_toeic(bundle_dir: Path, items, apply: bool) -> None:
    test_ids = [Path(item.path).name for item in items]
    if not test_ids:
        return
    command = [
        sys.executable,
        str(API_DIR / "scripts/import_study4_previews.py"),
        "--crawl-root", str(bundle_dir),
        "--output-root", str(bundle_dir / "_toeic-output"),
        "--test-ids", *test_ids,
        "--allow-unreviewed",
    ]
    if apply:
        command.append("--apply")
    subprocess.run(command, cwd=API_DIR, check=True)


def run_stories(conn, bundle_dir: Path, items, apply: bool) -> None:
    for item in items:
        seed_local.seed_story_from_published(conn, bundle_dir / item.path, apply)


def run_ielts(conn, bundle_dir: Path, items, apply: bool) -> None:
    for item in items:
        seed_local.seed_ielts(conn, apply, seed_path=bundle_dir / item.path)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", default="latest")
    parser.add_argument("--bucket", default="engflex-seed")
    parser.add_argument("--source", choices=("minio", "local"), default="minio")
    parser.add_argument("--local-path", type=Path)
    parser.add_argument("--only", default="toeic,stories,ielts,lesson-audio")
    parser.add_argument("--allow-incomplete", action="store_true")
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if args.apply == args.dry_run:
        parser.error("choose exactly one of --dry-run or --apply")
    if args.source == "local" and args.apply:
        parser.error("--source local is dry-run only; use --source minio to apply")
    only = normalize_only(set(args.only.split(",")))
    seed_local.load_env()
    conn = seed_local.connect()
    try:
        with tempfile.TemporaryDirectory(prefix="engflex-seed-") as directory:
            bundle_dir = Path(directory)
            if args.source == "local":
                if args.local_path is None:
                    parser.error("--local-path is required with --source local")
                bundle_dir = args.local_path
                manifest = seed_bundle.read_manifest(bundle_dir / "manifest.json")
                seed_bundle.verify_manifest(bundle_dir, manifest)
                client = None
                prefix = ""
            else:
                client = minio_client()
                prefix = resolve_bundle(client, args.bucket, args.bundle)
                manifest = download_bundle(client, args.bucket, prefix, bundle_dir)
            planned = plan(conn, manifest, only, args.allow_incomplete)
            print(json.dumps({k: len(v) if isinstance(v, list) else v for k, v in planned.items()}, indent=2))
            if args.apply:
                runtime_buckets = {b for b in ("lesson-audio", "stories") if b in only}
                if client is not None and runtime_buckets:
                    copy_runtime_objects(
                        client, args.bucket, prefix, manifest, apply=True, buckets=runtime_buckets
                    )
                run_toeic(bundle_dir, planned["toeic"], apply=True)
                run_stories(conn, bundle_dir, planned["stories"], apply=True)
                run_ielts(conn, bundle_dir, planned["ielts"], apply=True)
    finally:
        conn.close()


if __name__ == "__main__":
    main()
