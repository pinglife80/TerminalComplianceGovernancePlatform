from __future__ import annotations

import tempfile
import unittest
from pathlib import Path
from unittest import mock

from scripts import check_docs


class CheckChartMigrationsSyncTest(unittest.TestCase):
    """STD-DB-001 §11：角色迁移同步、命名与连续版本检查。"""

    def setUp(self) -> None:
        self.temp_dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp_dir.cleanup)
        root = Path(self.temp_dir.name)
        self.migrations = {
            "control-plane": root / "control-plane" / "db" / "migration",
            "data-plane": root / "data-plane" / "migrations",
        }
        self.chart_migrations = root / "deploy" / "migrations"
        self.errors: list[str] = []
        patchers = (
            mock.patch.object(check_docs, "ROOT", root),
            mock.patch.object(check_docs, "MIGRATIONS", self.migrations),
            mock.patch.object(check_docs, "CHART_MIGRATIONS", self.chart_migrations),
            mock.patch.object(check_docs, "errors", self.errors),
        )
        for patcher in patchers:
            patcher.start()
            self.addCleanup(patcher.stop)

    def write_migration(self, base: Path, name: str, content: str) -> Path:
        path = base / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
        return path

    def sync_role(self, role: str, files: dict[str, str]) -> None:
        for name, content in files.items():
            self.write_migration(self.migrations[role], name, content)
            self.write_migration(self.chart_migrations / role, name, content)

    def test_same_filename_in_different_roles_is_compared_independently(self) -> None:
        self.sync_role("control-plane", {"V1__shared.sql": "center\n"})
        self.sync_role("data-plane", {"V1__shared.sql": "region\n"})

        check_docs.check_chart_migrations_sync()

        self.assertEqual(self.errors, [])

    def test_std_db_001_missing_version_is_not_masked_by_other_role(self) -> None:
        self.sync_role(
            "control-plane",
            {"V1__center_one.sql": "one\n", "V2__center_two.sql": "two\n"},
        )
        self.sync_role(
            "data-plane",
            {"V1__region_one.sql": "one\n", "V3__region_three.sql": "three\n"},
        )

        check_docs.check_chart_migrations_sync()

        self.assertEqual(self.errors, ["data-plane 迁移版本缺失：V2"])

    def test_std_db_001_duplicate_version_is_rejected(self) -> None:
        self.sync_role("control-plane", {"V1__center.sql": "center\n"})
        self.sync_role(
            "data-plane",
            {
                "V1__region_one.sql": "one\n",
                "V1__region_duplicate.sql": "duplicate\n",
                "V2__region_two.sql": "two\n",
            },
        )

        check_docs.check_chart_migrations_sync()

        self.assertEqual(
            self.errors,
            [
                "data-plane 迁移版本 V1 重复："
                "V1__region_duplicate.sql, V1__region_one.sql"
            ],
        )

    def test_chart_missing_extra_and_changed_files_are_reported_per_role(self) -> None:
        self.sync_role("control-plane", {"V1__center.sql": "center\n"})
        self.sync_role(
            "data-plane",
            {"V1__region_one.sql": "one\n", "V2__region_two.sql": "two\n"},
        )
        self.write_migration(
            self.chart_migrations / "control-plane", "V2__unexpected.sql", "extra\n"
        )
        (self.chart_migrations / "data-plane" / "V2__region_two.sql").unlink()
        self.write_migration(
            self.chart_migrations / "data-plane", "V1__region_one.sql", "changed\n"
        )

        check_docs.check_chart_migrations_sync()

        self.assertEqual(
            self.errors,
            [
                "control-plane Chart 迁移脚本多余：V2__unexpected.sql",
                "data-plane Chart 迁移脚本缺失：V2__region_two.sql",
                "data-plane Chart 迁移脚本内容不一致：V1__region_one.sql",
            ],
        )


