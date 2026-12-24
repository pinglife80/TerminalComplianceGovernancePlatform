# 里程碑 3 Issue 清单（多区域运营与合规）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M3-001 |
| 版本 | V3.0 |
| 里程碑 | M3：多区域与自治、名单高级能力、审计归档、报表、准入联动（对应系统设计 R2），并补齐 M2 收口后识别的 R1/M3 门户运营页面缺口（M3-11、M3-12） |
| 当前状态 | **active**（2026-12-23 启动；开发态先行：M3-01～M3-10、M3-12 按系统设计/规范/契约在开发与本地/专用测试环境推进，外部 3 区域环境、对象存储/WORM、现网 NAC、1 万终端负载等不再阻塞功能开发；安全、数据主权、性能、HA 与现场集成等生产级要求不降低，统一在 M3-10 收尾专项与 M4-08 目标环境验收；M3-11 已完成） |
| 当前事实基线 | M2 代码验证基线 `main@a94ea85`（可执行代码等价正式 Release v0.6.1 `main@6ec88e3`），验收证据见 [m2-acceptance.md](m2-acceptance.md)；M1 已冻结（代码验证基线 `main@1787fb2`，边界见 [final-acceptance.md](final-acceptance.md)、[staging-k3s.md](staging-k3s.md)）；M3 已启动（活跃里程碑） |
| 目标 | 3 区域 / 1 万终端规模下，区域可断网自治 72 小时并完成对账，审计可归档追溯，关键能力具备准入联动与运营报表；同步补齐动作审批、告警生命周期、OIDC 登录/会话及 M3 治理运营页面，使门户与已验收的 M2 后端能力一致 |
| 依赖决策 | D1–D8 已关闭（见 [决策清单](decision-list.md)）；D4 新增设备档位按支持矩阵另行验收，D5 决定 WORM 归档口径，D7 联邦下推在 M3 落地，D8 按触发条件复核 |
| 参考基线 | [roadmap.md](roadmap.md)；系统设计 V1.4 §3.5、§5.12、§6.5、§7.5、§8.6、§10.3、§14.1；[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) §3.6；playbook V2.0 |
| 来源说明 | 本清单承接原 V0.3《里程碑 2 Issue 清单（多区域与合规运营）》中的 R2 内容；M2 已重新基线化为 R1 产品化与单区域试点，旧编号映射见 §9；M3-11/M3-12 为 M2 收口后前端缺口 Issue 提案（2026-12-23） |
| 修订记录 | 2026-12-23 V1.0 建立 M3 规划稿；2026-12-23 V1.1 同步 M2 验收通过并归档（`main@a94ea85`，[m2-acceptance.md](m2-acceptance.md)），M3 保持 planned 待入口条件满足后进入 active；2026-12-23 V1.2 新增 M3-11/M3-12 门户运营页面缺口 Issue 提案，并同步支持矩阵与路线图；2026-12-23 V1.3 M3 进入 active（W0 + M3-11 先行），创建 M3-01～M3-10 Issue 并关联 M3 Milestone，外部阻塞项标 `status:blocked`；2026-12-23 V1.4 M3 开发态再基线：功能与契约在开发/本地测试环境先行，外部环境不再阻塞开发，生产级验收在 M3-10/M4-08 专项收口，不降低安全/数据主权/性能标准；2026-12-23 V1.5 M3-01～M3-05 开发态实现与本地验证进展补充（本地多区域渲染与路由、自治对账与 72h 确定性演练、灰度/定时、名单高级能力、联邦查询下推），目标环境生产级验收仍保持待完成；2026-12-24 V1.6 M3-12 开发态进展补充：规则治理页接入灰度/定时/生效窗口/PAUSED，新增名单管理、区域态势/联邦聚合、区域自治对账页面与控制面名单/自治 BFF 及 OpenAPI 契约，Compose 开发态启用 `LISTS_ENABLED/AUTONOMY_ENABLED`；报表/订阅与用户权限管理页面仍待 M3-08 与后端 API/IdP 豁免结论；2026-12-24 V1.7 M3-07 审计归档开发态进展补充：数据面归档/校验/WORM 替身/每日根哈希锚定/有界失败缓冲与告警、控制面锚点连续性校验与归档 BFF/审计导出，迁移 V13/V4 同步 Helm，Compose 开发态启用 `AUDIT_ARCHIVE_ENABLED`；目标对象存储/WORM 桶与到期删除审批仍归 M3-10/M4-08；2026-12-24 V1.8 M3-08 报表与订阅开发态进展补充：数据面只读 RLS 聚合报表与 V14 规则维度处置归属，控制面报表 BFF、区域对比聚合快照、导出水印签名、订阅定时投递/失败重试/审计告警与迁移 V5，前端 `/reports` 页面及 Playwright/axe 回归；C4/容量、生产投递渠道与误报闭环仍归 M3-09/M3-10/M4-08；2026-12-24 V1.9 M3-06 准入联动开发态进展补充：数据面 `internal/admission` 协议替身（802.1X/MAB/Portal 事件、RFC 5176 RADIUS CoA/Disconnect、DHCPv4 强制/FORCERENEW）、隔离 VLAN 与恢复路径回读、编排审批/生效窗口/幂等/补偿与审计告警，控制面准入 BFF 与 OpenAPI 契约、Compose/本地 Helm 配置；现网 RADIUS/DHCP/802.1X 对接与目标环境验证仍归 M3-10/M4-08；2026-12-24 V2.0 M3-09 开发态进展补充：10,000 终端稳态+3 倍突发合成负载脚本与阶段统计/门槛分析、四类混沌故障注入脚本（区域断网、Kafka、PostgreSQL 重启恢复、WORM 故障）与实测证据，完整 24h/目标环境验收仍归 M3-10；2026-12-24 V2.1 补齐 M3-09 最终实测（10,000 终端稳态+3 倍突发 13,000/13,000 零丢失、四类混沌含控制面数据库恢复断言全部 PASS、Syslog UDP 突发队列整改）与 M3-10 开发态验收预检报告（[m3-acceptance.md](m3-acceptance.md)）；正式验收硬指标与目标环境专项仍待执行，M3 保持 active；2026-12-24 V2.2 M3-12 开发态补齐用户与权限管理只读页 `/access` 与控制面 `GET /api/v1/auth/access`（`access:read` 仅 ADMIN，IdP 组映射只读角色矩阵/组映射，不提供用户 CRUD/口令存储）；正式 IdP 组映射豁免评审与目标环境 OIDC 现场联调仍待收口确认；2026-12-24 V2.3 落地 M3-09 复盘可靠性整改：Syslog UDP 队列指标/限频压力告警、控制面归档长超时客户端与数据库连接池 validation-timeout，均补回归测试；2026-12-24 V2.4 可靠性整改后按 `hash_scope=code-paths` 工作区哈希 `10c966de1168420b` 重跑性能基线（run `20261224042337-2441392`）与混沌演练（run `20261224043543-2570013`）均 PASS，性能与混沌证据绑定同一代码工作区快照并同步验收预检报告；2026-12-24 V2.5 补齐 M3-04 名单 PostgreSQL 持久化 Store 与 `V15__lists_persistence_rls.sql` 迁移（`POSTGRES_DSN` 时持久化名单/条目密文/区域封装 DEK/导入回执），新增 `TestPostgresStoreLifecycleAndRLSIsolation` 集成测试与 Compose 重启持久化冒烟；目标 KMS/多 KEK 与真实跨域/审计链现场仍归 M3-10/M4-08；2026-12-24 V2.6 M3-04 名单变更审计接入区域 `audit_record` 哈希链（`lists.NewPostgresAuditLog`，复用 `regionaudit.Writer` 与 `/api/v1/audit-records:verify`），新增 `TestPostgresAuditLogPersistsRegionalChain`（明文/篡改/跨租户）与 Compose 审计链冒烟；目标环境 KMS/多 KEK、真实跨域与跨域审计链联合验证仍归 M3-10/M4-08；2026-12-24 V2.7 M3-04/M3-05 改动后按 `hash_scope=code-paths` 工作区哈希 `bf87f63d4a129872` 重跑 M3-09 性能基线（run `20261224045940-2724204`）与混沌演练（run `20261224051147-2858775`）均 PASS，证据重新绑定当前代码快照；2026-12-24 V2.8 M3-04 补充 `LISTS_REGION_KEY_IDS` 区域 KEK 多映射配置（UUID/keyId 校验 fail-closed、显式映射>默认>regionId 回退、与 `LISTS_REGION_KEY_ID` 互斥），补 `TestParseRegionKeyIDs`/`TestServiceRegionKeyMappingAndFallback`/`TestLoadListsRegionKeyIDs`；目标环境 Vault/KMS 密钥域现场仍归 M3-10/M4-08；改动后按 `hash_scope=code-paths` 新哈希 `293cd3c4fb875f8a` 重跑 M3-09 性能基线（run `20261224051613-2893777`）与混沌演练（run `20261224053116-3049157`）均 PASS；在 [m3-acceptance.md](m3-acceptance.md) §4.1 建立 #254 收尾检查清单与 M4 启动前冻结输入（逐项待外部资源勾选）；2026-12-24 V3.0 M3-07 到期删除审批与删除证明（V16、WORM 删除证明、热链检查点续验、`audit:archive:delete` BFF）、M3-08 独立误报标记闭环 UC-05（V17、复核/样例/改进项、名单误命中动态解封、区域审计链 `false_positive.marked`、控制面 `false_positive:read/write` BFF、`false-positives.yaml`、报表误报率独立标记口径、前端 `/compliance-results` 标记与闭环列表）开发态实现与本地验证完成；目标 WORM 桶/审批流/通知渠道/外部样例库与生产联调仍归 M3-10/M4-08 收尾专项；2026-12-24 V3.1 M3-07/M3-08 改动后按 `hash_scope=code-paths` 新哈希 `a296cb8e3071cbbf` 重跑 M3-09：性能基线 run `20261224103704-309791` PASS（检测 P95 5598.94ms/P99 8379.349ms、处置 P95 392.144ms、突发后排空 9645ms、Syslog 丢弃 0）、四类混沌 run `20261224104906-447170` PASS，并同步 perf-m3-baseline.md/runbook §3.6.1/m3-acceptance.md/README；2026-12-24 V3.2 补齐 M3-06 准入状态持久化（数据面 `V18__admission_state.sql` + `admission.PostgresStateStore` 按租户/区域 RLS 恢复会话/事件幂等/DHCP 模拟租约与阻断/预快照，`TestAdmissionStatePersistsAcrossRestart`、PG 集成 `TestPostgresStateStorePersistsAndIsolates`、Compose 重启会话与 eventId 幂等冒烟通过，`test-migrations.sh` 5/18）与 M3-07 门户 `/audit` 归档/校验/删除证明/立即归档/到期删除审批/审计导出面板（权限、审批编号与用途、幂等/CSRF、单测与 Playwright states/axe 72 passed）；全量门禁（`make verify-strict`、`check_docs`、`contract_check --strict`、`helm lint`、`test-migrations.sh`、PG 集成）通过；改动后按 `hash_scope=code-paths` 新哈希 `e8ebc00133094d8c` 重跑 M3-09：性能 run `20261224111447-600884` PASS（检测 P95 5730.38ms/P99 8289.18ms、处置 P95 363.98ms、突发后排空 9046ms、Syslog 丢弃 0）、四类混沌 run `20261224112753-748514` PASS，同步文档与证据；生产级联调仍留 M3-10/M4-08 收尾阶段；2026-12-24 V3.3 补齐 M3-02 自治运行态持久化（`FileStateStore` 恢复离线计数/告警标记/最近报告/冲突队列含已确认项、`NewFileOfflineBuffer` 持久化离线缓冲、`TestAutonomyRuntimeStatePersistsAcrossRestart`/`TestFileOfflineBufferPersistsAcrossRestart`）与差异 CSV 导出全链路（数据面 `GET /api/v1/autonomy/diff` + 控制面 `GET /api/v1/regions/{regionId}/autonomy/diff` + `/autonomy`「导出差异 CSV」+ `autonomy.diff.export` 审计 + OpenAPI/单测/集成/Playwright），并补齐 `/audit` 区域根哈希锚点连续性面板（`audit:region-anchors`）；全量门禁（`make verify-strict`：前端 94 tests、控制面 300 tests、数据面/算法、契约 strict；`check_docs`；`test-migrations` 5/18；Playwright states 72 passed）通过；改动后按 `hash_scope=code-paths` 新哈希 `b9533b78450af972` 重跑 M3-09：性能 run `20261224114626-859015` PASS（检测 P95 5182.7ms/P99 7381.238ms、处置 P95 363.436ms、突发后排空 7955ms、Syslog 丢弃 0）、四类混沌 run `20261224120006-1009998` PASS，同步 perf-m3-baseline.md/runbook §3.6.1/§4.3/§4.7/m3-acceptance.md/README；生产级验证仍留收尾阶段；2026-12-24 V3.4 完成 PR #260/#263 合并后证据再基线：在干净 `main@5705f9a07e8c7504614f34f332c3e1f213134e23` 复跑全量门禁（`make verify-strict` PASS）与 M3-09 性能/混沌——性能 run `20261224143211-1745389` PASS（检测 P95 5487.63ms/P99 8347.256ms、处置 P95 395.02ms、突发后排空 9367ms、Syslog 丢弃 0）、四类混沌 run `20261224144438-1881397` PASS，均绑定 `worktree_dirty=0`；同步 m3-acceptance.md/perf-m3-baseline.md/runbook §3.6.1/README/roadmap；新增 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)（T1～T10 目标环境执行步骤、证据目录模板、owner/窗口登记与实现缺口提示），目标环境生产验证仍留收尾阶段 |

