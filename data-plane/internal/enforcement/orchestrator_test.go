package enforcement_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

type orchestratorFixture struct {
	store        *enforcement.MemoryCommandStore
	deadLetters  *enforcement.MemoryDeadLetterQueue
	alerter      *enforcement.MemoryAlerter
	orchestrator *enforcement.Orchestrator
	delays       []time.Duration
}

func newOrchestratorFixture(t *testing.T, adapter enforcement.Adapter, options ...enforcement.OrchestratorOption) *orchestratorFixture {
	t.Helper()
	fixture := &orchestratorFixture{
		store:       enforcement.NewMemoryCommandStore(),
		deadLetters: enforcement.NewMemoryDeadLetterQueue(16),
		alerter:     enforcement.NewMemoryAlerter(),
	}
	base := []enforcement.OrchestratorOption{
		enforcement.WithCommandStore(fixture.store),
		enforcement.WithDeadLetterQueue(fixture.deadLetters),
		enforcement.WithAlerter(fixture.alerter),
		enforcement.WithOrchestratorClock(func() time.Time { return fixedTime }),
		enforcement.WithSleeper(func(_ context.Context, delay time.Duration) error {
			fixture.delays = append(fixture.delays, delay)
			return nil
		}),
		enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }),
	}
	fixture.orchestrator = enforcement.NewOrchestrator(adapter, append(base, options...)...)
	return fixture
}

// flakyAdapter 让前 remaining 次 Apply 失败，其余调用委托给模拟器，
// 避免失败注入同时作用于快照回读，使重试次数与退避断言保持确定。
type flakyAdapter struct {
	*enforcement.Simulator
	remaining int
	kind      enforcement.ErrorKind
	applies   int
}

func (a *flakyAdapter) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	a.applies++
	if a.remaining <= 0 {
		return a.Simulator.Apply(ctx, action)
	}
	a.remaining--
	err := injectedError(a.kind)
	return enforcement.ExecutionResult{
		CommandID:    action.CommandID,
		DeviceIDHash: action.DeviceIDHash,
		ActionType:   action.ActionType,
		Status:       enforcement.StatusFailed,
		ErrorKind:    a.kind,
		Message:      err.Error(),
		AppliedAt:    fixedTime,
	}, err
}

func injectedError(kind enforcement.ErrorKind) error {
	switch kind {
	case enforcement.ErrorKindTimeout:
		return enforcement.ErrConnectTimeout
	case enforcement.ErrorKindAuth:
		return enforcement.ErrAuthFailed
	case enforcement.ErrorKindRejected:
		return enforcement.ErrCommandRejected
	default:
		return errors.New("injected failure")
	}
}

// mismatchedReadbackAdapter 模拟设备未真正生效：回读始终隐藏指定 ACL 项。
type mismatchedReadbackAdapter struct {
	*enforcement.Simulator
	hide             enforcement.ACLEntry
	rollbackErr      error
	rollbackCalls    int
	rollbackSnapshot []enforcement.ACLEntry
}

func (a *mismatchedReadbackAdapter) Readback(ctx context.Context, deviceIDHash string) ([]enforcement.ACLEntry, error) {
	entries, err := a.Simulator.Readback(ctx, deviceIDHash)
	if err != nil {
		return nil, err
	}
	filtered := make([]enforcement.ACLEntry, 0, len(entries))
	for _, entry := range entries {
		if entry != a.hide {
			filtered = append(filtered, entry)
		}
	}
	return filtered, nil
}

func (a *mismatchedReadbackAdapter) Rollback(ctx context.Context, action enforcement.Action, snapshot []enforcement.ACLEntry) error {
	a.rollbackCalls++
	if snapshot == nil {
		a.rollbackSnapshot = nil
	} else {
		a.rollbackSnapshot = append(make([]enforcement.ACLEntry, 0, len(snapshot)), snapshot...)
	}
	if a.rollbackErr != nil {
		return a.rollbackErr
	}
	return a.Simulator.Rollback(ctx, action, snapshot)
}

