#!/usr/bin/env bash
# 形态 D 生产 Compose 恢复：校验备份清单后恢复 tcgp_control/tcgp_data（pg_restore --clean）。
# 必须显式设置 CONFIRM_RESTORE=1；默认不启动应用服务，恢复完成后再按 runbook 启动并验证。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/compose/docker-compose.prod.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-${ROOT_DIR}/deploy/compose/prod/compose.env}"
DOCKER_BIN="${DOCKER_BIN:-docker}"
BACKUP_DIR="${1:-${BACKUP_DIR:-}}"
BACKUP_DATABASES="${BACKUP_DATABASES:-tcgp_control tcgp_data}"

fail() {
  echo "FAIL $*" >&2
  exit 1
}

[ -n "${BACKUP_DIR}" ] || fail "用法：bash scripts/release/restore-compose.sh <backup_dir>（或设置 BACKUP_DIR）"
[ -d "${BACKUP_DIR}" ] || fail "备份目录不存在：${BACKUP_DIR}"
[ "${CONFIRM_RESTORE:-0}" = "1" ] || fail "恢复会覆盖目标数据库；必须显式设置 CONFIRM_RESTORE=1 确认"
command -v "${DOCKER_BIN}" >/dev/null 2>&1 || fail "缺少 Docker CLI：${DOCKER_BIN}"
[ -f "${COMPOSE_FILE}" ] || fail "缺少 Compose 文件：${COMPOSE_FILE}"
[ -f "${COMPOSE_ENV_FILE}" ] || fail "缺少生产 Compose 变量文件：${COMPOSE_ENV_FILE}"
[ -f "${BACKUP_DIR}/checksums.sha256" ] || fail "缺少备份校验文件：${BACKUP_DIR}/checksums.sha256"

if ! (cd "${BACKUP_DIR}" && sha256sum -c checksums.sha256 >/dev/null); then
  fail "备份校验失败（checksums.sha256 不匹配），拒绝恢复"
fi

for database in ${BACKUP_DATABASES}; do
  case "${database}" in
    tcgp_control|tcgp_data) ;;
    *) fail "不支持的数据库名：${database}" ;;
  esac
  [ -s "${BACKUP_DIR}/${database}.dump" ] || fail "缺少或空备份文件：${BACKUP_DIR}/${database}.dump"
done

compose=("${DOCKER_BIN}" compose --env-file "${COMPOSE_ENV_FILE}" -f "${COMPOSE_FILE}")
echo "==> 停止应用服务（保留 PostgreSQL）"
"${compose[@]}" stop control-plane data-plane frontend gateway >/dev/null || fail "停止应用服务失败"

for database in ${BACKUP_DATABASES}; do
  echo "==> 恢复 ${database}"
  "${compose[@]}" exec -T postgres sh -c '
    set -eu
    export PGPASSWORD="$(cat /run/secrets/postgres_admin_password)"
    exec pg_restore --username postgres --dbname "$1" --clean --if-exists --exit-on-error
  ' sh "${database}" <"${BACKUP_DIR}/${database}.dump" || fail "${database} 恢复失败"
done

if [ "${RESTORE_START_SERVICES:-0}" = "1" ]; then
  echo "==> 启动应用服务"
  "${compose[@]}" up -d control-plane data-plane frontend gateway || fail "应用服务启动失败"
else
  echo "NOTE 数据库已恢复；确认无误后执行 docker compose --env-file ${COMPOSE_ENV_FILE} -f ${COMPOSE_FILE} up -d 启动应用并执行 smoke/TLS 校验。"
fi

echo "PASS 恢复完成：${BACKUP_DIR}"
