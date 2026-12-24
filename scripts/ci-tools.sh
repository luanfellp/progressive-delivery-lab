#!/usr/bin/env bash
# Baixa kubeconform, trivy e gitleaks em .local/bin, conferindo o checksum de cada release.
source "$(dirname "$0")/lib.sh"
BIN="$ROOT/.local/bin"
mkdir -p "$BIN"

fetch() { # nome url_do_release arquivo arquivo_de_checksums
  [ -x "$BIN/$1" ] && return 0
  local tmp
  tmp="$(mktemp -d)"
  curl -fsSL -o "$tmp/$3" "$2/$3"
  curl -fsSL -o "$tmp/sums" "$2/$4"
  (cd "$tmp" && grep -E " [ *]?$3\$" sums | sha256sum -c -)
  tar -xzf "$tmp/$3" -C "$BIN" "$1"
  rm -rf "$tmp"
}

fetch kubeconform https://github.com/yannh/kubeconform/releases/download/v0.8.0 kubeconform-linux-amd64.tar.gz CHECKSUMS
fetch trivy https://github.com/aquasecurity/trivy/releases/download/v0.77.0 trivy_0.77.0_Linux-64bit.tar.gz trivy_0.77.0_checksums.txt
fetch gitleaks https://github.com/gitleaks/gitleaks/releases/download/v8.30.1 gitleaks_8.30.1_linux_x64.tar.gz gitleaks_8.30.1_checksums.txt
