#!/usr/bin/env bash
# M3-09 混沌与故障注入演练（开发态）：
# 1) 区域断网/中心不可达：数据面本地采集/检测/排队不丢事件，自治对账进入 OFFLINE，恢复后回到在线并排空处置；
# 2) Kafka 不可用：Outbox 积压、事件/结果不丢失，恢复后积压排空且全部处置生效；
# 3) PostgreSQL 故障与连接恢复（开发态数据库切换替身）：业务容器保持运行，恢复后数据完整且新事件可处理；
# 4) 对象存储（本地 WORM 目录）故障：审计归档/锚定失败进入有界缓冲并告警，恢复后重试成功且归档校验通过。
# 需要 Docker、Python3；使用独立 Compose 项目与端口，默认清理容器与卷。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${CHAOS_M3_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/chaos-m3}"
COMPOSE_PROJECT_NAME="${CHAOS_M3_COMPOSE_PROJECT_NAME:-tcgp-chaos-m3-drill}"
export ROOT_DIR COMPOSE_PROJECT_NAME
export CHAOS_ARTIFACT_DIR="${ARTIFACT_DIR}"
export E2E_CONTROL_PORT="${CHAOS_M3_CONTROL_PORT:-28390}"
export E2E_DATA_PLANE_PORT="${CHAOS_M3_DATA_PLANE_PORT:-28391}"
export E2E_SYSLOG_PORT="${CHAOS_M3_SYSLOG_PORT:-11554}"
export E2E_POSTGRES_PORT="${CHAOS_M3_POSTGRES_PORT:-25452}"

TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
CONTROL_BASE="http://127.0.0.1:${E2E_CONTROL_PORT}"
DATA_BASE="http://127.0.0.1:${E2E_DATA_PLANE_PORT}"
RUN_ID="$(date +%Y%m%d%H%M%S)-$$"
WORM_DIR="${ARTIFACT_DIR}/worm"
AUDIT_STATE_DIR="${ARTIFACT_DIR}/audit-state"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
# 每次演练使用全新 WORM/缓冲目录，避免上一轮不可变锚点对象或待补写任务污染本轮断言。
rm -rf "${WORM_DIR}" "${AUDIT_STATE_DIR}"
mkdir -p "${WORM_DIR}" "${AUDIT_STATE_DIR}"
chmod 777 "${WORM_DIR}" "${AUDIT_STATE_DIR}"
LOG_FILE="${ARTIFACT_DIR}/chaos-${RUN_ID}.log"
exec >> "${LOG_FILE}" 2>&1

command -v docker >/dev/null 2>&1 || { echo "FAIL 缺少 docker" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "FAIL 缺少 python3" >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "FAIL Docker daemon 不可用" >&2; exit 1; }

COMPOSE_FILE="deploy/compose/docker-compose.dev.yml"
COMPOSE_MAINLINE="tests/e2e/docker-compose.mainline.yml"
COMPOSE_RECOVERY="tests/e2e/docker-compose.recovery.yml"
COMPOSE_CHAOS="tests/e2e/docker-compose.chaos.yml"
compose=(docker compose -f "${COMPOSE_FILE}" -f "${COMPOSE_MAINLINE}" -f "${COMPOSE_RECOVERY}" -f "${COMPOSE_CHAOS}")

SHA="$(git rev-parse HEAD)"
CODE_PATHS=(control-plane data-plane algorithm frontend/src frontend/package.json frontend/pnpm-lock.yaml contracts deploy tests/e2e tests/web scripts Makefile)
WORKTREE_DIRTY=0
if [[ -n "$(git status --porcelain -- "${CODE_PATHS[@]}")" ]]; then WORKTREE_DIRTY=1; fi
WORKTREE_HASH="$( { git diff --binary -- "${CODE_PATHS[@]}"; git ls-files --others --exclude-standard -z -- "${CODE_PATHS[@]}" | xargs -0 -r sha256sum; } 2>/dev/null | sha256sum | cut -c1-16 )"
{
  echo "head=${SHA}"
  echo "worktree_dirty=${WORKTREE_DIRTY}"
  echo "worktree_hash=${WORKTREE_HASH}"
  echo "hash_scope=code-paths (${CODE_PATHS[*]})"
  git status --short -- "${CODE_PATHS[@]}"
} > "${ARTIFACT_DIR}/git-info-${RUN_ID}.txt"
echo "==> M3-09 混沌演练基线 SHA=${SHA} worktree_dirty=${WORKTREE_DIRTY} worktree_hash=${WORKTREE_HASH} run=${RUN_ID} ports(control=${E2E_CONTROL_PORT}, data=${E2E_DATA_PLANE_PORT}, syslog=${E2E_SYSLOG_PORT}, postgres=${E2E_POSTGRES_PORT})"

