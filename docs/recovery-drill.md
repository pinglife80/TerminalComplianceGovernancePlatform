# 迁移、重启、DLQ、审计与备份恢复演练报告（#152 / M2-05）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-RECOVERY-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 被验证基线 | #152 迁移/重启/DLQ/审计演练：`1787fb2691169465b870bbc0251f6bc267f24f6d`；M2-05 本地单节点 K3s 备份-恢复演练：`454b479e97a4627e8601df194c6de761319dcac5`（见 §4） |
| 执行日期 | 2026-12-22（#152，Asia/Shanghai）；2026-12-23（M2-05） |
| 执行环境 | #152：Linux 6.8.0 x86_64，8 vCPU，30 GiB RAM，Docker 29.4.1，Go 1.22.2，Python 3；M2-05：同一宿主机本地单节点 k3d/K3s `tcgp-staging`（K3s v1.35.5+k3s1，命名空间 `tcgp-staging`，单副本 PostgreSQL 16/Kafka 3.7） |
| 运行栈 | #152：独立 Compose 项目 `tcgp-recovery-drill`（控制面 28180 `tcgp_control` 持久库、数据面 28181、Syslog UDP 11524、PostgreSQL 25442，模拟适配器 + 本地 fake KMS）；M2-05：本地 k3d staging 真实 Helm 部署与 PostgreSQL `tcgp_control`/`tcgp_data` |
| 可重复命令 | #152：`bash scripts/release/recovery-drill.sh`；M2-05：`backup-k3s-single.sh` / `restore-k3s-single.sh` 操作序列见 §4 与 [runbook.md](runbook.md) §5.4 |
| 原始产物 | #152：`.artifacts/recovery/` 与 `.artifacts/final-1787fb2/recovery-drill.log`（run `drill-20261222114818-4140122.log`）；M2-05：`.artifacts/m2-05-k3s/`、`.artifacts/m2-05-k3s-drill.log` |
| 结论 | #152 本地 Compose 真实主链恢复项与 M2-05 本地 K3s 备份-恢复演练全部 PASS；本地单节点 K3s staging 部署复验另见 [staging-k3s.md](staging-k3s.md)，不由本报告替代 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 逐项记录

