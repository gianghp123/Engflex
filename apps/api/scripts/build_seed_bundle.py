"""Build a seed bundle tree from local sources and the runtime MinIO buckets."""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import shutil
import sys
import zipfile
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle
import seed_lexicon
from seed_local import package_missing_assets, published_story_rows
from toeic_storage import minio_client

ROOT = Path(__file__).resolve().parents[3]
API_DIR = ROOT / "apps/api"
CRAWL_ROOT = ROOT / "docs/crawl"
VIDEO_SEED = ROOT / "seed_videos_parroto.sql"
IELTS_ARCHIVE = ROOT / "ielts.zip"
TOEIC_ARCHIVE = ROOT / "toeic.zip"
STORIES_ARCHIVE = ROOT / "stories.zip"
ARCHIVE_SLUG_RE = re.compile(r"[a-z0-9]+(?:-[a-z0-9]+)*")
IELTS_CATEGORY_SUBTYPES = {
    "ielts-academic": "academic",
    "ielts-general": "general_training",
}
TOEIC_IDS = ("6853", "6854", "6855", "6856", "6857", "6859", "6860")
LEXICON_PATH = "db/lexicon/vocabulary.json"


def copy_file(source: Path, destination: Path) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(source, destination)


def copy_stories_archive(output: Path, source: Path = STORIES_ARCHIVE) -> list[seed_bundle.SeedImport]:
    if not source.is_file():
        print(f"skip stories: missing {source}")
        return []
    entries: dict[str, bytes] = {}
    with zipfile.ZipFile(source) as archive:
        for info in archive.infolist():
            if info.is_dir():
                continue
            name = info.filename
            rel = PurePosixPath(name)
            if rel.is_absolute() or ".." in rel.parts or "\\" in name:
                raise ValueError(f"unsafe story archive path: {name}")
            parts = rel.parts
            if (
                len(parts) < 3
                or parts[0] != "stories"
                or not ARCHIVE_SLUG_RE.fullmatch(parts[1])
            ):
                raise ValueError(f"unexpected story archive entry: {name}")
            if not (
                (len(parts) == 3 and parts[2] == "story.json")
                or (len(parts) >= 4 and parts[2] == "assets")
            ):
                raise ValueError(f"unexpected story archive entry: {name}")
            entries[rel.as_posix()] = archive.read(info)

    stories = {
        PurePosixPath(path).parts[1]
        for path in entries
        if path.endswith("/story.json")
    }
    assets_by_slug = {
        PurePosixPath(path).parts[1]
        for path in entries
        if len(PurePosixPath(path).parts) >= 4
        and PurePosixPath(path).parts[2] == "assets"
    }
    orphan_assets = assets_by_slug - stories
    if orphan_assets:
        raise ValueError(
            f"story assets without story.json: {', '.join(sorted(orphan_assets))}"
        )

    imports: list[seed_bundle.SeedImport] = []
    for story_path in sorted(path for path in entries if path.endswith("/story.json")):
        slug = PurePosixPath(story_path).parts[1]
        payload = json.loads(entries[story_path])
        story, _sentences = published_story_rows(payload)
        if story["slug"] != slug:
            raise ValueError(
                f"story slug mismatch: {story_path} has {story['slug']!r}"
            )
        prefix = f"stories/{slug}/assets/"
        assets = {path.removeprefix(prefix) for path in entries if path.startswith(prefix)}

        def require_asset(url, label: str) -> None:
            if url is None:
                return
            media_prefix = f"/api/media/stories/{slug}/assets/"
            if not isinstance(url, str) or not url.startswith(media_prefix):
                raise ValueError(
                    f"unexpected {label} URL in {story_path}: {url!r}"
                )
            name = url.removeprefix(media_prefix)
            if (
                not name
                or "/" in name
                or "\\" in name
                or name in {".", ".."}
                or name not in assets
            ):
                raise ValueError(f"missing {label} asset in {story_path}: {url!r}")

        require_asset(payload.get("audioUrl"), "audio")
        require_asset(payload.get("thumbnailUrl"), "thumbnail")
        for index, sentence in enumerate(payload.get("sentences", []), start=1):
            require_asset(sentence.get("imageUrl"), f"sentence {index} image")
        imports.append(
            seed_bundle.SeedImport(kind="story", path=story_path, slug=slug)
        )

    for relative, data in sorted(entries.items()):
        destination = output / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(data)
    print(f"stories: copied {len(imports)} stories from {source.name}")
    return imports