cleanup() {
  local status=$?
  [[ -n "${APPROVER_PID:-}" ]] && kill "${APPROVER_PID}" 2>/dev/null || true
  chmod -R a+rwX "${WORM_DIR}" 2>/dev/null || true
  if [[ "${CHAOS_KEEP_STACK:-0}" != "1" ]]; then
    "${compose[@]}" logs --no-color > "${ARTIFACT_DIR}/compose-${RUN_ID}.log" 2>&1 || true
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  return "${status}"
}
trap cleanup EXIT

psql_region() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -qAt -v ON_ERROR_STOP=1 -c "$1"
}
psql_control() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp_control -qAt -v ON_ERROR_STOP=1 -c "$1"
}
wait_http() {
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
wait_http_down() {
  local url="$1" description="$2"
  for ((attempt = 0; attempt < 60; attempt++)); do
    if ! curl -fsS --max-time 1 "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description} 未按预期不可用: ${url}" >&2
  exit 1
}
wait_kafka() {
  for ((attempt = 0; attempt < 90; attempt++)); do
    if "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh \
        --bootstrap-server localhost:9092 --list >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "FAIL Kafka 未恢复可用" >&2
  exit 1
}
cp_get() {
  local path="$1" roles="${2:-AUDITOR}"
  curl -fsS -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
    -H "X-Roles: ${roles}" -H "X-User-Id: chaos-drill" \
    -H "X-Request-Id: chaos-${RUN_ID}" "${CONTROL_BASE}${path}"
}
assert_audit_valid() {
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
print(f"PASS {description}: audit valid=true control={sources['control-plane']['length']} region={sources['data-plane']['length']}")
PY
}

scenario_count() {
  local keyword="$1" scenario_run="$2"
  case "${keyword}" in
    events)
      psql_region "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id LIKE 'm3-s-${scenario_run}-%';"
      ;;
    results)
      psql_region "SELECT count(*) FROM compliance_result r JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-s-${scenario_run}-%';"
      ;;
    actions)
      psql_region "SELECT count(*) FROM action a JOIN event_record e ON e.tenant_id=a.tenant_id AND e.region_id=a.region_id AND e.device_id_hash=a.device_id_hash WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-s-${scenario_run}-%';"
      ;;
    effective)
      psql_region "SELECT count(*) FROM action a JOIN event_record e ON e.tenant_id=a.tenant_id AND e.region_id=a.region_id AND e.device_id_hash=a.device_id_hash WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-s-${scenario_run}-%' AND a.state='EFFECTIVE';"
      ;;
    pending_outbox)
      psql_region "SELECT count(*) FROM outbox o JOIN compliance_result r ON r.tenant_id=o.tenant_id AND r.region_id=o.region_id AND o.aggregate_id=r.result_id JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-s-${scenario_run}-%' AND o.published_at IS NULL;"
      ;;
    dead_letters)
      psql_region "SELECT count(*) FROM ingest_dead_letter WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';"
      ;;
    *) echo "unknown" >&2; return 1 ;;
  esac
}

wait_count_at_least() {
  local description="$1" keyword="$2" scenario_run="$3" expected="$4" deadline="${5:-120}" value=0
  local start=$SECONDS
  while (( SECONDS - start < deadline )); do
    value="$(scenario_count "${keyword}" "${scenario_run}")"
    if [[ "${value}" -ge "${expected}" ]]; then
      echo "PASS ${description}: ${keyword}=${value} (expected >= ${expected})"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description}: ${keyword}=${value} expected>=${expected}" >&2
  exit 1
}

