# M1 最终全量验收记录（#154）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M1-ACC-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-22 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 代码验证基线 | `main@1787fb2691169465b870bbc0251f6bc267f24f6d`（PR #171 squash 合并；含 PR #156～#168 全部整改及本地 K3s staging 实测修复与四类集群 smoke） |
| 代码基线 CI | main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892)（`headSha=1787fb2`）全绿：`verify`、`secret-scan`、`docs`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage` 全部 success；整体结论 success |
| 文档同步提交 | 本文件所在 docs-only PR（合并后关闭 #154/#155；不改变可执行代码，证据绑定代码基线 `1787fb2`；合并后 main CI 与合并 SHA 见 #154/#155 评论） |
| 环境 | Linux 6.8.0 x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；Go 1.22.2 / 1.26 工具链；Python 3.11/3.12；pnpm、Maven、uv；kubectl v1.38.0、Helm v3.16.4、k3d v5.9.0、K3s `v1.35.5+k3s1`（本地单节点） |
| 验收口径 | 系统设计 §14.1 R1“单区域 2,000 终端验收通过”、NFR-PERF-01/02/04、覆盖率 ≥70%、复验 Checklist 要求当前 SHA/可重复命令/原始证据；#148 真实 Kubernetes staging 按用户授权以本地单节点 k3d/K3s 执行并如实标注边界 |
| 日期说明 | 2026-12-22（Asia/Shanghai） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 最终命令矩阵（代码基线 `1787fb2`）

| 命令 | 结果 | 原始证据（本地 `.artifacts/`，不入 Git） |
|---|---|---|
| `make verify-strict` | PASS（RC=0）：前端 26 tests + build；控制面 176 tests 0 failures + JaCoCo `All coverage checks have been met`；数据面 `go vet`/`go test -race`/`go build` 通过；算法 15 tests、覆盖率 98.39%；契约校验通过 | `.artifacts/final-1787fb2/verify-strict.log` |
| `make contract-check STRICT=1` | PASS：7 OpenAPI / 3 Proto / 2 Event，strict 模式 | `.artifacts/final-1787fb2/contract-check.log` |
| `bash scripts/release/test-migrations.sh` | PASS：控制面/数据面空库与重复迁移各两次，迁移数保持 2/8，角色表隔离通过 | `.artifacts/final-1787fb2/test-migrations.log` |
| `python3 scripts/release/test_helm.py` | PASS：19 tests OK（生产/预发不可变 digest、生产 URL 校验、单集群 staging 服务发现、NetworkPolicy egress、HPA/PDB/拓扑渲染等） | `.artifacts/final-1787fb2/test-helm.log` |
| `helm lint deploy/helm/tcgp` | PASS：1 chart linted，0 failed（仅 icon 建议提示） | `.artifacts/final-1787fb2/helm-lint.log` |
| 缺失 digest / 生产 URL 直接 `helm template` 反例 | PASS：缺 `image.digest`、缺 `migrations.image.digest`、缺 `DATA_PLANE_URL`、生产使用 ClusterIP URL 均返回 `rc=1` 并输出对应拒绝信息；三角色生产/staging 正例全部渲染为 `@sha256` 摘要 | `.artifacts/final-1787fb2/helm-negative-and-render.log` |
| `python3 scripts/check_docs.py` | PASS：规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步与版本连续性 | `.artifacts/final-1787fb2/check-docs.log` |
| `make smoke` | PASS：真实 Syslog + HTTP Pull 双入口、重复幂等、Outbox/Kafka、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→SIGKILL→重启恢复、冒烟与 Kafka 契约脱敏验证；`results=17 published=17 unpublished=0` | `.artifacts/final-1787fb2/make-smoke.log` |
| `pnpm --dir frontend test:e2e:journey` | PASS：6 passed（对已部署 K3s staging 前端执行真实主链旅程） | `.artifacts/final-1787fb2/playwright-journey.log`、`frontend/.artifacts/web/journey/` |
| `pnpm --dir frontend test:e2e:states` | PASS：40 passed（六页 loading/empty/forbidden/partial/timeout + 角色矩阵、L3 明文确认、BLOCKED、axe；`WEB_BASE_URL` 指向 K3s staging 前端） | `.artifacts/final-1787fb2/playwright-states.log`、`frontend/.artifacts/web/states/` |
| `bash scripts/release/recovery-drill.sh` | PASS（基线 `1787fb2`）：空库/重复迁移 2/8 不变；控制面/数据面真实重启；命令状态恢复/补偿/重试耗尽；DLQ 跨重启与幂等重放；审计内容篡改/删尾/整链删除/告警；待补写跨重启自动落链（seq=2）；最终双链 `valid=true control=2 region=6` | `.artifacts/final-1787fb2/recovery-drill.log`、`.artifacts/recovery/drill-20261222114818-4140122.log` |
| `bash scripts/release/perf-baseline.sh` | PASS（基线 `1787fb2`）：2,000 终端真实主链（Syslog 1,000 + HTTP Pull 1,000，90s 窗口）；检测 P50 31.791ms / P95 224.383ms / P99 242.109ms；处置回读 P50 156.195ms / P95 211.888ms / P99 236.018ms；成功率 1.0000；错误率 0；Outbox 最终未发布 0；API 读 P95 `/compliance-results` 5.167ms、`/actions` 13.733ms | `.artifacts/final-1787fb2/perf-baseline.log`、`.artifacts/final-1787fb2/perf-summary.json`、`.artifacts/perf/perf-events.csv` |
| `bash scripts/release/coverage-dataplane.sh` | PASS：数据面核心域合计 75.33%（detection 76.64%、query 79.23%、enforcement 71.45%、ingest 75.31%、pipeline 72.46%、normalize 83.25%、identity 87.50%、l3 74.52%） | `.artifacts/final-1787fb2/coverage-dataplane.log` |
| `bash scripts/release/deploy-staging.sh`（本地单节点 K3s `tcgp-staging`） | PASS（`DEPLOY_RC=0`）：三角色 values + 不可变 digest 部署；迁移 Job 控制面 2/数据面 8；四类真实 staging smoke（主链/授权/Web/恢复）全部 PASS | `.artifacts/staging/final-deploy-staging-2.log`；详细报告见 [staging-k3s.md](staging-k3s.md) |
| `make release-check TAG=<版本>` | 不适用：本整改周期未触发制品发布/tag；发布 workflow 需 prod Environment 人工审批与 release-please 版本 PR，未伪造 Release 产物 | 见 [runbook.md](runbook.md) §3 |

## 2. #148 本地单节点 K3s staging 验收摘要

用户明确授权使用 k3d 容器化 K3s 作为 #148 实际部署验收环境；本环境为**本地单节点 K3s（`v1.35.5+k3s1`），不等同于托管云 staging**。完整记录见 [staging-k3s.md](staging-k3s.md)，关键证据：

- 集群与部署快照：`.artifacts/final-1787fb2/staging-cluster-snapshot.log`（单节点 Ready；release `tcgp-control-plane`/`tcgp-data-plane`/`tcgp-frontend` 均 deployed；全部 Pod Ready/Running；images 为不可变 digest；PVC `local-path`）。
- 迁移：控制面仅执行 2 条控制面迁移、数据面仅执行 8 条区域迁移；重复升级后均输出 `Schema "public" is up to date. No migration necessary.` 且计数保持 2/8；表集合与 owner 隔离、`tcgp_app` 非 superuser/非 BYPASSRLS、RLS 无上下文 0 行、匹配租户/区域 12 行、跨区域 0 行：`.artifacts/final-1787fb2/staging-migration-evidence.log`、`staging-repeat-migrations.log`、`staging-rls-roles.log`。
- 服务发现与 NetworkPolicy：staging 控制面 `DATA_PLANE_URL=http://tcgp-data-plane:8081`，BFF runtime `dataPlaneReachable=true partial=false`；控制面实测 `ALLOWED tcgp-data-plane:8081`、`ALLOWED postgres:5432`、`BLOCKED tcgp-frontend:8080`、`BLOCKED pull-fixture:9000`、`BLOCKED kafka:9092`；数据面到 fixture 的 9000 出站由 staging-only 策略放行并由真实 HTTP Pull 成功证明：`.artifacts/final-1787fb2/staging-service-discovery.log`、`staging-networkpolicy.log`。
- 四类真实 smoke：完整日志 `.artifacts/staging/final-deploy-staging-2.log`；主链实测 events=3/results=3/outbox=3/EFFECTIVE=2/device=3/audit=2/trace=1，设备拒绝 FAILED、回读不一致 ROLLED_BACK、超时 RETRYING→删除数据面 Pod→FAILED attempts=2；授权 14 项 PASS；Web Playwright journey 6 passed、states 40 passed；控制面/数据面 Pod 重启前后持久计数 `12|12|10|10|0`、规则发布保留、双链 `valid=true`。
- 生产 profile 前端对象验证（独立命名空间 `tcgp-prod-verify`）：2/2 Ready；HPA `cpu: 2%/70%`、`ScalingActive=True`、min 2/max 6；PDB `Current=2`/`Desired=1`/`Allowed disruptions=1`；`topologySpreadConstraints` 为 `topology.kubernetes.io/zone`、`maxSkew=1`、`ScheduleAnyway`：`.artifacts/final-1787fb2/staging-prod-profile-frontend.log`。

