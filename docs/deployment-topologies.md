# 部署形态与环境资源基线

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-DEP-001 |
| 版本 | V1.0 |
| 状态 | active（2026-12-23；支持 A/B/C，推荐 C；本地开发/测试默认本地自建） |
| 决策记录 | [ADR-0008](adr/0008-deployment-topologies.md)（扩展 ADR-0005/0007） |
| 适用范围 | 生产/试点部署形态选型、环境搭建、资源规划与验收边界；不替代 M2-01/M2-05/M2-07 的目标环境证据 |
| 相关文档 | [ADR-0005](adr/0005-deployment-topology.md)、[ADR-0007](adr/0007-middleware-selection.md)、[runbook.md](runbook.md)、[milestone-2-issues.md](milestone-2-issues.md)、[roadmap.md](roadmap.md) |

> 口径说明：本文中的“支持 A/B/C”指同一套代码、契约与 Helm Chart `deploy/helm/tcgp` 可按三种真实部署形态部署，并给出了各形态的架构、前置要求、优劣、最小约束与推荐场景。**支持不等于已在目标环境验证**；当前仅本地单节点 K3s staging、本地 Compose 主链/恢复/2,000 终端基线有实测证据，A/B/C 任一形式的目标生产环境均待选定并在 #181 验证。

## 1. 场景与默认选择

| 场景 | 默认选择 | 说明 |
|---|---|---|
| 生产/单区域试点目标环境（M2-01 #181） | 从 A/B/C 中选择一种，**推荐 C** | 选定后在目标环境按对应最小约束验收；不要求同时建设三种形态 |
| 开发与功能联调 | 本地自建 Docker Compose | 不使用托管云或生产级资源；允许 dev/demo profile、本地 fake KMS 与测试身份头 |
| 本地集成 / E2E / 恢复演练 / 本地 K3s staging | 本地自建 Compose / k3d（单节点） | 仅用于代码与配置回归；单节点不等同生产高可用 |
| 本地性能基线 | 本地自建 Compose，8 vCPU / 30 GiB 实测配置 | 覆盖 2,000 终端/约 22 EPS 的开发回归，不代表目标环境或 50,000 EPS 容量 |
| 目标容量与 SLO 基线（M2-07 #187） | 选定部署形态的目标环境 | 需要目标环境网络、硬件、中间件与观测证据，不能用本地结果替代 |

## 2. 三种真实部署形态（A/B/C）

### 2.1 共同约束（A/B/C 全部适用）

- 代码与制品：同一仓库、同一 Helm Chart、同一 OpenAPI/Proto/事件契约；镜像使用不可变 `sha256:` digest，禁止 `latest` 与静默回退 tag。
- 数据主权：L3 明细只落区域数据库；跨域只同步 HMAC 摘要、聚合指标与审计摘要；禁止跨域数据库直连与远程 Shell。
- 中间件版本：PostgreSQL 16、Kafka 3.7、Redis 7（版本与参数见 ADR-0007）；迁移使用 Flyway，只允许向前迁移。
- 身份与密钥：生产 profile 关闭测试身份请求头（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`）；密钥由 Secret/外部 KMS/Vault 注入，禁止明文入库；真实 IdP 与外部 KMS 接入按 M2-02 #182 验收。
- 网络与 TLS：入口仅 HTTPS 并提供有效证书；NetworkPolicy 默认拒绝、按端口与 CIDR 白名单开放；区域到中心只开放管理通道与 Kafka TLS。
- GitOps 与门禁：Argo CD 管理生产集群，关闭自动 prune、保留 selfHeal；漏洞/密钥/依赖门禁与发布审批按 M2-06 #186 执行。
- 备份与可观测：具备备份存储、恢复步骤与指标/日志/追踪接入路径；RPO/RTO、故障切换按 M2-05 #185，外部告警与 ServiceMonitor 按 M2-03 #183。
- 验收一致性：无论选哪种形态，M2 的 G-M2-01 ~ G-M2-08 验收标准不降低；目标形态必须在验收记录中写明。

### 2.2 形态 A：全部公有云托管

**部署架构**

```mermaid
flowchart LR
  subgraph Cloud["公有云（中心 + 区域）"]
    subgraph Center["中心托管 K8s（多可用区）"]
      CP["control-plane / BFF（3 副本）"]
      FE["frontend（2 副本）"]
      CPG[("托管 PostgreSQL 16 主备")]
      CK[("托管 Kafka 3.7（3 broker）")]
      CR[("托管 Redis 7 高可用")]
    end
    subgraph Region["区域托管 K8s（区域可用区）"]
      DP["data-plane（2+ 副本）"]
      RPG[("托管 PostgreSQL 16")]
      RK[("托管 Kafka 3.7")]
      RR[("托管 Redis 7")]
    end
  end
  Devices["终端 / 设备网段"] -->|Syslog TLS / HTTP Pull / 设备通道| DP
  FE --> CP
  CP --> CPG
  CP --> CK
  CP --> CR
  CP -->|HTTPS/gRPC mTLS| DP
  DP --> RPG
  DP --> RK
  DP --> RR
  DP -->|Kafka TLS 脱敏事件| CK
