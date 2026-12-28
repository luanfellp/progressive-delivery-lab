#!/usr/bin/env bash
# Teste de ponta a ponta pelo Git: commits no branch demo, lidos pelo Argo CD.
# uso: e2e.sh [bom] [ruim] [sync]      (sem argumentos, roda os três)
# Com DIAGNOSE=1, o caso ruim envia as evidências do abort ao workflow diagnose antes do revert.
# Exige o ambiente no ar (up.sh, platform.sh, argocd/root.yaml) e permissão de push no demo.
source "$(dirname "$0")/lib.sh"
K="$ROOT/bin/kubectl"
WT="$ROOT/.local/demo"
FILE=deploy/app/release/kustomization.yaml

log() { echo "$(date +%T) $*"; }
fail() { log "FALHOU: $*" >&2; exit 1; }
ro() { "$K" -n app get rollout api -o jsonpath="{$1}"; }
weights() { "$K" -n app get httproute api -o jsonpath='{.spec.rules[0].backendRefs[*].weight}'; }
last_run() { "$K" -n app get analysisrun --sort-by=.metadata.creationTimestamp -o jsonpath='{.items[-1:].status.phase}'; }

sync_demo() {
  [ -d "$WT" ] || git -C "$ROOT" worktree add -q --detach "$WT"
  git -C "$WT" fetch -q origin demo
  git -C "$WT" checkout -q --detach origin/demo
}

# Grava RELEASE e ERROR_RATE no demo e pede ao Argo CD que releia o Git.
push_release() { # release error_rate mensagem
  sync_demo
  sed -i "/name: RELEASE/{n;s/value: .*/value: \"$1\"/}; /name: ERROR_RATE/{n;s/value: .*/value: \"$2\"/}" "$WT/$FILE"
  git -C "$WT" commit -q -m "$3" -- "$FILE"
  push
}
push() {
  git -C "$WT" push -q origin HEAD:demo || {
    git -C "$WT" fetch -q origin demo
    git -C "$WT" rebase -q origin/demo
    git -C "$WT" push -q origin HEAD:demo
  }
  log "enviado ao demo: $(git -C "$WT" log -1 --format='%h %s')"
  "$K" -n argocd annotate application api argocd.argoproj.io/refresh=hard --overwrite >/dev/null
}

# Reverte o commit que injetou a falha, e não o último do demo: o CI pode ter commitado depois.
FAULT_SHA=""
revert_fault() {
  [ -n "$FAULT_SHA" ] || return 0
  sync_demo
  git -C "$WT" revert --no-commit "$FAULT_SHA"
  git -C "$WT" commit -q -m "revert(demo): remove a taxa de erro injetada"
  push
  FAULT_SHA=""
}

# Com prazo: um comando preso aqui atrasaria o revert da falha.
collect() { timeout -k 10 180 "$ROOT/scripts/collect-abort.sh"; }

wait_new_revision() { # hash_anterior
  local hash
  for _ in $(seq 1 60); do
    hash="$(ro .status.currentPodHash)" || hash=""
    [ -n "$hash" ] && [ "$hash" != "$1" ] && return 0
    sleep 5
  done
  fail "a revisão nova não apareceu"
}
wait_phase() { # fase
  local now last=""
  for _ in $(seq 1 90); do
    now="$(ro .status.phase) passo=$(ro .status.currentStepIndex) pesos=$(weights)"
    [ "$now" != "$last" ] && { log "$now"; last="$now"; }
    case "$now" in "$1"*) return 0 ;; esac
    sleep 5
  done
  fail "o rollout não chegou a $1"
}
wait_weights() { # "estavel canary"
  for _ in $(seq 1 90); do
    [ "$(weights)" = "$1" ] && return 0
    sleep 2
  done
  fail "os pesos não chegaram a $1"
}

