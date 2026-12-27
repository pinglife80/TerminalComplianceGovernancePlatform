# 本地单节点 K3s staging 部署验证记录（#148）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-STG-K3S-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-26 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |
| 验证日期 | M1：2026-12-22；M2-01 当前基线复验：2026-12-23；M5-02 当前基线复验（#318）：2026-12-25；v0.9.0 开发态收尾复验（#338）：2026-12-26（Asia/Shanghai） |
| 代码验证基线 | M1：`main@1787fb2691169465b870bbc0251f6bc267f24f6d`；M2-01 复验：`main@454b479e97a4627e8601df194c6de761319dcac5`（PR #233，含 staging 发现缺陷 #232 修复）；M5-02 复验：`main@6e3ca369373916490f1367f9a2d6bb7d452e5492`（详见 §11、§12）；v0.9.0 复验：`main@8a2c383`（详见 §13） |
| 代码基线 CI | M1：main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892)；M2-01：#233 CI run [51258567384](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51258567384) 全绿；v0.9.0 Release 流水线 run [51898805896](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51898805896) 全绿 |
| 环境与授权 | 用户明确授权使用 k3d 容器化 K3s 作为 #148 实际部署验收环境；**本地单节点 K3s，不等同于托管云 staging** |
| 集群 | k3d v5.9.0 创建 `tcgp-staging` 集群；K3s `v1.35.5+k3s1`，1 个 server 节点、0 个 agent；kubectl v1.38.0；Helm v3.16.4；宿主机 Linux 6.8.0 x86_64、8 vCPU、30 GiB |
| 部署入口 | `scripts/release/deploy-staging.sh`（三角色 Helm release、不可变 digest、迁移 hook、四类真实 staging smoke） |
| 结论 | 本地单节点 K3s staging 部署、迁移、服务发现、NetworkPolicy、四类 smoke、重复迁移与生产 profile 前端 HPA/PDB/拓扑配置均验证通过；M2-01 与 M5-02（#318）在当前基线的复验见 §11、§12；v0.9.0 开发态收尾复验见 §13（`main@8a2c383`，控制面 23 / 数据面 38 迁移与四类 smoke PASS）；单节点等环境限制见 §8 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 环境准备与集群拓扑

1. 使用 k3d 创建单节点 K3s（禁用 traefik 与 servicelb，避免占用/冲突）：

   ```bash
   k3d cluster create tcgp-staging --servers 1 --agents 0 --wait --timeout 10m \
     --k3s-arg "--disable=traefik@server:0" \
     --k3s-arg "--disable=servicelb@server:0"
   ```

   - 节点：`k3d-tcgp-staging-server-0`，`Ready`，`v1.35.5+k3s1`，containerd `2.2.3-k3s1`。
   - 曾尝试增加第二个 k3d agent 节点，宿主机 `fs.inotify.max_user_instances=128` 被其他进程占用，k3s 报 `Failed to start cAdvisor: inotify_init: too many open files`；已删除该节点并如实保留单节点拓扑。因此未进行多节点/跨 zone 实际打散验证。

2. K3s v1.35 的 containerd 使用 `certs.d` 配置。通过 `/etc/rancher/k3s/registries.yaml` 将 `docker.io`、`ghcr.io` 镜像源指向本地 registry `http://172.27.0.1:5000`（k3d 网络网关），重启 K3s 节点后生效；本地 registry 容器提前缓存并按 digest 校验全部部署镜像。

3. 本地 registry 中与本次验证对应的不可变 digest（与 Chart 渲染值、Deployment/StatefulSet 实际值一致）：

   | 组件 | 镜像 digest |
   |---|---|
   | control-plane | `ghcr.io/pinglife80/tcgp-control-plane@sha256:ab66e5091f8b9b8ccdf600d442b94138c84829887d0175630528c2074dfe8133` |
   | data-plane | `ghcr.io/pinglife80/tcgp-data-plane@sha256:8285a694e0e0b39d6099133da27f5928c62cc58f71afbb0e13690f690b63af3d` |
   | frontend | `ghcr.io/pinglife80/tcgp-frontend@sha256:43aab2e97f99dc5078309685d626693d603c0d490f67ac9c020e705320508a52` |
   | flyway（两个迁移 Job） | `flyway/flyway@sha256:90b1598d165bb4b77e33c449f4a940ab5334b2e5df3788d04e60ec54281f2a62` |
   | postgres | `postgres@sha256:a21b89cba8b1d2fde2c32d6bf5b50d540ab370ac05e93dfc63ad36a8893341ae` |
   | kafka | `apache/kafka@sha256:3e324d2bd331570676436b24f625e5dcf1facdfbd62efcffabc6b69b1abc13cc` |
   | pull-fixture | `python@sha256:8c37df459620ab644e3142a181e01740087b8ad1b0fe52b82529949098fb8e10` |

## 2. tcgp-staging 命名空间与基础设施

- 命名空间：`tcgp-staging`。
- Secret（仅记录名称，值随机生成且不写入仓库/文档）：`postgres-credentials`、`tcgp-control-plane-secrets`、`tcgp-data-plane-secrets`、`tcgp-control-plane-db-migrations`、`tcgp-region-db-migrations`。
- PostgreSQL：单副本 StatefulSet `postgres-0`（1/1 Running，PVC `data-postgres-0` 1Gi，`local-path`），superuser `tcgp`；通过 init 脚本创建数据库 `tcgp_control`、`tcgp_data` 及角色 `tcgp_migrate`（非 superuser、非 BYPASSRLS，作为两库迁移/表 owner）与 `tcgp_app`（非 owner、非 superuser、非 BYPASSRLS）。
- Kafka：单副本 StatefulSet `kafka-0`（1/1 Running，PVC `data-kafka-0` 1Gi），Service `kafka` 为 headless（`clusterIP: None`），KRaft 单 voter `KAFKA_CONTROLLER_QUORUM_VOTERS=1@kafka-0.kafka.tcgp-staging.svc.cluster.local:9093`。部署 data-plane 前已预创建 topic `detected.results`（3 partitions，RF=1）。若 topic 不存在时 data-plane consumer group 可能停留在 0 partition 分配且不自动重平衡，预创建 topic 是本次 staging 运行规程要求。
- HTTP Pull fixture：Deployment/Service `pull-fixture`（Python 3.12-alpine，端口 9000，`/records` 动态更新记录、`/health`），供真实 HTTP Pull 入口使用；Syslog UDP 由 fixture Pod 内经 Python socket 发送到 `tcgp-data-plane:5514`。
- 额外 NetworkPolicy `allow-data-plane-pull-fixture`（仅 staging 环境清单，不在 Chart 中）：仅允许带 `tcgp.io/component=application` 的数据面应用 Pod 出站到 `pull-fixture:9000`。首次部署尝试时该策略未限定 `component=application`，误选了带 `tcgp.io/role=data-plane` 标签的 Flyway 迁移 Job，导致迁移 Job 无法访问 DNS/PostgreSQL、Helm `pre-install` 超时；在 staging-only 清单补充 `tcgp.io/component: application` 后迁移与部署正常。该问题属于本地 staging 编排清单配置，不是 Chart 迁移 Job 自身缺陷（Chart 数据面 NetworkPolicy 已允许迁移 Job 所需的 DNS/PostgreSQL 5432 出站）。

