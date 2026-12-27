# M2 功能与代码基线收口验收报告（#184）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M2-ACC-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-23 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 代码验证基线 | `main@a94ea85df1019685c664e0b233dc591d3296d66f`（`docs(m2): 记录 M2-06 v0.6.1 正式发布与供应链验收证据 (#239)`；可执行代码等价于正式 Release v0.6.1 的 `main@6ec88e3`，本基线仅新增文档/证据记录） |
| 代码基线 CI | main CI run [51291509044](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51291509044)（`headSha=a94ea85`）success；`main` 分支保护 8 项必需检查继续生效 |
| 环境 | Linux 6.8.0 x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；Go 1.22.2；Java 17.0.21.1；Node v22.24.0；k3d v5.9.0；Helm v3.16.4；本地 Compose 与本地单节点 k3d（K3s） |
| 验收口径 | [milestone-2-issues.md](milestone-2-issues.md) G-M2-01～G-M2-08、§6/§7；[roadmap.md](roadmap.md) §5.2/§6；[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) V1.19；系统设计 §12.4/§13/§14.1；playbook G5/G6 |
| 验收范围 | M2 功能与生产级代码路径在本地/标准组件环境的可复现证据；目标生产环境部署、企业 IdP/KMS/APM 现场接入、HA/灾备、容量/SLO 与单区域试点上线 Go/No-Go 不在本报告验收范围内（归 [M6](milestone-6-issues.md)） |
| 日期说明 | 2026-12-23（Asia/Shanghai） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 验收结论（Go/No-Go）

**结论：M2 功能与代码基线 Go（通过），代码验证基线 `main@a94ea85`。**

- G-M2-01～G-M2-07 全部满足各自门禁的可验证状态，G-M2-08 收口条件满足；M2 各工作包证据均绑定代码基线 SHA、可重复命令、本地/标准组件环境与边界。
- 当前基线 `a94ea85` 上重新执行 `make verify-strict`、静态/发布/可观测/Helm/Compose/K3s 测试与 docs 检查、`make smoke` 真实主链和人工抽查全部 PASS。
- M2 只证明“R1 功能与生产级代码路径在本地/标准组件环境可复现”，不包含目标生产环境就绪或试点上线结论。**目标生产环境与单区域试点上线仍为 No-Go（未验证），按 M6 执行现场验收并逐环境风险接受。**
- 不发布 M2 验收专用新版本；M2 可执行代码对应正式 Release v0.6.1（`main@6ec88e3`）的 7 个资产、4 镜像不可变 digest、cosign 签名与 SPDX SBOM attestation；v0.6.0 及更早历史发布不作为验收资产。
- M3 保持 planned，仅在 M2 标记 done 后按 [roadmap.md](roadmap.md) §6/§8 进入准备；M4 保持滚动规划，目标环境验证由 M6 承接；不把 M2 收口写成 M3 多区域或 M4 规模化完成。
- 本验收报告所在 docs-only PR 不改变可执行代码；合并后 main CI 结果与合并 SHA 回填 #184/#179，全部可执行代码证据仍绑定 `main@a94ea85`。

## 2. 当前基线命令矩阵（`main@a94ea85`）

