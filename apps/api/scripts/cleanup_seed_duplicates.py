"""Delete local duplicates only after a verified seed bundle contains them."""

from __future__ import annotations

import argparse
import shutil
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import seed_bundle

ROOT = Path(__file__).resolve().parents[3]
PROTECTED = (
    "apps/api/data/stories/source_stories.json",
    "apps/api/data/stories/translations_vi.json",
    "apps/api/data/exams/gt-reading-1.json",
    "apps/web/public/audio/minimal-pairs",
    "tests/e2e/fixtures",
    "apps/api/internal/database/migrations",
)


def assert_safe(path: Path) -> None:
    resolved = path.resolve()
    for protected in PROTECTED:
        if resolved == (ROOT / protected).resolve() or resolved.is_relative_to((ROOT / protected).resolve()):
            raise ValueError(f"refusing to delete protected path: {path}")


def load_verified_manifest(manifest_path: Path, bundle_dir: Path):
    """Read a manifest and verify every byte against the bundle directory.

    The deletion plan is derived from the returned manifest only, so an
    unverified or tampered manifest can never select files for deletion.
    """
    manifest = seed_bundle.read_manifest(manifest_path)
    seed_bundle.verify_manifest(bundle_dir, manifest)
    return manifest


def plan(manifest, crawl_root: Path) -> list[Path]:
    keep = {obj.path for obj in manifest.objects if obj.path.startswith("study4/")}
    deletions = []
    for path in sorted(crawl_root.rglob("*")):
        if not path.is_file():
            continue
        relative = path.relative_to(crawl_root).as_posix()
        if relative.startswith("study4/") and relative not in keep:
            assert_safe(path)
            deletions.append(path)
    return deletions


def remove(path: Path) -> bool:
    """Delete one planned path; skip it when already missing."""
    if not path.exists():
        print(f"skipping missing path: {path}")
        return False
    if path.is_dir():
        shutil.rmtree(path)
    else:
        path.unlink()
    return True


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--manifest", type=Path, required=True)
    parser.add_argument(
        "--bundle-dir",
        type=Path,
        required=True,
        help="bundle tree the manifest is verified against before planning deletions",
    )
    parser.add_argument("--crawl-root", type=Path, default=ROOT / "docs/crawl")
    parser.add_argument("--legacy-stories", action="store_true")
    parser.add_argument("--include-pipeline-output", action="store_true")
    parser.add_argument("--include-dist", action="store_true")
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="print the plan without deleting (the default unless --apply)",
    )
    parser.add_argument("--apply", action="store_true")
    args = parser.parse_args()
    if args.dry_run and args.apply:
        parser.error("--dry-run and --apply are mutually exclusive")
    manifest = load_verified_manifest(args.manifest, args.bundle_dir)
    deletions = plan(manifest, args.crawl_root)
    if args.legacy_stories:
        deletions += [ROOT / "apps/web/public/audio/stories", ROOT / "apps/api/data/stories/audio"]
    if args.include_pipeline_output:
        deletions.append(ROOT / "scripts/toeic_pipeline/output")
    if args.include_dist:
        deletions.append(ROOT / "apps/web/dist")
    for path in deletions:
        assert_safe(path)
        print(path)
    if not args.apply:
        print(f"would delete {len(deletions)} path(s); rerun with --apply")
        return
    removed = 0
    for path in deletions:
        if remove(path):
            removed += 1
    print(f"deleted {removed} path(s)")


if __name__ == "__main__":
    main()
