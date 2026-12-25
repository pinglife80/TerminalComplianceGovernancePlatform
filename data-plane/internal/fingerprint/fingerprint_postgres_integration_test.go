package fingerprint_test

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/fingerprint"
)

func randomScope(t *testing.T) fingerprint.Scope {
	t.Helper()
	return fingerprint.Scope{TenantID: randomUUID(t), RegionID: randomUUID(t)}
}

func randomUUID(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := cryptorand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" +
		encoded[16:20] + "-" + encoded[20:32]
}

func fingerprintIntegrationPool(t *testing.T) *pgxpool.Pool {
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

// FR-IDN-03/05：V24 指纹规则/复核持久化、FORCE RLS 隔离、准确率与修正设备类型。
func TestPostgresFingerprintStoreLifecycleAndRLS(t *testing.T) {
	pool := fingerprintIntegrationPool(t)
	scope := randomScope(t)
	ctx := context.Background()
	store := fingerprint.NewPostgresStore(pool)
	audit := fingerprint.NewPostgresAuditWriter(pool)
	service := fingerprint.NewService(store, audit)

	rule, err := service.UpsertRule(ctx, scope, fingerprint.UpsertRuleInput{
		Name: "低置信度 UA", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "Windows NT 10.0",
		DeviceType: "WORKSTATION", Vendor: "Microsoft", OSType: "Windows",
		Confidence: 0.5, Priority: 90, Actor: "pg-operator",
	})
	if err != nil {
		t.Fatalf("upsert rule: %v", err)
	}
	if rule.Version != 1 || rule.TenantID != scope.TenantID {
		t.Fatalf("unexpected rule: %+v", rule)
	}
	updated, err := service.UpsertRule(ctx, scope, fingerprint.UpsertRuleInput{
		FingerprintID: rule.FingerprintID, Name: "低置信度 UA v2", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "Windows NT 10.0",
		DeviceType: "WORKSTATION", Confidence: 0.55, Priority: 90, Actor: "pg-operator",
	})
	if err != nil || updated.Version != 2 || updated.Confidence != 0.55 {
		t.Fatalf("update rule = %+v err=%v", updated, err)
	}
	if _, err := service.UpsertRule(ctx, scope, fingerprint.UpsertRuleInput{
		Name: "重复 UA", SignalType: fingerprint.SignalUA,
		MatchType: fingerprint.MatchContains, Pattern: "windows nt 10.0",
		DeviceType: "DUP", Confidence: 0.8, Actor: "pg-operator",
	}); !errors.Is(err, fingerprint.ErrConflict) {
		t.Fatalf("duplicate rule err = %v", err)
	}
	if _, err := service.UpsertRule(ctx, scope, fingerprint.UpsertRuleInput{
		Name: "JA3 摄像头", SignalType: fingerprint.SignalJA3,
		MatchType: fingerprint.MatchExact, Pattern: "771,4865,43,13",
		DeviceType: "IOT_CAMERA", Confidence: 0.95, Priority: 10, Actor: "pg-operator",
	}); err != nil {
		t.Fatalf("upsert ja3 rule: %v", err)
	}
	rules, err := service.ListRules(ctx, scope)
	if err != nil || len(rules) != 2 {
		t.Fatalf("rules=%+v err=%v", rules, err)
	}
	classification, matched, err := service.Classify(ctx, scope, map[string]any{
		"http.user_agent": "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
	})
	if err != nil || !matched || classification.DeviceType != "WORKSTATION" ||
		!classification.ReviewRequired || classification.Confidence != 0.55 {
		t.Fatalf("classification=%+v matched=%v err=%v", classification, matched, err)
	}

	// 准备一条设备记录验证 CORRECTED 时同步修正设备类型。
	var deviceID string
	if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&deviceID); err != nil {
		t.Fatalf("generate device id: %v", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin device insert: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set device scope: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO device (
		id, tenant_id, region_id, device_type, confidence, status, created_by, updated_by
	) VALUES ($1, $2, $3, 'WORKSTATION', 0.55, 'ACTIVE', 'pg-test', 'pg-test')`,
		deviceID, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit device: %v", err)
	}

	review, err := service.RecordReview(ctx, scope, fingerprint.ReviewInput{
		DeviceID: deviceID, DeviceIDHash: testDevice, EventID: "evt-pg-fp-1",
		FingerprintID: classification.FingerprintID, ObservedType: "WORKSTATION",
		ObservedConfidence: 0.55, SignalType: fingerprint.SignalUA,
		SignalValue: "Mozilla/5.0 (Windows NT 10.0; Win64; x64)",
	})
	if err != nil {
		t.Fatalf("record review: %v", err)
	}
	duplicate, err := service.RecordReview(ctx, scope, fingerprint.ReviewInput{
		DeviceID: deviceID, DeviceIDHash: testDevice, ObservedType: "WORKSTATION",
		ObservedConfidence: 0.55, SignalType: fingerprint.SignalUA,
	})
	if err != nil || duplicate.ReviewID != review.ReviewID {
		t.Fatalf("duplicate review = %+v err=%v", duplicate, err)
	}
	open, err := service.ListReviews(ctx, scope, fingerprint.ReviewOpen)
	if err != nil || len(open) != 1 || open[0].DeviceID != deviceID {
		t.Fatalf("open reviews=%+v err=%v", open, err)
	}

	resolved, err := service.ResolveReview(ctx, scope, review.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewCorrected, ReviewedType: "LAPTOP",
		Note: "人工复核为笔记本", Actor: "pg-reviewer",
	})
	if err != nil {
		t.Fatalf("resolve review: %v", err)
	}
	if resolved.Status != fingerprint.ReviewCorrected || resolved.ReviewedType != "LAPTOP" ||
		resolved.ReviewedBy != "pg-reviewer" || resolved.ReviewedAt == nil {
		t.Fatalf("resolved review = %+v", resolved)
	}
	if _, err := service.ResolveReview(ctx, scope, review.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewDismissed, Actor: "pg-reviewer",
	}); !errors.Is(err, fingerprint.ErrConflict) {
		t.Fatalf("duplicate resolve err = %v", err)
	}

	var deviceType string
	var confidence float64
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin device verify: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set verify scope: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT device_type, confidence FROM device WHERE id = $1`,
		deviceID).Scan(&deviceType, &confidence); err != nil {
		t.Fatalf("query device: %v", err)
	}
	if deviceType != "LAPTOP" || confidence != 1.0 {
		t.Fatalf("device after correction type=%s confidence=%v", deviceType, confidence)
	}
	auditActions := []string{}
	rows, err := tx.Query(ctx, `SELECT action FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 ORDER BY seq_no`, scope.TenantID, scope.RegionID)
	if err != nil {
		t.Fatalf("query audit: %v", err)
	}
	for rows.Next() {
		var action string
		if err := rows.Scan(&action); err != nil {
			t.Fatalf("scan audit: %v", err)
		}
		auditActions = append(auditActions, action)
	}
	rows.Close()
	upserts, resolves := 0, 0
	for _, action := range auditActions {
		switch action {
		case "fingerprint.upsert":
			upserts++
		case "fingerprint.review.resolve":
			resolves++
		}
	}
	if upserts != 3 || resolves != 1 {
		t.Fatalf("audit actions=%v upserts=%d resolves=%d", auditActions, upserts, resolves)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit verify: %v", err)
	}

	stats, err := service.Accuracy(ctx, scope)
	if err != nil || stats.RuleCount != 2 || stats.EnabledRuleCount != 2 ||
		stats.CorrectedCount != 1 || stats.ReviewedCount != 1 || stats.Accuracy != 0 ||
		len(stats.ByDeviceType) != 1 || stats.ByDeviceType[0].DeviceType != "WORKSTATION" {
		t.Fatalf("accuracy stats=%+v err=%v", stats, err)
	}

	other := randomScope(t)
	if otherRules, err := service.ListRules(ctx, other); err != nil || len(otherRules) != 0 {
		t.Fatalf("cross-tenant rules=%+v err=%v", otherRules, err)
	}
	if otherReviews, err := service.ListReviews(ctx, other, ""); err != nil || len(otherReviews) != 0 {
		t.Fatalf("cross-tenant reviews=%+v err=%v", otherReviews, err)
	}
	if _, err := service.ResolveReview(ctx, other, review.ReviewID, fingerprint.ResolutionInput{
		Decision: fingerprint.ReviewDismissed, Actor: "other",
	}); !errors.Is(err, fingerprint.ErrNotFound) {
		t.Fatalf("cross-tenant resolve err = %v", err)
	}

	// 无会话租户/区域上下文时 FORCE RLS 必须返回 0 行。
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin raw query: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var rulesVisible, reviewsVisible int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM fingerprint_rule`).Scan(&rulesVisible); err != nil {
		t.Fatalf("raw rules count: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM fingerprint_review`).Scan(&reviewsVisible); err != nil {
		t.Fatalf("raw reviews count: %v", err)
	}
	if rulesVisible != 0 || reviewsVisible != 0 {
		t.Fatalf("unscoped rows visible rules=%d reviews=%d", rulesVisible, reviewsVisible)
	}
}
