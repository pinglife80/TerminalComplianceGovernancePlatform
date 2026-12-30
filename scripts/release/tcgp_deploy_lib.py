#!/usr/bin/env python3
"""TCGP 一键部署公共库：参数元数据、profile 校验、形态配置渲染与输出格式化。

设计约束：
- profile 只包含非敏感配置与 Secret 引用，禁止写入口令/token/私钥/API Key；
- 校验错误必须给出参数含义、要求、示例与修复位置；
- 渲染/日志/报告不得输出 Secret 值。
"""

from __future__ import annotations

from dataclasses import dataclass
from datetime import datetime, timezone
import json
import os
from pathlib import Path
import re
import stat
import sys
from typing import Any, Iterable
from urllib.parse import quote

ROOT = Path(__file__).resolve().parents[2]
PARAMS_FILE = ROOT / "deploy/params/topology-params.json"
CHART_DIR = ROOT / "deploy/helm/tcgp"
COMPOSE_PROD_DIR = ROOT / "deploy/compose/prod"
COMPOSE_PROD_FILE = ROOT / "deploy/compose/docker-compose.prod.yml"

STAGES = ("preflight", "configure", "deploy", "verify", "access")
PARAM_STAGES = ("prepare", "preflight", "configure", "deploy", "verify", "access")
STAGE_LABELS = {
    "prepare": "准备条件",
    "preflight": "准备/预检",
    "configure": "配置",
    "deploy": "部署",
    "verify": "验证",
    "access": "访问",
}
TOPOLOGIES = ("A", "B", "C", "D", "E")
UUID_RE = re.compile(r"^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")
DIGEST_RE = re.compile(r"^sha256:[0-9a-f]{64}$")
DOMAIN_RE = re.compile(r"^(?=.{1,253}$)([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)(\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$")
K8S_NAME_RE = re.compile(r"^[a-z0-9]([-a-z0-9]*[a-z0-9])?$")
COMMIT_RE = re.compile(r"^(?:[0-9a-f]{40}|[0-9a-f]{64})$")
JWT_LIKE = ("tcgp_ak_", "PRIVATE KEY", "BEGIN CERTIFICATE")
PLACEHOLDER_DOMAIN_RE = re.compile(r"(?<![a-z0-9-])example\.com(?![a-z0-9-])", re.I)


def has_placeholder_domain(value: str) -> bool:
    """检测 example.com 占位域名（仅作为独立域名标签，不依赖 URL 子串匹配）。"""
    return bool(PLACEHOLDER_DOMAIN_RE.search(value))


class DeployError(Exception):
    """可预期的配置/预检错误（退出码 2）。"""


class DeployFailure(Exception):
    """部署/验证执行失败（退出码 1）。"""


def load_metadata(path: Path = PARAMS_FILE) -> dict[str, Any]:
    with path.open("r", encoding="utf-8") as handle:
        data = json.load(handle)
    if data.get("schemaVersion") != 1:
        raise DeployError(f"参数元数据 schemaVersion 不支持：{data.get('schemaVersion')}")
    return data


def topology_info(meta: dict[str, Any], topology: str) -> dict[str, Any]:
    if topology not in meta.get("topologies", {}):
        raise DeployError(f"未知拓扑形态：{topology}（可选：{'/'.join(TOPOLOGIES)}）")
    return meta["topologies"][topology]


def default_role(topology: str) -> str:
    return "all" if topology in ("D", "E") else "center"


def normalize_role(topology: str, role: str | None) -> str:
    if topology in ("D", "E"):
        if role in (None, "", "all"):
            return "all"
        raise DeployError(f"形态 {topology} 仅支持 --role all（当前：{role}）")
    role = role or default_role(topology)
    if role not in ("center", "region", "all"):
        raise DeployError(f"形态 {topology} 的 --role 必须为 center|region|all（当前：{role}）")
    return role


def effective_roles(topology: str, role: str) -> set[str]:
    if topology in ("D", "E"):
        return {"all"}
    if role == "all":
        return {"center", "region"}
    return {role}


def default_mode(meta: dict[str, Any], topology: str) -> str:
    return str(topology_info(meta, topology).get("defaultMode", "helm"))


def normalize_mode(meta: dict[str, Any], topology: str, mode: str | None) -> str:
    info = topology_info(meta, topology)
    modes = info.get("modes", ["helm"])
    chosen = mode or info.get("defaultMode", modes[0])
    if chosen not in modes:
        raise DeployError(f"形态 {topology} 不支持 --mode {chosen}（可选：{'/'.join(modes)}）")
    return chosen


def param_applies(spec: dict[str, Any], topology: str, roles: set[str], mode: str) -> bool:
    if topology not in spec.get("topologies", []):
        return False
    spec_roles = set(spec.get("roles", ["all", "center", "region"]))
    if not (roles & spec_roles):
        return False
    spec_modes = spec.get("modes")
    if spec_modes and mode not in spec_modes:
        return False
    return True


def iter_applicable_params(
    meta: dict[str, Any], topology: str, role: str, mode: str
) -> Iterable[dict[str, Any]]:
    roles = effective_roles(topology, role)
    for spec in meta.get("params", []):
        if param_applies(spec, topology, roles, mode):
            yield spec


def parse_profile(path: Path) -> dict[str, str]:
    if not path.is_file():
        raise DeployError(f"缺少 profile 文件：{path}")
    values: dict[str, str] = {}
    for lineno, raw in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
        line = raw.strip()
        if not line or line.startswith("#"):
            continue
        if "=" not in line:
            raise DeployError(f"profile 第 {lineno} 行格式非法（应为 KEY=VALUE 或注释）：{line[:80]}")
        key, value = line.split("=", 1)
        key = key.strip()
        value = value.strip()
        if not re.fullmatch(r"[A-Za-z_][A-Za-z0-9_]*", key):
            raise DeployError(f"profile 第 {lineno} 行参数名非法：{key}")
        if len(value) >= 2 and value[0] == value[-1] and value[0] in ("'", '"'):
            value = value[1:-1]
        if key in values:
            raise DeployError(f"profile 参数重复定义：{key}（第 {lineno} 行）")
        values[key] = value
    return values


