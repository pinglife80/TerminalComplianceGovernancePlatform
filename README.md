# 终端合规治理平台（TCGP）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-README-001 |
| 版本 | V1.7 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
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
| V1.6 | 2026-12-29 | 文档全量复审同步：当前基线更新为 v0.13.1（`main@65543db`）、迁移 27/38；补充 v0.11.2–v0.13.1 发布与 #403/#404 内部 mTLS/API Key；更新 M5 结论 75/6 与原开放 Issue 关闭状态；补充 D 形态 mTLS/API Key 与 E/A/B/C 边界、死信/样本抽取/规则审批记录与双语词条数 | 开发者 | 状态同步 |
| V1.7 | 2026-12-29 | Helm 形态 E/A/B/C 落地内部 mTLS/API Key 装配（#410）：更新部署形态说明 | 开发者 | 状态同步 |

中心治理、区域自治、闭环处置的终端合规治理基础设施。M1 已冻结（`main@1787fb2`）、M2 已验收（`main@a94ea85`）、M3/M4 开发态收口（`main@2f324b0`/`main@98acf2f`）、M5 开发/测试环境系统设计符合性验收收口（`main@8596d5d`，系统设计 V1.4 §3.2/§3.3 共 81 条 FR/NFR 逐条追溯；2026-12-26 规划需求复审整改后为 **75 条符合 / 6 条部分符合**：5 条 M6 外部依赖 FR-ENF-02、NFR-PERF-01/02/03/05 + FR-ING-06 TCP 有界磁盘缓冲受控边界；#306/#317/#318 已关闭，原 #269/#270/#271/#307/#319 已于 2026-12-29 按项目边界关闭并记录移交出处，见 [docs/m3-target-env-execution-pack.md](docs/m3-target-env-execution-pack.md) §1.5）、**M6 已于 2026-12-28 项目交付验收通过**（done，代码基线 `main@991428a`、制品基线 v0.11.1，报告 [docs/m6-acceptance.md](docs/m6-acceptance.md)；目标形态按 ADR-0008/0010 固定：单区域小规模试点默认 D/E，大规模/高可用选 A/B/C；客户侧现场部署/联调/风险接受/Go-NoGo 属交付移交内容，不属项目任务、不阻塞项目交付）。此后按持续轨道发布 v0.11.2、v0.12.0（死信队列/规则样本抽取 BFF 与门户、规则发布提交人与审批人分离）、v0.13.0（规则发布独立审批记录与门户审批意见/审批记录、控制面幂等跨副本并发互斥 V27）、**v0.13.1（#403/#404 控制面内部 mTLS 与数据面 API Key 认证修复）**；当前应用代码基线 `main@65543db`（Release v0.13.1），当前开放 Issue 0。设计基线为《终端合规治理平台系统设计方案》V1.4；历史验收与 demo 输出不作为当前完成证明。

## 1. 状态与要求

