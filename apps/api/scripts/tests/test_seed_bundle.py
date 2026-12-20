import hashlib
import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import seed_bundle


def write(path: Path, data: bytes = b"x") -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)


class SeedBundleTests(unittest.TestCase):
    def test_target_for_story_asset_and_lesson_audio(self):
        self.assertEqual(
            seed_bundle.target_for("stories/too-big/assets/narration.mp3"),
            seed_bundle.SeedTarget(kind="runtime", bucket="stories", key="too-big/assets/narration.mp3"),
        )
        self.assertEqual(
            seed_bundle.target_for("lesson-audio/listening/a.mp3"),
            seed_bundle.SeedTarget(kind="runtime", bucket="lesson-audio", key="listening/a.mp3"),
        )
        self.assertEqual(
            seed_bundle.target_for("stories/too-big/story.json"),
            seed_bundle.SeedTarget(kind="seed", bucket=None, key=None),
        )
        self.assertEqual(
            seed_bundle.target_for("study4/tests/6854/media/audio/a.mp3"),
            seed_bundle.SeedTarget(kind="seed", bucket=None, key=None),
        )

    def test_target_for_rejects_unknown_layout(self):
        with self.assertRaises(ValueError):
            seed_bundle.target_for("secrets/token.txt")

    def test_manifest_round_trip(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(root / "stories/too-big/assets/narration.mp3", b"audio")
            write(root / "lesson-audio/listening/a.mp3", b"lesson")
            manifest = seed_bundle.build_manifest(root, "2026-12-05-abc1234", "abc1234")
            path = root / "manifest.json"
            seed_bundle.write_manifest(manifest, path)
            self.assertEqual(manifest, seed_bundle.read_manifest(path))
            self.assertEqual(2, len(manifest.objects))

    def test_manifest_derives_lexicon_import(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(root / "db/lexicon/vocabulary.json", b'[{"term":"run"}]')
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            self.assertEqual(
                [seed_bundle.SeedImport(kind="lexicon", path="db/lexicon/vocabulary.json")],
                [i for i in manifest.imports if i.kind == "lexicon"],
            )

    def test_manifest_derives_video_seed_import(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(root / "db/videos/seed_videos_parroto.sql", b"BEGIN;\nCOMMIT;\n")
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            self.assertEqual(
                [
                    seed_bundle.SeedImport(
                        kind="videos", path="db/videos/seed_videos_parroto.sql"
                    )
                ],
                [i for i in manifest.imports if i.kind == "videos"],
            )
            self.assertEqual(
                seed_bundle.SeedTarget(kind="seed", bucket=None, key=None),
                seed_bundle.target_for("db/videos/seed_videos_parroto.sql"),
            )

    def test_target_for_ielts_media_maps_to_runtime_bucket(self):
        self.assertEqual(
            seed_bundle.SeedTarget(
                kind="runtime", bucket="ielts", key="ielts-academic/t1/audio/a.mp3"
            ),
            seed_bundle.target_for("ielts/ielts-academic/t1/audio/a.mp3"),
        )

    def test_target_for_toeic_media_maps_to_runtime_bucket(self):
        self.assertEqual(
            seed_bundle.SeedTarget(
                kind="runtime", bucket="toeic", key="ets-2024/t2/audio/a.mp3"
            ),
            seed_bundle.target_for("toeic/ets-2024/t2/audio/a.mp3"),
        )
        self.assertEqual(
            seed_bundle.SeedTarget(kind="seed", bucket=None, key=None),
            seed_bundle.target_for("db/toeic/ets-2024/t2/content.json"),
        )

    def test_manifest_derives_toeic_archive_import(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(
                root / "db/toeic/ets-2024/ets-2024-test-02/content.json",
                json.dumps({"testId": "toeic_2024_test_02"}).encode(),
            )
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            self.assertEqual(
                [
                    seed_bundle.SeedImport(
                        kind="toeic",
                        path="db/toeic/ets-2024/ets-2024-test-02/content.json",
                        slug="ets-2024-test-02",
                        source_key="toeic_2024_test_02",
                    )
                ],
                [i for i in manifest.imports if i.kind == "toeic"],
            )

    def test_manifest_derives_ielts_archive_import(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(
                root / "db/ielts/ielts-general/gt-x/content.json",
                json.dumps({"testId": "gt-x"}).encode(),
            )
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            self.assertEqual(
                [
                    seed_bundle.SeedImport(
                        kind="ielts",
                        path="db/ielts/ielts-general/gt-x/content.json",
                        slug="gt-x",
                        source_key="seed_ielts_gt-x",
                    )
                ],
                [i for i in manifest.imports if i.kind == "ielts"],
            )

    def test_verify_rejects_tampered_bytes(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(root / "lesson-audio/listening/a.mp3", b"lesson")
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            write(root / "lesson-audio/listening/a.mp3", b"changed")
            with self.assertRaises(ValueError):
                seed_bundle.verify_manifest(root, manifest)

    def test_verify_rejects_traversal(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest = seed_bundle.SeedManifest(
                schema_version=1,
                bundle_id="b1",
                created_at="2026-12-05T00:00:00Z",
                git_commit="abc",
                objects=[
                    seed_bundle.SeedObject(
                        path="../outside.bin",
                        sha256=hashlib.sha256(b"x").hexdigest(),
                        size=1,
                        content_type="application/octet-stream",
                        target=seed_bundle.SeedTarget(kind="seed"),
                    )
                ],
                imports=[],
            )
            with self.assertRaises(ValueError):
                seed_bundle.verify_manifest(root, manifest)

    def test_manifest_json_is_stable(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(root / "lesson-audio/listening/a.mp3", b"lesson")
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            first = seed_bundle.to_json(manifest)
            second = seed_bundle.to_json(seed_bundle.from_json(json.loads(first)))
            self.assertEqual(first, second)

    def test_verify_rejects_retargeted_runtime_object(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            write(root / "lesson-audio/listening/a.mp3", b"lesson")
            manifest = seed_bundle.build_manifest(root, "b1", "abc")
            retargeted = seed_bundle.SeedManifest(
                schema_version=manifest.schema_version,
                bundle_id=manifest.bundle_id,
                created_at=manifest.created_at,
                git_commit=manifest.git_commit,
                objects=[
                    seed_bundle.SeedObject(
                        path=obj.path,
                        sha256=obj.sha256,
                        size=obj.size,
                        content_type=obj.content_type,
                        target=seed_bundle.SeedTarget(kind="seed"),
                    )
                    for obj in manifest.objects
                ],
                imports=list(manifest.imports),
            )
            with self.assertRaises(ValueError):
                seed_bundle.verify_manifest(root, retargeted)


if __name__ == "__main__":
    unittest.main()
