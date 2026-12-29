# M5 开发测试环境系统设计符合性验收报告（#316，开发态符合性已收口；生产级验收归 M6）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M5-ACC-001 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 里程碑 | M5：开发测试环境系统设计符合性验收（全量重审 M1–M4 功能实现与系统设计 V1.4 FR/NFR 的满足程度） |
| 报告性质 | **开发/测试环境符合性验收（已收口，非生产验收）**；验收证据限定在本地 Compose、本地单节点 K3s staging 基线、临时 PostgreSQL 16、协议模拟器与测试替身、自动化测试/门禁；不纳入目标生产环境、外部资源与长时硬指标（统一归 M6） |
| 代码基线 | `main@8596d5d`（M4 开发态收口合并后；M4 代码基线 `main@98acf2f`、M4-01 性能证据 `d5fef1b`）；#318 本地 K3s staging 复验基线 `main@6e3ca36`（仅 staging smoke/测试脚本与文档更新）；2026-12-26 开发态收尾应用代码基线 `main@8a2c383`（#335 G-01～G-17 内部缺口合并、#337 依赖与基础镜像批处理、Release v0.9.0；本地 staging 复验见 [staging-k3s.md](staging-k3s.md) §13、dev-verification-records.md §4.66）；当时 HEAD `main@d84b14f`（Release v0.10.0）＋工作区 2026-12-26 复审整改与原有 5 个 Keycloak/OIDC 开发态未提交文件，提交后以新 SHA 更新；历史验收结论按原基线保留，不改变代码路径 |
| 需求事实源 | 系统设计 V1.4 §3.2 功能需求 60 条 + §3.3 非功能需求 21 条（共 81 条）逐条追溯，见 [m5-traceability.md](m5-traceability.md) |
| 验收结论 | **M5 开发/测试环境符合性验收收口（历史口径 76/5；2026-12-26 规划需求复审修正为 60 条符合 / 21 条部分符合：16 条内部缺口 + 5 条 M6 外部依赖，内部缺口已按整改任务闭合或记录受控边界/后续内部计划，详见 §10）**：81 条需求全部有实现/契约/迁移/测试/命令证据与结论（76 条符合（含 ADR 豁免/本地代码路径与目标环境移交 M6 边界说明及 #306 双语/SSE 复核、#318 复验）、5 条部分符合但均有 Gap Issue 分类跟踪；无悬空需求、无未关闭的开发态 P0 功能缺陷、无未处理高危漏洞）；开发态缺口 #307/#319 分类跟踪；#306（门户业务明细中英双语与 FR-POR-03/ADR-0012 SSE 等价性复核）已实现并关闭（dev-verification-records.md §4.63、ADR-0012）；#317（门户 `/overview` 态势总览与 `/models` 模型治理页面）已实现并关闭（dev-verification-records.md §4.62）；#318 已通过本地 K3s staging 重部署与四类 smoke 复验关闭（[staging-k3s.md](staging-k3s.md) §12，基线 `main@6e3ca36`）；`make verify-strict`、`python3 scripts/check_docs.py` 等全量门禁 PASS；M6 输入清单已归档（M6 后于 2026-12-28 项目交付验收通过，见 [m6-acceptance.md](m6-acceptance.md)）；2026-12-26 开发态收尾完成 G-01～G-17 内部缺口合并、v0.9.0 发布（`verify-release` PASS）与本地 staging 在当时基线升级至控制面 23 / 数据面 38 并四类 smoke PASS（Issue #338）。**本报告不胜任生产验收通过声明或单区域试点 Go/No-Go 结论。** |
| 日期说明 | 2026-12-25（Asia/Shanghai） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-29 | 文档全量复审：补充 2026-12-29 状态注记（验收结论不变、当前迁移 27/38、原开放 Issue 关闭）；修正历史"当前 HEAD/当前 24/38"措辞；适用基线 playbook V2.3 | 开发者 | 文档治理 |

> 2026-12-29 状态注记（文档全量复审）：本报告 M5 验收结论与边界不变（整改后 75 条符合 / 6 条部分符合）；后续 V25～V27 迁移（规则发布提交人、独立审批记录、幂等跨副本 claim）与 Release v0.12.0/v0.13.0/v0.13.1、#403/#404 内部 mTLS/API Key 不改变 M5 结论；截至 2026-12-29 当前迁移 27/38、当前应用代码基线 v0.13.1（`main@65543db`）；原开放 Issue #269/#270/#271/#307/#319 已于 2026-12-29 按项目边界关闭并记录移交出处（[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) §1.5）。

## 1. M5 工作包完成情况

| 工作包 | 关联 Issue | 主要输出与证据 | 结论 |
|---|---|---|---|
| M5-00 入口冻结与里程碑激活 | #309 | 冻结 M5 工作包 M5-01～M5-07、owner、验收命令、环境与缺口规则；确认 M4 dev-done 与入口条件；[milestone-5-issues.md](milestone-5-issues.md) V1.0、roadmap/README 状态同步；创建 Issue #309～#316 | 完成 |
| M5-01 FR/NFR 全量追溯矩阵重建 | #311 | [m5-traceability.md](m5-traceability.md)：系统设计 V1.4 §3.2 全部 60 条 FR 与 §3.3 全部 21 条 NFR 逐条映射设计章节/实现位置/契约迁移/测试命令/结论/缺口或 M6 移交；无悬空或未归类需求 | 完成 |
| M5-02 开发/测试环境全量门禁重放 | #313 | §2 命令矩阵（历史 M5 基线 `main@8596d5d`）：`make verify-strict`、`check_docs`、`contract_check --strict`、`helm lint`、`test-migrations.sh`（历史 17/35，后续 G-01～G-17 为 23/38，2026-12-26 复审整改后 24/38；截至 2026-12-29 为 27/38）、前端 142 tests/Playwright states+axe 85 passed/真实主链 e2e-mainline CI、控制面 361 tests/JaCoCo ≥70%、数据面 `go vet/test -race/build`、算法 23 tests/覆盖率 85.41%、M4 模型/观测/灾备脚本测试；当前复审整改后测试/迁移计数见 §10 与重跑输出 | 完成 |
| M5-03 M1/M2（R1）功能与安全符合性复核 | #315 | §3.1：复核 OIDC/ADR-0006、break-glass、API Key/mTLS 代码路径、双链审计与篡改检测、L3 脱敏、处置幂等/回读/补偿/审批/急停、租户/区域 RLS、备份恢复脚本与本地恢复演练；现有冻结报告（[final-acceptance.md](final-acceptance.md)、[m2-acceptance.md](m2-acceptance.md)）与当前 SHA 门禁/测试一致，无回归 | 完成（目标环境/外部 IdP/KMS/WORM 移交 M6） |
| M5-04 M3（R2）开发态证据复核 | #310 | §3.2：复核 M3-01～M3-12 验收项、契约/迁移（控制面已由 13 增至 17、数据面 35，迁移脚本 17/35 重放 PASS）、权限/脱敏/审计/门户回归与 M3-09 性能/混沌证据；M4 变更未破坏 M3 回归，历史冻结证据仅作对照并绑定当前 SHA 门禁 | 完成（目标环境 3 区域/24h/72h/真实 WORM/NAC 等移交 M6） |
| M5-05 M4（R3）功能符合性验收 | #312 | §3.3：逐项核对 M4-01～M4-06、M4-09 与 FR/NFR（见追溯矩阵 M4 相关行）；结论符合开发态，边界/缺口 #307/#319 归档（#306 已复核并关闭，#317 已实现并关闭，#318 已复验关闭） | 完成 |
| M5-06 缺口整改与残余风险清单 | #314 | §4：缺口 Issue #307/#319 按规则分类（目标环境 M6 移交、外部设备依赖）；#306（业务明细双语/SSE 等价性）与 #317 已实现并关闭，#318 已复验关闭；未发现需在 M5 修复的 P0 功能缺陷或高危漏洞；残余风险清单归档 | 完成 |
| M5-07 M5 验收报告与 M6 移交 | #316 | 本报告；[m5-traceability.md](m5-traceability.md)；roadmap V3.9、README、milestone-5-issues V1.0 状态同步；§5 M6 移交输入；`make verify-strict`、`python3 scripts/check_docs.py` PASS | 本 PR 关闭 |

