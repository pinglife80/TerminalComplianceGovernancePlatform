# Runbook

部署、回滚与故障处置手册。所有生产变更必须先在 staging 验证，并记录变更单号。

> 当前边界（2026-12-23，M2-03 本地验证）：M1 已完成重新验收，最终代码验证基线为 `main@1787fb2691169465b870bbc0251f6bc267f24f6d`，main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892) 全绿（命令矩阵见 [final-acceptance.md](final-acceptance.md)）。#148 已按用户授权以本地单节点 K3s `tcgp-staging` 完成部署、迁移、NetworkPolicy、四类真实 staging smoke 与重启恢复验证（记录与边界见 [staging-k3s.md](staging-k3s.md)）；本地单节点 K3s **不等同于托管云 staging/生产集群**。真实单区域 Compose 主链、恢复演练与 2,000 终端性能基线的最终 SHA 证据已归档（见 §3.5、§3.6 与 [recovery-drill.md](recovery-drill.md)、[perf-baseline.md](perf-baseline.md)），历史 demo 输出不替代验收；本文生产部署、证书、Ingress 控制器与外部服务内容仅描述已有配置、本地验证结果或目标约定，不代表已在托管云/生产环境验证（Ingress 控制器与 cert-manager TLS 未在本地集群验证）。区域 72 小时自治/恢复后 5 分钟对账属于 M3 目标；当前没有告警自动创建 Issue 能力，真实企业 IdP 接入与生产 Vault 现场接入尚未完成（OIDC 协议、组映射与会话本地技术准备已完成并经本地标准 OIDC 测试 IdP 验证，见 §3；数据面 Vault Transit KMS 适配器已实现并经本地契约测试，见 §7.3.1；企业 IdP/KMS 现场联调与 break-glass 现场验证归 M4-08）。M2-03 已在本地 Compose 完成 Prometheus/Alertmanager 规则、签名 Webhook 失败重试降级、维护窗口延迟通知、死信容量告警、静默与 trace/日志脱敏演练（见 §5.1、§7.2 与 [metrics.md](metrics.md)）；外部商业 APM/告警通道与目标集群采集仍由 M4-08 现场接入验收。

## 1. 本地启动

```bash
docker compose -f deploy/compose/docker-compose.dev.yml up -d --build
make contract-check
make verify
make smoke
```

> **本机端口冲突时**：开发 Compose 默认映射 `postgres 5432`、`redis 6379`、`kafka 9092`、`control-plane 8080`、`data-plane 8081`、`frontend 5173`。若这些端口已被其他服务占用（例如本机 `8080/8081` 被 akvorado-traefik、`6379` 被其他 redis 占用），`docker compose up` 会在创建容器阶段因 `Bind for ... failed: port is already allocated` 中断，表现为部分容器处于 `Created` 状态。使用本地 override 改绑应用端口并关闭基础设施宿主机端口暴露即可（容器内部服务名与端口不变）：
>
> ```bash
> cat > /tmp/tcgp-ports.override.yml <<'YAML'
> services:
>   postgres:
>     ports: !override []
>   redis:
>     ports: !override []
>   kafka:
>     ports: !override []
>   control-plane:
>     ports: !override ["127.0.0.1:18080:8080"]
>   data-plane:
>     ports: !override ["127.0.0.1:18081:8081"]
>   frontend:
>     ports: !override ["127.0.0.1:15173:8080"]
> YAML
> docker compose -f deploy/compose/docker-compose.dev.yml \
>   -f /tmp/tcgp-ports.override.yml up -d --build
> ```
>
> 此时访问入口为：Web `http://127.0.0.1:15173`、控制面 `http://127.0.0.1:18080`、数据面 `http://127.0.0.1:18081`；`control-plane`/`data-plane` 的容器内通信仍使用 `control-plane:8080`、`data-plane:8081`、`postgres:5432`、`kafka:9092`。停止栈使用同一组 `-f` 参数执行 `down -v --remove-orphans`。

> 本地开发/测试资源建议（默认本地自建，不需要托管云或生产级资源）：轻量编码/单服务建议至少 4 vCPU / 8 GiB RAM（工程建议，未作为项目验收基线）；完整 Compose 主链、E2E、恢复演练与本地 K3s staging 的最小推荐基线为 **8 vCPU / 30 GiB RAM / 100 GiB 可用 SSD**（磁盘为建议值；8 vCPU / 30 GiB 已在 M1 主链、恢复与 2,000 终端基线实测通过）；更高本地压测或并行环境建议 16 vCPU / 64 GiB 并独占主机。A/B/C 目标生产形态、最小约束、优劣与本地/目标性能测试推荐统一见 [deployment-topologies.md](deployment-topologies.md)。

前端：Compose 已包含 `frontend` 容器（Nginx 静态托管 `dist` 并将 `/api` 反向代理到 `http://control-plane:8080`，端口 5173）。本地开发 Compose 通过显式构建参数 `VITE_AUTH_MODE=dev-headers` 启用测试身份选择器，与 demo Profile 的 trusted headers 配合用于本地联调；生产发布流水线与默认 `docker build` 不传该参数，生产构建默认不启用测试身份选择器（需使用 OIDC 或按测试身份注入方式联调）。如需 Vite 热更新开发，先停止 Compose frontend 服务，再执行 `cd frontend && pnpm install && pnpm dev`（默认使用本地测试身份选择器，可显式 `VITE_AUTH_MODE=dev-headers`；`/api` 代理目标按控制面实际端口调整，默认 Compose 为 8080，本机端口覆盖时可能为 18080），或为控制面启用 OIDC 后使用正式登录流程。容器内构建也可单独验证（默认不启用测试身份选择器；本地仅联调可显式传 `--build-arg VITE_AUTH_MODE=dev-headers`，禁止用于生产）：
```bash
docker build -f frontend/Dockerfile -t tcgp-frontend:local .
docker run --rm -p 15173:8080 tcgp-frontend:local
```
控制面：Compose 以 `demo` Profile 启动控制面（端口 8080），提供仅本地使用的审计写入端点；BFF 通过 `DATA_PLANE_URL`（默认 `http://localhost:8081`，Compose 内为 `http://data-plane:8081`）聚合区域数据面只读接口。
数据面：Compose 以 `DEMO_MODE=true` 启动数据面（端口 8081），挂载 `tests/e2e/rules` 演示规则；E2E 旅程端点 `POST /api/v1/demo/journey` 仅在 demo 模式注册。配置 `POSTGRES_DSN` 时额外暴露 `GET /api/v1/devices`、`GET /api/v1/compliance-results`、`GET /api/v1/actions` 只读查询端点与 `GET /api/v1/devices/{deviceIdHash}/sensitive?field=hostname|ip|mac`（L3 明文短时解密，must 经控制面 `device:sensitive:read` 鉴权与审计），由控制面 BFF 聚合。

门户 Web 联调（M1 六页 + M3-11 门户运营页面）：前端 7 个页面分别为设备资产、检测结果、处置状态（含待审批列表/详情、通过/拒绝、双人复核/单人替代、生效窗口与幂等重放）、告警中心（列表/详情、ACK/ESCALATE/RESOLVE/CLOSE、409 非法迁移与通知失败告警）、规则治理、审计查询与 M1 运行验证，所有请求仅经控制面 BFF `/api/v1/**`。本地 DEV（`cd frontend && pnpm dev`）或本地 Compose 显式 dev 构建参数（`VITE_AUTH_MODE=dev-headers`）保留测试身份选择器并透传 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`/`X-User-Id`；生产构建默认（`pnpm build`/发布镜像，未传该参数）不启用测试身份选择器，门户通过 `GET /api/v1/auth/session` 获取服务端会话派生租户/区域/角色，不发送或信任伪造身份头，登录/登出/刷新走 `/api/v1/auth/login|callback|refresh|logout`，写请求携带 `Idempotency-Key` 与双提交 `X-CSRF-Token`；OIDC 未启用或 401/503 时按登录页状态提示且不降级测试身份。`/runtime` 聚合 `GET /api/v1/bff/runtime`（控制面 + 数据面 health/ingest/detection/enforcement/metrics）并可触发 `POST /api/v1/demo/journey?failure=command_rejected|readback_mismatch`，成功后设备、检测结果、处置指令与审计记录均可在对应页面联调查看；`/actions` 审批调用 `POST /api/v1/actions/{actionId}:approve`；`/alerts` 调用 `GET /api/v1/alerts`、`GET /api/v1/alerts/{alertId}` 与 `POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close`；`/rules` 提供 `GET /api/v1/rules:releases`、校验、发布、审批、ACK 与回滚；`/audit` 调用 `GET /api/v1/audit` 与 `GET /api/v1/audit:verify`。角色对应关系：中心管理员=ADMIN（全部权限，含规则写入、告警写入与敏感查看）、区域运营=OPERATOR（含 `device:sensitive:read`、`enforcement:execute`、`alert:write`，无 `rule:write`）、审计员=AUDITOR（含 `audit:export`、`alert:read`，无敏感查看/告警写入）、只读观察员=VIEWER（仅只读权限）；默认 L3 脱敏，查看明文必须由服务端鉴权并写入审计链；审批/告警操作前后端均写审计，前端提示审计结果并提供审计查询入口。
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
| `POSTGRES_DSN` / `KAFKA_BROKERS` | 空 | 两者同时配置时启用区域 PostgreSQL + Outbox + Kafka 持久化模式 |
| `DETECTION_OUTBOX_TOPIC` | `detected.results` | 检测结果 Kafka topic；CloudEvents type 为 `tcgp.compliance.result.v1` |
| `DETECTION_OUTBOX_INTERVAL` / `DETECTION_OUTBOX_BATCH_SIZE` | `1s` / `100` | relay 轮询间隔与单批读取上限 |
| `DETECTION_STORE_ATTEMPTS` / `DETECTION_OUTBOX_PUBLISH_ATTEMPTS` | `3` / `3` | 数据库写入与单轮 Kafka 投递重试次数 |
| `DETECTION_OUTBOX_BACKOFF` | `100ms` | 写入与投递的指数退避基数 |
| `DETECTION_RESULT_PATH` | 空 | 未配置 PostgreSQL 时的检测结果 NDJSON；为空时仅进程内幂等 |
| `DETECTION_EVENT_PATH` | 空 | 未配置 Outbox 时的事件 NDJSON；为空时仅计数 |
| `DETECTION_BUDGET` / `DETECTION_P95_BUDGET` | `2s` / `100ms` | 单事件评估预算与 P95 基线 |
| `ENFORCEMENT_APPROVAL_TTL` | `24h` | 待审批决策截止时长；逾期动作转 `REJECTED/EXPIRED` 并写审计，不可执行 |
| `ENFORCEMENT_EFFECTIVE_WINDOW` | `24h` | 审批通过后的默认生效窗口；到期自动回滚并写审计，续期必须重新审批 |
| `ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS` | `2` | 双人复核所需不同审批人数（仅支持 1 或 2；同一审批人重复提交幂等） |
| `ENFORCEMENT_SINGLE_OPERATOR_MODE` | `false` | 单人项目替代双人复核：阈值降为 1，审批必须提交 `changeTicket` 并在 `action_approval` 与审计记录声明；生产启用需变更单授权 |
| `ENFORCEMENT_WORKER_INTERVAL` | `2s` | 审批通过动作恢复执行与到期清理周期 |
| `ALERT_WORKER_INTERVAL` | `2s` | 告警同步/自动升级/到期通知处理周期 |
| `ALERT_ESCALATE_HIGH` / `ALERT_ESCALATE_CRITICAL` | `15m` / `5m` | NEW 告警未确认自动升级阈值 |
| `ALERT_NOTIFY_MAX_ATTEMPTS` / `ALERT_NOTIFY_BACKOFF` | `3` / `1s` | 通知失败重试次数与指数退避基数 |
| `ALERT_WEBHOOK_URL` / `ALERT_WEBHOOK_TIMEOUT` | 空 / `3s` | 可选通知 Webhook；外部通道联调留待 M4-08（原 M2-03），M2 验证本地告警规则与降级；生产关闭或指向可信内网通道 |
| `ALERT_WEBHOOK_SECRET` / `ALERT_WEBHOOK_SECRET_FILE` | 空 | 可选 Webhook HMAC-SHA256 签名密钥（`X-TCGP-Timestamp` + `X-TCGP-Signature`）；仅由 Secret 注入，禁止写入仓库/ConfigMap/日志 |
| `ALERT_MAINTENANCE_WINDOWS` / `ALERT_MAINTENANCE_WINDOWS_FILE` | 空 | 告警维护窗口 JSON 数组（`name`、`startsAt`/`endsAt` RFC3339、可选 `sources`/`levels`/`kinds`/`note`）；两者互斥，解析失败启动失败 |
| `ALERT_CAPACITY_BACKPRESSURE_THRESHOLD` / `ALERT_CAPACITY_DLQ_THRESHOLD` | `1000` / `100` | 接入背压/死信容量告警阈值 |
| `ALERT_CERT_WARNING` | `720h` | 采集证书到期预警窗口 |

采集 TLS/mTLS 约束：最低 TLS 1.2，代码不提供跳过证书校验开关；证书与私钥只通过文件路径从集群 Secret 挂载注入，生产 Helm values 不得出现证书内容。Kubernetes 部署需通过 `extraVolumes`/`extraVolumeMounts` 挂载只读 Secret，并把监听端口加入 `extraPorts` 与 `additionalFrom`（设备网段白名单）；示例值只写路径，不写密钥。校验脚本 `scripts/release/test_helm.py` 与 Go 测试覆盖自签 CA、错误 CA、mTLS 缺证书拒绝、重连、缺文件/非法配置与 HTTPS 强制；本地 Compose/CI 仍可使用 `http://pull-fixture` 与明文 Syslog，生产不得复用。

