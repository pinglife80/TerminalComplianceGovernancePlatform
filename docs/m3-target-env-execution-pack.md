# M6 生产级验收目标环境执行包

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M3-EXEC-001 |
| 版本 | V1.8 |
| 状态 | 已发布 |
| 适用基线 | 当前应用代码基线 Release v0.13.1（`main@65543db`）；历史基线 `main@d84b14f`（v0.10.0）后的 2026-12-26 复审整改工作区；M3 开发态已收口 `dev-done`（历史代码基线 `main@2f324b0`），M4/M5 已 dev-done（v0.9.0/v0.10.0），M6 已于 2026-12-28 项目交付验收 done（`main@991428a`、v0.11.1）；开发态验收证据见 [m3-acceptance.md](m3-acceptance.md)、[m5-acceptance.md](m5-acceptance.md) 与 [perf-m3-baseline.md](perf-m3-baseline.md)；目标环境执行前须重新确认本次发布 SHA/不可变镜像 digest |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 适用阶段 | M6 生产级指标与目标环境验收（不计入 M3 验收，权威工作包与验收方向见 [milestone-6-issues.md](milestone-6-issues.md)）；M6 已于 2026-12-28 项目交付验收通过（done，[m6-acceptance.md](m6-acceptance.md)），本执行包用于客户侧现场移交执行；M3 开发态已收口为 `dev-done`，不构成生产验收通过声明 |
| 使用方式 | 按 §2 逐项执行，每项完成须填写 owner、执行日期、变更单号、证据路径与结论；未附目标环境原始证据的条目不得在 M6 统一验收中计为完成 |
| 不做范围 | 不替代本地/替身验证；不降低系统设计 §10.3、§12、NFR 与数据主权门槛；不允许把本地 WORM 替身、协议模拟器、Compose 短时基线或 PostgreSQL 重启写成目标环境完成 |
| 版本说明 | V1.8（2026-12-29 文档全量复审：适用基线更新为 Release v0.13.1（`main@65543db`），补充 M6 项目交付验收 done 与现场移交执行定位；V1.7 已按项目边界收口原 Issue #269/#270/#271/#307/#319 并记录移交出处） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.5 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.6 | 2026-12-28 | M6-01 项目交付物：新增 §1.4 单机 D/E 逐环境风险接受记录模板（ADR-0010 §5）、§1.5 目标环境现场接入与移交清单、§1.6 目标环境验收证据模板；同步 [deployment-topologies.md](deployment-topologies.md) §2.8 量级与资源配额建议 | 开发者 | 验收模板 |
| V1.7 | 2026-12-29 | 按项目边界收口原 Issue #269/#270/#271/#307/#319：§1.5 补充数据库主备与灾备移交行、各移交项关联 Issue 与边界收口映射表，作为统一关闭后的移交出处 | 开发者 | 现场移交 |
| V1.8 | 2026-12-29 | 文档全量复审：适用基线更新为 Release v0.13.1（`main@65543db`）与 M6 项目交付验收 done；明确本执行包用于客户侧现场移交执行 | 开发者 | 文档治理 |

## 1. 通用前置与证据规范

### 1.1 执行前冻结检查

- [ ] 目标环境形态已确认（A/B/C 或 D/E，见 [deployment-topologies.md](deployment-topologies.md)）并记录目标主机/集群、命名空间、网络与配额。
- [ ] 代码基线已冻结：`git rev-parse HEAD` 与批准发布的 SHA/tag 一致，`git status --porcelain` 为空；制品使用不可变 digest，禁止 `latest`。
- [ ] 目标环境配置禁止复用本地演示值：`SPRING_PROFILES_ACTIVE` 不包含 `demo`，`DEMO_MODE=false`，`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`；Secret/密钥/Token 全部通过 Secret 或 Vault 注入，不写入命令记录、日志或仓库。
- [ ] 变更窗口、变更单号、通知对象、回滚决策人与负责人已登记；规则/配置发布在演练前冻结。
- [ ] 目标环境入口可达：控制面 `GET /api/v1/health`、数据面 `GET /api/v1/health`、前端页面与代理 `/api/v1/auth/session` 返回预期状态；`GET /api/v1/audit:verify` 基线 `valid=true`。
- [ ] 目标中间件与外部资源可用：每区域独立 PostgreSQL 16（非超级用户应用账号且 `NOBYPASSRLS`、FORCE RLS）、Kafka、目标对象存储/WORM、企业 IdP/KMS、NAC/网络设备测试网段与变更回滚方案。

推荐预检命令（按目标形态选择）：

```bash
# 1) 本地/CI 基线复现（最近一次开发态总门禁 + 文档/契约/迁移）
make verify-strict
python3 scripts/check_docs.py
python3 scripts/contract_check.py --strict
bash scripts/release/test-migrations.sh

# 2) 目标形态静态预检（按实际形态选一项，不修改集群）
# 形态 E（K3s 单节点）：
CONTROL_DIGEST=sha256:<64位> DATA_DIGEST=sha256:<64位> \
FRONTEND_DIGEST=sha256:<64位> FLYWAY_DIGEST=sha256:<64位> \
DEVICE_CIDR=192.0.2.0/24 CHECK_CLUSTER=0 bash scripts/release/preflight-k3s-single.sh
# 形态 D（Compose 单机）：按 runbook §3.8 使用 deploy/compose/prod/compose.env 校验
bash scripts/release/validate-compose-prod.sh

# 3) 目标集群只读检查（Kubernetes 形态）
kubectl --context <context> -n <namespace> get nodes,pods,svc,jobs
```