def copy_toeic_packages(output: Path, crawl_root: Path, ids: list[str], allow_incomplete: bool) -> list[seed_bundle.SeedImport]:
    records: list[seed_bundle.SeedImport] = []
    for test_id in ids:
        try:
            record = copy_toeic_package(output, crawl_root, test_id, allow_incomplete)
        except (OSError, ValueError, KeyError) as error:
            print(f"skip {test_id}: broken package ({error})")
            continue
        if record is not None:
            records.append(record)
    return records


def copy_toeic_package(output: Path, crawl_root: Path, test_id: str, allow_incomplete: bool) -> seed_bundle.SeedImport | None:
    source = crawl_root / "study4/tests" / test_id
    manifest_path = source / "database-named/source-manifest.json"
    if not manifest_path.is_file():
        print(f"skip {test_id}: no source-manifest.json")
        return None
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    missing = package_missing_assets(source)
    if missing and not allow_incomplete:
        print(f"skip {test_id}: missing {len(missing)} asset(s)")
        return None
    destination = output / "study4/tests" / test_id
    copy_file(manifest_path, destination / "database-named/source-manifest.json")
    for path in (source / "database-named").rglob("*"):
        if path.is_file() and path != manifest_path:
            copy_file(path, destination / "database-named" / path.relative_to(source / "database-named"))
    run_id = manifest["runId"]
    for name in ("export.json", "audio-alignment.json"):
        copy_file(source / "runs" / run_id / name, destination / "runs" / run_id / name)
    for path in (source / "media").rglob("*"):
        if path.is_file():
            copy_file(path, destination / "media" / path.relative_to(source / "media"))
    content = json.loads((source / "database-named/preview/content.json").read_text(encoding="utf-8"))
    return seed_bundle.SeedImport(
        kind="toeic",
        path=f"study4/tests/{test_id}",
        slug=f"toeic-lr-collection-1-test-{content['testNumber']}",
        source_key=content["testId"],
        status="incomplete" if missing else "complete",
    )


def copy_lesson_audio(output: Path, client) -> int:
    count = 0
    for obj in client.list_objects("lesson-audio", recursive=True):
        relative = obj.object_name
        if ".." in Path(relative).parts:
            raise ValueError(f"unsafe lesson key: {relative}")
        target = output / "lesson-audio" / relative
        client.fget_object("lesson-audio", obj.object_name, str(target))
        count += 1
    return count


def copy_ielts(output: Path) -> seed_bundle.SeedImport:
    source = API_DIR / "data/exams/gt-reading-1.json"
    copy_file(source, output / "db/exams/gt-reading-1.json")
    content = json.loads(source.read_text(encoding="utf-8"))
    return seed_bundle.SeedImport(kind="ielts", path="db/exams/gt-reading-1.json", slug=content["testId"], source_key="seed_gt-reading-1")


def copy_ielts_archive(output: Path, source: Path = IELTS_ARCHIVE) -> list[seed_bundle.SeedImport]:
    if not source.is_file():
        print(f"skip ielts: missing {source}")
        return []
    contents: dict[tuple[str, str], tuple[bytes, dict]] = {}
    media: dict[str, tuple[bytes, str]] = {}
    with zipfile.ZipFile(source) as archive:
        for info in archive.infolist():
            if info.is_dir():
                continue
            name = info.filename
            rel = PurePosixPath(name)
            if rel.is_absolute() or ".." in rel.parts or "\\" in name:
                raise ValueError(f"unsafe IELTS archive path: {name}")
            parts = rel.parts
            if len(parts) < 2 or parts[0] != "ielts":
                raise ValueError(f"unexpected IELTS archive entry: {name}")
            if len(parts) == 4 and parts[3] == "content.json":
                category, slug = parts[1], parts[2]
                if category not in IELTS_CATEGORY_SUBTYPES:
                    raise ValueError(f"unknown IELTS category: {category}")
                raw = archive.read(info)
                payload = json.loads(raw)
                if payload.get("testId") != slug:
                    raise ValueError(f"IELTS test id mismatch: {name}")
                if payload.get("subType") != IELTS_CATEGORY_SUBTYPES[category]:
                    raise ValueError(f"IELTS category/subtype mismatch: {name}")
                contents[(category, slug)] = (raw, payload)
            elif len(parts) == 5 and parts[3] in {"audio", "images"}:
                data = archive.read(info)
                media[rel.as_posix()] = (data, hashlib.sha256(data).hexdigest())
            else:
                raise ValueError(f"unexpected IELTS archive entry: {name}")

    imports: list[seed_bundle.SeedImport] = []
    for (category, slug), (raw, payload) in sorted(contents.items()):
        for asset in payload.get("assets", []):
            source_id = asset.get("sourceId")
            if not isinstance(source_id, str) or source_id not in media:
                raise ValueError(f"missing IELTS asset {source_id!r} for {slug}")
            expected = asset.get("sha256")
            if expected and media[source_id][1] != expected:
                raise ValueError(f"IELTS asset hash mismatch: {source_id}")
        seed_path = PurePosixPath("db/ielts") / category / slug / "content.json"
        destination = output / seed_path
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(raw)
        test_id = payload["testId"]
        imports.append(
            seed_bundle.SeedImport(
                kind="ielts",
                path=seed_path.as_posix(),
                slug=test_id,
                source_key=seed_bundle.ielts_source_key(test_id),
            )
        )
    for relative, (data, _digest) in sorted(media.items()):
        destination = output / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(data)
    print(f"ielts: copied {len(imports)} tests, {len(media)} media files from {source.name}")
    return imports


