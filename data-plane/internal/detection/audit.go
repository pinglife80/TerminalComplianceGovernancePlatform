package detection

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

const (
	detectionAuditAction = "detection.evaluated"
	defaultAuditAttempts = 3
	defaultAuditTimeout  = 2 * time.Second
	defaultAuditQueue    = 1024
)

// DetectionAuditAlertSink 接收检测审计写入最终失败告警（不阻塞检测主链）。
type DetectionAuditAlertSink interface {
	RaiseAuditFailure(ctx context.Context, alert DetectionAuditAlert) error
}

// DetectionAuditAlert 是检测审计失败告警载荷。
type DetectionAuditAlert struct {
	Code       string
	Severity   string
	TenantID   string
	RegionID   string
	Resource   string
	Message    string
	OccurredAt time.Time
}

// DetectionAuditAppender 抽象区域审计追加写入，便于测试注入失败/重试替身。
type DetectionAuditAppender interface {
	Append(ctx context.Context, entry regionaudit.Entry) error
}

// DetectionAuditOption 配置检测审计重试与队列。
type DetectionAuditOption func(*DetectionAuditor)

func WithDetectionAuditRetry(attempts int, delay time.Duration) DetectionAuditOption {
	return func(a *DetectionAuditor) {
		if attempts > 0 {
			a.maxAttempts = attempts
		}
		if delay > 0 {
			a.retryDelay = delay
		}
	}
}

func WithDetectionAuditTimeout(timeout time.Duration) DetectionAuditOption {
	return func(a *DetectionAuditor) {
		if timeout > 0 {
			a.timeout = timeout
		}
	}
}

func WithDetectionAuditQueue(size int) DetectionAuditOption {
	return func(a *DetectionAuditor) {
		if size > 0 {
			a.queueSize = size
		}
	}
}

func WithDetectionAuditLogger(logger *log.Logger) DetectionAuditOption {
	return func(a *DetectionAuditor) {
		if logger != nil {
			a.logger = logger
		}
	}
}

// DetectionAuditor 将检测结果异步写入区域审计哈希链（FR-AUD-02 / G-04）：
// 按 result_id 幂等、有界重试并上报告警；队列满或审计失败不阻塞检测主链。
type DetectionAuditor struct {
	appender    DetectionAuditAppender
	alerts      DetectionAuditAlertSink
	logger      *log.Logger
	now         func() time.Time
	maxAttempts int
	retryDelay  time.Duration
	timeout     time.Duration
	queueSize   int

	mu     sync.Mutex
	queue  chan Result
	closed bool
	done   chan struct{}
}

// NewDetectionAuditor 创建连接区域 PostgreSQL 审计链的检测审计器。
func NewDetectionAuditor(pool *pgxpool.Pool, alerts DetectionAuditAlertSink, options ...DetectionAuditOption) *DetectionAuditor {
	var appender DetectionAuditAppender
	if pool != nil {
		appender = regionaudit.NewWriter(pool)
	}
	return NewDetectionAuditorWithAppender(appender, alerts, options...)
}

// NewDetectionAuditorWithAppender 允许注入自定义追加实现（测试/替代存储）。
func NewDetectionAuditorWithAppender(
	appender DetectionAuditAppender, alerts DetectionAuditAlertSink, options ...DetectionAuditOption,
) *DetectionAuditor {
	auditor := &DetectionAuditor{
		appender: appender, alerts: alerts, logger: log.Default(),
		now: time.Now, maxAttempts: defaultAuditAttempts,
		timeout: defaultAuditTimeout, queueSize: defaultAuditQueue,
	}
	for _, option := range options {
		if option != nil {
			option(auditor)
		}
	}
	auditor.queue = make(chan Result, auditor.queueSize)
	auditor.done = make(chan struct{})
	go auditor.run()
	return auditor
}

func (a *DetectionAuditor) run() {
	defer close(a.done)
	for result := range a.queue {
		if err := a.RecordResult(context.Background(), result); err != nil && a.logger != nil {
			a.logger.Printf("detection audit failed result=%s: %v", result.ResultID, err)
		}
	}
}

