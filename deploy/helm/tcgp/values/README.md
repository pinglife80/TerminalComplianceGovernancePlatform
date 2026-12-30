# Helm values 分层说明

> 部署形态：同一 Chart 支持 A/B/C 三种真实部署形态（A 全托管、B 全自建/私有云、C 中心托管 + 区域 K3s，默认推荐 C），并支持 D/E 的 `center|region` 跨节点拆分复用同一套角色 values（ADR-0019）；差异只在基础设施、values、Secret 与 GitOps 目标；各形态架构、要求、优劣、最小约束与开发/测试资源推荐见 [docs/deployment-topologies.md](../../../../docs/deployment-topologies.md) 与 [ADR-0008](../../../../docs/adr/0008-deployment-topologies.md)。本地开发/测试默认本地自建，不替代目标生产环境验收。

## 角色与环境

生产角色基线：

- `center-control-plane.yaml`：中心控制面，多副本、HPA、PDB、topology、NetworkPolicy 与中心迁移 Job。
- `center-frontend.yaml`：中心门户，Nginx 静态托管、`/api` 反向代理与 Ingress。
- `region-data-plane.yaml`：区域数据面，包含区域迁移 Job、Kafka 积压 HPA 与设备/数据库/Kafka/算法服务（8082）必要网络端口；G2-08 生产基线默认关闭明文 Syslog 5514（`INGEST_SYSLOG_TCP_ADDR/UDP_ADDR=""`），按环境显式启用 TLS 6514 并挂载证书 Secret（注释示例见 values）；默认配置 `BEHAVIOR_BASELINE_URL=http://tcgp-algorithm:8082`、`BEHAVIOR_TIMEOUT=100ms`、`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`（行为异常默认仅告警，算法不可用时降级为仅规则判定）。
- `region-algorithm.yaml`：区域行为基线算法服务（`role=algorithm`，FR-AI-01/02/03，G-09），Service 端口 8082，读写探针 `/api/v1/health`，`BEHAVIOR_TIMEOUT_MS=100`；模型注册表通过 `registry.existingClaim` 持久化（生产必填），`BEHAVIOR_SIGNING_KEY` 仅由 `existingSecret`（默认 `tcgp-algorithm-secrets`）注入；默认启用每日 02:00 离线训练 CronJob（`training.enabled=true`，读取 ConfigMap `tcgp-algorithm-training` 的 `training-config.json` 并以同一镜像调用 `python -m tcgp_algorithm.trainer` 注册 CANDIDATE 版本）；提供可选漂移评估 CronJob（`drift.enabled=false` 默认关闭，准备 `tcgp-algorithm-drift` ConfigMap `drift-config.json` 后开启，调用 `python -m tcgp_algorithm.drift` 写漂移审计并触发越界告警/自动回滚）。G2-21 训练样本不足时可按 `fallbackSamples`/`fallbackGroupKey` 回退上级组样本训练。algorithm 不启用数据库迁移与 ServiceMonitor。

单集群 staging 必须在对应生产角色基线之后叠加 `staging-control-plane.yaml`、`staging-data-plane.yaml` 或 `staging-frontend.yaml`。三个角色位于同一 namespace，副本数为 1，HPA/PDB 关闭；数据面 `DEMO_MODE=false`，只挂载 `R-STAGING-001.json` 合成规则，不使用 demo API 替代真实主链；staging 未部署算法服务时显式设置 `BEHAVIOR_BASELINE_URL=""`，部署 `region-algorithm.yaml` 后覆盖为同命名空间 `http://tcgp-algorithm:8082` 并使用持久注册表与 Secret。`staging-overrides.yaml` 仅保留旧调用兼容，新部署不得再用它代替角色 overlay。

## 内部 mTLS 与数据面 API Key（形态 E/A/B/C）

控制面内部 mTLS 连接器（8443）与数据面 `X-Api-Key` + mTLS 客户端认证（FR-GOV-03 / NFR-SEC-01）由 Chart 的 `internalMtls` 配置统一装配；证书与 API Key 只经 Secret 文件挂载注入，禁止写入 values、Git 或日志。

