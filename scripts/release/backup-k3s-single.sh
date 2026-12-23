#!/usr/bin/env bash
# K3s 单节点最小生产形态 E（ADR-0010）备份：使用临时 Pod + Flyway 迁移 Secret 备份控制面/区域 PostgreSQL。
# 不读取 Secret 明文到宿主机参数，不包含 Secret/TLS 私钥；备份产物需复制到独立加密存储。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
NAMESPACE="${NAMESPACE:-tcgp}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
KUBECTL="${KUBECTL_BIN:-kubectl}"
BACKUP_DIR="${BACKUP_DIR:-${ROOT_DIR}/.artifacts/k3s-backups}"
BACKUP_KEEP="${BACKUP_KEEP:-14}"
BACKUP_DATABASES="${BACKUP_DATABASES:-tcgp_control tcgp_data}"
BACKUP_PG_IMAGE="${BACKUP_PG_IMAGE:?BACKUP_PG_IMAGE 必填，例如 postgres:16-alpine@sha256:<64 位小写十六进制>}"
# 备份/恢复需要绕过 FORCE RLS 的管理账号（独立 Secret，仅挂载到临时备份/恢复 Pod；不得挂载到应用）。
BACKUP_DB_SECRET="${BACKUP_DB_SECRET:-tcgp-db-backup}"

fail() {
  echo "FAIL $*" >&2
  exit 1
}

[[ "${BACKUP_PG_IMAGE}" =~ @sha256:[0-9a-f]{64}$ ]] || fail "BACKUP_PG_IMAGE 必须固定 @sha256 digest，禁止 latest/tag"
command -v "${KUBECTL}" >/dev/null 2>&1 || fail "缺少 kubectl：${KUBECTL}"

KCTL=("${KUBECTL}")
if [[ -n "${KUBE_CONTEXT}" ]]; then
  KCTL+=(--context "${KUBE_CONTEXT}")
fi

secret_for_database() {
  case "$1" in
    tcgp_control) printf '%s' "tcgp-control-plane-db-migrations" ;;
    tcgp_data) printf '%s' "tcgp-region-db-migrations" ;;
    *) fail "不支持的数据库名：$1" ;;
  esac
}

check_backup_secret() {
  local keys
  keys="$("${KCTL[@]}" -n "${NAMESPACE}" get secret "${BACKUP_DB_SECRET}" \
    -o go-template='{{range $k, $_ := .data}}{{$k}}{{"\n"}}{{end}}' 2>/dev/null)" \
    || fail "缺少备份/恢复管理账号 Secret：${BACKUP_DB_SECRET}"
  grep -qxF "BACKUP_PGUSER" <<<"${keys}" || fail "Secret ${BACKUP_DB_SECRET} 缺少键：BACKUP_PGUSER"
  grep -qxF "BACKUP_PGPASSWORD" <<<"${keys}" || fail "Secret ${BACKUP_DB_SECRET} 缺少键：BACKUP_PGPASSWORD"
}

check_backup_secret

