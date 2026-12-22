#!/usr/bin/env bash
# Kubernetes staging 控制面/数据面 Pod 真实重启恢复 smoke：规则状态、持久数据与审计链保持。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${E2E_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/staging}"
NAMESPACE="${NAMESPACE:-tcgp-staging}"
TENANT_ID="${DETECTION_TENANT_ID:-11111111-1111-4111-8111-111111111111}"
REGION_ID="${REGION_ID:-22222222-2222-4222-8222-222222222222}"
CONTROL_DEPLOYMENT="${STAGING_CONTROL_PLANE_DEPLOYMENT:-tcgp-control-plane}"
DATA_DEPLOYMENT="${STAGING_DATA_PLANE_DEPLOYMENT:-tcgp-data-plane}"
PULL_FIXTURE_DEPLOYMENT="${STAGING_PULL_FIXTURE_DEPLOYMENT:-pull-fixture}"
POSTGRES_POD="${STAGING_POSTGRES_POD:-postgres-0}"
ROLLOUT_TIMEOUT="${ROLLOUT_TIMEOUT:-240s}"
WAIT_ATTEMPTS="${WAIT_ATTEMPTS:-120}"

cd "${ROOT_DIR}"
mkdir -p "${ARTIFACT_DIR}"
for tool in kubectl python3; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL ${tool} 未安装，无法执行 staging 恢复 smoke" >&2
    exit 1
  }
done

export NAMESPACE TENANT_ID REGION_ID CONTROL_DEPLOYMENT DATA_DEPLOYMENT PULL_FIXTURE_DEPLOYMENT

cluster_get_data() {
  kubectl -n "${NAMESPACE}" exec "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- \
    python -c "import sys, urllib.request; print(urllib.request.urlopen('http://tcgp-data-plane:8081${1}', timeout=3).read().decode())"
}

cluster_api_control() {
  local method="$1" path="$2" roles="${3:-ADMIN}" body="${4:-}"
  kubectl -n "${NAMESPACE}" exec -i "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- \
    python - "${method}" "${path}" "${roles}" "${TENANT_ID}" "${REGION_ID}" "${body}" <<'PY'
import json
import sys
import urllib.error
import urllib.request

method, path, roles, tenant, region, body = sys.argv[1:7]
headers = {
    "X-Tenant-Id": tenant,
    "X-Region-Id": region,
    "X-Roles": roles,
    "X-User-Id": "staging-recovery",
    "X-Request-Id": "staging-recovery-smoke",
}
data = None
if body:
    headers["Content-Type"] = "application/json"
    data = body.encode("utf-8")
request = urllib.request.Request("http://tcgp-control-plane:8080" + path, data=data, method=method, headers=headers)
try:
    with urllib.request.urlopen(request, timeout=10) as response:
        print(response.read().decode("utf-8"))
except urllib.error.HTTPError as error:
    print(error.read().decode("utf-8", "replace"))
    raise SystemExit(f"FAIL staging 控制面接口 {path} 返回 HTTP {error.code}")
PY
}

wait_data_health() {
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if cluster_get_data /api/v1/health >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL 数据面重启后健康检查超时" >&2
  return 1
}

wait_control_health() {
  for ((attempt = 0; attempt < WAIT_ATTEMPTS; attempt++)); do
    if kubectl -n "${NAMESPACE}" exec "deployment/${PULL_FIXTURE_DEPLOYMENT}" -- \
      python -c "import urllib.request; urllib.request.urlopen('http://tcgp-control-plane:8080/api/v1/health', timeout=3).read()" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.5
  done
  echo "FAIL 控制面重启后健康检查超时" >&2
  return 1
}

query_data() {
  kubectl -n "${NAMESPACE}" exec -i "${POSTGRES_POD}" -- \
    sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U tcgp -d tcgp_data -Atqc "$1"' -- "$1"
}

db_counts() {
  query_data "SELECT (SELECT count(*) FROM event_record), (SELECT count(*) FROM compliance_result), (SELECT count(*) FROM action), (SELECT count(*) FROM audit_record), (SELECT count(*) FROM outbox WHERE published_at IS NULL);"
}

assert_chain_valid() {
  local report
  report="$(cluster_api_control GET /api/v1/audit:verify ADMIN)"
  python3 - "${report}" <<'PY'
import json
import sys

report = json.loads(sys.argv[1])
if report.get("valid") is not True:
    raise SystemExit(f"FAIL 审计链校验失败: {report}")
sources = sorted(chain.get("source") for chain in report.get("chains", []))
if sources != ["control-plane", "data-plane"]:
    raise SystemExit(f"FAIL 审计链来源不完整: {sources}")
for chain in report["chains"]:
    if chain.get("valid") is not True:
        raise SystemExit(f"FAIL 审计链异常: {chain}")
print(f"PASS 双链校验通过: sources={sources} lengths={[chain.get('length') for chain in report['chains']]}")
PY
}

