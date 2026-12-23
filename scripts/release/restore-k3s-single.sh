#!/usr/bin/env bash
# K3s 单节点最小生产形态 E（ADR-0010）恢复：校验备份摘要，使用临时 Pod + pg_restore 恢复控制面/区域库。
# 必须显式设置 CONFIRM_RESTORE=1；默认先缩容应用 Deployment，恢复后不自动启动（由操作者确认）。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
NAMESPACE="${NAMESPACE:-tcgp}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
KUBECTL="${KUBECTL_BIN:-kubectl}"
BACKUP_DIR="${1:-${BACKUP_DIR:-}}"
BACKUP_DATABASES="${BACKUP_DATABASES:-tcgp_control tcgp_data}"
BACKUP_PG_IMAGE="${BACKUP_PG_IMAGE:?BACKUP_PG_IMAGE 必填，例如 postgres:16-alpine@sha256:<64 位小写十六进制>}"
# 恢复需要绕过 FORCE RLS 的管理账号（独立 Secret，仅挂载到临时恢复 Pod；不得挂载到应用）。
BACKUP_DB_SECRET="${BACKUP_DB_SECRET:-tcgp-db-backup}"

fail() {
  echo "FAIL $*" >&2
  exit 1
}

[ -n "${BACKUP_DIR}" ] || fail "用法：bash scripts/release/restore-k3s-single.sh <backup_dir>（或设置 BACKUP_DIR）"
[ -d "${BACKUP_DIR}" ] || fail "备份目录不存在：${BACKUP_DIR}"
[ "${CONFIRM_RESTORE:-0}" = "1" ] || fail "恢复会覆盖目标数据库；必须显式设置 CONFIRM_RESTORE=1 确认"
[[ "${BACKUP_PG_IMAGE}" =~ @sha256:[0-9a-f]{64}$ ]] || fail "BACKUP_PG_IMAGE 必须固定 @sha256 digest"
command -v "${KUBECTL}" >/dev/null 2>&1 || fail "缺少 kubectl：${KUBECTL}"
[ -f "${BACKUP_DIR}/checksums.sha256" ] || fail "缺少备份校验文件：${BACKUP_DIR}/checksums.sha256"

if ! (cd "${BACKUP_DIR}" && sha256sum -c checksums.sha256 >/dev/null); then
  fail "备份校验失败（checksums.sha256 不匹配），拒绝恢复"
fi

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

for database in ${BACKUP_DATABASES}; do
  case "${database}" in
    tcgp_control|tcgp_data) ;;
    *) fail "不支持的数据库名：${database}" ;;
  esac
  [ -s "${BACKUP_DIR}/${database}.dump" ] || fail "缺少或空备份文件：${BACKUP_DIR}/${database}.dump"
done

RUN_ID="$(date -u +%Y%m%dT%H%M%SZ)-$$"
PODS=()
cleanup() {
  for pod in "${PODS[@]:-}"; do
    [ -n "${pod}" ] && "${KCTL[@]}" -n "${NAMESPACE}" delete pod "${pod}" --ignore-not-found >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT

if [ "${RESTORE_STOP_APPS:-1}" = "1" ]; then
  echo "==> 缩容应用 Deployment 为 0（避免恢复期间写入）"
  for dep in tcgp-control-plane tcgp-data-plane tcgp-frontend; do
    "${KCTL[@]}" -n "${NAMESPACE}" scale deployment "${dep}" --replicas=0 >/dev/null || fail "缩容失败：${dep}"
  done
fi

create_pg_pod() {
  local pod="$1" secret="$2"
  "${KCTL[@]}" -n "${NAMESPACE}" apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${pod}
  namespace: ${NAMESPACE}
  labels:
    app.kubernetes.io/name: tcgp-restore
    tcgp.io/component: restore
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
    || fail "恢复 Pod 未就绪：${pod}"
}

restore_database() {
  local database="$1" secret pod source
  secret="$(secret_for_database "${database}")"
  pod="tcgp-restore-${RUN_ID//[^a-z0-9-]/-}-${database//_/-}"
  pod="${pod,,}"
  pod="${pod:0:63}"
  source="${BACKUP_DIR}/${database}.dump"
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
    exec pg_restore --dbname "${PGDATABASE:?}" --clean --if-exists --exit-on-error
  ' <"${source}"; then
    fail "${database} 恢复失败"
  fi
  "${KCTL[@]}" -n "${NAMESPACE}" delete pod "${pod}" --ignore-not-found >/dev/null 2>&1 || true
}

for database in ${BACKUP_DATABASES}; do
  restore_database "${database}"
done

if [ "${RESTORE_START_APPS:-0}" = "1" ]; then
  echo "==> 恢复应用 Deployment 为 1"
  for dep in tcgp-control-plane tcgp-data-plane tcgp-frontend; do
    "${KCTL[@]}" -n "${NAMESPACE}" scale deployment "${dep}" --replicas=1 >/dev/null || fail "启动失败：${dep}"
  done
else
  echo "NOTE 数据库已恢复；确认无误后执行：kubectl -n ${NAMESPACE} scale deployment tcgp-control-plane tcgp-data-plane tcgp-frontend --replicas=1（或逐个 ReplicaSet/Helm 升级恢复）。"
fi

echo "PASS K3s 单节点恢复完成：${BACKUP_DIR}"
