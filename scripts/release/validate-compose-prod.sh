#!/usr/bin/env bash
# 形态 D（Compose 单机受限生产部署）静态校验：secret/TLS 文件、生产 profile、镜像 digest 与 Compose 渲染。
# 不修改主机/集群，不替代目标主机启动、备份恢复演练与容量验收。
set -uo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_ROLE="${COMPOSE_ROLE:-all}"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/compose/docker-compose.prod.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-${ROOT_DIR}/deploy/compose/prod/compose.env}"
DOCKER_BIN="${DOCKER_BIN:-docker}"
fail=0
case "${COMPOSE_ROLE}" in
  all|center|region) ;;
  *) echo "FAIL: COMPOSE_ROLE 必须为 all|center|region（当前：${COMPOSE_ROLE}）" >&2; exit 1 ;;
esac

pass() { echo "PASS: $*"; }
bad() { echo "FAIL: $*" >&2; fail=1; }
note() { echo "NOTE: $*"; }

env_value() {
  local key="$1" default="${2:-}"
  if [ -n "${!key:-}" ]; then
    printf '%s' "${!key}"
    return 0
  fi
  if [ -f "${COMPOSE_ENV_FILE}" ]; then
    local value
    value="$(awk -v k="${key}" -F= '$1 == k { sub(/^[^=]*=/, ""); gsub(/^"|"$/, ""); print; exit }' "${COMPOSE_ENV_FILE}")"
    if [ -n "${value}" ]; then
      printf '%s' "${value}"
      return 0
    fi
  fi
  printf '%s' "${default}"
}

