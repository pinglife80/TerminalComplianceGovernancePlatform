#!/usr/bin/env bash
# 生产部署预检（M2-01 #213）：静态校验 + 可选只读目标集群前置检查。
# 不修改集群、不输出 Secret 值；CHECK_CLUSTER=0 时不冒充目标环境验收。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
CONTROL_DIGEST="${CONTROL_DIGEST:?CONTROL_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FRONTEND_DIGEST="${FRONTEND_DIGEST:?FRONTEND_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FLYWAY_DIGEST="${FLYWAY_DIGEST:?FLYWAY_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
CHART="${CHART:-${ROOT_DIR}/deploy/helm/tcgp}"
HELM="${HELM_BIN:-helm}"
NAMESPACE="${NAMESPACE:-tcgp}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
CHECK_CLUSTER="${CHECK_CLUSTER:-0}"
INGRESS_CLASS="${INGRESS_CLASS:-nginx}"
CLUSTER_ISSUER="${CLUSTER_ISSUER:-letsencrypt-prod}"
REQUIRE_SERVICEMONITOR="${REQUIRE_SERVICEMONITOR:-0}"
DATA_PLANE_URL="${DATA_PLANE_URL:-https://region-gateway.example.com}"
INTERNAL_CONTROL_PLANE_URL="${INTERNAL_CONTROL_PLANE_URL:-https://control-plane-mtls.example.com:8443}"
PRECHECK_ROLE="${PRECHECK_ROLE:-all}"
REQUIRE_ARGOCD_CRD="${REQUIRE_ARGOCD_CRD:-1}"
CONTROL_PLANE_EXTRA_VALUES_FILE="${CONTROL_PLANE_EXTRA_VALUES_FILE:-}"
DATA_PLANE_EXTRA_VALUES_FILE="${DATA_PLANE_EXTRA_VALUES_FILE:-}"
FRONTEND_EXTRA_VALUES_FILE="${FRONTEND_EXTRA_VALUES_FILE:-}"

case "${PRECHECK_ROLE}" in
  all|center|region) ;;
  *) echo "FAIL PRECHECK_ROLE 必须为 all|center|region：${PRECHECK_ROLE}" >&2; exit 1 ;;
esac

fail=0
pass() { echo "PASS: $*"; }
bad() { echo "FAIL: $*" >&2; fail=1; }
skip() { echo "SKIP: $*"; }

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

command -v "${HELM}" >/dev/null 2>&1 || {
  echo "FAIL 缺少 helm: ${HELM}" >&2
  exit 1
}

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

echo "==> 1. 静态渲染与生产约束检查（HELM=${HELM}）"
if "${HELM}" lint "${CHART}" >"${TMP_DIR}/helm-lint.log" 2>&1; then
  pass "helm lint"
else
  bad "helm lint 失败（日志见上）"
  cat "${TMP_DIR}/helm-lint.log" >&2
fi

