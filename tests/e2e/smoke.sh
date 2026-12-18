#!/usr/bin/env bash
# 最小冒烟：验证控制面与数据面健康端点。可用环境变量覆盖地址。
set -euo pipefail

CONTROL_URL="${CONTROL_URL:-http://localhost:8080/api/v1/health}"
DATA_URL="${DATA_URL:-http://localhost:8081/api/v1/health}"
ATTEMPTS="${ATTEMPTS:-10}"
SLEEP_SECONDS="${SLEEP_SECONDS:-2}"

fail() {
  echo "FAIL $1" >&2
  exit 1
}

check() {
  local name="$1" url="$2" expected="$3"
  local body
  for attempt in $(seq 1 "${ATTEMPTS}"); do
    if body="$(curl -fsS --max-time 5 "${url}" 2>/dev/null)"; then
      if grep -q "\"status\":\"${expected}\"" <<<"${body}"; then
        echo "PASS ${name} ${url}"
        return 0
      fi
    fi
    sleep "${SLEEP_SECONDS}"
  done
  fail "${name} 未在 ${ATTEMPTS} 次尝试内返回 status=${expected}（${url}）"
}

if ! command -v curl >/dev/null 2>&1; then
  echo "SKIP curl 未安装，无法执行冒烟"
  exit 0
fi

check "control-plane" "${CONTROL_URL}" "UP"
check "data-plane" "${DATA_URL}" "UP"
echo "PASS 冒烟全部通过"
