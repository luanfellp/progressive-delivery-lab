variable "project_id" {
  description = "ID do projeto no emulador."
  type        = string
  default     = "floci-local"
}

variable "container_endpoint" {
  description = "Endpoint da API do GKE no floci-gcp. O host precisa começar com 'container.'."
  type        = string
  default     = "http://container.localhost:4588/"
}

variable "zone" {
  type    = string
  default = "southamerica-east1-c"
}

variable "cluster_name" {
  type    = string
  default = "canary-lab"
}
