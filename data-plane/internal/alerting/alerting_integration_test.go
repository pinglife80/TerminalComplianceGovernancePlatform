package alerting

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/query"
	"github.com/tcgp/data-plane/internal/regionaudit"
)

func alertIntegrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatalf("create postgres pool: %v", err)
	}
	if err := pool.Ping(t.Context()); err != nil {
		pool.Close()
		t.Fatalf("ping postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func randomAlertScope(t *testing.T) Scope {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	tenant := hex.EncodeToString(value[:])
	return Scope{
		TenantID: tenant[0:8] + "-" + tenant[8:12] + "-" + tenant[12:16] + "-" + tenant[16:20] + "-" + tenant[20:32],
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
}

func execAlertScoped(t *testing.T, pool *pgxpool.Pool, scope Scope, statement string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin scoped tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set scope: %v", err)
	}
	if _, err := tx.Exec(ctx, statement, args...); err != nil {
		t.Fatalf("exec scoped sql: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit scoped tx: %v", err)
	}
}

func verifyAlertAuditChain(t *testing.T, pool *pgxpool.Pool, scope Scope, expectedLength int64) {
	t.Helper()
	store := query.NewPostgresStore(pool, nil)
	verification, err := store.VerifyAuditChain(context.Background(), query.Scope{
		TenantID: scope.TenantID, RegionID: scope.RegionID,
	})
	if err != nil || !verification.Valid {
		t.Fatalf("audit chain verification=%+v err=%v", verification, err)
	}
	if expectedLength > 0 && verification.Length != expectedLength {
		t.Fatalf("audit chain length=%d want %d", verification.Length, expectedLength)
	}
}

func TestPostgresAlertLifecycleAndAudit_STD_ENF_001_12(t *testing.T) {
	pool := alertIntegrationPool(t)
	ctx := context.Background()
	scope := randomAlertScope(t)
	store := NewPostgresStore(pool)
	audit := regionaudit.NewWriter(pool)
	fixed := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	service := NewService(store, audit, ServiceOptions{
		Now:            func() time.Time { return fixed },
		PrimaryAdapter: NewLogAdapter(nil),
	})
	input := AlertInput{
		Source: SourceEnforcement, Kind: "EXECUTION_FAILED", Level: LevelHigh,
		Title: "处置执行失败", Message: "command cmd-1 failed",
		DeviceIDHash: strings.Repeat("ab", 32), CommandID: "cmd-1",
		DedupKey:   "enforcement:execution-failed:cmd-1",
		OccurredAt: fixed, Actor: "result-consumer",
	}
	alert, err := service.Record(ctx, scope, input)
	if err != nil || alert.State != StateNew || alert.Occurrences != 1 {
		t.Fatalf("record alert=%+v err=%v", alert, err)
	}
	aggregated, err := service.Record(ctx, scope, input)
	if err != nil || aggregated.Occurrences != 2 || aggregated.AlertID != alert.AlertID {
		t.Fatalf("aggregate alert=%+v err=%v", aggregated, err)
	}
	if _, err := service.Transition(ctx, scope, alert.AlertID, ActionClose, "operator-a", "cannot close"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("close NEW err=%v want ErrInvalidTransition", err)
	}
	fixed = fixed.Add(time.Minute)
	acknowledged, err := service.Transition(ctx, scope, alert.AlertID, ActionAck, "operator-a", "确认处理")
	if err != nil || acknowledged.State != StateAcknowledged || acknowledged.AcknowledgedBy != "operator-a" ||
		acknowledged.AcknowledgedAt == nil {
		t.Fatalf("ack alert=%+v err=%v", acknowledged, err)
	}
	if _, err := service.Transition(ctx, scope, alert.AlertID, ActionAck, "operator-b", "重复确认"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("duplicate ack err=%v want ErrInvalidTransition", err)
	}
	fixed = fixed.Add(time.Minute)
	escalated, err := service.Transition(ctx, scope, alert.AlertID, ActionEscalate, "operator-b", "升级值班主管")
	if err != nil || escalated.State != StateEscalated || escalated.EscalationCount != 1 ||
		escalated.EscalatedBy != "operator-b" {
		t.Fatalf("escalate alert=%+v err=%v", escalated, err)
	}
	if _, err := service.Transition(ctx, scope, alert.AlertID, ActionClose, "operator-b", "非法关闭"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("close escalated err=%v want ErrInvalidTransition", err)
	}
	fixed = fixed.Add(time.Minute)
	resolved, err := service.Transition(ctx, scope, alert.AlertID, ActionResolve, "operator-a", "已复核")
	if err != nil || resolved.State != StateResolved || resolved.ResolvedBy != "operator-a" || resolved.ResolvedAt == nil {
		t.Fatalf("resolve alert=%+v err=%v", resolved, err)
	}
	fixed = fixed.Add(time.Minute)
	closed, err := service.Transition(ctx, scope, alert.AlertID, ActionClose, "operator-a", "关闭")
	if err != nil || closed.State != StateClosed || closed.ClosedBy != "operator-a" || closed.ClosedAt == nil {
		t.Fatalf("close alert=%+v err=%v", closed, err)
	}
	if _, err := service.Transition(ctx, scope, alert.AlertID, ActionClose, "operator-a", "重复关闭"); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("duplicate close err=%v want ErrInvalidTransition", err)
	}
	detail, err := service.Get(ctx, scope, alert.AlertID)
	if err != nil || len(detail.Events) != 6 {
		t.Fatalf("detail events=%+v err=%v", detail.Events, err)
	}
	expectedEvents := []EventType{EventCreated, EventRecurred, EventAcknowledged, EventEscalated, EventResolved, EventClosed}
	for index, expected := range expectedEvents {
		if detail.Events[index].EventType != expected {
			t.Fatalf("event %d=%s want %s", index, detail.Events[index].EventType, expected)
		}
	}
	page, err := service.List(ctx, scope, AlertFilter{State: StateClosed, Level: LevelHigh, Source: SourceEnforcement}, Paging{Page: 1, PageSize: 20})
	if err != nil || page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("list filtered page=%+v err=%v", page, err)
	}
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 5 {
		t.Fatalf("process notifications processed=%d err=%v", processed, err)
	}
	verifyAlertAuditChain(t, pool, scope, 5)

	// 确定性 AlertID 创建幂等，不重复写事件与审计。
	idempotentInput := input
	idempotentInput.DedupKey = "enforcement:deterministic"
	idempotentInput.AlertID = "alt-fixed-001"
	first, err := service.Record(ctx, scope, idempotentInput)
	if err != nil || first.AlertID != "alt-fixed-001" {
		t.Fatalf("deterministic record=%+v err=%v", first, err)
	}
	second, _, created, err := store.Record(ctx, scope, idempotentInput)
	if err != nil || created || second.AlertID != "alt-fixed-001" {
		t.Fatalf("deterministic replay=%+v created=%v err=%v", second, created, err)
	}
	verifyAlertAuditChain(t, pool, scope, 6)
}

