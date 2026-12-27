# infra/terraform

基础设施即代码目录（STD-OPS-001 §6、决策 D1/ADR-0008/0009/0010）。

- `variables.tf`、`main.tf`、`outputs.tf` 定义云厂商无关的基础设施接口、变量与输出：部署形态 A/B/C/D/E、逻辑区域、数据库/Kafka/对象存储 WORM/KMS/Vault、Kubernetes/K3s、Compose 主机、网络与安全基线。
- 本目录不绑定具体云/机房 provider，不提交凭证、`*.tfstate` 或生产地址；目标 provider 在选定目标形态后通过独立根模块引用本模块接口实现网络、主机/K8s、托管数据库/Kafka、WORM 桶、KMS/Vault 与 Argo CD 同步/漂移检测。
- 目标生产环境实际部署与 provider 接入归 M6；本地静态校验使用 `terraform fmt -check`（Terraform 可用时）与 `python3 scripts/release/test_terraform_skeleton.py`。
- 生产禁止将 `L3_KMS_PROVIDER=fake`、明文凭据或未加密 ingress 写入基础设施配置。
