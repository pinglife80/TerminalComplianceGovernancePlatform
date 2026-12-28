# 里程碑 3 Issue 清单（多区域运营与合规）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M3-001 |
| 版本 | V3.9 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M3：多区域与自治、名单高级能力、审计归档、报表、准入联动（对应系统设计 R2），并补齐 M2 收口后识别的 R1/M3 门户运营页面缺口（M3-11、M3-12） |
| 当前状态 | **dev-done**（2026-12-25 开发态收口；2026-12-23 启动，开发态先行：M3-01～M3-10、M3-12 按系统设计/规范/契约在开发与本地/专用测试环境推进，外部 3 区域环境、对象存储/WORM、现网 NAC、1 万终端负载等不再阻塞功能开发；安全、数据主权、性能、HA 与现场集成等生产级要求不降低，统一纳入 M6 生产级验收，不宣称生产验收通过；开发态验收报告见 [m3-acceptance.md](m3-acceptance.md)；M3-11 已完成） |
| 当前事实基线 | M2 代码验证基线 `main@a94ea85`（可执行代码等价正式 Release v0.6.1 `main@6ec88e3`），验收证据见 [m2-acceptance.md](m2-acceptance.md)；M1 已冻结（代码验证基线 `main@1787fb2`，边界见 [final-acceptance.md](final-acceptance.md)、[staging-k3s.md](staging-k3s.md)）；M3 已于 2026-12-25 开发态收口（`dev-done`，代码基线 `main@2f324b0`，历史状态保留；2026-12-26 规划需求复审确认原 M3 遗留项已在 M4/M5 开发态补齐或归 M6 外部验收，G2-15 V11 清理归内部持续轨道计划，M3-06 live NAC/M3-07 WORM/M3-04 多 KEK 等目标环境验证归 M6） |
| 目标 | 3 区域 / 1 万终端规模下，区域可断网自治 72 小时并完成对账，审计可归档追溯，关键能力具备准入联动与运营报表；同步补齐动作审批、告警生命周期、OIDC 登录/会话及 M3 治理运营页面，使门户与已验收的 M2 后端能力一致 |
| 依赖决策 | D1–D8 已关闭（见 [决策清单](decision-list.md)）；D4 新增设备档位按支持矩阵另行验收，D5 决定 WORM 归档口径，D7 联邦下推在 M3 落地，D8 按触发条件复核 |
| 参考基线 | [roadmap.md](roadmap.md)；系统设计 V1.4 §3.5、§5.12、§6.5、§7.5、§8.6、§10.3、§14.1；[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) §3.6；playbook V2.0 |
| 来源说明 | 本清单承接原 V0.3《里程碑 2 Issue 清单（多区域与合规运营）》中的 R2 内容；M2 已重新基线化为 R1 产品化与单区域试点，旧编号映射见 §9；M3-11/M3-12 为 M2 收口后前端缺口 Issue 提案（2026-12-23） |
| 修订记录 | 2026-12-23 V1.0 建立 M3 规划稿；2026-12-23 V1.1 同步 M2 验收通过并归档（`main@a94ea85`，[m2-acceptance.md](m2-acceptance.md)），M3 保持 planned 待入口条件满足后进入 active；2026-12-23 V1.2 新增 M3-11/M3-12 门户运营页面缺口 Issue 提案，并同步支持矩阵与路线图；2026-12-23 V1.3 M3 进入 active（W0 + M3-11 先行），创建 M3-01～M3-10 Issue 并关联 M3 Milestone，外部阻塞项标 `status:blocked`；2026-12-23 V1.4 M3 开发态再基线：功能与契约在开发/本地测试环境先行，外部环境不再阻塞开发，生产级验收统一纳入 M6 生产级验收，不降低安全/数据主权/性能标准；2026-12-23 V1.5 M3-01～M3-05 开发态实现与本地验证进展补充（本地多区域渲染与路由、自治对账与 72h 确定性演练、灰度/定时、名单高级能力、联邦查询下推），目标环境生产级验收仍保持待完成；2026-12-24 V1.6 M3-12 开发态进展补充：规则治理页接入灰度/定时/生效窗口/PAUSED，新增名单管理、区域态势/联邦聚合、区域自治对账页面与控制面名单/自治 BFF 及 OpenAPI 契约，Compose 开发态启用 `LISTS_ENABLED/AUTONOMY_ENABLED`；报表/订阅与用户权限管理页面仍待 M3-08 与后端 API/IdP 豁免结论；2026-12-24 V1.7 M3-07 审计归档开发态进展补充：数据面归档/校验/WORM 替身/每日根哈希锚定/有界失败缓冲与告警、控制面锚点连续性校验与归档 BFF/审计导出，迁移 V13/V4 同步 Helm，Compose 开发态启用 `AUDIT_ARCHIVE_ENABLED`；目标对象存储/WORM 桶与到期删除审批仍纳入 M6 生产级验收；2026-12-24 V1.8 M3-08 报表与订阅开发态进展补充：数据面只读 RLS 聚合报表与 V14 规则维度处置归属，控制面报表 BFF、区域对比聚合快照、导出水印签名、订阅定时投递/失败重试/审计告警与迁移 V5，前端 `/reports` 页面及 Playwright/axe 回归；C4/容量、生产投递渠道与误报闭环仍待 M6 生产级验收；2026-12-24 V1.9 M3-06 准入联动开发态进展补充：数据面 `internal/admission` 协议替身（802.1X/MAB/Portal 事件、RFC 5176 RADIUS CoA/Disconnect、DHCPv4 强制/FORCERENEW）、隔离 VLAN 与恢复路径回读、编排审批/生效窗口/幂等/补偿与审计告警，控制面准入 BFF 与 OpenAPI 契约、Compose/本地 Helm 配置；现网 RADIUS/DHCP/802.1X 对接与目标环境验证仍纳入 M6 生产级验收；2026-12-24 V2.0 M3-09 开发态进展补充：10,000 终端稳态+3 倍突发合成负载脚本与阶段统计/门槛分析、四类混沌故障注入脚本（区域断网、Kafka、PostgreSQL 重启恢复、WORM 故障）与实测证据，完整 24h/目标环境验收纳入 M6 生产级验收；2026-12-24 V2.1 补齐 M3-09 最终实测（10,000 终端稳态+3 倍突发 13,000/13,000 零丢失、四类混沌含控制面数据库恢复断言全部 PASS、Syslog UDP 突发队列整改）与 M3-10 开发态验收预检报告（[m3-acceptance.md](m3-acceptance.md)）；正式验收硬指标与目标环境专项仍待执行，M3 保持 active；2026-12-24 V2.2 M3-12 开发态补齐用户与权限管理只读页 `/access` 与控制面 `GET /api/v1/auth/access`（`access:read` 仅 ADMIN，IdP 组映射只读角色矩阵/组映射，不提供用户 CRUD/口令存储）；正式 IdP 组映射豁免评审与目标环境 OIDC 现场联调仍待收口确认；2026-12-24 V2.3 落地 M3-09 复盘可靠性整改：Syslog UDP 队列指标/限频压力告警、控制面归档长超时客户端与数据库连接池 validation-timeout，均补回归测试；2026-12-24 V2.4 可靠性整改后按 `hash_scope=code-paths` 工作区哈希 `10c966de1168420b` 重跑性能基线（run `20261224042337-2441392`）与混沌演练（run `20261224043543-2570013`）均 PASS，性能与混沌证据绑定同一代码工作区快照并同步验收预检报告；2026-12-24 V2.5 补齐 M3-04 名单 PostgreSQL 持久化 Store 与 `V15__lists_persistence_rls.sql` 迁移（`POSTGRES_DSN` 时持久化名单/条目密文/区域封装 DEK/导入回执），新增 `TestPostgresStoreLifecycleAndRLSIsolation` 集成测试与 Compose 重启持久化冒烟；目标 KMS/多 KEK 与真实跨域/审计链现场仍纳入 M6 生产级验收；2026-12-24 V2.6 M3-04 名单变更审计接入区域 `audit_record` 哈希链（`lists.NewPostgresAuditLog`，复用 `regionaudit.Writer` 与 `/api/v1/audit-records:verify`），新增 `TestPostgresAuditLogPersistsRegionalChain`（明文/篡改/跨租户）与 Compose 审计链冒烟；目标环境 KMS/多 KEK、真实跨域与跨域审计链联合验证仍纳入 M6 生产级验收；2026-12-24 V2.7 M3-04/M3-05 改动后按 `hash_scope=code-paths` 工作区哈希 `bf87f63d4a129872` 重跑 M3-09 性能基线（run `20261224045940-2724204`）与混沌演练（run `20261224051147-2858775`）均 PASS，证据重新绑定当前代码快照；2026-12-24 V2.8 M3-04 补充 `LISTS_REGION_KEY_IDS` 区域 KEK 多映射配置（UUID/keyId 校验 fail-closed、显式映射>默认>regionId 回退、与 `LISTS_REGION_KEY_ID` 互斥），补 `TestParseRegionKeyIDs`/`TestServiceRegionKeyMappingAndFallback`/`TestLoadListsRegionKeyIDs`；目标环境 Vault/KMS 密钥域现场仍纳入 M6 生产级验收；改动后按 `hash_scope=code-paths` 新哈希 `293cd3c4fb875f8a` 重跑 M3-09 性能基线（run `20261224051613-2893777`）与混沌演练（run `20261224053116-3049157`）均 PASS；在 [m3-acceptance.md](m3-acceptance.md) §4.1 建立 #254 收尾检查清单与 M4 启动前冻结输入（逐项待外部资源勾选）；2026-12-24 V3.0 M3-07 到期删除审批与删除证明（V16、WORM 删除证明、热链检查点续验、`audit:archive:delete` BFF）、M3-08 独立误报标记闭环 UC-05（V17、复核/样例/改进项、名单误命中动态解封、区域审计链 `false_positive.marked`、控制面 `false_positive:read/write` BFF、`false-positives.yaml`、报表误报率独立标记口径、前端 `/compliance-results` 标记与闭环列表）开发态实现与本地验证完成；目标 WORM 桶/审批流/通知渠道/外部样例库与生产联调仍纳入 M6 生产级验收；2026-12-24 V3.1 M3-07/M3-08 改动后按 `hash_scope=code-paths` 新哈希 `a296cb8e3071cbbf` 重跑 M3-09：性能基线 run `20261224103704-309791` PASS（检测 P95 5598.94ms/P99 8379.349ms、处置 P95 392.144ms、突发后排空 9645ms、Syslog 丢弃 0）、四类混沌 run `20261224104906-447170` PASS，并同步 perf-m3-baseline.md/runbook §3.6.1/m3-acceptance.md/README；2026-12-24 V3.2 补齐 M3-06 准入状态持久化（数据面 `V18__admission_state.sql` + `admission.PostgresStateStore` 按租户/区域 RLS 恢复会话/事件幂等/DHCP 模拟租约与阻断/预快照，`TestAdmissionStatePersistsAcrossRestart`、PG 集成 `TestPostgresStateStorePersistsAndIsolates`、Compose 重启会话与 eventId 幂等冒烟通过，`test-migrations.sh` 5/18）与 M3-07 门户 `/audit` 归档/校验/删除证明/立即归档/到期删除审批/审计导出面板（权限、审批编号与用途、幂等/CSRF、单测与 Playwright states/axe 72 passed）；全量门禁（`make verify-strict`、`check_docs`、`contract_check --strict`、`helm lint`、`test-migrations.sh`、PG 集成）通过；改动后按 `hash_scope=code-paths` 新哈希 `e8ebc00133094d8c` 重跑 M3-09：性能 run `20261224111447-600884` PASS（检测 P95 5730.38ms/P99 8289.18ms、处置 P95 363.98ms、突发后排空 9046ms、Syslog 丢弃 0）、四类混沌 run `20261224112753-748514` PASS，同步文档与证据；生产级联调纳入 M6 生产级验收；2026-12-24 V3.3 补齐 M3-02 自治运行态持久化（`FileStateStore` 恢复离线计数/告警标记/最近报告/冲突队列含已确认项、`NewFileOfflineBuffer` 持久化离线缓冲、`TestAutonomyRuntimeStatePersistsAcrossRestart`/`TestFileOfflineBufferPersistsAcrossRestart`）与差异 CSV 导出全链路（数据面 `GET /api/v1/autonomy/diff` + 控制面 `GET /api/v1/regions/{regionId}/autonomy/diff` + `/autonomy`「导出差异 CSV」+ `autonomy.diff.export` 审计 + OpenAPI/单测/集成/Playwright），并补齐 `/audit` 区域根哈希锚点连续性面板（`audit:region-anchors`）；全量门禁（`make verify-strict`：前端 94 tests、控制面 300 tests、数据面/算法、契约 strict；`check_docs`；`test-migrations` 5/18；Playwright states 72 passed）通过；改动后按 `hash_scope=code-paths` 新哈希 `b9533b78450af972` 重跑 M3-09：性能 run `20261224114626-859015` PASS（检测 P95 5182.7ms/P99 7381.238ms、处置 P95 363.436ms、突发后排空 7955ms、Syslog 丢弃 0）、四类混沌 run `20261224120006-1009998` PASS，同步 perf-m3-baseline.md/runbook §3.6.1/§4.3/§4.7/m3-acceptance.md/README；生产级验证纳入 M6 生产级验收；2026-12-24 V3.4 完成 PR #260/#263 合并后证据再基线：在干净 `main@5705f9a07e8c7504614f34f332c3e1f213134e23` 复跑全量门禁（`make verify-strict` PASS）与 M3-09 性能/混沌——性能 run `20261224143211-1745389` PASS（检测 P95 5487.63ms/P99 8347.256ms、处置 P95 395.02ms、突发后排空 9367ms、Syslog 丢弃 0）、四类混沌 run `20261224144438-1881397` PASS，均绑定 `worktree_dirty=0`；同步 m3-acceptance.md/perf-m3-baseline.md/runbook §3.6.1/README/roadmap；新增 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)（T1～T10 目标环境执行步骤、证据目录模板、owner/窗口登记与实现缺口提示），目标环境生产验证纳入 M6 生产级验收；2026-12-25 V3.5 将生产级/目标环境相关验收表述统一改为“M6 生产级验收”，M3 验收限定为开发态功能与本地验证证据，并补充 M4-09 可选接入增强排期指向；2026-12-25 V3.6 完成 M3 开发态收口（dev-done）：整理开发态验证与 M3-09 性能/混沌证据，开发态关闭 M3-01～M3-12 对应 Issue #250～#254，复盘改进项建 Issue #269/#270/#271；生产级/目标环境验收继续统一纳入 M6 生产级验收；2026-12-25 V3.7 同步 M3 收口性能回归修复（PR #278 `ip:hostname` 匹配与 V33/V34、PR #280 快照审计去重/V35 Outbox 部分索引/终态核对降频、PR #282 findDevice 索引拆分与终态审计即时化）及干净 `main@2f324b0` 最终基线复测：10,000 终端稳态+3 倍突发 PASS（13,000/13,000、检测 P95 633.307ms/P99 743.765ms、突发 P95 736.554ms/P99 805.988ms、处置 P95 404.815ms、终态审计 10,000、Outbox 突发后排空 969ms）与四类混沌 PASS（run `20261225150835-2073982`），迁移计数 13/35 |
| 版本说明 | V3.9（2026-12-26 规划需求复审同步：补充历史状态注记与 M6/内部整改落点，保留历史验收记录） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V3.9 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 里程碑验收标准

> 2026-12-25 V3.8 里程碑体系重构：M3 推后的生产级/目标环境验收统一由新增的 [M6 生产级指标与目标环境验收](milestone-6-issues.md) 承接；开发测试环境 M1–M4 全量系统设计符合性验收由新增的 [M5 开发测试环境系统设计符合性验收](milestone-5-issues.md) 承担；M3 保持 `dev-done`，不重开 M3 验收口径。

> 本清单原为 M3 规划，已于 2026-12-25 完成开发态收口（`dev-done`，代码基线 `main@2f324b0cc294c7e08d63d3c11354d2426f833a37`）；开发态功能、契约、本地/专用测试环境证据与逐项验收记录见 [m3-acceptance.md](m3-acceptance.md)，M3-01～M3-12 验收标准中的生产级/目标环境条款统一纳入 M6 生产级验收，不作为 M3 开发态未完成项。以下原立项验收 checkbox 保留未勾选形态仅作历史需求文本：M3-11/M3-12 页面、准入 live 模式、审计归档/删除证明、报表/订阅/误报闭环等开发态项已由 `m3-acceptance.md` 与各节进展记录验证满足；真实 3 区域/24h/72h/WORM 桶/现网 NAC/目标 KMS 等外部项归 M6；人员 CRUD 按 ADR-0011/ADR-0014 收敛为不在平台内提供；

- [x] 多区域部署与容量：开发态完成多区域渲染、路由、隔离与回滚本地验证（M3-01），本地 1 万终端短时容量基线满足 §10.3（M3-09）；真实 3 区域部署与 24 小时稳态纳入 M6 生产级验收，不在 M3 验收范围。
  - 证据：本地多区域渲染/隔离/回滚输出、短时性能基线与边界说明。
- [x] 区域自治：本地确定性 72 小时断网演练与对账/升级告警验证通过（M3-02，NFR-AVL-02、§E.2）；真实断网 ≥72 小时现场演练纳入 M6 生产级验收，不在 M3 验收范围。
  - 证据：本地确定性演练与对账/告警测试输出。
- [x] 全量/增量/灰度/定时下发与自动暂停可用，灰度比例可配置（M3-03，FR-GOV-05、§5.5）。
- [x] 名单高级能力可用：10 万条目布隆过滤、批量导入、自动拉黑/解封、跨域信封加密与生效窗口（M3-04，FR-POL-03~06）。
- [x] 联邦查询支持下推，仅返回聚合结果、明细不出域，越权与跨租户仍被拒绝并审计（M3-05，FR-GOV-07、D7）。
- [x] 准入联动开发态打通 802.1X/MAB/Portal、RADIUS CoA 与 DHCP 强制协议替身及 live 外部目标模式（M3-06，FR-ENF-06、§6.5）；现网设备联调纳入 M6 生产级验收。
- [x] 审计归档开发态完成冷热分层、WORM 替身与根哈希锚定验证（M3-07，FR-AUD-04、§5.9、§7.5、§8.6）；真实对象存储/WORM 与留存/脱敏/跨境验证纳入 M6 生产级验收。
- [x] 运营报表与订阅可用，可按租户/区域/规则维度出具，口径与审计一致（M3-08，FR-RPT-01/02）。
- [x] 性能与混沌：本地短时 1 万终端稳态 + 3 倍突发与故障注入/混沌演练通过（M3-09）；24 小时稳定性与目标硬件容量纳入 M6 生产级验收，不在 M3 验收范围。
- [x] 功能 P0 清零；无未处理高危漏洞；开发态审计与文档齐备；完成 M3 开发态验收报告与复盘（M3-10）；生产级验收与正式发布门禁纳入 M6 生产级验收。
- [x] R1/M3 门户运营页面缺口补齐：动作审批、告警生命周期、OIDC 登录/会话页面完成（M3-11）；策略/灰度、名单、联邦聚合、报表与用户权限管理页面随对应后端能力交付并完成权限/脱敏/无障碍回归（M3-12，FR-POR-01）。

**M3 不做**：行为基线与模型灰度、合规标准库、SLO 与错误预算完整化、10 万终端与 50,000 EPS 压测、门户品牌定制、实时推送与国际化、成本优化——均属 R3/M4（系统设计 §3.5、§14.1）。正式等保测评与外部渗透不在计划内，仅在 D8 触发条件满足时启动。