```

**要求**

- 公有云账号与权限：中心与区域 Kubernetes 集群、网络、负载均衡、DNS、证书、镜像仓库、Secret/KMS 与日志/监控服务可用。
- 中心与区域均使用托管 K8s 1.26+，节点跨可用区；托管 PostgreSQL 16（主备）、Kafka 3.7（3 broker）、Redis 7 高可用。
- 托管入口/Ingress 或云 LB 终止 TLS，真实 DNS 与证书可签发；控制面到区域网关、区域到中心 Kafka 的网络连通与安全组白名单。
- 使用目标 registry 的不可变 digest、Argo CD（或云上等价 GitOps）与 Secret 注入方式。

**优点**

- 运维最轻：K8s、数据库、Kafka、Redis、入口与备份大多由云服务承担，HA 与弹性成熟。
- 最快完成目标环境准备和试点验证，备件与硬件采购压力最小。

**缺点**

- 持续费用最高；数据驻留、等保/合规、跨域网络与云厂商绑定需评审。
- 若区域位于客户机房、边缘或要求 72 小时断网自治，纯托管形态可能不适用（该能力本身属 M3）。

**最小约束与推荐**

- 最小约束：中心与区域均为多节点托管 K8s/托管高可用中间件；Ingress/TLS、不可变镜像、GitOps、Secret 注入、NetworkPolicy、备份与可观测接入齐备；不得以单节点或本地开发机替代。
- 推荐：无本地机房约束、预算可承担、希望最快上线且网络可稳定访问公有云的场景。

### 2.3 形态 B：全部自建 / 私有云（含本地机房）

**部署架构**

```mermaid
flowchart LR
  subgraph OnPrem["本地机房 / 私有云"]
    subgraph Center["中心自建 K8s（≥3 节点，跨故障域）"]
      CP["control-plane / BFF（≥3 副本）"]
      FE["frontend（≥2 副本）"]
      CPG[("PostgreSQL 16 主备 + WAL 归档")]
      CK[("Kafka 3.7（3 broker/RF=3）")]
      CR[("Redis 7（3 主 3 从或 Sentinel）")]
    end
    subgraph Region["区域 K3s（1–3 节点）"]
      DP["data-plane（1+ 副本）"]
      RPG[("PostgreSQL 16")]
      RK[("Kafka 3.7")]
      RR[("Redis 7")]
    end
    REG["本地镜像仓库 / GitOps / 备份存储 / 监控"]
  end
  Devices["终端 / 设备网段"] -->|Syslog TLS / HTTP Pull / 设备通道| DP
  FE --> CP
  CP --> CPG
  CP --> CK
  CP --> CR
  CP -->|HTTPS/gRPC mTLS| DP
  DP --> RPG
  DP --> RK
  DP --> RR
  DP -->|Kafka TLS 脱敏事件| CK
  OnPrem -.-> REG
