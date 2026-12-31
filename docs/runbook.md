# 系统运维管理手册（Runbook）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-RB-001 |
| 版本 | V4.6 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-31） |
| 发布日期 | 2026-12-31 |
| 关联文档 | docs/user-manual.md；docs/deployment-topologies.md；docs/disaster-recovery.md；docs/metrics.md；docs/recovery-drill.md；docs/design/system-design.md；docs/dev-verification-records.md；docs/runbook-local-compose-split-simulation.md；规范/项目部署运维最佳实践规范.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-27 | 修正形态 D secret 文件权限说明（目录 0700、文件 0644 以适配非 root 容器）；补充控制面健康检查与前端依赖顺序说明 | 开发者 | 部署运维 |
| V1.2 | 2026-12-27 | 补充形态 D 数据面功能开关（LISTS/AUTONOMY/DATASOURCE/AUDIT_ARCHIVE）与依赖、前端安全头/source map/包体预算/夜间浏览器与视觉回归门禁 | 开发者 | 部署运维 |
| V1.3 | 2026-12-27 | 修正漏洞 SLA 工作流读取 Dependabot 告警所需 `vulnerability-alerts: read` 权限说明 | 开发者 | 部署运维 |
| V2.0 | 2026-12-27 | 正式化升级为《系统运维管理手册》：补充目的/范围/引用/术语、运维管理流程、集中巡检与证书密钥轮换清单、告警 Runbook 索引与检查清单、评审与演练记录 | 开发者 | 运维手册 |
| V3.0 | 2026-12-28 | 面向运维可用性重构：开发态功能与验证记录迁至 `docs/dev-verification-records.md`；新增目录、快速响应卡、健康检查命令、日常巡检执行表、告警 Runbook 详细处置（RB-OPS-01～RB-OPS-12）、常见故障处置、应急与演练章节、命令/脚本速查与记录模板；统一 P1 响应（5 分钟）与复盘时限口径，保留历史章节编号兼容 | 开发者 | 运维手册 |
| V3.1 | 2026-12-28 | 补充门户死信队列面板（筛选分页/确认重放）与规则样本抽取卡片操作说明 | 开发者 | 运维手册 |
| V3.2 | 2026-12-28 | 同步控制面迁移数 25/38 与规则发布审批分离校验（`submittedBy`/422 `SELF_APPROVAL_FORBIDDEN`）说明 | 开发者 | 运维手册 |
| V3.3 | 2026-12-28 | 同步控制面迁移数 26/38 与规则发布独立审批记录（`rule_release_approval`、`GET /api/v1/rules:releases/{releaseId}/approvals`、可选 comment） | 开发者 | 运维手册 |
| V3.4 | 2026-12-28 | 同步控制面迁移数 27/38 与幂等跨副本并发互斥（V27 `api_idempotency_claim`、5s 轮询重放/409/504 口径） | 开发者 | 运维手册 |
| V3.5 | 2026-12-29 | 形态 D 生产 Compose 补充控制面内部 mTLS（8443）与数据面 `X-Api-Key` + mTLS 内部调用配置、Secret 清单与自治对账 401/OFFLINE 排查说明（FR-GOV-03/NFR-SEC-01） | 开发者 | 部署运维 |
| V3.6 | 2026-12-29 | 文档全量复审同步：适用基线 playbook V2.3；补充 E/A/B/C 内部 mTLS/API Key Secret 装配边界（需经 existingSecret/extraVolumes 注入，未装配时内部调用 401）；更新 §7.1 API Key 运维口径 | 开发者 | 部署运维 |
| V3.7 | 2026-12-29 | Helm 形态 E/A/B/C 落地内部 mTLS/API Key 装配（#410）：更新 §3.2/§3.9 的 internalMtls values、专用 Secret 键名、E 单集群与 A/B/C 跨集群入口要求、预检检查项与 §7.1 轮换口径 | 开发者 | 部署运维 |
| V4.0 | 2026-12-29 | 面向系统维护者深度重组：新增系统能力全景、5 种部署形态选型/前置条件/部署指南、配置模型与 Secret/模板示例、按功能域的功能配置手册；开发态验证内容压缩至本地开发小节并链接既有记录；重排日常运维、发布回滚、告警/故障、制度与附录并保留旧→新章节映射（#415） | 开发者 | 运维手册 |
| V4.1 | 2026-12-30 | 五形态部署收敛为 one-stop“部署即验证”：新增参数元数据/profile 配置模型与 `tcgp-deploy.sh`/`verify-deployment.sh` 说明；§4 按 D/E/A/B/C 固定六段式（准备条件与自检、参数说明与配置、一键部署、自动验证、访问、升级回滚与故障边界）；§4.5 验证清单映射自动检查 ID/MANUAL；同步附录 C/D/E/F 与 README | 开发者 | 部署运维 |
| V4.2 | 2026-12-30 | 新增 §4.1.7 D 形态 one-stop 全流程操作卡：`--init-profile` 生成生产 profile、Secret/规则目录准备清单与权限校验、`--dry-run`/`--stage all`/`--verify-only`/`--stage access` 命令与判读、报告证据与失败处理；同步 `secrets.example/README.md` 的 `detection_identity_pepper` 与 OIDC secret 非空要求 | 开发者 | 运维手册 |
| V4.3 | 2026-12-30 | 明确控制面与数据面平面分布与五形态边界（新增 §2.6 支持矩阵、§1.3/§3.5 同节点与跨节点网络对照、§4.1–§4.3 形态边界）；新增 §4.6 控制面与数据面分离（分布式）部署专项（架构边界、准备条件、profile 拆分、中心→区域→多区域流程、跨平面验证、D/E 替代迁移与故障边界）；同步附录 F/G | 开发者 | 部署运维 |
| V4.4 | 2026-12-30 | 按 ADR-0019 落实五形态控制面/数据面分布部署：D/E 保留 `--role all` 同节点最小模式并新增 `--role center/region` 跨主机/跨单节点 K3s 拆分；补齐数据面 Kafka TLS/SASL（SASL_SSL/SCRAM）与独立 PG/Kafka/Secret/证书/网络校验；更新 §2.6/§3.2–3.7/§4.1/§4.2/§4.3/§4.6/附录 F/G 与参数表（KAFKA_SECURITY_PROTOCOL/KAFKA_SASL_USERNAME 等） | 开发者 | 部署运维 |
| V4.5 | 2026-12-31 | 新增本地 Compose 控制面/数据面拆分模拟与验证补充文档入口（TCGP-RB-002），覆盖证书/跨平面 mTLS、Kafka SASL_SSL/SCRAM 真实握手与内部 API Key 业务链路本地验证 | 开发者 | 运维手册 |
| V4.6 | 2026-12-31 | 重构五形态集中/分布式部署指南：新增 §4.0 模式总览与 §4.1 通用流程；按 §4.2 集中部署（D/E）、§4.3 分布式部署（D/E/A/B/C）重排并删除重复操作卡与 §4.6；统一格式/命令/术语并同步目录、附录 F/G 与关联文档 | 开发者 | 部署运维 |

## 快速响应卡（事故首查）

| 场景 | 首查动作 | 处置入口 |
|---|---|---|
| 门户/API 不可用 | 查控制面 `/api/v1/health`、`/actuator/health`、网关/Ingress、数据库连接与最近发布 | [RB-OPS-01](#rb-ops-01-控制面不可用controlplanedown)、[§8.2](#82-告警-runbook-详细操作rb-ops-01rb-ops-12) |
| 区域数据不更新/离线 | 查数据面 `/api/v1/health`、`/api/v1/metrics`、网络链路、自治状态 `/autonomy` | [RB-OPS-02](#rb-ops-02-数据面不可用dataplanedown)、[RB-OPS-06](#rb-ops-06-区域断网对账滞后regionsynclagofflinereconcile) |
| 处置成功率下降/疑似批量误阻断 | 查 `/actions`、处置统计与回读结果；立即评估是否急停/只读 | [§7.5 应急操作](#75-应急操作)、[RB-OPS-05](#rb-ops-05-处置成功率下降enforcementsuccessratewarningcritical)、[RB-OPS-12](#rb-ops-12-急停只读模型漂移安全事件break-glass) |
| 检测延迟/积压/死信 | 查 `/api/v1/metrics`、`/api/v1/ingest/stats`、Outbox/死信与 Kafka 消费 | [RB-OPS-04](#rb-ops-04-检测时延超标detectionlatencyp95warningcritical)、[RB-OPS-08](#rb-ops-08-kafkaoutbox-积压与死信backlogdlq) |
| 审计链/归档异常 | `GET /api/v1/audit:verify`、`/audit` 验链/归档校验；冻结相关写入保留现场 | [RB-OPS-10](#rb-ops-10-审计链根哈希worm-异常) |
| 证书/磁盘/备份异常 | 巡检报告 `certificate/disk/backup` 项、`df -h`、备份目录校验 | [RB-OPS-09](#rb-ops-09-证书到期备份失败与磁盘容量) |
| 发布冻结 | `GET /api/v1/release-freeze`、SLO 评估；暂停非紧急发布 | [RB-OPS-07](#82-告警-runbook-详细操作rb-ops-01rb-ops-12) |
| 通知/规则/策略/配置同步失败 | 查 `/alerts` 时间线、`/rules`、`/policies`、`/configs` 对账与校验错误 | [RB-OPS-11](#rb-ops-11-通知失败与规则策略配置同步失败) |

### 常用首查命令速查

```bash
# 形态 D（Compose 单机受限部署）
export COMPOSE_ENV=deploy/compose/prod/compose.env
export COMPOSE_FILE=deploy/compose/docker-compose.prod.yml
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" ps
curl -fsS http://127.0.0.1/healthz
curl --cacert /etc/tcgp/secrets/tls_cert -fsS https://<domain>/api/v1/health

# K8s / 形态 E
kubectl -n tcgp get pods,svc
kubectl -n tcgp logs deploy/tcgp-control-plane --tail=200
kubectl -n tcgp logs deploy/tcgp-data-plane --tail=200
curl -fsS "$CONTROL_URL/api/v1/health"
curl -fsS "$DATA_URL/api/v1/health"

# 关键只读校验（需租户/区域上下文；生产走 OIDC/网关，不在命令行写明文密钥）
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' "$CONTROL_URL/api/v1/audit:verify" | jq .
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' "$CONTROL_URL/api/v1/rules:diff" | jq .
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' "$CONTROL_URL/api/v1/release-freeze" | jq .

# 一键部署即验证（PASS/FAIL/SKIP/MANUAL + verify-report.json + access.txt；只读验证不修改部署）
bash scripts/release/verify-deployment.sh --topology <A|B|C|D|E> [--role <center|region|all>] --profile /etc/tcgp/profile.env
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> --profile /etc/tcgp/profile.env --stage access
```

## 目录

- [目的与范围](#目的与范围)
- [规范性引用](#规范性引用)
- [术语与缩略语](#术语与缩略语)
- [读者与手册导航](#读者与手册导航)
- [1. 系统概览：这个系统能做什么](#1-系统概览这个系统能做什么)
  - [1.1 系统定位与核心价值](#11-系统定位与核心价值)
  - [1.2 能力全景](#12-能力全景)
  - [1.3 架构与数据流](#13-架构与数据流)
  - [1.4 组件、端口与依赖矩阵](#14-组件端口与依赖矩阵)
  - [1.5 安全与合规基线](#15-安全与合规基线)
  - [1.6 权限与调用约定](#16-权限与调用约定)
- [2. 部署形态选型与运行条件](#2-部署形态选型与运行条件)
  - [2.1 五种部署形态总览](#21-五种部署形态总览)
  - [2.2 选型决策树与场景映射](#22-选型决策树与场景映射)
  - [2.3 资源与容量基线](#23-资源与容量基线)
  - [2.4 通用前置条件](#24-通用前置条件)
  - [2.5 环境分层与验收边界](#25-环境分层与验收边界)
  - [2.6 控制面与数据面平面分布模型（同节点 vs 分布式）](#26-控制面与数据面平面分布模型同节点-vs-分布式)
- [3. 配置模型、模板与 Secret](#3-配置模型模板与-secret)
  - [3.1 配置分层与优先级](#31-配置分层与优先级)
  - [3.2 配置文件与模板索引](#32-配置文件与模板索引)
  - [3.3 Secret 与证书清单](#33-secret-与证书清单)
  - [3.4 通用必填配置与最小示例](#34-通用必填配置与最小示例)
  - [3.5 网络端口与防火墙矩阵](#35-网络端口与防火墙矩阵)
  - [3.6 配置变更与生效方式](#36-配置变更与生效方式)
  - [3.7 一键部署配置模型（profile + Secret 引用 → 渲染）](#37-一键部署配置模型profile--secret-引用--渲染)
- [4. 五形态部署指南（集中与分布式）](#4-五形态部署指南集中与分布式)
  - [4.0 部署模式总览](#40-部署模式总览)
  - [4.1 通用部署流程与命令模型](#41-通用部署流程与命令模型)
  - [4.2 集中部署（同节点 all）](#42-集中部署同节点-all)
    - [4.2.1 形态 D：Compose 单机集中部署](#421-形态-dcompose-单机集中部署)
    - [4.2.2 形态 E：单节点 K3s 集中部署](#422-形态-e单节点-k3s-集中部署)
  - [4.3 分布式部署（五形态 center/region）](#43-分布式部署五形态-centerregion)
    - [4.3.1 分布式通用流程](#431-分布式通用流程)
    - [4.3.2 形态 D：Compose 跨主机分布式部署](#432-形态-dcompose-跨主机分布式部署)
    - [4.3.3 形态 E：双单节点 K3s 分布式部署](#433-形态-e双单节点-k3s-分布式部署)
    - [4.3.4 形态 A：全托管 K8s 分布式部署](#434-形态-a全托管-k8s-分布式部署)
    - [4.3.5 形态 B：全自建/私有云 K8s 分布式部署](#435-形态-b全自建私有云-k8s-分布式部署)
    - [4.3.6 形态 C：中心托管 + 区域 K3s 分布式部署（推荐）](#436-形态-c中心托管--区域-k3s-分布式部署推荐)
    - [4.3.7 多区域扩展、升级回滚、轮换、退出与迁移](#437-多区域扩展升级回滚轮换退出与迁移)
  - [4.4 本地开发与测试环境](#44-本地开发与测试环境)
  - [4.5 部署后统一验证清单](#45-部署后统一验证清单)
- [5. 功能配置手册](#5-功能配置手册)
  - [5.1 认证与会话](#51-认证与会话)
  - [5.2 机器身份与内部 mTLS/API Key](#52-机器身份与内部-mtlsapi-key)
  - [5.3 租户、区域与数据范围](#53-租户区域与数据范围)
  - [5.4 接入与数据源](#54-接入与数据源)
  - [5.5 标准化、身份与 L3 脱敏](#55-标准化身份与-l3-脱敏)
  - [5.6 检测与规则治理](#56-检测与规则治理)
  - [5.7 策略与名单](#57-策略与名单)
  - [5.8 处置执行与审批](#58-处置执行与审批)
  - [5.9 告警、通知与维护窗口](#59-告警通知与维护窗口)
  - [5.10 审计、归档与报表](#510-审计归档与报表)
  - [5.11 模型治理与行为基线](#511-模型治理与行为基线)
  - [5.12 区域自治与对账](#512-区域自治与对账)
  - [5.13 门户与 BFF](#513-门户与-bff)
  - [5.14 可观测性与巡检](#514-可观测性与巡检)
  - [5.15 备份、归档与灾备](#515-备份归档与灾备)
  - [5.16 功能开关与依赖速查矩阵](#516-功能开关与依赖速查矩阵)
- [6. 日常运维与健康检查](#6-日常运维与健康检查)
  - [6.1 健康检查端点与分形态命令](#61-健康检查端点与分形态命令)
  - [6.2 指标、日志、追踪与告警](#62-指标日志追踪与告警)
  - [6.3 自动巡检与报告](#63-自动巡检与报告)
  - [6.4 健康检查失败速查](#64-健康检查失败速查)
  - [6.5 证书、密钥、账号权限与轮换](#65-证书密钥账号权限与轮换)
  - [6.6 备份、恢复、重建与故障切换](#66-备份恢复重建与故障切换)
  - [6.7 日常巡检与预防性维护](#67-日常巡检与预防性维护)
- [7. 发布、变更与回滚](#7-发布变更与回滚)
  - [7.1 发布流水线与产物](#71-发布流水线与产物)
  - [7.2 发布前检查与 Go/No-Go](#72-发布前检查与-gono-go)
  - [7.3 变更实施](#73-变更实施)
  - [7.4 回滚矩阵与操作](#74-回滚矩阵与操作)
  - [7.5 应急操作](#75-应急操作)
- [8. 告警与故障处置](#8-告警与故障处置)
  - [8.1 告警分级、响应时限、升级与交接](#81-告警分级响应时限升级与交接)
  - [8.2 告警 Runbook 详细操作（RB-OPS-01～RB-OPS-12）](#82-告警-runbook-详细操作rb-ops-01rb-ops-12)
  - [8.3 常见故障处置](#83-常见故障处置)
  - [8.4 事件与问题管理](#84-事件与问题管理)
- [9. 运维管理流程与制度](#9-运维管理流程与制度)
  - [9.1 角色职责与交接](#91-角色职责与交接)
  - [9.2 变更、发布与 Go/No-Go 管理](#92-变更发布与-gono-go-管理)
  - [9.3 备份、恢复与灾备演练制度](#93-备份恢复与灾备演练制度)
  - [9.4 证书、密钥与账号权限轮换制度](#94-证书密钥与账号权限轮换制度)
  - [9.5 日常巡检制度](#95-日常巡检制度)
  - [9.6 事件与问题管理](#96-事件与问题管理)
  - [9.7 培训、演练与度量](#97-培训演练与度量)
  - [9.8 Runbook 索引与模板说明](#98-runbook-索引与模板说明)
- [附录 A 告警 Runbook 索引](#附录-a-告警-runbook-索引)
- [附录 B 运维检查清单与记录模板](#附录-b-运维检查清单与记录模板)
- [附录 C 命令与脚本速查](#附录-c-命令行与脚本速查)
- [附录 D 环境变量与配置参考](#附录-d-环境变量与配置参考)
- [附录 E 配置文件模板示例](#附录-e-配置文件模板示例)
- [附录 F 历史章节编号迁移对照](#附录-f-历史章节编号迁移对照)
- [附录 G 文档评审、培训与演练记录](#附录-g-文档评审培训与演练记录)

## 目的与范围

- **目的**：为系统维护者、运维值班、发布负责人、安全合规与交付人员提供统一、可执行、可审计的运维手册：覆盖系统能力、5 种部署形态选型与部署、配置模型与模板、功能配置、健康检查、日常巡检、发布与回滚、备份恢复与灾备、密钥/证书轮换、告警 Runbook、应急操作与运维制度。
- **读者**：运维/值班/SRE、发布负责人、系统维护者、安全与审计人员、开发交付负责人；最终用户与业务支持人员使用 [docs/user-manual.md](user-manual.md)。
- **范围**：覆盖系统设计 V1.4 定义的本地开发环境与 A/B/C/D/E 五种部署形态；开发/测试/本地验证与目标生产环境约定明确区分，目标环境现场验收与逐环境风险接受按 M6 与 [docs/milestone-6-issues.md](milestone-6-issues.md) 执行。
- **不适用范围**：不包含业务功能使用指南、规则 DSL 编写教学、代码开发流程（见 [docs/playbook.md](playbook.md)）与设计决策记录（见 `docs/adr/`）；不替代目标生产环境的风险接受与外部现场验收。

## 规范性引用

- [系统设计方案](design/system-design.md)（SDS-TCGP-V1.4）§2–§5、§8–§9、§11–§13
- [项目部署运维最佳实践规范](../规范/项目部署运维最佳实践规范.md)（STD-OPS-001）
- [项目文档编写管理最佳实践规范](../规范/项目文档编写管理最佳实践规范.md)（STD-DOC-001）
- [playbook.md](playbook.md)（TCGP-PLAY-001）§7 文档规则、§11 环境与配置、§14 发布、§15 自检
- [deployment-topologies.md](deployment-topologies.md)、[disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)、[metrics.md](metrics.md)、[staging-k3s.md](staging-k3s.md)
- [dev-verification-records.md](dev-verification-records.md)（开发态功能与验证记录）
- [ADR-0004](adr/0004-kms-vault.md)、[ADR-0007](adr/0007-middleware-selection.md)、[ADR-0008](adr/0008-deployment-topologies.md)、[ADR-0009](adr/0009-compose-single-host.md)、[ADR-0010](adr/0010-minimal-production-modes.md)、[ADR-0016](adr/0016-design-realization-deviations.md)、[ADR-0018](adr/0018-backend-stack-spring-boot-4.md)

## 术语与缩略语

| 术语 | 定义 |
|---|---|
| 中心 / 控制面 | 负责全局治理、门户 BFF、鉴权、审计与配置下发的中央服务（Control Plane） |
| 区域 / 数据面 | 部署在区域侧、负责采集、检测、处置与本地自治的数据服务（Data Plane） |
| 形态 D / E | 形态 D 为 Compose 单机受限生产部署（ADR-0009）；形态 E 为 K3s 单节点最小生产部署（ADR-0010） |
| 形态 A / B / C | K8s 部署形态：A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s（ADR-0008，默认推荐 C） |
| L3 脱敏 | 终端敏感字段默认脱敏展示，原始值需受控授权并写审计 |
| 区域自治 / 对账 | 中心不可达时区域按最后已知状态继续运行，恢复后对版本/策略/名单进行差异对账与冲突确认 |
| 急停 / 只读 / 单区域摘流 | 应急控制：急停停止自动处置；只读冻结写接口；摘流丢弃指定区域新采集事件（§7.5） |
| Break-glass | 应急账号激活流程，限时、限权、留痕，事后 24 小时内复核（§5.1.3） |
| RPO / RTO | 恢复点目标 / 恢复时间目标；目标口径见 §6.6 与 `docs/deployment-topologies.md` |
| SLO / 错误预算 | 服务级别目标与可消耗错误预算；预算耗尽可触发发布冻结（§8.1、RB-OPS-07） |
| Go/No-Go | 上线前检查结论；所有 P0 项通过方可 Go（附录 B.1） |
| RB-OPS-xx | 本手册告警 Runbook 编号，索引见附录 A，详细步骤见 §8.2 |

> **边界声明**：本地 Compose/本地单节点 K3s、协议模拟器与测试替身验证不等同于托管云/目标生产环境验收（[staging-k3s.md](staging-k3s.md)、[m5-acceptance.md](m5-acceptance.md)）。企业 IdP、外部 KMS/Vault、WORM、APM/通知通道、72 小时断网、主备切换与目标环境容量验收归 M6；本文凡标注“归 M6”的能力在完成现场验收前不得对外宣称生产 SLA 就绪。

## 读者与手册导航

| 我要做什么 | 先读 | 再读 |
|---|---|---|
| 了解系统能做什么、组件与边界 | §1 | §1.2 能力全景、§1.4 端口依赖 |
| 选择部署形态并确认需要哪些资源/前提 | §2 | [deployment-topologies.md](deployment-topologies.md) |
| 准备配置文件、Secret、证书与模板 | §3、附录 E | 对应形态部署指南 §4.1–§4.3 |
| 部署/升级形态 D、E 或 A/B/C | §4.1、§4.2、§4.3 | §7 发布与回滚、§6.6 备份恢复 |
| 配置某项功能（接入、KMS、规则、名单、告警、审计、模型等） | §5 对应小节 | 附录 D 环境变量参考 |
| 日常巡检、健康检查、证书轮换、备份恢复 | §6 | 附录 B 检查清单、附录 C 命令速查 |
| 处理告警、故障与应急事件 | 快速响应卡、§8 | 附录 A 索引、§7.5 应急操作 |
| 发布、变更、回滚与 Go/No-Go | §7、§9.2 | 附录 B.1、附录 B.6 |
| 管理值班、事件、演练与文档培训 | §8.1、§8.4、§9 | 附录 G 记录 |

---

## 1. 系统概览：这个系统能做什么

### 1.1 系统定位与核心价值

TCGP 是“中心治理、区域自治、闭环处置”的终端合规治理基础设施，面向安全运营、审计、区域运维与合规管理角色，解决终端接入分散、合规判定口径不一、高风险处置缺少审批与回读、区域断网无法自治、跨域数据主权难以保障等问题。

核心价值：

1. **统一接入与标准化**：把交换机、DHCP/DNS/RADIUS、SNMP、Flow、日志与指标等异构数据统一为标准事件与设备身份。
2. **规则驱动的合规检测**：结构化规则 DSL + 策略/名单组合判定，支持版本化、审批、灰度、定时下发与区域对账。
3. **闭环处置与审计**：高风险动作双人复核、生效窗口、命令幂等、回读校验与补偿回滚，全过程写入哈希链审计。
4. **区域自治与数据主权**：L3 明细只落区域数据库，中心不直连区域库；区域断网时本地闭环，恢复后对账与冲突人工确认。
5. **可运营的门户**：18 个业务页面覆盖态势、设备、检测、处置、告警、规则/策略/配置/名单、自治对账、审计、报表、模型、数据源、设置与应急。

### 1.2 能力全景

| 能力域 | 关键功能 | 主要配置入口 |
|---|---|---|
| 接入与数据源 | Syslog UDP/TCP/TLS、HTTP Pull/Push/Webhook、DHCP、DNS、RADIUS、SNMP、NetFlow/IPFIX/sFlow、TACACS+、Prometheus Pull/Remote Write、OTel HTTP/gRPC、Influx、Fluent Forward、Beats；限流/并发/背压、死信队列与重放、采集任务调度 | §5.4、附录 D |
| 标准化与身份 | 字段映射/单位/时区/枚举归一、事件质量分、设备唯一身份、IP/MAC 绑定历史、指纹库、身份合并/拆分、配置快照 | §5.5 |
| L3 脱敏与密钥 | 默认脱敏占位与保留位数、授权查看明文并审计、区域 DEK 信封加密、Vault Transit KMS、租户 HMAC 盐 KDF 与双写轮换、identity pepper | §5.5、§6.5 |
| 检测与规则 | 规则 DSL、版本/校验/影响面/审批/发布/灰度/定时/停用/回滚、区域 ACK/对账、发布冻结、规则样例抽取 | §5.6 |
| 策略与名单 | 策略优先级/动作/审批/绑定/生效窗口；名单精确/模式/正则/CIDR、批量导入与回执、临时放行、应急批量撤销、动态解封、DEK 轮换、到期回收、自动拉黑 | §5.7 |
| 处置执行 | BLOCK/ALLOW/QUARANTINE/RATE_LIMIT/PORT_ISOLATE/VLAN_MOVE；`command_id` 幂等、重试退避、死信、熔断、回读校验、补偿回滚、高风险审批/生效窗口 | §5.8 |
| 告警与通知 | 告警生命周期 NEW→ACK→ESCALATED→RESOLVED→CLOSED、自动升级、通知渠道（Webhook/Email/SMS/IM/Log）、模板、维护窗口、抑制、平台运维与容量告警 | §5.9 |
| 审计、归档与报表 | 操作/数据审计哈希链、冷热分层、WORM 归档、区域根哈希锚点、删除证明、验链、带审批导出、聚合报表与订阅投递 | §5.10 |
| 模型治理 | 行为基线离线训练/在线推理、模型注册/签名/指标、灰度/生产路由、回滚、漂移评估与自动回滚；模型异常默认只告警不阻断 | §5.11 |
| 区域自治与联邦 | 中心不可达时区域本地缓存运行、离线缓冲、恢复对账与冲突确认；联邦查询下推仅返回聚合，不返回明细 | §5.12 |
| 门户与 BFF | OIDC 登录/会话/CSRF、RBAC 四角色、18 个业务页面、SSE 实时刷新、品牌/主题/文案/通知模板/术语表、中英文/时区 | §5.13、[user-manual.md](user-manual.md) |
| 可观测与巡检 | 指标/结构化日志/追踪、Prometheus/Alertmanager/Grafana、SLO 与错误预算、自动巡检报告（证书/磁盘/积压/对账/备份） | §5.14、§6 |

### 1.3 架构与数据流

```mermaid
flowchart LR
  U["最终用户 / 运维 / 审计"] --> FE["门户 frontend（静态资源 + /api BFF 代理）"]
  FE --> CP["中心控制面 control-plane"]
  CP --> CPG[("中心 PostgreSQL 16")]
  CP --> CK[("中心 Kafka 3.7")]
  D["终端 / 交换机 / DHCP / DNS / 认证系统"] -->|"Syslog TLS / Pull / Push / 原生协议"| DP["区域数据面 data-plane"]
  DP --> RPG[("区域 PostgreSQL 16")]
  DP --> RK[("区域 Kafka 3.7")]
  DP --> ALG["算法服务 algorithm（可选）"]
  CP -->|"HTTPS + mTLS + X-Api-Key（8443）"| DP
  DP -->|"脱敏事件 / 审计锚点"| CK
```

- **中心**：门户 BFF、治理 API、RBAC/会话、规则/策略/配置/名单/模型管理、审计查询与归档、报表。
- **区域**：采集与标准化、身份与检测、名单/策略执行、处置与回读、区域审计与告警、自治对账。
- **数据主权**：终端 L3 明细与区域密文只落区域数据库；中心不直连区域数据库；跨域只传配置/规则、脱敏摘要、聚合指标与审计锚点。区域到中心 Kafka 仅传输脱敏事件；中心到区域控制调用必须经内部 mTLS + 机器身份 API Key。
- **平面分布与调用方式对照**：逻辑架构始终是“中心控制面 + 区域数据面”，物理上分两种模式：
  - **同节点共置（D/E `--role all` 兼容模式）**：`control-plane`、`frontend`、`data-plane` 位于同一主机/同节点 K3s/同一命名空间，内部调用走 Compose 内网 `https://control-plane:8443` 或同命名空间 Service `https://tcgp-control-plane:8443`；同机内置 Kafka 明文仅作为隔离例外并需风险接受（见 §2.6）；同时 D/E 支持 `--role center|region` 跨主机/跨节点单区域分离。
  - **跨节点/跨集群分离（A/B/C 分布式生产）**：中心控制面/门户与区域数据面/算法部署在不同 K8s/K3s 集群或节点；中心→区域走 `DATA_PLANE_URL` HTTPS，区域→中心走可达的内部 mTLS 8443（TLS 透传/私网 LB，不得经终止 TLS 普通 Ingress），区域→中心 Kafka 走 9093 TLS/SASL；数据库禁止跨域直连（完整流程见 §4.3.6）。

### 1.4 组件、端口与依赖矩阵

| 组件 | 作用 | 端口/入口 | 健康检查 | 主要依赖 |
|---|---|---|---|---|
| 控制面 `control-plane` | 治理 API、BFF、OIDC/会话、审计、规则/策略/配置下发 | HTTP 8080（集群/内部）；内部 mTLS 8443（生产必启） | `GET /api/v1/health`、`GET /actuator/health`、`GET /actuator/prometheus` | PostgreSQL 16、OIDC IdP、区域数据面 HTTPS 网关、内部 mTLS Secret、可选 Kafka |
| 数据面 `data-plane` | 采集、标准化、检测、处置、自治对账、区域审计、告警与巡检 | HTTP 8081；设备接入端口按协议启用（Syslog TLS 6514 等） | `GET /api/v1/health`、`GET /api/v1/metrics` | PostgreSQL 16、Kafka 3.7、Vault Transit、内部 mTLS/API Key、可选 Redis 7、可选算法服务 8082 |
| 门户 `frontend` | 静态托管与 `/api` 反向代理 | HTTP 8080（由 Ingress/网关暴露 443） | `GET /healthz`、经代理 `/api/v1/health` | 控制面 `CONTROL_PLANE_URL`、TLS/Ingress |
| 算法服务 `algorithm`（可选） | 行为基线离线训练与在线推理 | HTTP 8082 | `GET /api/v1/health` | 模型注册表 PVC、签名 Secret、训练/漂移 ConfigMap |
| 形态 D 网关 `gateway` | TLS 终止、HTTP→HTTPS 跳转、`/api` 转发 | 80/443（唯一 Web 暴露） | `GET http://127.0.0.1/healthz`、HTTPS `/api/v1/health` | 网关证书 Secret、控制面/门户 |
| PostgreSQL 16 | 控制面/区域持久库、迁移、RLS、审计链 | 5432（不映射宿主机/不对外暴露） | `pg_isready` / 托管健康检查 | 备份存储、迁移角色 |
| Kafka 3.7 | 检测结果 Outbox 投递、事件回放、区域到中心脱敏事件 | 9092（内部）/ 9093（跨域 TLS） | broker/消费积压指标 | 分区/副本、SASL/TLS（目标环境） |
| Redis 7（可选） | 名单版本缓存失效、事件去重 | 6379（内部） | 健康检查/降级监控 | 仅缓存/协调，不作为唯一持久化 |

> 生产端口以部署形态与 values 为准：形态 D 仅暴露网关 80/443 与设备 Syslog TLS 6514；形态 E/A/B/C 仅暴露 Ingress、必要的设备接入端口与内部 Service；数据库/Kafka/应用内部端口不得暴露到公网或宿主机。

### 1.5 安全与合规基线

- **身份与访问**：门户使用企业 OIDC Authorization Code + PKCE、HttpOnly 会话 Cookie、双提交 CSRF、`Idempotency-Key`；RBAC 四角色（ADMIN/OPERATOR/AUDITOR/VIEWER）+ 租户/区域数据域；服务端校验并写审计，前端按钮禁用仅为体验优化。
- **机器身份**：生产控制面启用内部 mTLS 8443，数据面内部调用同时携带 mTLS 客户端证书与 `X-Api-Key`（`tcgp_ak_` 前缀，按租户/区域绑定、默认 180 天轮换）；禁止关闭 `AUTH_API_KEY_REQUIRE_MTLS`。
- **数据保护**：生产关闭测试身份头与 demo/fake KMS；L3 字段默认脱敏；区域 DEK 使用 Vault Transit 信封加密，租户 HMAC 盐由 KMS 按 `KDF(租户主密钥, region_id)` 派生且仅驻留进程内存；生产 profile 缺配置或 Vault 不可用时 fail-closed。
- **隔离与审计**：PostgreSQL RLS（`tcgp.tenant_id`/`tcgp.region_id`）隔离；`tcgp_migrate`/`tcgp_app` 非 owner/非 BYPASSRLS；审计哈希链按区域分链，支持验链、WORM 归档、删除证明与带审批导出；跨区域越权返回 403 并写 DENY 审计。
- **供应链与发布**：镜像使用不可变 `sha256:` digest，禁止 `latest`；发布经 `prod` Environment 审批、Trivy 漏洞门禁、SBOM 与 cosign 签名；密钥/证书禁止入库、入日志、入工单或截图。
- **边界**：企业 IdP/KMS/APM、WORM 与目标环境 72 小时断网/主备切换/容量验收归 M6 交付移交；未完成现场验收前不得宣称生产 SLA 就绪。

### 1.6 权限与调用约定

- **门户角色**：ADMIN（中心管理员）、OPERATOR（区域运营）、AUDITOR（审计员）、VIEWER（只读观察员）；权限由服务端会话派生，跨租户/区域访问返回 403 并写 DENY 审计。
- **生产调用**：经 HTTPS 网关 + OIDC 会话 + CSRF + `Idempotency-Key`；控制面仅信任服务端会话身份，不信任伪造的 `X-Tenant-Id`/`X-Roles`/`X-User-Id`。
- **本地/测试调用**：仅当显式 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true`（仅本地 demo/staging 覆盖层）时可用 `X-Tenant-Id`/`X-Region-Id`/`X-Roles` 调试；生产与 staging 联调不得开启。
- **内部调用**：数据面调用控制面内部接口（自治对账、规则同步、急停同步、节点注册、审计锚定上报）必须使用 `https://<control-plane>:8443` + mTLS 客户端证书 + `X-Api-Key`；未配置或不可达返回 401，自治对账进入 `OFFLINE`。

---

## 2. 部署形态选型与运行条件

### 2.1 五种部署形态总览

| 维度 | A 全托管 | B 全自建/私有云 | C 中心托管 + 区域 K3s（推荐） | D Compose 单机 | E K3s 单节点 |
|---|---|---|---|---|---|
| 典型场景 | 无本地机房约束、希望最快上线、预算可承担 | 数据不出机房、私有云/本地机房、有运维团队 | 中心上云、区域在客户机房/边缘；兼顾 HA 与数据不出域 | 单台服务器、无 K8s、内网/边缘/小规模试点 | 单台主机/VM、有 K3s、小规模试点 |
| 中心 K8s | 托管 K8s 1.26+，跨可用区 | 自建 K8s 1.26+，≥3 节点跨故障域 | 托管 K8s 1.26+，跨 3 AZ | 无（单机 Docker Compose） | 无（单节点 K3s 同集群） |
| 区域 K8s | 托管 K8s 1.26+ | K3s 1.26+，1–3 节点 | K3s 1.26+，1–3 节点 | 无 | 单节点 K3s 1.26+ |
| 中间件 | 托管 PostgreSQL 16 主备、Kafka 3.7（3 broker）、Redis 7 HA | 自建 PG 主备 + WAL、Kafka 3 broker/RF=3、Redis 3 主 3 从/Sentinel | 中心托管中间件；区域 PG/Kafka/Redis 按区域部署 | 单机容器 PG/Kafka（或外部独立中间件）；无 Redis 默认 | 外部 PostgreSQL 16/Kafka 3.7（可选 Redis） |
| 入口与证书 | 云 LB/Ingress + 托管证书 | Ingress + cert-manager/内部 CA | 中心托管入口 + 区域入口/证书 | Nginx 网关终止 TLS（80/443） | Ingress + cert-manager/内部 CA |
| 镜像/GitOps | 托管 registry + Argo CD | 自建 registry + Argo CD | 托管/企业 registry + Argo CD | `compose.env` 固定 digest | 固定 digest + Helm（脚本或 Argo CD） |
| HA / 规模 | 高可用；中大规模 | 高可用；中大规模 | 中心高可用；区域 1–3 节点 | 单机无 HA；≤10,000 终端试点 | 单机无 HA；≤10,000 终端试点 |
| 运维复杂度 | 中（云运维） | 最高（K8s + 中间件 + 机房） | 中高（跨域 + 区域） | 低（单机，但需手工备份/证书） | 中（K3s + 外部中间件） |
| 风险接受 | 按目标环境验收 | 按目标环境验收；区域单节点需正式风险接受 | 按目标环境验收；区域单节点需风险接受 | 必须按 ADR-0010 完成逐环境风险接受 | 必须按 ADR-0010 完成逐环境风险接受 |
| 部署指南 | [§4.3.4](#434-形态-a全托管-k8s-分布式部署) | [§4.3.5](#435-形态-b全自建私有云-k8s-分布式部署) | [§4.3.6](#436-形态-c中心托管--区域-k3s-分布式部署推荐) | [§4.2.1](#421-形态-dcompose-单机集中部署)/[§4.3.2](#432-形态-dcompose-跨主机分布式部署) | [§4.2.2](#422-形态-e单节点-k3s-集中部署)/[§4.3.3](#433-形态-e双单节点-k3s-分布式部署) |

> 关键限制：D/E 不提供应用层高可用、跨故障域、NetworkPolicy（D）、PDB/HPA（D/E）、多区域；D/E 拆分（`--role center|region`）仍为单区域/每平面单主机或单节点。数据面 Kafka 客户端已支持 TLS/SASL（SCRAM-SHA-256/512），生产 A/B/C 与 D/E 拆分强制 `SASL_SSL`；同机 D `all` 内置 Kafka 明文例外需风险接受。
>
> **平面分布先读**：上表是“基础设施/部署环境形态”，不等于控制面与数据面是否同节点。五形态均支持控制面/数据面分离：D/E 默认 `--role all` 为同节点最小规模生产（ADR-0009/0010 兼容），并新增 `--role center|region` 单区域跨主机/跨单节点 K3s 分布式模式（ADR-0019）；A/B/C 按 ADR-0008 默认是中心控制面+区域数据面跨集群分离形态（支持多区域）。详见 §2.6 支持矩阵与 §4.3 分布式部署。

### 2.2 选型决策树与场景映射

```mermaid
flowchart TD
  A["需要部署 TCGP"] --> S{"是否需要控制面与数据面跨节点/跨集群分离或跨域数据主权?"}
  S -->|"否：单节点小规模试点"| B{"是否需要高可用 / >10,000 终端?"}
  S -->|"是（分布式/多区域）"| F{"中心/区域是否可上公有云托管?"}
  B -->|"否"| C{"目标主机是否已有 K8s/K3s?"}
  C -->|"否，仅单台 Linux + Docker"| D["形态 D：Compose 单机（同节点）"]
  C -->|"是，可装单节点 K3s"| E["形态 E：K3s 单节点（同节点）"]
  B -->|"是"| F
  F -->|"中心与区域都托管"| G["形态 A：全托管（分布式）"]
  F -->|"全部本地/私有云"| H["形态 B：全自建（分布式）"]
  F -->|"中心托管、区域在机房/边缘"| I["形态 C：混合（推荐，分布式）"]
```

| 场景 | 默认选择 | 说明 |
|---|---|---|
| 单区域小规模试点上线（≤10,000 终端） | **D 或 E** | 同节点共置最小生产，接受单机单点，完成 ADR-0010 逐环境风险接受与目标主机验收；不要求同时建设多种形态 |
| 需要控制面与数据面跨节点/跨集群分离或跨域数据主权 | **A/B/C**（默认推荐 C） | 中心控制面/门户与区域数据面/算法跨集群分离，支持单中心+多区域；部署流程与跨域网络见 §4.3 |
| 需要高可用、多区域或中大规模 | **A/B/C**（默认推荐 C） | 中心高可用 + 区域按机房/边缘部署；跨域仅 443/8443/9093 受控通道 |
| 数据必须留在本地机房 | **B** 或 **C**（区域本地） | 区域 L3 明细不出域；中心可按合规要求选托管或自建 |
| 无 K8s 且预算/运维能力有限 | **D** | 单台 Linux + Docker Compose；必须接受单点风险 |
| 有 K3s 经验、希望保留 Helm 生态 | **E** | 单节点 K3s + 外部 PG/Kafka；必须接受单点风险 |
| 开发、联调、E2E、本地演练 | **本地 Compose / 本地 k3d** | 不代表生产验收，详见 §4.4 |

### 2.3 资源与容量基线

| 档位 | 建议承载规模 | CPU / 内存 | 本地磁盘 | 独立备份/归档存储 | 依据与边界 |
|---|---|---|---|---|---|
| 最小验证/试运行 | ≤2,000 终端（本地约 22 EPS） | 8 vCPU / 30 GiB | 100 GiB SSD | ≥100 GiB 加密备份 | 已实测本地主链/恢复/2,000 终端基线 |
| 小规模试点推荐（默认 D/E） | ≤10,000 终端（约 16.67 EPS 稳态、3 倍突发 ≤50 EPS） | 16 vCPU / 64 GiB | 200 GiB SSD（按热数据窗口与 20% 余量复核） | ≥1 TiB 独立加密备份/WORM | 10,000 终端短时合成已测；16C/64G 为覆盖 24h 稳态/观测/安全余量建议（待压测复核） |
| 超出单机量级 | >10,000 终端、高事件密度（50,000 EPS）、高可用或多区域 | 按容量模型规划 | 按容量模型规划 | 按容量模型规划 | 选择 K8s A/B/C；容量公式见 [capacity-model-m4.md](capacity-model-m4.md) |

- A/B/C 最小约束：中心托管/自建 K8s 1.26+ 跨故障域、PostgreSQL 16 主备 + WAL/托管高可用、Kafka 3.7 3 broker/RF=3/min ISR=2、Redis 7 高可用；区域 K3s 1–3 节点与区域中间件/备份；完整对比见 [deployment-topologies.md](deployment-topologies.md) §2.7。
- 本地开发/测试基线：完整 Compose 主链/E2E/恢复/本地 K3s staging 推荐 8 vCPU / 30 GiB RAM / 100 GiB SSD；轻量编码最低建议 4 vCPU / 8 GiB（工程建议，非验收基线）。

### 2.4 通用前置条件

1. **域名与证书**：生产域名不能使用 `example.com` 占位；目标 TLS 在入口 Ingress/云 LB/网关终止，仅开放 HTTPS，HTTP 301 跳转 HTTPS；证书支持企业 CA 或 ACME/cert-manager（`ClusterIssuer` 默认 `letsencrypt-prod`）。参考约定（占位，实施时替换）：中心 `tcgp.example.com`、区域控制面 `<region>.tcgp.example.com`、区域数据面 `<region>-data.tcgp.example.com`、staging `staging.tcgp.example.com`。
2. **镜像与制品**：四个镜像（control-plane、data-plane、algorithm、frontend）与 Flyway 镜像使用 `release-digests.txt` 中的 `sha256:` digest；禁止 `latest`；生产/staging profile 缺失或非法 digest 会渲染失败。
3. **身份与密钥**：企业 OIDC IdP（issuer/client/audience/redirect/secret）、内部 CA 签发的 mTLS 证书、机器身份 API Key（`tcgp_ak_`）、Vault Transit（`L3_KMS_PROVIDER=vault`、`L3_VAULT_ADDR`、token/文件、区域与租户 key 名称）；所有 Secret 经 External Secrets/Sealed Secrets/Compose 文件/受控 Secret 系统注入，禁止入库。
4. **中间件**：PostgreSQL 16（控制面与区域分别独立库/账号）、Kafka 3.7、可选 Redis 7；迁移角色 `tcgp_migrate`、应用角色 `tcgp_app` 非 owner/非 BYPASSRLS；生产 L3 密钥使用 Vault Transit。
5. **网络**：中心与区域之间只开放必要端口（控制面内部 mTLS 8443、Kafka TLS 9093、必要时 HTTPS 443）；区域到数据库/Kafka/算法服务；设备网段到区域采集端口；NetworkPolicy 默认拒绝并按 CIDR/端口收敛。
6. **主机/集群基础**：NTP/时钟同步、DNS、固定 IP（D）、镜像拉取 Secret、备份存储（独立于数据盘/加密）、监控/日志接入路径；D/E 需接受单点风险并签字。
7. **生产规则**：至少一个已审批生产规则 `*.json`（不得使用 staging/演示规则）；规则来源为规则发布流程并落盘/ConfigMap。

**形态准备条件矩阵（one-stop 预检对应）**

| 条件 | D Compose 单机 | E K3s 单节点 | A/B/C 中心 | A/B/C 区域 | 自动检查/人工确认 |
|---|---|---|---|---|---|
| 集群/主机 | 单台 Linux + Docker Compose v2 | 单节点 K3s 1.26+、IngressClass、ClusterIssuer、已存在 namespace | 托管/自建 K8s、IngressClass/ClusterIssuer、Argo CD CRD 与 `tcgp` Project | 区域 K3s/K8s、namespace、NetworkPolicy 放行 `DEVICE_CIDR` 与跨域 8443 | 静态预检 + 目标只读预检自动；资源/OS 基线人工 |
| 镜像/版本 | 四个平台 digest + 内置 PostgreSQL/Kafka/网关镜像 digest | 四个 digest | 四个 digest + GitOps 不可变提交 SHA | 四个 digest + 区域 Application 参数 | 自动（禁止 latest/占位） |
| 中间件 | Compose 内置 PostgreSQL/Kafka（客户端不支持 SASL/TLS） | 外部 PostgreSQL 16/Kafka 3.7（可选 Redis） | 托管或自建高可用 PostgreSQL/Kafka/Redis | 区域 PostgreSQL/Kafka（独立库/账号） | 配置结构自动；连通性/高可用人工 |
| 身份/KMS | 企业 OIDC + Vault Transit + 内部 mTLS/API Key | 同左 | 企业 OIDC + 内部 mTLS（`AUTH_OIDC_CLIENT_SECRET`） | Vault Transit 区域/租户 key + 内部 mTLS/API Key | 格式/键名自动；IdP/Vault 现场联调人工 |
| Secret 注入 | `TCGP_SECRETS_DIR` 文件（目录 0700/文件 0644） | K8s Secret/规则 ConfigMap（可由 `--apply-secrets` 从受控目录注入） | 中心 Secret（同左） | 区域 Secret（同左） | 自动校验与键名检查；禁止明文入库 |
| 网络/域名/证书 | 仅网关 80/443 与 Syslog TLS 6514；真实域名证书 | 同左 + 区域 Ingress；仅 TLS Syslog | 门户入口真实域名/证书；`DATA_PLANE_URL` HTTPS | 内部 mTLS 经私网 LB/TLS 透传（不得经终止 TLS 普通 Ingress） | 格式/禁用项自动；DNS/TLS 现场验证（验证报告 SKIP/MANUAL 跟进） |
| 备份/验收 | 独立加密备份 + ADR-0010 逐环境风险接受 | 独立加密备份 + 外部中间件备份 + ADR-0010 风险接受 | Go/No-Go、备份恢复、容量/SLO | 区域备份与区域风险接受 | 人工取证（`manual.*`） |

### 2.5 环境分层与验收边界

| 环境/形态 | 用途 | 关键约束 |
|---|---|---|
| dev / 本地 Compose | 开发、单测、E2E、联调 | 允许内置 Keycloak 测试 IdP、demo/fake KMS 与可信测试头；禁止用于生产 |
| staging / 本地 k3d | 发布前验证、同构缩容 | 与生产同构 1/4 脱敏样本；使用合成规则；本地 staging 未安装 Ingress 控制器时通过 port-forward 访问 |
| prod（D/E/A/B/C） | 真实业务 | 关闭 demo/测试头/fake KMS；启用 OIDC + mTLS + API Key；真实域名/TLS/Vault/备份；变更走变更单与窗口；`prod` Environment 审批发布 |
| 目标环境验收 | 上线前 Go/No-Go | 按选定形态完成部署、迁移、TLS/GitOps、密钥、备份恢复、观测、容量与（D/E）风险接受证据；归 M6 交付移交，本地结果不替代 |

### 2.6 控制面与数据面平面分布模型（同节点 vs 分布式）

> 形态 A–E 描述的是**基础设施与交付形态**；控制面与数据面“是否同节点”是**平面分布**，两者必须分开判断。系统设计原则是控制面与数据面分离，**五种形态均支持将两平面分布部署运行**：D/E 保留 `--role all` 同节点最小规模生产（ADR-0009/0010 兼容），并新增 `--role center|region` 单区域跨主机/跨单节点 K3s 分布式模式（ADR-0019）；A/B/C 按 ADR-0008 默认将中心控制面/门户与区域数据面/算法部署在不同 K8s/K3s 集群/节点并支持多区域。

| 形态 | 应用平面分布（control-plane vs data-plane） | 是否支持中心/区域分离（`--role center/region`） | 中间件 | 多区域/HA | 结论/边界 |
|---|---|---|---|---|---|
| **D Compose 最小生产** | `all` 同主机同 Compose 项目；`center`/`region` 跨主机两个 Compose 栈（独立入口/证书/Secret） | **是**（中心含内部 mTLS 8443 透传；区域含 HTTPS 入口与 Syslog TLS 6514） | `all` 内置 PostgreSQL/Kafka 或外部中间件；拆分为独立中心/区域 PostgreSQL/Kafka（生产强制 TLS 与 Kafka SASL_SSL） | 否（单区域；HA/多区域改选 A/B/C） | 单区域最小分布式；`all` 保留兼容并需风险接受，见 §4.2.1/§4.3.2 |
| **E K3s 单节点最小生产** | `all` 同节点同命名空间；`center`/`region` 各自独立单节点 K3s 上下文 | **是**（中心 `internalMtls.hostPort:8443`；区域 Ingress HTTPS + Syslog TLS 6514） | 外部独立 PostgreSQL/Kafka（拆分角色强制 Kafka SASL_SSL） | 否（单区域；HA/多区域改选 A/B/C） | 单区域最小分布式；`all` 保留兼容，见 §4.2.2/§4.3.3 |
| **A 全托管** | 中心托管 K8s 控制面/门户 + 区域托管 K8s 数据面/算法（跨集群/跨节点分离） | **是**（`--role center/region/all` + 跨集群上下文/应用） | 中心/区域各自托管 PostgreSQL/Kafka/Redis | 是（中心 + N 区域） | 分布式默认形态之一；跨域 443/8443/9093，见 §4.3.4 |
| **B 全自建/私有云** | 中心自建 K8s + 区域 K3s/K8s 分离 | **是** | 自建中心/区域中间件分离 | 是 | 分布式自建形态；跨域与证书/GitOps 按 §4.3.5 |
| **C 中心托管 + 区域 K3s（推荐）** | 中心托管 K8s 控制面/门户 + 区域 K3s 数据面/算法（跨集群/跨节点分离） | **是** | 中心托管 + 区域自建/按区域部署 | 是 | 默认推荐分布式形态；完整流程见 §4.3.6 |

- **同节点模式（D/E `--role all`）**：控制面、门户、数据面在同一主机/节点；可连接外部 PostgreSQL/Kafka/Vault，但应用平面仍视为同机兼容模式（中间件外置不自动等于已完成平面拆分部署）。`internalMtls.controlPlaneURL` 为同机 Compose 内网或同命名空间 Service；同机内置 Kafka 明文例外需在风险接受中说明。
- **D/E 拆分布局（`--role center|region`）**：中心控制面/门户/中心迁移与区域数据面/区域迁移分别部署在中心与区域主机/单节点 K3s 上下文，使用独立 PostgreSQL/Kafka/Vault key/Secret/证书与备份路径；跨域只允许中心→区域 `DATA_PLANE_URL` HTTPS、区域→中心内部 mTLS 8443（TLS 透传/私网 LB/L4/hostPort，禁止终止 TLS 普通 Ingress）与区域→中心 Kafka 9093 TLS/SASL（生产强制 `KAFKA_SECURITY_PROTOCOL=SASL_SSL`）；禁止中心直连区域数据库、远程 Shell 与跨域 L3 明文。D/E 拆分仍为单区域、每平面单主机/单节点，不承诺 HA/多区域；需要 HA/多区域/中大规模按 A/B/C。
- **A/B/C 分布式模式**：中心控制面（含门户 BFF、中心 PostgreSQL/Kafka/Redis）与区域数据面（含区域 PostgreSQL/Kafka/Redis、可选算法、区域审计/自治）分离部署；单中心可带多个区域（每区独立 `REGION_ID`/`REGION_CODE`/集群/中间件/Secret/Application）。A/B/C 默认生产约束是跨节点/跨集群分离；同集群共置仅可作为特殊测试场景，需单独评审与验证。
- **跨节点额外边界**：L3 明细/区域密文只落区域数据库，中心不直连区域库；完整步骤与验证见 §4.3。

---

## 3. 配置模型、模板与 Secret

### 3.1 配置分层与优先级

- **镜像与版本**：所有形态必须固定不可变 digest；Helm `deploymentProfile=production/staging` 要求 `image.digest` 与 `migrations.image.digest`；Compose 使用 `${*_IMAGE}@sha256:...`。
- **非敏感配置**：
  - 形态 D：`compose.env`（Compose 变量/端口/路径）、`control-plane.env`、`data-plane.env`（应用环境变量，文件 `0600`）。
  - 形态 E/A/B/C：Helm `values.yaml` + `values/*.yaml` 分层（角色基线 + 环境/形态覆盖），非敏感项放 `config`/`env` 渲染为 ConfigMap 并以 `envFrom` 注入；`extraVolumes`/`extraVolumeMounts` 挂载证书/规则。
- **敏感配置（Secret）**：数据库口令/DSN、Kafka 地址（按环境可视为敏感）、OIDC client secret、Vault token、`DETECTION_IDENTITY_PEPPER`、内部 mTLS 证书/私钥、API Key、算法签名密钥、break-glass 校验器；只经 Secret/文件挂载或受控 Secret 系统注入，禁止写入 values/ConfigMap/Git/日志。
- **优先级**：应用环境变量 > ConfigMap/env > 代码默认值；Compose 中 `environment` 会覆盖 `env_file` 同名项；Helm 中 values 覆盖顺序为“基础 `values.yaml` → 角色基线 → 形态/环境覆盖 → `--set`/Argo CD 参数”；生产 profile 的 fail-closed 校验优先于任何宽松覆盖。
- **不可变制品**：Chart/镜像/迁移脚本同源发布；`release-digests.txt`、SBOM、cosign 签名与 `verify-release.sh` 校验一致。

### 3.2 配置文件与模板索引

| 路径 | 用途 | 适用形态/说明 |
|---|---|---|
| `.env.example` | 本地开发环境变量示例 | 仅本地；禁止真实凭证 |
| `deploy/compose/docker-compose.dev.yml` | 本地开发 Compose（含 Keycloak 测试 IdP、可选观测 profile） | 本地开发/联调 |
| `deploy/compose/docker-compose.prod.yml` | 形态 D `--role all` 单机 Compose（postgres/db-init/migrate/kafka/control-plane/data-plane/frontend/gateway） | 形态 D all；仅暴露网关 80/443 与 Syslog TLS 6514 |
| `deploy/compose/docker-compose.prod-center.yml` | 形态 D 拆分中心 Compose（migrate-control/control-plane/frontend/gateway，发布内部 mTLS 8443 透传） | 形态 D center（ADR-0019）；连接独立中心 PostgreSQL，无内置 PG/Kafka |
| `deploy/compose/docker-compose.prod-region.yml` | 形态 D 拆分区域 Compose（migrate-region/data-plane/区域 HTTPS 入口网关，发布 Syslog TLS 6514） | 形态 D region（ADR-0019）；连接独立区域 PostgreSQL/Kafka |
| `deploy/compose/prod/region-data-gateway.conf` | 形态 D 区域数据面 HTTPS 入口网关（TLS 终止于区域网关并代理 `data-plane:8081`） | 形态 D region；`REGION_DATA_HOST` + `tls_cert`/`tls_key` |
| `deploy/compose/prod/compose.env.example` | 形态 D 顶层变量模板（镜像 digest、路径、端口） | 复制为 `compose.env`（`chmod 600`） |
| `deploy/compose/prod/control-plane.env.example` | 控制面环境变量模板（DB、内部 mTLS、OIDC、break-glass） | 复制为 `control-plane.env`（`chmod 600`） |
| `deploy/compose/prod/data-plane.env.example` | 数据面环境变量模板（区域/租户、Kafka、Vault、Syslog TLS、功能开关、审批、内部 mTLS） | 复制为 `data-plane.env`（`chmod 600`） |
| `deploy/compose/prod/secrets.example/README.md` | 形态 D Secret 文件清单、权限与生成示例 | 目录 `0700`、文件 `0644`（非 root 容器可读） |
| `deploy/compose/prod/rules.example/README.md` | 形态 D 生产规则目录说明 | 至少一个已审批 `*.json` |
| `deploy/helm/tcgp/values.yaml` | Chart 默认值与全部可配置项（镜像/端口/internalMtls/config/existingSecret/探针/资源/Ingress/NetworkPolicy/PDB/HPA/ServiceMonitor/迁移/算法 registry/training/drift） | A/B/C/E 通用 |
| `deploy/helm/tcgp/values/center-control-plane.yaml` | 中心控制面生产基线（3 副本、HPA/PDB/拓扑、内部 mTLS、NetworkPolicy、迁移 Job） | A/B/C 中心 |
| `deploy/helm/tcgp/values/center-frontend.yaml` | 中心门户生产基线（2 副本、Ingress/TLS、HPA/PDB、NetworkPolicy） | A/B/C 中心 |
| `deploy/helm/tcgp/values/region-data-plane.yaml` | 区域数据面生产基线（2 副本、内部 mTLS、Syslog 默认关闭、算法 URL、HPA/PDB、NetworkPolicy） | A/B/C 区域 |
| `deploy/helm/tcgp/values/region-algorithm.yaml` | 区域算法服务（2 副本、PVC 注册表、训练 CronJob、可选漂移 CronJob、签名 Secret） | A/B/C/E 区域 |
| `deploy/helm/tcgp/values/k3s-single-node-control-plane.yaml` | 形态 E 控制面覆盖层（单副本、关闭 HPA/PDB/拓扑） | 叠加在 `center-control-plane.yaml` 之上 |
| `deploy/helm/tcgp/values/k3s-single-node-data-plane.yaml` | 形态 E 数据面覆盖层（单副本、Syslog TLS 6514、规则 ConfigMap、`controlPlaneURL=https://tcgp-control-plane:8443`） | 叠加在 `region-data-plane.yaml` 之上 |
| `deploy/helm/tcgp/values/k3s-single-node-frontend.yaml` | 形态 E 门户覆盖层（单副本、Ingress） | 叠加在 `center-frontend.yaml` 之上 |
| `deploy/helm/tcgp/values/staging-*.yaml`、`staging-overrides.yaml` | staging 覆盖层（单副本、合成规则、关闭 internalMtls、`BEHAVIOR_BASELINE_URL=""` 等） | 仅 staging；不得用于生产 |
| `deploy/helm/tcgp/values/m3-local-*.yaml` | 本地多区域开发拓扑覆盖层 | 仅本地/专用测试；不得用于生产 |
| `deploy/helm/tcgp/values/README.md` | values 分层、internalMtls、Secret、迁移、网络、ServiceMonitor、告警、审批等详细说明 | 与本章配合阅读 |
| `deploy/params/topology-params.json` | 五形态 one-stop 部署参数单一事实源（含义/必填/默认/示例/格式/落点/敏感标记/缺失影响与必需 Secret 文件清单） | 所有形态；`tcgp-deploy.sh --explain` 与 Runbook 参数表依据 |
| `deploy/profiles/D.env.example`、`D-CENTER.env.example`、`D-REGION.env.example`、`E.env.example`、`E-CENTER.env.example`、`E-REGION.env.example`、`K8S-CENTER.env.example`、`K8S-REGION.env.example` | 无密钥 profile 示例（仅引用 Secret 目录/名称，不含密钥）；D/E 含 all 同机与 center/region 拆分示例 | 复制/用 `--init-profile` 生成；禁止写入真实凭证 |
| `scripts/release/tcgp-deploy.sh`（及 `tcgp_deploy.py`/`tcgp_deploy_lib.py`） | 五形态 one-stop 入口：preflight→configure→deploy→verify（含访问摘要），`--dry-run`/`--verify-only`/`--apply-secrets`/`--explain`/`--init-profile` | 见 §4；退出码 0/1/2 |
| `scripts/release/verify-deployment.sh`（及 `verify_deployment.py`） | 统一部署后验证：PASS/FAIL/SKIP/MANUAL、`verify-report.json` 与 `access.txt` | 所有形态；可独立执行或 `--access-only` |
| `deploy/argocd/application-center.yaml` | 中心 Argo CD Application（control-plane + frontend 多源） | A/B/C GitOps |
| `deploy/argocd/application-region-template.yaml` | 区域 Application 模板（替换 `__REGION_CODE__`、`__REGION_CLUSTER_API_SERVER__`、`__REGION_ID__`、`__DATA_PLANE_DIGEST__`、`__FLYWAY_DIGEST__`、`__INTERNAL_CONTROL_PLANE_URL__`） | A/B/C GitOps |
| `deploy/argocd/rollout-canary-template.yaml` | 可选 Argo Rollouts 金丝雀模板（占位替换，固定 digest） | 目标环境演练输入；不替代 prod 审批/digest 门禁 |
| `deploy/observability/` | Prometheus/Alertmanager/Grafana 配置、告警与记录规则、SLO 看板 | 可观测接入/本地 profile |

### 3.3 Secret 与证书清单

| Secret/文件 | 键/文件名 | 用途 | 适用形态 | 生成/注入与要求 |
|---|---|---|---|---|
| `tcgp-control-plane-secrets` / `oidc_client_secret` + `db_app_password` | `CONTROL_PLANE_DB_URL`、`CONTROL_PLANE_DB_USERNAME`、`CONTROL_PLANE_DB_PASSWORD`、启用 OIDC 时 `AUTH_OIDC_CLIENT_SECRET` | 控制面数据库与 OIDC | E/A/B/C | External Secrets/Sealed Secrets；禁止明文；OIDC secret 与 DB 口令分离 |
| `tcgp-control-plane-db-migrations` / `db_migrate_password` | `FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD` | 中心 Flyway 迁移 Job | E/A/B/C | 迁移角色非 owner；迁移 Job 成功后业务 Pod 启动 |
| `tcgp-data-plane-secrets` / `vault_token` 等 | `POSTGRES_DSN`、`KAFKA_BROKERS`、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`（或挂载 `L3_VAULT_TOKEN_FILE`）、`KAFKA_TLS_CA_PEM`（来自 `kafka_tls_ca`）、`KAFKA_SASL_PASSWORD`（来自 `kafka_sasl_password`） | 区域数据库/Kafka/身份与 Vault | E/A/B/C | `DETECTION_IDENTITY_PEPPER` 独立于 HMAC 主密钥；生产禁止 `L3_FAKE_KMS_*`/`DETECTION_HMAC_KEY`；A/B/C/E 与 D/E 拆分生产强制 Kafka TLS/SASL（`SASL_SSL`） |
| `tcgp-region-db-migrations` / `db_migrate_password` | `FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD` | 区域 Flyway 迁移 Job | E/A/B/C | 与中心库分离 |
| `tcgp-control-plane-internal-mtls` / `internal_mtls_ca` 等 | `internal_mtls_ca`、`internal_control_plane_cert`、`internal_control_plane_key` | 控制面内部 mTLS 服务端 | E/A/B/C（仅中心） | 内部 CA 签发，SAN 含控制面内部主机名；`0440` 挂载 |
| `tcgp-data-plane-internal-mtls` / `internal_data_plane_*` + `control_plane_api_key` | `internal_mtls_ca`、`internal_data_plane_cert`、`internal_data_plane_key`、`control_plane_api_key` | 数据面 mTLS 客户端与机器身份 API Key | E/A/B/C（仅区域） | API Key `tcgp_ak_` 前缀、绑定租户/区域/角色、默认 180 天轮换；`0440` 挂载 |
| `tcgp-db-backup` | `BACKUP_PGUSER`、`BACKUP_PGPASSWORD` | 备份/恢复管理账号（超级用户或 `BYPASSRLS`） | 形态 E | 仅备份/恢复临时 Pod 挂载，禁止挂载应用 Pod |
| `tcgp-region-syslog-tls` / `syslog_tls_cert` + `syslog_tls_key` | `syslog.crt`、`syslog.key` | Syslog TLS 服务端证书 | 形态 E/D（D 文件名不同） | 设备信任 CA 签发；禁止明文 Syslog |
| `tcgp-region-rules`（ConfigMap） / `TCGP_RULES_DIR` | `*.json` | 生产规则 | 形态 E/D | 至少一个已审批规则；禁止 staging/演示规则 |
| `tcgp-algorithm-secrets` | `BEHAVIOR_SIGNING_KEY` | 算法模型签名密钥 | 算法部署 | 仅 Secret 注入；禁止 values/ConfigMap |
| `tcgp-algorithm-training` / `tcgp-algorithm-drift`（ConfigMap） | `training-config.json` / `drift-config.json` | 训练/漂移评估输入 | 算法部署 | 脱敏特征窗口；漂移默认关闭 |
| 形态 D `TCGP_SECRETS_DIR` 文件 | `postgres_admin_password`、`db_migrate_password`、`db_app_password`、`oidc_client_secret`、`break_glass_credential`、`tls_cert`、`tls_key`、`syslog_tls_cert`、`syslog_tls_key`、`vault_token`、`detection_identity_pepper`、`internal_mtls_ca`、`internal_control_plane_cert`、`internal_control_plane_key`、`internal_data_plane_cert`、`internal_data_plane_key`、`control_plane_api_key`；拆分角色另需 `kafka_tls_ca`、`kafka_sasl_password`（区域） | 形态 D Secret（one-stop 读取角色 Secret 渲染 0600 env 并注入区域 DSN 口令；报告/日志不输出值）；拆分中心只需中心 DB/OIDC/TLS/内部 mTLS，区域需区域 DB/pepper/Vault/Syslog/TLS/内部 mTLS/API Key/Kafka CA 与口令 | 形态 D all/center/region | 目录 `0700`、文件 `0644`（非 root 容器可读）；中心/区域使用独立 Secret 目录，禁止混放或共享 DB/Kafka 凭据 |
| 形态 E/A/B/C `--apply-secrets` 源文件 | 上述同名文件（另 `kafka_tls_ca`/`kafka_sasl_password` 用于生产区域 Kafka TLS/SASL，`behavior_signing_key` 仅在 `DEPLOY_ALGORITHM=true` 时需要） | 由 `tcgp-deploy.sh --apply-secrets` 按元数据键映射幂等创建同名 K8s Secret（`KAFKA_TLS_CA_PEM`/`KAFKA_SASL_PASSWORD` 注入 `tcgp-data-plane-secrets`；`tcgp-db-backup` 仅 E；`tcgp-region-rules` ConfigMap 仅 E） | 形态 E/A/B/C | 未传 `--apply-secrets` 时只校验/使用集群既有 Secret；不得输出 Secret 值 |
| break-glass 校验器 | `break_glass_credential` | PBKDF2-SHA256 校验器 JSON（`accountId/salt/verifier/iterations`） | D/E/A/B/C | 仅 `BREAK_GLASS_ENABLED=true` 时必需；由 KMS/Vault/Secret 生成；不含明文口令 |

### 3.4 通用必填配置与最小示例

| 配置项 | 示例/要求 | 说明 |
|---|---|---|
| 镜像 digest | `sha256:<64位小写十六进制>` | 来自 `release-digests.txt`；禁止 `latest` |
| 租户/区域 UUID | `TENANT_ID=11111111-1111-4111-8111-111111111111`、`REGION_ID=22222222-2222-4222-8222-222222222222` | 实际环境替换；区域与租户必须匹配数据范围 |
| 域名 | `tcgp.internal` / `region-data.internal` | 生产禁用 `example.com` 占位 |
| 数据库 | 控制面 `jdbc:postgresql://<host>:5432/tcgp_control?sslmode=require`；区域 `postgres://tcgp_app@<host>:5432/tcgp_data?sslmode=require`（profile 不含口令） | 生产启用 TLS，预检拒绝 `sslmode=disable`；连接串/口令仅 Secret（D 拆分渲染时注入 `db_app_password`；A/B/C/E 由 Secret 注入） |
| Kafka | `KAFKA_BROKERS=<broker>:9093`、`KAFKA_SECURITY_PROTOCOL=SASL_SSL`、`KAFKA_SASL_MECHANISM=SCRAM-SHA-256`、`KAFKA_SASL_USERNAME=tcgp-data-plane`；CA 与口令由 `kafka_tls_ca`/`kafka_sasl_password` Secret 注入（K8s 为 `KAFKA_TLS_CA_PEM`/`KAFKA_SASL_PASSWORD`，D 为 `KAFKA_TLS_CA_FILE`/`KAFKA_SASL_PASSWORD_FILE`） | 数据面 Kafka 客户端已支持 TLS/SASL；生产 A/B/C 与 D/E `center/region` 拆分强制 `SASL_SSL`；同机 D `all` 内置 Kafka 明文为例外并需风险接受；禁止跨域明文 9092 |
| Vault Transit | `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID=region-<id>-l3`、`L3_HMAC_TENANT_KEY_ID=tenant-<id>-hmac`、`L3_VAULT_ADDR=https://vault.internal:8200` | 令牌 `L3_VAULT_TOKEN` 或 `L3_VAULT_TOKEN_FILE`；生产禁止 fake KMS |
| OIDC | `AUTH_OIDC_ENABLED=true`、`AUTH_OIDC_ISSUER=https://idp.internal/realms/tcgp`、`AUTH_OIDC_CLIENT_ID=tcgp-portal`、`AUTH_OIDC_REDIRECT_URI=https://<portal>/api/v1/auth/callback` | `AUTH_OIDC_CLIENT_SECRET` 仅 Secret；`AUTH_OIDC_COOKIE_SECURE=true` |
| 内部 mTLS | `TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true`、`TCGP_SECURITY_INTERNAL_MTLS_PORT=8443`；数据面 `CONTROL_PLANE_TLS_*`、`CONTROL_PLANE_API_KEY_FILE`、`INTERNAL_CONTROL_PLANE_URL=https://<host>:8443` | 证书路径由 Secret 挂载；D/E 拆分与 A/B/C 使用可达 TLS 透传/私网 LB/L4/hostPort 8443（禁止终止 TLS 普通 Ingress）；E `all` 固定 `https://tcgp-control-plane:8443` |
| Syslog TLS | `INGEST_SYSLOG_TLS_ADDR=:6514`、`INGEST_SYSLOG_TLS_CERT_FILE=/run/secrets/syslog_tls_cert`、`INGEST_SYSLOG_TLS_KEY_FILE=/run/secrets/syslog_tls_key` | 生产关闭 `INGEST_SYSLOG_TCP_ADDR/UDP_ADDR`（置空） |
| 数据面功能开关 | `LISTS_ENABLED=true`、`AUTONOMY_ENABLED=true`、`DATASOURCE_ENABLED=true`、`AUDIT_ARCHIVE_ENABLED=true` | 缺失时门户对应接口 404；持久化目录需 UID 65532 可写 |
| 备份/归档目录 | `AUTONOMY_SNAPSHOT_DIR=/var/lib/tcgp/autonomy`、`AUDIT_ARCHIVE_WORM_DIR=/var/lib/tcgp/audit-archive/worm`、`AUDIT_ARCHIVE_STATE_DIR=/var/lib/tcgp/audit-archive/state` | 生产持久化并独立备份；受限测试可用 `/tmp` |

### 3.5 网络端口与防火墙矩阵

| 方向/端口 | 同节点（D/E `--role all`） | 跨节点/跨集群（D/E `center/region`、A/B/C） | 说明与安全要求 |
|---|---|---|---|
| 用户/管理→中心入口 443/80 | 网关暴露（HTTP 301→HTTPS） | 中心 Ingress/LB/Compose 网关暴露 443（HTTP 301） | 唯一 Web 入口；禁止明文业务入口 |
| 中心控制面→区域数据面 `DATA_PLANE_URL` 443/TCP | 不适用（同机内部） | 中心→区域 HTTPS 入口（D 区域网关/E Ingress/A/B/C 区域入口） | 中心配置不得填写 `*.svc`/ClusterIP/`data-plane` 内部名；生产按受控入口与 TLS 校验 |
| 区域数据面→中心内部 mTLS 8443/TCP | 不映射宿主机，Compose 内网/同命名空间 Service 可达 | 区域→中心内部 mTLS 入口：D 中心 `INTERNAL_MTLS_BIND:INTERNAL_MTLS_PORT=8443` 端到端 TLS 透传；E 中心 `hostPort:8443`/私网 L4；A/B/C 私网 LB/TLS 透传 | 需客户端证书 + `X-Api-Key`；禁止经终止 TLS 普通 Ingress；中心 NetworkPolicy/主机防火墙按 `CENTER_ALLOWED_REGION_CIDR` 放行 8443/TCP |
| 设备网段→区域 Syslog TLS 6514/TCP | 暴露（仅 TLS） | 区域主机/区域 Ingress/NetworkPolicy 按 `DEVICE_CIDR` 放行 | 仅 TLS；禁止明文 5514；禁止 `0.0.0.0/0` |
| 区域→中心 Kafka 跨域 9093/TLS | 不适用（同机 D all 内置 Kafka 明文例外需风险接受） | 区域→中心/目标 Kafka TLS/SASL（生产强制 `KAFKA_SECURITY_PROTOCOL=SASL_SSL` + `KAFKA_TLS_CA_FILE`/`KAFKA_TLS_CA_PEM` + SASL 凭据） | 只传脱敏事件/审计锚点；禁止跨节点明文 9092；不得传 L3 明文 |
| 控制面 8080 / 数据面 8081 | 不映射宿主机，内部网络 | 中心/区域内部网络或 ClusterIP，不对外暴露 | 仅门户/内部服务/运维 port-forward |
| PostgreSQL 5432 / Kafka 9092 | 不映射宿主机，内部网络 | 中心/区域各自独立库/Kafka；生产数据库启用 TLS（禁止 `sslmode=disable`） | **禁止中心直连区域数据库 5432**；出站按实际 CIDR 收敛 |
| 跨平面其他端口 | 按实际 Vault/OIDC/Kafka/DB | 按实际依赖（443/8443/9093 最小集合） | NetworkPolicy/主机防火墙默认拒绝，按需白名单；NTP/DNS 必须可达 |

> 同节点（D/E `all`）与跨节点（D/E `center/region`、A/B/C）的端口语义不同：同节点由 Compose 网络/同命名空间 Service 完成内部 mTLS 调用；跨节点必须由 DNS/私网 LB/TLS 透传/hostPort 保证区域能连到中心内部 mTLS 8443，并保证中心能访问区域 `DATA_PLANE_URL`，禁止用 Kubernetes `ClusterIP` 名称或单机 Compose 服务名跨节点访问。D/E 拆分生产强制数据库 TLS 与 Kafka TLS/SASL；逐项部署流程见 §4.3。

### 3.6 配置变更与生效方式

- **应用环境/values 变更**：形态 D 更新 `*.env`/`compose.env` 后 `validate-compose-prod.sh` 校验并 `up -d` 滚动重建；形态 E/A/B/C 更新 values/Argo CD 清单并同步/滚动重启；生产通过变更单与窗口执行。
- **Secret/证书轮换**：按 §6.5 更新 Secret/文件后滚动重启对应组件；不重启不保证进程读取新值；轮换前确认旧值回滚窗口。
- **规则/策略/配置/门户配置**：通过门户或控制面版本化发布/回滚，写入审计并经 `rules:desired-state`/对账下发；不得手工改区域库。
- **数据库迁移**：仅向前兼容；生产由 Flyway Job/Compose 迁移服务按发布顺序执行并保留输出；禁止破坏性 down。
- **禁止项**：不得通过关闭校验/降级测试头/回退 fake KMS/明文 HTTP/`latest` 镜像来绕过配置问题。

### 3.7 一键部署配置模型（profile + Secret 引用 → 渲染）

- **三层输入**：① 一份无密钥 profile（`KEY=VALUE`，权限 `0600`，禁止口令/token/私钥/API Key）；② 受控 Secret 目录（默认 `/etc/tcgp/secrets`，目录 `0700`、D 文件 `0644` 供非 root 容器读取）；③ 既有 Kubernetes Secret（不传 `--apply-secrets` 时）或已审批生产规则目录（D/E，`/etc/tcgp/rules`）。
- **参数元数据**：`deploy/params/topology-params.json` 定义参数含义、适用形态/角色/模式、必填/默认/示例、格式约束、落点与缺失影响；`--topology <形态> --explain` 输出分组表，`--init-profile <路径>` 生成带解释模板（0600、不覆盖已有文件除非 `--force`）；未知参数、占位值、非法 digest/UUID/域名/CIDR/URL、生产禁用项（`example.com`、`latest`、`AUTH_OIDC_ENABLED=false`、fake KMS、含口令 DSN）均在预检阶段失败（退出码 2）且不产生变更。
- **渲染产物**：D 渲染 `compose.env`、`control-plane.env`、`data-plane.env`（`--render-dir` 默认 `/etc/tcgp`，0600；`data-plane.env` 含由 Secret 文件派生的 DSN/pepper，禁止进入报告目录）；E/A/B/C 渲染不含密钥的 Helm values 覆盖（如 `all-*-values.yaml`、`center-*/region-*`）与（GitOps 模式）Argo CD Application 清单（`prune=false`、`selfHeal=true`、固定提交 SHA 与 digest、内联非敏感 `helm.values`）。渲染幂等，重复执行内容一致。
- **Secret 映射与注入**：`--apply-secrets` 按元数据键映射从 `TCGP_SECRETS_DIR` 读取文件，通过 `kubectl create ... --dry-run=client -o yaml | kubectl apply -f -` 幂等创建 Secret/ConfigMap；临时明文文件仅存于 0700 临时目录并在退出时清理；命令只记录路径参数，不记录 Secret 输出；未传 `--apply-secrets` 时只做键名校验/给出指引，不修改集群 Secret。
- **报告与审计**：默认报告目录 `.artifacts/deploy/<topology>-<role>-<timestamp>/`，包含 `deploy.log`（命令与脱敏输出）、`verify-report.json`、`access.txt`、可选 `deploy-summary.txt`；`--dry-run` 写入 `dry-run-plan.txt` 与非敏感渲染预览，不修改主机/集群。
- **可复现性**：`--stage preflight|configure|deploy|verify|access` 可单独执行（`configure`/`deploy` 前自动先执行安全预检；`verify` 不产生变更；`access` 仅输出访问摘要），`--verify-only` 跳过配置与部署。
- **分布式 profile 拆分**：五形态均支持 `--role center|region|all`。D/E 默认 `all` 为单机/单节点同节点兼容模式；显式 `--role center`/`--role region` 为跨主机/跨单节点 K3s 拆分（推荐中心/区域各自独立 profile 与 Secret 目录/上下文：D 使用 `D-CENTER.env`/`D-REGION.env`，E 使用 `E-CENTER.env`/`E-REGION.env`）。A/B/C 使用 `--role center|region|all`，多区域每区独立 `region.env`/上下文/Application；`all.env` 仅当同一 profile 同时包含中心/区域参数与上下文时使用。角色化参数校验拒绝中心/区域参数混用、跨节点内部主机名/明文 URL、`sslmode=disable` 与生产明文 Kafka（退出码 2）。参数事实源与示例见 §4.3.1 与 `deploy/profiles/`。

---

## 4. 五形态部署指南（集中与分布式）

> **阅读顺序**：先按 §4.0 确认“形态 + 部署模式”，再阅读 §4.1 通用流程；集中部署只看 §4.2，分布式部署只看 §4.3。各场景只保留一套权威流程，手工兜底命令统一见 §4.1.4。
>
> **统一入口**：生产形态（A/B/C/D/E）统一使用 `scripts/release/tcgp-deploy.sh` 完成 one-stop：`preflight → configure → deploy → verify（含访问摘要）`。参数事实源为 `deploy/params/topology-params.json`，profile 只放非敏感配置与 Secret 引用；禁止写入口令、token、私钥或 API Key。自动化验证通过不代表目标环境最终验收，备份恢复、容量/SLO、D/E 逐环境风险接受与 M6 现场验收仍按 §2.5、§4.5、附录 B 人工取证。

### 4.0 部署模式总览

#### 4.0.1 五形态支持矩阵

| 形态 | 集中部署（同节点 `--role all`） | 分布式部署（`--role center\|region`） | 典型场景与边界 | 决策记录 |
|---|---|---|---|---|
| **D Compose** | **支持**：单主机同 Compose 项目；入口 §4.2.1 | **支持**：中心/区域两台主机独立 Compose 栈；入口 §4.3.2 | 无 K8s 的内网/边缘/小规模试点（≤10,000 终端）；无 HA、无多区域；单机内置 Kafka 明文仅 `all` 例外且需风险接受 | ADR-0009/0010/0019 |
| **E K3s 单节点** | **支持**：单节点 K3s 同命名空间；入口 §4.2.2 | **支持**：中心/区域两个单节点 K3s 上下文；入口 §4.3.3 | 单节点 K3s 小规模试点（≤10,000 终端）；无 HA、无多区域；外部 PostgreSQL/Kafka | ADR-0010/0019 |
| **A 全托管 K8s** | **不支持**（仅特殊测试场景，需单独评审） | **支持（生产默认）**：中心/区域跨托管 K8s 集群；入口 §4.3.4 | 中心与区域均托管 K8s；支持 HA、多区域、中大规模 | ADR-0008 |
| **B 全自建/私有云** | **不支持**（仅特殊测试场景，需单独评审） | **支持（生产默认）**：中心/区域跨自建 K8s/K3s 集群；入口 §4.3.5 | 数据不出机房/私有云；自建高可用中间件与 K8s；支持多区域 | ADR-0008 |
| **C 中心托管 + 区域 K3s（推荐）** | **不支持**（仅特殊测试场景，需单独评审） | **支持（推荐分布式）**：中心托管 K8s + 区域 K3s 1–3 节点；入口 §4.3.6 | 中心高可用、区域数据不出域；支持多区域；区域单节点需风险接受 | ADR-0008/0019 |

**边界结论**：

- **集中部署仅 D/E 提供**（`--role all`），控制面、门户、数据面同主机/同节点；中间件外置不改变“同节点部署”性质。
- **分布式部署五形态均支持**：D/E 为单区域、每平面单主机/单节点（无 HA）；A/B/C 为中心控制面 + 区域数据面跨集群（支持单区域与多区域）。A/B/C 同集群共置不属于官方生产分布式承诺。
- 需要 HA、多区域、跨故障域或中大规模时，D/E 应改选或迁移至 C（推荐）/A/B，见 §4.3.7 与 §4.3.1。

#### 4.0.2 模式选择与术语

**选择步骤**：

1. 按 §2.2 与 §4.0.1 确定形态（A/B/C/D/E）。
2. 确定模式：D/E 单机/单节点试点选**集中部署**（§4.2）；需要控制面/数据面分离、区域数据主权或跨节点部署选**分布式部署**（§4.3）；A/B/C 直接进入 §4.3。
3. 阅读 §4.1 通用流程与约定，再按 §4.2/§4.3 对应形态执行。

| 术语 | 统一含义 |
|---|---|
| 集中部署（同节点 `all`） | 中心控制面、门户与区域数据面部署在同一主机（D Compose）或同一单节点 K3s 命名空间（E）；内部调用使用本地 Compose 网络或集群内 Service |
| 分布式部署（`center/region`） | 中心控制面/门户与区域数据面跨主机/跨节点/跨集群分离；跨域只允许受控 HTTPS 443、内部 mTLS 8443（TLS 透传/L4/hostPort）与 Kafka TLS/SASL 9093 |
| 中心角色（`--role center`） | 部署控制面/门户、中心 PostgreSQL 与中心内部 mTLS 入口；不直接访问区域数据库或区域 L3 明文 |
| 区域角色（`--role region`） | 部署数据面/区域入口/设备 Syslog TLS，使用区域独立 PostgreSQL/Kafka/Vault key；通过内部 mTLS + API Key 调用中心 |
| one-stop | `scripts/release/tcgp-deploy.sh` 的 `preflight → configure → deploy → verify + access` 统一流程 |

### 4.1 通用部署流程与命令模型

#### 4.1.1 六阶段与退出码

| 阶段 | 执行内容 | 命令/入口 | 产物与门禁 |
|---|---|---|---|
| 1. 准备/预检 | 准备主机/集群、Secret、规则、网络/证书；执行静态与目标只读预检 | `tcgp-deploy.sh ... --dry-run`；E/A/B/C 可先执行 `preflight-production.sh`/`preflight-k3s-single.sh` | 退出码 2 表示用法/profile/预检/配置错误；失败不产生变更 |
| 2. 配置 | 生成角色化 env/values/Application（不含密钥）；可选幂等注入 Secret | `--stage configure [--apply-secrets]` | 渲染目录 `--render-dir`；D：`compose.env`/`control-plane.env`/`data-plane.env`（0600）；E/A/B/C：角色 values/Application（0600） |
| 3. 部署 | 迁移后启动/升级角色化工作负载，等待健康/rollout | `--stage deploy` 或 `--stage all` | 迁移成功、服务/rollout Ready；失败立即停止 |
| 4. 验证 | 执行统一验证并生成报告 | `--stage verify` 或 `verify-deployment.sh` | `verify-report.json`、`access.txt`、`deploy.log`；`PASS/FAIL/SKIP/MANUAL` |
| 5. 访问 | 输出门户/区域/内部入口与人工待办 | `--stage access` | 仅输出访问摘要，不修改部署 |
| 全流程 | 以上阶段一次执行 | `--stage all`；只读复核 `--verify-only` | 退出码 `0` 成功、`1` 部署/验证 FAIL、`2` 用法/profile/预检错误 |

> 状态语义：`PASS` 表示自动检查通过；`FAIL` 必须修复（退出码 1）；`SKIP`（环境不可达/迁移 Hook 已清理）与 `MANUAL`（认证受限/现场验收项）均不等同于 PASS，必须按报告 remediation 或人工命令补证。

#### 4.1.2 统一命令模板

```bash
# 查看参数说明 / 生成无密钥 profile（0600，不覆盖已有文件除非 --force）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] --explain
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --init-profile /etc/tcgp/<role>.env

# 只读预检/清单预览（不修改主机或集群）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --profile /etc/tcgp/<role>.env --dry-run

# 一键部署并自动验证（E/A/B/C 可加 --apply-secrets 注入集群 Secret）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --profile /etc/tcgp/<role>.env --stage all [--apply-secrets]

# 只读复核/访问摘要（不部署、不迁移）
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --profile /etc/tcgp/<role>.env --verify-only --stage verify --render-dir /etc/tcgp
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --profile /etc/tcgp/<role>.env --stage access

# 独立验证入口（等价于 verify 阶段）
bash scripts/release/verify-deployment.sh --topology <A|B|C|D|E> [--role <center|region|all>] \
  --profile /etc/tcgp/<role>.env [--render-dir /etc/tcgp] [--mode gitops|helm]
```

- 所有命令在仓库根目录执行；`--render-dir` D 默认 `/etc/tcgp`，A/B/C/E 默认在 `--report-dir` 下。
- 报告目录默认 `.artifacts/deploy/<topology>-<role>-<timestamp>/`，包含 `verify-report.json`、`access.txt`、`deploy.log`（`--dry-run` 另含 `dry-run-plan.txt` 与 `dry-run-rendered/`）；报告、stdout/stderr 禁止输出任何 Secret 值。
- 既有 `validate-compose-prod.sh`、`preflight-k3s-single.sh`、`preflight-production.sh`、`install-k3s-single.sh`、`rollout-region.sh`、`backup-*.sh`/`restore-*.sh` 保留不变，仅作排障兜底或由 one-stop 内部调用。
- 独立运行 `verify-deployment.sh` 复核既有部署时，`--profile` 与 `--render-dir` 应指向与部署时相同的文件/渲染目录（D 默认 `/etc/tcgp`；E/A/B/C 默认位于本次部署报告目录的 `rendered/`）；否则依赖渲染产物的检查可能按配置兜底或标记 `MANUAL`，需现场补证。

#### 4.1.3 通用前置条件与安全基线

| 类别 | 通用要求 | 自检/依据 |
|---|---|---|
| 制品与镜像 | 四个平台镜像（control-plane/data-plane/frontend/algorithm）与 Flyway/PostgreSQL/Kafka/网关镜像固定 `@sha256:` digest，禁止 `latest`；生产禁止 `example.com` 占位 | 预检自动校验；见 §2.4、§3.2 |
| 域名/TLS | 真实生产域名；入口仅 HTTPS（HTTP 301）；`tls_cert`/`tls_key` 匹配且未过期；设备仅 Syslog TLS 6514，禁止明文 5514 | 预检/验证 `tls.*`；见 §3.3、§3.5 |
| OIDC 与机器身份 | 生产启用企业 OIDC（`AUTH_OIDC_ENABLED=true`、`AUTH_OIDC_COOKIE_SECURE=true`）并关闭测试身份头；内部 mTLS CA/服务端证书/客户端证书与 `control_plane_api_key`（`tcgp_ak_` 前缀，绑定租户/区域/角色，默认 180 天） | 预检文件/格式；现场确认 IdP/API Key 有效 |
| 中间件与 KMS | PostgreSQL 16 中心/区域独立库与账号（`tcgp_migrate`/`tcgp_app`）；Kafka 3.7；`L3_KMS_PROVIDER=vault`、Vault Transit 区域/租户 key、`vault_token`；生产强制数据库 TLS（禁止 `sslmode=disable`） | 配置预检 + 现场连通性/高可用确认 |
| Kafka 安全 | 生产 A/B/C 与 D/E `center/region` 区域强制 `KAFKA_SECURITY_PROTOCOL=SASL_SSL`、`KAFKA_SASL_MECHANISM=SCRAM-SHA-256/512`、`KAFKA_SASL_USERNAME` 与 `kafka_tls_ca`/`kafka_sasl_password`（K8s Secret 键 `KAFKA_TLS_CA_PEM`/`KAFKA_SASL_PASSWORD`）；禁止跨域明文 9092 | 预检/验证 `security.kafka_tls_sasl` |
| Secret/profile | profile 权限 `0600`、仅非敏感配置与 Secret 引用；Secret 目录 `0700`、容器挂载文件 `0644`（非 root 容器可读）；禁止把 Secret 写入仓库、报告或日志；中心/区域独立目录与凭据 | 预检 `security.secret_files`、`security.secrets.<role>.*` |
| 规则/功能开关 | 至少一个已审批生产规则 `*.json`（禁止 staging/演示规则）；`LISTS_ENABLED`/`AUTONOMY_ENABLED`/`DATASOURCE_ENABLED`/`AUDIT_ARCHIVE_ENABLED` 启用 | 预检 `security.rules`/`config.feature_switches` |
| 网络/NTP | NTP/DNS 可达且一致；跨节点仅放行最小端口（中心入口 443、区域 HTTPS 443、内部 mTLS 8443 TLS 透传、Kafka 9093 TLS、Syslog 6514、必要中间件），禁止中心直连区域数据库 5432 | 现场网络/防火墙确认；见 §3.5 |
| 备份与验收 | 独立加密备份存储；D/E 完成 ADR-0010/ADR-0019 逐环境风险接受；A/B/C 完成 Go/No-Go 与目标环境验收 | 人工记录；验证报告 `manual.*` 补证 |

#### 4.1.4 手工兜底命令（仅 one-stop 不可用或排障时）

> 以下命令与 one-stop 等价但分步执行；正常部署优先使用 §4.1.2 统一入口。所有命令在仓库根目录执行，变量按目标环境替换。

**D 集中（Compose `all`）**：

```bash
COMPOSE_ENV_FILE=/etc/tcgp/compose.env bash scripts/release/validate-compose-prod.sh
docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml up -d --wait postgres
docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml run --rm db-init
docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml run --rm migrate-control
docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml run --rm migrate-region
docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml up -d --wait control-plane data-plane frontend gateway
```

**E 集中/分布式（K3s 单节点）**：

```bash
CHECK_CLUSTER=0 bash scripts/release/preflight-k3s-single.sh
CHECK_CLUSTER=1 ROLE=<all|center|region> KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  INGRESS_CLASS=nginx CLUSTER_ISSUER=letsencrypt-prod \
  CONTROL_DIGEST=<sha256:...> DATA_DIGEST=<sha256:...> FRONTEND_DIGEST=<sha256:...> FLYWAY_DIGEST=<sha256:...> \
  TCGP_DOMAIN=tcgp.internal REGION_DATA_HOST=region-data.internal DATA_PLANE_URL=https://region-data.internal \
  DEVICE_CIDR=<cidr> REGION_ID=<uuid> TENANT_ID=<uuid> bash scripts/release/preflight-k3s-single.sh
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp ROLE=<all|center|region> bash scripts/release/install-k3s-single.sh
```

**A/B/C 分布式（K8s 集群）**：

```bash
CHECK_CLUSTER=0 bash scripts/release/preflight-production.sh
KUBE_CONTEXT=<中心上下文> CHECK_CLUSTER=1 PRECHECK_ROLE=center bash scripts/release/preflight-production.sh
helm template tcgp-control-plane deploy/helm/tcgp --values deploy/helm/tcgp/values/center-control-plane.yaml \
  --set image.digest=$CONTROL_DIGEST --set migrations.image.digest=$FLYWAY_DIGEST \
  --set config.DATA_PLANE_URL=$DATA_PLANE_URL >/dev/null
KUBE_CONTEXT=<区域上下文> REGION_ID=<区域UUID> DATA_DIGEST=$DATA_DIGEST FLYWAY_DIGEST=$FLYWAY_DIGEST \
  INTERNAL_CONTROL_PLANE_URL=$INTERNAL_CONTROL_PLANE_URL bash scripts/release/rollout-region.sh
```

GitOps 手工提交使用 `deploy/argocd/application-center.yaml` 与 `deploy/argocd/application-region-template.yaml`（替换全部占位符，固定 `RELEASE_COMMIT_SHA` 与 digest）；`rollout-canary-template.yaml` 仅作目标环境灰度演练输入。

### 4.2 集中部署（同节点 all）

> 仅 D/E 提供官方集中部署（`--role all`）；A/B/C 不提供集中生产模式（见 §4.0.1）。D/E 集中部署均为单机/单节点，无 HA、无多区域，必须按 ADR-0010 完成逐环境风险接受。

#### 4.2.1 形态 D：Compose 单机集中部署

**适用与边界**

- 适用：无 Kubernetes 集群的内网/边缘/小规模试点（≤10,000 终端）；Docker Engine + Compose v2 单台 Linux 主机；`control-plane`/`frontend`/`data-plane` 与内置 PostgreSQL/Kafka/网关同机同 Compose 项目。
- 边界：不承诺高可用、跨故障域、NetworkPolicy、PDB/HPA、多区域或超出最小规模的容量；同机内置 Kafka 明文仅限隔离网络并在 ADR-0010 风险接受中说明；需要控制面/数据面分离时使用 §4.3.2，需要 HA/多区域改选 A/B/C。

**拓扑与端口**

| 组件/入口 | 部署位置 | 端口/暴露 | 说明 |
|---|---|---|---|
| 门户网关 `gateway` | 单机 Compose | 宿主机 `80/443`（HTTP 301→HTTPS） | 唯一 Web 入口，TLS 终止于此 |
| `control-plane` / `frontend` / `data-plane` | 单机 Compose | 内部 `8080`/`8080`/`8081`，不映射宿主机 | 内部 mTLS `https://control-plane:8443`（Compose 网络内） |
| PostgreSQL 16 / Kafka 3.7 | 单机 Compose（或外部中间件） | 内部 `5432`/`9092`，不映射宿主机 | `all` 内置 Kafka 明文为同机兼容例外；需风险接受 |
| 设备接入 | `data-plane` | 宿主机 Syslog TLS `6514`（仅 TLS） | 禁止明文 Syslog 5514 |
| 持久化/备份 | 宿主机目录/独立备份存储 | 自治快照、WORM 归档、备份路径 UID 65532 可写 | 备份不包含 Secret/私钥 |

**准备条件与自检**

| 条件 | 要求 | 自检方式 | 类型 |
|---|---|---|---|
| 主机与工具 | 单台 Linux；Docker Engine + Compose v2；`python3`；固定 IP/内部 DNS/NTP | `docker version`、`docker compose version`、`python3 --version` | 人工 |
| 目录与权限 | Secret 目录 `0700`、文件 `0644`（非 root 容器可读）；规则目录至少一个已审批 `*.json`；profile/env `0600` | `stat -c '%a' /etc/tcgp/secrets /etc/tcgp/secrets/*`；`ls /etc/tcgp/rules/*.json` | 自动预检+人工 |
| 制品/域名/证书 | 四个平台镜像与 PostgreSQL/Kafka/网关镜像固定 digest；真实域名证书与 Syslog TLS 证书匹配且未过期；无 `latest`/`example.com` | `--dry-run` 自动预检 `validate-compose-prod.sh`；`openssl x509 -noout -dates` | 自动+人工 |
| 身份与密钥 | 企业 OIDC（`oidc_client_secret` 非空）；Vault Transit + `vault_token`；`internal_mtls_ca` 与内部 mTLS 证书/私钥；`control_plane_api_key` 为 `tcgp_ak_` 前缀 | 预检校验文件/格式；OIDC/Vault 连通性与 API Key 绑定现场确认 | 自动+人工 |
| 备份与风险接受 | 独立加密备份存储；完成 ADR-0010 逐环境风险接受与签字 | 人工确认并留存记录 | 人工 |

Secret 文件清单与生成示例见 §3.3 与 [secrets.example/README.md](../deploy/compose/prod/secrets.example/README.md)。准备 Secret 与规则目录示例：

```bash
install -d -m 700 /etc/tcgp/secrets /etc/tcgp/rules
install -d -m 750 /etc/tcgp
openssl rand -hex 32 > /etc/tcgp/secrets/postgres_admin_password
openssl rand -hex 32 > /etc/tcgp/secrets/db_migrate_password
openssl rand -hex 32 > /etc/tcgp/secrets/db_app_password
openssl rand -hex 32 > /etc/tcgp/secrets/detection_identity_pepper
# 以下按受控流程准备：oidc_client_secret（非空）、tls_cert/tls_key、syslog_tls_cert/syslog_tls_key、
# vault_token、internal_mtls_ca、internal_control_plane_cert/key、internal_data_plane_cert/key、control_plane_api_key
install -m 644 /dev/null /etc/tcgp/secrets/break_glass_credential  # 未启用 break-glass 时为空占位文件
chmod 644 /etc/tcgp/secrets/*
cp <approved-rules>/*.json /etc/tcgp/rules/
```

**参数与 profile**

- 参数事实源：`deploy/params/topology-params.json`；示例 profile：`deploy/profiles/D.env.example`；完整说明：`bash scripts/release/tcgp-deploy.sh --topology D --explain`。
- 生成模板：

```bash
bash scripts/release/tcgp-deploy.sh --topology D --init-profile /etc/tcgp/profile.env
chmod 600 /etc/tcgp/profile.env
```

| 参数 | 含义 | 必填 | 默认/示例 | 落点 |
|---|---|---|---|---|
| `CONTROL_DIGEST` / `DATA_DIGEST` / `FRONTEND_DIGEST` / `FLYWAY_DIGEST` | 四个平台镜像不可变 digest（禁止 latest/tag） | 是 | `sha256:<64 位小写十六进制>` | `compose.env` |
| `IMAGE_REGISTRY` | 自制镜像仓库前缀 | 否 | `ghcr.io/pinglife80` | 拼接镜像名 |
| `POSTGRES_IMAGE` / `KAFKA_IMAGE` / `GATEWAY_IMAGE` | 内置 PostgreSQL 16、Kafka 3.7、网关镜像（均需 digest） | 是 | `<image>@sha256:<64hex>` | `compose.env` |
| `TCGP_SECRETS_DIR` / `TCGP_RULES_DIR` | Secret 目录与已审批规则目录 | 否 | `/etc/tcgp/secrets`、`/etc/tcgp/rules` | `compose.env`/容器挂载 |
| `REGION_ID` / `TENANT_ID` | 区域与租户 UUID | 是 | `22222222-2222-4222-8222-222222222222` 等 | `data-plane.env` |
| `TCGP_DOMAIN` / `HTTP_PORT` / `HTTPS_PORT` / `SYSLOG_TLS_PORT` | 门户域名与端口 | `TCGP_DOMAIN` 是 | `80`/`443`/`6514` | `compose.env`/访问摘要 |
| `AUTH_OIDC_ENABLED` / `AUTH_OIDC_ISSUER` / `AUTH_OIDC_CLIENT_ID` / `AUTH_OIDC_AUDIENCE` / `AUTH_OIDC_REDIRECT_URI` / `AUTH_OIDC_COOKIE_SECURE` | 企业 OIDC 登录（生产必须启用且 Cookie Secure） | 除开关/cookie 默认 true 外是 | `https://idp.internal/realms/tcgp` 等 | `control-plane.env` |
| `L3_KMS_PROVIDER` / `L3_KMS_KEY_ID` / `L3_HMAC_TENANT_KEY_ID` / `L3_VAULT_ADDR` / `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | Vault Transit 密钥与 HMAC 主密钥标识（禁止 fake KMS） | 前四项是 | `vault`、`transit`、`tcgp-` | `data-plane.env` |
| `LISTS_ENABLED` / `AUTONOMY_ENABLED` / `DATASOURCE_ENABLED` / `AUDIT_ARCHIVE_ENABLED` | 数据面功能开关 | 否 | `true` | `data-plane.env` |
| `BREAK_GLASS_*` | 应急账号（默认关闭；启用需 OIDC、租户/区域与 PBKDF2 校验器 Secret） | 否 | 关闭 | `control-plane.env` |

**部署命令**

```bash
# 1) 只读预检与命令计划（不启动容器、不改主机；退出码 2 为 profile/预检/配置错误）
bash scripts/release/tcgp-deploy.sh --topology D --profile /etc/tcgp/profile.env --dry-run

# 2) 一键部署并自动验证（preflight → configure → deploy → verify + access）
bash scripts/release/tcgp-deploy.sh --topology D --profile /etc/tcgp/profile.env --stage all
```

- `--stage all` 内部依次执行：临时渲染并校验 → 写入 `compose.env`/`control-plane.env`/`data-plane.env`（0600）→ 启动 PostgreSQL、`db-init`、`migrate-control`、`migrate-region` → 启动 `control-plane/data-plane/frontend/gateway` → 自动验证并输出访问摘要。分阶段可执行 `--stage preflight|configure|deploy|verify|access`，重复执行幂等。

**自动验证**

```bash
bash scripts/release/verify-deployment.sh --topology D --profile /etc/tcgp/profile.env --render-dir /etc/tcgp
```

| 检查 ID | 内容 |
|---|---|
| `deploy.compose.services` / `deploy.migrations` | 期望服务 running；`tcgp_control`/`tcgp_data` 双库 Flyway 迁移成功 |
| `health.gateway` / `health.control-plane` / `health.data-plane` / `health.data-plane.metrics` / `health.frontend` | 网关 `/healthz`、容器内控制面/数据面/门户健康与指标 |
| `tls.https` / `tls.http_redirect` | HTTPS 健康与证书链；HTTP 根路径 301/308 |
| `security.secret_files` / `security.internal_mtls` | Secret/证书齐全、内部 mTLS 启用、API Key 格式（不输出值） |
| `config.production_constraints` / `config.feature_switches` / `security.rules` | 无 demo/测试头/fake KMS/latest/example.com；功能开关与规则目录 |
| `verify.audit` / `verify.rules_diff` / `ops.backup.path` | 无只读凭证/备份路径时 `MANUAL` 并给出命令 |
| `manual.backup_restore` / `manual.capacity_slo` / `manual.risk_acceptance` / `manual.target_acceptance` | 现场验收待办，不计入自动化通过 |

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology D --profile /etc/tcgp/profile.env --stage access
```

- 门户：`https://<TCGP_DOMAIN>/`（企业 OIDC 登录）；健康：`http://127.0.0.1:<HTTP_PORT>/healthz`、`https://<TCGP_DOMAIN>/api/v1/health`。
- 设备接入：`<TCGP_DOMAIN>:<SYSLOG_TLS_PORT>`（默认 6514，仅 TLS）。
- 内部诊断：`docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml exec -T frontend wget -qO- http://control-plane:8080/api/v1/health`；数据面同理 `http://data-plane:8081/api/v1/health`。内部服务不映射宿主机。

**升级/回滚与故障边界**

- 升级：更新 profile digest → `--dry-run` → `--stage all`（内部重渲染校验，数据库仅向前迁移）。
- 回滚：digest 回退到上一已验证版本 → `--stage configure` → `docker compose ... up -d --remove-orphans`；数据库按 §6.6.2 使用备份恢复，禁止破坏性 down。
- 备份恢复：`backup-compose.sh`/`restore-compose.sh`（`COMPOSE_ROLE=all` 备份双库），恢复演练为 `MANUAL`；备份不包含 Secret/TLS 私钥。
- 常见问题：

| 现象 | 判读/处置 |
|---|---|
| 退出码 2 | profile/预检/配置错误（未产生变更）；按参数说明修复 profile 或 Secret 后重跑 `--dry-run` |
| `security.secret_files` FAIL | 缺/空/格式错误：常见为 `detection_identity_pepper`、OIDC secret 为空、口令过短、迁移口令与应用口令相同、规则为空 |
| `tls.https` FAIL | 域名与证书 SAN 不匹配、CA 不受信或网关未启动；核对 `TCGP_DOMAIN`、`tls_cert/tls_key`、443 端口 |
| 服务不健康/迁移失败 | `docker compose --env-file /etc/tcgp/compose.env -f deploy/compose/docker-compose.prod.yml logs --tail=200 <service>` |
| 内部调用 401/自治 OFFLINE | 核对 `control_plane_api_key`、内部证书与 `https://control-plane:8443`，修复后重启/触发对账 |
| 数据面接口 404 | 检查功能开关与 profile `LISTS_*`/`AUTONOMY_*`/`DATASOURCE_*`/`AUDIT_ARCHIVE_*` |

#### 4.2.2 形态 E：单节点 K3s 集中部署

**适用与边界**

- 适用：单节点 K3s 1.26+ 小规模试点（≤10,000 终端）；同命名空间部署 `control-plane`/`frontend`/`data-plane`，外部 PostgreSQL 16/Kafka 3.7（可选 Redis 7）。
- 边界：无高可用、跨故障域、自动切换、PDB/HPA 或多区域；必须完成 ADR-0010 逐环境风险接受；需要控制面/数据面分离使用 §4.3.3，HA/多区域改选 A/B/C。

**拓扑与端口**

| 组件/入口 | 部署位置 | 端口/暴露 | 说明 |
|---|---|---|---|
| Ingress/门户 | 单节点 K3s 命名空间（默认 `tcgp`） | Ingress 443（HTTP 301） | 真实域名 + cert-manager/企业 CA |
| `control-plane` / `frontend` / `data-plane` | 单节点 K3s | 集群内 Service 8080/8080/8081，不对外暴露 | 内部 mTLS 固定同命名空间 `https://tcgp-control-plane:8443` |
| PostgreSQL 16 / Kafka 3.7 / 可选 Redis | 外部中间件（每库独立账号） | 按目标网络可达 | 应用角色非 owner/非 BYPASSRLS；生产数据库启用 TLS |
| 设备接入 | `data-plane` Service | Syslog TLS 6514（NetworkPolicy 按 `DEVICE_CIDR`） | 仅 TLS，禁止明文 5514；禁止 `0.0.0.0/0` |

**准备条件与自检**

| 条件 | 要求 | 自检方式 | 类型 |
|---|---|---|---|
| 集群与工具 | 单节点 K3s 1.26+（恰好 1 节点）；`kubectl`/`helm`/`python3`；IngressClass、ClusterIssuer、目标 namespace（默认 `tcgp`，不自动创建） | `--dry-run` 静态预检；部署前 `preflight-k3s-single.sh` 只读预检 | 自动+人工 |
| 外部中间件 | PostgreSQL 16 中心/区域分库分账号、Kafka 3.7、可选 Redis 7；TLS 可达 | 配置结构自动校验；连通性/账号权限现场确认 | 自动+人工 |
| 制品/域名/证书 | 四个镜像固定 digest；真实域名与 DNS/证书签发器 | 预检自动校验 digest/占位；现场确认签发 | 自动+人工 |
| Secret/ConfigMap | `tcgp-control-plane-secrets`、`tcgp-control-plane-db-migrations`、`tcgp-data-plane-secrets`、`tcgp-region-db-migrations`、`tcgp-db-backup`、`tcgp-region-syslog-tls`、`tcgp-control-plane-internal-mtls`、`tcgp-data-plane-internal-mtls`、规则 ConfigMap `tcgp-region-rules` | `--apply-secrets` 从受控目录幂等创建，或使用 External Secrets；预检查键名不读值 | 自动+人工 |
| 身份与密钥 | OIDC、Vault Transit、内部 mTLS CA/证书、`control_plane_api_key`、Syslog TLS 证书 | 预检格式；OIDC/Vault/API Key 绑定现场确认 | 自动+人工 |
| 备份与风险接受 | 独立加密备份存储、备份账号 Secret；完成 ADR-0010 风险接受 | 人工确认并留存记录 | 人工 |

**参数与 profile**

- 参数事实源：`deploy/params/topology-params.json`；示例 profile：`deploy/profiles/E.env.example`；完整说明：`bash scripts/release/tcgp-deploy.sh --topology E --explain`。
- 生成模板：

```bash
bash scripts/release/tcgp-deploy.sh --topology E --init-profile /etc/tcgp/profile.env
chmod 600 /etc/tcgp/profile.env
```

| 参数 | 含义 | 必填 | 默认/示例 | 落点 |
|---|---|---|---|---|
| `KUBE_CONTEXT` / `NAMESPACE` | 单节点 K3s kubeconfig 上下文与命名空间 | `KUBE_CONTEXT` 是 | `k3s-prod`、`tcgp` | `kubectl/helm` |
| `INGRESS_CLASS` / `CLUSTER_ISSUER` | Ingress 控制器 class 与 cert-manager 签发器 | 否 | `nginx`、`letsencrypt-prod` | Helm Ingress 参数 |
| `CONTROL_DIGEST` / `DATA_DIGEST` / `FRONTEND_DIGEST` / `FLYWAY_DIGEST` | 四个镜像不可变 digest | 是 | `sha256:<64hex>` | Helm `image.digest`/`migrations.image.digest` |
| `REGION_ID` / `TENANT_ID` / `TCGP_DOMAIN` / `REGION_DATA_HOST` / `DATA_PLANE_URL` / `DEVICE_CIDR` | 区域/租户 UUID、门户与区域域名、HTTPS 区域入口、设备网段（禁止 `0.0.0.0/0`） | 是 | `https://region-data.internal` 等 | values/NetworkPolicy |
| `CONTROL_PLANE_DB_URL` / `CONTROL_PLANE_DB_USERNAME` / `CONTROL_PLANE_FLYWAY_URL` / `CONTROL_PLANE_FLYWAY_USER` | 中心 PostgreSQL JDBC 连接串与迁移/应用角色 | URL 是 | 角色 `tcgp_app`/`tcgp_migrate` | Secret `tcgp-control-plane-*` |
| `REGION_POSTGRES_DSN` / `REGION_FLYWAY_URL` / `REGION_FLYWAY_USER` / `KAFKA_BROKERS` | 区域 PostgreSQL DSN（口令仅 Secret）、区域迁移连接串、Kafka 地址 | 是 | `postgres://tcgp_app@...?sslmode=require` | Secret `tcgp-data-plane-secrets`/`tcgp-region-db-migrations` |
| `AUTH_OIDC_*` | 企业 OIDC（生产必须启用） | 除开关/cookie 默认 true 外是 | `https://idp.internal/realms/tcgp` | 控制面 `config.AUTH_OIDC_*` |
| `L3_KMS_PROVIDER` / `L3_KMS_KEY_ID` / `L3_HMAC_TENANT_KEY_ID` / `L3_VAULT_ADDR` / `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | Vault Transit 与 HMAC 租户主密钥 | 前四项是 | `vault`/`transit`/`tcgp-` | 数据面 `config.L3_*` |
| `TCGP_SECRETS_DIR` / `TCGP_RULES_DIR` | `--apply-secrets` 源目录与规则目录 | 否 | `/etc/tcgp/secrets`、`/etc/tcgp/rules` | Secret/ConfigMap 注入源 |

**部署命令**

```bash
# 1) 只读预检与渲染预览
bash scripts/release/tcgp-deploy.sh --topology E --profile /etc/tcgp/profile.env --dry-run

# 2) 一键部署并注入 Secret/ConfigMap（如使用集群既有 Secret 可省略 --apply-secrets）
bash scripts/release/tcgp-deploy.sh --topology E --profile /etc/tcgp/profile.env --stage all --apply-secrets
```

- `--stage all` 内部：`preflight` 校验单节点最小生产约束与 digest/域名/Secret；`configure` 生成三份角色 values（不含密钥）并按需幂等创建 Secret/ConfigMap；`deploy` 执行 `CHECK_CLUSTER=1` 只读预检后调用 `install-k3s-single.sh`；`verify` 输出报告与访问摘要。集群预检失败在变更前以退出码 2 中止。

**自动验证**

```bash
bash scripts/release/verify-deployment.sh --topology E --profile /etc/tcgp/profile.env
```

| 检查 ID | 内容 |
|---|---|
| `deploy.rollout.all.*` / `deploy.image.all.*` | control-plane/frontend/data-plane rollout Ready；镜像固定 `@sha256:` |
| `deploy.migrations.all.*` | 控制面/区域迁移 Job 成功；Hook 已清理时 `SKIP`+人工确认 |
| `health.all.*` | 经 API Server Service proxy 检查控制面/门户/数据面健康与指标 |
| `tls.https` / `tls.http_redirect` / `tls.region-data-plane` | 门户 HTTPS、HTTP 301 与区域数据面 HTTPS 入口；不可达时 `SKIP`+`MANUAL` |
| `security.secrets.<role>.*` / `security.internal_mtls` / `security.api_key` / `security.rules` | 各角色 Secret 键、内部 mTLS、API Key 前缀与规则 ConfigMap |
| `config.production_constraints` / `config.feature_switches` | 无 demo/测试头/fake KMS/latest/example.com；功能开关启用 |
| `verify.audit` / `verify.rules_diff` / `ops.backup.path` | 无只读凭证/备份路径时 `MANUAL` 并给出命令 |
| `manual.backup_restore` / `manual.capacity_slo` / `manual.risk_acceptance` / `manual.target_acceptance` | 现场验收待办 |

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology E --profile /etc/tcgp/profile.env --stage access
```

- 门户：`https://<TCGP_DOMAIN>/`（OIDC 登录）；区域数据面：`https://<REGION_DATA_HOST>/api/v1/health`。
- 集群内诊断（不对外暴露）：

```bash
kubectl --context <ctx> -n <NAMESPACE> port-forward svc/tcgp-control-plane 18080:8080
kubectl --context <ctx> -n <NAMESPACE> port-forward svc/tcgp-data-plane 18081:8081
kubectl --context <ctx> -n <NAMESPACE> port-forward svc/tcgp-frontend 18082:8080
```

- 设备接入：`<TCGP_DOMAIN>:<SYSLOG_TLS_PORT>`（默认 6514，仅 TLS，按 `DEVICE_CIDR` 放行）；内部 mTLS：`https://tcgp-control-plane:8443`（同命名空间 Service）。

**升级/回滚与故障边界**

- 升级：更新 profile digest → `--dry-run` → `--stage all --apply-secrets`（仅向前迁移，迁移 Job 失败阻断发布）。
- 回滚：`helm rollback` 或回退 profile digest 后重新 `--stage all`；数据库必要时按 §6.6 恢复，禁止手改 `flyway_schema_history`。
- 常见问题：预检失败（Secret 键/IngressClass/ClusterIssuer/节点数/域名占位）；Pod 启动失败（Vault 不可达 fail-closed、Secret 权限、Kafka CA/凭据缺失 fail-closed、迁移失败）；内部调用 401/OFFLINE（`controlPlaneURL`/证书 SAN/EKU/API Key/NetworkPolicy 8443）；外部 TLS 未就绪时报告 `SKIP`+`MANUAL`，需按 remediation 在目标网络复验。

### 4.3 分布式部署（五形态 center/region）

> **统一原则**：系统设计原则是控制面与数据面分离。分布式部署中，中心控制面/门户与区域数据面分别运行在独立主机/集群/上下文，使用独立 PostgreSQL/Kafka/Vault key/Secret/证书/备份路径；跨域只允许区域→中心内部 mTLS 8443（TLS 透传/L4/hostPort，禁止终止 TLS 普通 Ingress）、中心→区域 `DATA_PLANE_URL` HTTPS 443、区域→中心 Kafka TLS/SASL 9093；禁止中心直连区域数据库 5432、远程 Shell 与跨域 L3 明文。D/E 拆分仍为单区域/每平面单主机或单节点无 HA；A/B/C 为中心/区域跨集群形态并支持多区域。

#### 4.3.1 分布式通用流程

**架构与数据主权边界**

| 平面/区域 | 组件与存储 | 部署位置 | 关键约束 |
|---|---|---|---|
| 中心控制面平面 | `control-plane`（治理 API/BFF/审计/规则/策略/配置）、`frontend`（门户静态+BFF 代理）、中心 PostgreSQL 16、中心 Kafka 3.7、可选 Redis 7 | 中心主机/中心 K8s 集群 | 只处理全局治理与脱敏/聚合数据；不直连区域数据库；不持有区域 L3 明文 |
| 区域数据面平面 | `data-plane`（采集/标准化/检测/处置/自治/区域审计/告警）、可选 `algorithm`、区域 PostgreSQL 16、区域 Kafka 3.7、可选 Redis 7 | 区域主机/区域 K3s/K8s 集群 | L3 明细与区域密文只落区域数据库；断网时按本地缓存自治；恢复后与中心对账 |
| 身份与机器通道 | 企业 OIDC IdP、内部 mTLS CA/证书、机器身份 API Key（`tcgp_ak_`）、Vault Transit 区域/租户 key | 中心内部 mTLS 连接器 + 区域客户端证书/API Key | 区域调用中心必须 mTLS + `X-Api-Key`；生产关闭测试身份头/fake KMS；KMS 不可用 fail-closed |
| 跨域数据通道 | 区域→中心 Kafka TLS 9093（脱敏事件/审计锚点）；中心→区域 `DATA_PLANE_URL` HTTPS 443；区域→中心内部 mTLS 8443 | 跨主机/跨集群私网/专线/LB/TLS 透传 | 禁止中心→区域数据库 5432 直连、远程 Shell、跨域 L3 明文；NetworkPolicy/防火墙按端口与 CIDR 最小化 |
| 数据主权/审计归属 | L3 明细、区域 DEK、区域审计热数据/WORM 归档在区域；中心只收脱敏摘要、聚合指标、审计锚点/根哈希；HMAC 盐由 KMS 按租户主密钥+`region_id` 派生 | 区域存储与区域 KMS/Vault 密钥域 | 区域退出须废止区域 KEK 并删除中心侧对应 HMAC 映射；不得直接删除中心证据链 |

**跨域网络与端口**

| 方向/端口 | 要求 | 检查/禁止项 |
|---|---|---|
| 用户→中心入口 443/80 | 中心网关/Ingress/云 LB 暴露 443（HTTP 301→HTTPS） | 唯一门户入口；禁止明文业务入口 |
| 中心→区域 `DATA_PLANE_URL` 443/TCP | 中心访问区域 HTTPS 入口（D 区域网关/E 区域 Ingress/A/B/C 区域入口） | 禁止 `*.svc`/ClusterIP/单机 Compose 服务名 `data-plane` |
| 区域→中心内部 mTLS 8443/TCP | D 中心 `INTERNAL_MTLS_BIND:INTERNAL_MTLS_PORT=8443` 宿主机映射；E 中心 `internalMtls.hostPort:8443`/私网 L4；A/B/C 私网 LB/TLS 透传 | 必须端到端 TLS 透传，禁止终止 TLS 普通 Ingress；中心防火墙/NetworkPolicy 按 `CENTER_ALLOWED_REGION_CIDR` 放行区域网段 8443/TCP |
| 区域→中心 Kafka 9093/TLS | 区域数据面到中心/目标 Kafka 的 `SASL_SSL`/`SCRAM-SHA-256/512` | 强制 `KAFKA_SECURITY_PROTOCOL=SASL_SSL` + CA/口令 Secret；禁止跨域明文 9092；不得传 L3 明文 |
| 设备→区域 Syslog TLS 6514/TCP | 区域入口/主机按 `DEVICE_CIDR` 放行（禁止 `0.0.0.0/0`） | 仅 TLS；禁止明文 5514 |
| 控制面 8080 / 数据面 8081 / DB 5432 | 仅内部网络/ClusterIP/目标私网可达 | 不对外暴露；**禁止中心直连区域数据库 5432** |
| DNS/NTP/时间 | 中心/区域 DNS 解析一致、NTP 同步、证书 SAN 使用稳定 DNS/私网 LB 而非临时 Pod IP | 证书/时钟问题会导致 mTLS/TLS/SASL 失败 |

**证书、机器身份与 Secret 清单**

| Secret/文件 | 用途 | 适用角色 | 要求 |
|---|---|---|---|
| `tls_cert`/`tls_key` | 门户/区域 HTTPS 入口证书 | 中心、区域 | 证书 SAN 与域名匹配、未过期；目录 `0700`、文件 `0644`（D/E 非 root 容器可读；K8s 由 Secret 挂载） |
| `syslog_tls_cert`/`syslog_tls_key` | 区域 Syslog TLS 6514 服务端证书 | 区域 | 设备信任 CA 签发 |
| `internal_mtls_ca` | 内部 mTLS CA | 中心、区域 | 用于签发控制面服务端证书与数据面客户端证书 |
| `internal_control_plane_cert`/`internal_control_plane_key` | 中心内部 mTLS 服务端证书 | 中心 | SAN 含内部入口 DNS，EKU `serverAuth` |
| `internal_data_plane_cert`/`internal_data_plane_key` | 区域数据面 mTLS 客户端证书 | 区域 | EKU `clientAuth`，CN/SAN 为区域数据面标识 |
| `control_plane_api_key` | 机器身份 API Key（`X-Api-Key`） | 区域 | `tcgp_ak_` 前缀，绑定租户/区域/角色，默认 180 天轮换；由控制面 `POST /api/v1/auth/api-keys` 签发 |
| 中心 DB/OIDC/迁移 Secret | `tcgp-control-plane-secrets`（`CONTROL_PLANE_DB_URL`/`CONTROL_PLANE_DB_USERNAME`/`CONTROL_PLANE_DB_PASSWORD`、`AUTH_OIDC_CLIENT_SECRET`）与 `tcgp-control-plane-db-migrations`/D 中心对应文件 | 中心 | 口令分离且 >=16 字节；禁止明文入库/日志；中心与区域独立 Secret 目录 |
| 区域 DB/Kafka/Vault/内部 mTLS Secret | `tcgp-data-plane-secrets`（DSN、Kafka、pepper、`L3_VAULT_TOKEN`、`KAFKA_TLS_CA_PEM`、`KAFKA_SASL_PASSWORD` 等）、`tcgp-region-db-migrations`、`tcgp-data-plane-internal-mtls`、`tcgp-region-syslog-tls`；D 区域对应文件 | 区域 | `DETECTION_IDENTITY_PEPPER` >=32 字节且独立于 HMAC 主密钥；生产禁止 fake KMS；Kafka CA/口令仅 Secret |

完整 Secret/模板索引见 §3.2、§3.3、§3.7 与 [secrets.example/README.md](../deploy/compose/prod/secrets.example/README.md)。

**profile 拆分与参数**

> 下表以 A/B/C 分布式通用参数为主；D/E 使用独立 `D-CENTER/D-REGION`、`E-CENTER/E-REGION` profile 与参数，详见 §4.3.2 与 §4.3.3。

| 参数 | 中心 profile | 区域 profile（每区独立） | 说明 |
|---|---|---|---|
| `TOPOLOGY` / `IMAGE_REGISTRY` / `CONTROL_DIGEST` / `DATA_DIGEST` / `FRONTEND_DIGEST` / `FLYWAY_DIGEST` | 需要 | 需要 | 形态与四个不可变 digest；`--topology A\|B\|C` 可统一覆盖示例 TOPOLOGY |
| `RELEASE_COMMIT_SHA` / `REPO_URL` | 需要（GitOps） | 需要（GitOps） | 不可变提交 SHA；禁止分支/可变 tag |
| `CENTER_KUBE_CONTEXT` / `REGION_KUBE_CONTEXT` / `ARGO_KUBE_CONTEXT` | `CENTER_KUBE_CONTEXT` 必填；`ARGO_KUBE_CONTEXT` 可选（默认中心） | `REGION_KUBE_CONTEXT` 必填 | 多区域每区独立上下文，不可混用 |
| `CENTER_CLUSTER_API_SERVER` / `REGION_CLUSTER_API_SERVER` / `REGION_CODE` | 默认 `https://kubernetes.default.svc` | 后两项必填 | 区域 Application 名 `tcgp-region-<REGION_CODE>` |
| `TCGP_DOMAIN` / `DATA_PLANE_URL` / `INTERNAL_CONTROL_PLANE_URL` | `TCGP_DOMAIN`、`DATA_PLANE_URL`（HTTPS 区域入口）必填 | `TCGP_DOMAIN`、`INTERNAL_CONTROL_PLANE_URL=https://<host>:8443` 必填 | 两个方向独立可达；禁止 `*.svc`/ClusterIP/内部名 |
| `CENTER_ALLOWED_REGION_CIDR` | D/E 拆分必填；A/B/C 可选（中心放行 8443/TCP） | 不适用 | 按实际区域网段收敛，禁止 `0.0.0.0/0` |
| `KAFKA_SECURITY_PROTOCOL` / `KAFKA_SASL_MECHANISM` / `KAFKA_SASL_USERNAME` | 中心不适用 | 生产/拆分区域必填 `SASL_SSL`/`SCRAM-SHA-256\|512`/用户名 | CA/口令仅 Secret（K8s 键 `KAFKA_TLS_CA_PEM`/`KAFKA_SASL_PASSWORD`；D 文件 `kafka_tls_ca`/`kafka_sasl_password`） |
| `CONTROL_PLANE_DB_URL` / `CONTROL_PLANE_FLYWAY_*` | 中心必填（URL） | 不适用 | 中心库/角色独立；迁移 `tcgp_migrate`、应用 `tcgp_app` |
| `REGION_ID` / `TENANT_ID` / `REGION_POSTGRES_DSN` / `REGION_FLYWAY_URL` / `KAFKA_BROKERS` | 不适用 | 区域必填 | 每区独立 `REGION_ID`/库/Kafka；DSN 不含口令，`sslmode=require/verify-full` 禁止 `disable` |
| `AUTH_OIDC_*` | 必填（生产启用 OIDC） | 不适用 | 关闭测试身份头；回调域名与中心入口一致 |
| `L3_KMS_PROVIDER` / `L3_KMS_KEY_ID` / `L3_HMAC_TENANT_KEY_ID` / `L3_VAULT_ADDR` / `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | 不适用 | 必填 | Vault Transit 区域 L3 密钥与租户 HMAC 主密钥；禁止 fake KMS |
| `DEVICE_CIDR` / `SYSLOG_TLS_PORT` / `NAMESPACE` / `ARGOCD_NAMESPACE` / `INGRESS_CLASS` / `CLUSTER_ISSUER` | 后四项可选 | `DEVICE_CIDR` 必填 | `DEVICE_CIDR` 禁止 `0.0.0.0/0` |
| `TCGP_SECRETS_DIR` / `VERIFY_BEARER_TOKEN_FILE` / `VERIFY_COOKIE_FILE` / `TLS_CA_FILE` / `BACKUP_DIR` | 可选 | 可选 | `--apply-secrets` 源目录与只读验证引用；不进入报告/日志 |

- **profile 生成与查看**：中心/区域分别使用独立 profile：`deploy/profiles/` 中 `K8S-CENTER.env.example`/`K8S-REGION.env.example`（A/B/C）或 `D-CENTER/D-REGION`、`E-CENTER/E-REGION`（D/E）；多区域每区独立 `region-<REGION_CODE>.env`。用 `--topology <形态> --role center|region --init-profile <路径>` 生成模板，用 `--explain` 查看全部参数（事实源 `deploy/params/topology-params.json`）。
- **多区域独立项**：每区独立 `REGION_CODE`、`REGION_ID`、`REGION_KUBE_CONTEXT`、`REGION_CLUSTER_API_SERVER`、区域 PostgreSQL/Kafka/Vault key/Syslog TLS/API Key（绑定对应租户/区域）与 Application 名 `tcgp-region-<REGION_CODE>`；区域 profile 不得覆盖中心共享参数。
- **预检与顺序**：中心先部署并保留报告，再部署区域；`--dry-run` 分别对中心/区域执行（错误角色/混用参数在预检阶段退出码 2 且不产生变更）。`--apply-secrets` 必须按中心/区域上下文分别执行（或使用 External Secrets/预创建 Secret），禁止用同一默认口令覆盖多集群不同 Secret。

**标准部署顺序与跨平面验证**

1. **准备跨域网络/证书/Secret**：配置中心内部 mTLS 8443 透传与 `CENTER_ALLOWED_REGION_CIDR`；配置区域 `DATA_PLANE_URL` 区域 HTTPS 入口与 `INTERNAL_CONTROL_PLANE_URL` 中心 8443；准备区域 Kafka TLS/SASL 与两端独立 Secret/规则；核对 NTP/DNS/证书 SAN/EKU。
2. **部署中心**：执行中心 `--dry-run` → `--stage all [--apply-secrets]`，确认中心迁移成功、控制面/门户 Ready、内部 mTLS 8443 可 TLS 握手。此时区域尚未部署：D 中心 `network.cross_plane.center_to_region` 可能为 `SKIP/MANUAL`（连接不可达），A/B/C/E 的跨平面可达性在区域部署后由目标网络验证补证；若出现 `FAIL` 先按 remediation 修复配置，区域上线后必须复跑至通过。
3. **部署区域**：执行区域 `--dry-run` → `--stage all [--apply-secrets]`，确认区域迁移成功、数据面/区域入口 Ready、Syslog TLS 6514 可达、Kafka TLS/SASL 配置通过。
4. **跨平面验证与归档**：按下表执行并保存 `verify-report.json`/`access.txt`/`deploy.log`。

| 验证面 | 检查内容/命令 | 预期与异常处理 |
|---|---|---|
| 中心→区域 | 在中心/受控网络执行 `curl -fsS https://<region-data-host>/api/v1/health`（或按中心 `DATA_PLANE_URL`/CA 路径） | 200/UP；失败查 `DATA_PLANE_URL` HTTPS、DNS/Ingress/TLS、中心出口与区域 data-plane 健康；禁止 `*.svc`/ClusterIP |
| 区域→中心内部 mTLS | 区域侧用挂载的 CA/客户端证书 + `X-Api-Key`（经 Secret/临时文件读取，不写命令行明文/日志）访问 `INTERNAL_CONTROL_PLANE_URL` 只读健康/对账接口 | TLS 握手与 API 认证成功；401/OFFLINE 依次查 URL、TLS 透传 LB、证书 SAN/EKU/有效期、API Key 绑定/有效期、`CENTER_ALLOWED_REGION_CIDR` 与 8443 防火墙 |
| 区域→中心 Kafka | 区域侧验证 Kafka 9093 TLS/SASL（`SASL_SSL` + CA/凭据 Secret）及 Outbox/消费积压指标 | 无积压/错误率正常；`security.kafka_tls_sasl` 必须 PASS；禁止回退明文 9092 |
| 平台对账与审计 | 门户 `/autonomy` 状态、只读 `rules:diff`、审计链/根哈希锚定上报（按 §4.5 提供只读凭证或人工命令） | 区域 `ONLINE`、规则一致、锚定连续；区域断网时 `OFFLINE/OUT_OF_SYNC` 属自治设计，恢复后对账确认 |
| 自动化报告 | `bash scripts/release/verify-deployment.sh --topology <形态> --role <center\|region\|all> --profile <profile> [--mode <gitops\|helm\|compose>] [--render-dir <渲染目录>]`（或分别对中心/区域 profile 执行） | `FAIL=0`；中心→区域/区域→中心自动化检查仅 D 拆分提供 `network.cross_plane.*`，E/A/B/C 由 `tls.region-data-plane`/`security.internal_mtls.route` + 目标网络人工验证补证；`SKIP/MANUAL` 按 remediation/manualGates 保存报告 |

#### 4.3.2 形态 D：Compose 跨主机分布式部署

**适用与边界**

- 适用：无 K8s 的单区域小规模分布式试点；中心主机运行 `docker-compose.prod-center.yml`（`migrate-control`/`control-plane`/`frontend`/门户 TLS `gateway`，发布内部 mTLS 8443 宿主机映射），区域主机运行 `docker-compose.prod-region.yml`（`migrate-region`/`data-plane`/区域 HTTPS `gateway`，发布 Syslog TLS 6514）。
- 边界：中心/区域必须使用独立外部 PostgreSQL 与 Kafka、独立 Vault key/Secret/证书/备份路径；D 拆分仍为单区域、每平面单主机、无 HA；需要 HA/多区域改选 A/B/C（§4.3.7）；`--role all` 集中模式仍见 §4.2.1。

**拓扑与端口**

| 平面/组件 | 部署主机 | 端口/暴露 | 关键约束 |
|---|---|---|---|
| 中心 `control-plane`/`frontend`/`gateway` | 中心主机 Compose | 门户 `80/443`；内部 mTLS `INTERNAL_MTLS_BIND:INTERNAL_MTLS_PORT`（建议 `0.0.0.0:8443`，防火墙仅放行 `CENTER_ALLOWED_REGION_CIDR`） | 不映射控制面 8080；内部 mTLS 必须端到端 TLS 透传 |
| 区域 `data-plane`/`gateway` | 区域主机 Compose | 区域 HTTPS 入口 `443`（`REGION_DATA_HOST` 证书）；Syslog TLS `6514`（仅 TLS） | `INTERNAL_CONTROL_PLANE_URL` 指向中心 8443；区域网关不暴露 8081 |
| 中心/区域 PostgreSQL 16、Kafka 3.7 | 各自独立主机/中间件 | 私网可达；数据库启用 TLS，Kafka 仅 9093 TLS/SASL | 中心/区域库账号、口令、Kafka 凭据独立；禁止中心直连区域 5432 |
| 跨域链路 | 中心↔区域 | 中心→区域 `DATA_PLANE_URL` HTTPS 443；区域→中心 mTLS 8443；区域→中心 Kafka 9093 SASL_SSL | 只允许上述受控通道；禁止 `*.svc`/`data-plane`/`kafka` 单机内部名与明文 9092 |

**准备条件与自检**

| 条件 | 中心主机 | 区域主机 | 自检方式 |
|---|---|---|---|
| 主机/工具 | Linux + Docker Compose v2 + `python3`；固定 IP/DNS/NTP | 同左 | `docker version`/`docker compose version`/`python3 --version` |
| 独立中间件 | 中心 PostgreSQL 16（`tcgp_control`）、中心 Kafka（如区域需跨域 Kafka） | 区域 PostgreSQL 16（`tcgp_data`）、区域 Kafka 9093 SASL_SSL | 预检结构；连通性/高可用/权限现场确认 |
| Secret 目录 | `db_app_password`、`db_migrate_password`、`oidc_client_secret`、`tls_cert/key`、`internal_mtls_ca`、`internal_control_plane_cert/key`（目录 0700/文件 0644） | `db_app_password`、`db_migrate_password`、`tls_cert/key`（`REGION_DATA_HOST` 证书）、`syslog_tls_cert/key`、`vault_token`、`detection_identity_pepper`、`internal_mtls_ca`、`internal_data_plane_cert/key`、`control_plane_api_key`、`kafka_tls_ca`、`kafka_sasl_password` | `--dry-run` 的 `security.secret_files`/`validate-compose-prod.sh`；禁止中心/区域共用目录或凭据 |
| 身份与密钥 | 企业 OIDC；`control_plane_api_key` 已通过中心库签发（区域文件与之匹配） | Vault Transit 区域/租户 key；API Key 绑定租户/区域/角色且未过期未吊销；内部客户端证书 EKU=`clientAuth` | 预检格式 + 现场确认 OIDC/Vault/API Key |
| 域名/证书/网络 | 中心域名/内部入口 SAN 正确；`CENTER_ALLOWED_REGION_CIDR` 仅放行区域源网段 8443 | `REGION_DATA_HOST` 证书 SAN 正确；`DEVICE_CIDR` 禁止 `0.0.0.0/0`；`INTERNAL_CONTROL_PLANE_URL` 为 HTTPS 8443 | 预检 + 目标网络 `curl`/TLS 握手 |
| 备份/风险接受 | 中心独立加密备份；ADR-0010/ADR-0019 风险接受 | 区域独立加密备份；区域风险接受 | 人工记录 |

**参数与 profile**

- D 拆分使用独立 profile 示例 `deploy/profiles/D-CENTER.env.example`、`deploy/profiles/D-REGION.env.example`；完整参数以 `--topology D --role center|region --explain` 与 `deploy/params/topology-params.json` 为准。生成模板：

```bash
# 中心主机
bash scripts/release/tcgp-deploy.sh --topology D --role center --init-profile /etc/tcgp/center.env
chmod 600 /etc/tcgp/center.env
# 区域主机
bash scripts/release/tcgp-deploy.sh --topology D --role region --init-profile /etc/tcgp/region.env
chmod 600 /etc/tcgp/region.env
```

| 参数 | 适用角色 | 含义/要求 | 示例/落点 |
|---|---|---|---|
| `TCGP_DOMAIN` / `HTTP_PORT` / `HTTPS_PORT` | 中心 | 门户域名与网关端口 | `tcgp.internal`、`80/443` → `compose.env` |
| `DATA_PLANE_URL` | 中心 | 中心→区域 HTTPS 入口；禁止 `http://`/`*.svc`/ClusterIP/`data-plane` | `https://region-data.internal` → `control-plane.env` |
| `CENTER_ALLOWED_REGION_CIDR` | 中心 | 放行区域来源网段访问中心 8443/TCP；禁止 `0.0.0.0/0` | `10.20.0.0/24` → 防火墙/NetworkPolicy |
| `INTERNAL_MTLS_BIND` / `INTERNAL_MTLS_PORT` | 中心 | 中心内部 mTLS 宿主绑定地址/端口（TLS 透传） | `0.0.0.0`、`8443` → `compose.env` |
| `CONTROL_PLANE_DB_URL` / `CONTROL_PLANE_FLYWAY_URL` / `CONTROL_PLANE_DB_USERNAME` / `CONTROL_PLANE_FLYWAY_USER` | 中心 | 中心外部 PostgreSQL 连接串（TLS 必填，禁止 `sslmode=disable`；口令由 `db_*_password` Secret 注入） | `jdbc:postgresql://<中心库>:5432/tcgp_control?sslmode=require` → `control-plane.env`/迁移 |
| `AUTH_OIDC_*` / `L3_*` | 中心/区域 | 中心 OIDC；区域 Vault Transit 与 HMAC 密钥标识 | 见 §4.1.3；`control-plane.env`/`data-plane.env` |
| `REGION_ID` / `TENANT_ID` / `REGION_DATA_HOST` | 区域 | 区域/租户 UUID；区域 HTTPS 入口域名 | `region-data.internal` → `data-plane.env`/网关 |
| `INTERNAL_CONTROL_PLANE_URL` | 区域 | 区域→中心内部 mTLS 入口；必须 HTTPS + 8443 | `https://control-plane-mtls.internal:8443` → `data-plane.env` |
| `DEVICE_CIDR` / `SYSLOG_TLS_BIND` / `SYSLOG_TLS_PORT` | 区域 | 设备网段、Syslog TLS 绑定与端口（仅 TLS） | `192.0.2.0/24`、`0.0.0.0`、`6514` → 区域网关/防火墙 |
| `REGION_POSTGRES_DSN` / `REGION_FLYWAY_URL` / `REGION_FLYWAY_USER` | 区域 | 区域外部 PostgreSQL（TLS，禁止 `postgres` 内部名/`sslmode=disable`） | `postgres://tcgp_app@<区域库>:5432/tcgp_data?sslmode=require` → `data-plane.env`/迁移 |
| `KAFKA_BROKERS` / `KAFKA_SECURITY_PROTOCOL` / `KAFKA_SASL_MECHANISM` / `KAFKA_SASL_USERNAME` | 区域 | 区域 Kafka 地址与安全配置；拆分强制 `SASL_SSL` + SCRAM + 用户名 | `kafka-center.internal:9093`、`SASL_SSL`、`SCRAM-SHA-256`、`tcgp-data-plane` → `data-plane.env` |
| `L3_KMS_PROVIDER` / `L3_KMS_KEY_ID` / `L3_HMAC_TENANT_KEY_ID` / `L3_VAULT_ADDR` / `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | 区域 | Vault Transit 外部密钥与租户 HMAC 主密钥；禁止 fake KMS | 见 §4.1.3 → `data-plane.env` |
| `LISTS_ENABLED` / `AUTONOMY_ENABLED` / `DATASOURCE_ENABLED` / `AUDIT_ARCHIVE_ENABLED` | 区域 | 门户功能开关（关闭时对应接口 404） | `true` → `data-plane.env` |

**部署命令**

```bash
# 1) 中心主机：只读预检 → 中心部署验证（先中心）
bash scripts/release/tcgp-deploy.sh --topology D --role center \
  --profile /etc/tcgp/center.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology D --role center \
  --profile /etc/tcgp/center.env --stage all

# 2) 区域主机：只读预检 → 区域部署验证（后区域；独立 profile/Secret/规则）
bash scripts/release/tcgp-deploy.sh --topology D --role region \
  --profile /etc/tcgp/region.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology D --role region \
  --profile /etc/tcgp/region.env --stage all
```

- 预检门禁：中心拒绝 `DATA_PLANE_URL` 非 HTTPS/含 `*.svc`/ClusterIP/`data-plane`、缺 `CENTER_ALLOWED_REGION_CIDR`；区域拒绝 `INTERNAL_CONTROL_PLANE_URL` 非 HTTPS/非 8443/内部主机名、`REGION_POSTGRES_DSN` 使用 `postgres`/`sslmode=disable`、`KAFKA_SECURITY_PROTOCOL` 非 `SASL_SSL` 或缺用户名；中心/区域参数混用在预检阶段退出码 2 且不产生变更。
- 预期：中心 `migrate-control` 成功、`control-plane/frontend/gateway` running、内部 mTLS 8443 可从区域主机 TLS 握手；区域 `migrate-region` 成功、`data-plane/gateway` running、区域 HTTPS `/api/v1/health` 200、Syslog TLS 6514 可达；保留两端 `verify-report.json`/`access.txt`/`deploy.log`。

**自动验证**

```bash
bash scripts/release/verify-deployment.sh --topology D --role center \
  --profile /etc/tcgp/center.env --render-dir /etc/tcgp
bash scripts/release/verify-deployment.sh --topology D --role region \
  --profile /etc/tcgp/region.env --render-dir /etc/tcgp
```

| 检查 ID | 内容 |
|---|---|
| `deploy.compose.services` / `deploy.migrations` | 按角色检查期望服务（center：control-plane/frontend/gateway；region：data-plane/gateway）；外部 PostgreSQL 迁移标记 `SKIP`+`manual.migrations.*` 补证 |
| `health.gateway` / `health.control-plane` / `health.data-plane` / `health.data-plane.metrics` / `health.frontend` | 角色对应健康与指标检查 |
| `tls.https` / `tls.http_redirect` / `tls.region-data-plane` | 中心 HTTPS/跳转；区域入口证书与 HTTPS |
| `security.secret_files` / `security.internal_mtls` / `security.api_key` / `security.kafka_tls_sasl` | 角色 Secret/证书、内部 mTLS 启用/HTTPS 内部 URL、API Key 前缀；region 必须通过 `SASL_SSL`/CA/口令配置 |
| `network.cross_plane.center_to_region` / `network.cross_plane.region_to_center` | 中心→区域 HTTPS 与区域→中心 8443 mTLS 可达性；执行主机不可达时 `SKIP`+`MANUAL` 命令 |
| `config.production_constraints` / `config.feature_switches` / `security.rules` | 无 demo/测试头/fake KMS/latest/example.com；功能开关；区域规则目录 |
| `verify.audit` / `verify.rules_diff` / `ops.backup.path` / `manual.*` | 认证/备份/容量/风险接受/现场验收待办 |

> 区域尚未部署时，中心侧 `network.cross_plane.center_to_region` 可能为 `SKIP/MANUAL`；区域上线后须复跑中心/区域验证并确认 `network.cross_plane.*` 通过。

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology D --role center --profile /etc/tcgp/center.env --stage access
bash scripts/release/tcgp-deploy.sh --topology D --role region --profile /etc/tcgp/region.env --stage access
```

- 中心门户：`https://<TCGP_DOMAIN>/`；中心内部 mTLS：`https://<中心可达地址>:8443`（仅区域网段 `CENTER_ALLOWED_REGION_CIDR` 可达）。
- 区域数据面入口：`https://<REGION_DATA_HOST>/api/v1/health`；Syslog TLS：`<REGION_DATA_HOST>:<SYSLOG_TLS_PORT>`（默认 6514，仅 TLS）；区域→中心：`INTERNAL_CONTROL_PLANE_URL`。
- 备份恢复：`COMPOSE_ROLE=center|region` 与对应 `COMPOSE_FILE`/`COMPOSE_ENV_FILE` 调用 `backup-compose.sh`/`restore-compose.sh`（center 仅 `tcgp_control`、region 仅 `tcgp_data`；不跨平面访问、不备份 Secret/私钥）；恢复演练为 `MANUAL`，见 §6.6.2。

**升级/回滚与故障边界**

- 升级：中心先、区域后更新 profile digest → `--dry-run` → `--stage all`；数据库仅向前兼容。
- 回滚：各角色 digest 回退并重新 `--stage configure` → `docker compose ... up -d --remove-orphans`；数据库按 §6.6.2 恢复，禁止破坏性 down。
- 常见故障：`401/OFFLINE`（API Key/内部证书/内部 URL）；`DATA_PLANE_URL` 失败（DNS/HTTPS/防火墙/`*.svc`）；Kafka 认证/积压（`SASL_SSL`/CA/口令/9093/ACL）；预检退出码 2（参数混用/非 HTTPS/缺 CIDR/`sslmode=disable`/Kafka 非 SASL_SSL）；证书/Secret 混用/权限；DNS/NTP 不一致。排查顺序与 §4.3.7 一致，禁止关闭校验或回退明文。

#### 4.3.3 形态 E：双单节点 K3s 分布式部署

**适用与边界**

- 适用：两个独立单节点 K3s 1.26+ 上下文；中心上下文部署 `tcgp-control-plane`/`tcgp-frontend` 并以 `internalMtls.hostPort: 8443`（或私网 L4/TLS 透传）暴露内部 mTLS；区域上下文部署 `tcgp-data-plane`，配置区域 Ingress HTTPS（`REGION_DATA_HOST`）、Syslog TLS 6514 与 `DEVICE_CIDR`。
- 边界：中心/区域使用独立 PostgreSQL/Kafka/Vault/Secret/上下文；E 拆分仍为单区域/每平面单节点无 HA；禁止用终止 TLS 普通 Ingress 转发内部 mTLS；HA/多区域按 A/B/C（§4.3.7）。

**拓扑与端口**

| 平面/组件 | 部署上下文 | 端口/暴露 | 关键约束 |
|---|---|---|---|
| 中心 `tcgp-control-plane`/`tcgp-frontend` | 中心单节点 K3s 上下文（`CENTER_KUBE_CONTEXT`）；中心命名空间 | 门户 Ingress 443；内部 mTLS 8443 通过 `internalMtls.hostPort`（TLS 透传）暴露 | Service `internal-mtls` 8443；NetworkPolicy 仅放行 `CENTER_ALLOWED_REGION_CIDR` |
| 区域 `tcgp-data-plane`（可选 `algorithm`） | 区域单节点 K3s 上下文（`REGION_KUBE_CONTEXT`） | 区域 Ingress HTTPS 443；Syslog TLS 6514 按 `DEVICE_CIDR` 放行；集群内 8081 不对外 | 区域独立 PostgreSQL/Kafka；Kafka 强制 SASL_SSL |
| 跨域链路 | 中心↔区域主机 | 区域→中心 `INTERNAL_CONTROL_PLANE_URL=https://<中心>:8443`；中心→区域 `DATA_PLANE_URL=https://<region-data-host>` | 禁止终止 TLS 普通 Ingress、`*.svc`/ClusterIP、明文 9092/9094 |

**准备条件与自检**

| 条件 | 中心节点/上下文 | 区域节点/上下文 | 自检方式 |
|---|---|---|---|
| 集群 | 单节点 K3s 1.26+；IngressClass/ClusterIssuer；目标 namespace（默认 `tcgp`） | 同左；区域 Ingress 与 NetworkPolicy | `kubectl config get-contexts`；`--dry-run`/`preflight-k3s-single.sh` |
| 外部中间件 | 中心 PostgreSQL 16（`tcgp_control`）、中心 Kafka/可选 Redis | 区域 PostgreSQL 16（`tcgp_data`）、区域 Kafka 3.7（或跨域中心 Kafka） | 配置预检 + 现场连通性/权限/备份确认 |
| Secret/ConfigMap | `tcgp-control-plane-secrets`、`tcgp-control-plane-db-migrations`、`tcgp-control-plane-internal-mtls`、`tcgp-db-backup` | `tcgp-data-plane-secrets`（含 Kafka CA/口令）、`tcgp-region-db-migrations`、`tcgp-data-plane-internal-mtls`、`tcgp-region-syslog-tls`、`tcgp-db-backup`、规则 ConfigMap `tcgp-region-rules` | `--apply-secrets` 或 External Secrets；预检查键名不读值 |
| 身份/证书/API Key | OIDC、内部 mTLS 服务端证书（SAN 含中心内部入口）、`control_plane_api_key` 中心侧登记 | 区域内部 mTLS 客户端证书（EKU clientAuth）、`control_plane_api_key` 匹配中心库、Vault Transit、Syslog TLS 证书 | 预检格式 + 现场确认绑定/有效期 |
| 域名/网络/备份 | `TCGP_DOMAIN`、`DATA_PLANE_URL`、`CENTER_ALLOWED_REGION_CIDR`、NTP/备份 | `REGION_DATA_HOST`、`INTERNAL_CONTROL_PLANE_URL`、`DEVICE_CIDR`、NTP/备份 | 预检 + 目标网络 TLS/mTLS 握手；ADR-0010/0019 风险接受 |

**参数与 profile**

- 示例 profile：`deploy/profiles/E-CENTER.env.example`、`deploy/profiles/E-REGION.env.example`；完整参数以 `--topology E --role center|region --explain` 与 `deploy/params/topology-params.json` 为准。生成模板：

```bash
# 中心节点/上下文
bash scripts/release/tcgp-deploy.sh --topology E --role center --init-profile /etc/tcgp/center.env
chmod 600 /etc/tcgp/center.env
# 区域节点/上下文
bash scripts/release/tcgp-deploy.sh --topology E --role region --init-profile /etc/tcgp/region.env
chmod 600 /etc/tcgp/region.env
```

参数差异（公共参数见 §4.2.2/§4.1.3）：

| 参数 | 适用角色 | 含义/要求 | 示例/落点 |
|---|---|---|---|
| `KUBE_CONTEXT` / `NAMESPACE` | 中心/区域 | 各自单节点 K3s 上下文与命名空间（多区域区域各自独立） | `center-k3s`/`region-k3s`、`tcgp` → `kubectl/helm` |
| `TCGP_DOMAIN` / `DATA_PLANE_URL` / `CENTER_ALLOWED_REGION_CIDR` | 中心 | 门户域名、区域 HTTPS 入口、放行区域来源 8443 的 CIDR | `https://region-data.internal`、`10.20.0.0/24` → 中心 values/NetworkPolicy |
| `REGION_DATA_HOST` / `INTERNAL_CONTROL_PLANE_URL` / `DEVICE_CIDR` | 区域 | 区域 Ingress 域名、中心内部 mTLS 8443 地址、设备网段 | `region-data.internal`、`https://<中心>:8443`、`192.0.2.0/24` → 区域 values、`internalMtls.controlPlaneURL`、NetworkPolicy |
| `REGION_POSTGRES_DSN` / `REGION_FLYWAY_URL` / `KAFKA_BROKERS` / `KAFKA_SECURITY_PROTOCOL` / `KAFKA_SASL_MECHANISM` / `KAFKA_SASL_USERNAME` | 区域 | 区域库/Kafka；生产强制 `SASL_SSL`/SCRAM 与用户名 | `tcgp-data-plane`、`SCRAM-SHA-256` → 区域 values + Secret `KAFKA_TLS_CA_PEM`/`KAFKA_SASL_PASSWORD` |
| `L3_KMS_PROVIDER` / `L3_KMS_KEY_ID` / `L3_HMAC_TENANT_KEY_ID` / `L3_VAULT_ADDR` / `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | 区域 | Vault Transit 区域/租户密钥（禁止 fake KMS） | 见 §4.1.3 → 区域 values |
| `DEPLOY_ALGORITHM` / `ALGORITHM_DIGEST` / `ALGORITHM_PVC_NAME` | 区域 | 可选算法服务及签名密钥 `behavior_signing_key`（开启时后两项必填） | 默认 `false` → Helm/Application |

**部署命令**

```bash
# 1) 中心节点/上下文：只读预检 → 中心部署验证（先中心）
bash scripts/release/tcgp-deploy.sh --topology E --role center \
  --profile /etc/tcgp/center.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology E --role center \
  --profile /etc/tcgp/center.env --stage all --apply-secrets

# 2) 区域节点/上下文：只读预检 → 区域部署验证（后区域）
bash scripts/release/tcgp-deploy.sh --topology E --role region \
  --profile /etc/tcgp/region.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology E --role region \
  --profile /etc/tcgp/region.env --stage all --apply-secrets
```

- 预期：中心 `tcgp-control-plane`/`tcgp-frontend` Ready、`internal-mtls:8443` Service 与节点 hostPort 8443 可从区域节点 TLS 握手（TLS 透传，禁止终止 TLS 普通 Ingress），NetworkPolicy 仅放行 `CENTER_ALLOWED_REGION_CIDR`；区域 `tcgp-data-plane` Ready、区域 Ingress HTTPS `/api/v1/health` 200、Syslog TLS 6514 按 `DEVICE_CIDR` 放行、`tcgp-region-rules` ConfigMap 与区域 Secret 键齐全（含 Kafka CA/口令）。

**自动验证**

```bash
# 复核既有部署时追加 --render-dir，路径按部署阶段渲染目录替换（示例为 /etc/tcgp）
bash scripts/release/verify-deployment.sh --topology E --role center \
  --profile /etc/tcgp/center.env --render-dir /etc/tcgp
bash scripts/release/verify-deployment.sh --topology E --role region \
  --profile /etc/tcgp/region.env --render-dir /etc/tcgp
```

| 检查 ID | 内容 |
|---|---|
| `deploy.rollout.<role>.*` / `deploy.image.<role>.*` / `deploy.migrations.<role>.*` | 中心控制面/门户、区域数据面 Ready；迁移成功；镜像固定 `@sha256:` |
| `health.<role>.*` / `tls.https` / `tls.http_redirect` / `tls.region-data-plane` | 经 API Server Service proxy 健康；中心 HTTPS/跳转；区域入口 HTTPS |
| `security.secrets.<role>.*` / `security.internal_mtls` / `security.internal_mtls.route`（region）/ `security.api_key` / `security.kafka_tls_sasl` / `security.rules` | 角色 Secret 键、内部 mTLS 与路由、API Key 前缀、区域 Kafka `SASL_SSL` 配置、规则 ConfigMap |
| 跨平面可达性（人工/目标网络） | E/A/B/C 不提供 D 专属 `network.cross_plane.*` 自动化检查；由 `tls.region-data-plane`、`security.internal_mtls.route` 与目标网络执行 §4.3.1 跨平面验证表补证（`MANUAL`），结果记入报告/验收证据 |
| `config.production_constraints` / `config.feature_switches` / `verify.audit` / `verify.rules_diff` / `ops.backup.path` / `manual.*` | 生产约束/功能开关；无凭证为 `MANUAL`；现场验收待办 |

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology E --role center --profile /etc/tcgp/center.env --stage access
bash scripts/release/tcgp-deploy.sh --topology E --role region --profile /etc/tcgp/region.env --stage access
```

- 中心门户：`https://<TCGP_DOMAIN>/`；中心内部 mTLS：`https://<中心节点地址>:8443`（hostPort，仅放行 `CENTER_ALLOWED_REGION_CIDR`）。
- 区域数据面：`https://<REGION_DATA_HOST>/api/v1/health`；Syslog TLS：`<REGION_DATA_HOST>:<SYSLOG_TLS_PORT>`（默认 6514）；区域→中心：`INTERNAL_CONTROL_PLANE_URL`。
- 备份恢复：按角色上下文使用 `backup-k3s-single.sh`/`restore-k3s-single.sh`（不跨平面；恢复演练 `MANUAL`），见 §6.6.3。

**升级/回滚与故障边界**

- 升级：中心先、区域后更新 profile digest → `--dry-run` → `--stage all --apply-secrets`（仅向前迁移；迁移 Job 失败阻断发布）。
- 回滚：按角色 `helm rollback` 或回退 digest 后重新部署；数据库必要时按 §6.6 恢复。
- 常见问题：中心 `internalMtls.hostPort` 未放行/被防火墙拦截（区域 401/OFFLINE）；区域 `INTERNAL_CONTROL_PLANE_URL` 非 HTTPS/非 8443 或使用 `*.svc`；Kafka CA/口令 Secret 缺失（fail-closed）；证书 SAN/EKU 错误；`CENTER_ALLOWED_REGION_CIDR`/`DEVICE_CIDR` 非法；外部 TLS 未就绪按 `SKIP`+`MANUAL` 补证。E 拆分仍为单区域单节点每平面，不承诺 HA。

#### 4.3.4 形态 A：全托管 K8s 分布式部署

**适用与边界**

- 适用：中心与区域均部署在公有云托管 K8s（1.26+，跨可用区）；托管 PostgreSQL 16 主备、Kafka 3.7（3 broker）、Redis 7 HA、云 LB/Ingress 与托管证书、云/企业镜像仓库与 Argo CD、External Secrets + 云 KMS。
- 边界：生产默认分布式；支持中心 HA 与单中心+多区域/中大规模；同集群共置不属于官方生产分布式承诺；目标环境仍需 Go/No-Go、备份恢复、容量/SLO 与 M6 现场验收。

**拓扑与端口**

| 平面 | 部署内容 | 关键入口/通道 |
|---|---|---|
| 中心集群 | `tcgp-center` Application：control-plane（3 副本/HPA/PDB）、frontend（2 副本/HPA/PDB）、控制面迁移 Job、中心 PostgreSQL/Kafka/Redis（托管） | 门户 HTTPS 443；中心 internal-mtls Service 8443 经私网 LB/TLS 透传暴露给区域 |
| 区域集群（每区独立） | `tcgp-region-<REGION_CODE>`：data-plane（2 副本/HPA/PDB）、可选 algorithm、区域迁移 Job、区域 PostgreSQL/Kafka/Redis | 区域入口 HTTPS 443；Syslog TLS 6514（按 `DEVICE_CIDR` NetworkPolicy）；区域→中心内部 mTLS 8443；区域→中心 Kafka 9093 SASL_SSL |

**准备条件与自检**

| 条件 | A 形态差异要求 | 自检方式 |
|---|---|---|
| 中心/区域 K8s | 两套托管 K8s 1.26+（中心跨 AZ）；`CENTER_KUBE_CONTEXT`/`REGION_KUBE_CONTEXT`/`ARGO_KUBE_CONTEXT`；Argo CD CRD 与 `tcgp` AppProject；namespace 预先存在；IngressClass/ClusterIssuer | `kubectl config get-contexts`；`--dry-run`；`preflight-production.sh` 目标只读预检 |
| 云中间件与网络 | 托管 PostgreSQL 16（中心/区域独立库/账号）、Kafka 3.7（3 broker/RF=3/min ISR=2，TLS/SASL）、Redis 7 HA、云 LB/私网连接、DNS/证书、NTP | 配置预检 + 目标云控制台/网络连通性确认 |
| 制品与 GitOps | 四个 digest 来自 `release-digests.txt`；`RELEASE_COMMIT_SHA`/`REPO_URL`；云 registry 与 Argo CD 访问；Argo CD 已注册区域集群 API Server | 预检自动校验 digest/占位/提交 SHA |
| Secret/身份 | 中心/区域独立 Secret（可由 `--apply-secrets` 或 External Secrets/云 KMS 注入；L3 KMS 仍为 Vault Transit）；OIDC、内部 mTLS、`control_plane_api_key`、Vault Transit 区域 key | 预检验键名/格式（不读值）；现场确认 Secret 管理/IdP/Vault |
| 跨域/验收 | 中心 LB 仅放行区域网段 8443/TCP（`CENTER_ALLOWED_REGION_CIDR`）；区域 `INTERNAL_CONTROL_PLANE_URL` HTTPS 8443；`DATA_PLANE_URL` HTTPS 区域入口；完成 Go/No-Go/M6 验收 | 预检 + 目标网络验证；人工归档 |

**参数与 profile**

- 示例 profile：`deploy/profiles/K8S-CENTER.env.example` 与 `K8S-REGION.env.example`（复制后设置 `TOPOLOGY=A`）；完整参数以 `--topology A --role center|region|all --explain` 为准。
- 生成模板：

```bash
bash scripts/release/tcgp-deploy.sh --topology A --role center --init-profile /etc/tcgp/center.env
bash scripts/release/tcgp-deploy.sh --topology A --role region --init-profile /etc/tcgp/region.env
chmod 600 /etc/tcgp/center.env /etc/tcgp/region.env
```

公共参数见 §4.3.1；A 形态重点：`CENTER_CLUSTER_API_SERVER`（托管中心集群 API）、`REGION_CLUSTER_API_SERVER`（托管区域集群 API）、`ARGO_KUBE_CONTEXT`、云 LB/Ingress 与托管中间件连接串、External Secrets/`--apply-secrets` 源目录、`CENTER_ALLOWED_REGION_CIDR`、`DEVICE_CIDR`。

**部署命令**

```bash
# 中心（先中心）：只读预检 → GitOps（默认）部署 + Secret 注入 + 自动验证
bash scripts/release/tcgp-deploy.sh --topology A --role center \
  --profile /etc/tcgp/center.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology A --role center \
  --profile /etc/tcgp/center.env --stage all --apply-secrets

# 区域（后区域，每区独立 profile）
bash scripts/release/tcgp-deploy.sh --topology A --role region \
  --profile /etc/tcgp/region-<REGION_CODE>.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology A --role region \
  --profile /etc/tcgp/region-<REGION_CODE>.env --stage all --apply-secrets
```

- 默认 GitOps：生成并应用 `tcgp-center`/`tcgp-region-<REGION_CODE>` Application（`prune=false`/`selfHeal=true`，固定提交 SHA 与 digest），等待 `Synced/Healthy`；显式 `--mode helm` 可使用 Helm 同源参数部署。`--role all` 仅在 profile 同时包含中心/区域参数与双上下文时使用。

**自动验证**

```bash
bash scripts/release/verify-deployment.sh --topology A --role all \
  --profile /etc/tcgp/all.env --mode gitops
```

- 也可分别执行 `--role center --profile /etc/tcgp/center.env` 与 `--role region --profile /etc/tcgp/region-<REGION_CODE>.env`（`--mode` 按实际 GitOps/Helm 指定）。

| 检查 ID | 内容 |
|---|---|
| `deploy.rollout.<role>.*` / `deploy.image.<role>.*` / `deploy.migrations.<role>.*` | 中心 control-plane/frontend、区域 data-plane rollout Ready；镜像固定 `@sha256:`；迁移 Job 成功 |
| `deploy.argocd.<app>` | `tcgp-center`、`tcgp-region-<REGION_CODE>` Synced/Healthy |
| `health.<role>.*` / `tls.https` / `tls.http_redirect` / `tls.region-data-plane` | API Server Service proxy 健康、门户 HTTPS/301、区域入口 HTTPS（不可达 `SKIP`+`MANUAL`） |
| `security.secrets.<role>.*` / `security.internal_mtls` / `security.internal_mtls.route`（region）/ `security.api_key` / `security.kafka_tls_sasl` | 各角色 Secret 键、控制面 internal-mtls Service、区域内部控制面 URL 路由、API Key、区域 Kafka `SASL_SSL` 配置 |
| `config.production_constraints` / `config.feature_switches` / `verify.audit` / `verify.rules_diff` / `ops.backup.path` / `manual.*` | 生产约束/开关；无凭证或现场项 `MANUAL`；目标验收待办 |

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology A --role center --profile /etc/tcgp/center.env --stage access
bash scripts/release/tcgp-deploy.sh --topology A --role region --profile /etc/tcgp/region-<REGION_CODE>.env --stage access
```

- 门户：`https://<TCGP_DOMAIN>/`（OIDC）；Argo CD：`ARGOCD_NAMESPACE`（默认 `argocd`）中 `tcgp-center` 与 `tcgp-region-<REGION_CODE>`。
- 诊断（集群内，不对外暴露）：`kubectl --context <上下文> -n <NAMESPACE> port-forward svc/tcgp-control-plane 18080:8080`（中心）/ `svc/tcgp-data-plane 18081:8081`（区域）/ `svc/tcgp-frontend 18082:8080`。
- 设备接入：`<TCGP_DOMAIN>:<SYSLOG_TLS_PORT>`（仅 TLS，区域 NetworkPolicy 按 `DEVICE_CIDR`）；内部 mTLS：`INTERNAL_CONTROL_PLANE_URL`（仅区域内部调用，禁止终止 TLS 普通 Ingress）。

**升级/回滚与故障边界**

- 升级：更新 `RELEASE_COMMIT_SHA`/digest → `--dry-run` → 中心先、区域按 5%→25%→100% 分批（`rollout-region.sh`/Argo CD）；观察错误率、P95、处置成功率与对账差异。
- 回滚：Argo CD 回退 Git 清单/Helm revision 到上一不可变 digest；禁止集群内手工改资源；数据库迁移仅向前兼容，必要时按 §6.6 恢复。
- 常见问题：预检失败（缺/非法 digest、占位域名、Secret 键缺失、NetworkPolicy egress 为空、`controlPlaneURL` 非 HTTPS/不可达、Argo CD CRD/Project 缺失）；内部调用 401/OFFLINE（`internalMtls` Secret、证书 SAN/EKU、API Key 绑定、中心 NetworkPolicy 8443）；门户 502/504（frontend `CONTROL_PLANE_URL`、控制面健康、Ingress/OIDC）；迁移失败（`FLYWAY_URL`/账号权限/版本，不手改 `flyway_schema_history`）。

#### 4.3.5 形态 B：全自建/私有云 K8s 分布式部署

**适用与边界**

- 适用：数据不出机房/私有云；中心自建 K8s 1.26+（≥3 节点跨故障域）、自建 PostgreSQL 16 主备 + WAL、Kafka 3.7 3 broker/RF=3、Redis 3 主 3 从/Sentinel；区域自建 K3s/K8s 1–3 节点及区域中间件；自建/企业 registry、cert-manager/内部 CA、Argo CD、External Secrets/Sealed Secrets + Vault、监控/备份存储。
- 边界：生产默认分布式，支持 HA 与多区域；自建中间件/网络/证书/备份需自行验收；同集群共置不属于官方生产分布式承诺。

**拓扑与端口**

| 平面 | 部署内容 | 关键入口/通道 |
|---|---|---|
| 中心集群（≥3 节点） | `tcgp-center`：control-plane/frontend、迁移 Job、中心 PostgreSQL 主备 + WAL、Kafka 3 broker/RF=3、Redis Sentinel；Ingress + cert-manager/内部 CA | 门户 HTTPS 443；内部 mTLS 8443 经私网 LB/TLS 透传/集群互联到 `internal-mtls` Service（禁止终止 TLS 普通 Ingress） |
| 区域集群（1–3 节点，每区独立） | `tcgp-region-<REGION_CODE>`：data-plane、可选 algorithm、迁移 Job、区域 PostgreSQL/Kafka/可选 Redis | 区域入口 HTTPS 443；Syslog TLS 6514；区域→中心内部 mTLS 8443；区域→中心 Kafka 9093 SASL_SSL |

**准备条件与自检**

| 条件 | B 形态差异要求 | 自检方式 |
|---|---|---|
| 中心/区域 K8s | 中心自建 K8s ≥3 节点跨故障域；区域 K3s/K8s 1–3 节点；IngressClass、ClusterIssuer/内部 CA、namespace、Argo CD Project；`CENTER/REGION/ARGO_KUBE_CONTEXT` | `kubectl config get-contexts`；`--dry-run`；`preflight-production.sh` 只读预检 |
| 自建中间件 | 中心/区域独立 PostgreSQL 16 主备+WAL、Kafka 3 broker/RF=3/min ISR=2、Redis HA/Sentinel；数据库 TLS、Kafka `SASL_SSL`；备份/WAL 归档 | 配置预检 + 现场主备/切换/备份/权限确认 |
| 证书/Secret/GitOps | cert-manager/内部 CA 签发入口与内部 mTLS 证书；Sealed Secrets/External Secrets + Vault 注入；固定 digest 与 `RELEASE_COMMIT_SHA`；私有 registry 访问 | 预检校验 digest/占位/Secret 键；现场确认 CA/Sealed/Argo CD 权限 |
| 跨域网络 | 中心与区域专线/防火墙白名单：443/8443/9093 最小集合；`CENTER_ALLOWED_REGION_CIDR` 收敛；DNS/NTP/备份监控可达 | 预检 + 目标网络验证；Go/No-Go 归档 |

**参数与 profile**

- 示例 profile：`deploy/profiles/K8S-CENTER.env.example` 与 `K8S-REGION.env.example`（复制后设置 `TOPOLOGY=B`）；完整参数以 `--topology B --role center|region|all --explain` 为准。
- 生成模板：

```bash
bash scripts/release/tcgp-deploy.sh --topology B --role center --init-profile /etc/tcgp/center.env
bash scripts/release/tcgp-deploy.sh --topology B --role region --init-profile /etc/tcgp/region.env
chmod 600 /etc/tcgp/center.env /etc/tcgp/region.env
```

B 形态重点参数：自建中心/区域 PostgreSQL/Kafka/Redis 连接串（TLS 必填、禁止 `sslmode=disable`）、`CENTER_CLUSTER_API_SERVER`/`REGION_CLUSTER_API_SERVER`/`REGION_KUBE_CONTEXT`、`RELEASE_COMMIT_SHA`/`REPO_URL`/私有 registry、`CENTER_ALLOWED_REGION_CIDR`、`DEVICE_CIDR`、Sealed/External Secrets 引用与备份 `BACKUP_DIR`。公共参数见 §4.3.1。

**部署命令**

```bash
# 中心（先中心）
bash scripts/release/tcgp-deploy.sh --topology B --role center \
  --profile /etc/tcgp/center.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology B --role center \
  --profile /etc/tcgp/center.env --stage all --apply-secrets

# 区域（后区域，每区独立）
bash scripts/release/tcgp-deploy.sh --topology B --role region \
  --profile /etc/tcgp/region-<REGION_CODE>.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology B --role region \
  --profile /etc/tcgp/region-<REGION_CODE>.env --stage all --apply-secrets
```

- 默认 GitOps（Argo CD Application `tcgp-center`/`tcgp-region-<CODE>`）；显式 `--mode helm` 使用 Helm 同源参数；自建中间件/备份/证书需部署前完成；`--apply-secrets` 按角色上下文注入，也可使用 Sealed/External Secrets。

**自动验证**

```bash
bash scripts/release/verify-deployment.sh --topology B --role all \
  --profile /etc/tcgp/all.env --mode gitops
```

- 也可分别执行 `--role center --profile /etc/tcgp/center.env` 与 `--role region --profile /etc/tcgp/region-<REGION_CODE>.env`（`--mode` 按实际 GitOps/Helm 指定）。

检查项与 A 形态一致：`deploy.rollout.*`/`deploy.image.*`/`deploy.migrations.*`、`deploy.argocd.*`、`health.*`、`tls.*`、`security.secrets.*`/`security.internal_mtls`/`security.internal_mtls.route`（region）/`security.api_key`/`security.kafka_tls_sasl`、`config.*`、`verify.audit`/`verify.rules_diff`/`ops.backup.path` 与 `manual.*`（自建 PG 主备/WAL、Kafka 3 broker、Redis Sentinel、跨平面可达性与备份恢复需人工补证）。

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology B --role center --profile /etc/tcgp/center.env --stage access
bash scripts/release/tcgp-deploy.sh --topology B --role region --profile /etc/tcgp/region-<REGION_CODE>.env --stage access
```

- 门户：`https://<TCGP_DOMAIN>/`（OIDC）；Argo CD：`tcgp-center`、`tcgp-region-<REGION_CODE>`。
- 诊断：`kubectl --context <中心/区域上下文> -n <NAMESPACE> port-forward svc/tcgp-control-plane 18080:8080` / `svc/tcgp-data-plane 18081:8081` / `svc/tcgp-frontend 18082:8080`。
- 设备接入：`<TCGP_DOMAIN>:<SYSLOG_TLS_PORT>`（仅 TLS，区域 NetworkPolicy 按 `DEVICE_CIDR`）；内部 mTLS：`INTERNAL_CONTROL_PLANE_URL`。

**升级/回滚与故障边界**

- 升级：更新 digest 与 `RELEASE_COMMIT_SHA` → `--dry-run` → 中心先、区域按 5%→25%→100% 分批；自建中间件升级按各自备份/主备切换流程执行。
- 回滚：Argo CD/Helm 回退到上一不可变 digest；数据库按 §6.6 恢复；禁止手改集群资源或 `flyway_schema_history`。
- 常见问题：自建 PG/Redis/Kafka 主备或 TLS 不可用、SASL 凭据错误（check `security.kafka_tls_sasl`）；WAL 归档/备份不完整（`ops.backup.path`/`manual.backup_restore`）；内部 401/OFFLINE 同 A 形态；Argo CD/私有 registry 拉取失败；NTP/DNS 异常。目标环境需完成容量/SLO/主备切换/备份恢复与 M6 验收。

#### 4.3.6 形态 C：中心托管 + 区域 K3s 分布式部署（推荐）

**适用与边界**

- 适用：推荐的单区域试点及多区域分布式形态；中心托管 K8s（跨 3 AZ）+ 托管 PostgreSQL 16 主备/Kafka 3 broker/Redis 7 HA + 托管入口/证书/备份；区域 K3s 1.26+ 1–3 节点 + 区域 PostgreSQL/Kafka/可选 Redis；跨域私网/专线；支持中心 HA 与多区域，区域数据不出域。
- 边界：区域单节点需完成正式风险接受；同集群共置不属于官方生产分布式承诺；目标环境仍需 Go/No-Go/M6 现场验收。

**拓扑与端口**

| 平面 | 部署内容 | 关键入口/通道 |
|---|---|---|
| 中心集群（托管 K8s） | `tcgp-center`：control-plane/frontend、迁移 Job、托管 PostgreSQL/Kafka/Redis；云 LB/Ingress + 托管证书；Argo CD | 门户 HTTPS 443；中心 internal-mtls Service 8443 经私网 L4/LB TLS 透传暴露给区域（禁止终止 TLS 普通 Ingress） |
| 区域集群（K3s 1–3 节点，每区独立） | `tcgp-region-<REGION_CODE>`：data-plane、可选 algorithm、迁移 Job、区域 PostgreSQL/Kafka/可选 Redis；Ingress + cert-manager/内部 CA | 区域入口 HTTPS 443；Syslog TLS 6514（按 `DEVICE_CIDR`）；区域→中心内部 mTLS 8443；区域→中心 Kafka 9093 SASL_SSL |

**准备条件与自检**

| 条件 | 中心（托管） | 区域（K3s） | 自检方式 |
|---|---|---|---|
| 集群/上下文 | 托管 K8s 1.26+ 跨 3 AZ；`CENTER_KUBE_CONTEXT`、`ARGO_KUBE_CONTEXT`；namespace、IngressClass、ClusterIssuer、Argo CD `tcgp` Project | K3s 1.26+ 1–3 节点；`REGION_KUBE_CONTEXT`、`REGION_CLUSTER_API_SERVER`（已注册 Argo CD）；namespace、IngressClass、ClusterIssuer、NetworkPolicy | `kubectl config get-contexts`；`--dry-run`；`preflight-production.sh` |
| 中间件 | 托管 PostgreSQL 16 主备、Kafka 3.7 3 broker/RF=3、Redis 7 HA；中心库/账号独立 | 区域 PostgreSQL 16、Kafka 3.7（按区域独立库/账号）、可选 Redis；生产启用 TLS 与 Kafka `SASL_SSL` | 配置预检 + 现场连通性/备份/权限确认 |
| Secret/身份 | `tcgp-control-plane-secrets`、中心迁移、内部控制面 mTLS；OIDC；`control_plane_api_key` 中心侧登记 | `tcgp-data-plane-secrets`（DSN/Kafka/pepper/`L3_VAULT_TOKEN`/Kafka CA/口令）、区域迁移、内部数据面 mTLS、Syslog TLS；Vault Transit；API Key 匹配 | `--apply-secrets`/External Secrets；预检键名与格式 |
| 跨域网络/验收 | `TCGP_DOMAIN`、`DATA_PLANE_URL`、`CENTER_ALLOWED_REGION_CIDR`；区域网段仅放行 8443/TCP；中心出口可达区域 443 | `REGION_DATA_HOST`、`INTERNAL_CONTROL_PLANE_URL=https://<中心>:8443`、`DEVICE_CIDR`；区域出口可达中心 8443/9093；区域备份/监控 | 预检 + 目标网络 TLS/mTLS/Kafka 验证；区域单节点风险接受与 M6 验收 |

**参数与 profile**

- 示例 profile：`deploy/profiles/K8S-CENTER.env.example` 与 `K8S-REGION.env.example`（复制后设置 `TOPOLOGY=C`）；多区域每区独立 `region-<REGION_CODE>.env`；完整参数以 `--topology C --role center|region|all --explain` 为准。
- 生成模板：

```bash
bash scripts/release/tcgp-deploy.sh --topology C --role center --init-profile /etc/tcgp/center.env
bash scripts/release/tcgp-deploy.sh --topology C --role region --init-profile /etc/tcgp/region-<REGION_CODE>.env
chmod 600 /etc/tcgp/center.env /etc/tcgp/region-<REGION_CODE>.env
```

C 形态重点参数：`CENTER_CLUSTER_API_SERVER`（默认 `https://kubernetes.default.svc`）、`REGION_CLUSTER_API_SERVER`/`REGION_CODE`/`REGION_KUBE_CONTEXT`（每区独立）、`RELEASE_COMMIT_SHA`/`REPO_URL`、托管中间件连接串（TLS）、`CENTER_ALLOWED_REGION_CIDR`、`DEVICE_CIDR`、`DATA_PLANE_URL`/`INTERNAL_CONTROL_PLANE_URL`、`KAFKA_SECURITY_PROTOCOL=SASL_SSL`/`KAFKA_SASL_USERNAME`；公共参数见 §4.3.1。

**部署命令**

```bash
# 中心（先中心）
bash scripts/release/tcgp-deploy.sh --topology C --role center \
  --profile /etc/tcgp/center.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology C --role center \
  --profile /etc/tcgp/center.env --stage all --apply-secrets

# 区域（后区域，每区独立 profile/上下文）
bash scripts/release/tcgp-deploy.sh --topology C --role region \
  --profile /etc/tcgp/region-<REGION_CODE>.env --dry-run
bash scripts/release/tcgp-deploy.sh --topology C --role region \
  --profile /etc/tcgp/region-<REGION_CODE>.env --stage all --apply-secrets
# 若 all profile 同时包含中心+区域参数与双上下文：
# bash scripts/release/tcgp-deploy.sh --topology C --role all --profile /etc/tcgp/all.env --stage all --apply-secrets
```

- 默认 GitOps：中心 `tcgp-center` Application；区域 Application 由 `ARGO_KUBE_CONTEXT` 提交、目标为 `REGION_CLUSTER_API_SERVER`、名称 `tcgp-region-<REGION_CODE>`，等待 `Synced/Healthy`；显式 `--mode helm` 可用 Helm 同源参数；区域部署后按 §4.3.1 跨平面表逐项验证，`verify-report.json` 无 FAIL。

**自动验证**

```bash
bash scripts/release/verify-deployment.sh --topology C --role all \
  --profile /etc/tcgp/all.env --mode gitops
# 或分别对 /etc/tcgp/center.env 与 /etc/tcgp/region-<REGION_CODE>.env 执行
```

检查项与 A 形态一致：`deploy.rollout.*`/`deploy.image.*`/`deploy.migrations.*`、`deploy.argocd.tcgp-center`/`deploy.argocd.tcgp-region-<REGION_CODE>`、`health.*`、`tls.*`、`security.secrets.*`/`security.internal_mtls`/`security.internal_mtls.route`/`security.api_key`/`security.kafka_tls_sasl`、`config.*`、`verify.audit`/`verify.rules_diff`/`ops.backup.path` 与 `manual.*`；C 形态跨平面可达性由目标网络按 §4.3.1 表人工补证（无 D 专属 `network.cross_plane.*` 自动检查）；`SKIP/MANUAL` 按 remediation 与 `manualGates` 补证。

**访问**

```bash
bash scripts/release/tcgp-deploy.sh --topology C --role center --profile /etc/tcgp/center.env --stage access
bash scripts/release/tcgp-deploy.sh --topology C --role region --profile /etc/tcgp/region-<REGION_CODE>.env --stage access
```

- 门户：`https://<TCGP_DOMAIN>/`（OIDC）；Argo CD：`tcgp-center`、`tcgp-region-<REGION_CODE>`（`ARGOCD_NAMESPACE` 默认 `argocd`）。
- 诊断：`kubectl --context <上下文> -n <NAMESPACE> port-forward svc/tcgp-control-plane 18080:8080`（中心）/ `svc/tcgp-data-plane 18081:8081`（区域）/ `svc/tcgp-frontend 18082:8080`。
- 设备接入：`<TCGP_DOMAIN>:<SYSLOG_TLS_PORT>`（仅 TLS，区域 NetworkPolicy 按 `DEVICE_CIDR`）；内部 mTLS：`INTERNAL_CONTROL_PLANE_URL`（仅区域内部调用，禁止终止 TLS 普通 Ingress）。

**升级/回滚与故障边界**

- 升级：中心先升级并验证兼容；区域按单区/5%→25%→100% 灰度（`rollout-region.sh`/Argo CD）；禁止跳过多区验证直接全量；数据库仅向前兼容。
- 回滚：Argo CD/Helm 回退到上一不可变 digest；中心/区域同版本回退；数据库必要时按 §6.6 恢复；禁止集群内手工改资源。
- 常见问题：跨域 8443/9093 被防火墙/NetworkPolicy 拦截；区域 `INTERNAL_CONTROL_PLANE_URL` 非 HTTPS/非 8443 或经终止 TLS Ingress；Kafka `SASL_SSL`/CA/口令错误；API Key 未绑定/过期、证书 SAN/EKU 错误导致 401/OFFLINE；`DATA_PLANE_URL` 使用 ClusterIP/`*.svc`；Argo CD Project/区域集群注册错误；区域单节点故障按风险接受与备份恢复处理。

#### 4.3.7 多区域扩展、升级回滚、轮换、退出与迁移

**新增区域**：

1. 复制区域 profile 为 `region-<NEW_CODE>.env`，替换 `REGION_CODE`、`REGION_ID`、`REGION_KUBE_CONTEXT`、`REGION_CLUSTER_API_SERVER`、区域 PostgreSQL/Kafka/Vault key/Syslog TLS/`control_plane_api_key` 等独立项。
2. 准备区域集群/中间件/Secret/规则，执行区域 `--dry-run` 与 `--stage all --apply-secrets`；不需要重启中心。
3. 按 §4.3.1 跨平面验证表逐区验证并保存报告；确认 `/autonomy` ONLINE、`rules:diff` 一致、审计锚点连续。

**升级/灰度/回滚**：

- 中心控制面先升级并验证兼容；区域按单区/5%→25%→100% 扩大（`rollout-region.sh`/Argo CD 分批）；禁止跳过多区验证直接全量。
- 回滚按中心/区域同版本回退到上一不可变 digest；数据库迁移仅向前兼容，必要时按 §6.6 备份恢复。

**区域退出与轮换**：

- 区域退出：先摘流/停止该区域采集与处置，完成审计与数据备份/归档，按密钥规范废止区域 KEK 并删除中心侧 HMAC 映射，删除区域 Application/资源并保留退出记录；不得直接删除中心证据链。
- 证书/API Key 轮换：中心内部 mTLS 服务端证书、区域客户端证书、`control_plane_api_key`（默认 180 天）与 Kafka TLS 证书按 §6.5 轮换；轮换后滚动重启并重新执行 §4.3.1 跨平面验证，旧证书保留回滚窗口。

**D/E 迁移到 A/B/C（HA/多区域/规模升级）**：

1. 备份 D/E 控制面库与区域库（`backup-compose.sh`/`backup-k3s-single.sh` 或等价，按 `COMPOSE_ROLE`）、规则、Secret/证书清单、审计/归档；验证备份可恢复（§6.6）。
2. 按目标 A/B/C 形态准备中心/区域集群、独立 PostgreSQL/Kafka/Redis（保留原 `REGION_ID`/租户映射、Vault key/HMAC 盐与密钥域设计，避免改变身份派生/审计链语义）、OIDC/Vault、内部 mTLS CA/证书/API Key 与跨域网络；Kafka 使用 TLS/SASL 与对应 Secret。
3. 先在中心部署控制面/门户并导入/恢复中心数据（保留审计链连续性与规则/策略版本）；再将区域业务数据恢复至区域集群库，部署区域数据面并验证 `REGION_ID`/租户/RLS/审计链。
4. 切换 DNS/入口/设备 Syslog TLS 采集与 `DATA_PLANE_URL`/`INTERNAL_CONTROL_PLANE_URL` 指向新环境，执行 §4.3.1 全量验证；观察期内保留旧环境只读/回退能力；确认无误后按变更流程下线旧环境并保留证据。
5. 任何无法保持审计链连续、密钥域/身份派生一致或无法回退的切换必须停止并重新设计；不得直接跨库复制 L3 明文或改变 HMAC key 域导致历史索引/审计不可复算。

**分布式常见故障与验收边界**：

| 现象 | 优先检查 |
|---|---|
| 区域内部调用 401 / 自治 `OFFLINE` | `INTERNAL_CONTROL_PLANE_URL` 是否为可达 HTTPS 8443（TLS 透传/L4/hostPort，非终止 TLS Ingress）；内部 CA/客户端证书 SAN/EKU/有效期；`control_plane_api_key` 前缀/绑定租户/区域/角色/有效期；`CENTER_ALLOWED_REGION_CIDR` 与 8443 防火墙/NetworkPolicy；修复后重启或触发立即对账 |
| 中心访问区域 `DATA_PLANE_URL` 失败 | 必须 HTTPS 区域入口，禁止 `*.svc`/ClusterIP；区域入口/证书/DNS/NetworkPolicy/中心出口防火墙；区域 `tcgp-data-plane` 健康 |
| 区域到中心 Kafka 失败/积压 | `KAFKA_SECURITY_PROTOCOL=SASL_SSL`、SCRAM 机制、用户名与 `kafka_tls_ca`/`kafka_sasl_password`（K8s 键 `KAFKA_TLS_CA_PEM`/`KAFKA_SASL_PASSWORD`）、9093 监听/ACL/防火墙；禁止回退 9092 明文；查看 `/api/v1/metrics` Outbox/消费积压 |
| D/E 拆分预检退出码 2 | `DATA_PLANE_URL`/`INTERNAL_CONTROL_PLANE_URL` 非 HTTPS 或含 `*.svc`/内部名/端口非 8443；缺 `CENTER_ALLOWED_REGION_CIDR`/`DEVICE_CIDR`；`REGION_POSTGRES_DSN` 使用 `postgres`/`sslmode=disable`；Kafka 非 `SASL_SSL`/缺用户名；中心/区域 profile 参数混用；按报错修复后重跑 `--dry-run` |
| 多区域 Application/部署错配 | 每区 `REGION_CLUSTER_API_SERVER`、`REGION_KUBE_CONTEXT`、`REGION_CODE`、`REGION_ID`、`REGION_POSTGRES_DSN`、`KAFKA_BROKERS` 与 Application 名称对应；Argo CD `tcgp` Project 是否授权目标集群；中心/区域 profile 是否混用 |
| 证书/Secret 混用或权限失败 | 中心/区域 Secret 名称与键分别核对（§3.3）；目录 `0700`、文件/挂载权限；不同环境/区域禁止共用同一 `db_migrate_password`；证书与私钥匹配 |
| 时钟/DNS 异常 | 中心/区域 NTP 与 DNS 一致；内部入口使用稳定 DNS/私网 LB 而非临时 Pod IP；跨域 TLS 校验 SAN |
| 验证报告 `SKIP/MANUAL` | `SKIP`（执行主机不可达/迁移 Hook 已清理）与 `MANUAL`（无只读凭证/备份恢复/容量/SLO/风险接受/Go/No-Go/M6 验收）不等于 PASS，按 `verify-report.json` remediation 与 §4.5 补证 |

> **验收边界**：§4.3 的自动化命令/检查验证分布式链路配置与运行时可用性，不等同于目标环境最终验收；HA/灾备切换、容量/SLO、WORM/审计证据、企业 IdP/Vault 现场联调、D/E 风险接受与 M6 现场验收仍按对应文档/执行包人工取证。D/E 拆分（ADR-0019）仅支持单区域、每平面单主机/单节点，不宣称 HA/多区域/跨故障域能力。

### 4.4 本地开发与测试环境

> 本节仅用于开发、联调、E2E 与本地演练，不代表生产验收；完整历史验证记录见 [dev-verification-records.md](dev-verification-records.md)、[staging-k3s.md](staging-k3s.md)、[recovery-drill.md](recovery-drill.md)。

#### 4.4.1 本地 Compose 开发环境

```bash
cp .env.example .env
docker compose -f deploy/compose/docker-compose.dev.yml up -d --build
make contract-check
make verify
make smoke
```

- 访问入口：Web `http://localhost:15173`、控制面 `http://127.0.0.1:18080`、数据面 `http://127.0.0.1:18081`、Keycloak 管理控制台 `http://localhost:18083/admin`（仅本地）。
- 本地登录使用内置 Keycloak 测试 IdP（realm `tcgp`、client `tcgp-portal`），演示账号 `operator/admin/auditor/viewer`（口令见 README/本地环境说明）；禁止用于生产。
- 非 `localhost` 访问：在 `deploy/compose/.env` 或命令行注入 `DEV_PUBLIC_HOST=<宿主机 IP/域名>`。
- 可观测栈（可选）：`docker compose -f deploy/compose/docker-compose.dev.yml --profile observability up -d`（Prometheus 19090、Alertmanager 19093、Grafana 13000）。
- 清理：`docker compose -f deploy/compose/docker-compose.dev.yml down -v --remove-orphans`。

#### 4.4.2 本地多区域开发拓扑（M3-01 开发态）

- 用途：在单集群内以独立命名空间模拟“中心控制面 + 3 区域数据面”（仅本地/专用测试），不依赖真实多区域网络。
- 渲染与验证：`scripts/release/m3-local-multi-region.sh` 生成中心与区域清单到 `.artifacts/m3-local-multi-region/`；`python3 -m unittest scripts/release/test_m3_multi_region.py` 校验路由/隔离/重复渲染；`APPLY=1 KUBE_CONTEXT=<context>` 可应用到本地 K3s/Kind。
- 边界：本地多区域拓扑不替代目标多区域网络、审计跨域完整性与容量验收（归 M6）。

#### 4.4.3 本地验证与演练命令

```bash
bash scripts/release/recovery-drill.sh
```

- 演练验证空库/重复迁移、真实 Syslog/HTTP Pull 主链、设备拒绝与回读补偿、控制面/数据面重启恢复、命令跨进程恢复、DLQ 跨重启幂等重放、审计篡改/删尾/整链检测与告警、待补写审计落链；产物在 `.artifacts/recovery/`。
- 仅覆盖单区域 Compose 真实主链（模拟适配器与本地 fake KMS），不替代目标环境灾备验收；历史结果与边界见 [recovery-drill.md](recovery-drill.md)。

#### 4.4.4 灾备演练与 RPO/RTO（开发态）

```bash
bash scripts/release/disaster-recovery-drill.sh
```

- 演练内容：控制面进程重启 RTO、PostgreSQL 停止/恢复、控制面与区域逻辑备份-恢复、Kafka 与 Redis 故障恢复；产物 `.artifacts/dr-drill/`。
- 边界：单机 Compose + 合成数据结果不证明目标环境 `RTO ≤ 30min / RPO ≤ 5min` 达标；目标环境主备切换与灾备演练归 M6-06，步骤见 [disaster-recovery.md](disaster-recovery.md) 与 §6.6.1–§6.6.3。

#### 4.4.5 性能基线（本地）

```bash
bash scripts/release/perf-baseline.sh
```

- 2,000 终端真实主链基线：默认 90 秒窗口，采样检测/处置时延、Outbox 积压、错误率与资源；结果在 `.artifacts/perf/`。
- 仅作本地回归基线，不替代 `NFR-PERF-03` 50,000 EPS、24 小时稳态或目标环境容量验收；历史数据见 [perf-baseline.md](perf-baseline.md)。

#### 4.4.6 合成负载与混沌演练（开发态）

```bash
bash scripts/release/perf-m3-baseline.sh   # 10,000 终端稳态 + 3 倍突发短基线，产物 .artifacts/perf-m3/
bash scripts/release/chaos-m3-drill.sh     # 断网/中心不可达、Kafka、PostgreSQL、对象存储故障
```

- 两者用于脚本与回归验证；合成负载不替代 24 小时/目标环境容量验收，PostgreSQL 故障注入为停止/恢复替身而非目标环境主备切换；目标环境执行包见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)、[perf-m3-baseline.md](perf-m3-baseline.md) 与 M6。
- 其他开发态脚本（`observability-drill.sh`、`test-migrations.sh`）用途与产物见附录 C。

#### 4.4.7 本地单节点 K3s staging 访问方式

适用环境：本机 k3d 创建的 `tcgp-staging` 命名空间（本地单节点 K3s，版本/digest/验证证据与边界见 [staging-k3s.md](staging-k3s.md)）。该集群禁用 traefik 且未安装 ingress-nginx/cert-manager，Chart 渲染的 `Ingress`（`staging.tcgp.example.com`）没有可用控制器、地址与证书，**不能通过域名访问**；当前本机通过 `kubectl port-forward` 访问三个 Service，外部访问需另行安装 Ingress 控制器、配置 DNS 与 TLS。

1. 确认工作负载就绪：

   ```bash
   kubectl -n tcgp-staging get pods
   kubectl -n tcgp-staging get svc
   ```

2. 三个独立终端分别建立端口转发（前台运行，关闭终端即断开）：

   ```bash
   kubectl -n tcgp-staging port-forward svc/tcgp-frontend 18082:8080
   kubectl -n tcgp-staging port-forward svc/tcgp-control-plane 18080:8080
   kubectl -n tcgp-staging port-forward svc/tcgp-data-plane 18081:8081
   ```

3. 浏览器访问 `http://127.0.0.1:18082`：前端由 Nginx 托管静态资源并把 `/api` 代理到同命名空间控制面。M3-11 起门户优先调用 `/api/v1/auth/session`：启用 OIDC 时进入登录/会话流程；生产构建即使未启用 OIDC 也不会降级为测试身份头，需配置 `AUTH_OIDC_*` 后使用。仅在本地 DEV（`pnpm dev`）开发构建中保留测试身份选择器与开发桩请求头。
4. 命令行验证控制面、前端代理与 BFF：

   ```bash
   curl -sS http://127.0.0.1:18080/api/v1/health
   curl -sS http://127.0.0.1:18082/api/v1/health

   TENANT=11111111-1111-4111-8111-111111111111
   REGION=22222222-2222-4222-8222-222222222222
   curl -sS -H "X-Tenant-Id: ${TENANT}" -H "X-Region-Id: ${REGION}" -H 'X-Roles: VIEWER' \
     http://127.0.0.1:18082/api/v1/bff/runtime
   ```

   直接调用控制面业务接口（不经前端）时同样必须携带 `X-Tenant-Id`、`X-Region-Id`、`X-Roles` 等请求头；角色可使用 `ADMIN`/`OPERATOR`/`AUDITOR`/`VIEWER`，权限由服务端校验并写审计。
5. 数据面 API 与指标：`http://127.0.0.1:18081/api/v1/health`、`http://127.0.0.1:18081/api/v1/metrics`。Syslog UDP/TCP 入口 `tcgp-data-plane:5514` 为集群内 ClusterIP 服务，未暴露 NodePort/LoadBalancer；当前通过集群内 `pull-fixture` Pod 或 `kubectl -n tcgp-staging exec` 发送。
6. 可重复 staging smoke 见 §7.2.2；`deploy-staging.sh` 只在自身执行期间临时建立 18080/18081/18082 端口转发并在退出时清理，人工访问需自行保持上述 port-forward。

**本地基础设施边界**：当前 K3s staging 的 PostgreSQL/Kafka StatefulSet、`postgres-credentials` Secret、预创建 `detected.results` topic、`pull-fixture`、本地 registry mirror 与 staging-only NetworkPolicy 来自本地 `.artifacts/staging/k8s/` 编排产物（仓库忽略、不在 Chart 与仓库中）；仅按本 Runbook 的 Helm 步骤无法重建出相同的本地集群，正式 staging/生产需使用目标环境中间件与镜像仓库。本地 staging 的 `tcgp-data-plane-secrets` 需额外注入 `INGEST_PULL_URL=http://pull-fixture:9000/records`、`INGEST_PULL_SOURCE_ID=http-pull-staging`、`INGEST_PULL_INTERVAL=200ms` 以启用 HTTP Pull fixture；本地 staging 前端镜像为浏览器 smoke 以 `--build-arg VITE_AUTH_MODE=dev-headers` 显式构建，禁止用于生产/发布镜像。完整清单与验证记录见 [staging-k3s.md](staging-k3s.md)（M5-02/#318 复验见 §9.7.1）。

**本地 Compose E2E 残留清理**：`make smoke` 使用的 `tcgp-mainline-e2e` Compose 栈不会自动销毁，验证完成后执行：

```bash
docker compose -p tcgp-mainline-e2e \
  -f deploy/compose/docker-compose.dev.yml \
  -f tests/e2e/docker-compose.mainline.yml down -v --remove-orphans
```

`recovery-drill.sh` 与 `perf-baseline.sh` 使用独立 Compose 项目并在退出时由脚本清理容器与卷。

### 4.5 部署后统一验证清单

> 统一由 `scripts/release/verify-deployment.sh`（one-stop `verify` 阶段自动调用）执行并输出 `verify-report.json` 与 `access.txt`。`PASS` 仅表示该自动检查通过；`SKIP`/`MANUAL` 必须按 remediation 或下方人工命令补证；自动化通过不等同于目标环境最终验收。

| 验证项 | 自动检查 ID / MANUAL | 说明与人工命令 |
|---|---|---|
| 镜像 digest 固定、无 latest | `deploy.image.*` / `config.production_constraints` | 报告校验部署中镜像为 `@sha256:` |
| 域名/DNS/TLS/HTTP 跳转 | `tls.https` / `tls.http_redirect` / `tls.region-data-plane` | 执行主机不可达时自动标记 `SKIP` 并生成 `manual.tls.*`；在目标网络执行 `curl -fsS https://<domain>/healthz` |
| 生产配置关闭 demo/测试头/fake KMS/OIDC 启用 | `config.production_constraints` | 含 example.com/latest/fake KMS/测试头即 FAIL（退出码 1） |
| 服务与迁移健康 | `deploy.compose.services` / `deploy.rollout.*` / `deploy.migrations.*` | K8s 迁移 Hook 已清理时 `SKIP`→按 `manual.migrations.*` 核对 Flyway 历史 |
| 健康端点 | `health.gateway` / `health.*` | D 用网关与容器内 wget；K8s 用 API Server Service proxy（不经外部 DNS） |
| 内部 mTLS + API Key | `security.internal_mtls` / `security.api_key` / `security.secret_files` | 检查 8443 端口/Secret 键/API Key 前缀，不输出值 |
| 功能开关与规则 | `config.feature_switches` / `security.rules` / `security.secrets.*` | D/E 检查规则目录；E 检查 `tcgp-region-rules` ConfigMap |
| GitOps 同步 | `deploy.argocd.*` | A/B/C GitOps 模式 Application `Synced/Healthy` |
| 审计验链/规则差异/自治状态 | `verify.audit` / `verify.rules_diff`（未提供凭证为 `MANUAL`）/ `manual` | 只读账号登录门户或提供 `VERIFY_BEARER_TOKEN_FILE`/`VERIFY_COOKIE_FILE` 后重跑；自治状态在门户 `/autonomy` 观察 `ONLINE` |
| 备份路径与恢复演练 | `ops.backup.path` / `manual.backup_restore` | 配置 `BACKUP_DIR` 并在目标环境完成一次备份-恢复演练与校验和核对（§6.6） |
| 容量/SLO | `manual.capacity_slo` | 按 `docs/capacity-model-m4.md`、`docs/metrics.md` 与目标环境执行包取证 |
| 分布式跨平面连通（五形态拆分/A/B/C） | `security.internal_mtls` / `security.internal_mtls.route` / `security.kafka_tls_sasl` / `network.cross_plane.*` / `health.*` / `deploy.argocd.*` + MANUAL 网络验证 | 中心→区域 `DATA_PLANE_URL` HTTPS、区域→中心 `INTERNAL_CONTROL_PLANE_URL` 8443 内部 mTLS（D hostPort/E hostPort 或 L4/私网 LB，禁止终止 TLS Ingress）、区域→中心 Kafka 9093 TLS/SASL（`SASL_SSL`）、`/autonomy` `ONLINE`、`rules:diff` 一致、审计锚点上报；详见 §4.3.1 |
| D/E 风险接受或 A/B/C Go/No-Go | `manual.risk_acceptance` / `manual.gono-go` | D/E（含 center/region 拆分）按 ADR-0010/ADR-0019 完成逐环境风险接受；A/B/C 按 Runbook 附录 B.1 签署 |
| 目标环境现场验收 | `manual.target_acceptance` | 按 `docs/m6-acceptance.md`、`docs/m3-target-env-execution-pack.md` 完成企业 IdP/KMS/APM、WORM、灾备与现场联调 |

---

## 5. 功能配置手册

> 本章按功能域说明“开关/配置 → 默认值 → 依赖 → 生产建议 → 缺失/异常表现”。完整环境变量见附录 D，模板示例见附录 E；如与代码/模板不一致，以代码、`.env.example` 与 `deploy/` 模板为准。

### 5.1 认证与会话

- **能力**：OIDC Authorization Code + PKCE 登录/退出/会话刷新、HttpOnly+Secure+SameSite Cookie、双提交 CSRF、MFA 断言（`amr`）、IdP 组映射四角色、break-glass 应急账号。
- **关键配置**：`AUTH_OIDC_ENABLED=true`、`AUTH_OIDC_ISSUER`、`AUTH_OIDC_CLIENT_ID`、`AUTH_OIDC_AUDIENCE`、`AUTH_OIDC_REDIRECT_URI`、`AUTH_OIDC_SCOPE`、`AUTH_GROUP_CLAIM`、`AUTH_OIDC_TENANT_CLAIM`、`AUTH_OIDC_REGION_CLAIM`、`AUTH_OIDC_AMR_CLAIM`、`AUTH_OIDC_COOKIE_SECURE=true`、`AUTH_OIDC_ALLOW_INSECURE_COOKIES=false`；`AUTH_OIDC_CLIENT_SECRET` 仅 Secret。`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`（生产）。
- **生产建议**：启用企业 OIDC；ADMIN/AUDITOR 组要求 MFA；管理员组独占；不启用本地测试身份头；OIDC 与测试头不能同时开启（启动断言 fail-closed）。
- **验证**：浏览器 OIDC 登录/退出、会话刷新、`GET /api/v1/auth/session`；未登录 401、无权限 403 并写审计；IdP 故障走 break-glass。
- **常见问题**：登录失败（IdP 拒绝/缺组/MFA 未完成）；Cookie 不生效（Secure/域名/时钟）；回调失败（`AUTH_OIDC_REDIRECT_URI` 与门户域名不一致）。

#### 5.1.1 Break-glass 应急账号（受控）

- 仅用于企业 IdP 不可用或管理员被锁定；每个环境最多 1 个本地应急账号；凭证明文不落库，服务端仅保存外部 Secret/KMS 挂载的 PBKDF2-SHA256 校验器。
- 启用要求：`BREAK_GLASS_ENABLED=true`、`AUTH_OIDC_ENABLED=true`、`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`、`BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS`、`BREAK_GLASS_CREDENTIAL_FILE`；`BREAK_GLASS_SESSION_TTL` 默认/最大 24h、`BREAK_GLASS_APPROVAL_TTL` 默认 1h；任何不满足组合启动 fail-closed。
- 操作流程：
  1. 在受控终端生成 PBKDF2 校验器 JSON（`accountId/salt/verifier/iterations`，不含明文口令），写入 Secret 文件/挂载路径；形态 D 放 `TCGP_SECRETS_DIR/break_glass_credential`（目录 `0700`、文件 `0644`）。
  2. 正常 OIDC ADMIN 会话调用 `POST /api/v1/auth/break-glass/activations`（Body `{"reason":"...","changeTicket":"CHG-BG-001"}`，需 `Idempotency-Key`/CSRF）；由两名不同 ADMIN（请求人不可自批）分别 `POST /api/v1/auth/break-glass/activations/{activationId}:approve`（可选 `note`）；两人批准后 `ACTIVE`，窗口为批准时刻起 TTL（≤24h）。
  3. 应急登录：`POST /api/v1/auth/break-glass/login`（`{"accountId":"break-glass","password":"<临时口令>","regionId":"<可选UUID>"}`），成功下发 `TCGP_SESSION` 与 `TCGP_CSRF`，响应不含口令/令牌；失败返回通用 `AUTH_401`。
  4. 全程审计 `auth.break-glass.*` 与 `break-glass.access`，每次请求触发 `severity=CRITICAL`（P1）告警；吊销：`POST /api/v1/auth/break-glass/activations/{activationId}:revoke`（立即撤销会话）；查询：`GET /api/v1/auth/break-glass/status`。
  5. 事件结束立即更换校验器、禁用 `BREAK_GLASS_ENABLED` 并滚动重启；24 小时内复核并归档审批/审计/告警证据。
- 边界：多副本共享状态与离线双人审批流程归 M6；未完成现场验证前不得将本地应急账号用于生产。

### 5.2 机器身份与内部 mTLS/API Key

- **能力**：控制面内部连接器 8443 要求客户端证书；数据面内部调用（自治对账、规则同步、急停同步、节点注册、审计锚定上报）同时携带 mTLS 客户端证书与 `X-Api-Key`（`tcgp_ak_` 前缀、按租户/区域绑定、默认 180 天轮换）。
- **控制面配置**：`TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true`、`TCGP_SECURITY_INTERNAL_MTLS_PORT=8443`、`TCGP_SECURITY_INTERNAL_MTLS_CERT_FILE`/`KEY_FILE`/`CA_FILE`；`AUTH_API_KEY_ENABLED=true`、`AUTH_API_KEY_STORE=postgres`、`AUTH_API_KEY_REQUIRE_MTLS=true`（生产禁止 false）；Helm `internalMtls.enabled=true`、`existingSecret=tcgp-control-plane-internal-mtls`。
- **数据面配置**：Helm `internalMtls.enabled=true`、`existingSecret=tcgp-data-plane-internal-mtls`、`internalMtls.controlPlaneURL=https://<中心内部入口>:8443`（E 为 `https://tcgp-control-plane:8443`）；环境变量 `CONTROL_PLANE_TLS_CA_FILE`、`CONTROL_PLANE_TLS_CLIENT_CERT_FILE`、`CONTROL_PLANE_TLS_CLIENT_KEY_FILE`、`CONTROL_PLANE_API_KEY_FILE`，以及 `AUTONOMY/RULE_SYNC/EMERGENCY_STOP/NODE_REGISTRY/AUDIT_ARCHIVE_CONTROL_PLANE_URL` 指向 `https://...:8443`。
- **证书/Secret 要求**：内部 CA 签发控制面服务端证书（SAN 含控制面内部主机名）与数据面客户端证书（EKU clientAuth）；Secret 以 `0440` 只读挂载；禁止写入 values/Git/日志。
- **验证**：门户 `/autonomy` 状态非 OFFLINE、`/audit` 锚定正常、数据面日志无 401；`kubectl get svc tcgp-control-plane` 可见 `internal-mtls` 8443 端口。
- **常见问题**：内部调用 401（API Key 被吊销/过期/租户区域不匹配、mTLS 证书 SAN/EKU/CA 不匹配、`controlPlaneURL` 不可达或经终止 TLS Ingress）；A/B/C 跨集群还需检查中心 `networkPolicy.additionalFrom` 8443/TCP；修复后滚动重启或立即对账。轮换见 §6.5。

### 5.3 租户、区域与数据范围

- **能力**：租户/区域/设备组三级数据域；RLS 会话变量 `tcgp.tenant_id`/`tcgp.region_id`；区域与租户 UUID 必须匹配；门户顶栏切换数据范围；越域请求 403 并写 DENY 审计。
- **配置**：数据面 `DETECTION_TENANT_ID`、`REGION_ID`、`env.REGION_ID`；控制面 `REGION_DATA_PLANE_ROUTES`（格式 `regionId=http://...;regionId=http://...`，未匹配回退 `DATA_PLANE_URL`；仅多区域路由）；Helm 区域 values 覆盖 `env.REGION_ID`；`config.DATA_PLANE_URL` 生产必须为区域 HTTPS 网关。
- **验证**：门户顶栏租户/区域切换后数据变化；跨区域 API 返回 403 `AUTHZ_403` 并可在 `/audit` 查到 DENY；数据库 RLS 反例测试（会话区域 A 插入区域 B 被 42501 拒绝）。
- **注意**：数据库角色 `tcgp_migrate`/`tcgp_app` 非 owner/非 BYPASSRLS；禁止跨区域直连数据库或把区域明细汇聚到中心。

### 5.4 接入与数据源

- **能力**：内置协议插件 + Pull/Push/Hybrid 采集、按数据源限流/并发/背压、死信队列（DLQ）与重放、采集任务（Cron/立即执行/重试）、第三方采集器旁路接入（Zeek/Suricata/Filebeat 等，平台不托管进程）。
- **接入协议与关键开关**（按需启用；未配置则不监听）：

| 协议/适配器 | 关键环境变量（默认值） | 端口/示例 | 生产要求 |
|---|---|---|---|
| Syslog 明文 | `INGEST_SYSLOG_UDP_ADDR`/`TCP_ADDR`（空） | `:5514` | 生产置空关闭，改用 TLS |
| Syslog TLS | `INGEST_SYSLOG_TLS_ADDR`（空）、`INGEST_SYSLOG_TLS_CERT_FILE`/`KEY_FILE`、可选 `CLIENT_CA_FILE` | `:6514` | 必须证书/私钥；客户端 CA 启用 mTLS；D/E 仅暴露 6514 |
| HTTP Pull | `INGEST_PULL_URL`、`INGEST_PULL_INTERVAL`（`30s`）、`INGEST_PULL_REQUIRE_TLS`（`false`）、`INGEST_PULL_CA_FILE`、`INGEST_PULL_CLIENT_CERT_FILE`/`KEY_FILE` | `https://...` | `INGEST_PULL_REQUIRE_TLS=true`；生产 HTTPS/mTLS |
| Webhook（Push） | `INGEST_WEBHOOK_ADDR`、`INGEST_WEBHOOK_PATH`（`/api/v1/ingest/webhook`）、`INGEST_WEBHOOK_TOKEN`、`INGEST_WEBHOOK_MAX_BODY_BYTES`（1048576） | `:18090` | 必须配置 token（16–512 字符，Secret）；`Authorization: Bearer`/`X-Webhook-Token` |
| DHCP | `INGEST_DHCP_UDP_ADDR`、`INGEST_DHCP_SOURCE_ID`（`dhcp-default`） | `:6767` | 按需启用；Compose 默认容器内启用 |
| DNS | `INGEST_DNS_UDP_ADDR`/`TCP_ADDR`（至少一个）、`INGEST_DNS_SOURCE_ID` | `:5353` | 按需启用 |
| RADIUS | `INGEST_RADIUS_UDP_ADDR`、`INGEST_RADIUS_SECRET`、`INGEST_RADIUS_SOURCE_ID` | `:1813` | 必须共享密钥（16–128 字符，Secret） |
| SNMP | `INGEST_SNMP_UDP_ADDR`、`INGEST_SNMP_COMMUNITY` 或 `INGEST_SNMP_V3_USER`/`AUTH_PASS`/`PRIV_PASS` 等 | `:1162` | 团体字/v3 口令仅 Secret；v3 协议 `MD5/SHA/SHA256/SHA512`、`AES` |
| Flow | `INGEST_FLOW_UDP_ADDR`、`INGEST_FLOW_SOURCE_ID` | `:2055`（sFlow 可用 `:6343`） | NetFlow v5/v9、IPFIX、sFlow v5 |
| TACACS+ | `INGEST_TACACS_TCP_ADDR`、`INGEST_TACACS_SECRET` | `:1049` | 必须共享密钥（16–128 字符，Secret） |
| Prometheus Pull | `INGEST_PROMETHEUS_PULL_URL`、`INGEST_PROMETHEUS_PULL_INTERVAL`（`30s`）、`TIMEOUT`（`10s`） | `http(s)://prometheus:9090/metrics` | 按需启用；生产优先 HTTPS |
| Prometheus Remote Write | `INGEST_PROMETHEUS_WRITE_ADDR`、`PATH`、`TOKEN`、`MAX_BODY_BYTES` | `:19091` | 必须 token（Secret） |
| OpenTelemetry | `INGEST_OTEL_ADDR` 与/或 `INGEST_OTEL_GRPC_ADDR`、`INGEST_OTEL_TOKEN`、`MAX_BODY_BYTES` | `:4318`/`:4317` | 必须 token（Secret）；支持 logs/metrics |
| Influx 行协议 | `INGEST_INFLUX_ADDR`、`PATH`、`TOKEN`、`MAX_BODY_BYTES` | `:19093` | 必须 token（Secret）；兼容 v1/v2 标准路径 |
| Fluent Forward | `INGEST_FLUENT_TCP_ADDR`、`MAX_FRAME_BYTES`、`READ_TIMEOUT` | `:24224` | 按需启用 |
| Beats | `INGEST_BEATS_TCP_ADDR`、`MAX_FRAME_BYTES`、`READ_TIMEOUT`、`ACK_FLUSH_INTERVAL`、`MAX_UNACKED_FRAMES` | `:5044` | 按需启用 |

- **通用保护**：`INGEST_RATE_PER_SEC`/`INGEST_BURST`（1000/1000）、`INGEST_MAX_IN_FLIGHT`（256）、`INGEST_DLQ_SIZE`（1000）、`INGEST_DLQ_MAX_SAMPLE_BYTES`（4096）；`INGEST_ERROR_POLICY_REFRESH_INTERVAL`（30s）刷新数据源 `config.errorPolicy`（SKIP/DEGRADE/BLOCK）与独立限流；`INGEST_DEDUP_TTL`（24h）/`INGEST_DEDUP_MAX_ENTRIES`（100000），可选 `INGEST_DEDUP_REDIS_ADDR`/`DB`/`PASSWORD[_FILE]`（Redis 故障回落内存去重）；`INGEST_PROCESS_PLUGINS_FILE` 可选独立进程插件定义。
- **数据源与任务**：门户 `/datasources` 配置协议/模式/端点/限流/JSON 配置，测试连通性、创建 Cron 任务、立即执行、重试、启停；死信面板按 `sourceId`/`replayState` 筛选分页并二次确认重放（只读角色禁用）。真实凭据由运维经 Secret 管理，禁止页面填写明文凭据。
- **生产建议**：仅启用实际需要的协议；生产关闭明文 Syslog/HTTP；所有 token/secret 仅 Secret；按设备网段收敛 NetworkPolicy；死信与背压阈值纳入告警/巡检；PUSH 模式不支持定时任务。

### 5.5 标准化、身份与 L3 脱敏

- **标准化**：字段映射、单位换算、时区归一（UTC 存储）、枚举归一、质量分（完整度/时效性/来源可信度）；解析失败进入 DLQ 保留原始样本与原因，支持重放。
- **身份**：`device_id` 候选键优先级（全局唯一 MAC > 802.1X 证书指纹 > 设备证明账号 > ip:hostname > SNMP sysName）；被动指纹（UA/TLS JA3/DHCP/SNMP）输出设备类型与置信度；在线状态默认 5 分钟窗口；IP/MAC 绑定历史、IP 池、指纹库、人工合并/拆分、配置快照/恢复。
- **L3 密钥与脱敏**：
  - `DETECTION_IDENTITY_PEPPER`（≥32 字节，仅 Secret，独立于 HMAC 主密钥）；`L3_KMS_PROVIDER=fake|vault`（生产必须 `vault`）；`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID`、`L3_VAULT_ADDR`（HTTPS；仅回环本地允许 HTTP）、`L3_VAULT_TRANSIT_MOUNT`（`transit`）、`L3_VAULT_KEY_PREFIX`、`L3_VAULT_TOKEN`/`L3_VAULT_TOKEN_FILE`、`L3_VAULT_NAMESPACE`、`L3_VAULT_TLS_CA_FILE`/`CLIENT_CERT_FILE`/`CLIENT_KEY_FILE`、`L3_VAULT_TIMEOUT`（`5s`）。
  - `L3_MASK_PLACEHOLDER`（`***`）、`L3_MASK_HOSTNAME_PREFIX/SUFFIX`（2/2）、`L3_MASK_IPV4_OCTETS`（2）、`L3_MASK_IPV6_SEGMENTS`（1）、`L3_MASK_MAC_OCTETS`（3）、`L3_MASK_ACCOUNT_CHARS`（1）；非法值启动 fail-closed。
  - HMAC 盐由 KMS 按 `KDF(租户主密钥, region_id)` 派生，只在进程内存按 `(tenant, region)` 缓存，不落库/不导出；`L3_LEGACY_DECRYPTION_KEY` 仅历史只读兼容。
- **Vault/KMS 行为**：`WrapDEK`/`UnwrapDEK`/`CurrentVersion`/`DeriveHMACSalt`；信封 `keyID + KEK version + wrapped DEK`；支持 Vault 轮换后历史读取与 `DecryptAndRotate` 懒重加密；依赖故障/鉴权失败/5xx/超时返回 `l3.ErrKMSUnavailable` 并 fail-closed，禁止回落 fake KMS。
- **HMAC 盐轮换双写窗口**（仅受控变更窗口；`identity_pepper` 不参与，`device_id` 不变）：
  1. KMS/Vault 侧轮换租户主密钥并记录旧/新版本/keyID；按 §6.6 备份区域库并确认可恢复；先 staging 演练。
  2. 所有数据面配置 `L3_HMAC_TENANT_KEY_ID`（新）与 `L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION`（旧至少一个），滚动重启；启动校验新旧盐不同且 KMS 可用，失败停止发布。
  3. 同一数据面镜像执行：`/dataplane rebuild-hmac --batch-size 200 --pause 50ms --dry-run`（确认 `unmapped=0`）→ `/dataplane rebuild-hmac --batch-size 200 --pause 50ms`；按主键游标可重入，异常 fail-closed 回滚当前批次；`unmapped>0` 必须保留旧代配置排查。
  4. 再次执行确认 `updated=0`、`unmapped=0`；抽查查询/L3 授权查看/审计链有效；移除 `L3_HMAC_PREVIOUS_*` 并滚动重启；过渡列保留至后续 contract 清理（`data-plane/migrations-contract/V39__hmac_contract_cleanup.sql` 人工受控发布）。
- **验证**：`/devices` 默认脱敏；ADMIN/OPERATOR 查看明文需授权并写审计；AUDITOR/VIEWER 无明文权限；跨租户/区域 HMAC 索引不可关联；Vault 不可用时启动/读写 fail-closed。

#### 5.5.1 外部 KMS/Vault 适配与运维清单

- provider 接口（`data-plane/internal/l3.KMS`）：`WrapDEK(ctx, keyID, dek)` 返回版本化 `WrappedDEK{Version, Ciphertext}`、`UnwrapDEK(ctx, keyID, version, ciphertext)` 解封历史版本、`CurrentVersion(ctx, keyID)` 查询当前 KEK 版本、`DeriveHMACSalt(ctx, tenantMasterKeyID, regionID)` 按 `KDF(租户主密钥, region_id)` 派生 32 字节 HMAC 盐；`EnvelopeService` 每次加密生成一次性 32 字节 DEK（AES-256-GCM），密文头自描述 `keyID + KEK version + wrapped DEK`，`DecryptAndRotate` 支持旧格式/旧 KEK 版本读取并返回当前版本密文用于读路径懒重加密；identity pepper 与字段/审计 HMAC 盐独立于 DEK/KEK。
- **已实现**：`data-plane/internal/l3.VaultKMS` 通过 Vault Transit HTTP API 实现上述接口：
  - `L3_KMS_PROVIDER=vault` 选择外部 provider；`L3_KMS_KEY_ID` 为区域密钥域，可按 `L3_VAULT_KEY_PREFIX` 拼接 Vault key 名称，`L3_VAULT_TRANSIT_MOUNT` 默认 `transit`，可选 `L3_VAULT_NAMESPACE`。
  - 认证令牌仅经 `L3_VAULT_TOKEN` 或 `L3_VAULT_TOKEN_FILE`（Secret 文件挂载）注入；`L3_VAULT_ADDR` 强制 HTTPS（仅回环地址本地开发允许 HTTP），支持 `L3_VAULT_TLS_CA_FILE` 与 mTLS 客户端证书/私钥，`L3_VAULT_TIMEOUT` 默认 `5s`。
  - `WrapDEK` 调用 Transit encrypt 并按 `vault:vN:` 前缀记录版本；`UnwrapDEK` 校验信封版本与密文版本一致后调用 decrypt；`CurrentVersion` 读取 `latest_version`，支持 Vault 侧轮换后的历史读取与 `DecryptAndRotate` 懒重加密。
  - **HMAC 盐 KDF 改造（M2-02）**：`DeriveHMACSalt` 对本地 fake KMS 使用租户主密钥以 HMAC-SHA256 计算 `KDF(租户主密钥, region_id)`；对 Vault 调用 Transit `hmac` 接口（`sha2-256`）在 Vault 内完成相同 KDF，租户主密钥不离开 Vault。`identity.Deriver` 只在进程内存按 `(tenant, region)` 缓存盐（启动时 `Prepare` 预取并 fail-closed），不新增任何数据库盐字段，不写日志、不随导出；字段/审计索引由盐再派生，跨租户/跨区域不可关联。本地/测试用 `L3_HMAC_TENANT_KEY_ID` + fake KMS 的 `DETECTION_HMAC_KEY` 租户主密钥验证，生产 Vault 使用 `L3_HMAC_TENANT_KEY_ID`（映射 `<L3_VAULT_KEY_PREFIX><L3_HMAC_TENANT_KEY_ID>`）。
  - **HMAC 盐轮换双写与索引重建（M2-02）**：`DeriveHMACSaltVersion` 支持按 KMS 密钥版本派生旧盐（fake KMS `RotateHMACKey` / Vault Transit `hmac` 的 `key_version`），`KMSHMACSaltSource` 按 `L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION` 提供上一代盐；启动时同时预取新旧盐并校验不同，失败或相同均 fail-closed。V11 迁移仅新增过渡列（`device.*_hmac_previous`、`device_identity_history.value_hmac_previous`、`event_record/compliance_result/action.device_id_hash_previous`），写入路径双写、查询路径双读，不改变既有列与 `command_id`；`dataplane rebuild-hmac [--batch-size N] [--pause D] [--dry-run]` 分批解密 L3 密文重算新索引，逐行校验旧索引与上一代盐一致后回填，按主键游标可重入；无法映射的行计数 >0 时非零退出，必须保留上一代配置排查，不得关闭窗口。盐仍仅在进程内存使用，过渡列仅存 32 字节 HMAC 值。**contract 清理（G2-15）**：待官方双写窗口结束并确认所有区域 `unmapped=0` 后，按 `data-plane/migrations-contract/V39__hmac_contract_cleanup.sql` 计划由人工受控发布删除过渡列/索引，不属于自动 Flyway 迁移；清理前须评估旧版本应用回滚窗口并更新 schema 断言与契约（见 `data-plane/migrations-contract/README.md`）。
  - 依赖故障、鉴权失败、5xx、超时与响应异常返回可识别的 `l3.ErrKMSUnavailable` 并 fail-closed，禁止回落 fake KMS；错误与日志不包含令牌、KEK、租户主密钥、盐或明文。
  - 本地契约测试（`data-plane/internal/l3/vault_test.go`、`salt_test.go` 与 `internal/identity/identity_test.go`）覆盖 HTTPS/CA、token/namespace、轮换/历史读取/懒重加密、版本篡改、未知 key、503/403/取消超时 fail-closed、令牌文件、配置校验，以及 fake/Vault 同租户主密钥盐一致性、租户/区域隔离、盐内存缓存与失败 fail-closed。
- 采集与规则运行态整改补充：Syslog/HTTP Pull 及内置协议插件支持连接级并发上限（`maxConnections`，默认 1024，超限立即关闭并计数）；数据面检测引擎运行态注入区域名单快照（`lists-detection-catalog` 每 15s 刷新）与进程内按设备历史事件，`time_window.threshold` 支持 count/sum/distinct/rate；`DETECTION_SHADOW_MODE=true` 仅评估落结果/审计不生成处置；规则样本抽取与控制面 BFF `POST /api/v1/rule-samples:extract`（`rule:read` 且下游要求 ADMIN/OPERATOR/AUDITOR；写 `rule.sample.extract` 控制面审计，写接口需 `Idempotency-Key`，见 `docs/rule-library.md`）；死信查询/重放控制面 BFF `GET /api/v1/ingest/dead-letters`、`GET /api/v1/ingest/dead-letters/{eventId}`、`POST /api/v1/ingest/dead-letters/{eventId}:replay`（`task:read`/`task:write`，写操作需 `Idempotency-Key` 并写 `ingest.dead_letter.replay` 控制面审计，数据面同时写区域审计）。
- **仍待完成（归 M6 现场或后续 M2-02 切片）**：
  1. **密钥域现场映射**：企业 Vault 命名空间、租户/区域到 keyID 与 `L3_HMAC_TENANT_KEY_ID` 的映射、权限策略与租户主密钥创建/轮换流程现场确认；HMAC 盐轮换双写窗口与 `rebuild-hmac` 索引重建代码路径已实现并经本地契约/集成测试验证（§5.5.2）；过渡列 contract 清理（G2-15）已形成 `data-plane/migrations-contract/V39__hmac_contract_cleanup.sql` 受控计划并归内部持续轨道，企业 Vault 现场轮换演练按 M6 执行。
  2. **远程认证方式**：当前支持短期令牌文件/环境变量；Vault K8s Auth/AppRole 自动换取短期令牌与轮换由目标环境接入时补充（M6）。
  3. **现场验收证据**：企业 Vault 测试环境完成连接、密钥创建/轮换、历史读取、懒重加密、依赖故障与回滚演练，并保留原始输出与 Secret 扫描结果；在此之前保持矩阵“本地适配器与 HMAC 盐 KDF 已验证、目标环境现场接入待 M6”口径。
- break-glass 应急账号（M2-02 本地代码路径已实现）：每个环境最多 1 个本地应急账号、凭证仅存外部 KMS/Vault/Secret 挂载的 PBKDF2 校验器、双人审批后启用（请求人不可自批）、TTL 上限 24 小时、登录与全部操作强制审计并触发 P1（CRITICAL）告警、支持紧急吊销并即时撤销全部应急会话；本地演练与操作步骤见 §5.1.1。企业 IdP 现场联调、多副本共享状态与离线审批流程归 M6；完成前本地测试账号不得进入生产 profile。

#### 5.5.2 HMAC 盐轮换双写窗口与索引重建操作

> 仅适用于需要轮换租户 HMAC 主密钥盐的受控变更窗口；`identity_pepper` 不参与该流程，`device_id` 保持不变。盐始终只在 KMS 派生并驻留进程内存，不写入数据库、日志或导出。

1. **准备与备份**：在 KMS/Vault 侧完成租户主密钥轮换（Vault Transit `rotate` 生成新版本，或新建租户主密钥 keyID），记录旧/新版本号或 keyID；按 §6.6.1 对区域库执行备份并确认可恢复；先在 staging 演练。
2. **开启双写窗口**：在所有数据面实例配置 `L3_HMAC_TENANT_KEY_ID`（新 key 或已轮换 key）及 `L3_HMAC_PREVIOUS_TENANT_KEY_ID`/`L3_HMAC_PREVIOUS_KEY_VERSION`（旧 key/版本至少一个），滚动重启全部实例。启动会预取新旧盐并校验非相同与 KMS 可用性，失败必须停止发布且禁止回落 fake KMS。此时新写同时写入当前列与 `*_previous` 过渡列，查询同时匹配新旧索引。
3. **分批重建索引**：使用同一数据面镜像在区域执行（与常驻进程共享同一套 KMS/PostgreSQL 配置）：
   ```bash
   # 先 dry-run 校验旧索引与上一代盐一致性；确认 unmapped=0 后再正式执行
   /dataplane rebuild-hmac --batch-size 200 --pause 50ms --dry-run
   /dataplane rebuild-hmac --batch-size 200 --pause 50ms
   ```
   命令按 `device` → `device_identity_history` → `event_record`/`compliance_result`/`action`/`action_dead_letter`/`action_alert`/`alert` 顺序分批处理，按主键游标可重入；遇到旧索引与上一代盐不匹配或密文无法解密立即 fail-closed 并回滚当前批次。`unmapped>0` 时命令非零退出，必须保留上一代配置排查无法映射的旧行（例如从未记录可重建密文的历史键），不得关闭窗口。
4. **验收与关闭窗口**：再次执行 `rebuild-hmac` 确认 `updated=0`、`unmapped=0`；抽查设备/检测结果/处置/告警按新索引查询与 L3 授权明文查看正常，审计链校验 (`GET /api/v1/audit-records:verify`) 保持有效，`action.command_id` 与历史审计关联未被改写。随后从配置中移除 `L3_HMAC_PREVIOUS_*` 并滚动重启所有实例，确认无实例仍引用上一代盐。过渡列保留至后续 contract 发布再清理。
5. **回滚**：关闭窗口前如发现异常，可恢复上一代配置并重启（新写主列已切到新盐，切勿在未重建完成时直接把旧 salt 当作当前盐；必要时以备份恢复并按变更单记录影响面）。旧盐不匹配错误不得通过跳过校验或手工改行掩盖。

### 5.6 检测与规则治理

- **配置**：数据面 `DETECTION_RULES_PATH`（文件或目录；为空关闭检测）、`DETECTION_TENANT_ID`、`DETECTION_OUTBOX_TOPIC`（`detected.results`）、`DETECTION_OUTBOX_INTERVAL`/`BATCH_SIZE`、`DETECTION_STORE_ATTEMPTS`/`OUTBOX_PUBLISH_ATTEMPTS`/`BACKOFF`、`DETECTION_BUDGET`/`P95_BUDGET`、`DETECTION_RISK_WINDOW`（5m）、`DETECTION_SHADOW_MODE`（仅评估落结果/审计不处置）；`RULE_SYNC_ENABLED`、`RULE_SYNC_CONTROL_PLANE_URL`（默认复用 `AUTONOMY_CONTROL_PLANE_URL`）、`RULE_SYNC_INTERVAL`（30s，本地 Compose 5s）、`RULE_SYNC_STATE_PATH`、`RULE_SYNC_ACTUAL_SNAPSHOT_PATH`；`BEHAVIOR_BASELINE_URL`/`BEHAVIOR_MODEL_NAME`/`BEHAVIOR_TIMEOUT`。
- **规则生命周期**：门户 `/rules` 编辑 DSL → 校验 → 影响面评估 → 选择下发模式（`FULL/INCREMENTAL/CANARY/SCHEDULED`、灰度比例、生效窗口）→ 阻断类规则需审批 → 发布 → 区域 ACK/对账；发布人 ≠ 审批人（否则 422 `SELF_APPROVAL_FORBIDDEN`）；独立审批记录 `rule_release_approval`（`GET /api/v1/rules:releases/{releaseId}/approvals`）；灰度/增量失败 ACK 自动 `PAUSED` 并写 `rule.release.paused`；停用/回滚写审计。
- **数据面热生效**：周期拉取 `GET /api/v1/rules:desired-state`；仅 `DISTRIBUTING/ACKED/ACTIVE` 且在生效窗口内、DSL 合法、canonical checksum 一致（SHA-256）才编译热替换；`CANARY/INCREMENTAL` 按 `sha256(ruleId|deviceIdHash) % 100 < canaryPercent` 稳定分桶；`PAUSED/FAILED`/编译失败不降级已生效版本；`EffectiveUntil` 到期回退上一版本并 ACK `outcome=EXPIRED`；失败 `outcome=FAILED` 带幂等重试；状态持久化到 `rule-sync-state.json` 与 `actual.json`。
- **规则样本抽取**：门户 `/rules` 或 `POST /api/v1/rule-samples:extract`（`rule:read` 且下游 ADMIN/OPERATOR/AUDITOR，写 `rule.sample.extract` 审计，需 `Idempotency-Key`）；仅返回脱敏摘要与设备 HMAC。
- **发布冻结**：SLO 错误预算耗尽或手动冻结时 `409 RELEASE_FROZEN`；回滚保持可用；紧急变更需 ADMIN + 变更单并写 `release.freeze.override` 审计。
- **验证**：`/rules` 校验/审批/灰度/停用/回滚/对账；`GET /api/v1/rules:diff` 一致；数据面 ACK/`actual.json`；审计 `rule.release.*`；发布人/审批人分离与 422。

### 5.7 策略与名单

- **策略**：门户 `/policies` 定义策略名称/优先级（数值小者优先）/动作与目标/审批要求/匹配规则或风险/发布模式/绑定（区域、设备组、生效窗口）；同优先级冲突拒绝优先于放行；禁用/对账写审计 `policy.*`；回滚到历史版本后等待区域对账一致。
- **名单**：门户 `/lists` 支持精确/模式/正则/CIDR；新建（区域/生效窗口/到期）、批量导入 CSV/TSV/JSON/XLSX（XLSX 为 base64/data URL 前缀，回执含行号/原因，不回显 L3 明文）、按条目/值解封（原因 1–500 字）、应急批量撤销（全部 ACTIVE 或指定条目 ID，原因必填，版本递增并写审计）、DEK 轮换、到期回收、停用（软删除，不物理删除）；导出脱敏 CSV（占位 + HMAC，最多 10000 条，写审计）。
- **配置开关**：`LISTS_ENABLED=true`（缺失接口 404）、`LISTS_REGION_KEY_ID`/`LISTS_REGION_KEY_IDS`（UUID/keyId 映射，非法启动 fail-closed）、`LISTS_CACHE_SIZE`（128）、`LISTS_REDIS_ADDR`/`PASSWORD[_FILE]`/`DB`（跨副本版本失效）；自动拉黑 `AUTO_BLOCK_ENABLED`（false）、`AUTO_BLOCK_LIST_ID`（启用必填）、`AUTO_BLOCK_FIELD`（`ip`/`mac`）、`AUTO_BLOCK_TTL`（`24h`，1m–30d）、`AUTO_BLOCK_COMPLIANCE`（true）、`AUTO_BLOCK_THREAT_RULES`、`AUTO_BLOCK_BEHAVIOR_ANOMALY`（false，模型异常默认只告警）。
- **数据保护**：名单条目仅存密文与 HMAC；按名单版本 DEK + 目标区域 KEK 封装跨域信封加密；非目标区域无法解封；缓存解封明文仅在区域进程内存，不落盘/不写 Redis；Redis 失效事件只删除不高于事件版本的缓存。
- **验证**：导入回执/解封/撤销/轮换/回收；区域检测不再命中已撤销/解封条目；`/audit` 查 `list.*` 与区域审计链。

### 5.8 处置执行与审批

- **动作模型**：`BLOCK/ALLOW/QUARANTINE/RATE_LIMIT/PORT_ISOLATE/VLAN_MOVE`；指令带 `command_id` 幂等、指数退避重试（含抖动）、死信、按设备熔断、回读校验失败补偿回滚并告警；支持准入联动（802.1X/MAB/Portal、RADIUS CoA、DHCP 强制、隔离 VLAN）与设备配置快照/差异/一键恢复。
- **审批配置**：`ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS`（默认 2，仅 1/2；同一审批人重复提交幂等不计第二人）、`ENFORCEMENT_SINGLE_OPERATOR_MODE`（false；启用时阈值降为 1 且必须提交 `changeTicket`，生产启用需变更单授权）、`ENFORCEMENT_APPROVAL_TTL`（24h，逾期转 `REJECTED/EXPIRED` 不可执行）、`ENFORCEMENT_EFFECTIVE_WINDOW`（24h，到期自动回滚并写审计，续期需重新审批）、`ENFORCEMENT_WORKER_INTERVAL`（2s）、`ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD`（5）、`ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT`（30s）。
- **生产建议**：保持双人复核与 `ENFORCEMENT_SINGLE_OPERATOR_MODE=false`；高风险动作审批前核对设备/动作/影响范围；回滚前确认无进行中的阻断指令；禁止重复下发同一 `command_id`；批量误阻断立即急停/只读并按 §7.5。
- **验证**：`/actions` 待审批/通过/拒绝/生效/回滚；`/api/v1/enforcement/stats` 成功率；审计与 `action_approval`；设备回读结果。

### 5.9 告警、通知与维护窗口

- **告警生命周期**：NEW → ACKNOWLEDGED → ESCALATED → RESOLVED → CLOSED；非法迁移 409；来源含处置执行/对账/投递通知/证书/容量/接入/审计/平台；门户 `/alerts` 支持筛选、详情、事件时间线、确认/升级/解决/关闭、维护窗口与抑制规则、误报标记。
- **升级与通知配置**：`ALERT_WORKER_INTERVAL`（2s）、`ALERT_ESCALATE_HIGH`/`CRITICAL`（15m/5m）、`ALERT_ESCALATE_HIGH_SECOND`/`CRITICAL_SECOND`（30m/15m）、`ALERT_ESCALATION_TARGETS`（`HIGH=区域负责人别名,中心值班别名;CRITICAL=一级,二级`）、`ALERT_ESCALATION_CHANNELS`（按级别/升级等级选渠道）、`ALERT_NOTIFY_MAX_ATTEMPTS`（3）、`ALERT_NOTIFY_BACKOFF`（1s）、`ALERT_NOTIFY_CHANNELS`（`webhook,email,sms,im,log` 顺序，未配置显式渠道启动失败，失败按顺序降级最后 `log`）。
- **渠道配置**：
  - Webhook：`ALERT_WEBHOOK_URL`、`ALERT_WEBHOOK_TIMEOUT`（3s）、`ALERT_WEBHOOK_SECRET[_FILE]`（HMAC-SHA256，`X-TCGP-Timestamp`/`X-TCGP-Signature`）。
  - Email：`ALERT_EMAIL_SMTP_ADDR`、`ALERT_EMAIL_FROM`、`ALERT_EMAIL_TO`、`ALERT_EMAIL_TIMEOUT`（5s）、`ALERT_EMAIL_USERNAME`、`ALERT_EMAIL_PASSWORD[_FILE]`（STARTTLS 最低 TLS 1.3、AUTH PLAIN）。
  - SMS/IM：`ALERT_SMS_URL`/`TIMEOUT`/`SECRET[_FILE]`、`ALERT_IM_URL`/`TIMEOUT`/`SECRET[_FILE]`（POST 摘要 JSON，`X-TCGP-Channel`）。
  - 模板：`ALERT_NOTIFY_TEMPLATES`/`_FILE`（`default/email/webhook/sms/im/log` 的 `subject/body` 占位符）。
- **维护窗口/抑制**：`ALERT_MAINTENANCE_WINDOWS`/`_FILE`（JSON 数组，字段 `name/startsAt/endsAt/sources/levels/kinds/note`，窗口内保留告警与审计、延迟通知到窗口结束补发并写 `alert.notification.deferred`）；运行期 `GET/POST/DELETE /api/v1/alert-maintenance-windows`；抑制规则按设备摘要/规则 ID/动作类型起止时间；维护窗口不超过 30 天，禁止长期静默 P0/P1。
- **平台运维告警**：`ALERT_CAPACITY_BACKPRESSURE_THRESHOLD`（1000）、`ALERT_CAPACITY_DLQ_THRESHOLD`（100）、`ALERT_CERT_WARNING`（720h）、`ALERT_CERT_FILES`、`ALERT_PLATFORM_OPS_INTERVAL`（30s）、`ALERT_DISK_PATHS`、`ALERT_DISK_WARNING_RATIO`/`CRITICAL_RATIO`（0.80/0.90）、`ALERT_ERROR_RATE_THRESHOLD`/`MIN_SAMPLES`（0.02/20）。
- **验证**：`scripts/release/observability-drill.sh` 覆盖 Prometheus/Alertmanager、签名 Webhook 失败重试降级、维护窗口延迟通知、死信容量告警与静默；`/alerts` 时间线与投递状态；`NOTIFICATION_FAILED` 告警需人工确认。

### 5.10 审计、归档与报表

- **审计**：控制面与区域审计链按 `region:<region_id>` 分链，序号从 1 递增，`hash=SHA256(prev_hash+canonical(record))`；`GET /api/v1/audit` 聚合双链并支持时间/用户/动作/资源/决策/traceId/设备摘要/命令资源过滤；`GET /api/v1/audit:verify` 分别返回控制面与区域链结果；写入失败进入有界重试队列并触发 `AUDIT_WRITE_FAILED`/`AUDIT_RETRY_FAILED`，每小时校验篡改触发 `AUDIT_CHAIN_TAMPERED`；查询本身也写审计。
- **归档/WORM/导出**：门户 `/audit` 支持刷新/校验归档、区域根哈希锚点连续性、删除证明列表、立即归档（仅 ADMIN）、到期删除审批（必填审批编号与用途，仅到期归档与已过期热数据，生成不可变删除证明）、审计导出（筛选条件 + 审批编号/用途，返回水印、HMAC-SHA256 签名、链域根哈希与导出记录预览）；导出写审计。
- **配置开关**：`AUDIT_STORE=postgres`；数据面 `AUDIT_ARCHIVE_ENABLED=true`、`AUDIT_ARCHIVE_STORE=file`、`AUDIT_ARCHIVE_WORM_DIR`、`AUDIT_ARCHIVE_STATE_DIR`、`AUDIT_ARCHIVE_CONTROL_PLANE_URL=https://control-plane:8443`；持久化目录需 UID 65532 可写。保留策略按系统设计（在线热数据 180 天、WORM 归档默认 3 年可配 1/3 年）。
- **报表**：`/reports` 查询聚合指标（合规率/覆盖率/处置率/误报率）与规则维度、区域对比（ADMIN 可见同租户其他区域，非 ADMIN 仅当前区域）、导出（需审批编号/用途，水印/签名）、订阅（每小时/每天/每周、IANA 时区、渠道 `LOG/WEBHOOK/EMAIL/IM`、立即投递/启停/编辑/运行记录/失败重试）；仅聚合不含设备/IP/MAC/主机名明细。
- **验证**：`/audit` 验链/归档校验/导出；`audit:verify` 双链有效；导出文件带水印/签名并写审计；`/reports` 订阅投递与失败告警。

### 5.11 模型治理与行为基线

- **服务**：`algorithm`（role=algorithm）端口 8082，`GET /api/v1/health`；`BEHAVIOR_MODEL_NAME`（`behavior-baseline`）、`BEHAVIOR_TIMEOUT_MS`（100）、`BEHAVIOR_REGISTRY_DIR`（`/var/lib/tcgp/algorithm/registry`）、`PYTHONDONTWRITEBYTECODE=1`；`registry.existingClaim` 生产必填；`existingSecret` 默认 `tcgp-algorithm-secrets` 提供 `BEHAVIOR_SIGNING_KEY`。
- **训练/漂移**：`training.enabled=true`（默认每日 02:00，读取 ConfigMap `tcgp-algorithm-training` 的 `training-config.json`，调用 `python -m tcgp_algorithm.trainer` 注册 CANDIDATE，样本不足可 `fallbackSamples`/`fallbackGroupKey`）；`drift.enabled=false` 默认关闭，准备 `tcgp-algorithm-drift` ConfigMap `drift-config.json` 后开启，调用 `python -m tcgp_algorithm.drift` 写漂移审计并触发越界告警/自动回滚。
- **路由与安全**：门户 `/models` 注册版本（名称/版本/分组键/特征版本/校验和 64 位十六进制/签名/负责人/指标 JSON）、发布（CANARY 需设备组或比例；PRODUCTION）、回滚、记录漂移（PSI/KL/阈值）、路由解析；模型异常默认只告警（`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`，`action=ALERT_ONLY`），漂移越界按路由自动回滚（如有上一稳定版本）否则仅告警；数据面算法不可用时降级为仅规则判定（`BEHAVIOR_TIMEOUT` 100ms）。
- **验证**：`/models` 版本/路由/漂移；`GET /api/v1/models/{name}:routing?deviceGroup=`；审计 `model.*`；算法不可用时数据面仍可检测（规则降级）。

### 5.12 区域自治与对账

- **能力**：中心不可达时区域按最后已知缓存继续本地检测/处置并缓冲事件；恢复后按版本对账，差异可自动追平，冲突需 ADMIN/OPERATOR 人工确认（幂等，仅标记并写审计，不自动覆盖区域版本）；联邦查询下推只返回聚合，不返回明细。
- **配置**：`AUTONOMY_ENABLED=true`、`AUTONOMY_CONTROL_PLANE_URL=https://control-plane:8443`、`AUTONOMY_SNAPSHOT_DIR`、`AUTONOMY_ACTUAL_SNAPSHOT_PATH`；依赖内部 mTLS + API Key；规则同步/急停同步/审计锚定/节点注册 URL 同样指向 8443。门户 `/autonomy` 与 `/federation`。
- **接口**：控制面 BFF `GET /api/v1/regions/{regionId}/autonomy/status`、`GET .../diff`（CSV，写 `autonomy.diff.export`）、`POST .../reconcile`、`POST .../conflicts/{ruleId}:confirm`；数据面 `POST /api/v1/autonomy/reconcile`、`GET /api/v1/autonomy/status`、`GET /api/v1/autonomy/diff`、`POST /api/v1/autonomy/conflicts/{ruleId}:confirm`（要求租户/区域上下文一致）。
- **处置**：状态 `ONLINE/OFFLINE/OUT_OF_SYNC`、期望/实际版本、差异、连续失败次数（阈值 3）、离线时长与缓冲；中心不可达时确认控制面/网络，区域保持本地闭环，不手工改本地策略；恢复后触发对账/等待周期；冲突人工确认前核对 ruleId/版本/校验和/影响与风险；验证 `inSync=true`、连续失败清零、审计 `autonomy.*`、补传无重复/丢失。
- **边界**：本地确定性 72 小时断网演练见 [dev-verification-records.md](dev-verification-records.md) §4.3；目标环境真实 72 小时断网与 5 分钟对账归 M6。

### 5.13 门户与 BFF

- **能力**：门户静态托管 + `/api` 反向代理；OIDC 会话；SSE 实时事件流（告警/处置/节点摘要，断线 1s–30s 退避并轮询降级）；品牌/主题/文案/通知模板/术语表配置（按租户/区域持久化并写审计）；中英文与 UTC/本地时区切换；18 个业务页面（见 [user-manual.md](user-manual.md)）。
- **配置**：Helm `center-frontend.yaml` 中 `config.CONTROL_PLANE_URL=http://tcgp-control-plane:8080`；Ingress host/TLS/`cert-manager.io/cluster-issuer`；D 网关 `gateway-nginx.conf` 与 `tls_cert`/`tls_key`；前端构建生产不发布 source map，Nginx 统一安全头/CSP/RUM；`VITE_RUM_ENDPOINT` 可选上报（未配置仅内存缓冲），RUM 仅采集脱敏路径/状态码/耗时/错误摘要，不采集 L3 明文/请求体/堆栈。
- **生产建议**：真实 OIDC；`VITE_AUTH_MODE=dev-headers` 仅本地浏览器 smoke 显式构建，禁止生产/发布流水线；门户配置不得写入 L3 明文/密钥/内部地址；发布前执行前端 lint/typecheck/test/build/size:check/audit。
- **验证**：OIDC 登录/退出/会话刷新、SSE 状态（实时已连接/轮询降级）、18 页面访问、权限按钮禁用/只读提示、`/settings` 保存/发布/回滚审计；`/healthz` 与 `/api/v1/health`。

### 5.14 可观测性与巡检

- **指标/日志/追踪**：控制面 `/actuator/prometheus`、`/api/v1/metrics`（`rulesTotal`、`reconciliationDiff`）；数据面 `/api/v1/metrics`（`throughput`、`detection_latency`、`enforcement`、`ingest_events_total`、`detection_outbox_*`、`enforcement_*`、`ingest.shed`）；结构化日志与 W3C `traceparent`/`X-Trace-Id`，响应回写 `X-Trace-Id`，日志 MDC `traceId`，日志脱敏；Prometheus 抓取 `deploy/observability/prometheus/{prometheus,alerts,recording}.yml`，Grafana 看板 `tcgp-slo.json`；ServiceMonitor（`serviceMonitor.enabled=false` 默认；安装 CRD 后开启，control-plane 路径 `/actuator/prometheus`、data-plane `/metrics`，frontend 不得启用）。
- **SLO/发布冻结**：`GET /api/v1/slos`、`POST /api/v1/slos:evaluate`（ADMIN）、`GET/POST /api/v1/release-freeze`；预算耗尽自动冻结（恢复 10% 滞回自动解除或 ADMIN 手动解除并写审计）；`SLO_STORE`（默认 postgres，demo/测试 memory）、`SLO_PROMETHEUS_URL`、`SLO_EVALUATION_SCOPES`、`SLO_WORKER_ENABLED`、`SLO_EVALUATION_INTERVAL_MS`。
- **自动巡检**：`INSPECTION_ENABLED`（false）、`INSPECTION_INTERVAL`（1h）、`INSPECTION_REPORT_DIR`（`.artifacts/inspection`；Compose/staging `/tmp/inspection`）；巡检项 `certificate`（≤7 天 FAIL、预警窗口 WARN）、`disk`（按 `INSPECTION_DISK_PATHS`/阈值）、`backlog`（outbox/死信/待发告警）、`reconcile`（未对账 WARN、OFFLINE 或连续失败 ≥3 FAIL、差异 WARN）、`backup`（最近产物年龄，未配置 SKIPPED、不可访问/超龄 FAIL）；`INSPECTION_CERT_FILES`/`CERT_WARNING`、`INSPECTION_BACKLOG_WARN/FAIL`、`INSPECTION_BACKUP_DIR`/`MAX_AGE`（36h）；报告 `inspection-<YYYY-MM-DD>.json` 与 `latest.json`（原子替换、`0640`），写 `inspection.report.generated`；接口 `GET /api/v1/inspections/latest`、`GET /api/v1/inspections/{YYYY-MM-DD}`、`POST /api/v1/inspections:run`（ADMIN/OPERATOR）。
- **本地演练**：`scripts/release/observability-drill.sh`、`deploy/compose/docker-compose.dev.yml --profile observability`；外部 APM/告警通道现场接入归 M6。

### 5.15 备份、归档与灾备

- **备份范围**：PostgreSQL `tcgp_control`/`tcgp_data` 为事实源；Kafka 可回放；Redis 仅缓存/协调（如启用需持久化与备份）；Secret/TLS 私钥/密钥不包含在数据库备份中，另行加密备份；备份目录权限受控、校验和与 `manifest.txt`（`secrets_included=false`）；区域备份保留在区域域内，不跨域汇聚原始明细。
- **形态 D**：`backup-compose.sh`（默认 `.artifacts/compose-backups/<UTC>/`，`BACKUP_DIR` 可指定；`BACKUP_KEEP=14`）与 `restore-compose.sh`（`CONFIRM_RESTORE=1`；默认只恢复数据库不启动应用；`RESTORE_START_SERVICES=1` 可自动启动）详见 §6.6.2。
- **形态 E**：`backup-k3s-single.sh`/`restore-k3s-single.sh` 使用临时 Pod、迁移 Secret `FLYWAY_URL` 与 `tcgp-db-backup` 管理账号；默认恢复先缩容三角色（`RESTORE_STOP_APPS=1`），恢复后不自动启动（`RESTORE_START_APPS=1` 或手工 scale）；详见 §6.6.3。
- **A/B/C**：按目标中间件执行逻辑备份或物理基础备份 + WAL 归档/PITR；控制面与各区域库分别备份；恢复先隔离实例验证再切换；Kafka topic/分区/消费者位点与 Outbox 检查；恢复后健康、迁移幂等、RLS 反例、审计链与主链 smoke 验证；目标 RPO ≤5min/RTO ≤30min 由 M6 现场验证。详见 §6.6.1。
- **归档**：审计 WORM/对象存储版本化与生命周期、删除证明；`AUDIT_ARCHIVE_*` 见 §5.10；归档/删除审批与审计留痕；目标环境 WORM 验收归 M6。

### 5.16 功能开关与依赖速查矩阵

| 功能 | 关键开关/配置 | 默认 | 依赖 | 缺失/异常表现 |
|---|---|---|---|---|
| 名单管理 | `LISTS_ENABLED`、`LISTS_REGION_KEY_ID[S]`、`LISTS_CACHE_SIZE`、`LISTS_REDIS_*` | 视部署模板；D 模板 true | Vault Transit、区域 DB、可选 Redis | 门户 `/lists` 接口 404；启动校验失败 |
| 区域自治/对账 | `AUTONOMY_ENABLED`、`AUTONOMY_SNAPSHOT_DIR`、`AUTONOMY_CONTROL_PLANE_URL` | 视模板；D 模板 true | 内部 mTLS + API Key、可写目录 | `/autonomy` 404 或 OFFLINE/401 |
| 数据源/采集任务 | `DATASOURCE_ENABLED`、`DATASOURCE_SCHEDULER_INTERVAL`（30s） | 视模板；D 模板 true | 区域 DB、协议插件 | `/datasources` 404；任务不执行 |
| 审计归档 | `AUDIT_ARCHIVE_ENABLED`、`AUDIT_ARCHIVE_STORE=file`、`AUDIT_ARCHIVE_WORM_DIR`、`AUDIT_ARCHIVE_STATE_DIR`、`AUDIT_ARCHIVE_CONTROL_PLANE_URL` | 视模板；D 模板 true | 可写持久目录、内部 mTLS/API Key | `/audit` 归档 404/401；归档失败告警 |
| 规则同步 | `RULE_SYNC_ENABLED`、`RULE_SYNC_CONTROL_PLANE_URL`、`RULE_SYNC_INTERVAL`、`RULE_SYNC_STATE_PATH` | 需显式启用（Compose 本地启用） | 内部 mTLS/API Key、可写状态目录 | 规则不热生效/对账差异 |
| 行为基线 | `BEHAVIOR_BASELINE_URL`、`BEHAVIOR_MODEL_NAME`、`BEHAVIOR_TIMEOUT`、`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`、`registry.existingClaim`、`training/drift` | 区域生产基线启用 URL、默认只告警 | 算法服务/PVC/签名 Secret | 算法不可用降级为仅规则判定；无 PVC 渲染失败 |
| 告警通知 | `ALERT_NOTIFY_CHANNELS`、各渠道 URL/Secret、模板、维护窗口/抑制 | 默认 log 渠道 | 外部通道可达、Secret | 通知失败产生 `NOTIFICATION_FAILED` 告警并降级 |
| 自动巡检 | `INSPECTION_ENABLED`、`INSPECTION_INTERVAL`、`INSPECTION_REPORT_DIR` | false | 可写报告目录、证书/备份路径 | 无巡检报告；告警项 SKIPPED |
| 自动拉黑 | `AUTO_BLOCK_ENABLED`、`AUTO_BLOCK_LIST_ID`、`AUTO_BLOCK_FIELD`、`AUTO_BLOCK_TTL`、`AUTO_BLOCK_COMPLIANCE`、`AUTO_BLOCK_THREAT_RULES`、`AUTO_BLOCK_BEHAVIOR_ANOMALY` | false / 空 / `ip` / `24h` / true / 空 / false | 目标名单、名单功能 | 启用缺 LIST_ID 启动失败；行为异常不自动拉黑 |
| 内部 mTLS/API Key | `internalMtls.enabled`、`existingSecret`、`controlPlaneURL`、`AUTH_API_KEY_REQUIRE_MTLS=true` | 生产基线启用 | 证书/API Key Secret、网络 8443 | 内部调用 401、自治 OFFLINE、审计锚定失败 |
| OIDC 登录 | `AUTH_OIDC_ENABLED`、`AUTH_OIDC_*`、`AUTH_OIDC_CLIENT_SECRET` | 生产启用 | 企业 IdP、HTTPS/回调域名 | 未启用 fail-closed 401；回调失败无法登录 |
| Vault/KMS | `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID`、`L3_VAULT_ADDR`、token 文件 | 生产必须 vault | Vault Transit 可达、token 有效 | 启动/读写 fail-closed，不回落 fake |
| 审计/告警/报表 | `AUDIT_STORE=postgres`、`SLO_*`、`ALERT_*` | 生产 postgres | PostgreSQL、Prometheus（SLO） | 审计失败告警；SLO 无数据 |
| 门户配置/实时 | 前端 `CONTROL_PLANE_URL`、OIDC、SSE 代理 | 生产 OIDC | 控制面、网关/代理支持 SSE | 页面 401/502/504；实时降级轮询 |


---

## 6. 日常运维与健康检查

### 6.1 健康检查端点与分形态命令



| 组件 | 端点 | 期望 |
|---|---|---|
| 控制面 | `GET /api/v1/health` | HTTP 200，`status=UP` |
| 控制面 | `GET /actuator/health` | HTTP 200，`status=UP` |
| 数据面 | `GET /api/v1/health` | HTTP 200，`status=UP` |
| 控制面 | `GET /api/v1/metrics` | HTTP 200，含 `rulesTotal`、`reconciliationDiff`（需租户/区域上下文） |
| 数据面 | `GET /api/v1/metrics` | HTTP 200，含 `throughput`、`detection_latency`、`enforcement` |
| 门户/网关 | `GET /healthz` | HTTP 200，返回 `ok` |
| 冒烟 | `make smoke` | 健康端点 + 真实主链 E2E 均 PASS |

```bash
curl -fsS "$CONTROL_URL/api/v1/health" | jq .
curl -fsS "$CONTROL_URL/actuator/health" | jq .
curl -fsS "$DATA_URL/api/v1/health" | jq .
curl -fsS "$DATA_URL/api/v1/metrics" | jq .
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN'   "$CONTROL_URL/api/v1/metrics" | jq .
```



**本地开发 Compose**

```bash
docker compose -f deploy/compose/docker-compose.dev.yml ps
curl -fsS http://127.0.0.1:18080/api/v1/health
curl -fsS http://127.0.0.1:18081/api/v1/health
curl -fsS http://localhost:15173/healthz
```

**形态 D（Compose 单机受限生产）**

```bash
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" ps
curl -fsS http://127.0.0.1/healthz
curl --cacert /etc/tcgp/secrets/tls_cert -fsS https://<domain>/api/v1/health
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE"   exec -T frontend wget -qO- http://data-plane:8081/api/v1/health
```

**形态 E / A/B/C（K8s/K3s）**

```bash
KUBE_CONTEXT=<context>; NAMESPACE=tcgp
kubectl --context "$KUBE_CONTEXT" -n "$NAMESPACE" get pods,svc
kubectl --context "$KUBE_CONTEXT" -n "$NAMESPACE"   rollout status deploy/tcgp-control-plane --timeout=120s
kubectl --context "$KUBE_CONTEXT" -n "$NAMESPACE"   port-forward svc/tcgp-control-plane 18080:8080
# 另一终端：
curl -fsS http://127.0.0.1:18080/api/v1/health
```

### 6.2 指标、日志、追踪与告警

| 指标/字段 | 来源 | 用途与关注点 |
|---|---|---|
| `ingest_events_total{stage}` | 数据面 `/metrics` | 采集吞吐、死信、限流、背压、摘流 |
| `detection_latency_seconds`、`detection_errors_total`、`detection_outbox_*` | 数据面 | 检测 P95 时延、失败与外发积压 |
| `enforcement_commands_total{outcome}`、`enforcement_success_rate`、`enforcement_reconciliation_differences_total` | 数据面 | 处置成功/失败/回滚与回读补偿 |
| `tcgp_rules_total`、`tcgp_reconciliation_diff` | 控制面 | 期望规则数、区域同步差异 |
| `up{job}`、`http_server_requests_seconds` | Prometheus/Actuator | 抓取可用性与接口时延 |
| `traceId` / W3C `traceparent` | 控制面/数据面日志与响应头 | 跨服务关联排查；日志中 MAC/IP/hostname 等应脱敏 |

- 追踪：入口读取 `traceparent` 或 `X-Trace-Id`，非法值忽略并由请求号兜底；响应回写 `X-Trace-Id`，日志 MDC 字段 `traceId` 可关联。排查时记录 traceId，不记录请求体和 L3 明文。
- 本地可观测栈：Prometheus 抓取 `data-plane`、`control-plane-runtime`、`control-plane-business`，告警规则在 `deploy/observability/prometheus/alerts.yml`，记录规则 `recording.yml`，看板 `TCGP 核心 SLO`。

### 6.3 自动巡检与报告

- 自动巡检报告：`INSPECTION_ENABLED=true` 时按 UTC 日期幂等生成（默认每小时调度/启动生成，同日不重复写审计），输出到 `INSPECTION_REPORT_DIR/inspection-<YYYY-MM-DD>.json` 与 `latest.json`，并写区域审计 `inspection.report.generated`。
- 巡检项与阈值：`certificate`（过期/剩余 ≤7 天 FAIL、预警窗口 WARN）、`disk`（按 `INSPECTION_DISK_PATHS`/阈值分级）、`backlog`（outbox、死信、待发告警）、`reconcile`（未对账 WARN、OFFLINE 或连续失败 ≥3 FAIL、差异 WARN）、`backup`（最近产物年龄，未配置 `SKIPPED`、不可访问/超龄 FAIL）。单项无数据源时标记 `SKIPPED`，整体取最严重等级。
- 只读接口（数据面内部端口，按部署形态访问）：
  - `GET /api/v1/inspections/latest`、`GET /api/v1/inspections/{YYYY-MM-DD}`；
  - `POST /api/v1/inspections:run`（`ADMIN`/`OPERATOR` 立即重新生成当日报告）。
- 验证告警链路：`bash scripts/release/observability-drill.sh` 覆盖 Prometheus/Alertmanager 抓取、告警规则、签名 Webhook 失败重试降级、维护窗口延迟通知、死信容量告警与静默；证据归档 `.artifacts/m2-03-obs/`。外部商业 APM/告警通道仍属 M6 现场接入。

### 6.4 健康检查失败速查

| 现象 | 首查 | 下一步 |
|---|---|---|
| 控制面 `/api/v1/health` 非 200 / 超时 | 容器/Pod 状态、最近发布、数据库连接与日志 | 按 RB-OPS-01 停止变更并回滚/修复；必要时摘流或只读 |
| 数据面 `/api/v1/health` 非 200 | 容器/Pod 状态、配置加载（Vault/Kafka/Postgres）、日志 | 按 RB-OPS-02 处置；异常自动处置时先急停（§7.5） |
| 门户首页正常但 `/api` 401/503/504 | 控制面健康、网关/Ingress、OIDC 配置与时钟 | 按 §8.3.5 排查认证与代理；IdP 故障走 §5.1.1 |
| `/api/v1/metrics` 401/403 | 是否缺少租户/区域上下文或角色权限 | 补 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`（仅可信头模式）或使用已认证会话 |
| 检查超时但无 5xx | 抓包/代理超时、线程池/连接池、数据库慢查询 | 检查请求耗时与资源；按对应告警 Runbook 止损 |

### 6.5 证书、密钥、账号权限与轮换

#### 6.5.1 证书、密钥与账号权限管理


| 对象 | 轮换/复核周期 | 操作入口与步骤 | 证据与回滚 |
|---|---|---|---|
| Ingress/网关 TLS 证书 | 到期前 30 天预警、到期前完成续期 | §7.1.1、§4.1、§4.2；cert-manager/网关证书更新后重载并验证证书链 | 证书指纹、配置变更记录、旧证书保留窗口 |
| 企业 IdP 客户端密钥/OIDC Secret | 按企业策略；泄露立即轮换 | Secret 更新（`oidc_client_secret`/K8s Secret）并重启控制面，验证登录/退出与审计 | 登录验证记录、轮换工单；不记录密钥值 |
| 机器身份 API Key 与内部 mTLS 证书 | 默认 180 天强制过期；证书到期前 30 天预警；泄露/到期立即吊销或轮换 | 形态 D 见 §4.1；E/A/B/C 已内置 `internalMtls` 装配（#410，见 §4.2）：更新 `tcgp-data-plane-internal-mtls` 的 `control_plane_api_key`/客户端证书/私钥及 `tcgp-control-plane-internal-mtls` 服务端证书/私钥后滚动重启控制面与数据面；开发态 API Key 管理接口见 [dev-verification-records.md](dev-verification-records.md) §4.10 | 吊销/轮换审计 `auth.api_key.*`、mTLS 验证、旧证书保留窗口 |
| 名单区域 DEK | 按密钥策略；泄露/到期立即轮换 | 门户 `/lists` →「轮换 DEK」或受控接口（§9.4） | 版本递增、旧版本读取窗口、`list.*` 审计 |
| 设备/字段 HMAC 盐 | KMS 密钥策略轮换；使用双写窗口 | §5.5.2 `rebuild-hmac` 双写与索引重建 | 新旧盐配置、`unmapped=0`、审计与校验 |
| Vault/KMS 租户主密钥 | 按组织密钥策略 | Vault Transit 轮换/历史读取；§5.5.1 接入清单 | Vault 审计、fail-closed 验证、轮换记录 |
| Break-glass 校验器 | 事件结束立即更换并禁用开关 | §5.1.1 生成校验器、双人审批、激活、吊销、收尾 | 审批单、P1 告警、操作审计、24h 内复核 |
| 账号与权限 | 每季度复核；离职/转岗当日回收 | 企业 IdP 组映射调整、重新登录验证；禁止共享账号 | 复核记录、回收工单、访问审计 |

- 任何证书/密钥/令牌/口令不得写入仓库、日志、命令历史、工单或截图；仅使用受控 Secret 挂载/企业 KMS/Vault。
- 轮换前确认回滚与旧密钥/证书可用窗口；轮换后按对应 Runbook 验证服务健康、审计与业务主链；失败时恢复上一版本配置并排查，不通过关闭校验绕过。


#### 6.5.2 账号与权限运维


- 最小权限：默认只读，按岗位授予 OPERATOR/AUDITOR/ADMIN；管理员/审计员须完成 MFA（`amr` 含 `mfa`/`otp`/`webauthn`/`hwk`）；ADMIN 组必须独占。
- 用户与组由企业 IdP 管理，平台无用户 CRUD/口令存储（ADR-0011/0014）；`/access` 仅只读展示角色矩阵与 OIDC 组映射。
- 离职/转岗当日回收 IdP 组与相关 Secret；每季度复核账号、API Key、break-glass 状态与审计异常访问；发现共享账号或异常授权立即吊销并按事件管理处置。


#### 6.5.3 证书、密钥与账号权限巡检步骤


```bash
# 1) 自动巡检报告（按数据面内部端口部署形态访问，带租户/区域上下文）
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  "$DATA_URL/api/v1/inspections/latest" | jq .
# 立即重新生成当日报告（ADMIN/OPERATOR）
curl -fsS -X POST -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' \
  "$DATA_URL/api/v1/inspections:run" | jq .
```

- 证书：检查巡检报告 `certificate` 状态与到期时间；接近到期按 §6.5.1 续期/替换并记录指纹与验证结果；本地/受控环境可用 `openssl x509 -noout -subject -enddate -fingerprint -sha256 -in <cert>`（只读取公钥证书，不输出私钥）。
- 密钥与账号：核对 §6.5.1 表中到期项、API Key 180 天有效期、DEK/ HMAC 盐轮换记录与 break-glass 状态；检查 `/audit` 中异常登录/失败/越权 DENY；每季度完成权限复核并留痕。
- 积压/对账：按 §8.3.4 与 §7.4.4 检查；备份目录权限 `0700`、备份产物 `secrets_included=false`、不得与 Secret 混放。


### 6.6 备份、恢复、重建与故障切换

#### 6.6.1 目标环境备份、恢复、重建与故障切换清单

> 边界：本节是选定部署形态（A/B/C，见 [deployment-topologies.md](deployment-topologies.md)）的目标生产形态环境操作约定与验证清单，尚未在目标集群/目标中间件上执行；本地 Compose 恢复演练证据（§4.4）与本地单节点 K3s 经验不等同于本节验收。托管或自建中间件的实际命令按最终选型替换，但前置检查、验证点、回滚与证据要求不得删减。所有连接串/密钥仅通过 Secret 或受控执行环境注入，不写入命令记录或仓库。

**前置检查（每次备份/恢复/切换前）**
- [ ] 确认操作窗口、变更单号、影响租户/区域、通知对象与回滚决策人；冻结规则/配置变更，避免备份与恢复期间期望状态漂移。
- [ ] 记录当前代码/Chart 版本、四个镜像 digest、迁移版本（控制面 2 / 区域 11）、Kafka topic 与分区、PostgreSQL 实例/角色、备份时间点与 RPO/RTO 目标。
- [ ] 只读校验：`GET /api/v1/health`、数据面 `/api/v1/health`、`GET /api/v1/audit:verify`（`valid=true`）、`GET /api/v1/rules:desired-state` 与区域 ACK、待处理审批/告警与 Outbox 积压；确认无进行中的阻断/回滚动作。
- [ ] 确认备份目的地可写且加密、密钥由 KMS/Secret 管理、备份保留策略与恢复权限已授权；禁止把备份与明文密钥放在同一存储。
- [ ] 确认目标 PostgreSQL 16、Kafka、可选 Redis（仅缓存/会话类用途，不作为唯一持久化）的恢复拓扑与连接 Secret 引用；按变更流程暂停非必要发布。

**备份步骤（按目标中间件选型执行其一并记录产物路径）**
```bash
# PostgreSQL 自建/可直连场景：逻辑备份（小-中规模）或物理基础备份 + WAL 归档（满足 RPO）
pg_dump --format=custom --no-owner --file="tcgp_$(date -u +%Y%m%dT%H%M%SZ).dump" "$PG_DSN"
# 校验备份可读与对象数量（不输出连接串/口令）：
pg_restore --list "tcgp_<timestamp>.dump" | wc -l

# 托管 PostgreSQL：按产品执行 PITR/快照/跨可用区备份，记录备份 ID、覆盖时间点与保留期；
# 控制面库与各区域库必须分别备份，区域备份保留在区域域内，不得跨域汇聚原始明细。
```
- [ ] Kafka：记录 topic、分区、消费者组与当前位点；按目标产品执行 topic 配置备份与多副本留存确认（消息保留期内不额外导出原始事件到中心）。
- [ ] 将备份 ID/路径、时间点、校验结果、执行人、变更单号与原始输出归档至受控归档位置（如 `.artifacts/m2-05/<run-id>/`），不写入仓库。

**恢复与重建步骤**
```bash
# 1) 在隔离恢复实例/新命名空间先恢复并验证，再切换流量（禁止直接覆盖生产实例）
pg_restore --clean --if-exists --no-owner --dbname="$TARGET_PG_DSN" "tcgp_<timestamp>.dump"
# 2) 确认迁移版本与角色边界：Flyway schema history、tcgp_migrate/tcgp_app 非 owner/非 BYPASSRLS、FORCE RLS 有效
# 3) 托管实例按产品控制台/API 执行 PITR 到指定时间点，记录 restore ID 与完成时间
```
- [ ] 恢复后执行迁移幂等校验与 RLS 反例（跨租户/区域 0 行）；确认 `tcgp_control` 与区域库表隔离、审计链锚点与 `audit_record` 连续。
- [ ] 重建/重新部署：按 `release-digests.txt` 的不可变 digest 使用同一 Helm/Argo CD 清单重建，迁移 Job 先于业务 Pod 成功；确认无 `latest`、明文密钥或测试桩配置。
- [ ] Kafka：确认 `detected.results` topic 分区与消费者组位点；消费方按 `result_id` 去重，禁止直接重置位点造成重复执行；检查 Outbox 未发布积压逐步归零。
- [ ] Redis 故障（如已启用）：确认只影响缓存/限流且可降级回源，不丢失审批、告警、审计或处置持久状态；恢复后清理陈旧缓存键。
- [ ] 故障切换（数据库主备/托管故障转移、Kafka broker 故障、节点故障）：触发或等待切换，观察连接重建、重试、告警与 `AUDIT_WRITE_FAILED`/`AUDIT_RETRY_FAILED`/`DataPlaneDown` 状态；记录切换耗时与数据损失窗口。

**恢复后验证与验收证据（中心 RPO ≤ 5min / RTO ≤ 30min；区域按 ADR-0007 3 节点或单节点正式风险接受）**
- [ ] 健康与主链：`/api/v1/health` UP，按 §7.2.2 执行四类 smoke（主链/授权/Web/恢复）或等价真实命令，留存当前 SHA、环境、命令与原始输出。
- [ ] 数据一致性：控制面/区域关键表行数与时间点对比、Outbox 无异常积压、设备/动作/告警状态与审计链 `valid=true`；抽查最近规则版本、审批记录与告警事件连续。
- [ ] 时延测量：记录从故障注入/备份时间点到可用与数据恢复完成的实际 RPO/RTO；未达标项建 Issue 并注明整改或正式豁免。
- [ ] 回滚方案：若恢复后发现数据或版本不一致，停止流量并回退到已验证的上一恢复点/不可变 digest；数据库迁移只允许向前兼容，不使用破坏性 down；回滚操作同样留原始输出与决策记录。
- [ ] 归档并更新 [recovery-drill.md](recovery-drill.md) 或新增目标环境演练报告（绑定 SHA、环境、命令、原始输出与边界），完成前方可关闭 M6 目标环境验收项。

#### 6.6.2 形态 D：Compose 单机受限部署备份与恢复（ADR-0009）

> 边界：脚本已在本地容器环境验证数据库初始化/迁移与备份恢复基本链路，尚未在目标主机完成演练；单机 D 不提供高可用。备份只覆盖 PostgreSQL `tcgp_control`/`tcgp_data`，不包含 Secret/TLS 私钥；Kafka/Redis 不作为唯一事实源（如后续启用 Redis，按 ADR-0007 补充备份）。

```bash
# 备份：默认写入 .artifacts/compose-backups/<UTC 时间戳>/，可通过 BACKUP_DIR 指定外部备份存储
COMPOSE_ENV_FILE=deploy/compose/prod/compose.env \
BACKUP_DIR=/var/backups/tcgp/compose \
  bash scripts/release/backup-compose.sh

# 恢复：必须显式确认；默认只恢复数据库，不自动启动应用
CONFIRM_RESTORE=1 \
COMPOSE_ENV_FILE=deploy/compose/prod/compose.env \
  bash scripts/release/restore-compose.sh /var/backups/tcgp/compose/<UTC 时间戳>
```

- 备份产物包含 `tcgp_control.dump`、`tcgp_data.dump`、`checksums.sha256` 与 `manifest.txt`；`manifest.txt` 明确 `secrets_included=false`，不得把 secret 与备份混放。备份目录按 `BACKUP_KEEP`（默认 14）保留最近目录，建议复制到独立加密存储。
- 恢复前确认已停止写入与变更窗口，`checksums.sha256` 校验通过；恢复使用 `pg_restore --clean --if-exists --exit-on-error`，完成后按 §4.1 启动应用并执行健康、TLS、主链 smoke、RLS/审计链与迁移幂等验证。需要自动启动应用可显式设置 `RESTORE_START_SERVICES=1`。
- 脚本仅校验备份/恢复与 Compose 配置，M2-05 负责本地脚本与演练，不替代 M6 目标环境 RPO/RTO 与故障切换演练；后续目标主机演练必须留存当前 SHA、命令、原始输出、备份校验与恢复耗时。

#### 6.6.3 形态 E：K3s 单节点备份与恢复（ADR-0010）

> 边界：使用临时 Pod、迁移 Secret 中的 `FLYWAY_URL`（仅取 JDBC 地址）与独立 `tcgp-db-backup` 中的管理账号执行 PostgreSQL 逻辑备份/恢复；备份只覆盖 `tcgp_control`/`tcgp_data`，不包含 Secret/TLS 私钥，不包含 Kafka/Redis 唯一事实源假设。当前已在本地单节点 k3d staging 完成备份-恢复演练（见 [recovery-drill.md](recovery-drill.md) §7.4 与 [staging-k3s.md](staging-k3s.md) §8.3）；目标主机仍待 M6 完成演练与 RPO/RTO/风险接受验收。

**前置检查**
- [ ] 确认变更单/维护窗口、已通知业务方、应用写入可停止（脚本会先缩容三角色为 0），并记录当前代码 SHA、四个镜像 digest、迁移版本（控制面 2 / 区域 11）与备份时间点。
- [ ] 确认 Secret `tcgp-db-backup` 存在且包含 `BACKUP_PGUSER`/`BACKUP_PGPASSWORD`（超级用户或 `BYPASSRLS`，仅临时 Pod 挂载，不挂载到应用）；迁移 Secret 仅提供 `FLYWAY_URL`，不读取迁移口令。
- [ ] 确认 `BACKUP_PG_IMAGE` 固定 `@sha256` digest，备份目录 `BACKUP_DIR` 具有 0700 权限且位于独立/受控存储；如外部源为 HTTP Pull fixture 或可重放队列，先冻结/清空源记录，避免恢复后立即重放备份时间点之后的输入。
- [ ] 只读确认备份前双链校验 `valid=true`、规则发布记录存在、Outbox 未发布积压为 0 并记录关键表计数。

**备份与恢复命令**

```bash
# 备份：需要固定 digest 的 postgres 客户端镜像与目标上下文
BACKUP_PG_IMAGE=postgres:16-alpine@sha256:<...> \
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
BACKUP_DIR=/var/backups/tcgp/k3s \
  bash scripts/release/backup-k3s-single.sh

# 恢复：默认先缩容三角色为 0（RESTORE_STOP_APPS=1），恢复后不自动启动；
# 确认数据后再设置 RESTORE_START_APPS=1 或手工 scale 回 1
CONFIRM_RESTORE=1 BACKUP_PG_IMAGE=postgres:16-alpine@sha256:<...> \
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  bash scripts/release/restore-k3s-single.sh /var/backups/tcgp/k3s/<UTC 时间戳>
```

**验证点**
- [ ] 备份产物包含 `tcgp_control.dump`、`tcgp_data.dump`、`checksums.sha256`、`manifest.txt`（`secrets_included=false`）；`sha256sum -c checksums.sha256` 通过；篡改任一 dump 后恢复脚本必须在校验阶段失败且不触碰集群。
- [ ] 恢复后三角色 Deployment 达到 Ready/健康检查通过；`tcgp_control`/`tcgp_data` 迁移数保持 2/11；关键表计数与备份时间点一致；备份后新增事件/动作被回退；原审计记录前缀指纹一致且双链校验 `valid=true`；规则发布记录保留。
- [ ] 恢复后可继续处置与审计：向真实入口发送新合成事件→检测结果→高风险动作审批→EFFECTIVE→终态命令审计与 Outbox 排空，且审计链保持有效。
- [ ] 记录备份/恢复耗时（本地 k3d 为约 68–69 s，含临时 Pod 调度与清理，不等同生产 RTO）；原始输出归档至 `.artifacts/m2-05-k3s/` 并绑定 SHA 与边界，存档前清理备份目录中的临时 Secret（脚本不写 Secret）。

**回滚**
- [ ] 恢复后发现数据或版本不一致：停止流量并重新使用上一已验证备份目录/不可变 digest 执行恢复；不要在未确认备份校验的情况下重复覆盖。恢复前保留当前备份目录；数据库迁移仅允许前向兼容，禁止破坏性 down。回滚操作同样留原始输出与决策记录。

**单点风险与补偿（F-06）**
- 见 §6.6.4 单点风险清单；本地单节点 K3s/Compose D 的单点不可免除，目标环境按 M6 逐环境风险接受。
- 临时 Pod 使用 `runAsNonRoot=true/10001`、只读根文件系统与 emptyDir `/tmp`；失败时由 trap 清理；本脚本不替代目标 K3s 单节点的 RPO/RTO 与故障切换演练。

#### 6.6.4 关键区域/中心单点风险清单与补偿措施（内部评审 F-06）

> 目标环境运行前须结合选定形态（D/E 单机或 A/B/C 高可用）按 [ADR-0010](adr/0010-minimal-production-modes.md) 第 4 节逐环境风险接受；本地演练结果不替代目标环境验收。

| 风险点 | 影响 | 本地已实施补偿（M2-05） | 目标环境升级/接受边界（M6） |
|---|---|---|---|
| 单节点 PostgreSQL 故障/损坏 | 区域数据/控制面数据不可用或丢失最后备份后写入 | 逻辑全量备份 + 校验清单 + 篡改拒绝 + 恢复演练；恢复后校验哈希链与计数并完成新处置（[recovery-drill.md](recovery-drill.md) §7.4） | 关键区域按 ADR-0007/0010 升级主备/3 节点与 WAL/PITR；单节点 D/E 明确可接受 RPO/RTO 并逐环境签字 |
| 单节点 Kafka 故障 | 检测结果投递/消费中断 | Outbox 持久化于 PostgreSQL（事实源）、按 `result_id` 去重、恢复后检查 `detected.results` 分区与消费积压 | 关键区域升级 3 broker/RF=3；A/B/C 使用托管/自建高可用 Kafka |
| 控制面/数据面单进程 | 管理入口或处置链路中断 | 重启恢复、命令租约恢复、待审批动作中断恢复（#232）与双链校验；本地 k3d staging 重启 smoke | 多副本 + 反亲和/PDB/HPA（A/B/C）；D/E 接受停机窗口并保留回滚 digest 与恢复手册 |
| 单主机磁盘/宿主机故障 | 应用、数据库与备份同机丢失 | 备份写入独立/受控 `BACKUP_DIR`、不包含 Secret、脚本保留最近 `BACKUP_KEEP` 份并支持外拷；本机恢复演练通过 | 独立异地/加密备份存储、定期恢复抽检与容量告警；D/E 必须接受单主机停机风险 |
| 密钥/Secret 丢失 | 无法恢复文件或启动组件 | 数据库管理账号使用独立 Secret，不在备份产物中；审计/脱敏密钥职责分离；Secret 另行加密备份 | 由企业 KMS/Vault/Secret 管理流程托管与轮换，M6 现场验证 |
| 恢复期间外部源重放 | 备份时间点后输入在恢复后再次进入系统 | 演练中在恢复前清空 HTTP Pull 源记录并核对计数；Outbox/Kafka 按幂等与去重规则处理 | 目标环境冻结上游/切流与恢复后对账方案须在变更单明确并现场验证 |

#### 6.6.5 故障切换与目标环境 RPO/RTO

目标环境数据库主备/托管故障切换、Kafka/Redis 降级、节点故障切换与 RPO ≤ 5min / RTO ≤ 30min（或 ADR-0007/ADR-0010 对应目标）由 M6 现场验证并按 §6.6.1 归档证据；本地演练只覆盖单机备份-恢复与重启恢复，不宣称高可用或目标环境 RTO 达标。

### 6.7 日常巡检与预防性维护

#### 6.7.1 巡检总表



| 频率 | 检查项 | 关键命令/入口 | 阈值/期望 | 责任与输出 |
|---|---|---|---|---|
| 每日 | 健康检查（控制面/数据面/门户/网关） | §6.1 对应形态命令 | 均 HTTP 200；`status=UP`；`/healthz` 返回 `ok` | 值班/自动巡检报告 |
| 每日 | 证书到期 | `GET /api/v1/inspections/latest` 的 `certificate` 项；本地可 `openssl x509 -noout -enddate -in <cert>` | 过期或剩余 ≤7 天 FAIL；≤预警窗口 WARN | 巡检报告 + 工单 |
| 每日 | 磁盘水位 | `df -h`（宿主/持久卷）；巡检 `disk` 项 | 默认 ≥80% WARN、≥90% FAIL（按配置） | 巡检报告 + 扩容/清理 |
| 每日 | Kafka/Outbox/死信/告警积压 | 巡检 `backlog` 项；`/api/v1/ingest/stats`、`/api/v1/detection/stats`、`/api/v1/enforcement/stats`、SQL 查询 §8.3.4 | 未发布 outbox/死信/待发告警持续为 0；超阈值告警 | 巡检报告 + 建单 |
| 每日 | 对账差异与自治状态 | 巡检 `reconcile` 项；`/autonomy` 或 `autonomy/status` | `inSync=true`；OFFLINE/连续失败 ≥3 FAIL；差异 WARN | 巡检报告 + 对账处置 |
| 每日 | 审计链校验 | `GET /api/v1/audit:verify` | `valid=true`；链域/序号连续；异常立即按 RB-OPS-10 | 审计/值班 |
| 每日 | 备份结果 | `INSPECTION_BACKUP_DIR` 巡检项；`ls -l` 最近备份目录与 `checksums.sha256` | 最近备份年龄 ≤36h（默认）且校验可读 | 巡检报告 + 备份记录 |
| 每周 | 告警噪声、容量趋势、慢查询、ES/存储健康、未关闭故障、权限异常 | Prometheus/Grafana、数据库慢查询/统计、`/audit`、告警列表 | 趋势不劣化、无未关闭 P1/P2 超期 | 周报 + 改进项 |
| 每月 | 补丁与漏洞、密钥轮换、备份恢复抽样、SLO 与错误预算 | 漏洞扫描/Dependabot、§6.5.1、§6.6.2/§6.6.3、`/api/v1/slos` | 高危漏洞 7 天内处置；备份恢复抽样通过；SLO 预算受控 | 月报 + 漏洞 SLA 记录 |
| 每季度 | 灾备演练、回滚演练、权限复核、容量复核、Runbook 有效性 | §9.7.1 演练脚本/变更单；§6.5.2 | 演练通过率 100%；权限无异常；容量余量满足 | 演练/复核记录（附录 G） |
| 每半年 | 全链路压测、混沌演练、供应链与镜像签名审计 | `perf-baseline.sh`/`perf-m3-baseline.sh`/`chaos-m3-drill.sh`、`verify-release.sh`、SBOM/签名检查 | 达到既定门槛与边界说明；无未处理高危 | 压测/混沌/供应链证据 |

巡检必须自动生成报告并留痕；异常项必须建单、定责、限期关闭；禁止用手工口头确认替代记录；生产目标环境演练与容量验收归 M6。


#### 6.7.2 巡检报告与异常闭环


- 巡检报告持久化：`INSPECTION_REPORT_DIR/inspection-<YYYY-MM-DD>.json` 与 `latest.json`（原子替换、权限 `0640`），写审计 `inspection.report.generated`；报告/审计失败仅记录错误日志不阻断服务，审计失败时不落盘报告。
- 异常闭环：报告出现 `FAIL`/`WARN` 时创建或更新 Issue（`p:0`/`p:1`），在巡检记录中写明项、阈值、证据路径、责任人与关闭期限；下一周期复核直至关闭。
- 巡检记录模板见附录 B.2；巡检制度与职责见 §9.5；目标环境备份/演练巡检归 M6。


---

## 7. 发布、变更与回滚

### 7.1 发布流水线与产物



> 发布管理与 Go/No-Go 检查见 §9.2 与附录 B.1。

1. 确认主干 CI `verify` 与 `secret-scan` 全绿。
2. 由 release-please 生成版本 PR；该 PR 由 `GITHUB_TOKEN` 创建，不会自动触发 CI，需 close/reopen 后等检查通过再 squash 合并，合并后生成 tag 与 Release。同一 push 工作流中的 `release-meta` 通过 `scripts/release/resolve-release-tag.sh` 解析 tag 并进入 `approval` 作业，不再因 `GITHUB_TOKEN` 不触发 `release` 事件而漏发制品。
3. `approval` 作业绑定 `prod` Environment，必须人工审批后才会执行镜像、前端包、Chart、SBOM 与 digest 发布。需要补发或重放时，手动触发同一入口（仍须 `prod` 审批且 tag 必须匹配 `vX.Y.Z`）：
   ```bash
   gh workflow run release.yml --ref main -f tag=v0.2.2
   ```
   `release` 事件继续保留；空 tag、非法 tag 或非白名单事件会被 `resolve-release-tag.sh` 拒绝。
4. 发布产物：
   - 镜像（linux/amd64 + linux/arm64）：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-algorithm`、`tcgp-frontend`
   - 兼容静态包：`tcgp-frontend-<tag>.tar.gz`
   - Helm Chart：`tcgp-<version>.tgz`
   - 每个镜像的 SPDX JSON SBOM（4 份）
   - `release-digests.txt`（镜像 digest 清单，含 frontend）
   Release Notes 固定按“变了什么 / 需要用户做什么 / 已知问题”生成，并列出 digest。发布镜像在签名前强制执行 Trivy `CRITICAL,HIGH` 漏洞门禁（`ignore-unfixed=true`，失败即阻断发布）；`finalize-release` 在写入 Release Notes 与 digest 清单后调用 `scripts/release/verify-release.sh`（`CHECK_IMAGES=1`）自校验 7 个资产、4 份 SBOM、Chart/前端包、digest、镜像架构以及 cosign 签名与 SPDX SBOM 证明。
5. 验证签名与产物（自检脚本 `scripts/release/verify-release.sh`，可用 `make release-check TAG=<tag>` 调用）：
   ```bash
   make release-check TAG=<tag>
   # 需要同时校验镜像架构、cosign 签名与 SBOM attestation 时：
   CHECK_IMAGES=1 make release-check TAG=<tag>
   cosign verify ghcr.io/pinglife80/tcgp-control-plane:<tag> \
     --certificate-identity-regexp 'https://github.com/pinglife80/TerminalComplianceGovernancePlatform/.github/workflows/release.yml@refs/(heads/main|tags/.*)' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   cosign verify-attestation ghcr.io/pinglife80/tcgp-control-plane:<tag> \
     --type spdxjson \
     --certificate-identity-regexp 'https://github.com/pinglife80/TerminalComplianceGovernancePlatform/.github/workflows/release.yml@refs/(heads/main|tags/.*)' \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com
   gh release download <tag> --pattern 'sbom-*.spdx.json'
   gh release download <tag> --pattern 'release-digests.txt'
   ```
   `COSIGN_IDENTITY_REGEXP` / `COSIGN_OIDC_ISSUER` 可覆盖默认校验身份（默认绑定本仓库 `release.yml` 的 main/tag 工作流身份与 GitHub OIDC issuer）；本地/CI 合成 fixture 回归使用伪 `gh`/`cosign`/`docker`，不访问真实仓库或触发发布。
> 历史发布记录、审批人与产物校验证据分别归档在 [docs/m5-acceptance.md](m5-acceptance.md)、[docs/staging-k3s.md](staging-k3s.md) 与 GitHub Release 页面；历史 Release 不能替代本次发布验证。
> staging 部署已在代码基线 `1787fb2` 的本地单节点 K3s 上验证（见 [staging-k3s.md](staging-k3s.md)）；以下生产集群、域名证书、中间件与外部凭据步骤按选定的 A/B/C 部署形态（[ADR-0008](adr/0008-deployment-topologies.md)，默认推荐 C）作为目标操作约定，尚未在目标生产环境验证。任何实际执行后必须补充当前 SHA、环境与命令证据，不得用本地单节点或开发机结果替代目标环境验收。

6. staging 部署（必须使用 Release 中的 digest）：
   ```bash
   CONTROL_DIGEST=sha256:<64位小写十六进制> \
   DATA_DIGEST=sha256:<64位小写十六进制> \
   FRONTEND_DIGEST=sha256:<64位小写十六进制> \
   FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   NAMESPACE=tcgp-staging \
   bash scripts/release/deploy-staging.sh
   ```
   `deploy-staging.sh` 只使用这四个 digest（不读取 `TAG`），部署前需已存在目标命名空间所需的 Secret、数据库/Kafka 与 staging 规则等前置资源。脚本会部署控制面/数据面/前端、等待 rollout，并通过临时 port-forward 执行四类 smoke（`scripts/release/smoke-staging.sh`）后清理转发。完整生产基线（迁移 Job、Ingress、NetworkPolicy、PDB/HPA）通过 `deploy/helm/tcgp/values/` 与 Argo CD 落地，见 §4.3；本地单节点 K3s staging 的前置资源与人工访问方式见 §4.4。
7. 冒烟通过后按 5% → 25% → 100% 灰度；每个区域执行：
   ```bash
   KUBE_CONTEXT=region-a \
   REGION_ID=22222222-2222-4222-8222-222222222222 \
   DATA_DIGEST=sha256:<64位小写十六进制> \
   FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   bash scripts/release/rollout-region.sh
   ```
   `rollout-region.sh` 只发布区域数据面，必填 `KUBE_CONTEXT`、`REGION_ID`、`DATA_DIGEST`、`FLYWAY_DIGEST`（`NAMESPACE` 默认 `tcgp`）；不读取 `TAG`、`CONTROL_URL` 或 `DATA_URL`。
8. 每档观察至少 30 分钟：错误率、P95 时延、处置成功率、对账差异。

#### 7.1.1 生产域名与证书目标约定


| 项 | 值 |
|---|---|
| 中心控制面 | `tcgp.example.com` |
| 区域控制面 | `<region>.tcgp.example.com` |
| 区域数据面 | `<region>-data.tcgp.example.com` |
| staging | `staging.tcgp.example.com`、`<region>-staging.tcgp.example.com` |

- `example.com` 为占位域名，备案与采购完成后替换为真实域名；替换时同步 Ingress、证书以及冒烟/回滚脚本中的 `CONTROL_URL`、`DATA_URL`。#85 关闭仅表示该约定与值班流程已收口，不表示真实域名或证书已签发。
- 本地单节点 K3s staging 的 Ingress 对象（`staging.tcgp.example.com`）仅为 Chart 渲染基线：集群禁用了 traefik 且未安装 ingress-nginx/cert-manager，没有可用 IngressClass、地址与证书，**不能通过域名访问**；当前人工访问统一使用 §4.4 的 `kubectl port-forward`。
- 目标 TLS 在入口 Ingress 或云负载均衡终止，仅开放 HTTPS；HTTP 请求返回 301 跳转 HTTPS。
- 目标采用 ACME（Let's Encrypt）与 cert-manager `ClusterIssuer` 自动签发；单域名走 HTTP-01，泛域名走 DNS-01。该链路尚未在真实集群部署验证。
- 私钥与 ACME 账户密钥目标存放于集群 Secret（生产外部 Vault/KMS 见 [ADR-0004](adr/0004-kms-vault.md)），禁止写入 Git、镜像、日志或环境变量明文；数据面 Vault Transit 适配器已实现（M2-02），企业 Vault 现场配置与联调归 M6，不能仅凭 Secret 引用宣称落地。
- 目标证书有效期 90 天、到期前 30 天自动续期；续期失败的目标路径为 cert-manager 告警并转发至 IM 群，到期前 30 天仍未续期则升级一级值班。外部 IM 通道与演练由 M6 验收（原 M2-03 目标环境部分）。


### 7.2 发布前检查与 Go/No-Go

#### 7.2.1 发布前迁移验证（本地/CI）



```bash
POSTGRES_IMAGE=postgres:16-alpine FLYWAY_IMAGE=flyway/flyway:10.20.1 \
  bash scripts/release/test-migrations.sh
```

- 脚本在一次性 PostgreSQL 中断言控制面/数据面连续版本、空库与重复迁移幂等、角色与表边界；当前迁移数基线以脚本输出为准（控制面 27 / 数据面 38），不得跳过或删除迁移脚本。V27 `api_idempotency_claim`（RLS 租户/区域隔离）提供同键跨副本首次执行短租约互斥，等待副本 5s 内轮询重放持久化结果，超时返回 504、同键不同摘要返回 409。
- 迁移只允许向前兼容；破坏性 down 禁止用于发布回滚。生产迁移由 Helm/Compose 迁移 Job（Flyway）按发布顺序执行并保留输出；具体 schema 细节与开发态变更见 [dev-verification-records.md](dev-verification-records.md)。


#### 7.2.2 staging 核心旅程验证（真实集群入口）


前置条件：staging 已部署且控制面、数据面、Web 地址可达；本机具有 `kubectl`、`python3`、`curl` 与 `pnpm`（Web 浏览器回归）。必填 `CONTROL_BASE`、`DATA_BASE`、`WEB_BASE_URL`；`NAMESPACE` 默认 `tcgp-staging`，`KUBE_CONTEXT` 默认空。健康地址默认取 `${CONTROL_BASE}/api/v1/health`、`${DATA_BASE}/api/v1/health`，Web 地址默认取 `WEB_BASE_URL`，可分别用 `CONTROL_URL`、`DATA_URL`、`WEB_URL` 覆盖。

本地单节点 K3s staging 未安装 Ingress 控制器，需先按 §4.4 建立 18080/18081/18082 端口转发（`deploy-staging.sh` 执行期间会自动创建并在退出时清理）；`staging-web.sh` 依赖主链生成的 `JOURNEY_ENV`（默认 `.artifacts/staging/journey.env`），单独运行 Web smoke 前须先完成主链脚本或由 `smoke-staging.sh` 顺序执行。

```bash
CONTROL_BASE='http://127.0.0.1:18080' \
DATA_BASE='http://127.0.0.1:18081' \
WEB_BASE_URL='http://127.0.0.1:18082' \
bash scripts/release/smoke-staging.sh
```

脚本导出上述环境变量，依次执行四类真实 smoke：

- 主链：`tests/e2e/staging-journey.sh`（已部署集群内真实 Syslog UDP + HTTP Pull、重复幂等、PostgreSQL/Outbox/Kafka、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→删除数据面 Pod→RecoverPending 重试、审计与关联产物）；
- 授权：`tests/e2e/staging-auth.sh`（租户/区域上下文、角色矩阵、规则写权限、L3 明文授权与审计、双链校验）；
- Web：`tests/e2e/staging-web.sh`（对已部署前端执行 Playwright 真实旅程，并对本地 Vite dev 服务按 CI 同口径执行门户页面五态/axe/安全回归；本地 staging 浏览器 smoke 的已部署前端需显式 `--build-arg VITE_AUTH_MODE=dev-headers`，仅限本地测试身份注入，生产/发布流水线不得传入，见 [staging-k3s.md](staging-k3s.md) §9.7.1；目标环境按 OIDC 正式登录验收）；
- 恢复：`tests/e2e/staging-recovery.sh`（控制面/数据面 Pod 真实重启后规则状态、持久数据与审计链保持）。

四类命令均可用 `STAGING_MAINLINE_SMOKE_CMD`、`AUTHORIZATION_SMOKE_CMD`、`WEB_SMOKE_CMD`、`RECOVERY_SMOKE_CMD` 覆盖为真实等价命令，经 `bash -c` 执行，任一步失败即返回非零并阻断发布。不得用 `true`、`echo` 或历史 demo 输出冒充子命令结果。脚本名称或最终 PASS 文案本身不构成证据；执行后必须留存当前 SHA、集群版本、values、digest 与四类检查的原始输出（本地单节点 K3s 验证记录与边界见 [staging-k3s.md](staging-k3s.md) 与 [final-acceptance.md](final-acceptance.md)）。



#### 7.2.3 发布前检查清单

- [ ] 附录 B.1 全部检查项通过；`make verify-strict`、`make contract-check`（契约改动）、`helm lint deploy/helm/*`（deploy 改动）、`make release-check TAG=vX.Y.Z` 通过。
- [ ] 四个镜像/迁移镜像 digest 来自 `release-digests.txt`，无 `latest`；SBOM/Chart/前端包可核对。
- [ ] 迁移只向前兼容且已备份/验证可恢复；回滚目标版本与步骤明确。
- [ ] 监控/告警/Runbook/值班表就绪；`prod` 审批与变更单完整。

### 7.3 变更实施

1. **准备**：确认变更单（附录 B.6）、影响租户/区域、回滚方案、通知对象与维护窗口；冻结非必要发布；完成备份与健康/审计链只读检查。
2. **执行**：
   - 形态 D：替换 `compose.env` digest → `validate-compose-prod.sh` → 执行迁移（`migrate-control`/`migrate-region`）→ `up -d` 重建应用；配置/Secret 变更需滚动重启。
   - 形态 E：按 §4.2 预检后执行 `install-k3s-single.sh` 或 `helm upgrade --install`；确认迁移 Job/rollout 成功。
   - 形态 A/B/C：更新 Argo CD/Helm values 中不可变 digest 与配置；PreSync 迁移 Job 成功；按 5% → 25% → 100% 灰度（`rollout-region.sh` 或 Argo CD）；观察错误率、P95、处置成功率、对账差异。
3. **验证**：健康检查、门户登录、主链 smoke、`audit:verify`、`rules:diff`、关键功能接口与告警/巡检；留存命令输出、run URL、digest 与变更单。
4. **收尾**：更新变更单与附录 B.6，记录观察窗口与遗留项；失败按 §7.4 回滚并保留现场。

### 7.4 回滚矩阵与操作


```bash
helm history tcgp-control-plane -n tcgp-staging
helm rollback tcgp-control-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-data-plane -n tcgp-staging
helm rollback tcgp-data-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-frontend -n tcgp-staging
helm rollback tcgp-frontend <REVISION> -n tcgp-staging --wait
```
Argo CD 管理的生产环境通过回退 Git 中的镜像 digest/values 触发同步，禁止在集群内手工修改资源。
形态 D（Compose 单机受限部署）回滚：将 `deploy/compose/prod/compose.env` 中四个应用/迁移镜像 digest 回退到上一已验证版本，重新执行 `bash scripts/release/validate-compose-prod.sh` 后 `docker compose --env-file ... -f deploy/compose/docker-compose.prod.yml up -d --remove-orphans`；数据库迁移只允许向前兼容，必要时按 §6.6.2 用备份恢复，禁止使用破坏性 down。

- 发布前可运行 `scripts/release/test-migrations.sh` 与 `scripts/release/test_helm.py` 校验角色迁移与 Helm 渲染。
- 覆盖率门禁：控制面 `mvn verify` 的 JaCoCo check 强制指令覆盖率 ≥70%；算法 `pytest --cov-fail-under=70`；数据面运行 `bash scripts/release/coverage-dataplane.sh`（真实 PostgreSQL 迁移与 `tcgp_migrate`/`tcgp_app` 角色，按核心包真实加权语句覆盖率强制各包及合计 ≥70%，不跨分组拼接口径）。

- 回滚后必须重跑 `make smoke` 与区域对账检查。
- 数据库迁移只允许向前兼容；禁止在回滚中使用破坏性 down 脚本。
- 处置类变更回滚前先确认无进行中的阻断指令，避免状态悬挂。

#### 7.4.2 规则发布与回滚


所有请求须携带 `X-Tenant-Id`、`X-Region-Id`、`X-Roles` 与 `X-Request-Id`。

```bash
# 发布：阻断类规则必须带 approvalId，否则停留在 VALIDATED，不下发
curl -sS -X POST "$CONTROL_URL/api/v1/rules:release" \
  -H 'Content-Type: application/json' -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" \
  -H 'X-Roles: ADMIN' -d '{"rule":{...},"approvalId":"AP-2026-001"}'

# 区域上报实际生效版本
curl -sS -X POST "$CONTROL_URL/api/v1/rules:ack" -H 'Content-Type: application/json' \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  -d '{"ruleId":"R-USB-001","desiredVersion":3,"actualVersion":2}'

# 差异查询：inSync=false 时按期望版本重推
curl -sS "$CONTROL_URL/api/v1/rules:diff" -H "X-Tenant-Id: $TENANT" \
  -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER'

# 回滚到上一不可变版本
curl -sS -X POST "$CONTROL_URL/api/v1/rules:rollback" -H 'Content-Type: application/json' \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  -d '{"ruleId":"R-USB-001"}'
```

- 发布、审批、回滚与区域上报均写审计，动作前缀 `rule.release.*`。
- 发布记录持久化 `submittedBy`（发布提交人）；调用 `POST /api/v1/rules:approve` 或对 `VALIDATED` 发布补审时，审批人（`X-User-Id`）不得与发布人相同，否则返回 422 `SELF_APPROVAL_FORBIDDEN` 且状态保持 `VALIDATED`。新建发布携带 `approvalId` 的快捷路径按外部审批单据语义保留。
- 审批动作写入独立审批记录表 `rule_release_approval`（V26，RLS 租户/区域隔离；字段含 decision、approver、approvalId、comment、decidedAt）；`POST /api/v1/rules:approve` 支持可选 `comment`（≤500 字符），可通过 `GET /api/v1/rules:releases/{releaseId}/approvals`（`rule:read`）查询审批历史。
- 控制面写接口幂等（G2-25）：`Idempotency-Key` 由过滤器校验；V24 `api_idempotency` 保存 24h 结果，V27 `api_idempotency_claim` 在跨副本同键并发时提供 30s 短租约互斥；等待副本在 5s 内轮询重放结果，超时返回 504 `TIMEOUT_504`，同键不同请求摘要返回 409 `CONFLICT_409`，过期租约可回收。
- 回滚后确认 `GET /api/v1/rules:desired-state` 已返回上一版本，并等待区域 ACK。
- M3-03 灰度/定时下发：`PublishRequest` 支持 `rolloutMode`（`FULL/INCREMENTAL/CANARY/SCHEDULED`）、`canaryPercent`（1–100，仅 `CANARY/INCREMENTAL`）与 `effectiveFrom/effectiveUntil`（`SCHEDULED` 必填 `effectiveFrom`，窗口开始须早于结束）。灰度/增量收到 `outcome=FAILED` 的 ACK 自动进入 `PAUSED` 并写 `rule.release.paused` 审计；暂停后晚到成功 ACK 不自动恢复，但可回滚；审批、幂等与回滚约束不因灰度绕过。验证：`cd control-plane && mvn -B -Dtest='RuleReleaseRolloutTest,RuleReleaseControllerIntegrationTest,PostgresRuleReleasePersistenceIntegrationTest' test`。
- M3-03/M3-02 数据面规则同步与热生效（`internal/rulesync`）：数据面设置 `RULE_SYNC_ENABLED=true`、`RULE_SYNC_CONTROL_PLANE_URL`（默认复用 `AUTONOMY_CONTROL_PLANE_URL`）、`RULE_SYNC_INTERVAL`（默认 30s，本地 Compose 为 5s）、`RULE_SYNC_STATE_PATH`（默认 `${AUTONOMY_SNAPSHOT_DIR}/rule-sync-state.json`）、`RULE_SYNC_ACTUAL_SNAPSHOT_PATH`（默认与自治对账共享 `${AUTONOMY_SNAPSHOT_DIR}/actual.json`）。同步周期拉取 `GET /api/v1/rules:desired-state`：仅对 `DISTRIBUTING/ACKED/ACTIVE` 且在生效窗口内、DSL 合法且 canonical checksum 与发布一致（SHA-256，键排序紧凑 JSON）的规则编译并热替换检测引擎；`CANARY/INCREMENTAL` 按 `sha256(ruleId|deviceIdHash) % 100 < canaryPercent` 稳定分桶生效，`FULL/SCHEDULED` 全量；`PAUSED/FAILED` 及编译/校验失败不降级已生效版本；`EffectiveUntil` 到期回退上一版本并 ACK `outcome=EXPIRED`；失败按 `outcome=FAILED` 上报并带 `Idempotency-Key` 重试；已同步版本与 ACK 状态持久化，重启后从 `rule-sync-state.json` 离线恢复，同时原子写 `actual.json` 供 `rules:diff` 与自治对账核对。本地 Compose 已启用并完成 `R-DEMO-001` 发布→数据面 ACK→`releases=ACTIVE`→`rules:diff inSync=true`→`actual.json` 写入冒烟。验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/rulesync/...`。
- 准入联动、审计归档/锚定/导出、报表与订阅等功能的开发态实现与验证细节见 [dev-verification-records.md](dev-verification-records.md) §4.7–§4.9；生产操作以 §7.4.2、§7.4.3、§6.6 与门户页面为准。


#### 7.4.3 审计链查询与校验


所有请求须携带租户与区域上下文；审计查询行为本身也会写入审计。

```bash
# 组合过滤：时间、用户、动作、资源
curl -sS "$CONTROL_URL/api/v1/audit?from=2026-01-01T00:00:00Z&to=2026-01-02T00:00:00Z&actor=alice&action=rule.release.publish&resource=rule:R-USB-001&page=1&pageSize=20" \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR'

# 链校验：valid=false 时按“审计链断裂”处置并检查告警
curl -sS "$CONTROL_URL/api/v1/audit:verify" \
  -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR'
```

- 链域固定为 `region:<region_id>`，序号从 1 单调递增，`hash = SHA256(prev_hash + canonical(record))`。
- `GET /api/v1/audit` 聚合控制面审计链与区域数据面 `/api/v1/audit-records`，可按命令资源（`resource`）、设备摘要（`deviceIdHash`）或 `traceId` 过滤，并保持租户、区域与游标语义。
- `GET /api/v1/audit:verify` 分别返回 `source=control-plane` 与 `source=data-plane` 的链校验结果；空控制面链不会冒充区域链通过，区域链校验失败会触发告警。
- 审计写入失败不阻断业务，事件进入有界重试队列并触发 `AUDIT_WRITE_FAILED` / `AUDIT_RETRY_FAILED` 告警；定时任务每小时校验各链，篡改触发 `AUDIT_CHAIN_TAMPERED`。



#### 7.4.4 区域自治与对账


区域自治保证中心不可达时区域继续本地闭环，恢复后完成版本/策略/名单差异对账与冲突确认。

- 门户入口：`/autonomy`（`查看差异`、`立即对账`、`导出差异 CSV`、`人工确认`）；权限按角色控制，跨区域访问返回 403 并写 DENY 审计。
- 控制面 BFF 接口（按实际租户/区域上下文与权限调用）：
  - `GET /api/v1/regions/{regionId}/autonomy/status`：最近对账报告、缓存版本、待确认冲突、离线事件缓冲；
  - `GET /api/v1/regions/{regionId}/autonomy/diff`：差异导出（text/csv，写 `autonomy.diff.export` 审计）；
  - `POST /api/v1/regions/{regionId}/autonomy/reconcile`：触发一次对账（ADMIN/OPERATOR）；
  - `POST /api/v1/regions/{regionId}/autonomy/conflicts/{ruleId}:confirm`：冲突人工确认（ADMIN，幂等）。
- 数据面内部接口（在区域数据面端口调用）：`POST /api/v1/autonomy/reconcile`、`GET /api/v1/autonomy/status`、`GET /api/v1/autonomy/diff`、`POST /api/v1/autonomy/conflicts/{ruleId}:confirm`；要求 `X-Tenant-Id`/`X-Region-Id` 与当前数据面一致。
- 处置步骤：
  1. 现象确认：查看 `/autonomy` 或 `autonomy/status` 的 `state`（`ONLINE`/`OFFLINE`/`OUT_OF_SYNC`）、期望/实际版本、差异与冲突、连续失败次数（阈值 3）、离线时长与缓冲事件数。
  2. 中心不可达：确认控制面健康与网络链路；区域保持最后已知缓存与本地缓冲，不手工修改本地策略；中心恢复后触发对账或等待周期调度。
  3. 冲突处理：差异中 `requiresManualConfirm=true` 的冲突必须经 ADMIN/OPERATOR 人工确认；确认前核对 `ruleId`、期望/实际版本与校验和、影响区域与业务风险，填写原因并确认；可自动追平的缺失/落后差异按期望版本重推。
  4. 验证：对账状态回到同步、差异清零或冲突已确认；检查审计 `autonomy.reconcile` / `autonomy.conflict.confirm` / `autonomy.diff.export`；如连续失败触发升级告警按 §8.1 处理。
- 边界：本地确定性 72 小时断网演练记录见 [dev-verification-records.md](dev-verification-records.md) §7.4.4；目标环境真实 72 小时断网与 5 分钟对账验收归 M6。



#### 7.4.5 策略、配置与门户配置回滚


- **策略**：门户 `/policies` →「查看/编辑」→历史版本/回滚（或按契约调用 `POST /api/v1/policies/{policyId}:rollback` 等受支持端点，字段以 `contracts/openapi/policies.yaml` 为准）；回滚前核对优先级、动作目标、审批要求与绑定设备组/生效窗口；回滚写 `policy.*` 审计并下发至区域，验证区域对账一致（`策略区域对账`）。
- **配置版本**：门户 `/configs` →「回滚到此版本」；配置按类型与范围版本化，回退必须选择已存在的历史版本并填写原因；配置正文内嵌凭据会被服务端拒绝（属预期安全校验）；回滚/发布写 `config.*` 审计并经 `rules:desired-state` 下发数据面热生效。
- **门户品牌/主题/文案**：门户 `/settings` →「门户品牌、主题与文案」→保存草稿/预览修改/发布/回滚（配置版本历史）；保存/重置/发布/回滚写 `portal.config.*` 审计；回滚后核对当前租户/区域品牌、默认语言/时区与文案覆盖生效，不写 L3 明文与凭据。
- 验证：对应页面版本/状态恢复；区域对账/同步状态一致；在 `/audit` 按 `policy.*`/`config.*`/`portal.config.*` 查询审计记录。
- 边界：发布冻结期间（`GET /api/v1/release-freeze` 或 `409 RELEASE_FROZEN`）非紧急发布被阻断，回滚接口保持可用；紧急变更须 ADMIN + 变更单并按 §8.1.1 RB-OPS-07 留痕。


#### 7.4.6 模型发布回滚与漂移处置


- 门户 `/models`（仅 ADMIN 可写）：查看模型版本、生产/灰度路由、PSI/KL 漂移；「发布与回滚」区填写回滚目标版本与回滚原因，点击「回滚模型」；写 `model.rollback` 审计。
- 漂移越界：模型异常默认只告警，不直接阻断终端（`action=ALERT_ONLY`）；漂移记录越界时按路由状态自动回滚灰度/生产版本（如存在上一稳定版本），否则仅告警，需人工按 RB-OPS-12 或 §8.2 处置。
- 验证：路由解析（`/models` 只读路由解析或 `GET /api/v1/models/{name}:routing?deviceGroup=`）返回目标版本；版本状态（生产/灰度/退役）与审计 `model.rollback`/`model.drift.record` 正确；检查检测/行为告警是否恢复。
- 发布冻结期间模型发布被阻断（`409 RELEASE_FROZEN`），回滚可用；历史训练/注册细节见 [dev-verification-records.md](dev-verification-records.md) §4.57。


#### 7.4.7 应急名单批量撤销


- 场景：误拉黑/批量误阻断需快速恢复。门户 `/lists` →选择名单→「批量撤销」（需 `list:write`，填写原因，可指定条目或全部）或按条目解封；应急批量撤销写 `list.*` 审计与区域审计哈希链。
- 验证：名单版本更新与条目状态（撤销/停用/解封）符合预期；区域检测/处置不再命中该名单；在 `/audit` 按 `list.` 查询审计记录；无法确认范围时先执行急停/只读（§7.5）再处理。
- 开发态批量撤销实现细节见 [dev-verification-records.md](dev-verification-records.md) §4.42。


#### 7.4.8 数据库迁移与发布回滚矩阵


| 变更类型 | 允许回滚方式 | 禁止/注意事项 |
|---|---|---|
| 应用/镜像/Chart | 回退到上一不可变 digest/Helm revision；Argo CD 回退 Git 清单，禁止集群内手工改资源 | 不使用 `latest`；保留上一稳定版镜像/Chart |
| 数据库迁移 | 仅向前兼容；需要恢复时按 §6.6.1–§6.6.3 使用变更前备份恢复 | 禁止破坏性 down 脚本；迁移前必须备份并验证可恢复 |
| 规则/策略/配置 | 回滚到上一不可变版本（§7.4.2、§7.4.5） | 回滚同样写审计并等待区域 ACK/对账 |
| 名单/加密数据 | 解封/撤销/恢复备份；DEK 轮换保留旧版本读取窗口 | 不手工改数据库行；不关闭密钥校验 |
| 自动处置 | 急停/只读（§7.5）+ 批量撤销/补偿回滚；禁止重复下发同一 `command_id` | 回滚前确认无进行中的阻断指令，防止状态悬挂 |


### 7.5 应急操作

> 覆盖急停、只读模式、单区域摘流与相关验证；break-glass 见 §5.1.1，模型漂移回滚见 §7.4.6。


> 用于自动处置失控、批量误阻断风险、数据面异常或应急演练。高风险操作须填写原因、审批编号与第二复核人（不得与操作人相同），全部写审计；操作前确认租户/区域作用域与影响范围。

- 门户入口：`/runtime` →「急停开关（停止自动处置）」与「应急模式」区域；具备 `control:emergency_stop` 权限的角色（ADMIN/OPERATOR，GLOBAL 仅 ADMIN）可操作；按钮「启用急停 / 解除急停 / 启用只读 / 解除只读 / 启用摘流 / 解除摘流」。
- 控制面 API（生产经 OIDC 会话 + CSRF + `Idempotency-Key`；下列请求体字段以契约 `contracts/openapi/control.yaml` 为准）：

  启用/解除急停：

  ```bash
  curl -fsS -X POST "$CONTROL_URL/api/v1/control/emergency-stop" \
    -H 'Content-Type: application/json' -H 'Idempotency-Key: <uuid>' \
    -H "X-CSRF-Token: <csrf>" -H 'Cookie: TCGP_SESSION=<session>' \
    -d '{"scope":"REGION","regionId":"'"$REGION"'","enabled":true,"reason":"<原因>","approvalId":"<变更单>","secondApprover":"<复核人>"}'
  curl -fsS -X POST "$CONTROL_URL/api/v1/control/emergency-stop" \
    -H 'Content-Type: application/json' -H 'Idempotency-Key: <uuid>' \
    -H "X-CSRF-Token: <csrf>" -H 'Cookie: TCGP_SESSION=<session>' \
    -d '{"scope":"REGION","regionId":"'"$REGION"'","enabled":false,"reason":"<解除原因>","approvalId":"<变更单>","secondApprover":"<复核人>"}'
  ```

  只读模式与单区域摘流：

  ```bash
  # 启用只读（冻结写接口，返回 503 READ_ONLY_MODE）
  curl -fsS -X POST "$CONTROL_URL/api/v1/control/read-only" -H 'Content-Type: application/json' \
    -H 'Idempotency-Key: <uuid>' -d '{"scope":"REGION","regionId":"'"$REGION"'","enabled":true,"reason":"<原因>","approvalId":"<变更单>","secondApprover":"<复核人>"}'
  # 启用单区域摘流（丢弃指定区域新采集事件，计入 ingest.shed）
  curl -fsS -X POST "$CONTROL_URL/api/v1/control/region-shed" -H 'Content-Type: application/json' \
    -H 'Idempotency-Key: <uuid>' -d '{"scope":"REGION","regionId":"'"$REGION"'","enabled":true,"reason":"<原因>","approvalId":"<变更单>","secondApprover":"<复核人>"}'
  ```

- 状态检查：

  ```bash
  curl -fsS "$CONTROL_URL/api/v1/control/emergency-stop" | jq '{items, effective, readOnly, regionShed}'
  curl -fsS "$DATA_URL/api/v1/control/emergency-stop/status" | jq .
  ```

- 处置步骤：
  1. 确认风险：核对当前自动处置风险、受影响区域/设备组/租户与已执行动作；无法判断时立即升级值班主管。
  2. 启用急停：选择作用域 `REGION`（当前区域）或 `DEVICE_GROUP`/`GLOBAL`（仅 ADMIN），填写原因、审批编号与第二复核人；提交前确认非误操作。
  3. 生效确认：控制面持久化并写 `control.emergency_stop.engage`/`control.read_only.engage`/`control.region_shed.engage` 审计；数据面每 2 秒同步，目标 10 秒内生效；`/api/v1/control/emergency-stop/status` 可见 `stopped`/`readOnly`/`shedding` 标记。
  4. 解除：确认根因已消除、设备/策略/规则已回滚或修正、无进行中的阻断指令后，以相同接口 `enabled=false` 解除并填写原因/审批/复核人；解除写对应 `release` 审计并核对版本递增。
  5. 恢复验证：检查检测结果与审计仍保留（急停期间不生成/执行自动处置）、告警状态与对账差异；按 §7.4.2/§7.4.5/§7.4.6 回滚相关变更；按 §8.2 RB-OPS-12 留存证据。
- 数据面行为：急停期间 `FAIL` 结果仍保留检测结果与审计但不生成/执行处置动作；只读模式冻结控制面/数据面写接口（应急控制、认证、节点注册/心跳与健康检查豁免），返回 `503 READ_ONLY_MODE`；单区域摘流在采集入口丢弃新事件并计入 `ingest.shed`，不进入标准化/输出/死信。控制面不可达时数据面保留最后一次已知状态（已急停不自动恢复）。



---

## 8. 告警与故障处置

### 8.1 告警分级、响应时限、升级与交接

#### 8.1.1 SLO 告警处置与静默


告警入口：Prometheus `http://localhost:19090/alerts`、Alertmanager `http://localhost:19093`、Grafana `http://localhost:13000`。规则文件 `deploy/observability/prometheus/alerts.yml`，每条告警均需按下表动作处置。

| 告警 | 触发条件 | 级别 | 处置 |
|---|---|---|---|
| `DataPlaneDown` | `up{job="data-plane"} == 0` 持续 2 分钟 | critical | 查看容器状态与日志，恢复后确认 `up=1` 且 `/api/v1/health` 为 UP |
| `ControlPlaneDown` | 控制面抓取失败持续 2 分钟 | critical | 检查控制面健康、数据库连接与规则下发链路 |
| `ApiAvailabilityDegraded` / `ApiAvailabilityCritical` | 5 分钟可用性低于 99.9% / 99.5% | warning / critical | 先查 `up` 与错误率，再按 §7.4 回滚最近变更 |
| `DetectionLatencyP95Warning` / `Critical` | 检测 P95 > 5s / > 10s | warning / critical | 检查规则复杂度与下游写入，必要时按 §7.4.2 回滚规则 |
| `EnforcementSuccessRateWarning` / `Critical` | 近 5 分钟处置成功率 < 99% / < 95% | warning / critical | 检查回读结果与设备可达性，触发补偿回滚，禁止重复下发同一 `command_id` |
| `RegionSyncLagWarning` / `Critical` | `tcgp_reconciliation_diff > 0` 持续 5 / 30 分钟 | warning / critical | 检查区域在线状态与 ACK，按期望版本重推，30 分钟未收敛升级 |
| `Slo*FastBurn` / `Slo*SlowBurn` | 检测时延/处置成功率/接口可用性/区域同步 1h+5m 燃烧率 >14.4，或 6h+30m 燃烧率 >6，或 3d+6h 燃烧率 >1 | critical / warning | 按对应指标定位并优先恢复可靠性；`POST /api/v1/slos:evaluate` 刷新错误预算，必要时按 §7.4 回滚最近变更；`Slo*BudgetExhausted` 时进入发布冻结 |
| `Slo*BudgetExhausted` | 30d 达标比例低于 SLO 目标，错误预算耗尽 | critical | 控制面自动置发布冻结（`GET /api/v1/release-freeze` 查看）；停止非紧急发布并优先修复可靠性；紧急变更需 ADMIN + 变更单；恢复后按 10% 滞回自动解除或由 ADMIN `POST /api/v1/release-freeze` 手动解除并写审计 |

静默流程：

1. 在 Alertmanager 打开 `Silences` → `New Silence`，按 `alertname` 与 `severity` 匹配，填写持续时间、变更单号与原因。
2. 也可通过 API 创建静默（时间使用 RFC3339）：

```bash
curl -sS -X POST http://localhost:19093/api/v2/silences \
  -H 'Content-Type: application/json' \
  -d '{"matchers":[{"name":"alertname","value":"RegionSyncLagWarning","isRegex":false}],"startsAt":"2026-12-19T00:00:00Z","endsAt":"2026-12-19T02:00:00Z","createdBy":"ops","comment":"CHG-2026-001 区域维护"}'
```

3. 静默只允许覆盖已知维护窗口，禁止长期静默 P0/P1；恢复后删除静默并确认告警转为 resolved。

本地验证一次告警：

```bash
docker compose -f deploy/compose/docker-compose.dev.yml --profile observability up -d
docker compose -f deploy/compose/docker-compose.dev.yml stop data-plane
sleep 150
curl -sS http://localhost:19090/api/v1/alerts | jq '.data.alerts[] | select(.state=="firing")'
docker compose -f deploy/compose/docker-compose.dev.yml start data-plane
```

预期 `DataPlaneDown` 进入 firing，恢复数据面后约 2 分钟内转为 resolved。


#### 8.1.2 告警分级、处置入口与维护窗口


| 级别 | 含义与示例 | 处置入口与时限 |
|---|---|---|
| `critical`（P1） | 区域/控制面不可用、处置成功率 <95%、对账差异持续 30 分钟、回滚失败、证书过期或 ≤7 天、接入背压/丢弃 >100 条/5 分钟 | Prometheus/Alertmanager 或区域告警触发后立即人工建/更新 `p:0` Issue；5 分钟内响应并同步值班主管（§8.1.3）；数据面告警通过控制面 `POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close` 处理并写审计；涉及数据主权、批量误阻断或审计不可用立即上报三级 |
| `warning` | 检测 P95 >5s、处置成功率 <99%、对账差异 5 分钟、Outbox 投递失败、证书 ≤30 天、死信/背压 >0 | 当班处理并在变更窗口内降低风险；30 分钟未恢复升级二级 |
| `HIGH` / `MEDIUM` / `LOW`（区域生命周期） | 处置/对账/投递/证书/容量告警默认 `HIGH`，回滚失败 `CRITICAL`，演练/平台告警按显式分级 | `HIGH`/`CRITICAL` 按告警升级阈值自动升级（默认 15m/5m），需在 `alert` 记录 `ack → escalate → resolve → close` 并保留 `alert_event`；`CRITICAL` 同步值班升级 |
| 通知失败降级 | Webhook 3 次重试耗尽、降级到日志渠道 | `NOTIFICATION_FAILED`（`source=DELIVERY`）告警必须人工确认并检查外部通道/Secret/网络；告警本身已保留在区域 `alert` 表 |

**处置入口**：Prometheus/Alertmanager（`http://localhost:19090/alerts`、`http://localhost:19093`）、控制面告警 API（`GET /api/v1/alerts` 与 `ack/escalate/resolve/close`）、区域审计（`GET /api/v1/audit?action=alert.*` 或 runbook §7.4.3 校验）。**维护窗口**：Prometheus 指标告警使用 Alertmanager Silence（§8.1.1）；区域生命周期告警通知使用 `ALERT_MAINTENANCE_WINDOWS`/`_FILE`（窗口内保留告警与审计、延迟通知到窗口结束补发，写 `alert.notification.deferred`）。静默/维护窗口只允许覆盖已知变更窗口并填写变更单号与原因，禁止长期静默 P0/P1；恢复后立即删除静默并确认告警 resolved。

**回滚与联系路径**：告警触发后先按 §7.4 停止发布/回滚最近变更（规则发布按 §7.4.2 回滚，部署按 §7.4 回滚到上一不可变 digest），再按 §8.1 值班升级联系一级/二级/三级；变更窗口和回滚决策人必须在变更单记录，禁止用静默或维护窗口替代故障处置。


#### 8.1.3 值班表与响应时限


| 层级 | 角色/渠道（占位需在内部值班系统替换） | 主要职责 | 响应/升级时限 |
|---|---|---|---|
| 一级值班 | 值班邮箱组 `tcgp-oncall@example.com`、IM 群 `tcgp-alerts`（别名占位） | 接收告警、首查止损、创建/更新 `p:0` Issue、记录证据 | P1：5 分钟内响应并同步值班主管；P2：15 分钟；P3：1 小时；P4：次日 |
| 二级升级 | 安全与网络负责人 `tcgp-escalation@example.com`（占位） | 跨区域、设备与证书异常、P1 15 分钟未止血/30 分钟未恢复 | P1 15 分钟未止血或 P2 30 分钟未恢复升级 |
| 三级升级 | 值班主管/负责人 `tcgp-leadership@example.com`（占位） | 数据主权、批量误阻断、审计不可用、重大安全事件 | 立即上报，重大事件每 30 分钟同步进展 |

- 值班目标按周轮换，每周一 10:00（Asia/Shanghai）交接，覆盖 7×24；实际人员名单在内部值班系统维护，不入库。外部告警通道/值班系统对接与可达性归 M6（当前仅本地 Alertmanager 路由演示）。
- 响应时限口径统一以系统设计 §11.4/STD-OPS-001 §10 为准：**P1 5 分钟内响应并升级值班主管，P2 15 分钟，P3 1 小时，P4 次日**；所有告警必须关联附录 A 的 Runbook。


#### 8.1.4 升级、交接与复盘


- **首查与建单**：值班人员按告警对应 Runbook 执行首查；当前无自动创建 Issue 能力，由值班人工创建/更新 `p:0` Issue 并记录变更单/告警 ID/traceId。P1 立即启动应急流程，必要时按 §7.5 急停/只读/摘流或按 §7.4 回滚。
- **升级**：30 分钟未恢复升级二级；涉及数据主权、批量误阻断、审计不可用或重大安全事件立即上报三级；跨区域/证书异常通知安全与网络负责人。
- **交接**：每次值班与版本交接必须交接未关闭 P1/P2 告警、变更窗口、发布冻结状态（`GET /api/v1/release-freeze`）、备份与演练遗留项、证书/密钥到期项；交接记录不得包含密钥、令牌或 L3 明文（模板见附录 B.5）。
- **复盘**：24 小时内完成初步复盘（时间线、当前影响、临时措施与证据）；5 个工作日内完成无责复盘（根因、影响、处置、改进项、责任人与期限）；改进项进入 backlog 并在下次演练/发布中验证闭环。
- **事件关闭**：受影响指标/SLO 恢复、告警关闭、证据归档、残余风险与遗留 Issue 明确后方可关闭事件；重大事件对外沟通由指定发言人统一发布。

### 8.2 告警 Runbook 详细操作（RB-OPS-01～RB-OPS-12）


> 使用说明：每条 Runbook 按 STD-OPS-001 附录 A 字段组织。命令中的 `$CONTROL_URL`/`$DATA_URL`/`$TENANT`/`$REGION` 按 §1.5 定义；生产通过 HTTPS 网关与已认证会话/受控运维通道执行，本地测试使用可信头模式。执行前先记录告警 ID、时间、当前版本/变更单与影响范围；执行后保存脱敏证据并更新 Issue。

### RB-OPS-01 控制面不可用（ControlPlaneDown）

- **关联告警与级别**：`ControlPlaneDown`、控制面健康检查失败；P1（critical）。
- **影响**：门户、鉴权、BFF、规则/策略/配置下发与审计查询不可用。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/health" | jq . || true
  curl -fsS "$CONTROL_URL/actuator/health" | jq . || true
  docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" ps control-plane
  docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" logs --tail=200 control-plane
  # K8s: kubectl -n tcgp get pods -l app.kubernetes.io/component=control-plane
  #      kubectl -n tcgp logs deploy/tcgp-control-plane --tail=200
  ```
  同时核对最近发布/变更、数据库连接（PostgreSQL 状态/连接池错误）、CPU/内存/磁盘与证书有效期；Prometheus `up{job="control-plane"}==0` 持续 2 分钟或健康端点非 UP 即确认。
- **止损**：
  1. 暂停非紧急发布/变更，确认是否与最近发布相关；是则按 §7.4 回滚到上一不可变 digest/Helm revision。
  2. 数据库异常时保护现场并检查连接/容量，按 §8.3.3 处置；不得在未备份时重建数据。
  3. 若门户仍可部分访问且存在误处置风险，按 §7.5 启用只读/急停；必要时摘流。
- **恢复**：修复依赖/配置/实例后重启或滚动恢复控制面；确认健康端点 `UP`、数据库连接恢复、登录/BFF 与关键接口正常；等待同步/对账收敛。
- **验证**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/health" | jq .
  curl -fsS "$CONTROL_URL/api/v1/audit:verify" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' | jq '{valid}'
  curl -fsS "$WEB_URL/healthz"
  ```
  核对门户登录、`/overview`、`/audit` 与最近发布 smoke；确认异常期间审计/告警恢复。
- **升级**：P1 立即通知值班主管；15 分钟未止血升级二级，30 分钟未恢复上报三级（§8.1.3）。
- **证据**：容器/Pod 状态、健康响应、日志摘要、traceId、最近发布 run/变更单、回滚前后 digest。
- **相关章节与演练**：§6、§3、§7.4、§8.1.1、§8.3.2；演练记录见附录 G（本地健康检查与生产 M6）。

### RB-OPS-02 数据面不可用（DataPlaneDown）

- **关联告警与级别**：`DataPlaneDown`、数据面检测/处置异常；P1（critical）。
- **影响**：区域采集、检测、处置与本地自治对账中断，事件可能积压/延迟。
- **判断**：
  ```bash
  curl -fsS "$DATA_URL/api/v1/health" | jq . || true
  docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" ps data-plane
  docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" logs --tail=200 data-plane
  curl -fsS "$DATA_URL/api/v1/metrics" | jq . || true
  # K8s: kubectl -n tcgp get pods -l app.kubernetes.io/component=data-plane; logs deploy/tcgp-data-plane
  ```
  核对最近配置/密钥变更、PostgreSQL/Kafka 可达性、Vault/KMS 可用性（fail-closed 时检查 `L3_VAULT_ADDR`/token 文件）、磁盘/内存与 Syslog 队列压力；`up{job="data-plane"}==0` 持续 2 分钟即确认。
- **止损**：
  1. 若存在异常自动处置或批量风险，按 §7.5 急停/只读/摘流；
  2. 保留现场日志与指标，禁止重置消费位点或直接改库；
  3. 检查依赖并恢复 Vault/Kafka/数据库/配置后重启数据面；必要时回退最近变更版本（规则/策略/配置按 §7.4.2/§7.4.5）。
- **恢复**：确认数据面健康、采集/检测/处置计数恢复，Outbox 积压逐步消化，区域对账状态同步（§7.4.4）。
- **验证**：
  ```bash
  curl -fsS "$DATA_URL/api/v1/health" | jq .
  curl -fsS "$DATA_URL/api/v1/ingest/stats" | jq .
  curl -fsS "$DATA_URL/api/v1/detection/stats" | jq .
  curl -fsS "$DATA_URL/api/v1/enforcement/stats" | jq .
  ```
  抽样核对新事件→检测结果→处置/审计链；若为区域离线导致的中心视角不可用，按 RB-OPS-06 处理。
- **升级**：P1 立即升级；30 分钟未恢复升级二级/三级；若涉及批量误阻断立即上报三级。
- **证据**：数据面日志摘要、指标、队列/Outbox、traceId、配置/密钥变更记录。
- **相关章节与演练**：§6、§7.4、§8.1.1、§8.3.2、§9.7.1；本地只读健康核对见附录 G，生产归 M6。

### RB-OPS-03 API 可用性下降（ApiAvailabilityDegraded/Critical）

- **关联告警与级别**：`ApiAvailabilityDegraded`/`ApiAvailabilityCritical`；warning/critical（P2/P1）。
- **影响**：门户与 API 请求错误率/延迟升高，影响运营与审计操作。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/health" || true
  # 查看 Prometheus up{job=...}、http_server_requests_seconds 错误率与 P95、网关/代理 5xx/499/504
  ```
  检查 5 分钟可用性（<99.9% warning / <99.5% critical）、错误码分布（401/403 鉴权、429 限流、5xx/504 超时）、最近发布、数据库连接池、线程池与 CPU/内存。
- **止损**：若与最近发布相关按 §7.4 回滚；先摘除异常区域/实例或限流保护下游；数据库/连接池异常按 §8.3.3；若需暂停写入按 §7.5 只读。
- **恢复**：修复实例/配置/依赖后确认错误率与延迟回落；检查 SLO 刷新与业务主链。
- **验证**：健康端点 200、核心页面（`/overview`、`/alerts`、`/audit`）可用、错误率恢复、SLO 评估刷新（RB-OPS-07）、审计链校验通过。
- **升级**：持续 15 分钟未止血按 P1 升级值班主管/二级。
- **证据**：错误率/延迟监控截图或导出、5xx 日志摘要、traceId、最近发布记录。
- **相关章节与演练**：§6.2、§7.4、§8.1.1、§8.3.5；演练归 M6 外部监控接入。

### RB-OPS-04 检测时延超标（DetectionLatencyP95Warning/Critical）

- **关联告警与级别**：`DetectionLatencyP95Warning`/`DetectionLatencyP95Critical`；warning/critical（P2/P1）。
- **影响**：检测结果输出延迟，影响处置时效与 SLO。
- **判断**：
  ```bash
  curl -fsS "$DATA_URL/api/v1/metrics" | jq '.detection_latency, .throughput'
  curl -fsS "$DATA_URL/api/v1/detection/stats" | jq .
  ```
  核对检测 P95（>5s warning / >10s critical）、规则复杂度/最近规则发布、CPU/内存/GC、PostgreSQL/Outbox 写入与 Kafka 投递延迟、突发流量。
- **止损**：回滚最近规则变更（§7.4.2/§7.4.5）；暂停高成本/新增规则或按 §7.5 摘流/只读保护；扩容数据面/数据库资源（按部署形态与变更流程）。
- **恢复**：延迟回落到预算内；Outbox 积压消化；确认检测结果无丢失、处置未因延迟误触发。
- **验证**：指标 P95 恢复、抽样事件时间→结果时延正常、告警恢复、SLO 评估更新。
- **升级**：持续 30 分钟或伴随处置失败/积压上升升级二级。
- **证据**：延迟指标与吞吐、规则版本/回滚审计、数据面日志/资源曲线。
- **相关章节与演练**：§6.2、§7.4.2、§8.1.1、§8.3.4；生产目标环境性能验收归 M6。

### RB-OPS-05 处置成功率下降（EnforcementSuccessRateWarning/Critical）

- **关联告警与级别**：`EnforcementSuccessRateWarning`/`Critical`；warning/critical（P2/P1）。
- **影响**：阻断/隔离/限速等处置未生效或失败，可能导致合规风险或批量误阻断。
- **判断**：
  ```bash
  curl -fsS "$DATA_URL/api/v1/enforcement/stats" | jq .
  curl -fsS "$DATA_URL/api/v1/metrics" | jq '.enforcement'
  # 门户 /actions 查看失败/重试/补偿/回滚动作与审批状态
  ```
  核对近 5 分钟成功率（<99% warning / <95% critical）、回读不一致/设备不可达/适配器错误、命令 `command_id` 是否重复、审批/生效窗口是否有效、最近策略/规则变更与批量动作。
- **止损**：
  1. 若存在批量误阻断风险，立即按 §7.5 急停/只读，停止自动处置；
  2. 触发补偿回滚/按 §7.4.7 应急名单撤销（如适用）；禁止重复下发同一 `command_id`；
  3. 保留失败命令、回读结果与设备/适配器日志。
- **恢复**：修复设备连通性/适配器/策略后按审批重新执行或补偿；确认回读一致与终态审计。
- **验证**：成功率恢复 ≥目标、无悬挂命令、告警恢复；抽查动作状态与回读结果、审计链有效。
- **升级**：批量误阻断/核心区域受影响立即升级三级；持续 15 分钟未恢复按 P1 升级。
- **证据**：动作列表与命令 ID、回读结果、设备日志、策略/规则版本、审计记录。
- **相关章节与演练**：§7.5、§7.4.7、§8.1.1、§8.2 RB-OPS-12；M6 目标环境联调。

### RB-OPS-06 区域断网/对账滞后（RegionSyncLag/Offline/Reconcile）

- **关联告警与级别**：`RegionSyncLagWarning`/`Critical`、区域离线、对账失败/差异；warning/critical（P2/P1）。
- **影响**：区域与中心状态漂移或区域离线，跨区域报表/期望状态不一致；区域本地检测处置可能需要继续自治。
- **判断**：
  - 门户 `/autonomy` 查看区域状态（ONLINE/OFFLINE/OUT_OF_SYNC）、期望/实际版本、差异、连续失败次数、离线时长与缓冲事件；`/federation` 查看区域连通/聚合。
  - 接口：`GET $CONTROL_URL/api/v1/regions/$REGION/autonomy/status`、`GET $CONTROL_URL/api/v1/rules:diff`、`GET $CONTROL_URL/api/v1/rules:desired-state`、`POST $CONTROL_URL/api/v1/rules:ack`；数据面 `GET $DATA_URL/api/v1/autonomy/status`。
  - 检查区域网络/网关、数据面健康、Kafka/PostgreSQL、心跳与中心-区域链路。
- **止损**：
  1. 区域继续本地闭环，不手工修改本地策略/数据；中心侧记录离线区域与影响范围；
  2. 检查链路/网络策略/证书/Ingress，不要重启或清空区域数据；
  3. 如差异涉及冲突，保留差异 CSV/审计证据，按 §7.4.4 处理。
- **恢复**：链路恢复后等待/触发对账（`POST /api/v1/regions/{regionId}/autonomy/reconcile` 或数据面 `POST /api/v1/autonomy/reconcile`，需权限）；自动追平缺失/落后差异；冲突项人工确认；缓冲事件幂等补传。
- **验证**：区域状态回归非 OFFLINE、`inSync=true`/差异清零、连续失败计数归零；规则/策略/配置 ACK 与审计链有效；补传事件无重复/丢失。
- **升级**：30 分钟未收敛升级二级；P1 或数据主权/跨域审计受影响立即升级三级。
- **证据**：自治状态与差异导出、同步版本/ACK、网络/日志、审计链校验结果。
- **相关章节与演练**：§7.4.4、§8.1.1、§9.7.1；本地 72h 确定性演练见 dev 记录，生产 72h 现场演练归 M6。

### RB-OPS-07 SLO 燃烧与发布冻结（Slo*FastBurn/SlowBurn/BudgetExhausted）

- **关联告警与级别**：`Slo*FastBurn`/`Slo*SlowBurn`/`Slo*BudgetExhausted`；critical/warning（P1/P2）。
- **影响**：错误预算快速燃烧或耗尽，非紧急发布被冻结，系统可靠性下降。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/slos" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' | jq .
  curl -fsS "$CONTROL_URL/api/v1/release-freeze" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' | jq .
  ```
  核对燃烧率（1h/5m >14.4、6h/30m >6、3d/6h >1）或 30d 达标比例低于目标；定位影响指标（检测时延、处置成功率、API 可用性、区域同步）。
- **止损**：暂停非紧急发布/变更；优先恢复可靠性（回滚最近变更/扩缩容/修复依赖/按 §7.5 急停或摘流）；检查是否由错误发布或过载导致。
- **恢复**：修复根因并观察指标恢复；`POST /api/v1/slos:evaluate`（ADMIN）刷新评估；预算恢复按 10% 滞回自动解除冻结或由 ADMIN 按受控流程手动解除（`POST /api/v1/release-freeze`，填写原因与变更单，写审计）。
- **验证**：SLO 看板/评估恢复、燃烧率下降、冻结状态符合预期、告警恢复；相关修复变更已留痕。
- **升级**：预算耗尽/发布冻结影响重大发布时通知发布负责人；持续燃烧升级值班主管/二级。
- **证据**：SLO 看板/评估输出、错误预算、发布冻结记录与审批、回滚/修复记录。
- **相关章节与演练**：§8.1.1、§7.4、§3；目标环境 APM/SLO 校准归 M6-04。

### RB-OPS-08 Kafka/Outbox 积压与死信（Backlog/DLQ）

- **关联告警与级别**：Kafka/Outbox 积压、死信/背压/容量告警；warning/critical（P2/P1）。
- **影响**：采集/检测/处置投递延迟或丢失风险，可能触发死信或重复消费风险。
- **判断**：
  ```bash
  curl -fsS "$DATA_URL/api/v1/metrics" | jq '.throughput, .detection_latency'
  curl -fsS "$DATA_URL/api/v1/ingest/stats" | jq .
  # PostgreSQL 只读查询（使用受控只读账号/容器，不输出敏感连接串）
  # SELECT count(*) FROM outbox WHERE published_at IS NULL;
  # SELECT id, attempts, last_error FROM outbox WHERE published_at IS NULL ORDER BY created_at LIMIT 20;
  ```
  检查消费位点/分区倾斜、消费者健康、Kafka broker/网络、磁盘、死信计数、最近批量事件或上游重放。
- **止损**：扩容消费者或限流上游（按变更流程）；修复 Kafka/数据库/下游；保留死信与位点证据，**禁止直接重置位点**；必要时按 §7.5 摘流减少新增事件。
- **恢复**：Kafka/下游恢复后 Outbox 积压逐步消化；死信经受控接口/流程重放（`/api/v1/ingest/dead-letters` 内部受控端点，保留 `event_id` 幂等，重放写审计），确认无重复处置/审计。
- **验证**：未发布 outbox 归零、死信归零/已分类、消费位点推进、检测/处置计数恢复、审计链有效。
- **升级**：积压持续增长或影响处置/合规时升级二级；15 分钟未止血按 P1。
- **证据**：位点与积压指标、死信 ID/重放审计、Kafka/数据库日志、traceId。
- **相关章节与演练**：§6.2、§8.1.1、§8.3.4；本地故障注入/混沌演练见 dev 记录，生产归 M6。

### RB-OPS-09 证书到期、备份失败与磁盘/容量

- **关联告警与级别**：证书到期预警、备份失败/恢复异常、磁盘/容量告警；warning/critical（按阈值）。
- **影响**：TLS 中断、备份不可用/无法恢复或存储耗尽，影响可用性与合规。
- **判断**：
  ```bash
  curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
    "$DATA_URL/api/v1/inspections/latest" | jq '.items[] | select(.name=="certificate" or .name=="disk" or .name=="backup")'
  df -h
  ls -l "$INSPECTION_BACKUP_DIR" 2>/dev/null || true
  # 证书只读检查（不输出私钥）：
  # openssl x509 -noout -subject -enddate -fingerprint -sha256 -in <cert>
  ```
  核对证书剩余有效期（≤7 天 FAIL、≤预警窗口 WARN）、磁盘水位/容量趋势、备份目录可访问性/最近产物年龄（默认 >36h FAIL）、校验和。
- **止损**：
  - 证书：按 §6.5.1 续期/替换并重载，验证证书链与服务；禁止关闭 TLS 校验。
  - 磁盘：清理可安全清理的日志/临时产物或扩容；保留现场与审计数据，禁止删除审计/未归档数据。
  - 备份：排查备份任务/存储权限/空间；按 §6.6.1–§6.6.3 重跑备份并校验；不要用未知备份覆盖。
- **恢复**：巡检项恢复正常；证书有效、容量余量恢复、备份可读/校验通过；必要时按 §6.6.2/§6.6.3 恢复演练验证。
- **验证**：`inspection/latest` 对应项 PASS/WARN 解除；健康/TLS 与主链 smoke；备份 `sha256sum -c`/`manifest.txt`（`secrets_included=false`）确认。
- **升级**：证书过期/备份不可恢复/磁盘 ≥90% P1 立即升级；持续容量不足升级二级。
- **证据**：巡检报告、`df`/容量曲线、证书指纹与到期时间、备份日志/校验和、恢复耗时。
- **相关章节与演练**：§6.6.1–§6.6.3、§6.5.1、§6.7；目标环境证书/备份验收归 M6。

### RB-OPS-10 审计链/根哈希/WORM 异常

- **关联告警与级别**：审计链断裂、根哈希锚点异常、WORM/归档失败、`AUDIT_CHAIN_TAMPERED`/`AUDIT_ARCHIVE_FAILED`；critical（P1）。
- **影响**：审计不可信或合规留存受阻，可能涉及数据主权/安全事件。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/audit:verify" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' | jq .
  curl -fsS "$CONTROL_URL/api/v1/audit:archives:verify" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' | jq .
  # 门户 /audit 查看链校验、区域根哈希锚点、归档清单、删除证明与导出审计
  ```
  核对链域/序号连续性、`valid=false`/问题列表、锚点连续性、归档对象校验和、删除证明；检查数据面/WORM/对象存储权限与磁盘。
- **止损**：
  1. 冻结相关审计写入/变更并保留现场，**禁止绕过校验、手工改审计行或删除证据**；
  2. 若涉及安全/数据主权立即上报三级与安全审计，隔离可疑访问（必要时按 §7.5 只读/急停）；
  3. 保留校验输出、链域/序号、对象键/校验和、时间线与 traceId。
- **恢复**：按安全/审计与开发负责人评估后执行修复/重建（依据 [system-design.md](design/system-design.md) 审计链设计、[compliance-baseline.md](compliance-baseline.md) 与事件流程）；WORM/对象存储恢复后重试归档/锚定；完成后重新校验链连续与锚点一致。
- **验证**：`audit:verify` 与 `audit:archives:verify` 返回有效；新审计记录正常落链；删除证明/保留策略合规；事件记录与改进项归档。
- **升级**：立即升级值班主管、安全与三级（P1）；必要时启动合规/安全事件流程。
- **证据**：链校验/归档校验输出、链域与序号、封存证据、恢复操作审计、事件报告。
- **相关章节与演练**：§7.4.3、§8.1.1、§8.3.8；审计归档开发态见 dev 记录 §7.4.7；目标环境 WORM 验收归 M6。

### RB-OPS-11 通知失败与规则/策略/配置同步失败

- **关联告警与级别**：`NOTIFICATION_FAILED`、`RULE_COMPILE_FAILED`/`POLICY_SYNC_REJECTED`/`CONFIG_SYNC_REJECTED` 等同步校验失败告警；warning（P2），连续失败/影响业务升级。
- **影响**：通知未送达或期望状态未生效，可能影响告警响应与策略执行。
- **判断**：
  - 门户 `/alerts` 查看告警详情、事件时间线（通知状态）与投递失败原因；检查外部通道/Secret/网络/签名；检查告警通知配置（`ALERT_WEBHOOK_URL`/SMTP/IM/Secret 文件）与维护窗口/抑制规则。
  - 规则/策略/配置：查看 `/rules`（规则发布/期望状态/差异）、`/policies`（策略区域对账）、`/configs`（配置版本/区域状态）；接口 `GET /api/v1/rules:diff`、`GET /api/v1/rules:desired-state`、`GET /api/v1/rules:releases`；检查校验错误、生效窗口与区域 ACK。
- **止损**：
  - 通知：检查通道可达性/密钥/签名与时间窗，保留旧配置；必要时切换备用通道（仅受控渠道），不要为绕过故障关闭通知或审计。
  - 规则/策略/配置：回退最近变更版本（§7.4.2/§7.4.5），修复 DSL/校验/绑定/凭据内容问题后重新校验发布；保留旧版本与差异证据。
- **恢复**：修复外部通道/配置/版本后重新同步并确认区域 ACK/校验通过；对延迟/失败通知按受控方式补发摘要（不含 L3 明文）；确认告警状态与审计。
- **验证**：`/alerts` 无新失败告警、投递/同步成功；`rules:diff` 一致、策略/配置区域对账一致；审计写入正确；通知测试/演练通过。
- **升级**：P2 30 分钟未恢复升级二级；若涉及阻断类规则未生效/批量配置错误升级 P1。
- **证据**：告警事件/投递日志、同步版本/ACK、回滚审计、外部通道配置（不含密钥）。
- **相关章节与演练**：§7.4.2、§7.4.5、§8.1.1；本地通知降级演练 `scripts/release/observability-drill.sh`；生产外部通道归 M6。

### RB-OPS-12 急停/只读/模型漂移/安全事件/break-glass

- **关联告警与级别**：急停/只读/摘流、模型漂移、P1 安全告警、异常 break-glass 访问；critical（P1）。
- **影响**：自动处置失控、模型异常或应急访问风险，可能造成批量误阻断/合规与安全事件。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/control/emergency-stop" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' | jq '{items, effective, readOnly, regionShed}'
  curl -fsS "$DATA_URL/api/v1/control/emergency-stop/status" | jq .
  # 门户 /runtime、/models、/audit 查看应急状态、模型漂移/回滚与 break-glass 审计
  ```
  核对急停/只读/摘流是否被预期激活、审批/复核/原因、模型路由/漂移阈值与回滚状态、break-glass 激活人/审批人/TTL/访问记录；检查异常时间线与影响范围。
- **止损**：
  1. 自动处置失控：按 §7.5 确认/启用急停或只读/摘流，保留检测结果与审计；
  2. 模型漂移/异常：按 §7.4.6 回滚模型版本（或确认自动回滚），模型异常默认只告警不自动阻断；
  3. 安全事件/break-glass：按 §5.1.1 立即吊销异常激活、撤销会话、隔离相关账号/密钥；保留全部操作审计并触发安全事件流程；必要时按 §7.4.7 撤销误拉黑名单。
- **恢复**：确认根因消除、误阻断范围恢复、模型/规则/策略版本稳定、应急状态解除并留审批/原因；break-glass 事件结束更换校验器并禁用开关；按 §8.1.4 完成复盘。
- **验证**：`/runtime` 状态恢复、处置/检测/策略正常；模型路由/版本正确；审计链完整且 `break-glass.access`/应急审计可查；无遗留悬挂动作/告警。
- **升级**：立即升级值班主管、安全与三级；涉及数据泄露/批量误阻断/审计不可用按最高优先级处理。
- **证据**：审批/复核记录、应急操作审计、模型/规则版本、告警与告警事件、24h 内复核记录。
- **相关章节与演练**：§7.5、§7.4.6、§5.1.1、§8.1.1；break-glass/应急本地演练见 dev 记录；生产现场流程归 M6。


### 8.3 常见故障处置


#### 8.3.1 快速诊断矩阵

| 现象 | 首查 | 处置 | 关联 Runbook |
|---|---|---|---|
| 中心不可达/门户无法登录 | 控制面健康、数据库、OIDC/IdP、网关 | 按 §8.3.2/§8.3.5；IdP 故障走 break-glass；必要时只读/急停 | RB-OPS-01、RB-OPS-12 |
| 区域离线/数据不更新 | 数据面健康、网络、自治状态、对账差异 | 区域本地闭环，恢复链路后对账/冲突确认 | RB-OPS-06 |
| Kafka/Outbox 积压 | 消费位点、分区倾斜、下游时延、死信 | 扩容消费者/限流上游/修复下游；禁止直接重置位点 | RB-OPS-08 |
| 处置不生效/批量失败 | 回读结果、设备可达性、适配器日志、策略/审批 | 急停/补偿回滚/批量撤销，禁止重复下发同一 `command_id` | RB-OPS-05、RB-OPS-12 |
| 检测延迟/P95 超标 | 指标、规则复杂度、资源、积压 | 回滚规则、降载/扩容、摘流保护 | RB-OPS-04 |
| 审计链异常 | `audit:verify`、归档/WORM、锚点 | 冻结写入、保留现场、安全升级、按规范修复 | RB-OPS-10 |
| 证书/磁盘/备份异常 | 巡检报告、`df`、证书到期、备份校验 | 续期/替换、清理或扩容、重做备份并校验 | RB-OPS-09 |
| 发布冻结 | `release-freeze`、SLO 评估 | 暂停非紧急发布，修复可靠性，按滞回/管理员解除 | RB-OPS-07 |
| 通知/同步校验失败 | 告警时间线、投递/同步日志、规则/策略/配置差异 | 修复通道/回滚版本/重新校验发布 | RB-OPS-11 |

#### 8.3.2 控制面/数据面启动失败

1. 查看容器/Pod 状态与启动日志，确认是配置校验失败、依赖不可达（PostgreSQL/Kafka/Vault/OIDC/证书文件）还是迁移失败；不要反复重启掩盖错误。
2. 检查必填 Secret/文件挂载存在且权限可读（Compose Secret 文件 `0644`、目录 `0700`；K8s Secret 只读挂载）；检查生产 profile 未误开 demo/测试头/fake KMS。
3. 数据库迁移：确认迁移 Job 成功、迁移数符合预期；`bash scripts/release/test-migrations.sh` 可在本地验证，不要手工改 schema history 或重复执行破坏性 SQL。
4. 配置变更回滚：恢复上一版本 env/values/Secret 后重启；记录原因与变更单；确认健康端点 `UP` 后继续验证主链。

#### 8.3.3 数据库连接与迁移失败

- 症状：健康检查 UP 但业务 5xx、日志 `connection refused`/`too many connections`/迁移锁等待/认证失败。
- 排查：容器/Pod 状态（`docker compose ps`/`kubectl get pods`）、数据库日志与连接数、磁盘空间、连接池配置、DSN/用户名口令 Secret 是否变化；禁止把明文连接串写入日志或工单。
- 处置：恢复数据库/网络/资源；释放异常连接（按受控数据库操作）；确认迁移成功与幂等；需要恢复时按 §6.6.1–§6.6.3 使用备份，先校验再恢复，禁止直接覆盖生产实例。
- 验证：健康端点、关键 API/BFF、迁移历史与 RLS/审计链校验；记录耗时与证据。

#### 8.3.4 Kafka/Outbox/死信排查

```bash
curl -fsS "$DATA_URL/api/v1/metrics" | jq '.throughput, .detection_latency'
curl -fsS "$DATA_URL/api/v1/ingest/stats" | jq .
# 在受控数据库只读会话执行（示例，不连接生产库时以当前环境变量为准）：
# SELECT count(*) FROM outbox WHERE published_at IS NULL;
# SELECT id, attempts, last_error FROM outbox WHERE published_at IS NULL ORDER BY created_at LIMIT 20;
```

- 积压先看消费位点、分区倾斜、下游时延与数据库写入；扩容消费者/限流上游/修复下方；禁止直接重置位点。
- 死信：先导出/保留死信证据（不回显原始敏感报文），确认原因与影响范围后按控制面 BFF（`GET /api/v1/ingest/dead-letters`、`GET /api/v1/ingest/dead-letters/{eventId}`、`POST /api/v1/ingest/dead-letters/{eventId}:replay`，重放需 `task:write` 与 `Idempotency-Key` 并写控制面审计 `ingest.dead_letter.replay` 与区域审计）或运维流程重放；重放保留 `event_id` 幂等。门户 `/datasources` 的死信队列面板支持按 sourceId/replayState 筛选分页查看并二次确认重放（只读角色禁用重放）；`/rules` 的规则样本抽取卡片调用 `POST /api/v1/rule-samples:extract` 并展示脱敏样本（观察员只读禁用）。
- 修复 PostgreSQL/Kafka 后无需重放已发布数据；确认积压消化、处置幂等与审计链有效。

#### 8.3.5 门户、认证与 OIDC 异常

- 门户 502/504：检查网关/Ingress、frontend 容器/Pod、控制面上游健康与代理超时；检查 `frontend` 依赖控制面 healthy 的顺序配置（§4.1）。
- 401/会话过期：检查浏览器时间/IdP 会话、Cookie Secure/SameSite、可信域；OIDC 未启用或 IdP 故障时按登录页提示，不降级测试身份；若 IdP 长时间不可用，按 §5.1.1 走 break-glass 并通知安全。
- 403/越域：确认当前角色、租户/区域范围与 IdP 组映射；跨区域 DENY 会写审计，不要尝试绕过；必要时由 IdP 管理员调整组后重新登录。
- 页面功能 404：检查数据面功能开关（名单/自治/数据源/审计归档等，§4.1）与部署版本；非浏览器/自动化测试覆盖层配置不得用于生产。
- 断线/实时状态降级：SSE 断线会自动重连并降级轮询；检查网关/代理缓冲与超时；持续异常转运维按 RB-OPS-01/§6。
- 验证：登录/退出、会话刷新、关键页面与 `/api/v1/auth/session` 正常；异常拒绝与访问写审计；不要泄露 cookie/令牌。

#### 8.3.6 证书、网关与 TLS

- 检查证书链与到期时间（`openssl x509 -noout -subject -enddate -fingerprint -sha256 -in <cert>`），确认域名/SAN 与访问域名一致；本地自签仅测试可使用 `-k`，生产用 `--cacert`/系统信任链。
- 网关 Nginx/Ingress 配置变更走 PR/变更单并灰度；重启/重载后验证 HTTP→HTTPS 跳转、健康端点与 `/api` 转发；如证书更新失败，恢复上一版证书/Secret 并排查 ACME/ClusterIssuer 或手工证书。
- 检查安全头/CSP 与前端构建（发布流水线自带）；不要为排查关闭 TLS/mTLS 校验。

#### 8.3.7 备份与恢复失败

- 校验备份：目录包含 `tcgp_control.dump`、`tcgp_data.dump`、`checksums.sha256`、`manifest.txt`（`secrets_included=false`）；`sha256sum -c checksums.sha256` 通过；篡改/缺失不得恢复。
- 恢复前：确认变更窗口、停止写入/缩容，记录当前 digest/迁移版本/备份时间点；恢复先到隔离实例验证再切换；禁止直接覆盖生产实例。
- 恢复后：按 §6.6.2/§6.6.3 启动并验证健康、TLS、主链 smoke、RLS/审计链与迁移幂等；记录 RTO/RPO 与失败点；恢复异常保留现场并按 §6.6.1 回滚/重试。

#### 8.3.8 审计/合规异常

- 链校验失败、锚点/归档/删除证明异常、导出失败/签名异常：按 RB-OPS-10 冻结相关写入并保留现场，禁止修改/删除审计数据；检查对象存储/WORM 权限、磁盘与归档任务。
- 审计查询/导出权限问题：确认 `audit:read`/`audit:export`/`audit:archive` 权限与审批编号/用途；导出写审计并带水印/HMAC 签名，导出文件按敏感级别保管。
- 合规留存/删除：到期删除必须按审批流程执行并生成不可变删除证明；未完成不得手工清理归档/热数据。


### 8.4 事件与问题管理


- 告警分级响应：P1 5 分钟内响应并升级值班主管；P2 15 分钟；P3 1 小时；P4 次日；P1 立即启动应急流程，每 30 分钟同步进展。
- 先止损后定位：优先摘流、回滚、降级、关闭自动处置或急停，避免扩大影响；所有操作按 Runbook 逐项留痕。
- 24 小时内完成初步复盘；5 个工作日内完成无责复盘（时间线、根因、影响、处置、改进项与责任人）；改进项进入 backlog 并在下次演练/发布验证闭环。
- 证据保留：告警 ID、traceId、日志片段、变更单/审批记录、命令输出与关键截图；截图与日志必须脱敏，禁止写入 L3 明文/密钥。



---

## 9. 运维管理流程与制度



### 9.1 角色职责与交接

| 角色 | 主要职责 | 关键约束 |
|---|---|---|
| 运维/值班负责人 | 值守、告警响应、巡检、变更窗口与升级沟通 | 执行 §8.1.3；P1 5 分钟内响应并同步值班主管；不得静默 P0/P1 |
| 发布负责人 | 版本发布、审批、制品校验与回滚决策 | 走受控发布入口；`prod` 环境必须人工审批；保留 run/审批证据 |
| 安全与审计 | 权限复核、break-glass 复核、审计链检查、漏洞 SLA | 禁止共享账号；Break-glass 事后 24 小时内复核 |
| 开发交付负责人 | 提供变更说明、迁移兼容性、回滚方案与 Runbook 更新 | 涉及运维/部署的变更必须同步本手册并评审 |
| 单人项目兼任 | 一人可兼任多角色，但必须按清单留痕、执行自审+AI 复核 | 高危操作以自动化门禁、变更单、break-glass 记录与事后审计替代双人复核 |

交接要求：每次值班/版本交接必须交接未关闭 P1/P2 告警、变更窗口、冻结状态（`GET /api/v1/release-freeze`）、备份与演练遗留项、证书/密钥到期项；交接记录不得包含密钥、令牌或 L3 明文（模板见附录 B.5）。




### 9.2 变更、发布与 Go/No-Go 管理

- 变更分级：标准变更（预授权模板）、一般变更（主管审批）、紧急变更（事后补审）；变更单至少记录变更内容、影响租户/区域与环境、风险与回滚方案、验证与通知对象、审批人与窗口（模板见附录 B.6）。
- 发布必须通过受控入口（release-please 自动 tag、tag push 或 `workflow_dispatch -f tag=vX.Y.Z`）并经过 `prod` Environment 审批与 `vulnerability-sla` 作业；禁止跳过门禁、使用 `latest` 或明文密钥。
- 发布前执行 `make verify-strict`、`make contract-check`（改动契约时）、`helm lint deploy/helm/*`（改动 deploy 时）、`make release-check TAG=vX.Y.Z`（发布前/后核对 4 镜像 digest、4 份 SBOM、前端包、Chart 与 `release-digests.txt`）。
- 发布变更冻结期间（SLO 错误预算耗尽或手动冻结，`GET /api/v1/release-freeze`）禁止非紧急发布；紧急发布须 ADMIN + 变更单并写 `release.freeze.override` 审计；回滚接口保持可用。
- 上线 Go/No-Go 必须完成附录 B.1 全部检查项；监控/告警/Runbook/值班表未就绪时判定 No-Go；目标环境 Go/No-Go 按 M6 执行。




### 9.3 备份、恢复与灾备演练制度

- 遵循 STD-OPS-001 §11：PostgreSQL 持续归档与每日全量、Kafka 可回放、对象存储版本化/生命周期、备份加密与异地保存；恢复演练至少每季度一次。
- 备份与恢复操作按 §6.6.1–§6.6.3 执行；演练步骤与证据见 [disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)；演练必须记录实际 RPO/RTO、失败点与改进项，未达标不得关闭。
- 目标环境主备切换/72 小时断网等生产演练归 M6-06；开发态/本地演练不得作为生产 SLA 证明。


### 9.4 证书、密钥与账号权限轮换制度

- 统一清单、轮换步骤与巡检见 §6.5；轮换/复核必须留痕，密钥/证书不得写入仓库、日志、工单或截图；轮换前后核对服务健康、审计与回滚窗口。
- 账号权限每季度复核、离职/转岗当日回收；break-glass 事后 24 小时内复核并更换校验器（§5.1.1）。



### 9.5 日常巡检制度

- 按 §6.7.1 的日/周/月/季/半年巡检表执行；巡检必须自动生成报告并留痕，异常项建单、定责、限期关闭。
- 巡检报告入口与异常闭环见 §6.3、§6.7.2；本地/开发演练与目标环境生产巡检区分，不互相替代。



### 9.6 事件与问题管理

- 事件分级响应、先止损后定位、24 小时初步复盘与 5 个工作日无责复盘、证据保留与脱敏要求见 §8.4 与 §8.1.3。
- 事件与问题闭环纳入月度度量与季度演练复核；重大事件对外沟通由指定发言人统一发布。

### 9.7 培训、演练与度量

#### 9.7.1 演练场景与验收标准


| 演练 | 频率 | 执行方式 | 验收标准/证据 |
|---|---|---|---|
| 本地健康与巡检演练 | 每月/版本变更后 | §6.1 命令 + `GET /api/v1/inspections/latest` | 健康端点 200、容器/Pod 正常、巡检报告生成且项状态符合阈值；记录环境/日期/命令输出（附录 G） |
| 恢复演练（本地真实主链） | 每季度/重大变更 | `bash scripts/release/recovery-drill.sh` | 迁移幂等、主链、重启/命令/DLQ/审计演练全部 PASS；原始日志与数据库快照归档 |
| 灾备演练（开发态） | 每季度 | `bash scripts/release/disaster-recovery-drill.sh` | 备份-恢复、控制面重启、Kafka/Redis 恢复通过；如实记录 RPO/RTO 与单机边界（归 M6 达标验收） |
| 可观测/告警演练 | 每季度 | `bash scripts/release/observability-drill.sh` | Prometheus/Alertmanager、签名 Webhook 降级、维护窗口延迟通知、死信告警、trace 脱敏通过 |
| 混沌演练（开发态） | 每半年 | `bash scripts/release/chaos-m3-drill.sh` | 断网/中心不可达、Kafka、PostgreSQL、对象存储故障场景 PASS；边界按报告 |
| 性能基线（本地） | 每半年/版本变更 | `perf-baseline.sh`、`perf-m3-baseline.sh` | 按门槛报告 P50/P95/P99、积压与资源；不替代目标环境 24h/50k EPS/容量验收 |
| 回滚演练 | 每季度 | 选 staging/隔离环境执行 §7.4 回滚并记录 | 回滚到上一 digest/版本成功，健康与主链恢复，耗时 ≤30 分钟（目标环境）；审计/证据完整 |
| break-glass/急停演练 | 每半年/人员变更 | 按 §5.1.1、§7.5 在隔离环境走审批/激活/吊销/解除 | 双人审批/自批拒绝/TTL/即时吊销/P1 审计有效；急停 10 秒内生效、审计完整 |
| 区域断网演练 | M6 目标环境现场（≥72h）；本地确定性验证按 dev 记录 | 断开中心-区域链路，区域本地运行；恢复后对账 | 区域 72h 自治、恢复后 ≤5 分钟对账、连续失败升级告警；现场证据归档（M6） |

- 演练记录必须包含日期、环境/形态、参与角色、范围、实际结果、失败点与改进项（附录 G）；未通过项必须建 Issue 并整改复验。
- 不得将本地/替身/短时演练结果标注为目标生产环境验收通过；目标环境演练按 [milestone-6-issues.md](milestone-6-issues.md) 执行。


#### 9.7.2 培训、演练与度量


- STD-DOC-001 §11 要求面向用户与运维的文档配套培训或演练；本手册与 [docs/user-manual.md](user-manual.md) 的评审、培训与演练记录统一登记在附录 G。
- 运维手册可执行演练通过率目标 100%（STD-DOC-001 §12）；未通过项必须记录原因与整改闭环。
- 文档版本变更必须同步修订记录、README 文档入口与门户帮助链接；历史章节编号保持兼容（附录 F）。


#### 9.7.3 前端质量与发布门禁



- 技术栈：React 19 + TypeScript 5 + Ant Design 6 + Vite 8（ADR-0017）；依赖精确版本并由 `pnpm-lock.yaml` 锁定。
- 本地/CI 必跑：`cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm size:check && pnpm audit --prod --audit-level high`。`pnpm size:check` 校验首屏预加载 JS+CSS gzip ≤300KB、单路由 chunk ≤150KB 且相对基线回退不超过 10%。
- 单测与 E2E 不得出现 `[antd:` 废弃 API 告警与 console error；`pnpm test:e2e:states -- --workers=2` 覆盖全部业务页面五态、WCAG 2.2 AA axe、200% 缩放代理（640×360）无横向滚动、键盘跳转/焦点可见/reduced-motion、权限/安全/运营场景及错误边界故障注入。
- 视觉回归：`pnpm test:e2e:visual`（基线位于 `tests/web/visual/visual.spec.ts-snapshots/`）；跨浏览器矩阵：`pnpm test:e2e:matrix`（Chromium/Firefox/WebKit）。夜间工作流 `.github/workflows/frontend-nightly.yml` 自动执行视觉回归、浏览器矩阵、依赖审计与包体预算；发布流水线 `publish-frontend` 在打包前强制重跑 lint/typecheck/test/audit/build/size:check。
- 前端 Nginx 模板统一设置 `Strict-Transport-Security`、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`、`Cross-Origin-Opener-Policy`、`Cross-Origin-Resource-Policy`、`Reporting-Endpoints` 与带 `report-to`/`report-uri` 的 CSP（`/csp-report` 接收 POST 返回 204）；生产构建不发布 source map（`vite.config.ts` 显式 `sourcemap: false`）。
- 轻量 RUM 与链路追踪：BFF 出站请求注入 `X-Trace-Id` 与 W3C `traceparent`；RUM 仅采集脱敏后的页面路径模板、API 路径模板、状态码、耗时、错误名称/脱敏摘要、租户/区域 ID 与 traceId，不采集 L3 明文/请求体/堆栈；通过 `VITE_RUM_ENDPOINT` 配置上报地址（`navigator.sendBeacon`），未配置时仅保留内存缓冲。

### 9.8 Runbook 索引与模板说明


- 每条告警必须关联 Runbook；无 Runbook 的告警不得上线（STD-OPS-001 §10）。索引见附录 A，详细步骤见 §8.2，模板字段对齐 STD-OPS-001 附录 A：`Runbook ID/关联告警/影响/判断/止损/恢复/升级/证据/演练`。
- 新告警上线前必须同步补充附录 A 对应行与 §8.2 详细步骤及演练记录；最近演练日期与结果不得为空，目标环境未演练须明确标注“归 M6”。


## 附录 A 告警 Runbook 索引

> 每条告警对应 Runbook ID；详细操作见 §8.2 对应小节。最近演练列记录本地只读健康检查/桌面推演；“归 M6”表示尚未在目标生产环境演练。

| Runbook ID | 关联告警 | 级别 | 影响摘要 | 详细操作 | 最近演练日期与结果 |
|---|---|---|---|---|---|
| RB-OPS-01 | `ControlPlaneDown`、控制面健康失败 | P1 | 门户、鉴权、BFF 与配置下发不可用 | [§8.2 RB-OPS-01](#rb-ops-01-控制面不可用controlplanedown) | 2026-12-27 本地健康检查通过（附录 G）；生产归 M6 |
| RB-OPS-02 | `DataPlaneDown`、数据面检测/处置异常 | P1 | 区域采集、检测与处置中断 | [§8.2 RB-OPS-02](#rb-ops-02-数据面不可用dataplanedown) | 2026-12-27 本地容器运行/健康检查通过（附录 G）；生产归 M6 |
| RB-OPS-03 | `ApiAvailabilityDegraded` / `ApiAvailabilityCritical` | P2/P1 | 控制面 API 可用性下降 | [§8.2 RB-OPS-03](#rb-ops-03-api-可用性下降apiavailabilitydegradedcritical) | 2026-12-27 本地健康端点 200（附录 G）；生产归 M6 |
| RB-OPS-04 | `DetectionLatencyP95Warning` / `Critical` | P2/P1 | 检测延迟超标 | [§8.2 RB-OPS-04](#rb-ops-04-检测时延超标detectionlatencyp95warningcritical) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-05 | `EnforcementSuccessRateWarning` / `Critical` | P2/P1 | 处置成功率下降或批量失败 | [§8.2 RB-OPS-05](#rb-ops-05-处置成功率下降enforcementsuccessratewarningcritical) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-06 | `RegionSyncLagWarning` / `Critical`、区域断网/对账失败 | P2/P1 | 区域与中心状态漂移或区域离线 | [§8.2 RB-OPS-06](#rb-ops-06-区域断网对账滞后regionsynclagofflinereconcile) | 2026-12-27 文档桌面推演；生产 72h 归 M6 |
| RB-OPS-07 | `Slo*FastBurn`、`Slo*SlowBurn`、`Slo*BudgetExhausted` | P1/P2 | 错误预算燃烧/耗尽、发布冻结 | [§8.2 RB-OPS-07](#rb-ops-07-slo-燃烧与发布冻结slofastburnslowburnbudgetexhausted) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-08 | Kafka/Outbox 积压、死信/背压告警 | P2/P1 | 投递延迟或丢失风险 | [§8.2 RB-OPS-08](#rb-ops-08-kafkaoutbox-积压与死信backlogdlq) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-09 | 证书到期、备份失败/恢复异常、磁盘/容量告警 | P2/P1 | TLS 中断、无法恢复或存储耗尽 | [§8.2 RB-OPS-09](#rb-ops-09-证书到期备份失败与磁盘容量) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-10 | 审计链断裂、根哈希锚点异常、WORM/归档失败 | P1 | 审计不可信、合规留存受阻 | [§8.2 RB-OPS-10](#rb-ops-10-审计链根哈希worm-异常) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-11 | `NOTIFICATION_FAILED`、规则/策略/配置同步校验失败 | P2 | 通知未送达或期望状态未生效 | [§8.2 RB-OPS-11](#rb-ops-11-通知失败与规则策略配置同步失败) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-12 | 急停/只读/模型漂移/安全事件/break-glass 告警 | P1 | 自动处置失控、模型异常或应急访问风险 | [§8.2 RB-OPS-12](#rb-ops-12-急停只读模型漂移安全事件break-glass) | 2026-12-27 文档桌面推演；生产归 M6 |

## 附录 B 运维检查清单与记录模板

### B.1 发布前与 Go/No-Go 检查

- [ ] 版本号、变更类型、影响环境与 Release Notes 已确认，无内部链接/主机名/敏感数据
- [ ] `make verify-strict`、`make contract-check`（契约改动）、`helm lint deploy/helm/*`（deploy 改动）、`make release-check TAG=vX.Y.Z` 通过
- [ ] 镜像使用不可变 digest，无 `latest`；4 份 SBOM、Chart、前端包与 `release-digests.txt` 可核对
- [ ] 数据库迁移已在一次性 PostgreSQL/测试环境验证并具备前向兼容/恢复方案，禁止破坏性 down
- [ ] 发布审批（`prod` Environment）、`vulnerability-sla` 作业与变更单记录完整；`prod` 未经人工审批不得发布
- [ ] 监控/告警/SLO/Runbook/值班表就绪，每条告警已关联附录 A 的 Runbook ID 且演练记录非空
- [ ] 备份与恢复演练达标，证书/密钥/账号权限完成交接
- [ ] 系统运维管理手册与系统用户使用手册已评审并完成对应培训/演练记录（附录 G）
- [ ] 安全、合规与数据主权项有专项评审记录；任一 P0 项未通过判定 No-Go

### B.2 日常巡检检查清单

- [ ] 每日：控制面/数据面/门户/网关健康检查全部正常
- [ ] 每日：证书到期、磁盘水位、Kafka/Outbox/死信/告警积压、对账差异、审计链校验、备份结果均有自动巡检报告
- [ ] 每日异常项已建单、定责、限期关闭并记录证据路径
- [ ] 每周/每月/每季度/每半年巡检按 §6.7.1 完成并归档报告
- [ ] 巡检报告生成/审计正常（`inspection.report.generated` 可查），无被忽略的 FAIL/WARN

### B.3 备份恢复与灾备检查

- [ ] 备份目录权限受控、`checksums.sha256` 校验通过、`manifest.txt` 声明 `secrets_included=false`
- [ ] 备份与 Secret/TLS 私钥分离存储；备份加密/异地保存策略符合要求
- [ ] 恢复演练/灾备演练按 §9.7.1 完成，实际 RPO/RTO、失败点与改进项已归档
- [ ] 恢复前已确认变更窗口、停止写入/缩容与隔离验证，未直接覆盖生产实例
- [ ] 恢复后健康、TLS、主链 smoke、RLS/审计链与迁移幂等验证通过

### B.4 证书、密钥与账号权限检查

- [ ] 证书到期前 30 天预警并完成续期；续期后证书链/域名/服务验证通过
- [ ] OIDC Secret、API Key、名单 DEK、HMAC 盐、Vault/KMS 密钥、break-glass 校验器按 §6.5.1 周期轮换/复核且有证据
- [ ] Break-glass 事件结束已吊销/禁用并 24 小时内复核
- [ ] 账号权限每季度复核，离职/转岗当日回收，无共享账号
- [ ] 密钥/证书未出现在仓库、日志、工单、截图或命令行历史

### B.5 值班交接记录模板

```text
交接时间：YYYY-MM-DD HH:mm（Asia/Shanghai）    交班人：____    接班人：____
未关闭 P1/P2 告警：<告警 ID / 状态 / 负责人 / 下一步>
最近变更与发布：<版本/digest / 变更单 / 观察窗口 / 回滚方案>
发布冻结/SLO 状态：<running/冻结；错误预算与燃烧率摘要；GET /api/v1/release-freeze>
备份与演练遗留项：<最近备份时间/校验结果 / 未关闭演练改进项>
证书/密钥/账号到期项：<对象 / 到期日 / 处理人>
未完成事件与证据位置：<Issue/附件/脱敏路径>
备注（不含密钥、令牌、L3 明文）：__________________________________
```

### B.6 变更单模板

```text
变更单号：CHG-YYYY-NNN        变更级别：标准 / 一般 / 紧急
变更内容与原因：____________________________________
影响环境/租户/区域/服务：___________________________
风险与影响评估：____________________________________
前置检查：健康检查 / 备份可用 / 回滚脚本与 digest / 容量余量 / 证书密钥状态
实施步骤（含命令与验证）：__________________________
回滚步骤与决策人：__________________________________
验证/观察窗口与负责人：_____________________________
通知对象：__________________________________________
审批人/时间：__________________  执行人/时间：__________________
```

### B.7 事件复盘模板

```text
事件标题/编号：____________  级别：P1/P2/P3/P4  日期：YYYY-MM-DD
时间线（发现/响应/止损/恢复/关闭）：
影响范围（租户/区域/业务/数据）：
根因与触发条件：
处置与止损措施（含回滚/急停/变更单）：
证据（告警 ID、traceId、日志/指标、命令输出、发布 run；脱敏）：
改进项（负责人/期限/验证方式）：
残余风险与遗留 Issue：
24h 初步复盘 / 5 工作日无责复盘：____________
```

## 附录 C 命令行与脚本速查

### C.1 发布与运维脚本（scripts/release/）

| 脚本 | 用途 | 关键环境变量/说明 |
|---|---|---|
| `scripts/release/tcgp-deploy.sh` | **五形态 one-stop 入口**：preflight→configure→deploy→verify（含访问摘要）；支持 `--dry-run`/`--verify-only`/`--apply-secrets`/`--explain`/`--init-profile`/`--stage` | `--topology A|B|C|D|E`、`--role center/region|all`、`--mode gitops|helm|compose`、`--profile <无密钥 profile>`；退出码 0/1/2 |
| `scripts/release/verify-deployment.sh` | **统一部署后验证**：输出 PASS/FAIL/SKIP/MANUAL、`verify-report.json` 与 `access.txt`；可 `--access-only` 仅输出访问摘要 | `--topology`、`--role`、`--profile`、`--report-dir`、`--render-dir`、`--json`；退出码 0/1/2 |
| `scripts/release/preflight-production.sh` | 生产部署静态/集群只读预检（one-stop 复用） | `CONTROL_DIGEST`/`DATA_DIGEST`/`FRONTEND_DIGEST`/`FLYWAY_DIGEST`、`CHECK_CLUSTER=0/1`、`PRECHECK_ROLE=all|center/region`、`REQUIRE_ARGOCD_CRD=0/1`、`*_EXTRA_VALUES_FILE`、`KUBE_CONTEXT`、`NAMESPACE` |
| `scripts/release/preflight-k3s-single.sh` | 形态 E K3s 单节点预检（one-stop 复用） | `CHECK_CLUSTER=0/1`、`KUBE_CONTEXT`、`INGRESS_CLASS`、`CLUSTER_ISSUER`、`*_EXTRA_VALUES_FILE` |
| `scripts/release/install-k3s-single.sh` | 形态 E 安装三角色并等待 rollout（one-stop 复用；`SKIP_PREFLIGHT=1` 由调用方已完成预检时跳过内部预检） | 同上；`SKIP_SMOKE=1` 可跳过内置冒烟；`*_EXTRA_VALUES_FILE` 注入 profile 覆盖 values |
| `scripts/release/deploy-staging.sh` | 不可变 digest 部署 staging 三角色并跑 smoke | `CONTROL_DIGEST`/`DATA_DIGEST`/`FRONTEND_DIGEST`/`FLYWAY_DIGEST`、`NAMESPACE` |
| `scripts/release/smoke-staging.sh` | 运行四类真实 staging smoke | `CONTROL_BASE`、`DATA_BASE`、`WEB_BASE_URL` 等 |
| `scripts/release/resolve-release-tag.sh` | 解析发布事件应否发布及 tag | 由 `.github/workflows/release.yml` 调用，禁止手工绕过 |
| `scripts/release/verify-release.sh` | 校验 Release 资产/SBOM/Chart/digest/签名 | `TAG`；`CHECK_IMAGES=1` 启用镜像/签名校验；`make release-check TAG=...` |
| `scripts/release/validate-compose-prod.sh` | 形态 D 静态/TLS/Secret 校验 | 读取 `deploy/compose/prod/` 配置 |
| `scripts/release/rollout-region.sh` | 逐区域发布区域数据面 | `KUBE_CONTEXT`、`REGION_ID`、`DATA_DIGEST`、`FLYWAY_DIGEST`、`NAMESPACE` |
| `scripts/release/backup-compose.sh` | 形态 D 备份 PostgreSQL 两库 | `COMPOSE_ENV_FILE`、`BACKUP_DIR`、`BACKUP_KEEP` |
| `scripts/release/restore-compose.sh` | 形态 D 恢复（需显式确认） | `CONFIRM_RESTORE=1`、`COMPOSE_ENV_FILE`；可选 `RESTORE_START_SERVICES=1` |
| `scripts/release/backup-k3s-single.sh` | 形态 E K3s 单节点备份 | `KUBE_CONTEXT`、`NAMESPACE`、`BACKUP_DIR`、`BACKUP_PG_IMAGE`（固定 digest） |
| `scripts/release/restore-k3s-single.sh` | 形态 E K3s 单节点恢复（默认先缩容） | `CONFIRM_RESTORE=1`、`BACKUP_DIR`、`BACKUP_PG_IMAGE`、`RESTORE_START_APPS=1` |
| `scripts/release/test-migrations.sh` | 一次性 PostgreSQL 迁移/角色边界验证 | `POSTGRES_IMAGE`、`FLYWAY_IMAGE` |
| `scripts/release/recovery-drill.sh` | 本地真实主链恢复演练 | 独立 Compose 项目，产物 `.artifacts/recovery/` |
| `scripts/release/disaster-recovery-drill.sh` | 灾备/RPO/RTO 开发态演练 | 产物 `.artifacts/dr-drill/` |
| `scripts/release/observability-drill.sh` | 可观测/告警/通知降级/静默演练 | 产物 `.artifacts/m2-03-obs/` |
| `scripts/release/perf-baseline.sh` | 2,000 终端真实主链性能基线 | 产物 `.artifacts/perf/` |
| `scripts/release/perf-m3-baseline.sh` | 10,000 终端稳态+突发短基线 | `M3_DEVICES`/`M3_STEADY_MS`/`M3_BURST_MS` 等；产物 `.artifacts/perf-m3/` |
| `scripts/release/chaos-m3-drill.sh` | 断网/Kafka/PostgreSQL/对象存储故障混沌演练 | 产物 `.artifacts/chaos-m3/` |
| `scripts/release/m3-local-multi-region.sh` | 本地多区域清单渲染/应用（开发态） | 默认输出 `.artifacts/m3-local-multi-region/`；`APPLY=1` 需 `KUBE_CONTEXT` |
| `scripts/release/coverage-dataplane.sh` | 数据面核心包真实加权覆盖率校验（≥70%） | 用于质量门禁，不直接改变生产 |

### C.2 常用命令速查

```bash
# 健康与日志
curl -fsS "$CONTROL_URL/api/v1/health" | jq .
curl -fsS "$DATA_URL/api/v1/health" | jq .
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" ps
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" logs --tail=200 control-plane
kubectl -n tcgp get pods

# 发布与验证
bash scripts/release/tcgp-deploy.sh --topology <A|B|C|D|E> --profile /etc/tcgp/profile.env --dry-run
bash scripts/release/verify-deployment.sh --topology <A|B|C|D|E> [--role <center|region|all>] --profile /etc/tcgp/profile.env
make verify-strict
make contract-check
helm lint deploy/helm/tcgp
make release-check TAG=vX.Y.Z
gh workflow run release.yml --ref main -f tag=vX.Y.Z   # 仍需 prod 人工审批与 vulnerability-sla

# 回滚
helm history tcgp-control-plane -n tcgp-staging
helm rollback tcgp-control-plane <REVISION> -n tcgp-staging --wait
# 形态 D：回退 deploy/compose/prod/compose.env 中镜像 digest 后重新校验并 up -d --remove-orphans

# 审计与只读校验
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR'   "$CONTROL_URL/api/v1/audit:verify" | jq .
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER'   "$CONTROL_URL/api/v1/rules:diff" | jq .
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER'   "$CONTROL_URL/api/v1/release-freeze" | jq .
```

> 所有生产命令必须使用受控身份与最小权限；示例中的本地可信头（`X-Tenant-Id`/`X-Roles`）仅用于本地/测试模式。命令输出与日志必须脱敏，禁止保存密钥、令牌、L3 明文。


## 附录 D 环境变量与配置参考

> 本附录汇总控制面/部署配置与数据面/接入/检测/L3/告警/巡检配置。所有 Secret/口令/令牌仅通过 Secret 文件或受控环境注入；生产配置以 `deploy/` 模板与代码校验为准，禁止把真实值写入仓库或日志。
>
> **部署参数（profile）事实源**：五形态 one-stop 部署参数、必填/默认/示例/落点与必需 Secret 文件清单统一由 `deploy/params/topology-params.json` 定义，使用 `scripts/release/tcgp-deploy.sh --topology <形态> --explain` 查看；本附录 D.1 为运行时/Chart 配置摘要，profile 参数不在此重复维护。

### D.1 控制面、门户、算法与部署配置摘要

| 类别 | 配置键/变量 | 默认/示例 | 适用形态 | 说明/生产约束 |
|---|---|---|---|---|
| 控制面基础 | `SPRING_PROFILES_ACTIVE`、`AUDIT_STORE`、`CONTROL_PLANE_DB_URL`、`CONTROL_PLANE_DB_USERNAME`、`CONTROL_PLANE_DB_PASSWORD`、`CONTROL_PLANE_DB_POOL_SIZE` | 空 / `postgres` / `jdbc:postgresql://.../tcgp_control` / `tcgp_app` / Secret / `20` | D/E/A/B/C | 密码仅 Secret；`tcgp_app` 非 owner/非 BYPASSRLS |
| 控制面安全 | `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED`、`AUTH_OIDC_*`、`AUTH_OIDC_CLIENT_SECRET`、`AUTH_API_KEY_ENABLED`、`AUTH_API_KEY_STORE`、`AUTH_API_KEY_REQUIRE_MTLS` | `false` / 见 §5.1 / Secret / `true` / `postgres` / `true` | D/E/A/B/C | 生产禁止测试头；OIDC 与测试头互斥；API Key 必须 mTLS |
| 内部 mTLS | `TCGP_SECURITY_INTERNAL_MTLS_ENABLED`、`PORT`、`CERT_FILE`、`KEY_FILE`、`CA_FILE`；Helm `internalMtls.enabled/port/existingSecret/mountPath/controlPlaneURL` | `true` / `8443` / `/run/secrets/...` 或 `/etc/tcgp/internal-mtls` | E/A/B/C/D | 生产必须启用；A/B/C 跨集群必须显式可达 `https://<host>:8443` |
| break-glass | `BREAK_GLASS_ENABLED`、`ACCOUNT_ID`、`TENANT_ID`、`REGION_IDS`、`CREDENTIAL_FILE`、`SESSION_TTL`、`APPROVAL_TTL` | `false` / `break-glass` / 空 / 空 / `/run/secrets/break_glass_credential` / `24h` / `1h` | D/E/A/B/C | 启用时必须 OIDC=true、测试头=false；校验器仅 PBKDF2 JSON |
| 控制面跨域/路由 | `DATA_PLANE_URL`、`REGION_DATA_PLANE_ROUTES` | 区域 HTTPS 网关 / 空 | E/A/B/C（多区域可选） | 生产 `DATA_PLANE_URL` 必须 HTTPS 且非 `*.svc` |
| 门户 | `CONTROL_PLANE_URL`（frontend `config`）、`VITE_RUM_ENDPOINT`、Ingress `hosts/tls/className/annotations` | `http://tcgp-control-plane:8080` / 空 / 按环境 | E/A/B/C/D | 生产 OIDC；`VITE_AUTH_MODE=dev-headers` 仅本地 smoke |
| 算法 | `PORT`、`BEHAVIOR_REGISTRY_DIR`、`BEHAVIOR_MODEL_NAME`、`BEHAVIOR_TIMEOUT_MS`、`PYTHONDONTWRITEBYTECODE`、`BEHAVIOR_SIGNING_KEY`（Secret）、`registry.existingClaim`、`training.enabled/schedule/existingConfigMap/configKey`、`drift.enabled/schedule/existingConfigMap/configKey` | `8082` / `/var/lib/tcgp/algorithm/registry` / `behavior-baseline` / `100` / `1` / Secret / 生产必填 / `true` `0 2 * * *` / `false` `0 3 * * *` | 算法部署 | 签名密钥仅 Secret；PVC 生产必填；漂移默认关闭 |
| Helm 通用 | `role`、`deploymentProfile`、`replicaCount`、`image.repository/tag/digest/pullPolicy`、`service`、`resources`、`probes`、`securityContext`、`podSecurityContext`、`topologySpreadConstraints`、`priorityClassName`、`imagePullSecrets` | 见 `values.yaml` | E/A/B/C | `staging/production` 强制 digest；禁止 latest |
| Helm 扩缩/可用性 | `podDisruptionBudget`、`autoscaling`、`ingress`、`networkPolicy`、`serviceMonitor`、`strategy`、`terminationGracePeriodSeconds` | 生产基线：control-plane 3 副本 HPA 3–10 PDB minAvailable 2；data-plane 2 副本 HPA 2–8 PDB 1；frontend 2 副本 HPA 2–6 PDB 1 | E/A/B/C | 生产 NetworkPolicy 必须显式 egress；frontend 不启用 ServiceMonitor |
| Helm 迁移/规则 | `migrations.enabled/image.digest/existingSecret`、`detectionRules.enabled/mountPath`、`extraPorts`、`extraVolumes/extraVolumeMounts`、`config`、`env`、`existingSecret`、`extraEnvFrom` | 生产迁移启用；规则/证书经 extraVolumes 挂载 | E/A/B/C | 迁移 Secret 需 `FLYWAY_URL/FLYWAY_USER/FLYWAY_PASSWORD`；非敏感配置才放 config/env |
| Compose 形态 D | `COMPOSE_PROJECT_NAME`、`*_IMAGE`、`TCGP_SECRETS_DIR`、`TCGP_RULES_DIR`、`CONTROL_PLANE_ENV_FILE`、`DATA_PLANE_ENV_FILE`、`HTTP_PORT`、`HTTPS_PORT`、`SYSLOG_TLS_BIND/PORT` | 见 `deploy/compose/prod/compose.env.example` | 形态 D | 所有镜像固定 digest；仅暴露网关与 6514；可由 profile 渲染生成 |
| one-stop profile | `deploy/params/topology-params.json` + `deploy/profiles/*.env.example`；`tcgp-deploy.sh --explain` | profile 只含非敏感配置与 Secret 引用 | A/B/C/D/E | 参数表见 §4 各形态；渲染产物 0600；密钥不入 profile/报告/日志 |

### D.2 数据面、接入、检测、L3、告警与巡检环境变量

> 以下为数据面/接入/检测/L3/告警/巡检环境变量参考；控制面/部署配置见 D.1 与 §5。表中 `§4.x` 为开发态实现/验证记录（[dev-verification-records.md](dev-verification-records.md) 对应小节）；若与当前代码校验或模板不一致，以代码、`.env.example` 与模板为准。

采集接入默认关闭，按需设置以下环境变量：

| 变量 | 默认 | 说明 |
|---|---|---|
| `INGEST_SYSLOG_UDP_ADDR` / `INGEST_SYSLOG_TCP_ADDR` | 空 | RFC5424 Syslog 明文监听地址，如 `:5514`；生产试点应关闭明文监听并改用 TLS |
| `INGEST_SYSLOG_TLS_ADDR` | 空 | RFC5424 over TLS 监听地址，如 `:6514`；启用时必须配置证书/私钥文件 |
| `INGEST_SYSLOG_TLS_CERT_FILE` / `INGEST_SYSLOG_TLS_KEY_FILE` | 空 | 服务端证书与私钥文件路径（由 Secret 挂载注入，禁止写入仓库/镜像/ConfigMap） |
| `INGEST_SYSLOG_TLS_CLIENT_CA_FILE` | 空 | 非空时强制客户端证书验证（mTLS），CA 文件由 Secret 挂载注入 |
| `INGEST_PULL_URL` | 空 | HTTP Pull 数据源地址；`INGEST_PULL_INTERVAL` 默认 `30s`；生产必须使用 `https://` 且 `INGEST_PULL_REQUIRE_TLS=true` |
| `INGEST_PULL_CA_FILE` | 空 | HTTP Pull 自定义 CA 文件；为空时使用系统根证书 |
| `INGEST_PULL_CLIENT_CERT_FILE` / `INGEST_PULL_CLIENT_KEY_FILE` | 空 | 成对配置时启用 Pull mTLS，文件由 Secret 挂载注入 |
| `INGEST_PULL_REQUIRE_TLS` | `false` | 为 `true` 时拒绝非 `https://` URL；生产试点必须设为 `true` |
| `INGEST_WEBHOOK_ADDR` | 空 | 内置 `webhook` 插件（HTTP Push）监听地址，如 `:18090`；非空时启用并必须同时配置 `INGEST_WEBHOOK_TOKEN`，缺失则启动 fail-closed |
| `INGEST_WEBHOOK_PATH` | `/api/v1/ingest/webhook` | Webhook 接收路径（必须以 `/` 开头且不超过 256 字符） |
| `INGEST_WEBHOOK_SOURCE_ID` | `webhook-default` | Webhook 默认数据源 ID（1–128 字符） |
| `INGEST_WEBHOOK_TOKEN` | 空 | Webhook 共享令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；请求使用 `Authorization: Bearer <token>` 或 `X-Webhook-Token` |
| `INGEST_WEBHOOK_MAX_BODY_BYTES` | `1048576` | Webhook 单请求正文上限（1024–8388608）；非法值启动 fail-closed |
| `INGEST_DHCP_UDP_ADDR` | 空 | 内置 `dhcp` 插件（DHCPv4 原生 UDP 接入）监听地址，如 `:6767`（Compose 默认启用）；非空时启用 |
| `INGEST_DHCP_SOURCE_ID` | `dhcp-default` | DHCP 插件默认数据源 ID（1–128 字符），见 §4.44 |
| `INGEST_DNS_UDP_ADDR` / `INGEST_DNS_TCP_ADDR` | 空 | 内置 `dns` 插件（DNS 原生 UDP/TCP 接入）监听地址，至少配置一个；Compose 默认启用容器内 UDP/TCP `:5353` |
| `INGEST_DNS_SOURCE_ID` | `dns-default` | DNS 插件默认数据源 ID（1–128 字符），见 §4.45 |
| `INGEST_RADIUS_UDP_ADDR` | 空 | 内置 `radius` 插件（RADIUS 计费请求原生 UDP 接入）监听地址，如 `:1813`；非空时启用并必须同时配置 `INGEST_RADIUS_SECRET`，缺失则启动 fail-closed |
| `INGEST_RADIUS_SECRET` | 空 | RADIUS 共享密钥（16–128 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.46 |
| `INGEST_RADIUS_SOURCE_ID` | `radius-default` | RADIUS 插件默认数据源 ID（1–128 字符） |
| `INGEST_SNMP_UDP_ADDR` | 空 | 内置 `snmp` 插件（SNMP Trap/Inform 原生 UDP 接入）监听地址，如 `:1162`（Compose 默认启用容器内 `:1162`）；非空时启用 |
| `INGEST_SNMP_COMMUNITY` | 空 | SNMP v1/v2c 团体字（≤64 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；配置监听地址时与 `INGEST_SNMP_V3_USER` 至少提供其一 |
| `INGEST_SNMP_V3_USER` | 空 | SNMP v3 允许的用户名（≤128 字符）；未配置 USM 口令时为 noAuthNoPriv，配置口令后按 authNoPriv/authPriv 常量时间校验，见 §4.47 |
| `INGEST_SNMP_V3_AUTH_PROTOCOL` | 空（默认 `SHA`） | SNMP v3 USM 认证协议：`MD5`/`SHA`（`SHA1`）/`SHA256`/`SHA512`；仅配置 `INGEST_SNMP_V3_AUTH_PASS` 时生效，非法协议启动 fail-closed |
| `INGEST_SNMP_V3_AUTH_PASS` | 空 | SNMP v3 USM 认证口令（8–128 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；非空即开启 authNoPriv（配置 `INGEST_SNMP_V3_PRIV_PASS` 后升级为 authPriv） |
| `INGEST_SNMP_V3_PRIV_PROTOCOL` | 空（默认 `AES`） | SNMP v3 USM 加密协议：`AES`（`AES128`，RFC 3826 AES-128-CFB）；仅配置 `INGEST_SNMP_V3_PRIV_PASS` 时生效，非法协议启动 fail-closed |
| `INGEST_SNMP_V3_PRIV_PASS` | 空 | SNMP v3 USM 加密口令（8–128 字符，经 Secret 注入）；配置时必须同时配置 `INGEST_SNMP_V3_AUTH_PASS` 与 `INGEST_SNMP_V3_USER` |
| `INGEST_SNMP_SOURCE_ID` | `snmp-default` | SNMP 插件默认数据源 ID（1–128 字符） |
| `INGEST_FLOW_UDP_ADDR` | 空 | 内置 `flow` 插件（NetFlow v5/v9、IPFIX 与 sFlow v5 原生 UDP 接入）监听地址，如 `:2055`（Compose 默认启用容器内 `:2055`；sFlow 场景可改为 `:6343`）；非空时启用 |
| `INGEST_FLOW_SOURCE_ID` | `flow-default` | 流数据插件默认数据源 ID（1–128 字符），见 §4.48 |
| `INGEST_TACACS_TCP_ADDR` | 空 | 内置 `tacacs` 插件（TACACS+ 计费请求原生 TCP 接入）监听地址，如 `:1049`（Compose 默认启用容器内 `:1049`）；非空时启用并必须同时配置 `INGEST_TACACS_SECRET`，缺失则启动 fail-closed |
| `INGEST_TACACS_SECRET` | 空 | TACACS+ 共享密钥（16–128 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.49 |
| `INGEST_TACACS_SOURCE_ID` | `tacacs-default` | TACACS+ 插件默认数据源 ID（1–128 字符） |
| `INGEST_PROMETHEUS_PULL_URL` | 空 | 内置 `prometheus_pull` 插件抓取的 Prometheus 文本暴露端点（`http(s)://`，如 `http://prometheus:9090/metrics`）；非空时启用并按 `INGEST_PROMETHEUS_PULL_INTERVAL` 周期抓取，见 §4.50 |
| `INGEST_PROMETHEUS_PULL_INTERVAL` | `30s` | Prometheus 抓取周期（须为正时长） |
| `INGEST_PROMETHEUS_PULL_TIMEOUT` | `10s` | Prometheus 抓取请求超时（须为正时长） |
| `INGEST_PROMETHEUS_PULL_SOURCE_ID` | `prometheus-pull` | Prometheus 抓取插件默认数据源 ID（1–128 字符） |
| `INGEST_PROMETHEUS_WRITE_ADDR` | 空 | 内置 `prometheus_write` 插件（Remote Write v1/v2 接收端点）监听地址，如 `:19091`（Compose 默认启用容器内 `:19091`）；非空时启用并必须同时配置 `INGEST_PROMETHEUS_WRITE_TOKEN`，缺失则启动 fail-closed |
| `INGEST_PROMETHEUS_WRITE_PATH` | `/api/v1/prometheus/write` | Remote Write 接收路径（须以 `/` 开头，≤256 字符） |
| `INGEST_PROMETHEUS_WRITE_TOKEN` | 空 | Remote Write 写入令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.50 |
| `INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES` | `4194304` | Remote Write 压缩请求体上限（1024–16777216 字节），超限返回 413 |
| `INGEST_PROMETHEUS_WRITE_SOURCE_ID` | `prometheus-write` | Remote Write 插件默认数据源 ID（1–128 字符） |
| `INGEST_OTEL_ADDR` | 空 | 内置 `otel_http` 插件（OpenTelemetry OTLP/HTTP JSON/Protobuf 接收端点）监听地址，如 `:4318`（Compose 默认启用容器内 `:4318`） |
| `INGEST_OTEL_GRPC_ADDR` | 空 | 可选 OTLP/gRPC 监听地址（如 `:4317`），与 `INGEST_OTEL_ADDR` 至少配置其一；支持 logs/metrics Export，与 HTTP 共用 `INGEST_OTEL_TOKEN`、请求体上限与进程内 TLS/mTLS；缺失令牌则启动 fail-closed |
| `INGEST_OTEL_TOKEN` | 空 | OTLP/HTTP 与 gRPC 写入令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；Compose 本地演示值仅用于开发，见 §4.51 |
| `INGEST_OTEL_MAX_BODY_BYTES` | `4194304` | OTLP HTTP 请求体上限与 gRPC 单消息接收上限（1024–16777216 字节），超限返回 413 / ResourceExhausted |
| `INGEST_OTEL_SOURCE_ID` | `otel-http` | OTLP 插件默认数据源 ID（1–128 字符） |
| `INGEST_INFLUX_ADDR` | 空 | 内置 `influx_write` 插件（InfluxDB 行协议 HTTP 接收端点，兼容 Telegraf/Vector/自定义 SDK）监听地址，如 `:19093`（Compose 默认启用容器内 `:19093`）；非空时启用并必须同时配置 `INGEST_INFLUX_TOKEN`，缺失则启动 fail-closed |
| `INGEST_INFLUX_PATH` | `/api/v1/ingest/influx` | 自定义写入路径（须以 `/` 开头，≤256 字符）；插件同时兼容 `/write`（InfluxDB v1）与 `/api/v2/write`（InfluxDB v2）标准路径，见 §4.52 |
| `INGEST_INFLUX_TOKEN` | 空 | Influx 行协议写入令牌（16–512 字符，经 Secret 注入，禁止写入仓库/镜像/ConfigMap）；支持 `Authorization: Bearer`/`Token` 与 `X-Influx-Token` |
| `INGEST_INFLUX_MAX_BODY_BYTES` | `4194304` | 行协议请求体上限（1024–16777216 字节），超限返回 413 |
| `INGEST_INFLUX_SOURCE_ID` | `influx-write` | Influx 写入插件默认数据源 ID（1–128 字符） |
| `INGEST_FLUENT_TCP_ADDR` | 空 | 内置 `fluent_forward` 插件（Fluentd Forward v1 协议 TCP 接入，兼容 Fluentd/Vector/Logstash）监听地址，如 `:24224`（Compose 默认启用容器内 `:24224`）；非空时启用 |
| `INGEST_FLUENT_SOURCE_ID` | `fluent-forward` | Fluent Forward 插件默认数据源 ID（1–128 字符） |
| `INGEST_FLUENT_MAX_FRAME_BYTES` | `4194304` | 单个 msgpack 帧读取字节上限（1024–16777216），超限断开连接并丢弃，见 §4.53 |
| `INGEST_FLUENT_READ_TIMEOUT` | `60s` | 连接单帧读取超时（须为正时长），空闲超时断开 |
| `INGEST_BEATS_TCP_ADDR` | 空 | 内置 `beats` 插件（Beats/Lumberjack v2 协议 TCP 接入，兼容 Filebeat/Logstash beats 输入）监听地址，如 `:5044`（Compose 默认启用容器内 `:5044`）；非空时启用 |
| `INGEST_BEATS_SOURCE_ID` | `beats` | Beats 插件默认数据源 ID（1–128 字符） |
| `INGEST_BEATS_MAX_FRAME_BYTES` | `4194304` | 单个数据帧载荷上限（1024–16777216），超限断开连接并丢弃，见 §4.54 |
| `INGEST_BEATS_READ_TIMEOUT` | `60s` | 连接单帧读取超时（须为正时长），空闲超时断开 |
| `INGEST_BEATS_ACK_FLUSH_INTERVAL` / `INGEST_BEATS_MAX_UNACKED_FRAMES` | `100ms` / `1024` | Beats 窗口批量 ACK 超时刷新间隔（正时长）与未确认积压上限（1–65536）；达到窗口、积压上限或刷新间隔时回写最后序号 ACK，见 §4.54 |
| `INGEST_*_TLS_CERT_FILE` / `INGEST_*_TLS_KEY_FILE` / `INGEST_*_TLS_CLIENT_CA_FILE` | 空 | `webhook`/`prometheus_write`/`otel_http`/`influx_write`/`fluent_forward`/`beats` 适配器可选进程内 TLS/mTLS 证书文件（`*` 对应各前缀，如 `INGEST_WEBHOOK_*`）；默认关闭，证书与私钥须同时提供，配置客户端 CA 时强制 mTLS 校验，非法配置启动 fail-closed，证书文件变更热更新，见 §4.43/§4.50–§4.54 |
| `INGEST_RATE_PER_SEC` / `INGEST_BURST` | `1000` / `1000` | 单数据源令牌桶限流 |
| `INGEST_MAX_IN_FLIGHT` | `256` | 单数据源并发上限，超限按背压丢弃 |
| `INGEST_DLQ_SIZE` / `INGEST_DLQ_MAX_SAMPLE_BYTES` | `1000` / `4096` | 死信队列容量与原始样本上限 |
| `INGEST_OUTPUT_PATH` | 空 | 标准化事件 NDJSON 输出文件；为空时仅计数 |
| `DETECTION_RULES_PATH` | 空 | 规则 JSON 文件或目录；为空时关闭检测 |
| `DETECTION_TENANT_ID` | `tenant-local` | 检测作用域租户，规则 `scope.tenant` 需匹配或为 `*` |
| `DETECTION_IDENTITY_PEPPER` | 空 | 仅用于 device_id 的身份派生 pepper，至少 32 字节；启用检测时必需，仍经 Secret 注入（独立于字段/审计 HMAC 盐） |
| `DETECTION_HMAC_KEY` | 空 | 仅本地/测试 fake KMS 的租户主密钥材料，至少 32 字节；供 KDF 派生 HMAC 盐，不得复用 identity pepper；生产 Vault 模式不使用该变量（租户主密钥由 KMS 托管） |
| `L3_KMS_PROVIDER` | `fake` | L3 密钥 provider：`fake`（仅本地/测试）或 `vault`（Vault Transit，生产必需）；未配置为 `vault` 且缺少 fake 密钥时启动 fail-closed，禁止静默回落 |
| `L3_KMS_KEY_ID` | 空 | 区域 L3 密钥域名称；`vault` provider 必需（映射为 `<L3_VAULT_KEY_PREFIX><L3_KMS_KEY_ID>`），`fake` 未设时可回退 `L3_FAKE_KMS_KEY_ID` |
| `L3_HMAC_TENANT_KEY_ID` | `tenant-hmac` | 租户主密钥 keyID：由 KMS 按 `KDF(租户主密钥, region_id)` 派生字段/审计 HMAC 盐；`vault` 模式映射为 `<L3_VAULT_KEY_PREFIX><L3_HMAC_TENANT_KEY_ID>`，启动时预取盐做 fail-closed 校验 |
| `L3_HMAC_PREVIOUS_TENANT_KEY_ID` | 空 | HMAC 盐轮换双写窗口的上一代租户主密钥 keyID；仅轮换期间配置，为空时沿用当前 key；窗口关闭后必须移除 |
| `L3_HMAC_PREVIOUS_KEY_VERSION` | 空 | HMAC 盐轮换双写窗口的上一代密钥版本（KMS key version，如 `1`）；与上一代 keyID 至少配置一个即开启双写；新旧盐相同或版本不存在时启动 fail-closed |
| `L3_FAKE_KMS_KEY_ID` / `L3_FAKE_KMS_KEK` | 空 | 仅本地/测试 fake KMS 的区域密钥域与 KEK；生产 profile 禁止使用 |
| `L3_VAULT_ADDR` | 空 | Vault 地址；必须 `https://`，仅回环地址本地开发允许 `http://`；禁止包含凭证、query 或 fragment |
| `L3_VAULT_TOKEN` / `L3_VAULT_TOKEN_FILE` | 空 | Vault 短期令牌；优先 `L3_VAULT_TOKEN`，否则从 `L3_VAULT_TOKEN_FILE` 读取（建议 Secret 文件挂载）；二者至少一个，禁止写入仓库/日志 |
| `L3_VAULT_TRANSIT_MOUNT` / `L3_VAULT_KEY_PREFIX` | `transit` / 空 | Vault Transit 挂载点与 key 名称前缀；名称仅允许字母、数字、`-`、`_`、`.` |
| `L3_VAULT_NAMESPACE` | 空 | 可选 Vault Namespace |
| `L3_VAULT_TLS_CA_FILE` / `L3_VAULT_CLIENT_CERT_FILE` / `L3_VAULT_CLIENT_KEY_FILE` | 空 | 可选 Vault TLS CA 与 mTLS 客户端证书/私钥路径（证书与私钥需成对配置） |
| `L3_VAULT_TIMEOUT` | `5s` | Vault HTTP 请求超时；超时、5xx、鉴权失败均 fail-closed 且不回落 fake KMS |
| `L3_LEGACY_DECRYPTION_KEY` | 空 | 可选旧格式只读密钥，用于历史读取和懒重加密；不得回落到 identity pepper |
| `L3_MASK_PLACEHOLDER` | `***` | 对外视图脱敏占位符（FR-NRM-02、§6.6.1）；1–16 字符，禁止空白/控制字符与 `.`/`:`；非法值启动 fail-closed |
| `L3_MASK_HOSTNAME_PREFIX` / `L3_MASK_HOSTNAME_SUFFIX` | `2` / `2` | 主机名脱敏保留首/尾字符数；仅允许 `0–2`（0 为完全脱敏，不得弱于默认上限） |
| `L3_MASK_IPV4_OCTETS` | `2` | IPv4 脱敏保留前 N 段；仅允许 `0–2` |
| `L3_MASK_IPV6_SEGMENTS` | `1` | IPv6 脱敏保留首 N 段；仅允许 `0–1` |
| `L3_MASK_MAC_OCTETS` | `3` | MAC 脱敏保留 OUI 前 N 段（其余段固定 `**`）；仅允许 `0–3` |
| `L3_MASK_ACCOUNT_CHARS` | `1` | 账号脱敏保留首 N 字符；仅允许 `0–1` |
| `POSTGRES_DSN` / `KAFKA_BROKERS` | 空 | 两者同时配置时启用区域 PostgreSQL + Outbox + Kafka 持久化模式 |
| `DETECTION_OUTBOX_TOPIC` | `detected.results` | 检测结果 Kafka topic；CloudEvents type 为 `tcgp.compliance.result.v1` |
| `DETECTION_OUTBOX_INTERVAL` / `DETECTION_OUTBOX_BATCH_SIZE` | `1s` / `100` | relay 轮询间隔与单批读取上限 |
| `DETECTION_STORE_ATTEMPTS` / `DETECTION_OUTBOX_PUBLISH_ATTEMPTS` | `3` / `3` | 数据库写入与单轮 Kafka 投递重试次数 |
| `DETECTION_OUTBOX_BACKOFF` | `100ms` | 写入与投递的指数退避基数 |
| `DETECTION_RESULT_PATH` | 空 | 未配置 PostgreSQL 时的检测结果 NDJSON；为空时仅进程内幂等 |
| `DETECTION_EVENT_PATH` | 空 | 未配置 Outbox 时的事件 NDJSON；为空时仅计数 |
| `DETECTION_BUDGET` / `DETECTION_P95_BUDGET` | `2s` / `100ms` | 单事件评估预算与 P95 基线 |
| `DETECTION_RISK_WINDOW` | `5m` | 风险累计评估窗口（FR-DET-04，§6.6.3）：窗口内按风险权重（低1/中2/高3/严重5）× 置信度累加，同规则仅取最大贡献，阈值映射 CRITICAL≥10、HIGH≥6、MEDIUM≥3；非正值回落默认 5m |
| `AUTO_BLOCK_ENABLED` / `AUTO_BLOCK_LIST_ID` | `false` / 空 | FR-POL-05 自动拉黑总开关与目标名单 ID；启用时 `AUTO_BLOCK_LIST_ID` 必填且非空，默认关闭，见 §4.64 |
| `AUTO_BLOCK_FIELD` / `AUTO_BLOCK_TTL` | `ip` / `24h` | 自动拉黑写入字段（`ip` 或 `mac`）与条目到期时长（`1m`–`30d`），见 §4.64 |
| `AUTO_BLOCK_COMPLIANCE` / `AUTO_BLOCK_THREAT_RULES` | `true` / 空 | 合规失败触发自动拉黑开关；IDS/威胁检测规则 ID 前缀列表（逗号分隔，仅命中前缀的规则才归类为 `THREAT` 触发，其余为 `COMPLIANCE`） |
| `AUTO_BLOCK_BEHAVIOR_ANOMALY` | `false` | 行为异常触发自动拉黑显式开关；默认 false 以遵守 FR-AI-04“模型异常默认只告警不直接阻断”，见 ADR-0013/§4.64 |
| `ENFORCEMENT_APPROVAL_TTL` | `24h` | 待审批决策截止时长；逾期动作转 `REJECTED/EXPIRED` 并写审计，不可执行 |
| `ENFORCEMENT_EFFECTIVE_WINDOW` | `24h` | 审批通过后的默认生效窗口；到期自动回滚并写审计，续期必须重新审批 |
| `ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS` | `2` | 双人复核所需不同审批人数（仅支持 1 或 2；同一审批人重复提交幂等） |
| `ENFORCEMENT_SINGLE_OPERATOR_MODE` | `false` | 单人项目替代双人复核：阈值降为 1，审批必须提交 `changeTicket` 并在 `action_approval` 与审计记录声明；生产启用需变更单授权 |
| `ENFORCEMENT_WORKER_INTERVAL` | `2s` | 审批通过动作恢复执行与到期清理周期 |
| `ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD` | `5` | 按设备维度连续失败触发熔断的阈值（FR-ENF-03，系统设计 §5.7/§9.3）；非正值回落默认 5 |
| `ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT` | `30s` | 设备熔断打开持续时间；到期进入半开并只放行 1 次探测，探测成功关闭、失败立即重开；非正值回落默认 30s |
| `ALERT_WORKER_INTERVAL` | `2s` | 告警同步/自动升级/到期通知处理周期 |
| `ALERT_ESCALATE_HIGH` / `ALERT_ESCALATE_CRITICAL` | `15m` / `5m` | NEW 告警未确认一级自动升级阈值（升级至区域负责人） |
| `ALERT_ESCALATE_HIGH_SECOND` / `ALERT_ESCALATE_CRITICAL_SECOND` | `30m` / `15m` | 已升级告警二级自动升级阈值（升级至中心值班负责人；需大于一级阈值） |
| `ALERT_ESCALATION_TARGETS` | 空（默认 `region-owner` / `center-duty` 路由别名） | 两级升级对象路由别名，格式 `HIGH=区域负责人别名,中心值班别名;CRITICAL=一级,二级`；非法/重复/缺项启动失败；升级通知的 `alert_notification.target` 与 payload 携带该别名 |
| `ALERT_ESCALATION_CHANNELS` | 空（回落全局 `ALERT_NOTIFY_CHANNELS` / 自动顺序） | 按级别与升级等级选择通知渠道，格式 `HIGH=webhook,email/webhook,sms;CRITICAL=webhook,email,sms/primary`（`LEVEL=一级渠道/二级渠道`，渠道可选 `webhook,email,sms,im,log`，一级/二级用 `/` 分隔；未配置的级别回落默认渠道） |
| `ALERT_NOTIFY_MAX_ATTEMPTS` / `ALERT_NOTIFY_BACKOFF` | `3` / `1s` | 通知失败重试次数与指数退避基数 |
| `ALERT_WEBHOOK_URL` / `ALERT_WEBHOOK_TIMEOUT` | 空 / `3s` | 可选通知 Webhook；外部通道联调留待 M6（原 M2-03），M2 验证本地告警规则与降级；生产关闭或指向可信内网通道 |
| `ALERT_WEBHOOK_SECRET` / `ALERT_WEBHOOK_SECRET_FILE` | 空 | 可选 Webhook HMAC-SHA256 签名密钥（`X-TCGP-Timestamp` + `X-TCGP-Signature`）；仅由 Secret 注入，禁止写入仓库/ConfigMap/日志 |
| `ALERT_NOTIFY_CHANNELS` | 空（自动：已配置的 `webhook,email,sms,im` 顺序 + `log`） | 告警通知渠道顺序（`webhook,email,sms,im,log`）；主渠道重试 3 次后按剩余渠道顺序降级，最后回落 `log`；显式指定未配置渠道启动失败 |
| `ALERT_EMAIL_SMTP_ADDR` / `ALERT_EMAIL_FROM` / `ALERT_EMAIL_TO` / `ALERT_EMAIL_TIMEOUT` | 空 / 空 / 空 / `5s` | 告警邮件渠道（`FR-ALT-02`）：SMTP `host:port`、发件人、逗号分隔收件人；启用时 `from` 与 `to` 必填；支持 STARTTLS（最低 TLS 1.3）与 AUTH PLAIN |
| `ALERT_EMAIL_USERNAME` / `ALERT_EMAIL_PASSWORD` / `ALERT_EMAIL_PASSWORD_FILE` | 空 | 告警邮件 SMTP 认证账号与口令；口令仅由 Secret 注入，禁止写入仓库/ConfigMap/日志 |
| `ALERT_SMS_URL` / `ALERT_SMS_TIMEOUT` / `ALERT_SMS_SECRET` / `ALERT_SMS_SECRET_FILE` | 空 / `3s` / 空 | 告警短信 HTTP 网关（POST 告警摘要 JSON，`X-TCGP-Channel: sms`）；可选 HMAC-SHA256 签名密钥仅由 Secret 注入 |
| `ALERT_IM_URL` / `ALERT_IM_TIMEOUT` / `ALERT_IM_SECRET` / `ALERT_IM_SECRET_FILE` | 空 / `3s` / 空 | 告警即时通讯 Webhook（POST 告警摘要 JSON，`X-TCGP-Channel: im`）；可选 HMAC-SHA256 签名密钥仅由 Secret 注入 |
| `ALERT_MAINTENANCE_WINDOWS` / `ALERT_MAINTENANCE_WINDOWS_FILE` | 空 | 告警维护窗口 JSON 数组（`name`、`startsAt`/`endsAt` RFC3339、可选 `sources`/`levels`/`kinds`/`note`）；两者互斥，解析失败启动失败；运行期还支持通过 `GET/POST/DELETE /api/v1/alert-maintenance-windows` 管理动态窗口（V19 迁移，见 §4.14） |
| `ALERT_CAPACITY_BACKPRESSURE_THRESHOLD` / `ALERT_CAPACITY_DLQ_THRESHOLD` | `1000` / `100` | 接入背压/死信容量告警阈值 |
| `ALERT_CERT_WARNING` | `720h` | 证书到期预警窗口（采集证书及 `ALERT_CERT_FILES` 注入的额外证书文件路径） |
| `ALERT_CERT_FILES` | 空 | 额外监控证书文件路径（逗号分隔，可挂载控制面/内部 mTLS/Ingress 证书；仅读取文件元数据，不输出证书或私钥内容） |
| `ALERT_PLATFORM_OPS_INTERVAL` | `30s` | 平台运维告警（节点离线/磁盘/错误率）评估周期 |
| `ALERT_DISK_PATHS` | 空（Compose `/tmp`） | 磁盘使用率采集路径（逗号分隔，`statfs`） |
| `ALERT_DISK_WARNING_RATIO` / `ALERT_DISK_CRITICAL_RATIO` | `0.80` / `0.90` | 磁盘使用率 HIGH/CRITICAL 阈值（0–1） |
| `ALERT_ERROR_RATE_THRESHOLD` / `ALERT_ERROR_RATE_MIN_SAMPLES` | `0.02` / `20` | 接入/检测/处置窗口错误率告警阈值与最小样本数 |
| `ALERT_NOTIFY_TEMPLATES` / `ALERT_NOTIFY_TEMPLATES_FILE` | 空 | 告警通知模板 JSON（`default/email/webhook/sms/im/log` 的 `subject`/`body` 占位符模板）；两者互斥，未知字段/语法/占位符/主题控制字符/超长启动失败，见 §4.32 |
| `INSPECTION_ENABLED` / `INSPECTION_INTERVAL` / `INSPECTION_REPORT_DIR` | `false` / `1h` / `.artifacts/inspection` | 每日自动巡检报告开关、调度检查周期与报告目录（Compose/staging 使用 `/tmp/inspection`），见 §4.38 |
| `INSPECTION_CERT_FILES` / `INSPECTION_CERT_WARNING` | 空 / `720h` | 额外证书巡检目标（`label=path;...`，未配置时仅有采集证书目标）与到期预警窗口 |
| `INSPECTION_DISK_PATHS` / `INSPECTION_DISK_WARNING_RATIO` / `INSPECTION_DISK_CRITICAL_RATIO` | 空（回退 `ALERT_DISK_PATHS`） / `0.80` / `0.90` | 巡检磁盘路径与使用率告警/失败阈值 |
| `INSPECTION_BACKLOG_WARN` / `INSPECTION_BACKLOG_FAIL` | `100` / `1000` | 待处理积压（outbox/接入与处置死信/待发告警通知）告警/失败阈值 |
| `INSPECTION_BACKUP_DIR` / `INSPECTION_BACKUP_MAX_AGE` | 空 / `36h` | 备份产物目录（为空时备份项 `SKIPPED`）与最近备份最大允许年龄 |
| `INGEST_ERROR_POLICY_REFRESH_INTERVAL` | `30s` | 从区域数据源表刷新 `config.errorPolicy`（SKIP/DEGRADE/BLOCK）与数据源独立限流配置（`ratePerSecond`/`burst`/`maxInFlight`）的周期，见 §4.39 |
| `INGEST_DEDUP_TTL` / `INGEST_DEDUP_MAX_ENTRIES` | `24h` / `100000` | 事件 ID 去重 TTL（最大重放窗口）与内存去重表上限 |
| `INGEST_DEDUP_REDIS_ADDR` / `INGEST_DEDUP_REDIS_DB` / `INGEST_DEDUP_REDIS_PASSWORD[_FILE]` | 空 / `0` / 空（Compose `redis:6379`） | 可选 Redis 事件去重（`SET NX PX`，跨副本共享；Redis 故障回落本机内存去重）；口令仅由 Secret 注入 |
| `INGEST_PROCESS_PLUGINS_FILE` | 空 | 可选独立进程协议插件定义 JSON 文件（`name`/`command`/`args`/`enabled`/`config`），启动时注册并经 `POST ...:start` 启停，见 §4.40 |


## 附录 E 配置文件模板示例

> 以下为最小可复制片段，仅用于说明配置结构与键名；所有 `REPLACE_*`/`<...>` 必须替换为实际值，密钥/证书仅通过 Secret 注入，禁止提交仓库。完整模板见 `deploy/` 对应文件。

### E.1 形态 D 模板索引与最小片段

- `deploy/compose/prod/compose.env.example`：镜像 digest、路径、端口（见 §4.1.1）。
- `deploy/compose/prod/control-plane.env.example`：DB、内部 mTLS、OIDC、break-glass。
- `deploy/compose/prod/data-plane.env.example`：区域/租户、Kafka、Vault、Syslog TLS、功能开关、审批、内部 mTLS。
- `deploy/compose/prod/secrets.example/README.md`：Secret 文件清单、权限与生成示例（数据库口令、OIDC secret、TLS/Syslog/内部 mTLS 证书、Vault token、API Key、break-glass 校验器）。
- `deploy/compose/prod/rules.example/README.md`：生产规则目录要求。

最小 `data-plane.env` 片段：

```dotenv
REGION_ID=22222222-2222-4222-8222-222222222222
DETECTION_TENANT_ID=11111111-1111-4111-8111-111111111111
DEMO_MODE=false
POSTGRES_DSN=postgres://tcgp_app:<db_app_password>@postgres:5432/tcgp_data?sslmode=disable
KAFKA_BROKERS=kafka:9092
L3_KMS_PROVIDER=vault
L3_KMS_KEY_ID=region-local-l3
L3_HMAC_TENANT_KEY_ID=tenant-local-hmac
L3_VAULT_ADDR=https://vault.internal.example:8200
L3_VAULT_TOKEN_FILE=/run/secrets/vault_token
INGEST_SYSLOG_TLS_ADDR=:6514
INGEST_SYSLOG_TLS_CERT_FILE=/run/secrets/syslog_tls_cert
INGEST_SYSLOG_TLS_KEY_FILE=/run/secrets/syslog_tls_key
ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS=2
ENFORCEMENT_SINGLE_OPERATOR_MODE=false
LISTS_ENABLED=true
AUTONOMY_ENABLED=true
DATASOURCE_ENABLED=true
AUDIT_ARCHIVE_ENABLED=true
CONTROL_PLANE_TLS_CA_FILE=/run/secrets/internal_mtls_ca
CONTROL_PLANE_TLS_CLIENT_CERT_FILE=/run/secrets/internal_data_plane_cert
CONTROL_PLANE_TLS_CLIENT_KEY_FILE=/run/secrets/internal_data_plane_key
CONTROL_PLANE_API_KEY_FILE=/run/secrets/control_plane_api_key
AUTONOMY_CONTROL_PLANE_URL=https://control-plane:8443
```

### E.2 形态 E values 叠加与 Secret/ConfigMap

- 叠加顺序：`center-control-plane.yaml` + `k3s-single-node-control-plane.yaml`；`region-data-plane.yaml` + `k3s-single-node-data-plane.yaml`；`center-frontend.yaml` + `k3s-single-node-frontend.yaml`；脚本注入 digest、`DATA_PLANE_URL`、Ingress host/TLS、`DEVICE_CIDR` 6514、`internalMtls.controlPlaneURL=https://tcgp-control-plane:8443`。
- Secret/ConfigMap 键清单见 §3.3 与 §4.2；`tcgp-region-rules` 至少包含一个已审批 `*.json` 规则；`tcgp-db-backup` 仅备份/恢复临时 Pod 挂载。

### E.3 形态 A/B/C values 片段与 Argo CD 占位

- 中心控制面最小覆盖：

```yaml
role: control-plane
deploymentProfile: production
config:
  DATA_PLANE_URL: https://region-data.internal
  TCGP_SECURITY_TRUSTED_HEADERS_ENABLED: "false"
  AUTH_OIDC_ENABLED: "true"
  AUTH_OIDC_ISSUER: https://idp.internal/realms/tcgp
  AUTH_OIDC_CLIENT_ID: tcgp-portal
  AUTH_OIDC_AUDIENCE: tcgp-portal
  AUTH_OIDC_REDIRECT_URI: https://tcgp.internal/api/v1/auth/callback
  AUTH_OIDC_COOKIE_SECURE: "true"
internalMtls:
  enabled: true
  existingSecret: tcgp-control-plane-internal-mtls
existingSecret: tcgp-control-plane-secrets
migrations:
  enabled: true
  image:
    digest: sha256:<flyway-digest>
  existingSecret: tcgp-control-plane-db-migrations
```

- 区域数据面最小覆盖：

```yaml
role: data-plane
deploymentProfile: production
env:
  REGION_ID: "22222222-2222-4222-8222-222222222222"
  DEMO_MODE: "false"
internalMtls:
  enabled: true
  existingSecret: tcgp-data-plane-internal-mtls
  controlPlaneURL: https://control-plane-mtls.internal:8443
config:
  L3_KMS_PROVIDER: vault
  L3_KMS_KEY_ID: region-22222222-l3
  L3_HMAC_TENANT_KEY_ID: tenant-11111111-hmac
  L3_VAULT_ADDR: https://vault.internal:8200
  INGEST_SYSLOG_TCP_ADDR: ""
  INGEST_SYSLOG_UDP_ADDR: ""
  INGEST_SYSLOG_TLS_ADDR: ":6514"
  INGEST_SYSLOG_TLS_CERT_FILE: /etc/tcgp/tls/syslog.crt
  INGEST_SYSLOG_TLS_KEY_FILE: /etc/tcgp/tls/syslog.key
  INGEST_PULL_REQUIRE_TLS: "true"
  ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS: "2"
  ENFORCEMENT_SINGLE_OPERATOR_MODE: "false"
existingSecret: tcgp-data-plane-secrets
migrations:
  enabled: true
  image:
    digest: sha256:<flyway-digest>
  existingSecret: tcgp-region-db-migrations
```

- Argo CD：`application-center.yaml` 直接使用；`application-region-template.yaml` 复制后替换 `__REGION_CODE__`、`__REGION_CLUSTER_API_SERVER__`、`__REGION_ID__`、`__DATA_PLANE_DIGEST__`、`__FLYWAY_DIGEST__`、`__INTERNAL_CONTROL_PLANE_URL__`；`rollout-canary-template.yaml` 仅演练输入，需替换全部占位与不可变 digest。
- 所有 Secret 键清单与轮换要求见 §3.3/§6.5；证书/Syslog TLS 挂载通过 `extraVolumes`/`extraVolumeMounts`，禁止写入 values/ConfigMap。

### E.4 One-stop profile 与渲染产物

- profile 模板（只含非敏感配置/Secret 引用）：`deploy/profiles/D.env.example`、`deploy/profiles/E.env.example`、`deploy/profiles/K8S-CENTER.env.example`、`deploy/profiles/K8S-REGION.env.example`；也可用 `tcgp-deploy.sh --topology <形态> --init-profile <路径>` 按参数元数据生成带解释模板。
- 参数说明：`deploy/params/topology-params.json`；`tcgp-deploy.sh --topology <形态> [--role ...] --explain` 输出“参数/含义/必填/默认/示例/落点/敏感”表。
- 渲染产物目录（`--render-dir`）：D 为 `compose.env`、`control-plane.env`、`data-plane.env`（0600，后者含 Secret 派生值，不进入报告目录）；E 为 `all-control-plane-values.yaml`、`all-data-plane-values.yaml`、`all-frontend-values.yaml`；A/B/C 为 `center-*/region-*values.yaml` 与（GitOps）`application-center.yaml`、`application-region.yaml`。
- 验证报告：`--report-dir` 默认 `.artifacts/deploy/<topology>-<role>-<timestamp>/`，含 `verify-report.json`、`access.txt`、`deploy.log`；`--dry-run` 另含 `dry-run-plan.txt` 与非敏感 `dry-run-rendered/`。



## 附录 F 历史章节编号迁移对照

| 旧章节（V3.7 及以前） | 新位置（V4.0） | 说明 |
|---|---|---|
| §1.1–§1.2 组件/部署形态 | §1.4、§2 | 组件端口与五形态总览 |
| §1.3–§1.4 本地开发/D 只读核对 | §4.4、§4.1 | 本地环境与形态 D |
| §1.5–§1.6 配置安全基线/权限约定 | §1.5、§1.6、§3 | 安全基线与配置模型 |
| §2 健康检查与可观测性 | §6.1–§6.4 | 健康/指标/巡检/失败速查 |
| §3.1 生产域名与证书 | §2.4、§7.1.1 | 通用前置条件与发布约定 |
| §3.2 选定部署形态（A/B/C） | §4.3.4–§4.3.6 | 含预检/检查清单 |
| §3.2.1 本地多区域 | §4.4.2 | 开发态 |
| §3.3 发布前迁移验证 | §7.2.1 | 发布前检查 |
| §3.4 staging 核心旅程 | §7.2.2 | 发布前检查 |
| §3.5–§3.6.1 本地演练/性能/混沌 | §4.4.3–§4.4.6 | 开发态演练命令 |
| §3.7 本地 K3s staging | §4.4.7 | 开发态访问 |
| §3.8 形态 D | §4.2.1/§4.3.2 | 部署指南 |
| §3.9 形态 E | §4.2.2/§4.3.3 | 部署指南 |
| §4 回滚 | §7.4（§4.1–§4.8 → §7.4.2–§7.4.8） | 回滚矩阵与操作 |
| §4.4 急停/只读/摘流 | §7.5 | 应急操作 |
| §5.1/§5.1.1 告警处置/分级 | §8.1.1、§8.1.2 | 告警与静默 |
| §5.2–§5.6 备份恢复/灾备 | §6.6.1–§6.6.5 | 备份、恢复与 RPO/RTO |
| §6 值班/升级 | §8.1.3、§8.1.4 | 值班与事件响应 |
| §7.1–§7.2 证书密钥/账号 | §6.5.1、§6.5.2 | 轮换与账号权限 |
| §7.3.1 KMS/Vault 适配 | §5.5.1 | 功能配置手册 |
| §7.3.2 HMAC 盐轮换 | §5.5.2 | 功能配置手册 |
| §7.3.3 break-glass | §5.1.1 | 认证与会话 |
| §7.4 目标环境边界 | §2.5 | 环境与验收边界 |
| §8.1 巡检总表 | §6.7.1 | 巡检与预防性维护 |
| §8.2 证书/密钥/账号巡检步骤 | §6.5.3 | 轮换与巡检 |
| §8.3 巡检报告与闭环 | §6.7.2 | 巡检与预防性维护 |
| §9.1–§9.6 运维管理流程 | §9.1–§9.6 | 角色/变更/备份/巡检/事件 |
| §9.7 Runbook 索引与模板说明 | §9.8 | 索引与模板 |
| §9.8 培训、演练与度量 | §9.7.2 | 培训与度量 |
| §9.9 前端质量与发布门禁 | §9.7.3 | 前端门禁 |
| §10 告警 Runbook 详细操作 | §8.2 | RB-OPS-01～RB-OPS-12 |
| §11 常见故障处置 | §8.3 | 常见故障 |
| §12 演练场景与验收标准 | §9.7.1 | 演练与验收 |
| 附录 A 告警 Runbook 索引 | 附录 A | 链接更新至 §8.2 |
| 附录 B 运维检查清单与模板 | 附录 B | 保留 |
| 附录 C 命令与脚本速查 | 附录 C | 保留 |
| 附录 D 环境变量参考 | 附录 D | 新增 D.1 控制面/部署配置，旧内容为 D.2 |
| 附录 E 文档评审/培训/演练记录 | 附录 G | 记录保留并追加本次重构 |
| 附录 F 历史章节编号迁移对照 | 附录 F | 本表更新 |
| V4.0 §4.1/4.2/4.3 手工分步部署 | V4.1 §4.1–§4.3 六段式（每节 1 准备、2 参数、3 一键部署、4 自动验证、5 访问、6 升级回滚与故障） | 手工分步命令保留在 §4.x.3 兜底 |
| V4.0 §4.5 人工验证清单 | V4.1 §4.5 自动检查 ID/MANUAL 映射表 | 由 `verify-deployment.sh` 执行并生成报告 |
| V4.0 §3.4 通用必填配置 | V4.1 §3.4 + §3.7 一键部署配置模型（profile/Secret 引用/渲染） | 参数事实源 `deploy/params/topology-params.json` |
| 五形态部署说明（仅基础设施形态） | V4.3 §2.6 平面分布模型 + §4.6 分布式部署专项 | 明确 D/E 同节点最小生产不支持跨节点拆分；A/B/C 中心控制面+区域数据面分离、支持多区域与跨平面验证/迁移替代 |
| V4.3 D/E 仅同节点边界 | V4.4 五形态均支持分布部署（ADR-0019） | D/E 保留 `--role all` 同节点最小兼容并新增 `--role center/region` 跨主机/跨单节点 K3s 拆分；A/B/C 与 D/E 拆分统一 Kafka TLS/SASL 与数据库 TLS；§4.1.8/§4.2.7 操作卡与 §4.6 通用流程 |
| V4.4/V4.5 §4.1–§4.6 分散部署指南（含 §4.1.7/§4.1.8/§4.2.7 操作卡与 §4.6 专项） | V4.6 §4.0 模式总览、§4.1 通用流程、§4.2 集中部署（D/E）、§4.3 分布式部署（D/E/A/B/C）；§4.4/§4.5 保留 | 按“先选模式、再看形态”重组；§4.6 取消并合并至 §4.3.1/§4.3.7，重复操作卡合并到对应形态唯一流程 |


## 附录 G 文档评审、培训与演练记录

| 日期 | 类型 | 参与角色 | 范围与内容 | 结果 | 改进项/备注 |
|---|---|---|---|---|---|
| 2026-12-28 | 文档自审 + AI 复核 | 开发者（归口/下游消费者/测试视角） | 本手册 V3.0 重构：开发记录迁出、结构/目录/快速响应卡、§8.2 告警 Runbook、检查清单、命令/环境变量参考、与用户手册/规范一致性 | 通过（自审 + AI 复核；`python3 scripts/check_docs.py` PASS、`python3 -m unittest scripts/test_check_docs.py` 12 项通过、`make verify-strict` PASS；按 STD-DOC-001 §8 留记录） | 生产环境演练与真实企业 IdP/KMS 现场验收归 M6 |
| 2026-12-28 | 运维本地只读演练 | 开发者 | 本地形态 D 只读健康检查：`docker compose ps`/`docker ps` 查看 `tcgp-prod-*` 容器，`curl -sk https://127.0.0.1/api/v1/health` 与门户首页返回 200；核对巡检报告入口与本地健康命令 | 通过（gateway/frontend/control-plane/postgres/kafka healthy，data-plane 运行；健康/首页 200） | 不执行写入与生产变更；下次结合 M6 目标环境补充现场演练 |
| 2026-12-29 | 文档重构自审 + AI 复核 | 开发者（维护者/用户/下游消费者视角） | Runbook V4.0 单文件深度重组：系统能力、5 形态部署/模板、功能配置手册、运维/发布/告警/应急与附录；README V1.8、用户手册 V3.0 同步 | 通过（`python3 scripts/check_docs.py` PASS、`python3 -m unittest scripts/test_check_docs.py` 通过、`git diff --check` 通过；按 STD-DOC-001 §8 留记录） | 截图补充与目标环境现场验收归 M6 |
| 2026-12-28 | 用户手册与门户走查 | 开发者 | 门户帮助菜单用户手册入口、角色页面走查与脱敏截图采集（本地演示/测试数据） | 通过（前端单测/lint/typecheck 结果见 PR 证据；截图索引见 `assets/screenshots/README.md`） | 与用户手册附录同步记录；生产环境最终用户培训归 M6 |
| 2026-12-30 | 文档自审 + AI 复核 | 开发者（维护者/运维/下游消费者视角） | Runbook V4.1 one-stop 部署即验证：参数/profile 配置模型、D/E/A/B/C 六段式、§4.5 自动检查映射、附录 C/D/E/F 与 README/拓扑文档同步 | 通过（`python3 scripts/check_docs.py`、`python3 -m unittest scripts/test_check_docs.py`、新增 `test_tcgp_deploy.py`/`test_verify_deployment.py` 与既有 release 测试通过；按 STD-DOC-001 §8 留记录） | 自动化验证不等同目标环境最终验收；目标环境现场项归 M6 交付移交 |
| 2026-12-30 | 文档自审 + AI 复核 | 开发者（维护者/运维视角） | Runbook V4.2 新增 §4.1.7 D 形态 one-stop 全流程操作卡；执行 `--init-profile` 生成模板并核对 Secret 目录准备步骤、`--dry-run`/`--verify-only` 本机 D 实例实跑验证 | 通过（`--dry-run` 退出 0；`--verify-only` 汇总 PASS=14/FAIL=0/SKIP=0/MANUAL=7；`python3 scripts/check_docs.py`、`test_check_docs.py`、`test_verify_deployment.py` 文档参数同步通过） | 本机复核不代表目标环境验收；Secret 目录清单与 `secrets.example/README.md` 同步 |
| 2026-12-30 | 文档自审 + AI 复核 | 开发者（架构/维护者/运维视角） | Runbook V4.3 平面分布模型与分布式部署专项：§2.6 五形态平面分布矩阵、§1.3/§3.5 同节点 vs 跨节点网络、§4.1–§4.3 边界、§4.6 中心/区域/多区域部署流程、验证、迁移替代与故障边界；同步 deployment-topologies/README | 通过（`python3 scripts/check_docs.py`、`python3 -m unittest scripts/test_check_docs.py`、`python3 -m unittest scripts/release/test_verify_deployment.py`、`git diff --check`；按 STD-DOC-001 §8 留记录） | 不改变 D/E 单节点 ADR-0010 边界与脚本/Chart 语义；目标环境验收仍按 M6 |
| 2026-12-30 | 文档自审 + AI 复核 | 开发者（架构/维护者/运维/安全视角） | Runbook V4.4 按 ADR-0019 落实五形态分布部署：D/E `--role center/region` 跨主机/跨单节点 K3s、独立 PG/Kafka/Secret/证书、Kafka TLS/SASL（SASL_SSL/SCRAM）与数据库 TLS 预检/验证/备份；§2.6/§3.2–3.7/§4.1/§4.2/§4.3/§4.6 与附录 F/G 同步 | 通过（文档门禁、部署/验证/Compose/K3s/Go Kafka 测试与 `git diff --check`、`make verify-strict` 结果见提交证据；按 STD-DOC-001 §8 留记录） | 不改变业务语义；D/E 拆分仍为单区域/无 HA；目标环境验收与风险接受按 M6 |
| 2026-12-31 | 文档自审 + AI 复核 | 开发者（维护者/运维/下游消费者视角） | Runbook V4.6 五形态集中/分布式部署指南重构：§4.0 模式矩阵、§4.1 通用流程、§4.2 集中部署（D/E）、§4.3 分布式部署（D/E/A/B/C）；删除重复 §4.6 与操作卡，统一格式/命令/术语，同步 TOC/附录 F/关联文档引用 | 通过（`python3 scripts/check_docs.py`、`python3 -m unittest scripts/test_check_docs.py`、内部链接/旧章节映射检查与 `git diff --check`；按 STD-DOC-001 §8 留记录） | 不改变部署能力/参数/安全基线；目标环境验收归 M6 |
