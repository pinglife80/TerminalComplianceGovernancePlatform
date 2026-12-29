# 验收截图索引

本目录保存设计文档版面核验证据与用户手册门户界面截图。截图均来自脱敏后的项目文档或本地演示/测试数据，不含真实 MAC、IP、主机名、令牌或个人信息；用户手册截图中的设备摘要、主机名、IP 等均为脱敏占位或测试桩。

## 一、设计文档版面核验截图

| 图号 | 文件 | 核验内容 | 来源版本 | 结论 |
|---|---|---|---|---|
| 图 1 | `01-design-4.4-5.2.png` | 4.4 数据归属、5.2 内部明文与脱敏边界 | V1.2 | 通过 |
| 图 2 | `02-design-5.6-5.9.png` | 5.6 名单加密、5.9 审计留存与分链 | V1.2 | 通过 |
| 图 3 | `03-design-7.2-data-tables.png` | 7.2 密文列与 HMAC 索引列 | V1.2 | 通过 |
| 图 4 | `04-design-8.3-8.6.png` | 8.3 脱敏与加密计算、8.6 审计链 | V1.2 | 通过 |
| 图 5 | `05-design-10.1-13.2.png` | 10.1 容量模型、13.2 测试用例 | V1.2 | 通过 |
| 图 6 | `06-design-v1.2-revision-list.png` | V1.2 复核修订清单 | V1.2 | 通过 |
| 图 7 | `07-design-toc-fixed.png` | 目录与章节编号修复 | V1.2 | 通过 |
| 图 8 | `08-design-v1.3-new-cases.png` | 13.2 新增 7 条关键用例 | V1.3 | 通过 |
| 图 9 | `09-design-v1.3-traceability.png` | 第 15 章需求追踪矩阵 | V1.3 | 通过 |
| 图 10 | `10-design-v1.4-appendix-e2.png` | 附录 E.2 上线前能力清单 | V1.4 | 通过 |
| 图 11 | `11-design-v1.4-appendix-e3-1.png` | 附录 E.3 验证方案（上） | V1.4 | 通过 |
| 图 12 | `12-design-v1.4-appendix-e3-2.png` | 附录 E.3 验证方案（下） | V1.4 | 通过 |

## 二、系统用户使用手册截图（`user-manual/`）

用户手册截图用于对应 `docs/user-manual.md` 的页面与操作指引。图 13 取自本地形态 D 登录页；图 14–39 取自 Playwright Mock 演示数据（脱敏占位），界面为真实门户组件，不代表生产数据。

