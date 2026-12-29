#!/usr/bin/env bash
# 在指定区域 K3s 集群只发布 data-plane；中心 control-plane 不在区域集群渲染或部署。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
KUBE_CONTEXT="${KUBE_CONTEXT:?KUBE_CONTEXT 必填}"
REGION_ID="${REGION_ID:?REGION_ID 必填，必须与该区域批准配置一致}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填}"
FLYWAY_DIGEST="${FLYWAY_DIGEST:?FLYWAY_DIGEST 必填}"
INTERNAL_CONTROL_PLANE_URL="${INTERNAL_CONTROL_PLANE_URL:?INTERNAL_CONTROL_PLANE_URL 必填（中心内部 mTLS 入口，例如 https://control-plane-mtls.internal:8443）}"
NAMESPACE="${NAMESPACE:-tcgp}"
CHART="${CHART:-${ROOT_DIR}/deploy/helm/tcgp}"
REPO_OWNER="${REPO_OWNER:-pinglife80}"
HELM_TIMEOUT="${HELM_TIMEOUT:-5m}"
ROLLOUT_TIMEOUT="${ROLLOUT_TIMEOUT:-300s}"

validate_digest() {
  local name="$1" value="$2"
  if [[ ! "${value}" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "FAIL ${name} 必须匹配 sha256:<64 位小写十六进制>，禁止 latest 或 tag" >&2
    exit 1
  fi
}
validate_digest DATA_DIGEST "${DATA_DIGEST}"
validate_digest FLYWAY_DIGEST "${FLYWAY_DIGEST}"
if [[ ! "${INTERNAL_CONTROL_PLANE_URL}" =~ ^https:// ]]; then
  echo "FAIL INTERNAL_CONTROL_PLANE_URL 必须使用 HTTPS：${INTERNAL_CONTROL_PLANE_URL}" >&2
  exit 1
fi

for tool in helm kubectl; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL 缺少 ${tool}" >&2
    exit 1
  }
done

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT
ARGS=(
  --namespace "${NAMESPACE}"
  --values "${CHART}/values/region-data-plane.yaml"
  --set "image.repository=ghcr.io/${REPO_OWNER}/tcgp-data-plane"
  --set "image.digest=${DATA_DIGEST}"
  --set "migrations.image.digest=${FLYWAY_DIGEST}"
  --set "env.REGION_ID=${REGION_ID}"
  --set "internalMtls.controlPlaneURL=${INTERNAL_CONTROL_PLANE_URL}"
)

helm --kube-context "${KUBE_CONTEXT}" template tcgp-data-plane "${CHART}" \
  "${ARGS[@]}" >"${TMP_DIR}/tcgp-data-plane.yaml"
helm --kube-context "${KUBE_CONTEXT}" upgrade --install tcgp-data-plane "${CHART}" \
  "${ARGS[@]}" --create-namespace --wait --timeout "${HELM_TIMEOUT}"
kubectl --context "${KUBE_CONTEXT}" -n "${NAMESPACE}" \
  rollout status deployment/tcgp-data-plane --timeout="${ROLLOUT_TIMEOUT}"
