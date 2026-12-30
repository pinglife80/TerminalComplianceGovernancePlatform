#!/usr/bin/env bash
# 形态 D 生产 Compose 恢复：校验备份清单后恢复 tcgp_control/tcgp_data（pg_restore --clean）。
# 支持 --role all（单机 both）/center（仅 tcgp_control）/region（仅 tcgp_data）；拆分角色使用固定 digest 的 pg_restore 工具容器连接外部独立 PostgreSQL。
# 必须显式设置 CONFIRM_RESTORE=1；默认不启动应用服务，恢复完成后再按 runbook 启动并验证。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/compose/docker-compose.prod.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-${ROOT_DIR}/deploy/compose/prod/compose.env}"
DOCKER_BIN="${DOCKER_BIN:-docker}"
BACKUP_DIR="${1:-${BACKUP_DIR:-}}"

fail() {
  echo "FAIL $*" >&2
  exit 1
}

env_value() {
  local key="$1" default="${2:-}"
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

env_file_value() {
  local file="$1" key="$2" default="${3:-}"
  if [ -n "${file}" ] && [ -f "${file}" ]; then
    local value
    value="$(awk -v k="${key}" -F= '$1 == k { sub(/^[^=]*=/, ""); gsub(/^"|"$/, ""); print; exit }' "${file}")"
    if [ -n "${value}" ]; then
      printf '%s' "${value}"
      return 0
    fi
  fi
  printf '%s' "${default}"
}

[ -n "${BACKUP_DIR}" ] || fail "用法：bash scripts/release/restore-compose.sh <backup_dir>（或设置 BACKUP_DIR）"
[ -d "${BACKUP_DIR}" ] || fail "备份目录不存在：${BACKUP_DIR}"
[ "${CONFIRM_RESTORE:-0}" = "1" ] || fail "恢复会覆盖目标数据库；必须显式设置 CONFIRM_RESTORE=1 确认"
command -v "${DOCKER_BIN}" >/dev/null 2>&1 || fail "缺少 Docker CLI：${DOCKER_BIN}"
[ -f "${COMPOSE_FILE}" ] || fail "缺少 Compose 文件：${COMPOSE_FILE}"
[ -f "${COMPOSE_ENV_FILE}" ] || fail "缺少生产 Compose 变量文件：${COMPOSE_ENV_FILE}"
[ -f "${BACKUP_DIR}/checksums.sha256" ] || fail "缺少备份校验文件：${BACKUP_DIR}/checksums.sha256"

COMPOSE_ROLE="${COMPOSE_ROLE:-$(env_value COMPOSE_ROLE all)}"
case "${COMPOSE_ROLE}" in
  all) DEFAULT_DATABASES="tcgp_control tcgp_data"; STOP_SERVICES="control-plane data-plane frontend gateway"; START_SERVICES="control-plane data-plane frontend gateway" ;;
  center) DEFAULT_DATABASES="tcgp_control"; STOP_SERVICES="control-plane frontend gateway"; START_SERVICES="control-plane frontend gateway" ;;
  region) DEFAULT_DATABASES="tcgp_data"; STOP_SERVICES="data-plane gateway"; START_SERVICES="data-plane gateway" ;;
  *) fail "COMPOSE_ROLE 必须为 all|center|region（当前：${COMPOSE_ROLE}）" ;;
esac
BACKUP_DATABASES="${BACKUP_DATABASES:-${DEFAULT_DATABASES}}"
for database in ${BACKUP_DATABASES}; do
  case "${COMPOSE_ROLE}:${database}" in
    all:tcgp_control|all:tcgp_data|center:tcgp_control|region:tcgp_data) ;;
    *) fail "角色 ${COMPOSE_ROLE} 不允许恢复数据库：${database}" ;;
  esac
done

if ! (cd "${BACKUP_DIR}" && sha256sum -c checksums.sha256 >/dev/null); then
  fail "备份校验失败（checksums.sha256 不匹配），拒绝恢复"
fi

for database in ${BACKUP_DATABASES}; do
  [ -s "${BACKUP_DIR}/${database}.dump" ] || fail "缺少或空备份文件：${BACKUP_DIR}/${database}.dump"
