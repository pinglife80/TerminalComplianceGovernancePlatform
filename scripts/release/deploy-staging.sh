#!/usr/bin/env bash
# 部署 staging 并执行冒烟。必须使用 Release 中记录的 digest。
set -euo pipefail

TAG="${TAG:?TAG 必填，例如 v0.2.2}"
CONTROL_DIGEST="${CONTROL_DIGEST:?CONTROL_DIGEST 必填，例如 sha256:...}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填，例如 sha256:...}"
FRONTEND_DIGEST="${FRONTEND_DIGEST:?FRONTEND_DIGEST 必填，例如 sha256:...}"
NAMESPACE="${NAMESPACE:-tcgp-staging}"
CHART="${CHART:-deploy/helm/tcgp}"
REPO_OWNER="${REPO_OWNER:-pinglife80}"
HELM_TIMEOUT="${HELM_TIMEOUT:-5m}"

for tool in helm kubectl; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "缺少 ${tool}" >&2
    exit 1
  }
done

helm upgrade --install tcgp-control-plane "${CHART}" \
  --namespace "${NAMESPACE}" --create-namespace \
  --set role=control-plane \
  --set image.repository="ghcr.io/${REPO_OWNER}/tcgp-control-plane" \
  --set image.digest="${CONTROL_DIGEST}" \
  --set image.tag="${TAG}" \
  --wait --timeout "${HELM_TIMEOUT}"

helm upgrade --install tcgp-data-plane "${CHART}" \
  --namespace "${NAMESPACE}" \
  --set role=data-plane \
  --set service.port=8081 \
  --set image.repository="ghcr.io/${REPO_OWNER}/tcgp-data-plane" \
  --set image.digest="${DATA_DIGEST}" \
  --set image.tag="${TAG}" \
  --wait --timeout "${HELM_TIMEOUT}"

helm upgrade --install tcgp-frontend "${CHART}" \
  --namespace "${NAMESPACE}" \
  --set role=frontend \
  --set service.port=8080 \
  --set image.repository="ghcr.io/${REPO_OWNER}/tcgp-frontend" \
  --set image.digest="${FRONTEND_DIGEST}" \
  --set image.tag="${TAG}" \
  --set config.CONTROL_PLANE_URL="http://tcgp-control-plane:8080" \
  --wait --timeout "${HELM_TIMEOUT}"

kubectl -n "${NAMESPACE}" rollout status deployment/tcgp-control-plane --timeout=300s
kubectl -n "${NAMESPACE}" rollout status deployment/tcgp-data-plane --timeout=300s
kubectl -n "${NAMESPACE}" rollout status deployment/tcgp-frontend --timeout=300s

PF_PIDS=()
cleanup() {
  for pid in "${PF_PIDS[@]:-}"; do
    kill "${pid}" 2>/dev/null || true
  done
}
trap cleanup EXIT

if [[ -z "${CONTROL_URL:-}" ]]; then
  kubectl -n "${NAMESPACE}" port-forward svc/tcgp-control-plane 18080:8080 >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  CONTROL_URL="http://127.0.0.1:18080/api/v1/health"
fi
if [[ -z "${DATA_URL:-}" ]]; then
  kubectl -n "${NAMESPACE}" port-forward svc/tcgp-data-plane 18081:8081 >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  DATA_URL="http://127.0.0.1:18081/api/v1/health"
fi

sleep 3
CONTROL_URL="${CONTROL_URL}" DATA_URL="${DATA_URL}" bash tests/e2e/smoke.sh