send_syslog() {
  local scenario_run="$1" count="$2" offset="$3"
  python3 tests/e2e/m3_load.py send-syslog \
    --run-id "${scenario_run}" --tenant "${TENANT_ID}" --region "${REGION_ID}" \
    --devices "${count}" --syslog-devices "${count}" \
    --steady-ms 1000 --burst-ms 0 --burst-multiplier 1 --soak-cycles 1 \
    --device-offset "${offset}" \
    --start-ms "$(( $(date +%s%3N) + 600 ))" \
    --port "${E2E_SYSLOG_PORT}" --artifact-dir "${ARTIFACT_DIR}"
}

autonomy_reconcile() {
  curl -sS --max-time 8 -o "${ARTIFACT_DIR}/autonomy-reconcile-${RUN_ID}.json" -w '%{http_code}' \
    -X POST "${DATA_BASE}/api/v1/autonomy/reconcile" \
    -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
    -H "X-Roles: ADMIN" -H "X-User-Id: chaos-drill" \
    -H "X-Request-Id: chaos-reconcile-${RUN_ID}" || true
}
autonomy_state() {
  curl -fsS "${DATA_BASE}/api/v1/autonomy/status" \
    -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
    -H "X-Roles: ADMIN" -H "X-User-Id: chaos-drill" | python3 -c '
import json, sys
d = json.load(sys.stdin)
print(d.get("state", ""), d.get("cachedVersion", 0), d.get("consecutiveFailures", 0), d.get("inSync", False))
'
}
wait_autonomy_state() {
  local description="$1" expected="$2" deadline=60 state cached failures in_sync
  local start=$SECONDS
  while (( SECONDS - start < deadline )); do
    read -r state cached failures in_sync < <(autonomy_state || echo "ERR 0 0 False")
    if [[ "${expected}" == "OFFLINE" && "${state}" == "OFFLINE" ]]; then
      echo "PASS ${description}: state=${state} cachedVersion=${cached} consecutiveFailures=${failures}"
      return 0
    fi
    if [[ "${expected}" == "ONLINE" && "${state}" != "OFFLINE" && "${failures}" == "0" && "${cached}" -ge 1 ]]; then
      echo "PASS ${description}: state=${state} cachedVersion=${cached} failures=${failures} inSync=${in_sync}"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description}: state=${state} cachedVersion=${cached} failures=${failures} expected=${expected}" >&2
  exit 1
}

