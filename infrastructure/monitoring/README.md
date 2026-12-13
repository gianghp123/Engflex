# Monitoring — runbook

Stack: Prometheus (scrape + rules), Alertmanager (delivery), Grafana
(dashboards, authenticated), cAdvisor (container stats). All internal except
Grafana's Coolify domain. Spec: `docs/superpowers/specs/2026-11-29-voice-monitoring-design.md`.

## Deployment

Terraform owns this stack: `module "monitoring_service"` in
`infrastructure/environments/selfhost/main.tf` creates it as a Coolify
**service** with inline compose. The service module embeds the files in this
directory as Compose `configs`, so no repo checkout or host bind mount is
needed at runtime. `make deploy` provisions and starts it; no manual Coolify
resource is created.

`compose.yaml` remains the local/host-mode stack. The service module owns the
production compose and reads the same Prometheus/Alertmanager/Grafana config
files; when changing images or service topology, update both.

- Required tfvars: `grafana_admin_password` (sensitive). Optional:
  `grafana_admin_user` (default `admin`) and `grafana_root_url` (defaults to
  `http://engflex-grafana.<server-ip-dashed>.sslip.io`).
- Public surface: Grafana only. Read it with
  `terraform -chdir=infrastructure/environments/selfhost output -raw grafana_url`.
  Prometheus, Alertmanager, and cAdvisor have no domain.
- The API receives `METRICS_ADDR=:9091` from Terraform; the voice container
  needs no new environment (its `/metrics` rides the existing internal port).
- Each compose service defines its own healthcheck (Coolify ignores the
  app-level path for compose apps); `make deploy` also polls both `/metrics`
  endpoints and Prometheus/Alertmanager/Grafana/cAdvisor.

## Access

- Grafana: in production, `terraform output -raw grafana_url` (login required; anonymous is disabled). Locally, `http://localhost:3001` when running with the `compose.local.yaml` override (3000 belongs to the web dev server).
- Prometheus: internal only — `http://prometheus:9090` from another container on `coolify`; locally `http://localhost:9090`.
- Alertmanager: internal only — `http://alertmanager:9093`; locally `http://localhost:9093`.

## Localhost mode (apps on the host)

Use this when the API and voice run as host processes (`go run`, `uv run`)
instead of containers. `compose.local.yaml` adds `host.docker.internal` and
points Prometheus at `targets/local/`, whose files scrape the host ports.

1. **API** (must be a commit with the metrics code):
   `cd apps/api && go run ./cmd/server`
   It listens on `:9091` by default; leave `METRICS_ADDR` unset or set it to
   `:9091` (an empty value disables the listener).
2. **Voice dispatcher** (must bind `0.0.0.0`, or Docker cannot reach it):
   `cd apps/voice && uv run src/server.py` (default `0.0.0.0:7860`; needs
   `INTERNAL_SECRET` matching the API's `VOICE_INTERNAL_SECRET` and
   `API_URL`). It serves the full session + quality metrics.
   A process bound to `127.0.0.1` is invisible to Docker.
3. **Stack**:
   `GRAFANA_ADMIN_PASSWORD=local-only docker compose --project-directory . -f infrastructure/composes/monitoring/compose.yaml -f infrastructure/composes/monitoring/compose.local.yaml up -d`
4. Open Prometheus at `http://localhost:9090`, Grafana at
   `http://localhost:3001`, Alertmanager at `http://localhost:9093`.
5. Verify: `curl localhost:9091/metrics`, `curl localhost:7860/metrics`, then
   Prometheus → Status → Targets. `api`, `voice-dispatcher`, `prometheus`, and
   `cadvisor` should all be `UP`.
6. Platform → Voice container memory (working set)/CPU only populate for
   containerized voice (production). In this host-process mode cAdvisor has no
   voice container, so those two panels stay empty; application metrics are
   unaffected.

