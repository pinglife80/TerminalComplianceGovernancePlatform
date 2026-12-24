package admission

import (
	"context"
	"errors"

	"github.com/tcgp/data-plane/internal/enforcement"
)

// Adapter 将准入联动服务接入既有处置编排 Adapter SPI；
// 审批、生效窗口、幂等、重试与补偿仍由 enforcement.Orchestrator 统一约束。
type Adapter struct {
	service *Service
}

var _ enforcement.Adapter = (*Adapter)(nil)

// NewAdapter 创建准入联动设备适配器。
func NewAdapter(service *Service) *Adapter {
	return &Adapter{service: service}
}

// Capability 声明准入联动支持的动作与回读能力。
func (a *Adapter) Capability(string) enforcement.DeviceCapability {
	return enforcement.DeviceCapability{
		ActionTypes: []enforcement.ActionType{
			enforcement.ActionBlock,
			enforcement.ActionQuarantine,
			enforcement.ActionVLANMove,
			enforcement.ActionPortIsolate,
		},
		Readback: true,
	}
}

// Apply 将处置动作映射为准入联动（RADIUS CoA、DHCP 强制与 802.1X/MAB/Portal 会话）。
func (a *Adapter) Apply(
	ctx context.Context, action enforcement.Action,
) (enforcement.ExecutionResult, error) {
	if a == nil || a.service == nil {
		return enforcement.ExecutionResult{}, errors.New("admission: adapter is not initialized")
	}
	return a.service.Apply(ctx, action)
}

// Readback 回读当前隔离 VLAN/阻断/端口隔离状态。
func (a *Adapter) Readback(
	ctx context.Context, deviceIDHash string,
) ([]enforcement.ACLEntry, error) {
	if a == nil || a.service == nil {
		return nil, errors.New("admission: adapter is not initialized")
	}
	return a.service.Readback(ctx, deviceIDHash)
}

// Rollback 按快照恢复准入状态（授权 VLAN 与 DHCP 策略）。
func (a *Adapter) Rollback(
	ctx context.Context, action enforcement.Action, snapshot []enforcement.ACLEntry,
) error {
	if a == nil || a.service == nil {
		return errors.New("admission: adapter is not initialized")
	}
	return a.service.Rollback(ctx, action, snapshot)
}
