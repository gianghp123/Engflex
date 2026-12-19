import hashlib
import json
import sys
import tempfile
import unittest
from pathlib import Path
from unittest import mock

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
    def _latest(self, bundle: str, sha: str) -> bytes:
        return json.dumps({"bundle": bundle, "manifestSha256": sha}).encode()

    def test_resolve_latest(self):
        client = FakeClient()
        sha = "a" * 64
        client.objects[("engflex-seed", "latest.json")] = self._latest("bundles/b1", sha)
        self.assertEqual(
            ("bundles/b1/", sha),
            seed_from_bundle.resolve_bundle(client, "engflex-seed", "latest"),
        )

    def test_resolve_explicit_ref_has_no_pointer_hash(self):
        client = FakeClient()
        self.assertEqual(
            ("bundles/b1/", None),
            seed_from_bundle.resolve_bundle(client, "engflex-seed", "b1"),
        )

    def test_resolve_rejects_absolute_pointer(self):
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = self._latest("/etc/passwd", "a" * 64)
        with self.assertRaises(ValueError):
            seed_from_bundle.resolve_bundle(client, "engflex-seed", "latest")

    def test_resolve_rejects_non_bundle_prefix(self):
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = self._latest("other/b1", "a" * 64)
        with self.assertRaises(ValueError):
            seed_from_bundle.resolve_bundle(client, "engflex-seed", "latest")

    def test_resolve_rejects_missing_manifest_hash(self):
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = b'{"bundle":"bundles/b1"}'
        with self.assertRaises(ValueError):
            seed_from_bundle.resolve_bundle(client, "engflex-seed", "latest")

    def _seed_client(self, root: Path, prefix: str) -> FakeClient:
        client = FakeClient()
        manifest = seed_bundle.build_manifest(root, "b1", "abc")
        seed_bundle.write_manifest(manifest, root / "manifest.json")
        for path in sorted(root.rglob("*")):
            if path.is_file():
                client.objects[("engflex-seed", prefix + path.relative_to(root).as_posix())] = path.read_bytes()
        return client

    def test_download_rejects_manifest_hash_mismatch(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "lesson-audio/listening/a.mp3").parent.mkdir(parents=True)
            (root / "lesson-audio/listening/a.mp3").write_bytes(b"data")
            client = self._seed_client(root, "bundles/b1/")
            dest = Path(directory) / "dest"
            dest.mkdir()
            with self.assertRaises(ValueError):
                seed_from_bundle.download_bundle(
                    client, "engflex-seed", "bundles/b1/", dest, expected_sha256="b" * 64
                )

    def test_download_accepts_matching_manifest_hash(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "lesson-audio/listening/a.mp3").parent.mkdir(parents=True)
            (root / "lesson-audio/listening/a.mp3").write_bytes(b"data")
            client = self._seed_client(root, "bundles/b1/")
            expected = hashlib.sha256((root / "manifest.json").read_bytes()).hexdigest()
            dest = Path(directory) / "dest"
            dest.mkdir()
            manifest = seed_from_bundle.download_bundle(
                client, "engflex-seed", "bundles/b1/", dest, expected_sha256=expected
            )
            self.assertEqual(1, len(manifest.objects))

    def test_download_rejects_traversal(self):
        client = FakeClient()
        client.objects[("engflex-seed", "bundles/b1/../evil")] = b"x"
        with tempfile.TemporaryDirectory() as directory, self.assertRaises(ValueError):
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

    def test_verify_runtime_objects_passes_after_copy(self):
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
            seed_from_bundle.verify_runtime_objects(client, manifest, {"lesson-audio"})

    def test_verify_runtime_objects_rejects_missing_target(self):
        manifest = story_audio_manifest()
        client = FakeClient()
        with self.assertRaises(ValueError):
            seed_from_bundle.verify_runtime_objects(client, manifest, {"lesson-audio"})

    def test_verify_runtime_objects_rejects_tampered_target(self):
        manifest = story_audio_manifest()
        client = FakeClient()
        client.objects[("lesson-audio", "listening/a.mp3")] = b"fedcba9876543210"
        # size matches the manifest (16 bytes) but the hash does not
        with self.assertRaises(ValueError):
            seed_from_bundle.verify_runtime_objects(client, manifest, {"lesson-audio"})


