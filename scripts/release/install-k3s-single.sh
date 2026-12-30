#!/usr/bin/env bash
# K3s 单节点最小生产形态 E（ADR-0010）安装脚本：先预检，再渲染并部署三个 Helm release，等待 rollout 并做健康冒烟。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ROLE="${ROLE:-all}"
case "${ROLE}" in
  all|center|region) ;;
  *) echo "FAIL ROLE 必须为 all|center|region（当前：${ROLE}）" >&2; exit 1 ;;
esac
CONTROL_DIGEST="${CONTROL_DIGEST:?CONTROL_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FRONTEND_DIGEST="${FRONTEND_DIGEST:?FRONTEND_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FLYWAY_DIGEST="${FLYWAY_DIGEST:?FLYWAY_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
CHART="${CHART:-${ROOT_DIR}/deploy/helm/tcgp}"
HELM="${HELM_BIN:-helm}"
KUBECTL="${KUBECTL_BIN:-kubectl}"
PREFLIGHT_SCRIPT="${PREFLIGHT_SCRIPT:-${ROOT_DIR}/scripts/release/preflight-k3s-single.sh}"
SMOKE_SCRIPT="${SMOKE_SCRIPT:-${ROOT_DIR}/tests/e2e/smoke.sh}"
NAMESPACE="${NAMESPACE:-tcgp}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
INGRESS_CLASS="${INGRESS_CLASS:-nginx}"
CLUSTER_ISSUER="${CLUSTER_ISSUER:-letsencrypt-prod}"
TCGP_DOMAIN="${TCGP_DOMAIN:-tcgp.example.com}"
REGION_DATA_HOST="${REGION_DATA_HOST:-region-data.example.com}"
DATA_PLANE_URL="${DATA_PLANE_URL:-https://${REGION_DATA_HOST}}"
INTERNAL_CONTROL_PLANE_URL="${INTERNAL_CONTROL_PLANE_URL:-}"
CENTER_ALLOWED_REGION_CIDR="${CENTER_ALLOWED_REGION_CIDR:-}"
KAFKA_SECURITY_PROTOCOL="${KAFKA_SECURITY_PROTOCOL:-PLAINTEXT}"
KAFKA_SASL_MECHANISM="${KAFKA_SASL_MECHANISM:-SCRAM-SHA-256}"
KAFKA_SASL_USERNAME="${KAFKA_SASL_USERNAME:-}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
TENANT_ID="${TENANT_ID:-11111111-1111-4111-8111-111111111111}"
DEVICE_CIDR="${DEVICE_CIDR:-}"
REQUIRE_SERVICEMONITOR="${REQUIRE_SERVICEMONITOR:-0}"
REQUIRE_EXTERNAL_KMS="${REQUIRE_EXTERNAL_KMS:-0}"
HELM_TIMEOUT="${HELM_TIMEOUT:-5m}"
ROLLOUT_TIMEOUT="${ROLLOUT_TIMEOUT:-300s}"
PF_CONTROL_PORT="${PF_CONTROL_PORT:-18080}"
PF_DATA_PORT="${PF_DATA_PORT:-18081}"
PF_FRONTEND_PORT="${PF_FRONTEND_PORT:-18082}"
CONTROL_PLANE_EXTRA_VALUES_FILE="${CONTROL_PLANE_EXTRA_VALUES_FILE:-}"
DATA_PLANE_EXTRA_VALUES_FILE="${DATA_PLANE_EXTRA_VALUES_FILE:-}"
FRONTEND_EXTRA_VALUES_FILE="${FRONTEND_EXTRA_VALUES_FILE:-}"

export ROLE CONTROL_DIGEST DATA_DIGEST FRONTEND_DIGEST FLYWAY_DIGEST CHART NAMESPACE KUBE_CONTEXT \
  INGRESS_CLASS CLUSTER_ISSUER TCGP_DOMAIN REGION_DATA_HOST DATA_PLANE_URL REGION_ID TENANT_ID \
  INTERNAL_CONTROL_PLANE_URL CENTER_ALLOWED_REGION_CIDR KAFKA_SECURITY_PROTOCOL KAFKA_SASL_MECHANISM KAFKA_SASL_USERNAME \
  DEVICE_CIDR REQUIRE_SERVICEMONITOR REQUIRE_EXTERNAL_KMS HELM_BIN KUBECTL_BIN \
  CONTROL_PLANE_EXTRA_VALUES_FILE DATA_PLANE_EXTRA_VALUES_FILE FRONTEND_EXTRA_VALUES_FILE
export CHECK_CLUSTER=1

for tool in "${HELM}" "${KUBECTL}"; do
  command -v "${tool}" >/dev/null 2>&1 || { echo "FAIL 缺少工具：${tool}" >&2; exit 1; }
done
[ -x "${PREFLIGHT_SCRIPT}" ] || [ -f "${PREFLIGHT_SCRIPT}" ] || { echo "FAIL 缺少预检脚本：${PREFLIGHT_SCRIPT}" >&2; exit 1; }

echo "==> 1. 执行 K3s 单节点最小生产预检"
if [[ "${SKIP_PREFLIGHT:-0}" == "1" ]]; then
  echo "SKIP: SKIP_PREFLIGHT=1，跳过预检（由调用方在此前已执行同参数预检）"
else
  bash "${PREFLIGHT_SCRIPT}"
fi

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

build_helm_args() {
  local role="$1"
  HELM_ARGS=(--namespace "${NAMESPACE}")
  case "${role}" in
    control-plane)
      HELM_ARGS+=(
        --values "${CHART}/values/center-control-plane.yaml"
        --values "${CHART}/values/k3s-single-node-control-plane.yaml"
      )
      if [[ -n "${CONTROL_PLANE_EXTRA_VALUES_FILE}" ]]; then
        HELM_ARGS+=(--values "${CONTROL_PLANE_EXTRA_VALUES_FILE}")
      fi
      HELM_ARGS+=(
        --set "image.digest=${CONTROL_DIGEST}"
        --set "migrations.image.digest=${FLYWAY_DIGEST}"
        --set "config.DATA_PLANE_URL=${DATA_PLANE_URL}"
      )
      if [[ "${ROLE}" = "center" ]]; then
        HELM_ARGS+=(--set "internalMtls.hostPort=8443")
      fi
      if [[ -n "${CENTER_ALLOWED_REGION_CIDR}" ]]; then
        HELM_ARGS+=(--set "networkPolicy.additionalFrom[0].ipBlock.cidr=${CENTER_ALLOWED_REGION_CIDR}")
      fi
      ;;
    data-plane)
      HELM_ARGS+=(
        --values "${CHART}/values/region-data-plane.yaml"
        --values "${CHART}/values/k3s-single-node-data-plane.yaml"
      )
      if [[ -n "${DATA_PLANE_EXTRA_VALUES_FILE}" ]]; then
        HELM_ARGS+=(--values "${DATA_PLANE_EXTRA_VALUES_FILE}")
      fi
      HELM_ARGS+=(
        --set "image.digest=${DATA_DIGEST}"
        --set "migrations.image.digest=${FLYWAY_DIGEST}"
        --set "env.REGION_ID=${REGION_ID}"
        --set "config.DETECTION_TENANT_ID=${TENANT_ID}"
        --set "ingress.className=${INGRESS_CLASS}"
        --set-string "ingress.annotations.cert-manager\\.io/cluster-issuer=${CLUSTER_ISSUER}"
        --set "ingress.hosts[0].host=${REGION_DATA_HOST}"
        --set "ingress.tls[0].hosts[0]=${REGION_DATA_HOST}"
        --set "networkPolicy.additionalFrom[0].ipBlock.cidr=${DEVICE_CIDR}"
        --set "networkPolicy.additionalFrom[0].ports[0].protocol=TCP"
        --set "networkPolicy.additionalFrom[0].ports[0].port=6514"
        --set "config.KAFKA_SECURITY_PROTOCOL=${KAFKA_SECURITY_PROTOCOL}"
        --set "config.KAFKA_SASL_MECHANISM=${KAFKA_SASL_MECHANISM}"
      )
      if [[ -n "${KAFKA_SASL_USERNAME}" ]]; then
        HELM_ARGS+=(--set "config.KAFKA_SASL_USERNAME=${KAFKA_SASL_USERNAME}")
      fi
      if [[ -n "${INTERNAL_CONTROL_PLANE_URL}" ]]; then
        HELM_ARGS+=(--set "internalMtls.controlPlaneURL=${INTERNAL_CONTROL_PLANE_URL}")
      fi
      ;;
    frontend)
      HELM_ARGS+=(
        --values "${CHART}/values/center-frontend.yaml"
        --values "${CHART}/values/k3s-single-node-frontend.yaml"
      )
      if [[ -n "${FRONTEND_EXTRA_VALUES_FILE}" ]]; then
        HELM_ARGS+=(--values "${FRONTEND_EXTRA_VALUES_FILE}")
      fi
      HELM_ARGS+=(
        --set "image.digest=${FRONTEND_DIGEST}"
        --set "ingress.className=${INGRESS_CLASS}"
        --set-string "ingress.annotations.cert-manager\\.io/cluster-issuer=${CLUSTER_ISSUER}"
        --set "ingress.hosts[0].host=${TCGP_DOMAIN}"
        --set "ingress.tls[0].hosts[0]=${TCGP_DOMAIN}"
      )
      ;;
    *) echo "FAIL 未知角色：${role}" >&2; exit 1 ;;
  esac
}

