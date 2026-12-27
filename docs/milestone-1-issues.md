# 里程碑 1 Issue 清单（纵向切片）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M1-001 |
| 版本 | V1.6 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M1：单区域合规阻断闭环 |
| 当前状态 | **已完成**（2026-12-22 重新验收通过；代码验证基线 `main@1787fb2`，main CI run 50961638892 全绿；#148 按用户授权以本地单节点 K3s 完成并标注边界；#154 随最终验收报告合并关闭） |
| 当前追踪入口 | [#155 M1 验收总览与依赖跟踪](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/155)；执行 Issue 为 #143～#154 |
| 当前实现基线 | 审查基线 `main` / `origin/main` @ `e550a3400012b5f04521b757aa6d158b083dc614`（2026-12-21 Git 复核）；整改验证见 PR #156～#168 与 PR #171（本地 K3s staging 实测缺陷修复与四类 staging smoke），最终代码基线 `main@1787fb2691169465b870bbc0251f6bc267f24f6d` 通过 main CI run 50961638892；证据见 [final-acceptance.md](final-acceptance.md) 与 [staging-k3s.md](staging-k3s.md) |
| 当前环境状态 | 2026-12-22 已在本地单区域真实 Compose + PostgreSQL/Kafka 栈执行主链、恢复演练、2,000 终端性能基线，并在用户授权的本地单节点 K3s `tcgp-staging` 集群完成真实部署、迁移、NetworkPolicy、四类 staging smoke 与重启恢复；本地单节点 K3s 不等同于托管云 staging，历史 demo 输出不构成最终 SHA 的验收证据 |
| 目标 | 1 区域 / 1 租户 / 1 模拟厂商，打通“采集 → 标准化 → 检测 → 处置 → 回读 → 审计” |
| 依赖决策 | D1–D8，未关闭项按《决策清单》默认口径执行 |
| 参考基线 | 系统设计方案 V1.4、playbook V2.0、十一份规范 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.6 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 里程碑验收标准

> 当前状态为“已完成”（2026-12-22 重新验收通过），当前实现与证据基线以文头为准；当前代码验证基线 `main@1787fb2691169465b870bbc0251f6bc267f24f6d`，main CI run 50961638892 全绿，命令矩阵与原始证据见 [final-acceptance.md](final-acceptance.md) 与 [staging-k3s.md](staging-k3s.md)。历史验收日期：2026-12-21；历史验收基线：`main@4bfcecc41c615af8c328dcd43a872421d1a27fb4`；第 6 节 demo 演示数据采集于 2026-12-19 `main@794668c370361700bf1be83f848cc43a70ef3f86`，仅作追溯，不作为当前验收证据。
>
> 以下勾选均基于当前代码验证基线的可重复命令、原始输出与必要环境记录；本地单节点 K3s staging 不等同于托管云 staging，外部未实现能力仍不计入 M1。

- [x] 模拟终端产生违规事件后，10 秒内生成检测结果（本地环境放宽口径需记录）。
  - 当前证据（`1787fb2`）：2,000 终端真实主链检测 P95 224.383ms / P99 242.109ms（[perf-baseline.md](perf-baseline.md)）；K3s staging 检测 P95 0.148ms（`.artifacts/staging/final-deploy-staging-2.log`）。
- [x] 检测结果触发 1 条内置规则的阻断指令，`command_id` 幂等。
  - 当前证据（`1787fb2`）：`make smoke`、K3s staging 主链与恢复演练验证唯一命令、重复事件幂等、`EFFECTIVE` 与终态审计（[final-acceptance.md](final-acceptance.md) §1-§2）。
- [x] 模拟适配器执行后回读成功；失败路径触发补偿并提供告警。
  - 当前证据（`1787fb2`）：`make smoke` 与 K3s staging 主链覆盖设备拒绝 `FAILED`、回读不一致 `ROLLED_BACK`（含告警/对账指标）、超时 `RETRYING` 后恢复重试耗尽 `FAILED`；恢复演练覆盖补偿与并发租约。
- [x] 关键操作（规则发布、处置下发、明文查看）可在审计页查询，哈希链校验通过。
  - 当前证据（`1787fb2`）：K3s staging 授权 smoke 验证操作员查看 L3 落盘审计 `device.sensitive.reveal`、双链校验通过；Playwright journey 6 passed 覆盖审计页与 `COMMAND_ID` 查询；恢复演练覆盖篡改/删尾/整链删除与自动补写。
- [x] 租户/区域越权用例全部被拒绝；L3 字段默认脱敏。
  - 当前证据（`1787fb2`）：`make verify-strict`（176 控制面测试、Go `-race` 全包）、`isolation-redaction` CI、K3s staging 授权 smoke（VIEWER/AUDITOR L3 403、无角色/越权写 403）与数据库 RLS 跨区域 0 行证据。
- [x] `make verify` 与 CI 的 `verify`、`secret-scan` 全绿。
  - 当前证据（`1787fb2`）：`make verify-strict` PASS（`.artifacts/final-1787fb2/verify-strict.log`）；main CI run 50961638892 的 `verify`、`secret-scan`、`docs`、`compliance`（PR）、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage` 全部通过。
- [x] 演示脚本可重复执行，输出 M1 验收记录。
  - 当前证据（`1787fb2`）：`make smoke` 真实双入口主链 PASS（`results=17 published=17 unpublished=0`），K3s staging 四类真实 smoke PASS，完整命令矩阵见 [final-acceptance.md](final-acceptance.md)。

**M1 不做**：多区域联邦查询、真实厂商全覆盖、行为基线、报表订阅、正式等保测评。真实 IdP、三区域/72 小时自治、高级名单、WORM/冷热分层、外部 APM/告警通道与多厂商全覆盖仍属后续范围，不倒算为 M1 缺陷；M1 已明确要求的单区域隔离、恢复、审计与门户能力不在此豁免内。

### 1.1 R1 退出口径

R1 退出仍执行系统设计 §14.1 的“单区域 2,000 终端验收通过”，本任务不修改该门槛。M1-16 的“不做性能压测”仅限定该 Issue 的建设范围，不能豁免 M1-18 或 R1 退出条件；Task 10 必须在真实主链补齐 2,000 终端性能报告及控制面、数据面、算法核心域 ≥70% 覆盖率报告，或提供正式豁免。任何门槛调整都必须先形成 ADR/设计变更并获得人类确认，不得静默降低标准。

### 1.2 缺口整改与验证索引

下表记录首次审查时的 GAP-01～GAP-12。“任务”指 `audit-m1-completeness` Spec 的任务编号；当前整改负责人、Issue 和状态以 §1.3 为准。已补实现不等于缺口关闭，验证通过前对应缺口保持开放，不以 M2/R3 能力替代 M1 证据。

| ID | 级别 | 审查时缺口 | 对应任务 | 关闭验证方式 |
|---|---|---|---|---|
| GAP-01 | P0 | 真实 Syslog/HTTP Pull 尚未贯穿检测、持久化处置、回读、审计和 Web；正式 E2E 依赖 demo 旁路 | Task 5、7 | `make smoke` 分别由 Syslog 与 HTTP Pull 驱动，以同一 `event_id`/`trace_id` 核对结果、Outbox/Kafka、唯一命令、回读、device/action/audit 和六页面；保存真实主链与浏览器原始报告 |
| GAP-02 | P0 | 规则版本/发布、期望状态、控制面审计与待重试事件使用进程内存 | Task 2、3 | 执行真实控制面重启、滚动重启和多副本测试，核对历史版本、期望/实际状态、审计链及待重试事件一致；无新业务写入时仍能自动补写 |
| GAP-03 | P0 | 命令、执行尝试、执行 DLQ 和告警默认内存，恢复仅覆盖当前进程 | Task 4、5 | 重启真实数据面进程，验证 PENDING/RUNNING/RETRYING、断网、重试耗尽和 Saga 补偿可恢复；重复事件不重复生效，DLQ/告警/尝试记录保留 |
| GAP-04 | P1 | 发布回归门禁、区域状态隔离、ACK checksum、自主审计补写及尾部/整链删除检测不完整 | Task 2、3 | 失败样例回归必须阻断发布；区域 A/B 拉取、ACK、回滚隔离及错误 checksum 反例通过；篡改、序号缺口、尾部删除、整链删除均被告警发现 |
| GAP-05 | P1 | 迁移 owner 与应用账号未分离，应用角色可能绕过 RLS | Task 4、9 | Compose 与 CI 使用非 owner、非超级用户、非 BYPASSRLS 的应用账号；空库/重复迁移通过，跨租户/区域反例在数据库层失败 |
| GAP-06 | P1 | 实际 BFF 接口与 OpenAPI/生成类型漂移，过滤、详情、错误、幂等、分页、超时及 BLOCKED 语义不一致 | Task 6 | `make contract-check STRICT=1`、生成漂移和运行时契约测试通过；覆盖极值分页、A→B→原键重放 A、挂起下游及 BLOCKED 端到端映射 |
| GAP-07 | P1 | 五态主要依赖 URL/fetch 桩，缺少入库浏览器回归，局部失败会隐藏成功模块 | Task 7 | CI 运行入库的 Playwright 旅程；六页面分别验证真实 loading/empty/forbidden/partial/timeout，规则局部失败保留成功模块，并保存 HTML/JUnit、截图和追踪 |
| GAP-08 | P1 | 采集 DLQ 易失且不可重放，身份/HMAC/L3 密钥职责未分离，Outbox 未按设备分区 | Task 4、8 | 采集死信跨重启保留并受控幂等重放；fake KMS 密钥版本、轮换和历史读取测试通过；多 relay 下以 `device_id_hash` 保证同设备顺序与至少一次投递 |
| GAP-09 | P1 | 中心/区域迁移、DATA_PLANE_URL、staging values 与生产 digest 配置存在确定性错误 | Task 9 | `helm lint`/template、空库迁移和缺 digest 反例通过；中心与区域仅执行各自 SQL，staging 使用角色 values 和批准 digest，并运行真实主链、授权、Web 与恢复 smoke |
| GAP-10 | P1 | M1-16 排除性能压测与 R1 退出口径冲突，2,000 终端和核心域覆盖率缺少当前报告 | Task 10 | 按 §1.1 的 2,000 终端口径在真实主链留存 P95/P99、错误率、处置成功率、Outbox 积压原始报告；核心域覆盖率 ≥70% 或有正式豁免 |
| GAP-11 | P2 | M1/M2 基线、README/内审状态与系统设计需求矩阵存在历史漂移 | Task 1、11 | Task 1 统一当前 SHA 并区分历史证据；Task 11 同步其余状态后执行 `python3 scripts/check_docs.py`，逐项人工核对当前状态、基线和需求范围无矛盾 |
| GAP-12 | P2 | Runbook 将未实现能力写成现状，M1 复盘漏记 demo 旁路、内存持久化、一次性 Web 验证和文档漂移 | Task 11 | Runbook 的目标/现状/外部阻塞分栏并经文档检查；复盘逐项登记 12 类缺口、对应 Issue 与验证方式，未关闭项不得提前勾选 |

### 1.3 当前重验收 Issue 追踪

2026-12-22 已创建 #143～#155，全部归入 GitHub `M1` milestone。仓库当前唯一有效 assignee 为 `pinglife80`，因此所有 Issue 均由该账号最终负责；下表的主责/协作角色用于后续团队分工，不代表存在其他已指派人员。历史 M1-01～M1-18 及其他已关闭 Issue 仅作追溯，不抵扣本轮整改和重验。

| Issue | 工作包与关联缺口 | 主责与协作角色 | 当前状态与依赖 |
|---|---|---|---|
| [#155](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/155) | M1 验收总览与依赖跟踪 | M1 验收负责人；全部负责人协作 | **验收完成，随本报告 PR 关闭**；#143～#154 全部完成并附当前 SHA/命令/原始证据，见 [final-acceptance.md](final-acceptance.md) |
| [#143](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/143) | Syslog/HTTP Pull 真实单区域主链；GAP-01、03 | 数据面主责；控制面、QA 协作 | **本地主链与 CI 验证通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；`make smoke`、双入口、重复/拒绝/回读不一致/重启恢复证据见 PR #159、`docs/recovery-drill.md` 与 `e2e-mainline` CI |
| [#144](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/144) | 区域审计到 BFF/Web 闭环；GAP-01 | 控制面主责；数据面、前端协作 | **实现与验证通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；双链聚合、Trace/设备过滤与链校验边界见 PR #164 与 Playwright journey/states |
| [#145](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/145) | BFF 契约、生成类型与公共语义；GAP-06 | 契约主责；控制面、前端协作 | **实现与验证通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；`make contract-check STRICT=1`、生成漂移与运行时契约测试通过，见 PR #157 |
| [#146](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/146) | 六页五态与真实 Playwright 验收；GAP-01、07 | 前端主责；QA 协作 | **实现与验证通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；六页五态、角色/axe/BLOCKED 与真实主链浏览器旅程进入 `e2e-mainline`，见 PR #158 |
| [#147](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/147) | 持久化、租户隔离与数据最小化；GAP-02～05、08 | 安全与数据面主责；控制面协作 | **实现与当前 SHA 回归通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；控制面/区域持久化、RLS 角色、KMS 轮换与 Outbox 顺序测试及恢复演练通过，见 PR #156 与 `docs/recovery-drill.md` |
| [#148](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/148) | 真实 Kubernetes staging 部署；GAP-05、09 | SRE 主责；QA、控制面、数据面协作 | **已完成（用户授权本地单节点 K3s）**；k3d/K3s `v1.35.5+k3s1` 上以不可变 digest 部署三角色、控制面 2/数据面 8 迁移、重复迁移、NetworkPolicy、四类真实 staging smoke 与重启恢复全部 PASS；本地单节点不等同托管云 staging，记录见 [staging-k3s.md](staging-k3s.md) 与 `.artifacts/staging/final-deploy-staging-2.log` |
| [#149](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/149) | 真实主链、Web、隔离、契约和覆盖率 CI 门禁；GAP-06、07、09、10 | SRE/CI 主责；仓库管理员、各端协作 | **已完成**；`verify`、`secret-scan`、`docs`、`compliance`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage` 8 项 required checks 已通过 API 核对生效（`strict=true`、`enforce_admins=true`、linear、禁 force push/delete）；机器人 PR 使用路径白名单等价校验（PR #161/#162、`scripts/test_check_pr.py`） |
| [#150](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/150) | 2,000 终端真实主链性能基线；GAP-10 | 性能与数据面主责；SRE、算法协作 | **基线完成并通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；2,000 终端真实主链 P95/P99、错误率、成功率、Outbox 积压与资源证据见 PR #166 与 `docs/perf-baseline.md` |
| [#151](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/151) | 三端核心域覆盖率 ≥70%；GAP-10 | 三端技术负责人分别负责；QA 核验 | **覆盖率与 CI 阈值完成并通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；数据面 75.33%、控制面 176 tests + JaCoCo check、算法 98.39%，见 PR #162 与 `coverage` CI job |
| [#152](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/152) | 迁移、重启、DLQ、审计恢复演练；GAP-02～05、08、09 | QA 主责；数据面、SRE、控制面协作 | **演练完成并通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；逐项前置/故障/恢复/最终状态与原始日志见 PR #165 与 `docs/recovery-drill.md` |
| [#153](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/153) | 文档、十二类缺口复盘与变更跟踪；GAP-11、12 | 文档主责；各 Issue 负责人协作 | **已完成**；README、metrics、milestone、Runbook、决策/内审/M2 与系统设计矩阵已同步最终代码基线 `1787fb2` 与本地单节点 K3s 边界，`python3 scripts/check_docs.py` 通过 |
| [#154](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/154) | 最终全量验收与 SHA/CI/证据冻结；全部 GAP | M1 验收负责人；仓库管理员、全部负责人协作 | **完成，随本报告 PR 关闭**；最终代码基线 `main@1787fb2`，main CI run 50961638892 全绿；命令矩阵、本地单节点 K3s staging、性能/覆盖率/恢复证据与遗留风险见 [final-acceptance.md](final-acceptance.md) |

统一关闭规则：每个 Issue 必须附当前 SHA、可重复命令、原始输出和必要环境记录；不得以 DEMO、静态文件存在、历史 CI、内存单测或跳过测试替代真实验收。GAP 是否关闭以其关闭验证方式和对应执行 Issue 的共同证据为准。

### 1.4 当前整改验证证据摘要（2026-12-22，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892）

| 验证域 | 当前基线 / 证据 | 状态 |
|---|---|---|
| 真实主链与失败/重复/重启 | `bash tests/e2e/mainline-journey.sh` / `make smoke`（PR #159）；Syslog+HTTP Pull、重复幂等、FAILED/ROLLED_BACK、TIMEOUT→RETRYING→SIGKILL→重启恢复、Outbox/Kafka 落库与双链审计；CI `e2e-mainline` 通过 | 已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892 |
| 区域审计闭环与 Web | PR #164；`/api/v1/audit` 聚合控制面与区域链、`/api/v1/audit:verify` 双链来源区分；Playwright journey 6 passed、states/axe 40 passed | 已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892 |
| 控制面/区域持久化、RLS、KMS、Outbox | PR #156/#157；控制面 PostgreSQL 规则/审计/待补写、真实重启与滚动重启测试、`db-migration`（`tcgp_migrate`/`tcgp_app`）与 `isolation-redaction` 通过；KMS 轮换/历史读取与 Outbox 同设备顺序测试通过 | 已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892 |
| 契约与 BFF | `make contract-check STRICT=1`（7 OpenAPI / 3 Proto / 2 Event）、生成漂移、运行时契约与 BFF 集成测试通过；契约兼容性见 PR #157 | 通过 |
| 五态与浏览器验收 | 六页 loading/empty/forbidden/partial/timeout、局部失败隔离、角色矩阵、L3 明文确认、BLOCKED 与 axe 用例通过并进入 `e2e-mainline` CI（PR #158/#161） | 通过 |
| 迁移、恢复、DLQ、审计演练 | `bash scripts/release/recovery-drill.sh`（基线 `1787fb2`）：迁移 2/8 重复不变；控制面/数据面真实重启；命令状态与补偿、DLQ 跨重启与幂等重放、审计篡改/删尾/整链删除、待补写自动落链全部 PASS，报告见 [recovery-drill.md](recovery-drill.md) | 通过（`.artifacts/final-1787fb2/recovery-drill.log`） |
| 2,000 终端性能基线 | `bash scripts/release/perf-baseline.sh`（基线 `1787fb2`）：2,000 终端（Syslog 1,000 + HTTP Pull 1,000）全部有效，检测 P50 31.791ms/P95 224.383ms/P99 242.109ms、处置 P95 211.888ms、成功率 1.0000、错误率 0、最终 Outbox 积压 0、API P95 ≤ 13.733ms，报告见 [perf-baseline.md](perf-baseline.md) | 通过（`.artifacts/final-1787fb2/perf-baseline.log`） |
| 三端核心域覆盖率 | 数据面 75.33%（各核心包均 ≥70%，真实 PG 角色）、控制面 176 tests + JaCoCo check、算法 98.39%，CI `coverage` job 强制每包与合计 ≥70% | 通过（`.artifacts/final-1787fb2/coverage-dataplane.log`、`verify-strict.log`） |
| CI 必需门禁与机器人等价校验 | workflow 新增 `e2e-mainline`、`coverage`，`db-migration`/`isolation-redaction`/`verify` 覆盖契约生成漂移；`compliance` 不再跳过 release-please/Dependabot，改用允许路径白名单等价校验并有 `scripts/test_check_pr.py` 单测；分支保护实际必需检查配置见 #149 证据（8 项 required checks 已通过 API 核对生效） | 完成：main CI run 50961638892 全绿（`1787fb2`） |
| 本地单节点 K3s staging | 用户授权 k3d/K3s `v1.35.5+k3s1`；三 release + 不可变 digest、迁移 2/8 与重复迁移、NetworkPolicy 正反例、BFF 区域查询 `dataPlaneReachable=true`、四类真实 staging smoke、重启恢复、生产 profile 前端 HPA/PDB/拓扑对象验证全部 PASS | **已完成**（本地单节点，边界见 [staging-k3s.md](staging-k3s.md)） |
| 最终 SHA/CI/证据冻结 | 最终代码基线 `main@1787fb2`；main CI run 50961638892 全绿；完整命令矩阵、原始证据与遗留风险见 [final-acceptance.md](final-acceptance.md)；#154/#155 随本报告 PR 关闭 | **已完成** |

## 2. 依赖关系与波次

| 波次 | Issue | 说明 |
|---|---|---|
| W0 基建 | M1-01 ~ M1-04 | 仓库、门禁、CI、契约，必须先完成 |
| W1 数据与身份 | M1-05 ~ M1-07、M1-10 | schema、采集、device_id、控制面骨架可并行 |
| W2 规则与审计 | M1-08、M1-09、M1-11、M1-12 | 依赖 W1 的数据模型 |
| W3 处置 | M1-13、M1-14 | 依赖检测结果与下发接口 |
| W4 体验与验证 | M1-15 ~ M1-17 | 依赖 W3 端到端可用 |
| W5 收口 | M1-18 | 演示、验收、复盘、决策关闭 |

## 3. Issue 列表

### M1-01 初始化仓库并启用分支保护

| 项 | 内容 |
|---|---|
| 标签 | `type:chore` `area:deploy` `p:0` |
| 依赖 | 无 |
| 对应规范 | playbook 3、13；部署运维规范 3 |
| 不做范围 | 不创建生产集群、不配置真实 Secrets |

**验收标准**

- [x] `git init -b main` 完成，首个提交通过 G1。
- [x] 远端仓库创建（public），默认分支 `main`。
- [x] 导入 `.github/labels.txt` 的 20 个标签。
- [x] 通过 GitHub API 应用分支保护（配置模板见 playbook `protection.json`），2026-12-22 复核必需检查为 8 项：`verify`、`secret-scan`、`docs`、`compliance`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage`。
- [x] 开启 secret scanning、Dependabot alerts 与 CodeQL。
- [x] `gh api` 查询确认保护规则生效。

**历史验收证据（非当前验收）**：[Issue #8](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/8) 验收评论与 [PR #10](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/10)；分支保护、安全开关由 GitHub API 复核（2026-12-21：4 项必需检查、strict、线性历史、管理员同样受限；secret scanning 与 push protection 已启用），主干 CI run `50308278489` 通过。

### M1-02 固化工程约定与统一门禁

| 项 | 内容 |
|---|---|
| 标签 | `type:chore` `p:0` |
| 依赖 | M1-01 |
| 对应规范 | playbook 2、5；文档规范 4；后端规范 3 |
| 不做范围 | 不引入额外静态分析平台 |

**验收标准**

- [x] `make verify` 在本机缺工具时输出 SKIP 并退出 0；`make verify-strict` 在缺工具时退出非 0。
- [x] `pre-commit run --all-files` 通过，覆盖 16 个 hook：空白、EOF、行尾、YAML/JSON/TOML、合并冲突、大小写冲突、符号链接、私钥、大文件、禁止直提 `main`、gitleaks、ruff、gofmt 与 commitlint。
- [x] Helm 模板在 `check-yaml` 中排除，改由 CI 的 `helm lint` 校验。
- [x] commitlint 对不合规 commit-msg 返回非 0。
- [x] README 的快速开始命令经一次干净环境验证。
- [x] `docs/adr/` 模板与 0001–0005 可被索引。

**历史验收证据（非当前验收）**：[Issue #43](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/43) 验收评论与 [PR #61](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/61)，包含 SKIP/strict、16 个 pre-commit hooks、commitlint 正反例、README/干净 CI runner 与 ADR 索引实测。

### M1-03 接入 CI、CodeQL、Dependabot 与自动发布

| 项 | 内容 |
|---|---|
| 标签 | `type:ci` `p:0` |
| 依赖 | M1-01、M1-02 |
| 对应规范 | playbook 5、13、14 |
| 不做范围 | 不做多云发布与镜像签名（M2 补） |

**验收标准**

- [x] PR 触发 `verify`，按 paths-filter 只跑受影响模块。
- [x] `secret-scan` 在含测试密钥的 PR 上失败。
  - 历史证据（非当前验收）：[#103](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/103) / [PR #104](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/104) 的临时自定义无效测试密钥提交触发 [run 50647634065](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50647634065) / `secret-scan` job `156281731438` 失败；后续提交已移除反例，该 PR 仅留证、不合并。
- [x] CodeQL 对 Java/Go/TS/Python 四语言完成首次扫描。
- [x] Dependabot 能为五个生态创建 PR。
  - 历史证据（非当前验收）：npm（[#94](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/94)–[#97](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/97)）、Maven（[#92](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/92)）、Go modules（[#93](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/93)、[#108](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/108)、[#110](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/110)）、GitHub Actions（[#107](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/107)、[#109](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/109)、[#111](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/111)、[#113](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/113)、[#115](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/115)）、Docker（[#112](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/112)、[#114](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/114)，由 [#106](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/106) 目录修正后于 2026-12-20T16:15Z 自然产生）。
  - pip 生态已配置但暂无 PR：`pytest 9.2.0`、`ruff 0.17.8` 已是 PyPI 当前最新版本，上游发布新版本后会自然产生，不通过降级依赖伪造证据。
- [x] release-please 在合并 `feat:` 后生成版本 PR。

**历史验收证据（非当前验收）**：[Issue #44](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/44)、[PR #61](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/61)、[PR #104](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/104)、[PR #106](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/106) 与 [release PR #63](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/63)；paths-filter、四语言 CodeQL、secret-scan 反例、Dependabot 五生态 PR 与 release-please 均已有运行记录。

### M1-04 发布契约 v1 并建立代码生成链路

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:contracts` `p:0` |
| 依赖 | M1-01 |
| 对应规范 | 契约规范 3–6 |
| 不做范围 | 不覆盖全部业务接口，仅健康检查、检测结果、处置指令三类 |

**验收标准**

- [x] `contracts/` 下 OpenAPI、Proto、事件 Schema 均通过 `make contract-check`。
- [x] 前端由 OpenAPI 生成类型，数据面由 Proto 生成 Go 代码，生成物不入库。
- [x] 事件 `compliance.result.v1` 含 CloudEvents 必填字段与 `device_id_hash`。
- [x] 契约变更在 PR 模板中勾选兼容性说明。
- [x] 兼容性检查在 CI 中可失败（新增 `contract-check` 深度校验）。

**历史验收证据（非当前验收）**：[Issue #45](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/45) 与 [PR #62](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/62)；strict 校验通过 3 个 OpenAPI、3 个 Proto、2 个事件 Schema，`buf breaking` 与兼容性正反例均有记录。

### M1-05 建立区域数据库 schema 与迁移

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `p:0` `risk:high` |
| 依赖 | M1-04 |
| 对应规范 | 数据库规范 4–7；数据安全规范 5 |
| 不做范围 | 不做分区自动化与历史归档任务 |

**验收标准**

- [x] Flyway 迁移可从空库一次成功，重复执行幂等。
- [x] 包含设备、事件、检测结果、处置指令、审计、Outbox 六类表。
- [x] L3 字段使用密文列 + HMAC 索引列，唯一约束不依赖明文。
- [x] 所有表含 `tenant_id`、`region_id`，并提供隔离查询索引。
- [x] 迁移在 CI 的 PostgreSQL 16 服务上执行通过。

**历史验收证据（非当前验收）**：[Issue #46](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/46) 与 [PR #66](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/66)；CI `db-migration` 在 PostgreSQL 16 上执行双次 Flyway 与 `verify_schema.sql`，覆盖幂等、六类表、密文/HMAC 列及隔离索引。

### M1-06 实现采集接入与标准化最小链路

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `p:0` |
| 依赖 | M1-05 |
| 对应规范 | 后端规范 5；设备适配规范 4；数据安全规范 5 |
| 不做范围 | 不实现全部协议，仅 Syslog 与 HTTP 拉取两种 |

**验收标准**

- [x] 支持 Syslog（RFC5424）与 HTTP 拉取两种输入。
- [x] 标准化输出含时间、来源、设备候选键、质量分。
- [x] 解析失败进入死信队列并保留原始样本与原因。
- [x] 单源限流与背压生效，超限有计数与告警。
- [x] 单元测试覆盖正常、脏数据、超限三类输入。

**历史验收证据（非当前验收）**：[Issue #47](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/47) 与 [PR #67](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/67)；Syslog、HTTP Pull、标准化与管道测试覆盖正常、脏数据、死信、限流和背压。

### M1-07 实现 device_id 派生与 HMAC 索引

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `area:security` `p:0` `risk:high` |
| 依赖 | M1-05 |
| 对应规范 | 系统设计 5.3；数据安全规范 4 |
| 不做范围 | 不做人工合并/拆分 UI，仅提供接口 |

**验收标准**

- [x] 按“全局唯一 MAC > 证书指纹 > 设备证明账号 > ip:hostname > sysName”优先级生成。
- [x] 本地管理位 MAC、IPv6 隐私地址、NAT 后地址不作为稳定键。
- [x] HMAC 盐按租户 + 区域派生，跨区域不可关联。
- [x] 相同输入稳定输出，不同租户不可碰撞。
- [x] 属性测试覆盖候选键冲突与随机化 MAC。

**历史验收证据（非当前验收）**：[Issue #48](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/48) 与 [PR #68](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/68)；`identity_test.go` 覆盖候选键优先级、排除规则、租户/区域隔离及 `testing/quick` 属性测试。

### M1-08 实现规则 DSL 校验与编译

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:algo` `p:0` |
| 依赖 | M1-04 |
| 对应规范 | 规则 DSL 规范 3–6；系统设计附录 D |
| 不做范围 | 不实现全部算子，仅 `in_list`、`ip_in_range`、`mac_oui`、时间窗 |

**验收标准**

- [x] JSON Schema 是唯一校验源，非法 DSL 返回字段级错误。
- [x] 内置 1 条规则样例可编译为执行单元。
- [x] 样例回归可回放历史事件并输出差异。
- [x] 规则版本不可变，发布生成新版本号。
- [x] 单规则超时不阻塞整体评估。

**历史验收证据（非当前验收）**：[Issue #49](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/49) 与 [PR #70](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/70)；63 个测试覆盖 Schema、编译、回归差异、不可变版本与单规则超时隔离。

### M1-09 实现检测评估与结果事件

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `area:algo` `p:0` |
| 依赖 | M1-06、M1-07、M1-08 |
| 对应规范 | 系统设计 5.4、6.3；算法规范 4 |
| 不做范围 | 不做行为基线与模型推理 |

**验收标准**

- [x] 输入标准化事件，输出 PASS/FAIL/UNKNOWN、风险等级与证据摘要。
- [x] 结果写入区域库并投递 `tcgp.compliance.result.v1`。
  - 历史证据（非当前验收）：[#99](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/99) 已实现 PostgreSQL 结果与 Outbox 同事务写入、RLS、跨重启幂等及 Kafka 至少一次投递；真实 PostgreSQL 集成测试覆盖事务回滚、跨连接池幂等和失败恢复，Compose E2E 验证结果、Outbox、Kafka CloudEvent 契约及无 L3 明文。
- [x] 结果包含规则 ID、版本、`device_id_hash`，不含 L3 明文。
- [x] 评估幂等：同一 `event_id` 重复消费不产生重复结果。
- [x] P95 评估耗时在本地基线内并记录。

**历史验收证据（非当前验收）**：[Issue #50](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/50) 与 [PR #71](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/71) 覆盖三值结果、脱敏、幂等与 P95；[#99](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/99) 的 `go test ./internal/detection -run 'Postgres|Outbox' -count=1`、完整 `make smoke` 和 `make verify-strict` 均通过。

### M1-10 实现控制面租户/区域隔离与 RBAC 骨架

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:security` `p:0` `risk:high` |
| 依赖 | M1-01 |
| 对应规范 | 后端规范 4、7；数据安全规范 4 |
| 不做范围 | 不接入真实 IdP（D2 未关闭前用开发桩） |

**验收标准**

- [x] 所有请求必须携带租户与区域上下文，缺失返回 422（`TENANT_CONTEXT_REQUIRED`）。
- [x] 越权访问其他租户/区域返回 403，并记录审计。
- [x] 权限点覆盖设备、规则、策略、名单、处置、审计。
- [x] 健康检查与 Actuator 不泄露敏感配置。
- [x] 集成测试覆盖同租户跨区域、跨租户两类越权。

**历史验收证据（非当前验收）**：[Issue #51](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/51) 与 [PR #69](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/69)；17 个测试覆盖上下文 400、跨域 403/审计、权限目录、Actuator 与两类越权。

### M1-11 实现规则/策略发布与期望状态下发

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `p:0` |
| 依赖 | M1-08、M1-10 |
| 对应规范 | 系统设计 5.5、5.6；规则 DSL 规范 7 |
| 不做范围 | 不做灰度比例与定时下发（M2） |

**验收标准**

- [x] 发布生成不可变版本与期望状态版本号。
- [x] 区域拉取后可上报实际生效版本，差异可查询。
- [x] 发布失败可回滚到上一版本并留审计。
- [x] 无审批的阻断类策略不得进入生效状态（最小审批桩）。
- [x] 接口幂等：重复发布同一版本不产生新版本。

**历史验收证据（非当前验收）**：[Issue #52](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/52) 与 [PR #72](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/72)；7 个集成测试覆盖版本、ACK/差异、回滚、审批门禁与发布幂等。

### M1-12 实现审计哈希链最小闭环

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:security` `p:0` `risk:high` |
| 依赖 | M1-10 |
| 对应规范 | 系统设计 5.9、8.6；数据安全规范 6 |
| 不做范围 | 不做 WORM 归档与冷热分层 |

**验收标准**

- [x] 审计记录含操作者、动作、资源、前后快照、结果、请求 ID、UA。
- [x] 按数据域分链，含链域与序号，前序哈希连续。
- [x] 校验任务可发现篡改并告警。
- [x] 审计查询支持时间、用户、动作、资源组合过滤。
- [x] 审计写入失败不影响主事务，但必须进入重试与告警。

**历史验收证据（非当前验收）**：[Issue #53](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/53) 与 [PR #73](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/73)；10 个测试覆盖审计字段、分链、篡改告警、组合过滤与失败重试。

### M1-13 实现模拟设备适配器与回读

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `p:0` |
| 依赖 | M1-04、M1-14 可并行推进契约 |
| 对应规范 | 设备适配规范 3–6 |
| 不做范围 | 不覆盖真实厂商命令差异（M2） |

**验收标准**

- [x] 模拟器支持 ACL 下发、查询回读、失败注入三种模式。
- [x] 适配器输出标准化执行结果（成功/失败/不支持）。
- [x] 回读内容与期望状态比对生成差异。
- [x] 连接超时、认证失败、命令拒绝三类错误可区分。
- [x] 契约测试保证请求/响应与 `contracts/` 一致。

**历史验收证据（非当前验收）**：[Issue #54](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/54) 与 [PR #74](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/74)；`simulator_test.go`、`contract_test.go` 覆盖三种模式、标准化结果、错误分类、差异与契约。

### M1-14 实现执行编排幂等、重试与补偿

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:data` `p:0` `risk:high` |
| 依赖 | M1-09、M1-13 |
| 对应规范 | 系统设计 5.7；设备适配规范 5；后端规范 6 |
| 不做范围 | 不做双人审批 UI（仅接口与状态） |

**验收标准**

- [x] `command_id` 幂等，重复下发不产生重复动作。
- [x] 指数退避 + 抖动重试，超限进入死信队列。
- [x] 回读失败触发补偿回滚并生成告警。
- [x] 执行状态机完整：PENDING → RUNNING → SUCCEEDED/FAILED/ROLLED_BACK。
- [x] 断网恢复后未完成指令可继续或安全终止。

**历史验收证据（非当前验收）**：[Issue #55](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/55) 与 [PR #75](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/75)；`orchestrator_test.go` 覆盖幂等、退避抖动、DLQ、补偿、状态机与断网恢复。

### M1-15 实现前端骨架与区域视图

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:frontend` `p:0` |
| 依赖 | M1-10、M1-11、M1-14 |
| 对应规范 | 前端规范 5–8 |
| 不做范围 | 不做全量页面与品牌定制 |

**验收标准**

- [x] 租户/区域切换后标题、面包屑与数据范围同步更新。
- [x] 设备列表、检测结果、处置状态三个页面可用。
- [x] 加载、空数据、无权限、部分失败、超时五种状态齐全。
- [x] L3 字段默认脱敏，查看明文需权限并提示审计。
- [x] 关键页面通过 axe 可访问性扫描与类型检查。

**历史验收证据（非当前验收）**：[Issue #56](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/56) 与 [PR #76](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/76)；16 个 Vitest 与 axe 覆盖租户/区域切换、三页面、五态及 L3 明文权限提示。

### M1-16 建立 E2E 冒烟与演示脚本

| 项 | 内容 |
|---|---|
| 标签 | `type:test` `area:deploy` `p:0` |
| 依赖 | M1-15、M1-14 |
| 对应规范 | 测试规范 4–6；playbook 5 |
| 不做范围 | 不做性能压测与混沌演练（M2） |

**验收标准**

- [x] `make smoke` 在本地 compose 环境通过。
- [x] E2E 覆盖“违规事件 → 检测 → 阻断 → 回读 → 审计可见”。
- [x] 失败场景（设备拒绝、回读不一致）有自动化用例。
- [x] 演示脚本可重复执行，输出结构化结果。
- [x] 脚本失败时返回非 0 并保留日志。

**历史验收证据（非当前验收）**：[Issue #57](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/57) 与 [PR #77](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/77)；`make smoke` 正常及两类失败用例、非零退出与日志保留记录见第 6 节。

### M1-17 补齐可观测性与安全隔离测试

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:security` `p:0` |
| 依赖 | M1-10、M1-12 |
| 对应规范 | 可观测性与运维设计（系统设计 11）；测试规范 7 |
| 不做范围 | 不接入生产 APM 与告警通道 |

**验收标准**

- [x] HTTP/gRPC/消息链路透传 `trace_id`，日志可关联。
- [x] 暴露核心指标：事件吞吐、检测时延、处置成功率、对账差异。
- [x] 租户/区域隔离测试在 CI 中执行。
- [x] L3 脱敏测试覆盖日志、事件、API 响应三个出口。
- [x] 高危依赖漏洞与密钥扫描无未处理项。

**历史验收证据（非当前验收）**：[Issue #58](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/58)、[PR #78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78) 与增强项 [#80](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/80) / [PR #83](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/83)；trace/metrics 测试、CI `isolation-redaction`、`dependency-review` 通过，开放 high/critical Dependabot 与 secret alerts 均为 0。

### M1-18 完成 M1 验收、演示与复盘

| 项 | 内容 |
|---|---|
| 标签 | `type:docs` `p:0` |
| 依赖 | M1-01 ~ M1-17 |
| 对应规范 | playbook 6、7、15 |
| 不做范围 | 不启动 M2 开发 |

**验收标准**

- [x] 本文档第 1 节验收标准逐项勾选并附证据链接。
  - 当前证据（`1787fb2`）：第 1 节 7 项已在 2026-12-22 重新验收后逐项勾选并附当前命令/证据链接；历史 M1-03/M1-09 补充证据仅作追溯。
- [x] 更新 `docs/runbook.md` 与 `docs/metrics.md` 的实际命令与指标。
- [x] 关闭可关闭的 D1–D8，未关闭项写明原因与新期限。
- [x] 复盘登记当前 12 类缺口及改进项，以 GAP-01～GAP-12 跟踪；当前执行 Issue #143～#154 已完成并关闭。
- [x] 发布 M1 版本 tag 与演示记录。
  - 证据：[v0.3.0 Release](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.3.0)（2026-12-19）及历史制品发布工作流 [run 50390689422](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50390689422) 经 `prod` 环境审批后成功，`make release-check TAG=v0.3.0` 校验 6 个资产全项 PASS；本轮最终重验收未触发新发布/tag，`make release-check` 按 N/A 记录于 [final-acceptance.md](final-acceptance.md)，未伪造 Release 产物。

## 4. 标签与字段映射

| 字段 | 取值 |
|---|---|
| Type | Feature / Bug / Tech Debt（对应模板） |
| Area | frontend / control / data / algo / contracts / deploy / security |
| Priority | `p:0` 阻塞、`p:1` 本迭代、`p:2` 有空再做 |
| Risk | 处置、审计、数据主权、密钥相关加 `risk:high` |
| Status | Backlog → Ready → In Progress → In Review → Done |
| Milestone | `M1` |

## 5. 当前 Issue 创建与跟踪状态

1. 历史 M1-01～M1-18 已用于首次建设追踪，其关闭状态不代表本轮重新验收通过；当前统一从 [#155](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/155) 进入 #143～#154。
2. 新 Issue 均已设置 `M1` milestone、领域/优先级标签和 assignee；2026-12-22 最终重验收后 #143～#153 已关闭，#148 已按用户授权以本地单节点 K3s 完成并关闭，#154/#155 随最终验收报告 PR 关闭。
3. 每条 Issue 进入 Ready 前继续核对 DoR：验收标准可验证、写明不做范围、涉及决策或外部环境时明确阻塞。
4. 分支命名使用 `feat/<issue>-<描述>`，每个 Issue 对应小步 PR；PR 描述引用 Issue 并附验收证据，禁止用关键字在证据缺失时自动关闭。
5. 本文是仓库内追踪索引，GitHub Issue 是执行状态和评论证据的权威来源；两者状态不一致时先查明事实并同步，不得直接选择较乐观的一侧。

## 6. M1 历史验收与 demo 演示记录（2026-12-19，非当前有效验收）

### 6.1 环境与基线

| 项 | 值 |
|---|---|
| 历史代码基线 | `main@794668c`（[PR #78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78) 合并后；非文头当前实现基线） |
| 运行方式 | `docker compose -f deploy/compose/docker-compose.dev.yml up -d --build`；控制面 18080、数据面 18081（本地 8080/8081 被其他服务占用，仅端口不同） |
| 依赖 | PostgreSQL 16、Kafka 3.7.0、Redis 7（compose 内置） |
| 日志 | `tests/e2e/logs/journey-20261219-042644.log`、`journey-20261219-042647.log`（已 gitignore） |

### 6.2 演示命令

```bash
# 本机 8080/8081 被其他服务占用，用 override 换端口并关闭依赖端口暴露；干净环境可省略。
cat > /tmp/tcgp-ports.override.yml <<'YAML'
services:
  postgres:
    ports: !override []
  redis:
    ports: !override []
  kafka:
    ports: !override []
  control-plane:
    ports: !override ["18080:8080"]
  data-plane:
    ports: !override ["18081:8081"]
YAML

docker compose -f deploy/compose/docker-compose.dev.yml \
  -f /tmp/tcgp-ports.override.yml up -d --build

CONTROL_URL=http://localhost:18080/api/v1/health \
DATA_URL=http://localhost:18081/api/v1/health \
CONTROL_BASE=http://localhost:18080 DATA_BASE=http://localhost:18081 \
make smoke

curl -sS http://localhost:18081/api/v1/metrics
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  http://localhost:18080/api/v1/metrics
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' \
  http://localhost:18080/api/v1/audit:verify
```

### 6.3 实测结果

| 用例 / 端点 | 首轮 | 次轮 | 结论 |
|---|---|---|---|
| 控制面与数据面健康 | PASS | PASS | 健康检查通过 |
| `happy`（违规 → 检测 → 阻断 → 回读 → 审计） | `SUCCEEDED` / `MATCHED`，79ms | `SUCCEEDED` / `MATCHED`，12ms | 10 秒内完成 |
| `command-rejected` | `FAILED` / `MISMATCH`，9ms | `FAILED` / `MISMATCH`，13ms | 失败可区分 |
| `readback-mismatch` | `ROLLED_BACK` / `MISMATCH`，12ms | `ROLLED_BACK` / `MISMATCH`，10ms | 补偿回滚生效 |
| 审计链校验 | `valid=true`，链长 12 | — | 哈希链连续 |
| 追踪回写 | `X-Trace-Id=4bf92f3577b34da6a3ce929d0e0e4736` | — | `traceparent` 透传生效 |
| 数据面指标 | `enforcement.total=6`、`succeeded=2`、`failed=2`、`rolled_back=2`、`success_rate=33.3%`、`reconciliation_differences=4` | — | 演示主动注入失败，成功率下降符合预期 |
| 控制面指标 | `rulesTotal=0`、`reconciliationDiff=0` | — | 演示未发布规则，无差异 |

> 说明：E2E 演示通过 `POST /api/v1/demo/journey` 驱动，内部已调用检测引擎与执行编排；`/api/v1/metrics` 的 `detection_latency` 统计长驻采集管道，演示流量不经过该管道，因此计数为 0。检测时延预算由单测与 `DETECTION_P95_BUDGET=100ms` 覆盖。本节所有结果仅为历史 demo 记录，`12ms/79ms` 不得作为当前真实主链性能结论或恢复勾选的依据。

### 6.4 本地校验

- `make verify`：PASS（契约校验、前端 lint/typecheck/test/build、控制面 `mvnw verify`、数据面 `go vet`/`go test -race`/`go build`、算法 `ruff`/`pytest`）。
- 本机未安装 `openapi-spec-validator` 与 `buf`，按非严格模式 SKIP；深度契约校验由 CI 严格模式执行。
- `make smoke`：连续两轮 PASS，结果一致，可比对重复执行。

### 6.5 版本 tag

- release-please 版本 PR [#63](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/63) 已于 2026-12-19 合并，自动创建 [v0.3.0 tag 与 Release](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.3.0)。
- 制品发布工作流 [run 50390689422](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50390689422) 经 `prod` 环境审批后成功；`make release-check TAG=v0.3.0` 全项 PASS，3 个镜像、3 份 SBOM、前端包、Chart 与 digest 清单均已核验。
- 历史 M1 收口后按常规流程发布 [v0.4.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.4.0)（2026-12-21，[PR #90](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/90)）；容器镜像仍需在 `release` 工作流手动指定 tag 并经 `prod` 环境审批。

## 7. 复盘与改进项

### 7.1 本次审查的十二类缺口

本轮复盘沿用 §1.2 的 GAP-01～GAP-12 作为仓库内跟踪标识，并已通过 §1.3 的 #143～#154 建立远端执行追踪。下表“缺口与根因”记录首次审查发现，“当前状态”记录最终整改和验证结论；2026-12-22 在最终代码基线 `1787fb2` 上所有缺口均已具备可重复命令与原始证据并关闭，M1 完成勾选已恢复（详见 [final-acceptance.md](final-acceptance.md)）。

| 跟踪标识（级别 / 任务） | 缺口与根因 | 改进项与关闭验证 | 当前状态 |
|---|---|---|---|
| GAP-01（P0 / Task 5、7） | 正式 E2E 依赖 `POST /api/v1/demo/journey` 旁路，真实 Syslog/HTTP Pull 未以同一事件贯穿检测、持久化处置、回读、审计和 Web；历史 12ms/79ms 只是 demo 数据 | 移除正式验收对 demo 旁路的依赖，分别由 Syslog、HTTP Pull 驱动真实 `make smoke`，按 `event_id`/`trace_id` 核对 Outbox/Kafka、唯一命令、回读、device/action/audit 与六页面，保存真实主链和浏览器原始报告 | **验证通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；2026-12-22 真实 `make smoke`、双入口主链、双链审计、Playwright journey/states 与 `e2e-mainline` CI 均通过；#143/#144/#146 交付，PR #159/#164/#158 |
| GAP-02（P0 / Task 2、3） | 规则版本/发布、期望状态、控制面审计及待重试事件仍以进程内存为状态源，重启或多副本下无法保证历史、链与补写一致 | 将上述状态接入持久化事务与恢复流程；执行真实控制面重启、滚动重启和多副本测试，验证无新业务写入时审计仍自动补写 | **恢复演练与重启验证通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；控制面独立 `tcgp_control` 持久库真实重启、待补写跨重启自动落链（seq=2）及滚动重启测试通过；#147/#152 交付，见 [recovery-drill.md](recovery-drill.md) |
| GAP-03（P0 / Task 4、5） | 命令、执行尝试、执行 DLQ 和告警默认使用内存，恢复只覆盖当前进程；已有持久化服务接口不等于已接入生产主链 | 将持久化命令、尝试、DLQ 与告警接入真实数据面；重启后验证 PENDING/RUNNING/RETRYING、断网、重试耗尽、Saga 补偿及重复事件幂等 | **主链与恢复演练通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；真实数据面重启、FAILED/ROLLED_BACK、TIMEOUT→RETRYING→SIGKILL→重启、并发租约单副本生效及跨进程状态恢复测试通过；#143/#152 交付，见 [recovery-drill.md](recovery-drill.md) |
| GAP-04（P1 / Task 2、3） | 发布失败回归门禁、区域状态隔离、ACK checksum、自主审计补写及尾部/整链删除检测不完整，局部实现未形成完整反例闭环 | 阻断失败样例发布；完成区域 A/B 拉取、ACK、回滚隔离和错误 checksum 反例；让篡改、序号缺口、尾部删除、整链删除均触发可观测告警 | **反例与恢复演练通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；内容篡改/删尾/整链删除均 `valid=false` 且 `AUDIT_CHAIN_TAMPERED` 告警计数 3，失败回归与 ACK 反例通过；#147/#152 交付，见 [recovery-drill.md](recovery-drill.md) |
| GAP-05（P1 / Task 4、9） | 审查发现迁移 owner 与应用账号未分离，表 owner 或高权限应用角色可能绕过 RLS；仅检查表归属不能证明数据库隔离生效 | Compose、CI 与目标环境使用非 owner、非超级用户、非 `BYPASSRLS` 应用账号；执行空库/重复迁移及 `verify_rls.sql` 跨租户/区域反例。`test-migrations.sh` 不能替代应用角色 RLS 验证 | **已在最终基线 `1787fb2` 验证通过**：`db-migration`/`isolation-redaction`/`test-migrations.sh` 使用 `tcgp_migrate`/`tcgp_app` 非 owner 角色通过；本地单节点 K3s staging 中 `tcgp_app` 无上下文 0 行、匹配租户/区域 12 行、跨区域 0 行；#147/#148 交付 |
| GAP-06（P1 / Task 6） | 实际 BFF 与 OpenAPI/生成类型漂移，过滤、详情、错误、幂等、分页、超时和 BLOCKED 语义不一致，生成检查未覆盖全部运行时行为 | 对齐契约、BFF 与生成类型；通过 `make contract-check STRICT=1`、生成漂移及运行时契约测试，覆盖极值分页、A→B→原键重放 A、挂起下游和 BLOCKED 端到端映射 | **契约与生成漂移检查通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；`make contract-check STRICT=1`、生成漂移与运行时契约测试通过；#145/#149 交付，PR #157/#161 |
| GAP-07（P1 / Task 7） | 五态主要依赖 URL/fetch 桩和一次性 Web 验证，缺少入库浏览器回归；局部失败会隐藏成功模块，历史页面结果不能代表持续回归 | 将 Playwright 旅程纳入 CI，六页面分别验证真实 loading/empty/forbidden/partial/timeout，修复局部失败隔离并保存 HTML/JUnit、截图和追踪 | **浏览器回归进入 CI 并通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；Playwright journey 6 passed、states/axe 40 passed 在 `e2e-mainline` CI 运行，规则局部失败保留成功模块；#146/#149 交付，PR #158/#161 |
| GAP-08（P1 / Task 4、8） | 采集 DLQ 易失且不可受控重放，身份/HMAC/L3 密钥职责未完全分离，Outbox 设备分区与多 relay 顺序保证不足 | 持久化采集死信并验证跨重启幂等重放；完成 fake KMS 版本、轮换、历史读取测试；以 `device_id_hash` 验证多 relay 下同设备顺序与至少一次投递 | **DLQ/密钥/顺序测试与恢复演练通过，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；死信跨数据面重启保留、真实 PG 应用角色幂等重放、KMS 轮换/历史读取与多 relay 顺序测试通过；#147/#152 交付，见 [recovery-drill.md](recovery-drill.md) |
| GAP-09（P1 / Task 9） | 中心/区域迁移、`DATA_PLANE_URL`、staging values 与生产 digest 配置存在确定性错误，静态清单和历史发布记录未形成目标环境证据 | 通过 Helm lint/template、角色空库/重复迁移和缺 digest 反例；使用 `test-migrations.sh` 辅助核对角色 SQL，再在真实 staging 用批准 digest 执行 `smoke-staging.sh` 的真实主链、授权、Web、恢复检查 | **已在最终基线 `1787fb2` 验证通过**：`test_helm.py` 19 tests、helm lint/template、缺 digest/生产 URL 反例与 `test-migrations.sh` 通过；本地单节点 K3s staging 以不可变 digest 部署并执行四类真实 smoke 全 PASS（[staging-k3s.md](staging-k3s.md)，边界如实标注）；#148/#154 交付 |
| GAP-10（P1 / Task 10） | M1-16 排除性能压测与 R1 的 2,000 终端退出口径冲突，当前没有真实主链性能及控制面、数据面、算法核心域覆盖率报告 | 按 §1.1 留存 2,000 终端 P95/P99、错误率、处置成功率、Outbox 积压原始报告；核心域覆盖率 ≥70% 或取得正式豁免，不用 demo 时延替代 | **性能与覆盖率达标，已在最终代码基线 `main@1787fb2` 重验通过并通过 main CI run 50961638892**；2,000 终端基线（检测 P50 31.791ms/P95 224.383ms/P99 242.109ms、处置 P95 211.888ms、成功率 1.0000、最终积压 0）见 [perf-baseline.md](perf-baseline.md)；数据面 75.33%、控制面 176 tests + JaCoCo、算法 98.39% 进入 CI；#150/#151 交付，PR #166/#162 |
| GAP-11（P2 / Task 1、11） | M1/M2 基线、README/内审状态及系统设计需求矩阵曾把历史证据、后续目标写成当前事实，造成文档间漂移 | 统一当前 SHA 与历史证据边界，同步 README、M2、Runbook、metrics、决策、内审和系统设计；执行文档检查并人工核对状态、基线与需求范围 | **文档同步与最终冻结完成**；README、metrics、Runbook、决策/内审/M2、系统设计矩阵、local K3s staging 记录已同步 `1787fb2` 基线、M1 完成结论与外部未实现边界，`python3 scripts/check_docs.py` 通过；#153/#154 交付 |
| GAP-12（P2 / Task 11） | Runbook 曾将自治、自动建 Issue、OIDC/KMS 等目标能力误写为现状，原复盘漏记 demo 旁路、内存持久化、一次性 Web 验证、部署错误和文档漂移 | 按现状/目标/外部阻塞改写 Runbook，在本节登记十二类缺口及验证方式；执行 `python3 scripts/check_docs.py`，未重验项不得提前关闭 | **已登记、同步并复核通过**；Runbook 现状/目标/外部阻塞分栏，`check_docs.py` 通过；最终代码基线 `1787fb2` main CI run 50961638892 全绿，M1 已完成，外部未实现能力仍明确排除 |

### 7.2 历史改进记录（不替代当前缺口重验）

以下保留原复盘记录用于追溯；历史 Issue 的关闭状态不抵扣 GAP-01～GAP-12，也不构成当前 SHA 的验收证据。

| # | 问题 | 改进项 | Issue | 优先级 |
|---|---|---|---|---|
| 1 | 审计只有 API，门户没有审计页，审计员无法自助查询 | 新增审计查询页并展示链校验结果 | [#79](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/79) | `p:1` |
| 2 | 指标只有 JSON 拉取端点，未接 Prometheus/告警，SLO 无法自动发现 | 接入 Prometheus/Grafana 并配置 SLO 告警规则（本地已完成） | [#80](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/80)（已关闭）；生产 APM、外部告警通道与 ServiceMonitor 现场接入见 runbook §7 与 M6（原 M2-03 目标环境部分） | `p:1` |
| 3 | D4 真机实验环境与生产运维信息曾缺失 | 真机下发回读、生产域名/证书/值班已补齐 | [#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86)（已关闭）、[#85](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/85)（已关闭） | `p:1` |

## 8. 决策收口结论

> 本节记录 D1–D8 的决策状态；M1 已于 2026-12-22 在代码验证基线 `1787fb2` 完成重新验收（见 [final-acceptance.md](final-acceptance.md)），本地单节点 K3s staging 边界见 [staging-k3s.md](staging-k3s.md)。

- 已关闭：D1（2026-12-19，ADR-0005）、D2/D3（ADR-0006/0007）、D5（合规基线）、D6（2026-12-18）、D7（2026-12-19）、D8（内部评审归档，2026-12-19）。
- D4：已完成真机验证（TC-D4-01~08），型号/固件/受支持档位与差异清单见 `docs/device-lab.md`；#86 已于 2026-12-21 关闭。
- 跟踪 Issue：[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)、[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86)、[#85](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/85) 均已关闭；这些是历史 Issue 状态，当前 GAP-01～GAP-12 的整改与重验仍以 §1.2 为准，不得据此认定 M1 无开放事项。

## 9. M1-01～18 当前实现追踪矩阵

本矩阵是最终代码验证基线 `1787fb2` 的需求追踪索引；2026-12-22 重新验收后，当前有效证据均来自该基线上执行的可重复命令与原始输出（详见 [final-acceptance.md](final-acceptance.md) 与 [staging-k3s.md](staging-k3s.md)）。历史证据仅用于追溯，不作为本次通过依据。

| 需求 | 设计 | 规范 | 当前代码/配置 | 当前测试与重验入口 | 历史证据（非当前验收） | 当前有效证据 |
|---|---|---|---|---|---|---|
| M1-01 | 系统设计 §12.4～12.5、§13.4；playbook §2、§5、§13 | STD-OPS-001 §3；STD-QA-001 §9 | `.github/`、`protection.json`、`security.json`、`.github/labels.txt` | GitHub 分支保护与安全开关 API；CI 必需检查实际运行记录 | 本文 M1-01：#8/#10、run `50308278489` | 已验证（1787fb2）：8 项 required checks 经 API 核对生效，main CI run 50961638892 通过 |
| M1-02 | 系统设计 §12.5、§13.1；playbook §2、§5 | STD-DOC-001 §4、§10；STD-BE-001 §3 | `Makefile`、`.pre-commit-config.yaml`、`commitlint.config.cjs`、`docs/adr/` | `pre-commit run --all-files`、`make verify-strict`、commitlint 正反例 | 本文 M1-02：#43/#61 | 已验证（1787fb2）：make verify-strict PASS（前端 26 tests、控制面 176 tests、Go -race、算法 15 tests） |
| M1-03 | 系统设计 §12.4～12.5、§13.1；playbook §5、§7、§13～14 | STD-OPS-001；STD-QA-001 §9 | `.github/workflows/`、`.github/dependabot.yml`、`release-please-config.json`、`.release-please-manifest.json` | 当前 PR/main 的 verify、secret-scan、docs、compliance、CodeQL、contract 与发布运行记录；真实主链/Web 门禁覆盖核查 | 本文 M1-03：#44/#61/#104/#106、release #63 | 已验证（1787fb2）：main CI run 50961638892 全绿；workflow 与分支保护见 #149/#153 证据 |
| M1-04 | 系统设计 §6.1～6.4、§14.1 阶段一 | STD-API-001 §3～6 | `contracts/`、`Makefile`、`frontend/src/api/generated/`、Proto/事件生成链路 | `make contract-check STRICT=1`、生成漂移、路由/参数/响应 Schema 与兼容性反例 | 本文 M1-04：#45/#62 | 已验证（1787fb2）：make contract-check STRICT=1 PASS（7 OpenAPI / 3 Proto / 2 Event），生成漂移与运行时契约测试通过 |
| M1-05 | 系统设计 §7.2、§7.6、§8.5 | STD-DB-001 §4～7；STD-DATA-001 §5 | `data-plane/migrations/`、`deploy/compose/docker-compose.dev.yml`、角色与 RLS 配置 | CI `db-migration`、`data-plane/tests/verify_schema.sql`；空库/重复迁移和非 owner 应用角色隔离反例 | 本文 M1-05：#46/#66 | 已验证（1787fb2）：test-migrations.sh PASS；本地单节点 K3s staging 控制面 2/数据面 8 迁移、重复迁移不变、RLS 跨区域 0 行 |
| M1-06 | 系统设计 §5.1～5.2、§9.3 | STD-BE-001 §5；STD-ENF-001 §4；STD-DATA-001 §5 | `data-plane/internal/ingest/`、`data-plane/internal/normalize/`、`data-plane/internal/pipeline/` | Syslog、HTTP Pull、normalize、processor、ratelimit、deadletter 测试；真实入口主链与 DLQ 跨重启重放 | 本文 M1-06：#47/#67 | 已验证（1787fb2）：make smoke 双入口真实主链与 K3s staging Syslog/HTTP Pull PASS；DLQ 跨重启与幂等重放 PASS |
| M1-07 | 系统设计 §5.3、§8.4～8.5 | STD-DATA-001 §4 | `data-plane/internal/identity/`、`data-plane/internal/l3/` 与密钥配置 | `identity_test.go`；候选键、随机 MAC、租户/区域隔离，以及独立 pepper/HMAC/DEK/KEK 轮换测试 | 本文 M1-07：#48/#68 | 已验证（1787fb2）：verify-strict 中 identity/l3 测试通过；覆盖率 identity 87.50%、l3 74.52%；合成数据脱敏检查通过 |
| M1-08 | 系统设计 §5.4～5.5、附录 D | STD-RULE-001 §3～6 | `control-plane/src/main/java/com/tcgp/controlplane/rule/`、`contracts/rules/rule-dsl.v1.schema.json` | RuleDslValidator、RuleCompiler、RuleRegression、BuiltInRuleSample 测试；失败回归阻断发布与版本跨重启测试 | 本文 M1-08：#49/#70 | 已验证（1787fb2）：verify-strict 中 RuleDslValidator/RuleCompiler/RuleRegression/BuiltInRuleSample 测试通过；失败回归阻断发布通过 |
| M1-09 | 系统设计 §5.4、§6.3、§9.2 | STD-AI-001 §4；STD-BE-001 §6 | `data-plane/internal/detection/`、`contracts/events/compliance.result.v1.json` | detection PostgreSQL/Outbox/Kafka 集成测试；重复事件、事务回滚、同设备顺序及真实采集到处置主链 | 本文 M1-09：#50/#71/#99 | 已验证（1787fb2）：make smoke、恢复演练与 K3s staging 验证检测结果、Outbox/Kafka、重复幂等与设备顺序 |
| M1-10 | 系统设计 §5.12、§8.2、§8.5 | STD-BE-001 §4、§7；STD-DATA-001 §4 | `control-plane/src/main/java/com/tcgp/controlplane/security/`、BFF 控制器与数据面 RLS | TenantIsolationIntegrationTest、PermissionCatalogTest；跨租户/区域 400/403/审计及数据库层隔离反例 | 本文 M1-10：#51/#69 | 已验证（1787fb2）：verify-strict 中租户隔离/PermissionCatalog/契约测试通过；K3s staging 授权 smoke 14 项 PASS；数据库 RLS 反例通过 |
| M1-11 | 系统设计 §5.5～5.6、§9.4 | STD-RULE-001 §7 | RuleVersionStore、RuleReleaseService、RuleReleaseController | RuleReleaseControllerIntegrationTest；区域 A/B、失败回归、错误 checksum、幂等重放、回滚及多副本重启 | 本文 M1-11：#52/#72 | 已验证（1787fb2）：RuleReleaseController/PostgresRuleReleasePersistence/RuleRegression 测试通过；恢复演练与 staging 控制面重启保持发布状态 |
| M1-12 | 系统设计 §5.9、§8.6 | STD-DATA-001 §6 | `control-plane/src/main/java/com/tcgp/controlplane/audit/`、AuditController、审计重试与校验任务 | AuditService、ResilientAuditSink、AuditChainVerifier、AuditChainIntegrationTest；自动补写和篡改/缺口/尾部/整链删除演练 | 本文 M1-12：#53/#73 | 已验证（1787fb2）：审计单测/集成测试通过；recovery-drill 篡改/删尾/整链删除/自动补写 PASS；staging 双链 valid=true |
| M1-13 | 系统设计 §5.7、§6.5 | STD-ENF-001 §3～6 | `data-plane/internal/enforcement/` 中模拟适配器与契约实现 | `simulator_test.go`、`contract_test.go`；成功、失败注入、回读差异、超时/认证/拒绝分类及生产装配主链 | 本文 M1-13：#54/#74 | 已验证（1787fb2）：Go enforcement simulator/contract 测试通过；make smoke 与 staging 拒绝/回读不一致/超时路径 PASS |
| M1-14 | 系统设计 §5.7、§9.1～9.4 | STD-ENF-001 §5；STD-BE-001 §6 | `data-plane/internal/enforcement/orchestrator.go`、`postgres_store.go`、`postgres_audit.go`、`result_consumer.go`、`cmd/dataplane/`；`internal/journey/` 仅用于 DEMO | 持久化编排与真实进程重启测试；幂等、退避、DLQ、状态机、断网恢复和 Saga 补偿，#143/#152 最终主链与恢复证据 | 本文 M1-14：#55/#75 | 已验证（1787fb2）：Go enforcement 与 recovery-drill 真实重启/状态恢复/DLQ/补偿/租约 PASS；staging TIMEOUT→RETRYING→删除 Pod→FAILED PASS |
| M1-15 | 系统设计 §5.12、§8.2～8.3 | STD-FE-001 §5～8；STD-API-001；STD-DATA-001 | `frontend/src/`、控制面 BFF、`frontend/src/api/generated/` | App/Rules/Audit/Runtime 测试与 axe；生成类型漂移；六页面真实五态、局部失败、角色矩阵和 Playwright 浏览器旅程 | 本文 M1-15：#56/#76；审计页 #79/#84 | 已验证（1787fb2）：verify-strict 前端 26 tests + build；Playwright journey 6 / states 40 PASS（K3s staging 前端）；生成类型契约通过 |
| M1-16 | 系统设计 UC-01/UC-02、§13.1～13.4、§14.1 R1 | STD-QA-001 §4～6；playbook §5 | `tests/e2e/`、`deploy/compose/`、`data-plane/internal/journey/`（仅 demo） | 真实 Syslog/HTTP Pull `make smoke`、失败/重复/重启场景、结构化日志与非零退出；R1 2,000 终端报告另按 Task 10 补齐 | 本文 M1-16：#57/#77；第 6 节历史 demo | 已验证（1787fb2）：make smoke PASS（results=17 published=17）；perf-baseline 2,000 终端 PASS；staging-journey PASS |
| M1-17 | 系统设计 §5.13、§8.5、§8.8、§11.1～11.4 | STD-QA-001 §7；STD-DATA-001；STD-OPS-001 | `data-plane/internal/observability/`、`data-plane/internal/metrics/`、控制面指标、`.github/workflows/ci.yml` | trace/redact/metrics 测试；CI `isolation-redaction`、`dependency-review`；真实主链指标、浏览器和部署/性能证据 | 本文 M1-17：#58/#78、#80/#83 | 已验证（1787fb2）：verify-strict 观测/脱敏测试与 isolation-redaction CI 通过；K3s staging NetworkPolicy 正反例与指标验证通过 |
| M1-18 | 系统设计 §13.4、§14.1、§15；playbook §6～7、§15 | STD-DOC-001 §10～11；STD-QA-001 §11～12 | 本文档、M2/Runbook/metrics/决策记录、`scripts/release/` 与验收证据索引 | `python3 scripts/check_docs.py`；Task 10 性能/覆盖率/恢复证据及 Task 11 的 strict、契约、真实 smoke、Web、隔离、Helm 和发布全量重验 | 本文 M1-18：#81、v0.3.0/v0.4.0、run `50390689422`、第 6～8 节 | 已验证（1787fb2）：check_docs.py PASS；final-acceptance.md 与 staging-k3s.md 完成命令、证据、边界与遗留风险冻结，M1 已完成 |
