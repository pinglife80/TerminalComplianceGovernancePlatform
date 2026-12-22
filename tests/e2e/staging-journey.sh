#!/usr/bin/env bash
# Kubernetes staging 真实 Syslog + HTTP Pull 主链：检测、Outbox/Kafka、命令、回读、审计与重启恢复。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${E2E_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/staging}"
JOURNEY_ENV="${JOURNEY_ENV:-${ARTIFACT_DIR}/journey.env}"
RECORDS_FILE="${ARTIFACT_DIR}/http-records.json"
NAMESPACE="${NAMESPACE:-tcgp-staging}"
CONTROL_BASE="${CONTROL_BASE:-}"
DATA_BASE="${DATA_BASE:-}"
TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
RULE_FILE="${STAGING_RULE_FILE:-${ROOT_DIR}/deploy/helm/tcgp/files/rules/R-STAGING-001.json}"
DATA_PLANE_DEPLOYMENT="${STAGING_DATA_PLANE_DEPLOYMENT:-tcgp-data-plane}"
PULL_FIXTURE_DEPLOYMENT="${STAGING_PULL_FIXTURE_DEPLOYMENT:-pull-fixture}"
POSTGRES_POD="${STAGING_POSTGRES_POD:-postgres-0}"
WAIT_ATTEMPTS="${WAIT_ATTEMPTS:-120}"
ROLLOUT_TIMEOUT="${ROLLOUT_TIMEOUT:-180s}"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
for tool in kubectl python3 curl; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL ${tool} 未安装，无法执行 staging 主链 E2E" >&2
    exit 1
  }
done

PF_PIDS=()
cleanup() {
  for pid in "${PF_PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
  kubectl -n "${NAMESPACE}" set env "deployment/${DATA_PLANE_DEPLOYMENT}" \
    ENFORCEMENT_SIMULATOR_FAULT- \
    ENFORCEMENT_SIMULATOR_READBACK_MISMATCH- \
    ENFORCEMENT_SIMULATOR_FAULT_TIMES- \
    ENFORCEMENT_MAX_ATTEMPTS- \
    ENFORCEMENT_BACKOFF- >/dev/null 2>&1 || true
}
trap cleanup EXIT

if [[ -z "${CONTROL_BASE}" ]]; then
  kubectl -n "${NAMESPACE}" port-forward svc/tcgp-control-plane 18080:8080 >"${ARTIFACT_DIR}/pf-control.log" 2>&1 &
  PF_PIDS+=("$!")
  CONTROL_BASE="http://127.0.0.1:18080"
fi
if [[ -z "${DATA_BASE}" ]]; then
  kubectl -n "${NAMESPACE}" port-forward svc/tcgp-data-plane 18081:8081 >"${ARTIFACT_DIR}/pf-data.log" 2>&1 &
  PF_PIDS+=("$!")
  DATA_BASE="http://127.0.0.1:18081"
fi
export CONTROL_BASE DATA_BASE

RUN_ID="$(date +%Y%m%d%H%M%S)-$$"
export RUN_ID TENANT_ID REGION_ID ARTIFACT_DIR

cluster_get_data() {
  local path="$1"
  kubectl -n "${NAMESPACE}" exec "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- \
    python -c "import sys, urllib.request; print(urllib.request.urlopen('http://tcgp-data-plane:8081${path}', timeout=3).read().decode())"
}

cluster_get_control() {
  local path="$1"
  kubectl -n "${NAMESPACE}" exec "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- \
    python -c "import sys, urllib.request; print(urllib.request.urlopen('http://tcgp-control-plane:8080${path}', timeout=3).read().decode())"
}

wait_health() {
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if cluster_get_data /api/v1/health >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL data-plane 健康检查超时 (cluster service)" >&2
  return 1
}

wait_control_health() {
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if curl -fsS --max-time 2 "${CONTROL_BASE}/api/v1/health" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL control-plane 健康检查超时 (${CONTROL_BASE})" >&2
  return 1
}

query() {
  kubectl -n "${NAMESPACE}" exec -i "${POSTGRES_POD}" -- \
    sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U tcgp -d tcgp_data -Atqc "$1"' -- "$1"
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
  kubectl -n "${NAMESPACE}" logs "deployment/${DATA_PLANE_DEPLOYMENT}" --tail=120 >&2 || true
  exit 1
}

