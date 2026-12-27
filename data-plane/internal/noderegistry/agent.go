// Package noderegistry 实现区域数据面节点代理（FR-GOV-04、系统设计 §5.11/§6.2）：
// 使用一次性注册令牌注册并持久化节点密钥，周期上报心跳、软件版本与容量，
// 接收控制面下发的生命周期状态（ONLINE/DRAINING/UPGRADING/REVOKED）与升级目标。
package noderegistry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/observability"
)

const (
	StatusPending   = "PENDING"
	StatusOnline    = "ONLINE"
	StatusDraining  = "DRAINING"
	StatusDrained   = "DRAINED"
	StatusUpgrading = "UPGRADING"
	StatusRevoked   = "REVOKED"
)

var nodeIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,128}$`)

type Config struct {
	NodeID                string
	Name                  string
	Role                  string
	TenantID              string
	RegionID              string
	AgentVersion          string
	ControlPlaneURL       string
	RegistrationToken     string
	RegistrationTokenFile string
	TokenPath             string
	HeartbeatInterval     time.Duration
	Capacity              map[string]any
	OnChange              func(Status)
	HTTPClient            *http.Client
	Now                   func() time.Time
}

type Status struct {
	NodeID          string     `json:"nodeId"`
	Registered      bool       `json:"registered"`
	Status          string     `json:"status,omitempty"`
	Health          string     `json:"health,omitempty"`
	AgentVersion    string     `json:"agentVersion,omitempty"`
	TargetVersion   string     `json:"targetVersion,omitempty"`
	LastHeartbeatAt *time.Time `json:"lastHeartbeatAt,omitempty"`
	LastError       string     `json:"lastError,omitempty"`
}

// NodeHealth 是节点健康快照（用于平台运维告警，不包含节点密钥）。
type NodeHealth struct {
	NodeID string `json:"nodeId"`
	Role   string `json:"role"`
	Status string `json:"status"`
	Health string `json:"health"`
}

type nodeView struct {
	NodeID          string     `json:"nodeId"`
	Status          string     `json:"status"`
	Health          string     `json:"health"`
	AgentVersion    string     `json:"agentVersion"`
	TargetVersion   *string    `json:"targetVersion,omitempty"`
	LastHeartbeatAt *time.Time `json:"lastHeartbeatAt,omitempty"`
}

type registrationResponse struct {
	Node      nodeView `json:"node"`
	NodeToken string   `json:"nodeToken"`
}

type heartbeatResponse struct {
	Node          nodeView `json:"node"`
	DesiredStatus string   `json:"desiredStatus"`
	TargetVersion *string  `json:"targetVersion"`
}

type Agent struct {
	cfg        Config
	client     *http.Client
	now        func() time.Time
	regToken   string
	mu         sync.RWMutex
	nodeToken  string
	status     Status
	httpClient *http.Client
}

func NewAgent(cfg Config) (*Agent, error) {
	cfg.NodeID = strings.TrimSpace(cfg.NodeID)
	if !nodeIDPattern.MatchString(cfg.NodeID) {
		return nil, fmt.Errorf("noderegistry: invalid node id %q", cfg.NodeID)
	}
	cfg.ControlPlaneURL = strings.TrimRight(strings.TrimSpace(cfg.ControlPlaneURL), "/")
	if cfg.ControlPlaneURL == "" {
		return nil, errors.New("noderegistry: control plane url is required")
	}
	if strings.TrimSpace(cfg.TenantID) == "" || strings.TrimSpace(cfg.RegionID) == "" {
		return nil, errors.New("noderegistry: tenant and region are required")
	}
	if strings.TrimSpace(cfg.Role) == "" {
		cfg.Role = "DATA_PLANE"
	}
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 30 * time.Second
	}
	if cfg.TokenPath == "" {
		cfg.TokenPath = filepath.Join(".artifacts", "node", "node-token")
	}
	regToken, err := readToken(cfg.RegistrationToken, cfg.RegistrationTokenFile)
	if err != nil {
		return nil, err
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	now := cfg.Now
	if now == nil {
		now = time.Now
	}
	agent := &Agent{
		cfg: cfg, client: client, now: now, regToken: regToken,
		nodeToken: loadPersistedToken(cfg.TokenPath),
		status: Status{
			NodeID:       cfg.NodeID,
			AgentVersion: cfg.AgentVersion,
			Status:       StatusPending,
		},
		httpClient: client,
	}
	if agent.nodeToken != "" {
		agent.status.Registered = true
	}
	return agent, nil
}

// Status 返回最近一次同步的节点状态。
func (a *Agent) Status() Status {
	if a == nil {
		return Status{}
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.status
}

// FetchNodeHealth 使用节点令牌拉取同租户/区域节点健康快照，供区域告警中心评估节点离线。
func (a *Agent) FetchNodeHealth(ctx context.Context) ([]NodeHealth, error) {
	if a == nil {
		return nil, nil
	}
	a.mu.RLock()
	token := a.nodeToken
	a.mu.RUnlock()
	if strings.TrimSpace(token) == "" {
		return nil, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		a.cfg.ControlPlaneURL+"/api/v1/nodes:health", nil)
	if err != nil {
		return nil, fmt.Errorf("noderegistry: build node health request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Node-Token", token)
	request.Header.Set("X-Request-Id", "node-health")
	observability.InjectHTTP(request.Header, observability.TraceID(ctx))
	response, err := a.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("noderegistry: fetch node health: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("noderegistry: read node health response: %w", err)
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("%w: node health rejected: %s", errUnauthorized, strings.TrimSpace(string(body)))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("noderegistry: node health HTTP %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}
	var decoded struct {
		Items []NodeHealth `json:"items"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("noderegistry: decode node health response: %w", err)
	}
	return decoded.Items, nil
}

