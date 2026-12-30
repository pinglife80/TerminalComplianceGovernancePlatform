# 开发态功能与验证记录（原 Runbook §4.4–§4.66）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-DVR-001 |
| 版本 | V1.13 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.4 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-30） |
| 发布日期 | 2026-12-30 |
| 关联文档 | docs/runbook.md；docs/design/system-design.md；docs/m5-traceability.md；docs/playbook.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-28 | 从 docs/runbook.md 原 §4.4–§4.66 迁出开发态功能与验证记录，保留原章节编号与内容，作为历史开发/测试证据索引 | 开发者 | 文档治理 |
| V1.1 | 2026-12-28 | 新增 §4.67 归档 v0.11.2 发布 run/审批人/时间/digest 与 verify-release PASS 记录，以及 v0.11.2 后 BFF/门户增强基线（#375/#378） | 开发者 | 发布与增强基线 |
| V1.2 | 2026-12-28 | 新增 §4.68 记录 Task 29 规则发布提交人与审批人分离（V25/契约 1.4.0/422 SELF_APPROVAL_FORBIDDEN）与门户提交人展示 | 开发者 | 规则审批增强 |
| V1.3 | 2026-12-28 | 补充 §4.68 独立审批记录（V26/契约 1.5.0/`GET /api/v1/rules:releases/{releaseId}/approvals`/可选 comment）验证记录 | 开发者 | 规则审批增强 |
| V1.4 | 2026-12-28 | 新增 §4.69 记录门户规则治理审批意见与审批记录展示（#389）及验证证据 | 开发者 | 规则审批增强 |
| V1.5 | 2026-12-28 | 新增 §4.70 记录控制面幂等跨副本并发互斥（#393/V27 `api_idempotency_claim`）及验证证据 | 开发者 | 控制面幂等增强 |
| V1.6 | 2026-12-28 | 新增 §4.71 归档 v0.12.0 发布 run/审批人/时间/资产/固定 digest 与 verify-release PASS，更新 v0.12.0 门禁状态 | 开发者 | 发布与证据归档 |
| V1.7 | 2026-12-29 | 新增 §4.72 归档 v0.13.0 发布 run/审批人/时间/资产/固定 digest 与 verify-release PASS | 开发者 | 发布与证据归档 |
| V1.8 | 2026-12-29 | 新增 §4.73 归档 v0.13.1 发布 run/审批人/时间/资产/固定 digest 与 verify-release PASS（含 #403/#404 控制面内部 mTLS 修复） | 开发者 | 发布与证据归档 |
| V1.9 | 2026-12-29 | 新增 §4.74 记录项目文档全量复审与状态同步（P0/P1 漂移修正、ADR-0018、边界与遗留建议） | 开发者 | 文档治理 |
| V1.10 | 2026-12-29 | 新增 §4.75 记录 Helm 形态 E/A/B/C 内部 mTLS/API Key 证书与 Secret 装配（#410）及 mvnw 入库评估结论 | 开发者 | 部署与安全 |
| V1.11 | 2026-12-29 | 新增 §4.76 记录 control-plane Maven Wrapper 入库（#413）与 CI wrapper 缓存配置结论 | 开发者 | 构建与 CI |
| V1.12 | 2026-12-29 | 新增 §4.77 记录 README/Runbook/用户使用手册重构（#415）、缺失页面脱敏截图补充与文档验证 | 开发者 | 文档治理 |
| V1.13 | 2026-12-30 | 新增 §4.78 记录五形态 one-stop“部署即验证”（参数元数据/profile、`tcgp-deploy.sh`/`verify-deployment.sh`、Runbook V4.1 六段式）及自动化测试证据 | 开发者 | 部署运维 |

## 目的与范围

- **目的**：保留 M3/M4/M5 开发态功能说明、验证命令、证据与受控边界，供审计追溯、问题定位与历史验收引用；**不构成生产运维步骤或目标环境验收结论**。
- **范围**：原 `docs/runbook.md` §4.4–§4.66 全部内容，章节编号保持不变。
- **边界**：本文件中的 `§4.4`–`§4.66` 引用指本文件；其余 `§x` 章节引用沿用原开发记录写法，可能指系统设计对应章节或现行 [runbook.md](runbook.md) 对应主题，按上下文判读；生产运维、部署、回滚、巡检与告警处置一律按现行 runbook.md 执行。
- **事实源**：现行运维手册 [docs/runbook.md](runbook.md)、[系统设计方案](design/system-design.md)、[playbook.md](playbook.md) 与 `规范/`。

## 4. 开发态功能与验证记录（原 §4.4–§4.66）

### 4.4 名单高级能力（M3-04 开发态）

数据面 `internal/lists` 提供名单高级能力：精确/通配/正则/CIDR 匹配、默认 10 万条目阈值布隆过滤器（版本随名单版本重建、命中后仍精确复核）、CSV/TSV/JSON/XLSX 批量导入与 `CREATE/UPDATE/SKIP` 逐行错误回执（错误仅含行号与原因，不回显 L3 明文）、生效窗口/到期回收、自动拉黑与动态解封、按名单版本 DEK + 目标区域 KEK 封装跨域信封加密（非目标区域无法解封，DEK 轮换后历史条目可读）以及哈希链审计。

- 启用方式（仅本地/专用测试环境）：设置 `LISTS_ENABLED=true`，并按需设置 `LISTS_REGION_KEY_ID`（默认区域 KEK）或 `LISTS_REGION_KEY_IDS`（`regionId=keyId;regionId=keyId` 多区域 KEK 映射；区域须为 UUID、keyId 仅允许字母/数字/`-`/`_`/`.` 且 1–128 字节，重复或格式非法启动 fail-closed；解析优先级：显式映射 > `LISTS_REGION_KEY_ID` 默认 > `regionId` 回退；两者同时配置启动失败。本地 Compose 开发拓扑使用 `LISTS_REGION_KEY_ID=region-local-l3` 单 KEK 演示，见 §4.6；目标环境 Vault/KMS 密钥域接入与联合现场验证纳入 M6 生产级验收）。配置 `POSTGRES_DSN` 时自动使用 PostgreSQL Store（`lists.NewPostgresStore`，持久化名单/条目密文/区域封装 DEK/导入回执，数据面重启后保留）与区域审计链日志（`lists.NewPostgresAuditLog`，名单变更写入 `audit_record` 链域 `region:<regionId>`，复用 `regionaudit.Writer` 与 `/api/v1/audit-records:verify` 校验口径）；未配置 `POSTGRES_DSN` 时回退进程内 Store 与内存审计链（仅单元测试/临时本地调试）。`V12__lists.sql` 与 `V15__lists_persistence_rls.sql`（及 Helm Chart 迁移副本）已同步：`list`/`list_import_report` 读取按租户隔离、写入要求归属区域与会话 `tcgp.region_id` 一致，`list_entry`/`list_version_key` 维持严格 `(tenant_id, region_id)` 隔离；每次读写均在事务内设置 `tcgp.tenant_id`/`tcgp.region_id`，条目仅落库 `value_cipher` 与 `value_hmac`。端点：`GET/POST /api/v1/lists`、`GET /api/v1/lists/{listId}`、`GET /api/v1/lists/{listId}/entries`、`POST /api/v1/lists/{listId}/entries:batch`、`POST /api/v1/lists/{listId}/entries:import`（`XLSX` 的 `content` 为工作簿 base64，支持 data URL 前缀）、`POST /api/v1/lists/{listId}/entries:unblock`、`POST /api/v1/lists/{listId}/entries:revoke`（§11.4 应急批量撤销：`all=true` 撤销全部 ACTIVE 条目或按 `entryIds` 批量撤销，二者互斥且 `reason` 必填，目标区域副本一次性置为 `DISABLED`、推进名单版本并写入 `list.entries.revoke` 审计）、`POST /api/v1/lists/{listId}/dek:rotate`、`DELETE /api/v1/lists/{listId}`（G2-18 名单停用，软删除语义：状态置 DISABLED、版本递增并写审计，条目不物理删除；停用后不再参与匹配，重复停用幂等）、`POST /api/v1/lists:reclaim`；写操作要求 `ADMIN`/`OPERATOR` 与 `X-User-Id`。进程启动后每 30 秒自动执行分片到期回收（`lists-expiry-reclaim`），手动 `:reclaim` 端点保留用于运维触发；条目删除语义统一为 `entries:revoke` 置 DISABLED 或 `entries:unblock` 动态解封，不物理删除 L3 索引与密文。
- 匹配索引缓存（系统设计 §5.6）：本地按 `(tenant, region, listId)` 维护有界 LRU（`LISTS_CACHE_SIZE`，默认 128），缓存解封后的匹配索引/布隆过滤器并以名单 `version` 判新，版本不一致即失效重建；解封明文仅存在区域进程内存，不落盘、不写入 Redis。可选 Redis 跨副本同步：`LISTS_REDIS_ADDR`（`host:port`，为空禁用）、`LISTS_REDIS_PASSWORD` 或 `LISTS_REDIS_PASSWORD_FILE`（仅 Secret 注入）、`LISTS_REDIS_DB`（0–15，默认 0）；名单版本变更时写入 Redis Hash `tcgp:lists:versions:<tenant>:<region>` 字段 `listId=version` 并向 `tcgp:lists:invalidate:<tenant>:<region>` 发布 `{listId,version}` 失效事件，各副本订阅后仅删除不高于事件版本的本地缓存（旧事件不误删新版本），断线自动重连。本地 Compose 已为 data-plane 配置 `LISTS_CACHE_SIZE=128` 与 `LISTS_REDIS_ADDR=redis:6379`（`depends_on` Redis 健康），目标环境可选接托管 Redis。
- 本地验证：
  ```bash
  cd data-plane
  go test -race -count=1 -v ./internal/lists/...
  # 真实 PostgreSQL 持久化、RLS 与区域审计链集成测试（需非超级用户且 NOBYPASSRLS 账号，如本地 init_roles.sql 的 tcgp_migrate/tcgp_app；未设置时自动跳过）
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 -run 'TestPostgresStoreLifecycleAndRLSIsolation|TestPostgresAuditLogPersistsRegionalChain' -v ./internal/lists/...
  python3 scripts/contract_check.py --strict
  ```
  覆盖 10 万条目布隆过滤、四种匹配、CSV/TSV/JSON/XLSX 导入与错误回执、生效窗口/到期回收、跨域信封加密与 DEK 轮换、名单条目批量撤销（ALL/IDS、跨目标区域副本计数、幂等、原因与审计链）、租户/区域隔离与审计链校验；缓存相关测试覆盖本地 LRU 容量淘汰/版本判新/失效事件不误删新版本（`TestIndexCacheLRUVersionAndInvalidation`）、写操作触发版本失效通知（`TestServiceCacheInvalidationNotifiesOnVersionChange`）、Redis RESP 版本 Hash + Pub/Sub 失效事件（`TestRedisCacheSyncNotifyWritesVersionHashAndPublishes`、`TestRedisCacheSyncSubscribeReceivesInvalidation`）与失效通知超时有界；`TestParseRegionKeyIDs` 与 `TestServiceRegionKeyMappingAndFallback` 覆盖 `LISTS_REGION_KEY_IDS` 解析校验（UUID/keyId 字符/长度/重复 fail-closed）及显式映射 > 默认 KEK > regionId 回退；集成测试进一步验证 PostgreSQL 重启后重载、（V15 策略下）跨区域目标名单匹配、版本密钥按区域隔离、冲突语义与 RLS 反例（会话区域 A 原始插入区域 B 条目被 42501 拒绝），以及名单审计写入区域 `audit_record` 链（`list.created/list.entries.batch/list.entries.import/list.dek.rotate/list.entry.unblock`）、详情不含 L3 明文、`Verify` 重算通过、跨租户不可见与篡改检测；契约见 `contracts/openapi/lists.yaml`。
- 边界：目标环境 Vault/KMS 密钥域接入与真实多 KEK 轮换现场、真实跨域信封传输与目标环境跨域审计链联合验证仍纳入 M6 生产级验收；本地固定测试 KEK 与 Compose 单 KEK 演示不得用于生产，不宣称外部威胁情报接入已完成。

### 4.5 联邦查询下推（M3-05 开发态）

中心 `POST /api/v1/regions/{regionId}/query`（需 `Idempotency-Key`、租户/区域上下文与 `DEVICE_READ` 权限）将聚合查询下推到目标区域数据面 `POST /api/v1/federation/query`；区域在只读事务中设置租户/区域 RLS 后执行聚合 SQL，仅返回 `total/pass/fail/unknown/byRiskLevel/byRule` 聚合结果，响应不含设备、IP、MAC、主机名等明细字段；跨租户/跨区域或请求体作用域与请求头不一致返回 403 `AUTHZ_403`，控制面拒绝写 DENY 审计、成功写 `federation.query` 审计，超时返回 504 `TIMEOUT_504`、依赖失败返回 503 `DEP_503`，非法过滤返回 422 `VAL_422`。

- 本地验证：
  ```bash
  cd data-plane && go vet ./internal/federation/... && go test -race -count=1 ./internal/federation/...
  cd control-plane && mvn -B -Dtest='FederationControllerIntegrationTest,DataPlaneClientTest,ControllerOpenApiContractTest' test
  python3 scripts/contract_check.py --strict
  ```
  契约见 `contracts/openapi/federation.yaml`；真实 PostgreSQL RLS 聚合集成测试需提供 `TEST_POSTGRES_DSN`，未提供时自动跳过（2026-12-24 已用临时 PostgreSQL 16 + `tcgp_migrate` 验证 `TestPostgresStoreAggregatesWithTenantAndRegionIsolation` 通过）。
- 边界：本地单测/集成验证下推聚合无明细、租户/区域拒绝与超时/失败行为；真实多区域网络、目标环境 RLS 账号隔离与容量/性能专项验收纳入 M6 生产级验收。

### 4.6 门户治理运营页面与控制面 BFF（M3-12 开发态）

M3-12 在门户补齐 M3-03/M3-04/M3-05 的治理运营页面及控制面 BFF 转发，页面只调用控制面 `/api/v1/**`，不直连区域数据面，权限不足与越域由服务端返回 403 并写入审计：

| 页面 | 路径 | 所需权限 | 说明 |
|---|---|---|---|
| 规则治理（增强） | `/rules` | `rule:read` / `rule:write` | 发布支持 `rolloutMode`（灰度/增量/定时）、1–100 灰度比例与生效窗口；展示 `PAUSED` 自动暂停提示及 `rule.release.paused` 审计入口 |
| 策略管理 | `/policies` | `policy:read` / `policy:write`（仅 ADMIN） | 策略列表/详情、创建/编辑、启停与区域/设备组绑定（生效窗口）；展示优先级、动作/审批覆盖、匹配规则/风险与冲突语义；写操作提示 `policy.create` / `policy.update` / `policy.binding.add` 审计；仅展示当前区域绑定视图，跨区域 403/404 |
| 名单管理 | `/lists` | `list:read` / `list:write` | 列表/详情只展示脱敏占位与 HMAC 索引；创建（作用域/生效窗口/到期）、批量导入（CSV/TSV/JSON/XLSX base64）与错误回执、按条目/值解封、应急批量撤销（全部 ACTIVE 或按条目 ID 列表，原因写审计）、DEK 轮换、到期回收；导出脱敏 CSV（`list:read`，仅 `***` 与 HMAC，最多 10000 条并返回截断头） |
| 区域态势与联邦聚合 | `/federation` | `device:read` | 仅展示 `total/pass/fail/unknown`、风险级别与规则聚合，不请求或展示任何明细；区分 403/422/503/504 并提示审计链接 |
| 区域自治对账 | `/autonomy` | `rule:read` / `rule:write`（对账与冲突确认） | 展示在线/离线/差异状态、缓存版本、连续失败、离线缓冲、版本差异与待确认冲突；支持导出差异 CSV（`autonomy.diff.export` 审计）；对账与冲突人工确认二次确认并提示 `autonomy.reconcile` / `autonomy.conflict.confirm` 审计 |
| 用户与权限管理（只读） | `/access` | `access:read`（仅 ADMIN） | IdP 组映射模式只读展示当前身份/数据范围、四角色权限矩阵、OIDC 组→角色映射与 MFA 约束；不提供用户 CRUD/口令存储，不返回跨租户用户、令牌或 L3 明文；非 ADMIN 请求返回 403 并写 DENY 审计 |
| 态势总览 | `/overview` | `report:read` / `device:read` / `alert:read` | 四项 KPI（合规率/在线终端/未闭环告警/处置成功率）、区域地理分布（区域聚合快照）、设备类型分布（设备列表画像样本）、合规趋势（近 7 个 24 小时滚动窗口报表）与实时告警流（复用 SSE 失效刷新）；仅展示聚合计数与脱敏摘要，不展示设备/IP/主机名或 L3 明文 |
| 模型治理 | `/models` | `model:read` / `model:write`（仅 ADMIN） | 模型列表与详情（版本、路由、灰度设备组/比例、离线指标与漂移记录）；ADMIN 可注册版本（不可覆盖）、灰度/生产发布、回滚、记录 PSI/KL 漂移与解析设备组路由；写操作携带 `Idempotency-Key` 并写 `model.register/model.publish/model.rollback/model.drift.record` 审计；只读角色禁用写操作 |
| 审计查询与归档导出（增强） | `/audit` | `audit:read` / `audit:archive`（仅 ADMIN）/ `audit:archive:delete`（仅 ADMIN）/ `audit:export` | 原有审计查询与哈希链校验之外，新增归档校验状态、归档清单、删除证明列表；立即归档（仅 ADMIN）、到期删除审批（必填审批编号与用途，仅 ADMIN）、审计导出（沿用当前筛选条件，必填审批编号与用途，展示水印/HMAC-SHA256 签名/链域根哈希/导出记录预览） |

- 控制面 BFF（写请求强制 `Idempotency-Key`，审计不记录导入内容/条目明文/解封原因）：
  - `GET/POST /api/v1/lists`、`POST /api/v1/lists:reclaim`、`GET /api/v1/lists/{listId}`、`GET /api/v1/lists/{listId}/entries`、`GET /api/v1/lists/{listId}/export`（text/csv，脱敏占位 + HMAC，不返回明文，最多 10000 条并返回 `X-TCGP-Export-Rows/Total/Truncated/Limit` 头；数据面审计 `list.entries.export`、控制面审计 `list.export`）、`POST /api/v1/lists/{listId}/entries:import`、`POST /api/v1/lists/{listId}/entries:unblock`、`POST /api/v1/lists/{listId}/entries:revoke`（`list:write`，审计 `list.entries.revoke` 仅记录模式/请求数/撤销副本数/版本，不记录条目明文或原因）、`POST /api/v1/lists/{listId}/dek:rotate`；审计动作 `list.create`、`list.export`、`list.entries.import`、`list.entry.unblock`、`list.entries.revoke`、`list.dek.rotate`、`lists.reclaim`。
  - `GET/POST /api/v1/policies`、`GET/PUT /api/v1/policies/{policyId}`、`POST /api/v1/policies/{policyId}/bindings`（读 `policy:read`，写 `policy:write` 仅 ADMIN；审计 `policy.create`、`policy.update`、`policy.binding.add`；策略/绑定表迁移 `V8__policy.sql` 已同步 Helm；`GET /api/v1/rules:desired-state` 同时返回当前区域生效策略供数据面 rulesync 热替换）；契约见 `contracts/openapi/policies.yaml`。
  - `GET /api/v1/regions/{regionId}/autonomy/status`、`GET .../autonomy/diff`（`rule:read`，text/csv 差异导出）、`POST .../autonomy/reconcile`（ADMIN）、`POST .../autonomy/conflicts/{ruleId}:confirm`（ADMIN，幂等）；审计动作 `autonomy.reconcile`、`autonomy.diff.export`、`autonomy.conflict.confirm`，跨区域返回 403 + DENY 审计。契约见 `contracts/openapi/autonomy.yaml`。
  - `GET /api/v1/auth/access`（新增权限 `access:read`，仅 ADMIN）：返回当前租户/区域上下文的用户标识、角色、有效权限、内置角色-权限矩阵、OIDC 组映射与 MFA 约束（只读）；`Cache-Control: no-store`，不返回 client secret/口令/令牌/跨租户用户/L3 明文；契约见 `contracts/openapi/auth.yaml`。
- 本地 Compose：`deploy/compose/docker-compose.dev.yml` 的 data-plane 已设置 `LISTS_ENABLED=true`、`LISTS_REGION_KEY_ID=region-local-l3`、`AUTONOMY_ENABLED=true`、`AUTONOMY_SNAPSHOT_DIR=/tmp/autonomy`（`AUTONOMY_CONTROL_PLANE_URL` 复用 `DEMO_CONTROL_PLANE_URL`）且配置 `POSTGRES_DSN`，因此名单走 PostgreSQL Store 与区域审计链（`V12`/`V15` 迁移与 `audit_record`，重启数据面后名单与条目保留）并使用单 KEK 演示；已通过创建名单/写入条目→重启数据面→读取名单与条目持久化冒烟，以及名单操作写入 `audit_record`（`list.created`/`list.entries.batch`）后 `GET /api/v1/audit-records:verify` 返回 `valid=true` 冒烟；控制面 BFF 真实链路（带 `Idempotency-Key` 经 `18080` 创建/批量/导入含重复行错误回执/查询）已验证写入 PostgreSQL 且区域审计链校验 `valid=true`。支持通过 `LISTS_REGION_KEY_IDS` 配置区域 KEK 多映射（单测与信封测试覆盖；开发 Compose 仍以单 KEK 演示）；Vault/KMS 密钥域接入与真实跨域联合验证仍纳入 M6 生产级验收，不得用于生产。
- 本地验证：
  ```bash
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build
  cd frontend && pnpm test:e2e:states   # 含 M3-12 页面场景、OIDC 角色/CSRF/幂等与 axe 扫描
  cd control-plane && mvn -B -Dtest='ListControllerIntegrationTest,PolicyControllerIntegrationTest,RegionAutonomyControllerIntegrationTest,AccessControllerIntegrationTest,ApiKeyControllerIntegrationTest,ApiKeyMtlsIntegrationTest,ApiKeyServiceTest,ControllerOpenApiContractTest,PermissionCatalogTest,DataPlaneClientTest' test
  python3 scripts/contract_check.py --strict
  ```
- 边界：M3-08 报表/订阅页面 `/reports` 已随 M3-08 接入（见 §4.8）；策略管理页面 `/policies` 与策略期望状态下发/数据面热替换见 §4.11；用户/权限管理页面 `/access` 已按 IdP 组映射模式以只读角色矩阵/组映射概览接入（不提供用户 CRUD 与口令存储）；用户增删改与组成员关系由企业 IdP 管理，正式豁免记录见 [ADR-0011](adr/0011-user-management-idp-exemption.md)；角色维持内置 4 类与固定权限矩阵、不提供平台内自定义角色 CRUD 的口径收敛见 [ADR-0014](adr/0014-builtin-roles-idp-mapping.md)（G-14，受控偏差）；机器 API Key 已通过控制面 `auth:api_key:manage` 管理接口与 `X-Api-Key` 认证路径补齐（见 §1 与 §4.10；生产 mTLS 证书透传与现场轮换联调归 M6）；平台内人员 CRUD 已按 ADR-0011/ADR-0014 收敛为不在平台内提供（受控偏差）；目标环境 OIDC IdP 现场联调归 M6 生产级验收。

### 4.7 审计冷热归档、根哈希锚定与导出（M3-07 开发态）

M3-07 在数据面新增 `internal/auditarchive`，实现审计热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）分层、每日根哈希锚定、归档校验、失败有界缓冲与告警；控制面新增锚点接收/连续性校验、归档 BFF 代理与审计导出（带审批/用途/水印/签名）。

- 开发态配置（数据面）：`AUDIT_ARCHIVE_ENABLED=true`、`AUDIT_ARCHIVE_STORE`（`file` 默认本地文件系统 WORM 替身，`s3` 为 S3 兼容 Object Lock/WORM 桶）、`AUDIT_ARCHIVE_WORM_DIR`（文件系统 WORM 替身目录）、`AUDIT_ARCHIVE_STATE_DIR`（失败缓冲 `pending.json`）、`AUDIT_HOT_RETENTION_DAYS`（默认 180）、`AUDIT_ARCHIVE_RETENTION_YEARS`（默认 3，仅允许 1 或 3）、`AUDIT_ARCHIVE_INTERVAL`（默认 24h；本地 Compose 开发态为 5m 便于验证）、`AUDIT_ARCHIVE_MAX_BATCH`（默认 5000）、`AUDIT_ARCHIVE_MAX_PENDING`（默认 100）、`AUDIT_ARCHIVE_CONTROL_PLANE_URL`（默认复用 `DEMO_CONTROL_PLANE_URL`）。控制面导出签名密钥 `TCGP_AUDIT_EXPORT_SIGNING_KEY` 仅通过环境变量/Secret 注入，缺失时导出返回 503 `DEP_503`，不得写入仓库或明文提交；控制面 BFF 对归档运行/校验使用独立长超时（`app.data-plane.long-read-timeout-ms`，默认 30000ms），避免与数据面向控制面上报锚点的 3s 超时形成等时竞态；控制面数据库连接池 `validation-timeout=1000ms`（小于 `connection-timeout=3000ms`）以限制数据库重启后坏连接校验阻塞。
- S3 兼容 WORM 桶配置（`AUDIT_ARCHIVE_STORE=s3`）：`AUDIT_ARCHIVE_S3_ENDPOINT`（S3 兼容 path-style 端点，如 `https://minio.internal:9000`）、`AUDIT_ARCHIVE_S3_REGION`（默认 `us-east-1`）、`AUDIT_ARCHIVE_S3_ACCESS_KEY`、`AUDIT_ARCHIVE_S3_SECRET_KEY` 或 `AUDIT_ARCHIVE_S3_SECRET_KEY_FILE`（必填其一，Secret 文件优先，不写日志）、可选 `AUDIT_ARCHIVE_S3_SESSION_TOKEN`/`AUDIT_ARCHIVE_S3_SESSION_TOKEN_FILE`、`AUDIT_ARCHIVE_S3_OBJECT_LOCK_MODE`（`GOVERNANCE` 默认或 `COMPLIANCE`）、`AUDIT_ARCHIVE_S3_BYPASS_GOVERNANCE`（默认 `true`，仅 `GOVERNANCE` 下删除到期对象时附加 `x-amz-bypass-governance-retention`；`COMPLIANCE` 下不发送）、`AUDIT_ARCHIVE_S3_AUTO_CREATE_BUCKETS`（默认 `false`；仅本地验证可在初始化时创建带 Object Lock 的 `audit-archive`/`audit-anchor`/`audit-deletion-proof` 桶）、`AUDIT_ARCHIVE_S3_TIMEOUT`（默认 `10s`）。适配器 `internal/auditarchive/s3.go` 使用 AWS SigV4 签名、`If-None-Match: *` 条件写入、写入时携带 `x-amz-object-lock-mode` 与 `x-amz-object-lock-retain-until-date`（当前时间 + 1/3 年）、同校验和幂等读取校验、不同内容返回 `ErrObjectExists`、禁止覆盖；目标桶的保留策略/版本控制/生命周期与凭证由 Secret 提供，真实 WORM 桶验收纳入 M6 生产级验收。验证：`cd data-plane && go test -race -count=1 ./internal/auditarchive/... ./internal/config/...`。
- 本地 Compose：`deploy/compose/docker-compose.dev.yml` 已为 data-plane 启用上述归档变量，为 control-plane 注入本地演示用导出签名密钥（仅开发态，禁止用于共享/生产）；本地默认使用文件系统 WORM 替身（只追加、只读、同校验和幂等、禁止覆盖），可切换 `AUDIT_ARCHIVE_STORE=s3` 对接本地 S3 Object Lock 兼容服务；生产对象存储/WORM 桶验收纳入 M6 生产级验收。
- 归档行为：每次任务先重试失败缓冲，再导出 `occurred_at <= now - hotRetentionDays` 且未归档的连续序号记录为 `CSV_GZ`（每行带固定水印列），写入 WORM 桶 `audit-archive`（对象 + `.manifest.json` 清单）并回写 `audit_archive_index`（`from_seq/to_seq`、`root_hash`、对象校验和、`retention_years`、`delete_after`）；归档对象不可覆盖，同路径同校验和幂等。
- 到期删除审批与删除证明（`V16__audit_archive_deletion.sql`）：`POST /api/v1/audit:archives:delete`（控制面需 `audit:archive:delete`，仅 ADMIN；必填 `approvalId` 与 `purpose`，写 `audit.archive.delete` 审计）代理数据面 `POST /api/v1/audit-archives:delete`。数据面清理 `delete_after<=now` 的归档对象（归档对象 + `.manifest.json`，索引标记 `deleted_at`/`deletion_proof_id`）及已归档且超过热保留期的**链首连续前缀**热记录；在数据库事务内复核热删除计数与检查点哈希后删除 `audit_record` 前缀、标记归档已删除，并生成不可变 WORM 删除证明对象（桶 `audit-deletion-proof`，路径 `proofs/<tenant>/<region>/<proofId>.json`，含 `deletedArchives` 哈希清单、`hotPurge` 检查点 `(checkpointSeq/checkpointHash)` 与受影响 `anchorSnapshots`）后写入 `audit_archive_deletion_proof` 索引；无到期内容时返回 `executed=false` 且不生成证明。`GET /api/v1/audit:deletion-proofs`（`AUDIT_READ`）查询删除证明索引。热链校验从最新删除检查点后继续并保持链长度/根哈希连续；归档校验会校验删除证明对象与索引一致、已删除归档由证明覆盖，并在锚点哈希无法由热链/归档重算时回退删除证明中的锚点快照。真实对象存储 WORM 桶接入、审批流系统对接与跨境/留存现场验证仍纳入 M6 生产级验收；本地文件系统 WORM 删除替身仅用于开发态验证。
- 有界缓冲与告警：归档、锚定或锚点上报失败时写入本地 `pending.json` 有界缓冲（超限丢弃最旧并告警 `AUDIT_ARCHIVE_BUFFER_FULL`），同时向统一告警服务写入 `AUDIT_ARCHIVE_FAILED` / `AUDIT_ANCHOR_REPORT_FAILED`（CRITICAL）；下一次任务按操作幂等重试。源数据仍在 `audit_record`，缓冲不保存 L3 明文。
- 每日根哈希锚定：锚定前校验当前区域审计热链；通过后写入 WORM `audit-anchor` 对象与 `audit_archive_anchor`（链长度、根哈希、前序锚点日期/根哈希、`reported_to_center`），并上报控制面 `POST /api/v1/audit:region-anchors`（数据面以 `X-Roles: ADMIN` 与确定性 `Idempotency-Key` 发送）。控制面写入 `region_audit_anchor` 摘要索引并校验跨日连续性/同长度根哈希/回退；冲突返回 409、写 `audit.anchor.report` DENY 审计并触发 `AUDIT_ANCHOR_CONFLICT`（CRITICAL）告警。
- 控制面 BFF/接口（均要求租户/区域上下文与 RBAC）：
  - `GET /api/v1/audit:archives`（`AUDIT_READ`）查询归档索引；`POST /api/v1/audit:archives:run`（`AUDIT_ARCHIVE`，仅 ADMIN）触发归档/锚定/重试并写 `audit.archive.run` 审计；`GET /api/v1/audit:archives:verify`（`AUDIT_READ`）校验热链、归档对象校验和/内容链/水印、删除证明与锚点连续性/热链匹配。
  - `POST /api/v1/audit:archives:delete`（`audit:archive:delete`，仅 ADMIN；`approvalId`/`purpose` 必填）执行到期清理并保留删除证明，写 `audit.archive.delete` 审计；`GET /api/v1/audit:deletion-proofs`（`AUDIT_READ`）查询删除证明索引。
  - `GET /api/v1/audit:region-anchors`（`AUDIT_READ`）查询中心锚点与连续性结果；`POST /api/v1/audit:region-anchors`（`AUDIT_ARCHIVE`，数据面上报）接收锚点摘要。
  - `POST /api/v1/audit:export`（`AUDIT_EXPORT`，`approvalId` 与 `purpose` 必填）导出匹配记录，返回 `watermark`、`signatureAlgorithm=hmac-sha256`、`signature`、控制面/区域链域根哈希 `chainRoots` 与逐条水印；导出行为写入 `audit.export` 审计（含审批编号/用途/导出 ID/签名，不含 L3 明文）；超过 `AUDIT_EXPORT_MAX_RECORDS`（默认 5000）返回 422。
  - 契约见 `contracts/openapi/audit.yaml`；控制面迁移 `V4__region_audit_anchor.sql` 与数据面迁移 `V13__audit_archive.sql`、`V16__audit_archive_deletion.sql` 已同步 Helm Chart 迁移副本。
- 门户 `/audit`：在原有审计查询与哈希链校验之外，接入 M3-07 归档管理面板——聚合归档校验状态（热链长度/归档/锚点/删除证明计数与问题列表）、区域根哈希锚点连续性（`GET /api/v1/audit:region-anchors`，锚点连续/异常、最新锚点日/链长度与锚点列表）、归档清单（归档日期/序号范围/对象键/校验和/保留期/可删除时间/状态）、删除证明列表（审批编号/用途/执行人/删除归档数/热清理检查点/证明对象）；`audit:archive` 可触发立即归档，`audit:archive:delete` 可填写审批编号与用途执行到期删除，`audit:export` 可按当前筛选条件导出审计并展示水印、签名、链域根哈希与导出记录预览（仅预览前 20 条并提示总数）。所有写操作沿用控制面 BFF 的 `Idempotency-Key`、OIDC CSRF 与租户/区域范围校验。
- 本地验证：
  ```bash
  cd data-plane && go vet ./... && go test -race -count=1 ./internal/auditarchive/...
  # 真实 PostgreSQL 删除审批/删除证明/检查点续验集成测试（需非超级用户且 NOBYPASSRLS）
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 -run 'TestPostgresArchiveAnchorAndVerify' ./internal/auditarchive/...
  cd control-plane && mvn -B -Dtest='RegionAuditAnchorServiceTest,AuditExportServiceTest,AuditArchiveControllerIntegrationTest,PermissionCatalogTest,DataPlaneClientTest,ControllerOpenApiContractTest' test
  cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm test:e2e:states
  bash scripts/release/test-migrations.sh
  python3 scripts/contract_check.py --strict
  # Compose 开发态冒烟（ADMIN）
  curl -sS -X POST "$CONTROL_URL/api/v1/audit:archives:run" \
    -H "Idempotency-Key: smoke-audit-archive-1" -H "X-Tenant-Id: $TENANT" \
    -H "X-Region-Id: $REGION" -H "X-Roles: ADMIN" -H "X-User-Id: smoke-admin"
  curl -sS "$CONTROL_URL/api/v1/audit:archives:verify" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H "X-Roles: AUDITOR" -H "X-User-Id: smoke-auditor"
  curl -sS "$CONTROL_URL/api/v1/audit:region-anchors" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H "X-Roles: AUDITOR" -H "X-User-Id: smoke-auditor"
  ```
- 边界：文件系统 WORM 与本地哈希锚定仅为开发态替身；到期删除审批与删除证明已在本地替身链路实现并通过单测/PG 集成测试（含热链检查点续验与归档删除证明覆盖），但目标对象存储/WORM 桶（S3 Object Lock 等）、真实审批流系统对接、跨境/留存策略现场验证、真实多区域锚点连续性演练纳入 M6 生产级验收；审计导出签名密钥须由目标环境 Secret 管理并轮换。

### 4.8 运营报表、区域对比与订阅（M3-08 开发态）

M3-08 在数据面新增 `internal/reporting` 只读聚合包，在控制面新增报表 BFF、聚合快照、订阅调度与失败重试、报表导出及门户页面 `/reports`，按租户/区域/规则维度出具合规率、覆盖率、处置率、误报率与同租户区域对比；全部响应仅含聚合指标，不含设备、IP、MAC、主机名等明细，不做自定义 BI 建模与对外数据开放。

- 数据面：`GET /api/v1/reports/compliance`（要求 `X-Tenant-Id`/`X-Region-Id`，角色 ADMIN/OPERATOR/AUDITOR/VIEWER）在只读事务（`ReadOnly`）内设置 `tcgp.tenant_id`/`tcgp.region_id` 后由 RLS 约束聚合 `device`/`compliance_result`/`action`/`alert`；支持 `from`/`to`（RFC3339，默认最近 24h，范围 ≤366 天）、`timezone`（IANA，默认 `Asia/Shanghai`）、`ruleId`（≤128），返回 `summary` 与按 `(rule_id, rule_version)` 聚合的 `byRule`。指标口径在响应 `metricDefinitions` 中声明：
  - 合规率 = PASS / (PASS+FAIL+UNKNOWN)；覆盖率 = 窗口内有检测结果的设备数 / 区域未删除设备总数；
  - 处置率 = EFFECTIVE / (EFFECTIVE+FAILED+ROLLED_BACK)；
  - 误报率 = 被独立标记为误报的 FAIL 结果数 / FAIL 结果总数（`compliance_result.false_positive=true` 且原 `verdict=FAIL`，来自 UC-05 独立误报标记，不再以处置回滚代理；处置回滚仍单列 `rolledBack` 计数）。
  - 迁移 `data-plane/migrations/V14__action_rule_id.sql` 为 `action` 增加可空 `rule_id` 并回填，使规则维度处置口径可用；该字段不进入 `action.command.v1` 事件契约。迁移 `V17__false_positive.sql` 增加 `compliance_result` 独立误报字段及 `false_positive_review`/`rule_sample`/`improvement_item` 表（RLS 按租户/区域隔离）。
