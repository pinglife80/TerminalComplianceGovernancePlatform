# 研发与运维度量

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-METRICS-001 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-29 | 文档全量复审：M1 真实主链证据标题去除"当前"歧义；适用基线 playbook V2.3 | 开发者 | 文档治理 |

单人 + AI 模式下只用少量指标驱动改进，避免度量本身成为负担。

## 交付指标

| 指标 | 定义 | 目标 | 采集方式 |
|---|---|---|---|
| 部署频率 | 每周合并到 main 并发布的次数 | ≥ 1 次/周 | release-please tag |
| 变更前置时间 | 首个提交到合并的时长 | ≤ 3 天 | Issue/PR 时间戳 |
| 变更失败率 | 发布后需回滚或热修的比例 | ≤ 15% | Release 记录 |
| 恢复时间 | 从告警到恢复的时长 | ≤ 30 分钟 | 告警时间线 |

## 质量指标

| 指标 | 目标 | 采集方式 |
|---|---|---|
| CI 通过率（首次） | ≥ 85% | GitHub Actions |
| 主干红时长 | 每次 ≤ 2 小时 | Actions 运行记录 |
| 测试覆盖（核心模块） | ≥ 70% | JaCoCo / go test / coverage.py |
| 高危依赖漏洞 | 0 个未处理 | Dependabot + CodeQL |
| 技术债配额 | ≥ 20% 迭代容量 | Issue 标签 `type:tech-debt` |

## 运维指标

| 指标 | 目标 | 来源 |
|---|---|---|
| 核心 API 可用性 | ≥ 99.95% | Prometheus `up{job=~"data-plane|control-plane-runtime"}`，SLO 规则见 `deploy/observability/prometheus/alerts.yml` |
| 检测时延 P95 | ≤ 10s | 数据面 `detection_latency_seconds` 直方图；JSON 见 `GET /api/v1/metrics` → `detection_latency.p95_ms` |
| Outbox 投递失败/积压 | 失败持续为 0，无未解释积压 | 数据面 `detection_errors_total`、`detection_outbox_failed_total`、`detection_outbox_retries_total`、`detection_outbox_published_total`；数据库 `outbox.published_at IS NULL`；告警 `DetectionProcessingErrors`、`DetectionOutboxPublishFailed` |
| 处置成功率 | ≥ 99% | 数据面 `enforcement_success_rate` 与 `enforcement_commands_total` |
| 区域对账差异 | 0 条未解释 | 控制面 `tcgp_reconciliation_diff`；数据面 `enforcement_reconciliation_differences_total` |
| 审计链校验 | 每日通过 | `GET /api/v1/audit:verify`，定时任务每小时执行 |

## 目标生产环境指标接入准备（M2-03 #212 本地/标准组件验证；目标集群验证归 M6）

Helm Chart 提供可选 Prometheus Operator `ServiceMonitor`（`tcgp.serviceMonitor.*` / values `serviceMonitor`）：control-plane 采集 `/actuator/prometheus`、data-plane 采集 `/metrics`，通过同命名空间 `http` Service 端口抓取，frontend 不提供指标端点不得启用。默认 `serviceMonitor.enabled=false`，目标集群安装 `monitoring.coreos.com` CRD 后按 Prometheus 选择器配置 `additionalLabels` 再开启。`serviceMonitor.path`、`interval`、`scrapeTimeout`、`relabelings`/`metricRelabelings` 可按环境覆盖；模板、selector 与正反例由 `helm lint` 与 `scripts/release/test_helm.py` 静态验证。目标环境 APM/ServiceMonitor 接入、采集脱敏与告警演练由 M6 验收（原 M2-03 #183 目标环境部分），本地模板不替代目标环境证据。

### M2-03 本地可观测与告警证据（2026-12-23，本地 Compose + 本地 k3d；目标环境归 M6）