## 2. 当前基线命令矩阵与证据（开发/测试环境）

| 命令 | 结果 | 证据与边界 |
|---|---|---|
| `make verify-strict` | PASS | 当前代码基线 `main@8596d5d` 重放 PASS：契约 strict 26 OpenAPI/3 Proto/2 Event；前端 `pnpm lint/typecheck/test/build`（24 files/142 tests）；控制面 `mvn -B verify`（78 test classes/361 tests，JaCoCo ≥70% 达标）；数据面 `go vet ./... && go test -race ./... && go build ./...` 全包；算法 `uv run ruff check . && uv run pytest`（23 tests/覆盖率 85.41%） |
| `python3 scripts/check_docs.py` | PASS | 规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步与版本连续性（含新增 `docs/m5-acceptance.md`、`docs/m5-traceability.md` 链接） |
| `python3 scripts/contract_check.py --strict` | PASS | 26 OpenAPI / 3 Proto / 2 Event（strict 模式）；POST 幂等、标准 Error、无 L3 明文字段与所有 controller 路由契约通过 |
| `helm lint deploy/helm/*` | PASS | 1 chart，0 failed；控制面 V1～V17 与数据面 V1～V35 迁移副本同步 |
| `bash scripts/release/test-migrations.sh` | PASS | 控制面/数据面空库与重复迁移各两次，迁移数 17/35，角色表隔离断言通过（含 V14/V15/V16/V17 控制面表正/数据面负断言） |
| `cd frontend && pnpm test` 与 `pnpm test:e2e:states -- --workers=2`（本地/CI 证据） | PASS | 单元 142 tests/24 files；Playwright states/axe 85 passed（PR #303 本地与 CI；PR #308 CI `e2e-mainline` 在真实主链上重放 states+axe 与 journey 通过）；`pnpm build` 通过 |
| `cd control-plane && mvn -B verify` | PASS | 361 tests（78 个测试类），含契约测试 `ControllerOpenApiContractTest`、权限目录/RBAC、RLS/多租户/审计/L3/处置幂等/迁移回滚相关测试；JaCoCo 指令覆盖率门槛 ≥70% 达标 |
| `cd data-plane && go vet ./... && go test -race ./... && go build ./...` | PASS | 全包 `-race` 通过（采集协议/适配器、标准化/死信、身份/指纹、检测/规则/策略/名单、处置/回读/补偿/熔断/审批/急停、准入、告警、审计归档、报表、自治对账、行为观察者、M4-04 指标/告警记录）；覆盖率门禁由 CI `coverage` job 的 `coverage-dataplane.sh` 执行通过 |
| `cd algorithm && uv run ruff check . && uv run pytest` | PASS | 23 tests（行为模型/特征/注册表/训练/服务/评分），总覆盖率 85.41%（要求 ≥70%） |
| `python3 -m unittest scripts/release/test_observability.py scripts/release/test_cost_model.py scripts/release/test_capacity_model.py` | PASS | 5 + 9 + 10 tests；SLO 记录规则/告警/Grafana 面板、成本模型/优化清单/文档同步、容量模型/瓶颈/灵敏度/可配置负载生成器 |
| `bash scripts/release/disaster-recovery-drill.sh`、`bash scripts/release/perf-m3-baseline.sh`（可配置口径） | PASS/已定位 | 本地 DR 5 场景 PASS（[disaster-recovery.md](disaster-recovery.md) §3.5.1）；M4-01 基线 PASS、100/300 EPS 探测 FAIL 已定位 PG/Kafka 单机饱和并移交 #307/M6-05（[perf-m4-baseline.md](perf-m4-baseline.md)） |
| 各 M4 PR CI 与真实主链 E2E | PASS | PR #305 CI run 51784243818 / CodeQL run 51784243831，PR #308 CI run 51786328388（`compliance`/`docs`/`verify`/`coverage`/`db-migration`/`isolation-redaction`/`secret-scan`/`dependency-review`/`e2e-mainline`/CodeQL 全绿）；`e2e-mainline` 在真实主链上执行 smoke、Playwright journey 与 states+axe |
| 本地 K3s staging 重部署与四类 smoke（#318） | PASS | `main@6e3ca36` 重建本地单节点 k3d/K3s `tcgp-staging`，不可变 digest 三角色部署（control-plane/data-plane/frontend，frontend 本地 staging 显式 `VITE_AUTH_MODE=dev-headers`），控制面 17 / 区域 35 迁移与重复部署幂等（`Schema "public" is up to date`），`deploy-staging.sh` + `smoke-staging.sh` 四类 smoke 全部通过（`DEPLOY_RC=0`：主链、授权 14 项、Web 旅程 6 + 五态/axe/安全 85、重启恢复双链 `[39,91]`/Outbox pending 0）；`helm lint`/`test_helm.py` 25/`test_k3s_single.py` 8/`test_release_scripts.py` 9/`test_compose_prod.py` 5/`test_release_workflow.py` 8 与 `preflight-production.sh CHECK_CLUSTER=0` PASS；证据 [staging-k3s.md](staging-k3s.md) §12 与 `.artifacts/staging-318/` |
| M5-02 边界 | 说明 | 本地未执行目标生产环境/外部资源验证；本地单节点 K3s staging 重部署复验已按 #318 完成并关闭（[staging-k3s.md](staging-k3s.md) §12）；临时 PostgreSQL 16 的 RLS/迁移集成测试由控制面 Testcontainers 与数据面 CI/本地脚本覆盖 |

