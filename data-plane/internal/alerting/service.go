package alerting

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

// Store 是告警生命周期服务依赖的持久化能力。
type Store interface {
	Record(context.Context, Scope, AlertInput) (Alert, AlertEvent, bool, error)
	Transition(context.Context, Scope, string, Action, string, string, string, time.Time) (Alert, AlertEvent, error)
	EscalateOverdue(context.Context, Scope, EscalationPolicy, time.Time) ([]AlertEscalation, error)
	ListAlerts(context.Context, Scope, AlertFilter, Paging) (AlertPage, error)
	GetAlert(context.Context, Scope, string) (Alert, error)
	ListDeliveryFailures(context.Context, Scope, int) ([]DeliveryFailure, error)
	ClaimNotification(context.Context, Scope, string, time.Duration, time.Time) (Notification, bool, error)
	DeferNotification(context.Context, Scope, string, time.Time, string, time.Time) (bool, error)
	MarkNotificationSent(context.Context, Scope, string, time.Time) error
	MarkNotificationFailed(context.Context, Scope, string, string, time.Duration, time.Time) (bool, error)
}

// RelatedAlertClosure 是动态解封自动关闭的关联告警及其状态迁移事件。
type RelatedAlertClosure struct {
	Alert         Alert
	ResolvedEvent AlertEvent
	ClosedEvent   AlertEvent
}

// RelatedAlertCloser 是支持按设备与规则关闭关联告警的可选存储能力。
type RelatedAlertCloser interface {
	CloseRelatedByDeviceRule(
		ctx context.Context,
		scope Scope,
		deviceIDHash, ruleID, actor, note string,
		now time.Time,
	) ([]RelatedAlertClosure, error)
}

// AuditAppender 是区域审计链追加依赖，生产由 regionaudit.Writer 实现。
type AuditAppender interface {
	Append(context.Context, regionaudit.Entry) error
}

type CapacityPolicy struct {
	BackpressureThreshold uint64
	DeadLetterThreshold   uint64
}

type ServiceOptions struct {
	EscalationPolicy   EscalationPolicy
	NotificationPolicy NotificationPolicy
	CapacityPolicy     CapacityPolicy
	PlatformOps        PlatformOpsPolicy
	MaintenanceWindows []MaintenanceWindow
	WindowStore        MaintenanceWindowStore
	SuppressionRules   SuppressionRuleStore
	PrimaryAdapter     NotificationAdapter
	FallbackAdapter    NotificationAdapter
	WorkerID           string
	Now                func() time.Time
}

type Service struct {
	store              Store
	audit              AuditAppender
	escalationPolicy   EscalationPolicy
	notificationPolicy NotificationPolicy
	capacityPolicy     CapacityPolicy
	platformOps        PlatformOpsPolicy
	maintenanceWindows []MaintenanceWindow
	windowStore        MaintenanceWindowStore
	suppressionRules   SuppressionRuleStore
	primary            NotificationAdapter
	fallback           NotificationAdapter
	workerID           string
	now                func() time.Time

	platformMu          sync.Mutex
	platformBaseline    PlatformCounters
	platformHasBaseline bool
}

func NewService(store Store, audit AuditAppender, options ServiceOptions) *Service {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	workerID := options.WorkerID
	if workerID == "" {
		workerID = "alert-worker"
	}
	return &Service{
		store: store, audit: audit,
		escalationPolicy:   options.EscalationPolicy.Normalize(),
		notificationPolicy: options.NotificationPolicy.Normalize(),
		capacityPolicy:     options.CapacityPolicy,
		platformOps:        options.PlatformOps.Normalize(),
		maintenanceWindows: append([]MaintenanceWindow(nil), options.MaintenanceWindows...),
		windowStore:        options.WindowStore,
		suppressionRules:   options.SuppressionRules,
		primary:            options.PrimaryAdapter,
		fallback:           options.FallbackAdapter,
		workerID:           workerID,
		now:                now,
	}
}

