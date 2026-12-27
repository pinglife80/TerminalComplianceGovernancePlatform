// Package alerting 实现区域告警生命周期状态机、聚合去重、通知重试与审计。
// 设计依据：系统设计 §5.8、FR-ALT-01/02/04、STD-ENF-001 §12。
package alerting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrAlertNotFound     = errors.New("alerting: alert not found")
	ErrAlertForbidden    = errors.New("alerting: alert device group forbidden")
	ErrInvalidTransition = errors.New("alerting: invalid state transition")
	ErrInvalidAlert      = errors.New("alerting: invalid alert input")
	ErrScopeRequired     = errors.New("alerting: tenant and region scope required")
	ErrNotificationLease = errors.New("alerting: notification lease lost")
)

type Source string

const (
	SourceEnforcement    Source = "ENFORCEMENT"
	SourceReconciliation Source = "RECONCILIATION"
	SourceDelivery       Source = "DELIVERY"
	SourceCertificate    Source = "CERTIFICATE"
	SourceCapacity       Source = "CAPACITY"
	SourceIngest         Source = "INGEST"
	SourceAudit          Source = "AUDIT"
	SourcePlatform       Source = "PLATFORM"
)

func (s Source) Valid() bool {
	switch s {
	case SourceEnforcement, SourceReconciliation, SourceDelivery, SourceCertificate,
		SourceCapacity, SourceIngest, SourceAudit, SourcePlatform:
		return true
	default:
		return false
	}
}

type Level string

const (
	LevelLow      Level = "LOW"
	LevelMedium   Level = "MEDIUM"
	LevelHigh     Level = "HIGH"
	LevelCritical Level = "CRITICAL"
)

func (l Level) Valid() bool {
	switch l {
	case LevelLow, LevelMedium, LevelHigh, LevelCritical:
		return true
	default:
		return false
	}
}

type State string

const (
	StateNew          State = "NEW"
	StateAcknowledged State = "ACKNOWLEDGED"
	StateEscalated    State = "ESCALATED"
	StateResolved     State = "RESOLVED"
	StateClosed       State = "CLOSED"
)

func (s State) Valid() bool {
	switch s {
	case StateNew, StateAcknowledged, StateEscalated, StateResolved, StateClosed:
		return true
	default:
		return false
	}
}

func (s State) Active() bool {
	return s == StateNew || s == StateAcknowledged || s == StateEscalated
}

type Action string

const (
	ActionAck      Action = "ack"
	ActionEscalate Action = "escalate"
	ActionResolve  Action = "resolve"
	ActionClose    Action = "close"
)

func ParseAction(raw string) (Action, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ack":
		return ActionAck, true
	case "escalate":
		return ActionEscalate, true
	case "resolve":
		return ActionResolve, true
	case "close":
		return ActionClose, true
	default:
		return "", false
	}
}

type EventType string

const (
	EventCreated           EventType = "CREATED"
	EventRecurred          EventType = "RECURRED"
	EventAcknowledged      EventType = "ACKNOWLEDGED"
	EventEscalated         EventType = "ESCALATED"
	EventResolved          EventType = "RESOLVED"
	EventClosed            EventType = "CLOSED"
	EventNotificationError EventType = "NOTIFICATION_FAILED"
	EventDigest            EventType = "DIGEST"
)

// TransitionState 校验告警状态机合法迁移；非法迁移返回 ErrInvalidTransition。
func TransitionState(current State, action Action) (State, EventType, error) {
	switch action {
	case ActionAck:
		if current != StateNew {
			return "", "", invalidTransition(current, action)
		}
		return StateAcknowledged, EventAcknowledged, nil
	case ActionEscalate:
		if current != StateNew && current != StateAcknowledged {
			return "", "", invalidTransition(current, action)
		}
		return StateEscalated, EventEscalated, nil
	case ActionResolve:
		if current != StateNew && current != StateAcknowledged && current != StateEscalated {
			return "", "", invalidTransition(current, action)
		}
		return StateResolved, EventResolved, nil
	case ActionClose:
		if current != StateResolved {
			return "", "", invalidTransition(current, action)
		}
		return StateClosed, EventClosed, nil
	default:
		return "", "", invalidTransition(current, action)
	}
}

