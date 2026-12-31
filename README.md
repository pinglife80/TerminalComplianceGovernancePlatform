# 终端合规治理平台（TCGP）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-README-001 |
| 版本 | V1.14 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-31） |
| 发布日期 | 2026-12-31 |
| 关联文档 | docs/playbook.md；docs/runbook.md；docs/user-manual.md；docs/deployment-topologies.md；docs/design/system-design.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-27 | 文档入口补充系统运维管理手册（docs/runbook.md）与系统用户使用手册（docs/user-manual.md） | 开发者 | 文档入口 |
| V1.2 | 2026-12-28 | 手册重构同步：运维手册 V3.0、用户手册 V2.0，新增开发态功能与验证记录入口（docs/dev-verification-records.md），修正历史开发记录引用 | 开发者 | 文档入口 |
| V1.3 | 2026-12-28 | M6 进入 active：目标形态按 ADR-0008/0010 已固定（单区域小规模试点默认 D/E，大规模/高可用 A/B/C）；D/E 量级与资源配额建议见 docs/deployment-topologies.md §2.8；外部生产服务与客户现场参数作为现场移交项，不阻塞开发、验收与交付 | 开发者 | 状态同步 |
| V1.4 | 2026-12-28 | M6-01 合并关闭（PR #361）、M6-02～M6-10 Issue #362～#370 创建，新增 M6 项目内交付基线与复验记录 docs/m6-project-baseline.md；同步 roadmap V3.18 与 milestone-6 V0.8 | 开发者 | 状态同步 |
| V1.5 | 2026-12-28 | M6 项目交付验收通过（done）：新增 docs/m6-acceptance.md（TCGP-M6-ACC-001），明确项目完成/交付条件与客户侧条件边界；同步 roadmap V3.19 与 milestone-6 V0.9 | 开发者 | 状态同步 |
| V1.6 | 2026-12-29 | 文档全量复审同步：当前基线更新为 v0.13.1（`main@65543db`）、迁移 27/38；补充 v0.11.2–v0.13.1 发布与 #403/#404 内部 mTLS/API Key；更新 M5 结论 75/6 与原开放 Issue 关闭状态；补充 D 形态 mTLS/API Key 与 E/A/B/C 边界、死信/样本抽取/规则审批记录与双语词条数 | 开发者 | 状态同步 |
| V1.7 | 2026-12-29 | Helm 形态 E/A/B/C 落地内部 mTLS/API Key 装配（#410）：更新部署形态说明 | 开发者 | 状态同步 |
| V1.8 | 2026-12-29 | 重构 README 为产品/项目入口：突出系统能力、架构、5 种部署形态选型与按角色文档导航，移出开发/验收/发布流水账并保留链接（#415） | 开发者 | 文档入口 |
| V1.9 | 2026-12-30 | 五形态部署入口收敛为 one-stop“部署即验证”：快速开始补充 `tcgp-deploy.sh --init-profile/--explain/--dry-run/--stage all` 与 `verify-deployment.sh`、访问摘要入口；同步 Runbook V4.1 | 开发者 | 文档入口 |
| V1.10 | 2026-12-30 | 同步 Runbook V4.2：补充 D 形态 one-stop 全流程操作卡与 `--init-profile`/Secret 目录准备步骤入口 | 开发者 | 文档入口 |
| V1.11 | 2026-12-30 | 同步 Runbook V4.3：补充控制面与数据面平面分布说明（D/E 同节点最小生产不支持拆分；A/B/C 中心+区域跨集群分布式流程见 §4.6）并更新事实源版本 | 开发者 | 文档入口 |
| V1.12 | 2026-12-30 | 按 ADR-0019 与 Runbook V4.4 更新：五形态均支持控制面/数据面分离部署，D/E 保留 `--role all` 同节点最小模式并新增 `--role center/region` 跨节点拆分；同步 Kafka TLS/SASL 安全基线与文档入口 | 开发者 | 文档入口 |
| V1.13 | 2026-12-31 | 同步 Runbook V4.5：新增本地 Compose 拆分模拟与验证补充文档（TCGP-RB-002）入口 | 开发者 | 文档入口 |
| V1.14 | 2026-12-31 | 同步 Runbook V4.6：五形态部署指南按“模式总览→通用流程→集中部署（D/E）→分布式部署（D/E/A/B/C）”重构，更新部署入口链接 | 开发者 | 文档入口 |

