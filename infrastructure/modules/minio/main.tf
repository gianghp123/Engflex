# One-click `type = "minio"` does not exist in this Coolify version's service
# template bundle (359 keys, no minio — API answers 404 Invalid service type),
# so the service is created from Coolify's own canonical minio compose
# (templates/compose/minio.yaml `services:` block, comments stripped) via
# docker_compose_raw — plus one addition of ours: a one-shot `minio-init`
# that bootstraps the media bucket + anonymous-download policy, so a
# recreated service (fresh per-service volume) cannot serve 403/502 media
# until someone notices. Image comes from the loopback registry
# (127.0.0.1:5000/minio:latest — quay.io/Hub are not anonymously pullable;
# see the SDD ledger). The service joins the shared `coolify` network with
# the `minio` alias so same-project containers reach it at http://minio:9000
# (bare resource names do not resolve on this network). NOTE: heredoc
# `$VAR`/`{{project.VAR}}` stay literal in HCL (only `${` interpolates), so
# the references reach Coolify intact — and deliberately so: values live in
# project-level env (Coolify pre-creates per-resource keys for every $VAR
# ref at service birth; any TF-declared env resource for the same key then
# 409s forever). No per-resource coolify_environment_variable may exist for
# keys referenced in this compose. Ever.
resource "coolify_service" "this" {
  name               = var.name
  project_uuid       = var.project_uuid
  server_uuid        = var.server_uuid
  docker_compose_raw = <<-EOT
    services:
      minio:
        image: 127.0.0.1:5000/minio:latest
        command: server /data --console-address ":9001"
        expose:
          - 9000
          - 9001
        environment:
          - MINIO_SERVER_URL=$MINIO_SERVER_URL
          - MINIO_BROWSER_REDIRECT_URL=$MINIO_BROWSER_REDIRECT_URL
          - MINIO_ROOT_USER=$SERVICE_USER_MINIO
          - MINIO_ROOT_PASSWORD=$SERVICE_PASSWORD_MINIO
        volumes:
          - minio-data:/data
        networks:
          coolify:
            aliases:
              - minio
        healthcheck:
          test: ["CMD", "mc", "ready", "local"]
          interval: 5s
          timeout: 20s
          retries: 10
      # One-shot bucket bootstrap. A recreate gives MinIO a fresh per-service
      # volume; without the bucket + policy the first anonymous media read
      # meets 403, the web media route maps that to 502, and Cloudflare's
      # error page hides the cause. Idempotent: `mb --ignore-existing` +
      # `anonymous set download` run once per compose up (restart: no).
      # Object audio still comes from the seed bundle (`make deploy` bootstraps
      # a fresh environment; `make deploy-seed` refreshes content); this closes
      # only the bucket/policy gap. The minio image
      # bundles mc (/usr/bin/mc) — no `mc` tag in the loopback registry and
      # Hub is not anonymously pullable from the server. Env refs follow the
      # minio service above (single `$SERVICE_*` project values); `$$` is
      # avoided deliberately here — it reads a service-level row this
      # container does not have (see module header). Exec-form entrypoint +
      # command so no compose string-splitting is involved; the retry loop
      # covers MinIO not being ready yet (short depends_on waits for start).
      minio-init:
        image: 127.0.0.1:5000/minio:latest
        depends_on:
          - minio
        # Explicit: Coolify's parser otherwise injects `unless-stopped`, and
        # Docker restarts a clean-exit one-shot forever under it (verified:
        # RestartCount 6 in 4s), turning the bootstrap into a busy loop.
        restart: "no"
        entrypoint: ["/bin/sh", "-c"]
        command:
          - |
            until mc alias set local http://minio:9000 $SERVICE_USER_MINIO $SERVICE_PASSWORD_MINIO; do sleep 1; done;
            mc mb --ignore-existing local/${var.bucket};
            mc mb --ignore-existing local/stories;
            mc mb --ignore-existing local/toeic;
            mc mb --ignore-existing local/ielts;
            mc mb --ignore-existing local/engflex-seed;
            mc version enable local/engflex-seed
        networks:
          - coolify
    networks:
      coolify:
        external: true
  EOT
  # API hostname (→ :9000) plus console hostname with explicit :9001 target
  # port, as one comma-separated entry (the provider's multi-domain form;
  # separate list entries come back reordered and fail consistency). Without
  # the console hostname MINIO_BROWSER_REDIRECT_URL points back at the API
  # hostname and browsers loop ERR_TOO_MANY_REDIRECTS.
  urls = [{ name = "minio", url = "http://${var.minio_host},http://${var.minio_console_host}:9001" }]
  # Kept true: Coolify answers 400 to PATCHing this service, so the flag
  # cannot be flipped on a live service. Fresh deploys therefore still
  # instant-boot with placeholder rows first; the bulk upsert adopts the
  # real values right after.
  instant_deploy = true
}

# Bulk upsert owns service env values (same rule as apps: no per-key
# resources). Rollout owner is the action below: any env change replaces it
# and Coolify restarts the service. `restart`, not `start`: start is a no-op
# on an already-running service, so env/compose changes would never reach
# the running container (verified: console hostname stayed 503 until a
# manual API restart). On birth the restart pairs with the instant
# self-boot and simply reapplies the upserted envs.
resource "coolify_envs_bulk" "this" {
  resource_type = "service"
  resource_uuid = coolify_service.this.uuid
  variables     = var.environment_variables
}

resource "coolify_resource_action" "boot" {
  action        = "restart"
  resource_type = "service"
  resource_uuid = coolify_service.this.uuid
  triggers      = { env = sha256(jsonencode(var.environment_variables)) }
  depends_on    = [coolify_service.this, coolify_envs_bulk.this]
}
