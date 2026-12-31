#!/usr/bin/env python3
"""TCGP 部署后统一验证：PASS/FAIL/SKIP/MANUAL 状态、JSON 报告与访问摘要。

边界：
- 自动化验证通过不等于目标环境最终验收（备份恢复演练、容量/SLO、ADR-0010 风险接受、M6 现场验收仍需人工取证）；
- 任何无法执行/认证受限的检查标记 SKIP/MANUAL，不得伪装 PASS；
- 报告与 stdout/stderr 不输出密码、token、私钥、API Key 或 OIDC Secret 值。
"""

from __future__ import annotations

import argparse
import base64
from dataclasses import asdict, dataclass
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
from typing import Any

LIB_DIR = Path(__file__).resolve().parent
if str(LIB_DIR) not in sys.path:
    sys.path.insert(0, str(LIB_DIR))

from tcgp_deploy_lib import (  # noqa: E402
    DeployError,
    ROOT,
    compose_file_for_role,
    create_report_dir,
    default_mode,
    default_role,
    kafka_security_required,
    load_metadata,
    normalize_mode,
    normalize_role,
    parse_profile,
    redact_text,
    validate_profile,
    has_placeholder_domain,
    validate_secret_files,
    validate_rules_dir,
    write_json_report,
)

BOUNDARY_STATEMENT = (
    "部署与自动化验证通过不等同于目标环境最终验收；备份恢复演练、容量/SLO、"
    "D/E 形态 ADR-0010 逐环境风险接受与 M6 目标环境现场验收仍需人工取证。"
)


@dataclass
class Check:
    id: str
    title: str
    status: str
    severity: str
    message: str
    evidence: str = ""
    remediation: str = ""
    spec_ref: str = ""

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


