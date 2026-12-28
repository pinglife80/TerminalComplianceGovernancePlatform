# ADR-0016 M5 复审确认的实现口径差异（Identity Pepper、配置快照、ALLOW 语义、状态命名、采集边界）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0016 |
| 版本 | V1.5 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-28） |
| 发布日期 | 2026-12-28 |
| 关联文档 | FR-IDN-01、FR-ENF-01/07、FR-ING-01/06、FR-POL-04/05、FR-NRM-04、FR-DET-01/03、NFR-SEC-01；[system-design.md](../design/system-design.md) §5.1/§5.3/§5.7、[runbook.md](../runbook.md) §7.3、本地工作区审计记录 `.trae/specs/audit-current-design-gaps/spec.md`（不随仓库发布） |
| 关联需求 | FR-IDN-01、FR-ENF-01/07、FR-ING-01/06、FR-POL-04/05、FR-NRM-04、FR-DET-01/03、NFR-SEC-01 |
| 范围边界 | 开发/标准组件实现口径；目标环境 Vault/KMS、真实设备配置面与多厂商协议联调仍归 M6；同时记录 2026-12-26 规划需求复审整改的受控边界（见第 6–13 项） |
| 状态说明 | accepted（2026-12-26 规划需求复审整改） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-27 | 将本地 `.trae` 审计记录链接改为工作区路径说明，修复 CI 相对链接检查 | 开发者 | 文档治理 |
| V1.2 | 2026-12-28 | Task 29 规则发布审批分离部分落地：新增 `submittedBy` 持久化与发布人≠审批人校验（V25/契约 1.4.0），更新第 9 项受控边界 | 开发者 | 规则发布审批 |
| V1.3 | 2026-12-28 | Task 29 独立审批记录落地：新增 `rule_release_approval`（V26）与审批记录查询接口（契约 1.5.0），更新第 9 项受控边界 | 开发者 | 规则发布审批 |
| V1.4 | 2026-12-28 | G2-25 幂等跨副本并发互斥落地：新增 `api_idempotency_claim`（V27）短租约 claim 与等待副本轮询重放，更新第 10 项受控边界 | 开发者 | 控制面幂等 |
| V1.5 | 2026-12-28 | 修正第 8 项口径：DLQ 与规则样本抽取控制面 BFF/门户页面已落地（#375/#378/#381），仅目标环境现场联调归 M6 | 开发者 | 文档准确性 |

## 背景

2026-12-26 规划需求复审对系统设计 V1.4 的细化设计逐条复核，确认以下实现与设计文字存在口径差异但均为已声明的受控实现边界，需要正式 ADR 记录，避免继续以“未记录偏差”状态存在：

