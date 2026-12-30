# deploy/argocd

GitOps 应用清单目录。生产开启漂移检测但关闭自动 prune，删除资源需人工确认。

## 清单

- `application-center.yaml`：中心 Application，多源 Helm 渲染 `tcgp-control-plane` 与 `tcgp-frontend` 两个 release。
- `application-region-template.yaml`：区域 Application 模板，复制后替换 `__REGION_CODE__`、`__REGION_CLUSTER_API_SERVER__`、`__REGION_ID__`、`__DATA_PLANE_DIGEST__`、`__FLYWAY_DIGEST__` 与 `__INTERNAL_CONTROL_PLANE_URL__`（中心内部 mTLS 入口，例如 `https://control-plane-mtls.internal:8443`）。
- `rollout-canary-template.yaml`：可选 Argo Rollouts 金丝雀 + Prometheus 指标越界自动中止/回滚模板（G2-29），仅作为 M6-09/M6-06 目标环境演练输入；需替换全部 `__PLACEHOLDER__` 且固定不可变 `__IMAGE_DIGEST__`，不替代现有 prod 审批与 digest 门禁。静态结构由 `python3 -m unittest scripts/release/test_argocd.py` 校验。

## 约定

- 每个中心/区域一个 Argo CD Application，均指向 `deploy/helm/tcgp`；形态 D/E 的跨节点拆分使用各自角色 profile/上下文由 one-stop 部署（D Compose/E Helm），不依赖 Argo CD。
- 值文件分层：`deploy/helm/tcgp/values/` 下的角色基线 + （可选）`staging-overrides.yaml` 环境覆盖。
- 生产镜像必须使用 Release 的 `release-digests.txt` 中 digest 覆盖 `image.digest`（中心控制面、数据面、前端）；禁止使用 `latest`。
- 生产环境 `syncPolicy.automated.prune=false`，`selfHeal=true` 用于检测并纠正手工漂移；变更需人工确认。
- 密钥与证书不进入 Git，使用 External Secrets 或 Sealed Secrets 创建以下 Secret 后由 values 引用：
  - `tcgp-control-plane-secrets`
  - `tcgp-control-plane-db-migrations`
  - `tcgp-data-plane-secrets`（生产区域还需 `KAFKA_TLS_CA_PEM` 与 `KAFKA_SASL_PASSWORD` 键，分别来自 `kafka_tls_ca` 与 `kafka_sasl_password`；A/B/C 与 D/E 拆分强制 Kafka `SASL_SSL`）
  - `tcgp-region-db-migrations`
  - `tcgp-control-plane-internal-mtls`（控制面内部 mTLS：`internal_mtls_ca`、`internal_control_plane_cert`、`internal_control_plane_key`；仅中心集群）
  - `tcgp-data-plane-internal-mtls`（数据面内部 mTLS/API Key：`internal_mtls_ca`、`internal_data_plane_cert`、`internal_data_plane_key`、`control_plane_api_key`；仅区域集群）
- 迁移 Job 以 Helm/Argo CD PreSync hook 运行，失败会阻断本次同步。
- 域名与证书占位（`tcgp.example.com`、`staging.tcgp.example.com`）按 [runbook](../../docs/runbook.md) §7.1.1 替换。
- Argo CD 需要预先创建 `tcgp` Project（`AppProject`）并授权目标集群与命名空间；本目录不包含高权限集群凭证。
