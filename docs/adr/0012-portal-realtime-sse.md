# ADR-0012 门户实时推送采用 SSE 实现（FR-POR-03 开发态）

| 项 | 内容 |
|---|---|
| 状态 | accepted（2026-12-25 M4-05 开发态） |
| 日期 | 2026-12-25 |
| 决策者 | 门户前端、控制面与安全负责人 |
| 关联 Issue | [#293](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/293)（M4-05） |
| 适用基线 | 系统设计 V1.4 §4.3、§5.12、FR-POR-03；STD-FE-001、STD-API-001 |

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

- 与系统设计 §5.12“WebSocket”文字存在实现差异，由本 ADR 记录；M5 全量符合性验收需据此核对 FR-POR-03；
- SSE 为单向推送，客户端操作仍通过既有 REST 接口并携带幂等键/CSRF；
- 代理层长连接超时与心跳（控制面 10 秒心跳）需在目标环境网关联调中验证，相关生产级验证归 M6-08。
