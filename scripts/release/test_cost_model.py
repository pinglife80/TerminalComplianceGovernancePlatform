#!/usr/bin/env python3
"""M4-06 成本模型与优化清单校验（NFR-COST-01、系统设计 §10.1/§12.2）。"""

from __future__ import annotations

import copy
import io
import json
import sys
import tempfile
import unittest
from contextlib import redirect_stderr
from pathlib import Path

RELEASE_DIR = Path(__file__).resolve().parent
ROOT = RELEASE_DIR.parents[1]
sys.path.insert(0, str(RELEASE_DIR))

import cost_model  # noqa: E402


class CostModelTest(unittest.TestCase):
    def setUp(self) -> None:
        self.config = cost_model.load_config()
        self.result = cost_model.compute_model(self.config)

    def test_default_workload_and_cost_follow_design_formulas(self) -> None:
        workload = self.result["workload"]
        self.assertAlmostEqual(workload["epsAvg"], 100000 * 0.6 * 2000 / 3600, places=4)
        self.assertAlmostEqual(workload["epsPeak"], workload["epsAvg"] * 3, places=4)
        self.assertAlmostEqual(workload["epsPeak"], 100000.0, places=4)
        self.assertAlmostEqual(
            workload["dailyCompressedGibPerRegion"],
            workload["dailyRawGibPerRegion"] / 5,
            places=4,
        )
        self.assertGreater(workload["dailyCompressedGibPerRegion"], 540.0)
        self.assertLess(workload["dailyCompressedGibPerRegion"], 560.0)
        self.assertAlmostEqual(
            workload["objectStorageGibPerRegion"],
            workload["dailyCompressedGibPerRegion"] * 30,
            places=4,
        )

        components_monthly = sum(
            item["monthlyTotal"] for item in self.result["components"]
        )
        self.assertAlmostEqual(self.result["monthlyBase"], components_monthly, places=4)
        self.assertAlmostEqual(
            self.result["monthlyBase"],
            self.result["monthlyByScope"]["center"]
            + self.result["monthlyByScope"]["region"],
            places=4,
        )
        self.assertAlmostEqual(
            self.result["provisionedMonthly"],
            self.result["monthlyBase"] * 1.2,
            places=4,
        )
        self.assertAlmostEqual(
            self.result["annualBase"], self.result["monthlyBase"] * 12, places=4
        )
        self.assertAlmostEqual(
            self.result["provisionedAnnual"],
            self.result["provisionedMonthly"] * 12,
            places=4,
        )
        self.assertAlmostEqual(
            self.result["perTerminalAnnual"],
            self.result["provisionedAnnual"] / 100000,
            places=4,
        )
        self.assertAlmostEqual(self.result["perTerminalAnnual"], 6.605787, places=4)

    def test_default_inventory_traces_design_component_specs(self) -> None:
        ids = {item["id"] for item in self.result["components"]}
        expected = {
            "center-gateway-bff",
            "center-governance-ops",
            "center-postgres",
            "center-redis",
            "center-monitoring",
            "center-visualization",
            "region-ingest",
            "region-normalization-detection",
            "region-enforcement",
            "region-kafka",
            "region-postgres",
            "region-tsdb",
            "region-redis",
            "region-object-storage",
        }
        self.assertEqual(ids, expected)
        by_id = {item["id"]: item for item in self.result["components"]}
        self.assertEqual(by_id["center-gateway-bff"]["replicas"], 3)
        self.assertEqual(by_id["center-governance-ops"]["replicas"], 3)
        self.assertEqual(by_id["center-postgres"]["replicas"], 2)
        self.assertEqual(by_id["center-postgres"]["ssdGiB"], 1024)
        self.assertEqual(by_id["region-normalization-detection"]["replicas"], 8)
        self.assertEqual(by_id["region-normalization-detection"]["vcpu"], 4)
        self.assertEqual(by_id["region-kafka"]["replicas"], 3)
        self.assertEqual(by_id["region-kafka"]["ssdGiB"], 1024)
        self.assertEqual(by_id["region-postgres"]["ssdGiB"], 500)
        self.assertEqual(by_id["region-redis"]["replicas"], 6)
        self.assertTrue(by_id["region-object-storage"]["objectStorageFromWorkload"])
        for component in self.result["components"]:
            self.assertIn(component["scope"], {"center", "region"})
            self.assertGreater(component["replicas"], 0)
            self.assertGreaterEqual(component["monthlyPerScopeUnit"], 0)

    def test_region_scaling_and_tenant_region_allocation(self) -> None:
        config = copy.deepcopy(self.config)
        config["tenants"] = [
            {"id": "tenant-a", "name": "租户 A", "share": 0.6},
            {"id": "tenant-b", "name": "租户 B", "share": 0.4},
        ]
        scaled = cost_model.compute_model(
            config, regions=2, terminals_per_region=50000
        )
        self.assertEqual(scaled["regions"], 2)
        self.assertEqual(scaled["terminalsTotal"], 100000)
        self.assertAlmostEqual(
            scaled["monthlyByScope"]["center"],
            self.result["monthlyByScope"]["center"],
            places=4,
        )
        original_components = {item["id"]: item for item in self.result["components"]}
        scaled_components = {item["id"]: item for item in scaled["components"]}
        for component_id in (
            "region-ingest",
            "region-normalization-detection",
            "region-enforcement",
            "region-kafka",
            "region-postgres",
            "region-tsdb",
            "region-redis",
        ):
            self.assertAlmostEqual(
                scaled_components[component_id]["monthlyTotal"],
                original_components[component_id]["monthlyTotal"] * 2,
                places=4,
            )
        # 单区域终端减半使每区域对象存储按工作负载减半，2 区域合计与单区域 10 万终端一致。
        self.assertAlmostEqual(
            scaled_components["region-object-storage"]["monthlyTotal"],
            original_components["region-object-storage"]["monthlyTotal"],
            places=4,
        )
        self.assertAlmostEqual(
            scaled["monthlyByScope"]["region"],
            scaled_components["region-object-storage"]["monthlyTotal"]
            + sum(
                item["monthlyTotal"]
                for item in scaled["components"]
                if item["scope"] == "region"
                and not item["objectStorageFromWorkload"]
            ),
            places=4,
        )
        self.assertAlmostEqual(
            scaled["provisionedAnnual"],
            scaled["monthlyBase"] * 1.2 * 12,
            places=4,
        )
        self.assertAlmostEqual(
            scaled["perRegionAnnual"], scaled["provisionedAnnual"] / 2, places=4
        )

        region_sum = sum(
            item["annualProvisioned"] for item in scaled["allocation"]["byRegion"]
        )
        self.assertAlmostEqual(region_sum, scaled["provisionedAnnual"], places=3)
        self.assertEqual(len(scaled["allocation"]["byRegion"]), 2)

        tenant_rows = scaled["allocation"]["byTenant"]
        self.assertEqual([row["tenantId"] for row in tenant_rows], ["tenant-a", "tenant-b"])
        self.assertAlmostEqual(
            tenant_rows[0]["annualProvisioned"],
            scaled["provisionedAnnual"] * 0.6,
            places=3,
        )
        self.assertAlmostEqual(
            tenant_rows[1]["annualProvisioned"],
            scaled["provisionedAnnual"] * 0.4,
            places=3,
        )
        self.assertAlmostEqual(
            sum(row["annualProvisioned"] for row in tenant_rows),
            scaled["provisionedAnnual"],
            places=3,
        )
        self.assertEqual([row["approxTerminals"] for row in tenant_rows], [60000.0, 40000.0])
        for row in tenant_rows:
            self.assertAlmostEqual(
                row["perTerminalAnnual"], scaled["perTerminalAnnual"], places=4
            )

    def test_environment_allocation_and_override(self) -> None:
        production = self.result["provisionedAnnual"]
        environments = {
            row["environment"]: row for row in self.result["allocation"]["byEnvironment"]
        }
        self.assertEqual(set(environments), {"production", "staging", "development"})
        self.assertAlmostEqual(environments["production"]["annualProvisioned"], production, places=3)
        self.assertAlmostEqual(
            environments["staging"]["annualProvisioned"], production * 0.25, places=3
        )
        self.assertAlmostEqual(
            environments["development"]["annualProvisioned"], production * 0.1, places=3
        )
        self.assertTrue(environments["production"]["selected"])

        staging = cost_model.compute_model(self.config, environment="staging")
        self.assertEqual(staging["environment"], "staging")
        selected = {
            row["environment"]: row for row in staging["allocation"]["byEnvironment"]
        }
        self.assertTrue(selected["staging"]["selected"])
        self.assertFalse(selected["production"]["selected"])
        self.assertAlmostEqual(
            selected["staging"]["annualProvisioned"], production * 0.25, places=3
        )

        with self.assertRaises(cost_model.CostModelError):
            cost_model.compute_model(self.config, environment="unknown")

    def test_invalid_configuration_is_rejected(self) -> None:
        def mutated(mutator):
            config = copy.deepcopy(self.config)
            mutator(config)
            return config

        cases = [
            (
                "缺少字段",
                lambda cfg: cfg.pop("unitPrices"),
                None,
            ),
            (
                "负数单价",
                lambda cfg: cfg["unitPrices"].__setitem__("vcpuMonth", -1),
                None,
            ),
            (
                "零终端",
                lambda cfg: cfg["deployment"].__setitem__("terminalsPerRegion", 0),
                None,
            ),
            (
                "预留比例越界",
                lambda cfg: cfg["deployment"].__setitem__("reserveRatio", 1.0),
                None,
            ),
            (
                "在线率越界",
                lambda cfg: cfg["workload"].__setitem__("onlineRate", 1.2),
                None,
            ),
            (
                "峰值倍数小于 1",
                lambda cfg: cfg["workload"].__setitem__("peakMultiplier", 0.5),
                None,
            ),
            (
                "压缩比小于 1",
                lambda cfg: cfg["workload"].__setitem__("compressionRatio", 0.5),
                None,
            ),
            (
                "重复组件 id",
                lambda cfg: cfg["components"].append(copy.deepcopy(cfg["components"][0])),
                None,
            ),
            (
                "非法作用域",
                lambda cfg: cfg["components"][0].__setitem__("scope", "global"),
                None,
            ),
            (
                "零资源组件",
                lambda cfg: cfg["components"][0].update(
                    {"vcpu": 0, "memoryGiB": 0, "ssdGiB": 0, "objectStorageGiB": 0}
                ),
                None,
            ),
            (
                "重复租户 id",
                lambda cfg: cfg.__setitem__(
                    "tenants",
                    [
                        {"id": "t1", "name": "A", "share": 0.5},
                        {"id": "t1", "name": "B", "share": 0.5},
                    ],
                ),
                None,
            ),
            (
                "租户分摊比例合计不为 1",
                lambda cfg: cfg["tenants"][0].__setitem__("share", 0.8),
                None,
            ),
            (
                "优化项缺少字段",
                lambda cfg: cfg["optimizations"][0].pop("rollbackConstraint"),
                None,
            ),
            (
                "优化项状态非法",
                lambda cfg: cfg["optimizations"][0].__setitem__("status", "unknown"),
                None,
            ),
            (
                "环境未定义",
                lambda cfg: cfg.__setitem__("environment", "qa"),
                None,
            ),
            (
                "区域数覆盖非法",
                lambda cfg: None,
                {"regions": 0},
            ),
            (
                "预留覆盖越界",
                lambda cfg: None,
                {"reserve_ratio": 1.5},
            ),
        ]
        for name, mutator, overrides in cases:
            with self.subTest(name=name):
                config = mutated(mutator)
                with self.assertRaises(cost_model.CostModelError):
                    cost_model.compute_model(config, **(overrides or {}))

    def test_optimization_checklist_has_guardrails_and_rollback_constraints(self) -> None:
        optimizations = self.result["optimizations"]
        self.assertGreaterEqual(len(optimizations), 6)
        ids = [item["id"] for item in optimizations]
        self.assertEqual(len(ids), len(set(ids)))
        statuses = set()
        for item in optimizations:
            for field in (
                "id",
                "title",
                "method",
                "capacityImpact",
                "availabilityImpact",
                "securityImpact",
                "rollbackConstraint",
                "status",
            ):
                self.assertTrue(str(item[field]).strip(), f"{item['id']} 缺少 {field}")
            statuses.add(item["status"])
        self.assertIn("adopted", statuses)
        self.assertIn("candidate", statuses)
        self.assertIn("prohibited", statuses)
        prohibited = [item for item in optimizations if item["status"] == "prohibited"]
        self.assertTrue(
            any("审计" in item["securityImpact"] and "脱敏" in item["securityImpact"] for item in prohibited)
        )
        self.assertTrue(
            all(
                any(token in item["rollbackConstraint"] for token in ("回滚", "恢复", "禁止"))
                for item in optimizations
            )
        )

    def test_markdown_report_contains_required_sections_and_boundary(self) -> None:
        markdown = cost_model.render_markdown(self.result)
        for heading in (
            "## 1. 模型与分摊口径",
            "## 3. 成本核算结果",
            "## 4. 分摊结果",
            "## 5. 成本优化清单",
            "## 6. 复现与验证",
            "## 7. 边界与 M6-08 移交",
        ):
            self.assertIn(heading, markdown)
        self.assertIn("单终端年化成本", markdown)
        self.assertIn("660,578.74 CNY", markdown)
        self.assertIn("OPT-01", markdown)
        self.assertIn("OPT-08", markdown)
        self.assertIn("M6-08", markdown)
        self.assertIn("180 天", markdown)
        self.assertIn("WORM", markdown)

    def test_committed_cost_model_doc_matches_render_output(self) -> None:
        doc = ROOT / "docs" / "cost-model.md"
        self.assertTrue(doc.is_file(), "缺少 docs/cost-model.md")
        self.assertEqual(
            doc.read_text(encoding="utf-8"),
            cost_model.render_markdown(self.result),
            "docs/cost-model.md 与默认模型输出不一致，请用 "
            "python3 scripts/release/cost_model.py --format markdown --output docs/cost-model.md 重新生成",
        )

    def test_cli_overrides_and_output_formats(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            json_path = Path(tmp) / "cost.json"
            markdown_path = Path(tmp) / "cost.md"
            code = cost_model.main(
                [
                    "--regions",
                    "2",
                    "--terminals-per-region",
                    "50000",
                    "--reserve-ratio",
                    "0.15",
                    "--environment",
                    "staging",
                    "--format",
                    "json",
                    "--output",
                    str(json_path),
                ]
            )
            self.assertEqual(code, 0)
            payload = json.loads(json_path.read_text(encoding="utf-8"))
            self.assertEqual(payload["regions"], 2)
            self.assertEqual(payload["terminalsPerRegion"], 50000)
            self.assertEqual(payload["environment"], "staging")
            self.assertAlmostEqual(payload["reserveRatio"], 0.15, places=6)
            self.assertEqual(payload["terminalsTotal"], 100000)
            self.assertAlmostEqual(
                payload["provisionedAnnual"],
                payload["monthlyBase"] * 1.15 * 12,
                places=3,
            )

            code = cost_model.main(["--format", "markdown", "--output", str(markdown_path)])
            self.assertEqual(code, 0)
            markdown = markdown_path.read_text(encoding="utf-8")
            self.assertIn("单终端年化成本", markdown)
            self.assertIn("660,578.74 CNY", markdown)

            stderr = io.StringIO()
            with redirect_stderr(stderr):
                code = cost_model.main(["--regions", "0"])
            self.assertEqual(code, 2)
            self.assertIn("ERROR:", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
