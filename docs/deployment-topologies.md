# 部署形态与环境资源基线

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-DEP-001 |
| 版本 | V1.9 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-31） |
| 发布日期 | 2026-12-31 |
| 关联文档 | [ADR-0005](adr/0005-deployment-topology.md)、[ADR-0007](adr/0007-middleware-selection.md)、[runbook.md](runbook.md)、[milestone-2-issues.md](milestone-2-issues.md)、[roadmap.md](roadmap.md) |
| 决策记录 | [ADR-0008](adr/0008-deployment-topologies.md)（扩展 ADR-0005/0007）、[ADR-0009](adr/0009-compose-single-host.md)、[ADR-0010](adr/0010-minimal-production-modes.md)（最小规模生产 D/E 与风险接受） |
| 适用范围 | 生产/试点部署形态选型、环境搭建、资源规划与验收边界；项目内交付配置与脚本已归档，目标环境部署、现场联调、逐环境风险接受与容量 SLO 原始证据属交付移交内容 |
| 状态说明 | active（2026-12-29 文档复审同步；支持 A/B/C，推荐 C 用于高可用/中大规模；Compose 单机 D 与 K3s 单节点 E 为最小规模生产形态并作为单区域试点默认最小试点形态；D/E 的生产配置、最小 values 与预检/安装/备份恢复脚本已实现；M6 已于 2026-12-28 项目交付验收通过（[m6-acceptance.md](m6-acceptance.md)），目标环境部署、现场联调、逐环境风险接受与 Go/No-Go 作为交付移交内容由使用方按 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) 执行） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.1 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.2 | 2026-12-28 | 新增 §2.8 形态 D/E 量级与资源配额建议（项目交付基线）；明确目标形态已由 ADR-0008/0010 固定，外部生产服务与客户现场参数作为现场移交项，不阻塞项目开发、验收与交付 | 开发者 | 部署资源规划 |
| V1.3 | 2026-12-29 | 文档全量复审同步：状态口径更新为 M6 项目交付验收通过（2026-12-28）与现场移交边界；补充 D 形态内部 mTLS（8443）与 API Key Secret 清单；补充 E/A/B/C Helm 内部 mTLS/API Key 装配边界 | 开发者 | 部署资源规划 |
| V1.4 | 2026-12-29 | Helm 形态 E/A/B/C 落地内部 mTLS/API Key 装配（#410）：更新 E/A/B/C 的 `internalMtls` values、专用 Secret 键名与跨集群 `controlPlaneURL` 说明 | 开发者 | 部署资源规划 |
| V1.5 | 2026-12-29 | 同步文档体系重构（#415）：Runbook V4.0 章节引用更新为 §4.1/§4.2/§4.3/§6.5.1/§6.6.3；适用基线同步 playbook V2.4 | 开发者 | 部署资源规划 |
| V1.6 | 2026-12-30 | 同步 Runbook V4.1 one-stop“部署即验证”：补充五形态统一部署入口（`tcgp-deploy.sh`/`verify-deployment.sh`）、参数/profile 事实源与验收边界不变说明 | 开发者 | 部署资源规划 |
| V1.7 | 2026-12-30 | 新增 §2.9 控制面/数据面平面分离与五形态映射：明确 D/E 同节点最小生产（ADR-0009/0010）不支持跨节点拆分，A/B/C 为中心控制面+区域数据面跨集群分离的分布式形态（ADR-0008），并链接 Runbook §4.6 部署流程 | 开发者 | 部署资源规划 |
| V1.8 | 2026-12-30 | 按 ADR-0019 修订：D/E 保留 `--role all` 同节点最小模式并新增 `--role center/region` 跨节点拆分（D 独立 Compose 中心/区域栈、E 双单节点 K3s 上下文），A/B/C 与 D/E 拆分统一 Kafka TLS/SASL 基线；同步 §2.5/§2.6/§2.9 与 Runbook V4.4 | 开发者 | 部署资源规划 |
| V1.9 | 2026-12-31 | 同步 Runbook V4.6 部署指南重构：更新 §4.2/§4.3 集中/分布式章节引用与链接（原 §4.6 合并至 §4.3） | 开发者 | 部署资源规划 |

