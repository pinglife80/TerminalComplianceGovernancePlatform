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

// FR-IDN-03/§5.3：设备画像属性写入设备宽表，后续事件只更新本次观测到的字段。
func TestPostgresEventSinkPersistsDeviceProfileAttributes(t *testing.T) {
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
	t.Cleanup(func() { cleanupScope(t, pool, tenantID, regionID) })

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
	next := &postgresCaptureSink{}
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, next)
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}

	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	mac := "00:00:5E:00:53:21"
	event := ingest.NormalizedEvent{
		EventID: "evt-profile-1", SourceID: "syslog-profile", SourceType: "syslog",
		Time: now, IngestTime: now, TraceID: "trace-profile-1",
		DeviceKeys: []ingest.DeviceKey{{Type: "mac", Value: mac, Priority: 1}},
		Fields: map[string]any{
			"device.vendor":     "Acme",
			"device.model":      "Model-X",
			"device.os_type":    "linux",
			"device.os_version": "6.1",
			"device.open_ports": []any{float64(443), "22", float64(443)},
		},
		Quality: ingest.Quality{Score: 0.9},
	}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit profile event: %v", err)
	}

	var vendor, model, osType, osVersion, openPorts string
	readProfile := func() {
		t.Helper()
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin profile verify: %v", beginErr)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, scopeErr := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, tenantID, regionID); scopeErr != nil {
			t.Fatalf("set profile verify scope: %v", scopeErr)
		}
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(vendor, ''), COALESCE(model, ''), COALESCE(os_type, ''),
			       COALESCE(os_version, ''), COALESCE(open_ports::text, '[]')
			FROM device WHERE tenant_id = $1 AND region_id = $2`,
			tenantID, regionID).Scan(&vendor, &model, &osType, &osVersion, &openPorts); err != nil {
			t.Fatalf("read device profile: %v", err)
		}
		_ = tx.Commit(ctx)
	}
	readProfile()
	if vendor != "Acme" || model != "Model-X" || osType != "linux" || osVersion != "6.1" ||
		openPorts != "[22, 443]" {
		t.Fatalf("profile=%q/%q/%q/%q ports=%s", vendor, model, osType, osVersion, openPorts)
	}

	// 第二次事件只携带型号与新的开放端口：未出现的画像字段保持上一观测值。
	event.EventID = "evt-profile-2"
	event.Fields = map[string]any{
		"device.model":      "Model-Y",
		"device.open_ports": "80, 8080",
	}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit profile update: %v", err)
	}
	readProfile()
	if vendor != "Acme" || model != "Model-Y" || osType != "linux" || osVersion != "6.1" ||
		openPorts != "[80, 8080]" {
		t.Fatalf("updated profile=%q/%q/%q/%q ports=%s", vendor, model, osType, osVersion, openPorts)
	}
}
