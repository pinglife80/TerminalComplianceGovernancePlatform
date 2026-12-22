# 2,000 终端真实主链性能基线报告（#150）

| 项 | 内容 |
|---|---|
| 被验证基线 | `1787fb2691169465b870bbc0251f6bc267f24f6d`（最终代码基线，含 Outbox/消费批量化修复、性能基线脚本及 PR #171 staging 修复；本报告已在最终基线重跑） |
| 执行日期 | 2026-12-22（Asia/Shanghai） |
| 执行环境 | Linux 6.8.0 x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；独立 Compose 项目 `tcgp-perf-baseline`（控制面 28280 demo Profile、数据面 28281、Syslog UDP 11534、PostgreSQL 16、Kafka 3.7.0、HTTP Pull fixture 9000，均在本机） |
| 运行参数 | `PERF_DEVICES=2000`；Syslog 1,000 终端 + HTTP Pull 1,000 终端；每个合成终端在 90,000 ms 窗口内产生 1 条未授权 USB 事件（约 22.2 事件/秒）；`PERF_ENFORCE=1` |
| 可重复命令 | `bash scripts/release/perf-baseline.sh`（参数通过 `PERF_DEVICES`/`PERF_SYSLOG_DEVICES`/`PERF_WINDOW_MS` 覆盖） |
| 原始产物 | `.artifacts/perf/`：`perf-events.csv`（2,000 行逐事件明细）、`timeseries.csv`、`resources.csv`、`http-inventory.csv`、`syslog-send-times.csv`、`data-plane-metrics.json`、`ingest-stats.json`、`detection-stats.json`、`enforcement-stats.json`、`db-summary.json`、`perf-summary.json`、`perf-report.md`、`compose-<run>.log`；最终 SHA 日志副本：`.artifacts/final-1787fb2/perf-baseline.log`、`.artifacts/final-1787fb2/perf-summary.json` |
| 结论 | 最终代码基线上本地真实主链 2,000 终端基线 PASS；本地单节点 K3s staging 的部署/主链/授权/Web/恢复验证另见 [staging-k3s.md](staging-k3s.md)，本性能报告不代表 NFR-PERF-03 50,000 EPS 目标或生产硬件容量 |

## 1. 实测结果（基线 `1787fb2`）

| 指标 | 实测值 | 口径与门槛 | 结果 |
|---|---|---|---|
| 事件 / 结果 / 处置命令 / EFFECTIVE / 终态审计 | 2000 / 2000 / 2000 / 2000 / 2000 | 双入口各 1,000，逐事件关联 | PASS |
| 检测时延（事件时间→结果） | P50 31.791 ms，P95 224.383 ms，P99 242.109 ms，Max 308.992 ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s | PASS |
| 检测管道时延（入库→结果） | P50 5.995 ms，P95 10.303 ms，P99 15.914 ms | 观察项 | — |
| 处置回读时延（决策→生效） | P50 156.195 ms，P95 211.888 ms，P99 236.018 ms，Max 263.671 ms | NFR-PERF-02：P95 ≤ 5s | PASS |
| Outbox 投递时延（created_at→published_at） | P50 95.656 ms，P95 149.311 ms，P99 161.57 ms | 观察项 | — |
| Outbox 积压 | 峰值未发布 5 条，峰值积压年龄 157.351 ms，最终未发布 0 条 | 无未解释积压 | PASS |
| 处置成功率 | 1.0000（2000 成功 / 0 失败 / 0 回滚） | ≥ 99% | PASS |
| 错误率 | 端到端失败率 0；采集错误率 0；检测错误率 0；处置失败/回滚率 0；死信 0；告警 0 | 端到端失败率 ≤ 1% | PASS |
| API 读接口 P95 | `/api/v1/compliance-results` 5.167 ms；`/api/v1/actions` 13.733 ms（各 20 次采样） | NFR-PERF-04：P95 ≤ 300 ms | PASS |
| 资源峰值 | 控制面 CPU 2.68%、内存 250.8 MiB；数据面 CPU 25.11%、内存 13.69 MiB；Kafka CPU 218.15%、内存 385.5 MiB；PostgreSQL CPU 118.83%、内存 60.69 MiB；pull-fixture CPU 6.29%、内存 12.61 MiB | 8 vCPU / 30 GiB 单机 | — |

