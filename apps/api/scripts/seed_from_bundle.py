"""Download, verify, and apply a seed bundle from the private engflex-seed bucket.

Dry-run note: even `--dry-run` opens a real database connection to diff the
bundle plan against existing rows. It writes nothing (no MinIO copies, no DB
inserts), but it is not a fully offline preview.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import re
import subprocess
import sys
import tempfile
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle
import seed_lexicon
import seed_local
import upload_seed_bundle
from minio.commonconfig import CopySource
from minio.error import S3Error
from toeic_storage import minio_client

API_DIR = Path(__file__).resolve().parents[1]
ROOT = API_DIR.parents[1]

DEFAULT_ONLY = "toeic,stories,ielts,lesson-audio,lexicon,videos"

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


def resolve_bundle(client, bucket: str, ref: str) -> tuple[str, str | None]:
    """Return (prefix, expected_manifest_sha256) for a bundle ref.

    An explicit id maps to `bundles/<id>/` with no pointer hash to check.
    `latest` follows the `latest.json` pointer, which must name a bundle
    prefix and carry the manifest SHA-256 the download is checked against.
    """
    if ref != "latest":
        if not re.fullmatch(seed_bundle.BUNDLE_ID_RE, ref):
            raise ValueError(f"invalid bundle ref: {ref}")
        return f"bundles/{ref}/", None
    response = client.get_object(bucket, "latest.json")
    try:
        payload = json.loads(response.read())
    finally:
        response.close()
        response.release_conn()
    bundle = payload.get("bundle")
    if not isinstance(bundle, str) or not bundle:
        raise ValueError("latest.json is missing the 'bundle' pointer")
    if bundle.startswith("/") or "\\" in bundle or ".." in PurePosixPath(bundle).parts:
        raise ValueError(f"unsafe latest pointer: {bundle!r}")
    prefix = bundle.rstrip("/") + "/"
    if not re.fullmatch(r"bundles/[a-z0-9][a-z0-9._-]*/", prefix):
        raise ValueError(f"unsafe latest pointer: {bundle!r}")
    expected = payload.get("manifestSha256")
    if not isinstance(expected, str) or not re.fullmatch(r"[a-f0-9]{64}", expected):
        raise ValueError("latest.json is missing a valid 'manifestSha256'; refusing to seed")
    return prefix, expected


def download_bundle(
    client, bucket: str, prefix: str, dest: Path, expected_sha256: str | None = None
) -> seed_bundle.SeedManifest:
    for obj in client.list_objects(bucket, prefix=prefix, recursive=True):
        relative = obj.object_name.removeprefix(prefix)
        if not relative:
            continue
        seed_bundle.safe_relative(relative)
        target = dest / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        client.fget_object(bucket, obj.object_name, str(target))
    manifest_path = dest / "manifest.json"
    if expected_sha256 is not None:
        actual = seed_bundle.sha256_file(manifest_path)
        if actual != expected_sha256:
            raise ValueError(
                f"manifest sha256 mismatch: latest.json expects {expected_sha256}, "
                f"downloaded manifest.json is {actual}"
            )
    manifest = seed_bundle.read_manifest(manifest_path)
    seed_bundle.verify_manifest(dest, manifest)
    return manifest


def bootstrap_needed(conn, client, bucket: str) -> bool:
    """Return True when the DB or seed bucket has not been bootstrapped.

    Bootstrap-only deploys treat one exam, one story, and the ``latest.json``
    pointer as proof that seeding already ran. Content refreshes remain an
    explicit ``make deploy-seed`` operation.
    """
    row = conn.execute(
        "SELECT (SELECT count(*) FROM exam_tests), (SELECT count(*) FROM stories)"
    ).fetchone()
    if row is None or not row[0] or not row[1]:
        return True
    try:
        client.stat_object(bucket, "latest.json")
    except S3Error as error:
        if error.code in ("NoSuchKey", "NoSuchBucket"):
            return True
        raise
    return False


def ensure_bundle(
    client, bucket: str, ref: str, bundle_dir: Path | None, *, apply: bool
) -> None:
    """Ensure the requested bundle exists, uploading a local bundle if missing.

    ``latest`` is bootstrapped from ``bundle_dir``. An explicit id is accepted
    only when the local manifest carries the same id. Dry runs never upload.
    """
    pointer_key = "latest.json" if ref == "latest" else f"bundles/{ref}/manifest.json"
    try:
        client.stat_object(bucket, pointer_key)
        return
    except S3Error as error:
        if error.code not in ("NoSuchKey", "NoSuchBucket"):
            raise
    manifest_path = bundle_dir / "manifest.json" if bundle_dir is not None else None
    if manifest_path is None or not manifest_path.is_file():
        raise SystemExit(
            f"seed bundle {ref!r} is missing from {bucket} and no local bundle exists at "
            f"{bundle_dir}; run `make -C apps/api seed-bundle` first or set SEED_BUNDLE_DIR"
        )
    manifest = seed_bundle.read_manifest(manifest_path)
    if ref != "latest" and manifest.bundle_id != ref:
        raise SystemExit(
            f"seed bundle {ref!r} is missing from {bucket} and the local bundle is "
            f"{manifest.bundle_id!r}; refusing to upload a different bundle"
        )
    if not apply:
        raise SystemExit(
            f"seed bundle {ref!r} is missing from {bucket}; rerun with --apply to upload "
            f"{manifest.bundle_id!r}"
        )
    upload_seed_bundle.ensure_private_bucket(client, bucket)
    upload_seed_bundle.upload_bundle(client, bundle_dir, bucket, manifest.bundle_id)
    print(f"uploaded seed bundle {manifest.bundle_id} to {bucket}")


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


def verify_runtime_objects(client, manifest, buckets: set[str]) -> None:
    """Re-read every runtime target and abort when a byte differs.

    Runs after the copy pass and before any DB import, so a row is never
    inserted while its media is missing or corrupt in the runtime bucket.
    """
    for obj in manifest.objects:
        if obj.target.kind != "runtime" or obj.target.bucket not in buckets:
            continue
        label = f"{obj.target.bucket}/{obj.target.key}"
        try:
            existing = client.stat_object(obj.target.bucket, obj.target.key)
        except S3Error as error:
            if error.code != "NoSuchKey":
                raise
            raise ValueError(f"runtime object missing after copy: {label}")
        if existing.size != obj.size:
            raise ValueError(f"runtime object size mismatch after copy: {label}")
        response = client.get_object(obj.target.bucket, obj.target.key)
        try:
            digest = hashlib.sha256(response.read()).hexdigest()
        finally:
            response.close()
            response.release_conn()
        if digest != obj.sha256:
            raise ValueError(f"runtime object hash mismatch after copy: {label}")


def plan(conn, manifest, only: set[str], allow_incomplete: bool) -> dict:
    only = normalize_only(only)
    result = {"toeic": [], "stories": [], "ielts": [], "lesson_audio": 0, "lexicon": [], "videos": []}
    for item in manifest.imports:
        if item.kind not in only:
            continue
        if item.kind == "toeic":
            if item.path.startswith("db/toeic/"):
                result["toeic"].append(item)
                continue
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
        elif item.kind == "lexicon":
            result["lexicon"].append(item)
        elif item.kind == "videos":
            result["videos"].append(item)
    if "lesson-audio" in only:
        result["lesson_audio"] = sum(
            1 for obj in manifest.objects
            if obj.target.kind == "runtime" and obj.target.bucket == "lesson-audio"
        )
    return result


def run_toeic(conn, bundle_dir: Path, items, apply: bool) -> None:
    archive_items = [item for item in items if item.path.startswith("db/toeic/")]
    for item in archive_items:
        seed_local.seed_toeic(
            conn,
            apply,
            seed_path=bundle_dir / item.path,
            source_key=item.source_key,
        )
    legacy_items = [item for item in items if not item.path.startswith("db/toeic/")]
    test_ids = [Path(item.path).name for item in legacy_items]
    if not test_ids:
        return
    seed_local.ensure_category(conn, seed_local.TOEIC_CATEGORY, apply)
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
        seed_path = bundle_dir / item.path
        if item.source_key:
            seed_local.seed_ielts(conn, apply, seed_path=seed_path, source_key=item.source_key)
        else:
            seed_local.seed_ielts(conn, apply, seed_path=seed_path)


def run_lexicon(conn, bundle_dir: Path, items, apply: bool) -> None:
    """Upsert the bundle's lexicon rows (idempotent: existing details win)."""
    if not items:
        return
    payload = bundle_dir / items[0].path
    rows = json.loads(payload.read_text(encoding="utf-8"))
    print(f"lexicon: {len(rows)} rows from {items[0].path}")
    if apply:
        seed_lexicon.apply_rows(conn, rows)


