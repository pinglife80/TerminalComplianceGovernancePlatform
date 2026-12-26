package query

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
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
	for _, item := range pageA.Items {
		if item.ResultID == "r-a-1" && item.RiskScore != 6.5 {
			t.Fatalf("r-a-1 riskScore = %v, want 6.5", item.RiskScore)
		}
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

func TestPostgresOperationalQueriesAndAuditVerification(t *testing.T) {
	pool, cipher := openQueryIntegrationSchema(t)
	ctx := context.Background()
	store := NewPostgresStore(pool, cipher)
	scopeA := Scope{TenantID: tenantA, RegionID: regionA}
	scopeB := Scope{TenantID: tenantB, RegionID: regionB}

	for _, statement := range seedStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("seed data: %v", err)
		}
	}
	deviceHash := strings.Repeat("ab", 32)
	execScoped(t, pool, tenantA, regionA, `UPDATE device SET hostname_cipher = $1, ip_cipher = $2, mac_cipher = $3,
		hostname_hmac = decode($4, 'hex'), ip_hmac = decode($4, 'hex')
		WHERE id = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'`,
		mustEncrypt(t, cipher, "finance-ws-014-01"), mustEncrypt(t, cipher, "192.0.2.23"),
		mustEncrypt(t, cipher, "00:00:5e:00:53:01"), deviceHash)
	execScoped(t, pool, tenantA, regionA, `INSERT INTO action
		(action_id, tenant_id, region_id, device_id_hash, action_type, state, rule_version, command_id, created_at, updated_at)
		VALUES ('a-a-2', $1, $2, decode($3, 'hex'), 'BLOCK', 'EFFECTIVE', 'v1', 'cmd-device', now(), now())`,
		tenantA, regionA, deviceHash)
	execScoped(t, pool, tenantA, regionA, `INSERT INTO event_record
		(event_id, tenant_id, region_id, event_type, source_id, device_id_hash, event_time, ingest_time, trace_id, payload_hash)
		VALUES ('evt-a-1', $1, $2, 'usb.insert', 'syslog-e2e', decode('abcd', 'hex'), now(), now(), 'trace-evt-1', decode($3, 'hex')),
		       ('evt-a-2', $1, $2, 'usb.insert', 'http-pull', decode('abcd', 'hex'), now(), now(), NULL, decode($3, 'hex'))`,
		tenantA, regionA, deviceHash)
	execScoped(t, pool, tenantB, regionB, `INSERT INTO event_record
		(event_id, tenant_id, region_id, event_type, source_id, device_id_hash, event_time, ingest_time, payload_hash)
		VALUES ('evt-b-1', $1, $2, 'usb.insert', 'syslog-e2e', decode('beef', 'hex'), now(), now(), decode($3, 'hex'))`,
		tenantB, regionB, deviceHash)

	events, err := store.ListEvents(ctx, scopeA, Paging{Page: 1, PageSize: 10}, "evt-a-1")
	if err != nil || events.Total != 1 || len(events.Items) != 1 || events.Items[0].TraceID != "trace-evt-1" {
		t.Fatalf("filtered events=%+v err=%v", events, err)
	}
	eventsPage, err := store.ListEvents(ctx, scopeA, Paging{Page: 2, PageSize: 1}, "")
	if err != nil || eventsPage.Total != 2 || len(eventsPage.Items) != 1 {
		t.Fatalf("paged events=%+v err=%v", eventsPage, err)
	}
	eventsB, err := store.ListEvents(ctx, scopeB, Paging{Page: 1, PageSize: 10}, "")
	if err != nil || eventsB.Total != 1 || eventsB.Items[0].EventID != "evt-b-1" {
		t.Fatalf("tenant B events=%+v err=%v", eventsB, err)
	}

	firstAt := time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC)
	secondAt := firstAt.Add(time.Minute)
	first := auditChainRecord{
		TenantID: tenantA, RegionID: regionA, ChainScope: "region:" + regionA, Sequence: 1,
		Actor: "result-consumer", Action: "command.completed", Resource: "cmd-1",
		BeforeState: []byte(`{"command_id":"cmd-1","state":"PENDING"}`),
		AfterState:  []byte(`{"command_id":"cmd-1","state":"SUCCEEDED"}`),
		Result:      "SUCCESS", TraceID: "trace-1", PreviousHash: make([]byte, 32), OccurredAt: firstAt,
	}
	first.Hash, err = auditRecordHash(first)
	if err != nil {
		t.Fatalf("hash first audit: %v", err)
	}
	second := auditChainRecord{
		TenantID: tenantA, RegionID: regionA, ChainScope: "region:" + regionA, Sequence: 2,
		Actor: "operator", Action: "command.completed", Resource: "cmd-device",
		BeforeState: []byte(`{"command_id":"cmd-device","state":"PENDING"}`),
		AfterState:  []byte(`{"command_id":"cmd-device","state":"FAILED"}`),
		Result:      "FAILURE", TraceID: "trace-2", PreviousHash: first.Hash, OccurredAt: secondAt,
	}
	second.Hash, err = auditRecordHash(second)
	if err != nil {
		t.Fatalf("hash second audit: %v", err)
	}
	insertAuditChainRecord(t, pool, "11111111-1111-4111-8111-000000000001", first)
	insertAuditChainRecord(t, pool, "11111111-1111-4111-8111-000000000002", second)
	other := auditChainRecord{
		TenantID: tenantB, RegionID: regionB, ChainScope: "region:" + regionB, Sequence: 1,
		Actor: "result-consumer", Action: "command.completed", Resource: "cmd-1",
		BeforeState: []byte(`{}`), AfterState: []byte(`{}`), Result: "SUCCESS", PreviousHash: make([]byte, 32), OccurredAt: firstAt,
	}
	other.Hash, _ = auditRecordHash(other)
	insertAuditChainRecord(t, pool, "11111111-1111-4111-8111-000000000003", other)
	for _, table := range []string{"device", "compliance_result", "action", "event_record", "audit_record"} {
		if _, err := pool.Exec(ctx, "ALTER TABLE "+table+" FORCE ROW LEVEL SECURITY"); err != nil {
			t.Fatalf("force rls on %s: %v", table, err)
		}
	}

	verification, err := store.VerifyAuditChain(ctx, scopeA)
	if err != nil || !verification.Valid || verification.Length != 2 || verification.RootHash != hex.EncodeToString(second.Hash) {
		t.Fatalf("verification=%+v err=%v", verification, err)
	}
	verificationB, err := store.VerifyAuditChain(ctx, scopeB)
	if err != nil || !verificationB.Valid || verificationB.Length != 1 {
		t.Fatalf("tenant B verification=%+v err=%v", verificationB, err)
	}

	byResource, err := store.ListAuditRecords(ctx, scopeA, Paging{Page: 1, PageSize: 10}, AuditFilter{Resource: "cmd-1"})
	if err != nil || byResource.Total != 1 || byResource.Items[0].Action != "command.completed" ||
		byResource.Items[0].ID != "11111111-1111-4111-8111-000000000001" {
		t.Fatalf("audit by resource=%+v err=%v", byResource, err)
	}
	byTrace, err := store.ListAuditRecords(ctx, scopeA, Paging{Page: 1, PageSize: 10}, AuditFilter{TraceID: "trace-2", Actor: "operator", Action: "command.completed"})
	if err != nil || byTrace.Total != 1 || byTrace.Items[0].Resource != "cmd-device" {
		t.Fatalf("audit by trace=%+v err=%v", byTrace, err)
	}
	byDevice, err := store.ListAuditRecords(ctx, scopeA, Paging{Page: 1, PageSize: 10}, AuditFilter{DeviceIDHash: deviceHash})
	if err != nil || byDevice.Total != 1 || byDevice.Items[0].Resource != "cmd-device" {
		t.Fatalf("audit by device=%+v err=%v", byDevice, err)
	}
	byTime, err := store.ListAuditRecords(ctx, scopeA, Paging{Page: 1, PageSize: 1}, AuditFilter{From: &firstAt, To: &secondAt})
	if err != nil || byTime.Total != 2 || len(byTime.Items) != 1 || byTime.Items[0].Sequence != 2 {
		t.Fatalf("audit by time=%+v err=%v", byTime, err)
	}
	if _, err := store.ListAuditRecords(ctx, scopeA, Paging{Page: 0, PageSize: 10}, AuditFilter{}); !errors.Is(err, ErrInvalidPaging) {
		t.Fatalf("invalid audit paging err=%v", err)
	}

	execScoped(t, pool, tenantA, regionA, `UPDATE audit_record SET after_state = '{"command_id":"cmd-1","state":"TAMPERED"}'::jsonb
		WHERE id = '11111111-1111-4111-8111-000000000001'`)
	tampered, err := store.VerifyAuditChain(ctx, scopeA)
	if err != nil || tampered.Valid || len(tampered.Problems) == 0 {
		t.Fatalf("tampered verification=%+v err=%v", tampered, err)
	}
	execScoped(t, pool, tenantA, regionA, `UPDATE audit_record SET after_state = '{"command_id":"cmd-1","state":"SUCCEEDED"}'::jsonb
		WHERE id = '11111111-1111-4111-8111-000000000001'`)

	sensitive, err := store.DeviceSensitive(ctx, scopeA, deviceHash)
	if err != nil || sensitive.Hostname != "finance-ws-014-01" || sensitive.IP != "192.0.2.23" || sensitive.MAC != "00:00:5e:00:53:01" {
		t.Fatalf("sensitive=%+v err=%v", sensitive, err)
	}
	if _, err := store.DeviceSensitive(ctx, scopeB, "abcd"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant sensitive err=%v", err)
	}

	devices, err := store.ListDevices(ctx, scopeA, Paging{Page: 1, PageSize: 10}, DeviceFilter{Status: "ONLINE", Keyword: "abab"})
	if err != nil || devices.Total != 1 || devices.Items[0].HostnameMasked != l3.MaskHostname("finance-ws-014-01") {
		t.Fatalf("filtered devices=%+v err=%v", devices, err)
	}
	if _, err := store.ListDevices(ctx, scopeA, Paging{Page: 1, PageSize: 10}, DeviceFilter{Status: "SLEEPING"}); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("invalid device status err=%v", err)
	}

	start := time.Now().Add(-2 * time.Hour)
	end := time.Now().Add(time.Hour)
	results, err := store.ListComplianceResults(ctx, scopeA, Paging{Page: 1, PageSize: 10}, ComplianceFilter{
		Verdict: "FAIL", RiskLevel: "HIGH", DeviceIDHash: "abcd", RuleID: "R-1", StartTime: &start, EndTime: &end,
	})
	if err != nil || results.Total != 1 || results.Items[0].ResultID != "r-a-1" || len(results.Items[0].MatchedEvidence) != 1 {
		t.Fatalf("filtered results=%+v err=%v", results, err)
	}
	detail, err := store.GetComplianceResult(ctx, scopeA, "r-a-2")
	if err != nil || detail.Verdict != "PASS" {
		t.Fatalf("result detail=%+v err=%v", detail, err)
	}
	if _, err := store.GetComplianceResult(ctx, scopeA, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing result err=%v", err)
	}
	actions, err := store.ListActions(ctx, scopeA, Paging{Page: 1, PageSize: 10}, ActionFilter{State: "EFFECTIVE"})
	if err != nil || actions.Total != 2 {
		t.Fatalf("filtered actions=%+v err=%v", actions, err)
	}
	if _, err := store.ListActions(ctx, scopeA, Paging{Page: 1, PageSize: 10}, ActionFilter{State: "BROKEN"}); !errors.Is(err, ErrInvalidFilter) {
		t.Fatalf("invalid action state err=%v", err)
	}
}

