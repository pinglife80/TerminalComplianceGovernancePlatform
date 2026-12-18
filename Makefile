SHELL := /bin/bash
STRICT ?= 0

.PHONY: help verify verify-strict contract-check smoke release-check frontend-verify control-verify data-verify algo-verify

help:
	@echo "make verify          # 本地校验（缺工具链时跳过对应模块）"
	@echo "make verify-strict   # 缺工具链即失败（CI 使用）"
	@echo "make contract-check  # 契约基础校验"
	@echo "make smoke           # 健康检查冒烟"
	@echo "make release-check TAG=vX.Y.Z  # 校验 Release 资产、SBOM、Chart 与 digest"

verify: contract-check frontend-verify control-verify data-verify algo-verify

verify-strict:
	@$(MAKE) verify STRICT=1

contract-check:
	@python3 scripts/contract_check.py

frontend-verify:
	@if command -v pnpm >/dev/null 2>&1; then \
		cd frontend && \
		if [ -f pnpm-lock.yaml ]; then pnpm install --frozen-lockfile; else pnpm install; fi && \
		pnpm lint && pnpm typecheck && pnpm test && pnpm build || exit 1; \
	else \
		if [ "$(STRICT)" = "1" ]; then echo "ERROR: pnpm 未安装"; exit 1; else echo "SKIP: pnpm 未安装"; fi; \
	fi

control-verify:
	@if [ -x control-plane/mvnw ]; then \
		cd control-plane && ./mvnw -B verify || exit 1; \
	elif command -v mvn >/dev/null 2>&1; then \
		cd control-plane && mvn -B verify || exit 1; \
	else \
		if [ "$(STRICT)" = "1" ]; then echo "ERROR: Maven 未安装且无 mvnw"; exit 1; else echo "SKIP: Maven 未安装"; fi; \
	fi

data-verify:
	@if command -v go >/dev/null 2>&1; then \
		cd data-plane && go vet ./... && go test -race ./... && go build ./... || exit 1; \
	else \
		if [ "$(STRICT)" = "1" ]; then echo "ERROR: Go 未安装"; exit 1; else echo "SKIP: Go 未安装"; fi; \
	fi

algo-verify:
	@if command -v uv >/dev/null 2>&1; then \
		cd algorithm && uv sync --frozen && uv run ruff check . && uv run pytest || exit 1; \
	else \
		if [ "$(STRICT)" = "1" ]; then echo "ERROR: uv 未安装"; exit 1; else echo "SKIP: uv 未安装"; fi; \
	fi

smoke:
	@bash tests/e2e/smoke.sh

release-check:
	@if [ -z "$(TAG)" ]; then echo "用法: make release-check TAG=vX.Y.Z"; exit 1; fi
	@bash scripts/release/verify-release.sh "$(TAG)"
