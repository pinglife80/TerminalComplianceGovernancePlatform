# Runbook

部署、回滚与故障处置手册。所有生产变更必须先在 staging 验证，并记录变更单号。

## 1. 本地启动

```bash
docker compose -f deploy/compose/docker-compose.dev.yml up -d --build
make contract-check
make verify
make smoke
```

前端：Compose 已包含 `frontend` 容器（Nginx 静态托管 `dist` 并将 `/api` 反向代理到 `http://control-plane:8080`，端口 5173）。如需 Vite 热更新开发，先停止 Compose frontend 服务，再执行 `cd frontend && pnpm install && pnpm dev`（`/api` 代理目标按控制面实际端口调整，默认 Compose 为 8080，本机端口覆盖时可能为 18080）。容器内构建也可单独验证：
```bash
docker build -f frontend/Dockerfile -t tcgp-frontend:local .
docker run --rm -p 15173:8080 tcgp-frontend:local
```
控制面：Compose 以 `demo` Profile 启动控制面（端口 8080），提供仅本地使用的审计写入端点；BFF 通过 `DATA_PLANE_URL`（默认 `http://localhost:8081`，Compose 内为 `http://data-plane:8081`）聚合区域数据面只读接口。
数据面：Compose 以 `DEMO_MODE=true` 启动数据面（端口 8081），挂载 `tests/e2e/rules` 演示规则；E2E 旅程端点 `POST /api/v1/demo/journey` 仅在 demo 模式注册。配置 `POSTGRES_DSN` 时额外暴露 `GET /api/v1/devices`、`GET /api/v1/compliance-results`、`GET /api/v1/actions` 只读查询端点与 `GET /api/v1/devices/{deviceIdHash}/sensitive?field=hostname|ip|mac`（L3 明文短时解密，must 经控制面 `device:sensitive:read` 鉴权与审计），由控制面 BFF 聚合。

门户 Web 验收（M1）：前端 6 个页面分别为设备资产、检测结果、处置状态、规则治理、审计查询与 M1 运行验证，所有请求仅经控制面 BFF `/api/v1/**` 并透传 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`/`X-User-Id`。`/runtime` 聚合 `GET /api/v1/bff/runtime`（控制面 + 数据面 health/ingest/detection/enforcement/metrics）并可触发 `POST /api/v1/demo/journey?failure=command_rejected|readback_mismatch`，成功后设备、检测结果、处置指令与审计记录均可在对应页面联调查看；`/rules` 提供 `GET /api/v1/rules:releases`、校验、发布、审批、ACK 与回滚；`/audit` 调用 `GET /api/v1/audit` 与 `GET /api/v1/audit:verify`。角色对应关系：中心管理员=ADMIN（全部权限，含规则写入与敏感查看）、区域运营=OPERATOR（含 `device:sensitive:read`、`enforcement:execute`，无 `rule:write`）、审计员=AUDITOR（含 `audit:export`，无敏感查看）、只读观察员=VIEWER（仅只读权限）；默认 L3 脱敏，查看明文必须由服务端鉴权并写入审计链。
如需源码方式单独启动，数据面示例：
`DEMO_MODE=true DEMO_CONTROL_PLANE_URL=http://localhost:8080 DETECTION_TENANT_ID=11111111-1111-4111-8111-111111111111 REGION_ID=22222222-2222-4222-8222-222222222222 DETECTION_RULES_PATH=../tests/e2e/rules DETECTION_IDENTITY_PEPPER=<32 字节以上> go run ./cmd/dataplane`。
采集接入默认关闭，按需设置以下环境变量：