- 独立误报标记闭环（UC-05，`internal/falsepositive`）：数据面端点 `POST /api/v1/false-positives`（需 `X-Tenant-Id`/`X-Region-Id`/`X-User-Id` 与 ADMIN/OPERATOR 角色；只允许标记 `verdict=FAIL` 的检测结果，原因必填 ≤500 字符且禁止 L3 明文）在同一事务内回写 `compliance_result` 独立误报字段、写入 `false_positive_review` 复核记录、反馈 `rule_sample` 样例（`expectedVerdict=PASS`、仅脱敏证据）并生成 `improvement_item`（`OPEN`），重复标记幂等返回 `alreadyMarked=true`；请求同时提供 `listId`/`entryId` 时联动名单动态解封（记录解封原因与更新条目数），解封失败中止标记。复核审计写入区域审计链 `false_positive.marked`（含复核/样例/改进项 ID 与解封计数，不含明文）。查询端点 `GET /api/v1/false-positives`、`GET /api/v1/false-positive-samples`、`GET /api/v1/improvement-items`。控制面 BFF（新增权限 `false_positive:read`（四角色）/`false_positive:write`（OPERATOR/ADMIN））：`POST /api/v1/false-positives`（写 `false_positive.marked` 控制面审计）、`GET /api/v1/false-positives`、`GET /api/v1/false-positive-samples`、`GET /api/v1/improvement-items`，契约见 `contracts/openapi/false-positives.yaml`；检测结果查询响应新增 `falsePositive`/`falsePositiveMarkedAt`/`falsePositiveMarkedBy`/`falsePositiveReason`/`falsePositiveCategory`/`falsePositiveReviewId` 字段。前端 `/compliance-results` 展示误报标记、标记误报弹窗（分类/原因/可选名单解封）及复核记录/样例库/改进项三个列表。
- 本地验证（误报闭环与报表口径）：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/falsepositive/... ./internal/reporting/...
  TEST_POSTGRES_DSN="postgres://tcgp_migrate:tcgp_migrate_dev_only@<pg-host>:5432/postgres?sslmode=disable" \
    go test -race -count=1 ./internal/falsepositive/... ./internal/reporting/...
  cd control-plane && mvn -B -Dtest='FalsePositiveControllerIntegrationTest,PermissionCatalogTest,ReportControllerIntegrationTest' test
  python3 scripts/contract_check.py --strict
  ```
  覆盖误报标记主链路（复核记录/样例反馈/改进项/区域审计链）、幂等、PASS/UNKNOWN 拒绝、跨租户/区域隔离与 RLS、名单误命中动态解封及失败中止、报表误报率新口径与规则维度聚合。
- 控制面权限：新增 `report:read`（VIEWER/OPERATOR/AUDITOR/ADMIN）、`report:write`（OPERATOR/ADMIN）、`report:export`（AUDITOR/ADMIN）；`PermissionCatalogTest` 与前端权限目录已同步。所有接口强制租户/区域范围校验，越权返回 403 `AUTHZ_403` 并写 DENY 审计。
- 控制面接口与审计（契约见 `contracts/openapi/reports.yaml`）：
  - `GET /api/v1/reports/compliance`（`report:read`）：代理区域报表，规则维度分页（`page`/`pageSize`，默认 1/20，最大 200），同时以租户/区域级聚合指标更新 `report_snapshot`，写 `report.compliance.query` 审计（含时间窗口、时区、规则、分页与指标值，不含明细）。
  - `GET /api/v1/reports/regions`（`report:read`）：先刷新当前区域聚合快照再返回同租户各区域聚合快照；非 ADMIN 仅返回当前会话区域，ADMIN 可查看同租户其他区域聚合快照（`scope=TENANT`），不跨租户、不返回明细，写 `report.regions.view` 审计。
  - `POST /api/v1/reports/export`（`report:export`）：要求 `approvalId` 与 `purpose`，返回 `watermark`（`TCGP-REPORT|tenant|region|user|purpose|exportedAt`）、`signatureAlgorithm=hmac-sha256` 与 `signature`；写 `report.export` 审计（不含明细）；签名密钥 `TCGP_REPORT_EXPORT_SIGNING_KEY` 缺失时返回 503 `DEP_503`，仅通过环境变量/Secret 注入。
  - `GET/POST /api/v1/reports/subscriptions`、`PUT /api/v1/reports/subscriptions/{subscriptionId}`、`POST /api/v1/reports/subscriptions/{subscriptionId}:run`、`GET .../{subscriptionId}/runs`：订阅按租户/区域隔离，支持 `HOURLY/DAILY/WEEKLY`、IANA 时区与可选 `ruleId`；投递通道为 `LOG`（仅日志聚合摘要）、`WEBHOOK`（POST 聚合 JSON，禁止凭据/云元数据地址，超时与错误信息不含完整地址）、`IM`（即时通讯 Webhook，POST 聚合 JSON 并标记 `channel=IM`）与 `EMAIL`（SMTP 聚合摘要邮件，最多 10 个逗号分隔收件人，禁止头部注入）。WEBHOOK/IM 按系统设计 §6.5 附加 `X-TCGP-Timestamp`（Unix 秒）与 `X-TCGP-Signature: sha256=<hex(HMAC-SHA256(secret, timestamp + "." + 原始请求体))>` 防重放，签名密钥 `REPORT_SUBSCRIPTION_WEBHOOK_SECRET`（仅 Secret 注入）缺失时 fail-closed 拒绝投递；EMAIL 使用 `REPORT_SUBSCRIPTION_SMTP_HOST`（为空时 fail-closed）、`REPORT_SUBSCRIPTION_SMTP_PORT`（默认 587）、`REPORT_SUBSCRIPTION_SMTP_USERNAME`、`REPORT_SUBSCRIPTION_SMTP_PASSWORD`（仅 Secret 注入）、`REPORT_SUBSCRIPTION_SMTP_FROM`、`REPORT_SUBSCRIPTION_SMTP_TLS_MODE`（`STARTTLS` 默认/`SSL`/`NONE`）与超时，邮件正文仅含聚合指标与规则维度，不含设备/IP/MAC/主机名等明细；重试默认最多 3 次并经指数退避后告警。写操作要求 `report:write`，审计动作 `report.subscription.create/update/run/delivered/delivery_failed/failed`。
  - 订阅重试与告警：`ReportSubscriptionWorker`（`REPORT_SUBSCRIPTION_WORKER_ENABLED`，默认间隔 60s、初始延迟 30s）处理到期订阅与到期的 `RETRYING` 运行；失败按尝试次数指数退避（默认 30s × 2^(attempt-1)，上限 300s，最多 3 次，可按环境变量覆盖）；耗尽后状态置 `FAILED`、写 `report.subscription.failed` 审计并经 `AuditAlertSink` 触发 `REPORT_SUBSCRIPTION_FAILED`（HIGH）告警；重试中保留脱敏 `lastError` 与下次重试时间。
  - 数据隔离：报表快照与运行记录只存聚合摘要/脱敏错误；数据面调用由 Worker 以内部上下文（`X-Roles: ADMIN`）按订阅租户/区域发起并由数据面 RLS 再次校验；不存在跨租户/跨区域明细查询入口。
- 迁移与配置：控制面迁移 `control-plane/V5__report_subscription.sql` 新增 `report_snapshot`、`report_subscription`、`report_subscription_run`（已同步 Helm Chart 迁移副本），`V6__report_subscription_channels.sql` 扩展通道约束支持 `EMAIL/IM`；`test-migrations.sh` 断言更新为 12/24（V15 名单持久化 RLS 策略、V17 独立误报标记/样例库/改进项、V18 准入状态持久化、V19 告警维护窗口、V20 数据源/采集任务/执行记录、V21 检测结果 `cost_ms`、V22 设备 `merged_into`/`merged_at` 与 `device_merge_history`、V23 `device_config_snapshot`、V24 `fingerprint_rule`/`fingerprint_review`；控制面 V6 通道约束、V7 `api_key` 表、V8 `policy`/`policy_binding` 表、V9 `emergency_stop` 表、V10 `node`/`node_registration_token` 表、V11 `tenant`/`region` 表与 V12 `config_version` 表）。配置项：`REPORT_STORE`（默认 `postgres`，测试/demo 为 `memory`）、`TCGP_REPORT_EXPORT_SIGNING_KEY`、`REPORT_MAX_RULES`（导出上限，默认 500）、`REPORT_SUBSCRIPTION_*`（含 `REPORT_SUBSCRIPTION_WEBHOOK_SECRET`、`REPORT_SUBSCRIPTION_SMTP_*`；签名密钥/SMTP 密码/未配置 SMTP 主机时对应通道 fail-closed）。本地 Compose 的 control-plane 已注入仅开发用 `TCGP_REPORT_EXPORT_SIGNING_KEY` 与 `REPORT_SUBSCRIPTION_WEBHOOK_SECRET`，demo profile 使用内存仓储并启用订阅 Worker；本地未配置 SMTP 主机时 EMAIL 通道 fail-closed，测试通过进程内假 SMTP 服务器验证认证与聚合邮件内容。
- 前端：新增 `/reports` 运营报表与订阅页（查询条件/时区/规则过滤、汇总指标与口径说明、规则维度分页、区域对比聚合、导出审批/用途/水印签名、订阅创建/编辑/启停/立即投递、运行记录与重试状态、403/422/503/504 提示与审计链接）；导航更新为 11 个页面，权限按 `report:read/write/export` 控制按钮可用性；未返回任何明细字段。
- 本地验证：
  ```bash
  cd data-plane && go vet ./... && go test -race -count=1 ./internal/reporting/...
  # 真实 PostgreSQL 聚合验证（可选）
  TEST_POSTGRES_DSN="postgres://tcgp:tcgp_dev_only@<pg-host>:5432/tcgp?sslmode=disable" \
    go test -race -count=1 -run TestPostgresStoreAggregatesMetricsAndRuleDimensions -v ./internal/reporting/...
  cd control-plane && mvn -B -Dtest='ReportControllerIntegrationTest,ReportSubscriptionServiceTest,ReportDeliveryServiceTest,DataPlaneClientTest,ControllerOpenApiContractTest,PermissionCatalogTest' test
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test && pnpm build
  cd frontend && pnpm test:e2e:states
  bash scripts/release/test-migrations.sh
  python3 scripts/contract_check.py --strict
  # Compose 冒烟（重建后）
  curl -sS "$CONTROL_URL/api/v1/reports/compliance?timezone=Asia/Shanghai" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H "X-Roles: VIEWER" -H "X-User-Id: smoke-viewer"
  curl -sS -X POST "$CONTROL_URL/api/v1/reports/subscriptions" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: smoke-report-sub-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H "X-User-Id: smoke-operator" \
    -d '{"name":"smoke-daily","schedule":"DAILY","timezone":"Asia/Shanghai","channel":"LOG","enabled":false}'
  curl -sS -X POST "$CONTROL_URL/api/v1/reports/subscriptions/<subscriptionId>:run" \
    -H "Idempotency-Key: smoke-report-run-1" -H "X-Tenant-Id: $TENANT" \
    -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H "X-User-Id: smoke-operator"
  ```
- 边界：LOG/WEBHOOK/IM/EMAIL 通道代码与签名/SMTP 配置已实现并通过单测/集成测试，但目标环境真实 SMTP 服务器、IM 平台 Webhook 与 TLS 证书对接、签名密钥轮换及投递可达性验收归 M6 目标环境验收；SMS 报表通道不单独承诺（M6 文档口径已收敛为 SMTP/IM/Webhook/Email，见 Task 25 决策）；报表聚合当前直接查询区域业务表，`1 万终端/20 区域` 容量与大时间范围离线预聚合/归档报表优化归 M6-05/M6-08；误报率已切换为 UC-05 独立误报标记口径（本地闭环与报表聚合已实现），外部样例库/改进项工单系统对接与生产误报运营流程归 M6-08；自定义 BI 建模不列入本项目范围（G2-30 决策删除承诺）；区域对比跨区域生产演练纳入 M6 生产级验收。

### 4.9 准入联动：802.1X/MAB/Portal、RADIUS CoA 与 DHCP 强制（M3-06 开发态）

M3-06 在数据面新增 `internal/admission`，实现 802.1X/MAB/Portal 准入事件、RFC 5176 RADIUS CoA/Disconnect、DHCP 强制（阻断/恢复）、隔离 VLAN 与恢复路径回读，并通过 `enforcement.Adapter` 接入既有处置编排，保持审批、双人复核、生效窗口、幂等与补偿语义不变。支持 `simulator`（本地协议替身）与 `live`（外部 RADIUS CoA 目标 + 外部 DHCP 强制网关，HMAC 签名）两种模式；真实现网 NAS/DHCP 设备兼容性、回读与变更窗口验证纳入 M6 生产级验收。

- 数据面配置（仅通过环境变量或 Secret 文件注入，不写入代码或仓库）：
  - `ADMISSION_ENABLED=true` 启用（要求配置 `POSTGRES_DSN` 以写入区域审计链，且 `DETECTION_TENANT_ID`/`REGION_ID` 为 UUID）；
  - `ADMISSION_MODE=simulator|live`（默认 `simulator`，其他值启动 fail-closed）；`live` 模式额外要求 `ADMISSION_COA_TARGET`（外部 NAS/AAA CoA UDP 目标 `host:port`）、`ADMISSION_DHCP_GATEWAY_URL`（外部 DHCP 强制网关，非 loopback 必须 HTTPS 且禁止 URL 凭据）与 `ADMISSION_GATEWAY_SECRET` 或 `ADMISSION_GATEWAY_SECRET_FILE`（网关请求 HMAC 签名密钥）；
  - `ADMISSION_AUTHORIZED_VLAN`（默认 `100`）与 `ADMISSION_QUARANTINE_VLAN`（固定 `999`，与 `QUARANTINE` 动作契约默认目标一致，且必须与授权 VLAN 不同）；
  - `ADMISSION_NAS_ID`（默认 `nas-sim`）、`ADMISSION_TIMEOUT`（默认 `2s`）、`ADMISSION_ATTEMPTS`（默认 `3`）；
  - `ADMISSION_RADIUS_SECRET` 或 `ADMISSION_RADIUS_SECRET_FILE`（RADIUS CoA 报文认证共享密钥，必填；`_FILE` 仅由 Kubernetes Secret/Vault 挂载，禁止提交到仓库或写入日志/状态接口）；
  - 可选 `ENFORCEMENT_ADAPTER=admission` 让 Kafka 检测结果触发的处置动作走准入适配器；未启用准入时该配置启动失败，默认仍为 `simulator`。
  - 本地 Compose 已在 data-plane 启用 `ADMISSION_ENABLED=true`、`ADMISSION_MODE=simulator`、VLAN `100/999` 与仅本地演示用 `ADMISSION_RADIUS_SECRET`；`deploy/helm/tcgp/values/m3-local-region-data-plane.yaml` 同步本地/专用测试值（生产环境不得复用演示密钥）。
- 协议替身与回读：
  - 802.1X/MAB/Portal：`NACSimulator` 维护会话（会话 ID 由租户/区域/设备 HMAC 摘要派生，仅保存 `deviceIdHash`、认证方式、NAS 标识、状态与 VLAN，不保存 MAC/IP/主机名）；认证成功进入授权 VLAN，认证失败写入 `REJECTED` 并默认阻断 DHCP 策略。
  - 状态持久化（V18）：`POSTGRES_DSN` 配置时使用 `admission.PostgresStateStore` 将当前租户/区域的准入状态快照写入 `admission_state`（RLS 按 `(tenant_id, region_id)` 隔离；仅含会话、事件幂等结果、DHCP 模拟租约/阻断、预快照与处置映射，不含 RADIUS 密钥与客户端临时 UDP 地址）；服务启动恢复状态，状态变更后 best-effort 落库（2s 超时，失败仅日志不影响主链路），数据面重启后会话、隔离 VLAN、DHCP 阻断/恢复与 `eventId` 幂等结果保持。
  - RADIUS CoA：`simulator` 模式 loopback UDP 替身实现 RFC 5176 报文编解码与 MD5 Request/Response Authenticator 校验（CoA-Request/Disconnect-Request 及 ACK/NAK）；`live` 模式通过同一 RFC 5176 客户端将 CoA/Disconnect 发送到 `ADMISSION_COA_TARGET`，校验响应 Authenticator/Identifier，NAK 映射为不可重试拒绝，超时映射为可重试连接超时；NAS 返回 ACK 后同步本地会话登记状态用于后续回读/补偿（不做本地模拟状态伪装，真实设备配置需目标环境联调与设备侧回读）。
  - DHCP 强制：`simulator` 模式 loopback UDP 替身实现 DHCPv4 DISCOVER/OFFER/REQUEST/ACK/NAK 与 FORCERENEW（RFC 3203）；`live` 模式经外部 DHCP 强制网关执行并**真实回读**：`POST {ADMISSION_DHCP_GATEWAY_URL}/api/v1/admission/dhcp/enforce`（JSON `{tenantId,regionId,deviceIdHash,blocked,eventAt}`，2xx 成功、4xx 拒绝、5xx/超时按可重试映射）与 `POST .../api/v1/admission/dhcp/readback`（JSON `{tenantId,regionId,deviceIdHash}`，返回 `{state,blocked,address?,leaseUntil?}`，404 视为 `NONE`）；两接口均带 `X-TCGP-Timestamp` 与 `X-TCGP-Signature: sha256=<hex(HMAC-SHA256(secret, timestamp + "." + 原始请求体))>`，密钥仅经 Secret 注入，错误/日志不输出密钥与完整响应体；网关返回状态与期望不一致时由编排层触发补偿。
  - 隔离与恢复：`QUARANTINE`/`VLAN_MOVE` 经 CoA 迁移 VLAN 并触发 DHCP 强制续约；`BLOCK`/`PORT_ISOLATE` 经 CoA Disconnect 并阻断 DHCP 租约；适配器在每次下发后回读会话 VLAN/状态与 DHCP 租约，不一致由编排层触发补偿；`Rollback` 按快照恢复原 VLAN/授权状态与 DHCP 策略并再次回读校验。
  - 失败与补偿：下发步骤部分失败时适配器先按快照尝试补偿，补偿成功写 `admission.compensation` 审计；补偿失败写 FAILURE 审计并触发 `ADMISSION_COMPENSATION_FAILED`（CRITICAL）告警；下发失败触发 `ADMISSION_ENFORCE_FAILED`（HIGH）；恢复路径失败触发 `ADMISSION_RESTORE_FAILED`（HIGH）；认证失败触发 `ADMISSION_AUTH_FAILED`（HIGH）；DHCP 强制失败触发 `ADMISSION_DHCP_FAILED`（HIGH）。告警经统一告警服务记录（Source=ENFORCEMENT），不含 L3 明文与密钥。
- 控制面 BFF 与接口（权限复用 `enforcement:read` / `enforcement:execute`，沿用租户/区域范围校验，不新增跨域入口）：
  - `GET /api/v1/admission/status`（`enforcement:read`）返回当前区域准入状态与协议统计（不含地址与密钥）；
  - `POST /api/v1/admission/events`（`enforcement:execute`，`Idempotency-Key` 必填）上报 802.1X/MAB/Portal 事件；同 `eventId` 幂等返回首次结果；写 `admission.event.ingest` 审计（拒绝写 DENY）；
  - `GET /api/v1/admission/sessions/{deviceIdHash}`（`enforcement:read`）回读会话、VLAN、DHCP 租约与回读校验结果，写 `admission.session.view` 审计；
  - `POST /api/v1/admission/sessions/{deviceIdHash}:restore`（`enforcement:execute`，`Idempotency-Key` 必填）执行恢复路径并回读校验，写 `admission.session.restore` 审计。
  - 数据面内部端点：`GET /api/v1/admission/status`、`POST /api/v1/admission/events`、`GET /api/v1/admission/sessions/{deviceIdHash}`、`POST /api/v1/admission/sessions/{deviceIdHash}/restore`；请求头作用域与配置不一致、角色不足或事件字段非法时返回 403/422 并写 `admission.access`/DENY 审计；契约见 `contracts/openapi/admission.yaml`。
- 变更窗口与回滚方式：
  - 启用/禁用只通过环境变量与 Secret 变更（`ADMISSION_ENABLED`、`ADMISSION_RADIUS_SECRET[_FILE]`），变更窗口与审批按组织变更单执行，不在代码或仓库中保存账号/密钥/地址；
  - 单个会话回滚优先调用 `POST /api/v1/admission/sessions/{deviceIdHash}:restore`（幂等，回读校验授权 VLAN `100` 与 DHCP 未阻断）；已生效处置动作按编排器补偿/回滚记录恢复；
  - 需要整体回退准入联动时，将 `ADMISSION_ENABLED=false`（或移除 `ENFORCEMENT_ADAPTER=admission`）并滚动重启数据面，随后按恢复接口逐个恢复已隔离会话；禁用后准入端点返回 404，已存在动作/审计记录保留。
- 本地验证：
  ```bash
  cd data-plane
  go vet ./internal/admission/... && go test -race -count=1 -v ./internal/admission/...
  # 含 live 模式外部 CoA 目标 + 外部 DHCP 网关（HMAC 签名/回读/隔离/阻断/恢复）测试 TestAdmissionLiveModeUsesExternalCoAAndDHCPGateway
  cd ../control-plane
  mvn -B -Dtest='AdmissionControllerIntegrationTest,DataPlaneClientTest,ControllerOpenApiContractTest,PermissionCatalogTest' test
  cd ..
  python3 scripts/contract_check.py --strict
  # Compose 开发态冒烟（重建 data-plane 后；TENANT/REGION 使用当前演示上下文）
  DEVICE=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
  curl -sS -X POST "$CONTROL_URL/api/v1/admission/events" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: smoke-admission-event-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H 'X-User-Id: smoke-operator' \
    -d "{\"eventId\":\"smoke-evt-1\",\"method\":\"MAB\",\"deviceIdHash\":\"$DEVICE\",\"nasId\":\"nas-sim-sh\"}"
  curl -sS "$CONTROL_URL/api/v1/admission/sessions/$DEVICE" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' -H 'X-User-Id: smoke-viewer'
  curl -sS -X POST "$CONTROL_URL/api/v1/admission/sessions/$DEVICE:restore" \
    -H "Idempotency-Key: smoke-admission-restore-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: OPERATOR' -H 'X-User-Id: smoke-operator'
  curl -sS "$CONTROL_URL/api/v1/admission/status" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: VIEWER' -H 'X-User-Id: smoke-viewer'
  # 重启持久化冒烟：docker restart tcgp-dev-data-plane-1 后回读会话仍 AUTHORIZED/VLAN 100，重放同 eventId 返回 replayed=true
  ```
  Go 测试覆盖：RADIUS RFC 5176 报文/认证器与 UDP ACK/NAK/超时/错误密钥；DHCPv4 获取、FORCERENEW、NAK 阻断与恢复；802.1X/MAB/Portal 事件与幂等；审批未通过/单人审批/生效窗口过期不执行；幂等重复处理；回读不一致触发补偿与编排告警；部分失败补偿成功与补偿失败 CRITICAL 告警；恢复失败与重试成功；作用域越域、角色与审计脱敏（无 MAC/IP/主机名/密钥泄露）；状态持久化重启恢复与 PG RLS 隔离（`TEST_POSTGRES_DSN` 时运行 `TestPostgresStateStorePersistsAndIsolates`，未设置自动跳过）。
- 边界：本开发态使用进程内协议替身与模拟会话状态（会话/幂等/DHCP 模拟状态按租户/区域持久化到 `admission_state`，重启可恢复；不含真实 NAC 设备状态），不替代现网 NAC/RADIUS/DHCP 设备联动、802.1X/Portal 认证源建设或真实准入 VLAN 现场验证；真实协议对接、高可用/容量、1 万终端与故障注入/72 小时演练纳入 M6 生产级验收。

### 4.10 机器身份 API Key（FR-GOV-03、M3 系统设计功能补齐）

- 认证链路：请求携带 `X-Api-Key` 时由 `TenantContextFilter` 优先按 SHA-256 哈希查找 `api_key`（迁移 `V7__api_key.sql`，Helm 同步），校验未吊销、未过期（默认 180 天强制轮换）与 mTLS 客户端证书属性；上下文租户/区域/角色仅取自密钥记录并忽略伪造身份头，跨租户或跨区域返回 403 并写 `auth.context` DENY 审计。
- 管理接口（`auth:api_key:manage`，仅 ADMIN）：`GET/POST /api/v1/auth/api-keys`、`POST /api/v1/auth/api-keys/{apiKeyId}:rotate`、`POST /api/v1/auth/api-keys/{apiKeyId}:revoke`；写请求需 `Idempotency-Key`，响应 `Cache-Control: no-store`，明文密钥只在创建/轮换响应返回一次，服务端/日志/审计只保留前缀与哈希。契约见 `contracts/openapi/auth.yaml`。
- 配置：`AUTH_API_KEY_ENABLED`（默认 `true`）、`AUTH_API_KEY_STORE`（默认 `postgres`；本地 demo/test 为 `memory`）、`AUTH_API_KEY_TTL`（默认且上限 `180d`）、`AUTH_API_KEY_REQUIRE_MTLS`（默认 `true`；仅本地 demo/test 关闭）。
- 本地冒烟：
  ```bash
  # 本地 demo 用测试身份创建（生产由 OIDC ADMIN 会话创建；写请求带 Idempotency-Key）
  curl -sS -X POST "$CONTROL_URL/api/v1/auth/api-keys" \
    -H "Content-Type: application/json" -H "Idempotency-Key: smoke-apikey-create-1" \
    -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' -H 'X-User-Id: smoke-admin' \
    -d '{"name":"smoke-bot","roles":["OPERATOR"]}'
  # 返回的 plaintextKey 仅本次可见，随后以 X-Api-Key 调用（本地 demo 不要求客户端证书）
  curl -sS "$CONTROL_URL/api/v1/audit" -H "X-Api-Key: $API_KEY"
  ```
- 边界：本机单元/集成测试覆盖哈希存储、明文仅一次返回、角色 scope、跨租户/区域 403、轮换后旧密钥 401、吊销幂等、过期与 mTLS fail-closed；目标环境 mTLS 终止/证书透传、180 天强制轮换运维流程与现场联调归 M6，不能以开发态可信头或 demo 关闭 mTLS 的配置直接上生产。

### 4.11 策略治理与动作覆盖（FR-POL-01/02、M3 系统设计功能补齐）

- 控制面模型：`policy`（名称/描述、优先级 1-1000、`actionType`=`INHERIT|ALLOW|BLOCK|QUARANTINE|RATE_LIMIT|PORT_ISOLATE|VLAN_MOVE`、`actionTarget`、可选 `requireApproval` 覆盖、`matchRuleIds`、`matchRiskLevels`、状态、版本）与 `policy_binding`（区域 + 设备组 + 生效窗口）；迁移 `V8__policy.sql`（已同步 Helm），配置 `POLICY_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- 接口与权限：`GET/POST /api/v1/policies`、`GET/PUT /api/v1/policies/{policyId}`、`POST /api/v1/policies/{policyId}/bindings`（读 `policy:read`，写 `policy:write` 仅 ADMIN；跨租户/跨区域 404/403 且写审计；绑定区域固定为当前区域，省略 `regionId` 取上下文区域；创建默认绑定当前区域 `*`）。写操作写 `policy.create`/`policy.update`/`policy.binding.add` 审计，仅返回当前区域绑定视图；契约见 `contracts/openapi/policies.yaml`。
- 期望状态与数据面生效：`GET /api/v1/rules:desired-state` 在同一响应 `policies` 数组下发当前区域 ACTIVE 策略（每个区域绑定展开为一项，含设备组/生效窗口/version/updatedAt）；数据面 `rulesync` 拉取后校验并原子热替换检测引擎策略（非法策略保留上一生效策略并记录日志，状态文件持久化支持中心不可达离线恢复）；检测引擎对 `FAIL` 结果按 设备组 + 生效窗口 + 规则/风险匹配策略，冲突裁决为**优先级数值小者优先 → 同优先级拒绝（非 ALLOW）优先于放行（ALLOW）→ 同优先级按最后修改时间新者优先 → policyId/deviceGroup 稳定排序**；`ALLOW` 输出 `action_type=ALLOW` 且不生成处置动作，`INHERIT` 继承规则动作但可覆盖审批要求，其余动作覆盖规则动作与审批要求。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/enforcement/... ./internal/rulesync/...
  cd control-plane && mvn -B -Dtest='PolicyControllerIntegrationTest,RuleReleaseControllerIntegrationTest,ControllerOpenApiContractTest' test
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/policies/PoliciesPage.test.tsx src/App.test.tsx && pnpm build
  ```
  前端 `/policies` 页面已接入策略列表/详情、创建/编辑、启停、设备组/生效窗口绑定与只读角色禁用；`pnpm test:e2e:states` 包含 `/policies` axe 扫描与审计员只读场景。
- 边界：本开发态策略覆盖动作/审批与数据面热替换；真实企业策略审批流、跨区域策略灰色发布与目标环境联调纳入 M6 生产级验收，不降低权限、审计与数据域约束。

### 4.12 急停开关（系统设计 §5.11/§6.2/§8.2/§11.4，M3 系统设计功能补齐）

- 控制面模型：`emergency_stop`（`tenant_id`、`scope`=`GLOBAL|REGION|DEVICE_GROUP`、`region_id`、`device_group`、`enabled`、`reason`、`approval_id`、`approved_by`、`actor`、版本/时间；GLOBAL 使用全零区域 UUID 哨兵，`uq_emergency_stop_scope` 保证同租户同作用域唯一），迁移 `V9__emergency_stop.sql`（已同步 Helm），配置 `EMERGENCY_STOP_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- 接口与权限：`GET/POST /api/v1/control/emergency-stop`（读与写需 `control:emergency_stop`：ADMIN 全作用域、OPERATOR 仅当前区域/设备组；GLOBAL 仅 ADMIN，跨区域 `regionId` 返回 403 且写 DENY 审计；解除不存在的开关返回 404）；启停必须提供 `reason`、`approvalId` 与 `secondApprover`，且第二复核人不得与操作人相同（§8.2 高风险操作双人复核）；变更写 `control.emergency_stop.engage`/`control.emergency_stop.release` 审计并递增版本；契约见 `contracts/openapi/control.yaml`。
- 数据面生效与闸门：数据面 `internal/emergency` 每 2 秒（`EMERGENCY_STOP_SYNC_INTERVAL`，默认 2s，满足 10 秒内生效）拉取控制面当前租户/区域开关（`EMERGENCY_STOP_SYNC_ENABLED`，控制面地址复用 `EMERGENCY_STOP_CONTROL_PLANE_URL`/规则同步/自治/`DEMO_CONTROL_PLANE_URL`），控制面不可达时保留最后一次已知状态（已急停不自动恢复）并暴露本地 `GET /api/v1/control/emergency-stop/status`；`enforcement.ResultProcessor` 在 `FAIL` 结果自动处置前按 `device_group` 匹配全局/区域/设备组急停，命中时保留检测结果与审计但不生成/执行处置动作；检测结果与 `compliance.result.v1` 事件可选携带 `device_group`（不含 L3 明文）。
- 应急模式（只读模式 / 单区域摘流，§11.4）：控制面新增 `emergency_mode` 表（迁移 `V13__emergency_mode.sql`，已同步 Helm；`mode`=`READ_ONLY|REGION_SHED`、`scope`=`GLOBAL|REGION`，GLOBAL 仅 READ_ONLY 并使用全零区域 UUID 哨兵，唯一键 `(tenant_id, mode, scope, region_id)`；配置 `EMERGENCY_MODE_STORE` 默认 `postgres`，demo/test 为 `memory`）。接口 `GET/POST /api/v1/control/read-only` 与 `GET/POST /api/v1/control/region-shed`（同需 `control:emergency_stop` 权限；GLOBAL 仅 ADMIN；单区域摘流仅 REGION；跨区域 403；解除不存在作用域 404；`reason`/`approvalId`/`secondApprover` 必填且第二复核人不得与操作人相同；写 `control.read_only.engage/release`、`control.region_shed.engage/release` 审计）。只读模式生效时控制面 `ReadOnlyModeFilter` 冻结 `/api/v1/**` 写接口（应急控制、认证、节点注册/心跳与健康检查豁免），返回 `503 READ_ONLY_MODE`（`Cache-Control: no-store`、`Retry-After: 30`）并写 `control.read_only.blocked` DENY 审计；`GET /api/v1/control/emergency-stop` 响应新增 `readOnly`/`regionShed` 标记供数据面同步。
- 数据面应急模式生效：`internal/emergency` 复用 2s 同步（失败保留最后已知状态），`Guard` 新增 `ReadOnly()`/`Shedding()` 并写入本地 `GET /api/v1/control/emergency-stop/status`；只读模式通过 `emergency.ReadOnlyMiddleware` 冻结数据面 HTTP 写接口（GET/HEAD/OPTIONS 查询与健康检查放行，返回 `503 READ_ONLY_MODE`）；单区域摘流在 `pipeline.Processor` 入口丢弃新采集事件、计入 `ingest.shed`（Prometheus `ingest_events_total{stage="shed"}`）且不进入标准化/输出/死信；控制面不可达时保持最后一次已知只读/摘流状态（fail-safe）。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/emergency/... ./internal/pipeline/... ./internal/ingest/... ./internal/metrics/... ./internal/detection/... ./internal/enforcement/... ./cmd/dataplane/...
  cd control-plane && mvn -B -Dtest='ControlControllerIntegrationTest,PostgresEmergencyModeStoreIntegrationTest,ControllerOpenApiContractTest,PermissionCatalogTest' test
  cd frontend && pnpm lint && pnpm typecheck && pnpm test -- src/features/operations/RuntimePage.test.tsx
  bash scripts/release/test-migrations.sh
  ```
  `/runtime` 页面「急停开关（停止自动处置）」面板支持状态查询、区域/设备组/全局启停与审批/复核输入（只读角色禁用），并展示只读模式/区域摘流生效标记与「启用只读/解除只读/启用摘流/解除摘流」操作；本地 Compose 启用 `EMERGENCY_STOP_SYNC_ENABLED=true` 与 2s 同步周期；只读模式/单区域摘流复用同一同步链路并通过控制面 API、页面与 `/api/v1/control/emergency-stop/status` 观测生效标记。
- 边界：本开发态实现急停/只读/摘流持久化、双人复核/审计与数据面生效闸门；目标环境跨区域广播时延、值班审批流系统对接、真实多副本摘流与人工应急演练纳入 M6 生产级验收。

### 4.13 节点治理：注册、心跳、健康、下线与升级（FR-GOV-04、M3 系统设计功能补齐）

- 控制面模型：`node`（`(tenant_id,node_id)` 主键、名称/角色/区域、`agent_version`、生命周期 `status`=`PENDING|ONLINE|DRAINING|DRAINED|UPGRADING|REVOKED`、节点密钥哈希、容量 JSONB、升级 `target_version` 与下线/升级请求人时间、最近心跳与版本号）与 `node_registration_token`（一次性注册令牌哈希、绑定租户/区域、过期与 `used_at/used_by_node_id`）；迁移 `V10__node.sql`（已同步 Helm），配置 `NODE_STORE`（默认 `postgres`，demo/test 为 `memory`）、`TCGP_NODE_REQUIRE_MTLS`（默认 true，demo/test 关闭）、`TCGP_NODE_BOOTSTRAP_TOKEN`（仅本地 demo）、`TCGP_NODE_HEARTBEAT_TIMEOUT`（默认 90s）。
- 管理接口（`GET /api/v1/nodes` 需 `node:read`；`POST /api/v1/nodes/registration-tokens`、`:drain`、`:resume`、`:upgrade`、`:revoke` 需 `node:write` 仅 ADMIN，写 `node.registration_token.create`/`node.drain`/`node.resume`/`node.upgrade`/`node.revoke` 审计）：签发一次性注册令牌（明文仅返回一次，`Cache-Control: no-store`）、优雅下线/恢复、设置升级目标、吊销节点并作废令牌；跨区域/跨租户查询隔离、节点不存在 404、已吊销节点操作 409。健康状态由最近心跳派生（`ONLINE`/`OFFLINE`/`UNKNOWN`/`REVOKED`），列表/详情不返回节点密钥哈希。
- 节点侧内部接口（跳过业务身份头，由 `X-Node-Token` 认证；默认要求 mTLS 客户端证书）：`POST /api/v1/nodes/register`（一次性注册令牌绑定租户/区域并原子消费；本地 demo 可用 bootstrap token + 租户/区域头；成功返回仅一次节点密钥并写 `node.register` 审计）、`POST /api/v1/nodes:heartbeat`（校验节点密钥与 nodeId，上报版本与容量，`PENDING→ONLINE`、`UPGRADING` 上报目标版本后收敛 `ONLINE` 并写 `node.upgrade.complete` 审计，`DRAINING` 保持下线状态）；每次心跳不逐条写审计以避免噪声。
- 数据面节点代理：`internal/noderegistry` 在 `NODE_REGISTRY_ENABLED=true` 时使用 `NODE_REGISTRATION_TOKEN`/`_FILE` 注册并把节点密钥以 0600 原子写入 `NODE_TOKEN_PATH`，按 `NODE_HEARTBEAT_INTERVAL`（默认 30s）上报版本/容量与接收生命周期状态/升级目标，令牌被拒时清理本地密钥并尝试重新注册；本地 `GET /api/v1/node/status` 暴露节点状态（含 `DRAINING`/`UPGRADING`/目标版本/最近错误）；Compose 开发态启用 `NODE_REGISTRY_ENABLED=true`（5s 心跳 + demo bootstrap 令牌），Helm 本地多区域 overlay 同步配置。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/noderegistry/... ./internal/config/...
  cd control-plane && mvn -B -Dtest='NodeControllerIntegrationTest,PermissionCatalogTest' test
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  ```
- 边界：本开发态实现节点注册/一次性令牌/节点密钥哈希、心跳与健康派生、容量/版本上报、drain/resume/upgrade/revoke 与审计，以及数据面节点代理状态同步；现网 mTLS 证书签发/轮换、节点一次性令牌自动下发编排、drain 后连接级排空（由 K8s 优雅终止配合）与目标环境集群联调纳入 M6 生产级验收，不宣称生产集群节点治理已验证。