func (s *Service) Record(ctx context.Context, scope Scope, input AlertInput) (Alert, error) {
	alert, _, _, err := s.recordAndAudit(ctx, scope, input)
	return alert, err
}

func (s *Service) recordAndAudit(
	ctx context.Context, scope Scope, input AlertInput,
) (Alert, AlertEvent, bool, error) {
	now := s.now().UTC()
	if input.OccurredAt.IsZero() {
		input.OccurredAt = now
	}
	suppressedBy := s.applySuppression(ctx, scope, &input)
	alert, event, created, err := s.store.Record(ctx, scope, input)
	if err != nil {
		return Alert{}, AlertEvent{}, false, err
	}
	if !created || s.audit == nil {
		return alert, event, created, nil
	}
	detail := map[string]any{
		"alert_id": alert.AlertID, "event_id": event.ID,
		"source": alert.Source, "kind": alert.Kind, "level": alert.Level,
		"state": alert.State, "occurrences": alert.Occurrences,
		"title": alert.Title, "device_id_hash": alert.DeviceIDHash,
		"rule_id": alert.RuleID, "command_id": alert.CommandID,
		"action_type": alert.ActionType,
	}
	if suppressedBy != "" {
		detail["suppressed_by"] = suppressedBy
	}
	after, err := json.Marshal(detail)
	if err != nil {
		return alert, event, created, fmt.Errorf("alerting: encode created audit: %w", err)
	}
	if err := s.appendAudit(ctx, scope, "system", "alert.created", alert.AlertID,
		nil, after, "SUCCESS", input.TraceID, event.OccurredAt, "event_id", event.ID); err != nil {
		return alert, event, created, err
	}
	return alert, event, created, nil
}

// applySuppression 按当前生效的抑制规则设置通知抑制标记，返回命中的规则 ID。
// 查询失败时 fail-open（保留告警与通知），避免抑制配置存储故障导致告警静默丢失。
func (s *Service) applySuppression(ctx context.Context, scope Scope, input *AlertInput) string {
	if s == nil || s.suppressionRules == nil || input == nil {
		return ""
	}
	reference := input.OccurredAt
	if reference.IsZero() {
		reference = s.now().UTC()
	}
	rules, err := s.suppressionRules.ListActiveSuppressionRules(ctx, scope, reference)
	if err != nil {
		return ""
	}
	for _, rule := range rules {
		if rule.ActiveAt(reference) && rule.MatchesInput(*input) {
			input.SuppressNotification = true
			return rule.ID
		}
	}
	return ""
}

func (s *Service) Transition(
	ctx context.Context, scope Scope, alertID string, action Action, actor, note string,
) (Alert, error) {
	now := s.now().UTC()
	alert, event, err := s.store.Transition(ctx, scope, alertID, action, actor, note, "", now)
	if err != nil {
		return Alert{}, err
	}
	if err := s.auditEvent(ctx, scope, event, alert.AlertID, actor, note, ""); err != nil {
		return alert, err
	}
	return alert, nil
}

