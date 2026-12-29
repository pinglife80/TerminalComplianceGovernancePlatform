# 里程碑 5 Issue 清单（开发测试环境系统设计符合性验收）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M5-001 |
| 版本 | V1.6 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M5：开发测试环境系统设计符合性验收（全量重审 M1–M4 功能实现与系统设计 V1.4 FR/NFR 的满足程度） |
| 当前状态 | **dev-done（2026-12-25 M5 开发/测试环境符合性验收收口，代码基线 `main@8596d5d`，验收报告 [m5-acceptance.md](m5-acceptance.md)，追溯矩阵 [m5-traceability.md](m5-traceability.md)）**；M5-00～M5-07（Issue #309～#316）全部完成并关闭；81 条 FR/NFR 逐条追溯（60 FR + 21 NFR），76 条符合（含开发态/ADR 豁免/目标边界说明及 #306 双语/SSE 复核、#318 复验）、5 条部分符合均关联缺口/移交 Issue #307/#319（#306 业务明细双语与 FR-POR-03 SSE 等价性、#317 门户态势总览与模型治理页面已实现并关闭）；#318 已通过本地 K3s staging 重部署与四类 smoke 复验关闭（[staging-k3s.md](staging-k3s.md) §12，基线 `main@6e3ca36`）；无悬空需求、无未关闭开发态 P0 功能缺陷与高危漏洞；M5 开发态跟踪关闭；M6 已于 2026-12-28 项目交付验收通过（done，[milestone-6-issues.md](milestone-6-issues.md)），原开放 Issue #269/#270/#271/#307/#319 已于 2026-12-29 按项目边界关闭并记录移交出处；2026-12-26 开发态收尾完成（Issue #338）：G-01～G-17 内部缺口随 #335 合并、依赖批处理 #337、Release v0.9.0 发布（prod 审批 `pinglife80`，`verify-release` PASS）与本地 K3s staging `main@8a2c383` 复验（控制面 23 / 数据面 38 迁移与四类 smoke PASS，[staging-k3s.md](staging-k3s.md) §13、dev-verification-records.md §4.66） |
| 当前事实基线 | M1 已冻结（代码验证基线 `main@1787fb2`）；M2 已验收归档（代码验证基线 `main@a94ea85`，[m2-acceptance.md](m2-acceptance.md)）；M3 开发态收口（代码基线 `main@2f324b0`，[m3-acceptance.md](m3-acceptance.md)）；M4 开发态收口（dev-done，代码基线 `main@98acf2f`，[m4-acceptance.md](m4-acceptance.md)）；**M5 开发/测试环境符合性验收收口（dev-done，代码基线 `main@8596d5d`，[m5-acceptance.md](m5-acceptance.md)）**；M6 已于 2026-12-28 项目交付验收 done（`main@991428a`、v0.11.1）；当前应用代码基线为 Release v0.13.1（`main@65543db`） |
| 目标 | 在开发/测试环境（本地 Compose、单节点 K3s、临时 PostgreSQL 16、协议模拟器与测试替身）对 M1–M4 已交付功能与系统设计 FR/NFR 的满足程度做全量、可执行、可追溯的核对与验收：重建 FR/NFR 追溯矩阵，重放自动化门禁与关键功能/安全/边界用例，关闭开发态缺口，明确残余风险并移交 M6 生产级输入 |
| 依赖决策 | D1–D8 已关闭（见 [决策清单](decision-list.md)）；D5 合规口径、D8 外部评审触发条件在 M5 入口复核 |
| 参考基线 | [roadmap.md](roadmap.md)；系统设计 V1.4 §3.2、§3.3、§3.5、§14.1、§15；playbook V2.0；STD-QA-001、STD-DOC-001、STD-BE-001、STD-FE-001、STD-DATA-001、STD-OPS-001；M1/M2/M3 验收报告与性能基线 |
| 修订记录 | 2026-12-25 V0.1 建立 M5 清单：新增开发测试环境系统设计符合性验收里程碑，全量重审 M1–M4 FR/NFR；与新增 M6 生产级验收里程碑及 M4 剥离生产验证同步（见 roadmap V3.6）；2026-12-25 V0.2 同步 M4 开发态收口（dev-done，`main@98acf2f`）与移交输入，M5 入口条件已满足待入口冻结（见 roadmap V3.8）；2026-12-25 V1.0 M5 入口冻结并执行收口（dev-done）：冻结工作包/owner/命令/缺口规则并创建 Issue #309～#316，完成 FR/NFR 81 条追溯矩阵与 M1–M4 符合性复核，`make verify-strict`/`check_docs`/契约/Helm/迁移 17/35/前端/控制面/数据面/算法门禁重放 PASS，开发态缺口 #306/#307/#317/#318/#319 建单分类，[m5-acceptance.md](m5-acceptance.md) 归档并向 M6 移交输入（见 roadmap V3.9）；2026-12-25 V1.1 #318 本地 K3s staging 重部署与四类 smoke 复验通过并关闭（`main@6e3ca36`，[staging-k3s.md](staging-k3s.md) §12，结果 74 条符合/7 条部分符合），同步文档与门禁测试漂移修正；2026-12-25 V1.2 #317 门户态势总览 `/overview` 与模型治理 `/models` 页面补齐并通过单测/Playwright states+axe 回归关闭（dev-verification-records.md §4.62），追溯矩阵/验收报告同步；2026-12-25 V1.3 #306 门户业务明细 1884 条 UI 文案中英双语词典与 FR-POR-03/ADR-0012 SSE 等价性复核通过并关闭（dev-verification-records.md §4.63、ADR-0012），结果 76 条符合/5 条部分符合（剩余缺口 #307/#319）；2026-12-26 V1.4 M5 逐条符合性补口复核（`feat/m5-requirements-closure`，ADR-0013/dev-verification-records.md §4.64）：补齐 FR-POL-05/FR-ALT-03/FR-DET-03/FR-GOV-05/FR-AUD-01 与 #306 边缘 i18n，门禁重放 PASS（契约 strict 26 OpenAPI、迁移 19/36、前端 27 files/157 tests、控制面 80 classes/369 tests、数据面全包、算法 23 tests/85.41%），需求结论保持 76 条符合/5 条部分符合（剩余 #307/#319 属 M6/外部依赖）；2026-12-26 V1.5 开发态收尾（Issue #338）：#335 G-01～G-17 内部缺口合并、#337 依赖与基础镜像批处理、Release v0.9.0（run 51898805896，prod 审批 pinglife80，2026-12-26 13:01:32 CST，`verify-release` PASS）与本地 K3s staging `main@8a2c383` 复验（控制面 17→23 / 数据面 35→38 迁移升级与重复升级幂等，四类 smoke PASS，`DEPLOY_RC=0`，[staging-k3s.md](staging-k3s.md) §13、dev-verification-records.md §4.66），需求结论与 M6 阻塞口径不变 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.5 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.6 | 2026-12-29 | 文档全量复审同步：移除 M6 planned/外部依赖阻塞表述，记录 M6 done、原开放 Issue 关闭与当前发布 v0.13.1；适用基线 playbook V2.3 | 开发者 | 文档治理 |