deploy_good() {
  local before; before="$(ro .status.currentPodHash)"
  push_release "$(date +%s)" 0 "chore(demo): entrega uma versão boa"
  wait_new_revision "$before"
  wait_phase Healthy
  [ "$(last_run)" = Successful ] || fail "a análise não aprovou"
  wait_weights "100 0"
  log "OK: versão boa promovida a 100%"
}

deploy_bad() {
  local before stable; before="$(ro .status.currentPodHash)"; stable="$(ro .status.stableRS)"
  push_release "$(date +%s)" 0.5 "chore(demo): injeta 50% de erro"
  FAULT_SHA="$(git -C "$WT" rev-parse HEAD)"
  wait_new_revision "$before"
  wait_phase Degraded
  [ "$(last_run)" = Failed ] || fail "a análise não reprovou"
  [ "$(weights)" = "100 0" ] || fail "o tráfego não voltou: $(weights)"
  [ "$(ro .status.stableRS)" = "$stable" ] || fail "a versão estável mudou"
  log "OK: versão ruim abortada, tráfego na estável"

  if [ "${DIAGNOSE:-}" = 1 ]; then
    collect || log "aviso: a coleta falhou; segue com o revert"
  fi

  revert_fault
  wait_phase Healthy
  log "OK: git revert devolve o rollout ao estado saudável"
}

wait_sync() { # finishedAt da operação anterior
  local state
  for _ in $(seq 1 60); do
    state="$("$K" -n argocd get application api -o jsonpath='{.status.operationState.phase} {.status.operationState.finishedAt}')"
    [ "${state%% *}" = Succeeded ] && [ "${state#* }" != "$1" ] && return 0
    sleep 2
  done
  fail "o sync não terminou"
}

# Um sync no meio do canary não pode reescrever os pesos, e um commit novo recomeça em 20%.
mid_sync() {
  local before first previous; before="$(ro .status.currentPodHash)"
  push_release "$(date +%s)" 0 "chore(demo): entrega a primeira de duas versões"
  wait_new_revision "$before"
  wait_weights "80 20"
  previous="$("$K" -n argocd get application api -o jsonpath='{.status.operationState.finishedAt}')"
  sleep 2 # o horário da operação tem resolução de segundo
  "$K" -n argocd patch application api --type merge \
    -p '{"operation":{"sync":{"syncOptions":["CreateNamespace=true","RespectIgnoreDifferences=true"]}}}' >/dev/null
  wait_sync "$previous"
  [ "$(weights)" = "80 20" ] || fail "o sync reescreveu os pesos: $(weights)"
  log "OK: sync manual concluído com os pesos em 80/20"

  # Só com a primeira em 50% dá para provar que a segunda recomeçou em 20%.
  first="$(ro .status.currentPodHash)"
  wait_weights "50 50"
  push_release "$(date +%s)1" 0 "chore(demo): entrega a segunda versão no meio do canary"
  wait_new_revision "$first"
  wait_weights "80 20"
  [ "$(ro .status.currentStepIndex)" -le 1 ] || fail "a revisão nova não recomeçou"
  log "OK: a revisão nova recomeçou em 20%"
  wait_phase Healthy
}

# Depois de cada caso o Argo CD precisa enxergar o cluster igual ao Git.
assert_synced() {
  for _ in $(seq 1 24); do
    [ "$("$K" -n argocd get application api -o jsonpath='{.status.sync.status}')" = Synced ] && return 0
    sleep 5
  done
  fail "a Application api ficou OutOfSync"
}

main() {
  [ $# -gt 0 ] || set -- bom ruim sync
  [ "$(ro .status.phase)" = Healthy ] || fail "o rollout precisa começar saudável"
  for case_name in "$@"; do
    log "== $case_name"
    case "$case_name" in
      bom) deploy_good ;;
      ruim) deploy_bad ;;
      sync) mid_sync ;;
      estado) ;;
      *) fail "caso desconhecido: $case_name" ;;
    esac
    assert_synced
  done
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  trap revert_fault EXIT
  main "$@"
fi