## 3. Helm 三角色部署

`deploy-staging.sh` 使用角色 values 与不可变 digest 部署：

- `tcgp-control-plane`：`center-control-plane.yaml` + `staging-control-plane.yaml`（单集群 staging 使用同命名空间 `DATA_PLANE_URL=http://tcgp-data-plane:8081`；生产 profile 强制显式跨集群 HTTPS URL，见 `scripts/release/test_helm.py`）。
- `tcgp-data-plane`：`region-data-plane.yaml` + `staging-data-plane.yaml`（禁用 demo API，仅挂载合成 staging 规则 `R-STAGING-001.json`）。
- `tcgp-frontend`：`center-frontend.yaml` + `staging-frontend.yaml`。
- 控制面与数据面均设置 `migrations.image.digest`，Flyway 迁移 Job 作为 Helm `pre-install,pre-upgrade` hook 在业务 Pod 前执行。

最终部署记录：

- `scripts/release/deploy-staging.sh` 全流程 `DEPLOY_RC=0`，原始日志：`.artifacts/staging/final-deploy-staging-2.log`（部署完成时 release revision：control-plane 3、data-plane 2、frontend 2；随后为重复迁移证据额外执行一次 control-plane/data-plane `helm upgrade`，最终 revision 4/3/2）。
- 三个 release 均 `deployed`；Pod 状态：`postgres-0`、`kafka-0`、`pull-fixture`、`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-frontend` 均 Running/Ready；两个迁移 Job `Complete 1/1`。
- 集群与部署快照日志：`.artifacts/final-1787fb2/staging-cluster-snapshot.log`。

## 4. 迁移隔离与重复迁移

原始证据：`.artifacts/final-1787fb2/staging-migration-evidence.log`、`.artifacts/final-1787fb2/staging-repeat-migrations.log`、`.artifacts/final-1787fb2/test-migrations.log`。

- 控制面迁移 Job 日志：`Database: jdbc:postgresql://postgres:5432/tcgp_control`，`Successfully validated 2 migrations`；`tcgp_control.flyway_schema_history` 共 2 条成功记录。
- 数据面迁移 Job 日志：`Database: jdbc:postgresql://postgres:5432/tcgp_data`，`Successfully validated 8 migrations`；`tcgp_data.flyway_schema_history` 共 8 条成功记录。
- 表隔离：`tcgp_control` 包含规则/控制面审计表（`rule_version`、`rule_release`、`audit_record` 等 9 张表），不包含 `device`/`event_record`/`action` 等区域表；`tcgp_data` 包含区域 12 张表，不包含 `rule_version` 等控制面表。
- 重复迁移：对 control-plane、data-plane 分别再次执行 `helm upgrade`（revision 4/3）后，两个迁移 Job 均输出 `Schema "public" is up to date. No migration necessary.`，迁移计数保持 2/8。
- 角色与 RLS：`tcgp_app`/`tcgp_migrate` 均 `rolsuper=f`、`rolbypassrls=f`；区域表 owner 为 `tcgp_migrate`。以 `tcgp_app` 查询 `device`：未设置租户/区域会话变量时 `0` 行；匹配租户+区域会话变量时 `12` 行；跨区域会话变量时 `0` 行（superuser 对照为 `12` 行）。
- `bash scripts/release/test-migrations.sh` 在最终 SHA 上重新执行 PASS：空库/重复迁移各两次，迁移数保持 2/8，角色表隔离通过。

## 5. staging 四类真实 smoke

`deploy-staging.sh` 通过 port-forward 暴露 `CONTROL_BASE=http://127.0.0.1:18080`、`DATA_BASE=http://127.0.0.1:18081`、`WEB_BASE_URL=http://127.0.0.1:18082`，执行 `scripts/release/smoke-staging.sh` 的四个真实脚本，全部 PASS（完整原始输出见 `.artifacts/staging/final-deploy-staging-2.log`）：

1. **真实主链** `tests/e2e/staging-journey.sh`：
   - 集群内真实 Syslog UDP + HTTP Pull fixture 入口；规则发布 `R-STAGING-001` 成功（DISTRIBUTING，desiredVersion=1）。
   - `events=3`（含重复 Syslog 幂等合并）、`results=3`、Outbox/Kafka `published=3`、`EFFECTIVE=2`、加密设备身份 `3`、终态审计 `2`、trace ID 保留；真实入口指标 `ingest received=451 emitted=451 dead_lettered=0`，`detection events_evaluated=491 results_produced=3 results_deduplicated=488 outbox_published=3 outbox_failed=0`，检测 P95 0.148ms（预算 100ms）。
   - 设备拒绝：`FAILED` 1 + 告警 1 + 终态审计 1；回读不一致：`ROLLED_BACK` 1 + 告警 1 + 对账指标 `reconciliation_differences=2`；超时：进入 `RETRYING` 后删除数据面 Pod，`RecoverPending` 重试耗尽进入 `FAILED`（attempts=2）+ 审计。
   - 断言结果写入 `.artifacts/staging/journey.env`（包含 `EVENT_ID`、`RESULT_ID`、`COMMAND_ID`、`DEVICE_ID_HASH`、`ACTION_STATE=EFFECTIVE`、`TRACE_ID` 等）。
