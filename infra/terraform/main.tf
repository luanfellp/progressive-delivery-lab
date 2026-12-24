# Somente cluster e node pool: qualquer outro recurso usaria um endpoint não redirecionado.
resource "google_container_cluster" "main" {
  name     = var.cluster_name
  location = var.zone

  remove_default_node_pool = true
  initial_node_count       = 1
  deletion_protection      = false
}

resource "google_container_node_pool" "main" {
  name     = "main"
  cluster  = google_container_cluster.main.name
  location = var.zone

  initial_node_count = 1
  # O emulador não tem Compute Engine: sem isto, o provider lê 0 nós e acusa mudança.
  ignore_node_count_changes = true
}
