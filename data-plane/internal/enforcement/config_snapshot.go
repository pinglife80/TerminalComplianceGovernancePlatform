package enforcement

import (
	"context"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// 设备配置快照来源（FR-ENF-07）。
const (
	SnapshotSourceManual     = "MANUAL"
	SnapshotSourcePreCommand = "PRE_COMMAND"
	SnapshotSourcePreRestore = "PRE_RESTORE"
)

var (
	// ErrSnapshotNotFound 表示目标设备不存在指定配置快照。
	ErrSnapshotNotFound = errors.New("enforcement: config snapshot not found")
	// ErrSnapshotInvalid 表示配置快照请求参数非法。
	ErrSnapshotInvalid = errors.New("enforcement: invalid config snapshot request")
	// ErrSnapshotRestoreFailed 表示恢复后回读校验与快照不一致。
	ErrSnapshotRestoreFailed = errors.New("enforcement: config snapshot restore verification failed")
	// ErrSnapshotUpstream 表示读取或下发设备配置失败。
	ErrSnapshotUpstream = errors.New("enforcement: config snapshot device error")
)

const (
	maxSnapshotLabel  = 128
	maxSnapshotReason = 512
)

// ConfigSnapshot 是设备受限 ACL 配置快照；不保存明文凭据。
type ConfigSnapshot struct {
	SnapshotID   string     `json:"snapshotId"`
	TenantID     string     `json:"tenantId"`
	RegionID     string     `json:"regionId"`
	DeviceIDHash string     `json:"deviceIdHash"`
	Label        string     `json:"label,omitempty"`
	Reason       string     `json:"reason,omitempty"`
	Source       string     `json:"source"`
	CommandID    string     `json:"commandId,omitempty"`
	Entries      []ACLEntry `json:"entries"`
	EntryCount   int        `json:"entryCount"`
	Checksum     string     `json:"checksum"`
	CapturedBy   string     `json:"capturedBy"`
	CapturedAt   time.Time  `json:"capturedAt"`
}

// ConfigSnapshotDiff 是快照与目标快照或设备当前状态的集合差异。
type ConfigSnapshotDiff struct {
	SnapshotID     string     `json:"snapshotId"`
	DeviceIDHash   string     `json:"deviceIdHash"`
	Against        string     `json:"against"`
	BaseChecksum   string     `json:"baseChecksum"`
	TargetChecksum string     `json:"targetChecksum"`
	Identical      bool       `json:"identical"`
	Added          []ACLEntry `json:"added"`
	Removed        []ACLEntry `json:"removed"`
}

// ConfigSnapshotRestoreResult 是一键恢复的执行结果。
type ConfigSnapshotRestoreResult struct {
	SnapshotID           string    `json:"snapshotId"`
	DeviceIDHash         string    `json:"deviceIdHash"`
	PreRestoreSnapshotID string    `json:"preRestoreSnapshotId"`
	Checksum             string    `json:"checksum"`
	EntryCount           int       `json:"entryCount"`
	Verified             bool      `json:"verified"`
	Reason               string    `json:"reason,omitempty"`
	RestoredBy           string    `json:"restoredBy"`
	RestoredAt           time.Time `json:"restoredAt"`
}

// SnapshotStore 持久化设备配置快照。
type SnapshotStore interface {
	Save(context.Context, ConfigSnapshot) (ConfigSnapshot, error)
	List(context.Context, CommandScope, string) ([]ConfigSnapshot, error)
	Get(context.Context, CommandScope, string, string) (ConfigSnapshot, error)
}

// ConfigSnapshotAuditWriter 将快照与恢复操作追加到区域审计链。
type ConfigSnapshotAuditWriter interface {
	RecordConfigSnapshotCreated(context.Context, CommandScope, string, ConfigSnapshot) error
	RecordConfigSnapshotRestored(
		context.Context, CommandScope, string, ConfigSnapshot, ConfigSnapshot, ConfigSnapshotRestoreResult,
	) error
}

// PreCommandSnapshotRecorder 由编排层在下发前调用，保存可回滚的配置快照。
type PreCommandSnapshotRecorder interface {
	CapturePreCommand(
		context.Context, CommandScope, string, string, []ACLEntry,
	) (ConfigSnapshot, error)
}

// MemorySnapshotStore 是并发安全的内存快照存储，用于单测与无数据库场景。
type MemorySnapshotStore struct {
	mu        sync.RWMutex
	snapshots map[string]ConfigSnapshot
	order     map[string][]string
}

func NewMemorySnapshotStore() *MemorySnapshotStore {
	return &MemorySnapshotStore{
		snapshots: make(map[string]ConfigSnapshot),
		order:     make(map[string][]string),
	}
}

func snapshotDeviceKey(scope CommandScope, deviceHash string) string {
	return scope.TenantID + "|" + scope.RegionID + "|" + deviceHash
}

func (s *MemorySnapshotStore) Save(_ context.Context, snapshot ConfigSnapshot) (ConfigSnapshot, error) {
	if snapshot.SnapshotID == "" {
		return ConfigSnapshot{}, fmt.Errorf("%w: snapshot_id is required", ErrSnapshotInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if existing, ok := s.snapshots[snapshot.SnapshotID]; ok {
		return cloneSnapshot(existing), nil
	}
	stored := cloneSnapshot(snapshot)
	s.snapshots[stored.SnapshotID] = stored
	key := snapshotDeviceKey(CommandScope{TenantID: stored.TenantID, RegionID: stored.RegionID}, stored.DeviceIDHash)
	s.order[key] = append(s.order[key], stored.SnapshotID)
	return cloneSnapshot(stored), nil
}

func (s *MemorySnapshotStore) List(_ context.Context, scope CommandScope, deviceHash string) ([]ConfigSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := s.order[snapshotDeviceKey(scope, deviceHash)]
	items := make([]ConfigSnapshot, 0, len(ids))
	for _, id := range ids {
		snapshot, ok := s.snapshots[id]
		if !ok || snapshot.TenantID != scope.TenantID || snapshot.RegionID != scope.RegionID {
			continue
		}
		items = append(items, cloneSnapshot(snapshot))
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].CapturedAt.Equal(items[j].CapturedAt) {
			return items[i].SnapshotID > items[j].SnapshotID
		}
		return items[i].CapturedAt.After(items[j].CapturedAt)
	})
	return items, nil
}

func (s *MemorySnapshotStore) Get(
	_ context.Context, scope CommandScope, deviceHash, snapshotID string,
) (ConfigSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, ok := s.snapshots[snapshotID]
	if !ok || snapshot.TenantID != scope.TenantID || snapshot.RegionID != scope.RegionID ||
		snapshot.DeviceIDHash != deviceHash {
		return ConfigSnapshot{}, ErrSnapshotNotFound
	}
	return cloneSnapshot(snapshot), nil
}

func cloneSnapshot(snapshot ConfigSnapshot) ConfigSnapshot {
	snapshot.Entries = append([]ACLEntry{}, snapshot.Entries...)
	return snapshot
}

// ConfigSnapshotService 提供设备配置快照抓取、列表、差异比对与一键恢复。
type ConfigSnapshotService struct {
	adapter Adapter
	store   SnapshotStore
	audit   ConfigSnapshotAuditWriter
	now     func() time.Time
}

func NewConfigSnapshotService(
	adapter Adapter, store SnapshotStore, audit ConfigSnapshotAuditWriter,
) *ConfigSnapshotService {
	return &ConfigSnapshotService{adapter: adapter, store: store, audit: audit, now: time.Now}
}

// Capture 抓取设备当前配置并保存为人工快照（FR-ENF-07）。
func (s *ConfigSnapshotService) Capture(
	ctx context.Context, scope CommandScope, deviceHash, label, reason, actor string,
) (ConfigSnapshot, error) {
	deviceHash, err := validateSnapshotTarget(scope, deviceHash, label, reason)
	if err != nil {
		return ConfigSnapshot{}, err
	}
	entries, err := s.readback(ctx, deviceHash)
	if err != nil {
		return ConfigSnapshot{}, err
	}
	return s.storeSnapshot(ctx, scope, deviceHash, entries, SnapshotSourceManual,
		newSnapshotID(), "", label, reason, normalizeActor(actor))
}

// CapturePreCommand 在下发处置前保存快照；同一指令重复调用返回同一快照。
func (s *ConfigSnapshotService) CapturePreCommand(
	ctx context.Context, scope CommandScope, deviceHash, commandID string, entries []ACLEntry,
) (ConfigSnapshot, error) {
	deviceHash, err := validateSnapshotTarget(scope, deviceHash, "", "")
	if err != nil {
		return ConfigSnapshot{}, err
	}
	commandID = strings.TrimSpace(commandID)
	if commandID == "" || len(commandID) > 128 {
		return ConfigSnapshot{}, fmt.Errorf("%w: command_id is required", ErrSnapshotInvalid)
	}
	return s.storeSnapshot(ctx, scope, deviceHash, entries, SnapshotSourcePreCommand,
		preCommandSnapshotID(scope, deviceHash, commandID), commandID,
		"处置下发前自动快照", "", "orchestrator")
}

// List 返回设备快照列表（按抓取时间倒序）。
func (s *ConfigSnapshotService) List(
	ctx context.Context, scope CommandScope, deviceHash string,
) ([]ConfigSnapshot, error) {
	deviceHash, err := validateSnapshotTarget(scope, deviceHash, "", "")
	if err != nil {
		return nil, err
	}
	items, err := s.store.List(ctx, scope, deviceHash)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []ConfigSnapshot{}
	}
	return items, nil
}

