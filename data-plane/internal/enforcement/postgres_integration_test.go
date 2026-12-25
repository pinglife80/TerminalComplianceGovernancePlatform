package enforcement_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/detection"
	"github.com/tcgp/data-plane/internal/enforcement"
)

type countingAdapter struct {
	*enforcement.Simulator
	applies atomic.Int32
}

func (a *countingAdapter) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	a.applies.Add(1)
	return a.Simulator.Apply(ctx, action)
}

// STD-ENF-001 §7/8：两个独立编排器共享 PostgreSQL，数据库租约保证单副本生效。
func TestPostgresCommandStoreConcurrentRecoverPending(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	action := persistentAction(scope)
	adapter := &countingAdapter{Simulator: enforcement.NewSimulator()}
	newOrchestrator := func(worker string) (*enforcement.Orchestrator, *enforcement.PostgresCommandStore) {
		store := enforcement.NewPostgresCommandStore(pool)
		return enforcement.NewOrchestrator(adapter,
			enforcement.WithPersistentCommandStore(store),
			enforcement.WithWorkerID(worker), enforcement.WithCommandLease(2*time.Second),
			enforcement.WithSleeper(func(context.Context, time.Duration) error { return nil }),
			enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }),
		), store
	}
	first, _ := newOrchestrator("recovery-a")
	second, store := newOrchestrator("recovery-b")
	if _, err := first.Submit(action); err != nil {
		t.Fatalf("submit first: %v", err)
	}
	if _, err := second.Submit(action); err != nil {
		t.Fatalf("submit duplicate: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	results := make(chan []enforcement.Command, 2)
	errorsCh := make(chan error, 2)
	for _, orchestrator := range []*enforcement.Orchestrator{first, second} {
		go func(o *enforcement.Orchestrator) {
			defer wg.Done()
			commands, err := o.RecoverPending(context.Background())
			results <- commands
			errorsCh <- err
		}(orchestrator)
	}
	wg.Wait()
	close(results)
	close(errorsCh)
	for err := range errorsCh {
		if err != nil {
			t.Fatalf("recover: %v", err)
		}
	}
	processed := 0
	for commands := range results {
		processed += len(commands)
	}
	if processed != 1 || adapter.applies.Load() != 1 {
		t.Fatalf("processed=%d applies=%d, want exactly one", processed, adapter.applies.Load())
	}
	command, found, err := store.Get(context.Background(), scope, action.CommandID)
	if err != nil || !found || command.State != enforcement.StateSucceeded || command.Attempts != 1 {
		t.Fatalf("command=%+v found=%v err=%v", command, found, err)
	}
	attempts, err := store.ListAttempts(context.Background(), scope, action.CommandID)
	if err != nil || len(attempts) != 1 || attempts[0].Result != "SUCCESS" {
		t.Fatalf("attempts=%+v err=%v", attempts, err)
	}
	if entries := adapter.State(action.DeviceIDHash); len(entries) != 1 {
		t.Fatalf("device entries=%v", entries)
	}
}

// STD-ENF-001 §8：重试耗尽后命令、attempt、DLQ 与告警必须同事务持久化。
func TestPostgresRetryExhaustionPersistsDeadLetterAndAlert(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	action := persistentAction(scope)
	simulator := enforcement.NewSimulator()
	simulator.InjectFault(action.DeviceIDHash, enforcement.FaultTimeout, 0)
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(simulator,
		enforcement.WithPersistentCommandStore(store), enforcement.WithWorkerID("retry-exhaustion"),
		enforcement.WithMaxAttempts(1), enforcement.WithCommandLease(2*time.Second))
	if _, err := orchestrator.Submit(action); err != nil {
		t.Fatalf("submit: %v", err)
	}
	command, err := orchestrator.ProcessInScope(context.Background(), scope, action.CommandID)
	if !errors.Is(err, enforcement.ErrCommandFailed) || command.State != enforcement.StateFailed {
		t.Fatalf("command=%+v err=%v", command, err)
	}
	deadLetters, err := store.ListDeadLetters(context.Background(), scope, 10)
	if err != nil || len(deadLetters) != 1 || deadLetters[0].Reason != "retry attempts exhausted" {
		t.Fatalf("dead letters=%+v err=%v", deadLetters, err)
	}
	alerts, err := store.ListAlerts(context.Background(), scope, 10)
	if err != nil || len(alerts) != 1 || alerts[0].Kind != enforcement.AlertExecutionFailed ||
		alerts[0].RuleID != "R-USB-001" {
		t.Fatalf("alerts=%+v err=%v", alerts, err)
	}
	attempts, err := store.ListAttempts(context.Background(), scope, action.CommandID)
	if err != nil || len(attempts) != 1 || attempts[0].Result != "FAILED" {
		t.Fatalf("attempts=%+v err=%v", attempts, err)
	}
}

// STD-RULE 4.4/5：持久路径按同设备同规则冷却窗口拦截重复动作生成。
func TestPostgresResultProcessorCooldown(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(enforcement.NewSimulator(),
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithBaseBackoff(time.Millisecond))
	processor := enforcement.NewResultProcessor(orchestrator, scope, enforcement.ResultProcessorOptions{})
	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	deviceHash := "abababababababababababababababababababababababababababababababab"
	newEvent := func(suffix, target string, at time.Time) detection.CloudEvent {
		return detection.CloudEvent{
			SpecVersion: "1.0", ID: "res-cool-" + suffix, Type: detection.EventType,
			Data: detection.CloudEventData{
				TenantID: scope.TenantID, RegionID: scope.RegionID,
				DeviceIDHash: deviceHash, Verdict: detection.VerdictFail,
				RiskLevel: detection.RiskLow, RequireApproval: false,
				ActionType: "RATE_LIMIT", ActionTarget: target,
				RuleID: "R-COOL-001", RuleVersion: "1", CooldownMs: 600000,
				EvaluatedAt: at,
			},
		}
	}
	first, handled, err := processor.Process(context.Background(), newEvent("1", "5mbit", base))
	if err != nil || !handled || first.State != enforcement.StateSucceeded {
		t.Fatalf("first event: command=%+v handled=%t err=%v", first, handled, err)
	}
	if command, handled, err := processor.Process(context.Background(),
		newEvent("2", "8mbit", base.Add(time.Minute))); err != nil || handled || command.Action.CommandID != "" {
		t.Fatalf("within cooldown must skip: command=%+v handled=%t err=%v", command, handled, err)
	}
	if conflict, err := store.HasRecentAction(context.Background(), scope,
		deviceHash, "R-COOL-001", "other-command", base.Add(-9*time.Minute), base.Add(time.Minute)); err != nil || !conflict {
		t.Fatalf("HasRecentAction conflict=%t err=%v", conflict, err)
	}
	if conflict, err := store.HasRecentAction(context.Background(), scope,
		deviceHash, "R-COOL-001", first.Action.CommandID, base.Add(-9*time.Minute), base.Add(time.Minute)); err != nil || conflict {
		t.Fatalf("excluding same command conflict=%t err=%v", conflict, err)
	}
	after, handled, err := processor.Process(context.Background(), newEvent("3", "9mbit", base.Add(11*time.Minute)))
	if err != nil || !handled || after.State != enforcement.StateSucceeded ||
		after.Action.CommandID == first.Action.CommandID {
		t.Fatalf("after cooldown: command=%+v handled=%t err=%v", after, handled, err)
	}
}

// STD-ENF-001 §7/8：RUNNING、RETRYING 与 COMPENSATING 均可由新实例租约恢复。
func TestPostgresRecoverPendingAcrossProcessStates(t *testing.T) {
	for _, state := range []enforcement.State{enforcement.StateRunning, enforcement.StateRetrying, enforcement.StateCompensating} {
		t.Run(string(state), func(t *testing.T) {
			pool := enforcementIntegrationPool(t)
			scope := randomCommandScope(t)
			action := persistentAction(scope)
			simulator := enforcement.NewSimulator()
			store := enforcement.NewPostgresCommandStore(pool)
			crashed := enforcement.NewOrchestrator(simulator, enforcement.WithPersistentCommandStore(store))
			if _, err := crashed.Submit(action); err != nil {
				t.Fatalf("submit: %v", err)
			}
			command, claimed, err := store.Claim(context.Background(), scope, action.CommandID, "crashed-process", 20*time.Millisecond)
			if err != nil || !claimed {
				t.Fatalf("claim=%v err=%v", claimed, err)
			}
			now := time.Now()
			command.Attempts = 1
			command.AttemptStartedAt = now.Add(-time.Second)
			command.AttemptFinishedAt = now
			command.LastError = "simulated interruption"
			if state == enforcement.StateRunning {
				command.AttemptFinishedAt = time.Time{}
			}
			if state == enforcement.StateRetrying {
				command.NextAttemptAt = now.Add(-time.Second)
			}
			if state == enforcement.StateCompensating {
				result, err := simulator.Apply(context.Background(), action)
				if err != nil {
					t.Fatalf("prime device: %v", err)
				}
				command.Result = result
				command.SnapshotTaken = true
				command.Snapshot = []enforcement.ACLEntry{}
				command.LastError = "readback mismatch"
			}
			command.State = state
			command.UpdatedAt = now
			if err := store.Save(context.Background(), &command); err != nil {
				t.Fatalf("save crashed state: %v", err)
			}
			time.Sleep(30 * time.Millisecond)

			recoveredStore := enforcement.NewPostgresCommandStore(pool)
			recovered := enforcement.NewOrchestrator(simulator,
				enforcement.WithPersistentCommandStore(recoveredStore), enforcement.WithWorkerID("new-process"),
				enforcement.WithCommandLease(2*time.Second),
				enforcement.WithSleeper(func(context.Context, time.Duration) error { return nil }),
				enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }))
			commands, err := recovered.RecoverPendingInScope(context.Background(), scope)
			if state == enforcement.StateCompensating {
				if err != nil || len(commands) != 1 || commands[0].State != enforcement.StateRolledBack {
					t.Fatalf("recovered=%+v err=%v", commands, err)
				}
				if entries := simulator.State(action.DeviceIDHash); len(entries) != 0 {
					t.Fatalf("compensation did not restore state: %v", entries)
				}
				return
			}
			if err != nil || len(commands) != 1 || commands[0].State != enforcement.StateSucceeded || commands[0].Attempts != 2 {
				t.Fatalf("recovered=%+v err=%v", commands, err)
			}
			attempts, err := recoveredStore.ListAttempts(context.Background(), scope, action.CommandID)
			if err != nil || len(attempts) != 2 || attempts[0].Result != "FAILED" || attempts[1].Result != "SUCCESS" {
				t.Fatalf("attempts=%+v err=%v", attempts, err)
			}
		})
	}
}