### 4.14 告警两级升级与静默/维护窗口管理（FR-ALT-02/03、M3 系统设计功能补齐）

- 两级升级：数据面 `EscalationPolicy` 支持一级/二级阈值与升级对象别名（`Targets`/`SecondTargets`）；`EscalateOverdue` 先将超一级阈值仍未确认的 `NEW` 告警升级为 `ESCALATED`（`escalation_count=1`、`owner=<一级目标>`、写 `alert.escalated` 事件与通知/审计），再将 `ESCALATED` 且超过二级阈值的告警二次升级（`escalation_count=2`、`owner=<二级目标>`、事件 note 标注 `second-level escalation; target=...` 并再次入队通知/审计）。默认阈值 `HIGH 15m→30m`、`CRITICAL 5m→15m`，默认目标别名 `region-owner`/`center-duty`；环境变量 `ALERT_ESCALATE_HIGH_SECOND`/`ALERT_ESCALATE_CRITICAL_SECOND`、`ALERT_ESCALATION_TARGETS`（格式 `HIGH=区域别名,中心别名;CRITICAL=...`，非法/重复/缺项启动失败）。
- 动态维护窗口/静默：数据面新增 `V19__alert_maintenance_window.sql`（已同步 Helm，按租户/区域 RLS），`PostgresStore` 实现维护窗口列表/创建/删除；`Service.ProcessNotifications` 合并配置窗口与数据库动态窗口，窗口内延迟通知到 `endsAt` 并写 `alert.notification.deferred` 审计，结束后补发。内部端点 `GET/POST /api/v1/alert-maintenance-windows`、`DELETE /api/v1/alert-maintenance-windows/{windowId}`（POST/DELETE 需 ADMIN/OPERATOR + `X-User-Id`），创建/删除写区域审计 `alert.maintenance_window.create`/`.delete`，窗口跨度上限 30 天、来源/级别/类型过滤可选、ID 自动生成 `mw-<16hex>`。
- 控制面 BFF：`GET /api/v1/alert-maintenance-windows`（`alert:read`）与 `POST/DELETE`（`alert:write`，`Idempotency-Key`，写控制面审计 `alert.maintenance_window.create/delete`），契约 `contracts/openapi/alerts.yaml` 扩展；前端 `/alerts` 新增「告警静默/维护窗口」面板（列表、来源/级别过滤展示、新增/删除表单与只读禁用）。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/config/...
  TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresAlertTwoLevelEscalationWithTargets|TestPostgresAlertAutoEscalation' ./internal/alerting/...
  cd control-plane && mvn -B -Dtest='AlertMaintenanceWindowControllerIntegrationTest' test
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/alerts/AlertsPage.test.tsx && pnpm build
  ```
- 边界：本开发态完成两级升级对象别名与通知/审计链路、动态维护窗口持久化/API/BFF/页面；真实外部联系人/值班系统路由、真实短信/IM/SMTP 通道与目标环境静默演练归 M6 生产级验收，不写入真实联系人。

### 4.15 租户与区域治理：时区、数据留存、跨境策略与启停（FR-GOV-01、M3 系统设计功能补齐）

- 控制面模型：`tenant`（`tenant_id` 主键、名称、`status=ACTIVE|SUSPENDED`、创建/更新人与时间、修订号）与 `region`（`(tenant_id,region_id)` 主键、名称、IANA 时区、`data_retention_days` 1-3650（默认 365）、`cross_border_policy=ALLOW|DENY|REVIEW`（默认 `DENY`）、`status`、修订号；`tenant_id` 外键 `ON DELETE RESTRICT` 实现级联检查保护）；迁移 `V11__tenant_region.sql`（已同步 Helm），配置 `GOVERNANCE_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- 接口与权限：`GET /api/v1/tenants`（`tenant:read`，返回当前会话租户与同租户区域治理元数据；未初始化时返回合成默认视图 `version=0`，不返回设备/审计明细）、`POST /api/v1/tenants`（`tenant:write` 仅 ADMIN，初始化当前租户与当前区域，重复初始化 409，写 `tenant.create` 审计）、`GET /api/v1/regions/{regionId}`（`region:read`，跨区域 403 + `DATA_SCOPE_MISMATCH` DENY 审计）、`PATCH /api/v1/regions/{regionId}`（`region:write` 仅 ADMIN，部分更新名称/时区/留存天数/跨境策略/状态，校验 IANA 时区与取值范围，版本递增并写 `region.update` 前后快照审计）；首次更新未初始化区域时自动落库默认租户与区域元数据。契约 `contracts/openapi/governance.yaml`。
- 前端：新增 `/settings`「系统设置」页面（导航与懒加载路由），展示当前租户/区域治理配置与版本/更新人，ADMIN 可执行「初始化租户」与「编辑当前区域」表单（时区、留存天数、跨境策略、状态），只读角色禁用操作；`/access` 角色权限矩阵同步 `tenant:read/write`、`region:read/write`。
- 本地验证：
  ```bash
  cd control-plane && mvn -B -Dtest='GovernanceControllerIntegrationTest,PermissionCatalogTest' test
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/settings/SettingsPage.test.tsx && pnpm test
  ```
- 边界：本开发态完成租户/区域治理元数据持久化、权限/隔离/审计、契约与门户设置页；租户/区域删除级联检查的业务数据联动、跨租户平台级租户生命周期编排与目标环境配置中心/策略联动纳入 M6 生产级验收。

### 4.16 数据源与采集任务管理（FR-ING-04/06/07、M3 系统设计功能补齐）

- 数据面模型与持久化：新增 `V20__datasource_task.sql`（已同步 Helm，按租户/区域 RLS）：`datasource`（协议/模式/端点/sourceId/限流 `rate_per_second`/`burst`/`max_in_flight`/协议配置 JSONB/启停/版本）、`collection_task`（Cron 5 字段、IANA 时区、批量参数 JSONB、下次调度/最近执行状态、外键关联数据源）、`collection_task_run`（触发方式 `MANUAL|SCHEDULED|RETRY`、状态 `SUCCEEDED|FAILED`、attempt 1-3、`retry_of`、耗时、入库记录数、安全错误码/摘要）；配置 `DATASOURCE_ENABLED`（默认 false，本地 Compose/本地 Helm overlay 启用）、`DATASOURCE_SCHEDULER_INTERVAL`（默认 30s）、`DATASOURCE_HTTP_TIMEOUT`（默认 10s）。
- 数据源 API（数据面内部端点 + 控制面 BFF，读需 `datasource:read`/`task:read`，写需 `datasource:write`/`task:write`，OPERATOR/ADMIN 可写，VIEWER/AUDITOR 只读）：`GET/POST /api/v1/datasources`（分页/协议/模式/启停/名称过滤；配置禁止包含 password/secret/token/credential/api_key/private_key 等字段，端点不允许内嵌凭据）、`GET/PATCH /api/v1/datasources/{datasourceId}`、`POST /api/v1/datasources/{datasourceId}/test`（PULL/HYBRID 执行受控 HTTP 连通性测试并返回状态码/时延，PUSH 返回配置校验通过）。
- 采集任务 API：`GET/POST /api/v1/datasources/{datasourceId}/tasks`（PUSH 模式数据源拒绝创建定时拉取任务；Cron 5 字段解析支持 `*`、`*/n`、`a-b`、列表与 0-7 周字段，校验 IANA 时区与批量参数）、`GET/PATCH /api/v1/tasks/{taskId}`（启停/Cron/时区/批量参数，重新计算 `nextRunAt`）、`POST /api/v1/tasks/{taskId}:run`（立即执行并记录 `MANUAL` 执行记录，PULL/HYBRID 使用受控 HTTP 拉取并把批量参数作为查询参数，解析 JSON 数组/`events`/`items`/`records`/`data` 或行数统计，非 2xx/网络错误记录 `FAILED` 安全错误摘要）、`GET /api/v1/tasks/{taskId}/runs`（分页/状态过滤）、`POST /api/v1/tasks/{taskId}/runs/{runId}:retry`（仅 `FAILED` 记录可重试，attempt 递增至 1-3，`retryOf` 保持重试链，超限返回 409）。
- 调度与审计：数据面 `RunScheduler` 周期扫描到期启用任务，先通过 `ClaimTaskSchedule` 条件更新原子抢占并推进 `nextRunAt`，再创建 `SCHEDULED` 执行记录；控制面写 `datasource.create/update/test`、`task.create/update/run/run.retry` 审计（前后摘要不含协议配置值/凭据），数据面写对应区域审计链（结果 `SUCCESS|FAILURE`）；数据面写接口校验 `X-User-Id` 与 ADMIN/OPERATOR 角色，读取校验租户/区域 UUID 上下文。
- 契约与前端：新增 `contracts/openapi/ingest.yaml`（20 份 OpenAPI 类型生成），`/access` 权限矩阵同步 `datasource/task` 权限；前端新增 `/datasources`「数据源与采集任务」页面（数据源列表/新建/测试连通性/启停，采集任务列表/新建 Cron/批量参数/立即执行/启停，执行记录列表与失败重试，只读角色禁用写操作）。
- 本地验证：
  ```bash
  cd data-plane && go test -race -count=1 ./internal/datasource/... ./internal/config/...
  TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresDatasourceTaskStorePersistsAndIsolates ./internal/datasource/...
  cd control-plane && mvn -B -Dtest='IngestControllerIntegrationTest,PermissionCatalogTest' test
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/datasources/DatasourcesPage.test.tsx && pnpm build
  ```
  本地 PostgreSQL 16 集成测试验证 V20 持久化、同步/重试/抢占、跨租户不可见与无会话变量 RLS 隐藏；本地 Compose 冒烟验证经 BFF 创建数据源→连通性测试→创建任务→立即执行解析 1 条→执行记录→失败任务重试 attempt 2→VIEWER 403→审计可查→前端 `/datasources` 200。
- 边界：本开发态完成数据源/采集任务/执行记录的配置、Cron 调度、立即执行（PULL/HYBRID 受控 HTTP 拉取）、失败重试、权限/审计、契约与门户页面；G2-03 整改后 `HTTPRunner` 将拉取记录按 `StableEventID` 构造 `RawEvent` 并送入标准化/检测管线（支持 JSON 数组/包装对象/NDJSON，执行摘要记录入库条数并保留原失败重试语义）。外部数据源真实地址/凭据 Secret、真实协议适配器现场联调与目标环境长稳验证纳入 M6 生产级验收（不写入真实凭据）。

### 4.17 配置版本管理（FR-GOV-05、M3 系统设计功能补齐）

- 控制面模型与持久化：新增 `V12__config_version.sql`（已同步 Helm）：`config_version`（`id` 主键、`tenant_id`/`region_id`、`type`、`scope`、`version`、`checksum`、`content_ref`、`content` JSONB、`rollout_mode=FULL|INCREMENTAL|CANARY|SCHEDULED`、`canary_percent`（仅 CANARY 必填 1-100）、`effective_from/effective_until`（SCHEDULED 必须提供开始时间且结束晚于开始）、`status=DRAFT|PUBLISHED|ARCHIVED`、创建/发布人与时间；唯一约束 `(tenant_id,type,scope,version)` 保证版本号在类型+范围内单调递增）；配置 `CONFIG_VERSION_STORE`（默认 `postgres`，demo/test 为 `memory`）。
- API 与权限（读需 `config:read`，创建/发布需 `config:write` 仅 ADMIN，VIEWER/OPERATOR/AUDITOR 只读）：`GET /api/v1/configs`（分页与 `type/scope/status` 过滤，类型归一为大写、同类型+范围按版本倒序）、`POST /api/v1/configs`（创建 DRAFT 草稿：类型标识、scope 缺省 `region:<当前区域>`、content 必须为 JSON 对象且 ≤64 KiB、拒绝递归内嵌 password/secret/token/credential/api_key/private_key 等凭据字段、规范化 SHA-256 checksum 与 `config://<configId>/v<version>` content_ref）、`POST /api/v1/configs/{configId}:publish`（仅 DRAFT 可发布，非 DRAFT 返回 409、不存在/跨租户/跨区域返回 404，记录 publishedBy/publishedAt）。写 `config.create` 与 `config.publish` 审计（含前后完整摘要，不记录配置正文值）。
- 下发与对账：`GET /api/v1/rules:desired-state` 新增 `configs` 字段，返回当前区域每个类型+范围最新 `PUBLISHED` 配置版本；数据面 `internal/rulesync` 拉取期望配置，校验规范化 checksum 与生效窗口（未到生效时间或检查失败保留原已生效版本，窗口过期或中心移除则清除），持久化到状态文件（离线重启保留），并把 `configs` 版本/校验和写入区域 `actual.json` 快照供对账。
- 契约与前端：新增 `contracts/openapi/configs.yaml`（21 份 OpenAPI 类型生成），`/access` 权限矩阵同步 `config:read/config:write`；前端新增 `/configs`「配置版本管理」页面（类型/状态过滤、版本/校验和/内容引用/下发模式/发布轨迹列表、新建草稿、DRAFT 发布，只读角色禁用写操作）。
- 本地验证：
  ```bash
  cd control-plane && mvn -B -Dtest='ConfigVersionControllerIntegrationTest,PostgresConfigVersionStoreIntegrationTest,PermissionCatalogTest' test
  cd data-plane && go test -race -count=1 ./internal/rulesync/...
  python3 scripts/contract_check.py --strict
  bash scripts/release/test-migrations.sh
  cd frontend && pnpm gen:api && pnpm lint && pnpm typecheck && pnpm test -- src/features/configs/ConfigsPage.test.tsx && pnpm build
  ```
  Testcontainers PostgreSQL 16 集成测试验证 V12 迁移、版本单调递增、发布轨迹重载、重复发布冲突与跨租户/区域隔离；本地 Compose 冒烟验证经 BFF 创建草稿→发布→`rules:desired-state` 返回已发布配置→VIEWER 创建 403（`config:write`）→凭据字段 422→`config.create/config.publish` 审计可查→前端 `/configs` 200。
- 边界：本开发态完成配置版本化、发布轨迹、期望状态下发与数据面配置拉取/actual 快照对账；配置项的业务消费方（将配置内容热应用于具体数据面子系统）、归档状态流转与灰度为数据面节点的真实分桶下发、外部配置源/Secret 引用解析与目标环境配置中心联调纳入 M6 生产级验收；配置正文按设计不保存明文凭据。

### 4.18 检测规则执行成本排序与超时保护（FR-DET-05、M3 系统设计功能补齐）

- 执行顺序：规则编译期依据条件树估算相对执行成本（字段比较/存在性 1、范围比较与 `in` 2、`cidr` 与 `in_list` 3、`matches` 4、`time_window` 5，`all/any` 求和、`not` 加 1），优先级由风险等级派生（LOW 1 / MEDIUM 2 / HIGH 3 / CRITICAL 4）；检测引擎在初始化与 `ReplaceRules` 热替换时按**成本升序 + 优先级降序 + 规则 ID 升序**排序评估；策略仍按既有优先级（数值小者优先）覆盖动作。
- 超时与预算：`EngineOptions.RuleTimeout` 默认 200ms（环境变量 `DETECTION_RULE_TIMEOUT`，整体预算沿用 `DETECTION_BUDGET` 默认 2s）；单规则在独立工作协程中评估并受截止时间与 `rule_timeout` 标记约束，条件树递归在各节点检查截止时间，外部 `History` 等依赖阻塞时由计时器返回 `UNKNOWN` + 证据 `rule_timeout` 且不阻塞后续规则（TC-DET-02）；超时或整体预算耗尽（`evaluation_budget_exceeded`）均保留结果并标记未知，不静默丢失规则。
- 成本观测：检测结果新增 `cost_ms`（单规则评估耗时毫秒，含超时/阻塞等待时长），随 `compliance.result.v1` 事件输出；数据面 V21 `ALTER TABLE compliance_result ADD COLUMN cost_ms`（已同步 Helm）持久化，门户检测结果列表展示规则耗时；契约事件 Schema 与 `compliance-results.yaml` 同步可选 `cost_ms`/`costMs`。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/config/... ./internal/query/...`（`TestExecutionOrderCostAscendingPriorityDescending`、`TestRuleTimeoutDoesNotBlockOverallEvaluation`、`TestOverallBudgetExceededMarksRulesUnknown`）；`bash scripts/release/test-migrations.sh` 验证 V21；`python3 scripts/contract_check.py --strict`。
- 边界：成本估计为编译期相对权重（非真实毫秒标定），真实规则耗时分布与 P95/P99 目标环境基线、规则数量增长下的调度与并发压测纳入 M6 生产级验收；规则 DSL 未新增优先级字段，优先级按风险等级派生。

### 4.19 设备人工合并与拆分（FR-IDN-01、M3 系统设计功能补齐）

- 数据模型：数据面 V22 `device` 新增 `merged_into`/`merged_at`，新建 `device_merge_history`（`merge_id`、租户/区域、目标/来源设备 ID、`target_hash`/`source_hash`、`status=MERGED|SPLIT`、理由、来源快照（仅密文/HMAC）、继承字段、移动历史/结果 ID 清单与计数、创建/拆分人及时间），按租户/区域启用 FORCE RLS，并以部分唯一索引约束同一来源同时只有一条生效 `MERGED` 记录；对外设备身份统一为 64 位十六进制 `deviceIdHash`（由 `COALESCE(mac_hmac, hostname_hmac, ip_hmac)` 或 previous 列解析）。
- 人工合并：`POST /api/v1/devices/{deviceIdHash}/merge`（`device:write`，请求含 `sourceDeviceIdHash`、可选 `reason` ≤512，来源不得等于目标）。数据面在单事务内校验租户/区域并锁定目标/来源设备：来源行软删除（`deleted_at`、`merged_into`、`merged_at`），目标按 `COALESCE(target.col, source.col)` 继承来源缺失的身份/元数据字段并合并首末次时间（`first_seen=LEAST`、`last_seen=GREATEST`），将来源 `device_identity_history` 与 `compliance_result.device_id` 迁移到目标（冲突身份历史先删除），同时写入可逆快照 `device_merge_history`；控制面写 `device.merge` 审计（含 `mergeId`、来源/目标摘要、移动计数与理由）。
- 人工拆分：`POST /api/v1/devices/{deviceIdHash}/split`（`device:write`，按 `mergeId` 或 `sourceDeviceIdHash` 定位生效合并记录，可选 `reason`）。事务内先按快照回退目标继承字段（仅当目标当前值仍等于来源快照值时才清空，避免覆盖后续新观测），再按快照恢复来源设备行（清除 `deleted_at/merged_into/merged_at`）并回迁历史与检测结果，合并记录置 `SPLIT` 并记录 `split_by/split_reason/split_at`；控制面写 `device.split` 审计。
- 查询与别名：`GET /api/v1/devices/{deviceIdHash}/merges`（`device:read`）返回合并/拆分记录；检测结果按设备摘要过滤时通过 `device_merge_history` 的 `target_hash`/`source_hash` 扩展生效合并别名；事件入库 `pipeline.PostgresEventSink` 若经合并别名命中现有设备，仅刷新观测字段与 `last_seen`，不改写目标身份列，避免别名污染身份。
- 门户与契约：`contracts/openapi/devices.yaml` 新增 `/merges`、`/merge`、`/split` 与 `DeviceIdentityMergeRequest`/`DeviceMergeOperation`/`DeviceMergeHistoryPage`；门户 `/devices` 新增「身份治理」列与合并/拆分弹窗（来源摘要、合并原因、已合并来源列表、拆分原因与拆分按钮，只读角色禁用，成功后顶部提示已写入 `device.merge`/`device.split` 审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/query/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestDeviceMergeAndSplitPostgresLifecycle -v ./internal/query/...`（验证 V22 合并/拆分/历史回迁/别名查询/RLS 隔离）；`cd control-plane && mvn -B -Dtest='DeviceIdentityControllerIntegrationTest,DeviceSensitiveControllerTest' test`；`python3 scripts/contract_check.py --strict`；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`；`bash scripts/release/test-migrations.sh` 验证 V22。
- 边界：不提供自动身份归并策略调参界面与批量跨区域合并；合并快照仅保留受控字段与密文/HMAC 摘要，不保存 L3 明文；历史合并审计与长期对账口径、真实多区域身份分布演练纳入 M6 生产级验收。

### 4.20 设备配置快照、差异比对与一键恢复（FR-ENF-07、M3 系统设计功能补齐）

- 数据模型：数据面 V23 新建 `device_config_snapshot`（`snapshot_id`、租户/区域、`device_id_hash`、标签/原因、`source=MANUAL|PRE_COMMAND|PRE_RESTORE`、`command_id`、规范化 ACL `entries`、`entry_count`、SHA-256 `checksum`、抓取人/时间），按租户/区域启用 FORCE RLS，已同步 Helm 与迁移测试（12/23）。
- 快照抓取与差异：数据面 `internal/enforcement` 新增 `ConfigSnapshotService` 与内存/PostgreSQL 存储；`POST /api/v1/devices/{deviceIdHash}/config-snapshots` 经执行适配器 `Readback` 读取设备受限 ACL 状态，排序规范化后计算校验和并保存，写区域审计 `device.config_snapshot.create`；`GET /api/v1/devices/{deviceIdHash}/config-snapshots` 返回倒序快照列表；`GET .../config-snapshots/{snapshotId}/diff?against=current|<snapshotId>` 输出 `added`/`removed`/`identical` 与双端校验和。
- 下发前快照与一键恢复：执行编排层在首次 `Readback` 后通过可选 `WithConfigSnapshotRecorder` 保存 `PRE_COMMAND` 快照（同一 `command_id` 使用确定性快照 ID 幂等），快照保存失败时暂停命令而不跳过快照；`POST .../config-snapshots/{snapshotId}/restore` 先自动保存 `PRE_RESTORE` 当前状态快照，再调用适配器 `Rollback` 应用目标快照，并通过回读 `Compare` 校验，写入区域审计 `device.config_snapshot.restore`（含 `verified`、`pre_restore_snapshot_id`）；回读不一致返回 409 `CONFLICT_409`，恢复前快照可用于再次恢复。
- 权限、门户与契约：控制面 `DeviceConfigSnapshotController` 提供 4 个 BFF 接口，读取需 `enforcement:read`、抓取/恢复需 `enforcement:execute`（VIEWER/AUDITOR 只读），写请求幂等并记录控制面 `device.config_snapshot.create/restore` 审计；`contracts/openapi/devices.yaml` 同步路径与 `ACLConfigEntry`/`DeviceConfigSnapshot`/`DeviceConfigSnapshotList`/`DeviceConfigSnapshotDiff`/`DeviceConfigSnapshotRestoreResult` 模型；门户 `/devices` 新增「配置快照」列与弹窗（抓取、列表、比对当前、一键恢复，只读角色可查看不可执行，成功提示审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/enforcement/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresConfigSnapshotStoreAndAudit -v ./internal/enforcement/...`（V23 持久化、跨租户隔离、审计链与无上下文 RLS 返回 0 行）；`cd control-plane && mvn -B -Dtest='DeviceConfigSnapshotControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：快照内容为受限 ACL 状态（action/value）而非完整设备 running-config，真实厂商 SSH/NETCONF 配置抓取、对象存储长期归档、权限审批与目标环境现场恢复演练纳入 M6 生产级验收。

### 4.21 被动指纹分类与指纹库运营（FR-IDN-03/FR-IDN-05、M3 系统设计功能补齐）

- 数据模型：数据面 V24 新建 `fingerprint_rule`（信号类型 `UA|JA3|DHCP_OPTION55|SNMP_DESC`、匹配方式 `EXACT|PREFIX|CONTAINS`、模式、设备类型/厂商/型号/OS、置信度、优先级、启停、版本、创建/更新人时间；同租户/区域同信号同匹配方式模式唯一）与 `fingerprint_review`（设备/摘要、触发事件、命中规则、观察类型与置信度、信号类型与截断取值、`OPEN|CONFIRMED|CORRECTED|DISMISSED`、复核人/类型/备注/时间；同设备/信号/观察类型仅保留一条 `OPEN`），两表均启用 FORCE RLS 并同步 Helm/迁移测试（12/24）。
- 被动指纹提取与分类：数据面 `internal/fingerprint` 提供 `SignalExtractor` SPI（`Supports`/`Extract`，内置 UA、TLS JA3、DHCP Option 55（数字列表规范化排序）与 SNMP 描述提取器，支持 `WithExtractor` 扩展）；`Classify` 按规则命中后以“置信度 > 优先级 > 匹配精确度（EXACT>PREFIX>CONTAINS）> 指纹 ID”选择结果，输出设备类型、厂商/型号/OS、校验摘要与置信度；置信度低于 0.6 标记 `reviewRequired`。
- 管线与复核闭环：事件入库 `pipeline.PostgresEventSink` 经 `WithFingerprintClassifier` 在持久化设备前执行分类，以分类结果覆盖 `device.device_type` 与 `confidence`；低置信度命中在同一事务内写入 `fingerprint_review`（同设备/信号/类型幂等）；人工处理 `CORRECTED` 时同步将设备类型修正为 `reviewedType` 且置信度置 1.0，`CONFIRMED`/`CORRECTED`/`DISMISSED` 均写区域审计 `fingerprint.review.resolve` 与控制面审计。
- 接口与契约：数据面新增 `GET/POST /api/v1/fingerprints`（列表与 Upsert）、`GET /api/v1/fingerprints/accuracy`、`GET /api/v1/fingerprint-reviews?status=`、`POST /api/v1/fingerprint-reviews/{reviewId}/resolve`；控制面 `FingerprintController` BFF（`device:read` 读取、`device:write` 写入、幂等与 422 校验、写 `fingerprint.upsert`/`fingerprint.review.resolve` 审计）；新增 `contracts/openapi/fingerprints.yaml`（OpenAPI 总数 22）。准确率口径：`accuracy = confirmed / (confirmed + corrected)`，无复核样本返回 0，并按观察设备类型分组展示确认/纠正/忽略/待复核计数。
- 门户：`/devices` 页头新增「指纹库」按钮，弹窗展示规则数/启用数/复核状态计数/复核准确率与按类型明细、规则列表与新增/编辑表单（信号类型/匹配方式/模式/设备类型/厂商/置信度/优先级）、复核记录与状态筛选（确认/纠正/忽略；纠正需填写设备类型），只读角色可查看但不可写入。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/fingerprint/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresFingerprintStoreLifecycleAndRLS|TestPostgresEventSinkAppliesFingerprintClassificationAndReview' -v ./internal/fingerprint/... ./internal/pipeline/...`（V24 持久化、FORCE RLS 0 行、跨租户隔离、审计链、设备类型修正、低置信度事务内复核与幂等）；`cd control-plane && mvn -B -Dtest='FingerprintControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：当前分类器为规则库（不含训练模型/在线学习），UA/JA3/DHCP/SNMP 信号来自标准化事件字段，真实现网采集器联调、大规模指纹运营与准确率生产验收纳入 M6 生产级验收。

### 4.22 终端在线状态机、IP/MAC 绑定历史与 IP 池（FR-IDN-04、M3 系统设计功能补齐）

- 数据模型：数据面 V25 扩展 `device.status` 约束（新增 `STALE`、`ARCHIVED`），新建 `ip_pool`（`pool_id`、租户/区域、名称、IPv4 CIDR、VLAN、描述、创建/更新人与时间；同租户/区域 CIDR 与名称唯一，FORCE RLS），已同步 Helm 与迁移测试（12/25）。
- 在线状态机：数据面 `internal/lifecycle` 实现 `UNKNOWN → ACTIVE(ONLINE) → STALE(>5min) → INACTIVE(OFFLINE, >24h) → ARCHIVED(>90d)` 状态机阈值与评估函数，`QUARANTINED`/`BLOCKED` 在 90 天内保持原状态、超过 90 天未上报归档 `ARCHIVED`；`Sweeper` 按租户/区域 RLS 作用域批量更新并返回迁移计数，数据面进程按 `DEVICE_LIFECYCLE_ENABLED`（默认 true）与 `DEVICE_LIFECYCLE_INTERVAL`（默认 1m，本地 Compose 为 5s）周期扫描。设备查询 API 映射 `ACTIVE↔ONLINE`、`INACTIVE↔OFFLINE`，并新增外部状态 `STALE`、`ARCHIVED`。
- 绑定历史：事件入库 `pipeline.PostgresEventSink` 在事件事务内将每次观测到的 MAC、IP、主机名写入 `device_identity_history`（L3 密文 + HMAC + 上一版 HMAC、source、weight、observed_at，唯一索引幂等），不改变设备当前摘要语义；`GET /api/v1/devices/{deviceIdHash}/identities` 按观测时间倒序返回绑定历史，仅输出 L3 掩码值（`l3.MaskMAC/MaskIP/MaskHostname`）与来源/权重/时间，跨租户/区域不可见。
- IP 池：数据面 `internal/ippool` 校验名称（≤128）、IPv4 CIDR（`/8`–`/32`，规范化网络地址）、VLAN（1–4094）与描述（≤256），同租户/区域名称或 CIDR 冲突返回 409；`totalAddresses` 对 `/31`、`/32` 按主机数计，其余扣除网络与广播地址；利用率按设备当前解密 IP 在池内去重统计并四舍五入 4 位小数；`GET/POST /api/v1/ip-pools` 写区域审计 `ip_pool.create`。
- 控制面、契约与门户：控制面 `DeviceController` 增加 `GET /api/v1/devices/{deviceIdHash}/identities`（`device:read`），新增 `IPPoolController` 提供 `GET/POST /api/v1/ip-pools`（读取 `device:read`、创建 `device:write`、幂等并写 `ip_pool.create` 审计，422/409 透传）；`contracts/openapi/devices.yaml` 增加 `STALE/ARCHIVED` 状态与绑定历史、IP 池路径及模型（OpenAPI 总数保持 22）。门户 `/devices` 状态筛选与标签新增「失联」「已归档」，身份治理列新增「绑定历史」弹窗（仅掩码值），页头新增「IP 池」弹窗（列表展示 CIDR/VLAN/可用/已用/利用率，运营与管理角色可创建，只读角色可查看不可创建，成功提示已写入 `ip_pool.create` 审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/lifecycle/... ./internal/ippool/... ./internal/query/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresSweeperTransitionsAndScopeIsolation|TestPostgresIPPoolStoreUsageAndRLS|TestPostgresDeviceIdentityHistoryAndLifecycleStatuses|TestPostgresEventSinkRecordsIdentityBindingHistory' -v ./internal/lifecycle/... ./internal/ippool/... ./internal/query/... ./internal/pipeline/...`；`cd control-plane && mvn -B -Dtest='DeviceIdentityControllerIntegrationTest,IPPoolControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`（12/25）；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：状态机为周期扫描而非实时流式超时事件，当前扫描范围限定配置租户/区域；绑定历史仅保存埋点事件观测且受限 200 条返回；IP 池利用率基于区域内设备当前 IP 解密统计（单次最多 50000 行），不进行跨区域汇总；真实大规模终端存活探测、ICMP/ARP 主动探测、多区域 IP 池容量与生产级故障/性能演练纳入 M6 生产级验收。

### 4.23 身份字段来源可信度融合与跨设备冲突待确认队列（FR-IDN-02、M3 系统设计功能补齐）

- 评分规则：数据面 `internal/identity/fusion.go` 按系统设计 §5.3 解析来源可信度权重（控制器 1.0 / DHCP 0.95 / SNMP 0.85 / RADIUS 0.8 / DNS 0.7 / NetFlow 0.6，未识别时回退标准化事件来源可信度、默认 0.8），按 `基础分 = source_weight × quality`、`生效分 = 基础分 × 2^(-Δt/24h)` 计算时间衰减；同分时较新观测胜，观测时间相同且基础分高者胜，否则保留当前绑定。
- 数据模型与融合：数据面 V26 为 `device` 增加 `mac_score/ip_score/hostname_score`（融合基础分）与 `mac_observed_at/ip_observed_at/hostname_observed_at`，新建 `device_identity_conflict`（租户/区域 FORCE RLS、OPEN 冲突唯一索引、仅密文与 HMAC）；事件入库 `pipeline.PostgresEventSink` 更新既有设备时在事务内 `FOR UPDATE` 读取当前各字段生效分并按权重与衰减裁决是否替换，未胜出的观测仍写入 `device_identity_history`（`weight` 记录解析后的来源可信度），绑定历史继续只存密文/HMAC。
- 冲突待确认队列：同一事件观测值（MAC/IP/主机名）命中同租户/区域其他未删除设备当前或上一代 HMAC 时，在同一事务写入 `device_identity_conflict`（幂等去重，最多记录 20 台冲突设备）；数据面 `internal/identityconflict` 提供 `GET /api/v1/identity-conflicts?status=OPEN|CONFIRMED|DISMISSED`（仅返回 L3 掩码值与来源/权重/观测时间）与 `POST /api/v1/identity-conflicts/{conflictId}/resolve`（`CONFIRMED` 或 `DISMISSED` + 备注 ≤512，仅 `OPEN` 可处理，重复处理 409，写区域审计 `identity.conflict.resolve`）。
- 控制面、契约与门户：控制面新增 `IdentityConflictController` BFF（查询 `device:read`、处理 `device:write`，UUID/状态/决策/备注校验，写 `identity.conflict.resolve` 审计，404/409/422 透传）；`contracts/openapi/devices.yaml` 同步两个路径与 `IdentityConflict`/`IdentityConflictList`/`IdentityConflictResolveRequest` 模型（OpenAPI 总数保持 22）；门户 `/devices` 页头新增「身份冲突」弹窗（状态筛选、字段/掩码/来源/权重/时间/新归属与冲突设备摘要、处理备注、确认新归属/忽略按钮，处理结果展示确认人与备注；只读角色可查看不可处理，成功提示已写入 `identity.conflict.resolve` 审计）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/identity/... ./internal/identityconflict/... ./internal/pipeline/...`；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresEventSinkFusesIdentityAndRecordsConflict|TestPostgresIdentityConflictStoreListResolveAndRLS' -v ./internal/pipeline/... ./internal/identityconflict/...`；`cd control-plane && mvn -B -Dtest='IdentityConflictControllerIntegrationTest,DataPlaneClientTest' test`；`python3 scripts/contract_check.py --strict`；`bash scripts/release/test-migrations.sh`（12/28）；`cd frontend && pnpm test -- src/features/devices/DeviceListPage.test.tsx && pnpm test:e2e:states`。
- 边界：冲突队列为人工确认/忽略操作队列，不自动合并或拆分设备（需人工使用既有 `/merge`/`/split` 接口）；`CONFIRMED`/`DISMISSED` 仅记录处理结论与审计，不自动改写另一方设备字段；评分来源识别基于事件 source/source_id/source_type 标识匹配，真实控制器/DHCP/RADIUS/NetFlow 适配器接入与生产级数据质量调参纳入 M6 生产级验收。

### 4.24 限速动作与设备维度执行熔断（FR-ENF-01/FR-ENF-03、M3 系统设计功能补齐）

