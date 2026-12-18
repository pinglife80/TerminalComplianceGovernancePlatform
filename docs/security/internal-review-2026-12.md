# M1 内部安全评审记录（2026-12）

| 项 | 内容 |
|---|---|
| 评审类型 | 内部安全评审（D8 选项 A：全部内部自查） |
| 评审日期 | 2026-12-19 |
| 评审范围 | M1 控制面、数据面、前端门户、接口契约、CI 与部署配置 |
| 评审人 | 架构组、安全负责人 |
| 关联 Issue | D8 外部复核资源、[#81](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/81)、[#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) |

## 1. 评审方法

- 按 playbook G1–G6 自查表逐项核对。
- 代码扫描：CodeQL（Go/Java/TypeScript/Python）、Dependabot、`secret-scan`。
- 隔离与脱敏：`isolation-redaction` 作业、越权与跨租户测试。
- 合规门禁：`compliance`、`docs`、`db-migration`、`dependency-review`。
- 人工复核：认证与角色、审计链、处置回滚、指标与告警暴露面、部署配置。

## 2. 证据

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
| F-03 | 本地演示 pepper 与演示账号写入 compose | 低 | 明确仅本地使用，生产从 KMS 注入；`secret-scan` 通过 | 已接受 |
| F-04 | 真机适配器未验证，当前仅有模拟适配器 | 中 | D4 真机验证拆分至 #86，设备到位后执行并归档证据 | 跟踪中 |
| F-05 | 未开展外部渗透测试（D8 选项 A） | 中 | 记录为残余风险，上线前或重大架构变更时重新评估 | 已接受 |
| F-06 | 区域单节点中间件存在单点故障 | 中 | ADR-0007 明确备份、RPO/RTO 与关键区域升级到 3 节点 | 已缓解 |
| F-07 | 测试 profile 保留 `X-Roles` 桩请求头 | 中 | 生产 profile 禁用桩认证；上线前增加配置断言与演练 | 已缓解 |

未发现未处置的高危或严重漏洞。

## 4. 残余风险

1. 外部渗透与等保测评未执行：上线前必须完成外部评估；若客户或监管要求提前，立即启动。
2. 真机适配器未验证：在 #86 完成前，处置成功率仅代表模拟闭环。
3. 托管中间件与 IdP 的具体产品未定：SLA、密钥托管与故障切换需在采购后复核。
4. 单人运维依赖：关键操作依赖 runbook 与双人审批，值班表待补充（#85）。

## 5. D8 决策记录

- 2026-12-19 确认按选项 A 执行：M1 内部评审归档，不开展外部渗透询价与排期。
- 重新评估触发条件：正式上线、跨域/跨境策略变化、新增厂商适配器、发生安全事件、监管或客户合同要求。
- 触发后按选项 B 启动外部渗透与等保测评，新增预算与排期 Issue。

## 6. 结论

M1 内部安全评审完成，评审记录归档；仓库内无未处置的高危漏洞。真机验证与外部评估作为已知残余风险跟踪，不阻塞 M2 开发。

## 7. 参考

- `docs/playbook.md` G1–G6 自查表、§2.8 脱敏规范。
- `docs/compliance-baseline.md`。
- `docs/decision-list.md` D8。
- `docs/device-lab.md`、`docs/runbook.md`。
