# 系统运维管理手册（Runbook）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-RB-001 |
| 版本 | V3.7 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | docs/user-manual.md；docs/dev-verification-records.md；docs/deployment-topologies.md；docs/disaster-recovery.md；docs/metrics.md；docs/recovery-drill.md；docs/design/system-design.md；规范/项目部署运维最佳实践规范.md |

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

> 本手册是终端合规治理平台（TCGP）的正式运维管理手册与 Runbook 总入口。生产变更必须先评估影响、在 staging 验证、记录变更单并按受控入口发布；最终用户与管理员操作指引见 [docs/user-manual.md](user-manual.md)，开发态功能边界与历史验证证据见 [docs/dev-verification-records.md](dev-verification-records.md)，目标生产环境现场验收边界归 M6（[docs/milestone-6-issues.md](milestone-6-issues.md)）。

## 目录

- [快速响应卡（事故首查）](#快速响应卡事故首查)
- [目的与范围](#目的与范围)
- [规范性引用](#规范性引用)
- [术语与缩略语](#术语与缩略语)
- [1. 环境、部署形态与本地启动](#1-环境部署形态与本地启动)
- [2. 健康检查与可观测性](#2-健康检查与可观测性)
- [3. 发布与变更](#3-发布与变更)
- [4. 回滚与应急操作](#4-回滚与应急操作)
- [5. 告警处置、备份恢复与灾备](#5-告警处置备份恢复与灾备)
- [6. 值班、升级与事件管理](#6-值班升级与事件管理)
- [7. 密钥、KMS/Vault 与 break-glass 受控接入](#7-密钥kmsvault-与-break-glass-受控接入)
- [8. 日常巡检与预防性维护](#8-日常巡检与预防性维护)
- [9. 运维管理流程](#9-运维管理流程)
- [10. 告警 Runbook 详细操作（RB-OPS-01～RB-OPS-12）](#10-告警-runbook-详细操作rb-ops-01rb-ops-12)
- [11. 常见故障处置](#11-常见故障处置)
- [12. 演练场景与验收标准](#12-演练场景与验收标准)
- [附录 A 告警 Runbook 索引（STD-OPS-001 附录 A 模板）](#附录-a-告警-runbook-索引std-ops-001-附录-a-模板)
- [附录 B 运维检查清单与记录模板](#附录-b-运维检查清单与记录模板)
- [附录 C 命令行与脚本速查](#附录-c-命令行与脚本速查)
- [附录 D 环境变量参考（数据面配置摘要）](#附录-d-环境变量参考数据面配置摘要)
- [附录 E 文档评审、培训与演练记录](#附录-e-文档评审培训与演练记录)
- [附录 F 历史章节编号迁移对照](#附录-f-历史章节编号迁移对照)

## 快速响应卡（事故首查）

> 适用于收到 P1/P2 告警或人工发现业务异常时的前 5 分钟。先确认影响范围与最近变更，再止损或回滚，最后定位根因；不要在未留证据、未确认影响的情况下执行不可逆操作。

1. **确认级别与通知**：P1（核心链路不可用、批量误阻断、数据泄露、审计不可用、证书过期等）立即按 §6.1 响应并通知值班主管；P2/P3/P4 按 §6.1 时限处理。重大事件每 30 分钟同步一次进展。
2. **记录现场**：记录告警名称、触发时间、当前发布版本/commit、最近变更单、影响租户/区域与已观察到的现象；需要排查的日志与响应保存脱敏摘要与 traceId，禁止写入密钥、令牌或 L3 明文。
3. **执行健康检查**（按部署形态替换变量与地址，见 §2）：

   ```bash
   export TENANT=11111111-1111-4111-8111-111111111111
   export REGION=22222222-2222-4222-8222-222222222222
   export CONTROL_URL=http://127.0.0.1:18080     # 形态 D/生产改为 HTTPS 网关地址
   export DATA_URL=http://127.0.0.1:18081
   curl -fsS "$CONTROL_URL/api/v1/health"
   curl -fsS "$DATA_URL/api/v1/health"
   curl -fsS "$CONTROL_URL/api/v1/health" | jq .
   docker compose --env-file deploy/compose/prod/compose.env      -f deploy/compose/docker-compose.prod.yml ps   # 形态 D 本机检查；K8s 使用 kubectl -n tcgp get pods
   ```

4. **按告警对应 Runbook 处置**：先在 §10 找到 `RB-OPS-01`～`RB-OPS-12` 的详细步骤；告警与 Runbook 索引见附录 A。若涉及自动处置失控，立即按 §4.4 启用急停/只读/单区域摘流；若涉及越权或 IdP 不可用，按 §7.3.3 走 break-glass 流程。
5. **止损优先**：优先摘流、回滚到上一不可变 digest、关闭自动处置或降低流量；回滚命令见 §4，数据库迁移仅允许向前兼容，禁止破坏性 down。发布冻结或 SLO 燃烧见 §5.1 与 RB-OPS-07。
6. **恢复验证与留痕**：恢复后按对应 Runbook 的“验证”执行健康、SLO、对账、审计链与主链 smoke；创建/更新 `p:0` Issue 并记录证据（告警 ID、traceId、命令输出、发布 run、审批人与时间）；24 小时内初步复盘，5 个工作日内无责复盘（§6.2）。

### 常用首查命令速查

```bash
# 形态 D（Compose 单机受限部署）
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml ps
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml logs --tail=200 control-plane
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml logs --tail=200 data-plane
curl -fsS http://127.0.0.1/healthz
curl --cacert /etc/tcgp/secrets/tls_cert -fsS https://<domain>/api/v1/health

# K8s / 形态 E
kubectl -n tcgp get pods,svc
kubectl -n tcgp logs deploy/tcgp-control-plane --tail=200
kubectl -n tcgp logs deploy/tcgp-data-plane --tail=200
kubectl -n tcgp rollout status deploy/tcgp-control-plane --timeout=120s

# 关键只读校验（需租户/区域上下文；生产走 OIDC/网关，不在命令行写明文密钥）
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' \
  "$CONTROL_URL/api/v1/audit:verify" | jq .
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' \
  "$CONTROL_URL/api/v1/rules:diff" | jq .
```

> 本地开发/测试的 `X-Roles` 仅在其可信头模式开启时有效；生产门户与 BFF 使用 OIDC 会话、CSRF 与 `Idempotency-Key`，禁止把测试头用于生产。

## 目的与范围

- **目的**：为运维、值班、发布负责人、安全合规与开发交付人员提供统一、可执行、可审计的运维操作手册：覆盖环境与部署、健康检查、日常巡检、发布与回滚、备份恢复与灾备、监控告警与值班、逐告警 Runbook、常见故障、应急操作及培训演练。
- **读者**：运维/值班/SRE、发布负责人、安全与审计人员、开发交付负责人；最终用户与业务支持人员使用 [docs/user-manual.md](user-manual.md)。
- **范围**：覆盖系统设计 V1.4 定义的本地开发环境与 A/B/C/D/E 部署形态；开发/测试/本地验证与目标生产环境约定明确区分，目标环境现场验收按 M6 与 [docs/milestone-6-issues.md](milestone-6-issues.md) 执行。
- **不适用范围**：不包含业务功能使用指南、规则 DSL 编写教学、代码开发流程（见 [docs/playbook.md](playbook.md)）与设计决策记录（见 `docs/adr/`）；不替代目标生产环境的风险接受与外部现场验收。

## 规范性引用

- [系统设计方案](design/system-design.md)（SDS-TCGP-V1.4）§11、§12、§13
- [项目部署运维最佳实践规范](../规范/项目部署运维最佳实践规范.md)（STD-OPS-001）
- [项目文档编写管理最佳实践规范](../规范/项目文档编写管理最佳实践规范.md)（STD-DOC-001）
- [playbook.md](playbook.md)（TCGP-PLAY-001）§7 文档规则、§14 发布、§15 自检
- [disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)、[deployment-topologies.md](deployment-topologies.md)、[metrics.md](metrics.md)、[staging-k3s.md](staging-k3s.md)
- [dev-verification-records.md](dev-verification-records.md)（开发态功能与验证记录）
- [ADR-0007](adr/0007-middleware-selection.md)、[ADR-0009](adr/0009-compose-single-host.md)、[ADR-0010](adr/0010-minimal-production-modes.md)、[ADR-0016](adr/0016-design-realization-deviations.md)

## 术语与缩略语

| 术语 | 定义 |
|---|---|
| 中心 / 控制面 | 负责全局治理、门户 BFF、鉴权、审计与配置下发的中央服务（Control Plane） |
| 区域 / 数据面 | 部署在区域侧、负责采集、检测、处置与本地自治的数据服务（Data Plane） |
| 形态 D / E | 形态 D 为 Compose 单机受限生产部署（ADR-0009）；形态 E 为 K3s 单节点最小生产部署（ADR-0010） |
| 形态 A / B / C | K8s 部署形态：A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s（ADR-0008） |
| L3 脱敏 | 终端敏感字段默认脱敏展示，原始值需受控授权并写审计 |
| 区域自治 / 对账 | 中心不可达时区域按最后已知状态继续运行，恢复后对版本/策略/名单进行差异对账与冲突确认 |
| 急停 / 只读 / 单区域摘流 | 应急控制：急停停止自动处置；只读冻结写接口；摘流丢弃指定区域新采集事件（§4.4） |
| Break-glass | 应急账号激活流程，限时、限权、留痕，事后 24 小时内复核（§7.3.3） |
| RPO / RTO | 恢复点目标 / 恢复时间目标；目标口径见 §5.6 与 `docs/deployment-topologies.md` |
| SLO / 错误预算 | 服务级别目标与可消耗错误预算；预算耗尽可触发发布冻结（§5.1、RB-OPS-07） |
| Go/No-Go | 上线前检查结论；所有 P0 项通过方可 Go（附录 B.1） |
| RB-OPS-xx | 本手册告警 Runbook 编号，索引见附录 A，详细步骤见 §10 |

> **边界声明**：本地 Compose/本地单节点 K3s、协议模拟器与测试替身验证不等同于托管云/目标生产环境验收（[staging-k3s.md](staging-k3s.md)、[m5-acceptance.md](m5-acceptance.md)）。企业 IdP、外部 KMS/Vault、WORM、APM/通知通道、72 小时断网、主备切换与目标环境容量验收归 M6；本文凡标注“归 M6”的能力在完成现场验收前不得对外宣称生产 SLA 就绪。

## 1. 环境、部署形态与本地启动

### 1.1 组件与端口

| 组件 | 作用 | 本地开发默认入口 | 健康检查 |
|---|---|---|---|
| 控制面 Control Plane | 治理 API、门户 BFF、OIDC/会话、审计、规则/策略/配置下发 | `127.0.0.1:18080`（容器 8080） | `GET /api/v1/health`、`GET /actuator/health` |
| 数据面 Data Plane | 采集、标准化、检测、处置执行、自治对账、区域审计 | `127.0.0.1:18081`（容器 8081） | `GET /api/v1/health`、`GET /api/v1/metrics` |
| 门户 Frontend | Nginx 静态托管与 `/api` 反向代理 | `http://localhost:15173`（容器 8080） | `GET /healthz`、`GET /api/v1/health`（经代理） |
| 形态 D 网关 Gateway | TLS 终止、HTTPS 入口与 `/api` 转发 | `80/443`（容器 8080/8443） | `GET http://127.0.0.1/healthz`、`GET https://<domain>/api/v1/health` |
| PostgreSQL 16 | 控制面/区域持久库（V* 迁移、RLS、审计链） | Compose 内部 `postgres:5432`（不映射宿主机） | 容器健康检查 / `pg_isready`（受控环境） |
| Kafka 3.7 | 检测结果 Outbox 投递与事件回放 | Compose 内部 `kafka:9092`（不映射宿主机） | 容器健康检查、消费位点/积压指标 |
| 算法服务（可选） | 行为基线推理（仅告警，不直接阻断） | 本地 Compose `127.0.0.1:18082`（容器 8082） | `GET /api/v1/health` |
| 可观测栈（可选） | Prometheus / Alertmanager / Grafana | `19090` / `19093` / `13000`（仅本地 profile） | 见 §2 |

> 生产端口以部署形态与 values 为准：形态 D 仅暴露网关 `80/443` 与设备 Syslog TLS `6514`；数据库/Kafka/应用内部端口不映射宿主机。形态 E 仅暴露 Ingress 与设备接入端口。

### 1.2 部署形态与环境

| 环境/形态 | 用途 | 入口与说明 |
|---|---|---|
| 本地开发 Compose | 开发、单测、主链 E2E、联调 | `deploy/compose/docker-compose.dev.yml`；内置 Keycloak 测试 IdP（仅开发/演示）；默认 `VITE_AUTH_MODE=oidc` |
| 形态 D：Compose 单机受限生产 | 单台 Linux 主机、小规模试点 | `deploy/compose/docker-compose.prod.yml` 与 `deploy/compose/prod/`；无 HA/PDB/NetworkPolicy/Argo CD；需按 ADR-0009/0010 风险接受（§3.8） |
| 形态 E：K3s 单节点最小生产 | 单节点 K3s、小规模试点 | 最小 values 与 `install-k3s-single.sh`/`preflight-k3s-single.sh`；无 HA；需风险接受（§3.9） |
| 形态 A/B/C：K8s/K3s 集群 | 高可用 / 中大规模 | Helm Chart + Argo CD（`deploy/argocd/`）；形态选择见 [deployment-topologies.md](deployment-topologies.md) 与 ADR-0008（§3.2） |
| staging | 研发/发布前验证 | 与生产同构 1/4（脱敏样本）；禁止直连生产库；本地单节点 K3s staging 证据见 [staging-k3s.md](staging-k3s.md)（§3.7） |
| prod | 真实业务 | 手动触发发布 + `prod` Environment 审批；真实数据；变更走变更单与窗口（§3、§9.2） |

目标生产环境（A/B/C/D/E 任一形态）必须完成 M6 目标环境验收与逐环境风险接受；本地结果不得作为生产验收结论。

### 1.3 本地开发环境启动

```bash
docker compose -f deploy/compose/docker-compose.dev.yml up -d --build
make contract-check
make verify
make smoke
```

- 访问入口：Web `http://localhost:15173`、控制面 `http://127.0.0.1:18080`、数据面 `http://127.0.0.1:18081`、Keycloak 管理控制台 `http://localhost:18083/admin`（仅本地开发）。
- 本地开发登录使用内置 Keycloak 测试 IdP（realm `tcgp`、client `tcgp-portal`），门户默认走 OIDC Authorization Code + PKCE；预置账号仅用于本地/演示，禁止用于生产：

| 账号 | 口令 | 角色 |
|---|---|---|
| `operator` | `operator123456` | OPERATOR（区域运营） |
| `admin` | `admin123456` | ADMIN（中心管理员） |
| `auditor` | `auditor123456` | AUDITOR（审计员） |
| `viewer` | `viewer123456` | VIEWER（只读观察员） |

- 非 `localhost` 访问：在 `deploy/compose/.env` 或命令行注入 `DEV_PUBLIC_HOST=<宿主机 IP/域名>`（Compose 项目目录下，已被 `.gitignore` 忽略），使 `KC_HOSTNAME`、`AUTH_OIDC_ISSUER` 与回调地址同源切换。
- 前端生产构建（发布镜像/`pnpm build`）不启用测试身份选择器；真实登录/退出 E2E：`bash tests/e2e/oidc-login.sh`。
- 可观测栈（可选）：`docker compose -f deploy/compose/docker-compose.dev.yml --profile observability up -d`；Prometheus `http://localhost:19090`、Alertmanager `http://localhost:19093`、Grafana `http://localhost:13000`。
- 清理本地环境：`docker compose -f deploy/compose/docker-compose.dev.yml down -v --remove-orphans`；E2E 残留栈 `tcgp-mainline-e2e` 按 §3.7 清理。
- 依赖/工具链检查：提交前执行 `make verify-strict`（缺工具链即失败）；本地缺工具链时 `make verify` 会跳过对应模块。

### 1.4 本地形态 D（tcgp-prod）只读核对

用于本地已有形态 D 部署的只读检查（不执行写入与生产变更）；完整部署见 §3.8：

```bash
COMPOSE_ENV=deploy/compose/prod/compose.env
COMPOSE_FILE=deploy/compose/docker-compose.prod.yml
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE" ps
curl -fsS http://127.0.0.1/healthz
curl -sk https://127.0.0.1/api/v1/health | jq .   # 本地自签证书可用 -k；生产使用 --cacert 或系统信任链
docker compose --env-file "$COMPOSE_ENV" -f "$COMPOSE_FILE"   exec -T frontend wget -qO- http://data-plane:8081/api/v1/health
```

> 本地测试自签证书只允许在本地/隔离环境使用 `curl -k`；生产禁止关闭证书校验。

### 1.5 配置与安全基线

- 生产配置模板：`deploy/compose/prod/compose.env.example`、`control-plane.env.example`、`data-plane.env.example`；Secret 示例与权限要求见 `deploy/compose/prod/secrets.example/README.md`。目录权限建议 `0700`，Compose 文件 Secret 需让非 root 容器可读（`0644`），禁止提交仓库。
- 生产 profile 强制：关闭 demo/测试身份（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`、`DEMO_MODE=false`）；真实企业 OIDC（`AUTH_OIDC_ENABLED=true` 与 `AUTH_OIDC_*`）或保持 fail-closed；数据面 `L3_KMS_PROVIDER=vault` 并使用 Vault Transit（禁止 fake KMS 与 `DETECTION_HMAC_KEY` 落入生产）。
- 配置差异：`DATA_PLANE_URL` 指向区域 HTTPS 网关；受控环境按实际域名、证书、Ingress/网关与 Secret 配置；不得使用 `latest` 镜像标签，必须固定 digest。
- 本手册命令示例的常用变量：

```bash
export TENANT=11111111-1111-4111-8111-111111111111
export REGION=22222222-2222-4222-8222-222222222222
export CONTROL_URL=http://127.0.0.1:18080
export DATA_URL=http://127.0.0.1:18081
export WEB_URL=http://localhost:15173
export COMPOSE_ENV=deploy/compose/prod/compose.env
export COMPOSE_FILE=deploy/compose/docker-compose.prod.yml
```

- 环境变量完整参考见附录 D、`.env.example` 与各部署模板；密钥/令牌只通过 Secret 挂载或受控环境注入，禁止出现在命令历史、工单或截图中。

### 1.6 权限与调用约定

- 门户角色：ADMIN（中心管理员）、OPERATOR（区域运营）、AUDITOR（审计员）、VIEWER（只读观察员）；权限由服务端校验并写审计，前端按钮禁用仅为体验优化。
- 生产调用走 OIDC 会话（HttpOnly Cookie）、双提交 CSRF 与 `Idempotency-Key`；控制面仅信任 OIDC 会话派生身份，不信任伪造的 `X-Tenant-Id`/`X-Roles`/`X-User-Id`。
- 本地/测试环境在显式开启 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=true` 时可用 `X-Tenant-Id`/`X-Region-Id`/`X-Roles` 调试；生产与 staging 联调不得开启。数据范围越域返回 403 并写 DENY 审计。

## 2. 健康检查与可观测性

### 2.1 健康检查端点与期望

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

### 2.2 按部署形态执行健康检查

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

### 2.3 指标、日志与追踪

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

### 2.4 巡检报告与验证

- 自动巡检报告：`INSPECTION_ENABLED=true` 时按 UTC 日期幂等生成（默认每小时调度/启动生成，同日不重复写审计），输出到 `INSPECTION_REPORT_DIR/inspection-<YYYY-MM-DD>.json` 与 `latest.json`，并写区域审计 `inspection.report.generated`。
- 巡检项与阈值：`certificate`（过期/剩余 ≤7 天 FAIL、预警窗口 WARN）、`disk`（按 `INSPECTION_DISK_PATHS`/阈值分级）、`backlog`（outbox、死信、待发告警）、`reconcile`（未对账 WARN、OFFLINE 或连续失败 ≥3 FAIL、差异 WARN）、`backup`（最近产物年龄，未配置 `SKIPPED`、不可访问/超龄 FAIL）。单项无数据源时标记 `SKIPPED`，整体取最严重等级。
- 只读接口（数据面内部端口，按部署形态访问）：
  - `GET /api/v1/inspections/latest`、`GET /api/v1/inspections/{YYYY-MM-DD}`；
  - `POST /api/v1/inspections:run`（`ADMIN`/`OPERATOR` 立即重新生成当日报告）。
- 验证告警链路：`bash scripts/release/observability-drill.sh` 覆盖 Prometheus/Alertmanager 抓取、告警规则、签名 Webhook 失败重试降级、维护窗口延迟通知、死信容量告警与静默；证据归档 `.artifacts/m2-03-obs/`。外部商业 APM/告警通道仍属 M6 现场接入。

### 2.5 健康检查失败速查

| 现象 | 首查 | 下一步 |
|---|---|---|
| 控制面 `/api/v1/health` 非 200 / 超时 | 容器/Pod 状态、最近发布、数据库连接与日志 | 按 RB-OPS-01 停止变更并回滚/修复；必要时摘流或只读 |
| 数据面 `/api/v1/health` 非 200 | 容器/Pod 状态、配置加载（Vault/Kafka/Postgres）、日志 | 按 RB-OPS-02 处置；异常自动处置时先急停（§4.4） |
| 门户首页正常但 `/api` 401/503/504 | 控制面健康、网关/Ingress、OIDC 配置与时钟 | 按 §11.5 排查认证与代理；IdP 故障走 §7.3.3 |
| `/api/v1/metrics` 401/403 | 是否缺少租户/区域上下文或角色权限 | 补 `X-Tenant-Id`/`X-Region-Id`/`X-Roles`（仅可信头模式）或使用已认证会话 |
| 检查超时但无 5xx | 抓包/代理超时、线程池/连接池、数据库慢查询 | 检查请求耗时与资源；按对应告警 Runbook 止损 |

## 3. 发布与变更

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
   `deploy-staging.sh` 只使用这四个 digest（不读取 `TAG`），部署前需已存在目标命名空间所需的 Secret、数据库/Kafka 与 staging 规则等前置资源。脚本会部署控制面/数据面/前端、等待 rollout，并通过临时 port-forward 执行四类 smoke（`scripts/release/smoke-staging.sh`）后清理转发。完整生产基线（迁移 Job、Ingress、NetworkPolicy、PDB/HPA）通过 `deploy/helm/tcgp/values/` 与 Argo CD 落地，见 §3.2；本地单节点 K3s staging 的前置资源与人工访问方式见 §3.7。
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


### 3.1 生产域名与证书目标约定（外部环境未就绪）

| 项 | 值 |
|---|---|
| 中心控制面 | `tcgp.example.com` |
| 区域控制面 | `<region>.tcgp.example.com` |
| 区域数据面 | `<region>-data.tcgp.example.com` |
| staging | `staging.tcgp.example.com`、`<region>-staging.tcgp.example.com` |

- `example.com` 为占位域名，备案与采购完成后替换为真实域名；替换时同步 Ingress、证书以及冒烟/回滚脚本中的 `CONTROL_URL`、`DATA_URL`。#85 关闭仅表示该约定与值班流程已收口，不表示真实域名或证书已签发。
- 本地单节点 K3s staging 的 Ingress 对象（`staging.tcgp.example.com`）仅为 Chart 渲染基线：集群禁用了 traefik 且未安装 ingress-nginx/cert-manager，没有可用 IngressClass、地址与证书，**不能通过域名访问**；当前人工访问统一使用 §3.7 的 `kubectl port-forward`。
- 目标 TLS 在入口 Ingress 或云负载均衡终止，仅开放 HTTPS；HTTP 请求返回 301 跳转 HTTPS。
- 目标采用 ACME（Let's Encrypt）与 cert-manager `ClusterIssuer` 自动签发；单域名走 HTTP-01，泛域名走 DNS-01。该链路尚未在真实集群部署验证。
- 私钥与 ACME 账户密钥目标存放于集群 Secret（生产外部 Vault/KMS 见 [ADR-0004](adr/0004-kms-vault.md)），禁止写入 Git、镜像、日志或环境变量明文；数据面 Vault Transit 适配器已实现（M2-02），企业 Vault 现场配置与联调归 M6，不能仅凭 Secret 引用宣称落地。
- 目标证书有效期 90 天、到期前 30 天自动续期；续期失败的目标路径为 cert-manager 告警并转发至 IM 群，到期前 30 天仍未续期则升级一级值班。外部 IM 通道与演练由 M6 验收（原 M2-03 目标环境部分）。

### 3.2 选定部署形态（A/B/C 或 D/E）的生产部署目标与检查清单（Helm + Argo CD / Compose / K3s 单节点；本地 staging 已验证子集，目标环境验收归 M6）

Chart 通过 `role` 复用同一套模板：`control-plane`（中心控制面）、`data-plane`（区域数据面）、`frontend`（门户静态托管 + `/api` 反向代理）。A/B/C 三种部署形态共用同一套镜像和清单，环境差异只落在基础设施、values/Secret 与 GitOps 目标上（形态说明见 [deployment-topologies.md](deployment-topologies.md)）。现有 Chart 已在代码基线 `1787fb2` 的本地单节点 K3s `tcgp-staging` 上以不可变 digest 完成三角色部署、迁移、四类真实 smoke 与生产 profile 前端 HPA/PDB/拓扑对象验证（[staging-k3s.md](staging-k3s.md)）；Argo CD 控制器同步、任一形态的目标生产集群、Ingress 控制器与 cert-manager TLS 未在本地验证，不得据此宣称生产已部署。

1. 本地校验 Chart（CI 与 `publish-chart` 执行相同检查）；生产/预发 profile 强制要求显式不可变 digest，控制面生产 profile 还必须显式配置跨集群 `DATA_PLANE_URL`：
   ```bash
   helm lint deploy/helm/tcgp

   CONTROL_DIGEST=sha256:<64位小写十六进制>
   DATA_DIGEST=sha256:<64位小写十六进制>
   FRONTEND_DIGEST=sha256:<64位小写十六进制>
   FLYWAY_DIGEST=sha256:<64位小写十六进制>

   helm template tcgp-control-plane deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/center-control-plane.yaml \
     --set "image.digest=${CONTROL_DIGEST}" \
     --set "migrations.image.digest=${FLYWAY_DIGEST}" \
     --set "config.DATA_PLANE_URL=https://region-gateway.example.com" > /dev/null

   helm template tcgp-data-plane deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/region-data-plane.yaml \
     --set "image.digest=${DATA_DIGEST}" \
     --set "migrations.image.digest=${FLYWAY_DIGEST}" \
     --set "internalMtls.controlPlaneURL=https://control-plane-mtls.example.com:8443" > /dev/null

   helm template tcgp-frontend deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/center-frontend.yaml \
     --set "image.digest=${FRONTEND_DIGEST}" > /dev/null

   helm template tcgp-frontend deploy/helm/tcgp \
     --values deploy/helm/tcgp/values/center-frontend.yaml \
     --values deploy/helm/tcgp/values/staging-frontend.yaml \
     --set "image.digest=${FRONTEND_DIGEST}" > /dev/null
   ```
   单仓库机读正反例回归可执行 `python3 scripts/release/test_helm.py`（覆盖缺失 digest、生产 URL、ServiceMonitor 与 staging egress）。
2. 生产部署预检（原 M2-01 #213，只读；静态/本地验证属 M2，目标集群预检归 M6）：
   ```bash
   CONTROL_DIGEST=sha256:<64位小写十六进制> \
   DATA_DIGEST=sha256:<64位小写十六进制> \
   FRONTEND_DIGEST=sha256:<64位小写十六进制> \
   FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   INTERNAL_CONTROL_PLANE_URL=https://control-plane-mtls.example.com:8443 \
   CHECK_CLUSTER=0 bash scripts/release/preflight-production.sh

   # 目标集群就绪后追加只读前置检查（不创建/修改资源，不输出 Secret 值）：
   KUBE_CONTEXT=<目标上下文> NAMESPACE=tcgp CHECK_CLUSTER=1 \
   CONTROL_DIGEST=sha256:<64位小写十六进制> DATA_DIGEST=sha256:<64位小写十六进制> \
   FRONTEND_DIGEST=sha256:<64位小写十六进制> FLYWAY_DIGEST=sha256:<64位小写十六进制> \
   bash scripts/release/preflight-production.sh
   ```
   `CHECK_CLUSTER=0` 只做静态渲染并显式输出 `SKIP`（同时校验控制面/数据面内部 mTLS 端口、Secret 挂载与内部控制面 URL）；`CHECK_CLUSTER=1` 检查 kube context、namespace、控制面/数据面与迁移 Secret 键名、内部 mTLS Secret 键名、可选 OIDC Secret 键、IngressClass（默认 `nginx`）、cert-manager ClusterIssuer（默认 `letsencrypt-prod`）、Argo CD CRD 与可选 ServiceMonitor CRD（`REQUIRE_SERVICEMONITOR=1`）。脚本不检查数据库/Kafka 连通性、迁移幂等、Ingress TLS 实际签发或发布演练，不代表目标环境验收。
3. 生产部署检查清单（逐项在变更单/验收记录附证据）：
   - [ ] digest：四个 `image.digest`/`migrations.image.digest` 来自 `release-digests.txt`，无 `latest`；`verify-release.sh` 产物验证通过（真实 Release 由 M2-06 `prod` 审批后执行）。
   - [ ] 配置差异：`center-control-plane.yaml`/`region-data-plane.yaml` 的 `DATA_PLANE_URL` 为区域 HTTPS 网关；关闭 demo、`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`；真实 OIDC 启用时配置 `AUTH_OIDC_*` 非敏感项并保持 `AUTH_OIDC_CLIENT_SECRET` 仅在 Secret；未启用时保持 fail-closed 401。
   - [ ] Secret 键（仅引用，禁止入库）：
     - 控制面 `tcgp-control-plane-secrets`：`CONTROL_PLANE_DB_URL`、`CONTROL_PLANE_DB_USERNAME`、`CONTROL_PLANE_DB_PASSWORD`；启用 OIDC 时另含 `AUTH_OIDC_CLIENT_SECRET`
     - 控制面迁移 `tcgp-control-plane-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`
     - 数据面 `tcgp-data-plane-secrets`：`POSTGRES_DSN`、`KAFKA_BROKERS`、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`（或挂载 `L3_VAULT_TOKEN_FILE`）；环境 values/config 需设置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID` 与 `L3_VAULT_ADDR` 等 Vault Transit 配置（M2-02 适配器与 HMAC 盐 KDF 已实现，企业现场 Vault 配置与联调归 M6；生产 profile 禁止 `L3_FAKE_KMS_*` 与 `DETECTION_HMAC_KEY`）
     - 区域迁移 `tcgp-region-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`
     - 控制面内部 mTLS `tcgp-control-plane-internal-mtls`：`internal_mtls_ca`、`internal_control_plane_cert`、`internal_control_plane_key`（仅中心集群；由内部 CA 签发，服务端证书 SAN 含控制面内部主机名）
     - 数据面内部 mTLS/API Key `tcgp-data-plane-internal-mtls`：`internal_mtls_ca`、`internal_data_plane_cert`、`internal_data_plane_key`、`control_plane_api_key`（仅区域集群；`control_plane_api_key` 为 `tcgp_ak_` 前缀、绑定租户/区域与角色 scope、默认 180 天轮换）
     - A/B/C 跨集群：区域部署参数 `internalMtls.controlPlaneURL`（Argo CD 占位 `__INTERNAL_CONTROL_PLANE_URL__` / `rollout-region.sh` 环境变量 `INTERNAL_CONTROL_PLANE_URL`）必须指向可达的中心内部 mTLS 入口（`https://<host>:8443`，TLS 透传/私网 LB/集群互联，禁止经终止 TLS 的普通 Ingress）；中心集群 `networkPolicy.additionalFrom` 放行区域来源网段 8443/TCP
   - [ ] 集群前置：目标 namespace、IngressClass、cert-manager ClusterIssuer/DNS、Argo CD `Application` CRD 与 `tcgp` Project 就绪；如需指标采集，安装 Prometheus Operator 后开启 `serviceMonitor.enabled=true` 并配置 `serviceMonitor.additionalLabels`（`frontend` 不得启用；control-plane 路径 `/actuator/prometheus`、data-plane 路径 `/metrics`）。ServiceMonitor 模板与静态渲染由 `test_helm.py` 验证；目标集群采集由 M6 验收（原 M2-03 #183）。
   - [ ] 网络与安全：NetworkPolicy egress/CIDR、设备网段、Kafka/数据库端口、Syslog TLS mTLS 端口与 Secret 文件挂载、镜像拉取 Secret；无明文密钥或测试桩进入生产 profile。
   - [ ] 迁移与发布：Flyway Job 作为 Helm/Argo CD PreSync hook 执行；首次部署与重复部署/迁移幂等证据归档；回滚目标版本、回滚步骤与通知对象确认。
   - [ ] 备份与演练：目标环境备份/恢复、故障切换与重建演练按 M6 执行并归档原始输出；M2-05 负责备份/恢复脚本与本地演练；发布后按 §3.4 执行四类 smoke，留存当前 SHA、集群版本、values、digest 与输出。
4. 通过 Argo CD 应用 `deploy/argocd/application-center.yaml` 与各区域复制替换后的 `application-region-template.yaml` 部署；自动同步关闭 prune、保留 selfHeal 检测漂移，删除资源需人工确认。目录约定见 [deploy/argocd/README.md](../deploy/argocd/README.md)。

### 3.2.1 本地多区域开发拓扑（M3-01 开发态）

- 用途：在单集群内以独立命名空间模拟“中心控制面 + 3 区域数据面”（仅本地/专用测试），不依赖真实多区域网络。
- 渲染与验证：`scripts/release/m3-local-multi-region.sh` 生成中心与区域清单到 `.artifacts/m3-local-multi-region/`；`python3 -m unittest scripts/release/test_m3_multi_region.py` 校验路由/隔离/重复渲染；`APPLY=1 KUBE_CONTEXT=<context>` 可应用到本地 K3s/Kind。
- 边界：本地多区域拓扑不替代目标多区域网络、审计跨域完整性与容量验收（归 M6）。

### 3.3 发布前迁移验证（本地/CI）

```bash
POSTGRES_IMAGE=postgres:16-alpine FLYWAY_IMAGE=flyway/flyway:10.20.1 \
  bash scripts/release/test-migrations.sh
```

- 脚本在一次性 PostgreSQL 中断言控制面/数据面连续版本、空库与重复迁移幂等、角色与表边界；当前迁移数基线以脚本输出为准（控制面 27 / 数据面 38），不得跳过或删除迁移脚本。V27 `api_idempotency_claim`（RLS 租户/区域隔离）提供同键跨副本首次执行短租约互斥，等待副本 5s 内轮询重放持久化结果，超时返回 504、同键不同摘要返回 409。
- 迁移只允许向前兼容；破坏性 down 禁止用于发布回滚。生产迁移由 Helm/Compose 迁移 Job（Flyway）按发布顺序执行并保留输出；具体 schema 细节与开发态变更见 [dev-verification-records.md](dev-verification-records.md)。

### 3.4 staging 核心旅程验证（真实集群入口）

前置条件：staging 已部署且控制面、数据面、Web 地址可达；本机具有 `kubectl`、`python3`、`curl` 与 `pnpm`（Web 浏览器回归）。必填 `CONTROL_BASE`、`DATA_BASE`、`WEB_BASE_URL`；`NAMESPACE` 默认 `tcgp-staging`，`KUBE_CONTEXT` 默认空。健康地址默认取 `${CONTROL_BASE}/api/v1/health`、`${DATA_BASE}/api/v1/health`，Web 地址默认取 `WEB_BASE_URL`，可分别用 `CONTROL_URL`、`DATA_URL`、`WEB_URL` 覆盖。

本地单节点 K3s staging 未安装 Ingress 控制器，需先按 §3.7 建立 18080/18081/18082 端口转发（`deploy-staging.sh` 执行期间会自动创建并在退出时清理）；`staging-web.sh` 依赖主链生成的 `JOURNEY_ENV`（默认 `.artifacts/staging/journey.env`），单独运行 Web smoke 前须先完成主链脚本或由 `smoke-staging.sh` 顺序执行。

```bash
CONTROL_BASE='http://127.0.0.1:18080' \
DATA_BASE='http://127.0.0.1:18081' \
WEB_BASE_URL='http://127.0.0.1:18082' \
bash scripts/release/smoke-staging.sh
```

脚本导出上述环境变量，依次执行四类真实 smoke：

- 主链：`tests/e2e/staging-journey.sh`（已部署集群内真实 Syslog UDP + HTTP Pull、重复幂等、PostgreSQL/Outbox/Kafka、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→删除数据面 Pod→RecoverPending 重试、审计与关联产物）；
- 授权：`tests/e2e/staging-auth.sh`（租户/区域上下文、角色矩阵、规则写权限、L3 明文授权与审计、双链校验）；
- Web：`tests/e2e/staging-web.sh`（对已部署前端执行 Playwright 真实旅程，并对本地 Vite dev 服务按 CI 同口径执行门户页面五态/axe/安全回归；本地 staging 浏览器 smoke 的已部署前端需显式 `--build-arg VITE_AUTH_MODE=dev-headers`，仅限本地测试身份注入，生产/发布流水线不得传入，见 [staging-k3s.md](staging-k3s.md) §12；目标环境按 OIDC 正式登录验收）；
- 恢复：`tests/e2e/staging-recovery.sh`（控制面/数据面 Pod 真实重启后规则状态、持久数据与审计链保持）。

四类命令均可用 `STAGING_MAINLINE_SMOKE_CMD`、`AUTHORIZATION_SMOKE_CMD`、`WEB_SMOKE_CMD`、`RECOVERY_SMOKE_CMD` 覆盖为真实等价命令，经 `bash -c` 执行，任一步失败即返回非零并阻断发布。不得用 `true`、`echo` 或历史 demo 输出冒充子命令结果。脚本名称或最终 PASS 文案本身不构成证据；执行后必须留存当前 SHA、集群版本、values、digest 与四类检查的原始输出（本地单节点 K3s 验证记录与边界见 [staging-k3s.md](staging-k3s.md) 与 [final-acceptance.md](final-acceptance.md)）。


### 3.5 恢复演练（本地真实主链）

```bash
bash scripts/release/recovery-drill.sh
```

- 演练验证空库/重复迁移、真实 Syslog/HTTP Pull 主链、设备拒绝与回读补偿、控制面/数据面重启恢复、命令跨进程恢复、DLQ 跨重启幂等重放、审计篡改/删尾/整链检测与告警、待补写审计落链；产物在 `.artifacts/recovery/`。
- 仅覆盖单区域 Compose 真实主链（模拟适配器与本地 fake KMS），不替代目标环境灾备验收；历史结果与边界见 [recovery-drill.md](recovery-drill.md)。

### 3.5.1 灾备演练与 RPO/RTO（开发态）

```bash
bash scripts/release/disaster-recovery-drill.sh
```

- 演练内容：控制面进程重启 RTO、PostgreSQL 停止/恢复、控制面与区域逻辑备份-恢复、Kafka 与 Redis 故障恢复；产物 `.artifacts/dr-drill/`。
- 边界：单机 Compose + 合成数据结果不证明目标环境 `RTO ≤ 30min / RPO ≤ 5min` 达标；目标环境主备切换与灾备演练归 M6-06，步骤见 [disaster-recovery.md](disaster-recovery.md) 与 §5.2–§5.4。

### 3.6 性能基线（本地）

```bash
bash scripts/release/perf-baseline.sh
```

- 2,000 终端真实主链基线：默认 90 秒窗口，采样检测/处置时延、Outbox 积压、错误率与资源；结果在 `.artifacts/perf/`。
- 仅作本地回归基线，不替代 `NFR-PERF-03` 50,000 EPS、24 小时稳态或目标环境容量验收；历史数据见 [perf-baseline.md](perf-baseline.md)。

### 3.6.1 合成负载与混沌演练（开发态）

```bash
bash scripts/release/perf-m3-baseline.sh   # 10,000 终端稳态 + 3 倍突发短基线，产物 .artifacts/perf-m3/
bash scripts/release/chaos-m3-drill.sh     # 断网/中心不可达、Kafka、PostgreSQL、对象存储故障
```

- 两者用于脚本与回归验证；合成负载不替代 24 小时/目标环境容量验收，PostgreSQL 故障注入为停止/恢复替身而非目标环境主备切换；目标环境执行包见 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)、[perf-m3-baseline.md](perf-m3-baseline.md) 与 M6。

### 3.7 本地单节点 K3s staging 访问方式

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

3. 浏览器访问 `http://127.0.0.1:18082`：前端由 Nginx 托管静态资源并把 `/api` 代理到同命名空间控制面。M3-11 起门户优先调用 `/api/v1/auth/session`：启用 OIDC 时进入登录/会话流程（未登录显示 OIDC 登录页，401/503/依赖失败有明确提示，租户/区域/角色只取自服务端会话，不展示测试身份选择器）；生产构建即使未启用 OIDC 也不会降级为测试身份头，需配置 `AUTH_OIDC_*` 后使用。仅在本地 DEV（`pnpm dev`）开发构建中保留测试身份选择器与开发桩请求头。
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
6. 可重复 staging smoke 见 §3.4；`deploy-staging.sh` 只在自身执行期间临时建立 18080/18081/18082 端口转发并在退出时清理，人工访问需自行保持上述 port-forward。

**本地基础设施边界**：当前 K3s staging 的 PostgreSQL/Kafka StatefulSet、`postgres-credentials` Secret、预创建 `detected.results` topic、`pull-fixture`、本地 registry mirror 与 staging-only NetworkPolicy 来自本地 `.artifacts/staging/k8s/` 编排产物（仓库忽略、不在 Chart 与仓库中）；仅按本 Runbook 的 Helm 步骤无法重建出相同的本地集群，正式 staging/生产需使用目标环境中间件与镜像仓库。本地 staging 的 `tcgp-data-plane-secrets` 需额外注入 `INGEST_PULL_URL=http://pull-fixture:9000/records`、`INGEST_PULL_SOURCE_ID=http-pull-staging`、`INGEST_PULL_INTERVAL=200ms` 以启用 HTTP Pull fixture；本地 staging 前端镜像为浏览器 smoke 以 `--build-arg VITE_AUTH_MODE=dev-headers` 显式构建，禁止用于生产/发布镜像。完整清单与验证记录见 [staging-k3s.md](staging-k3s.md)（M5-02/#318 复验见 §12）。

**本地 Compose E2E 残留清理**：`make smoke` 使用的 `tcgp-mainline-e2e` Compose 栈不会自动销毁，验证完成后执行：

```bash
docker compose -p tcgp-mainline-e2e \
  -f deploy/compose/docker-compose.dev.yml \
  -f tests/e2e/docker-compose.mainline.yml down -v --remove-orphans
```

`recovery-drill.sh` 与 `perf-baseline.sh` 使用独立 Compose 项目并在退出时由脚本清理容器与卷。

### 3.8 形态 D：Compose 单机受限生产部署（ADR-0009）

> 适用边界：仅用于单台 Linux 主机、无 Kubernetes 集群的受限/小规模场景；属于最小规模生产形态 D，不承诺高可用、跨故障域、NetworkPolicy、PDB/HPA、Argo CD 或多区域能力，必须按 [ADR-0010](adr/0010-minimal-production-modes.md) 完成逐环境风险接受。数据面生产 profile 禁止 `L3_FAKE_KMS_*`；已实现 Vault Transit 适配器（M2-02），目标主机需在 `data-plane.env` 配置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_VAULT_ADDR` 与 `vault_token` Secret，未配置或 Vault 不可用时按 fail-closed 退出而不是回落 fake KMS；不得用开发 Compose 或 fake KMS 冒充生产验收。Kafka 仅在 Compose 内部网络运行且不映射宿主机端口，当前数据面 Kafka 客户端尚未支持 SASL/TLS，若要求端到端 Kafka TLS/SASL 应选择 A/B/C 或后续适配。K3s 单节点最小生产形态 E 由 ADR-0010 定义，部署与预检脚本见 §3.9（`preflight-k3s-single.sh`/`install-k3s-single.sh`）。

**前置条件**

- 单台 Linux 主机，Docker Engine + Compose v2；固定 IP/内部 DNS、NTP、宿主机防火墙默认拒绝（仅放行 HTTPS/HTTP 与设备 Syslog TLS 端口）和独立备份存储；建议按目标负载实测确定资源，不以本地 8C/30G 基线作为生产容量承诺。
- 从 `deploy/compose/prod/compose.env.example` 复制 `compose.env`，从 `control-plane.env.example`、`data-plane.env.example` 复制对应环境文件，权限均 `chmod 600`；替换全部 `REPLACE_*`，镜像使用 `release-digests.txt` 中的不可变 digest。

  - 形态 D 生产/联调必须在 `data-plane.env` 启用门户依赖的数据面功能开关，否则名单、自治对账、数据源与审计归档接口返回 404：`LISTS_ENABLED=true`（`LISTS_REGION_KEY_ID` 指向 Vault KMS key）、`AUTONOMY_ENABLED=true`（`AUTONOMY_CONTROL_PLANE_URL=https://control-plane:8443`、`AUTONOMY_SNAPSHOT_DIR`/`AUTONOMY_ACTUAL_SNAPSHOT_PATH`）、`DATASOURCE_ENABLED=true`、`AUDIT_ARCHIVE_ENABLED=true`（`AUDIT_ARCHIVE_STORE=file`、`AUDIT_ARCHIVE_WORM_DIR`、`AUDIT_ARCHIVE_STATE_DIR`、`AUDIT_ARCHIVE_CONTROL_PLANE_URL=https://control-plane:8443`）。数据面运行在 distroless nonroot（UID 65532），持久化目录需挂载为 UID 65532 可写；受限单机测试可使用 `/tmp/tcgp/...`。启用后重建 data-plane 并验证 `/api/v1/lists`、`/api/v1/regions/{regionId}/autonomy/status`、`/api/v1/datasources`、`/api/v1/audit:archives` 经 BFF 返回 200。
  - 控制面内部 mTLS（FR-GOV-03/NFR-SEC-01）：`control-plane.env` 设置 `TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true`、`TCGP_SECURITY_INTERNAL_MTLS_PORT=8443` 及 `/run/secrets/internal_control_plane_cert`、`internal_control_plane_key`、`internal_mtls_ca` 路径；`data-plane.env` 设置 `CONTROL_PLANE_TLS_CA_FILE=/run/secrets/internal_mtls_ca`、`CONTROL_PLANE_TLS_CLIENT_CERT_FILE=/run/secrets/internal_data_plane_cert`、`CONTROL_PLANE_TLS_CLIENT_KEY_FILE=/run/secrets/internal_data_plane_key`、`CONTROL_PLANE_API_KEY_FILE=/run/secrets/control_plane_api_key`，并将自治对账/规则同步/急停同步/审计锚定上报的控制面地址指向 `https://control-plane:8443`。生产 profile 关闭测试身份请求头后，数据面内部调用必须同时具备 `X-Api-Key`（按租户/区域绑定的机器身份）与 mTLS 客户端证书；否则控制面返回 401，自治对账会进入 `OFFLINE`（门户显示“中心不可达：区域处于离线自治状态”），审计锚定重试也会 401。控制面 8443 与主端口 8080 均不映射宿主机端口；API Key 与证书轮换按 §7 与 `secrets.example/README.md` 执行。
- 按 [deploy/compose/prod/secrets.example/README.md](../deploy/compose/prod/secrets.example/README.md) 在 `TCGP_SECRETS_DIR` 准备 `postgres_admin_password`、`db_migrate_password`、`db_app_password`、`oidc_client_secret`（未启用 OIDC 可为空文件）、`tls_cert`/`tls_key`、`syslog_tls_cert`/`syslog_tls_key`、`vault_token`、`internal_mtls_ca`、`internal_control_plane_cert`/`internal_control_plane_key`、`internal_data_plane_cert`/`internal_data_plane_key`、`control_plane_api_key`；目录权限应为 `0700`，secret 文件设为 `0644`（Docker Compose 文件 secret 按宿主机文件权限挂载，控制面 UID 10001、网关 UID 101、数据面 nonroot 均为非 root 容器，`0600` 会导致读取 `/run/secrets/*` 时 `Permission denied`；`0700` 目录限制本机其他用户遍历），禁止提交仓库。
- 按 [deploy/compose/prod/rules.example/README.md](../deploy/compose/prod/rules.example/README.md) 在 `TCGP_RULES_DIR` 放置已审批生产规则 `*.json`；禁止使用 staging/演示规则。

**部署与验证**

```bash
# 1) 先做静态/TLS/Secret 校验（不修改主机，不启动容器）
bash scripts/release/validate-compose-prod.sh

# 2) 依次启动 PostgreSQL、初始化角色/数据库、执行两侧 Flyway 迁移
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml up -d postgres
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml run --rm db-init
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml run --rm migrate-control
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml run --rm migrate-region

# 3) 启动应用与 TLS 网关
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml up -d control-plane data-plane frontend gateway

# 4) 健康与 TLS 校验（证书域名与 DNS/HOST 对应；内部测试用 --cacert 或受控临时 --insecure 仅本地）
curl -fsS http://127.0.0.1/healthz
curl --cacert /etc/tcgp/secrets/tls_cert --resolve tcgp.local:443:127.0.0.1 -fsS https://tcgp.local/api/v1/health
docker compose --env-file deploy/compose/prod/compose.env -f deploy/compose/docker-compose.prod.yml \
  exec -T frontend wget -qO- http://data-plane:8081/api/v1/health
```

- 部署与迁移重复执行必须幂等；生产 profile 明确关闭 `demo`/`DEMO_MODE`/测试身份请求头（`TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`），未启用真实 OIDC 时控制面业务接口按 fail-closed 401 返回，不能以测试桩替代。
- 控制面配置了 `/api/v1/health` 健康检查（`start_period` 30s、间隔 15s）；`frontend` 通过 `depends_on.control-plane.condition=service_healthy` 等待控制面健康后再启动，避免前端 Nginx 在启动阶段解析到错误上游。
- 数据库/Kafka/应用 8080/8081 与内部 mTLS 8443 端口不映射宿主机；仅网关 80/443 与设备 Syslog TLS 6514 端口暴露。HTTPS 终止在 Nginx 网关，HTTP 仅 301 跳转 HTTPS；禁止明文 Syslog 监听。当前运行时代码未接入 Redis，生产 Compose 默认不启动 Redis；后续启用时按 ADR-0007 增加持久化与备份。
- 自治对账排查：若门户 `/autonomy` 显示“中心不可达：区域处于离线自治状态”，先查数据面日志 `autonomy escalation ... 最后错误` 与 `audit archive error`；出现 `HTTP 401` 时核对 `control_plane_api_key`（`tcgp_ak_` 前缀、未吊销/未过期且绑定当前租户/区域）、`internal_mtls_ca`/客户端证书与 `https://control-plane:8443` 配置，以及控制面 `TCGP_SECURITY_INTERNAL_MTLS_ENABLED=true`；修复后重启或在门户点击“立即对账”，确认状态回到 `ONLINE`/`OUT_OF_SYNC` 且连续失败清零。
- 证书续期、私钥轮换与 Secret 更新按 `secrets.example/README.md` 与变更流程执行；升级时先替换 `compose.env` 中的 digest 并重新校验，再执行迁移与滚动重建；回滚按 §4 与 §5.3 执行。
- 生产 D 的备份/恢复演练见 §5.3；未完成目标主机启动、TLS、备份恢复与容量证据前，不得宣称形态 D 生产验收通过。

### 3.9 形态 E：K3s 单节点最小生产部署（ADR-0010）

> 适用边界：单台 Linux 主机/VM 上的单节点 K3s（1.26+）最小规模生产形态，不提供高可用、跨故障域、自动故障切换、PDB/HPA 横向扩容；必须按 [ADR-0010](adr/0010-minimal-production-modes.md) 完成逐环境风险接受。当前最小生产 values 与 preflight/install/backup/restore 脚本已实现并做过本地静态/模拟测试，尚未完成目标 K3s 主机验收；Vault Transit KMS 适配器已实现（M2-02），目标主机需配置 `L3_KMS_PROVIDER=vault` 与 Vault 连接/令牌并完成现场验证；Kafka SASL/TLS 适配仍未完成。

**前置条件**

- 单节点 K3s 1.26+，已安装 Ingress 控制器（默认要求 `INGRESS_CLASS=nginx`；K3s 可关闭 traefik 并安装 ingress-nginx，或通过 `INGRESS_CLASS`/`CLUSTER_ISSUER` 指定实际值）与 cert-manager；`kubectl`、`helm` 可用。
- 已准备目标 namespace（默认 `tcgp`）、不可变镜像 digest、区域/租户 UUID、实际域名与设备网段 CIDR；目标域名不能使用 `example.com` 占位。
- 外部 PostgreSQL 16、Kafka 3.7、可选 Redis 7 及 Secret 已按 K8s 生产约定创建：
  - `tcgp-control-plane-secrets`：`CONTROL_PLANE_DB_URL`、`CONTROL_PLANE_DB_USERNAME`、`CONTROL_PLANE_DB_PASSWORD`；
  - `tcgp-control-plane-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`；
  - `tcgp-data-plane-secrets`：`POSTGRES_DSN`、`KAFKA_BROKERS`、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`（或 `L3_VAULT_TOKEN_FILE`）；生产 profile 禁止 fake KMS，环境 values 需设置 `L3_KMS_PROVIDER=vault`、`L3_KMS_KEY_ID`、`L3_HMAC_TENANT_KEY_ID`、`L3_VAULT_ADDR` 等 Vault Transit 配置；
  - `tcgp-region-db-migrations`：`FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`；
  - `tcgp-db-backup`：`BACKUP_PGUSER`、`BACKUP_PGPASSWORD`（备份/恢复管理账号，须为超级用户或 `BYPASSRLS`，用于绕过 `FORCE ROW LEVEL SECURITY` 逻辑备份；仅由 `backup-k3s-single.sh`/`restore-k3s-single.sh` 临时 Pod 挂载，禁止挂载到控制面/数据面应用 Pod）；
  - `tcgp-region-syslog-tls`：`syslog.crt`、`syslog.key`（Syslog TLS 服务端证书/私钥）；
  - ConfigMap `tcgp-region-rules`：至少包含一个已审批的 `*.json` 生产规则；禁止使用 staging/演示规则。
- 内部 mTLS 与机器身份（E/A/B/C，v0.13.1 #403/#404 + #410）：控制面生产默认 `AUTH_API_KEY_REQUIRE_MTLS=true` 且 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`，数据面内部调用（自治对账、规则同步、急停同步、节点注册、审计锚定上报）必须携带 `X-Api-Key` 并提供 mTLS 客户端证书。Chart 已内置 `internalMtls` 装配：控制面 `center-control-plane.yaml` 启用 8443 内部连接器（容器/Service 端口 `internal-mtls`、NetworkPolicy 同命名空间与 `additionalFrom` 入站），仅挂载 `tcgp-control-plane-internal-mtls` 的 `internal_mtls_ca`/`internal_control_plane_cert`/`internal_control_plane_key` 到 `/etc/tcgp/internal-mtls`（`0440`）；数据面 `region-data-plane.yaml` 挂载 `tcgp-data-plane-internal-mtls` 的 `internal_mtls_ca`/`internal_data_plane_cert`/`internal_data_plane_key`/`control_plane_api_key` 到同路径，并渲染 `CONTROL_PLANE_TLS_*`、`CONTROL_PLANE_API_KEY_FILE` 与 `AUTONOMY/RULE_SYNC/EMERGENCY_STOP/NODE_REGISTRY/AUDIT_ARCHIVE_CONTROL_PLANE_URL`。
  - 形态 E：`k3s-single-node-data-plane.yaml` 已将 `internalMtls.controlPlaneURL` 覆盖为 `https://tcgp-control-plane:8443`（同命名空间 Service），预检脚本会校验两套 Secret 键名与渲染装配。
  - 形态 A/B/C：中心与区域集群分别创建本集群所需 Secret；区域必须在部署参数中显式设置 `internalMtls.controlPlaneURL` 为可达的中心内部 mTLS 入口（Argo CD 区域模板占位 `__INTERNAL_CONTROL_PLANE_URL__`、`rollout-region.sh` 环境变量 `INTERNAL_CONTROL_PLANE_URL`），并经 TLS 透传/私网 LB/集群互联访问中心 `internal-mtls` Service 8443；中心集群需在 `networkPolicy.additionalFrom` 放行区域来源网段 8443/TCP。未配置或不可达时内部调用返回 401（自治对账进入 `OFFLINE`，审计锚定重试 401），排查方法见 §3.8。
  - 生产 profile 校验：control-plane/data-plane 必须启用 `internalMtls`，数据面 `controlPlaneURL` 必须为 `https://`，禁止 `AUTH_API_KEY_REQUIRE_MTLS=false`；staging 与 `m3-local-*` 叠加层显式关闭 `internalMtls` 以保持本地测试身份模式。Secret 轮换按 §7.1 执行并滚动重启。
- 镜像 digest 来自 `release-digests.txt`（#186）；环境变量/Secret 中不输出明文口令、不提交仓库。

**预检与安装**

```bash
# 0) 按实际环境导出变量（digest 来自 release-digests.txt；域名替换为真实内网 DNS）
export CONTROL_DIGEST=sha256:<64位小写十六进制>
export DATA_DIGEST=sha256:<64位小写十六进制>
export FRONTEND_DIGEST=sha256:<64位小写十六进制>
export FLYWAY_DIGEST=sha256:<64位小写十六进制>
export DEVICE_CIDR=192.0.2.0/24
export TCGP_DOMAIN=tcgp.internal
export REGION_DATA_HOST=region-data.internal
export DATA_PLANE_URL=https://region-data.internal
export REGION_ID=22222222-2222-4222-8222-222222222222
export TENANT_ID=11111111-1111-4111-8111-111111111111

# 1) 静态预检（不访问集群）：渲染 k3s-single-node 最小生产 values 并检查单副本/TLS/禁桩/NetworkPolicy
CHECK_CLUSTER=0 bash scripts/release/preflight-k3s-single.sh

# 2) 目标单节点只读预检（节点数=1、K3s 版本、Secret 键、规则 ConfigMap、IngressClass/ClusterIssuer）
CHECK_CLUSTER=1 KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  INGRESS_CLASS=nginx CLUSTER_ISSUER=letsencrypt-prod \
  bash scripts/release/preflight-k3s-single.sh

# 3) 安装（脚本内部先执行 CHECK_CLUSTER=1 预检，再 Helm 渲染/部署三角色并等待 rollout）
KUBE_CONTEXT=<k3s-context> NAMESPACE=tcgp \
  INGRESS_CLASS=nginx CLUSTER_ISSUER=letsencrypt-prod \
  bash scripts/release/install-k3s-single.sh
```

- 使用的最小 values 覆盖层：`deploy/helm/tcgp/values/k3s-single-node-control-plane.yaml`、`k3s-single-node-data-plane.yaml`、`k3s-single-node-frontend.yaml`；覆盖单副本、关闭 HPA/PDB/拓扑打散、仅启用 Syslog TLS 6514、数据面挂载生产规则 ConfigMap 与 TLS Secret。
- 安装脚本默认执行健康冒烟（port-forward 控制面/数据面/前端）；可设置 `SKIP_SMOKE=1` 跳过。生产 profile 未启用真实 OIDC 时控制面业务接口 fail-closed 401；数据面已支持 Vault Transit 适配器（M2-02），目标环境需配置 Vault 连接与令牌后启动，未配置时 fail-closed，不得用 fake KMS 替代。
- 目标验收仍需：TLS 实际签发/续期、主链/权限/RLS/审计/L3 反例、重复迁移幂等、重启恢复、备份恢复演练、目标硬件容量与 ADR-0010 风险接受；未完成前不得宣称形态 E 已验收。


## 4. 回滚

```bash
helm history tcgp-control-plane -n tcgp-staging
helm rollback tcgp-control-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-data-plane -n tcgp-staging
helm rollback tcgp-data-plane <REVISION> -n tcgp-staging --wait
helm history tcgp-frontend -n tcgp-staging
helm rollback tcgp-frontend <REVISION> -n tcgp-staging --wait
```
Argo CD 管理的生产环境通过回退 Git 中的镜像 digest/values 触发同步，禁止在集群内手工修改资源。
形态 D（Compose 单机受限部署）回滚：将 `deploy/compose/prod/compose.env` 中四个应用/迁移镜像 digest 回退到上一已验证版本，重新执行 `bash scripts/release/validate-compose-prod.sh` 后 `docker compose --env-file ... -f deploy/compose/docker-compose.prod.yml up -d --remove-orphans`；数据库迁移只允许向前兼容，必要时按 §5.3 用备份恢复，禁止使用破坏性 down。

- 发布前可运行 `scripts/release/test-migrations.sh` 与 `scripts/release/test_helm.py` 校验角色迁移与 Helm 渲染。
- 覆盖率门禁：控制面 `mvn verify` 的 JaCoCo check 强制指令覆盖率 ≥70%；算法 `pytest --cov-fail-under=70`；数据面运行 `bash scripts/release/coverage-dataplane.sh`（真实 PostgreSQL 迁移与 `tcgp_migrate`/`tcgp_app` 角色，按核心包真实加权语句覆盖率强制各包及合计 ≥70%，不跨分组拼接口径）。

- 回滚后必须重跑 `make smoke` 与区域对账检查。
- 数据库迁移只允许向前兼容；禁止在回滚中使用破坏性 down 脚本。
- 处置类变更回滚前先确认无进行中的阻断指令，避免状态悬挂。

### 4.1 规则发布与回滚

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
- 准入联动、审计归档/锚定/导出、报表与订阅等功能的开发态实现与验证细节见 [dev-verification-records.md](dev-verification-records.md) §4.7–§4.9；生产操作以 §4.1、§4.2、§5 与门户页面为准。

### 4.2 审计链查询与校验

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


### 4.3 区域自治与对账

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
  4. 验证：对账状态回到同步、差异清零或冲突已确认；检查审计 `autonomy.reconcile` / `autonomy.conflict.confirm` / `autonomy.diff.export`；如连续失败触发升级告警按 §6 处理。
- 边界：本地确定性 72 小时断网演练记录见 [dev-verification-records.md](dev-verification-records.md) §4.3；目标环境真实 72 小时断网与 5 分钟对账验收归 M6。


### 4.4 急停、只读与单区域摘流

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
  5. 恢复验证：检查检测结果与审计仍保留（急停期间不生成/执行自动处置）、告警状态与对账差异；按 §4.1/§4.5/§4.6 回滚相关变更；按 §10 RB-OPS-12 留存证据。
- 数据面行为：急停期间 `FAIL` 结果仍保留检测结果与审计但不生成/执行处置动作；只读模式冻结控制面/数据面写接口（应急控制、认证、节点注册/心跳与健康检查豁免），返回 `503 READ_ONLY_MODE`；单区域摘流在采集入口丢弃新事件并计入 `ingest.shed`，不进入标准化/输出/死信。控制面不可达时数据面保留最后一次已知状态（已急停不自动恢复）。

### 4.5 策略、配置与门户配置回滚

- **策略**：门户 `/policies` →「查看/编辑」→历史版本/回滚（或按契约调用 `POST /api/v1/policies/{policyId}:rollback` 等受支持端点，字段以 `contracts/openapi/policies.yaml` 为准）；回滚前核对优先级、动作目标、审批要求与绑定设备组/生效窗口；回滚写 `policy.*` 审计并下发至区域，验证区域对账一致（`策略区域对账`）。
- **配置版本**：门户 `/configs` →「回滚到此版本」；配置按类型与范围版本化，回退必须选择已存在的历史版本并填写原因；配置正文内嵌凭据会被服务端拒绝（属预期安全校验）；回滚/发布写 `config.*` 审计并经 `rules:desired-state` 下发数据面热生效。
- **门户品牌/主题/文案**：门户 `/settings` →「门户品牌、主题与文案」→保存草稿/预览修改/发布/回滚（配置版本历史）；保存/重置/发布/回滚写 `portal.config.*` 审计；回滚后核对当前租户/区域品牌、默认语言/时区与文案覆盖生效，不写 L3 明文与凭据。
- 验证：对应页面版本/状态恢复；区域对账/同步状态一致；在 `/audit` 按 `policy.*`/`config.*`/`portal.config.*` 查询审计记录。
- 边界：发布冻结期间（`GET /api/v1/release-freeze` 或 `409 RELEASE_FROZEN`）非紧急发布被阻断，回滚接口保持可用；紧急变更须 ADMIN + 变更单并按 §5.1 RB-OPS-07 留痕。

### 4.6 模型发布回滚与漂移处置

- 门户 `/models`（仅 ADMIN 可写）：查看模型版本、生产/灰度路由、PSI/KL 漂移；「发布与回滚」区填写回滚目标版本与回滚原因，点击「回滚模型」；写 `model.rollback` 审计。
- 漂移越界：模型异常默认只告警，不直接阻断终端（`action=ALERT_ONLY`）；漂移记录越界时按路由状态自动回滚灰度/生产版本（如存在上一稳定版本），否则仅告警，需人工按 RB-OPS-12 或 §10 处置。
- 验证：路由解析（`/models` 只读路由解析或 `GET /api/v1/models/{name}:routing?deviceGroup=`）返回目标版本；版本状态（生产/灰度/退役）与审计 `model.rollback`/`model.drift.record` 正确；检查检测/行为告警是否恢复。
- 发布冻结期间模型发布被阻断（`409 RELEASE_FROZEN`），回滚可用；历史训练/注册细节见 [dev-verification-records.md](dev-verification-records.md) §4.57。

### 4.7 应急名单批量撤销

- 场景：误拉黑/批量误阻断需快速恢复。门户 `/lists` →选择名单→「批量撤销」（需 `list:write`，填写原因，可指定条目或全部）或按条目解封；应急批量撤销写 `list.*` 审计与区域审计哈希链。
- 验证：名单版本更新与条目状态（撤销/停用/解封）符合预期；区域检测/处置不再命中该名单；在 `/audit` 按 `list.` 查询审计记录；无法确认范围时先执行急停/只读（§4.4）再处理。
- 开发态批量撤销实现细节见 [dev-verification-records.md](dev-verification-records.md) §4.42。

### 4.8 数据库迁移与发布回滚矩阵

| 变更类型 | 允许回滚方式 | 禁止/注意事项 |
|---|---|---|
| 应用/镜像/Chart | 回退到上一不可变 digest/Helm revision；Argo CD 回退 Git 清单，禁止集群内手工改资源 | 不使用 `latest`；保留上一稳定版镜像/Chart |
| 数据库迁移 | 仅向前兼容；需要恢复时按 §5.2–§5.4 使用变更前备份恢复 | 禁止破坏性 down 脚本；迁移前必须备份并验证可恢复 |
| 规则/策略/配置 | 回滚到上一不可变版本（§4.1、§4.5） | 回滚同样写审计并等待区域 ACK/对账 |
| 名单/加密数据 | 解封/撤销/恢复备份；DEK 轮换保留旧版本读取窗口 | 不手工改数据库行；不关闭密钥校验 |
| 自动处置 | 急停/只读（§4.4）+ 批量撤销/补偿回滚；禁止重复下发同一 `command_id` | 回滚前确认无进行中的阻断指令，防止状态悬挂 |


## 5. 告警处置、备份恢复与灾备

> 事件管理、告警 Runbook 索引见 §9.6、§9.7 与附录 A。

| 现象 | 首查 | 处置 |
|---|---|---|
| 区域离线 | 节点心跳、网络链路、对账状态 | 区域继续按最后已知缓存本地闭环并缓冲事件；恢复后按 §4.3 完成对账与冲突确认；目标环境 72 小时断网与恢复后 5 分钟对账现场演练归 M6 |
| Kafka 积压 | 消费位点、分区倾斜、下游时延 | 扩容消费者或限流上游，禁止直接重置位点 |
| 处置不生效 | 回读结果、设备可达性、适配器日志 | 触发补偿回滚并升级告警，禁止重复下发同一 `command_id` |
| 中心不可达 | 控制面健康、数据库连接、区域自治状态 | 区域按最后已知缓存继续运行并本地缓冲，恢复后按 §4.3 完成版本对账与冲突人工确认；禁止手工修改本地策略；目标环境自动降级/补传与审计链跨域完整性归 M6 |
| 自动处置异常需紧急停止 | 当前自动处置风险、误阻断范围 | 由 ADMIN（全局）或 OPERATOR（当前区域/设备组）按 §4.4 启用急停（`POST /api/v1/control/emergency-stop`，需审批编号与第二复核人）；数据面 10 秒内停止自动处置，应急结束后解除并核对审计 |
| 审计链断裂 | 链域与序号连续性 | 立即冻结相关审计写入，按规范重建并记录事件 |

### 5.1 SLO 告警处置与静默

告警入口：Prometheus `http://localhost:19090/alerts`、Alertmanager `http://localhost:19093`、Grafana `http://localhost:13000`。规则文件 `deploy/observability/prometheus/alerts.yml`，每条告警均需按下表动作处置。

| 告警 | 触发条件 | 级别 | 处置 |
|---|---|---|---|
| `DataPlaneDown` | `up{job="data-plane"} == 0` 持续 2 分钟 | critical | 查看容器状态与日志，恢复后确认 `up=1` 且 `/api/v1/health` 为 UP |
| `ControlPlaneDown` | 控制面抓取失败持续 2 分钟 | critical | 检查控制面健康、数据库连接与规则下发链路 |
| `ApiAvailabilityDegraded` / `ApiAvailabilityCritical` | 5 分钟可用性低于 99.9% / 99.5% | warning / critical | 先查 `up` 与错误率，再按 §4 回滚最近变更 |
| `DetectionLatencyP95Warning` / `Critical` | 检测 P95 > 5s / > 10s | warning / critical | 检查规则复杂度与下游写入，必要时按 §4.1 回滚规则 |
| `EnforcementSuccessRateWarning` / `Critical` | 近 5 分钟处置成功率 < 99% / < 95% | warning / critical | 检查回读结果与设备可达性，触发补偿回滚，禁止重复下发同一 `command_id` |
| `RegionSyncLagWarning` / `Critical` | `tcgp_reconciliation_diff > 0` 持续 5 / 30 分钟 | warning / critical | 检查区域在线状态与 ACK，按期望版本重推，30 分钟未收敛升级 |
| `Slo*FastBurn` / `Slo*SlowBurn` | 检测时延/处置成功率/接口可用性/区域同步 1h+5m 燃烧率 >14.4，或 6h+30m 燃烧率 >6，或 3d+6h 燃烧率 >1 | critical / warning | 按对应指标定位并优先恢复可靠性；`POST /api/v1/slos:evaluate` 刷新错误预算，必要时按 §4 回滚最近变更；`Slo*BudgetExhausted` 时进入发布冻结 |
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

### 5.1.1 告警分级、处置入口与维护窗口

| 级别 | 含义与示例 | 处置入口与时限 |
|---|---|---|
| `critical`（P1） | 区域/控制面不可用、处置成功率 <95%、对账差异持续 30 分钟、回滚失败、证书过期或 ≤7 天、接入背压/丢弃 >100 条/5 分钟 | Prometheus/Alertmanager 或区域告警触发后立即人工建/更新 `p:0` Issue；5 分钟内响应并同步值班主管（§6.1）；数据面告警通过控制面 `POST /api/v1/alerts/{alertId}:ack|escalate|resolve|close` 处理并写审计；涉及数据主权、批量误阻断或审计不可用立即上报三级 |
| `warning` | 检测 P95 >5s、处置成功率 <99%、对账差异 5 分钟、Outbox 投递失败、证书 ≤30 天、死信/背压 >0 | 当班处理并在变更窗口内降低风险；30 分钟未恢复升级二级 |
| `HIGH` / `MEDIUM` / `LOW`（区域生命周期） | 处置/对账/投递/证书/容量告警默认 `HIGH`，回滚失败 `CRITICAL`，演练/平台告警按显式分级 | `HIGH`/`CRITICAL` 按告警升级阈值自动升级（默认 15m/5m），需在 `alert` 记录 `ack → escalate → resolve → close` 并保留 `alert_event`；`CRITICAL` 同步值班升级 |
| 通知失败降级 | Webhook 3 次重试耗尽、降级到日志渠道 | `NOTIFICATION_FAILED`（`source=DELIVERY`）告警必须人工确认并检查外部通道/Secret/网络；告警本身已保留在区域 `alert` 表 |

**处置入口**：Prometheus/Alertmanager（`http://localhost:19090/alerts`、`http://localhost:19093`）、控制面告警 API（`GET /api/v1/alerts` 与 `ack/escalate/resolve/close`）、区域审计（`GET /api/v1/audit?action=alert.*` 或 runbook §4.2 校验）。**维护窗口**：Prometheus 指标告警使用 Alertmanager Silence（§5.1）；区域生命周期告警通知使用 `ALERT_MAINTENANCE_WINDOWS`/`_FILE`（窗口内保留告警与审计、延迟通知到窗口结束补发，写 `alert.notification.deferred`）。静默/维护窗口只允许覆盖已知变更窗口并填写变更单号与原因，禁止长期静默 P0/P1；恢复后立即删除静默并确认告警 resolved。

**回滚与联系路径**：告警触发后先按 §4 停止发布/回滚最近变更（规则发布按 §4.1 回滚，部署按 §4 回滚到上一不可变 digest），再按 §6 值班升级联系一级/二级/三级；变更窗口和回滚决策人必须在变更单记录，禁止用静默或维护窗口替代故障处置。

### 5.2 目标环境备份、恢复、重建与故障切换清单（原 M2-05 #215，目标环境执行归 M6）

> 边界：本节是选定部署形态（A/B/C，见 [deployment-topologies.md](deployment-topologies.md)）的目标生产形态环境操作约定与验证清单，尚未在目标集群/目标中间件上执行；本地 Compose 恢复演练证据（§3.5）与本地单节点 K3s 经验不等同于本节验收。托管或自建中间件的实际命令按最终选型替换，但前置检查、验证点、回滚与证据要求不得删减。所有连接串/密钥仅通过 Secret 或受控执行环境注入，不写入命令记录或仓库。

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
- [ ] 健康与主链：`/api/v1/health` UP，按 §3.4 执行四类 smoke（主链/授权/Web/恢复）或等价真实命令，留存当前 SHA、环境、命令与原始输出。
- [ ] 数据一致性：控制面/区域关键表行数与时间点对比、Outbox 无异常积压、设备/动作/告警状态与审计链 `valid=true`；抽查最近规则版本、审批记录与告警事件连续。
- [ ] 时延测量：记录从故障注入/备份时间点到可用与数据恢复完成的实际 RPO/RTO；未达标项建 Issue 并注明整改或正式豁免。
- [ ] 回滚方案：若恢复后发现数据或版本不一致，停止流量并回退到已验证的上一恢复点/不可变 digest；数据库迁移只允许向前兼容，不使用破坏性 down；回滚操作同样留原始输出与决策记录。
- [ ] 归档并更新 [recovery-drill.md](recovery-drill.md) 或新增目标环境演练报告（绑定 SHA、环境、命令、原始输出与边界），完成前方可关闭 M6 目标环境验收项。

### 5.3 形态 D：Compose 单机受限部署备份与恢复（ADR-0009）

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
- 恢复前确认已停止写入与变更窗口，`checksums.sha256` 校验通过；恢复使用 `pg_restore --clean --if-exists --exit-on-error`，完成后按 §3.8 启动应用并执行健康、TLS、主链 smoke、RLS/审计链与迁移幂等验证。需要自动启动应用可显式设置 `RESTORE_START_SERVICES=1`。
- 脚本仅校验备份/恢复与 Compose 配置，M2-05 负责本地脚本与演练，不替代 M6 目标环境 RPO/RTO 与故障切换演练；后续目标主机演练必须留存当前 SHA、命令、原始输出、备份校验与恢复耗时。

### 5.4 形态 E：K3s 单节点备份与恢复（ADR-0010）

> 边界：使用临时 Pod、迁移 Secret 中的 `FLYWAY_URL`（仅取 JDBC 地址）与独立 `tcgp-db-backup` 中的管理账号执行 PostgreSQL 逻辑备份/恢复；备份只覆盖 `tcgp_control`/`tcgp_data`，不包含 Secret/TLS 私钥，不包含 Kafka/Redis 唯一事实源假设。当前已在本地单节点 k3d staging 完成备份-恢复演练（见 [recovery-drill.md](recovery-drill.md) §4 与 [staging-k3s.md](staging-k3s.md) §11）；目标主机仍待 M6 完成演练与 RPO/RTO/风险接受验收。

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
- 见 §5.5 单点风险清单；本地单节点 K3s/Compose D 的单点不可免除，目标环境按 M6 逐环境风险接受。
- 临时 Pod 使用 `runAsNonRoot=true/10001`、只读根文件系统与 emptyDir `/tmp`；失败时由 trap 清理；本脚本不替代目标 K3s 单节点的 RPO/RTO 与故障切换演练。

### 5.5 关键区域/中心单点风险清单与补偿措施（内部评审 F-06）

> 目标环境运行前须结合选定形态（D/E 单机或 A/B/C 高可用）按 [ADR-0010](adr/0010-minimal-production-modes.md) 第 4 节逐环境风险接受；本地演练结果不替代目标环境验收。

| 风险点 | 影响 | 本地已实施补偿（M2-05） | 目标环境升级/接受边界（M6） |
|---|---|---|---|
| 单节点 PostgreSQL 故障/损坏 | 区域数据/控制面数据不可用或丢失最后备份后写入 | 逻辑全量备份 + 校验清单 + 篡改拒绝 + 恢复演练；恢复后校验哈希链与计数并完成新处置（[recovery-drill.md](recovery-drill.md) §4） | 关键区域按 ADR-0007/0010 升级主备/3 节点与 WAL/PITR；单节点 D/E 明确可接受 RPO/RTO 并逐环境签字 |
| 单节点 Kafka 故障 | 检测结果投递/消费中断 | Outbox 持久化于 PostgreSQL（事实源）、按 `result_id` 去重、恢复后检查 `detected.results` 分区与消费积压 | 关键区域升级 3 broker/RF=3；A/B/C 使用托管/自建高可用 Kafka |
| 控制面/数据面单进程 | 管理入口或处置链路中断 | 重启恢复、命令租约恢复、待审批动作中断恢复（#232）与双链校验；本地 k3d staging 重启 smoke | 多副本 + 反亲和/PDB/HPA（A/B/C）；D/E 接受停机窗口并保留回滚 digest 与恢复手册 |
| 单主机磁盘/宿主机故障 | 应用、数据库与备份同机丢失 | 备份写入独立/受控 `BACKUP_DIR`、不包含 Secret、脚本保留最近 `BACKUP_KEEP` 份并支持外拷；本机恢复演练通过 | 独立异地/加密备份存储、定期恢复抽检与容量告警；D/E 必须接受单主机停机风险 |
| 密钥/Secret 丢失 | 无法恢复文件或启动组件 | 数据库管理账号使用独立 Secret，不在备份产物中；审计/脱敏密钥职责分离；Secret 另行加密备份 | 由企业 KMS/Vault/Secret 管理流程托管与轮换，M6 现场验证 |
| 恢复期间外部源重放 | 备份时间点后输入在恢复后再次进入系统 | 演练中在恢复前清空 HTTP Pull 源记录并核对计数；Outbox/Kafka 按幂等与去重规则处理 | 目标环境冻结上游/切流与恢复后对账方案须在变更单明确并现场验证 |

### 5.6 故障切换与目标环境 RPO/RTO

目标环境数据库主备/托管故障切换、Kafka/Redis 降级、节点故障切换与 RPO ≤ 5min / RTO ≤ 30min（或 ADR-0007/ADR-0010 对应目标）由 M6 现场验证并按 §5.2 归档证据；本地演练只覆盖单机备份-恢复与重启恢复，不宣称高可用或目标环境 RTO 达标。


## 6. 值班、升级与事件管理

### 6.1 值班表与响应时限

| 层级 | 角色/渠道（占位需在内部值班系统替换） | 主要职责 | 响应/升级时限 |
|---|---|---|---|
| 一级值班 | 值班邮箱组 `tcgp-oncall@example.com`、IM 群 `tcgp-alerts`（别名占位） | 接收告警、首查止损、创建/更新 `p:0` Issue、记录证据 | P1：5 分钟内响应并同步值班主管；P2：15 分钟；P3：1 小时；P4：次日 |
| 二级升级 | 安全与网络负责人 `tcgp-escalation@example.com`（占位） | 跨区域、设备与证书异常、P1 15 分钟未止血/30 分钟未恢复 | P1 15 分钟未止血或 P2 30 分钟未恢复升级 |
| 三级升级 | 值班主管/负责人 `tcgp-leadership@example.com`（占位） | 数据主权、批量误阻断、审计不可用、重大安全事件 | 立即上报，重大事件每 30 分钟同步进展 |

- 值班目标按周轮换，每周一 10:00（Asia/Shanghai）交接，覆盖 7×24；实际人员名单在内部值班系统维护，不入库。外部告警通道/值班系统对接与可达性归 M6（当前仅本地 Alertmanager 路由演示）。
- 响应时限口径统一以系统设计 §11.4/STD-OPS-001 §10 为准：**P1 5 分钟内响应并升级值班主管，P2 15 分钟，P3 1 小时，P4 次日**；所有告警必须关联附录 A 的 Runbook。

### 6.2 升级、交接与复盘

- **首查与建单**：值班人员按告警对应 Runbook 执行首查；当前无自动创建 Issue 能力，由值班人工创建/更新 `p:0` Issue 并记录变更单/告警 ID/traceId。P1 立即启动应急流程，必要时按 §4.4 急停/只读/摘流或按 §4 回滚。
- **升级**：30 分钟未恢复升级二级；涉及数据主权、批量误阻断、审计不可用或重大安全事件立即上报三级；跨区域/证书异常通知安全与网络负责人。
- **交接**：每次值班与版本交接必须交接未关闭 P1/P2 告警、变更窗口、发布冻结状态（`GET /api/v1/release-freeze`）、备份与演练遗留项、证书/密钥到期项；交接记录不得包含密钥、令牌或 L3 明文（模板见附录 B.5）。
- **复盘**：24 小时内完成初步复盘（时间线、当前影响、临时措施与证据）；5 个工作日内完成无责复盘（根因、影响、处置、改进项、责任人与期限）；改进项进入 backlog 并在下次演练/发布中验证闭环。
- **事件关闭**：受影响指标/SLO 恢复、告警关闭、证据归档、残余风险与遗留 Issue 明确后方可关闭事件；重大事件对外沟通由指定发言人统一发布。

## 7. 密钥、KMS/Vault 与 break-glass 受控接入

### 7.1 证书、密钥与账号权限管理

| 对象 | 轮换/复核周期 | 操作入口与步骤 | 证据与回滚 |
|---|---|---|---|
| Ingress/网关 TLS 证书 | 到期前 30 天预警、到期前完成续期 | §3.1、§3.8、§3.9；cert-manager/网关证书更新后重载并验证证书链 | 证书指纹、配置变更记录、旧证书保留窗口 |
| 企业 IdP 客户端密钥/OIDC Secret | 按企业策略；泄露立即轮换 | Secret 更新（`oidc_client_secret`/K8s Secret）并重启控制面，验证登录/退出与审计 | 登录验证记录、轮换工单；不记录密钥值 |
| 机器身份 API Key 与内部 mTLS 证书 | 默认 180 天强制过期；证书到期前 30 天预警；泄露/到期立即吊销或轮换 | 形态 D 见 §3.8；E/A/B/C 已内置 `internalMtls` 装配（#410，见 §3.9）：更新 `tcgp-data-plane-internal-mtls` 的 `control_plane_api_key`/客户端证书/私钥及 `tcgp-control-plane-internal-mtls` 服务端证书/私钥后滚动重启控制面与数据面；开发态 API Key 管理接口见 §4.10 | 吊销/轮换审计 `auth.api_key.*`、mTLS 验证、旧证书保留窗口 |
| 名单区域 DEK | 按密钥策略；泄露/到期立即轮换 | 门户 `/lists` →「轮换 DEK」或受控接口（§9.4） | 版本递增、旧版本读取窗口、`list.*` 审计 |
| 设备/字段 HMAC 盐 | KMS 密钥策略轮换；使用双写窗口 | §7.3.2 `rebuild-hmac` 双写与索引重建 | 新旧盐配置、`unmapped=0`、审计与校验 |
| Vault/KMS 租户主密钥 | 按组织密钥策略 | Vault Transit 轮换/历史读取；§7.3.1 接入清单 | Vault 审计、fail-closed 验证、轮换记录 |
| Break-glass 校验器 | 事件结束立即更换并禁用开关 | §7.3.3 生成校验器、双人审批、激活、吊销、收尾 | 审批单、P1 告警、操作审计、24h 内复核 |
| 账号与权限 | 每季度复核；离职/转岗当日回收 | 企业 IdP 组映射调整、重新登录验证；禁止共享账号 | 复核记录、回收工单、访问审计 |

- 任何证书/密钥/令牌/口令不得写入仓库、日志、命令历史、工单或截图；仅使用受控 Secret 挂载/企业 KMS/Vault。
- 轮换前确认回滚与旧密钥/证书可用窗口；轮换后按对应 Runbook 验证服务健康、审计与业务主链；失败时恢复上一版本配置并排查，不通过关闭校验绕过。

### 7.2 账号与权限运维

- 最小权限：默认只读，按岗位授予 OPERATOR/AUDITOR/ADMIN；管理员/审计员须完成 MFA（`amr` 含 `mfa`/`otp`/`webauthn`/`hwk`）；ADMIN 组必须独占。
- 用户与组由企业 IdP 管理，平台无用户 CRUD/口令存储（ADR-0011/0014）；`/access` 仅只读展示角色矩阵与 OIDC 组映射。
- 离职/转岗当日回收 IdP 组与相关 Secret；每季度复核账号、API Key、break-glass 状态与审计异常访问；发现共享账号或异常授权立即吊销并按事件管理处置。

### 7.3 外部依赖接入清单与受控操作


- 按选定部署形态（默认 D/E 最小试点，或 A/B/C 高可用/中大规模）的目标生产环境、生产 APM、外部告警通道及目标集群 ServiceMonitor/Prometheus Operator 采集演练仍待目标环境与人工条件就绪；M2-03 已在本地 Compose 验证告警规则、签名 Webhook 失败降级、维护窗口/静默与 trace/日志脱敏，并在本地 k3d 验证 ServiceMonitor 对象模板（§7.2）；按 2026-12-23 M2 重新基线，上述目标环境项已迁至 [M6](milestone-6-issues.md)，并保留在 [M2 清单 §4.2](milestone-2-issues.md#42-m4-08-承接的外部未就绪项不阻塞-m2) 说明，不阻塞 M2 功能与本地代码路径验证；本地单节点 K3s staging 已验证项见 [staging-k3s.md](staging-k3s.md)。
- 生产 IdP、外部 KMS/Vault、对象存储与多区域环境尚未完成实际接入；M2 使用本地标准组件/兼容实现验证适配代码路径，企业生产服务现场接入与目标环境验证归 M6。

#### 7.3.1 外部 KMS/Vault 适配与 break-glass 接入清单（M2-02：Vault Transit 适配器已实现并经本地契约测试）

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
  1. **密钥域现场映射**：企业 Vault 命名空间、租户/区域到 keyID 与 `L3_HMAC_TENANT_KEY_ID` 的映射、权限策略与租户主密钥创建/轮换流程现场确认；HMAC 盐轮换双写窗口与 `rebuild-hmac` 索引重建代码路径已实现并经本地契约/集成测试验证（§7.3.2）；过渡列 contract 清理（G2-15）已形成 `data-plane/migrations-contract/V39__hmac_contract_cleanup.sql` 受控计划并归内部持续轨道，企业 Vault 现场轮换演练按 M6 执行。
  2. **远程认证方式**：当前支持短期令牌文件/环境变量；Vault K8s Auth/AppRole 自动换取短期令牌与轮换由目标环境接入时补充（M6）。
  3. **现场验收证据**：企业 Vault 测试环境完成连接、密钥创建/轮换、历史读取、懒重加密、依赖故障与回滚演练，并保留原始输出与 Secret 扫描结果；在此之前保持矩阵“本地适配器与 HMAC 盐 KDF 已验证、目标环境现场接入待 M6”口径。
- break-glass 应急账号（M2-02 本地代码路径已实现）：每个环境最多 1 个本地应急账号、凭证仅存外部 KMS/Vault/Secret 挂载的 PBKDF2 校验器、双人审批后启用（请求人不可自批）、TTL 上限 24 小时、登录与全部操作强制审计并触发 P1（CRITICAL）告警、支持紧急吊销并即时撤销全部应急会话；本地演练与操作步骤见 §7.3.3。企业 IdP 现场联调、多副本共享状态与离线审批流程归 M6；完成前本地测试账号不得进入生产 profile。

#### 7.3.2 HMAC 盐轮换双写窗口与索引重建操作（M2-02）

> 仅适用于需要轮换租户 HMAC 主密钥盐的受控变更窗口；`identity_pepper` 不参与该流程，`device_id` 保持不变。盐始终只在 KMS 派生并驻留进程内存，不写入数据库、日志或导出。

1. **准备与备份**：在 KMS/Vault 侧完成租户主密钥轮换（Vault Transit `rotate` 生成新版本，或新建租户主密钥 keyID），记录旧/新版本号或 keyID；按 §5.2 对区域库执行备份并确认可恢复；先在 staging 演练。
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

#### 7.3.3 break-glass 应急账号操作（M2-02 本地代码路径）

> 仅用于企业 IdP 不可用或管理员被锁定的受控应急场景。每个环境只允许一个应急账号；凭证明文不落库、不写配置/仓库/日志，服务端只保存外部 Secret/KMS/Vault 挂载的 PBKDF2 校验器。启用时启动断言要求 OIDC 已启用且 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`。

1. **准备凭证校验器**：在受控终端生成 PBKDF2-SHA256 校验器（示例命令写入运行期 Secret 目录，禁止提交仓库）：
   ```bash
   python3 - <<'PY'
   import base64, getpass, hashlib, json, os
   salt = os.urandom(16)
   password = getpass.getpass("break-glass password: ").encode()
   verifier = hashlib.pbkdf2_hmac("sha256", password, salt, 210000, dklen=32)
   with open("/run/secrets/break_glass_credential", "w", encoding="utf-8") as handle:
       json.dump({"accountId": "break-glass", "salt": base64.b64encode(salt).decode(),
                  "verifier": base64.b64encode(verifier).decode(), "iterations": 210000}, handle)
   PY
   chmod 600 /run/secrets/break_glass_credential
   ```
   Kubernetes 形态通过 Secret 只读挂载到 `/run/secrets/break_glass_credential`；Compose 形态 D 将校验器放入 `TCGP_SECRETS_DIR/break_glass_credential` 时，需与其余 secret 文件一致在 `0700` 目录下设为 `0644`，以便非 root 控制面容器读取。
2. **配置启用**：设置 `BREAK_GLASS_ENABLED=true`、`BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS`（逗号分隔 UUID）、`BREAK_GLASS_CREDENTIAL_FILE=/run/secrets/break_glass_credential`；`BREAK_GLASS_SESSION_TTL` 默认/最大 `24h`、`BREAK_GLASS_APPROVAL_TTL` 默认 `1h`。同时保持 `AUTH_OIDC_ENABLED=true` 与 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`；任何不满足组合均启动 fail-closed。
3. **双人审批激活**：由正常 OIDC ADMIN 会话调用（写接口需 `Idempotency-Key` 与 `X-CSRF-Token`）：
   ```bash
   POST /api/v1/auth/break-glass/activations
   Body: {"reason":"IdP outage","changeTicket":"CHG-BG-001"}
   ```
   随后由**两名不同的 ADMIN 审批人**（请求人不可自批）分别调用 `POST /api/v1/auth/break-glass/activations/{activationId}:approve`，请求体可选 `{"note":"confirmed"}`；两名审批通过后状态转为 `ACTIVE`，生效窗口为批准时刻起 `BREAK_GLASS_SESSION_TTL`（≤24h）。待审批超过 `BREAK_GLASS_APPROVAL_TTL` 自动 `EXPIRED`；同一环境存在 `PENDING_APPROVAL`/`ACTIVE` 时再次申请返回 409。
4. **应急登录与使用**：调用 `POST /api/v1/auth/break-glass/login`，请求体 `{"accountId":"break-glass","password":"<临时口令>","regionId":"<可选区域 UUID>"}`；仅在 `ACTIVE` 窗口且口令校验通过时返回 200 并下发 `TCGP_SESSION`（HttpOnly+Secure+SameSite=Lax）与 `TCGP_CSRF` Cookie，响应不包含口令与任何令牌。应急会话活动有效期不超过激活截止时间；登录失败返回通用 `AUTH_401`（审计记录具体原因，不泄露口令）。
5. **强制审计与 P1 告警**：激活申请/审批/吊销/过期、登录成功与失败写 `auth.break-glass.*`；应急会话的每个请求由过滤器写 `break-glass.access`（含方法、路径、状态码与激活 ID，即便 CSRF/越域拒绝也写 `DENY`），并全部通过 `AuditAlertSink` 发出 `severity=CRITICAL`（P1）告警（`BREAK_GLASS_REQUESTED/APPROVED/ACTIVATED/REVOKED/EXPIRED/LOGIN/LOGIN_DENIED/ACCESS/ACCESS_DENIED/...`）；生产日志告警可接入外部通道（M6）。
6. **紧急吊销与收尾**：调用 `POST /api/v1/auth/break-glass/activations/{activationId}:revoke`（ADMIN，请求体可选 `{"reason":"compromised"}`），状态变为 `REVOKED` 并立即撤销该激活窗口的全部应急会话；后续用旧 Cookie 或再次登录均返回 401。也可调用 `GET /api/v1/auth/break-glass/status` 查询当前/最近状态。事件结束后应更换外部 Secret 中的校验器并禁用 `BREAK_GLASS_ENABLED` 滚动重启。
7. **本地演练与边界**：`BreakGlassIntegrationTest` 使用本地标准 OIDC 测试 IdP 验证双人审批、自批拒绝、24h TTL/过期、错误口令拒绝、伪造身份头防护、每次操作审计与 P1 告警、吊销即时失效及响应不含口令/令牌；`BreakGlassServiceTest` 覆盖 TTL 过期与吊销单元逻辑。当前激活/会话状态与 OIDC 会话同为进程内存储，多副本共享状态与离线双人审批流程归 M6，不在 M2 宣称现场生产就绪。

### 7.4 目标环境边界

- 区域断网 72 小时自治与恢复后 5 分钟对账在本地确定性演练通过（[dev-verification-records.md](dev-verification-records.md) §4.3），目标环境 72 小时现场演练、真实中心-区域网络与生产 SLA 验收归 M6。
- 告警当前由值班人员人工创建/更新 Issue；自动建 Issue 不是当前能力。
- 真实企业 OIDC 与外部 Vault/KMS 需要目标环境现场配置/联调/演练（M6）；完成前只能使用明确隔离的本地开发桩/fake KMS，不得宣称生产接入完成。

## 8. 日常巡检与预防性维护

### 8.1 巡检总表

| 频率 | 检查项 | 关键命令/入口 | 阈值/期望 | 责任与输出 |
|---|---|---|---|---|
| 每日 | 健康检查（控制面/数据面/门户/网关） | §2.2 对应形态命令 | 均 HTTP 200；`status=UP`；`/healthz` 返回 `ok` | 值班/自动巡检报告 |
| 每日 | 证书到期 | `GET /api/v1/inspections/latest` 的 `certificate` 项；本地可 `openssl x509 -noout -enddate -in <cert>` | 过期或剩余 ≤7 天 FAIL；≤预警窗口 WARN | 巡检报告 + 工单 |
| 每日 | 磁盘水位 | `df -h`（宿主/持久卷）；巡检 `disk` 项 | 默认 ≥80% WARN、≥90% FAIL（按配置） | 巡检报告 + 扩容/清理 |
| 每日 | Kafka/Outbox/死信/告警积压 | 巡检 `backlog` 项；`/api/v1/ingest/stats`、`/api/v1/detection/stats`、`/api/v1/enforcement/stats`、SQL 查询 §11.4 | 未发布 outbox/死信/待发告警持续为 0；超阈值告警 | 巡检报告 + 建单 |
| 每日 | 对账差异与自治状态 | 巡检 `reconcile` 项；`/autonomy` 或 `autonomy/status` | `inSync=true`；OFFLINE/连续失败 ≥3 FAIL；差异 WARN | 巡检报告 + 对账处置 |
| 每日 | 审计链校验 | `GET /api/v1/audit:verify` | `valid=true`；链域/序号连续；异常立即按 RB-OPS-10 | 审计/值班 |
| 每日 | 备份结果 | `INSPECTION_BACKUP_DIR` 巡检项；`ls -l` 最近备份目录与 `checksums.sha256` | 最近备份年龄 ≤36h（默认）且校验可读 | 巡检报告 + 备份记录 |
| 每周 | 告警噪声、容量趋势、慢查询、ES/存储健康、未关闭故障、权限异常 | Prometheus/Grafana、数据库慢查询/统计、`/audit`、告警列表 | 趋势不劣化、无未关闭 P1/P2 超期 | 周报 + 改进项 |
| 每月 | 补丁与漏洞、密钥轮换、备份恢复抽样、SLO 与错误预算 | 漏洞扫描/Dependabot、§7.1、§5.3/§5.4、`/api/v1/slos` | 高危漏洞 7 天内处置；备份恢复抽样通过；SLO 预算受控 | 月报 + 漏洞 SLA 记录 |
| 每季度 | 灾备演练、回滚演练、权限复核、容量复核、Runbook 有效性 | §12 演练脚本/变更单；§7.2 | 演练通过率 100%；权限无异常；容量余量满足 | 演练/复核记录（附录 E） |
| 每半年 | 全链路压测、混沌演练、供应链与镜像签名审计 | `perf-baseline.sh`/`perf-m3-baseline.sh`/`chaos-m3-drill.sh`、`verify-release.sh`、SBOM/签名检查 | 达到既定门槛与边界说明；无未处理高危 | 压测/混沌/供应链证据 |

巡检必须自动生成报告并留痕；异常项必须建单、定责、限期关闭；禁止用手工口头确认替代记录；生产目标环境演练与容量验收归 M6。

### 8.2 证书、密钥与账号权限巡检步骤

```bash
# 1) 自动巡检报告（按数据面内部端口部署形态访问，带租户/区域上下文）
curl -fsS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  "$DATA_URL/api/v1/inspections/latest" | jq .
# 立即重新生成当日报告（ADMIN/OPERATOR）
curl -fsS -X POST -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' \
  "$DATA_URL/api/v1/inspections:run" | jq .
```

- 证书：检查巡检报告 `certificate` 状态与到期时间；接近到期按 §7.1 续期/替换并记录指纹与验证结果；本地/受控环境可用 `openssl x509 -noout -subject -enddate -fingerprint -sha256 -in <cert>`（只读取公钥证书，不输出私钥）。
- 密钥与账号：核对 §7.1 表中到期项、API Key 180 天有效期、DEK/ HMAC 盐轮换记录与 break-glass 状态；检查 `/audit` 中异常登录/失败/越权 DENY；每季度完成权限复核并留痕。
- 积压/对账：按 §11.4 与 §4.3 检查；备份目录权限 `0700`、备份产物 `secrets_included=false`、不得与 Secret 混放。

### 8.3 巡检报告与异常闭环

- 巡检报告持久化：`INSPECTION_REPORT_DIR/inspection-<YYYY-MM-DD>.json` 与 `latest.json`（原子替换、权限 `0640`），写审计 `inspection.report.generated`；报告/审计失败仅记录错误日志不阻断服务，审计失败时不落盘报告。
- 异常闭环：报告出现 `FAIL`/`WARN` 时创建或更新 Issue（`p:0`/`p:1`），在巡检记录中写明项、阈值、证据路径、责任人与关闭期限；下一周期复核直至关闭。
- 巡检记录模板见附录 B.2；巡检制度与职责见 §9.5；目标环境备份/演练巡检归 M6。

## 9. 运维管理流程

### 9.1 角色职责与交接

| 角色 | 主要职责 | 关键约束 |
|---|---|---|
| 运维/值班负责人 | 值守、告警响应、巡检、变更窗口与升级沟通 | 执行 §6.1；P1 5 分钟内响应并同步值班主管；不得静默 P0/P1 |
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
- 备份与恢复操作按 §5.2–§5.4 执行；演练步骤与证据见 [disaster-recovery.md](disaster-recovery.md)、[recovery-drill.md](recovery-drill.md)；演练必须记录实际 RPO/RTO、失败点与改进项，未达标不得关闭。
- 目标环境主备切换/72 小时断网等生产演练归 M6-06；开发态/本地演练不得作为生产 SLA 证明。

### 9.4 证书、密钥与账号权限轮换集中清单

- 统一清单与步骤见 §7.1；轮换/复核必须留痕，密钥/证书不得写入仓库、日志、工单或截图；轮换前后核对服务健康、审计与回滚窗口。
- 账号权限每季度复核、离职/转岗当日回收；break-glass 事后 24 小时内复核并更换校验器。

### 9.5 日常巡检制度

- 按 §8.1 的日/周/月/季/半年巡检表执行；巡检必须自动生成报告并留痕，异常项建单、定责、限期关闭。
- 巡检报告入口与异常闭环见 §2.4、§8.3；本地/开发演练与目标环境生产巡检区分，不互相替代。

### 9.6 事件与问题管理

- 告警分级响应：P1 5 分钟内响应并升级值班主管；P2 15 分钟；P3 1 小时；P4 次日；P1 立即启动应急流程，每 30 分钟同步进展。
- 先止损后定位：优先摘流、回滚、降级、关闭自动处置或急停，避免扩大影响；所有操作按 Runbook 逐项留痕。
- 24 小时内完成初步复盘；5 个工作日内完成无责复盘（时间线、根因、影响、处置、改进项与责任人）；改进项进入 backlog 并在下次演练/发布验证闭环。
- 证据保留：告警 ID、traceId、日志片段、变更单/审批记录、命令输出与关键截图；截图与日志必须脱敏，禁止写入 L3 明文/密钥。

### 9.7 Runbook 索引与模板说明

- 每条告警必须关联 Runbook；无 Runbook 的告警不得上线（STD-OPS-001 §10）。索引见附录 A，详细步骤见 §10，模板字段对齐 STD-OPS-001 附录 A：`Runbook ID/关联告警/影响/判断/止损/恢复/升级/证据/演练`。
- 新告警上线前必须同步补充附录 A 对应行与 §10 详细步骤及演练记录；最近演练日期与结果不得为空，目标环境未演练须明确标注“归 M6”。

### 9.8 培训、演练与度量

- STD-DOC-001 §11 要求面向用户与运维的文档配套培训或演练；本手册与 [docs/user-manual.md](user-manual.md) 的评审、培训与演练记录统一登记在附录 E。
- 运维手册可执行演练通过率目标 100%（STD-DOC-001 §12）；未通过项必须记录原因与整改闭环。
- 文档版本变更必须同步修订记录、README 文档入口与门户帮助链接；历史章节编号保持兼容（附录 F）。

### 9.9 前端质量与发布门禁（2026-12-27 审查整改）


- 技术栈：React 19 + TypeScript 5 + Ant Design 6 + Vite 8（ADR-0017）；依赖精确版本并由 `pnpm-lock.yaml` 锁定。
- 本地/CI 必跑：`cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build && pnpm size:check && pnpm audit --prod --audit-level high`。`pnpm size:check` 校验首屏预加载 JS+CSS gzip ≤300KB、单路由 chunk ≤150KB 且相对基线回退不超过 10%。
- 单测与 E2E 不得出现 `[antd:` 废弃 API 告警与 console error；`pnpm test:e2e:states -- --workers=2` 覆盖全部业务页面五态、WCAG 2.2 AA axe、200% 缩放代理（640×360）无横向滚动、键盘跳转/焦点可见/reduced-motion、权限/安全/运营场景及错误边界故障注入。
- 视觉回归：`pnpm test:e2e:visual`（基线位于 `tests/web/visual/visual.spec.ts-snapshots/`）；跨浏览器矩阵：`pnpm test:e2e:matrix`（Chromium/Firefox/WebKit）。夜间工作流 `.github/workflows/frontend-nightly.yml` 自动执行视觉回归、浏览器矩阵、依赖审计与包体预算；发布流水线 `publish-frontend` 在打包前强制重跑 lint/typecheck/test/audit/build/size:check。
- 前端 Nginx 模板统一设置 `Strict-Transport-Security`、`X-Content-Type-Options`、`X-Frame-Options`、`Referrer-Policy`、`Permissions-Policy`、`Cross-Origin-Opener-Policy`、`Cross-Origin-Resource-Policy`、`Reporting-Endpoints` 与带 `report-to`/`report-uri` 的 CSP（`/csp-report` 接收 POST 返回 204）；生产构建不发布 source map（`vite.config.ts` 显式 `sourcemap: false`）。
- 轻量 RUM 与链路追踪：BFF 出站请求注入 `X-Trace-Id` 与 W3C `traceparent`；RUM 仅采集脱敏后的页面路径模板、API 路径模板、状态码、耗时、错误名称/脱敏摘要、租户/区域 ID 与 traceId，不采集 L3 明文/请求体/堆栈；通过 `VITE_RUM_ENDPOINT` 配置上报地址（`navigator.sendBeacon`），未配置时仅保留内存缓冲。

## 10. 告警 Runbook 详细操作（RB-OPS-01～RB-OPS-12）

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
  1. 暂停非紧急发布/变更，确认是否与最近发布相关；是则按 §4 回滚到上一不可变 digest/Helm revision。
  2. 数据库异常时保护现场并检查连接/容量，按 §11.3 处置；不得在未备份时重建数据。
  3. 若门户仍可部分访问且存在误处置风险，按 §4.4 启用只读/急停；必要时摘流。
- **恢复**：修复依赖/配置/实例后重启或滚动恢复控制面；确认健康端点 `UP`、数据库连接恢复、登录/BFF 与关键接口正常；等待同步/对账收敛。
- **验证**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/health" | jq .
  curl -fsS "$CONTROL_URL/api/v1/audit:verify" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' | jq '{valid}'
  curl -fsS "$WEB_URL/healthz"
  ```
  核对门户登录、`/overview`、`/audit` 与最近发布 smoke；确认异常期间审计/告警恢复。
- **升级**：P1 立即通知值班主管；15 分钟未止血升级二级，30 分钟未恢复上报三级（§6.1）。
- **证据**：容器/Pod 状态、健康响应、日志摘要、traceId、最近发布 run/变更单、回滚前后 digest。
- **相关章节与演练**：§2、§3、§4、§5.1、§11.2；演练记录见附录 E（本地健康检查与生产 M6）。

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
  1. 若存在异常自动处置或批量风险，按 §4.4 急停/只读/摘流；
  2. 保留现场日志与指标，禁止重置消费位点或直接改库；
  3. 检查依赖并恢复 Vault/Kafka/数据库/配置后重启数据面；必要时回退最近变更版本（规则/策略/配置按 §4.1/§4.5）。
- **恢复**：确认数据面健康、采集/检测/处置计数恢复，Outbox 积压逐步消化，区域对账状态同步（§4.3）。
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
- **相关章节与演练**：§2、§4、§5.1、§11.2、§12；本地只读健康核对见附录 E，生产归 M6。

### RB-OPS-03 API 可用性下降（ApiAvailabilityDegraded/Critical）

- **关联告警与级别**：`ApiAvailabilityDegraded`/`ApiAvailabilityCritical`；warning/critical（P2/P1）。
- **影响**：门户与 API 请求错误率/延迟升高，影响运营与审计操作。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/health" || true
  # 查看 Prometheus up{job=...}、http_server_requests_seconds 错误率与 P95、网关/代理 5xx/499/504
  ```
  检查 5 分钟可用性（<99.9% warning / <99.5% critical）、错误码分布（401/403 鉴权、429 限流、5xx/504 超时）、最近发布、数据库连接池、线程池与 CPU/内存。
- **止损**：若与最近发布相关按 §4 回滚；先摘除异常区域/实例或限流保护下游；数据库/连接池异常按 §11.3；若需暂停写入按 §4.4 只读。
- **恢复**：修复实例/配置/依赖后确认错误率与延迟回落；检查 SLO 刷新与业务主链。
- **验证**：健康端点 200、核心页面（`/overview`、`/alerts`、`/audit`）可用、错误率恢复、SLO 评估刷新（RB-OPS-07）、审计链校验通过。
- **升级**：持续 15 分钟未止血按 P1 升级值班主管/二级。
- **证据**：错误率/延迟监控截图或导出、5xx 日志摘要、traceId、最近发布记录。
- **相关章节与演练**：§2.3、§4、§5.1、§11.5；演练归 M6 外部监控接入。

### RB-OPS-04 检测时延超标（DetectionLatencyP95Warning/Critical）

- **关联告警与级别**：`DetectionLatencyP95Warning`/`DetectionLatencyP95Critical`；warning/critical（P2/P1）。
- **影响**：检测结果输出延迟，影响处置时效与 SLO。
- **判断**：
  ```bash
  curl -fsS "$DATA_URL/api/v1/metrics" | jq '.detection_latency, .throughput'
  curl -fsS "$DATA_URL/api/v1/detection/stats" | jq .
  ```
  核对检测 P95（>5s warning / >10s critical）、规则复杂度/最近规则发布、CPU/内存/GC、PostgreSQL/Outbox 写入与 Kafka 投递延迟、突发流量。
- **止损**：回滚最近规则变更（§4.1/§4.5）；暂停高成本/新增规则或按 §4.4 摘流/只读保护；扩容数据面/数据库资源（按部署形态与变更流程）。
- **恢复**：延迟回落到预算内；Outbox 积压消化；确认检测结果无丢失、处置未因延迟误触发。
- **验证**：指标 P95 恢复、抽样事件时间→结果时延正常、告警恢复、SLO 评估更新。
- **升级**：持续 30 分钟或伴随处置失败/积压上升升级二级。
- **证据**：延迟指标与吞吐、规则版本/回滚审计、数据面日志/资源曲线。
- **相关章节与演练**：§2.3、§4.1、§5.1、§11.4；生产目标环境性能验收归 M6。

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
  1. 若存在批量误阻断风险，立即按 §4.4 急停/只读，停止自动处置；
  2. 触发补偿回滚/按 §4.7 应急名单撤销（如适用）；禁止重复下发同一 `command_id`；
  3. 保留失败命令、回读结果与设备/适配器日志。
- **恢复**：修复设备连通性/适配器/策略后按审批重新执行或补偿；确认回读一致与终态审计。
- **验证**：成功率恢复 ≥目标、无悬挂命令、告警恢复；抽查动作状态与回读结果、审计链有效。
- **升级**：批量误阻断/核心区域受影响立即升级三级；持续 15 分钟未恢复按 P1 升级。
- **证据**：动作列表与命令 ID、回读结果、设备日志、策略/规则版本、审计记录。
- **相关章节与演练**：§4.4、§4.7、§5.1、§10 RB-OPS-12；M6 目标环境联调。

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
  3. 如差异涉及冲突，保留差异 CSV/审计证据，按 §4.3 处理。
- **恢复**：链路恢复后等待/触发对账（`POST /api/v1/regions/{regionId}/autonomy/reconcile` 或数据面 `POST /api/v1/autonomy/reconcile`，需权限）；自动追平缺失/落后差异；冲突项人工确认；缓冲事件幂等补传。
- **验证**：区域状态回归非 OFFLINE、`inSync=true`/差异清零、连续失败计数归零；规则/策略/配置 ACK 与审计链有效；补传事件无重复/丢失。
- **升级**：30 分钟未收敛升级二级；P1 或数据主权/跨域审计受影响立即升级三级。
- **证据**：自治状态与差异导出、同步版本/ACK、网络/日志、审计链校验结果。
- **相关章节与演练**：§4.3、§5.1、§12；本地 72h 确定性演练见 dev 记录，生产 72h 现场演练归 M6。

### RB-OPS-07 SLO 燃烧与发布冻结（Slo*FastBurn/SlowBurn/BudgetExhausted）

- **关联告警与级别**：`Slo*FastBurn`/`Slo*SlowBurn`/`Slo*BudgetExhausted`；critical/warning（P1/P2）。
- **影响**：错误预算快速燃烧或耗尽，非紧急发布被冻结，系统可靠性下降。
- **判断**：
  ```bash
  curl -fsS "$CONTROL_URL/api/v1/slos" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' | jq .
  curl -fsS "$CONTROL_URL/api/v1/release-freeze" -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' | jq .
  ```
  核对燃烧率（1h/5m >14.4、6h/30m >6、3d/6h >1）或 30d 达标比例低于目标；定位影响指标（检测时延、处置成功率、API 可用性、区域同步）。
- **止损**：暂停非紧急发布/变更；优先恢复可靠性（回滚最近变更/扩缩容/修复依赖/按 §4.4 急停或摘流）；检查是否由错误发布或过载导致。
- **恢复**：修复根因并观察指标恢复；`POST /api/v1/slos:evaluate`（ADMIN）刷新评估；预算恢复按 10% 滞回自动解除冻结或由 ADMIN 按受控流程手动解除（`POST /api/v1/release-freeze`，填写原因与变更单，写审计）。
- **验证**：SLO 看板/评估恢复、燃烧率下降、冻结状态符合预期、告警恢复；相关修复变更已留痕。
- **升级**：预算耗尽/发布冻结影响重大发布时通知发布负责人；持续燃烧升级值班主管/二级。
- **证据**：SLO 看板/评估输出、错误预算、发布冻结记录与审批、回滚/修复记录。
- **相关章节与演练**：§5.1、§4、§3；目标环境 APM/SLO 校准归 M6-04。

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
- **止损**：扩容消费者或限流上游（按变更流程）；修复 Kafka/数据库/下游；保留死信与位点证据，**禁止直接重置位点**；必要时按 §4.4 摘流减少新增事件。
- **恢复**：Kafka/下游恢复后 Outbox 积压逐步消化；死信经受控接口/流程重放（`/api/v1/ingest/dead-letters` 内部受控端点，保留 `event_id` 幂等，重放写审计），确认无重复处置/审计。
- **验证**：未发布 outbox 归零、死信归零/已分类、消费位点推进、检测/处置计数恢复、审计链有效。
- **升级**：积压持续增长或影响处置/合规时升级二级；15 分钟未止血按 P1。
- **证据**：位点与积压指标、死信 ID/重放审计、Kafka/数据库日志、traceId。
- **相关章节与演练**：§2.3、§5.1、§11.4；本地故障注入/混沌演练见 dev 记录，生产归 M6。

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
  - 证书：按 §7.1 续期/替换并重载，验证证书链与服务；禁止关闭 TLS 校验。
  - 磁盘：清理可安全清理的日志/临时产物或扩容；保留现场与审计数据，禁止删除审计/未归档数据。
  - 备份：排查备份任务/存储权限/空间；按 §5.2–§5.4 重跑备份并校验；不要用未知备份覆盖。
- **恢复**：巡检项恢复正常；证书有效、容量余量恢复、备份可读/校验通过；必要时按 §5.3/§5.4 恢复演练验证。
- **验证**：`inspection/latest` 对应项 PASS/WARN 解除；健康/TLS 与主链 smoke；备份 `sha256sum -c`/`manifest.txt`（`secrets_included=false`）确认。
- **升级**：证书过期/备份不可恢复/磁盘 ≥90% P1 立即升级；持续容量不足升级二级。
- **证据**：巡检报告、`df`/容量曲线、证书指纹与到期时间、备份日志/校验和、恢复耗时。
- **相关章节与演练**：§5.2–§5.4、§7.1、§8；目标环境证书/备份验收归 M6。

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
  2. 若涉及安全/数据主权立即上报三级与安全审计，隔离可疑访问（必要时按 §4.4 只读/急停）；
  3. 保留校验输出、链域/序号、对象键/校验和、时间线与 traceId。
- **恢复**：按安全/审计与开发负责人评估后执行修复/重建（依据 [system-design.md](design/system-design.md) 审计链设计、[compliance-baseline.md](compliance-baseline.md) 与事件流程）；WORM/对象存储恢复后重试归档/锚定；完成后重新校验链连续与锚点一致。
- **验证**：`audit:verify` 与 `audit:archives:verify` 返回有效；新审计记录正常落链；删除证明/保留策略合规；事件记录与改进项归档。
- **升级**：立即升级值班主管、安全与三级（P1）；必要时启动合规/安全事件流程。
- **证据**：链校验/归档校验输出、链域与序号、封存证据、恢复操作审计、事件报告。
- **相关章节与演练**：§4.2、§5.1、§11.8；审计归档开发态见 dev 记录 §4.7；目标环境 WORM 验收归 M6。

### RB-OPS-11 通知失败与规则/策略/配置同步失败

- **关联告警与级别**：`NOTIFICATION_FAILED`、`RULE_COMPILE_FAILED`/`POLICY_SYNC_REJECTED`/`CONFIG_SYNC_REJECTED` 等同步校验失败告警；warning（P2），连续失败/影响业务升级。
- **影响**：通知未送达或期望状态未生效，可能影响告警响应与策略执行。
- **判断**：
  - 门户 `/alerts` 查看告警详情、事件时间线（通知状态）与投递失败原因；检查外部通道/Secret/网络/签名；检查告警通知配置（`ALERT_WEBHOOK_URL`/SMTP/IM/Secret 文件）与维护窗口/抑制规则。
  - 规则/策略/配置：查看 `/rules`（规则发布/期望状态/差异）、`/policies`（策略区域对账）、`/configs`（配置版本/区域状态）；接口 `GET /api/v1/rules:diff`、`GET /api/v1/rules:desired-state`、`GET /api/v1/rules:releases`；检查校验错误、生效窗口与区域 ACK。
- **止损**：
  - 通知：检查通道可达性/密钥/签名与时间窗，保留旧配置；必要时切换备用通道（仅受控渠道），不要为绕过故障关闭通知或审计。
  - 规则/策略/配置：回退最近变更版本（§4.1/§4.5），修复 DSL/校验/绑定/凭据内容问题后重新校验发布；保留旧版本与差异证据。
- **恢复**：修复外部通道/配置/版本后重新同步并确认区域 ACK/校验通过；对延迟/失败通知按受控方式补发摘要（不含 L3 明文）；确认告警状态与审计。
- **验证**：`/alerts` 无新失败告警、投递/同步成功；`rules:diff` 一致、策略/配置区域对账一致；审计写入正确；通知测试/演练通过。
- **升级**：P2 30 分钟未恢复升级二级；若涉及阻断类规则未生效/批量配置错误升级 P1。
- **证据**：告警事件/投递日志、同步版本/ACK、回滚审计、外部通道配置（不含密钥）。
- **相关章节与演练**：§4.1、§4.5、§5.1；本地通知降级演练 `scripts/release/observability-drill.sh`；生产外部通道归 M6。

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
  1. 自动处置失控：按 §4.4 确认/启用急停或只读/摘流，保留检测结果与审计；
  2. 模型漂移/异常：按 §4.6 回滚模型版本（或确认自动回滚），模型异常默认只告警不自动阻断；
  3. 安全事件/break-glass：按 §7.3.3 立即吊销异常激活、撤销会话、隔离相关账号/密钥；保留全部操作审计并触发安全事件流程；必要时按 §4.7 撤销误拉黑名单。
- **恢复**：确认根因消除、误阻断范围恢复、模型/规则/策略版本稳定、应急状态解除并留审批/原因；break-glass 事件结束更换校验器并禁用开关；按 §6.2 完成复盘。
- **验证**：`/runtime` 状态恢复、处置/检测/策略正常；模型路由/版本正确；审计链完整且 `break-glass.access`/应急审计可查；无遗留悬挂动作/告警。
- **升级**：立即升级值班主管、安全与三级；涉及数据泄露/批量误阻断/审计不可用按最高优先级处理。
- **证据**：审批/复核记录、应急操作审计、模型/规则版本、告警与告警事件、24h 内复核记录。
- **相关章节与演练**：§4.4、§4.6、§7.3.3、§5.1；break-glass/应急本地演练见 dev 记录；生产现场流程归 M6。

## 11. 常见故障处置

### 11.1 快速诊断矩阵

| 现象 | 首查 | 处置 | 关联 Runbook |
|---|---|---|---|
| 中心不可达/门户无法登录 | 控制面健康、数据库、OIDC/IdP、网关 | 按 §11.2/§11.5；IdP 故障走 break-glass；必要时只读/急停 | RB-OPS-01、RB-OPS-12 |
| 区域离线/数据不更新 | 数据面健康、网络、自治状态、对账差异 | 区域本地闭环，恢复链路后对账/冲突确认 | RB-OPS-06 |
| Kafka/Outbox 积压 | 消费位点、分区倾斜、下游时延、死信 | 扩容消费者/限流上游/修复下游；禁止直接重置位点 | RB-OPS-08 |
| 处置不生效/批量失败 | 回读结果、设备可达性、适配器日志、策略/审批 | 急停/补偿回滚/批量撤销，禁止重复下发同一 `command_id` | RB-OPS-05、RB-OPS-12 |
| 检测延迟/P95 超标 | 指标、规则复杂度、资源、积压 | 回滚规则、降载/扩容、摘流保护 | RB-OPS-04 |
| 审计链异常 | `audit:verify`、归档/WORM、锚点 | 冻结写入、保留现场、安全升级、按规范修复 | RB-OPS-10 |
| 证书/磁盘/备份异常 | 巡检报告、`df`、证书到期、备份校验 | 续期/替换、清理或扩容、重做备份并校验 | RB-OPS-09 |
| 发布冻结 | `release-freeze`、SLO 评估 | 暂停非紧急发布，修复可靠性，按滞回/管理员解除 | RB-OPS-07 |
| 通知/同步校验失败 | 告警时间线、投递/同步日志、规则/策略/配置差异 | 修复通道/回滚版本/重新校验发布 | RB-OPS-11 |

### 11.2 控制面/数据面启动失败

1. 查看容器/Pod 状态与启动日志，确认是配置校验失败、依赖不可达（PostgreSQL/Kafka/Vault/OIDC/证书文件）还是迁移失败；不要反复重启掩盖错误。
2. 检查必填 Secret/文件挂载存在且权限可读（Compose Secret 文件 `0644`、目录 `0700`；K8s Secret 只读挂载）；检查生产 profile 未误开 demo/测试头/fake KMS。
3. 数据库迁移：确认迁移 Job 成功、迁移数符合预期；`bash scripts/release/test-migrations.sh` 可在本地验证，不要手工改 schema history 或重复执行破坏性 SQL。
4. 配置变更回滚：恢复上一版本 env/values/Secret 后重启；记录原因与变更单；确认健康端点 `UP` 后继续验证主链。

### 11.3 数据库连接与迁移失败

- 症状：健康检查 UP 但业务 5xx、日志 `connection refused`/`too many connections`/迁移锁等待/认证失败。
- 排查：容器/Pod 状态（`docker compose ps`/`kubectl get pods`）、数据库日志与连接数、磁盘空间、连接池配置、DSN/用户名口令 Secret 是否变化；禁止把明文连接串写入日志或工单。
- 处置：恢复数据库/网络/资源；释放异常连接（按受控数据库操作）；确认迁移成功与幂等；需要恢复时按 §5.2–§5.4 使用备份，先校验再恢复，禁止直接覆盖生产实例。
- 验证：健康端点、关键 API/BFF、迁移历史与 RLS/审计链校验；记录耗时与证据。

### 11.4 Kafka/Outbox/死信排查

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

### 11.5 门户、认证与 OIDC 异常

- 门户 502/504：检查网关/Ingress、frontend 容器/Pod、控制面上游健康与代理超时；检查 `frontend` 依赖控制面 healthy 的顺序配置（§3.8）。
- 401/会话过期：检查浏览器时间/IdP 会话、Cookie Secure/SameSite、可信域；OIDC 未启用或 IdP 故障时按登录页提示，不降级测试身份；若 IdP 长时间不可用，按 §7.3.3 走 break-glass 并通知安全。
- 403/越域：确认当前角色、租户/区域范围与 IdP 组映射；跨区域 DENY 会写审计，不要尝试绕过；必要时由 IdP 管理员调整组后重新登录。
- 页面功能 404：检查数据面功能开关（名单/自治/数据源/审计归档等，§3.8）与部署版本；非浏览器/自动化测试覆盖层配置不得用于生产。
- 断线/实时状态降级：SSE 断线会自动重连并降级轮询；检查网关/代理缓冲与超时；持续异常转运维按 RB-OPS-01/§2。
- 验证：登录/退出、会话刷新、关键页面与 `/api/v1/auth/session` 正常；异常拒绝与访问写审计；不要泄露 cookie/令牌。

### 11.6 证书、网关与 TLS

- 检查证书链与到期时间（`openssl x509 -noout -subject -enddate -fingerprint -sha256 -in <cert>`），确认域名/SAN 与访问域名一致；本地自签仅测试可使用 `-k`，生产用 `--cacert`/系统信任链。
- 网关 Nginx/Ingress 配置变更走 PR/变更单并灰度；重启/重载后验证 HTTP→HTTPS 跳转、健康端点与 `/api` 转发；如证书更新失败，恢复上一版证书/Secret 并排查 ACME/ClusterIssuer 或手工证书。
- 检查安全头/CSP 与前端构建（发布流水线自带）；不要为排查关闭 TLS/mTLS 校验。

### 11.7 备份与恢复失败

- 校验备份：目录包含 `tcgp_control.dump`、`tcgp_data.dump`、`checksums.sha256`、`manifest.txt`（`secrets_included=false`）；`sha256sum -c checksums.sha256` 通过；篡改/缺失不得恢复。
- 恢复前：确认变更窗口、停止写入/缩容，记录当前 digest/迁移版本/备份时间点；恢复先到隔离实例验证再切换；禁止直接覆盖生产实例。
- 恢复后：按 §5.3/§5.4 启动并验证健康、TLS、主链 smoke、RLS/审计链与迁移幂等；记录 RTO/RPO 与失败点；恢复异常保留现场并按 §5.2 回滚/重试。

### 11.8 审计/合规异常

- 链校验失败、锚点/归档/删除证明异常、导出失败/签名异常：按 RB-OPS-10 冻结相关写入并保留现场，禁止修改/删除审计数据；检查对象存储/WORM 权限、磁盘与归档任务。
- 审计查询/导出权限问题：确认 `audit:read`/`audit:export`/`audit:archive` 权限与审批编号/用途；导出写审计并带水印/HMAC 签名，导出文件按敏感级别保管。
- 合规留存/删除：到期删除必须按审批流程执行并生成不可变删除证明；未完成不得手工清理归档/热数据。

## 12. 演练场景与验收标准

| 演练 | 频率 | 执行方式 | 验收标准/证据 |
|---|---|---|---|
| 本地健康与巡检演练 | 每月/版本变更后 | §2.2 命令 + `GET /api/v1/inspections/latest` | 健康端点 200、容器/Pod 正常、巡检报告生成且项状态符合阈值；记录环境/日期/命令输出（附录 E） |
| 恢复演练（本地真实主链） | 每季度/重大变更 | `bash scripts/release/recovery-drill.sh` | 迁移幂等、主链、重启/命令/DLQ/审计演练全部 PASS；原始日志与数据库快照归档 |
| 灾备演练（开发态） | 每季度 | `bash scripts/release/disaster-recovery-drill.sh` | 备份-恢复、控制面重启、Kafka/Redis 恢复通过；如实记录 RPO/RTO 与单机边界（归 M6 达标验收） |
| 可观测/告警演练 | 每季度 | `bash scripts/release/observability-drill.sh` | Prometheus/Alertmanager、签名 Webhook 降级、维护窗口延迟通知、死信告警、trace 脱敏通过 |
| 混沌演练（开发态） | 每半年 | `bash scripts/release/chaos-m3-drill.sh` | 断网/中心不可达、Kafka、PostgreSQL、对象存储故障场景 PASS；边界按报告 |
| 性能基线（本地） | 每半年/版本变更 | `perf-baseline.sh`、`perf-m3-baseline.sh` | 按门槛报告 P50/P95/P99、积压与资源；不替代目标环境 24h/50k EPS/容量验收 |
| 回滚演练 | 每季度 | 选 staging/隔离环境执行 §4 回滚并记录 | 回滚到上一 digest/版本成功，健康与主链恢复，耗时 ≤30 分钟（目标环境）；审计/证据完整 |
| break-glass/急停演练 | 每半年/人员变更 | 按 §7.3.3、§4.4 在隔离环境走审批/激活/吊销/解除 | 双人审批/自批拒绝/TTL/即时吊销/P1 审计有效；急停 10 秒内生效、审计完整 |
| 区域断网演练 | M6 目标环境现场（≥72h）；本地确定性验证按 dev 记录 | 断开中心-区域链路，区域本地运行；恢复后对账 | 区域 72h 自治、恢复后 ≤5 分钟对账、连续失败升级告警；现场证据归档（M6） |

- 演练记录必须包含日期、环境/形态、参与角色、范围、实际结果、失败点与改进项（附录 E）；未通过项必须建 Issue 并整改复验。
- 不得将本地/替身/短时演练结果标注为目标生产环境验收通过；目标环境演练按 [milestone-6-issues.md](milestone-6-issues.md) 执行。

## 附录 A 告警 Runbook 索引（STD-OPS-001 附录 A 模板）

> 每条告警对应 Runbook ID；详细操作见 §10 对应小节。最近演练列记录本地只读健康检查/桌面推演；“归 M6”表示尚未在目标生产环境演练。

| Runbook ID | 关联告警 | 级别 | 影响摘要 | 详细操作 | 最近演练日期与结果 |
|---|---|---|---|---|---|
| RB-OPS-01 | `ControlPlaneDown`、控制面健康失败 | P1 | 门户、鉴权、BFF 与配置下发不可用 | [§10 RB-OPS-01](#rb-ops-01-控制面不可用controlplanedown) | 2026-12-27 本地健康检查通过（附录 E）；生产归 M6 |
| RB-OPS-02 | `DataPlaneDown`、数据面检测/处置异常 | P1 | 区域采集、检测与处置中断 | [§10 RB-OPS-02](#rb-ops-02-数据面不可用dataplanedown) | 2026-12-27 本地容器运行/健康检查通过（附录 E）；生产归 M6 |
| RB-OPS-03 | `ApiAvailabilityDegraded` / `ApiAvailabilityCritical` | P2/P1 | 控制面 API 可用性下降 | [§10 RB-OPS-03](#rb-ops-03-api-可用性下降apiavailabilitydegradedcritical) | 2026-12-27 本地健康端点 200（附录 E）；生产归 M6 |
| RB-OPS-04 | `DetectionLatencyP95Warning` / `Critical` | P2/P1 | 检测延迟超标 | [§10 RB-OPS-04](#rb-ops-04-检测时延超标detectionlatencyp95warningcritical) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-05 | `EnforcementSuccessRateWarning` / `Critical` | P2/P1 | 处置成功率下降或批量失败 | [§10 RB-OPS-05](#rb-ops-05-处置成功率下降enforcementsuccessratewarningcritical) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-06 | `RegionSyncLagWarning` / `Critical`、区域断网/对账失败 | P2/P1 | 区域与中心状态漂移或区域离线 | [§10 RB-OPS-06](#rb-ops-06-区域断网对账滞后regionsynclagofflinereconcile) | 2026-12-27 文档桌面推演；生产 72h 归 M6 |
| RB-OPS-07 | `Slo*FastBurn`、`Slo*SlowBurn`、`Slo*BudgetExhausted` | P1/P2 | 错误预算燃烧/耗尽、发布冻结 | [§10 RB-OPS-07](#rb-ops-07-slo-燃烧与发布冻结slofastburnslo*slowburnslo*budgetexhausted) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-08 | Kafka/Outbox 积压、死信/背压告警 | P2/P1 | 投递延迟或丢失风险 | [§10 RB-OPS-08](#rb-ops-08-kafkaoutbox-积压与死信backlogdlq) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-09 | 证书到期、备份失败/恢复异常、磁盘/容量告警 | P2/P1 | TLS 中断、无法恢复或存储耗尽 | [§10 RB-OPS-09](#rb-ops-09-证书到期备份失败与磁盘容量) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-10 | 审计链断裂、根哈希锚点异常、WORM/归档失败 | P1 | 审计不可信、合规留存受阻 | [§10 RB-OPS-10](#rb-ops-10-审计链根哈希worm-异常) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-11 | `NOTIFICATION_FAILED`、规则/策略/配置同步校验失败 | P2 | 通知未送达或期望状态未生效 | [§10 RB-OPS-11](#rb-ops-11-通知失败与规则策略配置同步失败) | 2026-12-27 文档桌面推演；生产归 M6 |
| RB-OPS-12 | 急停/只读/模型漂移/安全事件/break-glass 告警 | P1 | 自动处置失控、模型异常或应急访问风险 | [§10 RB-OPS-12](#rb-ops-12-急停只读模型漂移安全事件break-glass) | 2026-12-27 文档桌面推演；生产归 M6 |

## 附录 B 运维检查清单与记录模板

### B.1 发布前与 Go/No-Go 检查

- [ ] 版本号、变更类型、影响环境与 Release Notes 已确认，无内部链接/主机名/敏感数据
- [ ] `make verify-strict`、`make contract-check`（契约改动）、`helm lint deploy/helm/*`（deploy 改动）、`make release-check TAG=vX.Y.Z` 通过
- [ ] 镜像使用不可变 digest，无 `latest`；4 份 SBOM、Chart、前端包与 `release-digests.txt` 可核对
- [ ] 数据库迁移已在一次性 PostgreSQL/测试环境验证并具备前向兼容/恢复方案，禁止破坏性 down
- [ ] 发布审批（`prod` Environment）、`vulnerability-sla` 作业与变更单记录完整；`prod` 未经人工审批不得发布
- [ ] 监控/告警/SLO/Runbook/值班表就绪，每条告警已关联附录 A 的 Runbook ID 且演练记录非空
- [ ] 备份与恢复演练达标，证书/密钥/账号权限完成交接
- [ ] 系统运维管理手册与系统用户使用手册已评审并完成对应培训/演练记录（附录 E）
- [ ] 安全、合规与数据主权项有专项评审记录；任一 P0 项未通过判定 No-Go

### B.2 日常巡检检查清单

- [ ] 每日：控制面/数据面/门户/网关健康检查全部正常
- [ ] 每日：证书到期、磁盘水位、Kafka/Outbox/死信/告警积压、对账差异、审计链校验、备份结果均有自动巡检报告
- [ ] 每日异常项已建单、定责、限期关闭并记录证据路径
- [ ] 每周/每月/每季度/每半年巡检按 §8.1 完成并归档报告
- [ ] 巡检报告生成/审计正常（`inspection.report.generated` 可查），无被忽略的 FAIL/WARN

### B.3 备份恢复与灾备检查

- [ ] 备份目录权限受控、`checksums.sha256` 校验通过、`manifest.txt` 声明 `secrets_included=false`
- [ ] 备份与 Secret/TLS 私钥分离存储；备份加密/异地保存策略符合要求
- [ ] 恢复演练/灾备演练按 §12 完成，实际 RPO/RTO、失败点与改进项已归档
- [ ] 恢复前已确认变更窗口、停止写入/缩容与隔离验证，未直接覆盖生产实例
- [ ] 恢复后健康、TLS、主链 smoke、RLS/审计链与迁移幂等验证通过

### B.4 证书、密钥与账号权限检查

- [ ] 证书到期前 30 天预警并完成续期；续期后证书链/域名/服务验证通过
- [ ] OIDC Secret、API Key、名单 DEK、HMAC 盐、Vault/KMS 密钥、break-glass 校验器按 §7.1 周期轮换/复核且有证据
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
| `scripts/release/preflight-production.sh` | 生产部署静态/集群只读预检 | `CONTROL_DIGEST`/`DATA_DIGEST`/`FRONTEND_DIGEST`/`FLYWAY_DIGEST`、`CHECK_CLUSTER=0/1`、`KUBE_CONTEXT`、`NAMESPACE` |
| `scripts/release/preflight-k3s-single.sh` | 形态 E K3s 单节点预检 | `CHECK_CLUSTER=0/1`、`KUBE_CONTEXT`、`INGRESS_CLASS`、`CLUSTER_ISSUER` |
| `scripts/release/install-k3s-single.sh` | 形态 E 安装三角色并等待 rollout | 同上；`SKIP_SMOKE=1` 可跳过内置冒烟 |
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

## 附录 D 环境变量参考（数据面配置摘要）

> 以下为原 runbook §1 的数据面/接入/检测/L3/告警/巡检环境变量参考（保留作配置速查）；未列出的控制面/部署变量见 `.env.example`、`deploy/compose/prod/*.env.example` 与 `deploy/helm/tcgp/values/`。表中 `§4.x` 为开发态实现/验证记录（[dev-verification-records.md](dev-verification-records.md) 对应小节）；若与当前代码校验或模板不一致，以代码、`.env.example` 与模板为准。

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
| `L3_MASK_PLACEHOLDER` | `***` | 对外视图脱敏占位符（FR-NRM-02、§5.2）；1–16 字符，禁止空白/控制字符与 `.`/`:`；非法值启动 fail-closed |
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
| `DETECTION_RISK_WINDOW` | `5m` | 风险累计评估窗口（FR-DET-04，§5.4）：窗口内按风险权重（低1/中2/高3/严重5）× 置信度累加，同规则仅取最大贡献，阈值映射 CRITICAL≥10、HIGH≥6、MEDIUM≥3；非正值回落默认 5m |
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

## 附录 E 文档评审、培训与演练记录

| 日期 | 类型 | 参与角色 | 范围与内容 | 结果 | 改进项/备注 |
|---|---|---|---|---|---|
| 2026-12-28 | 文档自审 + AI 复核 | 开发者（归口/下游消费者/测试视角） | 本手册 V3.0 重构：开发记录迁出、结构/目录/快速响应卡、§10 告警 Runbook、检查清单、命令/环境变量参考、与用户手册/规范一致性 | 通过（自审 + AI 复核；`python3 scripts/check_docs.py` PASS、`python3 -m unittest scripts/test_check_docs.py` 12 项通过、`make verify-strict` PASS；按 STD-DOC-001 §8 留记录） | 生产环境演练与真实企业 IdP/KMS 现场验收归 M6 |
| 2026-12-28 | 运维本地只读演练 | 开发者 | 本地形态 D 只读健康检查：`docker compose ps`/`docker ps` 查看 `tcgp-prod-*` 容器，`curl -sk https://127.0.0.1/api/v1/health` 与门户首页返回 200；核对巡检报告入口与本地健康命令 | 通过（gateway/frontend/control-plane/postgres/kafka healthy，data-plane 运行；健康/首页 200） | 不执行写入与生产变更；下次结合 M6 目标环境补充现场演练 |
| 2026-12-28 | 用户手册与门户走查 | 开发者 | 门户帮助菜单用户手册入口、角色页面走查与脱敏截图采集（本地演示/测试数据） | 通过（前端单测/lint/typecheck 结果见 PR 证据；截图索引见 `assets/screenshots/README.md`） | 与用户手册附录同步记录；生产环境最终用户培训归 M6 |

## 附录 F 历史章节编号迁移对照

| 原 runbook 章节 | 新位置 | 说明 |
|---|---|---|
| §1 本地启动 | §1.3–§1.5 | 精简本地启动与配置基线；完整环境变量见附录 D |
| §2 健康检查 | §2 | 增加按形态检查命令与指标/巡检说明 |
| §3.1–§3.9 | §3.1–§3.9 | 保留编号；§3.3/§3.5/§3.5.1/§3.6/§3.6.1 精简为可执行验证命令并链接报告 |
| §4.1–§4.3 | §4.1–§4.3 | 保留回滚/审计链/自治对账操作 |
| 原 §4.4–§4.66（开发态功能与验证记录） | [dev-verification-records.md](dev-verification-records.md) §4.4–§4.66 | 原编号与内容保留，作为历史开发/测试证据；原 §4.12 急停操作在现行 §4.4 |
| §5.1–§5.6 | §5.1–§5.6 | 保留编号；修正 P1 响应与急停引用 |
| §6.1–§6.2 | §6.1–§6.2 | 统一 P1 响应 5 分钟、复盘 24h/5 工作日口径 |
| §7.3.1–§7.3.3 | §7.3.1–§7.3.3 | 保留 KMS/Vault、HMAC 盐轮换、break-glass 操作 |
| §8 项目看板 | GitHub Project（见 README/CONTRIBUTING） | 运维手册不再承载项目看板 |
| §9.1–§9.9 | §9.1–§9.9 | 保留编号并同步口径；9.9 前端质量与发布门禁保留 |
| 原附录 A/B/C | 附录 A/B/E | 附录 A 索引与 §10 详节对应；附录 B 扩展检查清单与模板；附录 E 评审演练记录 |
