package enforcement

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	vrpOperationConnect  = "CONNECT"
	vrpOperationApply    = "APPLY"
	vrpOperationReadback = "READBACK"
	vrpOperationRollback = "ROLLBACK"
	vrpOperationProbe    = "PROBE"

	// vrpActionShutdown 是 ACLEntry.Action 中表示端口管理关闭的取值。
	vrpActionShutdown = "SHUTDOWN"
	// vrpMessageLimit 限制审计与执行结果中的错误消息长度，避免整段配置外泄。
	vrpMessageLimit = 200
)

// VRPConfig 是华为 VRP 适配器的连接与目标配置。
// 仅支持密钥认证；不包含任何密码字段。
type VRPConfig struct {
	DeviceIDHash       string        `json:"device_id_hash"`
	Address            string        `json:"address"`
	Port               int           `json:"port"`
	Username           string        `json:"username"`
	PrivateKeyPath     string        `json:"private_key_path"`
	KnownHostsPath     string        `json:"known_hosts_path,omitempty"`
	HostKeyFingerprint string        `json:"host_key_fingerprint,omitempty"`
	Interfaces         []string      `json:"interfaces"`
	ConnectTimeout     time.Duration `json:"connect_timeout"`
	CommandTimeout     time.Duration `json:"command_timeout"`
}

// Validate 校验必填字段与主机密钥校验方式；known_hosts 与 SHA256 指纹至少提供一种。
func (c VRPConfig) Validate() error {
	switch {
	case strings.TrimSpace(c.DeviceIDHash) == "":
		return errors.New("vrp config: device_id_hash is required")
	case strings.TrimSpace(c.Address) == "":
		return errors.New("vrp config: address is required")
	case strings.TrimSpace(c.Username) == "":
		return errors.New("vrp config: username is required")
	case strings.TrimSpace(c.PrivateKeyPath) == "":
		return errors.New("vrp config: private_key_path is required")
	case len(c.Interfaces) == 0:
		return errors.New("vrp config: at least one interface is required")
	case strings.TrimSpace(c.KnownHostsPath) == "" && strings.TrimSpace(c.HostKeyFingerprint) == "":
		return errors.New("vrp config: known_hosts_path or host_key_fingerprint is required")
	}
	for _, iface := range c.Interfaces {
		if strings.TrimSpace(iface) == "" {
			return errors.New("vrp config: interface name must not be empty")
		}
	}
	return nil
}

func (c VRPConfig) normalized() VRPConfig {
	c.DeviceIDHash = strings.TrimSpace(c.DeviceIDHash)
	c.Address = strings.TrimSpace(c.Address)
	c.Username = strings.TrimSpace(c.Username)
	c.PrivateKeyPath = strings.TrimSpace(c.PrivateKeyPath)
	c.KnownHostsPath = strings.TrimSpace(c.KnownHostsPath)
	c.HostKeyFingerprint = strings.TrimSpace(c.HostKeyFingerprint)
	if c.Port == 0 {
		c.Port = 22
	}
	if c.ConnectTimeout <= 0 {
		c.ConnectTimeout = 10 * time.Second
	}
	if c.CommandTimeout <= 0 {
		c.CommandTimeout = 30 * time.Second
	}
	interfaces := make([]string, 0, len(c.Interfaces))
	seen := make(map[string]bool, len(c.Interfaces))
	for _, iface := range c.Interfaces {
		iface = strings.TrimSpace(iface)
		if iface == "" || seen[iface] {
			continue
		}
		seen[iface] = true
		interfaces = append(interfaces, iface)
	}
	c.Interfaces = interfaces
	return c
}

