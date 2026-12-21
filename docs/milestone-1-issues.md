# 里程碑 1 Issue 清单（纵向切片）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M1-001 |
| 版本 | V1.3 |
| 里程碑 | M1：单区域合规阻断闭环 |
| 目标 | 1 区域 / 1 租户 / 1 模拟厂商，打通“采集 → 标准化 → 检测 → 处置 → 回读 → 审计” |
| 依赖决策 | D1–D8，未关闭项按《决策清单》默认口径执行 |
| 参考基线 | 系统设计方案 V1.4、playbook V2.0、十一份规范 |

## 1. 里程碑验收标准

> 验收日期：2026-12-21；验收基线：`main@4bfcecc`；第 6 节演示与实测数据采集于 2026-12-19 `main@794668c`，其后变更由单测、E2E 与 CI 覆盖。

- [x] 模拟终端产生违规事件后，10 秒内生成检测结果（本地环境放宽口径需记录）。
  - 证据：E2E `happy` 用例端到端 `duration_ms=12`（重复执行首轮 79ms），远低于 10 秒；检测链路单测覆盖 `DETECTION_P95_BUDGET=100ms`（见 [runbook](runbook.md) §2 与第 6 节）。
- [x] 检测结果触发 1 条内置规则的阻断指令，`command_id` 幂等。
  - 证据：E2E `happy` 用例 `state=SUCCEEDED`；幂等与状态机测试见 [PR #75](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/75)、检测结果契约见 [PR #71](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/71)。
- [x] 模拟适配器执行后回读成功；失败路径触发补偿并提供告警。
  - 证据：`happy` 回读 `MATCHED`；`command-rejected` 为 `FAILED`、`readback-mismatch` 为 `ROLLED_BACK`；实现见 [PR #74](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/74) 与 [PR #75](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/75)。
- [x] 关键操作（规则发布、处置下发、明文查看）可在审计页查询，哈希链校验通过。
  - 证据：审计查询与链校验 API 见 [PR #73](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/73)、[PR #78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78)，第 6 节实测 `valid=true`、链长 12；门户审计页已由 [#79](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/79) / [PR #84](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/84) 补齐，覆盖组合过滤、分页、链校验、权限与五态测试。
- [x] 租户/区域越权用例全部被拒绝；L3 字段默认脱敏。
  - 证据：[PR #69](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/69) 隔离与 RBAC；[PR #78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78) 三出口脱敏；CI `isolation-redaction` 作业通过。
- [x] `make verify` 与 CI 的 `verify`、`secret-scan` 全绿。
  - 证据：[PR #78 checks](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78/checks)；本地 `make verify` 结果见第 6 节。
- [x] 演示脚本可重复执行，输出 M1 验收记录。
  - 证据：第 6 节连续两轮 `make smoke` 结果一致；脚本见 `tests/e2e/smoke.sh`、`tests/e2e/journey.sh`。

**M1 不做**：多区域联邦查询、真实厂商全覆盖、行为基线、报表订阅、正式等保测评。

## 2. 依赖关系与波次

| 波次 | Issue | 说明 |
|---|---|---|
| W0 基建 | M1-01 ~ M1-04 | 仓库、门禁、CI、契约，必须先完成 |
| W1 数据与身份 | M1-05 ~ M1-07、M1-10 | schema、采集、device_id、控制面骨架可并行 |
| W2 规则与审计 | M1-08、M1-09、M1-11、M1-12 | 依赖 W1 的数据模型 |
| W3 处置 | M1-13、M1-14 | 依赖检测结果与下发接口 |
| W4 体验与验证 | M1-15 ~ M1-17 | 依赖 W3 端到端可用 |
| W5 收口 | M1-18 | 演示、验收、复盘、决策关闭 |

## 3. Issue 列表

### M1-01 初始化仓库并启用分支保护

| 项 | 内容 |
|---|---|
| 标签 | `type:chore` `area:deploy` `p:0` |
| 依赖 | 无 |
| 对应规范 | playbook 3、13；部署运维规范 3 |
| 不做范围 | 不创建生产集群、不配置真实 Secrets |

**验收标准**

- [x] `git init -b main` 完成，首个提交通过 G1。
- [x] 远端仓库创建（public），默认分支 `main`。
- [x] 导入 `.github/labels.txt` 的 20 个标签。
- [x] 通过 GitHub API 应用分支保护（配置模板见 playbook `protection.json`），2026-12-21 复核必需检查为 `verify`、`secret-scan`、`docs`、`compliance`。
- [x] 开启 secret scanning、Dependabot alerts 与 CodeQL。
- [x] `gh api` 查询确认保护规则生效。

**验收证据**：[Issue #8](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/8) 验收评论与 [PR #10](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/10)；分支保护、安全开关由 GitHub API 复核（2026-12-21：4 项必需检查、strict、线性历史、管理员同样受限；secret scanning 与 push protection 已启用），主干 CI run `50308278489` 通过。

### M1-02 固化工程约定与统一门禁

| 项 | 内容 |
|---|---|
| 标签 | `type:chore` `p:0` |
| 依赖 | M1-01 |
| 对应规范 | playbook 2、5；文档规范 4；后端规范 3 |
| 不做范围 | 不引入额外静态分析平台 |

**验收标准**

- [x] `make verify` 在本机缺工具时输出 SKIP 并退出 0；`make verify-strict` 在缺工具时退出非 0。
- [x] `pre-commit run --all-files` 通过，覆盖 16 个 hook：空白、EOF、行尾、YAML/JSON/TOML、合并冲突、大小写冲突、符号链接、私钥、大文件、禁止直提 `main`、gitleaks、ruff、gofmt 与 commitlint。
- [x] Helm 模板在 `check-yaml` 中排除，改由 CI 的 `helm lint` 校验。
- [x] commitlint 对不合规 commit-msg 返回非 0。
- [x] README 的快速开始命令经一次干净环境验证。
- [x] `docs/adr/` 模板与 0001–0005 可被索引。

**验收证据**：[Issue #43](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/43) 验收评论与 [PR #61](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/61)，包含 SKIP/strict、16 个 pre-commit hooks、commitlint 正反例、README/干净 CI runner 与 ADR 索引实测。

### M1-03 接入 CI、CodeQL、Dependabot 与自动发布

| 项 | 内容 |
|---|---|
| 标签 | `type:ci` `p:0` |
| 依赖 | M1-01、M1-02 |
| 对应规范 | playbook 5、13、14 |
| 不做范围 | 不做多云发布与镜像签名（M2 补） |

**验收标准**

- [x] PR 触发 `verify`，按 paths-filter 只跑受影响模块。
- [x] `secret-scan` 在含测试密钥的 PR 上失败。
  - 证据：[#103](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/103) / [PR #104](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/104) 的临时自定义无效测试密钥提交触发 [run 50647634065](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50647634065) / `secret-scan` job `156281731438` 失败；后续提交已移除反例，该 PR 仅留证、不合并。
- [x] CodeQL 对 Java/Go/TS/Python 四语言完成首次扫描。
- [x] Dependabot 能为五个生态创建 PR。
  - 证据：npm（[#94](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/94)–[#97](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/97)）、Maven（[#92](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/92)）、Go modules（[#93](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/93)、[#108](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/108)、[#110](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/110)）、GitHub Actions（[#107](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/107)、[#109](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/109)、[#111](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/111)、[#113](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/113)、[#115](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/115)）、Docker（[#112](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/112)、[#114](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/114)，由 [#106](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/106) 目录修正后于 2026-12-20T16:15Z 自然产生）。
  - pip 生态已配置但暂无 PR：`pytest 9.2.0`、`ruff 0.17.8` 已是 PyPI 当前最新版本，上游发布新版本后会自然产生，不通过降级依赖伪造证据。
- [x] release-please 在合并 `feat:` 后生成版本 PR。

**验收证据**：[Issue #44](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/44)、[PR #61](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/61)、[PR #104](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/104)、[PR #106](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/106) 与 [release PR #63](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/63)；paths-filter、四语言 CodeQL、secret-scan 反例、Dependabot 五生态 PR 与 release-please 均已有运行记录。

### M1-04 发布契约 v1 并建立代码生成链路

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:contracts` `p:0` |
| 依赖 | M1-01 |
| 对应规范 | 契约规范 3–6 |
| 不做范围 | 不覆盖全部业务接口，仅健康检查、检测结果、处置指令三类 |

**验收标准**

- [x] `contracts/` 下 OpenAPI、Proto、事件 Schema 均通过 `make contract-check`。
- [x] 前端由 OpenAPI 生成类型，数据面由 Proto 生成 Go 代码，生成物不入库。
- [x] 事件 `compliance.result.v1` 含 CloudEvents 必填字段与 `device_id_hash`。
- [x] 契约变更在 PR 模板中勾选兼容性说明。
- [x] 兼容性检查在 CI 中可失败（新增 `contract-check` 深度校验）。

**验收证据**：[Issue #45](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/45) 与 [PR #62](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/62)；strict 校验通过 3 个 OpenAPI、3 个 Proto、2 个事件 Schema，`buf breaking` 与兼容性正反例均有记录。

### M1-05 建立区域数据库 schema 与迁移

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `p:0` `risk:high` |
| 依赖 | M1-04 |
| 对应规范 | 数据库规范 4–7；数据安全规范 5 |
| 不做范围 | 不做分区自动化与历史归档任务 |

**验收标准**

- [x] Flyway 迁移可从空库一次成功，重复执行幂等。
- [x] 包含设备、事件、检测结果、处置指令、审计、Outbox 六类表。
- [x] L3 字段使用密文列 + HMAC 索引列，唯一约束不依赖明文。
- [x] 所有表含 `tenant_id`、`region_id`，并提供隔离查询索引。
- [x] 迁移在 CI 的 PostgreSQL 16 服务上执行通过。

**验收证据**：[Issue #46](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/46) 与 [PR #66](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/66)；CI `db-migration` 在 PostgreSQL 16 上执行双次 Flyway 与 `verify_schema.sql`，覆盖幂等、六类表、密文/HMAC 列及隔离索引。

### M1-06 实现采集接入与标准化最小链路

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `p:0` |
| 依赖 | M1-05 |
| 对应规范 | 后端规范 5；设备适配规范 4；数据安全规范 5 |
| 不做范围 | 不实现全部协议，仅 Syslog 与 HTTP 拉取两种 |

**验收标准**

- [x] 支持 Syslog（RFC5424）与 HTTP 拉取两种输入。
- [x] 标准化输出含时间、来源、设备候选键、质量分。
- [x] 解析失败进入死信队列并保留原始样本与原因。
- [x] 单源限流与背压生效，超限有计数与告警。
- [x] 单元测试覆盖正常、脏数据、超限三类输入。

**验收证据**：[Issue #47](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/47) 与 [PR #67](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/67)；Syslog、HTTP Pull、标准化与管道测试覆盖正常、脏数据、死信、限流和背压。

### M1-07 实现 device_id 派生与 HMAC 索引

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `area:security` `p:0` `risk:high` |
| 依赖 | M1-05 |
| 对应规范 | 系统设计 5.3；数据安全规范 4 |
| 不做范围 | 不做人工合并/拆分 UI，仅提供接口 |

**验收标准**

- [x] 按“全局唯一 MAC > 证书指纹 > 设备证明账号 > ip:hostname > sysName”优先级生成。
- [x] 本地管理位 MAC、IPv6 隐私地址、NAT 后地址不作为稳定键。
- [x] HMAC 盐按租户 + 区域派生，跨区域不可关联。
- [x] 相同输入稳定输出，不同租户不可碰撞。
- [x] 属性测试覆盖候选键冲突与随机化 MAC。

**验收证据**：[Issue #48](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/48) 与 [PR #68](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/68)；`identity_test.go` 覆盖候选键优先级、排除规则、租户/区域隔离及 `testing/quick` 属性测试。

### M1-08 实现规则 DSL 校验与编译

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:algo` `p:0` |
| 依赖 | M1-04 |
| 对应规范 | 规则 DSL 规范 3–6；系统设计附录 D |
| 不做范围 | 不实现全部算子，仅 `in_list`、`ip_in_range`、`mac_oui`、时间窗 |

**验收标准**

- [x] JSON Schema 是唯一校验源，非法 DSL 返回字段级错误。
- [x] 内置 1 条规则样例可编译为执行单元。
- [x] 样例回归可回放历史事件并输出差异。
- [x] 规则版本不可变，发布生成新版本号。
- [x] 单规则超时不阻塞整体评估。

**验收证据**：[Issue #49](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/49) 与 [PR #70](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/70)；63 个测试覆盖 Schema、编译、回归差异、不可变版本与单规则超时隔离。

### M1-09 实现检测评估与结果事件

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `area:algo` `p:0` |
| 依赖 | M1-06、M1-07、M1-08 |
| 对应规范 | 系统设计 5.4、6.3；算法规范 4 |
| 不做范围 | 不做行为基线与模型推理 |

**验收标准**

- [x] 输入标准化事件，输出 PASS/FAIL/UNKNOWN、风险等级与证据摘要。
- [x] 结果写入区域库并投递 `tcgp.compliance.result.v1`。
  - 证据：[#99](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/99) 已实现 PostgreSQL 结果与 Outbox 同事务写入、RLS、跨重启幂等及 Kafka 至少一次投递；真实 PostgreSQL 集成测试覆盖事务回滚、跨连接池幂等和失败恢复，Compose E2E 验证结果、Outbox、Kafka CloudEvent 契约及无 L3 明文。
- [x] 结果包含规则 ID、版本、`device_id_hash`，不含 L3 明文。
- [x] 评估幂等：同一 `event_id` 重复消费不产生重复结果。
- [x] P95 评估耗时在本地基线内并记录。

**验收证据**：[Issue #50](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/50) 与 [PR #71](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/71) 覆盖三值结果、脱敏、幂等与 P95；[#99](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/99) 的 `go test ./internal/detection -run 'Postgres|Outbox' -count=1`、完整 `make smoke` 和 `make verify-strict` 均通过。

### M1-10 实现控制面租户/区域隔离与 RBAC 骨架

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:security` `p:0` `risk:high` |
| 依赖 | M1-01 |
| 对应规范 | 后端规范 4、7；数据安全规范 4 |
| 不做范围 | 不接入真实 IdP（D2 未关闭前用开发桩） |

**验收标准**

- [x] 所有请求必须携带租户与区域上下文，缺失返回 400。
- [x] 越权访问其他租户/区域返回 403，并记录审计。
- [x] 权限点覆盖设备、规则、策略、名单、处置、审计。
- [x] 健康检查与 Actuator 不泄露敏感配置。
- [x] 集成测试覆盖同租户跨区域、跨租户两类越权。

**验收证据**：[Issue #51](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/51) 与 [PR #69](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/69)；17 个测试覆盖上下文 400、跨域 403/审计、权限目录、Actuator 与两类越权。

### M1-11 实现规则/策略发布与期望状态下发

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `p:0` |
| 依赖 | M1-08、M1-10 |
| 对应规范 | 系统设计 5.5、5.6；规则 DSL 规范 7 |
| 不做范围 | 不做灰度比例与定时下发（M2） |

**验收标准**

- [x] 发布生成不可变版本与期望状态版本号。
- [x] 区域拉取后可上报实际生效版本，差异可查询。
- [x] 发布失败可回滚到上一版本并留审计。
- [x] 无审批的阻断类策略不得进入生效状态（最小审批桩）。
- [x] 接口幂等：重复发布同一版本不产生新版本。

**验收证据**：[Issue #52](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/52) 与 [PR #72](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/72)；7 个集成测试覆盖版本、ACK/差异、回滚、审批门禁与发布幂等。

### M1-12 实现审计哈希链最小闭环

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:security` `p:0` `risk:high` |
| 依赖 | M1-10 |
| 对应规范 | 系统设计 5.9、8.6；数据安全规范 6 |
| 不做范围 | 不做 WORM 归档与冷热分层 |

**验收标准**

- [x] 审计记录含操作者、动作、资源、前后快照、结果、请求 ID、UA。
- [x] 按数据域分链，含链域与序号，前序哈希连续。
- [x] 校验任务可发现篡改并告警。
- [x] 审计查询支持时间、用户、动作、资源组合过滤。
- [x] 审计写入失败不影响主事务，但必须进入重试与告警。

**验收证据**：[Issue #53](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/53) 与 [PR #73](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/73)；10 个测试覆盖审计字段、分链、篡改告警、组合过滤与失败重试。

### M1-13 实现模拟设备适配器与回读

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:data` `p:0` |
| 依赖 | M1-04、M1-14 可并行推进契约 |
| 对应规范 | 设备适配规范 3–6 |
| 不做范围 | 不覆盖真实厂商命令差异（M2） |

**验收标准**

- [x] 模拟器支持 ACL 下发、查询回读、失败注入三种模式。
- [x] 适配器输出标准化执行结果（成功/失败/不支持）。
- [x] 回读内容与期望状态比对生成差异。
- [x] 连接超时、认证失败、命令拒绝三类错误可区分。
- [x] 契约测试保证请求/响应与 `contracts/` 一致。

**验收证据**：[Issue #54](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/54) 与 [PR #74](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/74)；`simulator_test.go`、`contract_test.go` 覆盖三种模式、标准化结果、错误分类、差异与契约。

### M1-14 实现执行编排幂等、重试与补偿

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:control` `area:data` `p:0` `risk:high` |
| 依赖 | M1-09、M1-13 |
| 对应规范 | 系统设计 5.7；设备适配规范 5；后端规范 6 |
| 不做范围 | 不做双人审批 UI（仅接口与状态） |

**验收标准**

- [x] `command_id` 幂等，重复下发不产生重复动作。
- [x] 指数退避 + 抖动重试，超限进入死信队列。
- [x] 回读失败触发补偿回滚并生成告警。
- [x] 执行状态机完整：PENDING → RUNNING → SUCCEEDED/FAILED/ROLLED_BACK。
- [x] 断网恢复后未完成指令可继续或安全终止。

**验收证据**：[Issue #55](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/55) 与 [PR #75](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/75)；`orchestrator_test.go` 覆盖幂等、退避抖动、DLQ、补偿、状态机与断网恢复。

### M1-15 实现前端骨架与区域视图

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:frontend` `p:0` |
| 依赖 | M1-10、M1-11、M1-14 |
| 对应规范 | 前端规范 5–8 |
| 不做范围 | 不做全量页面与品牌定制 |

**验收标准**

- [x] 租户/区域切换后标题、面包屑与数据范围同步更新。
- [x] 设备列表、检测结果、处置状态三个页面可用。
- [x] 加载、空数据、无权限、部分失败、超时五种状态齐全。
- [x] L3 字段默认脱敏，查看明文需权限并提示审计。
- [x] 关键页面通过 axe 可访问性扫描与类型检查。

**验收证据**：[Issue #56](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/56) 与 [PR #76](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/76)；16 个 Vitest 与 axe 覆盖租户/区域切换、三页面、五态及 L3 明文权限提示。

### M1-16 建立 E2E 冒烟与演示脚本

| 项 | 内容 |
|---|---|
| 标签 | `type:test` `area:deploy` `p:0` |
| 依赖 | M1-15、M1-14 |
| 对应规范 | 测试规范 4–6；playbook 5 |
| 不做范围 | 不做性能压测与混沌演练（M2） |

**验收标准**

- [x] `make smoke` 在本地 compose 环境通过。
- [x] E2E 覆盖“违规事件 → 检测 → 阻断 → 回读 → 审计可见”。
- [x] 失败场景（设备拒绝、回读不一致）有自动化用例。
- [x] 演示脚本可重复执行，输出结构化结果。
- [x] 脚本失败时返回非 0 并保留日志。

**验收证据**：[Issue #57](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/57) 与 [PR #77](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/77)；`make smoke` 正常及两类失败用例、非零退出与日志保留记录见第 6 节。

### M1-17 补齐可观测性与安全隔离测试

| 项 | 内容 |
|---|---|
| 标签 | `type:feature` `area:security` `p:0` |
| 依赖 | M1-10、M1-12 |
| 对应规范 | 可观测性与运维设计（系统设计 11）；测试规范 7 |
| 不做范围 | 不接入生产 APM 与告警通道 |

**验收标准**

- [x] HTTP/gRPC/消息链路透传 `trace_id`，日志可关联。
- [x] 暴露核心指标：事件吞吐、检测时延、处置成功率、对账差异。
- [x] 租户/区域隔离测试在 CI 中执行。
- [x] L3 脱敏测试覆盖日志、事件、API 响应三个出口。
- [x] 高危依赖漏洞与密钥扫描无未处理项。

**验收证据**：[Issue #58](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/58)、[PR #78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78) 与增强项 [#80](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/80) / [PR #83](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/83)；trace/metrics 测试、CI `isolation-redaction`、`dependency-review` 通过，开放 high/critical Dependabot 与 secret alerts 均为 0。

### M1-18 完成 M1 验收、演示与复盘

| 项 | 内容 |
|---|---|
| 标签 | `type:docs` `p:0` |
| 依赖 | M1-01 ~ M1-17 |
| 对应规范 | playbook 6、7、15 |
| 不做范围 | 不启动 M2 开发 |

**验收标准**

- [x] 本文档第 1 节验收标准逐项勾选并附证据链接。
  - 证据：第 1 节 7 项全部勾选并附 PR/run 链接；M1-03 的 secret-scan 与 Dependabot 证据分别由 [#103](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/103) / [PR #104](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/104) 与 [PR #106](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/106) 补足，M1-09 区域库与 Kafka/Outbox 投递已由 [#99](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/99) 完成。
- [x] 更新 `docs/runbook.md` 与 `docs/metrics.md` 的实际命令与指标。
- [x] 关闭可关闭的 D1–D8，未关闭项写明原因与新期限。
- [x] 复盘输出 1–3 条改进项并建 Issue。
- [x] 发布 M1 版本 tag 与演示记录。
  - 证据：[v0.3.0 Release](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.3.0)（2026-12-19）；制品发布工作流 [run 50390689422](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50390689422) 经 `prod` 环境审批后成功；`make release-check TAG=v0.3.0` 校验 6 个资产全项 PASS。

## 4. 标签与字段映射

| 字段 | 取值 |
|---|---|
| Type | Feature / Bug / Tech Debt（对应模板） |
| Area | frontend / control / data / algo / contracts / deploy / security |
| Priority | `p:0` 阻塞、`p:1` 本迭代、`p:2` 有空再做 |
| Risk | 处置、审计、数据主权、密钥相关加 `risk:high` |
| Status | Backlog → Ready → In Progress → In Review → Done |
| Milestone | `M1` |

## 5. 创建与跟踪建议

1. 先创建 M1-01 ~ M1-04，完成 W0 后再批量导入其余 Issue，避免大量 Backlog 噪声。
2. 每条 Issue 进入 Ready 前核对 DoR：验收标准可验证、写明不做范围、涉及决策的加 `status:needs-decision`。
3. 分支命名使用 `feat/<issue>-<描述>`，例如 `feat/12-rule-dsl-validator`。
4. 每个 Issue 一个 PR，PR 描述引用 Issue 并附验收证据；合并后由关键字自动关闭 Issue。

## 6. M1 验收与演示记录（2026-12-19）

### 6.1 环境与基线

| 项 | 值 |
|---|---|
| 代码基线 | `main@794668c`（[PR #78](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/78) 合并后） |
| 运行方式 | `docker compose -f deploy/compose/docker-compose.dev.yml up -d --build`；控制面 18080、数据面 18081（本地 8080/8081 被其他服务占用，仅端口不同） |
| 依赖 | PostgreSQL 16、Kafka 3.7.0、Redis 7（compose 内置） |
| 日志 | `tests/e2e/logs/journey-20261219-042644.log`、`journey-20261219-042647.log`（已 gitignore） |

### 6.2 演示命令

```bash
# 本机 8080/8081 被其他服务占用，用 override 换端口并关闭依赖端口暴露；干净环境可省略。
cat > /tmp/tcgp-ports.override.yml <<'YAML'
services:
  postgres:
    ports: !override []
  redis:
    ports: !override []
  kafka:
    ports: !override []
  control-plane:
    ports: !override ["18080:8080"]
  data-plane:
    ports: !override ["18081:8081"]
YAML

docker compose -f deploy/compose/docker-compose.dev.yml \
  -f /tmp/tcgp-ports.override.yml up -d --build

CONTROL_URL=http://localhost:18080/api/v1/health \
DATA_URL=http://localhost:18081/api/v1/health \
CONTROL_BASE=http://localhost:18080 DATA_BASE=http://localhost:18081 \
make smoke

curl -sS http://localhost:18081/api/v1/metrics
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: ADMIN' \
  http://localhost:18080/api/v1/metrics
curl -sS -H "X-Tenant-Id: $TENANT" -H "X-Region-Id: $REGION" -H 'X-Roles: AUDITOR' \
  http://localhost:18080/api/v1/audit:verify
```

### 6.3 实测结果

| 用例 / 端点 | 首轮 | 次轮 | 结论 |
|---|---|---|---|
| 控制面与数据面健康 | PASS | PASS | 健康检查通过 |
| `happy`（违规 → 检测 → 阻断 → 回读 → 审计） | `SUCCEEDED` / `MATCHED`，79ms | `SUCCEEDED` / `MATCHED`，12ms | 10 秒内完成 |
| `command-rejected` | `FAILED` / `MISMATCH`，9ms | `FAILED` / `MISMATCH`，13ms | 失败可区分 |
| `readback-mismatch` | `ROLLED_BACK` / `MISMATCH`，12ms | `ROLLED_BACK` / `MISMATCH`，10ms | 补偿回滚生效 |
| 审计链校验 | `valid=true`，链长 12 | — | 哈希链连续 |
| 追踪回写 | `X-Trace-Id=4bf92f3577b34da6a3ce929d0e0e4736` | — | `traceparent` 透传生效 |
| 数据面指标 | `enforcement.total=6`、`succeeded=2`、`failed=2`、`rolled_back=2`、`success_rate=33.3%`、`reconciliation_differences=4` | — | 演示主动注入失败，成功率下降符合预期 |
| 控制面指标 | `rulesTotal=0`、`reconciliationDiff=0` | — | 演示未发布规则，无差异 |

> 说明：E2E 演示通过 `POST /api/v1/demo/journey` 驱动，内部已调用检测引擎与执行编排；`/api/v1/metrics` 的 `detection_latency` 统计长驻采集管道，演示流量不经过该管道，因此计数为 0。检测时延预算由单测与 `DETECTION_P95_BUDGET=100ms` 覆盖。

### 6.4 本地校验

- `make verify`：PASS（契约校验、前端 lint/typecheck/test/build、控制面 `mvnw verify`、数据面 `go vet`/`go test -race`/`go build`、算法 `ruff`/`pytest`）。
- 本机未安装 `openapi-spec-validator` 与 `buf`，按非严格模式 SKIP；深度契约校验由 CI 严格模式执行。
- `make smoke`：连续两轮 PASS，结果一致，可比对重复执行。

### 6.5 版本 tag

- release-please 版本 PR [#63](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/63) 已于 2026-12-19 合并，自动创建 [v0.3.0 tag 与 Release](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.3.0)。
- 制品发布工作流 [run 50390689422](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/actions/runs/50390689422) 经 `prod` 环境审批后成功；`make release-check TAG=v0.3.0` 全项 PASS，3 个镜像、3 份 SBOM、前端包、Chart 与 digest 清单均已核验。
- M1 收口后按常规流程发布 [v0.4.0](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.4.0)（2026-12-21，[PR #90](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/90)）；容器镜像仍需在 `release` 工作流手动指定 tag 并经 `prod` 环境审批。

## 7. 复盘与改进项

| # | 问题 | 改进项 | Issue | 优先级 |
|---|---|---|---|---|
| 1 | 审计只有 API，门户没有审计页，审计员无法自助查询 | 新增审计查询页并展示链校验结果 | [#79](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/79) | `p:1` |
| 2 | 指标只有 JSON 拉取端点，未接 Prometheus/告警，SLO 无法自动发现 | 接入 Prometheus/Grafana 并配置 SLO 告警规则（本地已完成） | [#80](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/80)（已关闭）；生产 APM、外部告警通道与 ServiceMonitor 见 runbook §7 与 M2-03 | `p:1` |
| 3 | D4 真机实验环境缺失，生产域名/证书/值班表未补齐 | 设备到位后完成真机下发回读；M2 第 2 周补齐生产运维信息 | [#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86)、[#85](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/85) | `p:1` |

## 8. 决策收口结论

- 已关闭：D1（2026-12-19，ADR-0005）、D2/D3（ADR-0006/0007）、D5（合规基线）、D6（2026-12-18）、D7（2026-12-19）、D8（内部评审归档，2026-12-19）。
- D4：选型与实验网段已确认（`docs/device-lab.md`），真机下发回读待设备到位，跟踪 [#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86)。
- 跟踪 Issue：[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)（已关闭）、[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86)（真机验证）、[#85](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/85)（域名/证书/值班）。
