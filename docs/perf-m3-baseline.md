# 本地/测试环境 M3-09 合成负载性能基线（10,000 终端稳态 + 3 倍突发）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-PERF-M3-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 被验证基线 | `main@2f324b0cc294c7e08d63d3c11354d2426f833a37`（干净工作区 `worktree_dirty=0`，`worktree_hash=e3b0c44298fc1c14` 为空差异哈希；`hash_scope=code-paths` 覆盖 `control-plane data-plane algorithm frontend/src frontend/package.json frontend/pnpm-lock.yaml contracts deploy tests/e2e tests/web scripts Makefile`，不含 `docs/README`；运行时刻清单与哈希见产物 `.artifacts/perf-m3/git-info.txt`） |
| 执行日期 | 2026-12-25（Asia/Shanghai），runId `20261225145535-1933749`（PR #278/#280/#282 性能回归修复后的干净 `main@2f324b0` 基线复测） |
| 执行环境 | Linux 6.8.0-51-generic x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；独立 Compose 项目 `tcgp-m3-perf-baseline`；控制面 28380、数据面 28381、Syslog UDP 11544、PostgreSQL 16、Kafka、HTTP Pull fixture 均在本机单机 |
| 覆盖层 | `deploy/compose/docker-compose.dev.yml` + `tests/e2e/docker-compose.mainline.yml` + `tests/e2e/docker-compose.perf.yml` + `tests/e2e/docker-compose.m3-perf.yml`；关闭非目标后台任务（自治/审计归档/准入/名单/生命周期/数据源/节点注册/巡检/应急同步/平台运维告警），覆盖 `ENFORCEMENT_APPROVAL_TTL=30m`、`ENFORCEMENT_EFFECTIVE_WINDOW=6h` 避免长稳态处置到期回滚 |
| 运行参数 | `M3_DEVICES=10000`（Syslog 5,000 + HTTP Pull 5,000）；稳态 600,000 ms 内每终端 1 条未授权 USB 事件（16.667 EPS，共 10,000 条）；随后 60,000 ms 3 倍突发（50 EPS，共 3,000 条，突发事件均匀复用 3,000 个终端并覆盖双入口，验证检测与处置幂等）；`M3_SOAK_CYCLES=1`；`M3_ENFORCE=1`；预期事件 13,000、预期唯一动作 10,000 |
| 可重复命令 | `M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m3" bash scripts/release/perf-m3-baseline.sh`（设备数/阶段窗口/端口/产物目录通过 `M3_*` 环境变量覆盖） |
| 原始产物 | `.artifacts/perf-m3/`：`perf-events.csv`（13,000 行逐事件明细）、`timeseries.csv`、`resources.csv`、`api-latency.csv`、`m3-schedule.csv`、`m3-phases.json`、`syslog-send-times.csv`、`data-plane-metrics.json`、`ingest-stats.json`、`detection-stats.json`、`enforcement-stats.json`、`db-summary.json`、`perf-summary.json`、`perf-report.md`、`git-info.txt`、`environment.txt`、`run-params.json`、`compose-<run>.log`、`approver.log` |
| 结论 | 当前已合入的 `main@2f324b0` 本地真实主链 10,000 终端稳态 + 3 倍突发短时基线 PASS；不代表 24 小时稳定性、目标环境硬件/网络、真实主备切换、真实对象存储/WORM 或 50,000 EPS 已验收，上述纳入 M6 生产级验收（执行包见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 实测结果（基线 `main@2f324b0`，run `20261225145535-1933749`）

