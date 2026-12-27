# 本地/测试环境 2,000 终端真实主链性能基线与容量模型草稿（M2-07）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-PERF-M2-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 被验证基线 | `1b78954c05fad310b7d85053146dd32087b41616`（M2 阶段，含 V9 审批闭环、V10 告警生命周期、V11 HMAC 盐轮换过渡列与 break-glass） |
| 执行日期 | 2026-12-23（Asia/Shanghai） |
| 执行环境 | Linux 6.8.0 x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；独立 Compose 项目 `tcgp-perf-baseline`（控制面 28280 demo Profile、数据面 28281、Syslog UDP 11534、PostgreSQL 16、Kafka 3.7.0、HTTP Pull fixture 9000，均在本机单机） |
| 运行参数 | `PERF_DEVICES=2000`；Syslog 1,000 终端 + HTTP Pull 1,000 终端；每个合成终端在 90,000 ms 窗口内产生 1 条未授权 USB 事件（约 22.2 事件/秒）；`PERF_ENFORCE=1`；`ENFORCEMENT_SINGLE_OPERATOR_MODE=true` + `CHG-PERF-<runId>` 单人替代声明；HIGH/BLOCK 动作经控制面审批接口自动审批（模拟人工审批时延），`ENFORCEMENT_APPROVAL_TTL=5m` |
| 可重复命令 | `PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m2-1b78954" bash scripts/release/perf-baseline.sh`（不设 `PERF_ARTIFACT_DIR` 时默认写入 `.artifacts/perf/`；设备数/端口/窗口通过 `PERF_*` 覆盖） |
| 原始产物 | `.artifacts/perf-m2-1b78954/`：`perf-events.csv`（2,000 行逐事件明细）、`timeseries.csv`、`resources.csv`、`http-inventory.csv`、`syslog-send-times.csv`、`data-plane-metrics.json`、`ingest-stats.json`、`detection-stats.json`、`enforcement-stats.json`、`db-summary.json`、`perf-summary.json`、`perf-report.md`、`compose-<run>.log`、`approver.log`；命令日志副本 `.artifacts/perf-m2-1b78954.log` |
| 结论 | 当前代码基线上本地真实主链 2,000 终端基线 PASS；本地单节点 K3s staging 的部署/主链/授权/Web/恢复验证另见 [staging-k3s.md](staging-k3s.md)，本性能报告不代表 NFR-PERF-03 50,000 EPS 目标、M3 1 万终端或 M6 目标环境容量结论 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 实测结果（基线 `1b78954`）

| 指标 | 实测值 | 口径与门槛 | 结果 |
|---|---|---|---|
| 事件 / 结果 / 处置命令 / EFFECTIVE / 终态命令审计 | 2000 / 2000 / 2000 / 2000 / 2000 | 双入口各 1,000，逐事件关联；审批记录 2,000，审批审计 4,000，审计记录总数 6,000 | PASS |
| 检测时延（事件时间→结果） | P50 33.411 ms，P95 226.614 ms，P99 246.53 ms，Max 323.53 ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s | PASS |
| 检测管道时延（入库→结果） | P50 7.643 ms，P95 13.239 ms，P99 19.709 ms，Max 57.236 ms | 观察项 | — |
| 处置回读时延（决策→生效，含合成自动审批） | P50 383.291 ms，P95 1776.708 ms，P99 2169.58 ms，Max 2411.248 ms | NFR-PERF-02：P95 ≤ 5s；含审批落库、控制面审批接口、执行与回读 | PASS |
| Outbox 投递时延（created_at→published_at） | P50 95.728 ms，P95 150.6 ms，P99 162.728 ms，Max 202.679 ms | 观察项 | — |
| Outbox 积压 | 峰值未发布 5 条，峰值积压年龄 156.778 ms，最终未发布 0 条，末次积压后 759 ms 排空 | 无未解释积压 | PASS |
| 处置成功率 | 1.0000（2000 成功 / 0 失败 / 0 回滚） | ≥ 99% | PASS |
| 错误率 | 端到端失败率 0；采集错误率 0；检测错误率 0；处置失败/回滚率 0；死信 0；告警 0 | 端到端失败率 ≤ 1% | PASS |
| API 读接口 P95 | `/api/v1/compliance-results` 5.34 ms（Max 28.829 ms）；`/api/v1/actions` 9.836 ms（Max 10.531 ms），各 20 次采样 | NFR-PERF-04：P95 ≤ 300 ms | PASS |
| 资源峰值 | 控制面 CPU 72.18%、内存 426.5 MiB；数据面 CPU 36.63%、内存 16.56 MiB；Kafka CPU 197.16%、内存 390.7 MiB；PostgreSQL CPU 197.52%、内存 97.91 MiB；pull-fixture CPU 6.22%、内存 12.64 MiB | 8 vCPU / 30 GiB 单机 | — |

