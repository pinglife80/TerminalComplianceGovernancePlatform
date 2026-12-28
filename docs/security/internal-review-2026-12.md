# M1 内部安全评审记录（2026-12）

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-SEC-001 |
| 版本 | V1.0 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 架构组、安全负责人 |
| 发布日期 | 2026-12-19 |
| 关联文档 | D8 外部复核资源、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)、[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) |
| 评审类型 | 内部安全评审（D8 选项 A：全部内部自查） |
| 评审范围 | M1 控制面、数据面、前端门户、接口契约、CI 与部署配置 |
| 关联 Issue | D8 外部复核资源、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)、[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) |
| 当前复核 | 2026-12-22：M1 已完成重新验收，最终代码验证基线为 `main@1787fb2691169465b870bbc0251f6bc267f24f6d`（PR #156～#168 与 PR #171），main CI run 50961638892 全绿；当前实现审查基线为 `main` / `origin/main` @ `e550a3400012b5f04521b757aa6d158b083dc614`。复核证据见 [final-acceptance.md](../final-acceptance.md)、[staging-k3s.md](../staging-k3s.md)（用户授权的本地单节点 K3s staging，不等同托管云）、[recovery-drill.md](../recovery-drill.md) 与 [perf-baseline.md](../perf-baseline.md)；本记录保留历史评审、当前复核结论与残余风险，不将外部未实现能力写成现状 |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |

## 1. 评审方法

- 按 playbook G1–G6 自查表逐项核对。
- 代码扫描：CodeQL（Go/Java/TypeScript/Python）、Dependabot、`secret-scan`。
- 隔离与脱敏：`isolation-redaction` 作业、越权与跨租户测试。
- 合规门禁：`compliance`、`docs`、`db-migration`、`dependency-review`。
- 人工复核：认证与角色、审计链、处置回滚、指标与告警暴露面、部署配置。

## 2. 历史证据（2026-12-19，非当前重验结论）

