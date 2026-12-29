# 终端合规治理平台
# 系统设计方案

| 项 | 内容 |
|---|---|
| 文档编号 | SDS-TCGP-V1.4 |
| 版本 | V1.4 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；《单人 GitHub 敏捷开发工程指南》V2.1 |
| 归口人 | 架构组 |
| 作者 | 架构组 |
| 评审人 | 自审 + AI 复核（2026-12-26） |
| 发布日期 | 2026-12-18 |
| 关联文档 | docs/playbook.md；规范/规范索引.md；docs/m5-traceability.md；docs/runbook.md；docs/user-manual.md |
| 修订日期 | 2026-12-18 |
| 编制依据 | GB/T 8567-2006、IEEE 1016-2009、GB/T 22239-2019、ISO/IEC 27001:2022 |
| 密级 | 内部 |
| 变更控制 | 任何变更须经架构评审委员会批准，同步更新版本号与需求追踪矩阵 |
| 状态说明 | 正式发布（修订版） |

---

## 文档修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.0 | 2026-12-18 | 首次发布 | 架构组 | 设计基线 |
| V1.1 | 2026-12-18 | 依据设计评审意见修订 9 项问题，详见"问题修订清单" | 架构组 | 设计基线 |
| V1.2 | 2026-12-18 | 复核 REV-02/03/07 涉及的数据模型与安全模型，落地 P1-1~P1-6、P2-1~P2-5 | 架构组 | 设计基线 |
| V1.3 | 2026-12-18 | 补充复核缺口用例 7 条，并同步需求追踪矩阵与设计质量核对表 | 架构组 | 设计基线 |
| V1.4 | 2026-12-18 | 新增附录E 上线前能力与验证计划，并同步目录与设计质量核对表 | 架构组 | 设计基线 |
| V1.4 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.4 | 2026-12-27 | 前端技术栈基线同步为 React 19 / Ant Design 6 / Vite 8（ADR-0017） | 开发者 | 设计基线 |
| V1.4 | 2026-12-27 | 同步运维管理手册 V2.0 与系统用户使用手册 TCGP-UM-001：读者对象、值班配套手册、交付物与文档验收口径 | 开发者 | 设计基线 |
| V1.4 | 2026-12-28 | 手册重构同步：运维管理手册 V3.0、系统用户使用手册 V2.0，开发态功能与验证记录迁至 docs/dev-verification-records.md 并同步历史引用 | 开发者 | 设计基线 |
| V1.4 | 2026-12-29 | 控制面技术栈基线同步为 Java 17 + Spring Boot 4.2.1（ADR-0018） | 开发者 | 设计基线 |

## 问题修订清单

| 编号 | 问题 | 修订位置 | 修订结论 |
|---|---|---|---|
| REV-01 | 审计留存期口径不一致（3.3、5.9 为 180 天，7.5 为 3 年） | 3.3、5.9、7.5 | 统一为"在线热数据 180 天 + WORM 归档默认 3 年（可配 1/3 年）" |
| REV-02 | 终端明细归属不清，与"数据不出区域、中心不存原始事件"冲突 | 4.4.1、4.4.3、7.2 | 明确终端、指纹、检测、执行、告警明细仅存区域；中心仅存脱敏聚合与 HMAC 标识，全局检索走联邦下推 |
| REV-03 | 敏感字段加密后无法进行 CIDR、正则与名单匹配 | 8.3 | 增加"区域内解密计算 + 静态加密 + 跨域脱敏"三层策略，中心不执行匹配 |
| REV-04 | Kafka 分区公式结果（10）与结论（128）不一致 | 10.1 | 公式引入单分区消费能力，示例修正为 64 分区、可扩容至 128 |
| REV-05 | 中心控制面容量未建模（目标 20 区域） | 10.1 | 增加中心侧容量模型与资源建议 |
| REV-06 | `action.command.v1`、`action.result.v1` 的生产与消费方表述重叠 | 5.7、6.3 | 明确"执行编排"与"设备执行器"两层职责及事件方向 |
| REV-07 | 未覆盖 MAC 随机化、IPv6 隐私地址与 NAT 场景 | 2.6、5.3 | 调整候选键优先级，排除本地管理位 MAC、IPv6 隐私地址与 NAT 后地址作为稳定键 |
| REV-08 | 关键测试用例仅 12 条，覆盖不足 | 13.2 | 补充 14 条关键用例，并明确每条 FR 至少对应 1 条用例 |
| REV-09 | 规则 DSL 仅有示例，缺少语法规范 | 附录D | 新增 EBNF 语法、算子与校验规则，明确 JSON Schema 为唯一校验源 |

## V1.2 复核修订清单

| 编号 | 复核问题 | 修订位置 |
|---|---|---|
| P1-1 | 中心不应保存单设备摘要，全球视图改用聚合指标与联邦下推 | 4.4.1、4.4.2、4.4.3、7.2、10.1 |
| P1-2 | 明确内部受控明文与对外脱敏视图的边界，脱敏不作用于检测输入 | 5.2、8.3 |
| P1-3 | HMAC 盐改为按租户与区域派生，补齐加密擦除范围 | 4.4.3、5.2、8.3、8.5 |
| P1-4 | 审计哈希链按数据域分链，新增链域与序号 | 5.9、7.2、8.6 |
| P1-5 | 统一 device_id 候选键优先级并补充不可逆派生规则 | 1.3、3.2.2、5.3 |
| P1-6 | 设备表改用密文列与 HMAC 索引列，修正唯一约束 | 7.2 |
| P2-1 | 保留期按业务明细、审计热数据、资产记录分类定义 | 4.4.1、5.9、7.5 |
| P2-2 | 名单 L3 值采用按区域 KEK 封装的信封加密 | 5.6、8.3 |
| P2-3 | 补充 DEK 轮换、KEK 迁移与懒重加密策略 | 8.4 |
| P2-4 | 802.1X 账号不作为独立稳定键，补充 user_bound 语义与用例 | 5.3、13.2 |
| P2-5 | 统一敏感字段密文/HMAC 列约定与审计链域字段 | 7.2 |

---

## 目录

- 文档修订记录
- 问题修订清单
- V1.2 复核修订清单

1. 引言
2. 系统概述
3. 需求分析
4. 总体架构设计
5. 详细设计
6. 接口设计
7. 数据设计
8. 安全设计
9. 可靠性与容错设计
10. 性能与容量设计
11. 可观测性与运维设计
12. 部署设计
13. 测试与验收设计
14. 实施计划、团队与风险管理
15. 需求追踪矩阵

- 附录A 术语表
- 附录B 设计质量核对表
- 附录C 编制依据
- 附录D 规则 DSL 语法规范
- 附录E 上线前能力与验证计划

---

## 1. 引言

### 1.1 编写目的

本文档定义"终端合规治理平台"（以下简称"平台"）的完整系统设计，作为需求评审、开发实现、测试验收、部署运维与版本演进的统一设计基线。文档覆盖业务需求、总体架构、模块设计、接口与数据契约、安全与可靠性、性能容量、部署实施、测试验收与项目治理。

### 1.2 范围

**在范围内**

- 多源终端数据采集与标准化：网络设备、认证系统、地址服务、流量、主机侧工具。
- 终端身份归一与被动指纹识别。
- 合规规则、策略、名单的建模、发布与治理。
- 合规检测、风险分级、告警运营与处置编排。
- 网络侧执行（交换机 ACL、防火墙策略、隔离 VLAN、限速）与准入联动（802.1X/MAB/Portal、RADIUS CoA、DHCP 强制）。
- 全球多区域部署、中心统一治理、区域离线自治。
- 行为基线分析（分组建模、灰度上线）。
- 审计、报表、门户与开放接口。

**不在范围内**

- 终端 Agent 的安装、补丁与软件分发（仅预留接入契约）。
- 终端杀毒与 EDR 能力实现（作为数据源接入）。
- 硬件采购与机房建设（仅给出容量与部署要求）。
- 身份源（AD/LDAP）自身的建设与运维。

### 1.3 术语与缩略语

| 术语 | 说明 |
|---|---|
| TCGP | 终端合规治理平台（Terminal Compliance Governance Platform），本文档编号前缀 |
| 控制面 | 全局治理与编排，负责规则、策略、权限、节点、审计与模型治理 |
| 数据面 | 区域内的采集、处理、检测与执行链路 |
| 区域自治 | 中心不可达时，区域按最后已知配置独立运行并可在恢复后对账 |
| 规则 DSL | 面向合规场景的结构化规则描述（YAML/JSON），编译为规则引擎可执行单元 |
| 名单 | 黑白名单数据，支持精确、模式、正则、CIDR 匹配与生效窗口 |
| 指纹 | 从 UA、TLS JA3、DHCP、SNMP 等提取的设备特征属性 |
| device_id | 终端稳定标识，按 5.3 候选键优先级生成不可逆摘要：全局唯一 MAC > 802.1X 证书指纹 > 设备证明后的账号 > ip:hostname > SNMP sysName |
| 期望状态 / 实际状态 | 控制面下发的配置版本 / 区域实际生效版本，用于对账 |
| Outbox | 与业务事务同库落盘的事件发件箱，保证"写库即发事件" |
| 错误预算 | 基于 SLO 的允许失败额度，驱动发布与变更管控 |
| CoA | RADIUS Change of Authorization，用于会话策略动态变更 |
| MAB | MAC Authentication Bypass，基于 MAC 的准入认证 |
| EPS | Events Per Second，每秒事件数 |
| WORM | Write Once Read Many，一次写入多次读取的归档存储 |

### 1.4 编制依据

1. GB/T 8567-2006《计算机软件文档编制规范》
2. IEEE 1016-2009《软件设计描述》
3. GB/T 22239-2019《信息安全技术 网络安全等级保护基本要求》
4. ISO/IEC 27001:2022《信息安全管理体系》
5. CIS Controls v8
6. CloudEvents 1.0、OpenAPI 3.0、Protocol Buffers Language Guide
7. Google SRE Workbook、AWS Well-Architected Framework

### 1.5 读者对象

架构师、开发工程师、测试工程师、SRE/运维工程师、安全与合规人员、最终用户与业务支持人员、管理员、项目经理、评审专家。

### 1.6 文档约定

- 需求编号：`FR-<域>-<序号>`、`NFR-<类别>-<序号>`；用例编号 `UC-<序号>`；设计决策 `ADR-<序号>`；测试用例 `TC-<域>-<序号>`。
- 关键词：**必须**（强制）、**应**（推荐）、**可**（可选）。
- 时间统一使用 UTC 存储、本地时区展示；数值指标未标注时均为生产环境目标值。

---

## 2. 系统概述

### 2.1 业务背景与挑战

企业终端合规治理普遍面临五类问题：

1. **数据源割裂**：交换机、认证系统、DHCP/DNS、流量与主机工具各自为政，终端画像不完整，判定依据不足。
2. **规则不可运营**：规则硬编码或以纯文本存放，缺少版本、校验、灰度、回滚与回归样例，变更风险高。
3. **处置不闭环**：能够下发阻断，但无法验证是否生效，失败后无补偿，形成"以为封了其实没封"的盲区。
4. **全球化治理缺失**：跨区域时延、数据主权、区域差异化策略难以兼顾，单集群架构无法支撑多区域。
5. **交付不可控**：缺少量化容量模型、测试门禁、灾备与变更安全机制，上线与扩容依赖个人经验。

### 2.2 系统定位与目标

平台定位为**"中心治理、区域自治、闭环处置"的终端合规治理基础设施**，同时支撑准入控制与合规运营两类目标：

- **准入控制**：多源接入、统一画像、名单治理、可靠下发、失败可回滚。
- **合规运营**：多区域部署、合规检测、告警运营、可视化、行为基线、审计取证。

**可度量目标**

| 目标 | 指标 | 目标值 |
|---|---|---|
| 检测时效 | 事件入管道到生成检测结果 P95 | ≤ 10s |
| 处置时效 | 决策到设备生效 P95 | ≤ 5s |
| 控制可靠性 | 指令下发成功率（含重试） | ≥ 99% |
| 平台可用性 | 核心 API 月度可用性 | ≥ 99.95% |
| 识别准确性 | 设备类型识别准确率 | ≥ 95% |
| 规模 | 单平台终端数 / 区域数 | ≥ 100,000 / ≥ 20 |
| 误阻断 | 误阻断率 | ≤ 0.1% |
| 数据恢复 | RPO / RTO | ≤ 5min / ≤ 30min |

### 2.3 干系人

| 干系人 | 关注点 |
|---|---|
| 安全运营中心 | 告警准确性、处置效率、取证完整性 |
| 网络运维 | 设备兼容性、变更安全、故障影响面 |
| 区域管理员 | 区域策略自主、断网可用、操作简便 |
| 合规与审计 | 标准映射、留存期限、不可篡改 |
| 平台研发与 SRE | 可测试、可观测、可回滚、容量可控 |
| 管理层 | 成本、上线节奏、风险可控 |

### 2.4 运行环境

- 中心：Kubernetes 1.26+（或等价容器平台），Linux x86_64/ARM64。
- 区域：Kubernetes 或 K3s；资源受限场景支持单机容器编排。
- 网络设备：支持 SSH/CLI、NETCONF/YANG、REST API 的交换机与防火墙；支持 RADIUS/DHCP 的准入基础设施。
- 客户端：Chrome/Edge 最近两个大版本。

### 2.5 设计约束

1. 不自行实现分布式共识算法，依赖成熟选主与主备组件。
2. 原始数据默认不出区域；跨域仅同步控制指令、聚合指标与审计摘要，明细查询采用下推方式且结果脱敏。
3. 所有对外接口必须版本化，并向后兼容至少一个大版本。
4. 控制面与数据面不得共享数据库；跨域只通过 API 或事件交互。
5. 高风险动作（阻断、隔离）必须具备审批、生效窗口与回滚能力。
6. 单区域断网时，准入判定与处置能力不得中断。

### 2.6 假设与依赖

- 区域具备稳定内网与 NTP 同步，设备时钟偏差不超过 5 秒。
- 依赖企业既有 AD/LDAP、PKI、对象存储与日志平台。
- 网络设备具备配置回读能力；不支持回读的设备降级为"下发即视为生效"并标注置信度。
- 终端 MAC 可能启用随机化（本地管理位置 1），IPv6 可能使用隐私地址；平台不以这类地址作为稳定标识（见 5.3）。

---

## 3. 需求分析

### 3.1 需求组织

功能需求按能力域编号：接入与标准化（ING/NRM）、身份与指纹（IDN）、检测（DET）、策略与名单（POL）、处置执行（ENF）、告警审计报表（ALT/AUD/RPT）、智能与治理（AI/GOV/OBS/POR）。优先级 P0（必须）、P1（应）、P2（可），对应 3.5 发布批次。

### 3.2 功能需求

#### 3.2.1 接入与标准化

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-ING-01 | 支持 Syslog（RFC5424，UDP/TCP/TLS）、SNMP v1/v2c/v3、DHCP、DNS、RADIUS 计费、TACACS+、AD/LDAP、NetFlow/IPFIX/sFlow 的原生接入 | P0 |
| FR-ING-02 | 提供插件化协议处理器 SPI，支持注册、启停、状态查询与配置热更新 | P0 |
| FR-ING-03 | 提供兼容适配器接入 Prometheus（抓取与 Remote Write）、Telegraf、OpenTelemetry、Fluentd、Vector、Logstash、HTTP/Webhook、自定义 SDK、CEF/LEEF | P0 |
| FR-ING-04 | 支持 Pull、Push、Hybrid 三种采集模式，可按数据源独立配置调度与限流 | P0 |
| FR-ING-05 | 支持第三方采集工具（Zeek/Suricata/Filebeat）以旁路容器方式接入，平台不托管其进程 | P1 |
| FR-ING-06 | 对每个数据源实施连接级限流、并发上限与背压保护，超限丢弃数据但保留统计与告警 | P0 |
| FR-ING-07 | 提供采集任务管理：任务创建、启停、立即执行、执行记录与失败重试，支持 Cron 与批量参数 | P1 |
| FR-NRM-01 | 提供字段映射、单位换算、时区归一、枚举归一 | P0 |
| FR-NRM-02 | 支持敏感字段脱敏（MAC/IP/主机名/账号），策略可配置 | P0 |
| FR-NRM-03 | 为每条标准化事件输出质量分（完整度、时效性、来源可信度） | P1 |
| FR-NRM-04 | 解析失败进入死信队列并保留原始样本与失败原因，支持重放 | P0 |

#### 3.2.2 身份与指纹

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-IDN-01 | 以 `device_id` 作为终端唯一标识，按 5.3 候选键优先级生成（全局唯一 MAC > 802.1X 证书指纹 > 设备证明后的账号 > ip:hostname > SNMP sysName），支持人工合并与拆分 | P0 |
| FR-IDN-02 | 按来源可信度融合身份字段，冲突按权重与时间衰减裁决 | P0 |
| FR-IDN-03 | 支持 UA、TLS JA3、DHCP、SNMP 等被动指纹提取，输出设备类型与置信度 | P0 |
| FR-IDN-04 | 维护终端在线状态（默认 5 分钟窗口）、IP/MAC 绑定历史与 IP 池 | P0 |
| FR-IDN-05 | 提供指纹库运营能力：新增指纹、误识别复核、准确率统计 | P1 |

#### 3.2.3 检测、策略与名单

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-DET-01 | 提供结构化规则 DSL（条件、阈值、时间窗、名单引用、动作），编译为规则引擎执行单元 | P0 |
| FR-DET-02 | 规则支持版本、校验、样例回归、审批、灰度、回滚与停用 | P0 |
| FR-DET-03 | 规则函数库提供 `ip_in_range`、`mac_oui`、`in_list`、`today/now/ago` 与时间窗聚合 | P0 |
| FR-DET-04 | 输出合规结果（通过/不通过/未知）、风险级别、命中证据与规则版本 | P0 |
| FR-DET-05 | 支持规则执行成本排序与超时保护，单规则超时不得阻塞整体评估 | P1 |
| FR-POL-01 | 策略与规则解耦：策略定义"对谁、在哪个区域、命中后做什么" | P0 |
| FR-POL-02 | 策略支持区域、设备组作用域、优先级与生效窗口 | P0 |
| FR-POL-03 | 名单支持精确、模式、正则、CIDR 四种匹配类型 | P0 |
| FR-POL-04 | 名单支持增删改查、批量导入（CSV/Excel/JSON，CREATE/UPDATE/SKIP）与导出 | P0 |
| FR-POL-05 | 支持自动拉黑（IDS 威胁、行为异常、合规失败、人工/API）与动态解封 | P0 |
| FR-POL-06 | 名单支持区域作用域、生效窗口（临时放行）与缓存失效联动 | P0 |