## 3. 分里程碑符合性复核

### 3.1 M5-03 M1/M2（R1）功能与安全符合性复核

- **身份与认证**：OIDC Authorization Code + PKCE、JWKS 轮换、组映射、MFA 声明、服务端会话/Cookie/CSRF 由控制面集成与本地标准 IdP 测试覆盖（ADR-0006）；break-glass 双人审批/TTL/审计/告警与 API Key（哈希存储、roles scope、180 天过期、mTLS fail-closed）由控制面集成测试覆盖；平台不直连 LDAP/AD 的决策按 ADR-0006 记录，企业 IdP/KMS 现场联调归 M6-03。
- **审计与数据主权**：控制面/数据面双链审计、篡改/删尾检测与恢复、冷热分层/文件 WORM 替身/根哈希锚定/删除证明、L3 默认脱敏与明文查看审计、租户/区域 FORCE RLS 与跨租户 0 行集成测试在 `make verify-strict` 中重放通过；真实 WORM 桶、跨境现场与外部 KMS/Vault 归 M6-03/M6-07。
- **处置与可靠性**：统一动作模型、`command_id` 幂等、重试/DLQ/熔断、回读补偿、双人审批/生效窗口、急停、准入协议替身与状态持久化由数据面 `go test -race` 与控制面集成测试覆盖；真实厂商设备矩阵（FR-ENF-02）按 #319 移交 M6，现网 NAC 联调归 M6-07。
- **备份恢复与部署边界**：本地恢复/灾备/迁移脚本与文档经 M1/M2/M3/M4 测试重放；目标环境主备切换/RPO/RTO/多节点部署归 M6-02/M6-06。复核未发现 M1/M2 代码路径回归。

### 3.2 M5-04 M3（R2）开发态证据复核

- M3-01～M3-12 验收项与 [m3-acceptance.md](m3-acceptance.md) 对齐；当前门禁重放确认多区域路由/自治对账、规则灰度/定时/回滚、名单高级能力/持久化/审计链、联邦聚合、准入持久化、审计归档/删除证明/导出、报表与订阅、误报闭环、门户运营页面均无回归。
- 与 M3 收口基线的差异：控制面新增 M4 迁移 V14～V17（合规标准库、模型治理、发布冻结、门户配置）后迁移数由 13/35 更新为 17/35，`test-migrations.sh` 与 `check_docs.py` 重放通过；契约由 22 OpenAPI 增至 26 OpenAPI，`contract_check.py --strict` PASS；前端测试由 123 增至 142（M4-05 门户外壳/SSE/面板），Playwright 由 83 增至 85，`e2e-mainline` CI 当前全绿；控制面测试由 341 增至 361，数据面新增 M4-02/M4-04/M4-09 覆盖，算法由 11 类扩展至 23 tests（85.41%）。
- M3-09 性能/混沌历史基线仍作为对照；M4-01 在当前代码基线重新执行了可配置短时基线与探测（[perf-m4-baseline.md](perf-m4-baseline.md)），未降低门槛；本地 K3s staging 在 M3/M4 变更后的重部署复验已按 #318 在 `main@6e3ca36` 完成并关闭（[staging-k3s.md](staging-k3s.md) §12，`DEPLOY_RC=0`）。

### 3.3 M5-05 M4（R3）功能符合性验收

- M4-01（容量模型/合成负载基线）：容量模型 100,000 终端/50,000 EPS 目标、64 分区/扩容 128、存储/连接池/CPU 瓶颈与灵敏度齐备（`test_capacity_model.py` 10 tests）；本地低速率短时基线 PASS、100/300 EPS 探测 FAIL 已定位并移交 #307/M6-05 → NFR-PERF-01/02/03/05 记为部分符合（开发态模型/基线；目标达标 M6-05），NFR-PERF-04 符合开发态基线。
- M4-02（行为基线与模型治理）：算法特征/模型/注册表/签名/灰度/漂移/回滚 + V15 RLS + 数据面 ALERT_ONLY 观察者 + `models.yaml`；测试与门禁通过 → FR-AI-01~04 符合（开发态；生产误报/漂移目标 M6-08）。
- M4-03（合规标准库）：V14 5 表 RLS、10 条款→10 模板、裁剪/版本化/发布审批回滚追溯 + `compliance.yaml` → FR-GOV-06 符合（开发态；条款覆盖评审/正式测评 M6-07/M6-08）。
- M4-04（SLO/错误预算/灾备代码路径）：SLO 4 指标/24 记录规则/12 告警/Grafana 面板、冻结闸门（409/紧急审批/审计）、数据面告警记录端点与本地 5 场景 DR 脚本 → FR-OBS-02、FR-ALT-04 相关项符合（开发态；目标 APM/SLO 校准/灾备 M6-04/M6-06）。
- M4-05（门户定制/实时推送/国际化）：V17 `portal_config`、`portal.yaml`、品牌/主题/文案面板、zh/en 与 UTC/时区、SSE 摘要/退避/轮询降级、ADR-0012 → FR-POR-02 符合（开发态）；#306 已完成业务明细 1884 条 UI 文案中英双语词典（`tr`/`localized` + `messages-en.ts`，默认中文兼容）与 FR-POR-03/ADR-0012 SSE 等价性复核（单向推送/去重/1–30s 退避/轮询降级等价满足，无双向实时命令需求）→ FR-POR-03 与 NFR-I18N-01 符合（开发态，#306 已关闭）；FR-POR-01 页面清单符合，§5.12 态势总览 KPI/分布/趋势/实时告警流与模型治理页面已于 #317 补齐（`/overview`、`/models`，dev-verification-records.md §4.62/§4.63）并关闭。
- M4-06（成本模型）：参数化单终端年化模型（默认 6.61 CNY，开发态假设）、租户/区域/环境分摊与 8 项优化清单（含禁止项/回滚约束），9 tests 与文档同步 → NFR-COST-01 符合（开发态；目标环境真实成本 M6-08）。
- M4-09（接入协议增强）：OTLP/gRPC+Protobuf、Remote Write v2、SNMP v3 DES/3DES+SHA-224/384、适配器 TLS/mTLS 热更新、Beats 批量 ACK、Zeek/Suricata 模板 → FR-ING-01/02/03/05 符合（开发态；目标证书/真实采集器/现网 M6-02/M6-05/M6-07）。
- M4 开发态遗留缺口按 M5-06 分类：#307（M6-05 目标环境）、#319（FR-ENF-02 外部设备依赖移交 M6）；#306（业务明细双语与 FR-POR-03 SSE 等价性）、#317（§5.12 态势总览/模型治理页面）与 #318（P1 K3s 重部署复验）已于 2026-12-25 完成并关闭。

