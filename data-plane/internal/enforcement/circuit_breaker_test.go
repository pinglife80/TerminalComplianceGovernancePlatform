package enforcement_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

func TestCircuitBreakerOpensAfterFiveConsecutiveFailuresWithHalfOpenProbe(t *testing.T) {
	now := fixedTime
	breaker := enforcement.NewCircuitBreaker(enforcement.WithCircuitClock(func() time.Time { return now }))

	for attempt := 0; attempt < enforcement.DefaultCircuitFailureThreshold-1; attempt++ {
		if err := breaker.Allow(testDevice); err != nil {
			t.Fatalf("allow attempt %d: %v", attempt, err)
		}
		breaker.RecordFailure(testDevice)
	}
	status := breaker.Status(testDevice)
	if status.State != enforcement.CircuitClosed || status.ConsecutiveFailures != 4 {
		t.Fatalf("status before threshold = %+v", status)
	}

	if err := breaker.Allow(testDevice); err != nil {
		t.Fatalf("allow fifth attempt: %v", err)
	}
	breaker.RecordFailure(testDevice)
	status = breaker.Status(testDevice)
	if status.State != enforcement.CircuitOpen ||
		status.ConsecutiveFailures != enforcement.DefaultCircuitFailureThreshold ||
		!status.OpenedAt.Equal(fixedTime) ||
		status.RetryAfter != enforcement.DefaultCircuitOpenTimeout {
		t.Fatalf("status after threshold = %+v", status)
	}

	err := breaker.Allow(testDevice)
	if !errors.Is(err, enforcement.ErrCircuitOpen) {
		t.Fatalf("allow while open err = %v, want ErrCircuitOpen", err)
	}
	var openErr *enforcement.CircuitOpenError
	if !errors.As(err, &openErr) || openErr.RetryAfter != 30*time.Second {
		t.Fatalf("circuit open error = %v, want retry after 30s", err)
	}
	if enforcement.KindOf(err) != enforcement.ErrorKindCircuitOpen {
		t.Fatalf("kind = %s, want CIRCUIT_OPEN", enforcement.KindOf(err))
	}

	now = fixedTime.Add(29 * time.Second)
	if err := breaker.Allow(testDevice); !errors.Is(err, enforcement.ErrCircuitOpen) {
		t.Fatalf("allow at 29s err = %v, want ErrCircuitOpen", err)
	}
	if remaining := breaker.Status(testDevice).RetryAfter; remaining != time.Second {
		t.Fatalf("retry after at 29s = %s, want 1s", remaining)
	}

	now = fixedTime.Add(30 * time.Second)
	if err := breaker.Allow(testDevice); err != nil {
		t.Fatalf("allow half-open probe: %v", err)
	}
	status = breaker.Status(testDevice)
	if status.State != enforcement.CircuitHalfOpen || !status.ProbeInFlight {
		t.Fatalf("status in half-open = %+v", status)
	}
	if err := breaker.Allow(testDevice); !errors.Is(err, enforcement.ErrCircuitOpen) {
		t.Fatalf("second concurrent probe err = %v, want ErrCircuitOpen", err)
	}

	breaker.RecordSuccess(testDevice)
	status = breaker.Status(testDevice)
	if status.State != enforcement.CircuitClosed || status.ConsecutiveFailures != 0 || status.ProbeInFlight {
		t.Fatalf("status after probe success = %+v", status)
	}
	if err := breaker.Allow(testDevice); err != nil {
		t.Fatalf("allow after close: %v", err)
	}
}

func TestCircuitBreakerHalfOpenProbeFailureReopensImmediately(t *testing.T) {
	now := fixedTime
	breaker := enforcement.NewCircuitBreaker(
		enforcement.WithCircuitFailureThreshold(5),
		enforcement.WithCircuitOpenTimeout(30*time.Second),
		enforcement.WithCircuitClock(func() time.Time { return now }),
	)
	for attempt := 0; attempt < enforcement.DefaultCircuitFailureThreshold; attempt++ {
		breaker.RecordFailure(testDevice)
	}
	if state := breaker.Status(testDevice).State; state != enforcement.CircuitOpen {
		t.Fatalf("state = %s, want OPEN", state)
	}

	now = fixedTime.Add(30 * time.Second)
	if err := breaker.Allow(testDevice); err != nil {
		t.Fatalf("allow probe: %v", err)
	}
	breaker.RecordFailure(testDevice)
	status := breaker.Status(testDevice)
	if status.State != enforcement.CircuitOpen || !status.OpenedAt.Equal(now) ||
		status.RetryAfter != 30*time.Second {
		t.Fatalf("status after failed probe = %+v", status)
	}
	if err := breaker.Allow(testDevice); !errors.Is(err, enforcement.ErrCircuitOpen) {
		t.Fatalf("allow after failed probe err = %v, want ErrCircuitOpen", err)
	}
}