// CloseRelatedByDeviceRule 在动态解封后自动关闭同设备同规则的活跃告警。
// 告警按合法状态机迁移到 RESOLVED→CLOSED，写入事件与审计，并丢弃待发送的旧通知。
func (s *Service) CloseRelatedByDeviceRule(
	ctx context.Context, scope Scope, deviceIDHash, ruleID, actor, note string,
) (int, error) {
	if strings.TrimSpace(scope.TenantID) == "" || strings.TrimSpace(scope.RegionID) == "" {
		return 0, ErrScopeRequired
	}
	deviceIDHash = strings.ToLower(strings.TrimSpace(deviceIDHash))
	if len(deviceIDHash) != 64 {
		return 0, invalidInput("deviceIdHash 必须为 64 位十六进制")
	}
	if _, err := hex.DecodeString(deviceIDHash); err != nil {
		return 0, invalidInput("deviceIdHash 必须为 64 位十六进制")
	}
	ruleID = strings.TrimSpace(ruleID)
	if ruleID == "" || len(ruleID) > 128 {
		return 0, invalidInput("ruleId 不能为空且不超过 128 字符")
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		actor = "system"
	}
	if len(actor) > 128 {
		return 0, invalidInput("actor 不能超过 128 字符")
	}
	note = truncateRunes(strings.TrimSpace(note), 500)
	closer, ok := s.store.(RelatedAlertCloser)
	if !ok {
		return 0, nil
	}
	now := s.now().UTC()
	closures, err := closer.CloseRelatedByDeviceRule(
		ctx, scope, deviceIDHash, ruleID, actor, note, now)
	if err != nil {
		return 0, err
	}
	var failures []error
	for _, closure := range closures {
		if err := s.auditEvent(ctx, scope, closure.ResolvedEvent, closure.Alert.AlertID, actor, note, ""); err != nil {
			failures = append(failures, err)
		}
		if err := s.auditEvent(ctx, scope, closure.ClosedEvent, closure.Alert.AlertID, actor, note, ""); err != nil {
			failures = append(failures, err)
		}
	}
	return len(closures), errors.Join(failures...)
}

func (s *Service) List(
	ctx context.Context, scope Scope, filter AlertFilter, paging Paging,
) (AlertPage, error) {
	return s.store.ListAlerts(ctx, scope, filter, paging)
}

func (s *Service) Get(ctx context.Context, scope Scope, alertID string) (Alert, error) {
	return s.store.GetAlert(ctx, scope, alertID)
}

// EscalateOverdue 执行到期升级扫描并对每条自动升级写审计。
func (s *Service) EscalateOverdue(ctx context.Context, scope Scope) (int, error) {
	escalations, err := s.store.EscalateOverdue(
		ctx, scope, s.escalationPolicy, s.now().UTC())
	if err != nil {
		return 0, err
	}
	var failures []error
	for _, item := range escalations {
		if s.audit == nil {
			continue
		}
		after, marshalErr := transitionAfter(item.Alert, item.Event)
		if marshalErr != nil {
			failures = append(failures, marshalErr)
			continue
		}
		if err := s.appendAudit(ctx, scope, "system", "alert."+strings.ToLower(string(item.Event.EventType)),
			item.Alert.AlertID, nil, after, "SUCCESS", "", item.Event.OccurredAt,
			"event_id", item.Event.ID); err != nil {
			failures = append(failures, err)
		}
	}
	return len(escalations), errors.Join(failures...)
}

// SyncActionAlerts 将处置/对账 action_alert 同步为统一告警，确定性 ID 保证幂等。
func (s *Service) SyncActionAlerts(ctx context.Context, scope Scope, source ActionAlertSource) (int, error) {
	if source == nil {
		return 0, nil
	}
	rows, err := source.ListActionAlerts(ctx, scope, 100)
	if err != nil {
		return 0, fmt.Errorf("alerting: list action alerts: %w", err)
	}
	createdCount := 0
	var failures []error
	now := s.now().UTC()
	for _, row := range rows {
		input, ok, err := actionAlertInput(row, now)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !ok {
			continue
		}
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if created {
			createdCount++
		}
	}
	return createdCount, errors.Join(failures...)
}

