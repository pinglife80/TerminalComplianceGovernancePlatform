// Package autonomy 提供 M3-02 区域自治与对账的开发态核心能力：
// 中心不可达时保留最后已知快照、本地缓冲事件，恢复后按版本/摘要对账，
// 连续失败达到阈值触发升级告警，冲突项进入人工确认队列且不重复处置。
package autonomy

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultFailureThreshold = 3
	autonomyStateVersion    = 1
	StateOnline             = "ONLINE"
	StateOffline            = "OFFLINE"
	StateOutOfSync          = "OUT_OF_SYNC"

	DiffKindMissing  = "MISSING"
	DiffKindDiverged = "DIVERGED"
	DiffKindConflict = "CONFLICT"
)

// RuleState 是区域实际或期望的单个规则版本摘要。
type RuleState struct {
	RuleID      string `json:"ruleId"`
	RuleVersion int    `json:"ruleVersion"`
	Checksum    string `json:"checksum"`
}

// Snapshot 是版本化的规则/配置快照，用于本地缓存与对账。
type Snapshot struct {
	Version    int64       `json:"version"`
	Checksum   string      `json:"checksum,omitempty"`
	Rules      []RuleState `json:"rules"`
	CapturedAt time.Time   `json:"capturedAt"`
}

// Clone 返回深拷贝，避免调用方修改缓存快照。
func (s Snapshot) Clone() Snapshot {
	copied := s
	copied.Rules = append([]RuleState(nil), s.Rules...)
	return copied
}

// Diff 描述期望与实际状态之间的差异。
type Diff struct {
	RuleID                string `json:"ruleId"`
	Kind                  string `json:"kind"`
	DesiredVersion        int    `json:"desiredVersion,omitempty"`
	DesiredChecksum       string `json:"desiredChecksum,omitempty"`
	ActualVersion         int    `json:"actualVersion,omitempty"`
	ActualChecksum        string `json:"actualChecksum,omitempty"`
	RequiresManualConfirm bool   `json:"requiresManualConfirm"`
}

// Report 是一次对账结果。
type Report struct {
	TenantID            string        `json:"tenantId"`
	RegionID            string        `json:"regionId"`
	State               string        `json:"state"`
	DesiredVersion      int64         `json:"desiredVersion"`
	ActualVersion       int64         `json:"actualVersion"`
	CachedVersion       int64         `json:"cachedVersion"`
	InSync              bool          `json:"inSync"`
	Diffs               []Diff        `json:"diffs"`
	ConsecutiveFailures int           `json:"consecutiveFailures"`
	OfflineSince        *time.Time    `json:"offlineSince,omitempty"`
	OfflineDuration     time.Duration `json:"offlineDuration"`
	ReconciledAt        *time.Time    `json:"reconciledAt,omitempty"`
	AlertRaised         bool          `json:"alertRaised"`
}

// EscalationAlert 是连续对账失败触发的升级告警。
type EscalationAlert struct {
	TenantID   string    `json:"tenantId"`
	RegionID   string    `json:"regionId"`
	Kind       string    `json:"kind"`
	Message    string    `json:"message"`
	Attempts   int       `json:"attempts"`
	OccurredAt time.Time `json:"occurredAt"`
}

// AlertSink 接收升级告警，生产环境可接入区域告警服务。
type AlertSink interface {
	Escalate(ctx context.Context, alert EscalationAlert) error
}

// DesiredSource 从中心或缓存提供期望快照；中心不可达时返回错误。
type DesiredSource interface {
	Fetch(ctx context.Context) (Snapshot, error)
}

// ActualSource 返回区域当前实际生效的规则快照。
type ActualSource interface {
	Current(ctx context.Context) (Snapshot, error)
}

// SnapshotStore 持久化最后已知期望快照，供离线自治继续使用。
type SnapshotStore interface {
	Load(tenantID, regionID string) (Snapshot, bool, error)
	Save(tenantID, regionID string, snapshot Snapshot) error
}

// MemorySnapshotStore 是进程内快照存储，适合单元测试与本地 dev。
type MemorySnapshotStore struct {
	mu      sync.RWMutex
	entries map[string]Snapshot
}

func NewMemorySnapshotStore() *MemorySnapshotStore {
	return &MemorySnapshotStore{entries: make(map[string]Snapshot)}
}