| 变量 | 默认 | 说明 |
|---|---|---|
| `INGEST_SYSLOG_UDP_ADDR` / `INGEST_SYSLOG_TCP_ADDR` | 空 | RFC5424 Syslog 监听地址，如 `:5514` |
| `INGEST_PULL_URL` | 空 | HTTP Pull 数据源地址；`INGEST_PULL_INTERVAL` 默认 `30s` |
| `INGEST_RATE_PER_SEC` / `INGEST_BURST` | `1000` / `1000` | 单数据源令牌桶限流 |
| `INGEST_MAX_IN_FLIGHT` | `256` | 单数据源并发上限，超限按背压丢弃 |
| `INGEST_DLQ_SIZE` / `INGEST_DLQ_MAX_SAMPLE_BYTES` | `1000` / `4096` | 死信队列容量与原始样本上限 |
| `INGEST_OUTPUT_PATH` | 空 | 标准化事件 NDJSON 输出文件；为空时仅计数 |
| `DETECTION_RULES_PATH` | 空 | 规则 JSON 文件或目录；为空时关闭检测 |
| `DETECTION_TENANT_ID` | `tenant-local` | 检测作用域租户，规则 `scope.tenant` 需匹配或为 `*` |
| `DETECTION_IDENTITY_PEPPER` | 空 | 身份派生 pepper，至少 32 字节；启用检测时必需，生产从 KMS 注入 |
| `POSTGRES_DSN` / `KAFKA_BROKERS` | 空 | 两者同时配置时启用区域 PostgreSQL + Outbox + Kafka 持久化模式 |
| `DETECTION_OUTBOX_TOPIC` | `detected.results` | 检测结果 Kafka topic；CloudEvents type 为 `tcgp.compliance.result.v1` |
| `DETECTION_OUTBOX_INTERVAL` / `DETECTION_OUTBOX_BATCH_SIZE` | `1s` / `100` | relay 轮询间隔与单批读取上限 |
| `DETECTION_STORE_ATTEMPTS` / `DETECTION_OUTBOX_PUBLISH_ATTEMPTS` | `3` / `3` | 数据库写入与单轮 Kafka 投递重试次数 |
| `DETECTION_OUTBOX_BACKOFF` | `100ms` | 写入与投递的指数退避基数 |
| `DETECTION_RESULT_PATH` | 空 | 未配置 PostgreSQL 时的检测结果 NDJSON；为空时仅进程内幂等 |
| `DETECTION_EVENT_PATH` | 空 | 未配置 Outbox 时的事件 NDJSON；为空时仅计数 |
| `DETECTION_BUDGET` / `DETECTION_P95_BUDGET` | `2s` / `100ms` | 单事件评估预算与 P95 基线 |

检测默认关闭。本地启用示例：
`DETECTION_RULES_PATH=../control-plane/src/main/resources/rules/samples DETECTION_IDENTITY_PEPPER=<32 字节以上> go run ./cmd/dataplane`。
规则按 ID 取最高版本；同一 `event_id + rule_id + rule_version` 只产生一条结果。

配置 `POSTGRES_DSN` 与 `KAFKA_BROKERS` 后，`tenant_id`/`region_id` 必须为 UUID。检测结果与完整 CloudEvent 在同一事务分别写入 `compliance_result`、`outbox`，relay 再投递 Kafka 并回填 `published_at`。数据库唯一约束保证进程重启后的幂等；Kafka 采用至少一次语义，消费方按 `result_id` 去重。Kafka 失败保留 Outbox、累计 `attempts/last_error` 并持续重试，不在业务事务内远程发布。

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

`make smoke` 在健康检查后执行 E2E 旅程，覆盖未授权 USB 接入的检测、阻断、回读与审计可见；并注入设备拒绝、回读不一致两类失败。随后查询区域 PostgreSQL 并消费 Kafka，断言结果落库、Outbox 已发布、CloudEvents 契约与 L3 脱敏。结构化结果输出到终端，完整日志写入 `tests/e2e/logs/`（已加入 `.gitignore`）。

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
2. 由 release-please 生成版本 PR；该 PR 由 `GITHUB_TOKEN` 创建，不会自动触发 CI，需 close/reopen 后等检查通过再 squash 合并，合并后生成 tag 与 Release。
3. 手动触发制品发布（release-please 创建的 Release 不会触发该事件，原因同上）：
   ```bash
   gh workflow run release.yml --ref main -f tag=v0.2.2
   ```
   workflow 绑定 `prod` Environment，需人工审批后才会继续。
