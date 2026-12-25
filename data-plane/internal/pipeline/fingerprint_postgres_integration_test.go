package pipeline_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/fingerprint"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
	"github.com/tcgp/data-plane/internal/pipeline"
)

// FR-IDN-03/05：事件入库前应用指纹分类、低置信度复核与设备类型/置信度落库。
func TestPostgresEventSinkAppliesFingerprintClassificationAndReview(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping postgres: %v", err)
	}
	tenantID := randomUUID(t)
	regionID := randomUUID(t)
	t.Cleanup(func() {
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, scopeErr := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, tenantID, regionID); scopeErr != nil {
			return
		}
		for _, statement := range []string{
			`DELETE FROM fingerprint_review WHERE tenant_id = $1 AND region_id = $2`,
			`DELETE FROM fingerprint_rule WHERE tenant_id = $1 AND region_id = $2`,
			`DELETE FROM event_record WHERE tenant_id = $1 AND region_id = $2`,
			`DELETE FROM device WHERE tenant_id = $1 AND region_id = $2`,
		} {
			_, _ = tx.Exec(ctx, statement, tenantID, regionID)
		}
		_ = tx.Commit(ctx)
	})

	deriver := testIdentityDeriver(t, tenantID)
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{
		"pipeline-test": []byte("pipeline-test-kek-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "pipeline-test", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	scope := fingerprint.Scope{TenantID: tenantID, RegionID: regionID}
	fpService := fingerprint.NewService(
		fingerprint.NewPostgresStore(pool), fingerprint.NewPostgresAuditWriter(pool))
	uaRule, err := fpService.UpsertRule(ctx, scope, fingerprint.UpsertRuleInput{
		Name: "低置信度 Windows UA", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "Windows NT 10.0",
		DeviceType: "WORKSTATION", Confidence: 0.55, Priority: 80, Actor: "pipeline-test",
	})
	if err != nil {
		t.Fatalf("upsert ua rule: %v", err)
	}
	if _, err := fpService.UpsertRule(ctx, scope, fingerprint.UpsertRuleInput{
		Name: "高置信度 JA3", SignalType: fingerprint.SignalJA3,
		MatchType: fingerprint.MatchExact, Pattern: "771,4865,43,13",
		DeviceType: "IOT_CAMERA", Confidence: 0.95, Priority: 10, Actor: "pipeline-test",
	}); err != nil {
		t.Fatalf("upsert ja3 rule: %v", err)
	}

	next := &postgresCaptureSink{}
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, next,
		pipeline.WithFingerprintClassifier(fpService))
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	event := ingest.NormalizedEvent{
		EventID: "evt-fp-1", SourceID: "syslog-fp", SourceType: "syslog",
		Time: now, IngestTime: now, TraceID: "trace-fp-1",
		DeviceKeys: []ingest.DeviceKey{{Type: "mac", Value: "00:00:5E:00:53:11", Priority: 1}},
		Fields: map[string]any{
			"http.user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
		},
		Quality: ingest.Quality{Score: 0.9},
	}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit low-confidence event: %v", err)
	}
	event.EventID = "evt-fp-2"
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit duplicate event: %v", err)
	}

	highEvent := ingest.NormalizedEvent{
		EventID: "evt-fp-3", SourceID: "syslog-fp", SourceType: "syslog",
		Time: now, IngestTime: now, TraceID: "trace-fp-3",
		DeviceKeys: []ingest.DeviceKey{{Type: "mac", Value: "00:00:5E:00:53:12", Priority: 1}},
		Fields: map[string]any{
			"tls.ja3": "771,4865,43,13",
		},
		Quality: ingest.Quality{Score: 0.9},
	}
	if err := sink.Emit(ctx, highEvent); err != nil {
		t.Fatalf("emit high-confidence event: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin verify: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set verify scope: %v", err)
	}
	var deviceType string
	var confidence float64
	if err := tx.QueryRow(ctx, `SELECT device_type, confidence FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND deleted_at IS NULL
		  AND hostname_hmac IS NULL AND mac_hmac IS NOT NULL
		ORDER BY created_at LIMIT 1`, tenantID, regionID).Scan(&deviceType, &confidence); err != nil {
		t.Fatalf("query first device: %v", err)
	}
	if deviceType != "WORKSTATION" || confidence != 0.55 {
		t.Fatalf("low-confidence device type=%s confidence=%v", deviceType, confidence)
	}
	var lowDeviceID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND device_type = 'WORKSTATION'`,
		tenantID, regionID).Scan(&lowDeviceID); err != nil {
		t.Fatalf("query low device id: %v", err)
	}
	var reviewCount int
	var observedType string
	var observedConfidence float64
	var reviewDeviceID, fingerprintID string
	if err := tx.QueryRow(ctx, `SELECT count(*), min(observed_type), min(observed_confidence),
		min(COALESCE(device_id::text, '')), min(fingerprint_id)
		FROM fingerprint_review WHERE tenant_id = $1 AND region_id = $2 AND status = 'OPEN'`,
		tenantID, regionID).Scan(&reviewCount, &observedType, &observedConfidence,
		&reviewDeviceID, &fingerprintID); err != nil {
		t.Fatalf("query reviews: %v", err)
	}
	if reviewCount != 1 || observedType != "WORKSTATION" || observedConfidence != 0.55 ||
		reviewDeviceID != lowDeviceID || fingerprintID != uaRule.FingerprintID {
		t.Fatalf("review count=%d type=%s conf=%v device=%s fingerprint=%s",
			reviewCount, observedType, observedConfidence, reviewDeviceID, fingerprintID)
	}
	var highType string
	var highConfidence float64
	if err := tx.QueryRow(ctx, `SELECT device_type, confidence FROM device
		WHERE tenant_id = $1 AND region_id = $2 AND device_type = 'IOT_CAMERA'`,
		tenantID, regionID).Scan(&highType, &highConfidence); err != nil {
		t.Fatalf("query high device: %v", err)
	}
	if highType != "IOT_CAMERA" || highConfidence != 0.95 {
		t.Fatalf("high-confidence device type=%s confidence=%v", highType, highConfidence)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit verify: %v", err)
	}
}
