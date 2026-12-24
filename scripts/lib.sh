#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
EMULATOR=floci-lab
FLOCI_VERSION=0.16.0
FLOCI_COMMIT_PREFIX=ab2a2a8
# A imagem oficial é nativa e exige CPU com AVX2. Sem isso, usa-se a variante em Java, compilada localmente.
if grep -qw avx2 /proc/cpuinfo; then
  EMULATOR_IMAGE=floci/floci-gcp:$FLOCI_VERSION
else
  EMULATOR_IMAGE=floci-gcp-jvm:$FLOCI_VERSION
fi
NETWORK=floci_lab
API=http://127.0.0.1:4588/container/v1/projects/floci-local/locations/southamerica-east1-c/clusters/canary-lab
export KUBECONFIG="$ROOT/.local/kubeconfig"

# Remove o contêiner e o volume do k3s que o emulador não apaga se tiver sido reiniciado.
remove_cluster_leftovers() {
  docker rm -fv floci-gcp-gke-floci-local-canary-lab >/dev/null 2>&1 || true
  docker volume rm floci-gcp-gke-floci-local-canary-lab >/dev/null 2>&1 || true
}
# Verdadeiro se a API do cluster pode estar acessível fora do loopback. Na dúvida, está.
api_exposed() { # contêiner
  local out
  out="$(docker port "$1" 6443/tcp)" || return 0
  [ -n "$out" ] || return 0
  grep -qvE '^(127\.0\.0\.1|\[::1\]):' <<<"$out"
}
k3s_container() { docker ps -q --filter label=io.floci.service=gke --filter network="$NETWORK" | head -1; }