- 统一动作模型：`action.command.v1`、`enforcement.proto` 与 `contracts/openapi/actions.yaml` 的 `ActionType` 枚举补充 `RATE_LIMIT`，数据面 V27 扩展 `action.action_type` 数据库约束，`enforcement.ActionRateLimit` 与模拟适配器支持限速动作（目标为限速值，缺省 `10mbit`；设备状态项 `RATE_LIMIT <value>`），回读比对、快照回滚与幂等去重沿用统一链路；`ResultProcessor` 可消费 `RATE_LIMIT` 合规结果并生成命令，默认不强制审批（仅规则 `requireApproval` 或 HIGH/CRITICAL 风险触发审批）；`ALLOW` 仍为策略语义（跳过设备动作生成），不产生设备指令。前端动作类型标签同步为「限速」。
- 设备维度熔断：数据面 `internal/enforcement/circuit_breaker.go` 按 `device_id_hash` 维护 `CLOSED → OPEN → HALF_OPEN` 状态机，默认连续 5 次执行失败打开 30 秒，半开仅放行 1 次探测，探测成功关闭并清零失败计数、探测失败立即重新打开；仅统计设备执行/回读失败，`UNSUPPORTED`、`INVALID`、熔断拒绝本身与成功复位不计入失败。编排层在下发前调用 `Allow`，熔断期间不再调用设备，命令结果记录 `FAILED/CIRCUIT_OPEN` 并作为可重试错误进入既有退避、重试上限与死信告警链路；进程暂停/取消时释放半开探测名额，避免设备长期停留在半开。
- 配置与契约：`ENFORCEMENT_CIRCUIT_FAILURE_THRESHOLD`（默认 5）与 `ENFORCEMENT_CIRCUIT_OPEN_TIMEOUT`（默认 30s）可覆盖熔断阈值与打开时长，本地 Compose 显式配置，非正值回落默认；OpenAPI/Proto/事件契约与端口枚举顺序保持一致，前端 API 类型重新生成。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/enforcement/... ./internal/config/...`（覆盖连续 5 次打开、打开期间快速拒绝与 `RetryAfter`、30 秒后半开单探测与并发拒绝、探测成功关闭、探测失败重开、按设备隔离、编排层跳过设备调用与半开恢复、`RATE_LIMIT` 执行/回读/回滚）；`python3 scripts/contract_check.py --strict`；`cd frontend && pnpm gen:api && pnpm typecheck && pnpm test`。
- 边界：本阶段仅验证模拟器与本地契约/编排测试；真实厂商限速命令模板、现网设备熔断与高并发同设备串行化演练纳入 M6 生产级验收，不以本地结果外推生产验收。

### 4.25 同设备串行执行锁（FR-ENF-03/FR-ENF-04、§5.7）

- 分布式设备锁：持久路径复用 `action.lease_owner`/`action.lease_until` 作为设备维度租约（租约时长由 `ENFORCEMENT_COMMAND_LEASE` 控制，默认 `30s`）；PostgreSQL `Claim`、`ClaimPending` 与生效窗口到期的 `ClaimExpiredEffective` 在领取事务内先按 `tenant_id + region_id + device_id_hash` 计算 `pg_advisory_xact_lock` 串行化同设备领取，并以 `NOT EXISTS` 检查同设备其他命令是否存在有效租约（`lease_owner IS NOT NULL AND lease_until > now()`）。领取事务提交后咨询锁自动释放，执行期间由命令租约持续占位：运行/校验/重试/补偿保留租约，暂停与终态清理租约；租约过期后其他副本可接管，避免进程崩溃导致设备长期锁死。
- 串行与并行语义：同设备仅一条命令可进入设备执行，其余命令保持 `PENDING/CREATED` 等待下一轮领取；`ProcessInScope` 在设备被其他命令占用时返回 `ErrClaimLost`，`ClaimPending` 跳过忙碌设备并继续恢复其他设备命令；不同设备咨询锁键不同，可被不同副本并行领取执行。内存 Store 路径（本地/测试）按设备摘要信号量串行化并在锁前重新读取命令，等待锁遵守调用方 context 超时，避免重复执行同一条命令。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/enforcement/...`（内存路径同设备串行、跨设备并行、等待锁遵守 context 超时）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户且 `NOBYPASSRLS`，FORCE RLS）执行 `TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/enforcement/...`（`Claim`/`ClaimPending` 同设备并发领取拒绝与跨设备放行、租约到期接管、两副本并发恢复 10 条同设备命令仅串行执行且全部 `SUCCEEDED`、跨设备同时进入 `Apply` 并行执行，以及既有恢复/审批/审计集成测试全部通过）。
- 边界：同设备串行锁与并发领取使用本地 PostgreSQL 16 与模拟适配器验证；真实设备长耗时命令锁续租、跨区域多副本长稳压测与生产级并发演练纳入 M6 生产级验收，不以本地结果外推生产验收。

### 4.26 风险累计评估窗口（FR-DET-04、§5.4）

- 算法口径：数据面 `internal/detection/risk.go` 实现风险权重（LOW 1 / MEDIUM 2 / HIGH 3 / CRITICAL 5）× 置信度（事件质量分归一化，缺省 1.0）累加，同规则在窗口内只保留最大贡献，窗口外与候选时间之后的记录忽略；累计分 `riskScore` 映射 CRITICAL ≥10、HIGH ≥6、MEDIUM ≥3，否则 LOW；最终 `riskLevel` 取规则基础等级与累计阈值等级的较高者，只升级不降级，避免影响既有单规则策略与审批判断。
- 持久化与幂等：数据面 V28 为 `compliance_result` 增加 `risk_score`（累计风险分）与 `risk_contribution`（单条基础贡献，供窗口去重），并增加 `(tenant_id, region_id, device_id_hash, evaluated_at DESC) WHERE verdict='FAIL'` 部分索引；`PostgresStore.SaveResult` 在同一事务内按设备/窗口加 `pg_advisory_xact_lock` 串行计算，历史仅统计 `FAIL` 结果并排除当前 `result_id`（重放幂等），结果与 Outbox 事件载荷同时写入累计后的 `risk_level`/`risk_score`；内存/文件存储（`MemoryStore`/`WriterStore`）与 `RetryStore` 提供相同增强语义，`Runtime` 返回值与 `compliance.result.v1` 事件均携带 `risk_score`。
- 配置、契约与门户：`DETECTION_RISK_WINDOW`（默认 5m）可调整评估窗口，Compose 显式配置；`compliance.result.v1` 与 `contracts/openapi/compliance-results.yaml` 增加可选 `risk_score` 字段（向后兼容，旧数据缺省视为 0），控制面 BFF `DataPlaneClient.ComplianceResult` 透传 `riskScore`，前端检测结果列表在风险级别下展示「风险分 xx.xx」。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/query/... ./internal/config/...`（权重/阈值/置信度、同规则去重与窗口边界、内存/Writer 风险增强、Runtime 返回与事件输出、配置默认值与覆盖）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`）验证跨事件累计 3/6/9/12 升级 CRITICAL、同规则重复不放大、窗口外重新累计、跨设备隔离、置信度缩放、V28 字段与 Outbox 载荷一致及查询返回 `riskScore`；控制面 `DataPlaneClientTest`/`BffControllerIntegrationTest` 验证 `riskScore` 反序列化与 BFF 透传；`bash scripts/release/test-migrations.sh`（12/28）、契约 strict、前端类型/单测与 Playwright states（83 passed）、文档/Helm 门禁通过；本地 Compose 冒烟验证同设备多 `HIGH` 规则累计 3/6/9/12 升级 `CRITICAL`、重复规则去重、BFF `riskScore` 返回、审计链校验 `valid=true`，清理冒烟数据后链校验保持通过。
- 边界：风险累计为规则结果窗口累计，不引入 R3 行为模型/机器学习评分；规则 DSL 语义、处置/审批/告警权限口径保持既有约束，生产级长时间窗口稳定性与大规模数据量性能验证纳入 M6 生产级验收。

### 4.27 动态解封关联告警自动关闭（FR-POL-05、FR-ALT-01、§5.6/§5.8）

- 联动链路：分析员通过 `POST /api/v1/false-positives` 标记名单误命中并提供 `listId`/`entryId` 时，在名单条目动态解封（置为 `DISABLED` 并记录复核 ID 与原因）后，数据面按检测结果的 `deviceIdHash` 与 `ruleId` 调用 `alerting.Service.CloseRelatedByDeviceRule`，自动关闭同租户/区域、同设备、同规则的活跃告警（`NEW`/`ACKNOWLEDGED`/`ESCALATED`）。
- 状态机与通知：关联告警在单个事务内按合法状态机迁移 `活跃态 → RESOLVED → CLOSED`，写入 `alert_event` 的 `RESOLVED`/`CLOSED` 事件；待发送的旧通知置为 `DROPPED`，仅入队最终 `CLOSED` 通知，避免解封后仍发送过期告警通知；其他规则或其他设备的告警保持不变，重复调用幂等返回 0。
- 规则关联补全：数据面 `enforcement.PostgresCommandStore.ListAlerts` 通过 `action_alert.action_id` 关联 `action.rule_id` 输出规则 ID，`alerting.ActionAlert` 与处置告警同步（`SyncActionAlerts`）将 `ruleId` 写入告警记录，使处置失败/回读不一致告警可按设备与规则精确匹配。
- 审计与门户：区域审计链写入 `alert.resolved` 与 `alert.closed`（含 `alertId`、前后状态、操作者与动态解封说明），`false_positive.marked` 审计详情增加 `alertsClosed` 计数；控制面既有误报 BFF 与 `/compliance-results` 标记弹窗无需改契约即可展示联动结果。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/falsepositive/... ./internal/enforcement/... ./cmd/dataplane/...`（告警关闭服务校验/审计、误报关闭关联告警调用与失败中止、处置规则 ID 透传）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，V1..V28）`TestPostgresCloseRelatedAlertsOnDynamicUnblock_STD_ALT_03` 验证 1 条匹配告警关闭且同设备异规则/异设备告警不受影响、事件/通知/审计链与幂等，以及 `TestPostgresRetryExhaustionPersistsDeadLetterAndAlert` 规则 ID 透传；本地 Compose 冒烟经 BFF 标记误报联动名单解封并关闭关联告警，`/api/v1/alerts/{alertId}` 返回 `CLOSED`、`resolvedBy`/`closedBy` 已记录，区域审计链 `valid=true` 且 `false_positive.marked.detail.alertsClosed=1`。
- 边界：本功能仅覆盖误报标记触发的名单动态解封联动关闭；人工直接调用名单解封接口无设备/规则上下文，不自动关闭告警（G2-18 已评估并保留为 [ADR-0016](adr/0016-design-realization-deviations.md) 声明的受控边界，直接解封仅更新名单状态并写审计，告警由运营台人工确认/关闭）；生产级通知渠道与告警关联策略联调纳入 M6 生产级验收。

### 4.28 规则冷却窗口动作保护（FR-DET-01、FR-ENF-03、§5.4/§5.5、STD-RULE 4.4/5）

- 语义口径：规范要求「同一设备同一规则在 `cooldown` 内只产生一次动作」，`cooldown` 最小 1 分钟。数据面 `detection.Rule`/`CompiledRule` 保留 `window.cooldown`，仅在 `verdict=FAIL` 时写入 `Result.CooldownMs` 与 `compliance.result.v1` 可选字段 `cooldown_ms`（正整数毫秒，向后兼容，旧事件缺省不启用冷却）。
- 动作去重：处置消费端 `ResultProcessor` 在生成动作前按 `deviceIdHash + ruleId` 与候选 `commandId` 调用 `Orchestrator.HasRecentAction`；内存路径扫描命令存储，PostgreSQL 路径查询 `action` 表 `requested_at` 落在 `[evaluatedAt - cooldown, evaluatedAt]` 且 `command_id` 不同的既有动作。命中冲突时保留检测结果与审计链路但不生成新动作（返回 `handled=false`）；相同 `command_id` 的重放仍走既有幂等链路，不同规则或窗口外结果不受影响。
- 契约与边界：`contracts/events/compliance.result.v1.json` 增加可选 `cooldown_ms`（`minimum: 60000`，仅 FAIL 携带）；规则 DSL/控制面编译校验口径不变。冷却仅约束自动处置动作生成，不抑制检测结果落库、风险累计、告警与审计；生产级高并发同规则抖动压测与影子运行纳入 M6 生产级验收。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/detection/... ./internal/enforcement/...`（FAIL 结果/事件携带 `cooldown_ms`、PASS 不携带；内存路径窗口内跳过不同目标动作、窗口外恢复、同结果重放幂等、不同规则不受影响）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，V1..V28）`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresResultProcessorCooldown -v ./internal/enforcement/...` 验证持久路径 `HasRecentAction` 冲突检测/排除同 `command_id`/冷却窗口内跳过与窗口外新动作；契约 strict、文档与 Helm 门禁通过。

### 4.29 规则影响面评估（FR-DET-02、§5.5 校验链）

- 接口与口径：控制面新增 `POST /api/v1/rules:impact`（`rule:write`，幂等键过滤），请求 `{rule, samples, totalDevices?}`，对每条脱敏样本事件 `{deviceId, event, history?}` 编译并评估规则谓词，统计 `sampleSize`、去重 `sampledDevices`、命中 `matchedSamples` / 去重 `matchedDevices`、`hitRate`（4 位小数）；提供 `totalDevices` 时按「命中设备占比 × 目标设备总数」向上取整外推 `estimatedDeviceCount`，未提供时等于 `matchedDevices`。样本 1–1000 条、`deviceId` 非空 ≤128、事件/历史必须为对象、`totalDevices` 0–10000000 且不小于样本身份去重数，规则校验失败或样本非法返回 422。
- 门户与契约：`/rules` 新增「影响面评估」按钮、样本 JSON 与可选目标设备总数输入，展示预计命中设备数、样本/命中设备数与命中率，只读角色禁用；`contracts/openapi/rules.yaml` 新增路径与 `ImpactRequest`/`ImpactSample`/`ImpactReport` schema（OpenAPI 总数保持 22），前端类型同步生成。
- 本地验证：`cd control-plane && mvn -B -Dtest='RuleImpactServiceTest,RuleControllerIntegrationTest,ControllerOpenApiContractTest' test`；`cd frontend && pnpm test -- src/features/rules/RulesPage.test.tsx`；`python3 scripts/contract_check.py --strict`；本地 Compose 经控制面 BFF 调用 `POST /api/v1/rules:impact` 返回命中设备数与 `hitRate`，只读角色 403，前端 `/rules` 返回 200。
- 边界：影响面为基于调用方提供脱敏样本的估算值，不扫描全量设备/原始明文事件；G2-11 整改后已补齐影子模式开关 `DETECTION_SHADOW_MODE=true`（仅评估落结果/审计、不生成处置动作）与内部样本抽取端点 `POST /api/v1/rule-samples:extract`（需 ADMIN/OPERATOR/AUDITOR、条数上限 1000、仅返回脱敏证据摘要/设备 HMAC、写区域审计 `rule.sample.extract` 并对 IP/MAC/邮箱兜底脱敏）；4 周影子试点运行与生产误报校准归 M6-08/M6-10。

### 4.30 告警聚合与抑制窗口（FR-ALT-03、§5.8）

- 聚合口径：系统设计 §5.8 要求同设备、同规则在 5 分钟内合并计数并按设备/规则/动作维度抑制提醒。数据面 `alerting.PostgresStore.Record` 默认聚合窗口 `DefaultAggregationWindow=5m`（可通过 `SetAggregationWindow` 调整）：无确定性 `AlertID` 的输入先在窗口 `[occurredAt-5m, occurredAt]` 内按去重键查找活跃告警（`NEW/ACKNOWLEDGED/ESCALATED`）；未命中且携带 `DeviceIDHash + RuleID` 时再按「同来源 + 同类型 + 同设备摘要 + 同规则」查找活跃告警，命中则 `occurrences+1`、`last_seen_at`/`updated_at` 取较大值并写入 `RECURRED` 事件，不重复入队通知；异规则、异设备、窗口外（`last_seen_at < cutoff`）或已关闭告警均新建告警。
- 来源事件幂等：新增数据面 `V29__alert_aggregation_occurrence.sql`（同步 Helm）创建 `alert_occurrence`（租户/区域 FORCE RLS，`(tenant_id, region_id, source_key)` 唯一）并给 `alert_event` 增加 `seq` 顺序列，保证同事务事件（如聚合 `RECURRED`、解封 `RESOLVED→CLOSED`）按插入顺序稳定排序。`AlertInput.SourceKey` 指向来源事件唯一键；处置告警同步 `SyncActionAlerts` 使用 `action-alert:<commandId>:<kind>` 类键（`DedupKey = SourceKey`），重复同步按 `alert_occurrence` 幂等返回既有告警且不增加计数，不同命令在窗口内合并到同一条告警。并发写入按来源/去重键与设备规则维度获取排序后的 `pg_advisory_xact_lock`，避免并行重复建单。
- 契约与校验：`AlertInput.SourceKey` 为内部字段（≤256，禁止包含 L3 明文），不新增对外接口字段；告警查询、状态机、通知、审计与告警维护窗口行为保持不变。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/...`；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，应用数据面 V1..V29）`TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/alerting/...` 验证来源键重复幂等、同设备同规则窗口内计数合并（`occurrences=2`、事件 `CREATED/RECURRED`）、异规则/异设备不合并、窗口外新建告警、`SyncActionAlerts` 跨命令合并与重复同步不增计数，以及既有生命周期/升级/通知/维护窗口/区域隔离集成测试全部通过；`bash scripts/release/test-migrations.sh`（12/29，断言 `alert_occurrence` 表归属数据面与 `alert_event.seq` 列）。
- 边界：窗口为处理时间（事件 `occurredAt`）窗口，默认 5 分钟；抑制仅作用于通知去重与合并计数，不丢弃检测结果/审计记录；完整抑制策略（按设备/规则/动作维度可配置静默规则）与生产级高并发聚合稳定性验证纳入 M6 生产级验收。

### 4.31 平台运维告警（FR-ALT-04、§5.8/§11.4）

- 统一告警中心接入：数据面 `alerting.Service.EvaluatePlatformHealth` 将节点离线、磁盘使用率过高与接入/检测/处置错误率纳入统一告警中心（`source=PLATFORM`，`Actor=system`），使用稳定去重键持续聚合 `occurrences`，不重复建单；`NODE_OFFLINE`（CRITICAL）、`DISK_USAGE_HIGH`（HIGH/CRITICAL 按阈值）、`INGEST_ERROR_RATE`/`DETECTION_ERROR_RATE`/`ENFORCEMENT_ERROR_RATE`（HIGH，达到 2 倍阈值为 CRITICAL）。消息仅含节点 ID/角色/路径/比率与窗口计数，不包含 L3 明文或原始报文。
- 节点离线链路：控制面新增节点令牌认证的 `GET /api/v1/nodes:health`（`X-Node-Token` + 默认 mTLS，跳过业务身份头，返回调用节点同租户/区域的节点列表与派生健康状态，不返回密钥哈希；契约 `contracts/openapi/nodes.yaml` 同步）；数据面 `noderegistry.Agent.FetchNodeHealth` 使用已持久化节点令牌周期拉取同区域节点健康快照，区域告警 worker 将 `health=OFFLINE` 且非 `REVOKED` 的节点记为 `NODE_OFFLINE` 告警。Prometheus 侧 `DataPlaneDown`/`ControlPlaneDown` 规则继续覆盖进程级不可抓取场景。
- 磁盘与错误率：`alerting.CollectDiskUsage` 通过 `statfs` 采集 `ALERT_DISK_PATHS`（逗号分隔）所在文件系统使用率，按 `ALERT_DISK_WARNING_RATIO`（默认 0.80）与 `ALERT_DISK_CRITICAL_RATIO`（默认 0.90）分级；错误率基于接入/检测/处置累计计数快照的窗口增量（首轮仅建立基线，窗口样本数低于 `ALERT_ERROR_RATE_MIN_SAMPLES` 默认 20 不评估），超过 `ALERT_ERROR_RATE_THRESHOLD`（默认 0.02）告警。评估周期 `ALERT_PLATFORM_OPS_INTERVAL` 默认 30s，Compose/staging values 已配置（本地采集 `/tmp`）。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/noderegistry/... ./internal/config/...`（策略默认/非法值归一、节点离线/磁盘分级/错误率阈值边界与最小样本、错误率基线、稳定去重聚合、磁盘采集去重与非法路径跳过、节点健康拉取请求头/响应解析/无令牌跳过）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V29）`TestPostgresPlatformOpsAlerts_STD_ALT_04` 验证 `PLATFORM` 告警落库、节点/磁盘聚合计数、错误率告警与区域审计链；`cd control-plane && mvn -B -Dtest='NodeControllerIntegrationTest,ControllerOpenApiContractTest' test` 验证节点健康端点鉴权（缺令牌/非法令牌/业务身份头伪造均 401）、区域隔离、不泄漏令牌哈希与 `no-store`、OpenAPI 对照。
- 边界：错误率基于进程内累计计数窗口增量，进程重启后首轮重新建立基线；G2-20 整改后新增 Outbox/死信/待发通知积压快照（`PLATFORM_BACKLOG`，支持阈值告警与恢复）与 `ALERT_CERT_FILES` 额外证书文件监控，平台运维类稳定去重告警支持自动恢复；生产级节点规模、真实磁盘水位、真实 ingress/内部 mTLS 证书挂载与长稳错误率基线演练纳入 M6 生产级验收。

### 4.32 通知模板可配置（FR-ALT-02、§5.8）

- 配置方式：数据面支持 `ALERT_NOTIFY_TEMPLATES`（内联 JSON）或 `ALERT_NOTIFY_TEMPLATES_FILE`（JSON 文件），两者互斥且启动时 fail-closed 校验（未知字段、非法模板语法/占位符、主题控制字符或超长、多个 JSON 对象均拒绝）。
- 模板结构：`{"default":{"subject":"...","body":"..."},"email":{...},"webhook":{...},"sms":{...},"im":{...},"log":{...}}`，字段可选；渠道模板缺省字段回落到 `default`，仍未配置则使用内置默认格式（保持既有告警通知内容与契约不变）。占位符支持 `{{.NotificationID}}`、`{{.AlertID}}`、`{{.EventType}}`、`{{.Level}}`、`{{.State}}`、`{{.Title}}`、`{{.Message}}`、`{{.Source}}`、`{{.Kind}}`、`{{.Channel}}`、`{{.Attempts}}`、`{{.MaxAttempts}}`，禁止任意函数调用；通知标题/消息/来源为脱敏元数据，不包含 L3 明文。
- 渠道渲染：邮件使用渲染后的 `subject`/`body`（主题自动去除换行/控制字符避免邮件头注入，默认主题 `[TCGP] 告警 ...` 与正文摘要格式保持兼容）；Webhook 在配置模板时向 JSON 对象追加 `subject`/`text` 字段并保持原有字段与 HMAC 签名（基于最终载荷）；SMS/IM 使用渲染后的 `subject`/`message`；日志渠道使用渲染后的 `body`，否则回落既有单行摘要日志。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/... ./internal/config/... ./cmd/dataplane/...`（模板 JSON 解析与未知字段/非法语法/未知占位符/控制字符/超长/多对象拒绝、渠道回落与占位符渲染、主题换行清理、邮件自定义主题/正文 base64 解码校验、Webhook/SMS/IM/日志模板渲染与签名回归、`ALERT_NOTIFY_TEMPLATES`/`_FILE` 配置解析）。
- 边界：模板仅影响通知文本渲染，不改变告警状态机、聚合/抑制、重试/降级与告警内容字段；模板文件权限与密钥注入由部署层 Secret/ConfigMap 管理，生产级多渠道模板运营校验纳入 M6 生产级验收。

### 4.33 维护窗口结束摘要补发（FR-ALT-03/FR-ALT-02、§5.8）

- 摘要口径：维护窗口内命中的通知被延迟（保留 `alert/alert_event`、`PENDING`、`maintenance_window` 标记与 `alert.notification.deferred` 审计）；窗口结束到期后，`ProcessNotifications` 将同一窗口的延迟通知按窗口名称分组，合成为一条 `EventType=DIGEST` 摘要通知发送（`AlertTitle` 含窗口名与条数、`AlertMessage` 仅列告警元数据与摘要、`AlertLevel` 取组内最高级别、载荷含 `digest=true`/`alert_count`/`alerts` 元数据，不包含 L3 明文）。
- 状态与失败：摘要发送成功后组内所有延迟通知置为 `SENT`（不重复发送单条通知）；发送失败按各通知尝试次数指数退避调用 `MarkNotificationFailed` 保留 `PENDING` 重试，耗尽时按既有降级渠道与 `NOTIFICATION_FAILED` 告警/审计处理，摘要通知与单条通知共用通知模板与渠道 SPI。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/...`；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V29）`TestPostgresMaintenanceWindowDigestSummary_STD_ALT_04` 验证窗口内 2 条告警延迟并保留 `PENDING`/`alert.notification.deferred`，窗口结束仅发送 1 条摘要（含窗口名、2 条标题与 `alerts` 载荷），2 条通知转为 `SENT`，审计链保持 4 条；既有单条维护窗口集成测试与告警生命周期测试保持通过。
- 边界：摘要按窗口名称合并单批领取的到期延迟通知（单轮最多 50 条，剩余由后续 worker 周期继续补发），不改变检测/处置与告警内容；生产级大规模窗口内积压与长窗口演练纳入 M6 生产级验收。

### 4.34 规则/策略/配置同步校验失败告警（FR-DET-02、§5.4）

- 告警接入：数据面 `rulesync.Worker` 新增 `AlertSink` 选项，规则下发校验失败（`RULE_COMPILE_FAILED`，含 `ruleId`/`desiredVersion`/失败原因）、策略期望项校验失败（`POLICY_SYNC_REJECTED`）与配置期望项校验失败（`CONFIG_SYNC_REJECTED`，如 checksum 不匹配）时保留上一已生效规则/策略/配置并写入统一告警中心（`source=PLATFORM`、`Actor=rule-sync`、稳定去重键 `rulesync:<kind>:<resource>:<version>` 聚合计数），消息仅含资源 ID/版本与失败原因摘要，不包含原始 L3 明文。
- 保留与降级语义：规则编译/校验失败继续保持既有 ACK `FAILED`、上一已生效版本不变与基础规则兜底；策略/配置非法时保留上一生效版本，不影响其他规则同步；告警写入失败只记录日志，不阻断规则同步与 ACK 闭环。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/rulesync/... ./cmd/dataplane/...`（`TestWorkerReportsRulePolicyAndConfigRejections` 验证规则 checksum/编译失败、策略重复绑定与配置 checksum 失败分别上报三类 rejection、保留基础规则且不应用非法规则）。
- 边界：告警失败原因来自同步校验错误摘要，不包含原始报文；生产级规则灰度越界自动暂停告警与多副本同步失败聚合验证纳入 M6 生产级验收。

### 4.35 平台运维告警自动恢复（FR-ALT-01/FR-ALT-04、§5.8）

- 自动恢复链路：`EvaluatePlatformHealth` 在节点恢复 `ONLINE`、磁盘使用率回落到告警阈值以下或错误率窗口（样本数达到最小样本）回落到阈值以下时，按稳定去重键调用 `PostgresStore.ResolveActiveByDedupe`，将对应活跃告警（`NEW`/`ACKNOWLEDGED`/`ESCALATED`）按合法状态机迁移到 `RESOLVED`（`resolved_by=system`），写入 `RESOLVED` 事件、恢复通知与区域审计 `alert.resolved`；无活跃告警时幂等返回 0，重复评估不重复迁移/不重复审计，已恢复条件再次满足时创建新告警。
- 边界语义：`REVOKED`/`UNKNOWN` 节点不再触发新告警也不自动恢复；无窗口样本（计数增量低于最小样本）不做错误率自动恢复，避免静默期误恢复；自动恢复仅到 `RESOLVED`，`CLOSED` 仍由人工或联动流程确认。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/alerting/...`（`TestEvaluatePlatformHealthAutoRecoversWhenConditionClears_STD_ALT_04`）；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V29）`TestPostgresPlatformOpsAlertsAutoRecover_STD_ALT_04` 验证节点/磁盘恢复自动 `RESOLVED` 与 `CREATED→RESOLVED` 事件、错误率恢复自动 `RESOLVED`、重复评估幂等与区域审计链（3 次创建 + 3 次恢复）；既有平台运维告警与生命周期测试保持通过。
- 边界：自动恢复仅覆盖平台运维类稳定去重告警；业务告警恢复仍按告警策略/人工确认或动态解封联动处理，生产级节点抖动与阈值调参演练纳入 M6 生产级验收。

### 4.36 设备画像属性（FR-IDN-03、§5.3）

- 数据来源：事件入库 `PostgresEventSink` 在同一事务从标准化事件显式字段（`device.vendor`/`vendor`、`device.model`/`model`、`device.os_type`/`os_type`/`device.os.type`/`os.type`、`device.os_version`/`os_version`/`device.os.version`/`os.version`、`device.open_ports`/`open_ports`/`device.ports`/`ports`）提取画像，指纹分类命中时厂商/型号/OS 类型以分类结果优先；新增 `V30__device_profile_attributes.sql`（同步 Helm）为 `device` 增加 `open_ports jsonb`（CHECK 为数组或 NULL）。
- 归一化与更新语义：开放端口接受数组、JSON 数组字符串或逗号/分号/空白分隔字符串，仅保留 0–65535 整数并去重升序，上限 256 个，无有效端口写 NULL；后续事件仅更新本次观测到的非空画像字段（`COALESCE(NULLIF(...), ...)`），不会清空既有画像；设备合并继承目标缺失画像，拆分时按快照条件回退。
- 查询与展示：`GET /api/v1/devices`（数据面 `internal/query` → 控制面 BFF）在原有摘要外输出可选 `deviceType/vendor/model/osType/osVersion/openPorts`，门户 `/devices` 列表新增「设备画像」列；不触碰 L3 身份密文/HMAC 语义。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/pipeline/... ./internal/query/...`；临时 PostgreSQL 16（`tcgp_migrate` 非超级用户 `NOBYPASSRLS`，FORCE RLS，V1..V30）`TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/pipeline/... ./internal/query/...` 验证画像落库、增量更新保留、合并继承与拆分回退；`cd control-plane && mvn -B -Dtest='DataPlaneClientTest,ControllerOpenApiContractTest,BffControllerIntegrationTest' test` 与 `cd frontend && pnpm vitest run src/features/devices/DeviceListPage.test.tsx`；`bash scripts/release/test-migrations.sh`（当前 13/30，断言 `device.open_ports` 仅归属数据面）。
- 边界：画像仅来自事件显式字段与指纹分类，不做主动扫描/OUI 推断；生产级资产画像完整度、厂商型号字典与大规模开放端口采集纳入 M6 生产级验收。

### 4.37 标准化映射配置版本化与热更新/回滚（FR-NRM-01、§5.2）

- 配置方式：复用配置版本管理（`config_version` V12）与规则/配置期望状态下发，配置类型固定 `NORMALIZATION`，范围固定 `source:<SOURCE_TYPE>`（如 `source:SYSLOG`、`source:HTTP_PULL`，与正文 `sourceType` 大小写不敏感一致）；正文示例：`{"sourceType":"HTTP_PULL","version":2,"fieldMap":{"sev":"severity"},"enumMap":{"device.type":{"laptop":"WORKSTATION"}},"unitMap":{"event.bytes":{"from":"KB","to":"B"}},"timezone":"Asia/Shanghai"}`，`version` 为映射版本（正整数，与配置外层版本号独立，支持回滚到旧映射版本）。
- 映射语义：`fieldMap` 在 JSON 提取时间/身份/字段前生效（重命名源字段，禁止链式映射）；`enumMap` 按字段做大小写不敏感枚举归一；`unitMap` 在同一量纲内换算（字节 B/KB/MB/GB/TB/KiB/MiB/GiB/TiB、时长 MS/S/MIN/H）；`timezone` 为无时区 JSON 时间提供 IANA 时区解析并统一转 UTC。校验拒绝未知字段、空键/值、链式字段映射、不支持或跨量纲单位、非法时区。
- 热更新与回滚：数据面 `rulesync.Worker` 校验配置 checksum 与映射正文后通过 `normalize.Registry.ReplaceMappings` 原子切换（`RWMutex`，在途事件使用旧快照不受影响），未配置或期望状态移除后恢复内置默认映射；映射配置随 `rule-sync-state.json` 持久化，离线重启后自动恢复。控制面新增 `POST /api/v1/configs/{configId}:rollback`（仅 ADMIN / `config:write`，仅 PUBLISHED/ARCHIVED 目标，以目标内容创建新的 PUBLISHED 版本并立即全量生效，写 `config.rollback` 审计并记录 `rollbackOf=<configId>/v<version>`；DRAFT 目标或当前生效内容与目标一致返回 409）；数据面收到旧映射版本内容后热回滚，注册表另保留最近 10 个历史版本支持 `Rollback(sourceType)` 显式回退。非法映射/checksum 失败写入 `CONFIG_SYNC_REJECTED` 告警并保留上一已生效映射。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/normalize/... ./internal/rulesync/... ./cmd/dataplane/...`（解析校验、字段/枚举/单位/时区归一、热更新、原子替换、非法映射拒绝、回滚与离线重启恢复）；`cd control-plane && mvn -B -Dtest='ConfigVersionControllerIntegrationTest,ControllerOpenApiContractTest' test`（回滚权限/跨区域 404/草稿 409/同内容 409/新版本 PUBLISHED 与审计、期望状态版本切换与 OpenAPI 契约）；`cd frontend && pnpm vitest run src/features/configs/ConfigsPage.test.tsx`（配置版本页回滚按钮、幂等键与审计提示）。
- 边界：映射配置仅处理标准化字段/枚举/单位/时区，不修改检测规则、L3 脱敏与身份 HMAC 语义；映射配置由租户/区域隔离的配置版本管理，生产级大规模映射灰度/回滚演练纳入 M6 生产级验收。

### 4.38 每日自动巡检报告（§11.4、FR-OBS-01~02）