// Run 立即注册/心跳一次后按周期运行，直到 ctx 取消。
func (a *Agent) Run(ctx context.Context) error {
	sync := func() {
		if _, err := a.SyncOnce(ctx); err != nil && ctx.Err() == nil {
			_ = err // 错误已写入 Status.LastError，并通过 OnChange 回调通知。
		}
	}
	sync()
	ticker := time.NewTicker(a.cfg.HeartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			sync()
		}
	}
}

// SyncOnce 确保节点已注册后发送一次心跳；节点密钥被拒绝时尝试重新注册一次。
func (a *Agent) SyncOnce(ctx context.Context) (Status, error) {
	previous := a.Status()
	if err := a.ensureToken(ctx); err != nil {
		a.markError(err)
		return a.Status(), err
	}
	beat, err := a.heartbeat(ctx)
	if errors.Is(err, errUnauthorized) {
		a.clearToken()
		if regErr := a.ensureToken(ctx); regErr != nil {
			a.markError(regErr)
			return a.Status(), regErr
		}
		beat, err = a.heartbeat(ctx)
	}
	if err != nil {
		a.markError(err)
		return a.Status(), err
	}
	status := a.applyHeartbeat(beat)
	a.mu.Lock()
	changed := previous.Status != status.Status || previous.Health != status.Health ||
		previous.TargetVersion != status.TargetVersion || previous.Registered != status.Registered
	a.mu.Unlock()
	if changed && a.cfg.OnChange != nil {
		a.cfg.OnChange(status)
	}
	return status, nil
}

