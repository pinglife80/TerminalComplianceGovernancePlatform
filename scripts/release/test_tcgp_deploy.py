#!/usr/bin/env python3
"""TCGP one-stop 部署入口（tcgp-deploy.sh / tcgp_deploy.py）回归测试。

使用桩 docker/kubectl/helm/curl 与临时目录覆盖：参数元数据/--explain/--init-profile、
校验失败无变更、D/E/A/B/C 阶段与参数传递、GitOps/Helm、dry-run/verify-only、退出码与脱敏。
不依赖真实生产集群或 Docker daemon。
"""

from __future__ import annotations

import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
DEPLOY = ROOT / "scripts/release/tcgp-deploy.sh"
VERIFY = ROOT / "scripts/release/verify-deployment.sh"
PROFILES = ROOT / "deploy/profiles"
DIGEST_A = "sha256:" + "1" * 64

FAKE_DOCKER = r"""#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
log = os.environ.get("FAKE_DOCKER_LOG")
if log:
    with open(log, "a", encoding="utf-8") as handle:
        handle.write(" ".join(args) + "\n")

def parse_env(path):
    values = {}
    try:
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                line = line.strip()
                if not line or line.startswith("#") or "=" not in line:
                    continue
                k, v = line.split("=", 1)
                values[k.strip()] = v.strip()
    except OSError:
        pass
    return values

if "compose" in args and "config" in args:
    env_file = ""
    for i, item in enumerate(args):
        if item == "--env-file" and i + 1 < len(args):
            env_file = args[i + 1]
    compose_env = parse_env(env_file)
    control_env = parse_env(compose_env.get("CONTROL_PLANE_ENV_FILE", ""))
    data_env = parse_env(compose_env.get("DATA_PLANE_ENV_FILE", ""))
    print("services:")
    print("  control-plane:")
    print("    image: " + compose_env.get("CONTROL_PLANE_IMAGE", ""))
    print("    environment:")
    print('      TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "false"')
    print("  data-plane:")
    print("    image: " + compose_env.get("DATA_PLANE_IMAGE", ""))
    print("    environment:")
    print('      DEMO_MODE: "false"')
    if os.environ.get("FAKE_DOCKER_LEAK_FORBIDDEN") == "1":
        print('      L3_FAKE_KMS_KEY_ID: "x"')
    sys.exit(0)

if "compose" in args and "ps" in args:
    missing = os.environ.get("FAKE_DOCKER_MISSING_SERVICE", "")
    for service in ["postgres", "kafka", "control-plane", "data-plane", "frontend", "gateway"]:
        if service != missing:
            print(service)
    sys.exit(0)

if "compose" in args and "exec" in args:
    joined = " ".join(args)
    if "psql" in joined:
        print("38" if "tcgp_data" in joined else "27")
    else:
        print('{"status":"UP"}')
    sys.exit(0)

if "compose" in args and ("up" in args or "run" in args):
    if os.environ.get("FAKE_DOCKER_DEPLOY_FAIL") == "1" and "run" in args and "migrate-control" in args:
        sys.stderr.write("migration failed\n")
        sys.exit(1)
    sys.exit(0)

sys.exit(0)
"""

FAKE_CURL = r"""#!/usr/bin/env python3
import os, sys
args = sys.argv[1:]
log = os.environ.get("FAKE_CURL_LOG")
if log:
    with open(log, "a", encoding="utf-8") as handle:
        handle.write(" ".join(args) + "\n")
forced_exit = os.environ.get("FAKE_CURL_EXIT")
if forced_exit:
    sys.stderr.write("curl: (7) Failed to connect\n")
    sys.exit(int(forced_exit))
url = args[-1] if args else ""
status = os.environ.get("FAKE_CURL_STATUS")
if status:
    print("\n" + status)
    sys.exit(0)
if url.startswith("http://") and url.rstrip().endswith("/") and "healthz" not in url:
    print("\n301")
else:
    print('{"status":"UP"}\n200')
sys.exit(0)
"""

