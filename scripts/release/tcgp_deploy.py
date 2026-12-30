#!/usr/bin/env python3
"""TCGP 五形态 one-stop 部署入口实现（由 tcgp-deploy.sh 调用）。

阶段：preflight → configure → deploy → verify（含访问摘要）→ access
退出码：0 成功；1 部署/验证 FAIL；2 用法/profile/预检/配置错误。
"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from typing import Any

LIB_DIR = Path(__file__).resolve().parent
if str(LIB_DIR) not in sys.path:
    sys.path.insert(0, str(LIB_DIR))

from tcgp_deploy_lib import (  # noqa: E402
    CHART_DIR,
    COMPOSE_PROD_FILE,
    DeployError,
    compose_file_for_role,
    ROOT,
    RenderedArtifacts,
    default_role,
    explain_table,
    init_profile_template,
    load_metadata,
    normalize_mode,
    normalize_role,
    parse_profile,
    redact_text,
    render_compose_configs,
    render_kubernetes_configs,
    timestamp_id,
    validate_profile,
    _write_private,
)
from verify_deployment import BOUNDARY_STATEMENT  # noqa: E402


class DeploymentFailure(Exception):
    """部署或验证阶段执行失败（退出码 1）。"""


class Orchestrator:
    def __init__(self, args: argparse.Namespace) -> None:
        self.args = args
        self.meta = load_metadata()
        self.topology = args.topology
        self.role = normalize_role(self.topology, args.role or None)
        self.mode = normalize_mode(self.meta, self.topology, args.mode or None)
        self.profile_path = Path(args.profile)
        self.profile = parse_profile(self.profile_path)
        self.apply_secrets = bool(args.apply_secrets)
        self.dry_run = bool(args.dry_run)
        self.verify_only = bool(args.verify_only)
        self.docker = os.environ.get("DOCKER_BIN", "docker")
        self.kubectl = os.environ.get("KUBECTL_BIN", "kubectl")
        self.helm = os.environ.get("HELM_BIN", "helm")
        self.log_lines: list[str] = []
        base = Path(args.report_base) if getattr(args, "report_base", "") else None
        self.report_dir = Path(args.report_dir) if args.report_dir else (
            (base or (ROOT / ".artifacts" / "deploy")) / f"{self.topology.lower()}-{self.role}-{timestamp_id()}"
        )
        self.report_dir.mkdir(parents=True, exist_ok=True)
        if args.render_dir:
            self.render_dir = Path(args.render_dir)
        elif self.topology == "D":
            self.render_dir = Path("/etc/tcgp")
        else:
            self.render_dir = self.report_dir / "rendered"
        self.values: dict[str, str] = {}

    # ---------- 基础执行与日志 ----------
    def log(self, text: str) -> None:
        text = redact_text(text)
        self.log_lines.append(text)
        print(text, flush=True)

    def flush_log(self) -> None:
        content = "\n".join(self.log_lines).rstrip() + "\n"
        (self.report_dir / "deploy.log").write_text(content, encoding="utf-8")

    def run(
        self,
        cmd: list[str],
        *,
        env_extra: dict[str, str] | None = None,
        input_text: str | None = None,
        timeout: int = 600,
        log_output: bool = True,
        cwd: Path | None = None,
    ) -> subprocess.CompletedProcess[str]:
        env = os.environ.copy()
        if env_extra:
            env.update(env_extra)
        display = redact_text(" ".join(cmd))
        self.log(f"$ {display}")
        result = subprocess.run(
            cmd,
            input=input_text,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
            env=env,
            timeout=timeout,
            cwd=str(cwd or ROOT),
        )
        if log_output:
            if result.stdout and result.stdout.strip():
                self.log(redact_text(result.stdout.rstrip()))
            if result.stderr and result.stderr.strip():
                self.log(redact_text(result.stderr.rstrip()))
        self.log(f"  -> exit {result.returncode}")
        return result

    def fail_output(self, prefix: str, result: subprocess.CompletedProcess[str]) -> str:
        detail = (result.stderr or result.stdout or "").strip()
        return f"{prefix}（exit={result.returncode}）：{redact_text(detail)[-600:]}"

    def _kubectl_apply_generated(self, context: str, create_cmd: list[str], label: str) -> None:
        """执行 create --dry-run=client -o yaml | apply -f -；仅日志路径/固定消息，不打印 Secret YAML 输出。"""
        env = os.environ.copy()
        create_result = subprocess.run(
            create_cmd,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
            env=env,
            timeout=120,
        )
        if create_result.returncode != 0:
            raise DeploymentFailure(
                f"生成 {label} 清单失败（exit={create_result.returncode}）：{redact_text(create_result.stderr).strip()[-300:]}"
            )
        apply_result = subprocess.run(
            [self.kubectl, "--context", context, "-n", self.values.get("NAMESPACE", "tcgp"), "apply", "-f", "-"],
            input=create_result.stdout,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
            env=env,
            timeout=120,
        )
        if apply_result.returncode != 0:
            raise DeploymentFailure(
                f"应用 {label} 失败（exit={apply_result.returncode}）：{redact_text(apply_result.stderr).strip()[-300:]}"
            )

    # ---------- 环境变量映射 ----------
    def _base_k8s_env(self) -> dict[str, str]:
        v = self.values
        return {
            "CONTROL_DIGEST": v.get("CONTROL_DIGEST", ""),
            "DATA_DIGEST": v.get("DATA_DIGEST", ""),
            "FRONTEND_DIGEST": v.get("FRONTEND_DIGEST", ""),
            "FLYWAY_DIGEST": v.get("FLYWAY_DIGEST", ""),
            "CHART": str(CHART_DIR),
            "HELM_BIN": self.helm,
            "KUBECTL_BIN": self.kubectl,
            "NAMESPACE": v.get("NAMESPACE", "tcgp"),
            "INGRESS_CLASS": v.get("INGRESS_CLASS", "nginx"),
            "CLUSTER_ISSUER": v.get("CLUSTER_ISSUER", "letsencrypt-prod"),
            "REQUIRE_SERVICEMONITOR": "1" if v.get("REQUIRE_SERVICEMONITOR") == "true" else "0",
            "REQUIRE_EXTERNAL_KMS": "1",
        }

    def _e_env(self, artifacts: RenderedArtifacts) -> dict[str, str]:
        v = self.values
        env = self._base_k8s_env()
        role = self.role
        env.update(
            {
                "ROLE": role,
                "KUBE_CONTEXT": v.get("KUBE_CONTEXT", ""),
                "TCGP_DOMAIN": v.get("TCGP_DOMAIN", ""),
                "REGION_DATA_HOST": v.get("REGION_DATA_HOST", ""),
                "DATA_PLANE_URL": v.get("DATA_PLANE_URL", ""),
                "INTERNAL_CONTROL_PLANE_URL": v.get("INTERNAL_CONTROL_PLANE_URL", ""),
                "REGION_ID": v.get("REGION_ID", ""),
                "TENANT_ID": v.get("TENANT_ID", ""),
                "DEVICE_CIDR": v.get("DEVICE_CIDR", ""),
                "CENTER_ALLOWED_REGION_CIDR": v.get("CENTER_ALLOWED_REGION_CIDR", ""),
                "KAFKA_SECURITY_PROTOCOL": v.get("KAFKA_SECURITY_PROTOCOL", ""),
                "KAFKA_SASL_MECHANISM": v.get("KAFKA_SASL_MECHANISM", ""),
                "KAFKA_SASL_USERNAME": v.get("KAFKA_SASL_USERNAME", ""),
                "CONTROL_PLANE_EXTRA_VALUES_FILE": str(artifacts.files[f"{role}-control-plane"])
                if f"{role}-control-plane" in artifacts.files
                else "",
                "DATA_PLANE_EXTRA_VALUES_FILE": str(artifacts.files[f"{role}-data-plane"])
                if f"{role}-data-plane" in artifacts.files
                else "",
                "FRONTEND_EXTRA_VALUES_FILE": str(artifacts.files[f"{role}-frontend"])
                if f"{role}-frontend" in artifacts.files
                else "",
            }
        )
        return env

    def _abc_env(self, role: str, artifacts: RenderedArtifacts, context: str) -> dict[str, str]:
        v = self.values
        env = self._base_k8s_env()
        env.update(
            {
                "KUBE_CONTEXT": context,
                "PRECHECK_ROLE": role,
                "REQUIRE_ARGOCD_CRD": "1" if (self.mode == "gitops" and role == "center") else "0",
                "DATA_PLANE_URL": v.get("DATA_PLANE_URL", ""),
                "INTERNAL_CONTROL_PLANE_URL": v.get("INTERNAL_CONTROL_PLANE_URL", ""),
                "CONTROL_PLANE_EXTRA_VALUES_FILE": str(artifacts.files[f"{role}-control-plane"])
                if f"{role}-control-plane" in artifacts.files
                else "",
                "FRONTEND_EXTRA_VALUES_FILE": str(artifacts.files[f"{role}-frontend"])
                if f"{role}-frontend" in artifacts.files
                else "",
                "DATA_PLANE_EXTRA_VALUES_FILE": str(artifacts.files[f"{role}-data-plane"])
                if f"{role}-data-plane" in artifacts.files
                else "",
            }
        )
        return env

    # ---------- 临时渲染 ----------
    def _render_temp(self) -> tuple[tempfile.TemporaryDirectory[str], RenderedArtifacts | dict[str, Path]]:
        temp = tempfile.TemporaryDirectory(prefix="tcgp-preflight-")
        tmp_dir = Path(temp.name)
        if self.topology == "D":
            result: RenderedArtifacts | dict[str, Path] = render_compose_configs(self.values, tmp_dir, role=self.role)
        else:
            result = render_kubernetes_configs(self.meta, self.values, self.topology, self.role, self.mode, tmp_dir)
        return temp, result

    # ---------- 阶段实现 ----------
    def validate_profile_for_run(self) -> None:
        require_secret_files = False
        require_rules = False
        if not self.verify_only:
            if self.topology == "D":
                require_secret_files = True
                require_rules = self.role != "center"
            elif self.topology == "E" and self.apply_secrets:
                require_secret_files = True
                require_rules = self.role != "center"
            elif self.apply_secrets:
                require_secret_files = True
                require_rules = self.role != "center"
        self.values = validate_profile(
            self.meta,
            self.profile,
            self.topology,
            self.role,
            self.mode,
            require_secret_files=require_secret_files,
            require_rules=require_rules,
        )

    def preflight(self) -> None:
        self.log(f"==> preflight（topology={self.topology}, role={self.role}, mode={self.mode}）")
        temp, artifacts = self._render_temp()
        try:
            if self.topology == "D":
                assert isinstance(artifacts, dict)
                env = {
                    "COMPOSE_ENV_FILE": str(artifacts["compose"]),
                    "COMPOSE_FILE": str(compose_file_for_role(self.role)),
                    "COMPOSE_ROLE": self.role,
                    "DOCKER_BIN": self.docker,
                }
                result = self.run(
                    ["bash", str(LIB_DIR / "validate-compose-prod.sh")],
                    env_extra=env,
                )
                if result.returncode != 0:
                    raise DeployError(self.fail_output("形态 D 静态/配置预检失败", result))
            elif self.topology == "E":
                assert isinstance(artifacts, RenderedArtifacts)
                env = self._e_env(artifacts)
                env["CHECK_CLUSTER"] = "0"
                result = self.run(
                    ["bash", str(LIB_DIR / "preflight-k3s-single.sh")],
                    env_extra=env,
                )
                if result.returncode != 0:
                    raise DeployError(self.fail_output("形态 E 静态预检失败", result))
            else:
                assert isinstance(artifacts, RenderedArtifacts)
                roles = ["center", "region"] if self.role == "all" else [self.role]
                for current_role in roles:
                    context = (
                        self.values.get("CENTER_KUBE_CONTEXT", "")
                        if current_role == "center"
                        else self.values.get("REGION_KUBE_CONTEXT", "")
                    )
                    env = self._abc_env(current_role, artifacts, context)
                    env["CHECK_CLUSTER"] = "0"
                    result = self.run(
                        ["bash", str(LIB_DIR / "preflight-production.sh")],
                        env_extra=env,
                    )
                    if result.returncode != 0:
                        raise DeployError(self.fail_output(f"形态 {self.topology} {current_role} 静态预检失败", result))
        finally:
            temp.cleanup()

    def _copy_non_secret_render(self, artifacts: RenderedArtifacts | dict[str, Path], destination: Path) -> None:
        destination.mkdir(parents=True, exist_ok=True)
        if isinstance(artifacts, RenderedArtifacts):
            for path in artifacts.files.values():
                target = destination / path.name
                shutil.copyfile(path, target)
                os.chmod(target, 0o600)
        else:
            # 形态 D 仅落盘不含 Secret 的 compose.env；control-plane.env/data-plane.env 含 Secret 派生值，不在 dry-run 报告目录落盘
            compose = Path(artifacts["compose"])
            target = destination / compose.name
            shutil.copyfile(compose, target)
            os.chmod(target, 0o600)

    def dry_run_plan(self) -> None:
        self.log("==> dry-run：仅执行预检并生成渲染预览/命令计划，不修改主机或集群")
        temp, artifacts = self._render_temp()
        try:
            preview = self.report_dir / "dry-run-rendered"
            self._copy_non_secret_render(artifacts, preview)
            plan = self.plan_commands()
            plan_text = "\n".join(plan) + "\n"
            (self.report_dir / "dry-run-plan.txt").write_text(plan_text, encoding="utf-8")
            self.log(f"渲染预览已写入：{preview}")
            self.log("将执行的命令计划：")
            for item in plan:
                self.log(f"  {item}")
            if self.topology == "D":
                self.log("NOTE: 形态 D 的 control-plane.env/data-plane.env 含 Secret 派生值，仅在 configure 阶段写入 render-dir（0600），dry-run 不落盘。")
                if self.role in ("center", "region"):
                    self.log(f"NOTE: 形态 D 跨主机拆分（role={self.role}）：请在各自主机使用对应 profile 执行；中心先部署，区域后部署（ADR-0019）。")
        finally:
            temp.cleanup()

    def plan_commands(self) -> list[str]:
        if self.topology == "D":
            compose_file = compose_file_for_role(self.role)
            base = f"{self.docker} compose --env-file {self.render_dir / 'compose.env'} -f {compose_file}"
            if self.role == "center":
                steps = [
                    f"COMPOSE_ROLE=center COMPOSE_FILE={compose_file} bash scripts/release/validate-compose-prod.sh（COMPOSE_ENV_FILE={self.render_dir / 'compose.env'}）",
                    f"{base} run --rm migrate-control",
                    f"{base} up -d --wait control-plane frontend gateway",
                ]
            elif self.role == "region":
                steps = [
                    f"COMPOSE_ROLE=region COMPOSE_FILE={compose_file} bash scripts/release/validate-compose-prod.sh（COMPOSE_ENV_FILE={self.render_dir / 'compose.env'}）",
                    f"{base} run --rm migrate-region",
                    f"{base} up -d --wait data-plane gateway",
                ]
            else:
                steps = [
                    f"bash scripts/release/validate-compose-prod.sh（COMPOSE_ENV_FILE={self.render_dir / 'compose.env'}）",
                    f"{base} up -d --wait postgres",
                    f"{base} run --rm db-init",
                    f"{base} run --rm migrate-control",
                    f"{base} run --rm migrate-region",
                    f"{base} up -d --wait control-plane data-plane frontend gateway",
                ]
            steps.append(
                f"python3 scripts/release/verify_deployment.py --topology D --role {self.role} --profile {self.profile_path} --report-dir {self.report_dir} --render-dir {self.render_dir}"
            )
            return steps
        if self.topology == "E":
            ctx = self.values.get("KUBE_CONTEXT", "")
            prefix = self.role
            return [
                f"ROLE={self.role} CONTROL_PLANE_EXTRA_VALUES_FILE={self.render_dir / f'{prefix}-control-plane-values.yaml'} ...",
                f"CHECK_CLUSTER=1 ROLE={self.role} KUBE_CONTEXT={ctx} bash scripts/release/preflight-k3s-single.sh",
                f"ROLE={self.role} KUBE_CONTEXT={ctx} bash scripts/release/install-k3s-single.sh（SKIP_PREFLIGHT=1）",
                f"python3 scripts/release/verify_deployment.py --topology E --role {self.role} --profile {self.profile_path} --report-dir {self.report_dir} --render-dir {self.render_dir}",
            ]
        roles = ["center", "region"] if self.role == "all" else [self.role]
        lines: list[str] = []
        for current_role in roles:
            context = (
                self.values.get("CENTER_KUBE_CONTEXT", "")
                if current_role == "center"
                else self.values.get("REGION_KUBE_CONTEXT", "")
            )
            lines.append(
                f"CHECK_CLUSTER=1 PRECHECK_ROLE={current_role} KUBE_CONTEXT={context} bash scripts/release/preflight-production.sh"
            )
            if self.mode == "gitops":
                app = "application-center.yaml" if current_role == "center" else "application-region.yaml"
                lines.append(
                    f"{self.kubectl} --context {self.values.get('ARGO_KUBE_CONTEXT') or self.values.get('CENTER_KUBE_CONTEXT', '')} "
                    f"-n {self.values.get('ARGOCD_NAMESPACE', 'argocd')} apply -f {self.render_dir / app}"
                )
            else:
                if current_role == "center":
                    lines.append(
                        f"{self.helm} --kube-context {context} upgrade --install tcgp-control-plane {CHART_DIR} -n {self.values.get('NAMESPACE', 'tcgp')} "
                        f"--values {CHART_DIR / 'values/center-control-plane.yaml'} --values {self.render_dir / 'center-control-plane-values.yaml'} --wait"
                    )
                    lines.append(
                        f"{self.helm} --kube-context {context} upgrade --install tcgp-frontend {CHART_DIR} -n {self.values.get('NAMESPACE', 'tcgp')} "
                        f"--values {CHART_DIR / 'values/center-frontend.yaml'} --values {self.render_dir / 'center-frontend-values.yaml'} --wait"
                    )
                else:
                    lines.append(
                        f"{self.helm} --kube-context {context} upgrade --install tcgp-data-plane {CHART_DIR} -n {self.values.get('NAMESPACE', 'tcgp')} "
                        f"--values {CHART_DIR / 'values/region-data-plane.yaml'} --values {self.render_dir / 'region-data-plane-values.yaml'} --wait"
                    )
        lines.append(
            f"python3 scripts/release/verify_deployment.py --topology {self.topology} --role {self.role} --mode {self.mode} "
            f"--profile {self.profile_path} --report-dir {self.report_dir} --render-dir {self.render_dir}"
        )
        return lines

    def configure(self) -> None:
        self.log(f"==> configure（render-dir={self.render_dir}, apply-secrets={'是' if self.apply_secrets else '否'}）")
        if self.topology == "D":
            artifacts = render_compose_configs(self.values, self.render_dir, role=self.role)
            rendered_names = ", ".join(str(path) for path in artifacts.values())
            self.log(f"已渲染：{rendered_names}（0600）")
            result = self.run(
                ["bash", str(LIB_DIR / "validate-compose-prod.sh")],
                env_extra={
                    "COMPOSE_ENV_FILE": str(self.render_dir / "compose.env"),
                    "COMPOSE_FILE": str(compose_file_for_role(self.role)),
                    "COMPOSE_ROLE": self.role,
                    "DOCKER_BIN": self.docker,
                },
            )
            if result.returncode != 0:
                raise DeployError(self.fail_output("形态 D 渲染配置校验失败", result))
            if self.apply_secrets:
                self.log("NOTE: 形态 D 直接使用 TCGP_SECRETS_DIR 中的 Secret 文件，无需 kubectl 注入")
            return
        artifacts = render_kubernetes_configs(self.meta, self.values, self.topology, self.role, self.mode, self.render_dir)
        self.log(f"已渲染 Helm/Application 配置到：{self.render_dir}（不含密钥）")
        if self.apply_secrets:
            if self.topology == "E":
                self.apply_k8s_secrets(self.role, self.values.get("KUBE_CONTEXT", ""), self.role)
            else:
                roles = ["center", "region"] if self.role == "all" else [self.role]
                for current_role in roles:
                    context = (
                        self.values.get("CENTER_KUBE_CONTEXT", "")
                        if current_role == "center"
                        else self.values.get("REGION_KUBE_CONTEXT", "")
                    )
                    self.apply_k8s_secrets(current_role, context, current_role)

    def _apply_secret(self, context: str, name: str, mapping: dict[str, tuple[str, str]], temp_dir: Path) -> None:
        """mapping: key -> (literal|file, value/文件名)。不输出 Secret 值。"""
        cmd = [self.kubectl, "--context", context, "-n", self.values.get("NAMESPACE", "tcgp"), "create", "secret", "generic", name]
        for key, (kind, value) in mapping.items():
            if kind == "file":
                path = Path(self.values.get("TCGP_SECRETS_DIR", "/etc/tcgp/secrets")) / value
                if not path.is_file():
                    raise DeployError(f"缺少 Secret 文件：{path}")
                cmd.append(f"--from-file={key}={path}")
            else:
                literal_file = temp_dir / f"{name}-{key}"
                _write_private(literal_file, value)
                cmd.append(f"--from-file={key}={literal_file}")
        cmd.extend(["--dry-run=client", "-o", "yaml"])
        self.log(f"生成/应用 Secret 清单：{self.values.get('NAMESPACE', 'tcgp')}/{name}（仅记录键名与源文件路径，不输出值）")
        self._kubectl_apply_generated(context, cmd, f"Secret {name}")
        self.log(f"Secret 已幂等注入：{self.values.get('NAMESPACE', 'tcgp')}/{name}（未输出值）")

    def apply_k8s_secrets(self, role: str, context: str, label: str) -> None:
        v = self.values
        temp_dir = Path(tempfile.mkdtemp(prefix="tcgp-secrets-"))
        try:
            os.chmod(temp_dir, 0o700)
            if label in ("all", "center"):
                self._apply_secret(
                    context,
                    "tcgp-control-plane-secrets",
                    {
                        "CONTROL_PLANE_DB_URL": ("literal", v["CONTROL_PLANE_DB_URL"]),
                        "CONTROL_PLANE_DB_USERNAME": ("literal", v.get("CONTROL_PLANE_DB_USERNAME", "tcgp_app")),
                        "CONTROL_PLANE_DB_PASSWORD": ("file", "db_app_password"),
                        "AUTH_OIDC_CLIENT_SECRET": ("file", "oidc_client_secret"),
                    },
                    temp_dir,
                )
                self._apply_secret(
                    context,
                    "tcgp-control-plane-db-migrations",
                    {
                        "FLYWAY_URL": ("literal", v.get("CONTROL_PLANE_FLYWAY_URL") or v["CONTROL_PLANE_DB_URL"]),
                        "FLYWAY_USER": ("literal", v.get("CONTROL_PLANE_FLYWAY_USER", "tcgp_migrate")),
                        "FLYWAY_PASSWORD": ("file", "db_migrate_password"),
                    },
                    temp_dir,
                )
                self._apply_secret(
                    context,
                    "tcgp-control-plane-internal-mtls",
                    {
                        "internal_mtls_ca": ("file", "internal_mtls_ca"),
                        "internal_control_plane_cert": ("file", "internal_control_plane_cert"),
                        "internal_control_plane_key": ("file", "internal_control_plane_key"),
                    },
                    temp_dir,
                )
                if self.topology == "E" and label == "center":
                    self._apply_secret(
                        context,
                        "tcgp-db-backup",
                        {
                            "BACKUP_PGUSER": ("literal", "postgres"),
                            "BACKUP_PGPASSWORD": ("file", "postgres_admin_password"),
                        },
                        temp_dir,
                    )
            if label in ("all", "region"):
                self._apply_secret(
                    context,
                    "tcgp-data-plane-secrets",
                    {
                        "POSTGRES_DSN": ("literal", v["REGION_POSTGRES_DSN"]),
                        "KAFKA_BROKERS": ("literal", v["KAFKA_BROKERS"]),
                        "DETECTION_IDENTITY_PEPPER": ("file", "detection_identity_pepper"),
                        "L3_VAULT_TOKEN": ("file", "vault_token"),
                        "KAFKA_TLS_CA_PEM": ("file", "kafka_tls_ca"),
                        "KAFKA_SASL_PASSWORD": ("file", "kafka_sasl_password"),
                    },
                    temp_dir,
                )
                self._apply_secret(
                    context,
                    "tcgp-region-db-migrations",
                    {
                        "FLYWAY_URL": ("literal", v["REGION_FLYWAY_URL"]),
                        "FLYWAY_USER": ("literal", v.get("REGION_FLYWAY_USER", "tcgp_migrate")),
                        "FLYWAY_PASSWORD": ("file", "db_migrate_password"),
                    },
                    temp_dir,
                )
                self._apply_secret(
                    context,
                    "tcgp-data-plane-internal-mtls",
                    {
                        "internal_mtls_ca": ("file", "internal_mtls_ca"),
                        "internal_data_plane_cert": ("file", "internal_data_plane_cert"),
                        "internal_data_plane_key": ("file", "internal_data_plane_key"),
                        "control_plane_api_key": ("file", "control_plane_api_key"),
                    },
                    temp_dir,
                )
                self._apply_secret(
                    context,
                    "tcgp-region-syslog-tls",
                    {
                        "syslog.crt": ("file", "syslog_tls_cert"),
                        "syslog.key": ("file", "syslog_tls_key"),
                    },
                    temp_dir,
                )
                if self.topology == "E":
                    self._apply_secret(
                        context,
                        "tcgp-db-backup",
                        {
                            "BACKUP_PGUSER": ("literal", "postgres"),
                            "BACKUP_PGPASSWORD": ("file", "postgres_admin_password"),
                        },
                        temp_dir,
                    )
                    rules_dir = Path(v.get("TCGP_RULES_DIR", "/etc/tcgp/rules"))
                    rule_files = sorted(rules_dir.glob("*.json"))
                    if not rule_files:
                        raise DeployError(f"缺少生产规则文件：{rules_dir}/*.json")
                    cmd = [
                        self.kubectl,
                        "--context",
                        context,
                        "-n",
                        self.values.get("NAMESPACE", "tcgp"),
                        "create",
                        "configmap",
                        "tcgp-region-rules",
                    ]
                    for rule in rule_files:
                        cmd.append(f"--from-file={rule}")
                    cmd.extend(["--dry-run=client", "-o", "yaml"])
                    self.log(f"生成/应用规则 ConfigMap：{self.values.get('NAMESPACE', 'tcgp')}/tcgp-region-rules（{len(rule_files)} 个规则）")
                    self._kubectl_apply_generated(context, cmd, "ConfigMap tcgp-region-rules")
                    self.log(f"ConfigMap 已幂等注入：{self.values.get('NAMESPACE', 'tcgp')}/tcgp-region-rules（{len(rule_files)} 个规则）")
                if self.topology in ("A", "B", "C") and v.get("DEPLOY_ALGORITHM") == "true":
                    self._apply_secret(
                        context,
                        "tcgp-algorithm-secrets",
                        {"BEHAVIOR_SIGNING_KEY": ("file", "behavior_signing_key")},
                        temp_dir,
                    )
        finally:
            shutil.rmtree(temp_dir, ignore_errors=True)

    # ---------- 部署 ----------
    def deploy(self) -> None:
        self.log(f"==> deploy（topology={self.topology}, role={self.role}, mode={self.mode}）")
        if self.topology == "D":
            self.deploy_compose()
        elif self.topology == "E":
            self.deploy_e()
        else:
            self.deploy_abc()

    def deploy_compose(self) -> None:
        base = [
            self.docker,
            "compose",
            "--env-file",
            str(self.render_dir / "compose.env"),
            "-f",
            str(compose_file_for_role(self.role)),
        ]
        if self.role == "center":
            steps = [
                base + ["run", "--rm", "migrate-control"],
                base + ["up", "-d", "--wait", "control-plane", "frontend", "gateway"],
            ]
        elif self.role == "region":
            steps = [
                base + ["run", "--rm", "migrate-region"],
                base + ["up", "-d", "--wait", "data-plane", "gateway"],
            ]
        else:
            steps = [
                base + ["up", "-d", "--wait", "postgres"],
                base + ["run", "--rm", "db-init"],
                base + ["run", "--rm", "migrate-control"],
                base + ["run", "--rm", "migrate-region"],
                base + ["up", "-d", "--wait", "control-plane", "data-plane", "frontend", "gateway"],
            ]
        for cmd in steps:
            result = self.run(cmd, timeout=900)
            if result.returncode != 0:
                raise DeploymentFailure(self.fail_output("形态 D 部署步骤失败：" + " ".join(cmd[-4:]), result))

    def deploy_e(self) -> None:
        artifacts = render_kubernetes_configs(self.meta, self.values, self.topology, self.role, self.mode, self.render_dir)
        env = self._e_env(artifacts)
        preflight_env = dict(env)
        preflight_env["CHECK_CLUSTER"] = "1"
        result = self.run(["bash", str(LIB_DIR / "preflight-k3s-single.sh")], env_extra=preflight_env)
        if result.returncode != 0:
            raise DeployError(self.fail_output("形态 E 目标集群只读预检失败（未产生变更）", result))
        env["SKIP_PREFLIGHT"] = "1"
        env["SKIP_SMOKE"] = "1"
        result = self.run(["bash", str(LIB_DIR / "install-k3s-single.sh")], env_extra=env, timeout=1800)
        if result.returncode != 0:
            raise DeploymentFailure(self.fail_output("形态 E Helm 部署失败", result))

    def deploy_abc(self) -> None:
        roles = ["center", "region"] if self.role == "all" else [self.role]
        artifacts = render_kubernetes_configs(self.meta, self.values, self.topology, self.role, self.mode, self.render_dir)
        for current_role in roles:
            context = (
                self.values.get("CENTER_KUBE_CONTEXT", "")
                if current_role == "center"
                else self.values.get("REGION_KUBE_CONTEXT", "")
            )
            env = self._abc_env(current_role, artifacts, context)
            env["CHECK_CLUSTER"] = "1"
            result = self.run(["bash", str(LIB_DIR / "preflight-production.sh")], env_extra=env)
            if result.returncode != 0:
                raise DeployError(self.fail_output(f"形态 {self.topology} {current_role} 目标集群只读预检失败（未产生变更）", result))
            if self.mode == "gitops":
                self.deploy_abc_gitops(current_role)
            else:
                self.deploy_abc_helm(current_role, context, artifacts)

    def deploy_abc_gitops(self, current_role: str) -> None:
        argo_context = self.values.get("ARGO_KUBE_CONTEXT") or self.values.get("CENTER_KUBE_CONTEXT", "")
        ns = self.values.get("ARGOCD_NAMESPACE", "argocd")
        crd = self.run([self.kubectl, "--context", argo_context, "get", "crd", "applications.argoproj.io"])
        if crd.returncode != 0:
            raise DeployError(
                self.fail_output(f"Argo CD 控制面上下文 {argo_context} 缺少 applications.argoproj.io CRD（未产生变更）", crd)
            )
        manifest = self.render_dir / ("application-center.yaml" if current_role == "center" else "application-region.yaml")
        result = self.run([self.kubectl, "--context", argo_context, "-n", ns, "apply", "-f", str(manifest)])
        if result.returncode != 0:
            raise DeploymentFailure(self.fail_output("提交 Argo CD Application 失败", result))
        app_name = "tcgp-center" if current_role == "center" else f"tcgp-region-{self.values.get('REGION_CODE', '')}"
        timeout = os.environ.get("GITOPS_TIMEOUT", "300s")
        sync = self.run(
            [
                self.kubectl,
                "--context",
                argo_context,
                "-n",
                ns,
                "wait",
                "--for=jsonpath={.status.sync.status}=Synced",
                f"application/{app_name}",
                f"--timeout={timeout}",
            ],
            timeout=330,
        )
        if sync.returncode != 0:
            raise DeploymentFailure(self.fail_output(f"Argo CD Application {app_name} 未 Synced", sync))
        health = self.run(
            [
                self.kubectl,
                "--context",
                argo_context,
                "-n",
                ns,
                "wait",
                "--for=jsonpath={.status.health.status}=Healthy",
                f"application/{app_name}",
                f"--timeout={timeout}",
            ],
            timeout=330,
        )
        if health.returncode != 0:
            raise DeploymentFailure(self.fail_output(f"Argo CD Application {app_name} 未 Healthy", health))

    def deploy_abc_helm(self, current_role: str, context: str, artifacts: RenderedArtifacts) -> None:
        ns = self.values.get("NAMESPACE", "tcgp")
        helm_timeout = os.environ.get("HELM_TIMEOUT", "5m")
        if current_role == "center":
            cmd = [
                self.helm,
                "--kube-context",
                context,
                "upgrade",
                "--install",
                "tcgp-control-plane",
                str(CHART_DIR),
                "--namespace",
                ns,
                "--values",
                str(CHART_DIR / "values/center-control-plane.yaml"),
                "--values",
                str(artifacts.files["center-control-plane"]),
                "--set",
                f"image.digest={self.values['CONTROL_DIGEST']}",
                "--set",
                f"migrations.image.digest={self.values['FLYWAY_DIGEST']}",
                "--set",
                f"config.DATA_PLANE_URL={self.values['DATA_PLANE_URL']}",
                "--wait",
                "--timeout",
                helm_timeout,
            ]
            result = self.run(cmd, timeout=900)
            if result.returncode != 0:
                raise DeploymentFailure(self.fail_output("中心控制面 Helm 部署失败", result))
            cmd = [
                self.helm,
                "--kube-context",
                context,
                "upgrade",
                "--install",
                "tcgp-frontend",
                str(CHART_DIR),
                "--namespace",
                ns,
                "--values",
                str(CHART_DIR / "values/center-frontend.yaml"),
                "--values",
                str(artifacts.files["center-frontend"]),
                "--set",
                f"image.digest={self.values['FRONTEND_DIGEST']}",
                "--wait",
                "--timeout",
                helm_timeout,
            ]
            result = self.run(cmd, timeout=900)
            if result.returncode != 0:
                raise DeploymentFailure(self.fail_output("中心门户 Helm 部署失败", result))
        else:
            cmd = [
                self.helm,
                "--kube-context",
                context,
                "upgrade",
                "--install",
                "tcgp-data-plane",
                str(CHART_DIR),
                "--namespace",
                ns,
                "--values",
                str(CHART_DIR / "values/region-data-plane.yaml"),
                "--values",
                str(artifacts.files["region-data-plane"]),
                "--set",
                f"image.digest={self.values['DATA_DIGEST']}",
                "--set",
                f"migrations.image.digest={self.values['FLYWAY_DIGEST']}",
                "--set",
                f"env.REGION_ID={self.values['REGION_ID']}",
                "--set",
                f"internalMtls.controlPlaneURL={self.values['INTERNAL_CONTROL_PLANE_URL']}",
                "--wait",
                "--timeout",
                helm_timeout,
            ]
            result = self.run(cmd, timeout=900)
            if result.returncode != 0:
                raise DeploymentFailure(self.fail_output("区域数据面 Helm 部署失败", result))
            if self.values.get("DEPLOY_ALGORITHM") == "true":
                cmd = [
                    self.helm,
                    "--kube-context",
                    context,
                    "upgrade",
                    "--install",
                    "tcgp-algorithm",
                    str(CHART_DIR),
                    "--namespace",
                    ns,
                    "--values",
                    str(CHART_DIR / "values/region-algorithm.yaml"),
                    "--values",
                    str(artifacts.files["region-algorithm"]),
                    "--set",
                    f"image.digest={self.values['ALGORITHM_DIGEST']}",
                    "--wait",
                    "--timeout",
                    helm_timeout,
                ]
                result = self.run(cmd, timeout=900)
                if result.returncode != 0:
                    raise DeploymentFailure(self.fail_output("区域算法服务 Helm 部署失败", result))

    # ---------- 验证/访问 ----------
    def _verify_script_args(self, access_only: bool = False) -> list[str]:
        args = [sys.executable, str(LIB_DIR / "verify_deployment.py")]
        if access_only:
            args.append("--access-only")
        args.extend(
            [
                "--topology",
                self.topology,
                "--role",
                self.role,
                "--mode",
                self.mode,
                "--profile",
                str(self.profile_path),
                "--report-dir",
                str(self.report_dir),
                "--render-dir",
                str(self.render_dir),
            ]
        )
        return args

    def verify(self) -> None:
        self.log("==> verify（自动验证 + 访问摘要 + JSON 报告）")
        if self.dry_run:
            self.log("[dry-run] 跳过实际 verify 调用")
            return
        result = subprocess.run(
            self._verify_script_args(),
            cwd=str(ROOT),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        if result.stdout:
            self.log(result.stdout.rstrip())
        if result.stderr:
            self.log(redact_text(result.stderr.rstrip()))
        if result.returncode == 0:
            return
        if result.returncode == 2:
            raise DeployError(f"验证前配置校验失败（exit=2）：{redact_text(result.stderr.strip())[-400:]}")
        raise DeploymentFailure(f"自动验证存在 FAIL（exit={result.returncode}），详见 {self.report_dir / 'verify-report.json'}")

    def access(self) -> None:
        self.log("==> access（访问摘要与人工待办）")
        if self.dry_run:
            return
        result = subprocess.run(
            self._verify_script_args(access_only=True),
            cwd=str(ROOT),
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        if result.stdout:
            self.log(result.stdout.rstrip())
        if result.stderr:
            self.log(redact_text(result.stderr.rstrip()))
        if result.returncode != 0:
            raise DeployError(f"生成访问摘要失败（exit={result.returncode}）：{redact_text(result.stderr.strip())[-300:]}")
        (self.report_dir / "deploy-summary.txt").write_text(
            "\n".join(
                [
                    f"topology={self.topology}",
                    f"role={self.role}",
                    f"mode={self.mode}",
                    f"profile={self.profile_path}",
                    f"reportDir={self.report_dir}",
                    f"renderDir={self.render_dir}",
                    BOUNDARY_STATEMENT,
                ]
            )
            + "\n",
            encoding="utf-8",
        )

    def execute(self) -> int:
        stage_arg = self.args.stage
        if self.verify_only and stage_arg in ("preflight", "configure", "deploy"):
            raise DeployError("--verify-only 仅允许 --stage all|verify|access")
        self.validate_profile_for_run()
        if self.verify_only:
            stages = ["verify"] if stage_arg == "verify" else (["access"] if stage_arg == "access" else ["verify"])
        elif stage_arg == "all":
            stages = ["preflight", "configure", "deploy", "verify"]
        elif stage_arg == "preflight":
            stages = ["preflight"]
        elif stage_arg == "configure":
            stages = ["preflight", "configure"]
        elif stage_arg == "deploy":
            stages = ["preflight", "configure", "deploy"]
        elif stage_arg == "verify":
            stages = ["verify"]
        elif stage_arg == "access":
            stages = ["access"]
        else:
            raise DeployError(f"未知 --stage：{stage_arg}")

        self.log(f"==> TCGP one-stop 启动：topology={self.topology} role={self.role} mode={self.mode} stage={stage_arg}")
        self.log(f"report-dir={self.report_dir} render-dir={self.render_dir}")
        if "preflight" in stages:
            self.preflight()
        if self.dry_run:
            self.dry_run_plan()
            self.flush_log()
            return 0
        if "configure" in stages:
            self.configure()
        if "deploy" in stages:
            self.deploy()
        if "verify" in stages:
            self.verify()
        elif "access" in stages:
            self.access()
        self.flush_log()
        self.log("PASS: one-stop 流程完成（自动化验证通过不等同于目标环境最终验收）")
        return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="tcgp-deploy.sh",
        description=(
            "TCGP 五形态 one-stop 部署入口：preflight → configure → deploy → verify（自动验证+访问摘要）。"
            "退出码：0 成功；1 部署/验证 FAIL；2 用法/profile/预检/配置错误。角色：A/B/C 默认 center，D/E 默认 all（可显式 center|region 跨节点拆分）。"
            "生产禁止 latest、example.com、demo/测试身份头与 fake KMS。"
        ),
    )
    parser.add_argument("--topology", choices=["A", "B", "C", "D", "E"], help="部署拓扑形态")
    parser.add_argument("--role", default="", help="角色：center|region|all（A/B/C 默认 center；D/E 默认 all，center|region 为跨节点拆分）")
    parser.add_argument("--mode", default="", help="部署模式：gitops|helm|compose（默认取拓扑默认值）")
    parser.add_argument("--profile", default="", help="无密钥 profile 文件路径")
    parser.add_argument("--stage", default="all", choices=["all", "preflight", "configure", "deploy", "verify", "access"],
                        help="执行阶段（configure/deploy 会先执行安全预检；verify 含访问摘要；access 仅输出访问摘要）")
    parser.add_argument("--dry-run", action="store_true", help="仅预检并输出/落盘命令计划与渲染预览，不修改主机/集群")
    parser.add_argument("--verify-only", action="store_true", help="跳过配置与部署，仅执行自动验证与访问摘要")
    parser.add_argument("--explain", action="store_true", help="输出指定形态的参数说明表（不部署）")
    parser.add_argument("--init-profile", default="", metavar="PATH", help="生成指定形态的 profile 模板（0600，不覆盖已有文件除非 --force）")
    parser.add_argument("--force", action="store_true", help="--init-profile 覆盖已存在文件")
    parser.add_argument("--render-dir", default="", help="配置渲染目录（D 默认 /etc/tcgp；其它默认 <report-dir>/rendered）")
    parser.add_argument("--report-dir", default="", help="报告目录（默认 .artifacts/deploy/<topology>-<role>-<timestamp>）")
    parser.add_argument("--apply-secrets", action="store_true", help="E/A/B/C 从 TCGP_SECRETS_DIR 幂等创建/更新 K8s Secret 与规则 ConfigMap")
    parser.add_argument("--report-base", default="", help=argparse.SUPPRESS)
    return parser


def handle_meta_actions(args: argparse.Namespace) -> int | None:
    if not args.topology:
        if args.explain or args.init_profile:
            raise DeployError("--explain/--init-profile 需要 --topology A|B|C|D|E")
        return None
    meta = load_metadata()
    if args.explain:
        role = normalize_role(args.topology, args.role or None)
        mode = normalize_mode(meta, args.topology, args.mode or None)
        print(explain_table(meta, args.topology, role, mode))
        return 0
    if args.init_profile:
        if args.topology in ("A", "B", "C") and args.role not in ("center", "region"):
            raise DeployError("A/B/C 生成 profile 模板必须显式指定 --role center|region")
        role = normalize_role(args.topology, args.role or None)
        mode = normalize_mode(meta, args.topology, args.mode or None)
        path = Path(args.init_profile)
        if path.exists() and not args.force:
            raise DeployError(f"profile 模板已存在：{path}（如需覆盖请显式 --force）")
        content = init_profile_template(meta, args.topology, role, mode)
        _write_private(path, content)
        print(f"PASS: 已生成 profile 模板：{path}（0600；请按注释填写必填项，禁止写入密钥）")
        return 0
    return None


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        handled = handle_meta_actions(args)
        if handled is not None:
            return handled
        if not args.topology:
            raise DeployError("必须指定 --topology A|B|C|D|E（或使用 --explain/--init-profile）")
        if not args.profile:
            raise DeployError("必须指定 --profile <profile.env>（可用 --init-profile 生成模板，--explain 查看参数）")
        orchestrator = Orchestrator(args)
        return orchestrator.execute()
    except DeployError as exc:
        print(f"FAIL: {exc}", file=sys.stderr)
        return 2
    except DeploymentFailure as exc:
        print(f"FAIL: {exc}", file=sys.stderr)
        return 1
    except Exception as exc:  # 防御性兜底
        print(f"FAIL: 执行异常：{redact_text(str(exc))}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
