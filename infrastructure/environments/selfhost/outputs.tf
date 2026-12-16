output "coolify_endpoint" {
  value = var.coolify_endpoint
}

output "coolify_token" {
  value     = var.coolify_token
  sensitive = true
}

output "server_ip_dashed" {
  value = local.ip_dashed
}

output "project_uuid" {
  value = coolify_project.engflex.uuid
}

output "postgres_uuid" {
  value = module.postgres.uuid
}

output "postgres_public_url" {
  value     = module.postgres.public_url
  sensitive = true
}

output "postgres_internal_url" {
  value     = module.postgres.internal_url
  sensitive = true
}

output "redis_uuid" {
  value = module.redis.uuid
}

output "redis_internal_url" {
  value     = module.redis.internal_url
  sensitive = true
}

output "api_app_uuid" {
  value = module.api_app.uuid
}

output "web_app_uuid" {
  value = module.web_app.uuid
}

output "voice_app_uuid" {
  value = module.voice_app.uuid
}

output "monitoring_service_uuid" {
  value = module.monitoring_service.uuid
}

output "grafana_url" {
  value = local.grafana_public_url
}

output "pronounce_app_uuid" {
  value = module.pronounce_app.uuid
}

output "api_host" {
  value = local.api_host
}

output "web_host" {
  value = local.web_host
}

output "api_health_url" {
  value = "${local.api_url}/health"
}

output "sepay_webhook_url" {
  description = "Public SePay webhook URL (empty when the Cloudflare tunnel is disabled)"
  value       = var.cloudflare_enabled ? "https://${local.webhook_host}${local.webhook_path}" : ""
}

output "minio_uuid" {
  value = module.minio.uuid
}

output "cloudflared_uuid" {
  description = "Coolify cloudflared service UUID (empty when cloudflare_enabled = false)"
  value       = var.cloudflare_enabled ? module.tunnel[0].uuid : ""
}

output "tunnel_hostname" {
  description = "Public hostname routed through the tunnel (empty when disabled)"
  value       = var.cloudflare_enabled ? module.tunnel[0].hostname : ""
}

output "tunnel_id" {
  description = "Cloudflare tunnel ID (empty when disabled; used by destroy polling)"
  value       = var.cloudflare_enabled ? module.tunnel[0].tunnel_id : ""
}

output "minio_host" {
  value = local.minio_host
}

output "minio_console_url" {
  value = local.minio_console_url
}

output "minio_root_user" {
  value = var.minio_root_user
}

output "minio_root_password" {
  value     = var.minio_root_password
  sensitive = true
}

output "sentry_project_dsns" {
  description = "Provisioned Sentry DSN per service (sensitive; used by redeploy verification)."
  value       = module.sentry.dsns
  sensitive   = true
}
