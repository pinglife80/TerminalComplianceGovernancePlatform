#!/usr/bin/env bash
# 真实 Syslog + HTTP Pull 主链：事件、结果、Outbox/Kafka、命令、回读、审计与重启恢复。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${E2E_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/e2e}"
JOURNEY_ENV="${JOURNEY_ENV:-${ARTIFACT_DIR}/journey.env}"
RECORDS_FILE="${ARTIFACT_DIR}/http-records.json"
COMPOSE_FILE="${COMPOSE_FILE:-deploy/compose/docker-compose.dev.yml}"
COMPOSE_OVERRIDE="${COMPOSE_OVERRIDE:-tests/e2e/docker-compose.mainline.yml}"
DATA_BASE="${DATA_BASE:-http://localhost:28081}"
CONTROL_BASE="${CONTROL_BASE:-http://localhost:28080}"
COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-tcgp-mainline-e2e}"
TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
WAIT_ATTEMPTS="${WAIT_ATTEMPTS:-120}"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
export ROOT_DIR COMPOSE_PROJECT_NAME
compose=(docker compose -f "${COMPOSE_FILE}" -f "${COMPOSE_OVERRIDE}")
if [[ -n "${COMPOSE_EXTRA_OVERRIDE:-}" ]]; then
  compose+=(-f "${COMPOSE_EXTRA_OVERRIDE}")
fi

for tool in docker python3 curl; do
  if ! command -v "${tool}" >/dev/null 2>&1; then
    echo "FAIL ${tool} 未安装，无法执行真实主链 E2E" >&2
    exit 1
  fi
done

# 防止上一轮仍在运行的实例提前消费本轮 fixture，确保本轮指标归属清晰。
"${compose[@]}" stop data-plane >/dev/null 2>&1 || true

RUN_ID="$(date +%Y%m%d%H%M%S)-$$"
export RUN_ID TENANT_ID REGION_ID ARTIFACT_DIR
python3 - <<'PY'
import hashlib
import hmac
import json
import os
import shlex
from datetime import datetime, timezone
from pathlib import Path

root = Path(os.environ["ARTIFACT_DIR"])
run_id = os.environ["RUN_ID"]
tenant = os.environ["TENANT_ID"]
region = os.environ["REGION_ID"]
identity_pepper = b"local-demo-pepper-0123456789abcdef"
hmac_key = b"local-demo-hmac-key-0123456789abcdef"
kdf = hmac.new(hmac_key, b"tcgp/identity/kdf/v1\0" + tenant.encode() + b"\0" + region.encode(), hashlib.sha256).digest()

def mac_for(label):
    raw = bytearray(hashlib.sha256(f"{run_id}:{label}".encode()).digest()[:6])
    raw[0] &= 0xfc
    return ":".join(f"{value:02x}" for value in raw)

def device_hash(mac):
    msg = b"tcgp/identity/index/v1\0" + region.encode() + b"\0mac\0" + mac.encode()
    return hmac.new(kdf, msg, hashlib.sha256).hexdigest()

def result_id(event_id):
    parts = [tenant, region, event_id, "R-DEMO-001", "1"]
    return "res-" + hashlib.sha256("\0".join(parts).encode()).hexdigest()[:32]

def command_id(device):
    parts = [device, "BLOCK", "device", "1"]
    return "cmd-" + hashlib.sha256("\0".join(parts).encode()).hexdigest()[:32]

values = {}
for label in ("syslog", "http", "pass", "denied", "expired", "window", "reject", "mismatch", "recovery"):
    prefix = label.upper()
    event_id = f"{label}-{run_id}"
    mac = mac_for(label)
    device = device_hash(mac)
    values.update({
        f"{prefix}_EVENT_ID": event_id,
        f"{prefix}_MAC": mac,
        f"{prefix}_DEVICE_ID_HASH": device,
        f"{prefix}_RESULT_ID": result_id(event_id),
        f"{prefix}_COMMAND_ID": command_id(device),
        f"{prefix}_ACTION_ID": command_id(device),
    })