- 巡检项：`certificate`（配置证书目标与采集 TLS/mTLS 证书，过期/剩余 ≤7 天 `FAIL`、≤预警窗口 `WARN`）、`disk`（`INSPECTION_DISK_PATHS`，未配置回退 `ALERT_DISK_PATHS`，按告警/严重阈值分级）、`backlog`（PostgreSQL 区域待处理计数：未发布 outbox、`PENDING/FAILED` 接入死信、处置死信、`PENDING` 告警通知，按告警/失败阈值分级）、`reconcile`（区域自治最近对账：未对账 `WARN`，`OFFLINE` 或连续失败 ≥3 `FAIL`，差异/不同步/失败 `WARN`）、`backup`（`INSPECTION_BACKUP_DIR` 最近产物年龄，未配置 `SKIPPED`、目录不可访问/超龄 `FAIL`）。单项无配置数据源时标记 `SKIPPED`，报告整体取最严重等级（忽略 `SKIPPED`）。
- 生成与持久化：`inspection.Service` 按 UTC 日期幂等生成（每天首次调度或启动时生成，后续同日检查不重复生成/审计），写入 `<INSPECTION_REPORT_DIR>/inspection-<YYYY-MM-DD>.json` 与 `latest.json`（原子替换、权限 `0640`），并写区域审计 `inspection.report.generated`（资源 `inspection:<date>`，正文仅计数/路径/阈值/证书时间，不含 L3 明文与凭据）。报告/审计失败仅记录错误日志不阻断服务，审计失败时不落盘报告。
- 内部端点：`GET /api/v1/inspections/latest`、`GET /api/v1/inspections/{YYYY-MM-DD}`（缺报告 404、非法日期 422）、`POST /api/v1/inspections:run`（仅 `ADMIN`/`OPERATOR`，立即重新生成当日报告）；均校验租户/区域作用域头一致并返回 `Cache-Control: no-store`。Compose 与 staging 默认开启巡检（`INSPECTION_ENABLED=true`、`INSPECTION_REPORT_DIR=/tmp/inspection`），本地备份目录未配置时备份项为 `SKIPPED`。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/inspection/... ./internal/config/... ./cmd/dataplane/...`（证书过期/预警、磁盘分级、积压阈值、对账各状态、备份目录缺失/空/超龄、UTC 日幂等与跨日生成、审计失败不落盘、报告文件与 `latest.json`、HTTP 端点作用域/角色/日期校验）；本地 Compose 重建后 `GET /api/v1/inspections/latest`（携带租户/区域头）返回当日报告，日志 `inspection report generated`。
- 边界：巡检为进程内周期任务 + 本地/持久化 JSON 报告，不替代目标环境真实备份恢复演练、外部证书生命周期管理与生产级 24h 巡检调度；真实备份目录、对象存储与监控平台联动纳入 M6 生产级验收。

### 4.39 标准化错误策略与事件去重（FR-NRM-01、§5.2/§4.7）

- 错误策略：数据源配置 `config.errorPolicy` 支持 `SKIP` / `DEGRADE` / `BLOCK`（缺省 `BLOCK`，校验拒绝其他值与非法类型）；数据面每 `INGEST_ERROR_POLICY_REFRESH_INTERVAL`（默认 30s）从区域数据源表加载启用数据源的 `sourceId → errorPolicy` 映射（租户/区域 RLS 隔离，刷新失败保持上一缓存，未知来源回落 `BLOCK`）。
- 处理语义：`SKIP` 丢弃标准化失败事件并计入 `ingest.skipped`（不写死信、不告警）；`DEGRADE` 调用 `Normalizer.NormalizeDegraded` 生成降级标准化事件（尽量保留可解析字段/身份候选键，时间回落接收时间，质量分按完整度 0 计算且不超过 0.5，写入 `fields["ingest.degraded"]=true` 与 `fields["ingest.error"]=invalid_json|missing_event_time|invalid_time|syslog_parse_failed|normalize_failed`，不回显原始报文/凭据）并继续下游，计入 `ingest.degraded`；`BLOCK`（默认，或降级器不可用）进入死信队列、计入 `ingest.dead_lettered` 并触发 `normalize_blocked` 接入告警。
- 事件去重：接入管线按 `event_id` 在 `INGEST_DEDUP_TTL`（默认 24 小时，等于最大重放窗口）内去重，重复事件直接丢弃并计入 `ingest.duplicates`；`INGEST_DEDUP_REDIS_ADDR` 配置时使用 Redis `SET key token NX PX ttl` 跨副本共享（键前缀 `tcgp:ingest:dedup:<tenant>:<region>:`，Redis 不可用自动回落本机内存去重），未配置 Redis 使用有界 TTL 内存表（`INGEST_DEDUP_MAX_ENTRIES`）；死信/输出失败路径释放占用以支持死信重放与重试，成功/降级成功事件保留占用。
- 数据源独立限流：`datasource.LimitCache` 按同一刷新周期从区域数据源表加载启用数据源的 `sourceId → {ratePerSecond, burst, maxInFlight}`（RLS 隔离、空/非法值忽略、刷新失败保留上一缓存），接入管线 `ingest.LimiterRegistry` 通过 `LimitResolver` 在事件处理时按 `source_id` 解析独立限流，未配置数据源回落 `INGEST_RATE_PER_SEC/INGEST_BURST/INGEST_MAX_IN_FLIGHT` 全局默认；配置刷新后下一次访问热更新令牌桶速率/突发容量/并发上限并保留既有桶对象，降低突发容量时裁剪当前令牌避免超发；超限仍按原语义计 `ingest.rate_limited`/`ingest.backpressure` 并告警。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/... ./internal/normalize/... ./internal/pipeline/... ./internal/datasource/... ./internal/config/... ./cmd/dataplane/...`（数据源 `errorPolicy` 解析与校验、错误策略缓存/默认/替换、数据源限流缓存/默认回落/非法忽略、按源解析与热更新/并发背压/桶对象复用、内存去重 TTL/释放/容量淘汰、Redis 去重 `SET NX PX`/token 释放/故障回落、管线 SKIP/DEGRADE/BLOCK 与去重/死信重试释放、降级事件质量分与不回显原始报文）；`TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresErrorPolicyRefresh_STD_NRM_01\|TestPostgresLimitCacheRefresh_STD_ING_06' ./internal/datasource/...` 验证数据源策略与限流配置刷新、更新生效与跨租户隔离。
- 边界：事件去重 TTL 以单事件 ID 为键，不替代检测结果/处置指令幂等；生产级多副本 Redis 高并发去重与长窗口内存/缓存容量验证纳入 M6 生产级验收。

### 4.40 接入协议处理器插件 SPI（FR-ING-02、§5.1）

- SPI 与生命周期：数据面新增 `internal/ingest/plugin`，插件实现 `Initialize(cfg) / Start(ctx, handler) / Stop(ctx) / Status() / UpdateConfig(cfg)`，支持 `Register` 工厂注册、`Load` 初始化、`StartPlugin/StopPlugin` 启停、`UpdateConfig` 配置热更新与 `List/Status` 状态查询（状态 `REGISTERED/STARTING/RUNNING/STOPPED/FAILED`，记录 `startedAt/stoppedAt/updatedAt/restarts/lastError/configKeys`，不返回配置值）。`Manager` 在独立协程监督插件执行并 recover panic，异常退出/崩溃标记 `FAILED` 后按 `1s` 起始指数退避自动重启（默认最多 3 次），不影响宿主与其它插件；`UpdateConfig` 失败保留原配置与运行状态。
- 内置插件：`syslog`（UDP/TCP/TLS 监听地址、`sourceId`、TLS 证书文件，热更新时重启监听）、`http_pull`（`id`/`url`/`interval`/`timeout`/`requireTls`/`caFile`/`clientCertFile`/`clientKeyFile`/`headers`，热更新时重建拉取源）、`webhook`（HTTP Push 兼容接入，见 §4.43）、`dhcp`（DHCPv4 原生 UDP 接入，见 §4.44）、`dns`（DNS 原生 UDP/TCP 接入，见 §4.45）、`radius`（RADIUS 计费请求原生 UDP 接入，见 §4.46）、`snmp`（SNMP Trap/Inform 原生 UDP 接入，见 §4.47）、`flow`（NetFlow v5/v9、IPFIX 与 sFlow v5 原生 UDP 接入，见 §4.48）、`tacacs`（TACACS+ 计费请求原生 TCP 接入，见 §4.49）、`prometheus_pull`（Prometheus 文本暴露抓取，见 §4.50）、`prometheus_write`（Prometheus Remote Write v1 接收，见 §4.50）、`otel_http`（OpenTelemetry OTLP/HTTP JSON 接入，见 §4.51）、`influx_write`（InfluxDB 行协议 HTTP 接入，见 §4.52）、`fluent_forward`（Fluentd Forward v1 协议 TCP 接入，见 §4.53）与 `beats`（Beats/Lumberjack v2 协议 TCP 接入，见 §4.54）经同一 SPI 注册并由 `Manager.Run` 启动，替换原直接启动路径且保持既有连接/TLS 校验/统计行为；无来源配置时仍记录无源启动日志。
- 独立进程插件：`ProcessPlugin` 通过 stdin 下发 `{"type":"init|config|stop",...}` JSON 行，子进程通过 stdout 输出 `ingest.RawEvent` JSON 行（必须含 `event_id`/`source_id`，缺 `received_at` 补齐当前时间），stderr 截断记录；子进程异常退出返回错误由 `Manager` 隔离并重启。`INGEST_PROCESS_PLUGINS_FILE` 指向 JSON 数组定义（`[{"name":"custom-proto","command":"/path/plugin","args":["--stdio"],"enabled":true,"config":{...}}]`），启动时注册并按 `enabled` 自动启动。
- 内部端点：`GET /api/v1/ingest/plugins`、`GET /api/v1/ingest/plugins/{name}`、`POST /api/v1/ingest/plugins/{name}:start|stop`、`PUT /api/v1/ingest/plugins/{name}/config`（JSON 配置对象）；均校验 `X-Tenant-Id`/`X-Region-Id` 与当前区域一致，写操作仅 `ADMIN/OPERATOR`，返回 `Cache-Control: no-store`；未知插件 404、非法配置 422、停止超时 504。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/plugin/... ./cmd/dataplane/...`（注册重名/非法名、Load 初始化失败、启动/停止/状态/热更新与拒绝保留、panic 隔离与自动重启、HTTP 端点作用域/角色/404/422、内置 syslog UDP 接收与热更新、内置 http_pull 拉取与热更新、独立进程事件解码/异常退出与配置更新、进程插件定义加载）；本地 Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `syslog`/`http_pull` 插件状态。
- 边界：内置插件使用进程内监督（Go panic recover），外部协议处理器建议使用 `ProcessPlugin` 独立进程实现崩溃隔离；Go 动态库 `.so` 加载与插件签名校验未在本阶段实现，生产级多协议插件隔离/资源配额/长稳重启演练纳入 M6 生产级验收。

### 4.41 可配置 L3 脱敏策略（FR-NRM-02、§5.2）

- 策略模型：数据面 `internal/l3.MaskPolicy` 定义对外视图脱敏策略，包含占位符与主机名/IPv4/IPv6/MAC/账号保留位数；`L3_MASK_PLACEHOLDER`、`L3_MASK_HOSTNAME_PREFIX`、`L3_MASK_HOSTNAME_SUFFIX`、`L3_MASK_IPV4_OCTETS`、`L3_MASK_IPV6_SEGMENTS`、`L3_MASK_MAC_OCTETS`、`L3_MASK_ACCOUNT_CHARS` 从环境变量加载后经 `ParseMaskPolicy` 校验，非法值（占位符为空/超长/含空白、控制字符、`.`、`:`，保留位数越界或非数字）在启动阶段 fail-closed，禁止静默回落默认策略。
- 安全上限：默认策略保持设计约定（占位符 `***`、主机名首尾各 2、IPv4 前 2 段、IPv6 首段、MAC 前 3 段、账号首字符），保留位数上限即默认值，只能配置为更严格（允许 `0` 完全脱敏），不能弱化默认脱敏强度；MAC 掩码段固定为 `**` 以保持既有视图契约，IPv6 掩码段使用配置占位符。
- 生效范围：区域查询存储 `query.PostgresStore`（设备列表主机名/IP、设备绑定历史 MAC/IP/主机名）与身份冲突存储 `identityconflict.PostgresStore`（冲突值脱敏展示）均注入同一策略；L3 密文存储、HMAC 索引、授权明文接口与审计语义不变。启动日志仅输出去敏策略配置摘要（`l3 mask policy: placeholder=... hostnamePrefix=...`），不包含任何 L3 明文或密钥。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/l3/... ./internal/config/... ./internal/query/... ./internal/identityconflict/... ./cmd/dataplane/...`（默认策略兼容既有契约值、自定义占位符/保留位数与 0 保留、零值策略回落默认、非法占位符与越界保留位数拒绝、环境变量解析含 0 与非法值 fail-closed、查询存储与冲突存储自定义策略脱敏、启动策略构造校验）。
- 边界：脱敏策略当前对全部对外视图统一生效，按租户/区域差异化脱敏与视图级策略模板归后续需求；生产级敏感字段全链路扫描与脱敏强度验收纳入 M6 生产级验收。

### 4.42 应急名单批量撤销（§11.4）

- 能力说明：数据面 `POST /api/v1/lists/{listId}/entries:revoke` 将名单 ACTIVE 条目副本批量置为 `DISABLED` 并记录原因，支持两种互斥模式：`all=true` 撤销当前名单在全部目标区域的 ACTIVE 条目，或 `entryIds`（去重、单次最多 10000 条）按条目 ID 批量撤销；`reason` 必填（1–500 字符）且写入数据面区域审计 `list.entries.revoke`。撤销成功后推进名单版本并使本地/Redis 匹配索引缓存失效，未命中或已禁用的条目按幂等处理返回 `revoked=0`，不回显任何 L3 明文。
- 响应与审计：返回 `listId/mode(ALL|IDS)/requested/revoked/version/reason/revokedAt`，其中 `revoked` 为跨目标区域实际由 `ACTIVE` 迁移为 `DISABLED` 的条目副本数；数据面审计记录 `mode/requested/revoked/version` 与原因，控制面 BFF `POST /api/v1/lists/{listId}/entries:revoke` 另写 `list.entries.revoke` 审计（只记录 `mode/requested/revoked/version`，不记录条目明文或原因）。写操作要求数据面 `ADMIN/OPERATOR` 与控制面 `list:write`；PostgreSQL 使用单事务批量 UPDATE，内存 Store 使用锁内批量更新。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/lists/...`（批量按 ID 撤销跨区域副本、全部撤销、幂等、校验 `all`/`entryIds` 互斥与必填 `reason`、跨区域拒绝、HTTP 角色/校验/无明文响应、审计链校验）；`TEST_POSTGRES_DSN=... go test -race -count=1 -run TestPostgresStoreLifecycleAndRLSIsolation ./internal/lists/...` 验证 PostgreSQL 单事务批量更新、区域副本状态与原因落库及 RLS 隔离；控制面 `ListControllerIntegrationTest`/`DataPlaneClientTest` 与前端 `ListsPage.test.tsx` 覆盖 BFF 转发、审计与页面幂等键/原因校验。
- 边界：批量撤销当前为同步请求，10 万级条目全量撤销的异步任务化、审批联动与跨区域批量传输限流/长事务演练纳入 M6 生产级验收；目标环境真实多区域名单批量撤销现场验证待执行。

### 4.43 HTTP Push/Webhook 与 CEF/LEEF 兼容解析（FR-ING-03、§5.1/§5.2）

- Webhook 插件：内置 `webhook` 插件由 `INGEST_WEBHOOK_ADDR`/`INGEST_WEBHOOK_PATH`/`INGEST_WEBHOOK_SOURCE_ID`/`INGEST_WEBHOOK_TOKEN`/`INGEST_WEBHOOK_MAX_BODY_BYTES` 配置（见 §3.1 配置表），仅 `POST`；令牌支持 `Authorization: Bearer <token>` 与 `X-Webhook-Token` 常量时间校验，缺失/错误返回 401，`GET` 返回 405，正文超限 413，非法/空正文或单请求超过 1000 条事件返回 422，成功返回 202 与 `{"accepted":N,"sourceId":...,"sourceType":"http_push"}`。单次请求支持 JSON 单对象、JSON 数组或 `{"events":[...]}`（缺省 `event_id` 使用 `StableEventID` 确定性幂等键，`received_at` 接受 RFC3339）以及 CEF/LEEF 多行文本（`format=cef_leef` 元数据）。监听配置支持 `PUT /api/v1/ingest/plugins/webhook/config` 热更新重启，非法配置保留原配置。
- CEF/LEEF 解析：`normalize.ParseCEFLEEF` 解析 CEF `CEF:Version|Vendor|Product|Version|Sig|Name|Severity|Extension` 与 LEEF 1.x/2.x（支持 `^`、制表符、`0x09` 等分隔符）；保留原始扩展键，并将 `src/sourceip/source_address → ip`、`smac/sourcemac/source_mac → mac`、`shost/dvchost/sourcehost/devhost → hostname`、`suser/usrname/user → account`、`rt/end/start/devtime/readtime → time`（10/13 位 epoch 秒/毫秒或 RFC3339）映射到标准键；缺失时间的 CEF/LEEF 回退 `ReceivedAt` 并降低完整度；普通 JSON 报文保持既有解析路径，`http_push` 来源可信度默认 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/normalize/... ./internal/ingest/... ./internal/config/... ./internal/pipeline/... ./cmd/dataplane/...`（CEF/LEEF 解析与字段映射、缺时间回退、非法报文拒绝、Webhook 鉴权限流/JSON/CEF/LEEF 接入/热更新/停止、配置默认与非法值 fail-closed、插件装配缺少令牌拒绝）；Compose 重建后 data-plane 健康检查 200，未配置 `INGEST_WEBHOOK_ADDR` 时默认不暴露 Webhook 监听。
- 边界：当前提供 HTTP Push/JSON、CEF/LEEF、Prometheus 抓取/Remote Write v1/v2（§4.50）、OpenTelemetry OTLP/HTTP JSON/Protobuf 与 gRPC（§4.51）、InfluxDB 行协议（§4.52，兼容 Telegraf/Vector/自定义 SDK 通用输出）、Fluentd Forward v1（§4.53，兼容 Fluentd/Vector/Logstash）与 Beats/Lumberjack v2（§4.54，兼容 Filebeat/Logstash beats 输入）兼容适配器；HTTP/TCP 适配器提供可选进程内 TLS/mTLS（默认关闭，未配置证书时保持当前行为）；第三方旁路工具中 Filebeat 可直接经 Beats 接入，Zeek/Suricata 可经 Syslog/CEF/JSON/Webhook/Fluent/Filebeat 转发接入，开发态旁路容器编排模板见 §4.55（平台不托管其进程）；AD/LDAP 目录与认证按 ADR-0006 由企业 IdP 联邦/组同步完成，平台不直连 AD（DHCP/DNS/RADIUS/SNMP/Flow/TACACS+ 原生接入见 §4.44~§4.49）；生产级证书签发/网关限流/凭据轮换与现网联调纳入 M6 生产级验收。

### 4.44 DHCPv4 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `dhcp` 插件由 `INGEST_DHCP_UDP_ADDR`（必填，启用监听）与 `INGEST_DHCP_SOURCE_ID` 配置，支持 `PUT /api/v1/ingest/plugins/dhcp/config` 热更新重启监听，非法配置（缺少 `udpAddr`、空 `sourceId`）拒绝并保留原配置；Compose 默认启用容器内 UDP `:6767`（不对外发布端口）。
- 报文解析：`internal/ingest/dhcp.ParsePacket` 校验 DHCPv4 固定头（236 字节 + `0x63825363` magic cookie、`op`/`htype`/`hlen`/`hops` 合法性），解析 `xid`/`flags`/`chaddr`/`ciaddr`/`yiaddr`/`siaddr`/`giaddr` 与常用选项（53 消息类型 DISCOVER/OFFER/REQUEST/DECLINE/ACK/NAK/RELEASE/INFORM、12 主机名、50 请求 IP、51/58/59 租期与 T1/T2、54 服务器标识、55 参数请求列表、60 厂商类、61 客户端标识、81 FQDN、82 Relay Agent），非法选项长度/未知消息类型/截断报文丢弃并限频记录日志。输出 JSON 事件映射 `mac`/`ip`/`hostname` 与 `dhcp.*` 字段（`ip` 优先 `yiaddr` > `ciaddr` > UDP 远端地址，`dhcp.option55` 以逗号分隔供指纹提取器使用），事件时间取接收时间，`event_id` 为 `StableEventID(sourceId, payload)` 幂等键；`sourceType=dhcp` 来源可信度 0.9，来源权重由身份融合按 `dhcp` 关键词解析为 0.95。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/dhcp/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（DISCOVER/ACK 解析与字段映射、非法头/选项拒绝、插件 UDP 接收/畸形包丢弃/热更新 sourceId/优雅停止、DHCP JSON 标准化与设备键/可信度、配置解析与主程序装配）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `dhcp` 状态 `RUNNING`。
- 边界：当前实现 DHCPv4 UDP 报文解析（不含 DHCPv6/IPv6 中继与 DHCP Snooping 交换机联动），生产级 DHCP 服务器/中继实际对接、租约审计与高并发长稳验证纳入 M6 生产级验收。

### 4.45 DNS 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `dns` 插件由 `INGEST_DNS_UDP_ADDR`/`INGEST_DNS_TCP_ADDR`（至少一个）与 `INGEST_DNS_SOURCE_ID` 配置，支持 `PUT /api/v1/ingest/plugins/dns/config` 热更新重启监听；Compose 默认启用容器内 UDP/TCP `:5353`（不对外发布端口）。
- 报文解析：`internal/ingest/dns.ParseMessage` 解析 DNS 头（ID/flags/opcode/rcode/各段计数）与问题段，答案记录支持 A/AAAA/CNAME/NS/PTR/MX/TXT/SRV/SOA 及未知类型十六进制截断值，支持域名压缩指针（防循环/越界，标签与名称长度校验）；解码 `dns.id/flags/response/opcode/rcode/qname/qtype/qclass/answer_count/answers` 与 `dns.client_ip`，普通查询来源为客户端 IP；PTR 响应从反向名（`in-addr.arpa`/`ip6.arpa`）提取 `ip` 并从 PTR 答案提取 `hostname`，与标准化 `ip_hostname` 设备键及身份来源权重（DNS 0.7）衔接；畸形报文/截断记录丢弃并限频日志。UDP 直接按报文处理，TCP 按 2 字节长度前缀分帧并关闭空闲/停止连接。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/dns/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（查询/A 响应/PTR 与 IPv6 反向/多记录类型解析、压缩循环与越界/截断/非法长度拒绝、插件 UDP/TCP 收发/畸形包丢弃/热更新/优雅停止、DHCP 后新增配置装配、DNS 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `dns` 状态 `RUNNING`。
- 边界：当前为 DNS 报文被动解析（不实现递归解析/缓存、DNSSEC 验证与 DoH/DoT 解密）；生产级 DNS 服务器/交换机镜像流量对接与高并发长稳验证纳入 M6 生产级验收。

### 4.46 RADIUS 计费原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `radius` 插件由 `INGEST_RADIUS_UDP_ADDR`、`INGEST_RADIUS_SECRET`（必填 16–128 字符，经 Secret 注入）与 `INGEST_RADIUS_SOURCE_ID` 配置；仅接受 `Accounting-Request`（code=4）并按 RFC 2866 校验请求认证字（`MD5(Code+ID+Length+16 零+Attributes+Secret)`，常量时间比较），认证失败/非计费请求/畸形报文丢弃且限频日志。共享密钥缺失时启动 fail-closed；Compose 本地演示密钥仅用于开发，不对外发布端口。支持配置热更新重启监听。
- 报文解析：`internal/ingest/radius.ParsePacket` 校验头长度与属性长度边界（属性条数上限 256），解析 User-Name、NAS-IP-Address、Framed-IP-Address/Netmask、Calling/Called-Station-Id、NAS-Identifier、Acct-Status-Type（START/STOP/INTERIM_UPDATE/ACCOUNTING_ON/OFF）、Acct-Session-Id/Multi-Session-Id/Session-Time/Delay-Time/Input+Output Octets 与 Gigawords（合并为 64 位计数）、Input/Output Packets、Terminate-Cause、Service-Type、Framed-Protocol、NAS-Port/Port-Type/Port-Id、Reply-Message、Class、Vendor-Specific、EAP-Message 等；有效 Calling-Station-Id 映射为 `mac`、Framed-IP 映射为 `ip`、User-Name 映射为 `account`、来源为 NAS-Identifier/NAS-IP/远端地址，事件时间优先 Event-Timestamp 否则接收时间；`sourceType=radius` 来源可信度 0.8，身份融合来源权重 RADIUS 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/radius/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（认证字校验与错误密钥/篡改/短包拒绝、完整属性解析与 Gigawords 合并、非 MAC Calling-Station 回退、畸形长度/属性越界/超量属性拒绝、插件收发/认证失败丢弃/非计费请求丢弃/热更新/优雅停止、缺失密钥启动拒绝、RADIUS 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `radius` 状态 `RUNNING`。
- 边界：当前仅覆盖 Accounting-Request 采集解析，不校验 Accounting-Response 认证字、不解密 User-Password 与 Message-Authenticator，不实现 RADIUS/TLS（RadSec）接入；生产级 NAS 实际对接、密钥轮换与高并发长稳验证纳入 M6 生产级验收。

### 4.47 SNMP Trap/Inform 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `snmp` 插件由 `INGEST_SNMP_UDP_ADDR`、`INGEST_SNMP_COMMUNITY`（v1/v2c 团体字，经 Secret 注入）、`INGEST_SNMP_V3_USER`、`INGEST_SNMP_V3_AUTH_PROTOCOL`/`INGEST_SNMP_V3_AUTH_PASS`、`INGEST_SNMP_V3_PRIV_PROTOCOL`/`INGEST_SNMP_V3_PRIV_PASS` 与 `INGEST_SNMP_SOURCE_ID` 配置；配置监听地址时 `community` 与 `v3User` 至少提供其一，否则启动 fail-closed；v3 认证口令配置 8–128 字符且要求 `v3User`，加密口令必须同时配置认证口令（authPriv），非法协议/长度/依赖缺失启动 fail-closed；Compose 本地演示启用容器内 UDP `:1162`（不对外发布端口），演示团体字仅用于本地开发。
- 鉴权与报文解析：`internal/ingest/snmp.ParseTrapSecured` 使用内置 BER 解码器（长度/嵌套深度/元素数量上限与截断校验）解析 SNMP v1 Trap-PDU（0xA4）、v2c Trap-PDU（0xA7）、InformRequest（0xA6）及 v3 ScopedPDU；v1/v2c 按常量时间比对配置团体字，v3 支持 noAuthNoPriv（常量时间比对用户名）、authNoPriv 与 authPriv：USM 口令按 RFC 3414 §2.6 1MiB 扩展+引擎 ID 本地化，认证支持 HMAC-MD5-96/HMAC-SHA-96/HMAC-SHA-224-128/HMAC-SHA-256-192/HMAC-SHA-384-256/HMAC-SHA-512-384（RFC 7860），认证参数覆盖校验按原报文 authParams 清零后重算 HMAC 并常量时间比对；authPriv 支持 AES-128-CFB（RFC 3826，密钥取认证协议哈希本地化后截断 16 字节，IV=engineBoots+engineTime+8 字节 salt）、DES-CBC（RFC 3414，密钥 8 字节 + pre-IV 8 字节，IV=pre-IV XOR salt）与 3DES-EDE-CBC（USM 3DES 扩展，24 字节密钥 + 8 字节 pre-IV，同样与 salt 异或作为 IV；DES/3DES 解密允许 8 字节块零填充尾部）；配置认证/加密口令后分别拒绝降级为 noAuthNoPriv/authNoPriv 的报文与加密缺失认证的报文，认证上下文与口令不写入事件字段；插件另按权威引擎 ID 维护 150 秒 USM 时间窗缓存（boots 不回退、engineTime ±150 秒）拒绝重放/越窗报文。解析 Variable-Bindings 常见类型（INTEGER/OctetString/Null/OID/IpAddress/Counter32/Gauge32/TimeTicks/Counter64/Opaque/异常值），输出 `snmp.version/pdu_type/request_id/sys_uptime/trap_oid/trap_enterprise/sys_name/sys_descr/sys_object_id/sys_contact/sys_location` 与完整 `snmp.varbinds` 映射；`sysName.0` 映射为标准化 `sysname` 设备键（优先级 5）与事件来源，`sysDescr.0` 进入 `snmp.sys_descr` 供指纹提取器使用；事件时间取接收时间，`sourceType=snmp` 来源可信度 0.85、身份来源权重 SNMP 0.85。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/snmp/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（v1/v2c/Inform/v3 noAuthNoPriv 解析、USM MD5/SHA 本地化密钥 RFC 3414 向量、MD5/SHA/SHA224/SHA256/SHA384/SHA512 authNoPriv 认证与错误口令/用户/协议/篡改拒绝、SHA256+AES、SHA224/SHA384+DES/3DES authPriv 解密与错误加密口令/降级/缺认证/非法参数长度拒绝、v2c 团体字比对、USM 时间窗 boots 回退与越窗拒绝、多字节首子标识 OID/负整数/非法 IpAddress、尾随字节/不定长 BER/截断/深层嵌套/非法 varbind 拒绝、插件收发/团体字或 v3 用户不匹配丢弃/authPriv 鉴权与重放丢弃/热更新/优雅停止、配置默认与主程序装配、SNMP 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `snmp` 状态 `RUNNING`。
- 边界：已支持 SNMP v3 六种认证档位与 AES-128-CFB/DES-CBC/3DES-CBC 加密（3DES 为 USM 扩展，DES/3DES 解密允许 8 字节块零填充）；不实现 SET/GET PDU 主动轮询与 MIB 文件加载；生产级 SNMP v3 设备对接、凭据轮换与高并发长稳验证纳入 M6 生产级验收。

### 4.48 NetFlow/IPFIX/sFlow 原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `flow` 插件由 `INGEST_FLOW_UDP_ADDR`（必填，启用监听）与 `INGEST_FLOW_SOURCE_ID` 配置，支持 `PUT /api/v1/ingest/plugins/flow/config` 热更新重启监听；Compose 默认启用容器内 UDP `:2055`（不对外发布端口，sFlow 场景可将监听地址配置为 `:6343`）。
- 解码能力：`internal/ingest/flow.Decoder` 支持 NetFlow v5（固定头 + 48 字节记录）、NetFlow v9（20 字节头 + 模板/数据 FlowSet）、IPFIX（16 字节头 + 模板/数据 Set）与 sFlow v5（XDR 数据报：flow/expanded flow 样本、raw packet header/extended switch/extended router 记录，counter 样本跳过），校验版本/长度/记录数/端点类型与模板字段边界；NetFlow/IPFIX 模板按导出器 IP + 版本 + 观察域/源 ID + 模板 ID 隔离缓存（TTL 30 分钟、上限 4096、支持模板撤销与缺失/过期拒绝）；支持 IPFIX 企业字段与变长字段（255 前缀/3 字节长度）以及固定长度数据记录尾部零填充。
- 字段映射：解析常见字段 `src_ip/dst_ip/next_hop/src_port/dst_port/protocol(+protocol_name)/tcp_flags/tos/octets/packets/input/output/src_as/dst_as/src_mask/dst_mask/icmp_type/source_mac/destination_mac/vlan` 等并保留未知字段（`flow.field_<id>`/`flow.enterprise_<pen>_<id>`）；v5 与 v9 相对 sysUpTime 的 first/last 换算为 `flow.start_time`/`flow.end_time`/`flow.duration_ms`，IPFIX 绝对时间字段（150–153）直接换算 RFC3339；sFlow 解析以太网（含 802.1Q）/原始 IPv4/IPv6 采样头与 TCP/UDP/ICMP 端口、标志、TTL、TOS，并提取 `flow.sflow.agent_ip/sub_agent_id/uptime_ms/sample_sequence/sampling_rate/sample_pool/drops/source_id_*` 与扩展交换机/路由器字段（`flow.src_vlan/dst_vlan/next_hop/src_mask/dst_mask`）；源 IP/源 MAC 分别映射标准化 `ip`/`mac` 候选字段，`source` 为导出器/Agent IP，`time` 为导出时间（sFlow 为接收时间），`flow.version`（v5/v9/ipfix/sflow5）、`flow.sequence`、`flow.sys_uptime`/`flow.source_id`/`flow.observation_domain_id` 随事件输出。每条流记录生成独立事件并带确定性幂等键（`sourceId#index` + 记录内容），`sourceType=flow` 来源可信度 0.7、身份来源权重 NetFlow 0.6。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/flow/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（v5 双记录解码与时间/计数/协议映射、畸形 v5 拒绝、v9 模板+数据同包解析与缓存复用/模板撤销/模板过期/跨导出器隔离/填充与非法 FlowSet 拒绝、IPFIX 模板/变长字段/撤销与长度/截断拒绝、sFlow v5 以太网+IPv4/TCP 与 VLAN+IPv6/UDP 采样/扩展记录/counter 样本跳过/畸形报文拒绝、插件 UDP 收发/畸形包丢弃/热更新/优雅停止、配置与主程序装配、流事件标准化与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `flow` 状态 `RUNNING`。
- 边界：当前 sFlow 仅解析 v5 flow/expanded flow 样本与 raw header/extended switch/extended router 记录，未实现 counter 样本指标、扩展 MPLS/BGP/URL/ACL 等记录类型；NetFlow v9/IPFIX 选项模板（采样器/接口/应用映射）与模板持久化（重启后需等导出器重发模板）未实现，不解析应用层 DPI 字段；生产级真实路由器/交换机流导出对接、模板重放与高并发长稳验证纳入 M6 生产级验收。

### 4.49 TACACS+ 计费请求原生接入（FR-ING-01、§5.1/§5.3）

- 插件与配置：内置 `tacacs` 插件由 `INGEST_TACACS_TCP_ADDR`、`INGEST_TACACS_SECRET`（必填 16–128 字符，经 Secret 注入）与 `INGEST_TACACS_SOURCE_ID` 配置；仅接受已加密的 Accounting-Request（`type=3`，头部 `flags` 未加密位必须为 0，未加密报文与其他类型明确拒绝），校验大版本 `0xC` 与 `data_len` 精确长度；共享密钥缺失时启动 fail-closed；Compose 本地演示密钥仅用于开发，不对外发布端口。支持配置热更新重启监听，按 TACACS+ 12 字节头长度在 TCP 连接上分帧读取并支持多报文长连接与 30 秒空闲超时。
- 解密与解析：`internal/ingest/tacacs` 按 TACACS+ 规范使用 `MD5(session_id + secret + version + seq_no)` 初始伪随机垫并链式更新（`MD5(prev_pad + session_id + secret + version + seq_no)`）对正文异或解密；解析计费正文固定字段（flags/authen_method/priv_lvl/authen_type/authen_service）、`user`/`port`/`rem_addr` 与 `arg_cnt` 参数列表（长度边界、参数数上限 64、拒绝尾部多余字节），输出 `tacacs.type/seq_no/header_flags/flags/authen_*/user/port/rem_addr/args/arguments` 及常用参数派生字段（`service`/`cmd`/`task_id`/`start_time`/`elapsed_time`）、计费标志 `accounting_start/stop/watchdog/more`；`user` 映射标准化 `account` 候选字段、`source` 优先 TCP 对端 IP（否则 `rem_addr`），事件时间取接收时间，`sourceType=tacacs` 来源可信度 0.85。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/tacacs/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（MD5 初始/链式垫与加解密往返、Accounting-Request 解析与参数派生、stop/more 标志与 rem_addr 来源回退、短包/空密钥/错误密钥/未加密/非计费/版本/长度不匹配/截断字段/截断参数/尾部多余字节/超量参数拒绝、插件 TCP 分帧收发/错误密钥丢弃/配置校验/热更新/优雅停止、配置与主程序装配、TACACS+ 标准化设备键与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `tacacs` 状态 `RUNNING`。
- 边界：当前仅解析 Accounting-Request（不解码 Authentication/Authorization 报文、不发送 Accounting-Reply、不实现 TACACS+ 单连接会话复用与密钥轮换）；生产级真实网络设备 TACACS+ 计费对接与高并发长稳验证纳入 M6 生产级验收。

### 4.50 Prometheus 抓取与 Remote Write 兼容适配器（FR-ING-03、§5.1/§5.3）

- 抓取插件：内置 `prometheus_pull` 插件由 `INGEST_PROMETHEUS_PULL_URL`/`INGEST_PROMETHEUS_PULL_INTERVAL`/`INGEST_PROMETHEUS_PULL_TIMEOUT`/`INGEST_PROMETHEUS_PULL_SOURCE_ID` 配置（`url` 必填且须为 `http(s)` 带主机），按周期 GET 抓取端点并携带 `Accept: text/plain;version=0.0.4`；禁止跟随重定向，响应正文上限 4MiB，非 2xx/超限/解析失败仅记录日志并继续下一周期，不中断插件。解析器 `internal/ingest/prometheus.ParseText` 支持 Prometheus 文本暴露格式（忽略注释与空行、标签转义 `\n`/`\\`/`\"`、可选毫秒时间戳、`NaN`/`+Inf`/`-Inf` 文本保留），拒绝非法指标/标签名、缺失值、重复标签、未闭合标签、非法转义与超长行（>64KiB）。
- Remote Write 插件：内置 `prometheus_write` 插件由 `INGEST_PROMETHEUS_WRITE_ADDR`/`INGEST_PROMETHEUS_WRITE_PATH`/`INGEST_PROMETHEUS_WRITE_TOKEN`/`INGEST_PROMETHEUS_WRITE_MAX_BODY_BYTES`/`INGEST_PROMETHEUS_WRITE_SOURCE_ID` 配置（可选 `INGEST_PROMETHEUS_WRITE_TLS_*` 进程内 TLS/mTLS，默认关闭；`addr` 与 16–512 字符 `token` 必填，缺失令牌时主程序启动 fail-closed）；仅接受 `POST`，令牌支持 `Authorization: Bearer <token>` 与 `X-Prometheus-Token` 常量时间校验（缺失/错误 401、非 POST 405、未声明 `Content-Encoding: snappy` 415、正文超限 413、Snappy/Protobuf 解析失败 422、管线失败 503），成功返回 202 与 `{"accepted":N,"sourceId":...,"sourceType":"prometheus"}`。`internal/ingest/prometheus.DecodeWriteRequest` 解码 Snappy 压缩的 Remote Write v1 `WriteRequest`（解压前校验 16MiB 上限，手动解析 `timeseries/labels/samples`，`__name__` 提取为指标名，单请求样本上限 50000、单序列标签上限 128，重复/非法标签与错误 wire type 拒绝；metadata 等未知字段跳过）。当 `Content-Type` 含 `io.prometheus.write.v2.Request` 或 `X-Prometheus-Remote-Write-Version` 以 `2` 开头时使用 `DecodeWriteRequestV2` 解码 Remote Write 2.0（符号表 `symbols` 与 `labels_refs` 索引解析、metadata help/unit/type、样本与原生直方图/指数直方图/自定义桶；校验符号引用范围、标签引用偶数与重复/非法名、单序列禁止混用样本与直方图、直方图跨度与计数长度一致、样本/标签/符号/桶上限与错误 wire type；未声明 v2 标识却携带 v2 顶层字段的请求返回 422）。
- 事件字段与标准化：每个样本或原生直方图生成独立事件，`Protocol` 分别为 `prometheus-scrape`/`prometheus-remote-write`，`Metadata.format` 为 `prometheus_text`/`prometheus_remote_write`/`prometheus_remote_write_v2`，`event_id` 为 `StableEventID(sourceId, payload)`；`sourceType=prometheus` 来源可信度 0.8。事件字段含 `time/source/prometheus.metric/prometheus.labels/prometheus.value`（直方图事件为 `prometheus.histogram` 对象，含 `count/sum/schema/zero_threshold/zero_count/negative_spans/negative_deltas/negative_counts/positive_spans/positive_deltas/positive_counts/reset_hint/custom_values/timestamp_ms`），v2 metadata 可用时附 `prometheus.help/prometheus.unit/prometheus.metric_type`，带 start_timestamp 时附 `prometheus.start_timestamp_ms`；抓取事件附 `prometheus.scrape_time/prometheus.target`，写入事件附 `prometheus.write_time/prometheus.remote_addr`（来源为远端 IP，缺失回落 `sourceId`）；样本带时间戳时附 `prometheus.timestamp_ms` 且 `time` 取样本时间，非有限值以字符串 `NaN`/`+Inf`/`-Inf` 落库。两插件均支持 `PUT /api/v1/ingest/plugins/{name}/config` 热更新重启（抓取重新加载目标与来源，写入重建监听），非法配置保留原配置。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/prometheus/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（文本解析与转义/特殊值/非法行号/超长行、Remote Write v1/v2 解码与符号表/标签/样本/解压上限/重复标签/错误 wire type/直方图跨度校验、抓取插件字段/重试恢复/拒绝重定向/正文超限/热更新/优雅停止、写入插件鉴权/405/415/413/422/503/202 与字段/热更新/优雅停止、适配器 TLS/mTLS、配置默认与非法值 fail-closed、主程序装配与令牌必填、Prometheus 标准化与可信度）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `prometheus_write` 状态 `RUNNING`。
- 边界：Remote Write 已支持 v1 与 v2（v2 含符号表、metadata、原生直方图/指数直方图与自定义桶；exemplars 暂不落事件），抓取仅解析文本暴露格式（不实现 Prometheus 查询 API/规则评估/服务发现与 TLS 客户端证书配置）；适配器可选进程内 TLS/mTLS（默认关闭）；生产级证书签发与 TLS 终结、写入端到端背压/批量吞吐、真实 Prometheus 抓取与跨版本兼容联调纳入 M6 生产级验收。HTTP/TCP 适配器（`webhook`/`prometheus_write`/`otel_http`/`influx_write`/`fluent_forward`/`beats`）进程内 TLS/mTLS 证书路径仅允许通过启动环境变量与 Secret 挂载配置，运行期 `PUT /api/v1/ingest/plugins/{name}/config` 拒绝修改 `tlsCertFile`/`tlsKeyFile`/`tlsClientCAFile`（422）；证书轮换通过替换磁盘文件并触发热加载完成。

