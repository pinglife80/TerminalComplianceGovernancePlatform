#!/usr/bin/env bash
# 真实 OIDC 登录 E2E：启动开发 Compose 内的 Keycloak 测试 IdP、控制面与前端，
# 通过 Playwright 驱动真实浏览器完成 OIDC Authorization Code + PKCE 登录/登出。
# 仅用于本地/CI 开发测试；生产仍要求企业 IdP（ADR-0006）。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${ROOT_DIR}/deploy/compose/docker-compose.dev.yml"
COMPOSE_PROJECT="${OIDC_E2E_PROJECT:-tcgp-oidc-e2e}"
FRONTEND_PORT="${OIDC_E2E_FRONTEND_PORT:-25173}"
CONTROL_PORT="${OIDC_E2E_CONTROL_PORT:-28090}"
KEYCLOAK_PORT="${OIDC_E2E_KEYCLOAK_PORT:-28091}"
ARTIFACT_DIR="${ROOT_DIR}/.artifacts/oidc-e2e"

for tool in docker pnpm node curl; do
  if ! command -v "${tool}" >/dev/null 2>&1; then
    echo "FAIL 缺少 ${tool}，无法执行 OIDC 登录 E2E" >&2
    exit 1
  fi
done

mkdir -p "${ARTIFACT_DIR}"
export DEV_FRONTEND_PORT="${FRONTEND_PORT}"
export DEV_CONTROL_PORT="${CONTROL_PORT}"
export DEV_KEYCLOAK_PORT="${KEYCLOAK_PORT}"
compose=(docker compose -p "${COMPOSE_PROJECT}" -f "${COMPOSE_FILE}")

cleanup() {
  local rc=$?
  trap - EXIT
  if [[ ${rc} -ne 0 ]]; then
    "${compose[@]}" logs --no-color >"${ARTIFACT_DIR}/compose-failure.log" 2>&1 || true
  fi
  "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  exit "${rc}"
}
trap cleanup EXIT

wait_http() {
  local description="$1" url="$2" attempts="${3:-60}"
  for ((i = 0; i < attempts; i++)); do
    if curl -fsS --max-time 3 "${url}" >/dev/null 2>&1; then
      echo "PASS ${description}: ${url}"
      return 0
    fi
    sleep 2
  done
  echo "FAIL ${description} 超时: ${url}" >&2
  return 1
}

echo "==> 启动 Keycloak 测试 IdP、控制面与前端（隔离项目 ${COMPOSE_PROJECT}）"
"${compose[@]}" up -d --build keycloak control-plane frontend

wait_http "Keycloak realm 发现文档" \
  "http://127.0.0.1:${KEYCLOAK_PORT}/realms/tcgp/.well-known/openid-configuration" 90
wait_http "控制面健康检查" "http://127.0.0.1:${CONTROL_PORT}/api/v1/health" 60
wait_http "前端健康检查" "http://127.0.0.1:${FRONTEND_PORT}/healthz" 60

echo "==> 运行 Playwright 真实 OIDC 登录 E2E"
WEB_OIDC_E2E_URL="http://localhost:${FRONTEND_PORT}" \
  pnpm --dir "${ROOT_DIR}/frontend" exec playwright test \
  --config=../tests/web/playwright.oidc.config.ts

echo "PASS OIDC 登录 E2E 全部通过"
