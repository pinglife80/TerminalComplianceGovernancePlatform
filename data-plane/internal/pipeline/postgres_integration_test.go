package pipeline_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/l3"
	"github.com/tcgp/data-plane/internal/pipeline"
)

type postgresCaptureSink struct {
	events []ingest.NormalizedEvent
	err    error
}

func (s *postgresCaptureSink) Emit(_ context.Context, event ingest.NormalizedEvent) error {
	if s.err != nil {
		return s.err
	}
	s.events = append(s.events, event)
	return nil
}

func TestPostgresEventSinkPersistsDeviceAndEventBeforeDownstream(t *testing.T) {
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

	mac := "00:00:5E:00:53:09"
	derived, err := deriver.Derive(identity.Input{
		TenantID: tenantID, RegionID: regionID,
		Keys: []ingest.DeviceKey{{Type: "mac", Value: mac}},
	})
	if err != nil {
		t.Fatalf("derive device: %v", err)
	}
	execScoped(t, pool, tenantID, regionID, `INSERT INTO compliance_result
		(result_id, tenant_id, region_id, device_id, device_id_hash, rule_id, rule_version,
		 verdict, risk_level, matched_evidence, evaluated_at)
		VALUES ('res-pipeline-1', $1, $2, NULL, $3, 'R-PIPE-001', '1',
		 'FAIL', 'HIGH', '[]'::jsonb, now())`, tenantID, regionID, derived.KeyHash)

	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	event := ingest.NormalizedEvent{
		EventID: "evt-pipeline-1", SourceID: "syslog-e2e", SourceType: "syslog",
		Time: now, IngestTime: now, TraceID: "trace-pipe-1",
		DeviceKeys: []ingest.DeviceKey{
			{Type: "mac", Value: mac, Priority: 1},
			{Type: "ip_hostname", Value: "192.0.2.9|finance-ws-09", Priority: 3},
		},
		Fields: map[string]any{
			"device": map[string]any{"type": "storage", "authorized": false},
			"event":  map[string]any{"type": strings.Repeat("x", 100)},
		},
		Quality: ingest.Quality{Score: 0.9},
	}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("first emit: %v", err)
	}
	if len(next.events) != 1 || next.events[0].EventID != event.EventID {
		t.Fatalf("downstream events=%+v", next.events)
	}

	var eventCount, deviceCount, linkedCount int
	var payloadRef, traceID string
	var macHMAC, payloadHash []byte
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin verify: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set verify scope: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_record WHERE tenant_id=$1 AND region_id=$2`,
		tenantID, regionID).Scan(&eventCount); err != nil {
		t.Fatalf("count events: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT payload_ref, COALESCE(trace_id,''), payload_hash, event_type
		FROM event_record WHERE tenant_id=$1 AND region_id=$2 AND event_id=$3`,
		tenantID, regionID, event.EventID).Scan(&payloadRef, &traceID, &payloadHash, new(string)); err != nil {
		t.Fatalf("query event: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device WHERE tenant_id=$1 AND region_id=$2`,
		tenantID, regionID).Scan(&deviceCount); err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT mac_hmac FROM device WHERE tenant_id=$1 AND region_id=$2 AND mac_hmac IS NOT NULL`,
		tenantID, regionID).Scan(&macHMAC); err != nil {
		t.Fatalf("query device hmac: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM compliance_result
		WHERE tenant_id=$1 AND region_id=$2 AND result_id='res-pipeline-1' AND device_id IS NOT NULL`,
		tenantID, regionID).Scan(&linkedCount); err != nil {
		t.Fatalf("count linked result: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit verify: %v", err)
	}
	if eventCount != 1 || deviceCount != 1 || linkedCount != 1 {
		t.Fatalf("persisted event=%d device=%d linked=%d", eventCount, deviceCount, linkedCount)
	}
	if payloadRef != "normalized://evt-pipeline-1" || traceID != "trace-pipe-1" || len(payloadHash) != 32 || len(macHMAC) != 32 {
		t.Fatalf("event metadata ref=%q trace=%q hash=%d hmac=%d", payloadRef, traceID, len(payloadHash), len(macHMAC))
	}

	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("duplicate emit: %v", err)
	}
	if len(next.events) != 2 {
		t.Fatalf("downstream events after duplicate=%d, want 2", len(next.events))
	}
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin duplicate verify: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set duplicate scope: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_record WHERE tenant_id=$1 AND region_id=$2`,
		tenantID, regionID).Scan(&eventCount); err != nil {
		t.Fatalf("count duplicate events: %v", err)
	}
	_ = tx.Rollback(ctx)
	if eventCount != 1 {
		t.Fatalf("duplicate event persisted count=%d, want 1", eventCount)
	}

	noKey := event
	noKey.EventID = "evt-no-key"
	noKey.DeviceKeys = []ingest.DeviceKey{{Type: "mac_randomized", Value: "02:00:00:00:00:01"}}
	if err := sink.Emit(ctx, noKey); err != nil {
		t.Fatalf("no stable key should pass through: %v", err)
	}
	if len(next.events) != 3 {
		t.Fatalf("downstream after no-key=%d, want 3", len(next.events))
	}
	missingID := event
	missingID.EventID = ""
	if err := sink.Emit(ctx, missingID); err == nil {
		t.Fatal("event without event_id must fail persistence")
	}
	next.err = errors.New("synthetic downstream failure")
	if err := sink.Emit(ctx, event); !errors.Is(err, next.err) {
		t.Fatalf("downstream error = %v, want %v", err, next.err)
	}
	next.err = nil
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("nil downstream sink after no-key: %v", err)
	}
}

func TestPostgresEventSinkDualWritesDuringHMACSaltRotation(t *testing.T) {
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
	tenantID := randomUUID(t)
	regionID := randomUUID(t)
	t.Cleanup(func() { cleanupScope(t, pool, tenantID, regionID) })

	kms, err := l3.NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{"pipeline-test": []byte("pipeline-test-kek-0123456789abcdef")},
		map[string][]byte{"pipeline-master": []byte("pipeline-test-hmac-key-0123456789abcd")},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey("pipeline-master", []byte("pipeline-rotated-key-0123456789abc")); err != nil {
		t.Fatalf("rotate hmac key: %v", err)
	}
	source, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		tenantID: {ActiveKeyID: "pipeline-master", PreviousVersion: "1"},
	})
	if err != nil {
		t.Fatalf("new rotating salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte("pipeline-test-pepper-0123456789abcdef"), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	if err := deriver.Prepare(ctx, tenantID, regionID); err != nil {
		t.Fatalf("prepare rotator: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "pipeline-test", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	mac := "00:00:5E:00:53:19"
	pair, err := deriver.IndexPairContext(ctx, tenantID, regionID, "mac", mac)
	if err != nil || len(pair.Previous) != 32 {
		t.Fatalf("mac index pair previous=%d err=%v", len(pair.Previous), err)
	}
	macCipher, err := cipher.Encrypt(ctx, mac)
	if err != nil {
		t.Fatalf("encrypt mac: %v", err)
	}
	execScoped(t, pool, tenantID, regionID, `INSERT INTO device
		(tenant_id, region_id, mac_cipher, mac_hmac, status, first_seen, last_seen)
		VALUES ($1, $2, $3, $4, 'ACTIVE', now(), now())`,
		tenantID, regionID, macCipher, pair.Previous)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO compliance_result
		(result_id, tenant_id, region_id, device_id, device_id_hash, rule_id, rule_version,
		 verdict, risk_level, matched_evidence, evaluated_at)
		VALUES ('res-rotation-1', $1, $2, NULL, $3, 'R-ROT-001', '1',
		 'FAIL', 'HIGH', '[]'::jsonb, now())`, tenantID, regionID, pair.Previous)

	next := &postgresCaptureSink{}
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, next)
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	event := ingest.NormalizedEvent{
		EventID: "evt-rotation-1", SourceID: "syslog-rotation", SourceType: "syslog",
		Time: now, IngestTime: now,
		DeviceKeys: []ingest.DeviceKey{{Type: "mac", Value: mac, Priority: 1}},
		Fields:     map[string]any{"event": map[string]any{"type": "usb.insert"}},
		Quality:    ingest.Quality{Score: 0.9},
	}
	if err := sink.Emit(ctx, event); err != nil {
		t.Fatalf("emit during rotation: %v", err)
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
	var deviceCount int
	var macHMAC, macPrevious []byte
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device WHERE tenant_id = $1 AND region_id = $2`,
		tenantID, regionID).Scan(&deviceCount); err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if deviceCount != 1 {
		t.Fatalf("device count during rotation = %d, want 1 (must match previous salt row)", deviceCount)
	}
	if err := tx.QueryRow(ctx, `SELECT mac_hmac, mac_hmac_previous FROM device
		WHERE tenant_id = $1 AND region_id = $2`, tenantID, regionID).Scan(&macHMAC, &macPrevious); err != nil {
		t.Fatalf("read device hmacs: %v", err)
	}
	if !bytes.Equal(macHMAC, pair.Active) || !bytes.Equal(macPrevious, pair.Previous) {
		t.Fatalf("device dual-write active=%x previous=%x", macHMAC, macPrevious)
	}
	var eventHash, eventPrevious []byte
	if err := tx.QueryRow(ctx, `SELECT device_id_hash, device_id_hash_previous FROM event_record
		WHERE tenant_id = $1 AND region_id = $2 AND event_id = $3`,
		tenantID, regionID, event.EventID).Scan(&eventHash, &eventPrevious); err != nil {
		t.Fatalf("read event hmacs: %v", err)
	}
	if !bytes.Equal(eventHash, pair.Active) || !bytes.Equal(eventPrevious, pair.Previous) {
		t.Fatalf("event dual-write active=%x previous=%x", eventHash, eventPrevious)
	}
	var linkedDeviceID *string
	if err := tx.QueryRow(ctx, `SELECT device_id::text FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = 'res-rotation-1'`,
		tenantID, regionID).Scan(&linkedDeviceID); err != nil {
		t.Fatalf("read linked result: %v", err)
	}
	if linkedDeviceID == nil {
		t.Fatal("existing compliance result must link to device matched via previous salt")
	}
}

func TestPostgresEventSinkKeepsDevicesSharingIPAndHostSuffixSeparate(t *testing.T) {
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
	tenantID := randomUUID(t)
	regionID := randomUUID(t)
	t.Cleanup(func() { cleanupScope(t, pool, tenantID, regionID) })
	deriver := testIdentityDeriver(t, tenantID)
	kms, _ := l3.NewLocalFakeKMS(map[string][]byte{"pipeline-test": []byte("pipeline-test-kek-0123456789abcdef")})
	cipher, err := l3.NewEnvelopeService(kms, "pipeline-test", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, nil)
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}
	now := time.Date(2026, 12, 23, 12, 30, 0, 0, time.UTC)
	for index, mac := range []string{"00:00:5E:00:53:31", "00:00:5E:00:53:32"} {
		event := ingest.NormalizedEvent{
			EventID: "evt-shared-ip-" + string(rune('a'+index)), SourceID: "syslog-shared",
			SourceType: "syslog", Time: now, IngestTime: now,
			DeviceKeys: []ingest.DeviceKey{
				{Type: "mac", Value: mac, Priority: 1},
				{Type: "ip_hostname", Value: "192.0.2.41|host-" + string(rune('a'+index)), Priority: 3},
			},
			Fields:  map[string]any{"event": map[string]any{"type": "usb.insert"}},
			Quality: ingest.Quality{Score: 0.9},
		}
		if err := sink.Emit(ctx, event); err != nil {
			t.Fatalf("emit device %d: %v", index, err)
		}
	}
	var count int
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin verify: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set verify scope: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device WHERE tenant_id = $1 AND region_id = $2`,
		tenantID, regionID).Scan(&count); err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if count != 2 {
		t.Fatalf("distinct MAC devices sharing IP must not merge: count=%d, want 2", count)
	}
}