## 1. 范围与定位

- 本里程碑只做**开发/测试环境可复现的符合性核对与验收**：以系统设计 V1.4 的 FR/NFR 为唯一需求事实源，对 M1–M4 已实现功能逐条给出「已满足 / 部分满足 / 未满足（缺口 Issue）/ 不在本里程碑边界（移交 M6 或正式豁免）」结论与证据（代码位置、契约、迁移、自动化测试、可执行命令与原始输出、绑定代码 SHA）。
- 不重复建设功能；验收发现的功能缺陷在本里程碑内修复（只修复验收缺陷，不扩张范围）。
- 不纳入任何目标生产环境或外部资源验证项（真实 3 区域、企业 IdP/KMS、真实 WORM 桶、现网 NAC、目标硬件 24h/72h/10 万终端/50,000 EPS、发布门禁等）；上述项统一由 M6 承接，不得在 M5 中写成已完成或据此降低标准。
- M3 已冻结的开发态证据可作为基线直接引用，但须在 M5 中重放关键命令并重新绑定当前 SHA，避免历史证据漂移；M1/M2 已冻结结论同样按此原则复核。

## 2. 里程碑验收方向

> 以下为 M5 开发/测试环境验收方向（2026-12-25 收口为 dev-done，代码基线 `main@8596d5d`；逐条结论/证据与边界见 [m5-acceptance.md](m5-acceptance.md)、[m5-traceability.md](m5-traceability.md)）；不将开发/测试环境结果外推为目标生产环境验收。