with (root / "ids.env").open("w", encoding="utf-8") as handle:
    for key, value in values.items():
        handle.write(f"{key}={shlex.quote(value)}\n")

now = datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")
syslog = (
    f"<134>1 {now} storage-e2e usb 1 ID47 "
    f"[tcgp@32473 event_id=\"{values['SYSLOG_EVENT_ID']}\" mac=\"{values['SYSLOG_MAC']}\" "
    f"ip=\"192.0.2.40\" hostname=\"storage-e2e\" device.type=\"storage\" "
    f"device.authorized=\"false\" event.type=\"usb.insert\"] unauthorized USB insert"
)
(root / "syslog-message.txt").write_text(syslog, encoding="utf-8")

def record(prefix, authorized="false"):
    return {
        "event_id": values[f"{prefix}_EVENT_ID"], "time": now, "source": "http-pull-e2e",
        "mac": values[f"{prefix}_MAC"], "ip": "192.0.2.41", "hostname": f"{prefix.lower()}-e2e",
        "fields": {"device.type": "storage", "device.authorized": authorized == "true", "event.type": "usb.insert"},
    }

(root / "http-records.json").write_text(json.dumps([record("HTTP"), record("PASS", "true")]), encoding="utf-8")
PY
# shellcheck disable=SC1091
source "${ARTIFACT_DIR}/ids.env"

query() {
  "${compose[@]}" exec -T postgres psql -U tcgp -d tcgp -Atqc "$1"
}

wait_value() {
  local description="$1" sql="$2" expected="$3" value=""
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    value="$(query "${sql}")"
    if [[ "${value}" == "${expected}" ]]; then
      echo "PASS ${description}: ${value}"
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL ${description}: got=${value:-empty} want=${expected}" >&2
  "${compose[@]}" logs --tail=120 data-plane >&2 || true
  exit 1
}

wait_health() {
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if curl -fsS --max-time 2 "${DATA_BASE}/api/v1/health" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL data-plane 健康检查超时" >&2
  return 1
}

wait_control_health() {
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if curl -fsS --max-time 2 "${CONTROL_BASE}/api/v1/health" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL control-plane 健康检查超时" >&2
  return 1
}

approve_action() {
  local action_id="$1" approved="$2" note="$3" key="$4" change_ticket="${5:-}" valid_until="${6:-}" expect_replay="${7:-}"
  python3 - "${CONTROL_BASE}" "${TENANT_ID}" "${REGION_ID}" "${action_id}" "${approved}" "${note}" "${key}" "${change_ticket}" "${valid_until}" "${expect_replay}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

base, tenant, region, action_id, approved, note, key, change_ticket, valid_until, expect_replay = sys.argv[1:11]
payload = {"approved": approved.lower() == "true", "note": note}
if change_ticket:
    payload["changeTicket"] = change_ticket
if valid_until:
    payload["validUntil"] = valid_until
request = urllib.request.Request(
    base + "/api/v1/actions/" + action_id + ":approve",
    data=json.dumps(payload).encode("utf-8"),
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "approval-e2e-" + approved,
        "X-Request-Id": "approve-" + key,
        "Idempotency-Key": key,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
        replayed = response.headers.get("Idempotency-Replayed") == "true"
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 审批失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if expect_replay == "true" and not replayed:
    raise SystemExit(f"FAIL 审批幂等重放缺少 Idempotency-Replayed: {body}")
if expect_replay != "true" and replayed:
    raise SystemExit(f"FAIL 首次审批不应命中幂等缓存: {body}")
expected = "APPROVED" if approved.lower() == "true" else "REJECTED"
if approved.lower() == "true" and body.get("approvalState") not in ("PENDING", "APPROVED"):
    raise SystemExit(f"FAIL 审批通过响应状态异常: {body}")
if approved.lower() != "true" and body.get("approvalState") != expected:
    raise SystemExit(f"FAIL 拒绝响应状态异常: {body}")
print(f"PASS 审批接口 action={action_id} approved={approved} approvalState={body.get('approvalState')} state={body.get('state')} replay={replayed}")
PY
}

alert_action() {
  local alert_id="$1" action="$2" note="$3" key="$4" expected_status="${5:-200}" expected_state="${6:-}" role="${7:-OPERATOR}"
  python3 - "${CONTROL_BASE}" "${TENANT_ID}" "${REGION_ID}" "${alert_id}" "${action}" "${note}" "${key}" "${expected_status}" "${expected_state}" "${role}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

base, tenant, region, alert_id, action, note, key, expected_status, expected_state, role = sys.argv[1:11]
request = urllib.request.Request(
    base + "/api/v1/alerts/" + alert_id + ":" + action,
    data=json.dumps({"note": note}).encode("utf-8"),
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": role,
        "X-User-Id": "alert-e2e-" + role.lower(),
        "X-Request-Id": "alert-" + key,
        "Idempotency-Key": key,
    },
)
expected_code = int(expected_status)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        status = response.status
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    status = error.code
    raw = error.read().decode("utf-8", "replace")
    try:
        body = json.loads(raw)
    except Exception:
        body = {"raw": raw}
if status != expected_code:
    raise SystemExit(f"FAIL 告警操作 {action} 期望 HTTP {expected_code} 实际 {status}: {body}")
if expected_code == 200 and expected_state and body.get("state") != expected_state:
    raise SystemExit(f"FAIL 告警操作 {action} 状态={body.get('state')} 期望 {expected_state}: {body}")
if expected_code != 200:
    code = body.get("code")
    expected_codes = {403: "AUTHZ_403", 409: "CONFLICT_409", 422: "VAL_422"}
    if expected_code in expected_codes and code != expected_codes[expected_code]:
        raise SystemExit(f"FAIL 告警操作 {action} 错误码={code} 期望 {expected_codes[expected_code]}: {body}")
print(f"PASS 告警操作 action={action} status={status} state={body.get('state')} code={body.get('code')}")
PY
}