- values：`internalMtls.enabled`（生产基线 `center-control-plane.yaml` 与 `region-data-plane.yaml` 默认 `true`；staging 与 `m3-local-*` 叠加层显式关闭）、`port`（默认 `8443`）、`hostPort`（默认 `0`；形态 E `center` 拆分设为 `8443` 以端到端 TLS 透传暴露内部 mTLS，不经终止 TLS Ingress）、`existingSecret`、`mountPath`（默认 `/etc/tcgp/internal-mtls`）、`controlPlaneURL`（仅数据面，内部调用控制面的 HTTPS 基地址）。
- Secret 与键名（仅检查键名，不输出值）：
  - 控制面 `tcgp-control-plane-internal-mtls`：`internal_mtls_ca`、`internal_control_plane_cert`、`internal_control_plane_key`；
  - 数据面 `tcgp-data-plane-internal-mtls`：`internal_mtls_ca`、`internal_data_plane_cert`、`internal_data_plane_key`、`control_plane_api_key`。
  - Chart 以 `defaultMode: 0440` 只读挂载并仅投影本角色所需键；控制面自动渲染 8443 容器/Service 端口、`TCGP_SECURITY_INTERNAL_MTLS_*` 与 NetworkPolicy 同命名空间/`additionalFrom` 入站；数据面自动渲染 `CONTROL_PLANE_TLS_*`、`CONTROL_PLANE_API_KEY_FILE` 与 `AUTONOMY/RULE_SYNC/EMERGENCY_STOP/NODE_REGISTRY/AUDIT_ARCHIVE_CONTROL_PLANE_URL`（若 `config` 已显式设置同名键则不覆盖）。
- 形态 E（单集群 all）：`k3s-single-node-data-plane.yaml` 将 `internalMtls.controlPlaneURL` 设为 `https://tcgp-control-plane:8443`；同一命名空间内由控制面 `internal-mtls` Service 端口访问，NetworkPolicy 已放行 8443/TCP。
- 形态 E（跨节点 center/region，ADR-0019）：中心部署 control-plane/frontend 并以 `internalMtls.hostPort: 8443` 暴露 TLS 透传入口，NetworkPolicy 按 `CENTER_ALLOWED_REGION_CIDR` 放行；区域通过 `INTERNAL_CONTROL_PLANE_URL=https://<中心节点>:8443` 配置 `internalMtls.controlPlaneURL`，并配置区域 Ingress HTTPS（`REGION_DATA_HOST`）、设备 Syslog TLS 6514 与 `DEVICE_CIDR`。
- 形态 A/B/C（跨集群）与形态 D/E 跨节点拆分：中心与区域集群/主机分别创建所需 Secret；区域必须在部署参数中显式提供可达的中心内部 mTLS 入口 `internalMtls.controlPlaneURL`（`https://<host>:8443`，Argo CD 区域模板占位 `__INTERNAL_CONTROL_PLANE_URL__`，`rollout-region.sh` 环境变量 `INTERNAL_CONTROL_PLANE_URL`），并通过 TLS 透传/私网 LB 或集群互联直达中心控制面 `internal-mtls` Service 8443（不得经终止 TLS 的普通 Ingress，否则客户端证书无法到达控制面）；中心集群还需在 `networkPolicy.additionalFrom` 放行区域来源网段 8443/TCP。
- 校验：生产 profile 的 control-plane/data-plane 必须启用 `internalMtls`，数据面 `controlPlaneURL` 必须为 `https://`；生产拒绝 `AUTH_API_KEY_REQUIRE_MTLS=false`。`preflight-production.sh` 与 `preflight-k3s-single.sh` 在静态渲染中检查装配，并在目标集群只读检查上述 Secret 键名。
- 轮换与故障排查：按 [docs/runbook.md](../../../../docs/runbook.md) §6.5.1 轮换 Secret 并滚动重启；数据面内部调用 401/自治对账 `OFFLINE` 的排查见 runbook §4.1/§4.2。

`deploymentProfile` 取值为：