def _validation_error(spec: dict[str, Any], value: str, reason: str) -> str:
    shown = "<敏感值已隐藏>" if spec.get("secret") else (value if len(value) <= 96 else value[:96] + "…")
    default = spec.get("default") or "无"
    return (
        f"参数 {spec['param']} 校验失败：{reason}；"
        f"当前值={shown}；要求={spec.get('format', 'string')}；示例={spec.get('example', '')}；"
        f"默认={default}；落点={spec.get('target', '')}；含义={spec.get('description', '')}"
    )


def _valid_ipv4_cidr(value: str) -> tuple[bool, str]:
    if "/" not in value:
        return False, "缺少 CIDR 前缀长度"
    addr, prefix = value.split("/", 1)
    if not re.fullmatch(r"[0-9]{1,3}(?:\.[0-9]{1,3}){3}", addr):
        return False, "IPv4 地址格式非法"
    octets = [int(part) for part in addr.split(".")]
    if any(octet > 255 for octet in octets):
        return False, "IPv4 地址段超出 0-255"
    if not prefix.isdigit() or not 0 <= int(prefix) <= 32:
        return False, "CIDR 前缀必须在 0-32"
    if int(prefix) == 0 or addr == "0.0.0.0":
        return False, "禁止 0.0.0.0/0（必须限定实际网段）"
    return True, ""


def validate_value(spec: dict[str, Any], value: str) -> str | None:
    key = spec["param"]
    fmt = spec.get("format", "string")
    if value == "":
        return None if not spec.get("required") else _validation_error(spec, value, "必填参数缺失")
    if has_placeholder_domain(value):
        return _validation_error(spec, value, "生产环境禁用 example.com 占位")
    if "REPLACE_WITH" in value or "tcgp_dev_only" in value or "change-me" in value.lower():
        return _validation_error(spec, value, "仍为占位/开发值")
    if fmt == "string":
        return None
    if fmt == "digest":
        return None if DIGEST_RE.fullmatch(value) else _validation_error(spec, value, "必须为 sha256:<64 位小写十六进制>")
    if fmt == "uuid":
        return None if UUID_RE.fullmatch(value) else _validation_error(spec, value, "必须为 UUID")
    if fmt == "https-url":
        if not value.startswith("https://") or len(value) <= len("https://") or " " in value:
            return _validation_error(spec, value, "必须为 https:// URL")
        return None
    if fmt == "jdbc-url":
        if not value.startswith("jdbc:postgresql://"):
            return _validation_error(spec, value, "必须以 jdbc:postgresql:// 开头")
        return None
    if fmt == "postgres-dsn":
        if not (value.startswith("postgres://") or value.startswith("postgresql://")):
            return _validation_error(spec, value, "必须以 postgres:// 或 postgresql:// 开头")
        if re.search(r"postgres(?:ql)?://[^/@:]+:[^/@]+@", value):
            return _validation_error(spec, value, "profile 不得包含数据库口令，请使用 Secret 文件")
        return None
    if fmt == "domain":
        if not DOMAIN_RE.fullmatch(value) or has_placeholder_domain(value):
            return _validation_error(spec, value, "必须为合法域名且不得使用 example.com 占位")
        return None
    if fmt == "image-ref":
        if ":latest" in value or not re.search(r"@sha256:[0-9a-f]{64}$", value):
            return _validation_error(spec, value, "镜像必须固定为 <repo>@sha256:<64 位小写十六进制>，禁止 latest/可变 tag")
        return None
    if fmt == "k8s-name":
        if not K8S_NAME_RE.fullmatch(value) or len(value) > 63:
            return _validation_error(spec, value, "必须为合法 Kubernetes 名称（a-z0-9 与 -，<=63）")
        return None
    if fmt == "k8s-context":
        if not re.fullmatch(r"[^\s]+", value):
            return _validation_error(spec, value, "不得包含空白字符")
        return None
    if fmt == "ipv4":
        parts = value.split(".")
        if len(parts) != 4 or any(not p.isdigit() or not 0 <= int(p) <= 255 for p in parts):
            return _validation_error(spec, value, "必须为 IPv4 地址")
        return None
    if fmt == "ipv4-cidr":
        ok, reason = _valid_ipv4_cidr(value)
        return None if ok else _validation_error(spec, value, reason)
    if fmt == "commit-sha":
        return None if COMMIT_RE.fullmatch(value) else _validation_error(spec, value, "必须为 40/64 位小写十六进制 commit SHA")
    if fmt == "bool":
        return None if value in ("true", "false") else _validation_error(spec, value, "必须为 true/false")
    if fmt == "port":
        return None if value.isdigit() and 1 <= int(value) <= 65535 else _validation_error(spec, value, "必须为 1-65535 端口")
    if fmt.startswith("enum:"):
        allowed = fmt.split(":", 1)[1].split("|")
        return None if value in allowed else _validation_error(spec, value, f"必须为 {'/'.join(allowed)}")
    if fmt == "path":
        return None if value.strip() and "\n" not in value else _validation_error(spec, value, "必须为非空路径")
    return _validation_error(spec, value, f"未知格式约束：{fmt}")


