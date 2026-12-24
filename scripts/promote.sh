#!/usr/bin/env bash
# Usado pelo CI: traz a main para o branch demo e grava a tag da imagem publicada.
# uso: promote.sh <imagem> <sha>
set -euo pipefail
image="$1" sha="$2"
file=deploy/app/release/kustomization.yaml

git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"

# Repete se outro push chegar ao demo entre a leitura e a escrita.
for attempt in 1 2 3; do
  if git ls-remote --exit-code --heads origin demo >/dev/null; then
    git fetch -q origin demo
    # Run antigo ou reexecutado: o demo já contém este commit, e a tag atual é igual ou mais nova.
    if git merge-base --is-ancestor "$sha" origin/demo; then
      echo "demo já contém ${sha:0:7}; nada a fazer"
      exit 0
    fi
    git checkout -q -B demo origin/demo
    git merge -q --no-ff -m "chore(demo): traz a main" "$sha"
  else
    git checkout -q -B demo "$sha"
  fi

  sed -i -E "s#^( +newName: ).*#\1${image}#; s#^( +newTag: ).*#\1\"${sha}\"#" "$file"
  if ! git diff --quiet -- "$file"; then
    git commit -q -m "chore(demo): publica a imagem ${sha:0:7}" -- "$file"
  fi
  git push -q origin demo && exit 0
  echo "push recusado (tentativa $attempt)" >&2
done
exit 1
