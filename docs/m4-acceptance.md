# M4 开发态验收报告（#296，开发态已收口；生产级验收统一归 M6 承接）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M4-ACC-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-25 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M4：R3 规模化与智能开发态功能（容量模型与基线、行为基线与模型治理、合规标准库、SLO/错误预算与灾备代码路径、门户定制/实时推送/国际化、成本模型、接入协议增强） |
| 报告性质 | **开发态验收（已收口，非生产验收）**；M4 开发态于 2026-12-25 收口为 `dev-done`，不将开发态/本地/短时/替身结果外推为目标环境或生产级验收通过；生产级指标、外部资源现场接入与单区域试点 Go/No-Go 统一纳入 M6 生产级验收，不计入 M4 验收 |
| 代码基线 | `main@98acf2f`（M4-01 PR #305 合并后；M4 入口冻结 #297 `f496ffa`、M4-09 #298 `1998e54`、M4-03 #300 `d7111a8`、M4-02 #301 `41fb8c8`、M4-04 #302 `42f550a`、M4-05 #303 `8c1fb14`、M4-06 #304 `f2f6039`、M4-01 #305 `98acf2f`）；本地门禁与容量/成本模型在干净工作区重放，M4-01 性能运行绑定干净代码基线 `d5fef1b`（`worktree_dirty=0`、`worktree_hash=e3b0c44298fc1c14`） |
| 开发态验收结论 | M4-01～M4-06、M4-09 与入口冻结 #288 全部按开发态完成并关闭（Issue #288～#295 CLOSED；#296 随本报告关闭）；`make verify-strict`、`python3 scripts/check_docs.py` 与全量迁移/契约/Helm/前端/控制面/数据面/算法证据齐备；开发态遗留缺口已建 Issue #306（门户明细双语与 FR-POR-03 SSE 等价性 M5 复核）与 #307（目标环境容量校准与本地探测未达标项移交 M6-05）；**本报告不胜任生产验收通过声明，M4 开发态跟踪关闭并移交 M5** |
| 日期说明 | 2026-12-25（Asia/Shanghai） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 开发态验收方向逐项结论

> 对应 [milestone-4-issues.md](milestone-4-issues.md) §2；全部为开发态结论，生产级/目标环境条款统一纳入 M6（映射见 §5）。

