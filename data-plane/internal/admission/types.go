// Package admission 实现区域侧准入联动开发态能力：802.1X/MAB/Portal 接入事件、
// RADIUS CoA（RFC 5176）与会话 VLAN 变更/断开、DHCP 强制（阻断/恢复与 FORCERENEW）
// 以及隔离 VLAN 与恢复路径的回读校验（M3-06、FR-ENF-06、系统设计 §6.5）。
package admission

import (
	"context"
	"errors"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// AccessMethod 是终端准入认证方式。
type AccessMethod string

const (
	MethodDot1X   AccessMethod = "DOT1X"
	MethodMAB     AccessMethod = "MAB"
	MethodPortal  AccessMethod = "PORTAL"
	methodUnknown AccessMethod = "UNKNOWN"
)

// Valid 判断认证方式是否受支持。
func (m AccessMethod) Valid() bool {
	switch m {
	case MethodDot1X, MethodMAB, MethodPortal:
		return true
	default:
		return false
	}
}

// SessionState 是准入会话状态。
type SessionState string

const (
	StateAuthorized   SessionState = "AUTHORIZED"
	StatePending      SessionState = "PENDING"
	StateQuarantined  SessionState = "QUARANTINED"
	StateRejected     SessionState = "REJECTED"
	StateDisconnected SessionState = "DISCONNECTED"
	StateUnknown      SessionState = "UNKNOWN"
)

// Scope 是准入会话与审计的租户/区域作用域。
type Scope struct {
	TenantID string `json:"tenantId"`
	RegionID string `json:"regionId"`
}

// Session 是一次准入认证会话；仅保存 HMAC 设备摘要与会话标识，不保存 MAC/IP/主机名等 L3 明文。
type Session struct {
	SessionID    string       `json:"sessionId"`
	TenantID     string       `json:"tenantId"`
	RegionID     string       `json:"regionId"`
	DeviceIDHash string       `json:"deviceIdHash"`
	Method       AccessMethod `json:"method"`
	NASID        string       `json:"nasId"`
	State        SessionState `json:"state"`
	VLAN         string       `json:"vlan"`
	UpdatedAt    time.Time    `json:"updatedAt"`
	Revision     int          `json:"revision"`
}

// DHCPLeaseView 是 DHCP 强制状态回读。
type DHCPLeaseView struct {
	State      string     `json:"state"`
	Blocked    bool       `json:"blocked"`
	Address    string     `json:"address"`
	LeaseUntil *time.Time `json:"leaseUntil"`
}

// SessionView 是合并准入会话、DHCP 租约与回读结果的对外视图。
type SessionView struct {
	TenantID         string        `json:"tenantId"`
	RegionID         string        `json:"regionId"`
	DeviceIDHash     string        `json:"deviceIdHash"`
	SessionID        string        `json:"sessionId"`
	Method           AccessMethod  `json:"method"`
	NASID            string        `json:"nasId"`
	State            SessionState  `json:"state"`
	VLAN             string        `json:"vlan"`
	DHCPLease        DHCPLeaseView `json:"dhcpLease"`
	ReadbackVerified bool          `json:"readbackVerified"`
	ReadbackAt       time.Time     `json:"readbackAt"`
	UpdatedAt        time.Time     `json:"updatedAt"`
	Revision         int           `json:"revision"`
}

// EventRequest 是 NAC 上报的 802.1X/MAB/Portal 准入事件。
type EventRequest struct {
	EventID      string       `json:"eventId"`
	Method       AccessMethod `json:"method"`
	DeviceIDHash string       `json:"deviceIdHash"`
	NASID        string       `json:"nasId"`
}

// EventResult 是准入事件处理结果。
type EventResult struct {
	Accepted   bool        `json:"accepted"`
	Replayed   bool        `json:"replayed"`
	Reason     string      `json:"reason"`
	Session    SessionView `json:"session"`
	OccurredAt time.Time   `json:"occurredAt"`
}

// RestoreResult 是准入恢复路径执行结果。
type RestoreResult struct {
	Restored bool        `json:"restored"`
	Changed  bool        `json:"changed"`
	Reason   string      `json:"reason"`
	Session  SessionView `json:"session"`
	At       time.Time   `json:"at"`
}

// RadiusCoAStatus 是 RADIUS CoA/Disconnect 协议栈统计（不含地址与共享密钥）。
type RadiusCoAStatus struct {
	Requests uint64 `json:"requests"`
	Acks     uint64 `json:"acks"`
	Naks     uint64 `json:"naks"`
	Failures uint64 `json:"failures"`
}

// DHCPStatus 是 DHCP 强制协议栈统计。
type DHCPStatus struct {
	Leases      int    `json:"leases"`
	Blocked     int    `json:"blocked"`
	ForceRenews uint64 `json:"forceRenews"`
	Naks        uint64 `json:"naks"`
}

// Status 是准入联动运行状态。
type Status struct {
	Enabled        bool            `json:"enabled"`
	Mode           string          `json:"mode"`
	TenantID       string          `json:"tenantId"`
	RegionID       string          `json:"regionId"`
	AuthorizedVLAN string          `json:"authorizedVlan"`
	QuarantineVLAN string          `json:"quarantineVlan"`
	ActiveSessions int             `json:"activeSessions"`
	RadiusCoA      RadiusCoAStatus `json:"radiusCoa"`
	DHCP           DHCPStatus      `json:"dhcp"`
}

// Alert 是准入失败、补偿失败与恢复失败告警。
type Alert struct {
	Code         string
	Severity     string
	TenantID     string
	RegionID     string
	DeviceIDHash string
	Message      string
	At           time.Time
}

// AlertSink 是准入告警出口；生产由 alerting.Service 适配。
type AlertSink interface {
	Raise(context.Context, Alert) error
}

// AuditAppender 是区域审计链追加接口，生产由 regionaudit.Writer 实现。
type AuditAppender interface {
	Append(context.Context, regionaudit.Entry) error
}

var (
	// ErrNotFound 表示租户/区域数据域内不存在该准入会话。
	ErrNotFound = errors.New("admission: session not found")
	// ErrForbidden 表示请求作用域与数据面配置或角色不匹配。
	ErrForbidden = errors.New("admission: forbidden")
	// ErrInvalid 表示准入请求字段非法。
	ErrInvalid = errors.New("admission: invalid input")
)

// DesiredState 使用 enforcement 的统一期望状态与动作模型，保证准入联动不改变动作语义。
func desiredState(action enforcement.Action) ([]enforcement.ACLEntry, error) {
	return enforcement.DesiredState(action)
}