2. **授权** `tests/e2e/staging-auth.sh`：14 项 PASS，包括缺失上下文 422 `TENANT_CONTEXT_REQUIRED`、非法角色 422 `ROLE_INVALID`、无角色/VIEWER/OPERATOR/AUDITOR 发布规则 403 `PERMISSION_DENIED`、VIEWER 只读 200、VIEWER/AUDITOR L3 403、OPERATOR 非法字段 422 `VAL_422`、OPERATOR 合法字段查看 L3 返回明文且 `auditStatus=PERSISTED`、双链校验通过、控制面审计记录中存在 `device.sensitive.reveal`。
3. **Web** `tests/e2e/staging-web.sh`：对已部署 K3s staging 前端（经 port-forward）执行 Playwright；真实主链旅程 `6 passed`，六页五态/角色/L3/BLOCKED/axe/安全回归 `40 passed`。单独重跑日志：`.artifacts/final-1787fb2/playwright-journey.log`、`.artifacts/final-1787fb2/playwright-states.log`；HTML/JUnit 报告位于 `frontend/.artifacts/web/`。
4. **恢复** `tests/e2e/staging-recovery.sh`：重启前双链 `valid=true`、`dataPlaneReachable=true partial=false rulesTotal=1`，数据库计数 `events/results/actions/audits/outbox_pending=12|12|10|10|0`、规则发布记录 `count=1`；`kubectl rollout restart deployment/tcgp-control-plane` 后规则发布与双链保持；`rollout restart deployment/tcgp-data-plane` 后持久计数保持 `12|12|10|10|0`、`outbox_pending=0`、双链仍 `valid=true`。

## 6. 服务发现与 NetworkPolicy 实测

原始证据：`.artifacts/final-1787fb2/staging-service-discovery.log`、`.artifacts/final-1787fb2/staging-networkpolicy.log`。

- 单集群 staging：控制面 ConfigMap `tcgp-control-plane-config` 的 `DATA_PLANE_URL=http://tcgp-data-plane:8081`，服务名在同命名空间解析；生产渲染由 Chart 校验强制显式跨集群 HTTPS 地址并拒绝 ClusterIP Service 形式（反例见 `.artifacts/final-1787fb2/helm-negative-and-render.log` 与 `test_helm.py`）。
- 控制面 Pod 实际经集群内服务查询数据面：`GET /api/v1/bff/runtime`（由 fixture Pod 内 Python 请求 `http://tcgp-control-plane:8080`）返回 `dataPlaneReachable=true`、`partial=false`、`rulesTotal=1`。
- 控制面 Pod 内实测连通性：
  - `ALLOWED tcgp-data-plane:8081`、`ALLOWED postgres:5432`
  - `BLOCKED tcgp-frontend:8080`、`BLOCKED pull-fixture:9000`、`BLOCKED kafka:9092`