func (s *MemorySnapshotStore) Load(tenantID, regionID string) (Snapshot, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	snapshot, ok := s.entries[scopeKey(tenantID, regionID)]
	if !ok {
		return Snapshot{}, false, nil
	}
	return snapshot.Clone(), true, nil
}

func (s *MemorySnapshotStore) Save(tenantID, regionID string, snapshot Snapshot) error {
	if tenantID == "" || regionID == "" {
		return errors.New("autonomy: tenant and region are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[scopeKey(tenantID, regionID)] = snapshot.Clone()
	return nil
}

// FileSnapshotStore 将最后已知快照落盘到本地文件；文件内容仅含规则摘要，不含 L3 明文。
type FileSnapshotStore struct {
	Dir string
}

func (s FileSnapshotStore) Load(tenantID, regionID string) (Snapshot, bool, error) {
	path := s.path(tenantID, regionID)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{}, false, nil
	}
	if err != nil {
		return Snapshot{}, false, err
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return Snapshot{}, false, fmt.Errorf("autonomy: decode snapshot: %w", err)
	}
	return snapshot.Clone(), true, nil
}

func (s FileSnapshotStore) Save(tenantID, regionID string, snapshot Snapshot) error {
	if strings.TrimSpace(s.Dir) == "" {
		return errors.New("autonomy: snapshot dir is required")
	}
	if err := os.MkdirAll(s.Dir, 0o750); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot.Clone())
	if err != nil {
		return err
	}
	path := s.path(tenantID, regionID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s FileSnapshotStore) path(tenantID, regionID string) string {
	return filepath.Join(s.Dir, scopeKey(tenantID, regionID)+".json")
}

// RuntimeState 是区域自治对账器需要跨重启保留的运行态：离线计数、告警标记、最近报告与冲突队列。
type RuntimeState struct {
	Version             int            `json:"version"`
	ConsecutiveFailures int            `json:"consecutiveFailures"`
	OfflineSince        *time.Time     `json:"offlineSince,omitempty"`
	AlertRaised         bool           `json:"alertRaised"`
	LastReport          Report         `json:"lastReport"`
	Conflicts           []ConflictItem `json:"conflicts,omitempty"`
}

// StateStore 持久化区域自治运行态，数据面重启后恢复冲突队列与离线对账上下文。
type StateStore interface {
	Load(tenantID, regionID string) (RuntimeState, bool, error)
	Save(tenantID, regionID string, state RuntimeState) error
}

// FileStateStore 将运行态落盘到本地文件（0600），内容仅含规则版本摘要与冲突确认元数据，不含 L3 明文。
type FileStateStore struct {
	Dir string
}

func (s FileStateStore) Load(tenantID, regionID string) (RuntimeState, bool, error) {
	path := s.path(tenantID, regionID)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return RuntimeState{}, false, nil
	}
	if err != nil {
		return RuntimeState{}, false, err
	}
	var state RuntimeState
	if err := json.Unmarshal(data, &state); err != nil {
		return RuntimeState{}, false, fmt.Errorf("autonomy: decode state: %w", err)
	}
	if state.Version != autonomyStateVersion {
		return RuntimeState{}, false, fmt.Errorf("autonomy: unsupported state version %d", state.Version)
	}
	if state.LastReport.Diffs == nil {
		state.LastReport.Diffs = []Diff{}
	}
	return state, true, nil
}