// VRPConfigFromEnv 从 TCGP_VRP_* 环境变量读取配置；凭证只允许私钥路径。
func VRPConfigFromEnv() VRPConfig {
	return VRPConfig{
		DeviceIDHash:       os.Getenv("TCGP_VRP_DEVICE_ID_HASH"),
		Address:            os.Getenv("TCGP_VRP_ADDRESS"),
		Port:               envInt("TCGP_VRP_PORT", 22),
		Username:           os.Getenv("TCGP_VRP_USERNAME"),
		PrivateKeyPath:     os.Getenv("TCGP_VRP_PRIVATE_KEY_PATH"),
		KnownHostsPath:     os.Getenv("TCGP_VRP_KNOWN_HOSTS_PATH"),
		HostKeyFingerprint: os.Getenv("TCGP_VRP_HOST_KEY_FINGERPRINT"),
		Interfaces:         splitEnvList(os.Getenv("TCGP_VRP_INTERFACES")),
		ConnectTimeout:     envDuration("TCGP_VRP_CONNECT_TIMEOUT", 10*time.Second),
		CommandTimeout:     envDuration("TCGP_VRP_COMMAND_TIMEOUT", 30*time.Second),
	}
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envDuration(key string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func splitEnvList(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

// VRPAuditEvent 记录一次连接、下发、回读、回滚或探测。
type VRPAuditEvent struct {
	Operation    string     `json:"operation"`
	DeviceIDHash string     `json:"device_id_hash"`
	CommandID    string     `json:"command_id,omitempty"`
	ActionType   ActionType `json:"action_type,omitempty"`
	Target       string     `json:"target,omitempty"`
	Status       string     `json:"status"`
	ErrorKind    ErrorKind  `json:"error_kind,omitempty"`
	Changed      bool       `json:"changed"`
	Entries      []ACLEntry `json:"entries,omitempty"`
	OccurredAt   time.Time  `json:"occurred_at"`
	Detail       string     `json:"detail,omitempty"`
}

// VRPAuditSink 接收适配器审计事件；实现方需自行保证并发安全。
type VRPAuditSink interface {
	Record(VRPAuditEvent)
}

// VRPAuditSinkFunc 将函数适配为 VRPAuditSink。
type VRPAuditSinkFunc func(VRPAuditEvent)

// Record 实现 VRPAuditSink。
func (f VRPAuditSinkFunc) Record(event VRPAuditEvent) {
	f(event)
}

type noopVRPAuditSink struct{}

func (noopVRPAuditSink) Record(VRPAuditEvent) {}

// VRPOption 覆盖 VRP 适配器默认依赖。
type VRPOption func(*VRPAdapter)

// WithVRPTransportFactory 注入传输工厂，测试可替换为 fake。
func WithVRPTransportFactory(factory VRPTransportFactory) VRPOption {
	return func(adapter *VRPAdapter) {
		if factory != nil {
			adapter.factory = factory
		}
	}
}

// WithVRPAuditSink 注入审计接收器。
func WithVRPAuditSink(sink VRPAuditSink) VRPOption {
	return func(adapter *VRPAdapter) {
		if sink != nil {
			adapter.audit = sink
		}
	}
}

// WithVRPClock 注入时钟，便于测试确定性时间。
func WithVRPClock(now func() time.Time) VRPOption {
	return func(adapter *VRPAdapter) {
		if now != nil {
			adapter.now = now
		}
	}
}

// VRPAdapter 是华为 VRP 的真实设备适配器，仅支持 PORT_ISOLATE（shutdown）。
// 每次操作新建 SSH 连接，天然满足会话中断后重连回读的要求。
type VRPAdapter struct {
	config  VRPConfig
	factory VRPTransportFactory
	audit   VRPAuditSink
	now     func() time.Time

	mu      sync.Mutex
	applied map[string]ExecutionResult
}

var _ Adapter = (*VRPAdapter)(nil)

// NewVRPAdapter 校验配置并创建适配器；默认使用 SSH 传输与 no-op 审计。
func NewVRPAdapter(config VRPConfig, options ...VRPOption) (*VRPAdapter, error) {
	config = config.normalized()
	if err := config.Validate(); err != nil {
		return nil, err
	}
	adapter := &VRPAdapter{
		config:  config,
		factory: NewVRPSSHTransport,
		audit:   noopVRPAuditSink{},
		now:     time.Now,
		applied: make(map[string]ExecutionResult),
	}
	for _, option := range options {
		option(adapter)
	}
	if adapter.factory == nil {
		adapter.factory = NewVRPSSHTransport
	}
	if adapter.audit == nil {
		adapter.audit = noopVRPAuditSink{}
	}
	return adapter, nil
}

// Capability 返回该适配器支持的动作与回读能力。
func (a *VRPAdapter) Capability(deviceIDHash string) DeviceCapability {
	return DeviceCapability{
		ActionTypes: []ActionType{ActionPortIsolate},
		Readback:    true,
	}
}

// Apply 对目标接口执行 shutdown，并在下发后回读确认。
func (a *VRPAdapter) Apply(ctx context.Context, action Action) (ExecutionResult, error) {
	action = NormalizeAction(action, a.now())
	result := a.newResult(action)
	if err := a.validateAction(action); err != nil {
		result.Message = truncateMessage(err.Error())
		return result, err
	}
	if action.ActionType != ActionPortIsolate {
		result.Status = StatusUnsupported
		result.ErrorKind = ErrorKindUnsupported
		result.Message = "action type is not supported by the VRP adapter"
		return result, fmt.Errorf("%w: %s", ErrUnsupported, action.ActionType)
	}
	target := strings.TrimSpace(action.Target)
	if !a.hasInterface(target) {
		err := actionError("target interface is not configured")
		result.Message = err.Error()
		return result, err
	}

	a.mu.Lock()
	cached, ok := a.applied[action.CommandID]
	a.mu.Unlock()
	if ok {
		cached.Changed = false
		return cached, nil
	}

	transport, err := a.open(ctx)
	if err != nil {
		result.ErrorKind = KindOf(err)
		result.Message = truncateMessage(err.Error())
		return result, err
	}
	defer transport.Close()

	shutdown, err := a.readShutdown(ctx, transport, target)
	if err != nil {
		return a.failed(result, err, vrpOperationApply, action)
	}
	if shutdown {
		result.Status = StatusSuccess
		result.ErrorKind = ErrorKindNone
		result.Message = "interface already shut down"
		result.Changed = false
		result.AppliedAt = a.now()
		a.cache(result)
		a.emitApplyResult(result, action)
		return result, nil
	}

	if err := a.setShutdown(ctx, transport, target, true); err != nil {
		return a.failed(result, err, vrpOperationApply, action)
	}
	shutdown, err = a.readShutdown(ctx, transport, target)
	if err != nil {
		return a.failed(result, err, vrpOperationApply, action)
	}
	if !shutdown {
		return a.failed(result, fmt.Errorf("%w: shutdown not observed in readback", ErrCommandRejected),
			vrpOperationApply, action)
	}

	result.Status = StatusSuccess
	result.ErrorKind = ErrorKindNone
	result.Changed = true
	result.AppliedAt = a.now()
	a.cache(result)
	a.emitApplyResult(result, action)
	return result, nil
}

// Readback 遍历配置接口，返回当前处于 shutdown 的端口。
func (a *VRPAdapter) Readback(ctx context.Context, deviceIDHash string) ([]ACLEntry, error) {
	if deviceIDHash != a.config.DeviceIDHash {
		return nil, actionError("device_id_hash does not match adapter configuration")
	}
	transport, err := a.open(ctx)
	if err != nil {
		return nil, err
	}
	defer transport.Close()

	entries := make([]ACLEntry, 0, len(a.config.Interfaces))
	for _, iface := range a.config.Interfaces {
		shutdown, err := a.readShutdown(ctx, transport, iface)
		if err != nil {
			a.emit(VRPAuditEvent{
				Operation:    vrpOperationReadback,
				DeviceIDHash: a.config.DeviceIDHash,
				Status:       string(StatusFailed),
				ErrorKind:    KindOf(err),
				OccurredAt:   a.now(),
				Detail:       truncateMessage(err.Error()),
			})
			return nil, err
		}
		if shutdown {
			entries = append(entries, ACLEntry{Action: vrpActionShutdown, Value: iface})
		}
	}
	a.emit(VRPAuditEvent{
		Operation:    vrpOperationReadback,
		DeviceIDHash: a.config.DeviceIDHash,
		Status:       string(StatusSuccess),
		ErrorKind:    ErrorKindNone,
		Entries:      append([]ACLEntry(nil), entries...),
		OccurredAt:   a.now(),
	})
	return entries, nil
}

// Rollback 按快照恢复目标接口：快照包含该端口 SHUTDOWN 则保持关闭，否则 undo shutdown。
func (a *VRPAdapter) Rollback(ctx context.Context, action Action, snapshot []ACLEntry) error {
	action = NormalizeAction(action, a.now())
	if err := a.validateAction(action); err != nil {
		return err
	}
	if action.ActionType != ActionPortIsolate {
		return fmt.Errorf("%w: %s", ErrUnsupported, action.ActionType)
	}
	target := strings.TrimSpace(action.Target)
	if !a.hasInterface(target) {
		return actionError("target interface is not configured")
	}
	wantShutdown := false
	for _, entry := range snapshot {
		if entry.Action == vrpActionShutdown && entry.Value == target {
			wantShutdown = true
			break
		}
	}

	transport, err := a.open(ctx)
	if err != nil {
		return err
	}
	defer transport.Close()

	current, err := a.readShutdown(ctx, transport, target)
	if err != nil {
		a.emitRollback(action, false, err)
		return err
	}
	if current == wantShutdown {
		a.deleteCache(action.CommandID)
		a.emitRollback(action, false, nil)
		return nil
	}

	if err := a.setShutdown(ctx, transport, target, wantShutdown); err != nil {
		a.emitRollback(action, false, err)
		return err
	}
	confirmed, err := a.readShutdown(ctx, transport, target)
	if err != nil {
		a.emitRollback(action, false, err)
		return err
	}
	if confirmed != wantShutdown {
		err := fmt.Errorf("%w: rollback not observed in readback", ErrCommandRejected)
		a.emitRollback(action, false, err)
		return err
	}
	a.deleteCache(action.CommandID)
	a.emitRollback(action, true, nil)
	return nil
}

// VRPInterfaceProbe 是单个接口的探测结果。
type VRPInterfaceProbe struct {
	Name    string `json:"name"`
	AdminUp bool   `json:"admin_up"`
	State   string `json:"state"`
}

// VRPProbeResult 是 TC-D4-01 的连接与能力探测结果。
type VRPProbeResult struct {
	Version    VRPVersion          `json:"version"`
	Interfaces []VRPInterfaceProbe `json:"interfaces"`
}

// Probe 采集版本、接口配置与接口状态。
func (a *VRPAdapter) Probe(ctx context.Context) (VRPProbeResult, error) {
	transport, err := a.open(ctx)
	if err != nil {
		return VRPProbeResult{}, err
	}
	defer transport.Close()

	versionOutput, err := a.run(ctx, transport, "display version")
	if err != nil {
		a.emitProbe(err)
		return VRPProbeResult{}, err
	}
	version, err := ParseVRPVersion(versionOutput)
	if err != nil {
		a.emitProbe(err)
		return VRPProbeResult{}, err
	}
	result := VRPProbeResult{Version: version, Interfaces: make([]VRPInterfaceProbe, 0, len(a.config.Interfaces))}
	for _, iface := range a.config.Interfaces {
		configOutput, err := a.run(ctx, transport, "display current-configuration interface "+iface)
		if err != nil {
			a.emitProbe(err)
			return VRPProbeResult{}, err
		}
		config, err := ParseVRPInterfaceConfig(configOutput)
		if err != nil {
			a.emitProbe(err)
			return VRPProbeResult{}, err
		}
		statusOutput, err := a.run(ctx, transport, "display interface "+iface)
		if err != nil {
			a.emitProbe(err)
			return VRPProbeResult{}, err
		}
		status, err := ParseVRPInterfaceStatus(statusOutput)
		if err != nil {
			a.emitProbe(err)
			return VRPProbeResult{}, err
		}
		result.Interfaces = append(result.Interfaces, VRPInterfaceProbe{
			Name:    iface,
			AdminUp: !config.Shutdown,
			State:   status.State,
		})
	}
	a.emit(VRPAuditEvent{
		Operation:    vrpOperationProbe,
		DeviceIDHash: a.config.DeviceIDHash,
		Status:       string(StatusSuccess),
		ErrorKind:    ErrorKindNone,
		OccurredAt:   a.now(),
	})
	return result, nil
}

func (a *VRPAdapter) newResult(action Action) ExecutionResult {
	return ExecutionResult{
		CommandID:    action.CommandID,
		DeviceIDHash: action.DeviceIDHash,
		ActionType:   action.ActionType,
		Status:       StatusFailed,
		ErrorKind:    ErrorKindInvalid,
		AppliedAt:    a.now(),
	}
}

func (a *VRPAdapter) validateAction(action Action) error {
	if err := action.Validate(); err != nil {
		return err
	}
	if action.DeviceIDHash != a.config.DeviceIDHash {
		return actionError("device_id_hash does not match adapter configuration")
	}
	return nil
}

func (a *VRPAdapter) hasInterface(target string) bool {
	for _, iface := range a.config.Interfaces {
		if iface == target {
			return true
		}
	}
	return false
}

func (a *VRPAdapter) open(ctx context.Context) (VRPTransport, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrConnectTimeout, err)
	}
	transport, err := a.factory(a.config)
	event := VRPAuditEvent{
		Operation:    vrpOperationConnect,
		DeviceIDHash: a.config.DeviceIDHash,
		Status:       string(StatusSuccess),
		ErrorKind:    ErrorKindNone,
		OccurredAt:   a.now(),
	}
	if err != nil {
		event.Status = string(StatusFailed)
		event.ErrorKind = KindOf(err)
		event.Detail = truncateMessage(err.Error())
		a.emit(event)
		return nil, err
	}
	a.emit(event)
	return transport, nil
}

func (a *VRPAdapter) run(ctx context.Context, transport VRPTransport, command string) (string, error) {
	output, err := transport.Run(ctx, command)
	if err != nil {
		return output, err
	}
	if marker := vrpCommandError(output); marker != "" {
		return output, fmt.Errorf("%w: %s", ErrCommandRejected, marker)
	}
	return output, nil
}

func (a *VRPAdapter) readShutdown(ctx context.Context, transport VRPTransport, iface string) (bool, error) {
	output, err := a.run(ctx, transport, "display current-configuration interface "+iface)
	if err != nil {
		return false, err
	}
	config, err := ParseVRPInterfaceConfig(output)
	if err != nil {
		return false, err
	}
	return config.Shutdown, nil
}

func (a *VRPAdapter) setShutdown(ctx context.Context, transport VRPTransport, iface string, shutdown bool) error {
	commands := []string{"system-view", "interface " + iface}
	if shutdown {
		commands = append(commands, "shutdown")
	} else {
		commands = append(commands, "undo shutdown")
	}
	commands = append(commands, "return")
	for _, command := range commands {
		if _, err := a.run(ctx, transport, command); err != nil {
			return err
		}
	}
	return nil
}

func (a *VRPAdapter) failed(result ExecutionResult, cause error, operation string, action Action) (ExecutionResult, error) {
	result.Status = StatusFailed
	result.ErrorKind = KindOf(cause)
	result.Message = truncateMessage(cause.Error())
	result.Changed = false
	result.AppliedAt = a.now()
	a.emit(VRPAuditEvent{
		Operation:    operation,
		DeviceIDHash: a.config.DeviceIDHash,
		CommandID:    action.CommandID,
		ActionType:   action.ActionType,
		Target:       action.Target,
		Status:       string(StatusFailed),
		ErrorKind:    result.ErrorKind,
		OccurredAt:   a.now(),
		Detail:       result.Message,
	})
	return result, cause
}

func (a *VRPAdapter) cache(result ExecutionResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.applied[result.CommandID] = result
}

func (a *VRPAdapter) deleteCache(commandID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.applied, commandID)
}

