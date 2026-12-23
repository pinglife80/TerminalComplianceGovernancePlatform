package enforcement_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/query"
)

type interruptibleApplyAdapter struct {
	*enforcement.Simulator
	block   atomic.Bool
	started chan struct{}
	once    sync.Once
	applies atomic.Int32
}

func (a *interruptibleApplyAdapter) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	if a.block.Load() {
		a.once.Do(func() { close(a.started) })
		<-ctx.Done()
		return enforcement.ExecutionResult{}, ctx.Err()
	}
	a.applies.Add(1)
	return a.Simulator.Apply(ctx, action)
}

// STD-ENF-001 §7/9：已审批动作执行中被进程取消暂停后，重启必须能通过 ClaimPending 恢复执行而非滞留在 CREATED。
func TestPostgresApprovedPausedActionRecoveredAfterRestart_STD_ENF_001_9(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	ctx := context.Background()
	adapter := &interruptibleApplyAdapter{Simulator: enforcement.NewSimulator(), started: make(chan struct{})}
	adapter.block.Store(true)
	store := enforcement.NewPostgresCommandStore(pool)
	policy := enforcement.ApprovalPolicy{
		ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 1, SingleOperatorMode: true,
	}
	audit := enforcement.NewPostgresAuditWriter(pool)
	first := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithWorkerID("approval-restart-a"),
		enforcement.WithCommandLease(2*time.Second))
	approvals := enforcement.NewApprovalService(store, first, audit, policy, nil)
	action := persistentAction(scope)
	action.DeviceIDHash = strings.Repeat("ab", 32)
	action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	if _, err := first.SubmitApproval(action, enforcement.ApprovalMetadata(true, policy, time.Now().UTC())); err != nil {
		t.Fatalf("submit approval: %v", err)
	}
	approved, err := approvals.Approve(ctx, scope, action.CommandID, "operator-a",
		enforcement.ApprovalRequest{Approved: true, Note: "single operator", ChangeTicket: "CHG-RESTART"})
	if err != nil || approved.State != enforcement.StateApproved || approved.Approval.State != enforcement.ApprovalApproved {
		t.Fatalf("approve command=%+v err=%v", approved, err)
	}

	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		_, runErr := first.RecoverPendingInScope(runCtx, scope)
		done <- runErr
	}()
	select {
	case <-adapter.started:
	case <-time.After(5 * time.Second):
		t.Fatal("apply did not start")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("recover error=%v want context.Canceled", err)
	}
	paused, found, err := store.Get(ctx, scope, action.CommandID)
	if err != nil || !found || paused.State != enforcement.StateApproved ||
		paused.Approval.State != enforcement.ApprovalApproved || paused.Attempts != 1 {
		t.Fatalf("paused command=%+v found=%v err=%v, want APPROVED attempts=1", paused, found, err)
	}
	adapter.block.Store(false)
	restarted := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithWorkerID("approval-restart-b"),
		enforcement.WithCommandLease(2*time.Second))
	recovered, err := restarted.RecoverPendingInScope(ctx, scope)
	if err != nil || len(recovered) != 1 || recovered[0].State != enforcement.StateSucceeded ||
		recovered[0].Attempts != 2 || adapter.applies.Load() != 1 {
		t.Fatalf("recovered=%+v err=%v applies=%d, want SUCCEEDED attempts=2 applies=1",
			recovered, err, adapter.applies.Load())
	}
}

