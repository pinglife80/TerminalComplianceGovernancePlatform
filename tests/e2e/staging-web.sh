#!/usr/bin/env bash
# Kubernetes staging Web 真实浏览器 smoke：
# - 真实主链旅程对已部署前端（经 port-forward）执行；
# - 六页五态/axe/安全含 OIDC 会话 mock，需 Vite dev 服务的会话回退语义，按 CI 同口径对本地 dev 服务执行。
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
ARTIFACT_DIR="${E2E_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/staging}"
WEB_BASE_URL="${WEB_BASE_URL:?WEB_BASE_URL 必填，例如 http://127.0.0.1:18082}"
WEB_STATES_BASE_URL="${WEB_STATES_BASE_URL:-http://127.0.0.1:18173}"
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
export BFF_PROXY_TARGET="${BFF_PROXY_TARGET:-${CONTROL_BASE:-http://127.0.0.1:18080}}"
unset CI

echo "==> staging Web 真实主链旅程（已部署前端）"
pnpm --dir frontend test:e2e:journey

echo "==> staging Web 六页五态/axe/安全（本地 dev 服务，含 OIDC 会话 mock）"
WEB_BASE_URL="${WEB_STATES_BASE_URL}" pnpm --dir frontend test:e2e:states

echo "PASS staging Web Playwright 旅程与五态回归通过"