## 4. 追溯矩阵汇总与缺口/残余风险

- 追溯矩阵：[m5-traceability.md](m5-traceability.md) 共覆盖 81 条需求（60 FR + 21 NFR）：历史 M5 口径为 76 条“符合”/5 条“部分符合”；2026-12-26 规划需求复审（`.trae/specs/audit-planning-gaps-recheck/spec.md`）按需求字面与关键设计细化复核，将 16 条原“符合”下调为内部缺口/部分符合，修正为 **60 条符合 / 21 条部分符合（16 条内部缺口 + 5 条 M6 外部依赖）**；内部缺口已在 2026-12-26 本地整改补齐代码/迁移/契约/测试或按 ADR-0015/0016 记录受控边界（见 §10），整改后口径为 **75 条符合 / 6 条部分符合**（5 条 M6 外部依赖为 FR-ENF-02 与 NFR-PERF-01/02/03/05，另 1 条为 FR-ING-06 TCP 有界磁盘缓冲受控边界）；无悬空需求、无未关闭的开发态 P0 功能缺陷、无未处理高危漏洞（正式发布 Trivy/SBOM/签名/digest/prod 审批/vulnerability-sla 门禁已在 v0.9.0 实际执行，见 §9 与 dev-verification-records.md §4.66；目标最终发布复核归 M6-09）。
- M6 正式豁免/受控替代：ADR-0006（AD/LDAP 经 OIDC 联邦与组映射，不直连 AD/LDAP；本地账号仅 break-glass）、ADR-0011（用户与权限管理采用 IdP 组映射只读概览，不提供平台内用户 CRUD/口令存储）、ADR-0012（SSE 承载门户单向实时推送，M5-05/#306 等价性复核确认满足 FR-POR-03 功能语义并保留 SSE 选型）、ADR-0014（内置 4 角色 + IdP 组映射，不提供自定义角色 CRUD）、ADR-0015（联邦设备级查询以权限域+字段白名单+审计替代独立审批门禁）、ADR-0016（identity pepper Secret/env、快照 PG 受限 ACL、ALLOW 策略语义、状态命名、采集/DLQ/名单/TCP 边界等实现口径差异）。
- 开发态缺口（Issue 已建/已关闭）：
  - #306（已关闭）：门户业务明细 1884 条 UI 文案中英双语补齐 + FR-POR-03/ADR-0012 SSE 等价性复核，已于 2026-12-25 通过 `tr`/`localized`/`messages-en.ts` 词典、前端 154 tests、Playwright 英文业务明细/axe 回归与 ADR-0012 复核结论关闭（dev-verification-records.md §4.63）；
  - #317（已关闭）：§5.12 门户态势总览 KPI/地理分布/设备类型分布/合规趋势/实时告警流与模型治理页面增强，已于 2026-12-25 通过 `/overview`、`/models` 页面与单测/Playwright states+axe 回归补齐并关闭（dev-verification-records.md §4.62）；
  - #318（已关闭）：M3/M4 变更后本地 K3s staging 重部署与四类 smoke 复验，已于 2026-12-25 在 `main@6e3ca36` 通过并归档 [staging-k3s.md](staging-k3s.md) §12。
- 目标环境/外部依赖移交 M6：#307（容量模型瓶颈与 100/300 EPS 探测未达标 → M6-05）、#319（真实多厂商设备适配矩阵 → M6 设备实验室/现场）、行为模型生产误报与漂移（M6-08）、合规条款覆盖评审（M6-07/M6-08）、SLO/APM/外部告警/主备切换/灾备（M6-04/M6-06）、真实 WORM/企业 IdP/KMS/现网 NAC/跨境（M6-03/M6-07）、成本真实数据（M6-08）、目标硬件 24h/72h/10 万终端/50,000 EPS（M6-05/M6-06）、正式发布门禁与 Go/No-Go（M6-09/M6-10）。

## 5. M6 生产级验收移交输入

> M6 保持 `planned` 且受外部依赖阻塞（目标环境、企业 IdP/KMS、APM、WORM、现网 NAC 等未就绪）；以下输入随 M5 归档，M6-01 输入冻结时逐项确认。M5 不宣称生产级验收通过。

1. **追溯矩阵与缺口清单**：[m5-traceability.md](m5-traceability.md) 中所有标注 M6 的行（含承接 M6-xx 编号）、#307/#319 及残余风险（#306、#317、#318 已关闭）；
2. **既有里程碑报告与模型**：[m4-acceptance.md](m4-acceptance.md)、[m3-acceptance.md](m3-acceptance.md)、[m2-acceptance.md](m2-acceptance.md)、[final-acceptance.md](final-acceptance.md)、[capacity-model-m4.md](capacity-model-m4.md)、[perf-m4-baseline.md](perf-m4-baseline.md)、[perf-m3-baseline.md](perf-m3-baseline.md)、[cost-model.md](cost-model.md)、[disaster-recovery.md](disaster-recovery.md)、[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)；
3. **门禁与测试资产**：`make verify-strict`、`python3 scripts/check_docs.py`、`python3 scripts/contract_check.py --strict`、`helm lint deploy/helm/*`、`bash scripts/release/test-migrations.sh`、`scripts/release/coverage-dataplane.sh`、`scripts/release/test_observability.py`、`scripts/release/test_cost_model.py`、`scripts/release/test_capacity_model.py`、`scripts/release/perf-m3-baseline.sh`/`m3_load.py`、`scripts/release/disaster-recovery-drill.sh`、前端 Playwright states/axe 与 `e2e-mainline`；
4. **M6 承接工作包映射**：M6-01 输入冻结/风险接受（含 #271）、M6-02 目标部署与多区域隔离、M6-03 真实身份/KMS/Vault/API Key、M6-04 APM/SLO/外部告警、M6-05 目标容量与 10 万终端/50,000 EPS（含 #269/#307）、M6-06 72h 自治/主备/混沌/灾备（含 #270）、M6-07 WORM 与现网 NAC（含 #319）、M6-08 行为模型/标准库/门户/成本目标（含目标门户语言偏好与代理长连接现场验证）、M6-09 安全与发布门禁、M6-10 单区域试点 Go/No-Go 与生产级验收报告；
5. **移交约束**：不得将 M5 开发/测试环境证据外推为目标环境或生产验收；外部输入未冻结前不得勾选生产级验收项；M6 发现实现与设计冲突按 AGENTS.md §6 停止并请求人类决策。