### 1.2 证据目录约定

每次目标环境执行建立独立目录（不入库，按组织归档要求保存）：

```text
.artifacts/m3-target-env/<UTC时间戳>-<环境名>/
  environment.txt          # 目标形态、集群/主机、节点规格、网络、中间件版本、镜像 digest、代码 SHA
  preflight.log            # 通用预检命令输出
  T1-3region/              # 专项 T1 日志、kubectl/helm 输出、403 反例、回滚记录
  T2-soak-24h/             # 性能脚本原始产物（perf-report.md、perf-summary.json、git-info.txt 等）
  T3-offline-72h/          # 断网时间线、自治状态轮询、对账与告警记录、审计链校验输出
  T4-db-failover/          # 切换时间线、RPO/RTO、连接池恢复与数据一致性输出
  T5-chaos-k8s/            # Chaos Mesh/NetworkPolicy 注入 YAML 与断言日志
  T6-worm/                 # 桶配置、归档/校验/锚定输出、删除审批与删除证明清单
  T7-nac/                  # 准入事件、CoA/DHCP 回读日志、现场记录与审计链
  T8-kms/                  # Vault/KMS 密钥域映射、轮换与历史读取记录（脱敏）
  T9-oidc/                 # IdP 联调配置摘要、组映射、MFA/会话策略与豁免评审记录
  T10-release/             # release-check、Trivy、SBOM/签名/digest、审批记录
```

### 1.3 逐项执行登记表

| 编号 | 专项 | Owner | 计划窗口/变更单 | 证据路径 | 状态 | 结论/日期 |
|---|---|---|---|---|---|---|
| T1 | 真实 3 区域部署、路由/鉴权/隔离与回滚 | 待指派 | 待定 | `T1-3region/` | 待执行 |  |
| T2 | 10,000 终端 24 小时稳态与 3 倍突发 | 待指派 | 待定 | `T2-soak-24h/` | 待执行 |  |
| T3 | 区域断网 ≥72 小时现场演练 | 待指派 | 待定 | `T3-offline-72h/` | 待执行 |  |
| T4 | 真实主备数据库切换与 RPO/RTO | 待指派 | 待定 | `T4-db-failover/` | 待执行 |  |
| T5 | 目标 K8s 网络隔离/Chaos Mesh | 待指派 | 待定 | `T5-chaos-k8s/` | 待执行 |  |
| T6 | 真实对象存储/WORM 桶 | 待指派 | 待定 | `T6-worm/` | 待执行 |  |
| T7 | 现网 NAC/RADIUS/DHCP/802.1X | 待指派 | 待定 | `T7-nac/` | 待执行 |  |
| T8 | 目标 Vault/KMS 与名单多 KEK | 待指派 | 待定 | `T8-kms/` | 待执行 |  |
| T9 | 企业 OIDC IdP 联调与豁免评审 | 待指派 | 待定 | `T9-oidc/` | 待执行 |  |
| T10 | 安全与发布门禁（Trivy/SBOM/签名） | 待指派 | 待定 | `T10-release/` | 待执行 |  |

### 1.4 单机形态 D/E 逐环境风险接受记录模板（ADR-0010 §5）

> 适用范围：采用 Compose D 或 K3s E 的生产/试点环境投入运行前，由项目负责人/授权责任人按本模板签署归档（不入库敏感信息，主机/IP 使用脱敏编号）。量级与资源配额建议见 [deployment-topologies.md](deployment-topologies.md) §2.8；现场执行时按实际主机填写并附证据路径。

```text
风险接受记录编号：RA-YYYY-NNN        部署形态：D（Compose 单机）/ E（K3s 单节点）
1. 范围
   环境/主机/IP：____________（脱敏编号）  租户/区域：____________
   版本与不可变镜像 digest：control-plane=sha256:____ data-plane=sha256:____ frontend=sha256:____ flyway=sha256:____
   数据敏感级别：____________
2. 硬件与容量
   主机规格：__ vCPU / __ GiB RAM / __ GiB 本地盘；备份/WORM 存储：__ GiB（独立存储）
   目标规模：__ 终端 / 稳态 __ EPS / 突发 __ EPS；压测结论与容量上限：____________
3. 风险与后果确认（对照 ADR-0010 §4 逐项勾选）
   [ ] 单台主机故障   [ ] 单副本 PostgreSQL/Kafka 故障   [ ] 备份时间点后数据丢失
   [ ] 维护/升级停机窗口   [ ] 容量与性能上限   [ ] 网络与安全隔离
   [ ] Kafka 无 SASL/TLS 传输边界   [ ] 外部 KMS/IdP 不可用 fail-closed   [ ] 单机/单区域无多区域能力
   可接受 RPO：____  可接受 RTO：____  停机窗口：____  数据丢失容忍度：____
4. 补偿措施
   TLS/证书：____  Secret 注入方式：____  外部 KMS/IdP：____
   备份存储与最近恢复演练：____  监控告警：____  宿主机防火墙/端口暴露：____
   重建/升级/回滚手册：____  值班责任人：____
5. 验收证据（附路径/URL）
   生产 profile 静态校验：____  迁移幂等：____  重启恢复：____  备份恢复演练：____
   TLS/RLS/L3/审计反例：____  目标硬件性能记录：____
6. 审批与期限
   风险接受人/日期：____  复审周期：____  复审触发条件（规模增长/合规变化/依赖变更/故障复盘）：____
7. 升级触发
   容量/可用性/SLA 阈值：____  迁移到 K8s A/B/C 的计划与责任人：____
签字：风险接受人 ____  技术负责人 ____  日期：YYYY-MM-DD
```

