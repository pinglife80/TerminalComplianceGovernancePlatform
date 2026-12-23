# 终端合规治理平台（TCGP）

中心治理、区域自治、闭环处置的终端合规治理基础设施。当前 **M2 已完成**（2026-12-23 验收通过，代码验证基线 `main@a94ea85`；M1 已完成并冻结），**M3 已进入 active**（开发态先行：功能/契约/本地测试成果推进，M3-11 门户运营页面已完成，M3-01～M3-05 多区域/自治对账/灰度定时/名单高级/联邦查询下推开发态实现与本地验证已落地；外部环境不阻塞功能开发，安全/数据主权/性能等生产级专项验收在 M3 收尾与 M4-08 完成），设计基线为《终端合规治理平台系统设计方案》V1.4；历史验收与 demo 输出不作为当前完成证明。

## 1. 状态与要求

- 项目等级：L3
- 当前实现审查基线：`main` / `origin/main` @ `a94ea85df1019685c664e0b233dc591d3296d66f`（2026-12-23 M2 验收基线；可执行代码等价正式 Release v0.6.1 `main@6ec88e3`，仅含文档/证据记录）
- 当前代码验证基线：`main@a94ea85df1019685c664e0b233dc591d3296d66f`（M2 收口验收，G-M2-01～G-M2-08 全部满足）；main CI run [51291509044](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51291509044) 全绿，`main` 分支保护 8 项必需检查继续生效
- 当前有效证据：M2 收口验收报告（命令矩阵、人工抽查、Go/No-Go、残余风险与 M4-08 输入移交）见 [docs/m2-acceptance.md](docs/m2-acceptance.md)，M2 试点范围与支持矩阵见 [docs/m2-pilot-support-matrix.md](docs/m2-pilot-support-matrix.md)；M1 最终验收见 [docs/final-acceptance.md](docs/final-acceptance.md)，真实主链与恢复演练见 [docs/recovery-drill.md](docs/recovery-drill.md)，2,000 终端性能基线见 [docs/perf-baseline.md](docs/perf-baseline.md)，本地单节点 K3s staging 部署与四类 smoke 见 [docs/staging-k3s.md](docs/staging-k3s.md)；历史 demo 输出不作为验收证据
- 交付路线图：[docs/roadmap.md](docs/roadmap.md)；M1 已完成并冻结，M2 已完成验收并归档 done，**M3 已进入 active**（开发态功能与契约先行，M3-11 已完成，M3-01～M3-05 开发态基线已落地（本地多区域渲染与路由、区域自治对账与 72h 确定性演练、灰度/定时下发、名单高级能力、联邦聚合下推），其余工作包按本地/专用测试环境与测试替身推进；生产级部署、安全、数据主权与性能专项验收在 M3 收尾和 M4-08 执行，不降低标准也不阻塞开发）；目标生产环境验证与单区域试点上线仍归 M4-08（未验证，不提前宣称生产就绪）
- 部署形态：支持 A/B/C 三种 K8s/K3s 真实部署形态（A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s，推荐 C 用于高可用/中大规模）；最小规模生产形态为 Compose 单机 D（[ADR-0009](docs/adr/0009-compose-single-host.md)）与 K3s 单节点 E（[ADR-0010](docs/adr/0010-minimal-production-modes.md)，最小 values 与预检/安装/备份恢复脚本已实现），二者为 M4-08 单区域试点默认最小规模生产形态；开发/测试默认本地自建，资源与性能推荐见 [docs/deployment-topologies.md](docs/deployment-topologies.md) 与 [ADR-0008](docs/adr/0008-deployment-topologies.md)；D 生产配置、TLS/Secret 与备份恢复脚本已实现（`deploy/compose/docker-compose.prod.yml`、`deploy/compose/prod/`），M2 已完成本地/静态/模拟配置与脚本验证，目标主机验收、逐环境风险接受与外部 KMS/Vault 现场适配归 M4-08
- 前端：React 19 + TypeScript + Ant Design 6，pnpm；M3-11 已补齐门户运营页面（`/actions` 审批交互、`/alerts` 告警中心、OIDC 登录/会话/刷新/登出）：OIDC 模式按服务端会话派生租户/区域/角色并携带 CSRF，生产构建默认不启用本地测试身份选择器；本地 DEV（`pnpm dev`）或本地 Compose 显式 dev 构建参数（`VITE_AUTH_MODE=dev-headers`）保留测试身份选择器。验证范围限本地/测试，边界见 [docs/m2-pilot-support-matrix.md](docs/m2-pilot-support-matrix.md) §3.6
- 控制面：Java 17 + Spring Boot 4.2，Maven
- 数据面：Go 1.26
- 算法：Python 3.11，uv
- 编排：Kubernetes 1.26+ / K3s，Helm
- 默认分支：`main`；仓库可见性：public（脱敏要求与可见性无关）

## 2. 快速开始

```bash
cp .env.example .env
docker compose -f deploy/compose/docker-compose.dev.yml up -d
make verify
```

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
- 规范索引：[规范/规范索引.md](规范/规范索引.md)
- 决策清单：[docs/decision-list.md](docs/decision-list.md)
- 里程碑 Issue：[M1](docs/milestone-1-issues.md)、[M2](docs/milestone-2-issues.md)、[M3](docs/milestone-3-issues.md)、[M4](docs/milestone-4-issues.md)
- M2 验收报告：[docs/m2-acceptance.md](docs/m2-acceptance.md)
- 本地单节点 K3s staging 验证：[docs/staging-k3s.md](docs/staging-k3s.md)
- 设计基线：[docs/design/system-design.md](docs/design/system-design.md)
- 验收截图索引：[assets/screenshots/README.md](assets/screenshots/README.md)

## 6. 许可证与联系

内部项目，`UNLICENSED`。未经授权禁止使用、复制或分发。问题通过 GitHub Issue 提交。
