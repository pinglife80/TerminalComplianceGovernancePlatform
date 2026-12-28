#!/usr/bin/env python3
"""文档与部署配置漂移检查。

覆盖：规范索引完整性、相对链接可解析、Chart 版本 marker、
禁止 latest 镜像标签、runbook 对发布脚本的覆盖、角色迁移同步与版本连续性、
STD-DOC-001 元数据与修订记录、ADR 结构、运维管理手册与用户使用手册结构与存在性。
"""

from __future__ import annotations

import datetime
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SPEC_DIR = ROOT / "规范"
INDEX = SPEC_DIR / "规范索引.md"
CHART = ROOT / "deploy" / "helm" / "tcgp" / "Chart.yaml"
RUNBOOK = ROOT / "docs" / "runbook.md"
USER_MANUAL = ROOT / "docs" / "user-manual.md"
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
METADATA_ROW = re.compile(r"^\|\s*([^|]+?)\s*\|\s*([^|]*?)\s*\|$")
REVISION_HEADING = re.compile(r"^##\s+(?:\d+\.\s*)?(?:文档)?修订记录\s*$", re.MULTILINE)
NEXT_SECTION = re.compile(r"^##\s", re.MULTILINE)
SECTION_HEADING = re.compile(r"^##\s+(.+?)\s*$", re.MULTILINE)
ADR_FILE_NAME = re.compile(r"^\d{4}-.+\.md$")
REQUIRED_METADATA = (
    "文档编号",
    "版本",
    "状态",
    "适用基线",
    "归口人",
    "作者",
    "评审人",
    "发布日期",
    "关联文档",
)
ALLOWED_STATUSES = frozenset({"草稿", "评审中", "已批准", "已发布", "已废止"})
VERSION_PATTERN = re.compile(r"^V\d+\.\d+$")
REVISION_COLUMNS = ("版本", "日期", "修订内容", "修订人", "影响范围")
ADR_REQUIRED_SECTIONS = ("背景", "决策", "后果")
ADR_OPTION_SECTIONS = ("选项", "候选方案")
EXCLUDED_DOCS = frozenset({"docs/adr/0000-template.md"})
RUNBOOK_REQUIRED_HEADINGS = (
    ("目的",),
    ("范围",),
    ("引用",),
    ("术语",),
    ("运维管理",),
    ("检查清单",),
    ("附录",),
)
RUNBOOK_REQUIRED_KEYWORDS = ("目录", "快速响应卡", "附录 A", "Runbook ID", "RB-OPS-12")
USER_MANUAL_REQUIRED_HEADINGS = (
    ("目的",),
    ("范围",),
    ("引用",),
    ("术语",),
    ("权限",),
    ("核心业务",),
    ("常见问题", "FAQ"),
    ("安全",),
    ("检查清单",),
)
USER_MANUAL_REQUIRED_KEYWORDS = ("目录", "附录 A", "截图")
HEADING_LINE = re.compile(r"^#{2,6}\s+(.+?)\s*$", re.MULTILINE)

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


def _headings(text: str) -> list[str]:
    return [match.group(1).strip() for match in HEADING_LINE.finditer(text)]


def check_manual_structure() -> None:
    """STD-DOC-001 §4/§7.1：运维管理手册与用户使用手册存在性与关键结构检查。"""
    manuals = (
        (RUNBOOK, "运维管理手册", RUNBOOK_REQUIRED_HEADINGS, RUNBOOK_REQUIRED_KEYWORDS),
        (USER_MANUAL, "用户使用手册", USER_MANUAL_REQUIRED_HEADINGS, USER_MANUAL_REQUIRED_KEYWORDS),
    )
    for path, label, heading_requirements, keyword_requirements in manuals:
        rel = path.relative_to(ROOT).as_posix()
        if not path.is_file():
            errors.append(f"缺少{label}：{rel}")
            continue
        text = path.read_text(encoding="utf-8")
        headings = _headings(text)
        for candidates in heading_requirements:
            if not any(
                any(candidate in heading for candidate in candidates)
                for heading in headings
            ):
                errors.append(
                    f"{label}缺少 STD-DOC-001 §7.1 必需章节 {candidates[0]}：{rel}"
                )
        for keyword in keyword_requirements:
            if keyword not in text:
                errors.append(f"{label}缺少 STD-DOC-001 §7.1 必需内容 {keyword}：{rel}")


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


def iter_formal_docs() -> list[Path]:
    paths: list[Path] = []
    docs_dir = ROOT / "docs"
    if docs_dir.is_dir():
        paths.extend(sorted(docs_dir.rglob("*.md")))
    if SPEC_DIR.is_dir():
        paths.extend(sorted(SPEC_DIR.glob("*.md")))
    for name in ("README.md", "CONTRIBUTING.md", "AGENTS.md"):
        path = ROOT / name
        if path.is_file():
            paths.append(path)
    return [
        path
        for path in paths
        if path.relative_to(ROOT).as_posix() not in EXCLUDED_DOCS
    ]


