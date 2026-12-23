#!/usr/bin/env python3
"""M3-01 本地多区域开发拓扑静态渲染回归（不访问集群）。"""

from __future__ import annotations

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest
import yaml


ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/release/m3-local-multi-region.sh"
HELM = os.environ.get("HELM_BIN", "helm")
REGION_IDS = (
    "22222222-2222-4222-8222-222222222222",
    "33333333-3333-4333-8333-333333333333",
    "77777777-7777-4777-8777-777777777777",
)


def documents(path: Path) -> list[dict]:
    return [doc for doc in yaml.safe_load_all(path.read_text(encoding="utf-8")) if doc]


def find(docs: list[dict], kind: str, name: str) -> dict:
    for doc in docs:
        if doc.get("kind") == kind and doc.get("metadata", {}).get("name") == name:
            return doc
    raise AssertionError(f"缺少 {kind}/{name}")


class M3MultiRegionRenderTest(unittest.TestCase):
    def setUp(self) -> None:
        if not shutil.which(HELM):
            self.skipTest(f"缺少 helm：{HELM}")
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.out = Path(self.temp.name)
        subprocess.run(
            ["bash", str(SCRIPT)],
            check=True,
            env={**os.environ, "OUT_DIR": str(self.out)},
            capture_output=True,
            text=True,
        )

    def test_center_and_three_regions_render_with_isolated_topology(self) -> None:
        for name in (
            "center-control-plane.yaml",
            "center-frontend.yaml",
            "region-east.yaml",
            "region-north.yaml",
            "region-south.yaml",
        ):
            self.assertTrue((self.out / name).is_file(), f"缺少渲染产物 {name}")

        center = documents(self.out / "center-control-plane.yaml")
        center_config = find(
            center, "ConfigMap", "tcgp-control-plane-config"
        )["data"]
        routes = center_config["REGION_DATA_PLANE_ROUTES"]
        for region_id in REGION_IDS:
            self.assertIn(region_id, routes)
        self.assertEqual(center_config["SPRING_PROFILES_ACTIVE"], "demo")
        self.assertEqual(center_config["TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"], "true")
        center_np = find(center, "NetworkPolicy", "tcgp-control-plane")
        egress = center_np["spec"]["egress"]
        self.assertTrue(
            any(
                any(
                    "namespaceSelector" in peer
                    and "tcgp-region-east"
                    in str(peer["namespaceSelector"])
                    for peer in rule.get("to", [])
                )
                for rule in egress
            ),
            "中心 NetworkPolicy 必须放行到区域命名空间的数据面控制通道",
        )
        self.assertFalse(
            any(doc.get("kind") == "Deployment" and doc["metadata"]["name"].endswith("tcgp-data-plane")
                for doc in center),
            "中心清单不得渲染区域数据面 Deployment",
        )

        region_kinds = ("east", "north", "south")
        for code, region_id in zip(region_kinds, REGION_IDS):
            docs = documents(self.out / f"region-{code}.yaml")
            deployment = find(docs, "Deployment", "tcgp-data-plane")
            env = {item["name"]: item["value"] for item in deployment["spec"]["template"]["spec"]["containers"][0]["env"]}
            self.assertEqual(env["REGION_ID"], region_id)
            config = find(docs, "ConfigMap", "tcgp-data-plane-config")["data"]
            self.assertEqual(
                config["DETECTION_TENANT_ID"], "11111111-1111-4111-8111-111111111111"
            )
            self.assertEqual(config["L3_KMS_PROVIDER"], "fake")
            np = find(docs, "NetworkPolicy", "tcgp-data-plane")
            self.assertIn("tcgp-center", str(np["spec"]["ingress"]))
            self.assertFalse(
                any(doc.get("kind") == "Deployment" and doc["metadata"]["name"].endswith("tcgp-control-plane")
                    for doc in docs),
                "区域清单不得渲染中心控制面 Deployment",
            )


if __name__ == "__main__":
    unittest.main()
