# ADR-0007 中间件采用中心托管 + 区域自建单机

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0007 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 系统设计方案 V1.4 第 9、10 章；ADR-0005 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-19 |
| 关联文档 | D3 中间件选型、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81) |
| 决策者 | 架构组、SRE |
| 关联 Issue | D3 中间件选型、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81) |
| 修订记录 | 2026-12-23：[ADR-0008](0008-deployment-topologies.md) 支持 A/B/C 三种部署形态；本 ADR 的版本、HA、备份与参数仍作为默认推荐（形态 C）基线，形态 A 使用等价托管服务，形态 B 必须自建同等 HA 能力并完成 #185 演练 |
| 状态说明 | accepted（2026-12-19 确认 D3；2026-12-23 由 ADR-0008 修订） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 背景

平台采用中心治理、区域自治架构。中间件需要同时满足：

- 中心承载规则、配置、审计摘要与聚合指标，要求多 AZ 高可用。
- 区域承载采集、检测、处置与 L3 明细，资源受限，允许单节点离线运行。
- 区域断网 72 小时仍可完成准入判定与处置。
- 单人 + AI 运维，不能为中心与区域维护两套完全不同的中间件体系。

## 选项

| 选项 | 描述 | 优点 | 缺点 |
|---|---|---|---|
| A | 全部托管 | 运维最轻、自带高可用 | 区域数据驻留与网络成本高，边缘场景不可用 |
| B | 全部自建 | 成本可控、部署统一 | 中心高可用与备份由平台承担，超出单人运维能力 |
| C | 中心托管 + 区域自建单机 | 中心获得托管能力，区域轻量自治 | 区域存在单点，需要明确备份与重建流程 |

## 决策

采用选项 C。

### 版本与拓扑

| 环境 | PostgreSQL | Kafka | Redis | 说明 |
|---|---|---|---|---|
| 中心 | 托管 PostgreSQL 16，主备跨 AZ | 托管 Kafka 3.7，3 broker，RF=3，min ISR=2 | 托管 Redis 7，3 主 3 从 | 规则、配置、审计摘要与聚合指标 |
| 区域 | PostgreSQL 16（可选 TimescaleDB 2.x），单节点 | Kafka 3.7，单 broker，RF=1 | Redis 7，单节点 | 区域明细、本地缓冲与幂等 |

- 区域达到 3 节点时，Kafka 升级为 3 broker/RF=3，Redis 升级为主从 + Sentinel；单节点仅用于资源受限场景。
- 所有组件只使用标准协议，不绑定云厂商专有 API。

### 备份与恢复

| 项 | 中心 | 区域 |
|---|---|---|
| PostgreSQL | 每日全量 + WAL 连续归档，RPO ≤ 5 分钟 | 每日全量 + 小时级 WAL，RPO ≤ 24 小时 |
| 保留 | 全量 35 天 | 全量 14 天 |
| Kafka | 消息保留 3 天，跨 AZ 副本 | 消息保留 3 天，单副本 |
| Redis | 托管自动故障切换，AOF 作为缓存恢复 | AOF `everysec`，不作为事实源 |
| RTO | ≤ 30 分钟 | ≤ 4 小时（单节点） |

### 容量基线

按设计文档 §10.1 的单区域 10 万终端示例：

- 平均约 33,300 EPS，峰值约 100,000 EPS（K_peak=3），单事件 1 KB。
- Kafka 初始 64 分区，预留扩容至 128。
- 原始事件约 2.8 TB/日，压缩后约 560 GB/日；消息保留 3 天约 1.7 TB，含副本约 5 TB。
- 区域 PG 8C32G + 500 GB；区域 Redis 4C16G；区域 Kafka 8C32G + 1 TB SSD。
- 中心 PG 8C32G + 1 TB 主备；中心 Redis 4C16G（3 主 3 从）；容量按区域数线性扩展。

### 关键参数

| 组件 | 参数 | 值 |
|---|---|---|
| PostgreSQL | `max_connections` | 400 |
| PostgreSQL | `shared_buffers` / `work_mem` | 8 GB / 16 MB |
| PostgreSQL | `statement_timeout` / `idle_in_transaction_session_timeout` | 5s / 30s |
| PostgreSQL | 连接池（每服务） | 20 |
| Kafka | 分区 / 副本（中心 / 区域） | 64 / 3 / 1 |
| Kafka | `acks`（中心 / 区域） | `all` / `1` |
| Kafka | 压缩 / 保留 | zstd / 3 天 |
| Redis | `maxmemory-policy` | `noeviction`（幂等与锁实例） |
| Redis | AOF | `everysec` |
| 迁移 | 工具与策略 | Flyway，仅向前兼容，禁止破坏性 down |

## 后果

**正面**

- 中心获得托管高可用与备份能力，满足核心 API 99.95% 目标。
- 区域可在客户机房或边缘以单机运行，满足断网 72 小时自治。
- 版本与协议统一，本地 compose 与生产使用同一套客户端代码。

**负面与缓解**

- 区域单点故障：每日备份 + 重建手册；关键区域提升到 3 节点。
- 区域单 broker 可能丢失未消费消息：数据面本地 spool + Outbox 重放，Kafka 不作为唯一事实源。
- 托管服务存在厂商绑定：仅使用标准协议，保留迁移到自建 PostgreSQL/Kafka 的接口。

## 落地约束

| 项 | 约束 |
|---|---|
| 迁移 | CI 执行 `db-migration` 作业；生产只允许向前迁移，回滚用备份恢复或兼容性补丁 |
| 连接 | 中心到区域禁止数据库直连；跨域仅 HTTPS/gRPC 控制指令与 Kafka TLS |
| 监控 | 连接数、复制延迟、分区倾斜、消费滞后、Redis 内存与淘汰次数纳入 SLO 告警 |
| 密钥 | 数据库与 Kafka 凭证由 KMS/Vault 动态注入，禁止写入镜像或仓库 |
| 容量 | 扩容前按 §10.1 模型复核分区、存储与连接池，预留 20% 余量 |

## 待确认

- 中心托管中间件的具体云产品与 SLA（采购阶段确认）。
- 区域节点规格与是否统一要求 3 节点（结合客户机房资源确认）。
- TimescaleDB 的许可与版本升级策略。

## 参考

- `docs/design/system-design.md` 第 9、10 章。
- `docs/adr/0005-deployment-topology.md`。
- `docs/decision-list.md` D3。
- `deploy/compose/docker-compose.dev.yml`。
