"""Create media buckets and apply exact public-read policies."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from minio.error import S3Error
from minio.versioningconfig import ENABLED, VersioningConfig
from toeic_storage import minio_client

PUBLIC = {"AWS": ["*"]}
ACTION = ["s3:GetObject"]

POLICIES = {
    "lesson-audio": {
        "Version": "2012-10-17",
        "Statement": [{"Sid": "LessonAudioRead", "Effect": "Allow", "Principal": PUBLIC, "Action": ACTION,
                       "Resource": ["arn:aws:s3:::lesson-audio/*"]}],
    },
    "stories": {
        "Version": "2012-10-17",
        "Statement": [{"Sid": "StoryAssetsRead", "Effect": "Allow", "Principal": PUBLIC, "Action": ACTION,
                       "Resource": ["arn:aws:s3:::stories/*/assets/*"]}],
    },
    "toeic": {
        "Version": "2012-10-17",
        "Statement": [{"Sid": "ToeicMediaRead", "Effect": "Allow", "Principal": PUBLIC, "Action": ACTION,
                       "Resource": ["arn:aws:s3:::toeic/*/*/audio/*", "arn:aws:s3:::toeic/*/*/images/*"]}],
    },
    "ielts": {
        "Version": "2012-10-17",
        "Statement": [{"Sid": "IeltsMediaRead", "Effect": "Allow", "Principal": PUBLIC, "Action": ACTION,
                       "Resource": ["arn:aws:s3:::ielts/*/*/audio/*", "arn:aws:s3:::ielts/*/*/images/*"]}],
    },
}


def normalize(policy: dict) -> dict:
    policy = json.loads(json.dumps(policy))
    for statement in policy.get("Statement", []):
        for key in ("Action", "Resource"):
            if isinstance(statement.get(key), list):
                statement[key] = sorted(statement[key])
    return policy


def ensure_bucket(client, bucket: str) -> None:
    if not client.bucket_exists(bucket):
        client.make_bucket(bucket)


def apply_policy(client, bucket: str, policy: dict, force: bool = False) -> None:
    ensure_bucket(client, bucket)
    try:
        existing = json.loads(client.get_bucket_policy(bucket))
    except S3Error as error:
        if error.code != "NoSuchBucketPolicy":
            raise
        existing = None
    if existing is not None and normalize(existing) == normalize(policy):
        return
    if existing is not None and not force:
        resources = {
            resource
            for statement in existing.get("Statement", [])
            for resource in statement.get("Resource", [])
            if isinstance(resource, str)
        }
        legacy_same_bucket = bool(resources) and all(
            resource.startswith(f"arn:aws:s3:::{bucket}") for resource in resources
        )
        if not legacy_same_bucket:
            raise ValueError(f"{bucket} has a custom policy; refusing to overwrite (use --force)")
    client.set_bucket_policy(bucket, json.dumps(policy))


def ensure_private_seed(client, bucket: str) -> None:
    ensure_bucket(client, bucket)
    client.set_bucket_versioning(bucket, VersioningConfig(status=ENABLED))
    try:
        client.get_bucket_policy(bucket)
    except S3Error as error:
        if error.code != "NoSuchBucketPolicy":
            raise
    else:
        client.delete_bucket_policy(bucket)


def apply_all(client, seed_bucket: str, force: bool = False) -> None:
    for bucket, policy in POLICIES.items():
        apply_policy(client, bucket, policy, force=force)
    ensure_private_seed(client, seed_bucket)


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--seed-bucket", default="engflex-seed")
    parser.add_argument("--force", action="store_true")
    parser.add_argument("--dry-run", action="store_true")
    args = parser.parse_args()
    if args.dry_run:
        print(json.dumps({bucket: policy["Statement"][0]["Resource"] for bucket, policy in POLICIES.items()}, indent=2))
        print(f"seed bucket: {args.seed_bucket} (private, versioned)")
        return
    from dotenv import load_dotenv

    load_dotenv(Path(__file__).resolve().parents[1] / ".env")
    apply_all(minio_client(), args.seed_bucket, force=args.force)
    print("media policies applied")


if __name__ == "__main__":
    main()