```

**要求**

- 至少 3 台中心节点分布于不同机柜/电源/故障域，CPU/内存/存储满足 ADR-0005/0007 基线并预留 20% 余量；区域 1–3 台节点。
- 自建高可用中间件：PostgreSQL 16 主备/HA（含 WAL 连续归档与备份）、Kafka 3.7 3 broker（RF=3、min ISR=2、SASL/TLS）、Redis 7 高可用；或具备同等能力的企业托管平台。
- 机房基础：UPS/冗余供电、网络双上联或冗余链路、内部 DNS、NTP、防火墙、跨故障域存储与独立备份存储。
- Ingress Controller、cert-manager、内部 CA 或 ACME DNS-01、本地/企业镜像仓库（TLS、认证、不可变 digest、备份）、Argo CD、Vault/External Secrets/KMS。
- 运维能力：变更审批、备份恢复演练、故障切换、漏洞修复、值班与回滚责任人；按 M2-05/M2-06 提供原始证据。

**优点**

- 数据完全可控，适合数据不出域、内网隔离或不允许公有云环境的场景；长期资产可复用。
- 不依赖云厂商专有 API，中间件只使用标准协议，具备迁移弹性。

**缺点**

- 运维成本与风险最高：K8s、数据库、Kafka、Redis、备份、证书、监控全部由平台承担；需要真实 HA/灾备能力。
- 硬件采购、容量规划、机房环境与升级耗时；单人运维容易成为瓶颈，必须明确责任与演练。

**最小约束与推荐**

- 最小约束：中心多节点 K8s 跨故障域、中心 PostgreSQL 主备 + WAL 归档、Kafka 3 broker/RF=3、Redis 高可用、独立备份存储与恢复演练；区域单节点须有正式风险接受（RTO ≤ 4 小时），关键区域 3 节点（RTO ≤ 30 分钟）；Ingress/TLS、镜像仓库、GitOps、Secret、监控与网络策略齐备。
- 明确禁止：单台开发机、单节点 K3s、单副本 local-path 中间件不得冒充形态 B 的生产目标环境；仅可作为本地开发的演练环境。
- 推荐：必须本地机房/私有云部署、数据驻留要求严格且具备运维团队/预算的场景；采用前需按 ADR-0008 记录目标形态与责任边界。

### 2.4 形态 C：中心托管 + 区域 K3s（混合，默认推荐）

**部署架构**

```mermaid
flowchart LR
  subgraph Cloud["公有云 / 托管中心"]
    subgraph Center["中心托管 K8s（跨 3 AZ）"]
      CP["control-plane / BFF（3 副本）"]
      FE["frontend（2 副本）"]
      CPG[("托管 PostgreSQL 16 主备")]
      CK[("托管 Kafka 3.7（3 broker）")]
      CR[("托管 Redis 7 高可用")]
    end
  end
  subgraph Site["区域机房 / 边缘（本地自建）"]
    subgraph Region["区域 K3s（1–3 节点）"]
      DP["data-plane（1+ 副本）"]
      RPG[("区域 PostgreSQL 16")]
      RK[("区域 Kafka 3.7")]
      RR[("区域 Redis 7")]
    end
    REG["区域镜像缓存 / 备份存储 / 入口"]
  end
  Devices["终端 / 设备网段"] -->|Syslog TLS / HTTP Pull / 设备通道| DP
  FE --> CP
  CP --> CPG
  CP --> CK
  CP --> CR
  CP -->|HTTPS/gRPC mTLS 443| DP
  DP --> RPG
  DP --> RK
  DP --> RR
  DP -->|Kafka TLS 9093 脱敏事件| CK
  Site -.-> REG
