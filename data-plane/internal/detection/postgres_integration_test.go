package detection

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// STD-DB-001 §9–§10、STD-QA-001 §7：真实事务、幂等、RLS 与 Outbox 投递集成验证。
func TestPostgresStoreAndRelayIntegration(t *testing.T) {
	t.Run("transaction rollback", func(t *testing.T) {
		fixture := setupPostgresIntegration(t)
		result := newPostgresTestResult()
		result.ResultID = "rollback-result"
		inserted, err := NewPostgresStore(fixture.pool).Save(t.Context(), result)
		if err == nil {
			t.Fatal("expected outbox constraint failure")
		}
		if inserted {
			t.Fatal("failed save must not report insertion")
		}
		if count := countScopedRows(t, fixture.pool, "compliance_result", result.TenantID, result.RegionID); count != 0 {
			t.Fatalf("compliance rows after rollback = %d, want 0", count)
		}
		if count := countScopedRows(t, fixture.pool, "outbox", result.TenantID, result.RegionID); count != 0 {
			t.Fatalf("outbox rows after rollback = %d, want 0", count)
		}
	})

	t.Run("deduplication survives new pool and outbox shares transaction", func(t *testing.T) {
		fixture := setupPostgresIntegration(t)
		result := newPostgresTestResult()
		store := NewPostgresStore(fixture.pool)
		inserted, err := store.Save(t.Context(), result)
		if err != nil || !inserted {
			t.Fatalf("first save: inserted=%t err=%v", inserted, err)
		}
		assertComplianceResult(t, fixture.pool, result)
		state := readOutboxState(t, fixture.pool, result)
		assertOutboxPayload(t, state, result)

		inserted, err = store.Save(t.Context(), result)
		if err != nil || inserted {
			t.Fatalf("duplicate save: inserted=%t err=%v", inserted, err)
		}
		if count := countScopedRows(t, fixture.pool, "outbox", result.TenantID, result.RegionID); count != 1 {
			t.Fatalf("outbox rows after duplicate = %d, want 1", count)
		}

		secondPool := fixture.openPool(t)
		inserted, err = NewPostgresStore(secondPool).Save(t.Context(), result)
		if err != nil || inserted {
			t.Fatalf("duplicate save from new pool: inserted=%t err=%v", inserted, err)
		}
		if count := countScopedRows(t, fixture.pool, "compliance_result", result.TenantID, result.RegionID); count != 1 {
			t.Fatalf("compliance rows after new pool = %d, want 1", count)
		}
		if count := countScopedRows(t, fixture.pool, "outbox", result.TenantID, result.RegionID); count != 1 {
			t.Fatalf("outbox rows after new pool = %d, want 1", count)
		}
	})

	t.Run("relay records failure then publishes and updates stats", func(t *testing.T) {
		fixture := setupPostgresIntegration(t)
		result := newPostgresTestResult()
		result.ResultID = "relay-result"
		result.MatchedEvidence = []string{"rule matched"}
		inserted, err := NewPostgresStore(fixture.pool).Save(t.Context(), result)
		if err != nil || !inserted {
			t.Fatalf("save relay result: inserted=%t err=%v", inserted, err)
		}

		producer := &controllableProducer{
			fail: true,
			err:  errors.New("temporary Kafka failure password=relay-secret " + strings.Repeat("x", 600)),
		}
		stats := NewStats(time.Second)
		relay := NewPostgresOutboxRelay(fixture.pool, producer, result.TenantID, result.RegionID, OutboxRelayOptions{
			MaxAttempts: 2,
			BaseBackoff: time.Millisecond,
			Logger:      log.New(io.Discard, "", 0),
			Stats:       stats,
		})
		if err := relay.ProcessOnce(t.Context()); err != nil {
			t.Fatalf("failed relay round: %v", err)
		}
		if producer.calls != 2 {
			t.Fatalf("producer calls = %d, want 2", producer.calls)
		}
		snapshot := stats.Snapshot()
		if snapshot.OutboxPublished != 0 || snapshot.OutboxFailed != 1 || snapshot.OutboxRetries != 1 {
			t.Fatalf("stats after failed round = %+v", snapshot)
		}
		state := readOutboxState(t, fixture.pool, result)
		if state.Attempts != 2 || state.PublishedAt != nil || state.LastError == nil {
			t.Fatalf("outbox after failed round = %+v", state)
		}
		if utf8.RuneCountInString(*state.LastError) != maxOutboxErrorRunes ||
			strings.Contains(*state.LastError, "relay-secret") {
			t.Fatalf("last_error was not safely truncated and redacted")
		}

		producer.fail = false
		if err := relay.ProcessOnce(t.Context()); err != nil {
			t.Fatalf("successful relay round: %v", err)
		}
		if producer.calls != 3 {
			t.Fatalf("producer calls after recovery = %d, want 3", producer.calls)
		}
		snapshot = stats.Snapshot()
		if snapshot.OutboxPublished != 1 || snapshot.OutboxFailed != 1 || snapshot.OutboxRetries != 1 {
			t.Fatalf("stats after recovery = %+v", snapshot)
		}
		state = readOutboxState(t, fixture.pool, result)
		if state.Attempts != 3 || state.PublishedAt == nil || state.LastError != nil {
			t.Fatalf("outbox after recovery = %+v", state)
		}
		if producer.lastEvent.ID != state.ID || producer.lastEvent.DeviceIDHash != result.DeviceIDHash ||
			string(producer.lastEvent.Payload) == "" || producer.lastEvent.Headers["trace_id"] != result.TraceID {
			t.Fatalf("unexpected published event: %+v", producer.lastEvent)
		}
		pending, err := relay.LoadPending(t.Context())
		if err != nil {
			t.Fatalf("load published outbox: %v", err)
		}
		if len(pending) != 0 {
			t.Fatalf("pending events after recovery = %d, want 0", len(pending))
		}
	})

	t.Run("multiple relays preserve device order and recover at least once", func(t *testing.T) {
		fixture := setupPostgresIntegration(t)
		store := NewPostgresStore(fixture.pool)
		results := make([]Result, 4)
		createdAt := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
		for index := range results {
			result := newPostgresTestResult()
			result.ResultID = fmt.Sprintf("ordered-result-%d", index)
			result.EventID = fmt.Sprintf("ordered-event-%d", index)
			result.DeviceIDHash = strings.Repeat("cd", 32)
			results[index] = result
			inserted, err := store.Save(t.Context(), result)
			if err != nil || !inserted {
				t.Fatalf("save ordered result %d: inserted=%t err=%v", index, inserted, err)
			}
			setOutboxCreatedAt(t, fixture.pool, result, createdAt.Add(time.Duration(index)*time.Second))
		}

		producer := newOrderedProducer()
		options := OutboxRelayOptions{MaxAttempts: 1, Logger: log.New(io.Discard, "", 0)}
		firstRelay := NewPostgresOutboxRelay(fixture.pool, producer, results[0].TenantID, results[0].RegionID, options)
		secondRelay := NewPostgresOutboxRelay(fixture.openPool(t), producer, results[0].TenantID, results[0].RegionID, options)
		secondRelayEvents, err := secondRelay.LoadPending(t.Context())
		if err != nil || len(secondRelayEvents) != len(results) {
			t.Fatalf("second relay load: events=%d err=%v", len(secondRelayEvents), err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		firstResult := make(chan error, 1)
		go func() { firstResult <- firstRelay.ProcessOnce(ctx) }()
		select {
		case <-producer.firstStarted:
		case <-ctx.Done():
			t.Fatalf("wait first relay publish: %v", ctx.Err())
		}
		secondResult := make(chan error, 1)
		go func() { secondResult <- secondRelay.Publish(ctx, secondRelayEvents[0]) }()
		close(producer.releaseFirst)
		awaitRelayResult(t, ctx, firstResult)
		awaitRelayResult(t, ctx, secondResult)
		if err := secondRelay.ProcessOnce(ctx); err != nil {
			t.Fatalf("drain second relay: %v", err)
		}

		delivered, attempts := producer.snapshot()
		if len(delivered) != len(results) {
			t.Fatalf("successful deliveries = %v, want %d", delivered, len(results))
		}
		for index, result := range results {
			if delivered[index] != result.ResultID {
				t.Fatalf("delivery order = %v, want result %q at position %d", delivered, result.ResultID, index)
			}
			if attempts[result.ResultID] < 1 {
				t.Fatalf("result %q was not attempted at least once", result.ResultID)
			}
		}
		if attempts[results[0].ResultID] < 2 {
			t.Fatalf("failed first result must be retried by another relay, attempts=%d", attempts[results[0].ResultID])
		}
		pending, err := secondRelay.LoadPending(t.Context())
		if err != nil || len(pending) != 0 {
			t.Fatalf("pending after relay recovery = %d, err=%v", len(pending), err)
		}
	})
}

type postgresIntegrationFixture struct {
	dsn    string
	schema string
	pool   *pgxpool.Pool
}

func setupPostgresIntegration(t *testing.T) *postgresIntegrationFixture {
	t.Helper()
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("create integration admin pool: %v", err)
	}
	t.Cleanup(admin.Close)
	if err := admin.Ping(ctx); err != nil {
		t.Fatalf("ping integration database: %v", err)
	}

	var randomBytes [8]byte
	if _, err := rand.Read(randomBytes[:]); err != nil {
		t.Fatalf("generate schema name: %v", err)
	}
	schema := "detection_test_" + hex.EncodeToString(randomBytes[:])
	quotedSchema := pgx.Identifier{schema}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop isolated schema: %v", err)
		}
	})

	fixture := &postgresIntegrationFixture{dsn: dsn, schema: schema}
	fixture.pool = fixture.openPool(t)
	for _, statement := range integrationSchemaStatements() {
		if _, err := fixture.pool.Exec(ctx, statement); err != nil {
			t.Fatalf("create isolated table: %v", err)
		}
	}
	return fixture
}

