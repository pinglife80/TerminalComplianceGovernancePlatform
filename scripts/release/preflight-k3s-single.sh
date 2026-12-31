#!/usr/bin/env bash
# K3s 单节点最小生产形态 E（ADR-0010）预检：静态渲染 + 可选只读单节点集群前置检查。
# 不修改集群、不输出 Secret 值；CHECK_CLUSTER=0 时不冒充目标环境验收。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ROLE="${ROLE:-all}"
CONTROL_DIGEST="${CONTROL_DIGEST:?CONTROL_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
DATA_DIGEST="${DATA_DIGEST:?DATA_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FRONTEND_DIGEST="${FRONTEND_DIGEST:?FRONTEND_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
FLYWAY_DIGEST="${FLYWAY_DIGEST:?FLYWAY_DIGEST 必填，例如 sha256:<64 位小写十六进制>}"
CHART="${CHART:-${ROOT_DIR}/deploy/helm/tcgp}"
HELM="${HELM_BIN:-helm}"
KUBECTL="${KUBECTL_BIN:-kubectl}"
NAMESPACE="${NAMESPACE:-tcgp}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
CHECK_CLUSTER="${CHECK_CLUSTER:-0}"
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
CONTROL_PLANE_EXTRA_VALUES_FILE="${CONTROL_PLANE_EXTRA_VALUES_FILE:-}"
DATA_PLANE_EXTRA_VALUES_FILE="${DATA_PLANE_EXTRA_VALUES_FILE:-}"
FRONTEND_EXTRA_VALUES_FILE="${FRONTEND_EXTRA_VALUES_FILE:-}"
case "${ROLE}" in
  all|center|region) ;;
  *) echo "FAIL ROLE 必须为 all|center|region（当前：${ROLE}）" >&2; exit 1 ;;
esac

