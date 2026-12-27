#!/usr/bin/env python3
"""校验 PR 描述、标签与改动路径是否满足执行契约。

用法：python3 scripts/check_pr.py /tmp/pr.json
其中 pr.json 来自：gh pr view <number> --json body,labels,files,author,headRefName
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
BOT_ALLOWED_PATHS = {
    "dependabot": (
        re.compile(r"^frontend/package\.json$"),
        re.compile(r"^frontend/pnpm-lock\.yaml$"),
        re.compile(r"^control-plane/pom\.xml$"),
        re.compile(r"^data-plane/go\.mod$"),
        re.compile(r"^data-plane/go\.sum$"),
        re.compile(r"^algorithm/pyproject\.toml$"),
        re.compile(r"^algorithm/uv\.lock$"),
        re.compile(r"^control-plane/Dockerfile$"),
        re.compile(r"^data-plane/Dockerfile$"),
        re.compile(r"^algorithm/Dockerfile$"),
        re.compile(r"^\.github/dependabot\.yml$"),
    ),
    "release-please": (
        re.compile(r"^CHANGELOG\.md$"),
        re.compile(r"^\.release-please-manifest\.json$"),
        re.compile(r"^deploy/helm/tcgp/Chart\.yaml$"),
    ),
}
BOT_DESCRIPTIONS = {
    "dependabot": "依赖清单/lockfile/Dockerfile 基础镜像自动更新",
    "release-please": "版本发布与 CHANGELOG 自动更新",
}


def section(body: str, heading: str) -> str | None:
    pattern = re.compile(
        rf"^##\s*{re.escape(heading)}[^\n]*\n(.*?)(?=^##\s|\Z)",
        re.MULTILINE | re.DOTALL,
    )
    match = pattern.search(body)
    return match.group(1) if match else None


def bot_kind(payload: dict) -> str | None:
    author = ((payload.get("author") or {}).get("login") or "").strip()
    head_ref = (payload.get("headRefName") or "").strip()
    if author == "dependabot[bot]" or head_ref.startswith("dependabot/"):
        return "dependabot"
    if "release-please" in author or head_ref.startswith("release-please--"):
        return "release-please"
    return None


def validate_bot(payload: dict, kind: str) -> list[str]:
    files = [item.get("path", "") for item in payload.get("files", [])]
    if not files:
        return [f"{kind} PR 未返回改动文件，无法完成等价合规检查"]
    allowed = BOT_ALLOWED_PATHS[kind]
    unexpected = [path for path in files if not any(pattern.match(path) for pattern in allowed)]
    if unexpected:
        return [
            f"{kind} PR 只能修改 {BOT_DESCRIPTIONS[kind]} 允许路径，发现越界文件: "
            + ", ".join(sorted(unexpected))
        ]
    return []


def validate(payload: dict) -> tuple[list[str], str | None]:
    body = payload.get("body") or ""
    labels = {item.get("name", "") for item in payload.get("labels", [])}
    files = [item.get("path", "") for item in payload.get("files", [])]
    kind = bot_kind(payload)
    if kind is not None:
        return validate_bot(payload, kind), kind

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

    # NFR-MNT-03 / G-16：每个变更都必须声明可回滚方案或前向兼容策略。
    rollback = section(body, "回滚方案") or section(body, "影响面与回滚")
    if rollback is None:
        errors.append("PR 描述缺少“## 回滚方案”章节")
    elif not rollback.strip():
        errors.append("“## 回滚方案”章节为空，需说明回滚步骤或前向兼容声明")
    elif not any(token in rollback for token in ("回滚", "前向兼容", "兼容", "降级", "切换")):
        errors.append("“## 回滚方案”需明确说明回滚步骤或前向兼容声明")
    migration_files = [
        path
        for path in files
        if re.search(r"(^|/)(db/migration|migrations)/.*\.sql$", path)
    ]
    if migration_files:
        rollback_text = rollback or ""
        declares_forward_compat = "前向兼容" in rollback_text
        declares_rollback_asset = any(
            token in rollback_text
            for token in ("deploy/rollback", ".down.sql", "IRREVERSIBLE")
        )
        if not (declares_forward_compat or declares_rollback_asset):
            errors.append(
                "改动数据库迁移时必须提供可执行回滚脚本（deploy/rollback 或 .down.sql）"
                "或明确前向兼容声明（列明迁移文件与兼容策略）"
            )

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
    return errors, None


def main() -> int:
    if len(sys.argv) != 2:
        print("用法: python3 scripts/check_pr.py <pr.json>")
        return 2

    payload = json.loads(Path(sys.argv[1]).read_text(encoding="utf-8"))
    errors, bot = validate(payload)
    if errors:
        for error in errors:
            print(f"FAIL: {error}")
        print(f"check_pr: {len(errors)} 项失败")
        return 1

    if bot is not None:
        files = len(payload.get("files", []))
        print(
            f"PASS: {bot} 机器人 PR 适用等价合规门禁（{BOT_DESCRIPTIONS[bot]}，"
            f"仅允许路径内 {files} 个文件）"
        )
        return 0
    print("PASS: PR 描述、标签与改动路径满足执行契约")
    return 0


if __name__ == "__main__":
    sys.exit(main())
