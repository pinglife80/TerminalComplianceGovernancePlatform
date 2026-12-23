#!/usr/bin/env python3
"""M2-03 可观测与告警本地配置静态校验。"""

from __future__ import annotations

import json
from pathlib import Path
import unittest

import yaml


ROOT = Path(__file__).resolve().parents[2]
OBSERVABILITY = ROOT / "deploy/observability"
REQUIRED_ALERTS = {
    "DataPlaneDown",
    "ControlPlaneDown",
    "DetectionLatencyP95Warning",
    "DetectionLatencyP95Critical",
    "DetectionOutboxPublishFailed",
    "EnforcementSuccessRateWarning",
    "EnforcementSuccessRateCritical",
    "RegionSyncLagWarning",
    "RegionSyncLagCritical",
    "IngestDeadLetterHigh",
    "IngestBackpressureHigh",
    "IngestBackpressureCritical",
}


def load_yaml(path: Path) -> dict:
    with path.open(encoding="utf-8") as handle:
        return yaml.safe_load(handle)


class ObservabilityConfigTest(unittest.TestCase):
    def test_prometheus_rules_cover_required_alert_categories(self) -> None:
        rules = load_yaml(OBSERVABILITY / "prometheus/alerts.yml")
        alerts = {}
        for group in rules.get("groups", []):
            self.assertTrue(group.get("name"), "告警组缺少 name")
            for rule in group.get("rules", []):
                name = rule.get("alert")
                if not name:
                    continue
                self.assertNotIn(name, alerts, f"重复告警规则 {name}")
                alerts[name] = rule

        missing = REQUIRED_ALERTS - set(alerts)
        self.assertFalse(missing, f"缺少告警规则: {sorted(missing)}")
        for name in REQUIRED_ALERTS:
            rule = alerts[name]
            labels = rule.get("labels", {})
            self.assertIn(labels.get("severity"), {"warning", "critical"}, f"{name} severity 非法")
            self.assertTrue(labels.get("category"), f"{name} 缺少 category")
            self.assertTrue(rule.get("expr"), f"{name} 缺少 expr")
            self.assertTrue(rule.get("for"), f"{name} 缺少 for")
            annotations = rule.get("annotations", {})
            self.assertTrue(annotations.get("summary"), f"{name} 缺少 summary")
            self.assertTrue(annotations.get("description"), f"{name} 缺少 description")

        self.assertEqual(alerts["EnforcementSuccessRateWarning"]["labels"]["severity"], "warning")
        self.assertEqual(alerts["EnforcementSuccessRateCritical"]["labels"]["severity"], "critical")
        self.assertIn("detection_outbox_failed_total", alerts["DetectionOutboxPublishFailed"]["expr"])
        self.assertIn("tcgp_reconciliation_diff", alerts["RegionSyncLagWarning"]["expr"])
        self.assertIn("dead_lettered", alerts["IngestDeadLetterHigh"]["expr"])

    def test_prometheus_scrape_and_alertmanager_routing(self) -> None:
        prometheus = load_yaml(OBSERVABILITY / "prometheus/prometheus.yml")
        self.assertIn("/etc/prometheus/alerts.yml", prometheus.get("rule_files", []))
        targets = prometheus["alerting"]["alertmanagers"][0]["static_configs"][0]["targets"]
        self.assertEqual(targets, ["alertmanager:9093"])

        jobs = {job["job_name"]: job for job in prometheus.get("scrape_configs", [])}
        self.assertEqual(jobs["data-plane"]["metrics_path"], "/metrics")
        self.assertEqual(jobs["data-plane"]["static_configs"][0]["targets"], ["data-plane:8081"])
        self.assertEqual(jobs["control-plane-runtime"]["metrics_path"], "/actuator/prometheus")
        business = jobs["control-plane-business"]
        self.assertEqual(business["metrics_path"], "/api/v1/metrics:prometheus")
        headers = business["http_headers"]
        self.assertEqual(headers["X-Tenant-Id"]["values"], ["11111111-1111-4111-8111-111111111111"])
        self.assertEqual(headers["X-Region-Id"]["values"], ["22222222-2222-4222-8222-222222222222"])
        self.assertEqual(headers["X-Roles"]["values"], ["VIEWER"])

        alertmanager = load_yaml(OBSERVABILITY / "alertmanager/alertmanager.yml")
        route = alertmanager["route"]
        self.assertEqual(route["receiver"], "default")
        self.assertEqual(route["group_by"], ["alertname", "severity"])
        receivers = {receiver["name"] for receiver in alertmanager["receivers"]}
        self.assertIn("default", receivers)
        self.assertNotIn("webhook_configs", alertmanager["receivers"][0])
        self.assertNotIn("http://", json.dumps(alertmanager))
        self.assertNotIn("https://", json.dumps(alertmanager))

    def test_grafana_dashboard_and_servicemonitor_baseline(self) -> None:
        dashboard = json.loads(
            (OBSERVABILITY / "grafana/dashboards/tcgp-slo.json").read_text(encoding="utf-8")
        )
        self.assertEqual(dashboard["uid"], "tcgp-slo")
        self.assertGreaterEqual(len(dashboard.get("panels", [])), 5)
        self.assertEqual(dashboard["panels"][0]["datasource"]["uid"], "tcgp-prometheus")

        values = load_yaml(ROOT / "deploy/helm/tcgp/values.yaml")
        self.assertFalse(values["serviceMonitor"]["enabled"], "ServiceMonitor 默认必须关闭")
        template = (ROOT / "deploy/helm/tcgp/templates/servicemonitor.yaml").read_text(
            encoding="utf-8"
        )
        self.assertIn("monitoring.coreos.com/v1", template)
        self.assertIn("kind: ServiceMonitor", template)

    def test_runbook_covers_alert_grading_silence_and_contacts(self) -> None:
        runbook = (ROOT / "docs/runbook.md").read_text(encoding="utf-8")
        for expected in (
            "### 5.1 SLO 告警处置与静默",
            "### 6.1 值班表",
            "静默流程",
            "维护窗口",
            "告警分级",
            "回滚",
            "ALERT_MAINTENANCE_WINDOWS",
        ):
            self.assertIn(expected, runbook)


if __name__ == "__main__":
    unittest.main()