- `development`：允许显式 `image.tag`，缺省回退 Chart `appVersion`；仍禁止 `latest`，提供的 digest 也必须合法。
- `staging` / `production`：所有实际渲染的应用镜像必须提供 `image.digest`；启用迁移 Job 时还必须提供 `migrations.image.digest`。digest 必须匹配 `sha256:<64 位小写十六进制>`，缺省或非法值会使 `helm template` 失败，不能回退 tag。

## 角色迁移

- 中心 SQL 只来自 `files/migrations/control-plane/`，与 `control-plane/src/main/resources/db/migration/` 对应。
- 区域 SQL 只来自 `files/migrations/data-plane/`，与 `data-plane/migrations/` 对应。
- 迁移 ConfigMap 按角色 glob 加载，缺文件会使渲染失败；中心不会挂载区域 V8，区域也不会挂载中心规则/审计链 SQL。
- 每个迁移 Job 的 `existingSecret` 必须包含 `FLYWAY_URL`、`FLYWAY_USER`、`FLYWAY_PASSWORD`。中心与区域应使用各自数据库和凭据。

## 服务发现与网络

- staging 控制面显式使用同 namespace 的 `http://tcgp-data-plane:8081`。
- 生产控制面 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`（默认 fail-closed，测试身份请求头返回 401 `AUTH_401`）；仅 staging 覆盖层与本地 demo/测试 profile 显式开启。
- OIDC 本地技术准备已完成（#207/#208）：非敏感配置通过 `config` 注入 `AUTH_OIDC_ISSUER`、`AUTH_OIDC_CLIENT_ID`、`AUTH_OIDC_AUDIENCE`、`AUTH_OIDC_REDIRECT_URI`、`AUTH_GROUP_CLAIM`、`AUTH_OIDC_COOKIE_SECURE` 等，`AUTH_OIDC_CLIENT_SECRET` 仅由 `existingSecret` 注入，禁止进入 Git；启用时 `AUTH_OIDC_ENABLED=true` 且必须保持 `TCGP_SECURITY_TRUSTED_HEADERS_ENABLED=false`，启动断言会拒绝两者并存或缺少必填项/非安全 Cookie。真实企业 IdP/AD、break-glass 与外部 KMS/Vault 的适配代码在 M2-02 用本地标准组件验证，企业生产服务现场接入与目标环境验证归 M6。
- break-glass 应急账号（M2-02 本地代码路径）：默认关闭（`BREAK_GLASS_ENABLED=false`）；启用时必须同时启用 OIDC、保持测试请求头关闭，并配置 `BREAK_GLASS_ACCOUNT_ID`、`BREAK_GLASS_TENANT_ID`、`BREAK_GLASS_REGION_IDS` 与 `BREAK_GLASS_CREDENTIAL_FILE`。凭证由外部 KMS/Vault/Secret 生成 PBKDF2-SHA256 校验器 JSON（只含 `accountId/salt/verifier/iterations`，不含明文口令），通过 `extraVolumes`/`extraVolumeMounts` 只读挂载到 `/run/secrets` 并在 `config` 中仅写文件路径；双人审批（请求人不可自批）、24 小时窗口、登录与全部应急操作强制审计并触发 CRITICAL（P1）告警、支持紧急吊销。本地演练与操作见 runbook §5.1.1；多副本共享状态与离线审批现场流程归 M6。
- 生产控制面必须显式设置 `config.DATA_PLANE_URL` 为区域 Ingress/网关的 HTTPS 地址；空地址、明文 HTTP、裸 Service 名称和 `*.svc*` 均渲染失败。不得假设另一集群的 ClusterIP Service 可达。
- 多区域路由（M3-01 开发态）：中心可通过非敏感 `config.REGION_DATA_PLANE_ROUTES`（格式 `regionId=http://...;regionId=http://...`）按区域 ID 路由到各区域数据面；未匹配区域回退 `DATA_PLANE_URL`。本地/专用测试环境使用 `m3-local-*` 叠加层模拟中心 + 3 区域，生产环境仍必须使用跨集群 HTTPS 网关且不启用 `m3-local-*` 叠加层。
- 生产 NetworkPolicy 同时声明 Ingress/Egress，空 egress 会渲染失败。生产基线的 `0.0.0.0/0` 仅配合端口限制，实际部署必须按区域网关、数据库、Kafka 与设备 CIDR 进一步收敛。
- control-plane HPA 的 `tcgp_reconciliation_diff` 依赖 Prometheus Adapter；data-plane 的 `kafka_consumergroup_lag{topic="detected.results"}` 依赖 Kafka Exporter/Prometheus Adapter。生产后端启用 HPA 必须有业务指标和 PDB，多副本必须配置 topology spread；这些外部组件与网络连通性仍需集群验证。

