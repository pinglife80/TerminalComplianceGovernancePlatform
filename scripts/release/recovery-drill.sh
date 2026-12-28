#!/usr/bin/env bash
# M1 恢复演练：真实主链重启、命令状态恢复、DLQ 持久与幂等重放、审计篡改/删尾/整链删除/自动补写。
# 需要 Docker、Go、Python3；脚本使用独立 Compose 项目与端口，避免影响默认本地栈。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${DRILL_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/recovery}"
COMPOSE_PROJECT_NAME="${DRILL_COMPOSE_PROJECT_NAME:-tcgp-recovery-drill}"
export ROOT_DIR COMPOSE_PROJECT_NAME
export E2E_CONTROL_PORT="${DRILL_CONTROL_PORT:-28180}"
export E2E_DATA_PLANE_PORT="${DRILL_DATA_PLANE_PORT:-28181}"
export E2E_SYSLOG_PORT="${DRILL_SYSLOG_PORT:-11524}"
export E2E_POSTGRES_PORT="${DRILL_POSTGRES_PORT:-25442}"

TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
CONTROL_BASE="http://127.0.0.1:${E2E_CONTROL_PORT}"
DATA_BASE="http://127.0.0.1:${E2E_DATA_PLANE_PORT}"
RUN_ID="$(date +%Y%m%d%H%M%S)-$$"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
LOG_FILE="${ARTIFACT_DIR}/drill-${RUN_ID}.log"
# 避免部分沙箱禁止 /dev/fd 进程替换：完整输出写入日志，结束后可查看末尾汇总路径。
exec >> "${LOG_FILE}" 2>&1

command -v docker >/dev/null 2>&1 || { echo "FAIL 缺少 docker" >&2; exit 1; }
command -v go >/dev/null 2>&1 || { echo "FAIL 缺少 go" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "FAIL 缺少 python3" >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "FAIL Docker daemon 不可用" >&2; exit 1; }

COMPOSE_FILE="deploy/compose/docker-compose.dev.yml"
COMPOSE_MAINLINE="tests/e2e/docker-compose.mainline.yml"
COMPOSE_RECOVERY="tests/e2e/docker-compose.recovery.yml"
compose=(docker compose -f "${COMPOSE_FILE}" -f "${COMPOSE_MAINLINE}" -f "${COMPOSE_RECOVERY}")

SHA="$(git rev-parse HEAD)"
echo "==> 恢复演练基线 SHA=${SHA} 项目=${COMPOSE_PROJECT_NAME} 端口(control=${E2E_CONTROL_PORT}, data=${E2E_DATA_PLANE_PORT}, syslog=${E2E_SYSLOG_PORT}, postgres=${E2E_POSTGRES_PORT})"

cleanup() {
  if [[ "${DRILL_KEEP_STACK:-0}" != "1" ]]; then
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

psql_control() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp_control -Atqc "$1"
}
psql_region() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -Atqc "$1"
}
cp_get() {
  local path="$1" roles="${2:-AUDITOR}"
  curl -fsS -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
    -H "X-Roles: ${roles}" -H "X-User-Id: recovery-drill" \
    -H "X-Request-Id: recovery-${RUN_ID}" "${CONTROL_BASE}${path}"
}
wait_http() {
  local url="$1" description="$2"
  for ((attempt = 0; attempt < 120; attempt++)); do
    if curl -fsS --max-time 2 "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description} 健康检查超时: ${url}" >&2
  exit 1
}
wait_sql() {
  local description="$1" database="$2" sql="$3" expected="$4" value=""
  for ((attempt = 0; attempt < 120; attempt++)); do
    if [[ "${database}" == "control" ]]; then
      value="$(psql_control "${sql}")"
    else
      value="$(psql_region "${sql}")"
    fi
    if [[ "${value}" == "${expected}" ]]; then
      echo "PASS ${description}: ${value}"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description}: got=${value:-empty} want=${expected}" >&2
  exit 1
}
assert_verify_valid() {
  local description="$1" body
  body="$(cp_get /api/v1/audit:verify AUDITOR)"
  echo "${body}" > "${ARTIFACT_DIR}/verify-${RUN_ID}-$(echo "${description}" | tr -cd '[:alnum:]').json"
  python3 - "${description}" "${body}" <<'PY'
import json
import sys

description, raw = sys.argv[1], sys.argv[2]
report = json.loads(raw)
if not report.get("valid"):
    raise SystemExit(f"FAIL {description}: 审计链校验未通过: {report}")
sources = {chain.get("source"): chain for chain in report.get("chains", [])}
if "control-plane" not in sources or "data-plane" not in sources:
    raise SystemExit(f"FAIL {description}: 缺少双链来源: {report}")
print(f"PASS {description}: valid=true control={sources['control-plane']['length']} region={sources['data-plane']['length']}")
PY
}