wait_rollout() {
  kubectl -n "${NAMESPACE}" rollout status "deployment/${DATA_PLANE_DEPLOYMENT}" --timeout="${ROLLOUT_TIMEOUT}" >/dev/null
  wait_health
}

approve_action() {
  local action_id="$1" approved="$2" note="$3" key="$4" change_ticket="${5:-}"
  python3 - "${CONTROL_BASE}" "${TENANT_ID}" "${REGION_ID}" "${action_id}" "${approved}" "${note}" "${key}" "${change_ticket}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

base, tenant, region, action_id, approved, note, key, change_ticket = sys.argv[1:9]
payload = {"approved": approved.lower() == "true", "note": note}
if change_ticket:
    payload["changeTicket"] = change_ticket
request = urllib.request.Request(
    base + "/api/v1/actions/" + action_id + ":approve",
    data=json.dumps(payload).encode("utf-8"),
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "staging-approval-e2e",
        "X-Request-Id": "staging-approve-" + key,
        "Idempotency-Key": key,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL staging 审批失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if approved.lower() == "true" and body.get("approvalState") != "APPROVED":
    raise SystemExit(f"FAIL staging 审批未通过: {body}")
if approved.lower() != "true" and body.get("approvalState") != "REJECTED":
    raise SystemExit(f"FAIL staging 拒绝状态异常: {body}")
print(f"PASS staging 审批 action={action_id} approved={approved} state={body.get('state')}")
PY
}

action_id_for_event() {
  query "SELECT a.action_id FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE a.tenant_id='${TENANT_ID}' AND a.region_id='${REGION_ID}' AND e.event_id='$1' LIMIT 1;"
}

set_dataplane_env() {
  local args=()
  while (($# > 0)); do
    args+=("$1")
    shift
  done
  kubectl -n "${NAMESPACE}" set env "deployment/${DATA_PLANE_DEPLOYMENT}" "${args[@]}" >/dev/null
  wait_rollout
}

clear_dataplane_fault_env() {
  kubectl -n "${NAMESPACE}" set env "deployment/${DATA_PLANE_DEPLOYMENT}" \
    ENFORCEMENT_SIMULATOR_FAULT- \
    ENFORCEMENT_SIMULATOR_READBACK_MISMATCH- \
    ENFORCEMENT_SIMULATOR_FAULT_TIMES- \
    ENFORCEMENT_MAX_ATTEMPTS- \
    ENFORCEMENT_BACKOFF- >/dev/null
  wait_rollout
}

publish_mainline_rule() {
  python3 - "${CONTROL_BASE}" "${RULE_FILE}" "${TENANT_ID}" "${REGION_ID}" "${RUN_ID}" <<'PY'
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
payload = json.dumps({"rule": rule, "samples": samples, "approvalId": "AP-STAGING-E2E"}).encode("utf-8")
request = urllib.request.Request(
    base + "/api/v1/rules:release",
    data=payload,
    method="POST",
    headers={
        "Content-Type": "application/json",
        "X-Tenant-Id": tenant,
        "X-Region-Id": region,
        "X-Roles": "ADMIN",
        "X-User-Id": "staging-e2e",
        "X-Request-Id": "staging-rule-" + run_id,
        "Idempotency-Key": "staging-rule-release-" + run_id,
    },
)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        body = json.loads(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    raise SystemExit(f"FAIL 规则发布失败 HTTP {error.code}: {error.read().decode('utf-8', 'replace')}")
if body.get("ruleId") != rule["id"]:
    raise SystemExit(f"FAIL 规则发布响应缺少 {rule['id']}: {body}")
if body.get("status") not in ("DISTRIBUTING", "ACTIVE"):
    raise SystemExit(f"FAIL 规则发布未进入下发状态: {body}")
print(f"PASS staging 规则发布 {rule['id']} status={body.get('status')} desiredVersion={body.get('desiredVersion')}")
PY
}

set_fixture_records() {
  local records_file="$1"
  local encoded
  encoded="$(base64 -w0 "${records_file}")"
  kubectl -n "${NAMESPACE}" exec -i "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- python - "${encoded}" <<'PY'
import base64
import sys
import urllib.request

data = base64.b64decode(sys.argv[1])
request = urllib.request.Request(
    "http://127.0.0.1:9000/records",
    data=data,
    method="POST",
    headers={"Content-Type": "application/json"},
)
with urllib.request.urlopen(request, timeout=5) as response:
    print("PASS staging HTTP Pull fixture 更新记录:", response.read().decode())
PY
}

send_syslog_message() {
  local message_file="$1"
  local encoded
  encoded="$(base64 -w0 "${message_file}")"
  kubectl -n "${NAMESPACE}" exec -i "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- python - "${encoded}" <<'PY'
import base64
import socket
import sys

payload = base64.b64decode(sys.argv[1])
with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as sock:
    for _ in range(2):
        sock.sendto(payload, ("tcgp-data-plane", 5514))
print("PASS staging Syslog UDP 已重复投递 2 次")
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
    "source": "http-pull-staging",
    "mac": mac,
    "ip": "192.0.2.41",
    "hostname": "scenario-staging",
    "fields": {"device.type": "storage", "device.authorized": False, "event.type": "usb.insert"},
}
Path(path).write_text(json.dumps([record]), encoding="utf-8")
PY
  set_fixture_records "${RECORDS_FILE}"
}

write_journey_env() {
  local row
  row="$(query "SELECT e.tenant_id, e.region_id, e.event_id, r.result_id, a.command_id, encode(e.device_id_hash, 'hex'), a.action_id, e.trace_id, a.state FROM event_record e JOIN compliance_result r ON r.tenant_id=e.tenant_id AND r.region_id=e.region_id AND r.event_id=e.event_id JOIN action a ON a.tenant_id=e.tenant_id AND a.region_id=e.region_id AND a.device_id_hash=e.device_id_hash AND a.rule_version=r.rule_version WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id='${SYSLOG_EVENT_ID}' AND r.result_id='${SYSLOG_RESULT_ID}' AND a.command_id='${SYSLOG_COMMAND_ID}';")"
  python3 - "${JOURNEY_ENV}" "${row}" "${DATA_BASE}" "${HTTP_EVENT_ID}" "${HTTP_RESULT_ID}" "${HTTP_COMMAND_ID}" "${HTTP_DEVICE_ID_HASH}" "${HTTP_ACTION_ID}" "${RULE_FILE}" <<'PY'
import json
import re
import shlex
import sys
from pathlib import Path

path, row, data_base, http_event, http_result, http_command, http_device, http_action, rule_file = sys.argv[1:10]
fields = row.split("|")
if len(fields) != 9 or any(not value for value in fields):
    raise SystemExit(f"FAIL 无法生成关联产物，数据库行={row!r}")
tenant, region, event, result, command, device, action, trace, action_state = fields
rule_id = json.loads(Path(rule_file).read_text(encoding="utf-8"))["id"]
values = {
    "TENANT_ID": tenant,
    "REGION_ID": region,
    "EVENT_ID": event,
    "RESULT_ID": result,
    "COMMAND_ID": command,
    "DEVICE_ID": device,
    "DEVICE_ID_HASH": device,
    "ACTION_ID": action,
    "TRACE_ID": trace,
    "ACTION_STATE": action_state,
    "COMMAND_STATE": "SUCCEEDED" if action_state == "EFFECTIVE" else action_state,
    "RULE_ID": rule_id,
    "RULE_VERSION": "1",
    "DATA_PLANE_URL": data_base,
    "SYSLOG_EVENT_ID": event,
    "HTTP_PULL_EVENT_ID": http_event,
    "HTTP_PULL_RESULT_ID": http_result,
    "HTTP_PULL_COMMAND_ID": http_command,
    "HTTP_PULL_DEVICE_ID_HASH": http_device,
    "HTTP_PULL_ACTION_ID": http_action,
    "AUDIT_RESOURCE": command,
}
for key, value in values.items():
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._:/@+-]*", str(value)):
        raise SystemExit(f"FAIL {key} 含不可安全导出的字符: {value!r}")
with Path(path).open("w", encoding="utf-8") as handle:
    for key, value in values.items():
        handle.write(f"{key}={shlex.quote(str(value))}\n")
PY
  echo "PASS staging 关联产物已写入 ${JOURNEY_ENV}"
}

wait_control_health
wait_health
clear_dataplane_fault_env

# 生成派生身份与事件；实际 device_id_hash/result_id 在数据库交互后写回 journey.env。
python3 - "${ARTIFACT_DIR}" <<'PY'
import hashlib
import json
import os
import shlex
from datetime import datetime, timezone
from pathlib import Path

root = Path(os.environ["ARTIFACT_DIR"])
run_id = os.environ["RUN_ID"]


def mac_for(label):
    raw = bytearray(hashlib.sha256(f"{run_id}:{label}".encode()).digest()[:6])
    raw[0] &= 0xFC
    return ":".join(f"{value:02x}" for value in raw)


values = {}
for label in ("syslog", "http", "pass", "reject", "mismatch", "recovery"):
    prefix = label.upper()
    values[f"{prefix}_EVENT_ID"] = f"{label}-{run_id}"
    values[f"{prefix}_MAC"] = mac_for(label)
with (root / "ids.env").open("w", encoding="utf-8") as handle:
    for key, value in values.items():
        handle.write(f"{key}={shlex.quote(value)}\n")

now = datetime.now(timezone.utc).isoformat().replace("+00:00", "Z")
syslog = (
    f"<134>1 {now} storage-staging usb 1 ID47 "
    f'[tcgp@32473 event_id="{values["SYSLOG_EVENT_ID"]}" mac="{values["SYSLOG_MAC"]}" '
    f'ip="192.0.2.40" hostname="storage-staging" device.type="storage" '
    f'device.authorized="false" event.type="usb.insert"] unauthorized USB insert'
)
(root / "syslog-message.txt").write_text(syslog, encoding="utf-8")


def record(prefix, authorized="false"):
    return {
        "event_id": values[f"{prefix}_EVENT_ID"],
        "time": now,
        "source": "http-pull-staging",
        "mac": values[f"{prefix}_MAC"],
        "ip": "192.0.2.41",
        "hostname": f"{prefix.lower()}-staging",
        "fields": {
            "device.type": "storage",
            "device.authorized": authorized == "true",
            "event.type": "usb.insert",
        },
    }


(root / "http-records.json").write_text(
    json.dumps([record("HTTP"), record("PASS", "true")]), encoding="utf-8")
PY
# shellcheck disable=SC1091
source "${ARTIFACT_DIR}/ids.env"

publish_mainline_rule
set_fixture_records "${RECORDS_FILE}"
send_syslog_message "${ARTIFACT_DIR}/syslog-message.txt"

wait_value "两个真实入口事件与重复事件幂等" \
  "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}','${PASS_EVENT_ID}');" "3"
wait_value "重复 Syslog 只生成一个结果" \
  "SELECT count(*) FROM compliance_result WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id='${SYSLOG_EVENT_ID}';" "1"
wait_value "三个唯一结果已投递 Outbox/Kafka" \
  "SELECT count(*) FROM outbox WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND published_at IS NOT NULL AND payload->'data'->>'event_id' IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}','${PASS_EVENT_ID}');" "3"
wait_value "Syslog/HTTP FAIL 生成待审批动作" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version WHERE a.tenant_id='${TENANT_ID}' AND a.region_id='${REGION_ID}' AND r.verdict='FAIL' AND r.event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}') AND a.state='CREATED' AND a.approval_state='PENDING';" "2"
approve_action "$(action_id_for_event "${SYSLOG_EVENT_ID}")" true "staging 审批通过 Syslog 阻断" "staging-approve-syslog-${RUN_ID}" "CHG-STAGING-${RUN_ID}"
approve_action "$(action_id_for_event "${HTTP_EVENT_ID}")" true "staging 审批通过 HTTP Pull 阻断" "staging-approve-http-${RUN_ID}" "CHG-STAGING-${RUN_ID}"
wait_value "Syslog/HTTP FAIL 命令回读成功" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version WHERE a.tenant_id='${TENANT_ID}' AND a.region_id='${REGION_ID}' AND r.verdict='FAIL' AND r.event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}') AND a.state='EFFECTIVE';" "2"
wait_value "设备身份已加密持久化" \
  "SELECT count(DISTINCT d.id) FROM device d JOIN event_record e ON e.tenant_id=d.tenant_id AND e.region_id=d.region_id AND e.device_id_hash=d.mac_hmac WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}','${PASS_EVENT_ID}') AND d.mac_cipher IS NOT NULL AND d.mac_hmac IS NOT NULL;" "3"