render_and_deploy() {
  local role="$1" release="$2"
  build_helm_args "${role}"
  "${HELM}" "${HELM_CONTEXT[@]}" template "${release}" "${CHART}" "${HELM_ARGS[@]}" \
    >"${TMP_DIR}/${release}.yaml"
  "${HELM}" "${HELM_CONTEXT[@]}" upgrade --install "${release}" "${CHART}" \
    "${HELM_ARGS[@]}" --wait --timeout "${HELM_TIMEOUT}"
}

echo "==> 2. 渲染并部署角色 release（role=${ROLE}）"
if [[ "${ROLE}" = "all" || "${ROLE}" = "center" ]]; then
  render_and_deploy control-plane tcgp-control-plane
  render_and_deploy frontend tcgp-frontend
fi
if [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]]; then
  render_and_deploy data-plane tcgp-data-plane
fi

echo "==> 3. 等待单节点 rollout"
rollout_roles=()
if [[ "${ROLE}" = "all" || "${ROLE}" = "center" ]]; then
  rollout_roles+=(control-plane frontend)
fi
if [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]]; then
  rollout_roles+=(data-plane)
fi
for deployment_role in "${rollout_roles[@]}"; do
  "${KUBECTL}" "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" \
    rollout status "deployment/tcgp-${deployment_role}" --timeout="${ROLLOUT_TIMEOUT}"