// ObserveResults 实现 ResultObserver：非阻塞入队，队列满时上报告警但不阻塞检测主链。
func (a *DetectionAuditor) ObserveResults(ctx context.Context, _ ingest.NormalizedEvent, results []Result) {
	if a == nil {
		return
	}
	for _, result := range results {
		a.mu.Lock()
		if a.closed {
			a.mu.Unlock()
			return
		}
		select {
		case a.queue <- result:
			a.mu.Unlock()
		default:
			a.mu.Unlock()
			a.reportAlert(ctx, result, errors.New("detection audit queue is full"))
		}
	}
}

// Close 停止接收新结果并等待队列中已有结果处理完成。
func (a *DetectionAuditor) Close() {
	if a == nil {
		return
	}
	a.mu.Lock()
	if !a.closed {
		a.closed = true
		close(a.queue)
	}
	a.mu.Unlock()
	<-a.done
}

// RecordResult 将单条检测结果幂等写入区域审计链，失败时按上限重试并告警。
func (a *DetectionAuditor) RecordResult(ctx context.Context, result Result) error {
	if a == nil {
		return nil
	}
	if a.appender == nil {
		err := errors.New("detection audit appender is not configured")
		a.reportAlert(ctx, result, err)
		return err
	}
	entry, err := detectionAuditEntry(result, a.now)
	if err != nil {
		a.reportAlert(ctx, result, err)
		return err
	}
	var lastErr error
	for attempt := 1; attempt <= a.maxAttempts; attempt++ {
		if attempt > 1 && a.retryDelay > 0 {
			timer := time.NewTimer(a.retryDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				a.reportAlert(ctx, result, ctx.Err())
				return ctx.Err()
			case <-timer.C:
			}
		}
		attemptCtx, cancel := context.WithTimeout(ctx, a.timeout)
		lastErr = a.appender.Append(attemptCtx, entry)
		cancel()
		if lastErr == nil {
			return nil
		}
	}
	a.reportAlert(ctx, result, lastErr)
	return lastErr
}

func (a *DetectionAuditor) reportAlert(ctx context.Context, result Result, cause error) {
	if a.alerts == nil {
		return
	}
	alert := DetectionAuditAlert{
		Code:       "DETECTION_AUDIT_WRITE_FAILED",
		Severity:   "HIGH",
		TenantID:   result.TenantID,
		RegionID:   result.RegionID,
		Resource:   "result:" + result.ResultID,
		Message:    truncateAuditError(cause),
		OccurredAt: a.now().UTC(),
	}
	if err := a.alerts.RaiseAuditFailure(ctx, alert); err != nil && a.logger != nil {
		a.logger.Printf("detection audit alert failed resource=%s: %v", alert.Resource, err)
	}
}

func truncateAuditError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.Join(strings.Fields(err.Error()), " ")
	if len(message) > 200 {
		return message[:200] + "..."
	}
	return message
}

func detectionAuditEntry(result Result, now func() time.Time) (regionaudit.Entry, error) {
	after, err := json.Marshal(map[string]any{
		"result_id":      result.ResultID,
		"event_id":       result.EventID,
		"trace_id":       result.TraceID,
		"device_id_hash": result.DeviceIDHash,
		"device_group":   result.DeviceGroup,
		"rule_id":        result.RuleID,
		"rule_version":   result.RuleVersion,
		"verdict":        result.Verdict,
		"risk_level":     result.RiskLevel,
		"risk_score":     result.RiskScore,
		"action_type":    result.ActionType,
		"action_target":  result.ActionTarget,
		"evaluated_at":   result.EvaluatedAt.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return regionaudit.Entry{}, err
	}
	auditResult := "SUCCESS"
	if result.Verdict == VerdictFail {
		auditResult = "FAILURE"
	}
	occurredAt := result.EvaluatedAt
	if occurredAt.IsZero() {
		occurredAt = now()
	}
	tenantID := result.TenantID
	regionID := result.RegionID
	resource := "result:" + result.ResultID
	return regionaudit.Entry{
		Scope:      regionaudit.Scope{TenantID: tenantID, RegionID: regionID},
		Actor:      "detection-engine",
		Action:     detectionAuditAction,
		Resource:   resource,
		After:      after,
		Result:     auditResult,
		TraceID:    result.TraceID,
		OccurredAt: occurredAt,
		Dedupe: func(ctx context.Context, tx pgx.Tx) (bool, error) {
			return regionaudit.Exists(ctx, tx, tenantID, "region:"+regionID, resource, detectionAuditAction)
		},
	}, nil
}
