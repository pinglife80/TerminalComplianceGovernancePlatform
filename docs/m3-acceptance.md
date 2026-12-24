# M3 验收预检与目标环境专项移交报告（#254，开发态）

| 项 | 内容 |
|---|---|
| 里程碑 | M3：多区域与自治、名单高级能力、审计归档、报表、准入联动及门户运营页面补齐 |
| 报告性质 | **开发态验收预检与目标环境专项移交（非最终验收）**；不改变 M3 的 `active` 状态，不将开发态/替身/短时结果外推为生产验收通过 |
| 日期 | 2026-12-24（Asia/Shanghai） |
| 代码基线 | `main@5705f9a07e8c7504614f34f332c3e1f213134e23`（PR #260/#263 已合并，干净工作区 `worktree_dirty=0`，`worktree_hash=e3b0c44298fc1c14` 为空差异哈希）；M3-09 性能/混沌证据已按该基线重新运行并绑定（`hash_scope=code-paths`） |
| 预检结论 | 开发态功能、契约、迁移、前端与本地短时合成/混沌证据已聚合（M3-11 已完成；M3-01～M3-09/M3-12 开发态实现与验证落地）；**目标环境三项硬指标（真实 3 区域、1 万终端 24 小时稳态、72 小时断网现场演练）及真实主备切换/对象存储/现网 NAC/目标硬件容量未执行**，M3 退出条件未全部满足，保持 `active`，不宣称验收通过 |

## 1. 里程碑验收标准逐项预检

> 对应 [milestone-3-issues.md](milestone-3-issues.md) §1；正式验收条目保持未勾选，待目标环境证据补齐后由验收负责人签署。