## 2. 依赖关系与波次

| 波次 | Issue | 说明 |
|---|---|---|
| W0 环境与验收准备 | 外部资源计划（不阻塞开发） | 3 区域集群、对象存储、现网 NAC、1 万终端负载与脱敏口径用于本地/测试替身方案与 M6 生产级验收；M2 生产底座已验收 |
| W1 多区域与自治 | M3-01、M3-02 | 功能与契约在本地/专用测试集群或预发布环境先行实现与验证（中心 + 3 区域命名空间/多集群模拟），真实目标环境复验纳入 M6 生产级验收 |
| W2 治理与准入 | M3-03、M3-04、M3-05、M3-06 | 可与 W1 并行开展接口、数据模型与单区域/模拟器实现，多区域集成验收依赖 W1；准入联动使用协议模拟器/NAC 测试替身先行 |
| W3 审计与报表 | M3-07、M3-08 | 实现冷热分层、WORM 抽象、报表与订阅口径，使用本地 S3(Object Lock)/文件系统替身与投递替身；目标对象存储验收纳入 M6 生产级验收 |
| W4 演练与收口 | M3-09、M3-10、M3-11、M3-12 | M3-09 建设合成负载与故障注入脚本/短时本地基线；24h/72h/完整现场演练纳入 M6 生产级验收；M3-10 汇总 M3 开发态功能验收与复盘；M3-11 已完成；M3-12 随 W2/W3 后端 API 分步接入 |

## 3. Issue 列表

> **开发态收口说明（2026-12-25）**：以下各 Issue 的生产级/目标环境条款统一纳入 M6 生产级验收（见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) 与 [m3-acceptance.md](m3-acceptance.md) §4）；M3-01～M3-12 开发态实现与本地验证证据已记录于验收报告，Issue #250～#254 按开发态收口关闭，生产级专项由 M6 生产级验收执行包继续跟踪。

### M3-01 多区域部署与中心-区域形态

