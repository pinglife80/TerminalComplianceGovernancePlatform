# M1 内部安全评审记录（2026-12）

| 项 | 内容 |
|---|---|
| 评审类型 | 内部安全评审（D8 选项 A：全部内部自查） |
| 评审日期 | 2026-12-19 |
| 评审范围 | M1 控制面、数据面、前端门户、接口契约、CI 与部署配置 |
| 评审人 | 架构组、安全负责人 |
| 关联 Issue | D8 外部复核资源、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)、[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) |
| 当前复核 | 2026-12-22：M1 仍处于“重新验收中”（#148 外部阻塞未解除），代码基线已冻结为 `main@72b5d0d5796fdb3336113148c9af70a2b0f3a2ce` 并通过 main CI run 50894355706；当前实现审查基线为 `main` / `origin/main` @ `e550a3400012b5f04521b757aa6d158b083dc614`，整改验证见 PR #156～#168（已合并入 `main@72b5d0d`）与 [recovery-drill.md](../recovery-drill.md)、[perf-baseline.md](../perf-baseline.md)；本记录保留历史评审与已关闭事项，不作为当前 M1 完成证据 |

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
| F-03 | 本地演示 pepper 与演示账号写入 compose | 低 | 明确仅本地使用；`secret-scan` 通过。外部 KMS 适配尚未完成，不能把该历史接受项视为生产密钥闭环 | 已接受（仅限本地 demo） |
| F-04 | 真机适配器未验证，当前仅有模拟适配器 | 中 | #86 已完成首个华为 VRP 档位 TC-D4-01~08，证据见 `docs/device-lab.md`；其他型号与固件不在该结论内 | 已关闭（单档位） |
| F-05 | 未开展外部渗透测试（D8 选项 A） | 中 | 记录为残余风险，上线前或重大架构变更时重新评估 | 已接受 |
| F-06 | 区域单节点中间件存在单点故障 | 中 | ADR-0007 明确备份、RPO/RTO 与关键区域升级到 3 节点的目标；3 节点升级与演练由 M2-14 验收 | 部分缓解（M2 跟踪） |
| F-07 | 测试 profile 保留 `X-Roles` 桩请求头 | 中 | 生产 profile 禁用桩认证；配置断言与演练仍由 M2-14 验收，真实 OIDC 接入不得视为已完成 | 部分缓解（M2 跟踪） |

历史评审中未发现未处置的高危或严重漏洞；该结论不自动延伸至当前 SHA。

## 4. 残余风险

1. 外部渗透与等保测评未执行：按 D8 选项 A 接受该历史风险；正式上线、重大架构/跨域策略变化、新增厂商适配器、安全事件或监管/合同要求触发重新评估，不将其写成当前已完成的测评。
2. 真机验证边界：#86 已关闭，但结论仅覆盖已登记的单个华为 VRP 型号/固件；不得外推为多厂商、多固件或规模化处置成功率证明。
3. 托管中间件、IdP 与外部 KMS/Vault 的具体产品未定：SLA、身份适配、密钥托管、轮换与故障切换需在采购和实际接入后复核，替换 values/Secret 本身不构成验收。
4. 单人运维依赖：#85 已关闭，值班角色、别名与升级路径已有约定；真实人员仍在内部值班系统维护，生产外部告警通道由 M2-03 跟踪，不重复把 #85 列为当前阻塞。

## 5. D8 决策记录

- 2026-12-19 确认按选项 A 执行：M1 内部评审归档，不开展外部渗透询价与排期。
- 重新评估触发条件：正式上线、跨域/跨境策略变化、新增厂商适配器、发生安全事件、监管或客户合同要求。
- 触发后按选项 B 启动外部渗透与等保测评，新增预算与排期 Issue。

## 6. 结论

2026-12-19 的历史内部安全评审已归档，当时未发现未处置的高危或严重漏洞；该结论不代替当前 SHA 的重新扫描与 M1 重验。D4 首个真机档位及 #85 值班约定均已关闭，不作为当前阻塞；外部评估继续按 D8 触发条件管理。当前 M1 仍为“重新验收中”，须在重验后更新安全结论与证据。

## 7. 参考

- `docs/playbook.md` G1–G6 自查表、§2.8 脱敏规范。
- `docs/compliance-baseline.md`。
- `docs/decision-list.md` D8。
- `docs/device-lab.md`、`docs/runbook.md`。