> 口径说明：本文中的“支持 A/B/C”指同一套代码、契约与 Helm Chart `deploy/helm/tcgp` 可按三种真实部署形态部署，并给出了各形态的架构、前置要求、优劣、最小约束与推荐场景。**支持不等于已在目标环境验证**；当前仅本地单节点 K3s staging、本地 Compose 主链/恢复/2,000 终端基线有实测证据（M2-01 已在 `main@454b479` 复验 staging，M2-05 已在本地 k3d 完成备份-恢复演练）；M6 已于 2026-12-28 项目交付验收通过（[m6-acceptance.md](m6-acceptance.md)），目标环境部署、现场联调、逐环境风险接受与 Go/No-Go 作为交付移交内容由使用方按 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) 执行。[ADR-0009](adr/0009-compose-single-host.md) 定义 Compose 单机受限形态 D，其生产 Compose 清单、TLS/Secret 模板、校验与备份恢复脚本已实现；[ADR-0010](adr/0010-minimal-production-modes.md) 进一步明确 **Compose D 与 K3s 单节点 E 是最小规模生产形态**，并作为单区域试点默认最小规模生产形态，允许接受单机架构冗余不足，但必须完成逐环境风险接受与目标主机验收。D 已提供生产 Compose、TLS/Secret、内部 mTLS/API Key 配置与备份恢复脚本；E 已提供 `k3s-single-node-*` 最小生产 values 及 `preflight-k3s-single.sh`、`install-k3s-single.sh`、`backup-k3s-single.sh`、`restore-k3s-single.sh`。
>
> 2026-12-23 M2 重新基线：M2 不再要求目标生产环境部署、企业 IdP/KMS/APM 现场接入、HA/灾备与容量 SLO 证据；原 M2-01/03/05/07/08 的目标环境验证统一迁移至 [M6](milestone-6-issues.md) 生产就绪与单区域试点上线验证。M2 只验证本地/标准组件可复现的部署配置、脚本与生产 profile 断言；D/E 作为 M6 单区域试点默认最小规模生产形态，A/B/C 用于需要高可用或中大规模的场景。

> **统一部署入口（2026-12-30，Runbook V4.1）**：五形态均使用 `scripts/release/tcgp-deploy.sh` 完成 one-stop“准备/预检 → 配置 → 部署 → 自动验证 → 访问摘要”（`--explain` 查看参数、`--init-profile` 生成无密钥 profile、`--dry-run` 只读预检、`--stage all` 部署并验证、`--verify-only` 仅复核），验证结果以 `verify-report.json`（PASS/FAIL/SKIP/MANUAL）与 `access.txt` 输出；参数事实源为 `deploy/params/topology-params.json`，示例 profile 见 `deploy/profiles/`。本文的资源基线、外部依赖准备与目标环境验收边界不变；one-stop 不自动开通集群/中间件/IdP/Vault/DNS/CA/备份存储，也不替代 M6 现场验收与 ADR-0010 风险接受。详见 [runbook.md](runbook.md) §3.7 与 §4。

## 1. 场景与默认选择

| 场景 | 默认选择 | 说明 |
|---|---|---|
| 单区域试点上线目标环境（M6） | 默认 **Compose 单机 D** 或 **K3s 单节点 E**（ADR-0010，逐环境风险接受）；需要高可用/中大规模时从 A/B/C 选择，**推荐 C** | 选定后在目标环境按对应最小约束或风险接受验收；不要求同时建设多种形态 |
| M2 部署配置基线（本地可验证） | 本地 Compose / 本地 k3d + 静态渲染与脚本测试 | M2-01 仅验证配置、脚本与本地回归；不替代目标环境验收 |
| 最小规模生产（单机、接受单点） | **Compose 单机 D** 或 **K3s 单节点 E**（ADR-0010） | 仅用于小规模/内网/边缘/无 K8s 集群场景；无高可用，必须逐环境风险接受；不作为高可用或中大规模形态 |
| 开发与功能联调 | 本地自建 Docker Compose | 不使用托管云或生产级资源；允许 dev/demo profile、本地 fake KMS 与测试身份头 |
| 本地集成 / E2E / 恢复演练 / 本地 K3s staging | 本地自建 Compose / k3d（单节点） | 仅用于代码与配置回归；单节点不等同生产高可用 |
| 本地性能基线 | 本地自建 Compose，8 vCPU / 30 GiB 实测配置 | 覆盖 2,000 终端/约 22 EPS 的开发回归，不代表目标环境或 50,000 EPS 容量 |
| 目标容量与 SLO 基线（M6） | 选定部署形态的目标环境 | 需要目标环境网络、硬件、中间件与观测证据，不能用本地结果替代 |

## 2. 部署形态：K8s A/B/C 与最小规模生产 D/E