| 指标 | 实测值 | 口径与门槛 | 结果 |
|---|---|---|---|
| 事件 / 结果 / 处置命令 / EFFECTIVE / 终态命令审计 | 13000 / 13000 / 10000 / 10000 / 10000 | 双入口各 6,500；突发事件复用 3,000 个既有终端，处置按设备+规则版本幂等保持 10,000 条唯一动作；审批记录 10,000，审批审计 20,000，审计记录总数 40,000（含每次下发前配置快照审计 10,000） | PASS |
| 检测时延（事件时间→结果，全量） | P50 59.992 ms，P95 633.307 ms，P99 743.765 ms，Max 878.329 ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s | PASS |
| 检测时延（稳态 10,000 事件） | P50 56.791 ms，P95 295.932 ms，P99 322.19 ms，Max 382.555 ms | 阶段观察与门槛复核 | PASS |
| 检测时延（3 倍突发 3,000 事件） | P50 82.743 ms，P95 736.554 ms，P99 805.988 ms，Max 878.329 ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s；突发 P95 余量约 9.3s | PASS |
| 检测管道时延（入库→结果） | P50 8.672 ms，P95 13.541 ms，P99 18.336 ms，Max 71.096 ms | 观察项 | — |
| 处置回读时延（决策→生效，含合成自动审批） | P50 258.719 ms，P95 404.815 ms，P99 469.21 ms，Max 611.308 ms | NFR-PERF-02：P95 ≤ 5s；按唯一 command_id 去重统计 | PASS |
| Outbox 投递时延（created_at→published_at） | P50 102.662 ms，P95 238.267 ms，P99 284.157 ms，Max 362.701 ms | 观察项 | — |
| Outbox 积压与排空 | 峰值未发布 16 条，峰值积压年龄 327.113 ms，最终未发布 0 条；突发结束后排空 969 ms | 最终积压 0；积压 ≤ 10 分钟（≤600000 ms）内消化 | PASS |
| 处置成功率 | 1.0000（10000 成功 / 0 失败 / 0 回滚） | M3 口径 ≥ 99.9%，且为 100% 生效 | PASS |
| 错误率与正确性 | 端到端失败率 0；采集错误率 0；检测错误率 0；处置失败/回滚率 0；死信 0；动作告警 0；双入口事件/结果无丢失 | M3 口径端到端失败率 ≤ 0.1%、无消息丢失 | PASS |
| Syslog UDP 队列 | 入队 6500 / 处理 6500，丢弃 0，队列峰值深度 5 / 容量 4096 | 突发下不丢事件；队列深度 ≥ 3/4 容量时触发 `SYSLOG_QUEUE_PRESSURE` 限频告警（本次未触发） | PASS |
| API 读接口 P95 | `/api/v1/compliance-results` 12.961 ms（Max 26.241 ms）；`/api/v1/actions` 33.598 ms（Max 34.55 ms），各 20 次采样 | NFR-PERF-04：P95 ≤ 300 ms | PASS |
| 资源峰值 | 控制面 CPU 106.64%、内存 369.6 MiB；数据面 CPU 35.49%、内存 29.84 MiB；Kafka CPU 197.06%、内存 591.4 MiB；PostgreSQL CPU 107.74%、内存 255.2 MiB；pull-fixture CPU 21.99%、内存 20.74 MiB；Redis CPU 5.91% | 8 vCPU / 30 GiB 单机 | — |
| 端到端耗时 | 665,098 ms（约 11.1 分钟；含 600 s 稳态 + 60 s 突发与排空；采样窗口 `duration_ms=664424`） | `M3_TIMEOUT_SECONDS=1800` | PASS |

所有 13,000 条原始明细保存在 `.artifacts/perf-m3/perf-events.csv`，含 `event_id`、`source_id`、`result_id`、`command_id`、`state`、`attempts`、`detection_event_ms`、`detection_pipeline_ms`、`outbox_publish_ms`、`enforcement_ms` 与各阶段时间戳；负载仅使用 RFC 2544 基准测试保留段 `198.18.0.0/15` 唯一 IPv4、本地管理合成 MAC 与主机名（按 `ip:hostname` 稳定键入库），不含真实终端信息或 L3 明文。

`db-summary.json` 关键字段：