| 验证项 | 前置状态 | 故障注入 / 变更 | 恢复动作 | 最终状态与证据 |
|---|---|---|---|---|
| 迁移正向、重复执行与不可逆声明 | 新建空 PostgreSQL 数据卷；`tcgp_control` / 区域库为空 | 无故障；分别执行空库迁移与重复迁移 | `scripts/release/test-migrations.sh` 对两角色各迁移两次；控制面重启触发 Flyway validate；区域 `compose run --rm migrate` 重跑 | 控制面成功迁移 2 条、区域 8 条且重复执行数量不变；角色表隔离通过；仓库无 undo/down/rollback 迁移脚本，回滚仅通过发布状态回滚与新版本前向迁移。原始日志：`migrations-<run>.log`、`drill-<run>.log` §1 |
| 真实 Syslog + HTTP Pull 主链 | 全新数据卷；真实控制面已发布 `R-DEMO-001` 到 `tcgp_control` 持久库 | 双次 Syslog 重复投递；HTTP Pull 周期重复拉取；设备拒绝注入；回读不一致注入；超时注入后 `SIGKILL` | 自动重试与回读；`ROLLED_BACK` 补偿；`RecoverPendingInScope` 在新进程重新领取 `RETRYING` 命令 | 3 个唯一事件、重复 Syslog 1 结果、Outbox/Kafka 3 条已发布、EFFECTIVE 2 条；设备拒绝 `FAILED` 且告警 1；回读不一致 `ROLLED_BACK` 且告警 1；超时重启后 `FAILED`、attempts=2；终态审计均落区域审计链。原始日志：`mainline-<run>.log` |
| 控制面真实重启持久化 | 控制面使用独立 `tcgp_control` PostgreSQL，无 demo Profile；已有规则发布与审计记录 | `docker compose restart control-plane` | 等待健康检查恢复，重新查询 API 与数据库 | 重启前后 `rule_release` 仍为 `R-DEMO-001|1|5462b9775f18192aa48931bf03e4bb04171c27842f30df9b99434cbc4c2c7785`，审计链 `control=1 region=6` 且 `valid=true`。证据：`drill-<run>.log` §2.1、`rule-releases-<run>.json` |
| 命令状态机恢复、断网/重试耗尽/Saga 补偿/多副本租约 | 真实区域 PostgreSQL，应用角色 `tcgp_app`（非 owner、非超级用户、非 BYPASSRLS） | 跨 OS 进程残留 `RUNNING` 记录；`RETRYING` 与 `COMPENSATING` 租约恢复；设备超时耗尽；回读不一致触发补偿；两个编排器并发恢复 | 新进程 `RecoverPending` / 租约过期接管 / 补偿回滚 / 失败终态告警 | `go test ./internal/enforcement -run TestPostgres` 全部 PASS：并发双编排仅 1 次 Apply；`RUNNING/RETRYING/COMPENSATING` 均恢复且补偿清空设备状态；真实子进程恢复 attempts=2；重试耗尽落 `action_dead_letter` 与告警；终态审计链幂等连续。主链库快照：`FAILED/RETRYING->FAILED/ROLLED_BACK/EFFECTIVE` 与告警行见 `action-states-<run>.txt` 及 `drill-<run>.log` §5 |
| 采集 DLQ 跨重启保留与受控重放 | 数据面真实 Syslog UDP 入口；区域 PostgreSQL 持久死信表 | 发送非法 RFC5424 报文触发 `syslog: missing PRI`；随后重启数据面 | 重启后查询持久死信；对真实 PostgreSQL 执行受控查询与幂等重放测试 | 死信 `evt-f0df999f4d8be007216e264a0ebc4e06|syslog-e2e|PENDING|50` 在重启前后一致；`TestPostgresDeadLetterQueryAndIdempotentReplay`（重复重放幂等、跨租户隔离、非法过滤）与 `TestPostgresDeadLetterReplayFailureCanRetry`（失败可重试、attempts 累计）PASS。原始日志：`drill-<run>.log` §5、`go-ingest-dlq-<run>.log` |
| 审计待补写跨重启且无后续业务写入自动补写 | 控制面审计链长度 1，锚点一致；向 `audit_pending_event` 插入 `next_attempt_at = now()+8s` 的 PENDING 事件 | 插入待补写事件后立即真实重启控制面，期间不产生任何业务审计写入 | 启动后由 `AuditRetryTask` 独立调度领取并落链 | 事件 `1288087b-e96d-42bb-85ae-5436065d5549` 自动成为 `seq_no=2`，待写队列剩余 0，双链校验 `valid=true control=2 region=6`。证据：`drill-<run>.log` §3 |
| 审计内容篡改、删尾、整链删除与告警 | 控制面持久审计链长度 2 + 独立 `audit_chain_anchor`；区域审计链长度 6 | ① 修改控制面链尾 `action`；② 删除控制面链尾记录；③ 删除控制面整链记录；④ 修改区域审计链尾 `action` | 每项故障后调用 `GET /api/v1/audit:verify`，随后从备份恢复并再次校验 | ① `hash 不匹配: seq=2`；② `链长度与独立锚点不符: 期望 2, 实际 1` 与 `链尾与独立锚点不符...`；③ `整链删除或记录不可见: 锚定长度 2, 实际 0`；④ 区域链 `valid=false`、`hash 不匹配: seq=6`。控制面日志 `AUDIT_CHAIN_TAMPERED` 告警计数 3；恢复后双链 `valid=true`。证据：`drill-<run>.log` §4、`control-plane-<run>.log` |
| 结束状态与 Outbox | 主链与故障演练结束 | 无 | 查询未发布 Outbox 并做最终双链校验 | `outbox.published_at IS NULL` 计数为 0；最终 `valid=true control=2 region=6`。证据：`outbox-pending-<run>.txt`、`drill-<run>.log` 末尾 |

## 2. 原始输出摘录（基线 `1787fb2`）