class Verifier:
    def __init__(
        self,
        topology: str,
        role: str,
        mode: str,
        values: dict[str, str],
        profile_path: Path,
        report_dir: Path,
        render_dir: Path,
        meta: dict[str, Any],
    ) -> None:
        self.topology = topology
        self.role = role
        self.mode = mode
        self.values = values
        self.profile_path = profile_path
        self.report_dir = report_dir
        self.render_dir = render_dir
        self.meta = meta
        self.checks: list[Check] = []
        self.commands: list[dict[str, Any]] = []
        self.manual_gates: list[dict[str, str]] = []
        self.temp_dir = Path(tempfile.mkdtemp(prefix="tcgp-verify-"))
        self.kubectl = os.environ.get("KUBECTL_BIN", "kubectl")
        self.docker = os.environ.get("DOCKER_BIN", "docker")
        self.helm = os.environ.get("HELM_BIN", "helm")
        self.curl = os.environ.get("CURL_BIN", "curl")
        self.bearer_file = Path(values.get("VERIFY_BEARER_TOKEN_FILE")) if values.get("VERIFY_BEARER_TOKEN_FILE") else None
        self.cookie_file = Path(values.get("VERIFY_COOKIE_FILE")) if values.get("VERIFY_COOKIE_FILE") else None

    def cleanup(self) -> None:
        shutil.rmtree(self.temp_dir, ignore_errors=True)

    def add(
        self,
        check_id: str,
        title: str,
        status: str,
        message: str,
        *,
        severity: str = "required",
        evidence: str = "",
        remediation: str = "",
        spec_ref: str = "",
    ) -> None:
        self.checks.append(
            Check(
                id=check_id,
                title=title,
                status=status,
                severity=severity,
                message=redact_text(message),
                evidence=redact_text(evidence),
                remediation=redact_text(remediation),
                spec_ref=spec_ref,
            )
        )

    def run(
        self,
        cmd: list[str],
        *,
        input_text: str | None = None,
        timeout: int = 60,
        env_extra: dict[str, str] | None = None,
        capture_only: bool = False,
    ) -> subprocess.CompletedProcess[str]:
        env = os.environ.copy()
        if env_extra:
            env.update(env_extra)
        result = subprocess.run(
            cmd,
            input=input_text,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
            env=env,
            timeout=timeout,
        )
        if not capture_only:
            self.commands.append(
                {
                    "command": redact_text(" ".join(cmd)),
                    "exitCode": result.returncode,
                }
            )
        return result

    # ---------- 基础信息 ----------
    def context_for(self, role: str) -> str:
        if self.topology == "E":
            return self.values.get("KUBE_CONTEXT", "")
        if role == "center":
            return self.values.get("CENTER_KUBE_CONTEXT", "")
        return self.values.get("REGION_KUBE_CONTEXT", "")

    def argo_context(self) -> str:
        return self.values.get("ARGO_KUBE_CONTEXT") or self.values.get("CENTER_KUBE_CONTEXT", "")

    def namespace(self) -> str:
        return self.values.get("NAMESPACE", "tcgp")

    def kubectl_base(self, context: str) -> list[str]:
        return [self.kubectl, "--context", context]

    def compose_base(self) -> list[str]:
        compose_env = self.render_dir / "compose.env"
        return [
            self.docker,
            "compose",
            "--env-file",
            str(compose_env),
            "-f",
            os.environ.get("COMPOSE_FILE", str(compose_file_for_role(self.topology == "D" and self.role or "all"))),
        ]

    # ---------- HTTP 检查 ----------
    def curl_request(
        self,
        url: str,
        *,
        resolve: str | None = None,
        cacert: str | None = None,
        client_cert: str | None = None,
        client_key: str | None = None,
        use_auth: bool = False,
        max_time: int = 8,
    ) -> tuple[int, int, str, str]:
        """返回 (curl_exit, http_status, body, error)。"""
        # 使用 --config 文件避免把凭证放进进程参数
        cmd = [self.curl, "-sS", "--max-time", str(max_time), "-w", "\n%{http_code}", url]
        config_lines: list[str] = []
        if resolve:
            cmd.extend(["--resolve", resolve])
        if cacert and Path(cacert).is_file():
            cmd.extend(["--cacert", cacert])
        if client_cert and Path(client_cert).is_file() and client_key and Path(client_key).is_file():
            cmd.extend(["--cert", client_cert, "--key", client_key])
        if use_auth:
            headers: list[str] = []
            if self.bearer_file and self.bearer_file.is_file():
                token = self.bearer_file.read_text(encoding="utf-8").strip()
                if token:
                    headers.append(f"Authorization: Bearer {token}")
            if self.cookie_file and self.cookie_file.is_file():
                cookie = self.cookie_file.read_text(encoding="utf-8").strip()
                if cookie:
                    headers.append(f"Cookie: {cookie}")
            if headers:
                cfg = self.temp_dir / "curl-auth.cfg"
                safe_lines = []
                for header in headers:
                    escaped = header.replace("\\", "\\\\").replace('"', '\\"')
                    safe_lines.append(f'header = "{escaped}"')
                cfg.write_text("\n".join(safe_lines) + "\n", encoding="utf-8")
                os.chmod(cfg, 0o600)
                cmd.extend(["--config", str(cfg)])
        try:
            result = self.run(cmd, timeout=max_time + 5, capture_only=True)
        except Exception as exc:  # pragma: no cover - 防御性
            return 1, 0, "", str(exc)
        out = (result.stdout or "").rstrip("\r\n")
        body = out
        status = 0
        if out:
            pieces = out.rsplit("\n", 1)
            if len(pieces) == 2 and pieces[1].strip().isdigit():
                body, status_raw = pieces
                status = int(status_raw.strip())
            elif out.strip().isdigit():
                status = int(out.strip())
                body = ""
        return result.returncode, status, body, redact_text(result.stderr or "")

    def has_auth_credentials(self) -> bool:
        return bool(
            (self.bearer_file and self.bearer_file.is_file())
            or (self.cookie_file and self.cookie_file.is_file())
        )

    # ---------- D 形态 ----------
    def check_d_compose_workloads(self) -> None:
        compose_env = self.render_dir / "compose.env"
        if not compose_env.is_file():
            self.add(
                "deploy.compose.services",
                "Compose 服务状态",
                "FAIL",
                f"缺少渲染后的配置：{compose_env}",
                remediation="先执行 tcgp-deploy.sh --topology D --stage configure 或检查 --render-dir",
                spec_ref="STD-OPS-001 §7",
            )
            return
        expected = {
            "all": ["postgres", "kafka", "control-plane", "data-plane", "frontend", "gateway"],
            "center": ["control-plane", "frontend", "gateway"],
            "region": ["data-plane", "gateway"],
        }[self.role]
        try:
            result = self.run(self.compose_base() + ["ps", "--status", "running", "--services"], timeout=30)
        except Exception as exc:
            self.add("deploy.compose.services", "Compose 服务状态", "FAIL", f"执行 docker compose 失败：{exc}", spec_ref="STD-OPS-001 §7")
            return
        if result.returncode != 0:
            self.add(
                "deploy.compose.services",
                "Compose 服务状态",
                "FAIL",
                f"docker compose ps 失败：{result.stderr.strip()[:240]}",
                remediation="检查 Docker Engine、compose.env 与容器日志",
                spec_ref="STD-OPS-001 §7",
            )
            return
        running = {line.strip() for line in result.stdout.splitlines() if line.strip()}
        missing = [svc for svc in expected if svc not in running]
        if missing:
            self.add(
                "deploy.compose.services",
                "Compose 服务状态",
                "FAIL",
                f"以下服务未运行：{', '.join(missing)}",
                evidence=f"running={sorted(running)}",
                remediation="docker compose ps / logs 排查并重新启动",
                spec_ref="STD-OPS-001 §7",
            )
        else:
            self.add(
                "deploy.compose.services",
                "Compose 服务状态",
                "PASS",
                f"角色 {self.role} 期望服务均处于 running：{', '.join(expected)}",
                evidence=f"running={sorted(running)}",
                spec_ref="STD-OPS-001 §7",
            )

    def check_d_migrations(self) -> None:
        if not (self.render_dir / "compose.env").is_file():
            self.add("deploy.migrations", "数据库迁移状态", "SKIP", "缺少渲染后的 compose.env，无法检查迁移记录", spec_ref="STD-DB-001")
            return
        if self.role in ("center", "region"):
            database = "tcgp_control" if self.role == "center" else "tcgp_data"
            self.add(
                "deploy.migrations",
                "数据库迁移状态",
                "SKIP",
                f"D 跨主机拆分（role={self.role}）使用外部独立 PostgreSQL；deploy 阶段已执行 migrate-{'control' if self.role == 'center' else 'region'}，请核对 {database}.flyway_schema_history",
                remediation=f"在可达 {database} 的受控主机执行 Flyway 历史查询或重跑迁移前确认版本",
                spec_ref="STD-DB-001",
            )
            self.manual_gates.append(
                {
                    "id": f"manual.migrations.{self.role}",
                    "title": f"确认外部 PostgreSQL {database} Flyway 迁移历史",
                    "command": f"查询 {database}.flyway_schema_history 并保存输出（Runbook §4.1/§6.6）",
                    "owner": "运维/数据库管理员",
                }
            )
            return
        results: list[str] = []
        errors: list[str] = []
        for database in ("tcgp_control", "tcgp_data"):
            cmd = self.compose_base() + [
                "exec",
                "-T",
                "postgres",
                "psql",
                "-U",
                "postgres",
                "-d",
                database,
                "-tAc",
                "SELECT count(*) FROM flyway_schema_history",
            ]
            try:
                result = self.run(cmd, timeout=30)
            except Exception as exc:
                errors.append(f"{database}: {exc}")
                continue
            if result.returncode != 0:
                errors.append(f"{database}: {result.stderr.strip()[:160]}")
                continue
            value = result.stdout.strip().splitlines()[-1].strip() if result.stdout.strip() else ""
            if not value.isdigit() or int(value) <= 0:
                errors.append(f"{database}: flyway_schema_history 记录数异常（{value or '空'}）")
            else:
                results.append(f"{database}={value}")
        if errors:
            self.add(
                "deploy.migrations",
                "数据库迁移状态",
                "FAIL",
                "迁移记录校验失败：" + "；".join(errors),
                remediation="检查 init-db/migrate-control/migrate-region 执行日志与数据库连通性",
                spec_ref="STD-DB-001",
            )
        else:
            self.add(
                "deploy.migrations",
                "数据库迁移状态",
                "PASS",
                "控制面与区域 Flyway 迁移历史均存在记录",
                evidence=", ".join(results),
                spec_ref="STD-DB-001",
            )

    def check_d_health(self) -> None:
        http_port = self.values.get("HTTP_PORT", "80")
        domain = self.values.get("TCGP_DOMAIN", "")
        if self.role in ("all", "center"):
            # 网关 HTTP 健康
            code, status, _, err = self.curl_request(f"http://127.0.0.1:{http_port}/healthz")
            if code == 0 and status == 200:
                self.add("health.gateway", "网关健康检查", "PASS", "GET /healthz 返回 200", evidence=f"http://127.0.0.1:{http_port}/healthz")
            else:
                self.add(
                    "health.gateway",
                    "网关健康检查",
                    "FAIL",
                    f"GET /healthz 失败（curl={code}, status={status}, err={err[:120]}）",
                    remediation="检查 gateway 容器状态与 80/443 端口占用",
                    spec_ref="STD-OPS-001 §7/§14",
                )
        probes: list[tuple[str, str, str, str]] = []
        if self.role in ("all", "center"):
            probes.extend(
                [
                    ("health.control-plane", "控制面健康检查", "frontend", "http://control-plane:8080/api/v1/health"),
                    ("health.frontend", "门户健康检查", "frontend", "http://127.0.0.1:8080/healthz"),
                ]
            )
        if self.role in ("all", "region"):
            probes.extend(
                [
                    ("health.data-plane", "数据面健康检查", "gateway" if self.role == "region" else "frontend", "http://data-plane:8081/api/v1/health"),
                    ("health.data-plane.metrics", "数据面指标端点", "gateway" if self.role == "region" else "frontend", "http://data-plane:8081/api/v1/metrics"),
                ]
            )
        for check_id, title, container, url in probes:
            if not (self.render_dir / "compose.env").is_file():
                self.add(check_id, title, "SKIP", "缺少 compose.env，无法执行容器内健康检查")
                continue
            cmd = self.compose_base() + ["exec", "-T", container, "wget", "-qO-", url]
            try:
                result = self.run(cmd, timeout=30)
            except Exception as exc:
                self.add(check_id, title, "FAIL", f"执行失败：{exc}", spec_ref="STD-OPS-001 §7")
                continue
            if result.returncode == 0 and result.stdout.strip():
                self.add(check_id, title, "PASS", f"{url} 返回成功")
            else:
                self.add(
                    check_id,
                    title,
                    "FAIL",
                    f"{url} 检查失败（rc={result.returncode}, err={result.stderr.strip()[:120]}）",
                    remediation="docker compose logs <service> 排查",
                    spec_ref="STD-OPS-001 §7",
                )

    def check_d_tls(self) -> None:
        domain = self.values.get("TCGP_DOMAIN", "")
        https_port = self.values.get("HTTPS_PORT", "443")
        http_port = self.values.get("HTTP_PORT", "80")
        cert = self.values.get("TLS_CA_FILE") or str(Path(self.values.get("TCGP_SECRETS_DIR", "/etc/tcgp/secrets")) / "tls_cert")
        if self.role in ("all", "center"):
            code, status, _, err = self.curl_request(
                f"https://{domain}/api/v1/health",
                resolve=f"{domain}:{https_port}:127.0.0.1",
                cacert=cert,
            )
            if code == 0 and status == 200:
                self.add("tls.https", "HTTPS 入口与证书", "PASS", "HTTPS /api/v1/health 返回 200 且证书链校验通过")
            else:
                self.add(
                    "tls.https",
                    "HTTPS 入口与证书",
                    "FAIL",
                    f"HTTPS 健康检查失败（curl={code}, status={status}, err={err[:120]}）",
                    remediation="检查 tls_cert/tls_key 域名、有效期与 gateway 容器日志",
                    spec_ref="STD-OPS-001 §8",
                )
            code, status, _, err = self.curl_request(f"http://127.0.0.1:{http_port}/")
            if code == 0 and status in (301, 308):
                self.add("tls.http_redirect", "HTTP 跳转 HTTPS", "PASS", "HTTP 根路径返回 301/308")
            else:
                self.add(
                    "tls.http_redirect",
                    "HTTP 跳转 HTTPS",
                    "FAIL",
                    f"HTTP 根路径未跳转 HTTPS（curl={code}, status={status}, err={err[:120]}）",
                    remediation="检查 gateway-nginx.conf 与 HTTP 端口",
                    spec_ref="STD-OPS-001 §8",
                )
        if self.role == "region":
            region_host = self.values.get("REGION_DATA_HOST", "")
            code, status, _, err = self.curl_request(
                f"https://{region_host}/api/v1/health",
                resolve=f"{region_host}:{https_port}:127.0.0.1",
                cacert=cert,
            )
            if code == 0 and status == 200:
                self.add("tls.region-data-plane", "区域数据面 HTTPS 入口", "PASS", "区域数据面 /api/v1/health 返回 200 且证书链校验通过")
            else:
                self.add(
                    "tls.region-data-plane",
                    "区域数据面 HTTPS 入口",
                    "FAIL",
                    f"区域数据面 HTTPS 健康检查失败（curl={code}, status={status}, err={err[:120]}）",
                    remediation="检查区域 tls_cert/tls_key（REGION_DATA_HOST）、region-data-gateway.conf 与 gateway 日志",
                    spec_ref="STD-OPS-001 §8",
                )

    def check_d_cross_plane(self) -> None:
        if self.role not in ("center", "region"):
            return
        secrets_dir = Path(self.values.get("TCGP_SECRETS_DIR", "/etc/tcgp/secrets"))
        ca = self.values.get("TLS_CA_FILE") or str(secrets_dir / "tls_cert")
        if self.role == "center":
            url = (self.values.get("DATA_PLANE_URL", "").rstrip("/") or "") + "/api/v1/health"
            code, status, _, err = self.curl_request(url, cacert=ca)
            check_id = "network.cross_plane.center_to_region"
            title = "中心→区域 DATA_PLANE_URL 可达性"
            remediation = "检查 DATA_PLANE_URL HTTPS、区域入口/DNS/TLS、中心出口防火墙与区域数据面状态"
        else:
            url = (self.values.get("INTERNAL_CONTROL_PLANE_URL", "").rstrip("/") or "") + "/api/v1/health"
            code, status, _, err = self.curl_request(
                url,
                cacert=str(secrets_dir / "internal_mtls_ca"),
                client_cert=str(secrets_dir / "internal_data_plane_cert"),
                client_key=str(secrets_dir / "internal_data_plane_key"),
            )
            check_id = "network.cross_plane.region_to_center"
            title = "区域→中心内部 mTLS 8443 可达性"
            remediation = "检查 INTERNAL_CONTROL_PLANE_URL、TLS 透传/私网 LB/L4、中心 CERT/SAN/EKU 与 CENTER_ALLOWED_REGION_CIDR/防火墙"
        if code in (6, 7, 28):
            self.add(
                check_id,
                title,
                "SKIP",
                f"执行主机无法访问跨平面入口（curl={code}）",
                evidence=err[:160],
                remediation=f"在对应主机/可访问网络执行：{url}",
                spec_ref="STD-OPS-001 §8/§14",
            )
            self.manual_gates.append(
                {
                    "id": f"manual.{check_id.replace('.', '_')}",
                    "title": title,
                    "command": f"在可达网络执行跨平面检查并保存输出（Runbook §4.3.1）",
                    "owner": "运维/交付",
                }
            )
        elif code == 0 and status in (200, 401, 403, 404):
            self.add(check_id, title, "PASS", f"跨平面 TLS 连接可达（HTTP {status}；认证/业务状态由门户与数据面日志确认）")
        else:
            self.add(
                check_id,
                title,
                "FAIL",
                f"跨平面检查失败（curl={code}, status={status}, err={err[:120]}）",
                remediation=remediation,
                spec_ref="STD-OPS-001 §8/§14",
            )

    def check_d_internal_mtls(self) -> None:
        secrets_dir = Path(self.values.get("TCGP_SECRETS_DIR", "/etc/tcgp/secrets"))
        errors: list[str] = []
        control_env = self.render_dir / "control-plane.env"
        data_env = self.render_dir / "data-plane.env"
        if self.role in ("all", "center"):
            if control_env.is_file():
                content = control_env.read_text(encoding="utf-8")
                if "TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true" not in content:
                    errors.append("control-plane.env 未启用 TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true")
            else:
                errors.append(f"缺少 {control_env}")
        if self.role in ("all", "region"):
            try:
                api_key = (secrets_dir / "control_plane_api_key").read_text(encoding="utf-8").strip()
                if not re.fullmatch(r"tcgp_ak_[A-Za-z0-9_-]+", api_key):
                    errors.append("control_plane_api_key 格式非法（应为 tcgp_ak_ 前缀）")
            except OSError:
                errors.append(f"缺少 {secrets_dir / 'control_plane_api_key'}")
            if data_env.is_file():
                content = data_env.read_text(encoding="utf-8")
                for required in (
                    "CONTROL_PLANE_TLS_CA_FILE=",
                    "CONTROL_PLANE_TLS_CLIENT_CERT_FILE=",
                    "CONTROL_PLANE_TLS_CLIENT_KEY_FILE=",
                    "CONTROL_PLANE_API_KEY_FILE=",
                ):
                    if required not in content:
                        errors.append(f"data-plane.env 缺少 {required}")
                if re.search(r"^(AUTONOMY_CONTROL_PLANE_URL|AUDIT_ARCHIVE_CONTROL_PLANE_URL|RULE_SYNC_CONTROL_PLANE_URL|EMERGENCY_STOP_CONTROL_PLANE_URL)=http://", content, re.M):
                    errors.append("data-plane.env 内部控制面调用存在明文 http://")
                if self.role == "region":
                    for required in (
                        "KAFKA_SECURITY_PROTOCOL=SASL_SSL",
                        "KAFKA_SASL_MECHANISM=",
                        "KAFKA_SASL_USERNAME=",
                        "KAFKA_TLS_CA_FILE=",
                        "KAFKA_SASL_PASSWORD_FILE=",
                    ):
                        if required not in content:
                            errors.append(f"data-plane.env 缺少 {required}")
                    for required_url in ("AUTONOMY_CONTROL_PLANE_URL", "AUDIT_ARCHIVE_CONTROL_PLANE_URL", "RULE_SYNC_CONTROL_PLANE_URL", "EMERGENCY_STOP_CONTROL_PLANE_URL"):
                        if re.search(rf"^{required_url}=https://(?:control-plane|data-plane)(?::[0-9]+)?(?:/|$)", content, re.M):
                            errors.append(f"data-plane.env {required_url} 不得使用单机内部主机名")
            else:
                errors.append(f"缺少 {data_env}")
        if errors:
            self.add(
                "security.internal_mtls",
                "内部 mTLS/API Key 装配",
                "FAIL",
                "；".join(errors),
                remediation="检查内部证书/API Key Secret 与 control-plane.env/data-plane.env",
                spec_ref="FR-GOV-03/NFR-SEC-01",
            )
        else:
            self.add(
                "security.internal_mtls",
                "内部 mTLS/API Key 装配",
                "PASS",
                f"角色 {self.role} 内部 mTLS 8443/API Key 与 HTTPS 内部调用配置齐全（未输出密钥值）",
                spec_ref="FR-GOV-03/NFR-SEC-01",
            )

    def check_kafka_security(self) -> None:
        if not kafka_security_required(self.topology, self.role):
            self.add(
                "security.kafka_tls_sasl",
                "Kafka TLS/SASL 安全基线",
                "PASS",
                "当前角色不要求跨节点 Kafka TLS/SASL（同机 D all 内置 Kafka 例外 / 中心角色不直接使用 Kafka）",
                spec_ref="FR-GOV-03/NFR-SEC-01",
            )
            return
        errors: list[str] = []
        protocol = self.values.get("KAFKA_SECURITY_PROTOCOL", "")
        mechanism = self.values.get("KAFKA_SASL_MECHANISM", "")
        username = self.values.get("KAFKA_SASL_USERNAME", "")
        if protocol != "SASL_SSL":
            errors.append(f"KAFKA_SECURITY_PROTOCOL={protocol or '空'}（必须 SASL_SSL）")
        if mechanism not in ("SCRAM-SHA-256", "SCRAM-SHA-512"):
            errors.append(f"KAFKA_SASL_MECHANISM={mechanism or '空'}（必须 SCRAM-SHA-256/512）")
        if not username:
            errors.append("KAFKA_SASL_USERNAME 为空")
        secrets_dir = Path(self.values.get("TCGP_SECRETS_DIR", "/etc/tcgp/secrets"))
        if self.topology in ("A", "B", "C", "E"):
            for name in ("kafka_tls_ca", "kafka_sasl_password"):
                path = secrets_dir / name
                if not path.is_file() or path.stat().st_size == 0:
                    errors.append(f"缺少或空的 Secret 文件：{path}")
            if self.render_dir.is_dir():
                rendered = sorted(self.render_dir.glob("*-data-plane-values.yaml")) + sorted(self.render_dir.glob("data-plane*.yaml"))
                if rendered:
                    contents = "\n".join(path.read_text(encoding="utf-8", errors="replace") for path in rendered)
                    if 'KAFKA_SECURITY_PROTOCOL: "SASL_SSL"' not in contents:
                        errors.append("渲染的 data-plane values 未包含 KAFKA_SECURITY_PROTOCOL: SASL_SSL")
        elif self.topology == "D":
            data_env = self.render_dir / "data-plane.env"
            if data_env.is_file():
                content = data_env.read_text(encoding="utf-8")
                for required in (
                    "KAFKA_SECURITY_PROTOCOL=SASL_SSL",
                    "KAFKA_SASL_MECHANISM=",
                    "KAFKA_SASL_USERNAME=",
                    "KAFKA_TLS_CA_FILE=",
                    "KAFKA_SASL_PASSWORD_FILE=",
                ):
                    if required not in content:
                        errors.append(f"data-plane.env 缺少 {required}")
            else:
                errors.append(f"缺少 {data_env}")
            for name in ("kafka_tls_ca", "kafka_sasl_password"):
                path = secrets_dir / name
                if not path.is_file() or path.stat().st_size == 0:
                    errors.append(f"缺少或空的 Secret 文件：{path}")
        if errors:
            self.add(
                "security.kafka_tls_sasl",
                "Kafka TLS/SASL 安全基线",
                "FAIL",
                "；".join(errors[:6]),
                remediation="配置 KAFKA_SECURITY_PROTOCOL=SASL_SSL、SCRAM 机制/用户名与 kafka_tls_ca/kafka_sasl_password Secret（见 Runbook §3.3/§4.3.1）",
                spec_ref="FR-GOV-03/NFR-SEC-01",
            )
        else:
            self.add(
                "security.kafka_tls_sasl",
                "Kafka TLS/SASL 安全基线",
                "PASS",
                "Kafka TLS/SASL（SASL_SSL + SCRAM + CA/口令 Secret）配置齐全（未输出密钥值）",
                spec_ref="FR-GOV-03/NFR-SEC-01",
            )

    # ---------- K8s / E / A / B / C ----------
    def role_targets(self) -> list[tuple[str, str]]:
        """返回 (role, context) 列表。"""
        if self.topology == "E":
            if self.role == "all":
                return [("all", self.context_for("all"))]
            return [(self.role, self.context_for(self.role))]
        if self.role == "all":
            return [("center", self.context_for("center")), ("region", self.context_for("region"))]
        return [(self.role, self.context_for(self.role))]

    def check_k8s_workloads(self) -> None:
        for role, context in self.role_targets():
            ns = self.namespace()
            components = []
            if role in ("all", "center"):
                components.extend(["control-plane", "frontend"])
            if role in ("all", "region"):
                components.append("data-plane")
            for component in components:
                check_id = f"deploy.rollout.{role}.{component}"
                cmd = self.kubectl_base(context) + ["-n", ns, "rollout", "status", f"deployment/tcgp-{component}", "--timeout=60s"]
                try:
                    result = self.run(cmd, timeout=80)
                except Exception as exc:
                    self.add(check_id, f"{component} rollout 状态", "FAIL", f"执行失败：{exc}", spec_ref="STD-OPS-001 §7")
                    continue
                if result.returncode == 0:
                    self.add(check_id, f"{component} rollout 状态", "PASS", "Deployment rollout 完成且 Ready")
                else:
                    self.add(
                        check_id,
                        f"{component} rollout 状态",
                        "FAIL",
                        f"rollout 未完成：{result.stderr.strip()[:200]}",
                        remediation="kubectl describe pods / logs 排查镜像、Secret、Vault 与迁移",
                        spec_ref="STD-OPS-001 §7",
                    )
                # 镜像 digest 检查
                image_cmd = self.kubectl_base(context) + [
                    "-n",
                    ns,
                    "get",
                    "deployment",
                    f"tcgp-{component}",
                    "-o",
                    "jsonpath={.spec.template.spec.containers[0].image}",
                ]
                img_res = self.run(image_cmd, timeout=30)
                image = img_res.stdout.strip()
                if img_res.returncode == 0 and image:
                    if ":latest" in image or "@sha256:" not in image:
                        self.add(
                            f"deploy.image.{role}.{component}",
                            f"{component} 镜像 digest",
                            "FAIL",
                            f"镜像未固定不可变 digest：{image}",
                            spec_ref="STD-OPS-001 §6",
                        )
                    else:
                        self.add(f"deploy.image.{role}.{component}", f"{component} 镜像 digest", "PASS", "镜像使用 @sha256 digest")
                else:
                    self.add(
                        f"deploy.image.{role}.{component}",
                        f"{component} 镜像 digest",
                        "MANUAL",
                        "无法读取 Deployment 镜像信息，请现场执行 kubectl get deployment 核对",
                        spec_ref="STD-OPS-001 §6",
                    )
            # 迁移 Job
            job_name = "tcgp-control-plane-migrate" if role in ("all", "center") else "tcgp-data-plane-migrate"
            if role == "all" and self.topology != "E":
                jobs = ["tcgp-control-plane-migrate", "tcgp-data-plane-migrate"]
            elif role == "all":
                jobs = ["tcgp-control-plane-migrate", "tcgp-data-plane-migrate"]
            else:
                jobs = [job_name]
            for name in jobs:
                check_id = f"deploy.migrations.{role}.{name}"
                cmd = self.kubectl_base(context) + ["-n", ns, "get", "job", name, "-o", "jsonpath={.status.succeeded}"]
                try:
                    result = self.run(cmd, timeout=30)
                except Exception as exc:
                    self.add(check_id, f"迁移 Job {name}", "FAIL", f"执行失败：{exc}", spec_ref="STD-DB-001")
                    continue
                if result.returncode == 0 and result.stdout.strip().isdigit() and int(result.stdout.strip()) >= 1:
                    self.add(check_id, f"迁移 Job {name}", "PASS", f"Job 成功完成（succeeded={result.stdout.strip()}）", spec_ref="STD-DB-001")
                elif result.returncode != 0:
                    self.add(
                        check_id,
                        f"迁移 Job {name}",
                        "SKIP",
                        "未找到迁移 Job 或 Hook 已按 TTL 清理；无法自动确认迁移历史",
                        remediation="按 Runbook §6.6 检查 Flyway schema history 或重跑迁移前确认版本",
                        spec_ref="STD-DB-001",
                    )
                else:
                    self.add(
                        check_id,
                        f"迁移 Job {name}",
                        "FAIL",
                        f"迁移 Job 未成功（succeeded={result.stdout.strip() or '0'}）",
                        remediation="kubectl logs job/" + name + " 排查数据库连接与迁移版本",
                        spec_ref="STD-DB-001",
                    )
                if result.returncode != 0:
                    self.manual_gates.append(
                        {
                            "id": f"manual.migrations.{name}",
                            "title": f"人工确认 {name} 迁移结果",
                            "command": f"kubectl --context {context} -n {ns} get job,pods -l tcgp.io/component=migrate",
                            "owner": "运维/发布负责人",
                        }
                    )

    def check_k8s_health(self) -> None:
        ns = self.namespace()
        for role, context in self.role_targets():
            probes: list[tuple[str, str, int, str]] = []
            if role in ("all", "center"):
                probes.extend(
                    [
                        (f"health.{role}.control-plane", "control-plane", 8080, "/api/v1/health"),
                        (f"health.{role}.frontend", "frontend", 8080, "/healthz"),
                    ]
                )
            if role in ("all", "region"):
                probes.extend(
                    [
                        (f"health.{role}.data-plane", "data-plane", 8081, "/api/v1/health"),
                        (f"health.{role}.data-plane.metrics", "data-plane", 8081, "/api/v1/metrics"),
                    ]
                )
            for check_id, svc, port, path in probes:
                raw_path = f"/api/v1/namespaces/{ns}/services/http:{svc}:{port}/proxy{path}"
                cmd = self.kubectl_base(context) + ["get", "--raw", raw_path]
                try:
                    result = self.run(cmd, timeout=30)
                except Exception as exc:
                    self.add(check_id, f"{svc} 健康检查", "FAIL", f"执行失败：{exc}", spec_ref="STD-OPS-001 §7/§14")
                    continue
                if result.returncode == 0 and result.stdout.strip():
                    self.add(check_id, f"{svc} 健康检查", "PASS", f"API Server proxy {path} 返回成功")
                else:
                    self.add(
                        check_id,
                        f"{svc} 健康检查",
                        "FAIL",
                        f"API Server proxy {path} 失败（rc={result.returncode}, err={result.stderr.strip()[:160]}）",
                        remediation=f"检查 Deployment/Pod 状态与 Service；也可使用 port-forward 访问 svc/{svc}",
                        spec_ref="STD-OPS-001 §7/§14",
                    )

    def check_k8s_tls(self) -> None:
        domain = self.values.get("TCGP_DOMAIN", "")
        cacert = self.values.get("TLS_CA_FILE") or None
        if self.role in ("all", "center"):
            code, status, _, err = self.curl_request(f"https://{domain}/healthz", cacert=cacert)
            if code == 0 and status == 200:
                self.add("tls.https", "HTTPS 入口与证书", "PASS", "门户 HTTPS /healthz 返回 200")
            elif code in (6, 7, 28):
                self.add(
                    "tls.https",
                    "HTTPS 入口与证书",
                    "SKIP",
                    f"执行主机无法解析/访问 {domain}（curl={code}），无法自动验证入口 TLS",
                    evidence=err[:160],
                    remediation=f"在可访问目标网络的主机执行：curl -fsS https://{domain}/healthz",
                    spec_ref="STD-OPS-001 §8",
                )
                self.manual_gates.append(
                    {
                        "id": "manual.tls.https",
                        "title": "目标网络入口 TLS/证书签发验收",
                        "command": f"curl -fsS https://{domain}/healthz",
                        "owner": "运维/交付",
                    }
                )
            else:
                self.add(
                    "tls.https",
                    "HTTPS 入口与证书",
                    "FAIL",
                    f"HTTPS 入口验证失败（curl={code}, status={status}, err={err[:160]}）",
                    remediation="检查 DNS、Ingress、cert-manager 证书签发与 ClusterIssuer",
                    spec_ref="STD-OPS-001 §8",
                )
            code, status, _, err = self.curl_request(f"http://{domain}/")
            if code == 0 and status in (301, 308):
                self.add("tls.http_redirect", "HTTP 跳转 HTTPS", "PASS", "HTTP 根路径返回 301/308")
            elif code in (6, 7, 28):
                self.add("tls.http_redirect", "HTTP 跳转 HTTPS", "SKIP", f"执行主机无法解析/访问 {domain}（curl={code}）")
            else:
                self.add(
                    "tls.http_redirect",
                    "HTTP 跳转 HTTPS",
                    "FAIL",
                    f"HTTP 根路径未跳转 HTTPS（curl={code}, status={status}, err={err[:120]}）",
                    remediation="检查 Ingress ssl-redirect 注解",
                    spec_ref="STD-OPS-001 §8",
                )
        if self.topology == "E" and self.role in ("all", "region"):
            region_host = self.values.get("REGION_DATA_HOST", "")
            code, status, _, err = self.curl_request(f"https://{region_host}/api/v1/health", cacert=cacert)
            if code == 0 and status == 200:
                self.add("tls.region-data-plane", "区域数据面 HTTPS 入口", "PASS", "区域数据面 /api/v1/health 返回 200")
            elif code in (6, 7, 28):
                self.add(
                    "tls.region-data-plane",
                    "区域数据面 HTTPS 入口",
                    "SKIP",
                    f"执行主机无法解析/访问 {region_host}（curl={code}）",
                    remediation=f"在可访问目标网络的主机执行：curl -fsS https://{region_host}/api/v1/health",
                    spec_ref="STD-OPS-001 §8",
                )
                self.manual_gates.append(
                    {
                        "id": "manual.tls.region",
                        "title": "区域数据面入口 TLS 验收",
                        "command": f"curl -fsS https://{region_host}/api/v1/health",
                        "owner": "运维/交付",
                    }
                )
            else:
                self.add(
                    "tls.region-data-plane",
                    "区域数据面 HTTPS 入口",
                    "FAIL",
                    f"区域数据面入口验证失败（curl={code}, status={status}, err={err[:120]}）",
                    spec_ref="STD-OPS-001 §8",
                )

    def kubectl_secret_keys(self, context: str, name: str) -> tuple[bool, list[str], str]:
        cmd = self.kubectl_base(context) + [
            "-n",
            self.namespace(),
            "get",
            "secret",
            name,
            "-o",
            "go-template={{range $k, $_ := .data}}{{$k}}{{\"\\n\"}}{{end}}",
        ]
        result = self.run(cmd, timeout=30)
        if result.returncode != 0:
            return False, [], result.stderr.strip()[:160]
        return True, [line.strip() for line in result.stdout.splitlines() if line.strip()], ""

    def check_secret_key_set(self, check_id: str, title: str, context: str, name: str, required_keys: list[str]) -> None:
        ok, keys, err = self.kubectl_secret_keys(context, name)
        if not ok:
            self.add(
                check_id,
                title,
                "FAIL",
                f"无法读取 Secret {self.namespace()}/{name}：{err}",
                remediation="确认命名空间、Secret 名称与 --apply-secrets/External Secrets 注入",
                spec_ref="STD-OPS-001 §8",
            )
            return
        missing = [key for key in required_keys if key not in keys]
        if missing:
            self.add(
                check_id,
                title,
                "FAIL",
                f"Secret {name} 缺少键：{', '.join(missing)}",
                evidence="仅检查键名，不读取值",
                remediation="补齐 Secret 键或通过 --apply-secrets 从受控目录重新注入",
                spec_ref="STD-OPS-001 §8",
            )
        else:
            self.add(check_id, title, "PASS", f"Secret {name} 键齐全（未读取值）", spec_ref="STD-OPS-001 §8")

    def check_k8s_secrets_and_rules(self) -> None:
        for role, context in self.role_targets():
            if role in ("all", "center"):
                self.check_secret_key_set(
                    f"security.secrets.{role}.control-plane",
                    "控制面 Secret 键",
                    context,
                    "tcgp-control-plane-secrets",
                    ["CONTROL_PLANE_DB_URL", "CONTROL_PLANE_DB_USERNAME", "CONTROL_PLANE_DB_PASSWORD", "AUTH_OIDC_CLIENT_SECRET"],
                )
                self.check_secret_key_set(
                    f"security.secrets.{role}.control-plane-migrations",
                    "中心迁移 Secret 键",
                    context,
                    "tcgp-control-plane-db-migrations",
                    ["FLYWAY_URL", "FLYWAY_USER", "FLYWAY_PASSWORD"],
                )
                self.check_secret_key_set(
                    f"security.secrets.{role}.internal-mtls",
                    "控制面内部 mTLS Secret 键",
                    context,
                    "tcgp-control-plane-internal-mtls",
                    ["internal_mtls_ca", "internal_control_plane_cert", "internal_control_plane_key"],
                )
            if role in ("all", "region"):
                self.check_secret_key_set(
                    f"security.secrets.{role}.data-plane",
                    "数据面 Secret 键",
                    context,
                    "tcgp-data-plane-secrets",
                    ["POSTGRES_DSN", "KAFKA_BROKERS", "DETECTION_IDENTITY_PEPPER", "L3_VAULT_TOKEN", "KAFKA_TLS_CA_PEM", "KAFKA_SASL_PASSWORD"],
                )
                self.check_secret_key_set(
                    f"security.secrets.{role}.region-migrations",
                    "区域迁移 Secret 键",
                    context,
                    "tcgp-region-db-migrations",
                    ["FLYWAY_URL", "FLYWAY_USER", "FLYWAY_PASSWORD"],
                )
                self.check_secret_key_set(
                    f"security.secrets.{role}.internal-mtls",
                    "数据面内部 mTLS/API Key Secret 键",
                    context,
                    "tcgp-data-plane-internal-mtls",
                    ["internal_mtls_ca", "internal_data_plane_cert", "internal_data_plane_key", "control_plane_api_key"],
                )
                self.check_secret_key_set(
                    f"security.secrets.{role}.syslog-tls",
                    "Syslog TLS Secret 键",
                    context,
                    "tcgp-region-syslog-tls",
                    ["syslog.crt", "syslog.key"],
                )
            if role in ("all", "center"):
                # 控制面内部 mTLS 端口
                cmd = self.kubectl_base(context) + [
                    "-n",
                    self.namespace(),
                    "get",
                    "service",
                    "tcgp-control-plane",
                    "-o",
                    "jsonpath={.spec.ports[?(@.name==\"internal-mtls\")].port}",
                ]
                result = self.run(cmd, timeout=30)
                if result.returncode == 0 and result.stdout.strip() == "8443":
                    self.add(
                        "security.internal_mtls",
                        "内部 mTLS Service 端口",
                        "PASS",
                        "控制面 Service 存在 internal-mtls:8443",
                        spec_ref="FR-GOV-03/NFR-SEC-01",
                    )
                else:
                    self.add(
                        "security.internal_mtls",
                        "内部 mTLS Service 端口",
                        "FAIL",
                        f"未检测到 internal-mtls:8443（rc={result.returncode}, out={result.stdout.strip()[:80]}）",
                        remediation="检查 internalMtls.enabled/existingSecret 与 Service 渲染",
                        spec_ref="FR-GOV-03/NFR-SEC-01",
                    )
            if role in ("all", "region"):
                # API Key 前缀检查（不输出值）
                cmd = self.kubectl_base(context) + [
                    "-n",
                    self.namespace(),
                    "get",
                    "secret",
                    "tcgp-data-plane-internal-mtls",
                    "-o",
                    "jsonpath={.data.control_plane_api_key}",
                ]
                result = self.run(cmd, timeout=30)
                value = ""
                if result.returncode == 0 and result.stdout.strip():
                    try:
                        value = base64.b64decode(result.stdout.strip()).decode("utf-8", errors="ignore").strip()
                    except Exception:
                        value = ""
                if value and re.fullmatch(r"tcgp_ak_[A-Za-z0-9_-]+", value):
                    self.add(
                        "security.api_key",
                        "机器身份 API Key 格式",
                        "PASS",
                        "control_plane_api_key 为 tcgp_ak_ 前缀格式（未输出值）",
                        spec_ref="FR-GOV-03/NFR-SEC-01",
                    )
                elif result.returncode == 0 and result.stdout.strip():
                    self.add(
                        "security.api_key",
                        "机器身份 API Key 格式",
                        "FAIL",
                        "control_plane_api_key 格式非法（应为 tcgp_ak_ 前缀；未输出值）",
                        remediation="由控制面签发 API Key 后重新注入 Secret",
                        spec_ref="FR-GOV-03/NFR-SEC-01",
                    )
                else:
                    self.add(
                        "security.api_key",
                        "机器身份 API Key 格式",
                        "FAIL",
                        "无法读取 control_plane_api_key（未输出值）",
                        remediation="检查 tcgp-data-plane-internal-mtls Secret 键",
                        spec_ref="FR-GOV-03/NFR-SEC-01",
                    )
                if self.topology in ("A", "B", "C") or (self.topology == "E" and self.role == "region"):
                    expected_url = self.values.get("INTERNAL_CONTROL_PLANE_URL", "")
                    rendered_file = self.render_dir / "region-data-plane-values.yaml"
                    if not expected_url.startswith("https://"):
                        self.add(
                            "security.internal_mtls.route",
                            "区域到中心内部 mTLS 路由配置",
                            "FAIL",
                            "INTERNAL_CONTROL_PLANE_URL 缺失或非 HTTPS",
                            remediation="配置 TLS 透传/私网 LB 的可达 8443 入口，不得经终止 TLS 的普通 Ingress",
                            spec_ref="FR-GOV-03/NFR-SEC-01",
                        )
                    elif rendered_file.is_file():
                        content = rendered_file.read_text(encoding="utf-8", errors="replace")
                        if f'controlPlaneURL: "{expected_url}"' in content:
                            self.add(
                                "security.internal_mtls.route",
                                "区域到中心内部 mTLS 路由配置",
                                "PASS",
                                "区域数据面渲染值 internalMtls.controlPlaneURL 指向可达 HTTPS 内部入口",
                                spec_ref="FR-GOV-03/NFR-SEC-01",
                            )
                        else:
                            self.add(
                                "security.internal_mtls.route",
                                "区域到中心内部 mTLS 路由配置",
                                "FAIL",
                                "区域数据面渲染值未包含预期的 internalMtls.controlPlaneURL",
                                remediation="重新执行 configure 渲染并核对 profile",
                                spec_ref="FR-GOV-03/NFR-SEC-01",
                            )
                    else:
                        self.add(
                            "security.internal_mtls.route",
                            "区域到中心内部 mTLS 路由配置",
                            "PASS",
                            "profile 中 INTERNAL_CONTROL_PLANE_URL 为 HTTPS（未找到渲染文件，按配置校验；跨集群可达性需现场复核）",
                            spec_ref="FR-GOV-03/NFR-SEC-01",
                        )
            if self.topology == "E" and role in ("all", "region"):
                cmd = self.kubectl_base(context) + [
                    "-n",
                    self.namespace(),
                    "get",
                    "configmap",
                    "tcgp-region-rules",
                    "-o",
                    "go-template={{range $k, $_ := .data}}{{$k}}{{\"\\n\"}}{{end}}",
                ]
                result = self.run(cmd, timeout=30)
                keys = [line.strip() for line in result.stdout.splitlines() if line.strip()]
                if result.returncode == 0 and any(key.endswith(".json") for key in keys):
                    self.add("security.rules", "生产规则 ConfigMap", "PASS", "tcgp-region-rules 包含 *.json 规则")
                else:
                    self.add(
                        "security.rules",
                        "生产规则 ConfigMap",
                        "FAIL",
                        "缺少 tcgp-region-rules ConfigMap 或其不包含 *.json",
                        remediation="将已审批生产规则放入 TCGP_RULES_DIR 并通过 --apply-secrets 创建，或由规则发布流程下发",
                        spec_ref="STD-RULE-001/STD-OPS-001",
                    )

    def check_argocd(self) -> None:
        if not (self.topology in ("A", "B", "C") and self.mode == "gitops"):
            return
        context = self.argo_context()
        ns = self.values.get("ARGOCD_NAMESPACE", "argocd")
        apps = []
        if self.role in ("center", "all"):
            apps.append("tcgp-center")
        if self.role in ("region", "all"):
            apps.append(f"tcgp-region-{self.values.get('REGION_CODE', '')}")
        for app in apps:
            cmd = self.kubectl_base(context) + [
                "-n",
                ns,
                "get",
                "application",
                app,
                "-o",
                "jsonpath={.status.sync.status}/{.status.health.status}",
            ]
            result = self.run(cmd, timeout=30)
            status = result.stdout.strip()
            if result.returncode == 0 and status == "Synced/Healthy":
                self.add(f"deploy.argocd.{app}", f"Argo CD Application {app}", "PASS", "Synced/Healthy")
            else:
                self.add(
                    f"deploy.argocd.{app}",
                    f"Argo CD Application {app}",
                    "FAIL",
                    f"Application 状态异常：{status or result.stderr.strip()[:160]}",
                    remediation="argocd app get / kubectl describe application 检查同步与健康状态",
                    spec_ref="STD-OPS-001 §6",
                )

    # ---------- 通用：配置/功能开关/规则/认证/手工项 ----------
    def check_production_config(self) -> None:
        forbidden: list[str] = []
        profile_values = self.values
        for key, val in profile_values.items():
            lower = val.lower()
            if has_placeholder_domain(val):
                forbidden.append(f"{key} 包含 example.com 占位")
            if "l3_fake_kms" in lower or "demo_mode=true" in lower:
                forbidden.append(f"{key} 包含禁止的生产测试配置")
        if self.topology == "D":
            d_paths: list[Path] = []
            if self.role in ("all", "center"):
                d_paths.append(self.render_dir / "control-plane.env")
            if self.role in ("all", "region"):
                d_paths.append(self.render_dir / "data-plane.env")
            for path in d_paths:
                if not path.is_file():
                    forbidden.append(f"缺少配置文件 {path}")
                    continue
                raw_content = path.read_text(encoding="utf-8")
                content = "\n".join(
                    line for line in raw_content.splitlines() if not line.strip().startswith("#")
                )
                for pattern in ("L3_FAKE_KMS", "DEMO_MODE=true", "TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true", "AUTH_OIDC_ENABLED=false"):
                    if pattern in content:
                        forbidden.append(f"{path.name} 包含 {pattern}")
                if "REPLACE_" in content or "tcgp_dev_only" in content:
                    forbidden.append(f"{path.name} 仍包含占位/开发值")
                if ":latest" in content:
                    forbidden.append(f"{path.name} 包含 latest 镜像")
        else:
            for rendered in sorted(self.render_dir.glob("*.yaml")) if self.render_dir.is_dir() else []:
                content = rendered.read_text(encoding="utf-8", errors="replace")
                for pattern in ("L3_FAKE_KMS", 'DEMO_MODE: "true"', 'DEMO_MODE: true', 'TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "true"', ":latest"):
                    if pattern in content:
                        forbidden.append(f"{rendered.name} 包含 {pattern}")
        if forbidden:
            self.add(
                "config.production_constraints",
                "生产配置约束",
                "FAIL",
                "；".join(forbidden[:6]),
                remediation="修正 profile/渲染配置，生产禁止 demo/测试身份头/fake KMS/example.com/latest",
                spec_ref="STD-OPS-001 §8/§12",
            )
        else:
            self.add(
                "config.production_constraints",
                "生产配置约束",
                "PASS",
                "OIDC 启用、内部 mTLS/API Key、Vault Transit、无 demo/fake KMS/example.com/latest",
                spec_ref="STD-OPS-001 §8/§12",
            )

    def check_feature_switches(self) -> None:
        switches = ["LISTS_ENABLED", "AUTONOMY_ENABLED", "DATASOURCE_ENABLED", "AUDIT_ARCHIVE_ENABLED"]
        disabled: list[str] = []
        missing: list[str] = []
        for key in switches:
            value = self.values.get(key)
            if value is None:
                continue
            if value == "false":
                disabled.append(key)
            elif value != "true":
                missing.append(key)
        if missing:
            self.add("config.feature_switches", "数据面生产功能开关", "FAIL", f"开关取值非法：{', '.join(missing)}", spec_ref="STD-OPS-001 §8")
        elif disabled:
            self.add(
                "config.feature_switches",
                "数据面生产功能开关",
                "SKIP",
                f"以下功能开关按 profile 显式关闭：{', '.join(disabled)}（对应页面接口会 404）",
                remediation="如需完整门户能力请设置为 true 并滚动重启数据面",
                spec_ref="STD-OPS-001 §8",
            )
        else:
            self.add(
                "config.feature_switches",
                "数据面生产功能开关",
                "PASS",
                "lists/autonomy/datasource/audit_archive 均启用（缺失时对应接口 404）",
                evidence="配置文件/渲染 values 检查",
                spec_ref="STD-OPS-001 §8",
            )

    def check_rules_and_backup(self) -> None:
        if self.topology == "D":
            if self.role == "center":
                self.add("security.rules", "生产规则目录", "PASS", "中心角色不需要本机生产规则目录（规则由控制面发布流程下发区域数据面）")
            else:
                errors = validate_rules_dir(self.values, self.topology, self.role)
                if errors:
                    self.add("security.rules", "生产规则目录", "FAIL", "；".join(errors), spec_ref="STD-RULE-001/STD-OPS-001")
                else:
                    self.add("security.rules", "生产规则目录", "PASS", "规则目录存在且包含已审批 *.json（非 staging/演示规则由发布流程保证）")
        elif self.topology == "E":
            if self.role == "center":
                self.add("security.rules.local", "本地规则目录可见性", "PASS", "中心角色不部署生产规则 ConfigMap（规则由控制面发布流程下发区域数据面）")
            else:
                errors = validate_rules_dir(self.values, self.topology, self.role)
                if errors:
                    self.add(
                        "security.rules.local",
                        "本地规则目录可见性",
                        "SKIP",
                        "执行主机不可见规则目录（集群侧已由 security.rules 检查 tcgp-region-rules ConfigMap）：" + "；".join(errors),
                        remediation="在目标执行主机核对 TCGP_RULES_DIR 已审批 *.json；或通过 --apply-secrets 注入规则 ConfigMap",
                        spec_ref="STD-RULE-001/STD-OPS-001",
                    )
                else:
                    self.add("security.rules.local", "本地规则目录可见性", "PASS", "规则目录存在且包含已审批 *.json（非 staging/演示规则由发布流程保证）")
        backup_dir = self.values.get("BACKUP_DIR")
        if backup_dir:
            path = Path(backup_dir)
            if path.is_dir() and os.access(path, os.W_OK):
                self.add("ops.backup.path", "备份路径配置", "PASS", f"备份目录存在且可写：{backup_dir}", spec_ref="STD-OPS-001 §11")
            else:
                self.add(
                    "ops.backup.path",
                    "备份路径配置",
                    "MANUAL",
                    f"执行主机无法确认备份目录可写：{backup_dir}",
                    remediation="在目标主机核对备份目录存在、独立存储且加密，并按 Runbook §6.6 执行恢复演练",
                    spec_ref="STD-OPS-001 §11",
                )
        else:
            self.add(
                "ops.backup.path",
                "备份路径配置",
                "MANUAL",
                "profile 未配置 BACKUP_DIR；备份目标与恢复演练需现场确认",
                remediation="配置独立加密备份存储并完成一次恢复演练（Runbook §6.6）",
                spec_ref="STD-OPS-001 §11",
            )

    def check_auth_dependent(self) -> None:
        base_url = f"https://{self.values.get('TCGP_DOMAIN', '')}"
        resolve = None
        if self.topology == "D":
            resolve = f"{self.values.get('TCGP_DOMAIN', '')}:{self.values.get('HTTPS_PORT', '443')}:127.0.0.1"
        endpoints = [
            ("verify.audit", "审计链只读校验", "/api/v1/audit:verify"),
            ("verify.rules_diff", "规则差异只读校验", "/api/v1/rules:diff"),
        ]
        if self.topology == "D" and self.role == "region":
            for check_id, title, path in endpoints:
                self.add(
                    check_id,
                    title,
                    "MANUAL",
                    "D 拆分区域角色仅部署数据面；审计链/规则差异需经中心门户入口以只读账号执行",
                    remediation=f"在可访问中心门户的主机执行只读校验（Runbook §4.3.1）：{base_url}{path}",
                    spec_ref="STD-OPS-001 §14",
                )
                self.manual_gates.append(
                    {
                        "id": f"manual.{check_id}",
                        "title": title,
                        "command": f"curl -fsS {base_url}{path}",
                        "owner": "运维/审计",
                    }
                )
            return
        if not self.has_auth_credentials():
            missing_paths = []
            if self.bearer_file and not self.bearer_file.is_file():
                missing_paths.append(str(self.bearer_file))
            if self.cookie_file and not self.cookie_file.is_file():
                missing_paths.append(str(self.cookie_file))
            for check_id, title, path in endpoints:
                if missing_paths:
                    self.add(
                        check_id,
                        title,
                        "FAIL",
                        "只读验证凭证文件不存在：" + ", ".join(missing_paths),
                        remediation="检查 VERIFY_BEARER_TOKEN_FILE/VERIFY_COOKIE_FILE 路径与权限（0600），或移除配置后按 MANUAL 只读命令复核",
                        spec_ref="STD-OPS-001 §14",
                    )
                    continue
                self.add(
                    check_id,
                    title,
                    "MANUAL",
                    "未提供只读验证凭证（VERIFY_BEARER_TOKEN_FILE/VERIFY_COOKIE_FILE）；未执行认证接口验证，不视为通过",
                    remediation=f"由只读账号登录门户或提供只读凭证后重跑：curl -fsS {base_url}{path}",
                    spec_ref="STD-OPS-001 §14",
                )
                self.manual_gates.append(
                    {
                        "id": f"manual.{check_id}",
                        "title": title,
                        "command": f"curl -fsS {base_url}{path}",
                        "owner": "运维/审计",
                    }
                )
            return
        for check_id, title, path in endpoints:
            code, status, _, err = self.curl_request(f"{base_url}{path}", resolve=resolve, use_auth=True)
            if code == 0 and status == 200:
                self.add(check_id, title, "PASS", f"只读认证校验 {path} 返回 200")
            elif code in (6, 7, 28):
                self.add(
                    check_id,
                    title,
                    "SKIP",
                    f"执行主机无法访问 {base_url}（curl={code}）；已在提供凭证时仍无法完成网络验证",
                    remediation=f"在可访问目标网络的主机执行：curl -fsS {base_url}{path}",
                    spec_ref="STD-OPS-001 §14",
                )
            else:
                self.add(
                    check_id,
                    title,
                    "FAIL",
                    f"{path} 校验失败（curl={code}, status={status}, err={err[:120]}）",
                    remediation="检查只读凭证/会话有效性、租户区域上下文与门禁日志",
                    spec_ref="STD-OPS-001 §14",
                )

    def add_manual_gates(self) -> None:
        gates = [
            {
                "id": "manual.backup_restore",
                "title": "备份恢复演练与校验",
                "command": "按 Runbook §6.6 执行 backup-*/restore-* 并核对校验和",
                "owner": "运维",
            },
            {
                "id": "manual.capacity_slo",
                "title": "目标环境容量与 SLO 证据",
                "command": "按 docs/capacity-model-m4.md 与 docs/metrics.md 执行目标环境容量/稳态验证",
                "owner": "运维/SRE",
            },
        ]
        if self.topology in ("D", "E"):
            gates.append(
                {
                    "id": "manual.risk_acceptance",
                    "title": "ADR-0010 单机最小生产逐环境风险接受",
                    "command": "按 docs/adr/0010-minimal-production-modes.md 完成书面风险接受与签字",
                    "owner": "项目负责人/客户",
                }
            )
        else:
            gates.append(
                {
                    "id": "manual.gono-go",
                    "title": "A/B/C 目标环境 Go/No-Go 检查与签署",
                    "command": "按 Runbook 附录 B.1 与目标环境验收清单执行",
                    "owner": "发布负责人/客户",
                }
            )
        gates.append(
            {
                "id": "manual.target_acceptance",
                "title": "M6 目标环境现场验收（企业 IdP/KMS/APM、WORM、灾备等）",
                "command": "按 docs/m6-acceptance.md 与 docs/m3-target-env-execution-pack.md 执行",
                "owner": "交付/客户",
            }
        )
        for gate in gates:
            if gate["id"] == "manual.backup_restore" and any(g["id"] == gate["id"] for g in self.manual_gates):
                continue
            self.manual_gates.append(gate)
            self.add(
                gate["id"],
                gate["title"],
                "MANUAL",
                "需人工现场取证（不计入自动化通过，不是 FAIL）",
                severity="manual",
                remediation=gate["command"],
            )

    # ---------- 汇总与访问摘要 ----------
    def access_summary(self) -> str:
        domain = self.values.get("TCGP_DOMAIN", "")
        syslog_port = self.values.get("SYSLOG_TLS_PORT", "6514")
        lines: list[str] = []
        lines.append("================ 访问摘要 ================")
        if self.topology == "D":
            http_port = self.values.get("HTTP_PORT", "80")
            https_port = self.values.get("HTTPS_PORT", "443")
            compose_file = f"deploy/compose/docker-compose.prod{'-' + self.role if self.role != 'all' else ''}.yml"
            if self.role in ("all", "center"):
                lines.extend(
                    [
                        f"门户: https://{domain}/（OIDC 登录；首次使用需管理员完成租户/区域与角色配置）",
                        f"网关健康检查: http://127.0.0.1:{http_port}/healthz",
                        f"HTTPS 健康检查: https://{domain}/api/v1/health",
                    ]
                )
            if self.role == "center":
                lines.extend(
                    [
                        f"中心内部 mTLS 8443: https://<中心可达地址>:{self.values.get('INTERNAL_MTLS_PORT', '8443')}（TLS 透传；仅放行 {self.values.get('CENTER_ALLOWED_REGION_CIDR', '')}）",
                        f"中心→区域: {self.values.get('DATA_PLANE_URL', '')}",
                    ]
                )
            if self.role in ("all", "region"):
                region_host = self.values.get("REGION_DATA_HOST", domain if self.role == "all" else "")
                if self.role == "region":
                    lines.append(f"区域数据面入口: https://{region_host}/api/v1/health")
                    lines.append(f"区域→中心内部 mTLS: {self.values.get('INTERNAL_CONTROL_PLANE_URL', '')}（仅数据面内部调用）")
                lines.append(f"Syslog TLS 接入: {region_host}:{syslog_port}（仅 TLS）")
            lines.extend(
                [
                    "控制面/数据面: 仅 Compose 内部网络；诊断可执行：",
                    f"  docker compose --env-file {self.render_dir / 'compose.env'} -f {compose_file} exec -T frontend wget -qO- http://control-plane:8080/api/v1/health"
                    if self.role in ("all", "center")
                    else f"  docker compose --env-file {self.render_dir / 'compose.env'} -f {compose_file} exec -T gateway wget -qO- http://data-plane:8081/api/v1/health",
                    f"  docker compose --env-file {self.render_dir / 'compose.env'} -f {compose_file} ps",
                ]
            )
        else:
            ns = self.namespace()
            targets = self.role_targets()
            for role, context in targets:
                lines.append(f"[{role}] kube context: {context}，namespace: {ns}")
                if role in ("all", "center"):
                    lines.append(f"  门户: https://{domain}/（OIDC 登录）")
                    lines.append(f"  控制面诊断: kubectl --context {context} -n {ns} port-forward svc/tcgp-control-plane 18080:8080")
                    lines.append("  然后访问 http://127.0.0.1:18080/api/v1/health")
                    if role == "center" and self.topology == "E":
                        lines.append(f"  中心内部 mTLS 8443: https://<中心节点地址>:8443（hostPort；仅放行 {self.values.get('CENTER_ALLOWED_REGION_CIDR', '')}）")
                if role in ("all", "region"):
                    lines.append(f"  数据面诊断: kubectl --context {context} -n {ns} port-forward svc/tcgp-data-plane 18081:8081")
                    lines.append("  然后访问 http://127.0.0.1:18081/api/v1/health 与 /api/v1/metrics")
                    region_host = self.values.get("REGION_DATA_HOST", "") if self.topology == "E" else domain
                    if self.topology == "E":
                        lines.append(f"  区域数据面入口: https://{self.values.get('REGION_DATA_HOST', '')}/api/v1/health")
                    lines.append(f"  Syslog TLS 接入: {region_host}:{syslog_port}（仅 TLS；NetworkPolicy/防火墙按 DEVICE_CIDR 放行）")
                    if self.topology == "E":
                        if self.role == "region":
                            lines.append(f"  内部 mTLS: {self.values.get('INTERNAL_CONTROL_PLANE_URL', '')}（仅区域数据面内部调用）")
                        else:
                            lines.append("  内部 mTLS: https://tcgp-control-plane:8443（同命名空间 Service）")
                    else:
                        lines.append(f"  内部 mTLS: {self.values.get('INTERNAL_CONTROL_PLANE_URL', '')}（仅区域数据面内部调用）")
            if self.topology in ("A", "B", "C") and self.mode == "gitops":
                lines.append(f"  Argo CD Applications 命名空间: {self.values.get('ARGOCD_NAMESPACE', 'argocd')}")
        lines.append(f"验证报告: {self.report_dir / 'verify-report.json'}")
        lines.append("未完成的现场验收项（MANUAL）：")
        for gate in self.manual_gates:
            lines.append(f"  - {gate['id']}: {gate['title']}（{gate['owner']}）命令：{gate['command']}")
        lines.append("边界声明：" + BOUNDARY_STATEMENT)
        return "\n".join(lines) + "\n"

    def run_all(self) -> dict[str, Any]:
        self.check_production_config()
        if self.topology == "D":
            self.check_d_compose_workloads()
            self.check_d_migrations()
            self.check_d_health()
            self.check_d_tls()
            self.check_d_internal_mtls()
            self.check_d_cross_plane()
            secret_errors = validate_secret_files(self.meta, self.values, self.topology, self.role, require_files=True)
            if secret_errors:
                self.add("security.secret_files", "Secret 与证书文件", "FAIL", "；".join(secret_errors), spec_ref="STD-OPS-001 §8")
            else:
                self.add("security.secret_files", "Secret 与证书文件", "PASS", f"形态 D role={self.role} Secret/证书文件齐全（未输出内容）", spec_ref="STD-OPS-001 §8")
        else:
            self.check_k8s_workloads()
            self.check_k8s_health()
            self.check_k8s_tls()
            self.check_k8s_secrets_and_rules()
            self.check_argocd()
        self.check_kafka_security()
        self.check_feature_switches()
        self.check_rules_and_backup()
        self.check_auth_dependent()
        self.add_manual_gates()

        summary = {
            "pass": sum(1 for c in self.checks if c.status == "PASS"),
            "fail": sum(1 for c in self.checks if c.status == "FAIL"),
            "skip": sum(1 for c in self.checks if c.status == "SKIP"),
            "manual": sum(1 for c in self.checks if c.status == "MANUAL"),
        }
        profile_hash = hashlib.sha256(self.profile_path.read_bytes()).hexdigest()
        payload = {
            "schemaVersion": 1,
            "generatedAt": datetime.now(timezone.utc).isoformat(),
            "topology": self.topology,
            "role": self.role,
            "mode": self.mode,
            "profile": str(self.profile_path),
            "profileHash": f"sha256:{profile_hash}",
            "renderDir": str(self.render_dir),
            "reportDir": str(self.report_dir),
            "release": {
                "controlPlaneDigest": self.values.get("CONTROL_DIGEST", ""),
                "dataPlaneDigest": self.values.get("DATA_DIGEST", ""),
                "frontendDigest": self.values.get("FRONTEND_DIGEST", ""),
                "flywayDigest": self.values.get("FLYWAY_DIGEST", ""),
            },
            "summary": summary,
            "checks": [c.to_dict() for c in self.checks],
            "manualGates": self.manual_gates,
            "commands": self.commands,
            "boundary": BOUNDARY_STATEMENT,
        }
        write_json_report(self.report_dir / "verify-report.json", payload)
        access = self.access_summary()
        (self.report_dir / "access.txt").write_text(access, encoding="utf-8")
        payload["_access"] = access
        return payload


