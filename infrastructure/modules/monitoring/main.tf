# Monitoring stack as a Coolify service (inline compose), not a git-sourced
# application. The application strategy rewrites repo-relative bind mounts to
# the application directory, which contains only the generated compose file;
# the repo checkout lives in the deployment artifact. File mounts therefore
# become empty directories and fail. A service accepts the compose raw inline,
# so Prometheus/Alertmanager/Grafana configs are embedded as Compose configs
# and no host paths are needed. It also avoids the docker_compose_domains
# ordering constraint: urls are set at create time.
locals {
  monitoring_dir = "${path.module}/../../monitoring"

  raw_configs = {
    prometheus_yml             = file("${local.monitoring_dir}/prometheus/prometheus.yml")
    prometheus_platform_rules  = file("${local.monitoring_dir}/prometheus/rules/platform.rules.yml")
    prometheus_voice_rules     = file("${local.monitoring_dir}/prometheus/rules/voice.rules.yml")
    prometheus_api_targets     = file("${local.monitoring_dir}/prometheus/targets/api.json")
    prometheus_voice_targets   = file("${local.monitoring_dir}/prometheus/targets/voice.json")
    alertmanager_yml           = file("${local.monitoring_dir}/alertmanager/alertmanager.yml")
    grafana_datasources        = file("${local.monitoring_dir}/grafana/provisioning/datasources/prometheus.yml")
    grafana_dashboards_yml     = file("${local.monitoring_dir}/grafana/provisioning/dashboards/dashboards.yml")
    grafana_dashboard_platform = file("${local.monitoring_dir}/grafana/dashboards/platform.json")
    grafana_dashboard_capacity = file("${local.monitoring_dir}/grafana/dashboards/voice-capacity.json")
    grafana_dashboard_quality  = file("${local.monitoring_dir}/grafana/dashboards/voice-quality.json")
    grafana_dashboard_sessions = file("${local.monitoring_dir}/grafana/dashboards/voice-sessions.json")
  }

  # Compose interpolates ${...} inside configs.content too; the Grafana
  # dashboards contain ${__rate_interval} and similar template variables.
  # Escape every dollar so Compose writes the file content literally.
  configs = { for name, content in local.raw_configs : name => replace(content, "$", "$$") }

  compose = {
    services = {
      prometheus = {
        image = "prom/prometheus:v3.5.0"
        command = [
          "--config.file=/etc/prometheus/prometheus.yml",
          "--storage.tsdb.path=/prometheus",
          "--storage.tsdb.retention.time=$${PROMETHEUS_RETENTION_TIME:-30d}",
          "--storage.tsdb.retention.size=$${PROMETHEUS_RETENTION_SIZE:-5GB}",
        ]
        configs = [
          { source = "prometheus_yml", target = "/etc/prometheus/prometheus.yml" },
          { source = "prometheus_platform_rules", target = "/etc/prometheus/rules/platform.rules.yml" },
          { source = "prometheus_voice_rules", target = "/etc/prometheus/rules/voice.rules.yml" },
          { source = "prometheus_api_targets", target = "/etc/prometheus/targets/api.json" },
          { source = "prometheus_voice_targets", target = "/etc/prometheus/targets/voice.json" },
        ]
        volumes  = ["prometheus-data:/prometheus"]
        networks = { coolify = { aliases = ["prometheus"] } }
        healthcheck = {
          test         = ["CMD", "wget", "-q", "-O", "/dev/null", "http://localhost:9090/-/ready"]
          interval     = "15s"
          timeout      = "5s"
          retries      = 5
          start_period = "20s"
        }
        restart = "unless-stopped"
      }

      alertmanager = {
        image = "prom/alertmanager:v0.28.1"
        command = [
          "--config.file=/etc/alertmanager/alertmanager.yml",
          "--storage.path=/alertmanager",
        ]
        configs = [
          { source = "alertmanager_yml", target = "/etc/alertmanager/alertmanager.yml" },
        ]
        volumes  = ["alertmanager-data:/alertmanager"]
        networks = { coolify = { aliases = ["alertmanager"] } }
        healthcheck = {
          test         = ["CMD", "wget", "-q", "-O", "/dev/null", "http://localhost:9093/-/ready"]
          interval     = "15s"
          timeout      = "5s"
          retries      = 5
          start_period = "10s"
        }
        restart = "unless-stopped"
      }

      cadvisor = {
        image      = "gcr.io/cadvisor/cadvisor:v0.49.1"
        privileged = true
        devices    = ["/dev/kmsg"]
        command = [
          "--docker_only=true",
          "--housekeeping_interval=15s",
        ]
        volumes = [
          "/:/rootfs:ro",
          "/var/run:/var/run:ro",
          "/sys:/sys:ro",
          "/var/lib/docker/:/var/lib/docker:ro",
          "/dev/disk/:/dev/disk:ro",
        ]
        networks = { coolify = { aliases = ["cadvisor"] } }
        healthcheck = {
          test         = ["CMD", "wget", "-q", "-O", "/dev/null", "http://localhost:8080/healthz"]
          interval     = "15s"
          timeout      = "5s"
          retries      = 5
          start_period = "20s"
        }
        restart = "unless-stopped"
      }

      grafana = {
        image  = "grafana/grafana:12.0.0"
        expose = ["3000"]
        environment = [
          "GF_SECURITY_ADMIN_USER=$${GRAFANA_ADMIN_USER:-admin}",
          "GF_SECURITY_ADMIN_PASSWORD=$${GRAFANA_ADMIN_PASSWORD:?set GRAFANA_ADMIN_PASSWORD}",
          "GF_USERS_ALLOW_SIGN_UP=false",
          "GF_AUTH_ANONYMOUS_ENABLED=false",
          "GF_SERVER_ROOT_URL=$${GRAFANA_ROOT_URL:-http://localhost:3000}",
        ]
        configs = [
          { source = "grafana_datasources", target = "/etc/grafana/provisioning/datasources/prometheus.yml" },
          { source = "grafana_dashboards_yml", target = "/etc/grafana/provisioning/dashboards/dashboards.yml" },
          { source = "grafana_dashboard_platform", target = "/var/lib/grafana/dashboards/platform.json" },
          { source = "grafana_dashboard_capacity", target = "/var/lib/grafana/dashboards/voice-capacity.json" },
          { source = "grafana_dashboard_quality", target = "/var/lib/grafana/dashboards/voice-quality.json" },
          { source = "grafana_dashboard_sessions", target = "/var/lib/grafana/dashboards/voice-sessions.json" },
        ]
        volumes  = ["grafana-data:/var/lib/grafana"]
        networks = { coolify = { aliases = ["grafana"] } }
        healthcheck = {
          test         = ["CMD", "wget", "-q", "-O", "/dev/null", "http://localhost:3000/api/health"]
          interval     = "15s"
          timeout      = "5s"
          retries      = 5
          start_period = "30s"
        }
        restart = "unless-stopped"
      }
    }

    configs = { for name, content in local.configs : name => { content = content } }

    volumes = {
      prometheus-data   = {}
      alertmanager-data = {}
      grafana-data      = {}
    }

    networks = { coolify = { external = true } }
  }

  docker_compose_raw = yamlencode(local.compose)
}