#### 3.2.4 处置执行

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-ENF-01 | 提供统一动作模型：BLOCK/ALLOW/QUARANTINE/RATE_LIMIT/PORT_ISOLATE/VLAN_MOVE | P0 |
| FR-ENF-02 | 支持主流交换机（Cisco IOS/NX-OS、H3C、华为 VRP、Arista、Juniper）与防火墙（PAN-OS、FortiGate、Check Point、华为 USG、Hillstone）适配 | P0 |
| FR-ENF-03 | 指令带 `command_id` 幂等，支持指数退避重试（含抖动）、死信队列、熔断与尝试链 | P0 |
| FR-ENF-04 | 执行后回读校验，失败触发补偿回滚并告警 | P0 |
| FR-ENF-05 | 高风险动作支持审批、双人复核、生效窗口与自动到期 | P0 |
| FR-ENF-06 | 支持准入联动：802.1X/MAB/Portal、RADIUS CoA、DHCP 强制、隔离 VLAN | P0 |
| FR-ENF-07 | 支持设备配置快照、差异比对与一键恢复 | P1 |

#### 3.2.5 告警、审计与报表

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-ALT-01 | 业务告警具备状态机 NEW→ACK→ESCALATED→RESOLVED→CLOSED | P0 |
| FR-ALT-02 | 支持升级策略（阈值分钟、渠道、升级对象）与通知渠道（邮件/Webhook/短信，可扩展） | P0 |
| FR-ALT-03 | 支持告警聚合、抑制、静默与维护窗口 | P1 |
| FR-ALT-04 | 平台运维告警（节点离线、积压、错误率、证书到期、磁盘）纳入统一告警中心 | P0 |
| FR-AUD-01 | 记录操作审计（前后快照、变更字段、结果、请求/会话 ID、UA） | P0 |
| FR-AUD-02 | 记录数据审计（检测、处置、名单变更、模型发布） | P0 |
| FR-AUD-03 | 审计查询支持时间、用户、动作、资源、结果、模糊与组合过滤 | P0 |
| FR-AUD-04 | 审计支持冷热分层、WORM 归档、留存策略与防篡改校验 | P1 |
| FR-RPT-01 | 提供合规率、覆盖率、处置率、误报率、区域对比报表与导出 | P1 |
| FR-RPT-02 | 支持报表订阅与定时推送 | P2 |

#### 3.2.6 智能、治理与门户

| 编号 | 需求 | 优先级 |
|---|---|---|
| FR-AI-01 | 按设备类型/角色/区域分组构建行为基线（自编码器 + 孤立森林） | P1 |
| FR-AI-02 | 训练与推理分离，模型注册、版本、签名与指标留档 | P1 |
| FR-AI-03 | 模型支持按设备组灰度、回滚与漂移监控 | P1 |
| FR-AI-04 | 模型异常默认只产生告警，不直接自动阻断 | P0 |
| FR-GOV-01 | 支持租户、区域、设备组三级数据域隔离 | P0 |
| FR-GOV-02 | 提供 RBAC + 数据域 scope 授权模型，权限点覆盖全部资源 | P0 |
| FR-GOV-03 | 认证支持 OIDC/OAuth2、LDAP/AD、本地账号与 API Key | P0 |
| FR-GOV-04 | 支持节点注册、心跳、健康检查、版本上报与下线 | P0 |
| FR-GOV-05 | 配置、规则、策略版本化，支持全量、增量、灰度、定时下发与对账 | P0 |
| FR-GOV-06 | 提供合规标准库（等保2.0/CIS/ISO 27001 条款到规则模板），支持裁剪与版本化 | P1 |
| FR-GOV-07 | 支持中心对区域明细的联邦查询：查询下推、明细不出域、结果按权限脱敏且不落中心库 | P0 |
| FR-OBS-01 | 提供指标、结构化日志与全链路追踪，`trace_id` 贯穿 HTTP/gRPC/消息 | P0 |
| FR-OBS-02 | 提供 SLO 看板、错误预算与基于 SLO 的告警 | P1 |
| FR-POR-01 | 门户提供全球态势、区域视图、设备、规则、策略、名单、告警、报表、审计、用户管理页面 | P0 |
| FR-POR-02 | 门户支持品牌、主题、文案可配置化 | P2 |
| FR-POR-03 | 门户支持实时推送与断线重连（WebSocket） | P1 |

### 3.3 非功能需求

| 编号 | 类别 | 需求 | 目标值 | 验证方式 |
|---|---|---|---|---|
| NFR-PERF-01 | 性能 | 检测时延（入管道→结果） | P95 ≤ 10s，P99 ≤ 30s | 压测 + 生产 SLO |
| NFR-PERF-02 | 性能 | 处置时延（决策→设备生效） | P95 ≤ 5s | 压测 + 设备回读 |
| NFR-PERF-03 | 性能 | 单区域事件吞吐 | ≥ 50,000 EPS（可水平扩展） | 压测 |
| NFR-PERF-04 | 性能 | API 读接口时延 | P95 ≤ 300ms | 压测 |
| NFR-PERF-05 | 容量 | 单平台终端 / 区域 | ≥ 100,000 / ≥ 20 | 容量模型 + 压测 |
| NFR-AVL-01 | 可用性 | 核心 API 月度可用性 | ≥ 99.95% | SLO 统计 |
| NFR-AVL-02 | 可用性 | 区域断网自治时长 | ≥ 72h | 故障演练 |
| NFR-AVL-03 | 可用性 | 单节点故障恢复 | RTO ≤ 30min，RPO ≤ 5min | 演练 |
| NFR-REL-01 | 可靠性 | 控制指令不重复生效 | 幂等命中率 100% | 故障注入 |
| NFR-REL-02 | 可靠性 | 消息不丢失（允许重复） | 丢失率 0（至少一次） | 混沌测试 |
| NFR-SEC-01 | 安全 | 全链路加密 | mTLS/TLS 1.3 | 扫描 + 评审 |
| NFR-SEC-02 | 安全 | 高危漏洞修复时长 | ≤ 7 天 | 漏洞管理 |
| NFR-SEC-03 | 安全 | 审计留存 | 在线热数据 180 天；WORM 归档默认 3 年（可配 1/3 年） | 抽查 |
| NFR-CMP-01 | 合规 | 数据不出区域（可配置） | 100% 符合 | 合规审计 |
| NFR-MNT-01 | 可维护性 | 平均恢复时间 MTTR | ≤ 30min | 演练 |
| NFR-MNT-02 | 可维护性 | 核心域单元测试覆盖率 | ≥ 70% | CI |
| NFR-MNT-03 | 可维护性 | 变更可回滚 | 100% 具备回滚方案 | 发布评审 |
| NFR-EXT-01 | 可扩展性 | 新增采集协议/设备型号 | 仅新增插件，不改核心 | 架构评审 |
| NFR-PRT-01 | 可移植性 | 支持 K8s 1.26+ 与 K3s | 双环境部署验证 | 部署测试 |
| NFR-I18N-01 | 国际化 | 时区、编码、多语言 | UTC 存储、本地展示、中英双语 | 功能测试 |
| NFR-COST-01 | 成本 | 单终端年化基础设施成本 | 可核算、可优化 | 成本评审 |

### 3.4 关键用例

#### UC-01 终端接入合规判定与自动处置

- **参与者**：网络设备、认证系统、检测服务、执行服务、安全分析员。
- **前置条件**：区域数据面在线，规则与策略版本已生效。
- **主流程**：
  1. 交换机、DHCP 或认证系统上报终端事件。
  2. 平台标准化并归一身份，补全指纹。
  3. 规则引擎评估，产出"不合规（高风险）"及证据。
  4. 策略命中"隔离 VLAN"，生成 `command_id`，校验审批要求。
  5. 执行适配器下发，回读校验后记录生效。
  6. 生成告警并通知区域管理员，写入审计。
- **异常流**：
  - 4a 需人工确认：进入待办，超时按策略升级。
  - 5a 设备不可达：重试后入死信队列并告警，标记"处置未生效"。
  - 5b 回读不一致：补偿回滚，告警并转人工。
- **后置条件**：终端状态、处置记录与审计均可查询。

#### UC-02 规则灰度发布与回滚

- **主流程**：编辑 DSL → 静态校验 → 样例回归 → 审批 → 生成版本与校验和 → 按区域/设备组 5% 灰度 → 区域确认 → 观察窗口（错误率、误报率）→ 全量 → 归档。
- **异常流**：灰度期指标越界 → 自动暂停 → 回滚上一版本 → 通知规则负责人。

#### UC-03 区域断网自治与恢复对账

- **主流程**：检测到中心不可达 → 切换自治模式（使用本地规则、策略、名单缓存）→ 本地检测与处置继续 → 事件与审计写入本地缓冲 → 网络恢复 → 按版本对账 → 补传结果 → 冲突项人工确认。
- **约束**：自治期高风险动作仍受本地审批与生效窗口约束。

#### UC-04 名单临时放行与到期回收

- **主流程**：管理员为供应商设备申请临时放行（区域 + 设备组 + 时间窗）→ 审批 → 写入名单并设置到期时间 → 规则缓存失效 → 到期自动失效并通知。

#### UC-05 误报复核与解封

- **主流程**：分析员标记误报 → 触发规则与名单复盘 → 名单误命中则动态解封并记录原因 → 反馈至样例库 → 生成改进项。

#### UC-06 审计取证

- **主流程**：审计员按时间、对象、操作检索 → 查看前后快照与证据链 → 导出（水印 + 审批 + 签名）→ 系统记录导出审计。

#### UC-07 全球态势与区域下钻

- **主流程**：中心管理员查看全球合规率与告警热力 → 下钻区域 → 查看设备与处置明细；权限与数据域校验贯穿全过程。

#### UC-08 模型灰度上线与漂移处置

- **主流程**：离线训练 → 模型注册（指标、签名）→ 按设备组灰度推理 → 对比误报率 → 全量 → 漂移越界则回滚。

### 3.5 发布批次

| 批次 | 范围 | 目标 |
|---|---|---|
| R1（MVP） | 接入、标准化、身份、检测、策略名单核心；执行基础能力；告警；审计；治理；可观测；门户基础 | 单区域闭环可用 |
| R2 | 多区域与自治、名单高级能力、审计归档、报表、准入联动 | 全球化与合规运营 |
| R3 | 行为基线、标准库、SLO 与灾备、门户定制、成本优化 | 智能化与规模化 |

---

## 4. 总体架构设计

### 4.1 设计原则

**分布式架构原则**

| 原则 | 落地方式 |
|---|---|
| 控制面与数据面分离 | 中心只做治理与编排；采集、检测、执行下沉区域 |
| 无状态优先 | 业务服务无状态，状态外置到 PG/Redis/Kafka；有状态组件托管化 |
| 至少一次 + 幂等 = 有效一次 | 消息带 `event_id`，消费侧去重；指令带 `command_id` |
| 显式失败 | 统一错误码、失败状态机、死信队列、尝试链、`trace_id` 全链路 |
| 背压与隔离 | 独立消费组与限流；按区域/租户隔离连接池与线程池 |
| 超时预算与重试抖动 | 逐跳递减超时；指数退避 + 抖动；禁止无界重试 |
| 可逆性 | 规则、策略、配置版本化，支持一键回滚；数据库 expand-contract |
| 数据本地性 | 区域本地存储与计算；跨域仅控制与聚合 |
| 优雅降级 | 中心失联时区域自治；依赖不可用时按降级矩阵运行 |
| 演进式架构 | 新能力并行上线，按区域/租户灰度切流，保留回切开关 |

**软件工程原则**

- **单一职责与限界上下文**：接入、识别、检测、策略、执行、告警、审计、分析各自独立，禁止跨上下文直连数据库。
- **依赖倒置与开闭原则**：采集适配器、指纹提取器、控制适配器、通知渠道、模型推理均通过 SPI 扩展，新增厂商或协议不改核心。
- **契约优先**：对外 OpenAPI 3.0，对内 Protobuf + gRPC，事件遵循 CloudEvents；契约变更必须向后兼容。
- **配置外置**：遵循 12-Factor，环境差异由 ConfigMap/Secret 注入，镜像不可变。
- **最小复杂度**：不引入服务网格、不做跨域双写、不实现分布式事务，以最小复杂度满足当前规模。

### 4.2 逻辑架构

#### 4.2.1 分层

| 层 | 组成 | 职责 | 禁止事项 |
|---|---|---|---|
| 体验层 | Web 门户、BFF、开放 API | 展示、聚合、鉴权入口 | 不承载业务规则 |
| 控制面 | 治理服务、运营服务 | 配置、规则、策略、权限、节点、审计、模型治理 | 不直接访问区域数据库 |
| 数据面 | 区域控制、处理服务、事件管道 | 采集、标准化、识别、检测、执行编排 | 不回写中心业务库 |
| 接入与执行层 | 协议插件、兼容适配器、设备适配器 | 协议解析、设备配置下发 | 不含业务判定逻辑 |
| 基础设施层 | Kafka、PG、TSDB、Redis、ES、对象存储、K8s | 存储与运行 | 业务不得直连他域实例 |

#### 4.2.2 限界上下文

| 上下文 | 核心聚合 | 上游依赖 | 下游消费者 |
|---|---|---|---|
| 接入 Ingestion | DataSource、Connector | 无 | 标准化 |
| 标准化 Normalization | MappingRule、RawEvent | 接入 | 身份 |
| 资产身份 Identity | Device、Fingerprint、IpBinding | 标准化 | 检测、门户 |
| 检测 Detection | Rule、RuleVersion、ComplianceResult | 身份、策略 | 执行、告警 |
| 策略名单 Policy | Policy、PolicyScope、ListEntry | 身份（作用域解析） | 检测、执行 |
| 执行 Enforcement | Action、Command、Attempt | 检测、策略 | 告警、审计 |
| 告警 Alerting | Alert、Escalation | 检测、执行、平台 | 通知、门户 |
| 审计 Audit | AuditRecord、ExportTask | 全上下文（只读事件） | 门户 |
| 行为分析 Analytics | FeatureSet、Model、Score | 身份、检测 | 告警 |
| 治理 Governance | Tenant、Region、User、Role、Node、ConfigVersion | 无 | 全上下文 |
| 可观测 Observability | SLO、Metric、Trace | 全上下文 | 门户、告警 |

**依赖规则**：同层通过异步事件解耦；禁止跨上下文同步读库；跨层只允许自上而下调用 API，自下而上只发事件。

### 4.3 运行架构

```
[终端 / 网络设备 / 认证系统 / 主机工具]
        │ 采集（Syslog / SNMP / DHCP / NetFlow / API / 文件）
        ▼
┌──────────────── 区域数据面（独立故障域）────────────────┐
│ 接入层（按协议独立部署，水平扩展）                        │
│   → Kafka：raw → normalized → identity → detected        │
│   → action.commands → action.results → alert/audit       │
│ 处理层（标准化 / 身份 / 检测 / 执行编排，按消费组扩容）    │
│ 存储：区域 PG · TimescaleDB · Redis · 对象存储 · ES       │
└───────────────┬───────────────────────────┬─────────────┘
                │ 控制通道（Kafka 跨域镜像，受控）
                │ 管理通道（mTLS REST：注册/心跳/健康/急停）
┌───────────────▼───────────────────────────▼─────────────┐
│ 中心控制面（多副本、无状态服务 + PG 主备 + Redis + 对象存储）│
│ 门户/BFF · API 网关 · 治理/运营服务 · 模型注册 · 报表     │
└──────────────────────────────────────────────────────────┘
```

**故障域**：区域故障不影响其他区域与中心只读能力；中心故障不影响区域自治；单消息分区故障由副本接管。

**通道职责**

| 通道 | 协议 | 内容 | 频率 |
|---|---|---|---|
| 控制通道 | Kafka 跨域镜像 | 规则/策略/名单版本、聚合指标、审计摘要 | 事件驱动 |
| 管理通道 | mTLS REST/gRPC | 节点注册、心跳、健康、急停、配置拉取 | 心跳 30s |
| 执行通道 | mTLS（SSH/NETCONF/REST） | 设备配置下发与回读 | 按需 |
| 展示通道 | HTTPS/WSS | 门户与实时推送 | 持续 |
| 查询通道 | mTLS REST（中心 → 区域查询代理） | 设备、处置、告警明细的下推查询；明细不出区域，中心只接收脱敏结果 | 按需 |

### 4.4 数据架构

#### 4.4.1 存储职责

| 存储 | 内容 | 保留 | 禁止 |
|---|---|---|---|
| PostgreSQL（中心） | 租户、区域、用户、角色、权限、节点、规则、策略、名单（L3 值加密）、模型元数据、审计索引、区域聚合指标 | 长期 | 不存原始事件、终端明细、单设备摘要与明文敏感字段 |
| PostgreSQL（区域） | 区域配置副本、终端与指纹、身份历史、检测结果、执行与告警明细、区域审计缓冲、名单缓存 | 业务明细 30–90 天；审计热数据 180 天；资产记录长期归档 | 不存全量原始日志 |
| TimescaleDB | 检测结果、指标、控制动作时序、指纹时序 | 30–90 天 | 不做全文检索 |
| Elasticsearch | 原始日志检索、错误检索 | 7–30 天 | 不作为主数据源 |
| 对象存储 | 原始包、归档、模型文件、导出文件 | 7 天–3 年（可配） | 不存在线事务数据 |
| Redis | 缓存、分布式锁、去重、限流、会话 | TTL 驱动 | 不作为唯一持久化 |

#### 4.4.2 数据流与派生

