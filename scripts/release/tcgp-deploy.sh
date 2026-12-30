#!/usr/bin/env bash
# TCGP 五形态 one-stop 部署入口（A/B/C/D/E）：preflight → configure → deploy → verify（自动验证+访问摘要）。
# 说明与参数：bash scripts/release/tcgp-deploy.sh --help / --topology <形态> --explain
# 退出码：0 成功；1 部署/验证 FAIL；2 用法/profile/预检/配置错误。
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
exec python3 "${SCRIPT_DIR}/tcgp_deploy.py" "$@"
