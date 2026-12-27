import unittest
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_pr  # noqa: E402


def human_payload(**overrides):
    payload = {
        "body": (
            "Closes #1\n\n设计章节：系统设计 §5\n规范条款：STD-API-001\n\n"
            "## 证据\n\n`make verify`\n\n## G4 自查\n\n- [x] 无调试代码\n\n"
            "## 回滚方案\n\n前向兼容，可回滚到上一镜像版本。\n"
        ),
        "labels": [{"name": "type:feature"}],
        "files": [{"path": "frontend/src/App.tsx"}],
        "author": {"login": "pinglife80"},
        "headRefName": "feat/example",
    }
    payload.update(overrides)
    return payload


class CheckPrTest(unittest.TestCase):
    def test_human_pr_requires_contract_sections(self):
        errors, bot = check_pr.validate(human_payload(body="Closes #1"))
        self.assertIsNone(bot)
        self.assertTrue(any("设计章节" in error for error in errors))
        self.assertTrue(any("G4 自查" in error for error in errors))

    def test_risk_path_requires_label(self):
        errors, _ = check_pr.validate(
            human_payload(files=[{"path": "data-plane/internal/enforcement/result_consumer.go"}])
        )
        self.assertTrue(any("risk:high" in error for error in errors))
        errors, _ = check_pr.validate(
            human_payload(
                files=[{"path": "data-plane/internal/enforcement/result_consumer.go"}],
                labels=[{"name": "risk:high"}],
            )
        )
        self.assertEqual(errors, [])

    def test_contracts_requires_compatibility_section(self):
        errors, _ = check_pr.validate(
            human_payload(
                files=[{"path": "contracts/openapi/audit.yaml"}],
                labels=[{"name": "area:contracts"}],
            )
        )
        self.assertTrue(any("契约兼容性" in error for error in errors))

    def test_rollback_section_required(self):
        errors, _ = check_pr.validate(
            human_payload(
                body=(
                    "Closes #1\n\n设计章节：系统设计 §5\n规范条款：STD-API-001\n\n"
                    "## 证据\n\n`make verify`\n\n## G4 自查\n\n- [x] 无调试代码\n"
                )
            )
        )
        self.assertTrue(any("回滚方案" in error for error in errors))

    def test_migration_change_requires_rollback_or_forward_compat(self):
        errors, _ = check_pr.validate(
            human_payload(
                files=[{"path": "control-plane/src/main/resources/db/migration/V20__demo.sql"}],
                labels=[{"name": "risk:high"}],
                body=(
                    "Closes #1\n\n设计章节：系统设计 §5\n规范条款：STD-DATA-001\n\n"
                    "## 证据\n\n`make verify`\n\n## G4 自查\n\n- [x] 无调试代码\n\n"
                    "## 回滚方案\n\n按 runbook 应用切换。\n"
                ),
            )
        )
        self.assertTrue(any("数据库迁移" in error for error in errors))
        errors, _ = check_pr.validate(
            human_payload(
                files=[{"path": "control-plane/src/main/resources/db/migration/V20__demo.sql"}],
                labels=[{"name": "risk:high"}],
                body=(
                    "Closes #1\n\n设计章节：系统设计 §5\n规范条款：STD-DATA-001\n\n"
                    "## 证据\n\n`make verify`\n\n## G4 自查\n\n- [x] 无调试代码\n\n"
                    "## 回滚方案\n\n仅新增可空列，前向兼容并保留旧版本应用回滚能力。\n"
                ),
            )
        )
        self.assertEqual(errors, [])

    def test_migration_change_with_rollback_asset_is_accepted(self):
        errors, _ = check_pr.validate(
            human_payload(
                files=[
                    {"path": "data-plane/migrations/V9__action_approval.sql"},
                    {"path": "deploy/rollback/data-plane/V9__action_approval.down.sql"},
                ],
                labels=[{"name": "risk:high"}],
                body=(
                    "Closes #1\n\n设计章节：系统设计 §5\n规范条款：STD-DB-001\n\n"
                    "## 证据\n\n`make verify`\n\n## G4 自查\n\n- [x] 无调试代码\n\n"
                    "## 回滚方案\n\n破坏性迁移提供 deploy/rollback/data-plane/V9__action_approval.down.sql"
                    "（IRREVERSIBLE 人工回滚脚本，按 runbook §回滚执行）。\n"
                ),
            )
        )
        self.assertEqual(errors, [])

    def test_dependabot_allowed_paths_pass_without_human_template(self):
        errors, bot = check_pr.validate(
            {
                "body": "Bumps lodash",
                "labels": [],
                "files": [{"path": "frontend/pnpm-lock.yaml"}, {"path": "frontend/package.json"}],
                "author": {"login": "dependabot[bot]"},
                "headRefName": "dependabot/npm_and_yarn/frontend/lodash-4.17.21",
            }
        )
        self.assertEqual(errors, [])
        self.assertEqual(bot, "dependabot")

    def test_dependabot_dockerfile_updates_pass(self):
        errors, bot = check_pr.validate(
            {
                "body": "Bumps eclipse-temurin from 25 to 26",
                "labels": [],
                "files": [
                    {"path": "control-plane/Dockerfile"},
                    {"path": "data-plane/Dockerfile"},
                    {"path": "algorithm/Dockerfile"},
                ],
                "author": {"login": "dependabot[bot]"},
                "headRefName": "dependabot/docker/control-plane/eclipse-temurin-26",
            }
        )
        self.assertEqual(errors, [])
        self.assertEqual(bot, "dependabot")

    def test_dependabot_out_of_scope_path_fails(self):
        errors, bot = check_pr.validate(
            {
                "body": "Bumps something",
                "labels": [],
                "files": [{"path": "frontend/src/App.tsx"}],
                "author": {"login": "dependabot[bot]"},
                "headRefName": "dependabot/npm_and_yarn/frontend/evil",
            }
        )
        self.assertEqual(bot, "dependabot")
        self.assertTrue(any("越界文件" in error for error in errors))

    def test_release_please_allowed_paths_pass(self):
        errors, bot = check_pr.validate(
            {
                "body": "chore(main): release 0.5.0",
                "labels": [],
                "files": [
                    {"path": "CHANGELOG.md"},
                    {"path": ".release-please-manifest.json"},
                    {"path": "deploy/helm/tcgp/Chart.yaml"},
                ],
                "author": {"login": "github-actions[bot]"},
                "headRefName": "release-please--branches--main--components--tcgp",
            }
        )
        self.assertEqual(errors, [])
        self.assertEqual(bot, "release-please")

    def test_release_please_out_of_scope_path_fails(self):
        errors, bot = check_pr.validate(
            {
                "body": "release",
                "labels": [],
                "files": [{"path": ".github/workflows/ci.yml"}],
                "author": {"login": "github-actions[bot]"},
                "headRefName": "release-please--branches--main",
            }
        )
        self.assertEqual(bot, "release-please")
        self.assertTrue(any("越界文件" in error for error in errors))


if __name__ == "__main__":
    unittest.main()