fail=0
pass() { echo "PASS: $*"; }
bad() { echo "FAIL: $*" >&2; fail=1; }
skip() { echo "SKIP: $*"; }
note() { echo "NOTE: $*"; }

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
validate_cidr() {
  local name="$1" value="$2"
  [[ "${value}" =~ ^([0-9]{1,3}\.){3}[0-9]{1,3}/[0-9]{1,2}$ ]] || {
    echo "FAIL ${name} 必须是 IPv4 CIDR：${value}" >&2
    exit 1
  }
  [[ "${value}" != "0.0.0.0/0" ]] || { echo "FAIL ${name} 禁止 0.0.0.0/0，必须限定网段" >&2; exit 1; }
}
validate_internal_url() {
  local value="$1"
  [[ "${value}" =~ ^https:// ]] || { echo "FAIL INTERNAL_CONTROL_PLANE_URL 必须使用 HTTPS：${value}" >&2; exit 1; }
  if [[ "${value}" == *".svc"* ]] || [[ "${value}" =~ ^https://(control-plane|data-plane)(:[0-9]+)?(/|$) ]]; then
    echo "FAIL INTERNAL_CONTROL_PLANE_URL 不得使用 *.svc/ClusterIP 或单机内部主机名：${value}" >&2
    exit 1
  fi
  [[ "${value}" =~ ^https://[^/]+:8443(/|$) ]] || {
    echo "FAIL INTERNAL_CONTROL_PLANE_URL 必须指向中心内部 mTLS 8443（https://<host>:8443）" >&2
    exit 1
  }
}
if [[ "${ROLE}" = "all" || "${ROLE}" = "center" ]]; then
  [[ "${DATA_PLANE_URL}" =~ ^https:// ]] || { echo "FAIL DATA_PLANE_URL 必须使用 HTTPS：${DATA_PLANE_URL}" >&2; exit 1; }
  if [[ "${DATA_PLANE_URL}" == *".svc"* ]] || [[ "${DATA_PLANE_URL}" =~ ^https://(data-plane|control-plane)(:[0-9]+)?(/|$) ]]; then
    echo "FAIL DATA_PLANE_URL 不得使用集群内 ClusterIP Service 名称或单机内部主机名：${DATA_PLANE_URL}" >&2
    exit 1
  fi
fi
if [[ "${ROLE}" = "center" ]]; then
  [[ -n "${CENTER_ALLOWED_REGION_CIDR}" ]] || { echo "FAIL CENTER_ALLOWED_REGION_CIDR 必填（跨节点拆分中心放行区域网段 8443/TCP）" >&2; exit 1; }
  validate_cidr CENTER_ALLOWED_REGION_CIDR "${CENTER_ALLOWED_REGION_CIDR}"
fi
if [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]]; then
  [[ "${REGION_ID}" =~ ^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$ ]] || {
    echo "FAIL REGION_ID 必须是 UUID：${REGION_ID}" >&2
    exit 1
  }
  [[ "${TENANT_ID}" =~ ^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$ ]] || {
    echo "FAIL TENANT_ID 必须是 UUID：${TENANT_ID}" >&2
    exit 1
  }
  [[ -n "${DEVICE_CIDR}" ]] || { echo "FAIL DEVICE_CIDR 必填（例如 192.0.2.0/24，禁止 0.0.0.0/0）" >&2; exit 1; }
  validate_cidr DEVICE_CIDR "${DEVICE_CIDR}"
fi
if [[ "${ROLE}" = "region" ]]; then
  [[ -n "${INTERNAL_CONTROL_PLANE_URL}" ]] || { echo "FAIL INTERNAL_CONTROL_PLANE_URL 必填（区域→中心内部 mTLS 8443 入口）" >&2; exit 1; }
  validate_internal_url "${INTERNAL_CONTROL_PLANE_URL}"
  if [[ "${KAFKA_SECURITY_PROTOCOL}" != "SASL_SSL" || -z "${KAFKA_SASL_USERNAME}" ]]; then
    echo "FAIL 形态 E 区域跨节点部署必须配置 Kafka TLS/SASL（KAFKA_SECURITY_PROTOCOL=SASL_SSL 与 KAFKA_SASL_USERNAME）" >&2
    exit 1
  fi
fi
if [[ "${ROLE}" = "all" ]]; then
  if [[ "${KAFKA_SECURITY_PROTOCOL}" != "SASL_SSL" || -z "${KAFKA_SASL_USERNAME}" ]]; then
    echo "FAIL 形态 E 外部 Kafka 生产必须配置 KAFKA_SECURITY_PROTOCOL=SASL_SSL 与 KAFKA_SASL_USERNAME（同机 D all 内置 Kafka 例外仅适用于 D）" >&2
    exit 1
  fi
fi

command -v "${HELM}" >/dev/null 2>&1 || { echo "FAIL 缺少 helm: ${HELM}" >&2; exit 1; }
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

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

echo "==> 1. 静态渲染与单节点最小生产约束检查（HELM=${HELM}）"
if "${HELM}" lint "${CHART}" >"${TMP_DIR}/helm-lint.log" 2>&1; then
  pass "helm lint"
else
  bad "helm lint 失败"
  cat "${TMP_DIR}/helm-lint.log" >&2
fi

render_and_check() {
  local role="$1" release="$2" file="${TMP_DIR}/$2.yaml"
  build_helm_args "${role}"
  if ! "${HELM}" template "${release}" "${CHART}" "${HELM_ARGS[@]}" >"${file}" 2>"${TMP_DIR}/${release}.err"; then
    bad "${role} Helm 渲染失败"
    cat "${TMP_DIR}/${release}.err" >&2
    return
  fi
  pass "${role} Helm 渲染成功（k3s-single-node 最小生产 profile）"
  if grep -q ':latest' "${file}"; then bad "${role} 渲染结果包含 latest"; fi
  if ! grep -q '@sha256:' "${file}"; then bad "${role} 渲染结果未固定不可变 digest"; fi
  if grep -q '^kind: HorizontalPodAutoscaler' "${file}"; then bad "${role} 单节点最小生产不应渲染 HPA"; fi
  if grep -q '^kind: PodDisruptionBudget' "${file}"; then bad "${role} 单节点最小生产不应渲染 PDB"; fi
  if ! grep -q '^  replicas: 1$' "${file}"; then bad "${role} 应渲染单副本 replicas: 1"; fi

  case "${role}" in
    control-plane)
      if grep -Fq 'TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "false"' "${file}"; then pass "控制面测试身份头关闭"; else bad "控制面缺少 TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false"; fi
      if grep -Fq "DATA_PLANE_URL: \"${DATA_PLANE_URL}\"" "${file}"; then pass "控制面 DATA_PLANE_URL 指向 HTTPS 区域入口"; else bad "控制面 DATA_PLANE_URL 未按预期配置"; fi
      if grep -Fq 'TCGP_SECURITY_INTERNAL_MTLS_ENABLED: "true"' "${file}" \
        && grep -Fq 'TCGP_SECURITY_INTERNAL_MTLS_PORT: "8443"' "${file}" \
        && grep -Fq 'TCGP_SECURITY_INTERNAL_MTLS_CA_FILE: "/etc/tcgp/internal-mtls/internal_mtls_ca"' "${file}" \
        && grep -Fq 'secretName: tcgp-control-plane-internal-mtls' "${file}" \
        && grep -Fq 'containerPort: 8443' "${file}"; then
        pass "控制面内部 mTLS 装配（8443 + tcgp-control-plane-internal-mtls Secret 挂载）"
      else
        bad "控制面缺少内部 mTLS 装配（8443 端口/Secret/环境变量）"
      fi
      if [[ "${ROLE}" = "center" ]]; then
        if grep -Fq 'hostPort: 8443' "${file}"; then pass "E 拆分中心内部 mTLS 以 hostPort 8443 透传暴露（不经终止 TLS Ingress）"; else bad "E 拆分中心缺少 internalMtls.hostPort: 8443"; fi
        if grep -Fq "cidr: ${CENTER_ALLOWED_REGION_CIDR}" "${file}"; then pass "中心 NetworkPolicy 放行区域来源网段"; else bad "中心 NetworkPolicy 未放行 CENTER_ALLOWED_REGION_CIDR"; fi
      fi
      ;;
    data-plane)
      if grep -Fq 'INGEST_SYSLOG_TLS_ADDR: ":6514"' "${file}"; then pass "数据面启用 Syslog TLS 6514"; else bad "数据面缺少 INGEST_SYSLOG_TLS_ADDR=:6514"; fi
      if grep -Fq 'INGEST_SYSLOG_UDP_ADDR: ""' "${file}" && grep -Fq 'INGEST_SYSLOG_TCP_ADDR: ""' "${file}"; then pass "数据面关闭明文 Syslog"; else bad "数据面未关闭明文 Syslog"; fi
      if grep -Fq 'INGEST_PULL_REQUIRE_TLS: "true"' "${file}"; then pass "数据面强制 HTTP Pull TLS"; else bad "数据面缺少 INGEST_PULL_REQUIRE_TLS=true"; fi
      if grep -Fq 'DETECTION_RULES_PATH: "/etc/tcgp/rules"' "${file}"; then pass "数据面挂载生产规则路径"; else bad "数据面缺少 DETECTION_RULES_PATH=/etc/tcgp/rules"; fi
      if grep -Fq 'containerPort: 6514' "${file}" && ! grep -Fq '5514' "${file}"; then pass "数据面仅暴露 Syslog TLS 端口，无 5514 明文端口"; else bad "数据面端口不符合最小生产要求"; fi
      if grep -Fq "host: \"${REGION_DATA_HOST}\"" "${file}"; then pass "数据面 Ingress host 配置"; else bad "数据面 Ingress host 未配置"; fi
      if grep -Fq 'secretName: tcgp-region-data-tls' "${file}" && grep -Fq 'secretName: tcgp-region-syslog-tls' "${file}"; then pass "数据面 TLS/规则 Secret 引用齐全"; else bad "数据面缺少 TLS Secret 引用"; fi
      if grep -Fq "cidr: ${DEVICE_CIDR}" "${file}"; then pass "数据面 NetworkPolicy 限定设备 CIDR"; else bad "数据面 NetworkPolicy 未限定 DEVICE_CIDR"; fi
      if grep -A1 'name: DEMO_MODE' "${file}" | grep -Fq '"false"'; then pass "数据面 DEMO_MODE=false"; else bad "数据面 DEMO_MODE 未关闭"; fi
      expected_control_url="${INTERNAL_CONTROL_PLANE_URL:-https://tcgp-control-plane:8443}"
      if grep -Fq 'CONTROL_PLANE_TLS_CA_FILE: "/etc/tcgp/internal-mtls/internal_mtls_ca"' "${file}" \
        && grep -Fq 'CONTROL_PLANE_API_KEY_FILE: "/etc/tcgp/internal-mtls/control_plane_api_key"' "${file}" \
        && grep -Fq 'secretName: tcgp-data-plane-internal-mtls' "${file}" \
        && grep -Fq "AUTONOMY_CONTROL_PLANE_URL: \"${expected_control_url}\"" "${file}" \
        && grep -Fq "AUDIT_ARCHIVE_CONTROL_PLANE_URL: \"${expected_control_url}\"" "${file}"; then
        pass "数据面内部 mTLS/API Key 装配（证书/API Key 挂载 + 内部控制面 URL）"
      else
        bad "数据面缺少内部 mTLS/API Key 装配或内部控制面 URL 非预期（期望 ${expected_control_url}）"
      fi
      if grep -Fq 'KAFKA_SECURITY_PROTOCOL: "SASL_SSL"' "${file}"; then pass "数据面 Kafka TLS/SASL 配置"; else bad "数据面缺少 KAFKA_SECURITY_PROTOCOL=SASL_SSL"; fi
      ;;
    frontend)
      if grep -Fq "host: \"${TCGP_DOMAIN}\"" "${file}"; then pass "前端 Ingress host 配置"; else bad "前端 Ingress host 未配置"; fi
      if grep -Fq 'secretName: tcgp-frontend-tls' "${file}"; then pass "前端 TLS Secret 引用"; else bad "前端缺少 TLS Secret 引用"; fi
      if grep -Fq "cert-manager.io/cluster-issuer: ${CLUSTER_ISSUER}" "${file}"; then pass "前端 cert-manager issuer 配置"; else bad "前端 cert-manager issuer 未配置"; fi
      ;;
  esac
}

if [[ "${ROLE}" = "all" || "${ROLE}" = "center" ]]; then
  render_and_check control-plane tcgp-control-plane
  render_and_check frontend tcgp-frontend
fi
if [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]]; then
  render_and_check data-plane tcgp-data-plane
fi

if [[ "${fail}" -ne 0 ]]; then
  echo "preflight-k3s-single: FAIL（静态检查未通过）" >&2
  exit 1
fi
echo "PASS: 静态渲染与单节点最小生产约束检查通过（不等于目标集群验收）"

echo "==> 2. K3s 单节点目标集群只读前置检查"
if [[ "${CHECK_CLUSTER}" != "1" ]]; then
  skip "目标集群检查（设置 CHECK_CLUSTER=1、KUBE_CONTEXT 与 NAMESPACE 后在目标环境执行）"
  echo "preflight-k3s-single: PASS（仅静态检查；目标环境未验证）"
  exit 0
fi

if [[ -z "${KUBE_CONTEXT}" ]]; then
  echo "FAIL KUBE_CONTEXT 必填（CHECK_CLUSTER=1 时必须指定目标集群上下文）" >&2
  exit 1
fi
command -v "${KUBECTL}" >/dev/null 2>&1 || { echo "FAIL 缺少 kubectl: ${KUBECTL}" >&2; exit 1; }
if { [[ "${ROLE}" = "all" || "${ROLE}" = "center" ]] && [[ "${TCGP_DOMAIN}" == *.example.com ]]; } || \
  { [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]] && [[ "${REGION_DATA_HOST}" == *.example.com ]]; }; then
  bad "目标环境不能使用 example.com 占位域名：TCGP_DOMAIN=${TCGP_DOMAIN} REGION_DATA_HOST=${REGION_DATA_HOST}"
fi

KCTL=("${KUBECTL}" --context "${KUBE_CONTEXT}")
if "${KCTL[@]}" config get-contexts "${KUBE_CONTEXT}" >/dev/null 2>&1; then
  pass "kube context 存在：${KUBE_CONTEXT}"
else
  bad "kube context 不存在：${KUBE_CONTEXT}"
  exit 1
fi
if "${KCTL[@]}" get namespace "${NAMESPACE}" >/dev/null 2>&1; then
  pass "namespace 存在：${NAMESPACE}"
else
  bad "namespace 不存在：${NAMESPACE}（预检不自动创建，请先创建并注入 Secret）"
fi

node_info="$("${KCTL[@]}" get nodes -o jsonpath='{range .items[*]}{.metadata.name}{"|"}{.status.nodeInfo.kubeletVersion}{"\n"}{end}' 2>/dev/null || true)"
node_count="$(printf '%s\n' "${node_info}" | grep -c . || true)"
if [[ "${node_count}" == "1" ]]; then
  pass "K3s 单节点集群：恰好 1 个节点"
else
  bad "K3s 单节点最小生产要求恰好 1 个节点（当前 ${node_count} 个）"
fi
first_node="${node_info%%$'\n'*}"
node_version="${first_node#*|}"
if [[ "${node_version}" == *k3s* ]]; then
  pass "节点版本为 K3s：${node_version}"
else
  bad "目标节点不是 K3s（${node_version:-unknown}），形态 E 要求 K3s 单节点"
fi
clean_version="${node_version#v}"
major="${clean_version%%.*}"
rest_version="${clean_version#*.}"
minor="${rest_version%%.*}"
if [[ "${major}" =~ ^[0-9]+$ ]] && [[ "${minor}" =~ ^[0-9]+$ ]] && { [ "${major}" -gt 1 ] || { [ "${major}" -eq 1 ] && [ "${minor}" -ge 26 ]; }; }; then
  pass "K3s 版本满足 1.26+：${node_version}"
else
  bad "K3s 版本不满足 1.26+：${node_version:-unknown}"
fi

check_secret_keys() {
  local name="$1"
  shift
  local keys_output
  if ! keys_output="$("${KCTL[@]}" -n "${NAMESPACE}" get secret "${name}" \
      -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null)"; then
    bad "缺少 Secret：${NAMESPACE}/${name}"
    return
  fi
  local missing=() key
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

if [[ "${ROLE}" = "all" || "${ROLE}" = "center" ]]; then
  check_secret_keys tcgp-control-plane-secrets \
    CONTROL_PLANE_DB_URL CONTROL_PLANE_DB_USERNAME CONTROL_PLANE_DB_PASSWORD
  check_secret_keys tcgp-control-plane-db-migrations \
    FLYWAY_URL FLYWAY_USER FLYWAY_PASSWORD
  check_secret_keys tcgp-control-plane-internal-mtls \
    internal_mtls_ca internal_control_plane_cert internal_control_plane_key
fi
if [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]]; then
  check_secret_keys tcgp-data-plane-secrets \
    POSTGRES_DSN KAFKA_BROKERS DETECTION_IDENTITY_PEPPER KAFKA_TLS_CA_PEM KAFKA_SASL_PASSWORD
  check_secret_keys tcgp-region-db-migrations \
    FLYWAY_URL FLYWAY_USER FLYWAY_PASSWORD
  check_secret_keys tcgp-region-syslog-tls \
    syslog.crt syslog.key
  check_secret_keys tcgp-data-plane-internal-mtls \
    internal_mtls_ca internal_data_plane_cert internal_data_plane_key control_plane_api_key
fi
check_secret_keys tcgp-db-backup \
  BACKUP_PGUSER BACKUP_PGPASSWORD

if [[ "${ROLE}" = "all" || "${ROLE}" = "region" ]]; then
  data_secret_keys="$("${KCTL[@]}" -n "${NAMESPACE}" get secret tcgp-data-plane-secrets \
    -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null || true)"
  if grep -Eq '^L3_FAKE_KMS_' <<<"${data_secret_keys}"; then
    if [[ "${REQUIRE_EXTERNAL_KMS}" == "1" ]]; then
      bad "生产形态 E 禁止 L3_FAKE_KMS_*；请配置 Vault Transit（L3_KMS_PROVIDER=vault）"
    else
      echo "WARN: 数据面仍包含 L3_FAKE_KMS_*；生产禁用 fake KMS，仅可用于隔离本地验证。" >&2
    fi
  elif grep -qxF L3_VAULT_TOKEN <<<"${data_secret_keys}" || grep -qxF L3_VAULT_TOKEN_FILE <<<"${data_secret_keys}"; then
    pass "数据面 Secret 包含 Vault KMS 令牌键（Vault Transit 适配已实现，M2-02）"
  else
    echo "WARN: 未检测到 Vault KMS 令牌键（L3_VAULT_TOKEN/L3_VAULT_TOKEN_FILE）；数据面生产启动会 fail-closed。" >&2
  fi
  rules_keys="$("${KCTL[@]}" -n "${NAMESPACE}" get configmap tcgp-region-rules \
    -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null || true)"
  if grep -Eq '\.json$' <<<"${rules_keys}"; then
    pass "生产规则 ConfigMap tcgp-region-rules 包含 *.json"
  else
    bad "缺少 tcgp-region-rules ConfigMap 或其中没有 *.json 生产规则"
  fi
fi

if "${KCTL[@]}" get ingressclass "${INGRESS_CLASS}" >/dev/null 2>&1; then
  pass "IngressClass 存在：${INGRESS_CLASS}"
else
  bad "缺少 IngressClass：${INGRESS_CLASS}（K3s 默认 traefik 可通过 INGRESS_CLASS=traefik 指定，或安装 ingress-nginx）"
fi
if "${KCTL[@]}" get clusterissuer "${CLUSTER_ISSUER}" >/dev/null 2>&1; then
  pass "cert-manager ClusterIssuer 存在：${CLUSTER_ISSUER}"
else
  bad "缺少 cert-manager ClusterIssuer：${CLUSTER_ISSUER}（可用 CLUSTER_ISSUER 指定）"
fi
if [[ "${REQUIRE_SERVICEMONITOR}" == "1" ]]; then
  if "${KCTL[@]}" get crd servicemonitors.monitoring.coreos.com >/dev/null 2>&1; then
    pass "Prometheus Operator ServiceMonitor CRD 存在"
  else
    bad "缺少 CRD servicemonitors.monitoring.coreos.com"
  fi
else
  skip "ServiceMonitor CRD 检查（启用 serviceMonitor 后设置 REQUIRE_SERVICEMONITOR=1）"
fi

echo "WARN: 形态 E 为单节点最小生产（role=${ROLE}），不提供高可用/跨故障域；必须按 ADR-0010/ADR-0019 完成逐环境风险接受。" >&2
echo "NOTE: 数据面 Kafka 客户端已支持 TLS/SASL；生产与跨节点拆分强制 SASL_SSL，仍须在目标环境核对 CA/凭据与 9093 连通性。" >&2
echo "NOTE: 本脚本不检查数据库/Kafka 连通性、TLS 实际签发、迁移幂等、备份恢复与容量，须按 runbook §4.2/§4.3 在目标环境取证。" >&2

if [[ "${fail}" -ne 0 ]]; then
  echo "preflight-k3s-single: FAIL（目标集群前置检查存在缺口）" >&2
  exit 1
fi
echo "preflight-k3s-single: PASS（静态 + 单节点只读前置检查；仍需执行安装/迁移/冒烟/备份恢复/风险接受）"
