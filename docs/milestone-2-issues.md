# 里程碑 2 Issue 清单（R1 功能完备与生产级代码路径就绪）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M2-001 |
| 版本 | V2.6 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M2：R1 功能完备与生产级代码路径就绪（对应系统设计 R1 能力收口；目标生产环境验证与单区域试点上线归 M6） |
| 当前状态 | **已完成**（2026-12-23 验收通过；代码验证基线 `main@a94ea85`，main CI run 51291509044 全绿；G-M2-01～G-M2-08 全部满足，验收报告见 [m2-acceptance.md](m2-acceptance.md)；#184 随验收报告 PR 合并关闭；M3 保持 planned，目标生产环境与单区域试点上线仍归 M6） |
| 当前事实基线 | M2 代码验证基线 `main@a94ea85df1019685c664e0b233dc591d3296d66f`（可执行代码等价正式 Release v0.6.1 `main@6ec88e3`），验收报告与证据矩阵见 [m2-acceptance.md](m2-acceptance.md)；M1 历史基线 `main@1787fb2` 见 [final-acceptance.md](final-acceptance.md)；边界见 [roadmap.md](roadmap.md) |
| 目标 | 关闭 R1 试点支持矩阵内 P0 功能缺口，并补齐可在本地/标准组件环境验证的生产级代码与配置路径（真实 OIDC/AD 适配、外部 KMS/Vault 适配、生产 profile fail-closed、可观测与告警规则、备份恢复脚本、供应链门禁、本地容量回归基线），D/E 最小规模生产配置与脚本就绪；目标主机/集群、企业 IdP/KMS/APM 现场接入、HA/灾备演练、目标环境容量/SLO 与单区域试点上线 Go/No-Go 统一归 M6 |
| 依赖决策 | D1–D8 已关闭（见 [决策清单](decision-list.md)）；D1/D3 已由 ADR-0008 修订为支持 A/B/C，并由 ADR-0009/ADR-0010 明确 Compose D 与 K3s E 为最小规模生产形态、D/E 为单区域试点默认最小试点形态；D2/D5 按 ADR-0006 与合规基线落地；D8 在 M2 门禁复核触发条件 |
| 参考基线 | [roadmap.md](roadmap.md)；[milestone-6-issues.md](milestone-6-issues.md) M6；系统设计 V1.4 §3、§11、§12、§14.1、§15；playbook V2.0；规范/ 11 份工程规范 |
| 修订记录 | 2026-12-22 V1.0 首次建立；2026-12-23 V2.0 按项目决策重新基线：M2 仅保留功能完备与本地可验证生产级代码路径，原 M2-01/03/05/07/08 中依赖目标生产环境的外部验证迁移至 M6，安全与数据主权底线不下移 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V2.6 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

> 本清单取代原 V0.3“多区域与合规运营”规划。原 M2 尚未实施的 R2 内容已迁移至 [milestone-3-issues.md](milestone-3-issues.md)，旧编号映射见该文件附录。原 M2-01/M2-02 已关闭事项仅在本文件 §4.1 保留历史记录，不重新打开。
>
> 2026-12-23 重新基线说明：M2 只证明“功能与生产级代码路径在本地/标准组件环境可复现”；目标生产环境部署与试点上线证据不在 M2 出口门禁内，统一由 M6 承接。真实 OIDC/AD、外部 KMS/Vault、生产 profile 禁桩、审计/脱敏、不可变制品等安全与数据主权要求不下移，仅把验证环境从“企业目标环境”改为“本地标准组件（本地 IdP/Vault 等）+ 可重放契约/反例测试”。

## 1. 里程碑验收标准

> M2 已于 2026-12-23 完成验收（代码验证基线 `main@a94ea85`，报告见 [m2-acceptance.md](m2-acceptance.md)）。所有条目均附当前代码基线或工作包冻结 SHA、可重复命令、原始证据与环境边界；本地/标准组件结果不得外推为目标环境生产就绪证据。

- [x] 部署形态配置与最小生产基线（本地可验证）：A/B/C Helm values、Argo CD 清单、NetworkPolicy、迁移 Job、生产预检具备；D/E 生产 Compose、最小生产 values、预检/安装/备份恢复脚本具备，并通过静态渲染、脚本回归与本地 Compose/本地 k3d 验证；生产 profile fail-closed，无 `latest` 或明文密钥（G-M2-01）。
  - 证据：`main@454b479` 本地 k3d staging 三角色升级/重复部署/迁移 2/11 幂等与四类 smoke PASS（[staging-k3s.md](staging-k3s.md) §11、`.artifacts/m2-01-staging/`）；`test_helm.py` 25、`test_compose_prod.py` 5、`test_k3s_single.py` 8、`test_release_scripts.py` 8 与 `preflight-production.sh` 静态检查 PASS；目标环境部署证据见 M6。
- [x] 真实 OIDC/AD 联邦、break-glass 与外部 KMS/Vault 适配完成并经本地标准组件或兼容实现验证，生产 profile 禁用测试桩认证并有配置断言；密钥轮换、历史读取与依赖故障 fail-closed 代码路径与反例测试通过（G-M2-02）。
  - 证据：本地标准 IdP/Vault 或协议级契约测试、拒绝用例、生产配置断言；企业 IdP/KMS 现场联调见 M6。
- [x] 指标、结构化日志、全链路追踪、ServiceMonitor 模板、告警规则与通知降级代码路径落地并在本地验证，敏感字段仍脱敏，关键告警（对账、投递、处置、证书、容量）规则与本地演练留痕（G-M2-03）。
  - 证据：本地 Compose 演练 `.artifacts/m2-03-obs/`（3 抓取 job UP、15 条规则含容量类、死信告警 firing/Alertmanager 静默、Webhook HMAC 签名与 3 次失败降级、维护窗口延迟通知与审计、全链 trace 与日志/指标脱敏）与本地 k3d ServiceMonitor 模板对象验证 `.artifacts/m2-03-k3d/`；当前基线 `a94ea85` 的 `test_observability.py`/`test_helm.py` 通过（`.artifacts/m2-08/static-tests.log`）；APM/商业通道与目标集群采集见 M6。
- [x] R1 试点支持矩阵冻结并关闭矩阵内 P0 功能缺口，矩阵外能力有明确边界或正式 ADR 豁免（G-M2-04）。
  - 证据：[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) V1.19 冻结支持矩阵与边界；GAP-M2-04-01～04 随 #188/#189/#190/#191 全部关闭；当前基线 `make smoke` 与 `verify-strict` 继续覆盖审批闭环、告警生命周期、隔离与审计回归（[m2-acceptance.md](m2-acceptance.md) §3）。