resolve_path() {
  local value="$1"
  case "${value}" in
    /*) printf '%s' "${value}" ;;
    *) printf '%s/%s' "$(dirname "${COMPOSE_FILE}")" "${value}" ;;
  esac
}

check_forbidden_lines() {
  local file="$1" label="$2"
  shift 2
  local pattern
  for pattern in "$@"; do
    if grep -Ev '^[[:space:]]*(#|$)' "${file}" | grep -Eq "${pattern}"; then
      bad "${label} 包含禁止项：${pattern}（${file}）"
    fi
  done
}

if [ ! -f "${COMPOSE_ENV_FILE}" ]; then
  echo "FAIL: 缺少生产 Compose 变量文件：${COMPOSE_ENV_FILE}（请从 compose.env.example 复制并设置 0600）" >&2
  exit 1
fi
if [ ! -f "${COMPOSE_FILE}" ]; then
  echo "FAIL: 缺少 Compose 文件：${COMPOSE_FILE}" >&2
  exit 1
fi
pass "Compose 变量文件与 Compose 文件存在"

SECRETS_DIR="$(resolve_path "$(env_value TCGP_SECRETS_DIR ./prod/secrets)")"
CONTROL_ENV_FILE="$(resolve_path "$(env_value CONTROL_PLANE_ENV_FILE ./prod/control-plane.env)")"
DATA_ENV_FILE="$(resolve_path "$(env_value DATA_PLANE_ENV_FILE ./prod/data-plane.env)")"
RULES_DIR="$(resolve_path "$(env_value TCGP_RULES_DIR ./prod/rules)")"

if [ "${COMPOSE_ROLE}" = "all" ] || [ "${COMPOSE_ROLE}" = "center" ]; then
  if [ -f "${CONTROL_ENV_FILE}" ]; then
    pass "环境文件存在：${CONTROL_ENV_FILE}"
  else
    bad "缺少环境文件：${CONTROL_ENV_FILE}"
  fi
fi
if [ "${COMPOSE_ROLE}" = "all" ] || [ "${COMPOSE_ROLE}" = "region" ]; then
  if [ -f "${DATA_ENV_FILE}" ]; then
    pass "环境文件存在：${DATA_ENV_FILE}"
  else
    bad "缺少环境文件：${DATA_ENV_FILE}"
  fi
fi

if [ "${COMPOSE_ROLE}" = "center" ]; then
  pass "中心角色不要求本机生产规则目录（规则由控制面发布流程下发区域数据面）"
elif [ -d "${RULES_DIR}" ] && compgen -G "${RULES_DIR}/*.json" >/dev/null; then
  pass "规则目录存在且包含 JSON：${RULES_DIR}"
else
  bad "规则目录不存在或没有 *.json：${RULES_DIR}"
fi

case "${COMPOSE_ROLE}" in
  all)
    REQUIRED_SECRETS="postgres_admin_password db_migrate_password db_app_password oidc_client_secret tls_cert tls_key syslog_tls_cert syslog_tls_key vault_token internal_mtls_ca internal_control_plane_cert internal_control_plane_key internal_data_plane_cert internal_data_plane_key control_plane_api_key"
    NONEMPTY_SECRETS="postgres_admin_password db_migrate_password db_app_password tls_cert tls_key syslog_tls_cert syslog_tls_key vault_token internal_mtls_ca internal_control_plane_cert internal_control_plane_key internal_data_plane_cert internal_data_plane_key control_plane_api_key"
    CERT_FILES="tls_cert syslog_tls_cert internal_mtls_ca internal_control_plane_cert internal_data_plane_cert"
    KEY_FILES="tls_key syslog_tls_key internal_control_plane_key internal_data_plane_key"
    PAIR_CHECKS="tls_cert tls_key;syslog_tls_cert syslog_tls_key;internal_control_plane_cert internal_control_plane_key;internal_data_plane_cert internal_data_plane_key"
    PASSWORD_SECRETS="postgres_admin_password db_migrate_password db_app_password"
    ;;
  center)
    REQUIRED_SECRETS="db_migrate_password db_app_password oidc_client_secret tls_cert tls_key internal_mtls_ca internal_control_plane_cert internal_control_plane_key"
    NONEMPTY_SECRETS="db_migrate_password db_app_password tls_cert tls_key internal_mtls_ca internal_control_plane_cert internal_control_plane_key"
    CERT_FILES="tls_cert internal_mtls_ca internal_control_plane_cert"
    KEY_FILES="tls_key internal_control_plane_key"
    PAIR_CHECKS="tls_cert tls_key;internal_control_plane_cert internal_control_plane_key"
    PASSWORD_SECRETS="db_migrate_password db_app_password"
    ;;
  region)
    REQUIRED_SECRETS="db_migrate_password db_app_password tls_cert tls_key syslog_tls_cert syslog_tls_key vault_token internal_mtls_ca internal_data_plane_cert internal_data_plane_key control_plane_api_key kafka_tls_ca kafka_sasl_password"
    NONEMPTY_SECRETS="db_migrate_password db_app_password tls_cert tls_key syslog_tls_cert syslog_tls_key vault_token internal_mtls_ca internal_data_plane_cert internal_data_plane_key control_plane_api_key kafka_tls_ca kafka_sasl_password"
    CERT_FILES="tls_cert syslog_tls_cert internal_mtls_ca internal_data_plane_cert kafka_tls_ca"
    KEY_FILES="tls_key syslog_tls_key internal_data_plane_key"
    PAIR_CHECKS="tls_cert tls_key;syslog_tls_cert syslog_tls_key;internal_data_plane_cert internal_data_plane_key"
    PASSWORD_SECRETS="db_migrate_password db_app_password kafka_sasl_password"
    ;;
esac

for secret in ${REQUIRED_SECRETS}; do
  if [ ! -f "${SECRETS_DIR}/${secret}" ]; then
    bad "缺少 secret 文件：${SECRETS_DIR}/${secret}"
  fi
done

for secret in ${NONEMPTY_SECRETS}; do
  path="${SECRETS_DIR}/${secret}"
  if [ -f "${path}" ] && [ ! -s "${path}" ]; then
    bad "secret 文件为空：${path}"
  fi
done

if [ -f "${SECRETS_DIR}/control_plane_api_key" ] && [ -s "${SECRETS_DIR}/control_plane_api_key" ]; then
  if ! grep -Eq '^tcgp_ak_[A-Za-z0-9_-]+$' "${SECRETS_DIR}/control_plane_api_key"; then
    bad "control_plane_api_key 格式非法（应为 tcgp_ak_ 前缀的机器身份 API Key）"
  fi
fi

for secret in ${PASSWORD_SECRETS}; do
  path="${SECRETS_DIR}/${secret}"
  if [ -f "${path}" ]; then
    if grep -Eq 'REPLACE_|tcgp_dev_only|change-me|changeme' "${path}"; then
      bad "secret 仍是占位/开发值：${path}"
    fi
    min_len=16
    [ "${secret}" = "kafka_sasl_password" ] && min_len=8
    if [ "$(wc -c < "${path}")" -lt "${min_len}" ]; then
      bad "secret 长度不足 ${min_len} 字节：${path}"
    fi
  fi
done

if [ -f "${SECRETS_DIR}/db_migrate_password" ] && [ -f "${SECRETS_DIR}/db_app_password" ] &&
  cmp -s "${SECRETS_DIR}/db_migrate_password" "${SECRETS_DIR}/db_app_password"; then
  bad "db_migrate_password 与 db_app_password 不得相同"
fi

for cert in ${CERT_FILES}; do
  path="${SECRETS_DIR}/${cert}"
  if [ -f "${path}" ] && ! grep -q 'BEGIN CERTIFICATE' "${path}"; then
    bad "证书文件格式不合法（缺少 BEGIN CERTIFICATE）：${path}"
  fi
done
for key in ${KEY_FILES}; do
  path="${SECRETS_DIR}/${key}"
  if [ -f "${path}" ] && ! grep -q 'PRIVATE KEY' "${path}"; then
    bad "私钥文件格式不合法（缺少 PRIVATE KEY）：${path}"
  fi
done
if command -v openssl >/dev/null 2>&1; then
  for cert in ${CERT_FILES}; do
    path="${SECRETS_DIR}/${cert}"
    if [ -s "${path}" ] && ! openssl x509 -in "${path}" -noout -checkend 0 >/dev/null 2>&1; then
      bad "证书无法解析、已过期或无有效期限：${path}"
    fi
  done
  for issued in internal_control_plane_cert internal_data_plane_cert; do
    path="${SECRETS_DIR}/${issued}"
    if [ -s "${path}" ] && [ -s "${SECRETS_DIR}/internal_mtls_ca" ]; then
      if ! openssl verify -CAfile "${SECRETS_DIR}/internal_mtls_ca" "${path}" >/dev/null 2>&1; then
        bad "内部 mTLS 证书未由 internal_mtls_ca 签发：${path}"
      fi
    fi
  done
  IFS=';' read -r -a pair_list <<< "${PAIR_CHECKS}"
  for pair in "${pair_list[@]}"; do
    set -- ${pair}
    cert_path="${SECRETS_DIR}/$1"
    key_path="${SECRETS_DIR}/$2"
    if [ -s "${cert_path}" ] && [ -s "${key_path}" ]; then
      if ! diff <(openssl x509 -in "${cert_path}" -pubkey -noout 2>/dev/null) <(openssl pkey -in "${key_path}" -pubout 2>/dev/null) >/dev/null; then
        bad "证书与私钥不匹配：${cert_path} / ${key_path}"
      fi
    fi
  done
else
  note "openssl 未安装，跳过证书有效期与证书/私钥匹配校验"
fi

if [ -f "${CONTROL_ENV_FILE}" ] && { [ "${COMPOSE_ROLE}" = "all" ] || [ "${COMPOSE_ROLE}" = "center" ]; }; then
  check_forbidden_lines "${CONTROL_ENV_FILE}" "control-plane.env" \
    '^SPRING_PROFILES_ACTIVE=demo$' \
    '^TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true$' \
    '^AUDIT_STORE=memory$' \
    'REPLACE_' \
    'tcgp_dev_only'
  if ! grep -Eq '^TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true$' "${CONTROL_ENV_FILE}"; then
    bad "control-plane.env 必须启用 TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true（数据面内部调用需 mTLS）"
  fi
  for needed in TCGP_SECURITY_INTERNAL_MTLS_CERT_FILE TCGP_SECURITY_INTERNAL_MTLS_KEY_FILE TCGP_SECURITY_INTERNAL_MTLS_CA_FILE; do
    if ! grep -Eq "^${needed}=." "${CONTROL_ENV_FILE}"; then
      bad "control-plane.env 缺少必要内部 mTLS 配置：${needed}"
    fi
  done
  if grep -Eq '^AUTH_OIDC_ENABLED=true$' "${CONTROL_ENV_FILE}"; then
    if [ ! -s "${SECRETS_DIR}/oidc_client_secret" ]; then
      bad "AUTH_OIDC_ENABLED=true 但 oidc_client_secret 为空"
    fi
    for needed in AUTH_OIDC_ISSUER AUTH_OIDC_CLIENT_ID AUTH_OIDC_AUDIENCE AUTH_OIDC_REDIRECT_URI; do
      if ! grep -Eq "^${needed}=." "${CONTROL_ENV_FILE}"; then
        bad "AUTH_OIDC_ENABLED=true 但缺少必要配置：${needed}"
      fi
    done
  fi
  if grep -Eq '^BREAK_GLASS_ENABLED=true$' "${CONTROL_ENV_FILE}"; then
    if ! grep -Eq '^AUTH_OIDC_ENABLED=true$' "${CONTROL_ENV_FILE}"; then
      bad "BREAK_GLASS_ENABLED=true 必须同时启用 AUTH_OIDC_ENABLED=true"
    fi
    if [ ! -s "${SECRETS_DIR}/break_glass_credential" ]; then
      bad "BREAK_GLASS_ENABLED=true 但 break_glass_credential 为空"
    elif ! grep -q '"verifier"' "${SECRETS_DIR}/break_glass_credential"; then
      bad "break_glass_credential 必须为 PBKDF2 校验器 JSON（含 verifier），禁止明文口令"
    fi
    for needed in BREAK_GLASS_ACCOUNT_ID BREAK_GLASS_TENANT_ID BREAK_GLASS_REGION_IDS BREAK_GLASS_CREDENTIAL_FILE; do
      if ! grep -Eq "^${needed}=." "${CONTROL_ENV_FILE}"; then
        bad "BREAK_GLASS_ENABLED=true 但缺少必要配置：${needed}"
      fi
    done
  fi
fi

if [ -f "${DATA_ENV_FILE}" ] && { [ "${COMPOSE_ROLE}" = "all" ] || [ "${COMPOSE_ROLE}" = "region" ]; }; then
  check_forbidden_lines "${DATA_ENV_FILE}" "data-plane.env" \
    '^DEMO_MODE=true$' \
    '^INGEST_PULL_REQUIRE_TLS=false$' \
    '^INGEST_SYSLOG_UDP_ADDR=.' \
    '^INGEST_SYSLOG_TCP_ADDR=.' \
    '^ENFORCEMENT_SINGLE_OPERATOR_MODE=true$' \
    'L3_FAKE_KMS' \
    'REPLACE_' \
    'tcgp_dev_only'
  if ! grep -Eq '^DEMO_MODE=false$' "${DATA_ENV_FILE}"; then
    bad "data-plane.env 必须设置 DEMO_MODE=false"
  fi
  if ! grep -Eq '^INGEST_SYSLOG_TLS_ADDR=.' "${DATA_ENV_FILE}"; then
    bad "data-plane.env 必须启用 INGEST_SYSLOG_TLS_ADDR（仅 TLS 采集）"
  fi
  for needed in REGION_ID DETECTION_TENANT_ID POSTGRES_DSN KAFKA_BROKERS DETECTION_IDENTITY_PEPPER \
    L3_KMS_PROVIDER L3_KMS_KEY_ID L3_HMAC_TENANT_KEY_ID L3_VAULT_ADDR L3_VAULT_TOKEN_FILE \
    CONTROL_PLANE_TLS_CA_FILE CONTROL_PLANE_TLS_CLIENT_CERT_FILE CONTROL_PLANE_TLS_CLIENT_KEY_FILE \
    CONTROL_PLANE_API_KEY_FILE; do
    if ! grep -Eq "^${needed}=." "${DATA_ENV_FILE}"; then
      bad "data-plane.env 缺少必要配置：${needed}"
    fi
  done
  if grep -Eq '^(AUTONOMY_CONTROL_PLANE_URL|AUDIT_ARCHIVE_CONTROL_PLANE_URL|RULE_SYNC_CONTROL_PLANE_URL|EMERGENCY_STOP_CONTROL_PLANE_URL)=http://' "${DATA_ENV_FILE}"; then
    bad "data-plane.env 控制面内部调用必须使用 https://（mTLS），禁止明文 http://"
  fi
  if [ "${COMPOSE_ROLE}" = "region" ]; then
    for needed in KAFKA_SECURITY_PROTOCOL KAFKA_SASL_MECHANISM KAFKA_SASL_USERNAME KAFKA_TLS_CA_FILE KAFKA_SASL_PASSWORD_FILE; do
      if ! grep -Eq "^${needed}=." "${DATA_ENV_FILE}"; then
        bad "data-plane.env（D 跨节点拆分区域）缺少 Kafka TLS/SASL 配置：${needed}"
      fi
    done
    if ! grep -Eq '^KAFKA_SECURITY_PROTOCOL=SASL_SSL$' "${DATA_ENV_FILE}"; then
      bad "data-plane.env（D 跨节点拆分区域）必须设置 KAFKA_SECURITY_PROTOCOL=SASL_SSL"
    fi
    if grep -Eq '^(AUTONOMY_CONTROL_PLANE_URL|AUDIT_ARCHIVE_CONTROL_PLANE_URL|RULE_SYNC_CONTROL_PLANE_URL|EMERGENCY_STOP_CONTROL_PLANE_URL)=https://(control-plane|data-plane)(:[0-9]+)?(/|$)' "${DATA_ENV_FILE}"; then
      bad "data-plane.env（D 跨节点拆分区域）内部调用不得使用单机 Compose 内部主机名 control-plane/data-plane"
    fi
  fi
fi

if [ "${fail}" -ne 0 ]; then
  echo "FAIL: 生产 Compose 配置静态校验未通过" >&2
  exit 1
fi

if ! command -v "${DOCKER_BIN}" >/dev/null 2>&1; then
  bad "缺少 Docker CLI：${DOCKER_BIN}"
  exit 1
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT
if ! "${DOCKER_BIN}" compose --env-file "${COMPOSE_ENV_FILE}" -f "${COMPOSE_FILE}" config >"${TMP_DIR}/compose.yml" 2>"${TMP_DIR}/compose.err"; then
  echo "FAIL: docker compose config 失败：" >&2
  cat "${TMP_DIR}/compose.err" >&2
  exit 1
fi
pass "docker compose config 渲染成功"

while IFS= read -r line; do
  if [[ "${line}" =~ image:[[:space:]]*([^[:space:]]+) ]]; then
    ref="${BASH_REMATCH[1]}"
    if [[ ! "${ref}" =~ @sha256:[0-9a-f]{64}$ ]]; then
      bad "镜像未使用不可变 sha256 digest：${ref}"
    fi
  fi
done < <(grep -E '^[[:space:]]*image:' "${TMP_DIR}/compose.yml")

for pattern in 'L3_FAKE_KMS' 'DEMO_MODE:[[:space:]]*"true"' 'SPRING_PROFILES_ACTIVE:[[:space:]]*"demo"'; do
  if grep -Eq "${pattern}" "${TMP_DIR}/compose.yml"; then
    bad "渲染结果包含禁止的生产配置：${pattern}"
  fi
done

if [ "${COMPOSE_ROLE}" = "all" ] || [ "${COMPOSE_ROLE}" = "center" ]; then
  if ! grep -Fq 'TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "false"' "${TMP_DIR}/compose.yml"; then
    bad '渲染结果缺少生产基线：TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "false"'
  fi
fi
if [ "${COMPOSE_ROLE}" = "all" ] || [ "${COMPOSE_ROLE}" = "region" ]; then
  if ! grep -Fq 'DEMO_MODE: "false"' "${TMP_DIR}/compose.yml"; then
    bad '渲染结果缺少生产基线：DEMO_MODE: "false"'
  fi
fi

if [ "${fail}" -ne 0 ]; then
  echo "FAIL: 生产 Compose 配置静态校验未通过" >&2
  exit 1
fi

note "仅完成静态/TLS/Secret 配置校验，不代表目标主机已启动、备份恢复或容量验收通过。"
echo "PASS: 生产 Compose 静态校验通过（形态 D role=${COMPOSE_ROLE}，不宣称高可用）"
