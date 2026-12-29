#!/usr/bin/env bash
# Coletor de abort: nada sai sem limpeza, o alvo é o commit certo e os tamanhos cabem no pedido.
# kubectl e gh são falsos; o git é real, sobre um repositório temporário.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fail() { echo "FALHOU: $1" >&2; exit 1; }

GO="$here/.local/go/bin/go"
[ -x "$GO" ] || GO=go
(cd "$here" && "$GO" build -o "$tmp/diagnose-real" ./cmd/diagnose)

# Histórico do demo como o promote.sh o produz: a main entra por merge e a imagem nova vem depois.
git init -q --bare "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/work" 2>/dev/null
cd "$tmp/work"
git config user.name teste; git config user.email teste@example.invalid
file=deploy/app/release/kustomization.yaml
git checkout -q -b main
mkdir -p deploy/app/release scripts bin
cp "$here/$file" "$file"
cp "$here/scripts/collect-abort.sh" "$here/scripts/lib.sh" scripts/
echo 'versao um' > app.txt
git add deploy scripts app.txt && git commit -qm "código um"
image_a="$(git rev-parse HEAD)"
release() { # imagem RELEASE ERROR_RATE mensagem
  sed -i -E "s#^( +newName: ).*#\1ghcr.io/dono/repo#; s#^( +newTag: ).*#\1\"$1\"#" "$file"
  sed -i "/name: RELEASE/{n;s/value: .*/value: \"$2\"/}; /name: ERROR_RATE/{n;s/value: .*/value: \"$3\"/}" "$file"
  git commit -qm "$4" -- "$file"
}
git checkout -q -b demo
release "$image_a" 1 0 "publica um"
git checkout -q main
echo 'MUDANCA-DO-CODIGO de 10.9.8.7' >> app.txt
mkdir -p docs; echo 'DOCUMENTO-MUDOU' > docs/nota.md; echo 'CODIGO-NOVO' > zz.go; git add docs zz.go
git commit -qam "código dois"
image_b="$(git rev-parse HEAD)"
git checkout -q demo
release "$image_a" 2 0.5 "injeta erro"
injected="$(git rev-parse HEAD)"
git merge -q --no-ff -m "traz a main" main >/dev/null
release "$image_b" 2 0.5 "publica dois"
published="$(git rev-parse HEAD)"
# Um merge que só mexe no comentário do arquivo de release não cria revisão.
git checkout -q main
sed -i '1s/.*/# comentário novo/' "$file"
git commit -qam "comentário"
git checkout -q demo
git merge -q --no-ff -m "traz a main de novo" main >/dev/null
synced="$(git rev-parse HEAD)"
git push -q origin main demo

token="ghp_$(printf 'a%.0s' $(seq 1 30))"
pem_body="MIIEvQIBADAN""BgkqhkiG9w0BAQEFAASCBKcwggSj"
{
  echo "inicio-antigo-do-log"
  for _ in $(seq 1 300); do echo "linha de enchimento com acentuação ção ção ção ção"; done
  # A chave atravessa o ponto de corte dos últimos 18000 caracteres.
  echo "-----BEGIN PRIVATE ""KEY-----"
  for _ in $(seq 1 100); do echo "$pem_body"; done
  echo "-----END PRIVATE KEY-----"
  for _ in $(seq 1 280); do echo "linha de enchimento com acentuação ção ção ção ção"; done
  echo "GET /api/items respondeu 500 token=$token ip 10.244.1.7"
} > "$tmp/logs.txt"
{
  echo "EVENTO-ANTIGO"
  for _ in $(seq 1 200); do echo "2026-01-01T00:00:00Z Normal Pulled Pod/api-x: enchimento de evento"; done
  echo "2026-01-01T00:05:00Z Warning EVENTO-NOVO Rollout/api: abortado em 10.244.2.9"
} > "$tmp/events.txt"

