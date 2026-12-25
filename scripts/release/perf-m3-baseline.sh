#!/usr/bin/env bash
# M3-09 合成负载性能基线：10,000 终端稳态 + 3 倍突发 + 可配置长稳周期（Syslog UDP + HTTP Pull）。
# 开发态短时本地基线；完整 24h/目标环境演练在 M3-10 收尾专项执行。
# 需要 Docker、Go、Python3；使用独立 Compose 项目与端口，默认清理容器与卷。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${M3_PERF_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/perf-m3}"
COMPOSE_PROJECT_NAME="${M3_PERF_COMPOSE_PROJECT_NAME:-tcgp-m3-perf-baseline}"
export ROOT_DIR COMPOSE_PROJECT_NAME
export PERF_ARTIFACT_DIR="${ARTIFACT_DIR}"
export M3_PERF_ARTIFACT_DIR="${ARTIFACT_DIR}"
export E2E_CONTROL_PORT="${M3_PERF_CONTROL_PORT:-28380}"
export E2E_DATA_PLANE_PORT="${M3_PERF_DATA_PLANE_PORT:-28381}"
export E2E_SYSLOG_PORT="${M3_PERF_SYSLOG_PORT:-11544}"

DEVICES="${M3_DEVICES:-10000}"
SYSLOG_DEVICES="${M3_SYSLOG_DEVICES:-$((DEVICES / 2))}"
HTTP_DEVICES=$((DEVICES - SYSLOG_DEVICES))
STEADY_MS="${M3_STEADY_MS:-600000}"
BURST_MS="${M3_BURST_MS:-60000}"
BURST_MULTIPLIER="${M3_BURST_MULTIPLIER:-3}"
SOAK_CYCLES="${M3_SOAK_CYCLES:-1}"
RATE_EPS="${M3_RATE_EPS:-0}"
TIMEOUT_SECONDS="${M3_TIMEOUT_SECONDS:-1800}"
ENFORCE="${M3_ENFORCE:-1}"
COUNT_STEP_SECONDS="${M3_STATS_INTERVAL_SECONDS:-0.5}"

TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
CONTROL_BASE="http://127.0.0.1:${E2E_CONTROL_PORT}"
DATA_BASE="http://127.0.0.1:${E2E_DATA_PLANE_PORT}"
RUN_ID="$(date +%Y%m%d%H%M%S)-$$"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"

command -v docker >/dev/null 2>&1 || { echo "FAIL 缺少 docker" >&2; exit 1; }
command -v python3 >/dev/null 2>&1 || { echo "FAIL 缺少 python3" >&2; exit 1; }
docker info >/dev/null 2>&1 || { echo "FAIL Docker daemon 不可用" >&2; exit 1; }
[[ "${DEVICES}" -ge 2 && "${SYSLOG_DEVICES}" -ge 1 && "${HTTP_DEVICES}" -ge 1 ]] || {
  echo "FAIL 设备分配非法: devices=${DEVICES} syslog=${SYSLOG_DEVICES} http=${HTTP_DEVICES}" >&2
  exit 1
}
[[ "${STEADY_MS}" -ge 1000 && "${BURST_MS}" -ge 0 && "${BURST_MULTIPLIER}" -ge 1 && "${SOAK_CYCLES}" -ge 1 ]] || {
  echo "FAIL 阶段参数非法: steady=${STEADY_MS} burst=${BURST_MS} multiplier=${BURST_MULTIPLIER} soak=${SOAK_CYCLES}" >&2
  exit 1
}
[[ "${RATE_EPS}" =~ ^[0-9]+([.][0-9]+)?$ ]] || {
  echo "FAIL M3_RATE_EPS 必须为非负数字: ${RATE_EPS}" >&2
  exit 1
}
RATE_NOTE=""
if [[ "${RATE_EPS}" != "0" ]]; then
  RATE_NOTE="; rate_eps=${RATE_EPS}"
fi