检测默认关闭。本地启用示例：
`DETECTION_RULES_PATH=../control-plane/src/main/resources/rules/samples DETECTION_IDENTITY_PEPPER=<32 字节以上> DETECTION_HMAC_KEY=<独立 32 字节以上密钥> go run ./cmd/dataplane`。
规则按 ID 取最高版本；同一 `event_id + rule_id + rule_version` 只产生一条结果。

高风险动作审批（M2-04 #189）：试点默认关闭未经审批的自动阻断，`BLOCK`/`QUARANTINE`/`VLAN_MOVE`/`PORT_ISOLATE` 等设备动作在 FAIL 检测结果后先持久化为 `CREATED + approval_state=PENDING`，未审批/拒绝/逾期/生效窗口外均不会进入设备执行。审批统一经控制面 `POST /api/v1/actions/{actionId}:approve`（需 `enforcement:execute` 权限与 `Idempotency-Key`，请求体 `approved`、`note`、可选 `validUntil`/`changeTicket`，控制面写入 `action.approve` 审计并经区域内部端点转发）；数据面将审批申请、审批/拒绝、审批逾期、生效窗口到期回滚写入区域审计哈希链，并在 `ENFORCEMENT_WORKER_INTERVAL` 周期内恢复已审批动作及执行到期清理。默认双人复核要求 2 名不同审批人；`ENFORCEMENT_SINGLE_OPERATOR_MODE=true` 时降为 1 人且必须填写 `changeTicket` 声明单人替代。生效窗口到期对 `EFFECTIVE` 动作自动补偿回滚，续期必须重新审批。本地/CI 主链 E2E 使用单人替代声明（`CHG-E2E-*`）覆盖待审批、审批执行、拒绝、逾期与窗口到期回滚；生产区域 Helm values 不默认开启单人模式，按组织审批能力显式配置。

告警生命周期与通知（M2-04 #190 / M2-03 本地验证）：区域数据面通过 V10 迁移持久化 `alert`、`alert_event`、`alert_notification`（租户/区域 FORCE RLS）。状态机为 `NEW → ACKNOWLEDGED → ESCALATED → RESOLVED → CLOSED`，允许 `NEW → RESOLVED`（自动恢复），其余迁移返回 409；去重键对活跃告警聚合计数，按级别阈值自动升级未确认告警。控制面接口为 `GET /api/v1/alerts`、`GET /api/v1/alerts/{alertId}`、`POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close`（需 `alert:read`/`alert:write` 与 `Idempotency-Key`，写控制面 `alert.*` 审计）；区域审计链记录 `alert.created/acknowledged/escalated/resolved/closed`、`alert.notification.failed` 与 `alert.notification.deferred`。Worker 周期同步 `action_alert` 为处置/对账告警、监控未发布 outbox 投递失败、接入背压/死信阈值与配置证书到期（`INGEST_SYSLOG_TLS_CERT_FILE`/`INGEST_PULL_CLIENT_CERT_FILE`）；告警创建与迁移生成通知任务，失败按 `ALERT_NOTIFY_BACKOFF` 指数退避重试至 `ALERT_NOTIFY_MAX_ATTEMPTS`（默认 3 次）后降级到日志渠道，并生成 `NOTIFICATION_FAILED` 告警与审计，不吞错。Webhook 配置密钥时按 `HMAC-SHA256(secret, timestamp + "." + payload)` 输出 `X-TCGP-Timestamp`/`X-TCGP-Signature`，接收方校验时间窗与签名；无密钥或非可信内网通道不得用于生产。维护窗口命中告警时保留 `alert/alert_event` 与 `alert.created` 审计，通知保持 `PENDING`、不消耗重试次数并延迟到窗口结束补发，同时写 `alert.notification.deferred`；配置示例（时间必须为当前维护窗口，禁止长窗口覆盖 P0/P1）：
```json
[{"name":"CHG-2026-001 区域维护","startsAt":"2026-12-23T00:00:00Z","endsAt":"2026-12-23T02:00:00Z","sources":["CAPACITY"],"levels":["HIGH"],"kinds":["INGEST_DEAD_LETTER"],"note":"变更单 CHG-2026-001"}]
```
演练：在 staging/本地制造一次处置失败或回读不一致告警，使用控制面 API 依次确认、升级、解决、关闭并查询 `alert_event` 与 `audit_record`；可重复执行 `bash scripts/release/observability-drill.sh` 覆盖 Prometheus/Alertmanager、签名 Webhook 失败重试降级、维护窗口延迟补发、死信容量告警与静默，证据归档 `.artifacts/m2-03-obs/`。外部商业通知通道与升级对象由 M4-08 现场接入（M2-03 验证本地告警规则、通知降级与演练记录）。

OIDC 认证（M2-02 本地技术准备 #207/#208）：控制面 BFF 已实现 OIDC Authorization Code + PKCE（`state`/`nonce`/`code_verifier` 一次性事务 Cookie 绑定）、发现文档与 JWKS 校验（`iss`/`aud`/`exp`/`nbf`/`nonce`，60 秒时钟偏差，未知 `kid` 强制刷新 JWKS 支持轮换窗口）、组映射与拒绝用例（未匹配组/缺组/缺 MFA 默认拒绝，ADMIN 组必须独占，多组取权限并集）、租户/区域声明校验、`HttpOnly + Secure + SameSite=Lax` 会话 Cookie（绝对 8h/空闲 30m）、写请求双提交 CSRF、RP-initiated 登出与单次刷新令牌轮换。接口：`GET /api/v1/auth/login`（302 跳转 IdP 并写短期 `TCGP_AUTH_TX`）、`GET /api/v1/auth/callback`（302 返回门户并下发 `TCGP_SESSION`/`TCGP_CSRF`）、`GET /api/v1/auth/session`、`POST /api/v1/auth/refresh`、`POST /api/v1/auth/logout`（后两者需 `Idempotency-Key` 与 `X-CSRF-Token`）；未启用 OIDC 时返回 503。启用配置（`tcgp.auth.oidc.*` / `AUTH_OIDC_*`）：`AUTH_OIDC_ENABLED=true`、`AUTH_OIDC_ISSUER`、`AUTH_OIDC_CLIENT_ID`、`AUTH_OIDC_CLIENT_SECRET`（仅由 Secret 注入）、`AUTH_OIDC_AUDIENCE`、`AUTH_OIDC_REDIRECT_URI`、`AUTH_OIDC_POST_LOGIN_REDIRECT`/`AUTH_OIDC_POST_LOGOUT_REDIRECT`、`AUTH_OIDC_SCOPE`、`AUTH_GROUP_CLAIM`（默认 `groups`）、`AUTH_OIDC_TENANT_CLAIM`/`AUTH_OIDC_REGION_CLAIM`/`AUTH_OIDC_AMR_CLAIM`、`AUTH_OIDC_COOKIE_SECURE`（默认 `true`，仅本地 HTTP 调试显式 `AUTH_OIDC_ALLOW_INSECURE_COOKIES=true`）、`AUTH_OIDC_SESSION_ABSOLUTE_TTL`/`AUTH_OIDC_SESSION_IDLE_TTL`/`AUTH_OIDC_AUTH_REQUEST_TTL`/`AUTH_OIDC_CLOCK_SKEW`/`AUTH_OIDC_HTTP_CONNECT_TIMEOUT`/`AUTH_OIDC_HTTP_READ_TIMEOUT`；组映射默认按 ADR-0006（`tcgp-security-admin`→ADMIN 独占、`tcgp-operator`→OPERATOR、`tcgp-auditor`→AUDITOR、`tcgp-observer`→VIEWER），可用 `tcgp.auth.oidc.group-mapping.*` 覆盖；ADMIN/AUDITOR 需要 `amr` 含 `mfa`/`otp`/`webauthn`/`hwk`。启动断言：启用 OIDC 时禁止与 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true` 并存，且要求 issuer/redirect-uri 为 https（除非显式允许不安全本地调试），缺少必填项或 Cookie 非 Secure 拒绝启动。会话建立后租户、用户与角色只取自服务端会话并忽略伪造的 `X-Tenant-Id`/`X-Roles`/`X-User-Id`，`X-Region-Id` 仅可选择会话授权区域并校验归属（越域 403 并审计）。登录成功/失败、登出、角色变更、CSRF 与区域越权均写控制面审计；refresh_token 必须单次使用并轮换，IdP 返回 `invalid_grant` 或缺失新 refresh_token 时撤销会话并审计拒绝；刷新响应若返回 `id_token`，必须保持相同 `sub`/`tenant_id` 并携带组与 `amr` 声明，映射被拒绝或身份不一致时撤销会话并写审计拒绝（不返回 `id_token` 时保留原会话声明仅轮换令牌）。运维验证：`OidcLoginFlowIntegrationTest` 使用本地标准 OIDC 测试 IdP 覆盖上述正向与拒绝用例，真实企业 IdP/AD、break-glass 与外部 KMS/Vault 接入仍由 #182 外部阻塞。

