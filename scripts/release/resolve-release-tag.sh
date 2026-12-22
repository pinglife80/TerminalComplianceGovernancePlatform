#!/usr/bin/env bash
# 解析本次 workflow 运行应否发布制品及目标 tag。
# 输出 should_publish=true|false 与 tag=vX.Y.Z，写入 GITHUB_OUTPUT（未设置时输出到 stdout）。
set -euo pipefail

EVENT_NAME="${EVENT_NAME:-}"
RELEASE_CREATED="${RELEASE_CREATED:-false}"
RELEASE_PLEASE_TAG="${RELEASE_PLEASE_TAG:-}"
RELEASE_EVENT_TAG="${RELEASE_EVENT_TAG:-}"
INPUT_TAG="${INPUT_TAG:-}"

publish=false
tag=""

case "${EVENT_NAME}" in
  push)
    if [[ "${RELEASE_CREATED}" == "true" ]]; then
      publish=true
      tag="${RELEASE_PLEASE_TAG}"
    fi
    ;;
  release)
    publish=true
    tag="${RELEASE_EVENT_TAG}"
    ;;
  workflow_dispatch)
    publish=true
    tag="${INPUT_TAG}"
    ;;
  *)
    echo "FAIL: 不支持的 EVENT_NAME=${EVENT_NAME}；仅允许 push/release/workflow_dispatch" >&2
    exit 1
    ;;
esac

if [[ "${publish}" == "true" ]]; then
  if [[ -z "${tag}" ]]; then
    echo "FAIL: 缺少发布 tag（event=${EVENT_NAME}）" >&2
    exit 1
  fi
  if [[ ${#tag} -gt 64 || ! "${tag}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
    echo "FAIL: 非法发布 tag 格式，必须匹配 vX.Y.Z 或 vX.Y.Z-<prerelease>" >&2
    exit 1
  fi
fi

if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
  {
    printf 'should_publish=%s\n' "${publish}"
    printf 'tag=%s\n' "${tag}"
  } >> "${GITHUB_OUTPUT}"
else
  printf 'should_publish=%s\n' "${publish}"
  printf 'tag=%s\n' "${tag}"
fi