- **可重复演练**：`bash scripts/release/observability-drill.sh`（本地 Compose `tcgp-obs-drill` 项目，合成数据，无真实凭证），原始输出与产物归档 `.artifacts/m2-03-obs/`（`webhook-requests.jsonl`、`trace-chain.txt`、`prometheus-targets.json`、`prometheus-rules.json`、`prometheus-alerts.json`、`alertmanager-alerts.json`、`alertmanager-silence.json`、`data-plane.log`、`data-plane-metrics.txt` 等）。
- **指标与抓取**：Prometheus `data-plane`、`control-plane-runtime`、`control-plane-business` 三个 job UP；规则加载 15 条告警（可用性、检测时延/错误/Outbox 投递、处置成功率、区域对账、接入容量）；数据面 `/metrics`、`/api/v1/metrics` 与控制面 `/actuator/prometheus`、`/api/v1/metrics:prometheus` 返回检测时延、处置成功率、对账差异与接入计数，且不含 MAC/IP/hostname 等 L3 明文。
- **结构化日志与 trace**：真实 Syslog 事件经采集→检测→Outbox/Kafka→处置→终态审计，`event_record.trace_id`、Outbox `trace_id`、`action.trace_id` 与 `audit_record.trace_id` 四段一致；数据面 JSON 访问日志携带 `X-Trace-Id` 相同 `trace_id`，`remote_addr` 按 `172.28.x.x:port` 脱敏，日志不含演练合成 MAC/IP/hostname。
- **告警规则与分级**：`deploy/observability/prometheus/alerts.yml` 覆盖 `DataPlaneDown`/`ControlPlaneDown`、`DetectionLatencyP95*`、`DetectionOutboxPublishFailed`、`EnforcementSuccessRate*`、`RegionSyncLag*` 与容量类 `IngestDeadLetterHigh`/`IngestBackpressure*`；区域生命周期告警由 `alerting.Service` 覆盖对账失败（`READBACK_MISMATCH`）、投递失败（`OUTBOX_PUBLISH_FAILED`）、处置失败（`EXECUTION_FAILED`/`ROLLBACK_FAILED`）、证书到期（`CERTIFICATE_EXPIRING`）与容量（`INGEST_BACKPRESSURE`/`INGEST_DEAD_LETTER`），并有单元/PostgreSQL 集成测试；演练中非法 Syslog 触发死信容量告警并使 `IngestDeadLetterHigh` 在 Prometheus firing、经 Alertmanager 路由并可创建 active silence。
- **Webhook 与失败降级**：通知配置 `ALERT_WEBHOOK_SECRET`（本地演练使用合成测试密钥）时输出 `X-TCGP-Timestamp`/`X-TCGP-Signature` HMAC-SHA256；演练中 `EXECUTION_FAILED` Webhook 持续返回 500，按 `ALERT_NOTIFY_MAX_ATTEMPTS=3` 与退避重试后通知状态 `FAILED`、降级到日志渠道写入摘要、生成 `NOTIFICATION_FAILED` 告警并写 `alert.notification.failed` 审计；接收器记录 3 次均带合法签名。
- **维护窗口/静默**：`ALERT_MAINTENANCE_WINDOWS`（JSON，支持来源/级别/类型过滤）命中容量告警时仍持久化 `alert/alert_event` 与 `alert.created` 审计，通知保持 `PENDING` 且不消耗重试次数，写 `alert.notification.deferred` 审计并在窗口结束后补发成功；Prometheus 侧通过 Alertmanager Silence API 创建/查询/删除静默（runbook §8.1.1/§8.1.2）。
- **ServiceMonitor 本地 k3d**：在本地单节点 k3d `tcgp-staging` 临时安装 `servicemonitors.monitoring.coreos.com` CRD，使用 staging values 渲染并 server-side dry-run/apply control-plane/data-plane `ServiceMonitor`（control-plane `/actuator/prometheus`、data-plane `/metrics`，`release: monitoring`），查询对象后清理临时命名空间与 CRD；frontend 开启 `serviceMonitor.enabled=true` 按预期渲染失败；`test_helm.py` 25 项与 `test_observability.py` 通过。
- **边界**：以上为本地 Compose/本地 k3d 标准组件与签名 Webhook 夹具演练，不包含商业 APM/日志平台、真实外部告警通道可达性、目标集群 Prometheus Operator 采集或多副本 HA 告警验证；上述目标环境项归 M6 现场验收，不将本地结果外推为生产就绪证据。

