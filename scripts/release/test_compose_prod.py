#!/usr/bin/env python3
"""形态 D 生产 Compose 配置、TLS/Secret 校验与备份恢复脚本回归测试。"""

from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
COMPOSE_FILE = ROOT / "deploy/compose/docker-compose.prod.yml"
PROD_DIR = ROOT / "deploy/compose/prod"
VALIDATE_SCRIPT = ROOT / "scripts/release/validate-compose-prod.sh"
BACKUP_SCRIPT = ROOT / "scripts/release/backup-compose.sh"
RESTORE_SCRIPT = ROOT / "scripts/release/restore-compose.sh"
DOCKER = os.environ.get("DOCKER_BIN", "docker")
DIGEST = "sha256:" + "a" * 64


def test_token() -> str:
    return os.urandom(24).hex()

FAKE_DOCKER = """\
#!/usr/bin/env bash
set -euo pipefail
printf '%s\\n' "$*" >> "${FAKE_DOCKER_LOG:?}"
joined=" $* "
case "${joined}" in
  *pg_dump*) printf 'PGDMP-FAKE-%s' "${@: -1}" ;;
  *pg_restore*) cat >/dev/null ;;
esac
exit 0
"""


def fixture_env(compose_env_file: Path, aux_dir: Path, rules_dir: Path, control_env: Path, data_env: Path) -> dict[str, str]:
    text = (PROD_DIR / "compose.env.example").read_text(encoding="utf-8")
    text = text.replace("REPLACE_WITH_64_HEX", "a" * 64)
    text = text.replace("TCGP_SECRETS_DIR=/etc/tcgp/secrets", f"TCGP_SECRETS_DIR={aux_dir}")
    text = text.replace("TCGP_RULES_DIR=/etc/tcgp/rules", f"TCGP_RULES_DIR={rules_dir}")
    text = text.replace("CONTROL_PLANE_ENV_FILE=/etc/tcgp/control-plane.env", f"CONTROL_PLANE_ENV_FILE={control_env}")
    text = text.replace("DATA_PLANE_ENV_FILE=/etc/tcgp/data-plane.env", f"DATA_PLANE_ENV_FILE={data_env}")
    compose_env_file.write_text(text, encoding="utf-8")
    return {"COMPOSE_ENV_FILE": str(compose_env_file)}