| # | 验收方向 | 开发态证据 | 开发态结论 | 生产级/目标环境边界 |
|---|---|---|---|---|
| 1 | 10 万终端与 50,000 EPS 开发态容量模型与合成负载基线通过（M4-01 #295，NFR-PERF-03/05） | 容量模型 `scripts/release/capacity_model.py` + [capacity-model-m4.md](capacity-model-m4.md)（10 tests；64 分区/扩容 128、128,000 EPS 承载、存储/连接池/CPU 余量与 4 项瓶颈）；`--rate-eps` 可配置合成负载 + 两次干净短时运行（[perf-m4-baseline.md](perf-m4-baseline.md)：基线 PASS；100/300 EPS 探测 FAIL 已定位 PG CPU 354.74%/Kafka 203.26%）；dev-verification-records.md §4.61 | 开发态完成；模型瓶颈与探测未达标项已移交 #307/M6-05，未外推为 50,000 EPS 已验证 | 目标环境 100,000 终端/50,000 EPS、24h 稳态、硬件采购与 NFR-PERF-05 复验归 M6-05 |
| 2 | 行为基线按设备组灰度、漂移监控与回滚通过，异常默认只告警不自动阻断（M4-02 #291，FR-AI-01~04） | 算法服务 `algorithm/src/tcgp_algorithm/{features,behavior_model,registry,trainer,service}.py` + 特征/模型/注册表/灰度/漂移/回滚测试；控制面 V15 `model_version`/`model_routing`/`model_drift_record`（RLS）+ `models.yaml` + 模型治理服务与审计；数据面 `internal/behavior` 脱敏观察者（`ALERT_ONLY`、超时/降级不阻断主链）；算法 23 tests/覆盖率 85.41%，`make verify-strict` PASS；dev-verification-records.md §4.57 | 开发态完成（默认只告警、灰度/漂移可回滚） | 生产误报率/召回目标、真实流量漂移与模型卡评审归 M6-08 |
| 3 | 合规标准库支持条款到规则模板、裁剪与版本化（M4-03 #290，FR-GOV-06/FR-DET-02） | 控制面 V14 5 张表（标准/条款/模板公开目录 + Profile/ProfileVersion 租户区域 RLS）+ 10 条款→10 模板内置目录 + 裁剪/版本化/发布复用规则审批灰度回滚/追溯；`contracts/openapi/compliance.yaml`；`ComplianceControllerIntegrationTest`/`PostgresComplianceStoreIntegrationTest`；dev-verification-records.md §4.56 | 开发态完成 | 生产条款适用性与覆盖评审、正式等保测评/法律意见归 M6-07/M6-08 |
| 4 | SLO 看板、错误预算与 SLO 告警代码路径落地（M4-04 #292，FR-OBS-02） | 控制面 V16 `release_freeze_state`（RLS）+ `slo.yaml` + `SloController/Service/Worker/PrometheusSloMetricsSource/ReleaseFreezeGuard`；发布冻结闸门（规则/配置/模型发布 409 `RELEASE_FROZEN`，紧急发布 ADMIN+变更单+审计，回滚不拦截）；数据面 `POST /api/v1/alerts:record` 接入统一告警中心 + HTTP 状态指标；Prometheus 24 条记录规则 + 12 条燃烧率告警 + Grafana SLO 面板；`disaster-recovery-drill.sh` 本地 5 场景 PASS（[disaster-recovery.md](disaster-recovery.md)）；runbook §3.5.1/§5.1、dev-verification-records.md §4.58 | 开发态完成（SLO 代码路径、冻结闸门、本地灾备演练） | 目标环境 APM/外部告警通道、真实流量 SLO 校准与主备/灾备达标验收归 M6-04/M6-06 |
| 5 | 门户品牌/主题/文案、实时推送与断线重连、中英双语达到开发态要求（M4-05 #293，FR-POR-02/03、NFR-I18N-01） | 控制面 V17 `portal_config`（RLS）+ `portal.yaml` + 门户配置 API/审计/422 校验 + SSE `GET /api/v1/bff/events`（仅当前租户/区域摘要、无 L3 明细、无权限 403）；前端 `PortalAppearanceProvider`/i18n/时区/主题/`useRealtimeEvents`（eventId 去重、1s–30s 退避、三次失败轮询降级）/`PortalAppearancePanel`；ADR-0012（SSE 决策）；前端 142 tests/24 files、Playwright states/axe 85 passed、控制面集成与 SSE 测试 18 tests；dev-verification-records.md §4.59 | 开发态完成；业务明细逐字段双语与 FR-POR-03 SSE 等价性移交 M5 符合性复核（#306） | 生产门户验收、真实 IdP/浏览器矩阵、代理长连接心跳验证归 M6-08 |
| 6 | 单终端年化成本模型与优化清单可核算（M4-06 #294，NFR-COST-01） | `scripts/release/cost_model.py` + 默认配置 + 9 tests + 生成报告 [cost-model.md](cost-model.md)（文档与输出单测同步）；默认单区域 10 万终端：月基础 45,873.52 CNY、年预留 660,578.74 CNY、单终端年化 6.61 CNY；按中心/区域、租户 `share`、环境缩放分摊；8 项优化清单（含容量/可用性/安全影响、回滚约束与禁止项）；dev-verification-records.md §4.60 | 开发态完成（参数化模型、分摊口径与优化清单可核算） | 目标环境真实云/机房成本数据、单终端年化目标评审与采购决策归 M6-08 |
| 7 | 接入协议与第三方采集增强（M4-09 #289，FR-ING-01/02/03/05） | 数据面 OTLP/gRPC + OTLP/HTTP Protobuf、Prometheus Remote Write v2（v1 兼容）、SNMP v3 DES/3DES + SHA-224/384、适配器进程内 TLS/mTLS 与证书热更新、Beats 窗口批量 ACK、Zeek/Suricata 旁路模板；`go vet/test -race/build` 与 `make verify-strict`、`helm lint`、`compose config` PASS；runbook §3.1、dev-verification-records.md §4.43/§4.47/§4.50–§4.55 | 开发态完成 | 生产证书签发、真实设备/采集器/现网对接与目标环境性能验证归 M6-02/M6-05/M6-07 |
| 8 | 功能 P0 清零、无未处理高危漏洞，完成收口报告并向 M5/M6 移交（M4-07 #296） | 本报告 §2 命令矩阵与 §3 PR/Issue 逐项证据；代码基线 `main@98acf2f` 干净工作区；CI CodeQL/secret-scan/compliance/docs/verify 全绿；开发态遗留缺口 #306/#307 建单；§4 残余风险与 §5/§6 移交清单 | 开发态收口完成；M4 开发态跟踪关闭并移交 M5 | 生产级验收、正式发布门禁（Trivy/SBOM/签名/审批）与单区域试点 Go/No-Go 归 M6-09/M6-10 |
| — | 原 M4-08 生产就绪与单区域试点上线验证 | 已于 2026-12-25 里程碑体系重构迁移至 M6（M6-02～M6-10）；不在 M4 验收范围 | 不适用（不计入 M4） | 见 [milestone-6-issues.md](milestone-6-issues.md) |

