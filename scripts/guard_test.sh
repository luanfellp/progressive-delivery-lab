#!/usr/bin/env bash
# A checagem de exposição precisa falhar fechada. O `docker` é substituído por uma função.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

fail() { echo "FALHOU: $1" >&2; exit 1; }
docker() { [ "${DOCKER_RC:-0}" = 0 ] || return "$DOCKER_RC"; printf '%s' "${DOCKER_OUT:-}"; }

DOCKER_OUT=$'127.0.0.1:6550\n' api_exposed c && fail "loopback IPv4 tratado como exposto"
DOCKER_OUT=$'127.0.0.1:6550\n[::1]:6550\n' api_exposed c && fail "loopback IPv6 tratado como exposto"
DOCKER_OUT=$'0.0.0.0:6550\n' api_exposed c || fail "0.0.0.0 passou como seguro"
DOCKER_OUT=$'127.0.0.1:6550\n[::]:6550\n' api_exposed c || fail "[::] passou como seguro"
DOCKER_RC=1 api_exposed c || fail "erro do docker passou como seguro"
DOCKER_OUT='' api_exposed c || fail "saída vazia passou como segura"
echo "guard: ok"
