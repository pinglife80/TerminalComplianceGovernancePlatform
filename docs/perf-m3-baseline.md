# 本地/测试环境 M3-09 合成负载性能基线（10,000 终端稳态 + 3 倍突发）

| 项 | 内容 |
|---|---|
| 被验证基线 | `main@e18107839d6cb92a86f0185c13f094ff28d1d08e`；运行工作区 `worktree_dirty=1 worktree_hash=b9533b78450af972`（`hash_scope=code-paths`，仅覆盖 `control-plane data-plane algorithm frontend/src frontend/package.json frontend/pnpm-lock.yaml contracts deploy tests/e2e tests/web scripts Makefile`，不含 `docs/README`；运行时刻工作区清单与哈希见产物 `.artifacts/perf-m3/git-info.txt`） |
| 执行日期 | 2026-12-24（Asia/Shanghai），runId `20261224114626-859015`（含 M3-02 自治运行态/离线缓冲持久化与差异 CSV 导出、M3-07 门户审计锚点面板改动后的当前代码工作区复测） |
| 执行环境 | Linux 6.8.0-51-generic x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；独立 Compose 项目 `tcgp-m3-perf-baseline`；控制面 28380、数据面 28381、Syslog UDP 11544、PostgreSQL 16、Kafka、HTTP Pull fixture 均在本机单机 |
| 覆盖层 | `deploy/compose/docker-compose.dev.yml` + `tests/e2e/docker-compose.mainline.yml` + `tests/e2e/docker-compose.perf.yml` + `tests/e2e/docker-compose.m3-perf.yml`；关闭非目标后台任务（自治/审计归档/准入/名单），覆盖 `ENFORCEMENT_APPROVAL_TTL=30m`、`ENFORCEMENT_EFFECTIVE_WINDOW=6h` 避免长稳态处置到期回滚 |
| 运行参数 | `M3_DEVICES=10000`（Syslog 5,000 + HTTP Pull 5,000）；稳态 600,000 ms 内每终端 1 条未授权 USB 事件（16.667 EPS，共 10,000 条）；随后 60,000 ms 3 倍突发（50 EPS，共 3,000 条，突发事件均匀复用 3,000 个终端并覆盖双入口，验证检测与处置幂等）；`M3_SOAK_CYCLES=1`；`M3_ENFORCE=1`；预期事件 13,000、预期唯一动作 10,000 |
| 可重复命令 | `M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m3" bash scripts/release/perf-m3-baseline.sh`（设备数/阶段窗口/端口/产物目录通过 `M3_*` 环境变量覆盖） |
| 原始产物 | `.artifacts/perf-m3/`：`perf-events.csv`（13,000 行逐事件明细）、`timeseries.csv`、`resources.csv`、`api-latency.csv`、`m3-schedule.csv`、`m3-phases.json`、`syslog-send-times.csv`、`data-plane-metrics.json`、`ingest-stats.json`、`detection-stats.json`、`enforcement-stats.json`、`db-summary.json`、`perf-summary.json`、`perf-report.md`、`git-info.txt`、`environment.txt`、`run-params.json`、`compose-<run>.log`、`approver.log` |
| 结论 | 当前开发态代码工作区本地真实主链 10,000 终端稳态 + 3 倍突发短时基线 PASS；不代表 24 小时稳定性、目标环境硬件/网络、真实主备切换、真实对象存储/WORM 或 50,000 EPS 已验收，上述归 M3-10/M4-08 专项窗口 |

## 1. 实测结果（基线 `e18107839d6cb92a86f0185c13f094ff28d1d08e` + 代码工作区 `b9533b78450af972`）

