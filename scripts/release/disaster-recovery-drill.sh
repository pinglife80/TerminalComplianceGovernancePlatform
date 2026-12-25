#!/usr/bin/env bash
# M4-04 灾备演练（开发态）：本地 Compose 标准组件可用性、RPO/RTO 与中间件故障恢复。
# 覆盖：控制面进程重启、PostgreSQL 故障/恢复与逻辑备份-恢复（RPO/RTO）、
# Kafka 不可用期间事件持久化与恢复、Redis 不可用期间数据面可用性与恢复。
# 仅验证本地/标准组件恢复流程，不代表生产多活或目标环境 RTO/RPO 已达标（归 M6-06）。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${DR_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/dr-drill}"
COMPOSE_PROJECT_NAME="${DR_COMPOSE_PROJECT_NAME:-tcgp-dr-drill}"
export ROOT_DIR COMPOSE_PROJECT_NAME
export E2E_CONTROL_PORT="${DR_CONTROL_PORT:-28480}"
export E2E_DATA_PLANE_PORT="${DR_DATA_PLANE_PORT:-28481}"
export E2E_SYSLOG_PORT="${DR_SYSLOG_PORT:-11564}"
export E2E_POSTGRES_PORT="${DR_POSTGRES_PORT:-25462}"

TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
CONTROL_BASE="http://127.0.0.1:${E2E_CONTROL_PORT}"
DATA_BASE="http://127.0.0.1:${E2E_DATA_PLANE_PORT}"
RUN_ID="$(date +%Y%m%d%H%M%S)-$$"
RTO_MAX_SECONDS="${DR_RTO_MAX_SECONDS:-180}"
RPO_MAX_SECONDS="${DR_RPO_MAX_SECONDS:-300}"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
LOG_FILE="${ARTIFACT_DIR}/dr-${RUN_ID}.log"
exec >> "${LOG_FILE}" 2>&1

command -v docker >/dev/null 2>&1 || { echo "FAIL 缺少 docker" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "FAIL 缺少 python3" >&2; exit 1; }
command -v curl >/dev/null 2>&1 || { echo "FAIL 缺少 curl" >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "FAIL Docker daemon 不可用" >&2; exit 1; }

compose=(docker compose -f deploy/compose/docker-compose.dev.yml \
  -f tests/e2e/docker-compose.mainline.yml \
  -f tests/e2e/docker-compose.recovery.yml)

SHA="$(git rev-parse HEAD)"
echo "==> M4-04 灾备演练基线 SHA=${SHA} 项目=${COMPOSE_PROJECT_NAME} 端口(control=${E2E_CONTROL_PORT}, data=${E2E_DATA_PLANE_PORT}, syslog=${E2E_SYSLOG_PORT}, postgres=${E2E_POSTGRES_PORT}) 时间=$(date -u +%Y-%m-%dT%H:%M:%SZ)"

cleanup() {
  local status=$?
  if [[ "${DR_KEEP_STACK:-0}" != "1" ]]; then
    "${compose[@]}" logs --no-color > "${ARTIFACT_DIR}/compose-${RUN_ID}.log" 2>&1 || true
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  return "${status}"
}
trap cleanup EXIT

