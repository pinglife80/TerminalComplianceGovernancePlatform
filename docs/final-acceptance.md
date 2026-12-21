# M1 最终全量验收记录（#154）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M1-ACC-001 |
| 记录日期 | 2026-12-22（Asia/Shanghai） |
| 代码验证基线 | `86a53e6a65c281cda054af6b2a36f9bbd6a1273f`（`final/154-acceptance` 分支，含 PR #156～#168 全部整改与 #143 场景投递顺序修复） |
| 最终合并与复核 | `main@72b5d0d5796fdb3336113148c9af70a2b0f3a2ce`（PR #156～#168 按堆叠顺序 squash 合并）；main CI run [50894355706](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50894355706) attempt 2 全绿（attempt 1 `e2e-mainline` 因 Maven Central 返回 HTTP 429 失败，重跑通过） |
| 报告提交 | 本文件所在 docs-only 提交（不改变可执行代码；代码基线已冻结为 `main@72b5d0d`，文档补充提交与冻结说明见 #154 评论） |
| 环境 | Linux 6.8.0 x86_64，8 vCPU，30 GiB 内存；Docker Engine 29.4.1；Go 1.22.2 / 1.26 工具链；Python 3.11/3.12；Helm 本地 CLI |
| 验收口径 | 系统设计 §14.1 R1“单区域 2,000 终端验收通过”、NFR-PERF-01/02/04、覆盖率 ≥70%；复验 Checklist 要求当前 SHA、可重复命令与原始证据 |

## 1. 最终命令矩阵（基线 `86a53e6`）

| 命令 | 结果 | 原始证据 |
|---|---|---|
| `make verify-strict` | PASS：前端 26 tests + build；控制面 175 tests + JaCoCo ≥70% check；数据面 `go vet`/`go test -race`/`go build` 全部通过；算法 15 tests、覆盖率 98.39%；契约校验通过 | `.artifacts/final/verify-strict.log` |
| `make contract-check STRICT=1` | PASS：7 OpenAPI / 3 Proto / 2 Event，strict 模式 | `.artifacts/final/contract-check.log` |
| `bash scripts/release/test-migrations.sh` | PASS：控制面/数据面空库与重复迁移各两次，迁移数保持 2/8，角色表隔离通过 | `.artifacts/final/test-migrations.log` |
| `python3 scripts/release/test_helm.py` | PASS：18 tests OK（生产/预发不可变 digest、单集群服务发现、NetworkPolicy/PDB/HPA 等渲染校验） | `.artifacts/final/test-helm.log` |
| `helm lint deploy/helm/tcgp` | PASS：1 chart linted，0 failed（仅 icon 建议提示） | `.artifacts/final/helm-lint.log` |
| `python3 scripts/check_docs.py` | PASS：规范索引、相对链接、Chart marker、latest 标签、runbook 覆盖、角色迁移同步 | `.artifacts/final/check-docs.log` |
| `make smoke` | PASS：真实 Syslog + HTTP Pull 双入口、重复幂等、Outbox/Kafka、设备拒绝 FAILED、回读不一致 ROLLED_BACK、TIMEOUT→RETRYING→SIGKILL→重启恢复、冒烟与 Kafka 契约脱敏验证；`results=6 published=6 unpublished=0` | `.artifacts/final/make-smoke.log` |
| `pnpm --dir frontend test:e2e:states` | PASS：40 passed（六页 loading/empty/forbidden/partial/timeout + 角色矩阵、L3 明文确认、BLOCKED、axe；`BFF_PROXY_TARGET=http://127.0.0.1:28080`） | `.artifacts/final/playwright-states.log`、`frontend/.artifacts/web/` |
| `pnpm --dir frontend test:e2e:journey` | PASS：6 passed（真实主链设备/检测/处置/规则/审计/运行页关联） | `.artifacts/final/playwright-journey.log`、`frontend/.artifacts/web/` |
| `bash scripts/release/recovery-drill.sh` | PASS：基线 `86a53e6`，迁移 2/8 重复不变；控制面/数据面真实重启；命令状态恢复/补偿/重试耗尽；DLQ 跨重启与幂等重放；审计篡改/删尾/整链删除与告警；待补写跨重启自动落链（seq=2）；最终双链 `valid=true` | `.artifacts/recovery/drill-20261222033353-2326991.log`、`docs/recovery-drill.md` |
| `bash scripts/release/perf-baseline.sh` | PASS：基线 `86a53e6`，2,000 终端真实主链（Syslog 1,000 + HTTP Pull 1,000，90s 窗口）；检测 P95 223.054ms/P99 237.936ms；处置回读 P95 202.073ms；成功率 1.0000；错误率 0；最终 Outbox 未发布 0 | `.artifacts/perf/perf-run.log`、`perf-summary.json`、`perf-events.csv`、`docs/perf-baseline.md` |
| `bash scripts/release/coverage-dataplane.sh` | PASS：数据面核心域合计 75.29%（detection 76.64%、query 79.23%、enforcement 71.45%、ingest 75.13%、pipeline 72.46%、normalize 83.25%、identity 86.72%、l3 74.52%） | `.artifacts/final/coverage-dataplane.log` |
| `make release-check TAG=<版本>` | 不适用：本整改周期未触发制品发布/tag；发布 workflow 需 prod Environment 人工审批与 release-please 版本 PR，未伪造 Release 产物 | 见 `docs/runbook.md` §3；不适用原因记录于此 |