| # | 验收标准 | 开发态证据 | 尚未完成的正式验收项 | 预检结论 |
|---|---|---|---|---|
| 1 | 3 个区域独立部署、中心 1 万终端满足 §10.3 门槛 | 多区域本地渲染/隔离/回滚基线（`scripts/release/m3-local-multi-region.sh`、`test_m3_multi_region.py`，runbook §3.2.1）；10,000 终端稳态 + 3 倍突发短时基线 [perf-m3-baseline.md](perf-m3-baseline.md) | 真实 3 区域集群/网络部署、配置差异与回滚现场执行、20 区域/200 万终端容量模型复核、目标硬件 1 万终端基线 | 开发态部分完成；目标环境待执行 |
| 2 | 区域断网自治 ≥72 小时、恢复 5 分钟内对账、连续 3 次失败升级告警 | `TestOfflineAutonomyDrill72Hours` 本地确定性 72h 演练；M3-09 区域断网混沌场景（自治 `OFFLINE`→恢复在线、无事件/结果丢失、补审批全部生效、双链校验）；新增运行态/离线缓冲文件持久化（`FileStateStore`、`NewFileOfflineBuffer`，重启保留离线计数/告警标记/冲突队列含已确认项与未补传事件）与差异导出全链路（数据面 `GET /api/v1/autonomy/diff` + 控制面 `GET .../autonomy/diff` + `/autonomy`「导出差异 CSV」+ `autonomy.diff.export` 审计），单测/控制面集成/前端单测与 Playwright 覆盖 | 真实 3 区域网络断开 ≥72 小时现场演练、恢复对账计时与问题记录、目标环境审计链/Outbox 跨域完整性 | 开发态部分完成（含状态持久化与差异导出）；72h 现场待执行 |
| 3 | 全量/增量/灰度/定时下发与自动暂停、灰度比例可配置 | `RolloutMode`/`canaryPercent`/生效窗口/`PAUSED` 自动暂停、V3 迁移、`RuleReleaseRolloutTest`、`contracts/openapi/rules.yaml`、前端 `/rules` | 目标环境跨区域真实灰度编排与外部告警通道联通 | 开发态完成；目标环境复验待执行 |
| 4 | 10 万条目名单布隆过滤、批量导入、自动拉黑/解封、跨域信封加密与生效窗口 | `internal/lists` 四类匹配/10 万布隆/CSV-JSON-XLSX 导入/作用域窗口/DEK 轮换/审计链、V12、`lists.yaml`、`/lists` 页面与测试；新增 PostgreSQL Store 与 V15 RLS 策略迁移（`POSTGRES_DSN` 时持久化名单/条目密文/区域封装 DEK/导入回执）、区域审计链接入（名单变更写入 `audit_record`，支持查询/哈希链校验/篡改检测）与 `LISTS_REGION_KEY_IDS` 区域 KEK 多映射配置（显式映射 > 默认 > regionId 回退，非法/重复 fail-closed，单测覆盖），PostgreSQL 集成测试（持久化重载、跨区域目标匹配、DEK 轮换、冲突与 RLS 42501 反例、区域审计链）与本地 Compose 持久化+审计链校验冒烟通过 | 目标环境 Vault/KMS 密钥域接入与真实多 KEK 轮换现场、真实跨域信封传输与目标环境跨域审计链联合验证 | 开发态持久化、审计链与多 KEK 映射配置已补齐；Vault/KMS 与真实跨域现场待目标环境 |
| 5 | 联邦查询下推仅返回聚合、明细不出域、越权/跨租户拒绝并审计 | `internal/federation` 只读 RLS 聚合下推、控制面区域查询路由与审计、超时/部分失败/403 测试、`federation.yaml`、`/federation` 页面；`TEST_POSTGRES_DSN` 下联邦 RLS 聚合（租户/区域隔离）、报表聚合、只读查询与审计归档 PostgreSQL 集成测试均 PASS | 目标环境独立 RLS 账号隔离、多区域容量与真实网络超时/故障验证 | 开发态部分完成；目标环境待执行 |
| 6 | 准入联动打通 802.1X/MAB/Portal、RADIUS CoA 与 DHCP 强制 | `internal/admission` 协议替身（802.1X/MAB/Portal、RFC 5176 CoA/Disconnect、DHCPv4 强制/FORCERENEW）、隔离 VLAN 与回读、编排补偿/审计告警、`admission.yaml`、控制面准入 BFF、runbook §4.9；新增 V18 `admission_state` 准入状态持久化（会话/事件幂等/DHCP 模拟租约与阻断/预快照，RLS 按租户/区域隔离；重启后会话、VLAN、阻断恢复与 eventId 幂等保持），`TestAdmissionStatePersistsAcrossRestart`、PG 集成 `TestPostgresStateStorePersistsAndIsolates` 与 Compose 重启冒烟通过 | 真实现网 RADIUS/DHCP/802.1X/NAC 地址与账号对接、认证源建设、变更窗口现场回读/回滚验证 | 开发态部分完成（含状态持久化）；现网对接待执行 |
| 7 | 审计在线热数据 180 天 + WORM 默认 3 年、根哈希锚定/校验、失败有界缓冲与告警、导出受控 | `internal/auditarchive` 冷热分层、文件系统 WORM 替身、归档校验、每日根哈希锚定、有界缓冲与 `AUDIT_ARCHIVE_FAILED`、控制面锚点连续性与归档 BFF、审计导出水印/HMAC 签名/审批+用途、V13/V4、M3-09 WORM 故障混沌场景；新增到期删除审批与删除证明（V16：`audit:archive:delete` 仅 ADMIN、`approvalId`/`purpose` 必填、WORM 删除证明对象含归档哈希清单/热删除检查点/锚点快照、热链检查点续验与归档校验覆盖已删除对象、`GET /api/v1/audit:deletion-proofs`，单测与 PG 集成测试通过）；门户 `/audit` 已接入归档校验/归档清单/区域根哈希锚点连续性/删除证明列表、立即归档（仅 ADMIN）、到期删除审批表单（仅 ADMIN）与带审批编号/用途的审计导出表单（展示水印/签名/链域根哈希/导出记录预览），前端单测与 Playwright states/axe 通过 | 目标对象存储/WORM 桶（S3 Object Lock 等）接入、真实审批流系统对接、跨境/留存现场验证、真实多区域锚点演练 | 开发态部分完成（本地删除审批/删除证明与门户归档导出已落地）；真实 WORM 桶与生产审批待执行 |
| 8 | 报表与订阅（租户/区域/规则维度、口径一致、权限分页时区脱敏、失败重试审计） | 数据面只读 RLS `GET /api/v1/reports/compliance` 与 V14 规则维度、控制面报表 BFF/同租户区域对比聚合快照/导出水印签名/订阅定时投递与指数退避重试/耗尽告警审计、V5、`reports.yaml`、前端 `/reports` 页面与 axe/Playwright 回归；新增 UC-05 独立误报标记闭环（V17 `false_positive_review`/`rule_sample`/`improvement_item` + `compliance_result` 独立误报字段、数据面 `false-positives`/`false-positive-samples`/`improvement-items` API、名单误命中动态解封并记原因、区域审计链 `false_positive.marked`、控制面 `false_positive:read/write` BFF 与审计、`contracts/openapi/false-positives.yaml`、前端 `/compliance-results` 标记弹窗与复核/样例/改进项列表、报表误报率改为「标记误报的 FAIL 数 / FAIL 总数」口径，单测/PG 集成/控制面集成/前端测试通过） | 目标通知渠道（邮件/IM/Webhook 签名回调）、大数据量/长周期离线预聚合与容量验证、生产签名密钥轮换、真实 IdP/生产环境现场联调 | 开发态部分完成（含独立误报闭环）；生产渠道/容量待执行 |
| 9 | 1 万终端稳态、3 倍突发、24 小时稳定性、故障注入与混沌达到 §10.3/§12/NFR | M3-09 短时基线 PASS（`main@5705f9a`，run `20261224143211-1745389`；10,000 终端稳态 600s + 3 倍突发 60s，13,000/13,000 事件零丢失，检测 P95 5487.63ms/P99 8347.256ms、处置 P95 395.02ms、成功率 1.0000、突发后排空 9367ms）；四类混沌场景 PASS（run `20261224144438-1881397`：区域断网、Kafka 不可用、PostgreSQL 重启恢复、本地 WORM 故障） | 目标环境 24 小时稳态（或更长）稳定性演练；真实主备数据库自动切换、K8s 网络隔离/Chaos Mesh、真实对象存储/WORM 故障、目标硬件/网络资源基线与 10 分钟积压消化目标环境复测 | 开发态短时/替身完成；**24h 与目标环境硬指标未执行** |
| 10 | 功能 P0 清零、无未处理高危漏洞、审计与文档齐备、完成验收报告与复盘 | 本次预检命令矩阵（§2）通过；文档/迁移/契约/Helm/前端/Go/Java/算法门禁证据齐备；本报告与改进项见 §5 | 最终 P0/安全扫描与发布制品门禁结论（镜像 Trivy 高/危门禁在发布工作流，未执行新发布）；目标环境验收正式签署；正式复盘会议与改进 Issue 建单确认 | 开发态预检完成；正式验收与复盘未完成 |
| 11 | R1/M3 门户页面补齐（审批、告警、OIDC 登录/会话、策略/名单/联邦/报表/用户权限） | M3-11 已完成（`/actions`、`/alerts`、OIDC 登录/会话/刷新/登出，CSRF 与权限/脱敏/axe 回归）；M3-12 已交付 `/rules`、`/lists`、`/federation`、`/autonomy`、`/reports` 页面与控制面 BFF；2026-12-24 新增用户与权限管理只读页 `/access` 与 `GET /api/v1/auth/access`（`access:read` 仅 ADMIN，IdP 组映射模式展示角色-权限矩阵与 OIDC 组映射，不提供用户 CRUD/口令存储；单测/Playwright states+axe/控制面集成与本地 Compose 冒烟通过）；`/audit` 页面补齐审计归档、区域根哈希锚点连续性、删除证明与导出面板（权限/审批编号/用途/幂等/CSRF 与 axe 回归）；`/autonomy` 页面补齐差异 CSV 导出与审计提示 | 采用 IdP 组映射替代方案的正式评审豁免记录与后续用户管理 CRUD API（如需要）待 M3 收口/M4 确认；目标环境 OIDC IdP 现场联调 | 开发态已交付（IdP 只读映射与审计归档导出面板）；正式豁免/现场联调待确认 |