publish_rule() {
  python3 - "${CONTROL_BASE}" "${ROOT_DIR}/tests/e2e/rules/R-DEMO-001.json" "${TENANT_ID}" "${REGION_ID}" "${RUN_ID}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

base, rule_path, tenant, region, run_id = sys.argv[1:6]
rule = json.load(open(rule_path, encoding="utf-8"))
samples = [
    {"name": "命中", "event": {"device": {"type": "storage", "authorized": False}, "event": {"type": "usb.insert"}},
     "history": [], "expected": {"verdict": "FAIL", "risk": "HIGH", "action": "BLOCK"}},
    {"name": "不命中", "event": {"device": {"type": "storage", "authorized": True}, "event": {"type": "usb.insert"}},
     "history": [], "expected": {"verdict": "PASS", "risk": "HIGH", "action": "NONE"}},
    {"name": "边界", "event": {"device": {"type": "storage"}, "event": {"type": "usb.insert"}},
     "history": [], "expected": {"verdict": "UNKNOWN", "risk": "HIGH", "action": "NONE"}},
]
request = urllib.request.Request(
    base + "/api/v1/rules:release",
    data=json.dumps({"rule": rule, "samples": samples, "approvalId": "AP-CHAOS-M3"}).encode("utf-8"),
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "chaos-drill",
        "X-Request-Id": "chaos-rule-" + run_id,
        "Idempotency-Key": "chaos-rule-release-" + run_id,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 规则发布失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if body.get("ruleId") != "R-DEMO-001" or body.get("status") not in ("DISTRIBUTING", "ACTIVE"):
    raise SystemExit(f"FAIL 规则发布响应异常: {body}")
print(f"PASS 规则发布 R-DEMO-001 status={body.get('status')} version={body.get('desiredVersion')}")
PY
}

start_approver() {
  local log="$1"
  rm -f "${ARTIFACT_DIR}/.approver-stop"
  python3 - "${CONTROL_BASE}" "${TENANT_ID}" "${REGION_ID}" "${RUN_ID}" "${ARTIFACT_DIR}/.approver-stop" <<'PY' > "${log}" 2>&1 &
import concurrent.futures
import json
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

base, tenant, region, run_id, stop_file = sys.argv[1:6]
stop = Path(stop_file)
headers = {"X-Tenant-Id": tenant, "X-Region-Id": region, "X-Roles": "ADMIN", "X-User-Id": "chaos-approver"}


def fetch_pending():
    url = base + "/api/v1/actions?" + urllib.parse.urlencode({"state": "CREATED", "page": 1, "pageSize": 200})
    request = urllib.request.Request(url, headers=dict(headers))
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
    return [item["actionId"] for item in body.get("items", []) if item.get("approvalState") == "PENDING"]


def approve(action_id):
    payload = {"approved": True, "note": "混沌演练审批", "changeTicket": "CHG-CHAOS-" + run_id}
    request = urllib.request.Request(
        base + "/api/v1/actions/" + action_id + ":approve",
        data=json.dumps(payload).encode("utf-8"),
        method="POST",
        headers={**headers, "Content-Type": "application/json",
                 "X-Request-Id": "chaos-approve-" + action_id,
                 "Idempotency-Key": ("chaos-approve-" + run_id + "-" + action_id)[:128]},
    )
    with urllib.request.urlopen(request, timeout=10) as response:
        response.read()


pool = concurrent.futures.ThreadPoolExecutor(max_workers=16)
inflight = {}
fetch_errors = 0
try:
    while not stop.exists():
        try:
            pending = fetch_pending()
            fetch_errors = 0
        except Exception as error:  # noqa: BLE001
            fetch_errors += 1
            print(f"审批轮询失败 count={fetch_errors} error={error}", file=sys.stderr, flush=True)
            time.sleep(0.2)
            continue
        for action_id in pending:
            if action_id not in inflight:
                inflight[action_id] = pool.submit(approve, action_id)
        for action_id in [key for key, future in inflight.items() if future.done()]:
            future = inflight.pop(action_id)
            try:
                future.result()
            except Exception as error:  # noqa: BLE001
                print(f"审批失败 action={action_id} error={error}", file=sys.stderr, flush=True)
        time.sleep(0.05)
finally:
    pool.shutdown(wait=True, cancel_futures=True)
PY
  APPROVER_PID=$!
}
stop_approver() {
  touch "${ARTIFACT_DIR}/.approver-stop" 2>/dev/null || true
  if [[ -n "${APPROVER_PID:-}" ]]; then
    wait "${APPROVER_PID}" 2>/dev/null || true
    APPROVER_PID=""
  fi
}

echo "==> 0. 启动真实主链（控制面持久库、区域真实 Kafka/PostgreSQL、自治对账 3s、WORM 绑定目录）"
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
"${compose[@]}" up -d --build postgres kafka control-db-init control-plane >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面"
publish_rule
TOPIC_READY=0
for ((attempt = 0; attempt < 60; attempt++)); do
  if "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh \
      --bootstrap-server localhost:9092 --create --if-not-exists \
      --topic detected.results --partitions 3 --replication-factor 1 >/dev/null 2>&1; then
    TOPIC_READY=1
    break
  fi
  sleep 1
done
[[ "${TOPIC_READY}" == "1" ]] || { echo "FAIL Kafka topic 创建失败" >&2; exit 1; }
"${compose[@]}" up -d --build data-plane pull-fixture >/dev/null
wait_http "${DATA_BASE}/api/v1/health" "数据面"
CONSUMER_READY=0
for ((attempt = 0; attempt < 60; attempt++)); do
  if "${compose[@]}" logs --no-color kafka 2>/dev/null | grep -q "Stabilized group data-plane-mainline-e2e"; then
    CONSUMER_READY=1
    break
  fi
  sleep 1
done
[[ "${CONSUMER_READY}" == "1" ]] || { echo "FAIL Kafka 消费组未在 60s 内就绪" >&2; exit 1; }
autonomy_reconcile >/dev/null
wait_autonomy_state "初始对账缓存期望状态" "ONLINE"
echo "PASS 主链、Kafka 消费组与自治缓存就绪"

echo "==> 1. 区域断网/中心不可达：离线继续采集检测、自治 OFFLINE、恢复后在线排空"
A_ID="chaos-a-${RUN_ID}"
"${compose[@]}" stop control-plane >/dev/null
wait_http_down "${CONTROL_BASE}/api/v1/health" "控制面"
autonomy_reconcile >/dev/null
wait_autonomy_state "区域断网自治状态" "OFFLINE"
wait_http "${DATA_BASE}/api/v1/health" "区域断网后的数据面"
send_syslog "${A_ID}" 8 1000
wait_count_at_least "断网期间事件本地落库" events "${A_ID}" 8 60
wait_count_at_least "断网期间检测继续执行" results "${A_ID}" 8 60
wait_count_at_least "断网期间处置命令排队待审批" actions "${A_ID}" 8 60
DEAD="$(scenario_count dead_letters "${A_ID}")"
[[ "${DEAD}" == "0" ]] || { echo "FAIL 断网期间出现死信: ${DEAD}" >&2; exit 1; }
echo "PASS 断网期间无事件丢失且无死信（events/results/actions=8）"
"${compose[@]}" start control-plane >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面恢复"
autonomy_reconcile >/dev/null
wait_autonomy_state "控制面恢复后自治状态" "ONLINE"
start_approver "${ARTIFACT_DIR}/approver-a-${RUN_ID}.log"
wait_count_at_least "恢复后补审批并全部生效" effective "${A_ID}" 8 120
stop_approver
assert_audit_valid "区域断网恢复后双链校验"

echo "==> 2. Kafka 不可用：Outbox 积压、无数据丢失、恢复后积压排空并生效"
B_ID="chaos-b-${RUN_ID}"
start_approver "${ARTIFACT_DIR}/approver-b-${RUN_ID}.log"
"${compose[@]}" stop kafka >/dev/null
send_syslog "${B_ID}" 6 2000
wait_count_at_least "Kafka 不可用期间事件落库" events "${B_ID}" 6 60
wait_count_at_least "Kafka 不可用期间检测继续执行" results "${B_ID}" 6 60
wait_count_at_least "Kafka 不可用期间 Outbox 积压" pending_outbox "${B_ID}" 6 60
echo "PASS Kafka 不可用期间 Outbox 积压且事件/结果未丢失"
"${compose[@]}" start kafka >/dev/null
wait_kafka
for ((attempt = 0; attempt < 120; attempt++)); do
  PENDING="$(scenario_count pending_outbox "${B_ID}")"
  [[ "${PENDING}" == "0" ]] && break
  sleep 1
done
[[ "${PENDING}" == "0" ]] || { echo "FAIL Kafka 恢复后 Outbox 未排空 pending=${PENDING}" >&2; exit 1; }
wait_count_at_least "Kafka 恢复后处置全部生效" effective "${B_ID}" 6 120
stop_approver
assert_audit_valid "Kafka 恢复后双链校验"

echo "==> 3. PostgreSQL 故障与连接恢复（开发态数据库切换替身）"
BEFORE_EVENTS="$(psql_region "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';")"
BEFORE_RESULTS="$(psql_region "SELECT count(*) FROM compliance_result WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';")"
"${compose[@]}" stop postgres >/dev/null
sleep 2
for container in control-plane data-plane; do
  running="$("${compose[@]}" ps -q "${container}" | xargs -r docker inspect -f '{{.State.Running}}')"
  [[ "${running}" == "true" ]] || { echo "FAIL 数据库故障期间 ${container} 未保持运行: ${running}" >&2; exit 1; }
done
DEGRADED_CODE="$(curl -sS --max-time 3 -o /dev/null -w '%{http_code}' \
  -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" -H "X-Roles: ADMIN" -H "X-User-Id: chaos-drill" \
  "${CONTROL_BASE}/api/v1/rules:releases" 2>/dev/null || true)"
