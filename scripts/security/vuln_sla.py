#!/usr/bin/env python3
"""高危/严重漏洞 7 天修复 SLA 度量与超期告警（NFR-SEC-02 / G-15）。

支持输入：
- Trivy JSON（`trivy fs|image --format json`）
- GitHub Dependabot alerts JSON（`gh api repos/<owner>/<repo>/dependabot/alerts`）
- 归一化列表（[{"id","severity","package","fixed_version","detected_at"}]）

首次发现日期记录在状态文件中（默认 `.artifacts/security/vuln-sla-state.json`）。
开放中的 HIGH/CRITICAL 漏洞超过 SLA 天数（默认 7 天）即视为超期，返回非零退出码并输出报告。
"""

from __future__ import annotations

import argparse
import json
import sys
from datetime import date, timedelta
from pathlib import Path
from typing import Any

TRACKED_SEVERITIES = {"HIGH", "CRITICAL"}


def parse_date(value: Any) -> date | None:
    if not value:
        return None
    text = str(value).strip()
    if len(text) < 10:
        return None
    try:
        return date.fromisoformat(text[:10])
    except ValueError:
        return None


def normalize_findings(payload: Any) -> list[dict[str, Any]]:
    findings: list[dict[str, Any]] = []

    def add(item: dict[str, Any]) -> None:
        severity = str(item.get("severity") or "").upper()
        if severity not in TRACKED_SEVERITIES:
            return
        vuln_id = str(item.get("id") or "").strip()
        if not vuln_id:
            return
        package = str(item.get("package") or "").strip()
        key = f"{vuln_id}:{package}"
        findings.append(
            {
                "key": key,
                "id": vuln_id,
                "package": package,
                "severity": severity,
                "fixed_version": item.get("fixed_version") or "",
                "detected_at": parse_date(item.get("detected_at") or item.get("created_at")),
                "source": item.get("source") or "",
            }
        )

    if isinstance(payload, dict) and isinstance(payload.get("Results"), list):
        for result in payload["Results"]:
            target = result.get("Target") or ""
            for vuln in result.get("Vulnerabilities") or []:
                add(
                    {
                        "id": vuln.get("VulnerabilityID"),
                        "severity": vuln.get("Severity"),
                        "package": f"{target}:{vuln.get('PkgName', '')}",
                        "fixed_version": vuln.get("FixedVersion") or "",
                        # Trivy 的 PublishedDate 是 CVE 公开时间而非本仓库首次发现时间，
                        # 统一以状态文件记录的首次扫描日为 SLA 起算点。
                        "detected_at": None,
                        "source": "trivy",
                    }
                )
        return findings

    if isinstance(payload, list):
        for entry in payload:
            if not isinstance(entry, dict):
                continue
            if "security_advisory" in entry:
                advisory = entry.get("security_advisory") or {}
                dependency = entry.get("dependency") or {}
                vulnerability = entry.get("security_vulnerability") or {}
                patched = (vulnerability.get("first_patched_version") or {}).get("identifier")
                add(
                    {
                        "id": advisory.get("ghsa_id") or advisory.get("cve_id"),
                        "severity": advisory.get("severity"),
                        "package": (dependency.get("package") or {}).get("name", ""),
                        "fixed_version": patched or "",
                        "detected_at": entry.get("created_at"),
                        "source": "dependabot",
                    }
                )
                continue
            if str(entry.get("state") or "open").lower() == "dismissed":
                continue
            add({**entry, "source": entry.get("source") or "normalized"})
    return findings


def evaluate(
    findings: list[dict[str, Any]],
    state: dict[str, str],
    today: date,
    sla_days: int,
) -> tuple[dict[str, str], dict[str, Any]]:
    current: dict[str, str] = {}
    rows: list[dict[str, Any]] = []
    overdue: list[dict[str, Any]] = []
    for finding in findings:
        key = finding["key"]
        first_seen = state.get(key)
        if first_seen is None:
            detected = finding.get("detected_at")
            if isinstance(detected, date) and detected <= today:
                first_seen = detected.isoformat()
            else:
                first_seen = today.isoformat()
        current[key] = first_seen
        first_date = date.fromisoformat(first_seen)
        deadline = first_date + timedelta(days=sla_days)
        is_overdue = today > deadline
        row = {
            **finding,
            "first_seen": first_seen,
            "deadline": deadline.isoformat(),
            "age_days": (today - first_date).days,
            "overdue": is_overdue,
        }
        row.pop("detected_at", None)
        rows.append(row)
        if is_overdue:
            overdue.append(row)
    report = {
        "today": today.isoformat(),
        "sla_days": sla_days,
        "tracked": len(rows),
        "overdue_count": len(overdue),
        "overdue": overdue,
        "findings": rows,
    }
    return current, report


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="高危漏洞 7 天修复 SLA 检查")
    parser.add_argument("--input", required=True, help="Trivy/Dependabot/归一化漏洞 JSON 文件")
    parser.add_argument("--state", default=".artifacts/security/vuln-sla-state.json")
    parser.add_argument("--report", default="")
    parser.add_argument("--today", default="", help="覆盖当前日期 YYYY-MM-DD（测试/重放）")
    parser.add_argument("--sla-days", type=int, default=7)
    parser.add_argument("--no-fail", action="store_true", help="存在超期时仍返回 0（仅报告）")
    args = parser.parse_args(argv)

    if args.sla_days <= 0:
        parser.error("--sla-days 必须为正整数")
    input_path = Path(args.input)
    if not input_path.is_file():
        print(f"FAIL: 漏洞输入文件不存在: {input_path}", file=sys.stderr)
        return 2
    payload = json.loads(input_path.read_text(encoding="utf-8"))
    findings = normalize_findings(payload)

    state_path = Path(args.state)
    state: dict[str, str] = {}
    if state_path.is_file():
        try:
            loaded = json.loads(state_path.read_text(encoding="utf-8"))
            if isinstance(loaded, dict):
                state = {str(k): str(v) for k, v in loaded.items()}
        except (json.JSONDecodeError, OSError):
            state = {}

    today = parse_date(args.today) or date.today()
    current, report = evaluate(findings, state, today, args.sla_days)

    state_path.parent.mkdir(parents=True, exist_ok=True)
    state_path.write_text(json.dumps(current, indent=2, sort_keys=True) + "\n", encoding="utf-8")
    if args.report:
        report_path = Path(args.report)
        report_path.parent.mkdir(parents=True, exist_ok=True)
        report_path.write_text(json.dumps(report, indent=2, ensure_ascii=False) + "\n", encoding="utf-8")

    for item in report["overdue"]:
        print(
            f"OVERDUE: {item['id']} ({item['severity']}) package={item['package']} "
            f"first_seen={item['first_seen']} age={item['age_days']}d deadline={item['deadline']} "
            f"fixed={item['fixed_version'] or 'none'}"
        )
    print(
        f"vuln-sla: tracked={report['tracked']} overdue={report['overdue_count']} sla_days={args.sla_days}"
    )
    if report["overdue_count"] > 0 and not args.no_fail:
        print("FAIL: 存在超过 7 天 SLA 的未修复高危/严重漏洞", file=sys.stderr)
        return 1
    print("PASS: 所有开放高危/严重漏洞均在 7 天修复 SLA 内")
    return 0


if __name__ == "__main__":
    sys.exit(main())