func invalidTransition(current State, action Action) error {
	return errors.Join(ErrInvalidTransition,
		errors.New("state "+string(current)+" cannot apply "+string(action)))
}

// Scope 限制告警操作仅访问一个租户与区域；DeviceGroups 非空时进一步限制设备组数据域（FR-GOV-01）。
type Scope struct {
	TenantID     string
	RegionID     string
	DeviceGroups []string
}

// AllowsDeviceGroup 判断设备组是否在授权数据域内；无限制时恒为 true。
func (s Scope) AllowsDeviceGroup(deviceGroup string) bool {
	if len(s.DeviceGroups) == 0 {
		return true
	}
	normalized := strings.TrimSpace(deviceGroup)
	for _, allowed := range s.DeviceGroups {
		if allowed == normalized {
			return true
		}
	}
	return false
}

type Alert struct {
	ID              string       `json:"-"`
	AlertID         string       `json:"alertId"`
	TenantID        string       `json:"tenantId"`
	RegionID        string       `json:"regionId"`
	Source          Source       `json:"source"`
	Kind            string       `json:"kind"`
	Level           Level        `json:"level"`
	State           State        `json:"state"`
	Title           string       `json:"title"`
	Message         string       `json:"message"`
	DeviceIDHash    string       `json:"deviceIdHash,omitempty"`
	DeviceGroup     string       `json:"deviceGroup,omitempty"`
	RuleID          string       `json:"ruleId,omitempty"`
	CommandID       string       `json:"commandId,omitempty"`
	ActionType      string       `json:"actionType,omitempty"`
	DedupKey        string       `json:"-"`
	Occurrences     int          `json:"occurrences"`
	Owner           string       `json:"owner,omitempty"`
	AcknowledgedBy  string       `json:"acknowledgedBy,omitempty"`
	AcknowledgedAt  *time.Time   `json:"acknowledgedAt,omitempty"`
	EscalatedBy     string       `json:"escalatedBy,omitempty"`
	EscalatedAt     *time.Time   `json:"escalatedAt,omitempty"`
	EscalationCount int          `json:"escalationCount"`
	ResolvedBy      string       `json:"resolvedBy,omitempty"`
	ResolvedAt      *time.Time   `json:"resolvedAt,omitempty"`
	ClosedBy        string       `json:"closedBy,omitempty"`
	ClosedAt        *time.Time   `json:"closedAt,omitempty"`
	FirstSeenAt     time.Time    `json:"firstSeenAt"`
	LastSeenAt      time.Time    `json:"lastSeenAt"`
	CreatedAt       time.Time    `json:"createdAt"`
	UpdatedAt       time.Time    `json:"updatedAt"`
	Version         int          `json:"version"`
	Events          []AlertEvent `json:"events,omitempty"`
}

type AlertEvent struct {
	ID         string    `json:"eventId"`
	EventType  EventType `json:"type"`
	FromState  State     `json:"fromState,omitempty"`
	ToState    State     `json:"toState"`
	Actor      string    `json:"actor"`
	Note       string    `json:"note"`
	OccurredAt time.Time `json:"occurredAt"`
	TraceID    string    `json:"traceId,omitempty"`
}

// DefaultAggregationWindow 是告警聚合窗口（系统设计 §5.8：同设备同规则 5 分钟内合并并计数）。
const DefaultAggregationWindow = 5 * time.Minute

type AlertInput struct {
	AlertID      string
	Source       Source
	Kind         string
	Level        Level
	Title        string
	Message      string
	DeviceIDHash string
	DeviceGroup  string
	RuleID       string
	CommandID    string
	ActionType   string
	DedupKey     string
	// SourceKey 是来源事件幂等键；相同 SourceKey 重复上报不重复计数，
	// 不同 SourceKey 在同一聚合窗口内命中同设备/规则/告警维度时合并计数。
	SourceKey            string
	OccurredAt           time.Time
	Actor                string
	TraceID              string
	SuppressNotification bool
}

