# Monitoring — runbook

Stack: Prometheus (scrape + rules), Alertmanager (delivery), Grafana
(dashboards, authenticated), cAdvisor (container stats). All internal except
Grafana's Coolify domain. Spec: `docs/superpowers/specs/2026-11-29-voice-monitoring-design.md`.

## Access

- Grafana: in production, the Coolify domain assigned to this compose resource (login required; anonymous is disabled). Locally, `http://localhost:3000` when running with the `compose.local.yaml` override.
- Prometheus: internal only — `http://prometheus:9090` from another container on `coolify`.
- Alertmanager: internal only — `http://alertmanager:9093`.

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
| `VoiceWorkerSaturated` | Check Container RSS and rejection rate; only raise `MAX_SESSIONS` after measuring; otherwise plan worker #2. |
| `VoiceWorkerExhausted` | Expect 429s now; shed load or scale capacity; verify `voice_sessions_rejected_total{reason="max_sessions"}`. |
| `VoiceRejectionsSustained` | Split by `reason`: `max_sessions` → capacity; `max_pending` → starts not converting (check offer latency and clients). |
| `VoiceLeaseInvariantBroken` | A lease leaked. Correlate `session_start`/`session_end`/`session_expired` logs for the same window; file a bug with the delta. |
| `VoiceDrainStuck` | A live session outlived the 330 s grace. Inspect pipeline logs; the container will be SIGKILLed at `stop_grace_period` (360 s). |
| `VoiceOfferP95High` | Check TURN/ICE and host CPU; compare `voice_offer_seconds` before/after deploys. |
| `VoiceStartP95High` | Correlate with offer latency and process CPU; check pipeline startup phases on the quality dashboard. |
| `VoiceUserBotLatencyP95High` | Look at TTFB/TTFAT/TTFA panels; check provider status pages. |
| `VoiceSweepFailing` | Search `sweep pass failed` in voice logs; fix before sessions leak. |
| `VoiceTargetDown` | Container down/restarting: `docker ps`, Coolify events, voice logs. |
| `VoiceContainerMemoryHigh` | Watch the RSS trend; drain/restart reclaims; investigate a leak before raising caps. |
| `ApiTargetDown` | Check the API container and `METRICS_ADDR` (default `:9091`). |
| `CadvisorDown` | Container stats are blind; restart cAdvisor. |
| `Api5xxRateHigh` | Sentry + API logs for the failing route. |
| `ApiP95High` | DB latency and the engine-client panel; check `/status` capacity. |
| `ApiVoiceClientTransportErrors` | Engine unreachable (connection refused/timeout); check the dispatcher. |

## Drill (before calling it done)

1. `docker compose --project-directory . -f infrastructure/composes/monitoring/compose.yaml -f infrastructure/composes/monitoring/compose.local.yaml up -d`; every target `UP`; Grafana at `http://localhost:3000`.
2. Stop the voice dispatcher → `VoiceTargetDown` fires after 2 m → start it → resolves.
3. Temporarily set `MAX_SESSIONS=1` on a test deployment, open two sessions → saturation/rejection signals; restore.
4. Start a session and drain it → `voice_drain_seconds_count` increments; `/ready` 503; `active` reaches 0.

## Image updates

Images are pinned in `compose.yaml`. Bump one at a time; record the digest
(`image@sha256:…`) in the compose comment; re-run `promtool`/`amtool` validation
and `docker compose config`; watch targets for 10 minutes after.

## Capacity tuning

Use the load script from the dispatcher spec (N `/start` + N offers). Measure
RSS/CPU from the Platform dashboard, then set `MAX_SESSIONS` to ~70 % of the
measured capacity; keep `MAX_PENDING = max(1, MAX_SESSIONS // 4)`.
