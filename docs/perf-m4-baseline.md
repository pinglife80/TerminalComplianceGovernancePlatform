# M4-01 开发态可配置合成负载与瓶颈验证（10 万终端/50,000 EPS 容量模型配套）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-PERF-M4-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 对应规范 | NFR-PERF-01/02/03/04/05；系统设计 §10.1–§10.3、§14.1；STD-QA-001 |
| 容量模型 | [capacity-model-m4.md](capacity-model-m4.md)（100,000 终端/区域、50,000 EPS 目标、分区/存储/连接池/资源余量/瓶颈/灵敏度） |
| 代码基线 | `d5fef1bbcb3c52d1fed25e8e6b7d3120844cd303`（两次运行均在 clean worktree：`worktree_dirty=0`、`worktree_hash=e3b0c44298fc1c14`，`hash_scope=code-paths`） |
| 执行日期 | 2026-12-25（Asia/Shanghai） |
| 执行环境 | Linux 6.8.0-51-generic x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；独立 Compose 项目 `tcgp-m3-perf-baseline`；控制面 28380、数据面 28381、Syslog UDP 11544、PostgreSQL 16、Kafka 3.7、HTTP Pull fixture 均在本机单机 |
| 负载脚本 | `tests/e2e/m3_load.py`（新增 `--rate-eps`，兼容 `--devices`/`--syslog-devices`/`--steady-ms`/`--burst-ms`/`--burst-multiplier`/`--soak-cycles`）、`scripts/release/perf-m3-baseline.sh`（`M3_DEVICES`/`M3_RATE_EPS`/`M3_STEADY_MS`/`M3_BURST_MS`/`M3_BURST_MULTIPLIER`/`M3_SOAK_CYCLES`） |
| 原始产物 | `.artifacts/perf-m4-baseline/`（基线 run `20261225201256-3735767`）、`.artifacts/perf-m4-probe/`（速率探测 run `20261225201509-3758338`），均未纳入 Git；含逐事件明细 `perf-events.csv`、`m3-schedule.csv`、`timeseries.csv`、`resources.csv`、`perf-summary.json`、`perf-report.md`、`git-info.txt`、`environment.txt` |
| 结论边界 | 本文仅为本地开发态短时合成负载结果与瓶颈定位输入，不代表 100,000 终端/50,000 EPS 已在目标环境验证，不用于硬件采购承诺；目标环境容量与 50,000 EPS 验收归 M6-05 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 开发态验证结果

### 1.1 通过基线（可配置低速率短时，验证脚本与主链正确性）

命令：

```bash
M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m4-baseline" \
M3_DEVICES=1000 M3_RATE_EPS=20 M3_STEADY_MS=60000 M3_BURST_MS=10000 M3_BURST_MULTIPLIER=2 \
M3_TIMEOUT_SECONDS=600 bash scripts/release/perf-m3-baseline.sh
```

| 指标 | 实测值 | 口径/门槛 | 结果 |
|---|---|---|---|
| 事件 / 结果 / 处置命令 / EFFECTIVE / 审计 | 1600 / 1600 / 1000 / 1000 / 4000 | Syslog 与 HTTP Pull 各 800 条；稳态 20 EPS×60s=1200 条、突发 40 EPS×10s=400 条，共 1600 条；1000 台终端各产生 1 条唯一动作 | PASS |
| 检测时延（事件时间→结果） | P50 65.289ms，P95 354.063ms，P99 438.705ms，Max 513.769ms | NFR-PERF-01：P95 ≤ 10s，P99 ≤ 30s | PASS |
| 检测管道时延（入库→结果） | P50 9.317ms，P95 15.416ms，P99 20.21ms | 观察项 | — |
| 处置回读时延（决策→生效，含合成审批） | P50 478.498ms，P95 2027.551ms，P99 2158.65ms，Max 2265.882ms | NFR-PERF-02：P95 ≤ 5s | PASS |
| Outbox 投递与积压 | P50 105.059ms，P95 183.659ms；峰值积压 11 / 峰值年龄 199.142ms / 突发后排空 909ms / 最终未发布 0 | 最终积压 0；积压 ≤10 分钟内消化 | PASS |
| 错误率 / 成功率 / 死信 / 告警 | 端到端失败率 0、采集/检测/处置错误率 0；处置成功率 1.0000；死信 0；动作告警 0 | 失败率 ≤0.1%，成功率 ≥99.9% | PASS |
| API 读接口 P95 | `/api/v1/compliance-results` 7.42ms（Max 25.278ms）；`/api/v1/actions` 13.009ms（Max 13.427ms），各 20 次采样 | NFR-PERF-04：P95 ≤ 300ms | PASS |
| 资源峰值 | PostgreSQL CPU 154.98%、Kafka 211.79%、控制面 62.21%、数据面 31.24%、pull-fixture 4.88%、Redis 3.39% | 8 vCPU / 30 GiB 单机 | — |
| 汇总 | `perf-summary.json`：`passed=true`、`failures=[]`；端到端耗时 71,978ms | — | PASS |

### 1.2 速率探测（暴露本地单机瓶颈，未达标项已定位并移交 M6-05）

命令：

```bash
M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m4-probe" \
M3_DEVICES=2000 M3_RATE_EPS=100 M3_STEADY_MS=30000 M3_BURST_MS=10000 M3_BURST_MULTIPLIER=3 \
M3_TIMEOUT_SECONDS=600 bash scripts/release/perf-m3-baseline.sh
```