### 2.1 共同约束（A/B/C 全部适用）

- 代码与制品：同一仓库、同一 Helm Chart、同一 OpenAPI/Proto/事件契约；镜像使用不可变 `sha256:` digest，禁止 `latest` 与静默回退 tag。
- 数据主权：L3 明细只落区域数据库；跨域只同步 HMAC 摘要、聚合指标与审计摘要；禁止跨域数据库直连与远程 Shell。
- 中间件版本：PostgreSQL 16、Kafka 3.7、Redis 7（版本与参数见 ADR-0007）；迁移使用 Flyway，只允许向前迁移。
- 身份与密钥：生产 profile 关闭测试身份请求头（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`）；密钥由 Secret/外部 KMS/Vault 注入，禁止明文入库；真实 IdP 适配与 Vault Transit KMS 适配器及本地契约测试按 M2-02 #182，目标环境现场联调按 M6。
- 网络与 TLS：入口仅 HTTPS 并提供有效证书；NetworkPolicy 默认拒绝、按端口与 CIDR 白名单开放；区域到中心只开放管理通道与 Kafka TLS。
- GitOps 与门禁：Argo CD 管理生产集群，关闭自动 prune、保留 selfHeal；漏洞/密钥/依赖门禁与发布审批按 M2-06 #186 执行。
- 备份与可观测：具备备份存储、恢复步骤与指标/日志/追踪接入路径；备份恢复脚本与本地演练按 M2-05，RPO/RTO 与故障切换按 M6；告警规则与 ServiceMonitor 模板按 M2-03，目标环境接入按 M6。
- 验收一致性：无论选哪种形态，M2 的本地可验证代码路径门禁与 M6 的生产就绪验收标准不降低；目标形态必须在 M6 验收记录中写明。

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
- 运维能力：变更审批、备份恢复演练、故障切换、漏洞修复、值班与回滚责任人；按 M2-05/M2-06 与 M6 提供原始证据。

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

### 2.5 形态 D：Compose 最小规模生产（单机 all / 跨主机 center|region，ADR-0009/0010/0019）

**定位**：适用于无 Kubernetes 集群的内网/边缘或小规模受限生产场景；保留 `--role all` 单机共置最小模式，并新增 `--role center|region` 控制面/数据面跨主机分布式模式（ADR-0019）。两者仍不承诺应用层高可用、跨故障域、NetworkPolicy、PDB/HPA、多区域能力，必须按 ADR-0010/ADR-0019 完成逐环境风险接受。

**架构**：`all` 模式在单台 Linux 主机上以 Docker Engine + Compose v2 运行 `control-plane`、`data-plane`、`frontend` 与可选单机 PostgreSQL 16/Kafka 3.7/Redis 7；`center` 模式运行 `control-plane`/`frontend`/中心迁移/门户 TLS 网关并暴露内部 mTLS 8443（TLS 透传，主机防火墙按 `CENTER_ALLOWED_REGION_CIDR` 收敛），`region` 模式运行 `data-plane`/区域迁移/区域 HTTPS 入口网关并暴露设备 Syslog TLS 6514；中心/区域各自使用独立外部 PostgreSQL 16、Kafka 3.7、Vault key、Secret 与备份路径。

**要求与最小约束**：生产使用独立的 [docker-compose.prod.yml](../deploy/compose/docker-compose.prod.yml) 与 [deploy/compose/prod](../deploy/compose/prod) 配置模板，关闭 `demo`/`DEMO_MODE`/测试身份请求头，禁止 `L3_FAKE_KMS_*`（使用 Vault Transit 适配器 `L3_KMS_PROVIDER=vault`，M2-02 本地已实现，目标环境 Vault 配置与现场联调归 M6），镜像使用不可变 digest；使用 TLS、Secret 注入、健康检查、重启策略、资源限制、日志轮转、备份/恢复/升级/回滚操作手册与外部告警。已提供 `scripts/release/validate-compose-prod.sh`、`backup-compose.sh`、`restore-compose.sh`（均支持 `COMPOSE_ROLE=all|center|region`）与角色化 Compose 清单。中间件版本与数据主权遵循 ADR-0007；中心/区域数据库与 Kafka 独立，生产跨节点强制数据库 TLS 与 Kafka TLS/SASL（`KAFKA_SECURITY_PROTOCOL=SASL_SSL` + `kafka_tls_ca`/`kafka_sasl_password` Secret）；同机 `all` 内置 Kafka 保留内部隔离明文例外并需风险接受。资源按目标负载实测确定，8 vCPU / 30 GiB 只是本地开发/2,000 终端基线，不构成生产容量承诺。

**推荐与边界**：仅用于单机受限最小规模生产场景；2026-12-23 M2 重新基线后，D 明确为单区域试点默认最小规模生产形态之一（与 K3s E 并列），在 M6 目标主机验收时按 ADR-0010 完成逐环境风险接受；需要高可用、多节点或中大规模时选择 A/B/C（K8s/K3s）。M2 仅完成 D 的生产配置、脚本与本地可验证测试；M6 已于 2026-12-28 项目交付验收通过，目标主机部署与风险接受属交付移交内容。详见 [ADR-0009](adr/0009-compose-single-host.md)、[ADR-0010](adr/0010-minimal-production-modes.md)。

**内部 mTLS 与机器身份（v0.13.1 #403/#404；ADR-0019 拆分扩展）**：`all` 模式控制面内部 mTLS 监听 8443（与 8080 均不映射宿主机端口）；D 拆分中心通过 `INTERNAL_MTLS_BIND:INTERNAL_MTLS_PORT=8443` 端到端 TLS 透传暴露，数据面内部调用必须同时携带 `X-Api-Key` 与 mTLS 客户端证书；生产 Secret 清单为 `internal_mtls_ca`、`internal_control_plane_cert`/`internal_control_plane_key`、`internal_data_plane_cert`/`internal_data_plane_key`、`control_plane_api_key`（`tcgp_ak_` 前缀，默认 180 天轮换）。配置步骤、401/OFFLINE 排查与轮换见 [runbook.md](runbook.md) §4.2.1/§4.3.2 与 §6.5.1、[deploy/compose/prod/secrets.example/README.md](../deploy/compose/prod/secrets.example/README.md)。

### 2.6 形态 E：K3s 单节点最小生产（同节点 all / 跨节点 center|region，ADR-0010/0019）

**定位**：单台 Linux 主机/虚拟机上的单节点 K3s（1.26+）最小生产形态；保留 `--role all` 同节点单集群模式，并新增 `--role center|region` 将控制面与数据面分别部署到独立单节点 K3s 上下文（ADR-0019）。不承诺控制面/应用高可用、跨节点故障切换或横向扩容；必须按 ADR-0010/ADR-0019 完成逐环境风险接受。

**架构**：复用 `deploy/helm/tcgp` 角色部署；`all` 在同节点单集群部署 control-plane/data-plane/frontend；`center` 部署 control-plane/frontend 并以 `internalMtls.hostPort: 8443` 暴露受控 TLS 透传入口（NetworkPolicy 按 `CENTER_ALLOWED_REGION_CIDR` 放行），`region` 部署 data-plane 并配置区域 Ingress HTTPS（`REGION_DATA_HOST`）与设备 Syslog TLS 6514（`DEVICE_CIDR`）；中心/区域使用独立 PostgreSQL/Kafka/Vault/Secret。提供 TLS 入口、Secret 注入、不可变 digest、显式迁移、备份恢复与监控告警。最小生产 values 覆盖层：`deploy/helm/tcgp/values/k3s-single-node-control-plane.yaml`、`k3s-single-node-data-plane.yaml`、`k3s-single-node-frontend.yaml`（单副本、关闭 HPA/PDB/拓扑打散、仅 Syslog TLS 6514、规则 ConfigMap 与 TLS Secret 挂载）。

**脚本与要求**：已提供 `scripts/release/preflight-k3s-single.sh`（静态渲染与单节点只读预检）、`install-k3s-single.sh`（支持 `ROLE=all|center|region`，先预检再 Helm 部署角色 release 并做对应冒烟）、`backup-k3s-single.sh`/`restore-k3s-single.sh`（临时 Pod + 迁移 Secret `FLYWAY_URL` + 独立 `tcgp-db-backup` 管理账号 Secret 备份恢复；该管理账号仅挂载临时 Pod，用于绕过 `FORCE RLS`）。M2 已在本地单节点 k3d staging 复验部署/迁移幂等/重启恢复，并完成备份-恢复演练（[staging-k3s.md](staging-k3s.md) §11、[recovery-drill.md](recovery-drill.md) §4）；外部 KMS/IdP 适配代码按 M2-02 在本地标准组件验证，现场接入与生产 profile 复核、TLS/Secret/不可变 digest、目标主机恢复演练、监控告警与目标硬件容量验证归 M6；数据面 Kafka 客户端已支持 TLS/SASL（SCRAM-SHA-256/512），生产与拆分角色强制 `SASL_SSL` 与 `kafka_tls_ca`/`kafka_sasl_password` Secret。目标主机安装、目标环境恢复演练、容量与风险接受尚未完成，不得宣称 E 已验收。

**内部 mTLS/API Key 装配（#410）**：控制面生产默认要求 `X-Api-Key` + mTLS 客户端证书；Helm Chart 已内置 `internalMtls` 装配，`center-control-plane.yaml` 启用控制面 8443 内部连接器（容器/Service 端口 `internal-mtls`、NetworkPolicy 入站），挂载 `tcgp-control-plane-internal-mtls`（`internal_mtls_ca`、`internal_control_plane_cert`、`internal_control_plane_key`）；`region-data-plane.yaml` 挂载 `tcgp-data-plane-internal-mtls`（`internal_mtls_ca`、`internal_data_plane_cert`、`internal_data_plane_key`、`control_plane_api_key`）并渲染 `CONTROL_PLANE_TLS_*`/`CONTROL_PLANE_API_KEY_FILE` 与内部控制面 URL。形态 E `all` 由 `k3s-single-node-data-plane.yaml` 将 `internalMtls.controlPlaneURL` 指向同命名空间 `https://tcgp-control-plane:8443`；E 跨节点 `region` 通过 `INTERNAL_CONTROL_PLANE_URL` 指向中心 hostPort/L4 8443；A/B/C 与 D/E 拆分必须在区域部署参数显式提供可达的中心内部 mTLS 入口（`https://<host>:8443`，TLS 透传/私网 LB/集群互联），并在中心 `networkPolicy.additionalFrom` 放行区域来源网段 8443/TCP。未配置或不可达时内部调用返回 401（自治对账进入 `OFFLINE`）；详见 [runbook.md](runbook.md) §4.2.2/§4.3.3 与 [values/README.md](../deploy/helm/tcgp/values/README.md)。

