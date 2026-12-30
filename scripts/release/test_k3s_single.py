#!/usr/bin/env python3
"""K3s 单节点最小生产形态 E（ADR-0010）values、预检、安装与备份恢复回归测试。"""

from __future__ import annotations

import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import tempfile
import unittest


ROOT = Path(__file__).resolve().parents[2]
CHART = ROOT / "deploy/helm/tcgp"
VALUES = CHART / "values"
PREFLIGHT = ROOT / "scripts/release/preflight-k3s-single.sh"
INSTALL = ROOT / "scripts/release/install-k3s-single.sh"
BACKUP = ROOT / "scripts/release/backup-k3s-single.sh"
RESTORE = ROOT / "scripts/release/restore-k3s-single.sh"
HELM = os.environ.get("HELM_BIN", "helm")
DIGESTS = {
    "CONTROL_DIGEST": "sha256:" + "a" * 64,
    "DATA_DIGEST": "sha256:" + "c" * 64,
    "FRONTEND_DIGEST": "sha256:" + "d" * 64,
    "FLYWAY_DIGEST": "sha256:" + "b" * 64,
}
BASE_ENV = {
    **DIGESTS,
    "NAMESPACE": "tcgp",
    "KUBE_CONTEXT": "k3s-test",
    "INGRESS_CLASS": "nginx",
    "CLUSTER_ISSUER": "letsencrypt-prod",
    "TCGP_DOMAIN": "tcgp.internal.test",
    "REGION_DATA_HOST": "region-data.internal.test",
    "DATA_PLANE_URL": "https://region-data.internal.test",
    "REGION_ID": "22222222-2222-4222-8222-222222222222",
    "TENANT_ID": "11111111-1111-4111-8111-111111111111",
    "DEVICE_CIDR": "192.0.2.0/24",
    "KAFKA_SECURITY_PROTOCOL": "SASL_SSL",
    "KAFKA_SASL_MECHANISM": "SCRAM-SHA-256",
    "KAFKA_SASL_USERNAME": "tcgp-data-plane",
}
FAKE_KUBECTL = """\
#!/usr/bin/env python3
import os, sys

raw = sys.argv[1:]
joined = " ".join(raw)
log = os.environ.get("FAKE_KUBECTL_LOG")
if log:
    with open(log, "a", encoding="utf-8") as handle:
        handle.write(joined + "\\n")

args = raw[:]
while args:
    if args[0] in ("--context", "-n", "--namespace") and len(args) >= 2:
        args = args[2:]
        continue
    break

if args[:2] == ["config", "get-contexts"]:
    sys.exit(0)
if args[:2] == ["get", "namespace"]:
    sys.exit(0)
if args[:2] == ["get", "nodes"]:
    print("node-1|v1.35.5+k3s1")
    sys.exit(0)
if args[:2] == ["get", "secret"]:
    name = args[2]
    keys = {
        "tcgp-control-plane-secrets": ["CONTROL_PLANE_DB_URL", "CONTROL_PLANE_DB_USERNAME", "CONTROL_PLANE_DB_PASSWORD"],
        "tcgp-control-plane-db-migrations": ["FLYWAY_URL", "FLYWAY_USER", "FLYWAY_PASSWORD"],
        "tcgp-data-plane-secrets": ["POSTGRES_DSN", "KAFKA_BROKERS", "DETECTION_IDENTITY_PEPPER", "KAFKA_TLS_CA_PEM", "KAFKA_SASL_PASSWORD"],
        "tcgp-region-db-migrations": ["FLYWAY_URL", "FLYWAY_USER", "FLYWAY_PASSWORD"],
        "tcgp-db-backup": ["BACKUP_PGUSER", "BACKUP_PGPASSWORD"],
        "tcgp-region-syslog-tls": ["syslog.crt", "syslog.key"],
        "tcgp-control-plane-internal-mtls": [
            "internal_mtls_ca",
            "internal_control_plane_cert",
            "internal_control_plane_key",
        ],
        "tcgp-data-plane-internal-mtls": [
            "internal_mtls_ca",
            "internal_data_plane_cert",
            "internal_data_plane_key",
            "control_plane_api_key",
        ],
    }.get(name)
    if keys is None:
        sys.exit(1)
    missing = os.environ.get("FAKE_MISSING_SECRET_KEY")
    if name == "tcgp-region-syslog-tls" and missing:
        keys = [key for key in keys if key != missing]
    missing_internal = os.environ.get("FAKE_MISSING_INTERNAL_MTLS_KEY")
    if name in ("tcgp-control-plane-internal-mtls", "tcgp-data-plane-internal-mtls") and missing_internal:
        keys = [key for key in keys if key != missing_internal]
    missing_backup = os.environ.get("FAKE_MISSING_BACKUP_KEY")
    if name == "tcgp-db-backup" and missing_backup:
        keys = [key for key in keys if key != missing_backup]
    if os.environ.get("FAKE_DATA_PLANE_FAKE_KMS") == "1" and name == "tcgp-data-plane-secrets":
        keys = keys + ["L3_FAKE_KMS_KEY_ID", "L3_FAKE_KMS_KEK"]
    print("\\n".join(keys))
    sys.exit(0)
if args[:2] == ["get", "configmap"] and "tcgp-region-rules" in args:
    print("R-PROD-001.json")
    sys.exit(0)
if args[:2] == ["get", "ingressclass"]:
    sys.exit(0)
if args[:2] == ["get", "clusterissuer"]:
    sys.exit(0)
if args[:2] == ["get", "crd"]:
    sys.exit(0)
if args[:1] == ["apply"]:
    sys.stdin.read()
    sys.exit(0)
if args[:1] == ["wait"]:
    sys.exit(0)
if args[:1] == ["delete"]:
    sys.exit(0)
if args[:1] == ["scale"]:
    sys.exit(0)
if args[:1] == ["exec"]:
    if "pg_dump" in joined:
        sys.stdout.buffer.write(b"PGDMP-FAKE")
    elif "pg_restore" in joined:
        sys.stdin.buffer.read()
    sys.exit(0)
if args[:2] == ["rollout", "status"]:
    sys.exit(0)
sys.exit(1)
"""