class CheckDocMetadataTest(unittest.TestCase):
    """STD-DOC-001 §5.2/§6.2/§10：元数据、状态枚举、修订记录与 ADR 结构检查。"""

    def setUp(self) -> None:
        self.temp_dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp_dir.cleanup)
        self.root = Path(self.temp_dir.name)
        self.spec_dir = self.root / "规范"
        self.spec_dir.mkdir()
        self.errors: list[str] = []
        patchers = (
            mock.patch.object(check_docs, "ROOT", self.root),
            mock.patch.object(check_docs, "SPEC_DIR", self.spec_dir),
            mock.patch.object(check_docs, "errors", self.errors),
        )
        for patcher in patchers:
            patcher.start()
            self.addCleanup(patcher.stop)

    def write_doc(self, rel: str, content: str) -> Path:
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")
        return path

    def valid_doc(
        self,
        doc_id: str,
        *,
        version: str = "V1.0",
        status: str = "已发布",
        published: str = "2026-12-26",
        revision_rows: str = "| V1.0 | 2026-12-26 | 首次发布 | 开发者 | 文档治理 |",
        revision_columns: str = "| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |",
    ) -> str:
        return f"""# 测试文档

| 项 | 内容 |
|---|---|
| 文档编号 | {doc_id} |
| 版本 | {version} |
| 状态 | {status} |
| 适用基线 | 系统设计 V1.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | {published} |
| 关联文档 | docs/design/system-design.md |

## 修订记录

{revision_columns}
|---|---|---|---|---|
{revision_rows}
"""

    def valid_adr(self, doc_id: str) -> str:
        return self.valid_doc(doc_id) + """
## 背景

测试背景。

## 选项

1. 选项 A：采用。

## 决策

采用选项 A。

## 后果

- 正面：可测试。
"""

    def test_std_doc_001_valid_docs_and_adr_pass(self) -> None:
        self.write_doc("docs/normal.md", self.valid_doc("TCGP-TEST-001"))
        self.write_doc("规范/示例规范.md", self.valid_doc("STD-TEST-001"))
        self.write_doc("README.md", self.valid_doc("TCGP-README-001"))
        self.write_doc("docs/adr/0001-test.md", self.valid_adr("ADR-0001"))
        self.write_doc("docs/adr/0000-template.md", "# ADR-XXXX 模板\n\n| 状态 | proposed |\n")

        check_docs.check_doc_metadata()

        self.assertEqual(self.errors, [])

    def test_std_doc_001_missing_field_and_invalid_values_are_rejected(self) -> None:
        content = self.valid_doc("TCGP-TEST-001", status="生效", version="1.0", published="2026/12/26")
        content = content.replace("| 评审人 | 自审 + AI 复核（2026-12-26） |\n", "")
        self.write_doc("docs/bad.md", content)

        check_docs.check_doc_metadata()

        self.assertEqual(
            self.errors,
            [
                "文档缺少 STD-DOC-001 元数据字段 评审人：docs/bad.md",
                "文档版本格式非法（应为 V主.次）：docs/bad.md -> 1.0",
                "文档状态不在 STD-DOC-001 枚举内：docs/bad.md -> 生效",
                "文档发布日期非 ISO 日期：docs/bad.md -> 2026/12/26",
            ],
        )

    def test_std_doc_001_duplicate_doc_id_is_rejected(self) -> None:
        self.write_doc("docs/a.md", self.valid_doc("TCGP-DUP-001"))
        self.write_doc("docs/b.md", self.valid_doc("TCGP-DUP-001"))

        check_docs.check_doc_metadata()

        self.assertEqual(
            self.errors,
            ["文档编号重复：TCGP-DUP-001（docs/a.md, docs/b.md）"],
        )

    def test_std_doc_001_revision_columns_and_current_version_required(self) -> None:
        self.write_doc(
            "docs/missing-column.md",
            self.valid_doc(
                "TCGP-REV-001",
                revision_columns="| 版本 | 日期 | 修订内容 | 修订人 |",
            ),
        )
        self.write_doc(
            "docs/missing-version.md",
            self.valid_doc(
                "TCGP-REV-002",
                version="V1.1",
                revision_rows="| V1.0 | 2026-12-26 | 首次发布 | 开发者 | 文档治理 |",
            ),
        )
        self.write_doc(
            "docs/no-table.md",
            self.valid_doc("TCGP-REV-003").split("## 修订记录")[0] + "## 修订记录\n\n待补充。\n",
        )

        check_docs.check_doc_metadata()

        self.assertEqual(
            self.errors,
            [
                "文档修订记录缺少列 影响范围：docs/missing-column.md",
                "文档修订记录缺少当前版本 V1.1 行：docs/missing-version.md",
                "文档修订记录缺少表格：docs/no-table.md",
            ],
        )

    def test_std_doc_001_adr_requires_sections(self) -> None:
        adr = self.valid_doc("ADR-0002") + "\n## 背景\n\n仅背景。\n"
        self.write_doc("docs/adr/0002-incomplete.md", adr)

        check_docs.check_doc_metadata()

        self.assertEqual(
            self.errors,
            [
                "ADR 缺少 STD-DOC-001 必需章节 决策, 后果, 选项/候选方案："
                "docs/adr/0002-incomplete.md"
            ],
        )


