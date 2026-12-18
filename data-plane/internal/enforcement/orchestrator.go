package enforcement

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

const (
	// DefaultMaxAttempts 为首次下发加 5 次重试，对应 1/2/4/8/16s 退避序列。
	DefaultMaxAttempts = 6
	// DefaultBaseBackoff 是首次退避时长。
	DefaultBaseBackoff = time.Second
	// DefaultDeadLetterCapacity 是内存死信队列默认容量。
	DefaultDeadLetterCapacity = 1000
)

// ErrCommandFailed 表示指令重试耗尽或遇到不可重试错误。
var ErrCommandFailed = errors.New("orchestrator: command failed")

// ErrCompensationFailed 表示补偿回滚失败，指令需要人工介入。
var ErrCompensationFailed = errors.New("orchestrator: compensation failed")

// Sleeper 等待退避时长，测试可注入无等待实现。
type Sleeper func(ctx context.Context, delay time.Duration) error

// Jitter 对退避时长叠加抖动。
type Jitter func(delay time.Duration) time.Duration

// Orchestrator 实现执行编排层：幂等登记、状态机、指数退避重试、回读校验与 Saga 补偿。
// 同一 command_id 只会产生一条指令记录；同设备串行由上层调度保证。
type Orchestrator struct {
	adapter     Adapter
	store       CommandStore
	deadLetters DeadLetterQueue
	alerter     Alerter
	stats       *Stats
	now         func() time.Time
	sleeper     Sleeper
	jitter      Jitter
	maxAttempts int
	baseBackoff time.Duration
}

// OrchestratorOption 覆盖编排器的默认行为。
type OrchestratorOption func(*Orchestrator)

// WithCommandStore 注入指令存储。
func WithCommandStore(store CommandStore) OrchestratorOption {
	return func(o *Orchestrator) {
		if store != nil {
			o.store = store
		}
	}
}

// WithDeadLetterQueue 注入死信队列。
func WithDeadLetterQueue(queue DeadLetterQueue) OrchestratorOption {
	return func(o *Orchestrator) {
		if queue != nil {
			o.deadLetters = queue
		}
	}
}

// WithAlerter 注入告警接收器。
func WithAlerter(alerter Alerter) OrchestratorOption {
	return func(o *Orchestrator) {
		if alerter != nil {
			o.alerter = alerter
		}
	}
}

// WithStats 注入执行指标采集器；默认使用独立内存计数器。
func WithStats(stats *Stats) OrchestratorOption {
	return func(o *Orchestrator) {
		if stats != nil {
			o.stats = stats
		}
	}
}

// WithOrchestratorClock 注入时钟，便于测试确定性时间。
func WithOrchestratorClock(now func() time.Time) OrchestratorOption {
	return func(o *Orchestrator) {
		if now != nil {
			o.now = now
		}
	}
}

// WithSleeper 注入等待实现。
func WithSleeper(sleeper Sleeper) OrchestratorOption {
	return func(o *Orchestrator) {
		if sleeper != nil {
			o.sleeper = sleeper
		}
	}
}

// WithJitter 注入抖动实现。
func WithJitter(jitter Jitter) OrchestratorOption {
	return func(o *Orchestrator) {
		if jitter != nil {
			o.jitter = jitter
		}
	}
}

// WithMaxAttempts 设置最大下发尝试次数。
func WithMaxAttempts(attempts int) OrchestratorOption {
	return func(o *Orchestrator) {
		if attempts > 0 {
			o.maxAttempts = attempts
		}
	}
}

// WithBaseBackoff 设置首次退避时长。
func WithBaseBackoff(delay time.Duration) OrchestratorOption {
	return func(o *Orchestrator) {
		if delay > 0 {
			o.baseBackoff = delay
		}
	}
}