## 2. 当前基线命令矩阵与证据（开发态）

| 命令 | 结果 | 证据与边界 |
|---|---|---|
| `make verify-strict` | PASS | 干净 `main@98acf2f` 重放 PASS；契约 strict（26 OpenAPI / 3 Proto / 2 Event）、前端 `pnpm lint/typecheck/test/build`（24 files / 142 tests，含 M4-05 门户外观/SSE/配置面板与 M4-02/M4-04 前端回归）、控制面 `mvn -B verify`（78 test classes / 361 tests，含 M4-02 模型治理、M4-03 合规标准库、M4-04 SLO/冻结、M4-05 门户/SSE 与 OpenAPI 契约测试；JaCoCo ≥70% 达标）、数据面 `go vet ./... && go test -race ./... && go build ./...`（含 M4-09 接入增强、M4-02 行为观察者、M4-04 HTTP 指标/告警记录）、算法 `uv run ruff check . && uv run pytest`（23 tests / 覆盖率 85.41%） |
| `python3 scripts/check_docs.py` | PASS | 规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步与版本连续性；新增 [m4-acceptance.md](m4-acceptance.md)、[capacity-model-m4.md](capacity-model-m4.md)、[perf-m4-baseline.md](perf-m4-baseline.md)、[cost-model.md](cost-model.md)、[0012-portal-realtime-sse.md](adr/0012-portal-realtime-sse.md) 链接有效 |
| `make contract-check` / `python3 scripts/contract_check.py --strict` | PASS | 26 OpenAPI / 3 Proto / 2 Event（新增 `contracts/openapi/portal.yaml`、`models.yaml`、`compliance.yaml`、`slo.yaml` 等 M4 契约）；POST 幂等、标准 Error、无 L3 明文字段与路由契约校验通过（见各 M4 PR CI `compliance`/`docs` job） |
| `helm lint deploy/helm/*` | PASS | 1 chart，0 failed；M4 新增控制面迁移 V14/V15/V16/V17 与 Helm 副本同步（M4-03/M4-02/M4-04/M4-05 证据） |
| `bash scripts/release/test-migrations.sh` | PASS | 控制面/数据面空库与重复迁移各两次，迁移数保持 17/35（控制面 V14 合规标准库 5 表、V15 模型治理 3 表、V16 `release_freeze_state`、V17 `portal_config`，均含租户/区域 RLS；数据面 35 迁移保持不变），角色表隔离断言通过 |
| `cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build` | PASS | 142 tests / 24 files（含 M4-05 i18n/时区/主题/SSE 退避降级/门户配置面板/SSE 摘要与租户区域过滤）；`pnpm build` 通过 |
| `cd frontend && pnpm test:e2e:states -- --workers=2`（PR #303 CI 及当前代码 `e2e-mainline` CI） | PASS | 85 Playwright 用例通过（axe WCAG 2.1 A/AA、chs/roles/CSRF/幂等回归、新增门户语言/时区/实时状态/管理员保存重置用例）；PR #305 CI `e2e-mainline` 在真实主链上重放 states+axe 与 journey 通过 |
| `python3 -m unittest scripts/release/test_cost_model.py` | PASS | 9 tests：默认公式/设计参数溯源、区域/租户/环境分摊、16 类非法配置拒绝、优化清单护栏、`docs/cost-model.md` 与模型输出一致、CLI 覆盖 |
| `python3 -m unittest scripts/release/test_capacity_model.py` | PASS | 10 tests：容量公式/分区/存储/连接池/流水线余量、4 项瓶颈与 M6-05 移交、6 组灵敏度、参数覆盖重算、22 类非法配置拒绝、`docs/capacity-model-m4.md` 同步、CLI、可配置负载生成器速率/阶段/全覆盖/fail-closed |
| `python3 -m unittest scripts/release/test_observability.py` | PASS | 5 tests：24 条 SLO 记录规则、12 条 SLO 燃烧率告警、Prometheus 配置与 Grafana SLO 面板校验（M4-04） |
| `bash scripts/release/disaster-recovery-drill.sh` | PASS | 本地独立 Compose 项目 `tcgp-dr-drill` 5 场景（控制面重启、PostgreSQL 停启、备份-Restore RPO/RTO、Kafka 故障持久化、Redis 恢复）本地记录见 [disaster-recovery.md](disaster-recovery.md) §3.5.1；目标环境灾备归 M6-06 |
| `bash scripts/release/perf-m3-baseline.sh`（M4 可配置口径） | 基线 PASS / 探测 FAIL 已定位 | 代码基线 `d5fef1b`（`worktree_dirty=0`）：① 1000 终端 20 EPS 稳态 60s + 2× 突发 10s（1600 事件/1000 动作）PASS（检测 P95 354.063ms/P99 438.705ms、处置 P95 2027.551ms、API P95 7.42/13.009ms、成功率 1.0、错误率 0、Outbox 峰值 11/排空 909ms）；② 2000 终端 100 EPS 稳态 30s + 3× 突发 10s（6000 事件/2000 动作）正确性/API/积压正常但延迟门槛 FAIL（检测 P95 32,682ms、处置 P95 64,002ms，PG CPU 354.74%/Kafka 203.26% 饱和），已定位移交 #307/M6-05，未降低门槛；见 [perf-m4-baseline.md](perf-m4-baseline.md) |
| `python3 scripts/release/cost_model.py --format markdown` / `capacity_model.py --format markdown` | PASS | 输出与已提交文档 `docs/cost-model.md`、`docs/capacity-model-m4.md` 一致（单测校验），可参数化覆盖 |
| 各 M4 PR CI（#297/#298/#300/#301/#302/#303/#304/#305） | PASS | `compliance`、`docs`、`verify`、`coverage`、`db-migration`、`isolation-redaction`、`secret-scan`、`dependency-review`、`e2e-mainline`、CodeQL（go/java/js/python）全绿；PR #305 CI run [51784243818](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51784243818) 与 CodeQL run [51784243831](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51784243831) 可作为 M4-01 合并前证据，最终以本 PR 合并后 main CI 为准 |