```text
==> 恢复演练基线 SHA=1787fb2691169465b870bbc0251f6bc267f24f6d 项目=tcgp-recovery-drill 端口(control=28180, data=28181, syslog=11524, postgres=25442)
PASS control-plane/data-plane 空库迁移各执行两次，角色表隔离且迁移数保持 2/8
PASS 真实栈空库迁移：控制面=2 区域=8
PASS 重复迁移无新增版本：控制面=2 区域=8
PASS 不可逆声明：仅前向 V*.sql，无 undo/down/rollback 脚本（回滚通过发布状态回滚与新版本迁移实现，不做破坏性降级）
PASS 真实规则发布 R-DEMO-001 status=DISTRIBUTING desiredVersion=1
PASS 重复 Syslog 只生成一个结果: 1
PASS 三个唯一结果已投递 Outbox/Kafka: 3
PASS 设备拒绝进入 FAILED: 1
PASS 回读不一致进入 ROLLED_BACK: 1
PASS 超时命令进入可恢复 RETRYING: 1
PASS 重启 RecoverPendingInScope 完成重试: 1
PASS 主链结束后双链校验: valid=true control=1 region=6
PASS 控制面重启后规则发布与审计记录保留: release=R-DEMO-001|1|5462b9775f18192aa48931bf03e4bb04171c27842f30df9b99434cbc4c2c7785 releases=1
PASS 审计待补写跨重启自动落链: event_id=1288087b-e96d-42bb-85ae-5436065d5549 seq_no=2 pending_after=0
PASS 控制面审计内容篡改: valid=false problems=['hash 不匹配: seq=2']
PASS 控制面审计尾部删除: valid=false problems=['链长度与独立锚点不符: 期望 2, 实际 1', '链尾与独立锚点不符，可能发生尾部删除或篡改']
PASS 控制面审计整链删除: valid=false problems=['整链删除或记录不可见: 锚定长度 2, 实际 0']
PASS 审计篡改告警日志计数=3
PASS 数据面审计内容篡改: valid=false problems=['hash 不匹配: seq=6']
PASS 采集死信跨数据面重启保留: evt-f0df999f4d8be007216e264a0ebc4e06|syslog-e2e|PENDING|50
PASS 死信受控查询/重复重放幂等（离真 PG + 应用角色）
PASS 命令 PENDING/RUNNING/RETRYING/COMPENSATING 跨进程与真实重启恢复、重试耗尽 DLQ/告警、并发租约单副本生效
PASS 演练结束最终双链校验: valid=true control=2 region=6
PASS 恢复演练全部通过（基线 1787fb2691169465b870bbc0251f6bc267f24f6d）
```

```text
# go test ./internal/enforcement -run TestPostgres（真实 PostgreSQL / tcgp_app）
--- PASS: TestPostgresCommandStoreConcurrentRecoverPending
--- PASS: TestPostgresRetryExhaustionPersistsDeadLetterAndAlert
--- PASS: TestPostgresRecoverPendingAcrossProcessStates (RUNNING / RETRYING / COMPENSATING)
--- PASS: TestPostgresRecoverPendingAfterRealProcessRestart
--- PASS: TestPostgresAuditWriterAppendsIdempotentCommandAuditChain

# go test ./internal/ingest -run TestPostgresDeadLetter
--- PASS: TestPostgresDeadLetterQueryAndIdempotentReplay
--- PASS: TestPostgresDeadLetterReplayFailureCanRetry

# go test ./internal/query -run TestPostgresOperationalQueriesAndAuditVerification
--- PASS: TestPostgresOperationalQueriesAndAuditVerification
```

主链终态快照（`action-states-<run>.txt`，最终基线 `1787fb2`）：

```text
cmd-9d2fc31f3df37384c8d326ef5750bda5|FAILED|1|device: command rejected: simulated command rejection
cmd-a16c214740b613604316c3e0ab5a5349|EFFECTIVE|1|
cmd-a3def61ae6bb7ecf023505cfbda6cc2b|FAILED|2|device: connection timeout: simulated timeout
cmd-acd7a8f30226980c1086a72e23d7fffa|ROLLED_BACK|1|readback mismatch
```