- 单一写入口：配置类数据只写中心 PG，区域保留只读副本。
- 事件派生：`raw → normalized → identity → detected → action → audit`，每级可独立重放。
- 派生数据（报表、指标、聚合）由事件计算，不反向修改源数据。
- 明细查询：中心不复制区域明细，采用查询下推（中心代理请求、区域执行、结果脱敏返回），保证数据主权与查询时效的平衡。
- 中心不持久化单设备摘要：全球态势与区域对比仅使用区域上报的聚合指标；设备级下钻必须走联邦查询，结果脱敏且不落中心库。

#### 4.4.3 数据分级与流向

| 级别 | 示例 | 存储位置 | 跨域 |
|---|---|---|---|
| L1 公开 | 规则模板、标准库 | 中心 | 允许 |
| L2 内部 | 设备类型、合规聚合结果 | 中心 + 区域 | 允许（脱敏聚合） |
| L3 敏感 | MAC、IP、主机名、账号 | 区域本地（静态加密）；中心仅存区域作用域 HMAC 标识（不存单设备摘要） | 禁止明文跨域 |
| L4 高敏 | 原始报文、认证凭据 | 区域本地 | 禁止 |

### 4.5 技术选型

| 领域 | 选型 | 理由 | 备选 |
|---|---|---|---|
| 控制面语言 | Java 17 + Spring Boot 4.2.1（ADR-0018） | 生态成熟、规则引擎原生支持 | Go |
| 数据面语言 | Go 1.26 | 高并发采集与适配、部署简单 | Rust、Java |
| 算法 | Python 3.11 + PyTorch/ONNX | 训练生态成熟 | — |
| 消息 | Kafka 3.6+ | 削峰、回放、跨域镜像 | Pulsar |
| 关系库 | PostgreSQL 15 + Patroni | 事务与生态、主备成熟 | MySQL |
| 时序库 | TimescaleDB 2.11+ | 与 PG 同栈、压缩与连续聚合 | ClickHouse |
| 检索 | Elasticsearch 8.11 | 日志检索成熟 | OpenSearch |
| 契约注册 | Schema Registry（Confluent 或 Apicurio） | 事件与 RPC 契约的唯一源，提供兼容性校验 | 自建校验脚本 |
| 缓存 | Redis 7 Cluster | 缓存、锁、去重 | — |
| 规则引擎 | Drools 8.x | 成熟、可解释、支持复杂条件 | 自研引擎 |
| 编排 | Kubernetes 1.26+ / K3s | 标准化部署与弹性 | — |
| 前端 | React 19 + TypeScript 5 + Ant Design 6 + Vite 8 | 组件生态成熟、支持 React 19（ADR-0017） | Vue |
| 可观测 | OpenTelemetry + Prometheus + Grafana + Loki/ELK | 标准协议、全链路 | — |
| 密钥 | Vault 或云 KMS | 证书与密钥托管、轮换 | K8s Secret（仅开发） |

### 4.6 关键设计决策

| 编号 | 决策 | 理由 | 代价 |
|---|---|---|---|
| ADR-01 | 中心控制面 + 区域数据面，区域自治 | 时延、数据主权、断网可用 | 需版本对账机制 |
| ADR-02 | 区域内部采用 Kafka 主题链 | 削峰、回放、独立扩容 | 运维需消息中间件能力 |
| ADR-03 | 使用成熟选主与主备，不自行实现共识 | 共识算法正确性风险高 | 依赖外部组件 |
| ADR-04 | 事务 + Outbox + 版本号保障控制面一致性 | 解决库与消息双写不一致 | Outbox 清理与幂等成本 |
| ADR-05 | 规则引擎 + 结构化 DSL + 函数库 | 兼顾可运营性与准入语义 | 需 DSL 治理 |
| ADR-06 | 下发版本化 + 灰度 + 确认 + 对账 | 变更安全 | 需期望/实际状态对账 |
| ADR-07 | 身份归一与指纹分层 | 兼顾唯一标识与识别能力 | 指纹库运营成本 |
| ADR-08 | 统一动作模型 + Saga 补偿 | 处置闭环 | 需设备快照与回读 |
| ADR-09 | 名单与规则解耦 | 数据与逻辑分离，便于运营 | 需缓存联动 |
| ADR-10 | 行为分析分组建模 + 训练推理分离 + 灰度 | 万级规模可行 | 需 MLOps |
| ADR-11 | 审计四段式（留痕、查询、归档、留存） | 可取证 | 存储成本 |
| ADR-12 | 对外 REST/OpenAPI，对内 gRPC/Protobuf | 契约清晰、兼容可控 | 双契约维护 |
| ADR-13 | 存储职责收敛 | 降低一致性与成本复杂度 | 查询需路由 |
| ADR-14 | 采集旁路容器化，不托管第三方进程 | 避免单机容量天花板与进程托管风险 | 容器资源开销 |

### 4.7 分布式机制

| 要点 | 设计 |
|---|---|
| 分区 | 事件按 `device_id` 哈希，初始 64 分区，可按吞吐扩容；执行指令同键保序 |
| 复制 | Kafka 副本 3、最小同步副本 2；PG 同步复制；时序库副本；对象存储多副本 |
| 一致性 | 控制面强一致（事务 + 版本）；数据面最终一致（幂等 + 对账） |
| 幂等 | 事件去重（Redis + TTL）、指令去重（PG 唯一键） |
| 背压 | 消费积压触发限流与扩容；接入端令牌桶；死信隔离毒消息 |
| 限流 | 租户、区域、数据源三级配额，网关与接入层双层限流 |
| 隔离 | 按区域隔离连接池与线程池；执行与告警使用独立主题与消费组 |
| 时钟 | 全链路 UTC 存储；NTP 偏差超过 5 秒告警；事件带产生时间与接收时间 |
| 重试 | 仅对可重试错误；指数退避加抖动；总超时预算逐跳递减 |
| 停机 | 先停止拉取，处理在途，提交位点后退出；配合 preStop 与宽限期 |

### 4.8 演进策略

- **绞杀者模式**：新能力以新服务并行上线，按区域或租户灰度切流，旧链路保留回切开关。
- **契约演进**：Protobuf 仅允许新增可选字段；REST 版本置于 URL；弃用需提前两个版本公告。
- **数据库演进**：expand-contract（加列或双写 → 回填 → 切读 → 删旧列），禁止破坏性变更直接上生产。

---

## 5. 详细设计

> 通用约定：服务无状态；配置来自 ConfigMap/Secret；提供 `/healthz`（存活）、`/readyz`（就绪）与 `/metrics`；日志为 JSON；错误统一返回 `code/message/traceId/retryable`。

### 5.1 接入服务

| 项 | 设计 |
|---|---|
| 职责 | 协议连接管理、原始事件采集、限流、原始包落盘、发布原始事件 |
| 部署 | 按协议独立部署（syslog/snmp/dhcp/dns/radius/tacacs/flow/ldap），副本数按连接数扩容 |
| 插件 SPI | `Initialize(cfg) / Start(ctx, sink) / Stop() / Status() / UpdateConfig(cfg)`；插件独立进程或动态库加载，崩溃不影响宿主 |
| 限流 | 令牌桶（按数据源）+ 最大并发连接 + 背压丢弃策略（保留统计） |
| 可靠性 | 连接重连（退避加抖动）；TCP 采集支持有界磁盘缓冲；消息携带 `event_id`、`source_id`、`ingest_time` |
| 安全 | 仅内网暴露；优先 SNMP v3 与 TLS Syslog；凭据从密钥管理服务获取 |
| 失败处理 | 解析异常进入死信队列（含原始字节与错误）；连接异常产生指标与告警 |

核心指标：`ingest_events_total`、`ingest_errors_total`、`ingest_lag_seconds`、`conn_active`。

### 5.2 标准化服务

- 职责：字段映射、单位与时区归一、内部受控表示生成、脱敏视图生成、质量评分、发布标准化事件。
- 映射配置按"源类型 → 映射版本"版本化，支持热更新与回滚。
- 处理顺序：解析校验 → 字段映射 → 枚举与单位归一 → 内部受控表示生成 → 质量评分 → 输出。
- 脱敏分层：区域内部检测使用受控明文（内存解密或短期缓存），对外展示、日志、导出、联邦查询与跨域同步一律使用脱敏视图；脱敏不作用于检测输入。
- 质量分 = 0.5×字段完整度 + 0.3×时效性 + 0.2×来源可信度。
- 错误策略按数据源配置：`SKIP / DEGRADE / BLOCK`；`BLOCK` 时进入死信队列并告警。
- 幂等：以事件 ID 去重，TTL 等于最大重放窗口（默认 24 小时）。

**脱敏规则**：对外视图 MAC 保留 OUI（前 3 字节）、IP 保留前两段、主机名保留首尾各 2 字符、账号保留首字符；上述默认值作为安全上限，可通过运行配置调整脱敏占位符与各类保留位数，但只允许更严格（保留位数不得高于默认值），非法配置启动 fail-closed。区域内部按 8.3 以密文存储，仅在内存解密用于 CIDR、通配与正则匹配。需跨事件关联时使用 HMAC（盐按租户与区域派生，见 8.3）生成不可逆标识；HMAC 仅用于关联与索引，不替代加密。

### 5.3 身份与指纹服务

**身份归一算法**

```
候选键优先级（自上而下，命中即用）：
  1. 全局唯一 MAC：U/L 位为 0 且不在随机化 OUI 清单中
  2. 802.1X/EAP 身份：证书指纹优先；账号仅在结合设备证明时使用，并标记 user_bound
  3. (IP + Hostname)
  4. SNMP sysName
排除项：本地管理位 MAC（U/L=1）、IPv6 隐私地址、NAT 转换后地址不得作为稳定键，
        仅作为会话属性写入绑定历史。

字段冲突裁决：score = source_weight × decay(Δt) × quality
  source_weight：控制器 1.0 / DHCP 0.95 / SNMP 0.85 / RADIUS 0.8 / DNS 0.7 / NetFlow 0.6
  decay(Δt) = 2^(-Δt / 24h)
合并规则：同 device_id 取最高 score；跨 device_id 冲突进入待确认队列

IPv6 处理：完整 128 位地址仅写入 IP 绑定历史；存在 NAT 时以 RADIUS Session-Id
或 802.1X 会话关联终端，NetFlow 仅作辅助证据。
```

**device_id 派生**：`device_id = base32(HMAC-SHA-256(identity_pepper, region_id || key_type || normalized_key))[:26]`；`identity_pepper` 为区域级长期密钥，仅用于标识派生并存于 KMS；仅使用候选键的规范化值，不落原始 MAC/IP；同一终端跨区域迁移时生成新 device_id，跨区域关联通过联邦查询完成。

**指纹**：UA、TLS JA3、DHCP Option 55、SNMP 描述 → 特征向量 → 设备类型分类器（规则 + 模型），输出类型与置信度；置信度低于 0.6 进入人工复核。

**画像属性**：在设备类型与置信度之外，维护厂商、型号、操作系统类型与版本、开放端口特征，用于资产盘点、策略分层与报表维度，并落入设备宽表。

**终端状态机**：`UNKNOWN → ONLINE → STALE(>5min) → OFFLINE(>24h) → ARCHIVED(>90d)`。

**接口**：`GetDevice`、`QueryDevices`、`MergeDevices`、`SplitDevice`、`UpsertFingerprint`。

**扩展点**：指纹提取器采用 SPI（`supports(field)` / `extract(event)`），新增指纹维度以插件注册，不需修改核心流程。

### 5.4 检测服务

| 项 | 设计 |
|---|---|
| 规则加载 | 启动加载生效版本；版本变更触发原子切换（双缓冲 + 引用计数），在途请求继续使用旧版本 |
| 执行顺序 | 成本升序 + 优先级降序；单规则超时 200ms，整体预算 2s |
| 输出 | `ComplianceResult{deviceId, ruleId, ruleVersion, verdict, risk, evidence, costMs}` |
| 缓存 | 名单匹配结果按"设备 + 名单版本"缓存，TTL 5 分钟或版本变更失效 |
| 降级 | 规则编译失败保留上一版本并告警；无可用规则返回"未知"，按策略默认放行或默认隔离 |
| 可解释 | 保存命中条件、字段值与来源，供告警与审计展示 |
| 风险累计 | 评估窗口内按风险权重（低 1/中 2/高 3/严重 5）× 置信度累加并同规则去重，阈值映射 CRITICAL ≥10、HIGH ≥6、MEDIUM ≥3，输出 riskScore 与 riskLevel |

### 5.5 规则治理与下发服务

**规则 DSL 示例**

```yaml
id: R-EDR-MISSING
name: 终端未安装 EDR
version: 12
scope: { tenant: t1, region: "*", deviceGroup: "office" }
when:
  all:
    - field: security.edr_installed
      op: eq
      value: false
    - field: device.online
      op: eq
      value: true
    - not:
        in_list: { list: WL-SERVER, field: device.ip }
risk: HIGH
action: { type: QUARANTINE, target: vlan-quarantine, requireApproval: false }
window: { cooldown: 30m, effective: "00:00-23:59" }
```

**校验链**：schema 校验 → 语义校验（字段存在、类型匹配、函数签名）→ 样例回归（必须全部通过）→ 影响面评估（预计命中设备数）→ 审批。

**下发状态机**

```
DRAFT → VALIDATED → APPROVED → DISTRIBUTING → ACKED → ACTIVE
                    │            │            └→ FAILED → ROLLED_BACK
                    └→ REJECTED  └→ PAUSED（灰度指标越界）
```

**对账**：每 5 分钟比对期望版本与实际版本，不一致触发重推；连续 3 次失败升级告警。

### 5.6 策略与名单服务

| 项 | 设计 |
|---|---|
| 策略模型 | `Policy{scope(region, deviceGroup), match(ruleIds/risk), action, approval, window, priority}` |
| 优先级 | 数值小者优先；冲突时拒绝优先于放行；同优先级按最后修改时间 |
| 名单匹配 | 精确、通配、正则（预编译 + 超时保护）、CIDR |
| 大名单加速 | 条目超过 10 万时前置布隆过滤器做快速否定，未命中直接进入规则评估；布隆与名单版本同步重建 |
| 批量导入 | CSV/Excel/JSON；CREATE/UPDATE/SKIP；逐行校验并输出错误报告（行号与原因） |
| 自动拉黑 | 触发源包括威胁检测、行为异常、合规失败、人工与 API；记录来源与到期时间 |
| 动态解封 | 人工或策略触发；记录原因与审批；关联告警自动关闭 |
| 缓存 | Redis Hash（按名单版本）+ 本地 LRU；版本变更发布失效事件 |
| 跨域加密 | L3 名单值采用信封加密：每名单版本生成 DEK，按目标区域 KEK 封装下发，区域内存解封后匹配 |
| 生效窗口 | 起止时间 + 到期时间；到期任务每 30 秒分片扫描 |

### 5.7 执行服务

**Action Saga 状态机**

```
CREATED → VALIDATING → APPROVED? → DISPATCHING → VERIFYING → EFFECTIVE
              │            │             │            │
              │            └→ REJECTED   └→ RETRYING └→ COMPENSATING → ROLLED_BACK
              └→ INVALID                              └→ FAILED（人工介入）
```

**分层职责**：执行服务分为两层——执行编排层（决策接收、审批、状态机、Saga 补偿、幂等与结果归档）与设备执行器（区域侧适配器、命令下发与回读校验）。`action.command.v1` 由编排层生产、设备执行器消费；`action.result.v1` 由设备执行器生产、编排层消费并写入审计。

**关键设计**

- 幂等键：`command_id = hash(deviceId + actionType + target + ruleVersion)`，数据库唯一约束保证重复请求返回同一结果。
- 重试：仅对可重试错误；退避 1s、2s、4s、8s、16s 加 ±20% 抖动；超限入死信队列。
- 熔断：按设备维度，连续 5 次失败熔断 30 秒，半开探测 1 次。
- 快照：下发前读取设备配置（支持时），保存到对象存储；补偿时按差异恢复。
- 审批：阻断、隔离与 VLAN 迁移默认需审批；紧急通道需双人复核并留痕。
- 并发：同设备串行（分布式锁），跨设备并行。
- 动作语义：`QUARANTINE` 为迁移至隔离 VLAN（`VLAN_MOVE` 的特例）；`VLAN_MOVE` 迁移至指定业务 VLAN；`PORT_ISOLATE` 关闭端口；`BLOCK` 下发 ACL 拒绝。

**适配器 SPI**

```java
interface DeviceAdapter {
  DeviceCapability capability();                 // 支持的动作、是否可回读
  Snapshot snapshot(DeviceRef ref);              // 可选
  CommandResult apply(DeviceRef ref, Action action, String commandId);
  VerifyResult verify(DeviceRef ref, Action action);
  void rollback(DeviceRef ref, Snapshot snapshot);
}
```

### 5.8 告警与通知服务

- 状态机：`NEW → ACKNOWLEDGED → ESCALATED → RESOLVED → CLOSED`，允许 `NEW → RESOLVED`（自动恢复）。
- 聚合：同设备同规则 5 分钟内合并并计数；按设备、规则、动作维度抑制。
- 升级：按级别配置阈值（如高危 15 分钟未确认升级至区域负责人，30 分钟升级至中心值班负责人）。
- 通知：渠道 SPI（邮件、Webhook、短信、即时通讯），失败重试 3 次后降级到下一渠道；模板可配置。
- 静默：维护窗口内不通知但保留记录，窗口结束补发摘要。

### 5.9 审计服务

| 环节 | 设计 |
|---|---|
| 采集 | 业务侧通过 Outbox 发送审计事件，含前后快照、变更字段、结果与追踪号 |
| 写入 | 异步批量写关系库（热数据），写入时固化 `chain_scope` 与 `seq_no`；写失败进入有界本地缓冲，恢复后补写 |
| 查询 | 组合过滤 + 分页；强制数据域校验；敏感字段按权限脱敏 |
| 归档 | 每日冷数据转列式文件存对象存储；WORM 桶 + 校验和；归档索引回写 |
| 防篡改 | 记录链式哈希（前序哈希 + 规范序列化），链键为 `(tenant_id, chain_scope)`，中心与区域分链；导出附链域、根哈希、签名与时间戳 |
| 留存 | 在线热数据默认 180 天；WORM 归档默认 3 年，可按租户与区域配置 1/3 年；到期删除需审批并保留删除证明 |

### 5.10 行为分析服务