## 2. 当前基线命令矩阵与证据（开发态）

| 命令 | 结果 | 证据与边界 |
|---|---|---|
| `make verify-strict` | PASS | 2026-12-24 在干净 `main@5705f9a` 复跑 PASS；契约 strict（15 OpenAPI / 3 Proto / 2 Event）、前端 `pnpm lint/typecheck/test/build`（94 tests；`setupTests.ts` 以 `vi.dynamicImportSettled` + 多轮宏任务等待消除 React 19 Scheduler teardown 竞态）、控制面 `mvn -B verify`（300 tests，含 JaCoCo）、数据面 `go vet ./... && go test -race ./... && go build ./...`（含名单 PostgreSQL Store、审计归档删除证明、独立误报闭环、准入状态持久化、自治运行态/离线缓冲持久化与差异导出、Syslog UDP 解耦队列/回归测试；未设置 `TEST_POSTGRES_DSN` 时 PG 集成测试自动跳过）、算法 `ruff/pytest` |
| `python3 scripts/check_docs.py` | PASS | 规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步与版本连续性 |
| `python3 scripts/contract_check.py --strict` | PASS | 15 OpenAPI / 3 Proto / 2 Event（含 `admission.yaml`、`reports.yaml`、`autonomy.yaml`、`false-positives.yaml` 等 M3 契约） |
| `helm lint deploy/helm/*` | PASS | 1 chart，0 failed |
| `bash scripts/release/test-migrations.sh` | PASS | 控制面/数据面空库与重复迁移各两次，迁移数保持 5/18（含 V15 名单持久化 RLS 策略、V16 审计到期删除证明、V17 独立误报标记/样例库/改进项、V18 准入状态持久化），角色表隔离 |
| `TEST_POSTGRES_DSN=... go test -race -count=1 -run 'TestPostgresStoreLifecycleAndRLSIsolation\|TestPostgresAuditLogPersistsRegionalChain' -v ./internal/lists/...` | PASS | 临时 PostgreSQL 16（`tcgp_migrate` 非超级用户且 `NOBYPASSRLS`，FORCE RLS）；验证名单/条目密文/区域封装 DEK/导入回执持久化与重载、跨区域目标匹配与非目标 403/404、DEK 轮换后旧条目可读、到期回收、冲突语义、跨租户不可见、原始 SQL 仅见会话租户/区域且跨区域写入被 RLS 42501 拒绝；名单变更审计写入区域 `audit_record` 链、详情不含明文、`Verify` 通过且篡改可检测、跨租户不可见 |
| `TEST_POSTGRES_DSN=... go test -race -count=1 ./internal/federation/... ./internal/reporting/... ./internal/query/... ./internal/auditarchive/... ./internal/falsepositive/... ./internal/admission/...` | PASS | 同一临时 PostgreSQL 16（`tcgp_migrate` 非超级用户且 `NOBYPASSRLS`，FORCE RLS）；联邦 RLS 聚合租户/区域隔离、报表指标与规则维度聚合（误报率新口径）、只读查询租户隔离、归档索引/锚点/删除审批与删除证明（V16 热删除检查点续验与归档删除证明）、独立误报标记闭环（V17 复核/样例/改进项/区域审计链/RLS 隔离）、准入状态持久化与重启恢复（V18 跨租户不可见与无上下文查询被 RLS 拒绝）全部通过 |
| `go test -race -count=1 ./internal/lists/... ./internal/config/...` | PASS | 含 `TestParseRegionKeyIDs`（区域 UUID/keyId 字符长度/重复 fail-closed）、`TestServiceRegionKeyMappingAndFallback`（显式映射→默认 KEK→regionId 回退及跨区域匹配）与 `TestLoadListsRegionKeyIDs` |
| 本地 Compose 名单持久化与审计链冒烟（`127.0.0.1:18081`） | PASS | 应用 V15 重建数据面后日志 `lists endpoints enabled (PostgreSQL store + region audit chain; V12/V15 migrations)`；创建名单与 `entries:batch`（version 2）→ `docker restart tcgp-dev-data-plane-1` → `GET /api/v1/lists/{id}` 与 `/entries` 仍返回同一名单与 1 条 ACTIVE 条目；`audit_record` 出现 `list.created`/`list.entries.batch` 记录且 `GET /api/v1/audit-records:verify` 返回 `valid=true`（`length=10`，`problems=[]`；清理冒烟名单数据，保留 append-only 审计链） |
| 本地 Compose 控制面 BFF 名单真实链路冒烟（`127.0.0.1:18080` → 数据面 `18081`） | PASS | 带 `Idempotency-Key` 经 BFF `POST /api/v1/lists` → `entries:batch`（version 2）→ `entries:import`（创建 1、失败 1：第 3 行「条目已存在（CREATE 模式）」，`listVersion=3`）→ `GET /api/v1/lists/{id}`（version 3）；数据面 `audit_record` 追加 `list.created`/`list.entries.batch`/`list.entries.import` 且 `/api/v1/audit-records:verify` 返回 `valid=true`（`length=13`，`problems=[]`；清理冒烟名单并保留审计链） |
| 本地 Compose M3-07/M3-08 冒烟（`127.0.0.1:18080` → 数据面 `18081`） | PASS | 重建后迁移至 V16/V17，数据面日志 `audit-archive endpoints enabled` 与 `false positive review endpoints enabled`；BFF `POST /api/v1/false-positives` 标记 FAIL 结果生成复核 `fp-78b7390afa05fe2b`/样例 `smp-38cb4f62a591098b`/改进项 `imp-97e618adbdd73088`，`GET` 复核/样例/改进项与检测结果 `falsePositive=true` 回读一致；名单误命中解封冒烟（创建名单与条目→带 `listId`/`entryId` 标记误报）返回 `listUnblocked=true`、`listUnblockCount=1`，名单条目状态 `DISABLED` 且原因含复核 ID；报表 `falsePositiveRate=0.6667`（2/3 FAIL，`metricDefinitions` 为新独立标记口径）；`POST /api/v1/audit:archives:delete`（ADMIN，`approvalId`/`purpose`）返回 200 `executed=false`（无到期内容）且 `GET /api/v1/audit:deletion-proofs` 200；`GET /api/v1/audit:verify` 控制面链 `valid=true length=5`、区域链 `valid=true length=18` |
| 本地 Compose M3-06 准入持久化冒烟（`127.0.0.1:18080` → 数据面 `18081`） | PASS | 应用 V18 重建数据面后 `POST /api/v1/admission/events`（MAB，`smoke-persist-evt-1`）返回 `accepted=true session.state=AUTHORIZED vlan=100`；`docker restart tcgp-dev-data-plane-1` 后 `GET /api/v1/admission/sessions/{deviceIdHash}` 仍返回同一 `sessionId`/`AUTHORIZED`/`vlan=100`，重放同 `eventId` 返回 `replayed=true`（幂等结果跨重启保持） |
| `go test -race -count=1 ./internal/ingest/syslog/...` | PASS | 含新增突发队列回归测试 |
| `cd frontend && pnpm test:e2e:states` | PASS | 72 passed；含 M3-12 `/lists`、`/federation`、`/autonomy`（含差异 CSV 导出）、`/reports`、`/access` 与 `/audit` 归档/锚点/删除证明/审批导出面板的 states/axe/OIDC 角色与 CSRF/幂等回归 |
| `go test -race -count=1 ./internal/autonomy/...` 与 `mvn -B -Dtest='RegionAutonomyControllerIntegrationTest,DataPlaneClientTest' test` | PASS | 覆盖 72h 确定性断网演练、运行态跨重启持久化（离线计数/告警只触发一次/冲突含已确认项不重复入队）、文件离线缓冲持久化、差异 CSV 导出（data-plane 角色与审计、控制面 `rule:read`/跨区域 403/DENY/审计与 `text/csv` 响应） |
| 本地 Compose 冒烟（`127.0.0.1:18080`） | PASS | 重建 control-plane/frontend 后 `GET /api/v1/auth/access`：ADMIN 返回 200（`access:read`、4 角色矩阵、4 组映射、`Cache-Control: no-store`），OPERATOR 返回 403 `AUTHZ_403`；`frontend` 根路径 200 |
| `M3_PERF_ARTIFACT_DIR="$PWD/.artifacts/perf-m3" bash scripts/release/perf-m3-baseline.sh` | PASS | 干净基线 `main@5705f9a07e8c7504614f34f332c3e1f213134e23`（`worktree_dirty=0 worktree_hash=e3b0c44298fc1c14`，`hash_scope=code-paths`），run `20261224143211-1745389`；实测与边界见 [perf-m3-baseline.md](perf-m3-baseline.md) |
| `CHAOS_M3_ARTIFACT_DIR="$PWD/.artifacts/chaos-m3" bash scripts/release/chaos-m3-drill.sh` | PASS | 基线同上（`main@5705f9a`，`worktree_dirty=0 worktree_hash=e3b0c44298fc1c14`），run `20261224144438-1881397`；四类场景均 PASS，摘要 `.artifacts/chaos-m3/chaos-summary-20261224144438-1881397.json`，日志 `chaos-20261224144438-1881397.log` |
| 发布相关 `make release-check TAG=...` / 镜像 Trivy 扫描 | 未执行（无本次发布请求） | 发布工作流保持 Trivy 高/危门禁；正式发布/验收前必须执行并附结果 |