| 命令 | 结果 | 原始证据（本地 `.artifacts/`，不入 Git） |
|---|---|---|
| `make verify-strict` | PASS（RC=0）：契约 9 OpenAPI / 3 Proto / 2 Event strict；前端 4 文件 26 tests + build；控制面 241 tests 0 failures + JaCoCo `All coverage checks have been met`；数据面 `go vet`/`go test -race`/`go build` 通过；算法 15 tests、覆盖率 98.39% | `.artifacts/m2-08/verify-strict.log` |
| `python3 scripts/check_docs.py` | PASS：规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步与版本连续性 | `.artifacts/m2-08/static-tests.log` |
| `python3 -m unittest scripts/test_check_docs.py scripts/test_check_pr.py` | PASS：11 tests OK | `.artifacts/m2-08/static-tests.log` |
| `python3 scripts/release/test_release_scripts.py`、`test_release_workflow.py`、`test_observability.py`、`test_helm.py`、`test_compose_prod.py`、`test_k3s_single.py`；`helm lint deploy/helm/tcgp` | PASS：58 tests OK；1 chart linted，0 failed | `.artifacts/m2-08/static-tests.log` |
| `make smoke`（真实 Syslog + HTTP Pull 主链） | PASS：真实规则发布、双入口与重复幂等、审批通过/拒绝/逾期/生效窗口到期自动回滚、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→重启恢复、告警生命周期/通知与审计、Outbox/Kafka 契约脱敏 `results=9 published=9 unpublished=0`；`ingest received=60 emitted=60 dead_lettered=0`；`detection results_produced=3 results_deduplicated=57 outbox_published=3 outbox_failed=5 outbox_retries=12 within_budget=True`（Kafka 首次自动建主题产生瞬态重试，最终无丢失） | `.artifacts/m2-08/make-smoke.log`；Compose 产物 `.artifacts/e2e/` |
| 运行中栈人工抽查（`tcgp-mainline-e2e`） | PASS：控制面/数据面 health UP；AUDITOR 调用 `/api/v1/audit:verify` 双链 `valid=true`（control-plane length 13 / data-plane length 34）；审计 trace 查询 `total=3`；VIEWER 读取设备敏感字段 403 `AUTHZ_403`（缺 `device:sensitive:read`）；OPERATOR 授权读取 `mac` 返回脱敏值并写入审计（control-plane 链 13→16）；告警列表 `total=7`；敏感访问后双链仍 `valid=true` | `.artifacts/m2-08/spot-check.log` |
| 本地 mainline Compose 栈清理 | 已执行 `docker compose ... down -v --remove-orphans`，容器/卷已清理 | 本地执行记录 |

> 说明：`make smoke` 的 pull-fixture 挂载固定为 `${ROOT_DIR}/.artifacts/e2e:/artifacts`，不能把 `E2E_ARTIFACT_DIR` 改到其他目录，否则 HTTP Pull fixture 读不到本轮 `http-records.json`。人工抽查日志中 audit trace 行因统计脚本取 `items` 字段显示 0，实际响应字段为 `records`（`total=3`，已核对响应 keys 为 `limit/nextCursor/page/pageSize/records/total`），不影响权限、脱敏与审计校验结论。所有本地 `.artifacts/` 目录被 `.gitignore` 忽略，不写入 Git。

## 3. 门禁逐项结论（G-M2-01～G-M2-08）

> M2 各工作包按其完成时的代码基线冻结证据；M2-08 在当前基线 `a94ea85` 重新执行核心门禁回归与人工抽查。历史专项证据 SHA 与当前基线差异已在各条目标注，不能替代目标环境证据，也不外推为 M6 结论。

### G-M2-01 部署配置与最小生产基线（通过）

- **结论**：A/B/C Helm values、Argo CD 清单、NetworkPolicy、迁移 Job、生产预检与 D/E 生产 Compose/最小 values/预检/安装/备份恢复脚本具备；生产 profile fail-closed，无 `latest` 与明文密钥。
- **证据**：
  - `main@454b479` 本地单节点 k3d staging：三角色镜像按不可变 digest 升级，数据面迁移 8→11（V9 审批/V10 告警生命周期/V11 HMAC 盐轮换），重复 Helm 升级幂等（`Schema "public" is up to date. No migration necessary.`，迁移计数 2/11），主链/授权/Web/恢复四类 smoke PASS；复验发现的审批中断恢复缺陷 #232 已修复（PR #233）。见 [staging-k3s.md](staging-k3s.md) §11、`.artifacts/m2-01-staging/`。
  - 当前基线静态/脚本回归：`test_helm.py`、`test_compose_prod.py`、`test_k3s_single.py`、`test_release_scripts.py`、`preflight-production.sh` 与 `helm lint` PASS（`.artifacts/m2-08/static-tests.log`）。