done

compose=("${DOCKER_BIN}" compose --env-file "${COMPOSE_ENV_FILE}" -f "${COMPOSE_FILE}")
echo "==> 停止应用服务（保留数据库）"
"${compose[@]}" stop ${STOP_SERVICES} >/dev/null || fail "停止应用服务失败"

if [ "${COMPOSE_ROLE}" = "all" ]; then
  for database in ${BACKUP_DATABASES}; do
    echo "==> 恢复 ${database}"
    "${compose[@]}" exec -T postgres sh -c '
      set -eu
      export PGPASSWORD="$(cat /run/secrets/postgres_admin_password)"
      exec pg_restore --username postgres --dbname "$1" --clean --if-exists --exit-on-error
    ' sh "${database}" <"${BACKUP_DIR}/${database}.dump" || fail "${database} 恢复失败"
  done
else
  SECRETS_DIR="$(env_value TCGP_SECRETS_DIR "${ROOT_DIR}/deploy/compose/prod/secrets")"
  POSTGRES_IMAGE_VALUE="$(env_value POSTGRES_IMAGE "")"
  [ -n "${POSTGRES_IMAGE_VALUE}" ] || fail "拆分角色恢复需要 POSTGRES_IMAGE（固定 digest 的 pg_restore 工具镜像）"
  [ -s "${SECRETS_DIR}/db_app_password" ] || fail "缺少 db_app_password Secret 文件：${SECRETS_DIR}/db_app_password"
  resolve_external_target() {
    local database="$1" dsn user control_env
    if [ "${database}" = "tcgp_control" ]; then
      control_env="$(env_value CONTROL_PLANE_ENV_FILE "")"
      dsn="$(env_value CONTROL_PLANE_DB_URL "$(env_file_value "${control_env}" CONTROL_PLANE_DB_URL "")")"
      user="$(env_value CONTROL_PLANE_DB_USERNAME "$(env_file_value "${control_env}" CONTROL_PLANE_DB_USERNAME tcgp_app)")"
      [ -n "${dsn}" ] || fail "缺少 CONTROL_PLANE_DB_URL（拆分中心恢复需要）"
      dsn="${dsn#jdbc:}"
      if [[ "${dsn}" != *://*@* ]]; then
        dsn="${dsn%%://*}://${user}@${dsn#*://}"
      fi
    else
      dsn="$(env_value REGION_POSTGRES_DSN "")"
      if [[ "${dsn}" =~ ^postgres(ql)?://[^/@:]+:[^/@]*@ ]]; then
        fail "拆分区域恢复需要无口令 REGION_POSTGRES_DSN（口令仅经 db_app_password Secret 注入）"
      fi
      [ -n "${dsn}" ] || fail "缺少 REGION_POSTGRES_DSN（拆分区域恢复需要）"
    fi
    printf '%s' "${dsn}"
  }
  for database in ${BACKUP_DATABASES}; do
    echo "==> 恢复 ${database}"
    dsn="$(resolve_external_target "${database}")"
    PGPASSWORD="$(cat "${SECRETS_DIR}/db_app_password")" \
      "${DOCKER_BIN}" run --rm --pull=never --network host -e PGPASSWORD \
      -v "${SECRETS_DIR}:/run/secrets:ro" "${POSTGRES_IMAGE_VALUE}" \
      pg_restore --dbname="${dsn}" --clean --if-exists --exit-on-error \
      <"${BACKUP_DIR}/${database}.dump" || fail "${database} 恢复失败"
  done
fi

if [ "${RESTORE_START_SERVICES:-0}" = "1" ]; then
  echo "==> 启动应用服务"
  "${compose[@]}" up -d ${START_SERVICES} || fail "应用服务启动失败"
else
  echo "NOTE 数据库已恢复；确认无误后执行 docker compose --env-file ${COMPOSE_ENV_FILE} -f ${COMPOSE_FILE} up -d 启动应用并执行 smoke/TLS 校验。"
fi

echo "PASS 恢复完成：${BACKUP_DIR}"
