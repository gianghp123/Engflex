import hashlib
import sys
import json
import tempfile
import unittest
import zipfile
from pathlib import Path
from unittest import mock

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

    def test_broken_toeic_package_is_skipped_without_aborting(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            broken = root / "crawl/study4/tests/6854"
            write(broken / "database-named/source-manifest.json", b'{"runId":"run1","assets":[]}')
            write(broken / "database-named/preview/content.json", b'{"testId":"study4_6854","testNumber":3}')
            # runs/run1/export.json is missing -> copy_file raises FileNotFoundError
            write(broken / "runs/run1/audio-alignment.json", b"alignment")
            write(broken / "media/audio/a.mp3", b"audio")
            good = root / "crawl/study4/tests/6855"
            write(good / "database-named/source-manifest.json", b'{"runId":"run1","assets":[]}')
            write(good / "database-named/preview/content.json", b'{"testId":"study4_6855","testNumber":4}')
            write(good / "runs/run1/export.json", b"export")
            write(good / "runs/run1/audio-alignment.json", b"alignment")
            write(good / "media/audio/a.mp3", b"audio")
            output = root / "bundle"
            records = build_seed_bundle.copy_toeic_packages(
                output, root / "crawl", ["6854", "6855"], allow_incomplete=True
            )
            self.assertEqual(["study4/tests/6855"], [r.path for r in records])

    def test_missing_published_story_json_skips_slug_without_partial_dir(self):
        from minio.error import S3Error

        class FakeClient:
            def list_objects(self, bucket, prefix="", recursive=False):
                yield type("Obj", (), {"object_name": f"{prefix}assets/narration.mp3", "size": 4})()
            def fget_object(self, bucket, key, path):
                if bucket == "engflex-seed":
                    raise S3Error(None, "NoSuchKey", "missing", key, "", "", bucket, key)
                Path(path).parent.mkdir(parents=True, exist_ok=True)
                Path(path).write_bytes(b"data")

        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            stories = build_seed_bundle.copy_stories(output, FakeClient(), slugs=["too-big"])
            self.assertEqual([], stories)
            self.assertFalse((output / "stories/too-big").exists())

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
                if bucket == "engflex-seed":
                    Path(path).write_bytes(b'{"slug":"too-big"}')
                else:
                    Path(path).write_bytes(b"data")

        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            client = FakeClient()
            stories = build_seed_bundle.copy_stories(output, client, slugs=["too-big"])
            self.assertEqual(1, len(stories))
            self.assertEqual("too-big", stories[0].slug)
            self.assertTrue((output / "stories/too-big/assets/narration.mp3").is_file())
            self.assertIn(("engflex-seed", "published/stories/too-big/story.json", str(output / "stories/too-big/story.json")), client.calls)
            self.assertEqual("too-big", json.loads((output / "stories/too-big/story.json").read_text(encoding="utf-8"))["slug"])
            count = build_seed_bundle.copy_lesson_audio(output, client)
            self.assertEqual(1, count)
            self.assertTrue((output / "lesson-audio/listening/a.mp3").is_file())


    def test_copy_video_seed_copies_sql_and_returns_import(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / "seed_videos_parroto.sql"
            source.write_text("BEGIN;\nDELETE FROM video_transcripts;\nCOMMIT;\n", encoding="utf-8")
            output = root / "bundle"
            record = build_seed_bundle.copy_video_seed(output, source)
            self.assertEqual("videos", record.kind)
            self.assertEqual("db/videos/seed_videos_parroto.sql", record.path)
            self.assertTrue((output / record.path).is_file())
            self.assertEqual(source.read_bytes(), (output / record.path).read_bytes())

    def test_copy_video_seed_skips_missing_source(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            record = build_seed_bundle.copy_video_seed(root / "bundle", root / "missing.sql")
            self.assertIsNone(record)
            self.assertFalse((root / "bundle/db/videos/seed_videos_parroto.sql").exists())

    def test_copy_ielts_archive_copies_packages_media_and_imports(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "ielts.zip"
            media = b"image-bytes"
            digest = hashlib.sha256(media).hexdigest()
            content = {
                "schemaVersion": "1.0.0",
                "testId": "gt-sample-1",
                "title": "GT Sample 1",
                "skill": "reading",
                "subType": "general_training",
                "sections": [],
                "assets": [
                    {
                        "sourceId": "ielts/ielts-general/gt-sample-1/images/gt-sample-1-image-01.png",
                        "type": "image",
                        "sha256": digest,
                    }
                ],
            }
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr(
                    "ielts/ielts-general/gt-sample-1/content.json",
                    json.dumps(content),
                )
                zf.writestr(
                    "ielts/ielts-general/gt-sample-1/images/gt-sample-1-image-01.png",
                    media,
                )
            output = root / "bundle"
            imports = build_seed_bundle.copy_ielts_archive(output, archive)
            self.assertEqual(1, len(imports))
            self.assertEqual("ielts", imports[0].kind)
            self.assertEqual(
                "db/ielts/ielts-general/gt-sample-1/content.json", imports[0].path
            )
            self.assertEqual("gt-sample-1", imports[0].slug)
            self.assertEqual("seed_ielts_gt-sample-1", imports[0].source_key)
            self.assertTrue((output / imports[0].path).is_file())
            self.assertEqual(
                media,
                (
                    output
                    / "ielts/ielts-general/gt-sample-1/images/gt-sample-1-image-01.png"
                ).read_bytes(),
            )

    def test_copy_ielts_archive_rejects_asset_hash_mismatch(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "ielts.zip"
            content = {
                "testId": "gt-sample-1",
                "subType": "general_training",
                "assets": [
                    {
                        "sourceId": "ielts/ielts-general/gt-sample-1/images/x.png",
                        "type": "image",
                        "sha256": "0" * 64,
                    }
                ],
            }
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr(
                    "ielts/ielts-general/gt-sample-1/content.json",
                    json.dumps(content),
                )
                zf.writestr(
                    "ielts/ielts-general/gt-sample-1/images/x.png", b"image-bytes"
                )
            with self.assertRaises(ValueError):
                build_seed_bundle.copy_ielts_archive(root / "bundle", archive)

    def test_copy_ielts_archive_rejects_category_subtype_mismatch(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "ielts.zip"
            content = {
                "testId": "test-1",
                "subType": "academic",
                "assets": [],
            }
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr(
                    "ielts/ielts-general/test-1/content.json",
                    json.dumps(content),
                )
            with self.assertRaises(ValueError):
                build_seed_bundle.copy_ielts_archive(root / "bundle", archive)

    def test_copy_lexicon_bakes_rows_and_returns_import(self):
        rows = [{"term": "run", "definition": "move fast on foot", "details": {"ipa": "ɹʌn"}}]
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            with mock.patch.object(
                build_seed_bundle.seed_lexicon, "gather_rows", return_value=(rows, 3, 1)
            ) as gather:
                record = build_seed_bundle.copy_lexicon(output, conn=object())
            gather.assert_called_once()
            self.assertEqual("lexicon", record.kind)
            self.assertEqual("db/lexicon/vocabulary.json", record.path)
            payload = json.loads(
                (output / "db/lexicon/vocabulary.json").read_text(encoding="utf-8")
            )
            self.assertEqual(rows, payload)


if __name__ == "__main__":
    unittest.main()
