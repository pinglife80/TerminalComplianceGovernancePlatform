#!/usr/bin/env bash
# 形态 D 生产 Compose 备份：PostgreSQL 逻辑备份（custom format）+ SHA256 清单。
# 只备份数据库；Kafka/Redis 不作为事实源（区域事件由 PostgreSQL Outbox/区域库持久化，按平台恢复流程重放）。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-${ROOT_DIR}/deploy/compose/docker-compose.prod.yml}"
COMPOSE_ENV_FILE="${COMPOSE_ENV_FILE:-${ROOT_DIR}/deploy/compose/prod/compose.env}"
DOCKER_BIN="${DOCKER_BIN:-docker}"
BACKUP_DIR="${BACKUP_DIR:-${ROOT_DIR}/.artifacts/compose-backups}"
BACKUP_KEEP="${BACKUP_KEEP:-14}"
BACKUP_DATABASES="${BACKUP_DATABASES:-tcgp_control tcgp_data}"

fail() {
  echo "FAIL $*" >&2
  exit 1
}

command -v "${DOCKER_BIN}" >/dev/null 2>&1 || fail "缺少 Docker CLI：${DOCKER_BIN}"
[ -f "${COMPOSE_FILE}" ] || fail "缺少 Compose 文件：${COMPOSE_FILE}"
[ -f "${COMPOSE_ENV_FILE}" ] || fail "缺少生产 Compose 变量文件：${COMPOSE_ENV_FILE}"

compose=("${DOCKER_BIN}" compose --env-file "${COMPOSE_ENV_FILE}" -f "${COMPOSE_FILE}")
umask 077
mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}" 2>/dev/null || true
run_dir="${BACKUP_DIR}/$(date -u +%Y%m%dT%H%M%SZ)"
if [ -e "${run_dir}" ]; then
  fail "备份目录已存在：${run_dir}（请稍后重试或指定 BACKUP_DIR）"
fi
mkdir -p "${run_dir}"
chmod 700 "${run_dir}"

for database in ${BACKUP_DATABASES}; do
  case "${database}" in
    tcgp_control|tcgp_data) ;;
    *) fail "不支持的数据库名：${database}" ;;
  esac
  "${compose[@]}" exec -T postgres sh -c '
    set -eu
    export PGPASSWORD="$(cat /run/secrets/postgres_admin_password)"
    exec pg_dump --username postgres --dbname "$1" --format=custom
  ' sh "${database}" >"${run_dir}/${database}.dump"
  [ -s "${run_dir}/${database}.dump" ] || fail "${database} 备份为空"
done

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