**推荐**：E 为单区域试点默认最小规模生产形态之一（与 Compose D 并列），仅在单机/最小规模且接受单点后果时选择，并在 M6 完成逐环境风险接受；需要高可用或中大规模时必须迁移到 A/B/C。详见 [ADR-0010](adr/0010-minimal-production-modes.md) 与 [runbook §4.2 / §6.6.3](runbook.md)。

### 2.7 A/B/C 最小约束对比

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

> 上表是生产/试点目标环境的最小约束，不是本地开发资源要求。本地开发/测试见下一节。A/B/C 共用 `deploy/helm/tcgp`，内部 mTLS/API Key 由 Chart `internalMtls` 配置与专用 Secret 装配（控制面 `tcgp-control-plane-internal-mtls`、数据面 `tcgp-data-plane-internal-mtls`）；跨集群区域须配置可达的中心内部 mTLS 入口 `internalMtls.controlPlaneURL`，并按 [runbook.md](runbook.md) §4.3/§4.2 放行网络与轮换 Secret。

### 2.8 形态 D/E 量级与资源配额建议（项目交付基线）

> 2026-12-28：目标形态已按 ADR-0008/0010 固定——单区域小规模试点默认 Compose 单机 D 或 K3s 单节点 E（接受单机架构性能与冗余缺陷，逐环境风险接受），高可用/中大规模按 ADR-0008 选择 K8s A/B/C。本节量级与资源配额建议由项目基于 [capacity-model-m4.md](capacity-model-m4.md) 与本地实测基线给出，供试点选型、资源申请与采购直接引用，无需使用方另行提供主机规格口径；实际容量公式与参数见 `scripts/release/capacity_model.py`，可按现场终端数与事件速率复核。