func actionAlertInput(row ActionAlert, now time.Time) (AlertInput, bool, error) {
	commandID := strings.TrimSpace(row.CommandID)
	if commandID == "" {
		return AlertInput{}, false, nil
	}
	occurred := row.At
	if occurred.IsZero() {
		occurred = now
	}
	message := strings.TrimSpace(row.Message)
	if message == "" {
		message = "处置告警: " + row.Kind
	}
	message = truncateRunes(message, 1000)
	key := ""
	input := AlertInput{
		Source: SourceEnforcement, Kind: strings.TrimSpace(row.Kind), Level: LevelHigh,
		DeviceIDHash: strings.ToLower(strings.TrimSpace(row.DeviceIDHash)),
		RuleID:       strings.TrimSpace(row.RuleID),
		ActionType:   strings.ToUpper(strings.TrimSpace(row.ActionType)),
		CommandID:    commandID, OccurredAt: occurred, Actor: "result-consumer",
		Message: message,
	}
	switch strings.ToUpper(row.Kind) {
	case "ROLLED_BACK":
		key = "reconciliation:readback-mismatch:" + commandID
		input.Source = SourceReconciliation
		input.Kind = "READBACK_MISMATCH"
		input.Title = "处置回读不一致已回滚"
	case "ROLLBACK_FAILED":
		key = "enforcement:rollback-failed:" + commandID
		input.Kind = "ROLLBACK_FAILED"
		input.Level = LevelCritical
		input.Title = "处置补偿回滚失败"
	default:
		key = "enforcement:execution-failed:" + commandID
		input.Kind = "EXECUTION_FAILED"
		input.Title = "处置执行失败"
	}
	input.DedupKey = key
	input.SourceKey = key
	return input, true, nil
}

func deterministicAlertID(key string) string {
	digest := sha256.Sum256([]byte(key))
	return "alt-" + hex.EncodeToString(digest[:16])
}

// EvaluateDeliveryFailures 将 outbox 投递失败同步为统一告警。
func (s *Service) EvaluateDeliveryFailures(ctx context.Context, scope Scope) (int, error) {
	failures, err := s.store.ListDeliveryFailures(ctx, scope, 100)
	if err != nil {
		return 0, err
	}
	createdCount := 0
	var errs []error
	now := s.now().UTC()
	for _, failure := range failures {
		key := "delivery:outbox:" + failure.OutboxID
		reason := strings.TrimSpace(failure.LastError)
		if reason == "" {
			reason = "投递重试中"
		}
		occurred := failure.CreatedAt
		if occurred.IsZero() {
			occurred = now
		}
		input := AlertInput{
			AlertID: deterministicAlertID(key), Source: SourceDelivery,
			Kind: "OUTBOX_PUBLISH_FAILED", Level: LevelHigh,
			Title:    "检测结果投递失败",
			Message:  truncateRunes("outbox 事件 "+failure.OutboxID+" 投递失败: "+reason, 1000),
			DedupKey: key, OccurredAt: occurred, Actor: "system",
		}
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if created {
			createdCount++
		}
	}
	return createdCount, errors.Join(errs...)
}

// EvaluateCapacity 根据接入计数阈值产生容量类告警。
func (s *Service) EvaluateCapacity(
	ctx context.Context, scope Scope, snapshot CapacitySnapshot,
) (int, error) {
	now := s.now().UTC()
	createdCount := 0
	var errs []error
	backpressure := snapshot.Backpressured + snapshot.RateLimited + snapshot.SinkErrors
	if s.capacityPolicy.BackpressureThreshold > 0 &&
		backpressure >= s.capacityPolicy.BackpressureThreshold {
		input := AlertInput{
			Source: SourceCapacity, Kind: "INGEST_BACKPRESSURE", Level: LevelHigh,
			Title: "接入背压或丢弃超过阈值",
			Message: fmt.Sprintf("backpressured=%d rate_limited=%d sink_errors=%d",
				snapshot.Backpressured, snapshot.RateLimited, snapshot.SinkErrors),
			DedupKey: "capacity:ingest-backpressure", OccurredAt: now, Actor: "system",
		}
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			errs = append(errs, err)
		} else if created {
			createdCount++
		}
	}
	if s.capacityPolicy.DeadLetterThreshold > 0 &&
		snapshot.DeadLettered >= s.capacityPolicy.DeadLetterThreshold {
		input := AlertInput{
			Source: SourceCapacity, Kind: "INGEST_DEAD_LETTER", Level: LevelHigh,
			Title:    "接入死信超过阈值",
			Message:  fmt.Sprintf("dead_lettered=%d", snapshot.DeadLettered),
			DedupKey: "capacity:ingest-dlq", OccurredAt: now, Actor: "system",
		}
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			errs = append(errs, err)
		} else if created {
			createdCount++
		}
	}
	return createdCount, errors.Join(errs...)
}