echo "==> 0. 清理旧演练资源并启动真实主链（控制面使用 tcgp_control 持久库，无 demo profile）"
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
"${compose[@]}" up -d --build postgres kafka control-db-init control-plane data-plane pull-fixture >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面"
wait_http "${DATA_BASE}/api/v1/health" "数据面"
echo "PASS 控制面/数据面启动完成"

echo "==> 1. 迁移正向、重复执行与不可逆声明"
bash scripts/release/test-migrations.sh | tee "${ARTIFACT_DIR}/migrations-${RUN_ID}.log"
CONTROL_MIGRATIONS="$(psql_control "SELECT count(*) FROM flyway_schema_history WHERE success;")"
[[ "${CONTROL_MIGRATIONS}" == "27" ]] || { echo "FAIL 控制面成功迁移数=${CONTROL_MIGRATIONS}，预期 27" >&2; exit 1; }
REGION_MIGRATIONS="$(psql_region "SELECT count(*) FROM flyway_schema_history WHERE success;")"
[[ "${REGION_MIGRATIONS}" == "38" ]] || { echo "FAIL 区域成功迁移数=${REGION_MIGRATIONS}，预期 38" >&2; exit 1; }
echo "PASS 真实栈空库迁移：控制面=${CONTROL_MIGRATIONS} 区域=${REGION_MIGRATIONS}"
echo "==> 1.1 重复执行迁移（控制面重启触发 Flyway validate，区域重跑 Flyway migrate）"
"${compose[@]}" restart control-plane >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面重启后"
"${compose[@]}" run --rm --no-deps migrate >/dev/null
CONTROL_MIGRATIONS_AFTER="$(psql_control "SELECT count(*) FROM flyway_schema_history WHERE success;")"
REGION_MIGRATIONS_AFTER="$(psql_region "SELECT count(*) FROM flyway_schema_history WHERE success;")"
[[ "${CONTROL_MIGRATIONS_AFTER}" == "27" && "${REGION_MIGRATIONS_AFTER}" == "38" ]] || {
  echo "FAIL 重复迁移后数量变化: control=${CONTROL_MIGRATIONS_AFTER} region=${REGION_MIGRATIONS_AFTER}" >&2
  exit 1
}
echo "PASS 重复迁移无新增版本：控制面=${CONTROL_MIGRATIONS_AFTER} 区域=${REGION_MIGRATIONS_AFTER}"
UNDO_FILES="$(find control-plane/src/main/resources/db/migration data-plane/migrations -type f \( -iname '*undo*' -o -iname '*down*' -o -iname '*rollback*' \) | wc -l | tr -d ' ')"
[[ "${UNDO_FILES}" == "0" ]] || { echo "FAIL 发现未声明的回滚迁移脚本: ${UNDO_FILES}" >&2; exit 1; }
echo "PASS 不可逆声明：仅前向 V*.sql，无 undo/down/rollback 脚本（回滚通过发布状态回滚与新版本迁移实现，不做破坏性降级）"

echo "==> 2. 真实 Syslog + HTTP Pull 主链与数据面重启恢复"
COMPOSE_EXTRA_OVERRIDE="${COMPOSE_RECOVERY}" \
DATA_BASE="${DATA_BASE}" CONTROL_BASE="${CONTROL_BASE}" \
  bash tests/e2e/mainline-journey.sh | tee "${ARTIFACT_DIR}/mainline-${RUN_ID}.log"
# shellcheck disable=SC1091
source "${ROOT_DIR}/.artifacts/e2e/journey.env"
# shellcheck disable=SC1091
source "${ROOT_DIR}/.artifacts/e2e/ids.env"
cp "${ROOT_DIR}/.artifacts/e2e/journey.env" "${ARTIFACT_DIR}/journey-${RUN_ID}.env"
cp "${ROOT_DIR}/.artifacts/e2e/ids.env" "${ARTIFACT_DIR}/ids-${RUN_ID}.env"
assert_verify_valid "主链结束后双链校验"

