#!/usr/bin/env bash
# Seed content + media into the deployed Postgres + MinIO from the private
# seed bundle. Run AFTER `make deploy`: `make deploy-seed`.
# Every Terraform output is captured BEFORE the `cd apps/api` — terraform's
# relative -chdir path only resolves from the repo root.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

TF_DIR="infrastructure/environments/selfhost"

command -v terraform >/dev/null || { echo "ERROR: terraform not on PATH" >&2; exit 1; }
command -v uv >/dev/null || { echo "ERROR: uv not on PATH" >&2; exit 1; }

tf() { terraform -chdir="$TF_DIR" "$@"; }

echo "== capture outputs =="
# Plain HTTP by intent (tunnel-only + localhost): minio speaks http locally.
MINIO_ENDPOINT="http://$(tf output -raw minio_host)"
MINIO_ROOT_USER="$(tf output -raw minio_root_user)"
MINIO_ROOT_PASSWORD="$(tf output -raw minio_root_password)"
DATABASE_URL="$(tf output -raw postgres_public_url)"

# Buckets (lesson-audio, stories, toeic, ielts, engflex-seed) are bootstrapped
# by Terraform's minio-init; exact public-read policies are owned here by
# apply_media_policies (the single policy owner — no `mc anonymous` block).

echo "== media policies =="
cd "$REPO_ROOT/apps/api"
DATABASE_URL="$DATABASE_URL" \
MINIO_ENDPOINT="$MINIO_ENDPOINT" \
MINIO_ROOT_USER="$MINIO_ROOT_USER" \
MINIO_ROOT_PASSWORD="$MINIO_ROOT_PASSWORD" \
uv run --with minio --with python-dotenv --with "psycopg[binary]" --no-project \
  scripts/apply_media_policies.py

echo "== seed from bundle =="
DATABASE_URL="$DATABASE_URL" \
MINIO_ENDPOINT="$MINIO_ENDPOINT" \
MINIO_ROOT_USER="$MINIO_ROOT_USER" \
MINIO_ROOT_PASSWORD="$MINIO_ROOT_PASSWORD" \
uv run --with minio --with python-dotenv --with "psycopg[binary]" --with requests --with pillow --with mutagen --no-project \
  scripts/seed_from_bundle.py --bucket "${SEED_BUCKET:-engflex-seed}" --bundle "${SEED_BUNDLE:-latest}" --apply

echo "== probe media policies =="
# Fails the deploy when runtime JSON is publicly readable or media is not.
uv run --with minio --with python-dotenv --no-project \
  scripts/check_media_policies.py --endpoint "$MINIO_ENDPOINT" --samples ../../infrastructure/seed/policy-samples.json

echo "seed complete from bundle ${SEED_BUNDLE:-latest}"