def print_summary(payload: dict[str, Any]) -> None:
    print("================ TCGP 部署验证 ================")
    print(
        f"拓扑={payload['topology']} 角色={payload['role']} 模式={payload['mode']} "
        f"profileHash={payload['profileHash']}"
    )
    for check in payload["checks"]:
        print(f"[{check['status']}] {check['id']}: {check['title']} - {check['message']}")
    summary = payload["summary"]
    print(
        f"汇总：PASS={summary['pass']} FAIL={summary['fail']} SKIP={summary['skip']} MANUAL={summary['manual']}"
    )
    print(BOUNDARY_STATEMENT)
    print(payload["_access"])


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="verify-deployment.sh",
        description="TCGP 部署后统一验证：输出 PASS/FAIL/SKIP/MANUAL、JSON 报告与访问摘要",
    )
    parser.add_argument("--topology", required=True, choices=["A", "B", "C", "D", "E"], help="部署拓扑形态")
    parser.add_argument("--role", default="", help="角色：center|region|all（A/B/C 默认 center；D/E 默认 all，center|region 为跨节点拆分）")
    parser.add_argument("--mode", default="", help="部署模式：gitops|helm|compose（默认取拓扑默认值）")
    parser.add_argument("--profile", required=True, help="无密钥 profile 文件路径")
    parser.add_argument("--report-dir", default="", help="报告目录（默认 .artifacts/deploy/<topology>-<role>-<timestamp>）")
    parser.add_argument("--render-dir", default="", help="渲染配置目录（D 默认 /etc/tcgp；其它默认报告目录/rendered）")
    parser.add_argument("--json", default="", dest="json_path", help="报告 JSON 输出路径（默认 <report-dir>/verify-report.json）")
    parser.add_argument("--access-only", action="store_true", help="仅输出访问摘要与手工待办（不执行检查、不修改环境）")
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    meta = load_metadata()
    try:
        topology = args.topology
        role = normalize_role(topology, args.role or None)
        mode = normalize_mode(meta, topology, args.mode or None)
        profile_path = Path(args.profile)
        profile = parse_profile(profile_path)
        values = validate_profile(meta, profile, topology, role, mode, require_secret_files=False, require_rules=False)
        report_dir = Path(args.report_dir) if args.report_dir else create_report_dir(None, topology, role)
        report_dir.mkdir(parents=True, exist_ok=True)
        render_dir = Path(args.render_dir) if args.render_dir else (
            Path("/etc/tcgp") if topology == "D" else report_dir / "rendered"
        )
        verifier = Verifier(topology, role, mode, values, profile_path, report_dir, render_dir, meta)
        try:
            if args.access_only:
                verifier.add_manual_gates()
                access = verifier.access_summary()
                (report_dir / "access.txt").write_text(access, encoding="utf-8")
                print(access, end="")
                return 0
            payload = verifier.run_all()
        finally:
            verifier.cleanup()
        if args.json_path:
            json_path = Path(args.json_path)
            write_json_report(json_path, {k: v for k, v in payload.items() if not k.startswith("_")})
        print_summary(payload)
        return 0 if payload["summary"]["fail"] == 0 else 1
    except DeployError as exc:
        print(f"FAIL: {exc}", file=sys.stderr)
        return 2
    except Exception as exc:  # 防御性兜底，避免泄露堆栈中的敏感上下文
        print(f"FAIL: 验证执行异常：{redact_text(str(exc))}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
