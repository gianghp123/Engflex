"""Build a seed bundle tree from local sources and the runtime MinIO buckets."""

from __future__ import annotations

import argparse
import hashlib
import json
import shutil
import sys
import zipfile
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle
import seed_lexicon
from minio.error import S3Error
from seed_local import package_missing_assets
from toeic_storage import minio_client

ROOT = Path(__file__).resolve().parents[3]
API_DIR = ROOT / "apps/api"
CRAWL_ROOT = ROOT / "docs/crawl"
VIDEO_SEED = ROOT / "seed_videos_parroto.sql"
IELTS_ARCHIVE = ROOT / "ielts.zip"
IELTS_CATEGORY_SUBTYPES = {
    "ielts-academic": "academic",
    "ielts-general": "general_training",
}
TOEIC_IDS = ("6853", "6854", "6855", "6856", "6857", "6859", "6860")
STORIES = ("ammachi-s-amazing-machines", "the-cloud-messenger", "the-girl-who-could-not-stop-laughing", "too-big-too-small")
LEXICON_PATH = "db/lexicon/vocabulary.json"


def copy_file(source: Path, destination: Path) -> None:
    destination.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(source, destination)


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


def copy_stories(output: Path, client, slugs: list[str] | None = None) -> list[seed_bundle.SeedImport]:
    records: list[seed_bundle.SeedImport] = []
    wanted = set(slugs or STORIES)
    for story in sorted(wanted):
        try:
            records.append(copy_story(output, client, story))
        except (OSError, ValueError, KeyError, S3Error) as error:
            shutil.rmtree(output / "stories" / story, ignore_errors=True)
            print(f"skip story {story}: {error}")
            continue
    return records


def copy_story(output: Path, client, story: str) -> seed_bundle.SeedImport:
    prefix = f"{story}/"
    for obj in client.list_objects("stories", prefix=prefix, recursive=True):
        relative = obj.object_name.removeprefix(prefix)
        if not relative or ".." in Path(relative).parts:
            raise ValueError(f"unsafe story key: {obj.object_name}")
        target = output / "stories" / story / relative
        client.fget_object("stories", obj.object_name, str(target))
    published = output / "stories" / story / "story.json"
    client.fget_object("engflex-seed", f"published/stories/{story}/story.json", str(published))
    payload = json.loads(published.read_text(encoding="utf-8"))
    return seed_bundle.SeedImport(kind="story", path=f"stories/{story}/story.json", slug=payload["slug"])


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


def copy_source_archive(output: Path) -> None:
    copy_file(API_DIR / "data/stories/source_stories.json", output / "db/stories/source_stories.json")
    copy_file(API_DIR / "data/stories/translations_vi.json", output / "db/stories/translations_vi.json")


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
        imports += copy_toeic_packages(output, CRAWL_ROOT, list(TOEIC_IDS), allow_incomplete)
    if "stories" not in skip:
        imports += copy_stories(output, client)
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
    copy_source_archive(output)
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
        print(f"toeic ids: {', '.join(TOEIC_IDS)}")
        print(f"stories: {', '.join(STORIES)}")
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
