#!/usr/bin/env bash
# Local dev only: backdate active conversations so the next create's guard
# reaps them instead of returning 409 active_conversation after a hard restart.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SQL="WITH updated AS (
  UPDATE conversations
     SET updated_at = now() - interval '1 day'
   WHERE status IN ('pending', 'live')
  RETURNING 1
)
SELECT count(*) FROM updated;"

cd "$ROOT/apps/api"
count="$(docker compose exec -T postgres sh -c \
  'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -tAc "$1"' sh "$SQL")"
count="${count//[[:space:]]/}"
echo "local dev: marked ${count:-0} active conversation(s) stale"