M3-09 混沌演练四类场景结论（`main@5705f9a`，run `20261224144438-1881397`）：区域断网/中心不可达（数据面本地采集/检测不丢事件、自治 `OFFLINE`→恢复在线、双链校验通过）；Kafka 不可用（Outbox 积压→恢复排空、全部生效）；PostgreSQL 故障与连接恢复（容器保持运行、控制面降级、恢复后控制面数据库读写恢复且既有数据完整、新事件处理成功）；对象存储本地 WORM 故障（归档失败返回非 200、`pending.json` 缓冲与 `AUDIT_ARCHIVE_FAILED` 告警、恢复后重试成功且归档/双链校验通过）。每次运行重建 WORM/缓冲目录，避免跨轮遗留不可变锚点或待补写任务污染证据。

## 3. M3-09 性能与混沌结论摘要

- 性能短时基线 PASS（详见 [perf-m3-baseline.md](perf-m3-baseline.md)）：干净基线 `main@5705f9a`，10,000 合成终端、Syslog 5,000 + HTTP Pull 5,000、稳态 16.667 EPS/600s + 3 倍突发 50 EPS/60s，run `20261224143211-1745389`；13,000 条事件与结果零丢失，10,000 条唯一处置动作全部 `EFFECTIVE` 且终态审计齐备，成功率 1.0000、端到端失败率 0、死信/告警 0、Syslog 队列丢弃 0（峰值 171/4096）、Outbox 最终积压 0 且突发后排空 9367ms；检测 P95 5487.63ms/P99 8347.256ms，突发阶段 P95 8293.738ms/P99 8786.052ms（满足 NFR-PERF-01，突发余量约 1.7s，需目标硬件复验）。
- 过程中整改（未降低门槛）：修正合成负载突发仅覆盖单一入口的问题；M3 覆盖层延长审批 TTL/有效窗口避免长稳态处置到期；Syslog UDP 读取与同步处理解耦（4 MiB 缓冲 + 4096 有界队列 + 回归测试）修复 60 秒 50 EPS 突发下内核接收队列溢出（修复前实测 `RcvbufErrors=16`）；补充 Syslog 队列指标/限频压力告警、控制面归档长超时客户端与连接池 `validation-timeout`；性能与混沌脚本哈希收敛为 `hash_scope=code-paths`，使两者绑定同一代码工作区快照。
- 混沌演练 PASS（详见 `tests/chaos/README.md` 与 `.artifacts/chaos-m3/`）：覆盖区域断网、Kafka 不可用、PostgreSQL 重启/连接恢复、对象存储本地 WORM 故障，run `20261224144438-1881397`，结论与恢复证据绑定 `main@5705f9a` 干净基线/环境边界。
- 边界：单机 8 vCPU/30 GiB Compose、模拟厂商适配器、合成终端、本地 WORM 目录与 PostgreSQL 重启替身；不替代 24h 稳态、真实主备切换、K8s 网络隔离、真实对象存储/WORM、现网 NAC 与 50,000 EPS（R3/M4，不在 M3 范围）。性能与混沌证据已绑定已合入的 `main@5705f9a` 干净基线；目标环境专项按 §4 与 [m3-target-env-execution-pack.md](m3-target-env-execution-pack.md) 执行后重新绑定目标环境证据。