## 3. 边界与未覆盖项

- 演练仅在单区域本地 Compose 栈执行，使用模拟设备适配器、本地 fake KMS 与本地 Kafka/PostgreSQL；**不代表**本地单节点 K3s staging（另见 [staging-k3s.md](staging-k3s.md)）、真实华为 VRP 设备、外部 KMS/Vault、真实 OIDC、多区域或跨区域 72 小时自治已验收。
- 审计尾部删除与整链删除依赖控制面独立链锚点 `audit_chain_anchor`；区域数据面链当前校验内容哈希、前序哈希与序号连续性并聚合到控制面 `verify`，未宣称具备独立 WORM/归档能力（属 M2/R3 目标）。
- DLQ HTTP 查询/重放端点尚未暴露；本报告的重放证据来自真实 PostgreSQL + 应用角色的服务层集成测试，跨重启持久样本证据来自真实 Syslog UDP 入口与数据面重启。
- 每次执行会清理演练容器与卷；通过结论均绑定具体基线 SHA 与 `.artifacts/recovery/` 原始日志。本报告已在最终代码基线 `1787fb2` 重跑通过；历史基线 `86a53e6` 日志保留追溯，不再作为最终 SHA 证据。

## 4. M2-05 本地单节点 K3s 备份-恢复演练（基线 `454b479`）

| 项 | 内容 |
|---|---|
| 演练基线 | `454b479e97a4627e8601df194c6de761319dcac5`（含 #232 已审批动作中断恢复修复；运行镜像 digest 见 §4.1） |
| 执行环境 | 本地单节点 k3d/K3s `tcgp-staging`，1 server + 0 agent；PostgreSQL 16 单副本 StatefulSet `postgres-0`（数据库 `tcgp_control` 2 迁移 / `tcgp_data` 11 迁移），本地产物目录 `.artifacts/m2-05-k3s/` |
| 数据边界 | 仅合成事件与本地测试 Secret；备份产物不包含 Secret/TLS 私钥（`manifest.txt` 声明 `secrets_included=false`）；备份/恢复使用独立 Secret `tcgp-db-backup` 的管理账号（超级用户/`BYPASSRLS`），仅挂载到临时 Pod |
| 结果 | PASS；备份 68.698 s、恢复 69.144 s（含临时 Pod 创建/清理，**不代表**目标环境 RTO）；恢复后核心表计数与备份时点一致、备份后事件回退、审计前缀指纹一致、双链有效，并可继续完成新事件检测→审批→处置→审计 |

### 4.1 演练序列与原始证据

演练原始输出：`.artifacts/m2-05-k3s-drill.log`（run `20261223T060657Z-1799265`）、`.artifacts/m2-05-k3s/`（`pre-backup-snapshot.txt`、`post-backup-mutation-snapshot.txt`、`post-restore-snapshot.txt`、`post-restore-continue-snapshot.txt`、`backup.log`、`restore.log`、`backup-checksum.log`、`backup-manifest.txt`、`tampered-restore.log`、`restore-audit-prefix.txt`、`*-audit-verify.json`、`*-rule-releases.json`、`*-approve.json` 等）。