- 数据面到 `pull-fixture:9000` 的必要流量由 staging-only NetworkPolicy 放行，并由 `staging-journey.sh` 真实 HTTP Pull 成功拉取记录直接证明。
- 已安装 NetworkPolicy：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-frontend`（Chart 渲染/安装）及 staging-only `allow-data-plane-pull-fixture`。

## 7. 生产 profile 前端 HPA/PDB/拓扑配置验证

在独立命名空间 `tcgp-prod-verify` 中以 `center-frontend.yaml` 与最终 digest 安装生产 profile 前端（创建 dummy Service `tcgp-control-plane:8080` 供 nginx upstream 解析），证据：`.artifacts/final-1787fb2/staging-prod-profile-frontend.log`。

- Deployment `tcgp-frontend`：2/2 Ready；`topologySpreadConstraints` 包含 `topologyKey=topology.kubernetes.io/zone`、`maxSkew=1`、`whenUnsatisfiable=ScheduleAnyway`。
- HPA `tcgp-frontend`：`minReplicas=2`、`maxReplicas=6`、CPU target 70%；metrics-server 就绪后 `cpu: 2%/70%`，`ScalingActive=True (ValidMetricFound)`，`AbleToScale=True`，`ScalingLimited=True (TooFewReplicas)`。
- PDB `tcgp-frontend`：`minAvailable=1`，`Current=2`、`Desired=1`、`Allowed disruptions=1`。
- `helm lint deploy/helm/tcgp` PASS；`python3 scripts/release/test_helm.py` 19 tests OK（覆盖生产/预发不可变 digest、生产 URL 校验、单集群 staging 服务发现、NetworkPolicy egress、HPA/PDB/拓扑渲染等），日志 `.artifacts/final-1787fb2/helm-lint.log`、`.artifacts/final-1787fb2/test-helm.log`。

**限制**：集群只有一个节点，HPA/PDB 的调度与扩缩容对象可用，但无法验证多节点/跨可用区实际打散（`ScheduleAnyway` 允许单节点调度）；本次仅验证 metrics-server 提供的 CPU resource metric，未安装或验证外部/自定义 metrics adapter；Ingress 控制器（traefik 被禁用、未装 ingress-nginx）与 cert-manager TLS 未在本次本地集群验证。

## 8. 本次实测发现并已修复的缺陷

最终代码基线 `1787fb2`（PR #171）已合并以下由本地 K3s staging 实测暴露的缺陷，并带对应测试：

1. 控制面镜像以非数值用户名运行，K8s `runAsNonRoot` 校验失败导致 `CreateContainerConfigError`；Dockerfile 改为数值 UID/GID `10001:10001`。
2. 数据面规则名称长度按字节校验误拒 25 个字符（49 字节）的 `R-STAGING-001`；改为 `utf8.RuneCountInString` 判断，新增 `TestLoadRulesNameLengthUsesCharacters`。
3. 控制面审计事件时间含纳秒，Postgres `timestamptz` 截断到微秒后回读导致 `AUDIT_CHAIN_TAMPERED`（`valid=false`）；`AuditRecordFactory` 统一截断到微秒，新增 `AuditChainVerifier` 回归测试。
4. 控制面 staging NetworkPolicy egress 缺少对同命名空间数据面 `tcgp.io/role=data-plane:8081` 的放行，导致 BFF runtime `dataPlaneReachable=false`；已在 `deploy/helm/tcgp/values/staging-control-plane.yaml` 补齐 DNS、PostgreSQL 5432、数据面 8081、443/5432 出站并新增 `test_helm.py` 断言。
5. staging-only 编排清单 `allow-data-plane-pull-fixture` 的 podSelector 已限定 `tcgp.io/component=application`，避免误选迁移 Job（见 §2）。

## 9. 可重复命令与证据索引

关键可重复命令（最终 SHA `1787fb2` 上均执行）：

```bash
# 0) 本地单节点 K3s 集群与本地 registry 镜像源（环境搭建说明见 §1-§2）
# 1) 部署 + 四类真实 staging smoke（需先在命名空间准备 Secret 与 postgres/kafka/pull-fixture）
source .artifacts/staging/staging.env
bash scripts/release/deploy-staging.sh
# 2) 静态/迁移/契约/本地主链/恢复/性能/覆盖率（见 docs/final-acceptance.md 命令矩阵）
```

人工访问方式（Web/控制面/数据面端口转发、请求头、Ingress 不可用说明与本地 Compose 残留清理）见 [runbook.md](runbook.md) §3.7。

本地原始证据（`.artifacts/` 为仓库忽略的本地产物，不入 Git）：

- `.artifacts/staging/final-deploy-staging-2.log`（完整部署与四类 smoke，`DEPLOY_RC=0`）
- `.artifacts/staging/final-deploy-staging.log`（首次因 staging-only fixture 策略误选迁移 Job 导致的 pre-install 超时记录，保留用于追溯）
- `.artifacts/final-1787fb2/staging-cluster-snapshot.log`
- `.artifacts/final-1787fb2/staging-migration-evidence.log`
- `.artifacts/final-1787fb2/staging-repeat-migrations.log`
- `.artifacts/final-1787fb2/staging-rls-roles.log`
- `.artifacts/final-1787fb2/staging-networkpolicy.log`
- `.artifacts/final-1787fb2/staging-service-discovery.log`
- `.artifacts/final-1787fb2/staging-prod-profile-frontend.log`
- `.artifacts/final-1787fb2/helm-negative-and-render.log`
- `.artifacts/final-1787fb2/playwright-journey.log`、`.artifacts/final-1787fb2/playwright-states.log`

## 10. 边界与未验证项

- **非托管云 staging**：本记录是用户授权的本地单节点 k3d/K3s 验证，不等同于托管云 Kubernetes staging、跨节点高可用或生产集群；不得据此宣称云环境、私有云或生产 TLS/DNS/证书已验收。
- **单节点限制**：只有一个 K3s 节点；跨 zone 实际打散、节点故障迁移、多副本调度与单节点中间件（PostgreSQL/Kafka 单副本 local-path PVC）高可用未验证。
- **HPA/PDB**：已验证生产 profile 前端 Deployment、HPA CPU resource metric 与 PDB 对象/状态；未安装外部自定义 metrics adapter，未做负载驱动扩缩容验证；Ingress 控制器与 cert-manager 未在本地集群安装，TLS 终止未验证。
- **外部能力仍未实现**：真实 OIDC/AD、外部 KMS/Vault、WORM/冷热归档、多区域自治、真实厂商全覆盖、外部 APM/告警通道均未实现或未接入，属于 M2/R3 目标，不算作本次 M1 staging 验证内容。
- **验证基线**：§1–§9 记录绑定 M1 代码基线 `main@1787fb2`；M2-01 当前基线复验（`main@454b479`）与迁移升级/重复部署证据见 §11；后续任何可执行代码变更均须重新执行对应验证，不能沿用既有结论。

## 11. M2-01 当前基线复验（2026-12-23，`main@454b479`）

> 本节仅覆盖本地单节点 k3d/K3s staging 的配置/迁移/主链/Web/恢复回归；目标主机/集群、真实 TLS/Ingress、企业 IdP/KMS 与容量/SLO 验收仍归 M6。

| 项 | 内容 |
|---|---|
| 代码基线 | `main@454b479e97a4627e8601df194c6de761319dcac5`（含 #232 已审批动作中断恢复修复，PR #233） |
| 运行环境 | 复用既有本地单节点 k3d 集群 `tcgp-staging`（K3s v1.35.5+k3s1，1 server + 0 agent）；kubectl context `k3d-tcgp-staging`；镜像经本地 registry 按 digest 拉取 |
| 部署命令 | `source .artifacts/staging/staging.env && bash scripts/release/deploy-staging.sh`（三角色 Helm upgrade + 迁移 hook + 四类真实 smoke）；日志 `.artifacts/m2-01-staging/deploy-staging-454b479.log` |
| 结论 | 当前基线三角色部署、控制面 2/区域 11 迁移升级、重复部署迁移幂等、四类真实 smoke 全部 PASS；本次复验发现并关闭缺陷 #232 |

### 11.1 镜像 digest 与部署修订

| 组件 | 镜像 digest |
|---|---|
| control-plane | `ghcr.io/pinglife80/tcgp-control-plane@sha256:4364bcea63e5649e3245b41a8f5c006380f1d14ad303005d5f81e535477f73b6` |
| data-plane | `ghcr.io/pinglife80/tcgp-data-plane@sha256:cab597448cb2dd11ce7e2b359f3b558823551f8cb7a1d12c8c8b32c26ce13471` |
| frontend | `ghcr.io/pinglife80/tcgp-frontend@sha256:1d70f26882c06ca43b7e40eb240fcf58ba6c646971b036589639bf820345b5c1` |
| flyway（迁移 Job） | `flyway/flyway@sha256:90b1598d165bb4b77e33c449f4a940ab5334b2e5df3788d04e60ec54281f2a62` |
| postgres / kafka / pull-fixture | 沿用既有 digest：`postgres@sha256:a21b89cba8b1d2fde2c32d6bf5b50d540ab370ac05e93dfc63ad36a8893341ae`、`apache/kafka@sha256:3e324d2bd331570676436b24f625e5dcf1facdfbd62efcffabc6b69b1abc13cc`、`python@sha256:8c37df459620ab644e3142a181e01740087b8ad1b0fe52b82529949098fb8e10` |

- 最终 Helm 修订：control-plane `7`、data-plane `6`、frontend `4`（含一次重复部署升级）；三个 release 均 `deployed`，Pod Ready。
- 首次以当前基线升级（原 M1 基线 `1787fb2` 的镜像/迁移）时，数据面 Flyway 从 8 个迁移前向升级到 11 个（V9 审批、V10 告警生命周期、V11 HMAC 盐轮换过渡列，installed_on `2026-12-23 04:29 UTC`）；控制面保持 2 个迁移。原始证据：`.artifacts/m2-01-staging/` 与集群 `flyway_schema_history`。

### 11.2 迁移升级与重复部署幂等

- 控制面迁移历史 2 条（version 1–2）、区域迁移历史 11 条（version 1–11，V9–V11 为本次升级应用），全部 `success=t`。
- 重复部署复验（`helm upgrade --install` 对 control-plane/data-plane 使用相同 values/digest）：修订升至 7/6，迁移 Job 日志均输出 `Successfully validated 2/11 migrations` 与 `Schema "public" is up to date. No migration necessary.`，迁移计数保持 `2/11`，业务数据未回退。证据：`.artifacts/m2-01-staging/repeat-upgrade.log`、`.artifacts/m2-01-staging/repeat-migration-logs.txt`。
- 一次性本地迁移脚本 `bash scripts/release/test-migrations.sh` 在当前基线重跑 PASS（空库/重复迁移 2/11、角色表隔离），日志 `.artifacts/m2-01-staging/test-migrations.log`。
- 生产 profile 约束回归：`preflight-production.sh` 静态渲染（`CHECK_CLUSTER=0`）PASS（无 latest、生产 profile 禁桩/禁 fake KMS 渲染），`test_helm.py` 25 tests、`test_compose_prod.py` 5 tests、`test_k3s_single.py` 8 tests、`test_release_scripts.py` 8 tests 全部通过；证据 `.artifacts/m2-01-staging/preflight-production-static.log`、`test-*.log`。

### 11.3 四类真实 staging smoke 与缺陷关闭

`deploy-staging.sh` 在当前基线（`454b479`）执行四类真实 smoke 全部 PASS，输出见 `.artifacts/m2-01-staging/deploy-staging-454b479.log`：

- **主链** `tests/e2e/staging-journey.sh`：真实 Syslog UDP + HTTP Pull 双入口、重复幂等、Outbox/Kafka 3 条已发布、Syslog/HTTP FAIL 生成待审批动作并经控制面审批（单人替代 `CHG-STAGING-*`）后 `EFFECTIVE`、加密身份与审批审计、设备拒绝 `FAILED`+告警、回读不一致 `ROLLED_BACK`+告警、超时命令删除数据面 Pod 后新 Pod `RecoverPending` 完成重试 `FAILED`（attempts=2）与终态审计。
- **授权** `staging-auth.sh`：上下文/角色/最小权限/越权、L3 授权查看与审计提示、双链校验、控制面审计记录。通过。
- **Web** `staging-web.sh`：真实主链旅程与六页五态/角色/L3/BLOCKED/axe/安全回归全部通过（输出 40 passed）。
- **恢复** `staging-recovery.sh`：重启前双链 `valid=true`（控制面 53 / 区域 64）与数据库计数 `events/results/actions/audits/outbox_pending=24|24|27|78|0`；控制面/数据面 Pod 重启后规则发布、双链与持久计数保持并通过。

本次复验发现并修复缺陷：#232——已审批动作首次执行途中因 Pod 删除/context cancel 暂停时，`Orchestrator.pause` 将其写回 `CREATED` 而 `approval_state=APPROVED`，导致新 Pod 的 `ClaimPending` 无法领取、超时恢复场景失败。已在 PR #233 修复为保留 `APPROVED` 并增加单元/真实 PostgreSQL 集成回归测试；修复后四类 smoke 全部通过。

### 11.4 边界

- 本地单节点 k3d 复验仅证明当前代码基线的 Helm 配置、迁移幂等、真实入口主链与重启恢复可在本地标准组件复现；不等同于托管云/生产集群、真实 TLS/Ingress、企业 IdP/Vault、HA 或容量/SLO 验收。
- 当前基线备份-恢复演练另见 [recovery-drill.md](recovery-drill.md) §4；目标环境部署、TLS、现场接入与 HA 归 M6，不提前宣称生产验收。

## 12. M5-02 当前基线复验（2026-12-25，`main@6e3ca36`，Issue #318）

> 本节验证本地单节点 k3d/K3s staging 在 M3/M4 新增控制面迁移 V6～V17、区域迁移 V12～V35 以及门户/告警/模型/迁移脚本变更后的重部署、迁移幂等与四类真实 smoke；目标环境/托管集群、真实 IdP/KMS/WORM 与生产容量/SLO 仍归 M6。

| 项 | 内容 |
|---|---|
| 代码基线 | `main@6e3ca369373916490f1367f9a2d6bb7d452e5492`（应用代码；复验期间仅调整本地 staging 配置与 smoke/测试脚本及文档，未修改业务代码、契约与迁移） |
| 运行环境 | 重建本地单节点 k3d 集群 `tcgp-staging`（k3d v5.9.0，K3s v1.35.5+k3s1，1 server + 0 agent，context `k3d-tcgp-staging`）；本地 `registry:2` 监听 `127.0.0.1:5000`，K3s `/etc/rancher/k3s/registries.yaml` 将 `docker.io`/`ghcr.io` 镜像源指向 `http://172.27.0.1:5000`（k3d 网络网关） |
| 镜像 digest | 当前 SHA 构建并推送：control-plane `sha256:ac95d0b1921bb3fff686dfc970a886be4dba2bce42d273b35ffde3df9a6021d5`、data-plane `sha256:d45b934450a45ac475f748c3a91ab54d5f19dcde8585d2f6932d462df6b16db3`；frontend 本地 staging 以 `--build-arg VITE_AUTH_MODE=dev-headers` 构建 `sha256:e5c2556faa507a4b09eed680935b147a7629fb61268c81e4954a285e88a0c083`（仅本地 staging 浏览器 smoke；默认生产/发布构建不传该参数，仍由 `test_release_workflow.py` 防护）；基础设施沿用既有 digest（flyway `sha256:90b1598d165bb4b77e33c449f4a940ab5334b2e5df3788d04e60ec54281f2a62`、postgres `sha256:a21b89cba8b1d2fde2c32d6bf5b50d540ab370ac05e93dfc63ad36a8893341ae`、kafka `sha256:3e324d2bd331570676436b24f625e5dcf1facdfbd62efcffabc6b69b1abc13cc`、python `sha256:8c37df459620ab644e3142a181e01740087b8ad1b0fe52b82529949098fb8e10`） |
| 部署命令 | `source .artifacts/staging-318/staging.env && bash scripts/release/deploy-staging.sh`（三角色 Helm release + Flyway pre-install/pre-upgrade hook + 四类真实 smoke）；本地原始日志与产物在 `.artifacts/staging-318/`（仓库忽略） |
| 结论 | 当前基线三角色部署、控制面 17 / 区域 35 迁移与重复部署幂等、四类真实 staging smoke 全部 PASS（`DEPLOY_RC=0`）；未发现业务代码/迁移缺陷；导出并修正本地 staging 配置与 smoke 脚本漂移（见 §12.4） |

