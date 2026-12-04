"""Upload a verified seed bundle to the private engflex-seed bucket."""

from __future__ import annotations

import argparse
import hashlib
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle
from minio.error import S3Error
from minio.versioningconfig import ENABLED, VersioningConfig
from toeic_storage import minio_client


def ensure_private_bucket(client, bucket: str) -> None:
    if not client.bucket_exists(bucket):
        client.make_bucket(bucket)
    client.set_bucket_versioning(bucket, VersioningConfig(status=ENABLED))
    try:
        client.get_bucket_policy(bucket)
    except S3Error as error:
        if error.code != "NoSuchBucketPolicy":
            raise
    else:
        client.delete_bucket_policy(bucket)


def object_sha256(client, bucket: str, key: str) -> str:
    response = client.get_object(bucket, key)
    try:
        return hashlib.sha256(response.read()).hexdigest()
    finally:
        response.close()
        response.release_conn()


def upload_bundle(client, bundle_dir: Path, bucket: str, bundle_id: str, force: bool = False) -> str:
    manifest_path = bundle_dir / "manifest.json"
    manifest = seed_bundle.read_manifest(manifest_path)
    if manifest.bundle_id != bundle_id:
        raise ValueError(f"manifest bundle id {manifest.bundle_id!r} != {bundle_id!r}")
    seed_bundle.verify_manifest(bundle_dir, manifest)
    prefix = f"bundles/{bundle_id}/"
    files = [path for path in sorted(bundle_dir.rglob("*")) if path.is_file()]
    for path in files:
        key = prefix + path.relative_to(bundle_dir).as_posix()
        data = path.read_bytes()
        exists = False
        try:
            current = client.stat_object(bucket, key)
            exists = True
        except S3Error as error:
            if error.code != "NoSuchKey":
                raise
        if exists:
            if object_sha256(client, bucket, key) == hashlib.sha256(data).hexdigest():
                continue
            if not force:
                raise ValueError(f"bundle object already exists with different bytes: {key}")
        client.fput_object(bucket, key, str(path), content_type=seed_bundle.content_type_for(path))
    manifest_sha256 = seed_bundle.sha256_file(manifest_path)
    write_latest(client, bucket, bundle_id, manifest_sha256)
    return prefix


def write_latest(client, bucket: str, bundle_id: str, manifest_sha256: str) -> None:
    payload = json.dumps(
        {"bundle": f"bundles/{bundle_id}", "manifestSha256": manifest_sha256},
        indent=2,
    ).encode("utf-8")
    import io
    client.put_object(bucket, "latest.json", io.BytesIO(payload), len(payload), content_type="application/json")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", type=Path, required=True)
    parser.add_argument("--bundle-id", required=True)
    parser.add_argument("--bucket", default="engflex-seed")
    parser.add_argument("--force", action="store_true")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()
    if args.dry_run:
        manifest = seed_bundle.read_manifest(args.bundle / "manifest.json")
        seed_bundle.verify_manifest(args.bundle, manifest)
        print(f"verified {len(manifest.objects)} objects; would upload to {args.bucket}/bundles/{args.bundle_id}/")
        return
    from dotenv import load_dotenv

    load_dotenv(Path(__file__).resolve().parents[1] / ".env")
    client = minio_client()
    ensure_private_bucket(client, args.bucket)
    prefix = upload_bundle(client, args.bundle, args.bucket, args.bundle_id, force=args.force)
    print(f"uploaded {prefix}")


if __name__ == "__main__":
    main()
