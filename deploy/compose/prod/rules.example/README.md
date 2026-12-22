# 生产 Compose 规则目录模板（形态 D）

`TCGP_RULES_DIR` 必须指向已审批的生产规则目录（容器内挂载到 `/etc/tcgp/rules`），且至少包含一个 `*.json` 规则文件。

- 禁止直接使用 `deploy/helm/tcgp/files/rules/R-STAGING-001.json` 或 `tests/e2e/rules/` 中的演示/合成规则作为生产规则。
- 规则文件应来自规则发布流程，按租户/区域/版本审批后落盘；不要将含 L3 敏感值的文件放入规则目录。
- 部署前由 `scripts/release/validate-compose-prod.sh` 检查目录存在且至少包含一个 `*.json`。