```

**要求**

- 中心：托管 Kubernetes 1.26+ 跨 3 个可用区，托管 PostgreSQL 16（主备）、Kafka 3.7（3 broker/RF=3/min ISR=2）、Redis 7 高可用；公网/专线/受控通道、DNS、TLS 与镜像仓库可用。
- 区域：K3s 1.26+ 1–3 节点；区域 PostgreSQL 16、Kafka 3.7、Redis 7 可用（单节点需正式风险接受）；区域入口与 TLS 按需配置。
- 跨域：控制仅 OPEN 443 HTTPS/gRPC（mTLS）与 Kafka TLS（9093）；禁止数据库直连与远程 Shell；区域镜像可按带宽同步或使用可达 registry。
- 观测、备份与 GitOps 覆盖中心与区域两套集群；Secret 通过 External Secrets/Sealed Secrets/Vault 注入，禁止明文入 Git。

**优点**

- 兼顾中心高可用与运维减负、区域低资源与数据不出域，符合“中心治理、区域自治”。
- 成本与风险介于 A/B 之间，适合单区域试点和多数客户机房/边缘场景。

**缺点**

- 跨域链路、DNS/证书、区域镜像/Secret 同步需要设计；区域单节点仍是单点（需 3 节点或正式风险接受）。
- 同时涉及托管与自建两类环境，排障需要熟悉两种集群。

**最小约束与推荐**

- 最小约束：中心托管 K8s 跨 3 AZ + 托管高可用中间件；区域 K3s 1–3 节点、区域数据库/Kafka/Redis 与备份；HTTPS/mTLS 与 Kafka TLS、GitOps、不可变 digest、Secret 注入、NetworkPolicy、观测接入与恢复演练齐备。
- 推荐：默认生产形态，尤其适用于中心可上云、区域在客户机房/边缘的 R1 单区域试点。

### 2.5 A/B/C 最小约束对比

| 能力 | A 全托管 | B 全自建/本地机房 | C 混合（推荐） |
|---|---|---|---|
| 中心 Kubernetes | 托管 K8s 1.26+，多可用区/多节点 | 自建 K8s 1.26+，≥3 节点跨故障域 | 托管 K8s 1.26+，跨 3 AZ |
| 区域 Kubernetes | 托管 K8s 1.26+ | K3s 1.26+，1–3 节点 | K3s 1.26+，1–3 节点 |
| 中心 PostgreSQL 16 | 托管主备跨 AZ | 自建主备/HA + WAL 归档 | 托管主备跨 AZ |
| 中心 Kafka 3.7 | 托管 3 broker/RF=3 | 自建 3 broker/RF=3/min ISR=2 | 托管 3 broker/RF=3 |
| 中心 Redis 7 | 托管高可用 | 自建 3 主 3 从或 Sentinel | 托管 3 主 3 从/高可用 |
| 区域中间件 | 托管（或等价 HA） | 单节点可用，需备份；3 节点升级 | 同左（按 ADR-0007） |
| 入口与证书 | 云 LB/Ingress + 托管证书 | Ingress + cert-manager/内部 CA | 中心托管入口 + 区域入口/证书 |
| 镜像与 GitOps | 托管 registry + Argo CD | 自建 registry + Argo CD | 托管/企业 registry + Argo CD |
| 备份与 RPO/RTO | 托管备份 + 平台验证 | 自建备份存储 + 平台验证 | 中心托管备份 + 区域备份 |
| 最低运维能力 | 中（云运维） | 最高（K8s + 中间件 + 机房） | 中高（跨域 + 区域） |
| 目标环境证据 | 必须 | 必须 | 必须 |

> 上表是生产/试点目标环境的最小约束，不是本地开发资源要求。本地开发/测试见下一节。

## 3. 开发与测试环境：本地自建资源基线

开发与功能测试默认使用本地自建环境（Docker Compose / 本地 k3d/K3s），不需要托管云或生产级资源。下面区分“项目已实测基线”和“工程建议”，未实测配置不得用于验收结论。

| 使用场景 | 推荐形态 | 资源建议 | 证据与边界 |
|---|---|---|---|
| 轻量编码、单服务或静态检查 | 本地 Docker Compose / 单元测试 | 建议最低 4 vCPU / 8 GiB RAM / 40 GiB 可用磁盘（工程建议，未作为项目验收基线） | 仅适合代码开发与局部联调；不保证全量 Compose/E2E/性能脚本 |
| 完整本地 Compose 主链、E2E、恢复演练、观测 profile | Docker Compose（`deploy/compose/docker-compose.dev.yml`） | **最小推荐基线：8 vCPU / 30 GiB RAM / 100 GiB 可用 SSD**（磁盘容量为建议值） | 8 vCPU / 30 GiB 已实测通过 M1 主链、恢复与 2,000 终端基线（[final-acceptance.md](final-acceptance.md)） |
| 本地单节点 K3s staging（k3d） | 本地 k3d/K3s `tcgp-staging` | **8 vCPU / 30 GiB RAM / 100 GiB 可用 SSD** | 已在 8 vCPU / 30 GiB 单节点验证部署、迁移、NetworkPolicy、四类 smoke 与重启恢复（[staging-k3s.md](staging-k3s.md)）；单节点不等同生产高可用 |
| 本地开发/压测并行或更大规模回归 | 本地 Compose + 独立负载机（如需要） | 建议 16 vCPU / 64 GiB RAM，测试期间独占主机、避免构建/IDE/观测抓取争抢 | 经验建议，未作为项目实测基线；仍不代表目标环境容量 |
| M2-07 / M3 / M4 目标性能与 SLO | 选定部署形态的目标环境 | 按本文第 2 节 A/B/C 最小约束与容量模型规划 | 必须使用目标环境、独立/受控负载与原始证据；本地结果不可替代 |

本地环境前置软件：Docker Engine/Compose、Go、Java/Maven、Python/uv、Node/pnpm（按模块选装）、kubectl、Helm、k3d（如需本地 K3s）。本地 `demo` profile、测试身份请求头与 fake KMS 只允许出现在本地/测试环境；生产 profile 必须 fail-closed 且关闭测试桩。

## 4. 性能测试推荐

| 层级 | 场景 | 推荐环境 | 说明与边界 |
|---|---|---|---|
| L0 | 开发 smoke / 功能验证 | 8 vCPU / 30 GiB 本地 Compose | 仅验证主链与功能；不作为性能结论 |
| L1 | 本地 2,000 终端真实主链基线 | 8 vCPU / 30 GiB 独占主机 | 已实测：2,000 终端 90 秒窗口（约 22 EPS），检测 P95 224ms、处置 P95 212ms、成功率 1.0；见 [perf-baseline.md](perf-baseline.md) |
| L2 | 本地较大规模/稳定性预演 | 建议 16 vCPU / 64 GiB、独立负载机；数据库/Kafka 尽量分机或独立进程资源 | 工程建议，未实测；不能外推为 NFR-PERF-03 50,000 EPS 或生产容量 |
| L3 | M2-07 试点容量与 SLO 基线 | 选定部署形态的目标环境（A/B/C） | 按 #187 执行；记录检测 P50/P95/P99、处置回读、API 读时延、错误率、Outbox/Kafka 积压、成功率与资源峰值 |
| L4 | M3 1 万终端 / M4 10 万终端与 50,000 EPS | 目标环境 + 独立负载生成/采集 | 按 M3/M4 规划执行；本地开发机不可替代 |

性能测试注意：本地基线单机同时运行 Prometheus、Kafka、PostgreSQL、服务与负载脚本会相互争抢 CPU/IO；结果必须写清物理机规格、并发窗口、合成数据口径（当前 2,000 个合成终端、Syslog 1,000 + HTTP Pull 1,000、约 22.2 EPS），不得将本地数据写成目标环境或 50,000 EPS 结论。

## 5. 验收映射与当前状态

- **M2-01 #181**：验收时明确选定 A/B/C 中的一种目标形态，并按本文对应最小约束提供目标环境证据；本地 Compose/单节点 k3d 不满足目标环境验收。
- **M2-05 #185**：按选定形态验证 RPO/RTO、备份恢复与故障切换；形态 B 的中心自建 HA 必须有实际演练，形态 C 区域单节点需正式风险接受。
- **M2-07 #187**：在选定形态的目标环境按试点负载执行，不以本地 2,000 终端基线替代。
- **M2-03/M2-06/M2-08**：仍按各自 Issue 与 `docs/milestone-2-issues.md`、`docs/roadmap.md` 门禁执行，不因支持 A/B/C 而放宽。
- **当前事实**：公共 Chart、镜像与配置基线已具备；本地开发/测试有 M1 + 2,000 终端实测证据；A/B/C 的目标环境部署、HA/灾备与容量证据均未完成，#181 保持外部阻塞。

## 6. 实施边界

- 本文不替代具体基础设施即代码实现；Terraform/云或机房资源按选定形态后续补充，仓库内不提交实际凭证或 `*.tfstate`。
- 支持 A/B/C 不要求同时建设三套环境；同一时间选择一个目标形态完成 M2 试点验收即可，其他形态作为已支持选型与后续交付选项。
- 任何形态在对应的目标环境完成部署、迁移、TLS、GitOps、密钥、备份回滚与观测证据前，不得宣称已验收或生产可用。