func TestPostgresAlertAutoEscalation_STD_ENF_001_12(t *testing.T) {
	pool := alertIntegrationPool(t)
	ctx := context.Background()
	scope := randomAlertScope(t)
	store := NewPostgresStore(pool)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	service := NewService(store, regionaudit.NewWriter(pool), ServiceOptions{
		EscalationPolicy: EscalationPolicy{Thresholds: map[Level]time.Duration{
			LevelCritical: 5 * time.Minute,
			LevelHigh:     15 * time.Minute,
		}},
		Now: func() time.Time { return now },
	})
	if _, err := service.Record(ctx, scope, AlertInput{
		Source: SourceEnforcement, Kind: "ROLLBACK_FAILED", Level: LevelCritical,
		Title: "补偿失败", Message: "compensation failed", DedupKey: "critical-old",
		OccurredAt: now.Add(-10 * time.Minute), Actor: "system",
	}); err != nil {
		t.Fatalf("record critical: %v", err)
	}
	if _, err := service.Record(ctx, scope, AlertInput{
		Source: SourceEnforcement, Kind: "EXECUTION_FAILED", Level: LevelHigh,
		Title: "执行失败", Message: "command failed", DedupKey: "high-recent",
		OccurredAt: now.Add(-5 * time.Minute), Actor: "system",
	}); err != nil {
		t.Fatalf("record high: %v", err)
	}
	count, err := service.EscalateOverdue(ctx, scope)
	if err != nil || count != 1 {
		t.Fatalf("escalate count=%d err=%v", count, err)
	}
	page, err := service.List(ctx, scope, AlertFilter{State: StateEscalated}, Paging{Page: 1, PageSize: 20})
	if err != nil || page.Total != 1 || page.Items[0].EscalatedBy != "system" || page.Items[0].EscalationCount != 1 {
		t.Fatalf("escalated page=%+v err=%v", page, err)
	}
	repeat, err := service.EscalateOverdue(ctx, scope)
	if err != nil || repeat != 0 {
		t.Fatalf("repeat escalation=%d err=%v", repeat, err)
	}
	detail, err := service.Get(ctx, scope, page.Items[0].AlertID)
	if err != nil || len(detail.Events) != 2 || detail.Events[1].EventType != EventEscalated ||
		detail.Events[1].Actor != "system" {
		t.Fatalf("escalated detail=%+v err=%v", detail, err)
	}
	verifyAlertAuditChain(t, pool, scope, 3)
}

