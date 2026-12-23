#!/usr/bin/env bash
# 校验指定 Release 的发布产物是否齐全且相互一致。
# 用法: bash scripts/release/verify-release.sh vX.Y.Z
# 可选: CHECK_IMAGES=1 启用镜像架构与 cosign 签名校验（需要 docker/cosign 与仓库权限）。
set -euo pipefail

usage() {
  echo "用法: bash scripts/release/verify-release.sh vX.Y.Z"
}

TAG="${1:-}"
if [[ -z "$TAG" ]]; then
  usage
  exit 1
fi
if [[ "$TAG" != v* ]]; then
  echo "FAIL: TAG 必须以 v 开头，例如 v0.2.5"
  exit 1
fi

VERSION="${TAG#v}"
REPO="${GITHUB_REPOSITORY:-$(gh repo view --json nameWithOwner -q .nameWithOwner)}"
COSIGN_IDENTITY_REGEXP="${COSIGN_IDENTITY_REGEXP:-https://github.com/${REPO}/.github/workflows/release.yml@refs/(heads/main|tags/.*)}"
COSIGN_OIDC_ISSUER="${COSIGN_OIDC_ISSUER:-https://token.actions.githubusercontent.com}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

fail=0
pass() { echo "PASS: $*"; }
bad() { echo "FAIL: $*"; fail=1; }
skip() { echo "SKIP: $*"; }

if ! gh release view "$TAG" --repo "$REPO" \
  --json isDraft,isPrerelease,assets,body > "$TMP/release.json"; then
  bad "无法读取 Release $TAG"
  exit 1
fi

if python3 - "$TMP/release.json" "$TAG" "$VERSION" <<'PY'
import json
import sys

release = json.load(open(sys.argv[1], encoding="utf-8"))
tag, version = sys.argv[2], sys.argv[3]
required = {
    "release-digests.txt",
    "sbom-control-plane.spdx.json",
    "sbom-data-plane.spdx.json",
    "sbom-algorithm.spdx.json",
    "sbom-frontend.spdx.json",
    f"tcgp-frontend-{tag}.tar.gz",
    f"tcgp-{version}.tgz",
}
names = {asset["name"]: asset["size"] for asset in release.get("assets", [])}
errors = []
if release.get("isDraft") or release.get("isPrerelease"):
    errors.append("Release 仍为 draft 或 prerelease")
for name in sorted(required):
    if name not in names:
        errors.append(f"缺少资产 {name}")
    elif names[name] <= 0:
        errors.append(f"资产为空 {name}")
if errors:
    print("\n".join(errors))
    sys.exit(1)
PY
then
  pass "Release 非 draft/prerelease，7 个资产齐全"
else
  bad "Release 状态或资产清单不完整"
fi

if ! gh release download "$TAG" --repo "$REPO" -D "$TMP/assets"; then
  bad "下载 Release 资产失败"
  exit 1
fi

if python3 - "$TMP/assets" <<'PY'
import json
import sys
from pathlib import Path

root = Path(sys.argv[1])
errors = []
for name in (
    "sbom-control-plane.spdx.json",
    "sbom-data-plane.spdx.json",
    "sbom-algorithm.spdx.json",
    "sbom-frontend.spdx.json",
):
    data = json.loads((root / name).read_text(encoding="utf-8"))
    if data.get("spdxVersion") != "SPDX-2.3":
        errors.append(f"{name} 不是 SPDX-2.3")
    if not data.get("packages"):
        errors.append(f"{name} 没有 packages")
if errors:
    print("\n".join(errors))
    sys.exit(1)
PY
then
  pass "4 份 SBOM 均为 SPDX-2.3"
else
  bad "SBOM 格式校验失败"
fi

mkdir -p "$TMP/chart"
if tar -xzf "$TMP/assets/tcgp-${VERSION}.tgz" -C "$TMP/chart" \
  && [[ -f "$TMP/chart/tcgp/Chart.yaml" ]]; then
  chart_version="$(awk '/^version:/{print $2; exit}' "$TMP/chart/tcgp/Chart.yaml")"
  chart_app="$(awk '/^appVersion:/{gsub(/"/, "", $2); print $2; exit}' "$TMP/chart/tcgp/Chart.yaml")"
  if [[ "$chart_version" == "$VERSION" && "$chart_app" == "$VERSION" ]]; then
    pass "Chart version/appVersion 均为 $VERSION"
  else
    bad "Chart 版本不一致：version=$chart_version appVersion=$chart_app"
  fi