func TestCircuitBreakerIsolatesDevicesAndNormalizesOptions(t *testing.T) {
	now := fixedTime
	otherDevice := strings.Repeat("b", 64)
	breaker := enforcement.NewCircuitBreaker(
		enforcement.WithCircuitFailureThreshold(2),
		enforcement.WithCircuitOpenTimeout(5*time.Second),
		enforcement.WithCircuitClock(func() time.Time { return now }),
	)

	breaker.RecordFailure(testDevice)
	breaker.RecordFailure(testDevice)
	if state := breaker.Status(testDevice).State; state != enforcement.CircuitOpen {
		t.Fatalf("state = %s, want OPEN", state)
	}
	if err := breaker.Allow(otherDevice); err != nil {
		t.Fatalf("other device blocked by test device circuit: %v", err)
	}
	breaker.RecordFailure(otherDevice)
	breaker.RecordSuccess(otherDevice)
	snapshot := breaker.Snapshot()
	if len(snapshot) != 2 || snapshot[0].DeviceIDHash != testDevice ||
		snapshot[0].State != enforcement.CircuitOpen ||
		snapshot[1].DeviceIDHash != otherDevice ||
		snapshot[1].State != enforcement.CircuitClosed {
		t.Fatalf("snapshot = %+v", snapshot)
	}

	defaults := enforcement.NewCircuitBreaker(
		enforcement.WithCircuitFailureThreshold(0),
		enforcement.WithCircuitOpenTimeout(-time.Second),
	)
	now = fixedTime
	probeClock := enforcement.NewCircuitBreaker(
		enforcement.WithCircuitFailureThreshold(0),
		enforcement.WithCircuitOpenTimeout(0),
		enforcement.WithCircuitClock(func() time.Time { return now }),
	)
	for attempt := 0; attempt < enforcement.DefaultCircuitFailureThreshold; attempt++ {
		probeClock.RecordFailure(testDevice)
	}
	if status := probeClock.Status(testDevice); status.State != enforcement.CircuitOpen ||
		status.RetryAfter != enforcement.DefaultCircuitOpenTimeout {
		t.Fatalf("default threshold/timeout not applied: %+v", status)
	}
	if status := defaults.Status(testDevice); status.State != enforcement.CircuitClosed {
		t.Fatalf("unknown device status = %+v", status)
	}
}

func circuitActionWithTarget(target string) enforcement.Action {
	action := baseAction()
	action.Target = target
	return action
}

func TestOrchestratorCircuitOpensAndSkipsDeviceCalls(t *testing.T) {
	simulator := newSimulator()
	adapter := &flakyAdapter{Simulator: simulator, remaining: 100, kind: enforcement.ErrorKindTimeout}
	fixture := newOrchestratorFixture(t, adapter,
		enforcement.WithMaxAttempts(enforcement.DefaultMaxAttempts),
		enforcement.WithBaseBackoff(time.Millisecond),
	)

	command, err := submitAndProcess(t, fixture)
	if !errors.Is(err, enforcement.ErrCommandFailed) {
		t.Fatalf("err = %v, want ErrCommandFailed", err)
	}
	if adapter.applies != enforcement.DefaultCircuitFailureThreshold {
		t.Fatalf("adapter applies = %d, want %d (circuit must block the 6th attempt)",
			adapter.applies, enforcement.DefaultCircuitFailureThreshold)
	}
	if command.Attempts != enforcement.DefaultMaxAttempts ||
		command.State != enforcement.StateFailed ||
		command.Result.Status != enforcement.StatusFailed ||
		command.Result.ErrorKind != enforcement.ErrorKindCircuitOpen {
		t.Fatalf("unexpected command after circuit open: %+v", command)
	}
	if len(fixture.delays) != enforcement.DefaultMaxAttempts-1 {
		t.Fatalf("delays = %v, want %d entries", fixture.delays, enforcement.DefaultMaxAttempts-1)
	}
	if deadLetters := fixture.deadLetters.List(); len(deadLetters) != 1 {
		t.Fatalf("dead letters = %+v", deadLetters)
	}
}