| 指标 | 实测值 | 口径与门槛 | 结果 |
|---|---|---|---|
| 事件 / 结果 / 处置命令 / EFFECTIVE / 终态命令审计 | 13000 / 13000 / 10000 / 10000 / 10000 | 双入口各 6,500；突发事件复用 3,000 个既有终端，处置按设备+规则版本幂等保持 10,000 条唯一动作；审批记录 10,000，审批审计 20,000，审计记录总数 30,000 | PASS |
| 检测时延（事件时间→结果，全量） | P50 178.829 ms，P95 5182.7 ms，P99 7381.238 ms，Max 7814.903 ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s | PASS |
| 检测时延（稳态 10,000 事件） | P50 72.419 ms，P95 326.919 ms，P99 357.777 ms，Max 425.325 ms | 阶段观察与门槛复核 | PASS |
| 检测时延（3 倍突发 3,000 事件） | P50 2727.776 ms，P95 7372.757 ms，P99 7737.817 ms，Max 7814.903 ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s | PASS |
| 检测管道时延（入库→结果） | P50 12.09 ms，P95 22.603 ms，P99 28.158 ms，Max 67.074 ms | 观察项 | — |
| 处置回读时延（决策→生效，含合成自动审批） | P50 248.257 ms，P95 363.436 ms，P99 411.927 ms，Max 580.515 ms | NFR-PERF-02：P95 ≤ 5s；按唯一 command_id 去重统计 | PASS |
| Outbox 投递时延（created_at→published_at） | P50 101.169 ms，P95 192.528 ms，P99 418.779 ms，Max 579.983 ms | 观察项 | — |
| Outbox 积压与排空 | 峰值未发布 34 条，峰值积压年龄 518.331 ms，最终未发布 0 条；突发结束后排空 7955 ms | 最终积压 0；积压 ≤ 10 分钟（≤600000 ms）内消化 | PASS |
| 处置成功率 | 1.0000（10000 成功 / 0 失败 / 0 回滚） | M3 口径 ≥ 99.9%，且为 100% 生效 | PASS |
| 错误率与正确性 | 端到端失败率 0；采集错误率 0；检测错误率 0；处置失败/回滚率 0；死信 0；动作告警 0；双入口事件/结果无丢失 | M3 口径端到端失败率 ≤ 0.1%、无消息丢失 | PASS |
| Syslog UDP 队列 | 入队 6500 / 处理 6500，丢弃 0，队列峰值深度 168 / 容量 4096 | 突发下不丢事件；队列深度 ≥ 3/4 容量时触发 `SYSLOG_QUEUE_PRESSURE` 限频告警（本次未触发） | PASS |
| API 读接口 P95 | `/api/v1/compliance-results` 10.11 ms（Max 25.781 ms）；`/api/v1/actions` 33.942 ms（Max 36.771 ms），各 20 次采样 | NFR-PERF-04：P95 ≤ 300 ms | PASS |
| 资源峰值 | 控制面 CPU 80.52%、内存 464.7 MiB；数据面 CPU 28.25%、内存 27.29 MiB；Kafka CPU 230.17%、内存 634.5 MiB；PostgreSQL CPU 171.31%、内存 206 MiB；pull-fixture CPU 22.21%、内存 21.12 MiB | 8 vCPU / 30 GiB 单机 | — |
| 端到端耗时 | 670,307 ms（约 11.2 分钟；含 600 s 稳态 + 60 s 突发与排空） | `M3_TIMEOUT_SECONDS=1800` | PASS |

所有 13,000 条原始明细保存在 `.artifacts/perf-m3/perf-events.csv`，含 `event_id`、`source_id`、`result_id`、`command_id`、`state`、`attempts`、`detection_event_ms`、`detection_pipeline_ms`、`outbox_publish_ms`、`enforcement_ms` 与各阶段时间戳；负载仅使用合成 MAC 与文档保留 IP `192.0.2.0/24`，不含真实终端信息或 L3 明文。

`db-summary.json` 关键字段：

```json
{"events":13000,"events_by_source":{"http-pull-e2e":6500,"syslog-e2e":6500},"results":13000,"results_by_verdict":{"FAIL":13000},"actions":10000,"actions_effective":10000,"actions_by_state":{"EFFECTIVE":10000},"audit_records":30000,"terminal_audits":10000,"approval_audits":20000,"action_approvals":10000,"outbox_total":13000,"outbox_published":13000,"outbox_unpublished":0,"ingest_dead_letters":0,"action_alerts":0}
```

## 2. 相对 2,000 终端基线与脚本/实现修正

M3-09 在 [perf-baseline.md](perf-baseline.md) 的 2,000 终端口径上扩展为 10,000 终端稳态 + 3 倍突发，过程中完成以下修正（均未降低门槛）：

