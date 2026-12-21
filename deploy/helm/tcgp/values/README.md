# Helm values 分层说明

- `center-control-plane.yaml`：中心控制面生产基线（多副本、HPA、PDB、迁移 Job、网络策略）。
- `center-frontend.yaml`：中心门户生产基线（Nginx 静态托管 + `/api` 反向代理 + Ingress）。
- `region-data-plane.yaml`：区域数据面生产基线（区域标识由各区域 values 覆盖）。
- `staging-overrides.yaml`：staging 覆盖层，叠加在角色基线之后使用。

约定：

- 镜像不使用 `latest`；发布时由 `release-digests.txt` 提供 digest 并从 Argo CD/values 覆盖 `image.digest`。
- 所有密钥（数据库连接串、Kafka 地址、`DETECTION_IDENTITY_PEPPER`、迁移凭据）只通过 `existingSecret` 引用 External Secrets / Sealed Secrets 生成的 Secret，不进入 Git。
- 迁移 Job 的 Secret 需包含 `FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`。
- 中心控制面 `existingSecret` 可按需包含 `DATA_PLANE_TOKEN` 等后续认证密钥；`existingSecret` 键名即环境变量名。
- `migrations.enabled` 的迁移脚本来自 Chart 内 `files/migrations/`（与 `data-plane/migrations/` 由 `scripts/check_docs.py` 校验一致）。