// EvaluateCertificates 检查配置证书到期情况，提前产生证书类告警。
func (s *Service) EvaluateCertificates(
	ctx context.Context, scope Scope, targets []CertificateTarget, warning time.Duration,
) (int, error) {
	if warning <= 0 {
		warning = 30 * 24 * time.Hour
	}
	now := s.now().UTC()
	createdCount := 0
	var errs []error
	expiringKeys := map[string]bool{}
	healthyLabels := map[string]bool{}
	for _, target := range targets {
		certFile := strings.TrimSpace(target.CertFile)
		if certFile == "" {
			continue
		}
		label := strings.TrimSpace(target.Label)
		if label == "" {
			label = "certificate"
		}
		notAfter, err := certificateNotAfter(certFile)
		if err != nil {
			errs = append(errs, fmt.Errorf("alerting: inspect certificate %s: %w", target.Label, err))
			continue
		}
		if notAfter.After(now.Add(warning)) {
			healthyLabels[label] = true
			continue
		}
		level := LevelHigh
		if !notAfter.After(now) || notAfter.Sub(now) <= 7*24*time.Hour {
			level = LevelCritical
		}
		key := fmt.Sprintf("certificate:%s:%s", label, notAfter.UTC().Format(time.RFC3339))
		expiringKeys[key] = true
		remaining := notAfter.Sub(now)
		message := fmt.Sprintf("证书 %s 将于 %s 到期（剩余 %s）",
			label, notAfter.UTC().Format(time.RFC3339), remaining.Truncate(time.Second))
		if !notAfter.After(now) {
			message = fmt.Sprintf("证书 %s 已于 %s 过期", label, notAfter.UTC().Format(time.RFC3339))
		}
		input := AlertInput{
			AlertID: deterministicAlertID(key), Source: SourceCertificate,
			Kind: "CERTIFICATE_EXPIRING", Level: level,
			Title: "采集证书到期风险", Message: message,
			DedupKey: key, OccurredAt: now, Actor: "system",
		}
		_, _, created, err := s.recordAndAudit(ctx, scope, input)
		if err != nil {
			errs = append(errs, err)
		} else if created {
			createdCount++
		}
	}
	if len(healthyLabels) > 0 {
		if err := s.resolveRecoveredCertificates(
			ctx, scope, healthyLabels, expiringKeys, now); err != nil {
			errs = append(errs, err)
		}
	}
	return createdCount, errors.Join(errs...)
}

// resolveRecoveredCertificates 将已续期/不再临近到期的证书告警自动迁移到 RESOLVED；
// 文件不可读或已移除的目标保持原告警，避免因巡检失败误消警。
func (s *Service) resolveRecoveredCertificates(
	ctx context.Context, scope Scope,
	healthyLabels, expiringKeys map[string]bool, now time.Time,
) error {
	resolver, ok := s.store.(DedupeRecoveryStore)
	if !ok {
		return nil
	}
	var errs []error
	const pageSize = 200
	for page := 1; page <= 50; page++ {
		result, err := s.store.ListAlerts(
			ctx, scope, AlertFilter{Source: SourceCertificate}, Paging{Page: page, PageSize: pageSize})
		if err != nil {
			return err
		}
		for _, alert := range result.Items {
			if !alert.State.Active() || alert.Kind != "CERTIFICATE_EXPIRING" ||
				expiringKeys[alert.DedupKey] {
				continue
			}
			label := certificateLabelFromDedupeKey(alert.DedupKey)
			if label == "" || !healthyLabels[label] {
				continue
			}
			const note = "certificate renewed or no longer expiring"
			resolvedAlert, event, resolved, err := resolver.ResolveActiveByDedupe(
				ctx, scope, alert.DedupKey, "system", note, now)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if resolved && s.audit != nil {
				if auditErr := s.auditEvent(
					ctx, scope, event, resolvedAlert.AlertID, "system", note, ""); auditErr != nil {
					errs = append(errs, auditErr)
				}
			}
		}
		if len(result.Items) == 0 || page*pageSize >= result.Total {
			break
		}
	}
	return errors.Join(errs...)
}

