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

SLO_Definitions = {
    "detection_latency": "0.95",
    "enforcement_success": "0.99",
    "api_availability": "0.9995",
    "region_sync": "0.99",
}
SLO_WINDOWS = ("5m", "30m", "1h", "6h", "3d", "30d")
REQUIRED_SLO_ALERTS = {
    f"Slo{name.replace('_', '')}{suffix}"
    for name in (
        "DetectionLatency",
        "EnforcementSuccess",
        "ApiAvailability",
        "RegionSync",
    )
    for suffix in ("FastBurn", "SlowBurn", "BudgetExhausted")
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
        missing_slo = REQUIRED_SLO_ALERTS - set(alerts)
        self.assertFalse(missing_slo, f"缺少 SLO 告警规则: {sorted(missing_slo)}")
        for name in REQUIRED_ALERTS | REQUIRED_SLO_ALERTS:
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
        for name in REQUIRED_SLO_ALERTS:
            self.assertEqual(alerts[name]["labels"]["category"], "slo")
            self.assertIn("tcgp:slo_", alerts[name]["expr"])
        self.assertIn("14.4", alerts["SloApiAvailabilityFastBurn"]["expr"])
        self.assertIn("ratio_30d < 0.9995", alerts["SloApiAvailabilityBudgetExhausted"]["expr"])

    def test_slo_recording_rules_cover_multi_window_burn_inputs(self) -> None:
        rules = load_yaml(OBSERVABILITY / "prometheus/recording.yml")
        records = {}
        for group in rules.get("groups", []):
            self.assertTrue(group.get("name"), "记录规则组缺少 name")
            for rule in group.get("rules", []):
                name = rule.get("record")
                self.assertTrue(name, "记录规则缺少 record")
                self.assertNotIn(name, records, f"重复记录规则 {name}")
                self.assertTrue(rule.get("expr"), f"{name} 缺少 expr")
                records[name] = rule["expr"]
        for slo_id in SLO_Definitions:
            for window in SLO_WINDOWS:
                name = f"tcgp:slo_{slo_id}:ratio_{window}"
                self.assertIn(name, records, f"缺少记录规则 {name}")
        self.assertIn("detection_latency_seconds_bucket", records["tcgp:slo_detection_latency:ratio_5m"])
        self.assertIn("enforcement_commands_total", records["tcgp:slo_enforcement_success:ratio_5m"])
        self.assertIn("tcgp_http_requests_total", records["tcgp:slo_api_availability:ratio_5m"])
        self.assertIn("tcgp_reconciliation_diff", records["tcgp:slo_region_sync:ratio_5m"])

    def test_prometheus_scrape_and_alertmanager_routing(self) -> None:
        prometheus = load_yaml(OBSERVABILITY / "prometheus/prometheus.yml")
        self.assertIn("/etc/prometheus/alerts.yml", prometheus.get("rule_files", []))
        self.assertIn("/etc/prometheus/recording.yml", prometheus.get("rule_files", []))
        targets = prometheus["alerting"]["alertmanagers"][0]["static_configs"][0]["targets"]
        self.assertEqual(targets, ["alertmanager:9093"])

        jobs = {job["job_name"]: job for job in prometheus.get("scrape_configs", [])}
        self.assertEqual(jobs["data-plane"]["metrics_path"], "/metrics")
        self.assertEqual(jobs["data-plane"]["static_configs"][0]["targets"], ["data-plane:8081"])
        # G2-07：主机与容器 USE 资源指标抓取模板（node-exporter / cAdvisor）。
        self.assertEqual(jobs["node-exporter"]["static_configs"][0]["targets"], ["node-exporter:9100"])
        self.assertEqual(jobs["cadvisor"]["static_configs"][0]["targets"], ["cadvisor:8080"])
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
        self.assertGreaterEqual(len(dashboard.get("panels", [])), 9)
        self.assertEqual(dashboard["panels"][0]["datasource"]["uid"], "tcgp-prometheus")
        titles = [panel.get("title", "") for panel in dashboard["panels"]]
        self.assertTrue(any("错误预算" in title for title in titles), "缺少错误预算面板")
        self.assertTrue(any("燃烧率" in title for title in titles), "缺少多窗口燃烧率面板")
        expressions = " ".join(
            target.get("expr", "")
            for panel in dashboard["panels"]
            for target in panel.get("targets", [])
        )
        self.assertIn("tcgp:slo_api_availability:ratio_30d", expressions)
        self.assertIn("tcgp:slo_detection_latency:ratio_30d", expressions)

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
            "#### 8.1.1 SLO 告警处置与静默",
            "#### 8.1.3 值班表与响应时限",
            "静默流程",
            "维护窗口",
            "告警分级",
            "回滚",
            "ALERT_MAINTENANCE_WINDOWS",
        ):
            self.assertIn(expected, runbook)


if __name__ == "__main__":
    unittest.main()