| 图号 | 文件 | 核验/展示内容 | 来源 | 结论 |
|---|---|---|---|---|
| 图 13 | `user-manual/13-user-manual-login.png` | 门户登录页（未登录状态） | 本地形态 D 访问入口 | 已脱敏 |
| 图 14 | `user-manual/14-user-manual-overview.png` | 态势总览 KPI、分布、趋势与实时告警流 | 本地演示 Mock 数据 | 已脱敏 |
| 图 15 | `user-manual/15-user-manual-devices.png` | 设备资产列表与 L3 脱敏列 | 本地演示 Mock 数据 | 已脱敏 |
| 图 16 | `user-manual/16-user-manual-alerts.png` | 告警中心列表、维护窗口/抑制规则入口 | 本地演示 Mock 数据 | 已脱敏 |
| 图 17 | `user-manual/17-user-manual-alert-detail.png` | 告警详情弹窗与生命周期操作 | 本地演示 Mock 数据 | 已脱敏 |
| 图 18 | `user-manual/18-user-manual-action-approval.png` | 处置动作审批弹窗 | 本地演示 Mock 数据 | 已脱敏 |
| 图 19 | `user-manual/19-user-manual-rules.png` | 规则治理页面与发布区域 | 本地演示 Mock 数据 | 已脱敏 |
| 图 20 | `user-manual/20-user-manual-lists.png` | 名单管理页面与审计边界提示 | 本地演示 Mock 数据 | 已脱敏 |
| 图 21 | `user-manual/21-user-manual-audit.png` | 审计查询、验链与归档/导出区域 | 本地演示 Mock 数据 | 已脱敏 |
| 图 22 | `user-manual/22-user-manual-access.png` | 用户与权限管理只读视图 | 本地演示 Mock 数据 | 已脱敏 |
| 图 23 | `user-manual/23-user-manual-settings.png` | 系统设置与门户配置 | 本地演示 Mock 数据 | 已脱敏 |
| 图 24 | `user-manual/24-user-manual-runtime.png` | 运行与应急控制 | 本地演示 Mock 数据 | 已脱敏 |
| 图 25 | `user-manual/25-user-manual-help-menu.png` | 顶部帮助菜单（用户手册/运行手册/审计） | 本地演示 Mock 数据 | 已脱敏 |
| 图 26 | `user-manual/26-user-manual-compliance-results.png` | 检测结果列表、误报复核与改进闭环 | 本地演示 Mock 数据 | 已脱敏 |
| 图 27 | `user-manual/27-user-manual-actions.png` | 处置状态列表与待审批筛选 | 本地演示 Mock 数据 | 已脱敏 |
| 图 28 | `user-manual/28-user-manual-policies.png` | 策略管理列表、编辑与区域对账 | 本地演示 Mock 数据 | 已脱敏 |
| 图 29 | `user-manual/29-user-manual-configs.png` | 配置版本列表与草稿/发布/回滚 | 本地演示 Mock 数据 | 已脱敏 |
| 图 30 | `user-manual/30-user-manual-federation.png` | 区域态势与联邦聚合查询 | 本地演示 Mock 数据 | 已脱敏 |
| 图 31 | `user-manual/31-user-manual-autonomy.png` | 区域自治对账状态、差异与冲突 | 本地演示 Mock 数据 | 已脱敏 |
| 图 32 | `user-manual/32-user-manual-reports.png` | 运营报表查询、导出与订阅 | 本地演示 Mock 数据 | 已脱敏 |
| 图 33 | `user-manual/33-user-manual-models.png` | 模型治理列表、版本/路由与漂移 | 本地演示 Mock 数据 | 已脱敏 |
| 图 34 | `user-manual/34-user-manual-datasources.png` | 数据源与采集任务面板 | 本地演示 Mock 数据 | 已脱敏 |
| 图 35 | `user-manual/35-user-manual-list-detail.png` | 名单详情与导入/解封/撤销/轮换入口 | 本地演示 Mock 数据 | 已脱敏 |
| 图 36 | `user-manual/36-user-manual-rule-approval-record.png` | 规则发布独立审批记录弹窗 | 本地演示 Mock 数据 | 已脱敏 |
| 图 37 | `user-manual/37-user-manual-audit-export.png` | 审计归档、删除证明与导出记录 | 本地演示 Mock 数据 | 已脱敏 |
| 图 38 | `user-manual/38-user-manual-runtime-emergency.png` | 运行与应急急停操作结果 | 本地演示 Mock 数据 | 已脱敏 |
| 图 39 | `user-manual/39-user-manual-datasource-dlq.png` | 数据源死信队列筛选与重放面板 | 本地演示 Mock 数据 | 已脱敏 |

说明：

- 图 1–7 的核验对象为设计文档 V1.2 修订章节，图 8–9 为 V1.3，图 10–12 为 V1.4；图 13–25 为系统用户使用手册 V2.0 的门户界面截图，图 26–39 为 V3.0 补充的缺失页面与关键操作脱敏截图。
- PDF 渲染出现的“标题与表头在页尾、表体转下页”属分页孤行，Markdown 内容本身完整，已确认不修改文档。
- 新增截图必须按 `序号-对象-内容.png` 命名（用户手册截图置于 `user-manual/`），并补入本表；禁止提交未脱敏截图或真实生产数据。
