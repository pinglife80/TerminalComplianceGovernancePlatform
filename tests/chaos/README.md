# tests/chaos

混沌与断网演练目录。M1 必须覆盖：

- 中心不可达 72 小时：区域继续检测与处置，告警本地留存，恢复后 5 分钟内完成对账。
- Kafka 单 broker 故障：事件不丢失，消费位点可恢复。
- PostgreSQL 主库重启：写入重试与 Outbox 不重复投递（消费端幂等验证）。

M1 使用脚本 + docker compose 故障注入；K8s 阶段再引入 Chaos Mesh。

## M3-09 开发态混沌演练

- 脚本：`scripts/release/chaos-m3-drill.sh`
- 覆盖层：`tests/e2e/docker-compose.chaos.yml`（叠加 dev/mainline/recovery 覆盖层，控制面使用 `tcgp_control` 真实数据库；自治对账周期 3s；审计归档 WORM 目录绑定到 `${CHAOS_ARTIFACT_DIR}/worm` 以支持故障注入）
- 场景与断言：
  1. 区域断网/中心不可达：停止 control-plane，自治对账进入 `OFFLINE`；数据面继续采集/检测/排队处置且无死信；恢复控制面后对账回到非 `OFFLINE`、缓存版本保留，补审批后全部生效，双链审计校验通过。
  2. Kafka 不可用：停止 kafka，事件与检测结果继续落库、Outbox 积压；恢复 kafka 后 Outbox 排空、处置全部生效，双链审计校验通过。
  3. PostgreSQL 故障与连接恢复（开发态数据库切换替身）：停止 postgres 期间 control-plane/data-plane 容器保持运行且控制面降级返回非 200；恢复后连接自动恢复、控制面数据库读写恢复（锚点状态可读）、既有事件/结果数据不变、新事件可正常处理，双链审计校验通过。
  4. 对象存储（本地 WORM 目录）故障：目录只读后触发 `POST /api/v1/audit:archives:run` 返回失败、`pending.json` 缓冲非空并触发 `AUDIT_ARCHIVE_FAILED` 告警；恢复目录权限后重试成功、缓冲清空、归档校验与双链审计校验通过。
- 产物：`.artifacts/chaos-m3/chaos-<run>.log`、`chaos-summary-<run>.json`（绑定基线 SHA、场景结论与环境边界）、`compose-<run>.log`、`verify-*.json`、`archive-run-*.json`、`archive-verify-*.json`。
- 边界：本地单机 Compose 与协议/适配器替身；PostgreSQL 场景为重启与连接池恢复，不等同于目标环境主备自动切换；对象存储为本地文件系统 WORM 替身；真实主备切换、K8s 网络隔离、24h/72h 稳定性与容量验证在 M3-10/M4-08 目标环境窗口执行。
