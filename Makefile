SHELL := /bin/bash
STRICT ?= 0

.PHONY: help verify verify-strict contract-check contract-gen proto-gen frontend-gen smoke demo-smoke release-check frontend-verify control-verify data-verify algo-verify

help:
	@echo "make verify          # 本地校验（缺工具链时跳过对应模块）"
	@echo "make verify-strict   # 缺工具链即失败（CI 使用）"
	@echo "make contract-check  # 契约深度校验（OpenAPI/Proto/事件）"
	@echo "make contract-gen    # 由契约生成前端类型与 Go 代码（生成物不入库）"
	@echo "make smoke           # 健康检查冒烟"
	@echo "make release-check TAG=vX.Y.Z  # 校验 Release 资产、SBOM、Chart 与 digest"

verify: contract-check frontend-verify control-verify data-verify algo-verify

verify-strict:
	@$(MAKE) verify STRICT=1

contract-check:
	@python3 scripts/contract_check.py $(if $(filter 1,$(STRICT)),--strict,)

proto-gen:
	@if ! command -v buf >/dev/null 2>&1; then \
		if [ "$(STRICT)" = "1" ]; then echo "ERROR: buf 未安装"; exit 1; else echo "SKIP: buf 未安装"; exit 0; fi; \
	fi; \
	buf lint && buf generate

frontend-gen:
	@if ! command -v pnpm >/dev/null 2>&1; then \
		if [ "$(STRICT)" = "1" ]; then echo "ERROR: pnpm 未安装"; exit 1; else echo "SKIP: pnpm 未安装"; exit 0; fi; \
	fi; \
	cd frontend && pnpm gen:api

contract-gen: proto-gen frontend-gen

frontend-verify:
	@if command -v pnpm >/dev/null 2>&1; then \
		cd frontend && \
		if [ -f pnpm-lock.yaml ]; then pnpm install --frozen-lockfile; else pnpm install; fi && \
		pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm size:check && pnpm audit --prod --audit-level high || exit 1; \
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
	@bash tests/e2e/mainline-journey.sh
	@CONTROL_URL="$${CONTROL_URL:-http://localhost:28080/api/v1/health}" DATA_URL="$${DATA_URL:-http://localhost:28081/api/v1/health}" bash tests/e2e/smoke.sh
	@ROOT_DIR="$$(pwd)" COMPOSE_PROJECT_NAME="$${COMPOSE_PROJECT_NAME:-tcgp-mainline-e2e}" COMPOSE_OVERRIDE=tests/e2e/docker-compose.mainline.yml bash tests/e2e/detection-delivery.sh

demo-smoke:
	@bash tests/e2e/journey.sh

release-check:
	@if [ -z "$(TAG)" ]; then echo "用法: make release-check TAG=vX.Y.Z"; exit 1; fi
	@bash scripts/release/verify-release.sh "$(TAG)"