```json
{"events":13000,"events_by_source":{"http-pull-e2e":6500,"syslog-e2e":6500},"results":13000,"results_by_verdict":{"FAIL":13000},"actions":10000,"actions_effective":10000,"actions_by_state":{"EFFECTIVE":10000},"audit_records":40000,"terminal_audits":10000,"approval_audits":20000,"action_approvals":10000,"outbox_total":13000,"outbox_published":13000,"outbox_unpublished":0,"ingest_dead_letters":0,"action_alerts":0}
```

## 2. 相对历史基线的修正与性能回归整改（均未降低门槛）

M3-09 在 [perf-baseline.md](perf-baseline.md) 的 2,000 终端口径上扩展为 10,000 终端稳态 + 3 倍突发，并在 M3 系统设计功能补齐后完成以下修正与回归修复：

- `tests/e2e/m3_load.py`：新增 M3 阶段负载生成；修正突发事件分配为 `index * devices // burst_count`，使 3,000 条突发事件均匀覆盖全部终端与 Syslog/HTTP Pull 双入口；合成终端 IP 使用 RFC 2544 基准测试保留段 `198.18.0.0/15` 唯一 IPv4（避免共享 IP 触发身份冲突风暴）。
- `tests/e2e/docker-compose.m3-perf.yml`：关闭非目标后台任务降低测量噪声（自治/归档/准入/名单/生命周期/数据源/节点注册/巡检/应急同步/平台运维告警），并将 `ENFORCEMENT_APPROVAL_TTL` 覆盖为 `30m`、`ENFORCEMENT_EFFECTIVE_WINDOW` 覆盖为 `6h`，避免 mainline 的 15s/10m 短窗口在 10 分钟稳态后使既有处置到期回滚。
- `scripts/release/perf_analyze.py`：支持 `--expected-events`、`--expected-actions`、`--schedule-csv`、`--burst-end-ms`、`--max-outbox-drain-ms`、`--error-rate-max`、`--success-rate-min`、`--baseline-sha`、`--environment`；处置时延按唯一 `command_id` 去重、按 steady/burst 阶段统计、计算突发后 Outbox 排空，端到端失败率按缺失事件/结果/唯一动作计算，结果与报告写入基线 SHA、代码工作区哈希与环境边界。
- `data-plane/internal/ingest/syslog/server.go` + `ingest/stats.go`：UDP 读取与同步处理解耦（4 MiB 读取缓冲 + 4096 深度有界队列，单 worker 顺序处理保持顺序），`GET /api/v1/ingest/stats` 暴露 `syslog_enqueued/processed/dropped/queue_depth/queue_peak/queue_capacity`，队列深度 ≥ 容量 3/4 时按 5 秒限频触发 `SYSLOG_QUEUE_PRESSURE` 告警（不含原始报文）。
- PR #272（`894c106`）：性能覆盖层隔离非目标后台任务；PR #274（`31369f4`）V31 设备历史 HMAC 与 COALESCE 身份表达式索引；PR #276（`add38cd`）V32 审计链幂等去重索引。
- PR #278（`a2f4131`）：修复 `ip:hostname` 主键（本地管理随机 MAC 被排除）匹配缺陷，改为 `(ip_hmac, hostname_hmac)` 成对匹配并裁剪冗余 OR 条件，消除重复建档与身份冲突风暴；新增 V33 动作冷却索引与 V34 未关联检测结果身份回填部分索引；合并检测结果/Outbox/风险窗口锁/审计作用域往返；已终态命令的重复结果跳过重复领取。
- PR #280（`073f361`）：快照创建/恢复审计去重补充 `resource=device:<hash>` 命中 V32 索引，消除 10k 动作/40k 审计下锁内全链扫描；新增 V35 Outbox 未发布记录部分索引；`ListUnauditedTerminal` 终态审计核对降频为 10s（首次立即执行）。
- PR #282（`2f324b0`）：`findDevice` 按主键拆分简单索引等值查询（`ip:hostname` 当前/轮换前、MAC 当前/轮换前、COALESCE 表达式），仅主键未命中时查询合并别名，消除 10k 设备下每事件 `device` 全表扫描（实测 Seq Scan 6–22ms → Index Scan 0.16ms）；工作循环对领取到终态的命令立即写终态审计，10s 核对保留为崩溃恢复安全网。
- `control-plane/src/main/java/com/tcgp/controlplane/bff/DataPlaneClient.java` + `application.yml`：控制面归档运行/校验改用独立长超时客户端（`app.data-plane.long-read-timeout-ms`，默认 30s）避免与数据面 3s 上报形成等时超时竞态；Hikari 增加 `validation-timeout: 1000`（< `connection-timeout` 3000ms）限制数据库重启后坏连接校验阻塞。
- `scripts/release/perf-m3-baseline.sh` + `chaos-m3-drill.sh`：`worktree_hash` 改为仅对代码/部署/测试/脚本路径计算（`hash_scope=code-paths`），使文档修订不再改变哈希，性能与混沌证据可绑定同一代码工作区快照；本次基于干净 `main@2f324b0` 执行，`worktree_dirty=0`。

