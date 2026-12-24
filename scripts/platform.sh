#!/usr/bin/env bash
# Instala Argo CD, Argo Rollouts (com o plugin Gateway API) e Traefik no cluster.
# Os CRDs do Gateway API já vêm com o k3s.
source "$(dirname "$0")/lib.sh"
K="$ROOT/bin/kubectl"
"$K" apply --server-side -k "$ROOT/platform/argocd"
"$K" apply --server-side --force-conflicts -k "$ROOT/platform/rollouts"
"$K" -n argocd rollout status statefulset/argocd-application-controller --timeout=300s
"$K" -n argocd rollout status deploy/argocd-repo-server --timeout=300s
"$K" -n argo-rollouts rollout status deploy/argo-rollouts --timeout=300s
"$K" apply -f "$ROOT/platform/traefik/application.yaml"
"$K" -n argocd wait --for=jsonpath='{.status.sync.status}'=Synced application/traefik --timeout=300s
"$K" wait --for=condition=Accepted gatewayclass/traefik --timeout=180s
"$K" -n traefik wait --for=condition=Programmed gateway/lab --timeout=180s
"$K" apply -k "$ROOT/platform/prometheus"
"$K" -n monitoring rollout status deploy/prometheus --timeout=300s