def copy_toeic_archive(output: Path, source: Path = TOEIC_ARCHIVE) -> list[seed_bundle.SeedImport]:
    if not source.is_file():
        print(f"skip toeic: missing {source}")
        return []
    contents: dict[tuple[str, str], tuple[bytes, dict]] = {}
    media: dict[str, tuple[bytes, str]] = {}
    with zipfile.ZipFile(source) as archive:
        for info in archive.infolist():
            if info.is_dir():
                continue
            name = info.filename
            rel = PurePosixPath(name)
            if rel.is_absolute() or ".." in rel.parts or "\\" in name:
                raise ValueError(f"unsafe TOEIC archive path: {name}")
            parts = rel.parts
            if len(parts) < 2 or parts[0] != "toeic":
                raise ValueError(f"unexpected TOEIC archive entry: {name}")
            if len(parts) == 4 and parts[3] == "content.json":
                category, slug = parts[1], parts[2]
                if not ARCHIVE_SLUG_RE.fullmatch(category) or not ARCHIVE_SLUG_RE.fullmatch(slug):
                    raise ValueError(f"invalid TOEIC category/test slug: {name}")
                raw = archive.read(info)
                payload = json.loads(raw)
                test_id = payload.get("testId") if isinstance(payload, dict) else None
                if not isinstance(test_id, str) or not test_id:
                    raise ValueError(f"TOEIC content missing testId: {name}")
                contents[(category, slug)] = (raw, payload)
            elif len(parts) == 5 and parts[3] in {"audio", "images"}:
                data = archive.read(info)
                media[rel.as_posix()] = (data, hashlib.sha256(data).hexdigest())
            else:
                raise ValueError(f"unexpected TOEIC archive entry: {name}")

    imports: list[seed_bundle.SeedImport] = []
    for (category, slug), (raw, payload) in sorted(contents.items()):
        for asset in payload.get("assets", []):
            source_id = asset.get("sourceId")
            if not isinstance(source_id, str) or source_id not in media:
                raise ValueError(f"missing TOEIC asset {source_id!r} for {slug}")
            expected = asset.get("sha256")
            if expected and media[source_id][1] != expected.lower():
                raise ValueError(f"TOEIC asset hash mismatch: {source_id}")
        audio_id = payload.get("audioAssetId")
        if not isinstance(audio_id, str) or audio_id not in media:
            raise ValueError(f"missing TOEIC audio {audio_id!r} for {slug}")
        seed_path = PurePosixPath("db/toeic") / category / slug / "content.json"
        destination = output / seed_path
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(raw)
        imports.append(
            seed_bundle.SeedImport(
                kind="toeic",
                path=seed_path.as_posix(),
                slug=slug,
                source_key=payload["testId"],
            )
        )
    for relative, (data, _digest) in sorted(media.items()):
        destination = output / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(data)
    print(f"toeic: copied {len(imports)} tests, {len(media)} media files from {source.name}")
    return imports


