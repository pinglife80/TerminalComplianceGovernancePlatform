# ADR-0013 M5 逐条符合性缺口补齐（FR-POL-05/FR-ALT-03/FR-DET-03/FR-GOV-05/FR-AUD-01/#306）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0013 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | FR-POL-05、FR-ALT-03、FR-DET-03、FR-GOV-05、FR-AUD-01、FR-AI-04、FR-DET-01、FR-GOV-01、NFR-I18N-01、#306；[system-design.md](../design/system-design.md) §3.2/§5.4–§5.9/§5.11/附录D、[m5-traceability.md](../m5-traceability.md)、[m5-acceptance.md](../m5-acceptance.md)、[dev-verification-records.md](../dev-verification-records.md) §4.64 |
| 关联需求 | FR-POL-05、FR-ALT-03、FR-DET-03、FR-GOV-05、FR-AUD-01、FR-AI-04、FR-DET-01、FR-GOV-01、NFR-I18N-01、#306 |
| 范围边界 | 开发/测试环境代码、契约、迁移、页面与自动化证据；目标生产环境、真实多厂商设备/外部 IdP/KMS/WORM/APM 现场仍归 M6（#307/#319 等） |
| 状态说明 | accepted（2026-12-26 M5-05/M5-06 开发态逐条复核补齐） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 背景

M5-05/M5-06 逐条符合性复核发现，以下需求的实现或证据口径存在缺口，M5 追溯矩阵原“符合（开发态）”判定过宽：

1. FR-POL-05 缺少可运行的自动拉黑触发链路（仅名单 API/导入写入，检测/行为异常未写名单），且行为异常自动拉黑与 FR-AI-04“模型异常默认只告警不直接阻断”存在语义冲突；
2. FR-ALT-03 已实现维护窗口与聚合，但“按设备/规则/动作维度可配置抑制策略”未实现；
3. FR-DET-03 缺少 `today/now/ago` 相对时间函数，`ip_in_range`/`mac_oui` 仅在部分链路以等价形式存在且契约/编译器未对齐；
4. FR-GOV-05 规则/配置已具备版本化与灰度/定时，但策略缺少版本历史、回滚、灰度/定时发布与区域实际版本对账；
5. FR-AUD-01 审计已有前后快照/结果/请求 ID/UA，但缺少独立会话标识与结构化变更字段口径；
6. #306 复核后仍有 `App.tsx` 加载/404 文案与 `AppearanceContext` 默认品牌未接入翻译，且 `i18n.test.ts` 未扫描源码 `tr()` key。

## 候选方案

- **方案 A（采用）**：按原设计条款补齐自动拉黑、告警抑制、规则相对时间/算子、策略版本化与审计字段，并在冲突处按“更严格者”记录口径。
- **方案 B（未采用）**：仅修订追溯矩阵或降低“符合（开发态）”口径，不补实现；无法满足 M5 逐条符合性与发布门禁证据要求。
- **方案 C（未采用）**：整体推迟至 M6 生产环境阶段；M6 仅承接目标环境/外部验证，不能替代开发态功能补齐。

## 决策

### 1. FR-POL-05 自动拉黑与 FR-AI-04 冲突消解

- 增加 `internal/autoblock` 服务：监听检测结果与行为异常告警，按配置把来源 IP/MAC 写入指定名单（UPSERT + `ExpireAt`），来源记为 `AUTO_BLOCK`，写 `list.entries.auto_block` 审计且不落 L3 明文值。
- 总开关 `AUTO_BLOCK_ENABLED` 默认 `false`；显式启用后，合规失败默认触发（`AUTO_BLOCK_COMPLIANCE=true`），IDS/威胁检测按 `AUTO_BLOCK_THREAT_RULES` 规则 ID 前缀识别，人工/API 仍通过名单管理接口写入。
- 行为异常触发由 `AUTO_BLOCK_BEHAVIOR_ANOMALY` 控制且**默认 false**：仅显式开启时才写名单，保持 FR-AI-04“模型异常默认只告警”的更严格语义；该例外不改变模型推理侧 ALERT_ONLY 默认行为。
- 动态解封沿用既有误报复核/名单解封与关联告警自动关闭链路。

### 2. FR-ALT-03 可配置抑制规则