render_role() {
  local role="$1" baseline="$2" digest="$3"
  local release="tcgp-${role}"
  local extra_values=""
  case "${role}" in
    control-plane) extra_values="${CONTROL_PLANE_EXTRA_VALUES_FILE}" ;;
    data-plane) extra_values="${DATA_PLANE_EXTRA_VALUES_FILE}" ;;
    frontend) extra_values="${FRONTEND_EXTRA_VALUES_FILE}" ;;
  esac
  local args=(
    --namespace "${NAMESPACE}"
    --values "${CHART}/values/${baseline}"
  )
  if [[ -n "${extra_values}" ]]; then
    args+=(--values "${extra_values}")
  fi
  args+=(--set "image.digest=${digest}")
  if [[ "${role}" == "control-plane" ]]; then
    args+=(
      --set "migrations.image.digest=${FLYWAY_DIGEST}"
      --set "config.DATA_PLANE_URL=${DATA_PLANE_URL}"
    )
  elif [[ "${role}" == "data-plane" ]]; then
    args+=(
      --set "migrations.image.digest=${FLYWAY_DIGEST}"
      --set "internalMtls.controlPlaneURL=${INTERNAL_CONTROL_PLANE_URL}"
    )
  fi
  if "${HELM}" template "${release}" "${CHART}" "${args[@]}" >"${TMP_DIR}/${release}.yaml" 2>"${TMP_DIR}/${release}.err"; then
    if grep -q ':latest' "${TMP_DIR}/${release}.yaml"; then
      bad "${role} 渲染结果包含 latest 镜像"
    elif ! grep -q '@sha256:' "${TMP_DIR}/${release}.yaml"; then
      bad "${role} 渲染结果未固定不可变 digest"
    else
      pass "${role} 生产 profile 渲染（${baseline}，不可变 digest）"
      if [[ "${role}" == "control-plane" ]]; then
        if grep -Fq 'TCGP_SECURITY_INTERNAL_MTLS_ENABLED: "true"' "${TMP_DIR}/${release}.yaml" \
          && grep -Fq 'secretName: tcgp-control-plane-internal-mtls' "${TMP_DIR}/${release}.yaml" \
          && grep -Fq 'name: internal-mtls' "${TMP_DIR}/${release}.yaml"; then
          pass "控制面内部 mTLS 装配（8443 + tcgp-control-plane-internal-mtls Secret 挂载）"
        else
          bad "控制面缺少内部 mTLS 装配（8443 端口/Secret/环境变量）"
        fi
      elif [[ "${role}" == "data-plane" ]]; then
        if grep -Fq 'CONTROL_PLANE_API_KEY_FILE: "/etc/tcgp/internal-mtls/control_plane_api_key"' "${TMP_DIR}/${release}.yaml" \
          && grep -Fq 'secretName: tcgp-data-plane-internal-mtls' "${TMP_DIR}/${release}.yaml" \
          && grep -Fq "AUTONOMY_CONTROL_PLANE_URL: \"${INTERNAL_CONTROL_PLANE_URL}\"" "${TMP_DIR}/${release}.yaml"; then
          pass "数据面内部 mTLS/API Key 装配（证书/API Key 文件挂载 + 内部控制面 URL）"
        else
          bad "数据面缺少内部 mTLS/API Key 装配"
        fi
      fi
    fi
  else
    bad "${role} 生产 profile 渲染失败"
    cat "${TMP_DIR}/${release}.err" >&2
  fi
}

case "${PRECHECK_ROLE}" in
  all)
    render_role control-plane center-control-plane.yaml "${CONTROL_DIGEST}"
    render_role data-plane region-data-plane.yaml "${DATA_DIGEST}"
    render_role frontend center-frontend.yaml "${FRONTEND_DIGEST}"
    ;;
  center)
    render_role control-plane center-control-plane.yaml "${CONTROL_DIGEST}"
    render_role frontend center-frontend.yaml "${FRONTEND_DIGEST}"
    ;;
  region)
    render_role data-plane region-data-plane.yaml "${DATA_DIGEST}"
    ;;
esac

if [[ "${fail}" -ne 0 ]]; then
  echo "preflight-production: FAIL（静态检查未通过）" >&2
  exit 1
fi
echo "PASS: 静态渲染与生产约束检查通过（不等于目标集群验收）"

echo "==> 2. 目标集群前置检查"
if [[ "${CHECK_CLUSTER}" != "1" ]]; then
  skip "目标集群检查（设置 CHECK_CLUSTER=1、KUBE_CONTEXT 与 NAMESPACE 后在目标环境执行）"
  echo "preflight-production: PASS（仅静态检查；目标环境未验证）"
  exit 0
fi

if [[ -z "${KUBE_CONTEXT}" ]]; then
  echo "FAIL KUBE_CONTEXT 必填（CHECK_CLUSTER=1 时必须指定目标集群上下文）" >&2
  exit 1
