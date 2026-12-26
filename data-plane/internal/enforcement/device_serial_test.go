package enforcement_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

type concurrencyTrackingAdapter struct {
	*enforcement.Simulator
	delay     time.Duration
	active    atomic.Int32
	maxActive atomic.Int32
	applies   atomic.Int32
}

func (a *concurrencyTrackingAdapter) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	current := a.active.Add(1)
	recordMax(&a.maxActive, current)
	defer a.active.Add(-1)
	if a.delay > 0 {
		select {
		case <-time.After(a.delay):
		case <-ctx.Done():
			return enforcement.ExecutionResult{}, ctx.Err()
		}
	}
	a.applies.Add(1)
	return a.Simulator.Apply(ctx, action)
}

func recordMax(target *atomic.Int32, value int32) {
	for {
		previous := target.Load()
		if value <= previous || target.CompareAndSwap(previous, value) {
			return
		}
	}
}

type barrierAdapter struct {
	*enforcement.Simulator
	entered chan string
	release chan struct{}
}

func (a *barrierAdapter) Apply(ctx context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	select {
	case a.entered <- action.DeviceIDHash:
	case <-ctx.Done():
		return enforcement.ExecutionResult{}, ctx.Err()
	}
	select {
	case <-a.release:
	case <-ctx.Done():
		return enforcement.ExecutionResult{}, ctx.Err()
	}
	return a.Simulator.Apply(ctx, action)
}

// STD-ENF-001 §7：同设备动作必须串行执行，不得并发下发到同一设备。
func TestMemorySameDeviceActionsSerialize(t *testing.T) {
	adapter := &concurrencyTrackingAdapter{Simulator: newSimulator(), delay: 25 * time.Millisecond}
	fixture := newOrchestratorFixture(t, adapter)
	actions := []enforcement.Action{
		circuitActionWithTarget("192.0.2.1/32"),
		circuitActionWithTarget("192.0.2.2/32"),
	}
	commandIDs := make([]string, 0, len(actions))
	for _, action := range actions {
		command, err := fixture.orchestrator.Submit(action)
		if err != nil {
			t.Fatalf("submit action: %v", err)
		}
		commandIDs = append(commandIDs, command.Action.CommandID)
	}

	start := make(chan struct{})
	errs := make(chan error, len(commandIDs))
	var group sync.WaitGroup
	for _, commandID := range commandIDs {
		group.Add(1)
		go func(id string) {
			defer group.Done()
			<-start
			_, err := fixture.orchestrator.Process(context.Background(), id)
			errs <- err
		}(commandID)
	}
	close(start)
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("process action: %v", err)
		}
	}
	if adapter.applies.Load() != int32(len(commandIDs)) || adapter.maxActive.Load() != 1 {
		t.Fatalf("applies=%d maxActive=%d, want %d and 1",
			adapter.applies.Load(), adapter.maxActive.Load(), len(commandIDs))
	}
	for _, commandID := range commandIDs {
		command, ok := fixture.store.Get(commandID)
		if !ok || command.State != enforcement.StateSucceeded {
			t.Fatalf("command %s = %+v found=%t", commandID, command, ok)
		}
	}
}

// STD-ENF-001 §7：跨设备动作允许并行执行。
func TestMemoryCrossDeviceActionsRunInParallel(t *testing.T) {
	adapter := &barrierAdapter{
		Simulator: newSimulator(),
		entered:   make(chan string, 2),
		release:   make(chan struct{}),
	}
	fixture := newOrchestratorFixture(t, adapter)
	first := baseAction()
	second := baseAction()
	second.DeviceIDHash = strings.Repeat("b", 64)
	second.Target = "198.51.100.0/24"
	commandIDs := make([]string, 0, 2)
	for _, action := range []enforcement.Action{first, second} {
		command, err := fixture.orchestrator.Submit(action)
		if err != nil {
			t.Fatalf("submit action: %v", err)
		}
		commandIDs = append(commandIDs, command.Action.CommandID)
	}

	errs := make(chan error, len(commandIDs))
	for _, commandID := range commandIDs {
		go func(id string) {
			_, err := fixture.orchestrator.Process(context.Background(), id)
			errs <- err
		}(commandID)
	}
	for entered := 0; entered < len(commandIDs); entered++ {
		select {
		case <-adapter.entered:
		case <-time.After(2 * time.Second):
			t.Fatal("cross-device actions did not enter Apply in parallel")
		}
	}
	close(adapter.release)
	for range commandIDs {
		if err := <-errs; err != nil {
			t.Fatalf("process action: %v", err)
		}
	}
}