- [x] 备份、恢复与重建脚本及操作手册覆盖 A/B/C 与 D/E，在本地 Compose/本地 k3d 完成备份-恢复演练并验证恢复后可继续处置与审计；关键单点风险有清单与补偿措施（G-M2-05）。
  - 证据：`main@454b479` 本地 k3d staging 备份-恢复演练 PASS（备份 68.698 s/恢复 69.144 s，恢复后计数与审计前缀一致并继续完成检测→审批→处置→审计，见 [recovery-drill.md](recovery-drill.md) §4、`.artifacts/m2-05-k3s/`）；runbook §5.4/§5.5 补齐操作与 F-06 单点风险清单；目标环境 HA 故障切换、RPO/RTO 与 D/E 逐环境风险接受见 M6。
- [x] 镜像签名、SBOM、不可变 digest、漏洞与密钥门禁通过，无未处理高危漏洞，D8 外部评审触发条件已复核；发布脚本与产物校验有 CI/本地回归证据（G-M2-06）。
  - 证据：正式 Release [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1)（`main@6ec88e3`，workflow run 51287754623）7 个资产齐全（4 镜像 SPDX SBOM、前端包、Helm Chart 0.6.1、`release-digests.txt`），4 镜像均固定 sha256 digest、cosign 签名与 SPDX SBOM attestation 校验通过，`verify-release.sh v0.6.1` + `CHECK_IMAGES=1` 通过；发布流水线 Trivy HIGH/CRITICAL 阻断门禁、finalize 自校验、合成 fixture 与 actionlint 回归、GitHub 安全告警清零与 `prod` 审批环境证据见 `.artifacts/m2-06-release/`、`.artifacts/m2-06-supply-chain/` 与 `.artifacts/m2-06-release-061.log`；目标环境发布/回滚演练见 M6。
- [x] 本地/测试环境形成试点规模性能、错误率、积压与容量回归基线（沿用 2,000 终端口径并明确环境和数据边界），不替代 M3 的 1 万终端或 M6 目标环境容量验收（G-M2-07）。
  - 证据：`main@1b78954` 本地 Compose 2,000 终端主链回归 PASS（Syslog/HTTP Pull 各 1,000），检测 P95 226.614 ms、处置 P95 1776.708 ms（含合成自动审批）、API 读 P95 ≤ 9.836 ms，成功率 100%、积压最终 0；见 [perf-baseline.md](perf-baseline.md) 与 `.artifacts/perf-m2-1b78954/`。
- [x] R1 主链、角色/权限、L3 脱敏、审计校验、回滚、告警规则与本地备份恢复演练通过，完成 M2 功能与代码基线 Go/No-Go 验收与复盘（G-M2-08）。
  - 证据：[m2-acceptance.md](m2-acceptance.md)（代码验证基线 `main@a94ea85`：`make verify-strict`、静态/发布/可观测/Helm 测试与 docs 检查、`make smoke` 真实主链与人工抽查 PASS；Go/No-Go 结论、残余风险、复盘与 M6 输入移交清单）；目标环境试点上线 Go/No-Go 归 M6。

**M2 不做**：目标生产主机/集群实际部署、企业 IdP/AD 与生产 KMS/Vault 现场联调、商业 APM/外部告警通道接入、目标环境 HA/故障切换与 RPO/RTO 验收、目标环境容量/SLO 基线与单区域试点上线 Go/No-Go（以上归 M6）；多区域部署与联邦查询、3 区域/1 万终端/72 小时断网自治、WORM 冷热归档、运营报表与订阅、准入联动、高级名单、多厂商全矩阵、行为基线与模型、合规标准库、10 万终端与 50,000 EPS、门户品牌定制与成本优化、正式等保测评与外部渗透（D8 未触发时）。上述内容归 M3、M4（含 M6）或触发式决策。

## 2. 依赖关系与波次

| 波次 | Issue | 说明 |
|---|---|---|
| W0 身份与密钥适配 | M2-02 | 使用本地标准 IdP/Vault 或兼容实现验证代码路径，不等待企业生产环境 |
| W1 运行底座代码路径 | M2-01、M2-03、M2-05、M2-06 | 基于本地配置基线验证部署配置、可观测、备份恢复与供应链门禁，不依赖目标生产环境 |
| W2 R1 能力收口 | M2-04 | R1 支持矩阵内 P0 功能缺口关闭，可与 W0/W1 并行 |
| W3 本地回归基线 | M2-07 | 依赖 M2-01、M2-02、M2-03 的本地/标准组件能力 |
| W4 M2 收口 | M2-08 | 依赖 M2-01 ~ M2-07 全部本地可验证证据，并移交 M6 输入清单 |

> 目标生产环境相关的依赖与验证统一列入 [milestone-6-issues.md](milestone-6-issues.md) M6，不再作为 M2 波次阻塞。

## 3. Issue 列表