| 步骤 | 操作与观察 | 结果 |
|---|---|---|
| 1. 备份前基线 | 控制面/数据面健康；双链 `valid=true`（控制面 54 / 区域 71）；规则 `R-STAGING-001` 存在；`tcgp_control` 迁移 2、`tcgp_data` 迁移 11；区域事件/结果/动作/审批/Outbox 待发布 = 26/26/29/19/0 | PASS |
| 2. 备份 | `BACKUP_PG_IMAGE=postgres@sha256:a21b...`、`NAMESPACE=tcgp-staging`、`BACKUP_DIR=.artifacts/m2-05-k3s/backups` 执行 `backup-k3s-single.sh`；产物 `20261223T060718Z-1801970` 含 `tcgp_control.dump`（约 56 KB）、`tcgp_data.dump`（约 151 KB）、`checksums.sha256`、`manifest.txt`；校验通过；耗时 68.698 s | PASS |
| 3. 备份后变更 | 通过真实 HTTP Pull fixture 注入合成事件 `m2-05-mut-20261223T060657Z-1799265` → 检测结果 → 待审批动作 → 控制面审批（`CHG-M2-05-*`）→ `EFFECTIVE`；控制面审计 54→55，区域事件/结果/动作/审批/审计 = 27/27/30/20/88（seq 74） | PASS |
| 4. 篡改拒绝 | 复制备份目录并篡改 `tcgp_data.dump`，`restore-k3s-single.sh` 校验失败退出 rc=1，未接触集群 | PASS |
| 5. 恢复 | 先清空 staging HTTP Pull 源记录避免恢复后重放；`CONFIRM_RESTORE=1 RESTORE_START_APPS=1 ... restore-k3s-single.sh <backup_dir>`；脚本缩容控制面/数据面/前端至 0、恢复两库并恢复副本至 1；耗时 69.144 s | PASS |
| 6. 恢复一致性 | 控制面规则发布/审计 54/seq 54/迁移 2 一致；区域事件/结果/动作/审批/Outbox = 26/26/29/19/0、迁移 11 与备份时点一致；备份后事件计数 0；原区域审计前缀（`seq<=71`）指纹 `cc616083e38f25c6123ea89370825a38` 一致；双链 `valid=true`（控制面 54 / 区域 71）；规则发布保留 | PASS |
| 7. 恢复后继续处置与审计 | 注入新合成事件 `m2-05-post-20261223T060657Z-1799265` → 结果 → 待审批动作 → 审批通过 → `EFFECTIVE` → 终态命令审计 1 条；Outbox 未发布 0；双链 `valid=true`（控制面 55 / 区域 74） | PASS |

补充观察与处理：

- 恢复后后台告警生命周期 worker 若发现恢复时点已有告警超过升级阈值，会正常追加 `alert.escalated` 审计（演练前一次对比中出现 seq 69–71 三条）；因此一致性断言对备份时点之前的审计使用前缀指纹校验，同时允许恢复后合法的新审计追加。
- 恢复后若外部 HTTP Pull 源仍保留备份后注入记录，数据面重启会再次拉取并重建事件；真实边界要求在恢复流程中冻结/清空或按变更单对账外部源，§4.1 第 5 步已执行清空。
- 本次演练暴露并修复两项 K3s 备份/恢复脚本缺陷（不改变边界）：① `FORCE ROW LEVEL SECURITY` 表无法由非 `BYPASSRLS` 的迁移角色 `pg_dump`/`pg_restore`，改为独立管理账号 Secret `tcgp-db-backup`（`BACKUP_PGUSER`/`BACKUP_PGPASSWORD`）且仅临时 Pod 挂载；② `pg_restore` 缺少 `--dbname` 参数；已在 [backup-k3s-single.sh](../scripts/release/backup-k3s-single.sh)、[restore-k3s-single.sh](../scripts/release/restore-k3s-single.sh)、[preflight-k3s-single.sh](../scripts/release/preflight-k3s-single.sh) 与 [test_k3s_single.py](../scripts/release/test_k3s_single.py) 补齐。

### 4.2 形态 D 与 A/B/C 覆盖说明

- 形态 D：`backup-compose.sh`/`restore-compose.sh` 使用 Compose 内 PostgreSQL 管理账号执行逻辑备份/`pg_restore --clean --if-exists`，已由 `python3 scripts/release/test_compose_prod.py`（5 tests）覆盖备份目录/checksum/确认开关/拒绝篡改与失败路径；本地完整 D 栈目标主机演练归 M6。
- A/B/C：目标环境按 [runbook.md](runbook.md) §5.2 的 PostgreSQL `pg_dump`/`pg_restore`（或托管 PITR/快照）、Kafka 位点记录、故障切换与恢复后验证清单执行，目标环境执行与 RPO/RTO 证据归 M6。
- 关键区域/中心单点风险清单与补偿措施见 [runbook.md](runbook.md) §5.5；本演练不等同多节点高可用或目标主机灾备验收。
