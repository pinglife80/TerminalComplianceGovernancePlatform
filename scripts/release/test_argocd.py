#!/usr/bin/env python3
"""Argo CD 金丝雀模板静态回归（G2-29 / NFR-MNT-03）。"""

from __future__ import annotations

from pathlib import Path
import unittest

import yaml

ROOT = Path(__file__).resolve().parents[2]
CANARY = ROOT / "deploy/argocd/rollout-canary-template.yaml"


class ArgocdCanaryTemplateTest(unittest.TestCase):
    def test_rollout_template_has_canary_analysis_and_auto_abort_inputs(self) -> None:
        documents = list(yaml.safe_load_all(CANARY.read_text(encoding="utf-8")))
        kinds = [document["kind"] for document in documents if document]
        self.assertEqual(kinds, ["Rollout", "AnalysisTemplate"])

        rollout = documents[0]
        canary = rollout["spec"]["strategy"]["canary"]
        self.assertIn("analysis", canary)
        self.assertIn("steps", canary)
        weights = [step["setWeight"] for step in canary["steps"] if "setWeight" in step]
        self.assertEqual(weights, [10, 30, 100])
        self.assertTrue(any("pause" in step for step in canary["steps"]))
        self.assertEqual(
            canary["analysis"]["templates"][0]["templateName"], "tcgp-canary-health"
        )

        analysis = documents[1]
        metrics = analysis["spec"]["metrics"]
        names = {metric["name"] for metric in metrics}
        self.assertEqual(names, {"error-rate", "detection-latency-p95"})
        for metric in metrics:
            self.assertIn("successCondition", metric)
            self.assertEqual(metric["failureLimit"], 1)
            self.assertIn("prometheus", metric["provider"])

        raw = CANARY.read_text(encoding="utf-8")
        self.assertNotIn(":latest", raw)
        self.assertIn("__IMAGE_DIGEST__", raw)
        self.assertNotIn("password", raw.lower())


if __name__ == "__main__":
    unittest.main()
