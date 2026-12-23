package hmacrebuild

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/l3"
)

func TestRunRequiresRotationWindow(t *testing.T) {
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{"region-kek": []byte("region-kek-0123456789abcdef012345")},
		map[string][]byte{"master": []byte("tenant-master-0123456789abcdef0123")},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "region-kek", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	source, err := l3.NewKMSHMACSaltSource(kms, map[string]string{"tenant-a": "master"})
	if err != nil {
		t.Fatalf("new salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte("identity-pepper-0123456789abcdef"), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	_, err = Run(t.Context(), &pgxpool.Pool{}, cipher, deriver, "tenant-a", "region-1", Options{})
	if !errors.Is(err, ErrRotationInactive) {
		t.Fatalf("inactive rotation error = %v, want ErrRotationInactive", err)
	}
}

type rebuildFixture struct {
	adminPool *pgxpool.Pool
	schema    string
	pool      *pgxpool.Pool
}

func setupRebuildSchema(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}
	t.Cleanup(admin.Close)
	schema := fmt.Sprintf("hmac_rebuild_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = admin.Exec(cleanupCtx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE")
	})

	migrationConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	if migrationConfig.ConnConfig.RuntimeParams == nil {
		migrationConfig.ConnConfig.RuntimeParams = make(map[string]string)
	}
	migrationConfig.ConnConfig.RuntimeParams["search_path"] = schema
	migrationConfig.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	migrationPool, err := pgxpool.NewWithConfig(ctx, migrationConfig)
	if err != nil {
		t.Fatalf("open migration pool: %v", err)
	}
	t.Cleanup(migrationPool.Close)
	files, err := filepath.Glob(filepath.Join("..", "..", "migrations", "V*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("glob migrations: files=%d err=%v", len(files), err)
	}
	sort.Slice(files, func(i, j int) bool {
		var left, right int
		_, _ = fmt.Sscanf(filepath.Base(files[i]), "V%d__", &left)
		_, _ = fmt.Sscanf(filepath.Base(files[j]), "V%d__", &right)
		return left < right
	})
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read migration %s: %v", file, err)
		}
		if _, err := migrationPool.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("apply migration %s: %v", filepath.Base(file), err)
		}
	}

	runtimeConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("parse runtime dsn: %v", err)
	}
	if runtimeConfig.ConnConfig.RuntimeParams == nil {
		runtimeConfig.ConnConfig.RuntimeParams = make(map[string]string)
	}
	runtimeConfig.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, runtimeConfig)
	if err != nil {
		t.Fatalf("open runtime pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func newRotationFixture(t *testing.T) (*pgxpool.Pool, *l3.EnvelopeService, *identity.Deriver,
	string, string) {
	t.Helper()
	pool := setupRebuildSchema(t)
	tenantID := "11111111-1111-4111-8111-111111111111"
	regionID := "22222222-2222-4222-8222-222222222222"
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(
		map[string][]byte{"region-kek": []byte("region-kek-0123456789abcdef012345")},
		map[string][]byte{"master": []byte("tenant-master-old-0123456789abcdef")},
	)
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	if _, err := kms.RotateHMACKey("master", []byte("tenant-master-new-0123456789abcdef")); err != nil {
		t.Fatalf("rotate hmac key: %v", err)
	}
	source, err := l3.NewRotatingKMSHMACSaltSource(kms, map[string]l3.TenantSaltConfig{
		tenantID: {ActiveKeyID: "master", PreviousVersion: "1"},
	})
	if err != nil {
		t.Fatalf("new rotating salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte("identity-pepper-0123456789abcdef"), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	if err := deriver.Prepare(t.Context(), tenantID, regionID); err != nil {
		t.Fatalf("prepare rotation deriver: %v", err)
	}
	cipher, err := l3.NewEnvelopeService(kms, "region-kek", nil)
	if err != nil {
		t.Fatalf("new cipher: %v", err)
	}
	return pool, cipher, deriver, tenantID, regionID
}

func mustPair(t *testing.T, deriver *identity.Deriver, tenantID, regionID, field, value string) identity.IndexPair {
	t.Helper()
	pair, err := deriver.IndexPairContext(t.Context(), tenantID, regionID, field, value)
	if err != nil {
		t.Fatalf("index pair %s: %v", field, err)
	}
	if len(pair.Active) != 32 || len(pair.Previous) != 32 {
		t.Fatalf("index pair %s active=%d previous=%d", field, len(pair.Active), len(pair.Previous))
	}
	return pair
}

func mustEncrypt(t *testing.T, cipher *l3.EnvelopeService, value string) []byte {
	t.Helper()
	data, err := cipher.Encrypt(t.Context(), value)
	if err != nil {
		t.Fatalf("encrypt %s: %v", value, err)
	}
	return data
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

func readScopedHashes(t *testing.T, pool *pgxpool.Pool, tenantID, regionID, query string, args ...any) ([]byte, []byte) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin scoped read: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
		t.Fatalf("set read scope: %v", err)
	}
	var active, previous []byte
	if err := tx.QueryRow(ctx, query, args...).Scan(&active, &previous); err != nil {
		t.Fatalf("read scoped hashes: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit scoped read: %v", err)
	}
	return active, previous
}

func TestRunRebuildsHMACIndexesAndIsIdempotent(t *testing.T) {
	pool, cipher, deriver, tenantID, regionID := newRotationFixture(t)
	ctx := context.Background()
	mac := "00:00:5e:00:53:2a"
	ip := "192.0.2.42"
	hostname := "finance-ws-042"
	macPair := mustPair(t, deriver, tenantID, regionID, "mac", mac)
	ipPair := mustPair(t, deriver, tenantID, regionID, "ip", ip)
	hostPair := mustPair(t, deriver, tenantID, regionID, "hostname", hostname)
	deviceID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	eventID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	resultID := "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	actionID := "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	dualEventID := "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"

	execScoped(t, pool, tenantID, regionID, `INSERT INTO device
		(id, tenant_id, region_id, mac_cipher, mac_hmac, ip_cipher, ip_hmac,
		 hostname_cipher, hostname_hmac, status, first_seen, last_seen)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, 'ACTIVE', now(), now())`,
		deviceID, tenantID, regionID, mustEncrypt(t, cipher, mac), macPair.Previous,
		mustEncrypt(t, cipher, ip), ipPair.Previous, mustEncrypt(t, cipher, hostname), hostPair.Previous)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO device_identity_history
		(tenant_id, region_id, device_id, field, value_cipher, value_hmac, source, observed_at)
		VALUES ($1, $2, $3::uuid, 'mac', $4, $5, 'syslog', now())`,
		tenantID, regionID, deviceID, mustEncrypt(t, cipher, mac), macPair.Previous)
	payloadHash := bytes.Repeat([]byte{0x44}, 32)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO event_record
		(id, event_id, tenant_id, region_id, event_type, source_id, device_id_hash,
		 event_time, ingest_time, quality_score, payload_ref, payload_hash, idempotency_key)
		VALUES ($1::uuid, 'evt-old-1', $2, $3, 'usb.insert', 'source-a', $4,
		 now(), now(), 0.9, 'normalized://evt-old-1', $5, 'evt-old-1')`,
		eventID, tenantID, regionID, macPair.Previous, payloadHash)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO compliance_result
		(id, result_id, tenant_id, region_id, device_id, device_id_hash,
		 event_id, rule_id, rule_version, verdict, risk_level, matched_evidence, evaluated_at)
		VALUES ($1::uuid, 'res-old-1', $2, $3, $4::uuid, $5,
		 'evt-old-1', 'R-1', '1', 'FAIL', 'HIGH', '[]'::jsonb, now())`,
		resultID, tenantID, regionID, deviceID, macPair.Previous)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO action
		(id, action_id, tenant_id, region_id, device_id_hash, action_type, target, state,
		 rule_version, command_id, idempotency_key, requested_by, created_at, updated_at)
		VALUES ($1::uuid, 'act-old-1', $2, $3, $4, 'BLOCK', 'any', 'EFFECTIVE',
		 '1', 'cmd-orig-1', 'cmd-orig-1', 'e2e', now(), now())`,
		actionID, tenantID, regionID, macPair.Previous)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO action_dead_letter
		(tenant_id, region_id, action_id, command_id, device_id_hash, action_type,
		 attempts, reason, failed_at)
		VALUES ($1, $2, $3::uuid, 'cmd-orig-1', $4, 'BLOCK', 1, 'rejected', now())`,
		tenantID, regionID, actionID, macPair.Previous)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO action_alert
		(tenant_id, region_id, action_id, command_id, device_id_hash, kind, message, alerted_at)
		VALUES ($1, $2, $3::uuid, 'cmd-orig-1', $4, 'EXECUTION_FAILED', 'failed', now())`,
		tenantID, regionID, actionID, macPair.Previous)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO alert
		(alert_id, tenant_id, region_id, source, kind, level, state, title, message,
		 device_id_hash, dedup_key, occurrences, first_seen_at, last_seen_at)
		VALUES ('alt-old-1', $1, $2, 'ENFORCEMENT', 'EXECUTION_FAILED', 'HIGH', 'NEW',
		 'title', 'message', $3, 'dedup-old-1', 1, now(), now())`,
		tenantID, regionID, macPair.Previous)
	// 已在双写窗口写入的行应保持幂等，不重复改写。
	execScoped(t, pool, tenantID, regionID, `INSERT INTO event_record
		(id, event_id, tenant_id, region_id, event_type, source_id, device_id_hash,
		 device_id_hash_previous, event_time, ingest_time, quality_score,
		 payload_ref, payload_hash, idempotency_key)
		VALUES ($1::uuid, 'evt-dual-1', $2, $3, 'usb.insert', 'source-a', $4, $5,
		 now(), now(), 0.9, 'normalized://evt-dual-1', $6, 'evt-dual-1')`,
		dualEventID, tenantID, regionID, macPair.Active, macPair.Previous, payloadHash)

	options := Options{BatchSize: 1, Logger: log.New(io.Discard, "", 0)}
	summary, err := Run(ctx, pool, cipher, deriver, tenantID, regionID, options)
	if err != nil {
		t.Fatalf("first rebuild: %v", err)
	}
	if summary.Unmapped != 0 || summary.Device.Updated != 1 || summary.IdentityHistory.Updated != 1 ||
		summary.EventRecord.Updated != 1 || summary.Compliance.Updated != 1 || summary.Action.Updated != 1 ||
		summary.ActionDeadLetter.Updated != 1 || summary.ActionAlert.Updated != 1 || summary.Alert.Updated != 1 {
		t.Fatalf("unexpected first rebuild summary: %+v", summary)
	}
	if summary.Mappings < 3 {
		t.Fatalf("mapping count = %d, want at least 3 device identity hashes", summary.Mappings)
	}

	assertHashes := func(query string, args []any, wantActive, wantPrevious []byte) {
		t.Helper()
		active, previous := readScopedHashes(t, pool, tenantID, regionID, query, args...)
		if !bytes.Equal(active, wantActive) || !bytes.Equal(previous, wantPrevious) {
			t.Fatalf("hash mismatch active=%x previous=%x want active=%x previous=%x",
				active, previous, wantActive, wantPrevious)
		}
	}
	assertHashes(`SELECT mac_hmac, mac_hmac_previous FROM device WHERE id = $1::uuid`,
		[]any{deviceID}, macPair.Active, macPair.Previous)
	assertHashes(`SELECT ip_hmac, ip_hmac_previous FROM device WHERE id = $1::uuid`,
		[]any{deviceID}, ipPair.Active, ipPair.Previous)
	assertHashes(`SELECT hostname_hmac, hostname_hmac_previous FROM device WHERE id = $1::uuid`,
		[]any{deviceID}, hostPair.Active, hostPair.Previous)
	assertHashes(`SELECT value_hmac, value_hmac_previous FROM device_identity_history
		WHERE tenant_id = $1 AND region_id = $2 AND field = 'mac'`,
		[]any{tenantID, regionID}, macPair.Active, macPair.Previous)
	assertHashes(`SELECT device_id_hash, device_id_hash_previous FROM event_record WHERE id = $1::uuid`,
		[]any{eventID}, macPair.Active, macPair.Previous)
	assertHashes(`SELECT device_id_hash, device_id_hash_previous FROM event_record WHERE id = $1::uuid`,
		[]any{dualEventID}, macPair.Active, macPair.Previous)
	assertHashes(`SELECT device_id_hash, device_id_hash_previous FROM compliance_result WHERE id = $1::uuid`,
		[]any{resultID}, macPair.Active, macPair.Previous)
	assertHashes(`SELECT device_id_hash, device_id_hash_previous FROM action WHERE id = $1::uuid`,
		[]any{actionID}, macPair.Active, macPair.Previous)

	var commandID string
	if err := func() error {
		tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
			set_config('tcgp.region_id', $2, true)`, tenantID, regionID); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT command_id FROM action WHERE id = $1::uuid`, actionID).Scan(&commandID)
	}(); err != nil {
		t.Fatalf("read action command id: %v", err)
	}
	if commandID != "cmd-orig-1" {
		t.Fatalf("action command_id changed during rebuild: %s", commandID)
	}
	for _, query := range []string{
		`SELECT device_id_hash, NULL::bytea FROM action_dead_letter WHERE command_id = 'cmd-orig-1'`,
		`SELECT device_id_hash, NULL::bytea FROM action_alert WHERE command_id = 'cmd-orig-1'`,
		`SELECT device_id_hash, NULL::bytea FROM alert WHERE alert_id = 'alt-old-1'`,
	} {
		active, _ := readScopedHashes(t, pool, tenantID, regionID, query)
		if !bytes.Equal(active, macPair.Active) {
			t.Fatalf("dependent row not rebuilt: query=%s active=%x", query, active)
		}
	}

	rerun, err := Run(ctx, pool, cipher, deriver, tenantID, regionID, options)
	if err != nil {
		t.Fatalf("rerun rebuild: %v", err)
	}
	if rerun.Unmapped != 0 || rerun.Device.Updated != 0 || rerun.IdentityHistory.Updated != 0 ||
		rerun.EventRecord.Updated != 0 || rerun.Compliance.Updated != 0 || rerun.Action.Updated != 0 ||
		rerun.ActionDeadLetter.Updated != 0 || rerun.ActionAlert.Updated != 0 || rerun.Alert.Updated != 0 {
		t.Fatalf("rerun rebuild must be idempotent: %+v", rerun)
	}

	unknown := bytes.Repeat([]byte{0x99}, 32)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO compliance_result
		(result_id, tenant_id, region_id, device_id_hash, rule_id, rule_version,
		 verdict, risk_level, matched_evidence, evaluated_at)
		VALUES ('res-unmapped-1', $1, $2, $3, 'R-1', '1', 'FAIL', 'HIGH', '[]'::jsonb, now())`,
		tenantID, regionID, unknown)
	unmappedSummary, err := Run(ctx, pool, cipher, deriver, tenantID, regionID, options)
	if err != nil {
		t.Fatalf("unmapped rebuild should report summary: %v", err)
	}
	if unmappedSummary.Unmapped != 1 || unmappedSummary.Compliance.Unmapped != 1 {
		t.Fatalf("unmapped summary = %+v, want unmapped 1", unmappedSummary)
	}
	active, previous := readScopedHashes(t, pool, tenantID, regionID, `SELECT device_id_hash, device_id_hash_previous
		FROM compliance_result WHERE result_id = 'res-unmapped-1'`)
	if !bytes.Equal(active, unknown) || previous != nil {
		t.Fatalf("unmapped row must stay unchanged: active=%x previous=%x", active, previous)
	}
}