- [x] FR/NFR 追溯矩阵全量重建：系统设计 §3.2 全部 60 条功能需求与 §3.3 全部 21 条非功能需求逐条对应设计章节、实现位置、契约/迁移、测试用例、可执行命令与验收结论；无悬空或未归类需求（[m5-traceability.md](m5-traceability.md)）。
- [x] 开发/测试环境全量门禁重放通过并绑定当前 SHA：`make verify-strict`、`python3 scripts/check_docs.py`、`python3 scripts/contract_check.py --strict`、`helm lint deploy/helm/*`、`bash scripts/release/test-migrations.sh`（17/35）、前端单测与 Playwright states/axe、控制面 `mvn verify`（361 tests）、数据面 `go test -race`、算法 pytest（23 tests/85.41%）。
- [x] M1/M2（R1）功能与安全符合性复核：身份与密钥代码路径（本地标准 OIDC/ADR-0006、break-glass、API Key、KMS/Vault 适配代码路径）、双链审计与篡改检测、L3 脱敏、处置幂等/回读/补偿/审批/急停、多租户与 RLS 隔离、备份恢复脚本与本地恢复演练；无回归，目标环境项移交 M6。
- [x] M3（R2）开发态证据复核：M3-01～M3-12 验收项、契约（26 OpenAPI/3 Proto/2 Event）、迁移（当前控制面 17 / 数据面 35，重放 17/35）、权限/脱敏/审计/门户回归与性能/混沌证据逐项复核；历史冻结证据仅作对照并绑定当前基线。
- [x] M4（R3）功能符合性验收：M4-01 容量模型与合成负载基线、M4-02 行为基线与模型治理、M4-03 合规标准库、M4-04 SLO/错误预算代码路径、M4-05 门户定制/实时推送/国际化、M4-06 成本模型、M4-09 接入协议增强逐项对照 FR/NFR 验收（#307/#319 分类跟踪；#306、#317、#318 已关闭）。
- [x] 缺口与偏差清零：#306/#307/#319 已建单并分类（开发态 P1 缺口、M6 目标环境、外部设备依赖、正式豁免 ADR-0006/0011/0012）；#306（门户业务明细中英双语与 FR-POR-03/ADR-0012 SSE 等价性复核）、#317（§5.12 门户态势总览/模型治理页面）与 #318（本地 K3s staging 重部署与四类 smoke 复验）已关闭；无未关闭的开发态 P0 功能缺口，无未处理高危漏洞。
- [x] M5 验收报告归档：绑定代码 SHA、环境边界、命令矩阵、逐项结论、残余风险与 M6 移交输入清单（[m5-acceptance.md](m5-acceptance.md)）；M5 开发态跟踪关闭，M6 保持 planned 且受外部输入约束。

## 3. 工作包

| 编号 | 关联 Issue | 工作包 | 目标/输出 | 状态 |
|---|---|---|---|---|
| M5-00 | #309 | 入口冻结与里程碑激活 | 冻结 M5 工作包/owner/验收命令/环境与缺口规则，确认 M4 dev-done 入口，创建 Issue #309～#316 | 完成 |
| M5-01 | #311 | FR/NFR 全量追溯矩阵重建 | [m5-traceability.md](m5-traceability.md)（81 条需求逐条证据与结论，无悬空需求） | 完成 |
| M5-02 | #313 | 开发/测试环境全量门禁重放 | 当前 SHA 命令矩阵（契约/迁移 17/35/Helm/前端/控制面/数据面/算法/主链 E2E CI） | 完成 |
| M5-03 | #315 | M1/M2（R1）符合性复核 | 身份/审计/脱敏/处置/RLS/恢复复核记录与无回归结论 | 完成 |
| M5-04 | #310 | M3（R2）开发态证据复核 | M3-01～M3-12 与当前迁移/契约/测试重放复核记录 | 完成 |
| M5-05 | #312 | M4（R3）功能符合性验收 | M4 相关 FR/NFR 逐项结论与缺口分类（#307/#319；#306、#317、#318 已关闭） | 完成 |
| M5-06 | #314 | 缺口整改与残余风险清单 | 缺口 Issue #307/#319 分类、ADR/移交与残余风险清单（#306、#317、#318 已关闭） | 完成 |
| M5-07 | #316 | M5 验收报告与 M6 移交 | [m5-acceptance.md](m5-acceptance.md)、roadmap/README/milestone-5 状态同步与 M6 输入清单 | 完成 |

**工作包约束**

- 所有工作包均不得引入目标环境/外部资源依赖；需要目标环境的验证项只在缺口清单中标记「移交 M6」，不在 M5 中执行或计为完成。
- 验收证据必须绑定当前代码基线 SHA 与干净工作区状态；历史冻结证据只作为对照基线，不作为本次通过的唯一依据。
- 验收过程中发现的设计与实现冲突按 AGENTS.md §6 停止并请求人类决策，不得自行猜测或静默降低标准。

## 4. FR/NFR 全量复核范围（M1–M4）