// Diff 将指定快照与设备当前状态或另一快照比对。
func (s *ConfigSnapshotService) Diff(
	ctx context.Context, scope CommandScope, deviceHash, snapshotID, against string,
) (ConfigSnapshotDiff, error) {
	deviceHash, err := validateSnapshotTarget(scope, deviceHash, "", "")
	if err != nil {
		return ConfigSnapshotDiff{}, err
	}
	snapshotID = strings.TrimSpace(snapshotID)
	if !validSnapshotID(snapshotID) {
		return ConfigSnapshotDiff{}, fmt.Errorf("%w: snapshot_id is invalid", ErrSnapshotInvalid)
	}
	base, err := s.store.Get(ctx, scope, deviceHash, snapshotID)
	if err != nil {
		return ConfigSnapshotDiff{}, err
	}
	against = strings.TrimSpace(against)
	if against == "" {
		against = "current"
	}
	var targetEntries []ACLEntry
	if against == "current" {
		targetEntries, err = s.readback(ctx, deviceHash)
		if err != nil {
			return ConfigSnapshotDiff{}, err
		}
	} else {
		if !validSnapshotID(against) {
			return ConfigSnapshotDiff{}, fmt.Errorf("%w: against is invalid", ErrSnapshotInvalid)
		}
		target, getErr := s.store.Get(ctx, scope, deviceHash, against)
		if getErr != nil {
			return ConfigSnapshotDiff{}, getErr
		}
		targetEntries = target.Entries
	}
	added, removed := diffEntries(base.Entries, targetEntries)
	baseChecksum := checksumEntries(base.Entries)
	targetChecksum := checksumEntries(targetEntries)
	return ConfigSnapshotDiff{
		SnapshotID:     snapshotID,
		DeviceIDHash:   deviceHash,
		Against:        against,
		BaseChecksum:   baseChecksum,
		TargetChecksum: targetChecksum,
		Identical:      len(added) == 0 && len(removed) == 0,
		Added:          added,
		Removed:        removed,
	}, nil
}

