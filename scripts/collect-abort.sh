#!/usr/bin/env bash
# Coleta, na máquina local, as evidências de um canary abortado e dispara o workflow diagnose.
# O run é público: tudo passa por `diagnose redact -local` antes de sair daqui, e a limpeza vem antes
# de qualquer corte. Se algo falhar, nada é enviado.
# uso: collect-abort.sh [--dry-run]     (--dry-run imprime o que seria enviado, sem enviar)
source "$(dirname "$0")/lib.sh"
K="$ROOT/bin/kubectl"
FILE=deploy/app/release/kustomization.yaml

fail() { echo "coleta: $*" >&2; exit 1; }
ro() { "$K" -n app get rollout api -o jsonpath="{$1}"; }
rs() { "$K" -n app get rs -l "rollouts-pod-template-hash=$1" -o jsonpath="{.items[0].spec.template.spec.containers[0]$2}"; }
rs_env() { rs "$1" ".env[?(@.name==\"$2\")].value"; }
redact() { "$tmp/diagnose" redact -local "$@"; }
note() { echo "Nota: $*" >>"$tmp/notes"; }

# "imagem:tag|RELEASE|ERROR_RATE" do arquivo de release num commit; vazio se o commit não o tem.
release_of() {
  local content
  content="$(git -C "$ROOT" show "$1:$FILE" 2>/dev/null)" || return 0
  awk '
    $1 == "newName:" { name = $2 }
    $1 == "newTag:" { tag = $2 }
    $2 == "name:" && ($3 == "RELEASE" || $3 == "ERROR_RATE") { key = $3; next }
    $1 == "value:" && key { value[key] = $2; key = "" }
    END { out = name ":" tag "|" value["RELEASE"] "|" value["ERROR_RATE"]; gsub(/"/, "", out); print out }
  ' <<<"$content"
}

# Uma tag de imagem só serve para o diff se for um commit conhecido.
known_commit() { [[ $1 =~ ^[0-9a-f]{40}$ ]] && git -C "$ROOT" cat-file -e "$1^{commit}" 2>/dev/null; }

main() {
  local dry=""
  if [ "${1:-}" = --dry-run ]; then dry=1; shift; fi
  [ $# -eq 0 ] || fail "uso: collect-abort.sh [--dry-run]"

  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' EXIT
  : >"$tmp/notes"
  # O alvo: um Rollout abortado, com a revisão do canary separada da estável.
  local aborted canary stable message
  aborted="$(ro .status.abort)"
  [ "$aborted" = true ] || fail "o rollout api não está abortado"
  canary="$(ro .status.currentPodHash)"
  stable="$(ro .status.stableRS)"
  [ -n "$canary" ] && [ -n "$stable" ] && [ "$canary" != "$stable" ] || fail "não há revisão canary distinta da estável"
  message="$(ro .status.message)"

  # Primeiro o log: os pods do canary somem pouco depois do abort.
  # --tail=-1: com seletor o padrão são 10 linhas. Sem --prefix, que quebraria chaves de várias linhas.
  # Um canary que não subiu pode não ter log, e isso não impede o diagnóstico.
  "$K" -n app logs -l "rollouts-pod-template-hash=$canary" --tail=-1 >"$tmp/logs.raw" ||
    note "logs indisponíveis ou incompletos"
  [ -s "$tmp/logs.raw" ] || note "nenhuma linha de log dos pods do canary"

  local go="$ROOT/.local/go/bin/go"
  [ -x "$go" ] || go=go
  (cd "$ROOT" && "$go" build -o "$tmp/diagnose" ./cmd/diagnose)

  local canary_image canary_release canary_rate stable_image stable_release stable_rate
  canary_image="$(rs "$canary" .image)"
  canary_release="$(rs_env "$canary" RELEASE)"
  canary_rate="$(rs_env "$canary" ERROR_RATE)"
  stable_image="$(rs "$stable" .image)"
  stable_release="$(rs_env "$stable" RELEASE)"
  stable_rate="$(rs_env "$stable" ERROR_RATE)"

  # O commit do demo que mudou o release, a partir do que o Argo CD aplicou. Pela linha principal:
  # a main entra no demo por merge (promote.sh).
  local synced commits commit current="" sha=""
  synced="$("$K" -n argocd get application api -o jsonpath='{.status.operationState.syncResult.revision}')"
  [[ $synced =~ ^[0-9a-f]{40}$ ]] || fail "o Argo CD não informou a revisão sincronizada"
  git -C "$ROOT" fetch -q origin
  commits="$(git -C "$ROOT" log --first-parent --format=%H "$synced" -- "$FILE")"
  for commit in $commits; do
    current="$(release_of "$commit")"
    if [ "$current" != "$(release_of "$commit^")" ]; then sha="$commit"; break; fi
  done
  [ -n "$sha" ] || fail "nenhum commit mudou o release"
  [ "$current" = "$canary_image|$canary_release|$canary_rate" ] ||
    fail "o release em ${sha:0:7} não bate com a imagem, o RELEASE e o ERROR_RATE do canary"

  # O release da versão estável, para o diff mostrar tudo o que mudou e não só o último commit.
  local base=""
  commits="$(git -C "$ROOT" log --first-parent --format=%H "$sha^" -- "$FILE")"
  for commit in $commits; do
    if [ "$(release_of "$commit")" = "$stable_image|$stable_release|$stable_rate" ]; then base="$commit"; break; fi
  done
  if [ -z "$base" ]; then
    base="$sha^"
    note "release da versão estável não encontrado no demo; o diff é contra o commit anterior"
  fi

  git -C "$ROOT" diff --no-color --no-ext-diff --no-textconv "$base" "$sha" -- "$FILE" >"$tmp/diff.raw"
  local canary_tag="${canary_image##*:}" stable_tag="${stable_image##*:}"
  if [ "$canary_tag" = "$stable_tag" ]; then
    note "a imagem não mudou; não há diff de código"
  elif known_commit "$stable_tag" && known_commit "$canary_tag"; then
    git -C "$ROOT" diff --no-color --no-ext-diff --no-textconv "$stable_tag..$canary_tag" >>"$tmp/diff.raw"
  else
    note "a tag de imagem $stable_tag ou $canary_tag não é um commit conhecido; sem diff de código"
  fi

  "$K" -n app get analysisrun -l "rollouts-pod-template-hash=$canary" --sort-by=.metadata.creationTimestamp \
    -o jsonpath='{range .items[*]}{.metadata.name}{" phase="}{.status.phase}{" "}{.status.message}{"\n"}{range .status.metricResults[*]}{"  "}{.name}{" "}{.phase}{" "}{.message}{"\n"}{range .measurements[*]}{"    "}{.phase}{" "}{.value}{" "}{.message}{"\n"}{end}{end}{end}' \
    >"$tmp/analysis.raw" || note "AnalysisRun indisponível"
  "$K" -n app get events --sort-by=.lastTimestamp \
    -o jsonpath='{range .items[*]}{.lastTimestamp}{" "}{.type}{" "}{.reason}{" "}{.involvedObject.kind}{"/"}{.involvedObject.name}{": "}{.message}{"\n"}{end}' \
    >"$tmp/events.raw" || note "eventos indisponíveis"

  # Quem lê precisa saber que não viu o diff inteiro.
  redact -diff <"$tmp/diff.raw" >"$tmp/diff.all"
  redact -first 12000 <"$tmp/diff.all" >"$tmp/diff"
  cmp -s "$tmp/diff" "$tmp/diff.all" || note "o diff foi cortado em 12000 caracteres"

  {
    echo "Canary abortado no Rollout app/api."
    echo "Commit do demo: $sha"
    echo "Canary: hash $canary, imagem $canary_image, RELEASE $canary_release, ERROR_RATE $canary_rate"
    echo "Estável: hash $stable, imagem $stable_image, RELEASE $stable_release, ERROR_RATE $stable_rate"
    cat "$tmp/notes"
    echo "Mensagem do Rollout: $message"
    echo "AnalysisRun:"
    cat "$tmp/analysis.raw"
  } >"$tmp/state.raw"

  # O workflow reserva 10.000 caracteres ao contexto (com o cabeçalho dele) e 40.000 ao todo.
  # Estado e eventos têm cotas próprias: dos eventos interessam os mais novos.
  redact -first 6000 <"$tmp/state.raw" >"$tmp/context"
  printf '\nEventos do namespace app (do mais antigo ao mais novo):\n' >>"$tmp/context"
  redact -last 3400 <"$tmp/events.raw" >>"$tmp/context"
  redact -last 18000 <"$tmp/logs.raw" >"$tmp/logs"

  jq -n --arg sha "$sha" --rawfile context "$tmp/context" --rawfile logs "$tmp/logs" --rawfile diff "$tmp/diff" \
    '{sha: $sha, context: $context, logs: $logs, diff: $diff}' >"$tmp/payload"
  if [ -n "$dry" ]; then
    cat "$tmp/payload"
    return 0
  fi
  # Pelo stdin: os argumentos apareceriam na lista de processos e têm limite de tamanho.
  (cd "$ROOT" && gh workflow run diagnose.yml --ref main --json) <"$tmp/payload"
  echo "coleta: diagnóstico de ${sha:0:7} disparado" >&2
}

main "$@"