| 指标 | 实测值 | 门槛 | 结果 |
|---|---|---|---|
| 事件 / 结果 / 处置命令 / EFFECTIVE / 审计 | 6000 / 6000 / 2000 / 2000 / 8000 | 双入口各 3000；稳态 100 EPS×30s=3000、突发 300 EPS×10s=3000；2000 台终端唯一动作全部生效，错误率 0、死信 0 | 正确性 PASS |
| 检测时延（事件时间→结果） | P50 10,619ms，P95 32,682ms，P99 35,522ms，Max 36,174ms | NFR-PERF-01：P95 ≤10s，P99 ≤30s | **FAIL（延迟）** |
| 检测管道时延（入库→结果） | P50 12.268ms，P95 25.011ms，P99 38.663ms | 观察项 | —（规则评估本身未饱和） |
| 处置回读时延（决策→生效，含合成审批） | P50 59,870ms，P95 64,002ms，P99 64,618ms | NFR-PERF-02：P95 ≤5s | **FAIL（审批/落库队列）** |
| Outbox 投递与积压 | P95 18,557ms；峰值积压 1229 / 峰值年龄 18,630ms / 突发后排空 54,395ms / 最终未发布 0 | 最终积压 0；≤10 分钟消化 | 积压排空 PASS |
| API 读接口 P95 | `/api/v1/compliance-results` 7.788ms；`/api/v1/actions` 11.06ms | NFR-PERF-04：≤300ms | PASS |
| 资源峰值 | PostgreSQL CPU **354.74%**、Kafka **203.26%**、控制面 74.81%、数据面 44.77% | 8 vCPU / 30 GiB 单机 | 单机饱和 |
| 汇总 | `perf-summary.json`：`passed=false`，`failures` 共 7 项（检测 P95/P99、处置 P95 与阶段门槛） | `ENFORCE=1` | **FAIL（未达标项如下定位）** |

## 2. 瓶颈定位与整改/移交

- **本地单机瓶颈**：速率探测下事件与结果计数完整、错误率 0、API 读 P95 正常、规则评估管道 P95 约 25ms，但 PostgreSQL CPU 峰值 354.74%、Kafka 203.26%，队列积压导致事件时间→结果 P95 升至 32.7s、合成审批队列使决策→生效 P95 升至 64.0s。瓶颈位于本地单机 PostgreSQL 写入/审批落库与 Kafka 消费写入路径，而非规则引擎内联计算；与 [capacity-model-m4.md](capacity-model-m4.md) §6 中 PG 热存储/连接池与 3× 峰值检测扩容瓶颈一致。
- **不将本地短时结果外推**：本地 8 vCPU 单机在约 100 EPS 稳态/300 EPS 突发已出现数据库与消息中间件饱和，不能据此推断 100,000 终端/50,000 EPS 目标环境能力；目标环境需按容量模型进行水平扩展、连接池/批处理/索引与 PostgreSQL 写入路径校准，并以 M6-05 压测验收 NFR-PERF-01~05。
- **移交 M6-05 输入**：可配置合成负载脚本与速率/阶段参数、P50/P95/P99/错误率/积压排空指标口径、本次基线与探测原始产物、容量模型参数与瓶颈清单（Kafka 存储、PG 热存储与连接池、3× 峰值标准化/检测副本扩容）；未达标项由 M6-05 在目标环境压测中继续定位与回归，不在 M4 宣称达标。
- **默认口径回归**：默认 `M3_DEVICES=10000`、`M3_STEADY_MS=600000`、`M3_BURST_MULTIPLIER=3` 的 M3-09 10,000 终端基线口径保持不变，历史证据见 [perf-m3-baseline.md](perf-m3-baseline.md)；本次未降低任何 NFR 门槛，探测失败项保留原始输出。

## 3. 可配置参数与复现

```bash
# 通过独立参数控制终端规模、速率与阶段（默认保持 M3-09 10,000 终端/600s/3× 突发口径）
M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m4-baseline" \
M3_DEVICES=1000 M3_RATE_EPS=20 M3_STEADY_MS=60000 M3_BURST_MS=10000 M3_BURST_MULTIPLIER=2 \
M3_TIMEOUT_SECONDS=600 bash scripts/release/perf-m3-baseline.sh

# 速率探测（本地 8 vCPU 单机预期暴露 PG/Kafka 瓶颈；输出 FAIL 门槛明细）
M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m4-probe" \
M3_DEVICES=2000 M3_RATE_EPS=100 M3_STEADY_MS=30000 M3_BURST_MS=10000 M3_BURST_MULTIPLIER=3 \
M3_TIMEOUT_SECONDS=600 bash scripts/release/perf-m3-baseline.sh

# 容量模型、脚本自测与文档校验
python3 scripts/release/capacity_model.py --format markdown
python3 -m unittest scripts/release/test_capacity_model.py
python3 scripts/check_docs.py
make verify-strict
```

`M3_RATE_EPS` 指定时稳态事件数必须覆盖全部终端（`rate_eps × steady_ms / 1000 ≥ devices`），事件按总速率均匀铺满全部终端；`M3_RATE_EPS=0`（默认）时保持每终端 1 条稳态事件的原口径。负值或无法覆盖终端的速率会 fail-closed 退出。

## 4. 边界

- 以上结果均绑定代码基线 `d5fef1bb...` 与本地 8 vCPU/30 GiB 单机 Compose，使用合成终端、RFC 2544 保留地址与本地模拟设备，不含真实厂商设备/现网流量；不代表目标硬件/网络/中间件或 24 小时长稳结论。
- 目标环境容量模型参数（每 vCPU 吞吐、分区消费能力、连接池、存储保留窗口）需由 M6-05 以真实压测校准；目标环境 100,000 终端/50,000 EPS 与 NFR-PERF-01~05 验收归 M6-05，未达标项不得在 M4 或 M6 中静默降级门槛。