publish_mainline_rule() {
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
payload = json.dumps({"rule": rule, "samples": samples, "approvalId": "AP-MAINLINE-E2E"}).encode("utf-8")
request = urllib.request.Request(
    base + "/api/v1/rules:release",
    data=payload,
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "mainline-e2e",
        "X-Request-Id": "mainline-rule-" + run_id,
        "Idempotency-Key": "mainline-rule-release-" + run_id,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 规则发布失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if body.get("ruleId") != "R-DEMO-001":
    raise SystemExit(f"FAIL 规则发布响应缺少 R-DEMO-001: {body}")
if body.get("status") not in ("DISTRIBUTING", "ACTIVE"):
    raise SystemExit(f"FAIL 规则发布未进入下发状态: {body}")
print(f"PASS 真实规则发布 R-DEMO-001 status={body.get('status')} desiredVersion={body.get('desiredVersion')}")
PY
}

write_single_record() {
  local prefix="$1" event_var="${1}_EVENT_ID" mac_var="${1}_MAC"
  python3 - "${RECORDS_FILE}" "${!event_var}" "${!mac_var}" <<'PY'
import json
import sys
from datetime import datetime, timezone
from pathlib import Path

path, event_id, mac = sys.argv[1:4]
record = {
    "event_id": event_id,
    "time": datetime.now(timezone.utc).isoformat().replace("+00:00", "Z"),
    "source": "http-pull-e2e", "mac": mac, "ip": "192.0.2.41", "hostname": "scenario-e2e",
    "fields": {"device.type": "storage", "device.authorized": False, "event.type": "usb.insert"},
}
Path(path).write_text(json.dumps([record]), encoding="utf-8")
PY
}

restart_dataplane() {
  local fault="$1" mismatch="$2" backoff="${3:-100ms}" attempts="${4:-3}"
  E2E_SIMULATOR_FAULT="${fault}" \
  E2E_SIMULATOR_READBACK_MISMATCH="${mismatch}" \
  E2E_ENFORCEMENT_BACKOFF="${backoff}" \
  E2E_ENFORCEMENT_MAX_ATTEMPTS="${attempts}" \
    "${compose[@]}" up -d --force-recreate --no-deps data-plane >/dev/null
  wait_health
}

write_journey_env() {
  local row
  row="$(query "SELECT e.tenant_id, e.region_id, e.event_id, r.result_id, a.command_id, encode(e.device_id_hash, 'hex'), a.action_id, e.trace_id, a.state FROM event_record e JOIN compliance_result r ON r.tenant_id=e.tenant_id AND r.region_id=e.region_id AND r.event_id=e.event_id JOIN action a ON a.tenant_id=e.tenant_id AND a.region_id=e.region_id AND a.device_id_hash=e.device_id_hash AND a.rule_version=r.rule_version WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id='${SYSLOG_EVENT_ID}' AND r.result_id='${SYSLOG_RESULT_ID}' AND a.command_id='${SYSLOG_COMMAND_ID}';")"
  python3 - "${JOURNEY_ENV}" "${row}" "${DATA_BASE}" "${HTTP_EVENT_ID}" "${HTTP_RESULT_ID}" "${HTTP_COMMAND_ID}" "${HTTP_DEVICE_ID_HASH}" "${HTTP_ACTION_ID}" <<'PY'
import re
import shlex
import sys
from pathlib import Path

path, row, data_base, http_event, http_result, http_command, http_device, http_action = sys.argv[1:9]
fields = row.split("|")
if len(fields) != 9 or any(not value for value in fields):
    raise SystemExit(f"FAIL 无法生成关联产物，数据库行={row!r}")
tenant, region, event, result, command, device, action, trace, action_state = fields
values = {
    "TENANT_ID": tenant, "REGION_ID": region, "EVENT_ID": event, "RESULT_ID": result,
    "COMMAND_ID": command, "DEVICE_ID": device, "DEVICE_ID_HASH": device,
    "ACTION_ID": action, "TRACE_ID": trace, "ACTION_STATE": action_state,
    "COMMAND_STATE": "SUCCEEDED" if action_state == "EFFECTIVE" else action_state,
    "RULE_ID": "R-DEMO-001", "RULE_VERSION": "1", "DATA_PLANE_URL": data_base,
    "SYSLOG_EVENT_ID": event, "HTTP_PULL_EVENT_ID": http_event,
    "HTTP_PULL_RESULT_ID": http_result, "HTTP_PULL_COMMAND_ID": http_command,
    "HTTP_PULL_DEVICE_ID_HASH": http_device, "HTTP_PULL_ACTION_ID": http_action,
}
for key, value in values.items():
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/@+-]*", value):
        raise SystemExit(f"FAIL {key} 含不可安全导出的字符: {value!r}")
with Path(path).open("w", encoding="utf-8") as handle:
    for key, value in values.items():
        handle.write(f"{key}={shlex.quote(value)}\n")
PY
  echo "PASS 关联产物已写入 ${JOURNEY_ENV}"
}