COMPOSE_FILE="deploy/compose/docker-compose.dev.yml"
COMPOSE_MAINLINE="tests/e2e/docker-compose.mainline.yml"
COMPOSE_PERF="tests/e2e/docker-compose.perf.yml"
COMPOSE_M3_PERF="tests/e2e/docker-compose.m3-perf.yml"
compose=(docker compose -f "${COMPOSE_FILE}" -f "${COMPOSE_MAINLINE}" -f "${COMPOSE_PERF}" -f "${COMPOSE_M3_PERF}")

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
} > "${ARTIFACT_DIR}/git-info.txt"
echo "==> M3/M4 合成负载基线 SHA=${SHA} worktree_dirty=${WORKTREE_DIRTY} worktree_hash=${WORKTREE_HASH} devices=${DEVICES} (syslog=${SYSLOG_DEVICES}, http=${HTTP_DEVICES}) steady_ms=${STEADY_MS} burst_ms=${BURST_MS} burst_multiplier=${BURST_MULTIPLIER} soak_cycles=${SOAK_CYCLES} rate_eps=${RATE_EPS}"

cleanup() {
  local status=$?
  [[ -n "${RESOURCE_PID:-}" ]] && kill "${RESOURCE_PID}" 2>/dev/null || true
  [[ -n "${SENDER_PID:-}" ]] && kill "${SENDER_PID}" 2>/dev/null || true
  [[ -n "${APPROVER_PID:-}" ]] && kill "${APPROVER_PID}" 2>/dev/null || true
  if [[ "${PERF_KEEP_STACK:-0}" != "1" ]]; then
    "${compose[@]}" logs --no-color > "${ARTIFACT_DIR}/compose-${RUN_ID}.log" 2>&1 || true
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  return "${status}"
}
trap cleanup EXIT

psql_region() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -qAt -v ON_ERROR_STOP=1 -c "$1"
}
wait_http() {
  local url="$1" description="$2"
  for ((attempt = 0; attempt < 180; attempt++)); do
    if curl -fsS --max-time 2 "${url}" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description} 健康检查超时: ${url}" >&2
  exit 1
}

python3 - "${ARTIFACT_DIR}/run-params.json" "${RUN_ID}" "${SHA}" "${DEVICES}" "${SYSLOG_DEVICES}" "${HTTP_DEVICES}" \
  "${STEADY_MS}" "${BURST_MS}" "${BURST_MULTIPLIER}" "${SOAK_CYCLES}" "${TENANT_ID}" "${REGION_ID}" "${RATE_EPS}" <<'PY'
import json
import sys

(path, run_id, sha, devices, syslog_devices, http_devices, steady_ms,
 burst_ms, burst_multiplier, soak_cycles, tenant, region, rate_eps) = sys.argv[1:14]
payload = {
    "runId": run_id,
    "baselineSha": sha,
    "devices": int(devices),
    "syslogDevices": int(syslog_devices),
    "httpPullDevices": int(http_devices),
    "steadyMs": int(steady_ms),
    "burstMs": int(burst_ms),
    "burstMultiplier": int(burst_multiplier),
    "soakCycles": int(soak_cycles),
    "rateEps": float(rate_eps) if float(rate_eps) > 0 else None,
    "tenantId": tenant,
    "regionId": region,
    "loadModel": "M4/M3: all synthetic terminals emit 1 steady event across steadyMs unless rateEps override; burst emits burstMultiplier x steady rate for burstMs; optional soak cycles repeat steady",
}
with open(path, "w", encoding="utf-8") as handle:
    json.dump(payload, handle, ensure_ascii=False, indent=2)
PY
{
  echo "date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  echo "kernel=$(uname -a)"
  echo "cpus=$(nproc)"
  free -h 2>/dev/null || true
  docker version 2>/dev/null || true
  python3 --version 2>&1
  go version 2>&1 || true
} > "${ARTIFACT_DIR}/environment.txt"

echo "==> 1. 启动控制面并发布真实规则"
"${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
rm -f "${ARTIFACT_DIR}"/perf-events.csv "${ARTIFACT_DIR}"/timeseries.csv "${ARTIFACT_DIR}"/resources.csv \
  "${ARTIFACT_DIR}"/api-latency.csv "${ARTIFACT_DIR}"/db-summary.json "${ARTIFACT_DIR}"/perf-summary.json \
  "${ARTIFACT_DIR}"/perf-report.md "${ARTIFACT_DIR}"/http-inventory.csv "${ARTIFACT_DIR}"/syslog-send-times.csv \
  "${ARTIFACT_DIR}"/m3-schedule.csv "${ARTIFACT_DIR}"/m3-phases.json
