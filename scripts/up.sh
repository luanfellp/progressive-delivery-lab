#!/usr/bin/env bash
# Sobe o emulador e cria o cluster. Pode ser executado várias vezes.
source "$(dirname "$0")/lib.sh"
# O kubelet do k3s morre com "too many open files" quando o limite de inotify é baixo.
if [ "$(cat /proc/sys/fs/inotify/max_user_instances)" -lt 512 ]; then
  cat >&2 <<'MSG'
Limite fs.inotify.max_user_instances abaixo de 512. Ajuste (exige sudo):
  echo 'fs.inotify.max_user_instances=512' | sudo tee /etc/sysctl.d/99-inotify.conf
  sudo sysctl --system
MSG
  exit 1
fi
"$ROOT/scripts/tools.sh"
"$ROOT/scripts/build-emulator.sh"

# O k3s nasce na rede bridge: sem este padrão, a API abriria para a rede antes de qualquer checagem.
if [ "$(docker network inspect bridge --format '{{index .Options "com.docker.network.bridge.host_binding_ipv4"}}')" != 127.0.0.1 ]; then
  echo 'O Docker não publica em 127.0.0.1 por padrão. Defina "ip": "127.0.0.1" em /etc/docker/daemon.json (veja o README).' >&2
  exit 1
fi

# Portas publicadas por contêineres desta rede escutam só no loopback por padrão.
docker network inspect "$NETWORK" >/dev/null 2>&1 ||
  docker network create -o com.docker.network.bridge.host_binding_ipv4=127.0.0.1 "$NETWORK" >/dev/null

if [ -z "$(docker ps -q --filter "name=^${EMULATOR}$")" ]; then
  docker rm -f "$EMULATOR" >/dev/null 2>&1 || true
  docker run -d --name "$EMULATOR" --network "$NETWORK" --network-alias floci-gcp \
    -p 127.0.0.1:4588:4588 -p '[::1]:4588:4588' \
    -v /var/run/docker.sock:/var/run/docker.sock \
    --group-add "$(stat -c %g /var/run/docker.sock)" \
    -e JAVA_TOOL_OPTIONS=-Xmx256m \
    -e FLOCI_GCP_HOSTNAME=floci-gcp \
    -e FLOCI_GCP_BASE_URL=http://floci-gcp:4588 \
    -e FLOCI_GCP_DOCKER_NETWORK="$NETWORK" \
    -e FLOCI_GCP_SERVICES_GKE_DOCKER_NETWORK="$NETWORK" \
    "$EMULATOR_IMAGE" >/dev/null
fi

for _ in $(seq 1 60); do
  code="$(curl -s -o /dev/null -w '%{http_code}' "$API" || true)"
  [[ "$code" == 200 || "$code" == 404 ]] && break
  sleep 2
done
[[ "$code" == 200 || "$code" == 404 ]] || { echo "Emulador não respondeu (HTTP $code). Veja: docker logs $EMULATOR" >&2; exit 1; }

# O emulador guarda tudo em memória: se ele não conhece o cluster, o state é antigo.
if [ "$code" = 404 ]; then
  rm -f "$ROOT"/infra/terraform/terraform.tfstate*
  remove_cluster_leftovers
fi

terraform -chdir="$ROOT/infra/terraform" init -input=false >/dev/null
apply_rc=0
terraform -chdir="$ROOT/infra/terraform" apply -input=false -auto-approve || apply_rc=$?

# A API do k3s aceita qualquer token como administrador. Confere mesmo que o apply tenha falhado.
container="$(k3s_container)"
if [ -n "$container" ] && api_exposed "$container"; then
  echo "Não foi possível confirmar que a API do cluster escuta só no loopback. Destruindo o ambiente." >&2
  "$ROOT/scripts/down.sh" >&2
  exit 1
fi
[ "$apply_rc" = 0 ] || exit "$apply_rc"
"$ROOT/scripts/kubeconfig.sh"
