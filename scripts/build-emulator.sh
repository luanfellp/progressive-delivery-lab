#!/usr/bin/env bash
# Compila a variante em Java do floci-gcp quando a CPU não roda a imagem oficial.
source "$(dirname "$0")/lib.sh"
[[ "$EMULATOR_IMAGE" == floci-gcp-jvm:* ]] || exit 0
docker image inspect "$EMULATOR_IMAGE" >/dev/null 2>&1 && exit 0

src="$ROOT/.local/floci-gcp-$FLOCI_VERSION"
[ -d "$src" ] || git clone -q --depth 1 --branch "$FLOCI_VERSION" https://github.com/floci-io/floci-gcp "$src"
[[ "$(git -C "$src" rev-parse HEAD)" == "$FLOCI_COMMIT_PREFIX"* ]] || {
  echo "O commit da tag $FLOCI_VERSION não é o esperado." >&2; exit 1; }
# Sem BuildKit, `COPY --chmod` não existe: troca por um RUN equivalente.
sed -E 's#^COPY --chmod=755 (.*) (/usr/local/bin/docker-entrypoint.sh)#COPY \1 \2\nRUN chmod 755 \2#' \
  "$src/docker/Dockerfile" > "$ROOT/.local/Dockerfile.emulator"
docker build -f "$ROOT/.local/Dockerfile.emulator" --build-arg VERSION="$FLOCI_VERSION" -t "$EMULATOR_IMAGE" "$src"
