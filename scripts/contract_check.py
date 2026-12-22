#!/usr/bin/env python3
"""契约深度校验，供 make contract-check 与 CI 调用。

默认行为：
- OpenAPI：结构、operationId、路径参数、错误模型、3xx 重定向 Location 声明、L3 字段边界；安装
  openapi-spec-validator 时再做官方规范校验。
- Proto：proto3、包名与目录一致、枚举零值、字段号唯一与保留段、import 完整性；
  安装 buf 时再执行 buf lint。
- 事件：JSON Schema 元校验、CloudEvents 必填字段、device_id_hash 与 L3 边界。

缺少可选工具时降级为提示；设置 STRICT=1 或 --strict 时视为失败。
"""

from __future__ import annotations

import argparse
import json
import re
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CONTRACTS = ROOT / "contracts"
PROTO_ROOT = CONTRACTS / "proto"

try:
    import yaml
except ImportError:  # pragma: no cover - 取决于运行环境
    yaml = None

try:
    from openapi_spec_validator import validate as validate_openapi
except ImportError:  # pragma: no cover
    validate_openapi = None

try:
    from jsonschema import Draft202012Validator
except ImportError:  # pragma: no cover
    Draft202012Validator = None

errors: list[str] = []
notes: list[str] = []
strict = False
seen_operation_ids: dict[str, str] = {}
PLAINTEXT_FIELDS = re.compile(r"^(mac|macAddress|ip|ipAddress|hostname|username)$", re.I)
HTTP_METHODS = ("get", "post", "put", "patch", "delete")


def fail(message: str) -> None:
    errors.append(message)


def missing_tool(tool: str) -> None:
    message = f"{tool} 未安装，深度校验未执行"
    if strict:
        fail(message)
    else:
        notes.append(f"SKIP {message}")


def load_yaml(path: Path):
    if yaml is None:
        missing_tool("PyYAML")
        return None
    try:
        return yaml.safe_load(path.read_text(encoding="utf-8"))
    except yaml.YAMLError as exc:
        fail(f"{path}: YAML 解析失败 {exc}")
        return None


def resolve_ref(spec: dict, ref: str):
    if not ref.startswith("#/"):
        return None
    target = spec
    for part in ref[2:].split("/"):
        if not isinstance(target, dict) or part not in target:
            return None
        target = target[part]
    return target


def walk_properties(schema, path: str = ""):
    if isinstance(schema, dict):
        for name, value in schema.get("properties", {}).items():
            yield f"{path}.{name}" if path else name, name
            yield from walk_properties(value, f"{path}.{name}" if path else name)
        for key in ("items", "additionalProperties"):
            if isinstance(schema.get(key), dict):
                yield from walk_properties(schema[key], path)
        for value in schema.get("allOf", []):
            yield from walk_properties(value, path)


def is_error_schema(spec: dict, schema: dict) -> bool:
    ref = schema.get("$ref", "")
    if "error.yaml#/Error" in ref:
        return True
    if ref.startswith("#/"):
        schema = resolve_ref(spec, ref) or {}
    required = set(schema.get("required") or [])
    properties = schema.get("properties") or {}
    if not {"code", "message", "details", "traceId", "retryable"}.issubset(required):
        return False
    details = properties.get("details", {})
    item = details.get("items", {})
    if item.get("$ref", "").startswith("#/"):
        item = resolve_ref(spec, item["$ref"]) or {}
    item_required = set(item.get("required") or [])
    return {"field", "reason"}.issubset(item_required)


def is_redirect_code(code) -> bool:
    return str(code).startswith("3")


def is_success_code(code) -> bool:
    return str(code).startswith("2") or is_redirect_code(code)