func (f *postgresIntegrationFixture) openPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	config, err := pgxpool.ParseConfig(f.dsn)
	if err != nil {
		t.Fatalf("parse integration pool config: %v", err)
	}
	if config.ConnConfig.RuntimeParams == nil {
		config.ConnConfig.RuntimeParams = make(map[string]string)
	}
	config.ConnConfig.RuntimeParams["search_path"] = f.schema
	config.MaxConns = 2
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatalf("create scoped integration pool: %v", err)
	}
	if err := pool.Ping(t.Context()); err != nil {
		pool.Close()
		t.Fatalf("ping scoped integration pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func integrationSchemaStatements() []string {
	return []string{
		`CREATE TABLE compliance_result (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			result_id varchar(128) NOT NULL,
			tenant_id uuid NOT NULL,
			region_id uuid NOT NULL,
			device_id uuid,
			device_id_hash bytea NOT NULL CHECK (octet_length(device_id_hash) = 32),
			device_id_hash_previous bytea,
			event_id varchar(128),
			rule_id varchar(128) NOT NULL,
			rule_version varchar(64) NOT NULL,
			verdict varchar(16) NOT NULL,
			risk_level varchar(16) NOT NULL,
			matched_evidence jsonb NOT NULL DEFAULT '[]'::jsonb,
			evidence_schema_version integer NOT NULL DEFAULT 1,
			evaluated_at timestamptz NOT NULL,
			cost_ms double precision CHECK (cost_ms IS NULL OR cost_ms >= 0),
			risk_score double precision NOT NULL DEFAULT 0 CHECK (risk_score >= 0),
			risk_contribution double precision NOT NULL DEFAULT 0 CHECK (risk_contribution >= 0),
			device_group varchar(64) NOT NULL DEFAULT 'default',
			created_at timestamptz NOT NULL DEFAULT now(),
			CONSTRAINT uk_compliance_result_test UNIQUE (tenant_id, region_id, result_id)
		)`,
		`CREATE TABLE outbox (
			id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
			tenant_id uuid NOT NULL,
			region_id uuid NOT NULL,
			aggregate_type varchar(64) NOT NULL,
			aggregate_id varchar(128) NOT NULL,
			event_type varchar(128) NOT NULL,
			payload jsonb NOT NULL,
			headers jsonb NOT NULL DEFAULT '{}'::jsonb,
			idempotency_key varchar(256) NOT NULL,
			attempts integer NOT NULL DEFAULT 0,
			last_error varchar(500),
			created_at timestamptz NOT NULL DEFAULT now(),
			published_at timestamptz,
			CONSTRAINT uk_outbox_test UNIQUE (tenant_id, region_id, idempotency_key),
			CONSTRAINT reject_rollback_test CHECK (idempotency_key <> 'rollback-result')
		)`,
		`ALTER TABLE compliance_result ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE compliance_result FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY compliance_result_test_rls ON compliance_result
			USING (tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
				AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)
			WITH CHECK (tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
				AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
		`ALTER TABLE outbox ENABLE ROW LEVEL SECURITY`,
		`ALTER TABLE outbox FORCE ROW LEVEL SECURITY`,
		`CREATE POLICY outbox_test_rls ON outbox
			USING (tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
				AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)
			WITH CHECK (tenant_id = NULLIF(current_setting('tcgp.tenant_id', true), '')::uuid
				AND region_id = NULLIF(current_setting('tcgp.region_id', true), '')::uuid)`,
	}
}

func countScopedRows(t *testing.T, pool *pgxpool.Pool, table, tenantID, regionID string) int {
	t.Helper()
	tx, err := pool.BeginTx(t.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin count transaction: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := setRLSScope(t.Context(), tx, tenantID, regionID); err != nil {
		t.Fatalf("set count scope: %v", err)
	}
	query := fmt.Sprintf("SELECT count(*) FROM %s WHERE tenant_id = $1 AND region_id = $2",
		pgx.Identifier{table}.Sanitize())
	var count int
	if err := tx.QueryRow(t.Context(), query, tenantID, regionID).Scan(&count); err != nil {
		t.Fatalf("count scoped rows: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit count transaction: %v", err)
	}
	return count
}

func assertComplianceResult(t *testing.T, pool *pgxpool.Pool, result Result) {
	t.Helper()
	tx, err := pool.BeginTx(t.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin result assertion: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := setRLSScope(t.Context(), tx, result.TenantID, result.RegionID); err != nil {
		t.Fatalf("set result assertion scope: %v", err)
	}
	var deviceIsNull bool
	var deviceIDHash, evidence []byte
	var eventID, ruleID, ruleVersion, verdict, riskLevel string
	var evaluatedAt time.Time
	if err := tx.QueryRow(t.Context(), `
		SELECT device_id IS NULL, device_id_hash, matched_evidence,
		       event_id, rule_id, rule_version, verdict, risk_level, evaluated_at
		FROM compliance_result
		WHERE tenant_id = $1 AND region_id = $2 AND result_id = $3`,
		result.TenantID, result.RegionID, result.ResultID).Scan(
		&deviceIsNull, &deviceIDHash, &evidence, &eventID, &ruleID, &ruleVersion,
		&verdict, &riskLevel, &evaluatedAt); err != nil {
		t.Fatalf("read saved result: %v", err)
	}
	expectedHash, _ := hex.DecodeString(result.DeviceIDHash)
	if !deviceIsNull || string(deviceIDHash) != string(expectedHash) || string(evidence) != "[]" {
		t.Fatalf("unexpected stored identity or evidence: null=%t hash=%x evidence=%s",
			deviceIsNull, deviceIDHash, evidence)
	}
	if eventID != result.EventID || ruleID != result.RuleID || ruleVersion != result.RuleVersion ||
		verdict != string(result.Verdict) || riskLevel != string(result.RiskLevel) || !evaluatedAt.Equal(result.EvaluatedAt) {
		t.Fatalf("stored result fields do not match input")
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit result assertion: %v", err)
	}
}

type integrationOutboxState struct {
	ID             string
	AggregateType  string
	AggregateID    string
	EventType      string
	IdempotencyKey string
	Payload        []byte
	Headers        []byte
	Attempts       int
	LastError      *string
	PublishedAt    *time.Time
}

func readOutboxState(t *testing.T, pool *pgxpool.Pool, result Result) integrationOutboxState {
	t.Helper()
	tx, err := pool.BeginTx(t.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		t.Fatalf("begin outbox assertion: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := setRLSScope(t.Context(), tx, result.TenantID, result.RegionID); err != nil {
		t.Fatalf("set outbox assertion scope: %v", err)
	}
	var state integrationOutboxState
	if err := tx.QueryRow(t.Context(), `
		SELECT id::text, aggregate_type, aggregate_id, event_type, idempotency_key,
		       payload, headers, attempts, last_error, published_at
		FROM outbox
		WHERE tenant_id = $1 AND region_id = $2 AND aggregate_id = $3`,
		result.TenantID, result.RegionID, result.ResultID).Scan(
		&state.ID, &state.AggregateType, &state.AggregateID, &state.EventType, &state.IdempotencyKey,
		&state.Payload, &state.Headers, &state.Attempts, &state.LastError, &state.PublishedAt); err != nil {
		t.Fatalf("read outbox state: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit outbox assertion: %v", err)
	}
	return state
}

func setOutboxCreatedAt(t *testing.T, pool *pgxpool.Pool, result Result, createdAt time.Time) {
	t.Helper()
	tx, err := pool.BeginTx(t.Context(), pgx.TxOptions{})
	if err != nil {
		t.Fatalf("begin outbox timestamp update: %v", err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if err := setRLSScope(t.Context(), tx, result.TenantID, result.RegionID); err != nil {
		t.Fatalf("set timestamp scope: %v", err)
	}
	if _, err := tx.Exec(t.Context(), `
		UPDATE outbox SET created_at = $4
		WHERE tenant_id = $1 AND region_id = $2 AND aggregate_id = $3`,
		result.TenantID, result.RegionID, result.ResultID, createdAt); err != nil {
		t.Fatalf("set outbox timestamp: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatalf("commit outbox timestamp: %v", err)
	}
}

func assertOutboxPayload(t *testing.T, state integrationOutboxState, result Result) {
	t.Helper()
	if state.AggregateType != "compliance_result" || state.AggregateID != result.ResultID ||
		state.EventType != EventType || state.IdempotencyKey != result.ResultID ||
		state.Attempts != 0 || state.LastError != nil || state.PublishedAt != nil {
		t.Fatalf("unexpected outbox metadata: %+v", state)
	}
	var event CloudEvent
	if err := json.Unmarshal(state.Payload, &event); err != nil {
		t.Fatalf("decode outbox payload: %v", err)
	}
	if event.SpecVersion != "1.0" || event.ID != result.ResultID || event.Type != EventType ||
		event.Data.DeviceIDHash != result.DeviceIDHash || event.Data.TenantID != result.TenantID ||
		event.Data.RegionID != result.RegionID || event.Data.RuleVersion != result.RuleVersion {
		t.Fatalf("unexpected outbox cloud event: %+v", event)
	}
	var headers map[string]string
	if err := json.Unmarshal(state.Headers, &headers); err != nil {
		t.Fatalf("decode outbox headers: %v", err)
	}
	if headers["trace_id"] != result.TraceID {
		t.Fatalf("outbox trace_id = %q, want %q", headers["trace_id"], result.TraceID)
	}
}

type controllableProducer struct {
	fail      bool
	err       error
	calls     int
	lastEvent OutboxEvent
}

func (p *controllableProducer) Publish(_ context.Context, event OutboxEvent) error {
	p.calls++
	p.lastEvent = event
	if p.fail {
		return p.err
	}
	return nil
}

type orderedProducer struct {
	mu           sync.Mutex
	first        bool
	firstStarted chan struct{}
	releaseFirst chan struct{}
	delivered    []string
	attempts     map[string]int
}

func newOrderedProducer() *orderedProducer {
	return &orderedProducer{
		first:        true,
		firstStarted: make(chan struct{}),
		releaseFirst: make(chan struct{}),
		delivered:    make([]string, 0),
		attempts:     make(map[string]int),
	}
}

func (p *orderedProducer) Publish(ctx context.Context, event OutboxEvent) error {
	var cloudEvent CloudEvent
	if err := json.Unmarshal(event.Payload, &cloudEvent); err != nil {
		return fmt.Errorf("decode ordered event: %w", err)
	}
	p.mu.Lock()
	p.attempts[cloudEvent.ID]++
	first := p.first
	p.first = false
	p.mu.Unlock()
	if first {
		close(p.firstStarted)
		select {
		case <-p.releaseFirst:
			return errors.New("injected first relay failure")
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p.mu.Lock()
	p.delivered = append(p.delivered, cloudEvent.ID)
	p.mu.Unlock()
	return nil
}

func (p *orderedProducer) snapshot() ([]string, map[string]int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delivered := append([]string(nil), p.delivered...)
	attempts := make(map[string]int, len(p.attempts))
	for id, count := range p.attempts {
		attempts[id] = count
	}
	return delivered, attempts
}

func awaitRelayResult(t *testing.T, ctx context.Context, result <-chan error) {
	t.Helper()
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("relay result: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("wait relay: %v", ctx.Err())
	}
}
