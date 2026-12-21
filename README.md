# 终端合规治理平台（TCGP）

中心治理、区域自治、闭环处置的终端合规治理基础设施。当前处于 **M1 重新验收中**，设计基线为《终端合规治理平台系统设计方案》V1.4；历史验收与 demo 输出不作为当前完成证明。

## 1. 状态与要求

- 项目等级：L3
- 当前实现审查基线：`main` / `origin/main` @ `e550a3400012b5f04521b757aa6d158b083dc614`（2026-12-21 Git 复核）
- 当前整改验证：PR #156～#168（真实主链、审计闭环、契约与前端、部署/CI、覆盖率、恢复演练、性能基线、文档同步）；已合并入 `main@72b5d0d5796fdb3336113148c9af70a2b0f3a2ce`，main CI run [50894355706](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50894355706) 全绿，`main` 分支保护 8 项必需检查已生效；#148 真实 Kubernetes staging 外部阻塞未解除，M1 仍保持“重新验收中”
- 当前有效本地证据：真实主链与恢复演练见 [docs/recovery-drill.md](docs/recovery-drill.md)，2,000 终端性能基线见 [docs/perf-baseline.md](docs/perf-baseline.md)，最终命令矩阵与遗留风险见 [docs/final-acceptance.md](docs/final-acceptance.md)；真实 Kubernetes staging 仍按 #148 外部阻塞单列，历史 demo 输出不作为验收证据
- 前端：React 19 + TypeScript + Ant Design 6，pnpm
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

## 3. 目录地图

| 路径 | 作用 |
|---|---|
| `frontend/` | React 门户与 BFF 调用方 |
| `control-plane/` | Java 控制面（含 BFF 模块） |
| `data-plane/` | Go 区域数据面 |
| `algorithm/` | Python 算法服务 |
| `contracts/` | OpenAPI / Proto / 事件 Schema |
| `deploy/` | Helm、Argo CD、本地 Compose |
| `infra/` | Terraform（D1 已关闭，按 ADR-0005 采用中心托管 K8s + 区域 K3s；云厂商与机房待采购） |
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
| `POSTGRES_DSN` | 数据库连接串 | 见 `.env.example` |
| `KAFKA_BROKERS` | Kafka 地址 | `localhost:9092` |
| `REDIS_URL` | Redis 地址 | `redis://localhost:6379/0` |

禁止在仓库中写入真实凭证、生产地址与 L3 数据。

## 5. 文档入口

- 流程：[docs/playbook.md](docs/playbook.md)
- 规范索引：[规范/规范索引.md](规范/规范索引.md)
- 决策清单：[docs/decision-list.md](docs/decision-list.md)
- 里程碑 Issue：[M1](docs/milestone-1-issues.md)、[M2](docs/milestone-2-issues.md)
- 设计基线：[docs/design/system-design.md](docs/design/system-design.md)
- 验收截图索引：[assets/screenshots/README.md](assets/screenshots/README.md)

## 6. 许可证与联系

内部项目，`UNLICENSED`。未经授权禁止使用、复制或分发。问题通过 GitHub Issue 提交。
