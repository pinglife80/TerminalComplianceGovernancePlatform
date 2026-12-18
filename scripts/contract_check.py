#!/usr/bin/env python3
"""契约基础校验：仅依赖 Python 标准库，供 make contract-check 与 CI 调用。

校验范围：
- contracts/openapi/*.yaml|*.yml  OpenAPI 3.0 基本结构与必要字段
- contracts/proto/*.proto          proto3 语法声明与 package
- contracts/events/*.json          JSON 合法性、$schema 与 CloudEvents 必要属性
"""

from __future__ import annotations

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CONTRACTS = ROOT / "contracts"

errors: list[str] = []


def check_openapi(path: Path) -> None:
    text = path.read_text(encoding="utf-8")
    if not text.startswith("openapi: 3."):
        errors.append(f"{path}: 缺少 openapi: 3.x 声明")
    for key in ("info:", "paths:", "components:"):
        if key not in text:
            errors.append(f"{path}: 缺少必要字段 {key}")
    if "operationId" not in text:
        errors.append(f"{path}: 至少需要一个 operationId")


def check_proto(path: Path) -> None:
    text = path.read_text(encoding="utf-8")
    if 'syntax = "proto3";' not in text:
        errors.append(f'{path}: 缺少 syntax = "proto3";')
    if "package " not in text:
        errors.append(f"{path}: 缺少 package 声明")


def check_event(path: Path) -> None:
    try:
        doc = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        errors.append(f"{path}: JSON 解析失败 {exc}")
        return
    if not isinstance(doc, dict):
        errors.append(f"{path}: 根节点必须是对象")
        return
    if "$schema" not in doc:
        errors.append(f"{path}: 缺少 $schema")
    if "properties" not in doc and "$ref" not in doc:
        errors.append(f"{path}: 既无 properties 也无 $ref")


def main() -> int:
    if not CONTRACTS.is_dir():
        errors.append("contracts/ 目录不存在")
    else:
        openapi = sorted(list(CONTRACTS.glob("openapi/*.yaml")) + list(CONTRACTS.glob("openapi/*.yml")))
        protos = sorted(CONTRACTS.glob("proto/*.proto"))
        events = sorted(CONTRACTS.glob("events/*.json"))
        for path in openapi:
            check_openapi(path)
        for path in protos:
            check_proto(path)
        for path in events:
            check_event(path)
        total = len(openapi) + len(protos) + len(events)
        if total == 0:
            errors.append("contracts/ 下未找到任何契约文件")

    if errors:
        for err in errors:
            print(f"FAIL {err}")
        return 1
    print(f"PASS 契约基础校验通过（{len(openapi)} OpenAPI / {len(protos)} Proto / {len(events)} Event）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