def _parse_header_metadata(text: str) -> dict[str, str]:
    metadata: dict[str, str] = {}
    for line in text.splitlines():
        if line.startswith("## "):
            break
        match = METADATA_ROW.match(line.strip())
        if match is None:
            continue
        key, value = match.group(1).strip(), match.group(2).strip()
        metadata.setdefault(key, value)
    return metadata


def _split_table_row(line: str) -> list[str]:
    return [cell.strip() for cell in line.strip().strip("|").split("|")]


def _revision_rows(text: str, heading: re.Match[str]) -> list[list[str]] | None:
    section = text[heading.end():]
    next_section = NEXT_SECTION.search(section)
    if next_section is not None:
        section = section[:next_section.start()]
    table_lines: list[str] = []
    for line in section.splitlines():
        stripped = line.strip()
        if stripped.startswith("|"):
            table_lines.append(stripped)
        elif table_lines:
            break
    if len(table_lines) < 3:
        return None
    return [_split_table_row(line) for line in table_lines]


def check_doc_metadata() -> None:
    """STD-DOC-001 §5.2/§6.2/§10：元数据字段、状态枚举、版本与修订记录、ADR 结构。"""
    seen_ids: dict[str, list[str]] = {}
    for path in iter_formal_docs():
        rel = path.relative_to(ROOT).as_posix()
        text = path.read_text(encoding="utf-8")
        metadata = _parse_header_metadata(text)

        for field in REQUIRED_METADATA:
            if not metadata.get(field):
                errors.append(f"文档缺少 STD-DOC-001 元数据字段 {field}：{rel}")

        doc_id = metadata.get("文档编号", "")
        if doc_id:
            seen_ids.setdefault(doc_id, []).append(rel)

        version = metadata.get("版本", "")
        valid_version = bool(VERSION_PATTERN.fullmatch(version))
        if version and not valid_version:
            errors.append(f"文档版本格式非法（应为 V主.次）：{rel} -> {version}")

        status = metadata.get("状态", "")
        if status and status not in ALLOWED_STATUSES:
            errors.append(f"文档状态不在 STD-DOC-001 枚举内：{rel} -> {status}")

        published = metadata.get("发布日期", "")
        if published:
            try:
                datetime.date.fromisoformat(published)
            except ValueError:
                errors.append(f"文档发布日期非 ISO 日期：{rel} -> {published}")

        heading = REVISION_HEADING.search(text)
        if heading is None:
            errors.append(f"文档缺少修订记录章节：{rel}")
        else:
            rows = _revision_rows(text, heading)
            if rows is None:
                errors.append(f"文档修订记录缺少表格：{rel}")
            else:
                header_cells = rows[0]
                missing_columns = [
                    column for column in REVISION_COLUMNS if column not in header_cells
                ]
                if missing_columns:
                    errors.append(
                        f"文档修订记录缺少列 {', '.join(missing_columns)}：{rel}"
                    )
                elif valid_version:
                    version_index = header_cells.index("版本")
                    versions = {row[version_index] for row in rows[2:] if len(row) > version_index}
                    if version not in versions:
                        errors.append(f"文档修订记录缺少当前版本 {version} 行：{rel}")

        if ADR_FILE_NAME.fullmatch(path.name):
            headings = {match.group(1).strip() for match in SECTION_HEADING.finditer(text)}
            missing_sections = [
                section for section in ADR_REQUIRED_SECTIONS if section not in headings
            ]
            if not any(section in headings for section in ADR_OPTION_SECTIONS):
                missing_sections.append("选项/候选方案")
            if missing_sections:
                errors.append(
                    f"ADR 缺少 STD-DOC-001 必需章节 {', '.join(missing_sections)}：{rel}"
                )

    for doc_id, paths in sorted(seen_ids.items()):
        if len(paths) > 1:
            errors.append(f"文档编号重复：{doc_id}（{', '.join(paths)}）")


def main() -> int:
    check_index_links()
    check_specs_registered()
    check_chart_marker()
    check_latest_tags()
    check_runbook_coverage()
    check_chart_migrations_sync()
    check_relative_links()
    check_doc_metadata()
    check_manual_structure()

    if errors:
        for error in errors:
            print(f"FAIL: {error}")
        print(f"check_docs: {len(errors)} 项失败")
        return 1

    print(
        "PASS: 规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、"
        "角色迁移同步与版本连续性、STD-DOC-001 元数据与 ADR 结构、"
        "运维管理手册与用户使用手册结构均通过"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