// Restore 一键恢复设备配置到指定快照，恢复前自动保存当前状态快照并回读校验。
func (s *ConfigSnapshotService) Restore(
	ctx context.Context, scope CommandScope, deviceHash, snapshotID, reason, actor string,
) (ConfigSnapshotRestoreResult, error) {
	deviceHash, err := validateSnapshotTarget(scope, deviceHash, "", reason)
	if err != nil {
		return ConfigSnapshotRestoreResult{}, err
	}
	snapshotID = strings.TrimSpace(snapshotID)
	if !validSnapshotID(snapshotID) {
		return ConfigSnapshotRestoreResult{}, fmt.Errorf("%w: snapshot_id is invalid", ErrSnapshotInvalid)
	}
	actor = normalizeActor(actor)
	reason = strings.TrimSpace(reason)
	snapshot, err := s.store.Get(ctx, scope, deviceHash, snapshotID)
	if err != nil {
		return ConfigSnapshotRestoreResult{}, err
	}
	current, err := s.readback(ctx, deviceHash)
	if err != nil {
		return ConfigSnapshotRestoreResult{}, err
	}
	preRestore, err := s.storeSnapshot(ctx, scope, deviceHash, current, SnapshotSourcePreRestore,
		newSnapshotID(), "", "恢复前自动快照", reason, actor)
	if err != nil {
		return ConfigSnapshotRestoreResult{}, err
	}
	action := Action{
		TenantID:     scope.TenantID,
		RegionID:     scope.RegionID,
		DeviceIDHash: deviceHash,
	}
	if err := s.adapter.Rollback(ctx, action, snapshot.Entries); err != nil {
		return ConfigSnapshotRestoreResult{}, fmt.Errorf("%w: %v", ErrSnapshotUpstream, err)
	}
	actual, err := s.readback(ctx, deviceHash)
	if err != nil {
		return ConfigSnapshotRestoreResult{}, err
	}
	comparison := Compare("", deviceHash, snapshot.Entries, actual)
	result := ConfigSnapshotRestoreResult{
		SnapshotID:           snapshotID,
		DeviceIDHash:         deviceHash,
		PreRestoreSnapshotID: preRestore.SnapshotID,
		Checksum:             snapshot.Checksum,
		EntryCount:           snapshot.EntryCount,
		Verified:             comparison.Matched,
		Reason:               reason,
		RestoredBy:           actor,
		RestoredAt:           s.now().UTC(),
	}
	if s.audit != nil {
		if auditErr := s.audit.RecordConfigSnapshotRestored(
			ctx, scope, actor, preRestore, snapshot, result); auditErr != nil && comparison.Matched {
			return result, auditErr
		}
	}
	if !comparison.Matched {
		return result, fmt.Errorf("%w: %d differences remain",
			ErrSnapshotRestoreFailed, len(comparison.Differences))
	}
	return result, nil
}