- **边界**：目标主机/集群实际部署、TLS 签发、目标环境 Ingress/GitOps 与迁移现场幂等归 M6。

### G-M2-02 身份与密钥代码路径（通过）

- **结论**：OIDC/AD 联邦、break-glass 与外部 KMS/Vault 适配代码路径完成并经本地标准组件或协议级契约测试验证；生产 profile 禁用测试桩与 fake KMS 并有配置断言；轮换、历史读取与依赖故障 fail-closed 有反例测试。
- **证据**：
  - 本地标准 OIDC 测试 IdP 验证 Authorization Code + PKCE、发现文档/JWKS 校验与轮换、组映射/最小权限/ADMIN 独占/缺组与缺 MFA 拒绝、租户/区域声明、HttpOnly+Secure+SameSite=Lax 会话 Cookie、双提交 CSRF、RP-initiated 登出与刷新令牌轮换（#207/#208）；当前基线 `verify-strict` 中 OIDC/break-glass 相关测试通过（`.artifacts/m2-08/verify-strict.log`）。
  - break-glass：PBKDF2 校验器 Secret 文件、OIDC ADMIN 双人审批（请求人不可自批）、24h TTL/过期、应急会话全操作审计与 P1（CRITICAL）告警、紧急吊销即时失效（runbook §7.3.3）。
  - 外部 KMS/Vault：Vault Transit 适配器（HTTPS/CA、token/namespace、轮换/历史读取/懒重加密、版本篡改、503/403/取消超时 fail-closed）；HMAC 盐 `KDF(租户主密钥, region_id)` 派生、版本化与双写窗口（V11 过渡列双写双读）、`dataplane rebuild-hmac` 分批校验重建与不可映射 fail-closed（runbook §7.3.2）。
  - 生产 profile 禁桩与禁 `L3_FAKE_KMS_*` 配置断言、越权/跨租户/跨区域反例测试通过。
- **边界**：企业真实 IdP/AD、生产 MFA 策略、外部 Vault 现场联调、多副本共享状态与离线审批现场流程归 M6；本地/测试使用 fake KMS 与本地标准组件验证代码路径；V11 过渡列 contract 清理按 M6/后续迁移管理。

### G-M2-03 可观测与告警代码路径（通过）

- **结论**：指标、结构化日志、全链路追踪、ServiceMonitor 模板、告警规则与通知降级代码路径在本地验证，敏感字段脱敏，关键告警（对账、投递、处置、证书、容量）规则与本地演练留痕齐备。
- **证据**：
  - 本地 Compose 演练 `bash scripts/release/observability-drill.sh` PASS（基于 `main@2b19f1e` + M2-03 本地验证改动，产物 `.artifacts/m2-03-obs/`）：Prometheus 3 个抓取 job UP、15 条规则加载；死信容量告警 `IngestDeadLetterHigh` firing 并经 Alertmanager 路由与静默；签名 Webhook（`ALERT_WEBHOOK_SECRET`）对处置失败告警连续 3 次 500 后状态 `FAILED`、降级日志渠道写摘要、生成 `NOTIFICATION_FAILED` 告警与 `alert.notification.failed` 审计；`ALERT_MAINTENANCE_WINDOWS` 命中容量告警时保留告警/事件、写 `alert.notification.deferred` 审计并延迟到窗口结束补发成功；采集→检测→Outbox→处置→终态审计 `trace_id` 一致，数据面 JSON 日志携带 trace_id 且 `remote_addr`/MAC/IP/hostname 脱敏，指标不含 L3 明文。
  - 本地 k3d `tcgp-staging` 临时安装 ServiceMonitor CRD 后验证 control-plane `/actuator/prometheus` 与 data-plane `/metrics` ServiceMonitor dry-run/apply，frontend 启动被拒（`.artifacts/m2-03-k3d/`）。
  - `test_observability.py` 与 `test_helm.py` 在当前基线通过（`.artifacts/m2-08/static-tests.log`）；Go 单元与 PostgreSQL 集成测试覆盖维护窗口、Webhook 签名、对账/投递/处置/证书/容量告警。
