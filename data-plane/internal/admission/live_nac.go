package admission

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

// LiveNACClient 对接外部 NAC/802.1X/MAB/Portal 服务（FR-ENF-06 / G-08）。
// 外部服务不可达或拒绝时返回可识别错误并 fail-closed，绝不回退本地模拟器假成功。
type LiveNACClient struct {
	baseURL  string
	token    string
	client   *http.Client
	timeout  time.Duration
	attempts int
}

var _ NAC = (*LiveNACClient)(nil)

// NewLiveNACClient 校验外部 NAC 地址并创建客户端；非 loopback 端点必须使用 HTTPS。
func NewLiveNACClient(rawURL, token string, timeout time.Duration, attempts int) (*LiveNACClient, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("%w: live admission requires ADMISSION_NAC_URL (external NAC adapter)", ErrInvalid)
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("%w: admission nac url is invalid", ErrInvalid)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(parsed.Hostname())) {
		return nil, fmt.Errorf("%w: admission nac must use https outside loopback", ErrInvalid)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: admission nac url must not contain credentials", ErrInvalid)
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	if attempts <= 0 {
		attempts = 1
	}
	return &LiveNACClient{
		baseURL: baseURL, token: strings.TrimSpace(token),
		client: &http.Client{Timeout: timeout}, timeout: timeout, attempts: attempts,
	}, nil
}

type nacSessionEnvelope struct {
	Found   bool    `json:"found"`
	Session Session `json:"session"`
}

type nacCountEnvelope struct {
	Count int `json:"count"`
}

func (c *LiveNACClient) endpoint(path string, query url.Values) string {
	result := c.baseURL + path
	if len(query) > 0 {
		result += "?" + query.Encode()
	}
	return result
}

func (c *LiveNACClient) scopeQuery(scope Scope) url.Values {
	values := url.Values{}
	values.Set("tenantId", scope.TenantID)
	values.Set("regionId", scope.RegionID)
	return values
}

func (c *LiveNACClient) sessionPath(scope Scope, deviceHash, action string) string {
	return c.baseURL + fmt.Sprintf("/api/v1/nac/sessions/%s%s", url.PathEscape(deviceHash), action)
}

func (c *LiveNACClient) do(
	ctx context.Context, method, target string, body any, out any,
) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("%w: encode nac request: %v", ErrInvalid, err)
	}
	var lastErr error
	for attempt := 1; attempt <= c.attempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, ctx.Err())
			case <-time.After(50 * time.Millisecond):
			}
		}
		attemptCtx, cancel := context.WithTimeout(ctx, c.timeout)
		request, reqErr := http.NewRequestWithContext(attemptCtx, method, target, bytes.NewReader(payload))
		if reqErr != nil {
			cancel()
			return fmt.Errorf("%w: build nac request: %v", ErrInvalid, reqErr)
		}
		request.Header.Set("Accept", "application/json")
		request.Header.Set("Content-Type", "application/json")
		if c.token != "" {
			request.Header.Set("Authorization", "Bearer "+c.token)
		}
		response, doErr := c.client.Do(request)
		if doErr != nil {
			cancel()
			lastErr = mapNACTransportError(doErr)
			continue
		}
		defer response.Body.Close()
		raw, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		cancel()
		if readErr != nil {
			lastErr = mapNACTransportError(readErr)
			continue
		}
		if response.StatusCode >= 500 {
			lastErr = fmt.Errorf("%w: external nac returned HTTP %d", enforcement.ErrConnectTimeout, response.StatusCode)
			continue
		}
		if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
			return fmt.Errorf("%w: external nac rejected credential", enforcement.ErrAuthFailed)
		}
		if response.StatusCode == http.StatusNotFound {
			return ErrNotFound
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			return fmt.Errorf("%w: external nac returned HTTP %d", enforcement.ErrCommandRejected, response.StatusCode)
		}
		if out != nil && len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, out); err != nil {
				return fmt.Errorf("%w: decode external nac response: %v", enforcement.ErrCommandRejected, err)
			}
		}
		return nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("%w: external nac unavailable", enforcement.ErrConnectTimeout)
	}
	return lastErr
}

func mapNACTransportError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	if strings.Contains(strings.ToLower(err.Error()), "timeout") {
		return fmt.Errorf("%w: %v", enforcement.ErrConnectTimeout, err)
	}
	return fmt.Errorf("%w: external nac connection failed: %v", enforcement.ErrConnectTimeout, err)
}

func validateLiveSession(scope Scope, deviceHash string, session Session) (Session, error) {
	if session.SessionID == "" {
		return Session{}, fmt.Errorf("%w: external nac returned empty session id", enforcement.ErrCommandRejected)
	}
	if session.TenantID == "" {
		session.TenantID = scope.TenantID
	}
	if session.RegionID == "" {
		session.RegionID = scope.RegionID
	}
	if session.DeviceIDHash == "" {
		session.DeviceIDHash = deviceHash
	}
	if session.TenantID != scope.TenantID || session.RegionID != scope.RegionID ||
		!strings.EqualFold(session.DeviceIDHash, deviceHash) {
		return Session{}, fmt.Errorf("%w: external nac session scope mismatch", enforcement.ErrCommandRejected)
	}
	return session, nil
}

