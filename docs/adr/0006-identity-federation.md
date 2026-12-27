# ADR-0006 采用 OIDC + AD/LDAP 联邦的身份源与登录方式

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0006 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 系统设计方案 V1.4 第 5.12、6.1 节；playbook §2.8 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-19 |
| 关联文档 | D2 身份源、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81) |
| 决策者 | 架构组、安全负责人 |
| 关联 Issue | D2 身份源、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81) |
| 状态说明 | accepted（2026-12-19 确认 D2） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 背景

门户与控制面需要统一认证与 RBAC。M1 为不阻塞开发使用开发桩请求头（`X-Tenant-Id`、`X-Region-Id`、`X-Roles`），生产环境不能信任客户端自报角色。平台同时要求：

- 用户来自企业目录，离职禁用后应快速失效。
- 审计员、安全管理员等敏感角色需要更强认证。
- 区域断网时不影响已登录会话的本地授权判断。
- 单人运维模式下不建设独立身份源。

## 选项

| 选项 | 描述 | 优点 | 缺点 |
|---|---|---|---|
| A | 仅 OIDC | 接入简单，组映射由 IdP 声明 | 目录同步与组治理依赖 IdP，离职禁用链路不完整 |
| B | OIDC + AD/LDAP 联邦 | 登录与目录治理分离，组映射可审计 | 需要维护 IdP 连接器与组映射 |
| C | 本地账号为主 | 无外部依赖 | MFA、登出、令牌轮换与审计成本最高，不满足企业治理 |

## 决策

采用选项 B：

1. **登录协议**：OIDC Authorization Code + PKCE。前端不保存 access token/refresh token；由 BFF 建立 `HttpOnly + Secure + SameSite=Lax` 会话 Cookie。
2. **目录同步**：企业 IdP 通过 LDAP/SCIM 连接器同步 AD 用户与组；平台只消费 `groups` 声明，不直连 AD。
3. **角色映射**：

   | IdP 组 | 平台角色 | 说明 |
   |---|---|---|
   | `tcgp-security-admin` | ADMIN | 规则发布、审批、回滚；必须独占，出现组合时拒绝登录并告警 |
   | `tcgp-operator` | operator | 设备与处置只读、L3 明文查看（触发审计） |
   | `tcgp-auditor` | auditor | 设备、处置与审计查询 |
   | `tcgp-observer` | observer | 处置状态只读 |

   未匹配组默认拒绝；多组取最小权限并集；组声明缺失或解析失败时拒绝登录。
4. **MFA 与会话**：ADMIN 与 auditor 强制 WebAuthn/TOTP；绝对会话 8 小时、空闲 30 分钟；刷新令牌单次使用并轮换；支持 RP-initiated logout。
5. **上下文声明**：IdP 返回 `tenant_id` 与 `region_ids`；控制面校验用户属于所选租户/区域后才注入 `TenantContext`。生产关闭 `X-Roles` 请求头直通，仅测试 profile 保留。
6. **Break-glass**：每个环境最多 1 个本地应急账号，凭证存 KMS/Vault，双人审批后启用，TTL 24 小时；登录与全部操作强制审计并触发 P1 告警。
7. **令牌校验**：JWKS 签名、`iss`/`aud`/`exp`/`nbf` 校验，时钟偏差 60 秒；密钥轮换期间保留双密钥窗口。

```mermaid
sequenceDiagram
  participant U as 用户
  participant P as 门户/BFF
  participant I as 企业 IdP
  participant D as AD/LDAP
  U->>P: 访问门户
  P->>I: OIDC Authorization Code + PKCE
  I->>D: 目录认证与组查询
  I-->>P: ID Token（groups/tenant/region）
  P->>P: 校验签名与组映射，建立会话 Cookie
  P-->>U: 返回门户
```

## 后果

**正面**

- 认证、MFA 与离职禁用由企业 IdP 统一治理，平台不保存密码。
- 组映射显式可审计，满足最小权限与审计员独立授权。
- 区域断网时已建立会话仍可按本地缓存的角色判断运行。

**负面与缓解**

- IdP 不可用将阻断新登录：保留 break-glass，已登录会话不受影响。
- 组命名与租户声明依赖 IdP 配置：上线前执行组映射演练与回滚脚本。
- 本地应急账号是高风险面：双人审批、短 TTL、全量审计与告警。

## 落地约束

| 项 | 约束 |
|---|---|
| 配置项 | `AUTH_OIDC_ISSUER`、`AUTH_OIDC_CLIENT_ID`、`AUTH_OIDC_AUDIENCE`、`AUTH_GROUP_CLAIM`；密钥仅从 KMS/Vault 注入 |
| 角色来源 | 生产只接受 ID Token 组声明；`X-Roles` 仅 `local`/`test` profile 可用 |
| 会话 | Cookie 不落 localStorage；CSRF 使用 SameSite + 双提交令牌 |
| 审计 | 登录、登出、拒绝授权、break-glass 启用与角色变更均写审计 |
| 测试 | M1 桩账号保留在测试 profile；新增组映射与越权拒绝的集成测试 |

## 开发/演示环境补充（2026-12-26）

- 生产人员登录决策不变：仍仅企业 OIDC IdP + AD/LDAP 联邦，不新增平台本地自建账户体系。
- 为本地开发/演示与 E2E 能真实执行 OIDC 登录，`deploy/compose/docker-compose.dev.yml` 内置 Keycloak 测试 IdP（`deploy/compose/keycloak/tcgp-realm.json`，演示账号与组映射见 runbook §1；固定 `amr=["pwd","otp"]` 仅用于覆盖 MFA 断言）。测试 IdP、演示账号与本地客户端密钥仅限开发/演示，禁止进入生产 profile、生产配置与发布流水线。
- 控制面新增可选 `AUTH_OIDC_INTERNAL_ISSUER`，仅用于服务端回连内网 IdP 的发现/令牌/JWKS 调用；浏览器授权与登出端点仍使用对外 `AUTH_OIDC_ISSUER`，未配置时与原 issuer 相同。

## 待确认

- 企业 IdP 厂商与租户域名（采购/对接阶段确认）。
- `groups`、`tenant_id`、`region_ids` 的实际声明名称。
- break-glass 保管人与双人审批流程。

## 参考

- `docs/design/system-design.md` 第 5.12、6.1、8.3 节。
- `docs/decision-list.md` D2。
- `docs/adr/0004-kms-vault.md`。
