# M6 生产级指标与目标环境验收：项目交付验收报告

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M6-ACC-001 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 代码基线 `main@991428a`（2026-12-28）；发布制品基线 v0.11.1；系统设计方案 V1.4；docs/playbook.md V2.2 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-28） |
| 发布日期 | 2026-12-28 |
| 关联文档 | [roadmap.md](roadmap.md)；[milestone-6-issues.md](milestone-6-issues.md)；[m6-project-baseline.md](m6-project-baseline.md)；[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)；[deployment-topologies.md](deployment-topologies.md)；[runbook.md](runbook.md)；[compliance-baseline.md](compliance-baseline.md) |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-28 | M6 项目交付验收报告归档：明确项目完成/交付条件与客户侧条件边界，记录 M6-01～M6-10 项目交付结果、命令矩阵、交付物清单与残余风险 | 开发者 | M6 验收 |
| V1.1 | 2026-12-29 | 原跟踪 Issue #269/#270/#271/#307/#319 按项目边界统一关闭，更新 §8 为已关闭并记录移交出处（[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.5 边界收口映射与本报告 §7/§8） | 开发者 | 残余风险跟踪 |

## 1. 验收结论与边界

**结论**：M6 项目完成与交付条件全部满足，项目交付验收 **PASS**（2026-12-28，代码基线 `main@991428a`，发布制品基线 v0.11.1）。M6-01～M6-10 的项目内交付物、验证证据与移交文档已归档；M6 状态置为 done。

**边界（不可混淆）**：

- **项目完成/交付条件**：本项目负责的代码与不可变制品、D/E/A/B/C 部署配置与脚本、量级与资源配额建议、运维与用户手册、风险接受模板/现场接入与移交清单/证据模板、项目内验证证据与发布门禁执行、项目交付验收报告。以上构成项目验收出口。
- **客户侧条件**（不是项目任务、不进入项目 backlog、不阻塞项目完成与交付）：客户目标主机/集群采购与部署、企业 IdP/AD、外部 KMS/Vault、APM/外部告警通道、WORM 桶、现网 NAC/设备、演练窗口/owner、现场风险接受签署、试点双跑、客户侧 Go/No-Go。项目仅以 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.4–§1.6 的模板与清单形式随交付物移交，由使用方按其自身流程执行。

## 2. 事实基线与制品

| 项 | 值 |
|---|---|
| 代码基线 | `main@991428a`（M6 项目交付验收前 HEAD；M6 文档基线自 `82542cd` 起，无应用代码变更） |
| 发布制品基线 | `v0.11.1`（[Release](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.11.1)，2026-12-27 发布） |
| control-plane digest | `sha256:212123239f63a9d9c8086f94dce9b9dd56866790d76ccbdb39e12613f22545b4` |
| data-plane digest | `sha256:9519ae84c515810ff5778d5a13ff6c0e7fd487fa2c75f7da3b00bae18beb2794` |
| frontend digest | `sha256:f3564493d7f26b1babd129bffff1b9776217a1f20eadd957c188d36c6c849b99` |
| algorithm digest | `sha256:a0722184ac42da990172df4cc3a0bdaa62fa5def3b90a1a48ae7cba979617e7c` |
| 目标形态基线 | 单区域小规模试点默认 Compose D / K3s 单节点 E（接受的单机架构性能与冗余缺陷见 ADR-0010）；高可用/中大规模按 ADR-0008 选 A/B/C |

## 3. 项目完成与交付条件核对

| 条件 | 证据 | 结论 |
|---|---|---|
| M1–M5 功能实现与开发态符合性 | [final-acceptance.md](final-acceptance.md)、[m2-acceptance.md](m2-acceptance.md)、[m3-acceptance.md](m3-acceptance.md)、[m4-acceptance.md](m4-acceptance.md)、[m5-acceptance.md](m5-acceptance.md) | PASS |
| 不可变制品与发布门禁 | v0.11.1 7 个资产（4 SBOM、Chart、前端包、`release-digests.txt`）经 `verify-release.sh v0.11.1` 校验 PASS；`vulnerability-sla` 与 `prod` 审批门禁保留 | PASS |
| 部署交付物 | D/E 生产配置与 minimal values、A/B/C Helm/Argo CD、Terraform 骨架、预检/安装/备份恢复脚本、量级与配额建议（[deployment-topologies.md](deployment-topologies.md) §2.8） | PASS |
| 文档与交付移交 | [runbook.md](runbook.md)、[user-manual.md](user-manual.md)、执行包 §1.4 风险接受模板、§1.5 现场接入与移交清单、§1.6 证据模板 | PASS |
| 项目内验证证据 | 见 §4 命令矩阵与 [m6-project-baseline.md](m6-project-baseline.md) §3 | PASS |
| 安全与供应链 | 开放 Dependabot/Code Scanning/Secret Scanning 告警均为 0；D8 触发条件复核维持选项 A 并留痕（[internal-review-2026-12.md](security/internal-review-2026-12.md) §5） | PASS |
| 交付验收报告 | 本文（TCGP-M6-ACC-001） | PASS |

