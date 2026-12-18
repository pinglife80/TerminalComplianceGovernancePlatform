# infra/terraform

基础设施即代码目录，M1 暂不落地具体模块。

待 D1（部署形态：公有云 / 私有云 / 混合）确认后补充：

- 网络与子网划分（中心 VPC、区域 VPC、跨域专线/VPN）。
- Kubernetes 集群与节点池。
- 托管 PostgreSQL、Kafka、Redis 或自建方案。
- 对象存储与 WORM 归档桶。
- KMS 密钥与 IAM 角色。

约束：禁止在仓库提交 `*.tfstate` 与实际凭证；后端状态存储使用远端加密桶并开启锁。
