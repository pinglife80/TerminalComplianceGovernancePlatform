#!/usr/bin/env python3
"""G-09 行为基线部署编排、离线训练脚本与算法服务启动回归测试（FR-AI-01/02/03）。"""

from __future__ import annotations

import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import unittest
import urllib.error
import urllib.request

import yaml


ROOT = Path(__file__).resolve().parents[2]
DEV_COMPOSE = ROOT / "deploy/compose/docker-compose.dev.yml"
TRAIN_WRAPPER = ROOT / "scripts/algorithm/train-behavior-baseline.sh"
EXAMPLE_CONFIG = ROOT / "algorithm/examples/behavior-training.json"
ALGORITHM_DIR = ROOT / "algorithm"
SIGNING_KEY = "test-signing-key"


def free_port() -> int:
    with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
        sock.bind(("127.0.0.1", 0))
        return int(sock.getsockname()[1])


def http_json(url: str, payload: dict | None = None, timeout: float = 3.0) -> tuple[int, dict]:
    data = None
    headers = {}
    if payload is not None:
        data = json.dumps(payload).encode("utf-8")
        headers["Content-Type"] = "application/json"
    request = urllib.request.Request(url, data=data, headers=headers)
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, json.loads(response.read())
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read())


class AlgorithmDeployTest(unittest.TestCase):
    def test_dev_compose_wires_algorithm_service_training_and_behavior_url(self) -> None:
        compose = yaml.safe_load(DEV_COMPOSE.read_text(encoding="utf-8"))
        services = compose["services"]
        self.assertIn("algorithm", services)
        self.assertIn("algorithm-train", services)
        self.assertIn("algorithm-registry", compose.get("volumes", {}))

        algorithm = services["algorithm"]
        self.assertEqual(algorithm["build"]["context"], "../../algorithm")
        env = algorithm["environment"]
        self.assertEqual(env["PORT"], "8082")
        self.assertEqual(env["BEHAVIOR_REGISTRY_DIR"], "/var/lib/tcgp/algorithm/registry")
        self.assertEqual(env["BEHAVIOR_MODEL_NAME"], "behavior-baseline")
        self.assertEqual(env["BEHAVIOR_TIMEOUT_MS"], "100")
        self.assertTrue(env["BEHAVIOR_SIGNING_KEY"])
        self.assertIn("algorithm-registry:/var/lib/tcgp/algorithm", algorithm["volumes"])
        healthcheck = " ".join(algorithm["healthcheck"]["test"])
        self.assertIn("/api/v1/health", healthcheck)
        self.assertEqual(algorithm["ports"], ["127.0.0.1:18082:8082"])

        training = services["algorithm-train"]
        command = training["command"]
        self.assertIn("tcgp_algorithm.trainer", command)
        self.assertIn("--skip-existing", command)
        self.assertIn("--publish", command)
        self.assertIn(
            "../../algorithm/examples/behavior-training.json:"
            "/etc/tcgp/training/behavior-training.json:ro",
            training["volumes"],
        )
        self.assertEqual(training["restart"], "no")

        data_plane = services["data-plane"]
        data_env = data_plane["environment"]
        self.assertEqual(data_env["BEHAVIOR_BASELINE_URL"], "http://algorithm:8082")
        self.assertEqual(data_env["BEHAVIOR_MODEL_NAME"], "behavior-baseline")
        self.assertEqual(data_env["BEHAVIOR_TIMEOUT"], "100ms")
        self.assertNotEqual(
            str(data_env.get("AUTO_BLOCK_BEHAVIOR_ANOMALY", "false")).lower(), "true"
        )
        depends = data_plane["depends_on"]
        self.assertEqual(depends["algorithm"]["condition"], "service_healthy")
        self.assertEqual(depends["algorithm-train"]["condition"], "service_completed_successfully")

    def test_example_training_config_is_desensitized_and_runnable(self) -> None:
        config = json.loads(EXAMPLE_CONFIG.read_text(encoding="utf-8"))
        self.assertEqual(config["modelName"], "behavior-baseline")
        self.assertGreaterEqual(len(config["samples"]), 8)
        self.assertTrue(any(item.get("label") for item in config["samples"]))
        self.assertTrue(any(not item.get("label") for item in config["samples"]))
        for sample in config["samples"]:
            self.assertIsInstance(sample["events"], list)
            self.assertTrue(sample["events"])
            for event in sample["events"]:
                self.assertIn("timestamp", event)
                self.assertNotIn("ip", event)
                self.assertNotIn("mac", event)
                self.assertNotIn("username", event)
        self.assertEqual(config.get("modelCard", {}).get("default_action"), "ALERT_ONLY")

    def test_training_wrapper_registers_publishes_signs_and_service_scores(self) -> None:
        """G-09/FR-AI-01~03：离线训练注册/重复幂等/签名校验 + 算法服务启动评分仅告警。"""
        syntax = subprocess.run(
            ["bash", "-n", str(TRAIN_WRAPPER)],
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertEqual(syntax.returncode, 0, syntax.stderr)

        with tempfile.TemporaryDirectory() as tmp:
            registry_dir = Path(tmp) / "registry"
            env = os.environ.copy()
            env.update(
                {
                    "BEHAVIOR_REGISTRY_DIR": str(registry_dir),
                    "BEHAVIOR_SIGNING_KEY": SIGNING_KEY,
                }
            )
            command = [
                "bash",
                str(TRAIN_WRAPPER),
                "--input",
                str(EXAMPLE_CONFIG),
                "--skip-existing",
                "--publish",
            ]
            first = subprocess.run(
                command, cwd=ROOT, env=env, text=True, capture_output=True, check=False
            )
            self.assertEqual(first.returncode, 0, first.stderr + first.stdout)
            payload = json.loads(first.stdout.strip().splitlines()[-1])
            self.assertEqual(payload["version"], 1)
            self.assertTrue(payload["signature"].startswith("hmac-sha256:"))
            self.assertTrue(payload["metrics"])
            self.assertTrue(payload["published"])
            self.assertEqual(payload["routing"]["productionVersion"], 1)

            # 重复执行幂等跳过且仍可校验签名。
            second = subprocess.run(
                command, cwd=ROOT, env=env, text=True, capture_output=True, check=False
            )
            self.assertEqual(second.returncode, 0, second.stderr + second.stdout)
            repeated = json.loads(second.stdout.strip().splitlines()[-1])
            self.assertEqual(repeated["version"], 1)
            self.assertTrue(repeated["skipped"])

            # 签名校验：正确密钥可加载，错误密钥 fail-closed。
            verify_script = """
import sys
from tcgp_algorithm.registry import ModelRegistry, RegistryError
registry = ModelRegistry(sys.argv[1])
loaded = registry.load_model("behavior-baseline", 1, signing_key=sys.argv[2])
assert loaded.model_version == 1
try:
    registry.load_model("behavior-baseline", 1, signing_key="wrong-key")
except RegistryError:
    pass
else:
    raise SystemExit("expected signature failure")
"""
            verify_env = dict(env)
            verify_env["PYTHONPATH"] = str(ALGORITHM_DIR / "src")
            verified = subprocess.run(
                [sys.executable, "-c", verify_script, str(registry_dir), SIGNING_KEY],
                env=verify_env,
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(verified.returncode, 0, verified.stderr)

            # 缺少签名密钥必须失败退出。
            missing_env = os.environ.copy()
            missing_env.pop("BEHAVIOR_SIGNING_KEY", None)
            missing_env.pop("BEHAVIOR_SIGNING_KEY_FILE", None)
            missing_env["BEHAVIOR_REGISTRY_DIR"] = str(registry_dir)
            missing = subprocess.run(
                ["bash", str(TRAIN_WRAPPER), "--input", str(EXAMPLE_CONFIG)],
                cwd=ROOT,
                env=missing_env,
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertNotEqual(missing.returncode, 0)
            self.assertIn("BEHAVIOR_SIGNING_KEY", missing.stderr)

            # 启动在线服务并验证健康检查与 ALERT_ONLY 评分。
            port = free_port()
            service_env = os.environ.copy()
            service_env.update(
                {
                    "PORT": str(port),
                    "PYTHONPATH": str(ALGORITHM_DIR / "src"),
                    "BEHAVIOR_REGISTRY_DIR": str(registry_dir),
                    "BEHAVIOR_MODEL_NAME": "behavior-baseline",
                    "BEHAVIOR_SIGNING_KEY": SIGNING_KEY,
                    "BEHAVIOR_TIMEOUT_MS": "100",
                    "PYTHONDONTWRITEBYTECODE": "1",
                }
            )
            process = subprocess.Popen(
                [sys.executable, "-m", "tcgp_algorithm.service"],
                cwd=ALGORITHM_DIR,
                env=service_env,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                text=True,
            )
            try:
                health = None
                deadline = time.monotonic() + 8
                while time.monotonic() < deadline:
                    if process.poll() is not None:
                        self.fail(f"algorithm 服务提前退出：{process.stderr.read()}")
                    try:
                        status, body = http_json(f"http://127.0.0.1:{port}/api/v1/health")
                        if status == 200:
                            health = body
                            break
                    except OSError:
                        time.sleep(0.1)
                self.assertEqual(health, {"status": "UP", "service": "algorithm"})

                config = json.loads(EXAMPLE_CONFIG.read_text(encoding="utf-8"))
                sample_events = config["samples"][0]["events"]
                status, scored = http_json(
                    f"http://127.0.0.1:{port}/api/v1/behavior/score",
                    {
                        "deviceGroup": config["groupKey"],
                        "deviceIdHash": "c" * 64,
                        "events": sample_events,
                    },
                )
                self.assertEqual(status, 200)
                self.assertTrue(scored["available"])
                self.assertEqual(scored["action"], "ALERT_ONLY")
                self.assertEqual(scored["modelVersion"], 1)
                self.assertNotIn("events", scored)
            finally:
                process.terminate()
                try:
                    process.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    process.kill()
                    process.wait(timeout=5)
                for stream in (process.stdout, process.stderr):
                    if stream is not None:
                        stream.close()


if __name__ == "__main__":
    unittest.main(verbosity=2)