## 3. M4 逐项交付与证据

| Issue | 工作包 | 合并 PR / 基线提交 | 主要交付与证据 | 开发态结论 |
|---|---|---|---|---|
| #288 | M4-00 入口冻结与里程碑激活 | PR #297 `f496ffa` | [milestone-4-issues.md](milestone-4-issues.md) V1.0、执行波次/验收命令/证据要求冻结；GitHub Issue #288～#296 创建；D5/D8 复核；roadmap/README 同步 | 完成 |
| #289 | M4-09 接入协议与第三方采集增强 | PR #298 `1998e54` | OTLP/gRPC + OTLP/HTTP Protobuf；Prometheus Remote Write v2（v1 兼容）；SNMP v3 DES/3DES + SHA-224/384；适配器进程内 TLS/mTLS 与证书热更新；Beats 窗口批量 ACK；Zeek/Suricata 旁路模板；`go test -race ./...`、`make verify-strict`、`helm lint`、`compose config` PASS；runbook §3.1、dev-verification-records.md §4.43/§4.47/§4.50–§4.55 | 完成；生产证书/真实采集器/现网联调归 M6 |
| #290 | M4-03 合规标准库 | PR #300 `d7111a8` | V14 5 表 + RLS；10 条款→10 模板内置目录；裁剪/版本化/发布复用规则审批灰度回滚与追溯；`compliance.yaml`；`ComplianceControllerIntegrationTest`/`PostgresComplianceStoreIntegrationTest`；dev-verification-records.md §4.56 | 完成；条款覆盖评审/正式测评归 M6-07/08 |
| #291 | M4-02 行为基线与模型治理 | PR #301 `41fb8c8` | 算法特征/自编码器+孤立森林/注册表/签名/训练与推理分离/灰度/漂移/回滚；V15 `model_version`/`model_routing`/`model_drift_record`（RLS）；`models.yaml`；数据面 `internal/behavior` 只告警观察者；算法 8 behavior tests 等全量 23 tests；dev-verification-records.md §4.57 | 完成；生产误报目标/真实漂移归 M6-08 |
| #292 | M4-04 SLO、错误预算与灾备代码路径 | PR #302 `42f550a` | V16 `release_freeze_state`（RLS）；`slo.yaml`；SLO 4 指标/多窗口燃烧率/错误预算/Active 评估与冻结闸门（规则/配置/模型发布 409、紧急审批+审计）；数据面指标与统一告警记录端点；Prometheus 24 记录规则/12 告警/Grafana 面板；`disaster-recovery-drill.sh` 本地 5 场景 PASS + `disaster-recovery.md`；`SloControllerIntegrationTest`/`PostgresSloFreezeStoreIntegrationTest`/`PrometheusSloMetricsSourceTest`/`test_observability.py`；runbook §3.5.1/§5.1、dev-verification-records.md §4.58 | 完成；目标环境 SLO/APM/灾备归 M6-04/06 |
| #293 | M4-05 门户定制、实时推送与国际化 | PR #303 `8c1fb14` | V17 `portal_config`（RLS）；`portal.yaml`；`PortalController/PortalConfigService/Stores` + `EventStreamController`（SSE 摘要、无 L3 明细、403 JSON）；前端 `PortalAppearanceProvider`/i18n/时区/主题/`useRealtimeEvents`/`PortalAppearancePanel`/`PortalLayout`；ADR-0012；前端 142 tests、Playwright states/axe 85 passed、控制面 18 tests（含 SSE 集成与 L3 脱敏）；dev-verification-records.md §4.59 | 完成；明细逐字段双语与 FR-POR-03 SSE 等价性移交 M5 复核（#306） |
| #294 | M4-06 成本模型与优化清单 | PR #304 `f2f6039` | `cost_model.py` + 默认配置 + 9 tests + 生成报告 `docs/cost-model.md`；单终端年化 6.61 CNY（默认开发态假设）；按中心/区域、租户、环境分摊；8 项优化清单含容量/可用性/安全影响、回滚约束与禁止项；dev-verification-records.md §4.60 | 完成；目标环境真实成本与评审归 M6-08 |
| #295 | M4-01 10 万终端/50,000 EPS 开发态容量模型与基线 | PR #305 `98acf2f` | `capacity_model.py` + 默认配置 + 10 tests + 生成报告 `docs/capacity-model-m4.md`（64 分区/128 扩容、128,000 EPS 承载、4 项瓶颈、6 组灵敏度）；`m3_load.py --rate-eps` 与 `perf-m3-baseline.sh` 可配置规模/速率/阶段；干净基线两次运行（基线 PASS、探测 FAIL 已定位）+ `docs/perf-m4-baseline.md`；dev-verification-records.md §4.61 | 完成；目标环境容量校准与探测未达标项移交 #307/M6-05 |
| #296 | M4-07 M4 开发态收口与移交 | 本 PR | 本报告 `docs/m4-acceptance.md`；`docs/roadmap.md`/`README.md`/`docs/milestone-4-issues.md`/`docs/milestone-5-issues.md` 状态更新；开发态遗留缺口 Issue #306/#307；§4 残余风险、§5 M5 移交、§6 M6 移交输入 | 本 PR 关闭 |

