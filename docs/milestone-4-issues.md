# 里程碑 4 Issue 清单（R3 规模化与智能开发态功能）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M4-001 |
| 版本 | V1.2 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M4：R3 开发态功能实现——10 万终端开发态容量模型与基线、行为基线与模型治理、合规标准库、SLO/错误预算代码路径、门户定制、成本模型、接入协议增强（对应系统设计 R3；生产级指标与目标环境验收已迁移至 M6，开发测试环境全量符合性验收由 M5 承担） |
| 当前状态 | **dev-done（2026-12-25 M4 开发态收口，代码基线 `main@98acf2f`，验收报告 [m4-acceptance.md](m4-acceptance.md)）**；M4-01～M4-06、M4-09 与入口冻结（Issue #288～#295）全部按开发态完成并关闭，#296 随验收报告关闭；开发态遗留缺口 Issue #306（门户明细双语与 FR-POR-03 SSE 等价性 M5 复核）/ #307（目标环境容量校准与本地探测未达标项移交 M6-05）已建；M4 开发态跟踪关闭并移交 M5（[milestone-5-issues.md](milestone-5-issues.md)，入口条件已满足待冻结进入 active）；原 M4-08 生产级/目标环境验收统一归 M6（[milestone-6-issues.md](milestone-6-issues.md)），不将 M4 开发态结果外推为生产验收通过 |
| 当前事实基线 | M1、M2 已完成并冻结（M2 代码验证基线 `main@a94ea85`，验收报告见 [m2-acceptance.md](m2-acceptance.md)）；M3 开发态已于 2026-12-25 收口（dev-done，代码基线 `main@2f324b0`，[m3-acceptance.md](m3-acceptance.md)）；M4 于 2026-12-25 开发态收口（dev-done，代码基线 `main@98acf2f`，[m4-acceptance.md](m4-acceptance.md)）；M5 已于 2026-12-25 dev-done（`main@8596d5d`）；M6 已于 2026-12-28 项目交付验收 done（`main@991428a`、v0.11.1）；当前应用代码基线为 Release v0.13.1（`main@65543db`） |
| 目标 | 完成 R3 开发态功能实现：开发态容量模型与合成负载基线、行为基线与模型治理（默认只告警、灰度与漂移可回滚）、合规标准库、SLO/错误预算与灾备代码路径、门户定制/实时推送/国际化、成本模型、接入协议增强；功能实现与开发态符合性由 M5 全量重审，生产级指标与目标环境验收（含单区域试点上线 Go/No-Go）统一归 M6 |
| 依赖决策 | D1–D8 已关闭（见 [决策清单](decision-list.md)）；D1/D3 按 ADR-0008/0009/0010 执行；D5 合规口径、D8 外部评审触发条件按 M4 入口复核并在 M6 入口再次复核 |
| 参考基线 | [roadmap.md](roadmap.md)；[milestone-2-issues.md](milestone-2-issues.md) §9 迁移映射；系统设计 V1.4 §3.5、§5.10–§5.13、§11.3、§14.1；playbook V2.0；[deployment-topologies.md](deployment-topologies.md)；[milestone-5-issues.md](milestone-5-issues.md)；[milestone-6-issues.md](milestone-6-issues.md) |
| 修订记录 | 2026-12-23 V0.2 新增 M4-08，承接原 M2-01/03/05/07/08 中依赖目标生产环境的部署、企业 IdP/KMS/APM 现场接入、HA/灾备、容量/SLO 与试点上线 Go/No-Go 验证；2026-12-23 V0.3 同步 M2 验收通过并归档（`main@a94ea85`）与 M4-08 生产就绪输入清单移交，M4 仍为滚动规划；2026-12-23 V0.4 同步 M3 进入 active（W0 + M3-11 先行），M4 保持滚动规划；2026-12-25 V0.5 新增 M4-09 接入协议与第三方采集增强，将 M3 开发态确认的可选适配器扩展排入 M4 滚动规划；2026-12-25 V0.6 同步 M3 开发态收口（dev-done）与改进 Issue #269/#270/#271，M4 入口依赖改为 M3 开发态收口完成；2026-12-25 V0.7 同步 PR #278/#280/#282 性能回归与长稳态修复后的最终开发态收口基线 main@2f324b0（V33/V34/V35 迁移与 M3-09 证据重绑），M4 范围与依赖不变；2026-12-25 V0.8 里程碑体系重构：M4 剥离全部生产级/目标环境验收（原 M4-08 与各主题生产级条款迁移至新增 M6 生产级指标与目标环境验收里程碑），开发测试环境全量系统设计符合性验收由新增 M5 里程碑承担，详见 roadmap V3.6 与 milestone-5/6-issues.md；2026-12-25 V0.9 同步 M4 GitHub Issue 拆分（入口冻结 #288、M4-01 #295、M4-02 #291、M4-03 #290、M4-04 #292、M4-05 #293、M4-06 #294、M4-07 #296、M4-09 #289）；2026-12-25 V1.0 M4 入口冻结并进入 active：冻结执行顺序与波次、详细工作包、验收命令、Environment/证据要求与 D5/D8 复核记录，本文件由滚动规划升级为可执行规划稿；2026-12-25 V1.1 M4 开发态收口（dev-done）：按代码基线 `main@98acf2f` 归档 [m4-acceptance.md](m4-acceptance.md)、命令矩阵与逐项证据，Issue #288～#295 开发态关闭、#296 随报告关闭，开发态遗留缺口 Issue #306/#307 建单并分别移交 M5-05/M6-05，M4 开发态跟踪关闭并移交 M5（入口条件已满足待冻结），生产级验收仍归 M6 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.1 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.2 | 2026-12-29 | 文档全量复审同步：当前事实基线更新为 M5 dev-done、M6 done 与当前发布 v0.13.1；适用基线 playbook V2.3 | 开发者 | 文档治理 |