type countingFailAdapter struct {
	calls atomic.Int32
	err   error
}

func (a *countingFailAdapter) Name() string { return "failing" }
func (a *countingFailAdapter) Send(context.Context, Notification) error {
	a.calls.Add(1)
	return a.err
}

type countingSuccessAdapter struct {
	calls atomic.Int32
}

func (a *countingSuccessAdapter) Name() string { return "fallback" }
func (a *countingSuccessAdapter) Send(context.Context, Notification) error {
	a.calls.Add(1)
	return nil
}

func TestPostgresAlertNotificationRetryAndFailureAlert_STD_ENF_001_12(t *testing.T) {
	pool := alertIntegrationPool(t)
	ctx := context.Background()
	scope := randomAlertScope(t)
	store := NewPostgresStore(pool)
	audit := regionaudit.NewWriter(pool)
	current := time.Date(2026, 12, 22, 11, 0, 0, 0, time.UTC)
	primary := &countingFailAdapter{err: errors.New("webhook timeout")}
	fallback := &countingSuccessAdapter{}
	service := NewService(store, audit, ServiceOptions{
		NotificationPolicy: NotificationPolicy{MaxAttempts: 3, BaseBackoff: time.Second},
		PrimaryAdapter:     primary,
		FallbackAdapter:    fallback,
		Now:                func() time.Time { return current },
	})
	alert, err := service.Record(ctx, scope, AlertInput{
		Source: SourceEnforcement, Kind: "EXECUTION_FAILED", Level: LevelHigh,
		Title: "通知失败演练", Message: "command failed", DedupKey: "notify-failure",
		OccurredAt: current, Actor: "system",
	})
	if err != nil {
		t.Fatalf("record alert: %v", err)
	}
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 1 {
		t.Fatalf("attempt1 processed=%d err=%v", processed, err)
	}
	if primary.calls.Load() != 1 {
		t.Fatalf("attempt1 primary calls=%d", primary.calls.Load())
	}
	current = current.Add(time.Second)
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 1 {
		t.Fatalf("attempt2 processed=%d err=%v", processed, err)
	}
	current = current.Add(2 * time.Second)
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 1 {
		t.Fatalf("attempt3 processed=%d err=%v", processed, err)
	}
	if primary.calls.Load() != 3 || fallback.calls.Load() != 1 {
		t.Fatalf("primary=%d fallback=%d", primary.calls.Load(), fallback.calls.Load())
	}
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 0 {
		t.Fatalf("no more pending processed=%d err=%v", processed, err)
	}
	failurePage, err := service.List(ctx, scope, AlertFilter{Source: SourceDelivery}, Paging{Page: 1, PageSize: 20})
	if err != nil || failurePage.Total != 1 || failurePage.Items[0].Kind != "NOTIFICATION_FAILED" {
		t.Fatalf("failure alert page=%+v err=%v", failurePage, err)
	}
	var failedNotifications, pendingNotifications int
	if err := scopedAlertQueryRow(t, pool, scope,
		`SELECT count(*) FILTER (WHERE state = 'FAILED'), count(*) FILTER (WHERE state = 'PENDING')
		 FROM alert_notification`, &failedNotifications, &pendingNotifications); err != nil || failedNotifications != 1 || pendingNotifications != 0 {
		t.Fatalf("notification states failed=%d pending=%d err=%v", failedNotifications, pendingNotifications, err)
	}
	if _, err := service.Get(ctx, scope, alert.AlertID); err != nil {
		t.Fatalf("get original alert: %v", err)
	}
	verifyAlertAuditChain(t, pool, scope, 3)
}

