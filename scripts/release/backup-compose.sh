#!/usr/bin/env bash
# 形态 D 生产 Compose 备份：PostgreSQL 逻辑备份（custom format）+ SHA256 清单。
# 支持 --role all（单机 both）/center（仅 tcgp_control）/region（仅 tcgp_data）；拆分角色使用外部独立 PostgreSQL 时通过固定 digest 的 pg_dump 工具容器连接。
# 只备份数据库；Kafka/Redis 不作为事实源（区域事件由 PostgreSQL Outbox/区域库持久化，按平台恢复流程重放）。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/compose/docker-compose.prod.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-${ROOT_DIR}/deploy/compose/prod/compose.env}"
DOCKER_BIN="${DOCKER_BIN:-docker}"
BACKUP_DIR="${BACKUP_DIR:-${ROOT_DIR}/.artifacts/compose-backups}"
BACKUP_KEEP="${BACKUP_KEEP:-14}"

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

command -v "${DOCKER_BIN}" >/dev/null 2>&1 || fail "缺少 Docker CLI：${DOCKER_BIN}"
[ -f "${COMPOSE_FILE}" ] || fail "缺少 Compose 文件：${COMPOSE_FILE}"
[ -f "${COMPOSE_ENV_FILE}" ] || fail "缺少生产 Compose 变量文件：${COMPOSE_ENV_FILE}"

COMPOSE_ROLE="${COMPOSE_ROLE:-$(env_value COMPOSE_ROLE all)}"
case "${COMPOSE_ROLE}" in
  all) DEFAULT_DATABASES="tcgp_control tcgp_data" ;;
  center) DEFAULT_DATABASES="tcgp_control" ;;
  region) DEFAULT_DATABASES="tcgp_data" ;;
  *) fail "COMPOSE_ROLE 必须为 all|center|region（当前：${COMPOSE_ROLE}）" ;;
esac
BACKUP_DATABASES="${BACKUP_DATABASES:-${DEFAULT_DATABASES}}"
for database in ${BACKUP_DATABASES}; do
  case "${COMPOSE_ROLE}:${database}" in
    all:tcgp_control|all:tcgp_data|center:tcgp_control|region:tcgp_data) ;;
    *) fail "角色 ${COMPOSE_ROLE} 不允许备份数据库：${database}" ;;
  esac
done

SECRETS_DIR="$(env_value TCGP_SECRETS_DIR "${ROOT_DIR}/deploy/compose/prod/secrets")"
POSTGRES_IMAGE_VALUE="$(env_value POSTGRES_IMAGE "")"

