variable "coolify_endpoint" {
  type    = string
  default = "http://localhost:8000"
}

variable "coolify_token" {
  type      = string
  sensitive = true
}

variable "server_uuid" {
  type = string
}

variable "git_repository" {
  description = "Git source Coolify clones (per environment)"
  type        = string
}

variable "git_branch" {
  description = "Git branch Coolify checks out for all apps (override per deploy via terraform.tfvars)"
  type        = string
}

variable "compose_domains_enabled" {
  description = "Write docker_compose_domains on the git-sourced web compose app. deploy.sh disables this for the first apply of a fresh environment because Coolify only accepts the domains after a deployment loads docker_compose_raw."
  type        = bool
  default     = true
}

variable "server_ip" {
  type = string # e.g. "192.168.1.50"
}

variable "db_public_port" {
  type    = number
  default = 5433
}

variable "db_name" {
  type    = string
  default = "engflex"
}

variable "db_user" {
  type    = string
  default = "engflex"
}

variable "db_password" {
  type      = string
  sensitive = true
}

variable "redis_password" {
  type      = string
  sensitive = true
}

variable "grafana_admin_user" {
  description = "Grafana admin login for the monitoring stack"
  type        = string
  default     = "admin"
}

variable "grafana_admin_password" {
  description = "Grafana admin password (required by the monitoring compose)"
  type        = string
  sensitive   = true
}

variable "grafana_root_url" {
  description = "Public Grafana URL override; defaults to http://engflex-grafana.<server-ip-dashed>.sslip.io"
  type        = string
  default     = ""
}

variable "minio_root_user" {
  type    = string
  default = "engflex"
}

variable "minio_root_password" {
  type      = string
  sensitive = true
}

variable "clerk_secret_key" {
  type      = string
  sensitive = true
}

variable "clerk_publishable_key" {
  type = string
}

variable "llm_api_key" {
  type      = string
  sensitive = true
}

variable "llm_base_url" {
  type = string
}

variable "llm_model" {
  type = string
}

variable "voice_internal_secret" {
  type      = string
  sensitive = true
}

variable "stt_api_key" {
  type      = string
  sensitive = true
}

variable "tts_api_key" {
  type      = string
  sensitive = true
}

variable "voice_model" {
  type = string
}

variable "male_voice_id" {
  type = string
}

variable "female_voice_id" {
  type = string
}

# SePay bank-transfer QR. SEPAY_WEBHOOK_SECRET verifies incoming payment
# notifications and is required by the API at boot; the bank account fields
# skip the SePay API lookup (blank falls back to SEPAY_API_KEY).
variable "sepay_webhook_secret" {
  type      = string
  sensitive = true
}

variable "sepay_bank_account" {
  type = string
}

variable "sepay_bank_name" {
  description = "VietQR short bank name (MBBank, TPBank, Vietcombank, ...)"
  type        = string
}

variable "sepay_account_holder" {
  type = string
}

variable "sepay_api_key" {
  type      = string
  sensitive = true
  default   = ""
}

variable "expressturn_username" {
  description = "ExpressTurn account/username for the shared remote relay"
  type        = string
}

variable "expressturn_credential" {
  description = "ExpressTurn TURN credential (shared free tier; rotate via dashboard)"
  type        = string
  sensitive   = true
}

# Extra origins appended to the API's CORS_ORIGINS list (which always
# includes the web frontend and the API origin itself for Swagger UI).
variable "cors_extra_origins" {
  type    = list(string)
  default = []
}

# Sentry provisioning (jianyuan/sentry provider): the stack creates its own
# projects and client keys. The auth token is an org-scoped
# internal-integration token kept in the gitignored terraform.tfvars; the
# organization must exist, the team is created by the module.
variable "sentry_organization" {
  type = string
}

variable "sentry_team" {
  type = string
}

variable "sentry_auth_token" {
  type      = string
  sensitive = true
}

# Cloudflare variables
variable "cloudflare_account_id" {
  description = "Account ID for your Cloudflare account"
  type        = string
  sensitive   = true
}

variable "cloudflare_email" {
  description = "Email address for your Cloudflare account"
  type        = string
  sensitive   = true
}

variable "cloudflare_token" {
  description = "Cloudflare API token"
  type        = string
  sensitive   = true
}

variable "cloudflare_enabled" {
  description = "Create the Cloudflare Tunnel + cloudflared service (needs zone vars below)"
  type        = bool
  default     = false
}

variable "cloudflare_tunnel_name" {
  description = "Display name for the cloudflared tunnel"
  type        = string
  default     = "engflex selfhost"
}

variable "cloudflare_zone" {
  description = "Cloudflare zone name (root domain, DNS must be on Cloudflare)"
  type        = string
  default     = ""
}

variable "cloudflare_zone_id" {
  description = "Zone ID for cloudflare_zone"
  type        = string
  default     = ""
  sensitive   = true
}

variable "cloudflare_app_name" {
  description = "Subdomain exposed through the tunnel"
  type        = string
  default     = "engflex"
}
