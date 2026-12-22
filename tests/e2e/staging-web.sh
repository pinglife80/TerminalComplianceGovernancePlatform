#!/usr/bin/env bash
# Kubernetes staging Web 真实浏览器 smoke：对已部署前端执行六页旅程与五态/axe/安全回归。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${E2E_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/staging}"
WEB_BASE_URL="${WEB_BASE_URL:?WEB_BASE_URL 必填，例如 http://127.0.0.1:18082}"
JOURNEY_ENV="${JOURNEY_ENV:-${ARTIFACT_DIR}/journey.env}"

cd "${ROOT_DIR}"
for tool in pnpm node; do
  command -v "${tool}" >/dev/null 2>&1 || {
    echo "FAIL 缺少 ${tool}，无法执行 staging Web Playwright 回归" >&2
    exit 1
  }
done
if [[ ! -f "${JOURNEY_ENV}" ]]; then
  echo "FAIL 缺少真实主链产物 ${JOURNEY_ENV}，请先执行 staging 主链 smoke" >&2
  exit 1
fi

# 复用已部署前端，不让 Playwright 在目标端口启动本地开发服务器。
export WEB_BASE_URL JOURNEY_ENV
unset CI

echo "==> staging Web 真实主链旅程"
pnpm --dir frontend test:e2e:journey

echo "==> staging Web 六页五态/axe/安全"
pnpm --dir frontend test:e2e:states

echo "PASS staging Web Playwright 旅程与五态回归通过"