- 项目等级：L3
- 当前实现审查基线：`main` / `origin/main` @ `b9132dc`（2026-12-29 v0.13.1 发布证据与 digest 归档后文档基线；应用代码基线 `main@65543db`，Release v0.13.1；历史验收基线：M6 `main@991428a`、M5 `main@8596d5d`、M4 `main@98acf2f`、M3 `main@2f324b0`、M2 `main@a94ea85`、M1 `main@1787fb2`）
- 当前代码验证基线：`main@65543db`（Release v0.13.1；2026-12-29 发布流水线 run 52441530235 全绿、prod 审批 `pinglife80`、`verify-release.sh v0.13.1` PASS，含 #403/#404 控制面内部 mTLS 与数据面 API Key 认证修复；迁移控制面 27 / 数据面 38；契约 26 OpenAPI/3 Proto/2 Event；`make verify-strict`、`python3 scripts/check_docs.py`、`bash scripts/release/test-migrations.sh`（27/38）通过；历史发布 v0.9.0–v0.13.0 证据见 [docs/dev-verification-records.md](docs/dev-verification-records.md) §4.66–§4.73）
- 当前有效证据：M5 开发/测试环境符合性验收报告（81 条 FR/NFR 逐条追溯；2026-12-26 复审整改后 75 条符合 / 6 条部分符合：5 条 M6 外部依赖 FR-ENF-02、NFR-PERF-01/02/03/05 + FR-ING-06 TCP 有界磁盘缓冲受控边界；#306/#317/#318 已关闭，原 #269/#270/#271/#307/#319 已于 2026-12-29 按项目边界关闭并记录移交出处）见 [docs/m5-acceptance.md](docs/m5-acceptance.md) 与 [docs/m5-traceability.md](docs/m5-traceability.md)；v0.12.0/v0.13.0/v0.13.1 发布与校验记录见 dev-verification-records.md §4.71–§4.73，文档全量复审见 §4.74；#318 本地 K3s staging 重部署与四类 smoke 复验证据见 [docs/staging-k3s.md](docs/staging-k3s.md) §12，v0.9.0 开发态收尾复验见同文 §13 与 dev-verification-records.md §4.66；M4 开发态验收报告见 [docs/m4-acceptance.md](docs/m4-acceptance.md)，容量模型见 [docs/capacity-model-m4.md](docs/capacity-model-m4.md)、开发态合成负载与瓶颈验证见 [docs/perf-m4-baseline.md](docs/perf-m4-baseline.md)、成本模型见 [docs/cost-model.md](docs/cost-model.md)、灾备演练见 [docs/disaster-recovery.md](docs/disaster-recovery.md)、SSE 决策见 [docs/adr/0012-portal-realtime-sse.md](docs/adr/0012-portal-realtime-sse.md)；M3 开发态验收报告见 [docs/m3-acceptance.md](docs/m3-acceptance.md)，M3-09 合成负载与混沌基线见 [docs/perf-m3-baseline.md](docs/perf-m3-baseline.md)，M6 生产级验收目标环境执行包见 [docs/m3-target-env-execution-pack.md](docs/m3-target-env-execution-pack.md)；M2 收口验收报告见 [docs/m2-acceptance.md](docs/m2-acceptance.md)，支持矩阵见 [docs/m2-pilot-support-matrix.md](docs/m2-pilot-support-matrix.md)；M1 最终验收见 [docs/final-acceptance.md](docs/final-acceptance.md)，2,000 终端性能基线见 [docs/perf-baseline.md](docs/perf-baseline.md)，本地单节点 K3s staging 部署与四类 smoke 见 [docs/staging-k3s.md](docs/staging-k3s.md)；历史 demo 输出不作为验收证据
- 交付路线图：[docs/roadmap.md](docs/roadmap.md)；M1 已完成并冻结，M2 已完成验收并归档 done，M3/M4 已于 2026-12-25 完成开发态收口（dev-done，`main@2f324b0`/`main@98acf2f`），M5 已于 2026-12-25 完成开发/测试环境系统设计符合性验收收口（dev-done，`main@8596d5d`，[docs/milestone-5-issues.md](docs/milestone-5-issues.md) V1.6，Issue #309～#316 关闭，#306/#317/#318 已关闭），M6 已于 2026-12-28 项目交付验收通过（done，代码基线 `main@991428a`、制品基线 v0.11.1，报告见 [docs/m6-acceptance.md](docs/m6-acceptance.md)）；M6-01 #360 与 M6-02～M6-10 跟踪 Issue #362～#370 随项目交付验收关闭，原开放 Issue #269/#270/#271/#307/#319 于 2026-12-29 按项目边界统一关闭并记录移交出处（[docs/m3-target-env-execution-pack.md](docs/m3-target-env-execution-pack.md) §1.5）；客户侧现场部署/联调/风险接受/Go-NoGo 属交付移交内容，不属项目任务、不阻塞项目交付；当前处于持续轨道，发布基线 v0.13.1（`main@65543db`）
- 部署形态：支持 A/B/C 三种 K8s/K3s 真实部署形态（A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s，推荐 C 用于高可用/中大规模）；最小规模生产形态为 Compose 单机 D（[ADR-0009](docs/adr/0009-compose-single-host.md)）与 K3s 单节点 E（[ADR-0010](docs/adr/0010-minimal-production-modes.md)，最小 values 与预检/安装/备份恢复脚本已实现），二者为单区域试点默认最小规模生产形态；开发/测试默认本地自建，资源与性能推荐见 [docs/deployment-topologies.md](docs/deployment-topologies.md) 与 [ADR-0008](docs/adr/0008-deployment-topologies.md)；D 生产配置、TLS/Secret、内部 mTLS（8443，不映射宿主机）与数据面 `X-Api-Key`/mTLS 客户端认证（#403/#404）及备份恢复脚本已实现（`deploy/compose/docker-compose.prod.yml`、`deploy/compose/prod/`），E/A/B/C 已由 Helm Chart `internalMtls` 配置与专用 Secret（控制面 `tcgp-control-plane-internal-mtls`、数据面 `tcgp-data-plane-internal-mtls`）装配内部 mTLS/API Key，A/B/C 跨集群需显式配置可达的中心内部 mTLS 入口 `internalMtls.controlPlaneURL`（见 [docs/runbook.md](docs/runbook.md) §3.2/§3.9 与 [values/README.md](deploy/helm/tcgp/values/README.md)）；目标主机部署、逐环境风险接受与外部 KMS/Vault 现场适配属交付移交内容
- 前端：React 19 + TypeScript + Ant Design 6，pnpm；M3-11 已补齐门户运营页面（`/actions` 审批交互、`/alerts` 告警中心、OIDC 登录/会话/刷新/登出）：OIDC 模式按服务端会话派生租户/区域/角色并携带 CSRF，生产构建默认不启用本地测试身份选择器；本地 Compose 默认通过内置 Keycloak 测试 IdP 走真实 OIDC 登录，本地 DEV（`pnpm dev`）保留测试身份回退，仅自动化测试覆盖层/显式 `VITE_AUTH_MODE=dev-headers` 测试构建保留测试身份选择器。M3-12 开发态补齐规则灰度/定时/PAUSED（`/rules`）、名单管理（`/lists`，仅脱敏占位/HMAC、导入回执/解封/DEK 轮换/到期回收）、区域态势与联邦聚合（`/federation`，仅聚合无明细）与区域自治对账（`/autonomy`，差异/冲突人工确认、差异 CSV 导出）；报表与订阅页 `/reports` 已接入 M3-08（聚合指标/规则分页/区域对比/导出水印签名/订阅定时投递与重试运行记录）；检测结果页 `/compliance-results` 已支持标记误报（分类/原因/可选名单误命中解封）并展示复核记录、规则样例库反馈与改进项闭环（UC-05）；审计查询页 `/audit` 已补齐审计归档清单/校验、区域根哈希锚点连续性、删除证明、立即归档（仅 ADMIN）、到期删除审批与带审批编号/用途/水印/签名的审计导出面板；用户与权限管理只读页 `/access` 按 IdP 组映射模式展示角色-权限矩阵与 OIDC 组映射（不提供用户 CRUD/口令存储，正式豁免已记录于 ADR-0011；目标环境 OIDC 联调纳入 M6 生产级验收）。M4-05 已落地门户品牌/主题/文案配置（`/settings` 门户外观面板，按租户/区域持久化并写审计）、中英文与 UTC/本地时区切换（门户外壳/导航/页面标题/登录页/门户面板/实时状态及可配置文案）以及 SSE 实时事件流（`GET /api/v1/bff/events`，按当前租户/区域推送告警/处置/节点摘要，断线 1s–30s 退避与轮询降级；SSE 与设计 WebSocket 表述差异见 [ADR-0012](docs/adr/0012-portal-realtime-sse.md)；#306 已补齐业务明细中英双语词典（当前 `messages-en-part*.ts` 约 2115 条，含源码 key 扫描）并通过 SSE 等价性复核关闭，见 dev-verification-records.md §4.63）。#317 已补齐门户态势总览 `/overview`（合规率/在线终端/未闭环告警/处置成功率四项 KPI、区域地理分布、设备类型分布、合规趋势与实时告警流）与模型治理 `/models`（模型版本/路由/灰度/漂移与 ADMIN 发布/回滚/漂移操作，只读角色禁用写操作），复用 `/reports`、`/devices`、`/alerts` SSE 与 `/api/v1/models`（dev-verification-records.md §4.62）。v0.12.0 补齐数据源死信队列面板（筛选分页、确认重放、只读禁用）与规则样本抽取卡片（`/rules`，仅脱敏摘要与设备 HMAC）；v0.13.0 补齐规则发布【提交人】展示、发布人≠审批人校验、审批弹窗可选审批意见与【审批记录】查看（dev-verification-records.md §4.68–§4.69、[docs/user-manual.md](docs/user-manual.md) V2.4）。验证范围限本地/测试，边界见 [docs/m2-pilot-support-matrix.md](docs/m2-pilot-support-matrix.md) §3.6 与 [dev-verification-records.md](docs/dev-verification-records.md) §4.6
- 控制面：Java 17 + Spring Boot 4.2.1（ADR-0018），Maven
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