func TestRunFailsClosedWhenPreviousSaltMismatches(t *testing.T) {
	pool, cipher, deriver, tenantID, regionID := newRotationFixture(t)
	ctx := context.Background()
	mac := "00:00:5e:00:53:2b"
	deviceID := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	wrongHash := bytes.Repeat([]byte{0xab}, 32)
	execScoped(t, pool, tenantID, regionID, `INSERT INTO device
		(id, tenant_id, region_id, mac_cipher, mac_hmac, status, first_seen, last_seen)
		VALUES ($1::uuid, $2, $3, $4, $5, 'ACTIVE', now(), now())`,
		deviceID, tenantID, regionID, mustEncrypt(t, cipher, mac), wrongHash)

	_, err := Run(ctx, pool, cipher, deriver, tenantID, regionID,
		Options{BatchSize: 1, Logger: log.New(io.Discard, "", 0)})
	if err == nil || !strings.Contains(err.Error(), "previous salt") {
		t.Fatalf("expected previous salt mismatch fail-closed error, got %v", err)
	}
	active, previous := readScopedHashes(t, pool, tenantID, regionID,
		`SELECT mac_hmac, mac_hmac_previous FROM device WHERE id = $1::uuid`, deviceID)
	if !bytes.Equal(active, wrongHash) || previous != nil {
		t.Fatalf("fail-closed rebuild must not modify row: active=%x previous=%x", active, previous)
	}
}
