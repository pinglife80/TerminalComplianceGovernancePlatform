#!/usr/bin/env bash
# 行为基线离线训练/注册包装脚本（FR-AI-02、G-09）。
# 调用 tcgp_algorithm.trainer 读取训练配置并写入注册表，校验输出包含 checksum、
# HMAC 签名、状态与指标；支持 --skip-existing / --publish 透传给 trainer。
# 用法：BEHAVIOR_REGISTRY_DIR=/var/lib/tcgp/algorithm/registry \
#       BEHAVIOR_SIGNING_KEY_FILE=/run/secrets/behavior_signing_key \
#       bash scripts/algorithm/train-behavior-baseline.sh --input algorithm/examples/behavior-training.json
set -euo pipefail

ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)"
ALGORITHM_DIR="${ALGORITHM_DIR:-${ROOT_DIR}/algorithm}"
PYTHON_BIN="${PYTHON_BIN:-python3}"

if [[ -z "${BEHAVIOR_REGISTRY_DIR:-}" ]]; then
  echo "FAIL: 缺少 BEHAVIOR_REGISTRY_DIR（模型注册表持久目录）" >&2
  exit 1
fi
if [[ -z "${BEHAVIOR_SIGNING_KEY:-}" ]]; then
  if [[ -n "${BEHAVIOR_SIGNING_KEY_FILE:-}" && -s "${BEHAVIOR_SIGNING_KEY_FILE}" ]]; then
    BEHAVIOR_SIGNING_KEY="$(tr -d '\r\n' < "${BEHAVIOR_SIGNING_KEY_FILE}")"
    export BEHAVIOR_SIGNING_KEY
  else
    echo "FAIL: 缺少 BEHAVIOR_SIGNING_KEY 或非空 BEHAVIOR_SIGNING_KEY_FILE" >&2
    exit 1
  fi
fi

output="$(cd "${ALGORITHM_DIR}" && PYTHONPATH="${ALGORITHM_DIR}/src${PYTHONPATH:+:${PYTHONPATH}}" \
  "${PYTHON_BIN}" -m tcgp_algorithm.trainer "$@")"
printf '%s\n' "${output}"

"${PYTHON_BIN}" - "${output}" <<'PY'
import json
import sys

payload = json.loads(sys.argv[1])
required = ("name", "version", "checksum", "signature", "status", "metrics")
missing = [key for key in required if not payload.get(key)]
if missing:
    raise SystemExit(f"FAIL: 训练输出缺少字段：{', '.join(missing)}")
if not str(payload["signature"]).startswith("hmac-sha256:"):
    raise SystemExit("FAIL: 模型产物签名格式非法")
if not isinstance(payload["metrics"], dict) or not payload["metrics"]:
    raise SystemExit("FAIL: 训练输出缺少指标记录")
if payload.get("published") and not payload.get("routing"):
    raise SystemExit("FAIL: 发布结果缺少路由信息")
PY