wait_value "成功命令终态审计" \
  "SELECT count(*) FROM audit_record ar JOIN action a ON a.command_id=ar.resource WHERE ar.tenant_id='${TENANT_ID}' AND ar.region_id='${REGION_ID}' AND ar.action='command.completed' AND a.tenant_id='${TENANT_ID}' AND a.region_id='${REGION_ID}' AND ar.resource IN (SELECT a2.command_id FROM action a2 JOIN compliance_result r ON r.tenant_id=a2.tenant_id AND r.region_id=a2.region_id AND r.device_id_hash=a2.device_id_hash AND r.rule_version=a2.rule_version WHERE r.event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}'));" "2"
wait_value "审批申请与通过审计" \
  "SELECT count(*) FROM audit_record ar WHERE ar.tenant_id='${TENANT_ID}' AND ar.region_id='${REGION_ID}' AND ar.action IN ('action.approval.requested','action.approval.approved') AND ar.resource IN (SELECT a2.command_id FROM action a2 JOIN compliance_result r ON r.tenant_id=a2.tenant_id AND r.region_id=a2.region_id AND r.device_id_hash=a2.device_id_hash AND r.rule_version=a2.rule_version WHERE r.event_id IN ('${SYSLOG_EVENT_ID}','${HTTP_EVENT_ID}'));" "4"
