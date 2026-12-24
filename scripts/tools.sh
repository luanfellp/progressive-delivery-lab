#!/usr/bin/env bash
# Baixa as ferramentas fixadas para bin/, sem alterar o sistema.
source "$(dirname "$0")/lib.sh"
KUBECTL_VERSION=v1.37.4
mkdir -p "$ROOT/bin"
if ! "$ROOT/bin/kubectl" version --client 2>/dev/null | grep -q "$KUBECTL_VERSION"; then
  url="https://dl.k8s.io/release/$KUBECTL_VERSION/bin/linux/amd64/kubectl"
  curl -fsSL -o "$ROOT/bin/kubectl" "$url"
  echo "$(curl -fsSL "$url.sha256")  $ROOT/bin/kubectl" | sha256sum -c -
  chmod +x "$ROOT/bin/kubectl"
fi

GO_VERSION=go1.27.5
if ! "$ROOT/.local/go/bin/go" version 2>/dev/null | grep -q "$GO_VERSION "; then
  file="$GO_VERSION.linux-amd64.tar.gz"
  sum="$(curl -fsSL 'https://go.dev/dl/?mode=json&include=all' |
    python3 -I -c 'import sys,json; f=sys.argv[1]; print(next(x["sha256"] for r in json.load(sys.stdin) for x in r["files"] if x["filename"]==f))' "$file")"
  tmp="$(mktemp -d)"
  curl -fsSL -o "$tmp/$file" "https://go.dev/dl/$file"
  echo "$sum  $tmp/$file" | sha256sum -c -
  rm -rf "$ROOT/.local/go"; mkdir -p "$ROOT/.local"
  tar -C "$ROOT/.local" -xzf "$tmp/$file"
  rm -rf "$tmp"
fi
