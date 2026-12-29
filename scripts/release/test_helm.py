#!/usr/bin/env python3
"""Task 9 部署基线的 Helm 不可变渲染与角色配置正反例。"""

from __future__ import annotations

import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile
import unittest

import yaml


ROOT = Path(__file__).resolve().parents[2]
CHART = ROOT / "deploy/helm/tcgp"
VALUES = CHART / "values"
HELM = os.environ.get("HELM_BIN", "helm")
ROLES = ("control-plane", "data-plane", "frontend")
ROLE_VALUES = {
    "control-plane": "center-control-plane.yaml",
    "data-plane": "region-data-plane.yaml",
    "frontend": "center-frontend.yaml",
    "algorithm": "region-algorithm.yaml",
}
DIGESTS = {
    "control-plane": "sha256:" + "a" * 64,
    "data-plane": "sha256:" + "c" * 64,
    "frontend": "sha256:" + "d" * 64,
    "algorithm": "sha256:" + "e" * 64,
}
FLYWAY_DIGEST = "sha256:" + "b" * 64
EXTERNAL_DATA_PLANE_URL = "https://region-gateway.example.com"
INTERNAL_CONTROL_PLANE_URL = "https://control-plane-mtls.example.com:8443"


def helm_command(
    role: str,
    *,
    overlays: tuple[str, ...] = (),
    settings: tuple[tuple[str, str], ...] = (),
    use_role_values: bool = True,
) -> list[str]:
    command = [HELM, "template", f"tcgp-{role}", str(CHART), "--namespace", "tcgp"]
    if use_role_values:
        command.extend(("--values", str(VALUES / ROLE_VALUES[role])))
    for overlay in overlays:
        command.extend(("--values", str(VALUES / overlay)))
    for key, value in settings:
        command.extend(("--set", f"{key}={value}"))
    return command


def run_helm(
    role: str,
    *,
    overlays: tuple[str, ...] = (),
    settings: tuple[tuple[str, str], ...] = (),
    use_role_values: bool = True,
) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        helm_command(
            role,
            overlays=overlays,
            settings=settings,
            use_role_values=use_role_values,
        ),
        cwd=ROOT,
        text=True,
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )


def valid_settings(role: str, *, include_url: bool = True) -> tuple[tuple[str, str], ...]:
    settings = [("image.digest", DIGESTS[role])]
    if role in ("control-plane", "data-plane"):
        settings.append(("migrations.image.digest", FLYWAY_DIGEST))
    if role == "control-plane" and include_url:
        settings.append(("config.DATA_PLANE_URL", EXTERNAL_DATA_PLANE_URL))
    if role == "data-plane":
        settings.append(("internalMtls.controlPlaneURL", INTERNAL_CONTROL_PLANE_URL))
    return tuple(settings)


def render(
    role: str,
    *,
    overlays: tuple[str, ...] = (),
    settings: tuple[tuple[str, str], ...] = (),
    use_role_values: bool = True,
) -> list[dict]:
    result = run_helm(
        role,
        overlays=overlays,
        settings=settings,
        use_role_values=use_role_values,
    )
    if result.returncode != 0:
        raise AssertionError(f"helm template 应成功但失败：\n{result.stderr}")
    return [document for document in yaml.safe_load_all(result.stdout) if document]


def document(documents: list[dict], kind: str, name: str) -> dict:
    for item in documents:
        if item.get("kind") == kind and item.get("metadata", {}).get("name") == name:
            return item
    raise AssertionError(f"渲染结果缺少 {kind}/{name}")


def container_images(documents: list[dict]) -> list[str]:
    images = []
    for item in documents:
        if item.get("kind") not in {"Deployment", "Job"}:
            continue
        pod_spec = item["spec"]["template"]["spec"]
        images.extend(container["image"] for container in pod_spec.get("containers", []))
    return images


class HelmReleaseTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        if not shutil.which(HELM):
            raise RuntimeError(f"缺少 helm：{HELM}；可通过 HELM_BIN 指定绝对路径")
        cls.production = {
            role: render(role, settings=valid_settings(role)) for role in ROLES
        }
        cls.staging = {
            role: render(
                role,
                overlays=(f"staging-{role}.yaml",),
                settings=valid_settings(role, include_url=False),
            )
            for role in ROLES
        }

    def expect_failure(
        self,
        role: str,
        expected: str,
        *,
        settings: tuple[tuple[str, str], ...] = (),
        overlays: tuple[str, ...] = (),
        use_role_values: bool = True,
    ) -> None:
        result = run_helm(
            role,
            overlays=overlays,
            settings=settings,
            use_role_values=use_role_values,
        )
        self.assertNotEqual(result.returncode, 0, "helm template 应按预期失败")
        self.assertIn(expected, result.stderr)

    def assert_immutable_images(self, documents: list[dict]) -> None:
        images = container_images(documents)
        self.assertTrue(images)
        for image in images:
            self.assertRegex(image, r"^[^@]+@sha256:[0-9a-f]{64}$")
            self.assertNotIn("latest", image)

    def test_development_allows_explicit_tag_but_not_latest(self) -> None:
        documents = render(
            "control-plane",
            settings=(("image.tag", "v0.0.0-test"),),
            use_role_values=False,
        )
        deployment = document(documents, "Deployment", "tcgp-control-plane")
        image = deployment["spec"]["template"]["spec"]["containers"][0]["image"]
        self.assertTrue(image.endswith(":v0.0.0-test"), image)
        self.expect_failure(
            "control-plane",
            "禁止使用 latest",
            settings=(("image.tag", "latest"),),
            use_role_values=False,
        )

    def test_each_production_role_requires_application_digest(self) -> None:
        for role in ROLES:
            with self.subTest(role=role):
                settings = tuple(
                    item for item in valid_settings(role) if item[0] != "image.digest"
                )
                self.expect_failure(role, "image.digest", settings=settings)

    def test_backend_migration_jobs_require_digest(self) -> None:
        for role in ("control-plane", "data-plane"):
            with self.subTest(role=role):
                settings = tuple(
                    item
                    for item in valid_settings(role)
                    if item[0] != "migrations.image.digest"
                )
                self.expect_failure(role, "migrations.image.digest", settings=settings)

    def test_invalid_application_and_migration_digests_fail(self) -> None:
        for role in ROLES:
            with self.subTest(role=role, image="application"):
                settings = tuple(
                    (key, "sha256:INVALID") if key == "image.digest" else (key, value)
                    for key, value in valid_settings(role)
                )
                self.expect_failure(role, "image.digest 必须", settings=settings)
        for role in ("control-plane", "data-plane"):
            with self.subTest(role=role, image="migration"):
                settings = tuple(
                    (key, "sha256:INVALID")
                    if key == "migrations.image.digest"
                    else (key, value)
                    for key, value in valid_settings(role)
                )
                self.expect_failure(role, "migrations.image.digest 必须", settings=settings)

    def test_valid_production_and_staging_images_are_immutable(self) -> None:
        for role in ROLES:
            with self.subTest(profile="production", role=role):
                self.assert_immutable_images(self.production[role])
            with self.subTest(profile="staging", role=role):
                self.assert_immutable_images(self.staging[role])

    def test_migration_configmaps_are_role_scoped(self) -> None:
        control = document(
            self.production["control-plane"],
            "ConfigMap",
            "tcgp-control-plane-migrations",
        )["data"]
        data = document(
            self.production["data-plane"],
            "ConfigMap",
            "tcgp-data-plane-migrations",
        )["data"]
        self.assertEqual(len(control), 27)
        self.assertIn("V14__compliance_standard_library.sql", control)
        self.assertIn("V15__model_governance.sql", control)
        self.assertIn("V16__slo_release_freeze.sql", control)
        self.assertIn("V17__portal_config.sql", control)
        self.assertIn("V20__rule_release_disable.sql", control)
        self.assertIn("V22__config_region_state.sql", control)
        self.assertIn("V23__portal_config_versions.sql", control)
        self.assertIn("V24__api_idempotency.sql", control)
        self.assertIn("V25__rule_release_submitted_by.sql", control)
        self.assertIn("V26__rule_release_approval.sql", control)
        self.assertIn("V27__api_idempotency_claim.sql", control)
        self.assertEqual(len(data), 38)
        self.assertIn("V8__task4_persistence_and_rls.sql", data)
        self.assertIn("V9__action_approval.sql", data)
        self.assertIn("V10__alert_lifecycle.sql", data)
        self.assertIn("V11__hmac_salt_rotation.sql", data)
        self.assertIn("V17__false_positive.sql", data)
        self.assertIn("V35__outbox_unpublished_index.sql", data)
        self.assertNotIn("V8__task4_persistence_and_rls.sql", control)
        self.assertNotIn("V17__portal_config.sql", data)
        self.assertNotIn("CREATE TABLE device", "\n".join(control.values()))
        self.assertIn("CREATE TABLE action_dead_letter", data["V8__task4_persistence_and_rls.sql"])
        self.assertIn("CREATE TABLE action_approval", data["V9__action_approval.sql"])
        self.assertIn("CREATE TABLE alert", data["V10__alert_lifecycle.sql"])
        self.assertIn("mac_hmac_previous", data["V11__hmac_salt_rotation.sql"])
        self.assertIn("device_id_hash_previous", data["V11__hmac_salt_rotation.sql"])
        self.assertIn("CREATE TABLE alert_occurrence", data["V29__alert_aggregation_occurrence.sql"])
        self.assertNotIn("CREATE TABLE IF NOT EXISTS rule_version", "\n".join(data.values()))

    def test_chart_sql_copies_match_role_sources(self) -> None:
        source_roots = {
            "control-plane": ROOT / "control-plane/src/main/resources/db/migration",
            "data-plane": ROOT / "data-plane/migrations",
        }
        for role, source_root in source_roots.items():
            chart_root = CHART / "files/migrations" / role
            self.assertEqual(
                {path.name for path in chart_root.glob("*.sql")},
                {path.name for path in source_root.glob("*.sql")},
            )
            for source in source_root.glob("*.sql"):
                self.assertEqual((chart_root / source.name).read_bytes(), source.read_bytes())

    def test_production_rejects_empty_plaintext_and_clusterip_urls(self) -> None:
        base = valid_settings("control-plane", include_url=False)
        self.expect_failure("control-plane", "必须显式配置", settings=base)
        for url in (
            "http://region-gateway.example.com",
            "https://tcgp-data-plane",
            "https://tcgp-data-plane:8081",
            "https://tcgp-data-plane.tcgp.svc.cluster.local",
        ):
            with self.subTest(url=url):
                self.expect_failure(
                    "control-plane",
                    "DATA_PLANE_URL",
                    settings=base + (("config.DATA_PLANE_URL", url),),
                )
        config = document(
            self.production["control-plane"], "ConfigMap", "tcgp-control-plane-config"
        )
        self.assertEqual(config["data"]["DATA_PLANE_URL"], EXTERNAL_DATA_PLANE_URL)

    def test_trusted_headers_disabled_in_production_and_only_test_overlay_enabled(self) -> None:
        production = document(
            self.production["control-plane"], "ConfigMap", "tcgp-control-plane-config"
        )
        self.assertEqual(
            production["data"].get("TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"), "false"
        )
        self.assertNotIn(
            production["data"].get("SPRING_PROFILES_ACTIVE"), {"demo", "in-memory"}
        )
        staging = document(
            self.staging["control-plane"], "ConfigMap", "tcgp-control-plane-config"
        )
        self.assertEqual(
            staging["data"].get("TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"), "true"
        )

    def test_production_requires_ingress_tls_and_mtls_guards(self) -> None:
        # NFR-SEC-01 / G-11：生产渲染缺少入口 TLS 或关闭 mTLS 必须失败。
        self.expect_failure(
            "frontend",
            "生产 frontend 必须启用 Ingress 并配置 TLS",
            settings=valid_settings("frontend") + (("ingress.enabled", "false"),),
        )
        self.expect_failure(
            "control-plane",
            "必须配置 ingress.tls",
            settings=valid_settings("control-plane")
            + (
                ("ingress.enabled", "true"),
                ("ingress.hosts[0].host", "cp.example.com"),
                ("ingress.hosts[0].paths[0].path", "/"),
                ("ingress.hosts[0].paths[0].pathType", "Prefix"),
            ),
        )
        self.expect_failure(
            "control-plane",
            "禁止启用测试身份请求头",
            settings=valid_settings("control-plane")
            + (("config.TCGP_SECURITY_TRUSTED_HEADERS_ENABLED", "true"),),
        )
        self.expect_failure(
            "data-plane",
            "禁止关闭 API Key mTLS 校验",
            settings=valid_settings("data-plane")
            + (("config.TCGP_SECURITY_API_KEY_REQUIRE_MTLS", "false"),),
        )
        self.expect_failure(
            "control-plane",
            "禁止关闭 API Key mTLS 校验",
            settings=valid_settings("control-plane")
            + (("config.AUTH_API_KEY_REQUIRE_MTLS", "false"),),
        )
        # 开发 profile 允许显式关闭 mTLS 并保持明文入口，不阻断本地联调。
        render(
            "data-plane",
            overlays=("staging-data-plane.yaml",),
            settings=valid_settings("data-plane")
            + (("config.TCGP_SECURITY_API_KEY_REQUIRE_MTLS", "false"),),
        )

    def test_production_internal_mtls_wiring_for_control_plane_and_data_plane(self) -> None:
        # FR-GOV-03 / NFR-SEC-01：E/A/B/C 生产 profile 必须装配内部 mTLS 与 API Key Secret 文件。
        control = self.production["control-plane"]
        control_config = document(
            control, "ConfigMap", "tcgp-control-plane-config"
        )["data"]
        self.assertEqual(control_config["TCGP_SECURITY_INTERNAL_MTLS_ENABLED"], "true")
        self.assertEqual(control_config["TCGP_SECURITY_INTERNAL_MTLS_PORT"], "8443")
        self.assertEqual(
            control_config["TCGP_SECURITY_INTERNAL_MTLS_CERT_FILE"],
            "/etc/tcgp/internal-mtls/internal_control_plane_cert",
        )
        self.assertEqual(
            control_config["TCGP_SECURITY_INTERNAL_MTLS_KEY_FILE"],
            "/etc/tcgp/internal-mtls/internal_control_plane_key",
        )
        self.assertEqual(
            control_config["TCGP_SECURITY_INTERNAL_MTLS_CA_FILE"],
            "/etc/tcgp/internal-mtls/internal_mtls_ca",
        )
        control_deployment = document(control, "Deployment", "tcgp-control-plane")
        control_container = control_deployment["spec"]["template"]["spec"]["containers"][0]
        ports = {port["name"]: port["containerPort"] for port in control_container["ports"]}
        self.assertEqual(ports["internal-mtls"], 8443)
        self.assertIn(
            {
                "name": "internal-mtls",
                "mountPath": "/etc/tcgp/internal-mtls",
                "readOnly": True,
            },
            control_container["volumeMounts"],
        )
        control_volumes = {
            volume["name"]: volume
            for volume in control_deployment["spec"]["template"]["spec"]["volumes"]
        }
        control_secret = control_volumes["internal-mtls"]["secret"]
        self.assertEqual(control_secret["secretName"], "tcgp-control-plane-internal-mtls")
        self.assertEqual(control_secret["defaultMode"], 0o440)
        self.assertEqual(
            {item["key"]: item["path"] for item in control_secret["items"]},
            {
                "internal_mtls_ca": "internal_mtls_ca",
                "internal_control_plane_cert": "internal_control_plane_cert",
                "internal_control_plane_key": "internal_control_plane_key",
            },
        )
        control_service = document(control, "Service", "tcgp-control-plane")
        self.assertIn("internal-mtls", [port["name"] for port in control_service["spec"]["ports"]])
        control_policy = document(
            control, "NetworkPolicy", "tcgp-control-plane"
        )["spec"]
        same_namespace_ports = {
            (port["protocol"], port["port"])
            for rule in control_policy["ingress"]
            for port in rule.get("ports", [])
            if rule.get("from") == [{"podSelector": {}}]
        }
        self.assertIn(("TCP", 8443), same_namespace_ports)

        data = self.production["data-plane"]
        data_config = document(data, "ConfigMap", "tcgp-data-plane-config")["data"]
        self.assertEqual(
            data_config["CONTROL_PLANE_TLS_CA_FILE"],
            "/etc/tcgp/internal-mtls/internal_mtls_ca",
        )
        self.assertEqual(
            data_config["CONTROL_PLANE_TLS_CLIENT_CERT_FILE"],
            "/etc/tcgp/internal-mtls/internal_data_plane_cert",
        )
        self.assertEqual(
            data_config["CONTROL_PLANE_TLS_CLIENT_KEY_FILE"],
            "/etc/tcgp/internal-mtls/internal_data_plane_key",
        )
        self.assertEqual(
            data_config["CONTROL_PLANE_API_KEY_FILE"],
            "/etc/tcgp/internal-mtls/control_plane_api_key",
        )
        for key in (
            "AUTONOMY_CONTROL_PLANE_URL",
            "RULE_SYNC_CONTROL_PLANE_URL",
            "EMERGENCY_STOP_CONTROL_PLANE_URL",
            "NODE_REGISTRY_CONTROL_PLANE_URL",
            "AUDIT_ARCHIVE_CONTROL_PLANE_URL",
        ):
            self.assertEqual(data_config[key], INTERNAL_CONTROL_PLANE_URL)
        data_deployment = document(data, "Deployment", "tcgp-data-plane")
        data_container = data_deployment["spec"]["template"]["spec"]["containers"][0]
        self.assertIn(
            {
                "name": "internal-mtls",
                "mountPath": "/etc/tcgp/internal-mtls",
                "readOnly": True,
            },
            data_container["volumeMounts"],
        )
        data_volumes = {
            volume["name"]: volume
            for volume in data_deployment["spec"]["template"]["spec"]["volumes"]
        }
        data_secret = data_volumes["internal-mtls"]["secret"]
        self.assertEqual(data_secret["secretName"], "tcgp-data-plane-internal-mtls")
        self.assertEqual(
            {item["key"]: item["path"] for item in data_secret["items"]},
            {
                "internal_mtls_ca": "internal_mtls_ca",
                "internal_data_plane_cert": "internal_data_plane_cert",
                "internal_data_plane_key": "internal_data_plane_key",
                "control_plane_api_key": "control_plane_api_key",
            },
        )
        data_policy = document(data, "NetworkPolicy", "tcgp-data-plane")["spec"]
        egress_ports = {
            (port["protocol"], port["port"])
            for rule in data_policy["egress"]
            for port in rule.get("ports", [])
        }
        self.assertIn(("TCP", 8443), egress_ports)

    def test_internal_mtls_guards(self) -> None:
        base = valid_settings("data-plane")
        without_url = tuple(
            (key, value) for key, value in base if key != "internalMtls.controlPlaneURL"
        )
        self.expect_failure("data-plane", "internalMtls.controlPlaneURL", settings=without_url)
        self.expect_failure(
            "data-plane",
            "必须使用 HTTPS",
            settings=base
            + (("internalMtls.controlPlaneURL", "http://control-plane:8443"),),
        )
        self.expect_failure(
            "control-plane",
            "internalMtls.existingSecret",
            settings=valid_settings("control-plane")
            + (("internalMtls.existingSecret", ""),),
        )
        self.expect_failure(
            "control-plane",
            "必须启用 internalMtls",
            settings=valid_settings("control-plane")
            + (("internalMtls.enabled", "false"),),
        )
        self.expect_failure(
            "data-plane",
            "必须启用 internalMtls",
            settings=base + (("internalMtls.enabled", "false"),),
        )
        self.expect_failure(
            "frontend",
            "internalMtls 仅适用于",
            settings=valid_settings("frontend")
            + (
                ("internalMtls.enabled", "true"),
                ("internalMtls.existingSecret", "tcgp-frontend-internal-mtls"),
            ),
        )

    def test_staging_disables_internal_mtls(self) -> None:
        for role in ("control-plane", "data-plane"):
            with self.subTest(role=role):
                config = document(
                    self.staging[role], "ConfigMap", f"tcgp-{role}-config"
                )["data"]
                self.assertNotEqual(
                    config.get("TCGP_SECURITY_INTERNAL_MTLS_ENABLED"), "true"
                )
                self.assertNotIn(
                    "internal-mtls",
                    [port["name"] for port in document(
                        self.staging[role], "Service", f"tcgp-{role}"
                    )["spec"]["ports"]],
                )

    def test_staging_uses_same_namespace_service_discovery(self) -> None:
        config = document(
            self.staging["control-plane"], "ConfigMap", "tcgp-control-plane-config"
        )
        self.assertEqual(config["data"]["DATA_PLANE_URL"], "http://tcgp-data-plane:8081")
        self.expect_failure(
            "control-plane",
            "单集群 staging",
            overlays=("staging-control-plane.yaml",),
            settings=valid_settings("control-plane", include_url=False)
            + (("config.DATA_PLANE_URL", ""),),
        )

    def test_network_policies_include_required_egress_and_syslog_ingress(self) -> None:
        required_ports = {
            "control-plane": {53, 443, 5432},
            "data-plane": {22, 53, 443, 830, 5432, 8443, 9092, 9093},
            "frontend": {53, 8080},
        }
        for role in ROLES:
            with self.subTest(role=role):
                policy = document(
                    self.production[role], "NetworkPolicy", f"tcgp-{role}"
                )["spec"]
                self.assertEqual(set(policy["policyTypes"]), {"Ingress", "Egress"})
                self.assertTrue(policy["egress"])
                ports = {
                    port["port"]
                    for rule in policy["egress"]
                    for port in rule.get("ports", [])
                }
                self.assertTrue(required_ports[role].issubset(ports), ports)
                self.assertTrue(all(rule.get("to") for rule in policy["egress"]))
        data_policy = document(
            self.production["data-plane"], "NetworkPolicy", "tcgp-data-plane"
        )["spec"]
        syslog = {
            (port["port"], port["protocol"])
            for rule in data_policy["ingress"]
            for port in rule.get("ports", [])
        }
        # G2-08 / NFR-SEC：生产基线默认关闭明文 Syslog 5514，需按环境显式启用 TLS 6514。
        self.assertNotIn((5514, "TCP"), syslog)
        self.assertNotIn((5514, "UDP"), syslog)
        prod_values = Path(
            "deploy/helm/tcgp/values/region-data-plane.yaml"
        ).read_text(encoding="utf-8")
        self.assertIn('INGEST_SYSLOG_TCP_ADDR: ""', prod_values)
        self.assertIn('INGEST_SYSLOG_UDP_ADDR: ""', prod_values)
        self.assertNotIn('INGEST_SYSLOG_TCP_ADDR: ":5514"', prod_values)

    def test_staging_control_plane_egress_allows_same_namespace_data_plane(self) -> None:
        policy = document(
            self.staging["control-plane"], "NetworkPolicy", "tcgp-control-plane"
        )["spec"]
        data_plane_rules = [
            rule
            for rule in policy["egress"]
            if any(
                peer.get("podSelector", {}).get("matchLabels", {}).get("tcgp.io/role") == "data-plane"
                for peer in rule.get("to", [])
            )
        ]
        self.assertTrue(data_plane_rules, "staging 控制面 egress 必须放行同命名空间区域数据面")
        ports = {
            (port["protocol"], port["port"])
            for rule in data_plane_rules
            for port in rule.get("ports", [])
        }
        self.assertIn(("TCP", 8081), ports)

    def test_production_empty_egress_fails_for_each_role(self) -> None:
        for role in ROLES:
            with self.subTest(role=role):
                self.expect_failure(
                    role,
                    "NetworkPolicy 必须显式配置必要 egress",
                    settings=valid_settings(role) + (("networkPolicy.egress", "null"),),
                )

    def test_hpa_pdb_and_topology_positive_cases(self) -> None:
        for role in ROLES:
            with self.subTest(role=role):
                documents = self.production[role]
                hpa = document(documents, "HorizontalPodAutoscaler", f"tcgp-{role}")
                metric_types = {metric["type"] for metric in hpa["spec"]["metrics"]}
                self.assertIn("Resource", metric_types)
                if role != "frontend":
                    self.assertIn("External", metric_types)
                pdb = document(documents, "PodDisruptionBudget", f"tcgp-{role}")
                self.assertEqual(
                    pdb["spec"]["selector"]["matchLabels"]["tcgp.io/component"],
                    "application",
                )
                deployment = document(documents, "Deployment", f"tcgp-{role}")
                self.assertTrue(deployment["spec"]["template"]["spec"]["topologySpreadConstraints"])

    def test_backend_hpa_requires_business_metrics(self) -> None:
        for role in ("control-plane", "data-plane"):
            with self.subTest(role=role):
                self.expect_failure(
                    role,
                    "业务指标",
                    settings=valid_settings(role) + (("autoscaling.metrics", "null"),),
                )

    def test_production_hpa_requires_pdb_and_spread_constraints(self) -> None:
        for role in ROLES:
            with self.subTest(role=role, gate="pdb"):
                self.expect_failure(
                    role,
                    "必须同时启用 PDB",
                    settings=valid_settings(role)
                    + (("podDisruptionBudget.enabled", "false"),),
                )
            with self.subTest(role=role, gate="topology"):
                self.expect_failure(
                    role,
                    "topologySpreadConstraints",
                    settings=valid_settings(role)
                    + (("topologySpreadConstraints", "null"),),
                )

    def test_staging_is_single_replica_and_mounts_synthetic_rules(self) -> None:
        for role in ROLES:
            with self.subTest(role=role):
                documents = self.staging[role]
                self.assertFalse(any(item.get("kind") == "HorizontalPodAutoscaler" for item in documents))
                self.assertFalse(any(item.get("kind") == "PodDisruptionBudget" for item in documents))
                deployment = document(documents, "Deployment", f"tcgp-{role}")
                self.assertEqual(deployment["spec"]["replicas"], 1)
        data_deployment = document(
            self.staging["data-plane"], "Deployment", "tcgp-data-plane"
        )
        container = data_deployment["spec"]["template"]["spec"]["containers"][0]
        env = {item["name"]: item["value"] for item in container["env"]}
        self.assertEqual(env["DEMO_MODE"], "false")
        self.assertIn(
            {"name": "detection-rules", "mountPath": "/etc/tcgp/rules", "readOnly": True},
            container["volumeMounts"],
        )
        rules = document(
            self.staging["data-plane"], "ConfigMap", "tcgp-data-plane-detection-rules"
        )
        self.assertIn("R-STAGING-001.json", rules["data"])
        frontend = document(self.staging["frontend"], "Ingress", "tcgp-frontend")
        self.assertEqual(frontend["spec"]["rules"][0]["host"], "staging.tcgp.example.com")

    def test_release_scripts_fail_before_cluster_access(self) -> None:
        environment = os.environ.copy()
        environment.update(
            {
                "CONTROL_DIGEST": "latest",
                "DATA_DIGEST": DIGESTS["data-plane"],
                "FRONTEND_DIGEST": DIGESTS["frontend"],
                "FLYWAY_DIGEST": FLYWAY_DIGEST,
                "INTERNAL_CONTROL_PLANE_URL": INTERNAL_CONTROL_PLANE_URL,
            }
        )
        result = subprocess.run(
            ["bash", str(ROOT / "scripts/release/deploy-staging.sh")],
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("CONTROL_DIGEST", result.stderr)

        environment.update({"KUBE_CONTEXT": "unused", "REGION_ID": "region-test", "DATA_DIGEST": "latest"})
        result = subprocess.run(
            ["bash", str(ROOT / "scripts/release/rollout-region.sh")],
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("DATA_DIGEST", result.stderr)

        environment.update(
            {
                "KUBE_CONTEXT": "unused",
                "REGION_ID": "region-test",
                "DATA_DIGEST": DIGESTS["data-plane"],
            }
        )
        environment.pop("INTERNAL_CONTROL_PLANE_URL", None)
        result = subprocess.run(
            ["bash", str(ROOT / "scripts/release/rollout-region.sh")],
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("INTERNAL_CONTROL_PLANE_URL 必填", result.stderr)

        environment.update(
            {
                "CONTROL_BASE": "http://127.0.0.1:18080",
                "DATA_BASE": "http://127.0.0.1:18081",
            }
        )
        environment.pop("WEB_BASE_URL", None)
        result = subprocess.run(
            ["bash", str(ROOT / "scripts/release/smoke-staging.sh")],
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("WEB_BASE_URL 必填", result.stderr)

    def test_argocd_uses_release_sha_and_all_required_parameters(self) -> None:
        center = yaml.safe_load((ROOT / "deploy/argocd/application-center.yaml").read_text())
        self.assertEqual(len(center["spec"]["sources"]), 2)
        for source in center["spec"]["sources"]:
            self.assertEqual(source["targetRevision"], "__RELEASE_COMMIT_SHA__")
        control_parameters = {
            item["name"]: item["value"]
            for item in center["spec"]["sources"][0]["helm"]["parameters"]
        }
        self.assertEqual(control_parameters["image.digest"], "__CONTROL_PLANE_DIGEST__")
        self.assertEqual(control_parameters["migrations.image.digest"], "__FLYWAY_DIGEST__")
        self.assertEqual(
            control_parameters["config.DATA_PLANE_URL"], "__REGION_DATA_PLANE_HTTPS_URL__"
        )
        frontend_parameters = {
            item["name"]: item["value"]
            for item in center["spec"]["sources"][1]["helm"]["parameters"]
        }
        self.assertEqual(frontend_parameters["image.digest"], "__FRONTEND_DIGEST__")
        region = yaml.safe_load(
            (ROOT / "deploy/argocd/application-region-template.yaml").read_text()
        )
        self.assertEqual(region["spec"]["source"]["targetRevision"], "__RELEASE_COMMIT_SHA__")
        region_parameters = {
            item["name"]: item["value"]
            for item in region["spec"]["source"]["helm"]["parameters"]
        }
        self.assertEqual(region_parameters["image.digest"], "__DATA_PLANE_DIGEST__")
        self.assertEqual(region_parameters["migrations.image.digest"], "__FLYWAY_DIGEST__")
        self.assertEqual(
            region_parameters["internalMtls.controlPlaneURL"],
            "__INTERNAL_CONTROL_PLANE_URL__",
        )

    def resolve_release_tag(self, **env: str) -> subprocess.CompletedProcess[str]:
        environment = {"PATH": os.environ["PATH"], **env}
        return subprocess.run(
            ["bash", str(ROOT / "scripts/release/resolve-release-tag.sh")],
            env=environment,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_release_tag_resolver_cases(self) -> None:
        cases = [
            (
                {
                    "EVENT_NAME": "push",
                    "RELEASE_CREATED": "true",
                    "RELEASE_PLEASE_TAG": "v0.6.0",
                },
                "should_publish=true\ntag=v0.6.0\n",
            ),
            (
                {"EVENT_NAME": "push", "RELEASE_CREATED": "false"},
                "should_publish=false\ntag=\n",
            ),
            (
                {"EVENT_NAME": "release", "RELEASE_EVENT_TAG": "v0.6.1"},
                "should_publish=true\ntag=v0.6.1\n",
            ),
            (
                {"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": "v0.6.2-rc.1"},
                "should_publish=true\ntag=v0.6.2-rc.1\n",
            ),
        ]
        for environment, expected in cases:
            with self.subTest(environment=environment):
                result = self.resolve_release_tag(**environment)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(result.stdout, expected)

        failures = [
            {"EVENT_NAME": "workflow_dispatch"},
            {"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": "latest"},
            {"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": "../v1.0.0"},
            {"EVENT_NAME": "release"},
            {"EVENT_NAME": "push", "RELEASE_CREATED": "true"},
            {"EVENT_NAME": "push", "RELEASE_CREATED": "true", "RELEASE_PLEASE_TAG": "v1.0.0\ninjected"},
        ]
        for environment in failures:
            with self.subTest(environment=environment):
                result = self.resolve_release_tag(**environment)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("FAIL:", result.stderr)

        with tempfile.TemporaryDirectory() as tmp:
            output = Path(tmp) / "github-output"
            environment = {
                "PATH": os.environ["PATH"],
                "EVENT_NAME": "workflow_dispatch",
                "INPUT_TAG": "v0.6.3",
                "GITHUB_OUTPUT": str(output),
            }
            result = subprocess.run(
                ["bash", str(ROOT / "scripts/release/resolve-release-tag.sh")],
                env=environment,
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(result.stdout, "")
            self.assertEqual(
                output.read_text(encoding="utf-8"),
                "should_publish=true\ntag=v0.6.3\n",
            )

    def test_scheduled_vulnerability_sla_workflow_can_read_dependabot_alerts(
        self,
    ) -> None:
        workflow = yaml.safe_load(
            (ROOT / ".github/workflows/vulnerability-sla.yml").read_text(
                encoding="utf-8"
            )
        )
        permissions = workflow.get("permissions") or {}
        self.assertEqual(permissions.get("contents"), "read")
        self.assertEqual(permissions.get("vulnerability-alerts"), "read")

    def test_release_workflow_auto_enters_prod_approval_after_release_please(self) -> None:
        workflow = yaml.safe_load(
            (ROOT / ".github/workflows/release.yml").read_text(encoding="utf-8")
        )
        triggers = workflow.get("on") or workflow.get(True)
        self.assertIn("push", triggers)
        self.assertIn("release", triggers)
        self.assertIn("workflow_dispatch", triggers)

        jobs = workflow["jobs"]
        release_please = jobs["release-please"]
        self.assertEqual(
            release_please["outputs"]["release_created"],
            "${{ steps.release.outputs.release_created }}",
        )
        self.assertEqual(
            release_please["outputs"]["tag_name"],
            "${{ steps.release.outputs.tag_name }}",
        )

        release_meta = jobs["release-meta"]
        self.assertIn("release-please", release_meta["needs"])
        self.assertEqual(release_meta["if"], "always()")
        self.assertEqual(
            release_meta["outputs"]["should_publish"],
            "${{ steps.resolve.outputs.should_publish }}",
        )
        resolve_steps = [
            step for step in release_meta["steps"] if step.get("id") == "resolve"
        ]
        self.assertEqual(len(resolve_steps), 1)
        self.assertIn(
            "scripts/release/resolve-release-tag.sh",
            resolve_steps[0]["run"],
        )

        approval = jobs["approval"]
        self.assertEqual(set(approval["needs"]), {"release-meta", "vulnerability-sla"})
        self.assertEqual(approval["environment"], "prod")
        self.assertIn(
            "needs.release-meta.outputs.should_publish == 'true'",
            approval["if"],
        )
        self.assertIn("!cancelled()", approval["if"])
        self.assertIn("needs.vulnerability-sla.result == 'success'", approval["if"])
        vuln_sla = jobs["vulnerability-sla"]
        self.assertIn("release-meta", vuln_sla["needs"])
        self.assertIn("!cancelled()", vuln_sla["if"])
        self.assertEqual(vuln_sla["permissions"].get("contents"), "read")
        self.assertEqual(
            vuln_sla["permissions"].get("vulnerability-alerts"), "read"
        )
        self.assertIn("scripts/security/vuln_sla.py", str(vuln_sla["steps"]))

        for name in ("publish-images", "publish-frontend", "publish-chart"):
            with self.subTest(job=name):
                job = jobs[name]
                self.assertEqual(set(job["needs"]), {"release-meta", "approval"})
                self.assertIn(
                    "needs.release-meta.outputs.should_publish == 'true'", job["if"]
                )
                self.assertIn("!cancelled()", job["if"])
                self.assertIn("needs.approval.result == 'success'", job["if"])
                self.assertEqual(
                    job["env"]["TAG"], "${{ needs.release-meta.outputs.tag }}"
                )
                checkout = next(
                    step
                    for step in job["steps"]
                    if str(step.get("uses", "")).startswith("actions/checkout")
                )
                self.assertEqual(
                    checkout["with"]["ref"], "${{ needs.release-meta.outputs.tag }}"
                )

        finalize = jobs["finalize-release"]
        self.assertIn("release-meta", finalize["needs"])
        self.assertIn("!cancelled()", finalize["if"])
        for name in ("publish-images", "publish-frontend", "publish-chart"):
            self.assertIn(name, finalize["needs"])
            self.assertIn(f"needs.{name}.result == 'success'", finalize["if"])
        self.assertEqual(
            finalize["env"]["TAG"], "${{ needs.release-meta.outputs.tag }}"
        )

    def test_service_monitor_disabled_by_default_and_role_specific_endpoints(self) -> None:
        for role in ROLES:
            with self.subTest(role=role):
                self.assertFalse(
                    any(doc.get("kind") == "ServiceMonitor" for doc in self.production[role]),
                    "生产基线默认不启用 ServiceMonitor，避免目标集群未装 CRD 时阻断同步",
                )

        control = render(
            "control-plane",
            settings=valid_settings("control-plane")
            + (
                ("serviceMonitor.enabled", "true"),
                ("serviceMonitor.additionalLabels.release", "monitoring"),
                ("serviceMonitor.interval", "15s"),
                ("serviceMonitor.scrapeTimeout", "5s"),
            ),
        )
        monitor = document(control, "ServiceMonitor", "tcgp-control-plane")
        self.assertEqual(monitor["apiVersion"], "monitoring.coreos.com/v1")
        self.assertEqual(monitor["metadata"]["labels"]["release"], "monitoring")
        self.assertEqual(monitor["metadata"]["labels"]["tcgp.io/role"], "control-plane")
        service = document(control, "Service", "tcgp-control-plane")
        self.assertEqual(
            monitor["spec"]["selector"]["matchLabels"], service["spec"]["selector"]
        )
        self.assertEqual(monitor["spec"]["namespaceSelector"]["matchNames"], ["tcgp"])
        endpoint = monitor["spec"]["endpoints"][0]
        self.assertEqual(endpoint["port"], "http")
        self.assertEqual(endpoint["path"], "/actuator/prometheus")
        self.assertEqual(endpoint["scheme"], "http")
        self.assertEqual(endpoint["interval"], "15s")
        self.assertEqual(endpoint["scrapeTimeout"], "5s")

        data = render(
            "data-plane",
            settings=valid_settings("data-plane")
            + (("serviceMonitor.enabled", "true"),),
        )
        data_endpoint = document(data, "ServiceMonitor", "tcgp-data-plane")["spec"]["endpoints"][0]
        self.assertEqual(data_endpoint["path"], "/metrics")

        custom = render(
            "control-plane",
            settings=valid_settings("control-plane")
            + (
                ("serviceMonitor.enabled", "true"),
                ("serviceMonitor.path", "/custom-metrics"),
                ("serviceMonitor.relabelings[0].targetLabel", "cluster"),
                ("serviceMonitor.relabelings[0].replacement", "center"),
            ),
        )
        custom_endpoint = document(custom, "ServiceMonitor", "tcgp-control-plane")["spec"]["endpoints"][0]
        self.assertEqual(custom_endpoint["path"], "/custom-metrics")
        self.assertEqual(
            custom_endpoint["relabelings"][0],
            {"targetLabel": "cluster", "replacement": "center"},
        )

        self.expect_failure(
            "frontend",
            "frontend 不提供指标端点",
            settings=valid_settings("frontend") + (("serviceMonitor.enabled", "true"),),
        )
        self.expect_failure(
            "control-plane",
            "serviceMonitor.interval 不能为空",
            settings=valid_settings("control-plane")
            + (
                ("serviceMonitor.enabled", "true"),
                ("serviceMonitor.interval", ""),
            ),
        )

    def test_production_preflight_script_static_and_cluster_guard(self) -> None:
        script = ROOT / "scripts/release/preflight-production.sh"
        self.assertTrue(script.is_file())
        digests = {
            "CONTROL_DIGEST": DIGESTS["control-plane"],
            "DATA_DIGEST": DIGESTS["data-plane"],
            "FRONTEND_DIGEST": DIGESTS["frontend"],
            "FLYWAY_DIGEST": FLYWAY_DIGEST,
        }
        env = os.environ.copy()
        env.update(digests)
        env["HELM_BIN"] = HELM
        env["CHECK_CLUSTER"] = "0"
        static = subprocess.run(
            ["bash", str(script)], cwd=ROOT, env=env, text=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertEqual(static.returncode, 0, static.stderr)
        self.assertIn("静态渲染与生产约束检查通过", static.stdout)
        self.assertIn("SKIP: 目标集群检查", static.stdout)

        missing = env.copy()
        missing.pop("DATA_DIGEST")
        failed = subprocess.run(
            ["bash", str(script)], cwd=ROOT, env=missing, text=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertNotEqual(failed.returncode, 0)
        self.assertIn("DATA_DIGEST 必填", failed.stderr)

        guard = env.copy()
        guard["CHECK_CLUSTER"] = "1"
        guard.pop("KUBE_CONTEXT", None)
        cluster = subprocess.run(
            ["bash", str(script)], cwd=ROOT, env=guard, text=True,
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
        )
        self.assertNotEqual(cluster.returncode, 0)
        self.assertIn("KUBE_CONTEXT 必填", cluster.stderr)

    def test_production_preflight_cluster_checks_with_fake_kubectl(self) -> None:
        script = ROOT / "scripts/release/preflight-production.sh"
        digests = {
            "CONTROL_DIGEST": DIGESTS["control-plane"],
            "DATA_DIGEST": DIGESTS["data-plane"],
            "FRONTEND_DIGEST": DIGESTS["frontend"],
            "FLYWAY_DIGEST": FLYWAY_DIGEST,
        }
        with tempfile.TemporaryDirectory() as directory:
            bin_dir = Path(directory) / "bin"
            bin_dir.mkdir()
            kubectl = bin_dir / "kubectl"
            kubectl.write_text(
                """#!/usr/bin/env bash
set -euo pipefail
while [[ $# -gt 0 ]]; do
  case "$1" in
    --context|-n) shift 2 ;;
    *) break ;;
  esac
done
case "$1 $2" in
  "config get-contexts") exit 0 ;;
  "get namespace"|"get ingressclass"|"get clusterissuer"|"get crd") exit 0 ;;
  "get secret")
    name="$3"
    case "$name" in
      tcgp-control-plane-secrets)
        keys=$'CONTROL_PLANE_DB_URL\\nCONTROL_PLANE_DB_USERNAME\\nCONTROL_PLANE_DB_PASSWORD\\nAUTH_OIDC_CLIENT_SECRET' ;;
      tcgp-control-plane-db-migrations|tcgp-region-db-migrations)
        keys=$'FLYWAY_URL\\nFLYWAY_USER\\nFLYWAY_PASSWORD' ;;
      tcgp-data-plane-secrets)
        keys=$'POSTGRES_DSN\\nKAFKA_BROKERS\\nDETECTION_IDENTITY_PEPPER\\nL3_VAULT_TOKEN' ;;
      tcgp-control-plane-internal-mtls)
        keys=$'internal_mtls_ca\\ninternal_control_plane_cert\\ninternal_control_plane_key' ;;
      tcgp-data-plane-internal-mtls)
        keys=$'internal_mtls_ca\\ninternal_data_plane_cert\\ninternal_data_plane_key\\ncontrol_plane_api_key' ;;
      *) exit 1 ;;
    esac
    if [[ -n "${MOCK_MISSING_SECRET_KEY:-}" ]]; then
      keys="$(grep -vxF "${MOCK_MISSING_SECRET_KEY}" <<<"${keys}" || true)"
    fi
    printf '%s\\n' "${keys}"
    ;;
  *) exit 1 ;;
esac
""",
                encoding="utf-8",
            )
            kubectl.chmod(kubectl.stat().st_mode | 0o111)
            env = os.environ.copy()
            env.update(digests)
            env["HELM_BIN"] = HELM
            env["PATH"] = f"{bin_dir}{os.pathsep}{env.get('PATH', '')}"
            env.update(
                {
                    "CHECK_CLUSTER": "1",
                    "KUBE_CONTEXT": "fake-prod",
                    "NAMESPACE": "tcgp",
                    "REQUIRE_SERVICEMONITOR": "1",
                }
            )
            ok = subprocess.run(
                ["bash", str(script)], cwd=ROOT, env=env, text=True,
                stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
            )
            self.assertEqual(ok.returncode, 0, ok.stderr + ok.stdout)
            self.assertIn("preflight-production: PASS（静态 + 目标集群只读前置检查", ok.stdout)
            self.assertIn("Secret tcgp-data-plane-secrets 键齐全", ok.stdout)
            self.assertIn("Secret tcgp-control-plane-internal-mtls 键齐全", ok.stdout)
            self.assertIn("Secret tcgp-data-plane-internal-mtls 键齐全", ok.stdout)
            self.assertIn("Prometheus Operator ServiceMonitor CRD 存在", ok.stdout)

            failed_env = env.copy()
            failed_env["MOCK_MISSING_SECRET_KEY"] = "FLYWAY_USER"
            failed = subprocess.run(
                ["bash", str(script)], cwd=ROOT, env=failed_env, text=True,
                stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False,
            )
            self.assertNotEqual(failed.returncode, 0)
            self.assertIn("缺少键：FLYWAY_USER", failed.stderr)

    def test_algorithm_role_renders_service_probes_registry_and_training_cronjob(self) -> None:
        """G-09/FR-AI-01~03：algorithm 角色默认部署、探针、持久注册表与每日离线训练 CronJob。"""
        documents = render("algorithm", settings=valid_settings("algorithm"))
        deployment = document(documents, "Deployment", "tcgp-algorithm")
        pod_spec = deployment["spec"]["template"]["spec"]
        self.assertEqual(deployment["spec"]["replicas"], 2)
        self.assertEqual(deployment["spec"]["template"]["metadata"]["labels"]["tcgp.io/role"], "algorithm")
        container = pod_spec["containers"][0]
        self.assertEqual(container["image"], f"ghcr.io/pinglife80/tcgp-algorithm@{DIGESTS['algorithm']}")
        self.assertEqual(container["readinessProbe"]["httpGet"]["path"], "/api/v1/health")
        self.assertEqual(container["livenessProbe"]["httpGet"]["path"], "/api/v1/health")
        self.assertEqual(container["readinessProbe"]["httpGet"]["port"], "http")
        self.assertTrue(pod_spec["securityContext"]["runAsNonRoot"])
        self.assertTrue(container["securityContext"]["readOnlyRootFilesystem"])
        env_from = container["envFrom"]
        self.assertIn(
            {"configMapRef": {"name": "tcgp-algorithm-config"}},
            env_from,
        )
        self.assertIn({"secretRef": {"name": "tcgp-algorithm-secrets"}}, env_from)
        config = document(documents, "ConfigMap", "tcgp-algorithm-config")["data"]
        self.assertEqual(config["BEHAVIOR_REGISTRY_DIR"], "/var/lib/tcgp/algorithm/registry")
        self.assertEqual(config["BEHAVIOR_MODEL_NAME"], "behavior-baseline")
        self.assertEqual(config["BEHAVIOR_TIMEOUT_MS"], "100")
        self.assertIn(
            {"name": "algorithm-registry", "mountPath": "/var/lib/tcgp/algorithm"},
            container["volumeMounts"],
        )
        registry_volume = next(
            volume for volume in pod_spec["volumes"] if volume["name"] == "algorithm-registry"
        )
        self.assertEqual(
            registry_volume["persistentVolumeClaim"]["claimName"], "tcgp-algorithm-registry"
        )
        service = document(documents, "Service", "tcgp-algorithm")
        self.assertEqual(service["spec"]["ports"][0]["port"], 8082)

        cronjob = document(documents, "CronJob", "tcgp-algorithm-training")
        self.assertEqual(cronjob["spec"]["schedule"], "0 2 * * *")
        self.assertEqual(cronjob["spec"]["concurrencyPolicy"], "Forbid")
        job_spec = cronjob["spec"]["jobTemplate"]["spec"]
        self.assertEqual(job_spec["backoffLimit"], 1)
        job_pod = job_spec["template"]["spec"]
        self.assertEqual(job_pod["restartPolicy"], "OnFailure")
        training_container = job_pod["containers"][0]
        self.assertEqual(
            training_container["image"], f"ghcr.io/pinglife80/tcgp-algorithm@{DIGESTS['algorithm']}"
        )
        self.assertEqual(
            training_container["command"],
            [
                "python",
                "-m",
                "tcgp_algorithm.trainer",
                "--input",
                "/etc/tcgp/training/training-config.json",
            ],
        )
        self.assertTrue(training_container["securityContext"]["readOnlyRootFilesystem"])
        training_env = {
            item["name"]: item["value"] for item in training_container.get("env", [])
        }
        self.assertEqual(
            training_env["BEHAVIOR_REGISTRY_DIR"], "/var/lib/tcgp/algorithm/registry"
        )
        self.assertIn({"secretRef": {"name": "tcgp-algorithm-secrets"}}, training_container["envFrom"])
        config_volume = next(
            volume for volume in job_pod["volumes"] if volume["name"] == "training-config"
        )
        self.assertEqual(config_volume["configMap"]["name"], "tcgp-algorithm-training")

        # 数据面生产基线默认启用行为模型，并保持 100ms 超时与默认仅告警。
        data_config = document(
            self.production["data-plane"], "ConfigMap", "tcgp-data-plane-config"
        )["data"]
        self.assertEqual(data_config["BEHAVIOR_BASELINE_URL"], "http://tcgp-algorithm:8082")
        self.assertEqual(data_config["BEHAVIOR_TIMEOUT"], "100ms")
        self.assertEqual(data_config["AUTO_BLOCK_BEHAVIOR_ANOMALY"], "false")

    def test_algorithm_optional_drift_cronjob_renders_only_when_enabled(self) -> None:
        """G2-21：漂移评估 CronJob 默认关闭，显式开启后渲染读取 ConfigMap 的定时任务。"""
        default_documents = render("algorithm", settings=valid_settings("algorithm"))
        self.assertFalse(
            any(
                doc.get("kind") == "CronJob" and doc.get("metadata", {}).get("name") == "tcgp-algorithm-drift"
                for doc in default_documents
            )
        )
        documents = render(
            "algorithm",
            settings=valid_settings("algorithm") + (("drift.enabled", "true"),),
        )
        cronjob = document(documents, "CronJob", "tcgp-algorithm-drift")
        self.assertEqual(cronjob["spec"]["schedule"], "0 3 * * *")
        pod_spec = cronjob["spec"]["jobTemplate"]["spec"]["template"]["spec"]
        container = pod_spec["containers"][0]
        self.assertEqual(
            container["command"],
            [
                "python",
                "-m",
                "tcgp_algorithm.drift",
                "--input",
                "/etc/tcgp/drift/drift-config.json",
            ],
        )
        drift_volume = next(
            volume for volume in pod_spec["volumes"] if volume["name"] == "drift-config"
        )
        self.assertEqual(drift_volume["configMap"]["name"], "tcgp-algorithm-drift")

    def test_algorithm_role_guards_production_requirements(self) -> None:
        """G-09：algorithm 缺失签名密钥/持久卷/非法迁移或指标配置必须渲染失败。"""
        base = valid_settings("algorithm")
        self.expect_failure(
            "algorithm",
            "必须配置 existingSecret",
            settings=base + (("existingSecret", ""),),
        )
        self.expect_failure(
            "algorithm",
            "必须配置 registry.existingClaim",
            settings=base + (("registry.existingClaim", ""),),
        )
        self.expect_failure(
            "algorithm",
            "不得启用数据库迁移",
            settings=base
            + (
                ("migrations.enabled", "true"),
                ("migrations.image.digest", FLYWAY_DIGEST),
            ),
        )
        self.expect_failure(
            "algorithm",
            "不提供指标端点",
            settings=base + (("serviceMonitor.enabled", "true"),),
        )
        self.expect_failure(
            "algorithm",
            "启用 training 必须配置 training.existingConfigMap",
            settings=base + (("training.existingConfigMap", ""),),
        )
        self.expect_failure(
            "data-plane",
            "training 仅适用于 algorithm",
            settings=valid_settings("data-plane") + (("training.enabled", "true"),),
        )

    def test_release_entrypoints_use_roles_and_complete_smoke(self) -> None:
        deploy = (ROOT / "scripts/release/deploy-staging.sh").read_text()
        for role in ROLES:
            self.assertIn(f"staging-{role}.yaml", deploy)
        self.assertIn(" template ", deploy)
        smoke = (ROOT / "scripts/release/smoke-staging.sh").read_text()
        self.assertIn("smoke", smoke)
        self.assertNotIn("make -C", smoke)
        for script in (
            "tests/e2e/staging-journey.sh",
            "tests/e2e/staging-auth.sh",
            "tests/e2e/staging-web.sh",
            "tests/e2e/staging-recovery.sh",
        ):
            self.assertIn(script, smoke)
            self.assertTrue((ROOT / script).is_file(), script)
        self.assertNotIn("SKIP", smoke)
        region = (ROOT / "scripts/release/rollout-region.sh").read_text()
        self.assertIn("region-data-plane.yaml", region)
        self.assertNotIn("tcgp-control-plane", region)
        self.assertNotIn("CONTROL_DIGEST", region)


if __name__ == "__main__":
    unittest.main(verbosity=2)