echo "==> 2.1 控制面真实重启后的规则版本与审计持久化"
RELEASE_BEFORE="$(psql_control "SELECT rule_id||'|'||desired_version||'|'||checksum FROM rule_release WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' ORDER BY created_at DESC LIMIT 1;")"
[[ -n "${RELEASE_BEFORE}" ]] || { echo "FAIL 控制面持久库缺少规则发布记录" >&2; exit 1; }
AUDIT_BEFORE="$(psql_control "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}';")"
"${compose[@]}" restart control-plane >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面真实重启后"
RELEASE_AFTER="$(psql_control "SELECT rule_id||'|'||desired_version||'|'||checksum FROM rule_release WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' ORDER BY created_at DESC LIMIT 1;")"
AUDIT_AFTER="$(psql_control "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}';")"
[[ "${RELEASE_AFTER}" == "${RELEASE_BEFORE}" ]] || { echo "FAIL 重启后规则发布变化: before=${RELEASE_BEFORE} after=${RELEASE_AFTER}" >&2; exit 1; }
[[ "${AUDIT_AFTER}" == "${AUDIT_BEFORE}" ]] || { echo "FAIL 重启后审计记录变化: before=${AUDIT_BEFORE} after=${AUDIT_AFTER}" >&2; exit 1; }
cp_get /api/v1/rules:releases ADMIN > "${ARTIFACT_DIR}/rule-releases-${RUN_ID}.json"
python3 - "${ARTIFACT_DIR}/rule-releases-${RUN_ID}.json" "${RELEASE_AFTER}" <<'PY'
import json
import sys

path, expected = sys.argv[1], sys.argv[2]
rule_id, version, checksum = expected.split("|")
releases = json.load(open(path, encoding="utf-8"))
matched = [item for item in releases if item.get("ruleId") == rule_id and str(item.get("desiredVersion")) == version and item.get("checksum") == checksum]
if not matched:
    raise SystemExit(f"FAIL 重启后 API 未返回持久发布: expected={expected} actual={releases}")
print(f"PASS 控制面重启后规则发布与审计记录保留: release={expected} releases={len(releases)}")
PY
assert_verify_valid "控制面重启后双链校验"

echo "==> 3. 审计待补写事件跨重启且无后续业务写入自动补写"
PENDING_ID="$(python3 -c 'import uuid; print(uuid.uuid4())')"
psql_control "INSERT INTO audit_pending_event (event_id, tenant_id, region_id, chain_scope, actor, roles, action, resource, decision, reason, request_id, user_agent, occurred_at, next_attempt_at) VALUES ('${PENDING_ID}', '${TENANT_ID}', '${REGION_ID}', 'region:${REGION_ID}', 'recovery-drill', 'AUDITOR', 'drill.audit.pending-recovered', 'audit', 'ALLOW', 'inserted before control-plane restart', 'req-pending-${RUN_ID}', 'recovery-drill', now(), now() + interval '8 seconds');"
PENDING_BEFORE="$(psql_control "SELECT count(*) FROM audit_pending_event WHERE event_id='${PENDING_ID}' AND status='PENDING';")"
[[ "${PENDING_BEFORE}" == "1" ]] || { echo "FAIL 待补写事件未入队" >&2; exit 1; }
"${compose[@]}" restart control-plane >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面补写重启后"
RECOVERED_SEQ=""
for ((attempt = 0; attempt < 40; attempt++)); do
  RECOVERED_SEQ="$(psql_control "SELECT seq_no FROM audit_record WHERE id='${PENDING_ID}' AND action='drill.audit.pending-recovered';")"
  if [[ -n "${RECOVERED_SEQ}" ]]; then
    break
  fi
  sleep 1
done
[[ -n "${RECOVERED_SEQ}" ]] || { echo "FAIL 待补写事件未在重启后自动落链" >&2; exit 1; }
PENDING_AFTER="$(psql_control "SELECT count(*) FROM audit_pending_event WHERE event_id='${PENDING_ID}';")"
[[ "${PENDING_AFTER}" == "0" ]] || { echo "FAIL 补写成功后待写队列未清除: ${PENDING_AFTER}" >&2; exit 1; }
echo "PASS 审计待补写跨重启自动落链: event_id=${PENDING_ID} seq_no=${RECOVERED_SEQ} pending_after=${PENDING_AFTER}"
assert_verify_valid "自动补写后双链校验"