// blockingAdapter 在首次 Apply 时阻塞，用于观察 RUNNING 状态。
type blockingAdapter struct {
	*enforcement.Simulator
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (a *blockingAdapter) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	a.once.Do(func() { close(a.started) })
	select {
	case <-a.release:
		return a.Simulator.Apply(ctx, action)
	case <-ctx.Done():
		return enforcement.ExecutionResult{}, ctx.Err()
	}
}

func submitAndProcess(t *testing.T, fixture *orchestratorFixture) (enforcement.Command, error) {
	t.Helper()
	command, err := fixture.orchestrator.Submit(baseAction())
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	return fixture.orchestrator.Process(context.Background(), command.Action.CommandID)
}

func TestSubmitIsIdempotent(t *testing.T) {
	simulator := newSimulator()
	fixture := newOrchestratorFixture(t, simulator)
	action := baseAction()

	first, err := fixture.orchestrator.Submit(action)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if first.State != enforcement.StatePending {
		t.Fatalf("state = %s, want PENDING", first.State)
	}
	if first.Action.CommandID == "" {
		t.Fatal("submit must derive command id")
	}

	second, err := fixture.orchestrator.Submit(action)
	if err != nil {
		t.Fatalf("submit again: %v", err)
	}
	if second.Action.CommandID != first.Action.CommandID || second.State != enforcement.StatePending {
		t.Fatalf("duplicate submit returned %+v", second)
	}
	if len(fixture.store.List()) != 1 {
		t.Fatalf("duplicate submit created %d commands", len(fixture.store.List()))
	}

	processed, err := fixture.orchestrator.Process(context.Background(), first.Action.CommandID)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if processed.State != enforcement.StateSucceeded || processed.Attempts != 1 {
		t.Fatalf("unexpected command: %+v", processed)
	}
	if entries := simulator.State(testDevice); len(entries) != 1 {
		t.Fatalf("device state = %+v, want one entry", entries)
	}

	resubmitted, err := fixture.orchestrator.Submit(action)
	if err != nil {
		t.Fatalf("resubmit: %v", err)
	}
	if resubmitted.State != enforcement.StateSucceeded || resubmitted.Attempts != 1 {
		t.Fatalf("resubmit after success = %+v", resubmitted)
	}
	if _, err := fixture.orchestrator.Process(context.Background(), first.Action.CommandID); err != nil {
		t.Fatalf("reprocess terminal command: %v", err)
	}
	if entries := simulator.State(testDevice); len(entries) != 1 {
		t.Fatalf("duplicate dispatch changed device state: %+v", entries)
	}
}

func TestSubmitRejectsInvalidAction(t *testing.T) {
	fixture := newOrchestratorFixture(t, newSimulator())
	if _, err := fixture.orchestrator.Submit(enforcement.Action{}); !errors.Is(err, enforcement.ErrInvalidAction) {
		t.Fatalf("err = %v, want ErrInvalidAction", err)
	}
	if commands := fixture.store.List(); len(commands) != 0 {
		t.Fatalf("invalid action persisted %d commands", len(commands))
	}
}

