# 架构决策记录索引

| 编号 | 标题 | 状态 | 日期 |
|---|---|---|---|
| [0000](0000-template.md) | ADR 模板 | template | - |
| [0001](0001-monorepo.md) | 采用 monorepo 管理多语言模块 | accepted | 2026-12-18 |
| [0002](0002-bff-in-control-plane.md) | BFF 归属控制面而非前端 | accepted | 2026-12-18 |
| [0003](0003-outbox-kafka.md) | 跨域事件采用 Outbox + Kafka | accepted | 2026-12-18 |
| [0004](0004-kms-vault.md) | 敏感字段采用 KMS/Vault 信封加密 | accepted | 2026-12-18 |
| [0005](0005-deployment-topology.md) | 中心托管 K8s + 区域 K3s 混合部署 | accepted（ADR-0008 修订） | 2026-12-19 |
| [0006](0006-identity-federation.md) | OIDC + AD/LDAP 联邦身份源 | accepted | 2026-12-19 |
| [0007](0007-middleware-selection.md) | 中心托管 + 区域自建单机中间件 | accepted（ADR-0008 修订） | 2026-12-19 |
| [0008](0008-deployment-topologies.md) | 支持 A/B/C 三种部署形态并分离本地开发环境基线 | accepted（ADR-0009 扩展） | 2026-12-23 |
| [0009](0009-compose-single-host.md) | 新增 Compose 单机受限部署形态（D） | accepted（ADR-0010 补充） | 2026-12-23 |
| [0010](0010-minimal-production-modes.md) | 定义最小规模生产形态（Compose 单机 D / K3s 单节点 E）及风险接受标准 | accepted（2026-12-23 M2 重新基线：D/E 为单区域试点默认最小试点形态，目标环境验收归 M6） | 2026-12-23 |
| [0011](0011-user-management-idp-exemption.md) | 用户与权限管理采用企业 IdP 组映射替代平台内用户 CRUD（M3-12 豁免记录） | accepted（2026-12-24 M3 收口范围确认） | 2026-12-24 |
| [0012](0012-portal-realtime-sse.md) | 门户实时推送采用 SSE 实现（FR-POR-03 开发态） | accepted（2026-12-25 M4-05 开发态） | 2026-12-25 |
| [0013](0013-m5-requirements-closure.md) | M5 逐条符合性缺口补齐与冲突消解（FR-POL-05/FR-ALT-03/FR-DET-03/FR-GOV-05/FR-AUD-01/#306） | accepted（2026-12-26 M5-05/M5-06 开发态） | 2026-12-26 |
| [0014](0014-builtin-roles-idp-mapping.md) | 维持内置四角色与固定权限矩阵（G-14 自定义角色需求收敛） | accepted（2026-12-26 M5 缺口收敛） | 2026-12-26 |

新增 ADR 时使用 `0000-template.md`，编号递增，并在本表登记；状态变为 `accepted` 或 `superseded` 时同步更新。