echo "==> 4. 审计内容篡改、删尾、整链删除与告警；数据面审计内容篡改"
psql_control "DROP TABLE IF EXISTS drill_bak_record; DROP TABLE IF EXISTS drill_bak_anchor; CREATE TABLE drill_bak_record AS TABLE audit_record; CREATE TABLE drill_bak_anchor AS TABLE audit_chain_anchor;"
restore_control_audit() {
  psql_control "TRUNCATE audit_record; INSERT INTO audit_record SELECT * FROM drill_bak_record; TRUNCATE audit_chain_anchor; INSERT INTO audit_chain_anchor SELECT * FROM drill_bak_anchor;" >/dev/null
}
assert_control_invalid() {
  local description="$1" expected="$2" body
  body="$(cp_get /api/v1/audit:verify AUDITOR)"
  python3 - "${description}" "${expected}" "${body}" <<'PY'
import json
import sys

description, expected, raw = sys.argv[1], sys.argv[2], sys.argv[3]
report = json.loads(raw)
if report.get("valid"):
    raise SystemExit(f"FAIL {description}: 篡改未被发现: {report}")
control = next((c for c in report.get("chains", []) if c.get("source") == "control-plane"), None)
if control is None or control.get("valid") or not any(expected in p for p in control.get("problems", [])):
    raise SystemExit(f"FAIL {description}: 未包含预期问题 {expected!r}: {control}")
print(f"PASS {description}: valid=false problems={control['problems']}")
PY
}
psql_control "UPDATE audit_record SET action='TAMPERED' WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}' AND seq_no=(SELECT max(seq_no) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}');"
assert_control_invalid "控制面审计内容篡改" "hash 不匹配"
restore_control_audit
psql_control "DELETE FROM audit_record WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}' AND seq_no=(SELECT max(seq_no) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}');"
assert_control_invalid "控制面审计尾部删除" "链尾与独立锚点不符"
restore_control_audit
psql_control "DELETE FROM audit_record WHERE tenant_id='${TENANT_ID}' AND chain_scope='region:${REGION_ID}';"
assert_control_invalid "控制面审计整链删除" "整链删除或记录不可见"
restore_control_audit
assert_verify_valid "恢复控制面审计后双链校验"
psql_control "DROP TABLE drill_bak_record; DROP TABLE drill_bak_anchor;"
"${compose[@]}" logs --no-color control-plane > "${ARTIFACT_DIR}/control-plane-${RUN_ID}.log" 2>&1 || true
TAMPER_ALERTS="$(grep -c 'AUDIT_CHAIN_TAMPERED' "${ARTIFACT_DIR}/control-plane-${RUN_ID}.log" || true)"
[[ "${TAMPER_ALERTS}" -ge 3 ]] || { echo "FAIL AUDIT_CHAIN_TAMPERED 告警次数不足: ${TAMPER_ALERTS}" >&2; exit 1; }
echo "PASS 审计篡改告警日志计数=${TAMPER_ALERTS}"

psql_region "DROP TABLE IF EXISTS drill_bak_region_audit; CREATE TABLE drill_bak_region_audit AS SELECT * FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';"
psql_region "UPDATE audit_record SET action='TAMPERED' WHERE id=(SELECT id FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' ORDER BY seq_no DESC LIMIT 1);"
BODY="$(cp_get /api/v1/audit:verify AUDITOR)"
python3 - "${BODY}" <<'PY'
import json
import sys

report = json.loads(sys.argv[1])
region = next((c for c in report.get("chains", []) if c.get("source") == "data-plane"), None)
if report.get("valid") or region is None or region.get("valid") or not any("hash 不匹配" in p for p in region.get("problems", [])):
    raise SystemExit(f"FAIL 数据面审计内容篡改未被发现: {report}")
print(f"PASS 数据面审计内容篡改: valid=false problems={region['problems']}")
PY
psql_region "TRUNCATE audit_record; INSERT INTO audit_record SELECT * FROM drill_bak_region_audit; DROP TABLE drill_bak_region_audit;" >/dev/null
assert_verify_valid "恢复数据面审计后双链校验"

echo "==> 5. 采集死信跨重启保留、受控查询与幂等重放；命令状态机恢复/耗尽/补偿"
DLQ_PAYLOAD="not-a-valid-rfc5424-payload-${RUN_ID}"
python3 - "${E2E_SYSLOG_PORT}" "${DLQ_PAYLOAD}" <<'PY'
import socket
import sys

port, payload = int(sys.argv[1]), sys.argv[2]
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
    sock.sendto(payload.encode("utf-8"), ("127.0.0.1", port))
PY
DLQ_EVENT_ID=""
for ((attempt = 0; attempt < 60; attempt++)); do
  DLQ_EVENT_ID="$(psql_region "SELECT event_id FROM ingest_dead_letter WHERE encode(raw_sample,'escape') LIKE '%${DLQ_PAYLOAD}%' LIMIT 1;")"
  if [[ -n "${DLQ_EVENT_ID}" ]]; then
    break
  fi
  sleep 0.5
