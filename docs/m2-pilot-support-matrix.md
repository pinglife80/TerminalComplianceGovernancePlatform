# M2 试点范围与 R1 支持矩阵

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M2-SCOPE-001 |
| 版本 | V1.23 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | [#180](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/180)（M2-04）、[#184](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/184)（M2-08）、[#179](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/179)（M2 跟踪） |
| 关联 Issue | [#180](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/180)（M2-04）、[#184](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/184)（M2-08）、[#179](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/179)（M2 跟踪） |
| 事实基线 | M2 代码验证基线 `main@a94ea85`（可执行代码等价正式 Release v0.6.1 `main@6ec88e3`）；M1 历史证据基线 `main@1787fb2` |
| 适用阶段 | M2：R1 功能完备与生产级代码路径就绪（2026-12-23 验收通过并归档；目标生产环境验证归 M6） |
| 参考基线 | [roadmap.md](roadmap.md) §5.2；[milestone-2-issues.md](milestone-2-issues.md) M2-04/M2-08；[m2-acceptance.md](m2-acceptance.md)；系统设计 V1.4 §3、§5、§12、§15；[final-acceptance.md](final-acceptance.md) |
| 版本说明 | V1.23（2026-12-26 规划需求复审：保留 M2 历史基线并注明后续 M3/M4/M5 已补齐项；V1.22 同步本地 Compose 显式 dev 认证构建开关口径） |
| 状态说明 | M2 历史冻结/验收基线（表中“未支持/部分支持”表示 M2 当时状态，后续协议、质量分、名单、灰度、快照、审计导出、WORM、报表、页面、实时推送/双语等已由 M3/M4/M5 开发态补齐；当前结论以系统设计 §15 与 m5-acceptance/m5-traceability 及 2026-12-26 复审整改为准；最终验收结论见 [m2-acceptance.md](m2-acceptance.md)） |

## 1. 目的与口径

本文件冻结单区域试点“做什么、不支持什么、缺什么、由谁承接”。它不改变系统设计 FR/NFR 目标，也不把 M1 本地验证结果外推为生产验收。

> 2026-12-23 口径说明：按 M2 重新基线，本文中涉及目标生产环境复验/接入/演练的“M2-01/03/05/07/08”引用均指 **M6 生产就绪与单区域试点上线验证**；M2 只保留本地/标准组件可验证的功能与生产级代码路径（含 M2-04 支持矩阵冻结与 P0 功能缺口关闭）。D/E 为 M6 单区域试点默认最小规模生产形态。

状态定义：

| 状态 | 含义 |
|---|---|
| 支持（M1 证据） | 已有 M1 当前基线证据，可在 M2 试点沿用；目标环境验证由 M6 承接（原 M2-01/07 等门禁） |
| 支持（范围限定） | 仅在明确限定的设备/协议/场景内支持，超出即不承诺 |
| 部分支持 | 有基础实现或本地证据，但未达到试点门禁要求；列入 §4 P0 缺口 |
| 未支持 | 不属于 M2 试点范围；后续按里程碑或 ADR 评审 |
| 外部阻塞 | 能力依赖外部环境/产品接入，由对应 M2 Issue 或 M3 承接 |

## 2. 试点冻结范围

| 维度 | M2 试点口径 | 明确不做 |
|---|---|---|
| 部署拓扑 | 1 个中心控制面 + 1 个试点区域；1 个租户 / 1 个区域 | 多区域、跨区域联邦查询、3 区域部署 |
| 试点规模 | 以 2,000 终端为试点负载基线（沿用 M1 验收口径）；M2-07 固化本地回归基线，目标环境最终负载口径由 M6 记录 | 1 万终端、10 万终端与 50,000 EPS 验收 |
| 用户与角色 | ADMIN、operator、auditor、observer；生产认证按 M2-02 接入 OIDC/AD，测试桩仅限本地/测试环境 | 仅靠 `X-Roles` 进入生产；多人组织流程与自定义角色体系 |
| 核心主链 | Syslog/HTTP Pull 接入 → 标准化 → 检测与规则发布 → 处置/回读/补偿 → 审计 → 门户查询 | 行为分析、模型推理、报表订阅 |
| 采集协议 | Syslog RFC5424（UDP/TCP；TLS 为 M2-04 P0 缺口）与 HTTP Pull（生产传输加密为 P0 缺口） | SNMP、DHCP、DNS、RADIUS、TACACS+、AD/LDAP、NetFlow/IPFIX/sFlow、OpenTelemetry 等协议全覆盖 |
| 设备与动作 | 模拟适配器（闭环与故障注入）；华为 VRP 仅支持 `PORT_ISOLATE`（`shutdown`）单档位 | 多厂商/多固件矩阵、准入联动（NAC/RADIUS CoA/DHCP 强制）、配置快照与一键恢复 |
| 规则与策略 | M1 已验证的规则 DSL、校验、回归、审批、发布、回滚与 Outbox/Kafka 幂等链路 | 灰度/定时下发、高级名单、自动拉黑/解封、完整策略编排 UI |
| 高风险动作审批口径 | 试点关闭“未经审批的自动阻断”：`BLOCK`/`QUARANTINE`/`VLAN_MOVE`/`PORT_ISOLATE` 与 HIGH/CRITICAL 风险动作默认必须审批；双人复核默认要求 2 名不同审批人；单人项目可显式配置 `ENFORCEMENT_SINGLE_OPERATOR_MODE=true`，以变更单号 + 理由 + 自动检查 + 事后审计替代双人复核并在审批/审计记录声明；未审批/拒绝/过期动作不可执行，生效窗口到期自动回滚 | 跨区域审批流、审批移动端/独立流程引擎、紧急通道事后补审自动化 |
| 告警运营口径 | 试点启用区域告警生命周期（NEW/ACKNOWLEDGED/ESCALATED/RESOLVED/CLOSED），关键处置、对账等告警必须可确认/升级/解决/关闭并审计；通知默认本地日志渠道，可选 Webhook，失败重试 3 次后降级并产生失败告警；外部商业通道与静默/抑制策略不在 M2 代码验收内 | 外部 APM/通知商业产品现场联调（M6，原 M2-03 外部阻塞）、完整 SLO 错误预算（M4） |
| 审计与留存 | 双链审计、篡改检测、待补写恢复、L3 明文查看审计 | WORM 归档、冷热分层、审计导出水印/签名/审批、报表 |
| 可观测与运维 | 指标、结构化日志、trace、本地 Prometheus；目标 APM/外部告警现场接入归 M6（M2-03 本地验证告警规则与降级） | 完整 SLO/错误预算（M4）、多活容灾、跨区域演练 |
| 供应链 | 现有 SBOM/cosign/不可变制品流程核查与发布脚本回归按 M2-06；目标环境发布/回滚演练归 M6 | 全部云厂商覆盖、外部渗透/等保测评（D8 未触发时） |
| 外部合规 | 等保三级设计口径、L3 不出域、审计热数据 180 天 + WORM 3 年目标不变 | 在 M2 完成正式等保测评与 WORM 归档建设（M3 承接建设） |

### 2.1 试点用户角色与场景

- 场景 1：模拟/真实终端违规 → 检测结果 → 策略/规则动作 → 设备执行与回读 → 审计查询。
- 场景 2：规则版本编辑、校验、回归、审批、发布、ACK 与回滚。
- 场景 3：规则发布失败/设备拒绝/回读不一致/超时重启后的状态恢复与告警。
- 场景 4：审计员查询与链校验；operator 查看 L3 明文需确认并留审计。
- 场景 5：目标环境故障切换、备份恢复与单区域试点 Go/No-Go。

## 3. R1 试点支持矩阵

### 3.1 接入与标准化

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| Syslog RFC5424 UDP/TCP | 支持（M1 证据） | `make smoke`、K3s staging 真实主链已验证；`data-plane/internal/ingest/syslog` 目前为 UDP/TCP 监听 | M6 目标环境复验（M2-01 本地 k3d 复验见 staging-k3s §11） |
| Syslog RFC5424 TLS | 支持（M2-04 基线） | `TLSServer` + 最低 TLS 1.2 + 可选客户端 CA mTLS；证书文件注入、无跳过校验开关；测试见 `TestTLSServer*` | 目标环境证书/端口与 Secret 挂载由 M6 验证（#188 关闭；本地配置由 M2-01 静态/渲染验证） |
| HTTP Pull | 支持（M1 证据）；传输加密支持（M2-04 基线） | 主链、重复幂等、重放与 staging 已验证；TLS/mTLS/自定义 CA/HTTPS 强制测试通过 | 目标环境由 M6 验证（#188 关闭；本地 staging/M2-01 已复验） |
| Syslog/HTTP Pull 字段字典与脱敏样例 | 支持（M2-04 基线） | 字段字典、类型转换、降级口径与合成 golden 样例见 [m2-pilot-ingest-field-dictionary.md](m2-pilot-ingest-field-dictionary.md)；normalize/pipeline 回归测试通过 | 新字段/协议按变更流程更新字典与样例（原缺口 [#191](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/191) 关闭） |
| 基础标准化与死信重放 | 支持（M1 证据） | 字段映射、时间校验、L3 脱敏与幂等 DLQ 重放通过 M1 验证 | 按 [#191](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/191) 补齐试点字段 |
| 来源限流/背压 | 部分支持 | 数据面具备按来源限流与 DLQ 计数/告警代码与单测；M2-07 本地 2,000 终端回归无死信/告警，但未在目标环境负载下验证 | M6 目标环境容量基线验证 |
| 质量分（FR-NRM-03） | 未支持 | 无完整质量分输出 | 不在 M2 试点；后续 R1 收口 |
| SNMP/DHCP/DNS/RADIUS/TACACS+/AD/LDAP/NetFlow/OpenTelemetry/Telegraf/Prometheus/CEF/LEEF 等 | 未支持 | 仅有设计覆盖，当前无对应生产采集适配 | 不在 M2 试点；M3/后续按支持矩阵扩展 |

### 3.2 身份、隔离与数据安全

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| device_id 五级优先级派生与 HMAC-SHA-256 | 支持（M1 证据） | 全局 MAC > 证书指纹 > 设备证明账号 > IP+Hostname > sysName；跨租户/区域不同摘要 | 保持；新增场景回归不降低优先级 |
| 租户/区域隔离与 RLS | 支持（M1 证据） | 应用角色非 owner/BYPASSRLS，跨区域 RLS 0 行，越权 403；M2-05 演练确认 `FORCE RLS` 下备份/恢复需独立管理账号临时 Pod | M6 目标环境复验（本地 M2-01/M2-05 已验证） |
| L3 `*_cipher` / `*_hmac` 与明文查看审计 | 支持（M1 证据 + M2-02 本地契约） | 落盘字段加密/HMAC，L3 默认脱敏，明文查看写审计；本地/测试使用 fake KMS，生产使用 Vault Transit 适配器并经本地契约测试验证（M2-02） | #182 已关闭；企业 Vault 现场接入归 M6 |
| 真实 OIDC/AD、MFA、break-glass | 支持（M2-02 本地/标准组件证据）；企业现场接入归 M6 | ADR-0006 已确定；本地标准 OIDC 测试 IdP 已验证 Authorization Code + PKCE、发现文档/JWKS 签名与轮换、组映射/最小权限/ADMIN 独占/缺组与缺 MFA 拒绝、租户/区域声明、HttpOnly+Secure+SameSite=Lax 会话 Cookie（8h/30m）、双提交 CSRF、RP-initiated 登出与单次刷新令牌轮换；break-glass 已实现单账号 PBKDF2 校验器文件（外部 Secret/KMS/Vault 挂载、无明文口令）、OIDC ADMIN 双人审批且请求人不可自批、24h TTL/过期、应急会话全操作强制审计与 P1（CRITICAL）告警、紧急吊销即时失效，并经本地标准 OIDC 端到端与状态机单测验证；真实企业 IdP/AD、生产 MFA 策略与现场联调仍待接入 | [#182](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/182) 已关闭（M2-02）；企业 IdP/AD、生产 MFA 与现场联调归 M6 |
| 外部 KMS/Vault 与轮换/历史读取 | 支持（M2-02 本地契约）；企业现场接入归 M6 | ADR-0004 已确定；Vault Transit 适配器已实现（HTTPS/CA、token/namespace、轮换/历史读取/懒重加密、故障 fail-closed），HMAC 盐由 KMS 按 `KDF(租户主密钥, region_id)` 派生并仅内存缓存（不落库/不导出）；HMAC 盐轮换支持版本化派生、双写窗口（V11 过渡列双写双读）与 `rebuild-hmac` 分批校验重建/不可映射 fail-closed，本地契约与 PostgreSQL 集成测试覆盖；企业 Vault 现场配置与验收未完成 | [#182](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/182) 已关闭（M2-02 本地适配、盐 KDF 与轮换重建）；目标环境现场接入与过渡列 contract 清理按 M6/后续 |
| 来源可信度融合、被动指纹、在线状态与 IP 绑定历史 | 部分支持/未完整 | 具备稳定键优先级与冲突标记基础，完整融合与指纹库未验收 | 不在 M2 试点；后续 R1 收口/M3 |

### 3.3 检测、规则与策略

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| 规则 DSL 编译、校验、样例回归 | 支持（M1 证据） | 条件组合、字段算子、`in_list`、`time_window`、合同 Schema 与回归门禁通过 M1 验收 | M2-04/07 复验；时间窗上限 24h |
| 规则审批、发布、ACK、回滚与失败回归阻断 | 支持（M1 证据） | 控制面真实持久化、重启保持、ACK checksum 与回滚已验证 | M6 目标环境复验（本地 M2-01/M2-07 已验证） |
| 检测结果、证据、规则版本与 Outbox/Kafka 幂等 | 支持（M1 证据） | 真实主链 2,000 终端基线与重复幂等通过；M2-01 staging 复验与 M2-07 基线通过 | M6 目标环境复验（本地 M2-07 已固化） |
| 策略与规则解耦、区域/设备组作用域、优先级、完整策略管理 | 部分支持/未完整 | DSL 含租户/区域/设备组作用域与生效窗口校验；完整策略管理与独立策略生命周期未验收 | 不在 M2 试点；后续 R1 收口/M3 |
| 名单基础能力/高级名单 | 部分支持 | 静态 `in_list` 与名单引用校验存在；批量导入、10 万布隆过滤、自动拉黑/解封属 M3 | 高级能力归 M3-04；M2 不承诺 |
| 灰度/定时下发 | 未支持 | 仅全量发布/回滚已验收；灰度与定时属 R2 | M3-03 |
| 规则超时隔离（FR-DET-05） | 未支持 | 单规则超时不影响整体评估未验收 | 不在 M2 试点；后续 R1 收口 |

### 3.4 处置执行

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| command_id 幂等、重试、DLQ、回读、补偿与终态审计 | 支持（M1 证据） | 设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→重启持久化恢复通过；M2-01 staging Pod 删除恢复与 M2-05 恢复后继续处置通过 | M6 目标环境复验（本地 M2-01/05/07 已验证） |
| 模拟适配器 | 支持（M1 证据；M3 补齐 RATE_LIMIT） | 支持 BLOCK/QUARANTINE/VLAN_MOVE/PORT_ISOLATE/RATE_LIMIT 与故障注入，用于回归与恢复演练 | 保持 |
| 华为 VRP 真实设备 | 支持（范围限定） | 仅 S5720S-28P-PWR-LI-AC / VRP 5.170 / V200R011C10SPC600 的 `PORT_ISOLATE`（`shutdown`）已按 D4 验证 | 仅按 [device-lab.md](device-lab.md) 档位支持；其他型号不承诺 |
| 高风险动作审批、双人复核、生效窗口与自动到期 | 支持（M2-04 基线） | 规则 action_type/action_target/require_approval 传入 FAIL 检测结果与 compliance.result.v1（#199）；V9 迁移新增 action 审批状态/窗口/有效期与 action_approval 复核表（含租户/区域 RLS）；数据面审批门禁、2 人复核、单人替代声明、拒绝/逾期不可执行、生效窗口到期自动回滚与审批审计链；控制面 `POST /api/v1/actions/{actionId}:approve` 提供 RBAC、幂等、校验与审计；真实主链 E2E 覆盖待审批→审批/拒绝/逾期/窗口到期与故障场景；M2-01 staging 复验发现并修复已审批动作中断暂停恢复缺陷（#232/PR #233），M2-07 基线覆盖自动审批链路 | M6 目标环境复验（#189 关闭，见 #201/#202；本地 staging 复验见 staging-k3s §11） |
| RATE_LIMIT / ALLOW 设备执行 | RATE_LIMIT 支持（M3 开发态模拟器）；ALLOW 为策略语义 | `action.command.v1`/Proto/OpenAPI 与模拟适配器执行枚举已包含 `RATE_LIMIT`（默认 `10mbit`，支持回读/回滚）；`ALLOW` 在处置消费端跳过动作生成，不产生设备指令 | 仅模拟器本地验证；真实厂商限速命令与目标环境验证纳入 M6 生产级验收 |
| 配置快照、差异与一键恢复（FR-ENF-07） | 未支持 | 无完整实现与验收 | 不在 M2 试点；后续 R1/P1 |
| 准入联动（802.1X/MAB/Portal/RADIUS CoA/DHCP） | M3-06 开发态已实现协议替身与 NAC 测试替身（不替代现网对接） | 属 R2/M3；现网对接与目标环境验证纳入 M6 生产级验收 | M3-06、M3-10 |

### 3.5 告警、审计与报表

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| 基础告警与失败终态审计 | 支持（M1 证据） | 设备拒绝/回滚/重试耗尽等告警与审计通过；仅本地指标/告警路由 | M2-03 本地验证告警规则与降级；外部通道 M6 接入 |
| 告警生命周期状态机与通知闭环 | 支持（M2-04 基线 + M2-03 本地验证） | V10 迁移新增区域 `alert/alert_event/alert_notification`（FORCE RLS）；状态机 `NEW→ACKNOWLEDGED→ESCALATED→RESOLVED→CLOSED` 与 `NEW→RESOLVED`，非法迁移 409；去重聚合、按级别自动升级阈值、处置/对账/投递/证书/容量告警源监控、查询与处理 API（RBAC/幂等/控制面与区域审计）、通知重试 3 次后降级并产生失败告警；M2-03 补齐维护窗口/静默延迟通知（`ALERT_MAINTENANCE_WINDOWS`、窗口内保留告警与事件、`alert.notification.deferred` 审计、窗口结束补发）、Webhook HMAC 签名（`ALERT_WEBHOOK_SECRET`）与本地 Compose 失败降级演练（`.artifacts/m2-03-obs/`）；主链 E2E 覆盖处置失败告警确认/升级/解决/关闭与对账告警同步 | 外部商业通知通道与升级对象现场接入由 M6（原 M2-03 目标环境部分）；Alertmanager/生命周期完整抑制策略后续运营扩展（#190 已关闭，见 #204/#205） |
| 审计双链、篡改/删尾/整链删除检测、待补写恢复 | 支持（M1 证据） | 恢复演练与 staging 授权 smoke 通过，双链最终有效；M2-05 备份-恢复后审计前缀指纹与双链校验通过，并可继续追加终态审计 | M6 目标环境复验（本地 M2-01/05 已验证） |
| L3 明文查看审计与权限 | 支持（M1 证据） | VIEWER/AUDITOR L3 403、operator 明文查看写审计；M2-08 当前基线抽查确认 VIEWER 403、OPERATOR 返回脱敏值并写审计 | 角色映射本地已完成（#207/#208，#182 关闭）；企业 IdP 现场接入归 M6 |
| 审计查询与链校验 | 支持（M1 证据） | 审计页、Trace/设备过滤与双链校验通过；M2-08 当前基线抽查双链 `valid=true`（敏感访问后 control-plane length 13→16） | 已由 M2-08 当前基线复验（见 [m2-acceptance.md](m2-acceptance.md) §4） |
| 审计导出水印/签名/审批 | 未支持 | UC-06 导出闭环未实现 | 不在 M2 试点；后续 R1/R2 |
| 冷热分层、WORM 3 年、根哈希归档 | 未支持 | 属 R2/M3 | M3-07 |
| 报表与订阅 | 未支持 | 属 R2/M3 | M3-08 |

### 3.6 治理、门户与可观测

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| RBAC 四角色与权限边界 | 支持（M1 证据，本地） | ADMIN/operator/auditor/observer 权限矩阵与 axe/越权用例通过；OIDC 组映射与拒绝用例本地准备已完成（#207/#208），真实 IdP 由 M2-02 接入 | [#182](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/182) |
| 门户页面与五态 | 支持（M1 证据 + M3-11 本地/测试验证） | M1 六页 `/devices`、`/compliance-results`、`/actions`、`/audit`、`/rules`、`/runtime` 五态/角色/axe/Playwright 回归基线保持；M3-11 新增 `/alerts` 告警中心并扩展 `/actions` 审批交互与 OIDC 登录页，七页均具备加载/空/无权限/部分失败/超时状态与 axe 回归 | M6 目标环境复验；门户品牌/主题/实时推送/国际化归 M4-05 |
| R1 门户运营页面（动作审批、告警生命周期、OIDC 登录/会话） | 支持（M3-11 本地/测试验证；后端能力由 M2-02/M2-04 提供） | `/actions`：待审批筛选/详情、双人复核与单人替代（单人替代变更单号必填）、生效窗口/逾期展示、幂等键重放提示、403/409/422 错误处理、审批记录与审计可见（含审计页 action.approve 入口）；`/alerts`：告警列表/详情/事件时间线（含 NOTIFICATION_FAILED 通知失败告警）、ACK/ESCALATE/RESOLVE/CLOSE 合法迁移、非法迁移 409 处理与审计提示；OIDC：接入 `/api/v1/auth/login|callback|session|refresh|logout`，生产按服务端会话派生租户/区域/角色、不发送伪造身份头、写请求带 CSRF，401/503/依赖失败/登录失败提示符合状态规范；本地 DEV（`import.meta.env.DEV`）或本地 Compose 显式 dev 构建参数（`VITE_AUTH_MODE=dev-headers`）保留测试身份选择器，生产构建与发布默认不启用；角色矩阵、L3 默认脱敏、租户/区域隔离与单测/axe/Playwright 覆盖通过 | [#242](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/242)（M3-11）；验证范围限本地/测试，真实企业 IdP/AD 与目标环境验证归 M6 |
| M3 治理与运营页面（策略/灰度、名单、联邦聚合、报表、用户权限管理） | 未支持 | 当前门户仅含上述页面；策略/灰度、名单高级能力、联邦聚合、报表订阅与用户/权限管理页面随 M3-03/04/05/08 及用户权限管理后端 API 另行交付 | M3-12（[#243](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/243)；用户管理后端如不实现需评审豁免） |
| 指标、结构化日志、trace 与脱敏 | 支持（M1 证据 + M2-03 本地验证） | 本地 Prometheus、JSON 指标、trace 透传与脱敏测试通过；Helm 可选 Prometheus Operator ServiceMonitor（control-plane `/actuator/prometheus`、data-plane `/metrics`，默认关闭，frontend 禁止启用）与静态正反例已验证（#212）；M2-03 本地 Compose 演练验证三抓取 job UP、15 条告警规则（含容量类）、死信告警 firing 与 Alertmanager 静默、采集→检测→Outbox→处置→审计 trace_id 一致、JSON 日志与指标脱敏（`.artifacts/m2-03-obs/`）；本地 k3d 临时安装 CRD 后验证 ServiceMonitor server-side dry-run/apply 与 frontend 拒绝（`.artifacts/m2-03-k3d/`） | 目标 APM/日志产品、真实外部告警通道、目标集群 ServiceMonitor/Prometheus Operator 采集与多副本告警演练由 M6（原 M2-03 #183 目标环境部分） |
| APM、外部告警通道、ServiceMonitor | 外部阻塞（M6） | 本地 Prometheus/Alertmanager、签名 Webhook 夹具与 ServiceMonitor 模板已通过本地 Compose/k3d 验证；商业产品选型、外部接收渠道与目标集群权限未就绪 | M6（原 M2-03） |
| 实时推送、断线重连、品牌定制、中英双语 | 未支持 | 属 R3/M4 | M4-05（不在 M2/M3 试点范围） |

### 3.7 部署、灾备与供应链

| 能力项 | 结论 | 当前证据/边界 | 归属（M2 本地/代码路径；目标环境归 M6） |
|---|---|---|---|
| 本地单节点 K3s staging | 支持（M1 证据） | 迁移、RLS、NetworkPolicy、四类 smoke 与重启恢复；不等同生产高可用 | 不作为 M2 目标环境验收替代 |
| 目标生产形态环境、多节点/托管中间件、Ingress/TLS、GitOps | 外部阻塞（M6） | 当前只有本地单节点；目标主机/集群、配额/网络未就绪；生产 values/Secret 引用、Argo CD 清单、预检脚本与 D/E 配置/脚本已准备（#213/#217/#219，静态与本地验证通过） | M6（原 M2-01 #181 目标环境部分） |
| 备份恢复、故障切换与重建 | 外部阻塞（M6） | M2-05 已在 `main@454b479` 本地 k3d staging 完成备份-恢复演练（备份 68.698 s/恢复 69.144 s，恢复后计数与审计前缀一致并继续处置与审计），修复 FORCE RLS 备份账号（`tcgp-db-backup` 临时 Pod）与 `pg_restore --dbname` 缺陷；runbook §5.2/§5.3/§5.4/§5.5 补齐 A/B/C 与 D/E 操作及 F-06 单点风险清单；Compose D 脚本回归通过；目标环境故障切换与 RPO/RTO 未验证 | M6（原 M2-05 #185 目标环境部分；证据见 recovery-drill.md §4） |
| 镜像不可变 digest、SBOM、cosign、发布审批与回滚 | 支持（M2-06 本地/CI 与正式 Release v0.6.1 证据） | `.github/workflows/release.yml` 已实现四镜像不可变 tag/digest、SBOM、cosign 签名与 SPDX SBOM attestation、`prod` 审批、Trivy `CRITICAL,HIGH` 阻断门禁与 `finalize-release` 自校验；`verify-release.sh` 的 `CHECK_IMAGES=1` 校验签名/attestation/多架构并由 `test_release_scripts.py` 伪工具 fixture 覆盖，`test_release_workflow.py` 静态门禁接入 CI；正式 [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1)（`main@6ec88e3`）7 个资产、4 镜像 digest、cosign 签名/attestation 与多架构校验通过（`.artifacts/m2-06-release/`）；GitHub 开放高危/Code Scanning/Secret Scanning 告警 0（`.artifacts/m2-06-supply-chain/`）；F-07、Release 触发修复、回归测试、ADR-0001 与 D8 复核均完成 | 目标环境发布/回滚现场演练归 M6；v0.6.0 及更早历史发布不作为验收资产 |
| 目标环境容量与 SLO 基线 | 外部阻塞（M6） | 本地 2,000 终端基线已形成（`main@1b78954`：检测 P95 226.614ms/P99 246.53ms，含审批处置 P95 1776.708ms），M2-07 已固化为回归基线、容量模型草稿与本地 SLO 说明（[perf-baseline.md](perf-baseline.md)）；目标环境未测 | M6（原 M2-07 #187 目标环境部分） |
| 无高危漏洞、密钥/依赖门禁、D8 触发复核 | 支持（M2-06 证据） | 正式 Release v0.6.1（`main@6ec88e3`）7 资产、4 镜像不可变 digest、cosign 签名与 SPDX SBOM attestation、多架构与 `verify-release.sh` 校验通过；发布流水线 Trivy `CRITICAL,HIGH` 阻断门禁与 finalize 自校验；GitHub Dependabot high/critical 0、Code Scanning 0、Secret Scanning 0；F-07 已关闭，D8 复核维持选项 A（[m2-acceptance.md](m2-acceptance.md) §3） | M2-06 已完成；目标环境发布/回滚现场演练归 M6 |

## 4. P0 缺口清单与承接 Issue

下列为试点支持矩阵内的 P0 缺口，均已关联 M2 跟踪与 M2-04：

| ID | 缺口 | 关联需求 | 影响 | 承接 Issue |
|---|---|---|---|---|
| GAP-M2-04-01 | Syslog TLS 与 HTTP Pull TLS/mTLS 传输加密 | FR-ING-01、NFR-SEC-01 | 生产采集链路不能满足全链路加密 | 已关闭：[#188](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/188)，见 runbook 采集 TLS/mTLS 配置 |
| GAP-M2-04-02 | 高风险处置动作审批、双人复核、生效窗口与自动到期 | FR-ENF-05 | 自动阻断动作缺少完整审批约束闭环 | 已关闭：[#189](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/189)（#199/#201/#202），见 V9 迁移、[runbook.md](runbook.md) 审批配置与主链 E2E |
| GAP-M2-04-03 | 告警生命周期状态机与通知闭环 | FR-ALT-01/02 | 告警不可完整确认、升级、关闭，外部通道未闭环 | 已关闭：[#190](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/190)（#204/#205），见 V10 迁移、[runbook.md](runbook.md) 告警配置与主链 E2E；外部通道 M2-03 |
| GAP-M2-04-04 | 试点接入字段字典与脱敏样例回归 | FR-NRM-01/04、FR-ING-01 | 真实试点报文字段差异可能导致解析失败或口径漂移 | 已关闭：[#191](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/191)，见 [m2-pilot-ingest-field-dictionary.md](m2-pilot-ingest-field-dictionary.md) |

M2-02（真实身份/KMS 本地适配）、M2-03（可观测/告警本地代码路径）、M2-01/05/07（本地配置、备份脚本、容量回归）与 M2-06（供应链）由独立工作包承接，不在本表重复建 Issue；目标环境现场接入、HA/灾备、容量/SLO 与试点上线验证由 [M6](milestone-6-issues.md) 承接。

> 门户前端缺口说明（V1.20）：动作审批、告警中心/生命周期、OIDC 登录/会话页面以及 M3 治理运营页面为 M2 收口后识别的 R1/M3 门户缺口，不属于 M2-04 的 P0 缺口、未计入 M2 完成范围；已纳入 [milestone-3-issues.md](milestone-3-issues.md) V1.2 的 M3-11（[#242](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/242)）/M3-12（[#243](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/243)）Issue 提案，门户定制/实时推送/国际化仍归 M4-05。

## 5. 边界与不移项

以下能力不在 M2 试点，仍保留在系统设计目标中，由后续里程碑或触发式决策承接；不视为对系统设计的豁免，也不计入 M2 已完成范围：

- **M3/R2**：3 区域与多区域部署、区域 72 小时自治与对账、灰度/定时下发、高级名单、联邦查询、准入联动、WORM 冷热归档、报表订阅、1 万终端性能与混沌；并含 M2 收口后补齐的门户运营页面缺口（M3-11 审批/告警/OIDC 登录会话；M3-12 随 M3 后端能力交付治理运营页面）。
- **M4/R3**：10 万终端与 50,000 EPS、行为基线与模型治理、合规标准库、SLO/错误预算、完整灾备、门户品牌/实时推送/国际化、成本优化；其中门户定制/实时推送/国际化归 M4-05，不重复承接 M3-11/M3-12。
- **持续/后续 R1 收口**：其余采集协议、完整策略编排、质量分、审计导出审批等，按后续 Issue/ADR 评审安排（完整策略编排 UI 的运营页面部分随 M3-11/M3-12 推进，未实现前不写成已支持）；被动指纹、单规则超时隔离、配置快照与 RATE_LIMIT 模拟器执行已随 M3 系统设计功能补齐进入开发态，真实厂商适配与目标环境验证仍纳入 M6 生产级验收。
- **外部触发**：正式等保测评与外部渗透按 D8 触发条件执行，不在当前计划内启动。

任何将上述能力提前纳入 M2 的需求，必须更新本矩阵、评估对退出条件与依赖的影响，并按 [roadmap.md](roadmap.md) §6 变更流程记录。

## 6. 验收与变更

- 本矩阵作为 M2-04 的冻结基线，并随 M2-08 收口作为 M2 支持矩阵基线归档，后续变更需同步更新 M2-04 Issue 与本文件修订记录；
- P0 缺口关闭后，需以当前代码基线 SHA、可重复命令、原始输出与环境边界更新 §3 状态；
- V1.20 为 M2 收口后的规划归属同步，不改变 M2 验收结论；门户前端缺口由 M3-11/M3-12 承接，状态在后续里程碑实现并验收后再更新；
- V1.21 仅同步 M3-11 门户运营页面本地/测试实现与验证口径，不改变 M2 验收结论；M3-12 治理运营页面与 M4-05 门户定制/实时推送/国际化仍按原归属推进；
- M2 最终验收以 [m2-acceptance.md](m2-acceptance.md)、[milestone-2-issues.md](milestone-2-issues.md) 的 G-M2-01～G-M2-08 和 [roadmap.md](roadmap.md) §6 为准；
- 文档修改须通过 `python3 scripts/check_docs.py` 与 `make verify-strict`；禁止在文档或仓库中写入真实凭证与 L2–L4 数据。

## 7. 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-22 | 首次冻结 M2 单区域试点范围、R1 支持矩阵、P0 缺口与承接 Issue（#188～#191） | 开发者 | M2 范围/支持矩阵基线 |
| V1.1 | 2026-12-22 | #191 字段字典与合成样例回归完成，更新 Syslog/HTTP Pull 字段字典状态并关闭 GAP-M2-04-04 | 开发者 | M2 范围/支持矩阵基线 |
| V1.2 | 2026-12-22 | #188 Syslog TLS 与 HTTP Pull TLS/mTLS 实现并测试通过，更新支持矩阵并关闭 GAP-M2-04-01 | 开发者 | M2 范围/支持矩阵基线 |
| V1.3 | 2026-12-22 | #199 规则动作/审批要求传递到检测结果与契约，更新高风险审批状态；#189 执行闭环继续开放 | 开发者 | M2 范围/支持矩阵基线 |
| V1.4 | 2026-12-22 | #201/#202 完成动作审批状态机、双人复核/单人替代声明、审批 API、生效窗口与自动到期、审计与主链 E2E；冻结试点“默认关闭未经审批自动阻断”口径并关闭 GAP-M2-04-02 | 开发者 | M2 范围/支持矩阵基线 |
| V1.5 | 2026-12-22 | #204/#205 完成告警状态机、去重聚合、自动升级、通知重试/降级/失败告警、查询与处理 API、审计与主链 E2E；关闭 GAP-M2-04-03，外部通知通道验证留 M2-03 | 开发者 | M2 范围/支持矩阵基线 |
| V1.6 | 2026-12-22 | #207/#208 完成 M2-02 本地 OIDC 技术准备（PKCE、JWKS 校验/轮换、组映射/最小权限/ADMIN 独占/MFA 声明拒绝、会话 Cookie/CSRF/登出/刷新轮换与租户区域校验）并经本地标准 OIDC 测试 IdP 验证；真实 IdP/AD、break-glass 与外部 KMS/Vault 仍外部阻塞 | 开发者 | M2 范围/支持矩阵基线 |
| V1.7 | 2026-12-22 | #210 补齐外部 KMS/Vault 与 break-glass 接入清单（runbook §7.3.1）、ADR-0001 镜像流水线暂不拆分评估结论与 D8 M2 复核记录；未改变外部阻塞口径 | 开发者 | M2 范围/支持矩阵基线 |
| V1.8 | 2026-12-22 | #212 补齐 Helm ServiceMonitor 模板与静态正反例；#213 补齐生产部署预检脚本与检查清单；#214 补齐 Release 解析/产物校验脚本回归测试并接入 CI；#215 补齐目标环境备份/恢复/故障切换 runbook 操作清单；目标环境接入、演练与发布验收仍外部阻塞 | 开发者 | M2 范围/支持矩阵基线 |
| V1.9 | 2026-12-23 | M2 重新基线：M2 聚焦 R1 功能与本地/标准组件可验证代码路径，目标生产环境验证与单区域试点上线归 M6；D/E 明确为单区域试点默认最小规模生产形态 | 开发者 | M2 范围/支持矩阵基线 |
| V1.10 | 2026-12-23 | M2-02 数据面 Vault Transit KMS 适配器实现并通过本地契约测试（配置/启动 fail-closed、轮换/历史读取/懒重加密、故障与鉴权反例）；企业 Vault 现场接入与 HMAC 盐 KDF 改造仍待后续 | 开发者 | M2 范围/支持矩阵基线 |
| V1.11 | 2026-12-23 | M2-02 HMAC 盐 KDF 改造完成：KMS `DeriveHMACSalt` 按 `KDF(租户主密钥, region_id)` 派生（fake 与 Vault Transit hmac 语义一致），身份派生器内存缓存并在启动时 fail-closed，不落库/不导出；盐轮换双写/索引重建与企业 Vault 现场接入仍待后续 | 开发者 | M2 范围/支持矩阵基线 |
| V1.12 | 2026-12-23 | M2-02 HMAC 盐轮换双写窗口与索引重建完成：KMS 盐派生产出支持版本（fake `RotateHMACKey` / Vault Transit `key_version`），`L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION` 显式开启双写窗口，V11 新增过渡列并双写双读，`dataplane rebuild-hmac` 分批校验重建且不可映射 fail-closed；本地契约与 PostgreSQL 集成测试通过；企业 Vault 现场接入与过渡列 contract 清理仍待后续 | 开发者 | M2 范围/支持矩阵基线 |
| V1.13 | 2026-12-23 | M2-02 break-glass 应急账号完成本地代码路径：PBKDF2 校验器 Secret 文件、OIDC ADMIN 双人审批（请求人不可自批）、24h TTL/过期、登录与全操作强制审计和 P1（CRITICAL）告警、紧急吊销即时失效；启动断言要求 OIDC 启用且测试请求头关闭；本地标准 OIDC 端到端与状态机单测通过；多副本共享状态与离线审批现场流程归 M6 | 开发者 | M2 范围/支持矩阵基线 |
| V1.14 | 2026-12-23 | M2-07 在 `main@1b78954` 完成 2,000 终端本地主链回归（含 M2-04 审批链路合成审批）、容量模型草稿与本地 SLO 基线说明；更新来源限流/背压与目标环境容量/SLO 状态口径，目标环境验收仍归 M6 | 开发者 | M2 范围/支持矩阵基线 |
| V1.15 | 2026-12-23 | M2-01 在 `main@454b479` 完成本地 k3d staging 复验（镜像 digest、迁移 8→11、重复部署幂等、四类 smoke）并修复审批中断恢复缺陷 #232；M2-05 完成本地 k3d 备份-恢复演练并修复 K3s 备份/恢复脚本 FORCE RLS 账号与 `--dbname` 缺陷；更新相关支持矩阵状态与 runbook §5.4/§5.5 F-06 风险清单，目标环境验收仍归 M6 | 开发者 | M2 范围/支持矩阵基线 |
| V1.16 | 2026-12-23 | M2-03 完成本地可观测与告警代码路径验证：维护窗口延迟通知、Webhook HMAC 签名与失败降级、容量类 Prometheus 告警规则、Compose 演练（trace/日志/指标脱敏、死信告警 firing、Alertmanager 静默）、本地 k3d ServiceMonitor 模板对象验证；更新 §3.5/§3.6 证据与边界，外部 APM/通道/目标集群采集仍归 M6 | 开发者 | M2 范围/支持矩阵基线 |
| V1.17 | 2026-12-23 | M2-06 补齐发布供应链门禁与验证：Trivy 高危阻断、SPDX SBOM attestation、finalize 自校验、verify-release 镜像签名/架构/attestation 正反例、release workflow 静态测试接入 CI；GitHub 高危漏洞/密钥/Code Scanning 清零与 prod 审批环境核对；更新 §3.7 供应链状态，正式 Release 资产待发布 PR 与人工审批 | 开发者 | M2 范围/支持矩阵基线 |
| V1.18 | 2026-12-23 | M2-06 完成正式 v0.6.1 Release：修复 v0.6.0 演练暴露的镜像基础漏洞/Tomcat CVE 与 Chart 打包问题后，7 个资产、4 镜像不可变 digest、cosign 签名/SPDX SBOM attestation、多架构校验通过；更新 §3.7 供应链状态与边界（目标环境发布/回滚仍归 M6） | 开发者 | M2 范围/支持矩阵基线 |
| V1.19 | 2026-12-23 | M2-08 收口：更新事实基线为 M2 代码验证基线 `main@a94ea85` 与 M2 冻结/验收状态；同步 M2-02 本地 OIDC/KMS 与 M2-06 供应链已完成口径（#182 关闭、D8/F-07 完成、目标环境/发布回滚仍归 M6）；引用 [m2-acceptance.md](m2-acceptance.md) 验收报告 | 开发者 | M2 范围/支持矩阵基线 |
| V1.20 | 2026-12-23 | M2 收口后前端缺口规划同步：在 §3.6/§4/§5 记录审批、告警中心、OIDC 登录/会话与治理运营页面缺口，归属 M3-11/M3-12（Issue 提案）与 M4-05（门户定制/实时推送/国际化）；不改变 M2 验收结论 | 开发者 | M2 范围/支持矩阵基线 |
| V1.21 | 2026-12-23 | M3-11 门户运营页面本地/测试验证同步：更新 §3.6 门户七页、动作审批交互、告警中心生命周期/通知失败告警与 OIDC 登录/会话/刷新/登出及本地 DEV 测试身份边界；角色矩阵/L3/租户区域隔离/axe/Playwright 回归通过；不改变 M2 验收结论，目标环境与真实企业 IdP 联调仍归 M6 | 开发者 | M2 范围/支持矩阵基线 |
| V1.22 | 2026-12-23 | 本地 Compose 开发前端显式传入 `VITE_AUTH_MODE=dev-headers` 构建参数，修复生产构建默认不启用测试身份选择器导致本地 Compose 无法登录的问题；生产发布流水线默认不传该参数，并增加静态门禁校验；不改变 M2 验收结论 | 开发者 | M2 范围/支持矩阵基线 |
| V1.23 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
