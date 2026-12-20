# 研发与运维度量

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

## M1 实测基线（2026-12-19）

| 指标 | 实测值 | 采集方式 |
|---|---|---|
| 检测到处置端到端 | 12ms（首轮 79ms） | E2E happy 用例 `duration_ms` |
| 处置成功率 | 33.3%（2 成功 / 2 失败 / 2 回滚） | 演示主动注入失败，非生产口径 |
| 对账差异 | 4 条，均由演示注入的回读不一致产生 | `GET /api/v1/metrics` |
| 审计链 | `valid=true`，链长 12 | `GET /api/v1/audit:verify` |
| 追踪透传 | `X-Trace-Id` 原样回写 | 控制面响应头 |
| CI 门禁 | `verify`、`secret-scan` 通过 | [PR #78 checks](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78/checks) |

完整命令与原始输出见 [milestone-1-issues.md](milestone-1-issues.md) 第 6 节。

## 复盘节奏

- 每周：查看交付与质量指标，更新 Issue 优先级。
- 每两周：复盘一次，输出 1-3 条可执行改进项，进入下个迭代。
- 每季度：复核指标目标是否仍匹配业务与容量规划。