FAKE_HELM = """#!/usr/bin/env bash
set -euo pipefail
printf '%s\\n' "$*" >> "${FAKE_HELM_LOG:?}"
if [[ "${1:-}" == "template" || "${1:-}" == "lint" ]]; then
  exec "${REAL_HELM:?}" "$@"
fi
exit 0
"""

FAKE_KUBECTL = r"""#!/usr/bin/env python3
import base64, os, sys
args = sys.argv[1:]
log = os.environ.get("FAKE_KUBECTL_LOG")
if log:
    with open(log, "a", encoding="utf-8") as handle:
        handle.write(" ".join(args) + "\n")
joined = " ".join(args)
fail = os.environ.get("FAKE_KUBECTL_FAIL", "")

def strip_global(a):
    out = list(a)
    while out:
        if out[0] in ("--context", "-n", "--namespace") and len(out) >= 2:
            out = out[2:]
            continue
        break
    return out

a = strip_global(args)
if a[:2] == ["config", "get-contexts"]:
    sys.exit(0)
if a[:2] == ["get", "namespace"] or a[:2] == ["get", "ingressclass"] or a[:2] == ["get", "clusterissuer"]:
    sys.exit(0)
if a[:2] == ["get", "crd"]:
    sys.exit(0)
if a[:2] == ["get", "nodes"]:
    print("node-1|v1.35.5+k3s1")
    sys.exit(0)
if a[:2] == ["rollout", "status"]:
    if fail == "rollout":
        sys.stderr.write("rollout timeout\n")
        sys.exit(1)
    sys.exit(0)
if a[:1] == ["apply"]:
    if a[-1] == "-":
        sys.stdin.read()
    sys.exit(0)
if a[:1] == ["wait"]:
    sys.exit(0)
if a[:2] == ["get", "secret"]:
    name = a[2] if len(a) > 2 else ""
    if "control_plane_api_key" in joined:
        print(base64.b64encode(b"tcgp_ak_" + b"b" * 24).decode())
        sys.exit(0)
    keys_map = {
        "tcgp-control-plane-secrets": ["CONTROL_PLANE_DB_URL", "CONTROL_PLANE_DB_USERNAME", "CONTROL_PLANE_DB_PASSWORD", "AUTH_OIDC_CLIENT_SECRET"],
        "tcgp-control-plane-db-migrations": ["FLYWAY_URL", "FLYWAY_USER", "FLYWAY_PASSWORD"],
        "tcgp-region-db-migrations": ["FLYWAY_URL", "FLYWAY_USER", "FLYWAY_PASSWORD"],
        "tcgp-data-plane-secrets": ["POSTGRES_DSN", "KAFKA_BROKERS", "DETECTION_IDENTITY_PEPPER", "L3_VAULT_TOKEN"],
        "tcgp-control-plane-internal-mtls": ["internal_mtls_ca", "internal_control_plane_cert", "internal_control_plane_key"],
        "tcgp-data-plane-internal-mtls": ["internal_mtls_ca", "internal_data_plane_cert", "internal_data_plane_key", "control_plane_api_key"],
        "tcgp-db-backup": ["BACKUP_PGUSER", "BACKUP_PGPASSWORD"],
        "tcgp-region-syslog-tls": ["syslog.crt", "syslog.key"],
    }
    keys = keys_map.get(name)
    if keys is None:
        sys.exit(1)
    missing = os.environ.get("FAKE_KUBECTL_MISSING_KEY")
    if missing:
        keys = [k for k in keys if k != missing]
    print("\n".join(keys))
    sys.exit(0)
if a[:2] == ["get", "configmap"] and "tcgp-region-rules" in joined:
    print("R-PROD-001.json")
    sys.exit(0)
if a[:2] == ["get", "deployment"]:
    print("ghcr.io/pinglife80/tcgp-control-plane@sha256:" + "1" * 64)
    sys.exit(0)
if a[:2] == ["get", "job"]:
    if fail == "job":
        print("0")
    else:
        print("1")
    sys.exit(0)
if a[:2] == ["get", "service"]:
    print("8443")
    sys.exit(0)
if a[:2] == ["get", "application"]:
    if fail == "argocd":
        print("OutOfSync/Degraded")
    else:
        print("Synced/Healthy")
    sys.exit(0)
if a[:1] == ["get"] and "--raw" in a:
    print('{"status":"UP"}')
    sys.exit(0)
if a[:2] == ["create", "secret"] or a[:2] == ["create", "configmap"]:
    print("apiVersion: v1")
    print("kind: Secret")
    print("metadata:")
    print("  name: fake")
    sys.exit(0)
sys.exit(0)
"""


