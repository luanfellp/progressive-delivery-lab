#!/usr/bin/env bash
# Copia o kubeconfig de administrador do k3s para um arquivo dedicado.
source "$(dirname "$0")/lib.sh"
container="$(k3s_container)"
[ -n "$container" ] || { echo "Contêiner do cluster não encontrado." >&2; exit 1; }
port="$(docker port "$container" 6443/tcp | head -1 | awk -F: '{print $NF}')"
mkdir -p "$ROOT/.local"
(umask 077; docker exec "$container" cat /etc/rancher/k3s/k3s.yaml |
  sed "s#server: https://.*#server: https://127.0.0.1:${port}#" > "$KUBECONFIG")
"$ROOT/bin/kubectl" wait --for=condition=Ready node --all --timeout=180s
