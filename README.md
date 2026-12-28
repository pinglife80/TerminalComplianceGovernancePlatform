# 终端合规治理平台（TCGP）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-README-001 |
| 版本 | V1.5 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.2 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-28） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md；docs/user-manual.md；docs/dev-verification-records.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-27 | 文档入口补充系统运维管理手册（docs/runbook.md）与系统用户使用手册（docs/user-manual.md） | 开发者 | 文档入口 |
| V1.2 | 2026-12-28 | 手册重构同步：运维手册 V3.0、用户手册 V2.0，新增开发态功能与验证记录入口（docs/dev-verification-records.md），修正历史开发记录引用 | 开发者 | 文档入口 |
| V1.3 | 2026-12-28 | M6 进入 active：目标形态按 ADR-0008/0010 已固定（单区域小规模试点默认 D/E，大规模/高可用 A/B/C）；D/E 量级与资源配额建议见 docs/deployment-topologies.md §2.8；外部生产服务与客户现场参数作为现场移交项，不阻塞开发、验收与交付 | 开发者 | 状态同步 |
| V1.4 | 2026-12-28 | M6-01 合并关闭（PR #361）、M6-02～M6-10 Issue #362～#370 创建，新增 M6 项目内交付基线与复验记录 docs/m6-project-baseline.md；同步 roadmap V3.18 与 milestone-6 V0.8 | 开发者 | 状态同步 |
| V1.5 | 2026-12-28 | M6 项目交付验收通过（done）：新增 docs/m6-acceptance.md（TCGP-M6-ACC-001），明确项目完成/交付条件与客户侧条件边界；同步 roadmap V3.19 与 milestone-6 V0.9 | 开发者 | 状态同步 |

中心治理、区域自治、闭环处置的终端合规治理基础设施。当前 **M2 已完成**（2026-12-23 验收通过，代码验证基线 `main@a94ea85`；M1 已完成并冻结），**M3 已于 2026-12-25 完成开发态收口（dev-done，代码基线 `main@2f324b0`）**：M3-01～M3-09、M3-11、M3-12 开发态功能/契约/本地验证已落地，M3-10 开发态验收报告见 [docs/m3-acceptance.md](docs/m3-acceptance.md)，M3-09 性能/混沌证据见 [docs/perf-m3-baseline.md](docs/perf-m3-baseline.md)；**M4 已于 2026-12-25 完成开发态收口（dev-done，代码基线 `main@98acf2f`）**：M4-01～M4-06、M4-09 开发态功能、契约、迁移与本地验证落地（容量模型/合成负载基线、行为基线与模型治理、合规标准库、SLO/错误预算与灾备代码路径、门户定制/实时推送/国际化、成本模型与优化清单、接入协议增强），验收报告见 [docs/m4-acceptance.md](docs/m4-acceptance.md)，开发态遗留缺口 #306/#307 已建单并分别移交 M5-05/M6-05；**M5 已于 2026-12-25 完成开发/测试环境系统设计符合性验收收口（dev-done，代码基线 `main@8596d5d`）**：系统设计 V1.4 §3.2/§3.3 共 81 条 FR/NFR 逐条追溯（76 条符合含 ADR-0006/0011/0012 与 M6 边界说明及 #306 复核/#318 复验、5 条部分符合均有缺口/移交 Issue #307/#319（#306 业务明细双语与 SSE 等价性、#317 门户态势总览与模型治理页面已实现并关闭）；#318 本地 K3s staging 重部署与四类 smoke 复验已于 2026-12-25 在 `main@6e3ca36` 通过并关闭，见 [docs/staging-k3s.md](docs/staging-k3s.md) §12），全量门禁与真实主链 CI 重放 PASS，验收报告见 [docs/m5-acceptance.md](docs/m5-acceptance.md)、追溯矩阵见 [docs/m5-traceability.md](docs/m5-traceability.md)；**2026-12-26 开发态收尾完成**：G-01～G-17 内部缺口随 #335 合并、依赖与基础镜像批处理随 #337 合并、Release v0.9.0 已发布（prod 审批 `pinglife80`，`verify-release` PASS），本地 K3s staging 在 `main@8a2c383` 升级至控制面 23 / 数据面 38 迁移并重放四类 smoke PASS（[docs/staging-k3s.md](docs/staging-k3s.md) §13、dev-verification-records.md §4.66）；**M6（生产级指标与目标环境验收，承接 M3/M4/M5 推后生产级验收与原 M4-08，[docs/milestone-6-issues.md](docs/milestone-6-issues.md)）已于 2026-12-28 项目交付验收通过（done，代码基线 `main@991428a`、制品基线 v0.11.1，报告 [docs/m6-acceptance.md](docs/m6-acceptance.md)）**：项目完成/交付条件全部满足（目标形态按 ADR-0008/0010 固定：单区域小规模试点默认 D/E，大规模/高可用选 A/B/C；D/E 量级与资源配额建议见 [docs/deployment-topologies.md](docs/deployment-topologies.md) §2.8）；客户侧现场部署/联调/风险接受/Go-NoGo 属交付移交内容，不属项目任务、不阻塞项目交付；M6 目标环境执行包见 [docs/m3-target-env-execution-pack.md](docs/m3-target-env-execution-pack.md)，改进项 Issue #269/#270/#271 归属 M6；设计基线为《终端合规治理平台系统设计方案》V1.4；历史验收与 demo 输出不作为当前完成证明。

