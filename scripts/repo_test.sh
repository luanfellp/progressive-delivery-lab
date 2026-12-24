#!/usr/bin/env bash
# Um clone novo precisa ter todos os scripts que existem aqui e todos os que são chamados.
set -euo pipefail
cd "$(dirname "$0")/.."
missing=0
for f in scripts/*.sh $(grep -rhoE 'scripts/[A-Za-z0-9_-]+\.sh' scripts README.md .github | sort -u); do
  git ls-files --error-unmatch "$f" >/dev/null 2>&1 || { echo "FALHOU: $f não está no Git" >&2; missing=1; }
done
[ "$missing" = 0 ] && echo "repo: ok"
