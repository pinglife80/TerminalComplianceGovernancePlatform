# ADR-0012 门户实时推送采用 SSE 实现（FR-POR-03 开发态）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0012 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 系统设计 V1.4 §4.3、§5.12、FR-POR-03；STD-FE-001、STD-API-001 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-25 |
| 关联文档 | [#293](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/293)（M4-05） |
| 决策者 | 门户前端、控制面与安全负责人 |
| 关联 Issue | [#293](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/293)（M4-05） |
| 状态说明 | accepted（2026-12-25 M4-05 开发态） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 背景

系统设计 §5.12 与 FR-POR-03 描述“门户实时推送与断线重连（WebSocket）”，订阅告警、处置状态与节点状态，断线指数退避重连（1 秒至 30 秒）。当前 R3 门户实时需求为服务端向浏览器的单向增量推送，不包含浏览器到服务端的命令通道；同时：

- 门户写操作与控制面 API 依赖请求头携带租户/区域/角色（本地 trusted headers 联调）或同源 Cookie + CSRF（OIDC 会话），浏览器原生 `WebSocket` API 无法自定义请求头；
- 既有 BFF 通过 HTTP 统一鉴权、错误码与数据域校验，SSE 可复用同一 `TenantContextFilter`、`AuthorizationService` 与 `Standard Error` 语义；
- Compose/Nginx 与 K8s Ingress 对 `text/event-stream` 的透传成熟，不引入额外网关升级协议配置。

## 选项

| 选项 | 描述 | 优点 | 缺点 |
|---|---|---|---|
| A | 严格按设计使用 WebSocket | 与设计文字完全一致，支持双向通信 | 浏览器无法附带身份头，需额外握手令牌或查询参数，扩大鉴权面；当前无双向业务需求 |
| B | 使用 SSE（`text/event-stream`）承载单向事件推送，保留 1s–30s 指数退避重连与轮询降级 | 复用 HTTP 鉴权/错误码/数据域；可携带 `Accept`/身份头；实现与测试简单；Nginx/Ingress 透传成熟 | 仅服务端到客户端单向；与设计文字“WebSocket”存在表述差异 |
| C | 同时维护 SSE 与 WebSocket 双通道 | 兼容两种接入 | 维护与测试成本翻倍，无业务收益 |

## 决策

采用选项 B：

1. 控制面提供 `GET /api/v1/bff/events`（`text/event-stream`），连接时执行 `alert:read` 鉴权并按 `enforcement:read`/`node:read` 裁剪事件；事件按当前租户/区域推送告警、处置与节点状态摘要，不包含设备明细与 L3 明文；授权失败返回 JSON 403 `AUTHZ_403`。
2. 门户 `useRealtimeEvents` 按 `eventId` 去重、按当前租户/区域过滤陈旧事件；断线按 1s→2s→4s→8s→16s（上限 30s）指数退避重连，连续失败 3 次进入 15 秒轮询降级并继续尝试恢复 SSE。
3. 若后续需要双向实时通道（例如门户内远程操作/协同编辑），另立 Issue 与 ADR 评估 WebSocket，并复用同一鉴权、审计与数据域约束，不在现有通道上引入隐式双向能力。

## 后果

**正面**

- 实时推送复用既有 HTTP 鉴权与数据域边界，无握手令牌或查询参数泄露身份的风险；
- 前端、控制面与 Playwright 均有自动化验证（SSE 去重/过滤/退避/降级、鉴权失败、无 L3 明细）。

**负面与约束**

- 与系统设计 §5.12“WebSocket”文字存在实现差异，由本 ADR 记录；该差异已按 #306 在 M5-05 等价性复核中结案，不再作为开发态缺口；
- SSE 为单向推送，客户端操作仍通过既有 REST 接口并携带幂等键/CSRF；
- 代理层长连接超时与心跳（控制面 10 秒心跳）需在目标环境网关联调中验证，相关生产级验证归 M6-08。

## M5-05 / #306 等价性复核结论（2026-12-25）

复核范围：FR-POR-03（实时推送与断线重连）、FR-POR-02 与 NFR-I18N-01，对照系统设计 §5.12 与 STD-FE-001 §6/§9。

| 需求要素 | SSE 当前实现 | 等价性判断 | 证据 |
|---|---|---|---|
| 订阅告警、处置状态、节点状态 | `GET /api/v1/bff/events` 推送 `alert`/`action`/`node` 事件摘要，按当前租户/区域过滤，无 L3 明细 | 满足：三类事件均覆盖，权限裁剪与数据域与 REST 一致 | 控制面 `EventStreamControllerIntegrationTest`；`useRealtimeEvents.ts`；门户“实时告警流”与列表失效刷新 |
| 断线指数退避重连（1s–30s） | 1s→2s→4s→8s→16s（上限 30s）指数退避重连 | 满足：退避区间与抖动上限一致 | `useRealtimeEvents.test.ts`；`backoffDelay` 单元测试 |
| 事件去重与陈旧事件过滤 | 按 `eventId` 去重并限制 500 条窗口；按 `tenantId`/`regionId` 过滤 | 满足 | 同上 |
| 轮询降级 | 连续失败 3 次进入 15 秒轮询刷新告警/处置/节点查询，并继续尝试恢复 SSE | 满足 | `useRealtimeEvents.test.ts`；`PortalLayout` 轮询失效逻辑 |
| 双向实时通道 | 无浏览器到服务端实时命令需求；写操作经 REST + 幂等键 + CSRF + 审计 | 当前 R3 范围无缺口；如未来出现双向协同/远程操作需求，另立 Issue 与 ADR 评估 WebSocket | 系统设计 §5.12 门户写操作、§6.1 REST 写接口与幂等审计约定 |

**结论**：在开发/测试环境的 R3 门户范围内，SSE 实现与 FR-POR-03 的功能语义（单向实时推送、去重、按租户/区域收敛、1–30s 退避重连、轮询降级）等价满足；保留 ADR-0012 的 SSE 选型，不升级双向 WebSocket，系统设计中的“WebSocket”表述差异作为已记录、已复核的受控偏差关闭。目标环境 Ingress/Nginx 长连接超时、心跳与多副本负载均衡现场验证仍归 M6-08，不在本次开发态结论内。