class CheckManualStructureTest(unittest.TestCase):
    """STD-DOC-001 §4/§7.1：运维管理手册与用户使用手册存在性与关键结构检查。"""

    def setUp(self) -> None:
        self.temp_dir = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp_dir.cleanup)
        self.root = Path(self.temp_dir.name)
        self.runbook = self.root / "docs" / "runbook.md"
        self.user_manual = self.root / "docs" / "user-manual.md"
        self.errors: list[str] = []
        patchers = (
            mock.patch.object(check_docs, "ROOT", self.root),
            mock.patch.object(check_docs, "RUNBOOK", self.runbook),
            mock.patch.object(check_docs, "USER_MANUAL", self.user_manual),
            mock.patch.object(check_docs, "errors", self.errors),
        )
        for patcher in patchers:
            patcher.start()
            self.addCleanup(patcher.stop)

    def write_manual(self, path: Path, headings: tuple[str, ...], body: str = "") -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        content = "# 手册\n\n" + "\n".join(f"## {heading}\n" for heading in headings)
        path.write_text(content + body, encoding="utf-8")

    def valid_runbook_headings(self) -> tuple[str, ...]:
        return (
            "目的与范围",
            "规范性引用",
            "术语与缩略语",
            "9. 运维管理流程",
            "附录 A 告警 Runbook 索引",
            "附录 B 运维检查清单",
        )

    def valid_user_manual_headings(self) -> tuple[str, ...]:
        return (
            "1. 目的与范围",
            "2. 规范性引用",
            "3. 术语与缩略语",
            "5. 角色与权限说明",
            "7. 核心业务操作指引",
            "9. 常见问题 FAQ",
            "10. 安全与合规使用须知",
            "11. 附录与检查清单",
        )

    def test_std_doc_001_manual_structure_passes(self) -> None:
        self.write_manual(
            self.runbook,
            ("目录", "快速响应卡（事故首查）", *self.valid_runbook_headings()),
            "\n| Runbook ID | 关联告警 |\n|---|---|\n\nRB-OPS-12 急停\n",
        )
        self.write_manual(
            self.user_manual,
            ("目录", *self.valid_user_manual_headings()),
            "\n目录 附录 A 截图\n",
        )

        check_docs.check_manual_structure()

        self.assertEqual(self.errors, [])

    def test_std_doc_001_missing_manuals_are_reported(self) -> None:
        check_docs.check_manual_structure()

        self.assertEqual(
            self.errors,
            [
                "缺少运维管理手册：docs/runbook.md",
                "缺少用户使用手册：docs/user-manual.md",
            ],
        )

    def test_std_doc_001_missing_required_sections_are_rejected(self) -> None:
        self.write_manual(self.runbook, ("目的与范围", "9. 运维管理流程"))
        self.write_manual(self.user_manual, ("1. 目的与范围", "5. 角色与权限说明"))

        check_docs.check_manual_structure()

        self.assertEqual(
            self.errors,
            [
                "运维管理手册缺少 STD-DOC-001 §7.1 必需章节 引用：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需章节 术语：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需章节 检查清单：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需章节 附录：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需内容 目录：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需内容 快速响应卡：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需内容 附录 A：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需内容 Runbook ID：docs/runbook.md",
                "运维管理手册缺少 STD-DOC-001 §7.1 必需内容 RB-OPS-12：docs/runbook.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需章节 引用：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需章节 术语：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需章节 核心业务：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需章节 常见问题：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需章节 安全：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需章节 检查清单：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需内容 目录：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需内容 附录 A：docs/user-manual.md",
                "用户使用手册缺少 STD-DOC-001 §7.1 必需内容 截图：docs/user-manual.md",
            ],
        )


if __name__ == "__main__":
    unittest.main()