// STD-ENF-001 §7：等待同设备锁时遵守调用方超时，不阻塞其他命令或泄漏执行。
func TestMemoryDeviceLockHonorsContextTimeout(t *testing.T) {
	adapter := &blockingAdapter{
		Simulator: newSimulator(),
		started:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	fixture := newOrchestratorFixture(t, adapter)
	first, err := fixture.orchestrator.Submit(baseAction())
	if err != nil {
		t.Fatalf("submit first: %v", err)
	}
	secondAction := circuitActionWithTarget("192.0.2.128/25")
	second, err := fixture.orchestrator.Submit(secondAction)
	if err != nil {
		t.Fatalf("submit second: %v", err)
	}
	firstDone := make(chan error, 1)
	go func() {
		_, processErr := fixture.orchestrator.Process(context.Background(), first.Action.CommandID)
		firstDone <- processErr
	}()
	select {
	case <-adapter.started:
	case <-time.After(time.Second):
		t.Fatal("first action did not start")
	}
	waitCtx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	if _, err := fixture.orchestrator.Process(waitCtx, second.Action.CommandID); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second process err = %v, want DeadlineExceeded", err)
	}
	pending, ok := fixture.store.Get(second.Action.CommandID)
	if !ok || pending.State != enforcement.StatePending || pending.Attempts != 0 {
		t.Fatalf("second command while waiting lock = %+v", pending)
	}
	close(adapter.release)
	if err := <-firstDone; err != nil {
		t.Fatalf("first process: %v", err)
	}
	processed, err := fixture.orchestrator.Process(context.Background(), second.Action.CommandID)
	if err != nil || processed.State != enforcement.StateSucceeded {
		t.Fatalf("second process after release = %+v err=%v", processed, err)
	}
}

// STD-ENF-001 §7/8：PostgreSQL 租约同时作为设备维度分布式锁，跨设备互不阻塞。
func TestPostgresDeviceSerialClaimAndLeaseTakeover(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	ctx := context.Background()
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(enforcement.NewSimulator(),
		enforcement.WithPersistentCommandStore(store))

	first := persistentAction(scope)
	second := persistentAction(scope)
	second.Target = "192.0.2.128/25"
	second.IdempotencyKey = "integration-same-device-" + scope.TenantID
	second.CommandID = enforcement.CommandID(second.DeviceIDHash, second.ActionType, second.Target, second.RuleVersion)
	otherDevice := persistentAction(scope)
	otherDevice.DeviceIDHash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	otherDevice.IdempotencyKey = "integration-other-device-" + scope.TenantID
	otherDevice.CommandID = enforcement.CommandID(
		otherDevice.DeviceIDHash, otherDevice.ActionType, otherDevice.Target, otherDevice.RuleVersion)
	for _, action := range []enforcement.Action{first, second, otherDevice} {
		if _, err := orchestrator.Submit(action); err != nil {
			t.Fatalf("submit %s: %v", action.CommandID, err)
		}
	}

	if _, claimed, err := store.Claim(ctx, scope, first.CommandID, "worker-a", 60*time.Millisecond); err != nil || !claimed {
		t.Fatalf("claim first claimed=%t err=%v", claimed, err)
	}
	if _, claimed, err := store.Claim(ctx, scope, second.CommandID, "worker-b", time.Second); err != nil || claimed {
		t.Fatalf("same-device concurrent claim claimed=%t err=%v, want false", claimed, err)
	}
	if _, claimed, err := store.Claim(ctx, scope, otherDevice.CommandID, "worker-c", time.Second); err != nil || !claimed {
		t.Fatalf("other-device claim claimed=%t err=%v, want true", claimed, err)
	}

	time.Sleep(80 * time.Millisecond)
	if _, claimed, err := store.Claim(ctx, scope, second.CommandID, "worker-b", time.Second); err != nil || !claimed {
		t.Fatalf("takeover after lease expiry claimed=%t err=%v, want true", claimed, err)
	}
}

// STD-ENF-001 §7：ClaimPending 不得在同一设备仍有有效租约时领取第二个命令。
func TestPostgresClaimPendingSerializesSameDevice(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	ctx := context.Background()
	store := enforcement.NewPostgresCommandStore(pool)
	orchestrator := enforcement.NewOrchestrator(enforcement.NewSimulator(),
		enforcement.WithPersistentCommandStore(store))

	actions := make([]enforcement.Action, 2)
	for index := range actions {
		action := persistentAction(scope)
		action.Target = fmt.Sprintf("192.0.2.%d/32", index+1)
		action.IdempotencyKey = fmt.Sprintf("pending-serial-%s-%d", scope.TenantID, index)
		action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
		actions[index] = action
		if _, err := orchestrator.Submit(action); err != nil {
			t.Fatalf("submit %d: %v", index, err)
		}
	}
	first, claimed, err := store.ClaimPending(ctx, scope, "worker-a", time.Second)
	if err != nil || !claimed {
		t.Fatalf("claim pending claimed=%t err=%v", claimed, err)
	}
	if _, claimed, err := store.ClaimPending(ctx, scope, "worker-b", time.Second); err != nil || claimed {
		t.Fatalf("second ClaimPending on busy device claimed=%t err=%v, want false", claimed, err)
	}
	first.State = enforcement.StateSucceeded
	first.UpdatedAt = time.Now().UTC()
	if err := store.Finalize(ctx, &first, nil, nil); err != nil {
		t.Fatalf("finalize first command: %v", err)
	}
	second, claimed, err := store.ClaimPending(ctx, scope, "worker-b", time.Second)
	if err != nil || !claimed {
		t.Fatalf("ClaimPending after first terminal claimed=%t err=%v", claimed, err)
	}
	if second.Action.CommandID == first.Action.CommandID {
		t.Fatalf("expected next pending command after release, got %s", second.Action.CommandID)
	}
}

