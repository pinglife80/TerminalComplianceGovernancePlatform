#!/usr/bin/env bash
# M2-03 本地可观测/告警演练：Prometheus/Alertmanager、签名 Webhook 失败重试降级、
# 维护窗口延迟通知、死信容量告警、静默、trace 串联与日志脱敏。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${OBS_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/m2-03-obs}"
PROJECT_NAME="${OBS_PROJECT_NAME:-tcgp-obs-drill}"
TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
CONTROL_BASE="${CONTROL_BASE:-http://127.0.0.1:28080}"
DATA_BASE="${DATA_BASE:-http://127.0.0.1:28081}"
PROMETHEUS_BASE="${PROMETHEUS_BASE:-http://127.0.0.1:19090}"
ALERTMANAGER_BASE="${ALERTMANAGER_BASE:-http://127.0.0.1:19093}"
SYSLOG_PORT="${E2E_SYSLOG_PORT:-11514}"
WAIT_ATTEMPTS="${WAIT_ATTEMPTS:-120}"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
rm -f "${ARTIFACT_DIR}/webhook-requests.jsonl"
export ROOT_DIR OBS_ARTIFACT_DIR="${ARTIFACT_DIR}"
export COMPOSE_PROJECT_NAME="${PROJECT_NAME}"
export E2E_SIMULATOR_FAULT="${E2E_SIMULATOR_FAULT:-COMMAND_REJECTED}"

compose=(docker compose -f deploy/compose/docker-compose.dev.yml \
  -f tests/e2e/docker-compose.mainline.yml \
  -f tests/e2e/docker-compose.observability-drill.yml --profile observability)

cleanup() {
  status=$?
  "${compose[@]}" logs --no-color >"${ARTIFACT_DIR}/all-services.log" 2>&1 || true
  if [[ "${KEEP_OBS_STACK:-0}" != "1" ]]; then
    "${compose[@]}" down -v >/dev/null 2>&1 || true
  fi
  exit "${status}"
}
trap cleanup EXIT

for tool in docker python3 curl; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL ${tool} 未安装，无法执行 M2-03 演练" >&2
    exit 1
  }
done

RUN_ID="$(date +%Y%m%d%H%M%S)-$$"
export RUN_ID
WINDOW_JSON="$(python3 - <<'PY'
import json
import os
from datetime import datetime, timedelta, timezone

now = datetime.now(timezone.utc)
start = (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z")
end = (now + timedelta(seconds=90)).isoformat().replace("+00:00", "Z")
print(json.dumps([{
    "name": "M2-03 维护窗口演练",
    "startsAt": start,
    "endsAt": end,
    "sources": ["CAPACITY"],
    "levels": ["HIGH"],
    "kinds": ["INGEST_DEAD_LETTER"],
    "note": f"local drill {os.environ.get('RUN_ID', '')}".strip(),
}], ensure_ascii=False))
PY
)"
export DRILL_ALERT_MAINTENANCE_WINDOWS="${WINDOW_JSON}"
printf '%s\n' "${DRILL_ALERT_MAINTENANCE_WINDOWS}" >"${ARTIFACT_DIR}/maintenance-window.json"
echo "==> M2-03 演练开始 run=${RUN_ID} artifact=${ARTIFACT_DIR}"

if ! docker image inspect "tcgp-${PROJECT_NAME}-control-plane:latest" >/dev/null 2>&1 &&
  docker image inspect tcgp-mainline-e2e-control-plane:latest >/dev/null 2>&1; then
  docker tag tcgp-mainline-e2e-control-plane:latest "tcgp-${PROJECT_NAME}-control-plane:latest"
fi

"${compose[@]}" up -d --build data-plane alert-webhook pull-fixture \
  prometheus alertmanager grafana control-plane >/dev/null

for ((attempt = 0; attempt < 30; attempt++)); do
  if "${compose[@]}" exec -T kafka /opt/kafka/bin/kafka-topics.sh \
    --bootstrap-server localhost:9092 --create --if-not-exists \
    --topic detected.results --partitions 3 --replication-factor 1 >/dev/null 2>&1; then
    echo "PASS Kafka topic detected.results 就绪"
    break
  fi
  sleep 1
  if ((attempt == 29)); then
    echo "FAIL Kafka topic detected.results 创建失败" >&2
    exit 1
  fi
done

query() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -Atqc "$1"
}