[[ -n "${DEGRADED_CODE}" ]] || DEGRADED_CODE="000"
if [[ "${DEGRADED_CODE}" == "200" ]]; then
  echo "FAIL 数据库故障期间控制面仍返回 200（预期降级错误）" >&2
  exit 1
fi
echo "PASS 数据库故障期间业务容器保持运行且控制面降级为 ${DEGRADED_CODE}"
"${compose[@]}" start postgres >/dev/null
for ((attempt = 0; attempt < 60; attempt++)); do
  if "${compose[@]}" exec -T postgres pg_isready -U tcgp -d tcgp >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
wait_http "${CONTROL_BASE}/api/v1/health" "PostgreSQL 恢复后控制面" 120
wait_http "${DATA_BASE}/api/v1/health" "PostgreSQL 恢复后数据面"
for ((attempt = 0; attempt < 120; attempt++)); do
  BODY="$(cp_get "/api/v1/audit:region-anchors" ADMIN 2>/dev/null || true)"
  if [[ -n "${BODY}" ]] && python3 -c 'import json,sys; sys.exit(0 if "valid" in json.loads(sys.argv[1]) else 1)' "${BODY}" 2>/dev/null; then
    echo "PASS PostgreSQL 恢复后控制面数据库读写恢复（锚点状态可读）"
    break
  fi
  if [[ "${attempt}" == "119" ]]; then
    echo "FAIL PostgreSQL 恢复后控制面数据库未在 60s 内恢复" >&2
    exit 1
  fi
  sleep 0.5
