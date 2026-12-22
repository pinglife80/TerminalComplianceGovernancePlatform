#!/usr/bin/env bash
# staging 完整核心旅程入口；任一检查失败都会阻断发布。
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
CONTROL_BASE="${CONTROL_BASE:?CONTROL_BASE 必填，例如 http://127.0.0.1:18080}"
DATA_BASE="${DATA_BASE:?DATA_BASE 必填，例如 http://127.0.0.1:18081}"
WEB_BASE_URL="${WEB_BASE_URL:?WEB_BASE_URL 必填，例如 http://127.0.0.1:18082}"
NAMESPACE="${NAMESPACE:-tcgp-staging}"
KUBE_CONTEXT="${KUBE_CONTEXT:-}"
STAGING_MAINLINE_SMOKE_CMD="${STAGING_MAINLINE_SMOKE_CMD:-bash ${ROOT_DIR}/tests/e2e/staging-journey.sh}"
AUTHORIZATION_SMOKE_CMD="${AUTHORIZATION_SMOKE_CMD:-bash ${ROOT_DIR}/tests/e2e/staging-auth.sh}"
WEB_SMOKE_CMD="${WEB_SMOKE_CMD:-bash ${ROOT_DIR}/tests/e2e/staging-web.sh}"
RECOVERY_SMOKE_CMD="${RECOVERY_SMOKE_CMD:-bash ${ROOT_DIR}/tests/e2e/staging-recovery.sh}"

CONTROL_URL="${CONTROL_URL:-${CONTROL_BASE}/api/v1/health}"
DATA_URL="${DATA_URL:-${DATA_BASE}/api/v1/health}"
WEB_URL="${WEB_URL:-${WEB_BASE_URL}}"
export CONTROL_BASE DATA_BASE WEB_BASE_URL CONTROL_URL DATA_URL WEB_URL NAMESPACE KUBE_CONTEXT

echo "==> 真实主链 smoke"
bash -c "${STAGING_MAINLINE_SMOKE_CMD}"

echo "==> 授权 smoke"
bash -c "${AUTHORIZATION_SMOKE_CMD}"

echo "==> Web smoke"
bash -c "${WEB_SMOKE_CMD}"

echo "==> 恢复 smoke"
bash -c "${RECOVERY_SMOKE_CMD}"

echo "PASS staging 真实主链、授权、Web 与恢复 smoke 全部通过"