def check_openapi(path: Path) -> None:
    spec = load_yaml(path)
    if spec is None:
        return
    if not isinstance(spec, dict):
        fail(f"{path}: 根节点必须是对象")
        return

    version = str(spec.get("openapi", ""))
    if not version.startswith("3."):
        fail(f"{path}: 缺少 openapi: 3.x 声明")

    info = spec.get("info")
    if not isinstance(info, dict) or not info.get("title") or not info.get("version"):
        fail(f"{path}: info.title 与 info.version 必填")

    paths = spec.get("paths")
    if not isinstance(paths, dict) or not paths:
        fail(f"{path}: paths 不能为空")
        return

    components = spec.get("components")
    if not isinstance(components, dict):
        fail(f"{path}: 缺少 components")
        components = {}

    if validate_openapi is None:
        missing_tool("openapi-spec-validator")
    else:
        try:
            validate_openapi(spec, base_uri=path.parent.as_uri() + "/")
        except Exception as exc:  # noqa: BLE001 - 校验器异常类型不稳定
            fail(f"{path}: OpenAPI 规范校验失败 {exc}")

    security = spec.get("security")
    if not security:
        fail(f"{path}: 顶层需声明 security")

    for route, item in paths.items():
        if not isinstance(item, dict):
            fail(f"{path}: 路径 {route} 定义非法")
            continue
        if not route.startswith("/api/v1/"):
            fail(f"{path}: 路径 {route} 必须位于 /api/v1 下")
        path_params = set(re.findall(r"{([^}]+)}", route))
        for method in HTTP_METHODS:
            operation = item.get(method)
            if not isinstance(operation, dict):
                continue
            where = f"{path}: {method.upper()} {route}"
            operation_id = operation.get("operationId")
            if not operation_id:
                fail(f"{where} 缺少 operationId")
            elif operation_id in seen_operation_ids:
                fail(f"{where} operationId {operation_id} 与 {seen_operation_ids[operation_id]} 重复")
            else:
                seen_operation_ids[operation_id] = where

            if not operation.get("tags"):
                fail(f"{where} 缺少 tags")

            responses = operation.get("responses")
            if not isinstance(responses, dict) or not responses:
                fail(f"{where} 缺少 responses")
            else:
                if not any(is_success_code(code) for code in responses):
                    fail(f"{where} 缺少 2xx/3xx 成功响应")
                for code, response in responses.items():
                    if is_redirect_code(code):
                        if not isinstance(response, dict):
                            fail(f"{where} 重定向响应 {code} 定义非法")
                            continue
                        if "$ref" in response:
                            response = resolve_ref(spec, response["$ref"]) or {}
                        headers = response.get("headers") or {}
                        if not any(str(name).lower() == "location" for name in headers):
                            fail(f"{where} 重定向响应 {code} 必须声明 Location 头")
                        continue
                    if not str(code).startswith("4"):
                        continue
                    if not isinstance(response, dict):
                        fail(f"{where} 响应 {code} 定义非法")
                        continue
                    if "$ref" in response:
                        response = resolve_ref(spec, response["$ref"]) or {}
                    schema = (
                        response.get("content", {})
                        .get("application/json", {})
                        .get("schema", {})
                    )
                    if not is_error_schema(spec, schema):
                        fail(
                            f"{where} 响应 {code} 必须复用 components/error.yaml#/Error "
                            "或完整内联同一错误模型"
                        )

            parameters = []
            for raw in (item.get("parameters") or []) + (operation.get("parameters") or []):
                if "$ref" in raw:
                    resolved = resolve_ref(spec, raw["$ref"])
                    if resolved is None:
                        fail(f"{where} 参数引用无法解析 {raw['$ref']}")
                        continue
                    parameters.append(resolved)
                else:
                    parameters.append(raw)

            header_names = {
                p.get("name") for p in parameters if isinstance(p, dict) and p.get("in") == "header"
            }
            if method == "post" and "Idempotency-Key" not in header_names:
                fail(f"{where} 写操作必须声明 Idempotency-Key")

            declared_path = {
                p.get("name")
                for p in parameters
                if isinstance(p, dict) and p.get("in") == "path"
            }
            for name in path_params - declared_path:
                fail(f"{where} 路径参数 {name} 未在 parameters 中声明")

    for schema in (components.get("schemas") or {}).values():
        for dotted, name in walk_properties(schema):
            if PLAINTEXT_FIELDS.match(name):
                fail(f"{path}: 字段 {dotted} 疑似 L3 明文，契约只允许 Hash/Cipher 字段")


def iter_blocks(text: str, keyword: str):
    pattern = re.compile(rf"\b{keyword}\s+(\w+)\s*\{{")
    pos = 0
    while True:
        match = pattern.search(text, pos)
        if not match:
            return
        index = match.end() - 1
        depth = 0
        while index < len(text):
            if text[index] == "{":
                depth += 1
            elif text[index] == "}":
                depth -= 1
                if depth == 0:
                    break
            index += 1
        if depth != 0:
            fail(f"proto 花括号未闭合，起始于 {match.group(0).split()[0]} {match.group(1)}")
            return
        yield match.group(1), text[match.end() : index]
        pos = index + 1


def strip_nested_blocks(body: str) -> str:
    output: list[str] = []
    index = 0
    while index < len(body):
        match = re.match(r"\s*(message|enum)\s+\w+\s*\{", body[index:])
        if not match:
            output.append(body[index])
            index += 1
            continue
        cursor = index + match.end() - 1
        depth = 0
        while cursor < len(body):
            if body[cursor] == "{":
                depth += 1
            elif body[cursor] == "}":
                depth -= 1
                if depth == 0:
                    break
            cursor += 1
        index = cursor + 1
    return "".join(output)


