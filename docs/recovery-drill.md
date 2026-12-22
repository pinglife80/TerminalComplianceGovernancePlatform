# 迁移、重启、DLQ 与审计恢复演练报告（#152）

| 项 | 内容 |
|---|---|
| 被验证基线 | `1787fb2691169465b870bbc0251f6bc267f24f6d`（最终代码基线；演练脚本与 Compose 覆盖层未变，已在最终基线重跑） |
| 执行日期 | 2026-12-22（Asia/Shanghai） |
| 执行环境 | Linux 6.8.0 x86_64，8 vCPU，30 GiB RAM，Docker 29.4.1，Go 1.22.2，Python 3 |
| 运行栈 | 独立 Compose 项目 `tcgp-recovery-drill`；控制面 28180（`tcgp_control` 持久库、无 demo Profile）、数据面 28181、Syslog UDP 11524、PostgreSQL 25442；模拟适配器 + 本地 fake KMS |
| 可重复命令 | `bash scripts/release/recovery-drill.sh` |
| 原始产物 | `.artifacts/recovery/`：`drill-<run>.log`、`migrations-<run>.log`、`mainline-<run>.log`、`control-plane-<run>.log`、`go-*-<run>.log`、`action-states-<run>.txt`、`outbox-pending-<run>.txt`、`journey-<run>.env`、`ids-<run>.env`；最终 SHA 日志副本：`.artifacts/final-1787fb2/recovery-drill.log`（run `drill-20261222114818-4140122.log`） |
| 结论 | 本报告覆盖的本地真实主链恢复项全部 PASS；本地单节点 K3s staging 验证另见 [staging-k3s.md](staging-k3s.md)，不由本报告替代 |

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