cat > bin/kubectl <<'FAKE'
#!/usr/bin/env bash
case "$*" in
  *"get rollout api"*.status.abort*) printf '%s' "$ABORT" ;;
  *"get rollout api"*.status.currentPodHash*) printf 'novo111' ;;
  *"get rollout api"*.status.stableRS*) printf 'velho222' ;;
  *"get rollout api"*.status.message*) printf 'MENSAGEM-DO-ROLLOUT token=%s' "$TOKEN_FALSO" ;;
  *"get application api"*syncResult.revision*) printf '%s' "$SYNCED" ;;
  *"get rs -l rollouts-pod-template-hash=novo111"*image*) printf 'ghcr.io/dono/repo:%s' "$CANARY_TAG" ;;
  *"get rs -l rollouts-pod-template-hash=novo111"*RELEASE*) printf '%s' "$CANARY_RELEASE" ;;
  *"get rs -l rollouts-pod-template-hash=novo111"*ERROR_RATE*) printf '%s' "${CANARY_RATE:-0.5}" ;;
  *"get rs -l rollouts-pod-template-hash=velho222"*image*) printf 'ghcr.io/dono/repo:%s' "$STABLE_TAG" ;;
  *"get rs -l rollouts-pod-template-hash=velho222"*RELEASE*) printf '1' ;;
  *"get rs -l rollouts-pod-template-hash=velho222"*ERROR_RATE*) printf '0' ;;
  *"get analysisrun -l rollouts-pod-template-hash=novo111"*) printf 'api-novo111-2 phase=Failed\n' ;;
  *"get events"*) cat "$FAKE_DIR/events.txt" ;;
  *"logs -l rollouts-pod-template-hash=novo111"*--tail=-1*)
    # Os pods do canary somem pouco depois do abort: o log vem antes da compilação.
    [ ! -e "$FAKE_DIR/built" ] || { echo "log pedido depois da compilação" >&2; exit 1; }
    [ -z "${LOGS_FAIL:-}" ] || { echo "erro ao ler logs" >&2; exit 1; }
    cat "$FAKE_DIR/logs.txt" ;;
  *) echo "kubectl falso: chamada inesperada: $*" >&2; exit 1 ;;
esac
FAKE
mkdir "$tmp/path"
cat > "$tmp/path/gh" <<'FAKE'
#!/usr/bin/env bash
echo "$*" > "$FAKE_DIR/gh.args"
cat > "$FAKE_DIR/gh.stdin"
FAKE
# O coletor compila o diagnose; o go falso entrega o binário pronto (ou um que falha).
cat > "$tmp/path/go" <<'FAKE'
#!/usr/bin/env bash
touch "$FAKE_DIR/built"
[ "$1 $2" = "build -o" ] && cp "$REDACTOR" "$3"
FAKE
printf '#!/bin/sh\nexit 1\n' > "$tmp/redact-quebrado"
chmod +x bin/kubectl "$tmp/path/gh" "$tmp/path/go" "$tmp/redact-quebrado"

export PATH="$tmp/path:$PATH" FAKE_DIR="$tmp" REDACTOR="$tmp/diagnose-real" TOKEN_FALSO="$token"
export ABORT=true SYNCED="$synced" CANARY_TAG="$image_b" CANARY_RELEASE=2 STABLE_TAG="$image_a"
collect() { rm -f "$tmp/gh.args" "$tmp/gh.stdin" "$tmp/built"; scripts/collect-abort.sh "$@" >"$tmp/out" 2>"$tmp/err"; }
field() { jq -r ".$1" "$tmp/gh.stdin"; }
size() { jq ".$1 | length" "$tmp/gh.stdin"; }
has() { grep -qF -- "$2" <<<"$(field "$1")" || fail "$1 não traz: $2"; }
refused() { # motivo
  collect && fail "$1: o coletor deveria falhar"
  [ ! -e "$tmp/gh.args" ] || fail "$1: o gh foi chamado"
}