## 3. 复现与原始输出摘录

```text
$ M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m3" bash scripts/release/perf-m3-baseline.sh
==> M3 合成负载基线 SHA=2f324b0cc294c7e08d63d3c11354d2426f833a37 worktree_dirty=0 worktree_hash=e3b0c44298fc1c14 devices=10000 (syslog=5000, http=5000) steady_ms=600000 burst_ms=60000 burst_multiplier=3 soak_cycles=1
PASS 真实规则发布 R-DEMO-001 status=DISTRIBUTING desiredVersion=1
PASS Kafka 消费组就绪（含冷启动 __consumer_offsets 初始化）
PASS 生成 M3 HTTP Pull 负载 6500 条，总计划 13000 条，稳态 16.667 EPS，突发 50.0 EPS
PASS 发送 M3 Syslog 负载 6500 条，端口 11544
PASS 负载与处置完成: events=13000 results=13000 effective=10000 audit=40000 outbox_pending=0 elapsed_ms=665098
# M3-09 合成负载性能基线摘要（10000 终端/稳态+3倍突发）
- 基线 SHA：2f324b0cc294c7e08d63d3c11354d2426f833a37；环境边界：dev-compose 单机本地合成负载（10k 终端口径；24h 稳态与目标环境上限在 M3-10 收尾专项）；代码工作区快照 worktree_dirty=0 worktree_hash=e3b0c44298fc1c14（不含 docs/README）
- 结论：PASS
PASS M3 合成负载性能基线完成（基线 2f324b0cc294c7e08d63d3c11354d2426f833a37，devices=10000，事件=13000）
```

`approver.log` 为空（无审批失败重试），`perf-summary.json` 中 `failures=[]`、`passed=true`。

## 4. 容量观察与明确边界

- 本基线验证 10,000 合成终端、稳态 16.667 EPS 与 3 倍突发 50 EPS 的本地单机 Compose 短时行为；突发检测 P95 为 736.554 ms、处置 P95 为 404.815 ms，相对 NFR-PERF-01/02 门槛留有充足余量；目标环境仍须结合真实硬件/网络与 24 小时稳态复验并保留余量。
- 资源峰值主要来自 Kafka（约 1.97 核/591.4 MiB）、PostgreSQL（约 1.08 核/255.2 MiB）与控制面（约 1.07 核/369.6 MiB）；8 vCPU 单机下短时峰值未打满，但不外推为多区域/目标环境容量或 24 小时持续负载结论。
- 开发态使用模拟厂商适配器、单机 Compose 与合成终端；24 小时稳定性、真实主备数据库自动切换、K8s 网络隔离、真实对象存储/WORM、现网准入与 50,000 EPS（NFR-PERF-03，属 R3/M4）不在本基线结论内，统一由 M6 生产级验收承接，不静默降低门槛；改进项跟踪见 Issue #269（Syslog 队列目标硬件复验）、#270（主备切换连接池/超时复验）、#271（M6 生产级验收 owner/输入/窗口冻结）；目标环境执行步骤见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)。