## 1. 里程碑验收标准

> 本清单为 M3 规划，尚未启动验收。M3 只能在 M2 通过 [roadmap.md](roadmap.md) §6 门禁并归档后进入 active；所有条目在满足退出条件、附当前代码基线 SHA、可重复命令与原始证据前保持未勾选。外部未就绪项不得作为已完成依据。开发阶段可按“功能实现与契约先行”使用本地/专用测试环境、协议模拟器与测试替身；生产级安全、数据主权、性能、HA、WORM 与现网集成要求不降低，统一在 M3-10 收尾专项与 M4-08 目标环境验收中验证。开发态逐项预检、命令证据与目标环境待执行清单见 [m3-acceptance.md](m3-acceptance.md)。

- [ ] 3 个区域完成独立部署（M3-01），中心控制面在 1 万终端规模下满足系统设计 §10.3 性能门槛（系统设计 §14.1）。
  - 证据：3 区域部署清单、配置差异、回滚步骤、容量模型与 P95/P99 数据。
- [ ] 区域断网自治 ≥72 小时，恢复后 5 分钟内完成对账，连续 3 次对账失败触发升级告警（M3-02，NFR-AVL-02、§E.2）。
  - 证据：断网演练记录、对账差异报告与告警证据。
- [ ] 全量/增量/灰度/定时下发与自动暂停可用，灰度比例可配置（M3-03，FR-GOV-05、§5.5）。
- [ ] 名单高级能力可用：10 万条目布隆过滤、批量导入、自动拉黑/解封、跨域信封加密与生效窗口（M3-04，FR-POL-03~06）。
- [ ] 联邦查询支持下推，仅返回聚合结果、明细不出域，越权与跨租户仍被拒绝并审计（M3-05，FR-GOV-07、D7）。
- [ ] 准入联动打通 802.1X/MAB/Portal、RADIUS CoA 与 DHCP 强制（M3-06，FR-ENF-06、§6.5）。
- [ ] 审计归档完成冷热分层、WORM 3 年与根哈希锚定，留存/脱敏/跨境验证通过（M3-07，FR-AUD-04、§5.9、§7.5、§8.6）。
- [ ] 运营报表与订阅可用，可按租户/区域/规则维度出具，口径与审计一致（M3-08，FR-RPT-01/02）。
- [ ] 1 万终端稳态、3 倍突发、24 小时稳定性、故障注入与混沌演练达到系统设计 §10.3、§12 与 NFR 目标（M3-09）。
- [ ] 功能 P0 清零；无未处理高危漏洞；审计与文档齐备；完成 M3 验收报告与复盘（M3-10）。
- [ ] R1/M3 门户运营页面缺口补齐：动作审批、告警生命周期、OIDC 登录/会话页面完成（M3-11）；策略/灰度、名单、联邦聚合、报表与用户权限管理页面随对应后端能力交付并完成权限/脱敏/无障碍回归（M3-12，FR-POR-01）。

