#!/usr/bin/env python3
"""文档与部署配置漂移检查。

覆盖：规范索引完整性、相对链接可解析、Chart 版本 marker、
禁止 latest 镜像标签、runbook 对发布脚本的覆盖、角色迁移同步与版本连续性。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SPEC_DIR = ROOT / "规范"
INDEX = SPEC_DIR / "规范索引.md"
CHART = ROOT / "deploy" / "helm" / "tcgp" / "Chart.yaml"
RUNBOOK = ROOT / "docs" / "runbook.md"
RELEASE_SCRIPTS = ROOT / "scripts" / "release"
MIGRATIONS = {
    "control-plane": ROOT / "control-plane" / "src" / "main" / "resources" / "db" / "migration",
    "data-plane": ROOT / "data-plane" / "migrations",
}
CHART_MIGRATIONS = ROOT / "deploy" / "helm" / "tcgp" / "files" / "migrations"

MARKDOWN_LINK = re.compile(r"\]\(([^)]+)\)")
MIGRATION_NAME = re.compile(r"^V([1-9]\d*)__.+\.sql$")
FENCED_CODE = re.compile(r"```.*?```", re.DOTALL)
LATEST_PATTERNS = (
    re.compile(r"image:\s*\S+:latest\b"),
    re.compile(r"tag:\s*[\"']?latest[\"']?\s*$"),
)

errors: list[str] = []


def check_index_links() -> None:
    if not INDEX.is_file():
        errors.append(f"缺少规范索引：{INDEX.relative_to(ROOT)}")
        return
    text = INDEX.read_text(encoding="utf-8")
    for link in MARKDOWN_LINK.findall(text):
        link = link.strip()
        if link.startswith(("http://", "https://", "#", "mailto:")):
            continue
        target = (INDEX.parent / link.split("#", 1)[0]).resolve()
        if not target.exists():
            errors.append(f"规范索引链接失效：{link}")


def check_specs_registered() -> None:
    text = INDEX.read_text(encoding="utf-8") if INDEX.is_file() else ""
    specs = sorted(p for p in SPEC_DIR.glob("*.md") if p.name != INDEX.name)
    if not specs:
        errors.append("规范目录为空")
        return
    for spec in specs:
        if spec.name not in text:
            errors.append(f"规范未登记到索引：{spec.name}")
        content = spec.read_text(encoding="utf-8")
        if "文档编号" not in content:
            errors.append(f"规范缺少文档编号：{spec.name}")
        if "版本" not in content:
            errors.append(f"规范缺少版本信息：{spec.name}")


def check_chart_marker() -> None:
    if not CHART.is_file():
        errors.append(f"缺少 Chart：{CHART.relative_to(ROOT)}")
        return
    lines = CHART.read_text(encoding="utf-8").splitlines()
    for key in ("version", "appVersion"):
        line = next((item for item in lines if item.strip().startswith(f"{key}:")), None)
        if line is None:
            errors.append(f"Chart.yaml 缺少 {key}")
        elif "x-release-please-version" not in line:
            errors.append(f"Chart.yaml 的 {key} 缺少 x-release-please-version marker")


def check_latest_tags() -> None:
    for base in (ROOT / ".github" / "workflows", ROOT / "deploy"):
        for path in base.rglob("*"):
            if path.suffix not in {".yml", ".yaml"}:
                continue
            for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
                if any(pattern.search(line) for pattern in LATEST_PATTERNS):
                    errors.append(
                        f"禁止 latest 标签：{path.relative_to(ROOT)}:{lineno} {line.strip()}"
                    )


def check_runbook_coverage() -> None:
    if not RUNBOOK.is_file():
        errors.append(f"缺少 runbook：{RUNBOOK.relative_to(ROOT)}")
        return
    text = RUNBOOK.read_text(encoding="utf-8")
    for script in sorted(RELEASE_SCRIPTS.glob("*.sh")):
        if script.name not in text:
            errors.append(f"runbook 未覆盖发布脚本：scripts/release/{script.name}")


def check_migration_versions(role: str, source: dict[str, bytes]) -> None:
    versions: dict[int, list[str]] = {}
    for name in source:
        match = MIGRATION_NAME.fullmatch(name)
        if match is None:
            errors.append(f"{role} 迁移脚本命名非法：{name}")
            continue
        versions.setdefault(int(match.group(1)), []).append(name)
    for version, names in sorted(versions.items()):
        if len(names) > 1:
            errors.append(f"{role} 迁移版本 V{version} 重复：{', '.join(sorted(names))}")
    if versions:
        missing = sorted(set(range(1, max(versions) + 1)) - set(versions))
        if missing:
            errors.append(
                f"{role} 迁移版本缺失：{', '.join(f'V{version}' for version in missing)}"
            )


def check_chart_migrations_sync() -> None:
    if not CHART_MIGRATIONS.is_dir():
        errors.append(f"缺少 Chart 迁移目录：{CHART_MIGRATIONS.relative_to(ROOT)}")
        return
    legacy = sorted(p.name for p in CHART_MIGRATIONS.glob("*.sql"))
    if legacy:
        errors.append(f"Chart 迁移脚本必须按角色分目录：{', '.join(legacy)}")
    for role, migration_dir in MIGRATIONS.items():
        if not migration_dir.is_dir():
            errors.append(f"缺少迁移目录：{migration_dir.relative_to(ROOT)}")
            continue
        chart_dir = CHART_MIGRATIONS / role
        if not chart_dir.is_dir():
            errors.append(f"缺少 Chart 迁移目录：{chart_dir.relative_to(ROOT)}")
            continue
        source = {p.name: p.read_bytes() for p in sorted(migration_dir.glob("*.sql"))}
        chart = {p.name: p.read_bytes() for p in sorted(chart_dir.glob("*.sql"))}
        if not source:
            errors.append(f"{migration_dir.relative_to(ROOT)} 为空")
            continue
        check_migration_versions(role, source)
        missing = sorted(set(source) - set(chart))
        extra = sorted(set(chart) - set(source))
        changed = sorted(
            name for name in set(source) & set(chart) if source[name] != chart[name]
        )
        if missing:
            errors.append(f"{role} Chart 迁移脚本缺失：{', '.join(missing)}")
        if extra:
            errors.append(f"{role} Chart 迁移脚本多余：{', '.join(extra)}")
        if changed:
            errors.append(f"{role} Chart 迁移脚本内容不一致：{', '.join(changed)}")


def check_relative_links() -> None:
    paths = list((ROOT / "docs").rglob("*.md")) + list(SPEC_DIR.glob("*.md"))
    for path in paths:
        text = FENCED_CODE.sub("", path.read_text(encoding="utf-8"))
        for link in MARKDOWN_LINK.findall(text):
            link = link.strip()
            if link.startswith(("http://", "https://", "#", "mailto:")):
                continue
            target_text = link.split("#", 1)[0]
            if not target_text or any(ch in target_text for ch in "<>*"):
                continue
            target = (path.parent / target_text).resolve()
            if not target.exists():
                errors.append(f"相对链接失效：{path.relative_to(ROOT)} -> {link}")


def main() -> int:
    check_index_links()
    check_specs_registered()
    check_chart_marker()
    check_latest_tags()
    check_runbook_coverage()
    check_chart_migrations_sync()
    check_relative_links()

    if errors:
        for error in errors:
            print(f"FAIL: {error}")
        print(f"check_docs: {len(errors)} 项失败")
        return 1

    print("PASS: 规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步与版本连续性均通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
