#!/usr/bin/env bash
# 按区域灰度发布。每个区域执行一次，观察通过后再进入下一档。
set -euo pipefail

KUBE_CONTEXT="${KUBE_CONTEXT:?KUBE_CONTEXT 必填}"
TAG="${TAG:?TAG 必填，例如 v0.2.2}"
CONTROL_DIGEST="${CONTROL_DIGEST:?CONTROL_DIGEST 必填}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填}"
NAMESPACE="${NAMESPACE:-tcgp}"
CHART="${CHART:-deploy/helm/tcgp}"
REPO_OWNER="${REPO_OWNER:-pinglife80}"
HELM_TIMEOUT="${HELM_TIMEOUT:-5m}"

for tool in helm kubectl; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "缺少 ${tool}" >&2
    exit 1
  }
done

helm --kube-context "${KUBE_CONTEXT}" upgrade --install tcgp-control-plane "${CHART}" \
  --namespace "${NAMESPACE}" --create-namespace \
  --set role=control-plane \
  --set image.repository="ghcr.io/${REPO_OWNER}/tcgp-control-plane" \
  --set image.digest="${CONTROL_DIGEST}" \
  --set image.tag="${TAG}" \
  --wait --timeout "${HELM_TIMEOUT}"

helm --kube-context "${KUBE_CONTEXT}" upgrade --install tcgp-data-plane "${CHART}" \
  --namespace "${NAMESPACE}" \
  --set role=data-plane \
  --set service.port=8081 \
  --set image.repository="ghcr.io/${REPO_OWNER}/tcgp-data-plane" \
  --set image.digest="${DATA_DIGEST}" \
  --set image.tag="${TAG}" \
  --wait --timeout "${HELM_TIMEOUT}"

kubectl --context "${KUBE_CONTEXT}" -n "${NAMESPACE}" \
  rollout status deployment/tcgp-control-plane --timeout=300s
kubectl --context "${KUBE_CONTEXT}" -n "${NAMESPACE}" \
  rollout status deployment/tcgp-data-plane --timeout=300s

if [[ -n "${CONTROL_URL:-}" && -n "${DATA_URL:-}" ]]; then
  CONTROL_URL="${CONTROL_URL}" DATA_URL="${DATA_URL}" bash tests/e2e/smoke.sh
else
  echo "SKIP 冒烟：未提供 CONTROL_URL/DATA_URL"
fi
