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
	if err != nil || len(alerts) != 1 || alerts[0].Kind != enforcement.AlertExecutionFailed {
		t.Fatalf("alerts=%+v err=%v", alerts, err)
	}
	attempts, err := store.ListAttempts(context.Background(), scope, action.CommandID)
	if err != nil || len(attempts) != 1 || attempts[0].Result != "FAILED" {
		t.Fatalf("attempts=%+v err=%v", attempts, err)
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
		RequestedAt: time.Now().UTC(), IdempotencyKey: "integration-" + scope.TenantID,
	}
	action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	return action
}