## M1 真实主链证据（2026-12-22，代码验证基线 `main@1787fb2`，M1 已完成）

审查基线为 `main` / `origin/main` @ `e550a3400012b5f04521b757aa6d158b083dc614`；整改 PR #156～#168 已合并入 `main@72b5d0d`，PR #171 修复本地 K3s staging 实测缺陷并合并入最终代码验证基线 `1787fb2691169465b870bbc0251f6bc267f24f6d`，main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892) 全绿；以下为同一最终 SHA 上重跑的真实主链、恢复演练、覆盖率与本地单节点 K3s staging 证据，M1 已完成（#148 按用户授权以本地单节点 K3s 验收，边界见 [final-acceptance.md](final-acceptance.md) 与 [staging-k3s.md](staging-k3s.md)）。不得用 demo、模块单测或未来 M2/M3/M4 指标替代。

| 证据项 | 当前实测值 | 采集方式与证据 |
|---|---|---|
| 单区域 2,000 终端真实主链 | 2,000 事件 / 2,000 结果 / 2,000 EFFECTIVE 命令 / 2,000 终态审计；Syslog 1,000 + HTTP Pull 1,000；90s 窗口（约 22.2 事件/秒） | `bash scripts/release/perf-baseline.sh`（基线 `1787fb2`），报告 [perf-baseline.md](perf-baseline.md)，日志 `.artifacts/final-1787fb2/perf-baseline.log` |
| 检测时延（事件时间→结果） | P50 31.791ms / P95 224.383ms / P99 242.109ms，Max 308.992ms（NFR-PERF-01 P95≤10s、P99≤30s） | 主链 PostgreSQL 逐事件原始明细 `perf-events.csv`、`.artifacts/final-1787fb2/perf-summary.json` |
| 处置回读时延（决策→生效） | P50 156.195ms / P95 211.888ms / P99 236.018ms，Max 263.671ms（NFR-PERF-02 P95≤5s） | `action.attempt_finished_at - compliance_result.evaluated_at`，阈值由 `scripts/release/perf_analyze.py` 强制 |
| Outbox/Kafka 投递与积压 | 发布 P50 95.656ms / P95 149.311ms / P99 161.57ms；峰值未发布 5 条、峰值积压年龄 157.351ms；最终未发布 0；投递失败/重试 0 | `timeseries.csv`、`db-summary.json`、`data-plane-metrics.json` |
| 错误率与处置成功率 | 处置成功率 1.0000（2000/2000）；端到端失败率、采集错误率、检测错误率、处置失败/回滚率均为 0；死信 0、告警 0 | `perf-summary.json`、`enforcement-stats.json` |
| API 读接口 P95 | `/api/v1/compliance-results` 5.167ms；`/api/v1/actions` 13.733ms（NFR-PERF-04 ≤300ms） | 每端点 20 次采样 `api-latency.csv` |
| 资源峰值 | 数据面 CPU 25.11% / 内存 13.69MiB；PostgreSQL CPU 118.83% / 内存 60.69MiB；Kafka CPU 218.15% / 385.5MiB；控制面 CPU 2.68% / 内存 250.8MiB（8 vCPU / 30GiB 单机） | `resources.csv`、`.artifacts/final-1787fb2/perf-summary.json` |
| 恢复演练 | 空库/重复迁移控制面 2/区域 8 不变；控制面与数据面真实重启；PENDING/RUNNING/RETRYING/COMPENSATING 恢复、设备拒绝/回读补偿/重试耗尽；DLQ 跨重启保留与幂等重放；审计内容篡改/删尾/整链删除与告警；待补写跨重启且无业务写入自动落链；最终双链 `valid=true` | `bash scripts/release/recovery-drill.sh`（基线 `1787fb2`），报告 [recovery-drill.md](recovery-drill.md)，日志 `.artifacts/final-1787fb2/recovery-drill.log` |
| 核心域覆盖率 | 数据面合计 75.33%（detection 76.64%、query 79.23%、enforcement 71.45%、ingest 75.31%、pipeline 72.46%、normalize 83.25%、identity 87.50%、l3 74.52%）；控制面 176 tests 通过且 JaCoCo check 通过；算法 15 tests、98.39% | `make verify-strict`（`.artifacts/final-1787fb2/verify-strict.log`）、`bash scripts/release/coverage-dataplane.sh`（`.artifacts/final-1787fb2/coverage-dataplane.log`） |
| CI 门禁 | `verify`、`db-migration`、`isolation-redaction`、`e2e-mainline`（真实 `make smoke` + Playwright journey/states）、`coverage`、`docs`、`secret-scan`、`compliance` 为 `main` 必需检查；机器人 PR 使用等价路径白名单门禁 | main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892)（`1787fb2`）、`scripts/check_pr.py` 与 `scripts/test_check_pr.py` |
| 本地单节点 K3s staging | 三角色 Helm + 不可变 digest 部署；控制面 2/数据面 8 迁移、重复迁移不变、RLS 跨区域 0 行；四类真实 staging smoke 全部 PASS；控制面/数据面 Pod 重启后持久数据与双链保持；NetworkPolicy 正反例与 HPA/PDB/拓扑对象验证通过 | `bash scripts/release/deploy-staging.sh`，日志 `.artifacts/staging/final-deploy-staging-2.log`，报告 [staging-k3s.md](staging-k3s.md) |