func certificateLabelFromDedupeKey(key string) string {
	const prefix = "certificate:"
	const timestampLength = 20 // RFC3339 UTC 秒级时间戳
	if !strings.HasPrefix(key, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(key, prefix)
	if len(rest) <= timestampLength+1 || rest[len(rest)-timestampLength-1] != ':' {
		return ""
	}
	return rest[:len(rest)-timestampLength-1]
}

func certificateNotAfter(path string) (time.Time, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return time.Time{}, err
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return time.Time{}, errors.New("no PEM certificate block")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, err
	}
	return certificate.NotAfter.UTC(), nil
}

// notificationAdapter 根据升级渠道偏好选择链路；非 primary 且在链路中无命中时回退全局 primary。
func (s *Service) notificationAdapter(notification Notification) NotificationAdapter {
	channel := strings.TrimSpace(notification.Channel)
	if channel != "" && !strings.EqualFold(channel, "primary") {
		if selector, ok := s.primary.(interface {
			Select(string) NotificationAdapter
		}); ok {
			if selected := selector.Select(channel); selected != nil {
				return selected
			}
		}
	}
	return s.primary
}

// ProcessNotifications 处理到期通知：失败重试、降级并产生失败告警与审计。
func (s *Service) ProcessNotifications(ctx context.Context, scope Scope) (int, error) {
	now := s.now().UTC()
	processed := 0
	var failures []error
	windows := append([]MaintenanceWindow(nil), s.maintenanceWindows...)
	if s.windowStore != nil {
		dynamicWindows, err := s.windowStore.ListMaintenanceWindows(ctx, scope)
		if err != nil {
			failures = append(failures, fmt.Errorf("alerting: load maintenance windows: %w", err))
		} else {
			windows = append(windows, dynamicWindows...)
		}
	}
	deferredDue := []Notification{}
	for processed < 50 && ctx.Err() == nil {
		notification, claimed, err := s.store.ClaimNotification(
			ctx, scope, s.workerID, 30*time.Second, now)
		if err != nil {
			failures = append(failures, err)
			break
		}
		if !claimed {
			break
		}
		processed++
		if window, matched := activeMaintenanceWindow(notification, now, windows); matched {
			if _, err := s.store.DeferNotification(
				ctx, scope, notification.ID, window.EndsAt, window.Name, now); err != nil {
				failures = append(failures, err)
				continue
			}
			if s.audit != nil {
				after, err := json.Marshal(map[string]any{
					"notification_id": notification.ID, "alert_id": notification.AlertID,
					"window": window.Name, "deferred_until": window.EndsAt.UTC().Format(time.RFC3339),
					"note": window.Note,
				})
				if err != nil {
					failures = append(failures, err)
				} else if err := s.appendAudit(ctx, scope, "system", "alert.notification.deferred",
					notification.AlertID, nil, after, "SUCCESS", "", now,
					"notification_id", notification.ID); err != nil {
					failures = append(failures, err)
				}
			}
			continue
		}
		if deferredWindowName(notification) != "" {
			deferredDue = append(deferredDue, notification)
			continue
		}
		adapter := s.notificationAdapter(notification)
		if adapter == nil {
			adapter = s.fallback
		}
		var sendErr error
		if adapter == nil {
			sendErr = errors.New("no notification adapter configured")
		} else {
			sendErr = adapter.Send(ctx, notification)
		}
		if sendErr == nil {
			if err := s.store.MarkNotificationSent(ctx, scope, notification.ID, now); err != nil {
				failures = append(failures, err)
			}
			continue
		}
		sanitized := sanitizeNotificationError(sendErr)
		backoff := s.notificationPolicy.Backoff(notification.Attempts)
		final, err := s.store.MarkNotificationFailed(
			ctx, scope, notification.ID, sanitized, backoff, now)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if !final {
			continue
		}
		degraded := false
		if s.fallback != nil && s.fallback != adapter {
			if fallbackErr := s.fallback.Send(ctx, notification); fallbackErr == nil {
				degraded = true
			}
		}
		failureInput := AlertInput{
			Source: SourceDelivery, Kind: "NOTIFICATION_FAILED", Level: LevelHigh,
			Title: "告警通知发送失败",
			Message: truncateRunes(fmt.Sprintf("告警 %s 通知 %d 次尝试后失败: %s",
				notification.AlertID, notification.Attempts, sanitized), 1000),
			DedupKey:   "notification-failed:" + notification.ID,
			OccurredAt: now, Actor: "system", SuppressNotification: true,
		}
		if _, _, _, err := s.recordAndAudit(ctx, scope, failureInput); err != nil {
			failures = append(failures, err)
		}
		if s.audit != nil {
			after, err := json.Marshal(map[string]any{
				"notification_id": notification.ID, "alert_id": notification.AlertID,
				"attempts": notification.Attempts, "max_attempts": notification.MaxAttempts,
				"error": sanitized, "fallback_degraded": degraded,
			})
			if err != nil {
				failures = append(failures, err)
			} else if err := s.appendAudit(ctx, scope, "system", "alert.notification.failed",
				notification.AlertID, nil, after, "FAILURE", "", now,
				"notification_id", notification.ID); err != nil {
				failures = append(failures, err)
			}
		}
	}
	if len(deferredDue) > 0 {
		if err := s.sendDeferredDigests(ctx, scope, deferredDue, now); err != nil {
			failures = append(failures, err)
		}
	}
	return processed, errors.Join(failures...)
}

