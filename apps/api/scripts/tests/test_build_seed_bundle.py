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
import seed_bundle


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

    def test_copy_stories_archive_missing_source_returns_empty(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            imports = build_seed_bundle.copy_stories_archive(root / "bundle", root / "missing.zip")
            self.assertEqual([], imports)
            self.assertFalse((root / "bundle/stories").exists())

    def test_lesson_copy_uses_fake_client(self):
        class FakeClient:
            def list_objects(self, bucket, prefix="", recursive=False):
                key = f"{prefix}listening/a.mp3"
                yield type("Obj", (), {"object_name": key, "size": 4})()
            def fget_object(self, bucket, key, path):
                Path(path).parent.mkdir(parents=True, exist_ok=True)
                Path(path).write_bytes(b"data")

        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory)
            count = build_seed_bundle.copy_lesson_audio(output, FakeClient())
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

    def _story_payload(self, slug: str = "s1", **overrides) -> dict:
        payload = {
            "slug": slug,
            "title": "Story One",
            "titleVietnamese": "Truyện Một",
            "cefrLevel": "A1",
            "topic": "fairy-tale",
            "thumbnailUrl": f"/api/media/stories/{slug}/assets/cover.webp",
            "audioUrl": f"/api/media/stories/{slug}/assets/narration.mp3",
            "duration": 2.0,
            "sentences": [
                {
                    "englishText": "Hello.",
                    "vietnameseText": "Xin chào.",
                    "imageUrl": f"/api/media/stories/{slug}/assets/scene-01.webp",
                    "startTimestamp": 0.0,
                    "endTimestamp": 2.0,
                }
            ],
        }
        payload.update(overrides)
        return payload

    def test_copy_stories_archive_copies_story_and_assets(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "stories.zip"
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr("stories/s1/story.json", json.dumps(self._story_payload()))
                zf.writestr("stories/s1/assets/cover.webp", b"cover")
                zf.writestr("stories/s1/assets/narration.mp3", b"audio")
                zf.writestr("stories/s1/assets/scene-01.webp", b"scene")
            output = root / "bundle"
            imports = build_seed_bundle.copy_stories_archive(output, archive)
            self.assertEqual(
                [seed_bundle.SeedImport(kind="story", path="stories/s1/story.json", slug="s1")],
                imports,
            )
            self.assertEqual(b"audio", (output / "stories/s1/assets/narration.mp3").read_bytes())
            self.assertEqual(b"scene", (output / "stories/s1/assets/scene-01.webp").read_bytes())

    def test_copy_stories_archive_rejects_missing_referenced_asset(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "stories.zip"
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr("stories/s1/story.json", json.dumps(self._story_payload()))
                zf.writestr("stories/s1/assets/cover.webp", b"cover")
                zf.writestr("stories/s1/assets/narration.mp3", b"audio")
            with self.assertRaises(ValueError):
                build_seed_bundle.copy_stories_archive(root / "bundle", archive)

    def test_copy_stories_archive_rejects_slug_mismatch_and_unsafe_paths(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "stories.zip"
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr("stories/s1/story.json", json.dumps(self._story_payload(slug="other")))
                zf.writestr("stories/s1/assets/narration.mp3", b"audio")
                zf.writestr("stories/s1/assets/cover.webp", b"cover")
                zf.writestr("stories/s1/assets/scene-01.webp", b"scene")
            with self.assertRaises(ValueError):
                build_seed_bundle.copy_stories_archive(root / "bundle", archive)
            unsafe = root / "unsafe.zip"
            with zipfile.ZipFile(unsafe, "w") as zf:
                zf.writestr("stories/../evil/story.json", "{}")
            with self.assertRaises(ValueError):
                build_seed_bundle.copy_stories_archive(root / "bundle", unsafe)

    def test_copy_toeic_archive_copies_packages_media_and_imports(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "toeic.zip"
            audio = b"audio-bytes"
            image = b"image-bytes"
            content = {
                "testId": "study4_6854",
                "title": "TOEIC LR Collection 1 Test 3",
                "audioAssetId": "toeic/toeic-lr-collection-1/toeic-lr-collection-1-test-3/audio/narration.mp3",
                "assets": [
                    {
                        "sourceId": "toeic/toeic-lr-collection-1/toeic-lr-collection-1-test-3/audio/narration.mp3",
                        "sha256": hashlib.sha256(audio).hexdigest(),
                    },
                    {
                        "sourceId": "toeic/toeic-lr-collection-1/toeic-lr-collection-1-test-3/images/q1.png",
                        "sha256": hashlib.sha256(image).hexdigest(),
                    },
                ],
            }
            base = "toeic/toeic-lr-collection-1/toeic-lr-collection-1-test-3"
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr(f"{base}/content.json", json.dumps(content))
                zf.writestr(f"{base}/audio/narration.mp3", audio)
                zf.writestr(f"{base}/images/q1.png", image)
            output = root / "bundle"
            imports = build_seed_bundle.copy_toeic_archive(output, archive)
            self.assertEqual(1, len(imports))
            self.assertEqual("toeic", imports[0].kind)
            self.assertEqual(
                "db/toeic/toeic-lr-collection-1/toeic-lr-collection-1-test-3/content.json",
                imports[0].path,
            )
            self.assertEqual("toeic-lr-collection-1-test-3", imports[0].slug)
            self.assertEqual("study4_6854", imports[0].source_key)
            self.assertTrue((output / imports[0].path).is_file())
            self.assertEqual(audio, (output / f"{base}/audio/narration.mp3").read_bytes())
            self.assertEqual(image, (output / f"{base}/images/q1.png").read_bytes())

    def test_copy_toeic_archive_rejects_asset_hash_mismatch(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            archive = root / "toeic.zip"
            content = {
                "testId": "study4_6854",
                "assets": [
                    {
                        "sourceId": "toeic/toeic-lr-collection-1/test-3/images/q1.png",
                        "sha256": "0" * 64,
                    }
                ],
                "audioAssetId": "toeic/toeic-lr-collection-1/test-3/audio/a.mp3",
            }
            base = "toeic/toeic-lr-collection-1/test-3"
            with zipfile.ZipFile(archive, "w") as zf:
                zf.writestr(f"{base}/content.json", json.dumps(content))
                zf.writestr(f"{base}/images/q1.png", b"image-bytes")
                zf.writestr(f"{base}/audio/a.mp3", b"audio-bytes")
            with self.assertRaises(ValueError):
                build_seed_bundle.copy_toeic_archive(root / "bundle", archive)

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