**M3 不做**：行为基线与模型灰度、合规标准库、SLO 与错误预算完整化、10 万终端与 50,000 EPS 压测、门户品牌定制、实时推送与国际化、成本优化——均属 R3/M4（系统设计 §3.5、§14.1）。正式等保测评与外部渗透不在计划内，仅在 D8 触发条件满足时启动。

## 2. 依赖关系与波次

| 波次 | Issue | 说明 |
|---|---|---|
| W0 环境与验收准备 | 外部资源计划（不阻塞开发） | 3 区域集群、对象存储、现网 NAC、1 万终端负载与脱敏口径用于本地/测试替身方案与收尾专项计划；M2 生产底座已验收 |
| W1 多区域与自治 | M3-01、M3-02 | 功能与契约在本地/专用测试集群或预发布环境先行实现与验证（中心 + 3 区域命名空间/多集群模拟），真实目标环境复验归 M4-08/M3-10 专项 |
| W2 治理与准入 | M3-03、M3-04、M3-05、M3-06 | 可与 W1 并行开展接口、数据模型与单区域/模拟器实现，多区域集成验收依赖 W1；准入联动使用协议模拟器/NAC 测试替身先行 |
| W3 审计与报表 | M3-07、M3-08 | 实现冷热分层、WORM 抽象、报表与订阅口径，使用本地 S3(Object Lock)/文件系统替身与投递替身；目标对象存储验收归收尾专项 |
| W4 演练与收口 | M3-09、M3-10、M3-11、M3-12 | M3-09 先建设合成负载与故障注入脚本/短时本地基线，24h/72h/混沌完整演练在收尾专项窗口执行；M3-10 汇总功能与生产级专项验收；M3-11 已完成；M3-12 随 W2/W3 后端 API 分步接入 |

## 3. Issue 列表

### M3-01 多区域部署与中心-区域形态