### 12.1 集群与部署修订

- 重建后的 `tcgp-staging` 中 `postgres-0`、`kafka-0`、`pull-fixture`、`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-frontend` 均 Running/Ready；两个迁移 Job `Complete 1/1`；`tcgp-staging` 命名空间 Secret 与基础设施清单沿用 §2 约定（本地产物 `.artifacts/staging/k8s/`，未入 Git）；为启用 HTTP Pull fixture，本地 `tcgp-data-plane-secrets` 注入 `INGEST_PULL_URL=http://pull-fixture:9000/records`、`INGEST_PULL_SOURCE_ID=http-pull-staging`、`INGEST_PULL_INTERVAL=200ms`。
- 最终 Helm 修订：`tcgp-control-plane` `4`、`tcgp-data-plane` `4`、`tcgp-frontend` `4`（Chart `tcgp-0.8.0`，均 `deployed`）；Deployment 实际镜像与 Chart 渲染 digest 一致（`kubectl get deploy -o custom-columns=...` 证据见 `.artifacts/staging-318/topology.txt`）。
- 表与角色隔离：`tcgp_control` 33 张表、`tcgp_data` 38 张表；控制面库含 `rule_version`/`audit_record` 且无 `device`，区域库含 `device`/`event_record` 且无 `rule_version`；`tcgp_migrate` 与 `tcgp_app` 均 `rolsuper=f`、`rolbypassrls=f`。
- 已安装 NetworkPolicy：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-frontend` 与 staging-only `allow-data-plane-pull-fixture`（podSelector 限定 `tcgp.io/component=application`）。

### 12.2 迁移升级与重复部署幂等

- 空库首次部署由 Helm migration hook 执行控制面 V1–V17（17 条）与区域 V1–V35（35 条）；`tcgp_control.flyway_schema_history` 17 条（version 1–17）、`tcgp_data.flyway_schema_history` 35 条（version 1–35），全部 `success=t`。
- 同 digest 重复 `helm upgrade` 再次执行两个迁移 Job，日志输出 `Successfully validated 17 migrations` / `Successfully validated 35 migrations` 与 `Schema "public" is up to date. No migration necessary.`，迁移计数保持 17/35，业务数据未回退（证据：`.artifacts/staging-318/topology.txt`、`.artifacts/staging-318/migration-job-logs.txt`）。

### 12.3 四类真实 staging smoke

`deploy-staging.sh` 通过 port-forward 暴露 `CONTROL_BASE=http://127.0.0.1:18080`、`DATA_BASE=http://127.0.0.1:18081`、`WEB_BASE_URL=http://127.0.0.1:18082`，四类 smoke 全部 PASS（完整输出 `.artifacts/staging-318/deploy-staging.log`）：