wait_value "真实事件保留 trace ID" \
  "SELECT count(*) FROM event_record WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND event_id='${SYSLOG_EVENT_ID}' AND trace_id IS NOT NULL;" "1"

cluster_get_data /api/v1/ingest/stats > "${ARTIFACT_DIR}/ingest-stats.json"
cluster_get_data /api/v1/detection/stats > "${ARTIFACT_DIR}/detection-stats.json"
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

SYSLOG_ROW="$(query "SELECT r.result_id, a.command_id, encode(e.device_id_hash, 'hex'), a.action_id FROM event_record e JOIN compliance_result r ON r.tenant_id=e.tenant_id AND r.region_id=e.region_id AND r.event_id=e.event_id JOIN action a ON a.tenant_id=e.tenant_id AND a.region_id=e.region_id AND a.device_id_hash=e.device_id_hash AND a.rule_version=r.rule_version WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id='${SYSLOG_EVENT_ID}';")"
HTTP_ROW="$(query "SELECT r.result_id, a.command_id, encode(e.device_id_hash, 'hex'), a.action_id FROM event_record e JOIN compliance_result r ON r.tenant_id=e.tenant_id AND r.region_id=e.region_id AND r.event_id=e.event_id JOIN action a ON a.tenant_id=e.tenant_id AND a.region_id=e.region_id AND a.device_id_hash=e.device_id_hash AND a.rule_version=r.rule_version WHERE e.tenant_id='${TENANT_ID}' AND e.region_id='${REGION_ID}' AND e.event_id='${HTTP_EVENT_ID}';")"
IFS='|' read -r SYSLOG_RESULT_ID SYSLOG_COMMAND_ID SYSLOG_DEVICE_ID_HASH SYSLOG_ACTION_ID <<<"${SYSLOG_ROW}"
IFS='|' read -r HTTP_RESULT_ID HTTP_COMMAND_ID HTTP_DEVICE_ID_HASH HTTP_ACTION_ID <<<"${HTTP_ROW}"
if [[ -z "${SYSLOG_RESULT_ID}" || -z "${HTTP_RESULT_ID}" ]]; then
  echo "FAIL 无法解析 Syslog/HTTP 主链关联 ID" >&2
  exit 1
