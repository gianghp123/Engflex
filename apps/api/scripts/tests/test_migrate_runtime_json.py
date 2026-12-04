import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import migrate_runtime_json
from minio.error import S3Error


class FakeClient:
    def __init__(self):
        self.objects = {}
        self.buckets = set()
        self.versioned = set()
        self.policies = {}

    def bucket_exists(self, bucket):
        return bucket in self.buckets

    def make_bucket(self, bucket):
        self.buckets.add(bucket)

    def set_bucket_versioning(self, bucket, config):
        self.versioned.add(bucket)

    def get_bucket_policy(self, bucket):
        if bucket not in self.policies:
            raise S3Error(None, "NoSuchBucketPolicy", "none", "", "", "")
        return self.policies[bucket]

    def delete_bucket_policy(self, bucket):
        self.policies.pop(bucket, None)

    def list_objects(self, bucket, recursive=True):
        for (b, key), data in sorted(self.objects.items()):
            if b == bucket:
                yield type("Obj", (), {"object_name": key, "size": len(data)})()

    def get_object(self, bucket, key):
        data = self.objects[(bucket, key)]
        return type("Reader", (), {"read": lambda self: data, "close": lambda self: None, "release_conn": lambda self: None})()

    def stat_object(self, bucket, key):
        if (bucket, key) not in self.objects:
            raise S3Error(None, "NoSuchKey", "not found", key, "", "", bucket, key)
        return type("Obj", (), {"size": len(self.objects[(bucket, key)])})()

    def copy_object(self, bucket, key, source):
        self.objects[(bucket, key)] = self.objects[(source.bucket_name, source.object_name)]

    def remove_object(self, bucket, key):
        del self.objects[(bucket, key)]


class MigrateRuntimeJsonTests(unittest.TestCase):
    def test_dry_run_lists_moves_and_writes_nothing(self):
        client = FakeClient()
        client.objects[("toeic", "cat/test/content.json")] = b'{"a":1}'
        moves = migrate_runtime_json.migrate(client, apply=False)
        self.assertEqual(
            [("toeic", "cat/test/content.json", "published/toeic/cat/test/content.json")],
            moves,
        )
        self.assertIn(("toeic", "cat/test/content.json"), client.objects)
        self.assertNotIn(("engflex-seed", "published/toeic/cat/test/content.json"), client.objects)
        self.assertNotIn("engflex-seed", client.buckets)

    def test_apply_copies_verifies_and_deletes_source(self):
        client = FakeClient()
        client.objects[("stories", "slug/story.json")] = b'{"slug":"s"}'
        moves = migrate_runtime_json.migrate(client, apply=True)
        self.assertEqual(1, len(moves))
        self.assertEqual(b'{"slug":"s"}', client.objects[("engflex-seed", "published/stories/slug/story.json")])
        self.assertNotIn(("stories", "slug/story.json"), client.objects)
        self.assertIn("engflex-seed", client.versioned)

    def test_apply_refuses_to_overwrite_differing_target(self):
        client = FakeClient()
        client.objects[("toeic", "cat/test/content.json")] = b'{"a":1}'
        client.objects[("engflex-seed", "published/toeic/cat/test/content.json")] = b'{"a":2}'
        with self.assertRaises(ValueError):
            migrate_runtime_json.migrate(client, apply=True)
        # neither side is touched: the runtime source stays, the target is intact
        self.assertEqual(b'{"a":1}', client.objects[("toeic", "cat/test/content.json")])
        self.assertEqual(b'{"a":2}', client.objects[("engflex-seed", "published/toeic/cat/test/content.json")])

    def test_apply_removes_runtime_duplicate_when_target_identical(self):
        client = FakeClient()
        client.objects[("toeic", "cat/test/content.json")] = b'{"a":1}'
        client.objects[("engflex-seed", "published/toeic/cat/test/content.json")] = b'{"a":1}'
        migrate_runtime_json.migrate(client, apply=True)
        self.assertNotIn(("toeic", "cat/test/content.json"), client.objects)
        self.assertEqual(b'{"a":1}', client.objects[("engflex-seed", "published/toeic/cat/test/content.json")])


if __name__ == "__main__":
    unittest.main()