now_ms() {
  python3 -c 'import time; print(int(time.time() * 1000))'
}
duration_seconds() {
  python3 -c 'import sys; print(round((int(sys.argv[2]) - int(sys.argv[1])) / 1000, 3))' "$1" "$2"
}
psql_control() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp_control -qAt -v ON_ERROR_STOP=1 -c "$1"
}
psql_region() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -qAt -v ON_ERROR_STOP=1 -c "$1"
}
control_curl() {
  local path="$1" roles="${2:-VIEWER}"
  curl -fsS --max-time 5 -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
    -H "X-Roles: ${roles}" -H "X-User-Id: dr-drill" -H "X-Request-Id: dr-${RUN_ID}" \
    "${CONTROL_BASE}${path}"
}
wait_http_up() {
  local url="$1" description="$2" attempts="${3:-180}"
  for ((attempt = 0; attempt < attempts; attempt++)); do
    if curl -fsS --max-time 2 "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description} 健康检查超时: ${url}" >&2
  exit 1
}
wait_control_api_up() {
  for ((attempt = 0; attempt < 180; attempt++)); do
    if control_curl "/api/v1/configs?page=1&pageSize=1" VIEWER >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL 控制面业务 API 未恢复可用" >&2
  exit 1
}
wait_control_api_down() {
  for ((attempt = 0; attempt < 120; attempt++)); do
    if ! control_curl "/api/v1/configs?page=1&pageSize=1" VIEWER >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL 控制面业务 API 未按预期因 PostgreSQL 不可用而降级" >&2
  exit 1
}
wait_kafka() {
  for ((attempt = 0; attempt < 120; attempt++)); do
    if "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh \
        --bootstrap-server localhost:9092 --list >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "FAIL Kafka 未恢复可用" >&2
  exit 1
}
wait_redis() {
  for ((attempt = 0; attempt < 60; attempt++)); do
    if [[ "$("${compose[@]}" exec -T redis redis-cli ping 2>/dev/null | tr -d '\r')" == "PONG" ]]; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL Redis 未恢复可用" >&2
  exit 1
}
wait_sql_region() {
  local description="$1" sql="$2" expected="$3" value=""
  for ((attempt = 0; attempt < 120; attempt++)); do
    value="$(psql_region "${sql}" 2>/dev/null || true)"
    if [[ "${value}" == "${expected}" ]]; then
      echo "PASS ${description}: ${value}"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description}: got=${value:-empty} want=${expected}" >&2
  exit 1
}
create_config() {
  local cfg_type="$1"
  local key="dr-${RUN_ID}-${cfg_type}"
  curl -fsS --max-time 5 -X POST "${CONTROL_BASE}/api/v1/configs" \
    -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
    -H "X-Roles: ADMIN" -H "X-User-Id: dr-drill" -H "X-Request-Id: dr-${RUN_ID}" \
    -H "Idempotency-Key: ${key}" -H "Content-Type: application/json" \
    -d "{\"type\":\"${cfg_type}\",\"content\":{\"drRun\":\"${RUN_ID}\"}}" |
    python3 -c 'import json,sys; print(json.load(sys.stdin).get("configId") or "")'
}

RESULTS_FILE="${ARTIFACT_DIR}/dr-results-${RUN_ID}.tsv"
: > "${RESULTS_FILE}"
record_result() {
  local name="$1" status="$2" rto="$3" rpo="$4" detail="$5"
  printf '%s\t%s\t%s\t%s\t%s\n' "${name}" "${status}" "${rto}" "${rpo}" "${detail}" >> "${RESULTS_FILE}"
  echo "RESULT ${name} status=${status} rto_seconds=${rto} rpo_seconds=${rpo} detail=${detail}"
}

echo "==> 1. 启动本地标准组件栈（开发/测试配置，独立项目与端口）"
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
"${compose[@]}" up -d --build postgres db-roles migrate kafka redis control-db-init control-plane data-plane >/dev/null
wait_http_up "${CONTROL_BASE}/api/v1/health" "控制面"
wait_http_up "${DATA_BASE}/api/v1/health" "数据面"
wait_control_api_up
wait_kafka
wait_redis
echo "PASS 控制面/数据面/PostgreSQL/Kafka/Redis 就绪"

echo "==> 2. 应用进程重启可用性（RTO）"
restart_start="$(now_ms)"
"${compose[@]}" stop control-plane >/dev/null
for ((attempt = 0; attempt < 60; attempt++)); do
  if ! curl -fsS --max-time 1 "${CONTROL_BASE}/api/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
"${compose[@]}" start control-plane >/dev/null
wait_http_up "${CONTROL_BASE}/api/v1/health" "控制面重启后"
wait_control_api_up
restart_end="$(now_ms)"
restart_rto="$(duration_seconds "${restart_start}" "${restart_end}")"
echo "PASS 控制面重启恢复：rto=${restart_rto}s"
record_result "control_plane_restart" "PASS" "${restart_rto}" "0" "control-plane stop/start 至业务 API 可用"

echo "==> 3. PostgreSQL 故障与恢复（RTO）"
"${compose[@]}" stop postgres >/dev/null
wait_control_api_down
pg_resume_start="$(now_ms)"
"${compose[@]}" start postgres >/dev/null
for ((attempt = 0; attempt < 120; attempt++)); do
  if "${compose[@]}" exec -T postgres pg_isready -U tcgp -d tcgp_control >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done
