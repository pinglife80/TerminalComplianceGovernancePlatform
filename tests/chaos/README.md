# tests/chaos

混沌与断网演练目录。M1 必须覆盖：

- 中心不可达 72 小时：区域继续检测与处置，告警本地留存，恢复后 5 分钟内完成对账。
- Kafka 单 broker 故障：事件不丢失，消费位点可恢复。
- PostgreSQL 主库重启：写入重试与 Outbox 不重复投递（消费端幂等验证）。

M1 使用脚本 + docker compose 故障注入；K8s 阶段再引入 Chaos Mesh。
