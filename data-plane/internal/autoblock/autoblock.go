// Package autoblock 实现自动拉黑触发链路（FR-POL-05、系统设计 §5.6）：
// 合规失败、威胁检测规则与显式开启的行为异常触发名单自动写入，记录来源与到期时间，
// 并通过 lists.Service 写区域审计链。行为异常默认只告警（FR-AI-04），自动拉黑需显式开启。
package autoblock

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tcgp/data-plane/internal/behavior"
	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/lists"
)

const (
	defaultField = "ip"
	defaultTTL   = 24 * time.Hour
	maxTTL       = 30 * 24 * time.Hour
	actorName    = "auto-block"
	writeTimeout = 2 * time.Second
)

// Config 是自动拉黑配置；由 main 从环境变量解析后传入。
type Config struct {
	Enabled            bool
	ListID             string
	Field              string
	TTL                time.Duration
	Compliance         bool
	ThreatRulePrefixes []string
	BehaviorAnomaly    bool
}

// ParseConfig 规范化并校验配置：启用时要求名单 ID、字段为 ip/mac、TTL 在 1m..30d。
func ParseConfig(listID, field string, ttl time.Duration, compliance bool, threatRules string, behaviorAnomaly, enabled bool) (Config, error) {
	normalizedField := strings.ToLower(strings.TrimSpace(field))
	if normalizedField == "" {
		normalizedField = defaultField
	}
	if normalizedField != "ip" && normalizedField != "mac" {
		return Config{}, fmt.Errorf("autoblock: field must be ip or mac, got %q", field)
	}
	if ttl <= 0 {
		ttl = defaultTTL
	}
	if ttl < time.Minute || ttl > maxTTL {
		return Config{}, fmt.Errorf("autoblock: ttl must be between 1m and 30d, got %s", ttl)
	}
	prefixes := make([]string, 0, 4)
	for _, item := range strings.Split(threatRules, ",") {
		trimmed := strings.TrimSpace(item)
		if trimmed != "" {
			prefixes = append(prefixes, trimmed)
		}
	}
	config := Config{
		Enabled: enabled, ListID: strings.TrimSpace(listID), Field: normalizedField,
		TTL: ttl, Compliance: compliance, ThreatRulePrefixes: prefixes,
		BehaviorAnomaly: behaviorAnomaly,
	}
	if config.Enabled && config.ListID == "" {
		return Config{}, errors.New("autoblock: list id is required when enabled")
	}
	return config, nil
}

// ListAppender 是自动拉黑写入能力；生产由 *lists.Service 实现。
type ListAppender interface {
	AutoBlockEntry(ctx context.Context, scope lists.Scope, actor, listID string, input lists.EntryInput) (lists.BatchResult, error)
}

// Stats 是自动拉黑运行计数。
type Stats struct {
	Triggers atomic.Uint64
	Applied  atomic.Uint64
	Skipped  atomic.Uint64
	Errors   atomic.Uint64
}

// Snapshot 返回统计快照。
type Snapshot struct {
	Triggers uint64 `json:"triggers"`
	Applied  uint64 `json:"applied"`
	Skipped  uint64 `json:"skipped"`
	Errors   uint64 `json:"errors"`
}

func (s *Stats) Snapshot() Snapshot {
	if s == nil {
		return Snapshot{}
	}
	return Snapshot{
		Triggers: s.Triggers.Load(), Applied: s.Applied.Load(),
		Skipped: s.Skipped.Load(), Errors: s.Errors.Load(),
	}
}

// Service 将检测结果与行为异常转换为名单自动拉黑条目。
type Service struct {
	cfg      Config
	appender ListAppender
	tenantID string
	regionID string
	logger   *log.Logger
	now      func() time.Time
	stats    Stats
	logMu    sync.Mutex
	lastLog  int64
}

// NewService 校验依赖并创建自动拉黑服务。
func NewService(cfg Config, appender ListAppender, tenantID, regionID string, logger *log.Logger, now func() time.Time) (*Service, error) {
	if cfg.Enabled {
		if appender == nil {
			return nil, errors.New("autoblock: list appender is required when enabled")
		}
		if strings.TrimSpace(cfg.ListID) == "" {
			return nil, errors.New("autoblock: list id is required when enabled")
		}
		if strings.TrimSpace(tenantID) == "" || strings.TrimSpace(regionID) == "" {
			return nil, errors.New("autoblock: tenant and region are required")
		}
	}
	if logger == nil {
		logger = log.Default()
	}
	if now == nil {
		now = time.Now
	}
	return &Service{
		cfg: cfg, appender: appender, tenantID: tenantID, regionID: regionID,
		logger: logger, now: now,
	}, nil
}