### M2-01 部署形态配置与最小生产基线（本地可验证）

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:deploy` `p:0` `risk:high` |
| 依赖 | 无外部目标环境；A/B/C 与 D/E 配置基线（ADR-0008/0009/0010） |
| 对应规范 | 系统设计 §12；ADR-0008、ADR-0009、ADR-0010、ADR-0005、ADR-0007；[deployment-topologies.md](deployment-topologies.md)；[runbook.md](runbook.md)；项目部署运维最佳实践规范 |
| 不做范围 | 不在 M2 执行目标主机/目标集群实际部署、TLS 实际签发与目标环境 GitOps/迁移幂等验收（归 M6）；不部署多区域；不研发新中间件；不将本地单节点 K3s/开发机结果外推为生产高可用或目标环境验收 |

**验收标准**

- [x] A/B/C 的 Helm values、Argo CD Application 清单、NetworkPolicy、迁移 Job 与生产预检脚本具备，并通过本地渲染/静态测试；D/E 的生产 Compose、最小生产 values、预检/安装/备份恢复脚本具备，并通过静态校验、脚本回归与本地 Compose/本地 k3d 验证。
- [x] 本地单节点 k3d staging 重复部署与迁移幂等复验通过；生产 profile 关闭测试身份请求头与测试桩，无 `latest` 标签、明文密钥或测试环境桩配置进入生产 profile。
- [x] 目标集群/目标主机实际部署、TLS 实际签发、目标环境 Ingress/GitOps/ServiceMonitor 接入与部署证据按要求整理并移交 M6，不提前勾选 M2 验收。

当前进展（2026-12-23）：在 `main@454b479` 上完成本地单节点 k3d staging 当前基线复验：control-plane/data-plane/frontend 镜像按不可变 digest 升级，数据面迁移由 8 前向升级至 11（V9 审批/V10 告警生命周期/V11 HMAC 盐轮换）；重复 Helm 升级验证 `Schema "public" is up to date. No migration necessary.`，迁移计数保持 `2/11`；主链/授权/Web/恢复四类真实 smoke 全部 PASS；复验发现审批中断恢复缺陷 #232 并已修复（PR #233，单测+真实 PostgreSQL 集成测试）。`preflight-production.sh` 静态渲染、`test_helm.py`、`test_compose_prod.py`、`test_k3s_single.py`、`test_release_scripts.py` 均通过。证据见 [staging-k3s.md](staging-k3s.md) §11 与 `.artifacts/m2-01-staging/`；目标主机/集群实际部署与现场证据仍归 M6。

### M2-02 真实身份与密钥适配（本地/标准组件可验证）

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:security` `p:0` `risk:high` |
| 依赖 | M2-01 本地配置基线；本地标准 IdP/Vault 或等价兼容实现（不等待企业生产 IdP/KMS） |
| 对应规范 | FR-GOV-03、NFR-SEC-01；ADR-0004、ADR-0006；D2、D5；[compliance-baseline.md](compliance-baseline.md) |
| 不做范围 | 不在 M2 完成企业生产 IdP/AD 与生产 KMS/Vault 的现场接入、凭证联调与场址验收（归 M6）；不建设企业 IdP 或密钥产品本身；不保留生产可用的 `X-Roles` 直通；不将 fake KMS 结果作为生产密钥闭环 |

当前进展（2026-12-23）：数据面已实现 Vault Transit KMS 适配器（`L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_VAULT_*` 配置，令牌支持环境变量或 Secret 文件），并补充本地契约测试（HTTPS/CA、token/namespace、轮换/历史读取/懒重加密、版本篡改、503/403/取消超时 fail-closed、配置校验）；HMAC 盐已改为由 KMS 按 `KDF(租户主密钥, region_id)` 派生（`L3_HMAC_TENANT_KEY_ID`，本地 fake 与 Vault Transit `hmac` 语义一致，仅进程内存缓存、不落库/不导出），身份派生器在启动时预取盐并 fail-closed；HMAC 盐轮换双写窗口与索引重建已完成（`L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION`、KMS 盐版本化、V11 过渡列双写双读、`dataplane rebuild-hmac` 分批校验重建与 fail-closed，见 runbook §7.3.2），本地契约与 PostgreSQL 集成测试通过；break-glass 应急账号已实现单账号 PBKDF2 校验器文件（外部 Secret/KMS/Vault 挂载）、OIDC ADMIN 双人审批（请求人不可自批）、24h TTL/过期、应急会话全操作强制审计与 P1（CRITICAL）告警、紧急吊销即时失效，并经本地标准 OIDC 测试 IdP 端到端与状态机单元测试验证（runbook §7.3.3）；控制面 OIDC 本地技术准备、生产 profile 禁桩与外部 KMS/Vault 本地适配均已完成并经本地标准组件/契约与反例测试验证；本地/测试仍使用 fake KMS。企业 Vault 现场联调、多副本共享状态与离线审批流程尚未完成（现场部分归 M6）。

**验收标准**

- [x] OIDC Authorization Code + PKCE、AD/LDAP 组映射、角色最小权限、MFA、会话与登出、租户/区域上下文校验按 ADR-0006 完成代码路径与拒绝用例，并使用本地标准 IdP（如 Keycloak）或等价兼容实现验证；未匹配组默认拒绝。
- [x] break-glass 账号按 ADR-0006 完成双人审批、短 TTL、全量审计与告警的代码路径与本地演练，凭证不落仓库。
- [x] 外部 KMS/Vault 适配器完成信封加密与 HMAC 盐派生（KDF(租户主密钥, region_id)）、DEK/KEK 轮换、懒重加密、历史读取与依赖故障 fail-closed；使用本地 Vault/dev 或协议级契约测试验证，生产 profile 禁止 `L3_FAKE_KMS_*`。
- [x] 生产 profile 关闭测试桩请求头与 fake KMS，配置断言与越权、跨租户/跨区域反例测试完成；企业 IdP/KMS 现场联调、真实组/租户声明验证与证据归档归 M6。

### M2-03 可观测性与告警代码路径（本地可验证）

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:deploy` `p:0` |
| 依赖 | M2-01 本地配置基线 |
| 对应规范 | FR-OBS-01、FR-ALT-04；[runbook.md](runbook.md) §7；[metrics.md](metrics.md) |
| 不做范围 | 不在 M2 完成商业 APM/日志平台与外部告警通道的采购接入和现场联调（归 M6）；不建设独立日志平台；不在 M2 完成完整 SLO/错误预算体系（归 M4） |

**验收标准**

- [x] 指标、结构化日志、全链路追踪与 Helm ServiceMonitor 模板在本地 Compose/本地 k3d 验证，采集、检测、处置三段链路可追踪且敏感字段仍脱敏。
- [x] 告警规则、分级、静默/维护窗口、Webhook 通知与失败降级代码路径完成，关键告警（对账失败、投递失败、处置失败、证书/容量）有规则、单测或本地演练记录；外部告警接收渠道与升级对象在 M6 现场接入。
- [x] 运行手册覆盖告警分级、处置入口、静默/维护窗口与回滚联系路径；真实凭证不写入仓库。

当前进展（2026-12-23，基于 `main@2b19f1e` + M2-03 本地验证改动）：本地 Compose 演练 `bash scripts/release/observability-drill.sh` 全部 PASS（产物 `.artifacts/m2-03-obs/`）：Prometheus 三个抓取 job UP、15 条规则加载，死信容量告警 `IngestDeadLetterHigh` firing 并经 Alertmanager 路由与静默；签名 Webhook（`ALERT_WEBHOOK_SECRET`）对处置失败告警连续 3 次 500 后状态 `FAILED`、降级日志渠道写摘要、生成 `NOTIFICATION_FAILED` 告警与 `alert.notification.failed` 审计；`ALERT_MAINTENANCE_WINDOWS` 命中容量告警时保留告警/事件、写 `alert.notification.deferred` 审计并延迟到窗口结束补发成功；采集→检测→Outbox→处置→终态审计 `trace_id` 一致，数据面 JSON 日志携带 trace_id 且 `remote_addr`/MAC/IP/hostname 脱敏，指标不含 L3 明文。本地 k3d `tcgp-staging` 临时安装 ServiceMonitor CRD 后验证 control-plane `/actuator/prometheus` 与 data-plane `/metrics` ServiceMonitor server-side dry-run/apply，frontend 启动被拒；`test_helm.py` 25 项与新增 `test_observability.py` 静态校验通过；Go 单元与 PostgreSQL 集成测试覆盖维护窗口、Webhook 签名、对账/投递/处置/证书/容量告警。外部商业 APM/日志平台、真实外部告警通道可达性、目标集群 ServiceMonitor 采集与多副本告警演练仍归 M6 现场接入验收。

### M2-04 R1 缺口关闭与支持矩阵

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:data` `area:frontend` `p:0` `risk:high` |
| 依赖 | 试点业务场景与设备/协议范围确认（不依赖目标生产环境） |
| 对应规范 | 系统设计 §3、§5、§15；接口、数据安全、设备适配、前端与测试规范 |
| 不做范围 | 不承诺系统设计全部协议/厂商矩阵；不将矩阵外能力写成已支持；不引入 R2/R3 专属能力；新增试点设备/固件档位的现场验收归 M6 |

