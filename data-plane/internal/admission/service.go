package admission

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

const (
	defaultNASID     = "nas-sim"
	defaultTimeout   = 2 * time.Second
	defaultAttempts  = 3
	maxEventIDLength = 128
	maxNASIDLength   = 64
	actorNAC         = "nac-simulator"
	actorAdmission   = "admission-adapter"
	actorRestore     = "admission-restore"
	resourcePrefix   = "device:"
)

// Options 是准入联动服务配置。
// Mode=simulator 使用本地协议替身；Mode=live 对接外部 RADIUS CoA 目标（CoATarget）与
// 外部 DHCP 强制网关（DHCPGatewayURL + GatewaySecret），用于现网 NAC/DHCP 联调。
type Options struct {
	Scope          Scope
	Mode           string
	AuthorizedVLAN string
	QuarantineVLAN string
	NASID          string
	RadiusSecret   []byte
	CoATarget      string
	DHCPGatewayURL string
	GatewaySecret  []byte
	NACURL         string
	NACToken       string
	Timeout        time.Duration
	Attempts       int
	Audit          AuditAppender
	Alerts         AlertSink
	Now            func() time.Time
	StateStore     StateStore
}

type simSnapshot struct {
	hasSession  bool
	session     Session
	dhcpBlocked bool
}

type deviceMeta struct {
	actionType enforcement.ActionType
	value      string
}

// Service 实现准入联动核心：NAC 事件、RADIUS CoA、DHCP 强制、回读与补偿、
// 审计与告警；并通过 Adapter 接入既有处置编排（审批、生效窗口、幂等不变）。
type Service struct {
	scope          Scope
	mode           string
	authorizedVLAN string
	quarantineVLAN string
	nasID          string
	nac            NAC
	dhcp           *DHCPServer
	dhcpGateway    *GatewayDHCPEnforcer
	coaServer      *CoAServer
	coaClient      *CoAClient
	audit          AuditAppender
	alerts         AlertSink
	now            func() time.Time
	stateStore     StateStore

	mu            sync.Mutex
	events        map[string]EventResult
	preSnapshots  map[string]simSnapshot
	meta          map[string]deviceMeta
	applied       map[string]enforcement.ExecutionResult
	commandDevice map[string]string
}