| 项 | 内容 |
|---|---|
| 关联 Issue | [#245](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/245)（开发态先行：本地/专用测试集群模拟中心+3 区域；真实 3 区域环境复验归 M4-08/M3-10 专项） |
| 标签 | `type:feature` `area:deploy` `p:0` `risk:high` |
| 依赖 | M2 验收通过；3 区域集群与网络访问方式 |
| 对应规范 | 系统设计 §11、§14.1；数据库规范；ADR-0005、ADR-0007 |
| 不做范围 | 不做跨区域明细查询（见 M3-05）；不重复验证 M2 已完成的单区域功能与代码路径；目标生产环境单区域基线由 M4-08 承接 |

**验收标准**

- [ ] 3 个区域可独立部署，中心控制面按 20 区域/200 万终端估算容量并验证多区域路由、鉴权与数据隔离。
- [ ] 部署清单、配置差异与回滚步骤入库，重复部署幂等；不可变镜像、迁移隔离、NetworkPolicy 与跨域仅放行控制/事件通道的证据完整。
- [ ] 中心与区域容量、存储、连接池与网络带宽余量满足 §10.3；不将单区域结果外推为多区域已验收。
- [ ] 开发阶段使用本地/专用测试集群（中心 + 3 区域命名空间/多集群）完成部署、路由、隔离与回滚验证；真实 3 区域网络与目标环境专项验收归 M4-08/M3-10，不阻塞实现。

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

> **开发态进展（2026-12-23，2026-12-24 补齐运行态持久化与差异导出）**：数据面 `internal/autonomy` 已实现 5 分钟周期对账调度、缓存快照、离线事件缓冲/幂等补传、连续 3 次失败仅一次升级告警、冲突人工确认、差异 CSV 导出与内部 HTTP 端点（`AUTONOMY_ENABLED` 接线、区域审计哈希链适配），runbook §4.3；`go test -race -count=1 -v ./internal/autonomy/...` 含本地确定性 72 小时断网演练与 5 分钟内恢复对账（`TestOfflineAutonomyDrill72Hours`）。2026-12-24 补齐：新增 `FileStateStore`（`AUTONOMY_SNAPSHOT_DIR` 下 `*.state.json`，0600 原子写）持久化离线计数、`offlineSince`、告警标记、最近报告与冲突队列（含已确认项），数据面重启后连续失败计数与告警只触发一次、冲突不重复入队、人工确认幂等保持（`TestAutonomyRuntimeStatePersistsAcrossRestart`）；新增 `NewFileOfflineBuffer` 持久化离线事件缓冲（`offline-buffer.json`，0600；`TestFileOfflineBufferPersistsAcrossRestart`），`main.go` 已接线；差异导出全链路补齐：数据面 `GET /api/v1/autonomy/diff` 返回 `text/csv` 附件并写 `autonomy.diff.export` 审计（`TestAutonomyHandlerExportsDiffCSV`），控制面 `GET /api/v1/regions/{regionId}/autonomy/diff`（`rule:read`，跨区域 403/DENY，写 `autonomy.diff.export` 审计）、`contracts/openapi/autonomy.yaml`、前端 `/autonomy`「导出差异 CSV」按钮与单测/Playwright 覆盖。目标环境真实 72 小时演练、Outbox/审计跨域完整性与 3 区域联合验收归 M3-10/M4-08。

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

> **开发态进展（2026-12-23）**：`RolloutMode`（FULL/INCREMENTAL/CANARY/SCHEDULED）、`canaryPercent`、生效窗口、`PAUSED` 状态、灰度/增量 ACK FAILED 自动暂停与 `rule.release.paused` 审计已落地；V3 迁移、`contracts/openapi/rules.yaml`、前端状态映射同步；`RuleReleaseRolloutTest` 等覆盖四模式、校验、审批/幂等/回滚不绕过、持久化与自动暂停。跨区域真实灰度编排与外部告警通道归 M3-10/M4-08。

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

> **开发态进展（2026-12-23）**：数据面 `internal/lists` 已实现四类匹配、默认 10 万条目布隆过滤、CSV/TSV/JSON/XLSX 批量导入与 `CREATE/UPDATE/SKIP` 逐行错误回执、生效窗口/到期回收、自动拉黑/动态解封、按名单版本 DEK + 目标区域 KEK 封装的跨域信封加密与 DEK 轮换历史可读、哈希链审计与内部 HTTP 端点；V12 迁移（含 RLS，已同步 Helm）与 `contracts/openapi/lists.yaml` 入库。2026-12-24 补齐 PostgreSQL 持久化：`lists.PostgresStore` 覆盖全部 Store 方法（事务内设置 `tcgp.tenant_id`/`tcgp.region_id`，条目仅落库 `value_cipher`/`value_hmac`，区域封装 DEK 与导入回执 JSON 持久化，冲突映射 `ErrConflict`）；新增 `V15__lists_persistence_rls.sql` 并同步 Helm 与 `test-migrations.sh`（5/15）：`list`/`list_import_report` 读取按租户隔离、写入要求归属区域与会话区域一致，`list_entry`/`list_version_key` 保持严格区域隔离；`main.go` 在配置 `POSTGRES_DSN` 时自动启用 PostgreSQL Store（无 DSN 时保留进程内 Store），本地 Compose 名单数据面重启后保留。新增 `TestPostgresStoreLifecycleAndRLSIsolation`（`TEST_POSTGRES_DSN`，非超级用户 `NOBYPASSRLS` + FORCE RLS）覆盖持久化重载、跨区域目标匹配、DEK 轮换、导入回执、到期回收、冲突/跨租户隔离与 RLS 42501 反例；本地 Compose 完成创建→重启→读取持久化冒烟。2026-12-24 进一步接入区域审计哈希链：`lists.NewPostgresAuditLog` 在 `POSTGRES_DSN` 时启用，名单变更经 `regionaudit.Writer` 追加到 `audit_record`（链域 `region:<regionId>`，详情仅计数/ID/状态与脱敏原因，不含 L3 明文），`List` 按租户/区域与 `list.%` 动作查询、`Verify` 用 `regionaudit.Hash` 重算校验序号/前序哈希/内容，兼容 `/api/v1/audit-records:verify`；新增 `TestPostgresAuditLogPersistsRegionalChain` 覆盖 5 类动作落链、无明文、校验通过、跨租户不可见与篡改检测，并在本地 Compose 冒烟验证名单操作写入 `audit_record` 且校验 `valid=true`（length=10）。2026-12-24 补充区域 KEK 多映射配置：新增 `LISTS_REGION_KEY_IDS`（`regionId=keyId;...`，`lists.ParseRegionKeyIDs` 校验 UUID/keyId 字符与长度、重复与非法配置 fail-closed；`lists.RegionKeyResolver` 按显式映射 > `LISTS_REGION_KEY_ID` 默认 > `regionId` 回退解析，且与 `LISTS_REGION_KEY_ID` 互斥；`TestParseRegionKeyIDs`、`TestServiceRegionKeyMappingAndFallback`、`TestLoadListsRegionKeyIDs` 覆盖映射优先级/回退/跨区域匹配）。本地 Compose 控制面 BFF 真实链路冒烟（带 `Idempotency-Key` 经 `18080` 创建名单、批量/导入含重复行错误回执、查询）验证写入 PostgreSQL 且区域审计链校验 `valid=true`（length=13）。未完成项：目标环境 Vault/KMS 密钥域接入与真实多 KEK 轮换现场、真实跨域信封传输与目标环境跨域审计链联合验证归 M3-10/M4-08 专项，不降低门槛。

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

> **开发态进展（2026-12-23）**：数据面 `internal/federation` 下推聚合（只读事务 + RLS、无明细字段、403/422/503/504）与 `POST /api/v1/federation/query` 路由、控制面 `POST /api/v1/regions/{regionId}/query`（权限校验、审计、超时/失败映射）、`contracts/openapi/federation.yaml` 已落地；`go test -race ./internal/federation/...` 与控制面测试通过，PostgreSQL RLS 聚合集成测试需 `TEST_POSTGRES_DSN` 时运行（未提供自动跳过），runbook §4.5。目标环境 RLS 账号隔离与多区域容量验收归 M3-10/M4-08。

### M3-06 准入联动

| 项 | 内容 |
|---|---|
| 关联 Issue | [#250](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/250)（开发态先行：协议模拟器/NAC 测试替身；现网对接验收归 M4-08/M3-10 专项） |
| 标签 | `type:feature` `area:control` `p:0` `risk:high` |
| 依赖 | M2 验收通过；现网 RADIUS/DHCP/802.1X 对接环境 |
| 对应规范 | FR-ENF-06；系统设计 §6.5 |
| 不做范围 | 不建设身份源，不替代现网 NAC；不将实验环境结果外推为全现网覆盖 |

**验收标准**

- [ ] 802.1X/MAB/Portal 与 RADIUS CoA、DHCP 强制完成集成验证，隔离 VLAN 与恢复路径可回读。
- [ ] 准入失败与补偿路径有测试与告警，审计记录完整；高风险动作仍受审批、生效窗口与幂等约束。
- [ ] 对接地址、账号、变更窗口与回滚方式通过 Secret/运行手册管理，不写入代码或仓库。

> **开发态进展（2026-12-24）**：数据面新增 `internal/admission`：802.1X/MAB/Portal 准入事件（同 eventId 幂等、失败 REJECTED 并阻断 DHCP）、RFC 5176 RADIUS CoA/Disconnect UDP 协议编解码与 Request/Response Authenticator 校验、RFC 2131 DHCPv4 与 RFC 3203 FORCERENEW 强制（阻断 NAK/解阻断 ACK 与租约回读）、隔离 VLAN（授权 100/隔离 999）与恢复路径回读；通过 `enforcement.Adapter` 接入既有处置编排，`QUARANTINE/VLAN_MOVE` 走 CoA VLAN + DHCP 续约、`BLOCK/PORT_ISOLATE` 走 CoA Disconnect + DHCP 阻断，高风险动作仍受审批、双人复核、生效窗口与幂等约束，回读不一致触发编排补偿，部分失败/补偿失败/恢复失败写入 `admission.compensation`/`admission.enforce`/`admission.rollback`/`admission.restore` 审计并触发 `ADMISSION_AUTH_FAILED`、`ADMISSION_DHCP_FAILED`、`ADMISSION_ENFORCE_FAILED`、`ADMISSION_COMPENSATION_FAILED`、`ADMISSION_RESTORE_FAILED` 告警（不含 L3 明文/密钥）。控制面新增 `AdmissionController` 与 `DataPlaneClient` 准入方法（`GET /api/v1/admission/status`、`GET /api/v1/admission/sessions/{deviceIdHash}`、`POST /api/v1/admission/sessions/{deviceIdHash}:restore`、`POST /api/v1/admission/events`，沿用 `enforcement:read/execute` 与租户/区域范围校验）及 `contracts/openapi/admission.yaml`。配置 `ADMISSION_ENABLED/MODE/AUTHORIZED_VLAN/QUARANTINE_VLAN/NAS_ID/RADIUS_SECRET[_FILE]`，RADIUS 共享密钥仅通过 env/Secret 注入；Compose 与 `m3-local-region-data-plane.yaml` 已启用仅开发态协议替身配置。2026-12-24 补齐准入状态持久化：新增 `V18__admission_state.sql`（`admission_state(tenant_id, region_id, state jsonb)` 按租户/区域 RLS 隔离，仅保存会话/事件幂等结果/DHCP 模拟租约与阻断/预快照/处置映射等元数据，不保存 RADIUS 密钥与客户端临时 UDP 地址），数据面 `admission.PostgresStateStore`（事务内设置 `tcgp.tenant_id`/`tcgp.region_id`）在服务启动时恢复状态、状态变更后 best-effort 落库，重启后会话、隔离 VLAN、DHCP 阻断/恢复与 `eventId` 幂等结果保持；`TestAdmissionStatePersistsAcrossRestart`（MemoryStateStore）与 `TestPostgresStateStorePersistsAndIsolates`（`TEST_POSTGRES_DSN`，非超级用户 `NOBYPASSRLS` + FORCE RLS，含跨租户不可见与无上下文查询被 RLS 拒绝）通过；`test-migrations.sh` 更新为 5/18；本地 Compose 完成「上报事件→重启数据面→回读会话仍 AUTHORIZED/VLAN 100→重放 eventId 返回 `replayed=true`」冒烟。未完成项：真实现网 RADIUS/DHCP/802.1X/NAC 地址与账号对接、认证源建设、变更窗口现场演练与目标环境回读/回滚验证归 M3-10/M4-08，不宣称生产准入已打通。验证见 runbook §4.9（`go test ./internal/admission/...`、控制面准入/契约测试、`contract_check --strict`、PG 集成测试、Compose 重启持久化冒烟）。（2026-12-24）

### M3-07 审计归档

| 项 | 内容 |
|---|---|
| 关联 Issue | [#251](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/251)（开发态先行：本地 S3 Object Lock/文件系统替身；目标对象存储/WORM 验收归 M4-08/M3-10 专项） |
| 标签 | `type:feature` `area:data` `area:security` `p:0` `risk:high` |
| 依赖 | M3-02、对象存储 |
| 对应规范 | FR-AUD-04；NFR-SEC-03；系统设计 §5.9、§7.5、§8.6；D5 |
| 不做范围 | 不做第三方司法取证服务集成；不把热数据 180 天与 WORM 3 年合并为单一口径 |

**验收标准**

- [ ] 审计在线热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）分层可用，归档可校验。
- [ ] 每日根哈希锚定与中心校验、区域链独立连续、序号与轮换边界通过验证；归档失败与对象存储不可用有界缓冲和告警。
- [ ] 留存、脱敏与跨境验证通过；审计查询、导出与解密权限受控，导出行为本身被审计并带水印/签名/审批。

> **开发态进展（2026-12-24）**：数据面新增 `internal/auditarchive`：按热保留期（默认 180 天）导出连续序号审计记录为带水印 `CSV_GZ` 归档对象，写入只追加只读、同校验和幂等的文件系统 WORM 替身与 `.manifest.json` 清单，回写 `audit_archive_index`（含校验和、保留 1/3 年与 `delete_after`）；每日校验热链并写入 WORM 根哈希锚点与 `audit_archive_anchor`，上报控制面 `POST /api/v1/audit:region-anchors`；归档/锚定/上报失败进入持久化有界 `pending.json` 缓冲（默认 100，超限告警 `AUDIT_ARCHIVE_BUFFER_FULL`）并写入 `AUDIT_ARCHIVE_FAILED`/`AUDIT_ANCHOR_REPORT_FAILED` 告警，下一次任务幂等重试；`/api/v1/audit-archives:verify` 校验热链、归档对象校验和/水印/记录哈希链与锚点连续性/热链匹配。控制面新增 `region_audit_anchor` 摘要索引、跨日连续性与回退/分叉校验（冲突 409、`audit.anchor.report` DENY 与 `AUDIT_ANCHOR_CONFLICT` 告警）、归档 BFF 代理（`audit:archives`、`audit:archives:run`、`audit:archives:verify`）与审计导出 `POST /api/v1/audit:export`（`audit:export`，要求 `approvalId`/`purpose`，返回水印、HMAC-SHA256 签名与链域根哈希，并写入 `audit.export` 审计；缺失签名密钥返回 503）。迁移 `data-plane/V13__audit_archive.sql`、`control-plane/V4__region_audit_anchor.sql` 已同步 Helm Chart 与 `test-migrations.sh`；Compose 开发态启用 `AUDIT_ARCHIVE_ENABLED`（文件系统 WORM 替身、5m 开发周期）。本轮补齐（2026-12-24）：到期删除审批与删除证明已按本地替身链路实现——新增数据面 `V16__audit_archive_deletion.sql`（`audit_archive_index.deleted_at/deletion_proof_id` 与 `audit_archive_deletion_proof` 索引，RLS 按租户/区域）、`internal/auditarchive/deletion.go` 与 `deletion_repository.go`（清理 `delete_after<=now` 归档对象与已归档超热保留期的链首连续前缀热记录，事务内复核热删除计数/检查点哈希，写不可变 WORM 删除证明对象 `audit-deletion-proof` 含归档哈希清单/热删除检查点/锚点快照；无到期内容返回 `executed=false`；热链从删除检查点续验；归档校验校验删除证明对象与索引一致、已删除归档由证明覆盖、锚点哈希可回退删除证明锚点快照）；数据面端点 `POST /api/v1/audit-archives:delete` 与 `GET /api/v1/audit-deletion-proofs`；控制面新增权限 `audit:archive:delete`（仅 ADMIN）与 `POST /api/v1/audit:archives:delete`（`approvalId`/`purpose` 必填，写 `audit.archive.delete` 审计）、`GET /api/v1/audit:deletion-proofs`，扩展 `contracts/openapi/audit.yaml`；单测（`TestDeleteExpiredApprovalProofAndVerification`、`TestDeletionHandlerValidationAndRole`）、PG 集成测试（V16、热删除检查点续验、归档删除证明）与控制面集成测试通过；`test-migrations.sh` 更新为 5/18（含 V18 准入状态持久化）。2026-12-24 补齐门户审计归档与导出面板：前端 `/audit` 新增聚合归档校验状态、归档清单、删除证明列表（`audit:read`）、立即归档（`audit:archive`，仅 ADMIN）、到期删除审批表单（`audit:archive:delete`，仅 ADMIN，必填审批编号与用途）与审计导出表单（`audit:export`，沿用当前筛选条件，必填审批编号与用途，展示水印、HMAC-SHA256 签名、控制面/区域链域根哈希与导出记录预览）；并接入区域根哈希锚点连续性面板（`GET /api/v1/audit:region-anchors`，展示锚点连续/异常状态、最新锚点日、链长度、根哈希与锚点列表）；补齐权限目录、前端单测、Playwright 夹具与 states/axe 回归（72 passed）。未完成项：目标对象存储/WORM 桶（S3 Object Lock 等）接入、真实审批流系统对接、跨境/留存策略现场验证与真实多区域锚点演练归 M3-10/M4-08 专项。验证见 runbook §4.7（`go test ./internal/auditarchive/...`、`TEST_POSTGRES_DSN` 集成测试、控制面锚点/导出/删除测试、`test-migrations.sh`、`contract_check --strict`、前端 lint/typecheck/test/build 与 Playwright states/axe）。（2026-12-24）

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

> **开发态进展（2026-12-24）**：数据面新增 `internal/reporting` 只读聚合包与 `GET /api/v1/reports/compliance`（RLS 只读事务聚合 `device/compliance_result/action/alert`，按 `(rule_id, rule_version)` 输出规则维度，支持 RFC3339 窗口 ≤366 天、IANA 时区与 `ruleId` 过滤；`metricDefinitions` 声明合规率/覆盖率/处置率/误报率口径；本轮已将误报率改为 UC-05 独立误报标记口径「被标记为误报的 FAIL 数 / FAIL 总数」，不再以处置回滚代理）；迁移 `data-plane/V14__action_rule_id.sql` 为 `action` 增加可空 `rule_id` 并回填（不进事件契约），使规则维度处置/误报口径可用。控制面新增权限 `report:read/write/export`、`ReportService`、`ReportSubscriptionService`、`ReportSubscriptionWorker`、`ReportDeliveryService`（LOG 摘要/WEBHOOK 聚合 JSON）、`ReportController` 与 `contracts/openapi/reports.yaml`：合规报表分页、同租户区域对比聚合快照（非 ADMIN 仅当前区域、ADMIN 同租户快照、无跨租户/明细）、带 `approvalId`/`purpose`/水印/HMAC-SHA256 的导出、订阅 CRUD、手动投递、运行记录分页；订阅到期调度与失败指数退避重试（默认 3 次/30s 起、上限 300s），耗尽后写 `report.subscription.failed` 审计并触发 `REPORT_SUBSCRIPTION_FAILED`（HIGH）告警，生命周期与投递结果均写审计。迁移 `control-plane/V5__report_subscription.sql` 新增 `report_snapshot/report_subscription/report_subscription_run`，已同步 Helm Chart 与 `test-migrations.sh`（当时 5/14；V15 名单持久化迁移后为 5/15）；Compose control-plane 注入仅开发用 `TCGP_REPORT_EXPORT_SIGNING_KEY`，demo profile 使用内存仓储并启用订阅 Worker。前端新增 `/reports` 运营报表与订阅页面（指标卡/口径、规则分页、区域对比、导出、订阅表单/启停/立即投递/运行记录，权限与 403/422/503/504 提示），`pnpm lint/typecheck/test/build`、Playwright states/axe 覆盖。本轮补齐（2026-12-24）：独立误报标记闭环（UC-05）已实现——新增 `data-plane/migrations/V17__false_positive.sql`（`compliance_result` 独立误报字段 + `false_positive_review`/`rule_sample`/`improvement_item` 三表，RLS 按租户/区域隔离）、数据面 `internal/falsepositive`（`POST /api/v1/false-positives` 仅允许标记 `FAIL` 结果，同一事务写复核记录、`expectedVerdict=PASS` 脱敏样例与 `OPEN` 改进项，重复标记幂等；提供 `listId`/`entryId` 时联动名单动态解封并记录原因，解封失败中止标记；区域审计链写 `false_positive.marked`；查询端点 `GET /api/v1/false-positives`、`/false-positive-samples`、`/improvement-items`）；控制面新增权限 `false_positive:read`（四角色）/`false_positive:write`（OPERATOR/ADMIN）与 `FalsePositiveController` BFF（`POST/GET /api/v1/false-positives`、`GET /api/v1/false-positive-samples`、`GET /api/v1/improvement-items`，写 `false_positive.marked` 控制面审计），检测结果响应增加独立误报标记字段与首个 `falsePositive` 过滤参数；报表误报率口径改为「被独立标记为误报的 FAIL 数 / FAIL 结果总数」，规则维度同步（`metricDefinitions` 已更新）；契约新增 `contracts/openapi/false-positives.yaml` 并扩展 `compliance-results.yaml`；前端 `/compliance-results` 展示误报标记、标记误报弹窗（分类/原因/可选名单解封）及复核记录/样例库/改进项列表，补齐单测、Playwright 夹具与权限目录；数据面单测/PG 集成（V17/RLS/审计链）、报表 PG 集成、控制面集成与前端测试通过，`test-migrations.sh` 更新为 5/18。未完成项：目标环境通知渠道（邮件/IM/Webhook 签名回调）、大数据量与长周期离线预聚合/容量验证、生产签名密钥轮换、外部样例库/工单系统对接与跨区域对比现场演练归 M3-09/M3-10/M4-08。验证见 runbook §4.8（`go test ./internal/falsepositive/... ./internal/reporting/...`、PG 集成测试、控制面误报/报表/订阅/投递/契约测试、`test-migrations.sh`、`contract_check --strict`、Compose 冒烟）。（2026-12-24）

### M3-09 性能与混沌演练

| 项 | 内容 |
|---|---|
| 关联 Issue | [#253](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/253)（开发态先行：合成负载与故障注入脚本/短时本地基线；24h/72h 完整演练在 M3-10 收尾专项窗口执行） |
| 标签 | `type:test` `area:quality` `p:1` |
| 依赖 | M3-01 ~ M3-03 |
| 对应规范 | 系统设计 §10.3、§12；TC-CHAOS-02；NFR-PERF-01/02/03/04、NFR-AVL-02 |
| 不做范围 | 不执行 R3/M4 的 10 万终端与 50,000 EPS 压测 |

**验收标准**

- [ ] 1 万终端稳态、3 倍突发与 24 小时稳定性测试达到 §10.3 门槛：时延达标、错误率 <0.1%、无消息丢失、积压可在 10 分钟内消化。
- [ ] 故障注入覆盖区域断网、Kafka 不可用、数据库切换与对象存储故障，结论与恢复证据入库。
- [ ] 性能、混沌结果绑定当前 SHA 与环境边界；未达标项整改或正式豁免，不静默降低门槛。

> **开发态进展（2026-12-24）**：新增 `tests/e2e/m3_load.py`（10,000 终端稳态 + 3 倍突发 + 可选长稳周期，Syslog/HTTP Pull 双入口，复用既有身份派生、不含真实终端信息）、`scripts/release/perf-m3-baseline.sh` 与 `tests/e2e/docker-compose.m3-perf.yml`，扩展 `perf_analyze.py` 支持 expected-events/expected-actions、阶段时延（steady/burst）、突发后 Outbox 排空与 M3 成功率/失败率门槛（100% 成功、失败率≤0.1%）；按当前 SHA 输出环境、逐事件 CSV、阶段统计与报告到 `.artifacts/perf-m3/`。新增 `scripts/release/chaos-m3-drill.sh` 与 `tests/e2e/docker-compose.chaos.yml`，在真实控制面持久库+主链堆栈上完成四类故障注入并断言：区域断网（自治 `OFFLINE`→恢复在线、无事件/结果丢失、补审批全部生效、双链校验）、Kafka 不可用（Outbox 积压→恢复排空、全部生效、双链校验）、PostgreSQL 停止/连接恢复（容器不退、控制面降级、恢复后数据完整且新事件处理成功、双链校验；开发态替代主备切换）、本地 WORM 目录故障（归档/锚定失败写入 `pending.json` 缓冲并触发 `AUDIT_ARCHIVE_FAILED`，恢复后重试成功、缓冲清空、归档与双链校验）；文档见 `tests/chaos/README.md` 与 runbook §3.6.1。2026-12-24 本地实测（含 M3-02 自治运行态/离线缓冲持久化与差异 CSV 导出、M3-07 门户审计锚点面板改动，按 `hash_scope=code-paths` 绑定同一代码工作区快照 `b9533b78450af972`）：合成负载默认参数（10,000 终端、稳态 600s/16.667 EPS、3 倍突发 60s/50 EPS）PASS——事件/结果 13000/13000（Syslog 6500 + HTTP Pull 6500）零丢失、唯一处置动作/生效 10000/10000、终态审计 10000、审计总数 30000，检测 P95 5182.7ms/P99 7381.238ms（突发 P95 7372.757ms/P99 7737.817ms）、处置回读 P95 363.436ms、成功率 1.0000、端到端失败率 0、死信/告警 0、Syslog 队列丢弃 0（峰值 168/4096）、Outbox 最终 0 且突发后排空 7955ms（基线 `main@e18107839d6cb92a86f0185c13f094ff28d1d08e`，代码工作区 `worktree_dirty=1 worktree_hash=b9533b78450af972`，run `20261224114626-859015`，详见 [perf-m3-baseline.md](perf-m3-baseline.md)）；过程中未降低门槛地修正突发双入口分布、M3 覆盖层 TTL/有效窗口，并整改 Syslog UDP 同步处理在 50 EPS 持续突发下内核接收队列溢出（4 MiB 读取缓冲 + 4096 有界队列解耦 + `TestUDPServerQueuesBurstWhileHandlerBlocked` 回归）、补充 Syslog 队列指标/限频压力告警与控制面归档长超时/Hikari validation-timeout。四类混沌场景同快照复测 PASS（run `20261224120006-1009998`，代码工作区 `worktree_hash=b9533b78450af972`，摘要 `chaos-summary-20261224120006-1009998.json`；PostgreSQL 场景含控制面数据库读写恢复断言，每次运行重建 WORM/缓冲目录）。未完成项：目标环境 24h/72h 长稳、真实主备数据库自动切换、K8s 网络隔离、对象存储真实桶与 50,000 EPS/目标硬件容量验证仍归 M3-10/M4-08 收尾专项窗口，不降低门槛、不宣称生产完成；M3-10 开发态预检见 [m3-acceptance.md](m3-acceptance.md)。（2026-12-24）2026-12-24 代码合入后在干净 `main@5705f9a` 重新执行默认短基线（run `20261224143211-1745389`：事件/结果 13000/13000、检测 P95 5487.63ms/P99 8347.256ms、突发 P95 8293.738ms/P99 8786.052ms、处置 P95 395.02ms、成功率 1.0000、突发后排空 9367ms、Syslog 丢弃 0）与四类混沌（run `20261224144438-1881397`）均 PASS；执行包见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)。

### M3-10 验收与复盘

| 项 | 内容 |
|---|---|
| 关联 Issue | [#254](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/254) |
| 标签 | `type:docs` `p:0` |
| 依赖 | M3-01 ~ M3-09、M3-11、M3-12 |
| 对应规范 | playbook 验收条款；系统设计 §14.1；[roadmap.md](roadmap.md) §6 |
| 不做范围 | 不发布未经验证的版本；不把 M3 结果外推为 M4 智能化与规模化完成 |

**验收标准**

- [ ] 3 区域、1 万终端、72 小时断网演练三项硬指标达成并附当前 SHA、命令与环境证据。
- [ ] 第 1 节验收标准逐项勾选并附链接；确认未把 M4 能力或外部未就绪项计入完成范围。
- [ ] 复盘输出 1–3 条改进项并建 Issue；更新 [roadmap.md](roadmap.md)、本清单与 README 状态，完成 M4 详细规划冻结的输入。

> **开发态预检（2026-12-24，非最终验收）**：已输出 [m3-acceptance.md](m3-acceptance.md)，逐项汇总 M3-01～M3-12 开发态证据、当前基线命令矩阵（`make verify-strict`、契约/文档/Helm/迁移、M3-09 性能与混沌复测）、目标环境专项待执行清单、3 条复盘改进建议与 M4 详细规划冻结输入。当前 3 区域真实部署、1 万终端 24 小时稳态、72 小时断网现场演练、真实主备切换/对象存储/WORM、现网 NAC 与目标硬件容量均未执行，M3 退出条件未全部满足，保持 active；正式验收签署、目标环境证据与复盘建 Issue 待收尾专项窗口完成，不将本预检计为 M3 验收通过。（2026-12-24）

### M3-11 R1 门户运营页面补齐（审批、告警、OIDC 登录/会话）

| 项 | 内容 |
|---|---|
| 关联 Issue | [#242](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/242) |
| 标签 | `type:feature` `area:frontend` `area:control` `p:1` `risk:high` |
| 依赖 | M2-02（OIDC/会话后端）、M2-04（审批与告警 API）、M2-03（告警通知/规则）；不依赖 M3 多区域后端，可与 M3 早期工作包并行 |
| 对应规范 | 系统设计 FR-POR-01、FR-GOV-03、FR-ENF-05、FR-ALT-01/02、§5.12；接口、数据安全、前端与测试规范；[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) §3.2/§3.4/§3.5/§3.6 |
| 不做范围 | 不做门户品牌/主题/实时推送/国际化（M4-05）；不重写后端审批/告警/OIDC 引擎；不新增用户/权限管理后端 API（归 M3-12 后端前置）；不降低租户/区域隔离、L3 默认脱敏、审计与权限约束 |

**验收标准**

- [ ] 处置页补齐全流程交互：待审批动作列表/详情、审批通过/拒绝、双人复核与单人替代（变更单号必填）、生效窗口/逾期状态展示、幂等重放与 403/409/422 错误处理；审批操作写审计并在页面可见。
- [ ] 新增告警中心页面：告警列表/详情/生命周期操作（ACK/ESCALATE/RESOLVE/CLOSE）、非法迁移 409 处理、通知状态与失败告警展示；页面状态与审计口径一致。
- [ ] 接入 OIDC 登录/登出/会话与刷新（`/api/v1/auth/login|callback|session|refresh|logout`）：生产按服务端会话取租户/区域/角色并忽略伪造身份头，写请求带 CSRF；未启用/401/503 与登录失败提示符合五态规范；本地 dev 可保留测试身份选择器但生产构建/部署不得误启用。
- [ ] 角色矩阵、L3 脱敏、租户/区域隔离与 axe 无障碍回归通过；单测、Playwright 旅程覆盖加载/空/无权限/错误/部分失败状态；更新 README、runbook 与支持矩阵口径。

### M3-12 门户治理与运营页面（随 M3 后端能力分步补齐）

| 项 | 内容 |
|---|---|
| 关联 Issue | [#243](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/243) |
| 标签 | `type:feature` `area:frontend` `area:control` `p:1` |
| 依赖 | M3-03（灰度/定时）、M3-04（名单高级）、M3-05（联邦聚合）、M3-08（报表/订阅）；用户/权限管理页面需先补控制面用户与权限管理 API（若 M3 不提供该后端，则拆出独立 Issue 或经评审采用 IdP 组映射替代方案并记录豁免） |
| 对应规范 | 系统设计 FR-POR-01、§5.12、FR-GOV-05/07、FR-POL-03~06、FR-RPT-01/02；接口、数据安全、前端与测试规范 |
| 不做范围 | 不展示跨区域明细；不做自定义 BI 建模（M3-08 不做）；不做门户品牌/主题/实时推送/国际化（M4-05）；行为基线/模型页面归 M4 规划，不在本 Issue 内承诺 |

**验收标准**

- [ ] 策略/灰度/定时页面接入 M3-03 API，展示灰度比例、生效窗口、失败暂停/回滚与审计，保持审批与权限约束。
- [ ] 名单高级能力页面接入 M3-04 API，支持批量导入错误回执、生效窗口、自动拉黑/解封与作用域展示，不跨域传输明文。
- [ ] 区域态势/联邦查询页面仅展示聚合结果与权限内指标，明细不出域；越权 403、审计与跨租户隔离回归通过。
- [ ] 报表/订阅页面接入 M3-08 API，按租户/区域/规则维度展示，时区、分页与脱敏口径与审计一致。
- [ ] 用户/权限管理页面在后端 API 确认后接入（或经评审明确由 IdP 组映射管理并记录豁免）；租户/区域隔离、角色矩阵、L3 脱敏与 axe/Playwright 回归通过。

> **开发态进展（2026-12-24）**：规则治理页 `/rules` 已接入 M3-03 灰度/增量/定时、灰度比例与生效窗口，展示 `PAUSED` 自动暂停提示与 `rule.release.paused` 审计入口；新增名单管理页 `/lists`（仅脱敏占位/HMAC、创建作用域与窗口、CSV/TSV/JSON/XLSX 导入与逐行错误回执、解封、DEK 轮换、到期回收，`list:read/list:write`）；新增区域态势/联邦聚合页 `/federation`（仅聚合结果、无明细字段，403/422/503/504 与审计提示）；新增区域自治对账页 `/autonomy`（状态/差异/冲突人工确认/离线缓冲，`rule:read/rule:write`）。控制面新增名单与自治 BFF 控制器、`DataPlaneClient` 转发、`contracts/openapi/autonomy.yaml` 及跨租户/审计/幂等测试；Compose 开发态启用 `LISTS_ENABLED=true`（配置 `POSTGRES_DSN` 后使用 PostgreSQL Store（V12/V15），单 KEK 演示；见 M3-04 进展）与 `AUTONOMY_ENABLED=true`。新增用户与权限管理只读页 `/access`（IdP 组映射模式：展示当前身份/数据范围、内置权限点角色矩阵、OIDC 组→角色映射与 MFA 约束，不提供用户 CRUD/口令存储，不返回跨租户用户/令牌/L3 明文）；控制面新增 `Permission.ACCESS_READ`（`access:read`，仅 ADMIN）与 `GET /api/v1/auth/access`（`Cache-Control: no-store`、非 ADMIN 403 + DENY 审计），契约 `auth.yaml` 同步。未完成项：用户增删改/组成员由企业 IdP 管理，采用 IdP 组映射替代方案的正式评审豁免记录与后续用户管理 CRUD API（如需要）待 M3 收口/M4 确认；目标环境 OIDC IdP 现场联调待执行；M3-08 报表/订阅页面已通过 M3-08 在 `/reports` 接入（见 runbook §4.8）；M3-07 审计归档与导出已在既有 `/audit` 页面补齐归档清单/校验、区域根哈希锚点连续性、删除证明、立即归档、到期删除审批与带审批编号/用途的审计导出面板（见 runbook §4.7）；区域自治页面 `/autonomy` 已新增差异 CSV 导出（落实 M3-02「差异可导出」）。验证见 runbook §4.6（前端 lint/typecheck/test/build、Playwright states/axe 覆盖 M3-12 页面与 OIDC 角色/CSRF/幂等、控制面 Maven、`contract_check --strict`、本地 Compose 冒烟）。（2026-12-24）

## 4. 外部依赖与阻塞

### 4.1 外部环境与目标验收输入（不阻塞开发）

> 2026-12-23 V1.4 再基线：下列外部资源不再作为功能开发阻塞条件；开发阶段使用本地/专用测试环境、协议模拟器与测试替身先行实现，生产级/目标环境验收在 M3-10 收尾专项或 M4-08 完成，验收标准不降低。

| 事项 | 类型 | 现状 | 开发态处理方式 | 目标环境验证条件 |
|---|---|---|---|---|
| 3 区域集群与中心-区域网络 | 基础设施 | 待提供 | 本地/专用测试集群以中心 + 3 区域命名空间/多集群模拟 | 3 区域与中心集群、网络连通、配额和变更窗口就绪后复验 |
| 1 万终端压测数据与业务场景 | 业务输入 | 待提供 | 使用合成/脱敏负载脚本与短时本地基线 | 提供合成/脱敏数据来源、规模与验收窗口后执行完整演练 |
| 现网 RADIUS/DHCP/802.1X | 外部环境 | 待提供 | 协议模拟器/NAC 测试替身与契约测试 | 对接窗口、实验环境与回滚方案就绪后现场联调 |
| 对象存储与 WORM 能力 | 采购/存储 | 待提供 | 本地 S3 Object Lock 兼容/文件系统 WORM 抽象与归档校验 | 存储与保留策略确认，访问凭证通过 Secret 提供后复验 |
| 多厂商设备档位 | 实验环境 | 仅单个华为 VRP 档位已验证 | 模拟适配器与已有真机档位回归 | 设备到位并按支持矩阵完成回读/补偿验收 |
| 用户/权限管理后端 API | 内部规划前置 | 已实现只读概览 API `GET /api/v1/auth/access`（`access:read`）与 `/access` 页面（IdP 组映射模式）；用户 CRUD/口令/组成员仍由企业 IdP 管理 | M3-12 已按 IdP 组映射替代方案交付只读角色矩阵/组映射页面与契约；不持久化用户口令 | M3 收尾评审确认 IdP 组映射豁免记录；如需平台内用户 CRUD 再补后端 API/迁移（M4 规划输入） |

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

> 待 M3-10 执行时填写目标环境验收记录：3 区域部署清单、1 万终端压测报告、72 小时断网现场演练记录、审计归档校验结果、准入联动与联邦查询目标环境证据、复盘结论。

## 7. 复盘与改进

> 待 M3-10 执行时填写改进项与对应 Issue，并作为 M4 详细规划冻结的输入。

## 8. 决策落实

- D4：首个华为 VRP 档位已在 M1 前完成单档位验证并关闭；M3 新增设备/固件须按支持矩阵另行验收，不重开 #86。
- D5：WORM 默认 3 年、热数据 180 天与 L3 不出域在 M3-07/名单/联邦查询中落实，不合并留存口径。
- D7：联邦查询下推由 M3-05 承接，仅返回聚合、明细不出域。
- D8：内部自查维持，外部渗透与等保测评仅在触发条件满足时启动。

## 9. 旧 M2 编号映射

| 旧 M2 编号 | 原内容 | 新归属 | 处置说明 |
|---|---|---|---|
| M2-01 | 生产接入与值班约定（#85） | 已关闭历史项 | 约定保留；真实环境与通道验证归 M4-08（原新 M2-01/M2-03/M2-05） |
| M2-02 | 首个真机档位（#86） | 已关闭历史项 | 单档位结论保留；新设备矩阵归新 M2-04/M3-06 |
| M2-03 | 生产可观测性与外部告警通道 | M2-03（本地/标准组件验证）/ M4-08（目标环境接入） | 生产前置，不增加新 M3 编号 |
| M2-04 | 多区域部署与中心-区域形态 | M3-01 | 保留范围与验收 |
| M2-05 | 区域自治与对账 | M3-02 | 保留范围与验收 |
| M2-06 | 灰度与定时下发 | M3-03 | 保留范围与验收 |
| M2-07 | 名单高级能力 | M3-04 | 保留范围与验收 |
| M2-08 | 联邦查询下推 | M3-05 | 保留范围与验收 |
| M2-09 | 准入联动 | M3-06 | 保留范围与验收 |
| M2-10 | 审计归档 | M3-07 | 保留范围与验收 |
| M2-11 | 报表与订阅 | M3-08 | 保留范围与验收 |
| M2-12 | 多云发布与镜像签名 | 新 M2-06 | 生产供应链前置，并入供应链与安全就绪 || M2-13 | 性能与混沌演练 | M3-09 | 保留范围与验收 |
| M2-14 | 安全收口与依赖治理 | 新 M2-02、M2-05、M2-06、M4-08 与持续轨道 | F-06 归高可用/灾备（本地 M2-05、目标环境 M4-08），F-07 归身份与供应链，依赖治理归持续轨道 |
| M2-15 | M2 验收与复盘 | M3-10 | 保留验收与复盘，目标改为 M3 |
