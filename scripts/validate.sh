#!/usr/bin/env bash
# Os mesmos portões de validação estática do CI.
source "$(dirname "$0")/lib.sh"
cd "$ROOT"
"$ROOT/scripts/ci-tools.sh"
"$ROOT/scripts/tools.sh"
BIN="$ROOT/.local/bin"

echo ">> Terraform"
terraform -chdir=infra/terraform fmt -check
terraform -chdir=infra/terraform init -backend=false -input=false >/dev/null
terraform -chdir=infra/terraform validate

echo ">> Manifests"
for dir in deploy/app platform/prometheus platform/grafana; do
  bin/kubectl kustomize "$dir" | "$BIN/kubeconform" -strict -summary -ignore-missing-schemas
done

echo ">> Configuração insegura (Trivy)"
rendered="$(mktemp -d)"
for dir in deploy/app platform/prometheus platform/grafana; do
  bin/kubectl kustomize "$dir" > "$rendered/$(basename "$dir").yaml"
done
for target in "$rendered" infra/terraform Dockerfile; do
  "$BIN/trivy" config --quiet --severity HIGH,CRITICAL --exit-code 1 "$target"
done
rm -rf "$rendered"

echo ">> Segredos no histórico"
"$BIN/gitleaks" git --redact --exit-code 1