resource "coolify_service" "this" {
  name         = var.name
  project_uuid = var.project_uuid
  server_uuid  = var.server_uuid

  docker_compose_raw = local.docker_compose_raw

  # Maps the public Grafana URL to the `grafana` compose service at create
  # time. Unlike docker_compose_domains on a git-sourced application, this
  # does not wait for a deployment to populate docker_compose_raw.
  urls = [{ name = "grafana", url = var.grafana_public_url }]

  # Envs are upserted below before the start action runs; do not boot with
  # unresolved ${GRAFANA_ADMIN_PASSWORD:?} placeholders.
  instant_deploy = false
}

# Bulk upsert owns service env values (same rule as minio: no per-key
# resources, birth placeholders 409 POSTs).
resource "coolify_envs_bulk" "this" {
  resource_type = "service"
  resource_uuid = coolify_service.this.uuid
  variables     = var.environment_variables
}

# Rollout owner: any env or compose change replaces this action and starts the
# service with the new configuration.
resource "coolify_resource_action" "start" {
  action        = "start"
  resource_type = "service"
  resource_uuid = coolify_service.this.uuid
  triggers = {
    env    = sha256(jsonencode(var.environment_variables))
    config = sha256(local.docker_compose_raw)
  }
  depends_on = [coolify_service.this, coolify_envs_bulk.this]
}