def video_seed_counts(sql: str) -> tuple[int, int, int]:
    """Count (categories, exercises, transcripts) inserted by a video seed script."""
    tables = ("video_categories", "video_exercises", "video_transcripts")
    counts = {table: 0 for table in tables}
    for statement in seed_statements(sql):
        match = re.match(
            r"(?s)(?:\s*--[^\n]*\n)*\s*INSERT\s+INTO\s+(\w+)",
            statement,
            re.IGNORECASE,
        )
        if match and match.group(1) in counts:
            counts[match.group(1)] += count_values_rows(statement)
    return tuple(counts[table] for table in tables)


def seed_statements(sql: str) -> list[str]:
    statements: list[str] = []
    current: list[str] = []
    in_string = False
    i = 0
    while i < len(sql):
        ch = sql[i]
        if in_string:
            current.append(ch)
            if ch == "'":
                if i + 1 < len(sql) and sql[i + 1] == "'":
                    current.append(sql[i + 1])
                    i += 2
                    continue
                in_string = False
            i += 1
            continue
        if ch == "'":
            in_string = True
            current.append(ch)
            i += 1
            continue
        if ch == "-" and i + 1 < len(sql) and sql[i + 1] == "-":
            while i < len(sql) and sql[i] != "\n":
                i += 1
            current.append("\n")
            i += 1
            continue
        if ch == "/" and i + 1 < len(sql) and sql[i + 1] == "*":
            end = sql.find("*/", i + 2)
            i = len(sql) if end < 0 else end + 2
            current.append(" ")
            continue
        if ch == ";":
            statement = "".join(current).strip()
            if statement:
                statements.append(statement)
            current = []
            i += 1
            continue
        current.append(ch)
        i += 1
    tail = "".join(current).strip()
    if tail:
        statements.append(tail)
    return statements


