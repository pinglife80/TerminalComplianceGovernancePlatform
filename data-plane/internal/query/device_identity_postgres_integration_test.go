package query

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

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

func queryIntegrationPool(t *testing.T) *pgxpool.Pool {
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

// FR-IDN-04：绑定历史 L3 脱敏查询、状态机枚举查询与 RLS 隔离。
func TestPostgresDeviceIdentityHistoryAndLifecycleStatuses(t *testing.T) {
	pool := queryIntegrationPool(t)
	ctx := context.Background()
	scope := Scope{TenantID: randomUUID(t), RegionID: randomUUID(t)}
	other := Scope{TenantID: randomUUID(t), RegionID: scope.RegionID}
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{
		"query-history": []byte("query-history-kek-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "query-history", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	store := NewPostgresStore(pool, cipher)

	hashBytes := make([]byte, 32)
	_, _ = cryptorand.Read(hashBytes)
	hashHex := hex.EncodeToString(hashBytes)
	macCipher, _ := cipher.Encrypt(ctx, "00:00:5e:00:53:11")
	ipCipher, _ := cipher.Encrypt(ctx, "192.0.2.10")
	hostCipher, _ := cipher.Encrypt(ctx, "finance-ws-01")
	macHMAC := make([]byte, 32)
	ipHMAC := make([]byte, 32)
	hostHMAC := make([]byte, 32)
	_, _ = cryptorand.Read(macHMAC)
	_, _ = cryptorand.Read(ipHMAC)
	_, _ = cryptorand.Read(hostHMAC)
	macHMAC = hashBytes

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin seed: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set seed scope: %v", err)
	}
	var deviceID string
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if err := tx.QueryRow(ctx, `INSERT INTO device (
		tenant_id, region_id, mac_hmac, status, last_seen, created_by, updated_by
	) VALUES ($1, $2, $3, 'STALE', $4, 'test', 'test') RETURNING id::text`,
		scope.TenantID, scope.RegionID, macHMAC, now.Add(-10*time.Minute)).Scan(&deviceID); err != nil {
		t.Fatalf("insert device: %v", err)
	}
	archivedID := randomUUID(t)
	archivedHash := make([]byte, 32)
	_, _ = cryptorand.Read(archivedHash)
	if _, err := tx.Exec(ctx, `INSERT INTO device (
		id, tenant_id, region_id, hostname_hmac, status, last_seen, created_by, updated_by
	) VALUES ($1, $2, $3, $4, 'ARCHIVED', $5, 'test', 'test')`,
		archivedID, scope.TenantID, scope.RegionID, archivedHash, now.Add(-100*24*time.Hour)); err != nil {
		t.Fatalf("insert archived device: %v", err)
	}
	for _, entry := range []struct {
		field  string
		cipher []byte
		hmac   []byte
		at     time.Time
		source string
		weight float64
	}{
		{"mac", macCipher, macHMAC, now.Add(-3 * time.Minute), "syslog-hist", 0.9},
		{"ip", ipCipher, ipHMAC, now.Add(-2 * time.Minute), "syslog-hist", 0.9},
		{"hostname", hostCipher, hostHMAC, now.Add(-time.Minute), "syslog-hist", 0.9},
	} {
		if _, err := tx.Exec(ctx, `INSERT INTO device_identity_history (
			tenant_id, region_id, device_id, field, value_cipher, value_hmac,
			source, weight, observed_at, created_by
		) VALUES ($1, $2, $3::uuid, $4, $5, $6, $7, $8, $9, 'ingest-pipeline')`,
			scope.TenantID, scope.RegionID, deviceID, entry.field, entry.cipher, entry.hmac,
			entry.source, entry.weight, entry.at); err != nil {
			t.Fatalf("insert history %s: %v", entry.field, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit seed: %v", err)
	}

	history, err := store.ListDeviceIdentityHistory(ctx, scope, hashHex, 10)
	if err != nil {
		t.Fatalf("list identity history: %v", err)
	}
	if len(history) != 3 {
		t.Fatalf("history len = %d: %+v", len(history), history)
	}
	if history[0].Field != "hostname" || history[0].ValueMasked != l3.MaskHostname("finance-ws-01") ||
		history[1].Field != "ip" || history[1].ValueMasked != l3.MaskIP("192.0.2.10") ||
		history[2].Field != "mac" || history[2].ValueMasked != l3.MaskMAC("00:00:5e:00:53:11") {
		t.Fatalf("unexpected history ordering/masking: %+v", history)
	}
	if history[0].Source != "syslog-hist" || history[0].Weight != 0.9 {
		t.Fatalf("unexpected history metadata: %+v", history[0])
	}
	raw, err := json.Marshal(history)
	if err != nil || len(raw) == 0 {
		t.Fatalf("marshal history: %s err=%v", raw, err)
	}
	for _, plaintext := range []string{"finance-ws-01", "192.0.2.10", "00:00:5e:00:53:11"} {
		if strings.Contains(string(raw), plaintext) {
			t.Fatalf("history json leaks plaintext %q: %s", plaintext, raw)
		}
	}
	if _, err := store.ListDeviceIdentityHistory(ctx, other, hashHex, 10); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant history err = %v", err)
	}

	staleDevices, err := store.ListDevices(ctx, scope, Paging{Page: 1, PageSize: 20}, DeviceFilter{Status: "STALE"})
	if err != nil || len(staleDevices.Items) != 1 || staleDevices.Items[0].Status != "STALE" {
		t.Fatalf("stale devices = %+v err=%v", staleDevices, err)
	}
	archivedDevices, err := store.ListDevices(ctx, scope, Paging{Page: 1, PageSize: 20}, DeviceFilter{Status: "ARCHIVED"})
	if err != nil || len(archivedDevices.Items) != 1 || archivedDevices.Items[0].Status != "ARCHIVED" {
		t.Fatalf("archived devices = %+v err=%v", archivedDevices, err)
	}

	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin raw query: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	var visible int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM device_identity_history`).Scan(&visible); err != nil {
		t.Fatalf("raw history count: %v", err)
	}
	if visible != 0 {
		t.Fatalf("unscoped history rows visible = %d", visible)
	}
}
