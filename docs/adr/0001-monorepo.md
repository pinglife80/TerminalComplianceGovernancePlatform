# ADR-0001 采用 monorepo 管理多语言模块

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-18 |
| 关联文档 | M1 仓库骨架 |
| 决策者 | 架构组 |
| 关联 Issue | M1 仓库骨架 |
| 状态说明 | accepted |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 背景

平台包含前端、控制面、数据面、算法与契约五类产物，由 1 人 + 1 个 AI 助手维护。多仓库会带来跨仓库契约同步、版本对齐与 CI 重复配置成本。

## 选项

1. monorepo：一次提交可同时修改契约、实现与部署；CI 用路径过滤控制耗时。
2. 多仓库：边界清晰，但契约与版本同步复杂，超出单人维护能力。

## 决策

采用 monorepo，目录按 `frontend/`、`control-plane/`、`data-plane/`、`algorithm/`、`contracts/`、`deploy/` 划分，`contracts/` 为唯一契约源。

## 后果

- 正面：契约变更与实现同 PR 评审；统一门禁与版本发布。
- 负面：仓库体积增长、CI 可能变慢；通过 paths-filter、缓存与按模块执行缓解。
- 后续：M2 评估是否拆分镜像构建流水线。

## M2 镜像流水线拆分评估（2026-12-22）

- 现状证据：`.github/workflows/release.yml` 以单个 release workflow 串联 `release-please` → `release-meta` → `prod` Environment 人工审批 → 四镜像 matrix `publish-images` → SBOM/cosign/前端包/Chart/digest 清单汇总，保证一次发布产物原子校验收口；`.github/workflows/ci.yml` 已用 `dorny/paths-filter` 按模块触发 verify/迁移/隔离/覆盖率等作业，并缓存 Maven/Go/pnpm 依赖。
- 评估结论：M2 阶段**不拆分**镜像构建流水线，保留 monorepo + 单 release workflow matrix + CI paths-filter。当前由 1 人 + 1 个 AI 助手维护，跨仓库拆分会使契约、版本号、审批人、digest 清单与回滚证据分散到多条流水线，增加协调成本且削弱“一次审批原子发布”的可追溯性；现有单工作流已满足不可变 digest 与最小权限要求。
- 重新评估触发条件：维护人数或独立权限域需要隔离发布、单次矩阵构建耗时/排队影响发布时效、镜像与产物数量显著增加、或供应链合规要求独立审批边界时，再评估拆分并更新本 ADR。