## 4. 工作包结果（M6-01～M6-10 项目交付视角）

| 工作包 | 项目交付结果 | 结论 |
|---|---|---|
| M6-01 | 量级与配额建议、三份模板/清单（执行包 §1.4–§1.6）、里程碑状态与跟踪 Issue #362～#370 已落地（PR #361）；Issue #360 关闭 | PASS |
| M6-02 | D/E/A/B/C 配置与脚本静态/回归验证：`helm lint` 1 chart 0 failed；`preflight-production.sh`、`preflight-k3s-single.sh` 静态 PASS（不可变 digest、TLS、规则、CIDR、NetworkPolicy、禁 demo）；Compose/K3s/多区域脚本测试通过 | PASS |
| M6-03 | OIDC/break-glass/API Key/禁用测试身份头/租户隔离控制面专项测试 83 项通过；data-plane L3/Vault KMS 测试包通过；生产 profile 禁桩/禁 fake KMS 断言保留 | PASS |
| M6-04 | 可观测/告警/降级与 SLO 规则验证通过；`test_observability.py` 等 33 项专项测试通过；控制面 SLO/Prometheus 指标测试包含在 83 项通过 | PASS |
| M6-05 | 容量模型/瓶颈清单/合成负载脚本与测试通过；D/E 量级与资源配额建议交付；历史 10,000 终端短基线证据归档（[perf-m3-baseline.md](perf-m3-baseline.md)、[perf-m4-baseline.md](perf-m4-baseline.md)） | PASS |
| M6-06 | 自治对账、备份恢复/灾备与混沌脚本及本地演练证据归档（[disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)）；data-plane autonomy/behavior 测试包通过 | PASS |
| M6-07 | 审计链/归档/WORM 替身/删除审批与删除证明、准入模拟器与 live NAC 适配测试通过（data-plane auditarchive/admission 包；控制面审计链与导出测试包含在 83 项） | PASS |
| M6-08 | 行为基线治理（异常默认只告警）、合规标准库、门户定制/SSE/双语、成本模型测试通过（算法 27 tests/86.17%、cost_model/capacity_model 测试、前端测试包含在 `verify-strict`） | PASS |
| M6-09 | `verify-release.sh v0.11.1` PASS；开放高危/严重漏洞为 0；D8 复核记录 2026-12-28 已归档；发布工作流门禁测试通过 | PASS |
| M6-10 | 本报告、交付物清单、残余风险与遗留 Issue 清单归档；跟踪 Issue #362～#370 随本报告交付关闭 | PASS |

## 5. 命令矩阵与结果（2026-12-28，`main@991428a` 代码树）

| 命令 | 结果 |
|---|---|
| `python3 scripts/check_docs.py` | PASS（规范索引、相对链接、元数据、修订记录、手册结构等） |
| `make verify-strict` | PASS（契约 26 OpenAPI/3 Proto/2 Event strict；前端 lint/typecheck/test/build/包体/audit；控制面全量测试；数据面 `go test -race`；算法 27 tests/86.17%） |
| `helm lint deploy/helm/tcgp` | PASS（1 chart linted，0 failed） |
| `python3 -m unittest scripts/release/test_*.py`（11 个发布/部署脚本测试文件） | PASS（88 tests OK） |
| `python3 -m unittest scripts/release/test_observability.py scripts/release/test_capacity_model.py scripts/release/test_cost_model.py scripts/release/test_release_workflow.py` | PASS（33 tests OK） |
| `cd data-plane && go test ./internal/l3/... ./internal/auditarchive/... ./internal/admission/... ./internal/autonomy/... ./internal/behavior/...` | PASS（5 个包 OK） |
| `cd control-plane && mvn -B test -Dtest='Oidc*Test,BreakGlass*Test,ApiKey*Test,Slo*Test,PrometheusSlo*Test,AuditChain*Test,AuditExport*Test,TrustedHeadersDisabled*Test,TenantIsolation*Test'` | PASS（83 tests，0 failures/errors） |
| `bash scripts/release/verify-release.sh v0.11.1` | PASS（7 资产、4 份 SPDX-2.3 SBOM、Chart 0.11.1、4 镜像 digest 与 Release Notes 一致；`CHECK_IMAGES=1` 可启用架构与 cosign 校验） |
| `preflight-production.sh`（`CHECK_CLUSTER=0`，v0.11.1 digest） | PASS（helm lint 与三角色生产 profile 渲染不可变 digest；目标集群检查按口径 SKIP） |
| `preflight-k3s-single.sh`（`CHECK_CLUSTER=0`，v0.11.1 digest） | PASS（TLS/规则/CIDR/NetworkPolicy/禁 demo 等静态约束通过；目标集群检查按口径 SKIP） |
| GitHub 安全告警查询 | 开放 Dependabot 0、Code Scanning 0、Secret Scanning 0 |