done
AFTER_EVENTS="$(psql_region "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';")"
AFTER_RESULTS="$(psql_region "SELECT count(*) FROM compliance_result WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}';")"
[[ "${AFTER_EVENTS}" == "${BEFORE_EVENTS}" && "${AFTER_RESULTS}" == "${BEFORE_RESULTS}" ]] || {
  echo "FAIL 数据库恢复后既有数据变化: events ${BEFORE_EVENTS}->${AFTER_EVENTS} results ${BEFORE_RESULTS}->${AFTER_RESULTS}" >&2
  exit 1
}
echo "PASS PostgreSQL 恢复后连接可用且既有事件/结果完整: events=${AFTER_EVENTS} results=${AFTER_RESULTS}"
C_ID="chaos-c-${RUN_ID}"
start_approver "${ARTIFACT_DIR}/approver-c-${RUN_ID}.log"
send_syslog "${C_ID}" 4 3000
wait_count_at_least "数据库恢复后新事件处理" effective "${C_ID}" 4 120
stop_approver
assert_audit_valid "PostgreSQL 恢复后双链校验"

echo "==> 4. 对象存储（本地 WORM 目录）故障：归档/锚定失败缓冲告警，恢复后重试成功"
chmod -R a-w "${WORM_DIR}"
chmod 555 "${WORM_DIR}"
RUN_CODE="$(curl -sS --max-time 30 -o "${ARTIFACT_DIR}/archive-run-failed-${RUN_ID}.json" -w '%{http_code}' \
  -X POST "${CONTROL_BASE}/api/v1/audit:archives:run" \
  -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
  -H "X-Roles: ADMIN" -H "X-User-Id: chaos-drill" \
  -H "X-Request-Id: chaos-archive-fail-${RUN_ID}" \
  -H "Idempotency-Key: chaos-archive-fail-${RUN_ID}")"
[[ "${RUN_CODE}" != "200" ]] || {
  echo "FAIL WORM 目录不可写时审计归档运行仍返回 200" >&2
  cat "${ARTIFACT_DIR}/archive-run-failed-${RUN_ID}.json" >&2
  exit 1
}
PENDING_FILE="${AUDIT_STATE_DIR}/pending.json"
[[ -f "${PENDING_FILE}" ]] || { echo "FAIL 审计归档失败未写入有界缓冲 pending.json" >&2; exit 1; }
python3 - "${PENDING_FILE}" <<'PY'
import json
import sys

payload = json.load(open(sys.argv[1], encoding="utf-8"))
items = payload if isinstance(payload, list) else payload.get("items", payload.get("tasks", []))
if not items:
    raise SystemExit(f"FAIL 审计归档失败缓冲为空: {payload}")
print(f"PASS 审计归档失败进入有界缓冲 pending={len(items)}")
PY
for ((attempt = 0; attempt < 40; attempt++)); do
  if cp_get "/api/v1/alerts?source=AUDIT&level=CRITICAL&page=1&pageSize=20" AUDITOR | grep -q "AUDIT_ARCHIVE_FAILED"; then
    break
  fi
  sleep 0.5
