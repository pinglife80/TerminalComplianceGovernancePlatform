# 本地单节点 K3s staging 部署验证记录（#148）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-STG-K3S-001 |
| 验证日期 | M1：2026-12-22；M2-01 当前基线复验：2026-12-23（Asia/Shanghai） |
| 代码验证基线 | M1：`main@1787fb2691169465b870bbc0251f6bc267f24f6d`；M2-01 复验：`main@454b479e97a4627e8601df194c6de761319dcac5`（PR #233，含 staging 发现缺陷 #232 修复）；详见 §11 |
| 代码基线 CI | M1：main CI run [50961638892](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50961638892)；M2-01：#233 CI run [51258567384](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51258567384) 全绿 |
| 环境与授权 | 用户明确授权使用 k3d 容器化 K3s 作为 #148 实际部署验收环境；**本地单节点 K3s，不等同于托管云 staging** |
| 集群 | k3d v5.9.0 创建 `tcgp-staging` 集群；K3s `v1.35.5+k3s1`，1 个 server 节点、0 个 agent；kubectl v1.38.0；Helm v3.16.4；宿主机 Linux 6.8.0 x86_64、8 vCPU、30 GiB |
| 部署入口 | `scripts/release/deploy-staging.sh`（三角色 Helm release、不可变 digest、迁移 hook、四类真实 staging smoke） |
| 结论 | 本地单节点 K3s staging 部署、迁移、服务发现、NetworkPolicy、四类 smoke、重复迁移与生产 profile 前端 HPA/PDB/拓扑配置均验证通过；单节点等环境限制见 §8 |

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

> 本节仅覆盖本地单节点 k3d/K3s staging 的配置/迁移/主链/Web/恢复回归；目标主机/集群、真实 TLS/Ingress、企业 IdP/KMS 与容量/SLO 验收仍归 M4-08。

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
- 当前基线备份-恢复演练另见 [recovery-drill.md](recovery-drill.md) §4；目标环境部署、TLS、现场接入与 HA 归 M4-08，不提前宣称生产验收。