fi
write_journey_env

# 设备拒绝：真实生产装配切换模拟策略后重建 Pod，验证持久 FAILED 与告警/审计。
set_dataplane_env \
  ENFORCEMENT_SIMULATOR_FAULT=COMMAND_REJECTED \
  ENFORCEMENT_SIMULATOR_READBACK_MISMATCH=false \
  ENFORCEMENT_MAX_ATTEMPTS=3 \
  ENFORCEMENT_BACKOFF=100ms
write_single_record REJECT
wait_value "设备拒绝场景动作待审批" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${REJECT_EVENT_ID}' AND a.approval_state='PENDING';" "1"
approve_action "$(action_id_for_event "${REJECT_EVENT_ID}")" true "staging 审批后触发设备拒绝" "staging-approve-reject-${RUN_ID}" "CHG-STAGING-${RUN_ID}"
wait_value "设备拒绝进入 FAILED" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${REJECT_EVENT_ID}' AND a.state='FAILED';" "1"
wait_value "设备拒绝写入告警" \
  "SELECT count(*) FROM action_alert al WHERE al.tenant_id='${TENANT_ID}' AND al.region_id='${REGION_ID}' AND al.kind='EXECUTION_FAILED' AND al.command_id IN (SELECT a.command_id FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${REJECT_EVENT_ID}');" "1"