- **边界**：商业 APM/日志平台、真实外部告警通道可达性、目标集群 ServiceMonitor 采集与多副本告警演练归 M6；完整 SLO/错误预算归 M4。

### G-M2-04 R1 缺口与支持矩阵（通过）

- **结论**：R1 试点支持矩阵已冻结（[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) V1.19），矩阵内 P0 功能缺口全部关闭；矩阵外能力有明确边界，不写成已支持。
- **证据**：
  - 矩阵基于系统设计 §15 与试点场景冻结接入协议、身份能力、规则/策略、告警、审计、门户与设备厂商/固件档位；P0 缺口 GAP-M2-04-01～04 全部关闭：#188（Syslog TLS 与 HTTP Pull TLS/mTLS）、#189（#199/#201/#202 高风险审批/双人复核/生效窗口/自动到期）、#190（#204/#205 告警状态机/通知闭环）、#191（字段字典与合成 golden 样例回归）。
  - 矩阵外能力（其他采集协议、高级名单、联邦查询、WORM 归档、报表订阅、行为基线等）明确标注未支持/后续 M3/M4，不降低 M1 租户/区域隔离、L3 默认脱敏与审计约束。
  - 当前基线 `make smoke` 与 `verify-strict` 继续覆盖审批闭环、告警生命周期、隔离与审计回归（`.artifacts/m2-08/make-smoke.log`、`.artifacts/m2-08/verify-strict.log`）。
- **边界**：新增试点设备/固件档位的现场验收归 M6；矩阵外 R2/R3 能力归 M3/M4。

### G-M2-05 备份恢复与灾备脚本（通过）

- **结论**：备份、恢复、重建脚本及操作手册覆盖 A/B/C 与 D/E；本地 k3d 完成备份-恢复演练并验证恢复后可继续处置与审计；关键单点风险有清单与补偿措施。
- **证据**：
  - `main@454b479` 本地单节点 k3d staging 备份-恢复演练 PASS：备份产物校验与 `manifest.txt`（`secrets_included=false`）、篡改备份拒绝、恢复前缩容/恢复后重启、恢复后控制面/区域核心表计数与备份时点一致、备份后事件回退、区域审计前缀指纹一致、双链 `valid=true`，并继续完成新事件检测→审批→处置 `EFFECTIVE`→终态审计与 Outbox 排空；备份 68.698 s、恢复 69.144 s（含临时 Pod 生命周期，不代表目标环境 RTO）。
  - 演练暴露并修复 K3s 脚本 `FORCE ROW LEVEL SECURITY` 独立备份账号（`tcgp-db-backup` 临时 Pod 挂载）与 `pg_restore --dbname` 缺陷，同步 `preflight-k3s-single.sh` 与 `test_k3s_single.py`。
  - runbook §5.2～§5.6 覆盖目标环境清单、Compose D、K3s E 备份恢复步骤与 F-06 单点风险清单/补偿措施；证据见 [recovery-drill.md](recovery-drill.md) §4、`.artifacts/m2-05-k3s/`、`.artifacts/m2-05-k3s-drill.log`。
- **边界**：目标环境 HA 故障切换、RPO/RTO 验收与 D/E 逐环境风险接受归 M6；单节点备份不等同多节点高可用。

### G-M2-06 供应链与安全（通过）