所有密钥（数据库连接串、Kafka 地址与凭据、`DETECTION_IDENTITY_PEPPER`、`L3_VAULT_TOKEN`、算法模型签名密钥 `BEHAVIOR_SIGNING_KEY`、本地/测试 `L3_FAKE_KMS_KEK` 与迁移凭据）只能通过 `existingSecret` 引用 External Secrets / Sealed Secrets 生成的 Secret，不进入 Git；`DETECTION_HMAC_KEY` 仅用于本地/测试 fake KMS 作为租户主密钥材料，生产 Vault 模式不使用。数据面 Kafka 客户端已支持 TLS/SASL（SCRAM-SHA-256/512）：生产 A/B/C 与 D/E 跨节点角色强制 `config.KAFKA_SECURITY_PROTOCOL=SASL_SSL`、`config.KAFKA_SASL_MECHANISM`、`config.KAFKA_SASL_USERNAME`，并通过 `tcgp-data-plane-secrets` 注入 `KAFKA_TLS_CA_PEM`（来自 `kafka_tls_ca`）与 `KAFKA_SASL_PASSWORD`（来自 `kafka_sasl_password`）；`KAFKA_TLS_SERVER_NAME`/客户端证书路径可选配置，缺 CA/凭据时启动 fail-closed；同机 D `all` 内置 Kafka 保留明文例外并需风险接受。非敏感配置才放入 `config`/`env` ConfigMap。生产 L3 密钥使用 Vault Transit 适配器（M2-02）：`config.L3_KMS_PROVIDER=vault`、`config.L3_KMS_KEY_ID`、`config.L3_HMAC_TENANT_KEY_ID`、`config.L3_VAULT_ADDR`、可选 `L3_VAULT_NAMESPACE`/`L3_VAULT_KEY_PREFIX`/`L3_VAULT_TLS_CA_FILE`/`L3_VAULT_CLIENT_CERT_FILE`/`L3_VAULT_CLIENT_KEY_FILE`，令牌只经 `existingSecret` 注入 `L3_VAULT_TOKEN`；字段/审计 HMAC 盐由 KMS 按 KDF(租户主密钥, region_id) 派生且只在进程内存缓存（不落库/不导出）。未配置或 Vault 不可用时启动/读写 fail-closed，禁止回落 fake KMS。HMAC 盐轮换双写窗口通过 `config.L3_HMAC_PREVIOUS_TENANT_KEY_ID` 与/或 `config.L3_HMAC_PREVIOUS_KEY_VERSION` 显式开启，只应在轮换期间配置；窗口内新写双写新旧索引、查询双读，并用同一数据面镜像执行 `dataplane rebuild-hmac` 分批校验/重建索引，未映射行 > 0 时必须保持旧代配置并排查，不得关闭窗口。过渡列由 V11 迁移新增 `*_hmac_previous`/`device_id_hash_previous`，后续 contract 发布再清理。

采集 TLS 证书/私钥与 CA 同样只能由 Secret 以文件挂载注入：通过 `extraVolumes` 引用 Secret、`extraVolumeMounts` 挂载到容器只读路径，并在 `config` 中仅填写 `INGEST_SYSLOG_TLS_CERT_FILE`、`INGEST_SYSLOG_TLS_KEY_FILE`、`INGEST_SYSLOG_TLS_CLIENT_CA_FILE`、`INGEST_PULL_CA_FILE`、`INGEST_PULL_CLIENT_CERT_FILE`、`INGEST_PULL_CLIENT_KEY_FILE` 等路径；`extraPorts` 与 `networkPolicy.additionalFrom` 只开放所需 TLS 端口和来源网段。生产设置 `INGEST_PULL_REQUIRE_TLS=true` 并关闭明文 Syslog 监听。