break-glass 应急账号（M2-02 本地代码路径）：控制面已实现单账号应急认证与管理端点：`POST /api/v1/auth/break-glass/activations`（ADMIN 发起）、`POST .../activations/{activationId}:approve`（两名不同 ADMIN 审批，请求人不可自批）、`POST .../activations/{activationId}:revoke`（紧急吊销并即时撤销全部应急会话）、`GET .../status`、`POST /api/v1/auth/break-glass/login`（仅在 ACTIVE 窗口内签发与 OIDC 同名的 `TCGP_SESSION`/`TCGP_CSRF` Cookie，不下发任何 IdP 令牌）。配置 `BREAK_GLASS_ENABLED`（默认关闭；启用必须同时启用 OIDC 且测试请求头关闭）、`BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS`、`BREAK_GLASS_CREDENTIAL_FILE`、`BREAK_GLASS_SESSION_TTL`（默认且上限 24h）、`BREAK_GLASS_APPROVAL_TTL`（默认 1h）；凭证为外部 Secret/KMS/Vault 挂载的 PBKDF2-SHA256 校验器 JSON（不含明文口令，不写入仓库/配置/日志）。激活申请/审批/吊销/过期、登录成功与失败、应急会话的每次操作均写控制面审计链（`auth.break-glass.request/approve/revoke/expire/login`、`break-glass.access`）并以 `CRITICAL`（P1）触发 `AuditAlertSink`（`BREAK_GLASS_*`）；应急会话忽略伪造身份请求头并继承 ADMIN 权限。本地标准 OIDC 测试 IdP 端到端演练（双人审批、自批拒绝、24h TTL/过期、错误口令拒绝、强制审计告警、吊销即时失效、无令牌泄漏）已通过；多副本共享激活/会话状态与离线双人审批现场流程由 M4-08 承接。

配置 `POSTGRES_DSN` 与 `KAFKA_BROKERS` 后，`tenant_id`/`region_id` 必须为 UUID。检测结果与完整 CloudEvent 在同一事务分别写入 `compliance_result`、`outbox`，relay 再投递 Kafka 并回填 `published_at`。数据库唯一约束保证进程重启后的幂等；Kafka 采用至少一次语义，消费方按 `result_id` 去重；设备事件使用稳定 `device_id_hash` 分区键，relay 通过数据库会话级设备锁保证多副本下同设备首投顺序。Kafka 失败保留 Outbox、累计 `attempts/last_error` 并持续重试，不在业务事务内远程发布。

Compose 使用独立 `tcgp_migrate` 执行 Flyway，数据面仅以 `tcgp_app` 连接；两者均为非超级用户、非 `BYPASSRLS`，应用账号不是表 owner。`db-roles` 一次性服务通过 `data-plane/tests/init_roles.sql` 幂等初始化角色，已有数据卷也会在迁移前完成授权。Task 4 提供 `enforcement.PostgresCommandStore` 与 `ingest.PostgresDeadLetterStore`/`DeadLetterReplayer` 服务接口：命令恢复必须传租户/区域作用域，采集 DLQ 查询分页上限为 200，重放保留 `event_id` 并要求下游按该 ID 幂等；尚未接入 Task 5 的生产主链或公开 HTTP 重放端点。真实应用角色反例脚本为 `data-plane/tests/verify_rls.sql`。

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

| 组件 | 端点 | 期望 |
|---|---|---|
| 控制面 | `GET /api/v1/health` | 200，`status=UP` |
| 控制面 | `GET /actuator/health` | 200，`status=UP` |
| 数据面 | `GET /api/v1/health` | 200，`status=UP` |
| 控制面 | `GET /api/v1/metrics` | 200，含 `rulesTotal`、`reconciliationDiff`（需租户/区域上下文） |
| 数据面 | `GET /api/v1/metrics` | 200，含 `throughput`、`detection_latency`、`enforcement` |
| 冒烟 | `make smoke` | 健康端点 + E2E 旅程（正常、设备拒绝、回读不一致）均 PASS |

## 3. 发布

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
   历史 v0.4.0/v0.5.0 在 #196 修复前创建、v0.6.0 在镜像安全门禁与 Chart 打包修复前创建，均缺少完整 Release 资产，不作为验收证据（`verify-release.sh` 会显式报缺失）。正式 [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1) 已在 `main@6ec88e3` 经 release-please 与 `prod` 环境人工审批后发布：7 个资产齐全、4 镜像固定 sha256 digest、cosign 签名与 SPDX SBOM attestation、多架构与 `verify-release.sh v0.6.1`（含 `CHECK_IMAGES=1`）自校验全部通过；发布镜像前强制 Trivy `CRITICAL,HIGH` 门禁并已修复基础镜像与 Tomcat CVE-2026-118028。目标环境的发布/回滚现场演练仍归 M4-08。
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
- 私钥与 ACME 账户密钥目标存放于集群 Secret（生产外部 Vault/KMS 见 [ADR-0004](adr/0004-kms-vault.md)），禁止写入 Git、镜像、日志或环境变量明文；数据面 Vault Transit 适配器已实现（M2-02），企业 Vault 现场配置与联调归 M4-08，不能仅凭 Secret 引用宣称落地。
- 目标证书有效期 90 天、到期前 30 天自动续期；续期失败的目标路径为 cert-manager 告警并转发至 IM 群，到期前 30 天仍未续期则升级一级值班。外部 IM 通道与演练由 M4-08 验收（原 M2-03 目标环境部分）。

### 3.2 选定部署形态（A/B/C 或 D/E）的生产部署目标与检查清单（Helm + Argo CD / Compose / K3s 单节点；本地 staging 已验证子集，目标环境验收归 M4-08）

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
2. 生产部署预检（原 M2-01 #213，只读；静态/本地验证属 M2，目标集群预检归 M4-08）：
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
     - 数据面 `tcgp-data-plane-secrets`：`POSTGRES_DSN`、`KAFKA_BROKERS`、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`（或挂载 `L3_VAULT_TOKEN_FILE`）；环境 values/config 需设置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID` 与 `L3_VAULT_ADDR` 等 Vault Transit 配置（M2-02 适配器与 HMAC 盐 KDF 已实现，企业现场 Vault 配置与联调归 M4-08；生产 profile 禁止 `L3_FAKE_KMS_*` 与 `DETECTION_HMAC_KEY`）
     - 区域迁移 `tcgp-region-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`
   - [ ] 集群前置：目标 namespace、IngressClass、cert-manager ClusterIssuer/DNS、Argo CD `Application` CRD 与 `tcgp` Project 就绪；如需指标采集，安装 Prometheus Operator 后开启 `serviceMonitor.enabled=true` 并配置 `serviceMonitor.additionalLabels`（`frontend` 不得启用；control-plane 路径 `/actuator/prometheus`、data-plane 路径 `/metrics`）。ServiceMonitor 模板与静态渲染由 `test_helm.py` 验证；目标集群采集由 M4-08 验收（原 M2-03 #183）。
   - [ ] 网络与安全：NetworkPolicy egress/CIDR、设备网段、Kafka/数据库端口、Syslog TLS mTLS 端口与 Secret 文件挂载、镜像拉取 Secret；无明文密钥或测试桩进入生产 profile。
   - [ ] 迁移与发布：Flyway Job 作为 Helm/Argo CD PreSync hook 执行；首次部署与重复部署/迁移幂等证据归档；回滚目标版本、回滚步骤与通知对象确认。
   - [ ] 备份与演练：目标环境备份/恢复、故障切换与重建演练按 M4-08 执行并归档原始输出；M2-05 负责备份/恢复脚本与本地演练；发布后按 §3.4 执行四类 smoke，留存当前 SHA、集群版本、values、digest 与输出。
4. 通过 Argo CD 应用 `deploy/argocd/application-center.yaml` 与各区域复制替换后的 `application-region-template.yaml` 部署；自动同步关闭 prune、保留 selfHeal 检测漂移，删除资源需人工确认。目录约定见 [deploy/argocd/README.md](../deploy/argocd/README.md)。
### 3.2.1 M3 本地多区域开发拓扑（M3-01 开发态验证）

M3-01 开发阶段使用单集群内独立命名空间模拟“中心控制面 + 3 区域数据面”，不依赖真实多区域生产网络；目标 3 区域环境与生产级容量/隔离复验归 M3-10 收尾专项与 M4-08。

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
- 验证边界：该脚本与回归测试验证部署清单、区域路由配置、命名空间隔离、NetworkPolicy 控制通道及重复渲染一致性；多区域真实网络、中心 20 区域/200 万终端容量与跨区域事件通道在 M3-10/M4-08 专项验收。