中心治理、区域自治、闭环处置的终端合规治理基础设施：接入网络与安全设备事件，完成终端身份归一、合规检测、风险策略与名单匹配、审批与闭环处置，并以不可篡改审计、多租户/区域隔离和区域断网自治保障数据主权。

- 当前版本：Release **v0.14.0**（`main@8507c0f`，含 Maven Wrapper #413；应用代码基线以 `docs/roadmap.md` 为准）
- 项目等级：**L3**；许可证：内部项目 `UNLICENSED`
- 事实源：[系统设计方案](docs/design/system-design.md) V1.4、[运维管理手册](docs/runbook.md) V4.6、[用户使用手册](docs/user-manual.md) V3.0、[工程指南](docs/playbook.md) V2.4、[`规范/规范索引.md`](规范/规范索引.md)

## 1. 系统能做什么

| 能力域 | 关键能力 | 深入阅读 |
|---|---|---|
| 终端接入与标准化 | Syslog（UDP/TCP/TLS）、HTTP Pull/Webhook、DHCP、DNS、RADIUS、SNMP、NetFlow/IPFIX/sFlow、TACACS+、Prometheus、OpenTelemetry、Influx、Fluentd/Beats 等协议接入；字段归一、限流背压、死信队列与重放、采集任务调度 | [Runbook §5.4](docs/runbook.md#54-接入与数据源) |
| 身份、脱敏与数据主权 | 设备唯一身份、IP/MAC 绑定历史、指纹与冲突治理、L3 字段默认脱敏、查看明文受控授权并写审计；L3 明细只落区域数据库，跨域仅同步摘要/聚合/审计锚点 | [Runbook §5.5](docs/runbook.md#55-标准化身份与-l3-脱敏) |
| 检测、规则与策略 | 结构化规则 DSL、版本/校验/审批/灰度/定时/回滚与区域对账；策略按区域/设备组/优先级/生效窗口下发；规则样例抽取与误报改进闭环 | [Runbook §5.6](docs/runbook.md#56-检测与规则治理)、[§5.7](docs/runbook.md#57-策略与名单) |
| 名单与自动拉黑 | 精确/模式/正则/CIDR 匹配、批量导入与回执、临时放行、应急批量撤销、动态解封、DEK 轮换、到期回收、跨域信封加密 | [Runbook §5.7](docs/runbook.md#57-策略与名单) |
| 处置与审批闭环 | BLOCK/ALLOW/QUARANTINE/RATE_LIMIT/PORT_ISOLATE/VLAN_MOVE 动作模型；`command_id` 幂等、回读校验、补偿回滚、熔断；高风险动作双人复核、生效窗口与自动到期 | [Runbook §5.8](docs/runbook.md#58-处置执行与审批) |
| 告警、审计与报表 | 告警生命周期/升级/通知/维护窗口/抑制；操作与数据审计哈希链、WORM 归档、删除证明、验链与带审批导出；聚合报表与订阅 | [Runbook §5.9–§5.10](docs/runbook.md#59-告警通知与维护窗口)、[用户手册 §4.2](docs/user-manual.md#42-告警研判确认升级解决与关闭) |
| 区域自治与联邦 | 中心不可达时区域按最后已知状态继续运行、离线缓冲；恢复后版本/策略/名单对账与冲突人工确认；联邦查询下推仅返回聚合、不返回明细 | [Runbook §5.12](docs/runbook.md#512-区域自治与对账) |
| 模型治理与门户 | 行为基线训练/推理分离、模型签名、灰度/回滚、漂移监控（异常默认只告警不阻断）；门户 BFF、OIDC 会话、实时事件流、品牌/主题/文案与中英文/时区 | [Runbook §5.11](docs/runbook.md#511-模型治理与行为基线)、[§5.13](docs/runbook.md#513-门户与-bff) |

## 2. 架构概览

| 组件 | 技术栈 | 职责 |
|---|---|---|
| 门户 `frontend/` | React 19 + TypeScript + Ant Design 6 + Vite 8 | 统一门户与 `/api` BFF 代理；OIDC 登录、18 个业务页面、SSE 实时刷新 |
| 控制面 `control-plane/` | Java 17 + Spring Boot 4.2.1（ADR-0018），Maven Wrapper `./mvnw` | 治理 API、门户 BFF、会话与 RBAC、规则/策略/配置/名单/模型/审计、内部 mTLS 8443 |
| 区域数据面 `data-plane/` | Go 1.26 | 采集与标准化、身份/检测、处置执行、自治对账、区域审计、告警与巡检 |
| 算法服务 `algorithm/` | Python 3.11（uv） | 行为基线离线训练与在线推理（可选，默认只告警） |
| 中间件 | PostgreSQL 16 / Kafka 3.7 / Redis 7（可选） | 业务与审计持久化、Outbox/事件投递、名单缓存失效与去重 |
| 部署资产 | Helm Chart、Argo CD、Compose（dev/prod）、K3s 脚本 | 中心/区域角色部署、迁移 Job、预检、备份恢复与发布验证 |

```mermaid
flowchart LR
  U["最终用户 / 运维"] --> FE["门户 frontend"]
  FE --> CP["中心控制面 control-plane"]
  CP --> CPG[("中心 PostgreSQL")]
  CP --> CK[("中心 Kafka")]
  D["终端 / 网络与安全设备"] -->|"Syslog TLS / Pull / Push"| DP["区域数据面 data-plane"]
  DP --> RPG[("区域 PostgreSQL")]
  DP --> RK[("区域 Kafka")]
  DP --> ALG["算法服务 algorithm（可选）"]
  CP -->|"HTTPS + mTLS + X-Api-Key"| DP
  DP -->|"脱敏事件 / 审计锚点"| CK
```

**数据主权边界**：终端 L3 明细只写入区域数据库，中心不直连区域数据库；跨域仅传输脱敏摘要、聚合指标、配置下发与审计锚点。中心治理规则/策略/配置，区域在断网时按本地缓存自治并在恢复后对账。

## 3. 五种部署形态

| 形态 | 定位与适用场景 | 关键前置 | HA / 规模 | 详见 |
|---|---|---|---|---|
| **A 全托管** | 中心与区域均在公有云托管 K8s，希望最快上线、运维最轻、预算可承担 | 托管 K8s 1.26+、托管 PostgreSQL/Kafka/Redis、云 LB/证书、Argo CD、Secret 注入 | 高可用；中大规模 | [Runbook §4.3.4](docs/runbook.md#434-形态-a全托管-k8s-分布式部署) |
| **B 全自建/私有云** | 数据不出机房、私有云或本地机房，具备 K8s 与中间件运维能力 | 中心 ≥3 节点跨故障域、自建 PG 主备 + WAL、Kafka 3 broker、Redis 高可用、镜像仓库/备份/监控 | 高可用；中大规模 | [Runbook §4.3.5](docs/runbook.md#435-形态-b全自建私有云-k8s-分布式部署) |
| **C 中心托管 + 区域 K3s（推荐）** | 中心上云、区域在客户机房/边缘；兼顾中心 HA 与区域低资源、数据不出域 | 中心托管 K8s 跨 3 AZ + 托管中间件；区域 K3s 1–3 节点 + 区域中间件；跨域 mTLS 入口与 Kafka TLS | 中心高可用；区域 1–3 节点 | [Runbook §4.3.6](docs/runbook.md#436-形态-c中心托管--区域-k3s-分布式部署推荐) |
| **D Compose 最小生产** | 无 K8s 的内网/边缘/小规模试点；`all` 单机最小模式，`center/region` 跨主机控制面/数据面分离（ADR-0019） | Docker Engine + Compose v2、固定 IP/DNS、TLS 证书、Vault Transit、独立备份存储、独立 PG/Kafka（拆分）；需逐环境风险接受 | 单区域无 HA；≤10,000 终端（建议 16C/64G，待压测复核） | [Runbook §4.2.1](docs/runbook.md#421-形态-dcompose-单机集中部署)/[§4.3.2](docs/runbook.md#432-形态-dcompose-跨主机分布式部署) |
| **E K3s 单节点最小生产** | 单节点 K3s 小规模试点；`all` 同节点最小模式，`center/region` 跨两个单节点 K3s 上下文分离（ADR-0019） | K3s 1.26+、Ingress 控制器、cert-manager、外部 PostgreSQL/Kafka、Secret/ConfigMap、固定 digest；需风险接受 | 单区域无 HA；≤10,000 终端 | [Runbook §4.2.2](docs/runbook.md#422-形态-e单节点-k3s-集中部署)/[§4.3.3](docs/runbook.md#433-形态-e双单节点-k3s-分布式部署) |

> 选型原则：系统设计原则是控制面与数据面分离，五形态均支持分布部署运行。单区域小规模试点可选 **D 或 E**（默认 `--role all` 同节点最小模式，接受单机冗余不足并完成逐环境风险接受）；需要控制面/数据面跨节点分离时可继续选 **D/E 的 `--role center|region`**（单区域跨主机/跨单节点 K3s，独立 PostgreSQL/Kafka/Secret/证书）；需要高可用、多区域或中大规模时选择 **A/B/C（默认推荐 C）**。生产 A/B/C 与 D/E 拆分统一强制 Kafka TLS/SASL（`SASL_SSL`）与内部 mTLS 8443；准备条件、中心→区域部署顺序、跨平面网络（443/8443/9093）与验证流程见 [Runbook §4.3 分布式部署](docs/runbook.md#43-分布式部署五形态-centerregion)。完整对比、资源配额与目标环境验收边界见 [Runbook §2](docs/runbook.md#2-部署形态选型与运行条件) 与 [docs/deployment-topologies.md](docs/deployment-topologies.md)。

## 4. 快速开始

### 4.1 生产 / 试点部署（one-stop：部署即验证）

按选定形态准备域名/证书、不可变镜像 digest、Secret 与生产规则后，统一通过 `scripts/release/tcgp-deploy.sh` 完成 **准备预检 → 配置 → 部署 → 自动验证 → 访问摘要**：

```bash
# 1) 查看参数含义与生成无密钥 profile（A/B/C 需 --role center/region；D/E 默认 all，拆分用 --role center/region）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region>] --explain
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region>] --init-profile /etc/tcgp/profile.env
chmod 600 /etc/tcgp/profile.env

# 2) 只读预检与命令/清单预览（不修改主机/集群）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region>] --profile /etc/tcgp/profile.env --dry-run

# 3) 一键部署即验证（E/A/B/C 可从受控 Secret 目录幂等注入 Secret/ConfigMap）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --profile /etc/tcgp/profile.env --stage all [--apply-secrets]

# 4) 仅复核/访问摘要（只读，不修改部署）
bash scripts/release/verify-deployment.sh --topology <A|B|C|D|E> [--role <center|region|all>] --profile /etc/tcgp/profile.env
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> --profile /etc/tcgp/profile.env --stage access
```

- 形态 D（Compose）：集中 [§4.2.1](docs/runbook.md#421-形态-dcompose-单机集中部署) / 分布式 [§4.3.2](docs/runbook.md#432-形态-dcompose-跨主机分布式部署)
- 形态 E（K3s 单节点）：集中 [§4.2.2](docs/runbook.md#422-形态-e单节点-k3s-集中部署) / 分布式 [§4.3.3](docs/runbook.md#433-形态-e双单节点-k3s-分布式部署)
- 形态 A/B/C（K8s/K3s 集群 + Argo CD）：A [§4.3.4](docs/runbook.md#434-形态-a全托管-k8s-分布式部署)、B [§4.3.5](docs/runbook.md#435-形态-b全自建私有云-k8s-分布式部署)、C [§4.3.6](docs/runbook.md#436-形态-c中心托管--区域-k3s-分布式部署推荐)
- **集中/分布式模式总览与通用流程：** [Runbook §4.0](docs/runbook.md#40-部署模式总览)、[§4.1](docs/runbook.md#41-通用部署流程与命令模型)；分布式跨平面与迁移见 [§4.3.1](docs/runbook.md#431-分布式通用流程)/[§4.3.7](docs/runbook.md#437-多区域扩展升级回滚轮换退出与迁移)
- 配置模型、参数事实源（`deploy/params/topology-params.json`）、Secret 清单与模板示例：[Runbook §3](docs/runbook.md#3-配置模型模板与-secret)
- 功能开关与依赖速查：[Runbook §5](docs/runbook.md#5-功能配置手册)

> 退出码：`0` 成功（自动化必检项全部 PASS，允许明确列出的 SKIP/MANUAL 待办）、`1` 部署/验证 FAIL、`2` 用法/profile/预检/配置错误。`verify-report.json` 与 `access.txt` 输出到 `.artifacts/deploy/<topology>-<role>-<timestamp>/`；自动化验证通过不等同于目标环境最终验收（备份恢复、容量/SLO、D/E 风险接受与 M6 现场验收仍需人工取证）。

### 4.2 本地开发与联调

```bash
cp .env.example .env
docker compose -f deploy/compose/docker-compose.dev.yml up -d
make verify
```

本地 Compose 默认内置 **Keycloak 测试 IdP**（仅开发/演示，不是生产身份源），访问 `http://localhost:15173` 展示真实 OIDC 登录页。预置演示账号：

| 账号 | 口令 | 平台角色 |
|---|---|---|
| `operator` | `operator123456` | OPERATOR |
| `admin` | `admin123456` | ADMIN |
| `auditor` | `auditor123456` | AUDITOR |
| `viewer` | `viewer123456` | VIEWER |

Keycloak 管理控制台（仅本地）：`http://localhost:18083/admin`（`local-admin` / `keycloak123456`）。测试 IdP 与固定 `amr` 仅用于本地/演示，**禁止用于生产**；生产必须配置企业 OIDC IdP（ADR-0006）。

真实 OIDC 登录/登出 E2E：`bash tests/e2e/oidc-login.sh`。本地缺少 Node/Java 等工具链时 `make verify` 会跳过对应模块，提交前请安装依赖或执行 `make verify-strict`。本地完整主链实测推荐 8 vCPU / 30 GiB RAM / 100 GiB SSD，详见 [docs/deployment-topologies.md](docs/deployment-topologies.md) §3。

## 5. 文档导航

| 读者 | 首选文档 | 其他入口 |
|---|---|---|
| 维护者 / 运维 / 值班 / 发布负责人 | [系统运维管理手册（Runbook）](docs/runbook.md)：系统能力、5 种部署形态、配置模板、功能配置、健康检查、发布回滚、备份恢复、告警与应急 | [部署形态与资源基线](docs/deployment-topologies.md)、[本地 Compose 拆分模拟补充](docs/runbook-local-compose-split-simulation.md)、[运维演练记录](docs/recovery-drill.md)、[本地 K3s staging](docs/staging-k3s.md) |
| 最终用户 / 业务支持 / 平台管理员 | [系统用户使用手册](docs/user-manual.md)：按角色与任务场景操作门户 18 个页面 | [Runbook 应急操作](docs/runbook.md#75-应急操作)（仅运维） |
| 开发者 / 贡献者 | [开发约定](CONTRIBUTING.md)、[工程指南（playbook）](docs/playbook.md)、[系统设计方案](docs/design/system-design.md)、[ADR 目录](docs/adr/) | [任务执行契约](AGENTS.md)、[规范索引](规范/规范索引.md) |
| 发布与验收追溯 | [路线图](docs/roadmap.md)、[开发态功能与验证记录](docs/dev-verification-records.md)、[M6 交付验收报告](docs/m6-acceptance.md) | [M5 符合性验收](docs/m5-acceptance.md)、[M4](docs/m4-acceptance.md)/[M3](docs/m3-acceptance.md)/[M2](docs/m2-acceptance.md)/[M1](docs/final-acceptance.md) 验收报告 |
| 部署资产与模板 | [Helm values 说明](deploy/helm/tcgp/values/README.md)、[Argo CD 清单说明](deploy/argocd/README.md)、[Compose 生产模板](deploy/compose/prod/secrets.example/README.md) | [Runbook §3.2 模板索引](docs/runbook.md#32-配置文件与模板索引)、[附录 E 模板示例](docs/runbook.md#附录-e-配置文件模板示例) |

## 6. 目录地图

| 路径 | 作用 |
|---|---|
| `frontend/` | React 19 门户与 BFF 调用方 |
| `control-plane/` | Java 17 + Spring Boot 4.2.1 控制面（含 Maven Wrapper `./mvnw`） |
| `data-plane/` | Go 1.26 区域数据面 |
| `algorithm/` | Python 3.11 行为基线算法服务 |
| `contracts/` | OpenAPI / Proto / 事件 Schema 唯一契约源 |
| `deploy/compose/` | 本地开发 Compose 与形态 D 生产 Compose/配置模板 |
| `deploy/helm/tcgp/` | 中心/区域/门户/算法通用 Helm Chart 与 values 分层 |
| `deploy/argocd/` | GitOps 中心/区域 Application 模板 |
| `deploy/observability/` | Prometheus/Alertmanager/Grafana 配置与 SLO 看板 |
| `scripts/release/` | 预检、部署、备份恢复、发布校验、演练与容量脚本 |
| `tests/` | E2E、性能、混沌、安全与 Web 回归 |
| `docs/` | 设计基线、ADR、Runbook、用户手册、验证记录与里程碑 |
| `assets/` | 脱敏截图与文档核验证据 |
| `规范/` | 11 份工程规范与索引 |

## 7. 当前状态与版本

| 项 | 当前值 |
|---|---|
| 当前 Release | v0.14.0（`main@8507c0f`，含 #413 Maven Wrapper 与 CI 缓存；以 `docs/roadmap.md` 最新记录为准） |
| 应用代码验证基线 | v0.14.0 发布前基线；迁移控制面 27 / 数据面 38；契约 26 OpenAPI / 3 Proto / 2 Event |
| 交付与验收 | M1 冻结、M2 验收通过、M3/M4 开发态收口、M5 开发/测试环境符合性验收收口（75 条符合 / 6 条部分符合：5 条 M6 外部依赖 + FR-ING-06 受控边界）、M6 项目交付验收通过（[报告](docs/m6-acceptance.md)） |
| 当前开放 Issue | 0（历史 Issue 与交付移交边界见 [roadmap](docs/roadmap.md) 与 [m3-target-env-execution-pack](docs/m3-target-env-execution-pack.md)） |
| 交付边界 | 目标生产环境部署、企业 IdP/KMS/APM 现场接入、HA/灾备演练与容量 SLO 原始证据属于客户侧交付移交内容；本地/测试结果不替代目标环境验收 |

## 8. 配置与安全基线

- 禁止在仓库、Issue、日志、镜像或配置模板中写入真实凭证、生产地址与 L3 数据；密钥/证书通过 Secret 挂载或外部 KMS/Vault 注入。
- 生产镜像必须使用 `release-digests.txt` 中的不可变 `sha256:` digest，禁止 `latest` 与静默回退 tag。
- 生产 profile 关闭测试身份请求头与 demo/fake KMS（fail-closed）；启用企业 OIDC，内部调用使用 mTLS + `X-Api-Key`。
- 默认 L3 脱敏；查看明文需授权并写审计；审计链、归档与导出遵循留痕与审批要求。
- 完整配置项、Secret 清单、按形态模板与功能开关见 [Runbook §3](docs/runbook.md#3-配置模型模板与-secret)、[§5](docs/runbook.md#5-功能配置手册) 与 [附录 D/E](docs/runbook.md#附录-d-环境变量与配置参考)。

## 9. 许可证与联系

内部项目，`UNLICENSED`。未经授权禁止使用、复制或分发。问题通过 GitHub Issue 提交。