fi
command -v kubectl >/dev/null 2>&1 || {
  echo "FAIL 缺少 kubectl" >&2
  exit 1
}
KCTL=(kubectl --context "${KUBE_CONTEXT}")

if "${KCTL[@]}" config get-contexts "${KUBE_CONTEXT}" >/dev/null 2>&1; then
  pass "kube context 存在：${KUBE_CONTEXT}"
else
  bad "kube context 不存在：${KUBE_CONTEXT}"
  exit 1
fi

if "${KCTL[@]}" get namespace "${NAMESPACE}" >/dev/null 2>&1; then
  pass "namespace 存在：${NAMESPACE}"
else
  bad "namespace 不存在：${NAMESPACE}（生产预检不自动创建，请先确认 Argo CD/平台初始化）"
fi

check_secret_keys() {
  local namespace="$1" name="$2"
  shift 2
  local keys_output
  if ! keys_output="$("${KCTL[@]}" -n "${namespace}" get secret "${name}" \
      -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null)"; then
    bad "缺少 Secret：${namespace}/${name}"
    return
  fi
  local missing=()
  local key
  for key in "$@"; do
    if ! grep -qxF "${key}" <<<"${keys_output}"; then
      missing+=("${key}")
    fi
  done
  if [[ "${#missing[@]}" -eq 0 ]]; then
    pass "Secret ${name} 键齐全（仅检查键名，不读取值）"
  else
    bad "Secret ${name} 缺少键：${missing[*]}"
  fi
}

if [[ "${PRECHECK_ROLE}" == "all" || "${PRECHECK_ROLE}" == "center" ]]; then
  check_secret_keys "${NAMESPACE}" tcgp-control-plane-secrets \
    CONTROL_PLANE_DB_URL CONTROL_PLANE_DB_USERNAME CONTROL_PLANE_DB_PASSWORD
  check_secret_keys "${NAMESPACE}" tcgp-control-plane-db-migrations \
    FLYWAY_URL FLYWAY_USER FLYWAY_PASSWORD
  check_secret_keys "${NAMESPACE}" tcgp-control-plane-internal-mtls \
    internal_mtls_ca internal_control_plane_cert internal_control_plane_key
fi
if [[ "${PRECHECK_ROLE}" == "all" || "${PRECHECK_ROLE}" == "region" ]]; then
  check_secret_keys "${NAMESPACE}" tcgp-data-plane-secrets \
    POSTGRES_DSN KAFKA_BROKERS DETECTION_IDENTITY_PEPPER
  data_secret_keys="$("${KCTL[@]}" -n "${NAMESPACE}" get secret tcgp-data-plane-secrets \
    -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null || true)"
  if grep -qxF L3_VAULT_TOKEN <<<"${data_secret_keys}" || grep -qxF L3_VAULT_TOKEN_FILE <<<"${data_secret_keys}"; then
    pass "数据面 Secret 包含 Vault KMS 令牌键（L3_VAULT_TOKEN 或 L3_VAULT_TOKEN_FILE）"
  else
    bad "数据面 Secret 缺少 L3_VAULT_TOKEN 或 L3_VAULT_TOKEN_FILE（生产 Vault Transit 适配必需）"
  fi
  if grep -Eq '^L3_FAKE_KMS_' <<<"${data_secret_keys}"; then
    if [[ "${REQUIRE_EXTERNAL_KMS:-1}" == "1" ]]; then
      bad "生产 profile 禁止 L3_FAKE_KMS_*；请配置 Vault Transit（L3_KMS_PROVIDER=vault）"
    else
      echo "WARN: 数据面包含 L3_FAKE_KMS_*；生产禁用 fake KMS，仅可用于隔离本地验证。" >&2
    fi
  fi
  check_secret_keys "${NAMESPACE}" tcgp-region-db-migrations \
    FLYWAY_URL FLYWAY_USER FLYWAY_PASSWORD
  check_secret_keys "${NAMESPACE}" tcgp-data-plane-internal-mtls \
    internal_mtls_ca internal_data_plane_cert internal_data_plane_key control_plane_api_key