// Stats 返回自动拉黑统计指针（只读用途通过 Snapshot）。
func (s *Service) Stats() *Stats {
	if s == nil {
		return nil
	}
	return &s.stats
}

// ObserveResults 实现 detection.ResultObserver：仅对 FAIL 结果按策略自动拉黑。
func (s *Service) ObserveResults(ctx context.Context, event ingest.NormalizedEvent, results []detection.Result) {
	if s == nil || !s.cfg.Enabled {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	for _, result := range results {
		if result.Verdict != detection.VerdictFail {
			continue
		}
		source, ok := s.classify(result.RuleID)
		if !ok {
			s.stats.Skipped.Add(1)
			continue
		}
		value, ok := extractValue(s.cfg.Field, event.DeviceKeys)
		if !ok {
			s.stats.Skipped.Add(1)
			continue
		}
		reason := fmt.Sprintf("auto-block: trigger=%s rule=%s ruleVersion=%s result=%s",
			source, result.RuleID, result.RuleVersion, result.ResultID)
		s.apply(ctx, source, value, reason)
	}
}

// ObserveAnomaly 接收行为基线异常告警；仅显式启用 BehaviorAnomaly 时自动拉黑（FR-AI-04 默认只告警）。
func (s *Service) ObserveAnomaly(ctx context.Context, alert behavior.AnomalyAlert) error {
	if s == nil || !s.cfg.Enabled || !s.cfg.BehaviorAnomaly {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	value, ok := extractValue(s.cfg.Field, alert.DeviceKeys)
	if !ok {
		s.stats.Skipped.Add(1)
		return nil
	}
	reason := fmt.Sprintf("auto-block: trigger=%s model=%s@v%d score=%.4f",
		lists.SourceAnomaly, alert.ModelName, alert.ModelVersion, alert.Score)
	s.apply(ctx, lists.SourceAnomaly, value, reason)
	return nil
}

func (s *Service) classify(ruleID string) (string, bool) {
	ruleID = strings.TrimSpace(ruleID)
	for _, prefix := range s.cfg.ThreatRulePrefixes {
		if prefix != "" && strings.HasPrefix(ruleID, prefix) {
			return lists.SourceThreat, true
		}
	}
	if s.cfg.Compliance {
		return lists.SourceCompliance, true
	}
	return "", false
}

func (s *Service) apply(ctx context.Context, source, value, reason string) {
	s.stats.Triggers.Add(1)
	if len([]rune(reason)) > 500 {
		reason = string([]rune(reason)[:500])
	}
	expireAt := s.now().UTC().Add(s.cfg.TTL)
	opCtx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	result, err := s.appender.AutoBlockEntry(opCtx,
		lists.Scope{TenantID: s.tenantID, RegionID: s.regionID},
		actorName, s.cfg.ListID, lists.EntryInput{
			Value: value, Source: source, Reason: reason, ExpireAt: &expireAt,
		})
	if err != nil {
		s.stats.Errors.Add(1)
		s.logRateLimited("autoblock write failed source=%s list=%s err=%v", source, s.cfg.ListID, err)
		return
	}
	if result.Failed > 0 {
		s.stats.Errors.Add(1)
		s.logRateLimited("autoblock entry rejected source=%s list=%s failed=%d", source, s.cfg.ListID, result.Failed)
		return
	}
	if result.Created > 0 || result.Updated > 0 {
		s.stats.Applied.Add(1)
	}
}

func (s *Service) logRateLimited(format string, args ...any) {
	window := s.now().Unix() / 30
	s.logMu.Lock()
	should := s.lastLog != window
	if should {
		s.lastLog = window
	}
	s.logMu.Unlock()
	if should {
		s.logger.Printf(format, args...)
	}
}

func extractValue(field string, keys []ingest.DeviceKey) (string, bool) {
	switch field {
	case "mac":
		for _, key := range keys {
			if key.Type == "mac" && key.Priority > 0 {
				value := strings.TrimSpace(key.Value)
				if value != "" {
					return value, true
				}
			}
		}
	case "ip":
		for _, key := range keys {
			switch key.Type {
			case "ip":
				if ip := strings.TrimSpace(key.Value); net.ParseIP(ip) != nil {
					return ip, true
				}
			case "ip_hostname":
				parts := strings.SplitN(key.Value, "|", 2)
				if len(parts) == 2 {
					ip := strings.TrimSpace(parts[0])
					if net.ParseIP(ip) != nil {
						return ip, true
					}
				}
			}
		}
	}
	return "", false
}