func (a *Agent) ensureToken(ctx context.Context) error {
	a.mu.RLock()
	token := a.nodeToken
	a.mu.RUnlock()
	if token != "" {
		return nil
	}
	if a.regToken == "" {
		return errors.New("noderegistry: node not registered and no registration token configured")
	}
	payload, err := json.Marshal(map[string]any{
		"nodeId":       a.cfg.NodeID,
		"name":         a.cfg.Name,
		"role":         a.cfg.Role,
		"agentVersion": a.cfg.AgentVersion,
		"capacity":     a.cfg.Capacity,
	})
	if err != nil {
		return fmt.Errorf("noderegistry: encode registration: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		a.cfg.ControlPlaneURL+"/api/v1/nodes/register", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("noderegistry: build registration request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Node-Token", a.regToken)
	request.Header.Set("X-Tenant-Id", a.cfg.TenantID)
	request.Header.Set("X-Region-Id", a.cfg.RegionID)
	request.Header.Set("X-Request-Id", "node-register")
	observability.InjectHTTP(request.Header, observability.TraceID(ctx))
	request.Header.Set("Idempotency-Key", "node-register-"+a.cfg.NodeID+"-"+a.now().UTC().Format("20060102T150405.000000000"))
	response, err := a.client.Do(request)
	if err != nil {
		return fmt.Errorf("noderegistry: register node: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("noderegistry: read registration response: %w", err)
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return fmt.Errorf("%w: registration rejected: %s", errUnauthorized, strings.TrimSpace(string(body)))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("noderegistry: register node HTTP %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}
	var decoded registrationResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return fmt.Errorf("noderegistry: decode registration response: %w", err)
	}
	if strings.TrimSpace(decoded.NodeToken) == "" {
		return errors.New("noderegistry: registration response missing nodeToken")
	}
	if err := persistToken(a.cfg.TokenPath, decoded.NodeToken); err != nil {
		return fmt.Errorf("noderegistry: persist node token: %w", err)
	}
	a.mu.Lock()
	a.nodeToken = decoded.NodeToken
	a.status.Registered = true
	a.status.Status = decoded.Node.Status
	if decoded.Node.Health != "" {
		a.status.Health = decoded.Node.Health
	}
	a.mu.Unlock()
	return nil
}

var errUnauthorized = errors.New("noderegistry: unauthorized")

func (a *Agent) heartbeat(ctx context.Context) (heartbeatResponse, error) {
	a.mu.RLock()
	token := a.nodeToken
	a.mu.RUnlock()
	if token == "" {
		return heartbeatResponse{}, errors.New("noderegistry: node token missing")
	}
	payload, err := json.Marshal(map[string]any{
		"nodeId":       a.cfg.NodeID,
		"agentVersion": a.cfg.AgentVersion,
		"capacity":     a.cfg.Capacity,
	})
	if err != nil {
		return heartbeatResponse{}, fmt.Errorf("noderegistry: encode heartbeat: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		a.cfg.ControlPlaneURL+"/api/v1/nodes:heartbeat", bytes.NewReader(payload))
	if err != nil {
		return heartbeatResponse{}, fmt.Errorf("noderegistry: build heartbeat request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Node-Token", token)
	request.Header.Set("X-Tenant-Id", a.cfg.TenantID)
	request.Header.Set("X-Region-Id", a.cfg.RegionID)
	request.Header.Set("X-Request-Id", "node-heartbeat")
	observability.InjectHTTP(request.Header, observability.TraceID(ctx))
	request.Header.Set("Idempotency-Key", "node-heartbeat-"+a.cfg.NodeID+"-"+a.now().UTC().Format("20060102T150405.000000000"))
	response, err := a.client.Do(request)
	if err != nil {
		return heartbeatResponse{}, fmt.Errorf("noderegistry: heartbeat: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return heartbeatResponse{}, fmt.Errorf("noderegistry: read heartbeat response: %w", err)
	}
	if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
		return heartbeatResponse{}, fmt.Errorf("%w: heartbeat rejected: %s",
			errUnauthorized, strings.TrimSpace(string(body)))
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return heartbeatResponse{}, fmt.Errorf("noderegistry: heartbeat HTTP %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}
	var decoded heartbeatResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return heartbeatResponse{}, fmt.Errorf("noderegistry: decode heartbeat response: %w", err)
	}
	return decoded, nil
}

func (a *Agent) applyHeartbeat(beat heartbeatResponse) Status {
	now := a.now().UTC()
	a.mu.Lock()
	defer a.mu.Unlock()
	status := a.status
	status.Registered = true
	status.Status = beat.Node.Status
	status.Health = beat.Node.Health
	status.AgentVersion = beat.Node.AgentVersion
	status.TargetVersion = ""
	if beat.Node.TargetVersion != nil {
		status.TargetVersion = *beat.Node.TargetVersion
	} else if beat.TargetVersion != nil {
		status.TargetVersion = *beat.TargetVersion
	}
	if beat.Node.LastHeartbeatAt != nil {
		status.LastHeartbeatAt = beat.Node.LastHeartbeatAt
	} else {
		heartbeatAt := now
		status.LastHeartbeatAt = &heartbeatAt
	}
	status.LastError = ""
	a.status = status
	return status
}

func (a *Agent) markError(err error) {
	if err == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	message := strings.TrimSpace(err.Error())
	if len(message) > 300 {
		message = message[:300]
	}
	a.status.LastError = message
}

func (a *Agent) clearToken() {
	if err := os.Remove(a.cfg.TokenPath); err != nil && !os.IsNotExist(err) {
		// 删除失败不阻断后续尝试；下次注册会覆盖写入。
	}
	a.mu.Lock()
	a.nodeToken = ""
	a.status.Registered = false
	a.mu.Unlock()
}

// NewStatusHandler 返回数据面本地节点状态端点 GET /api/v1/node/status。
func NewStatusHandler(agent *Agent) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "VAL_405", "message": "仅支持 GET"})
			return
		}
		status := Status{}
		if agent != nil {
			status = agent.Status()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(status)
	})
}

func readToken(inline, file string) (string, error) {
	value := strings.TrimSpace(inline)
	path := strings.TrimSpace(file)
	if value != "" && path != "" {
		return "", errors.New("noderegistry: registration token and token file cannot both be set")
	}
	if path == "" {
		return value, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("noderegistry: read registration token file: %w", err)
	}
	token := strings.TrimSpace(string(raw))
	if token == "" {
		return "", errors.New("noderegistry: registration token file is empty")
	}
	return token, nil
}

func loadPersistedToken(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func persistToken(path, token string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("empty token path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".node-token-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer func() { _ = os.Remove(tempName) }()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.WriteString(strings.TrimSpace(token) + "\n"); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, path)
}