// Authenticate 调用外部 NAC 执行 802.1X/MAB/Portal 认证。
func (c *LiveNACClient) Authenticate(
	ctx context.Context, scope Scope, method AccessMethod, deviceHash, nasID string,
) (Session, error) {
	if err := validateSessionInput(scope, deviceHash, method); err != nil {
		return Session{}, err
	}
	var session Session
	err := c.do(ctx, http.MethodPost, c.endpoint("/api/v1/nac/sessions:authenticate", nil), map[string]any{
		"tenantId": scope.TenantID, "regionId": scope.RegionID,
		"method": string(method), "deviceIdHash": deviceHash, "nasId": nasID,
	}, &session)
	if err != nil {
		return Session{}, err
	}
	return validateLiveSession(scope, deviceHash, session)
}

// MoveVLAN 调用外部 NAC 迁移会话 VLAN。
func (c *LiveNACClient) MoveVLAN(
	ctx context.Context, scope Scope, deviceHash, vlan string,
) (Session, error) {
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, err
	}
	vlan = strings.TrimSpace(vlan)
	if vlan == "" || len(vlan) > 64 {
		return Session{}, fmt.Errorf("%w: vlan is required", ErrInvalid)
	}
	var session Session
	err := c.do(ctx, http.MethodPost, c.sessionPath(scope, deviceHash, ":move-vlan"), map[string]any{
		"tenantId": scope.TenantID, "regionId": scope.RegionID, "vlan": vlan,
	}, &session)
	if err != nil {
		return Session{}, err
	}
	return validateLiveSession(scope, deviceHash, session)
}

// Disconnect 调用外部 NAC 断开会话。
func (c *LiveNACClient) Disconnect(
	ctx context.Context, scope Scope, deviceHash string,
) (Session, error) {
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, err
	}
	var session Session
	err := c.do(ctx, http.MethodPost, c.sessionPath(scope, deviceHash, ":disconnect"), map[string]any{
		"tenantId": scope.TenantID, "regionId": scope.RegionID,
	}, &session)
	if err != nil {
		return Session{}, err
	}
	return validateLiveSession(scope, deviceHash, session)
}

// Restore 将快照状态恢复到外部 NAC。
func (c *LiveNACClient) Restore(scope Scope, snapshot Session) error {
	if err := validateSessionInput(scope, snapshot.DeviceIDHash, snapshot.Method); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	return c.do(ctx, http.MethodPost, c.sessionPath(scope, snapshot.DeviceIDHash, ":restore"), map[string]any{
		"tenantId": scope.TenantID, "regionId": scope.RegionID, "session": snapshot,
	}, nil)
}

func (c *LiveNACClient) getSession(
	ctx context.Context, scope Scope, deviceHash, view string,
) (Session, bool, error) {
	if err := validateSessionInput(scope, deviceHash, MethodMAB); err != nil {
		return Session{}, false, err
	}
	query := c.scopeQuery(scope)
	query.Set("view", view)
	var envelope nacSessionEnvelope
	err := c.do(ctx, http.MethodGet, c.sessionPath(scope, deviceHash, ""), nil, &envelope)
	if errors.Is(err, ErrNotFound) {
		return Session{}, false, nil
	}
	if err != nil {
		return Session{}, false, err
	}
	if !envelope.Found {
		return Session{}, false, nil
	}
	session, err := validateLiveSession(scope, deviceHash, envelope.Session)
	if err != nil {
		return Session{}, false, err
	}
	return session, true, nil
}

// GetActual 读取外部 NAC 当前会话状态。
func (c *LiveNACClient) GetActual(scope Scope, deviceHash string) (Session, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	return c.getSession(ctx, scope, deviceHash, "actual")
}

// GetReadback 读取外部 NAC 回读视图（真实设备状态由外部系统维护）。
func (c *LiveNACClient) GetReadback(scope Scope, deviceHash string) (Session, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	return c.getSession(ctx, scope, deviceHash, "readback")
}

// FindBySessionID 按会话 ID 查询外部 NAC 会话。
func (c *LiveNACClient) FindBySessionID(scope Scope, sessionID string) (Session, bool) {
	query := c.scopeQuery(scope)
	query.Set("sessionId", strings.TrimSpace(sessionID))
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	var envelope nacSessionEnvelope
	if err := c.do(ctx, http.MethodGet, c.endpoint("/api/v1/nac/sessions", query), nil, &envelope); err != nil {
		return Session{}, false
	}
	if !envelope.Found || envelope.Session.SessionID != sessionID {
		return Session{}, false
	}
	return envelope.Session, true
}

// ActiveCount 查询外部 NAC 当前作用域活跃会话数。
func (c *LiveNACClient) ActiveCount(scope Scope) int {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	var envelope nacCountEnvelope
	if err := c.do(ctx, http.MethodGet, c.endpoint("/api/v1/nac/sessions:count", c.scopeQuery(scope)), nil, &envelope); err != nil {
		return 0
	}
	return envelope.Count
}

// SetReadbackDrift 在 live 模式下无本地漂移注入能力：外部 NAC 回读为权威状态。
func (c *LiveNACClient) SetReadbackDrift(string, bool) {}

// ExportState 外部 NAC 状态不落本地持久化状态文件。
func (c *LiveNACClient) ExportState() nacPersistedState {
	return nacPersistedState{
		Sessions: map[string]Session{},
		Faults:   map[string][]string{},
		Drift:    map[string]bool{},
	}
}

// ImportState live 模式忽略本地恢复的 NAC 状态，始终以外部 NAC 为准。
func (c *LiveNACClient) ImportState(nacPersistedState) {}