type fakeActionAlertSource struct {
	rows []ActionAlert
}

func (s *fakeActionAlertSource) ListActionAlerts(
	context.Context, Scope, int,
) ([]ActionAlert, error) {
	return s.rows, nil
}

func TestPostgresAlertRLSMixedSourcesAndHandler_STD_DATA_001(t *testing.T) {
	pool := alertIntegrationPool(t)
	ctx := context.Background()
	scopeA := randomAlertScope(t)
	scopeB := randomAlertScope(t)
	store := NewPostgresStore(pool)
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	service := NewService(store, regionaudit.NewWriter(pool), ServiceOptions{
		CapacityPolicy: CapacityPolicy{BackpressureThreshold: 2, DeadLetterThreshold: 1},
		PrimaryAdapter: NewLogAdapter(nil),
		Now:            func() time.Time { return now },
	})
	alert, err := service.Record(ctx, scopeA, AlertInput{
		Source: SourcePlatform, Kind: "DRILL", Level: LevelMedium,
		Title: "演练告警", Message: "drill alert", DedupKey: "drill-1",
		OccurredAt: now, Actor: "operator-a",
	})
	if err != nil {
		t.Fatalf("record drill alert: %v", err)
	}
	if _, err := service.Get(ctx, scopeB, alert.AlertID); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("cross tenant get err=%v want ErrAlertNotFound", err)
	}
	if _, err := service.Transition(ctx, scopeB, alert.AlertID, ActionAck, "operator-b", "cross tenant"); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("cross tenant transition err=%v want ErrAlertNotFound", err)
	}
	pageB, err := service.List(ctx, scopeB, AlertFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || pageB.Total != 0 {
		t.Fatalf("cross tenant list page=%+v err=%v", pageB, err)
	}
	var unscoped int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM alert`).Scan(&unscoped); err != nil || unscoped != 0 {
		t.Fatalf("unscoped alert count=%d err=%v", unscoped, err)
	}

	source := &fakeActionAlertSource{rows: []ActionAlert{
		{Kind: "EXECUTION_FAILED", CommandID: "cmd-1", DeviceIDHash: strings.Repeat("cd", 32), Message: "exec failed", At: now},
		{Kind: "ROLLED_BACK", CommandID: "cmd-2", DeviceIDHash: strings.Repeat("ce", 32), Message: "readback mismatch", At: now},
		{Kind: "ROLLBACK_FAILED", CommandID: "cmd-3", DeviceIDHash: strings.Repeat("cf", 32), Message: "rollback failed", At: now},
		{Kind: "IGNORED", CommandID: ""},
	}}
	created, err := service.SyncActionAlerts(ctx, scopeA, source)
	if err != nil || created != 3 {
		t.Fatalf("sync action alerts created=%d err=%v", created, err)
	}
	created, err = service.SyncActionAlerts(ctx, scopeA, source)
	if err != nil || created != 0 {
		t.Fatalf("resync action alerts created=%d err=%v", created, err)
	}
	reconciliation, err := service.List(ctx, scopeA, AlertFilter{Source: SourceReconciliation}, Paging{Page: 1, PageSize: 20})
	if err != nil || reconciliation.Total != 1 || reconciliation.Items[0].Kind != "READBACK_MISMATCH" {
		t.Fatalf("reconciliation alerts=%+v err=%v", reconciliation, err)
	}
	enforcementAlerts, err := service.List(ctx, scopeA, AlertFilter{Source: SourceEnforcement}, Paging{Page: 1, PageSize: 20})
	if err != nil || enforcementAlerts.Total != 2 {
		t.Fatalf("enforcement alerts=%+v err=%v", enforcementAlerts, err)
	}

	execAlertScoped(t, pool, scopeA, `INSERT INTO outbox (
		tenant_id, region_id, aggregate_type, aggregate_id, event_type, payload,
		idempotency_key, attempts, last_error, created_by
	) VALUES ($1, $2, 'compliance_result', 'res-1', 'tcgp.compliance.result.v1',
		'{"id":"evt-1"}'::jsonb, 'delivery-alert-test-1', 1, 'kafka unavailable', 'test')`,
		scopeA.TenantID, scopeA.RegionID)
	created, err = service.EvaluateDeliveryFailures(ctx, scopeA)
	if err != nil || created != 1 {
		t.Fatalf("delivery alerts created=%d err=%v", created, err)
	}
	created, err = service.EvaluateDeliveryFailures(ctx, scopeA)
	if err != nil || created != 0 {
		t.Fatalf("delivery alerts repeat created=%d err=%v", created, err)
	}
	delivery, err := service.List(ctx, scopeA, AlertFilter{Source: SourceDelivery}, Paging{Page: 1, PageSize: 20})
	if err != nil || delivery.Total != 1 || delivery.Items[0].Kind != "OUTBOX_PUBLISH_FAILED" {
		t.Fatalf("delivery alerts=%+v err=%v", delivery, err)
	}

	created, err = service.EvaluateCapacity(ctx, scopeA, CapacitySnapshot{
		DeadLettered: 1, Backpressured: 1, RateLimited: 1,
	})
	if err != nil || created != 2 {
		t.Fatalf("capacity alerts created=%d err=%v", created, err)
	}
	created, err = service.EvaluateCapacity(ctx, scopeA, CapacitySnapshot{
		DeadLettered: 2, Backpressured: 1, RateLimited: 1,
	})
	if err != nil || created != 0 {
		t.Fatalf("capacity alerts repeat created=%d err=%v", created, err)
	}
	capacity, err := service.List(ctx, scopeA, AlertFilter{Source: SourceCapacity}, Paging{Page: 1, PageSize: 20})
	if err != nil || capacity.Total != 2 {
		t.Fatalf("capacity alerts=%+v err=%v", capacity, err)
	}
	for _, item := range capacity.Items {
		if item.Occurrences != 2 {
			t.Fatalf("capacity alert occurrences=%d want 2", item.Occurrences)
		}
	}

	certFile := writeTestCertificate(t, now.Add(10*24*time.Hour))
	expiredFile := writeTestCertificate(t, now.Add(-time.Hour))
	created, err = service.EvaluateCertificates(ctx, scopeA, []CertificateTarget{
		{Label: "syslog-tls", CertFile: certFile},
		{Label: "expired-cert", CertFile: expiredFile},
	}, 30*24*time.Hour)
	if err != nil || created != 2 {
		t.Fatalf("certificate alerts created=%d err=%v", created, err)
	}
	created, err = service.EvaluateCertificates(ctx, scopeA, []CertificateTarget{
		{Label: "syslog-tls", CertFile: certFile},
	}, 30*24*time.Hour)
	if err != nil || created != 0 {
		t.Fatalf("certificate alerts repeat created=%d err=%v", created, err)
	}
	certs, err := service.List(ctx, scopeA, AlertFilter{Source: SourceCertificate}, Paging{Page: 1, PageSize: 20})
	if err != nil || certs.Total != 2 {
		t.Fatalf("certificate alerts=%+v err=%v", certs, err)
	}
	if _, err := service.EvaluateCertificates(ctx, scopeA, []CertificateTarget{
		{Label: "broken", CertFile: filepath.Join(t.TempDir(), "missing.pem")},
	}, 30*24*time.Hour); err == nil {
		t.Fatal("missing certificate file did not return error")
	}

	headers := map[string]string{
		"X-Tenant-Id": scopeA.TenantID, "X-Region-Id": scopeA.RegionID,
		"X-User-Id": "operator-a", "X-Roles": "OPERATOR",
	}
	listRecorder := httptest.NewRecorder()
	listRequest := httptest.NewRequest(http.MethodGet, "/api/v1/alerts?state=NEW&level=MEDIUM&source=PLATFORM&page=1&pageSize=20", nil)
	for key, value := range headers {
		listRequest.Header.Set(key, value)
	}
	NewListHandler(service).ServeHTTP(listRecorder, listRequest)
	if listRecorder.Code != 200 || !strings.Contains(listRecorder.Body.String(), alert.AlertID) {
		t.Fatalf("list handler status=%d body=%s", listRecorder.Code, listRecorder.Body.String())
	}
	detailRecorder := httptest.NewRecorder()
	detailRequest := httptest.NewRequest(http.MethodGet, "/api/v1/alerts/"+alert.AlertID, nil)
	detailRequest.SetPathValue("alertId", alert.AlertID)
	for key, value := range headers {
		detailRequest.Header.Set(key, value)
	}
	NewDetailHandler(service).ServeHTTP(detailRecorder, detailRequest)
	if detailRecorder.Code != 200 || !strings.Contains(detailRecorder.Body.String(), `"events":[`) {
		t.Fatalf("detail handler status=%d body=%s", detailRecorder.Code, detailRecorder.Body.String())
	}
	missingRecorder := httptest.NewRecorder()
	missingRequest := httptest.NewRequest(http.MethodGet, "/api/v1/alerts/alt-missing", nil)
	missingRequest.SetPathValue("alertId", "alt-missing")
	for key, value := range headers {
		missingRequest.Header.Set(key, value)
	}
	NewDetailHandler(service).ServeHTTP(missingRecorder, missingRequest)
	if missingRecorder.Code != 404 {
		t.Fatalf("missing detail status=%d", missingRecorder.Code)
	}
	transition := func(action, body string, extra map[string]string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/alerts/"+alert.AlertID+":"+action, strings.NewReader(body))
		for key, value := range headers {
			request.Header.Set(key, value)
		}
		for key, value := range extra {
			request.Header.Set(key, value)
		}
		NewTransitionHandler(service).ServeHTTP(recorder, request)
		return recorder
	}
	if w := transition("close", `{"note":"非法关闭"}`, nil); w.Code != 409 {
		t.Fatalf("close NEW handler status=%d body=%s", w.Code, w.Body.String())
	}
	if w := transition("ack", `{"note":"确认"}`, map[string]string{"X-Roles": "VIEWER"}); w.Code != 403 {
		t.Fatalf("viewer transition status=%d", w.Code)
	}
	if w := transition("ack", `{"note":"确认"}`, nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"state":"ACKNOWLEDGED"`) {
		t.Fatalf("ack handler status=%d body=%s", w.Code, w.Body.String())
	}
	if w := transition("ack", `{"note":"确认"}`, nil); w.Code != 409 {
		t.Fatalf("duplicate ack handler status=%d body=%s", w.Code, w.Body.String())
	}
	verifyAlertAuditChain(t, pool, scopeA, 0)
}