func TestOrchestratorCircuitHalfOpenProbeSuccessCloses(t *testing.T) {
	now := fixedTime
	breaker := enforcement.NewCircuitBreaker(
		enforcement.WithCircuitFailureThreshold(enforcement.DefaultCircuitFailureThreshold),
		enforcement.WithCircuitOpenTimeout(enforcement.DefaultCircuitOpenTimeout),
		enforcement.WithCircuitClock(func() time.Time { return now }),
	)
	simulator := newSimulator()
	adapter := &flakyAdapter{Simulator: simulator, remaining: 5, kind: enforcement.ErrorKindTimeout}
	fixture := newOrchestratorFixture(t, adapter,
		enforcement.WithMaxAttempts(enforcement.DefaultMaxAttempts),
		enforcement.WithBaseBackoff(time.Millisecond),
		enforcement.WithOrchestratorClock(func() time.Time { return now }),
		enforcement.WithCircuitBreaker(breaker),
	)

	if _, err := submitAndProcess(t, fixture); !errors.Is(err, enforcement.ErrCommandFailed) {
		t.Fatalf("first command err = %v, want ErrCommandFailed", err)
	}
	if adapter.applies != enforcement.DefaultCircuitFailureThreshold {
		t.Fatalf("applies after first command = %d, want 5", adapter.applies)
	}
	if status := breaker.Status(testDevice); status.State != enforcement.CircuitOpen {
		t.Fatalf("status after first command = %+v", status)
	}

	blockedAction := circuitActionWithTarget("198.51.100.0/24")
	blocked, err := fixture.orchestrator.Submit(blockedAction)
	if err != nil {
		t.Fatalf("submit blocked: %v", err)
	}
	blockedResult, err := fixture.orchestrator.Process(context.Background(), blocked.Action.CommandID)
	if !errors.Is(err, enforcement.ErrCommandFailed) {
		t.Fatalf("blocked command err = %v, want ErrCommandFailed", err)
	}
	if adapter.applies != enforcement.DefaultCircuitFailureThreshold {
		t.Fatalf("circuit open still called adapter: applies=%d", adapter.applies)
	}
	if blockedResult.Result.ErrorKind != enforcement.ErrorKindCircuitOpen {
		t.Fatalf("blocked result = %+v, want CIRCUIT_OPEN", blockedResult.Result)
	}

	now = fixedTime.Add(enforcement.DefaultCircuitOpenTimeout)
	probeAction := circuitActionWithTarget("203.0.113.0/24")
	probe, err := fixture.orchestrator.Submit(probeAction)
	if err != nil {
		t.Fatalf("submit probe: %v", err)
	}
	probed, err := fixture.orchestrator.Process(context.Background(), probe.Action.CommandID)
	if err != nil || probed.State != enforcement.StateSucceeded {
		t.Fatalf("probe command = %+v err=%v, want SUCCEEDED", probed, err)
	}
	if adapter.applies != enforcement.DefaultCircuitFailureThreshold+1 {
		t.Fatalf("applies after probe = %d, want 6", adapter.applies)
	}
	if status := breaker.Status(testDevice); status.State != enforcement.CircuitClosed ||
		status.ConsecutiveFailures != 0 {
		t.Fatalf("status after probe success = %+v", status)
	}
}

type unsupportedAdapter struct {
	*enforcement.Simulator
}

func (a *unsupportedAdapter) Apply(_ context.Context, action enforcement.Action) (enforcement.ExecutionResult, error) {
	return enforcement.ExecutionResult{
		CommandID:    action.CommandID,
		DeviceIDHash: action.DeviceIDHash,
		ActionType:   action.ActionType,
		Status:       enforcement.StatusUnsupported,
		ErrorKind:    enforcement.ErrorKindUnsupported,
		Message:      enforcement.ErrUnsupported.Error(),
		AppliedAt:    fixedTime,
	}, enforcement.ErrUnsupported
}

func TestOrchestratorCircuitIgnoresUnsupportedActions(t *testing.T) {
	now := fixedTime
	breaker := enforcement.NewCircuitBreaker(
		enforcement.WithCircuitFailureThreshold(2),
		enforcement.WithCircuitClock(func() time.Time { return now }),
	)
	fixture := newOrchestratorFixture(t, &unsupportedAdapter{Simulator: newSimulator()},
		enforcement.WithCircuitBreaker(breaker),
		enforcement.WithOrchestratorClock(func() time.Time { return now }),
	)

	for index := 0; index < 3; index++ {
		action := circuitActionWithTarget("192.0.2." + string(rune('1'+index)))
		command, err := fixture.orchestrator.Submit(action)
		if err != nil {
			t.Fatalf("submit %d: %v", index, err)
		}
		if _, processErr := fixture.orchestrator.Process(context.Background(), command.Action.CommandID); !errors.Is(processErr, enforcement.ErrCommandFailed) {
			t.Fatalf("process %d err = %v, want ErrCommandFailed", index, processErr)
		}
	}
	if status := breaker.Status(testDevice); status.State != enforcement.CircuitClosed ||
		status.ConsecutiveFailures != 0 {
		t.Fatalf("unsupported actions must not trip circuit: %+v", status)
	}
}
