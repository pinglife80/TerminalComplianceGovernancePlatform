#!/usr/bin/env python3
"""M2-06 发布流水线供应链门禁静态校验（不访问网络、不触发发布）。"""

from __future__ import annotations

import json
from pathlib import Path
import unittest

import yaml


ROOT = Path(__file__).resolve().parents[2]
RELEASE_WORKFLOW = ROOT / ".github/workflows/release.yml"


class _ComposeLoader(yaml.SafeLoader):
    """Compose 覆盖层使用 !override 标签，静态校验时按普通序列/映射解析。"""


def _construct_override(loader: yaml.Loader, node: yaml.Node):
    if isinstance(node, yaml.SequenceNode):
        return loader.construct_sequence(node)
    if isinstance(node, yaml.MappingNode):
        return loader.construct_mapping(node)
    return loader.construct_scalar(node)


_ComposeLoader.add_constructor("!override", _construct_override)


class ReleaseWorkflowSupplyChainTest(unittest.TestCase):
    def setUp(self) -> None:
        self.workflow = yaml.safe_load(RELEASE_WORKFLOW.read_text(encoding="utf-8"))
        self.jobs = self.workflow["jobs"]

    def steps(self, job: str) -> list[dict]:
        return self.jobs[job]["steps"]

    def find_step(self, job: str, *, name: str | None = None, uses_prefix: str | None = None) -> dict:
        for step in self.steps(job):
            if name is not None and step.get("name") == name:
                return step
            if uses_prefix is not None and str(step.get("uses", "")).startswith(uses_prefix):
                return step
        raise AssertionError(f"{job} 缺少步骤 name={name} uses_prefix={uses_prefix}")

    def test_release_approval_and_artifact_jobs_are_gated(self) -> None:
        approval = self.jobs["approval"]
        self.assertEqual(approval["environment"], "prod")
        self.assertIn("needs.release-meta.outputs.should_publish == 'true'", approval["if"])
        for job in ("publish-images", "publish-frontend", "publish-chart"):
            self.assertIn(
                "needs.release-meta.outputs.should_publish == 'true'",
                self.jobs[job]["if"],
                f"{job} 未受 release-meta 发布判定约束",
            )
            self.assertIn("approval", self.jobs[job]["needs"], f"{job} 未等待 prod 审批")
        finalize = self.jobs["finalize-release"]
        self.assertIn(
            "needs.release-meta.outputs.should_publish == 'true'",
            finalize["if"],
            "finalize-release 未受 release-meta 发布判定约束",
        )
        for job in ("publish-images", "publish-frontend", "publish-chart"):
            self.assertIn(job, finalize["needs"], f"finalize-release 未等待 {job}")

    def test_images_are_built_for_all_roles_with_immutable_tag_and_multi_arch(self) -> None:
        matrix = self.jobs["publish-images"]["strategy"]["matrix"]["include"]
        names = {item["name"] for item in matrix}
        self.assertEqual(names, {"control-plane", "data-plane", "algorithm", "frontend"})
        for item in matrix:
            self.assertIn(item["file"], {
                "control-plane/Dockerfile",
                "data-plane/Dockerfile",
                "algorithm/Dockerfile",
                "frontend/Dockerfile",
            })

        meta = self.find_step("publish-images", uses_prefix="docker/metadata-action")
        tags = meta["with"]["tags"]
        self.assertIn("type=raw,value=${{ needs.release-meta.outputs.tag }}", tags)
        self.assertNotIn("latest", tags.lower())

        build = self.find_step("publish-images", uses_prefix="docker/build-push-action")
        self.assertTrue(build["with"]["push"])
        self.assertEqual(build["with"]["platforms"], "linux/amd64,linux/arm64")

    def test_production_builds_do_not_enable_dev_identity(self) -> None:
        dockerfile = (ROOT / "frontend/Dockerfile").read_text(encoding="utf-8")
        self.assertIn("ARG VITE_AUTH_MODE=", dockerfile)
        self.assertIn("ENV VITE_AUTH_MODE=${VITE_AUTH_MODE}", dockerfile)

        images_build = self.find_step("publish-images", uses_prefix="docker/build-push-action")
        self.assertNotIn("VITE_AUTH_MODE", str(images_build.get("with", {})))
        frontend_build = self.find_step("publish-frontend", name="Build frontend")
        self.assertNotIn("VITE_AUTH_MODE=dev-headers", frontend_build["run"])

        dev_compose = yaml.safe_load(
            (ROOT / "deploy/compose/docker-compose.dev.yml").read_text(encoding="utf-8")
        )
        self.assertEqual(
            dev_compose["services"]["frontend"]["build"]["args"]["VITE_AUTH_MODE"],
            "oidc",
        )

    def test_dev_compose_bundles_local_test_idp_and_real_oidc_login(self) -> None:
        dev_compose = yaml.safe_load(
            (ROOT / "deploy/compose/docker-compose.dev.yml").read_text(encoding="utf-8")
        )
        services = dev_compose["services"]
        keycloak = services["keycloak"]
        self.assertNotIn(":latest", keycloak["image"])
        self.assertTrue(
            any("tcgp-realm.json" in str(volume) for volume in keycloak["volumes"]),
            "Keycloak 必须挂载预置 realm 配置",
        )

        env = services["control-plane"]["environment"]
        self.assertEqual(env["TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"], "false")
        self.assertEqual(env["AUTH_OIDC_ENABLED"], "true")
        self.assertEqual(env["AUTH_OIDC_INTERNAL_ISSUER"], "http://keycloak:8080/realms/tcgp")
        self.assertIn("/realms/tcgp", env["AUTH_OIDC_ISSUER"])
        self.assertIn("/api/v1/auth/callback", env["AUTH_OIDC_REDIRECT_URI"])
        self.assertEqual(env["AUTH_OIDC_COOKIE_SECURE"], "false")
        self.assertEqual(env["AUTH_OIDC_ALLOW_INSECURE_COOKIES"], "true")

        realm = json.loads(
            (ROOT / "deploy/compose/keycloak/tcgp-realm.json").read_text(encoding="utf-8")
        )
        self.assertEqual(realm["realm"], "tcgp")
        client = next(item for item in realm["clients"] if item["clientId"] == env["AUTH_OIDC_CLIENT_ID"])
        self.assertEqual(client["secret"], env["AUTH_OIDC_CLIENT_SECRET"])
        self.assertTrue(client["standardFlowEnabled"])
        self.assertFalse(client["implicitFlowEnabled"])
        self.assertFalse(client["directAccessGrantsEnabled"])
        self.assertIn("http://localhost:15173/api/v1/auth/callback", client["redirectUris"])
        self.assertIn("http://localhost:25173/api/v1/auth/callback", client["redirectUris"])
        self.assertIn("${DEV_FRONTEND_PORT:-15173}", env["AUTH_OIDC_REDIRECT_URI"])
        mapper_names = {mapper["name"] for mapper in client["protocolMappers"]}
        self.assertTrue({"groups", "tenant_id", "region_ids", "amr"} <= mapper_names)
        group_paths = {group["path"] for group in realm["groups"]}
        self.assertTrue(
            {
                "/tcgp-security-admin",
                "/tcgp-operator",
                "/tcgp-auditor",
                "/tcgp-observer",
            }
            <= group_paths
        )
        usernames = {user["username"] for user in realm["users"]}
        self.assertEqual(usernames, {"operator", "admin", "auditor", "viewer"})

        mainline_overlay = yaml.load(
            (ROOT / "tests/e2e/docker-compose.mainline.yml").read_text(encoding="utf-8"),
            Loader=_ComposeLoader,
        )
        mainline_env = mainline_overlay["services"]["control-plane"]["environment"]
        self.assertEqual(mainline_env["TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"], "true")
        self.assertEqual(mainline_env["AUTH_OIDC_ENABLED"], "false")

        recovery_overlay = yaml.load(
            (ROOT / "tests/e2e/docker-compose.recovery.yml").read_text(encoding="utf-8"),
            Loader=_ComposeLoader,
        )
        recovery_env = recovery_overlay["services"]["control-plane"]["environment"]
        self.assertEqual(recovery_env["TCGP_SECURITY_TRUSTED_HEADERS_ENABLED"], "true")
        self.assertEqual(recovery_env["AUTH_OIDC_ENABLED"], "false")

    def test_vulnerability_gate_runs_before_bom_and_signing(self) -> None:
        steps = self.steps("publish-images")
        names = [step.get("name") for step in steps]
        scan_index = names.index("Scan image for high/critical vulnerabilities")
        sbom_index = names.index("Generate SBOM")
        sign_index = names.index("Sign image")
        attest_index = names.index("Attest SBOM")
        self.assertLess(scan_index, sbom_index)
        self.assertLess(scan_index, sign_index)
        self.assertLess(scan_index, attest_index)

        scan = steps[scan_index]
        self.assertEqual(
            scan["uses"],
            "aquasecurity/trivy-action@0.35.0",
            "Trivy action 必须使用 GHSA-69fq-xp46-6x23 修复版本 0.35.0+",
        )
        self.assertEqual(scan["with"]["exit-code"], "1")
        self.assertEqual(scan["with"]["severity"], "CRITICAL,HIGH")
        self.assertEqual(scan["with"]["ignore-unfixed"], True)
        self.assertIn("steps.build.outputs.digest", scan["with"]["image-ref"])

    def test_sbom_and_cosign_steps_reference_immutable_digest(self) -> None:
        sbom = self.find_step("publish-images", name="Generate SBOM")
        self.assertTrue(str(sbom["uses"]).startswith("anchore/sbom-action@"))
        self.assertEqual(sbom["with"]["format"], "spdx-json")
        self.assertIn("steps.build.outputs.digest", sbom["with"]["image"])
        self.assertIn("sbom-${{ matrix.name }}.spdx.json", sbom["with"]["output-file"])

        sign = self.find_step("publish-images", name="Sign image")
        self.assertIn("cosign sign --yes", sign["run"])
        self.assertIn("steps.build.outputs.digest", sign["run"])

        attest = self.find_step("publish-images", name="Attest SBOM")
        self.assertIn("cosign attest --yes", attest["run"])
        self.assertIn("--type spdxjson", attest["run"])

        upload = self.find_step("publish-images", name="Upload SBOM to release")
        self.assertIn("sbom-${{ matrix.name }}.spdx.json", upload["run"])
        self.assertIn("gh release upload", upload["run"])

    def test_publish_chart_renders_production_values_with_required_digests(self) -> None:
        step = self.find_step("publish-chart", name="Package Helm chart")
        run = step["run"]
        self.assertIn("DIGEST=\"sha256:", run)
        self.assertIn("center-control-plane.yaml", run)
        self.assertIn("center-frontend.yaml", run)
        self.assertIn("region-data-plane.yaml", run)
        self.assertIn("--set image.digest=\"${DIGEST}\"", run)
        self.assertIn("--set migrations.image.digest=\"${DIGEST}\"", run)
        self.assertIn("--set config.DATA_PLANE_URL=https://region-gateway.example.com", run)
        self.assertIn("helm package deploy/helm/tcgp", run)
        self.assertIn("gh release upload \"${TAG}\"", run)

    def test_finalize_release_writes_notes_digests_and_self_verifies(self) -> None:
        finalize = self.jobs["finalize-release"]
        self.assertIn("actions/checkout", "\n".join(str(step.get("uses")) for step in finalize["steps"]))
        checkout = self.find_step("finalize-release", uses_prefix="actions/checkout")
        self.assertEqual(checkout["with"]["ref"], "${{ needs.release-meta.outputs.tag }}")

        write_step = self.find_step("finalize-release", name="Write release notes and digest manifest")
        run = write_step["run"]
        for expected in (
            "## 变了什么",
            "## 需要用户做什么",
            "## 已知问题",
            "for file in digests/*.txt",
            "cat digests/*.txt > release-digests.txt",
            "gh release edit",
            "gh release upload",
        ):
            self.assertIn(expected, run)

        verify = self.find_step(
            "finalize-release", name="Verify release artifacts, signatures and SBOM attestations"
        )
        self.assertIn("scripts/release/verify-release.sh", verify["run"])
        self.assertEqual(verify["env"]["CHECK_IMAGES"], "1")
        self.assertIn("GH_TOKEN", verify["env"])
        self.assertIn("GITHUB_REPOSITORY", verify["env"])

        install = self.find_step("finalize-release", uses_prefix="sigstore/cosign-installer")
        self.assertIn("cosign-release", install["with"])

    def test_workflow_permissions_are_scoped_and_no_write_all(self) -> None:
        permissions = self.workflow["permissions"]
        self.assertNotEqual(permissions, "write-all")
        for key in ("contents", "packages", "id-token"):
            self.assertEqual(permissions[key], "write", f"发布流水线缺少 {key}: write")


if __name__ == "__main__":
    unittest.main()
