package query

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

const (
	tenantA = "11111111-1111-4111-8111-111111111111"
	tenantB = "44444444-4444-4444-8444-444444444444"
	regionA = "22222222-2222-4222-8222-222222222222"
	regionB = "55555555-5555-4555-8555-555555555555"
)

// TestPostgresStoreEnforcesTenantIsolation 需要 TEST_POSTGRES_DSN，验证查询在 RLS 下不会跨租户/区域读取。
func TestPostgresStoreEnforcesTenantIsolation(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN 未设置，跳过 PostgreSQL 集成测试")
	}

	ctx := context.Background()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	schema := fmt.Sprintf("query_it_%d", time.Now().UnixNano())
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE") }()

	for _, statement := range schemaStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply schema: %v", err)
		}
	}
	for _, statement := range seedStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed data: %v", err)
		}
	}
	for _, table := range []string{"device", "compliance_result", "action"} {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" FORCE ROW LEVEL SECURITY"); err != nil {
			t.Fatalf("force rls on %s: %v", table, err)
		}
	}

	kms, err := l3.NewLocalFakeKMS(map[string][]byte{"query-integration": []byte("query-integration-kek-0123456789abcdef")})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "query-integration", nil)
	if err != nil {
		t.Fatalf("new L3 cipher: %v", err)
	}
	store := NewPostgresStore(pool, cipher)
	pageA, err := store.ListComplianceResults(ctx, Scope{TenantID: tenantA, RegionID: regionA}, Paging{Page: 1, PageSize: 20}, ComplianceFilter{})
	if err != nil {
		t.Fatalf("list tenant A compliance results: %v", err)
	}
	if pageA.Total != 2 || len(pageA.Items) != 2 {
		t.Fatalf("tenant A page = total %d items %d, want 2/2", pageA.Total, len(pageA.Items))
	}

	pageB, err := store.ListComplianceResults(ctx, Scope{TenantID: tenantB, RegionID: regionB}, Paging{Page: 1, PageSize: 20}, ComplianceFilter{})
	if err != nil {
		t.Fatalf("list tenant B compliance results: %v", err)
	}
	if pageB.Total != 1 || len(pageB.Items) != 1 {
		t.Fatalf("tenant B page = total %d items %d, want 1/1", pageB.Total, len(pageB.Items))
	}

	paged, err := store.ListComplianceResults(ctx, Scope{TenantID: tenantA, RegionID: regionA}, Paging{Page: 2, PageSize: 1}, ComplianceFilter{})
	if err != nil {
		t.Fatalf("list paged compliance results: %v", err)
	}
	if paged.Total != 2 || len(paged.Items) != 1 {
		t.Fatalf("paged result = total %d items %d, want 2/1", paged.Total, len(paged.Items))
	}

	devices, err := store.ListDevices(ctx, Scope{TenantID: tenantA, RegionID: regionA}, Paging{Page: 1, PageSize: 20}, DeviceFilter{})
	if err != nil {
		t.Fatalf("list devices: %v", err)
	}
	if len(devices.Items) != 1 {
		t.Fatalf("devices = %d, want 1", len(devices.Items))
	}
	if devices.Items[0].HostnameMasked != maskedValue || devices.Items[0].IPMasked != maskedValue {
		t.Fatalf("device list leaked L3 fields: %+v", devices.Items[0])
	}

	actions, err := store.ListActions(ctx, Scope{TenantID: tenantA, RegionID: regionA}, Paging{Page: 1, PageSize: 20}, ActionFilter{})
	if err != nil {
		t.Fatalf("list actions: %v", err)
	}
	if len(actions.Items) != 1 {
		t.Fatalf("actions = %d, want 1", len(actions.Items))
	}
}

var schemaStatements = []string{
	`CREATE TABLE device (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		hostname_hmac BYTEA,
		mac_hmac BYTEA,
		ip_hmac BYTEA,
		hostname_cipher BYTEA,
		ip_cipher BYTEA,
		mac_cipher BYTEA,
		status TEXT NOT NULL,
		last_seen TIMESTAMPTZ,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		deleted_at TIMESTAMPTZ
	)`,
	`CREATE TABLE compliance_result (
		result_id TEXT PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		device_id UUID,
		device_id_hash BYTEA NOT NULL,
		verdict TEXT NOT NULL,
		risk_level TEXT NOT NULL,
		rule_id TEXT NOT NULL,
		rule_version TEXT NOT NULL,
		matched_evidence JSONB NOT NULL,
		evaluated_at TIMESTAMPTZ NOT NULL
	)`,
	`CREATE TABLE action (
		action_id TEXT PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		device_id_hash BYTEA NOT NULL,
		action_type TEXT NOT NULL,
		target TEXT,
		state TEXT NOT NULL,
		rule_version TEXT NOT NULL,
		command_id TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL
	)`,
	`CREATE POLICY rls_device ON device USING (
		tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
		AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	`CREATE POLICY rls_compliance_result ON compliance_result USING (
		tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
		AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	`CREATE POLICY rls_action ON action USING (
		tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
		AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	`ALTER TABLE device ENABLE ROW LEVEL SECURITY`,
	`ALTER TABLE compliance_result ENABLE ROW LEVEL SECURITY`,
	`ALTER TABLE action ENABLE ROW LEVEL SECURITY`,
}

var seedStatements = []string{
	`INSERT INTO device (id, tenant_id, region_id, hostname_hmac, status, last_seen)
	 VALUES ('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', '` + tenantA + `', '` + regionA + `', decode('abcd', 'hex'), 'ACTIVE', now())`,
	`INSERT INTO compliance_result
	 (result_id, tenant_id, region_id, device_id, device_id_hash, verdict, risk_level, rule_id, rule_version, matched_evidence, evaluated_at)
	 VALUES
	 ('r-a-1', '` + tenantA + `', '` + regionA + `', 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', decode('abcd', 'hex'),
	  'FAIL', 'HIGH', 'R-1', 'v1', '["e"]'::jsonb, now() - interval '1 hour'),
	 ('r-a-2', '` + tenantA + `', '` + regionA + `', NULL, decode('abcd', 'hex'),
	  'PASS', 'LOW', 'R-1', 'v1', '[]'::jsonb, now()),
	 ('r-b-1', '` + tenantB + `', '` + regionB + `', NULL, decode('beef', 'hex'),
	  'FAIL', 'MEDIUM', 'R-2', 'v1', '[]'::jsonb, now())`,
	`INSERT INTO action
	 (action_id, tenant_id, region_id, device_id_hash, action_type, state, rule_version, command_id, created_at, updated_at)
	 VALUES ('a-a-1', '` + tenantA + `', '` + regionA + `', decode('abcd', 'hex'),
	  'QUARANTINE', 'EFFECTIVE', 'v1', 'cmd-1', now(), now())`,
}