func TestNewPostgresEventSinkValidatesDependencies(t *testing.T) {
	if _, err := pipeline.NewPostgresEventSink(nil, nil, nil, "", "", nil); err == nil {
		t.Fatal("nil dependencies must fail")
	}
	deriver := testIdentityDeriver(t, "t")
	kms, _ := l3.NewLocalFakeKMS(map[string][]byte{"k": []byte("pipeline-test-kek-0123456789abcdef")})
	cipher, _ := l3.NewEnvelopeService(kms, "k", nil)
	if _, err := pipeline.NewPostgresEventSink(&pgxpool.Pool{}, deriver, cipher, "", "r", nil); err == nil {
		t.Fatal("missing tenant must fail")
	}
	if _, err := pipeline.NewPostgresEventSink(&pgxpool.Pool{}, deriver, cipher, "t", "", nil); err == nil {
		t.Fatal("missing region must fail")
	}
}

// FR-IDN-01/02：仅 ip:hostname 稳定键（本地管理随机 MAC 被排除）的设备重复上报时，
// 必须按 (ip_hmac, hostname_hmac) 命中原设备，不得重复建档或制造身份冲突。
func TestPostgresEventSinkMatchesIPHostnameIdentityWithoutStableMAC(t *testing.T) {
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
	sink, err := pipeline.NewPostgresEventSink(pool, deriver, cipher, tenantID, regionID, nil)
	if err != nil {
		t.Fatalf("new sink: %v", err)
	}

	keys := []ingest.DeviceKey{
		{Type: "mac_randomized", Value: "02:00:00:00:00:01", Priority: 0},
		{Type: "ip_hostname", Value: "198.18.0.1|m3-h-00000", Priority: 4},
	}
	derived, err := deriver.Derive(identity.Input{TenantID: tenantID, RegionID: regionID, Keys: keys})
	if err != nil {
		t.Fatalf("derive device: %v", err)
	}
	if derived.KeyType != identity.KeyTypeIPHostname {
		t.Fatalf("derived key type=%s, want ip_hostname", derived.KeyType)
	}
	execScoped(t, pool, tenantID, regionID, `INSERT INTO compliance_result
		(result_id, tenant_id, region_id, device_id, device_id_hash, rule_id, rule_version,
		 verdict, risk_level, matched_evidence, evaluated_at)
		VALUES ('res-ip-hostname-1', $1, $2, NULL, $3, 'R-IDN-001', '1',
		 'FAIL', 'HIGH', '[]'::jsonb, now())`, tenantID, regionID, derived.KeyHash)

	base := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	for index := 0; index < 2; index++ {
		at := base.Add(time.Duration(index) * time.Minute)
		event := ingest.NormalizedEvent{
			EventID:    "evt-ip-hostname-" + string(rune('1'+index)),
			SourceID:   "syslog-m3",
			SourceType: "syslog",
			Time:       at,
			IngestTime: at,
			TraceID:    "trace-ip-hostname",
			DeviceKeys: keys,
			Fields:     map[string]any{"event.type": "usb.insert"},
			Quality:    ingest.Quality{Score: 0.9, SourceTrust: 0.9},
		}
		if emitErr := sink.Emit(ctx, event); emitErr != nil {
			t.Fatalf("emit %d: %v", index, emitErr)
		}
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
	var deviceCount, conflictCount, eventCount, linkedCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device WHERE tenant_id=$1 AND region_id=$2`,
		tenantID, regionID).Scan(&deviceCount); err != nil {
		t.Fatalf("count devices: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM device_identity_conflict WHERE tenant_id=$1 AND region_id=$2`,
		tenantID, regionID).Scan(&conflictCount); err != nil {
		t.Fatalf("count conflicts: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM event_record WHERE tenant_id=$1 AND region_id=$2`,
		tenantID, regionID).Scan(&eventCount); err != nil {
		t.Fatalf("count events: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM compliance_result
		WHERE tenant_id=$1 AND region_id=$2 AND result_id='res-ip-hostname-1' AND device_id IS NOT NULL`,
		tenantID, regionID).Scan(&linkedCount); err != nil {
		t.Fatalf("count linked results: %v", err)
	}
	if deviceCount != 1 || conflictCount != 0 || eventCount != 2 || linkedCount != 1 {
		t.Fatalf("device=%d conflict=%d event=%d linked=%d, want 1/0/2/1",
			deviceCount, conflictCount, eventCount, linkedCount)
	}
}

func testIdentityDeriver(t *testing.T, tenantID string) *identity.Deriver {
	t.Helper()
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{"pipeline-test": []byte("pipeline-test-kek-0123456789abcdef")},
		map[string][]byte{"pipeline-master": []byte("pipeline-test-hmac-key-0123456789abcd")},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	source, err := l3.NewKMSHMACSaltSource(kms, map[string]string{tenantID: "pipeline-master"})
	if err != nil {
		t.Fatalf("new salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte("pipeline-test-pepper-0123456789abcdef"), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	return deriver
}

func randomUUID(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

func execScoped(t *testing.T, pool *pgxpool.Pool, tenantID, regionID, query string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin scoped exec: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set scoped exec: %v", err)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		t.Fatalf("scoped exec: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit scoped exec: %v", err)
	}
}

func cleanupScope(t *testing.T, pool *pgxpool.Pool, tenantID, regionID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		return
	}
	for _, statement := range []string{
		`DELETE FROM device_identity_conflict WHERE tenant_id = $1 AND region_id = $2`,
		`DELETE FROM device_identity_history WHERE tenant_id = $1 AND region_id = $2`,
		`DELETE FROM event_record WHERE tenant_id = $1 AND region_id = $2`,
		`DELETE FROM compliance_result WHERE tenant_id = $1 AND region_id = $2`,
		`DELETE FROM device WHERE tenant_id = $1 AND region_id = $2`,
	} {
		_, _ = tx.Exec(ctx, statement, tenantID, regionID)
	}
	_ = tx.Commit(ctx)
}
