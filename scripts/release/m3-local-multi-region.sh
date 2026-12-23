#!/usr/bin/env bash
# M3-01 本地/专用测试环境多区域开发拓扑渲染脚本：
# 在单集群内以独立命名空间模拟中心控制面 + 3 个区域数据面（east/north/south）。
# 默认只 render 清单，不访问集群；APPLY=1 时才 kubectl apply（需要可用的本地 K8s/K3s 上下文）。
# 目标环境真实多区域部署与验收仍由 Argo CD 模板与 M4-08/M3-10 专项承接，本脚本不代表生产就绪。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
CHART="${CHART:-${ROOT_DIR}/deploy/helm/tcgp}"
OUT_DIR="${OUT_DIR:-${ROOT_DIR}/.artifacts/m3-local-multi-region}"
APPLY="${APPLY:-0}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
NAMESPACE_PREFIX="${NAMESPACE_PREFIX:-tcgp}"
TENANT_ID="${TENANT_ID:-11111111-1111-4111-8111-111111111111}"

if ! command -v helm >/dev/null 2>&1; then
  echo "FAIL 缺少 helm" >&2
  exit 1
fi
if [[ "${APPLY}" == "1" ]] && ! command -v kubectl >/dev/null 2>&1; then
  echo "FAIL APPLY=1 需要 kubectl" >&2
  exit 1
fi

REGION_CODES=(east north south)
REGION_IDS=(
  "22222222-2222-4222-8222-222222222222"
  "33333333-3333-4333-8333-333333333333"
  "77777777-7777-4777-8777-777777777777"
)

validate_uuid() {
  local value="$1"
  if [[ ! "${value}" =~ ^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$ ]]; then
    echo "FAIL 区域 ID 必须为 UUID v4：${value}" >&2
    exit 1
  fi
}
validate_uuid "${TENANT_ID}"
for id in "${REGION_IDS[@]}"; do
  validate_uuid "${id}"
done

mkdir -p "${OUT_DIR}"
rm -f "${OUT_DIR}"/*.yaml

ROUTES=""
for index in "${!REGION_CODES[@]}"; do
  code="${REGION_CODES[$index]}"
  id="${REGION_IDS[$index]}"
  url="http://tcgp-data-plane.${NAMESPACE_PREFIX}-region-${code}.svc.cluster.local:8081"
  if [[ -n "${ROUTES}" ]]; then
    ROUTES+=";"
  fi
  ROUTES+="${id}=${url}"
done

CENTER_NS="${NAMESPACE_PREFIX}-center"
CENTER_ARGS=(
  --namespace "${CENTER_NS}"
  --values "${CHART}/values/center-control-plane.yaml"
  --values "${CHART}/values/m3-local-center-control-plane.yaml"
  --set-string "config.DATA_PLANE_URL=http://tcgp-data-plane.${NAMESPACE_PREFIX}-region-east.svc.cluster.local:8081"
  --set-string "config.REGION_DATA_PLANE_ROUTES=${ROUTES}"
  --set-string "config.SPRING_PROFILES_ACTIVE=demo"
  --set-string "config.TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true"
)
helm template tcgp-control-plane "${CHART}" "${CENTER_ARGS[@]}" >"${OUT_DIR}/center-control-plane.yaml"

FRONTEND_ARGS=(
  --namespace "${CENTER_NS}"
  --values "${CHART}/values/center-frontend.yaml"
  --values "${CHART}/values/m3-local-center-frontend.yaml"
)
helm template tcgp-frontend "${CHART}" "${FRONTEND_ARGS[@]}" >"${OUT_DIR}/center-frontend.yaml"

for index in "${!REGION_CODES[@]}"; do
  code="${REGION_CODES[$index]}"
  id="${REGION_IDS[$index]}"
  region_ns="${NAMESPACE_PREFIX}-region-${code}"
  region_args=(
    --namespace "${region_ns}"
    --values "${CHART}/values/region-data-plane.yaml"
    --values "${CHART}/values/m3-local-region-data-plane.yaml"
    --set-string "env.REGION_ID=${id}"
    --set-string "config.DETECTION_TENANT_ID=${TENANT_ID}"
  )
  helm template "tcgp-data-plane-${code}" "${CHART}" "${region_args[@]}" >"${OUT_DIR}/region-${code}.yaml"
done

if [[ "${APPLY}" == "1" ]]; then
  KUBECTL=(kubectl)
  if [[ -n "${KUBE_CONTEXT}" ]]; then
    KUBECTL+=(--context "${KUBE_CONTEXT}")
  fi
  for ns in "${CENTER_NS}" "${NAMESPACE_PREFIX}-region-east" "${NAMESPACE_PREFIX}-region-north" "${NAMESPACE_PREFIX}-region-south"; do
    "${KUBECTL[@]}" create namespace "${ns}" --dry-run=client -o yaml | "${KUBECTL[@]}" apply -f - >/dev/null
  done
  for file in "${OUT_DIR}/center-control-plane.yaml" "${OUT_DIR}/region-east.yaml" "${OUT_DIR}/region-north.yaml" "${OUT_DIR}/region-south.yaml" "${OUT_DIR}/center-frontend.yaml"; do
    "${KUBECTL[@]}" apply -f "${file}" >/dev/null
  done
  echo "APPLIED M3 本地多区域开发拓扑：center + east/north/south（rollback 见 runbook §3.2.1）"
else
  echo "RENDERED M3 本地多区域开发拓扑到 ${OUT_DIR}"
fi
