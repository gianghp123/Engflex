import hashlib
import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import seed_local


class SeedLocalTests(unittest.TestCase):
    def test_ielts_category_maps_subtypes(self):
        self.assertEqual(
            "ielts-academic", seed_local.ielts_category("academic")["slug"]
        )
        general = seed_local.ielts_category("general_training")
        self.assertEqual("ielts-general", general["slug"])
        self.assertEqual("IELTS General Training", general["title"])
        self.assertEqual("general_training", general["sub_type"])

    def test_ielts_category_rejects_unknown_subtype(self):
        with self.assertRaises(ValueError):
            seed_local.ielts_category("unknown")

    def _ielts_seed(self, root: Path) -> tuple[Path, dict]:
        content = json.loads(seed_local.IELTS_SEED.read_text(encoding="utf-8"))
        path = root / "db/ielts/ielts-general/gt-ielts-collection-1-reading-test-1/content.json"
        path.parent.mkdir(parents=True)
        path.write_text(json.dumps(content), encoding="utf-8")
        return path, content

    def _fake_conn(self, existing):
        conn = mock.MagicMock()
        conn.execute.return_value.fetchall.return_value = existing
        return conn

    def test_seed_ielts_inserts_published_row(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._ielts_seed(Path(directory))
            conn = self._fake_conn([])
            with mock.patch.object(
                seed_local, "ensure_category", return_value="cat-id"
            ), mock.patch.object(seed_local.subprocess, "run"):
                seed_local.seed_ielts(
                    conn, True, seed_path=path, source_key="seed_ielts_gt-x"
                )
            insert = conn.execute.call_args_list[1].args
            self.assertIn("status", insert[0])
            self.assertIn("'published'", insert[0])
            self.assertEqual("cat-id", insert[1][0])
            self.assertEqual("seed_ielts_gt-x", insert[1][1])
            self.assertEqual(content["testId"], insert[1][2])

    def test_seed_ielts_updates_seed_owned_draft_to_new_content(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._ielts_seed(Path(directory))
            existing = [
                (
                    "exam-id",
                    content["testId"],
                    "seed_gt-reading-1",
                    {"old": True},
                    "draft",
                    "import",
                    "ielts-general",
                    content["title"],
                    "reading",
                    "general_training",
                )
            ]
            conn = self._fake_conn(existing)
            with mock.patch.object(
                seed_local, "ensure_category", return_value="cat-id"
            ), mock.patch.object(seed_local.subprocess, "run"):
                seed_local.seed_ielts(
                    conn, True, seed_path=path, source_key="seed_ielts_gt-x"
                )
            update = conn.execute.call_args_list[1].args
            self.assertIn("UPDATE exam_tests", update[0])
            self.assertIn("status = 'published'", update[0])
            self.assertEqual("exam-id", update[1][-1])
            self.assertEqual("seed_ielts_gt-x", update[1][1])

    def test_seed_ielts_skips_published_identical_seed_row(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._ielts_seed(Path(directory))
            existing = [
                (
                    "exam-id",
                    content["testId"],
                    "seed_ielts_gt-x",
                    content,
                    "published",
                    "import",
                    "ielts-general",
                    content["title"],
                    "reading",
                    "general_training",
                )
            ]
            conn = self._fake_conn(existing)
            with mock.patch.object(seed_local.subprocess, "run") as run:
                seed_local.seed_ielts(
                    conn, True, seed_path=path, source_key="seed_ielts_gt-x"
                )
            self.assertEqual(1, conn.execute.call_count)
            run.assert_not_called()

    def test_seed_ielts_refuses_overwriting_non_seed_content(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._ielts_seed(Path(directory))
            existing = [
                (
                    "exam-id",
                    content["testId"],
                    "admin:abc",
                    {"different": True},
                    "draft",
                    "admin",
                    "ielts-general",
                    content["title"],
                    "reading",
                    "general_training",
                )
            ]
            conn = self._fake_conn(existing)
            with self.assertRaises(SystemExit):
                seed_local.seed_ielts(
                    conn, True, seed_path=path, source_key="seed_ielts_gt-x"
                )

    def test_toeic_category_maps_archive_categories(self):
        self.assertEqual(
            "TOEIC LR Collection 1", seed_local.toeic_category("toeic-lr-collection-1")["title"]
        )
        ets = seed_local.toeic_category("ets-2024")
        self.assertEqual("ETS 2024", ets["title"])
        self.assertEqual("toeic", ets["type"])
        self.assertIsNone(ets["sub_type"])

    def test_toeic_category_rejects_unknown_category(self):
        with self.assertRaises(ValueError):
            seed_local.toeic_category("unknown")

    def _toeic_seed(self, root: Path) -> tuple[Path, dict]:
        content = {"testId": "toeic_2024_test_02", "title": "TOEIC 2024 Test 02"}
        path = root / "db/toeic/ets-2024/ets-2024-test-02/content.json"
        path.parent.mkdir(parents=True)
        path.write_text(json.dumps(content), encoding="utf-8")
        return path, content

    def test_seed_toeic_inserts_published_row(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._toeic_seed(Path(directory))
            conn = self._fake_conn([])
            with mock.patch.object(
                seed_local, "ensure_category", return_value="cat-id"
            ), mock.patch.object(seed_local.subprocess, "run"):
                seed_local.seed_toeic(
                    conn, True, seed_path=path, source_key="toeic_2024_test_02"
                )
            insert = conn.execute.call_args_list[1].args
            self.assertIn("INSERT INTO exam_tests", insert[0])
            self.assertIn("'published'", insert[0])
            self.assertEqual("cat-id", insert[1][0])
            self.assertEqual("toeic_2024_test_02", insert[1][1])
            self.assertEqual("ets-2024-test-02", insert[1][2])
            self.assertEqual(content["title"], insert[1][3])

    def test_seed_toeic_updates_seed_owned_draft_to_new_content(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._toeic_seed(Path(directory))
            existing = [
                (
                    "exam-id",
                    "ets-2024-test-02",
                    "toeic_2024_test_02",
                    {"old": True},
                    "draft",
                    "import",
                    "ets-2024",
                    content["title"],
                    None,
                    None,
                )
            ]
            conn = self._fake_conn(existing)
            with mock.patch.object(
                seed_local, "ensure_category", return_value="cat-id"
            ), mock.patch.object(seed_local.subprocess, "run"):
                seed_local.seed_toeic(
                    conn, True, seed_path=path, source_key="toeic_2024_test_02"
                )
            update = conn.execute.call_args_list[1].args
            self.assertIn("UPDATE exam_tests", update[0])
            self.assertIn("status = 'published'", update[0])
            self.assertEqual("exam-id", update[1][-1])
            self.assertEqual("toeic_2024_test_02", update[1][1])

    def test_seed_toeic_skips_published_identical_row(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._toeic_seed(Path(directory))
            existing = [
                (
                    "exam-id",
                    "ets-2024-test-02",
                    "toeic_2024_test_02",
                    content,
                    "published",
                    "import",
                    "ets-2024",
                    content["title"],
                    None,
                    None,
                )
            ]
            conn = self._fake_conn(existing)
            with mock.patch.object(seed_local.subprocess, "run") as run:
                seed_local.seed_toeic(
                    conn, True, seed_path=path, source_key="toeic_2024_test_02"
                )
            self.assertEqual(1, conn.execute.call_count)
            run.assert_not_called()

    def test_seed_toeic_refuses_overwriting_non_seed_content(self):
        with tempfile.TemporaryDirectory() as directory:
            path, content = self._toeic_seed(Path(directory))
            existing = [
                (
                    "exam-id",
                    "ets-2024-test-02",
                    "toeic_2024_test_02",
                    {"different": True},
                    "draft",
                    "admin",
                    "ets-2024",
                    content["title"],
                    None,
                    None,
                )
            ]
            conn = self._fake_conn(existing)
            with self.assertRaises(SystemExit):
                seed_local.seed_toeic(
                    conn, True, seed_path=path, source_key="toeic_2024_test_02"
                )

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
