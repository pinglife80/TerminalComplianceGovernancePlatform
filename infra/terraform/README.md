# infra/terraform

基础设施即代码目录，M1 暂不落地具体模块。

D1 已关闭并由 [ADR-0008](../../docs/adr/0008-deployment-topologies.md) 修订为支持 A/B/C 三种真实部署形态（A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s，推荐 C）；按最终选定形态补充对应基础设施模块，不绑定未选云厂商：

- 网络与子网划分（中心 VPC、区域 VPC、跨域专线/VPN 或本地机房网络）。
- Kubernetes 集群与节点池（托管或自建高可用）。
- 托管 PostgreSQL、Kafka、Redis 或自建高可用方案。
- 对象存储与 WORM 归档桶（按里程碑需要）。
- KMS 密钥与 IAM/Secret 角色。

约束：禁止在仓库提交 `*.tfstate` 与实际凭证；后端状态存储使用远端加密桶并开启锁。形态要求、最小约束与优劣见 [docs/deployment-topologies.md](../../docs/deployment-topologies.md)。
