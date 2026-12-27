package rulesync

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/normalize"
)

const (
	stateVersion       = 1
	defaultInterval    = 30 * time.Second
	statusDistributing = "DISTRIBUTING"
	statusAcked        = "ACKED"
	statusActive       = "ACTIVE"
	statusPaused       = "PAUSED"
	statusFailed       = "FAILED"
	statusDisabled     = "DISABLED"
)

// RuleApplier 是规则热更新目标（由 detection.Engine 实现）。
type RuleApplier interface {
	ReplaceRules(rules []*detection.CompiledRule)
}

// PolicyApplier 是策略热更新目标（由 detection.Engine 实现）；未实现时仅记录状态不替换策略。
type PolicyApplier interface {
	ReplacePolicies(policies []*detection.CompiledPolicy)
}

// MappingApplier 是标准化映射配置热更新目标（由 normalize.Registry 实现，系统设计 §5.2）。
type MappingApplier interface {
	ReplaceMappings(mappings []normalize.Mapping) error
}

// Rejection 是规则/策略/配置期望项校验失败事件；保留上一已生效版本并告警（系统设计 §5.4）。
type Rejection struct {
	Kind       string
	ResourceID string
	Version    int64
	Reason     string
	At         time.Time
}

// AlertSink 接收规则/策略/配置同步校验失败事件并写入统一告警中心。
type AlertSink interface {
	ReportSyncRejection(ctx context.Context, rejection Rejection) error
}

const (
	RejectionKindRuleCompile = "RULE_COMPILE_FAILED"
	RejectionKindPolicySync  = "POLICY_SYNC_REJECTED"
	RejectionKindConfigSync  = "CONFIG_SYNC_REJECTED"
)

// Options 是规则同步 Worker 的配置。
type Options struct {
	Client             *Client
	Applier            RuleApplier
	BaseRules          []*detection.CompiledRule
	StatePath          string
	ActualSnapshotPath string
	Alerts             AlertSink
	Mappings           MappingApplier
	Now                func() time.Time
	Logger             *log.Logger
}

type appliedRuleState struct {
	RuleID         string          `json:"ruleId"`
	RuleVersion    int             `json:"ruleVersion"`
	DesiredVersion int64           `json:"desiredVersion"`
	Checksum       string          `json:"checksum"`
	Status         string          `json:"status"`
	RawRule        json.RawMessage `json:"rule"`
	RolloutMode    string          `json:"rolloutMode,omitempty"`
	CanaryPercent  int             `json:"canaryPercent,omitempty"`
	EffectiveFrom  *time.Time      `json:"effectiveFrom,omitempty"`
	EffectiveUntil *time.Time      `json:"effectiveUntil,omitempty"`
	AppliedAt      time.Time       `json:"appliedAt"`
}

type ackState struct {
	DesiredVersion int64  `json:"desiredVersion"`
	ActualVersion  int    `json:"actualVersion"`
	Outcome        string `json:"outcome"`
	Checksum       string `json:"checksum"`
}

type appliedPolicyState struct {
	PolicyID    string          `json:"policyId"`
	DeviceGroup string          `json:"deviceGroup"`
	Version     int             `json:"version"`
	RawPolicy   json.RawMessage `json:"policy"`
	AppliedAt   time.Time       `json:"appliedAt"`
}

type appliedConfigState struct {
	ConfigID       string          `json:"configId"`
	Type           string          `json:"type"`
	Scope          string          `json:"scope"`
	Version        int             `json:"version"`
	Checksum       string          `json:"checksum"`
	ContentRef     string          `json:"contentRef"`
	RolloutMode    string          `json:"rolloutMode,omitempty"`
	CanaryPercent  *int            `json:"canaryPercent,omitempty"`
	RolloutSummary string          `json:"rolloutSummary,omitempty"`
	EffectiveFrom  *time.Time      `json:"effectiveFrom,omitempty"`
	EffectiveUntil *time.Time      `json:"effectiveUntil,omitempty"`
	RawContent     json.RawMessage `json:"content"`
	AppliedAt      time.Time       `json:"appliedAt"`
}

type persistedState struct {
	Version   int                           `json:"version"`
	Applied   map[string]appliedRuleState   `json:"applied"`
	Previous  map[string]appliedRuleState   `json:"previous,omitempty"`
	Acked     map[string]ackState           `json:"acked"`
	Policies  map[string]appliedPolicyState `json:"policies,omitempty"`
	Configs   map[string]appliedConfigState `json:"configs,omitempty"`
	ConfigAck string                        `json:"configAck,omitempty"`
}

type actualRuleSnapshot struct {
	RuleID      string `json:"ruleId"`
	RuleVersion int    `json:"ruleVersion"`
	Checksum    string `json:"checksum"`
}

type actualConfigSnapshot struct {
	ConfigID       string `json:"configId"`
	Type           string `json:"type"`
	Scope          string `json:"scope"`
	Version        int    `json:"version"`
	Checksum       string `json:"checksum"`
	ContentRef     string `json:"contentRef"`
	RolloutMode    string `json:"rolloutMode,omitempty"`
	CanaryPercent  *int   `json:"canaryPercent,omitempty"`
	RolloutSummary string `json:"rolloutSummary,omitempty"`
}

type actualPolicySnapshot struct {
	PolicyID    string `json:"policyId"`
	DeviceGroup string `json:"deviceGroup"`
	Version     int    `json:"version"`
}

type actualSnapshotFile struct {
	Version    int64                  `json:"version"`
	Checksum   string                 `json:"checksum,omitempty"`
	Rules      []actualRuleSnapshot   `json:"rules"`
	Policies   []actualPolicySnapshot `json:"policies"`
	Configs    []actualConfigSnapshot `json:"configs"`
	CapturedAt time.Time              `json:"capturedAt"`
}