| 档位 | 建议承载规模 | CPU / 内存 | 本地磁盘（系统/数据） | 独立备份与归档存储 | 依据与边界 |
|---|---|---|---|---|---|
| 最小验证 / 试运行 | ≤2,000 终端（本地回归口径约 22 EPS） | 8 vCPU / 30 GiB | 100 GiB SSD | 独立加密备份 ≥100 GiB | 已实测：8 vCPU / 30 GiB 单机通过 M1 主链、恢复与 2,000 终端基线 |
| 小规模试点推荐（默认 D/E 目标量级） | ≤10,000 终端；按 M3 合成口径约 16.67 EPS 稳态、3 倍突发 ≤50 EPS | 16 vCPU / 64 GiB | 200 GiB SSD（热数据保留窗口与 20% 余量按容量模型复核） | ≥1 TiB 独立加密备份/WORM 归档存储（按实际 EPS 与保留天数复核） | 已实测 8 vCPU / 30 GiB 通过 10,000 终端短时合成负载；16 vCPU / 64 GiB 为覆盖 24h 稳态、观测栈与安全余量的工程建议（待压测复核） |
| 超出单机量级 | >10,000 终端、稳态事件速率显著高于 10,000 终端合成口径、需 24h 高事件密度 / 50,000 EPS、高可用或多区域 | — | — | — | 按 ADR-0008 选择 K8s A/B/C 形态，容量按 [capacity-model-m4.md](capacity-model-m4.md) 规划 |

