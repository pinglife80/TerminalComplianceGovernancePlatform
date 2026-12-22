#!/usr/bin/env bash
# Kubernetes staging 真实授权 smoke：租户/区域上下文、角色矩阵、L3 明文授权与审计。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${E2E_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/staging}"
NAMESPACE="${NAMESPACE:-tcgp-staging}"
CONTROL_BASE="${CONTROL_BASE:-}"
TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
POSTGRES_POD="${STAGING_POSTGRES_POD:-postgres-0}"
WAIT_ATTEMPTS="${WAIT_ATTEMPTS:-60}"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
for tool in kubectl python3; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL ${tool} 未安装，无法执行 staging 授权 smoke" >&2
    exit 1
  }
done

PF_PIDS=()
cleanup() {
  for pid in "${PF_PIDS[@]}"; do
    kill "${pid}" 2>/dev/null || true
  done
}
trap cleanup EXIT

if [[ -z "${CONTROL_BASE}" ]]; then
  kubectl -n "${NAMESPACE}" port-forward svc/tcgp-control-plane 18080:8080 >"${ARTIFACT_DIR}/pf-control-auth.log" 2>&1 &
  PF_PIDS+=("$!")
  CONTROL_BASE="http://127.0.0.1:18080"
fi
export CONTROL_BASE TENANT_ID REGION_ID NAMESPACE

for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
  if curl -fsS --max-time 2 "${CONTROL_BASE}/api/v1/health" >/dev/null 2>&1; then
    break
  fi
  sleep 0.5
done

query_data() {
  kubectl -n "${NAMESPACE}" exec -i "${POSTGRES_POD}" -- \
    sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U tcgp -d tcgp_data -Atqc "$1"' -- "$1"
}

query_control() {
  kubectl -n "${NAMESPACE}" exec -i "${POSTGRES_POD}" -- \
    sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U tcgp -d tcgp_control -Atqc "$1"' -- "$1"
}

DEVICE_ID_HASH="$(query_data "SELECT encode(device_id_hash, 'hex') FROM compliance_result WHERE tenant_id='${TENANT_ID}' AND region_id='${REGION_ID}' AND verdict='FAIL' ORDER BY created_at DESC LIMIT 1;")"
if [[ ! "${DEVICE_ID_HASH}" =~ ^[0-9a-f]{64}$ ]]; then
  echo "FAIL 未在区域库找到真实 FAIL 设备哈希，无法验证 L3 授权" >&2
  exit 1
fi
export DEVICE_ID_HASH

python3 - <<'PY'
import json
import os
import urllib.error
import urllib.request

base = os.environ["CONTROL_BASE"]
tenant = os.environ["TENANT_ID"]
region = os.environ["REGION_ID"]
device = os.environ["DEVICE_ID_HASH"]


def request(method, path, roles="ADMIN", body=None, include_context=True, include_roles=True):
    headers = {"X-User-Id": "staging-auth", "X-Request-Id": "staging-auth-smoke"}
    if include_context:
        headers["X-Tenant-Id"] = tenant
        headers["X-Region-Id"] = region
    if include_roles and roles is not None:
        headers["X-Roles"] = roles
    data = None
    if body is not None:
        headers["Content-Type"] = "application/json"
        headers["Idempotency-Key"] = "staging-auth-" + path.replace("/", "-") + "-" + (roles or "none")
        data = json.dumps(body).encode("utf-8")
    req = urllib.request.Request(base + path, data=data, method=method, headers=headers)
    try:
        with urllib.request.urlopen(req, timeout=10) as response:
            return response.status, response.read().decode("utf-8")
    except urllib.error.HTTPError as error:
        return error.code, error.read().decode("utf-8", "replace")


def expect(description, result, status, code=None):
    actual_status, body = result
    if actual_status != status:
        raise SystemExit(f"FAIL {description}: HTTP {actual_status} want {status} body={body[:400]}")
    if code is not None and code not in body:
        raise SystemExit(f"FAIL {description}: 缺少错误码 {code} body={body[:400]}")
    print(f"PASS {description}: HTTP {actual_status}" + (f" code={code}" if code else ""))


expect("缺少租户上下文被拒绝", request("GET", "/api/v1/rules:releases", include_context=False), 422, "TENANT_CONTEXT_REQUIRED")
expect("非法角色被拒绝", request("GET", "/api/v1/rules:releases", roles="ROOT"), 422, "ROLE_INVALID")
expect("缺少角色不能读取规则", request("GET", "/api/v1/rules:releases", include_roles=False), 403, "PERMISSION_DENIED")
expect("VIEWER 可只读规则发布", request("GET", "/api/v1/rules:releases", roles="VIEWER"), 200)
expect("VIEWER 不可发布规则", request("POST", "/api/v1/rules:release", roles="VIEWER", body={}), 403, "PERMISSION_DENIED")
expect("OPERATOR 不可发布规则", request("POST", "/api/v1/rules:release", roles="OPERATOR", body={}), 403, "PERMISSION_DENIED")
expect("AUDITOR 不可发布规则", request("POST", "/api/v1/rules:release", roles="AUDITOR", body={}), 403, "PERMISSION_DENIED")
expect("VIEWER 不可查看 L3 明文", request("GET", f"/api/v1/devices/{device}/sensitive?field=hostname", roles="VIEWER"), 403, "PERMISSION_DENIED")
expect("AUDITOR 不可查看 L3 明文", request("GET", f"/api/v1/devices/{device}/sensitive?field=hostname", roles="AUDITOR"), 403, "PERMISSION_DENIED")
expect("OPERATOR 非法字段被拒绝", request("GET", f"/api/v1/devices/{device}/sensitive?field=ssn", roles="OPERATOR"), 422, "VAL_422")

status, body = request("GET", f"/api/v1/devices/{device}/sensitive?field=hostname", roles="OPERATOR")
if status != 200:
    raise SystemExit(f"FAIL OPERATOR 查看 L3 明文失败: HTTP {status} body={body[:400]}")
revealed = json.loads(body)
if not revealed.get("value") or revealed.get("auditRecorded") is not True or revealed.get("auditStatus") != "PERSISTED":
    raise SystemExit(f"FAIL L3 明文响应缺少值或审计落盘标记: {revealed}")
print(f"PASS OPERATOR 经服务端授权查看 L3 明文并落盘审计: field={revealed.get('field')} auditStatus={revealed.get('auditStatus')}")

status, body = request("GET", "/api/v1/audit:verify", roles="ADMIN")
if status != 200:
    raise SystemExit(f"FAIL 审计链校验失败: HTTP {status} body={body[:400]}")
report = json.loads(body)
if report.get("valid") is not True or not report.get("chains"):
    raise SystemExit(f"FAIL 审计链校验未通过: {report}")
print(f"PASS 双链校验通过: chains={[chain.get('source') for chain in report['chains']]}")
PY

REVEAL_AUDIT_COUNT="$(query_control "SELECT count(*) FROM audit_record WHERE tenant_id='${TENANT_ID}' AND action='device.sensitive.reveal' AND resource='device:${DEVICE_ID_HASH}' AND decision='ALLOW';")"
if [[ "${REVEAL_AUDIT_COUNT}" -lt 1 ]]; then
  echo "FAIL 控制面未记录 device.sensitive.reveal 审计（count=${REVEAL_AUDIT_COUNT}）" >&2
  exit 1
fi
echo "PASS 控制面 L3 明文查看审计记录存在: count=${REVEAL_AUDIT_COUNT}"
echo "PASS staging 授权 smoke 全部通过"