Prometheus Operator ServiceMonitor（M2-03 #212）：values 提供 `serviceMonitor.enabled`（默认 `false`）、`interval`、`scrapeTimeout`、`additionalLabels`、`path`、`relabelings`、`metricRelabelings`。启用后 control-plane 采集 `/actuator/prometheus`、data-plane 采集 `/metrics`，`scheme=http` 通过同命名空间 `http` Service 端口抓取；frontend 不提供指标端点，启用会被 Helm 校验拒绝。生产基线默认关闭以避免目标集群未安装 `monitoring.coreos.com` CRD 时阻断 Argo CD 同步；安装 Prometheus Operator 后按集群 Prometheus 选择器配置 `additionalLabels`（如 `release: kube-prometheus-stack`）再开启。目标环境采集验证归 M6（原 M2-03 #183 目标环境部分），不以模板存在冒充已接入。

告警生命周期默认由区域数据面消费 `action_alert`、未发布 outbox、接入背压/死信阈值与配置证书到期产生告警；`ALERT_WORKER_INTERVAL`、`ALERT_ESCALATE_HIGH`、`ALERT_ESCALATE_CRITICAL`、`ALERT_NOTIFY_MAX_ATTEMPTS`、`ALERT_NOTIFY_BACKOFF`、`ALERT_CERT_WARNING`、`ALERT_MAINTENANCE_WINDOWS` 可通过非敏感 `config` 覆盖；`ALERT_WEBHOOK_URL` 与 `ALERT_WEBHOOK_SECRET`（或 `*_FILE`）仅由 Secret 注入，M2-03 已在本地 Compose 验证签名 Webhook 失败重试降级与维护窗口延迟补发（`scripts/release/observability-drill.sh`），外部通道地址与升级对象在 M6 现场接入后配置可信内网通道；默认使用日志通知渠道，失败重试耗尽后降级并产生失败告警。

高风险动作审批默认要求双人复核（`ENFORCEMENT_APPROVAL_REQUIRED_APPROVERS=2`、`ENFORCEMENT_SINGLE_OPERATOR_MODE=false`）；生产区域 values 必须显式配置审批阈值与窗口，不得静默启用单人替代。`staging-data-plane.yaml` 为单节点合成验证显式开启 `ENFORCEMENT_SINGLE_OPERATOR_MODE=true`，要求审批携带 `changeTicket` 并在 `action_approval` 与审计中声明；该取值不得直接复制到生产区域。

## staging 部署与完整 smoke

`scripts/release/deploy-staging.sh` 对每个角色先用同一组 values/digest 执行 `helm template`，成功后才 `helm upgrade --install --wait`，随后等待 rollout，并为未显式提供的控制面、数据面、Web 地址建立 port-forward。必须提供四个批准 digest：

```bash
CONTROL_DIGEST=sha256:<control-plane-digest> \
DATA_DIGEST=sha256:<data-plane-digest> \
FRONTEND_DIGEST=sha256:<frontend-digest> \
FLYWAY_DIGEST=sha256:<flyway-digest> \
AUTHORIZATION_SMOKE_CMD='bash <真实授权-smoke脚本>' \
WEB_SMOKE_CMD='bash <真实Web-smoke脚本>' \
RECOVERY_SMOKE_CMD='bash <真实恢复-smoke脚本>' \
bash scripts/release/deploy-staging.sh
```

可选配置为 `NAMESPACE`、`KUBE_CONTEXT`、`CONTROL_BASE`、`DATA_BASE`、`WEB_BASE_URL`、`REPO_OWNER` 和超时时间。部署脚本调用 `scripts/release/smoke-staging.sh`：

