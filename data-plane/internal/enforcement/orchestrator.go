package enforcement

import (
	"context"
	cryptorand "crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	mathrand "math/rand/v2"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	DefaultMaxAttempts        = 6
	DefaultBaseBackoff        = time.Second
	DefaultDeadLetterCapacity = 1000
	DefaultCommandLease       = 30 * time.Second
)

var ErrCommandFailed = errors.New("orchestrator: command failed")
var ErrCompensationFailed = errors.New("orchestrator: compensation failed")

type Sleeper func(ctx context.Context, delay time.Duration) error
type Jitter func(delay time.Duration) time.Duration

type Orchestrator struct {
	adapter          Adapter
	store            CommandStore
	persistent       PersistentCommandStore
	deadLetters      DeadLetterQueue
	alerter          Alerter
	snapshotRecorder PreCommandSnapshotRecorder
	breaker          *CircuitBreaker
	stats            *Stats
	now              func() time.Time
	sleeper          Sleeper
	jitter           Jitter
	maxAttempts      int
	baseBackoff      time.Duration
	commandLease     time.Duration
	workerID         string
	scopesMu         sync.RWMutex
	scopes           map[string]CommandScope
	deviceLocksMu    sync.Mutex
	deviceLocks      map[string]chan struct{}
}

type OrchestratorOption func(*Orchestrator)

func WithCommandStore(store CommandStore) OrchestratorOption {
	return func(o *Orchestrator) {
		if store != nil {
			o.store = store
		}
	}
}

// WithPersistentCommandStore 启用跨进程共享的命令存储。
func WithPersistentCommandStore(store PersistentCommandStore) OrchestratorOption {
	return func(o *Orchestrator) {
		if store != nil {
			o.persistent = store
		}
	}
}

func WithDeadLetterQueue(queue DeadLetterQueue) OrchestratorOption {
	return func(o *Orchestrator) {
		if queue != nil {
			o.deadLetters = queue
		}
	}
}

func WithAlerter(alerter Alerter) OrchestratorOption {
	return func(o *Orchestrator) {
		if alerter != nil {
			o.alerter = alerter
		}
	}
}

func WithStats(stats *Stats) OrchestratorOption {
	return func(o *Orchestrator) {
		if stats != nil {
			o.stats = stats
		}
	}
}

// WithCircuitBreaker 注入设备维度执行熔断器（FR-ENF-03，系统设计 §5.7）。
func WithCircuitBreaker(breaker *CircuitBreaker) OrchestratorOption {
	return func(o *Orchestrator) {
		if breaker != nil {
			o.breaker = breaker
		}
	}
}

// WithConfigSnapshotRecorder 在下发处置前保存设备配置快照（FR-ENF-07）。
func WithConfigSnapshotRecorder(recorder PreCommandSnapshotRecorder) OrchestratorOption {
	return func(o *Orchestrator) {
		if recorder != nil {
			o.snapshotRecorder = recorder
		}
	}
}

func WithOrchestratorClock(now func() time.Time) OrchestratorOption {
	return func(o *Orchestrator) {
		if now != nil {
			o.now = now
		}
	}
}

func WithSleeper(sleeper Sleeper) OrchestratorOption {
	return func(o *Orchestrator) {
		if sleeper != nil {
			o.sleeper = sleeper
		}
	}
}

func WithJitter(jitter Jitter) OrchestratorOption {
	return func(o *Orchestrator) {
		if jitter != nil {
			o.jitter = jitter
		}
	}
}

func WithMaxAttempts(attempts int) OrchestratorOption {
	return func(o *Orchestrator) {
		if attempts > 0 {
			o.maxAttempts = attempts
		}
	}
}

func WithBaseBackoff(delay time.Duration) OrchestratorOption {
	return func(o *Orchestrator) {
		if delay > 0 {
			o.baseBackoff = delay
		}
	}
}

func WithCommandLease(lease time.Duration) OrchestratorOption {
	return func(o *Orchestrator) {
		if lease > 0 {
			o.commandLease = lease
		}
	}
}