当前执行基线见 [m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) V1.19（M2 冻结基线）；矩阵内 P0 缺口由 #188～#191 承接并全部关闭，审批闭环细分由 #199/#201/#202 承接，告警生命周期细分由 #204/#205 承接；#180 已完成关闭。

**验收标准**

- [x] 基于系统设计 §15 与试点场景冻结 R1 试点支持矩阵，写明接入协议、身份能力、规则/策略、告警、审计、门户与设备厂商/固件档位。
- [x] 支持矩阵内 P0 缺口关闭并有测试、契约与文档证据；矩阵外能力在功能声明、文档与门户中明确标注或经 ADR 正式豁免。
- [x] 新增能力保持租户/区域隔离、L3 默认脱敏、审计留痕与契约兼容；不降低已验收的 M1 约束。
- [x] 更新系统设计 §15 当前实现列、README 与相关运行手册，确保“已支持/未支持/外部阻塞”口径一致。

当前进展（2026-12-23，`main@a94ea85`，M2-04 已完成）：支持矩阵冻结为 [m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) V1.19，GAP-M2-04-01～04 已分别通过 #188（Syslog TLS 与 HTTP Pull TLS/mTLS）、#189（#199/#201/#202 高风险动作审批、双人复核/单人替代声明、生效窗口与自动到期）、#190（#204/#205 告警状态机、通知重试/降级/失败告警）与 #191（[m2-pilot-ingest-field-dictionary.md](m2-pilot-ingest-field-dictionary.md) 字段字典与合成样例回归）关闭；矩阵外能力保留明确边界，不写成已支持。当前基线 `make smoke` 与 `make verify-strict` 继续覆盖审批/拒绝/逾期/窗口回滚、告警生命周期、租户/区域隔离、L3 脱敏与双链审计回归（`.artifacts/m2-08/`）。新增试点设备/固件档位现场验收归 M6；R2/R3 能力归 M3/M4。

### M2-05 备份恢复与灾备脚本（本地演练）

| 项 | 内容 |
|---|---|
| 标签 | `type:test` `area:deploy` `p:0` `risk:high` |
| 依赖 | M2-01 本地配置基线 |
| 对应规范 | NFR-AVL-03、NFR-MNT-01；ADR-0008、ADR-0009、ADR-0010、ADR-0005、ADR-0007；[deployment-topologies.md](deployment-topologies.md)；[runbook.md](runbook.md) |
| 不做范围 | 不在 M2 执行目标主机/目标集群高可用故障切换、目标环境 RPO/RTO 验收与 D/E 逐环境风险接受（归 M6）；不在 M2 执行 M3 的 72 小时断网与跨区域演练；不将单节点备份等同于多节点高可用 |

**验收标准**

- [x] 备份、恢复、重建与故障切换脚本及操作手册覆盖 A/B/C 与 D/E，并在本地 Compose/本地 k3d 完成至少一次备份-恢复演练；恢复后可继续处置与审计。
- [x] 关键区域/中心单点风险（内部评审 F-06）有风险清单、补偿措施与升级边界；目标环境数据库故障切换、Kafka/Redis 故障降级、RPO ≤ 5min / RTO ≤ 30min 或 ADR-0007/ADR-0010 对应目标由 M6 现场验证。
- [x] 恢复操作写入 runbook，含前置检查、命令、验证点与回滚；本地演练原始输出归档并绑定 SHA 与边界。

当前进展（2026-12-23）：在 `main@454b479` 的本地单节点 k3d staging 完成 K3s 备份-恢复演练：备份产物校验与 `manifest.txt`（`secrets_included=false`）、篡改备份拒绝、恢复前缩容/恢复后重启、恢复后控制面/区域核心表计数与备份时点一致、备份后事件回退、区域审计前缀指纹一致、双链 `valid=true`，并继续完成新事件检测→审批→处置 `EFFECTIVE`→终态审计与 Outbox 排空；备份 68.698 s、恢复 69.144 s（含临时 Pod 生命周期，不代表目标环境 RTO）。演练暴露并修复 K3s 脚本两项缺陷：`FORCE ROW LEVEL SECURITY` 下改用独立管理账号 Secret `tcgp-db-backup`（仅临时 Pod 挂载）以及 `pg_restore --dbname`，同步 `preflight-k3s-single.sh` 与 `test_k3s_single.py`。runbook §5.4 补齐前置检查/命令/验证点/回滚，§5.5 固化 F-06 单点风险清单与补偿措施；Compose D 脚本由 `test_compose_prod.py` 回归覆盖；证据见 [recovery-drill.md](recovery-drill.md) §4、`.artifacts/m2-05-k3s/` 与 `.artifacts/m2-05-k3s-drill.log`。目标环境 HA 故障切换、RPO/RTO 与 D/E 逐环境风险接受仍归 M6。

### M2-06 供应链与安全就绪

| 项 | 内容 |
|---|---|
| 标签 | `type:ci` `area:deploy` `area:security` `p:0` `risk:high` |
| 依赖 | 发布流水线与 CI 可用（不依赖目标生产环境） |
| 对应规范 | 系统设计 §11、§13；ADR-0001；playbook 发布与供应链条款；内部安全评审 2026-12 |
| 不做范围 | 不在 M2 执行目标环境发布/回滚现场演练（归 M6）；不覆盖全部云厂商；不承诺未验证的托管服务；不在 D8 未触发时启动外部渗透或等保测评 |

