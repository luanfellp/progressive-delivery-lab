#!/usr/bin/env bash
# Exercita o promote.sh num repositório descartável: primeiro e segundo deploy, mantendo o ERROR_RATE do demo.
set -euo pipefail
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
git init -q --bare "$tmp/origin.git"
git clone -q "$tmp/origin.git" "$tmp/work" 2>/dev/null
cd "$tmp/work"
git config user.name teste; git config user.email teste@example.invalid
git checkout -q -b main
mkdir -p deploy/app/release scripts
cp "$here/deploy/app/release/kustomization.yaml" deploy/app/release/
cp "$here/scripts/promote.sh" scripts/
git add . && git commit -qm base && git push -q origin main
file=deploy/app/release/kustomization.yaml

fail() { echo "FALHOU: $1" >&2; exit 1; }
show() { git show "origin/demo:$file"; }

scripts/promote.sh ghcr.io/dono/app "$(git rev-parse main)"
show | grep -q 'newName: ghcr.io/dono/app' || fail "imagem não gravada no primeiro deploy"
show | grep -q "newTag: \"$(git rev-parse main)\"" || fail "tag não gravada no primeiro deploy"

# Um commit de demonstração no demo e depois um commit novo na main.
sed -i '/name: ERROR_RATE/{n;s/value: .*/value: "0.5"/}' "$file"
git commit -qam "demo ruim" && git push -q origin demo
git checkout -q main && echo novo > codigo && git add codigo && git commit -qm codigo && git push -q origin main
scripts/promote.sh ghcr.io/dono/app "$(git rev-parse main)"
show | grep -q "newTag: \"$(git rev-parse main)\"" || fail "tag não atualizada"
show | grep -q 'value: "0.5"' || fail "o ERROR_RATE do demo foi perdido"
git cat-file -e origin/demo:codigo || fail "a main não chegou ao demo"

# Um run antigo do CI, reexecutado, não pode voltar a imagem.
old="$(git rev-parse main~1)"
git checkout -q main
scripts/promote.sh ghcr.io/dono/app "$old"
git fetch -q origin demo
show | grep -q "newTag: \"$(git rev-parse main)\"" || fail "um run antigo voltou a tag"
echo "promote: ok"
