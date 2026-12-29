// Package emergency 实现区域数据面急停开关同步与自动处置闸门（系统设计 §5.11/§6.2/§11.4）。
// 控制面持久化全局/区域/设备组级“停止自动处置”开关，数据面周期拉取并在 10 秒内生效；
// 控制面不可达时保留最后一次已知状态（fail-safe：已急停不自动恢复）。
package emergency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/controlplaneclient"
	"github.com/tcgp/data-plane/internal/observability"
)

const (
	ScopeGlobal      = "GLOBAL"
	ScopeRegion      = "REGION"
	ScopeDeviceGroup = "DEVICE_GROUP"
)

// Stop 是控制面下发的急停开关条目。
type Stop struct {
	StopID      string    `json:"stopId"`
	Scope       string    `json:"scope"`
	RegionID    string    `json:"regionId"`
	DeviceGroup string    `json:"deviceGroup"`
	Enabled     bool      `json:"enabled"`
	Reason      string    `json:"reason,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Version     int       `json:"version"`
}

// Snapshot 是一次同步得到的当前租户/区域急停开关集合及应急模式标记。
type Snapshot struct {
	Stops     []Stop
	ReadOnly  bool
	Shedding  bool
	FetchedAt time.Time
}

// Status 是数据面本地生效的急停状态视图（含只读模式与单区域摘流标记）。
type Status struct {
	Stopped      bool       `json:"stopped"`
	Global       bool       `json:"global"`
	Region       bool       `json:"region"`
	DeviceGroups []string   `json:"deviceGroups"`
	ReadOnly     bool       `json:"readOnly"`
	Shedding     bool       `json:"shedding"`
	Active       []Stop     `json:"active"`
	LastSyncAt   *time.Time `json:"lastSyncAt,omitempty"`
	LastError    string     `json:"lastError,omitempty"`
}

// Guard 保存本地生效的急停状态，供处置消费端同步查询。
type Guard struct {
	mu       sync.RWMutex
	regionID string
	global   bool
	region   bool
	groups   map[string]struct{}
	readOnly bool
	shedding bool
	active   []Stop
	lastSync time.Time
	lastErr  string
}

func NewGuard(regionID string) *Guard {
	return &Guard{regionID: strings.TrimSpace(regionID), groups: make(map[string]struct{})}
}

// Update 应用新快照并返回生效停止集合是否发生变化。
func (g *Guard) Update(snapshot Snapshot) bool {
	global := false
	region := false
	groups := make(map[string]struct{})
	active := make([]Stop, 0, len(snapshot.Stops))
	for _, item := range snapshot.Stops {
		if !item.Enabled {
			continue
		}
		scope := strings.ToUpper(strings.TrimSpace(item.Scope))
		regionID := strings.TrimSpace(item.RegionID)
		if scope != ScopeGlobal && g.regionID != "" && regionID != "" && !sameZeroUUID(regionID) &&
			regionID != g.regionID {
			continue
		}
		normalized := item
		normalized.Scope = scope
		normalized.RegionID = regionID
		normalized.DeviceGroup = strings.TrimSpace(item.DeviceGroup)
		switch scope {
		case ScopeGlobal:
			global = true
		case ScopeRegion:
			region = true
		case ScopeDeviceGroup:
			if normalized.DeviceGroup == "" {
				continue
			}
			groups[normalized.DeviceGroup] = struct{}{}
		default:
			continue
		}
		active = append(active, normalized)
	}
	sort.Slice(active, func(i, j int) bool {
		if active[i].Scope != active[j].Scope {
			return active[i].Scope < active[j].Scope
		}
		return active[i].DeviceGroup < active[j].DeviceGroup
	})

	g.mu.Lock()
	defer g.mu.Unlock()
	changed := g.global != global || g.region != region ||
		g.readOnly != snapshot.ReadOnly || g.shedding != snapshot.Shedding ||
		!sameStringSet(g.groups, groups)
	g.global = global
	g.region = region
	g.groups = groups
	g.readOnly = snapshot.ReadOnly
	g.shedding = snapshot.Shedding
	g.active = active
	g.lastSync = snapshot.FetchedAt.UTC()
	g.lastErr = ""
	return changed
}

// MarkSyncError 记录同步失败但保留最后一次已知状态，避免控制面故障时意外解除急停。
func (g *Guard) MarkSyncError(err error) {
	if err == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.lastErr = sanitizeError(err)
}

// Stopped 判断给定设备组是否命中自动处置停止开关；设备组为空时仅全局/区域级生效。
func (g *Guard) Stopped(deviceGroup string) bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.global || g.region {
		return true
	}
	group := strings.TrimSpace(deviceGroup)
	if group == "" {
		return false
	}
	_, matched := g.groups[group]
	return matched
}

// ReadOnly 判断平台是否处于只读模式（系统设计 §11.4）。
func (g *Guard) ReadOnly() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.readOnly
}

// Shedding 判断当前区域是否处于单区域摘流状态（系统设计 §11.4）。
func (g *Guard) Shedding() bool {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.shedding
}

// Status 返回当前本地生效状态快照。
func (g *Guard) Status() Status {
	g.mu.RLock()
	defer g.mu.RUnlock()
	groups := make([]string, 0, len(g.groups))
	for group := range g.groups {
		groups = append(groups, group)
	}
	sort.Strings(groups)
	active := append([]Stop(nil), g.active...)
	status := Status{
		Stopped:      g.global || g.region || len(groups) > 0,
		Global:       g.global,
		Region:       g.region,
		DeviceGroups: groups,
		ReadOnly:     g.readOnly,
		Shedding:     g.shedding,
		Active:       active,
		LastError:    g.lastErr,
	}
	if !g.lastSync.IsZero() {
		synced := g.lastSync
		status.LastSyncAt = &synced
	}
	return status
}

// HTTPClient 从控制面拉取当前租户/区域急停开关。
type HTTPClient struct {
	BaseURL  string
	TenantID string
	RegionID string
	APIKey   string
	Client   *http.Client
	Now      func() time.Time
}

func NewHTTPClient(baseURL, tenantID, regionID string, timeout time.Duration) *HTTPClient {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &HTTPClient{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		TenantID: strings.TrimSpace(tenantID),
		RegionID: strings.TrimSpace(regionID),
		Client:   &http.Client{Timeout: timeout},
		Now:      time.Now,
	}
}

type statusPayload struct {
	Items      []Stop `json:"items"`
	ReadOnly   bool   `json:"readOnly"`
	RegionShed bool   `json:"regionShed"`
}

// Fetch 拉取并校验控制面急停状态；非 2xx 或非法响应返回错误。
func (c *HTTPClient) Fetch(ctx context.Context) (Snapshot, error) {
	if c == nil || strings.TrimSpace(c.BaseURL) == "" ||
		strings.TrimSpace(c.TenantID) == "" || strings.TrimSpace(c.RegionID) == "" {
		return Snapshot{}, errors.New("emergency: control plane url, tenant and region are required")
	}
	endpoint := c.BaseURL + "/api/v1/control/emergency-stop"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Snapshot{}, fmt.Errorf("emergency: build request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Tenant-Id", c.TenantID)
	request.Header.Set("X-Region-Id", c.RegionID)
	request.Header.Set("X-User-Id", "data-plane-emergency-stop")
	request.Header.Set("X-Roles", "ADMIN")
	request.Header.Set("X-Request-Id", "emergency-stop-sync")
	controlplaneclient.ApplyAPIKey(request, c.APIKey)
	observability.InjectHTTP(request.Header, observability.TraceID(ctx))
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return Snapshot{}, fmt.Errorf("emergency: fetch emergency stop: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return Snapshot{}, fmt.Errorf("emergency: read response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Snapshot{}, fmt.Errorf("emergency: control plane HTTP %d: %s",
			response.StatusCode, strings.TrimSpace(string(body)))
	}
	var payload statusPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return Snapshot{}, fmt.Errorf("emergency: decode response: %w", err)
	}
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	return Snapshot{
		Stops:     payload.Items,
		ReadOnly:  payload.ReadOnly,
		Shedding:  payload.RegionShed,
		FetchedAt: now().UTC(),
	}, nil
}

// ReadOnlyMiddleware 在只读模式生效时冻结数据面 HTTP 写接口（§11.4），返回 503 READ_ONLY_MODE；
// 查询接口与健康检查保持可用，采集管线数据流不受此中间件影响。
func ReadOnlyMiddleware(next http.Handler, guard *Guard) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if guard != nil && guard.ReadOnly() && isMutatingMethod(r.Method) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":      "READ_ONLY_MODE",
				"message":   "系统处于只读模式，写操作已暂停",
				"details":   []any{},
				"traceId":   "",
				"retryable": true,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isMutatingMethod(method string) bool {
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	default:
		return true
	}
}

// Syncer 周期同步急停开关；默认每 2 秒拉取一次，满足 10 秒内生效要求。
type Syncer struct {
	client   *HTTPClient
	guard    *Guard
	interval time.Duration
	onChange func(Status)
	onError  func(error)
}

type SyncOptions struct {
	Client   *HTTPClient
	Guard    *Guard
	Interval time.Duration
	OnChange func(Status)
	OnError  func(error)
}

func NewSyncer(options SyncOptions) (*Syncer, error) {
	if options.Client == nil || options.Guard == nil {
		return nil, errors.New("emergency: syncer requires client and guard")
	}
	interval := options.Interval
	if interval <= 0 {
		interval = 2 * time.Second
	}
	return &Syncer{
		client:   options.Client,
		guard:    options.Guard,
		interval: interval,
		onChange: options.OnChange,
		onError:  options.OnError,
	}, nil
}

// SyncOnce 执行一次同步；失败时保留上一生效状态并返回错误。
func (s *Syncer) SyncOnce(ctx context.Context) (bool, error) {
	snapshot, err := s.client.Fetch(ctx)
	if err != nil {
		s.guard.MarkSyncError(err)
		return false, err
	}
	changed := s.guard.Update(snapshot)
	return changed, nil
}

// Run 立即执行一次同步后按周期运行，直到 ctx 取消。
func (s *Syncer) Run(ctx context.Context) error {
	sync := func() {
		changed, err := s.SyncOnce(ctx)
		if err != nil {
			if ctx.Err() == nil && s.onError != nil {
				s.onError(err)
			}
			return
		}
		if changed && s.onChange != nil {
			s.onChange(s.guard.Status())
		}
	}
	sync()
	ticker := time.NewTicker(s.interval)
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

// NewStatusHandler 返回数据面本地急停状态端点 GET /api/v1/control/emergency-stop/status。
func NewStatusHandler(guard *Guard) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMethodNotAllowed)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": "VAL_405", "message": "仅支持 GET",
			})
			return
		}
		status := Status{}
		if guard != nil {
			status = guard.Status()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(status)
	})
}

func sanitizeError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.TrimSpace(err.Error())
	runes := []rune(message)
	if len(runes) > 300 {
		return string(runes[:300])
	}
	return message
}

func sameStringSet(a, b map[string]struct{}) bool {
	if len(a) != len(b) {
		return false
	}
	for key := range a {
		if _, ok := b[key]; !ok {
			return false
		}
	}
	return true
}

func sameZeroUUID(value string) bool {
	if value == "" {
		return false
	}
	for _, char := range value {
		if char != '0' && char != '-' {
			return false
		}
	}
	return true
}