fi

if [[ "${PRECHECK_ROLE}" == "all" || "${PRECHECK_ROLE}" == "center" ]]; then
  if grep -Eq 'AUTH_OIDC_ENABLED:[[:space:]]*"?true"?' "${TMP_DIR}/tcgp-control-plane.yaml"; then
    if "${KCTL[@]}" -n "${NAMESPACE}" get secret tcgp-control-plane-secrets \
        -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null \
        | grep -qxF AUTH_OIDC_CLIENT_SECRET; then
      pass "OIDC 已启用且 Secret 包含 AUTH_OIDC_CLIENT_SECRET 键"
    else
      bad "OIDC 已启用但缺少 Secret 键 AUTH_OIDC_CLIENT_SECRET"
    fi
  else
    skip "OIDC 未启用（生产 profile 默认 fail-closed 401，真实身份接入按 M2-02 #182）"
  fi

  if "${KCTL[@]}" get ingressclass "${INGRESS_CLASS}" >/dev/null 2>&1; then
    pass "IngressClass 存在：${INGRESS_CLASS}"
  else
    bad "缺少 IngressClass：${INGRESS_CLASS}（可用 INGRESS_CLASS 指定目标控制器）"
  fi

  if "${KCTL[@]}" get clusterissuer "${CLUSTER_ISSUER}" >/dev/null 2>&1; then
    pass "cert-manager ClusterIssuer 存在：${CLUSTER_ISSUER}"
  else
    bad "缺少 cert-manager ClusterIssuer：${CLUSTER_ISSUER}（可用 CLUSTER_ISSUER 指定目标签发器）"
  fi
fi

if [[ "${PRECHECK_ROLE}" == "center" || "${PRECHECK_ROLE}" == "all" ]]; then
  if [[ "${REQUIRE_ARGOCD_CRD}" == "1" ]]; then
    if "${KCTL[@]}" get crd applications.argoproj.io >/dev/null 2>&1; then
      pass "Argo CD Application CRD 存在"
    else
      bad "缺少 Argo CD CRD applications.argoproj.io"
    fi
  else
    skip "Argo CD CRD 检查（REQUIRE_ARGOCD_CRD=0，Helm 模式不强依赖）"
  fi
fi

if [[ "${REQUIRE_SERVICEMONITOR}" == "1" ]]; then
  if "${KCTL[@]}" get crd servicemonitors.monitoring.coreos.com >/dev/null 2>&1; then
    pass "Prometheus Operator ServiceMonitor CRD 存在"
  else
    bad "缺少 CRD servicemonitors.monitoring.coreos.com（启用 serviceMonitor 前必须安装 Prometheus Operator）"
  fi
else
  skip "ServiceMonitor CRD 检查（启用 serviceMonitor 后设置 REQUIRE_SERVICEMONITOR=1）"
fi

echo "NOTE: 数据面已支持 Vault Transit 适配器（M2-02）；请确认环境 values 已设置 L3_KMS_PROVIDER=vault、L3_KMS_KEY_ID 与 L3_VAULT_ADDR，并完成目标环境 Vault 连接/轮换/故障现场验证（M4-08）。" >&2
echo "NOTE: 本脚本不检查数据库/Kafka 连通性、迁移幂等、Ingress TLS 实际签发或发布演练，须按 runbook §4.3/§7.2.2 在目标环境单独取证。"

if [[ "${fail}" -ne 0 ]]; then
  echo "preflight-production: FAIL（目标集群前置检查存在缺口）" >&2
  exit 1
fi
echo "preflight-production: PASS（静态 + 目标集群只读前置检查；仍需执行部署/迁移/冒烟取证）"