// NewOrchestrator 创建执行编排器，默认使用内存存储、死信队列与告警接收器。
func NewOrchestrator(adapter Adapter, options ...OrchestratorOption) *Orchestrator {
	orchestrator := &Orchestrator{
		adapter:     adapter,
		store:       NewMemoryCommandStore(),
		deadLetters: NewMemoryDeadLetterQueue(DefaultDeadLetterCapacity),
		alerter:     NewMemoryAlerter(),
		stats:       NewStats(),
		now:         time.Now,
		sleeper:     sleepWithContext,
		jitter:      defaultJitter,
		maxAttempts: DefaultMaxAttempts,
		baseBackoff: DefaultBaseBackoff,
	}
	for _, option := range options {
		option(orchestrator)
	}
	return orchestrator
}

// Submit 幂等登记动作：相同 command_id 重复提交返回首次记录，不产生重复动作。
func (o *Orchestrator) Submit(action Action) (Command, error) {
	action = NormalizeAction(action, o.now())
	if err := action.Validate(); err != nil {
		return Command{}, err
	}
	if existing, ok := o.store.Get(action.CommandID); ok {
		return existing, nil
	}
	now := o.now()
	command := Command{
		Action:    action,
		State:     StatePending,
		CreatedAt: now,
		UpdatedAt: now,
	}
	o.store.Save(command)
	return command, nil
}

// Process 推进指令状态机直到成功、失败或补偿回滚。
// 返回的 error 在指令暂停（上下文取消）时保留 PENDING，便于恢复后继续。
func (o *Orchestrator) Process(ctx context.Context, commandID string) (Command, error) {
	command, ok := o.store.Get(commandID)
	if !ok {
		return Command{}, fmt.Errorf("%w: %s", ErrCommandNotFound, commandID)
	}
	if command.State.Terminal() {
		return command, nil
	}

	if !command.SnapshotTaken {
		snapshot, err := o.adapter.Readback(ctx, command.Action.DeviceIDHash)
		switch {
		case err == nil:
			command.Snapshot = snapshot
			command.SnapshotTaken = true
			command.UpdatedAt = o.now()
			o.store.Save(command)
		case ctx.Err() != nil:
			return o.pause(command, err)
		}
		// 快照不可用时继续下发，补偿退化为按动作逆操作回滚。
	}

	desired, err := DesiredState(command.Action)
	if err != nil {
		return o.fail(command, err.Error())
	}

	for command.Attempts < o.maxAttempts {
		if err := ctx.Err(); err != nil {
			return o.pause(command, err)
		}
		command.State = StateRunning
		command.Attempts++
		command.UpdatedAt = o.now()
		o.store.Save(command)

		result, applyErr := o.adapter.Apply(ctx, command.Action)
		command.Result = result
		if err := ctx.Err(); err != nil {
			return o.pause(command, err)
		}

		if applyErr == nil && result.OK() {
			matched, verifyErr := o.verify(ctx, command, desired)
			if verifyErr == nil && matched {
				return o.succeed(command)
			}
			if verifyErr != nil {
				if !retryable(KindOf(verifyErr)) {
					return o.fail(command, fmt.Sprintf("non-retryable %s", KindOf(verifyErr)))
				}
				command.LastError = verifyErr.Error()
			} else {
				// 回读不一致重试一次，仍不一致则进入补偿。
				matched, verifyErr = o.verify(ctx, command, desired)
				if verifyErr == nil && matched {
					return o.succeed(command)
				}
				if verifyErr == nil {
					return o.compensate(ctx, command, "readback mismatch")
				}
				if !retryable(KindOf(verifyErr)) {
					return o.fail(command, fmt.Sprintf("non-retryable %s", KindOf(verifyErr)))
				}
				command.LastError = verifyErr.Error()
			}
		} else {
			kind := KindOf(applyErr)
			command.LastError = describeFailure(result, applyErr)
			if !retryable(kind) {
				return o.fail(command, fmt.Sprintf("non-retryable %s", kind))
			}
		}

		if command.Attempts >= o.maxAttempts {
			break
		}
		if err := o.sleeper(ctx, o.backoff(command.Attempts)); err != nil {
			return o.pause(command, err)
		}
	}
	return o.fail(command, "retry attempts exhausted")
}