// NewService 校验配置并创建准入联动服务；支持 simulator（本地协议替身）与
// live（外部 RADIUS CoA 目标 + 外部 DHCP 强制网关）两种模式。
func NewService(options Options) (*Service, error) {
	if strings.TrimSpace(options.Scope.TenantID) == "" || strings.TrimSpace(options.Scope.RegionID) == "" {
		return nil, fmt.Errorf("%w: tenant and region scope required", ErrInvalid)
	}
	mode := strings.ToLower(strings.TrimSpace(options.Mode))
	if mode == "" {
		mode = "simulator"
	}
	if mode != "simulator" && mode != "live" {
		return nil, fmt.Errorf("%w: unsupported admission mode %q (supported: simulator, live)", ErrInvalid, options.Mode)
	}
	authorized := strings.TrimSpace(options.AuthorizedVLAN)
	if authorized == "" {
		authorized = "100"
	}
	quarantine := strings.TrimSpace(options.QuarantineVLAN)
	if quarantine == "" {
		quarantine = enforcement.QuarantineVLAN
	}
	if authorized == quarantine {
		return nil, fmt.Errorf("%w: authorized and quarantine VLAN must differ", ErrInvalid)
	}
	if quarantine != enforcement.QuarantineVLAN {
		return nil, fmt.Errorf("%w: quarantine VLAN must be %s to match action contract",
			ErrInvalid, enforcement.QuarantineVLAN)
	}
	if len(options.RadiusSecret) == 0 {
		return nil, fmt.Errorf("%w: radius secret is required (Secret/env/file only)", ErrInvalid)
	}
	nasID := strings.TrimSpace(options.NASID)
	if nasID == "" {
		nasID = defaultNASID
	}
	if len(nasID) > maxNASIDLength {
		return nil, fmt.Errorf("%w: nasId length", ErrInvalid)
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	attempts := options.Attempts
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	service := &Service{
		scope: options.Scope, mode: mode, authorizedVLAN: authorized, quarantineVLAN: quarantine,
		nasID: nasID, audit: options.Audit, alerts: options.Alerts, now: now,
		stateStore: options.StateStore,
		events:     make(map[string]EventResult), preSnapshots: make(map[string]simSnapshot),
		meta: make(map[string]deviceMeta), applied: make(map[string]enforcement.ExecutionResult),
		commandDevice: make(map[string]string),
	}
	var coaServer *CoAServer
	var dhcp *DHCPServer
	var err error
	switch mode {
	case "simulator":
		service.nac = NewNACSimulator(authorized, quarantine, now)
		dhcp, err = NewDHCPServer(options.Scope, now)
		if err != nil {
			return nil, err
		}
		service.dhcp = dhcp
		coaServer, err = NewCoAServer("", options.RadiusSecret, service.handleCoARequest)
		if err != nil {
			_ = dhcp.Close()
			return nil, err
		}
		service.coaServer = coaServer
		service.coaClient, err = NewCoAClient(coaServer.Addr(), options.RadiusSecret, timeout, attempts)
		if err != nil {
			_ = coaServer.Close()
			_ = dhcp.Close()
			return nil, err
		}
		dhcp.onChange = func() { service.persist(context.Background()) }
	case "live":
		coaTarget := strings.TrimSpace(options.CoATarget)
		if err := validateCoATarget(coaTarget); err != nil {
			return nil, err
		}
		gateway, err := NewGatewayDHCPEnforcer(GatewayDHCPConfig{
			BaseURL: options.DHCPGatewayURL, Secret: options.GatewaySecret,
			Timeout: timeout, Now: now,
		})
		if err != nil {
			return nil, err
		}
		liveNAC, err := NewLiveNACClient(options.NACURL, options.NACToken, timeout, attempts)
		if err != nil {
			_ = gateway.Close()
			return nil, err
		}
		client, err := NewCoAClient(coaTarget, options.RadiusSecret, timeout, attempts)
		if err != nil {
			_ = gateway.Close()
			return nil, err
		}
		service.nac = liveNAC
		service.dhcpGateway = gateway
		service.coaClient = client
	}
	if options.StateStore != nil {
		raw, found, err := options.StateStore.Load(context.Background(), options.Scope)
		if err != nil {
			_ = service.Close()
			return nil, fmt.Errorf("admission: load state: %w", err)
		}
		if found {
			if err := service.restoreState(raw); err != nil {
				_ = service.Close()
				return nil, fmt.Errorf("admission: restore state: %w", err)
			}
		}
	}
	return service, nil
}

func validateCoATarget(target string) error {
	if target == "" {
		return fmt.Errorf("%w: live admission requires ADMISSION_COA_TARGET host:port", ErrInvalid)
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return fmt.Errorf("%w: ADMISSION_COA_TARGET must be host:port", ErrInvalid)
	}
	return nil
}

// Run 运行本地协议替身（simulator）或阻塞等待取消（live 外部目标模式）。
func (s *Service) Run(ctx context.Context) error {
	if s == nil {
		return errors.New("admission: service not initialized")
	}
	if s.mode == "live" {
		<-ctx.Done()
		return nil
	}
	if s.coaServer == nil || s.dhcp == nil {
		return errors.New("admission: service not initialized")
	}
	errorsCh := make(chan error, 2)
	go func() { errorsCh <- s.coaServer.Run(ctx) }()
	go func() { errorsCh <- s.dhcp.Run(ctx) }()
	select {
	case <-ctx.Done():
		return nil
	case err := <-errorsCh:
		return err
	}
}

// Close 关闭监听套接字与外部网关客户端。
func (s *Service) Close() error {
	if s == nil {
		return nil
	}
	var errs []error
	if s.coaServer != nil {
		errs = append(errs, s.coaServer.Close())
	}
	if s.dhcp != nil {
		errs = append(errs, s.dhcp.Close())
	}
	if s.dhcpGateway != nil {
		errs = append(errs, s.dhcpGateway.Close())
	}
	return errors.Join(errs...)
}

func (s *Service) enforceDHCP(
	ctx context.Context, scope Scope, deviceHash string, blocked bool,
) error {
	if s.dhcpGateway != nil {
		return s.dhcpGateway.Enforce(ctx, scope, deviceHash, blocked)
	}
	if s.dhcp == nil {
		return fmt.Errorf("%w: dhcp enforcer not configured", ErrInvalid)
	}
	return s.dhcp.Enforce(ctx, scope, deviceHash, blocked)
}

func (s *Service) readbackDHCP(scope Scope, deviceHash string) (DHCPLeaseView, error) {
	if s.dhcpGateway != nil {
		return s.dhcpGateway.Readback(scope, deviceHash)
	}
	if s.dhcp == nil {
		return DHCPLeaseView{State: "NONE"}, nil
	}
	return s.dhcp.Readback(scope, deviceHash)
}

func (s *Service) statusDHCP() DHCPStatus {
	if s.dhcpGateway != nil {
		return s.dhcpGateway.Status()
	}
	if s.dhcp == nil {
		return DHCPStatus{}
	}
	return s.dhcp.Status()
}

func (s *Service) handleCoARequest(ctx context.Context, request CoARequest) error {
	session, ok := s.nac.FindBySessionID(s.scope, request.SessionID)
	if !ok {
		return fmt.Errorf("%w: coa session not found", ErrNotFound)
	}
	switch request.Code {
	case CodeCoARequest:
		vlan := strings.TrimSpace(request.VLAN)
		if vlan == "" {
			return fmt.Errorf("%w: vlan required for coa", ErrInvalid)
		}
		if _, err := s.nac.MoveVLAN(ctx, s.scope, session.DeviceIDHash, vlan); err != nil {
			return err
		}
		s.persist(ctx)
		return nil
	case CodeDisconnectRequest:
		if _, err := s.nac.Disconnect(ctx, s.scope, session.DeviceIDHash); err != nil {
			return err
		}
		s.persist(ctx)
		return nil
	default:
		return fmt.Errorf("%w: unsupported coa code", ErrInvalid)
	}
}

// IngestEvent 处理 802.1X/MAB/Portal 准入事件；同作用域同 eventId 幂等返回首次结果。
func (s *Service) IngestEvent(ctx context.Context, scope Scope, request EventRequest) (EventResult, error) {
	started := s.now().UTC()
	if err := validateScope(scope, s.scope); err != nil {
		s.appendAudit(ctx, actorNAC, "admission.access", "admission:event", map[string]any{
			"result": "DENIED", "reason": sanitizeError(err),
		}, "DENIED", started)
		return EventResult{}, err
	}
	request.EventID = strings.TrimSpace(request.EventID)
	request.NASID = strings.TrimSpace(request.NASID)
	request.DeviceIDHash = strings.TrimSpace(request.DeviceIDHash)
	request.Method = AccessMethod(strings.ToUpper(strings.TrimSpace(string(request.Method))))
	if request.EventID == "" || len(request.EventID) > maxEventIDLength {
		return EventResult{}, fmt.Errorf("%w: eventId length must be 1..128", ErrInvalid)
	}
	if !request.Method.Valid() {
		return EventResult{}, fmt.Errorf("%w: method must be DOT1X/MAB/PORTAL", ErrInvalid)
	}
	if !isDeviceHash(request.DeviceIDHash) {
		return EventResult{}, fmt.Errorf("%w: deviceIdHash must be 64 hex characters", ErrInvalid)
	}
	if request.NASID == "" {
		request.NASID = s.nasID
	}
	if len(request.NASID) > maxNASIDLength {
		return EventResult{}, fmt.Errorf("%w: nasId length", ErrInvalid)
	}
	eventKey := scope.TenantID + "|" + scope.RegionID + "|" + request.EventID
	s.mu.Lock()
	if existing, ok := s.events[eventKey]; ok {
		existing.Replayed = true
		s.mu.Unlock()
		return existing, nil
	}
	s.mu.Unlock()

	session, authErr := s.nac.Authenticate(ctx, scope, request.Method, request.DeviceIDHash, request.NASID)
	if authErr != nil {
		dhcpErr := s.enforceDHCP(ctx, scope, request.DeviceIDHash, true)
		view, viewErr := s.sessionView(scope, request.DeviceIDHash, false)
		reason := sanitizeError(authErr)
		s.appendAudit(ctx, actorNAC, "admission.event", resourcePrefix+request.DeviceIDHash, map[string]any{
			"eventId": request.EventID, "method": string(request.Method), "nasId": request.NASID,
			"sessionId": session.SessionID, "state": string(session.State), "reason": reason,
		}, "DENIED", started)
		s.raiseAlert(ctx, Alert{
			Code: "ADMISSION_AUTH_FAILED", Severity: "HIGH",
			TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: request.DeviceIDHash,
			Message: "准入认证失败: method=" + string(request.Method) + "; reason=" + reason, At: started,
		})
		if dhcpErr != nil {
			s.raiseAlert(ctx, Alert{
				Code: "ADMISSION_DHCP_FAILED", Severity: "HIGH",
				TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: request.DeviceIDHash,
				Message: "准入阻断 DHCP 强制失败: " + sanitizeError(dhcpErr), At: started,
			})
		}
		result := EventResult{Accepted: false, Reason: reason, Session: view, OccurredAt: started}
		if viewErr != nil {
			result.Session = SessionView{}
		}
		s.mu.Lock()
		s.events[eventKey] = result
		s.mu.Unlock()
		s.persist(ctx)
		return result, nil
	}
	if err := s.enforceDHCP(ctx, scope, request.DeviceIDHash, false); err != nil {
		s.persist(ctx)
		reason := sanitizeError(err)
		s.appendAudit(ctx, actorNAC, "admission.event", resourcePrefix+request.DeviceIDHash, map[string]any{
			"eventId": request.EventID, "method": string(request.Method), "error": reason,
		}, "FAILURE", started)
		s.raiseAlert(ctx, Alert{
			Code: "ADMISSION_DHCP_FAILED", Severity: "HIGH",
			TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: request.DeviceIDHash,
			Message: "准入放行 DHCP 强制失败: " + reason, At: started,
		})
		return EventResult{}, err
	}
	deviceKey := nacKey(scope, request.DeviceIDHash)
	s.mu.Lock()
	s.clearDeviceStateLocked(deviceKey)
	s.mu.Unlock()
	view, err := s.sessionView(scope, request.DeviceIDHash, false)
	if err != nil {
		return EventResult{}, err
	}
	result := EventResult{Accepted: true, Session: view, OccurredAt: started}
	s.mu.Lock()
	s.events[eventKey] = result
	s.mu.Unlock()
	s.persist(ctx)
	s.appendAudit(ctx, actorNAC, "admission.event", resourcePrefix+request.DeviceIDHash, map[string]any{
		"eventId": request.EventID, "method": string(request.Method), "nasId": request.NASID,
		"sessionId": session.SessionID, "state": string(view.State), "vlan": view.VLAN,
		"dhcpBlocked": view.DHCPLease.Blocked,
	}, "SUCCESS", started)
	return result, nil
}

// GetSession 读取会话、DHCP 租约与回读信息。
func (s *Service) GetSession(ctx context.Context, scope Scope, deviceHash string) (SessionView, error) {
	if err := validateScope(scope, s.scope); err != nil {
		return SessionView{}, err
	}
	deviceHash = strings.TrimSpace(deviceHash)
	if !isDeviceHash(deviceHash) {
		return SessionView{}, fmt.Errorf("%w: deviceIdHash must be 64 hex characters", ErrInvalid)
	}
	return s.sessionView(scope, deviceHash, false)
}

// Restore 执行隔离/阻断后的恢复路径：CoA 恢复授权 VLAN、DHCP 解除阻断并回读校验。
func (s *Service) Restore(ctx context.Context, scope Scope, deviceHash string) (RestoreResult, error) {
	started := s.now().UTC()
	if err := validateScope(scope, s.scope); err != nil {
		return RestoreResult{}, err
	}
	deviceHash = strings.TrimSpace(deviceHash)
	if !isDeviceHash(deviceHash) {
		return RestoreResult{}, fmt.Errorf("%w: deviceIdHash must be 64 hex characters", ErrInvalid)
	}
	defer s.persist(ctx)
	pre, err := s.captureSnapshot(ctx, scope, deviceHash)
	if err != nil {
		s.appendAudit(ctx, actorRestore, "admission.restore", resourcePrefix+deviceHash, map[string]any{
			"result": "FAILURE", "reason": sanitizeError(err),
		}, "FAILURE", started)
		return RestoreResult{}, err
	}
	target := pre
	target.session.State = StateAuthorized
	target.session.VLAN = s.authorizedVLAN
	target.dhcpBlocked = false
	changed, err := s.restoreSnapshot(ctx, scope, deviceHash, target)
	if err != nil {
		reason := sanitizeError(err)
		if _, compErr := s.restoreSnapshot(ctx, scope, deviceHash, pre); compErr != nil {
			s.appendAudit(ctx, actorRestore, "admission.compensation", resourcePrefix+deviceHash, map[string]any{
				"result": "FAILURE", "reason": sanitizeError(compErr),
			}, "FAILURE", started)
			s.raiseAlert(ctx, Alert{
				Code: "ADMISSION_COMPENSATION_FAILED", Severity: "CRITICAL",
				TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: deviceHash,
				Message: "准入恢复失败后补偿失败: " + sanitizeError(compErr), At: started,
			})
		}
		s.appendAudit(ctx, actorRestore, "admission.restore", resourcePrefix+deviceHash, map[string]any{
			"result": "FAILURE", "reason": reason,
		}, "FAILURE", started)
		s.raiseAlert(ctx, Alert{
			Code: "ADMISSION_RESTORE_FAILED", Severity: "HIGH",
			TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: deviceHash,
			Message: "准入恢复路径失败: " + reason, At: started,
		})
		return RestoreResult{}, err
	}
	view, err := s.sessionView(scope, deviceHash, false)
	if err != nil {
		return RestoreResult{}, err
	}
	s.appendAudit(ctx, actorRestore, "admission.restore", resourcePrefix+deviceHash, map[string]any{
		"changed": changed, "state": string(view.State), "vlan": view.VLAN,
		"dhcpBlocked": view.DHCPLease.Blocked,
	}, "SUCCESS", started)
	return RestoreResult{Restored: true, Changed: changed, Session: view, At: started}, nil
}

// Status 返回准入联动运行状态（不含地址与密钥）。
func (s *Service) Status() Status {
	if s == nil {
		return Status{}
	}
	return Status{
		Enabled: true, Mode: s.mode,
		TenantID: s.scope.TenantID, RegionID: s.scope.RegionID,
		AuthorizedVLAN: s.authorizedVLAN, QuarantineVLAN: s.quarantineVLAN,
		ActiveSessions: s.nac.ActiveCount(s.scope),
		RadiusCoA:      s.coaClient.Snapshot(),
		DHCP:           s.statusDHCP(),
	}
}

func (s *Service) sessionView(scope Scope, deviceHash string, readback bool) (SessionView, error) {
	var session Session
	var ok bool
	var err error
	if readback {
		session, ok, err = s.nac.GetReadback(scope, deviceHash)
	} else {
		session, ok, err = s.nac.GetActual(scope, deviceHash)
	}
	if err != nil {
		return SessionView{}, err
	}
	if !ok {
		return SessionView{}, fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	lease, err := s.readbackDHCP(scope, deviceHash)
	if err != nil {
		return SessionView{}, err
	}
	return SessionView{
		TenantID: scope.TenantID, RegionID: scope.RegionID,
		DeviceIDHash: deviceHash, SessionID: session.SessionID,
		Method: session.Method, NASID: session.NASID,
		State: session.State, VLAN: session.VLAN, DHCPLease: lease,
		ReadbackVerified: true, ReadbackAt: s.now().UTC(),
		UpdatedAt: session.UpdatedAt, Revision: session.Revision,
	}, nil
}

func (s *Service) captureSnapshot(ctx context.Context, scope Scope, deviceHash string) (simSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return simSnapshot{}, fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	session, ok, err := s.nac.GetActual(scope, deviceHash)
	if err != nil {
		return simSnapshot{}, err
	}
	if !ok {
		return simSnapshot{}, fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	lease, err := s.readbackDHCP(scope, deviceHash)
	if err != nil {
		return simSnapshot{}, err
	}
	return simSnapshot{hasSession: true, session: session, dhcpBlocked: lease.Blocked}, nil
}

func (s *Service) restoreSnapshot(
	ctx context.Context, scope Scope, deviceHash string, snapshot simSnapshot,
) (bool, error) {
	if !snapshot.hasSession {
		return false, fmt.Errorf("%w: snapshot has no session", ErrNotFound)
	}
	current, ok, err := s.nac.GetActual(scope, deviceHash)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	currentDHCP, err := s.readbackDHCP(scope, deviceHash)
	if err != nil {
		return false, err
	}
	target := snapshot.session
	targetVLAN := strings.TrimSpace(target.VLAN)
	if targetVLAN == "" && target.State != StateDisconnected && target.State != StateRejected {
		targetVLAN = s.authorizedVLAN
	}
	changed := current.State != target.State || current.VLAN != targetVLAN ||
		currentDHCP.Blocked != snapshot.dhcpBlocked
	if target.State == StateDisconnected || target.State == StateRejected {
		if current.State != target.State {
			if err := s.coaDisconnect(ctx, scope, deviceHash); err != nil {
				return false, err
			}
		}
	} else if current.State != target.State || current.VLAN != targetVLAN {
		if err := s.coaMoveVLAN(ctx, scope, deviceHash, targetVLAN); err != nil {
			return false, err
		}
	}
	if currentDHCP.Blocked != snapshot.dhcpBlocked {
		if err := s.enforceDHCP(ctx, scope, deviceHash, snapshot.dhcpBlocked); err != nil {
			return false, err
		}
	}
	actual, found, err := s.nac.GetActual(scope, deviceHash)
	if err != nil {
		return false, err
	}
	if !found {
		return false, fmt.Errorf("%w: restore readback missing session", enforcement.ErrCommandRejected)
	}
	lease, err := s.readbackDHCP(scope, deviceHash)
	if err != nil {
		return false, err
	}
	stateMatches := actual.State == target.State &&
		((target.State == StateDisconnected || target.State == StateRejected) || actual.VLAN == targetVLAN)
	if !stateMatches || lease.Blocked != snapshot.dhcpBlocked {
		return false, fmt.Errorf("%w: restore readback mismatch", enforcement.ErrCommandRejected)
	}
	s.nac.SetReadbackDrift(deviceHash, false)
	deviceKey := nacKey(scope, deviceHash)
	s.mu.Lock()
	s.clearDeviceStateLocked(deviceKey)
	for commandID, snap := range s.preSnapshots {
		if snap.hasSession && snap.session.DeviceIDHash == deviceHash {
			delete(s.preSnapshots, commandID)
		}
	}
	s.mu.Unlock()
	return changed, nil
}

// Apply 是准入联动 Adapter 的下发入口：CoA VLAN/断开 + DHCP 强制 + 回读校验 + 失败补偿。
func (s *Service) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	action = enforcement.NormalizeAction(action, s.now())
	result := enforcement.ExecutionResult{
		CommandID: action.CommandID, DeviceIDHash: action.DeviceIDHash, ActionType: action.ActionType,
		Status: enforcement.StatusFailed, ErrorKind: enforcement.ErrorKindInvalid, AppliedAt: s.now().UTC(),
	}
	if err := action.Validate(); err != nil {
		result.Message = sanitizeError(err)
		return result, err
	}
	if err := validateScope(Scope{TenantID: action.TenantID, RegionID: action.RegionID}, s.scope); err != nil {
		result.Message = "admission scope mismatch"
		return result, fmt.Errorf("%w: %v", enforcement.ErrCommandRejected, err)
	}
	if !isDeviceHash(action.DeviceIDHash) {
		result.Message = "invalid device id hash"
		return result, fmt.Errorf("%w: device_id_hash must be 64 hex characters", enforcement.ErrInvalidAction)
	}
	if !action.ActionType.Supported() {
		result.Status = enforcement.StatusUnsupported
		result.ErrorKind = enforcement.ErrorKindUnsupported
		result.Message = fmt.Sprintf("action type %q is not supported", action.ActionType)
		return result, fmt.Errorf("%w: %s", enforcement.ErrUnsupported, action.ActionType)
	}
	if action.ActionType == enforcement.ActionRateLimit {
		// 准入适配器能力仅覆盖 BLOCK/PORT_ISOLATE/QUARANTINE/VLAN_MOVE，限速不能伪成功。
		result.Status = enforcement.StatusUnsupported
		result.ErrorKind = enforcement.ErrorKindUnsupported
		result.Message = "admission adapter does not support RATE_LIMIT"
		return result, fmt.Errorf("%w: %s", enforcement.ErrUnsupported, action.ActionType)
	}
	desired, err := desiredState(action)
	if err != nil || len(desired) != 1 {
		result.Message = "unsupported action desired state"
		return result, fmt.Errorf("%w: admission desired state", enforcement.ErrInvalidAction)
	}
	entry := desired[0]
	s.mu.Lock()
	if cached, ok := s.applied[action.CommandID]; ok {
		cached.Changed = false
		s.mu.Unlock()
		return cached, nil
	}
	s.mu.Unlock()
	scope := s.scope
	started := s.now().UTC()
	pre, snapshotErr := s.captureSnapshot(ctx, scope, action.DeviceIDHash)
	if snapshotErr != nil {
		reason := sanitizeError(snapshotErr)
		s.appendAudit(ctx, actorAdmission, "admission.enforce", resourcePrefix+action.DeviceIDHash, map[string]any{
			"commandId": action.CommandID, "actionType": string(action.ActionType),
			"result": "FAILURE", "error": reason,
		}, "FAILURE", started)
		s.raiseAlert(ctx, Alert{
			Code: "ADMISSION_ENFORCE_FAILED", Severity: "HIGH",
			TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: action.DeviceIDHash,
			Message: "准入联动下发失败: " + reason, At: started,
		})
		result.ErrorKind = enforcement.KindOf(snapshotErr)
		result.Message = reason
		return result, fmt.Errorf("%w: %v", enforcement.ErrCommandRejected, snapshotErr)
	}
	s.mu.Lock()
	s.preSnapshots[action.CommandID] = pre
	s.mu.Unlock()

	var applyErr error
	switch action.ActionType {
	case enforcement.ActionQuarantine, enforcement.ActionVLANMove:
		targetVLAN := strings.TrimSpace(entry.Value)
		if targetVLAN == "" {
			targetVLAN = s.quarantineVLAN
		}
		applyErr = s.coaMoveVLAN(ctx, scope, action.DeviceIDHash, targetVLAN)
		if applyErr == nil {
			applyErr = s.enforceDHCP(ctx, scope, action.DeviceIDHash, false)
		}
		if applyErr == nil {
			actual, found, getErr := s.nac.GetActual(scope, action.DeviceIDHash)
			lease, leaseErr := s.readbackDHCP(scope, action.DeviceIDHash)
			expectedState := StateAuthorized
			if targetVLAN != s.authorizedVLAN {
				expectedState = StateQuarantined
			}
			if getErr != nil || leaseErr != nil || !found || actual.VLAN != targetVLAN ||
				actual.State != expectedState || lease.Blocked {
				applyErr = fmt.Errorf("%w: admission vlan readback mismatch", enforcement.ErrCommandRejected)
			}
		}
	case enforcement.ActionBlock, enforcement.ActionPortIsolate:
		applyErr = s.coaDisconnect(ctx, scope, action.DeviceIDHash)
		if applyErr == nil {
			applyErr = s.enforceDHCP(ctx, scope, action.DeviceIDHash, true)
		}
		if applyErr == nil {
			actual, found, getErr := s.nac.GetActual(scope, action.DeviceIDHash)
			lease, leaseErr := s.readbackDHCP(scope, action.DeviceIDHash)
			if getErr != nil || leaseErr != nil || !found ||
				(actual.State != StateDisconnected && actual.State != StateRejected) || !lease.Blocked {
				applyErr = fmt.Errorf("%w: admission block readback mismatch", enforcement.ErrCommandRejected)
			}
		}
	}
	if applyErr != nil {
		reason := sanitizeError(applyErr)
		_, compErr := s.restoreSnapshot(ctx, scope, action.DeviceIDHash, pre)
		s.mu.Lock()
		delete(s.preSnapshots, action.CommandID)
		s.mu.Unlock()
		s.persist(ctx)
		if compErr != nil {
			s.appendAudit(ctx, actorAdmission, "admission.compensation", resourcePrefix+action.DeviceIDHash, map[string]any{
				"commandId": action.CommandID, "actionType": string(action.ActionType),
				"result": "FAILURE", "reason": sanitizeError(compErr),
			}, "FAILURE", started)
			s.raiseAlert(ctx, Alert{
				Code: "ADMISSION_COMPENSATION_FAILED", Severity: "CRITICAL",
				TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: action.DeviceIDHash,
				Message: "准入联动失败后补偿失败: " + sanitizeError(compErr), At: started,
			})
		} else {
			s.appendAudit(ctx, actorAdmission, "admission.compensation", resourcePrefix+action.DeviceIDHash, map[string]any{
				"commandId": action.CommandID, "actionType": string(action.ActionType),
				"result": "SUCCESS", "reason": reason,
			}, "SUCCESS", started)
		}
		s.appendAudit(ctx, actorAdmission, "admission.enforce", resourcePrefix+action.DeviceIDHash, map[string]any{
			"commandId": action.CommandID, "actionType": string(action.ActionType),
			"result": "FAILURE", "error": reason, "compensated": compErr == nil,
		}, "FAILURE", started)
		s.raiseAlert(ctx, Alert{
			Code: "ADMISSION_ENFORCE_FAILED", Severity: "HIGH",
			TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: action.DeviceIDHash,
			Message: "准入联动下发失败: " + reason, At: started,
		})
		result.ErrorKind = enforcement.KindOf(applyErr)
		result.Message = reason
		return result, applyErr
	}
	actual, _, _ := s.nac.GetActual(scope, action.DeviceIDHash)
	lease, _ := s.readbackDHCP(scope, action.DeviceIDHash)
	changed := pre.session.State != actual.State || pre.session.VLAN != actual.VLAN ||
		pre.dhcpBlocked != lease.Blocked
	result.Status = enforcement.StatusSuccess
	result.ErrorKind = enforcement.ErrorKindNone
	result.Message = ""
	result.Changed = changed
	result.AppliedAt = s.now().UTC()
	deviceKey := nacKey(scope, action.DeviceIDHash)
	s.mu.Lock()
	s.meta[deviceKey] = deviceMeta{actionType: action.ActionType, value: entry.Value}
	s.applied[action.CommandID] = result
	s.commandDevice[action.CommandID] = deviceKey
	s.mu.Unlock()
	s.persist(ctx)
	s.appendAudit(ctx, actorAdmission, "admission.enforce", resourcePrefix+action.DeviceIDHash, map[string]any{
		"commandId": action.CommandID, "actionType": string(action.ActionType),
		"state": string(actual.State), "vlan": actual.VLAN, "dhcpBlocked": lease.Blocked,
		"changed": changed, "readback": "MATCHED",
	}, "SUCCESS", started)
	return result, nil
}

// Readback 从协议替身回读当前准入执行状态（隔离 VLAN/阻断/端口隔离）。
func (s *Service) Readback(ctx context.Context, deviceHash string) ([]enforcement.ACLEntry, error) {
	_ = ctx
	if !isDeviceHash(deviceHash) {
		return nil, fmt.Errorf("%w: device_id_hash must be 64 hex characters", enforcement.ErrInvalidAction)
	}
	scope := s.scope
	session, ok, err := s.nac.GetReadback(scope, deviceHash)
	if err != nil {
		return nil, err
	}
	lease, err := s.readbackDHCP(scope, deviceHash)
	if err != nil {
		return nil, err
	}
	deviceKey := nacKey(scope, deviceHash)
	s.mu.Lock()
	meta, hasMeta := s.meta[deviceKey]
	s.mu.Unlock()
	if !ok {
		if lease.Blocked {
			return []enforcement.ACLEntry{{Action: "DENY", Value: "any"}}, nil
		}
		return nil, nil
	}
	if hasMeta {
		switch meta.actionType {
		case enforcement.ActionBlock:
			if session.State == StateDisconnected || session.State == StateRejected || lease.Blocked {
				return []enforcement.ACLEntry{{Action: "DENY", Value: meta.value}}, nil
			}
			return nil, nil
		case enforcement.ActionPortIsolate:
			if session.State == StateDisconnected || session.State == StateRejected || lease.Blocked {
				return []enforcement.ACLEntry{{Action: "SHUTDOWN", Value: meta.value}}, nil
			}
			return nil, nil
		case enforcement.ActionQuarantine, enforcement.ActionVLANMove:
			if session.VLAN != "" {
				return []enforcement.ACLEntry{{Action: "VLAN", Value: session.VLAN}}, nil
			}
			return nil, nil
		}
	}
	if session.State == StateDisconnected || session.State == StateRejected || lease.Blocked {
		return []enforcement.ACLEntry{{Action: "DENY", Value: "any"}}, nil
	}
	if session.VLAN != "" && session.VLAN != s.authorizedVLAN {
		return []enforcement.ACLEntry{{Action: "VLAN", Value: session.VLAN}}, nil
	}
	return nil, nil
}

// Rollback 按快照恢复准入状态；补偿失败返回错误并写审计/告警。
func (s *Service) Rollback(
	ctx context.Context, action enforcement.Action, snapshot []enforcement.ACLEntry,
) error {
	action = enforcement.NormalizeAction(action, s.now())
	started := s.now().UTC()
	if !isDeviceHash(action.DeviceIDHash) {
		return fmt.Errorf("%w: device_id_hash must be 64 hex characters", enforcement.ErrInvalidAction)
	}
	scope := s.scope
	s.mu.Lock()
	pre, ok := s.preSnapshots[action.CommandID]
	s.mu.Unlock()
	if !ok {
		var err error
		pre, err = s.snapshotFromEntries(ctx, scope, action.DeviceIDHash, snapshot)
		if err != nil {
			s.appendAudit(ctx, actorAdmission, "admission.rollback", resourcePrefix+action.DeviceIDHash, map[string]any{
				"commandId": action.CommandID, "result": "FAILURE", "reason": sanitizeError(err),
			}, "FAILURE", started)
			s.raiseAlert(ctx, Alert{
				Code: "ADMISSION_COMPENSATION_FAILED", Severity: "CRITICAL",
				TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: action.DeviceIDHash,
				Message: "准入回滚快照不可用: " + sanitizeError(err), At: started,
			})
			return err
		}
	}
	changed, err := s.restoreSnapshot(ctx, scope, action.DeviceIDHash, pre)
	s.mu.Lock()
	delete(s.preSnapshots, action.CommandID)
	s.mu.Unlock()
	s.persist(ctx)
	if err != nil {
		reason := sanitizeError(err)
		s.appendAudit(ctx, actorAdmission, "admission.rollback", resourcePrefix+action.DeviceIDHash, map[string]any{
			"commandId": action.CommandID, "result": "FAILURE", "reason": reason,
		}, "FAILURE", started)
		s.raiseAlert(ctx, Alert{
			Code: "ADMISSION_COMPENSATION_FAILED", Severity: "CRITICAL",
			TenantID: scope.TenantID, RegionID: scope.RegionID, DeviceIDHash: action.DeviceIDHash,
			Message: "准入联动补偿失败: " + reason, At: started,
		})
		return err
	}
	s.appendAudit(ctx, actorAdmission, "admission.rollback", resourcePrefix+action.DeviceIDHash, map[string]any{
		"commandId": action.CommandID, "changed": changed,
		"state": string(pre.session.State), "vlan": pre.session.VLAN,
		"dhcpBlocked": pre.dhcpBlocked,
	}, "SUCCESS", started)
	return nil
}

func (s *Service) snapshotFromEntries(
	ctx context.Context, scope Scope, deviceHash string, entries []enforcement.ACLEntry,
) (simSnapshot, error) {
	current, ok, err := s.nac.GetActual(scope, deviceHash)
	if err != nil {
		return simSnapshot{}, err
	}
	if !ok {
		return simSnapshot{}, fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	target := current
	target.State = StateAuthorized
	target.VLAN = s.authorizedVLAN
	blocked := false
	if len(entries) > 0 {
		entry := entries[0]
		switch entry.Action {
		case "VLAN":
			target.VLAN = entry.Value
			if entry.Value != s.authorizedVLAN {
				target.State = StateQuarantined
			}
		case "DENY", "SHUTDOWN":
			target.State = StateDisconnected
			blocked = true
		}
	}
	_ = ctx
	return simSnapshot{hasSession: true, session: target, dhcpBlocked: blocked}, nil
}

func (s *Service) coaMoveVLAN(ctx context.Context, scope Scope, deviceHash, vlan string) error {
	session, ok, err := s.nac.GetActual(scope, deviceHash)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	if err := s.coaClient.Send(ctx, CoARequest{
		Code: CodeCoARequest, SessionID: session.SessionID, NASID: session.NASID,
		VLAN: vlan, EventAt: s.now().UTC(),
	}); err != nil {
		return mapCoAError(err)
	}
	if s.mode == "live" {
		// 外部 NAS 已 ACK；同步本地会话登记状态用于后续回读/补偿（真实设备状态由 NAS 侧维护）。
		if _, err := s.nac.MoveVLAN(ctx, scope, deviceHash, vlan); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) coaDisconnect(ctx context.Context, scope Scope, deviceHash string) error {
	session, ok, err := s.nac.GetActual(scope, deviceHash)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: session %s", ErrNotFound, deviceHash)
	}
	if err := s.coaClient.Send(ctx, CoARequest{
		Code: CodeDisconnectRequest, SessionID: session.SessionID, NASID: session.NASID,
		EventAt: s.now().UTC(),
	}); err != nil {
		return mapCoAError(err)
	}
	if s.mode == "live" {
		if _, err := s.nac.Disconnect(ctx, scope, deviceHash); err != nil {
			return err
		}
	}
	return nil
}

func mapCoAError(err error) error {
	switch {
	case errors.Is(err, ErrCoANAK):
		return fmt.Errorf("%w: %v", enforcement.ErrCommandRejected, err)
	case errors.Is(err, ErrCoATimeout):
		return fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	default:
		return fmt.Errorf("%w: %v", enforcement.ErrCommandRejected, err)
	}
}

func (s *Service) clearDeviceStateLocked(deviceKey string) {
	delete(s.meta, deviceKey)
	for commandID, key := range s.commandDevice {
		if key == deviceKey {
			delete(s.commandDevice, commandID)
			delete(s.applied, commandID)
		}
	}
}

func (s *Service) appendAudit(
	ctx context.Context, actor, action, resource string, after map[string]any,
	result string, occurredAt time.Time,
) {
	if s.audit == nil {
		return
	}
	raw, err := json.Marshal(after)
	if err != nil {
		log.Printf("admission audit encode %s failed: %v", action, err)
		return
	}
	entry := regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: s.scope.TenantID, RegionID: s.scope.RegionID},
		Actor:      actor,
		Action:     action,
		Resource:   resource,
		After:      raw,
		Result:     auditResult(result),
		OccurredAt: occurredAt,
	}
	if err := s.audit.Append(ctx, entry); err != nil {
		log.Printf("admission audit append %s failed: %v", action, err)
	}
}

func (s *Service) raiseAlert(ctx context.Context, alert Alert) {
	if alert.TenantID == "" {
		alert.TenantID = s.scope.TenantID
	}
	if alert.RegionID == "" {
		alert.RegionID = s.scope.RegionID
	}
	if alert.At.IsZero() {
		alert.At = s.now().UTC()
	}
	if s.alerts == nil {
		log.Printf("admission alert code=%s severity=%s device=%s message=%s",
			alert.Code, alert.Severity, alert.DeviceIDHash, alert.Message)
		return
	}
	if err := s.alerts.Raise(ctx, alert); err != nil {
		log.Printf("admission alert sink failed code=%s error=%v", alert.Code, err)
	}
}

func regionAuditEntry(
	scope Scope, actor, action, resource string, after []byte, result string,
) regionaudit.Entry {
	return regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor:      actor,
		Action:     action,
		Resource:   resource,
		After:      after,
		Result:     result,
		OccurredAt: time.Now().UTC(),
	}
}

func auditResult(result string) string {
	switch strings.ToUpper(strings.TrimSpace(result)) {
	case "DENIED", "DENY":
		return "DENIED"
	case "FAILURE", "FAILED", "ERROR":
		return "FAILURE"
	default:
		return "SUCCESS"
	}
}

func sanitizeError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len(message) > 240 {
		message = message[:240] + "..."
	}
	return message
}