- **结论**：镜像签名、SBOM、不可变 digest、漏洞与密钥门禁通过，无未处理高危漏洞；发布脚本与产物校验有 CI/本地回归；D8 触发条件已复核。
- **证据**：
  - 正式 Release [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1)（`main@6ec88e3`，release workflow run 51287754623，经 `prod` Environment 审批）：7 个资产齐全（4 镜像 SPDX SBOM、前端包、Helm Chart 0.6.1、`release-digests.txt`），4 镜像固定 sha256 digest，cosign 签名与 SPDX SBOM attestation、多架构校验通过；`verify-release.sh v0.6.1` 与 `CHECK_IMAGES=1` 通过（`.artifacts/m2-06-release/`、`.artifacts/m2-06-release-061.log`）。
  - 发布流水线 Trivy `CRITICAL,HIGH` 阻断门禁（使用 `aquasecurity/trivy-action@0.35.0`）、`finalize-release` 自校验、合成 fixture 与 actionlint 回归通过；`test_release_scripts.py`/`test_release_workflow.py` 当前基线 PASS（`.artifacts/m2-08/static-tests.log`）。
  - GitHub 安全核查：Dependabot 开放 high/critical 0、Code Scanning 0、Secret Scanning 0，分支保护 8 项必需检查与 `prod` required reviewer 生效；D8 复核维持选项 A，F-07 已关闭（[internal-review-2026-12.md](security/internal-review-2026-12.md)、`.artifacts/m2-06-supply-chain/`）。
- **边界**：目标环境发布/回滚现场演练归 M6；外部渗透与正式等保测评按 D8 触发条件管理，当前未触发。

### G-M2-07 本地容量与 SLO 回归基线（通过）

- **结论**：本地/测试环境形成 2,000 终端试点规模检测/处置时延、API 时延、错误率、积压与容量回归基线，环境与边界明确；不替代 M3 的 1 万终端或 M6 目标环境容量验收。
- **证据**：`main@1b78954` 本地 Compose 2,000 终端主链回归（Syslog/HTTP Pull 各 1,000，90 s 窗口、约 22.2 事件/秒）PASS：事件/结果/处置/生效/终态审计 2000/2000/2000/2000/2000，检测 P95 226.614 ms、处置回读 P95 1776.708 ms、API 读 P95 ≤ 9.836 ms、成功率 100%、Outbox 最终未发布 0、错误率与死信/告警 0；容量模型草稿与本地 SLO 回归基线见 [perf-baseline.md](perf-baseline.md)、`.artifacts/perf-m2-1b78954/`。
- **边界**：本地 Compose + 模拟适配器结果，不代表生产硬件、跨主机中间件或 NFR-PERF-03 50,000 EPS 峰值；目标环境试点容量与 SLO 基线归 M6，1 万终端归 M3。

### G-M2-08 M2 收口与输入移交（通过）

- **结论**：R1 主链、角色/权限、L3 脱敏、审计校验、回滚、告警规则与本地备份恢复演练在当前基线复验通过，人工抽查记录完整；运行手册、操作手册、回滚步骤、值班升级与残余风险清单齐备；验收报告绑定 SHA、命令、环境与边界；已向 M6 移交生产就绪输入清单；M2 退出条件无静默豁免。
- **证据**：本报告 §2 当前基线命令矩阵与 §4 人工抽查记录；M2-01～M2-07 专项证据见 §3；文档同步见 [milestone-2-issues.md](milestone-2-issues.md) V2.6、[roadmap.md](roadmap.md) V1.2、[m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) V1.19 与 [README.md](../README.md)。

## 4. 人工抽查记录（当前基线 `main@a94ea85`）

在 `make smoke` 后保留的本地 `tcgp-mainline-e2e` Compose 栈上执行人工抽查，原始输出 `.artifacts/m2-08/spot-check.log`：