def copy_video_seed(output: Path, source: Path = VIDEO_SEED) -> seed_bundle.SeedImport | None:
    if not source.is_file():
        print(f"skip videos: missing {source}")
        return None
    destination = output / seed_bundle.VIDEO_SEED_PATH
    copy_file(source, destination)
    return seed_bundle.SeedImport(kind="videos", path=seed_bundle.VIDEO_SEED_PATH)


def copy_lexicon(output: Path, conn) -> seed_bundle.SeedImport:
    """Bake the preinstalled dictionary into the bundle as upsert-ready rows.

    Runs the lexicon pipeline (WordNet + CMUdict + EN-VI, CEFR ranked by the
    content visible to `conn`) so a deploy never touches the upstream
    sources; the consumer upserts the payload as-is.
    """
    rows, _skipped, _content_terms = seed_lexicon.gather_rows(conn)
    destination = output / LEXICON_PATH
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(json.dumps(rows, ensure_ascii=False), encoding="utf-8")
    return seed_bundle.SeedImport(kind="lexicon", path=LEXICON_PATH)


def git_commit() -> str:
    import subprocess
    return subprocess.run(["git", "rev-parse", "--short=12", "HEAD"], cwd=ROOT, capture_output=True, text=True, check=True).stdout.strip()


def build(output: Path, bundle_id: str, *, allow_incomplete: bool, skip: set[str], conn) -> seed_bundle.SeedManifest:
    output.mkdir(parents=True, exist_ok=True)
    client = minio_client()
    imports: list[seed_bundle.SeedImport] = []
    if "toeic" not in skip:
        if TOEIC_ARCHIVE.is_file():
            for stale in ("study4", "toeic", "db/toeic"):
                shutil.rmtree(output / stale, ignore_errors=True)
            imports += copy_toeic_archive(output)
        else:
            imports += copy_toeic_packages(output, CRAWL_ROOT, list(TOEIC_IDS), allow_incomplete)
    if "stories" not in skip:
        shutil.rmtree(output / "stories", ignore_errors=True)
        imports += copy_stories_archive(output)
    if "lesson-audio" not in skip:
        copy_lesson_audio(output, client)
    if "ielts" not in skip:
        if IELTS_ARCHIVE.is_file():
            legacy = output / "db/exams/gt-reading-1.json"
            legacy.unlink(missing_ok=True)
            imports += copy_ielts_archive(output)
        else:
            imports.append(copy_ielts(output))
    if "videos" not in skip:
        video_import = copy_video_seed(output)
        if video_import is not None:
            imports.append(video_import)
    if "lexicon" not in skip:
        imports.append(copy_lexicon(output, conn))
    shutil.rmtree(output / "db/stories", ignore_errors=True)
    manifest = seed_bundle.build_manifest(output, bundle_id, git_commit())
    manifest = seed_bundle.SeedManifest(
        schema_version=manifest.schema_version,
        bundle_id=manifest.bundle_id,
        created_at=manifest.created_at,
        git_commit=manifest.git_commit,
        objects=manifest.objects,
        imports=imports,
    )
    seed_bundle.write_manifest(manifest, output / "manifest.json")
    return manifest


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output", type=Path, required=True)
    parser.add_argument("--bundle-id", required=True)
    parser.add_argument("--allow-incomplete", action="store_true")
    parser.add_argument("--skip", action="append", default=[], choices=("toeic", "stories", "lesson-audio", "ielts", "lexicon", "videos"))
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()
    if args.dry_run:
        print(f"would build bundle {args.bundle_id} at {args.output}")
        if TOEIC_ARCHIVE.is_file():
            print(f"toeic archive: {TOEIC_ARCHIVE.name}")
        else:
            print(f"toeic ids: {', '.join(TOEIC_IDS)}")
        if STORIES_ARCHIVE.is_file():
            print(f"stories archive: {STORIES_ARCHIVE.name}")
        else:
            print(f"stories archive: missing {STORIES_ARCHIVE.name}")
        return
    from dotenv import load_dotenv

    load_dotenv(Path(__file__).resolve().parents[1] / ".env")
    import seed_local

    seed_local.load_env()
    conn = seed_local.connect()
    try:
        manifest = build(args.output, args.bundle_id, allow_incomplete=args.allow_incomplete, skip=set(args.skip), conn=conn)
    finally:
        conn.close()
    print(f"built {manifest.bundle_id}: {len(manifest.objects)} objects, {len(manifest.imports)} imports")


if __name__ == "__main__":
    main()
