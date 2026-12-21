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


if __name__ == "__main__":
    unittest.main()