// STD-ENF-001 §7/§12：多副本并发恢复同设备多条命令时仅串行调用设备，全部最终生效。
func TestPostgresSameDeviceActionsSerializeAcrossWorkers(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	adapter := &concurrencyTrackingAdapter{Simulator: newSimulator(), delay: 8 * time.Millisecond}
	store := enforcement.NewPostgresCommandStore(pool)
	submitter := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithWorkerID("serial-submitter"),
		enforcement.WithCommandLease(5*time.Second))

	const commandCount = 10
	actions := make([]enforcement.Action, commandCount)
	for index := range actions {
		action := persistentAction(scope)
		action.DeviceIDHash = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
		action.Target = fmt.Sprintf("192.0.2.%d/32", index+1)
		action.IdempotencyKey = fmt.Sprintf("serial-worker-%s-%d", scope.TenantID, index)
		action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
		actions[index] = action
		if _, err := submitter.Submit(action); err != nil {
			t.Fatalf("submit %d: %v", index, err)
		}
	}
	newWorker := func(workerID string) *enforcement.Orchestrator {
		return enforcement.NewOrchestrator(adapter,
			enforcement.WithPersistentCommandStore(store),
			enforcement.WithWorkerID(workerID),
			enforcement.WithCommandLease(5*time.Second),
			enforcement.WithSleeper(func(context.Context, time.Duration) error { return nil }),
			enforcement.WithJitter(func(delay time.Duration) time.Duration { return delay }))
	}
	workers := []*enforcement.Orchestrator{newWorker("serial-a"), newWorker("serial-b")}
	var group sync.WaitGroup
	errs := make(chan error, len(workers))
	for _, worker := range workers {
		group.Add(1)
		go func(o *enforcement.Orchestrator) {
			defer group.Done()
			_, err := o.RecoverPendingInScope(context.Background(), scope)
			errs <- err
		}(worker)
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("recover: %v", err)
		}
	}
	if adapter.applies.Load() != commandCount || adapter.maxActive.Load() != 1 {
		t.Fatalf("applies=%d maxActive=%d, want %d and 1",
			adapter.applies.Load(), adapter.maxActive.Load(), commandCount)
	}
	for _, action := range actions {
		command, found, err := store.Get(context.Background(), scope, action.CommandID)
		if err != nil || !found || command.State != enforcement.StateSucceeded {
			t.Fatalf("command %s = %+v found=%t err=%v", action.CommandID, command, found, err)
		}
	}
}

// STD-ENF-001 §7：不同设备可被不同副本同时领取并并行执行。
func TestPostgresCrossDeviceActionsRunInParallel(t *testing.T) {
	pool := enforcementIntegrationPool(t)
	scope := randomCommandScope(t)
	adapter := &barrierAdapter{
		Simulator: newSimulator(),
		entered:   make(chan string, 2),
		release:   make(chan struct{}),
	}
	store := enforcement.NewPostgresCommandStore(pool)
	submitter := enforcement.NewOrchestrator(adapter,
		enforcement.WithPersistentCommandStore(store),
		enforcement.WithWorkerID("parallel-submitter"),
		enforcement.WithCommandLease(5*time.Second))
	devices := []string{
		"dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd",
		"eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
	}
	actions := make([]enforcement.Action, len(devices))
	for index, device := range devices {
		action := persistentAction(scope)
		action.DeviceIDHash = device
		action.Target = fmt.Sprintf("198.51.100.%d/32", index+1)
		action.IdempotencyKey = fmt.Sprintf("parallel-device-%s-%d", scope.TenantID, index)
		action.CommandID = enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
		actions[index] = action
		if _, err := submitter.Submit(action); err != nil {
			t.Fatalf("submit %d: %v", index, err)
		}
	}
	newWorker := func(workerID string) *enforcement.Orchestrator {
		return enforcement.NewOrchestrator(adapter,
			enforcement.WithPersistentCommandStore(store),
			enforcement.WithWorkerID(workerID),
			enforcement.WithCommandLease(5*time.Second))
	}
	errs := make(chan error, len(devices))
	for index := range devices {
		worker := newWorker(fmt.Sprintf("parallel-%d", index))
		go func(o *enforcement.Orchestrator) {
			_, err := o.RecoverPendingInScope(context.Background(), scope)
			errs <- err
		}(worker)
	}
	for entered := 0; entered < len(devices); entered++ {
		select {
		case <-adapter.entered:
		case <-time.After(10 * time.Second):
			t.Fatal("cross-device actions did not enter Apply in parallel")
		}
	}
	close(adapter.release)
	for range devices {
		if err := <-errs; err != nil {
			t.Fatalf("recover: %v", err)
		}
	}
	for _, action := range actions {
		command, found, err := store.Get(context.Background(), scope, action.CommandID)
		if err != nil || !found || command.State != enforcement.StateSucceeded {
			t.Fatalf("command %s = %+v found=%t err=%v", action.CommandID, command, found, err)
		}
	}
}
