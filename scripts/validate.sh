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
# Esquemas dos CRDs (Rollout, AnalysisTemplate, HTTPRoute, Application) num commit fixo do catálogo.
CRDS="https://raw.githubusercontent.com/datreeio/CRDs-catalog/949aa8790a8382b195262b7b0655f7c91989fb62/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json"
check() { "$BIN/kubeconform" -strict -summary -schema-location default -schema-location "$CRDS"; }
for dir in deploy/app platform/prometheus platform/grafana argocd/apps; do
  bin/kubectl kustomize "$dir" | check
done
cat argocd/root.yaml <(echo ---) platform/rollouts/namespace.yaml <(echo ---) platform/rollouts/rbac.yaml | check
# platform/argocd e o install do Argo Rollouts são manifestos de terceiros, baixados na instalação.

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