所有 2,000 条原始明细保存在 `.artifacts/perf/perf-events.csv`，含 `event_id`、`source_id`、`result_id`、`command_id`、`state`、`attempts`、`detection_event_ms`、`detection_pipeline_ms`、`outbox_publish_ms`、`enforcement_ms` 与各阶段时间戳；未包含 L3 明文或真实终端数据（合成 MAC 与文档保留 IP `192.0.2.0/24`）。

## 2. 基线中修复的真实瓶颈

首次小规模测量发现主链每条约 1 秒才推进一条处置命令，定位到两个串行等待点并已在本基线提交修复与测试：

- `data-plane/internal/detection/outbox_relay.go`：`kafka.Writer` 未设置 `BatchTimeout`，逐条同步 `WriteMessages` 默认等待 1s 批量窗口；改为 5ms 并在 `outbox_relay_test.go` 增加断言。
- `data-plane/internal/enforcement/result_consumer.go`：原实现逐条同步提交 Kafka offset，单条提交约 30ms，限制吞吐；改为拉取与处理解耦、按批量或 200ms 空闲窗口合并提交，仍保持“处理成功后才提交、至少一次投递、失败重试当前消息”的语义；新增 `result_consumer_batch_test.go` 覆盖批量提交与失败重试。
- 性能脚本预创建 `detected.results` 主题并等待消费组稳定后再释放负载，消除冷启动 `__consumer_offsets` 初始化延迟对旧样本的污染；该等待不算入事件时延。

## 3. 复现与原始输出摘录

```text
$ bash scripts/release/perf-baseline.sh
PASS Kafka 消费组就绪（含冷启动 __consumer_offsets 初始化）
PASS 生成 HTTP Pull 负载 1000 条，窗口 90000 ms
PASS 发送 Syslog 负载 1000 条，窗口 90000 ms
PASS 负载与处置完成: events=2000 results=2000 effective=2000 audit=2000 outbox_pending=0 elapsed_ms=94077
PASS 2,000 终端真实主链性能基线通过（基线 1787fb2691169465b870bbc0251f6bc267f24f6d）
```

`db-summary.json` 关键字段：

```json
{"events":2000,"events_by_source":{"syslog-e2e":1000,"http-pull-e2e":1000},"results":2000,"results_by_verdict":{"FAIL":2000},"actions":2000,"actions_effective":2000,"actions_by_state":{"EFFECTIVE":2000},"audit_records":2000,"outbox_total":2000,"outbox_published":2000,"outbox_unpublished":0,"ingest_dead_letters":0,"action_alerts":0}
```

## 4. 边界与未覆盖项

- 本基线在单区域本地 Docker Compose 执行，使用本地模拟设备适配器与本地 PostgreSQL/Kafka，同一物理机内的 8 vCPU/30 GiB；**不代表**生产网络、跨主机 Kafka/数据库、真实交换机或本地单节点 K3s staging 的性能结论（K3s staging 已完成部署与真实主链 smoke，见 [staging-k3s.md](staging-k3s.md)）。
- 负载为 2,000 个合成终端在 90 秒窗口内各 1 条事件（约 22.2 事件/秒），通过真实 Syslog UDP 与 HTTP Pull 入口进入同一检测/Outbox/Kafka/处置/回读/审计主链；未覆盖 NFR-PERF-03 的 50,000 EPS 峰值容量目标与多区域/长稳测试。
- 未使用 demo `POST /api/v1/demo/journey` 或历史 12ms/25ms 数据；所有延迟均由真实主链数据库时间戳与进程指标计算。
- 结果绑定最终代码基线 `1787fb2` 与 `.artifacts/perf/`、`.artifacts/final-1787fb2/perf-*` 原始输出；历史基线 `86a53e6` 的旧样本仅作追溯，不再作为最终 SHA 证据。
