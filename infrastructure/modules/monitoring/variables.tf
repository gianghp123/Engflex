variable "name" {
  type = string
}

variable "project_uuid" {
  type = string
}

variable "server_uuid" {
  type = string
}

variable "grafana_public_url" {
  description = "Public Grafana URL mapped to the grafana compose service at create time"
  type        = string
}

variable "environment_variables" {
  description = "Service env map, applied via bulk upsert before the start action"
  type        = map(string)
  sensitive   = true
  default     = {}
}