### 1.5 目标环境现场接入与移交清单

> 2026-12-28 口径：项目内已完成可执行交付与验证（标准组件/协议契约/测试替身/合成负载），下表“现场输入/接入项”属现场移交项，不阻塞项目开发、验收与交付；使用方在现场按移交清单完成接入并留存原始证据。

| 类别 | 现场输入/接入项 | 项目内已交付与可验证基线 | 使用方现场需提供/确认 | 移交验收物 | 禁止口径 |
|---|---|---|---|---|---|
| 目标主机/集群 | D/E 单机主机或 A/B/C K8s 集群、命名空间/网络/配额、变更窗口与 owner（#271） | D/E 量级与资源配额建议（[deployment-topologies.md](deployment-topologies.md) §2.8）、生产配置/minimal values、预检/安装/备份恢复脚本与本地 k3d/Compose 验证 | 目标主机或集群访问方式、节点规格、域名/TLS 证书、变更窗口、回滚决策人、T1～T10 Owner/输入/窗口登记 | `environment.txt`、预检/部署/迁移幂等/回滚记录、逐环境风险接受记录（§1.4） | 不得以本地 8 vCPU/30 GiB 或本地 staging 替代目标环境证据 |
| 数据库主备与灾备 | PostgreSQL 主备切换/故障转移与嵌套超时恢复复验（#270） | 连接池 `validation-timeout=1000ms`、归档/校验独立长超时客户端、本地重启/混沌演练断言与脚本 | 目标主备拓扑、切换窗口与回滚决策人、RPO/RTO 口径 | 主备切换/故障转移原始日志、连接池恢复、嵌套超时、Outbox/告警恢复与 RPO/RTO 记录（T4） | 不得以本地 PostgreSQL 重启或单机替身计为真实主备切换完成 |
| 身份 IdP/AD | 企业 OIDC/AD 联调、组映射、MFA/会话策略、break-glass | OIDC/break-glass 代码路径、本地 Keycloak 测试 IdP 真实登录 E2E、生产 profile 禁桩断言（ADR-0006/0011） | 企业 IdP 测试租户、客户端配置、组映射与 MFA/会话策略、管理员联系人 | IdP 联调记录、401/403 fail-closed 验证、组映射豁免评审记录 | 不得以测试 IdP、测试身份请求头或 dev-headers 计为生产验收 |
| KMS/Vault | 外部 KMS/Vault 现场接入、L3 与名单多 KEK、密钥域、轮换与故障演练 | Vault Transit 适配器、HMAC 盐 KDF 派生与双写轮换、fake KMS fail-closed 断言与契约测试 | Vault 地址/策略/token Secret、KEK/密钥域映射、轮换窗口 | 密钥域映射、轮换/历史读取/故障 fail-closed 演练记录（脱敏） | 不得以 fake KMS、单元测试或本地 Vault 计为现场完成 |
| 可观测/APM/告警 | APM、指标/日志/追踪、ServiceMonitor、外部告警与通知渠道、SLO | 指标/结构化日志/追踪/ServiceMonitor/告警规则与降级、SSE 实时推送与本地演练 | APM/告警通道选型与凭证、值班接收人、SMTP/IM/Webhook 渠道 | 告警演练记录、SLO 看板（脱敏）、通知到达凭证 | 不得以本地 `.log`/内存通道或配置模板计为生产通道 |
| WORM/对象存储 | 真实对象存储/WORM 桶（Object Lock/保留策略） | 冷热分层归档、文件系统 WORM 替身、对象校验、每日根哈希锚定、到期删除审批与删除证明 | 桶地址/保留策略/访问凭证、留存与跨境合规评审材料 | 归档/校验/锚定/删除审批与删除证明、留存合规评审记录 | 不得以本地 `.worm` 替身或默认可绕过配置计为合规 |
| 现网 NAC/RADIUS/DHCP/802.1X | 现网准入设备与测试网段 | 准入协议模拟器、live NAC 适配、审批/生效窗口/幂等/补偿/回读与审计链 | 现网 RADIUS/DHCP/802.1X 环境与账号、隔离 VLAN、变更窗口与回滚方案 | 准入联调、CoA/Disconnect/DHCP 强制、回读/回滚与审计链记录 | 不得以模拟器、协议替身或测试 UDP 报文计为现网完成 |
| 多厂商设备 | 多厂商真机与实验网段（#319） | VRP 装配与适配器扩展点、模拟器回归用例 | 设备型号/固件、实验网段、变更授权 | 真机适配/回读/回滚与审计记录 | 不得以模拟器或单测计为多厂商完成 |
| 容量与负载 | 目标硬件/网络、24h 稳态与 3 倍突发窗口、脱敏或合成数据口径（#269、#307） | 容量模型、合成负载脚本、本地 10,000 终端短时基线、有界队列/压力限频告警与指标 | 目标硬件与环境、负载窗口与审批配置、Syslog 队列容量与阈值复验口径 | T2/T5 原始曲线、P50/P95/P99、错误率、积压与资源曲线、Syslog 队列容量/丢弃数/告警阈值复验 | 不得以本地单机短时结果计为目标环境容量达标 |
| 发布与门禁 | 目标版本 tag/SHA、目标 registry、审批人 | 发布工作流、Trivy/SBOM/签名/digest/prod 审批/verify-release/vulnerability-sla 已在 v0.9.0 实际执行 | 目标版本发布计划、审批人、目标 registry 凭证（由受控流程管理） | T10 `make release-check TAG=...`、SBOM/签名/digest 清单、审批与 run URL | 禁止 latest、明文密钥、跳过门禁或无审批发布 |