## 4. 目标环境专项待执行清单（M3-10/M4-08）

> 逐项可执行步骤、命令入口、证据目录模板、实现缺口提示与回滚要求见 [M3 目标环境收尾执行包](m3-target-env-execution-pack.md)；本表保留专项级摘要与状态。

| 专项 | 前置输入/环境 | 执行方式与命令基线 | 通过标准 | 当前状态 |
|---|---|---|---|---|
| 真实 3 区域部署与容量 | 3 区域集群/命名空间、网络连通、配额、变更窗口 | 以 [runbook.md](runbook.md) §3.2.1 与 `deploy/helm/tcgp/values/m3-local-*.yaml` 为基线落地目标环境 Values，执行部署/重部署幂等/回滚与路由隔离验证 | 3 区域独立部署、路由/鉴权/隔离/回滚证据完整，容量/存储/连接池/带宽余量满足 §10.3 | 待目标环境 |
| 10,000 终端 24 小时稳定性 | 目标环境主链硬件/网络、合成/脱敏数据口径与窗口 | 基于 `scripts/release/perf-m3-baseline.sh` 与 `tests/e2e/m3_load.py` 增加稳态周期（`M3_SOAK_CYCLES`）覆盖 24 小时并绑定目标 SHA/环境产物，保留逐阶段与资源曲线 | 检测/处置/API 时延、失败率、无丢失、Outbox 排空 ≤10 分钟全部达标且无持续资源泄漏/退化 | 待目标环境窗口 |
| 断网 72 小时现场演练 | 真实区域断网/网络策略窗口与回滚方案 | 目标环境实际断开中心链路 ≥72h，记录区域自治、审计链/Outbox、恢复对账耗时与告警升级 | 72h 自治可用、恢复 ≤5 分钟内对账、连续 3 次失败升级告警、证据入库 | 待目标环境窗口（本地仅确定性单测与短时混沌） |
| 真实主备数据库切换 | 目标数据库高可用拓扑、切换演练窗口 | 主备切换演练并观测 RPO/RTO、连接池恢复、业务降级与恢复 | 满足 NFR 目标且数据完整；开发态 PostgreSQL 重启替身不等价 | 待目标环境 |
| K8s 网络隔离/Chaos Mesh | 目标 K8s 与网络插件/工具准入 | 使用网络策略/Chaos Mesh 注入 Pod/网络分区与依赖故障，对照 M3-09 四场景断言 | 无消息丢失、恢复后对账/处置/审计证据完整 | 待目标环境 |
| 真实对象存储/WORM | 存储桶、Object Lock/保留策略、凭证（Secret） | 接入 WORM 桶并执行归档/校验/锚定/删除审批与恢复演练 | 保留 1/3 年可配、校验/锚定连续、不可篡改与删除审批证明完整 | 待目标环境 |
| 现网 NAC/RADIUS/DHCP/802.1X | 实验网段、账号（Secret）、变更窗口与回滚方案 | 以 `internal/admission` 协议模拟器验收结果为基线完成真实设备联调与回读/补偿 | 准入事件、CoA/Disconnect、DHCP 强制与隔离 VLAN 恢复回读通过且审计完整 | 待目标环境 |
| 安全与发布门禁 | 目标制品 SHA、Trivy/发布工作流、依赖审计 | 执行 `make release-check TAG=...`、镜像扫描与发布审批；记录 run URL/审批人/时间 | 无未处理高/危漏洞；SBOM/签名/digest 与审批证据齐备 | 待正式发布/验收执行 |
| 用户/权限管理页面 | 控制面用户与权限 API 或 IdP 组映射豁免评审结论 | 补后端 API/页面并完成权限/脱敏/axe/Playwright 回归；或记录正式豁免 | 满足 M3-12 与 FR-POR-01；不得以页面占位替代 | 待决策/评审 |

