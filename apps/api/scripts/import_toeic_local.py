"""Import a local TOEIC test folder straight into the dev database and MinIO.

Expects --source-root to contain content.json, images/, and audio/ — the
plain export shape (no provenance.json/validation.json review sidecars).
Unlike import_toeic.py, this skips the release/review gate entirely: it
only checks that content.json parses against the Go schema
(cmd/validate-toeic) and that every referenced asset's bytes match its
declared sha256. Local/dev use only — nothing here proves the content was
reviewed, so never point this at a production database.

Run from apps/api with uv, e.g.:
  uv run --with mutagen --with pillow --with minio --with "psycopg[binary]" \\
      --with python-dotenv scripts/import_toeic_local.py \\
      --source-root /path/to/toeic-lr-collection-1-test-1 \\
      --category-slug toeic-lr-collection-1 \\
      --category-title "TOEIC LR Collection 1" \\
      --test-slug toeic-lr-collection-1-test-1

Requires DATABASE_URL + MINIO_ENDPOINT/MINIO_ROOT_USER/MINIO_ROOT_PASSWORD
in the environment or apps/api/.env (loaded via python-dotenv).
"""
import argparse
import hashlib
import json
import math
import os
import subprocess
from pathlib import Path


def validate_content(content):
    subprocess.run(
        ["go", "run", "./cmd/validate-toeic"],
        input=json.dumps(content, ensure_ascii=False).encode(),
        check=True,
    )


def find_local_file(source_root, source_id):
    """Match an assetId's basename against images/ or audio/ — the local
    export has no nested toeic/<category>/<test>/ nesting, unlike the
    package-root shape import_toeic.py expects."""
    basename = source_id.rsplit("/", 1)[-1]
    for sub in ("images", "audio"):
        candidate = source_root / sub / basename
        if candidate.is_file():
            return candidate
    raise ValueError(f"No local file named {basename!r} under images/ or audio/")


def prepare(content, source_root, category_slug, test_slug):
    from mutagen.mp3 import MP3
    from PIL import Image

    from toeic_storage import media_key, media_labels

    labels = media_labels(content)
    assets = {asset["sourceId"]: asset for asset in content["assets"]}
    audio_source = content["audioAssetId"]
    if audio_source not in assets:
        raise ValueError("audioAssetId has no matching entry in assets")

    # Audio first so its duration is known before validating question ranges.
    ordered = [audio_source] + [s for s in assets if s != audio_source]
    duration = None
    prepared = []
    for source in ordered:
        asset = assets[source]
        path = find_local_file(source_root, source)
        with path.open("rb") as stream:
            actual = hashlib.file_digest(stream, "sha256").hexdigest()
        expected = asset["sha256"].lower()
        if actual != expected:
            raise ValueError(f"Hash mismatch for {source}: expected {expected}, got {actual}")
        if source == audio_source:
            duration = MP3(path).info.length
            if not math.isfinite(duration) or duration <= 0:
                raise ValueError("Invalid MP3 duration")
            content_type = "audio/mpeg"
        else:
            with Image.open(path) as image:
                content_type = Image.MIME.get(image.format)
                image.verify()
            if content_type is None:
                raise ValueError(f"Unsupported image format: {source}")
        key = media_key(category_slug, test_slug, asset, content_type, label=labels[source])
        prepared.append((asset, path, key, content_type))

    for part in content["parts"]:
        for item in part["items"]:
            for field in ("itemAudio", "stimulusAudio"):
                audio = item.get(field)
                if audio and not (0 <= audio["startTime"] < audio["endTime"] <= duration):
                    raise ValueError(f"Audio range outside source duration: {item['id']}")
    return prepared


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source-root", type=Path, required=True, help="Folder with content.json, images/, audio/")
    parser.add_argument("--category-slug", required=True)
    parser.add_argument("--category-title", required=True)
    parser.add_argument("--test-slug", required=True)
    parser.add_argument("--dry-run", action="store_true", help="Validate and hash-check only; no upload or DB write")
    args = parser.parse_args()

    from dotenv import load_dotenv

    load_dotenv()

    content = json.loads((args.source_root / "content.json").read_text(encoding="utf-8"))
    validate_content(content)
    prepared = prepare(content, args.source_root, args.category_slug, args.test_slug)

    from toeic_storage import BUCKET, ensure_bucket, minio_client, relocate_content, verify_object

    stored = relocate_content(content, {asset["sourceId"]: key for asset, _, key, _ in prepared})
    validate_content(stored)

    if args.dry_run:
        print(json.dumps({"validatedAssets": len(prepared), "testId": content.get("testId")}, indent=2))
        return

    client = minio_client()
    ensure_bucket(client)
    for asset, path, key, content_type in prepared:
        client.fput_object(BUCKET, key, str(path), content_type=content_type)
        verify_object(client, BUCKET, key, asset["sha256"])
        print(f"Uploaded {asset['sourceId']} -> {key}")

    import psycopg
    from psycopg.errors import UniqueViolation
    from psycopg.types.json import Jsonb

    try:
        with psycopg.connect(os.environ["DATABASE_URL"]) as conn, conn.cursor() as cur:
            cur.execute(
                "INSERT INTO exam_categories (slug, title, type) VALUES (%s, %s, 'toeic') ON CONFLICT (slug) DO NOTHING",
                (args.category_slug, args.category_title),
            )
            cur.execute(
                "SELECT id, title, type FROM exam_categories WHERE slug = %s FOR UPDATE",
                (args.category_slug,),
            )
            category_id, title, kind = cur.fetchone()
            if title != args.category_title or kind != "toeic":
                raise ValueError("Existing category does not match title/type")
            cur.execute(
                "INSERT INTO exam_tests (category_id, source_key, slug, title, content) "
                "VALUES (%s, %s, %s, %s, %s) RETURNING id",
                (category_id, content.get("testId"), args.test_slug, content["title"], Jsonb(stored)),
            )
            test_id = cur.fetchone()[0]
        print(f"Imported test {test_id} as draft — publish it from Admin > Exams when ready")
    except UniqueViolation as exc:
        raise SystemExit(f"Duplicate category/test identity: {exc.diag.constraint_name}") from exc


if __name__ == "__main__":
    main()