## 4. 残余风险与开发态遗留缺口

| 编号 | 类型 | 内容 | 处置/移交 |
|---|---|---|---|
| #306 | 开发态遗留缺口（Issue 已建） | 门户业务明细页面（表格列头/筛选/弹窗/行内按钮等）仍为中文，未逐字段接入 i18n；FR-POR-03 原文为 WebSocket，当前按 ADR-0012 采用 SSE 承载单向推送 | 移交 M5-05 全量符合性复核（含 FR-POR-03 等价性或升级决策）并补齐明细双语 |
| #307 | 开发态遗留缺口（Issue 已建） | 容量模型瓶颈（Kafka 存储 5,932.62 vs 3,072 GiB；PG 热数据 6,591.80 vs 500 GiB，仅约 1.82h；连接池 475 vs 100；3× 峰值 CPU 60 vs 46 vCPU，检测需 12 副本）；本地 100/300 EPS 探测检测 P95 32.7s/处置 P95 64s 超门槛，PG CPU 354.74%/Kafka 203.26% 饱和 | 移交 M6-05 目标环境压测校准与 NFR-PERF-01~05 验收 |
| R-M4-01 | 模型/数据边界 | 行为基线仅在开发态验证特征/模型/注册表/灰度/漂移与只告警；真实数据 FPR/召回/漂移目标未验证 | M6-08 生产级验收（绝不将异常改为自动阻断除非另行评审） |
| R-M4-02 | 合规边界 | 标准库仅做条款到模板映射/裁剪/版本化，不替代正式等保测评或法律意见；条款覆盖范围评审未执行 | M6-07/M6-08 持 D5/D8 口径复核 |
| R-M4-03 | SLO/灾备边界 | SLO 记录规则/冻结闸门/本地灾备演练不等于目标环境 APM/告警通道/主备切换/RTO-RPO 达标 | M6-04/M6-06 目标环境验证 |
| R-M4-04 | 成本/门户边界 | 成本默认单价与负载为开发态假设；门户真实 IdP/浏览器矩阵、代理 SSE 长连接心跳超时与生产门户验收未执行 | M6-08 现场成本评审与门户生产验收 |
| R-M4-05 | 发布/安全边界 | M4 未触发正式发布；正式发布需 `release-check`、Trivy/SBOM/签名/digest、`prod` 审批与四类 smoke（M4 CI 的 CodeQL/secret-scan/dependency-review 已通过，但不替代发布门禁） | M6-09；按 AGENTS.md §5 仅在授权发布时执行 |
| R-M4-06 | 外部依赖边界 | 企业 IdP/Vault/KMS、真实 WORM 桶、现网 NAC、目标硬件/3 区域/24h/72h、APM 与外部告警通道等外部输入未就绪 | M6-01 输入冻结；外部依赖继续阻塞 M6，不阻塞 M5 |