// Worker 拉取期望状态并把生效规则写入检测引擎、状态文件与区域 actual 快照。
type Worker struct {
	client     *Client
	applier    RuleApplier
	baseRules  map[string]*detection.CompiledRule
	baseOrder  []string
	statePath  string
	actualPath string
	now        func() time.Time
	logger     *log.Logger
	mu         sync.Mutex
	applied    map[string]appliedRuleState
	previous   map[string]appliedRuleState
	acked      map[string]ackState
	policies   map[string]appliedPolicyState
	configs    map[string]appliedConfigState
	alerts     AlertSink
	mappings   MappingApplier
	policyAck  string
	configAck  string
}

// NewWorker 加载并校验本地规则同步状态，立即把“基础规则 + 上次已生效下发规则”装入引擎，
// 保证中心不可达时重启仍按最后生效规则继续检测（离线自治）。
func NewWorker(options Options) (*Worker, error) {
	if options.Client == nil {
		return nil, errors.New("rulesync: client is required")
	}
	if options.Applier == nil {
		return nil, errors.New("rulesync: applier is required")
	}
	if strings.TrimSpace(options.StatePath) == "" || strings.TrimSpace(options.ActualSnapshotPath) == "" {
		return nil, errors.New("rulesync: state path and actual snapshot path are required")
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	logger := options.Logger
	if logger == nil {
		logger = log.Default()
	}
	worker := &Worker{
		client: options.Client, applier: options.Applier,
		baseRules: make(map[string]*detection.CompiledRule, len(options.BaseRules)),
		statePath: options.StatePath, actualPath: options.ActualSnapshotPath,
		now: now, logger: logger,
		applied: make(map[string]appliedRuleState), previous: make(map[string]appliedRuleState),
		acked: make(map[string]ackState), policies: make(map[string]appliedPolicyState),
		configs: make(map[string]appliedConfigState), alerts: options.Alerts,
		mappings: options.Mappings,
	}
	for _, rule := range options.BaseRules {
		if rule == nil {
			continue
		}
		worker.baseRules[rule.ID] = rule
		worker.baseOrder = append(worker.baseOrder, rule.ID)
	}
	sort.Strings(worker.baseOrder)
	if err := worker.loadState(); err != nil {
		return nil, err
	}
	rules, err := worker.buildRules(worker.applied)
	if err != nil {
		return nil, err
	}
	worker.applier.ReplaceRules(rules)
	policies, err := worker.compileStoredPolicies(worker.policies)
	if err != nil {
		return nil, err
	}
	if applier, ok := worker.applier.(PolicyApplier); ok {
		applier.ReplacePolicies(policies)
	}
	if worker.mappings != nil {
		if err := worker.applyMappings(worker.configs); err != nil {
			logger.Printf("restore normalization mappings failed: %v", err)
		}
	}
	return worker, nil
}

// applyMappings 将已生效配置中的 NORMALIZATION 映射解析后热切换到标准化注册表。
func (w *Worker) applyMappings(configs map[string]appliedConfigState) error {
	if w.mappings == nil {
		return nil
	}
	keys := make([]string, 0, len(configs))
	for key, item := range configs {
		if strings.ToUpper(strings.TrimSpace(item.Type)) == "NORMALIZATION" && configGloballyEffective(item) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	mappings := make([]normalize.Mapping, 0, len(keys))
	for _, key := range keys {
		item := configs[key]
		mapping, err := normalize.ParseMappingConfig(item.RawContent, item.Scope)
		if err != nil {
			return fmt.Errorf("normalization config %s invalid: %w", key, err)
		}
		mappings = append(mappings, mapping)
	}
	return w.mappings.ReplaceMappings(mappings)
}

// Run 以固定周期同步规则，直到 ctx 结束；单次同步失败只记录日志并保留本地已生效规则。
func (w *Worker) Run(ctx context.Context, interval time.Duration) error {
	if interval <= 0 {
		interval = defaultInterval
	}
	syncOnce := func() {
		if err := w.SyncOnce(ctx); err != nil && ctx.Err() == nil {
			w.logger.Printf("rule sync failed: %v", err)
		}
	}
	syncOnce()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			syncOnce()
		}
	}
}