## 6. 结论与边界

- M5 已在开发/测试环境完成 M1–M4 全量 FR/NFR 符合性核对：81 条需求逐条有证据与结论（76 条符合含开发态/ADR/目标边界说明与 #306 复核/#318 复验，5 条部分符合均有缺口/移交 Issue），无悬空需求、无未关闭开发态 P0 功能缺陷与高危漏洞。
- 本报告与追溯矩阵为 M5 开发/测试环境符合性验收结论，不构成生产级验收通过、单区域试点 Go/No-Go 或硬件采购承诺；目标生产环境、真实外部资源与长时硬指标验收由 M6-02～M6-10 承接，M6-01 输入冻结前 M6 保持外部依赖阻塞。
- 2026-12-26 规划需求复审整改后，16 条内部缺口已闭合或记录受控边界（ADR-0015/0016），需求口径由复审修正的 60/21 更新为 **75 条符合 / 6 条部分符合**（6 条部分符合为 5 条 M6 外部依赖 FR-ENF-02、NFR-PERF-01/02/03/05 与 1 条 FR-ING-06 TCP 有界磁盘缓冲受控边界）；详见 §10。
- M5 开发态跟踪关闭；后续缺口通过 #307/#319 持续跟踪（#306、#317、#318 已关闭），M6 作为下一里程碑在外部输入就绪后由人类确认进入 active。

## 7. 2026-12-26 逐条符合性缺口补齐复核（ADR-0013）

M5-05/M5-06 逐条符合性复核发现原矩阵中 FR-POL-05、FR-ALT-03、FR-DET-03、FR-GOV-05、FR-AUD-01 的“符合（开发态）”判定过宽，且 #306 存在边缘文案未接入翻译、`i18n.test.ts` 未扫描源码 key 的问题。本分支（`feat/m5-requirements-closure`）按设计条款补齐实现/契约/迁移/页面/测试并同步追溯矩阵与 dev-verification-records.md §4.64（冲突消解与决策见 [ADR-0013](adr/0013-m5-requirements-closure.md)）：

- **FR-POL-05**：数据面 `internal/autoblock` + `lists.AutoBlockEntry` 自动拉黑链路（威胁前缀/合规失败/行为异常显式开关，UPSERT+到期，`list.entries.auto_block` 审计无 L3 明文）；行为异常触发默认关闭保持 FR-AI-04 语义。
- **FR-ALT-03**：V36 `alert_suppression_rule`/`alert.action_type`、`internal/alerting` 可配置抑制（设备/规则/动作维度、fail-open 仅抑制通知并写 `suppressed_by` 审计）、控制面 `/api/v1/alert-suppression-rules` 与门户 `/alerts` 管理。
- **FR-DET-03**：规则 DSL 契约/双端校验/编译补齐 `today/now/ago` 相对时间（IANA 时区、事件时间参考）与 `ip_in_range`/`mac_oui` 算子。
- **FR-GOV-05**：控制面 V18 策略 `rollout_mode/canary_percent`、不可变 `policy_version`、区域对账 `policy_region_state` 与版本/回滚/diff/ack API；数据面策略灰度分桶、定时窗口与 ACK 上报；门户 `/policies` 发布模式/版本回滚/对账视图；其余规格/配置版本化沿用既有实现。
- **FR-AUD-01**：控制面 V19 审计 `session_id`（派生会话指纹）与 `changed_fields`（前后快照自动推导/显式提供）、哈希链兼容扩展、待补写队列/导出/查询/门户展示。
- **#306 边缘**：`App.tsx` 加载/404 与 `AppearanceContext` 默认品牌接入翻译；`messages-en.ts` 1959 条；`i18n.test.ts` 新增源码 `tr()` key 全量扫描。

**补口门禁证据（M5 补口时点历史值，后续当前计数以 §10 与重跑输出为准）**：`make verify-strict` PASS（契约 strict 26 OpenAPI/3 Proto/2 Event；前端 `pnpm lint/typecheck/test/build` 27 files/157 tests；控制面 `mvn -B verify` 80 test classes/369 tests、JaCoCo ≥70%；数据面 `go vet ./... && go test -race ./... && go build ./...` 全包；算法 ruff/pytest 23 tests/覆盖率 85.41%）；`make contract-check`、`python3 scripts/check_docs.py`、`helm lint deploy/helm/*` PASS；`bash scripts/release/test-migrations.sh` PASS（控制面 19 / 数据面 36，含 V18/V19/V36 新表与列及角色隔离断言）；前端 `pnpm test:e2e:states -- --workers=2` 101 passed（含 axe 与门户双语/策略五态）；定向新增测试 `TestRelativeTimeAndFunctionAliasesFR_DET_03`、`TestSuppressionRuleValidationAndMatchingFR_ALT_03`、`TestObserveComplianceThreatAndBehaviorAnomalyFR_POL_05`、`policyVersionRollbackRolloutReconciliationFR_GOV_05`、`AuditOperationFieldsFrAud01Test`、`AlertSuppressionRuleControllerIntegrationTest`、`PoliciesPage.test.tsx` 新增回滚/对账/灰度用例。该时点需求结论为 76 条符合 / 5 条部分符合（历史口径，未关闭项仅 #307 目标容量与 #319 真实多厂商设备，均属 M6/外部依赖）；本节不改变 M5 开发/测试环境边界与 M6 外部依赖阻塞口径。

## 8. 2026-12-26 设计符合性审计缺口补齐复核（G-01～G-17，ADR-0013/0014）

依据 `.trae/specs/audit-current-design-gaps/spec.md` 逐条审计识别出 17 项开发态内部缺口（G-01～G-17）、3 项受控 ADR 偏差（D-01～D-03）与多项强依赖外部客观条件任务；强依赖外部任务已同步登记到 [milestone-6-issues.md](milestone-6-issues.md) §8 承接 M6，不在开发态宣称完成。本轮分支 `feat/m5-requirements-closure-v2` 补齐内部缺口如下：