> **2026-12-29 项目边界收口**：原跟踪 Issue #269/#270/#271/#307/#319 不属于项目任务、不进入项目 backlog、不阻塞项目完成与交付，已统一关闭；其遗留现场工作继续由本节现场移交清单跟踪，关闭与移交出处映射如下。项目完成/交付条件与客户侧条件边界见 [m6-acceptance.md](m6-acceptance.md) §1/§7/§8。

| 已关闭 Issue | 原主题 | 继续跟踪的现场移交项（§1.5） | 关闭依据与移交出处 |
|---|---|---|---|
| #269 | 目标硬件 Syslog UDP 队列容量与压力告警阈值复验 | 「容量与负载」行：Syslog 队列容量/丢弃数/告警阈值复验 | 客户侧目标硬件与长稳窗口；[m6-acceptance.md](m6-acceptance.md) §8 |
| #270 | 目标环境 PostgreSQL 主备切换连接池恢复与嵌套超时复验 | 「数据库主备与灾备」行：真实主备切换、连接池恢复与 RPO/RTO（T4） | 客户侧目标环境 HA 拓扑与演练窗口；[m6-acceptance.md](m6-acceptance.md) §8 |
| #271 | 项目收尾阶段目标环境执行包 owner/输入/窗口冻结 | 「目标主机/集群」行：T1～T10 Owner、变更窗口、外部输入登记 | 客户侧 Owner/窗口/外部服务输入；[m6-acceptance.md](m6-acceptance.md) §7/§8 |
| #307 | M4-01 目标环境容量校准与本地探测延迟未达标定位 | 「容量与负载」行：目标硬件/网络/中间件真实压测与 NFR-PERF 结论 | 客户侧目标硬件/网络/容量口径；[m6-acceptance.md](m6-acceptance.md) §8 |
| #319 | M5 FR-ENF-02 真实多厂商设备适配矩阵与设备实验室验证 | 「多厂商设备」行：多厂商真机适配/回读/回滚与审计记录 | 客户侧真实设备/固件与实验网段；[m6-acceptance.md](m6-acceptance.md) §8 |

### 1.6 目标环境验收证据模板

```text
条目编号/名称：M6-xx / T__ / ____
代码基线 SHA 与发布 tag：____（git rev-parse HEAD；工作区干净）
不可变镜像 digest：control-plane=sha256:____ data-plane=sha256:____ frontend=sha256:____ flyway=sha256:____
环境与拓扑：形态（D/E/A/B/C）____；主机/集群与节点规格：____；网络/域名/TLS：____
负载/数据口径：终端数 ____；稳态/突发 EPS ____；数据来源（合成/脱敏）____
可复现命令：____
原始输出/证据路径：.artifacts/m3-target-env/<UTC时间戳>-<环境名>/____
执行人/Owner：____；执行日期：YYYY-MM-DD；变更单号：____；审批人/时间：____
结论：PASS / FAIL / 部分通过（逐项列出）；残余风险与遗留 Issue：____
边界声明：项目内验证 / 现场原始证据（不得混写）
```

## 2. 分项执行包

### T1 真实 3 区域部署与容量隔离

**前置输入**：3 区域集群/命名空间（或 3 个独立集群）、各区域网络策略与连通性、每区域独立 PostgreSQL/Kafka、镜像 digest、目标 TLS 终止与域名、非 demo 的 values 与 Secret。

**执行步骤**：

1. 以 `deploy/helm/tcgp/values/m3-local-*.yaml` 与 [runbook.md](runbook.md) §3.2.1 为基线，生成目标环境 values（中心 `REGION_DATA_PLANE_ROUTES` 指向各区域数据面；禁止直接复制 dev overlay 的 `DEMO_MODE=true`、`SPRING_PROFILES_ACTIVE=demo`、`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true` 与 fake KMS/演示密钥）。
2. 本地渲染与静态回归先行：
   ```bash
   scripts/release/m3-local-multi-region.sh
   python3 -m unittest scripts/release/test_m3_multi_region.py -v
   helm lint deploy/helm/tcgp
   ```