// RecoverPending 在断网恢复或进程重启后继续处理未完成指令。
func (o *Orchestrator) RecoverPending(ctx context.Context) ([]Command, error) {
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

// Command 返回指令记录副本。
func (o *Orchestrator) Command(commandID string) (Command, bool) {
	return o.store.Get(commandID)
}

// Stats 返回执行指标采集器。
func (o *Orchestrator) Stats() *Stats {
	return o.stats
}

// DeadLetters 返回当前死信副本。
func (o *Orchestrator) DeadLetters() []DeadLetter {
	return o.deadLetters.List()
}

// Alerts 返回默认内存告警接收器中的告警；注入自定义接收器时返回空。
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
	command.State = StateSucceeded
	command.LastError = ""
	command.UpdatedAt = o.now()
	o.store.Save(command)
	o.stats.MarkSucceeded()
	return command, nil
}

func (o *Orchestrator) pause(command Command, cause error) (Command, error) {
	command.State = StatePending
	if cause != nil {
		command.LastError = cause.Error()
	}
	command.UpdatedAt = o.now()
	o.store.Save(command)
	return command, cause
}

func (o *Orchestrator) fail(command Command, reason string) (Command, error) {
	now := o.now()
	command.State = StateFailed
	command.UpdatedAt = now
	o.store.Save(command)
	o.deadLetters.Add(DeadLetter{
		CommandID:    command.Action.CommandID,
		DeviceIDHash: command.Action.DeviceIDHash,
		ActionType:   command.Action.ActionType,
		Attempts:     command.Attempts,
		Reason:       reason,
		LastError:    command.LastError,
		FailedAt:     now,
	})
	o.stats.MarkFailed()
	o.alerter.Notify(Alert{
		Kind:         AlertExecutionFailed,
		CommandID:    command.Action.CommandID,
		DeviceIDHash: command.Action.DeviceIDHash,
		Message:      reason,
		At:           now,
	})
	return command, fmt.Errorf("%w: %s (%s)", ErrCommandFailed, command.Action.CommandID, reason)
}

func (o *Orchestrator) compensate(ctx context.Context, command Command, reason string) (Command, error) {
	snapshot := command.Snapshot
	if command.SnapshotTaken && snapshot == nil {
		snapshot = []ACLEntry{}
	}
	rollbackErr := o.adapter.Rollback(ctx, command.Action, snapshot)
	now := o.now()
	command.UpdatedAt = now
	alert := Alert{
		CommandID:    command.Action.CommandID,
		DeviceIDHash: command.Action.DeviceIDHash,
		Message:      reason,
		At:           now,
	}
	if rollbackErr != nil {
		command.State = StateFailed
		command.LastError = "compensation failed: " + rollbackErr.Error()
		alert.Kind = AlertRollbackFailed
		alert.Message = command.LastError
		o.alerter.Notify(alert)
		o.store.Save(command)
		o.stats.MarkFailed()
		o.deadLetters.Add(DeadLetter{
			CommandID:    command.Action.CommandID,
			DeviceIDHash: command.Action.DeviceIDHash,
			ActionType:   command.Action.ActionType,
			Attempts:     command.Attempts,
			Reason:       "COMPENSATION_FAILED",
			LastError:    command.LastError,
			FailedAt:     now,
		})
		return command, fmt.Errorf("%w: %v", ErrCompensationFailed, rollbackErr)
	}
	command.State = StateRolledBack
	command.LastError = reason
	alert.Kind = AlertRolledBack
	o.alerter.Notify(alert)
	o.store.Save(command)
	o.stats.MarkRolledBack()
	return command, nil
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
	return kind == ErrorKindTimeout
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
	return time.Duration(float64(delay) * (0.8 + 0.4*rand.Float64()))
}