**边界**：以上性能为单区域本地 Compose + 模拟适配器/本地 fake KMS 的真实主链基线，不代表 NFR-PERF-03 的 50,000 EPS 目标、真实硬件或多区域容量；本地单节点 K3s staging 不等同于托管云 staging，且单节点未验证跨 zone 实际打散、Ingress 控制器/cert-manager TLS 与外部自定义 metrics adapter；OIDC 登录、KMS/Vault 适配、WORM 归档替身、多区域自治代码路径与 APM 指标模板已在 M2/M3/M4/M5 开发态落地并有本地测试/脚本证据，真实企业 OIDC、外部 KMS/Vault、真实 WORM 桶、多区域现场与外部 APM 接入按 M6-03/M6-04/M6-07 目标环境验收（2026-12-26 规划需求复审同步口径）。

R1 退出口径仍为系统设计 §14.1 的单区域 2,000 终端验收。任何口径调整均须先通过 ADR/设计变更，不得静默豁免。

## 历史 demo 实测（2026-12-19，非当前 M1 退出证据）

| 指标 | 历史 demo 实测值 | 采集方式 |
|---|---|---|
| 检测到处置端到端 | 12ms（首轮 79ms） | demo E2E happy 用例 `duration_ms`；不代表真实主链性能 |
| 处置成功率 | 33.3%（2 成功 / 2 失败 / 2 回滚） | 演示主动注入失败，非生产口径 |
| 对账差异 | 4 条，均由演示注入的回读不一致产生 | `GET /api/v1/metrics` |
| 审计链 | `valid=true`，链长 12 | `GET /api/v1/audit:verify` |
| 追踪透传 | `X-Trace-Id` 原样回写 | 控制面响应头 |
| CI 门禁 | `verify`、`secret-scan` 通过 | 历史 [PR #78 checks](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78/checks)，不代替当前 SHA 重验 |

历史完整命令与原始输出见 [milestone-1-issues.md](milestone-1-issues.md) 第 6 节。

## 复盘节奏

- 每周：查看交付与质量指标，更新 Issue 优先级。
- 每两周：复盘一次，输出 1-3 条可执行改进项，进入下个迭代。
- 每季度：复核指标目标是否仍匹配业务与容量规划。