func TestPostgresAlertMaintenanceWindowDefersThenSends_STD_ALT_04(t *testing.T) {
	pool := alertIntegrationPool(t)
	ctx := context.Background()
	scope := randomAlertScope(t)
	store := NewPostgresStore(pool)
	audit := regionaudit.NewWriter(pool)
	current := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	windowStart := current.Add(-time.Minute)
	windowEnd := current.Add(2 * time.Minute)
	adapter := &countingSuccessAdapter{}
	service := NewService(store, audit, ServiceOptions{
		MaintenanceWindows: []MaintenanceWindow{{
			Name: "CHG-M2-03 维护窗口", StartsAt: windowStart, EndsAt: windowEnd,
			Sources: []Source{SourceCapacity}, Levels: []Level{LevelHigh},
		}},
		CapacityPolicy: CapacityPolicy{DeadLetterThreshold: 1},
		PrimaryAdapter: adapter,
		Now:            func() time.Time { return current },
	})
	if _, err := service.EvaluateCapacity(ctx, scope, CapacitySnapshot{DeadLettered: 1}); err != nil {
		t.Fatalf("record capacity alert: %v", err)
	}
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 1 {
		t.Fatalf("deferred processing processed=%d err=%v", processed, err)
	}
	if calls := adapter.calls.Load(); calls != 0 {
		t.Fatalf("notification sent during maintenance window: calls=%d", calls)
	}
	capacity, err := service.List(ctx, scope, AlertFilter{Source: SourceCapacity}, Paging{Page: 1, PageSize: 20})
	if err != nil || capacity.Total != 1 || capacity.Items[0].Kind != "INGEST_DEAD_LETTER" {
		t.Fatalf("alert must still be recorded during window: %+v err=%v", capacity, err)
	}
	var state string
	var attempts int
	var nextAttempt time.Time
	var windowName string
	if err := scopedAlertQueryRow(t, pool, scope, `
		SELECT state, attempts, next_attempt_at, payload->>'maintenance_window'
		FROM alert_notification`,
		&state, &attempts, &nextAttempt, &windowName); err != nil {
		t.Fatalf("query deferred notification: %v", err)
	}
	if state != "PENDING" || attempts != 0 || !nextAttempt.Equal(windowEnd) || windowName != "CHG-M2-03 维护窗口" {
		t.Fatalf("deferred notification state=%s attempts=%d next=%v window=%q",
			state, attempts, nextAttempt, windowName)
	}
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 0 {
		t.Fatalf("window pending notification must not be claimed again processed=%d err=%v", processed, err)
	}
	current = windowEnd
	if processed, err := service.ProcessNotifications(ctx, scope); err != nil || processed != 1 {
		t.Fatalf("post-window processing processed=%d err=%v", processed, err)
	}
	if calls := adapter.calls.Load(); calls != 1 {
		t.Fatalf("notification after window calls=%d want 1", calls)
	}
	if err := scopedAlertQueryRow(t, pool, scope, `SELECT state FROM alert_notification`, &state); err != nil || state != "SENT" {
		t.Fatalf("post-window notification state=%s err=%v", state, err)
	}
	verifyAlertAuditChain(t, pool, scope, 2)
	var deferredAudit int
	if err := scopedAlertQueryRow(t, pool, scope,
		`SELECT count(*) FROM audit_record WHERE action = 'alert.notification.deferred'`,
		&deferredAudit); err != nil || deferredAudit != 1 {
		t.Fatalf("deferred audit count=%d err=%v", deferredAudit, err)
	}
}

