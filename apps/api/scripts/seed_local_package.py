"""Apply a local seed package folder or zip directly to Postgres + MinIO.

Companion to seed_from_bundle.py for local development: consumes ./seed/ or
./seed.zip (same manifest bundle format) without uploading the bundle to the
private engflex-seed bucket. Runtime media files go straight to the runtime
buckets, DB payloads import from the local folder, and bundles without a
lexicon import build it from the public WordNet/CMUdict/EN-VI downloads.

Exit codes: 0 success, 3 no local source and no MinIO fallback bundle.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path, PurePosixPath

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle
import seed_from_bundle
import seed_lexicon
import seed_local
from minio.error import S3Error
from toeic_storage import minio_client

API_DIR = Path(__file__).resolve().parents[1]
ROOT = API_DIR.parents[1]
RUNTIME_BUCKETS = ("lesson-audio", "stories", "ielts", "toeic")
DEFAULT_EXTRACT_DIR = ROOT / "tmp" / "seed-bundle"
NO_SOURCE_EXIT = 3


def _manifest_root(root: Path) -> Path | None:
    if (root / "manifest.json").is_file():
        return root
    if root.is_dir():
        subdirs = [path for path in root.iterdir() if path.is_dir()]
        if len(subdirs) == 1 and (subdirs[0] / "manifest.json").is_file():
            return subdirs[0]
    return None


def _resolve_candidate(path: Path) -> Path:
    if path.is_absolute():
        return path
    if path.exists():
        return path.resolve()
    alt = ROOT / path
    if alt.exists():
        return alt
    return path.resolve()


def _resolve_explicit(path: Path, label: str) -> Path:
    resolved = _resolve_candidate(path)
    if not resolved.exists():
        raise SystemExit(f"{label} does not exist: {path}")
    return resolved


def find_source(explicit: Path | None, extract_dir: Path) -> Path | None:
    if explicit is not None:
        return _resolve_explicit(explicit, "--source")
    for env_name in ("SEED_SOURCE", "SEED_BUNDLE_DIR"):
        value = os.environ.get(env_name)
        if value:
            return _resolve_explicit(Path(value), env_name)
    candidates = [ROOT / "seed", ROOT / "seed.zip", ROOT / "tmp/engflex-seed-bundle", extract_dir]
    for candidate in candidates:
        if candidate.is_dir() and _manifest_root(candidate) is not None:
            return candidate
        if candidate.is_file() and zipfile.is_zipfile(candidate):
            return candidate
    return None


def _zip_signature(path: Path) -> str:
    stat = path.stat()
    return f"{stat.st_size}:{int(stat.st_mtime)}"


def extract_zip(zip_path: Path, dest: Path) -> Path:
    stamp = dest.with_name(dest.name + ".stamp")
    signature = _zip_signature(zip_path)
    if dest.is_dir() and stamp.is_file() and stamp.read_text(encoding="utf-8").strip() == signature:
        root = _manifest_root(dest)
        if root is not None:
            print(f"reusing extracted seed package at {root}")
            return root
    if dest.exists():
        shutil.rmtree(dest)
    dest.mkdir(parents=True, exist_ok=True)
    print(f"extracting {zip_path} -> {dest}")
    with zipfile.ZipFile(zip_path) as archive:
        for info in archive.infolist():
            name = info.filename
            rel = PurePosixPath(name)
            if rel.is_absolute() or ".." in rel.parts or "\\" in name:
                raise SystemExit(f"unsafe path in seed zip: {name}")
        archive.extractall(dest)
    stamp.write_text(signature + "\n", encoding="utf-8")
    root = _manifest_root(dest)
    if root is None:
        raise SystemExit(f"seed zip has no manifest.json: {zip_path}")
    return root


def load_local_manifest(source: Path, extract_dir: Path) -> tuple[Path, seed_bundle.SeedManifest]:
    if source.is_dir():
        root = _manifest_root(source)
        if root is None:
            raise SystemExit(f"seed folder has no manifest.json: {source}")
    elif source.is_file() and zipfile.is_zipfile(source):
        root = extract_zip(source, extract_dir)
    else:
        raise SystemExit(f"seed source is neither a bundle folder nor a zip: {source}")
    print(f"verifying seed package at {root}")
    manifest = seed_bundle.read_manifest(root / "manifest.json")
    seed_bundle.verify_manifest(root, manifest)
    print(f"seed bundle {manifest.bundle_id}: {len(manifest.objects)} objects, {len(manifest.imports)} imports")
    return root, manifest


def upload_runtime_objects_local(client, bundle_dir: Path, manifest, buckets: set[str]) -> int:
    """Upload runtime media from the local bundle straight to runtime buckets."""
    uploaded = 0
    for obj in manifest.objects:
        if obj.target.kind != "runtime" or obj.target.bucket not in buckets:
            continue
        source = bundle_dir / obj.path
        if not source.is_file():
            raise ValueError(f"bundle object missing: {obj.path}")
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
        client.fput_object(
            obj.target.bucket,
            obj.target.key,
            str(source),
            content_type=obj.content_type,
        )
        uploaded += 1
    return uploaded


def ensure_public_lexicon(conn) -> None:
    """Download the pinned public lexicon sources and apply the built rows."""
    print("lexicon: building from public downloads (WordNet, CMUdict, EN-VI)")
    rows, skipped, content_terms = seed_lexicon.gather_rows(conn)
    seed_lexicon.report(rows, skipped, content_terms)
    seed_lexicon.apply_rows(conn, rows)


def minio_has_latest(client, bucket: str) -> bool:
    try:
        client.stat_object(bucket, "latest.json")
        return True
    except S3Error as error:
        if error.code in ("NoSuchKey", "NoSuchBucket"):
            return False
        raise


def run_minio_fallback() -> int:
    print("seed: no local seed package found; using MinIO engflex-seed bundle")
    command = [
        sys.executable,
        str(API_DIR / "scripts/seed_from_bundle.py"),
        "--bundle",
        "latest",
        "--apply",
    ]
    return subprocess.run(command, cwd=API_DIR, check=False).returncode


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--source",
        type=Path,
        help="seed bundle folder or zip (default: SEED_SOURCE/SEED_BUNDLE_DIR, ./seed, ./seed.zip, ./tmp/engflex-seed-bundle)",
    )
    parser.add_argument(
        "--extract-dir",
        type=Path,
        default=DEFAULT_EXTRACT_DIR,
        help="where a zip source is extracted (stamped; default tmp/seed-bundle)",
    )
    parser.add_argument("--only", default=seed_from_bundle.DEFAULT_ONLY)
    parser.add_argument("--allow-incomplete", action="store_true")
    parser.add_argument(
        "--skip-public-lexicon",
        action="store_true",
        help="do not download/build the lexicon when the bundle carries none",
    )
    parser.add_argument(
        "--fallback-minio",
        action="store_true",
        help="apply the MinIO engflex-seed bundle when no local source exists",
    )
    parser.add_argument("--dry-run", action="store_true")
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if args.apply == args.dry_run:
        parser.error("choose exactly one of --dry-run or --apply")

    seed_local.load_env()
    extract_dir = _resolve_candidate(args.extract_dir)
    source = find_source(args.source, extract_dir)
    if source is None:
        if args.fallback_minio and minio_has_latest(minio_client(), "engflex-seed"):
            return run_minio_fallback()
        print(
            "no seed bundle found: place ./seed/ or ./seed.zip at the repo root (or set SEED_SOURCE)",
            file=sys.stderr,
        )
        return NO_SOURCE_EXIT

    folder, manifest = load_local_manifest(source, extract_dir)
    only = seed_from_bundle.normalize_only(set(args.only.split(",")))
    conn = seed_local.connect()
    try:
        planned = seed_from_bundle.plan(conn, manifest, only, args.allow_incomplete)
        print(json.dumps({k: len(v) if isinstance(v, list) else v for k, v in planned.items()}, indent=2))
        if args.apply:
            runtime_buckets = {bucket for bucket in RUNTIME_BUCKETS if bucket in only}
            if runtime_buckets:
                client = minio_client()
                uploaded = upload_runtime_objects_local(client, folder, manifest, runtime_buckets)
                print(f"uploaded {uploaded} runtime object(s)")
                seed_from_bundle.verify_runtime_objects(client, manifest, runtime_buckets)
            seed_from_bundle.run_toeic(conn, folder, planned["toeic"], apply=True)
            seed_from_bundle.run_stories(conn, folder, planned["stories"], apply=True)
            seed_from_bundle.run_ielts(conn, folder, planned["ielts"], apply=True)
            if planned["lexicon"]:
                seed_from_bundle.run_lexicon(conn, folder, planned["lexicon"], apply=True)
            elif "lexicon" in only and not args.skip_public_lexicon:
                ensure_public_lexicon(conn)
            seed_from_bundle.run_videos(conn, folder, planned["videos"], apply=True)
        elif "lexicon" in only and not planned["lexicon"] and not args.skip_public_lexicon:
            print("would build lexicon from public downloads (WordNet, CMUdict, EN-VI)")
    finally:
        conn.close()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
