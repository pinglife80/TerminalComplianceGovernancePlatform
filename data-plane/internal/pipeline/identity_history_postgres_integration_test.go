package pipeline_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
	"github.com/tcgp/data-plane/internal/pipeline"
)

// FR-IDN-04：事件入库在 device_identity_history 记录 MAC/IP/主机名绑定历史（仅密文与 HMAC）。
func TestPostgresEventSinkRecordsIdentityBindingHistory(t *testing.T) {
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
			`DELETE FROM device_identity_history WHERE tenant_id = $1 AND region_id = $2`,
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
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, nil)
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}
	t1 := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	event := ingest.NormalizedEvent{
		EventID: "evt-hist-1", SourceID: "syslog-hist", SourceType: "syslog",
		Time: t1, IngestTime: t1, TraceID: "trace-hist-1",
		DeviceKeys: []ingest.DeviceKey{
			{Type: "mac", Value: "00:00:5E:00:53:21", Priority: 1},
			{Type: "ip_hostname", Value: "192.0.2.10|finance-ws-01", Priority: 3},
		},
		Fields:  map[string]any{"event": map[string]any{"type": "login"}},
		Quality: ingest.Quality{Score: 0.9, SourceTrust: 0.9},
	}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit first event: %v", err)
	}
	event.EventID = "evt-hist-2"
	event.Time = t1.Add(5 * time.Minute)
	event.IngestTime = t1.Add(5 * time.Minute)
	event.DeviceKeys[1] = ingest.DeviceKey{Type: "ip_hostname", Value: "192.0.2.11|finance-ws-01", Priority: 3}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit second event: %v", err)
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
	var total, macRows, ipRows, hostRows int
	var source string
	var weight float64
	var observed time.Time
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2`, tenantID, regionID).Scan(&total); err != nil {
		t.Fatalf("count history: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'mac'`,
		tenantID, regionID).Scan(&macRows); err != nil {
		t.Fatalf("count mac history: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'ip'`,
		tenantID, regionID).Scan(&ipRows); err != nil {
		t.Fatalf("count ip history: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'hostname'`,
		tenantID, regionID).Scan(&hostRows); err != nil {
		t.Fatalf("count hostname history: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT source, weight, observed_at FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'ip'
		ORDER BY observed_at DESC LIMIT 1`, tenantID, regionID).Scan(&source, &weight, &observed); err != nil {
		t.Fatalf("query latest ip history: %v", err)
	}
	if total != 6 || macRows != 2 || ipRows != 2 || hostRows != 2 {
		t.Fatalf("history counts total=%d mac=%d ip=%d host=%d", total, macRows, ipRows, hostRows)
	}
	if source != "syslog-hist" || weight != 0.9 || !observed.UTC().Equal(t1.Add(5*time.Minute)) {
		t.Fatalf("latest ip history source=%s weight=%v observed=%s", source, weight, observed)
	}
	var cipherLen int
	if err := tx.QueryRow(ctx, `SELECT octet_length(value_cipher) FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'mac' LIMIT 1`,
		tenantID, regionID).Scan(&cipherLen); err != nil {
		t.Fatalf("query cipher len: %v", err)
	}
	if cipherLen == 0 {
		t.Fatal("identity history cipher must be non-empty")
	}
}
