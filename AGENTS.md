# 任务执行契约

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-AGENTS-001 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-29 | 适用基线同步 docs/playbook.md V2.3（文档全量复审） | 开发者 | 文档治理 |

本文件约束所有在本仓库内工作的 AI 助手与开发者。`docs/playbook.md`、`docs/design/system-design.md` 与 `规范/` 是唯一事实源，本文件负责保证它们被执行。

## 1. 每次任务开始前

必须先完成并回传以下四项，缺一项不得开始改代码：

1. **改动类型**：按 `规范/规范索引.md` §2 选择（页面、接口、规则、处置、迁移、模型、发布、安全）。
2. **必读材料**：列出适用的规范编号与章节，以及 `docs/design/system-design.md` 对应章节或 ADR。
3. **验收方式**：列出可执行命令，例如 `make verify-strict`、`make contract-check`、`helm lint deploy/helm/*`、`make release-check TAG=vX.Y.Z`。
4. **不做范围**：明确本次不碰的模块、环境与数据。

## 2. 输出格式

按 `docs/playbook.md` §0.3 回传：

```text
[Px.y] 动作：
命令：
结果：
验收：PASS/FAIL
```

验收 FAIL 不得进入下一步，应就地修复或停止并报告。

## 3. 编码门禁

- 任何提交前执行 `make verify-strict`。
- 改动 `contracts/**`：额外执行 `make contract-check`，并在 PR 写明兼容性结论。
- 改动 `deploy/**`：额外执行 `helm lint deploy/helm/*`，并同步 `docs/runbook.md`。
- 涉及多租户、审计、L3 脱敏、处置幂等、迁移回滚的改动必须有对应测试，并在测试名或注释中标注规范编号。
- 禁止：使用 `latest` 标签、明文密钥、跳过测试、绕过或关闭门禁。

## 4. PR 门禁

PR 必须满足：

- 包含 `Closes #<issue>`；
- 写明关联设计章节与适用规范条款；
- 附命令输出或 CI run URL 作为证据；
- 勾选 G4 全部检查项。

CI 的 `compliance` job 会自动校验；合并前必须全绿。仓库 `main` 分支保护（`protection.json` 与在线配置）要求 8 项 required checks：`verify`、`secret-scan`、`docs`、`compliance`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage`；如新增必需检查须同步更新 `protection.json` 与相关文档。

## 5. 发布门禁

- 制品发布按 `docs/playbook.md` §9.3 与 `.github/workflows/release.yml` 的受控入口执行：`release-please` 自动 tag、`push` tag 或 `workflow_dispatch -f tag=vX.Y.Z`；任何入口都必须经过 `prod` Environment 审批与 `vulnerability-sla` 作业，禁止绕过。
- 发布前执行 `make release-check TAG=vX.Y.Z`。
- 发布后核对 4 个镜像 digest、4 份 SBOM、前端包、Chart 与 `release-digests.txt`，并保留 run URL、审批人与审批时间。
- 任何人工补产物都必须记录在 Issue/PR 中，并尽快补自动化修复。

## 6. 停止条件

出现以下情况必须停止并请求人类决策，不得自行猜测：

- 需求与设计或规范冲突，且无法按“更严格者”消解；
- 需要删除数据、回滚生产、修改仓库可见性、写入 Secrets、强推或删除分支/标签；
- 门禁失败且原因不明；
- 规范或设计文档缺失，无法确定适用条款。

## 7. 冲突消解

1. 安全与数据主权：取更严格者；
2. 流程动作：以 `docs/playbook.md` 为准；
3. 技术标准：以 `规范/` 对应文档为准；
4. 架构分歧：先补 ADR，不在代码中留下未记录的决策。

## 8. 事实源

- `docs/playbook.md`
- `docs/design/system-design.md`
- `规范/规范索引.md`
- `docs/runbook.md`
- `CONTRIBUTING.md`