def count_values_rows(statement: str) -> int:
    match = re.search(r"(?is)\bVALUES\b", statement)
    if match is None:
        return 0
    text = statement[match.end():]
    rows = 0
    depth = 0
    in_string = False
    i = 0
    while i < len(text):
        ch = text[i]
        if in_string:
            if ch == "'":
                if i + 1 < len(text) and text[i + 1] == "'":
                    i += 2
                    continue
                in_string = False
            i += 1
            continue
        if ch == "'":
            in_string = True
            i += 1
            continue
        if ch == "(":
            if depth == 0:
                rows += 1
            depth += 1
        elif ch == ")":
            depth -= 1
        i += 1
    return rows


def run_videos(conn, bundle_dir: Path, items, apply: bool) -> None:
    for item in items:
        sql = (bundle_dir / item.path).read_text(encoding="utf-8")
        expected = video_seed_counts(sql)
        print(
            "videos: {} categories, {} exercises, {} transcripts from {}".format(
                *expected, item.path
            )
        )
        if not apply:
            continue
        row = conn.execute(
            "SELECT (SELECT count(*) FROM video_categories), "
            "(SELECT count(*) FROM video_exercises), "
            "(SELECT count(*) FROM video_transcripts)"
        ).fetchone()
        if tuple(int(value) for value in row) == expected:
            print("videos: already present")
            continue
        conn.execute(sql)
        print("videos: imported")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", default="latest")
    parser.add_argument("--bucket", default="engflex-seed")
    parser.add_argument(
        "--bundle-dir",
        type=Path,
        default=ROOT / "tmp/engflex-seed-bundle",
        help="local bundle used to bootstrap a missing seed bucket",
    )
    parser.add_argument("--source", choices=("minio", "local"), default="minio")
    parser.add_argument("--local-path", type=Path)
    parser.add_argument("--only", default=DEFAULT_ONLY)
    parser.add_argument("--allow-incomplete", action="store_true")
    parser.add_argument(
        "--bootstrap-only",
        action="store_true",
        help="skip when the database and seed bucket already have content",
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="print the plan without writing (still opens a DB connection to diff rows)",
    )
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if args.apply == args.dry_run:
        parser.error("choose exactly one of --dry-run or --apply")
    if args.source == "local" and args.apply:
        parser.error("--source local is dry-run only; use --source minio to apply")
    if args.bootstrap_only and args.source != "minio":
        parser.error("--bootstrap-only requires --source minio")
    only = normalize_only(set(args.only.split(",")))
    seed_local.load_env()
    conn = seed_local.connect()
    try:
        with tempfile.TemporaryDirectory(prefix="engflex-seed-") as directory:
            download_dir = Path(directory)
            if args.source == "local":
                if args.local_path is None:
                    parser.error("--local-path is required with --source local")
                download_dir = args.local_path
                manifest = seed_bundle.read_manifest(download_dir / "manifest.json")
                seed_bundle.verify_manifest(download_dir, manifest)
                client = None
                prefix = ""
            else:
                client = minio_client()
                if args.bootstrap_only and not bootstrap_needed(conn, client, args.bucket):
                    print("seed: already bootstrapped; skipping")
                    return
                ensure_bundle(
                    client,
                    args.bucket,
                    args.bundle,
                    args.bundle_dir,
                    apply=args.apply,
                )
                prefix, expected_sha256 = resolve_bundle(client, args.bucket, args.bundle)
                manifest = download_bundle(
                    client, args.bucket, prefix, download_dir, expected_sha256=expected_sha256
                )
            planned = plan(conn, manifest, only, args.allow_incomplete)
            print(json.dumps({k: len(v) if isinstance(v, list) else v for k, v in planned.items()}, indent=2))
            if args.apply:
                runtime_buckets = {b for b in ("lesson-audio", "stories", "ielts", "toeic") if b in only}
                if client is not None and runtime_buckets:
                    copied = copy_runtime_objects(
                        client, args.bucket, prefix, manifest, apply=True, buckets=runtime_buckets
                    )
                    print(f"copied {copied} runtime object(s)")
                    verify_runtime_objects(client, manifest, runtime_buckets)
                run_toeic(conn, download_dir, planned["toeic"], apply=True)
                run_stories(conn, download_dir, planned["stories"], apply=True)
                run_ielts(conn, download_dir, planned["ielts"], apply=True)
                run_lexicon(conn, download_dir, planned["lexicon"], apply=True)
                run_videos(conn, download_dir, planned["videos"], apply=True)
    finally:
        conn.close()


if __name__ == "__main__":
    main()