### 4.1 收尾检查清单（#254 收口用，待目标环境/外部资源逐项勾选）

> 本清单把 §4 的待执行专项与 §6 的 M4 冻结输入拆为可勾选关闭项；每项关闭需附目标环境证据路径/链接、负责人、执行日期与通过结论，未勾选项不得在 M3 验收报告中计为完成。清单为开发态预检交付物，不代替外部 Issue 跟踪。

**目标环境验收项**

- [ ] 真实 3 区域独立部署、路由/鉴权/隔离与重部署幂等/回滚（owner：待指派；证据：部署日志、隔离 403 反例、回滚记录）
- [ ] 10,000 终端 24 小时稳态：`M3_SOAK_CYCLES=... M3_PERF_ARTIFACT_DIR=... bash scripts/release/perf-m3-baseline.sh`（证据：绑定目标 SHA/环境边界的报告、阶段统计与资源曲线）
- [ ] 区域断网 ≥72 小时现场演练与恢复后 ≤5 分钟对账、连续 3 次失败升级告警（证据：演练记录与告警时间线）
- [ ] 真实主备数据库自动切换与连接池/超时恢复、RPO/RTO 观测（证据：切换记录、数据完整性与恢复耗时）
- [ ] 目标 K8s 网络隔离/Chaos Mesh 注入对照 M3-09 四场景（证据：注入记录与断言输出）
- [ ] 真实对象存储/WORM 桶（Object Lock/保留策略）接入、归档/校验/锚定、到期删除审批与删除证明（证据：桶配置、校验输出、审批与哈希清单）
- [ ] 现网 NAC/RADIUS/DHCP/802.1X 地址与账号联调、CoA/Disconnect/DHCP 强制与隔离 VLAN 回读/回滚（证据：现场记录与审计链）
- [ ] 目标环境 Vault/KMS 与名单多 KEK 密钥域接入及轮换演练（`LISTS_REGION_KEY_IDS` 映射经现场验证）
- [ ] OIDC 企业 IdP 现场联调、IdP 组映射替代方案正式豁免评审记录（ADR/Issue 链接）与 MFA/会话策略确认
- [ ] 安全与发布门禁：`make release-check TAG=...`、镜像 Trivy 高/危门禁、SBOM/签名/digest 与发布审批记录（证据：run URL/审批人/时间）