3. 通过批准发布流水线/Helm/Argo CD 部署中心与 3 区域；确认各区域迁移 Job 成功（当前控制面 24、数据面 38；以本次发布 Chart 迁移副本与 `test-migrations.sh` 输出为准）且应用账号非超级用户、FORCE RLS 生效。
4. 记录 `kubectl get pods,svc,jobs,networkpolicy -A` 与镜像 digest；检查跨命名空间/区域仅放行控制/事件通道。
5. 路由与鉴权反例：使用区域合法租户/角色访问各区域 BFF 成功；跨区域/跨租户请求返回 403 `AUTHZ_403` 且控制面写入 DENY 审计；抽查 `GET /api/v1/audit:verify` 为 `valid=true`。
6. 重复部署幂等：再次执行相同不可变清单/流水线，确认无额外迁移、无 Pod 异常漂移；记录差异说明。
7. 回滚：按 [runbook.md](runbook.md) §3.2.1 先摘除单区域（删除区域清单并确认中心对其他区域仍可用），再执行中心回滚；记录每步耗时与健康检查。

**通过标准**：3 区域独立部署与路由/鉴权/隔离/回滚证据齐全；重复部署幂等；容量/存储/连接池/带宽余量满足系统设计 §10.3，20 区域/200 万终端容量模型经负责人复核。

**证据模板**：`T1-3region/` 内保存部署日志、渲染清单、Pod/Job/NetworkPolicy 快照、跨区域 403 请求与审计记录、重复部署输出、单区域与中心回滚记录。

### T2 10,000 终端 24 小时稳态与 3 倍突发

**前置输入**：目标硬件/网络（形态 D 单机或可承载主链的专用测试主机）、目标镜像 digest、与目标容量匹配的 PostgreSQL/Kafka 参数、合成负载窗口 24h+、审批/有效窗口配置确认（`ENFORCEMENT_APPROVAL_TTL`、`ENFORCEMENT_EFFECTIVE_WINDOW` 按目标值与演练长度覆盖，不得因短窗口导致目标稳态处置过期）。

**执行步骤**：

1. 在目标环境基线快照上确认 `git rev-parse HEAD` 与镜像 digest，记录主机规格、CPU/内存/磁盘/网络与中间件拓扑到 `environment.txt`。
2. 以默认 `M3_DEVICES=10000`、Syslog 5,000 + HTTP Pull 5,000 运行 24 小时稳态：`M3_SOAK_CYCLES=144`（每周期 600s 稳态，共 24h）并保留 3 倍突发 60s，超时覆盖 24h+排空：
   ```bash
   M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/m3-target-env/$(date -u +%Y%m%dT%H%M%SZ)-<env>/T2-soak-24h" \
   M3_DEVICES=10000 M3_SOAK_CYCLES=144 M3_STEADY_MS=600000 M3_BURST_MS=60000 \
   M3_BURST_MULTIPLIER=3 M3_TIMEOUT_SECONDS=96000 \
   bash scripts/release/perf-m3-baseline.sh
   ```
   若目标形态不能直接复用本地 Compose 覆盖层，须在目标同构主机/集群部署等价入口与采集脚本，保留相同断言与产物字段。
3. 全程采集 `timeseries.csv`、`resources.csv` 与阶段统计，观察是否存在持续资源增长、Outbox 积压、Syslog 丢弃或死信；执行后核对 `perf-summary.json` 的 `failures=[]`、`passed=true`。
4. 记录目标环境边界与结论；未达标项需整改或经正式评审记录豁免，不得静默放宽门槛。

**通过标准**：事件/结果无丢失；唯一处置动作全部 `EFFECTIVE`；检测 P95 ≤10s/P99 ≤30s；处置 P95 ≤5s；成功率 ≥99.9%（M3 口径）、端到端失败率 ≤0.1%；死信/动作告警=0；Outbox 最终 0 且排空 ≤10 分钟；API P95 ≤300ms；24 小时资源曲线无持续泄漏/退化。

**证据模板**：`T2-soak-24h/` 内含完整性能产物、环境记录、目标 SHA/镜像 digest、资源曲线摘要与结果说明。

### T3 区域断网 ≥72 小时现场演练

**前置输入**：至少一个真实区域与其中心链路、网络策略/防火墙变更窗口与回滚脚本、区域本地 PostgreSQL/Kafka 容量、审计链与 Outbox 监控、告警通道。开发态基线先执行 `cd data-plane && go test -race -count=1 -v ./internal/autonomy/...`（`TestOfflineAutonomyDrill72Hours`）。

**执行步骤**：

1. 演练前记录各区域规则期望/实际版本、审计链 `valid=true`、Outbox 积压与关键指标基线。
2. 断开目标区域与中心的网络链路 ≥72h（NetworkPolicy/防火墙/路由注入，保留回滚命令）；记录断开起止时间与变更单号。
3. 断网期间定时记录：区域数据面健康、本地采集/检测/处置持续运行、自治 `GET /api/v1/autonomy/status`（数据面内部端点）、连续对账失败计数与 `RECONCILE_FAILED` 升级告警（连续 3 次失败仅触发一次）、离线事件缓冲与本地审计链连续；确认明细/原始事件不跨域。
4. 恢复中心链路后计时：在 ≤5 分钟内完成版本对账与补传；处理冲突需人工确认且幂等，不重复处置；核对恢复前后 `GET /api/v1/audit:verify`、`GET /api/v1/regions/{regionId}/autonomy/diff` 导出与 `autonomy.diff.export` 审计。
5. 核对区域与中心 Outbox 排空、事件/结果无丢失、审批补偿全部生效；记录告警时间线与恢复耗时。

