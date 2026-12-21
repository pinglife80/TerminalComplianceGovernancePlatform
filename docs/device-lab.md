# D4 设备与实验环境说明

| 项 | 内容 |
|---|---|
| 状态 | 选型已确认；设备未到位；受支持档位与验证口径已定义，真机验证待设备到位 |
| 决策 | D4 选项 B：模拟适配器 + 1 台真实交换机 |
| 厂商与系统 | 华为 VRP |
| 跟踪 Issue | [#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) |
| 更新日期 | 2026-12-21 |

## 1. 设备清单

| 项 | 值 | 状态 |
|---|---|---|
| 设备类型 | 园区接入交换机 | 已确定 |
| 厂商 | 华为 | 已确定 |
| 操作系统 | VRP V200R 系列 | 已确定 |
| 型号 | 待定（候选 S5735 系列） | 待采购确认 |
| 准确固件版本 | 待定（接入时执行 `display version` 记录） | 待确认 |
| 管理协议 | SSHv2（TCP 22）；NETCONF 可选 | 已确定 |
| 管理账号 | 专用只读 + 专用配置账号，权限最小化 | 待配置 |
| 设备角色 | 真机适配器下发/回读验证 | 已确定 |
| 数量 | 1 台 | 已确定 |

## 2. 实验网络

| 项 | 值 | 状态 |
|---|---|---|
| 管理网段 | 待定；建议使用隔离网段 `10.20.60.0/24` | 待确认 |
| 网关与 ACL | 仅允许数据面出口访问交换机 TCP 22，禁止反向访问生产网 | 待确认 |
| 与生产隔离 | 独立 VLAN/实验网，不建立生产路由 | 已确定 |
| 跳板机 | 可选；如使用，仅开放 SSH 转发并记录命令审计 | 待确认 |
| NTP | 指向实验网内部 NTP，时间偏差 ≤ 1 秒 | 待确认 |
| 互联网 | 禁止 | 已确定 |

## 3. 前置条件

1. 实现并合入华为 VRP 适配器（`Apply` / `Readback` / `Rollback`），当前仓库仅有模拟适配器。
2. 适配器参数通过环境变量注入（主机、端口、账号引用），凭证从 KMS/Vault 读取，禁止入库。
3. 开启适配器审计：连接、下发、回读、回滚均写入审计，禁止记录密码与完整配置。
4. 准备控制台/带外访问，确保配置错误时可人工恢复。
5. 确认测试端口无业务流量，避免误阻断。

## 4. 验证用例

| 用例 | 步骤 | 期望 |
|---|---|---|
| TC-D4-01 连接与能力 | SSH 登录，执行 `display version` 与 `display current-configuration interface <port>` | 登录成功，版本与端口状态可解析 |
| TC-D4-02 下发与回读 | 对测试端口执行隔离（`shutdown`），回读运行配置与接口状态 | 配置包含 `shutdown`，接口状态为 DOWN，结果写入审计 |
| TC-D4-03 补偿回滚 | 回读不一致时触发 `Rollback`，执行 `undo shutdown` 并再次回读 | 接口恢复 UP，回滚结果与审计可见 |
| TC-D4-04 幂等与重复下发 | 对同一 `command_id` 重复下发 | 不产生重复配置变更，返回已有执行结果 |
| TC-D4-05 权限不足 | 使用只读账号执行下发命令 | 明确失败、无配置变更、失败原因写入审计 |
| TC-D4-06 超时与分页 | 执行长输出命令并制造命令超时 | 分页被正确处理，超时不误判为成功，审计记录可区分 |
| TC-D4-07 会话中断 | 下发后主动断开 SSH 会话 | 重连后回读真实状态；不一致时触发回滚或告警 |
| TC-D4-08 回滚失败 | 人为使 `undo shutdown` 失败（如权限或端口占用） | 不吞错，告警并记录人工介入，审计可查 |

### 4.1 受支持档位与验证边界

| 项 | 内容 |
|---|---|
| 受支持档位 | 华为 VRP V200R（型号与准确固件接入后确定），仅该档位 |
| 验证内容 | 适配器契约：连接、能力查询、下发、回读、回滚、幂等与审计 |
| 未支持声明 | 其他型号与固件不做兼容性承诺，不因单台验证通过而宣称“厂商全覆盖” |
| 非目标 | 多厂商与固件矩阵、生产网络 ACL/跳板/双机、规模化并发与限流 |

### 4.2 一致性夹具与离线回归

- 将 `display version`、`display current-configuration interface`、`display interface` 的真实输出脱敏后入库到 `data-plane/internal/enforcement/testdata/vrp/`。
- 每个夹具标注型号、固件、采集日期与脱敏方式；新增固件时新增样本目录，不覆盖旧样本。
- 模拟适配器与解析测试以夹具为 golden 输入，CI 离线回放；真机验证只需补采集，不重复依赖硬件。
- 差异清单：记录模拟器与真机在提示符、分页、回显、错误码上的差异，作为适配器接口演进依据。

## 5. 华为 VRP 命令模板

以下命令仅用于隔离实验端口，禁止在生产设备执行。

```text
# 预检
display version
display current-configuration interface GigabitEthernet0/0/1
display interface GigabitEthernet0/0/1

# 隔离（下发）
system-view
interface GigabitEthernet0/0/1
shutdown
return

# 回读
display current-configuration interface GigabitEthernet0/0/1
display interface GigabitEthernet0/0/1

# 回滚
system-view
interface GigabitEthernet0/0/1
undo shutdown
return
```

安全约束：

- 实验阶段不执行 `save`，避免错误配置持久化；生产适配器是否 `save` 需单独评审。
- 禁止执行 `reset saved-configuration`、`reboot`、批量端口操作与 VLAN 删除。
- 端口隔离也可使用 `port-isolate enable group 1`，但需先确认型号支持；默认以 `shutdown` 作为验证动作。
- 每次操作前保存 `display current-configuration` 快照，操作后执行差异比对。

## 6. 证据模板

```text
日期：
操作人：
变更单号：
设备型号 / 固件：
管理地址 / 端口：
command_id：
下发动作：shutdown / undo shutdown
下发前快照：<哈希或附件路径>
下发后回读：<关键行>
回读结论：一致 / 不一致
回滚结果：成功 / 失败
审计事件 ID：
备注：
```

## 7. 验收口径

- 设备清单、实验网段与验证用例已在本文件确认。
- 真机下发与回读证据在设备到位后由 [#86](https://github.com/pinglife80/TerminalComplianceGovernancePlatform/issues/86) 归档；完成前不得宣称真机适配器已验证。
- 模拟适配器的 M1 闭环证据见 `docs/milestone-1-issues.md` 第 6 节。