func (in AlertInput) Validate() error {
	switch {
	case !in.Source.Valid():
		return invalidInput("source 非法")
	case strings.TrimSpace(in.Kind) == "" || len(in.Kind) > 64:
		return invalidInput("kind 长度必须在 1 到 64 之间")
	case !in.Level.Valid():
		return invalidInput("level 非法")
	case strings.TrimSpace(in.Title) == "" || utf8.RuneCountInString(in.Title) > 200:
		return invalidInput("title 长度必须在 1 到 200 之间")
	case strings.TrimSpace(in.Message) == "" || utf8.RuneCountInString(in.Message) > 1000:
		return invalidInput("message 长度必须在 1 到 1000 之间")
	case len(in.DedupKey) == 0 || len(in.DedupKey) > 256:
		return invalidInput("dedupKey 长度必须在 1 到 256 之间")
	case len(in.SourceKey) > 256:
		return invalidInput("sourceKey 不能超过 256 字符")
	case len(in.AlertID) > 128:
		return invalidInput("alertId 不能超过 128 字符")
	case len(in.ActionType) > 64:
		return invalidInput("actionType 不能超过 64 字符")
	case len(in.DeviceIDHash) > 0 && len(in.DeviceIDHash) != 64:
		return invalidInput("deviceIdHash 必须为 64 位十六进制")
	}
	return nil
}

func invalidInput(message string) error {
	return errors.Join(ErrInvalidAlert, errors.New(message))
}

// EscalationPolicy 配置告警两级升级（系统设计 §5.8）：
// 一级阈值到达后升级至区域负责人，二级阈值到达后升级至中心值班负责人；
// Targets/SecondTargets 为升级对象别名（写入告警 owner/通知 target），
// Channels/SecondChannels 为按升级级别指定的通知渠道顺序（逗号分隔，缺省沿用全局渠道链）。
type EscalationPolicy struct {
	Thresholds       map[Level]time.Duration
	SecondThresholds map[Level]time.Duration
	Targets          map[Level]string
	SecondTargets    map[Level]string
	Channels         map[Level]string
	SecondChannels   map[Level]string
}

func (p EscalationPolicy) Normalize() EscalationPolicy {
	thresholds := make(map[Level]time.Duration, len(p.Thresholds))
	if len(p.Thresholds) == 0 {
		thresholds[LevelCritical] = 5 * time.Minute
		thresholds[LevelHigh] = 15 * time.Minute
	} else {
		for level, threshold := range p.Thresholds {
			if threshold > 0 {
				thresholds[level] = threshold
			}
		}
	}
	secondThresholds := make(map[Level]time.Duration, len(thresholds))
	if len(p.SecondThresholds) == 0 {
		if len(p.Thresholds) == 0 {
			secondThresholds[LevelCritical] = 15 * time.Minute
			secondThresholds[LevelHigh] = 30 * time.Minute
		} else {
			for level, threshold := range thresholds {
				secondThresholds[level] = threshold * 2
			}
		}
	} else {
		for level, threshold := range p.SecondThresholds {
			if threshold > 0 && thresholds[level] > 0 && threshold > thresholds[level] {
				secondThresholds[level] = threshold
			}
		}
	}
	targets := map[Level]string{
		LevelCritical: "region-owner",
		LevelHigh:     "region-owner",
	}
	for level, target := range p.Targets {
		if validEscalationTargetLevel(level) && thresholdPresent(thresholds, level) {
			if trimmed := strings.TrimSpace(target); trimmed != "" {
				targets[level] = trimmed
			}
		}
	}
	secondTargets := map[Level]string{
		LevelCritical: "center-duty",
		LevelHigh:     "center-duty",
	}
	for level, target := range p.SecondTargets {
		if validEscalationTargetLevel(level) && secondThresholds[level] > 0 {
			if trimmed := strings.TrimSpace(target); trimmed != "" {
				secondTargets[level] = trimmed
			}
		}
	}
	return EscalationPolicy{
		Thresholds:       thresholds,
		SecondThresholds: secondThresholds,
		Targets:          targets,
		SecondTargets:    secondTargets,
		Channels:         copyChannelMap(p.Channels),
		SecondChannels:   copyChannelMap(p.SecondChannels),
	}
}