| 抽查项 | 操作 | 结果 |
|---|---|---|
| 服务健康 | 请求控制面与数据面 `/api/v1/health` | 均 `status=UP`（控制面 version 0.1.0；数据面 region_id 匹配） |
| 双链审计校验 | 以 AUDITOR 调用 `/api/v1/audit:verify` | `valid=true`；control-plane length 13、data-plane length 34，`problems=[]` |
| 审计追溯查询 | 查询 trace 相关审计记录 | `total=3`（响应字段 `records`，分页 `page=1/pageSize=10`） |
| 角色/权限边界 | 以 VIEWER 读取设备敏感字段 `mac` | 403 `AUTHZ_403`，缺 `device:sensitive:read` 权限 |
| L3 脱敏与审计 | 以 OPERATOR 授权读取 `mac` | 返回 `auditRecorded/auditStatus/deviceIdHash/field/revealedAt/value`，`value_shape=masked`（不输出明文），写入审计 |
| 审计链增量校验 | 敏感访问后再次 `/api/v1/audit:verify` | 双链仍 `valid=true`；control-plane length 13→16，data-plane 34 不变 |
| 告警规则/告警数据 | 查询告警列表 | `total=7`（返回 5 条分页项） |
| 主链回滚与恢复 | `make smoke` 场景 | 拒绝审批不可生效；生效窗口到期自动回滚并审计；逾期自动失效；设备拒绝 FAILED；回读不一致 ROLLED_BACK；TIMEOUT→RETRYING→重启恢复；告警 ACK/ESCALATE/RESOLVE/CLOSE 全生命周期与通知/审计完整 |
| 本地备份恢复演练 | 归属 M2-05（`main@454b479`） | 恢复后计数与审计前缀一致，继续完成检测→审批→处置与审计（见 G-M2-05） |

## 5. 文档、运行手册与回滚/值班/残余风险齐备性

| 文档 | 覆盖内容 | 结论 |
|---|---|---|
| [runbook.md](runbook.md) | 本地启动/健康检查/发布与回滚（§3/§4）、告警分级与处置入口/维护窗口（§5.1/§5.1.1）、A/B/C 与 D/E 备份恢复/故障切换与 F-06 单点风险（§5.2～§5.6）、值班与升级（§6）、外部阻塞与目标能力（§7） | 齐备 |
| [m2-pilot-support-matrix.md](m2-pilot-support-matrix.md) | 试点冻结范围、R1 支持矩阵、P0 缺口关闭记录、边界与不移项 | 齐备（V1.19） |
| [staging-k3s.md](staging-k3s.md) / [recovery-drill.md](recovery-drill.md) | 本地 k3d 部署复验与备份恢复演练操作、验证点与边界 | 齐备 |
| [perf-baseline.md](perf-baseline.md) | 2,000 终端本地回归基线、容量模型草稿与不外推边界 | 齐备 |
| [internal-review-2026-12.md](security/internal-review-2026-12.md) | F-05/F-06/F-07 状态、D8 复核与残余风险 | 齐备 |
| [deployment-topologies.md](deployment-topologies.md) / [decision-list.md](decision-list.md) | A/B/C/D/E 形态与最小生产基线、D1～D8 决策落实 | 齐备 |
| [m2-acceptance.md](m2-acceptance.md) | 本验收报告、Go/No-Go、M6 输入清单、残余风险与复盘 | 本次归档 |

## 6. 向 M6 移交的生产就绪输入清单

M2-08 不执行目标环境验收；以下输入移交 [milestone-6-issues.md](milestone-6-issues.md) M6，现场验收前保持未验证状态：