- 特征：时间片通信量、连接数、目的地址熵、协议分布、包长统计、1 小时与 24 小时滚动均值与方差。
- 训练：按"设备类型 × 角色 × 区域"分组，每日离线训练；样本不足的组回退到上级组基线。
- 推理：独立服务，支持批量与单条接口；超时 100ms 时降级为仅规则判定。
- 评分：`0.7×重建误差归一 + 0.3×孤立森林异常分`，阈值按组标定。
- 治理：模型注册（版本、指标、签名、训练数据范围）；按设备组灰度；漂移监控（PSI/KL）；一键回滚。
- 约束：异常默认只告警，自动阻断需单独策略且默认关闭。

### 5.11 治理服务

| 子模块 | 设计 |
|---|---|
| 租户与区域 | 层级模型；区域包含时区、数据留存、跨境策略；删除需级联检查 |
| 用户与角色 | RBAC + 数据域 scope；权限点按 `resource:action`；内置 4 类角色 + 企业 IdP 组映射（自定义角色由 ADR-0011/ADR-0014 收敛为受控偏差） |
| 认证 | OIDC/OAuth2（PKCE）、LDAP/AD 联邦、本地账号（可禁用）、API Key（哈希存储、可轮换） |
| 节点管理 | 注册（一次性令牌 + mTLS）→ 心跳（30 秒）→ 健康 → 版本与容量上报 → 优雅下线 |
| 配置版本 | 全量、增量、灰度、定时；版本号单调递增；发布记录可追溯 |
| 急停 | 全局、区域、设备组级"停止自动处置"开关，10 秒内生效 |

### 5.12 门户与 BFF

- 页面：全球态势、区域视图、设备资产、规则、策略、名单、告警、处置记录、报表、审计、模型、用户权限、系统设置。
- 态势页：合规率、在线终端、未闭环告警、处置成功率四项 KPI，配合地理分布、设备类型分布、合规趋势与实时告警流。
- BFF：按页面聚合后端接口，统一鉴权、缓存与错误码转换，避免前端直连多服务。
- 实时：WebSocket 订阅告警、处置状态与节点状态；断线指数退避重连（1 秒至 30 秒）。
- 主题：品牌标识、名称、主题色、登录页文案、通知模板与术语表均可配置；配置项有 schema 校验，支持草稿、预览、发布与回滚。

### 5.13 可观测服务

- 指标：RED（请求率、错误率、时延）+ USE（CPU、内存、磁盘、网络）+ 业务指标（检测量、命中率、处置成功率、误报率、区域滞后）。
- 追踪：SDK 全链路埋点；消息头透传追踪上下文；正常采样 1%，错误全采。
- 日志：JSON 结构化，统一字段；敏感字段脱敏。
- SLO：以记录规则计算，看板展示；错误预算耗尽冻结非紧急发布。

---

## 6. 接口设计

### 6.1 通用规范

| 项 | 规范 |
|---|---|
| 协议 | 对外 HTTPS + REST/JSON；对内 gRPC + Protobuf；异步事件 Kafka |
| 版本 | URL 版本 `/api/v1`；事件带 `schema_version`；兼容策略见 4.8 |
| 认证 | `Authorization: Bearer <JWT>`；机器使用 `X-Api-Key` 加 mTLS |
| 数据域 | 所有请求携带或推导 `tenant_id`、`region_id`，服务端强制校验 |
| 幂等 | 写接口支持 `Idempotency-Key`，24 小时内同键返回首次结果 |
| 分页 | `page`/`pageSize`（默认 20，上限 200）加总数；大数据集使用游标 |
| 时间 | RFC3339 UTC；查询支持起止时间 |
| 错误 | 统一结构 `{code, message, details[], traceId, retryable}`；HTTP 状态与业务码分离 |
| 限流 | 响应头返回配额与重置时间；超限返回 429 |
| 审计 | 所有写操作生成审计事件（异步） |

**错误码**

| 码 | HTTP | 含义 | 可重试 |
|---|---|---|---|
| `AUTH_401` | 401 | 未认证或令牌失效 | 否 |
| `AUTHZ_403` | 403 | 无权限或越域 | 否 |
| `RES_404` | 404 | 资源不存在 | 否 |
| `VAL_422` | 422 | 参数或规则校验失败 | 否 |
| `CONFLICT_409` | 409 | 版本或幂等冲突 | 否 |
| `RATE_429` | 429 | 触发限流 | 是 |
| `DEP_503` | 503 | 依赖不可用 | 是 |
| `TIMEOUT_504` | 504 | 下游超时 | 是 |
| `ENF_1001` | 200 | 设备不可达（业务失败） | 是 |
| `ENF_1002` | 200 | 回读不一致 | 视情况 |
| `ENF_1003` | 200 | 设备不支持该动作 | 否 |

### 6.2 REST 资源清单

| 域 | 方法与路径 | 说明 |
|---|---|---|
| 认证 | `POST /api/v1/auth/login`、`POST /auth/refresh`、`POST /auth/logout` | 登录、刷新、登出 |
| 租户区域 | `GET/POST /tenants`、`GET/PATCH /regions/{id}` | 租户与区域管理 |
| 用户权限 | `GET /auth/access`（只读角色权限矩阵与 IdP 组映射；用户/角色写能力由 ADR-0011/ADR-0014 收敛） | 角色、权限 |
| 设备 | `GET /devices`、`GET /devices/{id}`、`POST /devices/{id}/merge`、`POST /devices/{id}/split` | 资产查询与合并拆分 |
| 联邦查询 | `POST /regions/{id}/query` | 明细下推查询，按权限脱敏返回 |
| 数据源 | `GET/POST /datasources`、`POST /datasources/{id}/test` | 采集源配置与连通性测试 |
| 采集任务 | `GET/POST /datasources/{id}/tasks`、`POST /tasks/{id}:run`、`GET /tasks/{id}/runs` | 任务生命周期与执行记录 |
| 规则 | `GET/POST /rules`、`POST /rules/{id}/versions`、`POST /versions/{id}/validate|approve|publish|rollback` | 规则全生命周期 |
| 策略 | `GET/POST /policies`、`POST /policies/{id}/bindings` | 策略与区域绑定 |
| 名单 | `GET/POST /lists`、`POST /lists/{id}/entries:batch`、`POST /lists/{id}/entries:import`、`GET /lists/{id}/export` | 名单增删改查、批量与导入导出 |
| 处置 | `POST /actions`、`GET /actions/{id}`、`POST /actions/{id}/approve`、`POST /actions/{id}/rollback` | 动作、审批与回滚 |
| 告警 | `GET /alerts`、`POST /alerts/{id}:ack|resolve|escalate` | 告警状态流转 |
| 节点 | `GET /nodes`、`POST /nodes/{id}:drain`、`POST /nodes/{id}:upgrade` | 节点治理 |
| 报表 | `GET /reports/compliance`、`GET /reports/enforcement`、`POST /reports/export` | 报表与导出 |
| 审计 | `GET /audits`、`POST /audits/export` | 审计查询与导出 |
| 模型 | `GET/POST /models`、`POST /models/{id}:publish|rollback` | 模型注册与发布 |
| 配置 | `GET/POST /configs`、`POST /configs/{id}:publish` | 版本化配置 |
| 急停 | `POST /control/emergency-stop` | 全局或区域急停 |

### 6.3 事件契约

统一信封：

```json
{
  "id": "evt-7f3c...",
  "source": "region/cn-east/detection",
  "type": "compliance.result.v1",
  "time": "2026-12-18T10:00:00Z",
  "datacontenttype": "application/protobuf",
  "subject": "device/aa:bb:cc:dd:ee:ff",
  "traceparent": "00-4bf92f...-01",
  "tenantid": "t1",
  "regionid": "cn-east",
  "schemaversion": 1,
  "idempotencykey": "deviceId+ruleVersion+window",
  "data": {}
}
```

| 事件类型 | 关键字段 | 生产方 | 消费方 |
|---|---|---|---|
| `raw.event.v1` | sourceId、rawRef、ingestTime | 接入 | 标准化 |
| `normalized.event.v1` | deviceId、fields、quality | 标准化 | 身份 |
| `identity.changed.v1` | deviceId、changes、version | 身份 | 检测、门户 |
| `compliance.result.v1` | deviceId、ruleId、verdict、risk、evidence | 检测 | 执行、告警 |
| `action.command.v1` | commandId、deviceId、action、target | 执行编排 | 设备执行器 |
| `action.result.v1` | commandId、status、error、verifyResult | 设备执行器 | 执行编排、审计 |
| `alert.lifecycle.v1` | alertId、state、level、owner | 告警 | 通知、门户 |
| `audit.event.v1` | actor、action、resource、before/after | 全服务 | 审计 |
| `config.version.v1` | type、version、checksum、scope | 治理 | 区域控制 |

**契约治理**：Schema Registry 为事件与 RPC 契约的唯一源；事件兼容级别为 BACKWARD_TRANSITIVE，RPC 为 FULL；CI 做兼容性门禁，不兼容即阻断合并；破坏性变更须经历"双发双读"两个版本的过渡期后方可下线旧字段。

### 6.4 内部 gRPC 服务

```proto
service IdentityService {
  rpc GetDevice(GetDeviceRequest) returns (Device);
  rpc ResolveIdentity(ResolveRequest) returns (ResolveResult);
  rpc UpsertFingerprint(Fingerprint) returns (Ack);
}
service DetectionService {
  rpc Evaluate(EvaluateRequest) returns (EvaluateResponse);
  rpc ReloadRules(ReloadRequest) returns (Ack);
}
service EnforcementService {
  rpc SubmitAction(ActionRequest) returns (ActionHandle);
  rpc GetAction(ActionHandle) returns (ActionStatus);
}
service NodeRegistry {
  rpc Register(RegisterRequest) returns (RegisterResponse);
  rpc Heartbeat(HeartbeatRequest) returns (HeartbeatResponse);
  rpc PullConfig(ConfigQuery) returns (stream ConfigChunk);
}
```

超时约定：同步评估 2 秒；单设备动作提交 1 秒（异步执行）；配置拉取分块 30 秒。

### 6.5 集成接口

| 集成 | 方式 | 说明 |
|---|---|---|
| SIEM | Syslog/CEF 或 Kafka | 告警与审计外发，异步可重试 |
| Webhook | HTTPS POST | HMAC 签名加时间戳防重放；失败重试 3 次 |
| AD/LDAP | LDAPS | 仅认证与用户同步，不存密码 |
| 工单 | REST | 告警联动创建工单并回写状态 |
| 网络设备 | SSH/NETCONF/REST | 由适配器封装，统一能力声明 |

---

## 7. 数据设计

### 7.1 概念模型

```
Tenant 1─* Region 1─* Node
Tenant 1─* User *─* Role *─* Permission
Region 1─* Device 1─* Fingerprint
Device 1─* ComplianceResult 1─* Evidence
Rule 1─* RuleVersion 1─* Distribution
Policy 1─* PolicyBinding *─1 Region
List 1─* ListEntry
Action 1─* Attempt 1─* ActionResult
Alert 1─* AlertEvent
Model 1─* ModelVersion 1─* Deployment
AuditRecord *─1 Tenant/Region
```

### 7.2 核心表

**表归属**：治理与配置类表（`tenant`、`region`、`app_user`、`role`、`permission`、`role_permission`、`node`、`rule`、`rule_version`、`rule_distribution`、`policy`、`policy_binding`、`list`、`list_entry`、`model`、`model_version`、`config_version`）位于中心 PG；运行明细表（`device`、`device_summary`、`device_identity_history`、`action`、`action_attempt`、`alert`、`alert_event`）与区域审计明细位于区域 PG；`audit_record` 按数据域分别落中心与区域，中心仅保留摘要索引；`outbox` 在中心与区域各自独立部署。中心不复制区域明细，不设单设备摘要表；全球态势仅使用区域聚合指标，全局设备查询按 4.4.2 下推执行。

| 表 | 关键字段 | 索引/约束 | 分区 |
|---|---|---|---|
| `tenant` | id、name、status、data_policy | 主键 | — |
| `region` | id、tenant_id、timezone、retention_days、cross_border_policy | 主键、租户索引 | — |
| `app_user` | id、tenant_id、username、source、status | 租户+用户名唯一 | — |
| `role` | id、tenant_id、name、scope_region | 租户+名称唯一 | — |
| `permission` | id、resource、action | 资源+动作唯一 | — |
| `role_permission` | role_id、permission_id | 联合主键 | — |
| `node` | id、region_id、role、version、last_heartbeat、capacity | 区域+心跳索引 | — |
| `device` | id、tenant_id、region_id、mac_cipher、mac_hmac、ip_cipher、ip_hmac、hostname_cipher、vendor、model、os_type、os_version、type、confidence、status、last_seen | 主键、租户+状态索引、`mac_hmac` 部分唯一（仅全局唯一 MAC）、`ip_hmac` 索引 | 按租户哈希（可选） |
| `device_summary` | device_id、region_id、compliance_state、last_result_at、open_alerts、last_action、risk_score | 主键、区域+状态索引 | — |
| `device_identity_history` | device_id、field、value_cipher、value_hmac、source、weight、observed_at | 设备+时间索引、field+`value_hmac` 索引 | 月分区 |
| `rule` | id、tenant_id、name、group_id、status、current_version | 租户+名称唯一 | — |
| `rule_version` | id、rule_id、version、dsl、checksum、status、created_by | 规则+版本唯一 | — |
| `rule_distribution` | id、rule_version_id、region_id、state、acked_at、error | 区域+状态索引 | — |
| `policy` | id、tenant_id、name、priority、action、status | 租户+优先级索引 | — |
| `policy_binding` | policy_id、region_id、device_group、effective_from/to | 联合主键 | — |
| `list` | id、tenant_id、type、name | 租户+名称唯一 | — |
| `list_entry` | id、list_id、match_type、value_cipher、value_hmac、source、expire_at、region_id | 名单+到期时间索引、`value_hmac` 索引 | — |
| `action` | id、tenant_id、region_id、device_id、type、target、state、rule_version、alert_id | 设备+时间索引、状态索引 | 月分区 |
| `action_attempt` | id、action_id、attempt_no、result、error、started_at、finished_at | 动作索引 | — |
| `alert` | id、tenant_id、region_id、device_id、rule_id、level、state、owner、created_at | 状态+级别索引、区域+时间索引 | 月分区 |
| `alert_event` | id、alert_id、type、from_state、to_state、actor、note、at | 告警+时间索引 | — |
| `model` / `model_version` | id、name、group_key、version、metrics、signature、status | 名称+版本唯一 | — |
| `audit_record` | id、tenant_id、region_id、chain_scope、seq_no、actor、action、resource、before、after、result、trace_id、prev_hash、hash、at | 链域+序号唯一、租户+时间索引、资源索引 | 月分区 |
| `outbox` | id、aggregate_type、aggregate_id、version、payload、created_at、published_at | 发布时间索引 | — |
| `config_version` | id、type、scope、version、checksum、content_ref、status | 类型+范围+版本唯一 | — |

通用字段：创建/更新时间、创建/更新人、软删除时间；所有业务表带 `tenant_id`，由行级安全策略兜底。

**敏感字段列约定**：敏感字段统一采用 `*_cipher`（AES-256-GCM 密文）与 `*_hmac`（确定性 HMAC 索引，盐按租户与区域派生）双列；等值查询与唯一约束走 HMAC，CIDR、通配与正则匹配只在区域内存索引中执行，明文不落库。`list_entry` 的 L3 值以密文存储，区域按 8.3 解封后在内存匹配。`audit_record` 的 `chain_scope` 取 `center` 或 `region:<id>`，`seq_no` 在链内单调递增。

### 7.3 时序表

| 表 | 维度 | 保留 | 压缩 |
|---|---|---|---|
| `device_metric` | device_id、ts | 30 天 | 7 天后 |
| `compliance_result` | device_id、ts | 90 天 | 7 天后 |
| `control_action_metric` | action_type、ts | 90 天 | 7 天后 |
| `collector_metric` | node_id、ts | 30 天 | 7 天后 |
| `fingerprint_observation` | device_id、ts | 30 天 | 7 天后 |

连续聚合：小时级与天级合规率、处置成功率、区域滞后。

### 7.4 消息主题

| 主题 | 分区键 | 初始分区 | 保留 | 说明 |
|---|---|---|---|---|
| `raw.{source}` | source_id | 12 | 1–3 天 | 原始事件 |
| `normalized.events` | device_id | 64 | 3 天 | 标准化事件 |
| `identity.changes` | device_id | 32 | 7 天 | 身份变更 |
| `detected.results` | device_id | 64 | 7 天 | 检测结果 |
| `action.commands` | device_id | 32 | 7 天 | 执行指令 |
| `action.results` | device_id | 32 | 7 天 | 执行结果 |
| `alert.lifecycle` | alert_id | 16 | 7 天 | 告警 |
| `audit.events` | tenant+region | 16 | 7 天 | 审计 |
| `dlq.*` | 原键 | 6 | 14 天 | 死信 |
| `control.config` | region | 12 | 30 天 | 控制指令 |
| `control.aggregate` | region | 12 | 30 天 | 跨域聚合 |

### 7.5 数据生命周期

1. 热数据：关系库与时序库，支撑查询与运营；审计热数据保留 180 天，业务明细保留 30–90 天。
2. 温数据：每日导出列式文件到对象存储，按日期、区域、表分区，供离线分析与补算。
3. 冷数据：WORM 归档（审计在线热数据 180 天 + 归档默认 3 年可配，原始包默认 7 天）。
4. 删除：到期删除需审批并写审计，保留删除证明（哈希清单）。

### 7.6 初始化与迁移

- 首次部署：初始化任务建表、内置角色与权限、默认合规模板、默认策略（全放行仅告警）。
- 升级：版本化迁移脚本；expand-contract；提供回滚脚本并演练。
- 数据回填：通过事件重放或批处理完成，禁止直接修改历史分区。

---

## 8. 安全设计

### 8.1 威胁建模

