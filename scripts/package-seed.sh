#!/usr/bin/env bash
# Build the shareable local seed package: ./seed/ folder + ./seed.zip.
# Pulls TOEIC/IELTS/stories/videos from local source archives and
# lesson-audio from the local MinIO bucket via build_seed_bundle.py. The
# lexicon is excluded on purpose: prepare.sh builds it from public
# WordNet/CMUdict/EN-VI downloads when applying the package.
#
# Usage: ./scripts/package-seed.sh
# Overrides: SEED_PACKAGE_DIR, SEED_PACKAGE_ZIP, SEED_BUNDLE_ID
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
OUT="${SEED_PACKAGE_DIR:-$ROOT/seed}"
ZIP="${SEED_PACKAGE_ZIP:-$ROOT/seed.zip}"
BUNDLE_ID="${SEED_BUNDLE_ID:-$(date -u +%Y-%m-%d-%H%M%S)-$(git -C "$ROOT" rev-parse --short=12 HEAD)}"

echo "building seed package at $OUT (bundle $BUNDLE_ID)"
rm -rf "$OUT" "$ZIP"
(
  cd "$ROOT/apps/api"
  uv run --with minio --with python-dotenv --with "psycopg[binary]" \
    --with requests --with pillow --with mutagen \
    scripts/build_seed_bundle.py \
    --output "$OUT" \
    --bundle-id "$BUNDLE_ID" \
    --allow-incomplete \
    --skip lexicon
)

echo "zipping $OUT -> $ZIP"
python3 - "$OUT" "$ZIP" <<'PY'
import sys
import zipfile
from pathlib import Path

bundle_dir = Path(sys.argv[1])
zip_path = Path(sys.argv[2])
tmp = zip_path.with_suffix(zip_path.suffix + ".tmp")
count = 0
with zipfile.ZipFile(tmp, "w", compression=zipfile.ZIP_DEFLATED, compresslevel=1) as archive:
    for path in sorted(bundle_dir.rglob("*")):
        if not path.is_file():
            continue
        archive.write(path, path.relative_to(bundle_dir).as_posix())
        count += 1
tmp.replace(zip_path)
size_mib = zip_path.stat().st_size / (1 << 20)
print(f"wrote {zip_path} ({count} files, {size_mib:.1f} MiB)")
PY
