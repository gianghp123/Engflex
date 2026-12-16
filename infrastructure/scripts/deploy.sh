#!/usr/bin/env bash
# Deploy: terraform plan → apply (iff changed; rollout is TF-owned — apps
# via coolify_deployment resources, services via coolify_resource_action
# with env-hash triggers; empty diffs no-op) → goose migrations (with
# postgres readiness wait) → seed bootstrap (SEED=auto|always|skip) → external
# health polls (api/web) + internal status probes (voice/pronounce) + metrics
# endpoints and the monitoring stack (Prometheus/Alertmanager/Grafana/cAdvisor).
# Fresh environments apply Terraform twice: the web compose app is created and
# deployed without docker_compose_domains first, then its domain map is applied.
# Run via `make deploy` from the repo root (or directly from anywhere).
# FORCE=1 make deploy → force-replace all four app deployments.
# Exit non-zero on the first failure, with the failing stage named.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$REPO_ROOT"

TF_DIR="infrastructure/environments/selfhost"
MIGRATIONS_DIR="apps/api/internal/database/migrations"
GOOSE="${GOOSE:-$HOME/go/bin/goose}"

command -v terraform >/dev/null || { echo "ERROR: terraform not on PATH" >&2; exit 1; }
[ -x "$GOOSE" ] || { echo "ERROR: goose not found at $GOOSE (set \$GOOSE, or install to ~/go/bin/goose)" >&2; exit 1; }
command -v curl >/dev/null || { echo "ERROR: curl not on PATH" >&2; exit 1; }
# App rollout lives in TF (coolify_deployment resources in deployments.tf):
# env/code/structural changes redeploy exactly the affected apps, empty diffs
# no-op. Only services (provider has no service-deployment resource) still
# trigger via curl below. Origin reachability is required at plan time (the
# external data source reads origin HEAD) — same network the providers need.

tf() { terraform -chdir="$TF_DIR" "$@"; }

echo "== ensure pronounce artifact (frozen image) =="
# Runs BEFORE terraform: the pronounce TF deployment (fired during apply)
# pulls this tag, so the artifact must exist before apply starts.
bash "$REPO_ROOT/infrastructure/scripts/ensure-pronounce-image.sh"

echo "== terraform =="
tf init -input=false
PLAN_FILE=""
DB_WAIT_LOG="$(mktemp "${TMPDIR:-/tmp}/engflex-dbwait.XXXXXX")"
trap 'rm -f "$DB_WAIT_LOG"; if [ -n "${PLAN_FILE:-}" ]; then rm -f "$PLAN_FILE"; fi' EXIT

# Coolify refuses docker_compose_domains until a deployment has loaded
# docker_compose_raw. A fresh environment therefore needs a domains-disabled
# apply (which creates + deploys the web compose app), then a second apply
# with the domain enabled. Stable environments skip the bootstrap stage and
# apply once with the domain enabled. Monitoring is a Coolify service with
# inline compose, so it has no such ordering constraint.
compose_bootstrap=0
state_resources="$(tf state list)"
if ! printf '%s\n' "$state_resources" | grep -qx "module.web_app.coolify_deployment.this"; then
  compose_bootstrap=1
fi

# FORCE=1 make deploy → force-replace the app deployments that already exist.
# A missing deployment is created, not replaced, so it is filtered out.
FORCE="${FORCE:-0}"
REPLACE_ARGS=()
if [ "$FORCE" = "1" ]; then
  for r in api web voice pronounce; do
    resource="module.${r}_app.coolify_deployment.this"
    if printf '%s\n' "$state_resources" | grep -qx "$resource"; then
      REPLACE_ARGS+=("-replace=$resource")
    fi
  done
fi

apply_plan() { # $1=label $2=allow_force_replace; rest=terraform plan args
  local label="$1" allow_replace="$2"
  shift 2
  local plan_file
  plan_file="$(mktemp "${TMPDIR:-/tmp}/engflex-tfplan.XXXXXX")"
  PLAN_FILE="$plan_file"
  # detailed-exitcode: 0 = empty, 2 = changes. (set -e would abort on 2.)
  set +e
  tf plan -input=false -out="$plan_file" -detailed-exitcode "$@"
  local plan_exit=$?
  set -e
  case "$plan_exit" in
    0) echo "terraform ($label): plan empty, nothing to apply";;
    2)
      echo "terraform ($label): changes pending"
      if [ "$allow_replace" = "1" ] && [ "${#REPLACE_ARGS[@]}" -gt 0 ]; then
        tf apply -input=false -auto-approve "${REPLACE_ARGS[@]}" "$plan_file"
      else
        tf apply -input=false -auto-approve "$plan_file"
      fi
      ;;
    *) echo "ERROR: terraform plan ($label) failed (exit $plan_exit)" >&2; rm -f "$plan_file"; PLAN_FILE=""; exit 1;;
  esac
  rm -f "$plan_file"
  PLAN_FILE=""
}