# 启动真实入口并发送同一 Syslog 报文两次；HTTP fixture 也会被周期重复拉取。
# compose up 可能重建控制面容器，因此规则发布必须在容器稳定后执行。
"${compose[@]}" up -d --build data-plane pull-fixture >/dev/null
wait_health
wait_control_health
publish_mainline_rule
python3 - "${ARTIFACT_DIR}/syslog-message.txt" "${E2E_SYSLOG_PORT:-11514}" <<'PY'
import socket
import sys
from pathlib import Path

payload = Path(sys.argv[1]).read_bytes()
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
    for _ in range(2):
        sock.sendto(payload, ("127.0.0.1", int(sys.argv[2])))
PY

wait_value "两个真实入口事件与重复事件幂等" "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}','${PASS_EVENT_ID}');" "3"
wait_value "重复 Syslog 只生成一个结果" "SELECT count(*) FROM compliance_result WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id='${SYSLOG_EVENT_ID}';" "1"
wait_value "三个唯一结果已投递 Outbox/Kafka" "SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NOT NULL AND payload->>'id' IN ('${SYSLOG_RESULT_ID}','${HTTP_RESULT_ID}','${PASS_RESULT_ID}');" "3"
wait_value "Syslog/HTTP FAIL 生成待审批动作" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND state='CREATED' AND approval_state='PENDING' AND command_id IN ('${SYSLOG_COMMAND_ID}','${HTTP_COMMAND_ID}');" "2"
approve_action "${SYSLOG_ACTION_ID}" true "E2E 审批通过 Syslog 阻断" "approve-syslog-${RUN_ID}" "CHG-E2E-${RUN_ID}"
approve_action "${SYSLOG_ACTION_ID}" true "E2E 审批通过 Syslog 阻断" "approve-syslog-${RUN_ID}" "CHG-E2E-${RUN_ID}" "" "true"
approve_action "${HTTP_ACTION_ID}" true "E2E 审批通过 HTTP Pull 阻断" "approve-http-${RUN_ID}" "CHG-E2E-${RUN_ID}"
wait_value "Syslog/HTTP FAIL 命令回读成功" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND state='EFFECTIVE' AND command_id IN ('${SYSLOG_COMMAND_ID}','${HTTP_COMMAND_ID}');" "2"
wait_value "设备身份已加密持久化" "SELECT count(*) FROM device WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND mac_cipher IS NOT NULL AND mac_hmac IS NOT NULL AND encode(mac_hmac,'hex') IN ('${SYSLOG_DEVICE_ID_HASH}','${HTTP_DEVICE_ID_HASH}','${PASS_DEVICE_ID_HASH}');" "3"
wait_value "成功命令终态审计" "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND action='command.completed' AND resource IN ('${SYSLOG_COMMAND_ID}','${HTTP_COMMAND_ID}');" "2"
wait_value "审批申请与通过审计" "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND action IN ('action.approval.requested','action.approval.approved') AND resource IN ('${SYSLOG_COMMAND_ID}','${HTTP_COMMAND_ID}');" "4"
wait_value "真实事件保留 trace ID" "SELECT count(*) FROM event_record WHERE event_id='${SYSLOG_EVENT_ID}' AND trace_id IS NOT NULL;" "1"