FAKE_HELM = """\
#!/usr/bin/env bash
set -euo pipefail
printf '%s\\n' "$*" >> "${FAKE_HELM_LOG:?}"
if [[ "$1" == "template" ]]; then
  echo "apiVersion: v1"
  echo "kind: List"
  echo "items: []"
fi
exit 0
"""


class K3sSingleTestBase(unittest.TestCase):
    def setUp(self) -> None:
        if not shutil.which(HELM):
            self.skipTest(f"缺少 helm：{HELM}")
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self.fake_kubectl = self.bin / "kubectl"
        self.fake_kubectl.write_text(FAKE_KUBECTL, encoding="utf-8")
        self.fake_kubectl.chmod(self.fake_kubectl.stat().st_mode | stat.S_IXUSR)
        self.fake_helm = self.bin / "helm"
        self.fake_helm.write_text(FAKE_HELM, encoding="utf-8")
        self.fake_helm.chmod(self.fake_helm.stat().st_mode | stat.S_IXUSR)

    def run_script(self, command: list[str], **env_values: str) -> subprocess.CompletedProcess[str]:
        env = os.environ.copy()
        for key in list(BASE_ENV) + ["FAKE_KUBECTL_LOG", "FAKE_HELM_LOG", "SKIP_SMOKE"]:
            env.pop(key, None)
        env.update(BASE_ENV)
        env.update(env_values)
        return subprocess.run(
            command,
            cwd=ROOT,
            env=env,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )


