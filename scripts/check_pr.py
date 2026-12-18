#!/usr/bin/env python3
"""校验 PR 描述、标签与改动路径是否满足执行契约。

用法：python3 scripts/check_pr.py /tmp/pr.json
其中 pr.json 来自：gh pr view <number> --json body,labels,files
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ISSUE_LINK = re.compile(r"(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+#\d+")
UNCHECKED = re.compile(r"^\s*-\s*\[\s\]\s*", re.MULTILINE)
CHECKED = re.compile(r"^\s*-\s*\[[xX]\]\s*", re.MULTILINE)
DESIGN = re.compile(r"设计章节[:：]\s*(\S.*)")
SPEC = re.compile(r"规范条款[:：]\s*(\S.*)")
RISK_PATHS = (
    re.compile(r"^(control-plane|data-plane)/.*(enforcement|audit|security|rule|migration)", re.I),
    re.compile(r"^algorithm/.*(model|training|inference)", re.I),
    re.compile(r"^deploy/.*(secret|rbac|networkpolicy)", re.I),
)


def section(body: str, heading: str) -> str | None:
    pattern = re.compile(
        rf"^##\s*{re.escape(heading)}[^\n]*\n(.*?)(?=^##\s|\Z)",
        re.MULTILINE | re.DOTALL,
    )
    match = pattern.search(body)
    return match.group(1) if match else None


def main() -> int:
    if len(sys.argv) != 2:
        print("用法: python3 scripts/check_pr.py <pr.json>")
        return 2

    payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
    body = payload.get("body") or ""
    labels = {item.get("name", "") for item in payload.get("labels", [])}
    files = [item.get("path", "") for item in payload.get("files", [])]
    errors: list[str] = []

    if not ISSUE_LINK.search(body):
        errors.append("PR 描述缺少 Closes/Fixes/Resolves #<issue>")

    if not DESIGN.search(body):
        errors.append("PR 描述缺少非空的“设计章节”字段")
    if not SPEC.search(body):
        errors.append("PR 描述缺少非空的“规范条款”字段")

    evidence = section(body, "证据")
    if evidence is None:
        errors.append("PR 描述缺少“## 证据”章节")
    elif not evidence.strip():
        errors.append("“## 证据”章节为空")
    elif not any(token in evidence for token in ("http", "`", "gh run", "make ")):
        errors.append("“## 证据”需包含命令、输出或 CI run URL")

    g4 = section(body, "G4 自查")
    if g4 is None:
        errors.append("PR 描述缺少“## G4 自查”章节")
    else:
        if UNCHECKED.search(g4):
            errors.append("G4 自查仍有未勾选项")
        if not CHECKED.search(g4):
            errors.append("G4 自查没有任何已勾选项")

    if any(path.startswith("contracts/") for path in files):
        contract_section = section(body, "契约兼容性")
        if contract_section is None:
            errors.append("改动 contracts/** 时必须填写“## 契约兼容性”章节")
        else:
            if not CHECKED.search(contract_section):
                errors.append("契约兼容性章节需勾选已确认向后兼容")
            conclusion = re.search(r"兼容性结论[:：]\s*(\S.*)", contract_section)
            if conclusion is None:
                errors.append("契约兼容性章节需填写非空的“兼容性结论”")
            elif not any(word in conclusion.group(1) for word in ("兼容", "破坏")):
                errors.append("兼容性结论需明确写出“兼容”或“破坏性”")
            elif "破坏" in conclusion.group(1) and "迁移" not in body:
                errors.append("破坏性契约变更需在 PR 中说明迁移方案")
        if "area:contracts" not in labels and "area:security" not in labels:
            errors.append("改动 contracts/** 时需添加 area:contracts 标签")

    if any(path.startswith("deploy/") for path in files):
        if "runbook" not in body.lower():
            errors.append("改动 deploy/** 时需在 PR 说明 runbook 已同步")

    if any(pattern.match(path) for path in files for pattern in RISK_PATHS):
        if "risk:high" not in labels:
            errors.append("改动处置/审计/安全/规则/模型/迁移/密钥路径时必须带 risk:high 标签")

    if errors:
        for error in errors:
            print(f"FAIL: {error}")
        print(f"check_pr: {len(errors)} 项失败")
        return 1

    print("PASS: PR 描述、标签与改动路径满足执行契约")
    return 0


if __name__ == "__main__":
    sys.exit(main())
