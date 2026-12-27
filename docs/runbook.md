# 系统运维管理手册（Runbook）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-RB-001 |
| 版本 | V2.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.1 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-27） |
| 发布日期 | 2026-12-27 |
| 关联文档 | docs/user-manual.md；docs/deployment-topologies.md；docs/disaster-recovery.md；docs/metrics.md；docs/recovery-drill.md；docs/design/system-design.md；规范/项目部署运维最佳实践规范.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-27 | 修正形态 D secret 文件权限说明（目录 0700、文件 0644 以适配非 root 容器）；补充控制面健康检查与前端依赖顺序说明 | 开发者 | 部署运维 |
| V1.2 | 2026-12-27 | 补充形态 D 数据面功能开关（LISTS/AUTONOMY/DATASOURCE/AUDIT_ARCHIVE）与依赖、前端安全头/source map/包体预算/夜间浏览器与视觉回归门禁 | 开发者 | 部署运维 |
| V1.3 | 2026-12-27 | 修正漏洞 SLA 工作流读取 Dependabot 告警所需 `vulnerability-alerts: read` 权限说明 | 开发者 | 部署运维 |
| V2.0 | 2026-12-27 | 正式化升级为《系统运维管理手册》：补充目的/范围/引用/术语、运维管理流程、集中巡检与证书密钥轮换清单、告警 Runbook 索引与检查清单、评审与演练记录；保留历史章节编号与开发态验证记录 | 开发者 | 运维手册 |

本手册是终端合规治理平台（TCGP）的正式运维管理手册与 Runbook 总入口，覆盖部署、回滚、巡检、故障处置、值班升级、备份恢复与演练。所有生产变更必须先在 staging 验证，并记录变更单号；最终用户操作指引见 [docs/user-manual.md](user-manual.md)，目标环境生产验收边界归 M6。

## 目的与范围

- **目的**：为运维、值班、发布负责人与审计人员提供统一的运维管理要求、可执行步骤、告警 Runbook 索引、检查清单与培训演练记录入口，确保系统在部署、变更、故障和灾备场景下可重复、可审计地恢复。
- **读者**：运维/值班/SRE、发布负责人、安全合规与审计人员、开发交付负责人；最终用户与业务支持人员使用 [docs/user-manual.md](user-manual.md)。
- **范围**：覆盖系统设计 V1.4 定义的 A/B/C/D/E 部署形态；开发/测试/本地 staging 验证记录与目标生产环境约定在本文中明确区分，目标环境现场验收仍按 M6 与 `docs/milestone-6-issues.md` 执行。
- **不适用范围**：不包含业务功能使用指南、规则编写教学、代码开发流程（见 `docs/playbook.md`）与设计决策记录（见 `docs/adr/`）。

## 规范性引用

- [系统设计方案](design/system-design.md)（SDS-TCGP-V1.4）§11、§12、§13
- [项目部署运维最佳实践规范](../规范/项目部署运维最佳实践规范.md)（STD-OPS-001）
- [项目文档编写管理最佳实践规范](../规范/项目文档编写管理最佳实践规范.md)（STD-DOC-001）
- [playbook.md](playbook.md)（TCGP-PLAY-001）§7 文档规则、§14 发布、§15 自检
- [disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)、[deployment-topologies.md](deployment-topologies.md)、[metrics.md](metrics.md)
- [ADR-0007](adr/0007-middleware-selection.md)、[ADR-0009](adr/0009-compose-single-host.md)、[ADR-0010](adr/0010-minimal-production-modes.md)、[ADR-0016](adr/0016-design-realization-deviations.md)

## 术语与缩略语

| 术语 | 定义 |
|---|---|
| 中心 / 控制面 | 负责全局治理、门户 BFF、鉴权、审计与配置下发的中央服务（Control Plane） |
| 区域 / 数据面 | 部署在区域侧、负责采集、检测、处置与本地自治的数据服务（Data Plane） |
| 形态 D / E | 形态 D 为 Compose 单机受限生产部署（ADR-0009）；形态 E 为 K3s 单节点最小生产部署（ADR-0010） |
| L3 脱敏 | 终端敏感字段默认脱敏展示，原始值需受控授权并写审计 |
| 区域自治 / 对账 | 中心不可达时区域按最后已知状态继续运行，恢复后对版本/策略/名单进行差异对账与冲突确认 |
| 急停 | 通过受控接口立即停止自动处置的应急机制，需审批、原因与审计留痕 |
| Break-glass | 应急账号激活流程，限时、限权、留痕，事后 24 小时内复核 |
| RPO / RTO | 恢复点目标 / 恢复时间目标；目标口径见 §5.6 与 `docs/deployment-topologies.md` |
| SLO / 错误预算 | 服务级别目标与可消耗错误预算；预算耗尽可触发发布冻结 |
| Go/No-Go | 上线前检查结论；所有 P0 项通过方可 Go（见附录 B） |

> 当前边界（2026-12-23，M2-03 本地验证）：M1 已完成重新验收，最终代码验证基线为 `main@1787fb2691169465b870bbc0251f6bc267f24f6d`，main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892) 全绿（命令矩阵见 [final-acceptance.md](final-acceptance.md)）。#148 已按用户授权以本地单节点 K3s `tcgp-staging` 完成部署、迁移、NetworkPolicy、四类真实 staging smoke 与重启恢复验证（记录与边界见 [staging-k3s.md](staging-k3s.md)）；本地单节点 K3s **不等同于托管云 staging/生产集群**。真实单区域 Compose 主链、恢复演练与 2,000 终端性能基线的最终 SHA 证据已归档（见 §3.5、§3.6 与 [recovery-drill.md](recovery-drill.md)、[perf-baseline.md](perf-baseline.md)），历史 demo 输出不替代验收；本文生产部署、证书、Ingress 控制器与外部服务内容仅描述已有配置、本地验证结果或目标约定，不代表已在托管云/生产环境验证（Ingress 控制器与 cert-manager TLS 未在本地集群验证）。区域 72 小时自治/恢复后 5 分钟对账属于 M3 目标；当前没有告警自动创建 Issue 能力，真实企业 IdP 接入与生产 Vault 现场接入尚未完成（OIDC 协议、组映射与会话本地技术准备已完成并经本地标准 OIDC 测试 IdP 验证，见 §3；数据面 Vault Transit KMS 适配器已实现并经本地契约测试，见 §7.3.1；企业 IdP/KMS 现场联调与 break-glass 现场验证归 M6）。M2-03 已在本地 Compose 完成 Prometheus/Alertmanager 规则、签名 Webhook 失败重试降级、维护窗口延迟通知、死信容量告警、静默与 trace/日志脱敏演练（见 §5.1、§7.2 与 [metrics.md](metrics.md)）；外部商业 APM/告警通道与目标集群采集仍由 M6 现场接入验收。

## 1. 本地启动

```bash
docker compose -f deploy/compose/docker-compose.dev.yml up -d --build
make contract-check
make verify
make smoke
```

> **对外端口**：开发 Compose 已在文件中直接固定应用端口映射（不再使用 override 文件），且 `postgres`/`redis`/`kafka` 不向宿主机暴露端口：`control-plane` → `127.0.0.1:18080:8080`，`data-plane` → `127.0.0.1:18081:8081`，`frontend` → `15173:8080`（监听所有网卡，供非本机访问门户），`keycloak` → `18083:8080`（本地测试 IdP）。容器内通信仍使用 `control-plane:8080`、`data-plane:8081`、`postgres:5432`、`kafka:9092`、`keycloak:8080`。
>
> 访问入口：Web `http://localhost:15173`（本机亦可 `http://127.0.0.1:15173`）、控制面 `http://127.0.0.1:18080`、数据面 `http://127.0.0.1:18081`、Keycloak 管理控制台 `http://localhost:18083/admin`（仅本地开发，`local-admin` / `keycloak123456`）。如需通过非 `localhost` 地址（如宿主机 IP）访问并登录，在 Compose 项目目录创建 `deploy/compose/.env`（已被 `.gitignore` 忽略）或在执行 `docker compose` 时注入 `DEV_PUBLIC_HOST=<宿主机 IP/域名>`；`KC_HOSTNAME`、`AUTH_OIDC_ISSUER` 与 `AUTH_OIDC_REDIRECT_URI` 会同源切换为 `http://${DEV_PUBLIC_HOST:-localhost}:<端口>`，未设置时默认 `localhost` 保持 CI/E2E 兼容。清理旧运行环境并重新部署使用 `docker compose -f deploy/compose/docker-compose.dev.yml down -v --remove-orphans` 后再执行 `up -d --build`。
>
> **本地开发登录（Keycloak 测试 IdP）**：开发 Compose 的 `keycloak` 服务导入 `deploy/compose/keycloak/tcgp-realm.json`（realm `tcgp`，client `tcgp-portal`，本地测试 realm 的 `redirectUris`/`webOrigins`/`post.logout.redirect.uris` 在显式 localhost 项外追加 `*` 以允许任意宿主机地址登录，仅限本地开发），控制面默认 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`、`AUTH_OIDC_ENABLED=true`（对外 `AUTH_OIDC_ISSUER=http://${DEV_PUBLIC_HOST:-localhost}:18083/realms/tcgp`，容器内回连 `AUTH_OIDC_INTERNAL_ISSUER=http://keycloak:8080/realms/tcgp`，回调 `AUTH_OIDC_REDIRECT_URI=http://${DEV_PUBLIC_HOST:-localhost}:15173/api/v1/auth/callback`），前端以 `VITE_AUTH_MODE=oidc` 构建，点击“使用 OIDC 登录”完成 Authorization Code + PKCE。预置账号（仅开发/演示，禁止用于生产）：`operator` / `operator123456`（OPERATOR）、`admin` / `admin123456`（ADMIN）、`auditor` / `auditor123456`（AUDITOR）、`viewer` / `viewer123456`（VIEWER）；测试 IdP 统一固定 `tenant_id=11111111-1111-4111-8111-111111111111`、`region_ids=["22222222-2222-4222-8222-222222222222"]`、`amr=["pwd","otp"]` 以覆盖单租户/单区域与 MFA 声明断言，不代表生产 IdP 配置。真实登录 E2E：`bash tests/e2e/oidc-login.sh`（隔离端口 25173/28090/28091，启动 Keycloak/控制面/前端并运行 Playwright 登录、角色映射与退出登录断言）。非浏览器主链/性能/混沌/恢复测试需要受信任测试头，由 `tests/e2e/docker-compose.mainline.yml` 与 `docker-compose.recovery.yml` 显式设置 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true` 且 `AUTH_OIDC_ENABLED=false`；生产 profile 仍关闭测试头、强制企业 OIDC（ADR-0006）。

> 本地开发/测试资源建议（默认本地自建，不需要托管云或生产级资源）：轻量编码/单服务建议至少 4 vCPU / 8 GiB RAM（工程建议，未作为项目验收基线）；完整 Compose 主链、E2E、恢复演练与本地 K3s staging 的最小推荐基线为 **8 vCPU / 30 GiB RAM / 100 GiB 可用 SSD**（磁盘为建议值；8 vCPU / 30 GiB 已在 M1 主链、恢复与 2,000 终端基线实测通过）；更高本地压测或并行环境建议 16 vCPU / 64 GiB 并独占主机。A/B/C 目标生产形态、最小约束、优劣与本地/目标性能测试推荐统一见 [deployment-topologies.md](deployment-topologies.md)。

前端：Compose 已包含 `frontend` 容器（Nginx 静态托管 `dist` 并将 `/api` 反向代理到 `http://control-plane:8080`，宿主机端口 15173）。本地开发 Compose 默认以 `VITE_AUTH_MODE=oidc` 构建，通过内置 Keycloak 测试 IdP 走真实 OIDC 登录（见上文）；仅自动化测试覆盖层在非浏览器场景显式使用 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true`。生产发布流水线与默认 `docker build` 不传 `VITE_AUTH_MODE`，生产构建默认不启用测试身份选择器（门户使用 OIDC 会话）。如需 Vite 热更新开发，先停止 Compose frontend 服务，再执行 `cd frontend && pnpm install && pnpm dev`（本地 DEV 默认保留测试身份回退，如需真实登录显式 `VITE_AUTH_MODE=oidc`；`/api` 代理目标按控制面实际端口调整，默认 Compose 控制面宿主机端口为 18080）。容器内生产构建可单独验证（默认不启用测试身份选择器；仅本地测试联调可显式传 `--build-arg VITE_AUTH_MODE=dev-headers`，禁止用于生产）：
```bash
docker build -f frontend/Dockerfile -t tcgp-frontend:local .
docker run --rm -p 15173:8080 tcgp-frontend:local
```
控制面：Compose 以 `demo` Profile 启动控制面（容器端口 8080，宿主机 `127.0.0.1:18080`），提供仅本地使用的审计写入端点；BFF 通过 `DATA_PLANE_URL`（默认 `http://localhost:8081`，Compose 内为 `http://data-plane:8081`）聚合区域数据面只读接口。
数据面：Compose 以 `DEMO_MODE=true` 启动数据面（容器端口 8081，宿主机 `127.0.0.1:18081`），挂载 `tests/e2e/rules` 演示规则；E2E 旅程端点 `POST /api/v1/demo/journey` 仅在 demo 模式注册。配置 `POSTGRES_DSN` 时额外暴露 `GET /api/v1/devices`、`GET /api/v1/compliance-results`、`GET /api/v1/actions` 只读查询端点与 `GET /api/v1/devices/{deviceIdHash}/sensitive?field=hostname|ip|mac`（L3 明文短时解密，must 经控制面 `device:sensitive:read` 鉴权与审计），由控制面 BFF 聚合。

门户 Web 联调（M1 六页 + M3-11 门户运营页面）：前端 7 个页面分别为设备资产、检测结果、处置状态（含待审批列表/详情、通过/拒绝、双人复核/单人替代、生效窗口与幂等重放）、告警中心（列表/详情、ACK/ESCALATE/RESOLVE/CLOSE、409 非法迁移与通知失败告警）、规则治理、审计查询与 M1 运行验证，所有请求仅经控制面 BFF `/api/v1/**`。本地 Compose 默认以 `VITE_AUTH_MODE=oidc` 构建并经内置 Keycloak 测试 IdP 走真实 OIDC 登录；本地 DEV（`cd frontend && pnpm dev`）保留测试身份回退，自动化测试覆盖层/显式 `VITE_AUTH_MODE=dev-headers` 测试构建保留测试身份选择器并透传 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`/`X-User-Id`（开发 Compose 默认控制面关闭该请求头）；生产构建默认（`pnpm build`/发布镜像，未传该参数）不启用测试身份选择器，门户通过 `GET /api/v1/auth/session` 获取服务端会话派生租户/区域/角色，不发送或信任伪造身份头，登录/登出/刷新走 `/api/v1/auth/login|callback|refresh|logout`，写请求携带 `Idempotency-Key` 与双提交 `X-CSRF-Token`；OIDC 未启用或 401/503 时按登录页状态提示且不降级测试身份。`/runtime` 聚合 `GET /api/v1/bff/runtime`（控制面 + 数据面 health/ingest/detection/enforcement/metrics）并可触发 `POST /api/v1/demo/journey?failure=command_rejected|readback_mismatch`，成功后设备、检测结果、处置指令与审计记录均可在对应页面联调查看；`/actions` 审批调用 `POST /api/v1/actions/{actionId}:approve`；`/alerts` 调用 `GET /api/v1/alerts`、`GET /api/v1/alerts/{alertId}` 与 `POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close`；`/rules` 提供 `GET /api/v1/rules:releases`、校验、发布、审批、ACK 与回滚；`/audit` 调用 `GET /api/v1/audit` 与 `GET /api/v1/audit:verify`。角色对应关系：中心管理员=ADMIN（全部权限，含规则写入、告警写入与敏感查看）、区域运营=OPERATOR（含 `device:sensitive:read`、`enforcement:execute`、`alert:write`，无 `rule:write`）、审计员=AUDITOR（含 `audit:export`、`alert:read`，无敏感查看/告警写入）、只读观察员=VIEWER（仅只读权限）；默认 L3 脱敏，查看明文必须由服务端鉴权并写入审计链；审批/告警操作前后端均写审计，前端提示审计结果并提供审计查询入口。
如需源码方式单独启动，数据面示例：
`DEMO_MODE=true DEMO_CONTROL_PLANE_URL=http://localhost:8080 DETECTION_TENANT_ID=11111111-1111-4111-8111-111111111111 REGION_ID=22222222-2222-4222-8222-222222222222 DETECTION_RULES_PATH=../tests/e2e/rules DETECTION_IDENTITY_PEPPER=<32 字节以上> DETECTION_HMAC_KEY=<独立 32 字节以上密钥> go run ./cmd/dataplane`。
采集接入默认关闭，按需设置以下环境变量：

| 变量 | 默认 | 说明 |
|---|---|---|
| `INGEST_SYSLOG_UDP_ADDR` / `INGEST_SYSLOG_TCP_ADDR` | 空 | RFC5424 Syslog 明文监听地址，如 `:5514`；生产试点应关闭明文监听并改用 TLS |
| `INGEST_SYSLOG_TLS_ADDR` | 空 | RFC5424 over TLS 监听地址，如 `:6514`；启用时必须配置证书/私钥文件 |
| `INGEST_SYSLOG_TLS_CERT_FILE` / `INGEST_SYSLOG_TLS_KEY_FILE` | 空 | 服务端证书与私钥文件路径（由 Secret 挂载注入，禁止写入仓库/镜像/ConfigMap） |
| `INGEST_SYSLOG_TLS_CLIENT_CA_FILE` | 空 | 非空时强制客户端证书验证（mTLS），CA 文件由 Secret 挂载注入 |
| `INGEST_PULL_URL` | 空 | HTTP Pull 数据源地址；`INGEST_PULL_INTERVAL` 默认 `30s`；生产必须使用 `https://` 且 `INGEST_PULL_REQUIRE_TLS=true` |
| `INGEST_PULL_CA_FILE` | 空 | HTTP Pull 自定义 CA 文件；为空时使用系统根证书 |
| `INGEST_PULL_CLIENT_CERT_FILE` / `INGEST_PULL_CLIENT_KEY_FILE` | 空 | 成对配置时启用 Pull mTLS，文件由 Secret 挂载注入 |
| `INGEST_PULL_REQUIRE_TLS` | `false` | 为 `true` 时拒绝非 `https://` URL；生产试点必须设为 `true` |
| `INGEST_WEBHOOK_ADDR` | 空 | 内置 `webhook` 插件（HTTP Push）监听地址，如 `:18090`；非空时启用并必须同时配置 `INGEST_WEBHOOK_TOKEN`，缺失则启动 fail-closed |
| `INGEST_WEBHOOK_PATH` | `/api/v1/ingest/webhook` | Webhook 接收路径（必须以 `/` 开头且不超过 256 字符） |
| `INGEST_WEBHOOK_SOURCE_ID` | `webhook-default` | Webhook 默认数据源 ID（1–128 字符） |
| `INGEST_WEBHOOK_TOKEN` | 空 | Webhook 共享令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；请求使用 `Authorization: Bearer <token>` 或 `X-Webhook-Token` |
| `INGEST_WEBHOOK_MAX_BODY_BYTES` | `1048576` | Webhook 单请求正文上限（1024–8388608）；非法值启动 fail-closed |
| `INGEST_DHCP_UDP_ADDR` | 空 | 内置 `dhcp` 插件（DHCPv4 原生 UDP 接入）监听地址，如 `:6767`（Compose 默认启用）；非空时启用 |
| `INGEST_DHCP_SOURCE_ID` | `dhcp-default` | DHCP 插件默认数据源 ID（1–128 字符），见 §4.44 |
| `INGEST_DNS_UDP_ADDR` / `INGEST_DNS_TCP_ADDR` | 空 | 内置 `dns` 插件（DNS 原生 UDP/TCP 接入）监听地址，至少配置一个；Compose 默认启用容器内 UDP/TCP `:5353` |
| `INGEST_DNS_SOURCE_ID` | `dns-default` | DNS 插件默认数据源 ID（1–128 字符），见 §4.45 |
| `INGEST_RADIUS_UDP_ADDR` | 空 | 内置 `radius` 插件（RADIUS 计费请求原生 UDP 接入）监听地址，如 `:1813`；非空时启用并必须同时配置 `INGEST_RADIUS_SECRET`，缺失则启动 fail-closed |
| `INGEST_RADIUS_SECRET` | 空 | RADIUS 共享密钥（16–128 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.46 |
| `INGEST_RADIUS_SOURCE_ID` | `radius-default` | RADIUS 插件默认数据源 ID（1–128 字符） |
| `INGEST_SNMP_UDP_ADDR` | 空 | 内置 `snmp` 插件（SNMP Trap/Inform 原生 UDP 接入）监听地址，如 `:1162`（Compose 默认启用容器内 `:1162`）；非空时启用 |
| `INGEST_SNMP_COMMUNITY` | 空 | SNMP v1/v2c 团体字（≤64 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；配置监听地址时与 `INGEST_SNMP_V3_USER` 至少提供其一 |
| `INGEST_SNMP_V3_USER` | 空 | SNMP v3 允许的用户名（≤128 字符）；未配置 USM 口令时为 noAuthNoPriv，配置口令后按 authNoPriv/authPriv 常量时间校验，见 §4.47 |
| `INGEST_SNMP_V3_AUTH_PROTOCOL` | 空（默认 `SHA`） | SNMP v3 USM 认证协议：`MD5`/`SHA`（`SHA1`）/`SHA256`/`SHA512`；仅配置 `INGEST_SNMP_V3_AUTH_PASS` 时生效，非法协议启动 fail-closed |
| `INGEST_SNMP_V3_AUTH_PASS` | 空 | SNMP v3 USM 认证口令（8–128 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；非空即开启 authNoPriv（配置 `INGEST_SNMP_V3_PRIV_PASS` 后升级为 authPriv） |
| `INGEST_SNMP_V3_PRIV_PROTOCOL` | 空（默认 `AES`） | SNMP v3 USM 加密协议：`AES`（`AES128`，RFC 3826 AES-128-CFB）；仅配置 `INGEST_SNMP_V3_PRIV_PASS` 时生效，非法协议启动 fail-closed |
| `INGEST_SNMP_V3_PRIV_PASS` | 空 | SNMP v3 USM 加密口令（8–128 字符，经 Secret 注入）；配置时必须同时配置 `INGEST_SNMP_V3_AUTH_PASS` 与 `INGEST_SNMP_V3_USER` |
| `INGEST_SNMP_SOURCE_ID` | `snmp-default` | SNMP 插件默认数据源 ID（1–128 字符） |
| `INGEST_FLOW_UDP_ADDR` | 空 | 内置 `flow` 插件（NetFlow v5/v9、IPFIX 与 sFlow v5 原生 UDP 接入）监听地址，如 `:2055`（Compose 默认启用容器内 `:2055`；sFlow 场景可改为 `:6343`）；非空时启用 |
| `INGEST_FLOW_SOURCE_ID` | `flow-default` | 流数据插件默认数据源 ID（1–128 字符），见 §4.48 |
| `INGEST_TACACS_TCP_ADDR` | 空 | 内置 `tacacs` 插件（TACACS+ 计费请求原生 TCP 接入）监听地址，如 `:1049`（Compose 默认启用容器内 `:1049`）；非空时启用并必须同时配置 `INGEST_TACACS_SECRET`，缺失则启动 fail-closed |
| `INGEST_TACACS_SECRET` | 空 | TACACS+ 共享密钥（16–128 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.49 |
| `INGEST_TACACS_SOURCE_ID` | `tacacs-default` | TACACS+ 插件默认数据源 ID（1–128 字符） |
| `INGEST_PROMETHEUS_PULL_URL` | 空 | 内置 `prometheus_pull` 插件抓取的 Prometheus 文本暴露端点（`http(s)://`，如 `http://prometheus:9090/metrics`）；非空时启用并按 `INGEST_PROMETHEUS_PULL_INTERVAL` 周期抓取，见 §4.50 |
| `INGEST_PROMETHEUS_PULL_INTERVAL` | `30s` | Prometheus 抓取周期（须为正时长） |
| `INGEST_PROMETHEUS_PULL_TIMEOUT` | `10s` | Prometheus 抓取请求超时（须为正时长） |
| `INGEST_PROMETHEUS_PULL_SOURCE_ID` | `prometheus-pull` | Prometheus 抓取插件默认数据源 ID（1–128 字符） |
| `INGEST_PROMETHEUS_WRITE_ADDR` | 空 | 内置 `prometheus_write` 插件（Remote Write v1/v2 接收端点）监听地址，如 `:19091`（Compose 默认启用容器内 `:19091`）；非空时启用并必须同时配置 `INGEST_PROMETHEUS_WRITE_TOKEN`，缺失则启动 fail-closed |
| `INGEST_PROMETHEUS_WRITE_PATH` | `/api/v1/prometheus/write` | Remote Write 接收路径（须以 `/` 开头，≤256 字符） |
| `INGEST_PROMETHEUS_WRITE_TOKEN` | 空 | Remote Write 写入令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.50 |
| `INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES` | `4194304` | Remote Write 压缩请求体上限（1024–16777216 字节），超限返回 413 |
| `INGEST_PROMETHEUS_WRITE_SOURCE_ID` | `prometheus-write` | Remote Write 插件默认数据源 ID（1–128 字符） |
| `INGEST_OTEL_ADDR` | 空 | 内置 `otel_http` 插件（OpenTelemetry OTLP/HTTP JSON/Protobuf 接收端点）监听地址，如 `:4318`（Compose 默认启用容器内 `:4318`） |
| `INGEST_OTEL_GRPC_ADDR` | 空 | 可选 OTLP/gRPC 监听地址（如 `:4317`），与 `INGEST_OTEL_ADDR` 至少配置其一；支持 logs/metrics Export，与 HTTP 共用 `INGEST_OTEL_TOKEN`、请求体上限与进程内 TLS/mTLS；缺失令牌则启动 fail-closed |
| `INGEST_OTEL_TOKEN` | 空 | OTLP/HTTP 与 gRPC 写入令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.51 |
| `INGEST_OTEL_MAX_BODY_BYTES` | `4194304` | OTLP HTTP 请求体上限与 gRPC 单消息接收上限（1024–16777216 字节），超限返回 413 / ResourceExhausted |
| `INGEST_OTEL_SOURCE_ID` | `otel-http` | OTLP 插件默认数据源 ID（1–128 字符） |
| `INGEST_INFLUX_ADDR` | 空 | 内置 `influx_write` 插件（InfluxDB 行协议 HTTP 接收端点，兼容 Telegraf/Vector/自定义 SDK）监听地址，如 `:19093`（Compose 默认启用容器内 `:19093`）；非空时启用并必须同时配置 `INGEST_INFLUX_TOKEN`，缺失则启动 fail-closed |
| `INGEST_INFLUX_PATH` | `/api/v1/ingest/influx` | 自定义写入路径（须以 `/` 开头，≤256 字符）；插件同时兼容 `/write`（InfluxDB v1）与 `/api/v2/write`（InfluxDB v2）标准路径，见 §4.52 |
| `INGEST_INFLUX_TOKEN` | 空 | Influx 行协议写入令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；支持 `Authorization: Bearer`/`Token` 与 `X-Influx-Token` |
| `INGEST_INFLUX_MAX_BODY_BYTES` | `4194304` | 行协议请求体上限（1024–16777216 字节），超限返回 413 |
| `INGEST_INFLUX_SOURCE_ID` | `influx-write` | Influx 写入插件默认数据源 ID（1–128 字符） |
| `INGEST_FLUENT_TCP_ADDR` | 空 | 内置 `fluent_forward` 插件（Fluentd Forward v1 协议 TCP 接入，兼容 Fluentd/Vector/Logstash）监听地址，如 `:24224`（Compose 默认启用容器内 `:24224`）；非空时启用 |
| `INGEST_FLUENT_SOURCE_ID` | `fluent-forward` | Fluent Forward 插件默认数据源 ID（1–128 字符） |
| `INGEST_FLUENT_MAX_FRAME_BYTES` | `4194304` | 单个 msgpack 帧读取字节上限（1024–16777216），超限断开连接并丢弃，见 §4.53 |
| `INGEST_FLUENT_READ_TIMEOUT` | `60s` | 连接单帧读取超时（须为正时长），空闲超时断开 |
| `INGEST_BEATS_TCP_ADDR` | 空 | 内置 `beats` 插件（Beats/Lumberjack v2 协议 TCP 接入，兼容 Filebeat/Logstash beats 输入）监听地址，如 `:5044`（Compose 默认启用容器内 `:5044`）；非空时启用 |
| `INGEST_BEATS_SOURCE_ID` | `beats` | Beats 插件默认数据源 ID（1–128 字符） |
| `INGEST_BEATS_MAX_FRAME_BYTES` | `4194304` | 单个数据帧载荷上限（1024–16777216），超限断开连接并丢弃，见 §4.54 |
| `INGEST_BEATS_READ_TIMEOUT` | `60s` | 连接单帧读取超时（须为正时长），空闲超时断开 |
| `INGEST_BEATS_ACK_FLUSH_INTERVAL` / `INGEST_BEATS_MAX_UNACKED_FRAMES` | `100ms` / `1024` | Beats 窗口批量 ACK 超时刷新间隔（正时长）与未确认积压上限（1–65536）；达到窗口、积压上限或刷新间隔时回写最后序号 ACK，见 §4.54 |
| `INGEST_*_TLS_CERT_FILE` / `INGEST_*_TLS_KEY_FILE` / `INGEST_*_TLS_CLIENT_CA_FILE` | 空 | `webhook`/`prometheus_write`/`otel_http`/`influx_write`/`fluent_forward`/`beats` 适配器可选进程内 TLS/mTLS 证书文件（`*` 对应各前缀，如 `INGEST_WEBHOOK_*`）；默认关闭，证书与私钥须同时提供，配置客户端 CA 时强制 mTLS 校验，非法配置启动 fail-closed，证书文件变更热更新，见 §4.43/§4.50–§4.54 |
| `INGEST_RATE_PER_SEC` / `INGEST_BURST` | `1000` / `1000` | 单数据源令牌桶限流 |
| `INGEST_MAX_IN_FLIGHT` | `256` | 单数据源并发上限，超限按背压丢弃 |
| `INGEST_DLQ_SIZE` / `INGEST_DLQ_MAX_SAMPLE_BYTES` | `1000` / `4096` | 死信队列容量与原始样本上限 |
| `INGEST_OUTPUT_PATH` | 空 | 标准化事件 NDJSON 输出文件；为空时仅计数 |
| `DETECTION_RULES_PATH` | 空 | 规则 JSON 文件或目录；为空时关闭检测 |
| `DETECTION_TENANT_ID` | `tenant-local` | 检测作用域租户，规则 `scope.tenant` 需匹配或为 `*` |
| `DETECTION_IDENTITY_PEPPER` | 空 | 仅用于 device_id 的身份派生 pepper，至少 32 字节；启用检测时必需，仍经 Secret 注入（独立于字段/审计 HMAC 盐） |
| `DETECTION_HMAC_KEY` | 空 | 仅本地/测试 fake KMS 的租户主密钥材料，至少 32 字节；供 KDF 派生 HMAC 盐，不得复用 identity pepper；生产 Vault 模式不使用该变量（租户主密钥由 KMS 托管） |
| `L3_KMS_PROVIDER` | `fake` | L3 密钥 provider：`fake`（仅本地/测试）或 `vault`（Vault Transit，生产必需）；未配置为 `vault` 且缺少 fake 密钥时启动 fail-closed，禁止静默回落 |
| `L3_KMS_KEY_ID` | 空 | 区域 L3 密钥域名称；`vault` provider 必需（映射为 `<L3_VAULT_KEY_PREFIX><L3_KMS_KEY_ID>`），`fake` 未设时可回退 `L3_FAKE_KMS_KEY_ID` |
| `L3_HMAC_TENANT_KEY_ID` | `tenant-hmac` | 租户主密钥 keyID：由 KMS 按 `KDF(租户主密钥, region_id)` 派生字段/审计 HMAC 盐；`vault` 模式映射为 `<L3_VAULT_KEY_PREFIX><L3_HMAC_TENANT_KEY_ID>`，启动时预取盐做 fail-closed 校验 |
| `L3_HMAC_PREVIOUS_TENANT_KEY_ID` | 空 | HMAC 盐轮换双写窗口的上一代租户主密钥 keyID；仅轮换期间配置，为空时沿用当前 key；窗口关闭后必须移除 |
| `L3_HMAC_PREVIOUS_KEY_VERSION` | 空 | HMAC 盐轮换双写窗口的上一代密钥版本（KMS key version，如 `1`）；与上一代 keyID 至少配置一个即开启双写；新旧盐相同或版本不存在时启动 fail-closed |
| `L3_FAKE_KMS_KEY_ID` / `L3_FAKE_KMS_KEK` | 空 | 仅本地/测试 fake KMS 的区域密钥域与 KEK；生产 profile 禁止使用 |
| `L3_VAULT_ADDR` | 空 | Vault 地址；必须 `https://`，仅回环地址本地开发允许 `http://`；禁止包含凭证、query 或 fragment |
| `L3_VAULT_TOKEN` / `L3_VAULT_TOKEN_FILE` | 空 | Vault 短期令牌；优先 `L3_VAULT_TOKEN`，否则从 `L3_VAULT_TOKEN_FILE` 读取（建议 Secret 文件挂载）；二者至少一个，禁止写入仓库/日志 |
| `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | `transit` / 空 | Vault Transit 挂载点与 key 名称前缀；名称仅允许字母、数字、`-`、`_`、`.` |
| `L3_VAULT_NAMESPACE` | 空 | 可选 Vault Namespace |
| `L3_VAULT_TLS_CA_FILE` / `L3_VAULT_CLIENT_CERT_FILE` / `L3_VAULT_CLIENT_KEY_FILE` | 空 | 可选 Vault TLS CA 与 mTLS 客户端证书/私钥路径（证书与私钥需成对配置） |
| `L3_VAULT_TIMEOUT` | `5s` | Vault HTTP 请求超时；超时、5xx、鉴权失败均 fail-closed 且不回落 fake KMS |
| `L3_LEGACY_DECRYPTION_KEY` | 空 | 可选旧格式只读密钥，用于历史读取和懒重加密；不得回落到 identity pepper |
| `L3_MASK_PLACEHOLDER` | `***` | 对外视图脱敏占位符（FR-NRM-02、§5.2）；1–16 字符，禁止空白/控制字符与 `.`/`:`；非法值启动 fail-closed |
| `L3_MASK_HOSTNAME_PREFIX` / `L3_MASK_HOSTNAME_SUFFIX` | `2` / `2` | 主机名脱敏保留首/尾字符数；仅允许 `0–2`（0 为完全脱敏，不得弱于默认上限） |
| `L3_MASK_IPV4_OCTETS` | `2` | IPv4 脱敏保留前 N 段；仅允许 `0–2` |
| `L3_MASK_IPV6_SEGMENTS` | `1` | IPv6 脱敏保留首 N 段；仅允许 `0–1` |
| `L3_MASK_MAC_OCTETS` | `3` | MAC 脱敏保留 OUI 前 N 段（其余段固定 `**`）；仅允许 `0–3` |
| `L3_MASK_ACCOUNT_CHARS` | `1` | 账号脱敏保留首 N 字符；仅允许 `0–1` |
| `POSTGRES_DSN` / `KAFKA_BROKERS` | 空 | 两者同时配置时启用区域 PostgreSQL + Outbox + Kafka 持久化模式 |
| `DETECTION_OUTBOX_TOPIC` | `detected.results` | 检测结果 Kafka topic；CloudEvents type 为 `tcgp.compliance.result.v1` |
| `DETECTION_OUTBOX_INTERVAL` / `DETECTION_OUTBOX_BATCH_SIZE` | `1s` / `100` | relay 轮询间隔与单批读取上限 |
| `DETECTION_STORE_ATTEMPTS` / `DETECTION_OUTBOX_PUBLISH_ATTEMPTS` | `3` / `3` | 数据库写入与单轮 Kafka 投递重试次数 |
| `DETECTION_OUTBOX_BACKOFF` | `100ms` | 写入与投递的指数退避基数 |
| `DETECTION_RESULT_PATH` | 空 | 未配置 PostgreSQL 时的检测结果 NDJSON；为空时仅进程内幂等 |
| `DETECTION_EVENT_PATH` | 空 | 未配置 Outbox 时的事件 NDJSON；为空时仅计数 |
| `DETECTION_BUDGET` / `DETECTION_P95_BUDGET` | `2s` / `100ms` | 单事件评估预算与 P95 基线 |
| `DETECTION_RISK_WINDOW` | `5m` | 风险累计评估窗口（FR-DET-04，§5.4）：窗口内按风险权重（低1/中2/高3/严重5）× 置信度累加，同规则仅取最大贡献，阈值映射 CRITICAL≥10、HIGH≥6、MEDIUM≥3；非正值回落默认 5m |
| `AUTO_BLOCK_ENABLED` / `AUTO_BLOCK_LIST_ID` | `false` / 空 | FR-POL-05 自动拉黑总开关与目标名单 ID；启用时 `AUTO_BLOCK_LIST_ID` 必填且非空，默认关闭，见 §4.64 |
| `AUTO_BLOCK_FIELD` / `AUTO_BLOCK_TTL` | `ip` / `24h` | 自动拉黑写入字段（`ip` 或 `mac`）与条目到期时长（`1m`–`30d`），见 §4.64 |
| `AUTO_BLOCK_COMPLIANCE` / `AUTO_BLOCK_THREAT_RULES` | `true` / 空 | 合规失败触发自动拉黑开关；IDS/威胁检测规则 ID 前缀列表（逗号分隔，仅命中前缀的规则才归类为 `THREAT` 触发，其余为 `COMPLIANCE`） |
| `AUTO_BLOCK_BEHAVIOR_ANOMALY` | `false` | 行为异常触发自动拉黑显式开关；默认 false 以遵守 FR-AI-04“模型异常默认只告警不直接阻断”，见 ADR-0013/§4.64 |
| `ENFORCEMENT_APPROVAL_TTL` | `24h` | 待审批决策截止时长；逾期动作转 `REJECTED/EXPIRED` 并写审计，不可执行 |
| `ENFORCEMENT_EFFECTIVE_WINDOW` | `24h` | 审批通过后的默认生效窗口；到期自动回滚并写审计，续期必须重新审批 |
| `ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS` | `2` | 双人复核所需不同审批人数（仅支持 1 或 2；同一审批人重复提交幂等） |
| `ENFORCEMENT_SINGLE_OPERATOR_MODE` | `false` | 单人项目替代双人复核：阈值降为 1，审批必须提交 `changeTicket` 并在 `action_approval` 与审计记录声明；生产启用需变更单授权 |
| `ENFORCEMENT_WORKER_INTERVAL` | `2s` | 审批通过动作恢复执行与到期清理周期 |
| `ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD` | `5` | 按设备维度连续失败触发熔断的阈值（FR-ENF-03，系统设计 §5.7/§9.3）；非正值回落默认 5 |
| `ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT` | `30s` | 设备熔断打开持续时间；到期进入半开并只放行 1 次探测，探测成功关闭、失败立即重开；非正值回落默认 30s |
| `ALERT_WORKER_INTERVAL` | `2s` | 告警同步/自动升级/到期通知处理周期 |
| `ALERT_ESCALATE_HIGH` / `ALERT_ESCALATE_CRITICAL` | `15m` / `5m` | NEW 告警未确认一级自动升级阈值（升级至区域负责人） |
| `ALERT_ESCALATE_HIGH_SECOND` / `ALERT_ESCALATE_CRITICAL_SECOND` | `30m` / `15m` | 已升级告警二级自动升级阈值（升级至中心值班负责人；需大于一级阈值） |
| `ALERT_ESCALATION_TARGETS` | 空（默认 `region-owner` / `center-duty` 路由别名） | 两级升级对象路由别名，格式 `HIGH=区域负责人别名,中心值班别名;CRITICAL=一级,二级`；非法/重复/缺项启动失败；升级通知的 `alert_notification.target` 与 payload 携带该别名 |
| `ALERT_ESCALATION_CHANNELS` | 空（回落全局 `ALERT_NOTIFY_CHANNELS` / 自动顺序） | 按级别与升级等级选择通知渠道，格式 `HIGH=webhook,email/webhook,sms;CRITICAL=webhook,email,sms/primary`（`LEVEL=一级渠道/二级渠道`，渠道可选 `webhook,email,sms,im,log`，一级/二级用 `/` 分隔；未配置的级别回落默认渠道） |
| `ALERT_NOTIFY_MAX_ATTEMPTS` / `ALERT_NOTIFY_BACKOFF` | `3` / `1s` | 通知失败重试次数与指数退避基数 |
| `ALERT_WEBHOOK_URL` / `ALERT_WEBHOOK_TIMEOUT` | 空 / `3s` | 可选通知 Webhook；外部通道联调留待 M6（原 M2-03），M2 验证本地告警规则与降级；生产关闭或指向可信内网通道 |
| `ALERT_WEBHOOK_SECRET` / `ALERT_WEBHOOK_SECRET_FILE` | 空 | 可选 Webhook HMAC-SHA256 签名密钥（`X-TCGP-Timestamp` + `X-TCGP-Signature`）；仅由 Secret 注入，禁止写入仓库/ConfigMap/日志 |
| `ALERT_NOTIFY_CHANNELS` | 空（自动：已配置的 `webhook,email,sms,im` 顺序 + `log`） | 告警通知渠道顺序（`webhook,email,sms,im,log`）；主渠道重试 3 次后按剩余渠道顺序降级，最后回落 `log`；显式指定未配置渠道启动失败 |
| `ALERT_EMAIL_SMTP_ADDR` / `ALERT_EMAIL_FROM` / `ALERT_EMAIL_TO` / `ALERT_EMAIL_TIMEOUT` | 空 / 空 / 空 / `5s` | 告警邮件渠道（`FR-ALT-02`）：SMTP `host:port`、发件人、逗号分隔收件人；启用时 `from` 与 `to` 必填；支持 STARTTLS（最低 TLS 1.3）与 AUTH PLAIN |
| `ALERT_EMAIL_USERNAME` / `ALERT_EMAIL_PASSWORD` / `ALERT_EMAIL_PASSWORD_FILE` | 空 | 告警邮件 SMTP 认证账号与口令；口令仅由 Secret 注入，禁止写入仓库/ConfigMap/日志 |
| `ALERT_SMS_URL` / `ALERT_SMS_TIMEOUT` / `ALERT_SMS_SECRET` / `ALERT_SMS_SECRET_FILE` | 空 / `3s` / 空 | 告警短信 HTTP 网关（POST 告警摘要 JSON，`X-TCGP-Channel: sms`）；可选 HMAC-SHA256 签名密钥仅由 Secret 注入 |
| `ALERT_IM_URL` / `ALERT_IM_TIMEOUT` / `ALERT_IM_SECRET` / `ALERT_IM_SECRET_FILE` | 空 / `3s` / 空 | 告警即时通讯 Webhook（POST 告警摘要 JSON，`X-TCGP-Channel: im`）；可选 HMAC-SHA256 签名密钥仅由 Secret 注入 |
| `ALERT_MAINTENANCE_WINDOWS` / `ALERT_MAINTENANCE_WINDOWS_FILE` | 空 | 告警维护窗口 JSON 数组（`name`、`startsAt`/`endsAt` RFC3339、可选 `sources`/`levels`/`kinds`/`note`）；两者互斥，解析失败启动失败；运行期还支持通过 `GET/POST/DELETE /api/v1/alert-maintenance-windows` 管理动态窗口（V19 迁移，见 §4.14） |
| `ALERT_CAPACITY_BACKPRESSURE_THRESHOLD` / `ALERT_CAPACITY_DLQ_THRESHOLD` | `1000` / `100` | 接入背压/死信容量告警阈值 |
| `ALERT_CERT_WARNING` | `720h` | 证书到期预警窗口（采集证书及 `ALERT_CERT_FILES` 注入的额外证书文件路径） |
| `ALERT_CERT_FILES` | 空 | 额外监控证书文件路径（逗号分隔，可挂载控制面/内部 mTLS/Ingress 证书；仅读取文件元数据，不输出证书或私钥内容） |
| `ALERT_PLATFORM_OPS_INTERVAL` | `30s` | 平台运维告警（节点离线/磁盘/错误率）评估周期 |
| `ALERT_DISK_PATHS` | 空（Compose `/tmp`） | 磁盘使用率采集路径（逗号分隔，`statfs`） |
| `ALERT_DISK_WARNING_RATIO` / `ALERT_DISK_CRITICAL_RATIO` | `0.80` / `0.90` | 磁盘使用率 HIGH/CRITICAL 阈值（0–1） |
| `ALERT_ERROR_RATE_THRESHOLD` / `ALERT_ERROR_RATE_MIN_SAMPLES` | `0.02` / `20` | 接入/检测/处置窗口错误率告警阈值与最小样本数 |
| `ALERT_NOTIFY_TEMPLATES` / `ALERT_NOTIFY_TEMPLATES_FILE` | 空 | 告警通知模板 JSON（`default/email/webhook/sms/im/log` 的 `subject`/`body` 占位符模板）；两者互斥，未知字段/语法/占位符/主题控制字符/超长启动失败，见 §4.32 |
| `INSPECTION_ENABLED` / `INSPECTION_INTERVAL` / `INSPECTION_REPORT_DIR` | `false` / `1h` / `.artifacts/inspection` | 每日自动巡检报告开关、调度检查周期与报告目录（Compose/staging 使用 `/tmp/inspection`），见 §4.38 |
| `INSPECTION_CERT_FILES` / `INSPECTION_CERT_WARNING` | 空 / `720h` | 额外证书巡检目标（`label=path;...`，未配置时仅有采集证书目标）与到期预警窗口 |
| `INSPECTION_DISK_PATHS` / `INSPECTION_DISK_WARNING_RATIO` / `INSPECTION_DISK_CRITICAL_RATIO` | 空（回退 `ALERT_DISK_PATHS`） / `0.80` / `0.90` | 巡检磁盘路径与使用率告警/失败阈值 |
| `INSPECTION_BACKLOG_WARN` / `INSPECTION_BACKLOG_FAIL` | `100` / `1000` | 待处理积压（outbox/接入与处置死信/待发告警通知）告警/失败阈值 |
| `INSPECTION_BACKUP_DIR` / `INSPECTION_BACKUP_MAX_AGE` | 空 / `36h` | 备份产物目录（为空时备份项 `SKIPPED`）与最近备份最大允许年龄 |
| `INGEST_ERROR_POLICY_REFRESH_INTERVAL` | `30s` | 从区域数据源表刷新 `config.errorPolicy`（SKIP/DEGRADE/BLOCK）与数据源独立限流配置（`ratePerSecond`/`burst`/`maxInFlight`）的周期，见 §4.39 |
| `INGEST_DEDUP_TTL` / `INGEST_DEDUP_MAX_ENTRIES` | `24h` / `100000` | 事件 ID 去重 TTL（最大重放窗口）与内存去重表上限 |
| `INGEST_DEDUP_REDIS_ADDR` / `INGEST_DEDUP_REDIS_DB` / `INGEST_DEDUP_REDIS_PASSWORD[_FILE]` | 空 / `0` / 空（Compose `redis:6379`） | 可选 Redis 事件去重（`SET NX PX`，跨副本共享；Redis 故障回落本机内存去重）；口令仅由 Secret 注入 |
| `INGEST_PROCESS_PLUGINS_FILE` | 空 | 可选独立进程协议插件定义 JSON 文件（`name`/`command`/`args`/`enabled`/`config`），启动时注册并经 `POST ...:start` 启停，见 §4.40 |

采集 TLS/mTLS 约束：最低 TLS 1.3，代码不提供跳过证书校验开关；证书与私钥只通过文件路径从集群 Secret 挂载注入，生产 Helm values 不得出现证书内容。Kubernetes 部署需通过 `extraVolumes`/`extraVolumeMounts` 挂载只读 Secret，并把监听端口加入 `extraPorts` 与 `additionalFrom`（设备网段白名单）；示例值只写路径，不写密钥。校验脚本 `scripts/release/test_helm.py` 与 Go 测试覆盖自签 CA、错误 CA、mTLS 缺证书拒绝、重连、缺文件/非法配置与 HTTPS 强制；本地 Compose/CI 仍可使用 `http://pull-fixture` 与明文 Syslog，生产不得复用。

检测默认关闭。本地启用示例：
`DETECTION_RULES_PATH=../control-plane/src/main/resources/rules/samples DETECTION_IDENTITY_PEPPER=<32 字节以上> DETECTION_HMAC_KEY=<独立 32 字节以上密钥> go run ./cmd/dataplane`。
规则按 ID 取最高版本；同一 `event_id + rule_id + rule_version` 只产生一条结果。

高风险动作审批（M2-04 #189）：试点默认关闭未经审批的自动阻断，`BLOCK`/`QUARANTINE`/`VLAN_MOVE`/`PORT_ISOLATE` 等设备动作在 FAIL 检测结果后先持久化为 `CREATED + approval_state=PENDING`，未审批/拒绝/逾期/生效窗口外均不会进入设备执行。审批统一经控制面 `POST /api/v1/actions/{actionId}:approve`（需 `enforcement:execute` 权限与 `Idempotency-Key`，请求体 `approved`、`note`、可选 `validUntil`/`changeTicket`，控制面写入 `action.approve` 审计并经区域内部端点转发）；数据面将审批申请、审批/拒绝、审批逾期、生效窗口到期回滚写入区域审计哈希链，并在 `ENFORCEMENT_WORKER_INTERVAL` 周期内恢复已审批动作及执行到期清理。默认双人复核要求 2 名不同审批人；`ENFORCEMENT_SINGLE_OPERATOR_MODE=true` 时降为 1 人且必须填写 `changeTicket` 声明单人替代。生效窗口到期对 `EFFECTIVE` 动作自动补偿回滚，续期必须重新审批。本地/CI 主链 E2E 使用单人替代声明（`CHG-E2E-*`）覆盖待审批、审批执行、拒绝、逾期与窗口到期回滚；生产区域 Helm values 不默认开启单人模式，按组织审批能力显式配置。

告警生命周期与通知（M2-04 #190 / M2-03 本地验证）：区域数据面通过 V10 迁移持久化 `alert`、`alert_event`、`alert_notification`（租户/区域 FORCE RLS）。状态机为 `NEW → ACKNOWLEDGED → ESCALATED → RESOLVED → CLOSED`，允许 `NEW → RESOLVED`（自动恢复），其余迁移返回 409；去重键对活跃告警聚合计数，按级别阈值自动升级未确认告警。控制面接口为 `GET /api/v1/alerts`、`GET /api/v1/alerts/{alertId}`、`POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close`（需 `alert:read`/`alert:write` 与 `Idempotency-Key`，写控制面 `alert.*` 审计）；区域审计链记录 `alert.created/acknowledged/escalated/resolved/closed`、`alert.notification.failed` 与 `alert.notification.deferred`。Worker 周期同步 `action_alert` 为处置/对账告警、监控未发布 outbox 投递失败、接入背压/死信阈值与配置证书到期（`INGEST_SYSLOG_TLS_CERT_FILE`/`INGEST_PULL_CLIENT_CERT_FILE`）；告警创建与迁移生成通知任务，失败按 `ALERT_NOTIFY_BACKOFF` 指数退避重试至 `ALERT_NOTIFY_MAX_ATTEMPTS`（默认 3 次）后按 `ALERT_NOTIFY_CHANNELS` 顺序降级到下一渠道（支持 `webhook`、`email`、`sms`、`im`，最终回落 `log`），并生成 `NOTIFICATION_FAILED` 告警与审计，不吞错。Webhook/SMS/IM 配置密钥时按 `HMAC-SHA256(secret, timestamp + "." + payload)` 输出 `X-TCGP-Timestamp`/`X-TCGP-Signature`（SMS/IM 另带 `X-TCGP-Channel`），接收方校验时间窗与签名；邮件渠道通过 SMTP STARTTLS/AUTH PLAIN 仅发送告警摘要元数据（不含 L3 明文）。无密钥或非可信内网通道不得用于生产；真实外部 Webhook/邮件/短信/IM 平台可达性、证书与账号联调归 M6 目标环境专项。维护窗口命中告警时保留 `alert/alert_event` 与 `alert.created` 审计，通知保持 `PENDING`、不消耗重试次数并延迟到窗口结束，同时写 `alert.notification.deferred`；窗口结束后同窗口延迟通知按摘要合并补发（摘要仅含告警元数据与摘要，不含 L3 明文，见 §4.33）；配置示例（时间必须为当前维护窗口，禁止长窗口覆盖 P0/P1）：
```json
[{"name":"CHG-2026-001 区域维护","startsAt":"2026-12-23T00:00:00Z","endsAt":"2026-12-23T02:00:00Z","sources":["CAPACITY"],"levels":["HIGH"],"kinds":["INGEST_DEAD_LETTER"],"note":"变更单 CHG-2026-001"}]
```
演练：在 staging/本地制造一次处置失败或回读不一致告警，使用控制面 API 依次确认、升级、解决、关闭并查询 `alert_event` 与 `audit_record`；可重复执行 `bash scripts/release/observability-drill.sh` 覆盖 Prometheus/Alertmanager、签名 Webhook 失败重试降级、维护窗口延迟补发、死信容量告警与静默，证据归档 `.artifacts/m2-03-obs/`。外部商业通知通道与升级对象由 M6 现场接入（M2-03 验证本地告警规则、通知降级与演练记录）。

OIDC 认证（M2-02 本地技术准备 #207/#208）：控制面 BFF 已实现 OIDC Authorization Code + PKCE（`state`/`nonce`/`code_verifier` 一次性事务 Cookie 绑定）、发现文档与 JWKS 校验（`iss`/`aud`/`exp`/`nbf`/`nonce`，60 秒时钟偏差，未知 `kid` 强制刷新 JWKS 支持轮换窗口）、组映射与拒绝用例（未匹配组/缺组/缺 MFA 默认拒绝，ADMIN 组必须独占，多组取权限并集）、租户/区域声明校验、`HttpOnly + Secure + SameSite=Lax` 会话 Cookie（绝对 8h/空闲 30m）、写请求双提交 CSRF、RP-initiated 登出与单次刷新令牌轮换。接口：`GET /api/v1/auth/login`（302 跳转 IdP 并写短期 `TCGP_AUTH_TX`）、`GET /api/v1/auth/callback`（302 返回门户并下发 `TCGP_SESSION`/`TCGP_CSRF`）、`GET /api/v1/auth/session`、`POST /api/v1/auth/refresh`、`POST /api/v1/auth/logout`（后两者需 `Idempotency-Key` 与 `X-CSRF-Token`）；未启用 OIDC 时返回 503。启用配置（`tcgp.auth.oidc.*` / `AUTH_OIDC_*`）：`AUTH_OIDC_ENABLED=true`、`AUTH_OIDC_ISSUER`、`AUTH_OIDC_INTERNAL_ISSUER`（可选：容器内网访问发现/令牌/JWKS 的内部地址，浏览器授权/登出端点仍使用对外 `AUTH_OIDC_ISSUER`；未配置时与 `AUTH_OIDC_ISSUER` 相同）、`AUTH_OIDC_CLIENT_ID`、`AUTH_OIDC_CLIENT_SECRET`（仅由 Secret 注入）、`AUTH_OIDC_AUDIENCE`、`AUTH_OIDC_REDIRECT_URI`、`AUTH_OIDC_POST_LOGIN_REDIRECT`/`AUTH_OIDC_POST_LOGOUT_REDIRECT`、`AUTH_OIDC_SCOPE`、`AUTH_GROUP_CLAIM`（默认 `groups`）、`AUTH_OIDC_TENANT_CLAIM`/`AUTH_OIDC_REGION_CLAIM`/`AUTH_OIDC_AMR_CLAIM`、`AUTH_OIDC_COOKIE_SECURE`（默认 `true`，仅本地 HTTP 调试显式 `AUTH_OIDC_ALLOW_INSECURE_COOKIES=true`）、`AUTH_OIDC_SESSION_ABSOLUTE_TTL`/`AUTH_OIDC_SESSION_IDLE_TTL`/`AUTH_OIDC_AUTH_REQUEST_TTL`/`AUTH_OIDC_CLOCK_SKEW`/`AUTH_OIDC_HTTP_CONNECT_TIMEOUT`/`AUTH_OIDC_HTTP_READ_TIMEOUT`；组映射默认按 ADR-0006（`tcgp-security-admin`→ADMIN 独占、`tcgp-operator`→OPERATOR、`tcgp-auditor`→AUDITOR、`tcgp-observer`→VIEWER），可用 `tcgp.auth.oidc.group-mapping.*` 覆盖；ADMIN/AUDITOR 需要 `amr` 含 `mfa`/`otp`/`webauthn`/`hwk`。启动断言：启用 OIDC 时禁止与 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true` 并存，且要求 issuer/redirect-uri/内部 issuer 为 https（除非显式允许不安全本地调试），缺少必填项或 Cookie 非 Secure 拒绝启动。会话建立后租户、用户与角色只取自服务端会话并忽略伪造的 `X-Tenant-Id`/`X-Roles`/`X-User-Id`，`X-Region-Id` 仅可选择会话授权区域并校验归属（越域 403 并审计）。登录成功/失败、登出、角色变更、CSRF 与区域越权均写控制面审计；refresh_token 必须单次使用并轮换，IdP 返回 `invalid_grant` 或缺失新 refresh_token 时撤销会话并审计拒绝；刷新响应若返回 `id_token`，必须保持相同 `sub`/`tenant_id` 并携带组与 `amr` 声明，映射被拒绝或身份不一致时撤销会话并写审计拒绝（不返回 `id_token` 时保留原会话声明仅轮换令牌）。运维验证：`OidcLoginFlowIntegrationTest` 使用本地标准 OIDC 测试 IdP 覆盖上述正向与拒绝用例；开发 Compose 内置 Keycloak 测试 IdP 与 Playwright 登录 E2E（`tests/e2e/oidc-login.sh`）覆盖真实浏览器登录/角色映射/退出登录；真实企业 IdP/AD、break-glass 与外部 KMS/Vault 接入仍由 #182 外部阻塞。

break-glass 应急账号（M2-02 本地代码路径）：控制面已实现单账号应急认证与管理端点：`POST /api/v1/auth/break-glass/activations`（ADMIN 发起）、`POST .../activations/{activationId}:approve`（两名不同 ADMIN 审批，请求人不可自批）、`POST .../activations/{activationId}:revoke`（紧急吊销并即时撤销全部应急会话）、`GET .../status`、`POST /api/v1/auth/break-glass/login`（仅在 ACTIVE 窗口内签发与 OIDC 同名的 `TCGP_SESSION`/`TCGP_CSRF` Cookie，不下发任何 IdP 令牌）。配置 `BREAK_GLASS_ENABLED`（默认关闭；启用必须同时启用 OIDC 且测试请求头关闭）、`BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS`、`BREAK_GLASS_CREDENTIAL_FILE`、`BREAK_GLASS_SESSION_TTL`（默认且上限 24h）、`BREAK_GLASS_APPROVAL_TTL`（默认 1h）；凭证为外部 Secret/KMS/Vault 挂载的 PBKDF2-SHA256 校验器 JSON（不含明文口令，不写入仓库/配置/日志）。激活申请/审批/吊销/过期、登录成功与失败、应急会话的每次操作均写控制面审计链（`auth.break-glass.request/approve/revoke/expire/login`、`break-glass.access`）并以 `CRITICAL`（P1）触发 `AuditAlertSink`（`BREAK_GLASS_*`）；应急会话忽略伪造身份请求头并继承 ADMIN 权限。本地标准 OIDC 测试 IdP 端到端演练（双人审批、自批拒绝、24h TTL/过期、错误口令拒绝、强制审计告警、吊销即时失效、无令牌泄漏）已通过；多副本共享激活/会话状态与离线双人审批现场流程由 M6 承接。

机器身份 API Key（FR-GOV-03、系统设计 §5.11/§6.1/§8.2/§8.4 本地实现）：控制面支持 `X-Api-Key` 认证（优先于 OIDC/测试身份头解析），密钥高熵随机生成且仅存 SHA-256 哈希与前缀，绑定签发时的租户/区域与角色 scope（忽略伪造的 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`/`X-User-Id`，跨租户/区域 403 并写 `auth.context` DENY 审计），默认 `AUTH_API_KEY_REQUIRE_MTLS=true` 要求 servlet 客户端证书属性（仅 demo/test profile 覆写为 false），180 天强制过期、过期/吊销立即 401 并审计。管理接口（仅 ADMIN 持有 `auth:api_key:manage`，`Cache-Control: no-store`，明文仅创建/轮换响应返回一次）：`GET /api/v1/auth/api-keys`、`POST /api/v1/auth/api-keys`、`POST /api/v1/auth/api-keys/{apiKeyId}:rotate`（原子签发新密钥并吊销旧密钥，非 ACTIVE 返回 409）、`POST /api/v1/auth/api-keys/{apiKeyId}:revoke`（幂等）；配置 `AUTH_API_KEY_ENABLED`（默认 true）、`AUTH_API_KEY_STORE`（默认 `postgres`，demo/test 为 `memory`）、`AUTH_API_KEY_TTL`（默认且上限 `180d`）、`AUTH_API_KEY_REQUIRE_MTLS`（默认 true）；迁移 `V7__api_key.sql`（已同步 Helm 迁移副本）。创建/轮换/吊销均写 `auth.api_key.*` 审计，不包含明文与哈希；目标环境需在 mTLS 终止网关/Ingress 透传并验证客户端证书后才可按生产接入，现场 mTLS/证书轮换联调归 M6。

配置 `POSTGRES_DSN` 与 `KAFKA_BROKERS` 后，`tenant_id`/`region_id` 必须为 UUID。检测结果与完整 CloudEvent 在同一事务分别写入 `compliance_result`、`outbox`，relay 再投递 Kafka 并回填 `published_at`。数据库唯一约束保证进程重启后的幂等；Kafka 采用至少一次语义，消费方按 `result_id` 去重；设备事件使用稳定 `device_id_hash` 分区键，relay 通过数据库会话级设备锁保证多副本下同设备首投顺序。Kafka 失败保留 Outbox、累计 `attempts/last_error` 并持续重试，不在业务事务内远程发布。

Compose 使用独立 `tcgp_migrate` 执行 Flyway，数据面仅以 `tcgp_app` 连接；两者均为非超级用户、非 `BYPASSRLS`，应用账号不是表 owner。`db-roles` 一次性服务通过 `data-plane/tests/init_roles.sql` 幂等初始化角色，已有数据卷也会在迁移前完成授权。Task 4 提供 `enforcement.PostgresCommandStore` 与 `ingest.PostgresDeadLetterStore`/`DeadLetterReplayer` 服务接口：命令恢复必须传租户/区域作用域，采集 DLQ 查询分页上限为 200，重放保留 `event_id` 并要求下游按该 ID 幂等。G2-02 整改后已接入数据面生产主链并提供内部受控端点（`GET /api/v1/ingest/dead-letters`、`GET /api/v1/ingest/dead-letters/{eventId}`、`POST /api/v1/ingest/dead-letters/{eventId}:replay`），要求 `X-Tenant-Id`/`X-Region-Id` 匹配区域配置、重放需 ADMIN/OPERATOR 角色与 `X-User-Id`，响应不回显原始样本，重放写区域审计且幂等；这些是数据面内部 API，不对门户直连，控制面 BFF 代理/运维审计页面仍归内部后续 Issue 与 M6 现场联调。真实应用角色反例脚本为 `data-plane/tests/verify_rls.sql`。

排障时先查未发布数量与错误摘要，再查 `detection_outbox_*` 指标；`DetectionProcessingErrors` 覆盖评估/结果写入错误，`DetectionOutboxPublishFailed` 覆盖单轮 Kafka 投递最终失败。修复 PostgreSQL/Kafka 后无需重放 NDJSON：
```sql
SELECT count(*) FROM outbox WHERE published_at IS NULL;
SELECT id, attempts, last_error FROM outbox WHERE published_at IS NULL ORDER BY created_at LIMIT 20;
```

接入计数与死信积压：`GET /api/v1/ingest/stats`；检测计数与 P95 延迟：`GET /api/v1/detection/stats`。

核心指标与追踪：

- 数据面 `GET /api/v1/metrics`：`throughput`（received/emitted/dead_lettered/rate_limited/backpressured/sink_errors）、`detection_latency`（events_evaluated/results_produced/errors/outbox_published/outbox_failed/outbox_retries/p50_ms/p95_ms/p99_ms/within_budget）、`enforcement`（total/succeeded/failed/rolled_back/success_rate/reconciliation_differences）。
- 数据面 `GET /api/v1/enforcement/stats`：仅执行与对账明细。
- 控制面 `GET /api/v1/metrics`：`rulesTotal` 与 `reconciliationDiff`，需租户/区域上下文与 `RULE_READ` 权限。
- Prometheus 文本指标：数据面 `GET /metrics`、控制面业务指标 `GET /api/v1/metrics:prometheus`（需租户/区域上下文与 `RULE_READ`）、控制面运行时指标 `GET /actuator/prometheus`。
- 追踪：入口读取 W3C `traceparent` 或 `X-Trace-Id`，非法值忽略并由请求号兜底；控制面响应回写 `X-Trace-Id`，日志 MDC 字段 `traceId` 可关联。

```bash
curl -sS http://localhost:8081/api/v1/metrics | jq .
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  http://localhost:8080/api/v1/metrics | jq .
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' \
  http://localhost:8080/api/v1/audit:verify | jq .
```

`make smoke` 执行真实主链验收，不依赖 `POST /api/v1/demo/journey`：

- `tests/e2e/mainline-journey.sh` 使用 `deploy/compose/docker-compose.dev.yml` 与 `tests/e2e/docker-compose.mainline.yml` 启动隔离 Compose 栈（控制面 28080、数据面 28081、Syslog UDP 11514，数据面 `DEMO_MODE=false`），发布真实规则并通过真实 Syslog UDP 与 HTTP Pull fixture 贯穿检测、PostgreSQL/Outbox/Kafka、审批门禁、唯一处置命令、回读与审计；覆盖重复事件幂等、待审批→审批执行与幂等重放、拒绝不可执行、待审批逾期、生效窗口到期自动回滚、设备拒绝 FAILED、回读不一致 ROLLED_BACK、超时 RETRYING→重启恢复、处置失败/对账告警同步与控制面确认→升级→解决→关闭生命周期（含非法迁移 409、VIEWER 403、审计与通知 SENT），关联产物写入 `.artifacts/e2e/journey.env`；
- `tests/e2e/oidc-login.sh` 启动隔离的 Keycloak 测试 IdP、控制面与前端 Compose（端口 28091/28090/25173），运行 `tests/web/oidc/oidc-login.spec.ts` 验证真实浏览器 OIDC Authorization Code + PKCE 登录、角色映射、权限只读概览与退出登录（CI `oidc-login-e2e` job）；
- `tests/e2e/smoke.sh` 校验控制面/数据面健康端点；
- `tests/e2e/detection-delivery.sh` 查询区域 PostgreSQL 并消费 Kafka，验证结果落库、Outbox 已发布、CloudEvents 契约与 L3 脱敏。

结构化结果打印到终端，原始产物位于本地忽略目录 `.artifacts/e2e/`；最终基线 `1787fb2` 的实测结果见 [final-acceptance.md](final-acceptance.md)。该 `tcgp-mainline-e2e` Compose 栈不会自动销毁，验证后按 §3.7 清理。

算法：`cd algorithm && uv run pytest`。

**可观测栈（可选 profile）**

```bash
docker compose -f deploy/compose/docker-compose.dev.yml --profile observability up -d
```

| 组件 | 地址 | 说明 |
|---|---|---|
| Prometheus | http://localhost:19090 | 抓取配置 `deploy/observability/prometheus/prometheus.yml`，告警规则 `alerts.yml` |
| Alertmanager | http://localhost:19093 | 本地仅演示路由与静默，不配置外部告警通道 |
| Grafana | http://localhost:13000 | 匿名管理员登录，预置 `TCGP 核心 SLO` 看板 |

抓取任务：`data-plane`（`/metrics`）、`control-plane-runtime`（`/actuator/prometheus`）、`control-plane-business`（`/api/v1/metrics:prometheus`，携带演示租户/区域请求头）。生产按租户/区域拆分 `control-plane-business` 抓取任务，禁止跨域聚合。

指标映射：

| 指标 | 类型 | 来源 | 用途 |
|---|---|---|---|
| `ingest_events_total{stage}` | counter | 数据面 | 采集吞吐、死信、限流与背压 |
| `detection_latency_seconds` | histogram | 数据面 | 检测 P95 时延（`histogram_quantile(0.95, ...)`） |
| `detection_errors_total` / `detection_outbox_published_total` / `detection_outbox_failed_total` / `detection_outbox_retries_total` | counter | 数据面 | 评估/结果写入失败、Kafka 成功、本轮失败与重试计数 |
| `enforcement_commands_total{outcome}` | counter | 数据面 | 处置成功/失败/回滚计数 |
| `enforcement_success_rate` | gauge | 数据面 | 进程内累计处置成功率 |
| `enforcement_reconciliation_differences_total` | counter | 数据面 | 回读对账差异累计 |
| `tcgp_rules_total` | gauge | 控制面 | 当前租户/区域期望规则数 |
| `tcgp_reconciliation_diff` | gauge | 控制面 | 区域同步滞后（期望与实际差异数） |
| `up{job}` / `http_server_requests_seconds` | gauge/histogram | Prometheus 抓取 / Actuator | 接口可用性与 HTTP 时延 |

## 2. 健康检查

> 巡检制度与检查清单见 §9.5 与附录 B。

| 组件 | 端点 | 期望 |
|---|---|---|
| 控制面 | `GET /api/v1/health` | 200，`status=UP` |
| 控制面 | `GET /actuator/health` | 200，`status=UP` |
| 数据面 | `GET /api/v1/health` | 200，`status=UP` |
| 控制面 | `GET /api/v1/metrics` | 200，含 `rulesTotal`、`reconciliationDiff`（需租户/区域上下文） |
| 数据面 | `GET /api/v1/metrics` | 200，含 `throughput`、`detection_latency`、`enforcement` |
| 冒烟 | `make smoke` | 健康端点 + E2E 旅程（正常、设备拒绝、回读不一致）均 PASS |

## 3. 发布

> 发布管理与 Go/No-Go 检查见 §9.2 与附录 B.1。

1. 确认主干 CI `verify` 与 `secret-scan` 全绿。
2. 由 release-please 生成版本 PR；该 PR 由 `GITHUB_TOKEN` 创建，不会自动触发 CI，需 close/reopen 后等检查通过再 squash 合并，合并后生成 tag 与 Release。同一 push 工作流中的 `release-meta` 通过 `scripts/release/resolve-release-tag.sh` 解析 tag 并进入 `approval` 作业，不再因 `GITHUB_TOKEN` 不触发 `release` 事件而漏发制品。
3. `approval` 作业绑定 `prod` Environment，必须人工审批后才会执行镜像、前端包、Chart、SBOM 与 digest 发布。需要补发或重放时，手动触发同一入口（仍须 `prod` 审批且 tag 必须匹配 `vX.Y.Z`）：
   ```bash
   gh workflow run release.yml --ref main -f tag=v0.2.2
   ```
   `release` 事件继续保留；空 tag、非法 tag 或非白名单事件会被 `resolve-release-tag.sh` 拒绝。
4. 发布产物：
   - 镜像（linux/amd64 + linux/arm64）：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-algorithm`、`tcgp-frontend`
   - 兼容静态包：`tcgp-frontend-<tag>.tar.gz`
   - Helm Chart：`tcgp-<version>.tgz`
   - 每个镜像的 SPDX JSON SBOM（4 份）
   - `release-digests.txt`（镜像 digest 清单，含 frontend）
   Release Notes 固定按“变了什么 / 需要用户做什么 / 已知问题”生成，并列出 digest。发布镜像在签名前强制执行 Trivy `CRITICAL,HIGH` 漏洞门禁（`ignore-unfixed=true`，失败即阻断发布）；`finalize-release` 在写入 Release Notes 与 digest 清单后调用 `scripts/release/verify-release.sh`（`CHECK_IMAGES=1`）自校验 7 个资产、4 份 SBOM、Chart/前端包、digest、镜像架构以及 cosign 签名与 SPDX SBOM 证明。
5. 验证签名与产物（自检脚本 `scripts/release/verify-release.sh`，可用 `make release-check TAG=<tag>` 调用）：
   ```bash
   make release-check TAG=<tag>
   # 需要同时校验镜像架构、cosign 签名与 SBOM attestation 时：
   CHECK_IMAGES=1 make release-check TAG=<tag>
   cosign verify ghcr.io/pinglife80/tcgp-control-plane:<tag> \
     --certificate-identity-regexp 'https://github.com/pinglife80/TerminalComplianceGovernancePlatform/.github/workflows/release.yml@refs/(heads/main|tags/.*)' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   cosign verify-attestation ghcr.io/pinglife80/tcgp-control-plane:<tag> \
     --type spdxjson \
     --certificate-identity-regexp 'https://github.com/pinglife80/TerminalComplianceGovernancePlatform/.github/workflows/release.yml@refs/(heads/main|tags/.*)' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   gh release download <tag> --pattern 'sbom-*.spdx.json'
   gh release download <tag> --pattern 'release-digests.txt'
   ```
   `COSIGN_IDENTITY_REGEXP` / `COSIGN_OIDC_ISSUER` 可覆盖默认校验身份（默认绑定本仓库 `release.yml` 的 main/tag 工作流身份与 GitHub OIDC issuer）；本地/CI 合成 fixture 回归使用伪 `gh`/`cosign`/`docker`，不访问真实仓库或触发发布。
   历史 v0.4.0/v0.5.0 在 #196 修复前创建、v0.6.0 在镜像安全门禁与 Chart 打包修复前创建，均缺少完整 Release 资产，不作为验收证据（`verify-release.sh` 会显式报缺失）。正式 [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1) 已在 `main@6ec88e3` 经 release-please 与 `prod` 环境人工审批后发布：7 个资产齐全、4 镜像固定 sha256 digest、cosign 签名与 SPDX SBOM attestation、多架构与 `verify-release.sh v0.6.1`（含 `CHECK_IMAGES=1`）自校验全部通过；发布镜像前强制 Trivy `CRITICAL,HIGH` 门禁并已修复基础镜像与 Tomcat CVE-2026-118028。目标环境的发布/回滚现场演练仍归 M6。正式 [v0.8.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.8.0) 已于 2026-12-25 经 release-please 与 `prod` Environment 审批（审批完成时间 2026-12-25T08:26:44Z，审批人 pinglife80）后发布，发布流水线 run [51754917367](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51754917367) 全绿（frontend 镜像构建曾因 GitHub Actions buildkit 缓存卡住，清理缓存后重跑该 job 成功）；`make release-check TAG=v0.8.0` PASS：7 个资产齐全、4 份 SPDX-2.3 SBOM、Chart 0.8.0、前端包含 `index.html`、4 镜像 digest 与 Release Notes 一致（`algorithm=sha256:0f08e565...`、`control-plane=sha256:f988a793...`、`data-plane=sha256:2cc1abad...`、`frontend=sha256:d6ad8d1a...`，完整清单见 Release `release-digests.txt`）。
> staging 部署已在代码基线 `1787fb2` 的本地单节点 K3s 上验证（见 [staging-k3s.md](staging-k3s.md)）；以下生产集群、域名证书、中间件与外部凭据步骤按选定的 A/B/C 部署形态（[ADR-0008](adr/0008-deployment-topologies.md)，默认推荐 C）作为目标操作约定，尚未在目标生产环境验证。任何实际执行后必须补充当前 SHA、环境与命令证据，不得用本地单节点或开发机结果替代目标环境验收。

6. staging 部署（必须使用 Release 中的 digest）：
   ```bash
   CONTROL_DIGEST=sha256:<64位小写十六进制> \
   DATA_DIGEST=sha256:<64位小写十六进制> \
   FRONTEND_DIGEST=sha256:<64位小写十六进制> \
   FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   NAMESPACE=tcgp-staging \
   bash scripts/release/deploy-staging.sh
   ```
   `deploy-staging.sh` 只使用这四个 digest（不读取 `TAG`），部署前需已存在目标命名空间所需的 Secret、数据库/Kafka 与 staging 规则等前置资源。脚本会部署控制面/数据面/前端、等待 rollout，并通过临时 port-forward 执行四类 smoke（`scripts/release/smoke-staging.sh`）后清理转发。完整生产基线（迁移 Job、Ingress、NetworkPolicy、PDB/HPA）通过 `deploy/helm/tcgp/values/` 与 Argo CD 落地，见 §3.2；本地单节点 K3s staging 的前置资源与人工访问方式见 §3.7。
7. 冒烟通过后按 5% → 25% → 100% 灰度；每个区域执行：
   ```bash
   KUBE_CONTEXT=region-a \
   REGION_ID=22222222-2222-4222-8222-222222222222 \
   DATA_DIGEST=sha256:<64位小写十六进制> \
   FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   bash scripts/release/rollout-region.sh
   ```
   `rollout-region.sh` 只发布区域数据面，必填 `KUBE_CONTEXT`、`REGION_ID`、`DATA_DIGEST`、`FLYWAY_DIGEST`（`NAMESPACE` 默认 `tcgp`）；不读取 `TAG`、`CONTROL_URL` 或 `DATA_URL`。
8. 每档观察至少 30 分钟：错误率、P95 时延、处置成功率、对账差异。

### 3.1 生产域名与证书目标约定（外部环境未就绪）

| 项 | 值 |
|---|---|
| 中心控制面 | `tcgp.example.com` |
| 区域控制面 | `<region>.tcgp.example.com` |
| 区域数据面 | `<region>-data.tcgp.example.com` |
| staging | `staging.tcgp.example.com`、`<region>-staging.tcgp.example.com` |

- `example.com` 为占位域名，备案与采购完成后替换为真实域名；替换时同步 Ingress、证书以及冒烟/回滚脚本中的 `CONTROL_URL`、`DATA_URL`。#85 关闭仅表示该约定与值班流程已收口，不表示真实域名或证书已签发。
- 本地单节点 K3s staging 的 Ingress 对象（`staging.tcgp.example.com`）仅为 Chart 渲染基线：集群禁用了 traefik 且未安装 ingress-nginx/cert-manager，没有可用 IngressClass、地址与证书，**不能通过域名访问**；当前人工访问统一使用 §3.7 的 `kubectl port-forward`。
- 目标 TLS 在入口 Ingress 或云负载均衡终止，仅开放 HTTPS；HTTP 请求返回 301 跳转 HTTPS。
- 目标采用 ACME（Let's Encrypt）与 cert-manager `ClusterIssuer` 自动签发；单域名走 HTTP-01，泛域名走 DNS-01。该链路尚未在真实集群部署验证。
- 私钥与 ACME 账户密钥目标存放于集群 Secret（生产外部 Vault/KMS 见 [ADR-0004](adr/0004-kms-vault.md)），禁止写入 Git、镜像、日志或环境变量明文；数据面 Vault Transit 适配器已实现（M2-02），企业 Vault 现场配置与联调归 M6，不能仅凭 Secret 引用宣称落地。
- 目标证书有效期 90 天、到期前 30 天自动续期；续期失败的目标路径为 cert-manager 告警并转发至 IM 群，到期前 30 天仍未续期则升级一级值班。外部 IM 通道与演练由 M6 验收（原 M2-03 目标环境部分）。

### 3.2 选定部署形态（A/B/C 或 D/E）的生产部署目标与检查清单（Helm + Argo CD / Compose / K3s 单节点；本地 staging 已验证子集，目标环境验收归 M6）

Chart 通过 `role` 复用同一套模板：`control-plane`（中心控制面）、`data-plane`（区域数据面）、`frontend`（门户静态托管 + `/api` 反向代理）。A/B/C 三种部署形态共用同一套镜像和清单，环境差异只落在基础设施、values/Secret 与 GitOps 目标上（形态说明见 [deployment-topologies.md](deployment-topologies.md)）。现有 Chart 已在代码基线 `1787fb2` 的本地单节点 K3s `tcgp-staging` 上以不可变 digest 完成三角色部署、迁移、四类真实 smoke 与生产 profile 前端 HPA/PDB/拓扑对象验证（[staging-k3s.md](staging-k3s.md)）；Argo CD 控制器同步、任一形态的目标生产集群、Ingress 控制器与 cert-manager TLS 未在本地验证，不得据此宣称生产已部署。

1. 本地校验 Chart（CI 与 `publish-chart` 执行相同检查）；生产/预发 profile 强制要求显式不可变 digest，控制面生产 profile 还必须显式配置跨集群 `DATA_PLANE_URL`：
   ```bash
   helm lint deploy/helm/tcgp

   CONTROL_DIGEST=sha256:<64位小写十六进制>
   DATA_DIGEST=sha256:<64位小写十六进制>
   FRONTEND_DIGEST=sha256:<64位小写十六进制>
   FLYWAY_DIGEST=sha256:<64位小写十六进制>

   helm template tcgp-control-plane deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/center-control-plane.yaml \
     --set "image.digest=${CONTROL_DIGEST}" \
     --set "migrations.image.digest=${FLYWAY_DIGEST}" \
     --set "config.DATA_PLANE_URL=https://region-gateway.example.com" > /dev/null

   helm template tcgp-data-plane deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/region-data-plane.yaml \
     --set "image.digest=${DATA_DIGEST}" \
     --set "migrations.image.digest=${FLYWAY_DIGEST}" > /dev/null

   helm template tcgp-frontend deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/center-frontend.yaml \
     --set "image.digest=${FRONTEND_DIGEST}" > /dev/null

   helm template tcgp-frontend deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/center-frontend.yaml \
     --values deploy/helm/tcgp/values/staging-frontend.yaml \
     --set "image.digest=${FRONTEND_DIGEST}" > /dev/null
   ```
   单仓库机读正反例回归可执行 `python3 scripts/release/test_helm.py`（覆盖缺失 digest、生产 URL、ServiceMonitor 与 staging egress）。
2. 生产部署预检（原 M2-01 #213，只读；静态/本地验证属 M2，目标集群预检归 M6）：
   ```bash
   CONTROL_DIGEST=sha256:<64位小写十六进制> \
   DATA_DIGEST=sha256:<64位小写十六进制> \
   FRONTEND_DIGEST=sha256:<64位小写十六进制> \
   FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   CHECK_CLUSTER=0 bash scripts/release/preflight-production.sh

   # 目标集群就绪后追加只读前置检查（不创建/修改资源，不输出 Secret 值）：
   KUBE_CONTEXT=<目标上下文> NAMESPACE=tcgp CHECK_CLUSTER=1 \
   CONTROL_DIGEST=sha256:<64位小写十六进制> DATA_DIGEST=sha256:<64位小写十六进制> \
   FRONTEND_DIGEST=sha256:<64位小写十六进制> FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   bash scripts/release/preflight-production.sh
   ```
   `CHECK_CLUSTER=0` 只做静态渲染并显式输出 `SKIP`；`CHECK_CLUSTER=1` 检查 kube context、namespace、控制面/数据面与迁移 Secret 键名、可选 OIDC Secret 键、IngressClass（默认 `nginx`）、cert-manager ClusterIssuer（默认 `letsencrypt-prod`）、Argo CD CRD 与可选 ServiceMonitor CRD（`REQUIRE_SERVICEMONITOR=1`）。脚本不检查数据库/Kafka 连通性、迁移幂等、Ingress TLS 实际签发或发布演练，不代表目标环境验收。
3. 生产部署检查清单（逐项在变更单/验收记录附证据）：
   - [ ] digest：四个 `image.digest`/`migrations.image.digest` 来自 `release-digests.txt`，无 `latest`；`verify-release.sh` 产物验证通过（真实 Release 由 M2-06 `prod` 审批后执行）。
   - [ ] 配置差异：`center-control-plane.yaml`/`region-data-plane.yaml` 的 `DATA_PLANE_URL` 为区域 HTTPS 网关；关闭 demo、`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`；真实 OIDC 启用时配置 `AUTH_OIDC_*` 非敏感项并保持 `AUTH_OIDC_CLIENT_SECRET` 仅在 Secret；未启用时保持 fail-closed 401。
   - [ ] Secret 键（仅引用，禁止入库）：
     - 控制面 `tcgp-control-plane-secrets`：`CONTROL_PLANE_DB_URL`、`CONTROL_PLANE_DB_USERNAME`、`CONTROL_PLANE_DB_PASSWORD`；启用 OIDC 时另含 `AUTH_OIDC_CLIENT_SECRET`
     - 控制面迁移 `tcgp-control-plane-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`
     - 数据面 `tcgp-data-plane-secrets`：`POSTGRES_DSN`、`KAFKA_BROKERS`、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`（或挂载 `L3_VAULT_TOKEN_FILE`）；环境 values/config 需设置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID` 与 `L3_VAULT_ADDR` 等 Vault Transit 配置（M2-02 适配器与 HMAC 盐 KDF 已实现，企业现场 Vault 配置与联调归 M6；生产 profile 禁止 `L3_FAKE_KMS_*` 与 `DETECTION_HMAC_KEY`）
     - 区域迁移 `tcgp-region-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`
   - [ ] 集群前置：目标 namespace、IngressClass、cert-manager ClusterIssuer/DNS、Argo CD `Application` CRD 与 `tcgp` Project 就绪；如需指标采集，安装 Prometheus Operator 后开启 `serviceMonitor.enabled=true` 并配置 `serviceMonitor.additionalLabels`（`frontend` 不得启用；control-plane 路径 `/actuator/prometheus`、data-plane 路径 `/metrics`）。ServiceMonitor 模板与静态渲染由 `test_helm.py` 验证；目标集群采集由 M6 验收（原 M2-03 #183）。
   - [ ] 网络与安全：NetworkPolicy egress/CIDR、设备网段、Kafka/数据库端口、Syslog TLS mTLS 端口与 Secret 文件挂载、镜像拉取 Secret；无明文密钥或测试桩进入生产 profile。
   - [ ] 迁移与发布：Flyway Job 作为 Helm/Argo CD PreSync hook 执行；首次部署与重复部署/迁移幂等证据归档；回滚目标版本、回滚步骤与通知对象确认。
   - [ ] 备份与演练：目标环境备份/恢复、故障切换与重建演练按 M6 执行并归档原始输出；M2-05 负责备份/恢复脚本与本地演练；发布后按 §3.4 执行四类 smoke，留存当前 SHA、集群版本、values、digest 与输出。
4. 通过 Argo CD 应用 `deploy/argocd/application-center.yaml` 与各区域复制替换后的 `application-region-template.yaml` 部署；自动同步关闭 prune、保留 selfHeal 检测漂移，删除资源需人工确认。目录约定见 [deploy/argocd/README.md](../deploy/argocd/README.md)。
### 3.2.1 M3 本地多区域开发拓扑（M3-01 开发态验证）

M3-01 开发阶段使用单集群内独立命名空间模拟“中心控制面 + 3 区域数据面”，不依赖真实多区域生产网络；目标 3 区域环境与生产级容量/隔离复验纳入 M6 生产级验收。

- 拓扑与命名空间：中心 `tcgp-center`（`tcgp-control-plane` + `tcgp-frontend`），区域 `tcgp-region-east` / `tcgp-region-north` / `tcgp-region-south`（各 `tcgp-data-plane`）。
- 区域 ID：east `22222222-2222-4222-8222-222222222222`、north `33333333-3333-4333-8333-333333333333`、south `77777777-7777-4777-8777-777777777777`；租户 `11111111-1111-4111-8111-111111111111`。
- 配置差异：中心通过 `config.REGION_DATA_PLANE_ROUTES`（`regionId=http://...` 分号分隔）路由到各区域数据面，`DATA_PLANE_URL` 作为默认回退指向 east；本地多区域 overlay 使用 `deploymentProfile=development`、`SPRING_PROFILES_ACTIVE=demo`、`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true`、数据面 `DEMO_MODE=true` 与 fake KMS，仅用于本地/专用测试，禁止复制到生产 values。
- 网络与迁移隔离：中心 NetworkPolicy 仅放行区域命名空间数据面 8081 控制通道；区域 NetworkPolicy 仅允许中心命名空间访问 8081，跨域仅放行控制/事件通道；区域各自独立数据库与迁移 Job（本地渲染以 `migrations.enabled=false` 跳过迁移执行，接入本地数据库时按区域分别执行 Flyway）。
- 本地渲染/验证（不访问集群）：
  ```bash
  scripts/release/m3-local-multi-region.sh
  python3 -m unittest scripts/release/test_m3_multi_region.py
  ```
  默认输出到 `.artifacts/m3-local-multi-region/`（center-control-plane、center-frontend、region-east/north/south）。`APPLY=1 KUBE_CONTEXT=<context> scripts/release/m3-local-multi-region.sh` 可应用到本地 K3s/Kind 上下文。
- 回滚步骤：按区域逐个下线时执行 `kubectl --context <context> delete -f .artifacts/m3-local-multi-region/region-<code>.yaml`（先摘除故障区域，保留中心与其他区域），整体回滚时删除 `center-frontend.yaml`、`center-control-plane.yaml` 及各区域清单；如使用旧版本清单，先 `git checkout <previous-sha> -- scripts/release/m3-local-multi-region.sh deploy/helm/tcgp/values/m3-local-*` 重新渲染再应用；本地演示数据清理按命名空间执行，不涉及生产数据删除。
- 验证边界：该脚本与回归测试验证部署清单、区域路由配置、命名空间隔离、NetworkPolicy 控制通道及重复渲染一致性；多区域真实网络、中心 20 区域/200 万终端容量与跨区域事件通道在 M6 生产级验收。

5. 生产 values 显式关闭 demo Profile、`DEMO_MODE=false`，并由网关/Ingress 终止 TLS；控制面通过 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false` 默认关闭测试身份请求头，关闭态下非健康检查请求返回 401 `AUTH_401`（fail-closed）。开发 Compose 默认使用内置 Keycloak 测试 IdP 走真实 OIDC 登录，不开启测试头；非浏览器自动化测试覆盖层（`tests/e2e/docker-compose.mainline.yml`、`docker-compose.recovery.yml`）和 staging 覆盖层与恢复演练显式开启该开关并关闭 `AUTH_OIDC_ENABLED`。真实企业 IdP 接入尚未完成，禁止把替换 values/Secret 视为已接入；OIDC 协议、令牌校验、组映射与会话本地技术准备已完成并有本地标准 IdP 测试覆盖，仍需完成企业 IdP/AD 对接、break-glass 流程、外部 KMS/Vault 与目标环境验证后，才可按正式身份方案放开业务访问。域名与证书占位按 §3.1 替换。

### 3.3 一次性数据库迁移验证（非集群验收）

前置条件：本机具有 Docker CLI、可用 Docker daemon，并能拉取 PostgreSQL/Flyway 镜像。脚本读取 Chart 内的 `control-plane`、`data-plane` 迁移目录，可用 `POSTGRES_IMAGE`（默认 `postgres:16-alpine`）与 `FLYWAY_IMAGE`（默认 `flyway/flyway:10.20.1`）覆盖镜像：

```bash
POSTGRES_IMAGE=postgres:16-alpine \
FLYWAY_IMAGE=flyway/flyway:10.20.1 \
bash scripts/release/test-migrations.sh
```

脚本在一次性 PostgreSQL 容器中创建 `tcgp_control`、`tcgp_data`，分别执行两次空库/重复迁移，断言成功迁移数保持当前数量（M2 基线 2/11；M3 新增控制面 V3/V4/V5/V6/V7/V8/V9/V10/V11/V12/V13 与数据面 V12/V13/V14/V15/V16/V17/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32/V33/V34/V35，M4-03 新增控制面 V14 合规标准库表与 RLS、M4-02 新增控制面 V15 模型治理表与 RLS（`model_version`/`model_routing`/`model_drift_record`）、M4-04 新增控制面 V16 发布冻结状态表 `release_freeze_state` 与 RLS、M4-05 新增控制面 V17 门户品牌/主题/文案配置表 `portal_config` 与 RLS，M5 补口新增控制面 V18 策略发布模式 `policy.rollout_mode/canary_percent` 与策略版本/区域对账表 `policy_version`/`policy_region_state`、控制面 V19 操作审计 `audit_record/audit_pending_event.session_id/changed_fields`、数据面 V36 告警抑制规则表 `alert_suppression_rule` 与 `alert.action_type` 后为 19/36；M5 审计补口新增控制面 V20 规则停用、V21 审计查询过滤索引、V22 配置区域状态 `config_region_state`、V23 门户配置版本流，G2-25 新增控制面 V24 `api_idempotency` 多副本幂等结果表，数据面 V37 审计查询过滤索引、V38 设备组数据域 `device_group`，当前为 24/38；V31 为 device HMAC 轮换列与身份匹配表达式索引，V32 为审计链幂等去重查询索引，V33 为同设备同规则动作冷却窗口索引，V34 为未关联设备检测结果的身份回填部分索引，V35 为 Outbox 未发布记录的批次与同设备顺序检查部分索引，分别加速事件入库身份查询、审计写入、动作冷却判断、检测结果设备回填与 Outbox 发布），并检查两类角色的表隔离、`action.action_type` 约束包含 `RATE_LIMIT`、`compliance_result.risk_score/risk_contribution` 列（含风险累计索引）、`alert_event.seq` 事件顺序列及 `device.open_ports` 画像列（仅数据面）（含名单 4 张表、审计归档 3 张表（含删除证明索引）、独立误报 3 张表、准入状态表、告警维护窗口表、告警来源事件键映射表 `alert_occurrence`、数据源/采集任务/执行记录 3 张表与设备合并历史表/配置快照表/指纹规则与复核表/IP 池表/身份冲突队列表归属数据面、区域锚点与报表 3 张表、API Key 表、策略/绑定 2 张表、急停开关表与应急模式表 `emergency_mode`、节点与一次性注册令牌 2 张表、租户与区域治理 2 张表与配置版本表、合规标准/条款/规则模板/Profile/ProfileVersion 5 张表、模型治理 `model_version`/`model_routing`/`model_drift_record` 3 张表、SLO 发布冻结表 `release_freeze_state`、门户配置表 `portal_config`、策略版本/区域对账表 `policy_version`/`policy_region_state` 归属控制面，告警抑制规则表 `alert_suppression_rule` 归属数据面）；退出时自动清理容器。它只验证本地迁移与角色表边界，不验证真实应用账号的 RLS 反例、Helm/Argo CD PreSync 或 staging/生产数据库。M2 基线记录见 [恢复演练报告](recovery-drill.md) 与 `.artifacts/recovery/migrations-*.log`；后续通过记录仍须附当前 SHA 与原始输出，不能以脚本存在代替验证结论。

### 3.4 staging 核心旅程验证（真实集群入口）

前置条件：staging 已部署且控制面、数据面、Web 地址可达；本机具有 `kubectl`、`python3`、`curl` 与 `pnpm`（Web 浏览器回归）。必填 `CONTROL_BASE`、`DATA_BASE`、`WEB_BASE_URL`；`NAMESPACE` 默认 `tcgp-staging`，`KUBE_CONTEXT` 默认空。健康地址默认取 `${CONTROL_BASE}/api/v1/health`、`${DATA_BASE}/api/v1/health`，Web 地址默认取 `WEB_BASE_URL`，可分别用 `CONTROL_URL`、`DATA_URL`、`WEB_URL` 覆盖。

本地单节点 K3s staging 未安装 Ingress 控制器，需先按 §3.7 建立 18080/18081/18082 端口转发（`deploy-staging.sh` 执行期间会自动创建并在退出时清理）；`staging-web.sh` 依赖主链生成的 `JOURNEY_ENV`（默认 `.artifacts/staging/journey.env`），单独运行 Web smoke 前须先完成主链脚本或由 `smoke-staging.sh` 顺序执行。

```bash
CONTROL_BASE='http://127.0.0.1:18080' \
DATA_BASE='http://127.0.0.1:18081' \
WEB_BASE_URL='http://127.0.0.1:18082' \
bash scripts/release/smoke-staging.sh
```

脚本导出上述环境变量，依次执行四类真实 smoke：

- 主链：`tests/e2e/staging-journey.sh`（已部署集群内真实 Syslog UDP + HTTP Pull、重复幂等、PostgreSQL/Outbox/Kafka、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→删除数据面 Pod→RecoverPending 重试、审计与关联产物）；
- 授权：`tests/e2e/staging-auth.sh`（租户/区域上下文、角色矩阵、规则写权限、L3 明文授权与审计、双链校验）；
- Web：`tests/e2e/staging-web.sh`（对已部署前端执行 Playwright 真实旅程，并对本地 Vite dev 服务按 CI 同口径执行门户页面五态/axe/安全回归；本地 staging 浏览器 smoke 的已部署前端需显式 `--build-arg VITE_AUTH_MODE=dev-headers`，仅限本地测试身份注入，生产/发布流水线不得传入，见 [staging-k3s.md](staging-k3s.md) §12；目标环境按 OIDC 正式登录验收）；
- 恢复：`tests/e2e/staging-recovery.sh`（控制面/数据面 Pod 真实重启后规则状态、持久数据与审计链保持）。

四类命令均可用 `STAGING_MAINLINE_SMOKE_CMD`、`AUTHORIZATION_SMOKE_CMD`、`WEB_SMOKE_CMD`、`RECOVERY_SMOKE_CMD` 覆盖为真实等价命令，经 `bash -c` 执行，任一步失败即返回非零并阻断发布。不得用 `true`、`echo` 或历史 demo 输出冒充子命令结果。脚本名称或最终 PASS 文案本身不构成证据；执行后必须留存当前 SHA、集群版本、values、digest 与四类检查的原始输出（本地单节点 K3s 验证记录与边界见 [staging-k3s.md](staging-k3s.md) 与 [final-acceptance.md](final-acceptance.md)）。

### 3.5 恢复演练（本地真实主链，非集群恢复验收）

前置条件：Docker CLI 与可用 daemon、Go、Python3；脚本使用独立 Compose 项目 `tcgp-recovery-drill`、独立端口（默认控制面 28180、数据面 28181、Syslog 11524、PostgreSQL 25442），结束后默认清理容器与卷；设置 `DRILL_KEEP_STACK=1` 可保留现场。脚本通过覆盖层 `tests/e2e/docker-compose.recovery.yml` 让控制面使用独立 `tcgp_control` 库执行真实 Flyway 迁移（无 demo profile），并按以下顺序验证：空库/重复迁移与不可逆声明、真实 Syslog/HTTP Pull 主链、设备拒绝与回读补偿、控制面与数据面真实重启、命令 PENDING/RUNNING/RETRYING/COMPENSATING 跨进程恢复、重试耗尽、DLQ 跨重启持久与幂等重放、审计内容篡改/删尾/整链删除检测与告警、审计待补写事件跨重启自动落链。原始日志、Go 集成测试输出、数据库快照与最终校验写入 `.artifacts/recovery/`：

```bash
bash scripts/release/recovery-drill.sh
```

演练只覆盖单区域 Compose 真实主链（含本地模拟适配器与本地 fake KMS），不替代本地单节点 K3s staging（另见 [staging-k3s.md](staging-k3s.md)）、真实设备、外部 KMS 或跨区域灾备验证。脚本迁移数断言与 `scripts/release/test-migrations.sh` 同步当前控制面 24 / 数据面 38。2026-12-22 已在最终代码基线 `1787fb2` 重跑通过，逐项前置状态、故障注入、恢复动作、最终状态与原始输出见 [恢复演练报告](recovery-drill.md)；通过结论必须附当前 SHA、原始日志与数据库前后状态，不能仅凭脚本存在或 PASS 文案（当前版本重跑记录需按新版脚本重新生成）。

### 3.5.1 M4-04 灾备演练与 RPO/RTO（开发态）

`scripts/release/disaster-recovery-drill.sh` 在独立 Compose 项目 `tcgp-dr-drill`（默认控制面 28480、数据面 28481、Syslog 11564、PostgreSQL 25462）中验证：控制面进程重启 RTO、PostgreSQL 停止降级与恢复、控制面/区域逻辑备份-恢复（备份时点数据保留、备份后变更按 RPO 边界回退、审计链有效）、Kafka 不可用期间合成事件持久化与 broker 恢复、Redis 不可用期间数据面健康与恢复。结果写入 `.artifacts/dr-drill/`（`dr-<run>.log`、`dr-results-<run>.tsv`、`dr-summary-<run>.json`、`tcgp_control-<run>.dump` + sha256）。2026-12-25 开发态演练（`41fb8c8`，run `20261225184458-3230890`）PASS：控制面重启 8.593s、PostgreSQL 恢复 1.018s、备份-恢复 RTO 12.974s / RPO 变更窗口 2.771s、Kafka 恢复 4.790s、Redis 恢复 0.546s（单机 Compose + 合成数据，非目标环境 RTO/RPO 达标证明）。恢复手册、逐步处置与边界见 [disaster-recovery.md](disaster-recovery.md)；目标环境 HA/主备切换与 `RTO ≤ 30min / RPO ≤ 5min` 验收归 M6-06。

### 3.6 2,000 终端真实主链性能基线

前置条件：Docker CLI 与可用 daemon、Python3；脚本使用独立 Compose 项目 `tcgp-perf-baseline`、独立端口（默认控制面 28280、数据面 28281、Syslog 11534），结束后默认清理容器与卷；`PERF_KEEP_STACK=1` 可保留现场。脚本先发布真实规则，再以 1,000 个合成终端经 Syslog UDP、1,000 个合成终端经 HTTP Pull（按计划时间始终只交付一次，避免重复拉取污染）在同一计划窗口内各产生 1 条未授权 USB 事件，持续采样 Outbox 未发布数量、PostgreSQL/Kafka/数据面资源并输出逐事件原始 CSV：

```bash
bash scripts/release/perf-baseline.sh
```

默认参数为 `PERF_DEVICES=2000`、`PERF_WINDOW_MS=90000`（约 22 事件/秒的 2,000 终端基线）、`PERF_ENFORCE=1`；可用 `PERF_DEVICES`、`PERF_SYSLOG_DEVICES`、`PERF_WINDOW_MS` 覆盖。`scripts/release/perf_analyze.py` 汇总检测 P50/P95/P99（事件时间→结果、入库→结果）、处置回读 P50/P95/P99（决策→生效）、Outbox 发布延迟与积压、错误率、处置成功率、API 读接口 P95 和资源峰值，并对照系统设计 NFR-PERF-01/02/04、处置成功率 ≥99% 与错误率门槛；结果写入 `.artifacts/perf/`（`perf-events.csv`、`timeseries.csv`、`resources.csv`、`api-latency.csv`、`db-summary.json`、`perf-summary.json`、`perf-report.md`、`compose-<run>.log`）。该基线为单区域本地 Compose + 模拟适配器结果，不替代 `NFR-PERF-03` 50,000 EPS 或真实集群/硬件压测；不得用 demo 12ms/25ms 数据替代。2026-12-22 已在最终代码基线 `1787fb2` 重跑 2,000 终端基线通过（检测 P95 224.383ms/P99 242.109ms、处置 P95 211.888ms、成功率 1.0000、最终 Outbox 积压 0），实测 P95/P99、积压与资源数据见 [2,000 终端性能基线报告](perf-baseline.md) 与 `.artifacts/final-1787fb2/perf-baseline.log`。

### 3.6.1 M3-09 合成负载性能基线、稳态突发与混沌演练（开发态）

M3-09 在既有 2,000 终端基线（§3.6）基础上新增合成负载与故障注入脚本，聚焦 10,000 终端稳态 + 3 倍突发、阶段时延/排空门槛与四类故障注入；开发态短基线用于脚本与回归验证，完整 24h/目标环境验收留待 M6 生产级验收窗口执行。

- 合成负载基线：`scripts/release/perf-m3-baseline.sh` 调用 `tests/e2e/m3_load.py` 生成 10,000 个合成终端身份（Syslog UDP + HTTP Pull，RFC 2544 基准测试保留段 198.18.0.0/15 唯一 IPv4、本地管理合成 MAC 与主机名，按 `ip:hostname` 稳定键入库，不含真实终端信息）。数据面事件热路径已按 `(ip_hmac, hostname_hmac)` 成对匹配 `ip:hostname` 主键并裁剪冗余 OR 条件，新增 V33 动作冷却索引、V34 未关联检测结果身份回填部分索引（PR #278）与 V35 Outbox 未发布记录部分索引（PR #280）；快照审计去重补充 `resource` 命中 V32 索引、终态未审计核对降频 10s（PR #280）；`findDevice` 按主键拆分简单索引等值查询、合并别名仅主键未命中时查询，工作循环对领取到终态的命令立即写审计（PR #282），消除重复建档、身份冲突与 10k 设备下每事件全表扫描。默认稳态 600s、每终端 1 条未授权 USB 事件（16.7 EPS），随后 3 倍突发 60s（50 EPS，突发事件均匀覆盖全部终端与双入口以验证处置幂等与重复检测；`M3_SOAK_CYCLES` 可追加稳态周期用于 24h 目标窗口）；`tests/e2e/docker-compose.m3-perf.yml` 关闭非目标后台任务（自治/归档/准入/名单）以降低测量噪声，并覆盖 `ENFORCEMENT_APPROVAL_TTL=30m`/`ENFORCEMENT_EFFECTIVE_WINDOW=6h` 避免 10 分钟稳态后处置到期回滚。数据面 Syslog UDP 接入已改为读取与处理解耦（4 MiB 缓冲 + 4096 有界队列，单 worker 保序），修复 50 EPS 持续突发下同步处理短暂停顿导致内核接收队列丢包的问题（`TestUDPServerQueuesBurstWhileHandlerBlocked` 回归）；`GET /api/v1/ingest/stats` 已暴露 `syslog_enqueued/processed/dropped/queue_depth/queue_peak/queue_capacity`，队列深度达到容量 3/4 时按 5 秒限频触发 `SYSLOG_QUEUE_PRESSURE` 告警（不含原始报文）。`scripts/release/perf_analyze.py` 支持 `--expected-events`、`--expected-actions`、`--schedule-csv`、`--burst-end-ms`、`--max-outbox-drain-ms`、`--error-rate-max`、`--success-rate-min`、`--baseline-sha`、`--environment`，分别按事件/唯一动作计数并按阶段（steady/burst/soak）统计检测与处置时延。
- 门槛与产物：对齐系统设计 §10.3：检测事件→结果 P95≤10s/P99≤30s、处置决策→生效 P95≤5s、API 读 P95 阈值、处置成功率≥99.9%（M3 口径）、端到端失败率≤0.1%（M3 口径）、死信/告警=0、Outbox 最终积压 0 且突发结束后排空 ≤600s；结果绑定当前 `git rev-parse HEAD`、运行时刻工作区哈希（`git-info.txt`）与环境边界写入 `.artifacts/perf-m3/`（`perf-report.md`、`perf-summary.json`、`m3-phases.json`、`m3-schedule.csv`、`perf-events.csv`、`timeseries.csv`、`resources.csv`、`git-info.txt`、`environment.txt`、`compose-<run>.log`）。默认参数可用 `M3_DEVICES/M3_SYSLOG_DEVICES/M3_STEADY_MS/M3_BURST_MS/M3_BURST_MULTIPLIER/M3_SOAK_CYCLES/M3_TIMEOUT_SECONDS/M3_PERF_ARTIFACT_DIR` 覆盖；`PERF_KEEP_STACK=1` 保留现场。
- 开发态实测：2026-12-25 在已合入的干净 `main@2f324b0cc294c7e08d63d3c11354d2426f833a37`（`worktree_dirty=0 worktree_hash=e3b0c44298fc1c14`，`hash_scope=code-paths`）上本地单机 8 vCPU Compose 执行默认 `M3_DEVICES=10000/steady=600000ms/burst=60000ms/3x` 短基线 PASS（run `20261225145535-1933749`）：事件/结果 13000/13000（Syslog 6500 + HTTP Pull 6500）、唯一处置命令/生效 10000/10000、终态命令审计 10000、审计总数 40000（含配置快照审计 10000）；检测 P95 633.307ms/P99 743.765ms（稳态 P95 295.932ms/P99 322.19ms；3 倍突发 P95 736.554ms/P99 805.988ms）；处置回读 P95 404.815ms/P99 469.21ms；处置成功率 1.0000、端到端失败率 0、采集/检测/处置错误率 0、死信/动作告警 0；Syslog 队列入队/处理 6500/6500、丢弃 0、峰值深度 5/4096；Outbox 峰值积压 16 条、最终未发布 0、突发后排空 969ms；API 读 P95 12.961ms/33.598ms；Postgres CPU 峰值 107.74%；耗时约 11.1 分钟。完整阶段统计、资源峰值、产物与边界见 [perf-m3-baseline.md](perf-m3-baseline.md) 与 `.artifacts/perf-m3/`；该短基线不替代 24 小时稳态、目标环境硬件/网络与真实主备切换验收。
- 混沌演练：`scripts/release/chaos-m3-drill.sh`（覆盖层 `tests/e2e/docker-compose.chaos.yml`，叠加 dev/mainline/recovery，控制面使用 `tcgp_control` 真实数据库并在数据面挂载可故障注入的本地 WORM 目录）覆盖并断言四类场景：区域断网/中心不可达（control-plane 停止→自治对账 `OFFLINE`→数据面继续采集/检测/处置排队且无死信→恢复控制面后对账回到非 `OFFLINE`、补审批全部生效、双链审计校验通过）；Kafka 不可用（Outbox 积压、事件/结果不丢失→恢复后积压排空、处置全部生效、双链校验通过）；PostgreSQL 故障与连接恢复（开发态数据库切换替身：故障期间 control-plane/data-plane 容器保持运行且控制面降级返回非 200→恢复后连接自动恢复、既有事件/结果完整、新事件可处理、双链校验通过）；对象存储（本地 WORM 目录）故障（目录只读后归档/锚定失败→`pending.json` 缓冲非空→`AUDIT_ARCHIVE_FAILED` 告警→恢复权限后重试成功、缓冲清空、归档校验与双链校验通过）。运行 `bash scripts/release/chaos-m3-drill.sh`，产物写入 `.artifacts/chaos-m3/`（`chaos-<run>.log`、`chaos-summary-<run>.json`、`compose-<run>.log`、`archive-run-*.json`、`archive-verify-*.json`、`verify-*.json`）；2026-12-25 实测四场景均 PASS（干净基线 `main@2f324b0cc294c7e08d63d3c11354d2426f833a37`，与当前性能基线同一 `hash_scope=code-paths` 快照复测 run `20261225150835-2073982`，`worktree_dirty=0 worktree_hash=e3b0c44298fc1c14`，摘要 `chaos-summary-20261225150835-2073982.json`；每次运行重建 WORM/缓冲目录避免遗留状态，PostgreSQL 场景含控制面数据库读写恢复断言）。
- 边界：合成负载基线为单区域单机 Compose + 模拟厂商适配器 + 合成终端，边界与资源上限须绑定环境记录；不能替代目标集群/硬件压测、50,000 EPS（NFR-PERF-03）与 24h 稳态验收。混沌演练中 PostgreSQL 为停止/恢复与连接池恢复，不等同于目标环境主备自动切换；对象存储为本地文件系统 WORM 替身；区域断网为中心进程停止而非真实网络分区；目标环境主备切换、K8s 网络隔离、24h/72h 稳定性与容量验证纳入 M6 生产级验收，不因开发态结果降低门槛。
- 目标环境收尾执行：按 [M6 生产级验收目标环境执行包](m3-target-env-execution-pack.md) 的 T1～T10 逐项执行、登记 owner/窗口/证据路径与结论；本节的本地短时基线与混沌脚本仅作为目标环境断言与脚本基线，不替代目标环境执行。

### 3.7 本地单节点 K3s staging 访问方式

适用环境：本机 k3d 创建的 `tcgp-staging` 命名空间（本地单节点 K3s，版本/digest/验证证据与边界见 [staging-k3s.md](staging-k3s.md)）。该集群禁用 traefik 且未安装 ingress-nginx/cert-manager，Chart 渲染的 `Ingress`（`staging.tcgp.example.com`）没有可用控制器、地址与证书，**不能通过域名访问**；当前本机通过 `kubectl port-forward` 访问三个 Service，外部访问需另行安装 Ingress 控制器、配置 DNS 与 TLS。

1. 确认工作负载就绪：

   ```bash
   kubectl -n tcgp-staging get pods
   kubectl -n tcgp-staging get svc
   ```

2. 三个独立终端分别建立端口转发（前台运行，关闭终端即断开）：

   ```bash
   kubectl -n tcgp-staging port-forward svc/tcgp-frontend 18082:8080
   kubectl -n tcgp-staging port-forward svc/tcgp-control-plane 18080:8080
   kubectl -n tcgp-staging port-forward svc/tcgp-data-plane 18081:8081
   ```

3. 浏览器访问 `http://127.0.0.1:18082`：前端由 Nginx 托管静态资源并把 `/api` 代理到同命名空间控制面。M3-11 起门户优先调用 `/api/v1/auth/session`：启用 OIDC 时进入登录/会话流程（未登录显示 OIDC 登录页，401/503/依赖失败有明确提示，租户/区域/角色只取自服务端会话，不展示测试身份选择器）；生产构建即使未启用 OIDC 也不会降级为测试身份头，需配置 `AUTH_OIDC_*` 后使用。仅在本地 DEV（`pnpm dev`）开发构建中保留测试身份选择器与开发桩请求头。
4. 命令行验证控制面、前端代理与 BFF：

   ```bash
   curl -sS http://127.0.0.1:18080/api/v1/health
   curl -sS http://127.0.0.1:18082/api/v1/health

   TENANT=11111111-1111-4111-8111-111111111111
   REGION=22222222-2222-4222-8222-222222222222
   curl -sS -H "X-Tenant-Id: ${TENANT}" -H "X-Region-Id: ${REGION}" -H 'X-Roles: VIEWER' \
     http://127.0.0.1:18082/api/v1/bff/runtime
   ```

   直接调用控制面业务接口（不经前端）时同样必须携带 `X-Tenant-Id`、`X-Region-Id`、`X-Roles` 等请求头；角色可使用 `ADMIN`/`OPERATOR`/`AUDITOR`/`VIEWER`，权限由服务端校验并写审计。
5. 数据面 API 与指标：`http://127.0.0.1:18081/api/v1/health`、`http://127.0.0.1:18081/api/v1/metrics`。Syslog UDP/TCP 入口 `tcgp-data-plane:5514` 为集群内 ClusterIP 服务，未暴露 NodePort/LoadBalancer；当前通过集群内 `pull-fixture` Pod 或 `kubectl -n tcgp-staging exec` 发送。
6. 可重复 staging smoke 见 §3.4；`deploy-staging.sh` 只在自身执行期间临时建立 18080/18081/18082 端口转发并在退出时清理，人工访问需自行保持上述 port-forward。

**本地基础设施边界**：当前 K3s staging 的 PostgreSQL/Kafka StatefulSet、`postgres-credentials` Secret、预创建 `detected.results` topic、`pull-fixture`、本地 registry mirror 与 staging-only NetworkPolicy 来自本地 `.artifacts/staging/k8s/` 编排产物（仓库忽略、不在 Chart 与仓库中）；仅按本 Runbook 的 Helm 步骤无法重建出相同的本地集群，正式 staging/生产需使用目标环境中间件与镜像仓库。本地 staging 的 `tcgp-data-plane-secrets` 需额外注入 `INGEST_PULL_URL=http://pull-fixture:9000/records`、`INGEST_PULL_SOURCE_ID=http-pull-staging`、`INGEST_PULL_INTERVAL=200ms` 以启用 HTTP Pull fixture；本地 staging 前端镜像为浏览器 smoke 以 `--build-arg VITE_AUTH_MODE=dev-headers` 显式构建，禁止用于生产/发布镜像。完整清单与验证记录见 [staging-k3s.md](staging-k3s.md)（M5-02/#318 复验见 §12）。

**本地 Compose E2E 残留清理**：`make smoke` 使用的 `tcgp-mainline-e2e` Compose 栈不会自动销毁，验证完成后执行：

```bash
docker compose -p tcgp-mainline-e2e \
  -f deploy/compose/docker-compose.dev.yml \
  -f tests/e2e/docker-compose.mainline.yml down -v --remove-orphans
```

`recovery-drill.sh` 与 `perf-baseline.sh` 使用独立 Compose 项目并在退出时由脚本清理容器与卷。

### 3.8 形态 D：Compose 单机受限生产部署（ADR-0009）

> 适用边界：仅用于单台 Linux 主机、无 Kubernetes 集群的受限/小规模场景；属于最小规模生产形态 D，不承诺高可用、跨故障域、NetworkPolicy、PDB/HPA、Argo CD 或多区域能力，必须按 [ADR-0010](adr/0010-minimal-production-modes.md) 完成逐环境风险接受。数据面生产 profile 禁止 `L3_FAKE_KMS_*`；已实现 Vault Transit 适配器（M2-02），目标主机需在 `data-plane.env` 配置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_VAULT_ADDR` 与 `vault_token` Secret，未配置或 Vault 不可用时按 fail-closed 退出而不是回落 fake KMS；不得用开发 Compose 或 fake KMS 冒充生产验收。Kafka 仅在 Compose 内部网络运行且不映射宿主机端口，当前数据面 Kafka 客户端尚未支持 SASL/TLS，若要求端到端 Kafka TLS/SASL 应选择 A/B/C 或后续适配。K3s 单节点最小生产形态 E 由 ADR-0010 定义，部署模板/脚本待后续实现。

**前置条件**

- 单台 Linux 主机，Docker Engine + Compose v2；固定 IP/内部 DNS、NTP、宿主机防火墙默认拒绝（仅放行 HTTPS/HTTP 与设备 Syslog TLS 端口）和独立备份存储；建议按目标负载实测确定资源，不以本地 8C/30G 基线作为生产容量承诺。
- 从 `deploy/compose/prod/compose.env.example` 复制 `compose.env`，从 `control-plane.env.example`、`data-plane.env.example` 复制对应环境文件，权限均 `chmod 600`；替换全部 `REPLACE_*`，镜像使用 `release-digests.txt` 中的不可变 digest。

  - 形态 D 生产/联调必须在 `data-plane.env` 启用门户依赖的数据面功能开关，否则名单、自治对账、数据源与审计归档接口返回 404：`LISTS_ENABLED=true`（`LISTS_REGION_KEY_ID` 指向 Vault KMS key）、`AUTONOMY_ENABLED=true`（`AUTONOMY_CONTROL_PLANE_URL=http://control-plane:8080`、`AUTONOMY_SNAPSHOT_DIR`/`AUTONOMY_ACTUAL_SNAPSHOT_PATH`）、`DATASOURCE_ENABLED=true`、`AUDIT_ARCHIVE_ENABLED=true`（`AUDIT_ARCHIVE_STORE=file`、`AUDIT_ARCHIVE_WORM_DIR`、`AUDIT_ARCHIVE_STATE_DIR`、`AUDIT_ARCHIVE_CONTROL_PLANE_URL`）。数据面运行在 distroless nonroot（UID 65532），持久化目录需挂载为 UID 65532 可写；受限单机测试可使用 `/tmp/tcgp/...`。启用后重建 data-plane 并验证 `/api/v1/lists`、`/api/v1/regions/{regionId}/autonomy/status`、`/api/v1/datasources`、`/api/v1/audit:archives` 经 BFF 返回 200。
- 按 [deploy/compose/prod/secrets.example/README.md](../deploy/compose/prod/secrets.example/README.md) 在 `TCGP_SECRETS_DIR` 准备 `postgres_admin_password`、`db_migrate_password`、`db_app_password`、`oidc_client_secret`（未启用 OIDC 可为空文件）、`tls_cert`/`tls_key`、`syslog_tls_cert`/`syslog_tls_key`、`vault_token`；目录权限应为 `0700`，secret 文件设为 `0644`（Docker Compose 文件 secret 按宿主机文件权限挂载，控制面 UID 10001、网关 UID 101、数据面 nonroot 均为非 root 容器，`0600` 会导致读取 `/run/secrets/*` 时 `Permission denied`；`0700` 目录限制本机其他用户遍历），禁止提交仓库。
- 按 [deploy/compose/prod/rules.example/README.md](../deploy/compose/prod/rules.example/README.md) 在 `TCGP_RULES_DIR` 放置已审批生产规则 `*.json`；禁止使用 staging/演示规则。

**部署与验证**

```bash
# 1) 先做静态/TLS/Secret 校验（不修改主机，不启动容器）
bash scripts/release/validate-compose-prod.sh

# 2) 依次启动 PostgreSQL、初始化角色/数据库、执行两侧 Flyway 迁移
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml up -d postgres
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml run --rm db-init
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml run --rm migrate-control
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml run --rm migrate-region

# 3) 启动应用与 TLS 网关
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml up -d control-plane data-plane frontend gateway

# 4) 健康与 TLS 校验（证书域名与 DNS/HOST 对应；内部测试用 --cacert 或受控临时 --insecure 仅本地）
curl -fsS http://127.0.0.1/healthz
curl --cacert /etc/tcgp/secrets/tls_cert --resolve tcgp.local:443:127.0.0.1 -fsS https://tcgp.local/api/v1/health
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml \
  exec -T frontend wget -qO- http://data-plane:8081/api/v1/health
```

- 部署与迁移重复执行必须幂等；生产 profile 明确关闭 `demo`/`DEMO_MODE`/测试身份请求头（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`），未启用真实 OIDC 时控制面业务接口按 fail-closed 401 返回，不能以测试桩替代。
- 控制面配置了 `/api/v1/health` 健康检查（`start_period` 30s、间隔 15s）；`frontend` 通过 `depends_on.control-plane.condition=service_healthy` 等待控制面健康后再启动，避免前端 Nginx 在启动阶段解析到错误上游。
- 数据库/Kafka/应用 8080/8081 端口不映射宿主机；仅网关 80/443 与设备 Syslog TLS 6514 端口暴露。HTTPS 终止在 Nginx 网关，HTTP 仅 301 跳转 HTTPS；禁止明文 Syslog 监听。当前运行时代码未接入 Redis，生产 Compose 默认不启动 Redis；后续启用时按 ADR-0007 增加持久化与备份。
- 证书续期、私钥轮换与 Secret 更新按 `secrets.example/README.md` 与变更流程执行；升级时先替换 `compose.env` 中的 digest 并重新校验，再执行迁移与滚动重建；回滚按 §4 与 §5.3 执行。
- 生产 D 的备份/恢复演练见 §5.3；未完成目标主机启动、TLS、备份恢复与容量证据前，不得宣称形态 D 生产验收通过。

### 3.9 形态 E：K3s 单节点最小生产部署（ADR-0010）

> 适用边界：单台 Linux 主机/VM 上的单节点 K3s（1.26+）最小规模生产形态，不提供高可用、跨故障域、自动故障切换、PDB/HPA 横向扩容；必须按 [ADR-0010](adr/0010-minimal-production-modes.md) 完成逐环境风险接受。当前最小生产 values 与 preflight/install/backup/restore 脚本已实现并做过本地静态/模拟测试，尚未完成目标 K3s 主机验收；Vault Transit KMS 适配器已实现（M2-02），目标主机需配置 `L3_KMS_PROVIDER=vault` 与 Vault 连接/令牌并完成现场验证；Kafka SASL/TLS 适配仍未完成。

**前置条件**

- 单节点 K3s 1.26+，已安装 Ingress 控制器（默认要求 `INGRESS_CLASS=nginx`；K3s 可关闭 traefik 并安装 ingress-nginx，或通过 `INGRESS_CLASS`/`CLUSTER_ISSUER` 指定实际值）与 cert-manager；`kubectl`、`helm` 可用。
- 已准备目标 namespace（默认 `tcgp`）、不可变镜像 digest、区域/租户 UUID、实际域名与设备网段 CIDR；目标域名不能使用 `example.com` 占位。
- 外部 PostgreSQL 16、Kafka 3.7、可选 Redis 7 及 Secret 已按 K8s 生产约定创建：
  - `tcgp-control-plane-secrets`：`CONTROL_PLANE_DB_URL`、`CONTROL_PLANE_DB_USERNAME`、`CONTROL_PLANE_DB_PASSWORD`；
  - `tcgp-control-plane-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`；
  - `tcgp-data-plane-secrets`：`POSTGRES_DSN`、`KAFKA_BROKERS`、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`（或 `L3_VAULT_TOKEN_FILE`）；生产 profile 禁止 fake KMS，环境 values 需设置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID`、`L3_VAULT_ADDR` 等 Vault Transit 配置；
  - `tcgp-region-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`；
  - `tcgp-db-backup`：`BACKUP_PGUSER`、`BACKUP_PGPASSWORD`（备份/恢复管理账号，须为超级用户或 `BYPASSRLS`，用于绕过 `FORCE ROW LEVEL SECURITY` 逻辑备份；仅由 `backup-k3s-single.sh`/`restore-k3s-single.sh` 临时 Pod 挂载，禁止挂载到控制面/数据面应用 Pod）；
  - `tcgp-region-syslog-tls`：`syslog.crt`、`syslog.key`（Syslog TLS 服务端证书/私钥）；
  - ConfigMap `tcgp-region-rules`：至少包含一个已审批的 `*.json` 生产规则；禁止使用 staging/演示规则。
- 镜像 digest 来自 `release-digests.txt`（#186）；环境变量/Secret 中不输出明文口令、不提交仓库。

**预检与安装**

```bash
# 0) 按实际环境导出变量（digest 来自 release-digests.txt；域名替换为真实内网 DNS）
export CONTROL_DIGEST=sha256:<64位小写十六进制>
export DATA_DIGEST=sha256:<64位小写十六进制>
export FRONTEND_DIGEST=sha256:<64位小写十六进制>
export FLYWAY_DIGEST=sha256:<64位小写十六进制>
export DEVICE_CIDR=192.0.2.0/24
export TCGP_DOMAIN=tcgp.internal
export REGION_DATA_HOST=region-data.internal
export DATA_PLANE_URL=https://region-data.internal
export REGION_ID=22222222-2222-4222-8222-222222222222
export TENANT_ID=11111111-1111-4111-8111-111111111111

# 1) 静态预检（不访问集群）：渲染 k3s-single-node 最小生产 values 并检查单副本/TLS/禁桩/NetworkPolicy
CHECK_CLUSTER=0 bash scripts/release/preflight-k3s-single.sh

# 2) 目标单节点只读预检（节点数=1、K3s 版本、Secret 键、规则 ConfigMap、IngressClass/ClusterIssuer）
CHECK_CLUSTER=1 KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  INGRESS_CLASS=nginx CLUSTER_ISSUER=letsencrypt-prod \
  bash scripts/release/preflight-k3s-single.sh

# 3) 安装（脚本内部先执行 CHECK_CLUSTER=1 预检，再 Helm 渲染/部署三角色并等待 rollout）
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  INGRESS_CLASS=nginx CLUSTER_ISSUER=letsencrypt-prod \
  bash scripts/release/install-k3s-single.sh
```

- 使用的最小 values 覆盖层：`deploy/helm/tcgp/values/k3s-single-node-control-plane.yaml`、`k3s-single-node-data-plane.yaml`、`k3s-single-node-frontend.yaml`；覆盖单副本、关闭 HPA/PDB/拓扑打散、仅启用 Syslog TLS 6514、数据面挂载生产规则 ConfigMap 与 TLS Secret。
- 安装脚本默认执行健康冒烟（port-forward 控制面/数据面/前端）；可设置 `SKIP_SMOKE=1` 跳过。生产 profile 未启用真实 OIDC 时控制面业务接口 fail-closed 401；数据面已支持 Vault Transit 适配器（M2-02），目标环境需配置 Vault 连接与令牌后启动，未配置时 fail-closed，不得用 fake KMS 替代。
- 目标验收仍需：TLS 实际签发/续期、主链/权限/RLS/审计/L3 反例、重复迁移幂等、重启恢复、备份恢复演练、目标硬件容量与 ADR-0010 风险接受；未完成前不得宣称形态 E 已验收。

## 4. 回滚

> 阅读说明：§4.1–§4.3 为核心回滚与区域对账操作；§4.4–§4.66 为开发态功能边界、验证记录与接口说明，供运维排障查阅，不替代 §3、§5、§9 与附录中的标准操作步骤。

```bash
helm history tcgp-control-plane -n tcgp-staging
helm rollback tcgp-control-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-data-plane -n tcgp-staging
helm rollback tcgp-data-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-frontend -n tcgp-staging
helm rollback tcgp-frontend <REVISION> -n tcgp-staging --wait
```
Argo CD 管理的生产环境通过回退 Git 中的镜像 digest/values 触发同步，禁止在集群内手工修改资源。
形态 D（Compose 单机受限部署）回滚：将 `deploy/compose/prod/compose.env` 中四个应用/迁移镜像 digest 回退到上一已验证版本，重新执行 `bash scripts/release/validate-compose-prod.sh` 后 `docker compose --env-file ... -f deploy/compose/docker-compose.prod.yml up -d --remove-orphans`；数据库迁移只允许向前兼容，必要时按 §5.3 用备份恢复，禁止使用破坏性 down。

- 发布前可运行 `scripts/release/test-migrations.sh` 与 `scripts/release/test_helm.py` 校验角色迁移与 Helm 渲染。
- 覆盖率门禁：控制面 `mvn verify` 的 JaCoCo check 强制指令覆盖率 ≥70%；算法 `pytest --cov-fail-under=70`；数据面运行 `bash scripts/release/coverage-dataplane.sh`（真实 PostgreSQL 迁移与 `tcgp_migrate`/`tcgp_app` 角色，按核心包真实加权语句覆盖率强制各包及合计 ≥70%，不跨分组拼接口径）。

- 回滚后必须重跑 `make smoke` 与区域对账检查。
- 数据库迁移只允许向前兼容；禁止在回滚中使用破坏性 down 脚本。
- 处置类变更回滚前先确认无进行中的阻断指令，避免状态悬挂。

### 4.1 规则发布与回滚

所有请求须携带 `X-Tenant-Id`、`X-Region-Id`、`X-Roles` 与 `X-Request-Id`。

```bash
# 发布：阻断类规则必须带 approvalId，否则停留在 VALIDATED，不下发
curl -sS -X POST "$CONTROL_URL/api/v1/rules:release" \
  -H 'Content-Type: application/json' -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" \
  -H 'X-Roles: ADMIN' -d '{"rule":{...},"approvalId":"AP-2026-001"}'

# 区域上报实际生效版本
curl -sS -X POST "$CONTROL_URL/api/v1/rules:ack" -H 'Content-Type: application/json' \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  -d '{"ruleId":"R-USB-001","desiredVersion":3,"actualVersion":2}'

# 差异查询：inSync=false 时按期望版本重推
curl -sS "$CONTROL_URL/api/v1/rules:diff" -H "X-Tenant-Id: $TENANT" \
  -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER'

# 回滚到上一不可变版本
curl -sS -X POST "$CONTROL_URL/api/v1/rules:rollback" -H 'Content-Type: application/json' \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  -d '{"ruleId":"R-USB-001"}'
```

- 发布、审批、回滚与区域上报均写审计，动作前缀 `rule.release.*`。
- 回滚后确认 `GET /api/v1/rules:desired-state` 已返回上一版本，并等待区域 ACK。
- M3-03 灰度/定时下发：`PublishRequest` 支持 `rolloutMode`（`FULL/INCREMENTAL/CANARY/SCHEDULED`）、`canaryPercent`（1–100，仅 `CANARY/INCREMENTAL`）与 `effectiveFrom/effectiveUntil`（`SCHEDULED` 必填 `effectiveFrom`，窗口开始须早于结束）。灰度/增量收到 `outcome=FAILED` 的 ACK 自动进入 `PAUSED` 并写 `rule.release.paused` 审计；暂停后晚到成功 ACK 不自动恢复，但可回滚；审批、幂等与回滚约束不因灰度绕过。验证：`cd control-plane && mvn -B -Dtest='RuleReleaseRolloutTest,RuleReleaseControllerIntegrationTest,PostgresRuleReleasePersistenceIntegrationTest' test`。
- M3-03/M3-02 数据面规则同步与热生效（`internal/rulesync`）：数据面设置 `RULE_SYNC_ENABLED=true`、`RULE_SYNC_CONTROL_PLANE_URL`（默认复用 `AUTONOMY_CONTROL_PLANE_URL`）、`RULE_SYNC_INTERVAL`（默认 30s，本地 Compose 为 5s）、`RULE_SYNC_STATE_PATH`（默认 `${AUTONOMY_SNAPSHOT_DIR}/rule-sync-state.json`）、`RULE_SYNC_ACTUAL_SNAPSHOT_PATH`（默认与自治对账共享 `${AUTONOMY_SNAPSHOT_DIR}/actual.json`）。同步周期拉取 `GET /api/v1/rules:desired-state`：仅对 `DISTRIBUTING/ACKED/ACTIVE` 且在生效窗口内、DSL 合法且 canonical checksum 与发布一致（SHA-256，键排序紧凑 JSON）的规则编译并热替换检测引擎；`CANARY/INCREMENTAL` 按 `sha256(ruleId|deviceIdHash) % 100 < canaryPercent` 稳定分桶生效，`FULL/SCHEDULED` 全量；`PAUSED/FAILED` 及编译/校验失败不降级已生效版本；`EffectiveUntil` 到期回退上一版本并 ACK `outcome=EXPIRED`；失败按 `outcome=FAILED` 上报并带 `Idempotency-Key` 重试；已同步版本与 ACK 状态持久化，重启后从 `rule-sync-state.json` 离线恢复，同时原子写 `actual.json` 供 `rules:diff` 与自治对账核对。本地 Compose 已启用并完成 `R-DEMO-001` 发布→数据面 ACK→`releases=ACTIVE`→`rules:diff inSync=true`→`actual.json` 写入冒烟。验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/rulesync/...`。
- M3-06 准入联动开发态见 §4.9；M3-07 审计归档/锚定/导出开发态见 §4.7；M3-08 报表与订阅见 §4.8。

### 4.2 审计链查询与校验

所有请求须携带租户与区域上下文；审计查询行为本身也会写入审计。

```bash
# 组合过滤：时间、用户、动作、资源
curl -sS "$CONTROL_URL/api/v1/audit?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z&actor=alice&action=rule.release.publish&resource=rule:R-USB-001&page=1&pageSize=20" \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR'

# 链校验：valid=false 时按“审计链断裂”处置并检查告警
curl -sS "$CONTROL_URL/api/v1/audit:verify" \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR'
```

- 链域固定为 `region:<region_id>`，序号从 1 单调递增，`hash = SHA256(prev_hash + canonical(record))`。
- `GET /api/v1/audit` 聚合控制面审计链与区域数据面 `/api/v1/audit-records`，可按命令资源（`resource`）、设备摘要（`deviceIdHash`）或 `traceId` 过滤，并保持租户、区域与游标语义。
- `GET /api/v1/audit:verify` 分别返回 `source=control-plane` 与 `source=data-plane` 的链校验结果；空控制面链不会冒充区域链通过，区域链校验失败会触发告警。
- 审计写入失败不阻断业务，事件进入有界重试队列并触发 `AUDIT_WRITE_FAILED` / `AUDIT_RETRY_FAILED` 告警；定时任务每小时校验各链，篡改触发 `AUDIT_CHAIN_TAMPERED`。

### 4.3 区域自治与对账（M3-02 开发态）

M3-02 开发态在数据面 `internal/autonomy` 提供区域自治核心：期望/实际快照对账、5 分钟周期调度（`DefaultReconcileInterval`）、中心不可达时保留最后已知缓存、离线事件缓冲与恢复补传、连续 3 次失败升级告警（仅触发一次）、冲突人工确认队列、差异 CSV 导出；控制面继续通过 `GET /api/v1/rules:desired-state`、`POST /api/v1/rules:ack` 与 `GET /api/v1/rules:diff` 承载期望/实际版本对账。

- 启用方式（仅本地/专用测试环境）：数据面设置 `AUTONOMY_ENABLED=true`、`AUTONOMY_CONTROL_PLANE_URL`、`AUTONOMY_SNAPSHOT_DIR`、`AUTONOMY_ACTUAL_SNAPSHOT_PATH`（默认 `${AUTONOMY_SNAPSHOT_DIR}/actual.json`），并要求配置 `POSTGRES_DSN` 以写入区域审计哈希链；本地 Compose 开发拓扑已启用 `AUTONOMY_ENABLED=true` 与 `/tmp/autonomy`（见 §4.6）；启动后注册内部端点：
  - `POST /api/v1/autonomy/reconcile`（ADMIN/OPERATOR，触发一次对账并写审计）
  - `GET /api/v1/autonomy/status`（返回最近报告、缓存版本、待确认冲突与缓冲事件数）
  - `GET /api/v1/autonomy/diff`（ADMIN/OPERATOR/AUDITOR/VIEWER；返回 `text/csv` 附件并写 `autonomy.diff.export` 审计，角色不足写 DENY 审计）
  - `POST /api/v1/autonomy/conflicts/{ruleId}:confirm`（ADMIN + `X-User-Id`，重复确认幂等）
  - 所有请求必须携带与当前数据面一致的 `X-Tenant-Id`/`X-Region-Id`，越域返回 403 `AUTHZ_403` 并写 `autonomy.access` 审计。
- 运行态持久化：`AUTONOMY_SNAPSHOT_DIR` 下同时保存 `*.state.json`（离线计数、`offlineSince`、告警标记、最近报告与冲突队列含已确认项；0600 原子写）与 `offline-buffer.json`（离线事件缓冲，0600 原子写），数据面重启后恢复离线对账上下文、冲突队列与未补传缓冲事件；状态文件损坏或版本不支持时启动 fail-closed。
- 差异导出 BFF：`GET /api/v1/regions/{regionId}/autonomy/diff`（`rule:read`，跨区域 403/DENY），代理数据面 CSV 并写控制面 `autonomy.diff.export` 审计；门户 `/autonomy` 提供「导出差异 CSV」按钮并提示导出行数。
- 本地确定性验证：
  ```bash
  cd data-plane
  go test -race -count=1 -v ./internal/autonomy/...
  ```
  `TestOfflineAutonomyDrill72Hours` 模拟 72 小时断网、每 5 分钟尝试对账、事件缓冲、恢复后 5 分钟内版本对账与差异导出、连续失败仅一次升级告警、冲突人工确认幂等；输出 `offline=72h...` 演练记录。另含 `TestAutonomyRuntimeStatePersistsAcrossRestart`（重启恢复离线计数/告警/冲突队列含已确认项）、`TestFileOfflineBufferPersistsAcrossRestart`（离线缓冲跨重启保留与补传清空）与 `TestAutonomyHandlerExportsDiffCSV`（CSV/角色/审计）。
- 边界：本地确定性演练不替代目标环境 72 小时断网现场演练；真实中心-区域网络、审计链/Outbox 跨域完整性与 3 区域联合演练在 M6 生产级验收执行。

### 4.4 名单高级能力（M3-04 开发态）

数据面 `internal/lists` 提供名单高级能力：精确/通配/正则/CIDR 匹配、默认 10 万条目阈值布隆过滤器（版本随名单版本重建、命中后仍精确复核）、CSV/TSV/JSON/XLSX 批量导入与 `CREATE/UPDATE/SKIP` 逐行错误回执（错误仅含行号与原因，不回显 L3 明文）、生效窗口/到期回收、自动拉黑与动态解封、按名单版本 DEK + 目标区域 KEK 封装跨域信封加密（非目标区域无法解封，DEK 轮换后历史条目可读）以及哈希链审计。

- 启用方式（仅本地/专用测试环境）：设置 `LISTS_ENABLED=true`，并按需设置 `LISTS_REGION_KEY_ID`（默认区域 KEK）或 `LISTS_REGION_KEY_IDS`（`regionId=keyId;regionId=keyId` 多区域 KEK 映射；区域须为 UUID、keyId 仅允许字母/数字/`-`/`_`/`.` 且 1–128 字节，重复或格式非法启动 fail-closed；解析优先级：显式映射 > `LISTS_REGION_KEY_ID` 默认 > `regionId` 回退；两者同时配置启动失败。本地 Compose 开发拓扑使用 `LISTS_REGION_KEY_ID=region-local-l3` 单 KEK 演示，见 §4.6；目标环境 Vault/KMS 密钥域接入与联合现场验证纳入 M6 生产级验收）。配置 `POSTGRES_DSN` 时自动使用 PostgreSQL Store（`lists.NewPostgresStore`，持久化名单/条目密文/区域封装 DEK/导入回执，数据面重启后保留）与区域审计链日志（`lists.NewPostgresAuditLog`，名单变更写入 `audit_record` 链域 `region:<regionId>`，复用 `regionaudit.Writer` 与 `/api/v1/audit-records:verify` 校验口径）；未配置 `POSTGRES_DSN` 时回退进程内 Store 与内存审计链（仅单元测试/临时本地调试）。`V12__lists.sql` 与 `V15__lists_persistence_rls.sql`（及 Helm Chart 迁移副本）已同步：`list`/`list_import_report` 读取按租户隔离、写入要求归属区域与会话 `tcgp.region_id` 一致，`list_entry`/`list_version_key` 维持严格 `(tenant_id, region_id)` 隔离；每次读写均在事务内设置 `tcgp.tenant_id`/`tcgp.region_id`，条目仅落库 `value_cipher` 与 `value_hmac`。端点：`GET/POST /api/v1/lists`、`GET /api/v1/lists/{listId}`、`GET /api/v1/lists/{listId}/entries`、`POST /api/v1/lists/{listId}/entries:batch`、`POST /api/v1/lists/{listId}/entries:import`（`XLSX` 的 `content` 为工作簿 base64，支持 data URL 前缀）、`POST /api/v1/lists/{listId}/entries:unblock`、`POST /api/v1/lists/{listId}/entries:revoke`（§11.4 应急批量撤销：`all=true` 撤销全部 ACTIVE 条目或按 `entryIds` 批量撤销，二者互斥且 `reason` 必填，目标区域副本一次性置为 `DISABLED`、推进名单版本并写入 `list.entries.revoke` 审计）、`POST /api/v1/lists/{listId}/dek:rotate`、`DELETE /api/v1/lists/{listId}`（G2-18 名单停用，软删除语义：状态置 DISABLED、版本递增并写审计，条目不物理删除；停用后不再参与匹配，重复停用幂等）、`POST /api/v1/lists:reclaim`；写操作要求 `ADMIN`/`OPERATOR` 与 `X-User-Id`。进程启动后每 30 秒自动执行分片到期回收（`lists-expiry-reclaim`），手动 `:reclaim` 端点保留用于运维触发；条目删除语义统一为 `entries:revoke` 置 DISABLED 或 `entries:unblock` 动态解封，不物理删除 L3 索引与密文。
- 匹配索引缓存（系统设计 §5.6）：本地按 `(tenant, region, listId)` 维护有界 LRU（`LISTS_CACHE_SIZE`，默认 128），缓存解封后的匹配索引/布隆过滤器并以名单 `version` 判新，版本不一致即失效重建；解封明文仅存在区域进程内存，不落盘、不写入 Redis。可选 Redis 跨副本同步：`LISTS_REDIS_ADDR`（`host:port`，为空禁用）、`LISTS_REDIS_PASSWORD` 或 `LISTS_REDIS_PASSWORD_FILE`（仅 Secret 注入）、`LISTS_REDIS_DB`（0–15，默认 0）；名单版本变更时写入 Redis Hash `tcgp:lists:versions:<tenant>:<region>` 字段 `listId=version` 并向 `tcgp:lists:invalidate:<tenant>:<region>` 发布 `{listId,version}` 失效事件，各副本订阅后仅删除不高于事件版本的本地缓存（旧事件不误删新版本），断线自动重连。本地 Compose 已为 data-plane 配置 `LISTS_CACHE_SIZE=128` 与 `LISTS_REDIS_ADDR=redis:6379`（`depends_on` Redis 健康），目标环境可选接托管 Redis。
- 本地验证：
  ```bash
  cd data-plane
  go test -race -count=1 -v ./internal/lists/...
  # 真实 PostgreSQL 持久化、RLS 与区域审计链集成测试（需非超级用户且 NOBYPASSRLS 账号，如本地 init_roles.sql 的 tcgp_migrate/tcgp_app；未设置时自动跳过）
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 -run 'TestPostgresStoreLifecycleAndRLSIsolation|TestPostgresAuditLogPersistsRegionalChain' -v ./internal/lists/...
  python3 scripts/contract_check.py --strict
  ```
  覆盖 10 万条目布隆过滤、四种匹配、CSV/TSV/JSON/XLSX 导入与错误回执、生效窗口/到期回收、跨域信封加密与 DEK 轮换、名单条目批量撤销（ALL/IDS、跨目标区域副本计数、幂等、原因与审计链）、租户/区域隔离与审计链校验；缓存相关测试覆盖本地 LRU 容量淘汰/版本判新/失效事件不误删新版本（`TestIndexCacheLRUVersionAndInvalidation`）、写操作触发版本失效通知（`TestServiceCacheInvalidationNotifiesOnVersionChange`）、Redis RESP 版本 Hash + Pub/Sub 失效事件（`TestRedisCacheSyncNotifyWritesVersionHashAndPublishes`、`TestRedisCacheSyncSubscribeReceivesInvalidation`）与失效通知超时有界；`TestParseRegionKeyIDs` 与 `TestServiceRegionKeyMappingAndFallback` 覆盖 `LISTS_REGION_KEY_IDS` 解析校验（UUID/keyId 字符/长度/重复 fail-closed）及显式映射 > 默认 KEK > regionId 回退；集成测试进一步验证 PostgreSQL 重启后重载、（V15 策略下）跨区域目标名单匹配、版本密钥按区域隔离、冲突语义与 RLS 反例（会话区域 A 原始插入区域 B 条目被 42501 拒绝），以及名单审计写入区域 `audit_record` 链（`list.created/list.entries.batch/list.entries.import/list.dek.rotate/list.entry.unblock`）、详情不含 L3 明文、`Verify` 重算通过、跨租户不可见与篡改检测；契约见 `contracts/openapi/lists.yaml`。
- 边界：目标环境 Vault/KMS 密钥域接入与真实多 KEK 轮换现场、真实跨域信封传输与目标环境跨域审计链联合验证仍纳入 M6 生产级验收；本地固定测试 KEK 与 Compose 单 KEK 演示不得用于生产，不宣称外部威胁情报接入已完成。

### 4.5 联邦查询下推（M3-05 开发态）

中心 `POST /api/v1/regions/{regionId}/query`（需 `Idempotency-Key`、租户/区域上下文与 `DEVICE_READ` 权限）将聚合查询下推到目标区域数据面 `POST /api/v1/federation/query`；区域在只读事务中设置租户/区域 RLS 后执行聚合 SQL，仅返回 `total/pass/fail/unknown/byRiskLevel/byRule` 聚合结果，响应不含设备、IP、MAC、主机名等明细字段；跨租户/跨区域或请求体作用域与请求头不一致返回 403 `AUTHZ_403`，控制面拒绝写 DENY 审计、成功写 `federation.query` 审计，超时返回 504 `TIMEOUT_504`、依赖失败返回 503 `DEP_503`，非法过滤返回 422 `VAL_422`。

- 本地验证：
  ```bash
  cd data-plane && go vet ./internal/federation/... && go test -race -count=1 ./internal/federation/...
  cd control-plane && mvn -B -Dtest='FederationControllerIntegrationTest,DataPlaneClientTest,ControllerOpenApiContractTest' test
  python3 scripts/contract_check.py --strict
  ```
  契约见 `contracts/openapi/federation.yaml`；真实 PostgreSQL RLS 聚合集成测试需提供 `TEST_POSTGRES_DSN`，未提供时自动跳过（2026-12-24 已用临时 PostgreSQL 16 + `tcgp_migrate` 验证 `TestPostgresStoreAggregatesWithTenantAndRegionIsolation` 通过）。
- 边界：本地单测/集成验证下推聚合无明细、租户/区域拒绝与超时/失败行为；真实多区域网络、目标环境 RLS 账号隔离与容量/性能专项验收纳入 M6 生产级验收。

### 4.6 门户治理运营页面与控制面 BFF（M3-12 开发态）

M3-12 在门户补齐 M3-03/M3-04/M3-05 的治理运营页面及控制面 BFF 转发，页面只调用控制面 `/api/v1/**`，不直连区域数据面，权限不足与越域由服务端返回 403 并写入审计：

| 页面 | 路径 | 所需权限 | 说明 |
|---|---|---|---|
| 规则治理（增强） | `/rules` | `rule:read` / `rule:write` | 发布支持 `rolloutMode`（灰度/增量/定时）、1–100 灰度比例与生效窗口；展示 `PAUSED` 自动暂停提示及 `rule.release.paused` 审计入口 |
| 策略管理 | `/policies` | `policy:read` / `policy:write`（仅 ADMIN） | 策略列表/详情、创建/编辑、启停与区域/设备组绑定（生效窗口）；展示优先级、动作/审批覆盖、匹配规则/风险与冲突语义；写操作提示 `policy.create` / `policy.update` / `policy.binding.add` 审计；仅展示当前区域绑定视图，跨区域 403/404 |
| 名单管理 | `/lists` | `list:read` / `list:write` | 列表/详情只展示脱敏占位与 HMAC 索引；创建（作用域/生效窗口/到期）、批量导入（CSV/TSV/JSON/XLSX base64）与错误回执、按条目/值解封、应急批量撤销（全部 ACTIVE 或按条目 ID 列表，原因写审计）、DEK 轮换、到期回收；导出脱敏 CSV（`list:read`，仅 `***` 与 HMAC，最多 10000 条并返回截断头） |
| 区域态势与联邦聚合 | `/federation` | `device:read` | 仅展示 `total/pass/fail/unknown`、风险级别与规则聚合，不请求或展示任何明细；区分 403/422/503/504 并提示审计链接 |
| 区域自治对账 | `/autonomy` | `rule:read` / `rule:write`（对账与冲突确认） | 展示在线/离线/差异状态、缓存版本、连续失败、离线缓冲、版本差异与待确认冲突；支持导出差异 CSV（`autonomy.diff.export` 审计）；对账与冲突人工确认二次确认并提示 `autonomy.reconcile` / `autonomy.conflict.confirm` 审计 |
| 用户与权限管理（只读） | `/access` | `access:read`（仅 ADMIN） | IdP 组映射模式只读展示当前身份/数据范围、四角色权限矩阵、OIDC 组→角色映射与 MFA 约束；不提供用户 CRUD/口令存储，不返回跨租户用户、令牌或 L3 明文；非 ADMIN 请求返回 403 并写 DENY 审计 |
| 态势总览 | `/overview` | `report:read` / `device:read` / `alert:read` | 四项 KPI（合规率/在线终端/未闭环告警/处置成功率）、区域地理分布（区域聚合快照）、设备类型分布（设备列表画像样本）、合规趋势（近 7 个 24 小时滚动窗口报表）与实时告警流（复用 SSE 失效刷新）；仅展示聚合计数与脱敏摘要，不展示设备/IP/主机名或 L3 明文 |
| 模型治理 | `/models` | `model:read` / `model:write`（仅 ADMIN） | 模型列表与详情（版本、路由、灰度设备组/比例、离线指标与漂移记录）；ADMIN 可注册版本（不可覆盖）、灰度/生产发布、回滚、记录 PSI/KL 漂移与解析设备组路由；写操作携带 `Idempotency-Key` 并写 `model.register/model.publish/model.rollback/model.drift.record` 审计；只读角色禁用写操作 |
| 审计查询与归档导出（增强） | `/audit` | `audit:read` / `audit:archive`（仅 ADMIN）/ `audit:archive:delete`（仅 ADMIN）/ `audit:export` | 原有审计查询与哈希链校验之外，新增归档校验状态、归档清单、删除证明列表；立即归档（仅 ADMIN）、到期删除审批（必填审批编号与用途，仅 ADMIN）、审计导出（沿用当前筛选条件，必填审批编号与用途，展示水印/HMAC-SHA256 签名/链域根哈希/导出记录预览） |

- 控制面 BFF（写请求强制 `Idempotency-Key`，审计不记录导入内容/条目明文/解封原因）：
  - `GET/POST /api/v1/lists`、`POST /api/v1/lists:reclaim`、`GET /api/v1/lists/{listId}`、`GET /api/v1/lists/{listId}/entries`、`GET /api/v1/lists/{listId}/export`（text/csv，脱敏占位 + HMAC，不返回明文，最多 10000 条并返回 `X-TCGP-Export-Rows/Total/Truncated/Limit` 头；数据面审计 `list.entries.export`、控制面审计 `list.export`）、`POST /api/v1/lists/{listId}/entries:import`、`POST /api/v1/lists/{listId}/entries:unblock`、`POST /api/v1/lists/{listId}/entries:revoke`（`list:write`，审计 `list.entries.revoke` 仅记录模式/请求数/撤销副本数/版本，不记录条目明文或原因）、`POST /api/v1/lists/{listId}/dek:rotate`；审计动作 `list.create`、`list.export`、`list.entries.import`、`list.entry.unblock`、`list.entries.revoke`、`list.dek.rotate`、`lists.reclaim`。
  - `GET/POST /api/v1/policies`、`GET/PUT /api/v1/policies/{policyId}`、`POST /api/v1/policies/{policyId}/bindings`（读 `policy:read`，写 `policy:write` 仅 ADMIN；审计 `policy.create`、`policy.update`、`policy.binding.add`；策略/绑定表迁移 `V8__policy.sql` 已同步 Helm；`GET /api/v1/rules:desired-state` 同时返回当前区域生效策略供数据面 rulesync 热替换）；契约见 `contracts/openapi/policies.yaml`。
  - `GET /api/v1/regions/{regionId}/autonomy/status`、`GET .../autonomy/diff`（`rule:read`，text/csv 差异导出）、`POST .../autonomy/reconcile`（ADMIN）、`POST .../autonomy/conflicts/{ruleId}:confirm`（ADMIN，幂等）；审计动作 `autonomy.reconcile`、`autonomy.diff.export`、`autonomy.conflict.confirm`，跨区域返回 403 + DENY 审计。契约见 `contracts/openapi/autonomy.yaml`。
  - `GET /api/v1/auth/access`（新增权限 `access:read`，仅 ADMIN）：返回当前租户/区域上下文的用户标识、角色、有效权限、内置角色-权限矩阵、OIDC 组映射与 MFA 约束（只读）；`Cache-Control: no-store`，不返回 client secret/口令/令牌/跨租户用户/L3 明文；契约见 `contracts/openapi/auth.yaml`。
- 本地 Compose：`deploy/compose/docker-compose.dev.yml` 的 data-plane 已设置 `LISTS_ENABLED=true`、`LISTS_REGION_KEY_ID=region-local-l3`、`AUTONOMY_ENABLED=true`、`AUTONOMY_SNAPSHOT_DIR=/tmp/autonomy`（`AUTONOMY_CONTROL_PLANE_URL` 复用 `DEMO_CONTROL_PLANE_URL`）且配置 `POSTGRES_DSN`，因此名单走 PostgreSQL Store 与区域审计链（`V12`/`V15` 迁移与 `audit_record`，重启数据面后名单与条目保留）并使用单 KEK 演示；已通过创建名单/写入条目→重启数据面→读取名单与条目持久化冒烟，以及名单操作写入 `audit_record`（`list.created`/`list.entries.batch`）后 `GET /api/v1/audit-records:verify` 返回 `valid=true` 冒烟；控制面 BFF 真实链路（带 `Idempotency-Key` 经 `18080` 创建/批量/导入含重复行错误回执/查询）已验证写入 PostgreSQL 且区域审计链校验 `valid=true`。支持通过 `LISTS_REGION_KEY_IDS` 配置区域 KEK 多映射（单测与信封测试覆盖；开发 Compose 仍以单 KEK 演示）；Vault/KMS 密钥域接入与真实跨域联合验证仍纳入 M6 生产级验收，不得用于生产。
- 本地验证：
  ```bash
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build
  cd frontend && pnpm test:e2e:states   # 含 M3-12 页面场景、OIDC 角色/CSRF/幂等与 axe 扫描
  cd control-plane && mvn -B -Dtest='ListControllerIntegrationTest,PolicyControllerIntegrationTest,RegionAutonomyControllerIntegrationTest,AccessControllerIntegrationTest,ApiKeyControllerIntegrationTest,ApiKeyMtlsIntegrationTest,ApiKeyServiceTest,ControllerOpenApiContractTest,PermissionCatalogTest,DataPlaneClientTest' test
  python3 scripts/contract_check.py --strict
  ```
- 边界：M3-08 报表/订阅页面 `/reports` 已随 M3-08 接入（见 §4.8）；策略管理页面 `/policies` 与策略期望状态下发/数据面热替换见 §4.11；用户/权限管理页面 `/access` 已按 IdP 组映射模式以只读角色矩阵/组映射概览接入（不提供用户 CRUD 与口令存储）；用户增删改与组成员关系由企业 IdP 管理，正式豁免记录见 [ADR-0011](adr/0011-user-management-idp-exemption.md)；角色维持内置 4 类与固定权限矩阵、不提供平台内自定义角色 CRUD 的口径收敛见 [ADR-0014](adr/0014-builtin-roles-idp-mapping.md)（G-14，受控偏差）；机器 API Key 已通过控制面 `auth:api_key:manage` 管理接口与 `X-Api-Key` 认证路径补齐（见 §1 与 §4.10；生产 mTLS 证书透传与现场轮换联调归 M6）；平台内人员 CRUD 已按 ADR-0011/ADR-0014 收敛为不在平台内提供（受控偏差）；目标环境 OIDC IdP 现场联调归 M6 生产级验收。

### 4.7 审计冷热归档、根哈希锚定与导出（M3-07 开发态）

M3-07 在数据面新增 `internal/auditarchive`，实现审计热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）分层、每日根哈希锚定、归档校验、失败有界缓冲与告警；控制面新增锚点接收/连续性校验、归档 BFF 代理与审计导出（带审批/用途/水印/签名）。

- 开发态配置（数据面）：`AUDIT_ARCHIVE_ENABLED=true`、`AUDIT_ARCHIVE_STORE`（`file` 默认本地文件系统 WORM 替身，`s3` 为 S3 兼容 Object Lock/WORM 桶）、`AUDIT_ARCHIVE_WORM_DIR`（文件系统 WORM 替身目录）、`AUDIT_ARCHIVE_STATE_DIR`（失败缓冲 `pending.json`）、`AUDIT_HOT_RETENTION_DAYS`（默认 180）、`AUDIT_ARCHIVE_RETENTION_YEARS`（默认 3，仅允许 1 或 3）、`AUDIT_ARCHIVE_INTERVAL`（默认 24h；本地 Compose 开发态为 5m 便于验证）、`AUDIT_ARCHIVE_MAX_BATCH`（默认 5000）、`AUDIT_ARCHIVE_MAX_PENDING`（默认 100）、`AUDIT_ARCHIVE_CONTROL_PLANE_URL`（默认复用 `DEMO_CONTROL_PLANE_URL`）。控制面导出签名密钥 `TCGP_AUDIT_EXPORT_SIGNING_KEY` 仅通过环境变量/Secret 注入，缺失时导出返回 503 `DEP_503`，不得写入仓库或明文提交；控制面 BFF 对归档运行/校验使用独立长超时（`app.data-plane.long-read-timeout-ms`，默认 30000ms），避免与数据面向控制面上报锚点的 3s 超时形成等时竞态；控制面数据库连接池 `validation-timeout=1000ms`（小于 `connection-timeout=3000ms`）以限制数据库重启后坏连接校验阻塞。
- S3 兼容 WORM 桶配置（`AUDIT_ARCHIVE_STORE=s3`）：`AUDIT_ARCHIVE_S3_ENDPOINT`（S3 兼容 path-style 端点，如 `https://minio.internal:9000`）、`AUDIT_ARCHIVE_S3_REGION`（默认 `us-east-1`）、`AUDIT_ARCHIVE_S3_ACCESS_KEY`、`AUDIT_ARCHIVE_S3_SECRET_KEY` 或 `AUDIT_ARCHIVE_S3_SECRET_KEY_FILE`（必填其一，Secret 文件优先，不写日志）、可选 `AUDIT_ARCHIVE_S3_SESSION_TOKEN`/`AUDIT_ARCHIVE_S3_SESSION_TOKEN_FILE`、`AUDIT_ARCHIVE_S3_OBJECT_LOCK_MODE`（`GOVERNANCE` 默认或 `COMPLIANCE`）、`AUDIT_ARCHIVE_S3_BYPASS_GOVERNANCE`（默认 `true`，仅 `GOVERNANCE` 下删除到期对象时附加 `x-amz-bypass-governance-retention`；`COMPLIANCE` 下不发送）、`AUDIT_ARCHIVE_S3_AUTO_CREATE_BUCKETS`（默认 `false`；仅本地验证可在初始化时创建带 Object Lock 的 `audit-archive`/`audit-anchor`/`audit-deletion-proof` 桶）、`AUDIT_ARCHIVE_S3_TIMEOUT`（默认 `10s`）。适配器 `internal/auditarchive/s3.go` 使用 AWS SigV4 签名、`If-None-Match: *` 条件写入、写入时携带 `x-amz-object-lock-mode` 与 `x-amz-object-lock-retain-until-date`（当前时间 + 1/3 年）、同校验和幂等读取校验、不同内容返回 `ErrObjectExists`、禁止覆盖；目标桶的保留策略/版本控制/生命周期与凭证由 Secret 提供，真实 WORM 桶验收纳入 M6 生产级验收。验证：`cd data-plane && go test -race -count=1 ./internal/auditarchive/... ./internal/config/...`。
- 本地 Compose：`deploy/compose/docker-compose.dev.yml` 已为 data-plane 启用上述归档变量，为 control-plane 注入本地演示用导出签名密钥（仅开发态，禁止用于共享/生产）；本地默认使用文件系统 WORM 替身（只追加、只读、同校验和幂等、禁止覆盖），可切换 `AUDIT_ARCHIVE_STORE=s3` 对接本地 S3 Object Lock 兼容服务；生产对象存储/WORM 桶验收纳入 M6 生产级验收。
- 归档行为：每次任务先重试失败缓冲，再导出 `occurred_at <= now - hotRetentionDays` 且未归档的连续序号记录为 `CSV_GZ`（每行带固定水印列），写入 WORM 桶 `audit-archive`（对象 + `.manifest.json` 清单）并回写 `audit_archive_index`（`from_seq/to_seq`、`root_hash`、对象校验和、`retention_years`、`delete_after`）；归档对象不可覆盖，同路径同校验和幂等。
- 到期删除审批与删除证明（`V16__audit_archive_deletion.sql`）：`POST /api/v1/audit:archives:delete`（控制面需 `audit:archive:delete`，仅 ADMIN；必填 `approvalId` 与 `purpose`，写 `audit.archive.delete` 审计）代理数据面 `POST /api/v1/audit-archives:delete`。数据面清理 `delete_after<=now` 的归档对象（归档对象 + `.manifest.json`，索引标记 `deleted_at`/`deletion_proof_id`）及已归档且超过热保留期的**链首连续前缀**热记录；在数据库事务内复核热删除计数与检查点哈希后删除 `audit_record` 前缀、标记归档已删除，并生成不可变 WORM 删除证明对象（桶 `audit-deletion-proof`，路径 `proofs/<tenant>/<region>/<proofId>.json`，含 `deletedArchives` 哈希清单、`hotPurge` 检查点 `(checkpointSeq/checkpointHash)` 与受影响 `anchorSnapshots`）后写入 `audit_archive_deletion_proof` 索引；无到期内容时返回 `executed=false` 且不生成证明。`GET /api/v1/audit:deletion-proofs`（`AUDIT_READ`）查询删除证明索引。热链校验从最新删除检查点后继续并保持链长度/根哈希连续；归档校验会校验删除证明对象与索引一致、已删除归档由证明覆盖，并在锚点哈希无法由热链/归档重算时回退删除证明中的锚点快照。真实对象存储 WORM 桶接入、审批流系统对接与跨境/留存现场验证仍纳入 M6 生产级验收；本地文件系统 WORM 删除替身仅用于开发态验证。
- 有界缓冲与告警：归档、锚定或锚点上报失败时写入本地 `pending.json` 有界缓冲（超限丢弃最旧并告警 `AUDIT_ARCHIVE_BUFFER_FULL`），同时向统一告警服务写入 `AUDIT_ARCHIVE_FAILED` / `AUDIT_ANCHOR_REPORT_FAILED`（CRITICAL）；下一次任务按操作幂等重试。源数据仍在 `audit_record`，缓冲不保存 L3 明文。
- 每日根哈希锚定：锚定前校验当前区域审计热链；通过后写入 WORM `audit-anchor` 对象与 `audit_archive_anchor`（链长度、根哈希、前序锚点日期/根哈希、`reported_to_center`），并上报控制面 `POST /api/v1/audit:region-anchors`（数据面以 `X-Roles: ADMIN` 与确定性 `Idempotency-Key` 发送）。控制面写入 `region_audit_anchor` 摘要索引并校验跨日连续性/同长度根哈希/回退；冲突返回 409、写 `audit.anchor.report` DENY 审计并触发 `AUDIT_ANCHOR_CONFLICT`（CRITICAL）告警。
- 控制面 BFF/接口（均要求租户/区域上下文与 RBAC）：
  - `GET /api/v1/audit:archives`（`AUDIT_READ`）查询归档索引；`POST /api/v1/audit:archives:run`（`AUDIT_ARCHIVE`，仅 ADMIN）触发归档/锚定/重试并写 `audit.archive.run` 审计；`GET /api/v1/audit:archives:verify`（`AUDIT_READ`）校验热链、归档对象校验和/内容链/水印、删除证明与锚点连续性/热链匹配。
  - `POST /api/v1/audit:archives:delete`（`audit:archive:delete`，仅 ADMIN；`approvalId`/`purpose` 必填）执行到期清理并保留删除证明，写 `audit.archive.delete` 审计；`GET /api/v1/audit:deletion-proofs`（`AUDIT_READ`）查询删除证明索引。
  - `GET /api/v1/audit:region-anchors`（`AUDIT_READ`）查询中心锚点与连续性结果；`POST /api/v1/audit:region-anchors`（`AUDIT_ARCHIVE`，数据面上报）接收锚点摘要。
  - `POST /api/v1/audit:export`（`AUDIT_EXPORT`，`approvalId` 与 `purpose` 必填）导出匹配记录，返回 `watermark`、`signatureAlgorithm=hmac-sha256`、`signature`、控制面/区域链域根哈希 `chainRoots` 与逐条水印；导出行为写入 `audit.export` 审计（含审批编号/用途/导出 ID/签名，不含 L3 明文）；超过 `AUDIT_EXPORT_MAX_RECORDS`（默认 5000）返回 422。
  - 契约见 `contracts/openapi/audit.yaml`；控制面迁移 `V4__region_audit_anchor.sql` 与数据面迁移 `V13__audit_archive.sql`、`V16__audit_archive_deletion.sql` 已同步 Helm Chart 迁移副本。
- 门户 `/audit`：在原有审计查询与哈希链校验之外，接入 M3-07 归档管理面板——聚合归档校验状态（热链长度/归档/锚点/删除证明计数与问题列表）、区域根哈希锚点连续性（`GET /api/v1/audit:region-anchors`，锚点连续/异常、最新锚点日/链长度与锚点列表）、归档清单（归档日期/序号范围/对象键/校验和/保留期/可删除时间/状态）、删除证明列表（审批编号/用途/执行人/删除归档数/热清理检查点/证明对象）；`audit:archive` 可触发立即归档，`audit:archive:delete` 可填写审批编号与用途执行到期删除，`audit:export` 可按当前筛选条件导出审计并展示水印、签名、链域根哈希与导出记录预览（仅预览前 20 条并提示总数）。所有写操作沿用控制面 BFF 的 `Idempotency-Key`、OIDC CSRF 与租户/区域范围校验。
- 本地验证：
  ```bash
  cd data-plane && go vet ./... && go test -race -count=1 ./internal/auditarchive/...
  # 真实 PostgreSQL 删除审批/删除证明/检查点续验集成测试（需非超级用户且 NOBYPASSRLS）
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 -run 'TestPostgresArchiveAnchorAndVerify' ./internal/auditarchive/...
  cd control-plane && mvn -B -Dtest='RegionAuditAnchorServiceTest,AuditExportServiceTest,AuditArchiveControllerIntegrationTest,PermissionCatalogTest,DataPlaneClientTest,ControllerOpenApiContractTest' test
  cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm test:e2e:states
  bash scripts/release/test-migrations.sh
  python3 scripts/contract_check.py --strict
  # Compose 开发态冒烟（ADMIN）
  curl -sS -X POST "$CONTROL_URL/api/v1/audit:archives:run" \
    -H "Idempotency-Key: smoke-audit-archive-1" -H "X-Tenant-Id: $TENANT" \
    -H "X-Region-Id: $REGION" -H "X-Roles: ADMIN" -H "X-User-Id: smoke-admin"
  curl -sS "$CONTROL_URL/api/v1/audit:archives:verify" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H "X-Roles: AUDITOR" -H "X-User-Id: smoke-auditor"
  curl -sS "$CONTROL_URL/api/v1/audit:region-anchors" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H "X-Roles: AUDITOR" -H "X-User-Id: smoke-auditor"
  ```
- 边界：文件系统 WORM 与本地哈希锚定仅为开发态替身；到期删除审批与删除证明已在本地替身链路实现并通过单测/PG 集成测试（含热链检查点续验与归档删除证明覆盖），但目标对象存储/WORM 桶（S3 Object Lock 等）、真实审批流系统对接、跨境/留存策略现场验证、真实多区域锚点连续性演练纳入 M6 生产级验收；审计导出签名密钥须由目标环境 Secret 管理并轮换。

### 4.8 运营报表、区域对比与订阅（M3-08 开发态）

M3-08 在数据面新增 `internal/reporting` 只读聚合包，在控制面新增报表 BFF、聚合快照、订阅调度与失败重试、报表导出及门户页面 `/reports`，按租户/区域/规则维度出具合规率、覆盖率、处置率、误报率与同租户区域对比；全部响应仅含聚合指标，不含设备、IP、MAC、主机名等明细，不做自定义 BI 建模与对外数据开放。

- 数据面：`GET /api/v1/reports/compliance`（要求 `X-Tenant-Id`/`X-Region-Id`，角色 ADMIN/OPERATOR/AUDITOR/VIEWER）在只读事务（`ReadOnly`）内设置 `tcgp.tenant_id`/`tcgp.region_id` 后由 RLS 约束聚合 `device`/`compliance_result`/`action`/`alert`；支持 `from`/`to`（RFC3339，默认最近 24h，范围 ≤366 天）、`timezone`（IANA，默认 `Asia/Shanghai`）、`ruleId`（≤128），返回 `summary` 与按 `(rule_id, rule_version)` 聚合的 `byRule`。指标口径在响应 `metricDefinitions` 中声明：
  - 合规率 = PASS / (PASS+FAIL+UNKNOWN)；覆盖率 = 窗口内有检测结果的设备数 / 区域未删除设备总数；
  - 处置率 = EFFECTIVE / (EFFECTIVE+FAILED+ROLLED_BACK)；
  - 误报率 = 被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（`compliance_result.false_positive=true` 且原 `verdict=FAIL`，来自 UC-05 独立误报标记，不再以处置回滚代理；处置回滚仍单列 `rolledBack` 计数）。
  - 迁移 `data-plane/migrations/V14__action_rule_id.sql` 为 `action` 增加可空 `rule_id` 并回填，使规则维度处置口径可用；该字段不进入 `action.command.v1` 事件契约。迁移 `V17__false_positive.sql` 增加 `compliance_result` 独立误报字段及 `false_positive_review`/`rule_sample`/`improvement_item` 表（RLS 按租户/区域隔离）。
- 独立误报标记闭环（UC-05，`internal/falsepositive`）：数据面端点 `POST /api/v1/false-positives`（需 `X-Tenant-Id`/`X-Region-Id`/`X-User-Id` 与 ADMIN/OPERATOR 角色；只允许标记 `verdict=FAIL` 的检测结果，原因必填 ≤500 字符且禁止 L3 明文）在同一事务内回写 `compliance_result` 独立误报字段、写入 `false_positive_review` 复核记录、反馈 `rule_sample` 样例（`expectedVerdict=PASS`、仅脱敏证据）并生成 `improvement_item`（`OPEN`），重复标记幂等返回 `alreadyMarked=true`；请求同时提供 `listId`/`entryId` 时联动名单动态解封（记录解封原因与更新条目数），解封失败中止标记。复核审计写入区域审计链 `false_positive.marked`（含复核/样例/改进项 ID 与解封计数，不含明文）。查询端点 `GET /api/v1/false-positives`、`GET /api/v1/false-positive-samples`、`GET /api/v1/improvement-items`。控制面 BFF（新增权限 `false_positive:read`（四角色）/`false_positive:write`（OPERATOR/ADMIN））：`POST /api/v1/false-positives`（写 `false_positive.marked` 控制面审计）、`GET /api/v1/false-positives`、`GET /api/v1/false-positive-samples`、`GET /api/v1/improvement-items`，契约见 `contracts/openapi/false-positives.yaml`；检测结果查询响应新增 `falsePositive`/`falsePositiveMarkedAt`/`falsePositiveMarkedBy`/`falsePositiveReason`/`falsePositiveCategory`/`falsePositiveReviewId` 字段。前端 `/compliance-results` 展示误报标记、标记误报弹窗（分类/原因/可选名单解封）及复核记录/样例库/改进项三个列表。
- 本地验证（误报闭环与报表口径）：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/falsepositive/... ./internal/reporting/...
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 ./internal/falsepositive/... ./internal/reporting/...
  cd control-plane && mvn -B -Dtest='FalsePositiveControllerIntegrationTest,PermissionCatalogTest,ReportControllerIntegrationTest' test
  python3 scripts/contract_check.py --strict
  ```
  覆盖误报标记主链路（复核记录/样例反馈/改进项/区域审计链）、幂等、PASS/UNKNOWN 拒绝、跨租户/区域隔离与 RLS、名单误命中动态解封及失败中止、报表误报率新口径与规则维度聚合。
- 控制面权限：新增 `report:read`（VIEWER/OPERATOR/AUDITOR/ADMIN）、`report:write`（OPERATOR/ADMIN）、`report:export`（AUDITOR/ADMIN）；`PermissionCatalogTest` 与前端权限目录已同步。所有接口强制租户/区域范围校验，越权返回 403 `AUTHZ_403` 并写 DENY 审计。
- 控制面接口与审计（契约见 `contracts/openapi/reports.yaml`）：
  - `GET /api/v1/reports/compliance`（`report:read`）：代理区域报表，规则维度分页（`page`/`pageSize`，默认 1/20，最大 200），同时以租户/区域级聚合指标更新 `report_snapshot`，写 `report.compliance.query` 审计（含时间窗口、时区、规则、分页与指标值，不含明细）。
  - `GET /api/v1/reports/regions`（`report:read`）：先刷新当前区域聚合快照再返回同租户各区域聚合快照；非 ADMIN 仅返回当前会话区域，ADMIN 可查看同租户其他区域聚合快照（`scope=TENANT`），不跨租户、不返回明细，写 `report.regions.view` 审计。
  - `POST /api/v1/reports/export`（`report:export`）：要求 `approvalId` 与 `purpose`，返回 `watermark`（`TCGP-REPORT|tenant|region|user|purpose|exportedAt`）、`signatureAlgorithm=hmac-sha256` 与 `signature`；写 `report.export` 审计（不含明细）；签名密钥 `TCGP_REPORT_EXPORT_SIGNING_KEY` 缺失时返回 503 `DEP_503`，仅通过环境变量/Secret 注入。
  - `GET/POST /api/v1/reports/subscriptions`、`PUT /api/v1/reports/subscriptions/{subscriptionId}`、`POST /api/v1/reports/subscriptions/{subscriptionId}:run`、`GET .../{subscriptionId}/runs`：订阅按租户/区域隔离，支持 `HOURLY/DAILY/WEEKLY`、IANA 时区与可选 `ruleId`；投递通道为 `LOG`（仅日志聚合摘要）、`WEBHOOK`（POST 聚合 JSON，禁止凭据/云元数据地址，超时与错误信息不含完整地址）、`IM`（即时通讯 Webhook，POST 聚合 JSON 并标记 `channel=IM`）与 `EMAIL`（SMTP 聚合摘要邮件，最多 10 个逗号分隔收件人，禁止头部注入）。WEBHOOK/IM 按系统设计 §6.5 附加 `X-TCGP-Timestamp`（Unix 秒）与 `X-TCGP-Signature: sha256=<hex(HMAC-SHA256(secret, timestamp + "." + 原始请求体))>` 防重放，签名密钥 `REPORT_SUBSCRIPTION_WEBHOOK_SECRET`（仅 Secret 注入）缺失时 fail-closed 拒绝投递；EMAIL 使用 `REPORT_SUBSCRIPTION_SMTP_HOST`（为空时 fail-closed）、`REPORT_SUBSCRIPTION_SMTP_PORT`（默认 587）、`REPORT_SUBSCRIPTION_SMTP_USERNAME`、`REPORT_SUBSCRIPTION_SMTP_PASSWORD`（仅 Secret 注入）、`REPORT_SUBSCRIPTION_SMTP_FROM`、`REPORT_SUBSCRIPTION_SMTP_TLS_MODE`（`STARTTLS` 默认/`SSL`/`NONE`）与超时，邮件正文仅含聚合指标与规则维度，不含设备/IP/MAC/主机名等明细；重试默认最多 3 次并经指数退避后告警。写操作要求 `report:write`，审计动作 `report.subscription.create/update/run/delivered/delivery_failed/failed`。
  - 订阅重试与告警：`ReportSubscriptionWorker`（`REPORT_SUBSCRIPTION_WORKER_ENABLED`，默认间隔 60s、初始延迟 30s）处理到期订阅与到期的 `RETRYING` 运行；失败按尝试次数指数退避（默认 30s × 2^(attempt-1)，上限 300s，最多 3 次，可按环境变量覆盖）；耗尽后状态置 `FAILED`、写 `report.subscription.failed` 审计并经 `AuditAlertSink` 触发 `REPORT_SUBSCRIPTION_FAILED`（HIGH）告警；重试中保留脱敏 `lastError` 与下次重试时间。
  - 数据隔离：报表快照与运行记录只存聚合摘要/脱敏错误；数据面调用由 Worker 以内部上下文（`X-Roles: ADMIN`）按订阅租户/区域发起并由数据面 RLS 再次校验；不存在跨租户/跨区域明细查询入口。
- 迁移与配置：控制面迁移 `control-plane/V5__report_subscription.sql` 新增 `report_snapshot`、`report_subscription`、`report_subscription_run`（已同步 Helm Chart 迁移副本），`V6__report_subscription_channels.sql` 扩展通道约束支持 `EMAIL/IM`；`test-migrations.sh` 断言更新为 12/24（V15 名单持久化 RLS 策略、V17 独立误报标记/样例库/改进项、V18 准入状态持久化、V19 告警维护窗口、V20 数据源/采集任务/执行记录、V21 检测结果 `cost_ms`、V22 设备 `merged_into`/`merged_at` 与 `device_merge_history`、V23 `device_config_snapshot`、V24 `fingerprint_rule`/`fingerprint_review`；控制面 V6 通道约束、V7 `api_key` 表、V8 `policy`/`policy_binding` 表、V9 `emergency_stop` 表、V10 `node`/`node_registration_token` 表、V11 `tenant`/`region` 表与 V12 `config_version` 表）。配置项：`REPORT_STORE`（默认 `postgres`，测试/demo 为 `memory`）、`TCGP_REPORT_EXPORT_SIGNING_KEY`、`REPORT_MAX_RULES`（导出上限，默认 500）、`REPORT_SUBSCRIPTION_*`（含 `REPORT_SUBSCRIPTION_WEBHOOK_SECRET`、`REPORT_SUBSCRIPTION_SMTP_*`；签名密钥/SMTP 密码/未配置 SMTP 主机时对应通道 fail-closed）。本地 Compose 的 control-plane 已注入仅开发用 `TCGP_REPORT_EXPORT_SIGNING_KEY` 与 `REPORT_SUBSCRIPTION_WEBHOOK_SECRET`，demo profile 使用内存仓储并启用订阅 Worker；本地未配置 SMTP 主机时 EMAIL 通道 fail-closed，测试通过进程内假 SMTP 服务器验证认证与聚合邮件内容。
- 前端：新增 `/reports` 运营报表与订阅页（查询条件/时区/规则过滤、汇总指标与口径说明、规则维度分页、区域对比聚合、导出审批/用途/水印签名、订阅创建/编辑/启停/立即投递、运行记录与重试状态、403/422/503/504 提示与审计链接）；导航更新为 11 个页面，权限按 `report:read/write/export` 控制按钮可用性；未返回任何明细字段。
- 本地验证：
  ```bash
  cd data-plane && go vet ./... && go test -race -count=1 ./internal/reporting/...
  # 真实 PostgreSQL 聚合验证（可选）
  TEST_POSTGRES_DSN="postgres://tcgp:tcgp_dev_only@<pg-host>:5432/tcgp?sslmode=disable" \
    go test -race -count=1 -run TestPostgresStoreAggregatesMetricsAndRuleDimensions -v ./internal/reporting/...
  cd control-plane && mvn -B -Dtest='ReportControllerIntegrationTest,ReportSubscriptionServiceTest,ReportDeliveryServiceTest,DataPlaneClientTest,ControllerOpenApiContractTest,PermissionCatalogTest' test
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build
  cd frontend && pnpm test:e2e:states
  bash scripts/release/test-migrations.sh
  python3 scripts/contract_check.py --strict
  # Compose 冒烟（重建后）
  curl -sS "$CONTROL_URL/api/v1/reports/compliance?timezone=Asia/Shanghai" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H "X-Roles: VIEWER" -H "X-User-Id: smoke-viewer"
  curl -sS -X POST "$CONTROL_URL/api/v1/reports/subscriptions" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: smoke-report-sub-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H "X-User-Id: smoke-operator" \
    -d '{"name":"smoke-daily","schedule":"DAILY","timezone":"Asia/Shanghai","channel":"LOG","enabled":false}'
  curl -sS -X POST "$CONTROL_URL/api/v1/reports/subscriptions/<subscriptionId>:run" \
    -H "Idempotency-Key: smoke-report-run-1" -H "X-Tenant-Id: $TENANT" \
    -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H "X-User-Id: smoke-operator"
  ```
- 边界：LOG/WEBHOOK/IM/EMAIL 通道代码与签名/SMTP 配置已实现并通过单测/集成测试，但目标环境真实 SMTP 服务器、IM 平台 Webhook 与 TLS 证书对接、签名密钥轮换及投递可达性验收归 M6 目标环境验收；SMS 报表通道不单独承诺（M6 文档口径已收敛为 SMTP/IM/Webhook/Email，见 Task 25 决策）；报表聚合当前直接查询区域业务表，`1 万终端/20 区域` 容量与大时间范围离线预聚合/归档报表优化归 M6-05/M6-08；误报率已切换为 UC-05 独立误报标记口径（本地闭环与报表聚合已实现），外部样例库/改进项工单系统对接与生产误报运营流程归 M6-08；自定义 BI 建模不列入本项目范围（G2-30 决策删除承诺）；区域对比跨区域生产演练纳入 M6 生产级验收。

### 4.9 准入联动：802.1X/MAB/Portal、RADIUS CoA 与 DHCP 强制（M3-06 开发态）

M3-06 在数据面新增 `internal/admission`，实现 802.1X/MAB/Portal 准入事件、RFC 5176 RADIUS CoA/Disconnect、DHCP 强制（阻断/恢复）、隔离 VLAN 与恢复路径回读，并通过 `enforcement.Adapter` 接入既有处置编排，保持审批、双人复核、生效窗口、幂等与补偿语义不变。支持 `simulator`（本地协议替身）与 `live`（外部 RADIUS CoA 目标 + 外部 DHCP 强制网关，HMAC 签名）两种模式；真实现网 NAS/DHCP 设备兼容性、回读与变更窗口验证纳入 M6 生产级验收。

- 数据面配置（仅通过环境变量或 Secret 文件注入，不写入代码或仓库）：
  - `ADMISSION_ENABLED=true` 启用（要求配置 `POSTGRES_DSN` 以写入区域审计链，且 `DETECTION_TENANT_ID`/`REGION_ID` 为 UUID）；
  - `ADMISSION_MODE=simulator|live`（默认 `simulator`，其他值启动 fail-closed）；`live` 模式额外要求 `ADMISSION_COA_TARGET`（外部 NAS/AAA CoA UDP 目标 `host:port`）、`ADMISSION_DHCP_GATEWAY_URL`（外部 DHCP 强制网关，非 loopback 必须 HTTPS 且禁止 URL 凭据）与 `ADMISSION_GATEWAY_SECRET` 或 `ADMISSION_GATEWAY_SECRET_FILE`（网关请求 HMAC 签名密钥）；
  - `ADMISSION_AUTHORIZED_VLAN`（默认 `100`）与 `ADMISSION_QUARANTINE_VLAN`（固定 `999`，与 `QUARANTINE` 动作契约默认目标一致，且必须与授权 VLAN 不同）；
  - `ADMISSION_NAS_ID`（默认 `nas-sim`）、`ADMISSION_TIMEOUT`（默认 `2s`）、`ADMISSION_ATTEMPTS`（默认 `3`）；
  - `ADMISSION_RADIUS_SECRET` 或 `ADMISSION_RADIUS_SECRET_FILE`（RADIUS CoA 报文认证共享密钥，必填；`_FILE` 仅由 Kubernetes Secret/Vault 挂载，禁止提交到仓库或写入日志/状态接口）；
  - 可选 `ENFORCEMENT_ADAPTER=admission` 让 Kafka 检测结果触发的处置动作走准入适配器；未启用准入时该配置启动失败，默认仍为 `simulator`。
  - 本地 Compose 已在 data-plane 启用 `ADMISSION_ENABLED=true`、`ADMISSION_MODE=simulator`、VLAN `100/999` 与仅本地演示用 `ADMISSION_RADIUS_SECRET`；`deploy/helm/tcgp/values/m3-local-region-data-plane.yaml` 同步本地/专用测试值（生产环境不得复用演示密钥）。
- 协议替身与回读：
  - 802.1X/MAB/Portal：`NACSimulator` 维护会话（会话 ID 由租户/区域/设备 HMAC 摘要派生，仅保存 `deviceIdHash`、认证方式、NAS 标识、状态与 VLAN，不保存 MAC/IP/主机名）；认证成功进入授权 VLAN，认证失败写入 `REJECTED` 并默认阻断 DHCP 策略。
  - 状态持久化（V18）：`POSTGRES_DSN` 配置时使用 `admission.PostgresStateStore` 将当前租户/区域的准入状态快照写入 `admission_state`（RLS 按 `(tenant_id, region_id)` 隔离；仅含会话、事件幂等结果、DHCP 模拟租约/阻断、预快照与处置映射，不含 RADIUS 密钥与客户端临时 UDP 地址）；服务启动恢复状态，状态变更后 best-effort 落库（2s 超时，失败仅日志不影响主链路），数据面重启后会话、隔离 VLAN、DHCP 阻断/恢复与 `eventId` 幂等结果保持。
  - RADIUS CoA：`simulator` 模式 loopback UDP 替身实现 RFC 5176 报文编解码与 MD5 Request/Response Authenticator 校验（CoA-Request/Disconnect-Request 及 ACK/NAK）；`live` 模式通过同一 RFC 5176 客户端将 CoA/Disconnect 发送到 `ADMISSION_COA_TARGET`，校验响应 Authenticator/Identifier，NAK 映射为不可重试拒绝，超时映射为可重试连接超时；NAS 返回 ACK 后同步本地会话登记状态用于后续回读/补偿（不做本地模拟状态伪装，真实设备配置需目标环境联调与设备侧回读）。
  - DHCP 强制：`simulator` 模式 loopback UDP 替身实现 DHCPv4 DISCOVER/OFFER/REQUEST/ACK/NAK 与 FORCERENEW（RFC 3203）；`live` 模式经外部 DHCP 强制网关执行并**真实回读**：`POST {ADMISSION_DHCP_GATEWAY_URL}/api/v1/admission/dhcp/enforce`（JSON `{tenantId,regionId,deviceIdHash,blocked,eventAt}`，2xx 成功、4xx 拒绝、5xx/超时按可重试映射）与 `POST .../api/v1/admission/dhcp/readback`（JSON `{tenantId,regionId,deviceIdHash}`，返回 `{state,blocked,address?,leaseUntil?}`，404 视为 `NONE`）；两接口均带 `X-TCGP-Timestamp` 与 `X-TCGP-Signature: sha256=<hex(HMAC-SHA256(secret, timestamp + "." + 原始请求体))>`，密钥仅经 Secret 注入，错误/日志不输出密钥与完整响应体；网关返回状态与期望不一致时由编排层触发补偿。
  - 隔离与恢复：`QUARANTINE`/`VLAN_MOVE` 经 CoA 迁移 VLAN 并触发 DHCP 强制续约；`BLOCK`/`PORT_ISOLATE` 经 CoA Disconnect 并阻断 DHCP 租约；适配器在每次下发后回读会话 VLAN/状态与 DHCP 租约，不一致由编排层触发补偿；`Rollback` 按快照恢复原 VLAN/授权状态与 DHCP 策略并再次回读校验。
  - 失败与补偿：下发步骤部分失败时适配器先按快照尝试补偿，补偿成功写 `admission.compensation` 审计；补偿失败写 FAILURE 审计并触发 `ADMISSION_COMPENSATION_FAILED`（CRITICAL）告警；下发失败触发 `ADMISSION_ENFORCE_FAILED`（HIGH）；恢复路径失败触发 `ADMISSION_RESTORE_FAILED`（HIGH）；认证失败触发 `ADMISSION_AUTH_FAILED`（HIGH）；DHCP 强制失败触发 `ADMISSION_DHCP_FAILED`（HIGH）。告警经统一告警服务记录（Source=ENFORCEMENT），不含 L3 明文与密钥。
- 控制面 BFF 与接口（权限复用 `enforcement:read` / `enforcement:execute`，沿用租户/区域范围校验，不新增跨域入口）：
  - `GET /api/v1/admission/status`（`enforcement:read`）返回当前区域准入状态与协议统计（不含地址与密钥）；
  - `POST /api/v1/admission/events`（`enforcement:execute`，`Idempotency-Key` 必填）上报 802.1X/MAB/Portal 事件；同 `eventId` 幂等返回首次结果；写 `admission.event.ingest` 审计（拒绝写 DENY）；
  - `GET /api/v1/admission/sessions/{deviceIdHash}`（`enforcement:read`）回读会话、VLAN、DHCP 租约与回读校验结果，写 `admission.session.view` 审计；
  - `POST /api/v1/admission/sessions/{deviceIdHash}:restore`（`enforcement:execute`，`Idempotency-Key` 必填）执行恢复路径并回读校验，写 `admission.session.restore` 审计。
  - 数据面内部端点：`GET /api/v1/admission/status`、`POST /api/v1/admission/events`、`GET /api/v1/admission/sessions/{deviceIdHash}`、`POST /api/v1/admission/sessions/{deviceIdHash}/restore`；请求头作用域与配置不一致、角色不足或事件字段非法时返回 403/422 并写 `admission.access`/DENY 审计；契约见 `contracts/openapi/admission.yaml`。
- 变更窗口与回滚方式：
  - 启用/禁用只通过环境变量与 Secret 变更（`ADMISSION_ENABLED`、`ADMISSION_RADIUS_SECRET[_FILE]`），变更窗口与审批按组织变更单执行，不在代码或仓库中保存账号/密钥/地址；
  - 单个会话回滚优先调用 `POST /api/v1/admission/sessions/{deviceIdHash}:restore`（幂等，回读校验授权 VLAN `100` 与 DHCP 未阻断）；已生效处置动作按编排器补偿/回滚记录恢复；
  - 需要整体回退准入联动时，将 `ADMISSION_ENABLED=false`（或移除 `ENFORCEMENT_ADAPTER=admission`）并滚动重启数据面，随后按恢复接口逐个恢复已隔离会话；禁用后准入端点返回 404，已存在动作/审计记录保留。
- 本地验证：
  ```bash
  cd data-plane
  go vet ./internal/admission/... && go test -race -count=1 -v ./internal/admission/...
  # 含 live 模式外部 CoA 目标 + 外部 DHCP 网关（HMAC 签名/回读/隔离/阻断/恢复）测试 TestAdmissionLiveModeUsesExternalCoAAndDHCPGateway
  cd ../control-plane
  mvn -B -Dtest='AdmissionControllerIntegrationTest,DataPlaneClientTest,ControllerOpenApiContractTest,PermissionCatalogTest' test
  cd ..
  python3 scripts/contract_check.py --strict
  # Compose 开发态冒烟（重建 data-plane 后；TENANT/REGION 使用当前演示上下文）
  DEVICE=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
  curl -sS -X POST "$CONTROL_URL/api/v1/admission/events" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: smoke-admission-event-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H 'X-User-Id: smoke-operator' \
    -d "{\"eventId\":\"smoke-evt-1\",\"method\":\"MAB\",\"deviceIdHash\":\"$DEVICE\",\"nasId\":\"nas-sim-sh\"}"
  curl -sS "$CONTROL_URL/api/v1/admission/sessions/$DEVICE" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' -H 'X-User-Id: smoke-viewer'
  curl -sS -X POST "$CONTROL_URL/api/v1/admission/sessions/$DEVICE:restore" \
    -H "Idempotency-Key: smoke-admission-restore-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H 'X-User-Id: smoke-operator'
  curl -sS "$CONTROL_URL/api/v1/admission/status" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' -H 'X-User-Id: smoke-viewer'
  # 重启持久化冒烟：docker restart tcgp-dev-data-plane-1 后回读会话仍 AUTHORIZED/VLAN 100，重放同 eventId 返回 replayed=true
  ```
  Go 测试覆盖：RADIUS RFC 5176 报文/认证器与 UDP ACK/NAK/超时/错误密钥；DHCPv4 获取、FORCERENEW、NAK 阻断与恢复；802.1X/MAB/Portal 事件与幂等；审批未通过/单人审批/生效窗口过期不执行；幂等重复处理；回读不一致触发补偿与编排告警；部分失败补偿成功与补偿失败 CRITICAL 告警；恢复失败与重试成功；作用域越域、角色与审计脱敏（无 MAC/IP/主机名/密钥泄露）；状态持久化重启恢复与 PG RLS 隔离（`TEST_POSTGRES_DSN` 时运行 `TestPostgresStateStorePersistsAndIsolates`，未设置自动跳过）。
- 边界：本开发态使用进程内协议替身与模拟会话状态（会话/幂等/DHCP 模拟状态按租户/区域持久化到 `admission_state`，重启可恢复；不含真实 NAC 设备状态），不替代现网 NAC/RADIUS/DHCP 设备联动、802.1X/Portal 认证源建设或真实准入 VLAN 现场验证；真实协议对接、高可用/容量、1 万终端与故障注入/72 小时演练纳入 M6 生产级验收。

### 4.10 机器身份 API Key（FR-GOV-03、M3 系统设计功能补齐）

- 认证链路：请求携带 `X-Api-Key` 时由 `TenantContextFilter` 优先按 SHA-256 哈希查找 `api_key`（迁移 `V7__api_key.sql`，Helm 同步），校验未吊销、未过期（默认 180 天强制轮换）与 mTLS 客户端证书属性；上下文租户/区域/角色仅取自密钥记录并忽略伪造身份头，跨租户或跨区域返回 403 并写 `auth.context` DENY 审计。
- 管理接口（`auth:api_key:manage`，仅 ADMIN）：`GET/POST /api/v1/auth/api-keys`、`POST /api/v1/auth/api-keys/{apiKeyId}:rotate`、`POST /api/v1/auth/api-keys/{apiKeyId}:revoke`；写请求需 `Idempotency-Key`，响应 `Cache-Control: no-store`，明文密钥只在创建/轮换响应返回一次，服务端/日志/审计只保留前缀与哈希。契约见 `contracts/openapi/auth.yaml`。
- 配置：`AUTH_API_KEY_ENABLED`（默认 `true`）、`AUTH_API_KEY_STORE`（默认 `postgres`；本地 demo/test 为 `memory`）、`AUTH_API_KEY_TTL`（默认且上限 `180d`）、`AUTH_API_KEY_REQUIRE_MTLS`（默认 `true`；仅本地 demo/test 关闭）。
- 本地冒烟：
  ```bash
  # 本地 demo 用测试身份创建（生产由 OIDC ADMIN 会话创建；写请求带 Idempotency-Key）
  curl -sS -X POST "$CONTROL_URL/api/v1/auth/api-keys" \
    -H "Content-Type: application/json" -H "Idempotency-Key: smoke-apikey-create-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' -H 'X-User-Id: smoke-admin' \
    -d '{"name":"smoke-bot","roles":["OPERATOR"]}'
  # 返回的 plaintextKey 仅本次可见，随后以 X-Api-Key 调用（本地 demo 不要求客户端证书）
  curl -sS "$CONTROL_URL/api/v1/audit" -H "X-Api-Key: $API_KEY"
  ```
- 边界：本机单元/集成测试覆盖哈希存储、明文仅一次返回、角色 scope、跨租户/区域 403、轮换后旧密钥 401、吊销幂等、过期与 mTLS fail-closed；目标环境 mTLS 终止/证书透传、180 天强制轮换运维流程与现场联调归 M6，不能以开发态可信头或 demo 关闭 mTLS 的配置直接上生产。

### 4.11 策略治理与动作覆盖（FR-POL-01/02、M3 系统设计功能补齐）

- 控制面模型：`policy`（名称/描述、优先级 1-1000、`actionType`=`INHERIT|ALLOW|BLOCK|QUARANTINE|RATE_LIMIT|PORT_ISOLATE|VLAN_MOVE`、`actionTarget`、可选 `requireApproval` 覆盖、`matchRuleIds`、`matchRiskLevels`、状态、版本）与 `policy_binding`（区域 + 设备组 + 生效窗口）；迁移 `V8__policy.sql`（已同步 Helm），配置 `POLICY_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- 接口与权限：`GET/POST /api/v1/policies`、`GET/PUT /api/v1/policies/{policyId}`、`POST /api/v1/policies/{policyId}/bindings`（读 `policy:read`，写 `policy:write` 仅 ADMIN；跨租户/跨区域 404/403 且写审计；绑定区域固定为当前区域，省略 `regionId` 取上下文区域；创建默认绑定当前区域 `*`）。写操作写 `policy.create`/`policy.update`/`policy.binding.add` 审计，仅返回当前区域绑定视图；契约见 `contracts/openapi/policies.yaml`。
- 期望状态与数据面生效：`GET /api/v1/rules:desired-state` 在同一响应 `policies` 数组下发当前区域 ACTIVE 策略（每个区域绑定展开为一项，含设备组/生效窗口/version/updatedAt）；数据面 `rulesync` 拉取后校验并原子热替换检测引擎策略（非法策略保留上一生效策略并记录日志，状态文件持久化支持中心不可达离线恢复）；检测引擎对 `FAIL` 结果按 设备组 + 生效窗口 + 规则/风险匹配策略，冲突裁决为**优先级数值小者优先 → 同优先级拒绝（非 ALLOW）优先于放行（ALLOW）→ 同优先级按最后修改时间新者优先 → policyId/deviceGroup 稳定排序**；`ALLOW` 输出 `action_type=ALLOW` 且不生成处置动作，`INHERIT` 继承规则动作但可覆盖审批要求，其余动作覆盖规则动作与审批要求。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/enforcement/... ./internal/rulesync/...
  cd control-plane && mvn -B -Dtest='PolicyControllerIntegrationTest,RuleReleaseControllerIntegrationTest,ControllerOpenApiContractTest' test
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/policies/PoliciesPage.test.tsx src/App.test.tsx && pnpm build
  ```
  前端 `/policies` 页面已接入策略列表/详情、创建/编辑、启停、设备组/生效窗口绑定与只读角色禁用；`pnpm test:e2e:states` 包含 `/policies` axe 扫描与审计员只读场景。
- 边界：本开发态策略覆盖动作/审批与数据面热替换；真实企业策略审批流、跨区域策略灰色发布与目标环境联调纳入 M6 生产级验收，不降低权限、审计与数据域约束。

### 4.12 急停开关（系统设计 §5.11/§6.2/§8.2/§11.4，M3 系统设计功能补齐）

- 控制面模型：`emergency_stop`（`tenant_id`、`scope`=`GLOBAL|REGION|DEVICE_GROUP`、`region_id`、`device_group`、`enabled`、`reason`、`approval_id`、`approved_by`、`actor`、版本/时间；GLOBAL 使用全零区域 UUID 哨兵，`uq_emergency_stop_scope` 保证同租户同作用域唯一），迁移 `V9__emergency_stop.sql`（已同步 Helm），配置 `EMERGENCY_STOP_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- 接口与权限：`GET/POST /api/v1/control/emergency-stop`（读与写需 `control:emergency_stop`：ADMIN 全作用域、OPERATOR 仅当前区域/设备组；GLOBAL 仅 ADMIN，跨区域 `regionId` 返回 403 且写 DENY 审计；解除不存在的开关返回 404）；启停必须提供 `reason`、`approvalId` 与 `secondApprover`，且第二复核人不得与操作人相同（§8.2 高风险操作双人复核）；变更写 `control.emergency_stop.engage`/`control.emergency_stop.release` 审计并递增版本；契约见 `contracts/openapi/control.yaml`。
- 数据面生效与闸门：数据面 `internal/emergency` 每 2 秒（`EMERGENCY_STOP_SYNC_INTERVAL`，默认 2s，满足 10 秒内生效）拉取控制面当前租户/区域开关（`EMERGENCY_STOP_SYNC_ENABLED`，控制面地址复用 `EMERGENCY_STOP_CONTROL_PLANE_URL`/规则同步/自治/`DEMO_CONTROL_PLANE_URL`），控制面不可达时保留最后一次已知状态（已急停不自动恢复）并暴露本地 `GET /api/v1/control/emergency-stop/status`；`enforcement.ResultProcessor` 在 `FAIL` 结果自动处置前按 `device_group` 匹配全局/区域/设备组急停，命中时保留检测结果与审计但不生成/执行处置动作；检测结果与 `compliance.result.v1` 事件可选携带 `device_group`（不含 L3 明文）。
- 应急模式（只读模式 / 单区域摘流，§11.4）：控制面新增 `emergency_mode` 表（迁移 `V13__emergency_mode.sql`，已同步 Helm；`mode`=`READ_ONLY|REGION_SHED`、`scope`=`GLOBAL|REGION`，GLOBAL 仅 READ_ONLY 并使用全零区域 UUID 哨兵，唯一键 `(tenant_id, mode, scope, region_id)`；配置 `EMERGENCY_MODE_STORE` 默认 `postgres`，demo/test 为 `memory`）。接口 `GET/POST /api/v1/control/read-only` 与 `GET/POST /api/v1/control/region-shed`（同需 `control:emergency_stop` 权限；GLOBAL 仅 ADMIN；单区域摘流仅 REGION；跨区域 403；解除不存在作用域 404；`reason`/`approvalId`/`secondApprover` 必填且第二复核人不得与操作人相同；写 `control.read_only.engage/release`、`control.region_shed.engage/release` 审计）。只读模式生效时控制面 `ReadOnlyModeFilter` 冻结 `/api/v1/**` 写接口（应急控制、认证、节点注册/心跳与健康检查豁免），返回 `503 READ_ONLY_MODE`（`Cache-Control: no-store`、`Retry-After: 30`）并写 `control.read_only.blocked` DENY 审计；`GET /api/v1/control/emergency-stop` 响应新增 `readOnly`/`regionShed` 标记供数据面同步。
- 数据面应急模式生效：`internal/emergency` 复用 2s 同步（失败保留最后已知状态），`Guard` 新增 `ReadOnly()`/`Shedding()` 并写入本地 `GET /api/v1/control/emergency-stop/status`；只读模式通过 `emergency.ReadOnlyMiddleware` 冻结数据面 HTTP 写接口（GET/HEAD/OPTIONS 查询与健康检查放行，返回 `503 READ_ONLY_MODE`）；单区域摘流在 `pipeline.Processor` 入口丢弃新采集事件、计入 `ingest.shed`（Prometheus `ingest_events_total{stage="shed"}`）且不进入标准化/输出/死信；控制面不可达时保持最后一次已知只读/摘流状态（fail-safe）。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/emergency/... ./internal/pipeline/... ./internal/ingest/... ./internal/metrics/... ./internal/detection/... ./internal/enforcement/... ./cmd/dataplane/...
  cd control-plane && mvn -B -Dtest='ControlControllerIntegrationTest,PostgresEmergencyModeStoreIntegrationTest,ControllerOpenApiContractTest,PermissionCatalogTest' test
  cd frontend && pnpm lint && pnpm typecheck && pnpm test -- src/features/operations/RuntimePage.test.tsx
  bash scripts/release/test-migrations.sh
  ```
  `/runtime` 页面「急停开关（停止自动处置）」面板支持状态查询、区域/设备组/全局启停与审批/复核输入（只读角色禁用），并展示只读模式/区域摘流生效标记与「启用只读/解除只读/启用摘流/解除摘流」操作；本地 Compose 启用 `EMERGENCY_STOP_SYNC_ENABLED=true` 与 2s 同步周期；只读模式/单区域摘流复用同一同步链路并通过控制面 API、页面与 `/api/v1/control/emergency-stop/status` 观测生效标记。
- 边界：本开发态实现急停/只读/摘流持久化、双人复核/审计与数据面生效闸门；目标环境跨区域广播时延、值班审批流系统对接、真实多副本摘流与人工应急演练纳入 M6 生产级验收。

### 4.13 节点治理：注册、心跳、健康、下线与升级（FR-GOV-04、M3 系统设计功能补齐）

- 控制面模型：`node`（`(tenant_id,node_id)` 主键、名称/角色/区域、`agent_version`、生命周期 `status`=`PENDING|ONLINE|DRAINING|DRAINED|UPGRADING|REVOKED`、节点密钥哈希、容量 JSONB、升级 `target_version` 与下线/升级请求人时间、最近心跳与版本号）与 `node_registration_token`（一次性注册令牌哈希、绑定租户/区域、过期与 `used_at/used_by_node_id`）；迁移 `V10__node.sql`（已同步 Helm），配置 `NODE_STORE`（默认 `postgres`，demo/test 为 `memory`）、`TCGP_NODE_REQUIRE_MTLS`（默认 true，demo/test 关闭）、`TCGP_NODE_BOOTSTRAP_TOKEN`（仅本地 demo）、`TCGP_NODE_HEARTBEAT_TIMEOUT`（默认 90s）。
- 管理接口（`GET /api/v1/nodes` 需 `node:read`；`POST /api/v1/nodes/registration-tokens`、`:drain`、`:resume`、`:upgrade`、`:revoke` 需 `node:write` 仅 ADMIN，写 `node.registration_token.create`/`node.drain`/`node.resume`/`node.upgrade`/`node.revoke` 审计）：签发一次性注册令牌（明文仅返回一次，`Cache-Control: no-store`）、优雅下线/恢复、设置升级目标、吊销节点并作废令牌；跨区域/跨租户查询隔离、节点不存在 404、已吊销节点操作 409。健康状态由最近心跳派生（`ONLINE`/`OFFLINE`/`UNKNOWN`/`REVOKED`），列表/详情不返回节点密钥哈希。
- 节点侧内部接口（跳过业务身份头，由 `X-Node-Token` 认证；默认要求 mTLS 客户端证书）：`POST /api/v1/nodes/register`（一次性注册令牌绑定租户/区域并原子消费；本地 demo 可用 bootstrap token + 租户/区域头；成功返回仅一次节点密钥并写 `node.register` 审计）、`POST /api/v1/nodes:heartbeat`（校验节点密钥与 nodeId，上报版本与容量，`PENDING→ONLINE`、`UPGRADING` 上报目标版本后收敛 `ONLINE` 并写 `node.upgrade.complete` 审计，`DRAINING` 保持下线状态）；每次心跳不逐条写审计以避免噪声。
- 数据面节点代理：`internal/noderegistry` 在 `NODE_REGISTRY_ENABLED=true` 时使用 `NODE_REGISTRATION_TOKEN`/`_FILE` 注册并把节点密钥以 0600 原子写入 `NODE_TOKEN_PATH`，按 `NODE_HEARTBEAT_INTERVAL`（默认 30s）上报版本/容量与接收生命周期状态/升级目标，令牌被拒时清理本地密钥并尝试重新注册；本地 `GET /api/v1/node/status` 暴露节点状态（含 `DRAINING`/`UPGRADING`/目标版本/最近错误）；Compose 开发态启用 `NODE_REGISTRY_ENABLED=true`（5s 心跳 + demo bootstrap 令牌），Helm 本地多区域 overlay 同步配置。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/noderegistry/... ./internal/config/...
  cd control-plane && mvn -B -Dtest='NodeControllerIntegrationTest,PermissionCatalogTest' test
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  ```
- 边界：本开发态实现节点注册/一次性令牌/节点密钥哈希、心跳与健康派生、容量/版本上报、drain/resume/upgrade/revoke 与审计，以及数据面节点代理状态同步；现网 mTLS 证书签发/轮换、节点一次性令牌自动下发编排、drain 后连接级排空（由 K8s 优雅终止配合）与目标环境集群联调纳入 M6 生产级验收，不宣称生产集群节点治理已验证。

### 4.14 告警两级升级与静默/维护窗口管理（FR-ALT-02/03、M3 系统设计功能补齐）

- 两级升级：数据面 `EscalationPolicy` 支持一级/二级阈值与升级对象别名（`Targets`/`SecondTargets`）；`EscalateOverdue` 先将超一级阈值仍未确认的 `NEW` 告警升级为 `ESCALATED`（`escalation_count=1`、`owner=<一级目标>`、写 `alert.escalated` 事件与通知/审计），再将 `ESCALATED` 且超过二级阈值的告警二次升级（`escalation_count=2`、`owner=<二级目标>`、事件 note 标注 `second-level escalation; target=...` 并再次入队通知/审计）。默认阈值 `HIGH 15m→30m`、`CRITICAL 5m→15m`，默认目标别名 `region-owner`/`center-duty`；环境变量 `ALERT_ESCALATE_HIGH_SECOND`/`ALERT_ESCALATE_CRITICAL_SECOND`、`ALERT_ESCALATION_TARGETS`（格式 `HIGH=区域别名,中心别名;CRITICAL=...`，非法/重复/缺项启动失败）。
- 动态维护窗口/静默：数据面新增 `V19__alert_maintenance_window.sql`（已同步 Helm，按租户/区域 RLS），`PostgresStore` 实现维护窗口列表/创建/删除；`Service.ProcessNotifications` 合并配置窗口与数据库动态窗口，窗口内延迟通知到 `endsAt` 并写 `alert.notification.deferred` 审计，结束后补发。内部端点 `GET/POST /api/v1/alert-maintenance-windows`、`DELETE /api/v1/alert-maintenance-windows/{windowId}`（POST/DELETE 需 ADMIN/OPERATOR + `X-User-Id`），创建/删除写区域审计 `alert.maintenance_window.create`/`.delete`，窗口跨度上限 30 天、来源/级别/类型过滤可选、ID 自动生成 `mw-<16hex>`。
- 控制面 BFF：`GET /api/v1/alert-maintenance-windows`（`alert:read`）与 `POST/DELETE`（`alert:write`，`Idempotency-Key`，写控制面审计 `alert.maintenance_window.create/delete`），契约 `contracts/openapi/alerts.yaml` 扩展；前端 `/alerts` 新增「告警静默/维护窗口」面板（列表、来源/级别过滤展示、新增/删除表单与只读禁用）。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/config/...
  TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresAlertTwoLevelEscalationWithTargets|TestPostgresAlertAutoEscalation' ./internal/alerting/...
  cd control-plane && mvn -B -Dtest='AlertMaintenanceWindowControllerIntegrationTest' test
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/alerts/AlertsPage.test.tsx && pnpm build
  ```
- 边界：本开发态完成两级升级对象别名与通知/审计链路、动态维护窗口持久化/API/BFF/页面；真实外部联系人/值班系统路由、真实短信/IM/SMTP 通道与目标环境静默演练归 M6 生产级验收，不写入真实联系人。

### 4.15 租户与区域治理：时区、数据留存、跨境策略与启停（FR-GOV-01、M3 系统设计功能补齐）

- 控制面模型：`tenant`（`tenant_id` 主键、名称、`status=ACTIVE|SUSPENDED`、创建/更新人与时间、修订号）与 `region`（`(tenant_id,region_id)` 主键、名称、IANA 时区、`data_retention_days` 1-3650（默认 365）、`cross_border_policy=ALLOW|DENY|REVIEW`（默认 `DENY`）、`status`、修订号；`tenant_id` 外键 `ON DELETE RESTRICT` 实现级联检查保护）；迁移 `V11__tenant_region.sql`（已同步 Helm），配置 `GOVERNANCE_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- 接口与权限：`GET /api/v1/tenants`（`tenant:read`，返回当前会话租户与同租户区域治理元数据；未初始化时返回合成默认视图 `version=0`，不返回设备/审计明细）、`POST /api/v1/tenants`（`tenant:write` 仅 ADMIN，初始化当前租户与当前区域，重复初始化 409，写 `tenant.create` 审计）、`GET /api/v1/regions/{regionId}`（`region:read`，跨区域 403 + `DATA_SCOPE_MISMATCH` DENY 审计）、`PATCH /api/v1/regions/{regionId}`（`region:write` 仅 ADMIN，部分更新名称/时区/留存天数/跨境策略/状态，校验 IANA 时区与取值范围，版本递增并写 `region.update` 前后快照审计）；首次更新未初始化区域时自动落库默认租户与区域元数据。契约 `contracts/openapi/governance.yaml`。
- 前端：新增 `/settings`「系统设置」页面（导航与懒加载路由），展示当前租户/区域治理配置与版本/更新人，ADMIN 可执行「初始化租户」与「编辑当前区域」表单（时区、留存天数、跨境策略、状态），只读角色禁用操作；`/access` 角色权限矩阵同步 `tenant:read/write`、`region:read/write`。
- 本地验证：
  ```bash
  cd control-plane && mvn -B -Dtest='GovernanceControllerIntegrationTest,PermissionCatalogTest' test
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/settings/SettingsPage.test.tsx && pnpm test
  ```
- 边界：本开发态完成租户/区域治理元数据持久化、权限/隔离/审计、契约与门户设置页；租户/区域删除级联检查的业务数据联动、跨租户平台级租户生命周期编排与目标环境配置中心/策略联动纳入 M6 生产级验收。

### 4.16 数据源与采集任务管理（FR-ING-04/06/07、M3 系统设计功能补齐）

- 数据面模型与持久化：新增 `V20__datasource_task.sql`（已同步 Helm，按租户/区域 RLS）：`datasource`（协议/模式/端点/sourceId/限流 `rate_per_second`/`burst`/`max_in_flight`/协议配置 JSONB/启停/版本）、`collection_task`（Cron 5 字段、IANA 时区、批量参数 JSONB、下次调度/最近执行状态、外键关联数据源）、`collection_task_run`（触发方式 `MANUAL|SCHEDULED|RETRY`、状态 `SUCCEEDED|FAILED`、attempt 1-3、`retry_of`、耗时、入库记录数、安全错误码/摘要）；配置 `DATASOURCE_ENABLED`（默认 false，本地 Compose/本地 Helm overlay 启用）、`DATASOURCE_SCHEDULER_INTERVAL`（默认 30s）、`DATASOURCE_HTTP_TIMEOUT`（默认 10s）。
- 数据源 API（数据面内部端点 + 控制面 BFF，读需 `datasource:read`/`task:read`，写需 `datasource:write`/`task:write`，OPERATOR/ADMIN 可写，VIEWER/AUDITOR 只读）：`GET/POST /api/v1/datasources`（分页/协议/模式/启停/名称过滤；配置禁止包含 password/secret/token/credential/api_key/private_key 等字段，端点不允许内嵌凭据）、`GET/PATCH /api/v1/datasources/{datasourceId}`、`POST /api/v1/datasources/{datasourceId}/test`（PULL/HYBRID 执行受控 HTTP 连通性测试并返回状态码/时延，PUSH 返回配置校验通过）。
- 采集任务 API：`GET/POST /api/v1/datasources/{datasourceId}/tasks`（PUSH 模式数据源拒绝创建定时拉取任务；Cron 5 字段解析支持 `*`、`*/n`、`a-b`、列表与 0-7 周字段，校验 IANA 时区与批量参数）、`GET/PATCH /api/v1/tasks/{taskId}`（启停/Cron/时区/批量参数，重新计算 `nextRunAt`）、`POST /api/v1/tasks/{taskId}:run`（立即执行并记录 `MANUAL` 执行记录，PULL/HYBRID 使用受控 HTTP 拉取并把批量参数作为查询参数，解析 JSON 数组/`events`/`items`/`records`/`data` 或行数统计，非 2xx/网络错误记录 `FAILED` 安全错误摘要）、`GET /api/v1/tasks/{taskId}/runs`（分页/状态过滤）、`POST /api/v1/tasks/{taskId}/runs/{runId}:retry`（仅 `FAILED` 记录可重试，attempt 递增至 1-3，`retryOf` 保持重试链，超限返回 409）。
- 调度与审计：数据面 `RunScheduler` 周期扫描到期启用任务，先通过 `ClaimTaskSchedule` 条件更新原子抢占并推进 `nextRunAt`，再创建 `SCHEDULED` 执行记录；控制面写 `datasource.create/update/test`、`task.create/update/run/run.retry` 审计（前后摘要不含协议配置值/凭据），数据面写对应区域审计链（结果 `SUCCESS|FAILURE`）；数据面写接口校验 `X-User-Id` 与 ADMIN/OPERATOR 角色，读取校验租户/区域 UUID 上下文。
- 契约与前端：新增 `contracts/openapi/ingest.yaml`（20 份 OpenAPI 类型生成），`/access` 权限矩阵同步 `datasource/task` 权限；前端新增 `/datasources`「数据源与采集任务」页面（数据源列表/新建/测试连通性/启停，采集任务列表/新建 Cron/批量参数/立即执行/启停，执行记录列表与失败重试，只读角色禁用写操作）。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/datasource/... ./internal/config/...
  TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresDatasourceTaskStorePersistsAndIsolates ./internal/datasource/...
  cd control-plane && mvn -B -Dtest='IngestControllerIntegrationTest,PermissionCatalogTest' test
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/datasources/DatasourcesPage.test.tsx && pnpm build
  ```
  本地 PostgreSQL 16 集成测试验证 V20 持久化、同步/重试/抢占、跨租户不可见与无会话变量 RLS 隐藏；本地 Compose 冒烟验证经 BFF 创建数据源→连通性测试→创建任务→立即执行解析 1 条→执行记录→失败任务重试 attempt 2→VIEWER 403→审计可查→前端 `/datasources` 200。
- 边界：本开发态完成数据源/采集任务/执行记录的配置、Cron 调度、立即执行（PULL/HYBRID 受控 HTTP 拉取）、失败重试、权限/审计、契约与门户页面；G2-03 整改后 `HTTPRunner` 将拉取记录按 `StableEventID` 构造 `RawEvent` 并送入标准化/检测管线（支持 JSON 数组/包装对象/NDJSON，执行摘要记录入库条数并保留原失败重试语义）。外部数据源真实地址/凭据 Secret、真实协议适配器现场联调与目标环境长稳验证纳入 M6 生产级验收（不写入真实凭据）。

### 4.17 配置版本管理（FR-GOV-05、M3 系统设计功能补齐）

- 控制面模型与持久化：新增 `V12__config_version.sql`（已同步 Helm）：`config_version`（`id` 主键、`tenant_id`/`region_id`、`type`、`scope`、`version`、`checksum`、`content_ref`、`content` JSONB、`rollout_mode=FULL|INCREMENTAL|CANARY|SCHEDULED`、`canary_percent`（仅 CANARY 必填 1-100）、`effective_from/effective_until`（SCHEDULED 必须提供开始时间且结束晚于开始）、`status=DRAFT|PUBLISHED|ARCHIVED`、创建/发布人与时间；唯一约束 `(tenant_id,type,scope,version)` 保证版本号在类型+范围内单调递增）；配置 `CONFIG_VERSION_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- API 与权限（读需 `config:read`，创建/发布需 `config:write` 仅 ADMIN，VIEWER/OPERATOR/AUDITOR 只读）：`GET /api/v1/configs`（分页与 `type/scope/status` 过滤，类型归一为大写、同类型+范围按版本倒序）、`POST /api/v1/configs`（创建 DRAFT 草稿：类型标识、scope 缺省 `region:<当前区域>`、content 必须为 JSON 对象且 ≤64 KiB、拒绝递归内嵌 password/secret/token/credential/api_key/private_key 等凭据字段、规范化 SHA-256 checksum 与 `config://<configId>/v<version>` content_ref）、`POST /api/v1/configs/{configId}:publish`（仅 DRAFT 可发布，非 DRAFT 返回 409、不存在/跨租户/跨区域返回 404，记录 publishedBy/publishedAt）。写 `config.create` 与 `config.publish` 审计（含前后完整摘要，不记录配置正文值）。
- 下发与对账：`GET /api/v1/rules:desired-state` 新增 `configs` 字段，返回当前区域每个类型+范围最新 `PUBLISHED` 配置版本；数据面 `internal/rulesync` 拉取期望配置，校验规范化 checksum 与生效窗口（未到生效时间或检查失败保留原已生效版本，窗口过期或中心移除则清除），持久化到状态文件（离线重启保留），并把 `configs` 版本/校验和写入区域 `actual.json` 快照供对账。
- 契约与前端：新增 `contracts/openapi/configs.yaml`（21 份 OpenAPI 类型生成），`/access` 权限矩阵同步 `config:read/config:write`；前端新增 `/configs`「配置版本管理」页面（类型/状态过滤、版本/校验和/内容引用/下发模式/发布轨迹列表、新建草稿、DRAFT 发布，只读角色禁用写操作）。
- 本地验证：
  ```bash
  cd control-plane && mvn -B -Dtest='ConfigVersionControllerIntegrationTest,PostgresConfigVersionStoreIntegrationTest,PermissionCatalogTest' test
  cd data-plane && go test -race -count=1 ./internal/rulesync/...
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/configs/ConfigsPage.test.tsx && pnpm build
  ```
  Testcontainers PostgreSQL 16 集成测试验证 V12 迁移、版本单调递增、发布轨迹重载、重复发布冲突与跨租户/区域隔离；本地 Compose 冒烟验证经 BFF 创建草稿→发布→`rules:desired-state` 返回已发布配置→VIEWER 创建 403（`config:write`）→凭据字段 422→`config.create/config.publish` 审计可查→前端 `/configs` 200。
- 边界：本开发态完成配置版本化、发布轨迹、期望状态下发与数据面配置拉取/actual 快照对账；配置项的业务消费方（将配置内容热应用于具体数据面子系统）、归档状态流转与灰度为数据面节点的真实分桶下发、外部配置源/Secret 引用解析与目标环境配置中心联调纳入 M6 生产级验收；配置正文按设计不保存明文凭据。

### 4.18 检测规则执行成本排序与超时保护（FR-DET-05、M3 系统设计功能补齐）

- 执行顺序：规则编译期依据条件树估算相对执行成本（字段比较/存在性 1、范围比较与 `in` 2、`cidr` 与 `in_list` 3、`matches` 4、`time_window` 5，`all/any` 求和、`not` 加 1），优先级由风险等级派生（LOW 1 / MEDIUM 2 / HIGH 3 / CRITICAL 4）；检测引擎在初始化与 `ReplaceRules` 热替换时按**成本升序 + 优先级降序 + 规则 ID 升序**排序评估；策略仍按既有优先级（数值小者优先）覆盖动作。
- 超时与预算：`EngineOptions.RuleTimeout` 默认 200ms（环境变量 `DETECTION_RULE_TIMEOUT`，整体预算沿用 `DETECTION_BUDGET` 默认 2s）；单规则在独立工作协程中评估并受截止时间与 `rule_timeout` 标记约束，条件树递归在各节点检查截止时间，外部 `History` 等依赖阻塞时由计时器返回 `UNKNOWN` + 证据 `rule_timeout` 且不阻塞后续规则（TC-DET-02）；超时或整体预算耗尽（`evaluation_budget_exceeded`）均保留结果并标记未知，不静默丢失规则。
- 成本观测：检测结果新增 `cost_ms`（单规则评估耗时毫秒，含超时/阻塞等待时长），随 `compliance.result.v1` 事件输出；数据面 V21 `ALTER TABLE compliance_result ADD COLUMN cost_ms`（已同步 Helm）持久化，门户检测结果列表展示规则耗时；契约事件 Schema 与 `compliance-results.yaml` 同步可选 `cost_ms`/`costMs`。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/config/... ./internal/query/...`（`TestExecutionOrderCostAscendingPriorityDescending`、`TestRuleTimeoutDoesNotBlockOverallEvaluation`、`TestOverallBudgetExceededMarksRulesUnknown`）；`bash scripts/release/test-migrations.sh` 验证 V21；`python3 scripts/contract_check.py --strict`。
- 边界：成本估计为编译期相对权重（非真实毫秒标定），真实规则耗时分布与 P95/P99 目标环境基线、规则数量增长下的调度与并发压测纳入 M6 生产级验收；规则 DSL 未新增优先级字段，优先级按风险等级派生。

### 4.19 设备人工合并与拆分（FR-IDN-01、M3 系统设计功能补齐）

- 数据模型：数据面 V22 `device` 新增 `merged_into`/`merged_at`，新建 `device_merge_history`（`merge_id`、租户/区域、目标/来源设备 ID、`target_hash`/`source_hash`、`status=MERGED|SPLIT`、理由、来源快照（仅密文/HMAC）、继承字段、移动历史/结果 ID 清单与计数、创建/拆分人及时间），按租户/区域启用 FORCE RLS，并以部分唯一索引约束同一来源同时只有一条生效 `MERGED` 记录；对外设备身份统一为 64 位十六进制 `deviceIdHash`（由 `COALESCE(mac_hmac, hostname_hmac, ip_hmac)` 或 previous 列解析）。
- 人工合并：`POST /api/v1/devices/{deviceIdHash}/merge`（`device:write`，请求含 `sourceDeviceIdHash`、可选 `reason` ≤512，来源不得等于目标）。数据面在单事务内校验租户/区域并锁定目标/来源设备：来源行软删除（`deleted_at`、`merged_into`、`merged_at`），目标按 `COALESCE(target.col, source.col)` 继承来源缺失的身份/元数据字段并合并首末次时间（`first_seen=LEAST`、`last_seen=GREATEST`），将来源 `device_identity_history` 与 `compliance_result.device_id` 迁移到目标（冲突身份历史先删除），同时写入可逆快照 `device_merge_history`；控制面写 `device.merge` 审计（含 `mergeId`、来源/目标摘要、移动计数与理由）。
- 人工拆分：`POST /api/v1/devices/{deviceIdHash}/split`（`device:write`，按 `mergeId` 或 `sourceDeviceIdHash` 定位生效合并记录，可选 `reason`）。事务内先按快照回退目标继承字段（仅当目标当前值仍等于来源快照值时才清空，避免覆盖后续新观测），再按快照恢复来源设备行（清除 `deleted_at/merged_into/merged_at`）并回迁历史与检测结果，合并记录置 `SPLIT` 并记录 `split_by/split_reason/split_at`；控制面写 `device.split` 审计。
- 查询与别名：`GET /api/v1/devices/{deviceIdHash}/merges`（`device:read`）返回合并/拆分记录；检测结果按设备摘要过滤时通过 `device_merge_history` 的 `target_hash`/`source_hash` 扩展生效合并别名；事件入库 `pipeline.PostgresEventSink` 若经合并别名命中现有设备，仅刷新观测字段与 `last_seen`，不改写目标身份列，避免别名污染身份。
- 门户与契约：`contracts/openapi/devices.yaml` 新增 `/merges`、`/merge`、`/split` 与 `DeviceIdentityMergeRequest`/`DeviceMergeOperation`/`DeviceMergeHistoryPage`；门户 `/devices` 新增「身份治理」列与合并/拆分弹窗（来源摘要、合并原因、已合并来源列表、拆分原因与拆分按钮，只读角色禁用，成功后顶部提示已写入 `device.merge`/`device.split` 审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/query/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestDeviceMergeAndSplitPostgresLifecycle -v ./internal/query/...`（验证 V22 合并/拆分/历史回迁/别名查询/RLS 隔离）；`cd control-plane && mvn -B -Dtest='DeviceIdentityControllerIntegrationTest,DeviceSensitiveControllerTest' test`；`python3 scripts/contract_check.py --strict`；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`；`bash scripts/release/test-migrations.sh` 验证 V22。
- 边界：不提供自动身份归并策略调参界面与批量跨区域合并；合并快照仅保留受控字段与密文/HMAC 摘要，不保存 L3 明文；历史合并审计与长期对账口径、真实多区域身份分布演练纳入 M6 生产级验收。

### 4.20 设备配置快照、差异比对与一键恢复（FR-ENF-07、M3 系统设计功能补齐）

- 数据模型：数据面 V23 新建 `device_config_snapshot`（`snapshot_id`、租户/区域、`device_id_hash`、标签/原因、`source=MANUAL|PRE_COMMAND|PRE_RESTORE`、`command_id`、规范化 ACL `entries`、`entry_count`、SHA-256 `checksum`、抓取人/时间），按租户/区域启用 FORCE RLS，已同步 Helm 与迁移测试（12/23）。
- 快照抓取与差异：数据面 `internal/enforcement` 新增 `ConfigSnapshotService` 与内存/PostgreSQL 存储；`POST /api/v1/devices/{deviceIdHash}/config-snapshots` 经执行适配器 `Readback` 读取设备受限 ACL 状态，排序规范化后计算校验和并保存，写区域审计 `device.config_snapshot.create`；`GET /api/v1/devices/{deviceIdHash}/config-snapshots` 返回倒序快照列表；`GET .../config-snapshots/{snapshotId}/diff?against=current|<snapshotId>` 输出 `added`/`removed`/`identical` 与双端校验和。
- 下发前快照与一键恢复：执行编排层在首次 `Readback` 后通过可选 `WithConfigSnapshotRecorder` 保存 `PRE_COMMAND` 快照（同一 `command_id` 使用确定性快照 ID 幂等），快照保存失败时暂停命令而不跳过快照；`POST .../config-snapshots/{snapshotId}/restore` 先自动保存 `PRE_RESTORE` 当前状态快照，再调用适配器 `Rollback` 应用目标快照，并通过回读 `Compare` 校验，写入区域审计 `device.config_snapshot.restore`（含 `verified`、`pre_restore_snapshot_id`）；回读不一致返回 409 `CONFLICT_409`，恢复前快照可用于再次恢复。
- 权限、门户与契约：控制面 `DeviceConfigSnapshotController` 提供 4 个 BFF 接口，读取需 `enforcement:read`、抓取/恢复需 `enforcement:execute`（VIEWER/AUDITOR 只读），写请求幂等并记录控制面 `device.config_snapshot.create/restore` 审计；`contracts/openapi/devices.yaml` 同步路径与 `ACLConfigEntry`/`DeviceConfigSnapshot`/`DeviceConfigSnapshotList`/`DeviceConfigSnapshotDiff`/`DeviceConfigSnapshotRestoreResult` 模型；门户 `/devices` 新增「配置快照」列与弹窗（抓取、列表、比对当前、一键恢复，只读角色可查看不可执行，成功提示审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/enforcement/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresConfigSnapshotStoreAndAudit -v ./internal/enforcement/...`（V23 持久化、跨租户隔离、审计链与无上下文 RLS 返回 0 行）；`cd control-plane && mvn -B -Dtest='DeviceConfigSnapshotControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：快照内容为受限 ACL 状态（action/value）而非完整设备 running-config，真实厂商 SSH/NETCONF 配置抓取、对象存储长期归档、权限审批与目标环境现场恢复演练纳入 M6 生产级验收。

### 4.21 被动指纹分类与指纹库运营（FR-IDN-03/FR-IDN-05、M3 系统设计功能补齐）

- 数据模型：数据面 V24 新建 `fingerprint_rule`（信号类型 `UA|JA3|DHCP_OPTION55|SNMP_DESC`、匹配方式 `EXACT|PREFIX|CONTAINS`、模式、设备类型/厂商/型号/OS、置信度、优先级、启停、版本、创建/更新人时间；同租户/区域同信号同匹配方式模式唯一）与 `fingerprint_review`（设备/摘要、触发事件、命中规则、观察类型与置信度、信号类型与截断取值、`OPEN|CONFIRMED|CORRECTED|DISMISSED`、复核人/类型/备注/时间；同设备/信号/观察类型仅保留一条 `OPEN`），两表均启用 FORCE RLS 并同步 Helm/迁移测试（12/24）。
- 被动指纹提取与分类：数据面 `internal/fingerprint` 提供 `SignalExtractor` SPI（`Supports`/`Extract`，内置 UA、TLS JA3、DHCP Option 55（数字列表规范化排序）与 SNMP 描述提取器，支持 `WithExtractor` 扩展）；`Classify` 按规则命中后以“置信度 > 优先级 > 匹配精确度（EXACT>PREFIX>CONTAINS）> 指纹 ID”选择结果，输出设备类型、厂商/型号/OS、校验摘要与置信度；置信度低于 0.6 标记 `reviewRequired`。
- 管线与复核闭环：事件入库 `pipeline.PostgresEventSink` 经 `WithFingerprintClassifier` 在持久化设备前执行分类，以分类结果覆盖 `device.device_type` 与 `confidence`；低置信度命中在同一事务内写入 `fingerprint_review`（同设备/信号/类型幂等）；人工处理 `CORRECTED` 时同步将设备类型修正为 `reviewedType` 且置信度置 1.0，`CONFIRMED`/`CORRECTED`/`DISMISSED` 均写区域审计 `fingerprint.review.resolve` 与控制面审计。
- 接口与契约：数据面新增 `GET/POST /api/v1/fingerprints`（列表与 Upsert）、`GET /api/v1/fingerprints/accuracy`、`GET /api/v1/fingerprint-reviews?status=`、`POST /api/v1/fingerprint-reviews/{reviewId}/resolve`；控制面 `FingerprintController` BFF（`device:read` 读取、`device:write` 写入、幂等与 422 校验、写 `fingerprint.upsert`/`fingerprint.review.resolve` 审计）；新增 `contracts/openapi/fingerprints.yaml`（OpenAPI 总数 22）。准确率口径：`accuracy = confirmed / (confirmed + corrected)`，无复核样本返回 0，并按观察设备类型分组展示确认/纠正/忽略/待复核计数。
- 门户：`/devices` 页头新增「指纹库」按钮，弹窗展示规则数/启用数/复核状态计数/复核准确率与按类型明细、规则列表与新增/编辑表单（信号类型/匹配方式/模式/设备类型/厂商/置信度/优先级）、复核记录与状态筛选（确认/纠正/忽略；纠正需填写设备类型），只读角色可查看但不可写入。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/fingerprint/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresFingerprintStoreLifecycleAndRLS|TestPostgresEventSinkAppliesFingerprintClassificationAndReview' -v ./internal/fingerprint/... ./internal/pipeline/...`（V24 持久化、FORCE RLS 0 行、跨租户隔离、审计链、设备类型修正、低置信度事务内复核与幂等）；`cd control-plane && mvn -B -Dtest='FingerprintControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：当前分类器为规则库（不含训练模型/在线学习），UA/JA3/DHCP/SNMP 信号来自标准化事件字段，真实现网采集器联调、大规模指纹运营与准确率生产验收纳入 M6 生产级验收。

### 4.22 终端在线状态机、IP/MAC 绑定历史与 IP 池（FR-IDN-04、M3 系统设计功能补齐）

- 数据模型：数据面 V25 扩展 `device.status` 约束（新增 `STALE`、`ARCHIVED`），新建 `ip_pool`（`pool_id`、租户/区域、名称、IPv4 CIDR、VLAN、描述、创建/更新人与时间；同租户/区域 CIDR 与名称唯一，FORCE RLS），已同步 Helm 与迁移测试（12/25）。
- 在线状态机：数据面 `internal/lifecycle` 实现 `UNKNOWN → ACTIVE(ONLINE) → STALE(>5min) → INACTIVE(OFFLINE, >24h) → ARCHIVED(>90d)` 状态机阈值与评估函数，`QUARANTINED`/`BLOCKED` 在 90 天内保持原状态、超过 90 天未上报归档 `ARCHIVED`；`Sweeper` 按租户/区域 RLS 作用域批量更新并返回迁移计数，数据面进程按 `DEVICE_LIFECYCLE_ENABLED`（默认 true）与 `DEVICE_LIFECYCLE_INTERVAL`（默认 1m，本地 Compose 为 5s）周期扫描。设备查询 API 映射 `ACTIVE↔ONLINE`、`INACTIVE↔OFFLINE`，并新增外部状态 `STALE`、`ARCHIVED`。
- 绑定历史：事件入库 `pipeline.PostgresEventSink` 在事件事务内将每次观测到的 MAC、IP、主机名写入 `device_identity_history`（L3 密文 + HMAC + 上一版 HMAC、source、weight、observed_at，唯一索引幂等），不改变设备当前摘要语义；`GET /api/v1/devices/{deviceIdHash}/identities` 按观测时间倒序返回绑定历史，仅输出 L3 掩码值（`l3.MaskMAC/MaskIP/MaskHostname`）与来源/权重/时间，跨租户/区域不可见。
- IP 池：数据面 `internal/ippool` 校验名称（≤128）、IPv4 CIDR（`/8`–`/32`，规范化网络地址）、VLAN（1–4094）与描述（≤256），同租户/区域名称或 CIDR 冲突返回 409；`totalAddresses` 对 `/31`、`/32` 按主机数计，其余扣除网络与广播地址；利用率按设备当前解密 IP 在池内去重统计并四舍五入 4 位小数；`GET/POST /api/v1/ip-pools` 写区域审计 `ip_pool.create`。
- 控制面、契约与门户：控制面 `DeviceController` 增加 `GET /api/v1/devices/{deviceIdHash}/identities`（`device:read`），新增 `IPPoolController` 提供 `GET/POST /api/v1/ip-pools`（读取 `device:read`、创建 `device:write`、幂等并写 `ip_pool.create` 审计，422/409 透传）；`contracts/openapi/devices.yaml` 增加 `STALE/ARCHIVED` 状态与绑定历史、IP 池路径及模型（OpenAPI 总数保持 22）。门户 `/devices` 状态筛选与标签新增「失联」「已归档」，身份治理列新增「绑定历史」弹窗（仅掩码值），页头新增「IP 池」弹窗（列表展示 CIDR/VLAN/可用/已用/利用率，运营与管理角色可创建，只读角色可查看不可创建，成功提示已写入 `ip_pool.create` 审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/lifecycle/... ./internal/ippool/... ./internal/query/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresSweeperTransitionsAndScopeIsolation|TestPostgresIPPoolStoreUsageAndRLS|TestPostgresDeviceIdentityHistoryAndLifecycleStatuses|TestPostgresEventSinkRecordsIdentityBindingHistory' -v ./internal/lifecycle/... ./internal/ippool/... ./internal/query/... ./internal/pipeline/...`；`cd control-plane && mvn -B -Dtest='DeviceIdentityControllerIntegrationTest,IPPoolControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`（12/25）；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：状态机为周期扫描而非实时流式超时事件，当前扫描范围限定配置租户/区域；绑定历史仅保存埋点事件观测且受限 200 条返回；IP 池利用率基于区域内设备当前 IP 解密统计（单次最多 50000 行），不进行跨区域汇总；真实大规模终端存活探测、ICMP/ARP 主动探测、多区域 IP 池容量与生产级故障/性能演练纳入 M6 生产级验收。

### 4.23 身份字段来源可信度融合与跨设备冲突待确认队列（FR-IDN-02、M3 系统设计功能补齐）

- 评分规则：数据面 `internal/identity/fusion.go` 按系统设计 §5.3 解析来源可信度权重（控制器 1.0 / DHCP 0.95 / SNMP 0.85 / RADIUS 0.8 / DNS 0.7 / NetFlow 0.6，未识别时回退标准化事件来源可信度、默认 0.8），按 `基础分 = source_weight × quality`、`生效分 = 基础分 × 2^(-Δt/24h)` 计算时间衰减；同分时较新观测胜，观测时间相同且基础分高者胜，否则保留当前绑定。
- 数据模型与融合：数据面 V26 为 `device` 增加 `mac_score/ip_score/hostname_score`（融合基础分）与 `mac_observed_at/ip_observed_at/hostname_observed_at`，新建 `device_identity_conflict`（租户/区域 FORCE RLS、OPEN 冲突唯一索引、仅密文与 HMAC）；事件入库 `pipeline.PostgresEventSink` 更新既有设备时在事务内 `FOR UPDATE` 读取当前各字段生效分并按权重与衰减裁决是否替换，未胜出的观测仍写入 `device_identity_history`（`weight` 记录解析后的来源可信度），绑定历史继续只存密文/HMAC。
- 冲突待确认队列：同一事件观测值（MAC/IP/主机名）命中同租户/区域其他未删除设备当前或上一代 HMAC 时，在同一事务写入 `device_identity_conflict`（幂等去重，最多记录 20 台冲突设备）；数据面 `internal/identityconflict` 提供 `GET /api/v1/identity-conflicts?status=OPEN|CONFIRMED|DISMISSED`（仅返回 L3 掩码值与来源/权重/观测时间）与 `POST /api/v1/identity-conflicts/{conflictId}/resolve`（`CONFIRMED` 或 `DISMISSED` + 备注 ≤512，仅 `OPEN` 可处理，重复处理 409，写区域审计 `identity.conflict.resolve`）。
- 控制面、契约与门户：控制面新增 `IdentityConflictController` BFF（查询 `device:read`、处理 `device:write`，UUID/状态/决策/备注校验，写 `identity.conflict.resolve` 审计，404/409/422 透传）；`contracts/openapi/devices.yaml` 同步两个路径与 `IdentityConflict`/`IdentityConflictList`/`IdentityConflictResolveRequest` 模型（OpenAPI 总数保持 22）；门户 `/devices` 页头新增「身份冲突」弹窗（状态筛选、字段/掩码/来源/权重/时间/新归属与冲突设备摘要、处理备注、确认新归属/忽略按钮，处理结果展示确认人与备注；只读角色可查看不可处理，成功提示已写入 `identity.conflict.resolve` 审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/identity/... ./internal/identityconflict/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresEventSinkFusesIdentityAndRecordsConflict|TestPostgresIdentityConflictStoreListResolveAndRLS' -v ./internal/pipeline/... ./internal/identityconflict/...`；`cd control-plane && mvn -B -Dtest='IdentityConflictControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`（12/28）；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：冲突队列为人工确认/忽略操作队列，不自动合并或拆分设备（需人工使用既有 `/merge`/`/split` 接口）；`CONFIRMED`/`DISMISSED` 仅记录处理结论与审计，不自动改写另一方设备字段；评分来源识别基于事件 source/source_id/source_type 标识匹配，真实控制器/DHCP/RADIUS/NetFlow 适配器接入与生产级数据质量调参纳入 M6 生产级验收。

### 4.24 限速动作与设备维度执行熔断（FR-ENF-01/FR-ENF-03、M3 系统设计功能补齐）

- 统一动作模型：`action.command.v1`、`enforcement.proto` 与 `contracts/openapi/actions.yaml` 的 `ActionType` 枚举补充 `RATE_LIMIT`，数据面 V27 扩展 `action.action_type` 数据库约束，`enforcement.ActionRateLimit` 与模拟适配器支持限速动作（目标为限速值，缺省 `10mbit`；设备状态项 `RATE_LIMIT <value>`），回读比对、快照回滚与幂等去重沿用统一链路；`ResultProcessor` 可消费 `RATE_LIMIT` 合规结果并生成命令，默认不强制审批（仅规则 `requireApproval` 或 HIGH/CRITICAL 风险触发审批）；`ALLOW` 仍为策略语义（跳过设备动作生成），不产生设备指令。前端动作类型标签同步为「限速」。
- 设备维度熔断：数据面 `internal/enforcement/circuit_breaker.go` 按 `device_id_hash` 维护 `CLOSED → OPEN → HALF_OPEN` 状态机，默认连续 5 次执行失败打开 30 秒，半开仅放行 1 次探测，探测成功关闭并清零失败计数、探测失败立即重新打开；仅统计设备执行/回读失败，`UNSUPPORTED`、`INVALID`、熔断拒绝本身与成功复位不计入失败。编排层在下发前调用 `Allow`，熔断期间不再调用设备，命令结果记录 `FAILED/CIRCUIT_OPEN` 并作为可重试错误进入既有退避、重试上限与死信告警链路；进程暂停/取消时释放半开探测名额，避免设备长期停留在半开。
- 配置与契约：`ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD`（默认 5）与 `ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT`（默认 30s）可覆盖熔断阈值与打开时长，本地 Compose 显式配置，非正值回落默认；OpenAPI/Proto/事件契约与端口枚举顺序保持一致，前端 API 类型重新生成。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/enforcement/... ./internal/config/...`（覆盖连续 5 次打开、打开期间快速拒绝与 `RetryAfter`、30 秒后半开单探测与并发拒绝、探测成功关闭、探测失败重开、按设备隔离、编排层跳过设备调用与半开恢复、`RATE_LIMIT` 执行/回读/回滚）；`python3 scripts/contract_check.py --strict`；`cd frontend && pnpm gen:api && pnpm typecheck && pnpm test`。
- 边界：本阶段仅验证模拟器与本地契约/编排测试；真实厂商限速命令模板、现网设备熔断与高并发同设备串行化演练纳入 M6 生产级验收，不以本地结果外推生产验收。

### 4.25 同设备串行执行锁（FR-ENF-03/FR-ENF-04、§5.7）

- 分布式设备锁：持久路径复用 `action.lease_owner`/`action.lease_until` 作为设备维度租约（租约时长由 `ENFORCEMENT_COMMAND_LEASE` 控制，默认 `30s`）；PostgreSQL `Claim`、`ClaimPending` 与生效窗口到期的 `ClaimExpiredEffective` 在领取事务内先按 `tenant_id + region_id + device_id_hash` 计算 `pg_advisory_xact_lock` 串行化同设备领取，并以 `NOT EXISTS` 检查同设备其他命令是否存在有效租约（`lease_owner IS NOT NULL AND lease_until > now()`）。领取事务提交后咨询锁自动释放，执行期间由命令租约持续占位：运行/校验/重试/补偿保留租约，暂停与终态清理租约；租约过期后其他副本可接管，避免进程崩溃导致设备长期锁死。
- 串行与并行语义：同设备仅一条命令可进入设备执行，其余命令保持 `PENDING/CREATED` 等待下一轮领取；`ProcessInScope` 在设备被其他命令占用时返回 `ErrClaimLost`，`ClaimPending` 跳过忙碌设备并继续恢复其他设备命令；不同设备咨询锁键不同，可被不同副本并行领取执行。内存 Store 路径（本地/测试）按设备摘要信号量串行化并在锁前重新读取命令，等待锁遵守调用方 context 超时，避免重复执行同一条命令。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/enforcement/...`（内存路径同设备串行、跨设备并行、等待锁遵守 context 超时）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户且 `NOBYPASSRLS`，FORCE RLS）执行 `TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/enforcement/...`（`Claim`/`ClaimPending` 同设备并发领取拒绝与跨设备放行、租约到期接管、两副本并发恢复 10 条同设备命令仅串行执行且全部 `SUCCEEDED`、跨设备同时进入 `Apply` 并行执行，以及既有恢复/审批/审计集成测试全部通过）。
- 边界：同设备串行锁与并发领取使用本地 PostgreSQL 16 与模拟适配器验证；真实设备长耗时命令锁续租、跨区域多副本长稳压测与生产级并发演练纳入 M6 生产级验收，不以本地结果外推生产验收。

### 4.26 风险累计评估窗口（FR-DET-04、§5.4）

- 算法口径：数据面 `internal/detection/risk.go` 实现风险权重（LOW 1 / MEDIUM 2 / HIGH 3 / CRITICAL 5）× 置信度（事件质量分归一化，缺省 1.0）累加，同规则在窗口内只保留最大贡献，窗口外与候选时间之后的记录忽略；累计分 `riskScore` 映射 CRITICAL ≥10、HIGH ≥6、MEDIUM ≥3，否则 LOW；最终 `riskLevel` 取规则基础等级与累计阈值等级的较高者，只升级不降级，避免影响既有单规则策略与审批判断。
- 持久化与幂等：数据面 V28 为 `compliance_result` 增加 `risk_score`（累计风险分）与 `risk_contribution`（单条基础贡献，供窗口去重），并增加 `(tenant_id, region_id, device_id_hash, evaluated_at DESC) WHERE verdict='FAIL'` 部分索引；`PostgresStore.SaveResult` 在同一事务内按设备/窗口加 `pg_advisory_xact_lock` 串行计算，历史仅统计 `FAIL` 结果并排除当前 `result_id`（重放幂等），结果与 Outbox 事件载荷同时写入累计后的 `risk_level`/`risk_score`；内存/文件存储（`MemoryStore`/`WriterStore`）与 `RetryStore` 提供相同增强语义，`Runtime` 返回值与 `compliance.result.v1` 事件均携带 `risk_score`。
- 配置、契约与门户：`DETECTION_RISK_WINDOW`（默认 5m）可调整评估窗口，Compose 显式配置；`compliance.result.v1` 与 `contracts/openapi/compliance-results.yaml` 增加可选 `risk_score` 字段（向后兼容，旧数据缺省视为 0），控制面 BFF `DataPlaneClient.ComplianceResult` 透传 `riskScore`，前端检测结果列表在风险级别下展示「风险分 xx.xx」。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/query/... ./internal/config/...`（权重/阈值/置信度、同规则去重与窗口边界、内存/Writer 风险增强、Runtime 返回与事件输出、配置默认值与覆盖）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`）验证跨事件累计 3/6/9/12 升级 CRITICAL、同规则重复不放大、窗口外重新累计、跨设备隔离、置信度缩放、V28 字段与 Outbox 载荷一致及查询返回 `riskScore`；控制面 `DataPlaneClientTest`/`BffControllerIntegrationTest` 验证 `riskScore` 反序列化与 BFF 透传；`bash scripts/release/test-migrations.sh`（12/28）、契约 strict、前端类型/单测与 Playwright states（83 passed）、文档/Helm 门禁通过；本地 Compose 冒烟验证同设备多 `HIGH` 规则累计 3/6/9/12 升级 `CRITICAL`、重复规则去重、BFF `riskScore` 返回、审计链校验 `valid=true`，清理冒烟数据后链校验保持通过。
- 边界：风险累计为规则结果窗口累计，不引入 R3 行为模型/机器学习评分；规则 DSL 语义、处置/审批/告警权限口径保持既有约束，生产级长时间窗口稳定性与大规模数据量性能验证纳入 M6 生产级验收。

### 4.27 动态解封关联告警自动关闭（FR-POL-05、FR-ALT-01、§5.6/§5.8）

- 联动链路：分析员通过 `POST /api/v1/false-positives` 标记名单误命中并提供 `listId`/`entryId` 时，在名单条目动态解封（置为 `DISABLED` 并记录复核 ID 与原因）后，数据面按检测结果的 `deviceIdHash` 与 `ruleId` 调用 `alerting.Service.CloseRelatedByDeviceRule`，自动关闭同租户/区域、同设备、同规则的活跃告警（`NEW`/`ACKNOWLEDGED`/`ESCALATED`）。
- 状态机与通知：关联告警在单个事务内按合法状态机迁移 `活跃态 → RESOLVED → CLOSED`，写入 `alert_event` 的 `RESOLVED`/`CLOSED` 事件；待发送的旧通知置为 `DROPPED`，仅入队最终 `CLOSED` 通知，避免解封后仍发送过期告警通知；其他规则或其他设备的告警保持不变，重复调用幂等返回 0。
- 规则关联补全：数据面 `enforcement.PostgresCommandStore.ListAlerts` 通过 `action_alert.action_id` 关联 `action.rule_id` 输出规则 ID，`alerting.ActionAlert` 与处置告警同步（`SyncActionAlerts`）将 `ruleId` 写入告警记录，使处置失败/回读不一致告警可按设备与规则精确匹配。
- 审计与门户：区域审计链写入 `alert.resolved` 与 `alert.closed`（含 `alertId`、前后状态、操作者与动态解封说明），`false_positive.marked` 审计详情增加 `alertsClosed` 计数；控制面既有误报 BFF 与 `/compliance-results` 标记弹窗无需改契约即可展示联动结果。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/falsepositive/... ./internal/enforcement/... ./cmd/dataplane/...`（告警关闭服务校验/审计、误报关闭关联告警调用与失败中止、处置规则 ID 透传）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，V1..V28）`TestPostgresCloseRelatedAlertsOnDynamicUnblock_STD_ALT_03` 验证 1 条匹配告警关闭且同设备异规则/异设备告警不受影响、事件/通知/审计链与幂等，以及 `TestPostgresRetryExhaustionPersistsDeadLetterAndAlert` 规则 ID 透传；本地 Compose 冒烟经 BFF 标记误报联动名单解封并关闭关联告警，`/api/v1/alerts/{alertId}` 返回 `CLOSED`、`resolvedBy`/`closedBy` 已记录，区域审计链 `valid=true` 且 `false_positive.marked.detail.alertsClosed=1`。
- 边界：本功能仅覆盖误报标记触发的名单动态解封联动关闭；人工直接调用名单解封接口无设备/规则上下文，不自动关闭告警（G2-18 已评估并保留为 [ADR-0016](adr/0016-design-realization-deviations.md) 声明的受控边界，直接解封仅更新名单状态并写审计，告警由运营台人工确认/关闭）；生产级通知渠道与告警关联策略联调纳入 M6 生产级验收。

### 4.28 规则冷却窗口动作保护（FR-DET-01、FR-ENF-03、§5.4/§5.5、STD-RULE 4.4/5）

- 语义口径：规范要求「同一设备同一规则在 `cooldown` 内只产生一次动作」，`cooldown` 最小 1 分钟。数据面 `detection.Rule`/`CompiledRule` 保留 `window.cooldown`，仅在 `verdict=FAIL` 时写入 `Result.CooldownMs` 与 `compliance.result.v1` 可选字段 `cooldown_ms`（正整数毫秒，向后兼容，旧事件缺省不启用冷却）。
- 动作去重：处置消费端 `ResultProcessor` 在生成动作前按 `deviceIdHash + ruleId` 与候选 `commandId` 调用 `Orchestrator.HasRecentAction`；内存路径扫描命令存储，PostgreSQL 路径查询 `action` 表 `requested_at` 落在 `[evaluatedAt - cooldown, evaluatedAt]` 且 `command_id` 不同的既有动作。命中冲突时保留检测结果与审计链路但不生成新动作（返回 `handled=false`）；相同 `command_id` 的重放仍走既有幂等链路，不同规则或窗口外结果不受影响。
- 契约与边界：`contracts/events/compliance.result.v1.json` 增加可选 `cooldown_ms`（`minimum: 60000`，仅 FAIL 携带）；规则 DSL/控制面编译校验口径不变。冷却仅约束自动处置动作生成，不抑制检测结果落库、风险累计、告警与审计；生产级高并发同规则抖动压测与影子运行纳入 M6 生产级验收。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/enforcement/...`（FAIL 结果/事件携带 `cooldown_ms`、PASS 不携带；内存路径窗口内跳过不同目标动作、窗口外恢复、同结果重放幂等、不同规则不受影响）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，V1..V28）`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresResultProcessorCooldown -v ./internal/enforcement/...` 验证持久路径 `HasRecentAction` 冲突检测/排除同 `command_id`/冷却窗口内跳过与窗口外新动作；契约 strict、文档与 Helm 门禁通过。

### 4.29 规则影响面评估（FR-DET-02、§5.5 校验链）

- 接口与口径：控制面新增 `POST /api/v1/rules:impact`（`rule:write`，幂等键过滤），请求 `{rule, samples, totalDevices?}`，对每条脱敏样本事件 `{deviceId, event, history?}` 编译并评估规则谓词，统计 `sampleSize`、去重 `sampledDevices`、命中 `matchedSamples` / 去重 `matchedDevices`、`hitRate`（4 位小数）；提供 `totalDevices` 时按「命中设备占比 × 目标设备总数」向上取整外推 `estimatedDeviceCount`，未提供时等于 `matchedDevices`。样本 1–1000 条、`deviceId` 非空 ≤128、事件/历史必须为对象、`totalDevices` 0–10000000 且不小于样本身份去重数，规则校验失败或样本非法返回 422。
- 门户与契约：`/rules` 新增「影响面评估」按钮、样本 JSON 与可选目标设备总数输入，展示预计命中设备数、样本/命中设备数与命中率，只读角色禁用；`contracts/openapi/rules.yaml` 新增路径与 `ImpactRequest`/`ImpactSample`/`ImpactReport` schema（OpenAPI 总数保持 22），前端类型同步生成。
- 本地验证：`cd control-plane && mvn -B -Dtest='RuleImpactServiceTest,RuleControllerIntegrationTest,ControllerOpenApiContractTest' test`；`cd frontend && pnpm test -- src/features/rules/RulesPage.test.tsx`；`python3 scripts/contract_check.py --strict`；本地 Compose 经控制面 BFF 调用 `POST /api/v1/rules:impact` 返回命中设备数与 `hitRate`，只读角色 403，前端 `/rules` 返回 200。
- 边界：影响面为基于调用方提供脱敏样本的估算值，不扫描全量设备/原始明文事件；G2-11 整改后已补齐影子模式开关 `DETECTION_SHADOW_MODE=true`（仅评估落结果/审计、不生成处置动作）与内部样本抽取端点 `POST /api/v1/rule-samples:extract`（需 ADMIN/OPERATOR/AUDITOR、条数上限 1000、仅返回脱敏证据摘要/设备 HMAC、写区域审计 `rule.sample.extract` 并对 IP/MAC/邮箱兜底脱敏）；4 周影子试点运行与生产误报校准归 M6-08/M6-10。

### 4.30 告警聚合与抑制窗口（FR-ALT-03、§5.8）

- 聚合口径：系统设计 §5.8 要求同设备、同规则在 5 分钟内合并计数并按设备/规则/动作维度抑制提醒。数据面 `alerting.PostgresStore.Record` 默认聚合窗口 `DefaultAggregationWindow=5m`（可通过 `SetAggregationWindow` 调整）：无确定性 `AlertID` 的输入先在窗口 `[occurredAt-5m, occurredAt]` 内按去重键查找活跃告警（`NEW/ACKNOWLEDGED/ESCALATED`）；未命中且携带 `DeviceIDHash + RuleID` 时再按「同来源 + 同类型 + 同设备摘要 + 同规则」查找活跃告警，命中则 `occurrences+1`、`last_seen_at`/`updated_at` 取较大值并写入 `RECURRED` 事件，不重复入队通知；异规则、异设备、窗口外（`last_seen_at < cutoff`）或已关闭告警均新建告警。
- 来源事件幂等：新增数据面 `V29__alert_aggregation_occurrence.sql`（同步 Helm）创建 `alert_occurrence`（租户/区域 FORCE RLS，`(tenant_id, region_id, source_key)` 唯一）并给 `alert_event` 增加 `seq` 顺序列，保证同事务事件（如聚合 `RECURRED`、解封 `RESOLVED→CLOSED`）按插入顺序稳定排序。`AlertInput.SourceKey` 指向来源事件唯一键；处置告警同步 `SyncActionAlerts` 使用 `action-alert:<commandId>:<kind>` 类键（`DedupKey = SourceKey`），重复同步按 `alert_occurrence` 幂等返回既有告警且不增加计数，不同命令在窗口内合并到同一条告警。并发写入按来源/去重键与设备规则维度获取排序后的 `pg_advisory_xact_lock`，避免并行重复建单。
- 契约与校验：`AlertInput.SourceKey` 为内部字段（≤256，禁止包含 L3 明文），不新增对外接口字段；告警查询、状态机、通知、审计与告警维护窗口行为保持不变。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/...`；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，应用数据面 V1..V29）`TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/alerting/...` 验证来源键重复幂等、同设备同规则窗口内计数合并（`occurrences=2`、事件 `CREATED/RECURRED`）、异规则/异设备不合并、窗口外新建告警、`SyncActionAlerts` 跨命令合并与重复同步不增计数，以及既有生命周期/升级/通知/维护窗口/区域隔离集成测试全部通过；`bash scripts/release/test-migrations.sh`（12/29，断言 `alert_occurrence` 表归属数据面与 `alert_event.seq` 列）。
- 边界：窗口为处理时间（事件 `occurredAt`）窗口，默认 5 分钟；抑制仅作用于通知去重与合并计数，不丢弃检测结果/审计记录；完整抑制策略（按设备/规则/动作维度可配置静默规则）与生产级高并发聚合稳定性验证纳入 M6 生产级验收。

### 4.31 平台运维告警（FR-ALT-04、§5.8/§11.4）

- 统一告警中心接入：数据面 `alerting.Service.EvaluatePlatformHealth` 将节点离线、磁盘使用率过高与接入/检测/处置错误率纳入统一告警中心（`source=PLATFORM`，`Actor=system`），使用稳定去重键持续聚合 `occurrences`，不重复建单；`NODE_OFFLINE`（CRITICAL）、`DISK_USAGE_HIGH`（HIGH/CRITICAL 按阈值）、`INGEST_ERROR_RATE`/`DETECTION_ERROR_RATE`/`ENFORCEMENT_ERROR_RATE`（HIGH，达到 2 倍阈值为 CRITICAL）。消息仅含节点 ID/角色/路径/比率与窗口计数，不包含 L3 明文或原始报文。
- 节点离线链路：控制面新增节点令牌认证的 `GET /api/v1/nodes:health`（`X-Node-Token` + 默认 mTLS，跳过业务身份头，返回调用节点同租户/区域的节点列表与派生健康状态，不返回密钥哈希；契约 `contracts/openapi/nodes.yaml` 同步）；数据面 `noderegistry.Agent.FetchNodeHealth` 使用已持久化节点令牌周期拉取同区域节点健康快照，区域告警 worker 将 `health=OFFLINE` 且非 `REVOKED` 的节点记为 `NODE_OFFLINE` 告警。Prometheus 侧 `DataPlaneDown`/`ControlPlaneDown` 规则继续覆盖进程级不可抓取场景。
- 磁盘与错误率：`alerting.CollectDiskUsage` 通过 `statfs` 采集 `ALERT_DISK_PATHS`（逗号分隔）所在文件系统使用率，按 `ALERT_DISK_WARNING_RATIO`（默认 0.80）与 `ALERT_DISK_CRITICAL_RATIO`（默认 0.90）分级；错误率基于接入/检测/处置累计计数快照的窗口增量（首轮仅建立基线，窗口样本数低于 `ALERT_ERROR_RATE_MIN_SAMPLES` 默认 20 不评估），超过 `ALERT_ERROR_RATE_THRESHOLD`（默认 0.02）告警。评估周期 `ALERT_PLATFORM_OPS_INTERVAL` 默认 30s，Compose/staging values 已配置（本地采集 `/tmp`）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/noderegistry/... ./internal/config/...`（策略默认/非法值归一、节点离线/磁盘分级/错误率阈值边界与最小样本、错误率基线、稳定去重聚合、磁盘采集去重与非法路径跳过、节点健康拉取请求头/响应解析/无令牌跳过）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V29）`TestPostgresPlatformOpsAlerts_STD_ALT_04` 验证 `PLATFORM` 告警落库、节点/磁盘聚合计数、错误率告警与区域审计链；`cd control-plane && mvn -B -Dtest='NodeControllerIntegrationTest,ControllerOpenApiContractTest' test` 验证节点健康端点鉴权（缺令牌/非法令牌/业务身份头伪造均 401）、区域隔离、不泄漏令牌哈希与 `no-store`、OpenAPI 对照。
- 边界：错误率基于进程内累计计数窗口增量，进程重启后首轮重新建立基线；G2-20 整改后新增 Outbox/死信/待发通知积压快照（`PLATFORM_BACKLOG`，支持阈值告警与恢复）与 `ALERT_CERT_FILES` 额外证书文件监控，平台运维类稳定去重告警支持自动恢复；生产级节点规模、真实磁盘水位、真实 ingress/内部 mTLS 证书挂载与长稳错误率基线演练纳入 M6 生产级验收。

### 4.32 通知模板可配置（FR-ALT-02、§5.8）

- 配置方式：数据面支持 `ALERT_NOTIFY_TEMPLATES`（内联 JSON）或 `ALERT_NOTIFY_TEMPLATES_FILE`（JSON 文件），两者互斥且启动时 fail-closed 校验（未知字段、非法模板语法/占位符、主题控制字符或超长、多个 JSON 对象均拒绝）。
- 模板结构：`{"default":{"subject":"...","body":"..."},"email":{...},"webhook":{...},"sms":{...},"im":{...},"log":{...}}`，字段可选；渠道模板缺省字段回落到 `default`，仍未配置则使用内置默认格式（保持既有告警通知内容与契约不变）。占位符支持 `{{.NotificationID}}`、`{{.AlertID}}`、`{{.EventType}}`、`{{.Level}}`、`{{.State}}`、`{{.Title}}`、`{{.Message}}`、`{{.Source}}`、`{{.Kind}}`、`{{.Channel}}`、`{{.Attempts}}`、`{{.MaxAttempts}}`，禁止任意函数调用；通知标题/消息/来源为脱敏元数据，不包含 L3 明文。
- 渠道渲染：邮件使用渲染后的 `subject`/`body`（主题自动去除换行/控制字符避免邮件头注入，默认主题 `[TCGP] 告警 ...` 与正文摘要格式保持兼容）；Webhook 在配置模板时向 JSON 对象追加 `subject`/`text` 字段并保持原有字段与 HMAC 签名（基于最终载荷）；SMS/IM 使用渲染后的 `subject`/`message`；日志渠道使用渲染后的 `body`，否则回落既有单行摘要日志。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/config/... ./cmd/dataplane/...`（模板 JSON 解析与未知字段/非法语法/未知占位符/控制字符/超长/多对象拒绝、渠道回落与占位符渲染、主题换行清理、邮件自定义主题/正文 base64 解码校验、Webhook/SMS/IM/日志模板渲染与签名回归、`ALERT_NOTIFY_TEMPLATES`/`_FILE` 配置解析）。
- 边界：模板仅影响通知文本渲染，不改变告警状态机、聚合/抑制、重试/降级与告警内容字段；模板文件权限与密钥注入由部署层 Secret/ConfigMap 管理，生产级多渠道模板运营校验纳入 M6 生产级验收。

### 4.33 维护窗口结束摘要补发（FR-ALT-03/FR-ALT-02、§5.8）

- 摘要口径：维护窗口内命中的通知被延迟（保留 `alert/alert_event`、`PENDING`、`maintenance_window` 标记与 `alert.notification.deferred` 审计）；窗口结束到期后，`ProcessNotifications` 将同一窗口的延迟通知按窗口名称分组，合成为一条 `EventType=DIGEST` 摘要通知发送（`AlertTitle` 含窗口名与条数、`AlertMessage` 仅列告警元数据与摘要、`AlertLevel` 取组内最高级别、载荷含 `digest=true`/`alert_count`/`alerts` 元数据，不包含 L3 明文）。
- 状态与失败：摘要发送成功后组内所有延迟通知置为 `SENT`（不重复发送单条通知）；发送失败按各通知尝试次数指数退避调用 `MarkNotificationFailed` 保留 `PENDING` 重试，耗尽时按既有降级渠道与 `NOTIFICATION_FAILED` 告警/审计处理，摘要通知与单条通知共用通知模板与渠道 SPI。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/...`；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V29）`TestPostgresMaintenanceWindowDigestSummary_STD_ALT_04` 验证窗口内 2 条告警延迟并保留 `PENDING`/`alert.notification.deferred`，窗口结束仅发送 1 条摘要（含窗口名、2 条标题与 `alerts` 载荷），2 条通知转为 `SENT`，审计链保持 4 条；既有单条维护窗口集成测试与告警生命周期测试保持通过。
- 边界：摘要按窗口名称合并单批领取的到期延迟通知（单轮最多 50 条，剩余由后续 worker 周期继续补发），不改变检测/处置与告警内容；生产级大规模窗口内积压与长窗口演练纳入 M6 生产级验收。

### 4.34 规则/策略/配置同步校验失败告警（FR-DET-02、§5.4）

- 告警接入：数据面 `rulesync.Worker` 新增 `AlertSink` 选项，规则下发校验失败（`RULE_COMPILE_FAILED`，含 `ruleId`/`desiredVersion`/失败原因）、策略期望项校验失败（`POLICY_SYNC_REJECTED`）与配置期望项校验失败（`CONFIG_SYNC_REJECTED`，如 checksum 不匹配）时保留上一已生效规则/策略/配置并写入统一告警中心（`source=PLATFORM`、`Actor=rule-sync`、稳定去重键 `rulesync:<kind>:<resource>:<version>` 聚合计数），消息仅含资源 ID/版本与失败原因摘要，不包含原始 L3 明文。
- 保留与降级语义：规则编译/校验失败继续保持既有 ACK `FAILED`、上一已生效版本不变与基础规则兜底；策略/配置非法时保留上一生效版本，不影响其他规则同步；告警写入失败只记录日志，不阻断规则同步与 ACK 闭环。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/rulesync/... ./cmd/dataplane/...`（`TestWorkerReportsRulePolicyAndConfigRejections` 验证规则 checksum/编译失败、策略重复绑定与配置 checksum 失败分别上报三类 rejection、保留基础规则且不应用非法规则）。
- 边界：告警失败原因来自同步校验错误摘要，不包含原始报文；生产级规则灰度越界自动暂停告警与多副本同步失败聚合验证纳入 M6 生产级验收。

### 4.35 平台运维告警自动恢复（FR-ALT-01/FR-ALT-04、§5.8）

- 自动恢复链路：`EvaluatePlatformHealth` 在节点恢复 `ONLINE`、磁盘使用率回落到告警阈值以下或错误率窗口（样本数达到最小样本）回落到阈值以下时，按稳定去重键调用 `PostgresStore.ResolveActiveByDedupe`，将对应活跃告警（`NEW`/`ACKNOWLEDGED`/`ESCALATED`）按合法状态机迁移到 `RESOLVED`（`resolved_by=system`），写入 `RESOLVED` 事件、恢复通知与区域审计 `alert.resolved`；无活跃告警时幂等返回 0，重复评估不重复迁移/不重复审计，已恢复条件再次满足时创建新告警。
- 边界语义：`REVOKED`/`UNKNOWN` 节点不再触发新告警也不自动恢复；无窗口样本（计数增量低于最小样本）不做错误率自动恢复，避免静默期误恢复；自动恢复仅到 `RESOLVED`，`CLOSED` 仍由人工或联动流程确认。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/...`（`TestEvaluatePlatformHealthAutoRecoversWhenConditionClears_STD_ALT_04`）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V29）`TestPostgresPlatformOpsAlertsAutoRecover_STD_ALT_04` 验证节点/磁盘恢复自动 `RESOLVED` 与 `CREATED→RESOLVED` 事件、错误率恢复自动 `RESOLVED`、重复评估幂等与区域审计链（3 次创建 + 3 次恢复）；既有平台运维告警与生命周期测试保持通过。
- 边界：自动恢复仅覆盖平台运维类稳定去重告警；业务告警恢复仍按告警策略/人工确认或动态解封联动处理，生产级节点抖动与阈值调参演练纳入 M6 生产级验收。

### 4.36 设备画像属性（FR-IDN-03、§5.3）

- 数据来源：事件入库 `PostgresEventSink` 在同一事务从标准化事件显式字段（`device.vendor`/`vendor`、`device.model`/`model`、`device.os_type`/`os_type`/`device.os.type`/`os.type`、`device.os_version`/`os_version`/`device.os.version`/`os.version`、`device.open_ports`/`open_ports`/`device.ports`/`ports`）提取画像，指纹分类命中时厂商/型号/OS 类型以分类结果优先；新增 `V30__device_profile_attributes.sql`（同步 Helm）为 `device` 增加 `open_ports jsonb`（CHECK 为数组或 NULL）。
- 归一化与更新语义：开放端口接受数组、JSON 数组字符串或逗号/分号/空白分隔字符串，仅保留 0–65535 整数并去重升序，上限 256 个，无有效端口写 NULL；后续事件仅更新本次观测到的非空画像字段（`COALESCE(NULLIF(...), ...)`），不会清空既有画像；设备合并继承目标缺失画像，拆分时按快照条件回退。
- 查询与展示：`GET /api/v1/devices`（数据面 `internal/query` → 控制面 BFF）在原有摘要外输出可选 `deviceType/vendor/model/osType/osVersion/openPorts`，门户 `/devices` 列表新增「设备画像」列；不触碰 L3 身份密文/HMAC 语义。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/pipeline/... ./internal/query/...`；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V30）`TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/pipeline/... ./internal/query/...` 验证画像落库、增量更新保留、合并继承与拆分回退；`cd control-plane && mvn -B -Dtest='DataPlaneClientTest,ControllerOpenApiContractTest,BffControllerIntegrationTest' test` 与 `cd frontend && pnpm vitest run src/features/devices/DeviceListPage.test.tsx`；`bash scripts/release/test-migrations.sh`（当前 13/30，断言 `device.open_ports` 仅归属数据面）。
- 边界：画像仅来自事件显式字段与指纹分类，不做主动扫描/OUI 推断；生产级资产画像完整度、厂商型号字典与大规模开放端口采集纳入 M6 生产级验收。

### 4.37 标准化映射配置版本化与热更新/回滚（FR-NRM-01、§5.2）

- 配置方式：复用配置版本管理（`config_version` V12）与规则/配置期望状态下发，配置类型固定 `NORMALIZATION`，范围固定 `source:<SOURCE_TYPE>`（如 `source:SYSLOG`、`source:HTTP_PULL`，与正文 `sourceType` 大小写不敏感一致）；正文示例：`{"sourceType":"HTTP_PULL","version":2,"fieldMap":{"sev":"severity"},"enumMap":{"device.type":{"laptop":"WORKSTATION"}},"unitMap":{"event.bytes":{"from":"KB","to":"B"}},"timezone":"Asia/Shanghai"}`，`version` 为映射版本（正整数，与配置外层版本号独立，支持回滚到旧映射版本）。
- 映射语义：`fieldMap` 在 JSON 提取时间/身份/字段前生效（重命名源字段，禁止链式映射）；`enumMap` 按字段做大小写不敏感枚举归一；`unitMap` 在同一量纲内换算（字节 B/KB/MB/GB/TB/KiB/MiB/GiB/TiB、时长 MS/S/MIN/H）；`timezone` 为无时区 JSON 时间提供 IANA 时区解析并统一转 UTC。校验拒绝未知字段、空键/值、链式字段映射、不支持或跨量纲单位、非法时区。
- 热更新与回滚：数据面 `rulesync.Worker` 校验配置 checksum 与映射正文后通过 `normalize.Registry.ReplaceMappings` 原子切换（`RWMutex`，在途事件使用旧快照不受影响），未配置或期望状态移除后恢复内置默认映射；映射配置随 `rule-sync-state.json` 持久化，离线重启后自动恢复。控制面新增 `POST /api/v1/configs/{configId}:rollback`（仅 ADMIN / `config:write`，仅 PUBLISHED/ARCHIVED 目标，以目标内容创建新的 PUBLISHED 版本并立即全量生效，写 `config.rollback` 审计并记录 `rollbackOf=<configId>/v<version>`；DRAFT 目标或当前生效内容与目标一致返回 409）；数据面收到旧映射版本内容后热回滚，注册表另保留最近 10 个历史版本支持 `Rollback(sourceType)` 显式回退。非法映射/checksum 失败写入 `CONFIG_SYNC_REJECTED` 告警并保留上一已生效映射。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/normalize/... ./internal/rulesync/... ./cmd/dataplane/...`（解析校验、字段/枚举/单位/时区归一、热更新、原子替换、非法映射拒绝、回滚与离线重启恢复）；`cd control-plane && mvn -B -Dtest='ConfigVersionControllerIntegrationTest,ControllerOpenApiContractTest' test`（回滚权限/跨区域 404/草稿 409/同内容 409/新版本 PUBLISHED 与审计、期望状态版本切换与 OpenAPI 契约）；`cd frontend && pnpm vitest run src/features/configs/ConfigsPage.test.tsx`（配置版本页回滚按钮、幂等键与审计提示）。
- 边界：映射配置仅处理标准化字段/枚举/单位/时区，不修改检测规则、L3 脱敏与身份 HMAC 语义；映射配置由租户/区域隔离的配置版本管理，生产级大规模映射灰度/回滚演练纳入 M6 生产级验收。

### 4.38 每日自动巡检报告（§11.4、FR-OBS-01~02）

- 巡检项：`certificate`（配置证书目标与采集 TLS/mTLS 证书，过期/剩余 ≤7 天 `FAIL`、≤预警窗口 `WARN`）、`disk`（`INSPECTION_DISK_PATHS`，未配置回退 `ALERT_DISK_PATHS`，按告警/严重阈值分级）、`backlog`（PostgreSQL 区域待处理计数：未发布 outbox、`PENDING/FAILED` 接入死信、处置死信、`PENDING` 告警通知，按告警/失败阈值分级）、`reconcile`（区域自治最近对账：未对账 `WARN`，`OFFLINE` 或连续失败 ≥3 `FAIL`，差异/不同步/失败 `WARN`）、`backup`（`INSPECTION_BACKUP_DIR` 最近产物年龄，未配置 `SKIPPED`、目录不可访问/超龄 `FAIL`）。单项无配置数据源时标记 `SKIPPED`，报告整体取最严重等级（忽略 `SKIPPED`）。
- 生成与持久化：`inspection.Service` 按 UTC 日期幂等生成（每天首次调度或启动时生成，后续同日检查不重复生成/审计），写入 `<INSPECTION_REPORT_DIR>/inspection-<YYYY-MM-DD>.json` 与 `latest.json`（原子替换、权限 `0640`），并写区域审计 `inspection.report.generated`（资源 `inspection:<date>`，正文仅计数/路径/阈值/证书时间，不含 L3 明文与凭据）。报告/审计失败仅记录错误日志不阻断服务，审计失败时不落盘报告。
- 内部端点：`GET /api/v1/inspections/latest`、`GET /api/v1/inspections/{YYYY-MM-DD}`（缺报告 404、非法日期 422）、`POST /api/v1/inspections:run`（仅 `ADMIN`/`OPERATOR`，立即重新生成当日报告）；均校验租户/区域作用域头一致并返回 `Cache-Control: no-store`。Compose 与 staging 默认开启巡检（`INSPECTION_ENABLED=true`、`INSPECTION_REPORT_DIR=/tmp/inspection`），本地备份目录未配置时备份项为 `SKIPPED`。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/inspection/... ./internal/config/... ./cmd/dataplane/...`（证书过期/预警、磁盘分级、积压阈值、对账各状态、备份目录缺失/空/超龄、UTC 日幂等与跨日生成、审计失败不落盘、报告文件与 `latest.json`、HTTP 端点作用域/角色/日期校验）；本地 Compose 重建后 `GET /api/v1/inspections/latest`（携带租户/区域头）返回当日报告，日志 `inspection report generated`。
- 边界：巡检为进程内周期任务 + 本地/持久化 JSON 报告，不替代目标环境真实备份恢复演练、外部证书生命周期管理与生产级 24h 巡检调度；真实备份目录、对象存储与监控平台联动纳入 M6 生产级验收。

### 4.39 标准化错误策略与事件去重（FR-NRM-01、§5.2/§4.7）

- 错误策略：数据源配置 `config.errorPolicy` 支持 `SKIP` / `DEGRADE` / `BLOCK`（缺省 `BLOCK`，校验拒绝其他值与非法类型）；数据面每 `INGEST_ERROR_POLICY_REFRESH_INTERVAL`（默认 30s）从区域数据源表加载启用数据源的 `sourceId → errorPolicy` 映射（租户/区域 RLS 隔离，刷新失败保持上一缓存，未知来源回落 `BLOCK`）。
- 处理语义：`SKIP` 丢弃标准化失败事件并计入 `ingest.skipped`（不写死信、不告警）；`DEGRADE` 调用 `Normalizer.NormalizeDegraded` 生成降级标准化事件（尽量保留可解析字段/身份候选键，时间回落接收时间，质量分按完整度 0 计算且不超过 0.5，写入 `fields["ingest.degraded"]=true` 与 `fields["ingest.error"]=invalid_json|missing_event_time|invalid_time|syslog_parse_failed|normalize_failed`，不回显原始报文/凭据）并继续下游，计入 `ingest.degraded`；`BLOCK`（默认，或降级器不可用）进入死信队列、计入 `ingest.dead_lettered` 并触发 `normalize_blocked` 接入告警。
- 事件去重：接入管线按 `event_id` 在 `INGEST_DEDUP_TTL`（默认 24 小时，等于最大重放窗口）内去重，重复事件直接丢弃并计入 `ingest.duplicates`；`INGEST_DEDUP_REDIS_ADDR` 配置时使用 Redis `SET key token NX PX ttl` 跨副本共享（键前缀 `tcgp:ingest:dedup:<tenant>:<region>:`，Redis 不可用自动回落本机内存去重），未配置 Redis 使用有界 TTL 内存表（`INGEST_DEDUP_MAX_ENTRIES`）；死信/输出失败路径释放占用以支持死信重放与重试，成功/降级成功事件保留占用。
- 数据源独立限流：`datasource.LimitCache` 按同一刷新周期从区域数据源表加载启用数据源的 `sourceId → {ratePerSecond, burst, maxInFlight}`（RLS 隔离、空/非法值忽略、刷新失败保留上一缓存），接入管线 `ingest.LimiterRegistry` 通过 `LimitResolver` 在事件处理时按 `source_id` 解析独立限流，未配置数据源回落 `INGEST_RATE_PER_SEC/INGEST_BURST/INGEST_MAX_IN_FLIGHT` 全局默认；配置刷新后下一次访问热更新令牌桶速率/突发容量/并发上限并保留既有桶对象，降低突发容量时裁剪当前令牌避免超发；超限仍按原语义计 `ingest.rate_limited`/`ingest.backpressure` 并告警。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/... ./internal/normalize/... ./internal/pipeline/... ./internal/datasource/... ./internal/config/... ./cmd/dataplane/...`（数据源 `errorPolicy` 解析与校验、错误策略缓存/默认/替换、数据源限流缓存/默认回落/非法忽略、按源解析与热更新/并发背压/桶对象复用、内存去重 TTL/释放/容量淘汰、Redis 去重 `SET NX PX`/token 释放/故障回落、管线 SKIP/DEGRADE/BLOCK 与去重/死信重试释放、降级事件质量分与不回显原始报文）；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresErrorPolicyRefresh_STD_NRM_01\|TestPostgresLimitCacheRefresh_STD_ING_06' ./internal/datasource/...` 验证数据源策略与限流配置刷新、更新生效与跨租户隔离。
- 边界：事件去重 TTL 以单事件 ID 为键，不替代检测结果/处置指令幂等；生产级多副本 Redis 高并发去重与长窗口内存/缓存容量验证纳入 M6 生产级验收。

### 4.40 接入协议处理器插件 SPI（FR-ING-02、§5.1）

- SPI 与生命周期：数据面新增 `internal/ingest/plugin`，插件实现 `Initialize(cfg) / Start(ctx, handler) / Stop(ctx) / Status() / UpdateConfig(cfg)`，支持 `Register` 工厂注册、`Load` 初始化、`StartPlugin/StopPlugin` 启停、`UpdateConfig` 配置热更新与 `List/Status` 状态查询（状态 `REGISTERED/STARTING/RUNNING/STOPPED/FAILED`，记录 `startedAt/stoppedAt/updatedAt/restarts/lastError/configKeys`，不返回配置值）。`Manager` 在独立协程监督插件执行并 recover panic，异常退出/崩溃标记 `FAILED` 后按 `1s` 起始指数退避自动重启（默认最多 3 次），不影响宿主与其它插件；`UpdateConfig` 失败保留原配置与运行状态。
- 内置插件：`syslog`（UDP/TCP/TLS 监听地址、`sourceId`、TLS 证书文件，热更新时重启监听）、`http_pull`（`id`/`url`/`interval`/`timeout`/`requireTls`/`caFile`/`clientCertFile`/`clientKeyFile`/`headers`，热更新时重建拉取源）、`webhook`（HTTP Push 兼容接入，见 §4.43）、`dhcp`（DHCPv4 原生 UDP 接入，见 §4.44）、`dns`（DNS 原生 UDP/TCP 接入，见 §4.45）、`radius`（RADIUS 计费请求原生 UDP 接入，见 §4.46）、`snmp`（SNMP Trap/Inform 原生 UDP 接入，见 §4.47）、`flow`（NetFlow v5/v9、IPFIX 与 sFlow v5 原生 UDP 接入，见 §4.48）、`tacacs`（TACACS+ 计费请求原生 TCP 接入，见 §4.49）、`prometheus_pull`（Prometheus 文本暴露抓取，见 §4.50）、`prometheus_write`（Prometheus Remote Write v1 接收，见 §4.50）、`otel_http`（OpenTelemetry OTLP/HTTP JSON 接入，见 §4.51）、`influx_write`（InfluxDB 行协议 HTTP 接入，见 §4.52）、`fluent_forward`（Fluentd Forward v1 协议 TCP 接入，见 §4.53）与 `beats`（Beats/Lumberjack v2 协议 TCP 接入，见 §4.54）经同一 SPI 注册并由 `Manager.Run` 启动，替换原直接启动路径且保持既有连接/TLS 校验/统计行为；无来源配置时仍记录无源启动日志。
- 独立进程插件：`ProcessPlugin` 通过 stdin 下发 `{"type":"init|config|stop",...}` JSON 行，子进程通过 stdout 输出 `ingest.RawEvent` JSON 行（必须含 `event_id`/`source_id`，缺 `received_at` 补齐当前时间），stderr 截断记录；子进程异常退出返回错误由 `Manager` 隔离并重启。`INGEST_PROCESS_PLUGINS_FILE` 指向 JSON 数组定义（`[{"name":"custom-proto","command":"/path/plugin","args":["--stdio"],"enabled":true,"config":{...}}]`），启动时注册并按 `enabled` 自动启动。
- 内部端点：`GET /api/v1/ingest/plugins`、`GET /api/v1/ingest/plugins/{name}`、`POST /api/v1/ingest/plugins/{name}:start|stop`、`PUT /api/v1/ingest/plugins/{name}/config`（JSON 配置对象）；均校验 `X-Tenant-Id`/`X-Region-Id` 与当前区域一致，写操作仅 `ADMIN/OPERATOR`，返回 `Cache-Control: no-store`；未知插件 404、非法配置 422、停止超时 504。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/plugin/... ./cmd/dataplane/...`（注册重名/非法名、Load 初始化失败、启动/停止/状态/热更新与拒绝保留、panic 隔离与自动重启、HTTP 端点作用域/角色/404/422、内置 syslog UDP 接收与热更新、内置 http_pull 拉取与热更新、独立进程事件解码/异常退出与配置更新、进程插件定义加载）；本地 Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `syslog`/`http_pull` 插件状态。
- 边界：内置插件使用进程内监督（Go panic recover），外部协议处理器建议使用 `ProcessPlugin` 独立进程实现崩溃隔离；Go 动态库 `.so` 加载与插件签名校验未在本阶段实现，生产级多协议插件隔离/资源配额/长稳重启演练纳入 M6 生产级验收。

### 4.41 可配置 L3 脱敏策略（FR-NRM-02、§5.2）

- 策略模型：数据面 `internal/l3.MaskPolicy` 定义对外视图脱敏策略，包含占位符与主机名/IPv4/IPv6/MAC/账号保留位数；`L3_MASK_PLACEHOLDER`、`L3_MASK_HOSTNAME_PREFIX`、`L3_MASK_HOSTNAME_SUFFIX`、`L3_MASK_IPV4_OCTETS`、`L3_MASK_IPV6_SEGMENTS`、`L3_MASK_MAC_OCTETS`、`L3_MASK_ACCOUNT_CHARS` 从环境变量加载后经 `ParseMaskPolicy` 校验，非法值（占位符为空/超长/含空白、控制字符、`.`、`:`，保留位数越界或非数字）在启动阶段 fail-closed，禁止静默回落默认策略。
- 安全上限：默认策略保持设计约定（占位符 `***`、主机名首尾各 2、IPv4 前 2 段、IPv6 首段、MAC 前 3 段、账号首字符），保留位数上限即默认值，只能配置为更严格（允许 `0` 完全脱敏），不能弱化默认脱敏强度；MAC 掩码段固定为 `**` 以保持既有视图契约，IPv6 掩码段使用配置占位符。
- 生效范围：区域查询存储 `query.PostgresStore`（设备列表主机名/IP、设备绑定历史 MAC/IP/主机名）与身份冲突存储 `identityconflict.PostgresStore`（冲突值脱敏展示）均注入同一策略；L3 密文存储、HMAC 索引、授权明文接口与审计语义不变。启动日志仅输出去敏策略配置摘要（`l3 mask policy: placeholder=... hostnamePrefix=...`），不包含任何 L3 明文或密钥。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/l3/... ./internal/config/... ./internal/query/... ./internal/identityconflict/... ./cmd/dataplane/...`（默认策略兼容既有契约值、自定义占位符/保留位数与 0 保留、零值策略回落默认、非法占位符与越界保留位数拒绝、环境变量解析含 0 与非法值 fail-closed、查询存储与冲突存储自定义策略脱敏、启动策略构造校验）。
- 边界：脱敏策略当前对全部对外视图统一生效，按租户/区域差异化脱敏与视图级策略模板归后续需求；生产级敏感字段全链路扫描与脱敏强度验收纳入 M6 生产级验收。

### 4.42 应急名单批量撤销（§11.4）

- 能力说明：数据面 `POST /api/v1/lists/{listId}/entries:revoke` 将名单 ACTIVE 条目副本批量置为 `DISABLED` 并记录原因，支持两种互斥模式：`all=true` 撤销当前名单在全部目标区域的 ACTIVE 条目，或 `entryIds`（去重、单次最多 10000 条）按条目 ID 批量撤销；`reason` 必填（1–500 字符）且写入数据面区域审计 `list.entries.revoke`。撤销成功后推进名单版本并使本地/Redis 匹配索引缓存失效，未命中或已禁用的条目按幂等处理返回 `revoked=0`，不回显任何 L3 明文。
- 响应与审计：返回 `listId/mode(ALL|IDS)/requested/revoked/version/reason/revokedAt`，其中 `revoked` 为跨目标区域实际由 `ACTIVE` 迁移为 `DISABLED` 的条目副本数；数据面审计记录 `mode/requested/revoked/version` 与原因，控制面 BFF `POST /api/v1/lists/{listId}/entries:revoke` 另写 `list.entries.revoke` 审计（只记录 `mode/requested/revoked/version`，不记录条目明文或原因）。写操作要求数据面 `ADMIN/OPERATOR` 与控制面 `list:write`；PostgreSQL 使用单事务批量 UPDATE，内存 Store 使用锁内批量更新。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/lists/...`（批量按 ID 撤销跨区域副本、全部撤销、幂等、校验 `all`/`entryIds` 互斥与必填 `reason`、跨区域拒绝、HTTP 角色/校验/无明文响应、审计链校验）；`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresStoreLifecycleAndRLSIsolation ./internal/lists/...` 验证 PostgreSQL 单事务批量更新、区域副本状态与原因落库及 RLS 隔离；控制面 `ListControllerIntegrationTest`/`DataPlaneClientTest` 与前端 `ListsPage.test.tsx` 覆盖 BFF 转发、审计与页面幂等键/原因校验。
- 边界：批量撤销当前为同步请求，10 万级条目全量撤销的异步任务化、审批联动与跨区域批量传输限流/长事务演练纳入 M6 生产级验收；目标环境真实多区域名单批量撤销现场验证待执行。

### 4.43 HTTP Push/Webhook 与 CEF/LEEF 兼容解析（FR-ING-03、§5.1/§5.2）

- Webhook 插件：内置 `webhook` 插件由 `INGEST_WEBHOOK_ADDR`/`INGEST_WEBHOOK_PATH`/`INGEST_WEBHOOK_SOURCE_ID`/`INGEST_WEBHOOK_TOKEN`/`INGEST_WEBHOOK_MAX_BODY_BYTES` 配置（见 §3.1 配置表），仅 `POST`；令牌支持 `Authorization: Bearer <token>` 与 `X-Webhook-Token` 常量时间校验，缺失/错误返回 401，`GET` 返回 405，正文超限 413，非法/空正文或单请求超过 1000 条事件返回 422，成功返回 202 与 `{"accepted":N,"sourceId":...,"sourceType":"http_push"}`。单次请求支持 JSON 单对象、JSON 数组或 `{"events":[...]}`（缺省 `event_id` 使用 `StableEventID` 确定性幂等键，`received_at` 接受 RFC3339）以及 CEF/LEEF 多行文本（`format=cef_leef` 元数据）。监听配置支持 `PUT /api/v1/ingest/plugins/webhook/config` 热更新重启，非法配置保留原配置。
- CEF/LEEF 解析：`normalize.ParseCEFLEEF` 解析 CEF `CEF:Version|Vendor|Product|Version|Sig|Name|Severity|Extension` 与 LEEF 1.x/2.x（支持 `^`、制表符、`0x09` 等分隔符）；保留原始扩展键，并将 `src/sourceip/source_address → ip`、`smac/sourcemac/source_mac → mac`、`shost/dvchost/sourcehost/devhost → hostname`、`suser/usrname/user → account`、`rt/end/start/devtime/readtime → time`（10/13 位 epoch 秒/毫秒或 RFC3339）映射到标准键；缺失时间的 CEF/LEEF 回退 `ReceivedAt` 并降低完整度；普通 JSON 报文保持既有解析路径，`http_push` 来源可信度默认 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/normalize/... ./internal/ingest/... ./internal/config/... ./internal/pipeline/... ./cmd/dataplane/...`（CEF/LEEF 解析与字段映射、缺时间回退、非法报文拒绝、Webhook 鉴权限流/JSON/CEF/LEEF 接入/热更新/停止、配置默认与非法值 fail-closed、插件装配缺少令牌拒绝）；Compose 重建后 data-plane 健康检查 200，未配置 `INGEST_WEBHOOK_ADDR` 时默认不暴露 Webhook 监听。
- 边界：当前提供 HTTP Push/JSON、CEF/LEEF、Prometheus 抓取/Remote Write v1/v2（§4.50）、OpenTelemetry OTLP/HTTP JSON/Protobuf 与 gRPC（§4.51）、InfluxDB 行协议（§4.52，兼容 Telegraf/Vector/自定义 SDK 通用输出）、Fluentd Forward v1（§4.53，兼容 Fluentd/Vector/Logstash）与 Beats/Lumberjack v2（§4.54，兼容 Filebeat/Logstash beats 输入）兼容适配器；HTTP/TCP 适配器提供可选进程内 TLS/mTLS（默认关闭，未配置证书时保持当前行为）；第三方旁路工具中 Filebeat 可直接经 Beats 接入，Zeek/Suricata 可经 Syslog/CEF/JSON/Webhook/Fluent/Filebeat 转发接入，开发态旁路容器编排模板见 §4.55（平台不托管其进程）；AD/LDAP 目录与认证按 ADR-0006 由企业 IdP 联邦/组同步完成，平台不直连 AD（DHCP/DNS/RADIUS/SNMP/Flow/TACACS+ 原生接入见 §4.44~§4.49）；生产级证书签发/网关限流/凭据轮换与现网联调纳入 M6 生产级验收。

### 4.44 DHCPv4 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `dhcp` 插件由 `INGEST_DHCP_UDP_ADDR`（必填，启用监听）与 `INGEST_DHCP_SOURCE_ID` 配置，支持 `PUT /api/v1/ingest/plugins/dhcp/config` 热更新重启监听，非法配置（缺少 `udpAddr`、空 `sourceId`）拒绝并保留原配置；Compose 默认启用容器内 UDP `:6767`（不对外发布端口）。
- 报文解析：`internal/ingest/dhcp.ParsePacket` 校验 DHCPv4 固定头（236 字节 + `0x63825363` magic cookie、`op`/`htype`/`hlen`/`hops` 合法性），解析 `xid`/`flags`/`chaddr`/`ciaddr`/`yiaddr`/`siaddr`/`giaddr` 与常用选项（53 消息类型 DISCOVER/OFFER/REQUEST/DECLINE/ACK/NAK/RELEASE/INFORM、12 主机名、50 请求 IP、51/58/59 租期与 T1/T2、54 服务器标识、55 参数请求列表、60 厂商类、61 客户端标识、81 FQDN、82 Relay Agent），非法选项长度/未知消息类型/截断报文丢弃并限频记录日志。输出 JSON 事件映射 `mac`/`ip`/`hostname` 与 `dhcp.*` 字段（`ip` 优先 `yiaddr` > `ciaddr` > UDP 远端地址，`dhcp.option55` 以逗号分隔供指纹提取器使用），事件时间取接收时间，`event_id` 为 `StableEventID(sourceId, payload)` 幂等键；`sourceType=dhcp` 来源可信度 0.9，来源权重由身份融合按 `dhcp` 关键词解析为 0.95。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/dhcp/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（DISCOVER/ACK 解析与字段映射、非法头/选项拒绝、插件 UDP 接收/畸形包丢弃/热更新 sourceId/优雅停止、DHCP JSON 标准化与设备键/可信度、配置解析与主程序装配）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `dhcp` 状态 `RUNNING`。
- 边界：当前实现 DHCPv4 UDP 报文解析（不含 DHCPv6/IPv6 中继与 DHCP Snooping 交换机联动），生产级 DHCP 服务器/中继实际对接、租约审计与高并发长稳验证纳入 M6 生产级验收。

### 4.45 DNS 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `dns` 插件由 `INGEST_DNS_UDP_ADDR`/`INGEST_DNS_TCP_ADDR`（至少一个）与 `INGEST_DNS_SOURCE_ID` 配置，支持 `PUT /api/v1/ingest/plugins/dns/config` 热更新重启监听；Compose 默认启用容器内 UDP/TCP `:5353`（不对外发布端口）。
- 报文解析：`internal/ingest/dns.ParseMessage` 解析 DNS 头（ID/flags/opcode/rcode/各段计数）与问题段，答案记录支持 A/AAAA/CNAME/NS/PTR/MX/TXT/SRV/SOA 及未知类型十六进制截断值，支持域名压缩指针（防循环/越界，标签与名称长度校验）；解码 `dns.id/flags/response/opcode/rcode/qname/qtype/qclass/answer_count/answers` 与 `dns.client_ip`，普通查询来源为客户端 IP；PTR 响应从反向名（`in-addr.arpa`/`ip6.arpa`）提取 `ip` 并从 PTR 答案提取 `hostname`，与标准化 `ip_hostname` 设备键及身份来源权重（DNS 0.7）衔接；畸形报文/截断记录丢弃并限频日志。UDP 直接按报文处理，TCP 按 2 字节长度前缀分帧并关闭空闲/停止连接。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/dns/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（查询/A 响应/PTR 与 IPv6 反向/多记录类型解析、压缩循环与越界/截断/非法长度拒绝、插件 UDP/TCP 收发/畸形包丢弃/热更新/优雅停止、DHCP 后新增配置装配、DNS 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `dns` 状态 `RUNNING`。
- 边界：当前为 DNS 报文被动解析（不实现递归解析/缓存、DNSSEC 验证与 DoH/DoT 解密）；生产级 DNS 服务器/交换机镜像流量对接与高并发长稳验证纳入 M6 生产级验收。

### 4.46 RADIUS 计费原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `radius` 插件由 `INGEST_RADIUS_UDP_ADDR`、`INGEST_RADIUS_SECRET`（必填 16–128 字符，经 Secret 注入）与 `INGEST_RADIUS_SOURCE_ID` 配置；仅接受 `Accounting-Request`（code=4）并按 RFC 2866 校验请求认证字（`MD5(Code+ID+Length+16 零+Attributes+Secret)`，常量时间比较），认证失败/非计费请求/畸形报文丢弃且限频日志。共享密钥缺失时启动 fail-closed；Compose 本地演示密钥仅用于开发，不对外发布端口。支持配置热更新重启监听。
- 报文解析：`internal/ingest/radius.ParsePacket` 校验头长度与属性长度边界（属性条数上限 256），解析 User-Name、NAS-IP-Address、Framed-IP-Address/Netmask、Calling/Called-Station-Id、NAS-Identifier、Acct-Status-Type（START/STOP/INTERIM_UPDATE/ACCOUNTING_ON/OFF）、Acct-Session-Id/Multi-Session-Id/Session-Time/Delay-Time/Input+Output Octets 与 Gigawords（合并为 64 位计数）、Input/Output Packets、Terminate-Cause、Service-Type、Framed-Protocol、NAS-Port/Port-Type/Port-Id、Reply-Message、Class、Vendor-Specific、EAP-Message 等；有效 Calling-Station-Id 映射为 `mac`、Framed-IP 映射为 `ip`、User-Name 映射为 `account`、来源为 NAS-Identifier/NAS-IP/远端地址，事件时间优先 Event-Timestamp 否则接收时间；`sourceType=radius` 来源可信度 0.8，身份融合来源权重 RADIUS 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/radius/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（认证字校验与错误密钥/篡改/短包拒绝、完整属性解析与 Gigawords 合并、非 MAC Calling-Station 回退、畸形长度/属性越界/超量属性拒绝、插件收发/认证失败丢弃/非计费请求丢弃/热更新/优雅停止、缺失密钥启动拒绝、RADIUS 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `radius` 状态 `RUNNING`。
- 边界：当前仅覆盖 Accounting-Request 采集解析，不校验 Accounting-Response 认证字、不解密 User-Password 与 Message-Authenticator，不实现 RADIUS/TLS（RadSec）接入；生产级 NAS 实际对接、密钥轮换与高并发长稳验证纳入 M6 生产级验收。

### 4.47 SNMP Trap/Inform 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `snmp` 插件由 `INGEST_SNMP_UDP_ADDR`、`INGEST_SNMP_COMMUNITY`（v1/v2c 团体字，经 Secret 注入）、`INGEST_SNMP_V3_USER`、`INGEST_SNMP_V3_AUTH_PROTOCOL`/`INGEST_SNMP_V3_AUTH_PASS`、`INGEST_SNMP_V3_PRIV_PROTOCOL`/`INGEST_SNMP_V3_PRIV_PASS` 与 `INGEST_SNMP_SOURCE_ID` 配置；配置监听地址时 `community` 与 `v3User` 至少提供其一，否则启动 fail-closed；v3 认证口令配置 8–128 字符且要求 `v3User`，加密口令必须同时配置认证口令（authPriv），非法协议/长度/依赖缺失启动 fail-closed；Compose 本地演示启用容器内 UDP `:1162`（不对外发布端口），演示团体字仅用于本地开发。
- 鉴权与报文解析：`internal/ingest/snmp.ParseTrapSecured` 使用内置 BER 解码器（长度/嵌套深度/元素数量上限与截断校验）解析 SNMP v1 Trap-PDU（0xA4）、v2c Trap-PDU（0xA7）、InformRequest（0xA6）及 v3 ScopedPDU；v1/v2c 按常量时间比对配置团体字，v3 支持 noAuthNoPriv（常量时间比对用户名）、authNoPriv 与 authPriv：USM 口令按 RFC 3414 §2.6 1MiB 扩展+引擎 ID 本地化，认证支持 HMAC-MD5-96/HMAC-SHA-96/HMAC-SHA-224-128/HMAC-SHA-256-192/HMAC-SHA-384-256/HMAC-SHA-512-384（RFC 7860），认证参数覆盖校验按原报文 authParams 清零后重算 HMAC 并常量时间比对；authPriv 支持 AES-128-CFB（RFC 3826，密钥取认证协议哈希本地化后截断 16 字节，IV=engineBoots+engineTime+8 字节 salt）、DES-CBC（RFC 3414，密钥 8 字节 + pre-IV 8 字节，IV=pre-IV XOR salt）与 3DES-EDE-CBC（USM 3DES 扩展，24 字节密钥 + 8 字节 pre-IV，同样与 salt 异或作为 IV；DES/3DES 解密允许 8 字节块零填充尾部）；配置认证/加密口令后分别拒绝降级为 noAuthNoPriv/authNoPriv 的报文与加密缺失认证的报文，认证上下文与口令不写入事件字段；插件另按权威引擎 ID 维护 150 秒 USM 时间窗缓存（boots 不回退、engineTime ±150 秒）拒绝重放/越窗报文。解析 Variable-Bindings 常见类型（INTEGER/OctetString/Null/OID/IpAddress/Counter32/Gauge32/TimeTicks/Counter64/Opaque/异常值），输出 `snmp.version/pdu_type/request_id/sys_uptime/trap_oid/trap_enterprise/sys_name/sys_descr/sys_object_id/sys_contact/sys_location` 与完整 `snmp.varbinds` 映射；`sysName.0` 映射为标准化 `sysname` 设备键（优先级 5）与事件来源，`sysDescr.0` 进入 `snmp.sys_descr` 供指纹提取器使用；事件时间取接收时间，`sourceType=snmp` 来源可信度 0.85、身份来源权重 SNMP 0.85。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/snmp/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（v1/v2c/Inform/v3 noAuthNoPriv 解析、USM MD5/SHA 本地化密钥 RFC 3414 向量、MD5/SHA/SHA224/SHA256/SHA384/SHA512 authNoPriv 认证与错误口令/用户/协议/篡改拒绝、SHA256+AES、SHA224/SHA384+DES/3DES authPriv 解密与错误加密口令/降级/缺认证/非法参数长度拒绝、v2c 团体字比对、USM 时间窗 boots 回退与越窗拒绝、多字节首子标识 OID/负整数/非法 IpAddress、尾随字节/不定长 BER/截断/深层嵌套/非法 varbind 拒绝、插件收发/团体字或 v3 用户不匹配丢弃/authPriv 鉴权与重放丢弃/热更新/优雅停止、配置默认与主程序装配、SNMP 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `snmp` 状态 `RUNNING`。
- 边界：已支持 SNMP v3 六种认证档位与 AES-128-CFB/DES-CBC/3DES-CBC 加密（3DES 为 USM 扩展，DES/3DES 解密允许 8 字节块零填充）；不实现 SET/GET PDU 主动轮询与 MIB 文件加载；生产级 SNMP v3 设备对接、凭据轮换与高并发长稳验证纳入 M6 生产级验收。

### 4.48 NetFlow/IPFIX/sFlow 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `flow` 插件由 `INGEST_FLOW_UDP_ADDR`（必填，启用监听）与 `INGEST_FLOW_SOURCE_ID` 配置，支持 `PUT /api/v1/ingest/plugins/flow/config` 热更新重启监听；Compose 默认启用容器内 UDP `:2055`（不对外发布端口，sFlow 场景可将监听地址配置为 `:6343`）。
- 解码能力：`internal/ingest/flow.Decoder` 支持 NetFlow v5（固定头 + 48 字节记录）、NetFlow v9（20 字节头 + 模板/数据 FlowSet）、IPFIX（16 字节头 + 模板/数据 Set）与 sFlow v5（XDR 数据报：flow/expanded flow 样本、raw packet header/extended switch/extended router 记录，counter 样本跳过），校验版本/长度/记录数/端点类型与模板字段边界；NetFlow/IPFIX 模板按导出器 IP + 版本 + 观察域/源 ID + 模板 ID 隔离缓存（TTL 30 分钟、上限 4096、支持模板撤销与缺失/过期拒绝）；支持 IPFIX 企业字段与变长字段（255 前缀/3 字节长度）以及固定长度数据记录尾部零填充。
- 字段映射：解析常见字段 `src_ip/dst_ip/next_hop/src_port/dst_port/protocol(+protocol_name)/tcp_flags/tos/octets/packets/input/output/src_as/dst_as/src_mask/dst_mask/icmp_type/source_mac/destination_mac/vlan` 等并保留未知字段（`flow.field_<id>`/`flow.enterprise_<pen>_<id>`）；v5 与 v9 相对 sysUpTime 的 first/last 换算为 `flow.start_time`/`flow.end_time`/`flow.duration_ms`，IPFIX 绝对时间字段（150–153）直接换算 RFC3339；sFlow 解析以太网（含 802.1Q）/原始 IPv4/IPv6 采样头与 TCP/UDP/ICMP 端口、标志、TTL、TOS，并提取 `flow.sflow.agent_ip/sub_agent_id/uptime_ms/sample_sequence/sampling_rate/sample_pool/drops/source_id_*` 与扩展交换机/路由器字段（`flow.src_vlan/dst_vlan/next_hop/src_mask/dst_mask`）；源 IP/源 MAC 分别映射标准化 `ip`/`mac` 候选字段，`source` 为导出器/Agent IP，`time` 为导出时间（sFlow 为接收时间），`flow.version`（v5/v9/ipfix/sflow5）、`flow.sequence`、`flow.sys_uptime`/`flow.source_id`/`flow.observation_domain_id` 随事件输出。每条流记录生成独立事件并带确定性幂等键（`sourceId#index` + 记录内容），`sourceType=flow` 来源可信度 0.7、身份来源权重 NetFlow 0.6。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/flow/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（v5 双记录解码与时间/计数/协议映射、畸形 v5 拒绝、v9 模板+数据同包解析与缓存复用/模板撤销/模板过期/跨导出器隔离/填充与非法 FlowSet 拒绝、IPFIX 模板/变长字段/撤销与长度/截断拒绝、sFlow v5 以太网+IPv4/TCP 与 VLAN+IPv6/UDP 采样/扩展记录/counter 样本跳过/畸形报文拒绝、插件 UDP 收发/畸形包丢弃/热更新/优雅停止、配置与主程序装配、流事件标准化与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `flow` 状态 `RUNNING`。
- 边界：当前 sFlow 仅解析 v5 flow/expanded flow 样本与 raw header/extended switch/extended router 记录，未实现 counter 样本指标、扩展 MPLS/BGP/URL/ACL 等记录类型；NetFlow v9/IPFIX 选项模板（采样器/接口/应用映射）与模板持久化（重启后需等导出器重发模板）未实现，不解析应用层 DPI 字段；生产级真实路由器/交换机流导出对接、模板重放与高并发长稳验证纳入 M6 生产级验收。

### 4.49 TACACS+ 计费请求原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `tacacs` 插件由 `INGEST_TACACS_TCP_ADDR`、`INGEST_TACACS_SECRET`（必填 16–128 字符，经 Secret 注入）与 `INGEST_TACACS_SOURCE_ID` 配置；仅接受已加密的 Accounting-Request（`type=3`，头部 `flags` 未加密位必须为 0，未加密报文与其他类型明确拒绝），校验大版本 `0xC` 与 `data_len` 精确长度；共享密钥缺失时启动 fail-closed；Compose 本地演示密钥仅用于开发，不对外发布端口。支持配置热更新重启监听，按 TACACS+ 12 字节头长度在 TCP 连接上分帧读取并支持多报文长连接与 30 秒空闲超时。
- 解密与解析：`internal/ingest/tacacs` 按 TACACS+ 规范使用 `MD5(session_id + secret + version + seq_no)` 初始伪随机垫并链式更新（`MD5(prev_pad + session_id + secret + version + seq_no)`）对正文异或解密；解析计费正文固定字段（flags/authen_method/priv_lvl/authen_type/authen_service）、`user`/`port`/`rem_addr` 与 `arg_cnt` 参数列表（长度边界、参数数上限 64、拒绝尾部多余字节），输出 `tacacs.type/seq_no/header_flags/flags/authen_*/user/port/rem_addr/args/arguments` 及常用参数派生字段（`service`/`cmd`/`task_id`/`start_time`/`elapsed_time`）、计费标志 `accounting_start/stop/watchdog/more`；`user` 映射标准化 `account` 候选字段、`source` 优先 TCP 对端 IP（否则 `rem_addr`），事件时间取接收时间，`sourceType=tacacs` 来源可信度 0.85。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/tacacs/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（MD5 初始/链式垫与加解密往返、Accounting-Request 解析与参数派生、stop/more 标志与 rem_addr 来源回退、短包/空密钥/错误密钥/未加密/非计费/版本/长度不匹配/截断字段/截断参数/尾部多余字节/超量参数拒绝、插件 TCP 分帧收发/错误密钥丢弃/配置校验/热更新/优雅停止、配置与主程序装配、TACACS+ 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `tacacs` 状态 `RUNNING`。
- 边界：当前仅解析 Accounting-Request（不解码 Authentication/Authorization 报文、不发送 Accounting-Reply、不实现 TACACS+ 单连接会话复用与密钥轮换）；生产级真实网络设备 TACACS+ 计费对接与高并发长稳验证纳入 M6 生产级验收。

### 4.50 Prometheus 抓取与 Remote Write 兼容适配器（FR-ING-03、§5.1/§5.3）

- 抓取插件：内置 `prometheus_pull` 插件由 `INGEST_PROMETHEUS_PULL_URL`/`INGEST_PROMETHEUS_PULL_INTERVAL`/`INGEST_PROMETHEUS_PULL_TIMEOUT`/`INGEST_PROMETHEUS_PULL_SOURCE_ID` 配置（`url` 必填且须为 `http(s)` 带主机），按周期 GET 抓取端点并携带 `Accept: text/plain;version=0.0.4`；禁止跟随重定向，响应正文上限 4MiB，非 2xx/超限/解析失败仅记录日志并继续下一周期，不中断插件。解析器 `internal/ingest/prometheus.ParseText` 支持 Prometheus 文本暴露格式（忽略注释与空行、标签转义 `\n`/`\\`/`\"`、可选毫秒时间戳、`NaN`/`+Inf`/`-Inf` 文本保留），拒绝非法指标/标签名、缺失值、重复标签、未闭合标签、非法转义与超长行（>64KiB）。
- Remote Write 插件：内置 `prometheus_write` 插件由 `INGEST_PROMETHEUS_WRITE_ADDR`/`INGEST_PROMETHEUS_WRITE_PATH`/`INGEST_PROMETHEUS_WRITE_TOKEN`/`INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES`/`INGEST_PROMETHEUS_WRITE_SOURCE_ID` 配置（可选 `INGEST_PROMETHEUS_WRITE_TLS_*` 进程内 TLS/mTLS，默认关闭；`addr` 与 16–512 字符 `token` 必填，缺失令牌时主程序启动 fail-closed）；仅接受 `POST`，令牌支持 `Authorization: Bearer <token>` 与 `X-Prometheus-Token` 常量时间校验（缺失/错误 401、非 POST 405、未声明 `Content-Encoding: snappy` 415、正文超限 413、Snappy/Protobuf 解析失败 422、管线失败 503），成功返回 202 与 `{"accepted":N,"sourceId":...,"sourceType":"prometheus"}`。`internal/ingest/prometheus.DecodeWriteRequest` 解码 Snappy 压缩的 Remote Write v1 `WriteRequest`（解压前校验 16MiB 上限，手动解析 `timeseries/labels/samples`，`__name__` 提取为指标名，单请求样本上限 50000、单序列标签上限 128，重复/非法标签与错误 wire type 拒绝；metadata 等未知字段跳过）。当 `Content-Type` 含 `io.prometheus.write.v2.Request` 或 `X-Prometheus-Remote-Write-Version` 以 `2` 开头时使用 `DecodeWriteRequestV2` 解码 Remote Write 2.0（符号表 `symbols` 与 `labels_refs` 索引解析、metadata help/unit/type、样本与原生直方图/指数直方图/自定义桶；校验符号引用范围、标签引用偶数与重复/非法名、单序列禁止混用样本与直方图、直方图跨度与计数长度一致、样本/标签/符号/桶上限与错误 wire type；未声明 v2 标识却携带 v2 顶层字段的请求返回 422）。
- 事件字段与标准化：每个样本或原生直方图生成独立事件，`Protocol` 分别为 `prometheus-scrape`/`prometheus-remote-write`，`Metadata.format` 为 `prometheus_text`/`prometheus_remote_write`/`prometheus_remote_write_v2`，`event_id` 为 `StableEventID(sourceId, payload)`；`sourceType=prometheus` 来源可信度 0.8。事件字段含 `time/source/prometheus.metric/prometheus.labels/prometheus.value`（直方图事件为 `prometheus.histogram` 对象，含 `count/sum/schema/zero_threshold/zero_count/negative_spans/negative_deltas/negative_counts/positive_spans/positive_deltas/positive_counts/reset_hint/custom_values/timestamp_ms`），v2 metadata 可用时附 `prometheus.help/prometheus.unit/prometheus.metric_type`，带 start_timestamp 时附 `prometheus.start_timestamp_ms`；抓取事件附 `prometheus.scrape_time/prometheus.target`，写入事件附 `prometheus.write_time/prometheus.remote_addr`（来源为远端 IP，缺失回落 `sourceId`）；样本带时间戳时附 `prometheus.timestamp_ms` 且 `time` 取样本时间，非有限值以字符串 `NaN`/`+Inf`/`-Inf` 落库。两插件均支持 `PUT /api/v1/ingest/plugins/{name}/config` 热更新重启（抓取重新加载目标与来源，写入重建监听），非法配置保留原配置。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/prometheus/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（文本解析与转义/特殊值/非法行号/超长行、Remote Write v1/v2 解码与符号表/标签/样本/解压上限/重复标签/错误 wire type/直方图跨度校验、抓取插件字段/重试恢复/拒绝重定向/正文超限/热更新/优雅停止、写入插件鉴权/405/415/413/422/503/202 与字段/热更新/优雅停止、适配器 TLS/mTLS、配置默认与非法值 fail-closed、主程序装配与令牌必填、Prometheus 标准化与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `prometheus_write` 状态 `RUNNING`。
- 边界：Remote Write 已支持 v1 与 v2（v2 含符号表、metadata、原生直方图/指数直方图与自定义桶；exemplars 暂不落事件），抓取仅解析文本暴露格式（不实现 Prometheus 查询 API/规则评估/服务发现与 TLS 客户端证书配置）；适配器可选进程内 TLS/mTLS（默认关闭）；生产级证书签发与 TLS 终结、写入端到端背压/批量吞吐、真实 Prometheus 抓取与跨版本兼容联调纳入 M6 生产级验收。HTTP/TCP 适配器（`webhook`/`prometheus_write`/`otel_http`/`influx_write`/`fluent_forward`/`beats`）进程内 TLS/mTLS 证书路径仅允许通过启动环境变量与 Secret 挂载配置，运行期 `PUT /api/v1/ingest/plugins/{name}/config` 拒绝修改 `tlsCertFile`/`tlsKeyFile`/`tlsClientCAFile`（422）；证书轮换通过替换磁盘文件并触发热加载完成。

### 4.51 OpenTelemetry OTLP/HTTP（JSON/Protobuf）与 gRPC 兼容适配器（FR-ING-03、§5.1/§5.3）

- 插件与配置：内置 `otel_http` 插件由 `INGEST_OTEL_ADDR`（OTLP/HTTP 监听）、`INGEST_OTEL_GRPC_ADDR`（可选 OTLP/gRPC 监听，与 HTTP 至少配置其一）、`INGEST_OTEL_TOKEN`/`INGEST_OTEL_MAX_BODY_BYTES`/`INGEST_OTEL_SOURCE_ID` 配置（可选 `INGEST_OTEL_TLS_*` 进程内 TLS/mTLS，默认关闭；`addr`/`grpcAddr` 至少一个与 16–512 字符 `token` 必填，缺失令牌时主程序启动 fail-closed）；在 `addr` 上提供 OTLP/HTTP 标准路径 `POST /v1/logs` 与 `POST /v1/metrics`（`/v1/traces` 返回 404，不接收链路明细），在 `grpcAddr` 上实现 OTLP/gRPC `opentelemetry.proto.collector.logs.v1.LogsService/Export` 与 `opentelemetry.proto.collector.metrics.v1.MetricsService/Export`。HTTP 仅接受 `POST`（非 POST 405）、令牌支持 `Authorization: Bearer <token>` 与 `X-OTel-Token` 常量时间校验（缺失/错误 401）、支持 `Content-Type: application/json` 与 `application/x-protobuf`/`application/protobuf`（其它类型 415）、正文超限 413、非法/空/多值 JSON 或 Protobuf 解析失败/字段类型错误 422、管线失败 503，成功返回 200 `{}`；gRPC 校验 `authorization: Bearer <token>` 或 `x-otel-token` 元数据（缺失/错误 `Unauthenticated`）、未知方法 `Unimplemented`、非法 Protobuf `InvalidArgument`、管线失败 `Unavailable`，消息体与条目上限沿用 `maxBodyBytes`（1024–16777216）与 100000 条记录上限。支持 `PUT /api/v1/ingest/plugins/otel_http/config` 热更新重启 HTTP/gRPC 监听，非法配置保留原配置。Compose 默认启用容器内 `:4318` 与 `:4317`（不对外发布端口），演示令牌仅用于本地开发。
- 解析与事件字段：`internal/ingest/otel` 解析 OTLP/HTTP JSON 与 Protobuf（`DecodeLogsProtobuf`/`DecodeMetricsProtobuf` 支持 ExportLogs/MetricsServiceRequest 全部常用消息、AnyValue 全类型、trace/span 十六进制与资源/范围属性，严格校验 wire type、截断与条目上限）并与 gRPC 共用同一映射（proto3 JSON 兼容 uint64/int64 字符串与数字、double 特殊值 `"NaN"`/`"Infinity"`/`"-Infinity"`、AnyValue 字符串/布尔/整数/浮点/数组/键值列表/字节，拒绝空正文、截断/尾随多值 JSON 与非法数值）。日志每个 LogRecord 生成一条事件（`otel.signal=logs`、`message`（字符串 body）、`otel.body`、`otel.severity_number/severity_text`、`otel.attributes`、`otel.resource`、`otel.scope`、`otel.trace_id/span_id/event_name`，时间取 `timeUnixNano` > `observedTimeUnixNano` > 接收时间）；指标每个受支持数据点生成一条事件（`otel.signal=metrics`、`otel.metric/unit/description`、`otel.kind=gauge|sum|histogram|summary|exponential_histogram`、`otel.value`（asDouble/asInt）、`otel.temporality`（delta/cumulative/unspecified）、`otel.monotonic`、`otel.start_time`、直方图 `otel.count/sum/min/max/bucket_counts/explicit_bounds`、摘要 `otel.count/sum/quantiles`、指数直方图 `otel.scale/zero_count/positive_buckets/negative_buckets`；无数据点的指标不产生事件）。资源与数据点属性按 `host.name`→`hostname`、`host.ip`→`ip`、`host.mac`→`mac`、`user.name`/`enduser.id`→`account`、`device.sysname`→`sysname` 映射身份候选，来源优先数据点/资源属性中的主机或服务名，否则远端 IP，再回退 `sourceId`。
- 事件与标准化：每个事件以 `StableEventID(sourceId, payload)` 生成幂等键，`Protocol=otlp-http|otlp-grpc`、`Metadata.format=otlp_json|otlp_protobuf`、`Metadata.signal=logs|metrics`；新增 `sourceType=otel`，来源可信度 0.8；非有限浮点以文本 `NaN`/`+Inf`/`-Inf` 保留，避免 JSON 序列化失败。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/otel/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（OTLP 日志/指标 JSON 与 Protobuf 解析与 AnyValue 类型、uint64/int64/double 特殊值、身份与来源映射、范围/摘要/指数直方图转换、空数据点跳过、非法 JSON/尾随值/非法数值/错误 wire type 拒绝、插件 HTTP 鉴权/405/415/413/422/503/200、HTTP Protobuf 接收、gRPC 鉴权/未知方法/非法 Protobuf/正常导出、热更新/优雅停止、配置默认与非法值 fail-closed、主程序令牌必填、OTel 事件标准化与设备键）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `otel_http` 状态 `RUNNING`。
- 边界：已支持 OTLP/HTTP JSON、OTLP/HTTP Protobuf 与 OTLP/gRPC（logs/metrics），不接收 traces，不保留 OTLP `partialSuccess` 回执；适配器可选进程内 TLS/mTLS（默认关闭）；生产级证书签发、批量高吞吐背压与真实 OpenTelemetry Collector 官网/多版本联调纳入 M6 生产级验收。

### 4.52 InfluxDB 行协议 HTTP 兼容适配器（FR-ING-03、§5.1/§5.3）

- 插件与配置：内置 `influx_write` 插件由 `INGEST_INFLUX_ADDR`/`INGEST_INFLUX_PATH`/`INGEST_INFLUX_TOKEN`/`INGEST_INFLUX_MAX_BODY_BYTES`/`INGEST_INFLUX_SOURCE_ID` 配置（可选 `INGEST_INFLUX_TLS_*` 进程内 TLS/mTLS，默认关闭；`addr` 与 16–512 字符 `token` 必填，缺失令牌时主程序启动 fail-closed）；在配置路径及标准 `/write`（InfluxDB v1）、`/api/v2/write`（InfluxDB v2）接受 `POST`（非 POST 405），令牌支持 `Authorization: Bearer`/`Token` 与 `X-Influx-Token` 常量时间校验（缺失/错误 401），正文超限 413，非法 `precision` 或行协议报文 422，管线失败 503，成功返回 204 无正文（兼容 Telegraf influxdb/influxdb_v2、Vector influxdb sink 与自定义 SDK）。支持 `PUT /api/v1/ingest/plugins/influx_write/config` 热更新重启监听，非法配置保留原配置；Compose 默认启用容器内 `:19093`（不对外发布端口），演示令牌仅用于本地开发。
- 解析与字段：`internal/ingest/influx` 解析 `measurement[,tag=value...] field=value[,field...] [timestamp]`：支持测量/标签/字段键转义（`\,`/`\ `/`\=`/`\\`）、字符串字段引号与转义、布尔（`t/T/true/TRUE/f/F/false/FALSE`）、整数（`i`）、无符号整数（`u`）、浮点（含 `NaN`/`Inf`/`-Inf` 以文本保留）；校验测量名 ≤256 字节、标签 ≤128、字段 ≤256、字符串 ≤4096 字节、单行 ≤64KiB、单请求 ≤10000 行，拒绝重复标签/字段、空键值、缺失字段段、非法数值/时间戳、尾随数据与未闭合字符串；`precision` 支持 `ns`（默认）/`us`/`ms`/`s`/`m`/`h` 及 v1 别名 `n`/`u`，时间戳缺失回落接收时间，换算溢出拒绝。每个数据点生成一条事件：`time`、`influx.measurement`、`influx.fields`、`influx.tags`（非空）、查询参数 `bucket`/`org`/`db` 写入 `influx.bucket`/`influx.org`/`influx.database`；标签按 `host`/`hostname`/`host_name`→`hostname`、`sysname`→`sysname`、`ip`/`host_ip`→`ip`（IP 校验）、`mac`→`mac`、`account`/`user`/`username`→`account` 映射身份候选，来源优先标签 `source`/主机/系统名，其次远端 IP，最后 `sourceId`。
- 事件与标准化：每个事件使用 `StableEventID(sourceId, payload)` 幂等键，`Protocol=influx-http`、`Metadata.format=influx_line`、`Metadata.precision=<归一精度>`；新增 `sourceType=influx`，来源可信度 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/influx/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（行协议字段类型与转义/注释空行/精度换算/负时间戳与溢出/特殊浮点/非法行与上限拒绝、插件鉴权/405/401/413/422/503/204、配置路径与 `/write`/`/api/v2/write`、查询参数与身份映射、热更新/优雅停止、配置默认与非法值 fail-closed、主程序令牌必填、Influx 事件标准化）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `influx_write` 状态 `RUNNING`。
- 边界：当前不解析 InfluxDB 查询接口、压缩/批处理协议（gzip 请求体需由前置代理/网关处理）、`precision` 以外的写入参数（如 v2 `org/bucket` 仅记录不参与隔离与鉴权）与字段类型冲突合并；适配器可选进程内 TLS/mTLS（默认关闭）；生产级证书签发与 TLS 终结、批量吞吐背压与真实 Telegraf/Vector 多版本联调纳入 M6 生产级验收。

### 4.53 Fluentd Forward v1 协议 TCP 兼容适配器（FR-ING-03、§5.1/§5.3）

- 插件与配置：内置 `fluent_forward` 插件由 `INGEST_FLUENT_TCP_ADDR`（必填，启用 TCP 监听）、`INGEST_FLUENT_SOURCE_ID`、`INGEST_FLUENT_MAX_FRAME_BYTES`（单帧字节上限，默认 4MiB，1024–16MiB）、`INGEST_FLUENT_READ_TIMEOUT`（单帧读取超时，默认 60s）与可选 `INGEST_FLUENT_TLS_*`（进程内 TLS/mTLS，默认关闭）配置；支持 `PUT /api/v1/ingest/plugins/fluent_forward/config` 热更新重启监听，非法配置保留原配置；Compose 默认启用容器内 TCP `:24224`（不对外发布端口），接入依赖容器/网络边界隔离，不内置共享密钥。多连接并发处理，单连接顺序解码 msgpack 流，畸形/超限帧关闭连接并限频记录日志，不影响监听与其它连接。
- 协议与解析：`internal/ingest/fluent` 内含 msgpack 流式解码器（支持 nil/bool/整数/无符号/浮点/字符串/bin/array/map/ext，限制嵌套深度 32、集合元素 65536、字符串/二进制 4MiB、单帧 `maxFrameBytes`，拒绝非字符串 map key、截断、尾随字节与不支持的 marker），并解析 Forward v1 四种模式：`message`（`[tag, time, record, option]`）、`forward`（`[tag, [[time, record], ...]]`）、`packed_forward`（`[tag, packed_bin, option]`）与 `compressed_packed_forward`（`option.compressed=gzip`，解压上限 16MiB）；时间支持整数秒、浮点秒与 Fluent EventTime 扩展类型（4 字节秒 + 4 字节纳秒），单帧条目上限 10000；`option.chunk` 存在时处理完条目后回写 `{"ack": chunk}` 确认帧（MessagePack 编码）。记录内 `[]byte`/扩展值/非有限浮点转换为 base64、`0x` 十六进制与 `NaN`/`+Inf`/`-Inf` 文本，嵌套映射/数组递归转换。
- 事件与标准化：每个条目生成一条事件，记录字段扁平化保留并补充 `time`（Forward 条目时间，原记录 `time` 移至 `fluent.record_time`）、`fluent.tag`、`fluent.mode`、`source`（优先记录 `host`/`hostname`/`sysname`/`source`，否则远端 IP、tag、`sourceId`）；记录 `host` 同时映射 `hostname`，其余 `ip`/`mac`/`account` 由标准化识别；`Protocol=fluent-forward`、`Metadata.format=fluent_forward`、`Metadata.tag/mode`、`StableEventID` 幂等键；新增 `sourceType=fluent`，来源可信度 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/fluent/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（msgpack 全类型与流式解码、嵌套/截断/非字符串 key/超限/尾随拒绝、ack 编码、Message/Forward/PackedForward/压缩帧与 EventTime/浮点时间、记录值清洗、非法帧与超量条目拒绝、插件 TCP 收发与 ack、畸形/超限帧断开、热更新/优雅停止、配置默认与非法值拒绝、主程序装配、Fluent 事件标准化）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `fluent_forward` 状态 `RUNNING`。
- 边界：支持可选进程内 TLS/mTLS（默认关闭，未配置证书保持明文 TCP，证书文件变更热更新），未配置时仍可由目标环境前置网关/Service Mesh 提供 TLS；不解析 forward v1 之外的旧版协议、不主动重传/背压窗口控制，chunk 确认仅保证进程内处理完成；生产级证书签发、多副本缓冲、吞吐背压与真实 Fluentd/Vector/Logstash 多版本联调纳入 M6 生产级验收。

### 4.54 Beats/Lumberjack v2 协议 TCP 兼容适配器（FR-ING-05/03、§5.1/§5.3）

- 插件与配置：内置 `beats` 插件由 `INGEST_BEATS_TCP_ADDR`（必填，启用 TCP 监听）、`INGEST_BEATS_SOURCE_ID`、`INGEST_BEATS_MAX_FRAME_BYTES`（单帧载荷上限，默认 4MiB，1024–16MiB）、`INGEST_BEATS_READ_TIMEOUT`（单帧读取超时，默认 60s）、`INGEST_BEATS_ACK_FLUSH_INTERVAL`（批量 ACK 刷新间隔，默认 100ms）、`INGEST_BEATS_MAX_UNACKED_FRAMES`（未确认积压上限，默认 1024，1–65536）与可选 `INGEST_BEATS_TLS_*`（进程内 TLS/mTLS，默认关闭）配置；支持 `PUT /api/v1/ingest/plugins/beats/config` 热更新重启监听，非法配置保留原配置；Compose 默认启用容器内 TCP `:5044`（不对外发布端口），接入依赖容器/网络边界隔离，不内置共享密钥。多连接并发处理，单连接顺序读取帧，畸形/超限帧关闭连接并限频记录日志，不影响监听与其它连接。
- 协议与解析：`internal/ingest/beats` 解析 Lumberjack v2 帧：`W` 窗口握手（version `'2'` + `'W'` + 4 字节大端窗口大小）、`D` 键值对数据帧（序号 4 字节 + 载荷长度 4 字节 + 成对 `keyLen+key+valueLen+value`，键 ≤256、值 ≤1MiB、对数 ≤256、拒绝空键/重复键/截断）、`J` JSON 对象帧（拒绝非对象/尾随数据/空对象）、`C` zlib 压缩帧（解压上限 16MiB，自动识别解压后为 JSON 对象或键值对）；ACK 语义：收到 `W` 窗口后按窗口批量确认，达到窗口大小、未确认积压上限或 `ackFlushInterval` 超时刷新时回写最后已处理序号 ACK（`'2'` + `'A'` + 4 字节大端序号），未收到 `W` 窗口时保持逐帧 ACK。
- 事件与标准化：每个数据帧生成一条事件，记录字段保留并补充 `time`（优先 `@timestamp`/`time` RFC3339 解析，缺失取接收时间）、`beats.frame`；身份映射支持扁平点分键与嵌套对象：`host.name`→`hostname`、`device.sysname`/`sysname`→`sysname`、`host.ip`/`source.ip`→`ip`（IP 校验）、`host.mac`→`mac`、`user.name`/`user`→`account`；`source` 优先主机/系统名，其次记录 `source`/`agent.name`/`observer.name`、远端 IP，最后 `sourceId`。事件 `Protocol=beats-tcp`、`Metadata.format=beats_v2`、`Metadata.frame/sequence`、`StableEventID` 幂等键；新增 `sourceType=beats`，来源可信度 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/beats/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（W/D/J/C 帧与压缩 JSON/键值对解码、ACK 编码、错误版本/类型/截断/重复键/非对象 JSON/非法 zlib/载荷与解压与对数上限拒绝、插件 TCP 收发与窗口批量 ACK/未确认积压上限/无窗口逐帧 ACK、畸形/超限帧断开、TLS/mTLS、热更新/优雅停止、配置默认与非法值拒绝、主程序装配、Beats 事件标准化）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `beats` 状态 `RUNNING`。
- 边界：当前仅支持 Beats/Lumberjack v2（不支持 v1 旧帧）；支持可选进程内 TLS/mTLS（默认关闭，证书热更新）与按 `W` 窗口批量 ACK（含未确认积压上限与超时刷新，未收到 `W` 时逐帧 ACK）；生产级证书签发、批量吞吐背压、跨版本 Filebeat/Logstash 真机联调与 Zeek/Suricata 旁路容器生产联调纳入 M6 生产级验收（开发态旁路模板见 §4.55）。

### 4.55 Zeek/Suricata 第三方旁路采集开发态模板（FR-ING-05/03、§5.1）

- 模板位置：`deploy/compose/sidecar/zeek-suricata.dev.yml`、`fluent-bit.conf` 与 `README.md`；提供 Zeek/Suricata 容器旁路抓包与 Fluent Bit 读取日志后经 Webhook 等现有适配器转发的开发态编排模板；平台不托管第三方进程，模板不随主 Compose 默认启动。
- 使用边界：仅本地/开发验证；需先启动主开发依赖创建 `tcgp-dev` 网络，并配置 `INGEST_WEBHOOK_*`（或替换 Fluent Bit `[OUTPUT]` 为 Fluent/Beats 等适配器）与 `TCGP_INGEST_TOKEN`；镜像使用固定版本，禁止 `latest`；`network_mode: host` 与抓包能力仅限隔离开发主机使用。
- 本地验证：YAML 结构检查与本地 Compose 人工冒烟；生产级 TLS/mTLS、真实 Zeek/Suricata 版本与现网流量联调、凭据轮换与长稳验证纳入 M6 生产级验收。

### 4.56 合规标准库（M4-03、FR-GOV-06/FR-DET-02、§5.11）

- 数据模型与控制面迁移：控制面 V14 新增 5 张表（已同步 Helm）：`compliance_standard`/`compliance_clause`/`compliance_rule_template` 为标准、条款与规则模板映射的 L1 公开目录（不含租户设备明细与 L3 字段）；`compliance_profile`/`compliance_profile_version` 按 `tenant_id`+`region_id` 启用行级安全隔离，Profile 版本追加不可变（发布仅更新状态/规则追溯字段，禁止删除与篡改裁剪快照），模板版本不可变。标准与模板种子在 PostgreSQL 启动时幂等写入，内存仓储在 demo/测试 Profile 直接加载同一内置目录。
- 内置目录（G-10 扩充）：等保2.0（GB/T 22239-2019）12 条终端相关条款（8.1.3.2 恶意代码防范、8.1.3.3 访问控制、8.1.3.4 入侵防范补丁、8.1.4.2 身份鉴别、8.1.2.1 网络架构、8.1.2.2 通信传输、8.1.3.1 边界防护、8.1.3.5 安全审计、8.1.3.6 可信验证、8.1.4.4 入侵防范端口、8.1.4.7 数据完整性、8.1.4.8 数据保密性）、CIS Controls v8 12 条保障措施（10.1、2.5、5.2、1.1、2.1、3.3、4.1、4.8、5.4、7.6、8.2、12.4）、ISO/IEC 27001:2022 Annex A 12 条控制项（A.8.7、A.8.9、A.8.15、A.5.9、A.5.15、A.8.1、A.8.2、A.8.3、A.8.8、A.8.12、A.8.16、A.8.20），共 36 条条款到 36 个规则模板（`R-CMP-001`～`R-CMP-036`，每条条款至少映射一个模板，模板 key 与模板版本不可变、重复种子幂等）；模板 `ruleDsl` 可含 `${param}` 占位符，默认参数提供 `risk/actionType/requireApproval/cooldown/patchPattern/maxBytes` 等，创建新版本与 Profile 渲染时通过规则 DSL 校验器校验。
- 覆盖范围与缺口清单：内置目录只覆盖可由终端事件/状态字段检测并可映射到规则动作的条款；组织制度、人员安全、物理与环境、供应链、介质备份恢复、正式测评与整改流程等不可由终端规则自动验证的条款不在规则模板目录内（由人工控制/正式合规评审落实），CIS v8 中面向服务器/云/网络基础设施的其余保障措施与 ISO 27001 其余 Annex A 控制项按环境与合规评审逐步扩展；完整条款范围评审与正式测评仍归 M6-07/M6-08。
- 接口与流程：契约见 `contracts/openapi/compliance.yaml`；读接口 `GET /api/v1/compliance/standards`、`GET /api/v1/compliance/standards/{standardCode}`、`GET /api/v1/compliance/templates`、`GET /api/v1/compliance/templates/{standardCode}/{templateKey}` 需 `rule:read`；写接口 `POST /api/v1/compliance/templates`、`POST /api/v1/compliance/profiles`、`POST /api/v1/compliance/profiles/{profileId}:tailor|publish|rollback` 需 `rule:write`（仅 ADMIN）。裁剪请求必须显式覆盖标准全部条款：`included=true` 必须指定属于该条款的 `templateKey`（可选 `templateVersion` 与 `params`），`included=false` 必须填写 `reason` 记录未覆盖边界；相同草稿重试幂等返回最新草稿。发布将每个启用条款渲染为规则 DSL 后逐个调用规则发布链路（校验、样例回归、审批、灰度/定时、ACK 对账与回滚），确定性幂等键按 Profile/版本/规则隔离；存在需审批规则时 Profile 状态为 `PENDING_APPROVAL`，通过既有 `POST /api/v1/rules:approve` 审批后追溯视图实时反映为 `PUBLISHED`。`GET /api/v1/compliance/profiles/{profileId}:trace` 返回逐条款的模板、规则版本、checksum、发布状态与 `coverage`（含 `uncoveredClauses`）。
- 审计与追溯：控制面审计记录 `compliance.template.create`、`compliance.profile.create`、`compliance.profile.tailor`、`compliance.profile.publish`、`compliance.profile.rollback`（含条款计数、排除条款列表、规则 ID/版本、下发模式、审批编号与回滚原因），底层规则发布/审批/回滚审计由规则发布服务同步写入；标准条款与规则版本按 Profile 版本快照可追溯，报表/审计口径以发布时记录的 `renderedRules` 与实时规则发布状态为准。
- 存储配置：`COMPLIANCE_STORE`（默认 `postgres`，本地 demo/测试 profile 为 `memory`）。
- 本地验证：`cd control-plane && mvn -B test -Dtest=ComplianceSeedTest,ComplianceControllerIntegrationTest`（`ComplianceSeedTest` 校验 36 条款/模板、规则 ID 唯一与默认渲染 DSL 校验）、`mvn -B verify`、`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`；改动迁移时追加 `bash scripts/release/test-migrations.sh`。本地 Compose 重建后可用 ADMIN 身份经 `GET /api/v1/compliance/standards` 与创建/发布/追溯 Profile 冒烟。
- 边界：标准库仅做条款到规则模板映射、裁剪与版本化，不替代正式等保测评或法律意见；生产条款覆盖范围/裁剪评审、真实合规现场验证与正式测评归 M6-07/M6-08；裁剪排除仅影响后续 Profile 版本发布与追溯，已发布规则的下架/停用仍由规则治理 `POST /api/v1/rules:rollback` 按规则维度处理；门户管理页面与国际化归 M4-05，数据面检测引擎无需改动。

### 4.57 行为基线与模型治理（M4-02、FR-AI-01/02/03/04、§5.10/§9.3/§13.2）

- 架构边界：训练/推理算法服务与数据面解耦，不引入外部 ML 平台；训练为离线 CLI，在线推理为只读 HTTP 服务（`GET /api/v1/health`、`POST /api/v1/behavior/score`、`POST /api/v1/behavior/drift`），响应固定 `action=ALERT_ONLY`，不接受任何处置指令；行为异常仅通过告警中心生成 `BEHAVIOR_ANOMALY` 告警与审计，不产生自动阻断动作。
- 特性与模型（`algorithm/`）：行为特征版本 `behavior-v1` 共 14 维（切片字节总量、连接数、目的地址熵、协议占比、包大小均值/标准差、1h/24h 滚动均值与方差、缺失率），缺失按显式策略填充；模型为单隐层自编码器（权重 0.7）与孤立森林（权重 0.3）组合评分，贡献度取偏离最大的前 3 个特征；训练要求最小样本量，按时间顺序 80/20 切分训练/验证并输出模型卡（版本、特征版本、checksum、签名、指标与随机种子）；`train_model` 可复现同一输入得到相同 checksum。
- 模型产物与注册表：模型 JSON 产物包含完整参数与指标，checksum 为内容哈希，签名使用 HMAC-SHA256（`hmac-sha256:<hex>`），注册表拒绝覆盖已有版本并校验签名；支持设备组或百分比灰度、`CANARY`→`PRODUCTION` 发布、回滚到上一生产版本、PSI/KL 漂移记录与越界自动回滚（灰度越界回退灰度、生产存在上一版本时自动回滚，否则仅告警）。
- 控制面模型治理：迁移 V15（已同步 Helm）新增 `model_version`（元数据不可变，仅允许状态变更）、`model_routing`、`model_drift_record`（追加只读），三表均启用 `tenant_id`+`region_id` 行级安全；契约见 `contracts/openapi/models.yaml`；`GET /api/v1/models`、`GET /api/v1/models/{name}`、`GET /api/v1/models/{name}:routing?deviceGroup=` 需 `model:read`（VIEWER/OPERATOR/AUDITOR/ADMIN），`POST /api/v1/models`、`POST /api/v1/models/{name}:publish|rollback|drift` 需 `model:write`（仅 ADMIN）；审计记录 `model.register`、`model.publish`、`model.rollback`、`model.drift.record`。灰度发布必须提供 `deviceGroups` 或 `canaryPercent`（1–100），禁止对当前生产版本直接灰度；生产发布自动将旧生产版本置 `RETIRED`、旧灰度置 `CANDIDATE` 并记录 `previousProductionVersion`。
- 数据面行为监控：`internal/behavior` 仅从标准化事件提取脱敏摘要（设备类型/角色/区域分组、设备键与目的地址 SHA-256 哈希、字节数、协议），不发送明文 IP、MAC、用户名或 L3 字段；按设备分组缓冲批量送评分，缓冲超限丢弃最早样本并计数；算法服务超时（默认 100ms）、降级或无基线时降级为仅规则判定，异常只告警不阻断主链路，观察者异常被隔离不影响管道输出。配置：`BEHAVIOR_BASELINE_URL`（为空关闭）、`BEHAVIOR_MODEL_NAME`（默认 `behavior-baseline`）、`BEHAVIOR_TIMEOUT`（100ms）、`BEHAVIOR_BATCH_SIZE`（20）、`BEHAVIOR_FLUSH_INTERVAL`（30s）、`BEHAVIOR_MAX_BUFFERED_EVENTS`（500）；算法服务环境变量：`BEHAVIOR_REGISTRY_DIR`、`BEHAVIOR_MODEL_NAME`、`BEHAVIOR_SIGNING_KEY`、`BEHAVIOR_TIMEOUT_MS`。
- 部署编排（G-09）：Helm 新增 `role=algorithm` 基线 `deploy/helm/tcgp/values/region-algorithm.yaml`（Service/容器端口 8082，读写探针 `/api/v1/health`，`BEHAVIOR_REGISTRY_DIR=/var/lib/tcgp/algorithm/registry`、`BEHAVIOR_MODEL_NAME=behavior-baseline`、`BEHAVIOR_TIMEOUT_MS=100`，注册表 PVC `registry.existingClaim=tcgp-algorithm-registry`，签名密钥 `BEHAVIOR_SIGNING_KEY` 仅由 `existingSecret=tcgp-algorithm-secrets` 注入；生产缺失 Secret 或 PVC 渲染失败）；区域数据面 `region-data-plane.yaml` 默认配置 `BEHAVIOR_BASELINE_URL=http://tcgp-algorithm:8082`、`BEHAVIOR_TIMEOUT=100ms`、`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`，NetworkPolicy 放行同命名空间 8082；本地 Compose 新增 `algorithm` 服务（`127.0.0.1:18082 -> 8082`、`/api/v1/health` healthcheck）与一次性 `algorithm-train` 初始化服务（共享 `algorithm-registry` 卷，调用 trainer `--skip-existing --publish`），数据面依赖两者就绪。算法服务验签失败返回 `422 VAL_422`（fail-closed，不返回分数）；训练/推理均不含 L3 明文。
- 离线训练调度（G-09/FR-AI-02）：包装脚本 `scripts/algorithm/train-behavior-baseline.sh`（校验 `BEHAVIOR_REGISTRY_DIR`、`BEHAVIOR_SIGNING_KEY` 或 `BEHAVIOR_SIGNING_KEY_FILE`，调用 `python -m tcgp_algorithm.trainer` 并断言输出含 checksum、`hmac-sha256:` 签名与指标）。`trainer` 支持 `version` 缺省/0 自动递增（每日训练持续追加版本，历史版本不可覆盖）、`--skip-existing`（已有版本验签后幂等复用）、`--publish`（显式发布为 PRODUCTION，仅用于初始化/审批后的发布步骤）。Helm `region-algorithm.yaml` 默认启用每日 02:00 CronJob `tcgp-algorithm-training`（读取 ConfigMap `tcgp-algorithm-training` 的 `training-config.json`，同镜像/同 PVC/同 Secret，仅注册 CANDIDATE）；示例脱敏训练配置见 `algorithm/examples/behavior-training.json`。真实生产误报/召回与漂移指标仍归 M6-08。
- 模型存储配置：`MODEL_STORE`（默认 `postgres`，本地 demo/测试 profile 为 `memory`）。
- 本地验证：`cd algorithm && uv run ruff check . && uv run pytest`；`cd control-plane && mvn -B verify`；`cd data-plane && go test -race -count=1 ./internal/behavior/... ./internal/pipeline/... ./internal/config/... ./cmd/dataplane/...`；`helm lint deploy/helm/tcgp`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_algorithm_deploy.py`；`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`；改动迁移时追加 `bash scripts/release/test-migrations.sh`。在线推理冒烟：以 `BEHAVIOR_SIGNING_KEY` + `BEHAVIOR_REGISTRY_DIR` 运行 `bash scripts/algorithm/train-behavior-baseline.sh --input algorithm/examples/behavior-training.json --skip-existing --publish`，启动 `python -m tcgp_algorithm.service`，调用 `/api/v1/health` 与 `/api/v1/behavior/score` 确认返回 `action=ALERT_ONLY`；`scripts/release/test_algorithm_deploy.py` 已自动覆盖该启动/评分/签名校验链路。
- 边界：开发态验证特征/模型/注册表/灰度/回滚/漂移自动回滚、脱敏与只告警语义，不保证生产误报率目标（如 FPR、召回阈值）与真实流量漂移验收，相关指标与模型卡评审归 M6-08 生产级验收；外部模型平台、GPU 训练与真实数据回灌不在本仓库范围。

### 4.58 SLO、错误预算与发布冻结（M4-04、FR-OBS-02、NFR-AVL-01/03、系统设计 §11.3/§12.4）

- 记录规则与多窗口燃烧率：`deploy/observability/prometheus/recording.yml` 为检测时延（`ratio_5m/30m/1h/6h/3d/30d`）、处置成功率、接口可用性与区域同步滞后计算达标比例（`tcgp:slo_<id>:ratio_<window>`）；`alerts.yml` 新增 `tcgp-slo-burn` 组 12 条告警，按 1h/5m 快速燃烧（>14.4）、6h/30m 或 3d/6h 慢速燃烧（>6/>1）与 30d 错误预算耗尽联合判定；Grafana `TCGP 核心 SLO` 看板新增接口可用性错误预算、SLO 燃烧率告警数、其他 SLO 错误预算与多窗口燃烧率面板。
- 控制面 SLO 看板与评估：`GET /api/v1/slos` 从 Prometheus 读取上述记录规则并计算 30d 错误预算剩余与燃烧率（`slo:read`）；`POST /api/v1/slos:evaluate`（`slo:write`，仅 ADMIN）立即评估并更新冻结与告警，周期性评估器由 `SLO_EVALUATION_SCOPES`（`tenantId=regionId;...`，为空时不执行）与 `SLO_PROMETHEUS_URL` 配置。Prometheus 未配置/不可用时看板返回 `prometheusAvailable=false` / `NO_DATA`，不改变现有冻结状态；单个 SLO 无数据时标记 `NO_DATA`，不得伪造分数。
- 错误预算冻结：任一 SLO 30d 达标比例低于目标即耗尽，`POST /api/v1/slos:evaluate` 或周期评估自动置冻结 `source=SLO_ERROR_BUDGET`（写 `slo.freeze.activate` 审计），达到 10% 剩余额度滞回阈值后自动解除（`slo.freeze.release`）；冻结期间规则发布、配置发布与模型发布返回 `409 RELEASE_FROZEN` 并写 `release.freeze.blocked` 审计，回滚接口保持可用。紧急发布需同时满足 ADMIN 角色、`X-Emergency-Release: true` 与非空 `X-Change-Ticket` 变更单号，放行写 `release.freeze.override` 审计。ADMIN 可通过 `POST /api/v1/release-freeze` 手动冻结/解除（需原因与变更单，写 `slo.freeze.manual_activate` / `slo.freeze.manual_release`），状态按租户/区域写入 V16 `release_freeze_state` 并启用 RLS。
- SLO 告警接入统一告警中心：控制面评估器检出燃烧率/预算越界后调用区域数据面 `POST /api/v1/alerts:record`（仅 ADMIN 内部系统身份，固定 `PLATFORM` 来源，`SLO_BURN_RATE_FAST/SLOW` 与 `SLO_BUDGET_EXHAUSTED`），按 `slo:<id>:<kind>` 稳定去重键创建告警，条件恢复后按去重键自动恢复（`RESOLVED` + 审计 + 恢复通知）；消息仅含指标、窗口、规则与 `action=ALERT_ONLY`，不含设备明细或 L3 明文。
- 灾备演练与恢复手册：`bash scripts/release/disaster-recovery-drill.sh` 覆盖控制面重启、PostgreSQL 故障/恢复、控制面逻辑备份-恢复（RPO/RTO）、Kafka 与 Redis 故障恢复，产物 `.artifacts/dr-drill/`；步骤与边界见 [disaster-recovery.md](disaster-recovery.md)（§3.5.1 为本次开发态结果）。
- 配置：`SLO_STORE`（默认 `postgres`，demo/测试为 `memory`）、`SLO_PROMETHEUS_URL`（如 `http://prometheus:9090`）、`SLO_EVALUATION_SCOPES`、`SLO_WORKER_ENABLED`、`SLO_EVALUATION_INTERVAL_MS`；`docs/runbook.md` 迁移计数历史值为 19/36（M5 补口 V18/V19/V36 时点，当前以 `test-migrations.sh` 输出为准：控制面 24 / 数据面 38）。
- 本地验证：`cd control-plane && mvn -B test -Dtest=SloControllerIntegrationTest,PostgresSloFreezeStoreIntegrationTest,PrometheusSloMetricsSourceTest,ControllerOpenApiContractTest`；`cd data-plane && go test -race -count=1 ./internal/metrics/... ./internal/alerting/... ./cmd/dataplane/...`；`python3 -m unittest scripts/release/test_observability.py`；`bash scripts/release/test-migrations.sh`；`bash scripts/release/disaster-recovery-drill.sh`；`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`。
- 边界：开发态仅验证代码路径、记录规则、看板/告警联动、冻结闸门与本地恢复脚本；目标环境 APM/外部告警通道、真实流量下的 SLO 校准、主备自动切换与 `RTO ≤ 30min / RPO ≤ 5min` 达标验收归 M6-04/M6-06，不因本地结果降低门槛。

### 4.59 门户品牌、主题、文案、实时事件流与国际化（M4-05、FR-POR-02/03、NFR-I18N-01、系统设计 §5.12）

- 数据模型与迁移：控制面 V17（已同步 Helm）新增 `portal_config`，按 `tenant_id`+`region_id` 唯一并启用行级安全；保存品牌名称（1–64）、品牌标识（1–16）、主题主色/页头背景/侧栏背景（`#RRGGBB`）、默认语言（`zh-CN|en-US`）、默认时区（IANA 时区）、文案覆盖（仅允许 `app.title`/`login.title`/`login.subtitle`/`login.button`/`notice.banner`，单值 ≤200，拒绝 `<`/`>` 与控制字符）、通知模板覆盖（仅允许 `alert.subject/alert.body/action.subject/action.body/report.subject/report.body/digest.subject/digest.body`，单值 ≤500）、术语表覆盖（仅允许 `device/region/tenant/alert/enforcement/compliance_result/false_positive/policy/rule/config_version/model`，单值 ≤200）、单调递增 `version`、`updated_by/updated_at`；未配置时返回默认值 `version=0`。G-13 新增控制面 V23（已同步 Helm）为 `portal_config` 增加 `notification_templates`/`glossary` JSON 列并新增 `portal_config_version`（`DRAFT`/`PUBLISHED`/`SUPERSEDED`，配置快照、`source_version`、创建/发布人时间，租户/区域 RLS）。
- 接口与权限：契约见 `contracts/openapi/portal.yaml`；`GET /api/v1/portal/config`、`GET /api/v1/portal/config/versions`、`GET /api/v1/portal/config/versions/{version}` 需 `config:read`（所有内置角色）；`POST /api/v1/portal/config`、`POST /api/v1/portal/config:reset`（兼容既有即时保存/重置并生成已发布版本）、`POST /api/v1/portal/config:draft`（保存草稿，同内容重复保存幂等）、`POST /api/v1/portal/config:preview`（schema 校验并返回相对生效配置的差异字段，不持久化）、`POST /api/v1/portal/config/versions/{version}:publish`（发布草稿并切换生效配置）、`POST /api/v1/portal/config:rollback`（回滚到已发布历史版本并生成新版本）需 `config:write`（仅 ADMIN）并携带 `Idempotency-Key`（过滤器缓存 24h 重放，`Idempotency-Replayed: true`）；写操作写 `portal.config.update`/`portal.config.reset`/`portal.config.draft`/`portal.config.publish`/`portal.config.rollback` 审计（含变更字段、版本与回滚原因，不含 L3 明文）；非法主题色/语言/时区/文案/通知模板/术语表键或 HTML 注入、非法发布/回滚目标返回 422 `VAL_422`；按租户/区域隔离，跨租户/区域读写互不影响。
- 实时事件流：`GET /api/v1/bff/events`（SSE，`text/event-stream`，需 `alert:read`，按 `enforcement:read`/`node:read` 裁剪动作与节点事件）先推送 `ready`，随后每 2 秒增量推送当前租户/区域的告警、处置与节点状态摘要（`alert`/`action`/`node`，按事件 ID 去重，含 `tenantId`/`regionId`），上游不可用时推送 `degraded`；事件仅含标识、来源、类型、级别、状态、计数与版本等摘要，不包含 `message`、`deviceIdHash`、`commandId`、L3 明文或设备明细；授权失败即使客户端仅声明 `Accept: text/event-stream` 也返回 JSON 403 `AUTHZ_403`；采用 SSE 而非 WebSocket 的决策见 [ADR-0012](adr/0012-portal-realtime-sse.md)。
- 门户接入：`PortalAppearanceProvider` 按当前租户/区域读取配置并驱动 Ant Design 主题（主色/页头/侧栏）与 `zh-CN`/`en-US` 语言、IANA 时区格式化（UTC 存储、本地展示并标注时区偏移）；顶栏 `#locale-switch`/`#timezone-switch` 切换语言与时区（偏好保存在浏览器本地存储键 `tcgp.portal.locale`/`tcgp.portal.timezone`，不保存令牌或敏感数据），品牌名称、文案覆盖（含顶部提示条）与登录页标题/按钮即时生效；导航、面包屑、全部页面标题与系统设置门户面板随语言切换；`/settings` 新增“门户品牌、主题与文案”面板（管理员可保存/重置/保存草稿/预览修改/发布草稿/回滚历史版本并配置通知模板与术语表，只读角色禁用），保存/重置/草稿/发布/回滚后刷新配置、版本历史与审计记录。
- 实时推送与降级：`useRealtimeEvents` 解析 SSE 并按 `eventId` 去重、按当前租户/区域过滤陈旧事件；断线按 1s→2s→4s→8s→16s（上限 30s）指数退避重连，连续失败 3 次进入轮询降级（`polling`，每 15 秒刷新告警与处置查询）并继续尝试恢复 SSE；顶栏展示实时状态（连接中/已连接/重连中/轮询降级/未启用）。
- 配置：`PORTAL_STORE`（默认 `postgres`，demo/test/in-memory Profile 为 `memory`）。
- 本地验证：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（`PortalAppearancePanel.test.tsx` 覆盖保存/重置与草稿/预览/发布/回滚/通知模板/术语表）；`cd frontend && pnpm test:e2e:states`（含 axe 无障碍与门户语言/时区/配置面板用例）；`cd control-plane && mvn -B test -Dtest=PortalControllerIntegrationTest,PostgresPortalConfigStoreIntegrationTest,EventStreamControllerIntegrationTest,ControllerOpenApiContractTest`；`bash scripts/release/test-migrations.sh`（控制面迁移数 23）；`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`。
- 边界：开发态验证门户品牌/主题/文案配置、SSE 实时推送与断线降级、UTC/时区与中英文切换（门户外壳、导航、页面标题、登录页、系统设置门户面板、实时状态及可配置文案）；业务明细页面逐字段中英双语与 FR-POR-03/ADR-0012 SSE 等价性复核已于 #306 补齐并结案（见 §4.63）；生产环境门户验收、真实 IdP/浏览器兼容矩阵与外部门户评审归 M6-08。

### 4.60 成本模型与优化清单（M4-06、NFR-COST-01、系统设计 §10.1/§12.2）

- 模型与脚本：`scripts/release/cost_model.py` 读取参数化配置 `scripts/release/cost-model.default.json`，按系统设计 §10.1 公式计算 EPS_avg/EPS_peak、日增原始/压缩量与对象存储容量，按中心共享（一次）与区域（每区域）资源清单计算月/年基础成本，叠加 `reserveRatio`（默认 20%）容量预留后得到年化与单终端年化成本；支持 `--regions`/`--terminals-per-region`/`--reserve-ratio`/`--environment` 覆盖与 `--format json|markdown` 输出。
- 默认开发态口径（M4 参考假设，非目标环境报价）：资源规格取自系统设计 §10.1/§12.2（中心 BFF/治理各 3 副本、中心 PG 主备 8C32G+1TB、区域 Kafka 3 节点/TSDB 2 节点 8C32G+1TB、区域 PG 主备 8C32G+500GB、标准化与检测 8 副本 4C8G、区域对象存储按 30 天写入量等）；默认单价 100 CNY/vCPU·月、25 CNY/GiB 内存·月、1.2 CNY/GiB SSD·月、0.15 CNY/GiB 对象存储·月；默认负载 100,000 终端/区域、在线率 0.6、2000 事件/终端·小时、峰值 3 倍、事件 1KB、压缩比 5、对象保留 30 天。当前默认单区域 10 万终端结果为月基础 45,873.52 CNY、年预留 660,578.74 CNY、**单终端年化 6.61 CNY**（EPS_avg 33,333.33、EPS_peak 100,000、日增压缩后 549.32 GiB、对象存储 16,479.49 GiB），完整报告见 [cost-model.md](cost-model.md)。
- 分摊口径：中心共享资源按区域均摊、区域资源按区域直接归集；租户按 `tenants[].share`（合计必须为 1.0）分摊总年化成本；环境按 `environmentScales`（production=1.0、staging=0.25 沿用 §12.1 四分之一规模、development=0.1 为开发参考假设）归集；三类分摊均含预留余量且合计回到总年化成本。
- 优化清单：报告 §5 输出结构化优化清单（8 项），每项含容量/可用性/安全影响与回滚约束，状态分为 candidate/adopted/prohibited；含审计冷热分层（180 天热 + 3 年 WORM 不可缩短）、Kafka 保留/压缩、弹性副本与分区对齐、规则成本排序/超时/缓存、观测降采样、目标环境压测校准规格，以及禁止项（禁止以降低跨可用区副本/主备/备份、关闭审计或缩短 WORM、降低 L3 脱敏或将区域明细上送中心换成本）。
- 配置校验与测试：`python3 -m unittest scripts/release/test_cost_model.py`（公式与设计参数溯源、区域/租户/环境分摊、非法配置拒绝、优化清单护栏、文档同步、CLI 覆盖）；配置校验覆盖负单价、零终端、预留比例或在线率/峰值/压缩比越界、重复组件/租户、非法作用域、零资源组件、租户分摊合计不为 1、缺字段/非法状态与环境未定义。
- 本地验证：`python3 scripts/release/cost_model.py --format markdown`、`python3 scripts/release/cost_model.py --format json --regions 2 --terminals-per-region 50000 --reserve-ratio 0.15 --environment staging`、`python3 -m unittest scripts/release/test_cost_model.py`、`python3 scripts/check_docs.py`、`make verify-strict`。
- 边界：开发态仅提供参数化核算模型、分摊口径与优化清单，不采集目标环境真实账单/报价；目标环境真实成本数据核算、单终端年化成本目标评审与采购决策归 M6-08；`docs/cost-model.md` 由脚本生成，修改默认配置后需重新生成以保持文档同步（单测校验一致）。

### 4.61 10 万终端/50,000 EPS 开发态容量模型与合成负载基线（M4-01、NFR-PERF-01~05、系统设计 §10）

- 容量模型：`scripts/release/capacity_model.py` 读取 `scripts/release/capacity-model.default.json`，按系统设计 §10.1 计算 100,000 终端/区域、平均 33,333.33 EPS、3× 设计峰值 100,000 EPS 与 50,000 EPS 目标峰值下的分区、存储、连接池、数据面流水线 CPU 余量、瓶颈定位与灵敏度；报告由脚本生成至 [capacity-model-m4.md](capacity-model-m4.md)（单测校验文档与输出一致）。支持 `--terminals-per-region`、`--peak-eps`、`--reserve-ratio` 覆盖与 `--format json|markdown`。
- 默认模型结论（20% 余量）：分区按写带宽 12 / 消费并行 60 / 最小 64 取 64（扩容目标 128），承载峰值 128,000 EPS（扩容后 256,000 EPS），相对 10 万终端 ×3 峰值余量 28.0%；Kafka 保留 3 天 ×3 副本需 5,932.62 GiB（现有 3×1TB=3,072 GiB，瓶颈，需单节点 ≥2TB 或等效分层存储）；对象存储 30 天需 19,775.39 GiB（约 19.3 TiB，按容量规划）；PG 热数据按 2,048 B/事件、1 天需 6,591.80 GiB（现有 500 GiB，仅约 1.82 小时热数据，瓶颈，需 TTL/分区归档到对象存储或时序库并校准保留窗口）；连接池按 18 副本 ×20 +20 运维预留 =380 连接、推荐 `max_connections` 475（现有 100，瓶颈，需 PgBouncer 或调大上限并复核内存约 3.71 GiB）；数据面流水线规划 46 vCPU，目标 50,000 EPS 需 30 vCPU（含余量，利用率 54.4%、余量 34.8%，标准化/检测 4 副本，满足），10 万终端 ×3 峰值 100,000 EPS 需 60 vCPU（瓶颈，标准化/检测需扩容至 12 副本）。全部瓶颈项标注缓解措施并移交 M6-05。
- 可配置合成负载：`tests/e2e/m3_load.py` 新增 `--rate-eps`（稳态总 EPS；须覆盖全部终端）并与 `--devices`/`--syslog-devices`/`--steady-ms`/`--burst-ms`/`--burst-multiplier`/`--soak-cycles` 组合；`scripts/release/perf-m3-baseline.sh` 支持 `M3_DEVICES`、`M3_RATE_EPS`、`M3_STEADY_MS`、`M3_BURST_MS`、`M3_BURST_MULTIPLIER`、`M3_SOAK_CYCLES`、`M3_TIMEOUT_SECONDS` 等环境变量，输出逐事件明细、P50/P95/P99、错误率、成功率、Outbox 积压与排空时间、资源采样与 API 读时延；默认参数保持 M3-09 的 10,000 终端/600s/3× 突发口径。
- 开发态短时验证：在干净代码基线 `d5fef1b`（`worktree_dirty=0`、`worktree_hash=e3b0c44298fc1c14`）上完成两次可配置短时运行（原始产物 `.artifacts/perf-m4-baseline/`、`.artifacts/perf-m4-probe/`，未纳入 Git）：① 基线（1000 终端、20 EPS 稳态 60s + 2× 突发 10s，共 1600 事件/1000 唯一动作）PASS：检测 P95 354.063ms/P99 438.705ms、处置 P95 2027.551ms、API 读 P95 7.42/13.009ms、成功率 1.0、错误率 0、Outbox 峰值积压 11/排空 909ms；② 速率探测（2000 终端、100 EPS 稳态 30s + 3× 突发 10s，共 6000 事件/2000 唯一动作）正确性/API/积压排空正常但延迟门槛 FAIL：检测 P95 32,682ms/P99 35,522ms、处置 P95 64,002ms，定位为本地单机 PostgreSQL CPU 354.74% 与 Kafka 203.26% 饱和（规则评估管道 P95 25.011ms 未饱和），已按未达标项移交 M6-05，不在 M4 宣称达标。完整命令、环境与数据见 [perf-m4-baseline.md](perf-m4-baseline.md)，开发态结果不外推为目标环境验证。
- 本地验证：`python3 -m unittest scripts/release/test_capacity_model.py`、`python3 scripts/release/capacity_model.py --format markdown`、`bash scripts/release/perf-m3-baseline.sh`（或按 `M3_*` 参数短时验证）、`python3 scripts/check_docs.py`、`make verify-strict`。
- 边界：本模型与本地短时验证仅用于 M4 开发态容量规划、瓶颈定位与 M6 移交输入；不得外推为 100,000 终端/50,000 EPS 已在目标环境验证或作为硬件采购承诺；目标环境真实压测、参数校准与 NFR-PERF-01~05 达标验收归 M6-05。

### 4.62 门户态势总览与模型治理页面（#317，FR-POR-01、FR-AI-02/03/04、系统设计 §5.12/§5.10）

为对齐系统设计 §5.12 页面清单与 FR-POR-01 的“全球态势/模型”页面要求，门户新增两个独立路由，均只调用控制面 BFF `/api/v1/**` 并沿用现有权限、脱敏、五态与 axe/Playwright 回归：

- **态势总览 `/overview`**（`nav.overview` / `page.overview`）：
  - 四项 KPI：合规率（`/api/v1/reports/compliance` 的 `summary.complianceRate`）、在线终端（`/api/v1/devices?status=ONLINE` 分页 `total`）、未闭环告警（`summary.alertOpen`）与处置成功率（`summary.enforcementRate`）。
  - 地理分布：`/api/v1/reports/regions` 的区域聚合快照表（非 ADMIN 仅返回当前会话区域快照 `scope=CURRENT_REGION`；ADMIN 返回同租户区域快照 `scope=TENANT`），展示区域名称（来自门户区域目录）、合规率、设备数、未闭环告警与快照时间。
  - 设备类型分布：基于 `/api/v1/devices` 单页最多 200 条设备画像样本聚合 `deviceType` 计数与占比；超过样本上限时在页面明确标注样本数与设备总数。
  - 合规趋势：复用 `/api/v1/reports/compliance` 按近 7 个 24 小时滚动窗口查询 `from`/`to`/`timezone`（写入 `report.compliance.query` 审计）并展示窗口合规率/PASS/FAIL/检测总数。
  - 实时告警流：读取 `/api/v1/alerts` 最近告警列表，查询键前缀为 `["alerts"]`，由门户 SSE `/api/v1/bff/events` 或断线轮询降级触发 TanStack Query 失效刷新；提供“查看全部告警”入口。
  - 不展示主机名、IP、MAC 或设备明细；任一辅助模块失败时展示“部分态势模块加载失败”并保留已成功模块；`report:read` 缺失显示解释页。
- **模型治理 `/models`**（`nav.models` / `page.models`）：
  - 读权限 `model:read` 已同步到前端角色目录（VIEWER/OPERATOR/AUDITOR/ADMIN），写权限 `model:write` 仅 ADMIN；与后端 `Role` 映射一致。
  - 列表读取 `GET /api/v1/models`（分页摘要：生产/上一稳定/灰度版本、灰度设备组/比例、版本数）；详情读取 `GET /api/v1/models/{name}`（版本列表、路由、漂移记录）；详情加载失败时保留列表并提示重试（部分失败态）。
  - 管理操作（仅 ADMIN）：注册 `POST /api/v1/models`（模型名称、版本、分组键、特征版本、64 位十六进制校验和、签名、负责人、可选 JSON 指标）、灰度/生产发布 `POST /api/v1/models/{name}:publish`、回滚 `POST /api/v1/models/{name}:rollback`、漂移记录 `POST /api/v1/models/{name}:drift`（PSI/KL 与可选阈值/特征版本）与只读路由解析 `GET /api/v1/models/{name}:routing?deviceGroup=...`；所有写请求携带 `Idempotency-Key`（OIDC 模式同时携带双提交 CSRF 令牌），成功提示附模型治理审计查询入口。
  - 页面明确模型治理边界：仅展示元数据/脱敏指标与漂移摘要，不存训练明细与 L3 明文；漂移越界按后端语义告警或回滚模型版本，不直接阻断终端；发布/回滚受发布冻结约束。
- **本地验证**：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（新增态势总览与模型治理页单测）；`cd frontend && pnpm test:e2e:states`（新增 `/overview`、`/models` 五态与 axe 扫描及 `tests/web/ops/m5-pages.spec.ts` 角色/请求/脱敏回归）；`make verify-strict`、`python3 scripts/check_docs.py`。
- **边界**：本页为开发态运营增强页面，不新增/修改 `contracts/**` 与后端接口；合规趋势与设备类型分布采用现有 BFF/报表接口在页侧组合的明示口径（7 个 24h 窗口与最多 200 条设备样本），目标环境大数据量趋势/分布聚合如需要由后续接口演进评估；业务明细逐字段中英双语仍按 #306 单独跟踪。

### 4.63 门户业务明细中英双语与 FR-POR-03 SSE 等价性复核（#306、FR-POR-02/03、NFR-I18N-01、ADR-0012）

- **业务明细双语接入**：
  - 新增业务文案翻译入口 `frontend/src/shared/portal/text.ts`（`tr(source, values)`、`localized(value)`、`setActiveLocale(locale)`）与英文词典 `frontend/src/shared/portal/messages-en.ts`（以稳定中文源文案为 key，M5 补口后覆盖 1959 条页面/弹窗/表格/错误提示/枚举标签文案，术语口径：region/alert/enforcement/policy/compliance result/false positive/device/masked；`i18n.test.ts` 另扫描源码全部 `tr("...")` key 覆盖）。
  - 默认 `zh-CN` 直接返回中文源文案（现有中文测试与门禁行为不变）；切换 `en-US` 时由 `AppearanceContext` 同步 `activeLocale`，组件渲染与事件处理中的 `tr` 立即读取英文词典；模块级标签映射与筛选项通过 `localized()` 只读代理按当前 locale 动态翻译，避免初始化固化为中文。
  - 页面业务明细（设备/告警/策略/名单/规则/审计/报表/配置/数据源/自治对账/用户权限/系统设置/运行验证/态势总览/模型治理/联邦聚合/检测结果/处置状态/登录页与共享五态组件）的表格列头、筛选条件、弹窗、详情字段、行内按钮、错误提示与状态标签均通过 `tr`/`localized` 接入词典；API 返回的业务数据（如设备主机名脱敏值、告警标题、租户/区域名称）保持原样不翻译。
  - 模板占位符统一为 `__p0__` 形式并由 `tr` 插值，保留首尾空白以兼容 JSX 文本拼接；`i18n.test.ts` 校验英文词典无中文残留、占位符与源文案一致；`BusinessI18n.test.tsx` 覆盖主要业务页面切换英文后的表格/按钮文案；Playwright 门户定制用例扩展英文业务明细与切回中文断言，并新增英文态势总览 axe 扫描。
- **FR-POR-03 / ADR-0012 SSE 等价性结论**：按 [ADR-0012](adr/0012-portal-realtime-sse.md) “M5-05 / #306 等价性复核结论”：SSE 已等价覆盖告警/处置/节点三类单向事件、eventId 去重、按租户/区域过滤、1s–30s 指数退避重连与连续 3 次失败轮询降级；当前无双向浏览器实时命令需求，保留 SSE 选型并关闭设计“WebSocket”文字差异受控偏差，不升级双通道；目标环境代理长连接/心跳现场联调仍归 M6-08。
- **本地验证**：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（#306 收尾时点历史值 157 tests，含 i18n 词典完整性、源码 key 扫描与业务页面双语回归；当前以 `pnpm test` 输出为准）；`cd frontend && pnpm test:e2e:states -- --workers=2`（含门户英文业务明细与英文 axe 用例）；`make verify-strict`、`python3 scripts/check_docs.py`。
- **边界**：本次仅覆盖门户前端静态 UI 文案与既有 BFF/SSE 接口，不改后端/契约/数据库；英文译文以开发态人工校对稿维护，后续新增页面文案需同步向 `messages-en.ts` 补充 key 并保持 `i18n.test.ts` 校验通过；真实企业 IdP 语言偏好与浏览器兼容矩阵归 M6-08。

### 4.64 M5 逐条符合性缺口补齐（FR-POL-05/FR-ALT-03/FR-DET-03/FR-GOV-05/FR-AUD-01/#306 边缘，ADR-0013）

> 本节记录 M5-05/M5-06 逐条符合性复核发现并补齐的开发态能力；目标环境/外部资源与真实多厂商设备/企业 IdP/KMS/WORM/APM 仍归 M6，不在本节宣称生产验收。

- **FR-POL-05 自动拉黑链路**：
  - 数据面新增 `internal/autoblock`，数据流为检测结果/行为异常告警 → `autoblock.Service` → `lists.Service.AutoBlockEntry`（UPSERT 写入指定名单并设置 `ExpireAt`、`Source=AUTO_BLOCK`；默认小时级 TTL 可配置）；写区域审计 `list.entries.auto_block`（只记 counts/source/version，不落 L3 明文值）。
  - 配置 `AUTO_BLOCK_ENABLED=false` 为默认总开关；启用后须提供 `AUTO_BLOCK_LIST_ID`，`AUTO_BLOCK_FIELD=ip|mac`，`AUTO_BLOCK_TTL`（1m–30d）。检测结果 FAIL 且规则 ID 命中 `AUTO_BLOCK_THREAT_RULES` 逗号前缀归类为 `THREAT`（IDS/威胁检测），其余合规失败在 `AUTO_BLOCK_COMPLIANCE=true` 时归类为 `COMPLIANCE`；人工/API 触发继续经名单导入/解封 API。
  - **FR-AI-04 冲突消解**：行为异常触发默认关闭（`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`），即使总开关开启也只在显式开启该配置时由行为异常告警写入名单；默认保持“模型异常仅告警不自动阻断”，见 [ADR-0013](adr/0013-m5-requirements-closure.md)。
  - 动态解封沿用误报复核/名单解封与关联告警自动关闭链路（§4.27）。
- **FR-ALT-03 可配置告警抑制规则**：
  - V36 迁移新增 `alert_suppression_rule`（租户+区域 FORCE RLS）与 `alert.action_type`（来自处置动作表，支持动作维度匹配/展示）。
  - 接口 `GET /api/v1/alert-suppression-rules`、`POST /api/v1/alert-suppression-rules`、`DELETE /api/v1/alert-suppression-rules/{suppressionId}`（需 `alert:read`/`alert:write`，写控制面 `alert.suppression_rule.create/delete` 审计）；规则至少选择设备摘要 `deviceIdHash`、规则 ID `ruleId`、动作类型 `actionType` 之一，可选 `sources/levels/kinds/enabled/startsAt/endsAt/note`。
  - 数据面在告警记录与审计完成后评估活跃规则，命中时仅设置 `SuppressNotification=true` 并在审计 detail 写 `suppressed_by`，保留告警记录/事件与通知降级；规则查询失败按 fail-open 保持原通知行为，避免漏报。门户 `/alerts` 增补抑制规则列表、创建与删除表单（双语词典同步）。
- **FR-DET-03 规则函数库补齐**：
  - `contracts/rules/rule-dsl.v1.schema.json` 与双端校验器/编译器新增算子 `ip_in_range`（与 `cidr` 同义，仅 IP 字段）与 `mac_oui`（仅 MAC 字段，归一化后比较前 6 位），新增相对时间值对象 `{"fn":"now"|"today"|"ago","timezone":"IANA","duration":"24h"}`（仅 DATETIME 字段）。
  - 参考时刻取 `event.timestamp`（缺失回退当前 UTC）；`today` 返回指定 IANA 时区（默认 UTC）当日 00:00 的瞬时；`ago` 为参考时刻减 duration；Go 编译内置 `time/tzdata`，非法属性/时区/时长在编译/校验期拒绝。控制面 `RuleDslValidator`/`RuleCompiler` 与数据面 `detection` 语义一致，测试覆盖相对时间与函数别名。
- **FR-GOV-05 策略版本化/回滚/灰度/定时与对账**：
  - 控制面 V18：`policy` 增加 `rollout_mode`（FULL/INCREMENTAL/CANARY/SCHEDULED）与 `canary_percent`（CANARY/INCREMENTAL 必填 1-100，其余禁止）；新增不可变 `policy_version`（保存/绑定/回滚自动写快照，租户 RLS）与 `policy_region_state`（区域实际版本，租户+区域 RLS）。
  - 新接口：`GET /api/v1/policies/{policyId}/versions`、`POST /api/v1/policies/{policyId}/rollback`（生成新版本并写 `policy.rollback` 审计）、`GET /api/v1/policies:diff`（期望版本 vs 区域实际版本）、`POST /api/v1/policies:ack`（数据面上报实际生效策略版本，写 `policy.ack` 审计）。SCHEDULED 模式要求绑定设置 `effectiveFrom`。
  - 数据面 `rulesync` 下发 `rolloutMode`/`canaryPercent`，策略按 `policyId + deviceIdHash` 稳定分桶；同步成功后按幂等键调用 `AckPolicies` 并在 actual 快照记录策略版本，ACK 失败仅日志重试不阻塞规则同步；策略校验失败保留上一已生效策略。
  - 门户 `/policies` 增加发布模式/灰度比例/定时生效时间字段、版本历史与回滚按钮、区域对账列表（基于 `policies:diff`）。
- **FR-AUD-01 操作审计会话与变更字段**：
  - 控制面 V19 为 `audit_record`/`audit_pending_event` 增加 `session_id`（派生会话指纹，不落原始 Cookie 令牌）与 `changed_fields`（结构化变更字段，逗号分隔）；`TenantContext` 增加会话字段：OIDC/break-glass 记录 `SHA-256(sessionId)` 前 16 位 `sess-...`，API Key 为空，受信任请求头开发模式接受 `X-Session-Id`；请求处理期间经 `AuditRequestContext` MDC 透传。
  - `changedFields` 由 `key=value;...` 前后快照自动推导差异字段，非结构化快照变化回落为 `state`；审计查询/导出/门户 `/audit` 详情展示“变更字段/会话”。
  - 哈希链规范序列化仅在新增字段非空时追加（长度前缀），V2 存量记录哈希保持有效；新记录写入新增字段后篡改/剥离字段会导致哈希不匹配；待补写队列重放同步恢复字段。
- **#306 边缘 i18n 与覆盖测试**：`App.tsx` 加载/404 文案、`AppearanceContext` 默认品牌与新增业务文案接入 `tr()`/`messages-en.ts`；`i18n.test.ts` 新增源码 `tr("...")` key 全量扫描（Vite raw glob），确保业务文案 key 与英文词典一致。
- **验证命令**：`make verify-strict`、`make contract-check`、`helm lint deploy/helm/*`、`bash scripts/release/test-migrations.sh`（19/36 为 M5 补口时点历史值，当前以脚本输出为准）、`python3 scripts/check_docs.py`；定向：`cd data-plane && go test -race ./internal/autoblock/... ./internal/alerting/... ./internal/detection/... ./internal/rulesync/... ./internal/lists/...`、`cd control-plane && mvn -B -Dtest=RuleDslValidatorTest,RuleCompilerTest,PolicyControllerIntegrationTest,AuditOperationFieldsFrAud01Test test`、`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm test:e2e:states -- --workers=2`。

### 4.65 M5 设计符合性审计缺口补齐（G-01～G-17，ADR-0013/0014）

> 对应 `.trae/specs/audit-current-design-gaps/spec.md`、tasks.md 与 checklist.md；仅登记开发/测试环境代码、迁移、契约、页面、测试与文档证据，目标环境/真实设备/外部 IdP/KMS/WORM/APM/NAC/容量等强依赖外部条件项继续由 `docs/milestone-6-issues.md` §8 承接 M6，不在本节宣称生产验收通过。

- **数据域与授权（G-01/G-14）**：控制面 `TenantContext`/`TenantContextFilter` 支持受信任 `X-Device-Groups` 与 OIDC `device_groups`（空/`*` 不限），`AuthorizationService` 与设备/检测结果/告警/处置控制器强制设备组过滤与对象授权，跨组返回 403 并写 DENY 审计；数据面 query/alerting/enforcement/detection 查询下推设备组，`compliance_result`/`device`/`action`/`alert` 新增 `device_group`（V38 及 Helm 副本，`test-migrations.sh` 断言列存在）；无设备组限制主体保持兼容。角色维持内置 4 类 + IdP 组映射，受控偏差见 [ADR-0014](adr/0014-builtin-roles-idp-mapping.md)。验证：`TenantIsolationIntegrationTest`/`DataPlaneClientTest`/`GroupRoleMapperTest`、`go test -race ./internal/query/... ./internal/alerting/... ./internal/enforcement/... ./internal/detection/...`。
- **规则/配置/审计（G-02/G-03/G-04/G-05）**：规则显式停用 `POST /api/v1/rules:disable`（V20、`rule.release.disable` 审计）且数据面停用后不评估并 ACK；配置 INCREMENTAL/CANARY 1–100、V22 `config_region_state`、`POST /api/v1/configs:ack` 与 `GET /api/v1/configs:diff`、`config.ack` 审计，数据面 `rulesync` 稳定分桶灰度/设备组作用域/ACK 灰度摘要与签名去重；检测评估写区域审计链（`detection/audit.go`，不落 L3 明文、有界重试不阻塞主链）；审计查询支持 `decision` 结果与模糊组合过滤、V21 索引、游标分页、导出与门户 `/audit` 筛选一致。验证：`RuleReleaseControllerIntegrationTest`、`ConfigVersionControllerIntegrationTest`、`AuditChainIntegrationTest`、`go test -race ./internal/rulesync/... ./internal/detection/...`、`pnpm test`（`AuditQueryPage.test.tsx`）。
- **联邦下钻与准入/设备适配（G-06/G-07/G-08/G-12）**：区域设备级下钻 `POST /api/v1/federation/devices`（数据面 RLS 只读事务、SQL 下推、`DISTINCT ON` 最新结果、L3 内存解密后脱敏、字段白名单 403、游标分页、5s 超时 504；中心仅代理不落明细并写 `federation.devices` 审计）；门户 `/federation` 脱敏表格与游标下一页；`ENFORCEMENT_ADAPTER=vrp` 运行时装配/审计 fail-closed 与设备执行适配器注册表（新增厂商不改编排核心）；`ADMISSION_MODE=live` 外部 NAC 适配不可用/拒绝 fail-closed，模拟器仅 simulator 模式；真机矩阵 #319 与现网 NAC 联调仍归 M6-07。验证：`go test -race ./internal/federation/... ./internal/enforcement/... ./internal/admission/...`、`FederationControllerIntegrationTest`、`FederationPage.test.tsx`。
- **算法部署与训练（G-09）**：Helm `role=algorithm`/`region-algorithm.yaml`（8082、`/api/v1/health` 读写探针、PVC 注册表、`existingSecret` 签名密钥、每日 02:00 训练 CronJob）、Compose `algorithm`/`algorithm-train`、`scripts/algorithm/train-behavior-baseline.sh`、`algorithm/examples/behavior-training.json`；数据面 `region-data-plane.yaml` 默认 `BEHAVIOR_BASELINE_URL=http://tcgp-algorithm:8082`、`BEHAVIOR_TIMEOUT=100ms`、`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`；训练自动版本/幂等/发布与算法服务验签失败 422 fail-closed。详见 §4.57。验证：`uv run ruff check . && uv run pytest`、`test_helm.py`、`test_algorithm_deploy.py`、`go test ./internal/behavior/... ./internal/config/...`。
- **合规标准、门户与安全门禁（G-10/G-11/G-13/G-15/G-16/G-17）**：合规标准库扩充至 3 标准各 12 条共 36 条款/模板（`ComplianceSeedTest`，详见 §4.56）；TLS 最低版本按更严格者加固、生产 Helm 强制 Ingress TLS/内部 mTLS 且禁止关闭校验（`test_helm.py` 反例）；门户 V23 版本流草稿/预览/发布/回滚 + 通知模板/术语表 + `portal.config.draft`/`publish`/`rollback` 审计与幂等 + `/settings` 版本历史（详见 §4.59）；高危漏洞 7 天 SLA 工作流 `vulnerability-sla.yml`/`scripts/security/`（`test_vuln_sla.py`）；`check_pr.py` 强制迁移回滚方案/前向兼容声明（`test_check_pr.py`）；WORM 归档默认 `COMPLIANCE` 且禁止 bypass（`go test ./internal/auditarchive/...`）。迁移控制面新增 V20–V23、数据面 V37–V38（G-01～G-17 收尾时点历史值 23/38；G2-25 新增 V24 后当前为 24/38，以 `test-migrations.sh` 输出为准），Helm 副本同步。
- **契约/迁移/前端联动**：OpenAPI 变更（devices/compliance-results/actions/alerts/configs/federation/portal/audit/rules）后已重新生成前端类型；Helm 迁移副本与 `test_helm.py`/`test-migrations.sh` 同步；`helm lint deploy/helm/tcgp`、`python3 scripts/check_docs.py`、`make contract-check STRICT=1`、`make verify-strict` 为提交前门禁。
- **漏洞 SLA 与回滚门禁操作（G-15/G-16）**：漏洞 SLA 采用 `scripts/security/vuln_sla.py`（输入 Trivy JSON / Dependabot alerts / 归一化 JSON，状态文件记录首次发现日，开放 HIGH/CRITICAL 超过 7 天返回非零退出码并输出 `OVERDUE:` 报告）；CI 定时任务 `.github/workflows/vulnerability-sla.yml` 每日采集 Dependabot 开放高危/严重告警并上传报告，超期即 job 失败形成告警与发布阻断信号；工作流必须声明 `permissions: vulnerability-alerts: read`（`security-events: read` 仅覆盖代码扫描，无法读取 Dependabot alerts API）；本地/发布前可执行
  ```bash
  python3 scripts/security/vuln_sla.py --input .artifacts/security/dependabot-alerts.json \
    --state .artifacts/security/vuln-sla-state.json --report .artifacts/security/vuln-sla-report.json
  ```
  生产漏洞运营数据采集与发布审批阻断记录归 M6-09。变更回滚：`scripts/check_pr.py` 强制 PR 描述包含非空“回滚方案”且写明回滚步骤或前向兼容声明，改动 `db/migration|migrations` 时额外要求可执行回滚脚本或明确前向兼容声明；本仓库迁移保持 forward-only（无破坏性 down），通过应用版本切换/发布状态回滚与新版本前向迁移恢复，`scripts/release/recovery-drill.sh` 校验迁移目录不含 undo/down/rollback 脚本并输出不可逆声明；目标环境回滚演练归 M6-06/M6-09。
- **外部强依赖（未在开发态宣称完成）**：真实多厂商设备/设备实验室（#319/M6-07）、现网 NAC/RADIUS/DHCP/802.1X（M6-07）、企业 IdP/AD 与外部 KMS/Vault/PKI（M6-03）、真实 WORM 桶与留存合规（M6-07）、APM/SLO 长窗口与外部通知渠道（M6-04）、目标容量/性能/HA/72h 灾备（#307/M6-05/M6-06）、生产漏洞数据/现场回滚演练/正式发布门禁（M6-09）与正式等保测评（M6-07/M6-08）保持 blocked 并移交 [M6 Issue 清单](milestone-6-issues.md) §8。


### 4.66 v0.9.0 发布与开发态收尾（#338）

> 记录 2026-12-26 Release v0.9.0 发布审批与开发态收尾（文档基线同步 + 本地 staging `main@8a2c383` 复验）；仅开发/测试环境与发布流水线证据，不等同于生产环境验收，M6 仍为 planned 且受外部依赖阻塞。

- **Release v0.9.0**：[发布流水线 run 51898805896](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51898805896) 全部成功（2026-12-26 13:12:53 CST）；`prod` Environment 审批人 `pinglife80`，审批通过时间 2026-12-26 13:01:32 CST；Release [v0.9.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.9.0) 7 个资产齐全（`release-digests.txt`、4 份 SPDX-2.3 SBOM、Chart `tcgp-0.9.0.tgz`、前端包 `tcgp-frontend-v0.9.0.tar.gz`）；`verify-release.sh v0.9.0` PASS（4 个镜像 digest 固定且与 Release Notes 一致、cosign 签名/SBOM 证明与多架构校验通过）。固定 digest 见 `docs/m5-acceptance.md` §9.2 与 Release 资产 `release-digests.txt`。
- **代码与文档基线**：G-01～G-17 内部缺口随 PR #335（Issue #334）合并，Dependabot 批处理 PR #337（Issue #336）合并；当前应用代码基线 `main@8a2c383`；README、`docs/roadmap.md`、`docs/m5-acceptance.md`、`docs/m5-traceability.md`、`docs/milestone-5-issues.md` 与 `docs/staging-k3s.md` §13 已同步开发态收尾记录，M5 验收历史基线 `main@8596d5d` 与 76 条符合 / 5 条部分符合口径不变。
- **本地 K3s staging 复验**：在 `main@8a2c383` 本地构建 control-plane/data-plane/frontend（本地 staging 使用 `VITE_AUTH_MODE=dev-headers`）并推送本地 registry，以不可变 digest 升级 `tcgp-staging`：控制面 17→23（V18–V23）、数据面 35→38（V36–V38），同 digest 重复升级迁移 Job 输出 `Successfully validated 23/38 migrations` 与 `Schema "public" is up to date. No migration necessary.`；`deploy-staging.sh` 四类 smoke 全部 PASS（`DEPLOY_RC=0`：主链、授权、Web 旅程 6 + 五态/axe 101、控制面/数据面 Pod 重启恢复），`test-migrations.sh` 空库/重复迁移 23/38 PASS；证据见 `docs/staging-k3s.md` §13 与 `.artifacts/staging-wrapup/`（仓库忽略）。
- **本地端口注意**：本地 `tcgp-dev` Compose 栈默认占用 `127.0.0.1:18080–18082`；若同时运行 staging 复验，应先停止该栈或显式设置空闲端口 `CONTROL_BASE`/`DATA_BASE`/`WEB_BASE_URL`（如 `28080–28082`），否则 `deploy-staging.sh` 的自动 port-forward 会被占用且 smoke 会请求到错误控制面。
- **门禁命令**：`make verify-strict`、`python3 scripts/check_docs.py`、`helm lint deploy/helm/*`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_algorithm_deploy.py scripts/release/test_k3s_single.py scripts/release/test_release_scripts.py scripts/release/test_compose_prod.py scripts/release/test_release_workflow.py`、`bash scripts/release/test-migrations.sh`（23/38）。


## 5. 故障处置

> 事件管理、告警 Runbook 索引见 §9.6、§9.7 与附录 A。

| 现象 | 首查 | 处置 |
|---|---|---|
| 区域离线 | 节点心跳、网络链路 | M3-02 开发态已提供本地缓存/缓冲/对账/连续失败告警与本地 72 小时确定性演练（§4.3）；目标环境 72 小时断网与恢复后 5 分钟对账现场演练纳入 M6 生产级验收，生产现场仍不得宣称 SLA 就绪 |
| Kafka 积压 | 消费位点、分区倾斜、下游时延 | 扩容消费者或限流上游，禁止直接重置位点 |
| 处置不生效 | 回读结果、设备可达性、适配器日志 | 触发补偿回滚并升级告警，禁止重复下发同一 `command_id` |
| 中心不可达 | 控制面健康、数据库连接 | M3-02 开发态按最后已知缓存继续运行并本地缓冲、恢复后按版本对账与冲突人工确认（§4.3）；目标环境自动降级/补传/审计链跨域完整性现场验收纳入 M6 生产级验收；禁止手工修改本地策略 |
| 自动处置异常需紧急停止 | 当前自动处置风险、误阻断范围 | 由 ADMIN（全局）或 OPERATOR（当前区域/设备组）经 `POST /api/v1/control/emergency-stop` 启用急停（需审批编号与第二复核人，见 §4.12）；数据面 10 秒内停止自动处置，应急结束后解除并核对审计 |
| 审计链断裂 | 链域与序号连续性 | 立即冻结相关审计写入，按规范重建并记录事件 |

### 5.1 SLO 告警处置与静默

告警入口：Prometheus `http://localhost:19090/alerts`、Alertmanager `http://localhost:19093`、Grafana `http://localhost:13000`。规则文件 `deploy/observability/prometheus/alerts.yml`，每条告警均需按下表动作处置。

| 告警 | 触发条件 | 级别 | 处置 |
|---|---|---|---|
| `DataPlaneDown` | `up{job="data-plane"} == 0` 持续 2 分钟 | critical | 查看容器状态与日志，恢复后确认 `up=1` 且 `/api/v1/health` 为 UP |
| `ControlPlaneDown` | 控制面抓取失败持续 2 分钟 | critical | 检查控制面健康、数据库连接与规则下发链路 |
| `ApiAvailabilityDegraded` / `ApiAvailabilityCritical` | 5 分钟可用性低于 99.9% / 99.5% | warning / critical | 先查 `up` 与错误率，再按 §4 回滚最近变更 |
| `DetectionLatencyP95Warning` / `Critical` | 检测 P95 > 5s / > 10s | warning / critical | 检查规则复杂度与下游写入，必要时按 §4.1 回滚规则 |
| `EnforcementSuccessRateWarning` / `Critical` | 近 5 分钟处置成功率 < 99% / < 95% | warning / critical | 检查回读结果与设备可达性，触发补偿回滚，禁止重复下发同一 `command_id` |
| `RegionSyncLagWarning` / `Critical` | `tcgp_reconciliation_diff > 0` 持续 5 / 30 分钟 | warning / critical | 检查区域在线状态与 ACK，按期望版本重推，30 分钟未收敛升级 |
| `Slo*FastBurn` / `Slo*SlowBurn` | 检测时延/处置成功率/接口可用性/区域同步 1h+5m 燃烧率 >14.4，或 6h+30m 燃烧率 >6，或 3d+6h 燃烧率 >1 | critical / warning | 按对应指标定位并优先恢复可靠性；`POST /api/v1/slos:evaluate` 刷新错误预算，必要时按 §4 回滚最近变更；`Slo*BudgetExhausted` 时进入发布冻结 |
| `Slo*BudgetExhausted` | 30d 达标比例低于 SLO 目标，错误预算耗尽 | critical | 控制面自动置发布冻结（`GET /api/v1/release-freeze` 查看）；停止非紧急发布并优先修复可靠性；紧急变更需 ADMIN + 变更单；恢复后按 10% 滞回自动解除或由 ADMIN `POST /api/v1/release-freeze` 手动解除并写审计 |

静默流程：

1. 在 Alertmanager 打开 `Silences` → `New Silence`，按 `alertname` 与 `severity` 匹配，填写持续时间、变更单号与原因。
2. 也可通过 API 创建静默（时间使用 RFC3339）：

```bash
curl -sS -X POST http://localhost:19093/api/v2/silences \
  -H 'Content-Type: application/json' \
  -d '{"matchers":[{"name":"alertname","value":"RegionSyncLagWarning","isRegex":false}],"startsAt":"2026-12-19T00:00:00Z","endsAt":"2026-12-19T02:00:00Z","createdBy":"ops","comment":"CHG-2026-001 区域维护"}'
```

3. 静默只允许覆盖已知维护窗口，禁止长期静默 P0/P1；恢复后删除静默并确认告警转为 resolved。

本地验证一次告警：

```bash
docker compose -f deploy/compose/docker-compose.dev.yml --profile observability up -d
docker compose -f deploy/compose/docker-compose.dev.yml stop data-plane
sleep 150
curl -sS http://localhost:19090/api/v1/alerts | jq '.data.alerts[] | select(.state=="firing")'
docker compose -f deploy/compose/docker-compose.dev.yml start data-plane
```

预期 `DataPlaneDown` 进入 firing，恢复数据面后约 2 分钟内转为 resolved。

### 5.1.1 告警分级、处置入口与维护窗口

| 级别 | 含义与示例 | 处置入口与时限 |
|---|---|---|
| `critical`（P1） | 区域/控制面不可用、处置成功率 <95%、对账差异持续 30 分钟、回滚失败、证书过期或 ≤7 天、接入背压/丢弃 >100 条/5 分钟 | Prometheus/Alertmanager 或区域告警触发后立即人工建/更新 `p:0` Issue；15 分钟内一级值班响应（§6.1）；数据面告警通过控制面 `POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close` 处理并写审计；涉及数据主权、批量误阻断或审计不可用立即上报三级 |
| `warning` | 检测 P95 >5s、处置成功率 <99%、对账差异 5 分钟、Outbox 投递失败、证书 ≤30 天、死信/背压 >0 | 当班处理并在变更窗口内降低风险；30 分钟未恢复升级二级 |
| `HIGH` / `MEDIUM` / `LOW`（区域生命周期） | 处置/对账/投递/证书/容量告警默认 `HIGH`，回滚失败 `CRITICAL`，演练/平台告警按显式分级 | `HIGH`/`CRITICAL` 按告警升级阈值自动升级（默认 15m/5m），需在 `alert` 记录 `ack → escalate → resolve → close` 并保留 `alert_event`；`CRITICAL` 同步值班升级 |
| 通知失败降级 | Webhook 3 次重试耗尽、降级到日志渠道 | `NOTIFICATION_FAILED`（`source=DELIVERY`）告警必须人工确认并检查外部通道/Secret/网络；告警本身已保留在区域 `alert` 表 |

**处置入口**：Prometheus/Alertmanager（`http://localhost:19090/alerts`、`http://localhost:19093`）、控制面告警 API（`GET /api/v1/alerts` 与 `ack/escalate/resolve/close`）、区域审计（`GET /api/v1/audit?action=alert.*` 或 runbook §4.2 校验）。**维护窗口**：Prometheus 指标告警使用 Alertmanager Silence（§5.1）；区域生命周期告警通知使用 `ALERT_MAINTENANCE_WINDOWS`/`_FILE`（窗口内保留告警与审计、延迟通知到窗口结束补发，写 `alert.notification.deferred`）。静默/维护窗口只允许覆盖已知变更窗口并填写变更单号与原因，禁止长期静默 P0/P1；恢复后立即删除静默并确认告警 resolved。

**回滚与联系路径**：告警触发后先按 §4 停止发布/回滚最近变更（规则发布按 §4.1 回滚，部署按 §4 回滚到上一不可变 digest），再按 §6 值班升级联系一级/二级/三级；变更窗口和回滚决策人必须在变更单记录，禁止用静默或维护窗口替代故障处置。

### 5.2 目标环境备份、恢复、重建与故障切换清单（原 M2-05 #215，目标环境执行归 M6）

> 边界：本节是选定部署形态（A/B/C，见 [deployment-topologies.md](deployment-topologies.md)）的目标生产形态环境操作约定与验证清单，尚未在目标集群/目标中间件上执行；本地 Compose 恢复演练证据（§3.5）与本地单节点 K3s 经验不等同于本节验收。托管或自建中间件的实际命令按最终选型替换，但前置检查、验证点、回滚与证据要求不得删减。所有连接串/密钥仅通过 Secret 或受控执行环境注入，不写入命令记录或仓库。

**前置检查（每次备份/恢复/切换前）**
- [ ] 确认操作窗口、变更单号、影响租户/区域、通知对象与回滚决策人；冻结规则/配置变更，避免备份与恢复期间期望状态漂移。
- [ ] 记录当前代码/Chart 版本、四个镜像 digest、迁移版本（控制面 2 / 区域 11）、Kafka topic 与分区、PostgreSQL 实例/角色、备份时间点与 RPO/RTO 目标。
- [ ] 只读校验：`GET /api/v1/health`、数据面 `/api/v1/health`、`GET /api/v1/audit:verify`（`valid=true`）、`GET /api/v1/rules:desired-state` 与区域 ACK、待处理审批/告警与 Outbox 积压；确认无进行中的阻断/回滚动作。
- [ ] 确认备份目的地可写且加密、密钥由 KMS/Secret 管理、备份保留策略与恢复权限已授权；禁止把备份与明文密钥放在同一存储。
- [ ] 确认目标 PostgreSQL 16、Kafka、可选 Redis（仅缓存/会话类用途，不作为唯一持久化）的恢复拓扑与连接 Secret 引用；按变更流程暂停非必要发布。

**备份步骤（按目标中间件选型执行其一并记录产物路径）**
```bash
# PostgreSQL 自建/可直连场景：逻辑备份（小-中规模）或物理基础备份 + WAL 归档（满足 RPO）
pg_dump --format=custom --no-owner --file="tcgp_$(date -u +%Y%m%dT%H%M%SZ).dump" "$PG_DSN"
# 校验备份可读与对象数量（不输出连接串/口令）：
pg_restore --list "tcgp_<timestamp>.dump" | wc -l

# 托管 PostgreSQL：按产品执行 PITR/快照/跨可用区备份，记录备份 ID、覆盖时间点与保留期；
# 控制面库与各区域库必须分别备份，区域备份保留在区域域内，不得跨域汇聚原始明细。
```
- [ ] Kafka：记录 topic、分区、消费者组与当前位点；按目标产品执行 topic 配置备份与多副本留存确认（消息保留期内不额外导出原始事件到中心）。
- [ ] 将备份 ID/路径、时间点、校验结果、执行人、变更单号与原始输出归档至受控归档位置（如 `.artifacts/m2-05/<run-id>/`），不写入仓库。

**恢复与重建步骤**
```bash
# 1) 在隔离恢复实例/新命名空间先恢复并验证，再切换流量（禁止直接覆盖生产实例）
pg_restore --clean --if-exists --no-owner --dbname="$TARGET_PG_DSN" "tcgp_<timestamp>.dump"
# 2) 确认迁移版本与角色边界：Flyway schema history、tcgp_migrate/tcgp_app 非 owner/非 BYPASSRLS、FORCE RLS 有效
# 3) 托管实例按产品控制台/API 执行 PITR 到指定时间点，记录 restore ID 与完成时间
```
- [ ] 恢复后执行迁移幂等校验与 RLS 反例（跨租户/区域 0 行）；确认 `tcgp_control` 与区域库表隔离、审计链锚点与 `audit_record` 连续。
- [ ] 重建/重新部署：按 `release-digests.txt` 的不可变 digest 使用同一 Helm/Argo CD 清单重建，迁移 Job 先于业务 Pod 成功；确认无 `latest`、明文密钥或测试桩配置。
- [ ] Kafka：确认 `detected.results` topic 分区与消费者组位点；消费方按 `result_id` 去重，禁止直接重置位点造成重复执行；检查 Outbox 未发布积压逐步归零。
- [ ] Redis 故障（如已启用）：确认只影响缓存/限流且可降级回源，不丢失审批、告警、审计或处置持久状态；恢复后清理陈旧缓存键。
- [ ] 故障切换（数据库主备/托管故障转移、Kafka broker 故障、节点故障）：触发或等待切换，观察连接重建、重试、告警与 `AUDIT_WRITE_FAILED`/`AUDIT_RETRY_FAILED`/`DataPlaneDown` 状态；记录切换耗时与数据损失窗口。

**恢复后验证与验收证据（中心 RPO ≤ 5min / RTO ≤ 30min；区域按 ADR-0007 3 节点或单节点正式风险接受）**
- [ ] 健康与主链：`/api/v1/health` UP，按 §3.4 执行四类 smoke（主链/授权/Web/恢复）或等价真实命令，留存当前 SHA、环境、命令与原始输出。
- [ ] 数据一致性：控制面/区域关键表行数与时间点对比、Outbox 无异常积压、设备/动作/告警状态与审计链 `valid=true`；抽查最近规则版本、审批记录与告警事件连续。
- [ ] 时延测量：记录从故障注入/备份时间点到可用与数据恢复完成的实际 RPO/RTO；未达标项建 Issue 并注明整改或正式豁免。
- [ ] 回滚方案：若恢复后发现数据或版本不一致，停止流量并回退到已验证的上一恢复点/不可变 digest；数据库迁移只允许向前兼容，不使用破坏性 down；回滚操作同样留原始输出与决策记录。
- [ ] 归档并更新 [recovery-drill.md](recovery-drill.md) 或新增目标环境演练报告（绑定 SHA、环境、命令、原始输出与边界），完成前方可关闭 M6 目标环境验收项。

### 5.3 形态 D：Compose 单机受限部署备份与恢复（ADR-0009）

> 边界：脚本已在本地容器环境验证数据库初始化/迁移与备份恢复基本链路，尚未在目标主机完成演练；单机 D 不提供高可用。备份只覆盖 PostgreSQL `tcgp_control`/`tcgp_data`，不包含 Secret/TLS 私钥；Kafka/Redis 不作为唯一事实源（如后续启用 Redis，按 ADR-0007 补充备份）。

```bash
# 备份：默认写入 .artifacts/compose-backups/<UTC 时间戳>/，可通过 BACKUP_DIR 指定外部备份存储
COMPOSE_ENV_FILE=deploy/compose/prod/compose.env \
BACKUP_DIR=/var/backups/tcgp/compose \
  bash scripts/release/backup-compose.sh

# 恢复：必须显式确认；默认只恢复数据库，不自动启动应用
CONFIRM_RESTORE=1 \
COMPOSE_ENV_FILE=deploy/compose/prod/compose.env \
  bash scripts/release/restore-compose.sh /var/backups/tcgp/compose/<UTC 时间戳>
```

- 备份产物包含 `tcgp_control.dump`、`tcgp_data.dump`、`checksums.sha256` 与 `manifest.txt`；`manifest.txt` 明确 `secrets_included=false`，不得把 secret 与备份混放。备份目录按 `BACKUP_KEEP`（默认 14）保留最近目录，建议复制到独立加密存储。
- 恢复前确认已停止写入与变更窗口，`checksums.sha256` 校验通过；恢复使用 `pg_restore --clean --if-exists --exit-on-error`，完成后按 §3.8 启动应用并执行健康、TLS、主链 smoke、RLS/审计链与迁移幂等验证。需要自动启动应用可显式设置 `RESTORE_START_SERVICES=1`。
- 脚本仅校验备份/恢复与 Compose 配置，M2-05 负责本地脚本与演练，不替代 M6 目标环境 RPO/RTO 与故障切换演练；后续目标主机演练必须留存当前 SHA、命令、原始输出、备份校验与恢复耗时。

### 5.4 形态 E：K3s 单节点备份与恢复（ADR-0010）

> 边界：使用临时 Pod、迁移 Secret 中的 `FLYWAY_URL`（仅取 JDBC 地址）与独立 `tcgp-db-backup` 中的管理账号执行 PostgreSQL 逻辑备份/恢复；备份只覆盖 `tcgp_control`/`tcgp_data`，不包含 Secret/TLS 私钥，不包含 Kafka/Redis 唯一事实源假设。当前已在本地单节点 k3d staging 完成备份-恢复演练（见 [recovery-drill.md](recovery-drill.md) §4 与 [staging-k3s.md](staging-k3s.md) §11）；目标主机仍待 M6 完成演练与 RPO/RTO/风险接受验收。

**前置检查**
- [ ] 确认变更单/维护窗口、已通知业务方、应用写入可停止（脚本会先缩容三角色为 0），并记录当前代码 SHA、四个镜像 digest、迁移版本（控制面 2 / 区域 11）与备份时间点。
- [ ] 确认 Secret `tcgp-db-backup` 存在且包含 `BACKUP_PGUSER`/`BACKUP_PGPASSWORD`（超级用户或 `BYPASSRLS`，仅临时 Pod 挂载，不挂载到应用）；迁移 Secret 仅提供 `FLYWAY_URL`，不读取迁移口令。
- [ ] 确认 `BACKUP_PG_IMAGE` 固定 `@sha256` digest，备份目录 `BACKUP_DIR` 具有 0700 权限且位于独立/受控存储；如外部源为 HTTP Pull fixture 或可重放队列，先冻结/清空源记录，避免恢复后立即重放备份时间点之后的输入。
- [ ] 只读确认备份前双链校验 `valid=true`、规则发布记录存在、Outbox 未发布积压为 0 并记录关键表计数。

**备份与恢复命令**

```bash
# 备份：需要固定 digest 的 postgres 客户端镜像与目标上下文
BACKUP_PG_IMAGE=postgres:16-alpine@sha256:<...> \
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
BACKUP_DIR=/var/backups/tcgp/k3s \
  bash scripts/release/backup-k3s-single.sh

# 恢复：默认先缩容三角色为 0（RESTORE_STOP_APPS=1），恢复后不自动启动；
# 确认数据后再设置 RESTORE_START_APPS=1 或手工 scale 回 1
CONFIRM_RESTORE=1 BACKUP_PG_IMAGE=postgres:16-alpine@sha256:<...> \
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  bash scripts/release/restore-k3s-single.sh /var/backups/tcgp/k3s/<UTC 时间戳>
```

**验证点**
- [ ] 备份产物包含 `tcgp_control.dump`、`tcgp_data.dump`、`checksums.sha256`、`manifest.txt`（`secrets_included=false`）；`sha256sum -c checksums.sha256` 通过；篡改任一 dump 后恢复脚本必须在校验阶段失败且不触碰集群。
- [ ] 恢复后三角色 Deployment 达到 Ready/健康检查通过；`tcgp_control`/`tcgp_data` 迁移数保持 2/11；关键表计数与备份时间点一致；备份后新增事件/动作被回退；原审计记录前缀指纹一致且双链校验 `valid=true`；规则发布记录保留。
- [ ] 恢复后可继续处置与审计：向真实入口发送新合成事件→检测结果→高风险动作审批→EFFECTIVE→终态命令审计与 Outbox 排空，且审计链保持有效。
- [ ] 记录备份/恢复耗时（本地 k3d 为约 68–69 s，含临时 Pod 调度与清理，不等同生产 RTO）；原始输出归档至 `.artifacts/m2-05-k3s/` 并绑定 SHA 与边界，存档前清理备份目录中的临时 Secret（脚本不写 Secret）。

**回滚**
- [ ] 恢复后发现数据或版本不一致：停止流量并重新使用上一已验证备份目录/不可变 digest 执行恢复；不要在未确认备份校验的情况下重复覆盖。恢复前保留当前备份目录；数据库迁移仅允许前向兼容，禁止破坏性 down。回滚操作同样留原始输出与决策记录。

**单点风险与补偿（F-06）**
- 见 §5.5 单点风险清单；本地单节点 K3s/Compose D 的单点不可免除，目标环境按 M6 逐环境风险接受。
- 临时 Pod 使用 `runAsNonRoot=true/10001`、只读根文件系统与 emptyDir `/tmp`；失败时由 trap 清理；本脚本不替代目标 K3s 单节点的 RPO/RTO 与故障切换演练。

### 5.5 关键区域/中心单点风险清单与补偿措施（内部评审 F-06）

> 目标环境运行前须结合选定形态（D/E 单机或 A/B/C 高可用）按 [ADR-0010](adr/0010-minimal-production-modes.md) 第 4 节逐环境风险接受；本地演练结果不替代目标环境验收。

| 风险点 | 影响 | 本地已实施补偿（M2-05） | 目标环境升级/接受边界（M6） |
|---|---|---|---|
| 单节点 PostgreSQL 故障/损坏 | 区域数据/控制面数据不可用或丢失最后备份后写入 | 逻辑全量备份 + 校验清单 + 篡改拒绝 + 恢复演练；恢复后校验哈希链与计数并完成新处置（[recovery-drill.md](recovery-drill.md) §4） | 关键区域按 ADR-0007/0010 升级主备/3 节点与 WAL/PITR；单节点 D/E 明确可接受 RPO/RTO 并逐环境签字 |
| 单节点 Kafka 故障 | 检测结果投递/消费中断 | Outbox 持久化于 PostgreSQL（事实源）、按 `result_id` 去重、恢复后检查 `detected.results` 分区与消费积压 | 关键区域升级 3 broker/RF=3；A/B/C 使用托管/自建高可用 Kafka |
| 控制面/数据面单进程 | 管理入口或处置链路中断 | 重启恢复、命令租约恢复、待审批动作中断恢复（#232）与双链校验；本地 k3d staging 重启 smoke | 多副本 + 反亲和/PDB/HPA（A/B/C）；D/E 接受停机窗口并保留回滚 digest 与恢复手册 |
| 单主机磁盘/宿主机故障 | 应用、数据库与备份同机丢失 | 备份写入独立/受控 `BACKUP_DIR`、不包含 Secret、脚本保留最近 `BACKUP_KEEP` 份并支持外拷；本机恢复演练通过 | 独立异地/加密备份存储、定期恢复抽检与容量告警；D/E 必须接受单主机停机风险 |
| 密钥/Secret 丢失 | 无法恢复文件或启动组件 | 数据库管理账号使用独立 Secret，不在备份产物中；审计/脱敏密钥职责分离；Secret 另行加密备份 | 由企业 KMS/Vault/Secret 管理流程托管与轮换，M6 现场验证 |
| 恢复期间外部源重放 | 备份时间点后输入在恢复后再次进入系统 | 演练中在恢复前清空 HTTP Pull 源记录并核对计数；Outbox/Kafka 按幂等与去重规则处理 | 目标环境冻结上游/切流与恢复后对账方案须在变更单明确并现场验证 |

### 5.6 故障切换与目标环境 RPO/RTO

目标环境数据库主备/托管故障切换、Kafka/Redis 降级、节点故障切换与 RPO ≤ 5min / RTO ≤ 30min（或 ADR-0007/ADR-0010 对应目标）由 M6 现场验证并按 §5.2 归档证据；本地演练只覆盖单机备份-恢复与重启恢复，不宣称高可用或目标环境 RTO 达标。

## 6. 值班与升级

> 角色职责与交接要求见 §9.1。

### 6.1 值班表

| 层级 | 邮箱组 | 主要职责 | 响应时限 |
|---|---|---|---|
| 一级值班 | `tcgp-oncall@example.com` | 接收告警、首查与止损，创建或更新 `p:0` Issue | 15 分钟内响应 |
| 二级升级 | `tcgp-escalation@example.com` | 安全与网络负责人，处理跨区域、设备与证书异常 | 30 分钟未恢复升级 |
| 三级升级 | `tcgp-leadership@example.com` | 数据主权、批量误阻断、审计不可用等重大事件 | 立即上报 |

- 值班目标按周轮换，每周一 10:00（Asia/Shanghai）交接，覆盖 7×24；#85 关闭表示该约定已确认，实际人员排班仍在内部值班系统维护。
- 外部告警目标统一发送至 IM 群 `tcgp-alerts`，P0/P1 同时抄送一级邮箱组；当前仅有本地 Alertmanager 路由演示，真实外部通道与可达性由 M6 验收（原 M2-03 目标环境部分）。
- 邮箱组与 IM 群均为别名占位，实际人员名单在内部值班系统维护，不入库。

### 6.2 升级与复盘

- 一级响应：值班人员根据告警人工创建或更新 `p:0` Issue；当前没有告警自动创建 Issue 能力，后续如建设该集成须单独验收。
- 二级升级：30 分钟未恢复，通知安全与网络负责人。
- 三级升级：涉及数据主权、批量误阻断或审计不可用时立即上报。
- 所有处置必须留审计记录，事后 48 小时内补复盘。

## 7. 决策闭环、外部阻塞与目标能力

### 7.1 已关闭事项（非当前阻塞）

- D1 已由 ADR-0008 修订：支持 A/B/C 三种真实部署形态，默认推荐 C（中心托管 K8s + 区域 K3s）；本地单节点 K3s staging 已验证单区域 staging 子集（[staging-k3s.md](staging-k3s.md)），该决策不证明任一形态的目标生产集群或多节点高可用已验证。
- D2、D3、D5、D8 已确认：身份源方案见 ADR-0006，中间件见 ADR-0007，合规口径见 `docs/compliance-baseline.md`，历史内部安全评审见 `docs/security/internal-review-2026-12.md`。D2 决策关闭不等于 OIDC 已实现。
- D4 已完成首个受支持档位的真机验证（TC-D4-01~08），适配器、验证边界与脱敏夹具见 `docs/device-lab.md`；[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) 已关闭，不再作为真机到位阻塞。
- [#85](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/85) 已关闭，域名/证书/值班约定不再重复列为当前阻塞；真实人员与敏感值仍在内部系统或 Secret 维护。

### 7.2 当前本地与静态基础

- Prometheus/Grafana 与 SLO 告警已在本地 Compose `observability` profile 落地；M2-03 于 2026-12-23 在本地 Compose 完成可观测/告警演练（`bash scripts/release/observability-drill.sh`，证据 `.artifacts/m2-03-obs/`）：Prometheus 三个抓取 job UP、15 条告警规则加载、死信容量告警 `IngestDeadLetterHigh` 进入 firing 并经 Alertmanager 路由及静默；签名 Webhook 3 次失败后降级到日志渠道并产生 `NOTIFICATION_FAILED` 告警与审计；`ALERT_MAINTENANCE_WINDOWS` 命中容量告警时保留告警/事件、延迟通知（`alert.notification.deferred` 审计）并在窗口结束补发；采集→检测→Outbox→处置→审计 trace_id 一致，数据面 JSON 日志带 trace_id 且 MAC/IP/hostname/remote_addr 脱敏；指标端点不含 L3 明文。Helm ServiceMonitor 模板已在本地 k3d 临时安装 CRD 后通过 server-side dry-run/apply 验证 control-plane `/actuator/prometheus` 与 data-plane `/metrics`，frontend 启用被拒绝（`python3 -m unittest scripts/release/test_helm.py` 25 项通过）。Alertmanager 仍仅本地路由与静默，不代表外部通知通道可达。
- 真实单区域 Compose 主链已通过 `make smoke`、Playwright journey/states 与 CI `e2e-mainline` 验证；恢复演练与 2,000 终端基线分别见 [recovery-drill.md](recovery-drill.md)、[perf-baseline.md](perf-baseline.md)，均由脚本生成当前 SHA 的原始日志与数据库快照。
- CI 已将 `db-migration`、`isolation-redaction`、`e2e-mainline`（真实主链 + Web）、`coverage` 接入 workflow；`compliance` 对 release-please/Dependabot 改为允许路径白名单的等价门禁并有单测。2026-12-22 已通过 GitHub API 更新 `main` 分支保护：required checks 为 `verify`、`secret-scan`、`docs`、`compliance`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage`（8 项，`strict=true`、`enforce_admins=true`、`required_linear_history=true`、`allow_force_pushes=false`、`allow_deletions=false`），实际 API 返回见 #149 评论。
- 前端镜像、Helm values、迁移 Job、Ingress/NetworkPolicy/PDB/HPA 与 Argo CD 清单是现有部署基线；本地单节点 K3s `tcgp-staging` 已在 `1787fb2` 上验证三角色部署、迁移、NetworkPolicy 正反例、四类真实 staging smoke、重启恢复与生产 profile 前端 HPA/PDB/拓扑对象（[staging-k3s.md](staging-k3s.md)）。托管云 staging/生产集群、多节点跨 zone 实际打散、Ingress 控制器/cert-manager TLS、外部自定义 metrics adapter 与 Argo CD 同步尚未验证；`python3 scripts/release/test_helm.py`、`bash scripts/release/test-migrations.sh` 与 `helm lint/template` 仍属于本地静态/一次性验证。

### 7.3 外部未就绪项

- 按选定部署形态（默认 D/E 最小试点，或 A/B/C 高可用/中大规模）的目标生产环境、生产 APM、外部告警通道及目标集群 ServiceMonitor/Prometheus Operator 采集演练仍待目标环境与人工条件就绪；M2-03 已在本地 Compose 验证告警规则、签名 Webhook 失败降级、维护窗口/静默与 trace/日志脱敏，并在本地 k3d 验证 ServiceMonitor 对象模板（§7.2）；按 2026-12-23 M2 重新基线，上述目标环境项已迁至 [M6](milestone-6-issues.md)，并保留在 [M2 清单 §4.2](milestone-2-issues.md#42-m4-08-承接的外部未就绪项不阻塞-m2) 说明，不阻塞 M2 功能与本地代码路径验证；本地单节点 K3s staging 已验证项见 [staging-k3s.md](staging-k3s.md)。
- 生产 IdP、外部 KMS/Vault、对象存储与多区域环境尚未完成实际接入；M2 使用本地标准组件/兼容实现验证适配代码路径，企业生产服务现场接入与目标环境验证归 M6。

#### 7.3.1 外部 KMS/Vault 适配与 break-glass 接入清单（M2-02：Vault Transit 适配器已实现并经本地契约测试）

- provider 接口（`data-plane/internal/l3.KMS`）：`WrapDEK(ctx, keyID, dek)` 返回版本化 `WrappedDEK{Version, Ciphertext}`、`UnwrapDEK(ctx, keyID, version, ciphertext)` 解封历史版本、`CurrentVersion(ctx, keyID)` 查询当前 KEK 版本、`DeriveHMACSalt(ctx, tenantMasterKeyID, regionID)` 按 `KDF(租户主密钥, region_id)` 派生 32 字节 HMAC 盐；`EnvelopeService` 每次加密生成一次性 32 字节 DEK（AES-256-GCM），密文头自描述 `keyID + KEK version + wrapped DEK`，`DecryptAndRotate` 支持旧格式/旧 KEK 版本读取并返回当前版本密文用于读路径懒重加密；identity pepper 与字段/审计 HMAC 盐独立于 DEK/KEK。
- **已实现**：`data-plane/internal/l3.VaultKMS` 通过 Vault Transit HTTP API 实现上述接口：
  - `L3_KMS_PROVIDER=vault` 选择外部 provider；`L3_KMS_KEY_ID` 为区域密钥域，可按 `L3_VAULT_KEY_PREFIX` 拼接 Vault key 名称，`L3_VAULT_TRANSIT_MOUNT` 默认 `transit`，可选 `L3_VAULT_NAMESPACE`。
  - 认证令牌仅经 `L3_VAULT_TOKEN` 或 `L3_VAULT_TOKEN_FILE`（Secret 文件挂载）注入；`L3_VAULT_ADDR` 强制 HTTPS（仅回环地址本地开发允许 HTTP），支持 `L3_VAULT_TLS_CA_FILE` 与 mTLS 客户端证书/私钥，`L3_VAULT_TIMEOUT` 默认 `5s`。
  - `WrapDEK` 调用 Transit encrypt 并按 `vault:vN:` 前缀记录版本；`UnwrapDEK` 校验信封版本与密文版本一致后调用 decrypt；`CurrentVersion` 读取 `latest_version`，支持 Vault 侧轮换后的历史读取与 `DecryptAndRotate` 懒重加密。
  - **HMAC 盐 KDF 改造（M2-02）**：`DeriveHMACSalt` 对本地 fake KMS 使用租户主密钥以 HMAC-SHA256 计算 `KDF(租户主密钥, region_id)`；对 Vault 调用 Transit `hmac` 接口（`sha2-256`）在 Vault 内完成相同 KDF，租户主密钥不离开 Vault。`identity.Deriver` 只在进程内存按 `(tenant, region)` 缓存盐（启动时 `Prepare` 预取并 fail-closed），不新增任何数据库盐字段，不写日志、不随导出；字段/审计索引由盐再派生，跨租户/跨区域不可关联。本地/测试用 `L3_HMAC_TENANT_KEY_ID` + fake KMS 的 `DETECTION_HMAC_KEY` 租户主密钥验证，生产 Vault 使用 `L3_HMAC_TENANT_KEY_ID`（映射 `<L3_VAULT_KEY_PREFIX><L3_HMAC_TENANT_KEY_ID>`）。
  - **HMAC 盐轮换双写与索引重建（M2-02）**：`DeriveHMACSaltVersion` 支持按 KMS 密钥版本派生旧盐（fake KMS `RotateHMACKey` / Vault Transit `hmac` 的 `key_version`），`KMSHMACSaltSource` 按 `L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION` 提供上一代盐；启动时同时预取新旧盐并校验不同，失败或相同均 fail-closed。V11 迁移仅新增过渡列（`device.*_hmac_previous`、`device_identity_history.value_hmac_previous`、`event_record/compliance_result/action.device_id_hash_previous`），写入路径双写、查询路径双读，不改变既有列与 `command_id`；`dataplane rebuild-hmac [--batch-size N] [--pause D] [--dry-run]` 分批解密 L3 密文重算新索引，逐行校验旧索引与上一代盐一致后回填，按主键游标可重入；无法映射的行计数 >0 时非零退出，必须保留上一代配置排查，不得关闭窗口。盐仍仅在进程内存使用，过渡列仅存 32 字节 HMAC 值。**contract 清理（G2-15）**：待官方双写窗口结束并确认所有区域 `unmapped=0` 后，按 `data-plane/migrations-contract/V39__hmac_contract_cleanup.sql` 计划由人工受控发布删除过渡列/索引，不属于自动 Flyway 迁移；清理前须评估旧版本应用回滚窗口并更新 schema 断言与契约（见 `data-plane/migrations-contract/README.md`）。
  - 依赖故障、鉴权失败、5xx、超时与响应异常返回可识别的 `l3.ErrKMSUnavailable` 并 fail-closed，禁止回落 fake KMS；错误与日志不包含令牌、KEK、租户主密钥、盐或明文。
  - 本地契约测试（`data-plane/internal/l3/vault_test.go`、`salt_test.go` 与 `internal/identity/identity_test.go`）覆盖 HTTPS/CA、token/namespace、轮换/历史读取/懒重加密、版本篡改、未知 key、503/403/取消超时 fail-closed、令牌文件、配置校验，以及 fake/Vault 同租户主密钥盐一致性、租户/区域隔离、盐内存缓存与失败 fail-closed。
- 采集与规则运行态整改补充：Syslog/HTTP Pull 及内置协议插件支持连接级并发上限（`maxConnections`，默认 1024，超限立即关闭并计数）；数据面检测引擎运行态注入区域名单快照（`lists-detection-catalog` 每 15s 刷新）与进程内按设备历史事件，`time_window.threshold` 支持 count/sum/distinct/rate；`DETECTION_SHADOW_MODE=true` 仅评估落结果/审计不生成处置；内部规则样本抽取端点 `POST /api/v1/rule-samples:extract`（见 `docs/rule-library.md`）。
- **仍待完成（归 M6 现场或后续 M2-02 切片）**：
  1. **密钥域现场映射**：企业 Vault 命名空间、租户/区域到 keyID 与 `L3_HMAC_TENANT_KEY_ID` 的映射、权限策略与租户主密钥创建/轮换流程现场确认；HMAC 盐轮换双写窗口与 `rebuild-hmac` 索引重建代码路径已实现并经本地契约/集成测试验证（§7.3.2）；过渡列 contract 清理（G2-15）已形成 `data-plane/migrations-contract/V39__hmac_contract_cleanup.sql` 受控计划并归内部持续轨道，企业 Vault 现场轮换演练按 M6 执行。
  2. **远程认证方式**：当前支持短期令牌文件/环境变量；Vault K8s Auth/AppRole 自动换取短期令牌与轮换由目标环境接入时补充（M6）。
  3. **现场验收证据**：企业 Vault 测试环境完成连接、密钥创建/轮换、历史读取、懒重加密、依赖故障与回滚演练，并保留原始输出与 Secret 扫描结果；在此之前保持矩阵“本地适配器与 HMAC 盐 KDF 已验证、目标环境现场接入待 M6”口径。
- break-glass 应急账号（M2-02 本地代码路径已实现）：每个环境最多 1 个本地应急账号、凭证仅存外部 KMS/Vault/Secret 挂载的 PBKDF2 校验器、双人审批后启用（请求人不可自批）、TTL 上限 24 小时、登录与全部操作强制审计并触发 P1（CRITICAL）告警、支持紧急吊销并即时撤销全部应急会话；本地演练与操作步骤见 §7.3.3。企业 IdP 现场联调、多副本共享状态与离线审批流程归 M6；完成前本地测试账号不得进入生产 profile。

#### 7.3.2 HMAC 盐轮换双写窗口与索引重建操作（M2-02）

> 仅适用于需要轮换租户 HMAC 主密钥盐的受控变更窗口；`identity_pepper` 不参与该流程，`device_id` 保持不变。盐始终只在 KMS 派生并驻留进程内存，不写入数据库、日志或导出。

1. **准备与备份**：在 KMS/Vault 侧完成租户主密钥轮换（Vault Transit `rotate` 生成新版本，或新建租户主密钥 keyID），记录旧/新版本号或 keyID；按 §5.2 对区域库执行备份并确认可恢复；先在 staging 演练。
2. **开启双写窗口**：在所有数据面实例配置 `L3_HMAC_TENANT_KEY_ID`（新 key 或已轮换 key）及 `L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION`（旧 key/版本至少一个），滚动重启全部实例。启动会预取新旧盐并校验非相同与 KMS 可用性，失败必须停止发布且禁止回落 fake KMS。此时新写同时写入当前列与 `*_previous` 过渡列，查询同时匹配新旧索引。
3. **分批重建索引**：使用同一数据面镜像在区域执行（与常驻进程共享同一套 KMS/PostgreSQL 配置）：
   ```bash
   # 先 dry-run 校验旧索引与上一代盐一致性；确认 unmapped=0 后再正式执行
   /dataplane rebuild-hmac --batch-size 200 --pause 50ms --dry-run
   /dataplane rebuild-hmac --batch-size 200 --pause 50ms
   ```
   命令按 `device` → `device_identity_history` → `event_record`/`compliance_result`/`action`/`action_dead_letter`/`action_alert`/`alert` 顺序分批处理，按主键游标可重入；遇到旧索引与上一代盐不匹配或密文无法解密立即 fail-closed 并回滚当前批次。`unmapped>0` 时命令非零退出，必须保留上一代配置排查无法映射的旧行（例如从未记录可重建密文的历史键），不得关闭窗口。
4. **验收与关闭窗口**：再次执行 `rebuild-hmac` 确认 `updated=0`、`unmapped=0`；抽查设备/检测结果/处置/告警按新索引查询与 L3 授权明文查看正常，审计链校验 (`GET /api/v1/audit-records:verify`) 保持有效，`action.command_id` 与历史审计关联未被改写。随后从配置中移除 `L3_HMAC_PREVIOUS_*` 并滚动重启所有实例，确认无实例仍引用上一代盐。过渡列保留至后续 contract 发布再清理。
5. **回滚**：关闭窗口前如发现异常，可恢复上一代配置并重启（新写主列已切到新盐，切勿在未重建完成时直接把旧 salt 当作当前盐；必要时以备份恢复并按变更单记录影响面）。旧盐不匹配错误不得通过跳过校验或手工改行掩盖。

#### 7.3.3 break-glass 应急账号操作（M2-02 本地代码路径）

> 仅用于企业 IdP 不可用或管理员被锁定的受控应急场景。每个环境只允许一个应急账号；凭证明文不落库、不写配置/仓库/日志，服务端只保存外部 Secret/KMS/Vault 挂载的 PBKDF2 校验器。启用时启动断言要求 OIDC 已启用且 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`。

1. **准备凭证校验器**：在受控终端生成 PBKDF2-SHA256 校验器（示例命令写入运行期 Secret 目录，禁止提交仓库）：
   ```bash
   python3 - <<'PY'
   import base64, getpass, hashlib, json, os
   salt = os.urandom(16)
   password = getpass.getpass("break-glass password: ").encode()
   verifier = hashlib.pbkdf2_hmac("sha256", password, salt, 210000, dklen=32)
   with open("/run/secrets/break_glass_credential", "w", encoding="utf-8") as handle:
       json.dump({"accountId": "break-glass", "salt": base64.b64encode(salt).decode(),
                  "verifier": base64.b64encode(verifier).decode(), "iterations": 210000}, handle)
   PY
   chmod 600 /run/secrets/break_glass_credential
   ```
   Kubernetes 形态通过 Secret 只读挂载到 `/run/secrets/break_glass_credential`；Compose 形态 D 将校验器放入 `TCGP_SECRETS_DIR/break_glass_credential` 时，需与其余 secret 文件一致在 `0700` 目录下设为 `0644`，以便非 root 控制面容器读取。
2. **配置启用**：设置 `BREAK_GLASS_ENABLED=true`、`BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS`（逗号分隔 UUID）、`BREAK_GLASS_CREDENTIAL_FILE=/run/secrets/break_glass_credential`；`BREAK_GLASS_SESSION_TTL` 默认/最大 `24h`、`BREAK_GLASS_APPROVAL_TTL` 默认 `1h`。同时保持 `AUTH_OIDC_ENABLED=true` 与 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`；任何不满足组合均启动 fail-closed。
3. **双人审批激活**：由正常 OIDC ADMIN 会话调用（写接口需 `Idempotency-Key` 与 `X-CSRF-Token`）：
   ```bash
   POST /api/v1/auth/break-glass/activations
   Body: {"reason":"IdP outage","changeTicket":"CHG-BG-001"}
   ```
   随后由**两名不同的 ADMIN 审批人**（请求人不可自批）分别调用 `POST /api/v1/auth/break-glass/activations/{activationId}:approve`，请求体可选 `{"note":"confirmed"}`；两名审批通过后状态转为 `ACTIVE`，生效窗口为批准时刻起 `BREAK_GLASS_SESSION_TTL`（≤24h）。待审批超过 `BREAK_GLASS_APPROVAL_TTL` 自动 `EXPIRED`；同一环境存在 `PENDING_APPROVAL`/`ACTIVE` 时再次申请返回 409。
4. **应急登录与使用**：调用 `POST /api/v1/auth/break-glass/login`，请求体 `{"accountId":"break-glass","password":"<临时口令>","regionId":"<可选区域 UUID>"}`；仅在 `ACTIVE` 窗口且口令校验通过时返回 200 并下发 `TCGP_SESSION`（HttpOnly+Secure+SameSite=Lax）与 `TCGP_CSRF` Cookie，响应不包含口令与任何令牌。应急会话活动有效期不超过激活截止时间；登录失败返回通用 `AUTH_401`（审计记录具体原因，不泄露口令）。
5. **强制审计与 P1 告警**：激活申请/审批/吊销/过期、登录成功与失败写 `auth.break-glass.*`；应急会话的每个请求由过滤器写 `break-glass.access`（含方法、路径、状态码与激活 ID，即便 CSRF/越域拒绝也写 `DENY`），并全部通过 `AuditAlertSink` 发出 `severity=CRITICAL`（P1）告警（`BREAK_GLASS_REQUESTED/APPROVED/ACTIVATED/REVOKED/EXPIRED/LOGIN/LOGIN_DENIED/ACCESS/ACCESS_DENIED/...`）；生产日志告警可接入外部通道（M6）。
6. **紧急吊销与收尾**：调用 `POST /api/v1/auth/break-glass/activations/{activationId}:revoke`（ADMIN，请求体可选 `{"reason":"compromised"}`），状态变为 `REVOKED` 并立即撤销该激活窗口的全部应急会话；后续用旧 Cookie 或再次登录均返回 401。也可调用 `GET /api/v1/auth/break-glass/status` 查询当前/最近状态。事件结束后应更换外部 Secret 中的校验器并禁用 `BREAK_GLASS_ENABLED` 滚动重启。
7. **本地演练与边界**：`BreakGlassIntegrationTest` 使用本地标准 OIDC 测试 IdP 验证双人审批、自批拒绝、24h TTL/过期、错误口令拒绝、伪造身份头防护、每次操作审计与 P1 告警、吊销即时失效及响应不含口令/令牌；`BreakGlassServiceTest` 覆盖 TTL 过期与吊销单元逻辑。当前激活/会话状态与 OIDC 会话同为进程内存储，多副本共享状态与离线双人审批流程归 M6，不在 M2 宣称现场生产就绪。

### 7.4 目标能力（非当前现状）

- 区域断网 72 小时自治、恢复后 5 分钟对账及连续失败升级已按 M3-02 提供开发态核心实现、内部端点与本地确定性演练（§4.3），可用于本地/专用测试环境验证；目标环境完整 72 小时演练、真实中心-区域网络与生产 SLA 验收纳入 M6 生产级验收，完成前不得作为生产现场既有承诺。
- 告警由值班人员人工创建/更新 Issue；自动建 Issue 不是当前能力。
- 真实 OIDC 与外部 KMS/Vault **不是仅替换 values/Secret**：OIDC 需完成认证、组映射、令牌校验、break-glass 与桩头禁用验证；KMS/Vault 已实现 Vault Transit 适配器、HMAC 盐 `KDF(租户主密钥, region_id)`、轮换双写窗口与索引重建（`rebuild-hmac`）及本地契约/集成测试（M2-02），目标环境仍需完成 Vault 连接/租户主密钥/令牌配置、轮换、历史读取、故障与回滚现场验证（M6）。完成前只能使用明确隔离的本地开发桩/fake KMS，不得宣称生产接入完成。

## 8. 项目看板

- 地址：https://github.com/users/pinglife80/projects/1
- 状态列：Backlog、This Week、In Progress、In Review、Done
- 自动加入：`Auto-add to project`，过滤器 `is:issue,pr is:open`
- 看板字段与视图变更需在 PR 中说明，保持与 playbook 2.5 状态机一致。

## 9. 运维管理流程

### 9.1 角色职责与交接

| 角色 | 主要职责 | 关键约束 |
|---|---|---|
| 运维/值班负责人 | 值守、告警响应、巡检、变更窗口与升级沟通 | 执行 §6 值班表；P1 15 分钟内响应并升级；不得静默 P0/P1 |
| 发布负责人 | 版本发布、审批、制品校验与回滚决策 | 走受控发布入口；prod 环境必须人工审批；保留 run/审批证据 |
| 安全与审计 | 权限复核、break-glass 复核、审计链检查、漏洞 SLA | 禁止共享账号；Break-glass 事后 24 小时内复核 |
| 开发交付负责人 | 提供变更说明、迁移兼容性、回滚方案与 Runbook 更新 | 涉及运维/部署的变更必须同步本手册并评审 |
| 单人项目兼任 | 一人可兼任多角色，但必须按清单留痕、执行自审+AI 复核 | 高危操作以自动化门禁、变更单、break-glass 记录与事后审计替代双人复核 |

交接要求：每次值班/版本交接必须交接未关闭 P1/P2 告警、变更窗口、冻结状态（`GET /api/v1/release-freeze`）、备份与演练遗留项、证书/密钥到期项；交接记录不得包含密钥、令牌或 L3 明文。

### 9.2 变更、发布与 Go/No-Go 管理

- 发布必须通过受控入口（release-please 自动 tag、tag push 或 `workflow_dispatch -f tag=vX.Y.Z`）并经过 `prod` Environment 审批与 `vulnerability-sla` 作业；禁止跳过门禁或使用 `latest`。
- 发布前执行 `make verify-strict`、`make release-check TAG=vX.Y.Z`（发布后核对 4 个镜像 digest、4 份 SBOM、前端包、Chart 与 `release-digests.txt`）。
- 不得跳过评审与审批；保留发布 run URL、审批人与审批时间；回滚按 §4 与 `docs/rollback/` 说明执行。
- 上线 Go/No-Go 必须完成附录 B 的全部检查项，监控/告警/Runbook/值班表未就绪时判定 No-Go。

### 9.3 备份、恢复与灾备演练制度

- 遵循 STD-OPS-001 §11：PostgreSQL 持续归档与每日全量、Kafka 可回放、对象存储版本化/生命周期、备份加密与异地保存；恢复演练至少每季度一次。
- 备份与恢复操作按 §5.2–§5.4 执行，演练步骤与证据见 [disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)；演练必须记录实际 RPO/RTO、失败点与改进项，未达标不得关闭。
- 目标环境主备切换/72 小时断网等生产演练归 M6-06；开发态/本地演练不得作为生产 SLA 证明。

### 9.4 证书、密钥与账号权限轮换集中清单

| 对象 | 轮换/复核周期 | 操作入口 | 证据与回滚 |
|---|---|---|---|
| Ingress/网关 TLS 证书 | 到期前 30 天预警、到期前完成续期 | §3.1、§3.8、§3.9 | 证书指纹、更换记录、旧证书保留窗口 |
| 外部企业 IdP 客户端密钥/OIDC Secret | 按企业策略；泄露立即轮换 | `TCGP_SECRET`/Secret 挂载与 §3.2 | 重启后 OIDC 登录验证、审计记录 |
| 机器 API Key | 按策略；泄露立即吊销 | §4.10 | 吊销/激活审计、mTLS/轮换演练 |
| 名单区域 DEK | 按密钥策略；泄露/到期立即轮换 | §4.20 | 版本递增、旧版本读取窗口、审计 |
| 设备 HMAC 盐 | 双写窗口 + `rebuild-hmac` 批处理 | §7.3.2 | `unmapped=0` 后按契约清理；禁止关闭校验 |
| Break-glass 校验器 | 事件结束立即更换并禁用开关 | §7.3.3 | 审批单、激活/吊销/P1 告警、24h 复核 |
| Vault/KMS 租户主密钥 | 按组织密钥策略 | §7.3.1 | Vault 审计、历史读取与 fail-closed 验证 |
| 账号与权限 | 每季度复核；离职/转岗当日回收 | §1/§3.2 与企业 IdP | 复核记录、回收工单、无共享账号 |

任何 Cert/Key/Vault Token 不得写入仓库、命令历史或工单；仅使用受控 Secret 挂载与占位符示例。

### 9.5 日常巡检制度

| 频率 | 检查项 | 责任与输出 |
|---|---|---|
| 每日 | 证书到期、磁盘水位、Kafka/Outbox 积压、数据库复制、备份结果、对账差异、审计链校验、告警噪声 | 自动巡检报告（§4.38）；异常项建单、定责、限期关闭 |
| 每周 | 告警噪声、容量趋势、慢查询、ES/存储健康、未关闭故障、权限异常 | 周报与改进项 |
| 每月 | 补丁与漏洞、密钥轮换、备份恢复抽样、SLO 与错误预算 | 月报与漏洞 SLA 记录 |
| 每季度 | 灾备演练、回滚演练、权限复核、容量复核、Runbook 有效性 | 演练/复核记录（附录 C） |
| 每半年 | 全链路压测、混沌演练、供应链与镜像签名审计 | 压测/混沌/供应链证据 |

巡检必须自动生成报告并留痕；日/周/月/季/半年检查项可按当前部署形态引用对应 Helm/K8s/Compose 命令，禁止用手工口头确认替代记录。

### 9.6 事件与问题管理

- 告警分级响应：P1 5 分钟内响应并升级值班主管；P2 15 分钟；P3 1 小时；P4 次日。P1 立即启动应急流程，每 30 分钟同步进展。
- 先止损后定位：优先摘流、回滚、降级、关闭自动处置或急停，避免扩大影响；所有操作按 Runbook 逐项留痕。
- 24 小时内完成初步复盘；5 个工作日内完成无责复盘（时间线、根因、影响、处置、改进项与责任人）；改进项进入 backlog 并在下次演练/发布验证闭环。
- 证据保留：告警 ID、traceId、日志片段、变更单/审批记录、命令输出与关键截图；截图与日志必须脱敏，禁止写入 L3 明文/密钥。

### 9.7 Runbook 索引与模板

- 每条告警必须关联 Runbook；无 Runbook 的告警不得上线（STD-OPS-001 §10）。索引见附录 A，模板字段见 STD-OPS-001 附录 A。
- 新告警上线前必须同步补充附录 A 对应行与演练记录；最近演练日期与结果不得为空，目标环境未演练须明确标注“归 M6”。

### 9.8 培训、演练与度量

- STD-DOC-001 §11 要求面向用户与运维的文档配套培训或演练；本手册与 [docs/user-manual.md](user-manual.md) 的评审、培训与演练记录统一登记在附录 C。
- 运维手册可执行演练通过率目标 100%（STD-DOC-001 §12）；未通过项必须记录原因与整改闭环。
- 文档版本变更必须同步修订记录、README 文档入口与门户帮助链接；历史章节编号保持兼容。

### 9.9 前端质量与发布门禁（2026-12-27 审查整改）

- 技术栈：React 19 + TypeScript 5 + Ant Design 6 + Vite 8（ADR-0017）；依赖精确版本并由 `pnpm-lock.yaml` 锁定。
- 本地/CI 必跑：`cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm size:check && pnpm audit --prod --audit-level high`。`pnpm size:check` 校验首屏预加载 JS+CSS gzip ≤300KB、单路由 chunk ≤150KB 且相对基线回退不超过 10%。
- 单测与 E2E 不得出现 `[antd:` 废弃 API 告警与 console error；`pnpm test:e2e:states -- --workers=2` 覆盖全部业务页面五态、WCAG 2.2 AA axe、200% 缩放代理（640×360）无横向滚动、键盘跳转/焦点可见/reduced-motion、权限/安全/运营场景及错误边界故障注入。
- 视觉回归：`pnpm test:e2e:visual`（基线位于 `tests/web/visual/visual.spec.ts-snapshots/`）；跨浏览器矩阵：`pnpm test:e2e:matrix`（Chromium/Firefox/WebKit）。夜间工作流 `.github/workflows/frontend-nightly.yml` 自动执行视觉回归、浏览器矩阵、依赖审计与包体预算；发布流水线 `publish-frontend` 在打包前强制重跑 lint/typecheck/test/audit/build/size:check。
- 前端 Nginx 模板统一设置 `Strict-Transport-Security`、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`、`Cross-Origin-Opener-Policy`、`Cross-Origin-Resource-Policy`、`Reporting-Endpoints` 与带 `report-to`/`report-uri` 的 CSP（`/csp-report` 接收 POST 返回 204）；生产构建不发布 source map（`vite.config.ts` 显式 `sourcemap: false`）。
- 轻量 RUM 与链路追踪：BFF 出站请求注入 `X-Trace-Id` 与 W3C `traceparent`；RUM 仅采集脱敏后的页面路径模板、API 路径模板、状态码、耗时、错误名称/脱敏摘要、租户/区域 ID 与 traceId，不采集 L3 明文/请求体/堆栈；通过 `VITE_RUM_ENDPOINT` 配置上报地址（`navigator.sendBeacon`），未配置时仅保留内存缓冲。

## 附录 A 告警 Runbook 索引（STD-OPS-001 附录 A 模板）

> 最近演练列记录本地桌面演练/健康检查核对结果；“归 M6”表示尚未在目标生产环境演练。每条告警对应 Runbook ID 必须在上线前补充演练日期与结果。

| Runbook ID | 关联告警 | 影响 | 判断 | 止损 | 恢复 | 升级 | 证据 | 最近演练日期与结果 |
|---|---|---|---|---|---|---|---|---|
| RB-OPS-01 | `ControlPlaneDown`、控制面健康失败 | 门户、鉴权、BFF 与配置下发不可用 | `up{job="control-plane"}==0` 持续 2 分钟或 `/api/v1/health` 非 UP | 检查数据库连接、最近变更并回滚；必要时切换只读/摘流 | 恢复实例后确认健康 UP 与登录/BFF 正常 | §6 值班升级；P1 立即升级 | 容器状态、健康响应、日志、traceId、发布 run | 2026-12-27 本地健康检查通过（见附录 C）；生产归 M6 |
| RB-OPS-02 | `DataPlaneDown`、数据面检测/处置异常 | 区域采集、检测与处置中断 | 数据面 `up=0` 或核心指标异常 | 检查容器/日志/Kafka/数据库，停止自动处置（必要时急停） | 恢复后确认事件入库、检测结果与对账收敛 | P1/P2 按 §6 升级开发/运维 | 日志、指标、traceId、事件/结果抽样 | 2026-12-27 本地容器运行检查通过（附录 C）；生产归 M6 |
| RB-OPS-03 | `ApiAvailabilityDegraded` / `ApiAvailabilityCritical` | 控制面 API 可用性下降 | 5 分钟可用性低于 99.9%/99.5% | 查 `up`、错误率与最近发布，必要时按 §4 回滚 | 确认错误率恢复与 SLO 刷新 | 按 §6 升级；P1 立即升级 | API 指标、错误日志、traceId | 2026-12-27 本地健康端点 200（附录 C）；生产归 M6 |
| RB-OPS-04 | `DetectionLatencyP95Warning` / `DetectionLatencyP95Critical` | 检测延迟超标 | 检测 P95 >5s/>10s | 检查规则复杂度/下游写入，必要时按 §4.1 回滚规则 | 确认延迟恢复并在预算内 | P2/P1 按 §6 | 延迟指标、规则版本、日志 | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-05 | `EnforcementSuccessRateWarning` / `EnforcementSuccessRateCritical` | 处置成功率下降或批量失败 | 5 分钟成功率 <99%/<95% | 停止自动处置/触发补偿回滚，禁止重复下发同一 `command_id` | 回读结果与设备可达性确认，恢复自动处置需审批/留痕 | P1 按 §6；批量误阻断升级三级 | 回读结果、命令 ID、设备日志、审计 | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-06 | `RegionSyncLagWarning` / `RegionSyncLagCritical`、区域断网/对账失败 | 区域与中心状态漂移或区域离线 | `tcgp_reconciliation_diff>0` 持续 5/30 分钟、心跳丢失 | 区域继续本地闭环；中心侧检查在线/ACK，禁止手工修改本地策略 | 恢复链路后重推期望版本并完成对账/冲突确认 | P1/P2 按 §6；30 分钟未收敛升级 | 对账差异、审计链、同步版本、日志 | 2026-12-27 文档桌面推演；生产 72h 归 M6 |
| RB-OPS-07 | `Slo*FastBurn`、`Slo*SlowBurn`、`Slo*BudgetExhausted` | 错误预算燃烧或耗尽、发布冻结 | 燃烧率超阈值或 30d 达标比例低于 SLO | 暂停非紧急发布；按指标定位并优先恢复可靠性/回滚最近变更 | `POST /api/v1/slos:evaluate` 刷新；冻结解除按滞回或 ADMIN 手动并写审计 | 按 §6；冻结影响发布时通知发布负责人 | SLO 报告、错误预算、发布冻结记录 | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-08 | Kafka/Outbox 积压、死信/背压/死信告警 | 采集/检测/处置投递延迟或丢失风险 | 消费位点、分区倾斜、死信/背压指标超阈值 | 扩容消费者或限流上游，禁止直接重置位点；保留死信证据 | 积压消化、重放/对账完成且指标恢复 | P1/P2 按 §6，升级数据面负责人 | 位点、积压指标、死信 ID、重放审计 | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-09 | 证书到期预警、备份失败/恢复异常、磁盘/容量告警 | TLS 中断、数据无法恢复或存储耗尽 | 证书 ≤7/30 天、备份任务失败、磁盘水位超阈值 | 续期/替换证书；暂停写入或扩容前先保护现场；按 §5.2–§5.4 恢复 | 验证证书链/服务健康、备份完整性/审计链与容量恢复 | P1/P2 按 §6 | 证书指纹、备份日志、容量曲线、恢复报告 | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-10 | 审计链断裂、根哈希锚点异常、WORM/归档失败 | 审计不可信、合规留存受阻 | 链校验失败、锚点/归档/删除证明异常 | 冻结相关审计写入并保留现场，禁止绕过；按 §4.2/§4.7 处置 | 按规范重建/修复并记录事件，校验链连续 | P1 立即升级安全/审计与三级 | 审计校验输出、链域/序号、封存证据 | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-11 | `NOTIFICATION_FAILED`、规则/策略/配置同步校验失败 | 通知未送达或期望状态未生效 | Webhook 重试耗尽、降级日志、`RULE_COMPILE_FAILED`/`POLICY_SYNC_REJECTED`/`CONFIG_SYNC_REJECTED` | 回退最近变更版本；检查外部通道/Secret/网络；保留旧版本 | 重新同步并确认 ACK/校验通过，补发通知 | P2 按 §6，升级通知/规则负责人 | 告警事件、投递日志、同步版本/ACK | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-12 | 急停/只读/模型漂移/安全事件/break-glass 告警 | 自动处置失控、模型异常或应急访问风险 | 急停开启、漂移超阈值、P1 安全告警或异常 break-glass | 按 §4.12 急停、§4.57 模型回滚/只读、§7.3.3 吊销应急会话 | 确认处置停止/模型恢复、事件结束更换校验器并复核 | 立即升级值班主管、安全与三级 | 审批编号、操作审计、模型/规则版本、24h 复核记录 | 2026-12-27 文档桌面推演；生产归 M6 |

## 附录 B 运维检查清单

### B.1 发布前与 Go/No-Go 检查

- [ ] 版本号、变更类型与 Release Notes 已确认，无内部链接/主机名/敏感数据
- [ ] `make verify-strict`、`make contract-check`、`make release-check TAG=vX.Y.Z` 通过
- [ ] 镜像使用不可变 digest，无 `latest`；4 份 SBOM、Chart、前端包与 `release-digests.txt` 可核对
- [ ] 数据库迁移已单独验证并具备前向兼容/回滚方案，回滚脚本可用
- [ ] 发布审批（`prod` Environment）、漏洞 SLA 作业与变更单记录完整
- [ ] 监控/告警/SLO/Runbook/值班表就绪，告警已关联附录 A 的 Runbook ID
- [ ] 备份与恢复演练达标，证书/密钥/账号权限完成交接
- [ ] 运维管理手册与用户使用手册已评审并完成对应培训/演练记录

### B.2 巡检、灾备与应急检查

- [ ] 每日：证书到期、磁盘水位、Kafka/Outbox 积压、数据库复制、备份结果、对账差异、审计链校验均有自动报告
- [ ] 每周/每月/每季度/每半年巡检按 §9.5 完成并关闭异常项
- [ ] 备份恢复/主备切换/回滚演练按 §9.3 完成，实际 RPO/RTO 与改进项已归档
- [ ] 证书、API Key、名单 DEK、设备 HMAC 盐、Vault/KMS 与 break-glass 按 §9.4 完成轮换/复核
- [ ] 事件按 §9.6 完成止损、24h 初步复盘与 5 工作日无责复盘，改进项进入 backlog 并验证闭环
- [ ] 健康检查命令与关键接口验证通过（本地形态 D 可执行 `docker compose ps` 与 `curl -sk https://127.0.0.1/api/v1/health`）

## 附录 C 文档评审、培训与演练记录

| 日期 | 类型 | 参与角色 | 范围与内容 | 结果 | 改进项/备注 |
|---|---|---|---|---|---|
| 2026-12-27 | 文档自审 + AI 复核 | 开发者（归口/下游消费者/测试视角） | 本手册 V2.0 与 `docs/user-manual.md` V1.0 元数据、结构、链接、脱敏、权限/审计覆盖检查 | 通过（自审 + AI 复核；`check_docs.py` PASS、`test_check_docs.py` 12 项通过；按 STD-DOC-001 §8 留记录） | 生产环境演练与真实企业 IdP/KMS 现场验收归 M6 |
| 2026-12-27 | 运维本地演练 | 开发者 | 本地形态 D 只读健康检查：`docker ps` 查看 `tcgp-prod-*` 容器状态，`curl -sk https://127.0.0.1/api/v1/health` 与门户首页返回 200 | 通过（gateway/frontend/control-plane/postgres/kafka healthy，data-plane 运行） | 不执行写入与生产变更；下次结合 M6 目标环境补充现场演练 |
| 2026-12-27 | 用户手册演练 | 开发者 | 前端帮助菜单入口与用户手册章节核对：前端全量单测与门户链接断言（`PortalLayout.test.tsx` 4 项、`i18n.test.ts` 11 项，含运行手册/用户手册链接 href）及 `pnpm lint`/`pnpm typecheck` | 通过（前端全量单测 33 文件 / 190 用例通过；帮助菜单含运行手册与用户手册链接） | 与用户手册附录 D 同步记录；生产环境最终用户培训归 M6 |