## 5. 向 M5（开发测试环境全量符合性验收）的移交

**入口条件确认**：M4 开发态已收口为 `dev-done`（本报告，代码基线 `main@98acf2f`）；M3 已 dev-done；本地 Compose/单节点 K3s/临时 PostgreSQL 16/协议模拟器与测试替身可用；`make verify-strict` 可通过；无未关闭高危安全或数据主权问题。M5 详细工作包、owner、验收命令与缺口规则须在 M5 入口冻结后进入 active。

**移交输入清单**：

1. **代码与报告基线**：本报告 [m4-acceptance.md](m4-acceptance.md)、[milestone-4-issues.md](milestone-4-issues.md) V1.1、M1–M3 已冻结验收报告（[final-acceptance.md](final-acceptance.md)、[m2-acceptance.md](m2-acceptance.md)、[m3-acceptance.md](m3-acceptance.md)）；
2. **M4 能力与证据入口**：
   - M4-01：[capacity-model-m4.md](capacity-model-m4.md)、[perf-m4-baseline.md](perf-m4-baseline.md)、`scripts/release/capacity_model.py`、`scripts/release/test_capacity_model.py`、`tests/e2e/m3_load.py`、`scripts/release/perf-m3-baseline.sh`、dev-verification-records.md §4.61；
   - M4-02：dev-verification-records.md §4.57、`algorithm/tests/test_behavior.py`、`contracts/openapi/models.yaml`、V15 迁移、控制面模型治理与数据面 `internal/behavior`；
   - M4-03：dev-verification-records.md §4.56、`contracts/openapi/compliance.yaml`、V14 迁移、`ComplianceControllerIntegrationTest`/`PostgresComplianceStoreIntegrationTest`；
   - M4-04：runbook §3.5.1/§5.1、dev-verification-records.md §4.58、[disaster-recovery.md](disaster-recovery.md)、`contracts/openapi/slo.yaml`、V16 迁移、`deploy/observability/**`、`scripts/release/disaster-recovery-drill.sh`、`scripts/release/test_observability.py`；
   - M4-05：dev-verification-records.md §4.59、[ADR-0012](adr/0012-portal-realtime-sse.md)、`contracts/openapi/portal.yaml`、V17 迁移、前端门户接入与测试、Playwright `portal-customization.spec.ts`；
   - M4-06：dev-verification-records.md §4.60、[cost-model.md](cost-model.md)、`scripts/release/cost_model.py`、`scripts/release/test_cost_model.py`；
   - M4-09：runbook §3.1、dev-verification-records.md §4.43/§4.47/§4.50–§4.55、数据面协议/适配器/旁路模板与 Go 测试；