- 存储估算示例（10,000 终端、M3 合成口径 16.67 EPS、事件 1 KiB、压缩比 5:1、20% 余量）：日增原始约 1.37 GiB、压缩后约 0.27 GiB；审计热数据 180 天约 0.6 TiB、WORM 归档默认 3 年约 0.36 TiB，另需 PostgreSQL 热数据、Kafka 保留 3 天与独立备份空间，起步按 ≥1 TiB 独立存储规划。事件密度更高时按容量模型重新计算，不得沿用本示例。
- 单机 CPU/内存多为应用与中间件共置：本地 10,000 终端短时基线中 Kafka 峰值约 2 核 / 0.6 GiB、PostgreSQL 约 1 核 / 0.3 GiB、控制面约 1 核 / 0.4 GiB；因此生产试点建议在实测基线上上浮资源并保留余量。
- 达到容量阈值（CPU 持续 >70%、磁盘 >70%、检测 P95 接近 10s、PG 连接 >80%）或需要高可用、多区域、长时高事件密度时必须迁移至 K8s A/B/C；安全、TLS、Secret、审计、RLS、L3 脱敏、不可变 digest、备份恢复与监控告警底线不因档位而降低。

### 2.9 控制面/数据面平面分离与五形态映射

> A–E 是基础设施/交付形态，控制面与数据面“是否同节点”是平面分布；两者必须分开判断。控制面与数据面分离是系统设计原则，五种形态均支持将两平面分布部署运行：**D/E 保留 `--role all` 同节点最小模式**（ADR-0009/0010 兼容），并**新增 `--role center|region` 单区域跨主机/跨单节点 K3s 分布式模式**（ADR-0019）；**A/B/C 为中心控制面+区域数据面跨集群分布式形态**（ADR-0008），支持多区域。完整部署流程、网络/证书/Secret、跨平面验证与迁移替代见 [runbook.md](runbook.md) §4.3 与 §2.6。

| 形态 | 控制面/数据面平面分布 | 单区域跨节点拆分（center/region） | 中间件/多区域 | 结论 |
|---|---|---|---|---|
| A 全托管 | 中心托管 K8s 控制面/门户 + 区域托管 K8s 数据面/算法（跨集群分离） | 支持（A/B/C one-stop center/region） | 中心/区域各自托管中间件；多区域支持 | 分布式形态之一 |
| B 全自建/私有云 | 中心自建 K8s + 区域 K3s/K8s 分离 | 支持 | 中心/区域独立中间件；多区域支持 | 分布式自建形态 |
| C 中心托管 + 区域 K3s（推荐） | 中心托管 K8s + 区域 K3s 分离 | 支持 | 中心托管中间件 + 区域自建/独立中间件；多区域支持 | 默认推荐分布式形态 |
| D Compose 最小生产 | all 同主机同 Compose 项目；center/region 跨主机两个 Compose 栈 | 支持（独立 PostgreSQL/Kafka/Secret/入口/证书） | 拆分角色使用独立中间件；不支持多区域/HA | 单区域分布式最小形态；HA/多区域改选 A/B/C |
| E K3s 单节点最小生产 | all 同节点同命名空间；center/region 两个单节点 K3s 上下文 | 支持（`hostPort:8443` 中心 mTLS + 区域 Ingress） | 外部独立 PG/Kafka；不支持多区域/HA | 单区域分布式最小形态；HA/多区域改选 A/B/C |