| 威胁 | 典型场景 | 对策 |
|---|---|---|
| 仿冒 | 伪造采集源、伪造节点注册 | 双向 mTLS + 一次性注册令牌 + 来源地址白名单 |
| 篡改 | 篡改规则、策略或审计记录 | 版本 + 校验和 + 签名；审计链式哈希；WORM 归档 |
| 抵赖 | 否认下发过阻断指令 | 操作审计 + 审批记录 + 指令签名 + 回读证据 |
| 信息泄露 | 跨域查看设备或日志 | 数据域 scope + 行级安全 + 字段脱敏 + 导出审批与水印 |
| 拒绝服务 | 采集洪泛、接口刷取 | 三级限流 + 连接上限 + 熔断 + 查询限流 |
| 提权 | 越权发布规则或触发急停 | 权限点最小化 + 高风险双人复核 + 审批流 |

### 8.2 认证与授权

- 人员：OIDC/OAuth2（PKCE），可按需强制多因素认证；本地账号仅兜底且可禁用。
- 机器：API Key（哈希存储、可轮换、限定 scope）加 mTLS。
- 授权：RBAC（角色到权限点）加数据域（租户、区域、设备组）；服务端强制校验，前端仅做体验。
- 会话：访问令牌 15–60 分钟；刷新令牌 7 天且可吊销；异常登录检测。
- 高风险操作：发布规则、批量名单变更、急停、导出审计，需二次确认、审批与双人复核。

### 8.3 传输与存储

| 场景 | 要求 |
|---|---|
| 对外 | TLS 1.3（最低 1.2）、HSTS、强加密套件 |
| 服务间 | 双向 mTLS，证书自动轮换（90 天），支持吊销列表 |
| 消息 | 消息中间件启用 TLS 与 SASL/SCRAM 或 mTLS；主题级访问控制 |
| 数据库 | 连接加密；静态加密（磁盘或表空间） |
| 敏感字段 | 区域内应用层 AES-256-GCM 加密存储；跨域仅传输区域作用域 HMAC 标识与脱敏值 |
| 备份 | 加密备份，密钥与备份分离管理 |

**加密与匹配的边界**：检测与名单匹配只在区域内执行。区域进程按需从密钥管理服务获取数据密钥，在内存中解密 MAC、IP、主机名、账号后完成 CIDR、通配与正则匹配，明文不落日志、不写中间存储，区域 PG/TSDB 始终保存密文。中心仅保存 HMAC-SHA256 不可逆标识与脱敏展示值，盐按 `KDF(租户主密钥, region_id)` 派生并存于 KMS，不落库、不随数据导出；中心不执行匹配。中心下发的名单 L3 条目采用信封加密：每名单版本生成 DEK，按目标区域 KEK 分别封装，区域解封后在内存匹配，DEK 与明文均不落盘。HMAC 仅用于关联与索引；因 MAC/IP 空间有限，HMAC 不得视为机密性保护。密钥按区域隔离（见 8.5）。

### 8.4 密钥与证书

- 统一由密钥管理服务托管；应用不落盘明文密钥，启动时以短期令牌拉取。
- 轮换：证书 90 天自动续期；API Key 180 天强制轮换；数据库凭据动态生成。
- 数据密钥：AES-256-GCM 的 DEK 90 天轮换，KEK 封装迁移；历史数据采用懒重加密（读时重写），区域退出时废止 KEK 实现加密擦除；HMAC 盐随区域密钥域轮换，轮换期保留双写窗口并重建索引；身份派生 pepper 独立于 DEK，长期保留，区域退出时废止。
- 吊销：泄露后 15 分钟内完成吊销与影响面排查；每半年演练。

### 8.5 租户与区域隔离

- 逻辑隔离：查询强制携带租户条件；行级安全策略兜底；缓存键带租户前缀。
- 物理隔离（可选）：高敏租户独立 schema、实例或存储桶。
- 跨域：默认禁止；需配置跨境策略并保留审批与审计；仅传输脱敏聚合数据，明细按下推查询返回且脱敏。
- 主体权利：受理数据主体查询与删除请求，按 device_id 或账号定位，覆盖在线数据、副本与备份（备份以失效标记加到期删除实现），并出具删除证明；区域独立密钥支持加密擦除，中心侧区域作用域 HMAC 映射随区域密钥废止同步删除。
- 密钥隔离：每个区域使用独立密钥域，区域退出或数据销毁时可单独废止密钥而不影响其他区域；HMAC 盐由区域密钥域派生，随区域退出一并废止。

### 8.6 审计防篡改

- 哈希链：`hash = SHA256(prev_hash + canonical(record))`，链键为 `(tenant_id, chain_scope)`，`chain_scope` 取 `center` 或 `region:<id>`；中心治理链与各区域链独立，`seq_no` 单调递增；每日根哈希上报中心并锚定对象存储，中心校验各链连续性。
- 导出：签名、时间戳、水印，附链域与根哈希，记录导出人与用途；导出行为本身纳入审计。
- 删除：需审批，保留删除证明与清单。

### 8.7 合规映射

| 标准 | 对应能力 |
|---|---|
| 等保 2.0（三级） | 身份鉴别、访问控制、安全审计、入侵防范、数据完整性与保密性、备份恢复 |
| CIS Controls v8 | 资产清单、配置管理、日志审计、访问控制、事件响应 |
| ISO/IEC 27001 | 资产管理、访问控制、密码学、日志与监控、事件管理、业务连续性 |

平台内置"条款 → 规则模板 → 证据"映射，支持按标准生成合规报告与差距分析。

### 8.8 供应链与应用安全

- 依赖：软件成分分析 + 物料清单随镜像发布；高危漏洞阻断发布。
- 镜像：最小基础镜像、非 root、只读根文件系统、镜像签名与准入校验。
- 代码：静态与动态扫描入流水线；密钥扫描；强制代码评审。
- 运行时：受限安全策略、网络策略默认拒绝、仅开放必要端口。

---

## 9. 可靠性与容错设计

### 9.1 失败模型与对策

| 失败场景 | 检测手段 | 对策 | 兜底 |
|---|---|---|---|
| 采集连接中断 | 心跳与指标 | 退避重连 + 有界磁盘缓冲 | 支持时断点续传，否则丢弃并告警 |
| 消息重复 | 去重键 | Redis 去重或数据库唯一键 | 幂等消费，重复直接确认 |
| 消息乱序 | 版本号 | 版本单调应用，旧版本丢弃 | 对账修复 |
| 消费积压 | 消费延迟指标 | 自动扩容 + 限流 + 优先级消费 | 降级非关键主题 |
| 规则下发半成功 | 对账任务 | 重推 + 确认 + 回滚 | 人工介入 |
| 设备不可达 | 超时与错误码 | 重试后入死信，告警 | 标记未生效，转人工 |
| 回读不一致 | 状态比对 | 补偿回滚 | 人工复核 |
| 中心不可用 | 心跳 | 区域自治 72 小时 | 恢复对账 |
| 主库故障 | 探活 | 自动切换主备 | 只读降级 |
| 消息分区故障 | 同步副本状态 | 副本接管 | 生产限流 |
| 对象存储不可用 | 探活 | 本地有界缓冲 | 暂停归档并告警 |
| 模型服务超时 | 超时控制 | 降级为规则判定 | 记录降级指标 |

### 9.2 幂等与去重

- 事件：生产端生成唯一事件 ID；消费端以 Redis 去重，TTL 24 小时；数据库唯一索引兜底。
- 指令：`command_id` 稳定生成；数据库唯一约束；重复提交返回既有状态。
- 配置：类型、范围、版本三元组唯一；重复应用直接跳过。
- 名单导入：名单、匹配类型、值三元组唯一；重复按策略跳过或更新。

### 9.3 重试、熔断与降级

- 重试：仅对可重试错误；退避 1s、2s、4s、8s、16s 加抖动；总预算不超过 30 秒；超限入死信队列。
- 熔断：按设备或下游依赖维度；连续 5 次失败熔断 30 秒，半开放行 1 次。
- 降级矩阵：

| 依赖不可用 | 降级行为 |
|---|---|
| 指纹服务 | 使用最近一次指纹并标记置信度衰减 |
| 名单服务 | 使用本地缓存（含版本号）；过期则按策略只告警不阻断 |
| 模型服务 | 仅规则判定，标记无基线 |
| 中心服务 | 区域自治，使用最后已知配置 |
| 审计存储 | 本地有界缓冲，恢复补写；超限告警并丢弃低优先级记录 |

### 9.4 一致性保障

- 控制面：数据库事务 + Outbox + 版本号；每 5 分钟对账期望状态与实际状态。
- 数据面：至少一次投递 + 幂等处理；派生数据可重算（事件重放）。
- 跨域：单向受控同步；冲突以"中心版本优先 + 人工确认"收敛。
- Outbox 投递：独立 relay 轮询（200ms，批量 500 条），按聚合键保序；保留 7 天，积压超过阈值告警并对业务写入限流。
- 分布式锁：仅用于同设备串行，不作为正确性唯一保证；关键写入依赖数据库约束。

### 9.5 灾备设计

| 项 | 目标 | 方案 |
|---|---|---|
| RPO | ≤ 5 分钟 | 主备同步复制 + 日志归档；消息副本 3；对象存储跨区复制 |
| RTO | ≤ 30 分钟 | 主备切换演练；区域重建脚本；镜像与配置版本化 |
| 备份 | 每日全量 + 持续增量 | 加密备份、异地保存、每季度恢复演练 |
| 区域灾难 | 单区域不可用 | 其他区域不受影响；该区域设备降级为静态策略并告警 |
| 中心灾难 | 中心不可用 | 区域自治；备用站点通过基础设施即代码重建 |

**组件级目标**

| 组件 | RPO | RTO | 说明 |
|---|---|---|---|
| 关系库 | ≤ 5 分钟 | ≤ 15 分钟 | 同步复制 + WAL 归档 |
| 消息 | 0（副本内） | ≤ 10 分钟 | 副本 3、最小同步副本 2 |
| 时序库 | ≤ 5 分钟 | ≤ 30 分钟 | 副本 + 快照 |
| 检索库 | ≤ 15 分钟 | ≤ 60 分钟 | 可由事件重建，允许较长 RTO |
| 对象存储 | 0 | — | 跨区复制 |
| 审计归档 | 0 | ≤ 30 分钟 | WORM 桶跨区复制 |

备份可用性：提供备份与恢复接口，每月自动抽样 1% 记录做哈希比对校验，校验失败即阻断发布并告警。

切换步骤：确认故障 → 冻结变更 → 主备切换 → 校验一致性 → 恢复消费 → 通知相关方 → 复盘。

### 9.6 混沌与演练

- 每月：Pod 杀死、网络延迟与丢包、消息分区下线、主备切换。
- 每季度：区域断网自治 72 小时、设备批量不可达、中心整体不可用。
- 每半年：密钥泄露演练、灾备切换、备份恢复。
- 演练纪律：每次演练声明稳态指标、爆炸半径（单可用区/单区域/单消费组）与自动中止条件；生产演练需审批并安排在业务低峰窗口。
- 演练结果纳入 SLO 与改进项，未通过项阻断发布。

---

## 10. 性能与容量设计

### 10.1 容量模型

**事件吞吐**

```
EPS_avg    = N_device × R_online × E_hour / 3600
EPS_peak   = EPS_avg × K_peak                    (K_peak 默认 3)
分区数      = max( ceil(EPS_peak × S_event / 10MB/s),  (S_event 单事件大小，默认 1KB)
                  ceil(EPS_peak / C_partition),       (C_partition 单分区消费能力，默认 2,000 EPS)
                  64 )                                (最小分区数)
```

示例（单区域）：终端 100,000、在线率 0.6、每终端每小时 2,000 条事件 → 平均约 33,300 EPS，峰值约 100,000 EPS，事件 1KB → 写入约 100MB/s；按写入带宽需 10 分区、按消费并行度需 50 分区、最小 64 分区 → 取 64 分区，预留扩容至 128。

**存储**

```
日增原始量   = EPS_avg × 86400 × S_event
日增压缩后   = 日增原始量 / C_ratio           (C_ratio 默认 5)
保留容量     = Σ(日增压缩后 × 保留天数) × (1 + 副本系数)
```

示例：约 2.8TB/日原始量，压缩后约 560GB/日；消息保留 3 天约 1.7TB（含副本约 5TB）。

**成本估算**：单终端年化成本 = Σ(资源单价 × 规格 × 副本 × 12) ÷ 终端数；按租户、区域与环境分别归集，容量规划预留 20% 余量。

**资源规格（单区域 10 万终端，需压测校准）**

| 组件 | 规格 | 数量 |
|---|---|---|
| 接入服务 | 2C4G | 每协议 2–4 副本 |
| 标准化与身份 | 4C8G | 6–10 副本 |
| 检测服务 | 4C8G | 4–8 副本 |
| 执行服务 | 2C4G | 3 副本 |
| 消息中间件 | 8C32G + 1TB SSD | 3 节点 |
| 关系库 | 8C32G + 500GB | 1 主 1 备 |
| 时序库 | 8C32G + 1TB SSD | 2 节点 |
| 缓存 | 4C16G | 3 主 3 从 |
| 对象存储 | — | 按 30 天写入量规划 |

**中心控制面容量（20 区域、200 万终端）**

中心不承载事件与终端明细，负载由控制指令、心跳、聚合指标与审计摘要构成：

| 负载 | 估算 | 说明 |
|---|---|---|
| 节点心跳 | ≈ 区域数 × 50 节点 ÷ 30s ≈ 33 QPS | 含健康与容量上报 |
| 聚合指标 | ≈ 20 区域 × 1,000 序列 ÷ 60s ≈ 333 点/秒 | 区域聚合后上报，非明细 |
| 配置与对账 | < 10 QPS | 5 分钟对账周期加变更触发 |
| 审计摘要 | 按日聚合，写入 < 50 QPS | 明细留在区域 |

中心 PG 以配置、元数据与区域聚合指标为主，20 区域规模下 5 年数据量预计 < 1TB；建议中心 PG 8C32G 主备 + 1TB、Redis 4C16G（3 主 3 从）、BFF 与治理服务各 3 副本 2C4G。中心容量按区域数线性扩展，单区域终端规模变化不影响中心规格。

### 10.2 性能设计要点

- 批量：消费侧批量拉取（500–2000 条）、批量写库、同设备合并评估。
- 索引：查询走覆盖索引；大表按月分区；时序走连续聚合。
- 缓存：规则、策略、名单、设备画像多级缓存（本地 + 分布式）；击穿时单飞加载。
- 异步：审计、通知、报表、归档全异步；主链路仅保留必要同步。
- 限流：接入令牌桶、网关限流、查询并发上限与重查询独立队列。
- 慢查询：超过 500ms 记录并采样执行计划；报表走只读副本。

### 10.3 压测与容量门禁

- 场景：稳态（1 倍）、峰值（3 倍）、长稳（24 小时）、故障注入（消息分区下线、主备切换）。
- 门槛：时延达标、错误率低于 0.1%、无消息丢失、积压可在 10 分钟内消化。
- 门禁：每次大版本必须通过容量回归，报告归档。

---

## 11. 可观测性与运维设计

### 11.1 指标体系

| 类别 | 指标 |
|---|---|
| 接入 | 采集事件数、采集错误数、活跃连接数、采集延迟 |
| 管道 | 消费积压、处理耗时、死信数量 |
| 检测 | 检测总量（按结论）、规则命中数、规则耗时、未知结论占比 |
| 执行 | 动作总量（按状态）、成功率、回读失败数、执行时延 |
| 告警 | 未关闭告警数、平均确认时长、告警噪声比 |
| 平台 | 接口时延、错误率、SLO 燃烧率、资源使用率、连接池与线程池使用率 |

### 11.2 日志与追踪

- 级别：ERROR（需人工）、WARN（自愈或降级）、INFO（关键业务）、DEBUG（按需限时）。
- 必填字段：时间、级别、服务、追踪号、租户、区域、设备、事件、错误码、消息。
- 采样：错误全采，正常 1%，慢请求（超过 1 秒）全采。
- 追踪：HTTP、gRPC、消息统一透传追踪上下文；采集、检测、执行三段链路必须完整。

### 11.3 SLO 与错误预算

| SLO | 目标 | 计算方式 | 告警 |
|---|---|---|---|
| 检测时延 | P95 ≤ 10s | 直方图分位 | 1 小时燃烧率超过 2 |
| 处置成功率 | ≥ 99% | 成功指令 / 总指令 | 15 分钟低于 98% |
| 接口可用性 | ≥ 99.95% | 非 5xx 比例 | 5 分钟错误预算燃烧 |
| 区域同步滞后 | ≤ 60s | 版本时间差 | 超过 5 分钟 |

错误预算耗尽时冻结非紧急发布，优先修复可靠性问题。

### 11.4 运维能力

| 能力 | 设计 |
|---|---|
| 发布 | 镜像不可变 + Helm/Kustomize；金丝雀 5%→25%→100%；指标越界自动回滚 |
| 配置 | 配置与密钥版本化；变更审计；灰度生效 |
| 巡检 | 每日自动巡检（证书、磁盘、积压、对账、备份）并生成报告 |
| 自愈 | 探针重启、自动扩缩容、消费再均衡、主备自动切换 |
| 应急 | 急停开关、只读模式、单区域摘流、规则回滚、名单批量撤销 |
| 值班 | 告警分级、升级路径、每类告警配套操作手册（告警 Runbook 索引见 `docs/runbook.md` 附录 A，覆盖 `RB-OPS-01`～`RB-OPS-12`） |

**告警分级与响应**：P1 立即处置（5 分钟内响应，自动升级至值班主管）、P2 15 分钟、P3 1 小时、P4 次日；错误预算采用 1 小时、6 小时、3 天多窗口燃烧率联合判定。

---

## 12. 部署设计

### 12.1 环境规划

| 环境 | 用途 | 规模 |
|---|---|---|
| 开发 | 功能开发与联调 | 单区域最小化部署 |
| 测试 | 功能与集成测试 | 单区域 + 模拟设备 |
| 预发 | 预发布与压测 | 生产同构四分之一规模 |
| 生产 | 正式运行 | 中心 + 多区域 |

### 12.2 组件与资源清单（生产，单区域）