## 3. CI 与合并状态

- PR #156～#168 已按堆叠顺序 squash 合并至 `main@72b5d0d5796fdb3336113148c9af70a2b0f3a2ce`；PR #171（修复本地 K3s staging 实测暴露的非数值容器用户、规则名称 UTF-8 长度、审计时间戳纳秒/微秒不一致、控制面 staging egress 并固化四类 staging smoke）已 squash 合并至 `main@1787fb2691169465b870bbc0251f6bc267f24f6d`。
- 代码基线 `1787fb2` 的 main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892) 为 success：`verify`、`secret-scan`、`docs`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage` 全部 success；同 SHA 的 `codeql`/`release` runs 亦为 success。
- `main` 分支保护经 API 核对保持 8 项 required checks：`verify`、`secret-scan`、`docs`、`compliance`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage`；`strict=true`、`enforce_admins=true`、`required_linear_history=true`、`allow_force_pushes=false`、`allow_deletions=false`。
- 本验收报告所在 docs-only PR 合并后触发 main CI，合并 SHA/CI run 与 #148 证据评论回填见 #154/#155；文档提交不改变代码基线，全部可执行代码证据仍绑定 `1787fb2`。
- `recovery-drill.sh` 与 `perf-baseline.sh` 使用独立 Compose 项目并在退出时由 `trap` 清理容器/卷；`make smoke` 的 `tcgp-mainline-e2e` Compose 栈不会自动销毁，需执行 `docker compose -p tcgp-mainline-e2e -f deploy/compose/docker-compose.dev.yml -f tests/e2e/docker-compose.mainline.yml down -v --remove-orphans` 清理（见 [runbook.md](runbook.md) §3.7）。本地 `.artifacts/` 与 `.artifacts/staging/k8s/` 编排清单为忽略的本地产物，不写入 `main`。