1. **真实主链** `tests/e2e/staging-journey.sh`：集群内真实 Syslog UDP（重复投递 2 次）+ HTTP Pull fixture 双入口；`R-STAGING-001` 发布 `DISTRIBUTING`/`desiredVersion=1`；重复事件幂等、Outbox/Kafka 3 条唯一结果发布、待审批动作生成、控制面审批（`CHANGE-TICKET CHG-STAGING-*` 单人替代）后 `EFFECTIVE`、设备身份加密持久化、终态/审批审计与 trace ID 均通过；采集指标 `ingest received=1427 emitted=4 duplicates=1423 syslog_enqueued=2 syslog_processed=2 syslog_dropped=0`，检测指标 `events_evaluated=4 results_produced=3 results_deduplicated=1 outbox_published=3 p95_ms=0.206 within_budget=true`；设备拒绝 `FAILED`+告警、回读不一致 `ROLLED_BACK`+告警与对账指标 `reconciliation_differences=2`、超时 `RETRYING` 后删除数据面 Pod 经 `RecoverPending` 进入 `FAILED`（attempts=2）与终态审计均通过；关联产物写入 `.artifacts/staging-318/journey.env`。
2. **授权** `tests/e2e/staging-auth.sh`：14 项 PASS，包括缺失上下文 422 `TENANT_CONTEXT_REQUIRED`、非法角色 422 `ROLE_INVALID`、无角色/VIEWER/OPERATOR/AUDITOR 发布规则 403 `PERMISSION_DENIED`、VIEWER 只读 200、VIEWER/AUDITOR L3 403、OPERATOR 非法字段 422 `VAL_422`、OPERATOR 合法字段查看 L3 返回明文且 `auditStatus=PERSISTED`、双链校验通过、控制面审计记录存在 `device.sensitive.reveal`。
3. **Web** `tests/e2e/staging-web.sh`：已部署前端（本地 staging `VITE_AUTH_MODE=dev-headers` 构建）真实主链旅程 `6 passed`；六页五态/axe/安全回归按 CI 同口径对本地 Vite dev 服务执行 `85 passed`（OIDC 会话 mock 依赖 dev-server 的会话回退语义，见 §12.4；`BFF_PROXY_TARGET` 指向 staging 控制面）。
4. **恢复** `tests/e2e/staging-recovery.sh`：重启前双链 `valid=true`（控制面 39 / 区域 90）、`dataPlaneReachable=true partial=false rulesTotal=1`、规则发布记录 `count=1`、数据库计数 `events/results/actions/audits/outbox_pending=21|21|17|90|0`；控制面 `rollout restart` 后规则发布与双链保持；数据面 `rollout restart` 后持久计数保持 `21|21|17|91|0`、`outbox_pending=0`、双链仍 `valid=true`。

### 12.4 复验发现与修复

