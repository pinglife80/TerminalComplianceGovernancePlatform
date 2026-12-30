# ADR-0009 新增 Compose 单机受限部署形态（D）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0009 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 系统设计方案 V1.4 第 12 章；ADR-0005、ADR-0007、ADR-0008 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-30） |
| 发布日期 | 2026-12-30 |
| 关联文档 | [#181](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/181)、[#179](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/179)；生产 Compose 实现工作包待拆分 |
| 决策者 | 项目负责人 |
| 关联 Issue | [#181](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/181)、[#179](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/179)；生产 Compose 实现工作包待拆分 |
| 实施状态 | 2026-12-23：已实现生产 Compose 配置、生产 profile、TLS/Secret 模板、校验与备份恢复脚本（`deploy/compose/prod/`、`scripts/release/validate-compose-prod.sh`、`backup-compose.sh`、`restore-compose.sh`）；M2 验证本地/静态/模拟可复现配置与脚本；目标主机启动/恢复/容量验收、#182 外部 KMS 现场适配与 Kafka SASL/TLS 适配归 M6 |
| 修订记录 | 2026-12-23：[ADR-0010](0010-minimal-production-modes.md) 将形态 D 纳入最小规模生产层级，定义与 K3s 单节点 E 共用的最低生产要求、单机风险后果及逐环境风险接受流程；同日按 M2 重新基线，D 明确为单区域试点默认最小规模生产形态之一，原 M2-01/M2-05 目标环境验收迁移至 M6，M2 仅验证本地/标准组件可复现的配置与代码路径 |
| 状态说明 | accepted（2026-12-23 确认） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-30 | 按 ADR-0019 修订：保留本 ADR 单机/单节点 all 最小生产边界，新增 D/E center/region 跨节点分布式模式与 Kafka TLS/SASL 安全基线；文档/脚本/测试同步 | 架构组 | 部署架构 |

## 背景

ADR-0008 已支持 A/B/C 三种基于 Kubernetes/K3s 的真实部署形态，并明确开发/测试默认使用本地自建 Docker Compose。但当前 Compose 配置 [docker-compose.dev.yml](../../deploy/compose/docker-compose.dev.yml) 是开发配置，包含 `demo` Profile、固定开发密码、内置 Keycloak 测试 IdP（仅开发演示 OIDC 登录，固定演示账号与 `amr`）、测试覆盖层的测试身份请求头、`L3_FAKE_KMS_*` 与明文 Kafka，不能直接用于生产，也不具备 K8s 的高可用、NetworkPolicy、PDB/HPA、GitOps 能力。

部分小型/边缘/内网场景只有单台服务器，无法提供 K8s 集群，也不希望承担生产级 K8s/托管资源成本。项目需要为这类场景定义一种**明确受限的单机 Compose 部署形态**，同时避免：

- 把开发 Compose 误当成生产配置；
- 把单机部署宣传为高可用或跨故障域能力；
- 为了支持 Compose 而降低 M2-01/M2-05 的原有验收标准。

## 选项

| 选项 | 描述 | 评价 |
|---|---|---|
| 1 | Compose 只用于开发/测试 | 最安全、维护面最小，但无法支持只有单台服务器的受限小规模场景 |
| 2 | 把 Compose 作为与 K8s 等价的高可用生产形态 | 单机无法提供多节点/跨故障域高可用，也无法复用 NetworkPolicy/PDB/HPA/Argo CD 证据，容易过度承诺 |
| 3 | 新增 Compose 单机受限部署形态 D，明确适用边界、最小约束和不宣称的能力 | 覆盖单机受限场景，同时与 A/B/C 高可用形态和开发 Compose 清晰隔离 |

## 决策

采用选项 3，新增 **形态 D：Compose 单机受限部署**。

### 1. 定位与适用场景

- 形态 D 是**单机受限部署**，用于只有单台服务器、无 Kubernetes 集群、规模较小或处于内网/边缘的受控场景；也可用于开发/测试之外的单机预演。
- D 不是默认生产形态。多节点、高可用、中大规模、多区域、需要 GitOps/NetworkPolicy/HPA/PDB 的场景应选择 A/B/C（K8s/K3s）。
- 形态 D 不承诺以下能力：
  - 应用层高可用与单主机故障自动切换；
  - 跨可用区/跨故障域打散；
  - Kubernetes NetworkPolicy、HPA/PDB、Argo CD 自动同步；
  - 多区域部署、区域 72 小时自治（归 M3）和大规模容量目标；
  - 在不做正式风险接受的情况下达到中心 RPO ≤ 5min / RTO ≤ 30min 的高可用目标。
- 形态 D 的适用规模、承载终端数和性能上限必须由目标硬件压测确认；已知的本地 8 vCPU / 30 GiB、2,000 终端/约 22 EPS 基线只证明开发/功能链路，不构成生产容量承诺。

### 2. 与开发 Compose 的隔离

- 开发/测试继续使用 `deploy/compose/docker-compose.dev.yml`，允许 `demo` Profile、本地 Keycloak 测试 IdP（默认 OIDC 登录）、测试覆盖层受信任测试身份头与隔离的 fake KMS；测试 IdP 与演示凭据禁止用于生产。
- 生产形态 D 必须使用独立的生产 Compose 文件与配置（`deploy/compose/docker-compose.prod.yml` 与 `deploy/compose/prod/`），不得复用开发文件中的默认密码、`DEMO_MODE=true`、`L3_FAKE_KMS_*` 或公开映射到宿主机的明文 Kafka 端口；Kafka 仅在 Compose 内部网络运行，当前客户端未支持 SASL/TLS，若要求端到端 Kafka TLS/SASL 应选择 A/B/C 或后续适配。
- 两种 Compose 配置必须同步文档说明，禁止把开发 Compose 执行结果写成形态 D 生产验收证据。

### 3. 形态 D 最小约束

以下约束是形态 D 可进入受控生产使用的最低要求，后续实现工作包必须逐项落地并留证据：

- **主机与基础环境**：独立 Linux 主机，Docker Engine + Compose v2；固定 IP/内部 DNS、NTP、防火墙默认拒绝、必要的磁盘与日志空间；建议配备 UPS/独立备份存储。生产 D 建议起点为 16 vCPU / 64 GiB 与独立 SSD，但该配置需按目标负载实测确认，未实测前不得作为容量承诺。
- **镜像与制品**：使用目标 registry 或离线导入的不可变 `sha256:` digest，禁止 `latest`；镜像来源、SBOM、签名与漏洞门禁沿用 M2-06 #186 要求；升级和回滚按 digest 执行。
- **生产 profile**：关闭 demo、`DEMO_MODE` 与测试身份请求头（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`）；生产 profile 禁止 `L3_FAKE_KMS_*`，依赖 #182 外部 KMS/Vault 适配；真实身份按 #182 接入 OIDC/AD 或明确 fail-closed。
- **中间件**：PostgreSQL 16、Kafka 3.7、Redis 7，版本与数据主权约束遵循 ADR-0007；优先连接外部托管或独立主机的高可用中间件。若与平台同机部署单副本中间件，必须在验收记录中明确单点风险、备份方案与可接受的 RPO/RTO。
- **TLS 与入口**：使用 Nginx/Traefik/Caddy 或现有内网负载均衡终止 TLS；真实域名/内部域名与证书续期可用；HTTP 仅跳转 HTTPS；管理、指标和数据库端口不直接暴露公网。
- **Secret 注入**：数据库、Kafka、HMAC、pepper、OIDC client secret、KMS 凭证等通过 Docker secrets、Vault 注入文件或受限权限挂载文件提供；禁止写入 Git、镜像、Compose 默认值或日志；提供不含真实值的 `.env.production.example` 占位模板。
- **迁移与升级**：Flyway 迁移作为显式一次性步骤执行，仅允许向前兼容迁移；验证首次部署、重复部署与重复迁移幂等；回滚使用备份恢复或兼容性补丁，不执行破坏性 down。
- **备份与恢复**：提供数据库全量/WAL 备份、Kafka/Redis 必要数据备份（如适用）、异地/独立存储、恢复与重建步骤，并在目标主机完成一次恢复演练；RPO/RTO 未验证前不得宣称达标。
- **运行保障**：健康检查、重启策略、资源限制、日志轮转与保留、磁盘/内存/证书/备份告警、Prometheus 指标抓取与外部告警通道；提供升级、回滚、备份恢复与故障处置 runbook。
- **安全与合规**：保留租户/区域隔离、L3 脱敏、审计哈希链、RLS、幂等与审批门禁，不因改用 Compose 而降低；执行镜像与密钥扫描、依赖审查和高危漏洞门禁。

### 4. 验收与 M2 口径

- 形态 D 的验收证据至少包括：生产 Compose 配置静态校验、生产 profile 无测试桩断言、主链 smoke、迁移幂等、重复部署、重启恢复、备份/恢复演练、TLS/证书验证、RLS/审计/L3 反例、目标硬件性能与容量记录。
- 2026-12-23 M2 重新基线后，形态 D 明确为单区域试点默认最小规模生产形态之一（与 K3s E 并列），在 M6 目标主机验收时必须按 ADR-0010 完成逐环境风险接受、单主机风险与 RPO/RTO 边界记录；M2 仅验证生产 Compose 配置、脚本与本地静态/模拟回归，不再承担目标环境验收与试点上线 Go/No-Go。需要高可用或中大规模时仍按 ADR-0008 的 A/B/C 执行。
- 形态 D 通过验收后，只能在其定义的“单机受限部署”范围内宣称支持，不能外推为高可用、多节点或中大规模已支持。

### 5. 后续工作包（本次 ADR 不实现）

1. 新增生产 Compose 清单与无秘密占位配置，明确生产 profile、依赖、健康检查、资源限制与持久化卷；
2. 增加反向代理/TLS、Secret 挂载、备份/恢复、升级/回滚脚本与 runbook 操作步骤；
3. 增加配置静态校验、生产 profile 断言、迁移幂等、备份恢复、TLS、RLS/审计/L3 与 smoke 测试并接入 CI；
4. 在目标硬件上完成容量与 SLO 基线，记录环境、数据规模、验证边界和不能外推的结论；
5. 更新 `docs/deployment-topologies.md` 的 A/B/C 对比、`docs/decision-list.md`、M2 清单与 #179 跟踪口径，确保 D 与 A/B/C 的验收边界清晰。

## 后果

**正面**

- 为无 K8s 集群的单机/小规模场景提供明确的受支持路径，降低部署成本。
- 明确区分开发 Compose、单机受限生产 Compose 与 K8s/K3s 高可用形态，避免误用开发配置或过度宣称高可用。
- 复用现有镜像、契约、RLS/审计/脱敏约束与业务代码，不新增第二套应用实现。

**负面与缓解**

- 增加一套生产 Compose 配置与运维文档维护成本：通过独立生产文件、自动化静态检查与明确工作包控制漂移。
- 单主机存在应用层和数据层单点风险：通过正式风险接受、外部化中间件、备份恢复演练和不可外推的边界说明缓解。
- 仍需要 K8s 与 Compose 两套运维知识：生产默认推荐 A/B/C；D 只作为受限补充形态，并保持一键可迁移到 K8s 的镜像与配置契约。

## 参考

- [ADR-0008](0008-deployment-topologies.md)
- [ADR-0005](0005-deployment-topology.md)
- [ADR-0007](0007-middleware-selection.md)
- [deployment-topologies.md](../deployment-topologies.md)
- [deploy/compose/docker-compose.dev.yml](../../deploy/compose/docker-compose.dev.yml)
- [runbook.md](../runbook.md)
