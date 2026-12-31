# ADR-0019 五形态控制面/数据面分离部署（含 D/E 跨节点与 Kafka TLS/SASL 基线）

| 项 | 内容 |
|---|---|
| 文档编号 | ADR-0019 |
| 版本 | V1.1 |
| 状态 | 已发布 |
| 适用基线 | 系统设计方案 V1.4 §4.1/§4.3/§4.4/§8.3/§12；ADR-0005、ADR-0007、ADR-0008、ADR-0009、ADR-0010 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-30） |
| 发布日期 | 2026-12-30 |
| 关联文档 | docs/design/system-design.md；docs/runbook.md；docs/deployment-topologies.md；docs/adr/0009-compose-single-host.md；docs/adr/0010-minimal-production-modes.md |
| 决策者 | 项目负责人 |
| 状态说明 | accepted（2026-12-30 确认：D/E 保留 all 同节点最小模式并新增 center/region 跨节点拆分；Kafka 安全基线按 A/B/C 补齐实现） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-30 | 新增 ADR-0019：明确五形态均支持控制面/数据面分离部署，D/E 新增 center/region 跨节点模式与 Kafka TLS/SASL 安全基线 | 架构组 | 部署架构 |
| V1.1 | 2026-12-31 | 同步 Runbook V4.6 章节引用（§2.6/§3.5/§4.2/§4.3） | 架构组 | 文档引用 |

## 背景

系统设计 §4.1/§4.3/§4.4 明确平台采用“中心控制面 + 区域数据面分离”的分布式架构：控制面只做治理与编排，采集、检测、执行下沉区域；两平面使用独立数据库/中间件/密钥域，跨域只经受控通道。A/B/C 已通过中心/区域跨集群部署体现该原则。

但旧实现中 D（Compose）与 E（K3s 单节点）被 ADR-0009/0010 限定为单机/单节点最小生产，one-stop 强制 `--role all`，Compose 单项目内置单 PostgreSQL/Kafka，单节点脚本写死同命名空间内部地址；同时数据面 Kafka 客户端仅支持明文连接，D/E 与 A/B/C 跨域 Kafka 只能依赖隔离网络补偿。这导致文档错误地将“D/E 官方不支持跨节点拆分”表述为架构边界，与系统设计原则不一致，也无法满足用户“所有场景都应具备控制面/数据面分布部署运行能力”的要求。

## 选项

| 选项 | 描述 | 评价 |
|---|---|---|
| 1 | 维持 D/E 仅同节点，跨节点只能改选 A/B/C | 与系统设计控制面/数据面分离原则不一致，用户明确否定 |
| 2 | 仅修改文档、不改变 D/E 实现 | 无法真实满足分布式部署能力，属于虚假承诺 |
| 3 | 保留 D/E `--role all` 同节点最小兼容，新增 `--role center|region` 跨节点模式；补齐 Kafka TLS/SASL 与安全基线；明确仍不支持 HA/多区域 | 满足架构原则与用户要求，同时诚实保留 D/E 最小规模边界 |

## 决策

采用选项 3。

1. **统一角色模型**：A–E 均支持 `tcgp-deploy.sh`/`verify-deployment.sh` 的 `--role center|region|all`；D/E 默认 `all` 保留既有单机/单节点模式、命令与报告兼容，显式 `center|region` 表示控制面与数据面跨节点/跨主机分离部署。
2. **形态 D 跨主机**：新增角色化 Compose 清单（`docker-compose.prod-center.yml` / `docker-compose.prod-region.yml`）。中心角色运行控制面/门户/门户 TLS 网关/中心迁移，暴露内部 mTLS 8443（端到端 TLS 透传，主机防火墙按 `CENTER_ALLOWED_REGION_CIDR` 收敛）；区域角色运行数据面/区域 HTTPS 入口网关/区域迁移，暴露设备 Syslog TLS 6514；中心/区域使用独立外部 PostgreSQL/Kafka/Vault key/Secret、独立 profile 与备份恢复角色。原 `docker-compose.prod.yml` 与 `--role all` 保留为单机内置 PostgreSQL/Kafka 兼容模式。
3. **形态 E 跨节点**：新增 `--role center|region`，支持中心/区域分别部署到独立单节点 K3s 上下文：中心部署 control-plane/frontend 并以 `internalMtls.hostPort` 暴露 8443 TLS 透传（或私网 L4/LB），区域部署 data-plane 并配置区域 Ingress HTTPS、设备 Syslog TLS 6514；`preflight-k3s-single.sh`/`install-k3s-single.sh`/one-stop/verify 支持角色化；`--role all` 保持同节点最小模式。E 拆分仍为每平面单节点，不宣称 HA。
4. **Kafka TLS/SASL 与安全基线**：数据面 Kafka 生产者/消费者实现 TLS + SASL（SCRAM-SHA-256/512），支持 CA/客户端证书文件与 SASL 凭据 Secret 文件/受控环境变量，配置缺失/非法时 fail-closed；生产 A/B/C 与 D/E 跨节点角色强制 `KAFKA_SECURITY_PROTOCOL=SASL_SSL`、`KAFKA_SASL_USERNAME` 与 `kafka_tls_ca`/`kafka_sasl_password` Secret，拒绝跨节点明文 Kafka 与 `sslmode=disable` 数据库；同机 D `all` 内置 Kafka 保留明文例外并需风险接受。中心/区域内部 mTLS 8443 + API Key、HTTPS `DATA_PLANE_URL`、禁止中心直连区域数据库/远程 Shell/跨域 L3 明文等基线同时适用于 D/E 拆分。
5. **边界**：D/E 拆分支持单中心+单区域最小分布式，不承诺高可用、多节点故障切换、多区域或自动扩容；高可用/多区域/中大规模仍按 ADR-0008 选择 A/B/C。D/E 仍按 ADR-0010 完成逐环境风险接受与目标环境验收；自动化验证不等同目标环境最终验收。
6. **文档与测试**：同步修订 ADR-0009/0010、Runbook、deployment-topologies、README、values/argocd/secrets 文档与 profile 示例；补充 Python/Go 测试与文档门禁。

## 后果

**正面**

- 五形态均能真实体现控制面与数据面分离的架构原则，D/E 用户不必为了平面分离强制改选 Kubernetes 集群。
- 补齐 Kafka TLS/SASL 客户端能力，统一 A/B/C 与 D/E 跨节点传输安全基线。
- 保留 D/E `all` 向后兼容，降低现有单机部署迁移成本。

**负面与缓解**

- 增加 D/E 角色化配置/脚本/测试与文档维护成本：通过参数元数据单一事实源、角色化 profile 示例、自动化测试与文档门禁控制。
- D/E 拆分仍存在单区域与单节点风险：通过明确边界、逐环境风险接受与目标环境验收避免误解；需要 HA/多区域时迁移 A/B/C。

## 参考

- [system-design.md](../design/system-design.md) §4.1/§4.3/§4.4/§8.3/§12
- [ADR-0008](0008-deployment-topologies.md)
- [ADR-0009](0009-compose-single-host.md)
- [ADR-0010](0010-minimal-production-modes.md)
- [runbook.md](../runbook.md) §2.6/§3.5/§4.2/§4.3
- [deployment-topologies.md](../deployment-topologies.md) §2.9