- 新增 `alert_suppression_rule`（V36，租户+区域 RLS）与 `/api/v1/alert-suppression-rules` API/门户管理；按设备摘要、规则 ID、动作类型至少一个维度匹配，支持来源/级别/类型过滤与生效窗口。
- 抑制在告警记录/审计完成后评估，fail-open：抑制规则查询失败或匹配异常时保留原通知行为，优先保证告警不丢失；命中时仅置 `SuppressNotification=true` 并在审计 detail 写 `suppressed_by`，不删除告警记录。`alert.action_type` 由 `action` 表带入以支持动作维度匹配与展示。

### 3. FR-DET-03 规则 DSL 函数与相对时间

- `rule-dsl.v1.schema.json` 增加算子 `ip_in_range`、`mac_oui`，并定义相对时间值对象 `{"fn":"now"|"today"|"ago","timezone":"IANA","duration":"24h"}`（仅 DATETIME 字段）。
- 参考时刻取 `event.timestamp`（缺失回退当前 UTC 时间）；`today` 返回指定 IANA 时区（默认 UTC）当日 00:00 的瞬时；`ago` 为参考时刻减 duration；Go 侧内置 `time/tzdata` 保障离线时区解析。
- 控制面校验器与数据面编译器同时实现并补充契约/单测，禁止双端语义漂移；`ip_in_range` 与 `cidr` 同义，`mac_oui` 仅允许 MAC 字段并归一化后比较前 6 位。

### 4. FR-GOV-05 策略版本化、灰度/定时与对账

- 控制面 V18 为 `policy` 增加 `rollout_mode`/`canary_percent`（FULL/INCREMENTAL/CANARY/SCHEDULED），新增不可变 `policy_version` 快照（保存/回滚自动写入，租户 RLS）与 `policy_region_state`（区域实际上报版本，租户+区域 RLS）。
- 新增 `GET /api/v1/policies/{policyId}/versions`、`POST /api/v1/policies/{policyId}/rollback`（生成新版本并写 `policy.rollback` 审计）、`GET /api/v1/policies:diff`、`POST /api/v1/policies:ack`（写 `policy.ack` 审计）。
- 数据面 `rulesync` 下发 `rolloutMode`/`canaryPercent`，策略按 `policyId + deviceIdHash` 稳定分桶灰度；SCHEDULED 要求绑定 `effectiveFrom`；同步成功后以幂等键上报实际生效策略版本并写入 actual 快照。校验失败保留上一已生效策略，不影响规则同步。

### 5. FR-AUD-01 会话指纹与变更字段

- `TenantContext`/审计事件增加 `sessionId`：OIDC/break-glass 会话仅记录 `SHA-256(sessionId)` 前 16 位派生指纹（`sess-...`），不落原始 Cookie 令牌；API Key 无会话保持为空；开发测试模式接受 `X-Session-Id`（仅受信任请求头环境）。请求处理期间通过审计上下文 MDC 透传，避免遗漏各业务审计调用点。
- `changedFields` 由结构化前后快照（`key=value;...`）自动推导差异字段；非结构化快照在内容变化时回落为 `state`；显式提供时去重归一。审计查询/导出/门户详情展示变更字段与会话指纹。
- 哈希链规范序列化仅当新增字段非空时追加会话与变更字段（长度前缀），V2 迁移存量记录（空字段）哈希保持有效；新记录一旦写入新增字段，剥离或篡改均导致哈希不匹配。迁移 V19 为 `audit_record`/`audit_pending_event` 增加对应列，待补写队列同步保存并在重放时恢复。

### 6. #306 边缘 i18n 与源码 key 覆盖

- `App.tsx` 加载/404 文案与 `AppearanceContext` 默认品牌接入翻译；补齐本轮新增业务文案的 `messages-en.ts` 英文词典。
- `i18n.test.ts` 增加基于 Vite raw glob 的源码扫描测试，断言全部 `tr("...")` 字面量 key 均在英文词典覆盖（占位符与中文残留仍由既有测试校验）。

## 后果

- 正面：上述 5 条 P0/P1 需求与 #306 边缘缺口在开发/测试环境具备真实代码路径、迁移、契约、页面与自动化测试证据；冲突语义按“更严格者”显式记录，避免行为异常默认阻断。
- 代价/约束：控制面迁移增至 V19、数据面增至 V36（Helm 副本同步，迁移测试 19/36）；`rulesync` 新增 `/api/v1/policies:ack` 非致命上报（失败仅日志重试，不阻塞规则同步）；审计链新增字段只在非空时扩展规范，验证器逻辑保持旧记录兼容。
- 不变范围：FR-ENF-02 多厂商设备适配（#319）、容量/性能目标（#307）、真实企业 IdP/KMS/WORM/APM 与生产环境验收仍归 M6，不在本 ADR 宣称达标。
