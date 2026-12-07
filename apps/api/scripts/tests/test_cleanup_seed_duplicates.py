import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import cleanup_seed_duplicates
import seed_bundle


class CleanupTests(unittest.TestCase):
    def test_plan_deletes_only_unreferenced_crawl_files(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            # Bundle holds only the referenced file; the crawl root holds it
            # plus an unreferenced extra. build_manifest(bundle) is the
            # verified bundle; plan(manifest, crawl) must flag just the extra.
            bundle = root / "bundle"
            crawl = root / "crawl"
            (bundle / "study4/tests/1/media/audio/a.mp3").parent.mkdir(parents=True)
            (bundle / "study4/tests/1/media/audio/a.mp3").write_bytes(b"keep")
            (crawl / "study4/tests/1/media/audio/a.mp3").parent.mkdir(parents=True)
            (crawl / "study4/tests/1/media/audio/a.mp3").write_bytes(b"keep")
            (crawl / "study4/tests/1/cache/a.mp3").parent.mkdir(parents=True)
            (crawl / "study4/tests/1/cache/a.mp3").write_bytes(b"drop")
            manifest = seed_bundle.build_manifest(bundle, "b1", "abc")
            paths = cleanup_seed_duplicates.plan(manifest, crawl)
            self.assertEqual([crawl / "study4/tests/1/cache/a.mp3"], paths)

    def test_plan_refuses_to_delete_tracked_source(self):
        # Anchor to repo ROOT: a bare relative path resolves against CWD,
        # which is apps/api under pytest/CI, not the repo root.
        protected = cleanup_seed_duplicates.ROOT / "apps/api/data/stories/source_stories.json"
        with self.assertRaises(ValueError):
            cleanup_seed_duplicates.assert_safe(protected)

    def _write_manifest(self, root: Path) -> tuple[Path, Path, Path]:
        """Build a bundle with one file; return (manifest_path, bundle_dir, crawl_root)."""
        bundle = root / "bundle"
        crawl = root / "crawl"
        (bundle / "study4/tests/1/media/audio/a.mp3").parent.mkdir(parents=True)
        (bundle / "study4/tests/1/media/audio/a.mp3").write_bytes(b"keep")
        (crawl / "study4/tests/1/media/audio/a.mp3").parent.mkdir(parents=True)
        (crawl / "study4/tests/1/media/audio/a.mp3").write_bytes(b"keep")
        (crawl / "study4/tests/1/cache/a.mp3").parent.mkdir(parents=True)
        (crawl / "study4/tests/1/cache/a.mp3").write_bytes(b"drop")
        manifest = seed_bundle.build_manifest(bundle, "b1", "abc")
        manifest_path = root / "manifest.json"
        seed_bundle.write_manifest(manifest, manifest_path)
        return manifest_path, bundle, crawl

    def _run_cli(self, *extra: str, manifest: Path, bundle: Path, crawl: Path) -> subprocess.CompletedProcess[str]:
        script = Path(cleanup_seed_duplicates.__file__)
        return subprocess.run(
            [sys.executable, str(script), "--manifest", str(manifest),
             "--bundle-dir", str(bundle), "--crawl-root", str(crawl), *extra],
            capture_output=True,
            text=True,
        )

    def test_dry_run_flag_is_accepted_and_deletes_nothing(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest_path, bundle, crawl = self._write_manifest(root)
            target = crawl / "study4/tests/1/cache/a.mp3"
            proc = self._run_cli("--dry-run", manifest=manifest_path, bundle=bundle, crawl=crawl)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertIn("would delete 1 path(s)", proc.stdout)
            self.assertTrue(target.exists())

    def test_dry_run_and_apply_are_mutually_exclusive(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest_path, bundle, crawl = self._write_manifest(root)
            proc = self._run_cli("--dry-run", "--apply", manifest=manifest_path, bundle=bundle, crawl=crawl)
            self.assertEqual(proc.returncode, 2)
            self.assertTrue((crawl / "study4/tests/1/cache/a.mp3").exists())

    def test_refuses_manifest_whose_bundle_dir_does_not_verify(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest_path, bundle, crawl = self._write_manifest(root)
            (bundle / "study4/tests/1/media/audio/a.mp3").write_bytes(b"tampered")
            with self.assertRaises(ValueError):
                cleanup_seed_duplicates.load_verified_manifest(manifest_path, bundle)

    def test_cli_refuses_tampered_bundle(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            manifest_path, bundle, crawl = self._write_manifest(root)
            (bundle / "study4/tests/1/media/audio/a.mp3").write_bytes(b"tampered")
            proc = self._run_cli(manifest=manifest_path, bundle=bundle, crawl=crawl)
            self.assertNotEqual(proc.returncode, 0)
            self.assertTrue((crawl / "study4/tests/1/cache/a.mp3").exists())

    def test_remove_skips_missing_path(self):
        with tempfile.TemporaryDirectory() as directory:
            missing = Path(directory) / "gone.mp3"
            self.assertFalse(cleanup_seed_duplicates.remove(missing))

    def test_remove_deletes_file_and_dir(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            target = root / "drop.mp3"
            target.write_bytes(b"drop")
            subdir = root / "emptydir"
            subdir.mkdir()
            self.assertTrue(cleanup_seed_duplicates.remove(target))
            self.assertTrue(cleanup_seed_duplicates.remove(subdir))
            self.assertFalse(target.exists())
            self.assertFalse(subdir.exists())


if __name__ == "__main__":
    unittest.main()