def check_proto(path: Path) -> None:
    text = path.read_text(encoding="utf-8")
    if 'syntax = "proto3";' not in text:
        fail(f'{path}: 缺少 syntax = "proto3";')

    package = re.search(r"^\s*package\s+([A-Za-z0-9_.]+)\s*;", text, re.MULTILINE)
    if not package:
        fail(f"{path}: 缺少 package 声明")
        package_name = ""
    else:
        package_name = package.group(1)
        if not re.fullmatch(r"tcgp\.[a-z0-9]+(\.[a-z0-9]+)*\.v[0-9]+", package_name):
            fail(f"{path}: package {package_name} 必须形如 tcgp.<domain>.v<major>")

    try:
        relative = path.relative_to(PROTO_ROOT).with_suffix("")
    except ValueError:
        relative = path.with_suffix("")
    if package_name:
        expected = package_name.replace(".", "/") + "/" + path.stem
        if relative.as_posix() != expected:
            fail(f"{path}: 文件路径应与包名一致，期望 {expected}.proto")

    go_package = re.search(r'option\s+go_package\s*=\s*"([^"]+)"', text)
    if not go_package:
        fail(f"{path}: 缺少 option go_package")

    imported = re.findall(r'^\s*import\s+(?:public\s+|weak\s+)?"([^"]+)"', text, re.MULTILINE)
    for item in imported:
        if item.startswith("google/protobuf/"):
            continue
        if not (PROTO_ROOT / item).is_file():
            fail(f"{path}: import {item} 不存在")

    message_names = {name for name, _ in iter_blocks(text, "message")}
    enum_names = {name for name, _ in iter_blocks(text, "enum")}

    for name, body in iter_blocks(text, "enum"):
        values = re.findall(r"(\w+)\s*=\s*(-?\d+)\s*;", body)
        if not values:
            fail(f"{path}: 枚举 {name} 没有取值")
            continue
        if values[0][1] != "0" or not values[0][0].endswith("_UNSPECIFIED"):
            fail(f"{path}: 枚举 {name} 首值必须是 <ENUM>_UNSPECIFIED = 0")
        prefix = re.sub(r"(?<!^)(?=[A-Z])", "_", name).upper() + "_"
        for value_name, _ in values:
            if not value_name.startswith(prefix):
                fail(f"{path}: 枚举 {name} 的取值 {value_name} 缺少前缀 {prefix}")

    for name, body in iter_blocks(text, "message"):
        field_body = strip_nested_blocks(body)
        reserved_numbers: set[int] = set()
        reserved_names: set[str] = set()
        for clause in re.findall(r"reserved\s+([^;]+);", field_body):
            for token in clause.split(","):
                token = token.strip()
                if not token:
                    continue
                if re.fullmatch(r"\d+\s+to\s+\d+", token):
                    start, end = (int(part) for part in token.split("to"))
                    reserved_numbers.update(range(start, end + 1))
                elif token.isdigit():
                    reserved_numbers.add(int(token))
                else:
                    reserved_names.add(token.strip('"'))
        numbers: dict[int, str] = {}
        for _, field_name, raw_number in re.findall(
            r"(?:repeated\s+|optional\s+)?([\w.]+)\s+(\w+)\s*=\s*(\d+)\s*;", field_body
        ):
            number = int(raw_number)
            if number == 0:
                fail(f"{path}: 消息 {name} 字段 {field_name} 编号不能为 0")
            if 19000 <= number <= 19999:
                fail(f"{path}: 消息 {name} 字段 {field_name} 使用保留区间 {number}")
            if number in reserved_numbers:
                fail(f"{path}: 消息 {name} 字段 {field_name} 使用了 reserved 编号 {number}")
            if field_name in reserved_names:
                fail(f"{path}: 消息 {name} 字段 {field_name} 使用了 reserved 名称")
            if number in numbers:
                fail(f"{path}: 消息 {name} 字段号 {number} 重复（{numbers[number]} 与 {field_name}）")
            numbers[number] = field_name

    for name, body in iter_blocks(text, "service"):
        rpcs = re.findall(
            r"rpc\s+(\w+)\s*\(\s*(?:stream\s+)?([\w.]+)\s*\)\s*returns\s*\(\s*(?:stream\s+)?([\w.]+)\s*\)",
            body,
        )
        if not rpcs:
            fail(f"{path}: 服务 {name} 没有 rpc")
        for method, request, response in rpcs:
            for kind in (request, response):
                if "." not in kind and kind not in message_names:
                    fail(f"{path}: {name}.{method} 引用了未定义消息 {kind}")
    if not (message_names or enum_names or any(True for _ in iter_blocks(text, "service"))):
        fail(f"{path}: 未定义任何 message、enum 或 service")

    if shutil.which("buf") is None:
        missing_tool("buf")
    elif not (ROOT / "buf.yaml").is_file():
        fail("buf.yaml 不存在")
    else:
        result = subprocess.run(
            ["buf", "lint"], cwd=ROOT, capture_output=True, text=True, check=False
        )
        if result.returncode != 0:
            fail(f"buf lint 失败:\n{result.stdout}{result.stderr}")