> 以上均为项目内/静态/本地标准组件/替身/合成负载证据，不宣称目标生产环境现场指标已达标；现场指标属客户侧移交内容（§7）。

## 6. 交付物清单

- **制品**：v0.11.1 控制面/数据面/算法/前端镜像 digest、4 份 SBOM、Helm Chart `tcgp-0.11.1.tgz`、前端包、`release-digests.txt`、cosign 签名与发布审批记录（Release 页面与 run URL）。
- **部署交付物**：`deploy/compose/docker-compose.prod.yml`、`deploy/compose/prod/`、`deploy/helm/tcgp/`（含 `k3s-single-node-*` values）、`deploy/argocd/`、`infra/terraform/`、`scripts/release/` 预检/安装/升级/备份恢复/回滚脚本。
- **文档**：`docs/design/system-design.md`、`docs/runbook.md`、`docs/user-manual.md`、`docs/deployment-topologies.md`（含 §2.8 量级与配额建议）、`docs/m3-target-env-execution-pack.md`（§1.4–§1.6 模板与移交清单）、`docs/compliance-baseline.md`、`docs/security/internal-review-2026-12.md`、`docs/m6-project-baseline.md`、本文。
- **模板与清单**：单机 D/E 逐环境风险接受记录模板、目标环境现场接入与移交清单、目标环境验收证据模板（执行包 §1.4–§1.6）。
- **项目验证记录**：[m6-project-baseline.md](m6-project-baseline.md) 与本文 §5 命令矩阵。

## 7. 客户侧移交内容（非项目任务，不阻塞项目交付）

使用方按 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.5 清单与 §1.6 证据模板自行组织现场执行并留存原始证据：

- 目标主机/集群/命名空间/网络/配额部署、Ingress/TLS 签发、重部署幂等与回滚；
- 企业 IdP/AD、外部 KMS/Vault、APM/外部告警通道、WORM 桶、现网 NAC/DHCP/RADIUS、多厂商真机现场接入；
- 目标硬件 24h 稳态/峰值容量/Syslog 队列、真实 72h 断网、主备切换/Chaos/RPO-RTO 现场复验；
- 逐环境风险接受签署（模板执行包 §1.4）、试点双跑、合规材料评审、人工抽查与客户侧 Go/No-Go。

## 8. 残余风险与遗留 Issue

| 项 | 说明 | 归属 |
|---|---|---|
| D8 外部测评未开展 | 维持选项 A（内部自查）；正式上线/重大架构变化/新增厂商/安全事件/监管要求触发重新评估 | 持续轨道（[internal-review-2026-12.md](security/internal-review-2026-12.md) §5） |
| 目标环境指标未现场验证 | 容量/SLO/72h 断网/主备切换/WORM/现网准入等以项目内替身与合成负载验证，现场证据由客户侧执行 | 客户侧移交（执行包 §1.5） |
| 单机架构风险 | D/E 无 HA/跨故障域，需按 ADR-0010 §4–§5 逐环境风险接受 | 客户侧移交（模板执行包 §1.4） |
| 遗留 Issue #269/#270/#271/#307/#319 | 目标硬件 Syslog 队列、主备切换、执行包输入、容量校准、多厂商真机等现场/专项项 | 已于 2026-12-29 按项目边界统一关闭并记录移交出处：继续由 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.5 对应移交项跟踪（本报告 §7/§8），非项目阻塞 |
| 内部技术债（V11 contract 清理、初始规则库、影子模式等内部项） | 按持续轨道与内部 Issue 推进，不混入外部阻塞 | 持续轨道 |

## 9. 结论与复盘

- M6 项目交付验收 **PASS**：项目完成/交付条件全部满足并归档；M6 状态置为 done，项目各里程碑（M1–M6）按“项目内交付条件”全部收口。
- 本次验收明确区分“项目完成/交付条件”与“客户侧条件”：客户现场部署、联调、风险接受签署与 Go/No-Go 属交付移交内容，由使用方按其流程执行，不作为项目任务或项目验收阻塞。
- 可改进项：内部技术债按持续轨道列出清单并设责任人；后续如正式生产上线、架构/跨域变化、新增厂商或安全事件，按 D8 触发外部评审与复测并更新本报告附件。