| 组件 | 形态 | 副本 | 资源 |
|---|---|---|---|
| 网关与 BFF | Deployment | 3 | 1C2G |
| 治理与运营服务 | Deployment | 3 | 2C4G |
| 接入服务（按协议） | Deployment | 2–4 | 2C4G |
| 标准化与检测 | Deployment | 4–8 | 4C8G |
| 执行服务 | Deployment | 3 | 2C4G |
| 消息中间件 | StatefulSet 或托管服务 | 3 | 8C32G/1TB |
| 关系库 | 主备集群 | 1 主 1 备 | 8C32G/500GB |
| 时序库 | StatefulSet | 2 | 8C32G/1TB |
| 缓存 | 集群 | 3 主 3 从 | 4C16G |
| 监控 | Deployment | 2 | 4C8G |
| 可视化 | Deployment | 1 | 1C2G |

#### 12.2.1 调度与放置

节点负载分值 = 0.3×CPU 使用率 + 0.2×内存使用率 + 0.3×消费积压率 + 0.2×网络出向（0–100），用于副本分布与扩缩容决策，不采用任务迁移式调度。
- 放置约束：区域数据不跨域放置；执行服务优先就近设备网段；接入按协议反亲和；身份与检测按 device_id 分区粘性；数据库与消息副本跨可用区。
- 扩缩容指标：消费积压、P99 时延、队列深度；缩容需等待在途请求完成与位点提交，单批不超过 20%。

### 12.3 网络与端口

| 来源到目标 | 端口 | 用途 |
|---|---|---|
| 采集源到接入 | 514/6514、162、2055、443 | Syslog、SNMP、流数据、接口 |
| 区域到中心 | 443、9093 | 管理通道、消息镜像 |
| 执行到设备 | 22、830、443 | SSH、NETCONF、REST |
| 内部组件 | 5432、6379、9092、9200、4317 | 数据库、缓存、消息、检索、遥测 |

网络策略默认拒绝，按上表白名单开放；跨域仅放行控制与管理通道。

### 12.4 发布与升级

- 应用：构建、扫描、测试 → 镜像签名 → 部署 → 金丝雀 → 全量；失败自动回滚。
- 数据：迁移脚本随版本发布，先扩展后收缩，跨两个版本完成。
- 规则与策略：与应用发布解耦，走规则发布流程（灰度加回滚）。
- 节点升级：分批摘流、升级、健康检查后回池，单批不超过 20%。
- 变更分级：标准变更（预授权模板）、一般变更（主管审批）、紧急变更（事后补审），分级决定审批层级与观察窗口。
- 变更窗口：默认仅在工作日窗口内执行；季度结账、审计期与重大活动期进入冻结日历，期间仅允许紧急变更。
- 变更前检查：依赖健康、备份可用、回滚脚本与容量余量四项检查单未通过不得发布。
- 变更后验证：金丝雀观察窗口内核对核心 SLO 与错误预算，越界自动回滚并保留现场证据。

### 12.5 交付物与初始化

- 交付物：部署包（Helm Chart）、镜像清单与物料清单、初始化脚本、部署手册、运维管理手册（`docs/runbook.md`，TCGP-RB-001）、用户使用手册（`docs/user-manual.md`，TCGP-UM-001，含管理员操作指引）、验收报告模板。
- 初始化：创建租户与区域 → 配置数据源 → 导入名单 → 启用合规模板（仅告警）→ 观察两周 → 开启处置。

---

## 13. 测试与验收设计

### 13.1 测试策略

| 层级 | 范围 | 方法与工具 | 准入门槛 |
|---|---|---|---|
| 单元测试 | 领域逻辑、算法、状态机 | 单元测试框架；核心域覆盖率 ≥70%（当前口径：控制面 JaCoCo、数据面核心域 Go 覆盖率、算法 pytest 覆盖率；门户前端仅要求 lint/typecheck/vitest 用例通过，前端不纳入 70% 覆盖率门禁，见 G2-28 决策） | 编译通过 + 覆盖率 |
| 契约测试 | 接口、消息结构 | 兼容性检查、消费者契约测试 | 兼容级别校验通过（事件 BACKWARD_TRANSITIVE，RPC FULL） |
| 集成测试 | 服务 + 消息 + 存储 | 容器化依赖 | 主流程用例全部通过 |
| 端到端测试 | 采集到处置到审计 | 模拟设备与流量回放 | 关键用例 100% |
| 性能测试 | 吞吐、时延、长稳 | 压测工具 + 流量生成 | 达到 10.3 门槛 |
| 安全测试 | 认证授权、越权、注入、传输 | 静态与动态扫描、渗透测试 | 无高危漏洞 |
| 混沌测试 | 依赖故障、网络分区 | 混沌工程平台 | 降级符合 9.3 |
| 兼容性测试 | 设备型号与固件、浏览器 | 设备实验室、回放 | 主力型号全覆盖 |
| 验收测试 | 业务场景 | 真实或仿真环境 | 用户确认签字 |

### 13.2 关键测试用例

完整用例集在测试计划中维护；下表为跨域关键用例，每条功能需求至少对应 1 条测试用例。

| 用例 | 场景 | 期望结果 |
|---|---|---|
| TC-ENF-01 | 下发阻断后回读成功 | 状态生效，审计完整 |
| TC-ENF-02 | 设备不可达 | 重试后入死信并告警，其他设备不受影响 |
| TC-ENF-03 | 重复提交同一指令 | 返回同一指令号，设备仅生效一次 |
| TC-ENF-04 | 回读不一致 | 触发补偿回滚，状态为已回滚 |
| TC-RULE-01 | 灰度期间指标越界 | 自动暂停并回滚 |
| TC-RULE-02 | 区域离线 72 小时后恢复 | 对账一致，无重复执行 |
| TC-IDN-01 | 同 MAC 多 IP、多来源冲突 | 按权重合并并产生待确认项 |
| TC-POL-01 | 临时放行到期 | 自动失效并通知 |
| TC-AUD-01 | 篡改审计记录 | 哈希链校验失败并告警 |
| TC-SEC-01 | 跨租户访问设备 | 拒绝并记录越权审计 |
| TC-PERF-01 | 3 倍峰值持续 1 小时 | 时延达标、无丢失、积压快速消化 |
| TC-CHAOS-01 | 消息节点下线 | 自动接管，无数据丢失 |
| TC-CHAOS-02 | 中心整体不可用 | 区域自治，恢复后对账一致 |
| TC-ING-01 | Syslog TLS 断链后重连 | 有界缓冲不丢失，恢复后补传或告警 |
| TC-ING-02 | 数据源超限洪泛 | 令牌桶限流生效，丢弃计数与告警完整，其他源不受影响 |
| TC-NRM-01 | 解析失败样本重放 | 死信保留原始样本与原因，重放成功 |
| TC-IDN-02 | 随机化 MAC 终端接入 | 降级为认证身份生成 device_id，不产生重复设备 |
| TC-IDN-03 | 同一账号多设备接入 | 证书指纹优先；账号仅标记 user_bound，不单独生成稳定 device_id |
| TC-IDN-04 | device_id 派生与优先级 | 同一规范化键派生结果稳定且不可逆；优先级为全局 MAC > 证书指纹 > 设备证明后的账号 > IP+Hostname > sysName；跨区域生成新 ID |
| TC-DET-01 | 规则版本热切换 | 在途请求使用旧版本，新请求使用新版本，无中断 |
| TC-DET-02 | 单规则执行超时 | 该规则超时不影响整体评估，结果标记未知并告警 |
| TC-DET-03 | 脱敏视图开启时的 CIDR 与名单检测 | `ip_in_range`、`cidr`、`in_list` 正常命中；检测使用内部受控明文，对外结果仍脱敏 |
| TC-POL-02 | 10 万条名单匹配 | 布隆过滤器加速生效，匹配时延达标 |
| TC-ALT-01 | 高危告警 15 分钟未确认 | 按策略升级并通知上级 |
| TC-AUD-02 | 审计导出 | 水印、签名、审批齐全，导出行为本身被审计 |
| TC-AUD-03 | 区域与中心审计同时写入 | 两条链独立且序号连续，中心根哈希校验通过 |
| TC-GOV-01 | 区域断网 72 小时后恢复 | 版本对账一致，冲突人工确认，无重复处置 |
| TC-SEC-02 | 敏感字段跨域查询 | 仅返回脱敏值与 HMAC 标识，明文不出域 |
| TC-SEC-03 | 尝试获取 HMAC 盐并枚举 MAC | 盐仅在 KMS 内使用，应用与导出均不可获取，越权访问被拒绝 |
| TC-SEC-04 | 废止区域密钥与 identity pepper | 区域数据不可解密；中心侧对应 HMAC 映射同步删除，无法再关联 |
| TC-SEC-05 | 落盘字段与随机 MAC 冲突检查 | MAC、IP、主机名均为密文，等值查询走 HMAC；随机 MAC 不触发唯一冲突，CIDR 匹配仍可用 |
| TC-SEC-06 | 名单 L3 信封加密与 DEK 轮换 | 非目标区域无法解封；DEK 轮换后历史数据可读；明文不落盘 |
| TC-DATA-01 | 中心全球态势与设备下钻 | 中心仅返回区域聚合指标，无单设备摘要；下钻经联邦查询且结果不落中心库 |
| TC-DATA-02 | 分层保留到期检查 | 业务明细 30–90 天、审计热数据 180 天、资产长期归档；到期删除可审计 |
| TC-AI-01 | 模型漂移越界 | 自动回滚上一模型版本并告警 |
| TC-CHAOS-03 | 对象存储不可用 | 本地有界缓冲，恢复后补写，超限告警 |
| TC-I18N-01 | 时区与双语切换 | UTC 存储、本地展示正确，中英文完整 |

### 13.3 测试环境与数据

- 四套环境：开发、测试、预发、生产；预发与生产同构四分之一规模。
- 数据：脱敏生产样本加合成流量；禁止真实个人数据进入非生产环境。
- 设备：覆盖主流交换机与防火墙厂商各至少一款；不支持型号按能力声明跳过并告警。
- 数据构造：提供设备与流量生成器（设备类型、OS 版本、协议样本、异常流量模板），支持按测试场景一键造数并可重复回放。

### 13.4 验收标准

| 类别 | 标准 |
|---|---|
| 功能 | 批次范围内需求 100% 通过，P0 缺陷清零，P1 缺陷有明确计划 |
| 性能 | 10.3 门槛全部达标，报告归档 |
| 可靠性 | 混沌与灾备演练通过，RPO/RTO 达标 |
| 安全 | 无高危漏洞，渗透问题闭环，越权用例全部通过 |
| 合规 | 审计留存、脱敏、跨境策略验证通过 |
| 文档 | 设计、接口、部署文档齐备并通过评审；系统运维管理手册（`docs/runbook.md`）与系统用户使用手册（`docs/user-manual.md`）通过评审，配套培训/演练记录通过并留存在手册附录 |

---

## 14. 实施计划、团队与风险管理

### 14.1 阶段计划

| 阶段 | 目标 | 关键交付物 | 退出条件 |
|---|---|---|---|
| 阶段一 契约冻结 | 统一模型与接口 | 数据模型、事件契约、动作模型、规则 DSL、错误码 | 契约评审通过，兼容性检查生效 |
| 阶段二 单区域闭环（R1） | 打通检测与处置 | 接入、标准化、身份、检测、执行、告警、审计、门户基础 | 单区域 2,000 终端验收通过 |
| 阶段三 多区域运营（R2） | 全球化与合规 | 多区域部署、自治与对账、名单高级能力、审计归档、报表、准入联动 | 3 区域、1 万终端、断网演练通过 |
| 阶段四 规模化与智能（R3） | 智能与降本 | 行为基线、标准库、SLO 与灾备、容量优化、门户定制 | 10 万终端压测与误报指标达标 |

> 阶段时长为相对估算，以资源投入与评审结论为准；每阶段完成验收与复盘，未达标不得进入下一阶段。

### 14.2 团队与职责

| 角色 | 人数建议 | 职责 |
|---|---|---|
| 架构师 | 1–2 | 架构决策、评审、跨团队协调 |
| 控制面开发 | 4–6 | 治理、运营、规则、审计、报表 |
| 数据面开发 | 4–6 | 接入、适配器、管道、执行服务 |
| 规则工程 | 2 | DSL、规则引擎、样例库、标准映射 |
| 前端开发 | 2–3 | 门户、可视化、主题 |
| 算法工程 | 2 | 特征、训练、模型服务、漂移监控 |
| 测试工程 | 3 | 自动化、性能、混沌、兼容性 |
| SRE | 2 | 部署、容量、演练、值班 |
| 产品与项目 | 1–2 | 需求、排期、验收 |

### 14.3 风险登记册

| 编号 | 风险 | 概率 | 影响 | 应对 | 责任 |
|---|---|---|---|---|---|
| R-01 | 设备型号长尾导致适配成本失控 | 高 | 高 | 明确支持清单；能力声明与通用兜底；适配器认证分级 | 数据面负责人 |
| R-02 | 规则 DSL 设计过度复杂 | 中 | 中 | 场景模板起步，仅扩展必要原语，样例驱动 | 规则工程 |
| R-03 | 多语言技术栈推高运维成本 | 中 | 中 | 统一构建、发布与观测；边界清晰 | 架构师 |
| R-04 | 多区域状态漂移 | 中 | 高 | 版本、对账、冲突人工确认；定期演练 | 控制面负责人 |
| R-05 | 性能目标未达 | 中 | 高 | 早期压测、容量门禁、水平扩展预案 | SRE |
| R-06 | 行为分析误报影响业务 | 中 | 高 | 默认只告警、灰度、人工确认、一键回滚 | 算法负责人 |
| R-07 | 跨境合规评估延期 | 中 | 高 | 尽早启动法务评估；区域化默认不出域 | 合规 |
| R-08 | 范围膨胀导致延期 | 高 | 中 | 严格分期、最小闭环、变更评审 | 项目经理 |
| R-09 | 关键人员流失 | 低 | 中 | 文档化、结对、决策记录沉淀 | 项目经理 |
| R-10 | 供应链漏洞 | 中 | 中 | 物料清单、依赖扫描、镜像签名与准入 | 安全 |

---

## 15. 需求追踪矩阵

> 本矩阵保留 V1.4 的完整目标范围，并区分“目标设计”与“当前实现”。“目标设计已覆盖”仅表示本方案给出设计与验收路径，**不表示代码已实现或验收已通过**。截至 2026-12-26，M1～M5 开发态及开发测试环境符合性验收均已收口（M1 `main@1787fb2`、M2 `main@a94ea85`、M3 `main@2f324b0`、M4 `main@98acf2f`、M5 `main@8596d5d`/v0.9.0 及 v0.10.0 `d84b14f`；证据见 [final-acceptance.md](../final-acceptance.md)、[m5-acceptance.md](../m5-acceptance.md)、[m5-traceability.md](../m5-traceability.md)、[staging-k3s.md](../staging-k3s.md)）；2026-12-26 规划需求复审进一步识别内部缺口与文档漂移（见 `.trae/specs/audit-planning-gaps-recheck/spec.md`），目标生产/外部环境能力仍归 M6，不得据此矩阵标记为生产已覆盖。**2026-12-26 复审整改状态**：G2-01～G2-32 内部可整改项已在本地工作区补齐代码/迁移/契约/测试或按 ADR-0015/0016 记录受控边界（数据面运行态名单目录与时间窗阈值/历史、DLQ 内部端点与重放、采集任务入管线、设备证明/NAT、告警升级渠道与对象、审计过滤下推/全量分页、控制面 ECS JSON 日志/跨服务 trace/1% 采样/USE 指标模板、生产默认关闭明文 Syslog、Terraform 骨架、联邦权限+字段白名单+审计 ADR-0015、影子模式与样本抽取、首批 P0 规则库 `rules/initial/` 与 `rule-library.md`、合规材料初稿、M6 双跑/回滚门禁、V11 contract 清理受控计划、连接级并发上限、名单 CRUD/停用/30 秒到期回收、准入 RATE_LIMIT 显式拒绝与空集合 ACK、积压/证书运维告警、上级组回退/漂移定时任务、漏洞 SLA 发布阻断、回滚脚本/PR 门禁、幂等结果 PostgreSQL 持久化 V24/策略冻结闸门、M6 口径与文档漂移、金丝雀模板等）；残余受控边界（TCP 有界磁盘缓冲、DLQ/样本内部端点 BFF 页面、目标环境现场/外部资源）见 ADR-0016 与 M6 承接，不据此宣称生产已覆盖。