printf '[]' > "${ARTIFACT_DIR}/http-records.json"
"${compose[@]}" up -d --build postgres kafka control-plane >/dev/null
wait_http "${CONTROL_BASE}/api/v1/health" "控制面"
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
    data=json.dumps({"rule": rule, "samples": samples, "approvalId": "AP-PERF-BASELINE"}).encode("utf-8"),
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "perf-baseline",
        "X-Request-Id": "perf-rule-" + run_id,
        "Idempotency-Key": "perf-rule-release-" + run_id,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 规则发布失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if body.get("ruleId") != "R-DEMO-001" or body.get("status") not in ("DISTRIBUTING", "ACTIVE"):
    raise SystemExit(f"FAIL 规则发布响应异常: {body}")
print(f"PASS 真实规则发布 R-DEMO-001 status={body.get('status')} desiredVersion={body.get('desiredVersion')}")
PY

echo "==> 2. 启动真实 Syslog/HTTP Pull 数据面（空记录启动，随后按计划窗口释放负载）"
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
[[ "${TOPIC_READY}" == "1" ]] || { echo "FAIL Kafka topic detected.results 创建失败" >&2; exit 1; }
"${compose[@]}" up -d --build data-plane pull-fixture >/dev/null
wait_http "${DATA_BASE}/api/v1/health" "数据面"
"${compose[@]}" images > "${ARTIFACT_DIR}/images.txt" 2>&1 || true
CONSUMER_READY=0
for ((attempt = 0; attempt < 60; attempt++)); do
  if "${compose[@]}" logs --no-color kafka 2>/dev/null | grep -q "Stabilized group data-plane-mainline-e2e"; then
    CONSUMER_READY=1
    break
  fi
  sleep 1
done
[[ "${CONSUMER_READY}" == "1" ]] || { echo "FAIL Kafka 消费组未在 60s 内就绪" >&2; exit 1; }
echo "PASS Kafka 消费组就绪（含冷启动 __consumer_offsets 初始化）"

APPROVER_STOP="${ARTIFACT_DIR}/.approver-stop"
APPROVER_LOG="${ARTIFACT_DIR}/approver.log"
start_approver() {
  rm -f "${APPROVER_STOP}"
  python3 - "${CONTROL_BASE}" "${TENANT_ID}" "${REGION_ID}" "${RUN_ID}" "${APPROVER_STOP}" <<'PY' > "${APPROVER_LOG}" 2>&1 &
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
headers = {
    "X-Tenant-Id": tenant,
    "X-Region-Id": region,
    "X-Roles": "ADMIN",
    "X-User-Id": "perf-approver",
}


def fetch_pending():
    url = base + "/api/v1/actions?" + urllib.parse.urlencode(
        {"state": "CREATED", "page": 1, "pageSize": 200})
    request = urllib.request.Request(url, headers=dict(headers))
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
    return [
        item["actionId"]
        for item in body.get("items", [])
        if item.get("approvalState") == "PENDING"
    ]


def approve(action_id):
    payload = {
        "approved": True,
        "note": "性能基线合成负载审批",
        "changeTicket": "CHG-PERF-" + run_id,
    }
    request = urllib.request.Request(
        base + "/api/v1/actions/" + action_id + ":approve",
        data=json.dumps(payload).encode("utf-8"),
        method="POST",
        headers={
            **headers,
            "Content-Type": "application/json",
            "X-Request-Id": "perf-approve-" + action_id,
            "Idempotency-Key": ("perf-approve-" + run_id + "-" + action_id)[:128],
        },
    )
    with urllib.request.urlopen(request, timeout=10) as response:
        response.read()
        if response.status != 200:
            raise RuntimeError(f"HTTP {response.status}")


pool = concurrent.futures.ThreadPoolExecutor(max_workers=24)
inflight = {}
failures = {}
fetch_errors = 0
try:
    while not stop.exists():
        try:
            pending = fetch_pending()
            fetch_errors = 0
        except Exception as error:  # noqa: BLE001
            fetch_errors += 1
            print(f"审批待办轮询失败 count={fetch_errors} error={error}",
                  file=sys.stderr, flush=True)
            if fetch_errors >= 20:
                raise SystemExit(f"FAIL 性能基线审批轮询连续失败: {error}")
            time.sleep(0.2)
            continue
        for action_id in pending:
            if action_id in inflight:
                continue
            inflight[action_id] = pool.submit(approve, action_id)
        for action_id in [key for key, future in inflight.items() if future.done()]:
            future = inflight.pop(action_id)
            try:
                future.result()
            except Exception as error:  # noqa: BLE001
                failures[action_id] = failures.get(action_id, 0) + 1
                print(f"审批失败 action={action_id} attempt={failures[action_id]} error={error}",
                      file=sys.stderr, flush=True)
                if failures[action_id] >= 3:
                    raise SystemExit(f"FAIL 性能基线审批连续失败 action={action_id}: {error}")
        time.sleep(0.05)
finally:
    pool.shutdown(wait=True, cancel_futures=True)
PY
  APPROVER_PID=$!
}