| 项 | 内容 |
|---|---|
| 关联 Issue | [#245](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/245)（开发态先行：本地/专用测试集群模拟中心+3 区域；真实 3 区域环境复验纳入 M6 生产级验收） |
| 标签 | `type:feature` `area:deploy` `p:0` `risk:high` |
| 依赖 | M2 验收通过；3 区域集群与网络访问方式 |
| 对应规范 | 系统设计 §11、§14.1；数据库规范；ADR-0005、ADR-0007 |
| 不做范围 | 不做跨区域明细查询（见 M3-05）；不重复验证 M2 已完成的单区域功能与代码路径；目标生产环境单区域基线纳入 M6 生产级验收 |

**验收标准**

- [ ] 3 个区域可独立部署，中心控制面按 20 区域/200 万终端估算容量并验证多区域路由、鉴权与数据隔离。
- [ ] 部署清单、配置差异与回滚步骤入库，重复部署幂等；不可变镜像、迁移隔离、NetworkPolicy 与跨域仅放行控制/事件通道的证据完整。
- [ ] 中心与区域容量、存储、连接池与网络带宽余量满足 §10.3；不将单区域结果外推为多区域已验收。
- [ ] 开发阶段使用本地/专用测试集群（中心 + 3 区域命名空间/多集群）完成部署、路由、隔离与回滚验证；真实 3 区域网络与目标环境专项验收纳入 M6 生产级验收，不阻塞实现。

> **开发态进展（2026-12-23）**：本地多区域渲染/隔离/回滚基线已落地（`deploy/helm/tcgp/values/m3-local-*.yaml`、`scripts/release/m3-local-multi-region.sh`、`scripts/release/test_m3_multi_region.py`，runbook §3.2.1）；控制面 `DataPlaneClient` 已支持 `REGION_DATA_PLANE_ROUTES` 多区域路由与默认回退（`application.yml` + `DataPlaneClientTest`）。真实 3 区域网络、20 区域/200 万终端容量与目标环境专项验收仍未完成。

### M3-02 区域自治与对账

| 项 | 内容 |
|---|---|
| 关联 Issue | [#246](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/246) |
| 标签 | `type:feature` `area:data` `p:0` `risk:high` |
| 依赖 | M3-01 |
| 对应规范 | 系统设计 §5、§E.2；NFR-AVL-02 |
| 不做范围 | 不做多活写冲突合并的自动裁决 |

**验收标准**

- [ ] 中心不可达时按最后已知配置与缓存继续检测、处置与本地缓冲，恢复后 5 分钟内完成版本对账。
- [ ] 连续 3 次对账失败触发升级告警，差异可导出；冲突项按人工确认流程处理，不重复处置。
- [ ] 断网 72 小时演练通过并留记录；区域审计链、Outbox 与本地数据在断网和恢复期间不丢失、不越域。

> **开发态进展（2026-12-23，2026-12-24 补齐运行态持久化与差异导出）**：数据面 `internal/autonomy` 已实现 5 分钟周期对账调度、缓存快照、离线事件缓冲/幂等补传、连续 3 次失败仅一次升级告警、冲突人工确认、差异 CSV 导出与内部 HTTP 端点（`AUTONOMY_ENABLED` 接线、区域审计哈希链适配），runbook §4.3；`go test -race -count=1 -v ./internal/autonomy/...` 含本地确定性 72 小时断网演练与 5 分钟内恢复对账（`TestOfflineAutonomyDrill72Hours`）。2026-12-24 补齐：新增 `FileStateStore`（`AUTONOMY_SNAPSHOT_DIR` 下 `*.state.json`，0600 原子写）持久化离线计数、`offlineSince`、告警标记、最近报告与冲突队列（含已确认项），数据面重启后连续失败计数与告警只触发一次、冲突不重复入队、人工确认幂等保持（`TestAutonomyRuntimeStatePersistsAcrossRestart`）；新增 `NewFileOfflineBuffer` 持久化离线事件缓冲（`offline-buffer.json`，0600；`TestFileOfflineBufferPersistsAcrossRestart`），`main.go` 已接线；差异导出全链路补齐：数据面 `GET /api/v1/autonomy/diff` 返回 `text/csv` 附件并写 `autonomy.diff.export` 审计（`TestAutonomyHandlerExportsDiffCSV`），控制面 `GET /api/v1/regions/{regionId}/autonomy/diff`（`rule:read`，跨区域 403/DENY，写 `autonomy.diff.export` 审计）、`contracts/openapi/autonomy.yaml`、前端 `/autonomy`「导出差异 CSV」按钮与单测/Playwright 覆盖。目标环境真实 72 小时演练、Outbox/审计跨域完整性与 3 区域联合验收纳入 M6 生产级验收。

### M3-03 灰度与定时下发

| 项 | 内容 |
|---|---|
| 关联 Issue | [#247](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/247) |
| 标签 | `type:feature` `area:control` `p:0` |
| 依赖 | M3-01、M3-02 |
| 对应规范 | FR-GOV-05；系统设计 §5.5 |
| 不做范围 | 不实现跨区域灰度编排 UI 的高级策略 |

**验收标准**

- [ ] 全量/增量/灰度/定时下发可用，灰度比例与生效窗口可配置。
- [ ] 灰度失败自动暂停并告警，幂等、回滚与跨区域版本对账有测试覆盖。
- [ ] 下发操作与变更字段完整审计，权限与审批约束不因灰度绕过。

> **开发态进展（2026-12-23）**：`RolloutMode`（FULL/INCREMENTAL/CANARY/SCHEDULED）、`canaryPercent`、生效窗口、`PAUSED` 状态、灰度/增量 ACK FAILED 自动暂停与 `rule.release.paused` 审计已落地；V3 迁移、`contracts/openapi/rules.yaml`、前端状态映射同步；`RuleReleaseRolloutTest` 等覆盖四模式、校验、审批/幂等/回滚不绕过、持久化与自动暂停。跨区域真实灰度编排与外部告警通道纳入 M6 生产级验收。

### M3-04 名单高级能力

| 项 | 内容 |
|---|---|
| 关联 Issue | [#248](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/248) |
| 标签 | `type:feature` `area:control` `area:security` `p:0` `risk:high` |
| 依赖 | M3-02 |
| 对应规范 | FR-POL-03~06；系统设计 §5.6、§5.9 |
| 不做范围 | 不接入外部威胁情报付费源；不将名单明文跨域传输 |

**验收标准**

- [ ] 10 万条目布隆过滤与批量导入（CSV/Excel/JSON，CREATE/UPDATE/SKIP）可用，导入可审计并有错误回执。
- [ ] 自动拉黑/解封按生效窗口执行，跨域使用信封加密；非目标区域无法解封，DEK 轮换后历史数据可读。
- [ ] 名单变更审计可查且哈希链校验通过；区域作用域、临时放行到期回收与缓存失效联动通过验证。

> **开发态进展（2026-12-23）**：数据面 `internal/lists` 已实现四类匹配、默认 10 万条目布隆过滤、CSV/TSV/JSON/XLSX 批量导入与 `CREATE/UPDATE/SKIP` 逐行错误回执、生效窗口/到期回收、自动拉黑/动态解封、按名单版本 DEK + 目标区域 KEK 封装的跨域信封加密与 DEK 轮换历史可读、哈希链审计与内部 HTTP 端点；V12 迁移（含 RLS，已同步 Helm）与 `contracts/openapi/lists.yaml` 入库。2026-12-24 补齐 PostgreSQL 持久化：`lists.PostgresStore` 覆盖全部 Store 方法（事务内设置 `tcgp.tenant_id`/`tcgp.region_id`，条目仅落库 `value_cipher`/`value_hmac`，区域封装 DEK 与导入回执 JSON 持久化，冲突映射 `ErrConflict`）；新增 `V15__lists_persistence_rls.sql` 并同步 Helm 与 `test-migrations.sh`（5/15）：`list`/`list_import_report` 读取按租户隔离、写入要求归属区域与会话区域一致，`list_entry`/`list_version_key` 保持严格区域隔离；`main.go` 在配置 `POSTGRES_DSN` 时自动启用 PostgreSQL Store（无 DSN 时保留进程内 Store），本地 Compose 名单数据面重启后保留。新增 `TestPostgresStoreLifecycleAndRLSIsolation`（`TEST_POSTGRES_DSN`，非超级用户 `NOBYPASSRLS` + FORCE RLS）覆盖持久化重载、跨区域目标匹配、DEK 轮换、导入回执、到期回收、冲突/跨租户隔离与 RLS 42501 反例；本地 Compose 完成创建→重启→读取持久化冒烟。2026-12-24 进一步接入区域审计哈希链：`lists.NewPostgresAuditLog` 在 `POSTGRES_DSN` 时启用，名单变更经 `regionaudit.Writer` 追加到 `audit_record`（链域 `region:<regionId>`，详情仅计数/ID/状态与脱敏原因，不含 L3 明文），`List` 按租户/区域与 `list.%` 动作查询、`Verify` 用 `regionaudit.Hash` 重算校验序号/前序哈希/内容，兼容 `/api/v1/audit-records:verify`；新增 `TestPostgresAuditLogPersistsRegionalChain` 覆盖 5 类动作落链、无明文、校验通过、跨租户不可见与篡改检测，并在本地 Compose 冒烟验证名单操作写入 `audit_record` 且校验 `valid=true`（length=10）。2026-12-24 补充区域 KEK 多映射配置：新增 `LISTS_REGION_KEY_IDS`（`regionId=keyId;...`，`lists.ParseRegionKeyIDs` 校验 UUID/keyId 字符与长度、重复与非法配置 fail-closed；`lists.RegionKeyResolver` 按显式映射 > `LISTS_REGION_KEY_ID` 默认 > `regionId` 回退解析，且与 `LISTS_REGION_KEY_ID` 互斥；`TestParseRegionKeyIDs`、`TestServiceRegionKeyMappingAndFallback`、`TestLoadListsRegionKeyIDs` 覆盖映射优先级/回退/跨区域匹配）。本地 Compose 控制面 BFF 真实链路冒烟（带 `Idempotency-Key` 经 `18080` 创建名单、批量/导入含重复行错误回执、查询）验证写入 PostgreSQL 且区域审计链校验 `valid=true`（length=13）。2026-12-24 系统设计功能补齐：新增名单导出 `GET /api/v1/lists/{listId}/export`（数据面 handler/service + 控制面 BFF + `lists.yaml` 契约 + 前端 `/lists`「导出 CSV（脱敏）」按钮；仅返回脱敏占位 `***` 与 HMAC 索引、按 `state` 过滤、最多 10000 条并返回 `X-TCGP-Export-Rows/Total/Truncated/Limit` 头；数据面写 `list.entries.export` 审计、控制面写 `list.export` 审计并设置 `Cache-Control: no-store` 与附件头；单测覆盖 CSV 转义/无明文/截断/状态过滤与前端下载交互）。未完成项：目标环境 Vault/KMS 密钥域接入与真实多 KEK 轮换现场、真实跨域信封传输与目标环境跨域审计链联合验证纳入 M6 生产级验收，不降低门槛。

### M3-05 联邦查询下推

| 项 | 内容 |
|---|---|
| 关联 Issue | [#249](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/249) |
| 标签 | `type:feature` `area:data` `p:0` `risk:high` |
| 依赖 | M3-01、M3-02 |
| 对应规范 | FR-GOV-07；D7；系统设计 §6、§7 |
| 不做范围 | 不返回跨区域明细，不改变 M1 的隔离边界，不将联邦查询结果落中心库 |

**验收标准**

- [ ] 中心发起查询时仅返回聚合结果，明细不出域；查询下推在区域执行并按权限脱敏。
- [ ] 越权与跨租户查询仍返回 403 并记录审计；中心仅保存区域聚合指标与脱敏 HMAC 标识的约束不回退。
- [ ] 提供联邦查询超时、部分失败与权限拒绝的可验证行为及测试。

> **开发态进展（2026-12-23）**：数据面 `internal/federation` 下推聚合（只读事务 + RLS、无明细字段、403/422/503/504）与 `POST /api/v1/federation/query` 路由、控制面 `POST /api/v1/regions/{regionId}/query`（权限校验、审计、超时/失败映射）、`contracts/openapi/federation.yaml` 已落地；`go test -race ./internal/federation/...` 与控制面测试通过，PostgreSQL RLS 聚合集成测试需 `TEST_POSTGRES_DSN` 时运行（未提供自动跳过），dev-verification-records.md §4.5。目标环境 RLS 账号隔离与多区域容量验收纳入 M6 生产级验收。

### M3-06 准入联动

| 项 | 内容 |
|---|---|
| 关联 Issue | [#250](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/250)（开发态先行：协议模拟器/NAC 测试替身；现网对接验收纳入 M6 生产级验收） |
| 标签 | `type:feature` `area:control` `p:0` `risk:high` |
| 依赖 | M2 验收通过；现网 RADIUS/DHCP/802.1X 对接环境 |
| 对应规范 | FR-ENF-06；系统设计 §6.5 |
| 不做范围 | 不建设身份源，不替代现网 NAC；不将实验环境结果外推为全现网覆盖 |

**验收标准**

- [ ] 802.1X/MAB/Portal 与 RADIUS CoA、DHCP 强制完成集成验证，隔离 VLAN 与恢复路径可回读。
- [ ] 准入失败与补偿路径有测试与告警，审计记录完整；高风险动作仍受审批、生效窗口与幂等约束。
- [ ] 对接地址、账号、变更窗口与回滚方式通过 Secret/运行手册管理，不写入代码或仓库。

> **开发态进展（2026-12-24）**：数据面新增 `internal/admission`：802.1X/MAB/Portal 准入事件（同 eventId 幂等、失败 REJECTED 并阻断 DHCP）、RFC 5176 RADIUS CoA/Disconnect UDP 协议编解码与 Request/Response Authenticator 校验、RFC 2131 DHCPv4 与 RFC 3203 FORCERENEW 强制（阻断 NAK/解阻断 ACK 与租约回读）、隔离 VLAN（授权 100/隔离 999）与恢复路径回读；通过 `enforcement.Adapter` 接入既有处置编排，`QUARANTINE/VLAN_MOVE` 走 CoA VLAN + DHCP 续约、`BLOCK/PORT_ISOLATE` 走 CoA Disconnect + DHCP 阻断，高风险动作仍受审批、双人复核、生效窗口与幂等约束，回读不一致触发编排补偿，部分失败/补偿失败/恢复失败写入 `admission.compensation`/`admission.enforce`/`admission.rollback`/`admission.restore` 审计并触发 `ADMISSION_AUTH_FAILED`、`ADMISSION_DHCP_FAILED`、`ADMISSION_ENFORCE_FAILED`、`ADMISSION_COMPENSATION_FAILED`、`ADMISSION_RESTORE_FAILED` 告警（不含 L3 明文/密钥）。控制面新增 `AdmissionController` 与 `DataPlaneClient` 准入方法（`GET /api/v1/admission/status`、`GET /api/v1/admission/sessions/{deviceIdHash}`、`POST /api/v1/admission/sessions/{deviceIdHash}:restore`、`POST /api/v1/admission/events`，沿用 `enforcement:read/execute` 与租户/区域范围校验）及 `contracts/openapi/admission.yaml`。配置 `ADMISSION_ENABLED/MODE/AUTHORIZED_VLAN/QUARANTINE_VLAN/NAS_ID/RADIUS_SECRET[_FILE]`，RADIUS 共享密钥仅通过 env/Secret 注入；Compose 与 `m3-local-region-data-plane.yaml` 已启用仅开发态协议替身配置。2026-12-24 补齐准入状态持久化：新增 `V18__admission_state.sql`（`admission_state(tenant_id, region_id, state jsonb)` 按租户/区域 RLS 隔离，仅保存会话/事件幂等结果/DHCP 模拟租约与阻断/预快照/处置映射等元数据，不保存 RADIUS 密钥与客户端临时 UDP 地址），数据面 `admission.PostgresStateStore`（事务内设置 `tcgp.tenant_id`/`tcgp.region_id`）在服务启动时恢复状态、状态变更后 best-effort 落库，重启后会话、隔离 VLAN、DHCP 阻断/恢复与 `eventId` 幂等结果保持；`TestAdmissionStatePersistsAcrossRestart`（MemoryStateStore）与 `TestPostgresStateStorePersistsAndIsolates`（`TEST_POSTGRES_DSN`，非超级用户 `NOBYPASSRLS` + FORCE RLS，含跨租户不可见与无上下文查询被 RLS 拒绝）通过；`test-migrations.sh` 更新为 5/18；本地 Compose 完成「上报事件→重启数据面→回读会话仍 AUTHORIZED/VLAN 100→重放 eventId 返回 `replayed=true`」冒烟。未完成项：真实现网 RADIUS/DHCP/802.1X/NAC 地址与账号对接、认证源建设、变更窗口现场演练与目标环境回读/回滚验证纳入 M6 生产级验收，不宣称生产准入已打通。验证见 dev-verification-records.md §4.9（`go test ./internal/admission/...`、控制面准入/契约测试、`contract_check --strict`、PG 集成测试、Compose 重启持久化冒烟）。（2026-12-24）

### M3-07 审计归档

| 项 | 内容 |
|---|---|
| 关联 Issue | [#251](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/251)（开发态先行：本地 S3 Object Lock/文件系统替身；目标对象存储/WORM 验收纳入 M6 生产级验收） |
| 标签 | `type:feature` `area:data` `area:security` `p:0` `risk:high` |
| 依赖 | M3-02、对象存储 |
| 对应规范 | FR-AUD-04；NFR-SEC-03；系统设计 §5.9、§7.5、§8.6；D5 |
| 不做范围 | 不做第三方司法取证服务集成；不把热数据 180 天与 WORM 3 年合并为单一口径 |

**验收标准**

- [ ] 审计在线热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）分层可用，归档可校验。
- [ ] 每日根哈希锚定与中心校验、区域链独立连续、序号与轮换边界通过验证；归档失败与对象存储不可用有界缓冲和告警。
- [ ] 留存、脱敏与跨境验证通过；审计查询、导出与解密权限受控，导出行为本身被审计并带水印/签名/审批。

> **开发态进展（2026-12-24）**：数据面新增 `internal/auditarchive`：按热保留期（默认 180 天）导出连续序号审计记录为带水印 `CSV_GZ` 归档对象，写入只追加只读、同校验和幂等的文件系统 WORM 替身与 `.manifest.json` 清单，回写 `audit_archive_index`（含校验和、保留 1/3 年与 `delete_after`）；每日校验热链并写入 WORM 根哈希锚点与 `audit_archive_anchor`，上报控制面 `POST /api/v1/audit:region-anchors`；归档/锚定/上报失败进入持久化有界 `pending.json` 缓冲（默认 100，超限告警 `AUDIT_ARCHIVE_BUFFER_FULL`）并写入 `AUDIT_ARCHIVE_FAILED`/`AUDIT_ANCHOR_REPORT_FAILED` 告警，下一次任务幂等重试；`/api/v1/audit-archives:verify` 校验热链、归档对象校验和/水印/记录哈希链与锚点连续性/热链匹配。控制面新增 `region_audit_anchor` 摘要索引、跨日连续性与回退/分叉校验（冲突 409、`audit.anchor.report` DENY 与 `AUDIT_ANCHOR_CONFLICT` 告警）、归档 BFF 代理（`audit:archives`、`audit:archives:run`、`audit:archives:verify`）与审计导出 `POST /api/v1/audit:export`（`audit:export`，要求 `approvalId`/`purpose`，返回水印、HMAC-SHA256 签名与链域根哈希，并写入 `audit.export` 审计；缺失签名密钥返回 503）。迁移 `data-plane/V13__audit_archive.sql`、`control-plane/V4__region_audit_anchor.sql` 已同步 Helm Chart 与 `test-migrations.sh`；Compose 开发态启用 `AUDIT_ARCHIVE_ENABLED`（文件系统 WORM 替身、5m 开发周期）。本轮补齐（2026-12-24）：到期删除审批与删除证明已按本地替身链路实现——新增数据面 `V16__audit_archive_deletion.sql`（`audit_archive_index.deleted_at/deletion_proof_id` 与 `audit_archive_deletion_proof` 索引，RLS 按租户/区域）、`internal/auditarchive/deletion.go` 与 `deletion_repository.go`（清理 `delete_after<=now` 归档对象与已归档超热保留期的链首连续前缀热记录，事务内复核热删除计数/检查点哈希，写不可变 WORM 删除证明对象 `audit-deletion-proof` 含归档哈希清单/热删除检查点/锚点快照；无到期内容返回 `executed=false`；热链从删除检查点续验；归档校验校验删除证明对象与索引一致、已删除归档由证明覆盖、锚点哈希可回退删除证明锚点快照）；数据面端点 `POST /api/v1/audit-archives:delete` 与 `GET /api/v1/audit-deletion-proofs`；控制面新增权限 `audit:archive:delete`（仅 ADMIN）与 `POST /api/v1/audit:archives:delete`（`approvalId`/`purpose` 必填，写 `audit.archive.delete` 审计）、`GET /api/v1/audit:deletion-proofs`，扩展 `contracts/openapi/audit.yaml`；单测（`TestDeleteExpiredApprovalProofAndVerification`、`TestDeletionHandlerValidationAndRole`）、PG 集成测试（V16、热删除检查点续验、归档删除证明）与控制面集成测试通过；`test-migrations.sh` 更新为 5/18（含 V18 准入状态持久化）。2026-12-24 补齐门户审计归档与导出面板：前端 `/audit` 新增聚合归档校验状态、归档清单、删除证明列表（`audit:read`）、立即归档（`audit:archive`，仅 ADMIN）、到期删除审批表单（`audit:archive:delete`，仅 ADMIN，必填审批编号与用途）与审计导出表单（`audit:export`，沿用当前筛选条件，必填审批编号与用途，展示水印、HMAC-SHA256 签名、控制面/区域链域根哈希与导出记录预览）；并接入区域根哈希锚点连续性面板（`GET /api/v1/audit:region-anchors`，展示锚点连续/异常状态、最新锚点日、链长度、根哈希与锚点列表）；补齐权限目录、前端单测、Playwright 夹具与 states/axe 回归（72 passed）。未完成项：目标对象存储/WORM 桶（S3 Object Lock 等）接入、真实审批流系统对接、跨境/留存策略现场验证与真实多区域锚点演练纳入 M6 生产级验收。验证见 dev-verification-records.md §4.7（`go test ./internal/auditarchive/...`、`TEST_POSTGRES_DSN` 集成测试、控制面锚点/导出/删除测试、`test-migrations.sh`、`contract_check --strict`、前端 lint/typecheck/test/build 与 Playwright states/axe）。（2026-12-24）

### M3-08 报表与订阅

| 项 | 内容 |
|---|---|
| 关联 Issue | [#252](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/252) |
| 标签 | `type:feature` `area:control` `p:1` |
| 依赖 | M3-04、M3-07 |
| 对应规范 | FR-RPT-01/02；系统设计 §5.7 |
| 不做范围 | 不做自定义 BI 建模与对外数据开放 |

**验收标准**

- [ ] 按租户/区域/规则维度的合规率、覆盖率、处置率、误报率与区域对比报表可用，订阅可定时投递。
- [ ] 报表数据与审计口径一致，含权限、分页、时区与脱敏验证；订阅失败可重试并留审计。
- [ ] 不返回跨区域明细，不绕过多租户/区域 scope 授权。

> **开发态进展（2026-12-24）**：数据面新增 `internal/reporting` 只读聚合包与 `GET /api/v1/reports/compliance`（RLS 只读事务聚合 `device/compliance_result/action/alert`，按 `(rule_id, rule_version)` 输出规则维度，支持 RFC3339 窗口 ≤366 天、IANA 时区与 `ruleId` 过滤；`metricDefinitions` 声明合规率/覆盖率/处置率/误报率口径；本轮已将误报率改为 UC-05 独立误报标记口径「被标记为误报的 FAIL 数 / FAIL 总数」，不再以处置回滚代理）；迁移 `data-plane/V14__action_rule_id.sql` 为 `action` 增加可空 `rule_id` 并回填（不进事件契约），使规则维度处置/误报口径可用。控制面新增权限 `report:read/write/export`、`ReportService`、`ReportSubscriptionService`、`ReportSubscriptionWorker`、`ReportDeliveryService`（LOG 摘要/WEBHOOK 聚合 JSON）、`ReportController` 与 `contracts/openapi/reports.yaml`：合规报表分页、同租户区域对比聚合快照（非 ADMIN 仅当前区域、ADMIN 同租户快照、无跨租户/明细）、带 `approvalId`/`purpose`/水印/HMAC-SHA256 的导出、订阅 CRUD、手动投递、运行记录分页；订阅到期调度与失败指数退避重试（默认 3 次/30s 起、上限 300s），耗尽后写 `report.subscription.failed` 审计并触发 `REPORT_SUBSCRIPTION_FAILED`（HIGH）告警，生命周期与投递结果均写审计。迁移 `control-plane/V5__report_subscription.sql` 新增 `report_snapshot/report_subscription/report_subscription_run`，已同步 Helm Chart 与 `test-migrations.sh`（当时 5/14；V15 名单持久化迁移后为 5/15）；Compose control-plane 注入仅开发用 `TCGP_REPORT_EXPORT_SIGNING_KEY`，demo profile 使用内存仓储并启用订阅 Worker。前端新增 `/reports` 运营报表与订阅页面（指标卡/口径、规则分页、区域对比、导出、订阅表单/启停/立即投递/运行记录，权限与 403/422/503/504 提示），`pnpm lint/typecheck/test/build`、Playwright states/axe 覆盖。本轮补齐（2026-12-24）：独立误报标记闭环（UC-05）已实现——新增 `data-plane/migrations/V17__false_positive.sql`（`compliance_result` 独立误报字段 + `false_positive_review`/`rule_sample`/`improvement_item` 三表，RLS 按租户/区域隔离）、数据面 `internal/falsepositive`（`POST /api/v1/false-positives` 仅允许标记 `FAIL` 结果，同一事务写复核记录、`expectedVerdict=PASS` 脱敏样例与 `OPEN` 改进项，重复标记幂等；提供 `listId`/`entryId` 时联动名单动态解封并记录原因，解封失败中止标记；区域审计链写 `false_positive.marked`；查询端点 `GET /api/v1/false-positives`、`/false-positive-samples`、`/improvement-items`）；控制面新增权限 `false_positive:read`（四角色）/`false_positive:write`（OPERATOR/ADMIN）与 `FalsePositiveController` BFF（`POST/GET /api/v1/false-positives`、`GET /api/v1/false-positive-samples`、`GET /api/v1/improvement-items`，写 `false_positive.marked` 控制面审计），检测结果响应增加独立误报标记字段与首个 `falsePositive` 过滤参数；报表误报率口径改为「被独立标记为误报的 FAIL 数 / FAIL 结果总数」，规则维度同步（`metricDefinitions` 已更新）；契约新增 `contracts/openapi/false-positives.yaml` 并扩展 `compliance-results.yaml`；前端 `/compliance-results` 展示误报标记、标记误报弹窗（分类/原因/可选名单解封）及复核记录/样例库/改进项列表，补齐单测、Playwright 夹具与权限目录；数据面单测/PG 集成（V17/RLS/审计链）、报表 PG 集成、控制面集成与前端测试通过，`test-migrations.sh` 更新为 5/18。未完成项：目标环境通知渠道（邮件/IM/Webhook 签名回调）、大数据量与长周期离线预聚合/容量验证、生产签名密钥轮换、外部样例库/工单系统对接与跨区域对比现场演练纳入 M6 生产级验收。验证见 dev-verification-records.md §4.8（`go test ./internal/falsepositive/... ./internal/reporting/...`、PG 集成测试、控制面误报/报表/订阅/投递/契约测试、`test-migrations.sh`、`contract_check --strict`、Compose 冒烟）。（2026-12-24）

### M3-09 性能与混沌演练

| 项 | 内容 |
|---|---|
| 关联 Issue | [#253](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/253)（开发态先行：合成负载与故障注入脚本/短时本地基线；24h/72h 完整演练在 M6 生产级验收窗口执行） |
| 标签 | `type:test` `area:quality` `p:1` |
| 依赖 | M3-01 ~ M3-03 |
| 对应规范 | 系统设计 §10.3、§12；TC-CHAOS-02；NFR-PERF-01/02/03/04、NFR-AVL-02 |
| 不做范围 | 不执行 R3/M4 的 10 万终端与 50,000 EPS 压测 |

**验收标准**

- [ ] 1 万终端稳态、3 倍突发与 24 小时稳定性测试达到 §10.3 门槛：时延达标、错误率 <0.1%、无消息丢失、积压可在 10 分钟内消化。
- [ ] 故障注入覆盖区域断网、Kafka 不可用、数据库切换与对象存储故障，结论与恢复证据入库。
- [ ] 性能、混沌结果绑定当前 SHA 与环境边界；未达标项整改或正式豁免，不静默降低门槛。

> **开发态进展（2026-12-24）**：新增 `tests/e2e/m3_load.py`（10,000 终端稳态 + 3 倍突发 + 可选长稳周期，Syslog/HTTP Pull 双入口，复用既有身份派生、不含真实终端信息）、`scripts/release/perf-m3-baseline.sh` 与 `tests/e2e/docker-compose.m3-perf.yml`，扩展 `perf_analyze.py` 支持 expected-events/expected-actions、阶段时延（steady/burst）、突发后 Outbox 排空与 M3 成功率/失败率门槛（100% 成功、失败率≤0.1%）；按当前 SHA 输出环境、逐事件 CSV、阶段统计与报告到 `.artifacts/perf-m3/`。新增 `scripts/release/chaos-m3-drill.sh` 与 `tests/e2e/docker-compose.chaos.yml`，在真实控制面持久库+主链堆栈上完成四类故障注入并断言：区域断网（自治 `OFFLINE`→恢复在线、无事件/结果丢失、补审批全部生效、双链校验）、Kafka 不可用（Outbox 积压→恢复排空、全部生效、双链校验）、PostgreSQL 停止/连接恢复（容器不退、控制面降级、恢复后数据完整且新事件处理成功、双链校验；开发态替代主备切换）、本地 WORM 目录故障（归档/锚定失败写入 `pending.json` 缓冲并触发 `AUDIT_ARCHIVE_FAILED`，恢复后重试成功、缓冲清空、归档与双链校验）；文档见 `tests/chaos/README.md` 与 runbook §3.6.1。2026-12-24 本地实测（含 M3-02 自治运行态/离线缓冲持久化与差异 CSV 导出、M3-07 门户审计锚点面板改动，按 `hash_scope=code-paths` 绑定同一代码工作区快照 `b9533b78450af972`）：合成负载默认参数（10,000 终端、稳态 600s/16.667 EPS、3 倍突发 60s/50 EPS）PASS——事件/结果 13000/13000（Syslog 6500 + HTTP Pull 6500）零丢失、唯一处置动作/生效 10000/10000、终态审计 10000、审计总数 30000，检测 P95 5182.7ms/P99 7381.238ms（突发 P95 7372.757ms/P99 7737.817ms）、处置回读 P95 363.436ms、成功率 1.0000、端到端失败率 0、死信/告警 0、Syslog 队列丢弃 0（峰值 168/4096）、Outbox 最终 0 且突发后排空 7955ms（基线 `main@e18107839d6cb92a86f0185c13f094ff28d1d08e`，代码工作区 `worktree_dirty=1 worktree_hash=b9533b78450af972`，run `20261224114626-859015`，详见 [perf-m3-baseline.md](perf-m3-baseline.md)）；过程中未降低门槛地修正突发双入口分布、M3 覆盖层 TTL/有效窗口，并整改 Syslog UDP 同步处理在 50 EPS 持续突发下内核接收队列溢出（4 MiB 读取缓冲 + 4096 有界队列解耦 + `TestUDPServerQueuesBurstWhileHandlerBlocked` 回归）、补充 Syslog 队列指标/限频压力告警与控制面归档长超时/Hikari validation-timeout。四类混沌场景同快照复测 PASS（run `20261224120006-1009998`，代码工作区 `worktree_hash=b9533b78450af972`，摘要 `chaos-summary-20261224120006-1009998.json`；PostgreSQL 场景含控制面数据库读写恢复断言，每次运行重建 WORM/缓冲目录）。未完成项：目标环境 24h/72h 长稳、真实主备数据库自动切换、K8s 网络隔离、对象存储真实桶与 50,000 EPS/目标硬件容量验证仍纳入 M6 生产级验收窗口，不降低门槛、不宣称生产完成；M3-10 开发态预检见 [m3-acceptance.md](m3-acceptance.md)。（2026-12-24）2026-12-24 代码合入后在干净 `main@5705f9a` 重新执行默认短基线（run `20261224143211-1745389`：事件/结果 13000/13000、检测 P95 5487.63ms/P99 8347.256ms、突发 P95 8293.738ms/P99 8786.052ms、处置 P95 395.02ms、成功率 1.0000、突发后排空 9367ms、Syslog 丢弃 0）与四类混沌（run `20261224144438-1881397`）均 PASS；执行包见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)。
> **收口性能回归修复与最终基线（2026-12-25，main@2f324b0）**：M3 功能补齐后 10,000 终端基线先后暴露 `ip:hostname` 主键重复建档/身份冲突、V32 索引未覆盖快照审计去重与 Outbox 未发布历史扫描、终态未审计核对高频全量扫描、以及 `findDevice` 在 10k 设备下退化为全表扫描等问题；已按 PR #278（`a2f4131`，V33/V34 迁移与热路径往返合并）、PR #280（`073f361`，快照审计 resource 谓词、V35 Outbox 部分索引、终态核对 10s）、PR #282（`2f324b0`，`findDevice` 按主键拆分索引等值查询、合并别名仅未命中查询、工作循环即时写终态审计）修复且未降低门槛。干净 `main@2f324b0` 最终复测：性能 run `20261225145535-1933749` PASS（10,000 终端稳态 600s + 3 倍突发 60s：事件/结果 13,000/13,000、唯一处置动作/生效 10,000/10,000、终态审计 10,000、审计总数 40,000；检测 P95 633.307ms/P99 743.765ms，突发 P95 736.554ms/P99 805.988ms；处置 P95 404.815ms；Outbox 突发后排空 969ms；Syslog 丢弃 0 峰值 5/4096；Postgres CPU 峰值 107.74%）；混沌 run `20261225150835-2073982` PASS（区域断网、Kafka 不可用、PostgreSQL 重启恢复、本地 WORM 故障），均绑定 `worktree_dirty=0 worktree_hash=e3b0c44298fc1c14`；迁移 `test-migrations.sh` 13/35。

### M3-10 验收与复盘

| 项 | 内容 |
|---|---|
| 关联 Issue | [#254](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/254) |
| 标签 | `type:docs` `p:0` |
| 依赖 | M3-01 ~ M3-09、M3-11、M3-12 |
| 对应规范 | playbook 验收条款；系统设计 §14.1；[roadmap.md](roadmap.md) §6 |
| 不做范围 | 不发布未经验证的版本；不把 M3 结果外推为 M4 智能化与规模化完成 |

**验收标准**

- [x] 汇总 M3 开发态功能与本地测试环境证据（当前 SHA、可重复命令与输出），开发态验收标准逐项记录；生产级/目标环境验收不纳入 M3 验收，统一纳入 M6 生产级验收。
- [x] 确认未把 M4 能力或未实现边界计入 M3 完成范围。
- [x] 复盘输出 1–3 条改进项并建 Issue；更新 [roadmap.md](roadmap.md)、本清单与 README 状态，完成 M4 详细规划冻结的输入。

> **开发态验收收口（2026-12-25，main@2f324b0）**：已输出 [m3-acceptance.md](m3-acceptance.md)，逐项汇总 M3-01～M3-12 开发态证据、当前基线命令矩阵（`make verify-strict`、契约/文档/Helm/迁移、M3-09 性能与混沌复测）、目标环境专项待执行清单、3 条复盘改进建议与 M4 详细规划冻结输入。生产级/目标环境验收（真实 3 区域部署、1 万终端 24 小时稳态、72 小时断网现场演练、真实主备切换/对象存储 WORM、现网 NAC 与目标硬件容量）不纳入 M3 验收，统一纳入 M6 生产级验收；M3 开发态功能与本地测试环境验证已完成，开发态验收已收口；改进 Issue #269/#270/#271 已建，Issue #254 随本收口关闭；M6 统一验收签署与生产级复盘后续按计划执行。（2026-12-25）

### M3-11 R1 门户运营页面补齐（审批、告警、OIDC 登录/会话）

| 项 | 内容 |
|---|---|
| 关联 Issue | [#242](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/242) |
| 标签 | `type:feature` `area:frontend` `area:control` `p:1` `risk:high` |
| 依赖 | M2-02（OIDC/会话后端）、M2-04（审批与告警 API）、M2-03（告警通知/规则）；不依赖 M3 多区域后端，可与 M3 早期工作包并行 |
| 对应规范 | 系统设计 FR-POR-01、FR-GOV-03、FR-ENF-05、FR-ALT-01/02、§5.12；接口、数据安全、前端与测试规范；[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) §3.2/§3.4/§3.5/§3.6 |
| 不做范围 | 不做门户品牌/主题/实时推送/国际化（M4-05）；不重写后端审批/告警/OIDC 引擎；不新增用户/权限管理后端 API（归 M3-12 后端前置）；不降低租户/区域隔离、L3 默认脱敏、审计与权限约束 |

**验收标准（开发态已于 2026-12-24 满足，见下方进展；生产/目标环境条款归 M6）**

- [x] 处置页补齐全流程交互：待审批动作列表/详情、审批通过/拒绝、双人复核与单人替代（变更单号必填）、生效窗口/逾期状态展示、幂等重放与 403/409/422 错误处理；审批操作写审计并在页面可见。
- [x] 新增告警中心页面：告警列表/详情/生命周期操作（ACK/ESCALATE/RESOLVE/CLOSE）、非法迁移 409 处理、通知状态与失败告警展示；页面状态与审计口径一致。
- [x] 接入 OIDC 登录/登出/会话与刷新（`/api/v1/auth/login|callback|session|refresh|logout`）：生产按服务端会话取租户/区域/角色并忽略伪造身份头，写请求带 CSRF；未启用/401/503 与登录失败提示符合五态规范；本地 dev 可保留测试身份选择器但生产构建/部署不得误启用。
- [x] 角色矩阵、L3 脱敏、租户/区域隔离与 axe 无障碍回归通过；单测、Playwright 旅程覆盖加载/空/无权限/错误/部分失败状态；更新 README、runbook 与支持矩阵口径。

### M3-12 门户治理与运营页面（随 M3 后端能力分步补齐）

| 项 | 内容 |
|---|---|
| 关联 Issue | [#243](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/243) |
| 标签 | `type:feature` `area:frontend` `area:control` `p:1` |
| 依赖 | M3-03（灰度/定时）、M3-04（名单高级）、M3-05（联邦聚合）、M3-08（报表/订阅）；用户/权限管理页面需先补控制面用户与权限管理 API（若 M3 不提供该后端，则拆出独立 Issue 或经评审采用 IdP 组映射替代方案并记录豁免） |
| 对应规范 | 系统设计 FR-POR-01、§5.12、FR-GOV-05/07、FR-POL-03~06、FR-RPT-01/02；接口、数据安全、前端与测试规范 |
| 不做范围 | 不展示跨区域明细；不做自定义 BI 建模（M3-08 不做）；不做门户品牌/主题/实时推送/国际化（M4-05）；行为基线/模型页面归 M4 规划，不在本 Issue 内承诺 |

**验收标准（开发态已于 2026-12-24 满足，见下方进展；生产/目标环境条款归 M6）**

- [x] 策略/灰度/定时页面接入 M3-03 API，展示灰度比例、生效窗口、失败暂停/回滚与审计，保持审批与权限约束。
- [x] 名单高级能力页面接入 M3-04 API，支持批量导入错误回执、生效窗口、自动拉黑/解封与作用域展示，不跨域传输明文。
- [x] 区域态势/联邦查询页面仅展示聚合结果与权限内指标，明细不出域；越权 403、审计与跨租户隔离回归通过。
- [x] 报表/订阅页面接入 M3-08 API，按租户/区域/规则维度展示，时区、分页与脱敏口径与审计一致。
- [x] 用户/权限管理页面在后端 API 确认后接入（或经评审明确由 IdP 组映射管理并记录豁免）；租户/区域隔离、角色矩阵、L3 脱敏与 axe/Playwright 回归通过。

> **开发态进展（2026-12-24）**：规则治理页 `/rules` 已接入 M3-03 灰度/增量/定时、灰度比例与生效窗口，展示 `PAUSED` 自动暂停提示与 `rule.release.paused` 审计入口；新增名单管理页 `/lists`（仅脱敏占位/HMAC、创建作用域与窗口、CSV/TSV/JSON/XLSX 导入与逐行错误回执、解封、DEK 轮换、到期回收，`list:read/list:write`）；新增区域态势/联邦聚合页 `/federation`（仅聚合结果、无明细字段，403/422/503/504 与审计提示）；新增区域自治对账页 `/autonomy`（状态/差异/冲突人工确认/离线缓冲，`rule:read/rule:write`）。控制面新增名单与自治 BFF 控制器、`DataPlaneClient` 转发、`contracts/openapi/autonomy.yaml` 及跨租户/审计/幂等测试；Compose 开发态启用 `LISTS_ENABLED=true`（配置 `POSTGRES_DSN` 后使用 PostgreSQL Store（V12/V15），单 KEK 演示；见 M3-04 进展）与 `AUTONOMY_ENABLED=true`。新增用户与权限管理只读页 `/access`（IdP 组映射模式：展示当前身份/数据范围、内置权限点角色矩阵、OIDC 组→角色映射与 MFA 约束，不提供用户 CRUD/口令存储，不返回跨租户用户/令牌/L3 明文）；控制面新增 `Permission.ACCESS_READ`（`access:read`，仅 ADMIN）与 `GET /api/v1/auth/access`（`Cache-Control: no-store`、非 ADMIN 403 + DENY 审计），契约 `auth.yaml` 同步。未完成项：用户增删改/组成员由企业 IdP 管理，采用 IdP 组映射替代方案的正式评审豁免记录与后续用户管理 CRUD API（如需要）待 M3 收口/M4 确认；目标环境 OIDC IdP 现场联调待执行；M3-08 报表/订阅页面已通过 M3-08 在 `/reports` 接入（见 dev-verification-records.md §4.8）；M3-07 审计归档与导出已在既有 `/audit` 页面补齐归档清单/校验、区域根哈希锚点连续性、删除证明、立即归档、到期删除审批与带审批编号/用途的审计导出面板（见 dev-verification-records.md §4.7）；区域自治页面 `/autonomy` 已新增差异 CSV 导出（落实 M3-02「差异可导出」）。2026-12-24 系统设计功能补齐策略治理：控制面新增 `policy`/`policy_binding`（V8 迁移同步 Helm，`POLICY_STORE` 默认 postgres、demo/test memory）、`PolicyService`/`PolicyController`（`GET/POST /api/v1/policies`、`GET/PUT /api/v1/policies/{policyId}`、`POST /api/v1/policies/{policyId}/bindings`，`policy:read`/`policy:write`（仅 ADMIN），跨租户/区域 404/403，审计 `policy.create`/`policy.update`/`policy.binding.add`）、契约 `contracts/openapi/policies.yaml` 与 `rules.yaml` 期望状态新增 `policies`；前端新增策略管理页 `/policies`（列表/详情、创建/编辑、启停、区域设备组/生效窗口绑定、只读角色禁用、导航与路由）；`/api/v1/rules:desired-state` 下发当前区域 ACTIVE 策略，数据面 `rulesync` 拉取校验并热替换检测引擎策略（状态持久化支持离线恢复，非法策略保留上一生效版本），检测引擎按设备组/生效窗口/规则/风险匹配并执行优先级与拒绝优先于放行冲突裁决，`ALLOW` 输出动作 `ALLOW` 且处置消费端跳过不生成动作；单测/集成/契约/前端单测与 axe 场景覆盖。验证见 dev-verification-records.md §4.6 与 §4.11（前端 lint/typecheck/test/build、Playwright states/axe 覆盖 M3-12 页面与 OIDC 角色/CSRF/幂等、控制面 Maven、`contract_check --strict`、本地 Compose 冒烟）。（2026-12-24）

## 4. 外部依赖与阻塞

### 4.1 外部环境与目标验收输入（不阻塞开发）

> 2026-12-23 V1.4 再基线：下列外部资源不再作为功能开发阻塞条件；开发阶段使用本地/专用测试环境、协议模拟器与测试替身先行实现，生产级/目标环境验收统一纳入 M6 生产级验收，验收标准不降低。

| 事项 | 类型 | 现状 | 开发态处理方式 | 目标环境验证条件 |
|---|---|---|---|---|
| 3 区域集群与中心-区域网络 | 基础设施 | 待提供 | 本地/专用测试集群以中心 + 3 区域命名空间/多集群模拟 | 3 区域与中心集群、网络连通、配额和变更窗口就绪后复验 |
| 1 万终端压测数据与业务场景 | 业务输入 | 待提供 | 使用合成/脱敏负载脚本与短时本地基线 | 提供合成/脱敏数据来源、规模与验收窗口后执行完整演练 |
| 现网 RADIUS/DHCP/802.1X | 外部环境 | 待提供 | 协议模拟器/NAC 测试替身与契约测试 | 对接窗口、实验环境与回滚方案就绪后现场联调 |
| 对象存储与 WORM 能力 | 采购/存储 | 待提供 | 本地 S3 Object Lock 兼容/文件系统 WORM 抽象与归档校验 | 存储与保留策略确认，访问凭证通过 Secret 提供后复验 |
| 多厂商设备档位 | 实验环境 | 仅单个华为 VRP 档位已验证 | 模拟适配器与已有真机档位回归 | 设备到位并按支持矩阵完成回读/补偿验收 |
| 用户/权限管理后端 API | 内部规划前置 | 已实现只读概览 API `GET /api/v1/auth/access`（`access:read`）与 `/access` 页面（IdP 组映射模式）；用户 CRUD/口令/组成员仍由企业 IdP 管理 | M3-12 已按 IdP 组映射替代方案交付只读角色矩阵/组映射页面与契约；不持久化用户口令 | M6 生产级验收确认 IdP 组映射豁免记录；人员 CRUD 已按 ADR-0011/ADR-0014 收敛为不在平台内提供（受控偏差，不再规划） |

### 4.2 解除阻塞需提供的信息

> 凭证、口令与真实联系人一律通过 Secret 或脱敏方式提供，禁止写入仓库、Issue 或 PR。

| 输入 | 用途 | 备注 |
|---|---|---|
| 3 个区域与中心集群访问方式、命名空间与配额 | M3-01、M3-02 | 含网络连通、专线与存储信息 |
| 1 万终端负载来源、场景与脱敏要求 | M3-09 | 可使用合成数据，需确认容量口径 |
| RADIUS/DHCP/802.1X 地址、实验账号与变更窗口 | M3-06 | 凭证走 Secret，明确网络范围和回滚方式 |
| 对象存储、保留策略、WORM 与日志平台参数 | M3-07、M3-08 | 说明 3 年保留成本与访问权限 |
| 设备/固件清单与实验网段 | M3-06 及设备矩阵 | 凭证走 Secret，必要时单列新档位 Issue |

## 5. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| 3 区域集群、对象存储、现网 NAC、1 万终端负载未就绪 | 目标环境验收与完整演练排期受影响 | 开发态使用本地/专用测试环境与测试替身先行实现；提前准备 §4.2 输入与目标环境复验计划，不阻塞功能 Issue 开发 |
| 区域状态漂移与对账冲突 | 多区域数据不一致、重复处置 | 版本化下发、幂等与对账、冲突人工确认、72 小时断网演练；不回退明细不出域约束 |
| 跨区域明细或明文泄露 | 违反数据主权与合规基线 | 联邦查询仅回聚合、名单信封加密、HMAC 标识、越权反例与审计测试持续进入 CI |
| 72 小时断网与 1 万终端演练成本高 | 验收周期拉长 | 提前准备演练脚本、回滚方案与分段预演；最终验收必须完整演练并留证 |
| WORM 保留 3 年成本或产品能力不足 | 无法达到 NFR-SEC-03 | 提前确认产品 WORM 能力与成本；调整属设计口径变更，须走 ADR/评审，不得静默缩短 |

## 6. 验收记录

**开发态验证记录（2026-12-23，非目标环境验收）**

- `make verify-strict`：PASS（契约 strict、前端 lint/typecheck/test/build、控制面 Maven/JaCoCo、数据面 Go test、算法 pytest 全覆盖）。
- `python3 scripts/check_docs.py`、`helm lint deploy/helm/tcgp`、`python3 scripts/contract_check.py --strict`（11 OpenAPI / 3 Proto / 2 Event）：PASS。
- `python3 -m unittest scripts/release/test_m3_multi_region.py -v`：PASS（中心 + 3 区域渲染、路由配置、命名空间/NetworkPolicy 隔离）。
- `cd data-plane && go test -race -count=1 -v ./internal/autonomy/...`：PASS（含 `TestOfflineAutonomyDrill72Hours` 本地 72 小时断网确定性演练）。
- `cd data-plane && go test -race -count=1 -v ./internal/lists/...`：PASS（含 10 万条目布隆过滤与 XLSX/CSV/JSON 导入错误回执）。
- `cd data-plane && go test -race -count=1 ./internal/federation/...` 与控制面 `FederationControllerIntegrationTest`/`DataPlaneClientTest`/`ControllerOpenApiContractTest`：PASS。
- `cd frontend && pnpm test:e2e:states`：57 passed（含 axe 无障碍、角色矩阵、L3 脱敏与 OIDC 交互）。
- `bash scripts/release/test-migrations.sh`：PASS（控制面 4 份、数据面 13 份迁移空库/重复执行幂等，名单 4 张表与审计归档 2 张表归属数据面隔离，区域锚点表归属控制面）。

> M6 生产级验收承接记录（不计入 M3 验收）：3 区域部署清单、1 万终端 24 小时压测报告、72 小时断网现场演练记录、审计归档校验结果、准入联动与联邦查询目标环境证据、复盘结论；工作包与验收方向见 [milestone-6-issues.md](milestone-6-issues.md)。

## 7. 复盘与改进

> M3 开发态复盘改进项由 M3-10 汇总；生产级/目标环境验收复盘归入 M6 生产级验收，并作为 M5/M6 详细规划冻结的输入。

## 8. 决策落实

- D4：首个华为 VRP 档位已在 M1 前完成单档位验证并关闭；M3 新增设备/固件须按支持矩阵另行验收，不重开 #86。
- D5：WORM 默认 3 年、热数据 180 天与 L3 不出域在 M3-07/名单/联邦查询中落实，不合并留存口径。
- D7：联邦查询下推由 M3-05 承接，仅返回聚合、明细不出域。
- D8：内部自查维持，外部渗透与等保测评仅在触发条件满足时启动。

## 9. 旧 M2 编号映射

| 旧 M2 编号 | 原内容 | 新归属 | 处置说明 |
|---|---|---|---|
| M2-01 | 生产接入与值班约定（#85） | 已关闭历史项 | 约定保留；真实环境与通道验证归 M6（原新 M2-01/M2-03/M2-05） |
| M2-02 | 首个真机档位（#86） | 已关闭历史项 | 单档位结论保留；新设备矩阵归新 M2-04/M3-06 |
| M2-03 | 生产可观测性与外部告警通道 | M2-03（本地/标准组件验证）/ M6（目标环境接入） | 生产前置，不增加新 M3 编号 |
| M2-04 | 多区域部署与中心-区域形态 | M3-01 | 保留范围与验收 |
| M2-05 | 区域自治与对账 | M3-02 | 保留范围与验收 |
| M2-06 | 灰度与定时下发 | M3-03 | 保留范围与验收 |
| M2-07 | 名单高级能力 | M3-04 | 保留范围与验收 |
| M2-08 | 联邦查询下推 | M3-05 | 保留范围与验收 |
| M2-09 | 准入联动 | M3-06 | 保留范围与验收 |
| M2-10 | 审计归档 | M3-07 | 保留范围与验收 |
| M2-11 | 报表与订阅 | M3-08 | 保留范围与验收 |
| M2-12 | 多云发布与镜像签名 | 新 M2-06 | 生产供应链前置，并入供应链与安全就绪 || M2-13 | 性能与混沌演练 | M3-09 | 保留范围与验收 |
| M2-14 | 安全收口与依赖治理 | 新 M2-02、M2-05、M2-06、M6 与持续轨道 | F-06 归高可用/灾备（本地 M2-05、目标环境 M6），F-07 归身份与供应链，依赖治理归持续轨道 |
| M2-15 | M2 验收与复盘 | M3-10 | 保留验收与复盘，目标改为 M3 |

## 10. 2026-12-24 M3 系统设计功能补齐记录（开发态）

> 依据系统设计补齐 M3 尚未落地的功能链路，生产级验证仍统一纳入 M6 生产级验收，不改变 M3 `active` 状态。

- **M3-03/M3-02 规则下发执行链路**：数据面新增 `internal/rulesync`（周期拉取 `GET /api/v1/rules:desired-state`、canonical SHA-256 校验、DSL 编译校验、检测引擎原子热替换、`CANARY/INCREMENTAL` 稳定分桶与生效窗口、`PAUSED/FAILED` 不降级已生效版本、过期回退、`outcome=FAILED/EXPIRED/SUCCESS` ACK 幂等重试、状态与 `actual.json` 持久化离线恢复）；检测引擎 `ReplaceRules/Rules/RuleIDs` 与发布窗口/灰度判断；`RULE_SYNC_*` 配置接入 Compose/Helm；Compose 已发布 `R-DEMO-001` 验证 `DISTRIBUTING→ACTIVE`、`rules:diff inSync=true` 与 `actual.json` 写入。
- **M3-04 名单缓存**：本地有界 LRU（`LISTS_CACHE_SIZE`）按名单版本判新，版本不一致即失效重建；可选 Redis 版本 Hash `tcgp:lists:versions:<tenant>:<region>` + Pub/Sub 失效事件（`LISTS_REDIS_ADDR/PASSWORD[_FILE]/DB`，标准库 RESP 客户端，断线重连、旧事件不误删新版本、只传版本/失效事件不传解封明文）；Compose 数据面接入 Redis 健康依赖。
- **M3-06 准入外部目标模式**：新增 `ADMISSION_MODE=live`：RFC 5176 CoA/Disconnect 直连 `ADMISSION_COA_TARGET`（Response Authenticator/Identifier/ACK/NAK/超时校验），DHCP 强制与真实回读走外部网关 `ADMISSION_DHCP_GATEWAY_URL`（`/api/v1/admission/dhcp/enforce`、`/readback`，`X-TCGP-Timestamp` + `X-TCGP-Signature` HMAC-SHA256，非 loopback 强制 HTTPS，Secret 注入）；`simulator` 模式保持兼容并通过回归。
- **M3-07 S3 Object Lock/WORM 适配器**：新增 `AUDIT_ARCHIVE_STORE=s3` 与 `internal/auditarchive/s3.go`（SigV4 手写签名、`If-None-Match: *` 条件写入、Object Lock mode/retain-until 头、同校验和幂等/不同内容 `ErrObjectExists`、GOVERNANCE/COMPLIANCE 模式、`EnsureBucket` 可选初始化、Secret/环境变量凭证）；fake S3 单测覆盖签名、不可变、保留期与删除语义；本地仍默认文件 WORM 替身。
- **M3-08 报表订阅投递通道**：`ReportDeliveryService` 按系统设计 §6.5 为 `WEBHOOK`/`IM` 增加 `X-TCGP-Timestamp` + `X-TCGP-Signature`（HMAC-SHA256(secret, timestamp + "." + 原始请求体)），`REPORT_SUBSCRIPTION_WEBHOOK_SECRET` 缺失时 fail-closed；新增 `EMAIL` 通道（SMTP `SSL/STARTTLS/NONE`、AUTH LOGIN、多收件人校验、头部注入防御、正文仅聚合指标与规则维度、未配置 `REPORT_SUBSCRIPTION_SMTP_HOST` 时 fail-closed），`IM` 走签名 Webhook 并标记 `channel=IM`；控制面迁移 `V6__report_subscription_channels.sql` 扩展通道约束并同步 Helm/迁移测试（当前 7/18，含 V7 `api_key`），`contracts/openapi/reports.yaml`、前端 `/reports` 通道选项与 API 类型同步；保留默认最多 3 次重试与脱敏错误摘要。
- **告警通知渠道（FR-ALT-02/§5.8）**：数据面告警新增 `EMAIL`（SMTP STARTTLS/AUTH PLAIN，告警摘要邮件）、`SMS`/`IM`（HTTP 网关 JSON + 可选 HMAC 签名）适配器与 `ChainAdapter` 顺序降级，配置 `ALERT_NOTIFY_CHANNELS` 控制渠道顺序，主渠道重试 3 次后失败降级到下一渠道并最终回落日志；新增环境变量 `ALERT_EMAIL_*`、`ALERT_SMS_*`、`ALERT_IM_*`（密钥/口令仅 Secret 注入）。
- **M3-12 用户/权限管理豁免**：新增 [ADR-0011](adr/0011-user-management-idp-exemption.md) 与 [ADR-0014](adr/0014-builtin-roles-idp-mapping.md)，正式记录采用企业 IdP 组映射只读概览（`/access`、`GET /api/v1/auth/access`），不持久化人员口令；平台内人员 CRUD 与自定义角色 CRUD 收敛为不在平台内提供（受控偏差）。
- **策略治理与名单导出（FR-POL-01/02/04、§5.6/§6.2）**：控制面新增 `policy`/`policy_binding`（V8 迁移同步 Helm，`POLICY_STORE`），`PolicyController` 提供策略列表/详情/创建/更新/设备组绑定（`policy:read`/`policy:write` 仅 ADMIN、审计 `policy.create/update/binding.add`、跨租户/区域 404/403），`/api/v1/rules:desired-state` 下发当前区域 ACTIVE 策略，`contracts/openapi/policies.yaml` 与 `rules.yaml` 同步；数据面 `detection` 新增策略编译/匹配/冲突裁决（优先级→拒绝优先于放行→最后修改时间）与 `Engine.ReplacePolicies` 热替换，`rulesync` 拉取/校验/持久化策略并支持离线恢复，`ALLOW` 策略在处置消费端跳过动作生成；前端新增 `/policies` 页面（列表/详情、创建/编辑、启停、绑定、只读禁用）并接入导航与 E2E fixtures/axe；名单新增 `GET /api/v1/lists/{listId}/export` 脱敏 CSV 导出（仅 `***` 与 HMAC、10000 条截断头、`list.entries.export`/`list.export` 审计）及前端下载按钮。
- **机器身份 API Key（FR-GOV-03/§5.11/§6.1/§8.2/§8.4）**：控制面新增 `X-Api-Key` 认证路径（优先于 OIDC/测试头，忽略伪造身份头；密钥绑定租户/区域与角色 scope，跨租户/区域 403 并写 DENY 审计；默认 180 天强制过期；`AUTH_API_KEY_REQUIRE_MTLS=true` 时缺少 servlet 客户端证书 401 fail-closed）、`ApiKeyService`/`ApiKeyController` 与 `GET/POST /api/v1/auth/api-keys`、`POST .../{apiKeyId}:rotate|revoke`（`auth:api_key:manage` 仅 ADMIN，`Cache-Control: no-store`，明文仅创建/轮换响应返回一次，仅存 SHA-256 哈希与前缀，轮换原子吊销旧密钥、重复吊销幂等，创建/轮换/吊销写 `auth.api_key.*` 审计）；新增 `V7__api_key.sql`（同步 Helm 与迁移测试 7/18）；配置 `AUTH_API_KEY_ENABLED/STORE/TTL/REQUIRE_MTLS`（demo/test 使用 memory 并关闭 mTLS，生产默认 postgres+require-mtls）；`contracts/openapi/auth.yaml` 补充 `apiKeyAuth`、4 个操作与 ApiKey schema；`ApiKeyControllerIntegrationTest`、`ApiKeyMtlsIntegrationTest`、`ApiKeyServiceTest` 覆盖生命周期/哈希/scope/跨域/轮换/吊销/过期/mTLS；目标环境 mTLS 网关透传与现场轮换联调归 M6。
- **策略治理（FR-POL-01/02/§5.6/§6.2）**：新增 `policy`/`policy_binding`（V8 迁移同步 Helm，`POLICY_STORE`）；控制面策略列表/详情/创建/更新/设备组绑定接口（优先级数值小者优先、冲突拒绝优先于放行、同优先级按最后修改时间、生效窗口）、`DesiredPolicy` 随 `/api/v1/rules:desired-state` 下发、契约 `policies.yaml` 与前端 `/policies` 页面；数据面 `detection.Engine.ReplacePolicies` 热替换与策略匹配/覆盖（`ALLOW` 跳过处置，`INHERIT` 可覆盖审批），`rulesync` 持久化策略并离线恢复，校验失败保留上一生效策略。
- **名单导出（FR-POL-04/§6.2）**：数据面 `GET /api/v1/lists/{listId}/export`（脱敏 CSV、最多 10000 条截断头、区域审计 `list.entries.export`）与控制面 BFF `list.export` 审计、契约/前端导出按钮与测试。
- **急停开关（§5.11/§6.2/§8.2/§11.4）**：控制面新增 `emergency_stop`（V9 迁移同步 Helm，`EMERGENCY_STOP_STORE`）与 `GET/POST /api/v1/control/emergency-stop`（`control:emergency_stop`：ADMIN 全局/区域/设备组、OPERATOR 仅当前区域/设备组；`approvalId` 与 `secondApprover` 双人复核且复核人不得与操作人相同；写 `control.emergency_stop.engage/release` 审计，跨区域 403、解除不存在 404，契约 `control.yaml`）；数据面 `internal/emergency` 每 2 秒同步开关（控制面不可达保留最后已知状态）、暴露本地状态端点，`enforcement.ResultProcessor` 在自动处置前按全局/区域/设备组急停闸门跳过动作生成且保留检测结果与审计，检测结果/事件新增可选 `device_group`；前端 `/runtime` 新增急停面板（状态、启停表单、只读禁用），本地 Compose 冒烟验证启停、10 秒内同步、审计与权限拒绝通过。
- **节点治理（FR-GOV-04、§5.11/§6.2/§8.1）**：控制面新增 `node`/`node_registration_token`（V10 迁移同步 Helm，`NODE_STORE` 默认 postgres/demo memory，`TCGP_NODE_REQUIRE_MTLS` 默认 true，`TCGP_NODE_BOOTSTRAP_TOKEN` 仅本地 demo）与 `NodeController`：`GET /api/v1/nodes`（`node:read`，跨租户/区域隔离，不返回密钥哈希）、`POST /api/v1/nodes/registration-tokens`（`node:write` 仅 ADMIN，一次性令牌明文仅返回一次、绑定租户/区域并带过期时间）、`POST /api/v1/nodes/{nodeId}:drain|resume|upgrade|revoke`（写 `node.drain/resume/upgrade/revoke` 审计；吊销节点令牌失效）；节点侧 `POST /api/v1/nodes/register` 与 `POST /api/v1/nodes:heartbeat` 由 `X-Node-Token` + 默认 mTLS 认证（跳过业务身份头与 Idempotency 过滤），注册消费一次性令牌并返回仅一次节点密钥（仅存 SHA-256 哈希）、心跳上报版本/容量并派生 `ONLINE/OFFLINE/UNKNOWN` 健康、升级上报目标版本后收敛 `ONLINE` 写 `node.upgrade.complete`；数据面 `internal/noderegistry` 代理持久化节点密钥（0600）、周期心跳并同步 DRAINING/UPGRADING/目标版本，暴露 `GET /api/v1/node/status`；契约 `nodes.yaml`；前端 `/access` 角色矩阵同步 `node:read/node:write`；本地 Compose 冒烟验证注册→心跳→ADMIN 令牌签发/一次性复用拒绝→OPERATOR drain 403→drain/resume 数据面同步→upgrade 目标收敛→revoke 后心跳 401→审计可查通过。现网 mTLS 证书签发/轮换、一次性令牌自动下发编排与目标集群联调纳入 M6 生产级验收。
- **告警两级升级与动态维护窗口（FR-ALT-02/03、§5.8）**：数据面 `EscalationPolicy` 增加二级阈值与两级升级对象别名（默认 `region-owner`/`center-duty`，`ALERT_ESCALATE_HIGH_SECOND`/`ALERT_ESCALATE_CRITICAL_SECOND`/`ALERT_ESCALATION_TARGETS`），`EscalateOverdue` 二级升级更新 `owner`/`escalation_count=2` 并入队通知与审计；新增 `V19__alert_maintenance_window.sql`（RLS，同步 Helm）与 `MaintenanceWindowService`/`PostgresStore` 动态窗口 CRUD、告警通知流程合并配置与动态窗口、窗口内延迟通知并写 `alert.maintenance_window.create/delete` 审计；控制面新增 `GET/POST/DELETE /api/v1/alert-maintenance-windows` BFF（`alert:read/alert:write`、幂等与审计）及 `alerts.yaml` 契约；前端 `/alerts` 新增「告警静默/维护窗口」面板（列表/过滤展示/新增/删除/只读禁用），单测、临时 PostgreSQL 集成（两级升级 SQL）与本地 Compose 冒烟（创建/列表/删除/权限/审计）通过。
- **租户与区域治理（FR-GOV-01、§5.11/§6.2）**：控制面新增 `tenant`/`region`（V11 迁移同步 Helm，`GOVERNANCE_STORE` 默认 postgres/demo memory，`region` 外键 `ON DELETE RESTRICT` 级联保护），`TenantRegionService`/`GovernanceController` 提供 `GET/POST /api/v1/tenants` 与 `GET/PATCH /api/v1/regions/{regionId}`（时区 IANA 校验、数据留存 1-3650 天、跨境策略 `ALLOW|DENY|REVIEW`、启停状态；`tenant:read/write`、`region:read/write`，写仅 ADMIN，跨区域 403 + DENY 审计，`tenant.create`/`region.update` 前后快照审计，未初始化返回 `version=0` 合成默认视图）；契约 `governance.yaml`；前端新增 `/settings` 系统设置页（治理配置展示、初始化租户与编辑当前区域表单、只读禁用）并同步 `/access` 角色权限矩阵；单测/集成/契约/前端单测通过。
- **数据源与采集任务管理（FR-ING-04/06/07、§5.1/§6.2）**：数据面新增 `V20__datasource_task.sql`（同步 Helm，RLS 按租户/区域隔离，`datasource`/`collection_task`/`collection_task_run`）与 `internal/datasource`：数据源协议/模式/端点/限流配置（拒绝配置内凭据字段与内嵌账号端点）、连通性测试、采集任务 5 字段 Cron/IANA 时区/批量参数、启停与下次调度、立即执行（PULL/HYBRID 受控 HTTP 拉取并统计记录）、执行记录、失败重试（attempt 1-3 + `retryOf`）、Cron 原子抢占调度、安全错误摘要与区域审计；控制面新增 `IngestController` BFF（`datasource:read/write`、`task:read/write`，OPERATOR/ADMIN 可写，写审计 `datasource.create/update/test`、`task.create/update/run/run.retry`）与 `contracts/openapi/ingest.yaml`；前端新增 `/datasources` 页面（数据源/任务/执行记录/重试与只读禁用）并同步 `/access` 权限矩阵；单测、临时 PostgreSQL 16 集成测试（V20 持久化/RLS/跨租户隔离/抢占）与本地 Compose 冒烟通过。
- **配置版本管理（FR-GOV-05、§5.11/§6.2）**：控制面新增 `V12__config_version.sql`（同步 Helm）与 `com.tcgp.controlplane.configversion`（内存/PostgreSQL 仓储，`CONFIG_VERSION_STORE` 默认 postgres、demo/test 为 memory）：`ConfigVersionController` 提供 `GET/POST /api/v1/configs` 与 `POST /api/v1/configs/{configId}:publish`（类型+范围版本号单调递增、scope 缺省 `region:<regionId>`、content JSON 对象 ≤64 KiB 且递归拒绝明文凭据字段、规范化 SHA-256 checksum 与 `config://<id>/v<version>` contentRef、`rolloutMode=FULL|INCREMENTAL|CANARY|SCHEDULED` 与灰度比例/生效窗口校验、DRAFT→PUBLISHED 发布轨迹、重复发布 409/跨区域 404、`config.create`/`config.publish` 前后快照审计），权限 `config:read/config:write`（非管理员只读）；`GET /api/v1/rules:desired-state` 新增 `configs` 下发当前区域每类型+范围最新已发布版本，数据面 `internal/rulesync` 校验 checksum 与生效窗口、持久化离线恢复并把配置版本写入 `actual.json` 快照对账；契约 `contracts/openapi/configs.yaml`；前端新增 `/configs`「配置版本管理」页面并同步 `/access` 权限矩阵；单测、集成、Testcontainers PostgreSQL 16 集成测试（V12 持久化/版本递增/重载/冲突/隔离）、本地 Compose 冒烟（创建→发布→desired-state 下发→VIEWER 403→凭据 422→审计可查→前端 200）与 Playwright states/axe 通过。
- **检测规则执行成本排序与超时保护（FR-DET-05、§5.4）**：规则编译期按条件树估算相对执行成本（字段 1/范围与 in 2/cidr 与 in_list 3/matches 4/time_window 5，all/any 求和、not 加 1），优先级由风险等级派生（LOW1/MEDIUM2/HIGH3/CRITICAL4），检测引擎初始化与 `ReplaceRules` 按“成本升序 + 优先级降序 + 规则 ID 升序”排序评估；单规则 `RuleTimeout` 默认 200ms（`DETECTION_RULE_TIMEOUT`）在独立工作协程评估并受截止时间约束，递归条件与外部 History 阻塞时返回 `UNKNOWN` + `rule_timeout` 且不阻塞后续规则（TC-DET-02），整体预算 `DETECTION_BUDGET` 默认 2s 耗尽标记 `evaluation_budget_exceeded`；结果新增 `cost_ms`/`costMs`（单规则耗时毫秒）并随 `compliance.result.v1` 事件输出，数据面 V21 为 `compliance_result` 增加 `cost_ms` 列（同步 Helm/迁移测试 12/21），查询 API/门户检测结果展示规则耗时；契约事件 Schema 与 `compliance-results.yaml` 同步；数据面单测覆盖排序、单规则超时不阻塞、整体预算超限，`go test -race ./internal/detection/... ./internal/config/... ./internal/query/...` PASS。
- **设备人工合并与拆分（FR-IDN-01、§5.3/§6.2）**：数据面新增 `V22__device_identity_merge.sql`（`device.merged_into`/`merged_at` + `device_merge_history`，按租户/区域 FORCE RLS、来源生效合并唯一索引，同步 Helm），`internal/query/device_merge.go` 在单事务内实现合并（来源软删除并记 `merged_into/merged_at`、目标 `COALESCE` 继承缺失身份/元数据与首末时间、迁移身份历史与检测结果、冲突历史清理、写入可逆快照/移动清单）与拆分（按快照条件回退继承字段、恢复来源行、回迁历史与结果、记录 `SPLIT`/拆分人/原因/时间），`device_merge_handler.go` 暴露 `POST /api/v1/devices/{deviceIdHash}/merge|split` 与 `GET .../merges`（64 位 hex 与原因校验、404/409/422/503/504 错误映射）；检测结果按设备摘要查询扩展合并别名，事件入库命中合并别名仅刷新观测字段不改写目标身份；控制面 `DeviceController` 增加 3 个 BFF 接口（`device:read`/`device:write`、幂等与 422 校验）并写 `device.merge`/`device.split` 审计；`contracts/openapi/devices.yaml` 同步；门户 `/devices` 新增身份治理列与合并/拆分弹窗（只读禁用、已合并来源列表、审计提示）；数据面单测/临时 PostgreSQL 16 集成测试、控制面集成、契约 strict、前端单测与 Playwright states 均通过。
- **设备配置快照、差异比对与一键恢复（FR-ENF-07、§5.7）**：数据面新增 `V23__device_config_snapshot.sql`（`device_config_snapshot` 按租户/区域 FORCE RLS，保存规范化 ACL 状态、SHA-256 校验和与 `MANUAL/PRE_COMMAND/PRE_RESTORE` 来源，同步 Helm），`internal/enforcement` 新增 `ConfigSnapshotService`、内存/PostgreSQL 存储、区域审计写入（`device.config_snapshot.create/restore`）与 4 个端点：`POST/GET /api/v1/devices/{deviceIdHash}/config-snapshots`、`GET .../{snapshotId}/diff?against=current|<snapshotId>`（added/removed/identical）、`POST .../{snapshotId}/restore`（恢复前自动保存 `PRE_RESTORE` 快照、适配器回滚、回读校验，校验失败 409）；执行编排层在首次回读后通过 `WithConfigSnapshotRecorder` 保存 `PRE_COMMAND` 快照且失败时暂停不跳过；控制面新增 `DeviceConfigSnapshotController` BFF（`enforcement:read` 读取、`enforcement:execute` 抓取/恢复、幂等、422 校验与 `device.config_snapshot.create/restore` 审计）；`devices.yaml` 同步 4 个路径及快照/差异/恢复模型；门户 `/devices` 新增配置快照列与弹窗（抓取、列表、比对当前、一键恢复、只读可查看不可执行、审计提示）；数据面单测/临时 PostgreSQL 16 集成（V23 持久化、跨租户隔离、审计链、无上下文 RLS 0 行）、控制面集成、契约 strict、前端单测与 Playwright states 均通过。
- **被动指纹分类与指纹库运营（FR-IDN-03/FR-IDN-05、§5.3）**：数据面新增 `V24__fingerprint_library.sql`（`fingerprint_rule`/`fingerprint_review`，FORCE RLS、同范围同信号同匹配模式唯一、同设备/信号/观察类型唯一 OPEN 复核，同步 Helm），`internal/fingerprint` 提供 `SignalExtractor` SPI（UA/TLS JA3/DHCP Option 55/SNMP 描述，可扩展）、规则匹配分类（置信度>优先级>精确度>ID，<0.6 标记待复核）、内存/PostgreSQL 存储、区域审计（`fingerprint.upsert`/`fingerprint.review.resolve`）与 4 个端点（规则列表/Upsert、准确率统计、复核列表、复核处理；`CORRECTED` 同步修正设备类型与置信度）；事件入库 `PostgresEventSink` 经 `WithFingerprintClassifier` 应用分类并在同一事务写入低置信度复核（幂等）；控制面新增 `FingerprintController` BFF（`device:read/write`、幂等、422 校验与审计）；新增 `contracts/openapi/fingerprints.yaml`（OpenAPI 22）；门户 `/devices` 新增「指纹库」弹窗（准确率统计、规则新增/编辑、复核确认/纠正/忽略与状态筛选，只读可查看不可写）；数据面单测/临时 PostgreSQL 16 集成（V24 持久化、RLS、审计、设备类型修正、低置信度复核）、控制面集成与 `DataPlaneClientTest`、契约 strict、前端单测与 Playwright states 均通过。
- **终端在线状态机、绑定历史与 IP 池（FR-IDN-04、§5.3）**：数据面新增 `V25__device_lifecycle_ip_pool.sql`（扩展 `device.status` 约束新增 `STALE`/`ARCHIVED`，新建 `ip_pool` 按租户/区域 FORCE RLS 与名称/CIDR 唯一，同步 Helm），`internal/lifecycle` 实现 5 分钟/24 小时/90 天状态机评估与按作用域 `Sweeper`（保留 `QUARANTINED`/`BLOCKED` 至 90 天后归档，进程按 `DEVICE_LIFECYCLE_ENABLED/INTERVAL` 周期扫描），设备查询 API 支持 `STALE`/`ARCHIVED` 状态筛选与映射；事件入库 `PostgresEventSink` 在同一事务记录 MAC/IP/主机名绑定历史（L3 密文 + HMAC + 上一版 HMAC + source/weight/observed_at，唯一索引幂等），`GET /api/v1/devices/{deviceIdHash}/identities` 仅返回 L3 掩码绑定历史；`internal/ippool` 实现 IPv4 CIDR（`/8`–`/32`）/VLAN/名称校验、地址总数与按当前设备 IP 去重计算的利用率、区域审计 `ip_pool.create` 与 `GET/POST /api/v1/ip-pools`；控制面 `DeviceController` 增加绑定历史 BFF、新增 `IPPoolController`（`device:read/write`、幂等、422/409 透传与 `ip_pool.create` 审计）；`contracts/openapi/devices.yaml` 同步状态枚举、绑定历史与 IP 池路径及模型（OpenAPI 保持 22）；门户 `/devices` 新增失联/已归档状态、「绑定历史」掩码弹窗与「IP 池」列表/创建弹窗（只读可查看不可写）；数据面单测/临时 PostgreSQL 16 集成（V25 状态机迁移与作用域隔离、绑定历史掩码与 RLS、管线绑定历史写入、IP 池利用率/冲突/审计/RLS）、控制面集成与 `DataPlaneClientTest`、契约 strict、前端单测与 Playwright states 均通过。
- **身份字段来源可信度融合与冲突待确认队列（FR-IDN-02、§5.3）**：数据面新增 `V26__identity_fusion_conflict.sql`（`device` 增加 `mac_score/ip_score/hostname_score` 与 `*_observed_at`，新建 `device_identity_conflict` 按租户/区域 FORCE RLS 与 OPEN 冲突唯一索引，同步 Helm），`internal/identity/fusion.go` 实现来源权重（控制器 1.0 / DHCP 0.95 / SNMP 0.85 / RADIUS 0.8 / DNS 0.7 / NetFlow 0.6，回退事件来源可信度）、`score = source_weight × quality × 2^(-Δt/24h)` 与同分新观测优先裁决；事件入库 `PostgresEventSink` 在事务内 `FOR UPDATE` 按生效分融合当前 MAC/IP/主机名并保留未胜出观测历史，同时检测同租户/区域其他设备 HMAC 命中并幂等写入待确认队列；`internal/identityconflict` 提供 `GET /api/v1/identity-conflicts?status=` 掩码列表与 `POST .../{conflictId}/resolve` 确认/忽略（仅 OPEN 可处理、409/404/422、区域审计 `identity.conflict.resolve`）；控制面新增 `IdentityConflictController` BFF（`device:read/write`、幂等、校验与审计）；`contracts/openapi/devices.yaml` 同步路径与模型（OpenAPI 22）；门户 `/devices` 新增「身份冲突」弹窗（状态筛选、掩码字段/来源/权重/时间/设备摘要、备注与确认/忽略，只读禁用）；数据面单测/临时 PostgreSQL 16 集成（V26 融合保留高可信字段、低可信历史仍留痕、30h 衰减后允许替换、跨设备冲突入队幂等、冲突队列掩码/确认/审计/RLS）、控制面集成与 `DataPlaneClientTest`、契约 strict、前端单测与 Playwright states 均通过。
- **限速动作与设备维度执行熔断（FR-ENF-01/FR-ENF-03、§5.7/§9.3）**：`action.command.v1`、`enforcement.proto` 与 `actions.yaml` 动作枚举补齐 `RATE_LIMIT`，数据面 `enforcement.ActionRateLimit` 与模拟适配器支持限速动作（默认 `10mbit`，快照/回读/回滚/幂等沿用统一链路），`ResultProcessor` 可消费限速结果且默认不强制审批（高风险或规则要求仍审批），`ALLOW` 保持策略语义不生成设备动作；前端动作类型标签同步「限速」。新增设备维度熔断器 `internal/enforcement/circuit_breaker.go`：默认连续 5 次设备执行/回读失败熔断 30 秒、半开仅放行 1 次探测、成功后关闭清零、探测失败立即重开、按 `device_id_hash` 隔离，跳过 `UNSUPPORTED`/`INVALID` 与熔断拒绝本身；编排层下发前 `Allow`，熔断期间不调用适配器并以 `FAILED/CIRCUIT_OPEN` 作为可重试错误进入既有退避/死信/告警链路，暂停时释放半开探测名额；新增 `ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD`（默认 5）与 `ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT`（默认 30s）配置（Compose 显式配置、runbook 同步）。本地单测覆盖 5 次打开、打开快速拒绝与 `RetryAfter`、30s 后半开单探测并发拒绝、成功关闭/失败重开、按设备隔离、编排跳过设备调用与半开恢复、限速结果审批与回滚，契约 strict 与前端类型/单测通过；真实厂商限速模板与现网熔断/并发演练纳入 M6 生产级验收。
- **同设备串行执行锁（FR-ENF-03/FR-ENF-04、§5.7、STD-ENF-001 §7）**：持久路径在 `PostgresCommandStore.Claim`、`ClaimPending` 与 `ClaimExpiredEffective` 中复用 `action.lease_owner/lease_until` 作为设备租约，通过事务级 `pg_advisory_xact_lock` 串行化同设备领取并用 `NOT EXISTS` 拒绝同设备有效租约冲突，不同设备互不阻塞，租约到期后可被其他副本接管；暂停/终态清理租约，运行/重试/补偿保留租约；内存 Store 路径按设备信号量串行并在等待锁时遵守 context 超时、锁前后重读命令。临时 PostgreSQL 16（`tcgp_migrate` 非超级用户且 `NOBYPASSRLS`，FORCE RLS）验证同设备并发领取拒绝与租约接管、两副本并发恢复 10 条同设备命令仅串行调用设备且全部 `SUCCEEDED`、跨设备同时进入 `Apply` 并行执行，既有恢复/审批/审计集成测试全部通过；真实设备长耗时锁续租与生产级并发演练纳入 M6 生产级验收。
- **风险累计评估窗口（FR-DET-04、§5.4）**：数据面新增 `internal/detection/risk.go`，按风险权重（LOW 1 / MEDIUM 2 / HIGH 3 / CRITICAL 5）× 置信度（事件质量分归一化，缺省 1.0）在评估窗口内累加，同规则只取最大贡献，窗口外/未来记录忽略，累计分映射 CRITICAL ≥10、HIGH ≥6、MEDIUM ≥3，最终风险取规则基础等级与累计等级较高者（只升不降）；`PostgresStore.SaveResult` 在同一事务内按设备加事务级咨询锁、查询窗口内历史 `FAIL` 结果并排除当前 `result_id` 后落库与写 Outbox，新增 `V28__compliance_result_risk.sql` 增加 `risk_score`/`risk_contribution` 列与 `FAIL` 窗口部分索引（同步 Helm/迁移测试 12/28），`MemoryStore`/`WriterStore`/`RetryStore`/`Runtime` 同步风险增强语义；`compliance.result.v1` 与 `compliance-results.yaml` 增加可选 `risk_score`，前端检测结果页展示「风险分」；`DETECTION_RISK_WINDOW` 默认 `5m` 并接入 Compose/runbook。临时 PostgreSQL 16 验证累计 3/6/9/12 升级、同规则去重、窗口外重置、跨设备隔离、置信度缩放、V28 字段与 Outbox 载荷一致；单测/契约 strict/前端单测与迁移验证通过，生产级长窗口稳定性验证纳入 M6 生产级验收。
- **动态解封关联告警自动关闭（FR-POL-05、FR-ALT-01、§5.6/§5.8）**：数据面 `alerting.Service.CloseRelatedByDeviceRule` 按租户/区域 + `device_id_hash` + `rule_id` 在单事务内关闭活跃告警（`NEW/ACKNOWLEDGED/ESCALATED → RESOLVED → CLOSED`），写入 `RESOLVED`/`CLOSED` 事件、丢弃待发送旧通知并入队最终关闭通知，重复调用幂等；`internal/falsepositive` 在误报标记触发名单动态解封后自动调用关闭并记录 `alertsClosed`，关闭失败中止标记且可重试；`enforcement.ListAlerts` 关联 `action.rule_id`、`alerting.ActionAlert`/`SyncActionAlerts` 透传规则 ID，使处置告警可按设备+规则精确匹配；区域审计链写 `alert.resolved`/`alert.closed` 与 `false_positive.marked`。单测/临时 PostgreSQL 16（V1..V28）/本地 Compose 冒烟验证匹配告警关闭、异规则/异设备告警不受影响、通知与审计链校验通过；人工名单解封无设备上下文不自动关闭，真实通知渠道联调纳入 M6 生产级验收。
- **规则冷却窗口动作保护（FR-DET-01、FR-ENF-03、§5.4/§5.5、STD-RULE 4.4/5）**：数据面检测规则保留 `window.cooldown`，FAIL 结果与 `compliance.result.v1` 可选字段 `cooldown_ms` 下发；处置消费端按 `deviceIdHash + ruleId` 与候选 `commandId` 查询冷却窗口 `[evaluatedAt-cooldown, evaluatedAt]` 内其他动作（内存扫描命令存储、PostgreSQL 查询 `action` 表），命中则保留检测结果但不重复生成动作，相同 `commandId` 重放走既有幂等链路，不同规则与窗口外结果不受影响；事件契约新增可选 `cooldown_ms`（向后兼容）。单测覆盖失败/通过结果字段传播、窗口内跳过/窗口外恢复/重放幂等/跨规则隔离，临时 PostgreSQL 16（V1..V28）验证持久路径 `HasRecentAction` 与消费端冷却行为；生产级高并发抖动压测与影子运行纳入 M6 生产级验收。
- **规则影响面评估（FR-DET-02、§5.5 校验链）**：控制面新增 `POST /api/v1/rules:impact`（`rule:write`），对脱敏样本事件 `{deviceId, event, history?}` 编译评估规则谓词，输出去重样本设备数、命中样本/设备数、命中率与按 `totalDevices` 外推的预计命中设备数（样本 1–1000 条、`totalDevices` 0–10000000 且不小于样本设备数，规则或样本非法 422）；`contracts/openapi/rules.yaml` 增加 `ImpactRequest`/`ImpactSample`/`ImpactReport`，前端 `/rules` 新增「影响面评估」按钮、样本 JSON/目标设备总数输入与结果展示（只读禁用）；单测、控制器集成与契约测试、前端单测及本地 Compose BFF 冒烟通过。影响面基于脱敏样本估算，不扫描全量设备/原始明文，全量样本抽取与影子模式仍纳入 M6 生产级验收。
- **告警聚合与抑制窗口（FR-ALT-03、§5.8）**：数据面 `alerting.PostgresStore.Record` 默认 5 分钟聚合窗口（`DefaultAggregationWindow=5m`，`SetAggregationWindow` 可调）：无确定性 `AlertID` 时在窗口内按去重键或「同来源 + 同类型 + 同设备摘要 + 同规则」查找活跃告警（`NEW/ACKNOWLEDGED/ESCALATED`），命中则 `occurrences+1`、刷新 `last_seen_at/updated_at` 并写 `RECURRED` 事件且不重复入队通知，异规则/异设备/窗口外/已关闭告警新建；新增 `V29__alert_aggregation_occurrence.sql`（同步 Helm）创建 `alert_occurrence`（租户/区域 FORCE RLS，来源键唯一）并给 `alert_event` 增加 `seq` 顺序列保证同事务事件稳定排序；`AlertInput.SourceKey` 作为来源事件键（≤256、禁止 L3 明文），`SyncActionAlerts` 以 `enforcement:execution-failed:<commandId>` 等为键实现不同命令窗口内合并与重复同步幂等；并发写入按来源/去重键与设备规则维度排序获取事务级咨询锁。单测、临时 PostgreSQL 16（V1..V29）`TestPostgresAlertAggregationWindowAndSuppression_STD_ALT_03`/`TestPostgresSyncActionAlertsAggregatesSameDeviceRule_STD_ALT_03` 及既有告警集成测试全部通过，迁移验证 12/29；完整可配置抑制策略与生产级高并发聚合稳定性验证纳入 M6 生产级验收。
- **平台运维告警（FR-ALT-04、§5.8/§11.4）**：数据面 `alerting.Service.EvaluatePlatformHealth` 将节点离线（`NODE_OFFLINE`/CRITICAL）、磁盘使用率过高（`DISK_USAGE_HIGH`/HIGH/CRITICAL，`CollectDiskUsage` 通过 `statfs` 采集 `ALERT_DISK_PATHS`）与接入/检测/处置错误率（`INGEST_ERROR_RATE`/`DETECTION_ERROR_RATE`/`ENFORCEMENT_ERROR_RATE`，窗口增量 + 最小样本 + 阈值分级）纳入统一告警中心（`source=PLATFORM`，稳定去重键持续聚合 `occurrences`，消息不含 L3 明文）；控制面新增节点令牌认证的 `GET /api/v1/nodes:health`（同租户/区域节点健康快照、不返回密钥哈希、跳过业务身份头；`nodes.yaml` 契约同步），数据面 `noderegistry.Agent.FetchNodeHealth` 周期拉取并驱动节点离线告警；新增 `ALERT_PLATFORM_OPS_INTERVAL`/`ALERT_DISK_PATHS`/`ALERT_DISK_WARNING_RATIO`/`ALERT_DISK_CRITICAL_RATIO`/`ALERT_ERROR_RATE_THRESHOLD`/`ALERT_ERROR_RATE_MIN_SAMPLES` 配置（Compose/staging values 显式配置）。单测、临时 PostgreSQL 16（V1..V29）平台运维告警落库与审计链测试、控制面节点健康端点鉴权/区域隔离与 OpenAPI 契约测试通过；生产级节点规模、真实磁盘水位与长稳错误率基线演练纳入 M6 生产级验收。
- **通知模板可配置（FR-ALT-02、§5.8）**：数据面 `alerting.ParseNotificationTemplates` 支持 `ALERT_NOTIFY_TEMPLATES`/`ALERT_NOTIFY_TEMPLATES_FILE`（互斥、启动 fail-closed）解析 `default/email/webhook/sms/im/log` 模板，校验未知字段、模板语法、未知占位符、主题控制字符与长度上限；`NotificationTemplates.For` 渠道优先并回落默认模板；邮件/Webhook/SMS/IM/日志适配器按渲染结果输出（邮件主题清理换行/控制字符防头注入、Webhook 追加 `subject`/`text` 并维持原有字段及签名、SMS/IM 渲染 `subject`/`message`、日志回退既有摘要），未配置模板时保持原有行为与契约。单测覆盖解析/校验/渲染、邮件 base64 主题正文、Webhook/SMS/日志渲染与配置解析；生产级多渠道模板运营校验纳入 M6 生产级验收。
- **维护窗口结束摘要补发（FR-ALT-03/FR-ALT-02、§5.8）**：数据面告警通知处理在维护窗口结束到期后，将同窗口延迟通知按窗口名称分组生成 `EventType=DIGEST` 摘要通知（最高级别、窗口名与条数、告警元数据摘要、`alert_count`/`alerts` 载荷，不含 L3 明文），摘要发送成功后组内通知批量置 `SENT`，失败按尝试次数指数退避重试并在耗尽时走既有降级渠道与 `NOTIFICATION_FAILED` 告警/审计；单条通知与摘要共用通知模板与渠道 SPI。单测与临时 PostgreSQL 16（V1..V29）`TestPostgresMaintenanceWindowDigestSummary_STD_ALT_04` 验证窗口内 2 条延迟、窗口结束仅 1 条摘要、2 条通知 `SENT` 与审计链，既有维护窗口/生命周期测试保持通过；生产级大规模窗口积压演练纳入 M6 生产级验收。
- **规则/策略/配置同步校验失败告警（FR-DET-02、§5.4）**：`rulesync.Worker` 新增 `AlertSink`，规则编译/校验失败（`RULE_COMPILE_FAILED`）、策略期望项非法（`POLICY_SYNC_REJECTED`）与配置 checksum 失败（`CONFIG_SYNC_REJECTED`）时保留上一已生效版本并上报统一告警中心（`source=PLATFORM`、`Actor=rule-sync`、稳定去重键聚合，不含 L3 明文）；告警上报失败不阻断规则同步/ACK。单测 `TestWorkerReportsRulePolicyAndConfigRejections` 验证三类 rejection 与基础规则保留，规则下发/策略/配置既有测试保持通过；生产级灰度越界自动暂停告警与多副本同步失败聚合验证纳入 M6 生产级验收。
- **平台运维告警自动恢复（FR-ALT-01/FR-ALT-04、§5.8）**：`EvaluatePlatformHealth` 在节点恢复 `ONLINE`、磁盘回落阈值以下、错误率窗口（达到最小样本）回落阈值以下时按稳定去重键调用 `PostgresStore.ResolveActiveByDedupe`，将活跃告警按合法状态机迁移 `RESOLVED`（`resolved_by=system`），写 `RESOLVED` 事件、恢复通知与区域审计 `alert.resolved`，无活跃告警与重复评估幂等；`REVOKED`/`UNKNOWN` 节点与无样本窗口不自动恢复。单测与临时 PostgreSQL 16（V1..V29）`TestPostgresPlatformOpsAlertsAutoRecover_STD_ALT_04` 验证节点/磁盘/错误率自动恢复、事件顺序与审计链（3 创建 + 3 恢复）；生产级节点抖动与阈值调参演练纳入 M6 生产级验收。
- **设备画像属性补齐（FR-IDN-03、§5.3）**：数据面新增 `V30__device_profile_attributes.sql`（同步 Helm）为 `device` 增加 `open_ports jsonb`（CHECK 为数组或 NULL），事件入库 `PostgresEventSink` 在同一事务从事件显式字段（`device.vendor/model/os_type/os_version/open_ports` 等）与指纹分类结果提取厂商、型号、操作系统类型/版本与开放端口画像（指纹分类优先、字段回退；端口 0–65535 去重升序、上限 256，空值不覆盖既有画像）；查询 API 列表输出 `deviceType/vendor/model/osType/osVersion/openPorts`，设备合并继承目标缺失画像并在拆分时按快照回退；控制面 `DataPlaneClient.DeviceSummary` 与 `contracts/openapi/devices.yaml` 同步可选画像字段，门户 `/devices` 设备列表新增「设备画像」列展示类型/厂商型号/OS/开放端口。单测、临时 PostgreSQL 16（V1..V30）管线画像写入/增量更新与合并集成测试、控制面 `DataPlaneClientTest`/OpenAPI 契约、前端单测与迁移验证 12/30 通过；生产级资产画像完整度、厂商型号字典与大规模开放端口采集演练纳入 M6 生产级验收。
- **标准化映射配置版本化与热更新/回滚（FR-NRM-01、§5.2）**：数据面 `internal/normalize` 新增版本化映射注册表 `Registry`（按源类型隔离、RWMutex 并发读、相同内容幂等、有界历史版本与显式 `Rollback`、`ReplaceMappings` 原子替换且非法配置整体拒绝）与映射解析规则 `ParseMappingConfig`（配置类型 `NORMALIZATION`、范围 `source:<SOURCE_TYPE>`，正文 `version/sourceType/fieldMap/enumMap/unitMap/timezone`；校验未知字段、链式映射、跨量纲单位与非法时区）；`Normalizer` 在 JSON 提取身份/时间前应用字段映射、对标准化字段应用枚举归一与字节/时长单位换算、按配置时区解析无时区时间并转 UTC；`rulesync.Worker` 新增 `MappingApplier`，配置校验通过后热更新映射、非法映射上报 `CONFIG_SYNC_REJECTED` 并保留上一版本、期望状态移除恢复默认映射、映射随状态文件离线恢复；控制面 `ConfigVersionService`/`Controller` 新增 `POST /api/v1/configs/{configId}:rollback`（仅已发布/归档目标，创建新 PUBLISHED 版本立即全量生效，写 `config.rollback` 审计并记录 `rollbackOf`，草稿或同内容 409），`configs.yaml` 契约同步；前端 `/configs` 新增「回滚到此版本」按钮、幂等键、只读禁用与审计提示。单测/规则同步热更新回滚测试、控制面集成与契约测试、前端单测通过，映射配置复用 V12 迁移无需新增迁移（迁移保持 12/30）；生产级大规模映射灰度/回滚演练纳入 M6 生产级验收。
- **每日自动巡检报告（§11.4、FR-OBS-01~02）**：数据面新增 `internal/inspection`（`Service`/`Handler`）按 UTC 日期幂等生成每日巡检报告：`certificate`（配置证书与采集 TLS/mTLS 证书到期分级）、`disk`（复用 `alerting.CollectDiskUsage` 采集磁盘水位阈值）、`backlog`（PostgreSQL 区域待处理计数：未发布 outbox、`PENDING/FAILED` 接入死信、处置死信、`PENDING` 告警通知）、`reconcile`（区域自治最近对账状态/差异/连续失败）与 `backup`（备份目录最近产物年龄；未配置标记 `SKIPPED`），报告整体取最严重等级并写入 `<INSPECTION_REPORT_DIR>/inspection-<YYYY-MM-DD>.json` 与 `latest.json`（原子落盘、`0640`），生成时写区域审计 `inspection.report.generated`（不含 L3 明文/凭据；审计失败不落盘报告）；新增内部端点 `GET /api/v1/inspections/latest`、`GET /api/v1/inspections/{date}`、`POST /api/v1/inspections:run`（作用域头校验、写操作仅 ADMIN/OPERATOR、`Cache-Control: no-store`）；新增 `INSPECTION_ENABLED/INTERVAL/REPORT_DIR/CERT_FILES/CERT_WARNING/DISK_PATHS/DISK_WARNING_RATIO/DISK_CRITICAL_RATIO/BACKLOG_WARN/BACKLOG_FAIL/BACKUP_DIR/BACKUP_MAX_AGE` 配置并接入 Compose/staging values。单测覆盖证书过期/预警、磁盘分级、积压阈值、对账各状态、备份缺失/空/超龄、UTC 日幂等与跨日生成、审计失败、HTTP 作用域与角色；本地 Compose 重建后 `GET /api/v1/inspections/latest` 返回当日报告；生产级真实备份恢复演练、外部证书管理与对象存储/监控平台联动纳入 M6 生产级验收。
- **标准化错误策略与事件去重（FR-NRM-01、§5.2/§4.7）**：数据源配置 `config.errorPolicy` 支持 `SKIP`/`DEGRADE`/`BLOCK`（缺省 `BLOCK`，校验拒绝非法值/类型，`ingest.yaml` 描述同步）；`datasource.ErrorPolicyCache` 按 `INGEST_ERROR_POLICY_REFRESH_INTERVAL` 从区域数据源表刷新启用数据源策略（租户/区域 RLS 隔离、刷新失败保留缓存、未知来源回落 BLOCK）；接入管线 `pipeline.Processor` 接入错误策略解析：`SKIP` 丢弃并计 `ingest.skipped`、`DEGRADE` 调用 `normalize.Normalizer.NormalizeDegraded` 生成降级事件（保留可解析字段/身份键、时间回落接收时间、质量分完整度 0 且 ≤0.5、写 `ingest.degraded`/`ingest.error` 标记且不回显原始报文/凭据、计 `ingest.degraded`）、`BLOCK` 进入死信并触发 `normalize_blocked` 告警；新增事件 ID TTL 去重（`INGEST_DEDUP_TTL` 默认 24h、`INGEST_DEDUP_MAX_ENTRIES` 有界内存表、`INGEST_DEDUP_REDIS_ADDR` 可选 Redis `SET NX PX` + token 安全释放、Redis 故障回落内存），死信/输出失败释放占用支持重放，重复事件丢弃并计 `ingest.duplicates`；Compose 启用 Redis 去重、staging 配置 TTL。单测与临时 PostgreSQL 16（V1..V30）`TestPostgresErrorPolicyRefresh_STD_NRM_01` 验证策略刷新/跨租户隔离/更新生效；生产级多副本 Redis 高并发去重与长窗口容量演练纳入 M6 生产级验收。
- **接入协议处理器插件 SPI（FR-ING-02、§5.1）**：数据面新增 `internal/ingest/plugin`：插件 SPI `Initialize/Start/Stop/Status/UpdateConfig`，`Manager` 支持工厂注册（拒绝重名/非法名）、初始化加载、启停、状态查询（状态/起止时间/重启次数/最后错误/配置键名，不返回配置值）、配置热更新（失败保留原配置与状态），并在独立协程 recover panic/异常退出后标记 `FAILED` 按指数退避自动重启（默认最多 3 次），不影响宿主；内置 `syslog`（UDP/TCP/TLS 与 TLS 文件校验、监听热重启）与 `http_pull`（URL/interval/timeout/TLS/headers 校验、拉取源热重建）插件替代原直接启动路径；新增 `ProcessPlugin` 独立子进程协议（stdin `init/config/stop` JSON 行、stdout `RawEvent` JSON 行、stderr 截断日志、异常退出返回错误）与 `INGEST_PROCESS_PLUGINS_FILE` 定义文件加载；新增内部端点 `GET /api/v1/ingest/plugins`、`GET .../{name}`、`POST .../{name}:start|stop`、`PUT .../{name}/config`（租户/区域作用域校验、写操作 ADMIN/OPERATOR、no-store、404/422/504 映射）。单测覆盖注册/加载/启停/热更新/拒绝保留/panic 自动重启/HTTP 端点/内置 syslog 与 http_pull 收发热更新/进程插件事件与崩溃退出/定义文件加载；生产级多协议插件隔离、资源配额、动态库 `.so` 加载与长稳重启演练纳入 M6 生产级验收。
- **可配置 L3 脱敏策略（FR-NRM-02、§5.2）**：数据面 `internal/l3` 新增 `MaskPolicy`（占位符 + 主机名首/尾、IPv4、IPv6、MAC、账号保留位数）、`DefaultMaskPolicy`、`ParseMaskPolicy` 校验与 `MaskHostname/MaskIP/MaskMAC/MaskAccount/Format`，默认策略保持设计约定（占位符 `***`、主机名首尾各 2、IPv4 前 2 段、IPv6 首段、MAC 前 3 段、账号首字符）；保留位数上限即默认值，仅允许更严格（含 0 完全脱敏），占位符限制 1–16 字符且禁止空白/控制字符/`.`/`:`，非法配置启动 fail-closed；新增 `L3_MASK_PLACEHOLDER/HOSTNAME_PREFIX/HOSTNAME_SUFFIX/IPV4_OCTETS/IPV6_SEGMENTS/MAC_OCTETS/ACCOUNT_CHARS` 配置（非法数字返回 `-1` 交由启动校验拒绝，允许 0）；`query.PostgresStore`（设备列表主机名/IP、设备绑定历史）与 `identityconflict.PostgresStore`（冲突值）通过 `WithMaskPolicy` 注入统一策略并在空/解密失败时返回策略占位符，启动日志输出去敏策略摘要（不含明文/密钥）；MAC 掩码段维持 `**` 契约，IPv6 掩码段使用占位符。单测覆盖默认兼容、自定义/0 保留、零值回落、非法占位符与越界保留位数拒绝、配置解析、查询/冲突存储策略注入与启动策略构造；生产级敏感字段全链路扫描、按租户/区域差异化策略与脱敏强度验收纳入 M6 生产级验收。
- **应急名单批量撤销（§11.4）**：数据面 `Store` 新增 `RevokeEntries`（PostgreSQL 单事务 UPDATE `list_entry` 将目标区域 `ACTIVE` 副本置为 `DISABLED` 并写 `reason/updated_at/updated_by`；内存 Store 锁内批量更新），`Service.RevokeEntries` 支持 `all=true` 撤销名单全部 ACTIVE 条目或 `entryIds` 批量撤销（去重、单次上限 10000、两种模式互斥、`reason` 必填、空/已禁用条目幂等），仅在发生状态迁移时推进名单版本并使本地/Redis 索引缓存失效，审计动作 `list.entries.revoke` 记录 `mode/requested/revoked/version` 与原因且不回显 L3 明文；新增 `POST /api/v1/lists/{listId}/entries:revoke` 处理器（租户/区域作用域与 `ADMIN/OPERATOR` 校验、404/409/422 映射、响应 `mode/requested/revoked/version/reason/revokedAt`）；控制面 `ListController`/`DataPlaneClient` 增加 BFF 代理与 `list.entries.revoke` 审计（不记录明文或原因），`contracts/openapi/lists.yaml` 增加请求/响应 schema；前端 `/lists` 详情页新增「批量撤销」弹窗（ALL 或 entryIds 文本列表、原因校验、幂等键、只读禁用与审计提示）。单测覆盖跨区域副本计数/全部撤销/幂等/校验/跨区域拒绝/HTTP 无明文与审计链，PostgreSQL 16（V5/V12/V15 隔离 schema，`tcgp_migrate` 非超级用户 NOBYPASSRLS/FORCE RLS）验证单事务批量更新与区域副本状态落库；控制面集成/客户端与前端单测通过；生产级 10 万级条目异步批量撤销、审批联动与目标环境多区域现场验证纳入 M6 生产级验收。
- **应急只读模式与单区域摘流（§11.4）**：控制面新增 `emergency_mode` 持久化模型与 `V13__emergency_mode.sql`（同步 Helm，迁移数 13/35），支持 `READ_ONLY`（GLOBAL 仅 ADMIN / REGION）与 `REGION_SHED`（仅 REGION）；新增 `GET/POST /api/v1/control/read-only`、`GET/POST /api/v1/control/region-shed`（复用 `control:emergency_stop` 权限、审批编号与第二复核人必填且不得与操作人相同、跨区域 403、解除不存在作用域 404、`control.read_only.*`/`control.region_shed.*` 审计）；只读模式生效时 `ReadOnlyModeFilter` 冻结控制面非豁免写接口（应急控制、认证、节点注册/心跳、健康检查豁免）返回 `503 READ_ONLY_MODE` 并写 `control.read_only.blocked` DENY 审计，`GET /api/v1/control/emergency-stop` 响应补充 `readOnly`/`regionShed` 标记；数据面 `internal/emergency` 同步该标记（失败保留最后已知状态），`ReadOnlyMiddleware` 冻结数据面 HTTP 写接口返回 `503 READ_ONLY_MODE`，`pipeline.Processor` 在摘流期间丢弃新事件并计入 `ingest.shed`（含 `/metrics` 与 Prometheus `stage="shed"`），`/api/v1/control/emergency-stop/status` 返回 `readOnly`/`shedding`；契约 `control.yaml` 同步新路径/模型与状态字段。单测覆盖控制面只读/摘流生命周期、GLOBAL 权限、写请求 503 与审计、跨区域/校验、数据面同步与中间件、摘流丢弃与解除恢复、迁移 13/30；前端 `/runtime` 应急面板新增只读/摘流状态标记与启停按钮及单测；目标环境多副本广播/真实摘流与人工应急演练纳入 M6 生产级验收。
- **HTTP Push/Webhook 与 CEF/LEEF 兼容解析（FR-ING-03、§5.1/§5.2）**：数据面新增内置 `webhook` 插件（`INGEST_WEBHOOK_ADDR/PATH/SOURCE_ID/TOKEN/MAX_BODY_BYTES`，`addr` 非空时启用且缺少 `INGEST_WEBHOOK_TOKEN` 启动 fail-closed；令牌 16–512 字符、`Authorization: Bearer` 或 `X-Webhook-Token` 常量时间校验；仅 `POST`，支持 JSON 单对象/数组/`events` 包装与 CEF/LEEF 多行文本，单请求最多 1000 条，`maxBodyBytes` 1024–8MiB；缺省 `event_id` 使用 `StableEventID`，成功 202、鉴权 401、超限 413、非法 422；配置热更新重启监听、失败保留原配置）；新增 `ingest.SourceTypeHTTPPush` 与来源可信度 0.8；`normalize.ParseCEFLEEF` 解析 CEF 7 字段头+扩展与 LEEF 1.x/2.x 分隔符，保留原始扩展键并映射 `src/smac/shost/dvchost/devhost/suser/usrname/user/rt/devtime` 等身份与时间字段，缺失时间回退 `ReceivedAt` 并降低完整度，普通 JSON 路径保持不变。单测覆盖 Webhook 鉴权/JSON/CEF/LEEF/超限/热更新/停止/配置校验、CEF/LEEF 字段映射与缺时间回退/非法报文拒绝、配置默认与非法值 fail-closed、主程序 webhook 装配缺失令牌拒绝；其余采集器兼容适配器与原生协议扩展未实现，生产级 TLS 终结/网关限流/凭据轮换与现网联调纳入 M6 生产级验收。
- **按数据源独立限流（FR-ING-04/FR-ING-06、§5.1）**：数据源管理的 `ratePerSecond`/`burst`/`maxInFlight` 配置接入接入管线；新增 `ingest.LimitResolver` 与 `NewLimiterRegistryWithResolver`，`LimiterRegistry.For` 按 `source_id` 解析独立限流（未命中回落全局默认），`SourceLimiter.UpdateLimit` 支持热更新速率/突发/并发上限并保留在途计数与既有桶对象，降低突发容量时裁剪令牌避免超发；新增 `datasource.LimitCache` 随 `INGEST_ERROR_POLICY_REFRESH_INTERVAL` 从区域数据源表刷新启用数据源的限流映射（RLS 隔离、空/非法值忽略、刷新失败保留上一缓存），主程序装配并在启动日志记录 `ingest datasource rate limit refresh enabled`。单测覆盖按源限流与热更新/背压/默认回落/非法值忽略/缓存刷新；PostgreSQL 16 集成测试验证限流刷新、更新生效与跨租户隔离；生产级连接级限流与背压长稳演练纳入 M6 生产级验收。
- **DHCPv4 原生接入（FR-ING-01、§5.1/§5.3）**：数据面新增 `internal/ingest/dhcp.ParsePacket` 解析 DHCPv4 固定头（magic cookie、`op`/`htype`/`hlen`/`hops` 校验、`xid`/`flags`/`chaddr`/`ciaddr`/`yiaddr`/`siaddr`/`giaddr`）与选项 53/12/50/51/58/59/54/55/60/61/81/82，非法头/截断选项/未知消息类型拒绝；输出 JSON 事件映射 `mac`/`ip`/`hostname` 与 `dhcp.*` 字段（`ip` 优先 `yiaddr` > `ciaddr` > UDP 远端地址，`dhcp.option55` 逗号分隔供指纹提取器使用），`event_id=StableEventID(sourceId,payload)`；新增内置 `dhcp` 插件（`INGEST_DHCP_UDP_ADDR`/`INGEST_DHCP_SOURCE_ID`，UDP 接收、畸形包丢弃限频日志、配置热更新重启、优雅停止）与 `ingest.SourceTypeDHCP`（来源可信度 0.9）；主程序装配并把 `dhcp` 插件加入 Compose 本地开发环境（容器内 UDP `:6767`，不对外发布）。单测覆盖 DISCOVER/ACK/非以太网硬件地址解析、非法报文与配置拒绝、插件收发与热更新、DHCP JSON 标准化与设备键/可信度、主程序装配；DHCPv6/交换机联动与生产级服务器/中继现场验证纳入 M6 生产级验收。
- **DNS 原生接入与 RADIUS 计费原生接入（FR-ING-01、§5.1/§5.3）**：新增 `internal/ingest/dns.ParseMessage` 解析 DNS 头/问题/答案（A/AAAA/CNAME/NS/PTR/MX/TXT/SRV/SOA 与未知类型十六进制截断值、压缩指针防循环与越界校验），PTR 响应反向名提取 `ip` + PTR 答案提取 `hostname` 衔接 `ip_hostname` 设备键，`dns.client_ip` 与来源/可信度 0.8；新增内置 `dns` 插件（`INGEST_DNS_UDP_ADDR`/`INGEST_DNS_TCP_ADDR`/`INGEST_DNS_SOURCE_ID`，UDP 报文与 TCP 2 字节长度前缀分帧、畸形包丢弃限频日志、配置热更新重启、优雅停止）与 Compose 本地环境（容器内 UDP/TCP `:5353`）。新增 `internal/ingest/radius.ParsePacket` 解析 RADIUS 计费报文与常用属性（User-Name/NAS-IP/Framed-IP/Calling+Calling-Station-Id/NAS-Identifier/Acct-Status/Session/Octets+Gigawords 合并/Terminate-Cause/Vendor-Specific 等），`account`/`mac`/`ip`/`source` 映射与 Event-Timestamp 事件时间、`sourceType=radius` 可信度 0.8；新增 `VerifyRequestAuthenticator` 按 RFC 2866 校验 Accounting-Request 认证字（常量时间比较）与内置 `radius` 插件（`INGEST_RADIUS_UDP_ADDR`/`INGEST_RADIUS_SECRET`/`INGEST_RADIUS_SOURCE_ID`，仅接受 code=4、缺失密钥启动 fail-closed、畸形/认证失败/非计费请求丢弃、热更新、优雅停止）与 Compose 本地环境（容器内 UDP `:1813`）。单测覆盖 DNS 查询/A/PTR/IPv6 反向/多记录/压缩与截断拒绝、插件 UDP/TCP 收发与热更新、RADIUS 认证字/属性/Gigawords/非 MAC 回退/畸形拒绝、插件认证与过滤/热更新、配置与主程序装配、标准化设备键与可信度；DNSSEC/DoH/DoT、RadSec/RADIUS/TLS、DNS/RADIUS 现网设备对接与生产级长稳验证纳入 M6 生产级验收。
- **SNMP Trap/Inform 原生接入（FR-ING-01、§5.1/§5.3）**：数据面新增 `internal/ingest/snmp` BER 解码器与 `ParseTrap`，支持 SNMP v1 Trap-PDU、v2c Trap/InformRequest 及 v3 noAuthNoPriv ScopedPDU（v3 authPriv/加密明确拒绝），内置长度/嵌套深度/元素数量上限与截断校验；解析 Variable-Bindings 常见类型（INTEGER/OctetString/Null/OID/IpAddress/Counter32/Gauge32/TimeTicks/Counter64/Opaque/异常值），输出 `snmp.version/pdu_type/request_id/sys_uptime/trap_oid/trap_enterprise/sys_name/sys_descr/sys_object_id/sys_contact/sys_location` 与 `snmp.varbinds` 映射，`sysName.0` 映射标准化 `sysname` 设备键（优先级 5）与来源，`sysDescr.0` 进入 `snmp.sys_descr` 供指纹提取；新增内置 `snmp` 插件（`INGEST_SNMP_UDP_ADDR`/`INGEST_SNMP_COMMUNITY`/`INGEST_SNMP_V3_USER`/`INGEST_SNMP_SOURCE_ID`，v1/v2c 团体字与 v3 用户名常量时间校验、认证失败/畸形报文丢弃限频日志、配置热更新重启、优雅停止，缺失鉴权配置启动 fail-closed）与 Compose 本地环境（容器内 UDP `:1162`）；新增 `SourceTypeSNMP` 来源可信度 0.85。单测覆盖 v1/v2c/Inform/v3 解析、多字节首子标识 OID/负整数、authPriv/加密/尾随/不定长/截断/深层嵌套/非法 varbind 拒绝、插件鉴权/热更新/停止、配置与主程序装配、标准化设备键与可信度；SNMP v3 authPriv、主动轮询/MIB 加载与生产级设备对接/凭据轮换纳入 M6 生产级验收。
- **NetFlow v5/v9、IPFIX 与 sFlow v5 原生接入（FR-ING-01、§5.1/§5.3）**：数据面新增 `internal/ingest/flow.Decoder`，解析 NetFlow v5（固定头+48 字节记录）、NetFlow v9（模板/数据 FlowSet）、IPFIX（模板/数据 Set，支持企业字段与变长字段、固定记录尾部零填充）与 sFlow v5（XDR 数据报、flow/expanded flow 样本、raw header/extended switch/extended router 记录、counter 样本跳过），模板按导出器 IP+版本+观察域/源 ID+模板 ID 隔离缓存（TTL 30 分钟、上限 4096、支持模板撤销与缺失/过期拒绝）；输出常见流字段（地址/端口/协议名/标志/字节包数/接口/AS/掩码/MAC/VLAN 等）与未知字段、v5/v9 相对 sysUpTime 时间换算及 IPFIX 绝对时间；sFlow 解析以太网（含 802.1Q）/IPv4/IPv6 采样头与 TCP/UDP/ICMP 端口、标志、TTL/TOS、扩展交换机/路由器字段及 Agent/样本元数据；源 IP/源 MAC 映射 `ip`/`mac`，`source` 为导出器/Agent IP，`sourceType=flow` 可信度 0.7；新增内置 `flow` 插件（`INGEST_FLOW_UDP_ADDR`/`INGEST_FLOW_SOURCE_ID`，每条流记录独立事件与 `sourceId#index` 确定性幂等键、畸形报文丢弃限频日志、配置热更新重启、优雅停止）与 Compose 本地环境（容器内 UDP `:2055`）。单测覆盖 v5/v9/IPFIX 模板缓存与撤销/过期/跨导出器隔离/变长字段/填充/非法报文拒绝、sFlow 样本/扩展记录/counter 跳过/畸形拒绝、插件收发与热更新、配置与主程序装配、标准化设备键与可信度；sFlow counter 指标与扩展记录类型、选项模板与模板持久化、真实网络设备流导出对接与生产级长稳验证纳入 M6 生产级验收。
- **TACACS+ 计费请求原生接入（FR-ING-01、§5.1/§5.3）**：数据面新增 `internal/ingest/tacacs`，按 TACACS+ 规范实现 `MD5(session_id+secret+version+seq_no)` 初始伪随机垫与链式更新对正文异或解密，解析已加密 Accounting-Request（拒绝未加密报文、非计费类型、非法大版本、长度不匹配与截断字段/参数/尾部多余字节/超量参数），输出 `tacacs.type/seq_no/header_flags/flags/authen_*/user/port/rem_addr/args/arguments` 与 `service/cmd/task_id/start_time/elapsed_time` 派生字段及 `accounting_start/stop/watchdog/more` 标志，`user` 映射 `account`、`source` 优先 TCP 对端 IP（否则 `rem_addr`）、`sourceType=tacacs` 可信度 0.85；新增内置 `tacacs` 插件（`INGEST_TACACS_TCP_ADDR`/`INGEST_TACACS_SECRET`/`INGEST_TACACS_SOURCE_ID`，TCP 12 字节头长度分帧、多报文长连接与 30 秒空闲超时、错误密钥/畸形报文丢弃限频日志、配置热更新重启、优雅停止、缺失密钥启动 fail-closed）与 Compose 本地环境（容器内 TCP `:1049`）。单测覆盖加解密往返与垫值断言、计费请求解析/标志/来源回退、非法报文拒绝、插件 TCP 收发/错误密钥丢弃/热更新/停止、配置与主程序装配、标准化设备键与可信度；Authentication/Authorization 报文、Accounting-Reply 与会话复用、真实网络设备对接与生产级长稳验证纳入 M6 生产级验收。
- **Prometheus 抓取与 Remote Write 兼容接入（FR-ING-03、§5.1/§5.3）**：数据面新增 `internal/ingest/prometheus`：`ParseText` 解析 Prometheus 文本暴露格式 0.0.4（忽略注释/空行、标签转义 `\n`/`\\`/`\"`、可选毫秒时间戳、`NaN`/`+Inf`/`-Inf` 文本保留，拒绝非法指标/标签名、缺失值、重复标签、未闭合标签、非法转义与超长行），`DecodeWriteRequest` 解码 Snappy 压缩的 Remote Write v1 `WriteRequest`（解压前校验 16MiB 上限、手动解析 `timeseries/labels/samples`、`__name__` 提取为指标名、单请求样本上限 50000、单序列标签上限 128、重复/非法标签与错误 wire type 拒绝、metadata 等未知字段跳过）；新增内置 `prometheus_pull` 插件（`INGEST_PROMETHEUS_PULL_URL/INTERVAL/TIMEOUT/SOURCE_ID`，周期 GET 抓取 `Accept: text/plain;version=0.0.4`，禁止重定向、正文上限 4MiB，非 2xx/超限/解析失败仅记录日志继续下周期）与 `prometheus_write` 插件（`INGEST_PROMETHEUS_WRITE_ADDR/PATH/TOKEN/MAX_BODY_BYTES/SOURCE_ID`，`addr` 非空时启用且缺少 `INGEST_PROMETHEUS_WRITE_TOKEN` 启动 fail-closed；仅 POST，`Authorization: Bearer`/`X-Prometheus-Token` 常量时间校验，405/401/415/413/422/503 映射，成功 202 与 `accepted` 响应）；每个样本生成独立事件（`Protocol=prometheus-scrape|prometheus-remote-write`、`Metadata.format=prometheus_text|prometheus_remote_write`、`StableEventID` 幂等键、字段 `time/source/prometheus.metric/prometheus.labels/prometheus.value` 及 `scrape_time/target` 或 `write_time/remote_addr`，带样本时间戳时附 `prometheus.timestamp_ms` 且 `time` 取样本时间，非有限值以文本落库）；新增 `SourceTypePrometheus="prometheus"`（来源可信度 0.8），两插件支持配置热更新重启且非法配置保留原配置；Compose 启用 `prometheus_write` 容器内 `:19091` 本地演示令牌（不对外发布端口）。单测覆盖文本解析/转义/特殊值/非法行号/超长行、Remote Write 解码/上限/重复标签/错误 wire type、抓取插件字段/重试恢复/拒绝重定向/正文超限/热更新/停止、写入插件鉴权/状态码/字段/热更新/停止、配置默认与非法值、主程序装配与令牌必填、Prometheus 标准化；Remote Write v2/原生直方图、Prometheus 查询与规则评估、TLS 终结/写入背压吞吐与真实 Prometheus 跨版本联调纳入 M6 生产级验收。
- **SNMP v3 USM authNoPriv/authPriv 支持（FR-ING-01、§5.1/§5.3）**：数据面 `internal/ingest/snmp` 新增 `ParseTrapSecured` 与 `usm.go`：v1/v2c 按常量时间比对团体字；v3 支持 noAuthNoPriv（用户名常量时间比对）、authNoPriv 与 authPriv，USM 口令按 RFC 3414 §2.6 1MiB 扩展与权威引擎 ID 本地化（MD5/SHA 密钥已用 RFC 3414 A.3 向量验证），认证支持 HMAC-MD5-96/HMAC-SHA-96/HMAC-SHA-256-192/HMAC-SHA-512-384（authParams 清零重算 HMAC 常量时间比对），AES-128-CFB 加密按 RFC 3826（密钥取认证协议哈希本地化截断 16 字节、IV=engineBoots+engineTime+8 字节 salt）解密 ScopedPDU；配置认证/加密口令后拒绝降级报文与缺认证加密报文、非法参数长度与错误口令/用户/协议/篡改均拒绝；新增 `USMClock` 按权威引擎 ID 维护 150 秒时间窗缓存（boots 不回退、engineTime ±150 秒）供插件丢弃重放/越窗报文；插件新增 `v3AuthProtocol/v3AuthPassphrase/v3PrivProtocol/v3PrivPassphrase` 配置（认证口令 8–128 字符且要求 `v3User`，加密口令依赖认证口令，非法协议/长度/依赖缺失启动 fail-closed），新增 `INGEST_SNMP_V3_AUTH_PROTOCOL/AUTH_PASS/PRIV_PROTOCOL/PRIV_PASS` 环境变量并接入主程序；口令/认证上下文不写入事件字段或日志。单测覆盖 RFC 3414 密钥向量、四档认证协议 authNoPriv 往返与错误凭据/协议/篡改拒绝、SHA256+AES authPriv 往返与降级/错误加密口令/非法参数拒绝、v2c 团体字、USM 时间窗与插件 authPriv 收发/重放丢弃/热更新；DES/3DES 等其他加密档位、SET/GET 主动轮询、MIB 加载与真实设备联调纳入 M6 生产级验收。
- **OpenTelemetry OTLP/HTTP JSON 兼容接入（FR-ING-03、§5.1/§5.3）**：数据面新增 `internal/ingest/otel` 解析 OTLP/HTTP JSON：`DecodeLogs`/`DecodeMetrics` 与 `LogEvents`/`MetricEvents` 兼容 proto3 JSON 的 uint64/int64 字符串或数字、double 特殊值（`NaN`/`Infinity`/`-Infinity`）与 AnyValue 字符串/布尔/整数/浮点/数组/键值列表/字节，拒绝空/截断/尾随多值 JSON 与非法数值；日志每条 LogRecord 输出 `time/message/otel.body/severity_*/attributes/resource/scope/trace_id/span_id/event_name`，指标每个数据点输出 `otel.metric/unit/description/kind/value/temporality/monotonic/start_time` 及 histogram/summary/exponential_histogram 专用计数/桶/分位字段，资源与数据点属性按 `host.name/host.ip/host.mac/user.name/device.sysname` 映射标准化身份候选，来源优先属性主机/服务名否则远端 IP；新增内置 `otel_http` 插件（`INGEST_OTEL_ADDR/TOKEN/MAX_BODY_BYTES/SOURCE_ID`，`addr` 非空时启用且缺少 `INGEST_OTEL_TOKEN` 启动 fail-closed；提供 `POST /v1/logs` 与 `POST /v1/metrics`，`/v1/traces` 404；Bearer/`X-OTel-Token` 常量时间校验，仅 `application/json`（Protobuf 415），405/401/415/413/422/503 映射，成功 200 `{}`；配置热更新重启且失败保留原配置）与 Compose 本地演示容器内 `:4318`；新增 `SourceTypeOTel="otel"`（来源可信度 0.8），事件 `Protocol=otlp-http`、`Metadata.format=otlp_json`、`Metadata.signal=logs|metrics`、`StableEventID` 幂等键，非有限浮点以文本保留。单测覆盖日志/指标解析、AnyValue 与特殊值、身份与来源映射、各类指标转换、非法报文拒绝、插件鉴权/状态码/热更新/停止、配置默认与非法值 fail-closed、主程序令牌必填与标准化；OTLP/gRPC、OTLP/HTTP Protobuf、traces 与 TLS 终结/真实 Collector 联调纳入 M6 生产级验收。
- **InfluxDB 行协议 HTTP 兼容接入（FR-ING-03、§5.1/§5.3）**：数据面新增 `internal/ingest/influx` 解析 `measurement[,tag=value...] field=value[,field...] [timestamp]`：支持测量/标签/字段键转义与字符串字段引号转义、布尔/整数 `i`/无符号 `u`/浮点（`NaN`/`Inf`/`-Inf` 文本保留）、`precision` `ns/us/ms/s/m/h` 及 v1 别名换算（溢出拒绝、缺失时间回落接收时间），校验测量名/标签/字段/字符串/行数/行长上限并拒绝重复标签/字段、空值、缺字段段、非法数值/时间戳与尾随数据；新增内置 `influx_write` 插件（`INGEST_INFLUX_ADDR/PATH/TOKEN/MAX_BODY_BYTES/SOURCE_ID`，`addr` 非空时启用且缺少 `INGEST_INFLUX_TOKEN` 启动 fail-closed；兼容配置路径与 `/write`、`/api/v2/write`，仅 POST，Bearer/`Token`/`X-Influx-Token` 常量时间校验，405/401/413/422/503 映射，成功 204，配置热更新重启且失败保留原配置）与 Compose 本地演示容器内 `:19093`；每个数据点生成事件（`Protocol=influx-http`、`Metadata.format=influx_line`、`Metadata.precision`、`StableEventID` 幂等键、字段 `time/influx.measurement/influx.fields/influx.tags` 与查询参数 `influx.bucket/org/database`，标签 `host/hostname/sysname/ip/mac/account` 映射标准化身份候选，来源优先标签主机/系统名否则远端 IP/`sourceId`）；新增 `SourceTypeInflux="influx"`（来源可信度 0.8）。单测覆盖行协议类型/转义/精度/特殊值/非法与上限拒绝、插件鉴权/标准路径/查询参数/身份映射/热更新/停止、配置默认与非法值 fail-closed、主程序令牌必填与标准化；Influx 查询/压缩批处理、gzip 请求体与真实 Telegraf/Vector 多版本联调纳入 M6 生产级验收。
- **Fluentd Forward v1 协议 TCP 兼容接入（FR-ING-03、§5.1/§5.3）**：数据面新增 `internal/ingest/fluent`：msgpack 流式解码器（nil/bool/整数/无符号/浮点/字符串/bin/array/map/ext，限制嵌套深度 32、集合 65536、字符串/二进制 4MiB、单帧字节上限，拒绝非字符串 map key、截断、尾随字节与不支持 marker），`DecodeFrame` 解析 Message/Forward/PackedForward/CompressedPackedForward（gzip 解压上限 16MiB），支持整数/浮点/EventTime 扩展时间、单帧条目上限 10000、`option.chunk` 回写 `{"ack": chunk}`（`EncodeAck`），记录值递归清洗（bin→base64、ext→0x 十六进制、非有限浮点→文本）；新增内置 `fluent_forward` 插件（`INGEST_FLUENT_TCP_ADDR/SOURCE_ID/MAX_FRAME_BYTES/READ_TIMEOUT`，TCP 监听、多连接并发、单帧超时、畸形/超限帧断开并限频日志、配置热更新重启且失败保留原配置）与 Compose 本地演示容器内 `:24224`；每个条目生成事件（记录扁平化并补 `time/fluent.tag/fluent.mode/source`，原记录 `time` 保留至 `fluent.record_time`，`host` 映射 `hostname`，`Protocol=fluent-forward`、`Metadata.format=fluent_forward/tag/mode`、`StableEventID` 幂等键）；新增 `SourceTypeFluent="fluent"`（来源可信度 0.8）。单测覆盖 msgpack 全类型/流式/错误与上限、ack 编码、四种 Forward 帧与时间格式/清洗/非法帧拒绝、插件 TCP 收发与 ack、畸形与超限断开、热更新/优雅停止、配置默认与非法值拒绝、主程序装配与标准化；TLS 接入、旧版协议、背压窗口与真实 Fluentd/Vector/Logstash 多版本联调纳入 M6 生产级验收。
- **Beats/Lumberjack v2 协议 TCP 兼容接入（FR-ING-05/03、§5.1/§5.3）**：数据面新增 `internal/ingest/beats` 解析 Lumberjack v2 帧：`W` 窗口握手、`D` 键值对帧（键 ≤256/值 ≤1MiB/对数 ≤256，拒绝空键/重复键/截断）、`J` JSON 对象帧（拒绝非对象/尾随/空对象）、`C` zlib 压缩帧（解压上限 16MiB，自动识别 JSON 对象或键值对），`EncodeAck` 回写服务端 ACK（`'2','A'+序号`）；新增内置 `beats` 插件（`INGEST_BEATS_TCP_ADDR/SOURCE_ID/MAX_FRAME_BYTES/READ_TIMEOUT`，TCP 监听、多连接并发、单帧超时、畸形/超限帧断开并限频日志、配置热更新重启且失败保留原配置）与 Compose 本地演示容器内 `:5044`；每个数据帧生成事件（记录字段保留并补 `time`（优先 `@timestamp`/`time`）、`beats.frame`，支持扁平点分键与嵌套对象身份映射 `host.name/device.sysname/host.ip/host.mac/user.name`，`source` 优先主机/系统名否则记录 source/agent/远端 IP/`sourceId`，`Protocol=beats-tcp`、`Metadata.format=beats_v2/frame/sequence`、`StableEventID` 幂等键）；新增 `SourceTypeBeats="beats"`（来源可信度 0.8）；Filebeat/Logstash 可直连 Beats 适配器，Zeek/Suricata 经既有适配器转发接入，AD/LDAP 目录与认证按 ADR-0006 由企业 IdP 联邦/组同步（平台不直连 AD）。单测覆盖 W/D/J/C 帧与压缩 JSON/键值对、ACK 编码、版本/类型/截断/重复键/非对象 JSON/非法 zlib/载荷与解压与对数上限拒绝、插件 TCP 收发与 ACK、畸形/超限断开、热更新/优雅停止、配置默认与非法值拒绝、主程序装配与标准化；TLS 接入、窗口批量 ACK 优化、跨版本 Filebeat/Logstash 真机联调与 Zeek/Suricata 旁路容器编排纳入 M6 生产级验收。
- **验证**：`cd data-plane && go vet ./... && go test -race -count=1 ./...` 全量 PASS（含新增 rulesync/配置同步/标准化映射热更新回滚/标准化错误策略与事件去重/接入协议处理器插件 SPI 与进程插件/HTTP Push Webhook 与 CEF/LEEF 解析/Prometheus 抓取与 Remote Write 接入/OpenTelemetry OTLP/HTTP JSON 接入/InfluxDB 行协议接入/Fluentd Forward v1 接入/Beats/Lumberjack v2 接入/SNMP v3 USM authNoPriv/authPriv/DHCPv4/DNS/RADIUS/SNMP/NetFlow+IPFIX+sFlow/TACACS+ 原生接入/按数据源独立限流/可配置 L3 脱敏策略/名单条目批量撤销/应急只读模式与单区域摘流/每日自动巡检报告/检测规则排序与超时/S3/live admission/Redis cache/规则热替换/策略覆盖/急停闸门/节点代理/告警维护窗口/数据源采集任务/设备人工合并拆分/设备画像属性写入与合并继承/设备配置快照与恢复/被动指纹分类与指纹库运营/终端生命周期与 IP 池/身份融合与冲突队列/限速动作与设备维度熔断测试）；`cd control-plane && mvn -B verify` 全量 PASS（含报表通道、告警配置、API Key、策略、急停、只读模式、单区域摘流、节点、告警维护窗口、租户/区域治理、配置版本、名单批量撤销、数据源采集任务、设备身份治理、设备画像摘要、配置快照、指纹库、IP 池与身份冲突单测/集成/契约测试）；`bash scripts/release/test-migrations.sh` PASS（13/30）；文档与门禁复跑结果见 [m3-acceptance.md](m3-acceptance.md) §2。
