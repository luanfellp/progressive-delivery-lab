#!/usr/bin/env bash
# A falha injetada precisa ser revertida mesmo que o CI tenha commitado no demo depois dela.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
git init -q --bare "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/work" 2>/dev/null
cd "$tmp/work"
git config user.name teste; git config user.email teste@example.invalid
git checkout -q -b demo
mkdir -p deploy/app/release scripts
cp "$here/deploy/app/release/kustomization.yaml" deploy/app/release/
cp "$here/scripts/e2e.sh" "$here/scripts/lib.sh" scripts/
git add . && git commit -qm base && git push -q origin demo
file=deploy/app/release/kustomization.yaml
fail() { echo "FALHOU: $1" >&2; exit 1; }
show() { git -C "$tmp/work" fetch -q origin demo; git -C "$tmp/work" show "origin/demo:$file"; }

(
  source scripts/e2e.sh
  K=true # sem cluster
  push_release 1 0.5 "injeta" >/dev/null
  FAULT_SHA="$(git -C "$WT" rev-parse HEAD)"
  # O CI publica outra imagem enquanto o canary ruim roda.
  sync_demo
  sed -i -E 's#^( +newTag: ).*#\1"tag-do-ci"#' "$WT/$file"
  git -C "$WT" commit -qam ci && git -C "$WT" push -q origin HEAD:demo
  revert_fault >/dev/null
)
show | grep -q 'value: "0.5"' && fail "ERROR_RATE=0.5 ficou no demo"
show | grep -q 'newTag: "tag-do-ci"' || fail "a tag do CI foi revertida"

# Interrompido no meio do caso ruim: a saída do script reverte.
(
  source scripts/e2e.sh
  K=true
  trap revert_fault EXIT
  push_release 2 0.5 "injeta de novo" >/dev/null
  FAULT_SHA="$(git -C "$WT" rev-parse HEAD)"
  exit 1
) >/dev/null || true
show | grep -q 'value: "0.5"' && fail "a interrupção deixou a falha no demo"
echo "e2e: ok"