func (s FileStateStore) Save(tenantID, regionID string, state RuntimeState) error {
	if strings.TrimSpace(s.Dir) == "" {
		return errors.New("autonomy: state dir is required")
	}
	if err := os.MkdirAll(s.Dir, 0o750); err != nil {
		return err
	}
	state.Version = autonomyStateVersion
	if state.LastReport.Diffs == nil {
		state.LastReport.Diffs = []Diff{}
	}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	path := s.path(tenantID, regionID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func (s FileStateStore) path(tenantID, regionID string) string {
	return filepath.Join(s.Dir, scopeKey(tenantID, regionID)+".state.json")
}

// BufferedEvent 是断网期间本地缓冲的待补传事件/审计条目。
type BufferedEvent struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenantId"`
	RegionID  string    `json:"regionId"`
	Kind      string    `json:"kind"`
	Payload   string    `json:"payload"`
	CreatedAt time.Time `json:"createdAt"`
}

// EventSink 接收恢复后补传的事件。
type EventSink interface {
	Send(ctx context.Context, event BufferedEvent) error
}

// OfflineBuffer 在中心不可达期间本地缓存事件，恢复后按租户/区域补传且幂等去重。
type OfflineBuffer struct {
	mu     sync.Mutex
	events map[string]BufferedEvent
	path   string
}

func NewOfflineBuffer() *OfflineBuffer {
	return &OfflineBuffer{events: make(map[string]BufferedEvent)}
}

// NewFileOfflineBuffer 创建文件持久化的离线缓冲，数据面重启后保留未补传事件。
func NewFileOfflineBuffer(path string) (*OfflineBuffer, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("autonomy: offline buffer path is required")
	}
	buffer := &OfflineBuffer{events: make(map[string]BufferedEvent), path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return buffer, nil
	}
	if err != nil {
		return nil, fmt.Errorf("autonomy: read offline buffer: %w", err)
	}
	var payload struct {
		Version int             `json:"version"`
		Events  []BufferedEvent `json:"events"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("autonomy: decode offline buffer: %w", err)
	}
	if payload.Version != autonomyStateVersion {
		return nil, fmt.Errorf("autonomy: unsupported offline buffer version %d", payload.Version)
	}
	for _, event := range payload.Events {
		if err := validateBufferedEvent(event); err != nil {
			return nil, err
		}
		key := bufferKey(event.TenantID, event.RegionID, event.ID)
		if existing, ok := buffer.events[key]; ok && (existing.Payload != event.Payload || existing.Kind != event.Kind) {
			return nil, fmt.Errorf("autonomy: buffered event %s conflicts with existing payload", event.ID)
		}
		buffer.events[key] = event
	}
	return buffer, nil
}

func validateBufferedEvent(event BufferedEvent) error {
	if strings.TrimSpace(event.ID) == "" || strings.TrimSpace(event.TenantID) == "" || strings.TrimSpace(event.RegionID) == "" {
		return errors.New("autonomy: buffered event requires id, tenant and region")
	}
	return nil
}

func (b *OfflineBuffer) Append(event BufferedEvent) error {
	if err := validateBufferedEvent(event); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	key := bufferKey(event.TenantID, event.RegionID, event.ID)
	if existing, ok := b.events[key]; ok {
		if existing.Payload != event.Payload || existing.Kind != event.Kind {
			return fmt.Errorf("autonomy: buffered event %s conflicts with existing payload", event.ID)
		}
		return nil
	}
	b.events[key] = event
	if err := b.persistLocked(); err != nil {
		delete(b.events, key)
		return err
	}
	return nil
}

func (b *OfflineBuffer) Pending(tenantID, regionID string) []BufferedEvent {
	b.mu.Lock()
	defer b.mu.Unlock()
	prefix := tenantID + "|" + regionID + "|"
	items := make([]BufferedEvent, 0)
	for key, event := range b.events {
		if strings.HasPrefix(key, prefix) {
			items = append(items, event)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt.Equal(items[j].CreatedAt) {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt.Before(items[j].CreatedAt)
	})
	return items
}

// Flush 按创建时间补传指定租户/区域缓冲事件；仅成功事件被移除，失败保留待重试。
func (b *OfflineBuffer) Flush(ctx context.Context, tenantID, regionID string, sink EventSink) (int, error) {
	if sink == nil {
		return 0, errors.New("autonomy: event sink is required")
	}
	items := b.Pending(tenantID, regionID)
	sent := 0
	for _, event := range items {
		if err := sink.Send(ctx, event); err != nil {
			return sent, fmt.Errorf("autonomy: flush event %s: %w", event.ID, err)
		}
		b.mu.Lock()
		delete(b.events, bufferKey(event.TenantID, event.RegionID, event.ID))
		persistErr := b.persistLocked()
		b.mu.Unlock()
		if persistErr != nil {
			return sent, fmt.Errorf("autonomy: persist offline buffer: %w", persistErr)
		}
		sent++
	}
	return sent, nil
}

func (b *OfflineBuffer) persistLocked() error {
	if b == nil || strings.TrimSpace(b.path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(b.path), 0o750); err != nil {
		return fmt.Errorf("autonomy: create offline buffer dir: %w", err)
	}
	events := make([]BufferedEvent, 0, len(b.events))
	for _, event := range b.events {
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].TenantID != events[j].TenantID {
			return events[i].TenantID < events[j].TenantID
		}
		if events[i].RegionID != events[j].RegionID {
			return events[i].RegionID < events[j].RegionID
		}
		if !events[i].CreatedAt.Equal(events[j].CreatedAt) {
			return events[i].CreatedAt.Before(events[j].CreatedAt)
		}
		return events[i].ID < events[j].ID
	})
	data, err := json.Marshal(struct {
		Version int             `json:"version"`
		Events  []BufferedEvent `json:"events"`
	}{Version: autonomyStateVersion, Events: events})
	if err != nil {
		return err
	}
	tmp := b.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.path)
}

// ConflictItem 是等待人工确认的冲突项。
type ConflictItem struct {
	Diff        Diff      `json:"diff"`
	Status      string    `json:"status"`
	ConfirmedBy string    `json:"confirmedBy,omitempty"`
	ConfirmedAt time.Time `json:"confirmedAt,omitempty"`
}

// ConflictQueue 去重保存冲突项，避免同一冲突重复处置。
type ConflictQueue struct {
	mu    sync.Mutex
	items map[string]ConflictItem
}

func NewConflictQueue() *ConflictQueue {
	return &ConflictQueue{items: make(map[string]ConflictItem)}
}

func (q *ConflictQueue) Record(diff Diff) bool {
	if !diff.RequiresManualConfirm {
		return false
	}
	key := conflictKey(diff)
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, exists := q.items[key]; exists {
		return false
	}
	q.items[key] = ConflictItem{Diff: diff, Status: "PENDING"}
	return true
}

func (q *ConflictQueue) Pending() []ConflictItem {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := make([]ConflictItem, 0)
	for _, item := range q.items {
		if item.Status == "PENDING" {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Diff.RuleID < items[j].Diff.RuleID })
	return items
}

// All 返回全部冲突项（含已确认），用于持久化运行态。
func (q *ConflictQueue) All() []ConflictItem {
	q.mu.Lock()
	defer q.mu.Unlock()
	items := make([]ConflictItem, 0, len(q.items))
	for _, item := range q.items {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return conflictKey(items[i].Diff) < conflictKey(items[j].Diff) })
	return items
}

// Restore 恢复持久化的冲突队列；已确认项保留以避免重启后同一冲突重复人工确认。
func (q *ConflictQueue) Restore(items []ConflictItem) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.items = make(map[string]ConflictItem, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Diff.RuleID) == "" {
			continue
		}
		if item.Status == "" {
			item.Status = "PENDING"
		}
		q.items[conflictKey(item.Diff)] = item
	}
}

func (q *ConflictQueue) Confirm(ruleID, actor string, now time.Time) (ConflictItem, error) {
	if strings.TrimSpace(ruleID) == "" || strings.TrimSpace(actor) == "" {
		return ConflictItem{}, errors.New("autonomy: ruleId and actor are required")
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for key, item := range q.items {
		if item.Diff.RuleID != ruleID {
			continue
		}
		if item.Status == "CONFIRMED" {
			return item, nil
		}
		item.Status = "CONFIRMED"
		item.ConfirmedBy = strings.TrimSpace(actor)
		item.ConfirmedAt = now.UTC()
		q.items[key] = item
		return item, nil
	}
	return ConflictItem{}, fmt.Errorf("autonomy: conflict %s not found", ruleID)
}

// Config 构造对账器所需依赖。
type Config struct {
	TenantID         string
	RegionID         string
	Desired          DesiredSource
	Actual           ActualSource
	Cache            SnapshotStore
	State            StateStore
	Alerts           AlertSink
	FailureThreshold int
	Clock            func() time.Time
}

// Reconciler 执行版本对账、断网统计与失败升级告警。
type Reconciler struct {
	tenantID         string
	regionID         string
	desired          DesiredSource
	actual           ActualSource
	cache            SnapshotStore
	state            StateStore
	alerts           AlertSink
	failureThreshold int
	clock            func() time.Time

	mu                  sync.Mutex
	consecutiveFailures int
	offlineSince        *time.Time
	alertRaised         bool
	conflicts           *ConflictQueue
	lastReport          Report
}

func NewReconciler(config Config) (*Reconciler, error) {
	if strings.TrimSpace(config.TenantID) == "" || strings.TrimSpace(config.RegionID) == "" {
		return nil, errors.New("autonomy: tenantID and regionID are required")
	}
	if config.Desired == nil || config.Actual == nil {
		return nil, errors.New("autonomy: desired and actual sources are required")
	}
	threshold := config.FailureThreshold
	if threshold <= 0 {
		threshold = defaultFailureThreshold
	}
	clock := config.Clock
	if clock == nil {
		clock = time.Now
	}
	cache := config.Cache
	if cache == nil {
		cache = NewMemorySnapshotStore()
	}
	reconciler := &Reconciler{
		tenantID:         config.TenantID,
		regionID:         config.RegionID,
		desired:          config.Desired,
		actual:           config.Actual,
		cache:            cache,
		state:            config.State,
		alerts:           config.Alerts,
		failureThreshold: threshold,
		clock:            clock,
		conflicts:        NewConflictQueue(),
	}
	if config.State != nil {
		state, ok, err := config.State.Load(config.TenantID, config.RegionID)
		if err != nil {
			return nil, fmt.Errorf("autonomy: load runtime state: %w", err)
		}
		if ok {
			reconciler.consecutiveFailures = state.ConsecutiveFailures
			if state.OfflineSince != nil {
				since := *state.OfflineSince
				reconciler.offlineSince = &since
			}
			reconciler.alertRaised = state.AlertRaised
			reconciler.lastReport = state.LastReport
			if reconciler.lastReport.Diffs == nil {
				reconciler.lastReport.Diffs = []Diff{}
			}
			reconciler.conflicts.Restore(state.Conflicts)
		}
	}
	return reconciler, nil
}

// CachedSnapshot 返回最后已知期望快照；中心不可达时检测仍可使用它。
func (r *Reconciler) CachedSnapshot() (Snapshot, bool, error) {
	return r.cache.Load(r.tenantID, r.regionID)
}

// Scope 返回对账器绑定的租户与区域，供 HTTP 入口校验请求上下文。
func (r *Reconciler) Scope() (tenantID, regionID string) {
	return r.tenantID, r.regionID
}

// LastReport 返回最近一次对账结果；尚未对账时返回零值。
func (r *Reconciler) LastReport() Report {
	r.mu.Lock()
	defer r.mu.Unlock()
	report := r.lastReport
	// 对外契约要求 diffs 始终为数组，避免离线/尚未对账时序列化为 null。
	report.Diffs = append([]Diff{}, r.lastReport.Diffs...)
	return report
}

// PendingConflicts 返回待人工确认的冲突项。
func (r *Reconciler) PendingConflicts() []ConflictItem {
	return r.conflicts.Pending()
}

// ConfirmConflict 人工确认冲突；重复确认幂等，不触发重复处置。
func (r *Reconciler) ConfirmConflict(ruleID, actor string) (ConflictItem, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	item, err := r.conflicts.Confirm(ruleID, actor, r.clock())
	if err != nil {
		return ConflictItem{}, err
	}
	if err := r.persistStateLocked(); err != nil {
		return ConflictItem{}, err
	}
	return item, nil
}

// Reconcile 执行一次对账；中心不可达时保持缓存可用并统计连续失败。
func (r *Reconciler) Reconcile(ctx context.Context) (Report, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.clock().UTC()

	desired, err := r.desired.Fetch(ctx)
	if err != nil {
		return r.recordFailure(ctx, now, fmt.Errorf("fetch desired: %w", err))
	}
	actual, err := r.actual.Current(ctx)
	if err != nil {
		return r.recordFailure(ctx, now, fmt.Errorf("read actual: %w", err))
	}
	diffs := Compare(desired, actual)
	conflicts := 0
	for _, diff := range diffs {
		if diff.RequiresManualConfirm && r.conflicts.Record(diff) {
			conflicts++
		}
	}
	_ = conflicts
	inSync := len(diffs) == 0
	state := StateOnline
	if !inSync {
		state = StateOutOfSync
	}

	recovered := time.Duration(0)
	hadOffline := r.offlineSince != nil
	if hadOffline {
		recovered = now.Sub(*r.offlineSince)
	}
	if err := r.cache.Save(r.tenantID, r.regionID, desired); err != nil {
		return r.lastReport, fmt.Errorf("save desired snapshot: %w", err)
	}
	r.consecutiveFailures = 0
	r.alertRaised = false
	r.offlineSince = nil
	reconciledAt := now
	report := Report{
		TenantID:        r.tenantID,
		RegionID:        r.regionID,
		State:           state,
		DesiredVersion:  desired.Version,
		ActualVersion:   actual.Version,
		CachedVersion:   desired.Version,
		InSync:          inSync,
		Diffs:           diffs,
		OfflineDuration: recovered,
		ReconciledAt:    &reconciledAt,
	}
	if hadOffline {
		report.OfflineSince = nil
	}
	r.lastReport = report
	if err := r.persistStateLocked(); err != nil {
		return report, err
	}
	return report, nil
}

func (r *Reconciler) recordFailure(ctx context.Context, now time.Time, cause error) (Report, error) {
	r.consecutiveFailures++
	if r.offlineSince == nil {
		since := now
		r.offlineSince = &since
	}
	cachedVersion := int64(0)
	if snapshot, ok, err := r.cache.Load(r.tenantID, r.regionID); err == nil && ok {
		cachedVersion = snapshot.Version
	}
	report := Report{
		TenantID:            r.tenantID,
		RegionID:            r.regionID,
		State:               StateOffline,
		CachedVersion:       cachedVersion,
		Diffs:               make([]Diff, 0),
		ConsecutiveFailures: r.consecutiveFailures,
		OfflineSince:        r.offlineSince,
		OfflineDuration:     now.Sub(*r.offlineSince),
	}
	if r.consecutiveFailures >= r.failureThreshold && !r.alertRaised && r.alerts != nil {
		alert := EscalationAlert{
			TenantID:   r.tenantID,
			RegionID:   r.regionID,
			Kind:       "RECONCILE_FAILED",
			Message:    fmt.Sprintf("连续 %d 次对账失败（最后错误：%v）", r.consecutiveFailures, cause),
			Attempts:   r.consecutiveFailures,
			OccurredAt: now,
		}
		if err := r.alerts.Escalate(ctx, alert); err != nil {
			r.lastReport = report
			_ = r.persistStateLocked()
			return report, fmt.Errorf("raise escalation alert: %w", err)
		}
		r.alertRaised = true
		report.AlertRaised = true
	}
	r.lastReport = report
	if err := r.persistStateLocked(); err != nil {
		return report, err
	}
	return report, nil
}

func (r *Reconciler) persistStateLocked() error {
	if r.state == nil {
		return nil
	}
	state := RuntimeState{
		Version:             autonomyStateVersion,
		ConsecutiveFailures: r.consecutiveFailures,
		OfflineSince:        r.offlineSince,
		AlertRaised:         r.alertRaised,
		LastReport:          r.lastReport,
		Conflicts:           r.conflicts.All(),
	}
	if err := r.state.Save(r.tenantID, r.regionID, state); err != nil {
		return fmt.Errorf("autonomy: persist state: %w", err)
	}
	return nil
}

// DefaultReconcileInterval 对应系统设计 §5.5 的每 5 分钟期望/实际状态对账周期。
const DefaultReconcileInterval = 5 * time.Minute

// Run 以固定周期执行对账，直到 ctx 结束；启动时立即对账一次。
// onReport 与 onError 可为空；单次对账失败不会终止循环，由告警/指标承载可观测性。
func (r *Reconciler) Run(ctx context.Context, interval time.Duration, onReport func(Report), onError func(error)) {
	if interval <= 0 {
		interval = DefaultReconcileInterval
	}
	runOnce := func() {
		report, err := r.Reconcile(ctx)
		if err != nil {
			if onError != nil {
				onError(err)
			}
			return
		}
		if onReport != nil {
			onReport(report)
		}
	}
	runOnce()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runOnce()
		}
	}
}

// Compare 计算期望快照与实际快照差异；版本或摘要冲突标记为需人工确认。
func Compare(desired, actual Snapshot) []Diff {
	desiredByRule := make(map[string]RuleState, len(desired.Rules))
	for _, rule := range desired.Rules {
		desiredByRule[rule.RuleID] = rule
	}
	actualByRule := make(map[string]RuleState, len(actual.Rules))
	for _, rule := range actual.Rules {
		actualByRule[rule.RuleID] = rule
	}
	ruleIDs := make([]string, 0, len(desiredByRule)+len(actualByRule))
	seen := make(map[string]bool)
	for id := range desiredByRule {
		seen[id] = true
		ruleIDs = append(ruleIDs, id)
	}
	for id := range actualByRule {
		if !seen[id] {
			ruleIDs = append(ruleIDs, id)
		}
	}
	sort.Strings(ruleIDs)
	diffs := make([]Diff, 0)
	for _, id := range ruleIDs {
		want, wantOK := desiredByRule[id]
		got, gotOK := actualByRule[id]
		switch {
		case wantOK && !gotOK:
			diffs = append(diffs, Diff{
				RuleID: id, Kind: DiffKindMissing,
				DesiredVersion: want.RuleVersion, DesiredChecksum: want.Checksum,
			})
		case !wantOK && gotOK:
			diffs = append(diffs, Diff{
				RuleID: id, Kind: DiffKindConflict,
				ActualVersion: got.RuleVersion, ActualChecksum: got.Checksum,
				RequiresManualConfirm: true,
			})
		case wantOK && gotOK:
			switch {
			case got.RuleVersion > want.RuleVersion:
				diffs = append(diffs, Diff{
					RuleID: id, Kind: DiffKindConflict,
					DesiredVersion: want.RuleVersion, DesiredChecksum: want.Checksum,
					ActualVersion: got.RuleVersion, ActualChecksum: got.Checksum,
					RequiresManualConfirm: true,
				})
			case got.RuleVersion == want.RuleVersion && got.Checksum != want.Checksum:
				diffs = append(diffs, Diff{
					RuleID: id, Kind: DiffKindConflict,
					DesiredVersion: want.RuleVersion, DesiredChecksum: want.Checksum,
					ActualVersion: got.RuleVersion, ActualChecksum: got.Checksum,
					RequiresManualConfirm: true,
				})
			case got.RuleVersion != want.RuleVersion || got.Checksum != want.Checksum:
				diffs = append(diffs, Diff{
					RuleID: id, Kind: DiffKindDiverged,
					DesiredVersion: want.RuleVersion, DesiredChecksum: want.Checksum,
					ActualVersion: got.RuleVersion, ActualChecksum: got.Checksum,
				})
			}
		}
	}
	if len(diffs) == 0 && desired.Version != actual.Version {
		diffs = append(diffs, Diff{
			RuleID: "_config", Kind: DiffKindDiverged,
			DesiredVersion: int(desired.Version), ActualVersion: int(actual.Version),
		})
	}
	return diffs
}

// ExportDiffCSV 导出对账差异 CSV，供运维排查与收尾演练留证。
func ExportDiffCSV(report Report) (string, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{
		"tenantId", "regionId", "state", "desiredVersion", "actualVersion",
		"ruleId", "kind", "desiredRuleVersion", "actualRuleVersion",
		"requiresManualConfirm",
	}); err != nil {
		return "", err
	}
	for _, diff := range report.Diffs {
		if err := writer.Write([]string{
			report.TenantID,
			report.RegionID,
			report.State,
			strconv.FormatInt(report.DesiredVersion, 10),
			strconv.FormatInt(report.ActualVersion, 10),
			diff.RuleID,
			diff.Kind,
			strconv.Itoa(diff.DesiredVersion),
			strconv.Itoa(diff.ActualVersion),
			strconv.FormatBool(diff.RequiresManualConfirm),
		}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return builder.String(), writer.Error()
}

func scopeKey(tenantID, regionID string) string {
	return tenantID + "_" + regionID
}

func bufferKey(tenantID, regionID, id string) string {
	return tenantID + "|" + regionID + "|" + id
}

func conflictKey(diff Diff) string {
	return fmt.Sprintf("%s|%d|%s|%d|%s", diff.RuleID, diff.DesiredVersion, diff.DesiredChecksum, diff.ActualVersion, diff.ActualChecksum)
}
