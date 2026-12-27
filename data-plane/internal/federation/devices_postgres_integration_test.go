package federation

import (
	"context"
	"encoding/hex"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

func TestPostgresStoreDeviceDrilldownMaskingCursorAndRLS(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("federation_devices_it_%d", time.Now().UnixNano())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()

	statements := []string{
		`CREATE TABLE device (
			id UUID PRIMARY KEY,
			tenant_id UUID NOT NULL,
			region_id UUID NOT NULL,
			status VARCHAR(32) NOT NULL DEFAULT 'ACTIVE',
			device_group VARCHAR(64) NOT NULL DEFAULT 'default',
			last_seen TIMESTAMPTZ,
			hostname_cipher BYTEA,
			ip_cipher BYTEA,
			mac_cipher BYTEA,
			deleted_at TIMESTAMPTZ,
			mac_hmac BYTEA,
			hostname_hmac BYTEA,
			ip_hmac BYTEA,
			mac_hmac_previous BYTEA,
			hostname_hmac_previous BYTEA,
			ip_hmac_previous BYTEA
		)`,
		`CREATE TABLE device_identity_history (
			id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			tenant_id UUID NOT NULL,
			region_id UUID NOT NULL,
			device_id UUID NOT NULL,
			field VARCHAR(32) NOT NULL,
			value_cipher BYTEA NOT NULL,
			observed_at TIMESTAMPTZ NOT NULL
		)`,
		`CREATE TABLE compliance_result (
			result_id TEXT PRIMARY KEY,
			tenant_id UUID NOT NULL,
			region_id UUID NOT NULL,
			device_id UUID,
			device_id_hash BYTEA NOT NULL,
			device_id_hash_previous BYTEA,
			verdict TEXT NOT NULL,
			risk_level TEXT NOT NULL,
			rule_id TEXT NOT NULL,
			rule_version TEXT NOT NULL,
			matched_evidence JSONB NOT NULL,
			evaluated_at TIMESTAMPTZ NOT NULL,
			device_group VARCHAR(64) NOT NULL DEFAULT 'default'
		)`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply schema: %v", err)
		}
	}
	for _, table := range []string{"device", "device_identity_history", "compliance_result"} {
		if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE POLICY rls_federation_devices_%s ON %s USING (
			tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
			AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`, table, table)); err != nil {
			t.Fatalf("create rls policy %s: %v", table, err)
		}
		if _, err := pool.Exec(ctx, fmt.Sprintf("ALTER TABLE %s ENABLE ROW LEVEL SECURITY", table)); err != nil {
			t.Fatalf("enable rls %s: %v", table, err)
		}
		if _, err := pool.Exec(ctx, fmt.Sprintf("ALTER TABLE %s FORCE ROW LEVEL SECURITY", table)); err != nil {
			t.Fatalf("force rls %s: %v", table, err)
		}
	}
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{"federation-test": []byte("federation-test-kek-0123456789")})
	if err != nil {
		t.Fatalf("fake kms: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "federation-test", nil)
	if err != nil {
		t.Fatalf("envelope: %v", err)
	}
	encrypt := func(value string) []byte {
		data, encErr := cipher.Encrypt(ctx, value)
		if encErr != nil {
			t.Fatalf("encrypt %q: %v", value, encErr)
		}
		return data
	}
	hostA, ipA, macA, accountA := "srv-a.region.example", "10.1.2.10", "00:11:22:33:44:55", "alice"
	hostB, ipB, macB := "srv-b.region.example", "10.1.2.11", "00:11:22:33:44:66"
	hostOther, ipOther, macOther := "srv-other.region.example", "10.9.2.10", "00:99:22:33:44:55"
	hashA, _ := hex.DecodeString("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	hashB, _ := hex.DecodeString("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	hashOther, _ := hex.DecodeString("cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc")
	seeds := []string{
		fmt.Sprintf(`INSERT INTO device (id, tenant_id, region_id, device_group, last_seen, hostname_cipher, ip_cipher, mac_cipher, hostname_hmac, ip_hmac, mac_hmac) VALUES
			('11111111-1111-4111-8111-111111111111', '%[1]s', '%[2]s', 'group-a', '2026-12-22T00:00:00Z', decode('%[3]x','hex'), decode('%[4]x','hex'), decode('%[5]x','hex'), decode('%[6]x','hex'), decode('%[6]x','hex'), decode('%[6]x','hex')),
			('22222222-2222-4222-8222-222222222222', '%[1]s', '%[2]s', 'group-b', '2026-12-21T00:00:00Z', decode('%[7]x','hex'), decode('%[8]x','hex'), decode('%[9]x','hex'), decode('%[10]x','hex'), decode('%[10]x','hex'), decode('%[10]x','hex')),
			('33333333-3333-4333-8333-333333333333', '%[11]s', '%[12]s', 'group-other', '2026-12-22T00:00:00Z', decode('%[13]x','hex'), decode('%[14]x','hex'), decode('%[15]x','hex'), decode('%[16]x','hex'), decode('%[16]x','hex'), decode('%[16]x','hex'))`,
			testTenantID, testRegionID,
			encrypt(hostA), encrypt(ipA), encrypt(macA), hashA,
			encrypt(hostB), encrypt(ipB), encrypt(macB), hashB,
			otherTenant, otherRegion,
			encrypt(hostOther), encrypt(ipOther), encrypt(macOther), hashOther),
		fmt.Sprintf(`INSERT INTO device_identity_history (tenant_id, region_id, device_id, field, value_cipher, observed_at) VALUES
			('%s', '%s', '11111111-1111-4111-8111-111111111111', 'account', decode('%x','hex'), '2026-12-22T00:00:00Z')`,
			testTenantID, testRegionID, encrypt(accountA)),
		fmt.Sprintf(`INSERT INTO compliance_result
			(result_id, tenant_id, region_id, device_id_hash, verdict, risk_level, rule_id, rule_version, matched_evidence, evaluated_at, device_group)
			VALUES
			('a1', '%[1]s', '%[2]s', decode('%[3]x','hex'), 'FAIL', 'HIGH', 'R-1', 'v1', '[]'::jsonb, '2026-12-22T00:00:00Z', 'group-a'),
			('a0', '%[1]s', '%[2]s', decode('%[3]x','hex'), 'PASS', 'LOW', 'R-1', 'v1', '[]'::jsonb, '2026-12-20T00:00:00Z', 'group-a'),
			('b1', '%[1]s', '%[2]s', decode('%[4]x','hex'), 'PASS', 'LOW', 'R-2', 'v1', '[]'::jsonb, '2026-12-21T00:00:00Z', 'group-b'),
			('o1', '%[5]s', '%[6]s', decode('%[7]x','hex'), 'FAIL', 'HIGH', 'R-B', 'v1', '[]'::jsonb, '2026-12-22T00:00:00Z', 'group-other')`,
			testTenantID, testRegionID, hashA, hashB, otherTenant, otherRegion, hashOther),
	}
	for _, statement := range seeds {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed devices: %v", err)
		}
	}

	store := NewPostgresStore(pool, WithCipher(cipher))
	scopeA := Scope{TenantID: testTenantID, RegionID: testRegionID}
	first, err := store.ListDevices(ctx, scopeA, DeviceFilter{PageSize: 1})
	if err != nil {
		t.Fatalf("list devices page 1: %v", err)
	}
	if first.Total != 2 || len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatalf("unexpected page 1: %+v", first)
	}
	if first.Items[0]["deviceIdHash"] != hex.EncodeToString(hashA) {
		t.Fatalf("page 1 device = %+v", first.Items[0])
	}
	for _, key := range []string{"hostnameMasked", "ipMasked", "macMasked", "accountMasked"} {
		value, _ := first.Items[0][key].(string)
		if value == "" || value == hostA || value == ipA || value == macA || value == accountA {
			t.Fatalf("field %s not masked: %+v", key, first.Items[0])
		}
	}
	second, err := store.ListDevices(ctx, scopeA, DeviceFilter{PageSize: 1, Cursor: first.NextCursor})
	if err != nil {
		t.Fatalf("list devices page 2: %v", err)
	}
	if len(second.Items) != 1 || second.Items[0]["deviceIdHash"] != hex.EncodeToString(hashB) {
		t.Fatalf("unexpected page 2: %+v", second)
	}
	// 字段投影与游标续页：仅返回白名单字段，且不可跨越租户/区域 RLS。
	projected, err := store.ListDevices(ctx, scopeA, DeviceFilter{Fields: []string{"deviceIdHash", "latestVerdict"}, PageSize: 10})
	if err != nil {
		t.Fatalf("list projected devices: %v", err)
	}
	for _, item := range projected.Items {
		if len(item) != 2 || item["latestVerdict"] == nil {
			t.Fatalf("unexpected projected item: %+v", item)
		}
	}
	other, err := store.ListDevices(ctx, Scope{TenantID: otherTenant, RegionID: otherRegion}, DeviceFilter{PageSize: 10})
	if err != nil {
		t.Fatalf("list other tenant devices: %v", err)
	}
	if other.Total != 1 || len(other.Items) != 1 || other.Items[0]["deviceIdHash"] != hex.EncodeToString(hashOther) {
		t.Fatalf("unexpected other tenant page: %+v", other)
	}
}
