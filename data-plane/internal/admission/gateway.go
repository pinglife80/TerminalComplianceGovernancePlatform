package admission

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

const (
	gatewayEnforcePath  = "/api/v1/admission/dhcp/enforce"
	gatewayReadbackPath = "/api/v1/admission/dhcp/readback"
	maxGatewayBodyBytes = 1 << 20
)

// GatewayDHCPConfig 是外部 DHCP 强制网关适配器配置（ADMISSION_MODE=live）。
// 网关负责与现网 DHCP 服务/控制器对接并执行阻断与恢复；密钥仅来自 Secret，用于
// X-TCGP-Timestamp + X-TCGP-Signature（HMAC-SHA256(timestamp + "." + 请求体)）签名。
type GatewayDHCPConfig struct {
	BaseURL string
	Secret  []byte
	Timeout time.Duration
	Client  *http.Client
	Now     func() time.Time
}

// GatewayDHCPEnforcer 通过外部 DHCP 网关执行强制/恢复并回读租约状态。
type GatewayDHCPEnforcer struct {
	baseURL string
	secret  []byte
	client  *http.Client
	timeout time.Duration
	now     func() time.Time

	forceRenews atomic.Uint64
	naks        atomic.Uint64
	failures    atomic.Uint64

	mu      sync.Mutex
	blocked map[string]bool
}

// NewGatewayDHCPEnforcer 校验配置并创建外部 DHCP 网关适配器；非 loopback 端点必须使用 HTTPS。
func NewGatewayDHCPEnforcer(config GatewayDHCPConfig) (*GatewayDHCPEnforcer, error) {
	rawURL := strings.TrimRight(strings.TrimSpace(config.BaseURL), "/")
	if rawURL == "" {
		return nil, fmt.Errorf("%w: dhcp gateway url is required for live admission", ErrInvalid)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return nil, fmt.Errorf("%w: dhcp gateway url is invalid", ErrInvalid)
	}
	scheme := strings.ToLower(parsed.Scheme)
	hostname := parsed.Hostname()
	if scheme != "https" && !(scheme == "http" && isLoopbackHost(hostname)) {
		return nil, fmt.Errorf("%w: dhcp gateway must use https outside loopback", ErrInvalid)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("%w: dhcp gateway url must not contain credentials", ErrInvalid)
	}
	if len(config.Secret) == 0 {
		return nil, fmt.Errorf("%w: dhcp gateway signing secret is required (Secret/env/file only)", ErrInvalid)
	}
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	client := config.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	return &GatewayDHCPEnforcer{
		baseURL: rawURL, secret: append([]byte(nil), config.Secret...),
		client: client, timeout: timeout, now: now, blocked: make(map[string]bool),
	}, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Enforce 请求网关阻断或恢复设备 DHCP 租约。
func (g *GatewayDHCPEnforcer) Enforce(
	ctx context.Context, scope Scope, deviceIDHash string, blocked bool,
) error {
	if g == nil {
		return fmt.Errorf("%w: dhcp gateway not configured", ErrInvalid)
	}
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return fmt.Errorf("%w: tenant and region scope required", ErrInvalid)
	}
	body, err := json.Marshal(map[string]any{
		"tenantId": scope.TenantID, "regionId": scope.RegionID,
		"deviceIdHash": deviceIDHash, "blocked": blocked, "eventAt": g.now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("%w: encode dhcp gateway request: %v", ErrInvalid, err)
	}
	status, _, err := g.post(ctx, gatewayEnforcePath, body)
	if err != nil {
		g.failures.Add(1)
		return err
	}
	if status < 200 || status >= 300 {
		g.failures.Add(1)
		if status >= 500 {
			return fmt.Errorf("%w: dhcp gateway returned HTTP %d", enforcement.ErrConnectTimeout, status)
		}
		g.naks.Add(1)
		return fmt.Errorf("%w: dhcp gateway rejected HTTP %d", enforcement.ErrCommandRejected, status)
	}
	g.forceRenews.Add(1)
	g.mu.Lock()
	g.blocked[deviceIDHash] = blocked
	g.mu.Unlock()
	return nil
}

// Readback 从外部 DHCP 网关回读租约状态（真实外部状态，非本地缓存）。
func (g *GatewayDHCPEnforcer) Readback(scope Scope, deviceIDHash string) (DHCPLeaseView, error) {
	if g == nil {
		return DHCPLeaseView{}, nil
	}
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return DHCPLeaseView{}, fmt.Errorf("%w: tenant and region scope required", ErrInvalid)
	}
	body, err := json.Marshal(map[string]any{
		"tenantId": scope.TenantID, "regionId": scope.RegionID, "deviceIdHash": deviceIDHash,
	})
	if err != nil {
		return DHCPLeaseView{}, fmt.Errorf("%w: encode dhcp gateway readback: %v", ErrInvalid, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), g.timeout)
	defer cancel()
	status, payload, err := g.post(ctx, gatewayReadbackPath, body)
	if err != nil {
		return DHCPLeaseView{}, err
	}
	if status == http.StatusNotFound {
		return DHCPLeaseView{State: "NONE"}, nil
	}
	if status < 200 || status >= 300 {
		if status >= 500 {
			return DHCPLeaseView{}, fmt.Errorf("%w: dhcp gateway readback HTTP %d", enforcement.ErrConnectTimeout, status)
		}
		return DHCPLeaseView{}, fmt.Errorf("%w: dhcp gateway readback rejected HTTP %d", enforcement.ErrCommandRejected, status)
	}
	var lease struct {
		State      string     `json:"state"`
		Blocked    bool       `json:"blocked"`
		Address    string     `json:"address"`
		LeaseUntil *time.Time `json:"leaseUntil"`
	}
	if err := json.Unmarshal(payload, &lease); err != nil {
		return DHCPLeaseView{}, fmt.Errorf("%w: decode dhcp gateway readback: %v", enforcement.ErrCommandRejected, err)
	}
	state := strings.TrimSpace(lease.State)
	if state == "" {
		state = "NONE"
	}
	if lease.Blocked {
		state = "BLOCKED"
	}
	return DHCPLeaseView{
		State: state, Blocked: lease.Blocked, Address: lease.Address, LeaseUntil: lease.LeaseUntil,
	}, nil
}