func (s *ConfigSnapshotService) readback(ctx context.Context, deviceHash string) ([]ACLEntry, error) {
	if s == nil || s.adapter == nil || s.store == nil {
		return nil, errors.New("enforcement: config snapshot service is not configured")
	}
	entries, err := s.adapter.Readback(ctx, deviceHash)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSnapshotUpstream, err)
	}
	return canonicalEntries(entries), nil
}

func (s *ConfigSnapshotService) storeSnapshot(
	ctx context.Context,
	scope CommandScope,
	deviceHash string,
	entries []ACLEntry,
	source, snapshotID, commandID, label, reason, actor string,
) (ConfigSnapshot, error) {
	if s == nil || s.store == nil {
		return ConfigSnapshot{}, errors.New("enforcement: config snapshot store is not configured")
	}
	canonical := canonicalEntries(entries)
	snapshot := ConfigSnapshot{
		SnapshotID:   snapshotID,
		TenantID:     scope.TenantID,
		RegionID:     scope.RegionID,
		DeviceIDHash: deviceHash,
		Label:        strings.TrimSpace(label),
		Reason:       strings.TrimSpace(reason),
		Source:       source,
		CommandID:    commandID,
		Entries:      canonical,
		EntryCount:   len(canonical),
		Checksum:     checksumEntries(canonical),
		CapturedBy:   actor,
		CapturedAt:   s.now().UTC(),
	}
	saved, err := s.store.Save(ctx, snapshot)
	if err != nil {
		return ConfigSnapshot{}, err
	}
	if s.audit != nil {
		if auditErr := s.audit.RecordConfigSnapshotCreated(ctx, scope, actor, saved); auditErr != nil {
			return ConfigSnapshot{}, auditErr
		}
	}
	return saved, nil
}