def check_event(path: Path) -> None:
    try:
        doc = json.loads(path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        fail(f"{path}: JSON 解析失败 {exc}")
        return
    if not isinstance(doc, dict):
        fail(f"{path}: 根节点必须是对象")
        return

    if Draft202012Validator is None:
        missing_tool("jsonschema")
    else:
        try:
            Draft202012Validator.check_schema(doc)
        except Exception as exc:  # noqa: BLE001
            fail(f"{path}: JSON Schema 元校验失败 {exc}")

    properties = doc.get("properties")
    if not isinstance(properties, dict):
        fail(f"{path}: 缺少 properties")
        return

    required = set(doc.get("required") or [])
    for field in ("specversion", "id", "source", "type", "time", "data"):
        if field not in required:
            fail(f"{path}: CloudEvents 必填字段 {field} 未声明 required")
    if properties.get("specversion", {}).get("const") != "1.0":
        fail(f"{path}: specversion 必须固定为 1.0")

    event_type = properties.get("type", {}).get("const")
    if not isinstance(event_type, str):
        fail(f"{path}: type 必须使用 const 固定事件类型")
    else:
        if not re.fullmatch(r"tcgp\.[a-z0-9.]+\.v[0-9]+", event_type):
            fail(f"{path}: type {event_type} 必须形如 tcgp.<domain>.<entity>.v<major>")
        if path.stem != event_type.removeprefix("tcgp."):
            fail(f"{path}: 文件名应与事件类型一致（{event_type.removeprefix('tcgp.')}）")

    data = properties.get("data")
    if not isinstance(data, dict):
        fail(f"{path}: data 必须是对象")
        return
    data_required = set(data.get("required") or [])
    if "device_id_hash" not in data_required:
        fail(f"{path}: data 必须必填 device_id_hash")
    if "device_id_hash" not in (data.get("properties") or {}):
        fail(f"{path}: data.properties 缺少 device_id_hash")
    for name in (data.get("properties") or {}):
        if PLAINTEXT_FIELDS.match(name):
            fail(f"{path}: data 字段 {name} 疑似 L3 明文")

    if path.stem.startswith("compliance.result"):
        for field in ("verdict", "risk_level", "rule_version", "evaluated_at"):
            if field not in data_required:
                fail(f"{path}: 检测结果必须必填 {field}")
        verdict = (data.get("properties") or {}).get("verdict", {}).get("enum")
        if verdict != ["PASS", "FAIL", "UNKNOWN"]:
            fail(f"{path}: verdict 枚举必须为 PASS/FAIL/UNKNOWN")
        risk = (data.get("properties") or {}).get("risk_level", {}).get("enum")
        if risk != ["LOW", "MEDIUM", "HIGH", "CRITICAL"]:
            fail(f"{path}: risk_level 枚举必须为 LOW/MEDIUM/HIGH/CRITICAL")


def main() -> int:
    global strict
    parser = argparse.ArgumentParser()
    parser.add_argument("--strict", action="store_true", help="缺少可选校验工具时失败")
    args = parser.parse_args()
    strict = args.strict or str(__import__("os").environ.get("STRICT", "0")) == "1"

    if not CONTRACTS.is_dir():
        fail("contracts/ 目录不存在")
        print("FAIL contracts/ 目录不存在")
        return 1

    openapi = sorted(list(CONTRACTS.glob("openapi/*.yaml")) + list(CONTRACTS.glob("openapi/*.yml")))
    protos = sorted(PROTO_ROOT.glob("**/*.proto"))
    events = sorted(CONTRACTS.glob("events/*.json"))

    for path in openapi:
        check_openapi(path)
    for path in protos:
        check_proto(path)
    for path in events:
        check_event(path)

    total = len(openapi) + len(protos) + len(events)
    if total == 0:
        fail("contracts/ 下未找到任何契约文件")

    for note in notes:
        print(note)
    if errors:
        for error in errors:
            print(f"FAIL {error}")
        print(f"FAIL 契约校验未通过：{len(errors)} 项")
        return 1
    print(
        f"PASS 契约校验通过（{len(openapi)} OpenAPI / {len(protos)} Proto / "
        f"{len(events)} Event，{'strict' if strict else 'basic'} 模式）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
