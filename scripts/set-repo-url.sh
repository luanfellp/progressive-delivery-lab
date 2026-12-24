#!/usr/bin/env bash
# Para um fork: troca o repositório lido pelo Argo CD. A imagem é definida pelo CI do próprio fork.
# uso: set-repo-url.sh <dono/repositorio>
source "$(dirname "$0")/lib.sh"
[[ "${1:-}" =~ ^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$ ]] || { echo "uso: $0 <dono/repositorio>" >&2; exit 1; }
sed -i -E "s#https://github.com/[^/ ]+/[^/ ]+\.git#https://github.com/$1.git#" "$ROOT"/argocd/root.yaml "$ROOT"/argocd/apps/*.yaml