- 跨域受控通道：中心→区域 `DATA_PLANE_URL` HTTPS 443；区域→中心内部 mTLS 8443（D 拆分 hostPort TLS 透传、E 拆分 hostPort/L4、A/B/C 私网 LB/TLS 透传，均禁止经终止 TLS 普通 Ingress）；区域→中心 Kafka 9093 TLS/SASL（生产强制 `SASL_SSL`）；禁止中心直连区域数据库/远程 Shell/跨域 L3 明文。
- 拆分模式使用独立中心/区域 PostgreSQL（TLS）、Kafka、Vault key、Secret 与备份路径；D/E 的 `all` 同节点内置中间件与明文 Kafka 仅作为同机隔离例外并需风险接受。
- 同集群共置（A/B/C 同集群）不属于官方生产分布式验证承诺，需单独评审；D/E 拆分仍为单区域、每平面单主机/单节点，不承诺 HA；自动化验证不等同于目标环境验收。

## 3. 开发与测试环境：本地自建资源基线

开发与功能测试默认使用本地自建环境（Docker Compose / 本地 k3d/K3s），不需要托管云或生产级资源。下面区分“项目已实测基线”和“工程建议”，未实测配置不得用于验收结论。

| 使用场景 | 推荐形态 | 资源建议 | 证据与边界 |
|---|---|---|---|
| 轻量编码、单服务或静态检查 | 本地 Docker Compose / 单元测试 | 建议最低 4 vCPU / 8 GiB RAM / 40 GiB 可用磁盘（工程建议，未作为项目验收基线） | 仅适合代码开发与局部联调；不保证全量 Compose/E2E/性能脚本 |
| 完整本地 Compose 主链、E2E、恢复演练、观测 profile | Docker Compose（`deploy/compose/docker-compose.dev.yml`） | **最小推荐基线：8 vCPU / 30 GiB RAM / 100 GiB 可用 SSD**（磁盘容量为建议值） | 8 vCPU / 30 GiB 已实测通过 M1 主链、恢复与 2,000 终端基线（[final-acceptance.md](final-acceptance.md)） |
| 本地单节点 K3s staging（k3d） | 本地 k3d/K3s `tcgp-staging` | **8 vCPU / 30 GiB RAM / 100 GiB 可用 SSD** | 已在 8 vCPU / 30 GiB 单节点验证部署、迁移、NetworkPolicy、四类 smoke 与重启恢复（[staging-k3s.md](staging-k3s.md)）；单节点不等同生产高可用 |
| 本地开发/压测并行或更大规模回归 | 本地 Compose + 独立负载机（如需要） | 建议 16 vCPU / 64 GiB RAM，测试期间独占主机、避免构建/IDE/观测抓取争抢 | 经验建议，未作为项目实测基线；仍不代表目标环境容量 |
| M2-07 本地回归 / M3 / M6 目标环境性能与 SLO | M2-07 本地 Compose；M3 本地或专用测试集群；M6 选定部署形态的目标环境 | M2-07 沿用 8 vCPU / 30 GiB；M3/M6 按本文第 2 节最小约束与容量模型规划 | 必须写清环境与数据边界；本地结果不可替代目标环境证据；目标环境容量/SLO 在 M6 验收 |

本地环境前置软件：Docker Engine/Compose、Go、Java/Maven、Python/uv、Node/pnpm（按模块选装）、kubectl、Helm、k3d（如需本地 K3s）。本地 `demo` profile、测试身份请求头与 fake KMS 只允许出现在本地/测试环境；生产 profile 必须 fail-closed 且关闭测试桩。

## 4. 性能测试推荐

| 层级 | 场景 | 推荐环境 | 说明与边界 |
|---|---|---|---|
| L0 | 开发 smoke / 功能验证 | 8 vCPU / 30 GiB 本地 Compose | 仅验证主链与功能；不作为性能结论 |
| L1 | 本地 2,000 终端真实主链基线 | 8 vCPU / 30 GiB 独占主机 | 已实测：2,000 终端 90 秒窗口（约 22 EPS），检测 P95 224ms、处置 P95 212ms、成功率 1.0；见 [perf-baseline.md](perf-baseline.md) |
| L2 | 本地较大规模/稳定性预演 | 建议 16 vCPU / 64 GiB、独立负载机；数据库/Kafka 尽量分机或独立进程资源 | 工程建议，未实测；不能外推为 NFR-PERF-03 50,000 EPS 或生产容量 |
| L3 | M2-07 本地回归 / M6 目标环境试点容量与 SLO 基线 | M2-07 本地 Compose；M6 选定部署形态的目标环境（默认 D/E，需要高可用时 A/B/C） | M2-07 固化本地 2,000 终端回归基线；M6 在目标环境记录检测 P50/P95/P99、处置回读、API 读时延、错误率、Outbox/Kafka 积压、成功率与资源峰值 |
| L4 | M3 1 万终端 / M4 10 万终端与 50,000 EPS | 目标环境 + 独立负载生成/采集 | 按 M3/M4 规划执行；本地开发机不可替代 |