| 缺口 | 需求 | 补齐内容（开发态证据） | 测试/验证入口 | 结论 |
|---|---|---|---|---|
| G-01 | FR-GOV-01 | 控制面 `TenantContext`/`TenantContextFilter`/`AuthorizationService` 设备组数据域（`X-Device-Groups`/OIDC `device_groups`，跨组 403+DENY 审计）；数据面 query/alerting/enforcement/detection/pipeline 查询下推与 V38 `device_group` 列/索引；契约同步 | `TenantIsolationIntegrationTest`、`DataPlaneClientTest`、`GroupRoleMapperTest`、`go test -race ./internal/query/... ./internal/alerting/... ./internal/enforcement/... ./internal/detection/...` | 已补齐（外部现场 M6-02/M6-03） |
| G-02 | FR-DET-02 | 规则停用状态/端点 `POST /api/v1/rules:disable`、V20、`rule.release.disable` 审计；数据面停用后移除评估并 ACK/actual 快照 | `RuleReleaseControllerIntegrationTest`（停用/幂等/回滚/区域隔离）、`go test ./internal/rulesync/...` | 已补齐 |
| G-03 | FR-GOV-05 | 配置 INCREMENTAL/CANARY 1–100、V22 `config_region_state`、`configs:ack`/`configs:diff` 与 `config.ack` 审计；数据面稳定分桶灰度/设备组作用域/ACK 灰度摘要/签名去重 | `ConfigVersionControllerIntegrationTest.incrementalCanaryAckAndDiffReconcileConfigRollout_FR_GOV_05`、`rulesync/config_rollout_test.go` | 已补齐（多区域现场 M6） |
| G-04 | FR-AUD-02 | 数据面 `detection/audit.go` 检测评估写入区域审计链（不落 L3 明文、有界重试/告警不阻塞主链、幂等） | `go test -race ./internal/detection/...`（检测审计事件/链校验/篡改/幂等/脱敏） | 已补齐 |
| G-05 | FR-AUD-03 | `AuditQuery`/控制面/契约/V21 索引/门户 `/audit` 支持 `decision` 结果过滤与模糊关键字组合过滤、稳定分页/隔离/导出 | `AuditChainIntegrationTest`、`AuditQueryPage.test.tsx` | 已补齐 |
| G-06 | FR-GOV-07 | 数据面 `federation/devices.go` RLS 只读下推、`DISTINCT ON` 最新结果、L3 内存解密脱敏、字段白名单 403、游标分页、5s 超时 504；控制面 `POST /api/v1/federation/devices` 仅代理不落明细并审计；门户 `/federation` 下钻 | `federation/devices_test.go`、`FederationControllerIntegrationTest`、`FederationPage.test.tsx` | 已补齐（跨区现场 M6） |
| G-07/G-12 | FR-ENF-02、NFR-EXT-01 | `ENFORCEMENT_ADAPTER=vrp` 运行时装配与审计 fail-closed；设备执行适配器注册表/插件化装配，新增厂商不改编排核心 | `go test -race ./internal/enforcement/...`（VRP 装配/注册表/非法配置） | 内部已补齐；真机矩阵 #319 仍归 M6-07 |
| G-08 | FR-ENF-06 | `ADMISSION_MODE=live` 外部 NAC 会话适配（`live_nac.go`），不可达/拒绝 fail-closed，模拟器仅 simulator 模式 | `go test -race ./internal/admission/...`（live 成功/拒绝/超时/回读/回滚） | 内部已补齐；现网 NAC 联调归 M6-07 |
| G-09 | FR-AI-01~04 | Helm `role=algorithm`/`values/region-algorithm.yaml`、每日训练 CronJob 与持久注册表/Secret；Compose `algorithm`/`algorithm-train`；训练 CLI 自动版本/幂等/发布与验签 fail-closed；数据面默认 `BEHAVIOR_BASELINE_URL`/100ms/仅告警 | `uv run ruff check . && uv run pytest`（26 tests）、`test_helm.py`、`test_algorithm_deploy.py`、`go test ./internal/behavior/... ./internal/config/...` | 内部已补齐；生产误报/漂移 M6-08 |
| G-10 | FR-GOV-06 | `ComplianceSeed` 扩充至 3 标准各 12 条、共 36 条款/36 模板，模板不可变/裁剪发布回滚追溯保留；覆盖范围与缺口清单写入 dev-verification-records.md §4.56 | `ComplianceSeedTest`、`ComplianceControllerIntegrationTest` | 已补齐；正式测评 M6-07/M6-08 |
| G-11 | NFR-SEC-01 | 代码 TLS 最低版本按更严格者加固（TLS 1.3，兼容例外显式受控）、生产 Helm 强制 Ingress TLS/内部 mTLS 且禁止关闭校验 | TLS 版本/错误证书/降级攻击测试、`test_helm.py` 生产 TLS/mTLS 反例 | 内部已补齐；目标 PKI/Mesh 现场 M6-03 |
| G-13 | FR-POR-02 | V23 门户配置版本流（`DRAFT`/`PUBLISHED`/`SUPERSEDED`）、草稿/预览/发布/回滚/版本历史 API 与 `portal.config.draft`/`portal.config.publish`/`portal.config.rollback` 审计/幂等；通知模板与术语表 schema 校验/存储/前端编辑 | `PortalControllerIntegrationTest`、`PortalConfigStore` 集成测试、`PortalAppearancePanel.test.tsx` | 已补齐 |
| G-14 | FR-GOV-02 | 按 [ADR-0014](adr/0014-builtin-roles-idp-mapping.md) 收敛为内置 4 角色 + IdP 组映射（受控偏差），同步修订系统设计 §5.11/§6.1 口径；不新增角色 CRUD | `mvn -B verify`（Access/RBAC 集成测试）、`AccessPage.test.tsx` | 已按 ADR 收敛（受控偏差） |
| G-15 | NFR-SEC-02 | 高危漏洞 7 天 SLA 度量/超期告警/发布阻断工作流与脚本、runbook 操作（生产漏洞数据外部采集） | `python3 -m unittest scripts/test_vuln_sla.py`、CI `vulnerability-sla.yml` | 内部已补齐；生产数据 M6-09 |
| G-16 | NFR-MNT-03 | `check_pr.py` 强制迁移回滚方案/前向兼容声明，关键迁移回滚演练策略脚本 | `scripts/test_check_pr.py`、`test_release_scripts.py` | 内部已补齐；目标环境演练 M6-06 |
| G-17 | NFR-SEC-03/FR-AUD-04 | WORM 归档默认收紧为 `COMPLIANCE` 且默认禁止 `BYPASS_GOVERNANCE`（仅开发/测试显式覆盖），配置渲染/不可绕过测试 | `go test -race ./internal/auditarchive/...` | 内部已补齐；真实 WORM 桶 M6-07 |
| D-01~D-03 | FR-GOV-03/FR-ING-01 | 保持 ADR-0006/0011/0012 受控偏差口径；新增 ADR-0014 角色口径收敛 | 追溯矩阵保持受控偏差标注 | 受控偏差（外部现场 M6-03/M6-08） |