| 需求 | 目标批次 | 设计章节 | 测试与验收 | 当前实现状态 |
|---|---|---|---|---|
| FR-ING-01~07 | R1 基础；后续协议扩展 | 5.1、4.2、12.3 | 接入用例、TC-PERF-01 | 目标设计已覆盖；R1 基础双入口（Syslog/HTTP Pull）已在本地单节点 K3s staging 与 Compose 验收（1787fb2）；M3 开发态补齐协议处理器插件 SPI（`internal/ingest/plugin`：Register/Load/Start/Stop/Status/UpdateConfig、panic recover 与自动重启、内置 `syslog`/`http_pull`/`webhook`（HTTP Push，Bearer Token 鉴权、JSON/CEF/LEEF 接入）、独立进程插件 JSON 行协议与 `INGEST_PROCESS_PLUGINS_FILE`、内部插件管理端点 `GET /api/v1/ingest/plugins` 及 start/stop/config）与 CEF/LEEF 兼容解析（字段映射、缺时间回退、普通 JSON 保持），DHCPv4 原生 UDP 接入（内置 `dhcp` 插件、固定头与常用选项解析、畸形包丢弃、热更新，`dhcp.option55` 接入指纹提取）、DNS 原生 UDP/TCP 接入（内置 `dns` 插件、A/AAAA/CNAME/PTR/MX/TXT/SRV/SOA 解析与压缩指针保护，PTR 衔接 `ip_hostname` 设备键）、RADIUS 计费请求原生 UDP 接入（内置 `radius` 插件、RFC 2866 认证字校验、常用计费与身份属性解析、畸形包丢弃与热更新）、SNMP Trap/Inform 原生 UDP 接入（内置 `snmp` 插件、v1/v2c 与 v3 noAuthNoPriv/authNoPriv/authPriv 解析、USM HMAC-MD5/SHA/SHA256/SHA512 认证与 AES-128-CFB 加密、USM 150 秒时间窗防重放、完整性/BER 边界校验、sysName 映射 `sysname` 设备键、sysDescr 接入指纹提取）、NetFlow v5/v9、IPFIX 与 sFlow v5 原生 UDP 接入（内置 `flow` 插件、模板缓存隔离/过期/撤销、企业字段与变长字段、sFlow 采样头与扩展记录/计数器、时间与计数器映射）、TACACS+ 计费请求原生 TCP 接入（内置 `tacacs` 插件、MD5 链式加减密、Accounting-Request 解析、未加密/非计费/畸形报文拒绝），以及按数据源独立限流（数据源 `ratePerSecond`/`burst`/`maxInFlight` 经 `LimitCache` 周期刷新由 `LimiterRegistry` 按 `source_id` 解析并支持热更新，未配置回落全局默认），以及 Prometheus 抓取与 Remote Write 兼容适配器（内置 `prometheus_pull`/`prometheus_write` 插件、文本暴露 0.0.4 解析、Snappy+Protobuf Remote Write v1 解码、`__name__` 提指标、Bearer/专属令牌鉴权与大小/样本上限、热更新）与 OpenTelemetry OTLP/HTTP JSON 接收适配器（内置 `otel_http` 插件、`/v1/logs` 与 `/v1/metrics`、AnyValue/特殊浮点解析、日志记录与 gauge/sum/histogram/summary/exponential_histogram 数据点事件、属性身份映射与热更新）、InfluxDB 行协议 HTTP 写入适配器（内置 `influx_write` 插件、`/write`/`/api/v2/write` 兼容 Telegraf/Vector/自定义 SDK、转义与字段类型/精度解析、标签身份映射与热更新）以及 Fluentd Forward v1 协议 TCP 适配器（内置 `fluent_forward` 插件、Message/Forward/PackedForward/CompressedPackedForward 与 chunk ack、EventTime/浮点时间、msgpack 流式解析与热更新，兼容 Fluentd/Vector/Logstash）与 Beats/Lumberjack v2 协议 TCP 适配器（内置 `beats` 插件、W/D/J/C 帧与 ACK、zlib 压缩帧、Filebeat/Logstash 扁平/嵌套身份字段映射与热更新）；AD/LDAP 目录与认证按 ADR-0006 由企业 IdP 联邦/组同步完成（平台不直连 AD），Zeek/Suricata 经既有适配器转发接入、旁路容器编排与现网联调纳入 M6 生产级验收 |
| FR-NRM-01~04 | R1 基础；后续扩展 | 5.2、7.4 | 标准化用例、死信重放 | 目标设计已覆盖；R1 基础标准化与死信幂等重放已验收（1787fb2）；M3 开发态补齐标准化映射配置按源类型版本化（配置版本类型 `NORMALIZATION` + 范围 `source:<SOURCE_TYPE>`，正文含映射 `version`、字段映射、枚举归一、单位换算、时区归一）、规则/配置同步校验后 `normalize.Registry` 原子热更新、期望状态移除恢复默认、离线状态恢复、非法映射保留上一版本并上报 `CONFIG_SYNC_REJECTED`，以及控制面 `POST /api/v1/configs/{configId}:rollback` 生成新 PUBLISHED 版本 + `config.rollback` 审计与数据面热回滚（历史版本显式 `Rollback`）；错误策略按数据源 `config.errorPolicy`（SKIP 丢弃计数 / DEGRADE 生成质量分受控且不回显原始报文的降级事件 / BLOCK 默认死信+告警）与区域表周期刷新缓存；事件 ID 按 TTL（默认 24h 最大重放窗口）去重并支持 Redis `SET NX PX`（故障回落内存）与死信释放重放；实现边界见 ADR-0016 与 2026-12-26 规划需求复审报告 |
| FR-IDN-01~05 | R1 基础；后续扩展 | 5.3、7.2 | TC-IDN-01~04 | 目标设计已覆盖；R1 基础身份派生/HMAC/密钥职责/脱敏已验收（1787fb2）；M3 开发态补齐人工合并/拆分（V22、合并别名与可逆快照）、被动指纹分类（UA/JA3/DHCP Option 55/SNMP 描述 SPI、低置信度复核、事件入库分类与修正）、指纹库运营（V24、规则 Upsert、复核与准确率统计、控制面 BFF/审计与门户弹窗）、终端在线状态机/IP-MAC 绑定历史/IP 池（V25、5m/24h/90d 周期扫描、掩码历史查询、CIDR 池利用率与审计、控制面 BFF/门户）、身份字段来源可信度融合与跨设备冲突待确认队列（V26、来源权重与 24h 衰减裁决、冲突队列掩码查询/确认/审计、控制面 BFF/门户）以及设备画像属性补齐（V30 `device.open_ports`、事件显式字段与指纹分类优先写入厂商/型号/OS 类型与版本/开放端口、增量保留与合并拆分继承、设备列表/前端画像展示）；G2-04 复审整改补齐设备证明账号键与 NAT 观测标记接线（`ObservationFlags`）；实现边界见 [ADR-0016](../adr/0016-design-realization-deviations.md) 与 2026-12-26 规划需求复审报告 |
| FR-DET-01~05 | R1 核心；R2 灰度/定时 | 5.4、5.5、6.3 | TC-DET-01~03、TC-RULE-01~02 | 目标设计已覆盖；R1 核心检测评估/Outbox/Kafka 幂等已验收（1787fb2）；M3 开发态补齐规则执行成本排序/单规则超时（FR-DET-05）、规则影响面评估（`POST /api/v1/rules:impact` 基于脱敏样本估算命中设备数/命中率与按目标设备总数外推、门户影响面预览）、规则冷却窗口下发（`window.cooldown` → FAIL 结果与事件 `cooldown_ms`）、规则/策略/配置同步校验失败保留上一版本并写入统一告警中心（`rulesync.AlertSink` 上报 `RULE_COMPILE_FAILED`/`POLICY_SYNC_REJECTED`/`CONFIG_SYNC_REJECTED` 到 `source=PLATFORM`）与风险累计（V28 `risk_score`/`risk_contribution`，5m 评估窗口、同规则去重、置信度缩放、阈值映射、Outbox/查询/门户输出），M3 开发态补齐规则发布 FULL/INCREMENTAL/CANARY/SCHEDULED 灰度与生效窗口、ACK 失败自动暂停与 `rule.release.paused` 审计（M3-03）及规则/策略/配置期望状态下发热替换与离线恢复；M5-05/M5-06 逐条复核补齐 `today/now/ago` 相对时间函数与 `ip_in_range`/`mac_oui` 算子双端校验/执行（ADR-0013、dev-verification-records.md §4.64），运行态名单/历史接线与时间窗阈值等复审整改见 `.trae/specs/audit-planning-gaps-recheck/tasks.md` 与 ADR-0016 |
| FR-POL-01~06 | R1 核心；R2 高级名单 | 5.6、7.2 | TC-POL-01、TC-SEC-06、批量导入用例 | 目标设计已覆盖；R1 核心规则发布/审批/回归门禁/回滚已验收（1787fb2）；M3 开发态补齐高级名单（四类匹配、10 万布隆、CSV/TSV/JSON/XLSX 导入、生效窗口/到期回收、跨域信封加密/DEK 轮换、PostgreSQL 持久化与区域审计链、脱敏导出）及误报驱动的名单动态解封与关联告警自动关闭（按设备+规则 `RESOLVED→CLOSED`、旧通知丢弃与审计）；M5-05/M5-06 逐条复核补齐 `internal/autoblock` 自动拉黑链路（威胁规则前缀/合规失败/行为异常显式开关、UPSERT 到期与 `list.entries.auto_block` 审计；行为异常触发遵守 FR-AI-04 默认关闭，ADR-0013、dev-verification-records.md §4.64）；目标环境 KMS/多 KEK 与真实跨域现场待 M6 生产级验收 |
| FR-ENF-01~07 | R1 基础；R2 准入与适配扩展 | 5.7、9.1–9.3 | TC-ENF-01~04 | 目标设计已覆盖；R1 模拟适配器/回读/补偿/重试/DLQ 已验收（1787fb2；真实 VRP 仅历史单档位 D4 验证）；M2-04 已补齐高风险动作审批/双人复核（单人替代声明）/生效窗口/自动到期与审批 API（#189/#201/#202，V9 迁移与主链 E2E）；M3 开发态补齐 R2 准入联动、设备配置快照/差异比对/一键恢复（FR-ENF-07，V23、下发前自动快照与回读校验、控制面 BFF/审计与门户交互）、统一动作模型 `RATE_LIMIT` 执行与设备维度熔断（FR-ENF-01/03，5 次失败熔断 30 秒、半开单探测、`ENFORCEMENT_CIRCUIT_*` 配置与 `CIRCUIT_OPEN` 可重试错误）以及同设备串行执行分布式租约锁（§5.7，`action.lease_until` 设备租约 + `pg_advisory_xact_lock` 领取串行、跨设备并行与租约到期接管）和规则冷却窗口动作保护（按 `deviceIdHash + ruleId` 在 `window.cooldown` 内拦截重复动作、同 `command_id` 重放幂等），真实厂商适配矩阵与现网 NAC 联调未验收 |
| FR-ALT-01~04 | R1 基础；后续运营 | 5.8、11.4 | 告警状态机用例 | 目标设计已覆盖；R1 基础告警与失败终态审计已验收（1787fb2）；M2-04 已补齐区域告警 `alert/alert_event` 状态机、去重聚合、自动升级阈值、查询/处理 API、通知持久重试/降级/失败告警与审计（#190/#204/#205，V10 迁移、主链 E2E）；M3 开发态补齐告警维护窗口静默/延迟补发、两级升级、容量/证书/投递失败运维告警、动态解封关联告警自动关闭（含 `action.rule_id` 透传与 `alert.resolved`/`alert.closed` 审计）以及同设备同规则 5 分钟聚合计数与来源事件键幂等（V29 `alert_occurrence`、`alert_event.seq`，聚合写 `RECURRED` 事件不重复通知，`SyncActionAlerts` 跨命令合并与重复同步幂等）；平台运维告警补齐节点离线（节点令牌认证 `GET /api/v1/nodes:health` 节点健康快照 → `NODE_OFFLINE`）、磁盘使用率过高（`ALERT_DISK_PATHS`/告警与严重阈值 → `DISK_USAGE_HIGH`）与接入/检测/处置错误率（窗口增量与最小样本 → `*_ERROR_RATE`）纳入统一告警中心（V29 不需要新表，稳定去重键聚合），并在条件恢复时自动将对应活跃告警迁移 `RESOLVED`（`ResolveActiveByDedupe`、写事件/通知/`alert.resolved` 审计、重复评估幂等）；通知模板可配置（`ALERT_NOTIFY_TEMPLATES`/`ALERT_NOTIFY_TEMPLATES_FILE` JSON 按渠道覆盖 subject/body，支持 `{{.Title}}` 等占位符、缺省回落默认模板、启动期语法/未知字段/占位符/控制字符校验与主题头注入清理，邮件/Webhook/SMS/IM/日志适配器渲染）及维护窗口结束摘要补发（同窗口延迟通知合并为 `DIGEST` 摘要通知、成功后批量置 `SENT`、失败按退避重试/降级）；M5-05/M5-06 逐条复核补齐可配置告警抑制规则（V36 `alert_suppression_rule`、设备摘要/规则 ID/动作类型维度、`/api/v1/alert-suppression-rules` API 与门户管理、fail-open 抑制通知并写 `suppressed_by` 审计，ADR-0013、dev-verification-records.md §4.64）；外部商业通知渠道与 SLO 告警由 M6 承接 |
| FR-AUD-01~04 | R1 审计；R2 归档 | 5.9、8.6 | TC-AUD-01~03、TC-DATA-02 | 目标设计已覆盖；R1 双链审计/篡改检测/待补写恢复已验收（1787fb2）；M3 开发态补齐热归档 + 文件系统 WORM 替身/S3 Object Lock 对象存储、每日根哈希锚定与中心连续性校验、归档失败有界缓冲与告警、带审批/水印/签名的审计导出与到期删除证明（详见 dev-verification-records.md §4.7）；M5-05/M5-06 逐条复核补齐操作审计会话指纹（SHA-256 派生不落原始会话令牌）与结构化 `changedFields` 自动推导、V19 迁移、待补写队列同步及查询/导出/门户展示，哈希链对存量记录保持兼容（ADR-0013、dev-verification-records.md §4.64）；目标对象存储/WORM、跨境/留存合规现场验证纳入 M6 生产级验收 |
| FR-RPT-01~02 | R2 | 5.12、7.3 | 报表验收 | 目标设计已覆盖并开发态实现：合规率/覆盖率/处置率/误报率与区域对比报表、分页/时区/脱敏、带审批与签名的导出、订阅 CRUD/定时投递/失败退避重试与审计（LOG/Webhook/IM/Email 通道，dev-verification-records.md §4.8）；真实外部 SMTP/IM/Webhook 通道与大数据量预聚合归 M6-04/M6-05；自定义 BI 不在 FR 范围且 M3 明确不做，按复审整改删除该悬空承诺（见 `.trae/specs/audit-planning-gaps-recheck/spec.md` G2-30） |
| FR-AI-01~04 | R3 | 5.10、9.3 | 模型灰度与降级用例 | 目标设计已覆盖；M4 已开发态实现行为模型、模型注册/签名/指标、灰度/回滚、100ms 降级与 ALERT_ONLY 默认（[m4-acceptance.md](../m4-acceptance.md)、[m5-traceability.md](../m5-traceability.md)）；上游组基线回退/漂移定时任务按复审整改补齐，生产误报/召回/漂移目标归 M6-08 |
| FR-GOV-01~07 | R1 隔离；R2 自治/联邦；R3 标准库 | 5.11、8.2–8.7 | TC-SEC-01、TC-DATA-01、标准库验收 | 目标设计已覆盖；R1 租户/区域隔离、RBAC、RLS、L3 脱敏已验收（1787fb2）；M2-02 本地已完成 OIDC Authorization Code + PKCE、JWKS 校验/轮换、组映射/最小权限/ADMIN 独占/MFA 声明拒绝、会话 Cookie/CSRF/刷新轮换/登出与租户区域校验（#207/#208，本地标准 IdP 集成测试），break-glass 应急账号本地代码路径（PBKDF2 校验器文件、双人审批、24h TTL、强制审计与 P1 告警、紧急吊销）已实现并经本地标准 OIDC 端到端与状态机测试验证；真实企业 IdP/AD、多副本共享状态/离线审批与外部 KMS/Vault 现场联调及生产环境验证归 M6（M2 以本地标准组件/契约测试验证适配代码路径）；M3 开发态补齐区域自治（离线快照/本地缓冲/5 分钟对账/冲突人工确认/差异 CSV 导出，§4.3）、联邦查询下推（中心仅聚合、明细不出域，§4.5）与配置/规则同步校验回滚；M5-05/M5-06 逐条复核补齐策略版本历史/回滚/灰度/定时与区域实际版本 ACK 对账（控制面 V18 `policy_version`/`policy_region_state`、`policies/{id}/versions|rollback`、`policies:diff|ack`、门户策略版本与对账视图、数据面 `rolloutAllows` 与 ACK 上报，ADR-0013、dev-verification-records.md §4.64）；目标环境 72 小时断网与多区域现场验收纳入 M6 生产级验收，标准库已实现 36 条款/36 模板（G-10/ComplianceSeed），完整条款覆盖评审与正式测评按 M6-07/M6-08 与 D8 外部 |
| FR-OBS-01~02 | R1 基础；R3 SLO 完整化 | 5.13、11.1–11.3 | SLO 看板验收 | 目标设计已覆盖；数据面指标/JSON 日志/trace/脱敏已在 R1 验收，M4 已开发态实现 SLO 目录/错误预算/冻结闸门/Prometheus 规则/Grafana 看板；2026-12-26 整改补齐控制面 ECS JSON 日志、跨服务 trace 透传、自研采样覆盖与 USE 指标抓取模板，策略发布冻结已接入；目标 APM 与 SLO 现场校准归 M6-04 |
| FR-POR-01~03 | R1 基础；后续扩展与 R3 定制 | 5.12 | TC-DATA-01、验收测试 | 目标设计已覆盖；R1 基础页/角色/无障碍/Playwright 已验收；M4/M5 已开发态实现全部治理页面、门户品牌/主题/文案版本流（V23/G-13）、SSE 实时推送（ADR-0012）与中英双语；目标生产浏览器/语言矩阵归 M6-08 |
| NFR-PERF-01~05 | R1/R2/R3 分级容量 | 10.1–10.3 | TC-PERF-01 | 目标设计已覆盖；R1 本地基线已形成（[perf-baseline.md](../perf-baseline.md)），M4-01 容量模型/短时基线已开发态完成（100/300 EPS 探测 FAIL 已定位 #307）；目标硬件、5 万/10 万终端与 50,000 EPS 容量目标归 M6-05 未验收 |
| NFR-AVL/REL | R1 恢复；R2 自治；R3 灾备完整化 | 9.1–9.6 | TC-CHAOS-01/02、灾备演练 | 目标设计已覆盖；R1 恢复演练已验收，M3-02 完成本地确定性 72 小时自治演练、M4-04 完成灾备/备份恢复脚本开发态验证；目标 72 小时真实断网、主备切换 RPO/RTO 与 HA 归 M6-06 未验收 |
| NFR-SEC/CMP | R1 安全；R2 归档与合规验证 | 8.1–8.8 | TC-SEC-01~06、TC-DATA-02、渗透测试与合规检查 | 目标设计已覆盖；R1 安全隔离/脱敏/审计/RLS/密钥职责已验收，M3-07 完成本地 WORM 替身/S3 Object Lock 适配/根哈希/导出审批、G-17 默认 COMPLIANCE 禁止 bypass；真实 WORM/跨境/留存现场验证归 M6-07，正式等保/渗透按 D8 触发 |
| NFR-MNT/EXT/PRT | 跨阶段 | 4.8、12.4、11.4 | 发布、升级与部署验证 | 目标设计已覆盖；单集群 staging 在本地单节点 K3s 的 Helm/迁移/四类 smoke 已验证（1787fb2）；M2 验证本地/标准组件可复现的部署配置与脚本；M3 开发态补齐每日自动巡检报告（证书/磁盘/积压/对账/备份检查、UTC 日幂等生成、JSON 报告与 `latest.json`、区域审计 `inspection.report.generated`、内部查询/手动触发端点、Compose/staging 配置）；目标生产环境部署（默认 D/E 最小试点或 A/B/C）、多节点/HA、Argo CD 同步与发布现场演练归 M6，尚未验收 |
| NFR-I18N | 后续目标 | 1.6、5.12 | 多语言与时区用例 | 目标设计已覆盖；M4/M5 已完成中英双语词典、源码 key 扫描与门户时区展示开发态实现；企业 IdP 语言偏好与浏览器矩阵归 M6-08 未验收 |
| NFR-COST | R3 | 10.1、12.2 | 成本评审 | 目标设计已覆盖；M4-06 成本模型/优化清单已开发态完成（[cost-model.md](../cost-model.md)）；目标环境真实账单与成本评审归 M6-08 未验收 |