1. `identity_pepper`：§5.3 文字称存于 KMS；实现由独立 Secret/环境变量 `DETECTION_IDENTITY_PEPPER` 注入（`config.go`/`main.go`），与 KMS 派生的 HMAC 盐保持密钥职责分离（HMAC 盐仍按 KDF(租户主密钥, region_id) 由 KMS 派生且不落库）。
2. 设备配置快照：§5.7 文字称保存到对象存储；实现落区域 PostgreSQL `device_config_snapshot`（V23，RLS），内容为适配器可见的受限 ACL 条目，回读校验与恢复审计已实现；对象存储归档与完整配置面归 M6-07。
3. `ALLOW` 动作：FR-ENF-01 字面列出 ALLOW 作为统一动作模型之一；实际设备执行动作契约为 BLOCK/QUARANTINE/VLAN_MOVE/PORT_ISOLATE/RATE_LIMIT 五类，ALLOW 作为策略语义在结果消费端短路（不生成设备指令），dev-verification-records.md §4.12 已说明。
4. 设备在线状态命名：设计为 ONLINE/OFFLINE，数据面状态机/DB 约束为 ACTIVE/INACTIVE，查询层做映射，语义等价。
5. 采集协议边界：sFlow 仅解析 v5 flow/expanded flow 与 extended switch/router 记录，跳过 counter 样本/部分扩展记录；NetFlow v9/IPFIX 跳过选项模板且模板仅进程内存；目标环境真实导出器与模板重放归 M6-07/M6-05。
6. 名单直接解封边界（G2-18）：人工直接调用 `entries:unblock`/`:revoke` 无设备/规则上下文，仅更新名单状态并写审计，不自动关闭关联告警；只有误报标记闭环携带上下文时联动关闭。名单条目删除统一采用状态置 `DISABLED` 的软删除语义，不物理删除 L3 索引/密文。
7. TCP 采集缓冲边界（G2-16）：Syslog/TLS/TACACS/Beats/Fluent 监听已支持连接级并发上限（超限立即关闭并计数）与事件级令牌桶/在途上限；TCP 采集的有界磁盘缓冲/断点续传未在开发态实现，采用有界内存队列 + 失败重试/DLQ/背压告警作为替代，长时断连目标环境容量与磁盘缓冲需求归 M6-05/M6-06 评审。
8. DLQ 与样本抽取内部端点（G2-02/G2-11）：`/api/v1/ingest/dead-letters*` 与 `/api/v1/rule-samples:extract` 为区域数据面内部 API（不直接暴露门户），依赖 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`/`X-User-Id` 网关上下文与 RLS；控制面 BFF 代理与门户页面已落地（#375/#378/#381：`GET /api/v1/ingest/dead-letters*` 代理、`POST /api/v1/rule-samples:extract` 与 `/datasources` 死信队列面板、`/rules` 样本抽取卡片），目标环境现场联调归 M6。
9. 规则发布审批强度（G2-32）：规则发布沿用既有 `approvalId` 非空校验、发布/审批接口权限、回归门禁/审计与独立影响面评估端点；已新增 `submittedBy` 持久化（控制面 V25，契约 `rules.yaml` 1.4.0）并在 `/api/v1/rules:approve` 与 `VALIDATED` 补审路径强制发布人≠审批人（违反返回 422 `SELF_APPROVAL_FORBIDDEN`）；新建发布携带 `approvalId` 的快捷路径保留为外部审批单据语义；独立审批记录已落 `rule_release_approval`（V26，记录 decision/approver/approvalId/comment/decidedAt，提供 `GET /api/v1/rules:releases/{releaseId}/approvals`，契约 1.5.0）；拒绝审批端点/完整审批单状态机与 `rules:impact` 强制前置仍按内部持续轨道评估。
10. 幂等跨副本并发（G2-25）：控制面 V24 `api_idempotency` 持久化 24h 响应摘要/内容实现重启与跨副本重放；V27 `api_idempotency_claim`（RLS 租户/区域隔离）以 30s 短租约提供同键跨副本首次执行互斥、同键不同摘要冲突判定与过期租约回收，等待副本在 5s 内轮询持久化结果重放（超时 504 `TIMEOUT_504`、摘要冲突 409 `CONFLICT_409`）；租约到期前业务失败仍由 5xx 不落结果与下游业务幂等键兜底。
11. 前端覆盖率口径（G2-28）：NFR-MNT-02“核心域覆盖率 ≥70%”按控制面 JaCoCo、数据面核心域 Go 覆盖率与算法 pytest 执行；门户前端执行 lint/typecheck/vitest 用例与构建门禁但不设 70% 覆盖率阈值，如需纳入另行评估测试成本与门禁。
12. 漂移定时任务默认关闭（G2-21）：Helm 提供可选 `drift-cronjob.yaml`（`drift.enabled=false` 默认），需运维准备脱敏参考/当前特征向量 ConfigMap 后开启；算法已提供上级组回退训练/解析与 `drift` CLI，4 周试点/生产数据漂移归 M6-08/M6-10。
13. 控制面名单目录与 `in_list` 回归口径（G2-01）：生产控制面通过区域数据面名单 API 读取当前租户/区域的真实名单元数据（名称、状态、生效窗口与到期时间）完成规则发布校验，不拉取、不落库 L3 明文条目；控制面样例回归/影响面对区域托管名单的 `in_list` 条件返回 `UNKNOWN`（不伪造成员判定），实际检测成员匹配仍由区域数据面 `DetectionCatalog` 使用解封后的名单快照执行。名单运维可见范围与 BFF `GET /api/v1/lists` 一致（当前区域归属名单）。

## 选项

1. **选项 A（采用）：接受上述受控实现口径并正式文档化**，保持安全约束与 M6 边界不变，同时在各关联文档标注本 ADR；
2. **选项 B（未采用）：改造实现对齐设计字面**（引入 KMS pepper 耦合、对象存储快照与伪 `ALLOW` 设备动作等），会增加安全耦合与无效改造，且部分能力依赖目标环境，超出开发态范围；
3. **选项 C（未采用）：暂不记录为 ADR、留待 M6 统一处理**，会使实现与设计差异继续处于未记录状态，违反 STD-DOC-001 §10 可追溯性要求。

## 决策

1. **接受上述实现口径并同步文档**：在系统设计 §5.1/§5.3/§5.7 与 §15/附录 E、runbook 对应章节标注本 ADR；不要求为追求字面一致而引入不必要的 KMS pepper 耦合、对象存储快照或伪设备动作。
2. **安全约束不变**：`DETECTION_IDENTITY_PEPPER` 必须经 Secret 注入、不落库/日志，生产缺失 fail-closed；HMAC 盐与 pepper 职责分离保持不变；L3 脱敏与回读/补偿不弱化。
3. **后续演进**：如生产合规要求 pepper 由 KMS 托管，可在 `l3.KMS` 增加 pepper 接口并以配置开关切换，需新增 ADR 与迁移/轮换方案；sFlow/NetFlow 选项模板按产品决策另立内部 Issue。
4. **不改变 M6 外部边界**：真实 Vault/KMS、真实设备配置面、多厂商协议与证书现场验收仍归 M6 对应工作包。

## 后果

- 正面：消除设计-实现偏差的隐性风险，明确安全关键边界（pepper/盐分离、快照受限内容、ALLOW 策略语义、采集协议范围）。
- 代价/约束：文档需同步相关章节；目标环境真实协议/设备配置面验证仍需 M6 现场证据。
