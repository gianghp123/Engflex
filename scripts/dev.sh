#!/usr/bin/env bash
# Run api + voice + web + local monitoring, one tmux window each.
# Usage: ./scripts/dev.sh   (re-run to re-attach)
# Skip infra:      SKIP_INFRA=1 ./scripts/dev.sh
# Skip monitoring: SKIP_MONITORING=1 ./scripts/dev.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SESSION="${SESSION:-engflex}"
MONITORING_COMPOSE="$ROOT/infrastructure/composes/monitoring/compose.yaml"
MONITORING_LOCAL="$ROOT/infrastructure/composes/monitoring/compose.local.yaml"
GRAFANA_PASSWORD="${GRAFANA_ADMIN_PASSWORD:-local-dev-only}"
GRAFANA_PASSWORD_Q="$(printf '%q' "$GRAFANA_PASSWORD")"

if tmux has-session -t "$SESSION" 2>/dev/null; then
  echo "attaching to existing session '$SESSION'"
  exec tmux attach-session -t "$SESSION"
fi

# Infra the api needs (postgres/redis/minio). Runs detached, no window needed.
if [[ "${SKIP_INFRA:-0}" != "1" ]]; then
  (cd "$ROOT/apps/api" && docker compose up -d postgres redis minio minio-init)
fi

# Development convenience: a killed dev stack/browser never ends the live
# conversation row, so backdate leftover active rows to let the guard reap
# them on the next create instead of blocking with 409 active_conversation.
if ! "$ROOT/scripts/dev-reset-voice.sh"; then
  echo "warning: could not reset active local conversations (continuing)" >&2
fi

# Localhost monitoring needs the external network the compose file declares.
# On a machine without Coolify, create the same bridge once.
MONITORING=0
VOICE_BIND="127.0.0.1"
if [[ "${SKIP_MONITORING:-0}" != "1" && -f "$MONITORING_COMPOSE" && -f "$MONITORING_LOCAL" ]]; then
  MONITORING=1
  # Dockerized Prometheus reaches the dispatcher through host.docker.internal;
  # a 127.0.0.1 bind is invisible to containers.
  VOICE_BIND="0.0.0.0"
  if ! docker network inspect coolify >/dev/null 2>&1; then
    docker network create coolify >/dev/null
  fi
fi

tmux new-session -d -s "$SESSION" -n api -c "$ROOT/apps/api" \
  "go run cmd/server/main.go; echo 'api exited (code $?)'; exec bash"
# Bind all interfaces only when monitoring is on; otherwise keep the
# dispatcher on loopback. Both modes serve the same session metrics.
tmux new-window -t "$SESSION" -n voice -c "$ROOT/apps/voice" \
  "VOICE_HOST=$VOICE_BIND uv run src/server.py; echo 'voice exited (code $?)'; exec bash"
tmux new-window -t "$SESSION" -n web -c "$ROOT/apps/web" \
  "pnpm dev; echo 'web exited (code $?)'; exec bash"
if [[ "$MONITORING" = "1" ]]; then
  # Attached so the window owns the stack: Ctrl-C / closing the window stops
  # the containers. Local override publishes Grafana :3001 (3000 is web).
  tmux new-window -t "$SESSION" -n monitoring -c "$ROOT" \
    "GRAFANA_ADMIN_PASSWORD=$GRAFANA_PASSWORD_Q docker compose --project-directory '$ROOT' -f '$MONITORING_COMPOSE' -f '$MONITORING_LOCAL' up; echo 'monitoring exited (code $?)'; exec bash"
fi

tmux select-window -t "$SESSION:api"
exec tmux attach-session -t "$SESSION"