curl -fsS "${DATA_BASE}/api/v1/ingest/stats" > "${ARTIFACT_DIR}/ingest-stats.json"
curl -fsS "${DATA_BASE}/api/v1/detection/stats" > "${ARTIFACT_DIR}/detection-stats.json"
python3 - "${ARTIFACT_DIR}/ingest-stats.json" "${ARTIFACT_DIR}/detection-stats.json" <<'PY'
import json
import sys

ingest = json.load(open(sys.argv[1], encoding="utf-8"))["ingest"]
detection = json.load(open(sys.argv[2], encoding="utf-8"))["detection"]
if ingest["received"] < 4 or ingest["emitted"] < 4:
    raise SystemExit(f"FAIL 真实采集指标不足: {ingest}")
if detection["events_evaluated"] < 4 or detection["results_produced"] < 3 or detection["results_deduplicated"] < 1:
    raise SystemExit(f"FAIL 真实检测/去重指标不足: {detection}")
print(f"PASS 真实入口指标 ingest={ingest} detection={detection}")
PY
write_journey_env

# 被拒绝的审批动作不可生效。
write_single_record DENIED
wait_value "拒绝场景动作待审批" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${DENIED_COMMAND_ID}' AND approval_state='PENDING' AND state='CREATED';" "1"
approve_action "${DENIED_ACTION_ID}" false "E2E 拒绝高风险动作" "approve-denied-${RUN_ID}"
wait_value "被拒绝动作不可生效" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${DENIED_COMMAND_ID}' AND state='REJECTED' AND approval_state='REJECTED';" "1"
wait_value "拒绝审批写入审计" "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND resource='${DENIED_COMMAND_ID}' AND action='action.approval.rejected';" "1"