class ComposeProdTestBase(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.aux = self.root / "aux"
        self.rules = self.root / "rules"
        self.aux.mkdir()
        self.rules.mkdir()
        self.root_admin = test_token()
        self.root_migrator = test_token()
        self.root_app = test_token()
        self.root_pepper = test_token()
        self.root_hmac = test_token()
        (self.aux / "postgres_admin_password").write_text(self.root_admin, encoding="utf-8")
        (self.aux / "db_migrate_password").write_text(self.root_migrator, encoding="utf-8")
        (self.aux / "db_app_password").write_text(self.root_app, encoding="utf-8")
        (self.aux / "oidc_client_secret").write_text("", encoding="utf-8")
        (self.aux / "break_glass_credential").write_text("", encoding="utf-8")
        (self.aux / "vault_token").write_text(self.root_hmac, encoding="utf-8")
        (self.aux / "control_plane_api_key").write_text("tcgp_ak_" + "b" * 40, encoding="utf-8")
        (self.aux / "detection_identity_pepper").write_text(test_token() * 2, encoding="utf-8")
        (self.aux / "kafka_sasl_password").write_text(test_token(), encoding="utf-8")
        placeholder_cert = "-----BEGIN " + "CERTIFICATE-----\ndummy\n-----END " + "CERTIFICATE-----\n"
        placeholder_key = "-----BEGIN " + "PRIVATE KEY-----\ndummy\n-----END " + "PRIVATE KEY-----\n"
        for name in (
            "tls_cert",
            "syslog_tls_cert",
            "internal_mtls_ca",
            "internal_control_plane_cert",
            "internal_data_plane_cert",
        ):
            (self.aux / name).write_text(placeholder_cert, encoding="utf-8")
        for name in (
            "tls_key",
            "syslog_tls_key",
            "internal_control_plane_key",
            "internal_data_plane_key",
        ):
            (self.aux / name).write_text(placeholder_key, encoding="utf-8")
        if shutil.which("openssl"):
            for prefix, host in (("tls", "tcgp.local"), ("syslog_tls", "syslog.tcgp.local")):
                result = subprocess.run(
                    [
                        "openssl",
                        "req",
                        "-x509",
                        "-newkey",
                        "rsa:2048",
                        "-nodes",
                        "-days",
                        "1",
                        "-subj",
                        f"/CN={host}",
                        "-keyout",
                        str(self.aux / f"{prefix}_key"),
                        "-out",
                        str(self.aux / f"{prefix}_cert"),
                    ],
                    text=True,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.PIPE,
                    check=False,
                )
                self.assertEqual(result.returncode, 0, result.stderr)
            self.write_internal_mtls_pki()
        if not (self.aux / "internal_mtls_ca").is_file() or "BEGIN CERTIFICATE" not in (self.aux / "internal_mtls_ca").read_text(encoding="utf-8"):
            placeholder = "-----BEGIN " + "CERTIFICATE-----\ndummy\n-----END " + "CERTIFICATE-----\n"
            (self.aux / "internal_mtls_ca").write_text(placeholder, encoding="utf-8")
        (self.aux / "kafka_tls_ca").write_text((self.aux / "internal_mtls_ca").read_text(encoding="utf-8"), encoding="utf-8")
        (self.rules / "R-PROD-001.json").write_text('{"id":"R-PROD-001"}\n', encoding="utf-8")
        self.control_env = self.root / "control-plane.env"
        self.control_env.write_text(
            (PROD_DIR / "control-plane.env.example").read_text(encoding="utf-8"),
            encoding="utf-8",
        )
        data_template = (PROD_DIR / "data-plane.env.example").read_text(encoding="utf-8")
        data_template = data_template.replace("REPLACE_WITH_DB_APP_PASSWORD", self.root_app)
        data_template = data_template.replace("REPLACE_WITH_32_BYTE_SECRET", self.root_pepper)
        data_template = data_template.replace("REPLACE_WITH_DIFFERENT_32_BYTE_SECRET", self.root_hmac)
        self.data_env = self.root / "data-plane.env"
        self.data_env.write_text(data_template, encoding="utf-8")
        self.compose_env = self.root / "compose.env"
        self.env = fixture_env(self.compose_env, self.aux, self.rules, self.control_env, self.data_env)
        self.env["PATH"] = f"{self.root / 'bin'}:{os.environ.get('PATH', '')}"

    def write_internal_mtls_pki(self) -> None:
        def run(args: list[str]) -> None:
            result = subprocess.run(
                args, text=True, stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, check=False
            )
            self.assertEqual(result.returncode, 0, result.stderr)

        ca_key = self.root / "internal_ca.key"
        run(
            [
                "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1",
                "-subj", "/CN=tcgp-internal-ca",
                "-keyout", str(ca_key), "-out", str(self.aux / "internal_mtls_ca"),
            ]
        )
        for name, cn, usage, ext in (
            ("control_plane", "control-plane", "serverAuth", "subjectAltName=DNS:control-plane\n"),
            ("data_plane", "data-plane", "clientAuth", ""),
        ):
            csr = self.root / f"{name}.csr"
            key = self.aux / f"internal_{name}_key"
            ext_file = self.root / f"{name}.ext"
            ext_file.write_text(
                ext
                + "basicConstraints=CA:FALSE\n"
                + "keyUsage=digitalSignature,keyEncipherment\n"
                + f"extendedKeyUsage={usage}\n",
                encoding="utf-8",
            )
            run(
                [
                    "openssl", "req", "-newkey", "rsa:2048", "-nodes",
                    "-subj", f"/CN={cn}", "-keyout", str(key), "-out", str(csr),
                ]
            )
            run(
                [
                    "openssl", "x509", "-req", "-days", "1", "-in", str(csr),
                    "-CA", str(self.aux / "internal_mtls_ca"),
                    "-CAkey", str(ca_key),
                    "-CAcreateserial",
                    "-extfile", str(ext_file),
                    "-out", str(self.aux / f"internal_{name}_cert"),
                ]
            )

    def run_command(self, command: list[str], env: dict[str, str] | None = None) -> subprocess.CompletedProcess[str]:
        merged = os.environ.copy()
        for key in ("TCGP_SECRETS_DIR", "TCGP_RULES_DIR", "CONTROL_PLANE_ENV_FILE", "DATA_PLANE_ENV_FILE"):
            merged.pop(key, None)
        if env:
            merged.update(env)
        return subprocess.run(
            command,
            cwd=ROOT,
            env=merged,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

    def compose_config_json(self) -> dict:
        result = self.run_command(
            [DOCKER, "compose", "--env-file", str(self.compose_env), "-f", str(COMPOSE_FILE), "config", "--format", "json"],
            self.env,
        )
        if result.returncode != 0:
            self.fail(f"docker compose config 应成功但失败：{result.stderr}")
        return json.loads(result.stdout)


class ComposeProdConfigTest(ComposeProdTestBase):
    @unittest.skipUnless(shutil.which(DOCKER), "需要 Docker CLI 渲染 Compose 配置")
    def test_production_compose_static_contract(self) -> None:
        config = self.compose_config_json()
        services = config["services"]
        self.assertEqual(
            set(services),
            {
                "postgres",
                "db-init",
                "migrate-control",
                "migrate-region",
                "kafka",
                "control-plane",
                "data-plane",
                "frontend",
                "gateway",
            },
        )
        for name, service in services.items():
            image = service.get("image")
            self.assertRegex(image or "", r"@sha256:[0-9a-f]{64}$", f"{name} 镜像必须固定 digest")
            self.assertNotIn(":latest", image or "")
            environment = service.get("environment") or {}
            if isinstance(environment, dict):
                for key, value in environment.items():
                    self.assertNotIn("L3_FAKE_KMS", key, f"{name} 禁止 L3_FAKE_KMS")
                    if key == "DEMO_MODE":
                        self.assertNotEqual(value, "true", f"{name} DEMO_MODE 不允许 true")

        control_env = services["control-plane"]["environment"]
        self.assertEqual(control_env["SPRING_PROFILES_ACTIVE"], "")
        self.assertEqual(control_env["TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"], "false")
        self.assertEqual(control_env["AUDIT_STORE"], "postgres")
        self.assertNotIn("DEMO_MODE", control_env)
        data_env = services["data-plane"]["environment"]
        self.assertEqual(data_env["DEMO_MODE"], "false")
        self.assertEqual(data_env["INGEST_SYSLOG_TLS_ADDR"], ":6514")
        self.assertEqual(data_env["INGEST_PULL_REQUIRE_TLS"], "true")

        for name in ("postgres", "db-init", "migrate-control", "migrate-region", "kafka", "control-plane", "frontend"):
            self.assertNotIn("ports", services[name], f"{name} 不应暴露宿主机端口")
        self.assertEqual([(port["target"], port["protocol"]) for port in services["data-plane"]["ports"]], [(6514, "tcp")])
        self.assertEqual(
            sorted(port["target"] for port in services["gateway"]["ports"]),
            [8080, 8443],
        )
        def secret_sources(service: dict) -> set[str]:
            return {
                item["source"] if isinstance(item, dict) else item
                for item in service.get("secrets", [])
            }

        self.assertIn("tls_cert", secret_sources(services["gateway"]))
        self.assertIn("tls_key", secret_sources(services["gateway"]))
        self.assertIn("syslog_tls_cert", secret_sources(services["data-plane"]))
        self.assertIn("db_app_password", secret_sources(services["control-plane"]))
        self.assertIn("internal_mtls_ca", secret_sources(services["control-plane"]))
        self.assertIn("internal_control_plane_cert", secret_sources(services["control-plane"]))
        self.assertIn("internal_mtls_ca", secret_sources(services["data-plane"]))
        self.assertIn("control_plane_api_key", secret_sources(services["data-plane"]))

        control_healthcheck = services["control-plane"].get("healthcheck")
        self.assertIsNotNone(control_healthcheck, "control-plane 必须配置健康检查")
        self.assertIn("/api/v1/health", " ".join(control_healthcheck["test"]))
        self.assertEqual(
            services["frontend"]["depends_on"]["control-plane"]["condition"],
            "service_healthy",
            "frontend 必须等待 control-plane 健康后再启动",
        )

        nginx_conf = (PROD_DIR / "gateway-nginx.conf").read_text(encoding="utf-8")
        self.assertIn("ssl_certificate /run/secrets/tls_cert;", nginx_conf)
        self.assertIn("ssl_certificate_key /run/secrets/tls_key;", nginx_conf)
        self.assertIn("return 301 https://$host$request_uri;", nginx_conf)
        self.assertIn("TLSv1.2 TLSv1.3", nginx_conf)

    @unittest.skipUnless(shutil.which(DOCKER), "需要 Docker CLI 执行配置校验")
    def test_validate_script_accepts_valid_fixture_and_rejects_unsafe_values(self) -> None:
        result = self.run_command(["bash", str(VALIDATE_SCRIPT)], self.env)
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        self.assertIn("PASS: 生产 Compose 静态校验通过", result.stdout)

        # 在真实 data-plane.env 增加 fake KMS：必须被拒绝
        original_data = self.data_env.read_text(encoding="utf-8")
        self.data_env.write_text(original_data + "\nL3_FAKE_KMS_KEK=dummy\n", encoding="utf-8")
        result = self.run_command(["bash", str(VALIDATE_SCRIPT)], self.env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("L3_FAKE_KMS", result.stderr)
        self.data_env.write_text(original_data, encoding="utf-8")

        # control-plane 开启测试身份头必须被拒绝
        original_control = self.control_env.read_text(encoding="utf-8")
        self.control_env.write_text(
            original_control.replace(
                "TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false",
                "TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true",
            ),
            encoding="utf-8",
        )
        result = self.run_command(["bash", str(VALIDATE_SCRIPT)], self.env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true", result.stderr)
        self.control_env.write_text(original_control, encoding="utf-8")

        # 数据面内部调用使用明文 http:// 必须被拒绝
        original_data = self.data_env.read_text(encoding="utf-8")
        self.data_env.write_text(
            original_data.replace(
                "AUTONOMY_CONTROL_PLANE_URL=https://control-plane:8443",
                "AUTONOMY_CONTROL_PLANE_URL=http://control-plane:8080",
            ),
            encoding="utf-8",
        )
        result = self.run_command(["bash", str(VALIDATE_SCRIPT)], self.env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("禁止明文 http://", result.stderr)
        self.data_env.write_text(original_data, encoding="utf-8")

    @unittest.skipUnless(shutil.which(DOCKER), "需要 Docker CLI 执行配置校验")
    def test_validate_script_rejects_missing_tls_secret(self) -> None:
        (self.aux / "tls_key").unlink()
        result = self.run_command(["bash", str(VALIDATE_SCRIPT)], self.env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("tls_key", result.stderr)


class ComposeProdScriptTest(ComposeProdTestBase):
    def write_fake_docker(self) -> tuple[Path, Path]:
        bin_dir = self.root / "bin"
        bin_dir.mkdir()
        fake = bin_dir / "docker"
        fake.write_text(FAKE_DOCKER, encoding="utf-8")
        fake.chmod(fake.stat().st_mode | stat.S_IXUSR)
        log = self.root / "docker.log"
        return fake, log

    def test_backup_and_restore_scripts_with_fake_docker(self) -> None:
        fake, log = self.write_fake_docker()
        env = dict(self.env)
        env.update({"DOCKER_BIN": str(fake), "FAKE_DOCKER_LOG": str(log), "BACKUP_DIR": str(self.root / "backups")})
        result = self.run_command(["bash", str(BACKUP_SCRIPT)], env)
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        backup_root = self.root / "backups"
        run_dirs = sorted(path for path in backup_root.iterdir() if path.is_dir())
        self.assertEqual(len(run_dirs), 1)
        run_dir = run_dirs[0]
        self.assertTrue((run_dir / "tcgp_control.dump").is_file())
        self.assertTrue((run_dir / "tcgp_data.dump").is_file())
        self.assertTrue((run_dir / "checksums.sha256").is_file())
        manifest = (run_dir / "manifest.txt").read_text(encoding="utf-8")
        self.assertIn("secrets_included=false", manifest)
        self.assertIn("tcgp_control tcgp_data", manifest)
        self.assertNotIn(self.root_app, manifest)
        checksum_result = subprocess.run(
            ["bash", "-c", "sha256sum -c checksums.sha256"],
            cwd=run_dir,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )
        self.assertEqual(checksum_result.returncode, 0, checksum_result.stderr)

        # 未确认不允许恢复
        log.write_text("", encoding="utf-8")
        restore_env = dict(env)
        restore_env["CONFIRM_RESTORE"] = "0"
        result = self.run_command(["bash", str(RESTORE_SCRIPT), str(run_dir)], restore_env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("CONFIRM_RESTORE=1", result.stderr)
        self.assertNotIn("pg_restore", log.read_text(encoding="utf-8"))

        # 确认后恢复调用 pg_restore
        restore_env["CONFIRM_RESTORE"] = "1"
        restore_env["RESTORE_START_SERVICES"] = "0"
        result = self.run_command(["bash", str(RESTORE_SCRIPT), str(run_dir)], restore_env)
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        logged = log.read_text(encoding="utf-8")
        self.assertIn("stop control-plane data-plane frontend gateway", logged)
        self.assertEqual(logged.count("pg_restore"), 2)

        # 篡改 dump 后校验失败
        (run_dir / "tcgp_control.dump").write_text("corrupted", encoding="utf-8")
        result = self.run_command(["bash", str(RESTORE_SCRIPT), str(run_dir)], restore_env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("校验失败", result.stderr)

    @unittest.skipUnless(shutil.which(DOCKER), "需要 Docker CLI 渲染 Compose 配置")
    def test_role_split_compose_render_validate_and_backup_restore(self) -> None:
        (self.aux / "oidc_client_secret").write_text(test_token(), encoding="utf-8")
        center_profile = self.root / "D-CENTER.env"
        region_profile = self.root / "D-REGION.env"
        for src, dst, role in (
            ("D-CENTER.env.example", center_profile, "center"),
            ("D-REGION.env.example", region_profile, "region"),
        ):
            text = (PROD_DIR.parents[2] / "deploy/profiles" / src).read_text(encoding="utf-8")
            text = text.replace("TCGP_SECRETS_DIR=/etc/tcgp/secrets", f"TCGP_SECRETS_DIR={self.aux}")
            if role == "region":
                text = text.replace("TCGP_RULES_DIR=/etc/tcgp/rules", f"TCGP_RULES_DIR={self.rules}")
            dst.write_text(text, encoding="utf-8")
            dst.chmod(0o600)
        center_render = self.root / "render-center"
        region_render = self.root / "render-region"
        merged = os.environ.copy()
        for key in ("TCGP_SECRETS_DIR", "TCGP_RULES_DIR", "CONTROL_PLANE_ENV_FILE", "DATA_PLANE_ENV_FILE", "COMPOSE_ROLE", "COMPOSE_FILE", "COMPOSE_ENV_FILE"):
            merged.pop(key, None)
        center = subprocess.run(
            [sys.executable, str(ROOT / "scripts/release/tcgp_deploy.py"), "--topology", "D", "--role", "center",
             "--profile", str(center_profile), "--stage", "configure", "--render-dir", str(center_render),
             "--report-dir", str(self.root / "rep-center")],
            cwd=ROOT, env=merged, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertEqual(center.returncode, 0, center.stdout + center.stderr)
        region = subprocess.run(
            [sys.executable, str(ROOT / "scripts/release/tcgp_deploy.py"), "--topology", "D", "--role", "region",
             "--profile", str(region_profile), "--stage", "configure", "--render-dir", str(region_render),
             "--report-dir", str(self.root / "rep-region")],
            cwd=ROOT, env=merged, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertEqual(region.returncode, 0, region.stdout + region.stderr)
        center_cfg = subprocess.run(
            [DOCKER, "compose", "--env-file", str(center_render / "compose.env"), "-f",
             str(ROOT / "deploy/compose/docker-compose.prod-center.yml"), "config", "--format", "json"],
            cwd=ROOT, env=merged, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertEqual(center_cfg.returncode, 0, center_cfg.stderr)
        center_services = set(json.loads(center_cfg.stdout)["services"])
        self.assertEqual(center_services, {"migrate-control", "control-plane", "frontend", "gateway"})
        region_cfg = subprocess.run(
            [DOCKER, "compose", "--env-file", str(region_render / "compose.env"), "-f",
             str(ROOT / "deploy/compose/docker-compose.prod-region.yml"), "config", "--format", "json"],
            cwd=ROOT, env=merged, text=True, stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertEqual(region_cfg.returncode, 0, region_cfg.stderr)
        region_services = set(json.loads(region_cfg.stdout)["services"])
        self.assertEqual(region_services, {"migrate-region", "data-plane", "gateway"})

        fake, log = self.write_fake_docker()
        for role, render_dir, compose_name, expected_db, expected_stop in (
            ("center", center_render, "docker-compose.prod-center.yml", "tcgp_control", "control-plane frontend gateway"),
            ("region", region_render, "docker-compose.prod-region.yml", "tcgp_data", "data-plane gateway"),
        ):
            with self.subTest(role=role):
                backup_dir = self.root / f"backups-{role}"
                env = dict(merged)
                env.update({
                    "DOCKER_BIN": str(fake),
                    "FAKE_DOCKER_LOG": str(log),
                    "BACKUP_DIR": str(backup_dir),
                    "COMPOSE_ENV_FILE": str(render_dir / "compose.env"),
                    "COMPOSE_FILE": str(ROOT / "deploy/compose" / compose_name),
                    "COMPOSE_ROLE": role,
                })
                result = self.run_command(["bash", str(BACKUP_SCRIPT)], env)
                self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
                run_dir = sorted(p for p in backup_dir.iterdir() if p.is_dir())[0]
                self.assertEqual(
                    sorted(p.name for p in run_dir.glob("*.dump")), [f"{expected_db}.dump"]
                )
                self.assertIn(f"compose_role={role}", (run_dir / "manifest.txt").read_text(encoding="utf-8"))
                log.write_text("", encoding="utf-8")
                restore_env = dict(env)
                restore_env.update({"CONFIRM_RESTORE": "1", "RESTORE_START_SERVICES": "1"})
                restored = self.run_command(["bash", str(RESTORE_SCRIPT), str(run_dir)], restore_env)
                self.assertEqual(restored.returncode, 0, restored.stderr + restored.stdout)
                logged = log.read_text(encoding="utf-8")
                self.assertIn(f"stop {expected_stop}", logged)
                self.assertEqual(logged.count("pg_restore"), 1)

    def test_shell_syntax(self) -> None:
        for script in (VALIDATE_SCRIPT, BACKUP_SCRIPT, RESTORE_SCRIPT):
            result = self.run_command(["bash", "-n", str(script)])
            self.assertEqual(result.returncode, 0, f"{script}: {result.stderr}")
        for script in (PROD_DIR / "init-db.sh", PROD_DIR / "flyway-entrypoint.sh", PROD_DIR / "control-plane-entrypoint.sh"):
            result = self.run_command(["sh", "-n", str(script)])
            self.assertEqual(result.returncode, 0, f"{script}: {result.stderr}")


if __name__ == "__main__":
    unittest.main()