| 需求域 | 设计章节 | 主要覆盖里程碑 | 复核要点 | 复核入口 |
|---|---|---|---|---|
| FR-ING-01~07 | §5.1、§4.2 | M1、M2、M3、M4-09 | 原生协议（Syslog/SNMP/DHCP/DNS/RADIUS/TACACS+/NetFlow/IPFIX/sFlow）、插件 SPI、兼容适配器、Pull/Push/Hybrid、限流背压、任务管理、旁路采集 | [system-design.md](design/system-design.md) §15、dev-verification-records.md §4.43–§4.54、M5-02 |
| FR-NRM-01~04 | §5.2 | M1、M3 | 字段映射/单位/时区/枚举归一、可配置 L3 脱敏、质量分、死信与重放 | dev-verification-records.md §4.37/§4.39/§4.41、M5-04 |
| FR-IDN-01~05 | §5.3、§7.2 | M1、M3 | `device_id` 生成优先级与 HMAC、身份融合/冲突队列、被动指纹与指纹库、在线状态/绑定历史/IP 池、合并拆分 | dev-verification-records.md §4.21/§4.22/§4.23、M5-04 |
| FR-DET-01~05 | §5.4、§5.5 | M1、M3 | 规则 DSL/函数库/版本校验/样例回归/审批/灰度/回滚、合规结果与风险累计、成本排序与超时保护 | dev-verification-records.md §4.28/§4.29/§4.30、M5-04 |
| FR-POL-01~06 | §5.6、§7.2 | M1、M3 | 策略与规则解耦、作用域/优先级/生效窗口、四类名单匹配、批量导入导出、自动拉黑与动态解封、缓存失效 | dev-verification-records.md §4.4、M5-04 |
| FR-ENF-01~07 | §5.7、§9.1–§9.3、§6.5 | M1、M2、M3 | 统一动作模型、适配器矩阵边界、幂等/重试/DLQ/熔断/尝试链、回读补偿、审批/双人复核/生效窗口/到期、准入联动、配置快照 | dev-verification-records.md §4.9/§4.20/§4.24/§4.25、M5-03/§M5-04 |
| FR-ALT-01~04 | §5.8、§11.4 | M1、M3 | 告警状态机、升级策略与通知渠道、聚合/抑制/静默/维护窗口、平台运维告警 | dev-verification-records.md §4.13/§4.30–§4.36、M5-04 |
| FR-AUD-01~04 | §5.9、§8.6 | M1、M3 | 操作/数据审计、查询过滤、冷热分层/WORM/留存/防篡改校验 | dev-verification-records.md §4.7、M5-04 |
| FR-RPT-01~02 | §5.12、§7.3 | M3 | 报表维度/口径一致性/权限分页时区脱敏、订阅与重试 | dev-verification-records.md §4.8、M5-04 |
| FR-AI-01~04 | §5.10、§9.3 | M4-02 | 行为基线分组、训练推理分离、模型注册/版本/签名/指标、灰度/回滚/漂移、异常只告警不自动阻断 | [milestone-4-issues.md](milestone-4-issues.md)、M5-05 |
| FR-GOV-01~07 | §5.11、§8.2–§8.7 | M1、M2、M3、M4-03 | 租户/区域/设备组隔离、RBAC 与 scope、OIDC/AD/本地/API Key 认证、节点治理、版本化与灰度下发、合规标准库、联邦查询下推 | dev-verification-records.md §4.5/§4.10/§4.11/§4.12/§4.14/§4.15、M5-03/§M5-04 |
| FR-OBS-01~02 | §5.13、§11.1–§11.3 | M1、M4-04 | 指标/结构化日志/全链路追踪、SLO 看板/错误预算/SLO 告警 | dev-verification-records.md §4.38、M5-05 |
| FR-POR-01~03 | §5.12 | M1、M3、M4-05 | 门户页面矩阵、品牌/主题/文案可配置、实时推送与断线重连、权限/脱敏/无障碍回归 | dev-verification-records.md §4.6、M5-04/§M5-05 |
| NFR-PERF-01~05 | §10、§10.3 | M1、M3、M4-01（目标环境归 M6） | 检测/处置/API 时延、吞吐、容量模型与合成负载基线；目标环境硬指标移交 M6 | [perf-baseline.md](perf-baseline.md)、[perf-m3-baseline.md](perf-m3-baseline.md)、M5-02/§M5-05 |
| NFR-AVL-01~03、NFR-REL-01~02 | §9、§10 | M1、M2、M3、M4-04（目标演练归 M6） | 可用性 SLO 设计、区域自治实现、指令幂等与消息不丢失、恢复演练脚本 | runbook §3.7、M5-03/§M5-04 |
| NFR-SEC-01~03、NFR-CMP-01 | §8 | M1、M2、M3（真实现场归 M6） | 全链路加密配置与代码路径、漏洞修复流程、审计留存策略、数据不出域与 RLS/L3 脱敏 | M5-02/§M5-03 |
| NFR-MNT-01~03、NFR-EXT-01、NFR-PRT-01 | §4.8、§11、§12.4 | M1、M2、M3 | 恢复时间设计、覆盖率、可回滚、插件扩展边界、K8s/K3s 兼容部署清单 | M5-02/§M5-03 |
| NFR-I18N-01、NFR-COST-01 | §1.6、§5.12、§10.1、§12.2 | M4-05、M4-06（目标成本归 M6） | UTC 存储/本地展示/中英双语；成本模型与核算口径 | M5-05 |