func TestPostgresRecoverPendingAfterRealProcessRestart(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	action := persistentAction(scope)
	store := enforcement.NewPostgresCommandStore(pool)
	crashed := enforcement.NewOrchestrator(enforcement.NewSimulator(), enforcement.WithPersistentCommandStore(store))
	if _, err := crashed.Submit(action); err != nil {
		t.Fatalf("submit: %v", err)
	}
	command, claimed, err := store.Claim(context.Background(), scope, action.CommandID, "old-os-process", 20*time.Millisecond)
	if err != nil || !claimed {
		t.Fatalf("claim=%v err=%v", claimed, err)
	}
	command.State = enforcement.StateRunning
	command.Attempts = 1
	command.AttemptStartedAt = time.Now().Add(-time.Second)
	command.AttemptFinishedAt = time.Time{}
	command.UpdatedAt = time.Now()
	if err := store.Save(context.Background(), &command); err != nil {
		t.Fatalf("save interrupted command: %v", err)
	}
	time.Sleep(30 * time.Millisecond)

	child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestPostgresRecoveryHelperProcess$")
	child.Env = append(os.Environ(), "ENFORCEMENT_RECOVERY_HELPER=1",
		"HELPER_TENANT_ID="+scope.TenantID, "HELPER_REGION_ID="+scope.RegionID)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("new OS process recovery: %v\n%s", err, output)
	}
	reopened := enforcement.NewPostgresCommandStore(pool)
	final, found, err := reopened.Get(context.Background(), scope, action.CommandID)
	if err != nil || !found || final.State != enforcement.StateSucceeded || final.Attempts != 2 {
		t.Fatalf("final=%+v found=%v err=%v", final, found, err)
	}
}

