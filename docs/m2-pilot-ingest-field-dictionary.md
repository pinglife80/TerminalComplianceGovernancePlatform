# M2 试点接入字段字典与样例回归

| 项 | 内容 |
|---|---|
| 文档编号 | TCGP-M2-DICT-001 |
| 版本 | V1.2 |
| 状态 | 已发布 |
| 适用基线 | 《终端合规治理平台系统设计方案》V1.4；docs/playbook.md V2.3 |
| 归口人 | 开发者 |
| 作者 | 开发者 |
| 评审人 | 自审 + AI 复核（2026-12-29） |
| 发布日期 | 2026-12-29 |
| 关联文档 | [#191](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/191)、[#180](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/180)、[#179](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/179) |
| 关联 Issue | [#191](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/191)、[#180](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/180)、[#179](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/179) |
| 事实基线 | 文档/代码 `main@6d7b3f6` 历史基线；当前实现状态以 Release v0.13.1（`main@65543db`）与 runbook 为准（历史 2026-12-26 复审整改见 dev-verification-records.md §4.65） |
| 参考规范 | STD-BE-001 §5/§7/§11；STD-API-001 §5/§6；STD-DATA-001 §6/§10；STD-QA-001 §6–§9/§12 |
| 适用模块 | 数据面 `internal/ingest/syslog`、`internal/ingest/httppull`、`internal/normalize`、`internal/pipeline`、`internal/ingest` DLQ |
| 版本说明 | V1.2（2026-12-29 文档全量复审：事实基线与适用基线同步至 Release v0.13.1 / playbook V2.3；V1.1 为 2026-12-26 规划需求复审同步） |
| 状态说明 | M2-04 试点字段字典（仅冻结 Syslog RFC5424 与 HTTP Pull 字段映射；其他协议另见 runbook） |

## 修订记录

| 版本 | 日期 | 修订内容 | 修订人 | 影响范围 |
|---|---|---|---|---|
| V1.1 | 2026-12-26 | STD-DOC-001 元数据与修订记录规范化（不改变技术结论与基线证据） | 开发者 | 文档治理 |
| V1.2 | 2026-12-29 | 文档全量复审：事实基线与适用基线同步至 Release v0.13.1 / playbook V2.3 | 开发者 | 文档治理 |

## 1. 目的与范围

本文件冻结 M2 单区域试点中 Syslog RFC5424 与 HTTP Pull 两种采集入口的字段字典、映射规则、类型转换、失败降级与脱敏样例，作为后续真实试点报文接入、解析失败排查和规则字段使用的共同基线。

本文件仅冻结 M2 试点两种基础入口（Syslog RFC5424 与 HTTP Pull）的字段字典；TLS/mTLS 传输已实现（原 #188 已关闭），生产基线默认关闭明文 Syslog、按环境启用 TLS 6514。M3/M4 已新增 SNMP/DHCP/DNS/RADIUS/TACACS/NetFlow/IPFIX/sFlow/Beats/Fluent/OTLP/Prometheus 等协议插件，其字段与边界见 [runbook.md](runbook.md) 对应章节；不得将本字典外推为其他协议的字段契约。

## 2. 原始事件信封（RawEvent）

| 字段 | 说明 | 来源 |
|---|---|---|
| `event_id` | 幂等事件标识，最大长度约束 128 | HTTP Pull 取记录 `event_id`/`eventId`，否则 `StableEventID(sourceID, payload)`；Syslog 取结构化数据 `event_id`/`eventid`，否则 `StableEventID(sourceID, payload)` |
| `source_id` | 配置的数据源 ID | 采集源配置 |
| `source_type` | `syslog` 或 `http_pull` | 采集入口 |
| `protocol` | `rfc5424-udp`、`rfc5424-tcp` 或 `http` | 采集入口 |
| `received_at` | 接入接收时间（UTC） | 采集入口时钟 |
| `trace_id` | 链路追踪 ID，可缺省 | 采集请求/生成的追踪上下文 |
| `payload` | 原始报文或 JSON 对象/数组/NDJSON 记录 | 采集入口 |
| `metadata` | 可选的源元数据 | 采集源 |

## 3. Syslog RFC5424 字段映射

输入为单条 RFC5424 报文（UDP 单报文、TCP 按行分隔，或 TLS 按行分隔）。TLS/mTLS 传输加密已实现（最低 TLS 1.3，证书通过文件/Secret 注入），配置约束见 [runbook.md](runbook.md) 环境变量表；生产 `region-data-plane.yaml` 基线默认关闭明文 Syslog，按环境显式启用 TLS 6514。

| Syslog 来源 | 标准化归属 | 规则字段可引用 | 说明 |
|---|---|---|---|
| PRI | `facility`、`severity` | 否 | `facility = PRI / 8`，`severity = PRI % 8` |
| VERSION | 不落入规则字段 | 否 | 仅支持版本 `1` |
| TIMESTAMP | `time` | 否 | RFC3339Nano，统一转 UTC；缺省 `-` 回退 `received_at` 并降低完整度；非法时间解析失败 |
| HOSTNAME | `device_candidate_keys` 的 `hostname`/`ip_hostname`；`source` 前缀 | 否 | 归一为小写并去除末尾点；仅主机名键优先级为 0，会话属性 |
| APP-NAME | `source` 后缀；`fields.app_name` | 否 | 与 HOSTNAME 组成 `host/app` 来源 |
| PROCID / MSGID | `fields.proc_id` / `fields.msg_id` | 否 | 空值不写入 |
| STRUCTURED-DATA 参数 | `fields.<name>` 或 `device_candidate_keys` | 视字段字典 | 保留 `structured_data` 结构；`event_id`/`eventid` 只用于事件标识，不进入 `fields` |
| MSG | `fields.message` | 否 | 原始消息文本，受 L3 约束，不进入日志与跨域数据 |
| 布尔型参数 | `device.authorized`、`device.online`、`device.trusted`、`security.edr_installed`、`security.av_installed` | 是 | 可解析为布尔值时转换；解析失败保留原字符串，由规则评估按不匹配/未知处理 |
| 数字型参数 | `event.bytes`、`event.dst_port` | 是 | 可解析为浮点数时转换；解析失败保留原字符串 |

Syslog 结构化数据中的身份别名：

| 归一化字段 | 接受的参数别名（大小写不敏感） | 说明 |
|---|---|---|
| `mac` | `mac`、`macaddress` | 归一化为 `xx:xx:xx:xx:xx:xx`；本地管理位 MAC 转为 `mac_randomized`，优先级 0 |
| `ip` | `ip`、`ipaddress`、`srcip` | IPv4/IPv6 规范字符串；与 hostname 组合 `ip_hostname` |
| `hostname` | `hostname` | 缺省回退 Syslog HOSTNAME |
| `sysname` | `sysname`、`sys_name` | SNMP sysName 候选键 |
| `account` | `account`、`user`、`username` | 账号候选键；是否作为稳定键由身份层依据设备证明决定 |
| `cert_fingerprint` | `cert`、`certfingerprint`、`cert_fingerprint` | 去除分隔符并转小写，优先级 2 |

## 4. HTTP Pull 字段映射

HTTP Pull 支持 JSON 数组、`{records|events|data: []}` 包装、单对象和 NDJSON；单条解析失败不会阻断同批其余记录。

| 输入字段 | 标准化归属 | 是否保留在规则 `fields` | 说明 |
|---|---|---|---|
| `time` / `timestamp` / `ts` / `event_time` | `time` | 否 | 字符串按 RFC3339Nano 解析；整数按 Unix 秒解析并转 UTC；缺失或非法时间为解析失败 |
| `source` / `source_id` / `host` / `hostname` | `source` | 否 | 按顺序取首个非空值并转小写；都缺失时回退 `source_id` |
| `mac` | `device_candidate_keys` | 否 | 归一化 MAC；本地管理位标记 `mac_randomized` |
| `ip` | `device_candidate_keys` | 否 | 需与 hostname 组合为 `ip_hostname` |
| `hostname` | `device_candidate_keys` | 否 | 归一化小写并去除末尾点 |
| `sysname` | `device_candidate_keys` | 否 | 优先级 5 |
| `account` | `device_candidate_keys` | 否 | 优先级 3，身份层决定是否 `user_bound` |
| `cert_fingerprint` | `device_candidate_keys` | 否 | 优先级 2 |
| `fields` 对象 | 合并到顶层 `record` | 是（非保留字段） | 顶层键优先，`fields` 不覆盖已有键 |
| `event_id` / `eventId` | 原始事件标识 | 否 | 最长 128；空白或超长回退稳定哈希 |
| 其他自定义字段 | `fields.<name>` | 是 | 保留在标准化事件中；只有规则字段字典中的字段可被规则 DSL 引用 |

保留字段（不会进入 `fields`）：`time`、`timestamp`、`ts`、`event_time`、`event_id`、`eventid`、`source`、`source_id`、`host`、`hostname`、`mac`、`ip`、`sysname`、`account`、`cert_fingerprint`、`fields`。

> Syslog 结构化参数当前除 `event_id`/`eventid` 外会写入 `fields`。这些字段只在区域受控内存/存储中用于检测，必须按 L3 管理，不得进入日志、导出或跨域数据；不得将“标准化完成”理解为“可对外明文展示”。

## 5. 标准化输出与身份候选键

标准化事件输出字段（`ingest.NormalizedEvent`）：

| 字段 | 说明 |
|---|---|
| `event_id`、`source_id`、`source_type`、`trace_id` | 来自原始事件信封 |
| `time`、`ingest_time` | 事件时间与接入时间，均为 UTC |
| `source` | Syslog 为 `hostname/app`，HTTP Pull 为 `source`；缺失时回退 `source_id` |
| `device_candidate_keys` | 按优先级排序的候选键列表，不包含 `device_id` 本身 |
| `fields` | 业务/规则字段集合 |
| `quality` | `completeness`（时间 0.4、来源 0.2、稳定键 0.4）、`timeliness`（默认 1 小时窗口）、`source_trust`（syslog 0.9、http_pull 0.8）、`score = 0.5×完整度 + 0.3×时效性 + 0.2×来源可信度` |

候选键优先级（`Priority` 越小越优先）：

| 优先级 | `Type` | 来源/说明 |
|---|---|---|
| 1 | `mac` | 全局唯一 MAC（U/L 位为 0） |
| 2 | `cert_fingerprint` | 802.1X/EAP 证书指纹 |
| 3 | `account` | 设备证明后的账号；由身份层标记 `user_bound` |
| 4 | `ip_hostname` | IP + 主机名组合；NAT 后地址只作会话属性 |
| 5 | `sysname` | SNMP sysName |
| 0 | `mac_randomized`、`hostname` | 不稳定会话属性，不参与稳定 `device_id` 派生 |

`device_id` 的 HMAC 派生、密钥与 `*_cipher`/`*_hmac` 规则由身份与 L3 模块负责，不在本字典重复定义。

## 6. 规则字段字典与不支持字段降级

规则 DSL 只接受以下白名单字段（控制面 `RuleField` 与数据面 `fieldDictionary` 保持一致）；未登记字段在规则保存时被拒绝：

| 字段 | 类型 | 字段 | 类型 |
|---|---|---|---|
| `device.type` | string | `event.type` | string |
| `device.authorized` | boolean | `event.bytes` | number |
| `device.online` | boolean | `event.src_ip` | ip |
| `device.trusted` | boolean | `event.dst_ip` | ip |
| `device.ip` | ip | `event.dst_port` | number |
| `device.mac` | mac | `event.timestamp` | datetime |
| `device.mac_oui` | string | `security.edr_installed` | boolean |
| `device.hostname` | string | `security.av_installed` | boolean |
| `device.group` | string | `security.patch_level` | string |
| `device.vendor` | string | `user.name` | string |
| `device.os` | string | | |

降级口径：

- 标准化阶段未知自定义字段保留在 `fields`，不导致接入失败；规则 DSL 不允许引用未登记字段，避免静默拼写错误。
- 已知字段类型转换失败（如 `device.authorized="maybe"`）保留原字符串；规则评估按不满足/未知处理，不伪造为 `true`/`false`。
- 缺失时间或时间非法属于解析失败，进入 DLQ，不以当前时间冒充事件时间。
- 缺少稳定候选键时标准化仍可产出事件（仅 `completeness` 降低，`device_id` 由身份层按对应失败/冲突规则处理），不得用随机/临时标识冒充稳定 `device_id`。

## 7. 失败路径与 DLQ 重放

| 场景 | 结果 | 证据 |
|---|---|---|
| Syslog 时间非法、缺少 PRI/版本、结构化数据非法 | 标准化返回错误 → 管道写入 DLQ，保留原始样本、原因与事件 ID | `TestPilotFixturesRejectMalformedSamplesWithoutLeakingL3`、`TestProcessorPilotFixtures` |
| HTTP Pull 非法 JSON、缺事件时间、非法时间 | 单条失败进入 DLQ，不阻断同批其余记录 | `TestProcessorPilotFixtures`、`normalize` 脏数据单测 |
| DLQ 查询/重放 | 强制租户/区域 scope；按 `event_id` 幂等；重放失败可再次尝试 | `TestPostgresDeadLetterQueryAndIdempotentReplay`、`TestPostgresDeadLetterReplayFailureCanRetry`（需 `TEST_POSTGRES_DSN`） |
| 错误信息/日志 | 不携带 MAC、IP、账号等 L3 明细；DLQ 原始样本按受控 L3/L4 样本管理并受长度上限截断 | 夹具测试断言错误文本不含 L3 值；`STD-DATA-001` §10 |

DLQ 原始样本用于排障与重放，可能包含 L3/L4 内容，必须限制在区域受控范围、按保留策略清理并受审计/权限约束；禁止复制到工单、日志、测试或跨域数据中。

## 8. 脱敏样例回归

夹具目录：`data-plane/internal/normalize/testdata/pilot/`。所有夹具使用合成值：IPv4 仅使用 RFC5737 `192.0.2.0/24`，MAC 仅使用 RFC7042 `00:00:5E:00:53:xx`，主机名/账号为虚构值，不包含真实客户、终端或生产日志。

| 文件 | 类型 | 预期 |
|---|---|---|
| `syslog_success.txt` | Syslog RFC5424 成功（使用 .txt 避开 `*.log` 忽略规则） | 解析出 MAC、IP+hostname 候选键，布尔/数字字段正确转换，`event_id` 不进入规则字段 |
| `httppull_success.json` | HTTP Pull JSON 成功 | 归一出 MAC/证书指纹/账号/IP+hostname 四类候选键，`fields` 合并，保留键不泄漏到规则字段 |
| `syslog_invalid.txt` | Syslog 时间非法 | 标准化失败，错误不含 L3 值，进入 DLQ |
| `httppull_invalid_missing_time.json` | HTTP Pull 缺时间 | 标准化失败，进入 DLQ |
| `httppull_invalid_json.txt` | HTTP Pull 非法 JSON（故意使用 .txt 绕过 JSON 预提交检查） | 标准化失败，进入 DLQ |

回归测试：

- `go test -race ./internal/normalize ./internal/pipeline ./internal/ingest`
- `TestPilotFixturesNormalizeSuccessfully`：成功样例字段/候选键/类型断言；
- `TestPilotFixturesRejectMalformedSamplesWithoutLeakingL3`：失败样例错误与 L3 不泄露断言；
- `TestPilotFixturesUseSyntheticOnly`：夹具地址/ MAC 仅使用保留合成值；
- `TestProcessorPilotFixtures`：样例经管道成功输出或进入 DLQ，并保留原始样本与失败原因。

## 9. 变更与验证

- 新增协议、字段或改变映射/类型/降级口径，必须先更新本文件与相关测试，再修改实现；涉及契约变化的按 `STD-API-001` 评估兼容性。
- 真实试点报文的脱敏样例只能在确认不包含 L2–L4 真实数据后入库，并登记来源/脱敏方式；禁止将生产原始日志直接复制到仓库。
- 每次变更须通过 `go test -race ./internal/normalize ./internal/pipeline ./internal/ingest`、`make verify-strict` 与 `python3 scripts/check_docs.py`。