| 证据 | 结果 |
|---|---|
| PR [#83](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/83) CI | 12 项检查全部通过 |
| PR [#84](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/pull/84) CI | 12 项检查全部通过 |
| 控制面测试 | 89 项通过 |
| 数据面测试 | 全部 Go 包通过 |
| 前端测试 | 26 项通过，含 axe 扫描 |
| 审计链校验 | `valid=true`，M1 实测链长 12 |
| 脱敏与隔离 | `isolation-redaction` 通过 |

## 3. 发现与处置

| 编号 | 发现 | 风险 | 处置 | 状态 |
|---|---|---|---|---|
| F-01 | 审计查询权限过宽，运营与观察员角色也可访问 | 中 | #79 收口 `audit:read` 仅授予审计员，并补越权测试 | 已修复 |
| F-02 | Prometheus 业务指标端点如无认证会暴露租户/区域信息 | 中 | 业务指标沿用租户/区域上下文与 `RULE_READ`；运行时 Actuator 仅限集群内抓取 | 已缓解 |
| F-03 | 本地演示 pepper 与演示账号写入 compose | 低 | 明确仅本地使用；`secret-scan` 通过。数据面 Vault Transit 适配器已实现（M2-02）并经本地契约测试，本地 fake 仍不得视为生产密钥闭环；企业 Vault 现场接入归 M6 | 已接受（仅限本地 demo） |
| F-04 | 真机适配器未验证，当前仅有模拟适配器 | 中 | #86 已完成首个华为 VRP 档位 TC-D4-01~08，证据见 `docs/device-lab.md`；其他型号与固件不在该结论内 | 已关闭（单档位） |
| F-05 | 未开展外部渗透测试（D8 选项 A） | 中 | 记录为残余风险，上线前或重大架构变更时重新评估 | 已接受 |
| F-06 | 区域单节点中间件存在单点故障 | 中 | ADR-0007/ADR-0010 明确备份、RPO/RTO 与关键区域升级到 3 节点的目标；M2-05 已在 `main@454b479` 本地 k3d staging 完成备份-恢复演练（修复 FORCE RLS 备份账号与 `pg_restore --dbname` 缺陷）并在 runbook §5.5 固化单点风险清单/补偿措施；目标环境 3 节点升级、备份恢复与故障切换由 M6 验收（D/E 须逐环境风险接受），多区域自治由 M3-02 验收 | 部分缓解（M2-05 本地演练完成，M6/M3-02 跟踪） |
| F-07 | 测试 profile 保留 `X-Roles` 桩请求头 | 中 | 生产 profile 禁用桩认证；配置断言与本地演练由 M2-02/M2-06 完成（#193/PR #194），真实 OIDC 接入不得视为已完成 | 已修复（生产禁桩与断言已验证；真实 OIDC 现场接入归 M6） |

历史评审中未发现未处置的高危或严重漏洞；该结论不自动延伸至当前 SHA。

## 4. 残余风险

1. 外部渗透与等保测评未执行：按 D8 选项 A 接受该历史风险；正式上线、重大架构/跨域策略变化、新增厂商适配器、安全事件或监管/合同要求触发重新评估，不将其写成当前已完成的测评。
2. 真机验证边界：#86 已关闭，但结论仅覆盖已登记的单个华为 VRP 型号/固件；不得外推为多厂商、多固件或规模化处置成功率证明。
3. 托管中间件、IdP 与外部 KMS/Vault 的具体产品未定：SLA、身份适配、密钥托管、轮换与故障切换需在采购和实际接入后复核，替换 values/Secret 本身不构成验收。
4. 单人运维依赖：#85 已关闭，值班角色、别名与升级路径已有约定；真实人员仍在内部值班系统维护，生产外部告警通道由 M6 跟踪（原 M2-03 目标环境部分），不重复把 #85 列为当前阻塞。

## 5. D8 决策记录

- 2026-12-19 确认按选项 A 执行：M1 内部评审归档，不开展外部渗透询价与排期。
- 2026-12-22 M2 门禁复核：当前触发条件均未出现（未正式生产上线、无重大架构或跨域策略变化、无新增厂商适配器、无安全事件、无监管或客户合同要求），维持选项 A，不启动外部渗透询价与等保测评；正式上线前或任一触发条件出现时重新评估，结论同步至 M2-06。
- 2026-12-23 M2-06 门禁复核（证据归档 `.artifacts/m2-06-supply-chain/`）：未正式生产上线、无重大架构/跨域策略变化、无新增厂商适配器、无安全事件、无监管或客户合同要求，继续维持选项 A；同时核对 GitHub 安全状态：Dependabot 开放告警 0（含 high/critical 0）、Code Scanning 开放告警 0、Secret Scanning 开放告警 0，仓库 secret scanning 与 push protection、Dependabot security updates 已启用；`main` 分支保护保留 8 项必需检查且 `enforce_admins=true`；`prod` Environment 仍配置 required reviewer（`pinglife80`，`prevent_self_review=false`）。发布流水线已补 Trivy 高危门禁、SBOM attestation 校验与 `finalize-release` 自校验，`test_release_scripts.py`/`test_release_workflow.py` 合成 fixture 与 actionlint 通过；v0.6.0 演练暴露的基础镜像漏洞/Tomcat CVE-2026-118028 与 Chart 打包 digest 问题已在 PR #237 修复。正式 [v0.6.1](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/releases/tag/v0.6.1) 经 prod 审批发布并通过 `verify-release.sh v0.6.1`（7 资产、4 SBOM、cosign 签名与 SPDX attestation、多架构、不可变 digest）校验；目标环境发布/回滚演练仍归 M6。
- 2026-12-28 M6 项目交付复核：当前触发条件仍均未出现（未正式生产上线、无重大架构/跨域策略变化、无新增厂商适配器、无安全事件、无监管或客户合同要求），继续维持选项 A；核对 GitHub 安全状态：开放 Dependabot 告警 0（high/critical 0）、Code Scanning 开放告警 0、Secret Scanning 开放告警 0；最新正式发布 v0.11.1 经 `verify-release.sh v0.11.1` 校验 PASS（7 资产、4 份 SPDX-2.3 SBOM、Chart 0.11.1、4 镜像 digest 一致）；发布流水线保留 `vulnerability-sla`（高危/严重漏洞 7 天 SLA 阻断）与 `prod` Environment 审批门禁。目标环境现场部署与客户侧 Go/No-Go 作为交付移交内容，不阻塞项目交付验收。
- 重新评估触发条件：正式上线、跨域/跨境策略变化、新增厂商适配器、发生安全事件、监管或客户合同要求。
- 触发后按选项 B 启动外部渗透与等保测评，新增预算与排期 Issue。

## 6. 结论

2026-12-19 的历史内部安全评审已归档，当时未发现未处置的高危或严重漏洞。2026-12-22 已在最终代码基线 `1787fb2` 上完成当前复核：`make verify-strict`（176 控制面测试、Go `-race` 全包、前端 26 tests + build、算法 15 tests）、`make contract-check STRICT=1`、`isolation-redaction`/`db-migration`/`e2e-mainline`/`coverage` CI、恢复演练、2,000 终端性能基线、本地单节点 K3s staging（四类 smoke、NetworkPolicy 正反例、数据库 RLS 跨区域 0 行）均通过，证据见 [final-acceptance.md](../final-acceptance.md) 与 [staging-k3s.md](../staging-k3s.md)；M1 已完成。D4 首个真机档位及 #85 值班约定均已关闭，不作为当前阻塞；外部评估继续按 D8 触发条件管理。M2-06 复核补充：开放 Dependabot high/critical 为 0、Code Scanning/Secret Scanning 开放告警为 0；发布流水线补齐 Trivy `CRITICAL,HIGH` 阻断门禁、cosign 签名与 SPDX SBOM attestation、`finalize-release` 自校验与 `verify-release.sh` 的 `CHECK_IMAGES=1` 回归；`test_release_scripts.py`、`test_release_workflow.py` 与 actionlint 通过（`.artifacts/m2-06-supply-chain/`）。正式 v0.6.1 发布经 `prod` 审批完成，7 个资产与 4 镜像 digest/签名/SBOM attestation 校验通过（`.artifacts/m2-06-release/`）；目标环境发布/回滚演练仍归 M6。真实 OIDC/AD、外部 KMS/Vault、WORM/冷热归档与托管云生产环境仍未实现或未验证，继续作为残余风险保留。

## 7. 参考

- `docs/playbook.md` G1–G6 自查表、§2.8 脱敏规范。
- `docs/compliance-baseline.md`。
- `docs/decision-list.md` D8。
- `docs/device-lab.md`、`docs/runbook.md`。