class K3sSingleHelmTest(K3sSingleTestBase):
    def test_static_preflight_and_render_constraints(self) -> None:
        result = self.run_script(["bash", str(PREFLIGHT)], CHECK_CLUSTER="0")
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        self.assertIn("PASS: 静态渲染与单节点最小生产约束检查通过", result.stdout)

        control = self.run_script(
            [
                HELM, "template", "tcgp-control-plane", str(CHART),
                "-f", str(VALUES / "center-control-plane.yaml"),
                "-f", str(VALUES / "k3s-single-node-control-plane.yaml"),
                "--set", f"image.digest={DIGESTS['CONTROL_DIGEST']}",
                "--set", f"migrations.image.digest={DIGESTS['FLYWAY_DIGEST']}",
                "--set", f"config.DATA_PLANE_URL={BASE_ENV['DATA_PLANE_URL']}",
            ]
        )
        self.assertEqual(control.returncode, 0, control.stderr)
        self.assertIn("replicas: 1", control.stdout)
        self.assertNotIn("kind: HorizontalPodAutoscaler", control.stdout)
        self.assertNotIn("kind: PodDisruptionBudget", control.stdout)
        self.assertIn('TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "false"', control.stdout)
        self.assertIn(f'DATA_PLANE_URL: "{BASE_ENV["DATA_PLANE_URL"]}"', control.stdout)
        self.assertIn('TCGP_SECURITY_INTERNAL_MTLS_ENABLED: "true"', control.stdout)
        self.assertIn("containerPort: 8443", control.stdout)
        self.assertIn("secretName: tcgp-control-plane-internal-mtls", control.stdout)

        data = self.run_script(
            [
                HELM, "template", "tcgp-data-plane", str(CHART),
                "-f", str(VALUES / "region-data-plane.yaml"),
                "-f", str(VALUES / "k3s-single-node-data-plane.yaml"),
                "--set", f"image.digest={DIGESTS['DATA_DIGEST']}",
                "--set", f"migrations.image.digest={DIGESTS['FLYWAY_DIGEST']}",
                "--set", f"env.REGION_ID={BASE_ENV['REGION_ID']}",
                "--set", f"config.DETECTION_TENANT_ID={BASE_ENV['TENANT_ID']}",
                "--set", "ingress.className=nginx",
                "--set", f"ingress.hosts[0].host={BASE_ENV['REGION_DATA_HOST']}",
                "--set", f"ingress.tls[0].hosts[0]={BASE_ENV['REGION_DATA_HOST']}",
                "--set", f"networkPolicy.additionalFrom[0].ipBlock.cidr={BASE_ENV['DEVICE_CIDR']}",
                "--set", "networkPolicy.additionalFrom[0].ports[0].protocol=TCP",
                "--set", "networkPolicy.additionalFrom[0].ports[0].port=6514",
            ]
        )
        self.assertEqual(data.returncode, 0, data.stderr)
        self.assertIn('INGEST_SYSLOG_TLS_ADDR: ":6514"', data.stdout)
        self.assertIn('INGEST_SYSLOG_UDP_ADDR: ""', data.stdout)
        self.assertIn('INGEST_SYSLOG_TCP_ADDR: ""', data.stdout)
        self.assertNotIn("containerPort: 5514", data.stdout)
        self.assertIn("containerPort: 6514", data.stdout)
        self.assertIn('secretName: tcgp-region-syslog-tls', data.stdout)
        self.assertIn('CONTROL_PLANE_API_KEY_FILE: "/etc/tcgp/internal-mtls/control_plane_api_key"', data.stdout)
        self.assertIn('AUTONOMY_CONTROL_PLANE_URL: "https://tcgp-control-plane:8443"', data.stdout)
        self.assertIn('AUDIT_ARCHIVE_CONTROL_PLANE_URL: "https://tcgp-control-plane:8443"', data.stdout)
        self.assertIn("secretName: tcgp-data-plane-internal-mtls", data.stdout)
        self.assertIn(f"cidr: {BASE_ENV['DEVICE_CIDR']}", data.stdout)
        self.assertNotIn("kind: HorizontalPodAutoscaler", data.stdout)
        self.assertNotIn("kind: PodDisruptionBudget", data.stdout)

    def test_center_and_region_split_preflight_and_install(self) -> None:
        center_preflight = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="0",
            ROLE="center",
            CENTER_ALLOWED_REGION_CIDR="10.20.0.0/24",
        )
        self.assertEqual(center_preflight.returncode, 0, center_preflight.stderr + center_preflight.stdout)
        self.assertIn("E 拆分中心内部 mTLS 以 hostPort 8443 透传暴露", center_preflight.stdout)
        self.assertIn("中心 NetworkPolicy 放行区域来源网段", center_preflight.stdout)
        self.assertNotIn("数据面 Kafka TLS/SASL 配置", center_preflight.stdout)

        region_preflight = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="0",
            ROLE="region",
            INTERNAL_CONTROL_PLANE_URL="https://control-plane-mtls.internal:8443",
        )
        self.assertEqual(region_preflight.returncode, 0, region_preflight.stderr + region_preflight.stdout)
        self.assertIn("数据面 Kafka TLS/SASL 配置", region_preflight.stdout)
        self.assertNotIn("控制面测试身份头关闭", region_preflight.stdout)

        missing_cidr = self.run_script(["bash", str(PREFLIGHT)], CHECK_CLUSTER="0", ROLE="center")
        self.assertNotEqual(missing_cidr.returncode, 0)
        self.assertIn("CENTER_ALLOWED_REGION_CIDR", missing_cidr.stderr)
        missing_internal = self.run_script(["bash", str(PREFLIGHT)], CHECK_CLUSTER="0", ROLE="region")
        self.assertNotEqual(missing_internal.returncode, 0)
        self.assertIn("INTERNAL_CONTROL_PLANE_URL", missing_internal.stderr)

        log = self.root / "helm-split.log"
        preflight = self.root / "preflight-ok.sh"
        preflight.write_text("#!/usr/bin/env bash\nexit 0\n", encoding="utf-8")
        preflight.chmod(preflight.stat().st_mode | stat.S_IXUSR)
        center_install = self.run_script(
            ["bash", str(INSTALL)],
            ROLE="center",
            CENTER_ALLOWED_REGION_CIDR="10.20.0.0/24",
            HELM_BIN=str(self.fake_helm),
            KUBECTL_BIN=str(self.fake_kubectl),
            PREFLIGHT_SCRIPT=str(preflight),
            FAKE_HELM_LOG=str(log),
            SKIP_SMOKE="1",
        )
        self.assertEqual(center_install.returncode, 0, center_install.stderr + center_install.stdout)
        center_log = log.read_text(encoding="utf-8")
        self.assertIn("upgrade --install tcgp-control-plane", center_log)
        self.assertIn("upgrade --install tcgp-frontend", center_log)
        self.assertNotIn("upgrade --install tcgp-data-plane", center_log)
        self.assertIn("internalMtls.hostPort=8443", center_log)
        self.assertIn("networkPolicy.additionalFrom[0].ipBlock.cidr=10.20.0.0/24", center_log)

        log.write_text("", encoding="utf-8")
        region_install = self.run_script(
            ["bash", str(INSTALL)],
            ROLE="region",
            INTERNAL_CONTROL_PLANE_URL="https://control-plane-mtls.internal:8443",
            HELM_BIN=str(self.fake_helm),
            KUBECTL_BIN=str(self.fake_kubectl),
            PREFLIGHT_SCRIPT=str(preflight),
            FAKE_HELM_LOG=str(log),
            SKIP_SMOKE="1",
        )
        self.assertEqual(region_install.returncode, 0, region_install.stderr + region_install.stdout)
        region_log = log.read_text(encoding="utf-8")
        self.assertIn("upgrade --install tcgp-data-plane", region_log)
        self.assertNotIn("upgrade --install tcgp-control-plane", region_log)
        self.assertIn("internalMtls.controlPlaneURL=https://control-plane-mtls.internal:8443", region_log)
        self.assertIn("config.KAFKA_SECURITY_PROTOCOL=SASL_SSL", region_log)

    def test_preflight_rejects_unsafe_parameters(self) -> None:
        result = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="0",
            DEVICE_CIDR="0.0.0.0/0",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("DEVICE_CIDR 禁止 0.0.0.0/0", result.stderr)

        result = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="0",
            DATA_PLANE_URL="http://region-data.internal.test",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("DATA_PLANE_URL 必须使用 HTTPS", result.stderr)