## 1. 状态与要求

- 项目等级：L3
- 当前实现审查基线：`main` / `origin/main` @ `8a2c383`（2026-12-26 v0.9.0 发布与开发态收尾应用代码基线：M5 符合性验收、#335 内部缺口补齐、#337 依赖批处理合并后；M5 验收历史基线 `main@8596d5d`，M4 代码基线 `main@98acf2f`，M3 收口基线历史 `main@2f324b0`，M2 收口基线历史 `main@a94ea85`，可执行代码等价 Release v0.6.1 `main@6ec88e3`）
- 当前代码验证基线：`main@8a2c383`（Release v0.9.0；2026-12-26 开发态收尾：G-01～G-17 内部缺口随 #335 合并，#337 依赖与基础镜像批处理更新，v0.9.0 发布流水线 run 51898805896 全绿且 `verify-release.sh v0.9.0` PASS（prod 审批 `pinglife80`，2026-12-26 13:01:32 CST）；本地 K3s staging 在 `main@8a2c383` 升级至控制面 23 / 数据面 38 迁移并重放四类 smoke PASS（`DEPLOY_RC=0`，[docs/staging-k3s.md](docs/staging-k3s.md) §13）；`make verify-strict`、`python3 scripts/check_docs.py`、`bash scripts/release/test-migrations.sh`（23/38）重放 PASS（契约 26 OpenAPI/3 Proto/2 Event、前端、控制面、数据面、算法）；M5 历史验证基线 `main@8596d5d` 与 #318 staging 基线 `main@6e3ca36` 保留为历史证据）
- 当前有效证据：M5 开发/测试环境符合性验收报告（81 条 FR/NFR 逐条追溯、76 条符合/5 条部分符合均有缺口/移交 Issue #307/#319（#306、#317、#318 已关闭）、命令矩阵、残余风险与 M6 移交输入）见 [docs/m5-acceptance.md](docs/m5-acceptance.md) 与 [docs/m5-traceability.md](docs/m5-traceability.md)；#318 本地 K3s staging 重部署与四类 smoke 复验证据见 [docs/staging-k3s.md](docs/staging-k3s.md) §12，v0.9.0 开发态收尾复验与发布记录见同文 §13 与 dev-verification-records.md §4.66；M4 开发态验收报告见 [docs/m4-acceptance.md](docs/m4-acceptance.md)，容量模型见 [docs/capacity-model-m4.md](docs/capacity-model-m4.md)、开发态合成负载与瓶颈验证见 [docs/perf-m4-baseline.md](docs/perf-m4-baseline.md)、成本模型见 [docs/cost-model.md](docs/cost-model.md)、灾备演练见 [docs/disaster-recovery.md](docs/disaster-recovery.md)、SSE 决策见 [docs/adr/0012-portal-realtime-sse.md](docs/adr/0012-portal-realtime-sse.md)；M3 开发态验收报告见 [docs/m3-acceptance.md](docs/m3-acceptance.md)，M3-09 合成负载与混沌基线见 [docs/perf-m3-baseline.md](docs/perf-m3-baseline.md)，M6 生产级验收目标环境执行包见 [docs/m3-target-env-execution-pack.md](docs/m3-target-env-execution-pack.md)；M2 收口验收报告见 [docs/m2-acceptance.md](docs/m2-acceptance.md)，支持矩阵见 [docs/m2-pilot-support-matrix.md](docs/m2-pilot-support-matrix.md)；M1 最终验收见 [docs/final-acceptance.md](docs/final-acceptance.md)，2,000 终端性能基线见 [docs/perf-baseline.md](docs/perf-baseline.md)，本地单节点 K3s staging 部署与四类 smoke 见 [docs/staging-k3s.md](docs/staging-k3s.md)；历史 demo 输出不作为验收证据
- 交付路线图：[docs/roadmap.md](docs/roadmap.md)；M1 已完成并冻结，M2 已完成验收并归档 done，**M3 已于 2026-12-25 完成开发态收口（dev-done，`main@2f324b0`）**，**M4 已于 2026-12-25 完成开发态收口（dev-done，`main@98acf2f`）**，**M5 已于 2026-12-25 完成开发/测试环境系统设计符合性验收收口（dev-done，`main@8596d5d`）**（[docs/milestone-5-issues.md](docs/milestone-5-issues.md) V1.5，Issue #309～#316 关闭，#307/#319 缺口跟踪，#306、#317、#318 已关闭）；**2026-12-26 开发态收尾完成**（v0.9.0 发布、文档基线同步、本地 staging 复验与迁移 23/38，Issue #338 关闭）；生产级/目标环境验收统一归 M6，不再混入 M4/M5，不宣称生产验收通过；**M6（生产级指标与目标环境验收）已于 2026-12-28 项目交付验收通过（done）**，代码基线 `main@991428a`、制品基线 v0.11.1，验收报告见 [docs/m6-acceptance.md](docs/m6-acceptance.md)，项目内基线与复验见 [docs/m6-project-baseline.md](docs/m6-project-baseline.md)；M6-01 #360 与 M6-02～M6-10 跟踪 Issue #362～#370 随项目交付验收关闭；客户侧现场部署/联调/风险接受/Go-NoGo 属交付移交内容，不属项目任务、不阻塞项目交付；[docs/milestone-4-issues.md](docs/milestone-4-issues.md) V1.1 已关闭 M4 开发态跟踪
- 部署形态：支持 A/B/C 三种 K8s/K3s 真实部署形态（A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s，推荐 C 用于高可用/中大规模）；最小规模生产形态为 Compose 单机 D（[ADR-0009](docs/adr/0009-compose-single-host.md)）与 K3s 单节点 E（[ADR-0010](docs/adr/0010-minimal-production-modes.md)，最小 values 与预检/安装/备份恢复脚本已实现），二者为 M6 单区域试点默认最小规模生产形态；开发/测试默认本地自建，资源与性能推荐见 [docs/deployment-topologies.md](docs/deployment-topologies.md) 与 [ADR-0008](docs/adr/0008-deployment-topologies.md)；D 生产配置、TLS/Secret 与备份恢复脚本已实现（`deploy/compose/docker-compose.prod.yml`、`deploy/compose/prod/`），M2 已完成本地/静态/模拟配置与脚本验证，目标主机验收、逐环境风险接受与外部 KMS/Vault 现场适配归 M6
- 前端：React 19 + TypeScript + Ant Design 6，pnpm；M3-11 已补齐门户运营页面（`/actions` 审批交互、`/alerts` 告警中心、OIDC 登录/会话/刷新/登出）：OIDC 模式按服务端会话派生租户/区域/角色并携带 CSRF，生产构建默认不启用本地测试身份选择器；本地 Compose 默认通过内置 Keycloak 测试 IdP 走真实 OIDC 登录，本地 DEV（`pnpm dev`）保留测试身份回退，仅自动化测试覆盖层/显式 `VITE_AUTH_MODE=dev-headers` 测试构建保留测试身份选择器。M3-12 开发态补齐规则灰度/定时/PAUSED（`/rules`）、名单管理（`/lists`，仅脱敏占位/HMAC、导入回执/解封/DEK 轮换/到期回收）、区域态势与联邦聚合（`/federation`，仅聚合无明细）与区域自治对账（`/autonomy`，差异/冲突人工确认、差异 CSV 导出）；报表与订阅页 `/reports` 已接入 M3-08（聚合指标/规则分页/区域对比/导出水印签名/订阅定时投递与重试运行记录）；检测结果页 `/compliance-results` 已支持标记误报（分类/原因/可选名单误命中解封）并展示复核记录、规则样例库反馈与改进项闭环（UC-05）；审计查询页 `/audit` 已补齐审计归档清单/校验、区域根哈希锚点连续性、删除证明、立即归档（仅 ADMIN）、到期删除审批与带审批编号/用途/水印/签名的审计导出面板；用户与权限管理只读页 `/access` 按 IdP 组映射模式展示角色-权限矩阵与 OIDC 组映射（不提供用户 CRUD/口令存储，正式豁免已记录于 ADR-0011；目标环境 OIDC 联调纳入 M6 生产级验收）。M4-05 已落地门户品牌/主题/文案配置（`/settings` 门户外观面板，按租户/区域持久化并写审计）、中英文与 UTC/本地时区切换（门户外壳/导航/页面标题/登录页/门户面板/实时状态及可配置文案）以及 SSE 实时事件流（`GET /api/v1/bff/events`，按当前租户/区域推送告警/处置/节点摘要，断线 1s–30s 退避与轮询降级；SSE 与设计 WebSocket 表述差异见 [ADR-0012](docs/adr/0012-portal-realtime-sse.md)；#306 已补齐业务明细中英双语词典（M5 补口后 1959 条，含源码 key 扫描）并通过 SSE 等价性复核关闭，见 dev-verification-records.md §4.63）。#317 已补齐门户态势总览 `/overview`（合规率/在线终端/未闭环告警/处置成功率四项 KPI、区域地理分布、设备类型分布、合规趋势与实时告警流）与模型治理 `/models`（模型版本/路由/灰度/漂移与 ADMIN 发布/回滚/漂移操作，只读角色禁用写操作），复用 `/reports`、`/devices`、`/alerts` SSE 与 `/api/v1/models`（dev-verification-records.md §4.62）。验证范围限本地/测试，边界见 [docs/m2-pilot-support-matrix.md](docs/m2-pilot-support-matrix.md) §3.6 与 [dev-verification-records.md](docs/dev-verification-records.md) §4.6
- 控制面：Java 17 + Spring Boot 4.2.1，Maven
- 数据面：Go 1.26（构建镜像 Go 1.27）
- 算法：Python 3.11，uv
- 编排：Kubernetes 1.26+ / K3s，Helm
- 默认分支：`main`；仓库可见性：public（脱敏要求与可见性无关）

