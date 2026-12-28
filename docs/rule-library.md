# 初始规则库与调优方法

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-RULE-001 |
| 版本 | V1.2 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.0 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-28） |
| 发布日期 | 2026-12-28 |
| 关联文档 | README.md；docs/playbook.md；docs/runbook.md |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.1 | 2026-12-28 | 样本抽取补充控制面 BFF（`POST /api/v1/rule-samples:extract`，`rule:read` + 下游角色校验、`Idempotency-Key`、控制面 `rule.sample.extract` 审计）；数据面内部端点说明保留 | 开发者 | BFF 契约 |
| V1.2 | 2026-12-28 | 规则治理门户新增样本抽取卡片（ruleId/verdict/limit 表单、脱敏结果表格、观察员只读提示） | 开发者 | 门户页面 |

本文件定义首批 P0 初始规则库、影子运行与误报调优 SOP，对应系统设计附录 E（初始规则库与调优方法、影子模式）与 G2-11/G2-12 复审整改要求；截至 2026-12-26，首批规则、影子开关与内部脱敏样本抽取端点已开发态落地，4 周影子运行与生产误报校准归 M6-08/M6-10。

## 1. 初始 P0 规则库

规则源文件位于 `control-plane/src/main/resources/rules/initial/`，由 `InitialRuleLibraryTest` 在构建时逐条校验（Schema + 语义 + 编译）并按规则发布链路（校验、样例回归、审批、灰度/定时、ACK 对账、回滚）发布：

| 规则 ID | 名称 | 风险 | 默认动作 | 说明 |
|---|---|---|---|---|
| `R-USB-001` | 未授权 USB 存储设备接入 | HIGH | BLOCK（需审批） | 存储类设备插入且未授权 |
| `R-EDR-001` | 终端未安装或未启用 EDR 代理 | HIGH | BLOCK（需审批） | 终端心跳显示 EDR 未安装/未启用 |
| `R-PORT-001` | 终端访问高危明文管理端口 | HIGH | PORT_ISOLATE（需审批） | 非服务器访问 21/23/3389 等管理端口 |
| `R-BRUTE-001` | 短时高频认证失败疑似暴力破解 | MEDIUM | QUARANTINE（需审批） | 5 分钟内认证失败 ≥5 次 |
| `R-PATCH-001` | 在线终端补丁等级明显落后 | HIGH | BLOCK（需审批） | 在线终端补丁等级为 outdated |
| `R-TRUST-001` | 非可信终端发起认证登录 | MEDIUM | QUARANTINE（需审批） | 未受信设备尝试登录 |

规则作用域默认 `tenant=*`、`region=*`、`deviceGroup=office`；实际发布时按租户/区域/设备组裁剪并保留历史版本。新增/调整规则必须新增版本，不修改已发布版本。

运行态说明：`time_window` 支持 `size`、`agg`（count/sum/distinct/rate）与正数 `threshold`（达到阈值触发 MATCH）；`in_list` 引用名单在控制面发布校验时从区域数据面真实名单元数据确认存在/启用/生效窗口（不拉取 L3 明文条目，控制面回归评估返回 `UNKNOWN`，实际成员匹配由区域数据面 `DetectionCatalog` 完成，见 [ADR-0016](adr/0016-design-realization-deviations.md)）。

## 2. 影子运行与调优 SOP

1. **影子模式**：设置 `DETECTION_SHADOW_MODE=true`（数据面）或按发布灰度执行；规则正常评估、落 `compliance_result` 与控制/区域审计，但 `enforcement.ResultProcessor` 不生成任何自动处置动作。目标试点按附录 E 先运行至少 4 周影子模式，人工复核阻断候选。
2. **样本与误报评审**：基于脱敏结果/误报标记（`POST /api/v1/false-positives`）与控制面 BFF 样本抽取端点 `POST /api/v1/rule-samples:extract`（权限 `rule:read` 且下游数据面要求 ADMIN/OPERATOR/AUDITOR；写接口需 `Idempotency-Key`；单次上限 1000；仅返回脱敏证据摘要/设备 HMAC；控制面写 `rule.sample.extract` 审计、区域数据面写区域审计）抽样统计误报率，按 3/n 规则与置信上限评估是否满足 ≤0.1% 阻断误报目标；重点复核 `R-PORT-001`、`R-BRUTE-001` 等高噪规则。IP/MAC/邮箱字段做兜底脱敏；控制面 BFF 与门户 `/rules` 样本抽取卡片已提供（观察员只读禁用）。
3. **分层灰度**：影子通过后按 1% → 5% → 25% → 100% 灰度；任一阶段失败即暂停/回滚并保留审计与规则版本证据。
4. **调优方法**：优先收敛字段/作用域（deviceGroup/region）与阈值、补充白名单/临时放行或误报样例外，不直接放宽全局安全基线；每次调优形成新版本并记录影子/误报评审记录。
5. **Owner 与版本治理**：规则工程 Owner 负责初始规则库与调优评审，合规/产品负责人确认条款映射；发布与回滚审计复用规则发布链路（`rule.release.*`），生产误报/召回/漂移最终验收归 M6-08。

## 3. 边界

- 本初始库覆盖终端事件/状态可检出且可映射统一动作模型的 P0 场景；等保/CIS/ISO 条款模板由合规标准库（`ComplianceSeed`）提供，两者通过规则 ID/版本与 Profile 追溯关联，不互相替代。
- 初始规则库不等同于生产误报率达标；生产误报、召回、漂移与影子 4 周运行结果在 M6-08/M6-10 目标环境验收中归档。