func copyChannelMap(source map[Level]string) map[Level]string {
	if len(source) == 0 {
		return nil
	}
	out := make(map[Level]string, len(source))
	for level, channels := range source {
		if validEscalationTargetLevel(level) {
			if trimmed := strings.TrimSpace(channels); trimmed != "" {
				out[level] = trimmed
			}
		}
	}
	return out
}

func thresholdPresent(values map[Level]time.Duration, level Level) bool {
	return values[level] > 0
}

func validEscalationTargetLevel(level Level) bool {
	return level == LevelLow || level == LevelMedium || level == LevelHigh || level == LevelCritical
}

// ParseEscalationTargets 解析环境变量 ALERT_ESCALATION_TARGETS，格式：
// LEVEL=一级目标,二级目标;LEVEL=一级目标,二级目标（如 HIGH=region-duty,center-duty）。
// 空字符串返回 nil 映射，使用 Normalize 的默认目标别名。
func ParseEscalationTargets(raw string) (map[Level]string, map[Level]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, nil
	}
	first := map[Level]string{}
	second := map[Level]string{}
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		levelRaw, targetsRaw, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, nil, fmt.Errorf("alerting: escalation target entry %q must be LEVEL=first,second", entry)
		}
		level := Level(strings.ToUpper(strings.TrimSpace(levelRaw)))
		if !level.Valid() {
			return nil, nil, fmt.Errorf("alerting: invalid escalation level %q", levelRaw)
		}
		if _, duplicate := first[level]; duplicate {
			return nil, nil, fmt.Errorf("alerting: duplicate escalation level %q", level)
		}
		parts := strings.Split(targetsRaw, ",")
		if len(parts) != 2 {
			return nil, nil, fmt.Errorf("alerting: escalation level %q requires first,second targets", level)
		}
		firstTarget := strings.TrimSpace(parts[0])
		secondTarget := strings.TrimSpace(parts[1])
		if firstTarget == "" || secondTarget == "" {
			return nil, nil, fmt.Errorf("alerting: escalation targets for %q must not be empty", level)
		}
		if len(firstTarget) > 128 || len(secondTarget) > 128 {
			return nil, nil, fmt.Errorf("alerting: escalation targets for %q exceed 128 characters", level)
		}
		first[level] = firstTarget
		second[level] = secondTarget
	}
	return first, second, nil
}

// ParseEscalationChannels 解析环境变量 ALERT_ESCALATION_CHANNELS，格式：
// LEVEL=一级渠道1,渠道2/二级渠道1,渠道2;LEVEL=...（如 HIGH=webhook,email/webhook,sms）。
// 空字符串返回 nil 映射，沿用全局 ALERT_NOTIFY_CHANNELS 渠道链；渠道必须在 webhook/email/sms/im/log 内。
func ParseEscalationChannels(raw string) (map[Level]string, map[Level]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil, nil
	}
	first := map[Level]string{}
	second := map[Level]string{}
	for _, entry := range strings.Split(raw, ";") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		levelRaw, body, ok := strings.Cut(entry, "=")
		if !ok {
			return nil, nil, fmt.Errorf("alerting: escalation channel entry %q must be LEVEL=first/second", entry)
		}
		level := Level(strings.ToUpper(strings.TrimSpace(levelRaw)))
		if !validEscalationTargetLevel(level) {
			return nil, nil, fmt.Errorf("alerting: invalid escalation level %q", levelRaw)
		}
		if _, duplicate := first[level]; duplicate {
			return nil, nil, fmt.Errorf("alerting: duplicate escalation level %q", level)
		}
		stages := strings.Split(body, "/")
		if len(stages) != 2 {
			return nil, nil, fmt.Errorf("alerting: escalation channels for %q require first/second stage", level)
		}
		firstChannels, err := normalizeEscalationChannelList(stages[0])
		if err != nil {
			return nil, nil, fmt.Errorf("alerting: level %q first level: %w", level, err)
		}
		secondChannels, err := normalizeEscalationChannelList(stages[1])
		if err != nil {
			return nil, nil, fmt.Errorf("alerting: level %q second level: %w", level, err)
		}
		first[level] = firstChannels
		second[level] = secondChannels
	}
	return first, second, nil
}