wait_value() {
  local description="$1" sql="$2" expected="$3" value=""
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    value="$(query "${sql}" 2>/dev/null || true)"
    if [[ "${value}" == "${expected}" ]]; then
      echo "PASS ${description}: ${value}"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description}: got=${value:-empty} want=${expected}" >&2
  "${compose[@]}" logs --tail=120 data-plane control-plane >&2 || true
  exit 1
}

wait_http() {
  local description="$1" url="$2"
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if curl -fsS --max-time 3 "${url}" >/dev/null 2>&1; then
      echo "PASS ${description}"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description} 超时: ${url}" >&2
  exit 1
}

wait_http "data-plane 健康检查" "${DATA_BASE}/api/v1/health"
wait_http "control-plane 健康检查" "${CONTROL_BASE}/api/v1/health"
wait_http "Prometheus 就绪" "${PROMETHEUS_BASE}/-/ready"
wait_http "Alertmanager 就绪" "${ALERTMANAGER_BASE}/-/ready"

publish_rule() {
  python3 - "${CONTROL_BASE}" "${ROOT_DIR}/tests/e2e/rules/R-DEMO-001.json" \
    "${TENANT_ID}" "${REGION_ID}" "${RUN_ID}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

base, rule_path, tenant, region, run_id = sys.argv[1:6]
with open(rule_path, encoding="utf-8") as handle:
    rule = json.load(handle)
samples = [
    {
        "name": "命中",
        "event": {"device": {"type": "storage", "authorized": False}, "event": {"type": "usb.insert"}},
        "history": [],
        "expected": {"verdict": "FAIL", "risk": "HIGH", "action": "BLOCK"},
    },
    {
        "name": "不命中",
        "event": {"device": {"type": "storage", "authorized": True}, "event": {"type": "usb.insert"}},
        "history": [],
        "expected": {"verdict": "PASS", "risk": "HIGH", "action": "NONE"},
    },
    {
        "name": "边界",
        "event": {"device": {"type": "storage"}, "event": {"type": "usb.insert"}},
        "history": [],
        "expected": {"verdict": "UNKNOWN", "risk": "HIGH", "action": "NONE"},
    },
]
payload = json.dumps({"rule": rule, "samples": samples, "approvalId": "AP-OBS-E2E"}).encode("utf-8")
request = urllib.request.Request(
    base + "/api/v1/rules:release",
    data=payload,
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "obs-drill",
        "X-Request-Id": "obs-rule-" + run_id,
        "Idempotency-Key": "obs-rule-release-" + run_id,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 规则发布失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if body.get("ruleId") != "R-DEMO-001":
    raise SystemExit(f"FAIL 规则发布响应异常: {body}")
print(f"PASS 规则发布 R-DEMO-001 status={body.get('status')} version={body.get('desiredVersion')}")
PY
}

approve_action() {
  local action_id="$1" key="$2"
  python3 - "${CONTROL_BASE}" "${TENANT_ID}" "${REGION_ID}" "${action_id}" "${key}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

base, tenant, region, action_id, key = sys.argv[1:6]
payload = json.dumps({"approved": True, "note": "M2-03 告警演练审批", "changeTicket": "CHG-OBS-DRILL"}).encode("utf-8")
request = urllib.request.Request(
    base + "/api/v1/actions/" + action_id + ":approve",
    data=payload,
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "obs-drill-approver",
        "X-Request-Id": "obs-approve-" + key,
        "Idempotency-Key": key,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 审批失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
print(f"PASS 审批 action={action_id} state={body.get('state')}")
PY
}

publish_rule

FAIL_EVENT_ID="obs-fail-${RUN_ID}"
TRACE_PROBE="0123456789abcdef0123456789abcdef"
curl -fsS -D "${ARTIFACT_DIR}/trace-response.headers" -H "X-Trace-Id: ${TRACE_PROBE}" \
  "${DATA_BASE}/api/v1/health" -o "${ARTIFACT_DIR}/trace-response.json"
grep -qi "^X-Trace-Id: ${TRACE_PROBE}" "${ARTIFACT_DIR}/trace-response.headers" || {
  echo "FAIL 响应未回写 X-Trace-Id" >&2
  exit 1
}
echo "PASS HTTP trace 透传回写 X-Trace-Id=${TRACE_PROBE}"

python3 - "${FAIL_EVENT_ID}" "${SYSLOG_PORT}" <<'PY'
import socket
import sys
from datetime import datetime, timezone

event_id, port = sys.argv[1], int(sys.argv[2])
now = datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")
payload = (
    f'<134>1 {now} obs-drill usb 1 ID47 '
    f'[tcgp@32473 event_id="{event_id}" mac="02:00:5e:01:02:03" '
    f'ip="198.51.100.10" hostname="obs-drill-host" device.type="storage" '
    f'device.authorized="false" event.type="usb.insert"] unauthorized USB insert'
)
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
    sock.sendto(payload.encode("utf-8"), ("127.0.0.1", port))
print(f"PASS 发送演练 Syslog event_id={event_id}")
PY

wait_value "Syslog 事件进入事件存储" \
  "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id='${FAIL_EVENT_ID}';" "1"
wait_value "检测结果已生成并投递 Outbox" \
  "SELECT count(*) FROM compliance_result r JOIN outbox o ON o.tenant_id=r.tenant_id AND o.region_id=r.region_id AND o.aggregate_id=r.result_id WHERE r.tenant_id='${TENANT_ID}' AND r.region_id='${REGION_ID}' AND r.event_id='${FAIL_EVENT_ID}' AND o.published_at IS NOT NULL;" "1"
wait_value "处置动作进入待审批" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${FAIL_EVENT_ID}' AND a.approval_state='PENDING';" "1"
ACTION_ID="$(query "SELECT a.action_id FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${FAIL_EVENT_ID}' LIMIT 1;")"
approve_action "${ACTION_ID}" "obs-approve-${RUN_ID}"
wait_value "处置动作进入 FAILED（设备拒绝）" \
  "SELECT count(*) FROM action WHERE action_id='${ACTION_ID}' AND state='FAILED';" "1"
wait_value "处置失败产生统一告警" \
  "SELECT count(*) FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND source='ENFORCEMENT' AND kind='EXECUTION_FAILED' AND state='NEW';" "1"
ALERT_ID="$(query "SELECT alert_id FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND source='ENFORCEMENT' AND kind='EXECUTION_FAILED' ORDER BY created_at DESC LIMIT 1;")"

wait_value "Webhook 失败按最大次数终结" \
  "SELECT count(*) FROM alert_notification n JOIN alert a ON a.id=n.alert_id WHERE a.alert_id='${ALERT_ID}' AND n.state='FAILED' AND n.attempts=3;" "1"
wait_value "通知失败降级产生 NOTIFICATION_FAILED 告警" \
  "SELECT count(*) FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND source='DELIVERY' AND kind='NOTIFICATION_FAILED';" "1"
wait_value "通知失败审计留痕" \
  "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND resource='${ALERT_ID}' AND action='alert.notification.failed' AND result='FAILURE';" "1"

python3 - "${ARTIFACT_DIR}/webhook-requests.jsonl" <<'PY'
import json
import sys
from pathlib import Path

path = Path(sys.argv[1])
for _ in range(120):
    if path.exists():
        records = [json.loads(line) for line in path.read_text(encoding="utf-8").splitlines() if line.strip()]
        failed = [r for r in records if r.get("kind") == "EXECUTION_FAILED"]
        if len(failed) >= 3 and all(r.get("signature_valid") and r.get("response_status") == 500 for r in failed[:3]):
            print(f"PASS Webhook 3 次失败请求均带合法 HMAC 签名: {[r['idempotency_key'] for r in failed[:3]]}")
            raise SystemExit(0)
    import time
    time.sleep(0.5)
raise SystemExit("FAIL Webhook 未收到 3 次带合法签名的失败重试")
PY

# 采集/检测/处置/审计 trace_id 全链一致。
TRACE_CHAIN="$(query "SELECT e.trace_id, COALESCE(o.headers->>'trace_id', o.payload->'data'->>'trace_id'), a.trace_id, (SELECT trace_id FROM audit_record WHERE tenant_id=e.tenant_id AND region_id=e.region_id AND resource=a.command_id AND action='command.completed' AND result='FAILURE' ORDER BY seq_no LIMIT 1) FROM event_record e JOIN compliance_result r ON r.tenant_id=e.tenant_id AND r.region_id=e.region_id AND r.event_id=e.event_id JOIN outbox o ON o.tenant_id=r.tenant_id AND o.region_id=r.region_id AND o.aggregate_id=r.result_id JOIN action a ON a.tenant_id=e.tenant_id AND a.region_id=e.region_id AND a.device_id_hash=e.device_id_hash AND a.rule_version=r.rule_version WHERE e.event_id='${FAIL_EVENT_ID}' LIMIT 1;")"
printf '%s\n' "${TRACE_CHAIN}" >"${ARTIFACT_DIR}/trace-chain.txt"
python3 - "${TRACE_CHAIN}" <<'PY'
import re
import sys

fields = sys.argv[1].split("|")
if len(fields) != 4 or any(not re.fullmatch(r"[0-9a-f]{32}", value) for value in fields) or len(set(fields)) != 1:
    raise SystemExit(f"FAIL 采集/检测/处置/审计 trace_id 未串联: {fields}")
print(f"PASS 全链路 trace_id 一致: {fields[0]}")
PY

# Prometheus 抓取目标、规则与指标端点，且指标不含 L3 明文。
for ((attempt = 0; attempt < 60; attempt++)); do
  curl -fsS "${PROMETHEUS_BASE}/api/v1/targets" -o "${ARTIFACT_DIR}/prometheus-targets.json"
  if python3 - "${ARTIFACT_DIR}/prometheus-targets.json" <<'PY'
import json
import sys

targets = json.loads(open(sys.argv[1], encoding="utf-8").read())["data"]["activeTargets"]
active = {item["labels"]["job"]: item.get("health") for item in targets}
required = ("data-plane", "control-plane-runtime", "control-plane-business")
raise SystemExit(0 if all(active.get(job) == "up" for job in required) else 1)
PY
  then
    echo "PASS Prometheus 抓取目标 UP: data-plane, control-plane-runtime, control-plane-business"
    break
  fi
  sleep 1
  if ((attempt == 59)); then
    echo "FAIL Prometheus 抓取目标未全部 UP" >&2
    exit 1
  fi
done
curl -fsS "${PROMETHEUS_BASE}/api/v1/rules" -o "${ARTIFACT_DIR}/prometheus-rules.json"
curl -fsS "${DATA_BASE}/metrics" -o "${ARTIFACT_DIR}/data-plane-metrics.txt"
curl -fsS "${CONTROL_BASE}/actuator/prometheus" -o "${ARTIFACT_DIR}/control-plane-metrics.txt"
curl -fsS -H "X-Tenant-Id: ${TENANT_ID}" -H "X-Region-Id: ${REGION_ID}" -H "X-Roles: VIEWER" \
  "${CONTROL_BASE}/api/v1/metrics:prometheus" -o "${ARTIFACT_DIR}/control-plane-business-metrics.txt"
python3 - "${ARTIFACT_DIR}" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
rules = json.loads((root / "prometheus-rules.json").read_text(encoding="utf-8"))
alert_names = {
    rule["name"]
    for group in rules["data"]["groups"]
    for rule in group.get("rules", [])
    if rule.get("type") == "alerting"
}
required = {"DataPlaneDown", "DetectionOutboxPublishFailed", "EnforcementSuccessRateCritical",
            "RegionSyncLagWarning", "IngestDeadLetterHigh", "IngestBackpressureHigh"}
missing = required - alert_names
if missing:
    raise SystemExit(f"FAIL Prometheus 规则缺少 {sorted(missing)}")
print(f"PASS Prometheus 已加载告警规则 {len(alert_names)} 条")
metrics = (root / "data-plane-metrics.txt").read_text(encoding="utf-8")
for token in ("detection_latency_seconds_bucket", "enforcement_commands_total", "ingest_events_total"):
    if token not in metrics:
        raise SystemExit(f"FAIL 数据面指标缺少 {token}")
for forbidden in ("02:00:5e:01:02:03", "198.51.100.10", "obs-drill-host"):
    if forbidden.lower() in metrics.lower():
        raise SystemExit(f"FAIL 指标泄漏 L3 明文 {forbidden}")
if "tcgp_reconciliation_diff" not in (root / "control-plane-business-metrics.txt").read_text(encoding="utf-8"):
    raise SystemExit("FAIL 控制面业务指标缺少 tcgp_reconciliation_diff")
print("PASS 指标端点包含检测/处置/对账信号且不含 L3 明文")
PY

# 维护窗口：非法 Syslog 进入死信，触发容量告警；窗口内保留告警与事件但延迟通知，窗口结束补发。
python3 - "${SYSLOG_PORT}" <<'PY'
import socket
import sys

with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
    sock.sendto(b"invalid-syslog-frame-for-dead-letter-drill", ("127.0.0.1", int(sys.argv[1])))
print("PASS 发送非法 Syslog 触发死信容量告警")
PY
for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
  if curl -fsS "${DATA_BASE}/api/v1/ingest/stats" | grep -Eq '"dead_lettered":[1-9]'; then
    echo "PASS 接入死信指标已增加"
    break
  fi
  sleep 0.5
  if ((attempt == WAIT_ATTEMPTS - 1)); then
    echo "FAIL 接入死信指标未增加" >&2
    exit 1
  fi
done
wait_value "容量告警记录已创建" \
  "SELECT count(*) FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND source='CAPACITY' AND kind='INGEST_DEAD_LETTER' AND state='NEW';" "1"
CAPACITY_ALERT_ID="$(query "SELECT alert_id FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND source='CAPACITY' AND kind='INGEST_DEAD_LETTER' ORDER BY created_at DESC LIMIT 1;")"

python3 - "${ARTIFACT_DIR}/maintenance-window.json" <<'PY'
import json
import sys

window = json.loads(open(sys.argv[1], encoding="utf-8").read())[0]
print(f"PASS 维护窗口 {window['name']} {window['startsAt']} -> {window['endsAt']}")
PY
wait_value "维护窗口内通知延迟且不消耗重试次数" \
  "SELECT count(*) FROM alert_notification n JOIN alert a ON a.id=n.alert_id WHERE a.alert_id='${CAPACITY_ALERT_ID}' AND n.state='PENDING' AND n.attempts=0 AND n.payload->>'maintenance_window'='M2-03 维护窗口演练';" "1"
wait_value "维护窗口延迟通知审计留痕" \
  "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND resource='${CAPACITY_ALERT_ID}' AND action='alert.notification.deferred';" "1"
wait_value "维护窗口结束后补发成功" \
  "SELECT count(*) FROM alert_notification n JOIN alert a ON a.id=n.alert_id WHERE a.alert_id='${CAPACITY_ALERT_ID}' AND n.state='SENT';" "1"
python3 - "${ARTIFACT_DIR}/webhook-requests.jsonl" <<'PY'
import json
import sys
from pathlib import Path

records = [json.loads(line) for line in Path(sys.argv[1]).read_text(encoding="utf-8").splitlines() if line.strip()]
capacity = [r for r in records if r.get("kind") == "INGEST_DEAD_LETTER"]
if not capacity or not capacity[-1].get("signature_valid") or capacity[-1].get("response_status") != 200:
    raise SystemExit(f"FAIL 维护窗口后补发 Webhook 记录异常: {capacity}")
print(f"PASS 维护窗口结束后补发 Webhook 成功 idempotency_key={capacity[-1]['idempotency_key']}")
PY

# Prometheus 死信容量规则进入 firing，Alertmanager 接收并支持静默创建。
for ((attempt = 0; attempt < 180; attempt++)); do
  curl -fsS "${PROMETHEUS_BASE}/api/v1/alerts" -o "${ARTIFACT_DIR}/prometheus-alerts.json"
  if python3 - "${ARTIFACT_DIR}/prometheus-alerts.json" <<'PY'
import json
import sys

alerts = json.loads(open(sys.argv[1], encoding="utf-8").read())["data"]["alerts"]
names = {item["labels"].get("alertname") for item in alerts if item.get("state") == "firing"}
raise SystemExit(0 if "IngestDeadLetterHigh" in names else 1)
PY
  then
    echo "PASS Prometheus IngestDeadLetterHigh firing"
    break
  fi
  sleep 1
  if ((attempt == 179)); then
    echo "FAIL IngestDeadLetterHigh 未进入 firing" >&2
    exit 1
  fi
done

for ((attempt = 0; attempt < 30; attempt++)); do
  if curl -fsS "${ALERTMANAGER_BASE}/api/v2/alerts" | grep -q 'IngestDeadLetterHigh'; then
    curl -fsS "${ALERTMANAGER_BASE}/api/v2/alerts" -o "${ARTIFACT_DIR}/alertmanager-alerts.json"
    echo "PASS Alertmanager 收到 IngestDeadLetterHigh"
    break
  fi
  sleep 1
  if ((attempt == 29)); then
    echo "FAIL Alertmanager 未收到 IngestDeadLetterHigh" >&2
    exit 1
  fi
done

SILENCE_PAYLOAD="$(python3 - <<'PY'
import json
from datetime import datetime, timedelta, timezone

now = datetime.now(timezone.utc)
print(json.dumps({
    "matchers": [{"name": "alertname", "value": "IngestDeadLetterHigh", "isRegex": False}],
    "startsAt": (now - timedelta(seconds=5)).isoformat().replace("+00:00", "Z"),
    "endsAt": (now + timedelta(minutes=5)).isoformat().replace("+00:00", "Z"),
    "createdBy": "obs-drill",
    "comment": "CHG-OBS-DRILL M2-03 本地静默演练",
}))
PY
)"
SILENCE_RESPONSE="$(curl -fsS -X POST "${ALERTMANAGER_BASE}/api/v2/silences" \
  -H 'Content-Type: application/json' -d "${SILENCE_PAYLOAD}")"
printf '%s\n' "${SILENCE_RESPONSE}" >"${ARTIFACT_DIR}/alertmanager-silence-create.json"
SILENCE_ID="$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["silenceID"])' "${SILENCE_RESPONSE}")"
curl -fsS "${ALERTMANAGER_BASE}/api/v2/silence/${SILENCE_ID}" -o "${ARTIFACT_DIR}/alertmanager-silence.json"
python3 - "${ARTIFACT_DIR}/alertmanager-silence.json" "${SILENCE_ID}" <<'PY'
import json
import sys

silence = json.loads(open(sys.argv[1], encoding="utf-8").read())
if silence.get("id") != sys.argv[2] or silence.get("status", {}).get("state") != "active":
    raise SystemExit(f"FAIL Alertmanager 静默状态异常: {silence}")
print(f"PASS Alertmanager 静默 active id={silence['id']}")
PY
curl -fsS -X DELETE "${ALERTMANAGER_BASE}/api/v2/silence/${SILENCE_ID}" >/dev/null

# 归档服务日志并验证脱敏、结构化日志与降级日志。
"${compose[@]}" logs --no-color data-plane >"${ARTIFACT_DIR}/data-plane.log"
"${compose[@]}" logs --no-color control-plane >"${ARTIFACT_DIR}/control-plane.log"
"${compose[@]}" logs --no-color alert-webhook >"${ARTIFACT_DIR}/alert-webhook.log"
"${compose[@]}" logs --no-color prometheus >"${ARTIFACT_DIR}/prometheus.log"
"${compose[@]}" logs --no-color alertmanager >"${ARTIFACT_DIR}/alertmanager.log"
python3 - "${ARTIFACT_DIR}" "${TRACE_PROBE}" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
trace_id = sys.argv[2]
log = (root / "data-plane.log").read_text(encoding="utf-8")
if trace_id not in log:
    raise SystemExit("FAIL 结构化日志缺少 HTTP trace_id")
json_lines = []
for raw_line in log.splitlines():
    index = raw_line.find("{")
    if index < 0:
        continue
    try:
        json_lines.append(json.loads(raw_line[index:]))
    except json.JSONDecodeError:
        continue
matched = [
    entry for entry in json_lines
    if entry.get("trace_id") == trace_id
    and entry.get("service") == "data-plane"
    and entry.get("msg") == "http request"
]
if not matched:
    raise SystemExit("FAIL 未找到带 trace_id 的 JSON 访问日志")
remote_addr = str(matched[0].get("fields", {}).get("remote_addr", ""))
import re
if not re.fullmatch(r"\d+\.\d+\.x\.x:\d+", remote_addr):
    raise SystemExit(f"FAIL 结构化访问日志未脱敏 remote_addr: {remote_addr}")
if not any("alert notification id=" in line and "attempts=3" in line for line in log.splitlines()):
    raise SystemExit("FAIL 未找到 Webhook 降级日志渠道记录")
for forbidden in ("02:00:5e:01:02:03", "198.51.100.10", "obs-drill-host"):
    if forbidden.lower() in log.lower():
        raise SystemExit(f"FAIL 数据面日志泄漏 L3 明文 {forbidden}")
print(f"PASS 结构化日志含 trace_id、remote_addr={remote_addr} 已脱敏、Webhook 降级日志已记录且 L3 脱敏")
PY

printf 'RUN_ID=%s\nTRACE_ID=%s\nACTION_ID=%s\nFAIL_ALERT_ID=%s\nCAPACITY_ALERT_ID=%s\nSILENCE_ID=%s\n' \
  "${RUN_ID}" "${TRACE_PROBE}" "${ACTION_ID}" "${ALERT_ID}" "${CAPACITY_ALERT_ID}" "${SILENCE_ID}" \
  >"${ARTIFACT_DIR}/summary.env"
echo "PASS M2-03 本地可观测/告警演练全部通过 artifact=${ARTIFACT_DIR}"