**验收标准**

- [x] 镜像构建、SBOM、cosign 签名与验证流程落地，发布可追溯到提交；正式 Release 产物与镜像 digest 清单完整，部署使用不可变 digest。
- [x] 漏洞、密钥扫描、依赖审查与发布审批门禁通过；无未处理高危漏洞；必要人工补产物按流程记录并补自动化。
- [x] Release 解析与产物校验脚本有合成 fixture 回归并接入 CI；发布流水线与发布脚本静态验证通过；目标环境发布/回滚现场演练归 M6。
- [x] 按内部安全评审 2026-12 与 D8 触发条件复核外部安全评估需求；F-07 桩请求头配置断言与本地演练完成。

当前进展（2026-12-23，`main@6ec88e3`，M2-06 已完成）：正式 Release [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1) 经 `prod` Environment 审批后由 release workflow（run 51287754623）生成并自校验通过：7 个资产齐全（`sbom-{algorithm,control-plane,data-plane,frontend}.spdx.json`、`tcgp-frontend-v0.6.1.tar.gz`、`tcgp-0.6.1.tgz`、`release-digests.txt`），4 镜像固定 sha256 digest（algorithm `1a3e4737...`、control-plane `aaf87e54...`、data-plane `a4bbaec2...`、frontend `2da32eaf...`），`verify-release.sh v0.6.1` 与 `CHECK_IMAGES=1` 校验签名、SBOM attestation 与多架构通过（`.artifacts/m2-06-release/verify-v0.6.1*.log`、`finalize-061.log`）。v0.6.0 演示发布暴露并修复了基础镜像高危漏洞、Tomcat CVE-2026-118028 与 Chart 打包缺少 digest 问题（PR #236/#237）；发布流水线现有 Trivy `CRITICAL,HIGH` 阻断门禁（签名前执行、`ignore-unfixed=true`）、finalize 自校验与签名/attestation 校验，`test_release_scripts.py`/`test_release_workflow.py` 合成 fixture 与 actionlint 回归通过。GitHub 安全核查：Dependabot 开放告警 0（high/critical 0）、Code Scanning 0、Secret Scanning 0，分支保护 8 项必需检查与 `prod` required reviewer 生效，D8 复核维持选项 A、F-07 已关闭（`.artifacts/m2-06-supply-chain/`）。v0.4.0/v0.5.0/v0.6.0 为历史不完整发布，不作为验收资产；目标环境发布/回滚现场演练归 M6。

### M2-07 本地/测试环境试点规模容量与 SLO 回归基线

| 项 | 内容 |
|---|---|
| 标签 | `type:test` `area:quality` `p:0` |
| 依赖 | M2-01、M2-02、M2-03 的本地/标准组件能力 |
| 对应规范 | NFR-PERF-01/02/04；系统设计 §10.3、§11.3；[metrics.md](metrics.md) |
| 不做范围 | 不在 M2 执行目标环境容量与 SLO 验收（归 M6）；不执行 M3 的 1 万终端压测与 M4 的 10 万终端/50,000 EPS 验证；不将本地 Compose/k3d 基线外推为目标环境结论 |

当前进展（2026-12-23）：已在本地 Compose 以当前代码基线 `main@1b78954` 完成 2,000 终端真实主链回归（Syslog UDP + HTTP Pull 各 1,000，90 s 窗口、约 22.2 事件/秒），并适配 M2-04 高风险动作审批闭环：`perf-baseline.sh` 通过控制面审批接口合成自动审批（`ENFORCEMENT_SINGLE_OPERATOR_MODE=true`，`CHG-PERF-<runId>`），`perf_analyze.py` 区分终态命令审计与审批审计；实测事件/结果/处置/生效/终态审计 2000/2000/2000/2000/2000，检测 P95 226.614 ms、处置回读 P95 1776.708 ms、API 读 P95 ≤ 9.836 ms、成功率 100%、Outbox 最终未发布 0、错误率与死信/告警 0；容量模型草稿与本地 SLO 回归基线已写入 [perf-baseline.md](perf-baseline.md)，原始产物归档 `.artifacts/perf-m2-1b78954/`。目标环境试点容量与 SLO 基线仍归 M6。

**验收标准**

- [x] 在本地/测试环境按 2,000 终端试点规模执行可重复主链负载，记录检测 P50/P95/P99、处置回读时延、API 读时延、错误率、Outbox/Kafka 积压、处置成功率与资源峰值，并固化为回归脚本/基线。
- [x] 检测达到 NFR-PERF-01（P95 ≤ 10s、P99 ≤ 30s）、处置达到 NFR-PERF-02（P95 ≤ 5s）、API 达到 NFR-PERF-04（P95 ≤ 300ms），未达标项有定位与整改或本地回归豁免记录。
- [x] 形成容量模型草稿（CPU/内存/存储/分区/连接池余量）与 SLO 基线说明，明确本地/测试环境、数据规模、合成数据口径和不能外推的边界；目标环境试点容量与 SLO 基线归 M6。

### M2-08 M2 功能与代码基线收口验收

| 项 | 内容 |
|---|---|
| 标签 | `type:docs` `p:0` `risk:high` |
| 依赖 | M2-01 ~ M2-07 |
| 对应规范 | 系统设计 §12.4、§13、§14.1；playbook G5/G6 与验收条款；[roadmap.md](roadmap.md) §6 |
| 不做范围 | 不包含目标生产环境试点上线 Go/No-Go、逐环境风险接受与现场验收（归 M6）；不发布未经验证的版本；不把 M2 收口写成 M3 多区域或 M4 规模化完成 |

**验收标准**

- [x] R1 主链、角色/权限、L3 脱敏、审计校验、回滚、告警规则与本地备份恢复演练通过；人工抽查记录完整。
- [x] 运行手册、操作手册、回滚步骤、值班升级与残余风险清单齐备；所有验收证据绑定当前代码基线 SHA、命令、环境（本地/标准组件）与边界。
- [x] 按 G-M2-01 ~ G-M2-07 完成 M2 Go/No-Go 评审，输出验收报告与复盘；遗留项建 Issue 并标注归属 M2 缺陷、M3、M4（含 M6）或持续轨道；向 M6 移交生产就绪输入清单。
- [x] 更新 [roadmap.md](roadmap.md)、[milestone-2-issues.md](milestone-2-issues.md) 与 README 状态，确认 M2 退出条件无静默豁免。