def story_audio_manifest():
    return seed_bundle.SeedManifest(
        schema_version=seed_bundle.SCHEMA_VERSION,
        bundle_id="b1",
        created_at="2026-12-05T00:00:00+00:00",
        git_commit="abc",
        objects=[
            seed_bundle.SeedObject(
                path="lesson-audio/listening/a.mp3",
                sha256=hashlib.sha256(b"0123456789abcdef").hexdigest(),
                size=16,
                content_type="audio/mpeg",
                target=seed_bundle.SeedTarget(
                    kind="runtime", bucket="lesson-audio", key="listening/a.mp3"
                ),
            )
        ],
        imports=[],
    )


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


class CountConn:
    def __init__(self, exams: int, stories: int):
        self.row = (exams, stories)

    def execute(self, sql: str):
        return self

    def fetchone(self):
        return self.row


def make_bundle(root: Path, bundle_id: str = "b1") -> seed_bundle.SeedManifest:
    manifest = seed_bundle.build_manifest(root, bundle_id, "abc")
    seed_bundle.write_manifest(manifest, root / "manifest.json")
    return manifest


class BootstrapTests(unittest.TestCase):
    def test_bootstrap_skips_when_content_and_pointer_exist(self):
        conn = CountConn(6, 4)
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = b"{}"
        self.assertFalse(
            seed_from_bundle.bootstrap_needed(conn, client, "engflex-seed")
        )

    def test_bootstrap_needed_when_exams_empty(self):
        conn = CountConn(0, 4)
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = b"{}"
        self.assertTrue(
            seed_from_bundle.bootstrap_needed(conn, client, "engflex-seed")
        )

    def test_bootstrap_needed_when_stories_empty(self):
        conn = CountConn(6, 0)
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = b"{}"
        self.assertTrue(
            seed_from_bundle.bootstrap_needed(conn, client, "engflex-seed")
        )

    def test_bootstrap_needed_when_pointer_missing(self):
        conn = CountConn(6, 4)
        client = FakeClient()
        self.assertTrue(
            seed_from_bundle.bootstrap_needed(conn, client, "engflex-seed")
        )

    def test_ensure_bundle_noop_when_pointer_exists(self):
        client = FakeClient()
        client.objects[("engflex-seed", "latest.json")] = b"{}"
        with mock.patch.object(
            seed_from_bundle.upload_seed_bundle, "upload_bundle"
        ) as upload:
            seed_from_bundle.ensure_bundle(
                client, "engflex-seed", "latest", None, apply=True
            )
        upload.assert_not_called()

    def test_ensure_bundle_noop_when_explicit_bundle_exists(self):
        client = FakeClient()
        client.objects[("engflex-seed", "bundles/b1/manifest.json")] = b"{}"
        with mock.patch.object(
            seed_from_bundle.upload_seed_bundle, "upload_bundle"
        ) as upload:
            seed_from_bundle.ensure_bundle(
                client, "engflex-seed", "b1", None, apply=True
            )
        upload.assert_not_called()

    def test_ensure_bundle_uploads_local_bundle_for_latest(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            make_bundle(root)
            client = FakeClient()
            with mock.patch.object(
                seed_from_bundle.upload_seed_bundle, "ensure_private_bucket"
            ) as ensure, mock.patch.object(
                seed_from_bundle.upload_seed_bundle, "upload_bundle"
            ) as upload:
                seed_from_bundle.ensure_bundle(
                    client, "engflex-seed", "latest", root, apply=True
                )
            ensure.assert_called_once_with(client, "engflex-seed")
            upload.assert_called_once_with(client, root, "engflex-seed", "b1")

    def test_ensure_bundle_requires_local_bundle_when_missing(self):
        client = FakeClient()
        with tempfile.TemporaryDirectory() as directory, self.assertRaises(SystemExit):
            seed_from_bundle.ensure_bundle(
                client, "engflex-seed", "latest", Path(directory), apply=True
            )

    def test_ensure_bundle_explicit_ref_uses_matching_local_bundle(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            make_bundle(root, "b1")
            client = FakeClient()
            with mock.patch.object(
                seed_from_bundle.upload_seed_bundle, "ensure_private_bucket"
            ), mock.patch.object(
                seed_from_bundle.upload_seed_bundle, "upload_bundle"
            ) as upload:
                seed_from_bundle.ensure_bundle(
                    client, "engflex-seed", "b1", root, apply=True
                )
            upload.assert_called_once_with(client, root, "engflex-seed", "b1")

    def test_ensure_bundle_rejects_mismatched_local_bundle_for_explicit_ref(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            make_bundle(root, "b2")
            client = FakeClient()
            with self.assertRaises(SystemExit):
                seed_from_bundle.ensure_bundle(
                    client, "engflex-seed", "b1", root, apply=True
                )

    def test_ensure_bundle_dry_run_never_uploads(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            make_bundle(root)
            client = FakeClient()
            with mock.patch.object(
                seed_from_bundle.upload_seed_bundle, "upload_bundle"
            ) as upload, self.assertRaises(SystemExit):
                seed_from_bundle.ensure_bundle(
                    client, "engflex-seed", "latest", root, apply=False
                )
            upload.assert_not_called()


def lexicon_manifest():
    return seed_bundle.SeedManifest(
        schema_version=seed_bundle.SCHEMA_VERSION,
        bundle_id="b1",
        created_at="2026-12-05T00:00:00+00:00",
        git_commit="abc",
        objects=[
            seed_bundle.SeedObject(
                path="db/lexicon/vocabulary.json",
                sha256=hashlib.sha256(b"[]").hexdigest(),
                size=2,
                content_type="application/json",
                target=seed_bundle.SeedTarget(kind="seed"),
            )
        ],
        imports=[
            seed_bundle.SeedImport(kind="lexicon", path="db/lexicon/vocabulary.json")
        ],
    )


class PlanLexiconTests(unittest.TestCase):
    def test_plan_includes_lexicon_import_when_only(self):
        planned = seed_from_bundle.plan(FakeConn(), lexicon_manifest(), {"lexicon"}, False)
        self.assertEqual(
            ["db/lexicon/vocabulary.json"], [i.path for i in planned["lexicon"]]
        )

    def test_plan_excludes_lexicon_unless_only(self):
        planned = seed_from_bundle.plan(
            FakeConn(), lexicon_manifest(), {"toeic", "stories", "ielts", "lesson-audio"}, False
        )
        self.assertEqual([], planned["lexicon"])

    def test_default_only_covers_lexicon(self):
        self.assertIn("lexicon", seed_from_bundle.DEFAULT_ONLY.split(","))


class RunLexiconTests(unittest.TestCase):
    def _bundle_dir(self, root: Path, rows: list[dict]) -> Path:
        payload = root / "db/lexicon/vocabulary.json"
        payload.parent.mkdir(parents=True, exist_ok=True)
        payload.write_text(json.dumps(rows), encoding="utf-8")
        return root

    def test_run_lexicon_applies_bundle_rows(self):
        rows = [{"term": "run", "definition": "move fast on foot", "details": {"ipa": "ɹʌn"}}]
        with tempfile.TemporaryDirectory() as directory:
            root = self._bundle_dir(Path(directory), rows)
            item = seed_bundle.SeedImport(kind="lexicon", path="db/lexicon/vocabulary.json")
            conn = mock.Mock()
            with mock.patch.object(seed_from_bundle.seed_lexicon, "apply_rows") as apply_rows:
                seed_from_bundle.run_lexicon(conn, root, [item], apply=True)
            apply_rows.assert_called_once_with(conn, rows)

    def test_run_lexicon_dry_run_never_applies(self):
        with tempfile.TemporaryDirectory() as directory:
            root = self._bundle_dir(Path(directory), [])
            item = seed_bundle.SeedImport(kind="lexicon", path="db/lexicon/vocabulary.json")
            with mock.patch.object(seed_from_bundle.seed_lexicon, "apply_rows") as apply_rows:
                seed_from_bundle.run_lexicon(mock.Mock(), root, [item], apply=False)
            apply_rows.assert_not_called()

    def test_run_lexicon_noops_without_items(self):
        with mock.patch.object(seed_from_bundle.seed_lexicon, "apply_rows") as apply_rows:
            seed_from_bundle.run_lexicon(mock.Mock(), Path("/tmp/nowhere"), [], apply=True)
        apply_rows.assert_not_called()


def video_manifest():
    return seed_bundle.SeedManifest(
        schema_version=seed_bundle.SCHEMA_VERSION,
        bundle_id="b1",
        created_at="2026-12-05T00:00:00+00:00",
        git_commit="abc",
        objects=[
            seed_bundle.SeedObject(
                path="db/videos/seed_videos_parroto.sql",
                sha256="x",
                size=4,
                content_type="application/sql",
                target=seed_bundle.SeedTarget(kind="seed"),
            )
        ],
        imports=[
            seed_bundle.SeedImport(
                kind="videos", path="db/videos/seed_videos_parroto.sql"
            )
        ],
    )


class VideoSeedTests(unittest.TestCase):
    SQL = """BEGIN;
-- comment with ; inside
INSERT INTO video_categories (id, slug) VALUES
  ('c1', 'cats; and more'),
  ('c2', 'other');
INSERT INTO video_exercises (id, title) VALUES
  ('e1', 'Hello, (world) ''quoted''; here');
INSERT INTO video_transcripts (id, content) VALUES
  ('t1', 'line one'), ('t2', 'line ); two');
COMMIT;
"""

    def test_default_only_covers_videos(self):
        self.assertIn("videos", seed_from_bundle.DEFAULT_ONLY.split(","))

    def test_plan_includes_videos_when_only(self):
        planned = seed_from_bundle.plan(
            FakeConn(), video_manifest(), {"videos"}, False
        )
        self.assertEqual(
            ["db/videos/seed_videos_parroto.sql"],
            [i.path for i in planned["videos"]],
        )

    def test_plan_excludes_videos_when_not_only(self):
        planned = seed_from_bundle.plan(
            FakeConn(), video_manifest(), {"toeic", "stories"}, False
        )
        self.assertEqual([], planned["videos"])

    def test_run_videos_executes_sql_when_apply_and_not_present(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            payload = root / "db/videos/seed_videos_parroto.sql"
            payload.parent.mkdir(parents=True)
            payload.write_text(self.SQL, encoding="utf-8")
            item = seed_bundle.SeedImport(
                kind="videos", path="db/videos/seed_videos_parroto.sql"
            )
            conn = mock.Mock()
            cursor = mock.Mock()
            cursor.fetchone.return_value = (0, 0, 0)
            conn.execute.return_value = cursor
            seed_from_bundle.run_videos(conn, root, [item], apply=True)
            self.assertEqual(2, conn.execute.call_count)
            self.assertEqual(self.SQL, conn.execute.call_args_list[1].args[0])

    def test_run_videos_skips_when_catalog_matches_bundle_counts(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            payload = root / "db/videos/seed_videos_parroto.sql"
            payload.parent.mkdir(parents=True)
            payload.write_text(self.SQL, encoding="utf-8")
            item = seed_bundle.SeedImport(
                kind="videos", path="db/videos/seed_videos_parroto.sql"
            )
            conn = mock.Mock()
            cursor = mock.Mock()
            cursor.fetchone.return_value = (2, 1, 2)
            conn.execute.return_value = cursor
            seed_from_bundle.run_videos(conn, root, [item], apply=True)
            self.assertEqual(1, conn.execute.call_count)

    def test_run_videos_dry_run_never_executes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            payload = root / "db/videos/seed_videos_parroto.sql"
            payload.parent.mkdir(parents=True)
            payload.write_text(self.SQL, encoding="utf-8")
            item = seed_bundle.SeedImport(
                kind="videos", path="db/videos/seed_videos_parroto.sql"
            )
            conn = mock.Mock()
            seed_from_bundle.run_videos(conn, root, [item], apply=False)
            conn.execute.assert_not_called()


class RunIeltsTests(unittest.TestCase):
    def test_run_ielts_forwards_bundle_path_and_source_key(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            payload = root / "db/ielts/ielts-general/gt-x/content.json"
            payload.parent.mkdir(parents=True)
            payload.write_text("{}", encoding="utf-8")
            item = seed_bundle.SeedImport(
                kind="ielts",
                path="db/ielts/ielts-general/gt-x/content.json",
                slug="gt-x",
                source_key="seed_ielts_gt-x",
            )
            conn = mock.Mock()
            with mock.patch.object(
                seed_from_bundle.seed_local, "seed_ielts"
            ) as seed_ielts:
                seed_from_bundle.run_ielts(conn, root, [item], apply=True)
            seed_ielts.assert_called_once_with(
                conn, True, seed_path=payload, source_key="seed_ielts_gt-x"
            )


class RunToeicTests(unittest.TestCase):
    def test_run_toeic_ensures_category_before_import(self):
        item = seed_bundle.SeedImport(
            kind="toeic",
            path="study4/tests/6854",
            slug="toeic-lr-collection-1-test-3",
            source_key="study4_6854",
        )
        conn = mock.Mock()
        with mock.patch.object(
            seed_from_bundle.seed_local, "ensure_category"
        ) as ensure, mock.patch.object(
            seed_from_bundle.subprocess, "run"
        ) as run:
            seed_from_bundle.run_toeic(
                conn, Path("/tmp/bundle"), [item], apply=True
            )
        ensure.assert_called_once_with(
            conn, seed_from_bundle.seed_local.TOEIC_CATEGORY, True
        )
        run.assert_called_once()

    def test_run_toeic_seeds_archive_items_without_legacy_import(self):
        item = seed_bundle.SeedImport(
            kind="toeic",
            path="db/toeic/ets-2024/ets-2024-test-02/content.json",
            slug="ets-2024-test-02",
            source_key="toeic_2024_test_02",
        )
        conn = mock.Mock()
        with mock.patch.object(
            seed_from_bundle.seed_local, "seed_toeic"
        ) as seed_toeic, mock.patch.object(
            seed_from_bundle.subprocess, "run"
        ) as run:
            seed_from_bundle.run_toeic(
                conn, Path("/tmp/bundle"), [item], apply=True
            )
        seed_toeic.assert_called_once_with(
            conn,
            True,
            seed_path=Path(
                "/tmp/bundle/db/toeic/ets-2024/ets-2024-test-02/content.json"
            ),
            source_key="toeic_2024_test_02",
        )
        run.assert_not_called()

    def test_plan_keeps_toeic_archive_items_for_upsert(self):
        manifest = seed_bundle.SeedManifest(
            schema_version=seed_bundle.SCHEMA_VERSION,
            bundle_id="b1",
            created_at="2026-12-05T00:00:00+00:00",
            git_commit="abc",
            objects=[],
            imports=[
                seed_bundle.SeedImport(
                    kind="toeic",
                    path="db/toeic/ets-2024/ets-2024-test-02/content.json",
                    slug="ets-2024-test-02",
                    source_key="toeic_2024_test_02",
                )
            ],
        )
        planned = seed_from_bundle.plan(FakeConn(), manifest, {"toeic"}, False)
        self.assertEqual(
            ["db/toeic/ets-2024/ets-2024-test-02/content.json"],
            [item.path for item in planned["toeic"]],
        )


class PlanOnlyTests(unittest.TestCase):
    def test_default_only_plans_stories(self):
        only = {"toeic", "stories", "ielts", "lesson-audio"}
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