// Status 返回网关强制统计（不含地址与密钥）。
func (g *GatewayDHCPEnforcer) Status() DHCPStatus {
	if g == nil {
		return DHCPStatus{}
	}
	g.mu.Lock()
	blocked := 0
	for _, value := range g.blocked {
		if value {
			blocked++
		}
	}
	leases := len(g.blocked)
	g.mu.Unlock()
	return DHCPStatus{
		Leases: leases, Blocked: blocked,
		ForceRenews: g.forceRenews.Load(), Naks: g.naks.Load(),
	}
}

// Run 在 live 模式下不启动本地监听，阻塞至上下文取消。
func (g *GatewayDHCPEnforcer) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

// Close 释放网关客户端空闲连接。
func (g *GatewayDHCPEnforcer) Close() error {
	if g == nil || g.client == nil {
		return nil
	}
	g.client.CloseIdleConnections()
	return nil
}

func (g *GatewayDHCPEnforcer) post(
	ctx context.Context, path string, body []byte,
) (int, []byte, error) {
	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, g.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: build dhcp gateway request: %v", enforcement.ErrCommandRejected, err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	timestamp := strconv.FormatInt(g.now().UTC().Unix(), 10)
	request.Header.Set("X-TCGP-Timestamp", timestamp)
	request.Header.Set("X-TCGP-Signature", g.sign(timestamp, body))
	response, err := g.client.Do(request)
	if err != nil {
		return 0, nil, fmt.Errorf("%w: dhcp gateway unreachable: %v", enforcement.ErrConnectTimeout, err)
	}
	defer response.Body.Close()
	payload, readErr := io.ReadAll(io.LimitReader(response.Body, maxGatewayBodyBytes))
	if readErr != nil {
		return 0, nil, fmt.Errorf("%w: read dhcp gateway response: %v", enforcement.ErrConnectTimeout, readErr)
	}
	return response.StatusCode, payload, nil
}

func (g *GatewayDHCPEnforcer) sign(timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, g.secret)
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