4. 发布产物：
   - 镜像（linux/amd64 + linux/arm64）：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-algorithm`、`tcgp-frontend`
   - 兼容静态包：`tcgp-frontend-<tag>.tar.gz`
   - Helm Chart：`tcgp-<version>.tgz`
   - 每个镜像的 SPDX JSON SBOM（4 份）
   - `release-digests.txt`（镜像 digest 清单，含 frontend）
   Release Notes 固定按“变了什么 / 需要用户做什么 / 已知问题”生成，并列出 digest。
5. 验证签名与产物（自检脚本 `scripts/release/verify-release.sh`，可用 `make release-check TAG=<tag>` 调用）：
   ```bash
   make release-check TAG=<tag>
   # 需要同时校验镜像架构与 cosign 签名时：
   CHECK_IMAGES=1 make release-check TAG=<tag>
   cosign verify ghcr.io/pinglife80/tcgp-control-plane:<tag> \
     --certificate-identity-regexp 'https://github.com/pinglife80/TerminalComplianceGovernancePlatform/.github/workflows/release.yml@refs/(heads/main|tags/.*)' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   gh release download <tag> --pattern 'sbom-*.spdx.json'
   gh release download <tag> --pattern 'release-digests.txt'
   ```
6. staging 部署（必须使用 Release 中的 digest）：
   ```bash
   TAG=v0.2.2 \
   CONTROL_DIGEST=sha256:... \
   DATA_DIGEST=sha256:... \
   FRONTEND_DIGEST=sha256:... \
   bash scripts/release/deploy-staging.sh
   ```
   脚本会部署控制面/数据面/前端、等待 rollout，并通过 port-forward 执行冒烟脚本（`scripts/release/smoke-staging.sh`）。完整生产基线（迁移 Job、Ingress、NetworkPolicy、PDB/HPA）通过 `deploy/helm/tcgp/values/` 与 Argo CD 落地，见 §3.2。
7. 冒烟通过后按 5% → 25% → 100% 灰度；每个区域执行：
   ```bash
   KUBE_CONTEXT=region-a \
   TAG=v0.2.2 \
   CONTROL_DIGEST=sha256:... \
   DATA_DIGEST=sha256:... \
   CONTROL_URL=https://region-a.example/api/v1/health \
   DATA_URL=https://region-a.example:8081/api/v1/health \
   bash scripts/release/rollout-region.sh
   ```
8. 每档观察至少 30 分钟：错误率、P95 时延、处置成功率、对账差异。

### 3.1 生产域名与证书

| 项 | 值 |
|---|---|
| 中心控制面 | `tcgp.example.com` |
| 区域控制面 | `<region>.tcgp.example.com` |
| 区域数据面 | `<region>-data.tcgp.example.com` |
| staging | `staging.tcgp.example.com`、`<region>-staging.tcgp.example.com` |

- `example.com` 为占位域名，备案与采购完成后替换为真实域名；替换时同步 Ingress、证书以及冒烟/回滚脚本中的 `CONTROL_URL`、`DATA_URL`。
- TLS 在入口 Ingress 或云负载均衡终止，仅开放 HTTPS；HTTP 请求返回 301 跳转 HTTPS。
- 证书由 ACME（Let's Encrypt）自动签发，使用 cert-manager `ClusterIssuer`；单域名走 HTTP-01，泛域名走 DNS-01。
- 私钥与 ACME 账户密钥存放于集群 Secret（生产接入 Vault/KMS，见 [ADR-0004](adr/0004-kms-vault.md)），禁止写入 Git、镜像、日志或环境变量明文。
- 证书有效期 90 天，到期前 30 天自动续期；续期失败由 cert-manager 告警并转发至 IM 群，到期前 30 天仍未续期则升级一级值班。

### 3.2 Kubernetes 生产部署（Helm + Argo CD）

Chart 通过 `role` 复用同一套模板：`control-plane`（中心控制面）、`data-plane`（区域数据面）、`frontend`（门户静态托管 + `/api` 反向代理）。本地/CI 与生产共用镜像和清单，环境差异只落在 values/Secret 上。

1. 本地校验 Chart（CI 与 `publish-chart` 执行相同检查）：
   ```bash
   helm lint deploy/helm/tcgp
   for values in \
     deploy/helm/tcgp/values/center-control-plane.yaml \
     deploy/helm/tcgp/values/center-frontend.yaml \
     deploy/helm/tcgp/values/region-data-plane.yaml; do
     helm template tcgp deploy/helm/tcgp -f "${values}" > /dev/null
   done
   helm template tcgp-frontend deploy/helm/tcgp \
     -f deploy/helm/tcgp/values/center-frontend.yaml \
     -f deploy/helm/tcgp/values/staging-overrides.yaml > /dev/null
   ```
2. 部署前在目标命名空间准备 Secret（由 External Secrets / Sealed Secrets 生成，禁止提交到 Git）：
   - 控制面：`tcgp-control-plane-secrets`、`tcgp-control-plane-db-migrations`（`FLYWAY_URL`/`FLYWAY_USER`/`FLYWAY_PASSWORD`）
   - 数据面：`tcgp-data-plane-secrets`（`POSTGRES_DSN`/`KAFKA_BROKERS`/`DETECTION_IDENTITY_PEPPER` 等）、`tcgp-region-db-migrations`
3. 用 `release-digests.txt` 为各组件指定 `image.digest`，禁止 `latest`；`migrations.enabled=true` 时 Flyway Job 作为 Helm/Argo CD PreSync hook 在业务 Pod 就绪前执行，迁移失败会阻断发布。
4. 通过 Argo CD 应用 `deploy/argocd/application-center.yaml` 与各区域复制替换后的 `application-region-template.yaml` 部署；自动同步关闭 prune、保留 selfHeal 检测漂移，删除资源需人工确认。目录约定见 [deploy/argocd/README.md](../deploy/argocd/README.md)。
5. 生产 values 显式关闭 demo Profile、`DEMO_MODE=false`；网关/Ingress 终止 TLS，前向认证与 OIDC 接入后，移除本地 `X-Roles` 信任头。域名与证书占位按 §3.1 替换。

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

## 5. 故障处置

| 现象 | 首查 | 处置 |
|---|---|---|
| 区域离线 | 节点心跳、网络链路 | 区域进入自治模式，恢复后 5 分钟内对账 |
| Kafka 积压 | 消费位点、分区倾斜、下游时延 | 扩容消费者或限流上游，禁止直接重置位点 |
| 处置不生效 | 回读结果、设备可达性、适配器日志 | 触发补偿回滚并升级告警，禁止重复下发同一 `command_id` |
| 中心不可达 | 控制面健康、数据库连接 | 区域按最后已知配置运行，禁止手工修改本地策略 |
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

## 6. 值班与升级

### 6.1 值班表

| 层级 | 邮箱组 | 主要职责 | 响应时限 |
|---|---|---|---|
| 一级值班 | `tcgp-oncall@example.com` | 接收告警、首查与止损，创建或更新 `p:0` Issue | 15 分钟内响应 |
| 二级升级 | `tcgp-escalation@example.com` | 安全与网络负责人，处理跨区域、设备与证书异常 | 30 分钟未恢复升级 |
| 三级升级 | `tcgp-leadership@example.com` | 数据主权、批量误阻断、审计不可用等重大事件 | 立即上报 |

- 值班按周轮换，每周一 10:00（Asia/Shanghai）交接，覆盖 7×24。
- 告警统一发送至 IM 群 `tcgp-alerts`；P0/P1 同时抄送一级邮箱组。
- 邮箱组与 IM 群均为别名占位，实际人员名单在内部值班系统维护，不入库。

### 6.2 升级与复盘

- 一级响应：平台告警自动创建 Issue 并标注 `p:0`。
- 二级升级：30 分钟未恢复，通知安全与网络负责人。
- 三级升级：涉及数据主权、批量误阻断或审计不可用时立即上报。
- 所有处置必须留审计记录，事后 48 小时内补复盘。

## 7. 待补

- D1 已确认（ADR-0005）；真实集群、命名空间与云厂商信息在采购落地后补充。
- D2、D3、D5、D8 已确认：身份源见 ADR-0006，中间件见 ADR-0007，合规口径见 `docs/compliance-baseline.md`，内部安全评审见 `docs/security/internal-review-2026-12.md`。
- D4 已完成真机验证（TC-D4-01~08），适配器与脱敏夹具见 `docs/device-lab.md`；[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) 已关闭。
- Prometheus/Grafana 与 SLO 告警已在本地 compose `observability` profile 落地；生产 APM、外部告警通道与 Helm ServiceMonitor 待采购或 M2 集群落地后补充。
- 生产部署基线（前端镜像、Helm values、迁移 Job、Ingress/NetworkPolicy/PDB/HPA、Argo CD 清单）已落地；真实集群/Kubeconfig、域名证书、OIDC 与 KMS/Vault 凭据落地后仅需替换 values/Secret 并同步 Argo CD。

## 8. 项目看板

- 地址：https://github.com/users/pinglife80/projects/1
- 状态列：Backlog、This Week、In Progress、In Review、Done
- 自动加入：`Auto-add to project`，过滤器 `is:issue,pr is:open`
- 看板字段与视图变更需在 PR 中说明，保持与 playbook 2.5 状态机一致。