START_MS=$(( $(date +%s%3N) + 1500 ))
python3 tests/e2e/m3_load.py write-http \
  --run-id "${RUN_ID}" --tenant "${TENANT_ID}" --region "${REGION_ID}" \
  --devices "${DEVICES}" --syslog-devices "${SYSLOG_DEVICES}" \
  --steady-ms "${STEADY_MS}" --burst-ms "${BURST_MS}" \
  --burst-multiplier "${BURST_MULTIPLIER}" --soak-cycles "${SOAK_CYCLES}" \
  --rate-eps "${RATE_EPS}" \
  --start-ms "${START_MS}" --artifact-dir "${ARTIFACT_DIR}" --output "${ARTIFACT_DIR}/http-records.json"
EXPECTED_EVENTS="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["expectedEvents"])' "${ARTIFACT_DIR}/m3-phases.json")"
EXPECTED_ACTIONS="${DEVICES}"
BURST_END_MS="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["burstEndMs"])' "${ARTIFACT_DIR}/m3-phases.json")"
echo "M3 计划事件总数=${EXPECTED_EVENTS} burst_end_ms=${BURST_END_MS}"
SENDER_RC_FILE="${ARTIFACT_DIR}/syslog-sender.rc"
rm -f "${SENDER_RC_FILE}"
(
  python3 tests/e2e/m3_load.py send-syslog \
    --run-id "${RUN_ID}" --tenant "${TENANT_ID}" --region "${REGION_ID}" \
    --devices "${DEVICES}" --syslog-devices "${SYSLOG_DEVICES}" \
    --steady-ms "${STEADY_MS}" --burst-ms "${BURST_MS}" \
    --burst-multiplier "${BURST_MULTIPLIER}" --soak-cycles "${SOAK_CYCLES}" \
    --rate-eps "${RATE_EPS}" \
    --start-ms "${START_MS}" \
    --port "${E2E_SYSLOG_PORT}" --artifact-dir "${ARTIFACT_DIR}" \
    > "${ARTIFACT_DIR}/syslog-sender.log" 2>&1
  echo $? > "${SENDER_RC_FILE}"
) &
SENDER_PID=$!
start_approver

