#!/usr/bin/env python3
"""Validate provider-neutral Terraform interface skeleton (STD-OPS-001 §6 / D1)."""
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[2]
TERRAFORM = ROOT / "infra" / "terraform"


class TerraformSkeletonTest(unittest.TestCase):
    def test_variables_and_outputs_exist_without_provider_binding(self):
        variables = (TERRAFORM / "variables.tf").read_text(encoding="utf-8")
        main = (TERRAFORM / "main.tf").read_text(encoding="utf-8")
        outputs = (TERRAFORM / "outputs.tf").read_text(encoding="utf-8")
        for name in [
            "deployment_mode",
            "region_ids",
            "database",
            "kafka",
            "object_storage",
            "kms",
            "kubernetes",
            "compose_hosts",
        ]:
            self.assertIn(f'variable "{name}"', variables)
        for name in [
            "topology_plan",
            "security_baseline",
            "endpoints",
            "infrastructure_contract",
        ]:
            self.assertIn(f'output "{name}"', outputs)
        self.assertIn("terraform_data", main)
        for path in TERRAFORM.glob("*.tf"):
            content = path.read_text(encoding="utf-8")
            self.assertNotRegex(content, r'provider\s+"(aws|azurerm|google|alicloud|tencentcloud|kubernetes)"')
            self.assertNotIn("AKIA", content)
            self.assertNotIn("L3_KMS_PROVIDER=fake", content.replace("禁止", ""))


if __name__ == "__main__":
    unittest.main()