def resolve_profile_values(
    meta: dict[str, Any],
    profile: dict[str, str],
    topology: str,
    role: str,
    mode: str,
    *,
    allow_unknown: bool = False,
) -> tuple[dict[str, str], list[str]]:
    """返回 (补齐默认值后的值, 错误列表)。"""
    errors: list[str] = []
    specs = {spec["param"]: spec for spec in meta.get("params", [])}
    if not allow_unknown:
        known = set(specs)
        for key in profile:
            if key not in known:
                suggestion = next((k for k in known if k.lower() == key.lower()), "")
                hint = f"，是否想写 {suggestion}？" if suggestion else ""
                errors.append(f"profile 包含未知参数：{key}（参数名须在 deploy/params/topology-params.json 中定义{hint}）")

    declared = profile.get("TOPOLOGY", "")
    if declared and declared != topology:
        errors.append(
            f"profile TOPOLOGY={declared} 与命令行 --topology {topology} 不一致；"
            "请修改 profile 或命令行参数（--explain 可查看说明）"
        )

    values: dict[str, str] = {}
    applicable_keys: set[str] = set()
    for spec in iter_applicable_params(meta, topology, role, mode):
        applicable_keys.add(spec["param"])
        raw = profile.get(spec["param"])
        if raw is None:
            default = spec.get("default", "")
            value = "" if default.startswith("（留空") else str(default)
        else:
            value = raw
        values[spec["param"]] = value
        err = validate_value(spec, value)
        if err:
            errors.append(err)

    # 仅适用于其它形态/角色的参数若在 profile 显式出现，提示其不适用于当前执行上下文（避免静默忽略）；
    # 仅因 mode 不同（例如 profile 中保留 GitOps 参数但以 --mode helm 执行）时忽略。
    all_modes = topology_info(meta, topology).get("modes", [mode])
    effective_roles_set = effective_roles(topology, role)
    for key, val in profile.items():
        if key in specs and key not in applicable_keys and key != "TOPOLOGY" and val != "":
            spec = specs[key]
            if any(param_applies(spec, topology, effective_roles_set, candidate) for candidate in all_modes):
                continue
            errors.append(
                f"参数 {key} 不适用于 topology={topology} role={role} mode={mode}；"
                f"请参考 --topology {topology} --explain 确认适用参数"
            )
            break

    # 生产不可放宽约束
    oidc_enabled = values.get("AUTH_OIDC_ENABLED")
    if oidc_enabled is not None and oidc_enabled != "true" and (
        "AUTH_OIDC_ENABLED" in applicable_keys
    ):
        errors.append(
            "参数 AUTH_OIDC_ENABLED 校验失败：生产一键部署必须启用企业 OIDC（AUTH_OIDC_ENABLED=true）；"
            "禁止使用测试身份请求头替代；示例=true；落点=control-plane/config.AUTH_OIDC_ENABLED"
        )
    cookie_secure = values.get("AUTH_OIDC_COOKIE_SECURE")
    if cookie_secure is not None and cookie_secure != "true" and "AUTH_OIDC_COOKIE_SECURE" in applicable_keys:
        errors.append(
            "参数 AUTH_OIDC_COOKIE_SECURE 校验失败：生产必须为 true（会话 Cookie 仅经 HTTPS）；示例=true"
        )
    kms_provider = values.get("L3_KMS_PROVIDER")
    if kms_provider is not None and kms_provider != "vault":
        errors.append(
            "参数 L3_KMS_PROVIDER 校验失败：生产必须使用 Vault Transit（L3_KMS_PROVIDER=vault），禁止 fake KMS；"
            "示例=vault；落点=data-plane/config.L3_KMS_PROVIDER"
        )
    if values.get("BREAK_GLASS_ENABLED") == "true":
        for needed in ("AUTH_OIDC_ENABLED", "BREAK_GLASS_ACCOUNT_ID", "BREAK_GLASS_TENANT_ID", "BREAK_GLASS_REGION_IDS"):
            if not values.get(needed):
                errors.append(f"BREAK_GLASS_ENABLED=true 时必须配置 {needed}（见 --explain BREAK_GLASS_*）")
    if values.get("DEPLOY_ALGORITHM") == "true":
        for needed in ("ALGORITHM_DIGEST", "ALGORITHM_PVC_NAME"):
            if not values.get(needed):
                errors.append(f"DEPLOY_ALGORITHM=true 时必须配置 {needed}（见 --explain）")
    return values, errors


def secret_files_for(meta: dict[str, Any], topology: str, role: str) -> list[str]:
    node = meta.get("secretFiles", {}).get(topology, {})
    if topology in ("D", "E"):
        return list(node.get("all", []))
    files: list[str] = []
    for effective in sorted(effective_roles(topology, role)):
        for item in node.get(effective, []):
            if item not in files:
                files.append(item)
    return files


def validate_secret_files(
    meta: dict[str, Any],
    values: dict[str, str],
    topology: str,
    role: str,
    *,
    require_files: bool,
) -> list[str]:
    if not require_files:
        return []
    errors: list[str] = []
    secrets_dir = Path(values.get("TCGP_SECRETS_DIR") or "/etc/tcgp/secrets")
    if not secrets_dir.is_dir():
        return [
            f"Secret 目录不存在：{secrets_dir}（请创建目录 0700 并放入下列必需文件：{', '.join(secret_files_for(meta, topology, role))}）"
        ]
    required = secret_files_for(meta, topology, role)
    for name in required:
        path = secrets_dir / name
        if not path.is_file():
            errors.append(f"缺少 Secret 文件：{path}（必填文件清单见 --explain 与 Runbook §3.3）")
            continue
        if path.stat().st_size == 0:
            errors.append(f"Secret 文件为空：{path}")
            continue
        content = path.read_text(encoding="utf-8", errors="replace").strip()
        if not content:
            errors.append(f"Secret 文件内容为空：{path}")
            continue
        if name == "control_plane_api_key" and not re.fullmatch(r"tcgp_ak_[A-Za-z0-9_-]+", content):
            errors.append(f"Secret 文件格式非法：{path}（应为 tcgp_ak_ 前缀的机器身份 API Key）")
        cert_files = {"tls_cert", "syslog_tls_cert", "internal_mtls_ca", "internal_control_plane_cert", "internal_data_plane_cert"}
        key_files = {"tls_key", "syslog_tls_key", "internal_control_plane_key", "internal_data_plane_key"}
        if name in cert_files and "BEGIN CERTIFICATE" not in content:
            errors.append(f"证书文件格式非法（缺少 BEGIN CERTIFICATE）：{path}")
        if name in key_files and "PRIVATE KEY" not in content:
            errors.append(f"私钥文件格式非法（缺少 PRIVATE KEY）：{path}")
        if name == "detection_identity_pepper" and len(content.encode("utf-8")) < 32:
            errors.append(f"Secret 文件长度不足 32 字节：{path}")
        if name in ("db_app_password", "db_migrate_password", "postgres_admin_password"):
            if len(content.encode("utf-8")) < 16:
                errors.append(f"数据库口令长度不足 16 字节：{path}")
            if any(token in content for token in ("REPLACE_", "tcgp_dev_only", "change-me", "changeme")):
                errors.append(f"数据库口令仍为占位/开发值：{path}")
    app_pw = secrets_dir / "db_app_password"
    mig_pw = secrets_dir / "db_migrate_password"
    if app_pw.is_file() and mig_pw.is_file() and app_pw.read_text(encoding="utf-8").strip() == mig_pw.read_text(encoding="utf-8").strip():
        errors.append("db_app_password 与 db_migrate_password 不得相同（迁移角色与应用角色必须分离）")
    if values.get("BREAK_GLASS_ENABLED") == "true":
        credential = secrets_dir / "break_glass_credential"
        if not credential.is_file() or '"verifier"' not in credential.read_text(encoding="utf-8", errors="replace"):
            errors.append(f"BREAK_GLASS_ENABLED=true 时 {credential} 必须为含 verifier 的 PBKDF2 校验器 JSON")
    return errors