wait_control_api_up
pg_resume_end="$(now_ms)"
pg_resume_rto="$(duration_seconds "${pg_resume_start}" "${pg_resume_end}")"
echo "PASS PostgreSQL 故障恢复：rto=${pg_resume_rto}s"
record_result "postgres_outage_recovery" "PASS" "${pg_resume_rto}" "0" "postgres stop 后控制面业务 API 降级，恢复后重新可用"

echo "==> 4. 逻辑备份与恢复（RPO/RTO）"
pre_type="DRPRE${RUN_ID//-/}"
post_type="DRPOST${RUN_ID//-/}"
pre_id="$(create_config "${pre_type}")"
[[ -n "${pre_id}" ]] || { echo "FAIL 备份前配置创建失败" >&2; exit 1; }
backup_file="${ARTIFACT_DIR}/tcgp_control-${RUN_ID}.dump"
backup_at="$(now_ms)"
"${compose[@]}" exec -T postgres pg_dump -U tcgp -d tcgp_control --format=custom > "${backup_file}"
[[ -s "${backup_file}" ]] || { echo "FAIL 控制面备份为空" >&2; exit 1; }
(cd "${ARTIFACT_DIR}" && sha256sum "$(basename "${backup_file}")" > "tcgp_control-${RUN_ID}.dump.sha256")
database_backup_at="$(now_ms)"
"${compose[@]}" exec -T postgres pg_dump -U tcgp -d tcgp --format=custom > "${ARTIFACT_DIR}/tcgp_data-${RUN_ID}.dump"
[[ -s "${ARTIFACT_DIR}/tcgp_data-${RUN_ID}.dump" ]] || { echo "FAIL 区域数据备份为空" >&2; exit 1; }
sleep 2
post_id="$(create_config "${post_type}")"
[[ -n "${post_id}" ]] || { echo "FAIL 备份后变更配置创建失败" >&2; exit 1; }
mutation_at="$(now_ms)"
"${compose[@]}" stop control-plane >/dev/null
restore_start="$(now_ms)"
# 与生产恢复流程一致：保留 schema 与授权，使用 pg_restore --clean --if-exists 按原 owner 还原对象。
"${compose[@]}" exec -T postgres pg_restore -U tcgp -d tcgp_control --clean --if-exists --exit-on-error < "${backup_file}"
"${compose[@]}" start control-plane >/dev/null
wait_http_up "${CONTROL_BASE}/api/v1/health" "恢复后控制面"
wait_control_api_up
restore_end="$(now_ms)"
restore_rto="$(duration_seconds "${restore_start}" "${restore_end}")"
restore_rpo="$(duration_seconds "${backup_at}" "${mutation_at}")"
pre_total="$(control_curl "/api/v1/configs?type=${pre_type}&page=1&pageSize=10" VIEWER | python3 -c 'import json,sys; print(json.load(sys.stdin)["total"])')"
post_total="$(control_curl "/api/v1/configs?type=${post_type}&page=1&pageSize=10" VIEWER | python3 -c 'import json,sys; print(json.load(sys.stdin)["total"])')"
[[ "${pre_total}" == "1" ]] || { echo "FAIL 恢复后备份时点配置缺失: ${pre_total}" >&2; exit 1; }
[[ "${post_total}" == "0" ]] || { echo "FAIL 恢复后备份后变更仍存在（RPO 边界未生效）: ${post_total}" >&2; exit 1; }
verify_body="$(control_curl "/api/v1/audit:verify" AUDITOR)"
printf '%s\n' "${verify_body}" > "${ARTIFACT_DIR}/verify-${RUN_ID}.json"
python3 - "${verify_body}" <<'PY'
import json
import sys

report = json.loads(sys.argv[1])
if not report.get("valid"):
    raise SystemExit(f"FAIL 恢复后审计链校验失败: {report}")
print("PASS 恢复后审计链校验 valid=true")
PY
echo "PASS 备份-恢复：rpo_boundary=${restore_rpo}s rto=${restore_rto}s（备份后变更按 RPO 边界回退）"
record_result "postgres_backup_restore" "PASS" "${restore_rto}" "${restore_rpo}" "控制面逻辑备份/恢复，备份时点数据保留、备份后变更回退且审计链有效"

echo "==> 5. Kafka 不可用期间事件持久化与恢复"
"${compose[@]}" stop kafka >/dev/null
dr_event_id="dr-kafka-${RUN_ID}"
python3 - "${E2E_SYSLOG_PORT}" "${dr_event_id}" <<'PY'
import socket
import sys
from datetime import datetime, timezone