# 生效窗口到期自动回滚并审计。
write_single_record WINDOW
wait_value "窗口场景动作待审批" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${WINDOW_COMMAND_ID}' AND approval_state='PENDING';" "1"
WINDOW_VALID_UNTIL="$(python3 -c 'from datetime import datetime, timedelta, timezone; print((datetime.now(timezone.utc) + timedelta(seconds=6)).strftime("%Y-%m-%dT%H:%M:%SZ"))')"
approve_action "${WINDOW_ACTION_ID}" true "E2E 审批生效窗口" "approve-window-${RUN_ID}" "CHG-WINDOW-${RUN_ID}" "${WINDOW_VALID_UNTIL}"
wait_value "窗口场景审批后生效" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${WINDOW_COMMAND_ID}' AND state='EFFECTIVE';" "1"
wait_value "生效窗口到期自动回滚" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${WINDOW_COMMAND_ID}' AND state='ROLLED_BACK' AND approval_state='APPROVED';" "1"
wait_value "生效窗口到期审计" "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND resource='${WINDOW_COMMAND_ID}' AND action='action.window.expired';" "1"

# 待审批动作逾期自动失效并审计。
write_single_record EXPIRED
wait_value "逾期场景动作待审批" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${EXPIRED_COMMAND_ID}' AND approval_state='PENDING';" "1"
wait_value "待审批动作逾期自动失效" "SELECT count(*) FROM action WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${EXPIRED_COMMAND_ID}' AND state='REJECTED' AND approval_state='EXPIRED';" "1"
wait_value "审批逾期写入审计" "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND resource='${EXPIRED_COMMAND_ID}' AND action='action.approval.expired';" "1"

# 同一生产装配切换显式模拟策略，验证设备拒绝为持久 FAILED。
# 先重建带故障策略的数据面，再投递记录，避免旧进程在重建窗口内提前成功执行。
restart_dataplane COMMAND_REJECTED false
write_single_record REJECT
wait_value "设备拒绝场景动作待审批" "SELECT count(*) FROM action WHERE command_id='${REJECT_COMMAND_ID}' AND approval_state='PENDING';" "1"
approve_action "${REJECT_ACTION_ID}" true "E2E 审批后触发设备拒绝" "approve-reject-${RUN_ID}" "CHG-REJECT-${RUN_ID}"
wait_value "设备拒绝进入 FAILED" "SELECT count(*) FROM action WHERE command_id='${REJECT_COMMAND_ID}' AND state='FAILED';" "1"
wait_value "设备拒绝写入告警" "SELECT count(*) FROM action_alert WHERE command_id='${REJECT_COMMAND_ID}' AND kind='EXECUTION_FAILED';" "1"
wait_value "FAILED 终态审计" "SELECT count(*) FROM audit_record WHERE resource='${REJECT_COMMAND_ID}' AND action='command.completed' AND result='FAILURE';" "1"
wait_value "处置失败同步为统一告警" "SELECT count(*) FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${REJECT_COMMAND_ID}' AND source='ENFORCEMENT' AND kind='EXECUTION_FAILED' AND state='NEW';" "1"
ALERT_ID="$(query "SELECT alert_id FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${REJECT_COMMAND_ID}' AND kind='EXECUTION_FAILED' LIMIT 1;")"
alert_action "${ALERT_ID}" close "非法关闭 NEW 告警" "alert-close-invalid-${RUN_ID}" 409
alert_action "${ALERT_ID}" ack "VIEWER 越权确认" "alert-viewer-${RUN_ID}" 403 "" "VIEWER"
alert_action "${ALERT_ID}" ack "确认处置告警" "alert-ack-${RUN_ID}" 200 "ACKNOWLEDGED"
alert_action "${ALERT_ID}" escalate "升级值班主管" "alert-escalate-${RUN_ID}" 200 "ESCALATED"
alert_action "${ALERT_ID}" resolve "复核并解决" "alert-resolve-${RUN_ID}" 200 "RESOLVED"
alert_action "${ALERT_ID}" close "关闭告警" "alert-close-${RUN_ID}" 200 "CLOSED"
wait_value "告警生命周期事件完整" "SELECT count(*) FROM alert_event WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND alert_id=(SELECT id FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND alert_id='${ALERT_ID}') AND event_type IN ('CREATED','ACKNOWLEDGED','ESCALATED','RESOLVED','CLOSED');" "5"
wait_value "告警生命周期审计完整" "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND resource='${ALERT_ID}' AND action IN ('alert.created','alert.acknowledged','alert.escalated','alert.resolved','alert.closed');" "5"
wait_value "告警通知发送完成" "SELECT count(*) FROM alert_notification WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND alert_id=(SELECT id FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND alert_id='${ALERT_ID}') AND state='SENT';" "5"