collect || fail "coleta: $(cat "$tmp/err")"
[ "$(cat "$tmp/gh.args")" = "workflow run diagnose.yml --ref main --json" ] || fail "chamada do gh: $(cat "$tmp/gh.args")"
[ "$(jq -c 'keys' "$tmp/gh.stdin")" = '["context","diff","logs","sha"]' ] || fail "campos enviados"
[ "$(field sha)" = "$published" ] || fail "sha: esperado o commit que mudou o release"
for secret in "$token" 10.244.1.7 10.244.2.9 10.9.8.7 MIIEvQ BKcwgg; do
  grep -qF "$secret" "$tmp/gh.stdin" && fail "vazou: $secret"
done
[ "$(size context)" -le 9500 ] || fail "contexto com $(size context)"
[ $(($(size logs) + $(size diff))) -le 30000 ] || fail "logs e diff passam de 30000"
for want in MENSAGEM-DO-ROLLOUT api-novo111-2 EVENTO-NOVO; do has context "$want"; done
grep -q EVENTO-ANTIGO <<<"$(field context)" && fail "o corte dos eventos deve manter os mais novos"
has logs "respondeu 500"
grep -q inicio-antigo-do-log <<<"$(field logs)" && fail "o corte do log deve manter o fim"
has diff '+            value: "0.5"'
has diff MUDANCA-DO-CODIGO
has context "ERROR_RATE 0.5"
grep -q "diff foi cortado" <<<"$(field context)" && fail "aviso de corte sem corte"
[[ $(field diff) == *CODIGO-NOVO*DOCUMENTO-MUDOU* ]] || fail "o diff deve pôr o código antes dos documentos"
[ "$(field diff | grep -m1 '^diff --git')" = "diff --git a/$file b/$file" ] || fail "o diff do release vem primeiro"
cp "$tmp/gh.stdin" "$tmp/sent.json"

collect --dry-run || fail "dry-run: $(cat "$tmp/err")"
[ ! -e "$tmp/gh.args" ] || fail "--dry-run chamou o gh"
cmp -s "$tmp/out" "$tmp/sent.json" || fail "--dry-run não imprime o que seria enviado"

REDACTOR="$tmp/redact-quebrado" refused "redact com erro"
[ ! -s "$tmp/out" ] || fail "redact com erro: algo foi impresso"
ABORT="" refused "rollout não abortado"
CANARY_RELEASE=9 refused "release que não bate"
CANARY_RATE=0 refused "ERROR_RATE que não bate"
CANARY_TAG="$image_a" refused "imagem que não bate"
SYNCED="" refused "sem revisão sincronizada"

LOGS_FAIL=1 collect || fail "sem logs: $(cat "$tmp/err")"
has context "logs indisponíveis"

# Imagem estável que não é um commit (carregada no cluster à mão): sem diff de código, e o motivo no contexto.
STABLE_TAG=local collect || fail "tag local: $(cat "$tmp/err")"
has context "não é um commit conhecido"
grep -q MUDANCA-DO-CODIGO <<<"$(field diff)" && fail "tag local: diff de código inesperado"

# O caso de e2e.sh ruim: só o release muda, a imagem é a mesma.
SYNCED="$injected" CANARY_TAG="$image_a" collect || fail "mesma imagem: $(cat "$tmp/err")"
[ "$(field sha)" = "$injected" ] || fail "mesma imagem: sha errado"
has diff '+            value: "0.5"'
grep -q MUDANCA-DO-CODIGO <<<"$(field diff)" && fail "mesma imagem: diff de código inesperado"
has context "a imagem não mudou"
git -C "$tmp/work" checkout -q main; seq 1 3000 > "$tmp/work/grande.go"; git -C "$tmp/work" add grande.go; git -C "$tmp/work" commit -qm "código três"
image_c="$(git -C "$tmp/work" rev-parse HEAD)"
git -C "$tmp/work" checkout -q demo; release "$image_c" 3 0.5 "publica três"; git push -q origin demo
SYNCED="$(git rev-parse HEAD)" CANARY_TAG="$image_c" CANARY_RELEASE=3 collect || fail "diff grande: $(cat "$tmp/err")"
has context "diff foi cortado"
echo "collect: ok"