func WithWorkerID(workerID string) OrchestratorOption {
	return func(o *Orchestrator) {
		if workerID != "" {
			o.workerID = workerID
		}
	}
}

func NewOrchestrator(adapter Adapter, options ...OrchestratorOption) *Orchestrator {
	orchestrator := &Orchestrator{
		adapter: adapter, store: NewMemoryCommandStore(),
		deadLetters: NewMemoryDeadLetterQueue(DefaultDeadLetterCapacity),
		alerter:     NewMemoryAlerter(), stats: NewStats(), now: time.Now,
		sleeper: sleepWithContext, jitter: defaultJitter, maxAttempts: DefaultMaxAttempts,
		baseBackoff: DefaultBaseBackoff, commandLease: DefaultCommandLease,
		workerID: defaultWorkerID(), scopes: make(map[string]CommandScope),
		deviceLocks: make(map[string]chan struct{}),
	}
	for _, option := range options {
		option(orchestrator)
	}
	if orchestrator.breaker == nil {
		orchestrator.breaker = NewCircuitBreaker(WithCircuitClock(orchestrator.now))
	}
	return orchestrator
}

// Submit 由数据库唯一约束决定首次写入，重复提交返回已持久化的首条命令。
func (o *Orchestrator) Submit(action Action) (Command, error) {
	return o.SubmitApproval(action, Approval{State: ApprovalNotRequired, RequiredApprovals: 1})
}

// SubmitApproval 按审批元数据提交命令；需审批动作在通过前保持不可执行。
func (o *Orchestrator) SubmitApproval(action Action, approval Approval) (Command, error) {
	action = NormalizeAction(action, o.now())
	if err := action.Validate(); err != nil {
		return Command{}, err
	}
	if approval.State == "" {
		approval.State = ApprovalNotRequired
	}
	if approval.RequiredApprovals <= 0 {
		approval.RequiredApprovals = 1
	}
	o.rememberScope(action.CommandID, CommandScope{TenantID: action.TenantID, RegionID: action.RegionID})
	if o.persistent != nil {
		now := o.now()
		command, _, err := o.persistent.Create(context.Background(), Command{
			Action: action, State: StatePending, Approval: approval, CreatedAt: now, UpdatedAt: now,
		})
		return command, err
	}
	if existing, ok := o.store.Get(action.CommandID); ok {
		return existing, nil
	}
	now := o.now()
	command := Command{Action: action, State: StatePending, Approval: approval, CreatedAt: now, UpdatedAt: now}
	o.store.Save(command)
	return command, nil
}

func (o *Orchestrator) Process(ctx context.Context, commandID string) (Command, error) {
	if o.persistent != nil {
		scope, ok := o.scope(commandID)
		if !ok {
			return Command{}, fmt.Errorf("%w for command %s", ErrScopeRequired, commandID)
		}
		return o.ProcessInScope(ctx, scope, commandID)
	}
	command, ok := o.store.Get(commandID)
	if !ok {
		return Command{}, fmt.Errorf("%w: %s", ErrCommandNotFound, commandID)
	}
	if command.State.Terminal() {
		return command, nil
	}
	// 内存路径仅用于本地/测试，按设备串行化；持久路径由 PostgreSQL 租约与咨询锁保证跨副本串行。
	release, err := o.acquireMemoryDeviceLock(ctx, command.Action.DeviceIDHash)
	if err != nil {
		return command, err
	}
	defer release()
	command, ok = o.store.Get(commandID)
	if !ok {
		return Command{}, fmt.Errorf("%w: %s", ErrCommandNotFound, commandID)
	}
	return o.processClaimed(ctx, command)
}

