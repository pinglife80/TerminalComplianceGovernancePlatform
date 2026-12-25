package ippool_test

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/ippool"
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

func TestPostgresIPPoolStoreUsageAndRLS(t *testing.T) {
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
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{
		"ippool-test": []byte("ippool-test-kek-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "ippool-test", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	scope := ippool.Scope{TenantID: randomUUID(t), RegionID: randomUUID(t)}
	other := ippool.Scope{TenantID: randomUUID(t), RegionID: scope.RegionID}
	store := ippool.NewPostgresStore(pool, cipher)
	audit := ippool.NewPostgresAuditWriter(pool)
	service := ippool.NewService(store, audit)

	insertDevice := func(target ippool.Scope, ip string, deleted bool) {
		t.Helper()
		ipCipher, encryptErr := cipher.Encrypt(ctx, ip)
		if encryptErr != nil {
			t.Fatalf("encrypt ip: %v", encryptErr)
		}
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin insert device: %v", beginErr)
		}
		if _, scopeErr := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, target.TenantID, target.RegionID); scopeErr != nil {
			t.Fatalf("set scope: %v", scopeErr)
		}
		ipHMAC := make([]byte, 32)
		_, _ = cryptorand.Read(ipHMAC)
		var deletedAt any
		if deleted {
			deletedAt = "2026-12-01T00:00:00Z"
		}
		if _, err := tx.Exec(ctx, `INSERT INTO device (
			tenant_id, region_id, ip_cipher, ip_hmac, status, created_by, updated_by, deleted_at
		) VALUES ($1, $2, $3, $4, 'ACTIVE', 'test', 'test', $5::timestamptz)`,
			target.TenantID, target.RegionID, ipCipher, ipHMAC, deletedAt); err != nil {
			t.Fatalf("insert device: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit device: %v", err)
		}
	}
	insertDevice(scope, "192.0.2.10", false)
	insertDevice(scope, "192.0.2.10", false)
	insertDevice(scope, "192.0.2.20", false)
	insertDevice(scope, "198.51.100.5", false)
	insertDevice(scope, "192.0.2.30", true)
	insertDevice(other, "192.0.2.40", false)

	created, err := service.CreatePool(ctx, scope, ippool.CreateInput{
		Name: "办公网段", CIDR: "192.0.2.0/24", VLAN: "20", Actor: "pg-operator",
	})
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	if created.TotalAddresses != 254 || created.UsedAddresses != 2 || created.Utilization != 0.0079 {
		t.Fatalf("created pool usage = %+v", created)
	}
	if _, err := service.CreatePool(ctx, scope, ippool.CreateInput{
		Name: "重叠重复", CIDR: "192.0.2.0/24", Actor: "pg-operator",
	}); !errors.Is(err, ippool.ErrConflict) {
		t.Fatalf("duplicate pool err = %v", err)
	}
	listed, err := service.ListPools(ctx, scope)
	if err != nil || len(listed) != 1 || listed[0].UsedAddresses != 2 {
		t.Fatalf("list pools = %+v err=%v", listed, err)
	}
	otherPools, err := service.ListPools(ctx, other)
	if err != nil || len(otherPools) != 0 {
		t.Fatalf("cross-tenant pools = %+v err=%v", otherPools, err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin audit query: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set audit scope: %v", err)
	}
	var auditCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM audit_record
		WHERE tenant_id = $1 AND region_id = $2 AND action = 'ip_pool.create'`,
		scope.TenantID, scope.RegionID).Scan(&auditCount); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("ip_pool.create audit count = %d", auditCount)
	}
	// 无会话租户/区域上下文时 FORCE RLS 必须返回 0 行。
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin raw query: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	var visible int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM ip_pool`).Scan(&visible); err != nil {
		t.Fatalf("raw ip_pool count: %v", err)
	}
	if visible != 0 {
		t.Fatalf("unscoped ip_pool rows visible = %d", visible)
	}
}