done

if [[ "${SKIP_SMOKE:-0}" == "1" ]]; then
  echo "SKIP: SKIP_SMOKE=1，跳过健康冒烟"
elif [[ "${ROLE}" != "all" ]]; then
  echo "NOTE: 跨节点拆分 role=${ROLE} 不作整机三方 smoke；请在中心/区域分别执行 verify-deployment.sh 与跨平面检查（Runbook §4.6）"
else
  echo "==> 4. 健康冒烟（port-forward，仅验证 UP；不代表 TLS/备份/容量验收）"
  "${KUBECTL}" "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" port-forward svc/tcgp-control-plane "${PF_CONTROL_PORT}:8080" >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  "${KUBECTL}" "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" port-forward svc/tcgp-data-plane "${PF_DATA_PORT}:8081" >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  "${KUBECTL}" "${KUBECTL_CONTEXT[@]}" -n "${NAMESPACE}" port-forward svc/tcgp-frontend "${PF_FRONTEND_PORT}:8080" >/dev/null 2>&1 &
  PF_PIDS+=("$!")
  sleep 1
  CONTROL_URL="http://127.0.0.1:${PF_CONTROL_PORT}/api/v1/health" \
  DATA_URL="http://127.0.0.1:${PF_DATA_PORT}/api/v1/health" \
    bash "${SMOKE_SCRIPT}"
  if command -v curl >/dev/null 2>&1; then
    curl -fsS --max-time 5 "http://127.0.0.1:${PF_FRONTEND_PORT}/healthz" >/dev/null
    echo "PASS: 前端健康端点 UP"
  fi
fi

echo "WARN: 形态 E 为单节点最小生产（role=${ROLE}），不提供高可用；仍须完成 TLS 实际签发、备份恢复演练、RLS/审计/L3、容量与 ADR-0010/ADR-0019 风险接受，方可宣称生产验收。" >&2
echo "WARN: 数据面已支持 Vault Transit 与 Kafka TLS/SASL 客户端；目标主机仍需配置/核对 L3_KMS_PROVIDER=vault、Kafka SASL_SSL 凭据/CA 与 9093 连通性并完成现场验证。" >&2
echo "PASS: K3s 单节点最小生产 Helm 部署完成（role=${ROLE}；仅部署与部署冒烟，不等于目标环境最终验收）"