## 4. 验收 Checklist 对照结论

所有硬检查点均已在代码基线 `1787fb2` 上具备当前 SHA、可重复命令与原始证据：

- **真实主链与持久恢复**：真实 Syslog/HTTP Pull 双入口、重复幂等、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→Pod 删除/重启恢复、Outbox/Kafka、设备/命令/尝试/DLQ/告警/审计持久化、规则发布跨重启保持、审计待补写跨重启自动落链，由 `make smoke`、恢复演练、K3s staging 主链/恢复 smoke 与 CI `e2e-mainline` 共同验证。
- **规则、审计与数据安全**：规则失败回归阻断、区域隔离/错误 checksum、审计篡改/前序哈希/序号/尾部删除/整链删除告警、L3 明文授权/字段白名单/审计提示、Compose/CI/集群使用非 owner 非超级用户非 BYPASSRLS 应用账号与 RLS 跨租户/区域反例、DLQ 跨重启与幂等重放、pepper/HMAC/DEK/KEK 职责与 fake KMS 轮换/历史读取、Outbox 以 `device_id_hash` 为 Key 与多 relay 顺序、合成 MAC/保留 IP 脱敏，由 `verify-strict`（176 控制面测试、Go `-race` 全包）、`recovery-drill.sh`、staging 授权/RLS smoke 与 `isolation-redaction` CI 验证。
- **契约与前端**：`make contract-check STRICT=1`（7 OpenAPI/3 Proto/2 Event）、生成漂移/运行时契约、`BLOCKED` 语义、六页五态与局部失败隔离、角色矩阵、L3 明文确认、axe、真实主链 Playwright 旅程（6 passed/40 passed）及 CI 门禁，由本地与 K3s staging Web smoke 验证。
- **部署、性能与门禁**：中心/区域迁移隔离与空库/重复迁移、生产缺 digest/生产 URL 反例、staging/生产服务发现、单集群 staging 四类 smoke、Helm lint/template/test、NetworkPolicy、HPA/PDB/拓扑配置、必需 CI 门禁与机器人等价校验、2,000 终端真实主链报告、三端覆盖率 ≥70% 均通过；全套命令矩阵见 §1。
- **文档与复盘**：README、Runbook、metrics、决策清单、内审记录、M1/M2 清单与系统设计矩阵已同步当前基线与外部未实现边界，`python3 scripts/check_docs.py` 通过；十二类缺口复盘见 [milestone-1-issues.md](milestone-1-issues.md) §7。