- `tests/e2e/m3_load.py`：新增 M3 阶段负载生成；修正突发事件分配为 `index * devices // burst_count`，使 3,000 条突发事件均匀覆盖全部终端与 Syslog/HTTP Pull 双入口（修复前 `burst_count < devices` 时只覆盖前 3,000 个末端、突发全部落到单一 Syslog 入口）。
- `tests/e2e/docker-compose.m3-perf.yml`：关闭非目标后台任务降低测量噪声，并将 `ENFORCEMENT_APPROVAL_TTL` 覆盖为 `30m`、`ENFORCEMENT_EFFECTIVE_WINDOW` 覆盖为 `6h`，避免 mainline 的 15s/10m 短窗口在 10 分钟稳态后使既有处置到期回滚。
- `scripts/release/perf_analyze.py`：新增 `--expected-events`、`--expected-actions`、`--schedule-csv`、`--burst-end-ms`、`--max-outbox-drain-ms`、`--error-rate-max`、`--success-rate-min`、`--baseline-sha`、`--environment`；处置时延按唯一 `command_id` 去重、按 steady/burst 阶段统计、计算突发后 Outbox 排空，端到端失败率按缺失事件/结果/唯一动作计算，结果与报告写入基线 SHA、代码工作区哈希与环境边界。
- `data-plane/internal/ingest/syslog/server.go`：UDP 读取与同步事件处理解耦（4 MiB 读取缓冲 + 4096 深度有界队列，单 worker 顺序处理保持顺序），修复 60 秒 50 EPS 突发下同步处理短暂变慢导致的内核接收队列溢出（修复前一轮实测容器 `RcvbufErrors=16`，丢失 16/13000 条 Syslog 突发事件）；新增 `TestUDPServerQueuesBurstWhileHandlerBlocked` 覆盖并发与突发回归。
- `data-plane/internal/ingest/stats.go` + `server.go`：在 `GET /api/v1/ingest/stats` 暴露 `syslog_enqueued/syslog_processed/syslog_dropped/syslog_queue_depth/syslog_queue_peak/syslog_queue_capacity`；队列深度 ≥ 容量 3/4 时按 5 秒限频触发 `SYSLOG_QUEUE_PRESSURE` 告警（不含原始报文），并以单元测试覆盖阈值触发与限频。
- `control-plane/src/main/java/com/tcgp/controlplane/bff/DataPlaneClient.java` + `application.yml`：控制面归档运行/校验改用独立长超时客户端（`app.data-plane.long-read-timeout-ms`，默认 30s）避免与数据面 3s 上报形成等时超时竞态；Hikari 增加 `validation-timeout: 1000`（< `connection-timeout` 3000ms）限制数据库重启后坏连接校验阻塞。
- `scripts/release/perf-m3-baseline.sh` + `chaos-m3-drill.sh`：`worktree_hash` 改为仅对代码/部署/测试/脚本路径计算（`hash_scope=code-paths`），使文档修订不再改变哈希，性能与混沌证据可绑定同一代码工作区快照（本次双方均为 `b9533b78450af972`，覆盖 M3-02 自治运行态/离线缓冲持久化与差异导出、M3-07 锚点面板等全部当前改动）。

## 3. 复现与原始输出摘录

```text
$ M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m3" bash scripts/release/perf-m3-baseline.sh
==> M3 合成负载基线 SHA=e18107839d6cb92a86f0185c13f094ff28d1d08e worktree_dirty=1 worktree_hash=b9533b78450af972 devices=10000 (syslog=5000, http=5000) steady_ms=600000 burst_ms=60000 burst_multiplier=3 soak_cycles=1
PASS 真实规则发布 R-DEMO-001 status=DISTRIBUTING desiredVersion=1
PASS Kafka 消费组就绪（含冷启动 __consumer_offsets 初始化）
PASS 生成 M3 HTTP Pull 负载 6500 条，总计划 13000 条，稳态 16.667 EPS，突发 50.0 EPS
PASS 发送 M3 Syslog 负载 6500 条，端口 11544
PASS 负载与处置完成: events=13000 results=13000 effective=10000 audit=30000 outbox_pending=0 elapsed_ms=670307
# M3-09 合成负载性能基线摘要（10000 终端/稳态+3倍突发）
- 基线 SHA：e18107839d6cb92a86f0185c13f094ff28d1d08e；环境边界：dev-compose 单机本地合成负载（10k 终端口径；24h 稳态与目标环境上限在 M3-10 收尾专项）；代码工作区快照 worktree_dirty=1 worktree_hash=b9533b78450af972（不含 docs/README）
- 结论：PASS
PASS M3 合成负载性能基线完成（基线 e18107839d6cb92a86f0185c13f094ff28d1d08e，devices=10000，事件=13000）
```

`approver.log` 为空（无审批失败重试），`perf-summary.json` 中 `failures=[]`、`passed=true`。

## 4. 容量观察与明确边界

- 本基线验证 10,000 合成终端、稳态 16.667 EPS 与 3 倍突发 50 EPS 的本地单机 Compose 短时行为；3 倍突发检测 P95 为 7372.757 ms，虽满足 P95 ≤ 10s，但余量约 2.6s，目标环境须结合真实硬件/网络与 24 小时稳态复验并保留余量。
- 资源峰值主要来自 Kafka（约 2.30 核）与 PostgreSQL（约 1.71 核），控制面约 0.81 核；8 vCPU 单机下短时峰值未打满，但不外推为多区域/目标环境容量或 24 小时持续负载结论。
- 开发态使用模拟厂商适配器、单机 Compose 与合成终端；24 小时稳定性、真实主备数据库自动切换、K8s 网络隔离、真实对象存储/WORM、现网准入与 50,000 EPS（NFR-PERF-03，属 R3/M4）不在本基线结论内，统一由 M3-10 收尾专项与 M4-08 目标环境验收承接，不静默降低门槛。