**通过标准**：72h 区域内检测/处置/审计持续可用；恢复后 5 分钟内完成对账；连续 3 次失败升级告警符合预期；无事件/结果/审计丢失与跨域明细；差异导出与人工确认链路审计完整。

**证据模板**：`T3-offline-72h/` 内保存断网/恢复操作记录、时间线采样、自治状态与告警日志、对账耗时、审计链校验与 diff CSV 摘录（不含 L3 明文）。

### T4 真实主备数据库切换与 RPO/RTO

**前置输入**：目标数据库高可用拓扑（主备/PITR/托管实例）、切换触发权限与窗口、备份/恢复验证结果、连接 Secret 引用。开发态 PostgreSQL 重启替身不等价。

**执行步骤**：

1. 按 [runbook.md](runbook.md) §5.2 完成切换前只读校验：健康、审计链、期望状态/ACK、审批/告警/Outbox 积压与备份可恢复性。
2. 执行真实主备切换/故障转移（按目标产品控制台或自动化工具），记录切换开始/完成时间、故障检测时间、连接重建与业务恢复时间。
3. 观察控制面/数据面降级与恢复：健康状态、`validation-timeout=1000ms`、`connection-timeout=3000ms`、归档长超时 `app.data-plane.long-read-timeout-ms=30000`、`AUDIT_WRITE_FAILED`/`AUDIT_RETRY_FAILED`/`DataPlaneDown` 告警与恢复、Outbox 排空。
4. 核对切换后既有事件/结果/动作/审计数据完整、新事件可处理、双链校验 `valid=true`；计算实测 RPO/RTO 并对比 NFR 目标（中心 RPO ≤5min / RTO ≤30min，或按 ADR 风险接受记录）。
5. 演练回滚到上一恢复点/不可变 digest 的流程并记录输出。

**通过标准**：RPO/RTO 达标或有正式评审记录；数据完整、无人工改行掩盖；连接池与嵌套超时恢复符合预期；审计链与业务恢复证据齐全。

**证据模板**：`T4-db-failover/` 保存切换记录、数据一致性对比、健康/告警/Outbox 时间线与 RPO/RTO 计算。

### T5 目标 K8s 网络隔离与 Chaos Mesh

**前置输入**：目标 Kubernetes 与网络插件、Chaos Mesh（或组织批准替代工具）、命名空间与权限、等价故障注入清单。本地 `scripts/release/chaos-m3-drill.sh` 仅作为四场景断言基线。

**执行步骤**：

1. 将本地四类场景映射为目标 K8s 注入：区域断网/中心不可达、Kafka 不可用、PostgreSQL 故障与连接恢复（目标主备场景另按 T4）、对象存储/WORM 故障（真实 WORM 按 T6）。
2. 使用 NetworkPolicy/Chaos Mesh 注入 Pod/网络分区与依赖故障，保留注入 YAML 与时间窗口。
3. 按 [m3-acceptance.md](m3-acceptance.md) §3 与 [tests/chaos/README.md](../tests/chaos/README.md) 断言：无消息丢失、Outbox 恢复排空、处置全部生效、审计双链校验通过、健康与告警符合降级预期。
4. 记录注入/恢复时间线、失败恢复结果与回滚耗时。

**通过标准**：四类场景在目标 K8s 上复现并通过；无数据丢失；恢复后对账/处置/审计证据完整；具备可重复注入清单与回滚记录。

**证据模板**：`T5-chaos-k8s/` 保存 Chaos Mesh/NetworkPolicy YAML、注入日志、断言输出与恢复记录。

### T6 真实对象存储/WORM 桶

**前置输入**：目标对象存储桶、Object Lock/保留策略、版本控制与生命周期策略、凭证 Secret、目标保留年限（1/3 年可配）。**实现状态**：数据面已实现 S3 兼容 Object Lock/WORM 适配器 `internal/auditarchive/s3.go`（`AUDIT_ARCHIVE_STORE=s3`，SigV4 签名、`If-None-Match: *` 条件写入、Object Lock 保留头、同校验和幂等/不同内容拒绝、GOVERNANCE/COMPLIANCE 模式、Secret 文件/环境变量注入），并以 fake S3 单测覆盖签名与不可变语义；本地 Compose 默认仍使用 `FileWORMStore` 文件系统替身。本项在目标环境执行时必须验证真实桶版本控制/Object Lock 策略、网络/凭证与保留期，不得把本地替身或 fake S3 结果写成真实 WORM 完成。

**执行步骤**：

1. 配置桶策略、Object Lock 默认保留与访问最小权限；凭证通过 Secret/Vault 注入并验证不落日志。
2. 在目标环境启用归档任务并触发 `POST /api/v1/audit:archives:run`，检查归档对象 + `.manifest.json` 校验和、`audit_archive_index` 与 `delete_after`。
3. 验证不可覆盖/不可篡改（同路径不同校验和失败、保留期内删除被拒）与每日根哈希锚定连续性；触发 `GET /api/v1/audit:archives:verify`、`GET /api/v1/audit:region-anchors`。
4. 模拟对象存储故障：验证有界缓冲 `pending.json`、`AUDIT_ARCHIVE_FAILED`/`AUDIT_ANCHOR_REPORT_FAILED` 告警与恢复重试。
5. 到期删除审批：以 ADMIN 调用 `POST /api/v1/audit:archives:delete`（必填 `approvalId`/`purpose`），检查审批/删除证明对象、`GET /api/v1/audit:deletion-proofs`、热链检查点续验与归档校验。
6. 完成留存/脱敏/跨境现场核对与导出签名密钥轮换记录（`TCGP_AUDIT_EXPORT_SIGNING_KEY` 由 Secret 注入）。