func TestPostgresStoreDualReadsPreviousHMACIndexes(t *testing.T) {
	pool, cipher := openQueryIntegrationSchema(t)
	ctx := context.Background()
	store := NewPostgresStore(pool, cipher)
	scope := Scope{TenantID: tenantA, RegionID: regionA}
	activeHash := strings.Repeat("11", 32)
	previousHash := strings.Repeat("22", 32)
	deviceID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	execScoped(t, pool, tenantA, regionA, `INSERT INTO device
		(id, tenant_id, region_id, mac_cipher, mac_hmac, mac_hmac_previous,
		 ip_cipher, ip_hmac, hostname_cipher, hostname_hmac, status, last_seen)
		VALUES ($1::uuid, $2, $3, $4, decode($5, 'hex'), decode($6, 'hex'),
		  $7, decode($5, 'hex'), $8, decode($5, 'hex'), 'ACTIVE', now())`,
		deviceID, tenantA, regionA, mustEncrypt(t, cipher, "00:00:5e:00:53:01"),
		activeHash, previousHash, mustEncrypt(t, cipher, "192.0.2.23"),
		mustEncrypt(t, cipher, "finance-ws-014-01"))
	execScoped(t, pool, tenantA, regionA, `INSERT INTO compliance_result
		(result_id, tenant_id, region_id, device_id, device_id_hash, device_id_hash_previous,
		 verdict, risk_level, rule_id, rule_version, matched_evidence, evaluated_at)
		VALUES ('r-dual-1', $1, $2, $3::uuid, decode($4, 'hex'), decode($5, 'hex'),
		 'FAIL', 'HIGH', 'R-1', 'v1', '[]'::jsonb, now())`,
		tenantA, regionA, deviceID, activeHash, previousHash)
	execScoped(t, pool, tenantA, regionA, `INSERT INTO action
		(action_id, tenant_id, region_id, device_id_hash, device_id_hash_previous,
		 action_type, state, rule_version, command_id, created_at, updated_at)
		VALUES ('a-dual-1', $1, $2, decode($3, 'hex'), decode($4, 'hex'),
		 'BLOCK', 'EFFECTIVE', 'v1', 'cmd-dual-1', now(), now())`,
		tenantA, regionA, activeHash, previousHash)

	results, err := store.ListComplianceResults(ctx, scope, Paging{Page: 1, PageSize: 10},
		ComplianceFilter{DeviceIDHash: previousHash})
	if err != nil || results.Total != 1 || results.Items[0].ResultID != "r-dual-1" {
		t.Fatalf("previous device hash filter results=%+v err=%v", results, err)
	}
	sensitive, err := store.DeviceSensitive(ctx, scope, previousHash)
	if err != nil || sensitive.MAC != "00:00:5e:00:53:01" || sensitive.Hostname != "finance-ws-014-01" {
		t.Fatalf("DeviceSensitive previous hash=%+v err=%v", sensitive, err)
	}
	devices, err := store.ListDevices(ctx, scope, Paging{Page: 1, PageSize: 10}, DeviceFilter{})
	if err != nil || devices.Total != 1 || devices.Items[0].RiskLevel != "HIGH" {
		t.Fatalf("ListDevices dual-read latest result=%+v err=%v", devices, err)
	}
}