echo "==> 3. 持续采样 Outbox 积压、资源与完成状态（截止 ${TIMEOUT_SECONDS}s）"
printf 'timestamp_ms,events,results,actions_effective,audit,outbox_pending,outbox_max_age_ms\n' > "${ARTIFACT_DIR}/timeseries.csv"
printf 'timestamp_ms,container,cpu_percent,mem_usage,mem_percent\n' > "${ARTIFACT_DIR}/resources.csv"
CONTAINERS="$("${compose[@]}" ps --format '{{.Name}}' | paste -sd' ' -)"
RESOURCE_STOP="${ARTIFACT_DIR}/.resource-stop"
rm -f "${RESOURCE_STOP}"
(
  while [[ ! -f "${RESOURCE_STOP}" ]]; do
    SAMPLE_MS="$(date +%s%3N)"
    # shellcheck disable=SC2086
    docker stats --no-stream --format '{{.Name}}|{{.CPUPerc}}|{{.MemUsage}}|{{.MemPerc}}' ${CONTAINERS} 2>/dev/null \
      | while IFS='|' read -r name cpu mem_usage mem_percent; do
          echo "${SAMPLE_MS},${name},${cpu%\%},${mem_usage},${mem_percent%\%}" >> "${ARTIFACT_DIR}/resources.csv"
        done
    sleep 2
  done
) &
RESOURCE_PID=$!
SENDER_DONE=0
SENDER_RC=0
DEADLINE=$(( $(date +%s) + TIMEOUT_SECONDS ))
while true; do
  if [[ "${SENDER_DONE}" == "0" && -f "${SENDER_RC_FILE}" ]]; then
    SENDER_RC="$(cat "${SENDER_RC_FILE}")"
    wait "${SENDER_PID}" || true
    SENDER_DONE=1
  fi
  if [[ -n "${APPROVER_PID:-}" ]] && ! kill -0 "${APPROVER_PID}" 2>/dev/null; then
    echo "FAIL 性能基线审批工作进程提前退出" >&2
    cat "${APPROVER_LOG}" >&2 || true
    exit 1
  fi
  ROW="$(psql_region "SELECT (SELECT count(*) FROM event_record WHERE event_id LIKE 'm3-%-${RUN_ID}-%'), (SELECT count(*) FROM compliance_result r JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id LIKE 'm3-%-${RUN_ID}-%'), (SELECT count(DISTINCT a.id) FROM action a JOIN event_record e ON e.tenant_id=a.tenant_id AND e.region_id=a.region_id AND e.device_id_hash=a.device_id_hash WHERE e.event_id LIKE 'm3-%-${RUN_ID}-%' AND a.state='EFFECTIVE'), (SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}'), (SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NULL), (SELECT COALESCE(ROUND(EXTRACT(EPOCH FROM (now()-min(created_at)))*1000,3),0) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NULL);")"
  IFS='|' read -r EVENTS RESULTS EFFECTIVE AUDIT OUTBOX_PENDING OUTBOX_AGE <<< "${ROW}"
  NOW_MS="$(date +%s%3N)"
  echo "${NOW_MS},${EVENTS},${RESULTS},${EFFECTIVE},${AUDIT},${OUTBOX_PENDING},${OUTBOX_AGE}" >> "${ARTIFACT_DIR}/timeseries.csv"
  if [[ "${SENDER_DONE}" == "1" && "${SENDER_RC}" != "0" ]]; then
    echo "FAIL Syslog 负载发送失败 rc=${SENDER_RC}" >&2
    cat "${ARTIFACT_DIR}/syslog-sender.log" >&2 || true
    exit 1
  fi
  if [[ "${SENDER_DONE}" == "1" && "${EVENTS}" -ge "${EXPECTED_EVENTS}" && "${RESULTS}" -ge "${EXPECTED_EVENTS}" \
        && "${EFFECTIVE}" -ge "${EXPECTED_ACTIONS}" && "${AUDIT}" -ge "${EXPECTED_ACTIONS}" && "${OUTBOX_PENDING}" == "0" ]]; then
    break
  fi
  if (( $(date +%s) > DEADLINE )); then
    echo "FAIL 性能基线在 ${TIMEOUT_SECONDS}s 内未完成: events=${EVENTS} results=${RESULTS} effective=${EFFECTIVE} audit=${AUDIT} outbox_pending=${OUTBOX_PENDING}" >&2
    exit 1
  fi
  sleep "${COUNT_STEP_SECONDS}"
done
touch "${RESOURCE_STOP}"
wait "${RESOURCE_PID}" || true
touch "${APPROVER_STOP}"
wait "${APPROVER_PID}" || true
if [[ -s "${APPROVER_LOG}" ]]; then
  cat "${APPROVER_LOG}" >&2
fi
cat "${ARTIFACT_DIR}/syslog-sender.log"
echo "PASS 负载与处置完成: events=${EVENTS} results=${RESULTS} effective=${EFFECTIVE} audit=${AUDIT} outbox_pending=${OUTBOX_PENDING} elapsed_ms=$(( $(date +%s%3N) - START_MS ))"