### 4.51 OpenTelemetry OTLP/HTTP（JSON/Protobuf）与 gRPC 兼容适配器（FR-ING-03、§5.1/§5.3）

- 插件与配置：内置 `otel_http` 插件由 `INGEST_OTEL_ADDR`（OTLP/HTTP 监听）、`INGEST_OTEL_GRPC_ADDR`（可选 OTLP/gRPC 监听，与 HTTP 至少配置其一）、`INGEST_OTEL_TOKEN`/`INGEST_OTEL_MAX_BODY_BYTES`/`INGEST_OTEL_SOURCE_ID` 配置（可选 `INGEST_OTEL_TLS_*` 进程内 TLS/mTLS，默认关闭；`addr`/`grpcAddr` 至少一个与 16–512 字符 `token` 必填，缺失令牌时主程序启动 fail-closed）；在 `addr` 上提供 OTLP/HTTP 标准路径 `POST /v1/logs` 与 `POST /v1/metrics`（`/v1/traces` 返回 404，不接收链路明细），在 `grpcAddr` 上实现 OTLP/gRPC `opentelemetry.proto.collector.logs.v1.LogsService/Export` 与 `opentelemetry.proto.collector.metrics.v1.MetricsService/Export`。HTTP 仅接受 `POST`（非 POST 405）、令牌支持 `Authorization: Bearer <token>` 与 `X-OTel-Token` 常量时间校验（缺失/错误 401）、支持 `Content-Type: application/json` 与 `application/x-protobuf`/`application/protobuf`（其它类型 415）、正文超限 413、非法/空/多值 JSON 或 Protobuf 解析失败/字段类型错误 422、管线失败 503，成功返回 200 `{}`；gRPC 校验 `authorization: Bearer <token>` 或 `x-otel-token` 元数据（缺失/错误 `Unauthenticated`）、未知方法 `Unimplemented`、非法 Protobuf `InvalidArgument`、管线失败 `Unavailable`，消息体与条目上限沿用 `maxBodyBytes`（1024–16777216）与 100000 条记录上限。支持 `PUT /api/v1/ingest/plugins/otel_http/config` 热更新重启 HTTP/gRPC 监听，非法配置保留原配置。Compose 默认启用容器内 `:4318` 与 `:4317`（不对外发布端口），演示令牌仅用于本地开发。
- 解析与事件字段：`internal/ingest/otel` 解析 OTLP/HTTP JSON 与 Protobuf（`DecodeLogsProtobuf`/`DecodeMetricsProtobuf` 支持 ExportLogs/MetricsServiceRequest 全部常用消息、AnyValue 全类型、trace/span 十六进制与资源/范围属性，严格校验 wire type、截断与条目上限）并与 gRPC 共用同一映射（proto3 JSON 兼容 uint64/int64 字符串与数字、double 特殊值 `"NaN"`/`"Infinity"`/`"-Infinity"`、AnyValue 字符串/布尔/整数/浮点/数组/键值列表/字节，拒绝空正文、截断/尾随多值 JSON 与非法数值）。日志每个 LogRecord 生成一条事件（`otel.signal=logs`、`message`（字符串 body）、`otel.body`、`otel.severity_number/severity_text`、`otel.attributes`、`otel.resource`、`otel.scope`、`otel.trace_id/span_id/event_name`，时间取 `timeUnixNano` > `observedTimeUnixNano` > 接收时间）；指标每个受支持数据点生成一条事件（`otel.signal=metrics`、`otel.metric/unit/description`、`otel.kind=gauge|sum|histogram|summary|exponential_histogram`、`otel.value`（asDouble/asInt）、`otel.temporality`（delta/cumulative/unspecified）、`otel.monotonic`、`otel.start_time`、直方图 `otel.count/sum/min/max/bucket_counts/explicit_bounds`、摘要 `otel.count/sum/quantiles`、指数直方图 `otel.scale/zero_count/positive_buckets/negative_buckets`；无数据点的指标不产生事件）。资源与数据点属性按 `host.name`→`hostname`、`host.ip`→`ip`、`host.mac`→`mac`、`user.name`/`enduser.id`→`account`、`device.sysname`→`sysname` 映射身份候选，来源优先数据点/资源属性中的主机或服务名，否则远端 IP，再回退 `sourceId`。
- 事件与标准化：每个事件以 `StableEventID(sourceId, payload)` 生成幂等键，`Protocol=otlp-http|otlp-grpc`、`Metadata.format=otlp_json|otlp_protobuf`、`Metadata.signal=logs|metrics`；新增 `sourceType=otel`，来源可信度 0.8；非有限浮点以文本 `NaN`/`+Inf`/`-Inf` 保留，避免 JSON 序列化失败。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/otel/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（OTLP 日志/指标 JSON 与 Protobuf 解析与 AnyValue 类型、uint64/int64/double 特殊值、身份与来源映射、范围/摘要/指数直方图转换、空数据点跳过、非法 JSON/尾随值/非法数值/错误 wire type 拒绝、插件 HTTP 鉴权/405/415/413/422/503/200、HTTP Protobuf 接收、gRPC 鉴权/未知方法/非法 Protobuf/正常导出、热更新/优雅停止、配置默认与非法值 fail-closed、主程序令牌必填、OTel 事件标准化与设备键）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `otel_http` 状态 `RUNNING`。
- 边界：已支持 OTLP/HTTP JSON、OTLP/HTTP Protobuf 与 OTLP/gRPC（logs/metrics），不接收 traces，不保留 OTLP `partialSuccess` 回执；适配器可选进程内 TLS/mTLS（默认关闭）；生产级证书签发、批量高吞吐背压与真实 OpenTelemetry Collector 官网/多版本联调纳入 M6 生产级验收。

### 4.52 InfluxDB 行协议 HTTP 兼容适配器（FR-ING-03、§5.1/§5.3）

- 插件与配置：内置 `influx_write` 插件由 `INGEST_INFLUX_ADDR`/`INGEST_INFLUX_PATH`/`INGEST_INFLUX_TOKEN`/`INGEST_INFLUX_MAX_BODY_BYTES`/`INGEST_INFLUX_SOURCE_ID` 配置（可选 `INGEST_INFLUX_TLS_*` 进程内 TLS/mTLS，默认关闭；`addr` 与 16–512 字符 `token` 必填，缺失令牌时主程序启动 fail-closed）；在配置路径及标准 `/write`（InfluxDB v1）、`/api/v2/write`（InfluxDB v2）接受 `POST`（非 POST 405），令牌支持 `Authorization: Bearer`/`Token` 与 `X-Influx-Token` 常量时间校验（缺失/错误 401），正文超限 413，非法 `precision` 或行协议报文 422，管线失败 503，成功返回 204 无正文（兼容 Telegraf influxdb/influxdb_v2、Vector influxdb sink 与自定义 SDK）。支持 `PUT /api/v1/ingest/plugins/influx_write/config` 热更新重启监听，非法配置保留原配置；Compose 默认启用容器内 `:19093`（不对外发布端口），演示令牌仅用于本地开发。
- 解析与字段：`internal/ingest/influx` 解析 `measurement[,tag=value...] field=value[,field...] [timestamp]`：支持测量/标签/字段键转义（`\,`/`\ `/`\=`/`\\`）、字符串字段引号与转义、布尔（`t/T/true/TRUE/f/F/false/FALSE`）、整数（`i`）、无符号整数（`u`）、浮点（含 `NaN`/`Inf`/`-Inf` 以文本保留）；校验测量名 ≤256 字节、标签 ≤128、字段 ≤256、字符串 ≤4096 字节、单行 ≤64KiB、单请求 ≤10000 行，拒绝重复标签/字段、空键值、缺失字段段、非法数值/时间戳、尾随数据与未闭合字符串；`precision` 支持 `ns`（默认）/`us`/`ms`/`s`/`m`/`h` 及 v1 别名 `n`/`u`，时间戳缺失回落接收时间，换算溢出拒绝。每个数据点生成一条事件：`time`、`influx.measurement`、`influx.fields`、`influx.tags`（非空）、查询参数 `bucket`/`org`/`db` 写入 `influx.bucket`/`influx.org`/`influx.database`；标签按 `host`/`hostname`/`host_name`→`hostname`、`sysname`→`sysname`、`ip`/`host_ip`→`ip`（IP 校验）、`mac`→`mac`、`account`/`user`/`username`→`account` 映射身份候选，来源优先标签 `source`/主机/系统名，其次远端 IP，最后 `sourceId`。
- 事件与标准化：每个事件使用 `StableEventID(sourceId, payload)` 幂等键，`Protocol=influx-http`、`Metadata.format=influx_line`、`Metadata.precision=<归一精度>`；新增 `sourceType=influx`，来源可信度 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/influx/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（行协议字段类型与转义/注释空行/精度换算/负时间戳与溢出/特殊浮点/非法行与上限拒绝、插件鉴权/405/401/413/422/503/204、配置路径与 `/write`/`/api/v2/write`、查询参数与身份映射、热更新/优雅停止、配置默认与非法值 fail-closed、主程序令牌必填、Influx 事件标准化）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `influx_write` 状态 `RUNNING`。
- 边界：当前不解析 InfluxDB 查询接口、压缩/批处理协议（gzip 请求体需由前置代理/网关处理）、`precision` 以外的写入参数（如 v2 `org/bucket` 仅记录不参与隔离与鉴权）与字段类型冲突合并；适配器可选进程内 TLS/mTLS（默认关闭）；生产级证书签发与 TLS 终结、批量吞吐背压与真实 Telegraf/Vector 多版本联调纳入 M6 生产级验收。

### 4.53 Fluentd Forward v1 协议 TCP 兼容适配器（FR-ING-03、§5.1/§5.3）

- 插件与配置：内置 `fluent_forward` 插件由 `INGEST_FLUENT_TCP_ADDR`（必填，启用 TCP 监听）、`INGEST_FLUENT_SOURCE_ID`、`INGEST_FLUENT_MAX_FRAME_BYTES`（单帧字节上限，默认 4MiB，1024–16MiB）、`INGEST_FLUENT_READ_TIMEOUT`（单帧读取超时，默认 60s）与可选 `INGEST_FLUENT_TLS_*`（进程内 TLS/mTLS，默认关闭）配置；支持 `PUT /api/v1/ingest/plugins/fluent_forward/config` 热更新重启监听，非法配置保留原配置；Compose 默认启用容器内 TCP `:24224`（不对外发布端口），接入依赖容器/网络边界隔离，不内置共享密钥。多连接并发处理，单连接顺序解码 msgpack 流，畸形/超限帧关闭连接并限频记录日志，不影响监听与其它连接。
- 协议与解析：`internal/ingest/fluent` 内含 msgpack 流式解码器（支持 nil/bool/整数/无符号/浮点/字符串/bin/array/map/ext，限制嵌套深度 32、集合元素 65536、字符串/二进制 4MiB、单帧 `maxFrameBytes`，拒绝非字符串 map key、截断、尾随字节与不支持的 marker），并解析 Forward v1 四种模式：`message`（`[tag, time, record, option]`）、`forward`（`[tag, [[time, record], ...]]`）、`packed_forward`（`[tag, packed_bin, option]`）与 `compressed_packed_forward`（`option.compressed=gzip`，解压上限 16MiB）；时间支持整数秒、浮点秒与 Fluent EventTime 扩展类型（4 字节秒 + 4 字节纳秒），单帧条目上限 10000；`option.chunk` 存在时处理完条目后回写 `{"ack": chunk}` 确认帧（MessagePack 编码）。记录内 `[]byte`/扩展值/非有限浮点转换为 base64、`0x` 十六进制与 `NaN`/`+Inf`/`-Inf` 文本，嵌套映射/数组递归转换。
- 事件与标准化：每个条目生成一条事件，记录字段扁平化保留并补充 `time`（Forward 条目时间，原记录 `time` 移至 `fluent.record_time`）、`fluent.tag`、`fluent.mode`、`source`（优先记录 `host`/`hostname`/`sysname`/`source`，否则远端 IP、tag、`sourceId`）；记录 `host` 同时映射 `hostname`，其余 `ip`/`mac`/`account` 由标准化识别；`Protocol=fluent-forward`、`Metadata.format=fluent_forward`、`Metadata.tag/mode`、`StableEventID` 幂等键；新增 `sourceType=fluent`，来源可信度 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/fluent/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（msgpack 全类型与流式解码、嵌套/截断/非字符串 key/超限/尾随拒绝、ack 编码、Message/Forward/PackedForward/压缩帧与 EventTime/浮点时间、记录值清洗、非法帧与超量条目拒绝、插件 TCP 收发与 ack、畸形/超限帧断开、热更新/优雅停止、配置默认与非法值拒绝、主程序装配、Fluent 事件标准化）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `fluent_forward` 状态 `RUNNING`。
- 边界：支持可选进程内 TLS/mTLS（默认关闭，未配置证书保持明文 TCP，证书文件变更热更新），未配置时仍可由目标环境前置网关/Service Mesh 提供 TLS；不解析 forward v1 之外的旧版协议、不主动重传/背压窗口控制，chunk 确认仅保证进程内处理完成；生产级证书签发、多副本缓冲、吞吐背压与真实 Fluentd/Vector/Logstash 多版本联调纳入 M6 生产级验收。

### 4.54 Beats/Lumberjack v2 协议 TCP 兼容适配器（FR-ING-05/03、§5.1/§5.3）

- 插件与配置：内置 `beats` 插件由 `INGEST_BEATS_TCP_ADDR`（必填，启用 TCP 监听）、`INGEST_BEATS_SOURCE_ID`、`INGEST_BEATS_MAX_FRAME_BYTES`（单帧载荷上限，默认 4MiB，1024–16MiB）、`INGEST_BEATS_READ_TIMEOUT`（单帧读取超时，默认 60s）、`INGEST_BEATS_ACK_FLUSH_INTERVAL`（批量 ACK 刷新间隔，默认 100ms）、`INGEST_BEATS_MAX_UNACKED_FRAMES`（未确认积压上限，默认 1024，1–65536）与可选 `INGEST_BEATS_TLS_*`（进程内 TLS/mTLS，默认关闭）配置；支持 `PUT /api/v1/ingest/plugins/beats/config` 热更新重启监听，非法配置保留原配置；Compose 默认启用容器内 TCP `:5044`（不对外发布端口），接入依赖容器/网络边界隔离，不内置共享密钥。多连接并发处理，单连接顺序读取帧，畸形/超限帧关闭连接并限频记录日志，不影响监听与其它连接。
- 协议与解析：`internal/ingest/beats` 解析 Lumberjack v2 帧：`W` 窗口握手（version `'2'` + `'W'` + 4 字节大端窗口大小）、`D` 键值对数据帧（序号 4 字节 + 载荷长度 4 字节 + 成对 `keyLen+key+valueLen+value`，键 ≤256、值 ≤1MiB、对数 ≤256、拒绝空键/重复键/截断）、`J` JSON 对象帧（拒绝非对象/尾随数据/空对象）、`C` zlib 压缩帧（解压上限 16MiB，自动识别解压后为 JSON 对象或键值对）；ACK 语义：收到 `W` 窗口后按窗口批量确认，达到窗口大小、未确认积压上限或 `ackFlushInterval` 超时刷新时回写最后已处理序号 ACK（`'2'` + `'A'` + 4 字节大端序号），未收到 `W` 窗口时保持逐帧 ACK。
- 事件与标准化：每个数据帧生成一条事件，记录字段保留并补充 `time`（优先 `@timestamp`/`time` RFC3339 解析，缺失取接收时间）、`beats.frame`；身份映射支持扁平点分键与嵌套对象：`host.name`→`hostname`、`device.sysname`/`sysname`→`sysname`、`host.ip`/`source.ip`→`ip`（IP 校验）、`host.mac`→`mac`、`user.name`/`user`→`account`；`source` 优先主机/系统名，其次记录 `source`/`agent.name`/`observer.name`、远端 IP，最后 `sourceId`。事件 `Protocol=beats-tcp`、`Metadata.format=beats_v2`、`Metadata.frame/sequence`、`StableEventID` 幂等键；新增 `sourceType=beats`，来源可信度 0.8。
- 本地验证：`cd data-plane && go test -race -count=1 ./internal/ingest/beats/... ./internal/ingest/plugin/... ./internal/normalize/... ./internal/config/... ./cmd/dataplane/...`（W/D/J/C 帧与压缩 JSON/键值对解码、ACK 编码、错误版本/类型/截断/重复键/非对象 JSON/非法 zlib/载荷与解压与对数上限拒绝、插件 TCP 收发与窗口批量 ACK/未确认积压上限/无窗口逐帧 ACK、畸形/超限帧断开、TLS/mTLS、热更新/优雅停止、配置默认与非法值拒绝、主程序装配、Beats 事件标准化）；Compose 重建后 `GET /api/v1/ingest/plugins` 返回 `beats` 状态 `RUNNING`。
- 边界：当前仅支持 Beats/Lumberjack v2（不支持 v1 旧帧）；支持可选进程内 TLS/mTLS（默认关闭，证书热更新）与按 `W` 窗口批量 ACK（含未确认积压上限与超时刷新，未收到 `W` 时逐帧 ACK）；生产级证书签发、批量吞吐背压、跨版本 Filebeat/Logstash 真机联调与 Zeek/Suricata 旁路容器生产联调纳入 M6 生产级验收（开发态旁路模板见 §4.55）。

### 4.55 Zeek/Suricata 第三方旁路采集开发态模板（FR-ING-05/03、§5.1）

- 模板位置：`deploy/compose/sidecar/zeek-suricata.dev.yml`、`fluent-bit.conf` 与 `README.md`；提供 Zeek/Suricata 容器旁路抓包与 Fluent Bit 读取日志后经 Webhook 等现有适配器转发的开发态编排模板；平台不托管第三方进程，模板不随主 Compose 默认启动。
- 使用边界：仅本地/开发验证；需先启动主开发依赖创建 `tcgp-dev` 网络，并配置 `INGEST_WEBHOOK_*`（或替换 Fluent Bit `[OUTPUT]` 为 Fluent/Beats 等适配器）与 `TCGP_INGEST_TOKEN`；镜像使用固定版本，禁止 `latest`；`network_mode: host` 与抓包能力仅限隔离开发主机使用。
- 本地验证：YAML 结构检查与本地 Compose 人工冒烟；生产级 TLS/mTLS、真实 Zeek/Suricata 版本与现网流量联调、凭据轮换与长稳验证纳入 M6 生产级验收。

### 4.56 合规标准库（M4-03、FR-GOV-06/FR-DET-02、§5.11）

- 数据模型与控制面迁移：控制面 V14 新增 5 张表（已同步 Helm）：`compliance_standard`/`compliance_clause`/`compliance_rule_template` 为标准、条款与规则模板映射的 L1 公开目录（不含租户设备明细与 L3 字段）；`compliance_profile`/`compliance_profile_version` 按 `tenant_id`+`region_id` 启用行级安全隔离，Profile 版本追加不可变（发布仅更新状态/规则追溯字段，禁止删除与篡改裁剪快照），模板版本不可变。标准与模板种子在 PostgreSQL 启动时幂等写入，内存仓储在 demo/测试 Profile 直接加载同一内置目录。
- 内置目录（G-10 扩充）：等保2.0（GB/T 22239-2019）12 条终端相关条款（8.1.3.2 恶意代码防范、8.1.3.3 访问控制、8.1.3.4 入侵防范补丁、8.1.4.2 身份鉴别、8.1.2.1 网络架构、8.1.2.2 通信传输、8.1.3.1 边界防护、8.1.3.5 安全审计、8.1.3.6 可信验证、8.1.4.4 入侵防范端口、8.1.4.7 数据完整性、8.1.4.8 数据保密性）、CIS Controls v8 12 条保障措施（10.1、2.5、5.2、1.1、2.1、3.3、4.1、4.8、5.4、7.6、8.2、12.4）、ISO/IEC 27001:2022 Annex A 12 条控制项（A.8.7、A.8.9、A.8.15、A.5.9、A.5.15、A.8.1、A.8.2、A.8.3、A.8.8、A.8.12、A.8.16、A.8.20），共 36 条条款到 36 个规则模板（`R-CMP-001`～`R-CMP-036`，每条条款至少映射一个模板，模板 key 与模板版本不可变、重复种子幂等）；模板 `ruleDsl` 可含 `${param}` 占位符，默认参数提供 `risk/actionType/requireApproval/cooldown/patchPattern/maxBytes` 等，创建新版本与 Profile 渲染时通过规则 DSL 校验器校验。
- 覆盖范围与缺口清单：内置目录只覆盖可由终端事件/状态字段检测并可映射到规则动作的条款；组织制度、人员安全、物理与环境、供应链、介质备份恢复、正式测评与整改流程等不可由终端规则自动验证的条款不在规则模板目录内（由人工控制/正式合规评审落实），CIS v8 中面向服务器/云/网络基础设施的其余保障措施与 ISO 27001 其余 Annex A 控制项按环境与合规评审逐步扩展；完整条款范围评审与正式测评仍归 M6-07/M6-08。
- 接口与流程：契约见 `contracts/openapi/compliance.yaml`；读接口 `GET /api/v1/compliance/standards`、`GET /api/v1/compliance/standards/{standardCode}`、`GET /api/v1/compliance/templates`、`GET /api/v1/compliance/templates/{standardCode}/{templateKey}` 需 `rule:read`；写接口 `POST /api/v1/compliance/templates`、`POST /api/v1/compliance/profiles`、`POST /api/v1/compliance/profiles/{profileId}:tailor|publish|rollback` 需 `rule:write`（仅 ADMIN）。裁剪请求必须显式覆盖标准全部条款：`included=true` 必须指定属于该条款的 `templateKey`（可选 `templateVersion` 与 `params`），`included=false` 必须填写 `reason` 记录未覆盖边界；相同草稿重试幂等返回最新草稿。发布将每个启用条款渲染为规则 DSL 后逐个调用规则发布链路（校验、样例回归、审批、灰度/定时、ACK 对账与回滚），确定性幂等键按 Profile/版本/规则隔离；存在需审批规则时 Profile 状态为 `PENDING_APPROVAL`，通过既有 `POST /api/v1/rules:approve` 审批后追溯视图实时反映为 `PUBLISHED`。`GET /api/v1/compliance/profiles/{profileId}:trace` 返回逐条款的模板、规则版本、checksum、发布状态与 `coverage`（含 `uncoveredClauses`）。
- 审计与追溯：控制面审计记录 `compliance.template.create`、`compliance.profile.create`、`compliance.profile.tailor`、`compliance.profile.publish`、`compliance.profile.rollback`（含条款计数、排除条款列表、规则 ID/版本、下发模式、审批编号与回滚原因），底层规则发布/审批/回滚审计由规则发布服务同步写入；标准条款与规则版本按 Profile 版本快照可追溯，报表/审计口径以发布时记录的 `renderedRules` 与实时规则发布状态为准。
- 存储配置：`COMPLIANCE_STORE`（默认 `postgres`，本地 demo/测试 profile 为 `memory`）。
- 本地验证：`cd control-plane && mvn -B test -Dtest=ComplianceSeedTest,ComplianceControllerIntegrationTest`（`ComplianceSeedTest` 校验 36 条款/模板、规则 ID 唯一与默认渲染 DSL 校验）、`mvn -B verify`、`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`；改动迁移时追加 `bash scripts/release/test-migrations.sh`。本地 Compose 重建后可用 ADMIN 身份经 `GET /api/v1/compliance/standards` 与创建/发布/追溯 Profile 冒烟。
- 边界：标准库仅做条款到规则模板映射、裁剪与版本化，不替代正式等保测评或法律意见；生产条款覆盖范围/裁剪评审、真实合规现场验证与正式测评归 M6-07/M6-08；裁剪排除仅影响后续 Profile 版本发布与追溯，已发布规则的下架/停用仍由规则治理 `POST /api/v1/rules:rollback` 按规则维度处理；门户管理页面与国际化归 M4-05，数据面检测引擎无需改动。

### 4.57 行为基线与模型治理（M4-02、FR-AI-01/02/03/04、§5.10/§9.3/§13.2）

- 架构边界：训练/推理算法服务与数据面解耦，不引入外部 ML 平台；训练为离线 CLI，在线推理为只读 HTTP 服务（`GET /api/v1/health`、`POST /api/v1/behavior/score`、`POST /api/v1/behavior/drift`），响应固定 `action=ALERT_ONLY`，不接受任何处置指令；行为异常仅通过告警中心生成 `BEHAVIOR_ANOMALY` 告警与审计，不产生自动阻断动作。
- 特性与模型（`algorithm/`）：行为特征版本 `behavior-v1` 共 14 维（切片字节总量、连接数、目的地址熵、协议占比、包大小均值/标准差、1h/24h 滚动均值与方差、缺失率），缺失按显式策略填充；模型为单隐层自编码器（权重 0.7）与孤立森林（权重 0.3）组合评分，贡献度取偏离最大的前 3 个特征；训练要求最小样本量，按时间顺序 80/20 切分训练/验证并输出模型卡（版本、特征版本、checksum、签名、指标与随机种子）；`train_model` 可复现同一输入得到相同 checksum。
- 模型产物与注册表：模型 JSON 产物包含完整参数与指标，checksum 为内容哈希，签名使用 HMAC-SHA256（`hmac-sha256:<hex>`），注册表拒绝覆盖已有版本并校验签名；支持设备组或百分比灰度、`CANARY`→`PRODUCTION` 发布、回滚到上一生产版本、PSI/KL 漂移记录与越界自动回滚（灰度越界回退灰度、生产存在上一版本时自动回滚，否则仅告警）。
- 控制面模型治理：迁移 V15（已同步 Helm）新增 `model_version`（元数据不可变，仅允许状态变更）、`model_routing`、`model_drift_record`（追加只读），三表均启用 `tenant_id`+`region_id` 行级安全；契约见 `contracts/openapi/models.yaml`；`GET /api/v1/models`、`GET /api/v1/models/{name}`、`GET /api/v1/models/{name}:routing?deviceGroup=` 需 `model:read`（VIEWER/OPERATOR/AUDITOR/ADMIN），`POST /api/v1/models`、`POST /api/v1/models/{name}:publish|rollback|drift` 需 `model:write`（仅 ADMIN）；审计记录 `model.register`、`model.publish`、`model.rollback`、`model.drift.record`。灰度发布必须提供 `deviceGroups` 或 `canaryPercent`（1–100），禁止对当前生产版本直接灰度；生产发布自动将旧生产版本置 `RETIRED`、旧灰度置 `CANDIDATE` 并记录 `previousProductionVersion`。
- 数据面行为监控：`internal/behavior` 仅从标准化事件提取脱敏摘要（设备类型/角色/区域分组、设备键与目的地址 SHA-256 哈希、字节数、协议），不发送明文 IP、MAC、用户名或 L3 字段；按设备分组缓冲批量送评分，缓冲超限丢弃最早样本并计数；算法服务超时（默认 100ms）、降级或无基线时降级为仅规则判定，异常只告警不阻断主链路，观察者异常被隔离不影响管道输出。配置：`BEHAVIOR_BASELINE_URL`（为空关闭）、`BEHAVIOR_MODEL_NAME`（默认 `behavior-baseline`）、`BEHAVIOR_TIMEOUT`（100ms）、`BEHAVIOR_BATCH_SIZE`（20）、`BEHAVIOR_FLUSH_INTERVAL`（30s）、`BEHAVIOR_MAX_BUFFERED_EVENTS`（500）；算法服务环境变量：`BEHAVIOR_REGISTRY_DIR`、`BEHAVIOR_MODEL_NAME`、`BEHAVIOR_SIGNING_KEY`、`BEHAVIOR_TIMEOUT_MS`。
- 部署编排（G-09）：Helm 新增 `role=algorithm` 基线 `deploy/helm/tcgp/values/region-algorithm.yaml`（Service/容器端口 8082，读写探针 `/api/v1/health`，`BEHAVIOR_REGISTRY_DIR=/var/lib/tcgp/algorithm/registry`、`BEHAVIOR_MODEL_NAME=behavior-baseline`、`BEHAVIOR_TIMEOUT_MS=100`，注册表 PVC `registry.existingClaim=tcgp-algorithm-registry`，签名密钥 `BEHAVIOR_SIGNING_KEY` 仅由 `existingSecret=tcgp-algorithm-secrets` 注入；生产缺失 Secret 或 PVC 渲染失败）；区域数据面 `region-data-plane.yaml` 默认配置 `BEHAVIOR_BASELINE_URL=http://tcgp-algorithm:8082`、`BEHAVIOR_TIMEOUT=100ms`、`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`，NetworkPolicy 放行同命名空间 8082；本地 Compose 新增 `algorithm` 服务（`127.0.0.1:18082 -> 8082`、`/api/v1/health` healthcheck）与一次性 `algorithm-train` 初始化服务（共享 `algorithm-registry` 卷，调用 trainer `--skip-existing --publish`），数据面依赖两者就绪。算法服务验签失败返回 `422 VAL_422`（fail-closed，不返回分数）；训练/推理均不含 L3 明文。
- 离线训练调度（G-09/FR-AI-02）：包装脚本 `scripts/algorithm/train-behavior-baseline.sh`（校验 `BEHAVIOR_REGISTRY_DIR`、`BEHAVIOR_SIGNING_KEY` 或 `BEHAVIOR_SIGNING_KEY_FILE`，调用 `python -m tcgp_algorithm.trainer` 并断言输出含 checksum、`hmac-sha256:` 签名与指标）。`trainer` 支持 `version` 缺省/0 自动递增（每日训练持续追加版本，历史版本不可覆盖）、`--skip-existing`（已有版本验签后幂等复用）、`--publish`（显式发布为 PRODUCTION，仅用于初始化/审批后的发布步骤）。Helm `region-algorithm.yaml` 默认启用每日 02:00 CronJob `tcgp-algorithm-training`（读取 ConfigMap `tcgp-algorithm-training` 的 `training-config.json`，同镜像/同 PVC/同 Secret，仅注册 CANDIDATE）；示例脱敏训练配置见 `algorithm/examples/behavior-training.json`。真实生产误报/召回与漂移指标仍归 M6-08。
- 模型存储配置：`MODEL_STORE`（默认 `postgres`，本地 demo/测试 profile 为 `memory`）。
- 本地验证：`cd algorithm && uv run ruff check . && uv run pytest`；`cd control-plane && mvn -B verify`；`cd data-plane && go test -race -count=1 ./internal/behavior/... ./internal/pipeline/... ./internal/config/... ./cmd/dataplane/...`；`helm lint deploy/helm/tcgp`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_algorithm_deploy.py`；`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`；改动迁移时追加 `bash scripts/release/test-migrations.sh`。在线推理冒烟：以 `BEHAVIOR_SIGNING_KEY` + `BEHAVIOR_REGISTRY_DIR` 运行 `bash scripts/algorithm/train-behavior-baseline.sh --input algorithm/examples/behavior-training.json --skip-existing --publish`，启动 `python -m tcgp_algorithm.service`，调用 `/api/v1/health` 与 `/api/v1/behavior/score` 确认返回 `action=ALERT_ONLY`；`scripts/release/test_algorithm_deploy.py` 已自动覆盖该启动/评分/签名校验链路。
- 边界：开发态验证特征/模型/注册表/灰度/回滚/漂移自动回滚、脱敏与只告警语义，不保证生产误报率目标（如 FPR、召回阈值）与真实流量漂移验收，相关指标与模型卡评审归 M6-08 生产级验收；外部模型平台、GPU 训练与真实数据回灌不在本仓库范围。

### 4.58 SLO、错误预算与发布冻结（M4-04、FR-OBS-02、NFR-AVL-01/03、系统设计 §11.3/§12.4）

- 记录规则与多窗口燃烧率：`deploy/observability/prometheus/recording.yml` 为检测时延（`ratio_5m/30m/1h/6h/3d/30d`）、处置成功率、接口可用性与区域同步滞后计算达标比例（`tcgp:slo_<id>:ratio_<window>`）；`alerts.yml` 新增 `tcgp-slo-burn` 组 12 条告警，按 1h/5m 快速燃烧（>14.4）、6h/30m 或 3d/6h 慢速燃烧（>6/>1）与 30d 错误预算耗尽联合判定；Grafana `TCGP 核心 SLO` 看板新增接口可用性错误预算、SLO 燃烧率告警数、其他 SLO 错误预算与多窗口燃烧率面板。
- 控制面 SLO 看板与评估：`GET /api/v1/slos` 从 Prometheus 读取上述记录规则并计算 30d 错误预算剩余与燃烧率（`slo:read`）；`POST /api/v1/slos:evaluate`（`slo:write`，仅 ADMIN）立即评估并更新冻结与告警，周期性评估器由 `SLO_EVALUATION_SCOPES`（`tenantId=regionId;...`，为空时不执行）与 `SLO_PROMETHEUS_URL` 配置。Prometheus 未配置/不可用时看板返回 `prometheusAvailable=false` / `NO_DATA`，不改变现有冻结状态；单个 SLO 无数据时标记 `NO_DATA`，不得伪造分数。
- 错误预算冻结：任一 SLO 30d 达标比例低于目标即耗尽，`POST /api/v1/slos:evaluate` 或周期评估自动置冻结 `source=SLO_ERROR_BUDGET`（写 `slo.freeze.activate` 审计），达到 10% 剩余额度滞回阈值后自动解除（`slo.freeze.release`）；冻结期间规则发布、配置发布与模型发布返回 `409 RELEASE_FROZEN` 并写 `release.freeze.blocked` 审计，回滚接口保持可用。紧急发布需同时满足 ADMIN 角色、`X-Emergency-Release: true` 与非空 `X-Change-Ticket` 变更单号，放行写 `release.freeze.override` 审计。ADMIN 可通过 `POST /api/v1/release-freeze` 手动冻结/解除（需原因与变更单，写 `slo.freeze.manual_activate` / `slo.freeze.manual_release`），状态按租户/区域写入 V16 `release_freeze_state` 并启用 RLS。
- SLO 告警接入统一告警中心：控制面评估器检出燃烧率/预算越界后调用区域数据面 `POST /api/v1/alerts:record`（仅 ADMIN 内部系统身份，固定 `PLATFORM` 来源，`SLO_BURN_RATE_FAST/SLOW` 与 `SLO_BUDGET_EXHAUSTED`），按 `slo:<id>:<kind>` 稳定去重键创建告警，条件恢复后按去重键自动恢复（`RESOLVED` + 审计 + 恢复通知）；消息仅含指标、窗口、规则与 `action=ALERT_ONLY`，不含设备明细或 L3 明文。
- 灾备演练与恢复手册：`bash scripts/release/disaster-recovery-drill.sh` 覆盖控制面重启、PostgreSQL 故障/恢复、控制面逻辑备份-恢复（RPO/RTO）、Kafka 与 Redis 故障恢复，产物 `.artifacts/dr-drill/`；步骤与边界见 [disaster-recovery.md](disaster-recovery.md)（§3.5.1 为本次开发态结果）。
- 配置：`SLO_STORE`（默认 `postgres`，demo/测试为 `memory`）、`SLO_PROMETHEUS_URL`（如 `http://prometheus:9090`）、`SLO_EVALUATION_SCOPES`、`SLO_WORKER_ENABLED`、`SLO_EVALUATION_INTERVAL_MS`；`docs/runbook.md` 迁移计数历史值为 19/36（M5 补口 V18/V19/V36 时点，当前以 `test-migrations.sh` 输出为准：控制面 24 / 数据面 38）。
- 本地验证：`cd control-plane && mvn -B test -Dtest=SloControllerIntegrationTest,PostgresSloFreezeStoreIntegrationTest,PrometheusSloMetricsSourceTest,ControllerOpenApiContractTest`；`cd data-plane && go test -race -count=1 ./internal/metrics/... ./internal/alerting/... ./cmd/dataplane/...`；`python3 -m unittest scripts/release/test_observability.py`；`bash scripts/release/test-migrations.sh`；`bash scripts/release/disaster-recovery-drill.sh`；`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`。
- 边界：开发态仅验证代码路径、记录规则、看板/告警联动、冻结闸门与本地恢复脚本；目标环境 APM/外部告警通道、真实流量下的 SLO 校准、主备自动切换与 `RTO ≤ 30min / RPO ≤ 5min` 达标验收归 M6-04/M6-06，不因本地结果降低门槛。

