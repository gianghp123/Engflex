import json
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import apply_media_policies
from minio.error import S3Error


class FakeClient:
    def __init__(self):
        self.buckets = set()
        self.policies = {}
        self.versioned = set()
    def bucket_exists(self, bucket): return bucket in self.buckets
    def make_bucket(self, bucket): self.buckets.add(bucket)
    def get_bucket_policy(self, bucket):
        if bucket not in self.policies:
            raise S3Error(None, "NoSuchBucketPolicy", "none", "", "", "")
        return json.dumps(self.policies[bucket])
    def set_bucket_policy(self, bucket, policy): self.policies[bucket] = json.loads(policy)
    def delete_bucket_policy(self, bucket): self.policies.pop(bucket, None)
    def set_bucket_versioning(self, bucket, config): self.versioned.add(bucket)


class PolicyTests(unittest.TestCase):
    def test_apply_all_sets_media_only_policies(self):
        client = FakeClient()
        apply_media_policies.apply_all(client, "engflex-seed")
        self.assertIn("toeic", client.buckets)
        self.assertIn("arn:aws:s3:::toeic/*/*/audio/*", client.policies["toeic"]["Statement"][0]["Resource"])
        self.assertNotIn("engflex-seed", client.policies)
        self.assertIn("engflex-seed", client.versioned)

    def test_custom_policy_is_refused_without_force(self):
        client = FakeClient()
        client.make_bucket("toeic")
        client.policies["toeic"] = {"Version": "2012-10-17", "Statement": []}
        with self.assertRaises(ValueError):
            apply_media_policies.apply_policy(client, "toeic", apply_media_policies.POLICIES["toeic"])
        apply_media_policies.apply_policy(client, "toeic", apply_media_policies.POLICIES["toeic"], force=True)
        self.assertEqual(apply_media_policies.POLICIES["toeic"], client.policies["toeic"])


if __name__ == "__main__":
    unittest.main()