func TestPostgresApprovalWorkflow_STD_ENF_001_9(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	ctx := context.Background()
	adapter := &countingAdapter{Simulator: enforcement.NewSimulator()}
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithWorkerID("approval-workflow"),
		enforcement.WithCommandLease(2*time.Second))
	audit := enforcement.NewPostgresAuditWriter(pool)
	policy := enforcement.ApprovalPolicy{
		ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 2,
	}
	approvals := enforcement.NewApprovalService(store, orchestrator, audit, policy, nil)
	action := persistentAction(scope)
	action.ActionType = enforcement.ActionQuarantine
	action.Target = "vlan-10"
	action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	pending, err := orchestrator.SubmitApproval(
		action, enforcement.ApprovalMetadata(true, policy, time.Now().UTC()))
	if err != nil {
		t.Fatalf("submit approval: %v", err)
	}
	if !pending.Approval.Required || pending.Approval.State != enforcement.ApprovalPending ||
		pending.Approval.RequiredApprovals != 2 {
		t.Fatalf("pending command approval=%+v", pending.Approval)
	}
	if err := audit.RecordApprovalRequest(ctx, pending); err != nil {
		t.Fatalf("audit request: %v", err)
	}
	recovered, err := orchestrator.RecoverPendingInScope(ctx, scope)
	if err != nil || len(recovered) != 0 || adapter.applies.Load() != 0 {
		t.Fatalf("pending recovered=%d err=%v applies=%d", len(recovered), err, adapter.applies.Load())
	}

	if _, err := approvals.Approve(ctx, scope, action.CommandID, "orchestrator",
		enforcement.ApprovalRequest{Approved: true, Note: "self"}); !errors.Is(err, enforcement.ErrApprovalInvalid) {
		t.Fatalf("self approval err=%v want ErrApprovalInvalid", err)
	}
	first, err := approvals.Approve(ctx, scope, action.CommandID, "operator-a",
		enforcement.ApprovalRequest{Approved: true, Note: "first approval", ChangeTicket: "CHG-1"})
	if err != nil || first.Approval.State != enforcement.ApprovalPending || len(first.Approvals) != 1 {
		t.Fatalf("first approval command=%+v err=%v", first, err)
	}
	if first.Approvals[0].SingleOperator {
		t.Fatal("dual review first approval must not be marked single operator")
	}
	replay, err := approvals.Approve(ctx, scope, action.CommandID, "operator-a",
		enforcement.ApprovalRequest{Approved: true, Note: "first approval", ChangeTicket: "CHG-1"})
	if err != nil || len(replay.Approvals) != 1 || replay.Approval.State != enforcement.ApprovalPending {
		t.Fatalf("same approver replay command=%+v err=%v", replay, err)
	}
	if _, err := approvals.Approve(ctx, scope, action.CommandID, "operator-a",
		enforcement.ApprovalRequest{Approved: false, Note: "changed mind"}); !errors.Is(err, enforcement.ErrApprovalConflict) {
		t.Fatalf("conflicting approver decision err=%v want ErrApprovalConflict", err)
	}
	recovered, err = orchestrator.RecoverPendingInScope(ctx, scope)
	if err != nil || len(recovered) != 0 || adapter.applies.Load() != 0 {
		t.Fatalf("partial approval executed: recovered=%d err=%v applies=%d", len(recovered), err, adapter.applies.Load())
	}

	approved, err := approvals.Approve(ctx, scope, action.CommandID, "operator-b",
		enforcement.ApprovalRequest{Approved: true, Note: "second approval"})
	if err != nil || approved.Approval.State != enforcement.ApprovalApproved || approved.State != enforcement.StateApproved {
		t.Fatalf("second approval command=%+v err=%v", approved, err)
	}
	if !strings.Contains(approved.Approval.ApprovedBy, "operator-a") ||
		!strings.Contains(approved.Approval.ApprovedBy, "operator-b") ||
		approved.Approval.EffectiveFrom.IsZero() || approved.Approval.EffectiveUntil.IsZero() {
		t.Fatalf("approved metadata=%+v", approved.Approval)
	}
	recovered, err = orchestrator.RecoverPendingInScope(ctx, scope)
	if err != nil || len(recovered) != 1 || recovered[0].State != enforcement.StateSucceeded || adapter.applies.Load() != 1 {
		t.Fatalf("approved execution recovered=%+v err=%v applies=%d", recovered, err, adapter.applies.Load())
	}
	unaudited, err := store.ListUnauditedTerminal(ctx, scope, 10)
	if err != nil || len(unaudited) != 1 || unaudited[0].Action.CommandID != action.CommandID {
		t.Fatalf("unaudited terminal=%+v err=%v", unaudited, err)
	}
	if err := audit.RecordCommand(ctx, recovered[0]); err != nil {
		t.Fatalf("audit command: %v", err)
	}
	unaudited, err = store.ListUnauditedTerminal(ctx, scope, 10)
	if err != nil || len(unaudited) != 0 {
		t.Fatalf("terminal audit not cleared: %+v err=%v", unaudited, err)
	}

	queryStore := query.NewPostgresStore(pool, nil)
	verification, err := queryStore.VerifyAuditChain(ctx, query.Scope{
		TenantID: scope.TenantID, RegionID: scope.RegionID})
	if err != nil || !verification.Valid {
		t.Fatalf("audit chain verification=%+v err=%v", verification, err)
	}
	var approvalRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM action_approval
		WHERE tenant_id = $1 AND region_id = $2`,
		scope.TenantID, scope.RegionID).Scan(&approvalRows); err != nil {
		t.Fatalf("count approval rows: %v", err)
	}
	if approvalRows != 0 {
		// 应用角色未设置租户作用域时必须看不到任何审批记录（RLS 生效）。
		t.Fatalf("unscoped approval rows visible: %d", approvalRows)
	}
}

func TestPostgresApprovalRejectAndExpiryGate_STD_ENF_001_9(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	ctx := context.Background()
	seedPending := func(t *testing.T, scope enforcement.CommandScope, adapter *countingAdapter,
		store *enforcement.PostgresCommandStore, orchestrator *enforcement.Orchestrator,
		approval enforcement.Approval) (enforcement.Action, enforcement.Command) {
		t.Helper()
		action := persistentAction(scope)
		action.DeviceIDHash = strings.Repeat("ef", 32)
		action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
		pending, err := orchestrator.SubmitApproval(action, approval)
		if err != nil {
			t.Fatalf("submit pending: %v", err)
		}
		return action, pending
	}
	newRuntime := func(t *testing.T) (*countingAdapter, *enforcement.PostgresCommandStore,
		*enforcement.Orchestrator, *enforcement.ApprovalService, enforcement.ApprovalPolicy) {
		adapter := &countingAdapter{Simulator: enforcement.NewSimulator()}
		store := enforcement.NewPostgresCommandStore(pool)
		orchestrator := enforcement.NewOrchestrator(adapter,
			enforcement.WithPersistentCommandStore(store),
			enforcement.WithWorkerID("approval-expiry"),
			enforcement.WithCommandLease(2*time.Second))
		policy := enforcement.ApprovalPolicy{
			ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 2,
		}
		service := enforcement.NewApprovalService(
			store, orchestrator, enforcement.NewPostgresAuditWriter(pool), policy, nil)
		return adapter, store, orchestrator, service, policy
	}

	t.Run("rejected action never executes", func(t *testing.T) {
		scope := randomCommandScope(t)
		adapter, _, orchestrator, service, policy := newRuntime(t)
		action, _ := seedPending(t, scope, adapter, enforcement.NewPostgresCommandStore(pool),
			orchestrator, enforcement.ApprovalMetadata(true, policy, time.Now().UTC()))
		rejected, err := service.Approve(ctx, scope, action.CommandID, "operator-a",
			enforcement.ApprovalRequest{Approved: false, Note: "拒绝阻断"})
		if err != nil || rejected.State != enforcement.StateRejected || rejected.Approval.State != enforcement.ApprovalRejected {
			t.Fatalf("reject command=%+v err=%v", rejected, err)
		}
		recovered, err := orchestrator.RecoverPendingInScope(ctx, scope)
		if err != nil || len(recovered) != 0 || adapter.applies.Load() != 0 {
			t.Fatalf("rejected action executed: recovered=%d err=%v applies=%d", len(recovered), err, adapter.applies.Load())
		}
		if _, err := service.Approve(ctx, scope, action.CommandID, "operator-b",
			enforcement.ApprovalRequest{Approved: true, Note: "try again"}); !errors.Is(err, enforcement.ErrApprovalConflict) {
			t.Fatalf("approve rejected action err=%v want ErrApprovalConflict", err)
		}
	})

	t.Run("pending approval past deadline expires and never executes", func(t *testing.T) {
		scope := randomCommandScope(t)
		adapter, _, orchestrator, service, _ := newRuntime(t)
		approval := enforcement.Approval{
			Required: true, State: enforcement.ApprovalPending, RequiredApprovals: 2,
			RequestedAt: time.Now().UTC().Add(-2 * time.Hour),
			ExpiresAt:   time.Now().UTC().Add(-time.Hour),
		}
		action, _ := seedPending(t, scope, adapter, enforcement.NewPostgresCommandStore(pool), orchestrator, approval)
		processed, err := service.Expire(ctx, scope)
		if err != nil || len(processed) != 1 || processed[0].Approval.State != enforcement.ApprovalExpired ||
			processed[0].State != enforcement.StateRejected {
			t.Fatalf("expired processed=%+v err=%v", processed, err)
		}
		recovered, err := orchestrator.RecoverPendingInScope(ctx, scope)
		if err != nil || len(recovered) != 0 || adapter.applies.Load() != 0 {
			t.Fatalf("expired action executed: recovered=%d err=%v applies=%d", len(recovered), err, adapter.applies.Load())
		}
		stored, found, err := enforcement.NewPostgresCommandStore(pool).Get(ctx, scope, action.CommandID)
		if err != nil || !found || stored.State != enforcement.StateRejected || stored.Approval.State != enforcement.ApprovalExpired {
			t.Fatalf("stored expired command=%+v found=%v err=%v", stored, found, err)
		}
	})

	t.Run("approved action whose effective window elapsed never executes", func(t *testing.T) {
		scope := randomCommandScope(t)
		adapter, _, orchestrator, service, policy := newRuntime(t)
		action, _ := seedPending(t, scope, adapter, enforcement.NewPostgresCommandStore(pool),
			orchestrator, enforcement.ApprovalMetadata(true, policy, time.Now().UTC()))
		approved, err := service.Approve(ctx, scope, action.CommandID, "operator-a",
			enforcement.ApprovalRequest{Approved: true, Note: "approve once"})
		if err != nil || approved.Approval.State != enforcement.ApprovalPending {
			t.Fatalf("first approve=%+v err=%v", approved, err)
		}
		// 使用单人替代策略提交第二次审批，模拟审批完成后生效窗口已过期。
		singleService := enforcement.NewApprovalService(
			enforcement.NewPostgresCommandStore(pool), orchestrator,
			enforcement.NewPostgresAuditWriter(pool),
			enforcement.ApprovalPolicy{ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 1, SingleOperatorMode: true},
			nil)
		final, err := singleService.Approve(ctx, scope, action.CommandID, "operator-b",
			enforcement.ApprovalRequest{Approved: true, Note: "second approve", ChangeTicket: "CHG-EXP-1"})
		if err != nil || final.Approval.State != enforcement.ApprovalApproved {
			t.Fatalf("second approve=%+v err=%v", final, err)
		}
		execApprovalScoped(t, pool, scope, `UPDATE action SET effective_from = now() - interval '2 hours',
			effective_until = now() - interval '1 hour' WHERE action_id = $1`, action.CommandID)
		recovered, err := orchestrator.RecoverPendingInScope(ctx, scope)
		if err != nil || len(recovered) != 0 || adapter.applies.Load() != 0 {
			t.Fatalf("expired window action executed: recovered=%d err=%v applies=%d", len(recovered), err, adapter.applies.Load())
		}
		processed, err := service.Expire(ctx, scope)
		if err != nil || len(processed) != 1 || processed[0].Approval.State != enforcement.ApprovalExpired {
			t.Fatalf("window expiry processed=%+v err=%v", processed, err)
		}
	})

	t.Run("effective action rolls back automatically after window expiry", func(t *testing.T) {
		scope := randomCommandScope(t)
		adapter, _, orchestrator, service, policy := newRuntime(t)
		singlePolicy := enforcement.ApprovalPolicy{
			ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 1, SingleOperatorMode: true,
		}
		action, _ := seedPending(t, scope, adapter, enforcement.NewPostgresCommandStore(pool),
			orchestrator, enforcement.ApprovalMetadata(true, singlePolicy, time.Now().UTC()))
		singleService := enforcement.NewApprovalService(
			enforcement.NewPostgresCommandStore(pool), orchestrator,
			enforcement.NewPostgresAuditWriter(pool), singlePolicy, nil)
		if _, err := singleService.Approve(ctx, scope, action.CommandID, "operator-a",
			enforcement.ApprovalRequest{Approved: true, Note: "single"}); !errors.Is(err, enforcement.ErrApprovalInvalid) {
			t.Fatalf("single operator approval without change ticket err=%v", err)
		}
		approved, err := singleService.Approve(ctx, scope, action.CommandID, "operator-a",
			enforcement.ApprovalRequest{Approved: true, Note: "single", ChangeTicket: "CHG-EXP-2"})
		if err != nil || approved.Approval.State != enforcement.ApprovalApproved {
			t.Fatalf("single operator approve=%+v err=%v", approved, err)
		}
		if len(approved.Approvals) != 1 || !approved.Approvals[0].SingleOperator ||
			approved.Approvals[0].ChangeTicket != "CHG-EXP-2" {
			t.Fatalf("single operator approval record=%+v", approved.Approvals)
		}
		recovered, err := orchestrator.RecoverPendingInScope(ctx, scope)
		if err != nil || len(recovered) != 1 || recovered[0].State != enforcement.StateSucceeded {
			t.Fatalf("effective recover=%+v err=%v", recovered, err)
		}
		if len(adapter.State(action.DeviceIDHash)) != 1 {
			t.Fatalf("effective state entries=%+v", adapter.State(action.DeviceIDHash))
		}
		execApprovalScoped(t, pool, scope, `UPDATE action SET effective_from = now() - interval '2 hours',
			effective_until = now() - interval '1 hour' WHERE action_id = $1`, action.CommandID)
		processed, err := service.Expire(ctx, scope)
		if err != nil || len(processed) != 1 || processed[0].State != enforcement.StateRolledBack {
			t.Fatalf("effective expiry processed=%+v err=%v", processed, err)
		}
		if len(adapter.State(action.DeviceIDHash)) != 0 {
			t.Fatalf("expired effective action not rolled back: %+v", adapter.State(action.DeviceIDHash))
		}
		stored, found, err := enforcement.NewPostgresCommandStore(pool).Get(ctx, scope, action.CommandID)
		if err != nil || !found || stored.State != enforcement.StateRolledBack {
			t.Fatalf("stored expired effective command=%+v found=%v err=%v", stored, found, err)
		}
		_ = policy
	})
}

func TestPostgresApprovalRLSIsolation_STD_DATA_001(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scopeA := randomCommandScope(t)
	scopeB := randomCommandScope(t)
	ctx := context.Background()
	adapter := &countingAdapter{Simulator: enforcement.NewSimulator()}
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithWorkerID("approval-rls"),
		enforcement.WithCommandLease(2*time.Second))
	policy := enforcement.ApprovalPolicy{
		ApprovalTTL: time.Hour, EffectiveWindow: time.Hour, RequiredApprovers: 1, SingleOperatorMode: true,
	}
	service := enforcement.NewApprovalService(
		store, orchestrator, enforcement.NewPostgresAuditWriter(pool), policy, nil)
	action := persistentAction(scopeA)
	pending, err := orchestrator.SubmitApproval(action, enforcement.ApprovalMetadata(true, policy, time.Now().UTC()))
	if err != nil {
		t.Fatalf("submit pending: %v", err)
	}
	if _, err := service.Approve(ctx, scopeB, action.CommandID, "operator-b",
		enforcement.ApprovalRequest{Approved: true, Note: "cross tenant", ChangeTicket: "CHG-X"}); !errors.Is(err, enforcement.ErrCommandNotFound) {
		t.Fatalf("cross tenant approval err=%v want ErrCommandNotFound", err)
	}
	approved, err := service.Approve(ctx, scopeA, action.CommandID, "operator-a",
		enforcement.ApprovalRequest{Approved: true, Note: "same tenant", ChangeTicket: "CHG-A"})
	if err != nil || approved.Approval.State != enforcement.ApprovalApproved {
		t.Fatalf("same tenant approval=%+v err=%v", approved, err)
	}
	_ = pending
	execApprovalScoped(t, pool, scopeA, `SELECT count(*) FROM action_approval WHERE action_id = $1`, approved.RecordID)
}

func execApprovalScoped(
	t *testing.T, pool *pgxpool.Pool, scope enforcement.CommandScope, statement string, args ...any,
) {
	t.Helper()
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin scoped tx: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('tcgp.tenant_id', $1, true),
		set_config('tcgp.region_id', $2, true)`, scope.TenantID, scope.RegionID); err != nil {
		t.Fatalf("set scope: %v", err)
	}
	if _, err := tx.Exec(ctx, statement, args...); err != nil {
		t.Fatalf("exec scoped sql: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit scoped tx: %v", err)
	}
}