### 4.59 门户品牌、主题、文案、实时事件流与国际化（M4-05、FR-POR-02/03、NFR-I18N-01、系统设计 §5.12）

- 数据模型与迁移：控制面 V17（已同步 Helm）新增 `portal_config`，按 `tenant_id`+`region_id` 唯一并启用行级安全；保存品牌名称（1–64）、品牌标识（1–16）、主题主色/页头背景/侧栏背景（`#RRGGBB`）、默认语言（`zh-CN|en-US`）、默认时区（IANA 时区）、文案覆盖（仅允许 `app.title`/`login.title`/`login.subtitle`/`login.button`/`notice.banner`，单值 ≤200，拒绝 `<`/`>` 与控制字符）、通知模板覆盖（仅允许 `alert.subject/alert.body/action.subject/action.body/report.subject/report.body/digest.subject/digest.body`，单值 ≤500）、术语表覆盖（仅允许 `device/region/tenant/alert/enforcement/compliance_result/false_positive/policy/rule/config_version/model`，单值 ≤200）、单调递增 `version`、`updated_by/updated_at`；未配置时返回默认值 `version=0`。G-13 新增控制面 V23（已同步 Helm）为 `portal_config` 增加 `notification_templates`/`glossary` JSON 列并新增 `portal_config_version`（`DRAFT`/`PUBLISHED`/`SUPERSEDED`，配置快照、`source_version`、创建/发布人时间，租户/区域 RLS）。
- 接口与权限：契约见 `contracts/openapi/portal.yaml`；`GET /api/v1/portal/config`、`GET /api/v1/portal/config/versions`、`GET /api/v1/portal/config/versions/{version}` 需 `config:read`（所有内置角色）；`POST /api/v1/portal/config`、`POST /api/v1/portal/config:reset`（兼容既有即时保存/重置并生成已发布版本）、`POST /api/v1/portal/config:draft`（保存草稿，同内容重复保存幂等）、`POST /api/v1/portal/config:preview`（schema 校验并返回相对生效配置的差异字段，不持久化）、`POST /api/v1/portal/config/versions/{version}:publish`（发布草稿并切换生效配置）、`POST /api/v1/portal/config:rollback`（回滚到已发布历史版本并生成新版本）需 `config:write`（仅 ADMIN）并携带 `Idempotency-Key`（过滤器缓存 24h 重放，`Idempotency-Replayed: true`）；写操作写 `portal.config.update`/`portal.config.reset`/`portal.config.draft`/`portal.config.publish`/`portal.config.rollback` 审计（含变更字段、版本与回滚原因，不含 L3 明文）；非法主题色/语言/时区/文案/通知模板/术语表键或 HTML 注入、非法发布/回滚目标返回 422 `VAL_422`；按租户/区域隔离，跨租户/区域读写互不影响。
- 实时事件流：`GET /api/v1/bff/events`（SSE，`text/event-stream`，需 `alert:read`，按 `enforcement:read`/`node:read` 裁剪动作与节点事件）先推送 `ready`，随后每 2 秒增量推送当前租户/区域的告警、处置与节点状态摘要（`alert`/`action`/`node`，按事件 ID 去重，含 `tenantId`/`regionId`），上游不可用时推送 `degraded`；事件仅含标识、来源、类型、级别、状态、计数与版本等摘要，不包含 `message`、`deviceIdHash`、`commandId`、L3 明文或设备明细；授权失败即使客户端仅声明 `Accept: text/event-stream` 也返回 JSON 403 `AUTHZ_403`；采用 SSE 而非 WebSocket 的决策见 [ADR-0012](adr/0012-portal-realtime-sse.md)。
- 门户接入：`PortalAppearanceProvider` 按当前租户/区域读取配置并驱动 Ant Design 主题（主色/页头/侧栏）与 `zh-CN`/`en-US` 语言、IANA 时区格式化（UTC 存储、本地展示并标注时区偏移）；顶栏 `#locale-switch`/`#timezone-switch` 切换语言与时区（偏好保存在浏览器本地存储键 `tcgp.portal.locale`/`tcgp.portal.timezone`，不保存令牌或敏感数据），品牌名称、文案覆盖（含顶部提示条）与登录页标题/按钮即时生效；导航、面包屑、全部页面标题与系统设置门户面板随语言切换；`/settings` 新增“门户品牌、主题与文案”面板（管理员可保存/重置/保存草稿/预览修改/发布草稿/回滚历史版本并配置通知模板与术语表，只读角色禁用），保存/重置/草稿/发布/回滚后刷新配置、版本历史与审计记录。
- 实时推送与降级：`useRealtimeEvents` 解析 SSE 并按 `eventId` 去重、按当前租户/区域过滤陈旧事件；断线按 1s→2s→4s→8s→16s（上限 30s）指数退避重连，连续失败 3 次进入轮询降级（`polling`，每 15 秒刷新告警与处置查询）并继续尝试恢复 SSE；顶栏展示实时状态（连接中/已连接/重连中/轮询降级/未启用）。
- 配置：`PORTAL_STORE`（默认 `postgres`，demo/test/in-memory Profile 为 `memory`）。
- 本地验证：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（`PortalAppearancePanel.test.tsx` 覆盖保存/重置与草稿/预览/发布/回滚/通知模板/术语表）；`cd frontend && pnpm test:e2e:states`（含 axe 无障碍与门户语言/时区/配置面板用例）；`cd control-plane && mvn -B test -Dtest=PortalControllerIntegrationTest,PostgresPortalConfigStoreIntegrationTest,EventStreamControllerIntegrationTest,ControllerOpenApiContractTest`；`bash scripts/release/test-migrations.sh`（控制面迁移数 23）；`make contract-check`、`make verify-strict`、`python3 scripts/check_docs.py`。
- 边界：开发态验证门户品牌/主题/文案配置、SSE 实时推送与断线降级、UTC/时区与中英文切换（门户外壳、导航、页面标题、登录页、系统设置门户面板、实时状态及可配置文案）；业务明细页面逐字段中英双语与 FR-POR-03/ADR-0012 SSE 等价性复核已于 #306 补齐并结案（见 §4.63）；生产环境门户验收、真实 IdP/浏览器兼容矩阵与外部门户评审归 M6-08。

### 4.60 成本模型与优化清单（M4-06、NFR-COST-01、系统设计 §10.1/§12.2）

- 模型与脚本：`scripts/release/cost_model.py` 读取参数化配置 `scripts/release/cost-model.default.json`，按系统设计 §10.1 公式计算 EPS_avg/EPS_peak、日增原始/压缩量与对象存储容量，按中心共享（一次）与区域（每区域）资源清单计算月/年基础成本，叠加 `reserveRatio`（默认 20%）容量预留后得到年化与单终端年化成本；支持 `--regions`/`--terminals-per-region`/`--reserve-ratio`/`--environment` 覆盖与 `--format json|markdown` 输出。
- 默认开发态口径（M4 参考假设，非目标环境报价）：资源规格取自系统设计 §10.1/§12.2（中心 BFF/治理各 3 副本、中心 PG 主备 8C32G+1TB、区域 Kafka 3 节点/TSDB 2 节点 8C32G+1TB、区域 PG 主备 8C32G+500GB、标准化与检测 8 副本 4C8G、区域对象存储按 30 天写入量等）；默认单价 100 CNY/vCPU·月、25 CNY/GiB 内存·月、1.2 CNY/GiB SSD·月、0.15 CNY/GiB 对象存储·月；默认负载 100,000 终端/区域、在线率 0.6、2000 事件/终端·小时、峰值 3 倍、事件 1KB、压缩比 5、对象保留 30 天。当前默认单区域 10 万终端结果为月基础 45,873.52 CNY、年预留 660,578.74 CNY、**单终端年化 6.61 CNY**（EPS_avg 33,333.33、EPS_peak 100,000、日增压缩后 549.32 GiB、对象存储 16,479.49 GiB），完整报告见 [cost-model.md](cost-model.md)。
- 分摊口径：中心共享资源按区域均摊、区域资源按区域直接归集；租户按 `tenants[].share`（合计必须为 1.0）分摊总年化成本；环境按 `environmentScales`（production=1.0、staging=0.25 沿用 §12.1 四分之一规模、development=0.1 为开发参考假设）归集；三类分摊均含预留余量且合计回到总年化成本。
- 优化清单：报告 §5 输出结构化优化清单（8 项），每项含容量/可用性/安全影响与回滚约束，状态分为 candidate/adopted/prohibited；含审计冷热分层（180 天热 + 3 年 WORM 不可缩短）、Kafka 保留/压缩、弹性副本与分区对齐、规则成本排序/超时/缓存、观测降采样、目标环境压测校准规格，以及禁止项（禁止以降低跨可用区副本/主备/备份、关闭审计或缩短 WORM、降低 L3 脱敏或将区域明细上送中心换成本）。
- 配置校验与测试：`python3 -m unittest scripts/release/test_cost_model.py`（公式与设计参数溯源、区域/租户/环境分摊、非法配置拒绝、优化清单护栏、文档同步、CLI 覆盖）；配置校验覆盖负单价、零终端、预留比例或在线率/峰值/压缩比越界、重复组件/租户、非法作用域、零资源组件、租户分摊合计不为 1、缺字段/非法状态与环境未定义。
- 本地验证：`python3 scripts/release/cost_model.py --format markdown`、`python3 scripts/release/cost_model.py --format json --regions 2 --terminals-per-region 50000 --reserve-ratio 0.15 --environment staging`、`python3 -m unittest scripts/release/test_cost_model.py`、`python3 scripts/check_docs.py`、`make verify-strict`。
- 边界：开发态仅提供参数化核算模型、分摊口径与优化清单，不采集目标环境真实账单/报价；目标环境真实成本数据核算、单终端年化成本目标评审与采购决策归 M6-08；`docs/cost-model.md` 由脚本生成，修改默认配置后需重新生成以保持文档同步（单测校验一致）。

### 4.61 10 万终端/50,000 EPS 开发态容量模型与合成负载基线（M4-01、NFR-PERF-01~05、系统设计 §10）

- 容量模型：`scripts/release/capacity_model.py` 读取 `scripts/release/capacity-model.default.json`，按系统设计 §10.1 计算 100,000 终端/区域、平均 33,333.33 EPS、3× 设计峰值 100,000 EPS 与 50,000 EPS 目标峰值下的分区、存储、连接池、数据面流水线 CPU 余量、瓶颈定位与灵敏度；报告由脚本生成至 [capacity-model-m4.md](capacity-model-m4.md)（单测校验文档与输出一致）。支持 `--terminals-per-region`、`--peak-eps`、`--reserve-ratio` 覆盖与 `--format json|markdown`。
- 默认模型结论（20% 余量）：分区按写带宽 12 / 消费并行 60 / 最小 64 取 64（扩容目标 128），承载峰值 128,000 EPS（扩容后 256,000 EPS），相对 10 万终端 ×3 峰值余量 28.0%；Kafka 保留 3 天 ×3 副本需 5,932.62 GiB（现有 3×1TB=3,072 GiB，瓶颈，需单节点 ≥2TB 或等效分层存储）；对象存储 30 天需 19,775.39 GiB（约 19.3 TiB，按容量规划）；PG 热数据按 2,048 B/事件、1 天需 6,591.80 GiB（现有 500 GiB，仅约 1.82 小时热数据，瓶颈，需 TTL/分区归档到对象存储或时序库并校准保留窗口）；连接池按 18 副本 ×20 +20 运维预留 =380 连接、推荐 `max_connections` 475（现有 100，瓶颈，需 PgBouncer 或调大上限并复核内存约 3.71 GiB）；数据面流水线规划 46 vCPU，目标 50,000 EPS 需 30 vCPU（含余量，利用率 54.4%、余量 34.8%，标准化/检测 4 副本，满足），10 万终端 ×3 峰值 100,000 EPS 需 60 vCPU（瓶颈，标准化/检测需扩容至 12 副本）。全部瓶颈项标注缓解措施并移交 M6-05。
- 可配置合成负载：`tests/e2e/m3_load.py` 新增 `--rate-eps`（稳态总 EPS；须覆盖全部终端）并与 `--devices`/`--syslog-devices`/`--steady-ms`/`--burst-ms`/`--burst-multiplier`/`--soak-cycles` 组合；`scripts/release/perf-m3-baseline.sh` 支持 `M3_DEVICES`、`M3_RATE_EPS`、`M3_STEADY_MS`、`M3_BURST_MS`、`M3_BURST_MULTIPLIER`、`M3_SOAK_CYCLES`、`M3_TIMEOUT_SECONDS` 等环境变量，输出逐事件明细、P50/P95/P99、错误率、成功率、Outbox 积压与排空时间、资源采样与 API 读时延；默认参数保持 M3-09 的 10,000 终端/600s/3× 突发口径。
- 开发态短时验证：在干净代码基线 `d5fef1b`（`worktree_dirty=0`、`worktree_hash=e3b0c44298fc1c14`）上完成两次可配置短时运行（原始产物 `.artifacts/perf-m4-baseline/`、`.artifacts/perf-m4-probe/`，未纳入 Git）：① 基线（1000 终端、20 EPS 稳态 60s + 2× 突发 10s，共 1600 事件/1000 唯一动作）PASS：检测 P95 354.063ms/P99 438.705ms、处置 P95 2027.551ms、API 读 P95 7.42/13.009ms、成功率 1.0、错误率 0、Outbox 峰值积压 11/排空 909ms；② 速率探测（2000 终端、100 EPS 稳态 30s + 3× 突发 10s，共 6000 事件/2000 唯一动作）正确性/API/积压排空正常但延迟门槛 FAIL：检测 P95 32,682ms/P99 35,522ms、处置 P95 64,002ms，定位为本地单机 PostgreSQL CPU 354.74% 与 Kafka 203.26% 饱和（规则评估管道 P95 25.011ms 未饱和），已按未达标项移交 M6-05，不在 M4 宣称达标。完整命令、环境与数据见 [perf-m4-baseline.md](perf-m4-baseline.md)，开发态结果不外推为目标环境验证。
- 本地验证：`python3 -m unittest scripts/release/test_capacity_model.py`、`python3 scripts/release/capacity_model.py --format markdown`、`bash scripts/release/perf-m3-baseline.sh`（或按 `M3_*` 参数短时验证）、`python3 scripts/check_docs.py`、`make verify-strict`。
- 边界：本模型与本地短时验证仅用于 M4 开发态容量规划、瓶颈定位与 M6 移交输入；不得外推为 100,000 终端/50,000 EPS 已在目标环境验证或作为硬件采购承诺；目标环境真实压测、参数校准与 NFR-PERF-01~05 达标验收归 M6-05。

### 4.62 门户态势总览与模型治理页面（#317，FR-POR-01、FR-AI-02/03/04、系统设计 §5.12/§5.10）

为对齐系统设计 §5.12 页面清单与 FR-POR-01 的“全球态势/模型”页面要求，门户新增两个独立路由，均只调用控制面 BFF `/api/v1/**` 并沿用现有权限、脱敏、五态与 axe/Playwright 回归：

- **态势总览 `/overview`**（`nav.overview` / `page.overview`）：
  - 四项 KPI：合规率（`/api/v1/reports/compliance` 的 `summary.complianceRate`）、在线终端（`/api/v1/devices?status=ONLINE` 分页 `total`）、未闭环告警（`summary.alertOpen`）与处置成功率（`summary.enforcementRate`）。
  - 地理分布：`/api/v1/reports/regions` 的区域聚合快照表（非 ADMIN 仅返回当前会话区域快照 `scope=CURRENT_REGION`；ADMIN 返回同租户区域快照 `scope=TENANT`），展示区域名称（来自门户区域目录）、合规率、设备数、未闭环告警与快照时间。
  - 设备类型分布：基于 `/api/v1/devices` 单页最多 200 条设备画像样本聚合 `deviceType` 计数与占比；超过样本上限时在页面明确标注样本数与设备总数。
  - 合规趋势：复用 `/api/v1/reports/compliance` 按近 7 个 24 小时滚动窗口查询 `from`/`to`/`timezone`（写入 `report.compliance.query` 审计）并展示窗口合规率/PASS/FAIL/检测总数。
  - 实时告警流：读取 `/api/v1/alerts` 最近告警列表，查询键前缀为 `["alerts"]`，由门户 SSE `/api/v1/bff/events` 或断线轮询降级触发 TanStack Query 失效刷新；提供“查看全部告警”入口。
  - 不展示主机名、IP、MAC 或设备明细；任一辅助模块失败时展示“部分态势模块加载失败”并保留已成功模块；`report:read` 缺失显示解释页。
- **模型治理 `/models`**（`nav.models` / `page.models`）：
  - 读权限 `model:read` 已同步到前端角色目录（VIEWER/OPERATOR/AUDITOR/ADMIN），写权限 `model:write` 仅 ADMIN；与后端 `Role` 映射一致。
  - 列表读取 `GET /api/v1/models`（分页摘要：生产/上一稳定/灰度版本、灰度设备组/比例、版本数）；详情读取 `GET /api/v1/models/{name}`（版本列表、路由、漂移记录）；详情加载失败时保留列表并提示重试（部分失败态）。
  - 管理操作（仅 ADMIN）：注册 `POST /api/v1/models`（模型名称、版本、分组键、特征版本、64 位十六进制校验和、签名、负责人、可选 JSON 指标）、灰度/生产发布 `POST /api/v1/models/{name}:publish`、回滚 `POST /api/v1/models/{name}:rollback`、漂移记录 `POST /api/v1/models/{name}:drift`（PSI/KL 与可选阈值/特征版本）与只读路由解析 `GET /api/v1/models/{name}:routing?deviceGroup=...`；所有写请求携带 `Idempotency-Key`（OIDC 模式同时携带双提交 CSRF 令牌），成功提示附模型治理审计查询入口。
  - 页面明确模型治理边界：仅展示元数据/脱敏指标与漂移摘要，不存训练明细与 L3 明文；漂移越界按后端语义告警或回滚模型版本，不直接阻断终端；发布/回滚受发布冻结约束。
- **本地验证**：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（新增态势总览与模型治理页单测）；`cd frontend && pnpm test:e2e:states`（新增 `/overview`、`/models` 五态与 axe 扫描及 `tests/web/ops/m5-pages.spec.ts` 角色/请求/脱敏回归）；`make verify-strict`、`python3 scripts/check_docs.py`。
- **边界**：本页为开发态运营增强页面，不新增/修改 `contracts/**` 与后端接口；合规趋势与设备类型分布采用现有 BFF/报表接口在页侧组合的明示口径（7 个 24h 窗口与最多 200 条设备样本），目标环境大数据量趋势/分布聚合如需要由后续接口演进评估；业务明细逐字段中英双语仍按 #306 单独跟踪。

### 4.63 门户业务明细中英双语与 FR-POR-03 SSE 等价性复核（#306、FR-POR-02/03、NFR-I18N-01、ADR-0012）

- **业务明细双语接入**：
  - 新增业务文案翻译入口 `frontend/src/shared/portal/text.ts`（`tr(source, values)`、`localized(value)`、`setActiveLocale(locale)`）与英文词典 `frontend/src/shared/portal/messages-en.ts`（以稳定中文源文案为 key，M5 补口后覆盖 1959 条页面/弹窗/表格/错误提示/枚举标签文案，术语口径：region/alert/enforcement/policy/compliance result/false positive/device/masked；`i18n.test.ts` 另扫描源码全部 `tr("...")` key 覆盖）。
  - 默认 `zh-CN` 直接返回中文源文案（现有中文测试与门禁行为不变）；切换 `en-US` 时由 `AppearanceContext` 同步 `activeLocale`，组件渲染与事件处理中的 `tr` 立即读取英文词典；模块级标签映射与筛选项通过 `localized()` 只读代理按当前 locale 动态翻译，避免初始化固化为中文。
  - 页面业务明细（设备/告警/策略/名单/规则/审计/报表/配置/数据源/自治对账/用户权限/系统设置/运行验证/态势总览/模型治理/联邦聚合/检测结果/处置状态/登录页与共享五态组件）的表格列头、筛选条件、弹窗、详情字段、行内按钮、错误提示与状态标签均通过 `tr`/`localized` 接入词典；API 返回的业务数据（如设备主机名脱敏值、告警标题、租户/区域名称）保持原样不翻译。
  - 模板占位符统一为 `__p0__` 形式并由 `tr` 插值，保留首尾空白以兼容 JSX 文本拼接；`i18n.test.ts` 校验英文词典无中文残留、占位符与源文案一致；`BusinessI18n.test.tsx` 覆盖主要业务页面切换英文后的表格/按钮文案；Playwright 门户定制用例扩展英文业务明细与切回中文断言，并新增英文态势总览 axe 扫描。
- **FR-POR-03 / ADR-0012 SSE 等价性结论**：按 [ADR-0012](adr/0012-portal-realtime-sse.md) “M5-05 / #306 等价性复核结论”：SSE 已等价覆盖告警/处置/节点三类单向事件、eventId 去重、按租户/区域过滤、1s–30s 指数退避重连与连续 3 次失败轮询降级；当前无双向浏览器实时命令需求，保留 SSE 选型并关闭设计“WebSocket”文字差异受控偏差，不升级双通道；目标环境代理长连接/心跳现场联调仍归 M6-08。
- **本地验证**：`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm build`（#306 收尾时点历史值 157 tests，含 i18n 词典完整性、源码 key 扫描与业务页面双语回归；当前以 `pnpm test` 输出为准）；`cd frontend && pnpm test:e2e:states -- --workers=2`（含门户英文业务明细与英文 axe 用例）；`make verify-strict`、`python3 scripts/check_docs.py`。
- **边界**：本次仅覆盖门户前端静态 UI 文案与既有 BFF/SSE 接口，不改后端/契约/数据库；英文译文以开发态人工校对稿维护，后续新增页面文案需同步向 `messages-en.ts` 补充 key 并保持 `i18n.test.ts` 校验通过；真实企业 IdP 语言偏好与浏览器兼容矩阵归 M6-08。

### 4.64 M5 逐条符合性缺口补齐（FR-POL-05/FR-ALT-03/FR-DET-03/FR-GOV-05/FR-AUD-01/#306 边缘，ADR-0013）

> 本节记录 M5-05/M5-06 逐条符合性复核发现并补齐的开发态能力；目标环境/外部资源与真实多厂商设备/企业 IdP/KMS/WORM/APM 仍归 M6，不在本节宣称生产验收。

- **FR-POL-05 自动拉黑链路**：
  - 数据面新增 `internal/autoblock`，数据流为检测结果/行为异常告警 → `autoblock.Service` → `lists.Service.AutoBlockEntry`（UPSERT 写入指定名单并设置 `ExpireAt`、`Source=AUTO_BLOCK`；默认小时级 TTL 可配置）；写区域审计 `list.entries.auto_block`（只记 counts/source/version，不落 L3 明文值）。
  - 配置 `AUTO_BLOCK_ENABLED=false` 为默认总开关；启用后须提供 `AUTO_BLOCK_LIST_ID`，`AUTO_BLOCK_FIELD=ip|mac`，`AUTO_BLOCK_TTL`（1m–30d）。检测结果 FAIL 且规则 ID 命中 `AUTO_BLOCK_THREAT_RULES` 逗号前缀归类为 `THREAT`（IDS/威胁检测），其余合规失败在 `AUTO_BLOCK_COMPLIANCE=true` 时归类为 `COMPLIANCE`；人工/API 触发继续经名单导入/解封 API。
  - **FR-AI-04 冲突消解**：行为异常触发默认关闭（`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`），即使总开关开启也只在显式开启该配置时由行为异常告警写入名单；默认保持“模型异常仅告警不自动阻断”，见 [ADR-0013](adr/0013-m5-requirements-closure.md)。
  - 动态解封沿用误报复核/名单解封与关联告警自动关闭链路（§4.27）。
- **FR-ALT-03 可配置告警抑制规则**：
  - V36 迁移新增 `alert_suppression_rule`（租户+区域 FORCE RLS）与 `alert.action_type`（来自处置动作表，支持动作维度匹配/展示）。
  - 接口 `GET /api/v1/alert-suppression-rules`、`POST /api/v1/alert-suppression-rules`、`DELETE /api/v1/alert-suppression-rules/{suppressionId}`（需 `alert:read`/`alert:write`，写控制面 `alert.suppression_rule.create/delete` 审计）；规则至少选择设备摘要 `deviceIdHash`、规则 ID `ruleId`、动作类型 `actionType` 之一，可选 `sources/levels/kinds/enabled/startsAt/endsAt/note`。
  - 数据面在告警记录与审计完成后评估活跃规则，命中时仅设置 `SuppressNotification=true` 并在审计 detail 写 `suppressed_by`，保留告警记录/事件与通知降级；规则查询失败按 fail-open 保持原通知行为，避免漏报。门户 `/alerts` 增补抑制规则列表、创建与删除表单（双语词典同步）。
- **FR-DET-03 规则函数库补齐**：
  - `contracts/rules/rule-dsl.v1.schema.json` 与双端校验器/编译器新增算子 `ip_in_range`（与 `cidr` 同义，仅 IP 字段）与 `mac_oui`（仅 MAC 字段，归一化后比较前 6 位），新增相对时间值对象 `{"fn":"now"|"today"|"ago","timezone":"IANA","duration":"24h"}`（仅 DATETIME 字段）。
  - 参考时刻取 `event.timestamp`（缺失回退当前 UTC）；`today` 返回指定 IANA 时区（默认 UTC）当日 00:00 的瞬时；`ago` 为参考时刻减 duration；Go 编译内置 `time/tzdata`，非法属性/时区/时长在编译/校验期拒绝。控制面 `RuleDslValidator`/`RuleCompiler` 与数据面 `detection` 语义一致，测试覆盖相对时间与函数别名。
- **FR-GOV-05 策略版本化/回滚/灰度/定时与对账**：
  - 控制面 V18：`policy` 增加 `rollout_mode`（FULL/INCREMENTAL/CANARY/SCHEDULED）与 `canary_percent`（CANARY/INCREMENTAL 必填 1-100，其余禁止）；新增不可变 `policy_version`（保存/绑定/回滚自动写快照，租户 RLS）与 `policy_region_state`（区域实际版本，租户+区域 RLS）。
  - 新接口：`GET /api/v1/policies/{policyId}/versions`、`POST /api/v1/policies/{policyId}/rollback`（生成新版本并写 `policy.rollback` 审计）、`GET /api/v1/policies:diff`（期望版本 vs 区域实际版本）、`POST /api/v1/policies:ack`（数据面上报实际生效策略版本，写 `policy.ack` 审计）。SCHEDULED 模式要求绑定设置 `effectiveFrom`。
  - 数据面 `rulesync` 下发 `rolloutMode`/`canaryPercent`，策略按 `policyId + deviceIdHash` 稳定分桶；同步成功后按幂等键调用 `AckPolicies` 并在 actual 快照记录策略版本，ACK 失败仅日志重试不阻塞规则同步；策略校验失败保留上一已生效策略。
  - 门户 `/policies` 增加发布模式/灰度比例/定时生效时间字段、版本历史与回滚按钮、区域对账列表（基于 `policies:diff`）。
- **FR-AUD-01 操作审计会话与变更字段**：
  - 控制面 V19 为 `audit_record`/`audit_pending_event` 增加 `session_id`（派生会话指纹，不落原始 Cookie 令牌）与 `changed_fields`（结构化变更字段，逗号分隔）；`TenantContext` 增加会话字段：OIDC/break-glass 记录 `SHA-256(sessionId)` 前 16 位 `sess-...`，API Key 为空，受信任请求头开发模式接受 `X-Session-Id`；请求处理期间经 `AuditRequestContext` MDC 透传。
  - `changedFields` 由 `key=value;...` 前后快照自动推导差异字段，非结构化快照变化回落为 `state`；审计查询/导出/门户 `/audit` 详情展示“变更字段/会话”。
  - 哈希链规范序列化仅在新增字段非空时追加（长度前缀），V2 存量记录哈希保持有效；新记录写入新增字段后篡改/剥离字段会导致哈希不匹配；待补写队列重放同步恢复字段。
- **#306 边缘 i18n 与覆盖测试**：`App.tsx` 加载/404 文案、`AppearanceContext` 默认品牌与新增业务文案接入 `tr()`/`messages-en.ts`；`i18n.test.ts` 新增源码 `tr("...")` key 全量扫描（Vite raw glob），确保业务文案 key 与英文词典一致。
- **验证命令**：`make verify-strict`、`make contract-check`、`helm lint deploy/helm/*`、`bash scripts/release/test-migrations.sh`（19/36 为 M5 补口时点历史值，当前以脚本输出为准）、`python3 scripts/check_docs.py`；定向：`cd data-plane && go test -race ./internal/autoblock/... ./internal/alerting/... ./internal/detection/... ./internal/rulesync/... ./internal/lists/...`、`cd control-plane && mvn -B -Dtest=RuleDslValidatorTest,RuleCompilerTest,PolicyControllerIntegrationTest,AuditOperationFieldsFrAud01Test test`、`cd frontend && pnpm lint && pnpm typecheck && pnpm test && pnpm test:e2e:states -- --workers=2`。

### 4.65 M5 设计符合性审计缺口补齐（G-01～G-17，ADR-0013/0014）

> 对应 `.trae/specs/audit-current-design-gaps/spec.md`、tasks.md 与 checklist.md；仅登记开发/测试环境代码、迁移、契约、页面、测试与文档证据，目标环境/真实设备/外部 IdP/KMS/WORM/APM/NAC/容量等强依赖外部条件项继续由 `docs/milestone-6-issues.md` §8 承接 M6，不在本节宣称生产验收通过。

- **数据域与授权（G-01/G-14）**：控制面 `TenantContext`/`TenantContextFilter` 支持受信任 `X-Device-Groups` 与 OIDC `device_groups`（空/`*` 不限），`AuthorizationService` 与设备/检测结果/告警/处置控制器强制设备组过滤与对象授权，跨组返回 403 并写 DENY 审计；数据面 query/alerting/enforcement/detection 查询下推设备组，`compliance_result`/`device`/`action`/`alert` 新增 `device_group`（V38 及 Helm 副本，`test-migrations.sh` 断言列存在）；无设备组限制主体保持兼容。角色维持内置 4 类 + IdP 组映射，受控偏差见 [ADR-0014](adr/0014-builtin-roles-idp-mapping.md)。验证：`TenantIsolationIntegrationTest`/`DataPlaneClientTest`/`GroupRoleMapperTest`、`go test -race ./internal/query/... ./internal/alerting/... ./internal/enforcement/... ./internal/detection/...`。
- **规则/配置/审计（G-02/G-03/G-04/G-05）**：规则显式停用 `POST /api/v1/rules:disable`（V20、`rule.release.disable` 审计）且数据面停用后不评估并 ACK；配置 INCREMENTAL/CANARY 1–100、V22 `config_region_state`、`POST /api/v1/configs:ack` 与 `GET /api/v1/configs:diff`、`config.ack` 审计，数据面 `rulesync` 稳定分桶灰度/设备组作用域/ACK 灰度摘要与签名去重；检测评估写区域审计链（`detection/audit.go`，不落 L3 明文、有界重试不阻塞主链）；审计查询支持 `decision` 结果与模糊组合过滤、V21 索引、游标分页、导出与门户 `/audit` 筛选一致。验证：`RuleReleaseControllerIntegrationTest`、`ConfigVersionControllerIntegrationTest`、`AuditChainIntegrationTest`、`go test -race ./internal/rulesync/... ./internal/detection/...`、`pnpm test`（`AuditQueryPage.test.tsx`）。
- **联邦下钻与准入/设备适配（G-06/G-07/G-08/G-12）**：区域设备级下钻 `POST /api/v1/federation/devices`（数据面 RLS 只读事务、SQL 下推、`DISTINCT ON` 最新结果、L3 内存解密后脱敏、字段白名单 403、游标分页、5s 超时 504；中心仅代理不落明细并写 `federation.devices` 审计）；门户 `/federation` 脱敏表格与游标下一页；`ENFORCEMENT_ADAPTER=vrp` 运行时装配/审计 fail-closed 与设备执行适配器注册表（新增厂商不改编排核心）；`ADMISSION_MODE=live` 外部 NAC 适配不可用/拒绝 fail-closed，模拟器仅 simulator 模式；真机矩阵 #319 与现网 NAC 联调仍归 M6-07。验证：`go test -race ./internal/federation/... ./internal/enforcement/... ./internal/admission/...`、`FederationControllerIntegrationTest`、`FederationPage.test.tsx`。
- **算法部署与训练（G-09）**：Helm `role=algorithm`/`region-algorithm.yaml`（8082、`/api/v1/health` 读写探针、PVC 注册表、`existingSecret` 签名密钥、每日 02:00 训练 CronJob）、Compose `algorithm`/`algorithm-train`、`scripts/algorithm/train-behavior-baseline.sh`、`algorithm/examples/behavior-training.json`；数据面 `region-data-plane.yaml` 默认 `BEHAVIOR_BASELINE_URL=http://tcgp-algorithm:8082`、`BEHAVIOR_TIMEOUT=100ms`、`AUTO_BLOCK_BEHAVIOR_ANOMALY=false`；训练自动版本/幂等/发布与算法服务验签失败 422 fail-closed。详见 §4.57。验证：`uv run ruff check . && uv run pytest`、`test_helm.py`、`test_algorithm_deploy.py`、`go test ./internal/behavior/... ./internal/config/...`。
- **合规标准、门户与安全门禁（G-10/G-11/G-13/G-15/G-16/G-17）**：合规标准库扩充至 3 标准各 12 条共 36 条款/模板（`ComplianceSeedTest`，详见 §4.56）；TLS 最低版本按更严格者加固、生产 Helm 强制 Ingress TLS/内部 mTLS 且禁止关闭校验（`test_helm.py` 反例）；门户 V23 版本流草稿/预览/发布/回滚 + 通知模板/术语表 + `portal.config.draft`/`publish`/`rollback` 审计与幂等 + `/settings` 版本历史（详见 §4.59）；高危漏洞 7 天 SLA 工作流 `vulnerability-sla.yml`/`scripts/security/`（`test_vuln_sla.py`）；`check_pr.py` 强制迁移回滚方案/前向兼容声明（`test_check_pr.py`）；WORM 归档默认 `COMPLIANCE` 且禁止 bypass（`go test ./internal/auditarchive/...`）。迁移控制面新增 V20–V23、数据面 V37–V38（G-01～G-17 收尾时点历史值 23/38；G2-25 新增 V24 后当前为 24/38，以 `test-migrations.sh` 输出为准），Helm 副本同步。
- **契约/迁移/前端联动**：OpenAPI 变更（devices/compliance-results/actions/alerts/configs/federation/portal/audit/rules）后已重新生成前端类型；Helm 迁移副本与 `test_helm.py`/`test-migrations.sh` 同步；`helm lint deploy/helm/tcgp`、`python3 scripts/check_docs.py`、`make contract-check STRICT=1`、`make verify-strict` 为提交前门禁。
- **漏洞 SLA 与回滚门禁操作（G-15/G-16）**：漏洞 SLA 采用 `scripts/security/vuln_sla.py`（输入 Trivy JSON / Dependabot alerts / 归一化 JSON，状态文件记录首次发现日，开放 HIGH/CRITICAL 超过 7 天返回非零退出码并输出 `OVERDUE:` 报告）；CI 定时任务 `.github/workflows/vulnerability-sla.yml` 每日采集 Dependabot 开放高危/严重告警并上传报告，超期即 job 失败形成告警与发布阻断信号；工作流必须声明 `permissions: vulnerability-alerts: read`（`security-events: read` 仅覆盖代码扫描，无法读取 Dependabot alerts API）；本地/发布前可执行
  ```bash
  python3 scripts/security/vuln_sla.py --input .artifacts/security/dependabot-alerts.json \
    --state .artifacts/security/vuln-sla-state.json --report .artifacts/security/vuln-sla-report.json
  ```
  生产漏洞运营数据采集与发布审批阻断记录归 M6-09。变更回滚：`scripts/check_pr.py` 强制 PR 描述包含非空“回滚方案”且写明回滚步骤或前向兼容声明，改动 `db/migration|migrations` 时额外要求可执行回滚脚本或明确前向兼容声明；本仓库迁移保持 forward-only（无破坏性 down），通过应用版本切换/发布状态回滚与新版本前向迁移恢复，`scripts/release/recovery-drill.sh` 校验迁移目录不含 undo/down/rollback 脚本并输出不可逆声明；目标环境回滚演练归 M6-06/M6-09。