func normalizeEscalationChannelList(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" || strings.EqualFold(strings.TrimSpace(raw), "primary") {
		return "", nil
	}
	seen := map[string]bool{}
	var names []string
	for _, part := range strings.Split(raw, ",") {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			continue
		}
		switch name {
		case "webhook", "email", "sms", "im", "log":
		default:
			return "", fmt.Errorf("unsupported notification channel %q", name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return "", fmt.Errorf("notification channel list must not be empty")
	}
	joined := strings.Join(names, ",")
	if len(joined) > 32 {
		return "", fmt.Errorf("notification channel list exceeds 32 characters")
	}
	return joined, nil
}

type NotificationPolicy struct {
	MaxAttempts int
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
}

func (p NotificationPolicy) Normalize() NotificationPolicy {
	if p.MaxAttempts <= 0 {
		p.MaxAttempts = 3
	}
	if p.BaseBackoff <= 0 {
		p.BaseBackoff = time.Second
	}
	if p.MaxBackoff <= 0 {
		p.MaxBackoff = 30 * time.Second
	}
	return p
}

func (p NotificationPolicy) Backoff(attempt int) time.Duration {
	p = p.Normalize()
	if attempt <= 0 {
		attempt = 1
	}
	delay := p.BaseBackoff
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= p.MaxBackoff {
			return p.MaxBackoff
		}
	}
	if delay > p.MaxBackoff {
		return p.MaxBackoff
	}
	return delay
}

type AlertFilter struct {
	State       State
	Level       Level
	Source      Source
	DeviceGroup string
}

type Paging struct {
	Page     int
	PageSize int
}

type AlertPage struct {
	Items    []Alert `json:"items"`
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
	Total    int     `json:"total"`
}

// MaintenanceWindow 定义告警通知静默/维护窗口；窗口内仍保留告警与事件，仅延迟通知并在窗口结束后补发。
type MaintenanceWindow struct {
	ID        string    `json:"windowId,omitempty"`
	Name      string    `json:"name"`
	StartsAt  time.Time `json:"startsAt"`
	EndsAt    time.Time `json:"endsAt"`
	Sources   []Source  `json:"sources,omitempty"`
	Levels    []Level   `json:"levels,omitempty"`
	Kinds     []string  `json:"kinds,omitempty"`
	Note      string    `json:"note,omitempty"`
	CreatedBy string    `json:"createdBy,omitempty"`
}

const (
	maintenanceWindowIDPattern = `^[A-Za-z0-9_-]{1,64}$`
	maxMaintenanceWindowSpan   = 30 * 24 * time.Hour
)