1. 真实主链只通过 `make smoke` 执行；`CONTROL_BASE`、`DATA_BASE` 及兼容健康地址会传给该入口。
2. 授权、Web、恢复分别执行 `AUTHORIZATION_SMOKE_CMD`、`WEB_SMOKE_CMD`、`RECOVERY_SMOKE_CMD`。三个命令均为必填，不存在默认假实现或静默 SKIP。
3. 三个命令继承 `CONTROL_BASE`、`DATA_BASE`、`WEB_BASE_URL`、`NAMESPACE`、`KUBE_CONTEXT`；恢复命令应使用这些配置在目标集群执行真实重启/恢复检查。

`scripts/release/rollout-region.sh` 只向 `KUBE_CONTEXT` 指向的区域集群部署 data-plane，要求 `REGION_ID`、`DATA_DIGEST` 和 `FLYWAY_DIGEST`，不会在区域集群部署 control-plane。Argo CD 清单中的 `__RELEASE_COMMIT_SHA__`、digest、区域 ID 和 HTTPS URL 占位必须全部由发布流程替换；不得恢复为 `main` 或省略迁移 digest。

### K3s 单节点最小生产（形态 E，ADR-0010）

`k3s-single-node-control-plane.yaml`、`k3s-single-node-data-plane.yaml`、`k3s-single-node-frontend.yaml` 是在对应生产角色基线上的叠加层：单副本、关闭 HPA/PDB/拓扑打散；数据面启用 Syslog TLS 6514，挂载 `tcgp-region-syslog-tls` Secret 与 `tcgp-region-rules` ConfigMap。`preflight-k3s-single.sh`/`install-k3s-single.sh` 支持 `ROLE=all|center|region`（ADR-0019：center 仅部署 control-plane/frontend 并启用 `internalMtls.hostPort`，region 仅部署 data-plane 并配置 `INTERNAL_CONTROL_PLANE_URL`/Kafka TLS/SASL）；不能替代目标环境验收。请结合 `backup-k3s-single.sh`/`restore-k3s-single.sh` 与 runbook §4.2/§4.6/§6.6.3。

## 可重复静态与空库校验

```bash
helm lint deploy/helm/tcgp
python3 scripts/release/test_helm.py
python3 scripts/release/test_algorithm_deploy.py
bash scripts/release/test-migrations.sh

# 生产部署预检（先静态渲染；目标集群就绪后设置 CHECK_CLUSTER=1 与 KUBE_CONTEXT）
CONTROL_DIGEST=sha256:<control-plane-digest> \
DATA_DIGEST=sha256:<data-plane-digest> \
FRONTEND_DIGEST=sha256:<frontend-digest> \
FLYWAY_DIGEST=sha256:<flyway-digest> \
CHECK_CLUSTER=0 \
bash scripts/release/preflight-production.sh
```

`test_helm.py` 覆盖开发 tag、生产/staging digest、角色 SQL、服务发现、egress、HPA/PDB/topology、ServiceMonitor 正反例、algorithm 角色部署/训练 CronJob 正反例、生产预检脚本及 Argo CD/发布入口静态约束；可用 `HELM_BIN=/path/to/helm` 指定 Helm。`test_algorithm_deploy.py` 覆盖本地 Compose 算法/训练编排、示例训练配置、离线训练脚本注册/幂等/签名校验与算法服务启动评分（`ALERT_ONLY`）。`test-migrations.sh` 使用一次性 Docker PostgreSQL，对两个角色分别空库迁移两次并断言表隔离。`preflight-production.sh` 在 `CHECK_CLUSTER=0` 时只做静态渲染并显式输出 `SKIP`；设置 `CHECK_CLUSTER=1` 后仅读取目标命名空间、Secret 键名、IngressClass、ClusterIssuer、Argo CD CRD 与可选 ServiceMonitor CRD，不修改集群、不输出 Secret 值。发布解析与 `verify-release.sh` 的合成 fixture 回归测试为 `python3 -m unittest scripts/release/test_release_scripts.py`（CI verify 的 deploy 步骤执行）。

这些检查不构成真实集群验收。未实际部署并通过 rollout、真实主链、授权、Web、恢复、外部 HPA 指标与 NetworkPolicy 连通性验证前，必须明确标注“未做真实集群验证”。
