#!/usr/bin/env bash
# E2E 演示旅程：违规事件 → 检测 → 阻断 → 回读 → 审计可见。
# 依赖 demo 模式的控制面与数据面（make smoke 前先启动本地环境）。
set -euo pipefail

CONTROL_BASE="${CONTROL_BASE:-http://localhost:8080}"
DATA_BASE="${DATA_BASE:-http://localhost:8081}"
TIMEOUT_SECONDS="${TIMEOUT_SECONDS:-20}"
STATS_ATTEMPTS="${STATS_ATTEMPTS:-20}"
LOG_DIR="${E2E_LOG_DIR:-tests/e2e/logs}"
LOG_FILE="${LOG_DIR}/journey-$(date +%Y%m%d-%H%M%S).log"

mkdir -p "${LOG_DIR}"

log() {
  printf '%s\n' "$*" | tee -a "${LOG_FILE}"
}

if ! command -v curl >/dev/null 2>&1; then
  echo "SKIP curl 未安装，无法执行 E2E 旅程"
  exit 0
fi
if ! command -v python3 >/dev/null 2>&1; then
  echo "FAIL python3 未安装，无法断言结构化结果" >&2
  exit 1
fi

log "E2E journey log: ${LOG_FILE}"

FAILURES=0

assert_report() {
  local file="$1" expected_state="$2" expected_readback="$3"
  python3 - "${file}" "${expected_state}" "${expected_readback}" <<'PY'
import json
import sys

path, expected_state, expected_readback = sys.argv[1:4]
try:
    with open(path, encoding="utf-8") as handle:
        report = json.load(handle)
except Exception as error:  # noqa: BLE001 - 脚本需要明确失败原因
    print(f"FAIL 结果不是合法 JSON: {error}", file=sys.stderr)
    raise SystemExit(1)

problems = []
if report.get("status") != "PASS":
    problems.append(f"status={report.get('status')!r} error={report.get('error')!r}")
if report.get("action_state") != expected_state:
    problems.append(f"action_state={report.get('action_state')!r} want={expected_state!r}")
if report.get("readback") != expected_readback:
    problems.append(f"readback={report.get('readback')!r} want={expected_readback!r}")
if report.get("audit_visible") is not True:
    problems.append("audit_visible 不为 true")
for step in report.get("steps", []):
    if step.get("status") != "PASS":
        problems.append(f"step {step.get('name')}: {step.get('detail')}")

if problems:
    print("FAIL " + "; ".join(problems), file=sys.stderr)
    raise SystemExit(1)

print(
    f"status=PASS state={report['action_state']} "
    f"readback={report['readback']} attempts={report.get('attempts')} "
    f"duration_ms={report.get('duration_ms')}"
)
PY
}

run_case() {
  local name="$1" failure="$2" expected_state="$3" expected_readback="$4"
  local url="${DATA_BASE}/api/v1/demo/journey"
  if [[ -n "${failure}" ]]; then
    url="${url}?failure=${failure}"
  fi

  local body_file http_code
  body_file="$(mktemp)"
  http_code="$(curl -sS --max-time "${TIMEOUT_SECONDS}" -o "${body_file}" -w '%{http_code}' \
    -X POST "${url}" 2>>"${LOG_FILE}")" || http_code="000"

  {
    echo "=== ${name} http=${http_code} url=${url}"
    cat "${body_file}"
    echo
  } >>"${LOG_FILE}"

  local summary
  if summary="$(assert_report "${body_file}" "${expected_state}" "${expected_readback}" 2>&1)"; then
    log "PASS ${name} ${summary} http=${http_code}"
  else
    log "FAIL ${name} http=${http_code} ${summary}"
    FAILURES=$((FAILURES + 1))
  fi
  rm -f "${body_file}"
}

run_case "happy" "" "SUCCEEDED" "MATCHED"
run_case "command-rejected" "command_rejected" "FAILED" "MISMATCH"
run_case "readback-mismatch" "readback_mismatch" "ROLLED_BACK" "MISMATCH"

if [[ "${FAILURES}" -ne 0 ]]; then
  echo "FAIL E2E 旅程 ${FAILURES} 个用例失败，完整日志：${LOG_FILE}" >&2
  exit 1
fi

stats_file="$(mktemp)"
stats_ok=false
stats_message="FAIL 无法读取检测统计"
for ((attempt = 0; attempt < STATS_ATTEMPTS; attempt++)); do
  if curl -fsS --max-time "${TIMEOUT_SECONDS}" "${DATA_BASE}/api/v1/detection/stats" -o "${stats_file}"; then
    if stats_message="$(python3 - "${stats_file}" <<'PY'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as handle:
    stats = json.load(handle)["detection"]
if stats.get("results_produced", 0) < 3 or stats.get("outbox_published", 0) < 3:
    raise SystemExit(f"FAIL 检测/Outbox 计数不足: {stats}")
print(f"PASS Runtime 持久化与 Outbox 投递计数: produced={stats['results_produced']} published={stats['outbox_published']}")
PY
)"; then
      stats_ok=true
      break
    fi
  fi
  sleep 1
done
rm -f "${stats_file}"

if [[ "${stats_ok}" != true ]]; then
  echo "${stats_message}" >&2
  exit 1
fi
echo "${stats_message}"

echo "PASS E2E 旅程全部通过，完整日志：${LOG_FILE}"