// NormalizeAndValidate 规范化维护窗口并校验时间与过滤条件。
func (w *MaintenanceWindow) NormalizeAndValidate() error {
	if w == nil {
		return invalidInput("maintenance window 不能为空")
	}
	w.ID = strings.TrimSpace(w.ID)
	w.Name = strings.TrimSpace(w.Name)
	w.Note = strings.TrimSpace(w.Note)
	w.CreatedBy = strings.TrimSpace(w.CreatedBy)
	if w.ID != "" && !validMaintenanceWindowID(w.ID) {
		return invalidInput("maintenance window windowId 仅允许字母、数字、下划线、连字符（1-64 字符）")
	}
	if w.Name == "" || utf8.RuneCountInString(w.Name) > 128 {
		return invalidInput("maintenance window name 长度必须在 1 到 128 之间")
	}
	if utf8.RuneCountInString(w.Note) > 500 {
		return invalidInput("maintenance window note 不能超过 500 字符")
	}
	if len(w.CreatedBy) > 128 {
		return invalidInput("maintenance window createdBy 不能超过 128 字符")
	}
	if w.StartsAt.IsZero() || w.EndsAt.IsZero() || !w.EndsAt.After(w.StartsAt) {
		return invalidInput("maintenance window 必须包含合法时间且 endsAt 晚于 startsAt")
	}
	if w.EndsAt.Sub(w.StartsAt) > maxMaintenanceWindowSpan {
		return invalidInput("maintenance window 时间跨度不能超过 30 天")
	}
	w.StartsAt = w.StartsAt.UTC()
	w.EndsAt = w.EndsAt.UTC()
	for index := range w.Sources {
		w.Sources[index] = Source(strings.ToUpper(strings.TrimSpace(string(w.Sources[index]))))
		if !w.Sources[index].Valid() {
			return invalidInput("maintenance window source 非法")
		}
	}
	for index := range w.Levels {
		w.Levels[index] = Level(strings.ToUpper(strings.TrimSpace(string(w.Levels[index]))))
		if !w.Levels[index].Valid() {
			return invalidInput("maintenance window level 非法")
		}
	}
	for index := range w.Kinds {
		w.Kinds[index] = strings.ToUpper(strings.TrimSpace(w.Kinds[index]))
		if w.Kinds[index] == "" || len(w.Kinds[index]) > 64 {
			return invalidInput("maintenance window kind 长度必须在 1 到 64 之间")
		}
	}
	return nil
}

func validMaintenanceWindowID(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, char := range value {
		if (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || char == '_' || char == '-' {
			continue
		}
		return false
	}
	return true
}

// ActiveAt 返回给定时刻是否处于维护窗口内（左闭右开）。
func (w MaintenanceWindow) ActiveAt(now time.Time) bool {
	return !now.Before(w.StartsAt) && now.Before(w.EndsAt)
}

// Matches 判断告警是否命中维护窗口过滤条件；未配置过滤条件表示全部匹配。
func (w MaintenanceWindow) Matches(source Source, kind string, level Level) bool {
	if len(w.Sources) > 0 {
		matched := false
		for _, candidate := range w.Sources {
			if strings.EqualFold(string(candidate), string(source)) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(w.Levels) > 0 {
		matched := false
		for _, candidate := range w.Levels {
			if strings.EqualFold(string(candidate), string(level)) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if len(w.Kinds) > 0 {
		matched := false
		for _, candidate := range w.Kinds {
			if strings.EqualFold(candidate, kind) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// ParseMaintenanceWindows 解析环境变量/文件中的维护窗口 JSON 数组；空字符串表示无窗口。
func ParseMaintenanceWindows(raw string) ([]MaintenanceWindow, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	var windows []MaintenanceWindow
	if err := decoder.Decode(&windows); err != nil {
		return nil, fmt.Errorf("alerting: decode maintenance windows: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("alerting: maintenance windows must be a single JSON array")
	}
	for index := range windows {
		if err := windows[index].NormalizeAndValidate(); err != nil {
			return nil, fmt.Errorf("alerting: maintenance window[%d]: %w", index, err)
		}
	}
	return windows, nil
}

// Notification 是持久化通知重试任务的最小视图。
type Notification struct {
	ID           string
	TenantID     string
	RegionID     string
	AlertUUID    string
	AlertID      string
	AlertTitle   string
	AlertLevel   Level
	AlertState   State
	AlertMessage string
	AlertSource  Source
	AlertKind    string
	EventType    EventType
	Channel      string
	Target       string
	Attempts     int
	MaxAttempts  int
	Payload      []byte
}

// ActionAlert 是处置/对账告警源的中立视图。
type ActionAlert struct {
	Kind         string
	CommandID    string
	DeviceIDHash string
	RuleID       string
	ActionType   string
	Message      string
	At           time.Time
}

type ActionAlertSource interface {
	ListActionAlerts(ctx context.Context, scope Scope, limit int) ([]ActionAlert, error)
}

// CapacitySnapshot 是容量监控使用的接入计数视图。
type CapacitySnapshot struct {
	DeadLettered  uint64
	RateLimited   uint64
	Backpressured uint64
	SinkErrors    uint64
}

// CertificateTarget 是证书到期监控目标。
type CertificateTarget struct {
	Label    string
	CertFile string
}