// sendDeferredDigests 将维护窗口结束后到期的延迟通知按窗口合并为摘要补发（系统设计 §5.8）。
func (s *Service) sendDeferredDigests(
	ctx context.Context, scope Scope, notifications []Notification, now time.Time,
) error {
	groups := groupDeferredNotifications(notifications)
	var failures []error
	for window, group := range groups {
		digest, err := buildDigestNotification(window, group, now)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		adapter := s.primary
		if adapter == nil {
			adapter = s.fallback
		}
		var sendErr error
		if adapter == nil {
			sendErr = errors.New("no notification adapter configured")
		} else {
			sendErr = adapter.Send(ctx, digest)
		}
		if sendErr == nil {
			for _, notification := range group {
				if err := s.store.MarkNotificationSent(ctx, scope, notification.ID, now); err != nil {
					failures = append(failures, err)
				}
			}
			continue
		}
		sanitized := sanitizeNotificationError(sendErr)
		finals := []Notification{}
		for _, notification := range group {
			backoff := s.notificationPolicy.Backoff(notification.Attempts)
			final, err := s.store.MarkNotificationFailed(
				ctx, scope, notification.ID, sanitized, backoff, now)
			if err != nil {
				failures = append(failures, err)
				continue
			}
			if final {
				finals = append(finals, notification)
			}
		}
		if len(finals) == 0 {
			continue
		}
		degraded := false
		if s.fallback != nil && s.fallback != adapter {
			if fallbackErr := s.fallback.Send(ctx, digest); fallbackErr == nil {
				degraded = true
			}
		}
		failureInput := AlertInput{
			Source: SourceDelivery, Kind: "NOTIFICATION_FAILED", Level: LevelHigh,
			Title: "告警摘要通知发送失败",
			Message: truncateRunes(fmt.Sprintf("维护窗口 %s 告警摘要通知 %d 条发送失败: %s",
				window, len(finals), sanitized), 1000),
			DedupKey:   "notification-digest-failed:" + digest.ID,
			OccurredAt: now, Actor: "system", SuppressNotification: true,
		}
		if _, _, _, err := s.recordAndAudit(ctx, scope, failureInput); err != nil {
			failures = append(failures, err)
		}
		if s.audit != nil {
			after, err := json.Marshal(map[string]any{
				"notification_id": digest.ID, "window": window,
				"alert_count": len(group), "failed_count": len(finals),
				"error": sanitized, "fallback_degraded": degraded,
			})
			if err != nil {
				failures = append(failures, err)
			} else if err := s.appendAudit(ctx, scope, "system", "alert.notification.failed",
				digest.AlertID, nil, after, "FAILURE", "", now,
				"notification_id", digest.ID); err != nil {
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}

func activeMaintenanceWindow(
	notification Notification, now time.Time, windows []MaintenanceWindow,
) (MaintenanceWindow, bool) {
	var selected MaintenanceWindow
	found := false
	for _, window := range windows {
		if window.Name == "" || !window.EndsAt.After(window.StartsAt) {
			continue
		}
		if !window.ActiveAt(now) ||
			!window.Matches(notification.AlertSource, notification.AlertKind, notification.AlertLevel) {
			continue
		}
		if !found || window.EndsAt.Before(selected.EndsAt) {
			selected = window
			found = true
		}
	}
	return selected, found
}

func sanitizeNotificationError(err error) string {
	if err == nil {
		return ""
	}
	return truncateRunes(strings.TrimSpace(err.Error()), 500)
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func transitionAfter(alert Alert, event AlertEvent) ([]byte, error) {
	return json.Marshal(map[string]any{
		"alert_id": alert.AlertID, "event_id": event.ID,
		"from_state": event.FromState, "state": event.ToState,
		"actor": event.Actor, "note": event.Note,
	})
}

func (s *Service) auditEvent(
	ctx context.Context, scope Scope, event AlertEvent, alertID, actor, note, traceID string,
) error {
	if s.audit == nil {
		return nil
	}
	after, err := json.Marshal(map[string]any{
		"alert_id": alertID, "event_id": event.ID,
		"from_state": event.FromState, "state": event.ToState,
		"actor": actor, "note": note,
	})
	if err != nil {
		return fmt.Errorf("alerting: encode transition audit: %w", err)
	}
	return s.appendAudit(ctx, scope, actor,
		"alert."+strings.ToLower(string(event.EventType)), alertID,
		nil, after, "SUCCESS", traceID, event.OccurredAt, "event_id", event.ID)
}

func (s *Service) appendAudit(
	ctx context.Context,
	scope Scope,
	actor, action, resource string,
	before, after []byte,
	result, traceID string,
	occurredAt time.Time,
	field, value string,
) error {
	if s.audit == nil {
		return nil
	}
	chainScope := "region:" + scope.RegionID
	return s.audit.Append(ctx, regionaudit.Entry{
		Scope: regionaudit.Scope{TenantID: scope.TenantID, RegionID: scope.RegionID},
		Actor: actor, Action: action, Resource: resource,
		Before: before, After: after, Result: result, TraceID: traceID,
		OccurredAt: occurredAt,
		Dedupe: func(ctx context.Context, tx pgx.Tx) (bool, error) {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (
				SELECT 1 FROM audit_record
				WHERE tenant_id = $1 AND chain_scope = $2 AND resource = $3 AND action = $4
				  AND after_state->>$5 = $6)`,
				scope.TenantID, chainScope, resource, action, field, value).Scan(&exists); err != nil {
				return false, err
			}
			return exists, nil
		},
	})
}
