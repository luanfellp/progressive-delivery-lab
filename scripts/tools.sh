#!/usr/bin/env bash
# Baixa as ferramentas fixadas para bin/, sem alterar o sistema.
source "$(dirname "$0")/lib.sh"
KUBECTL_VERSION=v1.37.4
mkdir -p "$ROOT/bin"
if ! "$ROOT/bin/kubectl" version --client 2>/dev/null | grep -q "$KUBECTL_VERSION"; then
  url="https://dl.k8s.io/release/$KUBECTL_VERSION/bin/linux/amd64/kubectl"
  curl -fsSL -o "$ROOT/bin/kubectl" "$url"
  echo "$(curl -fsSL "$url.sha256")  $ROOT/bin/kubectl" | sha256sum -c -
  chmod +x "$ROOT/bin/kubectl"
fi