---

## 附录A 术语表

见 1.3。补充：`ISR`（同步副本集合）、`ACK`（区域确认）、`对账`（期望状态与实际状态比对并修复）。

---

## 附录B 设计质量核对表

| # | 核对项 | 结论 |
|---|---|---|
| 1 | 功能需求是否全覆盖并编号、分级 | 是（第 3 章） |
| 2 | 非功能需求是否量化并可验证 | 是（3.3，21 项） |
| 3 | 是否明确架构视图与依赖规则 | 是（4.2–4.4） |
| 4 | 是否为每个模块定义职责、接口、流程、异常 | 是（第 5 章） |
| 5 | 是否有接口契约与错误码 | 是（第 6 章） |
| 6 | 是否有数据模型、索引、分区与生命周期 | 是（第 7 章） |
| 7 | 是否覆盖 STRIDE 威胁与密钥治理 | 是（第 8 章） |
| 8 | 是否定义失败模型、幂等、降级与灾备 | 是（第 9 章） |
| 9 | 是否有容量公式与压测门禁 | 是（第 10 章） |
| 10 | 是否有 SLO、错误预算与运维手册要求 | 是（第 11 章） |
| 11 | 是否有部署拓扑、资源、端口与发布策略 | 是（第 12 章） |
| 12 | 是否有测试层级、用例与准出标准 | 是（第 13 章） |
| 13 | 是否有阶段计划、团队与风险登记 | 是（第 14 章） |
| 14 | 是否建立需求到设计与测试的追踪 | 是（第 15 章） |
| 15 | REV-02/03/07 复核问题是否闭环 | 是（V1.2 复核修订清单） |
| 16 | 复核缺口用例是否补齐 | 是（V1.3，13.2 新增 7 条） |
| 17 | 是否形成上线前能力与验证计划 | 是（附录E） |

---

## 附录C 编制依据

1. GB/T 8567-2006 计算机软件文档编制规范
2. IEEE 1016-2009 软件设计描述
3. GB/T 22239-2019 信息安全技术 网络安全等级保护基本要求
4. ISO/IEC 27001:2022 信息安全管理体系
5. CIS Controls v8
6. CloudEvents 1.0、OpenAPI 3.0、Protocol Buffers Language Guide
7. Google SRE Workbook、AWS Well-Architected Framework

---

## 附录D 规则 DSL 语法规范

**语法（EBNF 摘要）**

```ebnf
rule        ::= "{" "id" ":" IDENT "," "name" ":" STRING "," "version" ":" INT ","
                "scope" ":" scope "," "when" ":" condition "," "risk" ":" RISK ","
                "action" ":" action "," "window" ":" window "}"
scope       ::= "{" ["tenant" ":" IDENT] ["," "region" ":" (IDENT | "*")]
                ["," "deviceGroup" ":" IDENT] "}"
condition   ::= "{" "all" ":" "[" condition {"," condition} "]" "}"
              | "{" "any" ":" "[" condition {"," condition} "]" "}"
              | "{" "not" ":" condition "}"
              | predicate
predicate   ::= "{" "field" ":" FIELD "," "op" ":" OP "," "value" ":" value "}"
              | "{" "in_list" ":" "{" "list" ":" IDENT "," "field" ":" FIELD "}" "}"
              | "{" "time_window" ":" "{" "size" ":" DURATION "," "agg" ":" AGG "}" "}"
RISK        ::= "LOW" | "MEDIUM" | "HIGH" | "CRITICAL"
OP          ::= "eq" | "ne" | "gt" | "ge" | "lt" | "le" | "in" | "matches" | "cidr"
              | "ip_in_range" | "mac_oui" | "exists"
AGG         ::= "count" | "sum" | "distinct" | "rate"
value       ::= SCALAR | "[" SCALAR {"," SCALAR} "]" | TIME_FN
TIME_FN     ::= "{" "fn" ":" ("now" | "today" | "ago") ["," "timezone" ":" STRING]
                ["," "duration" ":" DURATION] "}"
action      ::= "{" "type" ":" ACTION_TYPE ["," "target" ":" IDENT]
                ["," "requireApproval" ":" BOOL] "}"
window      ::= "{" "cooldown" ":" DURATION ["," "effective" ":" TIME_RANGE] "}"
```

**类型与校验规则**

| 项 | 规则 |
|---|---|
| 字段 | 只允许字段字典中的白名单字段；字段类型与算子匹配（如 `cidr`/`ip_in_range` 仅接受 IP 字段，`mac_oui` 仅接受 MAC 字段） |
| 算子 | `matches` 的正则需预编译并限制回溯；`in` 仅用于枚举字段；`ip_in_range` 与 `cidr` 同义；`mac_oui` 归一化后比较 MAC 前 6 位（OUI） |
| 相对时间函数 | `now`/`today`/`ago` 仅用于 DATETIME 字段：参考时刻取 `event.timestamp`（缺失回退当前 UTC）；`today` 返回指定 IANA 时区（默认 UTC）当日 00:00 的瞬时；`ago` 为参考时刻减 `duration`；非法属性/时区/时长在编译期拒绝 |
| 时间窗 | `size` 上限 24 小时；`agg` 必须与字段类型兼容 |
| 名单引用 | 名单必须存在且状态为启用；跨租户引用直接拒绝 |
| 动作 | `ACTION_TYPE` 取自 5.7 统一动作模型；`requireApproval` 缺省按风险规则判定 |
| 版本 | DSL 携带 `dslVersion`；引擎按版本加载语法，旧版本规则只读并提示迁移 |

**唯一校验源**：DSL 的 JSON Schema 由规则工程维护并随规则引擎版本发布；编辑器、CI 与运行时使用同一 Schema，禁止各自实现校验逻辑。校验链见 5.5。

---

## 附录E 上线前能力与验证计划

### E.1 适用范围

本附录把 V1.4 设计转化为上线前的建设与验收清单。V1.4 编制时仓库尚无实现代码；截至 2026-12-22，仓库已有实现且 M1/R1 已完成重新验收（最终代码验证基线 `1787fb2`，main CI run 50961638892；本地单节点 K3s staging、Compose 主链/恢复/性能证据见 [final-acceptance.md](../final-acceptance.md)、[staging-k3s.md](../staging-k3s.md)、[recovery-drill.md](../recovery-drill.md)、[perf-baseline.md](../perf-baseline.md)），以下清单仍表示 R2/R3 与上线前目标能力验证要求，不是这些目标已完成证据。能力缺口分为两类：

1. 设计已覆盖，待开发、集成或部署；
2. 设计未到可实施粒度，需先补充设计或引入外部输入。

本附录中的阈值均为建议验收口径，需在项目启动时由业务、安全、运维与架构共同确认；本附录不替代项目计划、招标文件或合规认证结论。

### E.2 上线前关键能力清单

| 优先级 | 能力 | 支撑场景 | 当前状态 | 上线前完成标志 |
|---|---|---|---|---|
| P0 | 现网设备适配矩阵 | 违规隔离 | 内部扩展点已具备（G-07/G-12 PR #335），现网真机矩阵待 M6-07/#319 | 覆盖现网主流厂商（建议 Top 5 厂商家族、≥90% 端口）；每类动作具备命令模板、回读解析与失败降级 |
| P0 | 802.1X/RADIUS/CoA 与多源身份接入 | 新终端接入 | 协议替身与 G-08 live NAC 适配已 dev-done，现网联调待 M6-07 | 认证、DHCP、交换机、EDR、AD 多源接入；身份覆盖率与归一准确率达标 |
| P0 | 规则 DSL 编译器与模拟器 | 规则灰度 | 编译器/样例回归/影响面已实现；影子模式已内部补齐（`DETECTION_SHADOW_MODE=true`，仅评估落结果/审计不生成处置）；全量脱敏样本抽取/回放已内部补齐（内部端点 `POST /api/v1/rule-samples:extract`，受角色/条数上限/审计约束并对 IP/MAC/邮箱兜底脱敏）；4 周影子试点运行待 M6-08/M6-10 | DSL 编译、样例回归、影响面评估与影子模式可用 |
| P0 | 初始规则库与调优方法 | 检测与误报控制 | 已落地首批 P0 初始规则库（`rules/initial/`）与调优 SOP（`docs/rule-library.md`）；4 周影子运行/误报评审待 M6-08 | 首批 P0 规则完成影子运行与误报评审，不依赖上线后临时补规则 |
| P0 | 处置安全能力 | 违规隔离、误报解封 | dev-done（幂等/补偿/回读/熔断/审批/双人复核/生效窗口/急停/break-glass），目标环境演练待 M6 | 幂等、Saga 补偿、回读校验、熔断、维护窗口与破窗审批全部演练通过 |
| P0 | 区域最小生产栈与 72 小时自治 | 区域断网 | 多区域渲染与本地确定性 72h 自治演练 dev-done；目标 3 区域/真实断网待 M6-02/M6-06 | 区域独立完成采集、检测、处置、告警与审计；72 小时断网演练通过 |
| P0 | 中心-区域版本分发与对账 | 规则灰度、断网恢复 | dev-done（规则/策略/配置灰度、ACK、diff 对账、V18/V22/G-03；空集合 ACK 已补齐） | 版本 ACK、5 分钟对账、冲突队列与人工确认闭环可用 |
| P0 | 联邦查询、脱敏与审批 | 全球治理 | 设备级下钻/脱敏/不落中心/审计 dev-done；审批按 ADR-0015 以权限域+字段白名单+审计受控替代，跨区现场待 M6 | 设备级下钻不落中心；L3 明文不出域；权限域/字段白名单拦截 100%，查询审计 100% |
| P0 | 审计链、WORM 与取证导出 | 审计取证 | dev-done（冷热分层、文件系统 WORM 替身/S3 适配器、根哈希锚定、导出水印/签名/审批、G-17 默认 COMPLIANCE）；真实桶待 M6-07 | 分链校验、根哈希锚定、180 天在线加 3 年归档、导出水印与签名可用 |
| P0 | 迁移、双跑、试点与回滚 | 上线 | 迁移/回滚脚本与手册已有；G-16 回滚门禁与 V9 回滚脚本已补；4 周双跑与 ≤30 分钟回滚纳入 M6-06/M6-10 退出条件 | 试点区域双跑不少于 4 周；回滚脚本与责任人明确；回滚演练不超过 30 分钟 |
| P0 | 合规与数据主权材料 | 全球治理 | 内部 PIA/DPIA/DSR/留存/第三方 DPA 初稿已形成（`docs/compliance-baseline.md`）；正式法律/跨境/测评待 M6-10/D8 外部 | DPIA、跨境评估、数据驻留声明、DSR 流程与保留期配置完成评审 |
| P1 | 告警降噪与运营台 | 日常运营 | dev-done（状态机/聚合/去重/抑制 V36/静默/维护窗口/运营页面/SLO 看板/值班手册），目标 APM 与外部通道待 M6-04 | 告警分级、去重、抑制、SLA 看板与值班手册可用 |
| P1 | 容量压测与 SLO 校准 | 全场景 | 容量模型/短时基线 dev-done；目标 5 万 EPS/10 万 EPS 峰值与 SLO 校准待 M6-05/M6-04 | 单区域 5 万 EPS 验收、10 万 EPS 峰值压测；SLO 看板与告警阈值校准 |
| P2 | AI 模型灰度与漂移回滚 | 智能检测 | dev-done（注册/签名/灰度/回滚/降级/ALERT_ONLY）；上级组回退与漂移定时任务已内部补齐；生产指标待 M6-08 | 不阻塞 R1 上线；按 R3 计划单独验收 |

其中最容易在上线前才暴露的三项是：设备适配矩阵、初始规则库与迁移双跑。这三项依赖现网真实数据与厂商配合，需在开发早期并行启动，不能等代码完成后再补。

### E.3 有条件达到项验证方案

以下阈值均为建议值，需在项目启动时结合业务基线确认。

#### E.3.1 自动阻断：设备支持验证

**验证目标**：证明目标型号能够“下发成功、回读一致、失败可回滚”。

**验证方法**：

1. 选取现网主流厂商型号，建立“型号 × 动作类型 × 协议”能力矩阵，覆盖端口隔离、VLAN 切换、ACL 封禁与临时放行四类动作。
2. 在实验室与试点区域，每型号每动作执行 50 次，并注入 10% 故障：超时、认证失败、配置截断、设备重启与回读不一致。
3. 同设备并发 10 条命令，验证串行化、熔断与幂等。
4. 对不支持自动化的型号，验证是否正确降级为告警与工单。

**建议通过标准**：

- 支持型号动作成功率 ≥99%，处置 P95 ≤5 秒；
- 回读不一致 100% 触发补偿，不出现“假成功”；
- 回滚成功率 ≥99%；
- 不支持型号 100% 正确降级，不阻塞主流程。

**证据与交付物**：能力矩阵、命令模板、回读解析测试、故障注入报告、回滚演练记录。

**不通过处置**：将该型号移出自动阻断清单，只保留告警与工单，不带着“可能失败”扩面。

#### E.3.2 误阻断 ≤0.1%：影子模式与分层灰度

**验证目标**：证明误阻断率在统计上可信地不超过 0.1%。

**验证方法**：

1. 试点区域先运行 4 周影子模式，只判定不阻断，人工复核阻断候选。
2. 按规则、设备类型与业务单元分层抽样；样本量建议不少于 3,000 条阻断候选。若 0 条确认误阻断，按 3/n 规则，95% 置信上限约为 0.1%。
3. 影子通过后按 1% → 5% → 25% → 100% 灰度，每阶段至少 1 周，观察申诉、解封与业务中断。
4. 明确定义误阻断：规则或人工复核确认本不应阻断，且不属于策略有意拦截。

**建议通过标准**：

- 确认误阻断率 ≤0.1%，且 95% 置信上限不超过 0.1%；
- 无 P0 业务中断；
- 申诉闭环不超过 2 个工作日；
- 异常回滚不超过 5 分钟。

**证据与交付物**：标注样本、混淆矩阵、申诉与解封统计、灰度阶段报告。

**不通过处置**：收紧规则、补充白名单、降低自动阻断级别，必要时退回影子模式。

#### E.3.3 身份归一：覆盖率与准确率双验证

**验证目标**：证明 `device_id` 覆盖足够、合并正确、长期稳定。

**验证方法**：

1. 连续 30 天做身份源覆盖审计，统计每台设备可用的独立身份源数量。
2. 抽取 500 台终端做人工真值核对，覆盖有线、无线、服务器、哑终端、随机 MAC、NAT 与 IPv6。
3. 执行 TC-IDN-01~04，重点验证同 MAC 多 IP、IP 复用、账号多设备、证书续期与跨区域迁移。
4. 监控 `device_id` 30 天稳定性与冲突队列积压。

**建议通过标准**：

- ≥95% 终端具备至少 2 个独立身份源；
- 重复设备率 <0.5%，错误合并率 <0.1%；
- `device_id` 30 天稳定率 ≥99%；
- 冲突队列在 2 个工作日内处理完毕。

**证据与交付物**：覆盖报告、人工真值对照表、冲突队列看板、TC-IDN-01~04 执行记录。

**不通过处置**：补充 802.1X 或证书源、调整来源权重与衰减、对低置信设备强制人工确认。

#### E.3.4 全球下钻：时延与数据主权验证

**验证目标**：证明联邦查询“看得见、拿不走、可审计”。

**验证方法**：

1. 搭建 3 区域测试环境，或注入 50/100/200ms RTT 模拟跨域网络。
2. 查询类型覆盖设备详情、告警列表、审计轨迹与聚合报表；结果集覆盖 1、100、1,000 行。
3. 20 个分析员并发查询，并叠加区域离线、超时与部分结果返回。
4. 安全验证：响应、日志与中心缓存中不得出现 L3 明文；未授权权限域/字段白名单必须拒绝（独立审批按 ADR-0015 受控替代）；查询行为 100% 审计。

**建议通过标准**：

- 100 行结果、100ms RTT 下 P95 ≤3 秒；
- 查询错误率 <1%，超时返回明确降级状态；
- L3 明文泄露 0 次；
- 权限域/字段白名单拦截 100%，查询审计 100%（审批偏差见 ADR-0015）；
- 1,000 行以上结果转异步导出，不占用在线查询链路。

**证据与交付物**：性能报告、网络矩阵、TC-SEC-02 与 TC-SEC-05 结果、权限/字段白名单拦截与查询审计日志（ADR-0015）。

**不通过处置**：增加区域预聚合或缓存、改为异步导出，或将大结果集限制在区域本地门户。

### E.4 统一验证原则与 Go/No-Go

**验证原则**：

1. 先影子、后阻断：任何自动处置先观察一个完整业务周期。
2. 分层灰度：按 1% → 5% → 25% → 100% 扩面，每阶段有明确退出条件。
3. 可回放：验证样本、流量、命令与回读结果均可重放。
4. 失败即回滚：不满足阈值不扩面，不带问题上线。
5. 证据留痕：每个有条件项均需报告、签字与回滚预案。

**Go/No-Go 条件**：

- 所有 P0 能力完成标志达成；
- 四个有条件项验证通过，或经风险评审委员会书面接受降级方案；
- 试点区域双跑不少于 4 周，回滚演练不超过 30 分钟；
- P0 缺陷清零，P1 缺陷有明确修复计划；
- 合规与数据主权材料完成评审。

任一 P0 能力未通过，判定为 No-Go；有条件项未通过时，必须降级为人工或告警模式，并重新评审后方可扩面。

---

**文档结束**