func TestPostgresAlertRegionIsolationAndConcurrentAck_STD_DATA_001(t *testing.T) {
	pool := alertIntegrationPool(t)
	ctx := context.Background()
	scopeA := randomAlertScope(t)
	otherRegion := Scope{
		TenantID: scopeA.TenantID,
		RegionID: "33333333-3333-4333-8333-333333333333",
	}
	store := NewPostgresStore(pool)
	now := time.Date(2026, 12, 22, 13, 0, 0, 0, time.UTC)
	service := NewService(store, regionaudit.NewWriter(pool), ServiceOptions{
		PrimaryAdapter: NewLogAdapter(nil),
		Now:            func() time.Time { return now },
	})
	alert, err := service.Record(ctx, scopeA, AlertInput{
		Source: SourcePlatform, Kind: "DRILL", Level: LevelMedium,
		Title: "区域隔离演练", Message: "region isolation drill", DedupKey: "region-isolation",
		OccurredAt: now, Actor: "operator-a",
	})
	if err != nil {
		t.Fatalf("record alert: %v", err)
	}
	// 同一租户内跨区域不可见、不可迁移，且列表不泄漏。
	if _, err := service.Get(ctx, otherRegion, alert.AlertID); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("cross region get err=%v want ErrAlertNotFound", err)
	}
	if _, err := service.Transition(ctx, otherRegion, alert.AlertID, ActionAck, "operator-b", "跨区域确认"); !errors.Is(err, ErrAlertNotFound) {
		t.Fatalf("cross region transition err=%v want ErrAlertNotFound", err)
	}
	otherPage, err := service.List(ctx, otherRegion, AlertFilter{}, Paging{Page: 1, PageSize: 20})
	if err != nil || otherPage.Total != 0 {
		t.Fatalf("cross region list page=%+v err=%v", otherPage, err)
	}

	// 并发确认仅允许一个成功，其余返回合法状态迁移冲突。
	const workers = 8
	var successes, conflicts atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	errsCh := make(chan error, workers)
	for index := 0; index < workers; index++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			<-start
			_, err := service.Transition(ctx, scopeA, alert.AlertID, ActionAck,
				fmt.Sprintf("operator-%d", worker), "并发确认")
			switch {
			case err == nil:
				successes.Add(1)
			case errors.Is(err, ErrInvalidTransition):
				conflicts.Add(1)
			default:
				errsCh <- err
			}
		}(index)
	}
	close(start)
	wg.Wait()
	close(errsCh)
	for err := range errsCh {
		t.Fatalf("concurrent ack error: %v", err)
	}
	if successes.Load() != 1 || conflicts.Load() != workers-1 {
		t.Fatalf("concurrent ack successes=%d conflicts=%d want 1/%d",
			successes.Load(), conflicts.Load(), workers-1)
	}
	detail, err := service.Get(ctx, scopeA, alert.AlertID)
	if err != nil || detail.State != StateAcknowledged || len(detail.Events) != 2 {
		t.Fatalf("concurrent ack detail=%+v err=%v", detail, err)
	}
	verifyAlertAuditChain(t, pool, scopeA, 2)
}

func scopedAlertQueryRow(
	t *testing.T, pool *pgxpool.Pool, scope Scope, statement string, destinations ...any,
) error {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, statement).Scan(destinations...); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func writeTestCertificate(t *testing.T, notAfter time.Time) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "tcgp-alert-test"},
		NotBefore:    notAfter.Add(-48 * time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	path := filepath.Join(t.TempDir(), "cert-"+hex.EncodeToString([]byte(notAfter.UTC().Format("20060102150405")))+".pem")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create cert file: %v", err)
	}
	defer file.Close()
	if err := pem.Encode(file, &pem.Block{Type: "CERTIFICATE", Bytes: der}); err != nil {
		t.Fatalf("encode cert: %v", err)
	}
	return path
}
