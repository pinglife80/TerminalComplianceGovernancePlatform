#!/usr/bin/env python3
"""Release 解析与产物校验脚本回归测试（M2-06 #214）。

只使用合成 fixture 与 PATH 中的伪 gh 命令，不访问网络、不触发真实发布。
"""

from __future__ import annotations

import json
import os
import shutil
import stat
import subprocess
import tarfile
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]
RESOLVE_SCRIPT = ROOT / "scripts/release/resolve-release-tag.sh"
VERIFY_SCRIPT = ROOT / "scripts/release/verify-release.sh"
TAG = "v1.2.3"
VERSION = "1.2.3"
REPO = "pinglife80/TerminalComplianceGovernancePlatform"
DIGESTS = [
    ("control-plane", "ghcr.io/pinglife80/tcgp-control-plane@sha256:" + "a" * 64),
    ("data-plane", "ghcr.io/pinglife80/tcgp-data-plane@sha256:" + "b" * 64),
    ("algorithm", "ghcr.io/pinglife80/tcgp-algorithm@sha256:" + "c" * 64),
    ("frontend", "ghcr.io/pinglife80/tcgp-frontend@sha256:" + "d" * 64),
]
REQUIRED_ASSETS = [
    "release-digests.txt",
    "sbom-control-plane.spdx.json",
    "sbom-data-plane.spdx.json",
    "sbom-algorithm.spdx.json",
    "sbom-frontend.spdx.json",
    f"tcgp-frontend-{TAG}.tar.gz",
    f"tcgp-{VERSION}.tgz",
]

MOCK_GH = """\
#!/usr/bin/env python3
import os
import shutil
import sys
from pathlib import Path

fixture = Path(os.environ["RELEASE_FIXTURE_DIR"])
args = sys.argv[1:]
if args[:2] == ["release", "view"]:
    sys.stdout.write((fixture / "release.json").read_text(encoding="utf-8"))
elif args[:2] == ["release", "download"]:
    destination = Path(args[args.index("-D") + 1])
    destination.mkdir(parents=True, exist_ok=True)
    for item in (fixture / "assets").iterdir():
        shutil.copy2(item, destination / item.name)
else:
    sys.stderr.write(f"unexpected gh args: {args}")
    sys.exit(2)
"""

MOCK_COSIGN = """\
#!/usr/bin/env python3
import os
import sys

args = sys.argv[1:]
with open(os.environ["MOCK_TOOL_LOG"], "a", encoding="utf-8") as handle:
    handle.write("cosign " + " ".join(args) + "\\n")
if args[:1] == ["verify"]:
    sys.exit(1 if os.environ.get("MOCK_COSIGN_VERIFY_FAIL") == "1" else 0)
if args[:1] == ["verify-attestation"]:
    sys.exit(1 if os.environ.get("MOCK_COSIGN_ATTEST_FAIL") == "1" else 0)
sys.stderr.write(f"unexpected cosign args: {args}")
sys.exit(2)
"""

MOCK_DOCKER = """\
#!/usr/bin/env python3
import os
import sys

args = sys.argv[1:]
with open(os.environ["MOCK_TOOL_LOG"], "a", encoding="utf-8") as handle:
    handle.write("docker " + " ".join(args) + "\\n")
if args[:2] == ["buildx", "imagetools"]:
    if os.environ.get("MOCK_DOCKER_ARCH_FAIL") == "1":
        print("linux/amd64")
    else:
        print("linux/amd64")
        print("linux/arm64")
    sys.exit(0)
sys.stderr.write(f"unexpected docker args: {args}")
sys.exit(2)
"""


def create_tar(path: Path, files: dict[str, str]) -> None:
    with tarfile.open(path, "w:gz") as archive:
        for name, content in files.items():
            payload = content.encode("utf-8")
            info = tarfile.TarInfo(name)
            info.size = len(payload)
            info.mode = 0o644
            import io

            archive.addfile(info, io.BytesIO(payload))