| 类别 | 移交内容 | 来源/边界 |
|---|---|---|
| 目标环境与形态 | 目标主机/集群访问方式、命名空间、配额、网络与 TLS/备份存储；选定 D/E（默认最小试点，逐环境风险接受）或 A/B/C | 输入项见 [milestone-2-issues.md](milestone-2-issues.md) §4.2/§4.3；配置与预检脚本已就绪但目标环境未验证 |
| 已验证制品 | 正式 Release v0.6.1 的 7 个资产、4 镜像不可变 digest、cosign 签名/SPDX SBOM attestation、`verify-release.sh` 校验记录 | [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1)、`.artifacts/m2-06-release/` |
| 部署配置与脚本 | A/B/C Helm values/Argo CD/NetworkPolicy/迁移 Job/预检；D/E Compose/K3s 最小 values、预检/安装/备份恢复脚本 | 本地/静态验证通过；目标环境部署/TLS/GitOps/迁移幂等由 M6 验收 |
| 身份与密钥 | OIDC/AD、break-glass、Vault Transit 适配代码及本地标准组件/契约测试；生产 profile 禁桩断言；runbook §7.3.1～§7.3.3 接入手册 | 企业 IdP/AD、生产 KMS/Vault、多副本共享状态与离线审批现场流程待接入与演练 |
| 可观测与告警 | Prometheus 规则（含容量类）、ServiceMonitor 模板、Webhook 签名/失败降级/维护窗口延迟通知、告警分级与处置入口、`observability-drill.sh` | 本地 Compose/k3d 演练通过；商业 APM/日志/外部告警通道与目标集群采集待现场接入 |
| 备份恢复与风险清单 | A/B/C 与 D/E 备份/恢复/重建步骤、本地 k3d 演练记录、F-06 单点风险清单与补偿措施 | runbook §5.2～§5.6、[recovery-drill.md](recovery-drill.md) §4；目标环境 HA 切换/RPO/RTO 与逐环境风险接受由 M6 验收 |
| 支持矩阵与边界 | R1 支持矩阵 V1.19（含 P0 关闭证据与矩阵外边界）、字段字典与合成样例 | 新增设备/固件档位现场验收由 M6 承接 |
| 性能与容量草稿 | 2,000 终端本地回归基线、容量模型草稿与负载模型口径 | [perf-baseline.md](perf-baseline.md)；目标环境试点规模容量/SLO 由 M6 形成 |
| 安全与合规输入 | 内部评审 2026-12、D8 选项 A 复核、开放漏洞/密钥/Code Scanning 清零记录、F-07 关闭记录 | 外部渗透与正式等保测评按 D8 触发条件再评估 |
| 回归与门禁 | 当前基线 `a94ea85` 命令矩阵、CI 8 项必需检查、分支保护与 `prod` 审批环境 | 目标环境发布/回滚现场演练由 M6 执行 |

## 7. 残余风险与明确边界

1. **本地/标准组件结果不得外推为目标环境生产就绪**：目标生产主机/集群、企业 IdP/AD、生产 KMS/Vault、商业 APM/外部告警通道、HA/故障切换、RPO/RTO 与目标环境容量/SLO 均未验证，统一由 M6 承接；M6 入口前须冻结目标形态与输入并完成 D/E 逐环境风险接受。
2. **环境差异与配置漂移风险**：本地与目标环境在 TLS、中间件、IdP/KMS 参数上存在差异；M2 以本地标准组件、契约/反例测试与预检脚本降低风险，但目标环境仍需现场复核生产 profile fail-closed、不可变 digest 与禁桩。
3. **M2-04 矩阵外能力边界**：其余采集协议、完整策略编排、质量分、被动指纹、配置快照、审计导出审批、RATE_LIMIT/ALLOW 设备执行等仍未支持，保留在后续 R1 收口/M3/M4；不得在试点对外声明为已支持。
4. **历史专项证据 SHA 与当前基线差异**：M2-01/M2-05（`454b479`）、M2-03（`2b19f1e` + 验证改动）、M2-06（`6ec88e3`）、M2-07（`1b78954`）为各工作包完成时冻结证据；当前基线 `a94ea85` 已重跑核心回归与静态/发布/可观测/Helm 测试，但历史专项原始输出不重新生成；结论按“当前基线回归 + 工作包冻结证据与边界”组合成立。
5. **V11 过渡列**：HMAC 盐轮换双写过渡列与 contract 清理未完成，按 M6/后续迁移管理；双写双读与 `rebuild-hmac` 已覆盖，不影响当前功能。
6. **Kafka 首次自动建主题瞬态重试**：本地 `make smoke` 初期出现自动建主题导致瞬态 Outbox 重试（`outbox_failed=5/outbox_retries=12`），最终无丢失；目标环境部署应预创建主题并持续监控，已在 runbook 记录。
7. **F-05/F-06 与 D8**：外部渗透/等保测评未执行，按 D8 选项 A 接受并在触发条件满足时重新评估；区域单节点中间件单点风险由 F-06 清单与补偿措施跟踪，目标环境 HA 由 M6 验收。
8. **持续轨道**：高危漏洞修复 ≤7 天、secret scanning/CodeQL/依赖升级、文档与证据保鲜继续在持续轨道执行，不以 M2 收口替代。

