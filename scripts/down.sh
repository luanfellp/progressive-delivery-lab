#!/usr/bin/env bash
# Destrói o cluster, o emulador, a rede, o state e o kubeconfig do laboratório.
source "$(dirname "$0")/lib.sh"
if [ -n "$(docker ps -q --filter "name=^${EMULATOR}$")" ] && [ -f "$ROOT/infra/terraform/terraform.tfstate" ]; then
  terraform -chdir="$ROOT/infra/terraform" destroy -input=false -auto-approve
fi
docker rm -f "$EMULATOR" >/dev/null 2>&1 || true
remove_cluster_leftovers
docker network rm "$NETWORK" >/dev/null 2>&1 || true
rm -f "$ROOT"/infra/terraform/terraform.tfstate* "$KUBECONFIG"