## 1. 执行规划与入口冻结说明

- M4 已于 **2026-12-25 完成入口冻结并进入 active**：本文件由滚动规划升级为可执行规划稿（V1.0），详细工作包、依赖、执行波次、验收命令、环境与证据要求及 GitHub Issue（#288～#296）已冻结；执行中不扩张范围，新需求另立 Issue 并按变更控制评估。
- 入口确认：M3 开发态验收报告（[m3-acceptance.md](m3-acceptance.md)）已确认；M4 支持矩阵与开发态容量模型口径已确认；目标生产环境、企业 IdP/KMS、APM、WORM、现网 NAC 等外部条件统一由 M6-01 冻结，不再作为 M4 入口条件或阻塞项。
- 2026-12-23 M2 重新基线后，原 M2-01/03/05/07/08 中依赖目标生产环境的外部验证统一由 **原 M4-08 生产就绪与单区域试点上线验证** 承接；M2 仅保留本地/标准组件可验证的功能与生产级代码路径。D/E 为单区域试点默认最小规模生产形态，A/B/C 用于需要高可用或中大规模的场景（ADR-0008/0010）。该部分现已整体迁移至 M6。
- 2026-12-25 里程碑体系重构：为避免生产级验收与外部依赖再次阻塞功能开发（重演 M3 阻塞点），M4 剥离全部生产级/目标环境验收与外部资源依赖，仅保留 R3 开发态功能；新增 **M5 开发测试环境系统设计符合性验收**（全量重审 M1–M4 FR/NFR，见 [milestone-5-issues.md](milestone-5-issues.md)）与 **M6 生产级指标与目标环境验收**（承接 M3 T1–T10、原 M4-08 与各主题生产级条款，见 [milestone-6-issues.md](milestone-6-issues.md)）。

### 1.1 入口复核记录（D5/D8）

| 决策 | M4 入口复核结论 | 约束 |
|---|---|---|
| D5 合规与法务口径 | 维持等保三级口径、审计在线热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）、L3 明细不出区域；M4-03 标准库只做条款到模板映射与裁剪版本化，不替代正式等保测评或法律意见 | 生产条款覆盖评审与真实合规现场验证归 M6-07/M6-08；安全与数据主权门槛不降低 |
| D8 外部复核资源 | 维持内部自查；正式上线、重大架构/跨域变化、新增厂商适配器或安全事件后重新评估；M4 不启动外部渗透/正式等保测评 | D8 触发条件与记录在 M6-09 入口复核 |