## 8. 遗留项归属

- **M2 缺陷**：无未关闭 M2 缺陷；M2 周期发现并修复的 #232（审批中断恢复）、#236/#237（镜像高危漏洞/Tomcat CVE/Chart digest）、#188～#191 等已关闭并纳入当前代码基线。
- **M3**：多区域部署与联邦查询、72 小时自治对账、灰度/定时下发、高级名单、准入联动、WORM 归档、报表订阅、1 万终端与混沌演练，按 [milestone-3-issues.md](milestone-3-issues.md) M3-01～M3-10 在 M2 收口后按 [roadmap.md](roadmap.md) §8 创建 Issue 并进入准备。
- **M4/M5 与 M6**：10 万终端/50,000 EPS、行为基线、合规标准库、SLO/灾备完整化、门户定制/实时推送/国际化、成本优化已随 M4/M5 开发态收口（各 0.9.0/0.10.0 发布与门禁证据见 [m5-acceptance.md](m5-acceptance.md)）；目标环境部署、企业 IdP/KMS/APM/外部告警、HA/灾备、目标环境容量/SLO 与单区域试点上线 Go/No-Go 按 [milestone-6-issues.md](milestone-6-issues.md) M6 管理；V11 过渡列清理已登记为内部持续轨道受控计划（`data-plane/migrations-contract/V39__hmac_contract_cleanup.sql`，G2-15，不依赖 M6 外部）。
- **持续轨道**：D8 触发条件复核、F-05/F-06 残余风险跟踪、依赖/漏洞与文档证据保鲜按 [roadmap.md](roadmap.md) §5.5 持续执行。

## 9. 复盘与改进项

| 编号 | 复盘发现 | 改进项 | 归属与验证 |
|---|---|---|---|
| R-M2-01 | M2-01/M2-05 本地 k3d 复验暴露审批中断恢复与 K3s 备份/恢复脚本缺陷（FORCE RLS 账号、`--dbname`） | 对本地 k3d 预检/备份恢复脚本增加对应回归断言，并把 `dataplane` 恢复/审批恢复纳入 staging 四类 smoke 必跑 | 已修复（#232/PR #233、`test_k3s_single.py`），持续在 M2-01/M2-05 证据与 staging-k3s/recovery-drill 文档中保持 |
| R-M2-02 | M2-06 发布演练暴露基础镜像高危漏洞、Tomcat CVE 与 Chart 打包缺 digest，说明发布前漏洞/产物门禁需前置 | 将 Trivy `CRITICAL,HIGH` 阻断门禁前置于签名之前，`finalize-release` 自校验资产/digest，`verify-release.sh CHECK_IMAGES=1` 在发布后强制校验，并把合成 fixture 与 actionlint 纳入 CI | 已落地（PR #236/#237、release workflow、`test_release_scripts.py`/`test_release_workflow.py`），持续轨道跟踪依赖升级 |
| R-M2-03 | 本地 `.artifacts/e2e` 固定挂载与 `E2E_ARTIFACT_DIR` 覆盖导致冒烟 fixture 读不到记录；人工抽查统计脚本误用 `items` 字段 | 在 runbook 固化 `make smoke` 产物路径与清理命令；后续脚本统一按响应 schema 校验字段（`records`）并在抽检脚本中输出响应 keys | 已记录于本报告与 runbook §3.7；后续调整由持续轨道文档/测试维护 |
| R-M2-04 | M2 重新基线后，多个工作包证据分布在不同代码基线 SHA，收口时需逐项说明边界 | 验收报告固定“当前基线回归 + 工作包冻结 SHA/边界”双轨记录方式；M3-10/M4-07 验收沿用并在收口前汇总证据矩阵 | 本报告 §3 已执行；M3/M4 验收模板沿用 |

**最终结论**：M2 退出条件 G-M2-01～G-M2-08 全部满足，验收报告与复盘归档，**M2 功能与代码基线验收通过（Go）**；目标生产环境与单区域试点上线继续按 M6 管理，不提前宣称完成。
