// Package enforcement 实现区域侧设备执行器的最小能力：动作模型、模拟设备
// 适配器、回读校验与失败注入。
//
// 对应系统设计 5.7 的适配器 SPI 与设备适配规范 3–6。M1 只提供模拟器，
// 真实厂商命令差异在 M2 补充；M1-14 的执行编排依赖本包完成幂等下发与回读。
package enforcement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/observability"
)

// CommandEventType 是 action.command.v1 事件的 CloudEvents type。
const CommandEventType = "tcgp.action.command.v1"

// ActionType 与 contracts/proto/tcgp/enforcement/v1/enforcement.proto 的
// ActionType 及 action.command.v1 的 action_type 枚举保持一致。
type ActionType string

const (
	ActionBlock       ActionType = "BLOCK"
	ActionQuarantine  ActionType = "QUARANTINE"
	ActionVLANMove    ActionType = "VLAN_MOVE"
	ActionPortIsolate ActionType = "PORT_ISOLATE"
	ActionRateLimit   ActionType = "RATE_LIMIT"
)

// SupportedActionTypes 是适配器支持的动作集合，顺序与契约枚举一致。
var SupportedActionTypes = []ActionType{
	ActionBlock,
	ActionQuarantine,
	ActionVLANMove,
	ActionPortIsolate,
	ActionRateLimit,
}

// Supported 判断动作是否在契约枚举内。
func (t ActionType) Supported() bool {
	for _, supported := range SupportedActionTypes {
		if t == supported {
			return true
		}
	}
	return false
}

// Action 对应 action.command.v1 的 data 字段。
// DeviceIDHash 必须是租户 + 区域派生的 HMAC 摘要，禁止携带明文 MAC/IP。
type Action struct {
	CommandID    string `json:"command_id"`
	TenantID     string `json:"tenant_id"`
	RegionID     string `json:"region_id"`
	DeviceIDHash string `json:"device_id_hash"`
	// DeviceIDHashPrevious 仅在 HMAC 盐轮换双写窗口内由检测结果传入，内部持久化到过渡列，不进入对外事件契约。
	DeviceIDHashPrevious string     `json:"-"`
	ActionType           ActionType `json:"action_type"`
	Target               string     `json:"target"`
	RuleVersion          string     `json:"rule_version"`
	// RuleID 仅用于区域内部处置持久化与报表规则维度聚合，不进入 action.command.v1 对外事件契约。
	RuleID string `json:"-"`
	// DeviceGroup 仅用于区域内部 FR-GOV-01 设备组数据域归属，不进入 action.command.v1 对外事件契约。
	DeviceGroup    string    `json:"-"`
	RequestedAt    time.Time `json:"requested_at"`
	IdempotencyKey string    `json:"idempotency_key"`
	TraceID        string    `json:"trace_id,omitempty"`
}

// CommandEvent 是 action.command.v1 的 CloudEvents 信封。
type CommandEvent struct {
	SpecVersion     string    `json:"specversion"`
	ID              string    `json:"id"`
	Source          string    `json:"source"`
	Type            string    `json:"type"`
	Time            time.Time `json:"time"`
	Subject         string    `json:"subject,omitempty"`
	TraceParent     string    `json:"traceparent,omitempty"`
	DataContentType string    `json:"datacontenttype,omitempty"`
	Data            Action    `json:"data"`
}

// NewCommandEvent 将处置动作包装为 action.command.v1 事件。
func NewCommandEvent(action Action, traceParent string) CommandEvent {
	if traceParent == "" && action.TraceID != "" {
		traceParent = observability.TraceParent(action.TraceID)
	}
	return CommandEvent{
		SpecVersion:     "1.0",
		ID:              action.CommandID,
		Source:          "region/" + action.RegionID + "/enforcement",
		Type:            CommandEventType,
		Time:            action.RequestedAt,
		Subject:         action.CommandID,
		TraceParent:     traceParent,
		DataContentType: "application/json",
		Data:            action,
	}
}

// CommandID 按契约公式 hash(device_id_hash + action_type + target + rule_version)
// 生成确定性指令 ID，使重复下发可被设备执行器与编排层共同去重。
func CommandID(deviceIDHash string, actionType ActionType, target, ruleVersion string) string {
	digest := sha256.Sum256([]byte(strings.Join(
		[]string{deviceIDHash, string(actionType), target, ruleVersion}, "\x00")))
	return "cmd-" + hex.EncodeToString(digest[:16])
}

// ErrInvalidAction 表示动作缺少必填字段或参数组合非法。
var ErrInvalidAction = errors.New("device: invalid action")

// Validate 校验动作必填字段；动作类型是否受支持由 Supported 单独判断，
// 以便适配器返回 UNSUPPORTED 而不是 FAILED。
func (a Action) Validate() error {
	switch {
	case a.TenantID == "":
		return actionError("tenant_id is required")
	case a.RegionID == "":
		return actionError("region_id is required")
	case a.DeviceIDHash == "":
		return actionError("device_id_hash is required")
	case a.RuleVersion == "":
		return actionError("rule_version is required")
	case a.CommandID == "":
		return actionError("command_id is required")
	}
	return nil
}

func actionError(message string) error {
	return errors.Join(ErrInvalidAction, errors.New(message))
}

// DeviceCapability 描述设备支持的动作与回读能力。
type DeviceCapability struct {
	ActionTypes []ActionType `json:"action_types"`
	Readback    bool         `json:"readback"`
}

// NormalizeAction 补齐 command_id、requested_at 与幂等键。
// 编排层与适配器共同使用该函数，保证同一动作重复提交得到同一指令。
func NormalizeAction(action Action, now time.Time) Action {
	if action.CommandID == "" {
		action.CommandID = CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	}
	if action.RequestedAt.IsZero() {
		action.RequestedAt = now
	}
	if action.IdempotencyKey == "" {
		action.IdempotencyKey = action.CommandID
	}
	return action
}

// Adapter 是设备执行器 SPI 的最小集合；模拟器与 M2 真实适配器共同实现。
type Adapter interface {
	Capability(deviceIDHash string) DeviceCapability
	Apply(ctx context.Context, action Action) (ExecutionResult, error)
	Readback(ctx context.Context, deviceIDHash string) ([]ACLEntry, error)
	// Rollback 按快照恢复设备状态；snapshot 为 nil 时按动作逆操作回滚。
	// 回滚必须幂等，重复调用不得产生额外副作用。
	Rollback(ctx context.Context, action Action, snapshot []ACLEntry) error
}

func copyActionTypes(types []ActionType) []ActionType {
	return append([]ActionType(nil), types...)
}