func (o *Orchestrator) acquireMemoryDeviceLock(ctx context.Context, deviceIDHash string) (func(), error) {
	o.deviceLocksMu.Lock()
	if o.deviceLocks == nil {
		o.deviceLocks = make(map[string]chan struct{})
	}
	lock, ok := o.deviceLocks[deviceIDHash]
	if !ok {
		lock = make(chan struct{}, 1)
		o.deviceLocks[deviceIDHash] = lock
	}
	o.deviceLocksMu.Unlock()
	select {
	case lock <- struct{}{}:
		return func() { <-lock }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ProcessInScope 原子领取指定命令；其他副本持有有效租约时不调用设备。
func (o *Orchestrator) ProcessInScope(ctx context.Context, scope CommandScope, commandID string) (Command, error) {
	if o.persistent == nil {
		return o.Process(ctx, commandID)
	}
	o.rememberScope(commandID, scope)
	command, claimed, err := o.persistent.Claim(ctx, scope, commandID, o.workerID, o.commandLease)
	if err != nil {
		return Command{}, err
	}
	if !claimed {
		command, found, err := o.persistent.Get(ctx, scope, commandID)
		if err != nil {
			return Command{}, err
		}
		if !found {
			return Command{}, fmt.Errorf("%w: %s", ErrCommandNotFound, commandID)
		}
		if command.State.Terminal() {
			return command, nil
		}
		if !command.Executable(o.now()) {
			return command, ErrApprovalRequired
		}
		return command, ErrClaimLost
	}
	return o.processClaimed(ctx, command)
}

func (o *Orchestrator) processClaimed(ctx context.Context, command Command) (Command, error) {
	if command.State.Terminal() {
		return command, nil
	}
	if (command.State == StatePending || command.State == StateApproved) &&
		!command.Executable(o.now()) {
		return command, ErrApprovalRequired
	}
	if command.State == StateCompensating {
		return o.compensate(ctx, command, command.LastError)
	}
	if (command.State == StateRunning || command.State == StateVerifying) &&
		!command.AttemptStartedAt.IsZero() && command.AttemptFinishedAt.IsZero() {
		command.LastError = "interrupted attempt recovered"
		command.AttemptFinishedAt = o.now()
		command.State = StateRetrying
		command.NextAttemptAt = o.now()
		command.LeaseUntil = o.now().Add(o.commandLease)
		if err := o.save(ctx, &command); err != nil {
			return command, err
		}
		if command.Attempts >= o.maxAttempts {
			return o.fail(command, "retry attempts exhausted")
		}
	}

	if !command.SnapshotTaken {
		snapshot, err := o.adapter.Readback(ctx, command.Action.DeviceIDHash)
		switch {
		case err == nil:
			if o.snapshotRecorder != nil {
				scope := CommandScope{
					TenantID: command.Action.TenantID,
					RegionID: command.Action.RegionID,
				}
				if _, recordErr := o.snapshotRecorder.CapturePreCommand(
					ctx, scope, command.Action.DeviceIDHash, command.Action.CommandID, snapshot,
				); recordErr != nil {
					return o.pause(command, recordErr)
				}
			}
			command.Snapshot = snapshot
			command.SnapshotTaken = true
			command.UpdatedAt = o.now()
			if err := o.save(ctx, &command); err != nil {
				return command, err
			}
		case ctx.Err() != nil:
			return o.pause(command, err)
		}
	}

	desired, err := DesiredState(command.Action)
	if err != nil {
		return o.fail(command, err.Error())
	}

	for command.Attempts < o.maxAttempts {
		if err := ctx.Err(); err != nil {
			return o.pause(command, err)
		}
		now := o.now()
		command.State = StateRunning
		command.Attempts++
		command.LastError = ""
		command.AttemptStartedAt = now
		command.AttemptFinishedAt = time.Time{}
		command.NextAttemptAt = time.Time{}
		command.LeaseUntil = now.Add(o.commandLease)
		command.UpdatedAt = now
		if err := o.save(ctx, &command); err != nil {
			return command, err
		}

		var (
			result   ExecutionResult
			applyErr error
		)
		if allowErr := o.breaker.Allow(command.Action.DeviceIDHash); allowErr != nil {
			// 熔断打开或半开探测占用时不再调用设备，按可重试失败进入退避与死信链路。
			result = ExecutionResult{
				CommandID:    command.Action.CommandID,
				DeviceIDHash: command.Action.DeviceIDHash,
				ActionType:   command.Action.ActionType,
				Status:       StatusFailed,
				ErrorKind:    ErrorKindCircuitOpen,
				Message:      allowErr.Error(),
				AppliedAt:    o.now(),
			}
			applyErr = allowErr
		} else {
			result, applyErr = o.adapter.Apply(ctx, command.Action)
		}
		command.Result = result
		if err := ctx.Err(); err != nil {
			return o.pause(command, err)
		}

		if applyErr == nil && result.OK() {
			command.State = StateVerifying
			command.LastError = ""
			command.UpdatedAt = o.now()
			if err := o.save(ctx, &command); err != nil {
				return command, err
			}
			matched, verifyErr := o.verify(ctx, command, desired)
			if verifyErr == nil && matched {
				return o.succeed(command)
			}
			if verifyErr != nil {
				o.breaker.RecordFailure(command.Action.DeviceIDHash)
				command.LastError = verifyErr.Error()
				command.AttemptFinishedAt = o.now()
				if !retryable(KindOf(verifyErr)) {
					return o.fail(command, fmt.Sprintf("non-retryable %s", KindOf(verifyErr)))
				}
			} else {
				matched, verifyErr = o.verify(ctx, command, desired)
				if verifyErr == nil && matched {
					return o.succeed(command)
				}
				command.AttemptFinishedAt = o.now()
				o.breaker.RecordFailure(command.Action.DeviceIDHash)
				if verifyErr == nil {
					return o.compensate(ctx, command, "readback mismatch")
				}
				command.LastError = verifyErr.Error()
				if !retryable(KindOf(verifyErr)) {
					return o.fail(command, fmt.Sprintf("non-retryable %s", KindOf(verifyErr)))
				}
			}
		} else {
			kind := KindOf(applyErr)
			command.LastError = describeFailure(result, applyErr)
			command.AttemptFinishedAt = o.now()
			if circuitFailure(kind) {
				o.breaker.RecordFailure(command.Action.DeviceIDHash)
			}
			if !retryable(kind) {
				return o.fail(command, fmt.Sprintf("non-retryable %s", kind))
			}
		}

		if command.Attempts >= o.maxAttempts {
			break
		}
		delay := o.backoff(command.Attempts)
		command.State = StateRetrying
		command.NextAttemptAt = o.now().Add(delay)
		command.LeaseUntil = command.NextAttemptAt.Add(o.commandLease)
		command.UpdatedAt = o.now()
		if err := o.save(ctx, &command); err != nil {
			return command, err
		}
		if err := o.sleeper(ctx, delay); err != nil {
			return o.pause(command, err)
		}
	}
	return o.fail(command, "retry attempts exhausted")
}

// ExpireEffectiveInScope 原子领取生效窗口到期的 EFFECTIVE 命令并执行补偿回滚。
func (o *Orchestrator) ExpireEffectiveInScope(ctx context.Context, scope CommandScope) ([]Command, error) {
	claimer, ok := o.persistent.(interface {
		ClaimExpiredEffective(context.Context, CommandScope, string, time.Duration) (Command, bool, error)
	})
	if !ok {
		return nil, nil
	}
	processed := []Command{}
	var failures []error
	for ctx.Err() == nil {
		command, claimed, err := claimer.ClaimExpiredEffective(
			ctx, scope, o.workerID, o.commandLease)
		if err != nil {
			failures = append(failures, err)
			break
		}
		if !claimed {
			break
		}
		o.rememberScope(command.Action.CommandID, scope)
		updated, compensateErr := o.compensate(ctx, command, "effective window expired")
		processed = append(processed, updated)
		if compensateErr != nil && !errors.Is(compensateErr, ErrCompensationFailed) {
			failures = append(failures, compensateErr)
		}
	}
	return processed, errors.Join(failures...)
}

// RecoverPending 保留内存路径；持久路径在仅登记一个作用域时恢复该作用域。
func (o *Orchestrator) RecoverPending(ctx context.Context) ([]Command, error) {
	if o.persistent != nil {
		scopes := o.registeredScopes()
		if len(scopes) != 1 {
			return nil, fmt.Errorf("%w: use RecoverPendingInScope", ErrScopeRequired)
		}
		return o.RecoverPendingInScope(ctx, scopes[0])
	}
	commands := o.store.List()
	processed := make([]Command, 0, len(commands))
	var failures []error
	for _, command := range commands {
		if command.State.Terminal() {
			continue
		}
		updated, err := o.Process(ctx, command.Action.CommandID)
		processed = append(processed, updated)
		if err != nil {
			failures = append(failures, err)
		}
		if ctx.Err() != nil {
			break
		}
	}
	return processed, errors.Join(failures...)
}

// RecoverPendingInScope 逐条原子领取 PENDING/RUNNING/RETRYING/COMPENSATING 命令。
func (o *Orchestrator) RecoverPendingInScope(ctx context.Context, scope CommandScope) ([]Command, error) {
	if o.persistent == nil {
		return o.RecoverPending(ctx)
	}
	processed := []Command{}
	var failures []error
	for ctx.Err() == nil {
		command, claimed, err := o.persistent.ClaimPending(ctx, scope, o.workerID, o.commandLease)
		if err != nil {
			failures = append(failures, err)
			break
		}
		if !claimed {
			break
		}
		o.rememberScope(command.Action.CommandID, scope)
		updated, err := o.processClaimed(ctx, command)
		processed = append(processed, updated)
		if err != nil {
			failures = append(failures, err)
		}
	}
	return processed, errors.Join(failures...)
}

// HasRecentAction 判断同设备同规则在 [from, to] 窗口内是否已有其他动作。
// 相同 command_id 的幂等重放不计入，重复提交仍由既有命令幂等链路处理。
func (o *Orchestrator) HasRecentAction(
	ctx context.Context, scope CommandScope,
	deviceIDHash, ruleID, excludeCommandID string,
	from, to time.Time,
) (bool, error) {
	if o.persistent != nil {
		if checker, ok := o.persistent.(RecentActionChecker); ok {
			return checker.HasRecentAction(ctx, scope, deviceIDHash, ruleID, excludeCommandID, from, to)
		}
	}
	for _, command := range o.store.List() {
		action := command.Action
		if action.TenantID != scope.TenantID || action.RegionID != scope.RegionID ||
			action.DeviceIDHash != deviceIDHash || action.RuleID != ruleID ||
			action.CommandID == excludeCommandID {
			continue
		}
		requestedAt := action.RequestedAt
		if requestedAt.IsZero() {
			requestedAt = command.CreatedAt
		}
		if !requestedAt.Before(from) && !requestedAt.After(to) {
			return true, nil
		}
	}
	return false, nil
}

func (o *Orchestrator) Command(commandID string) (Command, bool) {
	if o.persistent != nil {
		scope, ok := o.scope(commandID)
		if !ok {
			return Command{}, false
		}
		command, found, err := o.CommandInScope(context.Background(), scope, commandID)
		return command, found && err == nil
	}
	return o.store.Get(commandID)
}

func (o *Orchestrator) CommandInScope(ctx context.Context, scope CommandScope, commandID string) (Command, bool, error) {
	if o.persistent != nil {
		return o.persistent.Get(ctx, scope, commandID)
	}
	command, ok := o.store.Get(commandID)
	return command, ok, nil
}

func (o *Orchestrator) Stats() *Stats { return o.stats }

func (o *Orchestrator) DeadLetters() []DeadLetter { return o.deadLetters.List() }

func (o *Orchestrator) Alerts() []Alert {
	if memory, ok := o.alerter.(*MemoryAlerter); ok {
		return memory.Alerts()
	}
	return nil
}

func (o *Orchestrator) verify(ctx context.Context, command Command, desired []ACLEntry) (bool, error) {
	expected := append(cloneEntries(command.Snapshot), desired...)
	actual, err := o.adapter.Readback(ctx, command.Action.DeviceIDHash)
	if err != nil {
		return false, err
	}
	result := Compare(command.Action.CommandID, command.Action.DeviceIDHash, expected, actual)
	if !result.Matched {
		o.stats.MarkReconciliationDiff(len(result.Differences))
	}
	return result.Matched, nil
}

func (o *Orchestrator) succeed(command Command) (Command, error) {
	o.breaker.RecordSuccess(command.Action.DeviceIDHash)
	command.State = StateSucceeded
	command.LastError = ""
	command.AttemptFinishedAt = o.now()
	command.UpdatedAt = o.now()
	if err := o.finalize(&command, nil, nil); err != nil {
		return command, err
	}
	o.stats.MarkSucceeded()
	return command, nil
}

func (o *Orchestrator) pause(command Command, cause error) (Command, error) {
	o.breaker.ReleaseProbe(command.Action.DeviceIDHash)
	if command.Approval.State == ApprovalApproved {
		// 已审批动作因进程中断暂停时保留 APPROVED，避免落入未审批的 PENDING 而无法被恢复领取。
		command.State = StateApproved
	} else {
		command.State = StatePending
	}
	command.NextAttemptAt = time.Time{}
	command.LeaseUntil = time.Time{}
	if !command.AttemptStartedAt.IsZero() && command.AttemptFinishedAt.IsZero() {
		command.AttemptFinishedAt = o.now()
	}
	if cause != nil {
		command.LastError = cause.Error()
	}
	command.UpdatedAt = o.now()
	if err := o.save(context.Background(), &command); err != nil {
		return command, errors.Join(cause, err)
	}
	return command, cause
}

func (o *Orchestrator) fail(command Command, reason string) (Command, error) {
	now := o.now()
	command.State = StateFailed
	command.UpdatedAt = now
	if !command.AttemptStartedAt.IsZero() && command.AttemptFinishedAt.IsZero() {
		command.AttemptFinishedAt = now
	}
	deadLetter := DeadLetter{CommandID: command.Action.CommandID, DeviceIDHash: command.Action.DeviceIDHash,
		ActionType: command.Action.ActionType, Attempts: command.Attempts, Reason: reason,
		LastError: command.LastError, FailedAt: now}
	alert := Alert{Kind: AlertExecutionFailed, CommandID: command.Action.CommandID,
		DeviceIDHash: command.Action.DeviceIDHash, Message: reason, At: now}
	if err := o.finalize(&command, &deadLetter, &alert); err != nil {
		return command, err
	}
	o.stats.MarkFailed()
	return command, fmt.Errorf("%w: %s (%s)", ErrCommandFailed, command.Action.CommandID, reason)
}

func (o *Orchestrator) compensate(ctx context.Context, command Command, reason string) (Command, error) {
	if reason == "" {
		reason = "readback mismatch"
	}
	command.State = StateCompensating
	command.LastError = reason
	command.AttemptFinishedAt = o.now()
	command.LeaseUntil = o.now().Add(o.commandLease)
	command.UpdatedAt = o.now()
	if err := o.save(ctx, &command); err != nil {
		return command, err
	}
	snapshot := command.Snapshot
	if command.SnapshotTaken && snapshot == nil {
		snapshot = []ACLEntry{}
	}
	rollbackErr := o.adapter.Rollback(ctx, command.Action, snapshot)
	now := o.now()
	command.UpdatedAt = now
	alert := Alert{CommandID: command.Action.CommandID, DeviceIDHash: command.Action.DeviceIDHash,
		Message: reason, At: now}
	if rollbackErr != nil {
		command.State = StateFailed
		command.LastError = "compensation failed: " + rollbackErr.Error()
		alert.Kind = AlertRollbackFailed
		alert.Message = command.LastError
		deadLetter := DeadLetter{CommandID: command.Action.CommandID, DeviceIDHash: command.Action.DeviceIDHash,
			ActionType: command.Action.ActionType, Attempts: command.Attempts, Reason: "COMPENSATION_FAILED",
			LastError: command.LastError, FailedAt: now}
		if err := o.finalize(&command, &deadLetter, &alert); err != nil {
			return command, err
		}
		o.stats.MarkFailed()
		return command, fmt.Errorf("%w: %v", ErrCompensationFailed, rollbackErr)
	}
	command.State = StateRolledBack
	command.LastError = reason
	alert.Kind = AlertRolledBack
	if err := o.finalize(&command, nil, &alert); err != nil {
		return command, err
	}
	o.stats.MarkRolledBack()
	return command, nil
}

func (o *Orchestrator) save(ctx context.Context, command *Command) error {
	if o.persistent != nil {
		return o.persistent.Save(ctx, command)
	}
	o.store.Save(*command)
	return nil
}

func (o *Orchestrator) finalize(command *Command, deadLetter *DeadLetter, alert *Alert) error {
	if o.persistent != nil {
		return o.persistent.Finalize(context.Background(), command, deadLetter, alert)
	}
	o.store.Save(*command)
	if deadLetter != nil {
		o.deadLetters.Add(*deadLetter)
	}
	if alert != nil {
		o.alerter.Notify(*alert)
	}
	return nil
}

func (o *Orchestrator) rememberScope(commandID string, scope CommandScope) {
	o.scopesMu.Lock()
	defer o.scopesMu.Unlock()
	o.scopes[commandID] = scope
}

func (o *Orchestrator) scope(commandID string) (CommandScope, bool) {
	o.scopesMu.RLock()
	defer o.scopesMu.RUnlock()
	scope, ok := o.scopes[commandID]
	return scope, ok
}

func (o *Orchestrator) registeredScopes() []CommandScope {
	o.scopesMu.RLock()
	defer o.scopesMu.RUnlock()
	unique := make(map[string]CommandScope)
	for _, scope := range o.scopes {
		key := scope.TenantID + "|" + scope.RegionID + "|" + strings.Join(scope.DeviceGroups, ",")
		unique[key] = scope
	}
	scopes := make([]CommandScope, 0, len(unique))
	for _, scope := range unique {
		scopes = append(scopes, scope)
	}
	return scopes
}

func defaultWorkerID() string {
	var random [8]byte
	if _, err := cryptorand.Read(random[:]); err != nil {
		return fmt.Sprintf("worker-%d", os.Getpid())
	}
	return fmt.Sprintf("worker-%d-%s", os.Getpid(), hex.EncodeToString(random[:]))
}

func (o *Orchestrator) backoff(failedAttempt int) time.Duration {
	shift := failedAttempt - 1
	if shift < 0 {
		shift = 0
	}
	if shift > 20 {
		shift = 20
	}
	return o.jitter(o.baseBackoff << uint(shift))
}

func retryable(kind ErrorKind) bool {
	return kind == ErrorKindTimeout || kind == ErrorKindCircuitOpen
}

// circuitFailure 判断失败是否计入设备熔断计数；不支持、非法动作与熔断拒绝本身不计入。
func circuitFailure(kind ErrorKind) bool {
	switch kind {
	case ErrorKindCircuitOpen, ErrorKindUnsupported, ErrorKindInvalid:
		return false
	default:
		return true
	}
}

func describeFailure(result ExecutionResult, err error) string {
	switch {
	case err != nil:
		return err.Error()
	case result.Message != "":
		return result.Message
	default:
		return "apply failed without error"
	}
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func defaultJitter(delay time.Duration) time.Duration {
	if delay <= 0 {
		return delay
	}
	return time.Duration(float64(delay) * (0.8 + 0.4*mathrand.Float64()))
}
