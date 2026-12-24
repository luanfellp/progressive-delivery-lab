terraform {
  required_version = ">= 1.9"
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "7.46.2"
    }
  }
}

# Aponta para o emulador local. O token é falso de propósito: uma chamada que escapasse para o
# Google real seria recusada.
provider "google" {
  project                   = var.project_id
  access_token              = "fake-token"
  container_custom_endpoint = var.container_endpoint
}