port, event_id = int(sys.argv[1]), sys.argv[2]
now = datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")
payload = (
    f'<134>1 {now} dr-drill usb 1 ID47 '
    f'[tcgp@32473 event_id="{event_id}" mac="02:00:5e:0d:00:01" '
    f'ip="198.18.0.10" hostname="dr-drill-host" device.type="storage" '
    f'device.authorized="false" event.type="usb.insert"] dr drill event'
)
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
    sock.sendto(payload.encode("utf-8"), ("127.0.0.1", port))
print(f"PASS Kafka 故障期间发送合成事件 event_id={event_id}")
PY
wait_sql_region "Kafka 故障期间事件已持久化到区域库" \
  "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id='${dr_event_id}';" "1"
kafka_recover_start="$(now_ms)"
"${compose[@]}" start kafka >/dev/null
wait_kafka
kafka_recover_end="$(now_ms)"
kafka_rto="$(duration_seconds "${kafka_recover_start}" "${kafka_recover_end}")"
echo "PASS Kafka 恢复：rto=${kafka_rto}s，故障期间事件未丢失"
record_result "kafka_outage_recovery" "PASS" "${kafka_rto}" "0" "Kafka 停止期间事件仍持久化，恢复后 broker 可用"

echo "==> 6. Redis 不可用期间数据面可用性与恢复"
"${compose[@]}" stop redis >/dev/null
wait_http_up "${DATA_BASE}/api/v1/health" "Redis 故障期间数据面健康检查"
curl -fsS --max-time 3 "${DATA_BASE}/api/v1/ingest/stats" >/dev/null
redis_recover_start="$(now_ms)"
"${compose[@]}" start redis >/dev/null
wait_redis
redis_recover_end="$(now_ms)"
redis_rto="$(duration_seconds "${redis_recover_start}" "${redis_recover_end}")"
echo "PASS Redis 故障期间数据面保持健康，恢复 rto=${redis_rto}s"
record_result "redis_outage_recovery" "PASS" "${redis_rto}" "0" "Redis 停止期间数据面健康/统计可用，恢复后 PING PONG"

echo "==> 7. 汇总与门槛校验"
python3 - "${RESULTS_FILE}" "${ARTIFACT_DIR}/dr-summary-${RUN_ID}.json" "${SHA}" "${RUN_ID}" "${RTO_MAX_SECONDS}" "${RPO_MAX_SECONDS}" <<'PY'
import json
import sys
from pathlib import Path

results_path, summary_path, sha, run_id = Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3], sys.argv[4]
rto_max, rpo_max = float(sys.argv[5]), float(sys.argv[6])
scenarios = []
for line in results_path.read_text(encoding="utf-8").splitlines():
    if not line.strip():
        continue
    name, status, rto, rpo, detail = line.split("\t")
    scenarios.append({
        "name": name,
        "status": status,
        "rtoSeconds": float(rto),
        "rpoSeconds": float(rpo),
        "detail": detail,
    })
for item in scenarios:
    if item["status"] != "PASS":
        raise SystemExit(f"FAIL 场景未通过: {item}")
    if item["rtoSeconds"] > rto_max:
        raise SystemExit(f"FAIL {item['name']} RTO {item['rtoSeconds']}s 超过开发态门槛 {rto_max}s")
    if item["rpoSeconds"] > rpo_max:
        raise SystemExit(f"FAIL {item['name']} RPO {item['rpoSeconds']}s 超过开发态门槛 {rpo_max}s")
summary = {
    "runId": run_id,
    "baselineCommit": sha,
    "environment": "local-compose-dev-standard-components",
    "boundary": "开发态本地 Compose + 模拟适配器；不替代目标环境生产多活/HA 与 RTO<=30min/RPO<=5min 目标验收（M6-06）",
    "thresholds": {"rtoSeconds": rto_max, "rpoSeconds": rpo_max},
    "scenarios": scenarios,
}
summary_path.write_text(json.dumps(summary, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
print(f"PASS 灾备演练汇总通过 scenarios={len(scenarios)} summary={summary_path}")
PY

echo "PASS 灾备演练全部通过（基线 ${SHA}，产物 ${ARTIFACT_DIR}，run=${RUN_ID}）"