3. **开发态遗留与缺口清单**：#306（门户明细双语与 FR-POR-03 SSE 等价性）、#307（目标环境容量校准移交 M6-05，M5 核对模型与开发态边界）；M4 各 PR 的「不做范围」与 M6 移交边界（§4）；
4. **M5 工作包映射**：M5-01 追溯矩阵（系统设计全部 FR/NFR × M1–M4 实现/契约/迁移/测试/命令）；M5-02 全量门禁重放（以当前 SHA 重绑，历史冻结证据只作对照）；M5-03 M1/M2 复核；M5-04 M3 复核（控制面迁移已由 13 增至 17，需按当前 17/35 重放）；M5-05 M4（R3）逐项符合性验收；M5-06 缺口整改/残余风险；M5-07 M5 报告与 M6 输入移交；
5. **约束提醒**：M5 不得引入目标环境/外部资源依赖；不得将 M4 开发态/本地结果外推为生产验收；发现实现与设计冲突按 AGENTS.md §6 停止并请求人类决策，不静默降低标准。

## 6. 向 M6（生产级指标与目标环境验收）的移交输入

> M6 当前为 `planned` 且受外部依赖阻塞；以下输入随 M4 归档，M6-01 输入冻结时逐项确认。

| M4 来源 | 移交输入 | M6 承接 |
|---|---|---|
| M4-01（#295、#307） | 容量模型参数/瓶颈（Kafka 存储、PG 热存储与连接池、3× 峰值 CPU 扩容）、可配置合成负载脚本与指标口径、基线/探测原始产物 | M6-05 目标环境 10 万终端/50,000 EPS、24h 稳态+3× 突发、目标硬件 Syslog 队列（#269）复验 |
| M4-02（#291） | 行为模型/注册表/签名/灰度/漂移实现与开发态测试、默认只告警语义 | M6-08 真实脱敏数据误报指标、漂移与模型卡评审 |
| M4-03（#290） | 条款库/模板映射/裁剪/版本化与发布追溯、内置 10 条款→10 模板范围与未覆盖边界 | M6-07/M6-08 生产条款适用性/覆盖评审与正式测评（D5/D8） |
| M4-04（#292） | SLO 记录规则/12 告警/Grafana 面板、冻结闸门、数据面 HTTP 指标与统一告警记录端点、`disaster-recovery-drill.sh` 与 [disaster-recovery.md](disaster-recovery.md) 本地场景 | M6-04 APM/外部告警通道/SLO 校准；M6-06 目标环境主备切换、灾备演练与 RTO/RPO 达标 |
| M4-05（#293、#306） | 门户配置 V17/`portal.yaml`、SSE 实时通道（ADR-0012）、i18n/时区/主题/面板实现与前端/Playwright 证据 | M6-08 生产门户验收、真实 IdP/浏览器矩阵、代理长连接心跳超时；#306 M5 复核后如升级 WebSocket 另立 ADR |
| M4-06（#294） | 参数化成本模型/分摊口径/8 项优化清单与默认开发态假设 | M6-08 目标环境真实成本数据采集、单终端年化成本目标评审与采购决策 |
| M4-09（#289） | OTLP/gRPC+Protobuf、Remote Write v2、SNMP v3 DES/3DES+SHA-224/384、适配器 TLS/mTLS 与证书热更新、Beats 批量 ACK、Zeek/Suricata 模板 | M6-02 目标 TLS 证书/Ingress；M6-05 真实采集吞吐；M6-07 现网采集器/设备联调 |
| M4 整体 | 本报告 §4 残余风险 R-M4-01~06、开发态遗留 #306/#307、M4 PR 不做范围清单、dev-verification-records.md §4.56–§4.61 | M6-01 输入冻结与风险接受；M6-09 发布安全门禁；M6-10 单区域试点 Go/No-Go 与生产级验收报告 |

## 7. 边界与结论

- 本报告为 **M4 开发态验收收口**：M4-01～M4-06、M4-09 与入口冻结按开发态完成并关闭（#288～#295 CLOSED；#296 随本 PR 关闭），`make verify-strict` 与 `python3 scripts/check_docs.py` 在当前代码基线 `main@98acf2f` 干净工作区 PASS；本地/短时/替身证据不外推为生产级或目标环境结论。
- 开发态遗留缺口已建 Issue #306、#307，并分别移交 M5 符合性复核与 M6-05；残余风险见 §4。
- M4 开发态跟踪关闭并移交 M5（[milestone-5-issues.md](milestone-5-issues.md)）；M5 执行完成后 M6 方可进入 active，M6 的外部输入冻结与风险接受由 M6-01 负责；本报告不构成生产验收通过、单区域试点 Go/No-Go 或硬件采购承诺。
