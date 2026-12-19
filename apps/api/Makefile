MIGRATIONS_DIR ?= internal/database/migrations

# Default DATABASE_URL from apps/api/.env so goose works without exporting it
# by hand. `?=` — NOT `include .env` — is the load-bearing part: a makefile
# assignment overrides the environment, so `include` would let the .env value
# clobber a real DATABASE_URL (the e2e suite migrates a dedicated database and
# was silently migrating the dev one). Missing file is fine (CI passes env).
ifneq (,$(wildcard .env))
	ENV_VARS := $(subst $(newline), ,$(file < .env))
	PARSED_DB_URL := $(patsubst DATABASE_URL=%,%,$(filter DATABASE_URL=%,$(ENV_VARS)))
	DATABASE_URL ?= $(strip $(firstword $(PARSED_DB_URL)))
endif

SEED_DEPS := --with minio --with python-dotenv --with "psycopg[binary]" --with requests --with pillow --with mutagen
BUNDLE_ID ?= $(shell date -u +%Y-%m-%d-%H%M%S)-$(shell git rev-parse --short=12 HEAD)
BUNDLE_DIR ?= ../../tmp/engflex-seed-bundle

.PHONY: migration-create migration-up migration-down migration-status migration-reset mocks contracts swagger seed-audio seed-ipa seed-stories seed-bundle seed-upload seed-local seed-local-dry seed-clean pronounce-image pronounce-warm minimal-pair-audio import-toeic-local run

# usage: make migration-create name=your_migration_name
migration-create:
	@goose -dir $(MIGRATIONS_DIR) create $(name) sql

migration-up:
	@goose -dir $(MIGRATIONS_DIR) -allow-missing postgres "$(DATABASE_URL)" up

migration-down:
	@goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" down

migration-status:
	@goose -dir $(MIGRATIONS_DIR) postgres "$(DATABASE_URL)" status

# Wipe the schema instead of replaying every down migration: seed/content rows
# legitimately violate the old down-migration constraints, while reset only
# needs an empty database for the next migration-up.
migration-reset:
	@psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -c 'DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public;'

# regenerate repository mocks (see .mockery.yaml)
mocks:
	@mockery

# regenerate TypeScript contracts in packages/contracts (see tygo.yaml)
contracts:
	@tygo generate
	@node ../../packages/contracts/scripts/gen-enum-values.mjs

eval:
	go test ./internal/eval/... -count=1 -v

# regenerate swagger docs in docs/ (served at /swagger/*any)
swagger:
	@swag init -g cmd/server/main.go

# Backfill IPA for curated vocabulary (needs migrated DB; keyless provider).
# Usage: make seed-ipa [DRY=1] [LIMIT=5]
seed-ipa:
	@go run ./cmd/seed-ipa $(if $(DRY),-dry-run,) $(if $(LIMIT),-limit $(LIMIT),)

# Generate + upload lesson audio (needs db migrated and minio up).
seed-audio:
	@uv run --with edge-tts --with minio --with "psycopg[binary]" --with python-dotenv scripts/seed_audio.py

# Seed the preinstalled dictionary from WordNet + CMUdict (dry-run; writes nothing).
seed-lexicon:
	@uv run --with "psycopg[binary]" --with python-dotenv scripts/seed_lexicon.py --dry-run

# Apply the lexicon seed (idempotent: existing details win on re-run).
seed-lexicon-apply:
	@uv run --with "psycopg[binary]" --with python-dotenv scripts/seed_lexicon.py --apply

# SpeechOcean762 benchmark: 500 train / 200 validation / 500 locked test, with
# speaker-disjoint manifest and engine-locked cache (see ENGINE_LOCK).
# Archives: ARGS="--report ../../docs/benchmark/pronounce.json"
# Fill missing responses once: ARGS="--fill-cache --workers 2"
BENCHMARK_MANIFEST ?= scripts/speechocean762_benchmark_manifest.json
BENCHMARK_CACHE ?= scripts/data/speechocean762/benchmark_cache_engine_locked_1200.json
benchmark-pronounce:
	@uv run --with requests --with pyarrow --with numpy --with huggingface_hub scripts/benchmark_pronounce.py --manifest $(BENCHMARK_MANIFEST) --cache $(BENCHMARK_CACHE) $(ARGS)

# Generate Kokoro word audio and upload to MinIO lesson-audio/vocab/. Idempotent:
# rows with details.audioUs are skipped. Review with `ARGS=--dry-run` first.
vocab-audio:
	@uv run --with kokoro-onnx --with soundfile --with minio --with "psycopg[binary]" --with python-dotenv scripts/generate_vocab_audio.py $(ARGS)

# Seed stories from source JSON with edge-tts audio and DeepSeek translation.
seed-stories:
	@uv run --with edge-tts --with "psycopg[binary]" --with python-dotenv --with requests scripts/seed_stories.py

# Import a local TOEIC test folder (content.json + images/ + audio/) straight
# into the dev DB/MinIO, skipping the release review gate. Local/dev only.
# usage: make import-toeic-local ARGS="--source-root /path/to/folder --category-slug x --category-title 'X' --test-slug y"
import-toeic-local:
	@uv run --with mutagen --with pillow --with minio --with "psycopg[binary]" --with python-dotenv scripts/import_toeic_local.py $(ARGS)

# Local content seed from the private bundle: exams (TOEIC + IELTS), stories,
# and the preinstalled dictionary lexicon, idempotent.
# Prerequisites: `make migration-up` and `docker compose up -d minio minio-init`.
# Build + upload once per seed refresh: `make seed-bundle seed-upload`.
seed-bundle:
	@uv run $(SEED_DEPS) scripts/build_seed_bundle.py --output $(BUNDLE_DIR) --bundle-id "$(BUNDLE_ID)" --allow-incomplete

seed-upload:
	@uv run $(SEED_DEPS) scripts/upload_seed_bundle.py --bundle $(BUNDLE_DIR) --bundle-id "$(BUNDLE_ID)"

seed-local:
	@uv run $(SEED_DEPS) scripts/seed_from_bundle.py --bundle latest --apply

# Validate and print the bundle seed plan without writing anything.
seed-local-dry:
	@uv run $(SEED_DEPS) scripts/seed_from_bundle.py --bundle latest --dry-run

seed-clean:
	@uv run $(SEED_DEPS) scripts/cleanup_seed_duplicates.py --manifest $(BUNDLE_DIR)/manifest.json --bundle-dir $(BUNDLE_DIR) --legacy-stories --include-pipeline-output --include-dist

# Crawl a story from StoryWeaver by URL/slug and optionally ingest directly: make crawl-story url=... [ingest=1]
crawl-story:
	@uv run --with requests --with python-dotenv --with edge-tts --with "psycopg[binary]" scripts/crawl_storyweaver.py --url "$(url)" $(if $(ingest),--ingest,)

# Build the OpenPronounce model-host image from the pinned upstream tag
# (bundles the two Wav2Vec2 checkpoints; ~5 GB / a few minutes, network needed).
# `docker compose up -d openpronounce` builds it automatically on first run;
# this target prebuilds it without starting.
pronounce-image:
	docker compose build openpronounce

# Load the container's models now (~20 s once) instead of on the first attempt.
pronounce-warm:
	@python3 scripts/warm_pronounce.py

# run the server
run:
	@go run cmd/server/main.go