### 1.2 执行顺序与波次

> 单一活跃工作流按波次推进；同波次内可按 Issue 先后或并行，但必须保持独立分支、独立 PR 与门禁闭环。

| 波次 | Issue | 主要交付 | 依赖 | 环境 |
|---|---|---|---|---|
| W1 接入协议补全 | [#289](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/289) M4-09 | OTLP/gRPC + Protobuf、Prometheus RW v2、SNMP v3 DES/3DES + SHA-224/384、适配器进程内 TLS/mTLS、Beats 窗口批量 ACK、Zeek/Suricata 旁路模板 | M3 开发态收口 | 本地 Compose / Go 单测 / 插件冒烟 |
| W1 合规标准库 | [#290](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/290) M4-03 | 条款库/模板映射/裁剪/版本化、发布复用规则审批灰度回滚与审计 | M3 开发态收口 | 控制面 + 数据面本地/PostgreSQL |
| W2 行为基线 | [#291](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/291) M4-02 | 行为基线模型、训练/推理分离、模型注册/签名/指标、设备组灰度/漂移/回滚、默认只告警 | M4-03 规则/模板链路（建议先完成 W1） | 算法服务 + 控制面/数据面 + 临时 PostgreSQL |
| W2 SLO/错误预算 | [#292](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/292) M4-04 | SLO 看板/多窗口燃烧率/SLO 告警、错误预算耗尽冻结机制、灾备演练脚本与恢复手册 | M3 可观测基线 | 本地 Compose / 单节点 K3s staging |
| W3 门户运营能力 | [#293](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/293) M4-05 | 品牌/主题/文案配置、实时推送与断线重连、UTC/时区、中英双语、权限/脱敏/axe 回归 | M3-11/M3-12 门户基线与 W2 接口稳定 | 前端 + 控制面 + Playwright/axe |
| W3 成本模型 | [#294](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/294) M4-06 | 单终端年化成本模型、分摊口径与优化清单（参数化输入） | M3 性能基线与 W1/W2 资源口径 | 本地/文档/脚本 |
| W4 容量模型与基线 | [#295](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/295) M4-01 | 10 万终端/50,000 EPS 开发态容量模型、可配置合成负载与短时验证、瓶颈定位 | M4-09～M4-06 主要功能完成 | 本地 Compose（单机开发环境） |
| W4 收口与移交 | [#296](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/296) M4-07 | M4 开发态验收报告、命令矩阵、残余风险、向 M5/M6 移交输入 | M4-01～M4-06、M4-09 完成 | 干净 `main` 基线 + 全量门禁 |
| W0 入口冻结 | [#288](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/288) | 本文件 V1.0、M4 Issue 拆分、roadmap/README 状态 active、D5/D8 复核记录 | M3 dev-done | 文档与 GitHub 同步 |

### 1.3 通用验收与证据要求

- 每个 Issue 完成前必须通过：`make verify-strict`；改动 `contracts/**` 追加 `make contract-check`；改动 `deploy/**` 追加 `helm lint deploy/helm/*` 并同步 `docs/runbook.md`；有迁移改动追加 `bash scripts/release/test-migrations.sh`。
- 涉及多租户、审计、L3 脱敏、处置幂等、迁移回滚的新增逻辑必须有测试，并在测试名或注释中标注规范编号（STD-*/FR-*/NFR-*）。
- 证据必须绑定当前代码 SHA、干净工作区、环境边界与可复现命令/原始输出；开发态结果不得外推为目标环境或生产级已验证。
- 禁止：`latest` 标签、明文密钥、跳过或关闭测试/门禁、绕过审批与审计、在日志/报表输出 L3 明文。
- 明确归 M6 的生产级验证项不在 M4 执行或勾选；M4 收口后全部移交 M5 全量符合性验收与 M6 生产级验收。

## 2. 里程碑验收方向

> 以下为 M4 开发态验收方向（2026-12-25 收口为 dev-done，代码基线 `main@98acf2f`；逐项证据与边界见 [m4-acceptance.md](m4-acceptance.md)）；仅代表开发态完成，不代表生产或目标环境验收通过。

- [x] 10 万终端与 50,000 EPS 开发态容量模型与合成负载基线通过（M4-01 #295，NFR-PERF-03/05；目标环境验证归 M6-05，开发态遗留 #307）。
- [x] 行为基线按设备组灰度、漂移监控与回滚在开发/测试环境通过，异常默认只产生告警、不直接自动阻断（M4-02 #291，FR-AI-01~04；生产误报目标验收归 M6-08）。
- [x] 合规标准库支持条款到规则模板、裁剪与版本化（M4-03 #290，FR-GOV-06；生产条款覆盖评审归 M6-08）。
- [x] SLO 看板、错误预算与 SLO 告警代码路径落地（M4-04 #292，FR-OBS-02；目标环境 SLO 与灾备演练归 M6-04、M6-06）。
- [x] 门户品牌/主题/文案、实时推送与断线重连、中英双语达到开发态要求（M4-05 #293，FR-POR-02/03、NFR-I18N-01；生产验收归 M6-08，开发态遗留 #306）。
- [x] 单终端年化基础设施成本模型与优化清单可核算（M4-06 #294，NFR-COST-01；目标环境成本目标评审归 M6-08）。
- [x] 接入协议与第三方采集增强（M4-09 #289，FR-ING-01/02/03/05）：OTLP/gRPC 与 Protobuf、Prometheus Remote Write v2、SNMP v3 DES/3DES、采集适配器进程内 TLS 终结、Beats 窗口批量 ACK 优化与 Zeek/Suricata 旁路容器编排模板按规划落地并通过开发/本地验证。
- [x] 功能 P0 清零、无未处理高危漏洞，完成 M4 开发态收口验收报告并向 M5（全量符合性验收）与 M6（生产级验收）移交输入（M4-07 #296，[m4-acceptance.md](m4-acceptance.md)）。
- 原 M4-08 生产就绪与单区域试点上线验证已迁移至 M6（M6-02～M6-10），不在 M4 验收范围（承接关系见 [milestone-6-issues.md](milestone-6-issues.md) §1）。

> 收口说明（2026-12-25）：M4 开发态跟踪关闭并移交 M5；开发态遗留缺口 #306（门户业务明细双语与 FR-POR-03 SSE 等价性 M5-05 复核）、#307（目标环境容量校准与本地探测未达标项 M6-05）已建单；生产级/目标环境验收统一归 M6，不计入 M4 完成结论。

## 3. 规划主题

### M4-01 10 万终端与 50,000 EPS 开发态容量模型与基线

| 项 | 内容 |
|---|---|
| 标签 | `type:test` `area:quality` `p:0` `risk:high` |
| 关联 Issue | [#295](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/295) |
| 依赖 | M3 开发态收口完成（dev-done）；M4-09～M4-06 主要功能完成（W4）；开发态合成负载与容量模型口径 |
| 对应规范 | NFR-PERF-01/02/03/04/05；系统设计 §10、§14.1 |
| 不做范围 | 不将 M3 的 1 万终端结果或 M4 开发态模型外推为 10 万终端/50,000 EPS 已在目标环境验证；目标环境容量与 50,000 EPS 验收归 M6-05；不在未冻结容量口径前承诺硬件采购 |

**退出方向**

- 基于系统设计 §10.3 形成 10 万终端/50,000 EPS 开发态容量模型（分区、存储、连接池与资源余量假设），并在开发态合成负载基线上验证可扩展性与瓶颈定位。
- 性能报告包含环境、负载模型、P50/P95/P99、错误率、积压消化与短时/可选稳态结果；开发态未达标项有定位、整改或移交 M6 的说明。

**验收命令**：`bash scripts/release/perf-m3-baseline.sh`、`make verify-strict`、`python3 scripts/check_docs.py`；证据绑定 SHA、环境边界与负载模型。

### M4-02 行为基线与模型治理

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:algo` `area:control` `p:0` `risk:high` |
| 关联 Issue | [#291](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/291) |
| 依赖 | M3 开发态收口完成（dev-done）；M4-03 规则/模板链路（建议 W1 完成后进入 W2）；设备类型/角色/区域分组数据口径与脱敏合成数据 |
| 对应规范 | FR-AI-01~04；系统设计 §5.10、§9.3、§13.2 |
| 不做范围 | 不建设外部机器学习平台；不让模型异常直接触发自动阻断；不将误报率目标准为开发态已验证（生产误报目标与漂移验收归 M6-08） |

**退出方向**

- 按设备类型/角色/区域建立行为基线，训练与推理分离，模型注册、版本、签名、指标留档可追溯。
- 模型支持按设备组灰度、回滚与漂移监控；异常默认只告警并进入人工确认流程；误报指标在开发态验证集达到 M4 入口冻结目标（生产数据口径与目标达成验收归 M6-08）。

**验收命令**：`cd algorithm && uv run pytest`、`cd data-plane && go test -race ./...`、`cd control-plane && ./mvnw -B verify`、`make verify-strict`。

### M4-03 合规标准库

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `p:0` |
| 关联 Issue | [#290](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/290) |
| 依赖 | M3 开发态收口完成（dev-done）；合规标准条款范围确认（W1） |
| 对应规范 | FR-GOV-06、FR-DET-02；系统设计 §5.11；[compliance-baseline.md](compliance-baseline.md)；D5；STD-RULE-001、STD-API-001、STD-DB-001 |
| 不做范围 | 不替代正式等保测评或法律意见；不声称未经评审的条款覆盖；生产条款覆盖范围与裁剪评审归 M6-08 |

**退出方向**

- 合规标准库支持条款到规则模板的映射、裁剪与版本化，模板发布走规则校验、审批与灰度回滚流程。
- 标准条款与规则版本可追溯，审计与报表口径一致；覆盖范围与未覆盖边界在文档中明确。
- 开发态演练覆盖条款映射、裁剪、版本化与发布审批回滚；生产条款适用性与覆盖评审由 M6-08 确认。

**验收命令**：`cd control-plane && ./mvnw -B verify`、`cd data-plane && go test -race ./...`、`make contract-check`、`make verify-strict`；有迁移时追加 `bash scripts/release/test-migrations.sh`。

### M4-04 SLO、错误预算与灾备代码路径（开发态）

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:deploy` `p:0` `risk:high` |
| 关联 Issue | [#292](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/292) |
| 依赖 | M3 开发态收口完成（dev-done）；可观测与开发/测试环境基线（W2） |
| 对应规范 | FR-OBS-02；NFR-AVL-01/03、NFR-MNT-01；系统设计 §11.3、§9；STD-OPS-001、STD-QA-001 |
| 不做范围 | 不将本地或单节点演练结果外推为生产多活；目标环境 SLO、错误预算与完整灾备演练归 M6-04、M6-06；不在外部评审未触发时启动正式等保测评 |

**退出方向**

- SLO 看板、多窗口燃烧率与基于 SLO 的告警代码路径落地，错误预算耗尽时冻结非紧急发布机制在开发/测试环境验证。
- 灾备演练脚本与恢复手册覆盖本地/标准组件环境可用性、RPO/RTO、中间件故障模拟与恢复流程；目标环境核心 API NFR-AVL-01 达标与完整灾备演练归 M6-04、M6-06。

**验收命令**：`cd control-plane && ./mvnw -B verify`、`cd data-plane && go test -race ./...`、`make verify-strict`、`python3 scripts/check_docs.py`；改动 deploy 时追加 `helm lint deploy/helm/*`。

### M4-05 门户定制、实时推送与国际化

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:frontend` `area:control` `p:1` |
| 关联 Issue | [#293](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/293) |
| 依赖 | M3 开发态收口完成（dev-done）；M3-11/M3-12 门户基线与 W2 接口稳定（W3）；品牌与文案配置需求确认 |
| 对应规范 | FR-POR-02/03；NFR-I18N-01；系统设计 §5.12；STD-FE-001、STD-API-001、STD-DATA-001 |
| 不做范围 | 不做与当前门户无关的独立站点；不降低无障碍、脱敏与租户隔离要求；生产环境门户验收归 M6-08 |

**退出方向**

- 品牌、主题与文案可配置化；实时推送与断线重连可用且不绕过权限与数据域。
- UTC 存储、本地展示与时区/双语切换完整；无障碍与权限回归通过。

**验收命令**：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`、`cd frontend && pnpm test:e2e:states`、`make verify-strict`、`make contract-check`。

### M4-06 成本模型与优化清单（开发态）

| 项 | 内容 |
|---|---|
| 标签 | `type:chore` `area:deploy` `p:1` |
| 关联 Issue | [#294](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/294) |
| 依赖 | M3 开发态收口完成（dev-done）；开发态容量模型与资源基线（W3） |
| 对应规范 | NFR-COST-01；系统设计 §10.1、§12.2；STD-OPS-001 |
| 不做范围 | 不以降低成本为名削弱高可用、数据主权、审计留存与安全门禁；目标云/机房成本数据与单终端年化成本评审归 M6-08 |

**退出方向**

- 形成单终端年化基础设施成本模型与分摊口径（开发态资源假设与参数化输入），输出成本优化清单并通过容量、可用性与安全复核。
- 目标环境真实成本数据核算与评审目标达成由 M6-08 验收。

**验收命令**：`make verify-strict`、`python3 scripts/check_docs.py`；模型计算/配置校验补充自动化测试。

### M4-07 M4 开发态收口与移交

| 项 | 内容 |
|---|---|
| 标签 | `type:docs` `p:0` |
| 关联 Issue | [#296](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/296) |
| 依赖 | M4-01 ~ M4-06、M4-09（W4） |
| 对应规范 | playbook 验收条款；系统设计 §14.1；[roadmap.md](roadmap.md) §6；STD-DOC-001 |
| 不做范围 | 不发布未经验证的版本；不将 M4 开发态收口写成生产验收通过；生产级验收与 Go/No-Go 归 M6-10 |

**退出方向**

- M4-01～M4-06、M4-09 开发态功能逐项有当前 SHA、命令与开发/测试环境证据，形成 M4 开发态收口报告并向 M5 移交。
- 开发态遗留缺口、残余风险与移交 M6 的生产级验证输入清单归档。
- M4 开发态收口后由 M5 执行全量 FR/NFR 符合性验收；生产级验收报告与复盘由 M6-10 完成。

**验收命令**：`make verify-strict`、`python3 scripts/check_docs.py`；输出 `docs/m4-acceptance.md`（或清单内报告章节）并绑定 SHA 与环境边界。

### 原 M4-08 生产就绪与单区域试点上线验证（已迁移至 M6）

> 2026-12-25 里程碑体系重构：原 M4-08 不再属于 M4，整体迁移至新增的 [M6 生产级指标与目标环境验收](milestone-6-issues.md)；其工作包、退出方向与验收要求见 [milestone-6-issues.md](milestone-6-issues.md) M6-02～M6-10，承接关系见 M6 §1。历史文档中出现的 M4-08 均按 M6 理解。

| 原 M4-08 内容 | M6 工作包 |
|---|---|
| 目标生产环境部署基线、不可变 digest、GitOps、NetworkPolicy、迁移幂等 | M6-02 |
| 企业真实 OIDC/AD 联邦、break-glass、外部 KMS/Vault、生产 profile 禁桩 | M6-03 |
| APM、指标、日志、追踪、ServiceMonitor、外部告警通道与关键告警演练 | M6-04 |
| 目标环境容量、时延、错误率、积压与 SLO 基线 | M6-05 |
| 备份恢复、故障切换、单点风险演练与 RPO/RTO | M6-06 |
| 真实 WORM、合规留存与现网准入联动 | M6-07 |
| 单区域试点主链/权限/脱敏/审计/回滚抽查与 Go/No-Go、验收报告与复盘 | M6-10 |

### M4-09 接入协议与第三方采集增强（由 M3 开发态可选功能排入）

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:ingest` `p:1` `risk:medium` |
| 关联 Issue | [#289](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/289) |
| 依赖 | M3 开发态接入适配器基线（Syslog/Webhook/DHCP/DNS/RADIUS/SNMP v3/Flow/TACACS+/Prometheus/OTLP HTTP JSON/Influx/Fluent/Beats）（W1）；本项不替代 M6 生产级验收 |
| 对应规范 | FR-ING-01/02/03/05；系统设计 §5.1、§5.3；STD-BE-001、STD-API-001、STD-DATA-001、STD-QA-001 |
| 不做范围 | 不降低既有令牌鉴权、大小/数量上限、租户/区域隔离、L3 脱敏与审计门槛；不在本项内执行生产证书签发、真实设备/采集器现网联调、性能与灾备验收（纳入 M6 生产级验收） |

**退出方向**

- **OpenTelemetry 协议补全**：支持 OTLP/gRPC 与 OTLP/HTTP Protobuf（logs/metrics），与现有 OTLP/HTTP JSON 共用字段映射、trace/span 与资源属性语义以及 415/422/503 错误边界；保持请求体与条目上限、令牌鉴权与热更新。
- **Prometheus 写入补全**：支持 Remote Write v2（符号表、原生直方图/指数直方图）并保持 v1 兼容；维持解压/样本/标签上限与 fail-closed 配置校验。
- **SNMP v3 加密档位补全**：补充 DES/3DES 与 SHA-224/SHA-384 等 USM 档位及配置校验，保持 USM 时间窗防重放、降级拒绝与口令不落日志/载荷。
- **采集适配器进程内 TLS/mTLS**：为 HTTP/TCP 适配器提供可选 TLS 终结、客户端证书校验与证书热更新，默认关闭且未配置证书时保持当前安全行为，配置非法启动 fail-closed。
- **Beats 窗口批量 ACK 优化**：按 `W` 窗口批量确认、限制未确认积压并保持单帧上限/读超时与畸形帧隔离。
- **Zeek/Suricata 旁路容器编排模板**：提供旁路采集容器编排与与 Fluent/Beats/Webhook 转发接入的开发态模板；平台不托管第三方进程，真实采集器与现网联调纳入 M6 生产级验收。
- 所有新增能力补充单测/本地集成测试、配置文档与 `runbook` 边界说明；开发态门禁 `make verify-strict` 保持通过。

**验收命令**：`cd data-plane && go test -race ./internal/ingest/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`、`make verify-strict`、`python3 scripts/check_docs.py`；改动 `deploy/**` 时追加 `helm lint deploy/helm/*` 并同步 runbook。

## 4. 明确不做与入口条件

**M4 明确不做**：正式等保测评与外部渗透（D8 未触发时）、未纳入支持矩阵的厂商/固件全覆盖、商业化独立站点与对外数据开放、超出设计范围的多活写自动裁决。

**M4 入口条件**：

- M3 开发态已按 [roadmap.md](roadmap.md) §5.3 收口并归档验收报告（生产级/目标环境验收统一归 M6）；
- M3 复盘改进项已建 Issue（#269/#270/#271）并分配 M6 归属，无未关闭的高危安全或数据主权问题；
- M4 各主题的详细工作包、支持矩阵、容量模型与验收口径已评审冻结；
- 影响 M4 的外部依赖（行为数据口径、开发态成本模型输入、标准条款范围、开发态容量模型口径）已明确责任与解除条件；目标生产环境、企业 IdP/KMS、APM、WORM、现网 NAC 等外部输入已统一归 M6-01 冻结，不再作为 M4 入口条件。
- 里程碑顺序：M4（R3 开发态功能）→ M5（开发测试环境系统设计全量符合性验收）→ M6（生产级指标与目标环境验收）；生产级验收与外部依赖不再阻塞 M4/M5。

## 5. 验收记录与复盘

> 待 M4-07 执行时填写。本文件当前不预填验收结果，也不将规划方向写成已完成证据。
