import json
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parent / "security"))
import vuln_sla  # noqa: E402


def trivy_payload(*vulns):
    return {
        "Results": [
            {
                "Target": "lib/app.jar",
                "Vulnerabilities": list(vulns),
            }
        ]
    }


class VulnSlaTest(unittest.TestCase):
    def test_trivy_new_finding_within_sla_passes_and_persists_state(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            findings = root / "trivy.json"
            state = root / "state.json"
            report = root / "report.json"
            findings.write_text(
                json.dumps(
                    trivy_payload(
                        {
                            "VulnerabilityID": "CVE-2026-0001",
                            "Severity": "HIGH",
                            "PkgName": "lodash",
                            "FixedVersion": "4.17.21",
                            "PublishedDate": "2020-01-01T00:00:00Z",
                        }
                    )
                ),
                encoding="utf-8",
            )
            code = vuln_sla.main(
                [
                    "--input",
                    str(findings),
                    "--state",
                    str(state),
                    "--report",
                    str(report),
                    "--today",
                    "2026-12-26",
                ]
            )
            self.assertEqual(code, 0)
            saved = json.loads(state.read_text(encoding="utf-8"))
            self.assertEqual(saved, {"CVE-2026-0001:lib/app.jar:lodash": "2026-12-26"})
            data = json.loads(report.read_text(encoding="utf-8"))
            self.assertEqual(data["overdue_count"], 0)
            self.assertEqual(data["tracked"], 1)

    def test_overdue_high_vulnerability_fails(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            findings = root / "trivy.json"
            state = root / "state.json"
            findings.write_text(
                json.dumps(
                    trivy_payload(
                        {
                            "VulnerabilityID": "CVE-2026-0002",
                            "Severity": "CRITICAL",
                            "PkgName": "spring",
                            "PublishedDate": "2026-12-01T00:00:00Z",
                        }
                    )
                ),
                encoding="utf-8",
            )
            state.write_text(
                json.dumps({"CVE-2026-0002:lib/app.jar:spring": "2026-12-18"}),
                encoding="utf-8",
            )
            code = vuln_sla.main(
                [
                    "--input",
                    str(findings),
                    "--state",
                    str(state),
                    "--today",
                    "2026-12-26",
                    "--sla-days",
                    "7",
                ]
            )
            self.assertEqual(code, 1)

    def test_fixed_finding_clears_state_and_low_severity_ignored(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            findings = root / "alerts.json"
            state = root / "state.json"
            findings.write_text(
                json.dumps(
                    [
                        {
                            "created_at": "2026-12-20T00:00:00Z",
                            "security_advisory": {
                                "ghsa_id": "GHSA-aaaa",
                                "severity": "medium",
                            },
                            "dependency": {"package": {"name": "left-pad"}},
                            "security_vulnerability": {"first_patched_version": None},
                        }
                    ]
                ),
                encoding="utf-8",
            )
            state.write_text(json.dumps({"GHSA-old:pkg": "2026-01-01"}), encoding="utf-8")
            code = vuln_sla.main(
                [
                    "--input",
                    str(findings),
                    "--state",
                    str(state),
                    "--today",
                    "2026-12-26",
                ]
            )
            self.assertEqual(code, 0)
            self.assertEqual(json.loads(state.read_text(encoding="utf-8")), {})


if __name__ == "__main__":
    unittest.main()