# 回读持续缺少目标项，编排必须补偿并进入 ROLLED_BACK。
restart_dataplane "" true
write_single_record MISMATCH
wait_value "回读不一致场景动作待审批" "SELECT count(*) FROM action WHERE command_id='${MISMATCH_COMMAND_ID}' AND approval_state='PENDING';" "1"
approve_action "${MISMATCH_ACTION_ID}" true "E2E 审批后触发回读不一致" "approve-mismatch-${RUN_ID}" "CHG-MISMATCH-${RUN_ID}"
wait_value "回读不一致进入 ROLLED_BACK" "SELECT count(*) FROM action WHERE command_id='${MISMATCH_COMMAND_ID}' AND state='ROLLED_BACK';" "1"
wait_value "回读不一致写入回滚告警" "SELECT count(*) FROM action_alert WHERE command_id='${MISMATCH_COMMAND_ID}' AND kind='ROLLED_BACK';" "1"
wait_value "ROLLED_BACK 终态审计" "SELECT count(*) FROM audit_record WHERE resource='${MISMATCH_COMMAND_ID}' AND action='command.completed';" "1"
wait_value "回读不一致同步为对账告警" "SELECT count(*) FROM alert WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND command_id='${MISMATCH_COMMAND_ID}' AND source='RECONCILIATION' AND kind='READBACK_MISMATCH' AND state='NEW';" "1"
curl -fsS "${DATA_BASE}/api/v1/enforcement/stats" > "${ARTIFACT_DIR}/mismatch-stats.json"
python3 - "${ARTIFACT_DIR}/mismatch-stats.json" <<'PY'
import json
import sys
stats = json.load(open(sys.argv[1], encoding="utf-8"))["enforcement"]
if stats["rolled_back"] < 1 or stats["reconciliation_differences"] < 1:
    raise SystemExit(f"FAIL 回读对账指标不足: {stats}")
print(f"PASS 回读对账指标 {stats}")
PY

# 第一次超时后杀死进程，等待重试到期再启动；启动恢复必须完成第二次尝试。
restart_dataplane TIMEOUT false 2s 2
write_single_record RECOVERY
wait_value "恢复场景动作待审批" "SELECT count(*) FROM action WHERE command_id='${RECOVERY_COMMAND_ID}' AND approval_state='PENDING';" "1"
approve_action "${RECOVERY_ACTION_ID}" true "E2E 审批后触发超时恢复" "approve-recovery-${RUN_ID}" "CHG-RECOVERY-${RUN_ID}"
wait_value "超时命令进入可恢复 RETRYING" "SELECT count(*) FROM action WHERE command_id='${RECOVERY_COMMAND_ID}' AND state='RETRYING' AND attempts=1;" "1"
"${compose[@]}" kill -s KILL data-plane >/dev/null
sleep 3
restart_dataplane TIMEOUT false 2s 2
wait_value "重启 RecoverPendingInScope 完成重试" "SELECT count(*) FROM action WHERE command_id='${RECOVERY_COMMAND_ID}' AND state='FAILED' AND attempts=2;" "1"
wait_value "恢复后的 FAILED 终态审计" "SELECT count(*) FROM audit_record WHERE resource='${RECOVERY_COMMAND_ID}' AND action='command.completed' AND result='FAILURE';" "1"

# 留给并行 UI 测试一个无故障的真实数据面，关联 ID 仍指向上述 Syslog/HTTP 成功样本。
restart_dataplane "" false
write_journey_env
echo "PASS 真实 Syslog + HTTP Pull 主链全部通过；journey.env=${JOURNEY_ENV}"
