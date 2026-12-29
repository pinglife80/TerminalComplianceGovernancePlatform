package autonomy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/tcgp/data-plane/internal/controlplaneclient"
)

const maxDesiredResponseBytes = 2 << 20

// ControlPlaneDesiredSource 从中心控制面拉取期望规则状态。
// 中心不可达或返回非 2xx 时返回错误，由 Reconciler 保持缓存并累计失败次数。
type ControlPlaneDesiredSource struct {
	BaseURL  string
	TenantID string
	RegionID string
	APIKey   string
	Client   *http.Client
	Now      func() time.Time
}

// NewControlPlaneDesiredSource 创建中心期望状态来源，默认请求超时 3 秒。
func NewControlPlaneDesiredSource(baseURL, tenantID, regionID string) *ControlPlaneDesiredSource {
	return &ControlPlaneDesiredSource{
		BaseURL:  strings.TrimRight(baseURL, "/"),
		TenantID: tenantID,
		RegionID: regionID,
		Client:   &http.Client{Timeout: 3 * time.Second},
		Now:      time.Now,
	}
}

type desiredStateResponse struct {
	TenantID string `json:"tenantId"`
	RegionID string `json:"regionId"`
	Releases []struct {
		RuleID         string `json:"ruleId"`
		RuleVersion    int    `json:"ruleVersion"`
		DesiredVersion int64  `json:"desiredVersion"`
		Checksum       string `json:"checksum"`
		Status         string `json:"status"`
	} `json:"releases"`
}

// Fetch 读取控制面 /api/v1/rules:desired-state 并转换为版本化规则摘要快照。
func (s *ControlPlaneDesiredSource) Fetch(ctx context.Context) (Snapshot, error) {
	if strings.TrimSpace(s.BaseURL) == "" || strings.TrimSpace(s.TenantID) == "" || strings.TrimSpace(s.RegionID) == "" {
		return Snapshot{}, errors.New("autonomy: control plane url, tenant and region are required")
	}
	client := s.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	endpoint := s.BaseURL + "/api/v1/rules:desired-state"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Snapshot{}, fmt.Errorf("autonomy: build desired-state request: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("X-Tenant-Id", s.TenantID)
	request.Header.Set("X-Region-Id", s.RegionID)
	request.Header.Set("X-User-Id", "data-plane-autonomy")
	request.Header.Set("X-Roles", "ADMIN")
	request.Header.Set("X-Request-Id", "autonomy-reconcile")
	controlplaneclient.ApplyAPIKey(request, s.APIKey)
	response, err := client.Do(request)
	if err != nil {
		return Snapshot{}, fmt.Errorf("autonomy: fetch desired-state: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Snapshot{}, fmt.Errorf("autonomy: center desired-state returned HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxDesiredResponseBytes))
	if err != nil {
		return Snapshot{}, fmt.Errorf("autonomy: read desired-state: %w", err)
	}
	var payload desiredStateResponse
	if err := json.Unmarshal(data, &payload); err != nil {
		return Snapshot{}, fmt.Errorf("autonomy: decode desired-state: %w", err)
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now().UTC()
	}
	snapshot := Snapshot{
		Rules:      make([]RuleState, 0, len(payload.Releases)),
		CapturedAt: now,
	}
	for _, release := range payload.Releases {
		ruleID := strings.TrimSpace(release.RuleID)
		if ruleID == "" {
			continue
		}
		if release.DesiredVersion > snapshot.Version {
			snapshot.Version = release.DesiredVersion
		}
		snapshot.Rules = append(snapshot.Rules, RuleState{
			RuleID:      ruleID,
			RuleVersion: release.RuleVersion,
			Checksum:    release.Checksum,
		})
	}
	sort.Slice(snapshot.Rules, func(i, j int) bool {
		return snapshot.Rules[i].RuleID < snapshot.Rules[j].RuleID
	})
	snapshot.Checksum = rulesChecksum(snapshot.Rules)
	return snapshot, nil
}

// FileActualSource 读取区域本地记录的实际生效规则快照（JSON）。
// 文件尚不存在时视为尚未应用任何规则；其他读取/解析错误返回失败。
type FileActualSource struct {
	Path string
	Now  func() time.Time
}

func NewFileActualSource(path string) *FileActualSource {
	return &FileActualSource{Path: path, Now: time.Now}
}

func (s *FileActualSource) Current(ctx context.Context) (Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return Snapshot{}, err
	}
	if strings.TrimSpace(s.Path) == "" {
		return Snapshot{}, errors.New("autonomy: actual snapshot path is required")
	}
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now().UTC()
		if s.Now != nil {
			now = s.Now().UTC()
		}
		return Snapshot{Rules: []RuleState{}, CapturedAt: now}, nil
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("autonomy: read actual snapshot: %w", err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("autonomy: decode actual snapshot: %w", err)
	}
	snapshot = snapshot.Clone()
	if snapshot.Rules == nil {
		snapshot.Rules = []RuleState{}
	}
	sort.Slice(snapshot.Rules, func(i, j int) bool {
		return snapshot.Rules[i].RuleID < snapshot.Rules[j].RuleID
	})
	if snapshot.CapturedAt.IsZero() && s.Now != nil {
		snapshot.CapturedAt = s.Now().UTC()
	}
	return snapshot, nil
}

func rulesChecksum(rules []RuleState) string {
	digest := sha256.New()
	for _, rule := range rules {
		_, _ = digest.Write([]byte(rule.RuleID))
		_, _ = digest.Write([]byte("|"))
		_, _ = digest.Write([]byte(strconv.Itoa(rule.RuleVersion)))
		_, _ = digest.Write([]byte("|"))
		_, _ = digest.Write([]byte(rule.Checksum))
		_, _ = digest.Write([]byte("\n"))
	}
	return hex.EncodeToString(digest.Sum(nil))
}