func TestRetryWithBackoffSucceedsAfterTransientFailures(t *testing.T) {
	simulator := newSimulator()
	adapter := &flakyAdapter{Simulator: simulator, remaining: 3, kind: enforcement.ErrorKindTimeout}
	fixture := newOrchestratorFixture(t, adapter)

	command, err := submitAndProcess(t, fixture)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if command.State != enforcement.StateSucceeded || command.Attempts != 4 {
		t.Fatalf("unexpected command: %+v", command)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	if len(fixture.delays) != len(want) {
		t.Fatalf("delays = %v, want %v", fixture.delays, want)
	}
	for index := range want {
		if fixture.delays[index] != want[index] {
			t.Fatalf("delays[%d] = %s, want %s", index, fixture.delays[index], want[index])
		}
	}
	if len(fixture.deadLetters.List()) != 0 {
		t.Fatalf("successful retry must not dead-letter: %+v", fixture.deadLetters.List())
	}
}

func TestRetryExhaustionEntersDeadLetterQueue(t *testing.T) {
	simulator := newSimulator()
	adapter := &flakyAdapter{Simulator: simulator, remaining: 100, kind: enforcement.ErrorKindTimeout}
	fixture := newOrchestratorFixture(t, adapter,
		enforcement.WithMaxAttempts(3),
		enforcement.WithBaseBackoff(10*time.Millisecond),
	)

	command, err := submitAndProcess(t, fixture)
	if !errors.Is(err, enforcement.ErrCommandFailed) {
		t.Fatalf("err = %v, want ErrCommandFailed", err)
	}
	if command.State != enforcement.StateFailed || command.Attempts != 3 {
		t.Fatalf("unexpected command: %+v", command)
	}
	wantDelays := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond}
	if len(fixture.delays) != len(wantDelays) {
		t.Fatalf("delays = %v, want %v", fixture.delays, wantDelays)
	}
	for index := range wantDelays {
		if fixture.delays[index] != wantDelays[index] {
			t.Fatalf("delays[%d] = %s, want %s", index, fixture.delays[index], wantDelays[index])
		}
	}

	deadLetters := fixture.deadLetters.List()
	if len(deadLetters) != 1 {
		t.Fatalf("dead letters = %+v", deadLetters)
	}
	if deadLetters[0].CommandID != command.Action.CommandID ||
		deadLetters[0].Reason != "retry attempts exhausted" ||
		deadLetters[0].Attempts != 3 {
		t.Fatalf("unexpected dead letter: %+v", deadLetters[0])
	}

	alerts := fixture.alerter.Alerts()
	if len(alerts) != 1 || alerts[0].Kind != enforcement.AlertExecutionFailed {
		t.Fatalf("alerts = %+v", alerts)
	}
}

func TestNonRetryableFailureSkipsBackoff(t *testing.T) {
	simulator := newSimulator()
	adapter := &flakyAdapter{Simulator: simulator, remaining: 100, kind: enforcement.ErrorKindAuth}
	fixture := newOrchestratorFixture(t, adapter)

	command, err := submitAndProcess(t, fixture)
	if !errors.Is(err, enforcement.ErrCommandFailed) {
		t.Fatalf("err = %v, want ErrCommandFailed", err)
	}
	if command.State != enforcement.StateFailed || command.Attempts != 1 {
		t.Fatalf("unexpected command: %+v", command)
	}
	if len(fixture.delays) != 0 {
		t.Fatalf("non-retryable failure must not backoff: %v", fixture.delays)
	}
	deadLetters := fixture.deadLetters.List()
	if len(deadLetters) != 1 || deadLetters[0].Reason != "non-retryable AUTH_FAILED" {
		t.Fatalf("dead letters = %+v", deadLetters)
	}
}

func TestDefaultJitterStaysWithinTwentyPercent(t *testing.T) {
	simulator := newSimulator()
	adapter := &flakyAdapter{Simulator: simulator, remaining: 100, kind: enforcement.ErrorKindTimeout}
	var delays []time.Duration
	orchestrator := enforcement.NewOrchestrator(adapter,
		enforcement.WithMaxAttempts(5),
		enforcement.WithBaseBackoff(100*time.Millisecond),
		enforcement.WithSleeper(func(_ context.Context, delay time.Duration) error {
			delays = append(delays, delay)
			return nil
		}),
	)

	command, err := orchestrator.Submit(baseAction())
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if _, err := orchestrator.Process(context.Background(), command.Action.CommandID); !errors.Is(err, enforcement.ErrCommandFailed) {
		t.Fatalf("err = %v, want ErrCommandFailed", err)
	}
	if len(delays) != 4 {
		t.Fatalf("delays = %v, want 4 entries", delays)
	}
	for index, delay := range delays {
		base := 100 * time.Millisecond << uint(index)
		minimum := base * 8 / 10
		maximum := base * 12 / 10
		if delay < minimum || delay > maximum {
			t.Fatalf("delay[%d] = %s, want within [%s, %s]", index, delay, minimum, maximum)
		}
	}
}

