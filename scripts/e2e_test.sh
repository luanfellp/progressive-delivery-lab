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

# A coleta das evidências roda antes do revert, e a falha dela não o impede.
bad_case() { # valor de DIAGNOSE
  (
    source scripts/e2e.sh
    K=true
    # Sem cluster: o caso ruim enxerga um rollout que abortou.
    ro() { case "$1" in .status.stableRS) echo estavel ;; esac; }
    last_run() { echo Failed; }
    weights() { echo "100 0"; }
    wait_new_revision() { :; }
    wait_phase() { :; }
    collect() {
      show | grep -q 'value: "0.5"' && echo "coletou antes do revert" >>"$tmp/coleta"
      return 1
    }
    trap revert_fault EXIT
    DIAGNOSE="$1" deploy_bad
  )
}
: >"$tmp/coleta"
out="$(bad_case 1 2>&1)" || fail "a falha da coleta derrubou o caso ruim: $out"
grep -q "coletou antes do revert" "$tmp/coleta" || fail "a coleta não rodou antes do revert"
grep -q "a coleta falhou" <<<"$out" || fail "a falha da coleta não foi avisada"
show | grep -q 'value: "0.5"' && fail "a falha da coleta impediu o revert"
: >"$tmp/coleta"
bad_case "" >/dev/null 2>&1 || fail "o caso ruim sem DIAGNOSE falhou"
[ ! -s "$tmp/coleta" ] || fail "a coleta rodou sem DIAGNOSE=1"
echo "e2e: ok"