else
  bad "Chart 包无法解压或缺少 Chart.yaml"
fi

# 先落盘再匹配：避免 grep -q 提前退出导致 tar 收到 SIGPIPE，被 pipefail 误判为失败。
if tar -tzf "$TMP/assets/tcgp-frontend-${TAG}.tar.gz" > "$TMP/frontend-files.txt" \
  && grep -q 'index\.html$' "$TMP/frontend-files.txt"; then
  pass "前端包包含 index.html"
else
  bad "前端包缺少 index.html"
fi

if python3 - "$TMP/assets/release-digests.txt" "$TMP/release.json" <<'PY'
import json
import re
import sys
from pathlib import Path

required = {"control-plane", "data-plane", "algorithm", "frontend"}
entries = {}
errors = []
for line in Path(sys.argv[1]).read_text(encoding="utf-8").splitlines():
    if not line.strip():
        continue
    if "=" not in line:
        errors.append(f"无法解析 digest 行：{line}")
        continue
    key, ref = line.split("=", 1)
    if key not in required:
        errors.append(f"未知镜像键：{key}")
        continue
    if not re.search(r"@sha256:[0-9a-f]{64}$", ref):
        errors.append(f"{key} 未固定到 sha256 digest：{ref}")
        continue
    entries[key] = ref
missing = required - set(entries)
if missing:
    errors.append(f"缺少镜像 digest：{', '.join(sorted(missing))}")
body = json.load(open(sys.argv[2], encoding="utf-8")).get("body") or ""
for key, ref in sorted(entries.items()):
    if ref not in body:
        errors.append(f"Release Notes 未包含 {key} 的 digest")
if errors:
    print("\n".join(errors))
    sys.exit(1)
PY
then
  pass "4 个镜像 digest 固定且与 Release Notes 一致"
else
  bad "digest 清单校验失败"
fi

if [[ "${CHECK_IMAGES:-0}" == "1" ]]; then
  if command -v cosign >/dev/null 2>&1; then
    while IFS='=' read -r key ref; do
      [[ -n "$key" ]] || continue
      if cosign verify "$ref" \
        --certificate-identity-regexp "${COSIGN_IDENTITY_REGEXP}" \
        --certificate-oidc-issuer "${COSIGN_OIDC_ISSUER}" >/dev/null 2>&1; then
        pass "cosign 签名有效：$key"
      else
        bad "cosign 签名校验失败：$key"
      fi
      if cosign verify-attestation "$ref" \
        --type spdxjson \
        --certificate-identity-regexp "${COSIGN_IDENTITY_REGEXP}" \
        --certificate-oidc-issuer "${COSIGN_OIDC_ISSUER}" >/dev/null 2>&1; then
        pass "cosign SBOM 证明有效：$key"
      else
        bad "cosign SBOM 证明校验失败：$key"
      fi
    done < "$TMP/assets/release-digests.txt"
  else
    skip "未安装 cosign，跳过签名与 SBOM 证明校验"
  fi

  if command -v docker >/dev/null 2>&1; then
    while IFS='=' read -r key ref; do
      [[ -n "$key" ]] || continue
      if docker buildx imagetools inspect "$ref" 2>/dev/null | grep -q 'linux/amd64' \
        && docker buildx imagetools inspect "$ref" 2>/dev/null | grep -q 'linux/arm64'; then
        pass "多架构镜像：$key"
      else
        bad "镜像架构校验失败或无法访问：$key"
      fi
    done < "$TMP/assets/release-digests.txt"
  else
    skip "未安装 docker，跳过架构校验"
  fi
else
  skip "镜像架构与 cosign 校验（设置 CHECK_IMAGES=1 启用）"
fi

if [[ "$fail" -ne 0 ]]; then
  echo "verify-release: FAIL ($TAG)"
  exit 1
fi

echo "verify-release: PASS ($TAG)"