说明：`make smoke` 日志中检测指标 `outbox_failed`/`outbox_retries` 为 Kafka 首次自动建主题期间的重试计数，最终 3 条结果全部发布；性能基线脚本预创建 `detected.results` 后该项为 0。

## 2. CI 与合并状态

- PR #156～#168 全部按堆叠顺序 squash 合并到 `main`，最终合并 SHA：`72b5d0d5796fdb3336113148c9af70a2b0f3a2ce`；合并前各 PR 的 checks（`verify`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage`、`docs`、`secret-scan`、`compliance`）均为 SUCCESS；机器人 PR 的 `compliance` 等价路径白名单门禁与 `scripts/test_check_pr.py` 单测通过。
- 最终 main CI run [50894355706](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50894355706) attempt 2 为 success：`verify`、`docs`、`db-migration`、`isolation-redaction`、`coverage`、`e2e-mainline`、`secret-scan` 通过；push 事件下 `compliance` 与 `dependency-review` 按 workflow 条件 skipped（PR 合并前 `compliance` 已通过）。同 SHA 的 `codeql` run 50894355619、`release` run 50894355623、`Graph Update` run 50894365023 均为 success。attempt 1 的唯一失败为 `e2e-mainline` 构建控制面镜像时 Maven Central 返回 HTTP 429，重跑 attempt 2 后通过，无代码变更。
- `main` 分支保护已通过 GitHub API 更新并留证：required checks 为 `verify`、`secret-scan`、`docs`、`compliance`、`db-migration`、`isolation-redaction`、`e2e-mainline`、`coverage`（app_id=15368），`strict=true`、`enforce_admins=true`、`required_linear_history=true`、`allow_force_pushes=false`、`allow_deletions=false`；变更前后 API 返回与摘要见 #149 评论。
- 清理：本地测试容器/卷由脚本 `trap` 清理；本地 `.artifacts/` 为忽略的本地产物，不写入 `main`。

## 3. 验收 Checklist 对照结论

已具备当前基线与原始证据的硬检查点：

- 真实 Syslog/HTTP Pull 单区域主链贯穿检测、Outbox/Kafka、唯一命令、回读、审计与六页面（`make smoke`、Playwright、`e2e-mainline`）。
- 控制面与区域持久化、迁移 2/8 重复不变、RLS 非 owner 角色隔离、KMS 轮换/历史读取与 Outbox 设备顺序。
- 审计双链查询/校验、篡改/删尾/整链删除告警、待补写跨重启无业务写入自动落链。
- 区域审计聚合到 BFF/Web、Trace/设备过滤、双链来源区分；契约、生成漂移、运行时契约与 BLOCKED 语义。
- 五态、角色矩阵、L3 明文确认、axe、规则局部失败隔离进入 CI 与本地浏览器回归。
- 恢复演练（命令状态、断网/超时、重试耗尽、Saga 补偿、DLQ 幂等重放）与 2,000 终端真实主链性能基线满足 NFR-PERF-01/02/04、成功率 ≥99%、错误率 0。
- 数据面 75.29%、控制面 JaCoCo ≥70%、算法 98.39% 覆盖率与 CI 门禁；契约/隔离/迁移/真实主链/Web 门禁进入 workflow。

未满足或需外部/人工确认的检查点（不得宣称 M1 已完成）：

- **#148 真实 Kubernetes staging 部署验证未完成**：当前环境没有可用 staging 集群/Kubeconfig、批准镜像 digest 与部署权限；本地 Helm lint/template、`test-migrations.sh`、`test_helm.py` 与不可变 digest 反例不能替代真实集群验收。
- **最终合并与复核已完成**：PR #156～#168 已合并为 `main@72b5d0d5796fdb3336113148c9af70a2b0f3a2ce`，main CI run 50894355706 attempt 2 全绿；`main` 分支保护已更新为 8 项必需检查（见 #149 评论与本节 §2）。
- **M1 完成勾选不恢复**：上述硬检查点均已有当前 SHA 证据，但 #148 真实 Kubernetes staging 仍为外部阻塞，且 #154 前置条件要求 01～11 全部关闭；因此 M1 状态保持“重新验收中”，不勾选 M1 已完成、不关闭 #148/#154。

## 4. 遗留风险

- 2,000 终端基线为本地单机 Compose + 模拟适配器结果（约 22.2 事件/秒、90s 窗口），不代表生产硬件、跨主机 Kafka/PostgreSQL 或 NFR-PERF-03 50,000 EPS 峰值容量。
- DLQ HTTP 查询/重放端点、WORM/冷热归档、真实 OIDC、外部 KMS/Vault、多区域自治与真实厂商全矩阵属于后续范围或未实现能力，未带入 M1 声明。
- Kafka 首次自动建主题时本地冒烟会记录瞬态 Outbox 重试，最终投递无丢失；生产部署应预创建主题并保持监控。