func openQueryIntegrationSchema(t *testing.T) (*pgxpool.Pool, *l3.EnvelopeService) {
	t.Helper()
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
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	})
	for _, statement := range schemaStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply schema: %v", err)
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
	return pool, cipher
}

func execScoped(t *testing.T, pool *pgxpool.Pool, tenantID, regionID, query string, args ...any) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin scoped tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set scope: %v", err)
	}
	if _, err := tx.Exec(ctx, query, args...); err != nil {
		t.Fatalf("exec scoped sql: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit scoped tx: %v", err)
	}
}

func mustEncrypt(t *testing.T, cipher *l3.EnvelopeService, value string) []byte {
	t.Helper()
	result, err := cipher.Encrypt(context.Background(), value)
	if err != nil {
		t.Fatalf("encrypt %q: %v", value, err)
	}
	return result
}

func insertAuditChainRecord(t *testing.T, pool *pgxpool.Pool, id string, record auditChainRecord) {
	t.Helper()
	execScoped(t, pool, record.TenantID, record.RegionID, `INSERT INTO audit_record
		(id, tenant_id, region_id, chain_scope, seq_no, actor, action, resource,
		 before_state, after_state, result, trace_id, prev_hash, hash, occurred_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9::text::jsonb, $10::text::jsonb,
			$11, NULLIF($12, ''), $13, $14, $15)`,
		id, record.TenantID, record.RegionID, record.ChainScope, record.Sequence,
		record.Actor, record.Action, record.Resource, string(record.BeforeState), string(record.AfterState),
		record.Result, record.TraceID, record.PreviousHash, record.Hash, record.OccurredAt)
}