echo "==> 4. 采集指标、API 时延与数据库原始行"
curl -fsS "${DATA_BASE}/api/v1/metrics" > "${ARTIFACT_DIR}/data-plane-metrics.json"
curl -fsS "${DATA_BASE}/api/v1/ingest/stats" > "${ARTIFACT_DIR}/ingest-stats.json"
curl -fsS "${DATA_BASE}/api/v1/detection/stats" > "${ARTIFACT_DIR}/detection-stats.json"
curl -fsS "${DATA_BASE}/api/v1/enforcement/stats" > "${ARTIFACT_DIR}/enforcement-stats.json"

python3 - "${DATA_BASE}" "${TENANT_ID}" "${REGION_ID}" "${ARTIFACT_DIR}/api-latency.csv" <<'PY'
import csv
import sys
import time
import urllib.request

base, tenant, region, output = sys.argv[1:5]
endpoints = [
    "/api/v1/compliance-results?page=1&pageSize=50",
    "/api/v1/actions?page=1&pageSize=50",
]
with open(output, "w", encoding="utf-8", newline="") as handle:
    writer = csv.writer(handle)
    writer.writerow(["endpoint", "elapsed_ms", "status"])
    for endpoint in endpoints:
        for _ in range(20):
            request = urllib.request.Request(
                base + endpoint,
                headers={"X-Tenant-Id": tenant, "X-Region-Id": region},
            )
            started = time.perf_counter()
            with urllib.request.urlopen(request, timeout=5) as response:
                response.read()
                status = response.status
            elapsed_ms = (time.perf_counter() - started) * 1000
            writer.writerow([endpoint, f"{elapsed_ms:.3f}", status])
print("PASS 采样式读取 API 时延（每个端点 20 次）")
PY

cat > "${ARTIFACT_DIR}/events-query.sql" <<SQL
COPY (
SELECT e.event_id, e.source_id, e.event_time, e.ingest_time, r.result_id, r.evaluated_at, r.verdict,
       COALESCE(a.command_id,'') AS command_id, COALESCE(a.state,'') AS state, COALESCE(a.attempts,0) AS attempts,
       a.attempt_started_at, a.attempt_finished_at, o.created_at AS outbox_created_at, o.published_at, e.trace_id,
       ROUND(EXTRACT(EPOCH FROM (r.evaluated_at - e.event_time))*1000, 3) AS detection_event_ms,
       ROUND(EXTRACT(EPOCH FROM (r.evaluated_at - e.ingest_time))*1000, 3) AS detection_pipeline_ms,
       ROUND(EXTRACT(EPOCH FROM (COALESCE(o.published_at, now()) - o.created_at))*1000, 3) AS outbox_publish_ms,
       CASE WHEN a.attempt_finished_at IS NOT NULL
            THEN ROUND(EXTRACT(EPOCH FROM (a.attempt_finished_at - r.evaluated_at))*1000, 3)
            ELSE ROUND(EXTRACT(EPOCH FROM (COALESCE(a.updated_at, r.evaluated_at) - r.evaluated_at))*1000, 3)
       END AS enforcement_ms
FROM event_record e
JOIN compliance_result r ON r.tenant_id=e.tenant_id AND r.region_id=e.region_id AND r.event_id=e.event_id
JOIN outbox o ON o.tenant_id=r.tenant_id AND o.region_id=r.region_id AND o.aggregate_id=r.result_id
LEFT JOIN action a ON a.tenant_id=r.tenant_id AND a.region_id=r.region_id
  AND a.device_id_hash=r.device_id_hash AND a.action_type='BLOCK' AND a.rule_version=r.rule_version
WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-%-${RUN_ID}-%'
ORDER BY e.ingest_time, e.event_id
) TO STDOUT WITH CSV HEADER;
SQL
"${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -q -v ON_ERROR_STOP=1 < "${ARTIFACT_DIR}/events-query.sql" > "${ARTIFACT_DIR}/perf-events.csv"
EVENT_ROWS="$(($(wc -l < "${ARTIFACT_DIR}/perf-events.csv") - 1))"
[[ "${EVENT_ROWS}" -eq "${EXPECTED_EVENTS}" ]] || { echo "FAIL 原始事件明细行数=${EVENT_ROWS} 预期=${EXPECTED_EVENTS}" >&2; exit 1; }