## 2. 快速开始

```bash
cp .env.example .env
docker compose -f deploy/compose/docker-compose.dev.yml up -d
make verify
```

本地 Compose 默认内置 **Keycloak 测试 IdP**（仅开发/演示，不是生产身份源），访问 `http://localhost:15173` 会展示真实 OIDC 登录页，可用预置演示账号登录：

| 账号 | 口令 | 平台角色 |
|---|---|---|
| `operator` | `operator123456` | OPERATOR |
| `admin` | `admin123456` | ADMIN |
| `auditor` | `auditor123456` | AUDITOR |
| `viewer` | `viewer123456` | VIEWER |

Keycloak 管理控制台（仅本地）：`http://localhost:18083/admin`（`local-admin` / `keycloak123456`）。测试 IdP 预置单租户/区域声明与固定 `amr=["pwd","otp"]` 用于覆盖 MFA 断言，禁止用于生产；生产环境必须配置企业 OIDC IdP（ADR-0006）。真实 OIDC 登录/登出 E2E：`bash tests/e2e/oidc-login.sh`；测试脚本使用受信任请求头的场景由 `tests/e2e/docker-compose.mainline.yml` / `docker-compose.recovery.yml` 覆盖关闭 OIDC，不改变开发默认登录方式。

最终用户与管理员的门户操作指引见 [docs/user-manual.md](docs/user-manual.md)；运维部署、巡检、故障处置与告警 Runbook 见 [docs/runbook.md](docs/runbook.md)。

