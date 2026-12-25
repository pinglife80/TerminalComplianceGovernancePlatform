package identityconflict_test

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/identityconflict"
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

// FR-IDN-02：冲突队列持久化、L3 掩码展示、确认幂等与 FORCE RLS 隔离。
func TestPostgresIdentityConflictStoreListResolveAndRLS(t *testing.T) {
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
		"conflict-test": []byte("conflict-test-kek-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("new fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "conflict-test", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	scope := identityconflict.Scope{TenantID: randomUUID(t), RegionID: randomUUID(t)}
	other := identityconflict.Scope{TenantID: randomUUID(t), RegionID: scope.RegionID}
	store := identityconflict.NewPostgresStore(pool, cipher)
	service := identityconflict.NewService(store, identityconflict.NewPostgresAuditWriter(pool))

	insertDevice := func(mac string) string {
		t.Helper()
		hmac := make([]byte, 32)
		_, _ = cryptorand.Read(hmac)
		cipherText, encryptErr := cipher.Encrypt(ctx, mac)
		if encryptErr != nil {
			t.Fatalf("encrypt mac: %v", encryptErr)
		}
		tx, beginErr := pool.Begin(ctx)
		if beginErr != nil {
			t.Fatalf("begin insert device: %v", beginErr)
		}
		if _, scopeErr := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); scopeErr != nil {
			t.Fatalf("set device scope: %v", scopeErr)
		}
		var id string
		if scanErr := tx.QueryRow(ctx, `INSERT INTO device (
			tenant_id, region_id, mac_cipher, mac_hmac, status, created_by, updated_by
		) VALUES ($1, $2, $3, $4, 'ACTIVE', 'test', 'test') RETURNING id::text`,
			scope.TenantID, scope.RegionID, cipherText, hmac).Scan(&id); scanErr != nil {
			t.Fatalf("insert device: %v", scanErr)
		}
		if commitErr := tx.Commit(ctx); commitErr != nil {
			t.Fatalf("commit device: %v", commitErr)
		}
		return id
	}
	deviceID := insertDevice("00:00:5E:00:53:41")
	otherDeviceID := insertDevice("00:00:5E:00:53:42")
	sharedMAC := "00:00:5E:00:53:43"
	sharedCipher, _ := cipher.Encrypt(ctx, sharedMAC)
	sharedHMAC := make([]byte, 32)
	_, _ = cryptorand.Read(sharedHMAC)
	observedAt := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	var conflictID string
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin seed conflict: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set conflict scope: %v", err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO device_identity_conflict (
		tenant_id, region_id, device_id, conflicting_device_id, field,
		value_cipher, value_hmac, source, weight, observed_at, created_by
	) VALUES ($1, $2, $3::uuid, $4::uuid, 'mac', $5, $6, 'controller-1', 1.0, $7, 'test')
	RETURNING conflict_id::text`, scope.TenantID, scope.RegionID, deviceID, otherDeviceID,
		sharedCipher, sharedHMAC, observedAt).Scan(&conflictID); err != nil {
		t.Fatalf("insert conflict: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit conflict seed: %v", err)
	}

	listed, err := service.List(ctx, scope, "OPEN")
	if err != nil || len(listed) != 1 {
		t.Fatalf("list conflicts = %+v err=%v", listed, err)
	}
	item := listed[0]
	if item.ConflictID != conflictID || item.Field != "mac" ||
		item.ValueMasked != l3.MaskMAC(sharedMAC) || item.ValueMasked == sharedMAC ||
		item.Source != "controller-1" || item.Weight != 1.0 ||
		item.DeviceIDHash == "" || item.ConflictingDeviceIDHash == "" ||
		!item.ObservedAt.Equal(observedAt) || item.Status != "OPEN" {
		t.Fatalf("unexpected conflict view: %+v", item)
	}
	otherList, err := service.List(ctx, other, "")
	if err != nil || len(otherList) != 0 {
		t.Fatalf("cross-tenant conflicts = %+v err=%v", otherList, err)
	}

	resolved, err := service.Resolve(ctx, scope, conflictID, identityconflict.ResolveInput{
		Decision: "CONFIRMED", Note: "确认归属新设备", Actor: "operator-1",
	})
	if err != nil || resolved.Status != "CONFIRMED" || resolved.ResolvedBy != "operator-1" ||
		resolved.Note != "确认归属新设备" || resolved.ResolvedAt == nil {
		t.Fatalf("resolved = %+v err=%v", resolved, err)
	}
	if _, err := service.Resolve(ctx, scope, conflictID, identityconflict.ResolveInput{
		Decision: "DISMISSED", Actor: "operator-1",
	}); !errors.Is(err, identityconflict.ErrConflict) {
		t.Fatalf("resolve again err = %v", err)
	}
	if _, err := service.Resolve(ctx, other, conflictID, identityconflict.ResolveInput{
		Decision: "DISMISSED", Actor: "operator-1",
	}); !errors.Is(err, identityconflict.ErrNotFound) {
		t.Fatalf("cross-tenant resolve err = %v", err)
	}
	openAfter, err := service.List(ctx, scope, "OPEN")
	if err != nil || len(openAfter) != 0 {
		t.Fatalf("open after resolve = %+v err=%v", openAfter, err)
	}
	confirmed, err := service.List(ctx, scope, "CONFIRMED")
	if err != nil || len(confirmed) != 1 || confirmed[0].Status != "CONFIRMED" {
		t.Fatalf("confirmed list = %+v err=%v", confirmed, err)
	}

	tx, err = pool.Begin(ctx)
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
		WHERE tenant_id = $1 AND region_id = $2 AND action = 'identity.conflict.resolve'`,
		scope.TenantID, scope.RegionID).Scan(&auditCount); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if auditCount != 1 {
		t.Fatalf("identity.conflict.resolve audit count = %d", auditCount)
	}
	// 无租户/区域上下文时 FORCE RLS 必须返回 0 行。
	rawTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin raw query: %v", err)
	}
	defer func() { _ = rawTx.Rollback(ctx) }()
	var visible int
	if err := rawTx.QueryRow(ctx, `SELECT count(*) FROM device_identity_conflict`).Scan(&visible); err != nil {
		t.Fatalf("raw conflict count: %v", err)
	}
	if visible != 0 {
		t.Fatalf("unscoped conflict rows visible = %d", visible)
	}
}