def validate_rules_dir(values: dict[str, str], topology: str) -> list[str]:
    if topology not in ("D", "E"):
        return []
    rules_dir = Path(values.get("TCGP_RULES_DIR") or "/etc/tcgp/rules")
    if not rules_dir.is_dir():
        return [f"生产规则目录不存在：{rules_dir}（需至少一个已审批 *.json，禁止 staging/演示规则）"]
    if not list(rules_dir.glob("*.json")):
        return [f"生产规则目录为空：{rules_dir}（需至少一个已审批 *.json）"]
    return []


def validate_profile(
    meta: dict[str, Any],
    profile: dict[str, str],
    topology: str,
    role: str,
    mode: str,
    *,
    require_secret_files: bool = False,
    require_rules: bool = False,
) -> dict[str, str]:
    values, errors = resolve_profile_values(meta, profile, topology, role, mode)
    if require_secret_files:
        errors.extend(validate_secret_files(meta, values, topology, role, require_files=True))
    if require_rules:
        errors.extend(validate_rules_dir(values, topology))
    if errors:
        details = "\n".join(f"  - {err}" for err in errors)
        raise DeployError(f"profile 校验失败（{len(errors)} 项）：\n{details}\n可执行 --topology {topology} --explain 查看参数含义与示例。")
    return values


def read_secret_file(values: dict[str, str], name: str) -> str:
    path = Path(values.get("TCGP_SECRETS_DIR") or "/etc/tcgp/secrets") / name
    if not path.is_file():
        raise DeployError(f"缺少 Secret 文件：{path}")
    return path.read_text(encoding="utf-8").strip()


def _set_env_line(lines: list[str], key: str, value: str) -> None:
    prefix = f"{key}="
    for index, line in enumerate(lines):
        if line.startswith(prefix) or line.startswith(f"# {key}="):
            lines[index] = f"{prefix}{value}"
            return
    lines.append(f"{prefix}{value}")


def _replace_env_template(template: str, overrides: dict[str, str]) -> str:
    lines = template.splitlines()
    for key, value in overrides.items():
        _set_env_line(lines, key, value)
    return "\n".join(lines).rstrip() + "\n"