if [ "$compose_bootstrap" = "1" ]; then
  echo "== terraform: compose bootstrap (domains disabled) =="
  apply_plan "compose bootstrap" 1 -var 'compose_domains_enabled=false'
fi
echo "== terraform: main =="
main_allow_replace=1
if [ "$compose_bootstrap" = "1" ]; then
  # The bootstrap stage already honoured FORCE; do not replace twice.
  main_allow_replace=0
fi
apply_plan "main" "$main_allow_replace" -var 'compose_domains_enabled=true'

echo "== capture outputs =="
DATABASE_URL="$(tf output -raw postgres_public_url)"
API_HEALTH_URL="$(tf output -raw api_health_url)"
WEB_HOST="$(tf output -raw web_host)"
TUNNEL_HOST="$(tf output -raw tunnel_hostname)"

echo "== migrations =="
echo "waiting for postgres to accept connections…"
# 600s: on a full recreate every container starts async behind API-accept,
# so the gate must outlast scheduling lag. Outputs are captured post-apply:
# UUIDs rotate on destroy/recreate, so pre-apply values point at dead
# resources.
db_deadline=$((SECONDS + 600))
# The probe's stderr is LOGGED, never suppressed: silent retries destroy the
# only evidence when the gate fails. Each retry prints the last error; a
# timeout dumps the tail.
until "$GOOSE" -dir "$MIGRATIONS_DIR" postgres "$DATABASE_URL" status >"$DB_WAIT_LOG" 2>&1; do
  if [ "$SECONDS" -ge "$db_deadline" ]; then
    echo "ERROR: TIMEOUT after 600s waiting for postgres to accept connections" >&2
    tail -20 "$DB_WAIT_LOG" >&2
    exit 1
  fi
  echo "waiting for postgres… ($(tail -1 "$DB_WAIT_LOG"))"
  sleep 5
done
"$GOOSE" -dir "$MIGRATIONS_DIR" postgres "$DATABASE_URL" up

echo "== seed =="
case "${SEED:-auto}" in
  auto)
    # Bootstrap-only: skip when the DB already has content and engflex-seed
    # has a bundle; content refreshes stay explicit via `make deploy-seed`.
    bash "$REPO_ROOT/infrastructure/scripts/seed.sh" --bootstrap-only
    ;;
  always)
    bash "$REPO_ROOT/infrastructure/scripts/seed.sh"
    ;;
  skip)
    echo "seed: skipped (SEED=skip)"
    ;;
  *)
    echo "ERROR: SEED must be auto, always, or skip" >&2
    exit 1
    ;;
esac

echo "== health =="
poll() { # $1=url $2=label $3=deadline_sec (default 900)
  local url="$1" label="$2" deadline_sec="${3:-900}"
  local deadline=$((SECONDS + deadline_sec))
  # Plain-HTTP local routes (tunnel-only + localhost): no TLS locally, so no
  # --cacert dance. The tunnel edge still terminates real certs publicly.
  until curl -fsS --max-time 5 -o /dev/null "$url"; do
    if [ "$SECONDS" -ge "$deadline" ]; then
      echo "ERROR: TIMEOUT after ${deadline_sec}s waiting for $label ($url)" >&2
      exit 1
    fi
    echo "waiting for $label…"
    sleep 5
  done
  echo "$label healthy"
}
poll_internal() { # $1=url $2=label $3=deadline_sec (default 900)
  local url="$1" label="$2" deadline_sec="${3:-900}"
  local deadline=$((SECONDS + deadline_sec))
  until docker run --rm --network coolify curlimages/curl -fsS --max-time 10 -o /dev/null "$url"; do
    if [ "$SECONDS" -ge "$deadline" ]; then
      echo "ERROR: TIMEOUT after ${deadline_sec}s waiting for $label ($url)" >&2
      exit 1
    fi
    echo "waiting for $label…"
    sleep 10
  done
  echo "$label healthy"
}
poll "$API_HEALTH_URL" "api" 1200
poll "http://$WEB_HOST/" "web" 1200

echo "== voice internal status =="
poll_internal "http://engflex-voice:7860/status" "voice" 900

echo "== pronounce internal health =="
poll_internal "http://engflex-pronounce:8000/health" "pronounce" 3600

echo "== metrics endpoints =="
poll_internal "http://engflex-api:9091/metrics" "api metrics" 900
poll_internal "http://engflex-voice:7860/metrics" "voice metrics" 900

echo "== monitoring =="
poll_internal "http://prometheus:9090/-/ready" "prometheus" 900
poll_internal "http://alertmanager:9093/-/ready" "alertmanager" 900
poll_internal "http://grafana:3000/api/health" "grafana" 900
poll_internal "http://cadvisor:8080/healthz" "cadvisor" 900

if [ -n "$TUNNEL_HOST" ]; then
  echo "deploy complete: https://$TUNNEL_HOST/ (local: http://$WEB_HOST/)"
else
  echo "deploy complete: http://$WEB_HOST/"
fi