func TestPostgresRecoveryHelperProcess(t *testing.T) {
	if os.Getenv("ENFORCEMENT_RECOVERY_HELPER") != "1" {
		t.Skip("helper process only")
	}
	pool := enforcementIntegrationPool(t)
	scope := enforcement.CommandScope{TenantID: os.Getenv("HELPER_TENANT_ID"), RegionID: os.Getenv("HELPER_REGION_ID")}
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(enforcement.NewSimulator(),
		enforcement.WithPersistentCommandStore(store), enforcement.WithWorkerID("new-os-process"),
		enforcement.WithCommandLease(2*time.Second),
		enforcement.WithSleeper(func(context.Context, time.Duration) error { return nil }),
		enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }))
	commands, err := orchestrator.RecoverPendingInScope(context.Background(), scope)
	if err != nil || len(commands) != 1 || commands[0].State != enforcement.StateSucceeded || commands[0].Attempts != 2 {
		t.Fatalf("recovered=%+v err=%v", commands, err)
	}
}

// STD-DATA-001 / STD-ENF-001：终态审计按 command_id 幂等追加区域哈希链。
func TestPostgresAuditWriterAppendsIdempotentCommandAuditChain(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	store := enforcement.NewPostgresCommandStore(pool)
	simulator := enforcement.NewSimulator()
	orchestrator := enforcement.NewOrchestrator(simulator,
		enforcement.WithPersistentCommandStore(store), enforcement.WithMaxAttempts(1),
		enforcement.WithCommandLease(2*time.Second))
	writer := enforcement.NewPostgresAuditWriter(pool)

	successAction := persistentAction(scope)
	if _, err := orchestrator.Submit(successAction); err != nil {
		t.Fatalf("submit success action: %v", err)
	}
	successCommand, err := orchestrator.ProcessInScope(context.Background(), scope, successAction.CommandID)
	if err != nil || successCommand.State != enforcement.StateSucceeded {
		t.Fatalf("process success command=%+v err=%v", successCommand, err)
	}
	if err := writer.RecordCommand(context.Background(), successCommand); err != nil {
		t.Fatalf("record success audit: %v", err)
	}
	if err := writer.RecordCommand(context.Background(), successCommand); err != nil {
		t.Fatalf("record duplicate audit: %v", err)
	}
	if err := writer.RecordCommand(context.Background(), enforcement.Command{
		Action: successAction, State: enforcement.StateRunning,
	}); err == nil {
		t.Fatal("non-terminal command audit must be rejected")
	}

	failedAction := persistentAction(scope)
	failedAction.DeviceIDHash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	failedAction.Target = "192.0.2.128/25"
	failedAction.IdempotencyKey = "integration-fail-" + scope.TenantID
	failedAction.CommandID = enforcement.CommandID(
		failedAction.DeviceIDHash, failedAction.ActionType, failedAction.Target, failedAction.RuleVersion)
	// 编排器在 Apply 前先 Readback 快照，两次注入确保设备在 Apply 阶段拒绝命令。
	simulator.InjectFault(failedAction.DeviceIDHash, enforcement.FaultCommandRejected, 2)
	if _, err := orchestrator.Submit(failedAction); err != nil {
		t.Fatalf("submit failed action: %v", err)
	}
	failedCommand, err := orchestrator.ProcessInScope(context.Background(), scope, failedAction.CommandID)
	if !errors.Is(err, enforcement.ErrCommandFailed) || failedCommand.State != enforcement.StateFailed {
		t.Fatalf("process failed command=%+v err=%v", failedCommand, err)
	}
	if err := writer.RecordCommand(context.Background(), failedCommand); err != nil {
		t.Fatalf("record failed audit: %v", err)
	}

	rows := auditRowsForScope(t, pool, scope)
	if len(rows) != 2 {
		t.Fatalf("audit rows=%d, want 2", len(rows))
	}
	if rows[0].sequence != 1 || rows[0].result != "SUCCESS" || rows[0].resource != successAction.CommandID ||
		rows[0].actor != "result-consumer" || rows[0].action != "command.completed" {
		t.Fatalf("first audit row=%+v", rows[0])
	}
	if rows[1].sequence != 2 || rows[1].result != "FAILURE" || rows[1].resource != failedAction.CommandID ||
		rows[1].prevHash != rows[0].hash || rows[1].hash == rows[0].hash {
		t.Fatalf("second audit row=%+v first=%+v", rows[1], rows[0])
	}
	if rows[0].prevHash != "0000000000000000000000000000000000000000000000000000000000000000" ||
		len(rows[0].hash) != 64 || rows[0].beforeState == "" || rows[0].afterState == "" {
		t.Fatalf("first audit row metadata=%+v", rows[0])
	}
}