done
cp_get "/api/v1/alerts?source=AUDIT&level=CRITICAL&page=1&pageSize=20" AUDITOR | grep -q "AUDIT_ARCHIVE_FAILED" || {
  echo "FAIL 审计归档失败未触发 AUDIT_ARCHIVE_FAILED 告警" >&2
  exit 1
}
echo "PASS 审计归档失败触发 AUDIT_ARCHIVE_FAILED 告警"
chmod 777 "${WORM_DIR}"
chmod -R a+rwX "${WORM_DIR}"
RETRY_CODE="$(curl -sS --max-time 30 -o "${ARTIFACT_DIR}/archive-run-recovered-${RUN_ID}.json" -w '%{http_code}' \
  -X POST "${CONTROL_BASE}/api/v1/audit:archives:run" \
  -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" \
  -H "X-Roles: ADMIN" -H "X-User-Id: chaos-drill" \
  -H "X-Request-Id: chaos-archive-recover-${RUN_ID}" \
  -H "Idempotency-Key: chaos-archive-recover-${RUN_ID}")"
[[ "${RETRY_CODE}" == "200" ]] || {
  echo "FAIL 恢复 WORM 目录后审计归档重试失败 HTTP ${RETRY_CODE}" >&2
  cat "${ARTIFACT_DIR}/archive-run-recovered-${RUN_ID}.json" >&2
  exit 1
}
python3 - "${ARTIFACT_DIR}/archive-run-recovered-${RUN_ID}.json" <<'PY'
import json
import sys

payload = json.load(open(sys.argv[1], encoding="utf-8"))
if payload.get("pending", 0) != 0:
    raise SystemExit(f"FAIL 审计归档恢复后缓冲未清空: {payload}")
print(f"PASS 审计归档恢复重试成功且缓冲清空 archived={len(payload.get('archived', []))} anchor_date={payload.get('anchor', {}).get('anchorDate')}")
PY
VERIFY_BODY="$(cp_get "/api/v1/audit:archives:verify" ADMIN)"
echo "${VERIFY_BODY}" > "${ARTIFACT_DIR}/archive-verify-${RUN_ID}.json"
python3 - "${VERIFY_BODY}" <<'PY'
import json
import sys

payload = json.loads(sys.argv[1])
if not payload.get("valid"):
    raise SystemExit(f"FAIL 审计归档恢复后校验未通过: {payload}")
print(f"PASS 审计归档校验通过 checks={payload.get('checks', 'n/a')}")
PY
assert_audit_valid "对象存储恢复后双链校验"

python3 - "${ARTIFACT_DIR}/chaos-summary-${RUN_ID}.json" "${SHA}" "${RUN_ID}" "${WORKTREE_DIRTY}" "${WORKTREE_HASH}" <<'PY'
import json
import sys

path, sha, run_id, dirty, worktree_hash = sys.argv[1:6]
payload = {
    "baselineSha": sha,
    "worktreeDirty": dirty == "1",
    "worktreeHash": worktree_hash,
    "runId": run_id,
    "environment": "dev-compose 本地混沌（控制面真实 DB + 主链堆栈；开发态替代：停止控制面替代区域断网、重启 PostgreSQL 替代主备切换、本地 WORM 目录替代对象存储）",
    "scenarios": [
        {"name": "region-network-outage", "result": "PASS",
         "evidence": "数据面本地采集/检测不丢事件且自治对账 OFFLINE，恢复后回到在线并排空审批生效、双链校验通过"},
        {"name": "kafka-unavailable", "result": "PASS",
         "evidence": "Outbox 积压且事件/结果不丢失，Kafka 恢复后积压排空并全部生效、双链校验通过"},
        {"name": "postgresql-failover", "result": "PASS",
         "evidence": "数据库不可用期间业务容器保持运行且控制面降级，恢复后连接可用、控制面数据库读写恢复、既有数据完整、新事件可处理、双链校验通过"},
        {"name": "object-storage-worm-failure", "result": "PASS",
         "evidence": "WORM 不可写时归档失败返回非 200、写入有界缓冲并触发 AUDIT_ARCHIVE_FAILED 告警，恢复后重试成功、缓冲清空、归档与双链校验通过"},
    ],
    "passed": True,
}
with open(path, "w", encoding="utf-8") as handle:
    json.dump(payload, handle, ensure_ascii=False, indent=2)
print(f"PASS 写入混沌演练摘要 {path}")
PY

echo "PASS M3-09 混沌演练通过（基线 ${SHA}，run=${RUN_ID}）"
echo "CHAOS_ARTIFACTS=${ARTIFACT_DIR}"
echo "CHAOS_SHA=${SHA}"