所有 2,000 条原始明细保存在 `.artifacts/perf-m2-1b78954/perf-events.csv`，含 `event_id`、`source_id`、`result_id`、`command_id`、`state`、`attempts`、`detection_event_ms`、`detection_pipeline_ms`、`outbox_publish_ms`、`enforcement_ms` 与各阶段时间戳；未包含 L3 明文或真实终端数据（合成 MAC 与文档保留 IP `192.0.2.0/24`）。

`db-summary.json` 关键字段：

```json
{"events":2000,"events_by_source":{"http-pull-e2e":1000,"syslog-e2e":1000},"results":2000,"results_by_verdict":{"FAIL":2000},"actions":2000,"actions_effective":2000,"actions_by_state":{"EFFECTIVE":2000},"audit_records":6000,"terminal_audits":2000,"approval_audits":4000,"action_approvals":2000,"outbox_total":2000,"outbox_published":2000,"outbox_unpublished":0,"ingest_dead_letters":0,"action_alerts":0}
```

## 2. 相对 M1 基线的口径变化与脚本修复

M2-04 按试点支持矩阵冻结“关闭未经审批的自动阻断”口径：`BLOCK`/`QUARANTINE`/`VLAN_MOVE`/`PORT_ISOLATE` 与 HIGH/CRITICAL 风险动作默认先进入 `CREATED + approval_state=PENDING`，审批通过后才可执行。因此 M2-07 回归脚本与统计口径同步调整：

- `scripts/release/perf-baseline.sh` 增加独立后台合成审批进程：以控制面只读列表接口轮询 `state=CREATED` 的待审批动作，并发调用 `POST /api/v1/actions/{actionId}:approve`（`approved=true`、固定 `note`、`changeTicket=CHG-PERF-<runId>`），模拟人工审批时延并将审批链路纳入端到端验证；审批 TTL 覆盖为 5m 避免调度抖动误逾期。
- `tests/e2e/docker-compose.perf.yml` 的 pull-fixture 挂载改为 `${PERF_ARTIFACT_DIR:-${ROOT_DIR}/.artifacts/perf}`，修复自定义产物目录时 HTTP Pull fixture 读不到记录导致的失败；`perf-baseline.sh` 显式导出 `PERF_ARTIFACT_DIR`。
- `db-summary.json` 与 `scripts/release/perf_analyze.py` 区分“终态命令审计（`command.completed`）”与“审批审计（`action.approval.requested/approved/rejected/expired`）”，避免审批审计增加后误判终态审计覆盖。
- 保留 M1 基线修复的真实瓶颈结论：Outbox relay 5ms 批量窗口；结果消费批量提交 offset；性能脚本预创建 `detected.results` 主题并等待消费组稳定后再释放负载。

M1 历史基线 `1787fb2`（审批闭环之前，自动处置 P95 211.888 ms）原始产物仍保留在 `.artifacts/perf/` 与 `.artifacts/final-1787fb2/perf-*`，仅作追溯，不再作为 M2 当前基线证据。

## 3. 复现与原始输出摘录

```text
$ PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m2-1b78954" bash scripts/release/perf-baseline.sh
PASS Kafka 消费组就绪（含冷启动 __consumer_offsets 初始化）
PASS 生成 HTTP Pull 负载 1000 条，窗口 90000 ms
PASS 发送 Syslog 负载 1000 条，窗口 90000 ms
PASS 负载与处置完成: events=2000 results=2000 effective=2000 audit=6000 outbox_pending=0 elapsed_ms=93895
PASS 真实主链性能基线通过（基线 1b78954c05fad310b7d85053146dd32087b41616）
```

`approver.log` 为空（无审批失败重试），`perf-summary.json` 中 `failures=[]`、`passed=true`。

## 4. 容量模型草稿（本地/测试环境口径）

以下为单机本地 Compose 实测推导的容量规划草稿，仅用于本地/测试回归与 M6 目标环境估算输入，**不是生产容量承诺**：