本地缺少 Node/Java 等工具链时 `make verify` 会跳过对应模块；提交前请安装依赖或使用 `make verify-strict`。

> 本地开发/测试不需要托管云或生产级 HA 资源：完整本地 Compose 主链、E2E、恢复演练与本地 K3s staging 的项目实测推荐基线为 8 vCPU / 30 GiB RAM（磁盘建议 100 GiB SSD）；轻量编码/单服务建议至少 4 vCPU / 8 GiB（未作为验收基线）。详见 [docs/deployment-topologies.md](docs/deployment-topologies.md) §3。

## 3. 目录地图

| 路径 | 作用 |
|---|---|
| `frontend/` | React 门户与 BFF 调用方 |
| `control-plane/` | Java 控制面（含 BFF 模块） |
| `data-plane/` | Go 区域数据面 |
| `algorithm/` | Python 算法服务 |
| `contracts/` | OpenAPI / Proto / 事件 Schema |
| `deploy/` | Helm、Argo CD、本地 Compose |
| `infra/` | Terraform（D1 已由 ADR-0008 扩展为支持 A/B/C 三种部署形态；按选定形态补充基础设施模块，云厂商/机房与具体实现待确定） |
| `tests/` | E2E、性能、混沌、安全 |
| `docs/` | 流程、设计基线、ADR、Runbook、决策与里程碑 |
| `assets/` | 脱敏截图与文档核验证据 |
| `规范/` | 11 份工程规范与索引 |