RUN_ID="$(date -u +%Y%m%dT%H%M%SZ)-$$"
PODS=()
cleanup() {
  for pod in "${PODS[@]:-}"; do
    [ -n "${pod}" ] && "${KCTL[@]}" -n "${NAMESPACE}" delete pod "${pod}" --ignore-not-found >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT

umask 077
mkdir -p "${BACKUP_DIR}"
chmod 700 "${BACKUP_DIR}" 2>/dev/null || true
run_dir="${BACKUP_DIR}/${RUN_ID}"
[ ! -e "${run_dir}" ] || fail "备份目录已存在：${run_dir}"
mkdir -p "${run_dir}"
chmod 700 "${run_dir}"

create_pg_pod() {
  local pod="$1" secret="$2"
  "${KCTL[@]}" -n "${NAMESPACE}" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${pod}
  namespace: ${NAMESPACE}
  labels:
    app.kubernetes.io/name: tcgp-backup
    tcgp.io/component: backup
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  securityContext:
    runAsNonRoot: true
    runAsUser: 10001
    runAsGroup: 10001
    fsGroup: 10001
    seccompProfile:
      type: RuntimeDefault
  containers:
    - name: pg
      image: "${BACKUP_PG_IMAGE}"
      command: ["sleep", "3600"]
      env:
        - name: HOME
          value: /tmp
        - name: FLYWAY_URL
          valueFrom:
            secretKeyRef:
              name: ${secret}
              key: FLYWAY_URL
        - name: BACKUP_PGUSER
          valueFrom:
            secretKeyRef:
              name: ${BACKUP_DB_SECRET}
              key: BACKUP_PGUSER
        - name: BACKUP_PGPASSWORD
          valueFrom:
            secretKeyRef:
              name: ${BACKUP_DB_SECRET}
              key: BACKUP_PGPASSWORD
      securityContext:
        allowPrivilegeEscalation: false
        readOnlyRootFilesystem: true
        capabilities:
          drop: ["ALL"]
      volumeMounts:
        - name: tmp
          mountPath: /tmp
  volumes:
    - name: tmp
      emptyDir: {}
YAML
  PODS+=("${pod}")
  "${KCTL[@]}" -n "${NAMESPACE}" wait --for=condition=Ready "pod/${pod}" --timeout=60s >/dev/null \
    || fail "备份 Pod 未就绪：${pod}"
}

dump_database() {
  local database="$1" secret pod target
  secret="$(secret_for_database "${database}")"
  pod="tcgp-backup-${RUN_ID//[^a-z0-9-]/-}-${database//_/-}"
  pod="${pod,,}"
  pod="${pod:0:63}"
  target="${run_dir}/${database}.dump"
  create_pg_pod "${pod}" "${secret}"
  if ! "${KCTL[@]}" -n "${NAMESPACE}" exec -i "${pod}" -- sh -c '
    set -eu
    url="${FLYWAY_URL:-}"
    case "$url" in
      jdbc:postgresql://*) rest="${url#jdbc:postgresql://}" ;;
      *) echo "FAIL FLYWAY_URL 必须为 jdbc:postgresql://" >&2; exit 1 ;;
    esac
    db="${rest#*/}"
    db="${db%%\?*}"
    hostport="${rest%%/*}"
    host="${hostport%%:*}"
    port="${hostport##*:}"
    [ "$port" != "$hostport" ] || port=5432
    case "$url" in
      *sslmode=verify-full*) export PGSSLMODE=verify-full ;;
      *sslmode=verify-ca*) export PGSSLMODE=verify-ca ;;
      *sslmode=require*) export PGSSLMODE=require ;;
      *sslmode=disable*) export PGSSLMODE=disable ;;
    esac
    export PGHOST="$host" PGPORT="$port" PGDATABASE="$db"
    export PGUSER="${BACKUP_PGUSER:?}" PGPASSWORD="${BACKUP_PGPASSWORD:?}"
    exec pg_dump --format=custom
  ' >"${target}"; then
    fail "${database} 备份失败"
  fi
  [ -s "${target}" ] || fail "${database} 备份为空"
  "${KCTL[@]}" -n "${NAMESPACE}" delete pod "${pod}" --ignore-not-found >/dev/null 2>&1 || true
}

for database in ${BACKUP_DATABASES}; do
  case "${database}" in
    tcgp_control|tcgp_data) ;;
    *) fail "不支持的数据库名：${database}" ;;
  esac
  dump_database "${database}"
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
  echo "source=k3s-single-node"
  echo "namespace=${NAMESPACE}"
  echo "databases=${BACKUP_DATABASES}"
  echo "format=postgresql_custom"
  echo "secrets_included=false"
  echo "checksum_file=checksums.sha256"
} >"${run_dir}/manifest.txt"

if [[ "${BACKUP_KEEP}" =~ ^[0-9]+$ ]] && [ "${BACKUP_KEEP}" -ge 1 ]; then
  mapfile -t all_backups < <(find "${BACKUP_DIR}" -mindepth 1 -maxdepth 1 -type d -name '20*T*Z-*' -printf '%f\n' | sort -r)
  if [ "${#all_backups[@]}" -gt "${BACKUP_KEEP}" ]; then
    for old in "${all_backups[@]:${BACKUP_KEEP}}"; do
      case "${old}" in
        */*|..|.) fail "非法备份目录名：${old}" ;;
      esac
      rm -rf -- "${BACKUP_DIR:?}/${old}"
    done
  fi
fi

echo "PASS K3s 单节点备份完成：${run_dir}"
echo "NOTE 备份不包含 Secret/TLS 私钥；请单独加密备份 Secret，并在目标环境执行 restore-k3s-single.sh 恢复演练。"