**M4 启动前冻结输入**

- [ ] M3 正式验收报告签署、目标环境原始证据归档、复盘会议纪要与改进 Issue 建单确认
- [ ] M4 支持矩阵、容量目标（10 万终端 / 50,000 EPS）与目标硬件/网络口径确认
- [ ] M4-08 输入清单（企业 IdP/KMS/APM、HA/备份恢复、SLO、单区域试点上线 Go/No-Go 窗口）确认
- [ ] M4-01～M4-08 详细 Issue 拆分、owner、验收命令与外部依赖确认，`milestone-4-issues.md` 升级为可执行规划稿

## 5. 复盘与改进项（1–3 条）

> 以下为建议改进项，待正式验收复盘时确认并建立/关联 Issue（本次不代替维护者创建外部 Issue）。

1. **Syslog UDP 突发可靠性（已整改，持续跟踪目标硬件参数）**：M3-09 60 秒 50 EPS 突发暴露同步处理偶尔阻塞导致内核接收队列溢出。已解耦读取与处理并加入有界队列/读取缓冲与并发回归测试；2026-12-24 进一步在 `GET /api/v1/ingest/stats` 暴露 `syslog_enqueued/processed/dropped/queue_depth/queue_peak/queue_capacity`，队列深度 ≥ 容量 3/4 时按 5 秒限频触发 `SYSLOG_QUEUE_PRESSURE` 告警（不含原始报文），并通过采集/统计单测回归；目标硬件压测需复核队列容量与告警阈值。
2. **数据库恢复后控制面连接池与嵌套超时（已整改，目标环境复验）**：PostgreSQL 重启后控制面连接池恢复存在瞬时窗口，且控制面调用数据面（3s）与数据面回报控制面（3s）嵌套超时相等，可能在上报锚点恢复时产生 504/503 竞态。2026-12-24 已整改：控制面归档运行/校验改用独立长超时客户端（`app.data-plane.long-read-timeout-ms`，默认 30s），连接池增加 `validation-timeout: 1000ms`（< connection-timeout 3000ms）限制坏连接校验阻塞；演练保留控制面数据库读写恢复断言并清理跨轮 WORM/缓冲状态；目标环境仍需验证真实主备切换/连接池恢复参数并纳入运行手册值守项。
3. **收尾前置项与范围冻结**：用户/权限管理页面已以 IdP 组映射只读模式交付（`/access` 与 `GET /api/v1/auth/access`，无用户 CRUD/口令存储），正式豁免评审记录与后续 CRUD API 需求仍待确认；目标通知渠道、真实对象存储/WORM 删除审批、现网 NAC 联调与目标环境 24h/72h 窗口均需明确 owner/输入/时间窗并在验收前逐项关闭；避免将进程内 Store、本地 WORM 替身或短时本地基线误写为生产完成。收尾检查清单与 M4 启动前冻结输入已建立于本文 §4.1（外部 owner、输入与环境窗口仍待确认后逐项勾选）。