class K3sSingleClusterPreflightTest(K3sSingleTestBase):
    def test_cluster_preflight_with_fake_kubectl(self) -> None:
        result = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="1",
            KUBECTL_BIN=str(self.fake_kubectl),
        )
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        self.assertIn("PASS: K3s 单节点集群：恰好 1 个节点", result.stdout)
        self.assertIn("PASS: Secret tcgp-db-backup 键齐全", result.stdout)
        self.assertIn("PASS: Secret tcgp-region-syslog-tls 键齐全", result.stdout)
        self.assertIn("PASS: Secret tcgp-control-plane-internal-mtls 键齐全", result.stdout)
        self.assertIn("PASS: Secret tcgp-data-plane-internal-mtls 键齐全", result.stdout)
        self.assertIn("PASS: 生产规则 ConfigMap tcgp-region-rules 包含 *.json", result.stdout)

        center = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="1",
            ROLE="center",
            CENTER_ALLOWED_REGION_CIDR="10.20.0.0/24",
            KUBECTL_BIN=str(self.fake_kubectl),
        )
        self.assertEqual(center.returncode, 0, center.stderr + center.stdout)
        self.assertIn("PASS: Secret tcgp-control-plane-secrets 键齐全", center.stdout)
        self.assertIn("PASS: Secret tcgp-db-backup 键齐全", center.stdout)
        self.assertNotIn("PASS: Secret tcgp-data-plane-secrets 键齐全", center.stdout)

        region = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="1",
            ROLE="region",
            INTERNAL_CONTROL_PLANE_URL="https://control-plane-mtls.internal:8443",
            KUBECTL_BIN=str(self.fake_kubectl),
        )
        self.assertEqual(region.returncode, 0, region.stderr + region.stdout)
        self.assertIn("PASS: Secret tcgp-data-plane-secrets 键齐全", region.stdout)
        self.assertIn("PASS: 生产规则 ConfigMap tcgp-region-rules 包含 *.json", region.stdout)
        self.assertNotIn("PASS: Secret tcgp-control-plane-secrets 键齐全", region.stdout)

    def test_cluster_preflight_rejects_missing_secret_key_and_fake_kms_when_strict(self) -> None:
        result = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="1",
            KUBECTL_BIN=str(self.fake_kubectl),
            FAKE_MISSING_SECRET_KEY="syslog.key",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("缺少键：syslog.key", result.stderr)

        result = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="1",
            KUBECTL_BIN=str(self.fake_kubectl),
            FAKE_MISSING_INTERNAL_MTLS_KEY="control_plane_api_key",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("缺少键：control_plane_api_key", result.stderr)

        result = self.run_script(
            ["bash", str(PREFLIGHT)],
            CHECK_CLUSTER="1",
            KUBECTL_BIN=str(self.fake_kubectl),
            FAKE_DATA_PLANE_FAKE_KMS="1",
            REQUIRE_EXTERNAL_KMS="1",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("禁止 L3_FAKE_KMS_*", result.stderr)


class K3sSingleInstallScriptTest(K3sSingleTestBase):
    def test_install_invokes_helm_with_single_node_values_and_safety_flags(self) -> None:
        log = self.root / "helm.log"
        preflight = self.root / "preflight.sh"
        preflight.write_text("#!/usr/bin/env bash\nexit 0\n", encoding="utf-8")
        preflight.chmod(preflight.stat().st_mode | stat.S_IXUSR)
        result = self.run_script(
            ["bash", str(INSTALL)],
            HELM_BIN=str(self.fake_helm),
            KUBECTL_BIN=str(self.fake_kubectl),
            PREFLIGHT_SCRIPT=str(preflight),
            FAKE_HELM_LOG=str(log),
            SKIP_SMOKE="1",
        )
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        helmlog = log.read_text(encoding="utf-8")
        self.assertIn("upgrade --install tcgp-control-plane", helmlog)
        self.assertIn("upgrade --install tcgp-data-plane", helmlog)
        self.assertIn("upgrade --install tcgp-frontend", helmlog)
        self.assertIn("k3s-single-node-control-plane.yaml", helmlog)
        self.assertIn("k3s-single-node-data-plane.yaml", helmlog)
        self.assertIn("k3s-single-node-frontend.yaml", helmlog)
        self.assertIn("config.DATA_PLANE_URL=https://region-data.internal.test", helmlog)
        self.assertIn("env.REGION_ID=22222222-2222-4222-8222-222222222222", helmlog)
        self.assertIn("config.DETECTION_TENANT_ID=11111111-1111-4111-8111-111111111111", helmlog)
        self.assertIn("networkPolicy.additionalFrom[0].ipBlock.cidr=192.0.2.0/24", helmlog)
        self.assertIn("ingress.hosts[0].host=tcgp.internal.test", helmlog)
        self.assertIn("ingress.hosts[0].host=region-data.internal.test", helmlog)

    def test_install_stops_when_preflight_fails(self) -> None:
        log = self.root / "helm.log"
        preflight = self.root / "preflight-fail.sh"
        preflight.write_text("#!/usr/bin/env bash\necho 'FAIL preflight' >&2\nexit 1\n", encoding="utf-8")
        preflight.chmod(preflight.stat().st_mode | stat.S_IXUSR)
        result = self.run_script(
            ["bash", str(INSTALL)],
            HELM_BIN=str(self.fake_helm),
            KUBECTL_BIN=str(self.fake_kubectl),
            PREFLIGHT_SCRIPT=str(preflight),
            FAKE_HELM_LOG=str(log),
            SKIP_SMOKE="1",
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertFalse(log.exists())


class K3sSingleBackupRestoreTest(K3sSingleTestBase):
    def test_backup_and_restore_with_fake_kubectl(self) -> None:
        klog = self.root / "kubectl.log"
        backup_dir = self.root / "backups"
        base_env = {
            "KUBECTL_BIN": str(self.fake_kubectl),
            "FAKE_KUBECTL_LOG": str(klog),
            "BACKUP_DIR": str(backup_dir),
            "BACKUP_PG_IMAGE": "postgres:16-alpine@sha256:" + "e" * 64,
        }
        result = self.run_script(["bash", str(BACKUP)], **base_env)
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        run_dirs = sorted(path for path in backup_dir.iterdir() if path.is_dir())
        self.assertEqual(len(run_dirs), 1)
        run_dir = run_dirs[0]
        self.assertTrue((run_dir / "tcgp_control.dump").is_file())
        self.assertTrue((run_dir / "tcgp_data.dump").is_file())
        self.assertTrue((run_dir / "checksums.sha256").is_file())
        manifest = (run_dir / "manifest.txt").read_text(encoding="utf-8")
        self.assertIn("source=k3s-single-node", manifest)
        self.assertIn("secrets_included=false", manifest)
        logged = klog.read_text(encoding="utf-8")
        self.assertGreaterEqual(logged.count("pg_dump"), 2)

        restore_env = dict(base_env)
        restore_env["CONFIRM_RESTORE"] = "0"
        result = self.run_script(["bash", str(RESTORE), str(run_dir)], **restore_env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("CONFIRM_RESTORE=1", result.stderr)

        missing_env = dict(base_env)
        missing_env["FAKE_MISSING_BACKUP_KEY"] = "BACKUP_PGPASSWORD"
        result = self.run_script(["bash", str(BACKUP)], **missing_env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("缺少键：BACKUP_PGPASSWORD", result.stderr)

        klog.write_text("", encoding="utf-8")
        restore_env["CONFIRM_RESTORE"] = "1"
        restore_env["RESTORE_START_APPS"] = "0"
        result = self.run_script(["bash", str(RESTORE), str(run_dir)], **restore_env)
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        logged = klog.read_text(encoding="utf-8")
        self.assertIn("scale deployment tcgp-control-plane --replicas=0", logged)
        self.assertEqual(logged.count("pg_restore"), 2)
        self.assertIn("--dbname", logged)

        (run_dir / "tcgp_control.dump").write_text("corrupt", encoding="utf-8")
        result = self.run_script(["bash", str(RESTORE), str(run_dir)], **restore_env)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("校验失败", result.stderr)

    def test_shell_syntax(self) -> None:
        for script in (PREFLIGHT, INSTALL, BACKUP, RESTORE):
            result = self.run_script(["bash", "-n", str(script)])
            self.assertEqual(result.returncode, 0, f"{script}: {result.stderr}")


if __name__ == "__main__":
    unittest.main()