func validateSnapshotTarget(scope CommandScope, deviceHash, label, reason string) (string, error) {
	if scope.TenantID == "" || scope.RegionID == "" {
		return "", fmt.Errorf("%w: tenant and region scope are required", ErrSnapshotInvalid)
	}
	deviceHash = strings.ToLower(strings.TrimSpace(deviceHash))
	if len(deviceHash) != 64 {
		return "", fmt.Errorf("%w: device_id_hash must be 64 hex chars", ErrSnapshotInvalid)
	}
	if _, err := hex.DecodeString(deviceHash); err != nil {
		return "", fmt.Errorf("%w: device_id_hash must be hex", ErrSnapshotInvalid)
	}
	if len([]rune(strings.TrimSpace(label))) > maxSnapshotLabel {
		return "", fmt.Errorf("%w: label exceeds %d chars", ErrSnapshotInvalid, maxSnapshotLabel)
	}
	if len([]rune(strings.TrimSpace(reason))) > maxSnapshotReason {
		return "", fmt.Errorf("%w: reason exceeds %d chars", ErrSnapshotInvalid, maxSnapshotReason)
	}
	return deviceHash, nil
}

func normalizeActor(actor string) string {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "unknown"
	}
	if len(actor) > 128 {
		actor = actor[:128]
	}
	return actor
}

func canonicalEntries(entries []ACLEntry) []ACLEntry {
	if len(entries) == 0 {
		return []ACLEntry{}
	}
	return sortedEntries(entries)
}

func checksumEntries(entries []ACLEntry) string {
	canonical := canonicalEntries(entries)
	raw, err := json.Marshal(canonical)
	if err != nil {
		raw = []byte("[]")
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func diffEntries(base, target []ACLEntry) (added, removed []ACLEntry) {
	baseEntries := canonicalEntries(base)
	targetEntries := canonicalEntries(target)
	baseCounts := make(map[ACLEntry]int, len(baseEntries))
	for _, entry := range baseEntries {
		baseCounts[entry]++
	}
	added = make([]ACLEntry, 0)
	for _, entry := range targetEntries {
		if baseCounts[entry] > 0 {
			baseCounts[entry]--
			continue
		}
		added = append(added, entry)
	}
	targetCounts := make(map[ACLEntry]int, len(targetEntries))
	for _, entry := range targetEntries {
		targetCounts[entry]++
	}
	removed = make([]ACLEntry, 0)
	for _, entry := range baseEntries {
		if targetCounts[entry] > 0 {
			targetCounts[entry]--
			continue
		}
		removed = append(removed, entry)
	}
	return added, removed
}

func newSnapshotID() string {
	var raw [8]byte
	if _, err := cryptorand.Read(raw[:]); err != nil {
		now := time.Now().UnixNano()
		copy(raw[:], []byte(fmt.Sprintf("%016x", now)))
	}
	return "snap-" + hex.EncodeToString(raw[:])
}

func preCommandSnapshotID(scope CommandScope, deviceHash, commandID string) string {
	digest := sha256.Sum256([]byte(strings.Join(
		[]string{"pre_command", scope.TenantID, scope.RegionID, deviceHash, commandID}, "\x00")))
	return "snap-" + hex.EncodeToString(digest[:8])
}

func validSnapshotID(snapshotID string) bool {
	if len(snapshotID) != len("snap-")+16 || !strings.HasPrefix(snapshotID, "snap-") {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(snapshotID, "snap-"))
	return err == nil
}
