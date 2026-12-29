# 开发约定

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-CONTRIB-001 |
| 版本 | V1.3 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-27 | 项目配置前端技术栈同步为 React 19 / TypeScript 5 / Ant Design 6 / Vite 8（ADR-0017） | 开发者 | 开发约定 |
| V1.2 | 2026-12-29 | 控制面技术栈同步为 Java 17 + Spring Boot 4.2.1（ADR-0018），适用基线同步 playbook V2.2 | 开发者 | 开发约定 |
| V1.3 | 2026-12-29 | 入库 Maven Wrapper（Maven 3.9.11，`./mvnw`），同步控制面构建命令与适用基线 playbook V2.4 | 开发者 | 开发约定 |

## 项目配置

- 等级：L3
- 前端：React 19 + TypeScript 5 + Ant Design 6 + Vite 8，pnpm
- 控制面：Java 17 + Spring Boot 4.2.1（ADR-0018），Maven（仓库内 Maven Wrapper `./mvnw`，Maven 3.9.11）
- 数据面：Go 1.26
- 算法：Python 3.11，uv
- 仓库形态：monorepo
- 部署产物：中心/区域镜像 + Helm Chart
- 默认分支：`main`
- 发布节奏：每周平台版本，区域 5% → 25% → 100% 灰度
- 仓库可见性：public（脱敏要求与可见性无关）

## 常用命令

- 本地校验：`make verify`
- 严格校验（缺工具链即失败）：`make verify-strict`
- 前端：`pnpm --dir frontend gen:api && pnpm --dir frontend lint && pnpm --dir frontend typecheck && pnpm --dir frontend test && pnpm --dir frontend build && pnpm --dir frontend size:check && pnpm --dir frontend audit`
- 控制面：`cd control-plane && ./mvnw -B verify`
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