| 维度 | 实测/估算 | 规划含义与余量 |
|---|---|---|
| 吞吐 | 90 s 窗口 2,000 事件（约 22.2 事件/秒），事件→处置端到端在 93.9 s 内完成，成功 2,000/2,000 | 当前负载模型下单区域 2,000 终端可持续处理；峰值 CPU 已用到约 5 核（Kafka + PostgreSQL 各约 2 核，控制面审批约 0.7 核），8 vCPU 下无持续压满，但余量约 30%–40%，不适合在本地单机上外推更多终端或更短事件周期 |
| CPU | Kafka 197.16%、PostgreSQL 197.52%、控制面 72.18%、数据面 36.63%、fixture 6.22%（峰值总计约 5.1 核 / 8 vCPU） | 事件处理与审批落库主要消耗 Kafka/PostgreSQL；若审批量或事件速率线性增长，需按约 0.23 核/（事件/秒）预留并保留 ≥50% 峰值余量，M6 目标环境需压测校正 |
| 内存 | 各组件峰值合计约 0.95 GiB（控制面 426.5 MiB、Kafka 390.7 MiB、PostgreSQL 97.91 MiB、数据面 16.56 MiB、fixture 12.64 MiB），宿主机 30 GiB | 内存不是当前瓶颈；需为 JVM 堆、PostgreSQL 共享缓冲、Kafka 页缓存与审计增长预留；多副本时按副本数线性增加控制面/数据面内存 |
| 存储 | 每事件产生 1 条 `event_record`、1 条 `compliance_result`、1 条 `action`、1 条 `outbox`、1 条审批请求审计、1 条审批通过审计与 1 条 `command.completed` 审计（本基线 2,000 事件共 6,000 条审计、2,000 条审批记录） | 规划按每事件（含索引与 WAL 放大）约 10–20 KB 估算，2,000 终端若按每 90 s 一条事件约 6–12 GB/天；试点实际事件率通常远低于该合成负载。目标环境需以 `pg_total_relation_size`、审计保留 180 天与 Kafka retention 复核存储池与归档，归 M6 |
| 分区/消费 | `detected.results` 3 分区、单消费组，Outbox 峰值积压 5 条、末次积压 759 ms 排空 | 单区域 2,000 终端试点 3 分区满足当前负载；扩容数据面副本前需保持分区数 ≥ 消费实例数，并监控消费延迟/积压与 DLQ |
| 连接池 | 单数据面 + 单控制面本地运行，无连接耗尽与池等待错误（采集/检测/处置错误率均 0） | PostgreSQL 默认 `max_connections=100` 仅支撑当前单副本规模；目标环境按控制面/数据面副本数 × 连接池上限并预留运维与迁移连接复核，归 M6 |

## 5. SLO 回归基线说明

- **适用范围**：本地/测试环境 2,000 终端合成负载回归；目标环境的试点规模容量与 SLO 验收归 M6，完整 SLO/错误预算体系归 M4。
- **回归门槛（本地）**：
  - 检测：事件时间→结果 P95 ≤ 10 s、P99 ≤ 30 s（NFR-PERF-01）；
  - 处置：决策→生效（含审批链路）P95 ≤ 5 s（NFR-PERF-02）；
  - API 读接口：P95 ≤ 300 ms（NFR-PERF-04）；
  - 正确性与积压：处置成功率 ≥ 99%，端到端失败率 ≤ 1%，死信=0、告警=0，Outbox 最终未发布=0；
  - 双入口覆盖：Syslog 与 HTTP Pull 各 1,000 条均完成关联与处置。
- **当前观测与余量**：检测 P95 226.614 ms（较 10 s 门槛约 2.3%）、处置 P95 1776.708 ms（较 5 s 门槛约 35.5%）、API 读 P95 ≤ 9.836 ms（较 300 ms 门槛约 3.3%）；处置时延包含控制面审批接口与合成审批轮询时延，真实人工审批耗时不纳入系统 NFR 判定，但本地回归仍保留该端到端指标以覆盖审批链路性能。
- **复跑要求**：提交涉及采集/检测/处置/审批/数据库迁移的改动时，应以当前 `main` SHA 重跑 `scripts/release/perf-baseline.sh` 并将产物归档到 `.artifacts/perf-m2-<shortSha>/`；任何门槛失败或积压未排空需定位修复或记录本地回归豁免依据。
- **不能外推的边界**：本基线不是生产 SLO/错误预算，不含多区域/HA 故障切换、真实交换机/设备适配器、真实人工审批队列、企业 IdP/KMS/APM、长稳与 72 小时断网自治，也不覆盖 M3 的 1 万终端与 NFR-PERF-03 的 50,000 EPS。

## 6. 边界与未覆盖项

- 本基线在单区域本地 Docker Compose 执行，使用本地模拟设备适配器与本地 PostgreSQL/Kafka，同一物理机内的 8 vCPU/30 GiB；**不代表**生产网络、跨主机 Kafka/数据库、真实交换机或本地单节点 K3s staging 的性能结论（K3s staging 已完成部署与真实主链 smoke，见 [staging-k3s.md](staging-k3s.md)）。
- 负载为 2,000 个合成终端在 90 秒窗口内各 1 条事件（约 22.2 事件/秒），通过真实 Syslog UDP 与 HTTP Pull 入口进入同一检测/Outbox/Kafka/审批/处置/回读/审计主链；未覆盖 NFR-PERF-03 的 50,000 EPS 峰值容量目标、多区域与长稳测试。
- 未使用 demo `POST /api/v1/demo/journey` 或历史 12ms/25ms 数据；所有延迟均由真实主链数据库时间戳与进程指标计算。
- 结果绑定当前代码基线 `1b78954` 与 `.artifacts/perf-m2-1b78954/` 原始输出；历史基线 `1787fb2` 仅作追溯，不再作为当前 SHA 证据。
