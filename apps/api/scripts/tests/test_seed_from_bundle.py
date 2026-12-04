import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import seed_bundle
import seed_from_bundle


class FakeClient:
    def __init__(self):
        self.objects = {}
    def get_object(self, bucket, key):
        data = self.objects[(bucket, key)]
        return type("Reader", (), {"read": lambda self: data, "close": lambda self: None, "release_conn": lambda self: None})()
    def list_objects(self, bucket, prefix="", recursive=True):
        for (b, key), data in sorted(self.objects.items()):
            if b == bucket and key.startswith(prefix):
                yield type("Obj", (), {"object_name": key, "size": len(data)})()
    def fget_object(self, bucket, key, path):
        Path(path).parent.mkdir(parents=True, exist_ok=True)
        Path(path).write_bytes(self.objects[(bucket, key)])
    def copy_object(self, bucket_name, object_name, source):
        self.objects[(bucket_name, object_name)] = self.objects[(source.bucket_name, source.object_name)]
    def stat_object(self, bucket, key):
        if (bucket, key) not in self.objects:
            from minio.error import S3Error
            raise S3Error(None, "NoSuchKey", "not found", key, "", "", bucket, key)
        return type("Obj", (), {"size": len(self.objects[(bucket, key)])})()


class SeedFromBundleTests(unittest.TestCase):
    def test_resolve_latest(self):
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = b'{"bundle":"bundles/b1","manifestSha256":"x"}'
        self.assertEqual("bundles/b1/", seed_from_bundle.resolve_bundle(client, "engflex-seed", "latest"))

    def test_download_rejects_traversal(self):
        client = FakeClient()
        client.objects[("engflex-seed", "bundles/b1/../evil")] = b"x"
        with tempfile.TemporaryDirectory() as directory:
            with self.assertRaises(ValueError):
                seed_from_bundle.download_bundle(client, "engflex-seed", "bundles/b1/", Path(directory))

    def test_copy_runtime_objects_is_idempotent(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "lesson-audio/listening/a.mp3").parent.mkdir(parents=True)
            (root / "lesson-audio/listening/a.mp3").write_bytes(b"data")
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            client = FakeClient()
            client.objects[("engflex-seed", "bundles/b1/lesson-audio/listening/a.mp3")] = b"data"
            seed_from_bundle.copy_runtime_objects(
                client, "engflex-seed", "bundles/b1/", manifest, apply=True, buckets={"lesson-audio"}
            )
            seed_from_bundle.copy_runtime_objects(
                client, "engflex-seed", "bundles/b1/", manifest, apply=True, buckets={"lesson-audio"}
            )
            self.assertEqual(b"data", client.objects[("lesson-audio", "listening/a.mp3")])


class FakeConn:
    def execute(self, *args):
        raise AssertionError("unexpected DB query")


def story_manifest():
    return seed_bundle.SeedManifest(
        schema_version=seed_bundle.SCHEMA_VERSION,
        bundle_id="b1",
        created_at="2026-12-05T00:00:00+00:00",
        git_commit="abc",
        objects=[
            seed_bundle.SeedObject(
                path="lesson-audio/listening/a.mp3",
                sha256="x",
                size=4,
                content_type="audio/mpeg",
                target=seed_bundle.SeedTarget(
                    kind="runtime", bucket="lesson-audio", key="listening/a.mp3"
                ),
            )
        ],
        imports=[
            seed_bundle.SeedImport(
                kind="story", path="stories/s1/story.json", slug="s1"
            )
        ],
    )


class PlanOnlyTests(unittest.TestCase):
    def test_default_only_plans_stories(self):
        only = set("toeic,stories,ielts,lesson-audio".split(","))
        planned = seed_from_bundle.plan(FakeConn(), story_manifest(), only, False)
        self.assertEqual(["stories/s1/story.json"], [i.path for i in planned["stories"]])
        self.assertEqual(1, planned["lesson_audio"])

    def test_only_story_alias(self):
        plural = seed_from_bundle.plan(FakeConn(), story_manifest(), {"stories"}, False)
        singular = seed_from_bundle.plan(FakeConn(), story_manifest(), {"story"}, False)
        self.assertEqual(
            [i.path for i in plural["stories"]], [i.path for i in singular["stories"]]
        )
        self.assertTrue(plural["stories"])

    def test_plan_lesson_audio_gated_by_only(self):
        gated = seed_from_bundle.plan(FakeConn(), story_manifest(), {"story"}, False)
        self.assertEqual(0, gated["lesson_audio"])
        ungated = seed_from_bundle.plan(
            FakeConn(), story_manifest(), {"story", "lesson-audio"}, False
        )
        self.assertEqual(1, ungated["lesson_audio"])


if __name__ == "__main__":
    unittest.main()