- **外部强依赖（未在开发态宣称完成）**：真实多厂商设备/设备实验室（#319/M6-07）、现网 NAC/RADIUS/DHCP/802.1X（M6-07）、企业 IdP/AD 与外部 KMS/Vault/PKI（M6-03）、真实 WORM 桶与留存合规（M6-07）、APM/SLO 长窗口与外部通知渠道（M6-04）、目标容量/性能/HA/72h 灾备（#307/M6-05/M6-06）、生产漏洞数据/现场回滚演练/正式发布门禁（M6-09）与正式等保测评（M6-07/M6-08）保持 blocked 并移交 [M6 Issue 清单](milestone-6-issues.md) §8。


### 4.66 v0.9.0 发布与开发态收尾（#338）

> 记录 2026-12-26 Release v0.9.0 发布审批与开发态收尾（文档基线同步 + 本地 staging `main@8a2c383` 复验）；仅开发/测试环境与发布流水线证据，不等同于生产环境验收，M6 仍为 planned 且受外部依赖阻塞。

- **Release v0.9.0**：[发布流水线 run 51898805896](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/51898805896) 全部成功（2026-12-26 13:12:53 CST）；`prod` Environment 审批人 `pinglife80`，审批通过时间 2026-12-26 13:01:32 CST；Release [v0.9.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.9.0) 7 个资产齐全（`release-digests.txt`、4 份 SPDX-2.3 SBOM、Chart `tcgp-0.9.0.tgz`、前端包 `tcgp-frontend-v0.9.0.tar.gz`）；`verify-release.sh v0.9.0` PASS（4 个镜像 digest 固定且与 Release Notes 一致、cosign 签名/SBOM 证明与多架构校验通过）。固定 digest 见 `docs/m5-acceptance.md` §9.2 与 Release 资产 `release-digests.txt`。
- **代码与文档基线**：G-01～G-17 内部缺口随 PR #335（Issue #334）合并，Dependabot 批处理 PR #337（Issue #336）合并；当前应用代码基线 `main@8a2c383`；README、`docs/roadmap.md`、`docs/m5-acceptance.md`、`docs/m5-traceability.md`、`docs/milestone-5-issues.md` 与 `docs/staging-k3s.md` §13 已同步开发态收尾记录，M5 验收历史基线 `main@8596d5d` 与 76 条符合 / 5 条部分符合口径不变。
- **本地 K3s staging 复验**：在 `main@8a2c383` 本地构建 control-plane/data-plane/frontend（本地 staging 使用 `VITE_AUTH_MODE=dev-headers`）并推送本地 registry，以不可变 digest 升级 `tcgp-staging`：控制面 17→23（V18–V23）、数据面 35→38（V36–V38），同 digest 重复升级迁移 Job 输出 `Successfully validated 23/38 migrations` 与 `Schema "public" is up to date. No migration necessary.`；`deploy-staging.sh` 四类 smoke 全部 PASS（`DEPLOY_RC=0`：主链、授权、Web 旅程 6 + 五态/axe 101、控制面/数据面 Pod 重启恢复），`test-migrations.sh` 空库/重复迁移 23/38 PASS；证据见 `docs/staging-k3s.md` §13 与 `.artifacts/staging-wrapup/`（仓库忽略）。
- **本地端口注意**：本地 `tcgp-dev` Compose 栈默认占用 `127.0.0.1:18080–18082`；若同时运行 staging 复验，应先停止该栈或显式设置空闲端口 `CONTROL_BASE`/`DATA_BASE`/`WEB_BASE_URL`（如 `28080–28082`），否则 `deploy-staging.sh` 的自动 port-forward 会被占用且 smoke 会请求到错误控制面。
- **门禁命令**：`make verify-strict`、`python3 scripts/check_docs.py`、`helm lint deploy/helm/*`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_algorithm_deploy.py scripts/release/test_k3s_single.py scripts/release/test_release_scripts.py scripts/release/test_compose_prod.py scripts/release/test_release_workflow.py`、`bash scripts/release/test-migrations.sh`（23/38）。

### 4.67 v0.11.2 发布与门户/BFF 增强（#375/#378）

> 记录 2026-12-28 Release v0.11.2 发布审批、verify-release 校验与项目内持续增强基线；不改变 M6 项目交付验收历史结论（制品基线 v0.11.1）。

- **Release v0.11.2**：[发布流水线 run 52266251218](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/52266251218) 全部作业成功（`release-please`、`release-meta`、`vulnerability-sla`、`approval`、`publish-chart`、4 镜像、`publish-frontend`、`finalize-release`）；`prod` Environment 审批人 `pinglife80`（approval 作业完成时间 2026-12-28 10:11:05 UTC / 18:11:05 CST）；Release [v0.11.2](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.11.2) 7 个资产齐全（`release-digests.txt`、4 份 SPDX-2.3 SBOM、Chart `tcgp-0.11.2.tgz`、前端包 `tcgp-frontend-v0.11.2.tar.gz`，tag `ab108be`）；`make release-check TAG=v0.11.2` PASS（资产齐全、4 份 SBOM SPDX-2.3、Chart version/appVersion 0.11.2、前端包含 index.html、4 个镜像 digest 与 Release Notes 一致；`CHECK_IMAGES=1` 可选）。固定 digest：
  - `algorithm`: `ghcr.io/pinglife80/tcgp-algorithm@sha256:ef18d29e00b7574a17489a425df252ea496bbeededd9731cbd35d7caf64f4398`
  - `control-plane`: `ghcr.io/pinglife80/tcgp-control-plane@sha256:fe3a39a00562488eb27dd336748a23d5e7636b94bff3e8d299bd6242436cff12`
  - `data-plane`: `ghcr.io/pinglife80/tcgp-data-plane@sha256:ba480bdfdfb296716ef6d96da6fe53696a6154be45facc5bd2b13e61a72eea9c`
  - `frontend`: `ghcr.io/pinglife80/tcgp-frontend@sha256:d99091fe17b79a0870cd72452de57b5c3eab52b6809625c8e0467025a7fb2f02`
- **项目内持续增强（v0.11.2 后合并）**：PR #375（Issue #374）控制面新增死信查询/详情/重放与规则样本抽取 BFF；PR #378（Issue #377）门户 `/datasources` 死信队列面板（筛选/分页/二次确认重放/只读禁用）与 `/rules` 规则样本抽取卡片（脱敏结果、观察员只读），同步 rule-library/runbook/user-manual；post-release 代码基线 `main@b92f65d`，`make verify-strict` PASS（前端 33 test files）。

### 4.68 Task 29 规则发布提交人与审批人分离（#382/#384）

> 记录 2026-12-28 M5 复审 Task 29/G2-32 内部增强落地；不新增独立审批单状态机与外部审批系统对接，`rules:impact` 强制前置仍按持续轨道评估。

- **控制面与契约**：`rule_release` 新增可空列 `submitted_by`（迁移 `V25__rule_release_submitted_by.sql`，同步 Helm 迁移副本，迁移基线 25/38）；`contracts/openapi/rules.yaml` 升级 1.4.0，为 `RuleRelease` 增加可选 nullable `submittedBy`（向后兼容）。
- **审批分离校验**：`POST /api/v1/rules:approve` 与 `publish` 补审 `VALIDATED` 发布时，审批人 `X-User-Id` 不得与发布提交人相同，违反返回 422 `SELF_APPROVAL_FORBIDDEN` 且状态保持 `VALIDATED`；新建发布携带 `approvalId` 的快捷路径保留外部审批单据语义。新增 `RuleReleaseRolloutTest`/`RuleReleaseControllerIntegrationTest` 自审拒绝用例，更新合规 Profile 审批链路集成测试使用独立审批人；`make verify-strict`、`contract_check --strict`、`check_docs`、`helm lint`、`test_helm.py` 30 tests 与迁移/Helm 计数断言全部 PASS（PR #383，`main@7174f23`）。
- **门户与文档**：`/rules` 发布记录表新增【提交人】列展示 `submittedBy`，同步中英文词典与前端 mock/e2e fixtures；[ADR-0016](adr/0016-design-realization-deviations.md) V1.2 第 9 项与 [runbook.md](runbook.md) V3.2 同步。
- **独立审批记录（#387）**：新增 `rule_release_approval` 表（迁移 `V26__rule_release_approval.sql`，同步 Helm 迁移副本，迁移基线 26/38，启用 RLS 租户/区域隔离与 `(tenant_id, region_id, release_id, decided_at DESC)` 索引），Postgres/InMemory 仓储实现审批记录写入与按发布记录倒序查询；`/api/v1/rules:approve` 支持可选 `comment`（≤500 字符），`publish` 补审与新建携带 `approvalId` 快捷路径均写入审批记录（`decision/approver/approvalId/comment/decidedAt`，`approvalId` ≤256 字符）；新增 `GET /api/v1/rules:releases/{releaseId}/approvals`（`rule:read`，跨租户/区域不可见返回 422 `RELEASE_NOT_FOUND`），`contracts/openapi/rules.yaml` 升级 1.5.0（新增 `RuleReleaseApproval` 与可选 `comment`，向后兼容）；[ADR-0016](adr/0016-design-realization-deviations.md) V1.3 第 9 项与 [runbook.md](runbook.md) V3.3 同步；`RuleReleaseRolloutTest`/`RuleReleaseControllerIntegrationTest` 覆盖审批记录写入、补审/快捷路径、comment/approvalId 长度校验与跨租户/区域隔离，`PostgresRuleReleasePersistenceIntegrationTest` 覆盖真实 PostgreSQL 下审批记录持久化、重启后查询与租户/区域隔离。验证命令：`make verify-strict`、`python3 scripts/check_docs.py`、`python3 scripts/contract_check.py --strict`、`helm lint deploy/helm/*`、`python3 -m unittest scripts/release/test_helm.py` 全部 PASS（PR #387）。
- **v0.12.0 发布门禁**：Release PR #376（`chore(main): release 0.12.0`）已合并并创建 v0.12.0 Release；已获 `prod` 人工审批并完成发布，`make release-check TAG=v0.12.0` 校验 PASS，详情见 §4.71。

### 4.69 门户规则治理审批意见与审批记录展示（#389）

> 记录 2026-12-28 门户对 #387 独立审批记录的消费增强；不改变后端审批状态机与契约。

- **BFF 客户端**：`approveRule` 支持可选 `comment`（≤500 字符，空白不提交）；新增 `listRuleReleaseApprovals` 调用 `GET /api/v1/rules:releases/{releaseId}/approvals`，并导出 `RuleReleaseApproval` 类型。
- **规则治理页**：待审批记录点击【审批】弹窗填写可选【审批意见（可选）】并确认；新增【审批记录】操作展示独立审批历史（审批决定/审批人/外部审批单号/审批意见/决定时间，倒序与加载/失败/空态），只读角色可查看记录但不可审批。
- **测试与文档**：同步中英文词典、前端默认 mock 与 Playwright fixtures；`RulesPage.test.tsx` 新增审批意见与审批记录用例，`m3-pages.spec.ts` 新增审批记录 axe 用例；同步 [user-manual.md](user-manual.md) V2.3 §4.6。
- **验证命令**：`pnpm test -- src/features/rules/RulesPage.test.tsx`、`make verify-strict`（含 i18n/lint/typecheck/单测/Playwright）PASS（PR #390）。

### 4.70 控制面幂等跨副本并发互斥（#393，G2-25）

> 记录 ADR-0016 第 10 项技术债落地；不改变既有幂等键语义、24h TTL 与 409/504 错误码口径。

- **迁移与仓储**：新增 `V27__api_idempotency_claim.sql`（同步 Helm 迁移副本，迁移基线 27/38；启用 RLS 租户/区域隔离与 `lease_until` 索引）；`IdempotencyStore` 增加 `claim`/`release`（默认无租约兼容内存实现），`PostgresIdempotencyStore` 实现原子抢锁、同键不同指纹冲突判定、过期租约回收与按指纹释放。
- **过滤器**：`IdempotencyFilter` 跨副本 busy 时在 5s 内轮询持久化结果并重放；摘要冲突返回 409 `CONFLICT_409`，超时返回 504 `TIMEOUT_504`；5xx/异常释放 claim 且不持久化结果。
- **测试**：`PostgresIdempotencyStoreIntegrationTest` 新增跨实例 claim 互斥/冲突/过期回收/旧指纹释放保护；`IdempotencyFilterPersistentStoreTest` 新增跨副本 busy 轮询重放与冲突用例。
- **文档**：同步 [ADR-0016](adr/0016-design-realization-deviations.md) V1.4 第 10 项与 [runbook.md](runbook.md) V3.4。
- **验证命令**：`mvn -q -Dtest=IdempotencyFilterPersistentStoreTest,PostgresIdempotencyStoreIntegrationTest test`、`make verify-strict`、`python3 scripts/check_docs.py`、`helm lint deploy/helm/*`、`python3 -m unittest scripts/release/test_helm.py` PASS（PR #394）。

### 4.71 v0.12.0 发布与制品校验归档（#397）

> 记录 2026-12-28 Release v0.12.0 发布审批、verify-release 校验与 digest 归档；M6 项目交付验收制品基线 v0.11.1 的历史结论不变。

- **Release v0.12.0**：[发布流水线 run 52283094202](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/52283094202) 全部作业成功（`release-please`、`release-meta`、`vulnerability-sla`、`approval`、`publish-chart`、4 镜像、`publish-frontend`、`finalize-release`）；`prod` Environment 审批人 `pinglife80`（approval 作业完成时间 2026-12-28 15:17:54 UTC / 23:17:54 CST）；Release [v0.12.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.12.0) 7 个资产齐全（`release-digests.txt`、4 份 SPDX-2.3 SBOM、Chart `tcgp-0.12.0.tgz`、前端包 `tcgp-frontend-v0.12.0.tar.gz`，tag `4278349`）；`make release-check TAG=v0.12.0` PASS（资产齐全、4 份 SBOM SPDX-2.3、Chart version/appVersion 0.12.0、前端包含 index.html、4 个镜像 digest 与 Release Notes 一致；`CHECK_IMAGES=1` 可选）。固定 digest：
  - `algorithm`: `ghcr.io/pinglife80/tcgp-algorithm@sha256:ccc5076d5a64155d2550c7d54bc59cafea2082a710c160e217790922314f5095`
  - `control-plane`: `ghcr.io/pinglife80/tcgp-control-plane@sha256:7b97efe1de59f52a5443ed85c650cd5c477f6616c96a3eb205c91641cb213a30`
  - `data-plane`: `ghcr.io/pinglife80/tcgp-data-plane@sha256:17fc15aa76d75cc8a7f8e480427bfbe71d8c9b83ac923ae8d86904db3ef453b9`
  - `frontend`: `ghcr.io/pinglife80/tcgp-frontend@sha256:a440a7238c618c885c463e00bb01529b2c775d39a937d89161ac371a37acea8b`
- **发布后基线**：post-release 代码基线 `main@af44b8d`（含 #388/#390/#392/#394/#396）；后续特性已进入 0.13.0 并完成发布（见 §4.72）。

### 4.72 v0.13.0 发布与制品校验归档（#399）

> 记录 2026-12-29 Release v0.13.0 发布审批、verify-release 校验与 digest 归档（包含 #387/#389/#393 等特性与 V27 迁移）；M6 项目交付验收制品基线 v0.11.1 的历史结论不变。

- **Release v0.13.0**：[发布流水线 run 52330985913](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/52330985913) 全部作业成功（`release-please`、`release-meta`、`vulnerability-sla`、`approval`、`publish-chart`、4 镜像、`publish-frontend`、`finalize-release`）；`prod` Environment 审批人 `pinglife80`（approval 作业完成时间 2026-12-28 16:00:24 UTC / 2026-12-29 00:00:24 CST）；Release [v0.13.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.13.0) 7 个资产齐全（`release-digests.txt`、4 份 SPDX-2.3 SBOM、Chart `tcgp-0.13.0.tgz`、前端包 `tcgp-frontend-v0.13.0.tar.gz`，tag `30787bc`）；`make release-check TAG=v0.13.0` PASS（资产齐全、4 份 SBOM SPDX-2.3、Chart version/appVersion 0.13.0、前端包含 index.html、4 个镜像 digest 与 Release Notes 一致；`CHECK_IMAGES=1` 可选）。固定 digest：
  - `algorithm`: `ghcr.io/pinglife80/tcgp-algorithm@sha256:8d2f84cc263d11c8f2d14c6cc6090c0700f6fe6dfb0465a4ab8a35a0158f6670`
  - `control-plane`: `ghcr.io/pinglife80/tcgp-control-plane@sha256:2601d8f0225f19aee9cabfdf8f16cb044f4dd6163cf318076aa434954b2ff401`
  - `data-plane`: `ghcr.io/pinglife80/tcgp-data-plane@sha256:1a6d0fbcdfba89f55df5102bfcf08a8dd78ec364b6e7c71449317704db55c7bf`
  - `frontend`: `ghcr.io/pinglife80/tcgp-frontend@sha256:27fea1f2d6510f2199c44d10e4afbecf6821e9dd6bc0bca64cd484f8cfa3ee01`
- **发布后基线**：post-release 代码基线 `main@30787bc`（含 #387/#389/#393/#395/#397）；后续项目内增强/技术债继续按持续轨道进入下一版本。

### 4.73 v0.13.1 发布与制品校验归档

> 记录 2026-12-29 Release v0.13.1 发布审批、verify-release 校验与 digest 归档（包含 #403/#404 控制面内部 mTLS 与数据面 API Key 认证修复）；M6 项目交付验收制品基线 v0.11.1 的历史结论不变。

- **Release v0.13.1**：[发布流水线 run 52441530235](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/52441530235) 全部作业成功（`release-please`、`release-meta`、`vulnerability-sla`、`approval`、`publish-chart`、4 镜像、`publish-frontend`、`finalize-release`）；`prod` Environment 审批人 `pinglife80`（approval 作业完成时间 2026-12-29 03:32:55 UTC / 2026-12-29 11:32:55 CST）；Release [v0.13.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.13.1) 7 个资产齐全（`release-digests.txt`、4 份 SPDX-2.3 SBOM、Chart `tcgp-0.13.1.tgz`、前端包 `tcgp-frontend-v0.13.1.tar.gz`，tag `65543db`）；`make release-check TAG=v0.13.1` PASS（资产齐全、4 份 SBOM SPDX-2.3、Chart version/appVersion 0.13.1、前端包含 index.html、4 个镜像 digest 与 Release Notes 一致；`CHECK_IMAGES=1` 可选）。固定 digest：
  - `algorithm`: `ghcr.io/pinglife80/tcgp-algorithm@sha256:5d8b40db5f511f1d8859c40028ff3482f4ab294bb036a4ceddc23989ee9fc026`
  - `control-plane`: `ghcr.io/pinglife80/tcgp-control-plane@sha256:3b98215d0b39d53c40bf96c6d9ede00882f6a991f5190d0a6c429e4e92385083`
  - `data-plane`: `ghcr.io/pinglife80/tcgp-data-plane@sha256:7f5583a083d4bc33f338036c1b41b52b4e2a8c774bf64ee69e77c0a1a3bde241`
  - `frontend`: `ghcr.io/pinglife80/tcgp-frontend@sha256:4d0521b28b99d6c9ee3b5678994b3071ed0cd6c0c75fc4d8edc4114d03716dc4`
- **发布后基线**：post-release 代码基线 `main@65543db`（含 #402 移交出处文档、#404 控制面内部 mTLS 与数据面 API Key 认证、release 0.13.1）；后续项目内增强/技术债继续按持续轨道进入下一版本。

### 4.74 项目文档全量复审与状态同步（2026-12-29）

> 以 `main@b9132dc`（应用代码 Release v0.13.1 `main@65543db`）为基准对仓库正式文档做语义级复审：修正现行文档与当前状态的漂移、重复记录与元数据，并补充 #403/#404 之后的部署边界；不改变任何历史验收结论、代码、契约、迁移与部署模板。

- **复审基线**：Release v0.13.1（run 52441530235，prod 审批 `pinglife80`，`make release-check TAG=v0.13.1` PASS）；迁移控制面 27 / 数据面 38；契约 26 OpenAPI/3 Proto/2 Event；开放 Issue 0（#269/#270/#271/#307/#319 于 2026-12-29 关闭并记录移交出处）。
- **P0 修订**：
  - `README.md` V1.6：当前实现/代码验证基线更新为 `main@b9132dc` / `main@65543db`（v0.13.1），补充 v0.11.2–v0.13.1 发布与 #403/#404 内部 mTLS/API Key、死信队列/样本抽取/规则发布提交人/审批意见/审批记录、双语词典约 2115 条；M5 结论更新为 75 条符合 / 6 条部分符合；移除 #307/#319 缺口跟踪与 #269/#270/#271 归属 M6 的过时表述；补充 D 形态 mTLS/API Key 与 E/A/B/C 边界。
  - `CONTRIBUTING.md` V1.2、`docs/playbook.md` V2.3、`规范/后端代码编写最佳实践规范.md` V1.2、`docs/design/system-design.md` §4.5：控制面技术栈由 Spring Boot 3.1 同步为实际 4.2.1（新增 `docs/adr/0018-backend-stack-spring-boot-4.md`，参照 ADR-0017 先例）。
  - `docs/runbook.md` V3.6：适用基线 playbook V2.3；§3.9 补充 E/A/B/C 内部 mTLS/API Key Secret 需经 `existingSecret`/`extraEnvFrom`/`extraVolumes` 注入及未装配时 401 边界；§7.1 API Key 运维口径更新为 D 已落地 mTLS+API Key、E/A/B/C 按 §3.9 注入。
  - `docs/user-manual.md` V2.4：适用基线同步 Release v0.13.x（v0.13.1）；补充规则发布【提交人】列与发布人≠审批人（422 SELF_APPROVAL_FORBIDDEN）提示，核对审批意见/审批记录/死信队列/样本抽取说明。
  - `docs/deployment-topologies.md` V1.3：状态口径更新为 M6 项目交付验收通过（2026-12-28）与现场移交边界；补充 D 形态内部 mTLS 8443 与 API Key Secret 清单；补充 E/A/B/C Helm 装配边界。
  - `docs/adr/README.md` V1.2、`规范/前端设计最佳实践规范.md` V1.3：去重重复修订行/表行并登记 ADR-0018。
- **P1 修订**：`docs/milestone-4-issues.md` V1.2、`docs/milestone-5-issues.md` V1.6、`docs/milestone-6-issues.md` V0.11 更新当前事实基线（M5 dev-done、M6 done、当前 v0.13.1）；`docs/m5-acceptance.md` V1.1 与 `docs/m5-traceability.md` V1.1 增加 2026-12-29 状态注记并修正"当前 24/38"为当时值/当前 27/38（验收结论不变）；`docs/m3-target-env-execution-pack.md` V1.8、`docs/m2-pilot-ingest-field-dictionary.md` V1.2、`docs/metrics.md` V1.1 同步基线与措辞；`docs/roadmap.md` V3.28 修正历史 HEAD 措辞并记录本复审；`AGENTS.md` V1.1、`docs/dev-verification-records.md` V1.9 同步适用基线。
- **遗留建议（未在本 PR 改代码/配置）**：
  1. Helm 形态 E/A/B/C 尚未内置内部 mTLS/API Key 的证书与 Secret 装配（#403 仅覆盖形态 D 生产 Compose），建议另立代码 Issue 补齐 Helm values/Secret 模板与预检断言；
  2. `control-plane/mvnw` Maven Wrapper 未入库，`Makefile` 已兼容 `mvn`/`./mvnw`，是否入库作为低优先级工程项评估；
  3. 历史冻结文档 `发布日期` 保留原值，现行文档统一更新为最近修订日期。
- **验证命令**：`python3 scripts/check_docs.py`、`python3 -m unittest scripts/test_check_docs.py`、`git diff --check`、`make verify-strict` 与过期表述扫描（结果见 PR 证据与 CI）。

### 4.75 Helm 形态 E/A/B/C 内部 mTLS/API Key 证书与 Secret 装配（#410）

> 记录 #403/#404 遗留的 Helm 内部 mTLS/API Key 装配缺口补齐（Issue #410）；不改变控制面/数据面业务逻辑、API 契约与 Compose D 既有实现。

- **Chart 装配**：`deploy/helm/tcgp/values.yaml` 新增 `internalMtls`（`enabled`/`port`/`existingSecret`/`mountPath`/`controlPlaneURL`）；`_helpers.tpl` 增加校验（仅 control-plane/data-plane 可启用、必须配置 Secret 与挂载路径、端口合法且不与业务端口冲突、数据面 `controlPlaneURL` 必须为 `https://`、生产 profile 必须启用 `internalMtls` 且禁止 `AUTH_API_KEY_REQUIRE_MTLS=false`）。
- **渲染**：控制面自动渲染 8443 容器/Service 端口 `internal-mtls`、`TCGP_SECURITY_INTERNAL_MTLS_*` 与 NetworkPolicy 同命名空间/`additionalFrom` 入站；数据面渲染 `CONTROL_PLANE_TLS_*`/`CONTROL_PLANE_API_KEY_FILE` 与 `AUTONOMY/RULE_SYNC/EMERGENCY_STOP/NODE_REGISTRY/AUDIT_ARCHIVE_CONTROL_PLANE_URL`；Secret 以 `defaultMode 0440` 仅投影本角色所需键（控制面 `tcgp-control-plane-internal-mtls` 3 键；数据面 `tcgp-data-plane-internal-mtls` 4 键）。
- **values/入口**：`center-control-plane.yaml` 与 `region-data-plane.yaml` 生产基线启用；`k3s-single-node-data-plane.yaml` 将 `internalMtls.controlPlaneURL` 设为 `https://tcgp-control-plane:8443`（形态 E 同命名空间）；A/B/C 跨集群由 `rollout-region.sh` 的 `INTERNAL_CONTROL_PLANE_URL` 与 Argo CD 区域模板占位 `__INTERNAL_CONTROL_PLANE_URL__` 显式注入，中心需放行区域网段 8443/TCP；`staging-*` 与 `m3-local-*` 显式关闭 `internalMtls` 保持本地测试身份模式。
- **预检与测试**：`preflight-production.sh`/`preflight-k3s-single.sh` 增加静态装配检查与目标集群 Secret 键名检查；`test_helm.py` 增加生产内部 mTLS 正向装配、反向校验（缺 URL/非 HTTPS/缺 Secret/关闭 internalMtls/角色不支持）、staging 关闭与 NetworkPolicy 8443 断言；`test_k3s_single.py` 增加 E 单集群装配与 Secret 键缺失用例；Argo CD 模板与发布脚本测试同步。验证命令：`helm lint deploy/helm/tcgp`、`python3 -m unittest scripts/release/test_helm.py scripts/release/test_k3s_single.py scripts/release/test_argocd.py scripts/release/test_m3_multi_region.py`、`CHECK_CLUSTER=0 bash scripts/release/preflight-production.sh`、`CHECK_CLUSTER=0 bash scripts/release/preflight-k3s-single.sh`、`make verify-strict`。
- **文档同步**：`docs/runbook.md` V3.7、`docs/deployment-topologies.md` V1.4、`README.md` V1.7、`deploy/helm/tcgp/values/README.md`、`deploy/argocd/README.md`、`docs/roadmap.md` V3.29。
- **`control-plane/mvnw` 入库评估结论**：建议作为独立低风险工程变更入库（不在本次安全装配 PR 混合）。实测在临时目录使用 `mvn -N org.apache.maven.plugins:maven-wrapper-plugin:3.3.2:wrapper -Dmaven=3.9.11 -Dtype=only-script` 可生成 `mvnw`、`mvnw.cmd`、`.mvn/wrapper/maven-wrapper.properties` 三个文本文件（无 jar，符合 `.gitignore` 忽略 `maven-wrapper.jar` 的现状），`./mvnw -v` 首次下载 Maven 3.9.11 到 `~/.m2/wrapper`（约 11 MiB）后正常运行；收益是与 playbook/CONTRIBUTING/CI 已预留的 `./mvnw` 分支一致并固定 Maven 3.9.11，代价是首次/CI 需下载发行包（离线环境需预置缓存）且系统 Maven 3.8.7 与 wrapper 插件 3.4.0 不兼容，需固定插件 3.3.2 与 `only-script`。当前保持现状（`Makefile`/CI 兼容 `mvn` 与 `./mvnw`），如采纳另立 Issue 实施并同步 CONTRIBUTING/playbook。

### 4.76 control-plane Maven Wrapper 入库与 CI wrapper 缓存（#413）

> 按 §4.75 评估结论将 control-plane Maven Wrapper 作为独立变更入库（Issue #413）；不修改 `pom.xml` 依赖、控制面业务代码与契约。

- **生成文件**：在 `control-plane/` 使用 `mvn -N org.apache.maven.plugins:maven-wrapper-plugin:3.3.2:wrapper -Dmaven=3.9.11 -Dtype=only-script` 生成 `mvnw`、`mvnw.cmd`、`.mvn/wrapper/maven-wrapper.properties`（`wrapperVersion=3.3.2`、`distributionType=only-script`、Maven 3.9.11；不生成 `maven-wrapper.jar`，符合 `.gitignore`）；`./mvnw -v` 首次下载 Maven 3.9.11 到 `~/.m2/wrapper` 后输出 `Apache Maven 3.9.11`。
- **CI 缓存结论**：`actions/setup-java@v6` 的 `cache: maven` 只缓存 `~/.m2/repository`（Maven 依赖），**不缓存** wrapper 下载到 `~/.m2/wrapper` 的 Maven 发行包。因此 `mvnw` 入库后 CI 不预置缓存也可运行（GitHub-hosted runner 可从 Maven Central 自动下载约 11 MiB），但两个 control Maven job（`verify` 与 `isolation-redaction`）每次运行都会重复下载并引入外部网络依赖；已在 `.github/workflows/ci.yml` 的两个 job 中增加 `actions/cache@v4` 缓存 `~/.m2/wrapper`（key 基于 `control-plane/.mvn/wrapper/maven-wrapper.properties` 的 hash，带 OS restore-keys），并统一改用 `./mvnw`；`setup-java` 的 `cache: maven` 保留用于依赖缓存。离线/自托管 runner 仍需预置 `~/.m2/wrapper` 或内网镜像。
- **CodeQL 适配**：`mvnw` 入库后 CodeQL Java `autobuild` 自动探测到 `control-plane/mvnw` 并在追踪环境下下载 Maven 发行包失败（`wget: Failed to fetch ...apache-maven-3.9.11-bin.zip`）；`.github/workflows/codeql.yml` 的 Java 语言改为 `actions/setup-java@v6`（Temurin 17 + `cache: maven`）+ 显式 `mvn -B -DskipTests package`，Go 仍使用 `autobuild`。
- **文档同步**：`CONTRIBUTING.md` V1.3、`docs/playbook.md` V2.4（P0.0/P0.6 wrapper 说明与重新生成命令）、`docs/adr/0018-backend-stack-spring-boot-4.md` V1.1、`docs/roadmap.md` V3.30。
- **验证命令**：`cd control-plane && ./mvnw -v`、`cd control-plane && ./mvnw -B verify`、`make verify-strict`、`python3 scripts/check_docs.py`、`git diff --check` 与 CI 全绿。

### 4.78 五形态 one-stop 部署即验证（2026-12-30）

> 按 Runbook V4.1 将 A/B/C/D/E 五形态部署收敛为“准备/预检 → 配置 → 部署 → 自动验证 → 访问摘要”，解决准备条件、参数解释、配置、部署、验证、访问分散且依赖人工清单的问题；不改变应用代码、契约、迁移、发布流水线与 prod 审批/digest 门禁。

- **参数元数据与 profile**：新增 `deploy/params/topology-params.json`（79 项参数：含义/适用形态角色模式/必填/默认/示例/格式/落点/敏感标记/缺失影响，及拓扑/角色必需 Secret 文件清单）与 `deploy/profiles/{D,E,K8S-CENTER,K8S-REGION}.env.example`（仅非敏感配置与 Secret 引用）；`--explain` 分组输出参数表，`--init-profile` 生成 0600 模板；校验覆盖 digest/UUID/HTTPS URL/JDBC/postgres DSN（拒绝内嵌口令）/域名（禁用 `example.com`）/CIDR（禁用 `0.0.0.0/0`）/bool/port/commit SHA，强制 `AUTH_OIDC_ENABLED=true`、`L3_KMS_PROVIDER=vault` 等生产约束。
- **统一入口 `scripts/release/tcgp-deploy.sh`（`tcgp_deploy.py`/`tcgp_deploy_lib.py`）**：支持 A/B/C/D/E 与 `preflight/configure/deploy/verify/access` 阶段、`--dry-run`、`--verify-only`、`--apply-secrets`；退出码 0/1/2。D 渲染三份 0600 env（`data-plane.env` 含 Secret 派生值不进入报告目录）并完成 postgres 等待→db-init→双迁移→应用启动；E 复用 `preflight-k3s-single.sh`/`install-k3s-single.sh`（新增 `*_EXTRA_VALUES_FILE` 与 `SKIP_PREFLIGHT` 兼容扩展）；A/B/C 默认 GitOps（渲染/应用 Argo CD Application 并等待 Synced/Healthy），`--mode helm` 按同源 values 部署；`preflight-production.sh` 增加 `PRECHECK_ROLE`、`REQUIRE_ARGOCD_CRD` 与 `*_EXTRA_VALUES_FILE` 兼容参数；`--apply-secrets` 通过临时 0700 文件与 `create --dry-run=client | apply -f -` 幂等注入 Secret/ConfigMap（D 直接使用 Secret 目录）。
- **统一验证 `scripts/release/verify-deployment.sh`（`verify_deployment.py`）**：输出 `PASS/FAIL/SKIP/MANUAL`、`verify-report.json`（schemaVersion/时间/拓扑角色/profileHash/digest/summary/checks/manualGates/boundary）与 `access.txt`；检查覆盖部署/迁移、健康端点、入口/TLS（不可达时 SKIP+MANUAL 命令）、内部 mTLS/API Key（不输出值）、Secret 键/规则 ConfigMap、生产禁止项与功能开关、GitOps Application 状态；认证依赖接口缺凭证时 MANUAL、提供只读凭证时通过 `curl --config` 执行且 token 不进入参数/日志/报告；手工验收项（备份恢复、容量/SLO、D/E 风险接受、A/B/C Go/No-Go、M6 现场验收）明确列为待办，不伪装 PASS。
- **文档同步**：`docs/runbook.md` V4.1（§2.4 形态准备矩阵、§3.2/§3.3/§3.7 配置模型与索引、§4 D/E/A/B/C 固定六段式、§4.5 自动检查 ID/MANUAL 映射、附录 C/D/E/F/G）、`README.md` V1.9、`docs/deployment-topologies.md` V1.6。
- **测试与边界**：新增 `scripts/release/test_tcgp_deploy.py`（10 项：`--explain`/`--init-profile`、校验失败无变更、D dry-run/完整流程/幂等/退出码/verify-only、E apply-secrets 全流程、A/B/C GitOps role=all 与 Helm 中心模式、E verify-only）与 `scripts/release/test_verify_deployment.py`（6 项：报告 schema/脱敏与只读凭证、TLS 不可达 SKIP 与坏状态 FAIL、缺 Secret 键/迁移 Job FAIL、access-only 零命令、profile 示例格式与 Runbook 参数同步）；桩 docker/kubectl/helm/curl + 临时目录，不依赖真实生产集群或 Docker daemon；既有 `test_k3s_single.py`/`test_compose_prod.py`/`test_helm.py`/`test_release_scripts.py` 全部回归通过。验证命令：`bash -n`、`python3 -m py_compile`、上述 unittest、`python3 scripts/check_docs.py`、`python3 -m unittest scripts/test_check_docs.py`、`helm lint deploy/helm/tcgp`、`make verify-strict`（CI 等价）。**边界**：桩测试与 dry-run 不等同目标环境验收。
