#!/usr/bin/env bash
# Destrói o cluster, o emulador, a rede, o state e o kubeconfig do laboratório.
source "$(dirname "$0")/lib.sh"
if [ -n "$(docker ps -q --filter "name=^${EMULATOR}$")" ] && [ -f "$ROOT/infra/terraform/terraform.tfstate" ]; then
  # Uma falha aqui não pode impedir a remoção dos contêineres.
  terraform -chdir="$ROOT/infra/terraform" destroy -input=false -auto-approve ||
    echo "Aviso: terraform destroy falhou; removendo os contêineres mesmo assim." >&2
fi
docker rm -f "$EMULATOR" >/dev/null 2>&1 || true
remove_cluster_leftovers
docker network rm "$NETWORK" >/dev/null 2>&1 || true
rm -f "$ROOT"/infra/terraform/terraform.tfstate* "$KUBECONFIG"