**本轮门禁证据（本地重放，分支工作区）**：`make verify-strict`、`make contract-check STRICT=1`（26 OpenAPI/3 Proto/2 Event）、`python3 scripts/check_docs.py`、`helm lint deploy/helm/tcgp`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_algorithm_deploy.py`（28+3 tests）、`bash scripts/release/test-migrations.sh`（如 Docker 可用；控制面 23 / 数据面 38 迁移断言）、`cd algorithm && uv run ruff check . && uv run pytest`（26 tests，覆盖率 ≥70%）、`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（160 tests）、`cd control-plane && mvn -B verify`、`cd data-plane && go vet ./... && go test -race ./... && go build ./...`。完整命令输出见 PR 证据与 CI 结果；本报告不将开发态证据外推为目标环境/生产验收结论，强依赖外部条件项统一由 M6（`docs/milestone-6-issues.md` §8）承接。

## 9. 2026-12-26 开发态收尾：v0.9.0 发布与本地 staging 复验（Issue #338）

> 本节只记录 M5 收口后的开发态收尾证据：文档基线同步、v0.9.0 制品发布与当前应用代码基线 `main@8a2c383` 的本地 K3s staging 复验；不改变 M5 验收口径、76 条符合 / 5 条部分符合结论与 M6 外部依赖阻塞边界。

### 9.1 代码与依赖收尾

- **G-01～G-17 内部缺口**：随 PR #335（Issue #334）合入 `main@1e2a080`，补齐数据域/设备组授权、规则停用、配置灰度与对账、检测审计链、审计查询过滤、联邦设备级下钻、VRP/NAC 适配、算法部署与训练、标准库扩充、TLS/mTLS 加固、门户配置版本流、漏洞 SLA、回滚门禁与 WORM 默认收紧；详细证据见本报告 §8 与 dev-verification-records.md §4.65。
- **依赖与基础镜像批处理**：PR #337（Issue #336）将 7 个 Dependabot PR 整合为一次验证（Spring Boot 4.2.1、JaCoCo 0.8.16、Go compress/crypto 更新、前端 minor/patch、control-plane 运行镜像 eclipse-temurin 26、data-plane 构建镜像 golang 1.27），并修复 `scripts/check_pr.py` 的 Dockerfile 白名单与单测；合并提交 `d78c199`。
- **当前应用代码基线**：`main@8a2c383`（`chore(main): release 0.9.0`）；M5 验收历史基线 `main@8596d5d` 与 #318 staging 基线 `main@6e3ca36` 仅作为历史证据保留。

### 9.2 Release v0.9.0 发布记录

- **发布流水线**：[run 51898805896](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51898805896) `success`（2026-12-26 13:12:53 CST）；`release-please`、`release-meta`、`prod` 审批、4 个镜像构建、前端包、Chart 与 `finalize-release` 全部成功。
- **prod 审批**：Environment `prod`，审批人 `pinglife80`，审批通过时间 2026-12-26 13:01:32 CST（`approval` job 05:01:29–05:01:32Z）。
- **Release 资产**：[v0.9.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.9.0) 共 7 项：`release-digests.txt`、4 份 SPDX-2.3 SBOM（algorithm/control-plane/data-plane/frontend）、Chart `tcgp-0.9.0.tgz`、前端包 `tcgp-frontend-v0.9.0.tar.gz`。
- **发布后校验**：`verify-release.sh v0.9.0` PASS（7 个资产齐全、4 份 SBOM SPDX-2.3、Chart version/appVersion 均为 0.9.0、前端包含 `index.html`、4 个镜像 digest 固定且与 Release Notes 一致、cosign 签名与 SBOM 证明有效、4 个多架构镜像校验通过）。
- **固定 digest（禁止 `latest`）**：
  ```text
  algorithm=ghcr.io/pinglife80/tcgp-algorithm@sha256:2258dcf1bc92bd35378653acc587ae50ef4d50178b31487a4758da92dd65be88
  control-plane=ghcr.io/pinglife80/tcgp-control-plane@sha256:e6e89ad7fec2940967a4ba72c8b12ee74dbed27da413488238eb026b34ba5b45
  data-plane=ghcr.io/pinglife80/tcgp-data-plane@sha256:dbf38be0e4cef1f06af82e35fbff50804e222b758acb233bbe95decbc15b523b
  frontend=ghcr.io/pinglife80/tcgp-frontend@sha256:047875bc82ac8528e2a6de8d982afdc9647ff39c4d6a09be903c2cb03c646298
  ```

### 9.3 本地 K3s staging 当前基线复验