resolve_external_target() {
  local database="$1"
  local dsn user control_env data_env
  if [ "${database}" = "tcgp_control" ]; then
    control_env="$(env_value CONTROL_PLANE_ENV_FILE "")"
    dsn="$(env_value CONTROL_PLANE_DB_URL "$(env_file_value "${control_env}" CONTROL_PLANE_DB_URL "")")"
    user="$(env_value CONTROL_PLANE_DB_USERNAME "$(env_file_value "${control_env}" CONTROL_PLANE_DB_USERNAME tcgp_app)")"
    [ -n "${dsn}" ] || fail "缺少 CONTROL_PLANE_DB_URL（拆分中心备份需要）"
    dsn="${dsn#jdbc:}"
    if [[ "${dsn}" != *://*@* ]]; then
      dsn="${dsn%%://*}://${user}@${dsn#*://}"
    fi
  else
    data_env="$(env_value DATA_PLANE_ENV_FILE "")"
    dsn="$(env_value REGION_POSTGRES_DSN "$(env_file_value "${data_env}" POSTGRES_DSN "")")"
    # data-plane.env 中 POSTGRES_DSN 可能含派生口令，拒绝用于命令行参数，仅使用 profile 提供的无口令 DSN
    if [[ "${dsn}" =~ ^postgres(ql)?://[^/@:]+:[^/@]*@ ]]; then
      fail "拆分区域备份需要无口令 REGION_POSTGRES_DSN（口令仅经 db_app_password Secret 注入）"
    fi
    [ -n "${dsn}" ] || fail "缺少 REGION_POSTGRES_DSN（拆分区备份需要）"
  fi
  printf '%s' "${dsn}"
}

umask 077
mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}" 2>/dev/null || true
run_dir="${BACKUP_DIR}/$(date -u +%Y%m%dT%H%M%SZ)"
if [ -e "${run_dir}" ]; then
  fail "备份目录已存在：${run_dir}（请稍后重试或指定 BACKUP_DIR）"
fi
mkdir -p "${run_dir}"
chmod 700 "${run_dir}"

if [ "${COMPOSE_ROLE}" = "all" ]; then
  compose=("${DOCKER_BIN}" compose --env-file "${COMPOSE_ENV_FILE}" -f "${COMPOSE_FILE}")
  for database in ${BACKUP_DATABASES}; do
    "${compose[@]}" exec -T postgres sh -c '
      set -eu
      export PGPASSWORD="$(cat /run/secrets/postgres_admin_password)"
      exec pg_dump --username postgres --dbname "$1" --format=custom
    ' sh "${database}" >"${run_dir}/${database}.dump"
    [ -s "${run_dir}/${database}.dump" ] || fail "${database} 备份为空"
  done
else
  [ -n "${POSTGRES_IMAGE_VALUE}" ] || fail "拆分角色备份需要 POSTGRES_IMAGE（固定 digest 的 pg_dump 工具镜像）"
  [ -s "${SECRETS_DIR}/db_app_password" ] || fail "缺少 db_app_password Secret 文件：${SECRETS_DIR}/db_app_password"
  for database in ${BACKUP_DATABASES}; do
    dsn="$(resolve_external_target "${database}")"
    PGPASSWORD="$(cat "${SECRETS_DIR}/db_app_password")" \
      "${DOCKER_BIN}" run --rm --pull=never --network host -e PGPASSWORD \
      -v "${SECRETS_DIR}:/run/secrets:ro" "${POSTGRES_IMAGE_VALUE}" \
      pg_dump --dbname="${dsn}" --format=custom >"${run_dir}/${database}.dump"
    [ -s "${run_dir}/${database}.dump" ] || fail "${database} 备份为空"
  done
fi

(
  cd "${run_dir}"
  : > checksums.sha256
  for database in ${BACKUP_DATABASES}; do
    sha256sum "${database}.dump" >> checksums.sha256
  done
)
{
  echo "backup_created_at_utc=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "git_commit=$(git -C "${ROOT_DIR}" rev-parse HEAD 2>/dev/null || echo unknown)"
  echo "compose_role=${COMPOSE_ROLE}"
  echo "databases=${BACKUP_DATABASES}"
  echo "format=postgresql_custom"
  echo "secrets_included=false"
  echo "checksum_file=checksums.sha256"
} >"${run_dir}/manifest.txt"

# 仅保留最近 BACKUP_KEEP 个备份目录。
if [[ "${BACKUP_KEEP}" =~ ^[0-9]+$ ]] && [ "${BACKUP_KEEP}" -ge 1 ]; then
  mapfile -t all_backups < <(find "${BACKUP_DIR}" -mindepth 1 -maxdepth 1 -type d -name '20*T*Z' -printf '%f\n' | sort -r)
  if [ "${#all_backups[@]}" -gt "${BACKUP_KEEP}" ]; then
    for old in "${all_backups[@]:${BACKUP_KEEP}}"; do
      case "${old}" in
        */*|..|.) fail "非法备份目录名：${old}" ;;
      esac
      rm -rf -- "${BACKUP_DIR:?}/${old}"
    done
  fi
fi

echo "PASS 备份完成：${run_dir}"
echo "NOTE 备份不包含 secret/TLS 私钥；请用独立的密钥管理流程备份 Secret，并执行 restore-compose.sh 恢复演练。"