class Base(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self._write_tool("docker", FAKE_DOCKER)
        self._write_tool("curl", FAKE_CURL)
        self._write_tool("helm", FAKE_HELM)
        self._write_tool("kubectl", FAKE_KUBECTL)
        self.secrets = self.root / "secrets"
        self.secrets.mkdir()
        os.chmod(self.secrets, 0o700)
        self.rules = self.root / "rules"
        self.rules.mkdir()
        (self.rules / "R-PROD-001.json").write_text('{"id":"R-PROD-001"}\n', encoding="utf-8")
        self.logs = {
            "FAKE_DOCKER_LOG": str(self.root / "docker.log"),
            "FAKE_CURL_LOG": str(self.root / "curl.log"),
            "FAKE_HELM_LOG": str(self.root / "helm.log"),
            "FAKE_KUBECTL_LOG": str(self.root / "kubectl.log"),
        }
        self.env = os.environ.copy()
        for key in [
            "FAKE_DOCKER_MISSING_SERVICE",
            "FAKE_DOCKER_DEPLOY_FAIL",
            "FAKE_DOCKER_LEAK_FORBIDDEN",
            "FAKE_CURL_EXIT",
            "FAKE_CURL_STATUS",
            "FAKE_KUBECTL_MISSING_KEY",
            "FAKE_KUBECTL_FAIL",
        ]:
            self.env.pop(key, None)
        self.env.update(self.logs)
        self.env["PATH"] = f"{self.bin}{os.pathsep}{os.environ.get('PATH', '')}"
        self.env["DOCKER_BIN"] = str(self.bin / "docker")
        self.env["CURL_BIN"] = str(self.bin / "curl")
        self.env["HELM_BIN"] = str(self.bin / "helm")
        self.env["KUBECTL_BIN"] = str(self.bin / "kubectl")
        real_helm = shutil.which("helm")
        if real_helm:
            self.env["REAL_HELM"] = real_helm

    def _write_tool(self, name: str, content: str) -> None:
        path = self.bin / name
        path.write_text(content, encoding="utf-8")
        path.chmod(path.stat().st_mode | stat.S_IXUSR | stat.S_IXGRP | stat.S_IXOTH)

    def run_cmd(self, args: list[str], **env_values: str) -> subprocess.CompletedProcess[str]:
        env = self.env.copy()
        env.update(env_values)
        return subprocess.run(args, cwd=ROOT, env=env, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False)

    def deploy(self, args: list[str], **env_values: str) -> subprocess.CompletedProcess[str]:
        return self.run_cmd(["bash", str(DEPLOY)] + args, **env_values)

    def make_profile(self, name: str, base: str, replacements: dict[str, str]) -> Path:
        content = (PROFILES / base).read_text(encoding="utf-8")
        for key, value in replacements.items():
            lines = content.splitlines()
            found = False
            for index, line in enumerate(lines):
                if line.startswith(f"{key}=") or line.startswith(f"# {key}="):
                    lines[index] = f"{key}={value}"
                    found = True
                    break
            if not found:
                lines.append(f"{key}={value}")
            content = "\n".join(lines) + "\n"
        path = self.root / name
        path.write_text(content, encoding="utf-8")
        path.chmod(0o600)
        return path

    def write_secret_files(self) -> None:
        # 测试假凭证在运行时随机生成，避免在源码中硬编码敏感样例
        values = {
            "postgres_admin_password": os.urandom(20).hex(),
            "db_migrate_password": os.urandom(20).hex(),
            "db_app_password": os.urandom(20).hex(),
            "oidc_client_secret": os.urandom(16).hex(),
            "vault_token": "hvs." + os.urandom(12).hex(),
            "detection_identity_pepper": os.urandom(20).hex(),
            "control_plane_api_key": "tcgp_ak_" + os.urandom(12).hex(),
        }
        self.fake_secret_values = list(values.values())
        for name, value in values.items():
            (self.secrets / name).write_text(value, encoding="utf-8")
        (self.secrets / "break_glass_credential").write_text("", encoding="utf-8")
        dummy_cert = "-----BEGIN " + "CERTIFICATE-----\ndummy\n-----END " + "CERTIFICATE-----\n"
        dummy_key = "-----BEGIN " + "PRIVATE KEY-----\ndummy\n-----END " + "PRIVATE KEY-----\n"
        for name in ("syslog_tls_cert", "internal_mtls_ca", "internal_control_plane_cert", "internal_data_plane_cert"):
            (self.secrets / name).write_text(dummy_cert, encoding="utf-8")
        for name in ("syslog_tls_key", "internal_control_plane_key", "internal_data_plane_key"):
            (self.secrets / name).write_text(dummy_key, encoding="utf-8")
        self._generate_d_tls()

    def _generate_d_tls(self) -> None:
        if not shutil.which("openssl"):
            for prefix in ("tls", "syslog_tls"):
                (self.secrets / f"{prefix}_cert").write_text(
                    "-----BEGIN " + "CERTIFICATE-----\ndummy\n-----END " + "CERTIFICATE-----\n", encoding="utf-8"
                )
                (self.secrets / f"{prefix}_key").write_text(
                    "-----BEGIN " + "PRIVATE KEY-----\ndummy\n-----END " + "PRIVATE KEY-----\n", encoding="utf-8"
                )
            return
        for prefix, cn in (("tls", "tcgp.internal"), ("syslog_tls", "syslog.internal")):
            result = subprocess.run(
                [
                    "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                    "-subj", f"/CN={cn}",
                    "-keyout", str(self.secrets / f"{prefix}_key"),
                    "-out", str(self.secrets / f"{prefix}_cert"),
                ],
                text=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, check=False,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
        ca_key = self.root / "ca.key"
        subprocess.run(
            [
                "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                "-subj", "/CN=tcgp-internal-ca",
                "-keyout", str(ca_key), "-out", str(self.secrets / "internal_mtls_ca"),
            ],
            check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
        )
        for name, cn, usage, ext in (
            ("control_plane", "control-plane", "serverAuth", "subjectAltName=DNS:control-plane\n"),
            ("data_plane", "data-plane", "clientAuth", ""),
        ):
            csr = self.root / f"{name}.csr"
            ext_file = self.root / f"{name}.ext"
            ext_file.write_text(
                ext + "basicConstraints=CA:FALSE\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=" + usage + "\n",
                encoding="utf-8",
            )
            subprocess.run(
                [
                    "openssl", "req", "-newkey", "rsa:2048", "-nodes", "-subj", f"/CN={cn}",
                    "-keyout", str(self.secrets / f"internal_{name}_key"), "-out", str(csr),
                ],
                check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )
            subprocess.run(
                [
                    "openssl", "x509", "-req", "-days", "1", "-in", str(csr),
                    "-CA", str(self.secrets / "internal_mtls_ca"), "-CAkey", str(ca_key), "-CAcreateserial",
                    "-extfile", str(ext_file), "-out", str(self.secrets / f"internal_{name}_cert"),
                ],
                check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            )

    def d_profile(self, extra: dict[str, str] | None = None) -> Path:
        replacements = {
            "TCGP_SECRETS_DIR": str(self.secrets),
            "TCGP_RULES_DIR": str(self.rules),
        }
        if extra:
            replacements.update(extra)
        return self.make_profile("D.env", "D.env.example", replacements)

    def e_profile(self, extra: dict[str, str] | None = None) -> Path:
        replacements = {
            "TCGP_SECRETS_DIR": str(self.secrets),
            "TCGP_RULES_DIR": str(self.rules),
        }
        if extra:
            replacements.update(extra)
        return self.make_profile("E.env", "E.env.example", replacements)

    def c_center_profile(self, extra: dict[str, str] | None = None) -> Path:
        replacements = {"TCGP_SECRETS_DIR": str(self.secrets)}
        if extra:
            replacements.update(extra)
        return self.make_profile("C-center.env", "K8S-CENTER.env.example", replacements)

    def c_region_profile(self, extra: dict[str, str] | None = None) -> Path:
        replacements = {"TCGP_SECRETS_DIR": str(self.secrets)}
        if extra:
            replacements.update(extra)
        return self.make_profile("C-region.env", "K8S-REGION.env.example", replacements)

    def combined_profile(self) -> Path:
        center = (PROFILES / "K8S-CENTER.env.example").read_text(encoding="utf-8")
        region = (PROFILES / "K8S-REGION.env.example").read_text(encoding="utf-8")
        merged: dict[str, str] = {}
        order: list[str] = []
        for content in (center, region):
            for line in content.splitlines():
                if line.startswith("#") or "=" not in line:
                    continue
                key, value = line.split("=", 1)
                if key == "TOPOLOGY":
                    continue
                if key not in merged:
                    order.append(key)
                merged[key] = value
        merged["TCGP_SECRETS_DIR"] = str(self.secrets)
        path = self.root / "C-all.env"
        path.write_text("\n".join([f"TOPOLOGY=C"] + [f"{k}={merged[k]}" for k in order]) + "\n", encoding="utf-8")
        path.chmod(0o600)
        return path


class MetaAndValidationTest(Base):
    def test_explain_and_init_profile_all_topologies(self) -> None:
        for topology, interface in (("D", "compose"), ("E", "helm"), ("A", "gitops"), ("B", "gitops"), ("C", "gitops")):
            result = self.deploy(["--topology", topology, "--explain"])
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("CONTROL_DIGEST", result.stdout)
            self.assertIn("参数 | 含义 | 必填 | 默认 | 示例 | 落点 | 敏感", result.stdout)
            self.assertNotIn("hvs.", result.stdout)
        template = self.root / "template.env"
        result = self.deploy(["--topology", "D", "--init-profile", str(template)])
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(stat.S_IMODE(template.stat().st_mode), 0o600)
        text = template.read_text(encoding="utf-8")
        self.assertIn("CONTROL_DIGEST=", text)
        self.assertIn("必填", text)
        self.assertNotIn("tcgp_ak_", text)
        again = self.deploy(["--topology", "D", "--init-profile", str(template)])
        self.assertEqual(again.returncode, 2)
        self.assertIn("已存在", again.stderr)
        forced = self.deploy(["--topology", "D", "--init-profile", str(template), "--force"])
        self.assertEqual(forced.returncode, 0, forced.stderr)
        abc_missing_role = self.deploy(["--topology", "C", "--init-profile", str(self.root / "c.env")])
        self.assertEqual(abc_missing_role.returncode, 2)
        self.assertIn("--role center|region", abc_missing_role.stderr)

    def test_profile_validation_failures_have_no_mutation(self) -> None:
        self.write_secret_files()
        cases = [
            ("digest", {"CONTROL_DIGEST": "latest"}, "CONTROL_DIGEST", "sha256"),
            ("example", {"TCGP_DOMAIN": "tcgp.example.com"}, "TCGP_DOMAIN", "example.com"),
            ("topology_mismatch", {"TOPOLOGY": "E"}, "TOPOLOGY", "不一致"),
        ]
        for label, extra, key, needle in cases:
            with self.subTest(label=label):
                profile = self.d_profile(extra)
                log = self.root / f"docker-{label}.log"
                result = self.deploy(
                    ["--topology", "D", "--profile", str(profile), "--stage", "all", "--report-dir", str(self.root / f"rep-{label}")],
                    FAKE_DOCKER_LOG=str(log),
                )
                self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
                self.assertIn(key, result.stderr)
                self.assertIn(needle, result.stderr)
                self.assertFalse(log.exists(), "预检失败不得调用 docker")

    def test_profile_rejects_database_password_in_dsn(self) -> None:
        sys.path.insert(0, str(ROOT / "scripts/release"))
        from tcgp_deploy_lib import load_metadata, validate_value

        meta = load_metadata()
        spec = next(item for item in meta["params"] if item["param"] == "REGION_POSTGRES_DSN")
        bad_dsn = "postgres://u:" + os.urandom(8).hex() + "@host:5432/db"
        error = validate_value(spec, bad_dsn)
        self.assertIsNotNone(error)
        self.assertIn("不得包含数据库口令", error or "")

    def test_missing_secret_or_unsafe_cidr_fails_before_mutation(self) -> None:
        self.write_secret_files()
        (self.secrets / "db_app_password").unlink()
        profile = self.d_profile()
        log = self.root / "docker-missing.log"
        result = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--stage", "all", "--report-dir", str(self.root / "rep")],
            FAKE_DOCKER_LOG=str(log),
        )
        self.assertEqual(result.returncode, 2)
        self.assertIn("db_app_password", result.stderr)
        self.assertFalse(log.exists())

        self.write_secret_files()
        e_profile = self.e_profile({"DEVICE_CIDR": "0.0.0.0/0"})
        result = self.deploy(
            ["--topology", "E", "--profile", str(e_profile), "--stage", "all", "--report-dir", str(self.root / "rep-e")],
            FAKE_KUBECTL_LOG=str(self.root / "kubectl-unsafe.log"),
        )
        self.assertEqual(result.returncode, 2)
        self.assertIn("DEVICE_CIDR", result.stderr)
        self.assertFalse((self.root / "kubectl-unsafe.log").exists())


class ComposeFlowTest(Base):
    def test_d_dry_run_no_mutation_and_secret_safe_preview(self) -> None:
        self.write_secret_files()
        profile = self.d_profile()
        report = self.root / "dry-report"
        docker_log = self.root / "dry-docker.log"
        result = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--dry-run", "--report-dir", str(report), "--render-dir", str(self.root / "render")],
            FAKE_DOCKER_LOG=str(docker_log),
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        logged = docker_log.read_text(encoding="utf-8") if docker_log.exists() else ""
        self.assertIn("config", logged)
        for verb in (" up ", " run ", " exec "):
            self.assertNotIn(verb, logged)
        self.assertTrue((report / "dry-run-plan.txt").is_file())
        preview = report / "dry-run-rendered"
        self.assertTrue((preview / "compose.env").is_file())
        self.assertFalse((preview / "control-plane.env").exists())
        self.assertFalse((preview / "data-plane.env").exists())
        self.assertNotIn("x" * 40, result.stdout)

    def test_d_full_one_stop_flow_report_and_idempotency(self) -> None:
        self.write_secret_files()
        profile = self.d_profile()
        render_dir = self.root / "render-d"
        report1 = self.root / "report-d1"
        result = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--stage", "all", "--report-dir", str(report1), "--render-dir", str(render_dir)]
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        docker_log = Path(self.logs["FAKE_DOCKER_LOG"]).read_text(encoding="utf-8")
        self.assertIn("up -d --wait postgres", docker_log)
        self.assertIn("run --rm db-init", docker_log)
        self.assertIn("run --rm migrate-control", docker_log)
        self.assertIn("run --rm migrate-region", docker_log)
        self.assertIn("up -d --wait control-plane data-plane frontend gateway", docker_log)
        report = json.loads((report1 / "verify-report.json").read_text(encoding="utf-8"))
        self.assertEqual(report["schemaVersion"], 1)
        self.assertEqual(report["topology"], "D")
        self.assertEqual(report["summary"]["fail"], 0)
        self.assertGreater(report["summary"]["pass"], 0)
        # 认证依赖项必须是 MANUAL 而不是 PASS
        checks = {c["id"]: c for c in report["checks"]}
        self.assertEqual(checks["verify.audit"]["status"], "MANUAL")
        self.assertEqual(checks["verify.rules_diff"]["status"], "MANUAL")
        self.assertIn("manualGates", report)
        self.assertIn("不等同于目标环境最终验收", report["boundary"])
        access = (report1 / "access.txt").read_text(encoding="utf-8")
        self.assertIn("https://tcgp.internal/", access)
        self.assertIn("Syslog TLS", access)
        self.assertIn("manual.backup_restore", access)
        # 脱敏：Secret 值不得出现在报告/日志/输出
        combined = result.stdout + result.stderr + (report1 / "deploy.log").read_text(encoding="utf-8") + json.dumps(report, ensure_ascii=False) + access
        for fake_secret in self.fake_secret_values:
            self.assertNotIn(fake_secret, combined)
        # 权限与幂等
        self.assertEqual(stat.S_IMODE((render_dir / "control-plane.env").stat().st_mode), 0o600)
        before = {name: (render_dir / name).read_text(encoding="utf-8") for name in ("compose.env", "control-plane.env", "data-plane.env")}
        report2 = self.root / "report-d2"
        again = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--stage", "all", "--report-dir", str(report2), "--render-dir", str(render_dir)]
        )
        self.assertEqual(again.returncode, 0, again.stdout + again.stderr)
        after = {name: (render_dir / name).read_text(encoding="utf-8") for name in ("compose.env", "control-plane.env", "data-plane.env")}
        self.assertEqual(before, after)

    def test_d_deploy_failure_and_verify_failure_exit_codes(self) -> None:
        self.write_secret_files()
        profile = self.d_profile()
        result = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--stage", "all", "--report-dir", str(self.root / "rep-fail"), "--render-dir", str(self.root / "r-fail")],
            FAKE_DOCKER_DEPLOY_FAIL="1",
        )
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("migrate-control", result.stderr)

        result = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--stage", "all", "--report-dir", str(self.root / "rep-vf"), "--render-dir", str(self.root / "r-vf")],
            FAKE_DOCKER_MISSING_SERVICE="data-plane",
        )
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        report = json.loads((self.root / "rep-vf" / "verify-report.json").read_text(encoding="utf-8"))
        self.assertGreater(report["summary"]["fail"], 0)

    def test_d_verify_only_does_not_deploy(self) -> None:
        self.write_secret_files()
        profile = self.d_profile()
        render_dir = self.root / "render-vo"
        report = self.root / "rep-vo"
        configure = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--stage", "configure", "--report-dir", str(self.root / "rep-cfg"), "--render-dir", str(render_dir)]
        )
        self.assertEqual(configure.returncode, 0, configure.stdout + configure.stderr)
        log = self.root / "vo-docker.log"
        result = self.deploy(
            ["--topology", "D", "--profile", str(profile), "--verify-only", "--stage", "verify", "--report-dir", str(report), "--render-dir", str(render_dir)],
            FAKE_DOCKER_LOG=str(log),
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        logged = log.read_text(encoding="utf-8")
        self.assertNotIn(" up ", logged)
        self.assertNotIn(" run ", logged)
        self.assertTrue((report / "verify-report.json").is_file())


class K8sFlowTest(Base):
    def test_e_dry_run_then_full_flow_with_apply_secrets(self) -> None:
        self.write_secret_files()
        profile = self.e_profile()
        dry_report = self.root / "e-dry"
        dry = self.deploy(
            ["--topology", "E", "--profile", str(profile), "--dry-run", "--report-dir", str(dry_report), "--render-dir", str(self.root / "e-render-dry")],
        )
        self.assertEqual(dry.returncode, 0, dry.stdout + dry.stderr)
        helm_log = Path(self.logs["FAKE_HELM_LOG"]).read_text(encoding="utf-8")
        self.assertNotIn("upgrade --install", helm_log)
        self.assertTrue((dry_report / "dry-run-plan.txt").is_file())

        report = self.root / "e-report"
        render_dir = self.root / "e-render"
        result = self.deploy(
            ["--topology", "E", "--profile", str(profile), "--stage", "all", "--apply-secrets", "--report-dir", str(report), "--render-dir", str(render_dir)],
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        kubectl_log = Path(self.logs["FAKE_KUBECTL_LOG"]).read_text(encoding="utf-8")
        self.assertIn("create secret generic tcgp-control-plane-secrets", kubectl_log)
        self.assertIn("create secret generic tcgp-data-plane-secrets", kubectl_log)
        self.assertIn("create secret generic tcgp-db-backup", kubectl_log)
        self.assertIn("create configmap tcgp-region-rules", kubectl_log)
        helm_log = Path(self.logs["FAKE_HELM_LOG"]).read_text(encoding="utf-8")
        self.assertIn("upgrade --install tcgp-control-plane", helm_log)
        self.assertIn("upgrade --install tcgp-data-plane", helm_log)
        self.assertIn("upgrade --install tcgp-frontend", helm_log)
        self.assertIn("all-control-plane-values.yaml", helm_log)
        report_json = json.loads((report / "verify-report.json").read_text(encoding="utf-8"))
        self.assertEqual(report_json["summary"]["fail"], 0)
        checks = {c["id"]: c for c in report_json["checks"]}
        self.assertEqual(checks["security.rules"]["status"], "PASS")
        self.assertEqual(checks["verify.audit"]["status"], "MANUAL")

    def test_abc_gitops_role_all_and_helm_mode(self) -> None:
        self.write_secret_files()
        profile = self.combined_profile()
        report = self.root / "c-report"
        result = self.deploy(
            ["--topology", "C", "--role", "all", "--profile", str(profile), "--stage", "all", "--mode", "gitops",
             "--apply-secrets", "--report-dir", str(report), "--render-dir", str(self.root / "c-render")]
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        kubectl_log = Path(self.logs["FAKE_KUBECTL_LOG"]).read_text(encoding="utf-8")
        self.assertIn("apply -f", kubectl_log)
        self.assertIn("application-center.yaml", kubectl_log)
        self.assertIn("application-region.yaml", kubectl_log)
        self.assertIn("wait --for=jsonpath={.status.sync.status}=Synced", kubectl_log)
        self.assertIn("wait --for=jsonpath={.status.health.status}=Healthy", kubectl_log)
        report_json = json.loads((report / "verify-report.json").read_text(encoding="utf-8"))
        self.assertEqual(report_json["summary"]["fail"], 0)
        checks = {c["id"]: c for c in report_json["checks"]}
        self.assertEqual(checks["deploy.argocd.tcgp-center"]["status"], "PASS")
        self.assertIn("deploy.argocd.tcgp-region-cn-east-1", checks)

        # Helm 模式中心角色
        Path(self.logs["FAKE_HELM_LOG"]).write_text("", encoding="utf-8")
        c_center = self.c_center_profile()
        helm_result = self.deploy(
            ["--topology", "C", "--role", "center", "--profile", str(c_center), "--mode", "helm", "--stage", "all",
             "--report-dir", str(self.root / "c-helm-report"), "--render-dir", str(self.root / "c-helm-render")]
        )
        self.assertEqual(helm_result.returncode, 0, helm_result.stdout + helm_result.stderr)
        helm_log = Path(self.logs["FAKE_HELM_LOG"]).read_text(encoding="utf-8")
        self.assertIn("upgrade --install tcgp-control-plane", helm_log)
        self.assertIn("upgrade --install tcgp-frontend", helm_log)
        self.assertIn("center-control-plane-values.yaml", helm_log)

    def test_verify_only_skips_k8s_deploy(self) -> None:
        self.write_secret_files()
        profile = self.e_profile()
        render_dir = self.root / "e-render-vo"
        configure = self.deploy(
            ["--topology", "E", "--profile", str(profile), "--stage", "configure", "--render-dir", str(render_dir),
             "--report-dir", str(self.root / "e-cfg-report")]
        )
        self.assertEqual(configure.returncode, 0, configure.stdout + configure.stderr)
        helm_log = Path(self.logs["FAKE_HELM_LOG"])
        helm_log.write_text("", encoding="utf-8")
        result = self.deploy(
            ["--topology", "E", "--profile", str(profile), "--verify-only", "--stage", "verify",
             "--report-dir", str(self.root / "e-vo-report"), "--render-dir", str(render_dir)]
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertNotIn("upgrade --install", helm_log.read_text(encoding="utf-8"))
        self.assertTrue((self.root / "e-vo-report" / "verify-report.json").is_file())


if __name__ == "__main__":
    unittest.main()
