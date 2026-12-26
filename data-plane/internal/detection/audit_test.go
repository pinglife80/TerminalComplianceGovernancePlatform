package detection

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

func ingestEventForAudit() ingest.NormalizedEvent {
	return ingest.NormalizedEvent{EventID: "evt-001"}
}

type recordingAuditAppender struct {
	mu      sync.Mutex
	entries []regionaudit.Entry
	failFor int
	calls   int
	err     error
}

func (a *recordingAuditAppender) Append(_ context.Context, entry regionaudit.Entry) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls++
	if a.failFor > 0 && a.calls <= a.failFor {
		if a.err != nil {
			return a.err
		}
		return errors.New("audit chain unavailable")
	}
	a.entries = append(a.entries, entry)
	return nil
}

func (a *recordingAuditAppender) snapshot() ([]regionaudit.Entry, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]regionaudit.Entry(nil), a.entries...), a.calls
}

type recordingAuditAlerts struct {
	mu     sync.Mutex
	alerts []DetectionAuditAlert
}

func (a *recordingAuditAlerts) RaiseAuditFailure(_ context.Context, alert DetectionAuditAlert) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.alerts = append(a.alerts, alert)
	return nil
}

func (a *recordingAuditAlerts) snapshot() []DetectionAuditAlert {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]DetectionAuditAlert(nil), a.alerts...)
}

func auditTestResult() Result {
	return Result{
		ResultID:     "res-audit-001",
		TenantID:     "11111111-1111-4111-8111-111111111111",
		RegionID:     "22222222-2222-4222-8222-222222222222",
		DeviceIDHash: strings.Repeat("a", 64),
		EventID:      "evt-001",
		TraceID:      "trace-001",
		RuleID:       "R-USB-001",
		RuleVersion:  "1",
		Verdict:      VerdictFail,
		RiskLevel:    RiskHigh,
		RiskScore:    80,
		DeviceGroup:  "office",
		ActionType:   "BLOCK",
		EvaluatedAt:  time.Date(2026, 12, 26, 1, 2, 3, 0, time.UTC),
		// 敏感字段不应进入检测审计载荷
		MatchedEvidence: []string{"hostname=secret-host-01", "ip=10.1.2.3"},
	}
}

// FR-AUD-02 / G-04：检测结果写入区域审计链，字段包含租户/区域/设备摘要/规则版本/结果/风险/事件追踪 ID 且不含 L3 明文。
func TestDetectionAuditorRecordsRegionAuditEntryWithoutL3Plaintext(t *testing.T) {
	appender := &recordingAuditAppender{}
	auditor := NewDetectionAuditorWithAppender(appender, &recordingAuditAlerts{},
		WithDetectionAuditRetry(2, time.Millisecond), WithDetectionAuditTimeout(time.Second))
	defer auditor.Close()

	result := auditTestResult()
	if err := auditor.RecordResult(context.Background(), result); err != nil {
		t.Fatalf("record result: %v", err)
	}
	entries, _ := appender.snapshot()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.Scope.TenantID != result.TenantID || entry.Scope.RegionID != result.RegionID ||
		entry.Action != detectionAuditAction || entry.Resource != "result:res-audit-001" ||
		entry.TraceID != "trace-001" || entry.Result != "FAILURE" || entry.Dedupe == nil {
		t.Fatalf("unexpected audit entry: %+v", entry)
	}
	payload := string(entry.After)
	for _, expected := range []string{
		`"result_id":"res-audit-001"`, `"event_id":"evt-001"`, `"trace_id":"trace-001"`,
		`"device_id_hash":"` + strings.Repeat("a", 64) + `"`, `"rule_id":"R-USB-001"`,
		`"rule_version":"1"`, `"verdict":"FAIL"`, `"risk_level":"HIGH"`, `"risk_score":80`,
	} {
		if !strings.Contains(payload, expected) {
			t.Fatalf("audit payload missing %s: %s", expected, payload)
		}
	}
	for _, forbidden := range []string{"secret-host-01", "10.1.2.3", "matched_evidence"} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("audit payload must not contain L3 plaintext/evidence %q: %s", forbidden, payload)
		}
	}
	var decoded map[string]any
	if err := json.Unmarshal(entry.After, &decoded); err != nil {
		t.Fatalf("decode audit payload: %v", err)
	}
}

// G-04：审计写入失败时有界重试，耗尽后上报告警，不向上阻断检测主链。
func TestDetectionAuditorRetriesThenAlertsOnFailure(t *testing.T) {
	appender := &recordingAuditAppender{failFor: 10, err: errors.New("audit chain down")}
	alerts := &recordingAuditAlerts{}
	auditor := NewDetectionAuditorWithAppender(appender, alerts,
		WithDetectionAuditRetry(3, time.Millisecond), WithDetectionAuditTimeout(time.Second))
	defer auditor.Close()

	err := auditor.RecordResult(context.Background(), auditTestResult())
	if err == nil {
		t.Fatal("expected failure after bounded retries")
	}
	_, calls := appender.snapshot()
	if calls != 3 {
		t.Fatalf("attempts = %d, want bounded 3", calls)
	}
	gotAlerts := alerts.snapshot()
	if len(gotAlerts) != 1 || gotAlerts[0].Code != "DETECTION_AUDIT_WRITE_FAILED" ||
		gotAlerts[0].Severity != "HIGH" || gotAlerts[0].Resource != "result:res-audit-001" {
		t.Fatalf("alerts = %+v", gotAlerts)
	}

	// 瞬时失败后重试成功：不告警。
	retryAppender := &recordingAuditAppender{failFor: 1}
	retryAlerts := &recordingAuditAlerts{}
	retryAuditor := NewDetectionAuditorWithAppender(retryAppender, retryAlerts,
		WithDetectionAuditRetry(3, time.Millisecond), WithDetectionAuditTimeout(time.Second))
	defer retryAuditor.Close()
	if err := retryAuditor.RecordResult(context.Background(), auditTestResult()); err != nil {
		t.Fatalf("retry success expected, got %v", err)
	}
	if entries, _ := retryAppender.snapshot(); len(entries) != 1 {
		t.Fatalf("retry entries = %d, want 1", len(entries))
	}
	if len(retryAlerts.snapshot()) != 0 {
		t.Fatal("transient failure must not alert after successful retry")
	}
}

// G-04：ObserveResults 非阻塞入队并由后台异步写入审计链。
func TestDetectionAuditorObserveResultsWritesAsynchronously(t *testing.T) {
	appender := &recordingAuditAppender{}
	auditor := NewDetectionAuditorWithAppender(appender, &recordingAuditAlerts{},
		WithDetectionAuditRetry(1, 0), WithDetectionAuditQueue(4))
	auditor.ObserveResults(context.Background(), ingestEventForAudit(), []Result{auditTestResult()})
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if entries, _ := appender.snapshot(); len(entries) == 1 {
			auditor.Close()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	auditor.Close()
	t.Fatal("asynchronous detection audit write did not complete")
}