**结论**：M1 重新验收硬检查点全部满足，M1 恢复为“已完成”（2026-12-22，代码验证基线 `1787fb2`）。#148 已按用户授权以本地单节点 K3s 完成并如实标注边界；#154/#155 随本报告合并关闭。

**如实边界（不得外推）**：

- 单节点 K3s 未验证多节点/跨可用区实际打散、节点故障迁移或中间件高可用；生产 profile 前端 HPA 已验证 metrics-server CPU resource metric 与 PDB/拓扑约束，未安装外部自定义 metrics adapter，未在本地集群验证 Ingress 控制器与 cert-manager TLS。
- 2,000 终端性能基线为单区域本地 Compose + 模拟适配器结果（约 22.2 事件/秒、90s 窗口），不代表生产硬件、跨主机 Kafka/PostgreSQL 或 NFR-PERF-03 50,000 EPS 峰值容量。
- 真实 OIDC/AD 联邦、外部 KMS/Vault、WORM/冷热归档、多区域自治/联邦查询、外部 APM/告警通道、真实厂商全矩阵仍为 M2/R3 目标或外部未就绪项，未计入 M1 已完成范围，也未写成当前已实现。

## 5. 遗留风险

- 本地单节点 K3s 的 PostgreSQL/Kafka 为单副本 local-path PVC；正式 staging/生产须按 ADR-0007 采用托管或高可用中间件并验证备份恢复。部署 data-plane 前须预创建 `detected.results` topic（本次 staging 规程已记录），避免 consumer group 在无 topic 时 0 partition 分配。
- 本地 staging 的 PostgreSQL/Kafka/pull-fixture 与 k3d registry mirror 编排保留在本地产物 `.artifacts/staging/`，未纳入仓库 Chart；托管集群需使用目标环境中间件/Registry 并完成对应环境验收，不能直接照搬本地临时清单。
- 单区域本地 Compose 性能基线不含生产网络、跨主机中间件或 Kubernetes 调度开销；容量与 SLO 压测须在目标环境另行执行。
- DLQ HTTP 查询/重放端点、WORM/冷热归档、真实 OIDC、外部 KMS/Vault、多区域自治与真实厂商全矩阵属于后续范围或未实现能力，未带入 M1 声明。
- Kafka 首次自动建主题时本地冒烟会记录瞬态 Outbox 重试，最终投递无丢失；生产部署应预创建主题并保持监控。