## 4. 配置项

| 键 | 含义 | 默认值 |
|---|---|---|
| `TCGP_ENV` | 环境标识 | `dev` |
| `TCGP_CONTROL_PLANE_URL` | 控制面地址 | `http://localhost:8080` |
| `TCGP_DATA_PLANE_URL` | 数据面地址 | `http://localhost:8081` |
| `TCGP_TENANT_ID` | 默认租户（仅开发） | `t-dev` |
| `TCGP_REGION_ID` | 默认区域（仅开发） | `local` |
| `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED` | 是否信任 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`/`X-User-Id` 测试身份请求头；生产默认 `false`，仅本地 demo 与测试开启 | `false` |
| `POSTGRES_DSN` | 数据库连接串 | 见 `.env.example` |
| `KAFKA_BROKERS` | Kafka 地址 | `localhost:9092` |
| `REDIS_URL` | Redis 地址 | `redis://localhost:6379/0` |

禁止在仓库中写入真实凭证、生产地址与 L3 数据。

## 5. 文档入口

- 路线图：[docs/roadmap.md](docs/roadmap.md)
- 部署形态与环境资源基线：[docs/deployment-topologies.md](docs/deployment-topologies.md)
- 流程：[docs/playbook.md](docs/playbook.md)
- 系统运维管理手册：[docs/runbook.md](docs/runbook.md)
- 系统用户使用手册：[docs/user-manual.md](docs/user-manual.md)
- 开发态功能与验证记录：[docs/dev-verification-records.md](docs/dev-verification-records.md)
- M6 项目内交付基线与复验记录：[docs/m6-project-baseline.md](docs/m6-project-baseline.md)
- M6 项目交付验收报告：[docs/m6-acceptance.md](docs/m6-acceptance.md)
- 规范索引：[规范/规范索引.md](规范/规范索引.md)
- 决策清单：[docs/decision-list.md](docs/decision-list.md)
- 里程碑 Issue：[M1](docs/milestone-1-issues.md)、[M2](docs/milestone-2-issues.md)、[M3](docs/milestone-3-issues.md)、[M4](docs/milestone-4-issues.md)、[M5](docs/milestone-5-issues.md)、[M6](docs/milestone-6-issues.md)
- M5 符合性验收报告：[docs/m5-acceptance.md](docs/m5-acceptance.md)、追溯矩阵：[docs/m5-traceability.md](docs/m5-traceability.md)；M4 开发态验收报告：[docs/m4-acceptance.md](docs/m4-acceptance.md)；M3 开发态验收报告：[docs/m3-acceptance.md](docs/m3-acceptance.md)；M2 验收报告：[docs/m2-acceptance.md](docs/m2-acceptance.md)
- 本地单节点 K3s staging 验证：[docs/staging-k3s.md](docs/staging-k3s.md)
- 设计基线：[docs/design/system-design.md](docs/design/system-design.md)
- 验收截图索引：[assets/screenshots/README.md](assets/screenshots/README.md)

## 6. 许可证与联系

内部项目，`UNLICENSED`。未经授权禁止使用、复制或分发。问题通过 GitHub Issue 提交。