- **环境与不可变制品**：沿用本地单节点 k3d/K3s `tcgp-staging`；当前应用代码 `main@8a2c383` 本地构建并推送的 staging 镜像 digest：control-plane `sha256:22cf4e97b71b0b41d8de86f3290ec031804553d663a2de12841c76c71b780df0`、data-plane `sha256:d6d4dbdd9d6f4e905f8e034bf7bf96f90a31f3763fef46d6cfea15bc85809971`、frontend 本地 staging `VITE_AUTH_MODE=dev-headers` 构建 `sha256:e432e98646b01e0118148f9967521aeceeb4b998ffca5d81f135f9875451eaa0`；基础设施沿用 §12 既有 digest。
- **升级与幂等**：升级前控制面 17 / 数据面 35 迁移；升级后控制面应用 V18–V23（6 条，`installed_on` 2026-12-26 05:59:43–05:59:45Z）、数据面应用 V36–V38（3 条，06:00:27Z），达到 **23/38**；同一 digest 后续 Helm revision 7–9 迁移 Job 输出 `Successfully validated 23 migrations` / `38 migrations` 且 `Schema "public" is up to date. No migration necessary.`；最终 Helm revision 9，Chart `tcgp-0.9.0` / appVersion `0.9.0`；`tcgp_control` 37 张表、`tcgp_data` 39 张表，`tcgp_migrate`/`tcgp_app` 均 `rolsuper=f`、`rolbypassrls=f`。
- **四类真实 staging smoke**：`scripts/release/deploy-staging.sh` 全流程 `DEPLOY_RC=0`（本地 `tcgp-dev` Compose 占用 18080–18082，复验使用空闲端口 28080–28082 传入 `CONTROL_BASE/DATA_BASE/WEB_BASE_URL`；不改变仓库脚本与镜像）：
  1. **真实主链**：规则发布 `R-STAGING-001`（`desiredVersion=1`）、Syslog UDP 重复投递 + HTTP Pull fixture 双入口幂等、Outbox/Kafka 3 条唯一结果、审批 `APPROVED` 后回读 `EFFECTIVE`、设备身份加密持久化 3、成功终态与审批审计通过；真实入口指标 `ingest received=536 emitted=4 duplicates=532 dead_lettered=0 syslog_enqueued=2 syslog_processed=2 syslog_dropped=0`，检测 `events_evaluated=4 results_produced=3 results_deduplicated=1 outbox_published=3 p95_ms=0.231 within_budget=true`；设备拒绝 `FAILED`+告警、回读不一致 `ROLLED_BACK` + `reconciliation_differences=2`、超时删除数据面 Pod 后 `RecoverPending` 重试耗尽 `FAILED`（attempts=2）与终态审计均通过。
  2. **授权**：`staging-auth.sh` 全部通过（缺失上下文/非法角色/无权限/只读/L3 403/合法字段查看明文并审计/双链校验）。
  3. **Web**：已部署前端真实旅程 `6 passed`；六页五态/axe/安全回归（本地 dev 服务，含 OIDC 会话 mock）`101 passed`（1.3m）。
  4. **恢复**：重启前双链 `lengths=[71, 221]`、数据库计数 `events/results/actions/audits/outbox_pending=39|39|31|221|0`、规则发布记录 `count=1`、`dataPlaneReachable=true partial=false rulesTotal=1`；重启控制面后规则发布与双链保持；重启数据面后持久计数 `39|39|31|222|0`、双链 `[71, 222]` 均有效。
- **迁移空库/重复测试**：`bash scripts/release/test-migrations.sh` PASS（空库与重复迁移两次、角色表隔离，迁移数保持 23/38）。

### 9.4 门禁与证据

- 本地重放：`make verify-strict` PASS、`python3 scripts/check_docs.py` PASS、`helm lint deploy/helm/*` PASS、`python3 -m unittest scripts/release/test_*.py`（61 tests OK）、`bash scripts/release/test-migrations.sh` PASS（23/38）。
- 原始证据（仓库忽略）：`.artifacts/staging-wrapup/deploy-staging.log`、`build-images-2.log`、`test-migrations.log`、`journey.env`、`recovery-enforcement-stats.json`、`pf-control.log`/`pf-data.log`/`pf-frontend.log`；历史 #318 证据仍在 `.artifacts/staging-318/`。

### 9.5 边界

- 本节为开发/测试环境与发布流水线收尾证据，不等同于目标生产环境、外部真实资源（企业 IdP/KMS/WORM/APM/NAC/多厂商设备）、多节点 K8s 或容量/SLO 达标结论；这些仍按 [milestone-6-issues.md](milestone-6-issues.md) §8 由 M6 验收，M6 保持 planned 且受外部依赖阻塞。

## 10. 2026-12-26 规划需求复审整改复核

依据 `.trae/specs/audit-planning-gaps-recheck/{spec.md,tasks.md}` 对 P1/P2/P3 与文档漂移任务完成内部整改并本地重放门禁：

- **核心能力闭环**：数据面运行态名单目录/历史/`time_window.threshold`（G2-01）、控制面生产名单目录接区域真实名单元数据并支持规则发布校验（G2-01＋ADR-0016）、DLQ 内部查询与重放端点及审计（G2-02）、采集任务入标准化/检测管线（G2-03）、设备证明/NAT 接线（G2-04）、告警升级渠道与通知 `target`/payload（G2-05）、审计 traceId/decision/keyword 下推与分页（G2-06）、控制面 ECS JSON 日志/跨服务 trace/1% 采样/USE 指标（G2-07）、生产默认关闭明文 Syslog（G2-08）、Terraform 骨架（G2-09）、联邦查询 ADR-0015 与 PG 集成测试（G2-10/G2-22）、影子模式与内部样本抽取端点画像脱敏/审计（G2-11）、首批 P0 规则库与调优 SOP（G2-12）、合规材料初稿（G2-13）、M6 双跑/回滚门禁与 rollback 脚本（G2-14/G2-24）。
- **工程与治理**：V11 contract 清理受控计划（G2-15，未自动执行以保持双写兼容）、连接级并发上限（G2-16＋ADR-0016 磁盘缓冲边界）、sFlow/NetFlow 与名单相关受控边界记录（G2-17/G2-18＋ADR-0016）、准入 RATE_LIMIT 显式拒绝与空集合 ACK（G2-19）、积压/证书运维告警（G2-20）、上级组回退/漂移定时任务（G2-21）、漏洞 SLA 发布阻断（G2-23）、PG 幂等结果持久化 V24 与策略冻结闸门（G2-25/G2-26）、SMS 报表口径收敛（G2-27）、前端覆盖率口径明确（G2-28）、金丝雀模板与静态测试（G2-29）、自定义 BI 删除承诺（G2-30）、ADR-0016 设计差异记录（G2-31）、规则审批强度按现有发布门禁/受控说明保留并记录后续内部增强项（G2-32）。
- **文档与 M6**：系统设计 §15/§13.1/附录 E、milestone-6 M6-06/M6-08/M6-09/M6-10 与 §8、metrics、m3 执行包/验收报告/Issue 清单、m2 支持矩阵/字段字典/验收/Issue、decision-list、roadmap、runbook、protection.json、AGENTS §5 等漂移已同步；M6 仍受外部依赖阻塞，不宣称生产验收通过。
- **门禁重放**：`make verify-strict`、`make contract-check`、`python3 scripts/check_docs.py`、`helm lint deploy/helm/*`、`python3 -m unittest scripts/release/test_*.py scripts/test_check_pr.py`、`bash scripts/release/test-migrations.sh` 等在最终本地回归中重放（结果见提交证据；任何失败就地修复）。
- **最终重跑计数（2026-12-26，当前工作区）**：契约 strict 26 OpenAPI/3 Proto/2 Event；前端 27 files / 160 tests；控制面 `mvn -B verify` 403 tests（JaCoCo 门槛达标）；数据面 `go vet ./... && go test -race ./... && go build ./...` 全包通过；算法 ruff/pytest 27 tests / 覆盖率 86.17%；迁移控制面 24 / 数据面 38；Helm/ArgoCD/Terraform/PR 与发布脚本 54 tests PASS。
