# Somente cluster e node pool: qualquer outro recurso usaria um endpoint não redirecionado.
resource "google_container_cluster" "main" {
  name     = var.cluster_name
  location = var.zone

  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false

  # Declara quem poderia falar com a API. O emulador guarda, mas não aplica: a proteção real aqui é
  # a porta publicada só em 127.0.0.1.
  master_authorized_networks_config {
    cidr_blocks {
      display_name = "local"
      cidr_block   = "127.0.0.1/32"
    }
  }
}

resource "google_container_node_pool" "main" {
  name     = "main"
  cluster  = google_container_cluster.main.name
  location = var.zone

  initial_node_count = 1
  # O emulador não tem Compute Engine: sem isto, o provider lê 0 nós e acusa mudança.
  ignore_node_count_changes = true
}