def _write_private(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as handle:
        handle.write(content)
    os.chmod(path, 0o600)


def render_compose_configs(values: dict[str, str], render_dir: Path) -> dict[str, Path]:
    """渲染形态 D 的三个 env 文件到 render_dir（0600），返回路径映射。"""
    render_dir = Path(render_dir)
    render_dir.mkdir(parents=True, exist_ok=True)
    compose_env = render_dir / "compose.env"
    control_env = render_dir / "control-plane.env"
    data_env = render_dir / "data-plane.env"
    secrets_dir = values.get("TCGP_SECRETS_DIR") or "/etc/tcgp/secrets"
    rules_dir = values.get("TCGP_RULES_DIR") or "/etc/tcgp/rules"
    registry = (values.get("IMAGE_REGISTRY") or "ghcr.io/pinglife80").rstrip("/")

    compose_template = (COMPOSE_PROD_DIR / "compose.env.example").read_text(encoding="utf-8")
    compose_content = _replace_env_template(
        compose_template,
        {
            "COMPOSE_PROJECT_NAME": values.get("COMPOSE_PROJECT_NAME", "tcgp-prod"),
            "CONTROL_PLANE_IMAGE": f"{registry}/tcgp-control-plane@{values['CONTROL_DIGEST']}",
            "DATA_PLANE_IMAGE": f"{registry}/tcgp-data-plane@{values['DATA_DIGEST']}",
            "FRONTEND_IMAGE": f"{registry}/tcgp-frontend@{values['FRONTEND_DIGEST']}",
            "FLYWAY_IMAGE": f"flyway/flyway@{values['FLYWAY_DIGEST']}",
            "POSTGRES_IMAGE": values["POSTGRES_IMAGE"],
            "KAFKA_IMAGE": values["KAFKA_IMAGE"],
            "GATEWAY_IMAGE": values["GATEWAY_IMAGE"],
            "TCGP_SECRETS_DIR": secrets_dir,
            "TCGP_RULES_DIR": rules_dir,
            "CONTROL_PLANE_ENV_FILE": str(control_env),
            "DATA_PLANE_ENV_FILE": str(data_env),
            "HTTP_PORT": values.get("HTTP_PORT", "80"),
            "HTTPS_PORT": values.get("HTTPS_PORT", "443"),
            "SYSLOG_TLS_BIND": values.get("SYSLOG_TLS_BIND", "0.0.0.0"),
            "SYSLOG_TLS_PORT": values.get("SYSLOG_TLS_PORT", "6514"),
        },
    )

    control_template = (COMPOSE_PROD_DIR / "control-plane.env.example").read_text(encoding="utf-8")
    control_content = _replace_env_template(
        control_template,
        {
            "AUTH_OIDC_ENABLED": values.get("AUTH_OIDC_ENABLED", "true"),
            "AUTH_OIDC_ISSUER": values.get("AUTH_OIDC_ISSUER", ""),
            "AUTH_OIDC_CLIENT_ID": values.get("AUTH_OIDC_CLIENT_ID", ""),
            "AUTH_OIDC_AUDIENCE": values.get("AUTH_OIDC_AUDIENCE", ""),
            "AUTH_OIDC_REDIRECT_URI": values.get("AUTH_OIDC_REDIRECT_URI", ""),
            "AUTH_OIDC_COOKIE_SECURE": values.get("AUTH_OIDC_COOKIE_SECURE", "true"),
            "BREAK_GLASS_ENABLED": values.get("BREAK_GLASS_ENABLED", "false"),
            "BREAK_GLASS_ACCOUNT_ID": values.get("BREAK_GLASS_ACCOUNT_ID", "break-glass"),
            "BREAK_GLASS_TENANT_ID": values.get("BREAK_GLASS_TENANT_ID", ""),
            "BREAK_GLASS_REGION_IDS": values.get("BREAK_GLASS_REGION_IDS", ""),
        },
    )

    db_password = quote(read_secret_file(values, "db_app_password"), safe="")
    pepper = read_secret_file(values, "detection_identity_pepper")
    data_template = (COMPOSE_PROD_DIR / "data-plane.env.example").read_text(encoding="utf-8")
    l3_key = values.get("L3_KMS_KEY_ID", "")
    data_content = _replace_env_template(
        data_template,
        {
            "REGION_ID": values["REGION_ID"],
            "DETECTION_TENANT_ID": values["TENANT_ID"],
            "DEMO_MODE": "false",
            "POSTGRES_DSN": f"postgres://tcgp_app:{db_password}@postgres:5432/tcgp_data?sslmode=disable",
            "DETECTION_IDENTITY_PEPPER": pepper,
            "L3_KMS_PROVIDER": values.get("L3_KMS_PROVIDER", "vault"),
            "L3_KMS_KEY_ID": l3_key,
            "L3_HMAC_TENANT_KEY_ID": values.get("L3_HMAC_TENANT_KEY_ID", ""),
            "L3_VAULT_ADDR": values.get("L3_VAULT_ADDR", ""),
            "L3_VAULT_TRANSIT_MOUNT": values.get("L3_VAULT_TRANSIT_MOUNT", "transit"),
            "L3_VAULT_KEY_PREFIX": values.get("L3_VAULT_KEY_PREFIX", "tcgp-"),
            "LISTS_ENABLED": values.get("LISTS_ENABLED", "true"),
            "LISTS_REGION_KEY_ID": values.get("LISTS_REGION_KEY_ID") or l3_key,
            "AUTONOMY_ENABLED": values.get("AUTONOMY_ENABLED", "true"),
            "AUTONOMY_SNAPSHOT_DIR": values.get("AUTONOMY_SNAPSHOT_DIR", "/var/lib/tcgp/autonomy"),
            "AUTONOMY_ACTUAL_SNAPSHOT_PATH": values.get("AUTONOMY_ACTUAL_SNAPSHOT_PATH", "/var/lib/tcgp/autonomy/actual.json"),
            "DATASOURCE_ENABLED": values.get("DATASOURCE_ENABLED", "true"),
            "AUDIT_ARCHIVE_ENABLED": values.get("AUDIT_ARCHIVE_ENABLED", "true"),
            "AUDIT_ARCHIVE_WORM_DIR": values.get("AUDIT_ARCHIVE_WORM_DIR", "/var/lib/tcgp/audit-archive/worm"),
            "AUDIT_ARCHIVE_STATE_DIR": values.get("AUDIT_ARCHIVE_STATE_DIR", "/var/lib/tcgp/audit-archive/state"),
        },
    )
    _write_private(compose_env, compose_content)
    _write_private(control_env, control_content)
    _write_private(data_env, data_content)
    return {"compose": compose_env, "control": control_env, "data": data_env}


def _yb(value: Any) -> str:
    if value is None:
        return "null"
    if isinstance(value, bool):
        return "true" if value else "false"
    if isinstance(value, (int, float)):
        return str(value)
    return json.dumps(str(value), ensure_ascii=False)


def to_yaml(data: Any, indent: int = 0) -> str:
    lines: list[str] = []

    def emit(value: Any, pad: int) -> None:
        prefix = " " * pad
        if isinstance(value, dict):
            for key, item in value.items():
                if isinstance(item, (dict, list)):
                    if item:
                        lines.append(f"{prefix}{key}:")
                        emit(item, pad + 2)
                    else:
                        lines.append(f"{prefix}{key}: {'{}' if isinstance(item, dict) else '[]'}")
                else:
                    lines.append(f"{prefix}{key}: {_yb(item)}")
        elif isinstance(value, list):
            for item in value:
                if isinstance(item, dict):
                    if not item:
                        lines.append(f"{prefix}- {{}}")
                        continue
                    first = True
                    for key, sub in item.items():
                        lead = f"{prefix}- " if first else f"{prefix}  "
                        if isinstance(sub, (dict, list)):
                            if sub:
                                lines.append(f"{lead}{key}:")
                                emit(sub, pad + 4)
                            else:
                                lines.append(f"{lead}{key}: {'{}' if isinstance(sub, dict) else '[]'}")
                        else:
                            lines.append(f"{lead}{key}: {_yb(sub)}")
                        first = False
                elif isinstance(item, list):
                    lines.append(f"{prefix}-")
                    emit(item, pad + 2)
                else:
                    lines.append(f"{prefix}- {_yb(item)}")
        else:
            lines.append(f"{prefix}{_yb(value)}")

    emit(data, indent)
    return "\n".join(lines) + "\n"


def _registry(values: dict[str, str]) -> str:
    return (values.get("IMAGE_REGISTRY") or "ghcr.io/pinglife80").rstrip("/")


def build_control_plane_values(values: dict[str, str], topology: str) -> dict[str, Any]:
    registry = _registry(values)
    config: dict[str, Any] = {
        "AUTH_OIDC_ENABLED": values.get("AUTH_OIDC_ENABLED", "true"),
        "AUTH_OIDC_ISSUER": values.get("AUTH_OIDC_ISSUER", ""),
        "AUTH_OIDC_CLIENT_ID": values.get("AUTH_OIDC_CLIENT_ID", ""),
        "AUTH_OIDC_AUDIENCE": values.get("AUTH_OIDC_AUDIENCE", ""),
        "AUTH_OIDC_REDIRECT_URI": values.get("AUTH_OIDC_REDIRECT_URI", ""),
        "AUTH_OIDC_COOKIE_SECURE": values.get("AUTH_OIDC_COOKIE_SECURE", "true"),
        "SPRING_PROFILES_ACTIVE": "",
        "TCGP_SECURITY_TRUSTED_HEADERS_ENABLED": "false",
    }
    if values.get("DATA_PLANE_URL"):
        config["DATA_PLANE_URL"] = values["DATA_PLANE_URL"]
    out: dict[str, Any] = {
        "image": {"repository": f"{registry}/tcgp-control-plane", "digest": values["CONTROL_DIGEST"]},
        "migrations": {"image": {"digest": values["FLYWAY_DIGEST"]}},
        "config": config,
    }
    cidr = values.get("CENTER_ALLOWED_REGION_CIDR")
    if topology in ("A", "B", "C") and cidr:
        out["networkPolicy"] = {"additionalFrom": [{"ipBlock": {"cidr": cidr}}]}
    return out


def build_frontend_values(values: dict[str, str]) -> dict[str, Any]:
    registry = _registry(values)
    domain = values["TCGP_DOMAIN"]
    return {
        "image": {"repository": f"{registry}/tcgp-frontend", "digest": values["FRONTEND_DIGEST"]},
        "ingress": {
            "className": values.get("INGRESS_CLASS", "nginx"),
            "annotations": {"cert-manager.io/cluster-issuer": values.get("CLUSTER_ISSUER", "letsencrypt-prod")},
            "hosts": [{"host": domain, "paths": [{"path": "/", "pathType": "Prefix"}]}],
            "tls": [{"secretName": "tcgp-frontend-tls", "hosts": [domain]}],
        },
    }


def build_data_plane_values(values: dict[str, str], topology: str, mode: str) -> dict[str, Any]:
    registry = _registry(values)
    l3_key = values.get("L3_KMS_KEY_ID", "")
    config: dict[str, Any] = {
        "DETECTION_TENANT_ID": values["TENANT_ID"],
        "L3_KMS_PROVIDER": values.get("L3_KMS_PROVIDER", "vault"),
        "L3_KMS_KEY_ID": l3_key,
        "L3_HMAC_TENANT_KEY_ID": values.get("L3_HMAC_TENANT_KEY_ID", ""),
        "L3_VAULT_ADDR": values.get("L3_VAULT_ADDR", ""),
        "L3_VAULT_TRANSIT_MOUNT": values.get("L3_VAULT_TRANSIT_MOUNT", "transit"),
        "L3_VAULT_KEY_PREFIX": values.get("L3_VAULT_KEY_PREFIX", "tcgp-"),
        "LISTS_ENABLED": values.get("LISTS_ENABLED", "true"),
        "LISTS_REGION_KEY_ID": values.get("LISTS_REGION_KEY_ID") or l3_key,
        "AUTONOMY_ENABLED": values.get("AUTONOMY_ENABLED", "true"),
        "DATASOURCE_ENABLED": values.get("DATASOURCE_ENABLED", "true"),
        "AUDIT_ARCHIVE_ENABLED": values.get("AUDIT_ARCHIVE_ENABLED", "true"),
        "BEHAVIOR_BASELINE_URL": values.get("BEHAVIOR_BASELINE_URL", "http://tcgp-algorithm:8082"),
        "AUTO_BLOCK_BEHAVIOR_ANOMALY": "false",
    }
    out: dict[str, Any] = {
        "image": {"repository": f"{registry}/tcgp-data-plane", "digest": values["DATA_DIGEST"]},
        "migrations": {"image": {"digest": values["FLYWAY_DIGEST"]}},
        "env": {"REGION_ID": values["REGION_ID"], "DEMO_MODE": "false"},
        "config": config,
    }
    if topology == "E":
        out["config"]["DATA_PLANE_ADDR"] = ":8081"
        out["ingress"] = {
            "className": values.get("INGRESS_CLASS", "nginx"),
            "annotations": {"cert-manager.io/cluster-issuer": values.get("CLUSTER_ISSUER", "letsencrypt-prod")},
            "hosts": [{"host": values["REGION_DATA_HOST"], "paths": [{"path": "/api", "pathType": "Prefix"}]}],
            "tls": [{"secretName": "tcgp-region-data-tls", "hosts": [values["REGION_DATA_HOST"]]}],
        }
    else:
        out["internalMtls"] = {"enabled": True, "controlPlaneURL": values["INTERNAL_CONTROL_PLANE_URL"]}
        out["config"].update(
            {
                "INGEST_SYSLOG_TCP_ADDR": "",
                "INGEST_SYSLOG_UDP_ADDR": "",
                "INGEST_SYSLOG_TLS_ADDR": ":6514",
                "INGEST_SYSLOG_TLS_CERT_FILE": "/etc/tcgp/tls/syslog.crt",
                "INGEST_SYSLOG_TLS_KEY_FILE": "/etc/tcgp/tls/syslog.key",
                "INGEST_PULL_REQUIRE_TLS": "true",
                "DETECTION_RULES_PATH": "/etc/tcgp/rules",
                "DETECTION_OUTBOX_TOPIC": "detected.results",
                "ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS": "2",
                "ENFORCEMENT_SINGLE_OPERATOR_MODE": "false",
            }
        )
        out["extraVolumes"] = [
            {
                "name": "syslog-tls",
                "secret": {"secretName": "tcgp-region-syslog-tls", "defaultMode": 288},
            }
        ]
        out["extraVolumeMounts"] = [
            {"name": "syslog-tls", "mountPath": "/etc/tcgp/tls", "readOnly": True}
        ]
        out["networkPolicy"] = {
            "additionalFrom": [
                {
                    "ipBlock": {"cidr": values["DEVICE_CIDR"]},
                    "ports": [{"protocol": "TCP", "port": 6514}],
                }
            ]
        }
    return out


def build_algorithm_values(values: dict[str, str]) -> dict[str, Any]:
    return {
        "image": {
            "repository": f"{_registry(values)}/tcgp-algorithm",
            "digest": values["ALGORITHM_DIGEST"],
        },
        "registry": {"existingClaim": values["ALGORITHM_PVC_NAME"]},
        "existingSecret": "tcgp-algorithm-secrets",
    }


@dataclass
class RenderedArtifacts:
    directory: Path
    files: dict[str, Path]
    values: dict[str, dict[str, Any]]
    applications: dict[str, dict[str, Any]]


def render_kubernetes_configs(
    meta: dict[str, Any],
    values: dict[str, str],
    topology: str,
    role: str,
    mode: str,
    render_dir: Path,
) -> RenderedArtifacts:
    render_dir = Path(render_dir)
    render_dir.mkdir(parents=True, exist_ok=True)
    if topology == "E":
        roles = ["all"]
    else:
        roles = ["center", "region"] if role == "all" else [role]
    files: dict[str, Path] = {}
    rendered_values: dict[str, dict[str, Any]] = {}
    applications: dict[str, dict[str, Any]] = {}

    for current_role in roles:
        if current_role == "center" or topology == "E":
            control = build_control_plane_values(values, topology)
            frontend = build_frontend_values(values)
            rendered_values[f"{current_role}-control-plane"] = control
            rendered_values[f"{current_role}-frontend"] = frontend
            files[f"{current_role}-control-plane"] = render_dir / f"{current_role}-control-plane-values.yaml"
            files[f"{current_role}-frontend"] = render_dir / f"{current_role}-frontend-values.yaml"
            _write_private(files[f"{current_role}-control-plane"], to_yaml(control))
            _write_private(files[f"{current_role}-frontend"], to_yaml(frontend))
        if current_role == "region" or topology == "E":
            data = build_data_plane_values(values, topology, mode)
            rendered_values[f"{current_role}-data-plane"] = data
            files[f"{current_role}-data-plane"] = render_dir / f"{current_role}-data-plane-values.yaml"
            _write_private(files[f"{current_role}-data-plane"], to_yaml(data))
        if values.get("DEPLOY_ALGORITHM") == "true" and (current_role == "region"):
            algorithm = build_algorithm_values(values)
            rendered_values[f"{current_role}-algorithm"] = algorithm
            files[f"{current_role}-algorithm"] = render_dir / f"{current_role}-algorithm-values.yaml"
            _write_private(files[f"{current_role}-algorithm"], to_yaml(algorithm))

    if topology in ("A", "B", "C") and mode == "gitops":
        if role in ("center", "all"):
            app = build_center_application(values, rendered_values)
            applications["tcgp-center"] = app
            files["application-center"] = render_dir / "application-center.yaml"
            _write_private(files["application-center"], to_yaml(app))
        if role in ("region", "all"):
            app = build_region_application(values, rendered_values)
            name = f"tcgp-region-{values['REGION_CODE']}"
            applications[name] = app
            files["application-region"] = render_dir / "application-region.yaml"
            _write_private(files["application-region"], to_yaml(app))
    return RenderedArtifacts(render_dir, files, rendered_values, applications)


def _application_sync_policy() -> dict[str, Any]:
    return {
        "automated": {"prune": False, "selfHeal": True},
        "syncOptions": ["CreateNamespace=true", "ApplyOutOfSyncOnly=true"],
    }


def build_center_application(values: dict[str, str], rendered_values: dict[str, dict[str, Any]]) -> dict[str, Any]:
    repo = values.get("REPO_URL") or "https://github.com/pinglife80/TerminalComplianceGovernancePlatform.git"
    revision = values["RELEASE_COMMIT_SHA"]
    sources = [
        {
            "repoURL": repo,
            "targetRevision": revision,
            "path": "deploy/helm/tcgp",
            "helm": {
                "releaseName": "tcgp-control-plane",
                "valueFiles": ["values/center-control-plane.yaml"],
                "values": to_yaml(rendered_values["center-control-plane"]),
            },
        },
        {
            "repoURL": repo,
            "targetRevision": revision,
            "path": "deploy/helm/tcgp",
            "helm": {
                "releaseName": "tcgp-frontend",
                "valueFiles": ["values/center-frontend.yaml"],
                "values": to_yaml(rendered_values["center-frontend"]),
            },
        },
    ]
    return {
        "apiVersion": "argoproj.io/v1alpha1",
        "kind": "Application",
        "metadata": {
            "name": "tcgp-center",
            "namespace": values.get("ARGOCD_NAMESPACE", "argocd"),
            "labels": {
                "app.kubernetes.io/name": "tcgp",
                "tcgp.io/environment": "production",
            },
            "finalizers": ["resources-finalizer.argocd.argoproj.io"],
        },
        "spec": {
            "project": "tcgp",
            "destination": {
                "server": values.get("CENTER_CLUSTER_API_SERVER", "https://kubernetes.default.svc"),
                "namespace": values.get("NAMESPACE", "tcgp"),
            },
            "syncPolicy": _application_sync_policy(),
            "sources": sources,
        },
    }


def build_region_application(values: dict[str, str], rendered_values: dict[str, dict[str, Any]]) -> dict[str, Any]:
    repo = values.get("REPO_URL") or "https://github.com/pinglife80/TerminalComplianceGovernancePlatform.git"
    revision = values["RELEASE_COMMIT_SHA"]
    sources = [
        {
            "repoURL": repo,
            "targetRevision": revision,
            "path": "deploy/helm/tcgp",
            "helm": {
                "releaseName": "tcgp-data-plane",
                "valueFiles": ["values/region-data-plane.yaml"],
                "values": to_yaml(rendered_values["region-data-plane"]),
            },
        }
    ]
    if values.get("DEPLOY_ALGORITHM") == "true" and "region-algorithm" in rendered_values:
        sources.append(
            {
                "repoURL": repo,
                "targetRevision": revision,
                "path": "deploy/helm/tcgp",
                "helm": {
                    "releaseName": "tcgp-algorithm",
                    "valueFiles": ["values/region-algorithm.yaml"],
                    "values": to_yaml(rendered_values["region-algorithm"]),
                },
            }
        )
    return {
        "apiVersion": "argoproj.io/v1alpha1",
        "kind": "Application",
        "metadata": {
            "name": f"tcgp-region-{values['REGION_CODE']}",
            "namespace": values.get("ARGOCD_NAMESPACE", "argocd"),
            "labels": {
                "app.kubernetes.io/name": "tcgp",
                "tcgp.io/environment": "production",
                "tcgp.io/region": values["REGION_CODE"],
            },
            "finalizers": ["resources-finalizer.argocd.argoproj.io"],
        },
        "spec": {
            "project": "tcgp",
            "destination": {
                "server": values["REGION_CLUSTER_API_SERVER"],
                "namespace": values.get("NAMESPACE", "tcgp"),
            },
            "syncPolicy": _application_sync_policy(),
            "sources": sources,
        },
    }


def explain_table(meta: dict[str, Any], topology: str, role: str, mode: str) -> str:
    info = topology_info(meta, topology)
    lines = [
        f"拓扑 {topology}（{info.get('name', '')}） role={role} mode={mode} 参数说明",
        f"说明：{info.get('description', '')}",
        f"profile 示例：{info.get('profileExample', '')}",
        "",
    ]
    specs = list(iter_applicable_params(meta, topology, role, mode))
    for stage in PARAM_STAGES:
        stage_specs = [spec for spec in specs if spec.get("stage") == stage]
        if not stage_specs:
            continue
        lines.append(f"[{STAGE_LABELS[stage]}]")
        lines.append("参数 | 含义 | 必填 | 默认 | 示例 | 落点 | 敏感")
        for spec in stage_specs:
            default = spec.get("default") or "-"
            lines.append(
                " | ".join(
                    [
                        spec["param"],
                        str(spec.get("description", "")).replace("\n", " "),
                        "是" if spec.get("required") else "否",
                        str(default),
                        str(spec.get("example", "")) if not spec.get("secret") else "<文件路径>",
                        str(spec.get("target", "")),
                        "是" if spec.get("secret") else "否",
                    ]
                )
            )
        lines.append("")
    return "\n".join(lines)


def init_profile_template(meta: dict[str, Any], topology: str, role: str, mode: str) -> str:
    lines = [
        f"# TCGP 一键部署 profile 模板（topology={topology}, role={role}, mode={mode}）",
        "# 只填写非敏感配置与 Secret 引用；禁止写入口令、token、私钥或 API Key。",
        "# 参数说明：scripts/release/tcgp-deploy.sh --topology {} --role {} --explain".format(topology, role),
        f"TOPOLOGY={topology}",
        "",
    ]
    for stage in PARAM_STAGES:
        stage_specs = [spec for spec in iter_applicable_params(meta, topology, role, mode) if spec.get("stage") == stage]
        if not stage_specs:
            continue
        lines.append(f"# ===== {STAGE_LABELS[stage]} =====")
        for spec in stage_specs:
            if spec["param"] == "TOPOLOGY":
                continue
            required = "必填" if spec.get("required") else "可选"
            default = spec.get("default") or ""
            example = spec.get("example", "")
            lines.append(
                f"# {spec['param']} [{required}] {spec.get('description', '')} "
                f"落点={spec.get('target', '')} 示例={example}"
            )
            if spec.get("secret"):
                lines.append(f"# {spec['param']}=  # 敏感值引用文件路径，按需取消注释")
            elif spec.get("required") or not default or default.startswith("（留空"):
                lines.append(f"{spec['param']}=")
            else:
                lines.append(f"{spec['param']}={default}")
        lines.append("")
    return "\n".join(lines).rstrip() + "\n"


def render_configs_for_validation(
    meta: dict[str, Any],
    values: dict[str, str],
    topology: str,
    role: str,
    mode: str,
    temp_dir: Path,
) -> RenderedArtifacts | dict[str, Path]:
    if topology == "D":
        return render_compose_configs(values, temp_dir)
    return render_kubernetes_configs(meta, values, topology, role, mode, temp_dir)


def timestamp_id() -> str:
    return datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%SZ")


def create_report_dir(base: Path | None, topology: str, role: str) -> Path:
    base = base or (ROOT / ".artifacts" / "deploy")
    directory = Path(base) / f"{topology.lower()}-{role}-{timestamp_id()}"
    directory.mkdir(parents=True, exist_ok=True)
    return directory


def redact_text(text: str) -> str:
    """对日志/错误文本做保守脱敏：隐藏机器 API Key、私钥块与常见凭证赋值。"""
    text = re.sub(r"tcgp_ak_[A-Za-z0-9_-]+", "tcgp_ak_<redacted>", text)
    text = re.sub(r"-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----", "<redacted-private-key>", text)
    text = re.sub(r"(?i)(password|token|secret|authorization|cookie)=([^\s;]+)", r"\1=<redacted>", text)
    return text


def write_json_report(path: Path, payload: dict[str, Any]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    _write_private(path, json.dumps(payload, ensure_ascii=False, indent=2) + "\n")


if __name__ == "__main__":  # pragma: no cover - 辅助调试入口
    meta = load_metadata()
    if len(sys.argv) >= 2 and sys.argv[1] == "params-count":
        print(len(meta["params"]))