// SyncOnce 执行一次“拉取期望状态→校验→热更新→持久化 actual/state→ACK”闭环。
func (w *Worker) SyncOnce(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	state, err := w.client.Fetch(ctx)
	if err != nil {
		return err
	}
	now := w.now().UTC()
	releases := make(map[string]DesiredRelease, len(state.Releases))
	for _, release := range state.Releases {
		ruleID := strings.TrimSpace(release.RuleID)
		if ruleID == "" {
			continue
		}
		release.RuleID = ruleID
		releases[ruleID] = release
	}

	newApplied := cloneApplied(w.applied)
	newPrevious := cloneApplied(w.previous)
	newAcked := make(map[string]ackState, len(w.acked))
	for ruleID, item := range w.acked {
		if _, ok := releases[ruleID]; ok {
			newAcked[ruleID] = item
		}
	}
	pendingAcks := make(map[string]ackState)
	compiledCache := make(map[string]*detection.CompiledRule)

	// 中心已不再下发某规则时，撤销本地下发覆盖，回退到基础规则（若存在）。
	for ruleID := range newApplied {
		if _, ok := releases[ruleID]; !ok {
			delete(newApplied, ruleID)
			delete(newPrevious, ruleID)
		}
	}

	ruleIDs := make([]string, 0, len(releases))
	for ruleID := range releases {
		ruleIDs = append(ruleIDs, ruleID)
	}
	sort.Strings(ruleIDs)

	for _, ruleID := range ruleIDs {
		release := releases[ruleID]
		status := strings.ToUpper(strings.TrimSpace(release.Status))
		existing, hasExisting := newApplied[ruleID]

		switch status {
		case statusDisabled:
			// FR-DET-02 显式停用：卸载本地下发规则并回退到基础规则（若存在），回报 DISABLED ACK。
			delete(newApplied, ruleID)
			delete(newPrevious, ruleID)
			actualVersion := 0
			if base, ok := w.baseRules[ruleID]; ok {
				actualVersion = base.Version
			}
			pendingAcks[ruleID] = ackState{
				DesiredVersion: release.DesiredVersion,
				ActualVersion:  actualVersion,
				Outcome:        statusDisabled,
				Checksum:       release.Checksum,
			}
			continue
		case statusPaused, statusFailed:
			// 暂停/失败发布保持上一已生效版本（若存在），不回退检测能力；ACK 状态由控制面维护。
			continue
		case statusDistributing, statusAcked, statusActive:
		default:
			continue
		}
		if release.EffectiveFrom != nil && now.Before(release.EffectiveFrom.UTC()) {
			// 定时发布尚未到生效时间：保留当前版本，不提前 ACK。
			continue
		}
		if release.EffectiveUntil != nil && !now.Before(release.EffectiveUntil.UTC()) {
			// 生效窗口已过期：回退到上一版本（或基础规则），并上报超出窗口。
			if prev, ok := newPrevious[ruleID]; ok {
				newApplied[ruleID] = prev
				delete(newPrevious, ruleID)
			} else {
				delete(newApplied, ruleID)
			}
			actualVersion := 0
			if fallback, ok := newApplied[ruleID]; ok {
				actualVersion = fallback.RuleVersion
			} else if base, ok := w.baseRules[ruleID]; ok {
				actualVersion = base.Version
			}
			pendingAcks[ruleID] = ackState{
				DesiredVersion: release.DesiredVersion,
				ActualVersion:  actualVersion,
				Outcome:        "EXPIRED",
				Checksum:       release.Checksum,
			}
			continue
		}

		compiled, failure := w.compileRelease(release)
		if failure != "" {
			w.logger.Printf("rule sync reject rule=%s desiredVersion=%d reason=%s", ruleID, release.DesiredVersion, failure)
			w.reportRejection(ctx, Rejection{
				Kind: RejectionKindRuleCompile, ResourceID: ruleID,
				Version: release.DesiredVersion, Reason: failure, At: now,
			})
			pendingAcks[ruleID] = ackState{
				DesiredVersion: release.DesiredVersion,
				ActualVersion:  existing.RuleVersion,
				Outcome:        statusFailed,
				Checksum:       release.Checksum,
			}
			continue
		}
		compiledCache[ruleID] = compiled

		canaryPercent := 0
		if release.CanaryPercent != nil {
			canaryPercent = *release.CanaryPercent
		}
		candidate := appliedRuleState{
			RuleID: release.RuleID, RuleVersion: release.RuleVersion,
			DesiredVersion: release.DesiredVersion, Checksum: release.Checksum,
			Status: status, RawRule: append(json.RawMessage(nil), release.Rule...),
			RolloutMode: release.RolloutMode, CanaryPercent: canaryPercent,
			EffectiveFrom: cloneTime(release.EffectiveFrom), EffectiveUntil: cloneTime(release.EffectiveUntil),
			AppliedAt: existing.AppliedAt,
		}
		sameApplied := hasExisting && sameAppliedRelease(existing, candidate)
		if !sameApplied {
			if hasExisting && (existing.RuleVersion != candidate.RuleVersion || existing.Checksum != candidate.Checksum) {
				newPrevious[ruleID] = existing
			}
			candidate.AppliedAt = now
			newApplied[ruleID] = candidate
		}
		pendingAcks[ruleID] = ackState{
			DesiredVersion: release.DesiredVersion,
			ActualVersion:  release.RuleVersion,
			Outcome:        "SUCCESS",
			Checksum:       release.Checksum,
		}
	}

	rules, err := w.buildRulesWithCache(newApplied, compiledCache)
	if err != nil {
		return err
	}
	w.applier.ReplaceRules(rules)
	w.applied = newApplied
	w.previous = newPrevious

	newPolicies, compiledPolicies, policyErr := w.resolvePolicies(state.Policies, now)
	if policyErr != nil {
		// 策略期望项非法时保留上一已生效策略，不影响规则同步。
		w.logger.Printf("policy sync reject: %v", policyErr)
		w.reportRejection(ctx, Rejection{
			Kind: RejectionKindPolicySync, ResourceID: "desired-policies",
			Reason: policyErr.Error(), At: now,
		})
	} else {
		if applier, ok := w.applier.(PolicyApplier); ok {
			applier.ReplacePolicies(compiledPolicies)
		}
		w.policies = newPolicies
	}

	newConfigs := w.resolveConfigs(ctx, state.Configs, now)
	if w.mappings != nil {
		if err := w.applyMappings(newConfigs); err != nil {
			w.logger.Printf("normalization mapping apply failed: %v", err)
			w.reportRejection(ctx, Rejection{
				Kind: RejectionKindConfigSync, ResourceID: "normalization-mappings",
				Reason: err.Error(), At: now,
			})
			newConfigs = w.configs
		}
	}
	w.configs = newConfigs

	if err := w.persistActual(now); err != nil {
		return err
	}
	if err := w.persistState(newAcked); err != nil {
		return err
	}

	var ackErrors []error
	ackIDs := make([]string, 0, len(pendingAcks))
	for ruleID := range pendingAcks {
		ackIDs = append(ackIDs, ruleID)
	}
	sort.Strings(ackIDs)
	for _, ruleID := range ackIDs {
		pending := pendingAcks[ruleID]
		if current, ok := newAcked[ruleID]; ok && current == pending {
			continue
		}
		release := releases[ruleID]
		desired := pending.DesiredVersion
		ack := AckRequest{
			RuleID: ruleID, DesiredVersion: &desired, ActualVersion: pending.ActualVersion,
			Outcome: pending.Outcome, Checksum: pending.Checksum,
		}
		key := ackKey(ruleID, desired, pending.Outcome, pending.ActualVersion)
		if err := w.client.Ack(ctx, ack, key); err != nil {
			ackErrors = append(ackErrors, err)
			continue
		}
		newAcked[ruleID] = pending
		if release.RuleID == "" {
			continue
		}
	}
	w.acked = newAcked
	if err := w.persistState(newAcked); err != nil {
		return err
	}
	w.ackAppliedPolicies(ctx)
	w.ackAppliedConfigs(ctx)
	return errors.Join(ackErrors...)
}