var schemaStatements = []string{
	`CREATE TABLE device (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		hostname_hmac BYTEA,
		mac_hmac BYTEA,
		ip_hmac BYTEA,
		hostname_hmac_previous BYTEA,
		mac_hmac_previous BYTEA,
		ip_hmac_previous BYTEA,
		hostname_cipher BYTEA,
		ip_cipher BYTEA,
		mac_cipher BYTEA,
		vendor VARCHAR(128),
		model VARCHAR(128),
		os_type VARCHAR(64),
		os_version VARCHAR(64),
		device_type VARCHAR(32),
		open_ports JSONB,
		device_group VARCHAR(64) NOT NULL DEFAULT 'default',
		status TEXT NOT NULL,
		last_seen TIMESTAMPTZ,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		deleted_at TIMESTAMPTZ
	)`,
	`CREATE TABLE device_merge_history (
		merge_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		source_hash BYTEA NOT NULL,
		target_hash BYTEA NOT NULL,
		status VARCHAR(16) NOT NULL DEFAULT 'MERGED'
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
		risk_score DOUBLE PRECISION NOT NULL DEFAULT 0,
		risk_contribution DOUBLE PRECISION NOT NULL DEFAULT 0,
		rule_id TEXT NOT NULL,
		rule_version TEXT NOT NULL,
		matched_evidence JSONB NOT NULL,
		evaluated_at TIMESTAMPTZ NOT NULL,
		cost_ms DOUBLE PRECISION,
		false_positive BOOLEAN NOT NULL DEFAULT false,
		false_positive_marked_at TIMESTAMPTZ,
		false_positive_marked_by TEXT,
		false_positive_reason TEXT,
		false_positive_category TEXT,
		false_positive_review_id TEXT,
		device_group VARCHAR(64) NOT NULL DEFAULT 'default'
	)`,
	`CREATE TABLE action (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		action_id TEXT NOT NULL,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		device_id_hash BYTEA NOT NULL,
		device_id_hash_previous BYTEA,
		action_type TEXT NOT NULL,
		target TEXT,
		state TEXT NOT NULL,
		rule_version TEXT NOT NULL,
		command_id TEXT NOT NULL,
		created_at TIMESTAMPTZ NOT NULL,
		updated_at TIMESTAMPTZ NOT NULL,
		require_approval BOOLEAN NOT NULL DEFAULT false,
		approval_state TEXT NOT NULL DEFAULT 'NOT_REQUIRED',
		required_approvals SMALLINT NOT NULL DEFAULT 1,
		approval_expires_at TIMESTAMPTZ,
		approved_by TEXT,
		approved_at TIMESTAMPTZ,
		approval_note TEXT,
		effective_from TIMESTAMPTZ,
		effective_until TIMESTAMPTZ,
		expired_at TIMESTAMPTZ,
		device_group VARCHAR(64) NOT NULL DEFAULT 'default'
	)`,
	`CREATE TABLE action_approval (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		action_id UUID NOT NULL,
		approver TEXT NOT NULL,
		decision TEXT NOT NULL,
		note TEXT NOT NULL,
		change_ticket TEXT,
		single_operator BOOLEAN NOT NULL DEFAULT false,
		decided_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		created_at TIMESTAMPTZ NOT NULL DEFAULT now()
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
	`CREATE TABLE event_record (
		event_id TEXT PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		event_type TEXT NOT NULL,
		source_id TEXT NOT NULL,
		device_id_hash BYTEA,
		event_time TIMESTAMPTZ NOT NULL,
		ingest_time TIMESTAMPTZ NOT NULL,
		trace_id VARCHAR(64),
		payload_hash BYTEA
	)`,
	`CREATE TABLE audit_record (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		chain_scope VARCHAR(64) NOT NULL,
		seq_no BIGINT NOT NULL,
		actor VARCHAR(128) NOT NULL,
		action VARCHAR(64) NOT NULL,
		resource VARCHAR(256) NOT NULL,
		before_state JSONB,
		after_state JSONB,
		result VARCHAR(32) NOT NULL,
		trace_id VARCHAR(64),
		prev_hash BYTEA NOT NULL,
		hash BYTEA NOT NULL,
		occurred_at TIMESTAMPTZ NOT NULL
	)`,
	`CREATE POLICY rls_event_record ON event_record USING (
		tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
		AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	`CREATE POLICY rls_audit_record ON audit_record USING (
		tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
		AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	`ALTER TABLE device ENABLE ROW LEVEL SECURITY`,
	`ALTER TABLE compliance_result ENABLE ROW LEVEL SECURITY`,
	`ALTER TABLE action ENABLE ROW LEVEL SECURITY`,
	`ALTER TABLE event_record ENABLE ROW LEVEL SECURITY`,
	`ALTER TABLE audit_record ENABLE ROW LEVEL SECURITY`,
}

var seedStatements = []string{
	`INSERT INTO device (id, tenant_id, region_id, hostname_hmac, status, last_seen)
	 VALUES ('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', '` + tenantA + `', '` + regionA + `', decode('abcd', 'hex'), 'ACTIVE', now())`,
	`INSERT INTO compliance_result
	 (result_id, tenant_id, region_id, device_id, device_id_hash, verdict, risk_level, risk_score, rule_id, rule_version, matched_evidence, evaluated_at)
	 VALUES
	 ('r-a-1', '` + tenantA + `', '` + regionA + `', 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', decode('abcd', 'hex'),
	  'FAIL', 'HIGH', 6.5, 'R-1', 'v1', '["e"]'::jsonb, now() - interval '1 hour'),
	 ('r-a-2', '` + tenantA + `', '` + regionA + `', NULL, decode('abcd', 'hex'),
	  'PASS', 'LOW', 0, 'R-1', 'v1', '[]'::jsonb, now()),
	 ('r-b-1', '` + tenantB + `', '` + regionB + `', NULL, decode('beef', 'hex'),
	  'FAIL', 'MEDIUM', 2, 'R-2', 'v1', '[]'::jsonb, now())`,
	`INSERT INTO action
	 (action_id, tenant_id, region_id, device_id_hash, action_type, state, rule_version, command_id, created_at, updated_at)
	 VALUES ('a-a-1', '` + tenantA + `', '` + regionA + `', decode('abcd', 'hex'),
	  'QUARANTINE', 'EFFECTIVE', 'v1', 'cmd-1', now(), now())`,
}
