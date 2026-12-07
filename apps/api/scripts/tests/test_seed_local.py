import hashlib
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import seed_local


class SeedLocalTests(unittest.TestCase):
    def test_translations_match_bundled_stories(self):
        sources = json.loads(seed_local.STORY_SOURCE.read_text(encoding="utf-8"))
        translations = json.loads(
            seed_local.STORY_TRANSLATIONS.read_text(encoding="utf-8")
        )
        self.assertEqual({story["slug"] for story in sources}, set(translations))
        for story in sources:
            translated = translations[story["slug"]]
            self.assertTrue(translated["title"].strip())
            self.assertEqual(len(story["sentences"]), len(translated["sentences"]))
            self.assertTrue(all(text.strip() for text in translated["sentences"]))

    def test_bundled_ielts_seed_shape(self):
        content = json.loads(seed_local.IELTS_SEED.read_text(encoding="utf-8"))
        self.assertEqual("gt-ielts-collection-1-reading-test-1", content["testId"])
        self.assertEqual("reading", content["skill"])
        self.assertEqual("general_training", content["subType"])
        questions = [
            question
            for section in content["sections"]
            for group in section["questionGroups"]
            for question in group["questions"]
        ]
        self.assertEqual(40, len(questions))
        self.assertEqual(
            list(range(1, 41)), [question["questionNumber"] for question in questions]
        )

    def test_package_missing_assets(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "database-named").mkdir()
            (root / "present.bin").write_bytes(b"x")
            (root / "database-named/source-manifest.json").write_text(
                json.dumps(
                    {
                        "assets": [
                            {"localPath": "present.bin"},
                            {"localPath": "missing.bin"},
                            {"sha256": "abc"},
                        ]
                    }
                ),
                encoding="utf-8",
            )
            self.assertEqual(
                ["missing.bin", "abc"], seed_local.package_missing_assets(root)
            )

    def test_normalize_run_files_restores_crlf_hashes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "database-named").mkdir()
            (root / "runs/run1").mkdir(parents=True)
            lf = b'{"answer": 1}\n'
            crlf = lf.replace(b"\n", b"\r\n")
            (root / "runs/run1/export.json").write_bytes(lf)
            (root / "runs/run1/audio-alignment.json").write_bytes(lf)
            (root / "database-named/source-manifest.json").write_text(
                json.dumps(
                    {
                        "runId": "run1",
                        "exportFileSha256": hashlib.sha256(crlf).hexdigest(),
                        "alignmentFileSha256": hashlib.sha256(crlf).hexdigest(),
                    }
                ),
                encoding="utf-8",
            )
            seed_local.normalize_run_files(root)
            self.assertEqual(crlf, (root / "runs/run1/export.json").read_bytes())
            self.assertEqual(
                crlf, (root / "runs/run1/audio-alignment.json").read_bytes()
            )

    def test_published_story_rows_maps_fields(self):
        published = {
            "slug": "too-big-too-small",
            "title": "Too Big! Too Small!",
            "titleVietnamese": "Quá to! Quá nhỏ!",
            "cefrLevel": "A1",
            "topic": "general",
            "thumbnailUrl": "/api/media/stories/too-big/assets/cover.jpg",
            "audioUrl": "/api/media/stories/too-big/assets/narration.mp3",
            "duration": 123.4,
            "sentences": [
                {
                    "sequence": 1,
                    "englishText": "Hello.",
                    "vietnameseText": "Xin chào.",
                    "imageUrl": None,
                    "startTimestamp": 0.0,
                    "endTimestamp": 1.2,
                }
            ],
        }
        story, sentences = seed_local.published_story_rows(published)
        self.assertEqual("too-big-too-small", story["slug"])
        self.assertEqual("A1", story["cefr_level"])
        self.assertEqual(1, len(sentences))
        self.assertEqual(1, sentences[0]["sequence"])
        self.assertEqual("Hello.", sentences[0]["english_text"])

    def test_published_story_rows_rejects_empty_sentences(self):
        with self.assertRaises(ValueError):
            seed_local.published_story_rows({"slug": "x", "title": "X", "sentences": []})

    def _valid_published(self):
        return {
            "slug": "too-big-too-small",
            "title": "Too Big! Too Small!",
            "audioUrl": "/api/media/stories/too-big/assets/narration.mp3",
            "duration": 123.4,
            "sentences": [
                {"englishText": "Hello.", "startTimestamp": 0.0, "endTimestamp": 1.2}
            ],
        }

    def test_published_story_rows_rejects_bool_duration(self):
        published = self._valid_published()
        published["duration"] = True
        with self.assertRaises(ValueError):
            seed_local.published_story_rows(published)

    def test_published_story_rows_rejects_missing_audio_url(self):
        published = self._valid_published()
        del published["audioUrl"]
        with self.assertRaises(ValueError):
            seed_local.published_story_rows(published)

    def test_published_story_rows_rejects_bad_sentence_fields(self):
        for sentences in (
            [{"startTimestamp": 0.0, "endTimestamp": 1.0}],
            [{"englishText": "Hi.", "startTimestamp": True, "endTimestamp": 1.0}],
            [{"englishText": "Hi.", "startTimestamp": 2.0, "endTimestamp": 1.0}],
            ["not-a-dict"],
        ):
            published = self._valid_published()
            published["sentences"] = sentences
            with self.assertRaises(ValueError, msg=str(sentences)):
                seed_local.published_story_rows(published)


if __name__ == "__main__":
    unittest.main()
