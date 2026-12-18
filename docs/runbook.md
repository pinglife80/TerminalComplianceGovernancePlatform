# Runbook

部署、回滚与故障处置手册。所有生产变更必须先在 staging 验证，并记录变更单号。

## 1. 本地启动

```bash
docker compose -f deploy/compose/docker-compose.dev.yml up -d --build
make contract-check
make verify
make smoke
```

前端：`cd frontend && pnpm install && pnpm dev`（端口 5173，`/api` 代理到 8080）。
控制面：Compose 以 `demo` Profile 启动控制面（端口 8080），提供仅本地使用的审计写入端点。
数据面：Compose 以 `DEMO_MODE=true` 启动数据面（端口 8081），挂载 `tests/e2e/rules` 演示规则；E2E 旅程端点 `POST /api/v1/demo/journey` 仅在 demo 模式注册。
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
| `DETECTION_RESULT_PATH` | 空 | 检测结果 NDJSON；为空时仅进程内幂等 |
| `DETECTION_EVENT_PATH` | 空 | `tcgp.compliance.result.v1` 事件 NDJSON；为空时仅计数 |
| `DETECTION_BUDGET` / `DETECTION_P95_BUDGET` | `2s` / `100ms` | 单事件评估预算与 P95 基线 |

检测默认关闭。本地启用示例：
`DETECTION_RULES_PATH=../control-plane/src/main/resources/rules/samples DETECTION_IDENTITY_PEPPER=<32 字节以上> go run ./cmd/dataplane`。
规则按 ID 取最高版本；同一 `event_id + rule_id + rule_version` 只产生一条结果。

接入计数与死信积压：`GET /api/v1/ingest/stats`；检测计数与 P95 延迟：`GET /api/v1/detection/stats`。

核心指标与追踪：

- 数据面 `GET /api/v1/metrics`：`throughput`（received/emitted/dead_lettered/rate_limited/backpressured/sink_errors）、`detection_latency`（events_evaluated/results_produced/p50_ms/p95_ms/p99_ms/within_budget）、`enforcement`（total/succeeded/failed/rolled_back/success_rate/reconciliation_differences）。
- 数据面 `GET /api/v1/enforcement/stats`：仅执行与对账明细。
- 控制面 `GET /api/v1/metrics`：`rulesTotal` 与 `reconciliationDiff`，需租户/区域上下文与 `RULE_READ` 权限。
- 追踪：入口读取 W3C `traceparent` 或 `X-Trace-Id`，非法值忽略并由请求号兜底；控制面响应回写 `X-Trace-Id`，日志 MDC 字段 `traceId` 可关联。

```bash
curl -sS http://localhost:8081/api/v1/metrics | jq .
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  http://localhost:8080/api/v1/metrics | jq .
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' \
  http://localhost:8080/api/v1/audit:verify | jq .
```

`make smoke` 在健康检查后执行 E2E 旅程，覆盖未授权 USB 接入的检测、阻断、回读与审计可见；并注入设备拒绝、回读不一致两类失败。结构化结果输出到终端，完整日志写入 `tests/e2e/logs/`（已加入 `.gitignore`）。

算法：`cd algorithm && uv run pytest`。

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
   - 镜像（linux/amd64 + linux/arm64）：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-algorithm`
   - 前端静态包：`tcgp-frontend-<tag>.tar.gz`
   - Helm Chart：`tcgp-<version>.tgz`
   - 每个镜像的 SPDX JSON SBOM
   - `release-digests.txt`（镜像 digest 清单）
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
   bash scripts/release/deploy-staging.sh
   ```
   脚本会部署控制面/数据面、等待 rollout，并通过 port-forward 执行冒烟脚本。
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

## 4. 回滚

```bash
helm history tcgp-control-plane -n tcgp-staging
helm rollback tcgp-control-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-data-plane -n tcgp-staging
helm rollback tcgp-data-plane <REVISION> -n tcgp-staging --wait
```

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
- 审计写入失败不阻断业务，事件进入有界重试队列并触发 `AUDIT_WRITE_FAILED` / `AUDIT_RETRY_FAILED` 告警；定时任务每小时校验各链，篡改触发 `AUDIT_CHAIN_TAMPERED`。

## 5. 故障处置

| 现象 | 首查 | 处置 |
|---|---|---|
| 区域离线 | 节点心跳、网络链路 | 区域进入自治模式，恢复后 5 分钟内对账 |
| Kafka 积压 | 消费位点、分区倾斜、下游时延 | 扩容消费者或限流上游，禁止直接重置位点 |
| 处置不生效 | 回读结果、设备可达性、适配器日志 | 触发补偿回滚并升级告警，禁止重复下发同一 `command_id` |
| 中心不可达 | 控制面健康、数据库连接 | 区域按最后已知配置运行，禁止手工修改本地策略 |
| 审计链断裂 | 链域与序号连续性 | 立即冻结相关审计写入，按规范重建并记录事件 |

## 6. 值班与升级

- 一级响应：平台告警自动创建 Issue 并标注 `p:0`。
- 二级升级：30 分钟未恢复，通知安全与网络负责人。
- 三级升级：涉及数据主权、批量误阻断或审计不可用时立即上报。
- 所有处置必须留审计记录，事后 48 小时内补复盘。

## 7. 待补

- D1 已确认（ADR-0005）；真实集群、命名空间与云厂商信息在采购落地后补充。
- 生产域名、证书轮换周期与值班表未在 M1 完成，新期限 M2 第 2 周，跟踪 [#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)。
- Prometheus/Grafana 与 SLO 告警尚未接入，新期限 M2 第 1 周，跟踪 [#80](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/80)。

## 8. 项目看板

- 地址：https://github.com/users/pinglife80/projects/1
- 状态列：Backlog、This Week、In Progress、In Review、Done
- 自动加入：`Auto-add to project`，过滤器 `is:issue,pr is:open`
- 看板字段与视图变更需在 PR 中说明，保持与 playbook 2.5 状态机一致。
