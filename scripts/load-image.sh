#!/usr/bin/env bash
# Leva uma imagem local para o k3s, sem registro.
source "$(dirname "$0")/lib.sh"
image="${1:-lab-api:local}"
docker save "$image" | docker exec -i "$(k3s_container)" ctr -n k8s.io images import -