5. 生产 values 显式关闭 demo Profile、`DEMO_MODE=false`，并由网关/Ingress 终止 TLS；控制面通过 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false` 默认关闭测试身份请求头，关闭态下非健康检查请求返回 401 `AUTH_401`（fail-closed）。本地 demo、测试 profile、staging 覆盖层与恢复演练显式开启该开关。真实企业 IdP 接入尚未完成，禁止把替换 values/Secret 视为已接入；OIDC 协议、令牌校验、组映射与会话本地技术准备已完成并有本地标准 IdP 测试覆盖，仍需完成企业 IdP/AD 对接、break-glass 流程、外部 KMS/Vault 与目标环境验证后，才可按正式身份方案放开业务访问。域名与证书占位按 §3.1 替换。

### 3.3 一次性数据库迁移验证（非集群验收）

前置条件：本机具有 Docker CLI、可用 Docker daemon，并能拉取 PostgreSQL/Flyway 镜像。脚本读取 Chart 内的 `control-plane`、`data-plane` 迁移目录，可用 `POSTGRES_IMAGE`（默认 `postgres:16-alpine`）与 `FLYWAY_IMAGE`（默认 `flyway/flyway:10.20.1`）覆盖镜像：

```bash
POSTGRES_IMAGE=postgres:16-alpine \
FLYWAY_IMAGE=flyway/flyway:10.20.1 \
bash scripts/release/test-migrations.sh
```

脚本在一次性 PostgreSQL 容器中创建 `tcgp_control`、`tcgp_data`，分别执行两次空库/重复迁移，断言成功迁移数保持当前数量（M2 基线 2/11；M3 新增控制面 V3/V4/V5 与数据面 V12/V13/V14/V15/V16/V17/V18 后为 5/18），并检查两类角色的表隔离（含名单 4 张表、审计归档 3 张表（含删除证明索引）、独立误报 3 张表与准入状态表归属数据面、区域锚点与报表 3 张表归属控制面）；退出时自动清理容器。它只验证本地迁移与角色表边界，不验证真实应用账号的 RLS 反例、Helm/Argo CD PreSync 或 staging/生产数据库。M2 基线记录见 [恢复演练报告](recovery-drill.md) 与 `.artifacts/recovery/migrations-*.log`；后续通过记录仍须附当前 SHA 与原始输出，不能以脚本存在代替验证结论。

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
- Web：`tests/e2e/staging-web.sh`（对已部署前端执行 Playwright 真实旅程与门户页面五态/axe/安全回归；生产构建不启用测试身份选择器，需按目标环境 OIDC 或测试注入方式配置）；
- 恢复：`tests/e2e/staging-recovery.sh`（控制面/数据面 Pod 真实重启后规则状态、持久数据与审计链保持）。

四类命令均可用 `STAGING_MAINLINE_SMOKE_CMD`、`AUTHORIZATION_SMOKE_CMD`、`WEB_SMOKE_CMD`、`RECOVERY_SMOKE_CMD` 覆盖为真实等价命令，经 `bash -c` 执行，任一步失败即返回非零并阻断发布。不得用 `true`、`echo` 或历史 demo 输出冒充子命令结果。脚本名称或最终 PASS 文案本身不构成证据；执行后必须留存当前 SHA、集群版本、values、digest 与四类检查的原始输出（本地单节点 K3s 验证记录与边界见 [staging-k3s.md](staging-k3s.md) 与 [final-acceptance.md](final-acceptance.md)）。

### 3.5 恢复演练（本地真实主链，非集群恢复验收）

前置条件：Docker CLI 与可用 daemon、Go、Python3；脚本使用独立 Compose 项目 `tcgp-recovery-drill`、独立端口（默认控制面 28180、数据面 28181、Syslog 11524、PostgreSQL 25442），结束后默认清理容器与卷；设置 `DRILL_KEEP_STACK=1` 可保留现场。脚本通过覆盖层 `tests/e2e/docker-compose.recovery.yml` 让控制面使用独立 `tcgp_control` 库执行真实 Flyway 迁移（无 demo profile），并按以下顺序验证：空库/重复迁移与不可逆声明、真实 Syslog/HTTP Pull 主链、设备拒绝与回读补偿、控制面与数据面真实重启、命令 PENDING/RUNNING/RETRYING/COMPENSATING 跨进程恢复、重试耗尽、DLQ 跨重启持久与幂等重放、审计内容篡改/删尾/整链删除检测与告警、审计待补写事件跨重启自动落链。原始日志、Go 集成测试输出、数据库快照与最终校验写入 `.artifacts/recovery/`：

```bash
bash scripts/release/recovery-drill.sh
```

演练只覆盖单区域 Compose 真实主链（含本地模拟适配器与本地 fake KMS），不替代本地单节点 K3s staging（另见 [staging-k3s.md](staging-k3s.md)）、真实设备、外部 KMS 或跨区域灾备验证。2026-12-22 已在最终代码基线 `1787fb2` 重跑通过，逐项前置状态、故障注入、恢复动作、最终状态与原始输出见 [恢复演练报告](recovery-drill.md)；通过结论必须附当前 SHA、原始日志与数据库前后状态，不能仅凭脚本存在或 PASS 文案。

### 3.6 2,000 终端真实主链性能基线

前置条件：Docker CLI 与可用 daemon、Python3；脚本使用独立 Compose 项目 `tcgp-perf-baseline`、独立端口（默认控制面 28280、数据面 28281、Syslog 11534），结束后默认清理容器与卷；`PERF_KEEP_STACK=1` 可保留现场。脚本先发布真实规则，再以 1,000 个合成终端经 Syslog UDP、1,000 个合成终端经 HTTP Pull（按计划时间始终只交付一次，避免重复拉取污染）在同一计划窗口内各产生 1 条未授权 USB 事件，持续采样 Outbox 未发布数量、PostgreSQL/Kafka/数据面资源并输出逐事件原始 CSV：

```bash
bash scripts/release/perf-baseline.sh
```

默认参数为 `PERF_DEVICES=2000`、`PERF_WINDOW_MS=90000`（约 22 事件/秒的 2,000 终端基线）、`PERF_ENFORCE=1`；可用 `PERF_DEVICES`、`PERF_SYSLOG_DEVICES`、`PERF_WINDOW_MS` 覆盖。`scripts/release/perf_analyze.py` 汇总检测 P50/P95/P99（事件时间→结果、入库→结果）、处置回读 P50/P95/P99（决策→生效）、Outbox 发布延迟与积压、错误率、处置成功率、API 读接口 P95 和资源峰值，并对照系统设计 NFR-PERF-01/02/04、处置成功率 ≥99% 与错误率门槛；结果写入 `.artifacts/perf/`（`perf-events.csv`、`timeseries.csv`、`resources.csv`、`api-latency.csv`、`db-summary.json`、`perf-summary.json`、`perf-report.md`、`compose-<run>.log`）。该基线为单区域本地 Compose + 模拟适配器结果，不替代 `NFR-PERF-03` 50,000 EPS 或真实集群/硬件压测；不得用 demo 12ms/25ms 数据替代。2026-12-22 已在最终代码基线 `1787fb2` 重跑 2,000 终端基线通过（检测 P95 224.383ms/P99 242.109ms、处置 P95 211.888ms、成功率 1.0000、最终 Outbox 积压 0），实测 P95/P99、积压与资源数据见 [2,000 终端性能基线报告](perf-baseline.md) 与 `.artifacts/final-1787fb2/perf-baseline.log`。

### 3.6.1 M3-09 合成负载性能基线、稳态突发与混沌演练（开发态）

M3-09 在既有 2,000 终端基线（§3.6）基础上新增合成负载与故障注入脚本，聚焦 10,000 终端稳态 + 3 倍突发、阶段时延/排空门槛与四类故障注入；开发态短基线用于脚本与回归验证，完整 24h/目标环境验收在 M3-10 专项窗口执行。

- 合成负载基线：`scripts/release/perf-m3-baseline.sh` 调用 `tests/e2e/m3_load.py` 生成 10,000 个合成终端身份（Syslog UDP + HTTP Pull，文档保留 IP 192.0.2.0/24 与合成 MAC，不含真实终端信息）。默认稳态 600s、每终端 1 条未授权 USB 事件（16.7 EPS），随后 3 倍突发 60s（50 EPS，突发事件均匀覆盖全部终端与双入口以验证处置幂等与重复检测；`M3_SOAK_CYCLES` 可追加稳态周期用于 24h 目标窗口）；`tests/e2e/docker-compose.m3-perf.yml` 关闭非目标后台任务（自治/归档/准入/名单）以降低测量噪声，并覆盖 `ENFORCEMENT_APPROVAL_TTL=30m`/`ENFORCEMENT_EFFECTIVE_WINDOW=6h` 避免 10 分钟稳态后处置到期回滚。数据面 Syslog UDP 接入已改为读取与处理解耦（4 MiB 缓冲 + 4096 有界队列，单 worker 保序），修复 50 EPS 持续突发下同步处理短暂停顿导致内核接收队列丢包的问题（`TestUDPServerQueuesBurstWhileHandlerBlocked` 回归）；`GET /api/v1/ingest/stats` 已暴露 `syslog_enqueued/processed/dropped/queue_depth/queue_peak/queue_capacity`，队列深度达到容量 3/4 时按 5 秒限频触发 `SYSLOG_QUEUE_PRESSURE` 告警（不含原始报文）。`scripts/release/perf_analyze.py` 支持 `--expected-events`、`--expected-actions`、`--schedule-csv`、`--burst-end-ms`、`--max-outbox-drain-ms`、`--error-rate-max`、`--success-rate-min`、`--baseline-sha`、`--environment`，分别按事件/唯一动作计数并按阶段（steady/burst/soak）统计检测与处置时延。
- 门槛与产物：对齐系统设计 §10.3：检测事件→结果 P95≤10s/P99≤30s、处置决策→生效 P95≤5s、API 读 P95 阈值、处置成功率≥99.9%（M3 口径）、端到端失败率≤0.1%（M3 口径）、死信/告警=0、Outbox 最终积压 0 且突发结束后排空 ≤600s；结果绑定当前 `git rev-parse HEAD`、运行时刻工作区哈希（`git-info.txt`）与环境边界写入 `.artifacts/perf-m3/`（`perf-report.md`、`perf-summary.json`、`m3-phases.json`、`m3-schedule.csv`、`perf-events.csv`、`timeseries.csv`、`resources.csv`、`git-info.txt`、`environment.txt`、`compose-<run>.log`）。默认参数可用 `M3_DEVICES/M3_SYSLOG_DEVICES/M3_STEADY_MS/M3_BURST_MS/M3_BURST_MULTIPLIER/M3_SOAK_CYCLES/M3_TIMEOUT_SECONDS/M3_PERF_ARTIFACT_DIR` 覆盖；`PERF_KEEP_STACK=1` 保留现场。
- 开发态实测：2026-12-24 本地单机 8 vCPU Compose 执行默认 `M3_DEVICES=10000/steady=600000ms/burst=60000ms/3x` 短基线 PASS（基线 `main@e18107839d6cb92a86f0185c13f094ff28d1d08e`，含 M3-02 自治运行态/离线缓冲持久化与差异 CSV 导出、M3-07 门户审计锚点面板改动后的当前代码工作区 `worktree_dirty=1 worktree_hash=b9533b78450af972`，`hash_scope=code-paths`，run `20261224114626-859015`）：事件/结果 13000/13000（Syslog 6500 + HTTP Pull 6500）、唯一处置命令/生效 10000/10000、终态命令审计 10000、审计总数 30000；检测 P95 5182.7ms/P99 7381.238ms（稳态 P95 326.919ms/P99 357.777ms；3 倍突发 P95 7372.757ms/P99 7737.817ms）；处置回读 P95 363.436ms/P99 411.927ms；处置成功率 1.0000、端到端失败率 0、采集/检测/处置错误率 0、死信/动作告警 0；Syslog 队列入队/处理 6500/6500、丢弃 0、峰值深度 168/4096；Outbox 峰值积压 34 条、最终未发布 0、突发后排空 7955ms；API 读 P95 10.11ms/33.942ms；耗时约 11.2 分钟。完整阶段统计、资源峰值、产物与边界见 [perf-m3-baseline.md](perf-m3-baseline.md) 与 `.artifacts/perf-m3/`；该短基线不替代 24 小时稳态、目标环境硬件/网络与真实主备切换验收。
- 混沌演练：`scripts/release/chaos-m3-drill.sh`（覆盖层 `tests/e2e/docker-compose.chaos.yml`，叠加 dev/mainline/recovery，控制面使用 `tcgp_control` 真实数据库并在数据面挂载可故障注入的本地 WORM 目录）覆盖并断言四类场景：区域断网/中心不可达（control-plane 停止→自治对账 `OFFLINE`→数据面继续采集/检测/处置排队且无死信→恢复控制面后对账回到非 `OFFLINE`、补审批全部生效、双链审计校验通过）；Kafka 不可用（Outbox 积压、事件/结果不丢失→恢复后积压排空、处置全部生效、双链校验通过）；PostgreSQL 故障与连接恢复（开发态数据库切换替身：故障期间 control-plane/data-plane 容器保持运行且控制面降级返回非 200→恢复后连接自动恢复、既有事件/结果完整、新事件可处理、双链校验通过）；对象存储（本地 WORM 目录）故障（目录只读后归档/锚定失败→`pending.json` 缓冲非空→`AUDIT_ARCHIVE_FAILED` 告警→恢复权限后重试成功、缓冲清空、归档校验与双链校验通过）。运行 `bash scripts/release/chaos-m3-drill.sh`，产物写入 `.artifacts/chaos-m3/`（`chaos-<run>.log`、`chaos-summary-<run>.json`、`compose-<run>.log`、`archive-run-*.json`、`archive-verify-*.json`、`verify-*.json`）；2026-12-24 实测四场景均 PASS（基线 `e18107839d6cb92a86f0185c13f094ff28d1d08e`，与当前性能基线同一 `hash_scope=code-paths` 快照复测 run `20261224120006-1009998`，运行工作区 `worktree_dirty=1 worktree_hash=b9533b78450af972`，摘要 `chaos-summary-20261224120006-1009998.json`；每次运行重建 WORM/缓冲目录避免遗留状态，PostgreSQL 场景含控制面数据库读写恢复断言）。
- 边界：合成负载基线为单区域单机 Compose + 模拟厂商适配器 + 合成终端，边界与资源上限须绑定环境记录；不能替代目标集群/硬件压测、50,000 EPS（NFR-PERF-03）与 24h 稳态验收。混沌演练中 PostgreSQL 为停止/恢复与连接池恢复，不等同于目标环境主备自动切换；对象存储为本地文件系统 WORM 替身；区域断网为中心进程停止而非真实网络分区；目标环境主备切换、K8s 网络隔离、24h/72h 稳定性与容量验证归 M3-10/M4-08 收尾专项，不因开发态结果降低门槛。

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

**本地基础设施边界**：当前 K3s staging 的 PostgreSQL/Kafka StatefulSet、`postgres-credentials` Secret、预创建 `detected.results` topic、`pull-fixture`、本地 registry mirror 与 staging-only NetworkPolicy 来自本地 `.artifacts/staging/k8s/` 编排产物（仓库忽略、不在 Chart 与仓库中）；仅按本 Runbook 的 Helm 步骤无法重建出相同的本地集群，正式 staging/生产需使用目标环境中间件与镜像仓库。完整清单与验证记录见 [staging-k3s.md](staging-k3s.md)。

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
- 按 [deploy/compose/prod/secrets.example/README.md](../deploy/compose/prod/secrets.example/README.md) 在 `TCGP_SECRETS_DIR` 准备 `postgres_admin_password`、`db_migrate_password`、`db_app_password`、`oidc_client_secret`（未启用 OIDC 可为空文件）、`tls_cert`/`tls_key`、`syslog_tls_cert`/`syslog_tls_key`；目录建议 `0700`、文件 `0600`，禁止提交仓库。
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
- 边界：本地确定性演练不替代目标环境 72 小时断网现场演练；真实中心-区域网络、审计链/Outbox 跨域完整性与 3 区域联合演练在 M3-10 收尾专项/M4-08 执行。

### 4.4 名单高级能力（M3-04 开发态）

数据面 `internal/lists` 提供名单高级能力：精确/通配/正则/CIDR 匹配、默认 10 万条目阈值布隆过滤器（版本随名单版本重建、命中后仍精确复核）、CSV/TSV/JSON/XLSX 批量导入与 `CREATE/UPDATE/SKIP` 逐行错误回执（错误仅含行号与原因，不回显 L3 明文）、生效窗口/到期回收、自动拉黑与动态解封、按名单版本 DEK + 目标区域 KEK 封装跨域信封加密（非目标区域无法解封，DEK 轮换后历史条目可读）以及哈希链审计。

- 启用方式（仅本地/专用测试环境）：设置 `LISTS_ENABLED=true`，并按需设置 `LISTS_REGION_KEY_ID`（默认区域 KEK）或 `LISTS_REGION_KEY_IDS`（`regionId=keyId;regionId=keyId` 多区域 KEK 映射；区域须为 UUID、keyId 仅允许字母/数字/`-`/`_`/`.` 且 1–128 字节，重复或格式非法启动 fail-closed；解析优先级：显式映射 > `LISTS_REGION_KEY_ID` 默认 > `regionId` 回退；两者同时配置启动失败。本地 Compose 开发拓扑使用 `LISTS_REGION_KEY_ID=region-local-l3` 单 KEK 演示，见 §4.6；目标环境 Vault/KMS 密钥域接入与联合现场验证归 M3-10/M4-08 专项）。配置 `POSTGRES_DSN` 时自动使用 PostgreSQL Store（`lists.NewPostgresStore`，持久化名单/条目密文/区域封装 DEK/导入回执，数据面重启后保留）与区域审计链日志（`lists.NewPostgresAuditLog`，名单变更写入 `audit_record` 链域 `region:<regionId>`，复用 `regionaudit.Writer` 与 `/api/v1/audit-records:verify` 校验口径）；未配置 `POSTGRES_DSN` 时回退进程内 Store 与内存审计链（仅单元测试/临时本地调试）。`V12__lists.sql` 与 `V15__lists_persistence_rls.sql`（及 Helm Chart 迁移副本）已同步：`list`/`list_import_report` 读取按租户隔离、写入要求归属区域与会话 `tcgp.region_id` 一致，`list_entry`/`list_version_key` 维持严格 `(tenant_id, region_id)` 隔离；每次读写均在事务内设置 `tcgp.tenant_id`/`tcgp.region_id`，条目仅落库 `value_cipher` 与 `value_hmac`。端点：`GET/POST /api/v1/lists`、`GET /api/v1/lists/{listId}`、`GET /api/v1/lists/{listId}/entries`、`POST /api/v1/lists/{listId}/entries:batch`、`POST /api/v1/lists/{listId}/entries:import`（`XLSX` 的 `content` 为工作簿 base64，支持 data URL 前缀）、`POST /api/v1/lists/{listId}/entries:unblock`、`POST /api/v1/lists/{listId}/dek:rotate`、`POST /api/v1/lists:reclaim`；写操作要求 `ADMIN`/`OPERATOR` 与 `X-User-Id`。
- 本地验证：
  ```bash
  cd data-plane
  go test -race -count=1 -v ./internal/lists/...
  # 真实 PostgreSQL 持久化、RLS 与区域审计链集成测试（需非超级用户且 NOBYPASSRLS 账号，如本地 init_roles.sql 的 tcgp_migrate/tcgp_app；未设置时自动跳过）
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 -run 'TestPostgresStoreLifecycleAndRLSIsolation|TestPostgresAuditLogPersistsRegionalChain' -v ./internal/lists/...
  python3 scripts/contract_check.py --strict
  ```
  覆盖 10 万条目布隆过滤、四种匹配、CSV/TSV/JSON/XLSX 导入与错误回执、生效窗口/到期回收、跨域信封加密与 DEK 轮换、租户/区域隔离与审计链校验；`TestParseRegionKeyIDs` 与 `TestServiceRegionKeyMappingAndFallback` 覆盖 `LISTS_REGION_KEY_IDS` 解析校验（UUID/keyId 字符/长度/重复 fail-closed）及显式映射 > 默认 KEK > regionId 回退；集成测试进一步验证 PostgreSQL 重启后重载、（V15 策略下）跨区域目标名单匹配、版本密钥按区域隔离、冲突语义与 RLS 反例（会话区域 A 原始插入区域 B 条目被 42501 拒绝），以及名单审计写入区域 `audit_record` 链（`list.created/list.entries.batch/list.entries.import/list.dek.rotate/list.entry.unblock`）、详情不含 L3 明文、`Verify` 重算通过、跨租户不可见与篡改检测；契约见 `contracts/openapi/lists.yaml`。
- 边界：目标环境 Vault/KMS 密钥域接入与真实多 KEK 轮换现场、真实跨域信封传输与目标环境跨域审计链联合验证仍归 M3-10/M4-08 专项；本地固定测试 KEK 与 Compose 单 KEK 演示不得用于生产，不宣称外部威胁情报接入已完成。

### 4.5 联邦查询下推（M3-05 开发态）

中心 `POST /api/v1/regions/{regionId}/query`（需 `Idempotency-Key`、租户/区域上下文与 `DEVICE_READ` 权限）将聚合查询下推到目标区域数据面 `POST /api/v1/federation/query`；区域在只读事务中设置租户/区域 RLS 后执行聚合 SQL，仅返回 `total/pass/fail/unknown/byRiskLevel/byRule` 聚合结果，响应不含设备、IP、MAC、主机名等明细字段；跨租户/跨区域或请求体作用域与请求头不一致返回 403 `AUTHZ_403`，控制面拒绝写 DENY 审计、成功写 `federation.query` 审计，超时返回 504 `TIMEOUT_504`、依赖失败返回 503 `DEP_503`，非法过滤返回 422 `VAL_422`。

- 本地验证：
  ```bash
  cd data-plane && go vet ./internal/federation/... && go test -race -count=1 ./internal/federation/...
  cd control-plane && mvn -B -Dtest='FederationControllerIntegrationTest,DataPlaneClientTest,ControllerOpenApiContractTest' test
  python3 scripts/contract_check.py --strict
  ```
  契约见 `contracts/openapi/federation.yaml`；真实 PostgreSQL RLS 聚合集成测试需提供 `TEST_POSTGRES_DSN`，未提供时自动跳过（2026-12-24 已用临时 PostgreSQL 16 + `tcgp_migrate` 验证 `TestPostgresStoreAggregatesWithTenantAndRegionIsolation` 通过）。
- 边界：本地单测/集成验证下推聚合无明细、租户/区域拒绝与超时/失败行为；真实多区域网络、目标环境 RLS 账号隔离与容量/性能专项验收归 M3-10/M4-08。

### 4.6 门户治理运营页面与控制面 BFF（M3-12 开发态）

M3-12 在门户补齐 M3-03/M3-04/M3-05 的治理运营页面及控制面 BFF 转发，页面只调用控制面 `/api/v1/**`，不直连区域数据面，权限不足与越域由服务端返回 403 并写入审计：

| 页面 | 路径 | 所需权限 | 说明 |
|---|---|---|---|
| 规则治理（增强） | `/rules` | `rule:read` / `rule:write` | 发布支持 `rolloutMode`（灰度/增量/定时）、1–100 灰度比例与生效窗口；展示 `PAUSED` 自动暂停提示及 `rule.release.paused` 审计入口 |
| 名单管理 | `/lists` | `list:read` / `list:write` | 列表/详情只展示脱敏占位与 HMAC 索引；创建（作用域/生效窗口/到期）、批量导入（CSV/TSV/JSON/XLSX base64）与错误回执、按条目/值解封、DEK 轮换、到期回收 |
| 区域态势与联邦聚合 | `/federation` | `device:read` | 仅展示 `total/pass/fail/unknown`、风险级别与规则聚合，不请求或展示任何明细；区分 403/422/503/504 并提示审计链接 |
| 区域自治对账 | `/autonomy` | `rule:read` / `rule:write`（对账与冲突确认） | 展示在线/离线/差异状态、缓存版本、连续失败、离线缓冲、版本差异与待确认冲突；支持导出差异 CSV（`autonomy.diff.export` 审计）；对账与冲突人工确认二次确认并提示 `autonomy.reconcile` / `autonomy.conflict.confirm` 审计 |
| 用户与权限管理（只读） | `/access` | `access:read`（仅 ADMIN） | IdP 组映射模式只读展示当前身份/数据范围、四角色权限矩阵、OIDC 组→角色映射与 MFA 约束；不提供用户 CRUD/口令存储，不返回跨租户用户、令牌或 L3 明文；非 ADMIN 请求返回 403 并写 DENY 审计 |
| 审计查询与归档导出（增强） | `/audit` | `audit:read` / `audit:archive`（仅 ADMIN）/ `audit:archive:delete`（仅 ADMIN）/ `audit:export` | 原有审计查询与哈希链校验之外，新增归档校验状态、归档清单、删除证明列表；立即归档（仅 ADMIN）、到期删除审批（必填审批编号与用途，仅 ADMIN）、审计导出（沿用当前筛选条件，必填审批编号与用途，展示水印/HMAC-SHA256 签名/链域根哈希/导出记录预览） |

- 控制面 BFF（写请求强制 `Idempotency-Key`，审计不记录导入内容/条目明文/解封原因）：
  - `GET/POST /api/v1/lists`、`POST /api/v1/lists:reclaim`、`GET /api/v1/lists/{listId}`、`GET /api/v1/lists/{listId}/entries`、`POST /api/v1/lists/{listId}/entries:import`、`POST /api/v1/lists/{listId}/entries:unblock`、`POST /api/v1/lists/{listId}/dek:rotate`；审计动作 `list.create`、`list.entries.import`、`list.entry.unblock`、`list.dek.rotate`、`lists.reclaim`。
  - `GET /api/v1/regions/{regionId}/autonomy/status`、`GET .../autonomy/diff`（`rule:read`，text/csv 差异导出）、`POST .../autonomy/reconcile`（ADMIN）、`POST .../autonomy/conflicts/{ruleId}:confirm`（ADMIN，幂等）；审计动作 `autonomy.reconcile`、`autonomy.diff.export`、`autonomy.conflict.confirm`，跨区域返回 403 + DENY 审计。契约见 `contracts/openapi/autonomy.yaml`。
  - `GET /api/v1/auth/access`（新增权限 `access:read`，仅 ADMIN）：返回当前租户/区域上下文的用户标识、角色、有效权限、内置角色-权限矩阵、OIDC 组映射与 MFA 约束（只读）；`Cache-Control: no-store`，不返回 client secret/口令/令牌/跨租户用户/L3 明文；契约见 `contracts/openapi/auth.yaml`。
- 本地 Compose：`deploy/compose/docker-compose.dev.yml` 的 data-plane 已设置 `LISTS_ENABLED=true`、`LISTS_REGION_KEY_ID=region-local-l3`、`AUTONOMY_ENABLED=true`、`AUTONOMY_SNAPSHOT_DIR=/tmp/autonomy`（`AUTONOMY_CONTROL_PLANE_URL` 复用 `DEMO_CONTROL_PLANE_URL`）且配置 `POSTGRES_DSN`，因此名单走 PostgreSQL Store 与区域审计链（`V12`/`V15` 迁移与 `audit_record`，重启数据面后名单与条目保留）并使用单 KEK 演示；已通过创建名单/写入条目→重启数据面→读取名单与条目持久化冒烟，以及名单操作写入 `audit_record`（`list.created`/`list.entries.batch`）后 `GET /api/v1/audit-records:verify` 返回 `valid=true` 冒烟；控制面 BFF 真实链路（带 `Idempotency-Key` 经 `18080` 创建/批量/导入含重复行错误回执/查询）已验证写入 PostgreSQL 且区域审计链校验 `valid=true`。支持通过 `LISTS_REGION_KEY_IDS` 配置区域 KEK 多映射（单测与信封测试覆盖；开发 Compose 仍以单 KEK 演示）；Vault/KMS 密钥域接入与真实跨域联合验证仍归 M3-10/M4-08 专项，不得用于生产。
- 本地验证：
  ```bash
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build
  cd frontend && pnpm test:e2e:states   # 含 M3-12 页面场景、OIDC 角色/CSRF/幂等与 axe 扫描
  cd control-plane && mvn -B -Dtest='ListControllerIntegrationTest,RegionAutonomyControllerIntegrationTest,AccessControllerIntegrationTest,ControllerOpenApiContractTest,PermissionCatalogTest,DataPlaneClientTest' test
  python3 scripts/contract_check.py --strict
  ```
- 边界：M3-08 报表/订阅页面 `/reports` 已随 M3-08 接入（见 §4.8）；用户/权限管理页面 `/access` 已按 IdP 组映射模式以只读角色矩阵/组映射概览接入（不提供用户 CRUD 与口令存储）；用户增删改与组成员关系由企业 IdP 管理，正式豁免评审记录、后续用户管理 CRUD API（如需要）与目标环境 OIDC IdP 现场联调归 M3 收口/M4-08。

### 4.7 审计冷热归档、根哈希锚定与导出（M3-07 开发态）

M3-07 在数据面新增 `internal/auditarchive`，实现审计热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）分层、每日根哈希锚定、归档校验、失败有界缓冲与告警；控制面新增锚点接收/连续性校验、归档 BFF 代理与审计导出（带审批/用途/水印/签名）。

- 开发态配置（数据面）：`AUDIT_ARCHIVE_ENABLED=true`、`AUDIT_ARCHIVE_WORM_DIR`（文件系统 WORM 替身目录）、`AUDIT_ARCHIVE_STATE_DIR`（失败缓冲 `pending.json`）、`AUDIT_HOT_RETENTION_DAYS`（默认 180）、`AUDIT_ARCHIVE_RETENTION_YEARS`（默认 3，仅允许 1 或 3）、`AUDIT_ARCHIVE_INTERVAL`（默认 24h；本地 Compose 开发态为 5m 便于验证）、`AUDIT_ARCHIVE_MAX_BATCH`（默认 5000）、`AUDIT_ARCHIVE_MAX_PENDING`（默认 100）、`AUDIT_ARCHIVE_CONTROL_PLANE_URL`（默认复用 `DEMO_CONTROL_PLANE_URL`）。控制面导出签名密钥 `TCGP_AUDIT_EXPORT_SIGNING_KEY` 仅通过环境变量/Secret 注入，缺失时导出返回 503 `DEP_503`，不得写入仓库或明文提交；控制面 BFF 对归档运行/校验使用独立长超时（`app.data-plane.long-read-timeout-ms`，默认 30000ms），避免与数据面向控制面上报锚点的 3s 超时形成等时竞态；控制面数据库连接池 `validation-timeout=1000ms`（小于 `connection-timeout=3000ms`）以限制数据库重启后坏连接校验阻塞。
- 本地 Compose：`deploy/compose/docker-compose.dev.yml` 已为 data-plane 启用上述归档变量，为 control-plane 注入本地演示用导出签名密钥（仅开发态，禁止用于共享/生产）；WORM 存储为本地文件系统只追加、只读、同校验和幂等、禁止覆盖的替身实现，生产对象存储/WORM 桶接入归 M3-10/M4-08。
- 归档行为：每次任务先重试失败缓冲，再导出 `occurred_at <= now - hotRetentionDays` 且未归档的连续序号记录为 `CSV_GZ`（每行带固定水印列），写入 WORM 桶 `audit-archive`（对象 + `.manifest.json` 清单）并回写 `audit_archive_index`（`from_seq/to_seq`、`root_hash`、对象校验和、`retention_years`、`delete_after`）；归档对象不可覆盖，同路径同校验和幂等。
- 到期删除审批与删除证明（`V16__audit_archive_deletion.sql`）：`POST /api/v1/audit:archives:delete`（控制面需 `audit:archive:delete`，仅 ADMIN；必填 `approvalId` 与 `purpose`，写 `audit.archive.delete` 审计）代理数据面 `POST /api/v1/audit-archives:delete`。数据面清理 `delete_after<=now` 的归档对象（归档对象 + `.manifest.json`，索引标记 `deleted_at`/`deletion_proof_id`）及已归档且超过热保留期的**链首连续前缀**热记录；在数据库事务内复核热删除计数与检查点哈希后删除 `audit_record` 前缀、标记归档已删除，并生成不可变 WORM 删除证明对象（桶 `audit-deletion-proof`，路径 `proofs/<tenant>/<region>/<proofId>.json`，含 `deletedArchives` 哈希清单、`hotPurge` 检查点 `(checkpointSeq/checkpointHash)` 与受影响 `anchorSnapshots`）后写入 `audit_archive_deletion_proof` 索引；无到期内容时返回 `executed=false` 且不生成证明。`GET /api/v1/audit:deletion-proofs`（`AUDIT_READ`）查询删除证明索引。热链校验从最新删除检查点后继续并保持链长度/根哈希连续；归档校验会校验删除证明对象与索引一致、已删除归档由证明覆盖，并在锚点哈希无法由热链/归档重算时回退删除证明中的锚点快照。真实对象存储 WORM 桶接入、审批流系统对接与跨境/留存现场验证仍归 M3-10/M4-08；本地文件系统 WORM 删除替身仅用于开发态验证。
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
- 边界：文件系统 WORM 与本地哈希锚定仅为开发态替身；到期删除审批与删除证明已在本地替身链路实现并通过单测/PG 集成测试（含热链检查点续验与归档删除证明覆盖），但目标对象存储/WORM 桶（S3 Object Lock 等）、真实审批流系统对接、跨境/留存策略现场验证、真实多区域锚点连续性演练归 M3-10/M4-08；审计导出签名密钥须由目标环境 Secret 管理并轮换。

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
  - `GET/POST /api/v1/reports/subscriptions`、`PUT /api/v1/reports/subscriptions/{subscriptionId}`、`POST /api/v1/reports/subscriptions/{subscriptionId}:run`、`GET .../{subscriptionId}/runs`：订阅按租户/区域隔离，支持 `HOURLY/DAILY/WEEKLY`、IANA 时区与可选 `ruleId`；投递通道开发态为 `LOG`（仅日志聚合摘要）与 `WEBHOOK`（POST 聚合 JSON，禁止凭据/云元数据地址，超时与错误信息不含完整地址）。写操作要求 `report:write`，审计动作 `report.subscription.create/update/run/delivered/delivery_failed/failed`。
  - 订阅重试与告警：`ReportSubscriptionWorker`（`REPORT_SUBSCRIPTION_WORKER_ENABLED`，默认间隔 60s、初始延迟 30s）处理到期订阅与到期的 `RETRYING` 运行；失败按尝试次数指数退避（默认 30s × 2^(attempt-1)，上限 300s，最多 3 次，可按环境变量覆盖）；耗尽后状态置 `FAILED`、写 `report.subscription.failed` 审计并经 `AuditAlertSink` 触发 `REPORT_SUBSCRIPTION_FAILED`（HIGH）告警；重试中保留脱敏 `lastError` 与下次重试时间。
  - 数据隔离：报表快照与运行记录只存聚合摘要/脱敏错误；数据面调用由 Worker 以内部上下文（`X-Roles: ADMIN`）按订阅租户/区域发起并由数据面 RLS 再次校验；不存在跨租户/跨区域明细查询入口。
- 迁移与配置：控制面迁移 `control-plane/V5__report_subscription.sql` 新增 `report_snapshot`、`report_subscription`、`report_subscription_run`（已同步 Helm Chart 迁移副本）；`test-migrations.sh` 断言更新为当时 5/17（V15 名单持久化 RLS 策略与 V17 独立误报标记/样例库/改进项；后续 V18 准入状态持久化后为 5/18）。配置项：`REPORT_STORE`（默认 `postgres`，测试/demo 为 `memory`）、`TCGP_REPORT_EXPORT_SIGNING_KEY`、`REPORT_MAX_RULES`（导出上限，默认 500）、`REPORT_SUBSCRIPTION_*`。本地 Compose 的 control-plane 已注入仅开发用 `TCGP_REPORT_EXPORT_SIGNING_KEY`，demo profile 使用内存仓储并启用订阅 Worker。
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
- 边界：WEBHOOK 投递与 LOG 摘要为开发态投递替身，目标环境邮件/IM/Webhook 渠道、签名回调与通知重试对接归 M4 专项；报表聚合当前直接查询区域业务表，`1 万终端/20 区域` 容量与大时间范围离线预聚合/归档报表优化归 M3-09/M4；误报率已切换为 UC-05 独立误报标记口径（本地闭环与报表聚合已实现），外部样例库/改进项工单系统对接与生产误报运营流程归 M4；目标环境签名密钥轮换与区域对比跨区域生产演练归 M3-10/M4-08。

### 4.9 准入联动：802.1X/MAB/Portal、RADIUS CoA 与 DHCP 强制（M3-06 开发态）

M3-06 在数据面新增 `internal/admission`，以协议模拟器/NAC 测试替身完成准入联动开发态闭环：802.1X/MAB/Portal 准入事件、RFC 5176 RADIUS CoA/Disconnect、RFC 2131 DHCPv4 与 RFC 3203 FORCERENEW 强制、隔离 VLAN 与恢复路径回读，并通过 `enforcement.Adapter` 接入既有处置编排，保持审批、双人复核、生效窗口、幂等与补偿语义不变。开发态仅实现 `simulator` 协议替身模式；真实现网 RADIUS/DHCP/802.1X/NAC 对接与目标环境验证归 M3-10/M4-08。

- 数据面配置（仅通过环境变量或 Secret 文件注入，不写入代码或仓库）：
  - `ADMISSION_ENABLED=true` 启用（要求配置 `POSTGRES_DSN` 以写入区域审计链，且 `DETECTION_TENANT_ID`/`REGION_ID` 为 UUID）；
  - `ADMISSION_MODE=simulator`（开发态唯一支持模式，其他值启动 fail-closed）；
  - `ADMISSION_AUTHORIZED_VLAN`（默认 `100`）与 `ADMISSION_QUARANTINE_VLAN`（固定 `999`，与 `QUARANTINE` 动作契约默认目标一致，且必须与授权 VLAN 不同）；
  - `ADMISSION_NAS_ID`（默认 `nas-sim`）、`ADMISSION_TIMEOUT`（默认 `2s`）、`ADMISSION_ATTEMPTS`（默认 `3`）；
  - `ADMISSION_RADIUS_SECRET` 或 `ADMISSION_RADIUS_SECRET_FILE`（RADIUS CoA 报文认证共享密钥，必填；`_FILE` 仅由 Kubernetes Secret/Vault 挂载，禁止提交到仓库或写入日志/状态接口）；
  - 可选 `ENFORCEMENT_ADAPTER=admission` 让 Kafka 检测结果触发的处置动作走准入适配器；未启用准入时该配置启动失败，默认仍为 `simulator`。
  - 本地 Compose 已在 data-plane 启用 `ADMISSION_ENABLED=true`、`ADMISSION_MODE=simulator`、VLAN `100/999` 与仅本地演示用 `ADMISSION_RADIUS_SECRET`；`deploy/helm/tcgp/values/m3-local-region-data-plane.yaml` 同步本地/专用测试值（生产环境不得复用演示密钥）。
- 协议替身与回读：
  - 802.1X/MAB/Portal：`NACSimulator` 维护会话（会话 ID 由租户/区域/设备 HMAC 摘要派生，仅保存 `deviceIdHash`、认证方式、NAS 标识、状态与 VLAN，不保存 MAC/IP/主机名）；认证成功进入授权 VLAN，认证失败写入 `REJECTED` 并默认阻断 DHCP 策略。
  - 状态持久化（V18）：`POSTGRES_DSN` 配置时使用 `admission.PostgresStateStore` 将当前租户/区域的准入状态快照写入 `admission_state`（RLS 按 `(tenant_id, region_id)` 隔离；仅含会话、事件幂等结果、DHCP 模拟租约/阻断、预快照与处置映射，不含 RADIUS 密钥与客户端临时 UDP 地址）；服务启动恢复状态，状态变更后 best-effort 落库（2s 超时，失败仅日志不影响主链路），数据面重启后会话、隔离 VLAN、DHCP 阻断/恢复与 `eventId` 幂等结果保持。
  - RADIUS CoA：loopback UDP 替身实现 RFC 5176 报文编解码与 MD5 Request/Response Authenticator 校验（CoA-Request/Disconnect-Request 及 ACK/NAK），共享密钥使用配置 Secret；错误密钥或篡改报文被丢弃/校验失败，NAK 映射为不可重试拒绝，超时映射为可重试连接超时。
  - DHCP 强制：loopback UDP 替身实现 DHCPv4 DISCOVER/OFFER/REQUEST/ACK/NAK 与 FORCERENEW（RFC 3203）；阻断策略下强制续约后 REQUEST 返回 NAK、租约回读 `BLOCKED`；解除阻断后再次 FORCERENEW 并重新获得 ACK/ACTIVE 租约。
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
- 边界：本开发态使用进程内协议替身与模拟会话状态（会话/幂等/DHCP 模拟状态按租户/区域持久化到 `admission_state`，重启可恢复；不含真实 NAC 设备状态），不替代现网 NAC/RADIUS/DHCP 设备联动、802.1X/Portal 认证源建设或真实准入 VLAN 现场验证；真实协议对接、高可用/容量、1 万终端与故障注入/72 小时演练归 M3-09/M3-10/M4-08 专项。

## 5. 故障处置

| 现象 | 首查 | 处置 |
|---|---|---|
| 区域离线 | 节点心跳、网络链路 | M3-02 开发态已提供本地缓存/缓冲/对账/连续失败告警与本地 72 小时确定性演练（§4.3）；目标环境 72 小时断网与恢复后 5 分钟对账现场演练归 M3-10/M4-08 专项验收，生产现场仍不得宣称 SLA 就绪 |
| Kafka 积压 | 消费位点、分区倾斜、下游时延 | 扩容消费者或限流上游，禁止直接重置位点 |
| 处置不生效 | 回读结果、设备可达性、适配器日志 | 触发补偿回滚并升级告警，禁止重复下发同一 `command_id` |
| 中心不可达 | 控制面健康、数据库连接 | M3-02 开发态按最后已知缓存继续运行并本地缓冲、恢复后按版本对账与冲突人工确认（§4.3）；目标环境自动降级/补传/审计链跨域完整性现场验收归 M3-10/M4-08；禁止手工修改本地策略 |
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

### 5.2 目标环境备份、恢复、重建与故障切换清单（原 M2-05 #215，目标环境执行归 M4-08）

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
- [ ] 归档并更新 [recovery-drill.md](recovery-drill.md) 或新增目标环境演练报告（绑定 SHA、环境、命令、原始输出与边界），完成前方可关闭 M4-08 目标环境验收项。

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
- 脚本仅校验备份/恢复与 Compose 配置，M2-05 负责本地脚本与演练，不替代 M4-08 目标环境 RPO/RTO 与故障切换演练；后续目标主机演练必须留存当前 SHA、命令、原始输出、备份校验与恢复耗时。

### 5.4 形态 E：K3s 单节点备份与恢复（ADR-0010）

> 边界：使用临时 Pod、迁移 Secret 中的 `FLYWAY_URL`（仅取 JDBC 地址）与独立 `tcgp-db-backup` 中的管理账号执行 PostgreSQL 逻辑备份/恢复；备份只覆盖 `tcgp_control`/`tcgp_data`，不包含 Secret/TLS 私钥，不包含 Kafka/Redis 唯一事实源假设。当前已在本地单节点 k3d staging 完成备份-恢复演练（见 [recovery-drill.md](recovery-drill.md) §4 与 [staging-k3s.md](staging-k3s.md) §11）；目标主机仍待 M4-08 完成演练与 RPO/RTO/风险接受验收。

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
- 见 §5.5 单点风险清单；本地单节点 K3s/Compose D 的单点不可免除，目标环境按 M4-08 逐环境风险接受。
- 临时 Pod 使用 `runAsNonRoot=true/10001`、只读根文件系统与 emptyDir `/tmp`；失败时由 trap 清理；本脚本不替代目标 K3s 单节点的 RPO/RTO 与故障切换演练。

### 5.5 关键区域/中心单点风险清单与补偿措施（内部评审 F-06）

> 目标环境运行前须结合选定形态（D/E 单机或 A/B/C 高可用）按 [ADR-0010](adr/0010-minimal-production-modes.md) 第 4 节逐环境风险接受；本地演练结果不替代目标环境验收。

| 风险点 | 影响 | 本地已实施补偿（M2-05） | 目标环境升级/接受边界（M4-08） |
|---|---|---|---|
| 单节点 PostgreSQL 故障/损坏 | 区域数据/控制面数据不可用或丢失最后备份后写入 | 逻辑全量备份 + 校验清单 + 篡改拒绝 + 恢复演练；恢复后校验哈希链与计数并完成新处置（[recovery-drill.md](recovery-drill.md) §4） | 关键区域按 ADR-0007/0010 升级主备/3 节点与 WAL/PITR；单节点 D/E 明确可接受 RPO/RTO 并逐环境签字 |
| 单节点 Kafka 故障 | 检测结果投递/消费中断 | Outbox 持久化于 PostgreSQL（事实源）、按 `result_id` 去重、恢复后检查 `detected.results` 分区与消费积压 | 关键区域升级 3 broker/RF=3；A/B/C 使用托管/自建高可用 Kafka |
| 控制面/数据面单进程 | 管理入口或处置链路中断 | 重启恢复、命令租约恢复、待审批动作中断恢复（#232）与双链校验；本地 k3d staging 重启 smoke | 多副本 + 反亲和/PDB/HPA（A/B/C）；D/E 接受停机窗口并保留回滚 digest 与恢复手册 |
| 单主机磁盘/宿主机故障 | 应用、数据库与备份同机丢失 | 备份写入独立/受控 `BACKUP_DIR`、不包含 Secret、脚本保留最近 `BACKUP_KEEP` 份并支持外拷；本机恢复演练通过 | 独立异地/加密备份存储、定期恢复抽检与容量告警；D/E 必须接受单主机停机风险 |
| 密钥/Secret 丢失 | 无法恢复文件或启动组件 | 数据库管理账号使用独立 Secret，不在备份产物中；审计/脱敏密钥职责分离；Secret 另行加密备份 | 由企业 KMS/Vault/Secret 管理流程托管与轮换，M4-08 现场验证 |
| 恢复期间外部源重放 | 备份时间点后输入在恢复后再次进入系统 | 演练中在恢复前清空 HTTP Pull 源记录并核对计数；Outbox/Kafka 按幂等与去重规则处理 | 目标环境冻结上游/切流与恢复后对账方案须在变更单明确并现场验证 |

### 5.6 故障切换与目标环境 RPO/RTO

目标环境数据库主备/托管故障切换、Kafka/Redis 降级、节点故障切换与 RPO ≤ 5min / RTO ≤ 30min（或 ADR-0007/ADR-0010 对应目标）由 M4-08 现场验证并按 §5.2 归档证据；本地演练只覆盖单机备份-恢复与重启恢复，不宣称高可用或目标环境 RTO 达标。

## 6. 值班与升级

### 6.1 值班表

| 层级 | 邮箱组 | 主要职责 | 响应时限 |
|---|---|---|---|
| 一级值班 | `tcgp-oncall@example.com` | 接收告警、首查与止损，创建或更新 `p:0` Issue | 15 分钟内响应 |
| 二级升级 | `tcgp-escalation@example.com` | 安全与网络负责人，处理跨区域、设备与证书异常 | 30 分钟未恢复升级 |
| 三级升级 | `tcgp-leadership@example.com` | 数据主权、批量误阻断、审计不可用等重大事件 | 立即上报 |

- 值班目标按周轮换，每周一 10:00（Asia/Shanghai）交接，覆盖 7×24；#85 关闭表示该约定已确认，实际人员排班仍在内部值班系统维护。
- 外部告警目标统一发送至 IM 群 `tcgp-alerts`，P0/P1 同时抄送一级邮箱组；当前仅有本地 Alertmanager 路由演示，真实外部通道与可达性由 M4-08 验收（原 M2-03 目标环境部分）。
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

- 按选定部署形态（默认 D/E 最小试点，或 A/B/C 高可用/中大规模）的目标生产环境、生产 APM、外部告警通道及目标集群 ServiceMonitor/Prometheus Operator 采集演练仍待目标环境与人工条件就绪；M2-03 已在本地 Compose 验证告警规则、签名 Webhook 失败降级、维护窗口/静默与 trace/日志脱敏，并在本地 k3d 验证 ServiceMonitor 对象模板（§7.2）；按 2026-12-23 M2 重新基线，上述目标环境项已迁至 [M4-08](milestone-4-issues.md)，并保留在 [M2 清单 §4.2](milestone-2-issues.md#42-m4-08-承接的外部未就绪项不阻塞-m2) 说明，不阻塞 M2 功能与本地代码路径验证；本地单节点 K3s staging 已验证项见 [staging-k3s.md](staging-k3s.md)。
- 生产 IdP、外部 KMS/Vault、对象存储与多区域环境尚未完成实际接入；M2 使用本地标准组件/兼容实现验证适配代码路径，企业生产服务现场接入与目标环境验证归 M4-08。

#### 7.3.1 外部 KMS/Vault 适配与 break-glass 接入清单（M2-02：Vault Transit 适配器已实现并经本地契约测试）

- provider 接口（`data-plane/internal/l3.KMS`）：`WrapDEK(ctx, keyID, dek)` 返回版本化 `WrappedDEK{Version, Ciphertext}`、`UnwrapDEK(ctx, keyID, version, ciphertext)` 解封历史版本、`CurrentVersion(ctx, keyID)` 查询当前 KEK 版本、`DeriveHMACSalt(ctx, tenantMasterKeyID, regionID)` 按 `KDF(租户主密钥, region_id)` 派生 32 字节 HMAC 盐；`EnvelopeService` 每次加密生成一次性 32 字节 DEK（AES-256-GCM），密文头自描述 `keyID + KEK version + wrapped DEK`，`DecryptAndRotate` 支持旧格式/旧 KEK 版本读取并返回当前版本密文用于读路径懒重加密；identity pepper 与字段/审计 HMAC 盐独立于 DEK/KEK。
- **已实现**：`data-plane/internal/l3.VaultKMS` 通过 Vault Transit HTTP API 实现上述接口：
  - `L3_KMS_PROVIDER=vault` 选择外部 provider；`L3_KMS_KEY_ID` 为区域密钥域，可按 `L3_VAULT_KEY_PREFIX` 拼接 Vault key 名称，`L3_VAULT_TRANSIT_MOUNT` 默认 `transit`，可选 `L3_VAULT_NAMESPACE`。
  - 认证令牌仅经 `L3_VAULT_TOKEN` 或 `L3_VAULT_TOKEN_FILE`（Secret 文件挂载）注入；`L3_VAULT_ADDR` 强制 HTTPS（仅回环地址本地开发允许 HTTP），支持 `L3_VAULT_TLS_CA_FILE` 与 mTLS 客户端证书/私钥，`L3_VAULT_TIMEOUT` 默认 `5s`。
  - `WrapDEK` 调用 Transit encrypt 并按 `vault:vN:` 前缀记录版本；`UnwrapDEK` 校验信封版本与密文版本一致后调用 decrypt；`CurrentVersion` 读取 `latest_version`，支持 Vault 侧轮换后的历史读取与 `DecryptAndRotate` 懒重加密。
  - **HMAC 盐 KDF 改造（M2-02）**：`DeriveHMACSalt` 对本地 fake KMS 使用租户主密钥以 HMAC-SHA256 计算 `KDF(租户主密钥, region_id)`；对 Vault 调用 Transit `hmac` 接口（`sha2-256`）在 Vault 内完成相同 KDF，租户主密钥不离开 Vault。`identity.Deriver` 只在进程内存按 `(tenant, region)` 缓存盐（启动时 `Prepare` 预取并 fail-closed），不新增任何数据库盐字段，不写日志、不随导出；字段/审计索引由盐再派生，跨租户/跨区域不可关联。本地/测试用 `L3_HMAC_TENANT_KEY_ID` + fake KMS 的 `DETECTION_HMAC_KEY` 租户主密钥验证，生产 Vault 使用 `L3_HMAC_TENANT_KEY_ID`（映射 `<L3_VAULT_KEY_PREFIX><L3_HMAC_TENANT_KEY_ID>`）。
  - **HMAC 盐轮换双写与索引重建（M2-02）**：`DeriveHMACSaltVersion` 支持按 KMS 密钥版本派生旧盐（fake KMS `RotateHMACKey` / Vault Transit `hmac` 的 `key_version`），`KMSHMACSaltSource` 按 `L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION` 提供上一代盐；启动时同时预取新旧盐并校验不同，失败或相同均 fail-closed。V11 迁移仅新增过渡列（`device.*_hmac_previous`、`device_identity_history.value_hmac_previous`、`event_record/compliance_result/action.device_id_hash_previous`），写入路径双写、查询路径双读，不改变既有列与 `command_id`；`dataplane rebuild-hmac [--batch-size N] [--pause D] [--dry-run]` 分批解密 L3 密文重算新索引，逐行校验旧索引与上一代盐一致后回填，按主键游标可重入；无法映射的行计数 >0 时非零退出，必须保留上一代配置排查，不得关闭窗口。盐仍仅在进程内存使用，过渡列仅存 32 字节 HMAC 值。
  - 依赖故障、鉴权失败、5xx、超时与响应异常返回可识别的 `l3.ErrKMSUnavailable` 并 fail-closed，禁止回落 fake KMS；错误与日志不包含令牌、KEK、租户主密钥、盐或明文。
  - 本地契约测试（`data-plane/internal/l3/vault_test.go`、`salt_test.go` 与 `internal/identity/identity_test.go`）覆盖 HTTPS/CA、token/namespace、轮换/历史读取/懒重加密、版本篡改、未知 key、503/403/取消超时 fail-closed、令牌文件、配置校验，以及 fake/Vault 同租户主密钥盐一致性、租户/区域隔离、盐内存缓存与失败 fail-closed。
- **仍待完成（归 M4-08 现场或后续 M2-02 切片）**：
  1. **密钥域现场映射**：企业 Vault 命名空间、租户/区域到 keyID 与 `L3_HMAC_TENANT_KEY_ID` 的映射、权限策略与租户主密钥创建/轮换流程现场确认；HMAC 盐轮换双写窗口与 `rebuild-hmac` 索引重建代码路径已实现并经本地契约/集成测试验证（§7.3.2），企业 Vault 现场轮换演练与过渡列后续 contract 清理按 M4-08/后续发布执行。
  2. **远程认证方式**：当前支持短期令牌文件/环境变量；Vault K8s Auth/AppRole 自动换取短期令牌与轮换由目标环境接入时补充（M4-08）。
  3. **现场验收证据**：企业 Vault 测试环境完成连接、密钥创建/轮换、历史读取、懒重加密、依赖故障与回滚演练，并保留原始输出与 Secret 扫描结果；在此之前保持矩阵“本地适配器与 HMAC 盐 KDF 已验证、目标环境现场接入待 M4-08”口径。
- break-glass 应急账号（M2-02 本地代码路径已实现）：每个环境最多 1 个本地应急账号、凭证仅存外部 KMS/Vault/Secret 挂载的 PBKDF2 校验器、双人审批后启用（请求人不可自批）、TTL 上限 24 小时、登录与全部操作强制审计并触发 P1（CRITICAL）告警、支持紧急吊销并即时撤销全部应急会话；本地演练与操作步骤见 §7.3.3。企业 IdP 现场联调、多副本共享状态与离线审批流程归 M4-08；完成前本地测试账号不得进入生产 profile。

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

1. **准备凭证校验器**：在受控终端生成 PBKDF2-SHA256 校验器（示例命令仅写入运行期 Secret 目录，权限 `0600`，禁止提交仓库）：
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
   Compose 形态 D 将校验器放入 `TCGP_SECRETS_DIR/break_glass_credential`；Kubernetes 形态通过 Secret 只读挂载到 `/run/secrets/break_glass_credential`。
2. **配置启用**：设置 `BREAK_GLASS_ENABLED=true`、`BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS`（逗号分隔 UUID）、`BREAK_GLASS_CREDENTIAL_FILE=/run/secrets/break_glass_credential`；`BREAK_GLASS_SESSION_TTL` 默认/最大 `24h`、`BREAK_GLASS_APPROVAL_TTL` 默认 `1h`。同时保持 `AUTH_OIDC_ENABLED=true` 与 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`；任何不满足组合均启动 fail-closed。
3. **双人审批激活**：由正常 OIDC ADMIN 会话调用（写接口需 `Idempotency-Key` 与 `X-CSRF-Token`）：
   ```bash
   POST /api/v1/auth/break-glass/activations
   Body: {"reason":"IdP outage","changeTicket":"CHG-BG-001"}
   ```
   随后由**两名不同的 ADMIN 审批人**（请求人不可自批）分别调用 `POST /api/v1/auth/break-glass/activations/{activationId}:approve`，请求体可选 `{"note":"confirmed"}`；两名审批通过后状态转为 `ACTIVE`，生效窗口为批准时刻起 `BREAK_GLASS_SESSION_TTL`（≤24h）。待审批超过 `BREAK_GLASS_APPROVAL_TTL` 自动 `EXPIRED`；同一环境存在 `PENDING_APPROVAL`/`ACTIVE` 时再次申请返回 409。
4. **应急登录与使用**：调用 `POST /api/v1/auth/break-glass/login`，请求体 `{"accountId":"break-glass","password":"<临时口令>","regionId":"<可选区域 UUID>"}`；仅在 `ACTIVE` 窗口且口令校验通过时返回 200 并下发 `TCGP_SESSION`（HttpOnly+Secure+SameSite=Lax）与 `TCGP_CSRF` Cookie，响应不包含口令与任何令牌。应急会话活动有效期不超过激活截止时间；登录失败返回通用 `AUTH_401`（审计记录具体原因，不泄露口令）。
5. **强制审计与 P1 告警**：激活申请/审批/吊销/过期、登录成功与失败写 `auth.break-glass.*`；应急会话的每个请求由过滤器写 `break-glass.access`（含方法、路径、状态码与激活 ID，即便 CSRF/越域拒绝也写 `DENY`），并全部通过 `AuditAlertSink` 发出 `severity=CRITICAL`（P1）告警（`BREAK_GLASS_REQUESTED/APPROVED/ACTIVATED/REVOKED/EXPIRED/LOGIN/LOGIN_DENIED/ACCESS/ACCESS_DENIED/...`）；生产日志告警可接入外部通道（M4-08）。
6. **紧急吊销与收尾**：调用 `POST /api/v1/auth/break-glass/activations/{activationId}:revoke`（ADMIN，请求体可选 `{"reason":"compromised"}`），状态变为 `REVOKED` 并立即撤销该激活窗口的全部应急会话；后续用旧 Cookie 或再次登录均返回 401。也可调用 `GET /api/v1/auth/break-glass/status` 查询当前/最近状态。事件结束后应更换外部 Secret 中的校验器并禁用 `BREAK_GLASS_ENABLED` 滚动重启。
7. **本地演练与边界**：`BreakGlassIntegrationTest` 使用本地标准 OIDC 测试 IdP 验证双人审批、自批拒绝、24h TTL/过期、错误口令拒绝、伪造身份头防护、每次操作审计与 P1 告警、吊销即时失效及响应不含口令/令牌；`BreakGlassServiceTest` 覆盖 TTL 过期与吊销单元逻辑。当前激活/会话状态与 OIDC 会话同为进程内存储，多副本共享状态与离线双人审批流程归 M4-08，不在 M2 宣称现场生产就绪。

### 7.4 目标能力（非当前现状）

- 区域断网 72 小时自治、恢复后 5 分钟对账及连续失败升级已按 M3-02 提供开发态核心实现、内部端点与本地确定性演练（§4.3），可用于本地/专用测试环境验证；目标环境完整 72 小时演练、真实中心-区域网络与生产 SLA 验收归 M3-10 收尾专项与 M4-08，完成前不得作为生产现场既有承诺。
- 告警由值班人员人工创建/更新 Issue；自动建 Issue 不是当前能力。
- 真实 OIDC 与外部 KMS/Vault **不是仅替换 values/Secret**：OIDC 需完成认证、组映射、令牌校验、break-glass 与桩头禁用验证；KMS/Vault 已实现 Vault Transit 适配器、HMAC 盐 `KDF(租户主密钥, region_id)`、轮换双写窗口与索引重建（`rebuild-hmac`）及本地契约/集成测试（M2-02），目标环境仍需完成 Vault 连接/租户主密钥/令牌配置、轮换、历史读取、故障与回滚现场验证（M4-08）。完成前只能使用明确隔离的本地开发桩/fake KMS，不得宣称生产接入完成。

## 8. 项目看板

- 地址：https://github.com/users/pinglife80/projects/1
- 状态列：Backlog、This Week、In Progress、In Review、Done
- 自动加入：`Auto-add to project`，过滤器 `is:issue,pr is:open`
- 看板字段与视图变更需在 PR 中说明，保持与 playbook 2.5 状态机一致。