wait_value "FAILED 终态审计" \
  "SELECT count(*) FROM audit_record ar WHERE ar.tenant_id='${TENANT_ID}' AND ar.region_id='${REGION_ID}' AND ar.action='command.completed' AND ar.resource IN (SELECT a.command_id FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${REJECT_EVENT_ID}');" "1"

# 回读持续缺少目标项，编排补偿并进入 ROLLED_BACK。
set_dataplane_env \
  ENFORCEMENT_SIMULATOR_FAULT= \
  ENFORCEMENT_SIMULATOR_READBACK_MISMATCH=true \
  ENFORCEMENT_MAX_ATTEMPTS=3 \
  ENFORCEMENT_BACKOFF=100ms
write_single_record MISMATCH
wait_value "回读不一致场景动作待审批" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${MISMATCH_EVENT_ID}' AND a.approval_state='PENDING';" "1"
approve_action "$(action_id_for_event "${MISMATCH_EVENT_ID}")" true "staging 审批后触发回读不一致" "staging-approve-mismatch-${RUN_ID}" "CHG-STAGING-${RUN_ID}"
wait_value "回读不一致进入 ROLLED_BACK" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${MISMATCH_EVENT_ID}' AND a.state='ROLLED_BACK';" "1"
wait_value "回读不一致写入回滚告警" \
  "SELECT count(*) FROM action_alert al WHERE al.tenant_id='${TENANT_ID}' AND al.region_id='${REGION_ID}' AND al.kind='ROLLED_BACK' AND al.command_id IN (SELECT a.command_id FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${MISMATCH_EVENT_ID}');" "1"
cluster_get_data /api/v1/enforcement/stats > "${ARTIFACT_DIR}/mismatch-stats.json"
python3 - "${ARTIFACT_DIR}/mismatch-stats.json" <<'PY'
import json
import sys

stats = json.load(open(sys.argv[1], encoding="utf-8"))["enforcement"]
if stats["rolled_back"] < 1 or stats["reconciliation_differences"] < 1:
    raise SystemExit(f"FAIL 回读对账指标不足: {stats}")
print(f"PASS 回读对账指标 {stats}")
PY

# 超时命令进入 RETRYING 后删除数据面 Pod 模拟崩溃，新 Pod 启动后 RecoverPending 完成重试。
set_dataplane_env \
  ENFORCEMENT_SIMULATOR_FAULT=TIMEOUT \
  ENFORCEMENT_SIMULATOR_READBACK_MISMATCH=false \
  ENFORCEMENT_MAX_ATTEMPTS=2 \
  ENFORCEMENT_BACKOFF=2s
write_single_record RECOVERY
wait_value "恢复场景动作待审批" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${RECOVERY_EVENT_ID}' AND a.approval_state='PENDING';" "1"
approve_action "$(action_id_for_event "${RECOVERY_EVENT_ID}")" true "staging 审批后触发超时恢复" "staging-approve-recovery-${RUN_ID}" "CHG-STAGING-${RUN_ID}"
wait_value "超时命令进入可恢复 RETRYING" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${RECOVERY_EVENT_ID}' AND a.state='RETRYING' AND a.attempts=1;" "1"
kubectl -n "${NAMESPACE}" delete pod -l \
  "app.kubernetes.io/name=tcgp,app.kubernetes.io/instance=${DATA_PLANE_DEPLOYMENT},tcgp.io/role=data-plane,tcgp.io/component=application" \
  --wait=false >/dev/null
wait_rollout
wait_value "Pod 重启后 RecoverPending 完成重试" \
  "SELECT count(*) FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${RECOVERY_EVENT_ID}' AND a.state='FAILED' AND a.attempts=2;" "1"
wait_value "恢复后的 FAILED 终态审计" \
  "SELECT count(*) FROM audit_record ar WHERE ar.tenant_id='${TENANT_ID}' AND ar.region_id='${REGION_ID}' AND ar.action='command.completed' AND ar.resource IN (SELECT a.command_id FROM action a JOIN compliance_result r ON r.tenant_id=a.tenant_id AND r.region_id=a.region_id AND r.device_id_hash=a.device_id_hash AND r.rule_version=a.rule_version JOIN event_record e ON e.tenant_id=r.tenant_id AND e.region_id=r.region_id AND e.event_id=r.event_id WHERE e.event_id='${RECOVERY_EVENT_ID}');" "1"

clear_dataplane_fault_env
write_journey_env
echo "PASS staging 真实 Syslog + HTTP Pull 主链与 Pod 重启恢复全部通过；journey.env=${JOURNEY_ENV}"