Docker Desktop already resolves `host.docker.internal`; the extra host entry
is harmless there.

## Scrape targets

`prometheus/targets/voice.json` and `prometheus/targets/api.json`. Prometheus
reloads `file_sd` files within 30 s; no restart needed.

### Add a worker

1. Deploy the second dispatcher (same image/env, `MAX_SESSIONS` unchanged).
2. Append its address to `targets/voice.json`:
   `{"targets": ["engflex-voice-2:7860", "engflex-voice:7860"], "labels": {"service": "voice"}}`
3. Confirm `up{job="voice-dispatcher"}` shows both instances in Grafana → Platform.

> Multi-worker *routing* (Redis session directory + Go owner resolution) is a
> separate project; scraping a second worker is safe before routing exists.

## Alerts → first action

| Alert | First action |
|---|---|
| `VoiceWorkerSaturated` | Check container memory and rejection rate; only raise `MAX_SESSIONS` after measuring; otherwise plan worker #2. |
| `VoiceWorkerExhausted` | Expect 429s now; shed load or scale capacity; verify `voice_sessions_rejected_total{reason="max_sessions"}`. |
| `VoiceRejectionsSustained` | Split by `reason`: `max_sessions` → capacity; `max_pending` → starts not converting (check offer latency and clients). |
| `VoiceLeaseInvariantBroken` | A lease leaked. Correlate `session_start`/`session_end`/`session_expired` logs for the same window; file a bug with the delta. |
| `VoiceDrainStuck` | A live session outlived the 330 s grace. Inspect pipeline logs; the container will be SIGKILLed at `stop_grace_period` (360 s). |
| `VoiceOfferP95High` | Check TURN/ICE and host CPU; compare `voice_offer_seconds` before/after deploys. |
| `VoiceStartP95High` | Correlate with offer latency and process CPU; check pipeline startup phases on the quality dashboard. |
| `VoiceUserBotLatencyP95High` | Look at TTFB/TTFAT/TTFA panels; check provider status pages. |
| `VoiceSweepFailing` | Search `sweep pass failed` in voice logs; fix before sessions leak. |
| `VoiceTargetDown` | Container down/restarting: `docker ps`, Coolify events, voice logs. |
| `VoiceContainerMemoryHigh` | Watch the working-set trend; drain/restart reclaims; investigate a leak before raising caps. |
| `ApiTargetDown` | Check the API container and `METRICS_ADDR` (default `:9091`). |
| `CadvisorDown` | Container stats are blind; restart cAdvisor. |
| `Api5xxRateHigh` | Sentry + API logs for the failing route. |
| `ApiP95High` | DB latency and the engine-client panel; check `/status` capacity. |
| `ApiVoiceClientTransportErrors` | Engine unreachable (connection refused/timeout); check the dispatcher. |

## Drill (before calling it done)

1. `docker compose --project-directory . -f infrastructure/composes/monitoring/compose.yaml -f infrastructure/composes/monitoring/compose.local.yaml up -d`; every target `UP`; Grafana at `http://localhost:3001`.
2. Stop the voice dispatcher → `VoiceTargetDown` fires after 2 m → start it → resolves.
3. Temporarily set `MAX_SESSIONS=1` on a test deployment, open two sessions → saturation/rejection signals; restore.
4. Start a session and drain it → `voice_drain_seconds_count` increments; `/ready` 503; `active` reaches 0.

## Image updates

Images are pinned in `compose.yaml`. Bump one at a time; record the digest
(`image@sha256:…`) in the compose comment; re-run `promtool`/`amtool` validation
and `docker compose config`; watch targets for 10 minutes after.

## Capacity tuning

Use the load script from the dispatcher spec (N `/start` + N offers). Measure
working-set/CPU from the Platform dashboard, then set `MAX_SESSIONS` to ~70 % of the
measured capacity; keep `MAX_PENDING = max(1, MAX_SESSIONS // 4)`.