psql_region "SELECT json_build_object(
  'events', (SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id LIKE 'm3-%-${RUN_ID}-%'),
  'events_by_source', COALESCE((SELECT json_object_agg(source_id, c) FROM (SELECT source_id, count(*) AS c FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id LIKE 'm3-%-${RUN_ID}-%' GROUP BY source_id) s), '{}'::json),
  'results', (SELECT count(*) FROM compliance_result r JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-%-${RUN_ID}-%'),
  'results_by_verdict', COALESCE((SELECT json_object_agg(verdict, c) FROM (SELECT r.verdict, count(*) AS c FROM compliance_result r JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-%-${RUN_ID}-%' GROUP BY r.verdict) s), '{}'::json),
  'actions', (SELECT count(DISTINCT a.id) FROM action a JOIN event_record e ON e.tenant_id=a.tenant_id AND e.region_id=a.region_id AND e.device_id_hash=a.device_id_hash WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-%-${RUN_ID}-%'),
  'actions_effective', (SELECT count(DISTINCT a.id) FROM action a JOIN event_record e ON e.tenant_id=a.tenant_id AND e.region_id=a.region_id AND e.device_id_hash=a.device_id_hash WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-%-${RUN_ID}-%' AND a.state='EFFECTIVE'),
  'actions_by_state', COALESCE((SELECT json_object_agg(state, c) FROM (SELECT a.state, count(DISTINCT a.id) AS c FROM action a JOIN event_record e ON e.tenant_id=a.tenant_id AND e.region_id=a.region_id AND e.device_id_hash=a.device_id_hash WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id LIKE 'm3-%-${RUN_ID}-%' GROUP BY a.state) s), '{}'::json),
  'audit_records', (SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}'),
  'terminal_audits', (SELECT count(DISTINCT au.id) FROM audit_record au JOIN action a ON a.tenant_id=au.tenant_id AND a.region_id=au.region_id AND a.command_id=au.resource WHERE au.tenant_id='${TENANT_ID}' AND au.region_id='${REGION_ID}' AND au.action='command.completed'),
  'approval_audits', (SELECT count(*) FROM audit_record au WHERE au.tenant_id='${TENANT_ID}' AND au.region_id='${REGION_ID}' AND au.action IN ('action.approval.requested','action.approval.approved','action.approval.rejected','action.approval.expired')),
  'action_approvals', (SELECT count(*) FROM action_approval WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}'),
  'outbox_total', (SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}'),
  'outbox_published', (SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NOT NULL),
  'outbox_unpublished', (SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NULL),
  'ingest_dead_letters', (SELECT count(*) FROM ingest_dead_letter WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}'),
  'action_alerts', (SELECT count(*) FROM action_alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}')
);" > "${ARTIFACT_DIR}/db-summary.json"

echo "==> 5. 汇总并校验性能门槛"
python3 scripts/release/perf_analyze.py --artifact-dir "${ARTIFACT_DIR}" --devices "${DEVICES}" \
  --expected-events "${EXPECTED_EVENTS}" --expected-actions "${EXPECTED_ACTIONS}" --enforce "${ENFORCE}" \
  --schedule-csv "${ARTIFACT_DIR}/m3-schedule.csv" \
  --burst-end-ms "${BURST_END_MS}" --max-outbox-drain-ms 600000 \
  --error-rate-max 0.001 --success-rate-min 0.999 \
  --baseline-sha "${SHA}" \
  --environment "dev-compose 单机本地合成负载（${DEVICES} 终端口径${RATE_NOTE}；24h 稳态与目标环境容量/50,000 EPS 验收归 M6-05）；代码工作区快照 worktree_dirty=${WORKTREE_DIRTY} worktree_hash=${WORKTREE_HASH}（不含 docs/README）" \
  --title "M4-01/M3-09 合成负载性能基线摘要（${DEVICES} 终端/稳态${RATE_NOTE}+${BURST_MULTIPLIER}倍突发）"
echo "PERF_ARTIFACTS=${ARTIFACT_DIR}"
echo "PERF_SHA=${SHA}"
echo "PASS 合成负载性能基线完成（基线 ${SHA}，devices=${DEVICES}，事件=${EXPECTED_EVENTS}）"