func TestRunningStateIsObservable(t *testing.T) {
	simulator := newSimulator()
	adapter := &blockingAdapter{
		Simulator: simulator,
		started:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	fixture := newOrchestratorFixture(t, adapter)
	command, err := fixture.orchestrator.Submit(baseAction())
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, processErr := fixture.orchestrator.Process(context.Background(), command.Action.CommandID)
		done <- processErr
	}()

	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("apply did not start")
	}
	running, ok := fixture.orchestrator.Command(command.Action.CommandID)
	if !ok || running.State != enforcement.StateRunning || running.Attempts != 1 {
		t.Fatalf("command while blocked = %+v", running)
	}

	close(adapter.release)
	if err := <-done; err != nil {
		t.Fatalf("process: %v", err)
	}
	final, _ := fixture.orchestrator.Command(command.Action.CommandID)
	if final.State != enforcement.StateSucceeded {
		t.Fatalf("final state = %s, want SUCCEEDED", final.State)
	}
}

// STD-ENF-001 §7/9：已审批动作执行中因进程取消暂停时保留 APPROVED，重启后可继续恢复执行。
func TestPausePreservesApprovedStateAndRecovers(t *testing.T) {
	adapter := &blockingAdapter{
		Simulator: newSimulator(),
		started:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	fixture := newOrchestratorFixture(t, adapter, enforcement.WithMaxAttempts(3))
	action := enforcement.NormalizeAction(baseAction(), fixedTime)
	action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	fixture.store.Save(enforcement.Command{
		Action: action,
		State:  enforcement.StateApproved,
		Approval: enforcement.Approval{
			Required:          true,
			State:             enforcement.ApprovalApproved,
			RequiredApprovals: 1,
			ApprovedBy:        "operator-a",
			ApprovedAt:        fixedTime,
			EffectiveFrom:     fixedTime.Add(-time.Minute),
			EffectiveUntil:    fixedTime.Add(time.Hour),
		},
		CreatedAt: fixedTime,
		UpdatedAt: fixedTime,
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := fixture.orchestrator.Process(ctx, action.CommandID)
		done <- err
	}()
	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("apply did not start")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("process error = %v, want context.Canceled", err)
	}
	// cancel 后 pause 写回的内存存储必须仍为 APPROVED，而不是 PENDING。
	paused, ok := fixture.store.Get(action.CommandID)
	if !ok || paused.State != enforcement.StateApproved ||
		paused.Approval.State != enforcement.ApprovalApproved || paused.Attempts != 1 {
		t.Fatalf("paused command = %+v, want APPROVED with attempts=1", paused)
	}

	close(adapter.release)
	recovered, err := fixture.orchestrator.Process(context.Background(), action.CommandID)
	if err != nil || recovered.State != enforcement.StateSucceeded || recovered.Attempts != 2 {
		t.Fatalf("recovered command = %+v err=%v, want SUCCEEDED attempts=2", recovered, err)
	}
}

func TestReadbackMismatchCompensatesAndAlerts(t *testing.T) {
	simulator := newSimulator()
	adapter := &mismatchedReadbackAdapter{
		Simulator: simulator,
		hide:      enforcement.ACLEntry{Action: "DENY", Value: "192.0.2.0/24"},
	}
	fixture := newOrchestratorFixture(t, adapter)

	command, err := submitAndProcess(t, fixture)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if command.State != enforcement.StateRolledBack || command.LastError != "readback mismatch" {
		t.Fatalf("unexpected command: %+v", command)
	}
	if adapter.rollbackCalls != 1 {
		t.Fatalf("rollback calls = %d, want 1", adapter.rollbackCalls)
	}
	if adapter.rollbackSnapshot == nil || len(adapter.rollbackSnapshot) != 0 {
		t.Fatalf("rollback snapshot = %+v, want empty snapshot", adapter.rollbackSnapshot)
	}
	if entries := simulator.State(testDevice); len(entries) != 0 {
		t.Fatalf("device state after rollback = %+v", entries)
	}
	alerts := fixture.alerter.Alerts()
	if len(alerts) != 1 || alerts[0].Kind != enforcement.AlertRolledBack {
		t.Fatalf("alerts = %+v", alerts)
	}
	if len(fixture.deadLetters.List()) != 0 {
		t.Fatalf("rolled back command must not dead-letter: %+v", fixture.deadLetters.List())
	}
}

func TestCompensationFailureFailsAndAlerts(t *testing.T) {
	simulator := newSimulator()
	adapter := &mismatchedReadbackAdapter{
		Simulator:   simulator,
		hide:        enforcement.ACLEntry{Action: "DENY", Value: "192.0.2.0/24"},
		rollbackErr: errors.New("device offline"),
	}
	fixture := newOrchestratorFixture(t, adapter)

	command, err := submitAndProcess(t, fixture)
	if !errors.Is(err, enforcement.ErrCompensationFailed) {
		t.Fatalf("err = %v, want ErrCompensationFailed", err)
	}
	if command.State != enforcement.StateFailed {
		t.Fatalf("state = %s, want FAILED", command.State)
	}
	deadLetters := fixture.deadLetters.List()
	if len(deadLetters) != 1 || deadLetters[0].Reason != "COMPENSATION_FAILED" {
		t.Fatalf("dead letters = %+v", deadLetters)
	}
	alerts := fixture.alerter.Alerts()
	if len(alerts) != 1 || alerts[0].Kind != enforcement.AlertRollbackFailed {
		t.Fatalf("alerts = %+v", alerts)
	}
}

func TestRecoverPendingResumesAfterOutage(t *testing.T) {
	simulator := newSimulator()
	simulator.InjectFault(testDevice, enforcement.FaultTimeout, 0)

	store := enforcement.NewMemoryCommandStore()
	deadLetters := enforcement.NewMemoryDeadLetterQueue(4)
	alerter := enforcement.NewMemoryAlerter()
	enteredBackoff := make(chan struct{}, 1)
	orchestrator := enforcement.NewOrchestrator(simulator,
		enforcement.WithCommandStore(store),
		enforcement.WithDeadLetterQueue(deadLetters),
		enforcement.WithAlerter(alerter),
		enforcement.WithOrchestratorClock(func() time.Time { return fixedTime }),
		enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }),
		enforcement.WithSleeper(func(ctx context.Context, _ time.Duration) error {
			select {
			case enteredBackoff <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return ctx.Err()
		}),
	)

	command, err := orchestrator.Submit(baseAction())
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, processErr := orchestrator.Process(ctx, command.Action.CommandID)
		done <- processErr
	}()

	select {
	case <-enteredBackoff:
	case <-time.After(time.Second):
		t.Fatal("process did not enter backoff")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("process err = %v, want context.Canceled", err)
	}

	paused, _ := orchestrator.Command(command.Action.CommandID)
	if paused.State != enforcement.StatePending || paused.Attempts != 1 {
		t.Fatalf("paused command = %+v", paused)
	}

	simulator.ClearFaults("")
	recovered, err := orchestrator.RecoverPending(context.Background())
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if len(recovered) != 1 || recovered[0].State != enforcement.StateSucceeded || recovered[0].Attempts != 2 {
		t.Fatalf("recovered commands = %+v", recovered)
	}
	if entries := simulator.State(testDevice); len(entries) != 1 {
		t.Fatalf("device state after recovery = %+v", entries)
	}
	if len(alerter.Alerts()) != 0 || deadLetters.Len() != 0 {
		t.Fatalf("recovery must not alert or dead-letter")
	}
}
