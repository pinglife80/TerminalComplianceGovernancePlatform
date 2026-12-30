#!/usr/bin/env bash
# TCGP 部署后统一验证入口：输出 PASS/FAIL/SKIP/MANUAL、verify-report.json 与 access.txt。
# 用法：bash scripts/release/verify-deployment.sh --topology <形态> [--role <角色>] --profile <profile.env>
# 退出码：0 无 FAIL；1 存在 FAIL；2 用法/profile 校验错误。
set -euo pipefail
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
exec python3 "${SCRIPT_DIR}/verify_deployment.py" "$@"