1. **本地 staging HTTP Pull 密钥配置缺失**：本地 staging 编排的 `tcgp-data-plane-secrets`（仓库忽略）缺少 `INGEST_PULL_URL`/`INGEST_PULL_SOURCE_ID`/`INGEST_PULL_INTERVAL`，导致 HTTP Pull fixture 未被拉取；补齐本地 Secret 后主链通过（未改仓库业务代码或 Chart）。
2. **staging 主链指标断言滞后于 M3 采集去重语义**：`tests/e2e/staging-journey.sh` 仍要求 `ingest.emitted>=4` 与 `events_evaluated>=4`，而 M3 起 Ingest 去重（`INGEST_DEDUP_TTL/INGEST_DEDUP_MAX_ENTRIES`）在入口合并重复 HTTP Pull 记录；已按 `tests/e2e/mainline-journey.sh` 当前口径修正为 `received>=4`、`emitted>=3`、`duplicates>=1`、`events_evaluated>=3`、`results_produced>=3`。
3. **本地 staging 前端认证构建模式**：M3-11 起生产构建默认走服务端会话；本地 staging 浏览器 smoke 使用受控测试身份头，需显式 `--build-arg VITE_AUTH_MODE=dev-headers`（仅本地 staging，生产/发布流水线仍不得传入），否则部署前端只显示“无法确认登录会话”。同时 `staging-web.sh` 将依赖 OIDC 会话 mock 的六页五态/axe/安全回归按 CI 同口径对本地 Vite dev 服务执行，与已部署前端旅程互补，避免用开发身份构建冒充 OIDC 会话结果。
4. **Helm 迁移 ConfigMap 角色范围测试滞后**：`scripts/release/test_helm.py::test_migration_configmaps_are_role_scoped` 仍断言控制面 2 个、区域 11 个迁移；已更新为当前 17/35，并保留/补充 V14～V17 控制面迁移、V29 告警映射与 V35 Outbox 索引等角色隔离断言，25 tests PASS。
5. **本地 registry 预置**：重建 k3d 集群后本地 registry 需预置 K3s 系统镜像（pause/coredns/local-path/busybox/metrics-server）与基础设施镜像，否则 kubelet/迁移 Job 拉取失败；该步骤属于本地 staging 编排环境，不影响 Chart/仓库运行时代码。

### 12.5 静态与生产 profile 约束回归

- `helm lint deploy/helm/*` PASS；`python3 scripts/release/test_helm.py` 25 tests OK；`python3 scripts/release/test_k3s_single.py` 8 tests OK；`python3 scripts/release/test_release_scripts.py` 9 tests OK；`python3 scripts/release/test_compose_prod.py` 5 tests OK；`python3 scripts/release/test_release_workflow.py` 8 tests OK；`preflight-production.sh CHECK_CLUSTER=0` PASS（仅静态渲染，目标集群检查 `SKIP`）。
- 原始日志：`.artifacts/staging-318/static-checks.log`、`.artifacts/staging-318/deploy-staging.log`、`.artifacts/staging-318/topology.txt`、`.artifacts/staging-318/migration-job-logs.txt`。

### 12.6 边界

- 本地单节点 k3d/K3s staging 复验只证明当前基线的 Helm 配置、迁移幂等、真实入口主链、授权/L3、Web 旅程/状态回归与 Pod 重启恢复可在本地标准组件复现；不等同于托管云/生产集群、多节点/跨 zone、真实 TLS/Ingress、企业 IdP/Vault/WORM、HA 或目标容量/SLO 验收（M6-02/M6-05/M6-06/M6-08）。
- 本地 staging 前端 `VITE_AUTH_MODE=dev-headers` 构建仅用于本地测试身份注入；禁止进入生产镜像或发布流水线（`test_release_workflow.py` 防护）。

## 13. v0.9.0 开发态收尾复验（2026-12-26，`main@8a2c383`，Issue #338）

> 本节验证当前应用代码基线（含 #335 G-01～G-17 内部缺口、#337 依赖与基础镜像批处理与 v0.9.0 Chart/制品）在本地单节点 k3d/K3s `tcgp-staging` 上的控制面 17→23 / 数据面 35→38 迁移升级、重复升级幂等与四类真实 smoke；目标环境、外部资源与生产硬指标仍归 M6。

| 项 | 内容 |
|---|---|
| 代码基线 | `main@8a2c383`（Release v0.9.0 提交；应用代码等价基线，本次复验未改业务代码、契约或迁移） |
| 运行环境 | 沿用本地单节点 k3d 集群 `tcgp-staging`（K3s v1.35.5+k3s1，1 server + 0 agent）；本地 `registry:2` 监听 `127.0.0.1:5000`，K3s `registries.yaml` 将 `docker.io`/`ghcr.io` 指向本地 registry |
| 本次构建镜像 digest | control-plane `sha256:22cf4e97b71b0b41d8de86f3290ec031804553d663a2de12841c76c71b780df0`、data-plane `sha256:d6d4dbdd9d6f4e905f8e034bf7bf96f90a31f3763fef46d6cfea15bc85809971`、frontend 本地 staging `VITE_AUTH_MODE=dev-headers` `sha256:e432e98646b01e0118148f9967521aeceeb4b998ffca5d81f135f9875451eaa0`；基础设施沿用 §12 既有 digest（flyway `sha256:90b1598d…`、postgres `sha256:a21b89cb…`、kafka `sha256:3e324d2b…`、python `sha256:8c37df45…`） |
| 部署命令 | `source .artifacts/staging-318/staging.env` 并以本次 digest 覆盖 `CONTROL_DIGEST`/`DATA_DIGEST`/`FRONTEND_DIGEST`/`FLYWAY_DIGEST`，设置空闲端口 `CONTROL_BASE=http://127.0.0.1:28080`、`DATA_BASE=http://127.0.0.1:28081`、`WEB_BASE_URL=http://127.0.0.1:28082` 后执行 `bash scripts/release/deploy-staging.sh`（三角色 Helm release + Flyway pre-upgrade hook + 四类 smoke）；日志与产物在 `.artifacts/staging-wrapup/`（仓库忽略） |
| 结论 | 升级前控制面 17 / 数据面 35，升级后控制面 V18–V23 与数据面 V36–V38 应用成功，达到 **23/38**；同 digest 后续 Helm revision 7–9 迁移 Job 输出 `Successfully validated 23 migrations` / `38 migrations` 与 `Schema "public" is up to date. No migration necessary.`；最终 Helm revision 9（Chart `tcgp-0.9.0`、appVersion `0.9.0`）与三镜像 digest 一致；四类 smoke 全部 PASS（`DEPLOY_RC=0`，详见 `.artifacts/staging-wrapup/deploy-staging.log`） |

### 13.1 集群、镜像与迁移