## 6. 向 M4 详细规划冻结的输入

- **容量输入**：本地 8 vCPU 单机 10,000 终端稳态 + 3 倍突发短时基线中，Kafka（约 2.30 核/635 MiB）与 PostgreSQL（约 1.71 核/206 MiB）为主要资源消耗，突发检测 P95 余量约 2.6s；M4 10 万终端与目标环境容量模型需在目标硬件压测校正，不直接线性外推。
- **可靠性与演练输入**：M3-09 四类混沌场景与 Syslog 突发整改已形成可重复脚本/断言；目标环境需补齐真实主备切换、K8s 网络隔离、真实 WORM 与 24h/72h 窗口。
- **产品与运营输入**：报表通知渠道、生产环境误报闭环外部系统对接（样例库/改进项工单同步）、用户/权限管理 API 或 IdP 豁免、门户品牌/国际化/实时推送等归 M4 规划；M3 不再扩张范围。
- **安全与发布输入**：发布工作流 Trivy 高/危门禁与 SBOM/签名流程保持；M4 规划前需在正式制品上留存扫描与审批证据。
- **默认约束**：性能/安全/数据主权门槛不因开发态结果降低；任何豁免须正式评审并记录 ADR/Issue。

## 7. 文档与残余风险

- 已同步文档：[milestone-3-issues.md](milestone-3-issues.md)、[roadmap.md](roadmap.md)、[runbook.md](runbook.md) §3.6.1、[perf-m3-baseline.md](perf-m3-baseline.md)、[m3-target-env-execution-pack.md](m3-target-env-execution-pack.md)、[tests/chaos/README.md](../tests/chaos/README.md)、`README.md`（开发态状态与证据入口）。
- 残余风险：目标环境三项硬指标未验证（当前 No-Go 正式验收）；M3 开发态代码已合入 `main@5705f9a`，性能/混沌证据已按干净基线重跑绑定，正式验收冻结前仍需绑定正式发布 SHA/制品 digest 与目标环境原始证据；PostgreSQL 高频切换下的连接池恢复与嵌套超时尚需目标环境验证；50,000 EPS 与 10 万终端明确不在 M3 范围。
- 文档/证据缺口：正式 M3 验收签署、目标环境演练原始记录与复盘会议纪要待收尾专项补齐；本报告仅作为开发态预检与移交输入，不构成 M3 验收通过声明。
