"""One-time move of story/exam JSON out of public runtime buckets."""

from __future__ import annotations

import argparse
import hashlib
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from minio.commonconfig import CopySource
from minio.error import S3Error
from toeic_storage import minio_client

SEED_BUCKET = "engflex-seed"
MAPPINGS = (
    ("toeic", "content.json", lambda key: f"published/toeic/{key}"),
    ("ielts", "content.json", lambda key: f"published/ielts/{key}"),
    ("stories", "story.json", lambda key: f"published/stories/{key}"),
)


def sha256(client, bucket, key):
    response = client.get_object(bucket, key)
    try:
        return hashlib.sha256(response.read()).hexdigest()
    finally:
        response.close()
        response.release_conn()


def target_state(client, bucket: str, key: str) -> str | None:
    """Return the SHA-256 of an existing target, or None when absent."""
    try:
        client.stat_object(bucket, key)
    except S3Error as error:
        if error.code != "NoSuchKey":
            raise
        return None
    return sha256(client, bucket, key)


def migrate(client, apply: bool) -> list[tuple[str, str, str]]:
    from apply_media_policies import ensure_private_seed

    if apply:
        ensure_private_seed(client, SEED_BUCKET)
    moves = []
    for bucket, suffix, target_for in MAPPINGS:
        for obj in client.list_objects(bucket, recursive=True):
            if not obj.object_name.endswith(suffix):
                continue
            target = target_for(obj.object_name)
            moves.append((bucket, obj.object_name, target))
            if not apply:
                print(f"would move {bucket}/{obj.object_name} -> {SEED_BUCKET}/{target}")
                continue
            source_hash = sha256(client, bucket, obj.object_name)
            existing_hash = target_state(client, SEED_BUCKET, target)
            if existing_hash is None:
                client.copy_object(SEED_BUCKET, target, CopySource(bucket, obj.object_name))
                if sha256(client, SEED_BUCKET, target) != source_hash:
                    raise ValueError(f"copy verification failed: {bucket}/{obj.object_name}")
                print(f"moved {bucket}/{obj.object_name} -> {SEED_BUCKET}/{target}")
            elif existing_hash != source_hash:
                raise ValueError(
                    f"refusing to overwrite differing target: {SEED_BUCKET}/{target}"
                )
            else:
                print(f"already present {SEED_BUCKET}/{target}; removing runtime duplicate")
            client.remove_object(bucket, obj.object_name)
    return moves


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    from dotenv import load_dotenv

    load_dotenv(Path(__file__).resolve().parents[1] / ".env", override=False)
    moves = migrate(minio_client(), apply=args.apply)
    print(f"{'moved' if args.apply else 'would move'} {len(moves)} object(s)")


if __name__ == "__main__":
    main()