性能测试注意：本地基线单机同时运行 Prometheus、Kafka、PostgreSQL、服务与负载脚本会相互争抢 CPU/IO；结果必须写清物理机规格、并发窗口、合成数据口径（当前 2,000 个合成终端、Syslog 1,000 + HTTP Pull 1,000、约 22.2 EPS），不得将本地数据写成目标环境或 50,000 EPS 结论。

## 5. 验收映射与当前状态

- **M2-01**：仅验收 A/B/C 与 D/E 的部署配置、预检/安装/备份恢复脚本的本地渲染、静态/模拟测试与本地 k3d 回归；目标主机/集群实际部署、TLS 实际签发、GitOps 与目标环境迁移幂等归 **M6**。
- **M2-05**：验收备份/恢复/重建脚本与本地 Compose/k3d 恢复演练；目标环境 HA 故障切换、RPO/RTO 证据与 D/E 逐环境风险接受归 **M6**。
- **M2-07**：在本地/测试环境固化 2,000 终端试点规模容量与 SLO 回归基线；目标环境容量/SLO 归 **M6**，不以本地基线替代目标环境结论。
- **M6**：已于 2026-12-28 项目交付验收通过（done，代码基线 `main@991428a`、制品基线 v0.11.1，[m6-acceptance.md](m6-acceptance.md)）；单区域试点上线默认采用 Compose D 或 K3s E（按 ADR-0010 完成逐环境风险接受），需要高可用或中大规模时按 A/B/C 最小约束执行；目标环境部署、企业身份/KMS/APM 现场接入、HA/灾备演练、目标环境容量/SLO 与 Go/No-Go 属交付移交内容，由使用方按 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) 执行。
- **M2-03/M2-06/M2-08**：M2 按本地/CI 可验证代码路径与各 Issue 验收；外部 APM/告警通道接入、目标环境发布回滚演练与试点上线 Go/No-Go 归 M6。
- **当前事实**：公共 Chart、镜像与配置基线已具备；本地开发/测试有 M1 + 2,000 终端实测证据；D/E 生产配置与脚本已实现，当前发布基线 v0.13.1（含 #403/#404 内部 mTLS/API Key）；M6 项目交付验收已通过，目标生产环境部署、企业 IdP/KMS/APM 现场接入、HA/灾备与容量原始证据作为交付移交内容。

## 6. 实施边界

- 本文不替代具体基础设施即代码实现；Terraform/云或机房资源按选定形态后续补充，仓库内不提交实际凭证或 `*.tfstate`。
- 支持 A/B/C 与 D/E 不要求同时建设多套环境；同一时间选择一个目标形态完成 M6 单区域试点上线验收即可（默认 D/E 最小规模生产形态，需要高可用或中大规模时选择 A/B/C），其他形态作为已支持选型与后续交付选项。
- 形态 D 已实现生产 Compose 配置、生产 profile、TLS/Secret 模板、内部 mTLS/API Key 配置、静态校验与备份恢复脚本，并有 `scripts/release/test_compose_prod.py` 回归测试；M2 验证本地/静态/模拟可复现的配置与脚本；目标主机端到端启动、恢复演练、容量基线、逐环境风险接受、Vault Transit 目标环境配置与现场联调（M2-02 适配器已实现）及 Kafka TLS/SASL 适配归 M6 交付移交。在目标验收前，不得把开发 Compose 或本地 2,000 终端基线宣称为形态 D 生产可用。
- 形态 E 已实现最小生产 values 覆盖层、预检/安装/备份恢复脚本与静态/模拟测试；M2 已在本地单节点 k3d 完成当前基线部署/迁移幂等复验与备份-恢复演练（[staging-k3s.md](staging-k3s.md) §11、[recovery-drill.md](recovery-drill.md) §4）；目标 K3s 主机端到端安装、TLS 实际签发、目标主机备份恢复演练、容量基线、逐环境风险接受及 Vault Transit 目标环境配置与现场联调（M2-02 适配器已实现）与 Kafka SASL/TLS 适配归 M6 交付移交。
- 任何形态在对应的目标环境完成部署、迁移、TLS/GitOps/运维脚本、密钥、备份回滚、观测证据及（单机形态的）逐环境风险接受前，不得宣称已验收或生产可用。