func (a *VRPAdapter) emit(event VRPAuditEvent) {
	if a.audit != nil {
		a.audit.Record(event)
	}
}

func (a *VRPAdapter) emitApplyResult(result ExecutionResult, action Action) {
	a.emit(VRPAuditEvent{
		Operation:    vrpOperationApply,
		DeviceIDHash: result.DeviceIDHash,
		CommandID:    result.CommandID,
		ActionType:   result.ActionType,
		Target:       action.Target,
		Status:       string(result.Status),
		ErrorKind:    result.ErrorKind,
		Changed:      result.Changed,
		OccurredAt:   result.AppliedAt,
		Detail:       result.Message,
	})
}

func (a *VRPAdapter) emitRollback(action Action, changed bool, cause error) {
	event := VRPAuditEvent{
		Operation:    vrpOperationRollback,
		DeviceIDHash: a.config.DeviceIDHash,
		CommandID:    action.CommandID,
		ActionType:   action.ActionType,
		Target:       action.Target,
		Status:       string(StatusSuccess),
		ErrorKind:    ErrorKindNone,
		Changed:      changed,
		OccurredAt:   a.now(),
	}
	if cause != nil {
		event.Status = string(StatusFailed)
		event.ErrorKind = KindOf(cause)
		event.Detail = truncateMessage(cause.Error())
	}
	a.emit(event)
}

func (a *VRPAdapter) emitProbe(cause error) {
	a.emit(VRPAuditEvent{
		Operation:    vrpOperationProbe,
		DeviceIDHash: a.config.DeviceIDHash,
		Status:       string(StatusFailed),
		ErrorKind:    KindOf(cause),
		OccurredAt:   a.now(),
		Detail:       truncateMessage(cause.Error()),
	})
}

func vrpCommandError(output string) string {
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "Error:"):
			return trimmed
		case strings.Contains(trimmed, "Unrecognized command found"):
			return trimmed
		case strings.Contains(trimmed, "Wrong parameter found"):
			return trimmed
		case strings.HasPrefix(trimmed, "Please choose"):
			return trimmed
		}
	}
	return ""
}

func truncateMessage(message string) string {
	message = strings.Join(strings.Fields(message), " ")
	if len(message) > vrpMessageLimit {
		return message[:vrpMessageLimit] + "..."
	}
	return message
}