// ackAppliedPolicies 向中心上报当前区域实际生效策略版本（FR-GOV-05 对账）；
// 上报失败不阻塞规则同步，下一周期会按幂等键重试。
func (w *Worker) ackAppliedPolicies(ctx context.Context) {
	keys := make([]string, 0, len(w.policies))
	for key := range w.policies {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	items := make([]PolicyAckItem, 0, len(keys))
	var signature strings.Builder
	for _, key := range keys {
		item := w.policies[key]
		items = append(items, PolicyAckItem{
			PolicyID: item.PolicyID, DeviceGroup: item.DeviceGroup, Version: item.Version,
		})
		signature.WriteString(item.PolicyID)
		signature.WriteString("|")
		signature.WriteString(item.DeviceGroup)
		signature.WriteString("|")
		signature.WriteString(strconv.Itoa(item.Version))
		signature.WriteString("\n")
	}
	signatureValue := signature.String()
	if len(w.policies) == 0 {
		signatureValue = "<empty>"
	}
	if signatureValue == w.policyAck {
		return
	}
	sum := sha256.Sum256([]byte("policy-ack|" + w.client.RegionID + "|" + signatureValue))
	key := "policy-ack-" + hex.EncodeToString(sum[:12])
	if err := w.client.AckPolicies(ctx, PolicyAckRequest{Items: items}, key); err != nil {
		w.logger.Printf("policy ack failed: %v", err)
		return
	}
	w.policyAck = signatureValue
}

// ackAppliedConfigs 向中心上报当前区域实际生效配置版本与灰度摘要（FR-GOV-05 对账）；
// 上报失败不阻塞规则同步，下一周期会按幂等键重试。
func (w *Worker) ackAppliedConfigs(ctx context.Context) {
	keys := make([]string, 0, len(w.configs))
	for key := range w.configs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	items := make([]ConfigAckItem, 0, len(keys))
	var signature strings.Builder
	for _, key := range keys {
		item := w.configs[key]
		items = append(items, ConfigAckItem{
			ConfigID: item.ConfigID, Type: item.Type, Scope: item.Scope,
			Version: item.Version, Checksum: item.Checksum,
			RolloutMode: item.RolloutMode, CanaryPercent: cloneInt(item.CanaryPercent),
			RolloutSummary: item.RolloutSummary,
		})
		signature.WriteString(item.Type + "|" + item.Scope + "|" + strconv.Itoa(item.Version) +
			"|" + item.Checksum + "|" + item.RolloutMode + "|" + item.RolloutSummary + "\n")
	}
	signatureValue := signature.String()
	if len(w.configs) == 0 {
		signatureValue = "<empty>"
	}
	if signatureValue == w.configAck {
		return
	}
	sum := sha256.Sum256([]byte("config-ack|" + w.client.RegionID + "|" + signatureValue))
	key := "config-ack-" + hex.EncodeToString(sum[:12])
	if err := w.client.AckConfigs(ctx, ConfigAckRequest{Items: items}, key); err != nil {
		w.logger.Printf("config ack failed: %v", err)
		return
	}
	w.configAck = signatureValue
	if err := w.persistState(w.acked); err != nil {
		w.logger.Printf("persist config ack state failed: %v", err)
	}
}

func cloneInt(value *int) *int {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

// StableConfigBucket 以配置 ID 与设备/设备组摘要做稳定分桶（0-99），重复同步结果一致。
func StableConfigBucket(configID, subject string) int {
	digest := sha256.Sum256([]byte(strings.TrimSpace(configID) + "|" + strings.TrimSpace(subject)))
	return int(binary.BigEndian.Uint64(digest[:8]) % 100)
}

// ConfigRolloutAllows 判断配置灰度/增量比例是否覆盖给定设备或设备组摘要（FR-GOV-05）。
func ConfigRolloutAllows(mode string, percent *int, configID, subject string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(mode))
	if normalized != "CANARY" && normalized != "INCREMENTAL" {
		return true
	}
	if percent == nil || *percent <= 0 {
		return false
	}
	if *percent >= 100 {
		return true
	}
	if strings.TrimSpace(subject) == "" {
		return false
	}
	return StableConfigBucket(configID, subject) < *percent
}

func configScopeGroup(scope string) (string, bool) {
	const prefix = "device-group:"
	trimmed := strings.TrimSpace(scope)
	if len(trimmed) <= len(prefix) || !strings.EqualFold(trimmed[:len(prefix)], prefix) {
		return "", false
	}
	group := strings.TrimSpace(trimmed[len(prefix):])
	if group == "" || group == "*" {
		return "", false
	}
	return group, true
}

func configRolloutSummary(mode string, percent *int, configID, scope string) string {
	normalized := strings.ToUpper(strings.TrimSpace(mode))
	if normalized != "CANARY" && normalized != "INCREMENTAL" {
		return normalized
	}
	pct := 0
	if percent != nil {
		pct = *percent
	}
	if group, ok := configScopeGroup(scope); ok {
		bucket := StableConfigBucket(configID, "group:"+group)
		selected := pct >= 100 || (pct > 0 && bucket < pct)
		return fmt.Sprintf("%s:%d%%;scope=device-group:%s;bucket=%d;selected=%t",
			normalized, pct, group, bucket, selected)
	}
	return fmt.Sprintf("%s:%d%%;bucketing=device", normalized, pct)
}

func configGloballyEffective(item appliedConfigState) bool {
	mode := strings.ToUpper(strings.TrimSpace(item.RolloutMode))
	if mode != "CANARY" && mode != "INCREMENTAL" {
		return true
	}
	if item.CanaryPercent == nil {
		return false
	}
	if *item.CanaryPercent >= 100 {
		return true
	}
	_, groupScoped := configScopeGroup(item.Scope)
	return groupScoped
}

// EffectiveConfigState 是面向设备解析的配置视图（FR-GOV-05）。仅包含作用域匹配且稳定分桶命中的配置。
type EffectiveConfigState struct {
	ConfigID       string          `json:"configId"`
	Type           string          `json:"type"`
	Scope          string          `json:"scope"`
	Version        int             `json:"version"`
	Checksum       string          `json:"checksum"`
	ContentRef     string          `json:"contentRef"`
	RolloutMode    string          `json:"rolloutMode,omitempty"`
	CanaryPercent  *int            `json:"canaryPercent,omitempty"`
	RolloutSummary string          `json:"rolloutSummary,omitempty"`
	Content        json.RawMessage `json:"content"`
	AppliedAt      time.Time       `json:"appliedAt"`
}

// EffectiveConfigsForDevice 按设备/设备组解析当前实际生效的配置版本；灰度/增量按稳定分桶判定。
func (w *Worker) EffectiveConfigsForDevice(deviceIDHash, deviceGroup string) []EffectiveConfigState {
	w.mu.Lock()
	defer w.mu.Unlock()
	keys := make([]string, 0, len(w.configs))
	for key := range w.configs {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	deviceIDHash = strings.TrimSpace(deviceIDHash)
	deviceGroup = strings.TrimSpace(deviceGroup)
	items := make([]EffectiveConfigState, 0, len(keys))
	for _, key := range keys {
		item := w.configs[key]
		subject := "device:" + deviceIDHash
		if group, groupScoped := configScopeGroup(item.Scope); groupScoped {
			if deviceGroup != "" && !strings.EqualFold(group, deviceGroup) {
				continue
			}
			subject = "group:" + group
		}
		if !ConfigRolloutAllows(item.RolloutMode, item.CanaryPercent, item.ConfigID, subject) {
			continue
		}
		items = append(items, EffectiveConfigState{
			ConfigID: item.ConfigID, Type: item.Type, Scope: item.Scope,
			Version: item.Version, Checksum: item.Checksum, ContentRef: item.ContentRef,
			RolloutMode: item.RolloutMode, CanaryPercent: cloneInt(item.CanaryPercent),
			RolloutSummary: item.RolloutSummary,
			Content:        append(json.RawMessage(nil), item.RawContent...),
			AppliedAt:      item.AppliedAt,
		})
	}
	return items
}

func (w *Worker) reportRejection(ctx context.Context, rejection Rejection) {
	if w.alerts == nil {
		return
	}
	if rejection.At.IsZero() {
		rejection.At = w.now().UTC()
	}
	if err := w.alerts.ReportSyncRejection(ctx, rejection); err != nil {
		w.logger.Printf("rule sync alert failed kind=%s resource=%s: %v",
			rejection.Kind, rejection.ResourceID, err)
	}
}

func (w *Worker) compileRelease(release DesiredRelease) (*detection.CompiledRule, string) {
	if len(release.Rule) == 0 || string(release.Rule) == "null" {
		return nil, "rule DSL missing"
	}
	rule, err := detection.ParseRuleJSON(release.Rule)
	if err != nil {
		return nil, "parse DSL failed: " + err.Error()
	}
	if rule.ID != release.RuleID {
		return nil, "rule id mismatch"
	}
	if release.RuleVersion > 0 && rule.Version != release.RuleVersion {
		return nil, "rule version mismatch"
	}
	computed, err := CanonicalChecksum(release.Rule)
	if err != nil {
		return nil, "checksum failed: " + err.Error()
	}
	if !strings.EqualFold(computed, release.Checksum) {
		return nil, "checksum mismatch"
	}
	compiled, err := detection.CompileRuleJSON(release.Rule)
	if err != nil {
		return nil, "compile failed: " + err.Error()
	}
	mode := strings.ToUpper(strings.TrimSpace(release.RolloutMode))
	if mode == "" {
		mode = "FULL"
	}
	compiled.RolloutMode = mode
	if release.CanaryPercent != nil {
		compiled.CanaryPercent = *release.CanaryPercent
	}
	compiled.EffectiveFrom = cloneTime(release.EffectiveFrom)
	compiled.EffectiveUntil = cloneTime(release.EffectiveUntil)
	return compiled, ""
}

func (w *Worker) buildRules(applied map[string]appliedRuleState) ([]*detection.CompiledRule, error) {
	return w.buildRulesWithCache(applied, nil)
}

func (w *Worker) buildRulesWithCache(
	applied map[string]appliedRuleState, cache map[string]*detection.CompiledRule,
) ([]*detection.CompiledRule, error) {
	merged := make(map[string]*detection.CompiledRule, len(w.baseRules)+len(applied))
	for id, rule := range w.baseRules {
		merged[id] = rule
	}
	ids := make([]string, 0, len(applied))
	for id := range applied {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		item := applied[id]
		compiled := cache[id]
		if compiled == nil {
			rule, err := detection.ParseRuleJSON(item.RawRule)
			if err != nil {
				return nil, fmt.Errorf("rulesync: parse persisted rule %s: %w", id, err)
			}
			compiled, err = detection.CompileRuleJSON(item.RawRule)
			if err != nil {
				return nil, fmt.Errorf("rulesync: compile persisted rule %s: %w", id, err)
			}
			if rule.ID != id {
				return nil, fmt.Errorf("rulesync: persisted rule id mismatch %s != %s", rule.ID, id)
			}
			compiled.RolloutMode = item.RolloutMode
			if compiled.RolloutMode == "" {
				compiled.RolloutMode = "FULL"
			}
			compiled.CanaryPercent = item.CanaryPercent
			compiled.EffectiveFrom = cloneTime(item.EffectiveFrom)
			compiled.EffectiveUntil = cloneTime(item.EffectiveUntil)
		}
		merged[id] = compiled
	}
	allIDs := make([]string, 0, len(merged))
	for id := range merged {
		allIDs = append(allIDs, id)
	}
	sort.Strings(allIDs)
	rules := make([]*detection.CompiledRule, 0, len(allIDs))
	for _, id := range allIDs {
		rules = append(rules, merged[id])
	}
	return rules, nil
}

func (w *Worker) persistActual(now time.Time) error {
	ids := make([]string, 0, len(w.applied))
	for id := range w.applied {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	configKeys := make([]string, 0, len(w.configs))
	for key := range w.configs {
		configKeys = append(configKeys, key)
	}
	sort.Strings(configKeys)
	policyKeys := make([]string, 0, len(w.policies))
	for key := range w.policies {
		policyKeys = append(policyKeys, key)
	}
	sort.Strings(policyKeys)
	snapshot := actualSnapshotFile{
		Rules:      make([]actualRuleSnapshot, 0, len(ids)),
		Policies:   make([]actualPolicySnapshot, 0, len(policyKeys)),
		Configs:    make([]actualConfigSnapshot, 0, len(configKeys)),
		CapturedAt: now,
	}
	for _, key := range policyKeys {
		item := w.policies[key]
		snapshot.Policies = append(snapshot.Policies, actualPolicySnapshot{
			PolicyID: item.PolicyID, DeviceGroup: item.DeviceGroup, Version: item.Version,
		})
	}
	for _, key := range configKeys {
		item := w.configs[key]
		snapshot.Configs = append(snapshot.Configs, actualConfigSnapshot{
			ConfigID: item.ConfigID, Type: item.Type, Scope: item.Scope,
			Version: item.Version, Checksum: item.Checksum, ContentRef: item.ContentRef,
			RolloutMode: item.RolloutMode, CanaryPercent: cloneInt(item.CanaryPercent),
			RolloutSummary: item.RolloutSummary,
		})
	}
	var checksumBuilder strings.Builder
	for _, id := range ids {
		item := w.applied[id]
		snapshot.Rules = append(snapshot.Rules, actualRuleSnapshot{
			RuleID: item.RuleID, RuleVersion: item.RuleVersion, Checksum: item.Checksum,
		})
		if item.DesiredVersion > snapshot.Version {
			snapshot.Version = item.DesiredVersion
		}
		checksumBuilder.WriteString(item.RuleID)
		checksumBuilder.WriteString("|")
		checksumBuilder.WriteString(strconv.Itoa(item.RuleVersion))
		checksumBuilder.WriteString("|")
		checksumBuilder.WriteString(item.Checksum)
		checksumBuilder.WriteString("\n")
	}
	sum := sha256.Sum256([]byte(checksumBuilder.String()))
	snapshot.Checksum = hex.EncodeToString(sum[:])
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("rulesync: encode actual snapshot: %w", err)
	}
	return writeFileAtomic(w.actualPath, data)
}

func (w *Worker) loadState() error {
	data, err := os.ReadFile(w.statePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("rulesync: read state: %w", err)
	}
	var state persistedState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("rulesync: decode state: %w", err)
	}
	if state.Version != stateVersion {
		return fmt.Errorf("rulesync: unsupported state version %d", state.Version)
	}
	if state.Applied != nil {
		w.applied = state.Applied
	}
	if state.Previous != nil {
		w.previous = state.Previous
	}
	if state.Acked != nil {
		w.acked = state.Acked
	}
	if state.Policies != nil {
		w.policies = state.Policies
	}
	if state.Configs != nil {
		w.configs = state.Configs
	}
	w.configAck = state.ConfigAck
	return nil
}

// resolveConfigs 校验并解析已发布配置期望项：仅 PUBLISHED 且在生效窗口内生效，
// 校验规范化 checksum；校验失败或未到生效时间保留原已生效版本（不降级到未知配置）。
func (w *Worker) resolveConfigs(
	ctx context.Context, desired []DesiredConfig, now time.Time,
) map[string]appliedConfigState {
	next := make(map[string]appliedConfigState, len(desired))
	keys := make([]string, 0, len(desired))
	byKey := make(map[string]DesiredConfig, len(desired))
	for _, item := range desired {
		configType := strings.ToUpper(strings.TrimSpace(item.Type))
		scope := strings.TrimSpace(item.Scope)
		if configType == "" || scope == "" || item.Version <= 0 {
			continue
		}
		status := strings.ToUpper(strings.TrimSpace(item.Status))
		if status != "" && status != "PUBLISHED" {
			continue
		}
		key := configType + "|" + scope
		if _, exists := byKey[key]; exists {
			continue
		}
		item.Type = configType
		item.Scope = scope
		byKey[key] = item
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		item := byKey[key]
		existing, hasExisting := w.configs[key]
		if item.EffectiveFrom != nil && now.Before(item.EffectiveFrom.UTC()) {
			if hasExisting {
				next[key] = existing
			}
			continue
		}
		if item.EffectiveUntil != nil && !now.Before(item.EffectiveUntil.UTC()) {
			continue
		}
		if len(item.Content) == 0 || string(item.Content) == "null" {
			if hasExisting {
				next[key] = existing
			}
			continue
		}
		computed, err := CanonicalChecksum(item.Content)
		if err != nil || !strings.EqualFold(computed, strings.TrimSpace(item.Checksum)) {
			w.logger.Printf("config sync reject type=%s scope=%s version=%d reason=checksum mismatch",
				item.Type, item.Scope, item.Version)
			w.reportRejection(ctx, Rejection{
				Kind: RejectionKindConfigSync, ResourceID: key,
				Version: int64(item.Version), Reason: "checksum mismatch", At: now,
			})
			if hasExisting {
				next[key] = existing
			}
			continue
		}
		rawContent := append(json.RawMessage(nil), item.Content...)
		if item.Type == "NORMALIZATION" {
			if _, parseErr := normalize.ParseMappingConfig(rawContent, item.Scope); parseErr != nil {
				w.logger.Printf("config sync reject type=%s scope=%s version=%d reason=%v",
					item.Type, item.Scope, item.Version, parseErr)
				w.reportRejection(ctx, Rejection{
					Kind: RejectionKindConfigSync, ResourceID: key,
					Version: int64(item.Version), Reason: parseErr.Error(), At: now,
				})
				if hasExisting {
					next[key] = existing
				}
				continue
			}
		}
		rolloutMode := strings.ToUpper(strings.TrimSpace(item.RolloutMode))
		if rolloutMode == "" {
			rolloutMode = "FULL"
		}
		canary := cloneInt(item.CanaryPercent)
		if rolloutMode == "CANARY" || rolloutMode == "INCREMENTAL" {
			if canary == nil || *canary < 1 || *canary > 100 {
				w.logger.Printf("config sync reject type=%s scope=%s version=%d reason=canaryPercent invalid",
					item.Type, item.Scope, item.Version)
				w.reportRejection(ctx, Rejection{
					Kind: RejectionKindConfigSync, ResourceID: key,
					Version: int64(item.Version), Reason: "canaryPercent 必须在 1-100 之间", At: now,
				})
				if hasExisting {
					next[key] = existing
				}
				continue
			}
		} else if canary != nil {
			w.logger.Printf("config sync reject type=%s scope=%s version=%d reason=canaryPercent not applicable",
				item.Type, item.Scope, item.Version)
			w.reportRejection(ctx, Rejection{
				Kind: RejectionKindConfigSync, ResourceID: key,
				Version: int64(item.Version), Reason: "canaryPercent 仅适用于 CANARY 或 INCREMENTAL", At: now,
			})
			if hasExisting {
				next[key] = existing
			}
			continue
		}
		if group, groupScoped := configScopeGroup(item.Scope); groupScoped {
			if !ConfigRolloutAllows(rolloutMode, canary, item.ConfigID, "group:"+group) {
				// 设备组级灰度未命中：保留原已生效版本，灰度摘要留待选中后回报。
				if hasExisting {
					next[key] = existing
				}
				continue
			}
		}
		appliedAt := now
		if hasExisting && existing.Version == item.Version && existing.Checksum == item.Checksum {
			appliedAt = existing.AppliedAt
		}
		next[key] = appliedConfigState{
			ConfigID: item.ConfigID, Type: item.Type, Scope: item.Scope,
			Version: item.Version, Checksum: strings.ToLower(strings.TrimSpace(item.Checksum)),
			ContentRef: item.ContentRef, RolloutMode: rolloutMode, CanaryPercent: canary,
			RolloutSummary: configRolloutSummary(rolloutMode, canary, item.ConfigID, item.Scope),
			EffectiveFrom:  cloneTime(item.EffectiveFrom), EffectiveUntil: cloneTime(item.EffectiveUntil),
			RawContent: rawContent, AppliedAt: appliedAt,
		}
	}
	return next
}

func (w *Worker) resolvePolicies(
	desired []DesiredPolicy, now time.Time,
) (map[string]appliedPolicyState, []*detection.CompiledPolicy, error) {
	next := make(map[string]appliedPolicyState, len(desired))
	policies := make([]detection.Policy, 0, len(desired))
	for _, item := range desired {
		converted := toDetectionPolicy(item)
		key := strings.TrimSpace(item.PolicyID) + "|" + strings.TrimSpace(item.DeviceGroup)
		if _, exists := next[key]; exists {
			return nil, nil, fmt.Errorf("duplicate policy binding %s", key)
		}
		raw, err := json.Marshal(converted)
		if err != nil {
			return nil, nil, fmt.Errorf("encode policy %s: %w", item.PolicyID, err)
		}
		appliedAt := now
		if existing, ok := w.policies[key]; ok {
			appliedAt = existing.AppliedAt
		}
		next[key] = appliedPolicyState{
			PolicyID: strings.TrimSpace(item.PolicyID), DeviceGroup: strings.TrimSpace(item.DeviceGroup),
			Version: item.Version, RawPolicy: raw, AppliedAt: appliedAt,
		}
		policies = append(policies, converted)
	}
	compiled, err := detection.CompilePolicies(policies)
	if err != nil {
		return nil, nil, err
	}
	return next, compiled, nil
}

func (w *Worker) compileStoredPolicies(
	stored map[string]appliedPolicyState,
) ([]*detection.CompiledPolicy, error) {
	if len(stored) == 0 {
		return []*detection.CompiledPolicy{}, nil
	}
	keys := make([]string, 0, len(stored))
	for key := range stored {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	policies := make([]detection.Policy, 0, len(keys))
	for _, key := range keys {
		item := stored[key]
		var policy detection.Policy
		if err := json.Unmarshal(item.RawPolicy, &policy); err != nil {
			return nil, fmt.Errorf("rulesync: decode persisted policy %s: %w", key, err)
		}
		if strings.TrimSpace(policy.PolicyID) == "" {
			return nil, fmt.Errorf("rulesync: persisted policy %s missing policyId", key)
		}
		policies = append(policies, policy)
	}
	compiled, err := detection.CompilePolicies(policies)
	if err != nil {
		return nil, fmt.Errorf("rulesync: compile persisted policies: %w", err)
	}
	return compiled, nil
}

func toDetectionPolicy(desired DesiredPolicy) detection.Policy {
	riskLevels := make([]detection.RiskLevel, 0, len(desired.MatchRiskLevels))
	for _, level := range desired.MatchRiskLevels {
		riskLevels = append(riskLevels, detection.RiskLevel(strings.ToUpper(strings.TrimSpace(level))))
	}
	var approval *bool
	if desired.RequireApproval != nil {
		value := *desired.RequireApproval
		approval = &value
	}
	var canary *int
	if desired.CanaryPercent != nil {
		value := *desired.CanaryPercent
		canary = &value
	}
	return detection.Policy{
		PolicyID:        strings.TrimSpace(desired.PolicyID),
		Name:            desired.Name,
		Priority:        desired.Priority,
		MatchRuleIDs:    append([]string(nil), desired.MatchRuleIDs...),
		MatchRiskLevels: riskLevels,
		ActionType:      strings.ToUpper(strings.TrimSpace(desired.ActionType)),
		ActionTarget:    strings.TrimSpace(desired.ActionTarget),
		RequireApproval: approval,
		DeviceGroup:     strings.TrimSpace(desired.DeviceGroup),
		EffectiveFrom:   cloneTime(desired.EffectiveFrom),
		EffectiveUntil:  cloneTime(desired.EffectiveUntil),
		Version:         desired.Version,
		UpdatedAt:       desired.UpdatedAt.UTC(),
		RolloutMode:     strings.ToUpper(strings.TrimSpace(desired.RolloutMode)),
		CanaryPercent:   canary,
	}
}

func (w *Worker) persistState(acked map[string]ackState) error {
	state := persistedState{
		Version: stateVersion, Applied: w.applied, Previous: w.previous, Acked: acked,
		Policies: w.policies, Configs: w.configs, ConfigAck: w.configAck,
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("rulesync: encode state: %w", err)
	}
	return writeFileAtomic(w.statePath, data)
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("rulesync: create state directory: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".rulesync-*")
	if err != nil {
		return fmt.Errorf("rulesync: create temp state: %w", err)
	}
	name := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(name)
		}
	}()
	if err := temp.Chmod(0o600); err != nil {
		_ = temp.Close()
		return fmt.Errorf("rulesync: chmod temp state: %w", err)
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return fmt.Errorf("rulesync: write temp state: %w", err)
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("rulesync: sync temp state: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("rulesync: close temp state: %w", err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("rulesync: commit state: %w", err)
	}
	cleanup = false
	return nil
}

func ackKey(ruleID string, desiredVersion int64, outcome string, actualVersion int) string {
	key := fmt.Sprintf("rule-sync-%s-%d-%s-%d", ruleID, desiredVersion,
		strings.ToLower(strings.TrimSpace(outcome)), actualVersion)
	if len(key) > 200 {
		key = key[:200]
	}
	return key
}

func cloneApplied(source map[string]appliedRuleState) map[string]appliedRuleState {
	cloned := make(map[string]appliedRuleState, len(source))
	for key, item := range source {
		copied := item
		copied.RawRule = append(json.RawMessage(nil), item.RawRule...)
		copied.EffectiveFrom = cloneTime(item.EffectiveFrom)
		copied.EffectiveUntil = cloneTime(item.EffectiveUntil)
		cloned[key] = copied
	}
	return cloned
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := value.UTC()
	return &copied
}

func sameAppliedRelease(left, right appliedRuleState) bool {
	if left.RuleID != right.RuleID || left.RuleVersion != right.RuleVersion ||
		left.DesiredVersion != right.DesiredVersion || left.Checksum != right.Checksum ||
		left.RolloutMode != right.RolloutMode || left.CanaryPercent != right.CanaryPercent {
		return false
	}
	if !sameTime(left.EffectiveFrom, right.EffectiveFrom) || !sameTime(left.EffectiveUntil, right.EffectiveUntil) {
		return false
	}
	return string(left.RawRule) == string(right.RawRule) || canonicalEqual(left.RawRule, right.RawRule)
}

func sameTime(left, right *time.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Equal(*right)
}

func canonicalEqual(left, right json.RawMessage) bool {
	var l, r any
	if json.Unmarshal(left, &l) != nil || json.Unmarshal(right, &r) != nil {
		return false
	}
	encodedL, errL := json.Marshal(l)
	encodedR, errR := json.Marshal(r)
	return errL == nil && errR == nil && string(encodedL) == string(encodedR)
}
