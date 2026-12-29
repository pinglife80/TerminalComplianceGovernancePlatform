// Package rulesync 实现数据面规则下发执行链路（M3-03/M3-02、FR-GOV-05、系统设计 §5.5/§5.11）：
// 从中心拉取期望状态、校验 DSL 与 checksum、按灰度/生效窗口热更新检测规则、回写 ACK
// 与区域 actual 快照，供自治对账与门户差异查询使用。
package rulesync

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/controlplaneclient"
	"github.com/tcgp/data-plane/internal/observability"
)

const maxDesiredResponseBytes = 4 << 20

// DesiredRelease 是控制面期望状态中的单条规则发布记录。
type DesiredRelease struct {
	RuleID         string          `json:"ruleId"`
	RuleVersion    int             `json:"ruleVersion"`
	DesiredVersion int64           `json:"desiredVersion"`
	Checksum       string          `json:"checksum"`
	Status         string          `json:"status"`
	Rule           json.RawMessage `json:"rule"`
	RolloutMode    string          `json:"rolloutMode"`
	CanaryPercent  *int            `json:"canaryPercent"`
	EffectiveFrom  *time.Time      `json:"effectiveFrom"`
	EffectiveUntil *time.Time      `json:"effectiveUntil"`
}

// DesiredPolicy 是控制面下发的当前区域生效策略期望项（含设备组绑定与生效窗口）。
type DesiredPolicy struct {
	PolicyID        string     `json:"policyId"`
	Name            string     `json:"name"`
	Priority        int        `json:"priority"`
	MatchRuleIDs    []string   `json:"matchRuleIds"`
	MatchRiskLevels []string   `json:"matchRiskLevels"`
	ActionType      string     `json:"actionType"`
	ActionTarget    string     `json:"actionTarget"`
	RequireApproval *bool      `json:"requireApproval"`
	DeviceGroup     string     `json:"deviceGroup"`
	EffectiveFrom   *time.Time `json:"effectiveFrom"`
	EffectiveUntil  *time.Time `json:"effectiveUntil"`
	Version         int        `json:"version"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	RolloutMode     string     `json:"rolloutMode,omitempty"`
	CanaryPercent   *int       `json:"canaryPercent,omitempty"`
}

// DesiredConfig 是控制面下发的已发布配置版本期望项（FR-GOV-05 配置版本化与对账）。
type DesiredConfig struct {
	ConfigID       string          `json:"configId"`
	Type           string          `json:"type"`
	Scope          string          `json:"scope"`
	Version        int             `json:"version"`
	Checksum       string          `json:"checksum"`
	ContentRef     string          `json:"contentRef"`
	Content        json.RawMessage `json:"content"`
	RolloutMode    string          `json:"rolloutMode"`
	CanaryPercent  *int            `json:"canaryPercent"`
	EffectiveFrom  *time.Time      `json:"effectiveFrom"`
	EffectiveUntil *time.Time      `json:"effectiveUntil"`
	Status         string          `json:"status"`
	PublishedAt    *time.Time      `json:"publishedAt"`
}

// DesiredState 是中心 /api/v1/rules:desired-state 的响应。
type DesiredState struct {
	TenantID string           `json:"tenantId"`
	RegionID string           `json:"regionId"`
	Releases []DesiredRelease `json:"releases"`
	Policies []DesiredPolicy  `json:"policies"`
	Configs  []DesiredConfig  `json:"configs"`
}

// AckRequest 是区域上报的规则生效/失败确认；字段与控制面规则契约一致。
type AckRequest struct {
	RuleID         string `json:"ruleId"`
	DesiredVersion *int64 `json:"desiredVersion,omitempty"`
	ActualVersion  int    `json:"actualVersion"`
	Outcome        string `json:"outcome,omitempty"`
	Checksum       string `json:"checksum"`
}

// PolicyAckItem 是区域实际生效策略版本上报项（FR-GOV-05 策略对账）。
type PolicyAckItem struct {
	PolicyID    string `json:"policyId"`
	DeviceGroup string `json:"deviceGroup"`
	Version     int    `json:"version"`
}

// PolicyAckRequest 是区域上报实际生效策略版本集合的请求体。
type PolicyAckRequest struct {
	Items []PolicyAckItem `json:"items"`
}

// ConfigAckItem 是区域实际生效配置版本与灰度摘要上报项（FR-GOV-05 配置对账）。
type ConfigAckItem struct {
	ConfigID       string `json:"configId"`
	Type           string `json:"type"`
	Scope          string `json:"scope"`
	Version        int    `json:"version"`
	Checksum       string `json:"checksum"`
	RolloutMode    string `json:"rolloutMode,omitempty"`
	CanaryPercent  *int   `json:"canaryPercent,omitempty"`
	RolloutSummary string `json:"rolloutSummary,omitempty"`
}

// ConfigAckRequest 是区域上报实际生效配置版本集合的请求体。
type ConfigAckRequest struct {
	Items []ConfigAckItem `json:"items"`
}

// Client 访问中心规则期望状态与 ACK 接口。
type Client struct {
	BaseURL  string
	TenantID string
	RegionID string
	UserID   string
	APIKey   string
	HTTP     *http.Client
}

// NewClient 校验配置并返回带默认超时的客户端。
func NewClient(baseURL, tenantID, regionID string, timeout time.Duration) (*Client, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	tenantID = strings.TrimSpace(tenantID)
	regionID = strings.TrimSpace(regionID)
	if baseURL == "" {
		return nil, errors.New("rulesync: control plane url is required")
	}
	if tenantID == "" || regionID == "" {
		return nil, errors.New("rulesync: tenant and region are required")
	}
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{
		BaseURL: baseURL, TenantID: tenantID, RegionID: regionID,
		UserID: "data-plane-rule-sync",
		HTTP:   &http.Client{Timeout: timeout},
	}, nil
}

func (c *Client) headers(ctx context.Context, request *http.Request) {
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Tenant-Id", c.TenantID)
	request.Header.Set("X-Region-Id", c.RegionID)
	request.Header.Set("X-User-Id", c.UserID)
	request.Header.Set("X-Roles", "ADMIN")
	request.Header.Set("X-Request-Id", "rule-sync")
	controlplaneclient.ApplyAPIKey(request, c.APIKey)
	observability.InjectHTTP(request.Header, observability.TraceID(ctx))
}

// Fetch 拉取当前区域期望规则状态。
func (c *Client) Fetch(ctx context.Context) (DesiredState, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/v1/rules:desired-state", nil)
	if err != nil {
		return DesiredState{}, fmt.Errorf("rulesync: build desired-state request: %w", err)
	}
	c.headers(ctx, request)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return DesiredState{}, fmt.Errorf("rulesync: fetch desired-state: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return DesiredState{}, fmt.Errorf("rulesync: desired-state returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDesiredResponseBytes))
	if err != nil {
		return DesiredState{}, fmt.Errorf("rulesync: read desired-state: %w", err)
	}
	var state DesiredState
	if err := json.Unmarshal(data, &state); err != nil {
		return DesiredState{}, fmt.Errorf("rulesync: decode desired-state: %w", err)
	}
	if state.TenantID != "" && !strings.EqualFold(state.TenantID, c.TenantID) {
		return DesiredState{}, errors.New("rulesync: desired-state tenant scope mismatch")
	}
	if state.RegionID != "" && !strings.EqualFold(state.RegionID, c.RegionID) {
		return DesiredState{}, errors.New("rulesync: desired-state region scope mismatch")
	}
	if state.Releases == nil {
		state.Releases = []DesiredRelease{}
	}
	if state.Policies == nil {
		state.Policies = []DesiredPolicy{}
	}
	if state.Configs == nil {
		state.Configs = []DesiredConfig{}
	}
	return state, nil
}

// Ack 上报单条规则生效或失败结果；同 key 幂等重试。
func (c *Client) Ack(ctx context.Context, ack AckRequest, idempotencyKey string) error {
	body, err := json.Marshal(ack)
	if err != nil {
		return fmt.Errorf("rulesync: encode ack: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/rules:ack",
		strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("rulesync: build ack request: %w", err)
	}
	c.headers(ctx, request)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("rulesync: ack rule %s: %w", ack.RuleID, err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("rulesync: ack rule %s returned HTTP %d", ack.RuleID, response.StatusCode)
	}
	return nil
}

// AckPolicies 上报当前区域实际生效策略版本用于中心对账；同 key 幂等重试。
func (c *Client) AckPolicies(ctx context.Context, ack PolicyAckRequest, idempotencyKey string) error {
	body, err := json.Marshal(ack)
	if err != nil {
		return fmt.Errorf("rulesync: encode policy ack: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/policies:ack",
		strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("rulesync: build policy ack request: %w", err)
	}
	c.headers(ctx, request)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("rulesync: ack policies: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("rulesync: ack policies returned HTTP %d", response.StatusCode)
	}
	return nil
}

// AckConfigs 上报当前区域实际生效配置版本与灰度摘要用于中心对账；同 key 幂等重试。
func (c *Client) AckConfigs(ctx context.Context, ack ConfigAckRequest, idempotencyKey string) error {
	body, err := json.Marshal(ack)
	if err != nil {
		return fmt.Errorf("rulesync: encode config ack: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/v1/configs:ack",
		strings.NewReader(string(body)))
	if err != nil {
		return fmt.Errorf("rulesync: build config ack request: %w", err)
	}
	c.headers(ctx, request)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", idempotencyKey)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return fmt.Errorf("rulesync: ack configs: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("rulesync: ack configs returned HTTP %d", response.StatusCode)
	}
	return nil
}
