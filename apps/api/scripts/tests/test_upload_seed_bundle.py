import hashlib
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import seed_bundle
import upload_seed_bundle
from minio.error import S3Error


class FakeClient:
    def __init__(self):
        self.buckets = {}
        self.versioned = set()
        self.policies = {}

    def bucket_exists(self, bucket):
        return bucket in self.buckets

    def make_bucket(self, bucket):
        self.buckets[bucket] = {}

    def set_bucket_versioning(self, bucket, config):
        self.versioned.add(bucket)

    def get_bucket_policy(self, bucket):
        if bucket not in self.policies:
            raise S3Error(None, "NoSuchBucketPolicy", "none", "", "", "")
        return self.policies[bucket]

    def delete_bucket_policy(self, bucket):
        self.policies.pop(bucket, None)

    def stat_object(self, bucket, key):
        try:
            data = self.buckets[bucket][key]
        except KeyError:
            raise S3Error(None, "NoSuchKey", "missing", "", "", "")
        return type("Obj", (), {"size": len(data)})()

    def get_object(self, bucket, key):
        data = self.buckets[bucket][key]
        return type("Reader", (), {"read": lambda self: data, "close": lambda self: None, "release_conn": lambda self: None})()

    def fput_object(self, bucket, key, path, content_type=None):
        self.buckets.setdefault(bucket, {})[key] = Path(path).read_bytes()

    def put_object(self, bucket, key, data, length, content_type=None):
        self.buckets.setdefault(bucket, {})[key] = data.read()


class UploadSeedBundleTests(unittest.TestCase):
    def test_ensure_private_creates_versions_and_removes_policy(self):
        client = FakeClient()
        client.buckets["engflex-seed"] = {}
        client.policies["engflex-seed"] = '{"Version":"2012-10-17","Statement":[]}'
        upload_seed_bundle.ensure_private_bucket(client, "engflex-seed")
        self.assertIn("engflex-seed", client.versioned)
        self.assertNotIn("engflex-seed", client.policies)

    def test_upload_is_idempotent_and_rejects_conflict(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "lesson-audio/listening/a.mp3").parent.mkdir(parents=True)
            (root / "lesson-audio/listening/a.mp3").write_bytes(b"data")
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            seed_bundle.write_manifest(manifest, root / "manifest.json")
            client = FakeClient()
            client.make_bucket("engflex-seed")
            upload_seed_bundle.upload_bundle(client, root, "engflex-seed", "b1")
            upload_seed_bundle.upload_bundle(client, root, "engflex-seed", "b1")
            (root / "lesson-audio/listening/a.mp3").write_bytes(b"changed")
            with self.assertRaises(ValueError):
                upload_seed_bundle.upload_bundle(client, root, "engflex-seed", "b1")


if __name__ == "__main__":
    unittest.main()
