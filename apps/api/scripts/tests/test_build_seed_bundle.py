import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import build_seed_bundle


def write(path: Path, data: bytes = b"x") -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)


class BuildSeedBundleTests(unittest.TestCase):
    def test_toeic_copy_keeps_needed_files_and_drops_cache(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "crawl/study4/tests/6854"
            write(source / "database-named/source-manifest.json", b'{"runId":"run1","assets":[]}')
            write(source / "database-named/preview/content.json", b'{"testId":"study4_6854","testNumber":3}')
            write(source / "runs/run1/export.json", b"export")
            write(source / "runs/run1/audio-alignment.json", b"alignment")
            write(source / "runs/old/export.json", b"old")
            write(source / "runs/run1/raw.json", b"raw")
            write(source / "media/audio/a.mp3", b"audio")
            write(source / "cache/a.mp3", b"cache")
            output = root / "bundle"
            records = build_seed_bundle.copy_toeic_packages(
                output, root / "crawl", ["6854"], allow_incomplete=True
            )
            self.assertEqual("complete", records[0].status)
            self.assertTrue((output / "study4/tests/6854/database-named/source-manifest.json").is_file())
            self.assertTrue((output / "study4/tests/6854/runs/run1/export.json").is_file())
            self.assertTrue((output / "study4/tests/6854/runs/run1/audio-alignment.json").is_file())
            self.assertTrue((output / "study4/tests/6854/media/audio/a.mp3").is_file())
            self.assertFalse((output / "study4/tests/6854/cache").exists())
            self.assertFalse((output / "study4/tests/6854/runs/old").exists())
            self.assertFalse((output / "study4/tests/6854/runs/run1/raw.json").exists())

    def test_incomplete_package_is_marked_and_not_dropped(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "crawl/study4/tests/6853"
            write(source / "database-named/source-manifest.json", b'{"runId":"run1","assets":[{"localPath":"missing.png"}]}')
            write(source / "database-named/preview/content.json", b'{"testId":"study4_6853","testNumber":2}')
            write(source / "runs/run1/export.json", b"export")
            write(source / "runs/run1/audio-alignment.json", b"alignment")
            write(source / "media/audio/a.mp3", b"audio")
            output = root / "bundle"
            records = build_seed_bundle.copy_toeic_packages(
                output, root / "crawl", ["6853"], allow_incomplete=True
            )
            self.assertEqual("incomplete", records[0].status)
            self.assertTrue((output / "study4/tests/6853/media/audio/a.mp3").is_file())

    def test_story_and_lesson_copy_use_fake_client(self):
        class FakeClient:
            def __init__(self):
                self.calls = []
            def list_objects(self, bucket, prefix="", recursive=False):
                if bucket == "stories":
                    key = "too-big/assets/narration.mp3"
                else:
                    key = f"{prefix}listening/a.mp3"
                yield type("Obj", (), {"object_name": key, "size": 4})()
            def fget_object(self, bucket, key, path):
                self.calls.append((bucket, key, path))
                Path(path).parent.mkdir(parents=True, exist_ok=True)
                Path(path).write_bytes(b"data")

        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            client = FakeClient()
            stories = build_seed_bundle.copy_stories(output, client, slugs=["too-big"])
            self.assertEqual(1, len(stories))
            self.assertTrue((output / "stories/too-big/assets/narration.mp3").is_file())
            count = build_seed_bundle.copy_lesson_audio(output, client)
            self.assertEqual(1, count)
            self.assertTrue((output / "lesson-audio/listening/a.mp3").is_file())


if __name__ == "__main__":
    unittest.main()