type commandAuditRow struct {
	sequence    int64
	actor       string
	action      string
	resource    string
	result      string
	beforeState string
	afterState  string
	prevHash    string
	hash        string
}

func auditRowsForScope(t *testing.T, pool *pgxpool.Pool, scope enforcement.CommandScope) []commandAuditRow {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin audit query: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set audit query scope: %v", err)
	}
	rows, err := tx.Query(ctx, `SELECT seq_no, actor, action, resource, result,
		before_state::text, after_state::text, encode(prev_hash, 'hex'), encode(hash, 'hex')
		FROM audit_record WHERE tenant_id = $1 AND region_id = $2 ORDER BY seq_no`,
		scope.TenantID, scope.RegionID)
	if err != nil {
		t.Fatalf("query audit rows: %v", err)
	}
	defer rows.Close()
	result := []commandAuditRow{}
	for rows.Next() {
		var row commandAuditRow
		if err := rows.Scan(&row.sequence, &row.actor, &row.action, &row.resource, &row.result,
			&row.beforeState, &row.afterState, &row.prevHash, &row.hash); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate audit rows: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit audit query: %v", err)
	}
	return result
}

func enforcementIntegrationPool(t *testing.T) *pgxpool.Pool {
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

func randomCommandScope(t *testing.T) enforcement.CommandScope {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	tenant := hex.EncodeToString(value[:])
	return enforcement.CommandScope{
		TenantID: tenant[0:8] + "-" + tenant[8:12] + "-" + tenant[12:16] + "-" + tenant[16:20] + "-" + tenant[20:32],
		RegionID: "22222222-2222-4222-8222-222222222222",
	}
}

func persistentAction(scope enforcement.CommandScope) enforcement.Action {
	action := enforcement.Action{
		TenantID: scope.TenantID, RegionID: scope.RegionID,
		DeviceIDHash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		ActionType:   enforcement.ActionBlock, Target: "192.0.2.0/24", RuleVersion: "v1",
		RuleID:      "R-USB-001",
		RequestedAt: time.Now().UTC(), IdempotencyKey: "integration-" + scope.TenantID,
	}
	action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	return action
}