## 5. 不做范围与入口条件

**M5 明确不做**：目标生产环境部署与外部资源现场接入（企业 IdP/AD、外部 KMS/Vault、APM/告警通道、对象存储 WORM 桶、现网 NAC/RADIUS/DHCP/802.1X、目标主机/集群）、真实 3 区域网络、10,000 终端 24 小时稳态、72 小时断网现场演练、真实主备切换、目标硬件 10 万终端/50,000 EPS 容量、目标环境 SLO/成本指标、正式发布门禁与 Trivy/SBOM/签名审批、正式等保测评与外部渗透；以上归 M6 或按 D8 触发条件处理。

**M5 入口条件**：

- M3 开发态已收口并归档 [m3-acceptance.md](m3-acceptance.md)；
- M4 开发态功能完成并收口（或经人类确认进入 M5 时剩余 M4 项已完成/明确移交）；
- 开发/测试环境（本地 Compose、单节点 K3s staging、临时 PostgreSQL 16、协议模拟器与测试替身）可用，工具链满足 `make verify-strict`；
- M5 详细工作包、owner、验收命令与缺口处理规则已冻结；
- 无未关闭的高危安全或数据主权问题。

## 6. 验收记录与复盘

- **验收基线**：代码基线 `main@8596d5d`（M4 开发态收口合并后）；验收日期 2026-12-25；开发/测试环境（本地 Compose、本地单节点 K3s staging 基线、临时 PostgreSQL 16、协议模拟器与测试替身）；报告 [m5-acceptance.md](m5-acceptance.md)、追溯矩阵 [m5-traceability.md](m5-traceability.md)。
- **逐条结论**：系统设计 V1.4 §3.2 全部 60 条 FR 与 §3.3 全部 21 条 NFR 逐条追溯：76 条符合（含 ADR-0006/0011/0012 正式记录与目标环境 M6 边界说明及 #306 双语/SSE 复核、#318 复验），5 条部分符合并有缺口/移交 Issue；无悬空需求、无未关闭开发态 P0 功能缺陷、无未处理高危漏洞。
- **门禁证据**：`make verify-strict` PASS（契约 strict 26 OpenAPI/3 Proto/2 Event、前端 142 tests/24 files、控制面 361 tests/JaCoCo ≥70%、数据面 `go vet/test -race/build`、算法 23 tests/85.41%）；`python3 scripts/check_docs.py` PASS；`python3 scripts/contract_check.py --strict` PASS；`helm lint deploy/helm/*` PASS；`bash scripts/release/test-migrations.sh` PASS（17/35）；前端 Playwright states/axe 85 passed 与真实主链 `e2e-mainline` CI 全绿（PR #303/#308）；M4 观测/成本/容量/灾备脚本测试 PASS；M4-01 探测 FAIL 保留原始输出并移交 #307；#318 本地 K3s staging 重部署与四类 smoke PASS（`main@6e3ca36`，[staging-k3s.md](staging-k3s.md) §12，`DEPLOY_RC=0`）。
- **缺口/残余风险**：#307（容量模型瓶颈与本地探测未达标，M6-05）、#319（FR-ENF-02 真实多厂商设备适配矩阵，外部设备依赖 M6）；#306（门户业务明细中英双语与 FR-POR-03/ADR-0012 SSE 等价性复核）、#317（§5.12 态势总览/模型治理页面）与 #318（M3/M4 变更后本地 K3s staging 重部署）已于 2026-12-25 完成并关闭；目标环境/外部资源项统一移交 M6（M6-01 输入冻结前保持 planned 阻塞）。
- **复盘结论**：M5 开发/测试环境符合性验收收口（dev-done），不构成生产验收通过或单区域试点 Go/No-Go；后续持续维护追溯矩阵并在 M6 输入就绪后由人类确认进入 M6 active。
