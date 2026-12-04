import io
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import publish_story


class FakeClient:
    def __init__(self):
        self.objects = {}
    def fput_object(self, bucket, key, path, content_type=None):
        self.objects[(bucket, key)] = Path(path).read_bytes()
    def put_object(self, bucket, key, data, length, content_type=None):
        self.objects[(bucket, key)] = data.read()


class PublishStoryTests(unittest.TestCase):
    def test_story_json_goes_to_seed_bucket(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "narration.mp3").write_bytes(b"audio")
            (root / "manifest.json").write_text(
                '{"slug":"too-big","title":"T","duration":1.0,"audioUrl":"narration.mp3",'
                '"sentences":[{"englishText":"Hi","startTimestamp":0.0,"endTimestamp":0.5}]}',
                encoding="utf-8",
            )
            client = FakeClient()
            key, data, assets = publish_story.build_package(root / "manifest.json")
            publish_story.publish_package(key, data, assets, client=client)
            self.assertIn(("stories", "too-big/assets/narration.mp3"), client.objects)
            self.assertIn(("engflex-seed", "published/stories/too-big/story.json"), client.objects)


if __name__ == "__main__":
    unittest.main()