class ResolveReleaseTagTest(unittest.TestCase):
    def run_resolve(self, **env_values: str) -> tuple[subprocess.CompletedProcess[str], dict[str, str]]:
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "github-output"
            output.write_text("", encoding="utf-8")
            env = os.environ.copy()
            env.update(
                {
                    "EVENT_NAME": "",
                    "RELEASE_CREATED": "false",
                    "RELEASE_PLEASE_TAG": "",
                    "RELEASE_EVENT_TAG": "",
                    "INPUT_TAG": "",
                    "GITHUB_OUTPUT": str(output),
                }
            )
            env.update(env_values)
            result = subprocess.run(
                ["bash", str(RESOLVE_SCRIPT)],
                env=env,
                text=True,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                check=False,
            )
            outputs = {}
            for line in output.read_text(encoding="utf-8").splitlines():
                if "=" in line:
                    key, value = line.split("=", 1)
                    outputs[key] = value
            return result, outputs

    def test_push_publishes_only_when_release_created(self) -> None:
        result, outputs = self.run_resolve(
            EVENT_NAME="push",
            RELEASE_CREATED="true",
            RELEASE_PLEASE_TAG=TAG,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(outputs, {"should_publish": "true", "tag": TAG})

        result, outputs = self.run_resolve(EVENT_NAME="push", RELEASE_CREATED="false")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(outputs, {"should_publish": "false", "tag": ""})

    def test_release_event_and_workflow_dispatch_publish_with_valid_tag(self) -> None:
        result, outputs = self.run_resolve(
            EVENT_NAME="release",
            RELEASE_EVENT_TAG="v1.2.3-rc.1",
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(outputs, {"should_publish": "true", "tag": "v1.2.3-rc.1"})

        result, outputs = self.run_resolve(
            EVENT_NAME="workflow_dispatch",
            INPUT_TAG=TAG,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(outputs, {"should_publish": "true", "tag": TAG})

    def test_missing_or_invalid_tag_and_unsupported_event_fail(self) -> None:
        cases = [
            ({"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": ""}, "缺少发布 tag"),
            ({"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": "1.2.3"}, "非法发布 tag"),
            ({"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": "v1.2"}, "非法发布 tag"),
            ({"EVENT_NAME": "workflow_dispatch", "INPUT_TAG": "v1.2.3;rm -rf /"}, "非法发布 tag"),
            ({"EVENT_NAME": "release", "RELEASE_EVENT_TAG": ""}, "缺少发布 tag"),
            ({"EVENT_NAME": "schedule"}, "不支持的 EVENT_NAME"),
        ]
        for env_values, expected in cases:
            with self.subTest(env=env_values):
                result, _ = self.run_resolve(**env_values)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn(expected, result.stderr)


class VerifyReleaseScriptTest(unittest.TestCase):
    def setUp(self) -> None:
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.fixture_dir = self.root / "fixture"
        self.assets = self.fixture_dir / "assets"
        self.assets.mkdir(parents=True)
        self.bin_dir = self.root / "bin"
        self.bin_dir.mkdir()
        gh = self.bin_dir / "gh"
        gh.write_text(MOCK_GH, encoding="utf-8")
        gh.chmod(gh.stat().st_mode | stat.S_IXUSR)
        for name, script in (("cosign", MOCK_COSIGN), ("docker", MOCK_DOCKER)):
            tool = self.bin_dir / name
            tool.write_text(script, encoding="utf-8")
            tool.chmod(tool.stat().st_mode | stat.S_IXUSR)
        self.tool_log = self.root / "tool-calls.log"
        self.write_valid_fixture()

    def write_valid_fixture(self) -> None:
        digest_text = "\n".join(f"{key}={ref}" for key, ref in DIGESTS) + "\n"
        (self.assets / "release-digests.txt").write_text(digest_text, encoding="utf-8")
        for name in (
            "sbom-control-plane.spdx.json",
            "sbom-data-plane.spdx.json",
            "sbom-algorithm.spdx.json",
            "sbom-frontend.spdx.json",
        ):
            (self.assets / name).write_text(
                json.dumps(
                    {
                        "spdxVersion": "SPDX-2.3",
                        "packages": [{"name": name.removesuffix(".spdx.json")}],
                    }
                ),
                encoding="utf-8",
            )
        create_tar(
            self.assets / f"tcgp-frontend-{TAG}.tar.gz",
            {"dist/index.html": "<html>ok</html>"},
        )
        create_tar(
            self.assets / f"tcgp-{VERSION}.tgz",
            {
                "tcgp/Chart.yaml": (
                    "apiVersion: v2\nname: tcgp\n"
                    f"version: {VERSION}\nappVersion: \"{VERSION}\"\n"
                )
            },
        )
        body = "## 变了什么\n\n" + "\n".join(ref for _, ref in DIGESTS) + "\n"
        release = {
            "isDraft": False,
            "isPrerelease": False,
            "body": body,
            "assets": [
                {"name": name, "size": (self.assets / name).stat().st_size}
                for name in REQUIRED_ASSETS
            ],
        }
        self.write_release_json(release)

    def write_release_json(self, release: dict) -> None:
        (self.fixture_dir / "release.json").write_text(
            json.dumps(release, ensure_ascii=False), encoding="utf-8"
        )

    def release_json(self) -> dict:
        return json.loads((self.fixture_dir / "release.json").read_text(encoding="utf-8"))

    def run_verify(self, **extra_env: str) -> subprocess.CompletedProcess[str]:
        env = os.environ.copy()
        env.update(
            {
                "GITHUB_REPOSITORY": REPO,
                "RELEASE_FIXTURE_DIR": str(self.fixture_dir),
                "MOCK_TOOL_LOG": str(self.tool_log),
                "PATH": f"{self.bin_dir}{os.pathsep}{env.get('PATH', '')}",
            }
        )
        env.update(extra_env)
        return subprocess.run(
            ["bash", str(VERIFY_SCRIPT), TAG],
            cwd=ROOT,
            env=env,
            text=True,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            check=False,
        )

    def test_valid_fixture_passes_end_to_end(self) -> None:
        result = self.run_verify()
        self.assertEqual(result.returncode, 0, result.stderr + result.stdout)
        self.assertIn("Release 非 draft/prerelease，7 个资产齐全", result.stdout)
        self.assertIn("4 份 SBOM 均为 SPDX-2.3", result.stdout)
        self.assertIn(f"Chart version/appVersion 均为 {VERSION}", result.stdout)
        self.assertIn("前端包包含 index.html", result.stdout)
        self.assertIn("4 个镜像 digest 固定且与 Release Notes 一致", result.stdout)
        self.assertIn(f"verify-release: PASS ({TAG})", result.stdout)

    def test_missing_asset_or_draft_release_fails(self) -> None:
        release = self.release_json()
        release["assets"] = [
            asset for asset in release["assets"] if asset["name"] != "sbom-frontend.spdx.json"
        ]
        self.write_release_json(release)
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("缺少资产 sbom-frontend.spdx.json", result.stdout)

        self.write_valid_fixture()
        release = self.release_json()
        release["isDraft"] = True
        self.write_release_json(release)
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Release 仍为 draft 或 prerelease", result.stdout)

    def test_invalid_sbom_version_and_empty_packages_fail(self) -> None:
        sbom = self.assets / "sbom-data-plane.spdx.json"
        original = sbom.read_text(encoding="utf-8")
        sbom.write_text(original.replace("SPDX-2.3", "SPDX-2.2"), encoding="utf-8")
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("sbom-data-plane.spdx.json 不是 SPDX-2.3", result.stdout)

        sbom.write_text(
            json.dumps({"spdxVersion": "SPDX-2.3", "packages": []}), encoding="utf-8"
        )
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("sbom-data-plane.spdx.json 没有 packages", result.stdout)

    def test_chart_version_mismatch_and_frontend_missing_index_fail(self) -> None:
        create_tar(
            self.assets / f"tcgp-{VERSION}.tgz",
            {"tcgp/Chart.yaml": f"apiVersion: v2\nname: tcgp\nversion: 9.9.9\nappVersion: \"{VERSION}\"\n"},
        )
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Chart 版本不一致", result.stdout)

        self.write_valid_fixture()
        create_tar(
            self.assets / f"tcgp-frontend-{TAG}.tar.gz",
            {"dist/other.txt": "missing index"},
        )
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("前端包缺少 index.html", result.stdout)

    def test_invalid_digest_missing_key_and_notes_mismatch_fail(self) -> None:
        digest_file = self.assets / "release-digests.txt"
        digest_file.write_text(
            "control-plane=ghcr.io/pinglife80/tcgp-control-plane:v1.2.3\n",
            encoding="utf-8",
        )
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("未固定到 sha256 digest", result.stdout)
        self.assertIn("缺少镜像 digest", result.stdout)

        lines = [f"{key}={ref}" for key, ref in DIGESTS if key != "algorithm"]
        digest_file.write_text("\n".join(lines) + "\n", encoding="utf-8")
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("缺少镜像 digest：algorithm", result.stdout)

        self.write_valid_fixture()
        release = self.release_json()
        release["body"] = "## 变了什么\n\n" + DIGESTS[0][1] + "\n"
        self.write_release_json(release)
        result = self.run_verify()
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Release Notes 未包含", result.stdout)

    def test_image_signature_attestation_and_architecture_verification(self) -> None:
        result = self.run_verify(CHECK_IMAGES="1")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        for key, _ in DIGESTS:
            self.assertIn(f"cosign 签名有效：{key}", result.stdout)
            self.assertIn(f"cosign SBOM 证明有效：{key}", result.stdout)
            self.assertIn(f"多架构镜像：{key}", result.stdout)
        calls = self.tool_log.read_text(encoding="utf-8")
        self.assertEqual(calls.count("cosign verify "), 4)
        self.assertEqual(calls.count("cosign verify-attestation "), 4)
        self.assertIn("--type spdxjson", calls)
        self.assertIn(
            "--certificate-identity-regexp https://github.com/pinglife80/"
            "TerminalComplianceGovernancePlatform/.github/workflows/release.yml@refs/(heads/main|tags/.*)",
            calls,
        )
        self.assertEqual(calls.count("docker buildx imagetools inspect"), 8)

        self.tool_log.write_text("", encoding="utf-8")
        result = self.run_verify(CHECK_IMAGES="1", MOCK_COSIGN_VERIFY_FAIL="1")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("cosign 签名校验失败：control-plane", result.stdout)

        result = self.run_verify(CHECK_IMAGES="1", MOCK_COSIGN_ATTEST_FAIL="1")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("cosign SBOM 证明校验失败：control-plane", result.stdout)

        result = self.run_verify(CHECK_IMAGES="1", MOCK_DOCKER_ARCH_FAIL="1")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("镜像架构校验失败或无法访问：control-plane", result.stdout)


if __name__ == "__main__":
    unittest.main()
