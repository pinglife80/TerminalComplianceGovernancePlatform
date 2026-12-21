#!/usr/bin/env bash
# 使用角色 values 与已批准 digest 部署单集群 staging，并执行完整核心旅程。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
CONTROL_DIGEST="${CONTROL_DIGEST:?CONTROL_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FRONTEND_DIGEST="${FRONTEND_DIGEST:?FRONTEND_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FLYWAY_DIGEST="${FLYWAY_DIGEST:?FLYWAY_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
NAMESPACE="${NAMESPACE:-tcgp-staging}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
CHART="${CHART:-${ROOT_DIR}/deploy/helm/tcgp}"
REPO_OWNER="${REPO_OWNER:-pinglife80}"
HELM_TIMEOUT="${HELM_TIMEOUT:-5m}"
ROLLOUT_TIMEOUT="${ROLLOUT_TIMEOUT:-300s}"
SMOKE_SCRIPT="${SMOKE_SCRIPT:-${ROOT_DIR}/scripts/release/smoke-staging.sh}"

validate_digest() {
  local name="$1" value="$2"
  if [[ ! "${value}" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "FAIL ${name} 必须匹配 sha256:<64 位小写十六进制>，禁止 latest 或 tag" >&2
    exit 1
  fi
}
validate_digest CONTROL_DIGEST "${CONTROL_DIGEST}"
validate_digest DATA_DIGEST "${DATA_DIGEST}"
validate_digest FRONTEND_DIGEST "${FRONTEND_DIGEST}"
validate_digest FLYWAY_DIGEST "${FLYWAY_DIGEST}"

for tool in helm kubectl; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL 缺少 ${tool}" >&2
    exit 1
  }
done

HELM_CONTEXT=()
KUBECTL_CONTEXT=()
if [[ -n "${KUBE_CONTEXT}" ]]; then
  HELM_CONTEXT=(--kube-context "${KUBE_CONTEXT}")
  KUBECTL_CONTEXT=(--context "${KUBE_CONTEXT}")
fi

TMP_DIR="$(mktemp -d)"
PF_PIDS=()
cleanup() {
  for pid in "${PF_PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
  rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

render_and_deploy() {
  local role="$1" baseline="$2" overlay="$3" digest="$4"
  local release="tcgp-${role}"
  local args=(
    --namespace "${NAMESPACE}"
    --values "${CHART}/values/${baseline}"
    --values "${CHART}/values/${overlay}"
    --set "image.repository=ghcr.io/${REPO_OWNER}/tcgp-${role}"
    --set "image.digest=${digest}"
  )
  if [[ "${role}" != "frontend" ]]; then
    args+=(--set "migrations.image.digest=${FLYWAY_DIGEST}")
  fi

  helm "${HELM_CONTEXT[@]}" template "${release}" "${CHART}" \
    "${args[@]}" >"${TMP_DIR}/${release}.yaml"
  helm "${HELM_CONTEXT[@]}" upgrade --install "${release}" "${CHART}" \
    "${args[@]}" --create-namespace --wait --timeout "${HELM_TIMEOUT}"
}

render_and_deploy control-plane center-control-plane.yaml staging-control-plane.yaml "${CONTROL_DIGEST}"
render_and_deploy data-plane region-data-plane.yaml staging-data-plane.yaml "${DATA_DIGEST}"
render_and_deploy frontend center-frontend.yaml staging-frontend.yaml "${FRONTEND_DIGEST}"

for role in control-plane data-plane frontend; do
  kubectl "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" \
    rollout status "deployment/tcgp-${role}" --timeout="${ROLLOUT_TIMEOUT}"
done

if [[ -z "${CONTROL_BASE:-}" ]]; then
  kubectl "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" \
    port-forward svc/tcgp-control-plane 18080:8080 >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  CONTROL_BASE="http://127.0.0.1:18080"
fi
if [[ -z "${DATA_BASE:-}" ]]; then
  kubectl "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" \
    port-forward svc/tcgp-data-plane 18081:8081 >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  DATA_BASE="http://127.0.0.1:18081"
fi
if [[ -z "${WEB_BASE_URL:-}" ]]; then
  kubectl "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" \
    port-forward svc/tcgp-frontend 18082:8080 >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  WEB_BASE_URL="http://127.0.0.1:18082"
fi

export CONTROL_BASE DATA_BASE WEB_BASE_URL NAMESPACE KUBE_CONTEXT
bash "${SMOKE_SCRIPT}"