done
[[ -n "${DLQ_EVENT_ID}" ]] || { echo "FAIL 非法 Syslog 未进入持久死信队列" >&2; exit 1; }
DLQ_BEFORE="$(psql_region "SELECT event_id||'|'||source_id||'|'||replay_state||'|'||octet_length(raw_sample) FROM ingest_dead_letter WHERE event_id='${DLQ_EVENT_ID}';")"
"${compose[@]}" restart data-plane >/dev/null
wait_http "${DATA_BASE}/api/v1/health" "数据面重启后"
DLQ_AFTER="$(psql_region "SELECT event_id||'|'||source_id||'|'||replay_state||'|'||octet_length(raw_sample) FROM ingest_dead_letter WHERE event_id='${DLQ_EVENT_ID}';")"
[[ "${DLQ_AFTER}" == "${DLQ_BEFORE}" ]] || { echo "FAIL 数据面重启后死信变化: before=${DLQ_BEFORE} after=${DLQ_AFTER}" >&2; exit 1; }
echo "PASS 采集死信跨数据面重启保留: ${DLQ_AFTER}"

DSN_APP="postgres://tcgp_app:tcgp_app_dev_only@127.0.0.1:${E2E_POSTGRES_PORT}/tcgp?sslmode=disable"
DSN_MIGRATE="postgres://tcgp_migrate:tcgp_migrate_dev_only@127.0.0.1:${E2E_POSTGRES_PORT}/tcgp?sslmode=disable"
(
  cd "${ROOT_DIR}/data-plane"
  TEST_POSTGRES_DSN="${DSN_APP}" go test -count=1 -v ./internal/ingest -run 'TestPostgresDeadLetter' \
    > "${ARTIFACT_DIR}/go-ingest-dlq-${RUN_ID}.log"
  TEST_POSTGRES_DSN="${DSN_APP}" go test -count=1 -v ./internal/enforcement -run 'TestPostgres' \
    > "${ARTIFACT_DIR}/go-enforcement-recovery-${RUN_ID}.log"
  TEST_POSTGRES_DSN="${DSN_MIGRATE}" go test -count=1 -v ./internal/query -run 'TestPostgresOperationalQueriesAndAuditVerification' \
    > "${ARTIFACT_DIR}/go-query-audit-${RUN_ID}.log"
)
echo "PASS 死信受控查询/重复重放幂等（离真 PG + 应用角色）"
echo "PASS 命令 PENDING/RUNNING/RETRYING/COMPENSATING 跨进程与真实重启恢复、重试耗尽 DLQ/告警、并发租约单副本生效"
echo "--- 主链 DB 终态快照（故障注入与恢复结果）"
psql_region "SELECT command_id, state, attempts, last_error FROM action WHERE command_id IN ('${SYSLOG_COMMAND_ID}','${REJECT_COMMAND_ID}','${MISMATCH_COMMAND_ID}','${RECOVERY_COMMAND_ID}') ORDER BY command_id;" \
  | tee "${ARTIFACT_DIR}/action-states-${RUN_ID}.txt"
psql_region "SELECT command_id, kind, message FROM action_alert WHERE command_id IN ('${REJECT_COMMAND_ID}','${MISMATCH_COMMAND_ID}','${RECOVERY_COMMAND_ID}') ORDER BY command_id, kind;"
psql_region "SELECT a.command_id, count(att.id) FROM action a LEFT JOIN action_attempt att ON att.action_id = a.id WHERE a.command_id IN ('${SYSLOG_COMMAND_ID}','${REJECT_COMMAND_ID}','${MISMATCH_COMMAND_ID}','${RECOVERY_COMMAND_ID}') GROUP BY a.command_id ORDER BY a.command_id;"
psql_region "SELECT count(*) FROM outbox WHERE published_at IS NULL;" | tee "${ARTIFACT_DIR}/outbox-pending-${RUN_ID}.txt"
PENDING_OUTBOX="$(cat "${ARTIFACT_DIR}/outbox-pending-${RUN_ID}.txt")"
[[ "${PENDING_OUTBOX}" == "0" ]] || { echo "FAIL 演练结束时 Outbox 仍有未发布事件: ${PENDING_OUTBOX}" >&2; exit 1; }
assert_verify_valid "演练结束最终双链校验"

echo "DRILL_SHA=${SHA}"
echo "DRILL_LOG=${LOG_FILE}"
echo "DRILL_ARTIFACTS=${ARTIFACT_DIR}"
echo "PASS 恢复演练全部通过（基线 ${SHA}）"
