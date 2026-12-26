package query

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/l3"
)

func openDeviceMergeSchema(t *testing.T) *pgxpool.Pool {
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
	schema := fmt.Sprintf("device_merge_it_%d", time.Now().UnixNano())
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
	for _, statement := range deviceMergeSchemaStatements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("apply merge schema: %v\n%s", err, statement)
		}
	}
	return pool
}

func TestDeviceMergeAndSplitPostgresLifecycle(t *testing.T) {
	pool := openDeviceMergeSchema(t)
	kms, err := l3.NewLocalFakeKMS(map[string][]byte{
		"query-integration": []byte("query-integration-kek-0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "query-integration", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	store := NewPostgresStore(pool, cipher)

	tenantA := "11111111-1111-4111-8111-111111111111"
	tenantB := "44444444-4444-4444-8444-444444444444"
	regionA := "22222222-2222-4222-8222-222222222222"
	regionB := "55555555-5555-4555-8555-555555555555"
	scopeA := Scope{TenantID: tenantA, RegionID: regionA}
	scopeB := Scope{TenantID: tenantB, RegionID: regionB}
	targetID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	sourceID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	hashA := bytes.Repeat([]byte{0x11}, 32)
	hashB := bytes.Repeat([]byte{0x22}, 32)
	hashHexA := hex.EncodeToString(hashA)
	hashHexB := hex.EncodeToString(hashB)
	now := time.Now().UTC().Add(-time.Minute)

	execScoped(t, pool, tenantA, regionA, `
		INSERT INTO device (id, tenant_id, region_id, mac_hmac, mac_cipher, status, last_seen,
			created_at, updated_at, created_by, updated_by, version)
		VALUES ($1, $2, $3, $4, NULL, 'ACTIVE', $5, $5, $5, 'seed', 'seed', 1)`,
		targetID, tenantA, regionA, hashA, now)
	execScoped(t, pool, tenantA, regionA, `
		INSERT INTO device (id, tenant_id, region_id, hostname_hmac, hostname_cipher, vendor, model,
			os_type, os_version, device_type, open_ports, status,
			last_seen, created_at, updated_at, created_by, updated_by, version)
		VALUES ($1, $2, $3, $4, NULL, 'Acme', 'Model-X', 'linux', '6.1', 'WORKSTATION', '[22,443]'::jsonb,
			'ACTIVE', $5, $5, $5, 'seed', 'seed', 1)`,
		sourceID, tenantA, regionA, hashB, now)
	execScoped(t, pool, tenantA, regionA, `
		INSERT INTO device_identity_history (tenant_id, region_id, device_id, field, value_cipher,
			value_hmac, source, weight, observed_at)
		VALUES ($1, $2, $3, 'hostname', $4, $4, 'dhcp', 0.95, $5)`,
		tenantA, regionA, sourceID, hashB, now)
	execScoped(t, pool, tenantA, regionA, `
		INSERT INTO compliance_result (result_id, tenant_id, region_id, device_id, device_id_hash,
			verdict, risk_level, rule_id, rule_version, matched_evidence, evaluated_at, cost_ms)
		VALUES ('res-src-1', $1, $2, $3, $4, 'FAIL', 'HIGH', 'R-MRG-001', '1', '[]'::jsonb, $5, 1.5),
		       ('res-trg-1', $1, $2, $6, $7, 'PASS', 'LOW', 'R-MRG-001', '1', '[]'::jsonb, $5, 0.5)`,
		tenantA, regionA, sourceID, hashB, now, targetID, hashA)

	merged, err := store.MergeDevice(context.Background(), scopeA, DeviceMergeRequest{
		TargetDeviceIDHash: hashHexA, SourceDeviceIDHash: hashHexB,
		Reason: "重复资产合并", Actor: "operator-merge",
	})
	if err != nil {
		t.Fatalf("merge device: %v", err)
	}
	if merged.MergeID == "" || merged.Status != "MERGED" || merged.MovedResultCount != 1 ||
		merged.MovedHistoryCount != 1 || merged.TargetDeviceIDHash != hashHexA ||
		merged.CreatedBy != "operator-merge" {
		t.Fatalf("unexpected merge result: %+v", merged)
	}

	devices, err := store.ListDevices(context.Background(), scopeA, Paging{Page: 1, PageSize: 20}, DeviceFilter{})
	if err != nil || devices.Total != 1 || devices.Items[0].DeviceIDHash != hashHexA {
		t.Fatalf("merged device list total=%d items=%+v err=%v", devices.Total, devices.Items, err)
	}
	var targetHostname []byte
	var targetVendor string
	if err := pool.QueryRow(context.Background(), `SELECT hostname_hmac, COALESCE(vendor, '') FROM device WHERE id = $1`,
		targetID).Scan(&targetHostname, &targetVendor); err != nil {
		t.Fatalf("read merged target: %v", err)
	}
	if !bytes.Equal(targetHostname, hashB) || targetVendor != "Acme" {
		t.Fatalf("target did not inherit source fields: hostname=%x vendor=%q", targetHostname, targetVendor)
	}
	var targetModel, targetOSType, targetOSVersion, targetDeviceType string
	var targetOpenPorts []byte
	if err := pool.QueryRow(context.Background(), `
		SELECT COALESCE(model, ''), COALESCE(os_type, ''), COALESCE(os_version, ''),
		       COALESCE(device_type, ''), COALESCE(open_ports, '[]'::jsonb)
		FROM device WHERE id = $1`, targetID).Scan(
		&targetModel, &targetOSType, &targetOSVersion, &targetDeviceType, &targetOpenPorts); err != nil {
		t.Fatalf("read merged target profile: %v", err)
	}
	if targetModel != "Model-X" || targetOSType != "linux" || targetOSVersion != "6.1" ||
		targetDeviceType != "WORKSTATION" || string(targetOpenPorts) != "[22, 443]" {
		t.Fatalf("target profile not inherited: model=%q os=%q/%q type=%q ports=%s",
			targetModel, targetOSType, targetOSVersion, targetDeviceType, targetOpenPorts)
	}
	if devices.Items[0].Vendor != "Acme" || devices.Items[0].Model != "Model-X" ||
		devices.Items[0].OSType != "linux" || len(devices.Items[0].OpenPorts) != 2 ||
		devices.Items[0].OpenPorts[0] != 22 || devices.Items[0].OpenPorts[1] != 443 {
		t.Fatalf("device list profile=%+v", devices.Items[0])
	}
	var sourceDeleted, sourceMergedInto bool
	if err := pool.QueryRow(context.Background(), `
		SELECT deleted_at IS NOT NULL, merged_into = $2::uuid FROM device WHERE id = $1`,
		sourceID, targetID).Scan(&sourceDeleted, &sourceMergedInto); err != nil {
		t.Fatalf("read merged source: %v", err)
	}
	if !sourceDeleted || !sourceMergedInto {
		t.Fatalf("source must be soft-deleted and linked to target: deleted=%t merged=%t",
			sourceDeleted, sourceMergedInto)
	}

	history, err := store.ListDeviceMerges(context.Background(), scopeA, hashHexA)
	if err != nil || len(history) != 1 || history[0].MergeID != merged.MergeID ||
		history[0].SourceDeviceIDHash != hashHexB || history[0].Status != "MERGED" {
		t.Fatalf("unexpected merge history: %+v err=%v", history, err)
	}

	// 目标设备检测结果查询通过别名映射同时包含被合并来源的历史结果。
	results, err := store.ListComplianceResults(context.Background(), scopeA,
		Paging{Page: 1, PageSize: 20}, ComplianceFilter{DeviceIDHash: hashHexA})
	if err != nil || results.Total != 2 {
		t.Fatalf("merged device results total=%d items=%+v err=%v", results.Total, results.Items, err)
	}

	// 重复合并、同设备合并与跨租户操作均被拒绝。
	if _, err := store.MergeDevice(context.Background(), scopeA, DeviceMergeRequest{
		TargetDeviceIDHash: hashHexA, SourceDeviceIDHash: hashHexB, Actor: "operator-merge",
	}); err == nil || !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrMergeConflict) {
		t.Fatalf("repeat merge error=%v", err)
	}
	if _, err := store.MergeDevice(context.Background(), scopeA, DeviceMergeRequest{
		TargetDeviceIDHash: hashHexA, SourceDeviceIDHash: hashHexA, Actor: "operator-merge",
	}); err == nil || !errors.Is(err, ErrMergeInvalid) {
		t.Fatalf("same device merge error=%v", err)
	}
	if _, err := store.MergeDevice(context.Background(), scopeB, DeviceMergeRequest{
		TargetDeviceIDHash: hashHexA, SourceDeviceIDHash: hashHexB, Actor: "other-tenant",
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant merge error=%v", err)
	}
	if items, err := store.ListDeviceMerges(context.Background(), scopeB, hashHexA); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant merge history items=%+v err=%v", items, err)
	}

	split, err := store.SplitDevice(context.Background(), scopeA, DeviceMergeRequest{
		TargetDeviceIDHash: hashHexA, MergeID: merged.MergeID, Reason: "误合并恢复", Actor: "admin-split",
	})
	if err != nil {
		t.Fatalf("split device: %v", err)
	}
	if split.Status != "SPLIT" || split.SplitBy != "admin-split" || split.SplitAt == nil ||
		split.MovedResultCount != 1 {
		t.Fatalf("unexpected split result: %+v", split)
	}
	devices, err = store.ListDevices(context.Background(), scopeA, Paging{Page: 1, PageSize: 20}, DeviceFilter{})
	if err != nil || devices.Total != 2 {
		t.Fatalf("after split device list total=%d err=%v", devices.Total, err)
	}
	if err := pool.QueryRow(context.Background(), `
		SELECT hostname_hmac, vendor FROM device WHERE id = $1 AND deleted_at IS NULL`,
		sourceID).Scan(&targetHostname, &targetVendor); err != nil {
		t.Fatalf("read restored source: %v", err)
	}
	if !bytes.Equal(targetHostname, hashB) || targetVendor != "Acme" {
		t.Fatalf("restored source identity mismatch: hostname=%x vendor=%q", targetHostname, targetVendor)
	}
	var targetHostnameAfter []byte
	if err := pool.QueryRow(context.Background(), `SELECT hostname_hmac FROM device WHERE id = $1`, targetID).
		Scan(&targetHostnameAfter); err != nil {
		t.Fatalf("read split target hostname: %v", err)
	}
	if len(targetHostnameAfter) != 0 {
		t.Fatalf("target inherited hostname must be cleared on split, got %x", targetHostnameAfter)
	}
	var movedDevice, targetResultDevice string
	if err := pool.QueryRow(context.Background(), `SELECT device_id::text FROM compliance_result WHERE result_id = 'res-src-1'`).
		Scan(&movedDevice); err != nil {
		t.Fatalf("read moved result: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT device_id::text FROM compliance_result WHERE result_id = 'res-trg-1'`).
		Scan(&targetResultDevice); err != nil {
		t.Fatalf("read target result: %v", err)
	}
	if movedDevice != sourceID || targetResultDevice != targetID {
		t.Fatalf("results not restored: src=%s target=%s", movedDevice, targetResultDevice)
	}
	var historyDevice string
	if err := pool.QueryRow(context.Background(), `
		SELECT device_id::text FROM device_identity_history WHERE field = 'hostname'`).
		Scan(&historyDevice); err != nil {
		t.Fatalf("read restored history: %v", err)
	}
	if historyDevice != sourceID {
		t.Fatalf("identity history not restored: %s", historyDevice)
	}
	history, err = store.ListDeviceMerges(context.Background(), scopeA, hashHexA)
	if err != nil || len(history) != 1 || history[0].Status != "SPLIT" || history[0].SplitBy != "admin-split" {
		t.Fatalf("split history=%+v err=%v", history, err)
	}
	if _, err := store.SplitDevice(context.Background(), scopeA, DeviceMergeRequest{
		TargetDeviceIDHash: hashHexA, MergeID: merged.MergeID, Actor: "admin-split",
	}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("repeat split error=%v", err)
	}
}

var deviceMergeSchemaStatements = []string{
	`CREATE TABLE device (
		id UUID PRIMARY KEY,
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		mac_cipher BYTEA,
		mac_hmac BYTEA,
		mac_hmac_previous BYTEA,
		ip_cipher BYTEA,
		ip_hmac BYTEA,
		ip_hmac_previous BYTEA,
		hostname_cipher BYTEA,
		hostname_hmac BYTEA,
		hostname_hmac_previous BYTEA,
		vendor VARCHAR(128),
		model VARCHAR(128),
		os_type VARCHAR(64),
		os_version VARCHAR(64),
		device_type VARCHAR(32),
		open_ports JSONB,
		device_group VARCHAR(64) NOT NULL DEFAULT 'default',
		confidence NUMERIC(5,4) NOT NULL DEFAULT 0,
		status VARCHAR(32) NOT NULL DEFAULT 'UNKNOWN',
		first_seen TIMESTAMPTZ,
		last_seen TIMESTAMPTZ,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		created_by VARCHAR(128) NOT NULL DEFAULT 'system',
		updated_by VARCHAR(128) NOT NULL DEFAULT 'system',
		deleted_at TIMESTAMPTZ,
		version INTEGER NOT NULL DEFAULT 1,
		merged_into UUID,
		merged_at TIMESTAMPTZ
	)`,
	`CREATE TABLE device_identity_history (
		id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		device_id UUID NOT NULL REFERENCES device (id),
		field VARCHAR(32) NOT NULL,
		value_cipher BYTEA NOT NULL,
		value_hmac BYTEA NOT NULL,
		source VARCHAR(64) NOT NULL,
		weight NUMERIC(5,4) NOT NULL DEFAULT 1,
		observed_at TIMESTAMPTZ NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		created_by VARCHAR(128) NOT NULL DEFAULT 'system'
	)`,
	`CREATE UNIQUE INDEX uk_device_identity_history_observed
		ON device_identity_history (tenant_id, region_id, device_id, field, value_hmac, observed_at)`,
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
	`CREATE TABLE device_merge_history (
		merge_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		tenant_id UUID NOT NULL,
		region_id UUID NOT NULL,
		target_device_id UUID NOT NULL REFERENCES device (id),
		source_device_id UUID NOT NULL,
		target_hash BYTEA NOT NULL,
		source_hash BYTEA NOT NULL,
		status VARCHAR(16) NOT NULL DEFAULT 'MERGED',
		reason VARCHAR(512) NOT NULL DEFAULT '',
		source_snapshot JSONB NOT NULL,
		inherited_fields JSONB NOT NULL DEFAULT '[]'::jsonb,
		moved_history_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
		moved_result_ids JSONB NOT NULL DEFAULT '[]'::jsonb,
		moved_history_count INTEGER NOT NULL DEFAULT 0,
		moved_result_count INTEGER NOT NULL DEFAULT 0,
		created_by VARCHAR(128) NOT NULL,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
		split_by VARCHAR(128),
		split_reason VARCHAR(512),
		split_at TIMESTAMPTZ
	)`,
}