当前进展（2026-12-23，`main@a94ea85`，M2-08 已完成）：在代码验证基线 `main@a94ea85` 重跑 `make verify-strict`、docs/静态/发布/可观测/Helm/Compose/K3s 测试（11 + 58 项）、`make smoke` 真实 Syslog+HTTP Pull 主链，并在运行中栈完成人工抽查（health、双链审计校验、审计 trace 查询、VIEWER 敏感字段 403、OPERATOR L3 脱敏读取与审计、告警列表、敏感访问后双链仍 valid），全部 PASS；原始证据归档 `.artifacts/m2-08/`。验收报告 [m2-acceptance.md](m2-acceptance.md) 给出 G-M2-01～G-M2-08 结论、Go/No-Go（M2 功能与代码基线 Go；目标环境/试点上线仍 No-Go 未验证）、残余风险与 M6 输入移交清单；复盘改进项 R-M2-01～R-M2-04 与遗留项归属见 §7 与报告 §8/§9。M3 保持 planned，M6 按 [milestone-6-issues.md](milestone-6-issues.md) 承接目标环境验证。

## 4. 历史关闭事项与 M6 承接的外部项

### 4.1 历史关闭事项（非当前 M2 工作项）

| 事项 | 结论 | 边界 |
|---|---|---|
| [#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) 首个真机档位（原 M2-02） | 已关闭；华为 VRP 单档位 TC-D4-01~08 已通过，证据见 [device-lab.md](device-lab.md) | 不代表多厂商/固件全覆盖；新增档位按 M2-04/M3 支持矩阵另行验收，不重开为同一阻塞 |
| [#85](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/85) 域名/证书/值班约定（原 M2-01） | 已关闭；占位域名、证书流程、值班角色与升级路径已记录在 runbook | 不代表真实生产域名/证书、外部告警通道或高可用环境已落地；相关目标环境验证统一归 M6 |

### 4.2 M6 承接的外部未就绪项（不阻塞 M2）

> 以下外部项已不在 M2 出口门禁内；M2 使用本地标准组件与合成数据完成代码路径验证，以下项目在 M6 现场验收前保持未验证状态。

| 事项 | 类型 | 现状 | 准确阻塞点 | 归属与解除条件 |
|---|---|---|---|---|
| 目标生产主机/集群、配额与网络 | 采购/基础设施 | 仅本地单节点 K3s 与本地 Compose 已验证；D/E 配置与脚本已实现，A/B/C 目标环境未就绪 | 目标主机/集群、云厂商/机房、配额、网络与 TLS/备份存储未定 | M6；选定 D/E（默认最小试点）或 A/B/C 形态并提供目标环境与风险接受，完成部署/迁移/TLS/GitOps 验证 |
| 企业生产 IdP 与 AD | 外部服务 | 本地开发账号/测试桩；OIDC 协议、组映射、会话/CSRF/登出/刷新与拒绝用例已完成技术准备（#207/#208） | 厂商、真实组/租户/区域声明与实际 IdP 测试租户未确认 | M6；IdP 测试/生产环境可用，完成企业 IdP/AD 对接、break-glass 现场演练与目标环境验证 |
| 生产 KMS/Vault | 外部服务 | 本地标准组件/契约测试验证适配代码路径；未接入企业服务 | 产品、接口、权限与测试环境未定 | M6；外部服务可用，完成轮换、历史读取、故障演练与现场证据 |
| APM、日志与外部告警通道 | 采购/集群 | 本地 Prometheus、告警规则与占位约定 | 产品选型、接收渠道与集群权限未定 | M6；选型确认、接入凭证与告警演练完成 |
| 多厂商设备与固件档位 | 实验环境 | 仅单个华为 VRP 档位已验证；矩阵内 P0 功能缺口由 M2-04 关闭 | 试点所需新增设备、固件与实验网段未提供 | M6（新增档位现场验收）；M2-04 负责既有范围矩阵与代码缺口 |
| 试点规模与脱敏负载 | 业务输入 | 仅有 2,000 终端本地基线 | 试点终端规模、场景与合成/脱敏数据口径未定 | M6；M2-07 仅固化本地回归基线，目标环境负载口径在 M6 确认 |

### 4.3 M6 现场验收需提供的信息

> 仅适用于 4.2 的未就绪项；凭证、口令与真实联系人一律通过 Secret 或脱敏方式提供，禁止写入仓库、Issue 或 PR。

| 输入 | 用途 | 备注 |
|---|---|---|
| 目标部署形态与目标主机/集群（默认 D/E 最小试点，或 A/B/C） | M6 部署、灾备与容量验证 | D/E 必须完成逐环境风险接受；A/B/C 按 [deployment-topologies.md](deployment-topologies.md) 对应最小约束 |
| 目标主机/集群访问方式、命名空间与配额 | M6 部署与灾备 | 需 TLS、监控采集与存储权限；本地开发机不等同目标环境 |
| 企业 IdP 产品、协议配置、组/租户声明与测试账号 | M6 身份现场联调 | 仅提供 Secret 引用；明确 break-glass 保管与双人审批 |
| KMS/Vault 产品、接口、权限与测试环境 | M6 密钥现场联调 | 含轮换、故障与历史读取演练条件 |
| APM/日志产品选型与接入凭证 | M6 可观测现场接入 | 说明保留周期与费用归属 |
| 外部告警接收渠道与升级对象 | M6 告警演练 | 脱敏别名即可，不写入真实联系人 |
| 试点设备/固件清单、实验网段与访问凭证 | M6 试点设备验收 | 凭证走 Secret，明确网络范围与回滚方式 |
| 试点规模、业务场景与数据口径 | M6 容量与试点验收 | 可使用合成数据，需确认负载模型 |

## 5. 风险

| 风险 | 影响 | 应对 |
|---|---|---|
| 本地/标准组件验证结果被外推为目标环境生产就绪 | 上线与验收失真 | 明确 M2 只证明本地可复现代码路径；目标环境证据统一在 M6 取得，不得提前宣称生产就绪 |
| 生产就绪验证后移到 M4，环境差异或配置漂移在后期暴露 | 返工、试点延期 | M2 用本地标准 IdP/Vault 与真实契约/反例测试验证适配层；M6 入口前冻结目标形态、环境与输入清单 |
| M2 范围重新基线被误解为降低安全/数据主权门禁 | 合规与审计风险 | 安全底线不下移：OIDC/KMS 适配、生产 profile 禁桩、L3 脱敏、审计链、不可变 digest 仍为 M2 验收项 |
| 把试点支持矩阵外能力当成已支持 | 上线范围失控、验收失真 | M2-04 冻结矩阵；矩阵外能力在 API/文档/门户明确边界或走 ADR 豁免 |
| 试点使用真实敏感数据 | 泄露与合规风险 | M2 仅使用本地/合成数据；生产 profile 禁止测试桩；M6 现场严格遵守 L3 脱敏与审计要求 |
| 外部评审或高危漏洞阻塞发布 | 无法 Go/No-Go | 持续按 D8 复核触发条件；高危漏洞零容忍；无法关闭项停止推进并请求人类决策 |

## 6. 验收记录

2026-12-23 完成 M2 功能与代码基线收口验收，代码验证基线 `main@a94ea85df1019685c664e0b233dc591d3296d66f`（可执行代码等价正式 Release v0.6.1 `main@6ec88e3`），main CI run 51291509044 success。验收结论、命令矩阵、环境、人工抽查、M6 移交清单与边界见 [m2-acceptance.md](m2-acceptance.md)：

| 门禁 | 结论 | 主要证据（本地 `.artifacts/` 不入 Git） |
|---|---|---|
| G-M2-01 部署配置与最小生产基线 | 通过 | `main@454b479` 本地 k3d staging 三角色 digest、迁移 2/11 幂等、四类 smoke（[staging-k3s.md](staging-k3s.md) §11）；当前基线 Helm/Compose/K3s 脚本静态测试 PASS |
| G-M2-02 身份与密钥代码路径 | 通过 | 本地标准 OIDC 测试 IdP、break-glass、Vault Transit/KMS 契约与拒绝用例、HMAC 盐 KDF/双写/重建、生产 profile 禁桩断言；当前基线 `verify-strict` PASS |
| G-M2-03 可观测与告警代码路径 | 通过 | 本地 Compose 可观测/告警演练 `.artifacts/m2-03-obs/`、本地 k3d ServiceMonitor `.artifacts/m2-03-k3d/`、`test_observability.py`/`test_helm.py` PASS |
| G-M2-04 R1 缺口与支持矩阵 | 通过 | 支持矩阵 V1.19；GAP-M2-04-01～04（#188～#191）全部关闭；当前基线主链与隔离/审计回归 PASS |
| G-M2-05 备份恢复与灾备脚本 | 通过 | `main@454b479` 本地 k3d 备份-恢复演练（68.698 s/69.144 s）并继续处置与审计（[recovery-drill.md](recovery-drill.md) §4、`.artifacts/m2-05-k3s/`）；runbook §5.2～§5.6 与 F-06 清单 |
| G-M2-06 供应链与安全 | 通过 | 正式 Release [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1) 7 资产/4 镜像 digest/cosign/SBOM attestation、Trivy 高危门禁、GitHub 安全告警清零、D8 复核与 F-07 关闭（`.artifacts/m2-06-*`） |
| G-M2-07 本地容量与 SLO 回归基线 | 通过 | `main@1b78954` 本地 Compose 2,000 终端回归（检测 P95 226.614 ms、处置 P95 1776.708 ms、API 读 P95 ≤ 9.836 ms、成功率 100%、积压 0）；[perf-baseline.md](perf-baseline.md) |
| G-M2-08 M2 收口与输入移交 | 通过 | 当前基线 `make verify-strict`、11+58 项静态/发布/可观测/Helm 测试、`make smoke`、人工抽查（`.artifacts/m2-08/`）；本报告与 §7 复盘 |

**Go/No-Go**：M2 功能与代码基线 **Go**；目标生产环境与单区域试点上线仍为 **No-Go（未验证）**，按 M6 执行现场验收与逐环境风险接受；M3 保持 planned，不提前宣称完成。目标环境部署、企业 IdP/KMS/APM 现场联调、HA/灾备、目标环境容量/SLO 与试点上线验收记录在 M6 填写。

## 7. 复盘与改进

| 编号 | 发现 | 改进项 | 归属与状态 |
|---|---|---|---|
| R-M2-01 | 本地 k3d 复验暴露审批中断恢复缺陷与 K3s 备份/恢复脚本 FORCE RLS 账号、`--dbname` 问题 | 修复 #232/PR #233 与 K3s 脚本，并纳入单测、PostgreSQL 集成测试与 `test_k3s_single.py` 回归 | 已修复并纳入当前基线；目标环境由 M6 复验 |
| R-M2-02 | 发布演练暴露基础镜像高危漏洞、Tomcat CVE 与 Chart 打包缺 digest | Trivy `CRITICAL,HIGH` 阻断前置于签名前、`finalize-release` 自校验、`verify-release.sh CHECK_IMAGES=1` 与发布脚本 fixture/actionlint 纳入 CI | 已修复（PR #236/#237）；依赖/漏洞升级进入持续轨道 |
| R-M2-03 | `make smoke` 产物目录固定挂载导致自定义 `E2E_ARTIFACT_DIR` 失败；人工抽查脚本误用 `items` 字段名 | 在 runbook §3.7 固化 `make smoke` 产物路径与清理命令；抽检脚本按响应 schema 校验 `records` 并输出响应 keys | 已记录于 [m2-acceptance.md](m2-acceptance.md) 与 runbook；持续轨道维护 |
| R-M2-04 | M2 重新基线后各工作包证据位于不同冻结 SHA | 采用“当前基线回归 + 工作包冻结 SHA/边界”双轨证据矩阵（[m2-acceptance.md](m2-acceptance.md) §3），M3-10/M4-07 验收沿用 | 已在本报告落地；M3/M4 验收模板沿用 |

遗留项归属：无未关闭 M2 缺陷；R2/M3 能力按 [milestone-3-issues.md](milestone-3-issues.md) M3-01～M3-10 在 M2 收口后创建 Issue；R3/M4 与 M6 目标环境项按 [milestone-6-issues.md](milestone-6-issues.md) 在 M4 启动前冻结 Issue；D8/F-05/F-06 与依赖/文档保鲜由持续轨道跟踪。

## 8. 决策落实

- D1：2026-12-23 按 ADR-0008 修订为支持 A/B/C 三种部署形态、默认推荐 C；按 ADR-0009/ADR-0010 增加 Compose D 与 K3s E；2026-12-23 M2 重新基线后，D/E 明确为单区域试点默认最小规模生产形态（M6 目标主机验收 + 逐环境风险接受），A/B/C 用于需要高可用或中大规模的场景；M2-01 仅验证本地可复现的部署配置与脚本。
- D2：按 ADR-0006 采用 OIDC + AD/LDAP 联邦与 break-glass；M2-02 在本地标准 IdP/兼容实现验证代码路径与拒绝用例，企业现场联调归 M6；生产禁用测试桩。
- D3：2026-12-23 按 ADR-0008 修订为按部署形态选择中间件（A 全托管、B 全自建 HA、C 中心托管 + 区域自建单机/3 节点，默认推荐 C；D/E 单机中间件按 ADR-0010 风险接受）；M2-05 验证本地备份恢复脚本与演练，目标环境备份、RPO/RTO 与高可用目标在 M6 验证。
- D4：首个华为 VRP 档位已关闭；新增设备/固件按 M2-04 支持矩阵与 M6 现场验收管理，不外推为全厂商覆盖。
- D5：按等保三级、审计热数据 180 天 + WORM 默认 3 年、L3 不出域执行；WORM 归档建设归 M3，M2 不降低隔离与审计约束。
- D7：M1 已按单区域单租户 MVP 完成；M2 只做 R1 功能与本地可验证生产级代码路径；多区域与联邦查询归 M3；目标生产环境单区域试点上线归 M6。
- D8：维持内部自查；M2-06 按触发条件复核外部评审需求，未触发时不启动外部渗透与等保测评。

## 9. 原 M2 条目迁移映射与修订记录

| 原条目（V1.0） | M2（V2.0）保留范围 | 迁移至 M6 的目标环境部分 |
|---|---|---|
| M2-01 目标生产形态环境与部署基线 | 部署配置、D/E 与 A/B/C 最小生产基线本地/静态/模拟验证 | 目标主机/集群实际部署、TLS 签发、GitOps 与迁移现场幂等 |
| M2-02 真实身份与密钥生产接入 | OIDC/AD、break-glass、外部 KMS/Vault 适配代码与本地标准组件/契约验证 | 企业 IdP/AD 与生产 KMS/Vault 现场接入、轮换/故障/历史读取现场演练 |
| M2-03 可观测性与外部告警 | 指标/日志/追踪、ServiceMonitor 模板、告警规则与通知降级本地验证 | APM/日志产品接入、外部告警通道可达与目标集群采集演练 |
| M2-04 R1 缺口关闭与支持矩阵 | 保持（R1 功能缺口与支持矩阵冻结） | 新增试点设备/固件档位现场验收 |
| M2-05 高可用、备份与灾备 | 备份/恢复/重建脚本与本地恢复演练、单点风险清单 | 目标环境 HA 故障切换、RPO/RTO 证据与 D/E 逐环境风险接受 |
| M2-06 供应链与安全就绪 | 镜像/SBOM/签名、漏洞与密钥门禁、发布脚本回归、D8 复核 | 目标环境发布/回滚现场演练 |
| M2-07 目标环境容量与 SLO 基线 | 本地/测试环境 2,000 终端回归基线、容量模型草稿与边界 | 目标环境试点规模容量、SLO 基线与证据 |
| M2-08 单区域试点上线与验收 | M2 功能与代码基线收口验收、M6 输入移交 | 目标环境单区域试点上线、人工抽查与 Go/No-Go 验收 |

| 版本 | 日期 | 说明 |
|---|---|---|
| V1.0 | 2026-12-22 | 首次建立 M2 清单（R1 产品化与单区域生产试点） |
| V2.0 | 2026-12-23 | 按项目决策重新基线：M2 聚焦 R1 功能完备与本地可验证生产级代码路径；目标环境部署、现场身份/KMS/APM 接入、HA/灾备、容量/SLO 与试点上线 Go/No-Go 迁移至 M6；D/E 明确为单区域试点默认最小试点形态；安全与数据主权底线不下移 |
| V2.1 | 2026-12-23 | M2-02 本地代码路径验收收口（#182 关闭）；M2-07 在 `main@1b78954` 完成 2,000 终端本地回归、容量模型草稿与 SLO 基线说明 |
| V2.2 | 2026-12-23 | M2-01 在 `main@454b479` 完成本地 k3d staging 当前基线复验与迁移 2/11 幂等，关闭复验缺陷 #232；M2-05 完成本地 k3d 备份-恢复演练、修复 K3s 备份/恢复脚本 RLS 与 `--dbname` 缺陷并补齐 runbook §5.4/§5.5 F-06 风险清单 |
| V2.3 | 2026-12-23 | M2-03 完成本地可观测/告警代码路径与演练证据：维护窗口延迟通知与 `alert.notification.deferred` 审计、Webhook HMAC 签名与失败降级、容量类 Prometheus 告警规则、Compose 演练（trace 全链、日志/指标脱敏、死信告警 firing、Alertmanager 静默）、本地 k3d ServiceMonitor 对象验证与可观测静态测试；目标 APM/外部通道/集群采集仍归 M6 |
| V2.4 | 2026-12-23 | M2-06 补齐发布供应链门禁与静态/合成 fixture 验证：发布流水线新增 Trivy 高危阻断、SPDX SBOM attestation 校验、finalize 自校验；verify-release 支持 CHECK_IMAGES 的签名/attestation/架构校验与身份覆盖；新增发布工作流静态测试并接入 CI；完成 GitHub 高危漏洞/密钥扫描/分支保护/prod 审批环境与 D8 复核；正式 0.6.0 Release 资产与 prod 审批待发布 PR 合并后验证 |
| V2.5 | 2026-12-23 | M2-06 完成：修复 v0.6.0 演练暴露的镜像基础包漏洞/Tomcat CVE 与 Chart 打包 digest 问题后，release v0.6.1 经 prod 审批正式发布，7 个资产、4 镜像不可变 digest、cosign 签名与 SPDX SBOM attestation、多架构与 `verify-release.sh` 校验全部通过；更新 G-M2-06 与 M2-06 勾选及边界（目标环境发布/回滚仍归 M6） |
| V2.6 | 2026-12-23 | M2-08 收口完成：在 `main@a94ea85` 重跑 `make verify-strict`、静态/发布/可观测/Helm 测试、`make smoke` 真实主链与人工抽查 PASS；归档 [m2-acceptance.md](m2-acceptance.md)（G-M2-01～G-M2-08 结论、Go/No-Go、残余风险、M6 输入移交与复盘）；补齐 G-M2-03/G-M2-04/M2-04/M2-08 勾选与 §6/§7；M2 标记已完成，M3 保持 planned，目标环境与试点上线仍归 M6 |