- 三个 release 均 `deployed`（revision 9，Chart `tcgp-0.9.0` / appVersion `0.9.0`）；Deployment 实际镜像与 Chart 渲染 digest 一致（control-plane/data-plane/frontend）；`postgres-0`、`kafka-0`、`pull-fixture`、三角色 Pod 与迁移 Job 均为 Running/Completed。
- 升级前 `flyway_schema_history` 控制面 17 / 数据面 35；升级本次新增控制面 V18–V23（`installed_on` 2026-12-26 05:59:43–05:59:45 UTC）、数据面 V36–V38（06:00:27 UTC），计数 **23/38** 全部 `success=t`；`tcgp_control` 37 张表、`tcgp_data` 39 张表；`tcgp_migrate` 与 `tcgp_app` 均 `rolsuper=f`、`rolbypassrls=f`。
- 重复部署幂等：后续同一 digest 的 Helm revision 7–9 迁移 Job 均输出 `Successfully validated 23 migrations` / `38 migrations`、`Current version of schema "public": 23/38`、`Schema "public" is up to date. No migration necessary.`。
- 已安装 NetworkPolicy：`tcgp-control-plane`、`tcgp-data-plane`、`tcgp-frontend` 与 staging-only `allow-data-plane-pull-fixture`（podSelector 限定 `tcgp.io/component=application`）。
- 空库/重复迁移脚本：`bash scripts/release/test-migrations.sh` PASS（控制面 23 / 数据面 38，空库与重复迁移两次、角色表隔离）。

### 13.2 四类真实 staging smoke

`scripts/release/deploy-staging.sh` 全流程 `DEPLOY_RC=0`（完整输出 `.artifacts/staging-wrapup/deploy-staging.log`）：

1. **真实主链** `tests/e2e/staging-journey.sh`：规则 `R-STAGING-001` 发布 `status=DISTRIBUTING desiredVersion=1`；Syslog UDP 重复投递 2 次 + HTTP Pull fixture 双入口幂等（event 3、唯一结果 1、Outbox/Kafka 3 条唯一结果发布）、两次审批 `APPROVED` 后回读 `EFFECTIVE`、设备身份加密持久化 3、成功终态审计 2、审批申请与通过审计 4、trace ID 保留；真实入口指标 `ingest received=536 emitted=4 duplicates=532 syslog_enqueued=2 syslog_processed=2 syslog_dropped=0`，检测 `events_evaluated=4 results_produced=3 results_deduplicated=1 outbox_published=3 outbox_failed=0 p95_ms=0.231 within_budget=true`；设备拒绝 `FAILED`+告警+终态审计，回读不一致 `ROLLED_BACK` + `reconciliation_differences=2` + 回滚告警，超时后删除数据面 Pod 经 `RecoverPending` 进入 `FAILED`（attempts=2）并写终态审计。
2. **授权** `tests/e2e/staging-auth.sh`：全部通过（缺失上下文 422、非法角色 422、无角色/VIEWER/OPERATOR/AUDITOR 发布规则 403、VIEWER 只读 200、VIEWER/AUDITOR L3 403、OPERATOR 非法字段 422、合法字段查看 L3 明文且 `auditStatus=PERSISTED`、双链校验通过、`device.sensitive.reveal` 审计存在）。
3. **Web** `tests/e2e/staging-web.sh`：已部署前端真实主链旅程 `6 passed`；六页五态/axe/安全回归（本地 dev 服务，含 OIDC 会话 mock）`101 passed`（1.3m）。
4. **恢复** `tests/e2e/staging-recovery.sh`：重启前 `dataPlaneReachable=true partial=false rulesTotal=1`、双链 `lengths=[71, 221]`、计数 `events/results/actions/audits/outbox_pending=39|39|31|221|0`、规则发布记录 `count=1`；重启控制面后规则发布与双链保持；重启数据面后持久计数 `39|39|31|222|0`、双链 `[71, 222]` 有效、`rulesTotal=1`。

### 13.3 复验发现与环境注意

1. **本地端口冲突（环境问题，非仓库缺陷）**：本机 `tcgp-dev` Compose 栈占用 `127.0.0.1:18080–18082`（control-plane/data-plane/algorithm），而 `deploy-staging.sh` 在未显式设置 `CONTROL_BASE/DATA_BASE/WEB_BASE_URL` 时会以相同端口启动 `kubectl port-forward` 且将输出重定向，导致转发生效失败后 smoke 误请求到 `tcgp-dev` 控制面（跨库审批返回 404）。复验时在 Helm 部署后使用空闲端口 `28080–28082` 启动 port-forward 并显式传入 `CONTROL_BASE/DATA_BASE/WEB_BASE_URL`，四类 smoke 全部通过；该问题未修改仓库脚本/Chart。
2. **本次未发现业务代码/迁移/配置缺陷**：控制面 23 / 数据面 38 迁移、重复部署幂等、授权/L3、Web 五态/axe、重启恢复与主链指标全部通过；非仓库环境限制与 §12.6 边界一致。

### 13.4 静态与边界

- 本基线 `python3 scripts/check_docs.py`、`helm lint deploy/helm/*`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_algorithm_deploy.py scripts/release/test_k3s_single.py scripts/release/test_release_scripts.py scripts/release/test_compose_prod.py scripts/release/test_release_workflow.py`（61 tests OK）、`make verify-strict` 与 `test-migrations.sh`（23/38）均 PASS（证据见 PR 与 `.artifacts/`，仓库忽略）。
- 原始日志：`.artifacts/staging-wrapup/build-images-2.log`、`.artifacts/staging-wrapup/deploy-staging.log`、`.artifacts/staging-wrapup/test-migrations.log`、`.artifacts/staging-wrapup/journey.env`、`.artifacts/staging-wrapup/recovery-enforcement-stats.json`、`.artifacts/staging-wrapup/pf-control.log`/`pf-data.log`/`pf-frontend.log`；历史 #318 证据仍在 `.artifacts/staging-318/`。
- 边界：本复验与 §12.6 相同，仅证明当前应用代码与 Chart 0.9.0 在本地单节点 K3s staging 的迁移升级、幂等、主链、授权/L3、Web 回归与重启恢复可复现；不等同于目标生产环境、真实外部资源、多节点/跨 zone、真实 TLS/Ingress、企业 IdP/Vault/WORM、HA 或目标容量/SLO 验收（M6-02/M6-05/M6-06/M6-08）。