**通过标准**：真实 WORM 桶不可覆盖/保留策略生效；归档/校验/锚定连续；故障缓冲与告警可恢复；到期删除审批与删除证明完整；留存/脱敏/跨境验证通过；导出行为可审计且带水印/签名/审批。

**证据模板**：`T6-worm/` 保存桶配置与策略、归档/校验/锚点/删除审批记录、删除证明清单与故障恢复日志（脱敏）。

### T7 现网 NAC/RADIUS/DHCP/802.1X 现场联调

**前置输入**：实验网段与真实/仿真 NAS/AAA/802.1X/Portal/DHCP 设备或服务、账号与共享密钥（Secret）、VLAN/隔离策略、变更窗口与回滚方案。**实现状态**：数据面已支持 `ADMISSION_MODE=live`：RADIUS CoA/Disconnect 通过 RFC 5176 客户端直连 `ADMISSION_COA_TARGET`（校验 Response Authenticator/Identifier 与 ACK/NAK/超时映射），DHCP 强制通过外部网关 `ADMISSION_DHCP_GATEWAY_URL`（HMAC-SHA256 时间戳签名、强制与回读接口、非 loopback 强制 HTTPS）执行并真实回读；`simulator` 保留为本地协议替身。现场联调前仍需确认目标 NAS/网关兼容性、设备侧回读与变更窗口，网关协议与部署方式须经现场评审，不得将模拟器/单元测试结果写成现网完成。

**执行步骤**：

1. 配置 `ADMISSION_ENABLED=true`、目标 `ADMISSION_MODE`/协议适配参数、`ADMISSION_AUTHORIZED_VLAN` 与固定 `ADMISSION_QUARANTINE_VLAN=999`、`ADMISSION_RADIUS_SECRET_FILE`（Secret 挂载）与 NAS 标识。
2. 执行 802.1X/MAB/Portal 准入事件、RADIUS CoA/Disconnect、DHCP 强制/FORCERENEW 联调；验证会话授权 VLAN、隔离 VLAN、阻断与恢复回读一致。
3. 验证失败/补偿路径：下发失败触发 `ADMISSION_ENFORCE_FAILED`、补偿失败 `ADMISSION_COMPENSATION_FAILED`、恢复失败 `ADMISSION_RESTORE_FAILED`、认证失败 `ADMISSION_AUTH_FAILED`、DHCP 失败 `ADMISSION_DHCP_FAILED`（告警不含明文/密钥）。
4. 核对审批/生效窗口/幂等约束不被绕过；检查区域审计链与 `admission.*` 审计查询。
5. 按 [dev-verification-records.md](dev-verification-records.md) §4.9 执行单会话恢复接口与整体回退（关闭 `ADMISSION_ENABLED` 并滚动重启后逐会话恢复）并记录回读结果。

**通过标准**：现网设备准入事件、CoA/Disconnect、DHCP 强制与隔离/恢复回读通过；失败补偿与告警完整；密钥仅经 Secret 管理；回滚验证通过且审计完整。

**证据模板**：`T7-nac/` 保存现场配置摘要（脱敏）、事件/会话/租约回读日志、告警与审计查询、回滚记录。

### T8 目标 Vault/KMS 与名单多 KEK 密钥域

**前置输入**：企业 Vault/KMS 地址、命名空间/密钥前缀、租户/区域 keyID 与 `L3_HMAC_TENANT_KEY_ID` 映射、权限策略、短期 Token/AppRole/K8s Auth 方案、轮换窗口。本地 fake KMS 与演示密钥禁止进入目标环境。

**执行步骤**：

1. 按 [runbook.md](runbook.md) §7.3.1 配置 `L3_KMS_PROVIDER=vault`、HTTPS/CA/mTLS、Token/TokenFiles、`L3_VAULT_*` 与 `L3_HMAC_TENANT_KEY_ID`；验证 KMS 不可用/鉴权失败时 fail-closed，不回落 fake KMS。
2. 配置区域/租户信封加密与名单多 KEK 映射（`LISTS_REGION_KEY_IDS`，UUID/keyId 校验与重复 fail-closed；显式映射 > 默认 > regionId 回退），验证跨区域目标匹配与非目标区域不可解封。
3. 执行 KEK 轮换与历史数据读取/懒重加密演练；如执行 HMAC 盐轮换，按 §7.3.2 双写窗口与 `dataplane rebuild-hmac --dry-run`/正式重建流程，保持 `unmapped=0`。
4. 验证错误/日志/导出不包含 Token、KEK、租户主密钥、盐或 L3 明文；核对 Secret 扫描与密钥审计。

**通过标准**：目标 KMS/Vault 接入与密钥域映射生效；轮换/历史读取/懒重加密通过；名单多 KEK 跨域隔离通过；依赖故障 fail-closed；无密钥/明文泄露。

**证据模板**：`T8-kms/` 保存（脱敏）配置摘要、KMS 调用/轮换演练日志、名单跨域反例与安全扫描结果。

### T9 企业 OIDC IdP 联调与组映射豁免评审

