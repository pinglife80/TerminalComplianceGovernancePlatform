#!/usr/bin/env python3
"""统一验证脚本 verify-deployment.sh 回归测试：状态语义、报告 schema、脱敏、退出码与文档参数同步。"""

from __future__ import annotations

import json
import os
from pathlib import Path
import subprocess
import sys
import unittest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(Path(__file__).resolve().parent))

from test_tcgp_deploy import Base  # noqa: E402

VERIFY = ROOT / "scripts/release/verify-deployment.sh"


class VerifyDeploymentTest(Base):
    def configure_d(self, profile: Path, render_dir: Path, report: Path) -> None:
        result = self.deploy(
            [
                "--topology",
                "D",
                "--profile",
                str(profile),
                "--stage",
                "configure",
                "--report-dir",
                str(report),
                "--render-dir",
                str(render_dir),
            ]
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def run_verify(self, args: list[str], **env_values: str) -> subprocess.CompletedProcess[str]:
        return self.run_cmd(["bash", str(VERIFY)] + args, **env_values)

    def test_d_verify_report_schema_manual_gates_and_auth_token_redaction(self) -> None:
        self.write_secret_files()
        profile = self.d_profile()
        render_dir = self.root / "render-verify"
        self.configure_d(profile, render_dir, self.root / "cfg-report")
        report_dir = self.root / "verify-report"
        result = self.run_verify(
            [
                "--topology",
                "D",
                "--profile",
                str(profile),
                "--report-dir",
                str(report_dir),
                "--render-dir",
                str(render_dir),
            ]
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        payload = json.loads((report_dir / "verify-report.json").read_text(encoding="utf-8"))
        for key in (
            "schemaVersion",
            "generatedAt",
            "topology",
            "role",
            "mode",
            "profileHash",
            "release",
            "summary",
            "checks",
            "manualGates",
            "boundary",
        ):
            self.assertIn(key, payload)
        self.assertEqual(payload["summary"]["fail"], 0)
        checks = {c["id"]: c for c in payload["checks"]}
        self.assertEqual(checks["verify.audit"]["status"], "MANUAL")
        self.assertEqual(checks["verify.rules_diff"]["status"], "MANUAL")
        self.assertIn("manualGates", payload)
        self.assertIn("不等同于目标环境最终验收", payload["boundary"])
        self.assertTrue((report_dir / "access.txt").is_file())
        combined = result.stdout + result.stderr + (report_dir / "verify-report.json").read_text(encoding="utf-8")
        for fake_secret in self.fake_secret_values:
            self.assertNotIn(fake_secret, combined)

        # 提供只读凭证后认证接口检查转为 PASS，但 token 不得泄露到输出/报告/命令参数
        token = "bearer-super-secret-token-value-123456"
        token_file = self.root / "verify-token"
        token_file.write_text(token, encoding="utf-8")
        token_file.chmod(0o600)
        profile_auth = self.d_profile({"VERIFY_BEARER_TOKEN_FILE": str(token_file)})
        report_auth = self.root / "verify-report-auth"
        result_auth = self.run_verify(
            [
                "--topology",
                "D",
                "--profile",
                str(profile_auth),
                "--report-dir",
                str(report_auth),
                "--render-dir",
                str(render_dir),
            ]
        )
        self.assertEqual(result_auth.returncode, 0, result_auth.stdout + result_auth.stderr)
        payload_auth = json.loads((report_auth / "verify-report.json").read_text(encoding="utf-8"))
        checks_auth = {c["id"]: c for c in payload_auth["checks"]}
        self.assertEqual(checks_auth["verify.audit"]["status"], "PASS")
        self.assertEqual(checks_auth["verify.rules_diff"]["status"], "PASS")
        combined_auth = (
            result_auth.stdout
            + result_auth.stderr
            + (report_auth / "verify-report.json").read_text(encoding="utf-8")
            + (report_auth / "access.txt").read_text(encoding="utf-8")
        )
        self.assertNotIn(token, combined_auth)
        curl_log = self.root / "curl.log"
        if curl_log.exists():
            self.assertNotIn(token, curl_log.read_text(encoding="utf-8"))

    def test_k8s_verify_tls_unreachable_is_skip_and_bad_status_is_fail(self) -> None:
        self.write_secret_files()
        profile = self.e_profile()
        report_skip = self.root / "verify-skip"
        result = self.run_verify(
            [
                "--topology",
                "E",
                "--profile",
                str(profile),
                "--report-dir",
                str(report_skip),
                "--render-dir",
                str(self.root / "render-e"),
            ],
            FAKE_CURL_EXIT="7",
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        payload = json.loads((report_skip / "verify-report.json").read_text(encoding="utf-8"))
        checks = {c["id"]: c for c in payload["checks"]}
        self.assertEqual(checks["tls.https"]["status"], "SKIP")
        self.assertNotEqual(checks["tls.https"]["status"], "PASS")
        self.assertTrue(any(g["id"] == "manual.tls.https" for g in payload["manualGates"]))

        report_fail = self.root / "verify-fail"
        result_fail = self.run_verify(
            [
                "--topology",
                "E",
                "--profile",
                str(profile),
                "--report-dir",
                str(report_fail),
                "--render-dir",
                str(self.root / "render-e2"),
            ],
            FAKE_CURL_STATUS="500",
        )
        self.assertEqual(result_fail.returncode, 1, result_fail.stdout + result_fail.stderr)
        payload_fail = json.loads((report_fail / "verify-report.json").read_text(encoding="utf-8"))
        checks_fail = {c["id"]: c for c in payload_fail["checks"]}
        self.assertEqual(checks_fail["tls.https"]["status"], "FAIL")
        self.assertGreater(payload_fail["summary"]["fail"], 0)

    def test_verify_fails_on_missing_secret_key_and_job(self) -> None:
        self.write_secret_files()
        profile = self.e_profile()
        report = self.root / "verify-missing-secret"
        result = self.run_verify(
            [
                "--topology",
                "E",
                "--profile",
                str(profile),
                "--report-dir",
                str(report),
                "--render-dir",
                str(self.root / "render-e3"),
            ],
            FAKE_KUBECTL_MISSING_KEY="FLYWAY_USER",
        )
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        payload = json.loads((report / "verify-report.json").read_text(encoding="utf-8"))
        checks = {c["id"]: c for c in payload["checks"]}
        self.assertEqual(checks["security.secrets.all.control-plane-migrations"]["status"], "FAIL")

        report_job = self.root / "verify-job"
        result_job = self.run_verify(
            [
                "--topology",
                "E",
                "--profile",
                str(profile),
                "--report-dir",
                str(report_job),
                "--render-dir",
                str(self.root / "render-e4"),
            ],
            FAKE_KUBECTL_FAIL="job",
        )
        self.assertEqual(result_job.returncode, 1, result_job.stdout + result_job.stderr)
        payload_job = json.loads((report_job / "verify-report.json").read_text(encoding="utf-8"))
        reject_checks = [c for c in payload_job["checks"] if c["id"].startswith("deploy.migrations") and c["status"] == "FAIL"]
        self.assertTrue(reject_checks)

    def test_access_only_no_commands_no_report(self) -> None:
        self.write_secret_files()
        profile = self.d_profile()
        report = self.root / "access-only"
        docker_log = self.root / "access-docker.log"
        curl_log = self.root / "access-curl.log"
        result = self.run_verify(
            ["--topology", "D", "--profile", str(profile), "--report-dir", str(report), "--access-only"],
            FAKE_DOCKER_LOG=str(docker_log),
            FAKE_CURL_LOG=str(curl_log),
        )
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertFalse(docker_log.exists())
        self.assertFalse(curl_log.exists())
        self.assertFalse((report / "verify-report.json").exists())
        self.assertTrue((report / "access.txt").is_file())
        self.assertIn("门户", result.stdout)
        self.assertIn("边界声明", result.stdout)
        self.assertIn("manual.backup_restore", result.stdout)

    def test_verify_cli_errors_exit_2(self) -> None:
        result = self.run_verify(["--topology", "D", "--profile", str(self.root / "missing.env")])
        self.assertEqual(result.returncode, 2)
        self.assertIn("缺少 profile 文件", result.stderr)

    def test_profiles_examples_metadata_and_format(self) -> None:
        sys.path.insert(0, str(ROOT / "scripts/release"))
        from tcgp_deploy_lib import default_mode, load_metadata, parse_profile, resolve_profile_values

        meta = load_metadata()
        profile_cases = [
            ("D", "all", "D.env.example"),
            ("D", "center", "D-CENTER.env.example"),
            ("D", "region", "D-REGION.env.example"),
            ("E", "all", "E.env.example"),
            ("E", "center", "E-CENTER.env.example"),
            ("E", "region", "E-REGION.env.example"),
            ("C", "center", "K8S-CENTER.env.example"),
            ("C", "region", "K8S-REGION.env.example"),
        ]
        for topology, role, filename in profile_cases:
            with self.subTest(profile=filename):
                data = parse_profile(ROOT / "deploy/profiles" / filename)
                _, errors = resolve_profile_values(meta, data, topology, role, default_mode(meta, topology))
                self.assertEqual(errors, [], f"{filename}: {errors}")
                self.assertNotIn("tcgp_ak_", (ROOT / "deploy/profiles" / filename).read_text(encoding="utf-8"))

        # Runbook 参数同步门禁：必填参数必须在 Runbook 中出现
        runbook = (ROOT / "docs/runbook.md").read_text(encoding="utf-8")
        missing = [spec["param"] for spec in meta["params"] if spec.get("required") and spec["param"] not in runbook]
        self.assertEqual(missing, [], f"Runbook 缺少参数说明：{missing}")


if __name__ == "__main__":
    unittest.main()