assert_runtime_reachable() {
  local runtime
  runtime="$(cluster_api_control GET /api/v1/bff/runtime ADMIN)"
  python3 - "${runtime}" <<'PY'
import json
import sys

runtime = json.loads(sys.argv[1])
if runtime.get("dataPlaneReachable") is not True or runtime.get("partial") is not False:
    raise SystemExit(f"FAIL 控制面 Pod 无法实际查询区域数据面: {runtime}")
control = runtime.get("controlPlane", {})
data = runtime.get("dataPlane", {})
if control.get("status") != "UP" or data.get("health", {}).get("status") != "UP":
    raise SystemExit(f"FAIL 运行页聚合状态异常: {runtime}")
print(f"PASS 控制面 Pod 实际查询区域数据面 dataPlaneReachable=true partial=false rulesTotal={control.get('metrics', {}).get('rulesTotal')}")
PY
}

echo "== 前置健康与基线数据"
wait_control_health
wait_data_health
assert_runtime_reachable
assert_chain_valid
BEFORE_COUNTS="$(db_counts)"
echo "PASS 重启前数据库计数 events/results/actions/audits/outbox_pending=${BEFORE_COUNTS}"
RELEASE_BEFORE="$(cluster_api_control GET /api/v1/rules:releases ADMIN)"
python3 - "${RELEASE_BEFORE}" <<'PY'
import json
import sys

releases = json.loads(sys.argv[1])
items = releases if isinstance(releases, list) else releases.get("items", releases.get("releases", []))
if not items:
    raise SystemExit(f"FAIL 控制面重启前没有规则发布记录: {releases}")
print(f"PASS 控制面规则发布记录存在: count={len(items)}")
PY

echo "== 重启控制面 Pod"
kubectl -n "${NAMESPACE}" rollout restart "deployment/${CONTROL_DEPLOYMENT}" >/dev/null
kubectl -n "${NAMESPACE}" rollout status "deployment/${CONTROL_DEPLOYMENT}" --timeout="${ROLLOUT_TIMEOUT}" >/dev/null
wait_control_health
sleep 2
assert_runtime_reachable
assert_chain_valid
RELEASE_AFTER="$(cluster_api_control GET /api/v1/rules:releases ADMIN)"
python3 - "${RELEASE_BEFORE}" "${RELEASE_AFTER}" <<'PY'
import json
import sys

before = json.loads(sys.argv[1])
after = json.loads(sys.argv[2])
items_before = before if isinstance(before, list) else before.get("items", before.get("releases", []))
items_after = after if isinstance(after, list) else after.get("items", after.get("releases", []))
if len(items_after) < len(items_before) or not items_after:
    raise SystemExit(f"FAIL 控制面重启后规则发布记录丢失: before={len(items_before)} after={len(items_after)}")
rule_ids_after = {item.get("ruleId") for item in items_after}
if "R-STAGING-001" not in rule_ids_after:
    raise SystemExit(f"FAIL 控制面重启后缺少 R-STAGING-001: {rule_ids_after}")
print(f"PASS 控制面重启后规则发布状态保留: count={len(items_after)}")
PY

echo "== 重启数据面 Pod"
BEFORE_DATA_COUNTS="$(db_counts)"
kubectl -n "${NAMESPACE}" rollout restart "deployment/${DATA_DEPLOYMENT}" >/dev/null
kubectl -n "${NAMESPACE}" rollout status "deployment/${DATA_DEPLOYMENT}" --timeout="${ROLLOUT_TIMEOUT}" >/dev/null
wait_data_health
AFTER_DATA_COUNTS="$(db_counts)"
python3 - "${BEFORE_DATA_COUNTS}" "${AFTER_DATA_COUNTS}" <<'PY'
import sys

before = [int(value) for value in sys.argv[1].split("|")]
after = [int(value) for value in sys.argv[2].split("|")]
events_b, results_b, actions_b, audits_b, pending_b = before
events_a, results_a, actions_a, audits_a, pending_a = after
if events_a < events_b or results_a < results_b or actions_a < actions_b or audits_a < audits_b:
    raise SystemExit(f"FAIL 数据面重启后持久数据减少: before={before} after={after}")
if pending_a != 0:
    raise SystemExit(f"FAIL 数据面重启后 Outbox 未发布积压: pending={pending_a}")
print(f"PASS 数据面重启后持久数据保持: before={before} after={after}")
PY
assert_runtime_reachable
assert_chain_valid
cluster_get_data /api/v1/enforcement/stats > "${ARTIFACT_DIR}/recovery-enforcement-stats.json"
echo "PASS staging 控制面/数据面 Pod 重启恢复 smoke 全部通过"