**前置输入**：企业 IdP/AD 测试租户、OIDC issuer/client/回调地址与 Secret、组映射规则、MFA/会话策略、豁免评审流程。生产构建不得启用测试身份头（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`）。

**执行步骤**：

1. 按 [runbook.md](runbook.md) §3 配置 `AUTH_OIDC_*`、回调 URL、Cookie `Secure/HttpOnly/SameSite`、CSRF 与刷新/登出；验证未登录 401/登录页、OIDC 失败/503 状态与登录失败提示符合五态规范。
2. 使用目标 IdP 测试账号完成登录/会话/刷新/登出、ADMIN/OPERATOR/AUDITOR/VIEWER 组映射与角色矩阵核对（`GET /api/v1/auth/session`、`/api/v1/auth/access`），确认租户/区域/角色仅取自服务端会话。
3. 验证越权、伪造身份头、CSRF 缺失、跨区域访问均被拒绝并写审计；MFA/会话超时策略与目标 IdP 配置一致。
4. 用户/权限管理采用 IdP 组映射只读模式，正式豁免记录见 ADR-0011（`docs/adr/0011-user-management-idp-exemption.md`）；目标环境联调时核对 `/access` 与 `GET /api/v1/auth/access` 返回的组映射/角色矩阵与企业 IdP 配置一致。机器 API Key 已实现控制面 `X-Api-Key` 认证与管理接口（`/api/v1/auth/api-keys`、V7 迁移、哈希存储、轮换/吊销、scope、180 天强制过期，生产默认 `AUTH_API_KEY_REQUIRE_MTLS=true`），目标环境需验证 mTLS 终止网关客户端证书透传、密钥轮换与吊销现场流程；平台内人员 CRUD 已按 ADR-0011/ADR-0014 收敛为 IdP 组映射只读模式与内置 4 角色（受控偏差，不另行排期 CRUD），不在验收中以只读页面替代。

**通过标准**：企业 OIDC 登录/会话/刷新/登出与组映射联调通过；安全头/CSRF/越域拒绝生效；正式豁免评审（ADR-0011/ADR-0014）有书面记录；无测试身份头降级。

**证据模板**：`T9-oidc/` 保存脱敏配置摘要、登录/会话/权限回归日志、安全反例与豁免评审记录。

### T10 安全与发布门禁（Trivy/SBOM/签名/digest/审批）

**前置输入**：拟发布 tag/SHA、正式发布工作流审批（prod Environment）、Trivy/依赖审计/SBOM/cosign 产物与发布审批记录。发布门禁链路（含 `vulnerability-sla` 7 天高危漏洞阻断作业）已在 v0.9.0/v0.10.0 实际执行通过（见 [m5-acceptance.md](m5-acceptance.md) §9 与 dev-verification-records.md §4.66）；本项聚焦目标最终发布版本与目标环境运行制品一致性复核、超期高危漏洞 SLA 数据与 D8 触发条件记录。

**执行步骤**：

1. 按 [runbook.md](runbook.md) §3 执行 `make release-check TAG=vX.Y.Z`；发布工作流支持 release-please 自动 tag、`push` tag 与 `workflow_dispatch -f tag=vX.Y.Z` 三种触发入口，任何入口均必须经过 `prod` Environment 人工审批与 `vulnerability-sla` 作业；核对 `scripts/security/vuln_sla.py` 报告无超期高危/严重漏洞。
2. 执行 `bash scripts/release/verify-release.sh vX.Y.Z`（必要时 `CHECK_IMAGES=1` 验证镜像架构与签名），核对 4 个镜像 digest、4 份 SBOM、前端包、Chart 与 `release-digests.txt`。
3. 复核镜像 Trivy 高/危漏洞门禁与依赖审计结果；记录 run URL、审批人、审批时间；任何人工补产物须记录 Issue/PR 并补自动化。
4. 确认目标环境部署清单使用验证过的不可变 digest，禁止 `latest`、明文密钥或测试桩配置。
5. 交付层金丝雀/自动回滚演练按 `deploy/argocd/rollout-canary-template.yaml`（G2-29）准备，结合目标集群 Prometheus 指标验证越界自动中止并回滚上一副本；不降低 prod 审批与不可变 digest 门禁（M6-09/M6-06 输入）。

**通过标准**：无未处理高/危漏洞；SBOM/签名/digest 与发布审批证据齐备；目标环境运行制品与验证 digest 一致；`release-check` 与 `verify-release.sh` 通过。

**证据模板**：`T10-release/` 保存命令输出、CI run URL、审批记录、Trivy/SBOM/签名/digest 清单。

## 3. 收口与正式验收移交

每项完成后，在 [m3-acceptance.md](m3-acceptance.md) §4.1 对应复选框补充证据路径、owner、执行日期与通过结论，并同步 [milestone-6-issues.md](milestone-6-issues.md) 与 [roadmap.md](roadmap.md)。M3 开发态已收口为 `dev-done`，M4/M5 亦已 dev-done（[m4-acceptance.md](m4-acceptance.md)、[m5-acceptance.md](m5-acceptance.md)）；本执行包 T1–T10 作为 M6 生产级目标环境验收输入执行，全部关闭后由 M6-10 形成单区域试点 Go/No-Go 与生产级验收报告；任何未执行项不得写成已完成，目标环境验收结论在证据齐全前保持未通过。
