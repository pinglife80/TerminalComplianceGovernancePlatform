#!/usr/bin/env python3
"""M4-01 容量模型与可配置合成负载校验（NFR-PERF-01~05、系统设计 §10）。"""

from __future__ import annotations

import copy
import io
import json
import subprocess
import sys
import tempfile
import unittest
from contextlib import redirect_stderr
from pathlib import Path

RELEASE_DIR = Path(__file__).resolve().parent
ROOT = RELEASE_DIR.parents[1]
sys.path.insert(0, str(RELEASE_DIR))

import capacity_model  # noqa: E402


class CapacityModelTest(unittest.TestCase):
    def setUp(self) -> None:
        self.config = capacity_model.load_config()
        self.result = capacity_model.compute_model(self.config)

    def test_default_throughput_partition_and_storage_formulas(self) -> None:
        workload = self.result["workload"]
        self.assertAlmostEqual(workload["epsAvg"], 100000 * 0.6 * 2000 / 3600, places=2)
        self.assertAlmostEqual(workload["epsPeakDesign"], workload["epsAvg"] * 3, places=2)
        self.assertAlmostEqual(workload["writeMbAtTarget"], 50000 / 1024, places=2)
        self.assertAlmostEqual(workload["writeMbAtDesignPeak"], 100000 / 1024, places=2)
        self.assertAlmostEqual(workload["dailyRawGib"], 2746.582, places=1)
        self.assertAlmostEqual(workload["dailyCompressedGib"], 549.316, places=1)
        self.assertAlmostEqual(workload["eventsPerDay"], 2_880_000_000, places=0)

        partitions = self.result["partitions"]
        self.assertEqual(partitions["baseSizing"]["byWriteBandwidth"], 10)
        self.assertEqual(partitions["baseSizing"]["byConsumeParallelism"], 50)
        self.assertEqual(partitions["baseSizing"]["partitions"], 64)
        self.assertEqual(partitions["withReserveSizing"]["byWriteBandwidth"], 12)
        self.assertEqual(partitions["withReserveSizing"]["byConsumeParallelism"], 60)
        self.assertEqual(partitions["withReserveSizing"]["partitions"], 64)
        self.assertEqual(partitions["targetPeakSizing"]["partitions"], 64)
        self.assertEqual(partitions["partitionCount"], 64)
        self.assertEqual(partitions["expandTargetPartitions"], 128)
        self.assertAlmostEqual(partitions["capacityPeakEps"], 128000.0, places=1)
        self.assertAlmostEqual(partitions["expandCapacityPeakEps"], 256000.0, places=1)
        self.assertAlmostEqual(partitions["headroomRatio"], 0.28, places=3)

        storage = self.result["storage"]
        self.assertAlmostEqual(storage["kafkaStorageBaseGib"], 549.316 * 9, places=1)
        self.assertAlmostEqual(storage["kafkaStorageRequiredGib"], 5932.617, places=1)
        self.assertAlmostEqual(storage["kafkaStorageProvisionedGib"], 3072.0, places=1)
        self.assertAlmostEqual(storage["objectStorageBaseGib"], 16479.492, places=1)
        self.assertAlmostEqual(storage["objectStorageRequiredGib"], 19775.391, places=1)
        self.assertAlmostEqual(storage["pgDailyGib"], 5493.164, places=1)
        self.assertAlmostEqual(storage["pgRequiredGib"], 6591.797, places=1)
        self.assertAlmostEqual(storage["pgProvisionedGib"], 500.0, places=1)
        self.assertAlmostEqual(storage["pgMaxRetentionHoursWithProvisioned"], 1.82, places=2)

    def test_pipeline_resource_headroom_and_connection_pool(self) -> None:
        pipeline = self.result["pipeline"]
        self.assertEqual(pipeline["provisionedCores"], 46.0)
        self.assertEqual(
            [group["id"] for group in pipeline["groups"]],
            ["ingest", "normalization-detection", "enforcement"],
        )
        target = pipeline["targetPeak"]
        self.assertAlmostEqual(target["requiredCores"], 25.0, places=2)
        self.assertAlmostEqual(target["requiredCoresWithReserve"], 30.0, places=2)
        self.assertAlmostEqual(target["utilization"], 25 / 46, places=3)
        self.assertGreater(target["headroomRatio"], 0.2)
        self.assertEqual(target["requiredDetectionReplicas"], 4)
        design = pipeline["designPeak"]
        self.assertAlmostEqual(design["requiredCores"], 50.0, places=2)
        self.assertAlmostEqual(design["requiredCoresWithReserve"], 60.0, places=2)
        self.assertLess(design["headroomRatio"], 0.0)
        self.assertEqual(design["requiredDetectionReplicas"], 12)

        pool = self.result["connectionPool"]
        self.assertEqual(pool["totalReplicas"], 18)
        self.assertEqual(pool["rawRequiredConnections"], 380)
        self.assertEqual(pool["recommendedMaxConnections"], 475)
        self.assertEqual(pool["provisionedMaxConnections"], 100)
        self.assertAlmostEqual(pool["connectionMemoryGib"], 380 * 10 / 1024, places=3)

    def test_bottleneck_localization_and_handoff(self) -> None:
        checks = {item["id"]: item for item in self.result["checks"]}
        self.assertEqual(checks["kafka-partitions"]["status"], "PASS")
        self.assertEqual(checks["pipeline-cpu-target"]["status"], "PASS")
        self.assertEqual(checks["pipeline-cpu-design-peak"]["status"], "BOTTLENECK")
        self.assertEqual(checks["kafka-storage"]["status"], "BOTTLENECK")
        self.assertEqual(checks["postgres-hot-storage"]["status"], "BOTTLENECK")
        self.assertEqual(checks["postgres-connections"]["status"], "BOTTLENECK")
        self.assertEqual(checks["object-storage-plan"]["status"], "PLAN")
        bottleneck_ids = {item["id"] for item in self.result["bottlenecks"]}
        self.assertEqual(
            bottleneck_ids,
            {
                "kafka-storage",
                "postgres-hot-storage",
                "postgres-connections",
                "pipeline-cpu-design-peak",
            },
        )
        for item in self.result["checks"]:
            self.assertTrue(item["mitigation"].strip(), f"{item['id']} 缺少缓解措施")
            self.assertEqual(item["handoff"], "M6-05")

    def test_sensitivity_covers_target_and_design_peaks(self) -> None:
        rows = self.result["sensitivity"]
        self.assertEqual(len(rows), 6)
        self.assertEqual({row["peakEps"] for row in rows}, {50000.0, 100000.0})
        self.assertEqual({row["eventSizeKb"] for row in rows}, {0.5, 1.0, 2.0})
        by_key = {(row["peakEps"], row["eventSizeKb"]): row for row in rows}
        self.assertLess(
            by_key[(50000.0, 0.5)]["kafkaStorageGib"], by_key[(50000.0, 2.0)]["kafkaStorageGib"]
        )
        self.assertLess(
            by_key[(50000.0, 1.0)]["writeMbPerSec"], by_key[(100000.0, 1.0)]["writeMbPerSec"]
        )
        self.assertGreater(by_key[(100000.0, 1.0)]["pipelineUtilization"], 1.0)

    def test_override_parameters_recompute_dependent_checks(self) -> None:
        small = capacity_model.compute_model(
            self.config,
            terminals_per_region=20000,
            peak_eps_target=10000,
            reserve_ratio=0.1,
        )
        self.assertEqual(small["target"]["terminalsPerRegion"], 20000)
        self.assertEqual(small["target"]["peakEpsTarget"], 10000.0)
        self.assertAlmostEqual(small["target"]["reserveRatio"], 0.1, places=4)
        self.assertAlmostEqual(small["workload"]["epsAvg"], 6666.667, places=2)
        self.assertAlmostEqual(small["workload"]["epsPeakDesign"], 20000.0, places=2)
        self.assertAlmostEqual(
            small["storage"]["kafkaStorageRequiredGib"],
            self.result["storage"]["dailyCompressedGib"] / 5 * 3 * 3 * 1.1,
            places=1,
        )
        checks = {item["id"]: item for item in small["checks"]}
        self.assertEqual(checks["kafka-storage"]["status"], "PASS")
        self.assertEqual(checks["postgres-hot-storage"]["status"], "BOTTLENECK")
        self.assertEqual(checks["pipeline-cpu-design-peak"]["status"], "PASS")
        self.assertEqual(checks["postgres-connections"]["status"], "BOTTLENECK")
        self.assertAlmostEqual(small["pipeline"]["targetPeak"]["requiredCores"], 5.0, places=2)
        self.assertAlmostEqual(small["pipeline"]["targetPeak"]["requiredCoresWithReserve"], 5.5, places=2)

    def test_invalid_configuration_and_overrides_are_rejected(self) -> None:
        def mutated(mutator):
            config = copy.deepcopy(self.config)
            mutator(config)
            return config

        cases = [
            ("缺少字段", lambda cfg: cfg.pop("storage")),
            ("零终端", lambda cfg: cfg["target"].__setitem__("terminalsPerRegion", 0)),
            ("负峰值", lambda cfg: cfg["target"].__setitem__("peakEpsTarget", -1)),
            ("在线率越界", lambda cfg: cfg["target"].__setitem__("onlineRate", 1.5)),
            ("峰值倍数小于 1", lambda cfg: cfg["target"].__setitem__("peakMultiplier", 0.5)),
            ("压缩比小于 1", lambda cfg: cfg["target"].__setitem__("compressionRatio", 0.5)),
            ("预留比例越界", lambda cfg: cfg["target"].__setitem__("reserveRatio", 1.0)),
            ("非法延迟门槛", lambda cfg: cfg["target"].__setitem__("latencyP95Ms", -1)),
            ("最小分区非法", lambda cfg: cfg["partitions"].__setitem__("minPartitions", 0)),
            (
                "扩容分区小于最小分区",
                lambda cfg: cfg["partitions"].__setitem__("expandTargetPartitions", 32),
            ),
            (
                "写带宽非正",
                lambda cfg: cfg["partitions"].__setitem__("writeBandwidthMbPerSec", 0),
            ),
            (
                "消费能力非正",
                lambda cfg: cfg["partitions"].__setitem__("consumeEpsPerPartition", -1),
            ),
            ("Kafka 副本零", lambda cfg: cfg["partitions"].__setitem__("replicationFactor", 0)),
            ("事件字节非正", lambda cfg: cfg["storage"].__setitem__("pgBytesPerEvent", 0)),
            ("流水线吞吐非正", lambda cfg: cfg["pipeline"].__setitem__("epsPerVcpu", 0)),
            ("流水线分组为空", lambda cfg: cfg["pipeline"].__setitem__("groups", [])),
            (
                "流水线分组重复 id",
                lambda cfg: cfg["pipeline"]["groups"].append(copy.deepcopy(cfg["pipeline"]["groups"][0])),
            ),
            (
                "流水线分组缺少名称",
                lambda cfg: cfg["pipeline"]["groups"][0].pop("name"),
            ),
            (
                "流水线副本非法",
                lambda cfg: cfg["pipeline"]["groups"][0].__setitem__("replicas", 0),
            ),
            (
                "连接池利用率越界",
                lambda cfg: cfg["connectionPool"].__setitem__("maxUtilization", 1.2),
            ),
            (
                "连接池副本为负",
                lambda cfg: cfg["connectionPool"]["replicas"].__setitem__("ingest", -1),
            ),
            (
                "连接池运维预留为负",
                lambda cfg: cfg["connectionPool"].__setitem__("opsReserveConnections", -1),
            ),
        ]
        for name, mutator in cases:
            with self.subTest(name=name):
                with self.assertRaises(capacity_model.CapacityModelError):
                    capacity_model.compute_model(mutated(mutator))

        for overrides in (
            {"terminals_per_region": 0},
            {"peak_eps_target": 0},
            {"reserve_ratio": 1.2},
        ):
            with self.subTest(overrides=overrides):
                with self.assertRaises(capacity_model.CapacityModelError):
                    capacity_model.compute_model(self.config, **overrides)

    def test_markdown_report_contains_model_bottlenecks_and_boundary(self) -> None:
        markdown = capacity_model.render_markdown(self.result)
        for heading in (
            "## 1. 模型假设与公式",
            "## 2. 吞吐与分区",
            "## 3. 存储",
            "## 4. 连接池",
            "## 5. 数据面流水线资源余量",
            "## 6. 瓶颈定位与灵敏度",
            "## 7. 开发态合成负载验证",
            "## 9. 边界与 M6-05 移交",
        ):
            self.assertIn(heading, markdown)
        self.assertIn("64", markdown)
        self.assertIn("50,000", markdown)
        self.assertIn("kafka-storage", markdown)
        self.assertIn("postgres-connections", markdown)
        self.assertIn("pipeline-cpu-design-peak", markdown)
        self.assertIn("M6-05", markdown)
        self.assertIn("perf-m4-baseline.md", markdown)

    def test_committed_capacity_doc_matches_render_output(self) -> None:
        doc = ROOT / "docs" / "capacity-model-m4.md"
        self.assertTrue(doc.is_file(), "缺少 docs/capacity-model-m4.md")
        self.assertEqual(
            doc.read_text(encoding="utf-8"),
            capacity_model.render_markdown(self.result),
            "docs/capacity-model-m4.md 与默认模型输出不一致，请用 "
            "python3 scripts/release/capacity_model.py --format markdown --output docs/capacity-model-m4.md 重新生成",
        )

    def test_cli_overrides_formats_and_errors(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            json_path = Path(tmp) / "capacity.json"
            markdown_path = Path(tmp) / "capacity.md"
            code = capacity_model.main(
                [
                    "--terminals-per-region",
                    "100000",
                    "--peak-eps",
                    "50000",
                    "--reserve-ratio",
                    "0.2",
                    "--format",
                    "json",
                    "--output",
                    str(json_path),
                ]
            )
            self.assertEqual(code, 0)
            payload = json.loads(json_path.read_text(encoding="utf-8"))
            self.assertEqual(payload["target"]["peakEpsTarget"], 50000.0)
            self.assertEqual(payload["partitions"]["partitionCount"], 64)
            self.assertEqual(
                {item["id"] for item in payload["bottlenecks"]},
                {
                    "kafka-storage",
                    "postgres-hot-storage",
                    "postgres-connections",
                    "pipeline-cpu-design-peak",
                },
            )

            code = capacity_model.main(["--format", "markdown", "--output", str(markdown_path)])
            self.assertEqual(code, 0)
            markdown = markdown_path.read_text(encoding="utf-8")
            self.assertIn("10 万终端 / 50,000 EPS", markdown)

            stderr = io.StringIO()
            with redirect_stderr(stderr):
                code = capacity_model.main(["--peak-eps", "0"])
            self.assertEqual(code, 2)
            self.assertIn("ERROR:", stderr.getvalue())

    def test_load_generator_supports_rate_phases_and_coverage(self) -> None:
        scheduler = ROOT / "tests" / "e2e" / "m3_load.py"
        with tempfile.TemporaryDirectory() as tmp:
            artifact_dir = Path(tmp)
            output = artifact_dir / "http-records.json"
            base = [
                sys.executable,
                str(scheduler),
                "write-http",
                "--run-id",
                "m4-test",
                "--tenant",
                "11111111-1111-4111-8111-111111111111",
                "--region",
                "22222222-2222-4222-8222-222222222222",
                "--devices",
                "100",
                "--syslog-devices",
                "50",
                "--steady-ms",
                "10000",
                "--burst-ms",
                "2000",
                "--burst-multiplier",
                "2",
                "--soak-cycles",
                "2",
                "--rate-eps",
                "10",
                "--start-ms",
                "1000",
                "--artifact-dir",
                str(artifact_dir),
                "--output",
                str(output),
            ]
            completed = subprocess.run(base, check=True, capture_output=True, text=True)
            self.assertIn("PASS 生成 M3 HTTP Pull 负载", completed.stdout)
            metadata = json.loads((artifact_dir / "m3-phases.json").read_text(encoding="utf-8"))
            self.assertEqual(metadata["rateEpsOverride"], 10.0)
            self.assertEqual(metadata["steadyRatePerSec"], 10.0)
            self.assertEqual(metadata["burstRatePerSec"], 20.0)
            # 稳态 100 条 + 突发 40 条 + 长稳 1 周期 100 条 = 240 条；突发 40 条均匀覆盖全部 100 个终端。
            self.assertEqual(metadata["totalEvents"], 240)
            self.assertEqual(metadata["expectedEvents"], 240)
            self.assertEqual(metadata["syslogEvents"], 120)
            self.assertEqual(metadata["httpEvents"], 120)
            self.assertGreater(len(json.loads(output.read_text(encoding="utf-8"))), 0)
            schedule_lines = (artifact_dir / "m3-schedule.csv").read_text(encoding="utf-8").splitlines()
            self.assertEqual(len(schedule_lines), 241)
            device_hashes = {line.split(",")[1] for line in schedule_lines[1:]}
            self.assertEqual(len(device_hashes), 100)

            too_low = subprocess.run(
                [
                    sys.executable,
                    str(scheduler),
                    "write-http",
                    "--run-id",
                    "m4-low",
                    "--tenant",
                    "11111111-1111-4111-8111-111111111111",
                    "--region",
                    "22222222-2222-4222-8222-222222222222",
                    "--devices",
                    "100",
                    "--syslog-devices",
                    "50",
                    "--steady-ms",
                    "10000",
                    "--rate-eps",
                    "1",
                    "--start-ms",
                    "1000",
                    "--artifact-dir",
                    str(artifact_dir),
                    "--output",
                    str(output),
                ],
                check=False,
                capture_output=True,
                text=True,
            )
            self.assertNotEqual(too_low.returncode, 0)
            self.assertIn("rate_eps 过低", too_low.stderr + too_low.stdout)


if __name__ == "__main__":
    unittest.main()
