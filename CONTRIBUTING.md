# 开发约定

## 项目配置

- 等级：L3
- 前端：React 18 + TypeScript + Ant Design 5，pnpm
- 控制面：Java 17 + Spring Boot 3.1，Maven（wrapper 生成后统一用 `./mvnw`）
- 数据面：Go 1.22
- 算法：Python 3.11，uv
- 仓库形态：monorepo
- 部署产物：中心/区域镜像 + Helm Chart
- 默认分支：`main`
- 发布节奏：每周平台版本，区域 5% → 25% → 100% 灰度
- 仓库可见性：private（脱敏要求与可见性无关）

## 常用命令

- 本地校验：`make verify`
- 严格校验（缺工具链即失败）：`make verify-strict`
- 前端：`pnpm --dir frontend lint && pnpm --dir frontend typecheck && pnpm --dir frontend test`
- 控制面：`cd control-plane && ./mvnw -B verify`（有 wrapper 后）
- 数据面：`cd data-plane && go test -race ./...`
- 算法：`cd algorithm && uv sync --frozen && uv run pytest`
- 契约：`make contract-check`
- 冒烟：`make smoke`

## 分支与提交

- 分支：`feat|fix|docs|chore|refactor|perf|test|ci/<issue号>-<描述>`
- 提交：Conventional Commits，header ≤ 72 字符（subject ≤ 60）
- 合并：Squash only，合并后删除分支

## 流程入口

见 `docs/playbook.md`（P0–P8）。工程规范见 `规范/规范索引.md`，设计基线见 `docs/design/system-design.md`。
