package enforcement_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
)

var fixedTime = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)

const testDevice = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func baseAction() enforcement.Action {
	return enforcement.Action{
		TenantID:     "tenant-local",
		RegionID:     "region-local",
		DeviceIDHash: testDevice,
		ActionType:   enforcement.ActionBlock,
		Target:       "192.0.2.0/24",
		RuleVersion:  "1",
		RequestedAt:  fixedTime,
	}
}

func newSimulator() *enforcement.Simulator {
	return enforcement.NewSimulator(enforcement.WithClock(func() time.Time { return fixedTime }))
}

func TestApplySuccessAndIdempotent(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()

	first, err := simulator.Apply(context.Background(), action)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if first.Status != enforcement.StatusSuccess || first.ErrorKind != enforcement.ErrorKindNone {
		t.Fatalf("unexpected first result: %+v", first)
	}
	if !first.Changed {
		t.Fatal("first apply must change device state")
	}
	if first.CommandID == "" {
		t.Fatal("command id must be derived when omitted")
	}
	if !first.AppliedAt.Equal(fixedTime) {
		t.Fatalf("applied at = %s, want %s", first.AppliedAt, fixedTime)
	}

	second, err := simulator.Apply(context.Background(), action)
	if err != nil {
		t.Fatalf("apply again: %v", err)
	}
	if second.Status != enforcement.StatusSuccess || second.Changed {
		t.Fatalf("duplicate apply must return cached result: %+v", second)
	}
	if second.CommandID != first.CommandID {
		t.Fatalf("command id changed: %s vs %s", second.CommandID, first.CommandID)
	}

	entries, err := simulator.Readback(context.Background(), testDevice)
	if err != nil {
		t.Fatalf("readback: %v", err)
	}
	if len(entries) != 1 || entries[0] != (enforcement.ACLEntry{Action: "DENY", Value: "192.0.2.0/24"}) {
		t.Fatalf("unexpected state: %+v", entries)
	}
}

func TestApplyUnsupportedAction(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()
	action.ActionType = "UNKNOWN_ACTION"

	result, err := simulator.Apply(context.Background(), action)
	if !errors.Is(err, enforcement.ErrUnsupported) {
		t.Fatalf("err = %v, want ErrUnsupported", err)
	}
	if result.Status != enforcement.StatusUnsupported || result.ErrorKind != enforcement.ErrorKindUnsupported {
		t.Fatalf("unexpected result: %+v", result)
	}
	if len(simulator.State(testDevice)) != 0 {
		t.Fatal("unsupported action must not change state")
	}
}

func TestFailureInjectionDistinguished(t *testing.T) {
	cases := []struct {
		name      string
		fault     enforcement.FaultKind
		wantKind  enforcement.ErrorKind
		wantError error
	}{
		{"timeout", enforcement.FaultTimeout, enforcement.ErrorKindTimeout, enforcement.ErrConnectTimeout},
		{"auth", enforcement.FaultAuthFailed, enforcement.ErrorKindAuth, enforcement.ErrAuthFailed},
		{"rejected", enforcement.FaultCommandRejected, enforcement.ErrorKindRejected, enforcement.ErrCommandRejected},
	}

	seen := make(map[enforcement.ErrorKind]bool, len(cases))
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			simulator := newSimulator()
			simulator.InjectFault(testDevice, testCase.fault, 1)

			result, err := simulator.Apply(context.Background(), baseAction())
			if !errors.Is(err, testCase.wantError) {
				t.Fatalf("err = %v, want %v", err, testCase.wantError)
			}
			if result.Status != enforcement.StatusFailed || result.ErrorKind != testCase.wantKind {
				t.Fatalf("unexpected result: %+v", result)
			}
			if enforcement.KindOf(err) != testCase.wantKind {
				t.Fatalf("kind = %s, want %s", enforcement.KindOf(err), testCase.wantKind)
			}
			seen[result.ErrorKind] = true

			retry, err := simulator.Apply(context.Background(), baseAction())
			if err != nil {
				t.Fatalf("retry after injected fault: %v", err)
			}
			if retry.Status != enforcement.StatusSuccess {
				t.Fatalf("retry status = %s, want SUCCESS", retry.Status)
			}
		})
	}
	if len(seen) != len(cases) {
		t.Fatalf("failure kinds are not distinguishable: %v", seen)
	}
}

func TestApplyContextTimeout(t *testing.T) {
	simulator := newSimulator()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := simulator.Apply(ctx, baseAction())
	if !errors.Is(err, enforcement.ErrConnectTimeout) {
		t.Fatalf("err = %v, want ErrConnectTimeout", err)
	}
	if result.Status != enforcement.StatusFailed || result.ErrorKind != enforcement.ErrorKindTimeout {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGlobalPersistentFault(t *testing.T) {
	simulator := newSimulator()
	simulator.InjectFault("", enforcement.FaultTimeout, 0)

	for attempt := 0; attempt < 2; attempt++ {
		if _, err := simulator.Apply(context.Background(), baseAction()); !errors.Is(err, enforcement.ErrConnectTimeout) {
			t.Fatalf("attempt %d err = %v, want timeout", attempt, err)
		}
	}

	simulator.ClearFaults("")
	if _, err := simulator.Apply(context.Background(), baseAction()); err != nil {
		t.Fatalf("apply after clearing faults: %v", err)
	}
}

func TestReadbackFaultAndEmptyDevice(t *testing.T) {
	simulator := newSimulator()
	if _, err := simulator.Readback(context.Background(), ""); !errors.Is(err, enforcement.ErrInvalidAction) {
		t.Fatalf("empty device err = %v, want ErrInvalidAction", err)
	}

	simulator.InjectFault(testDevice, enforcement.FaultAuthFailed, 1)
	if _, err := simulator.Readback(context.Background(), testDevice); !errors.Is(err, enforcement.ErrAuthFailed) {
		t.Fatalf("readback err = %v, want ErrAuthFailed", err)
	}

	entries, err := simulator.Readback(context.Background(), testDevice)
	if err != nil || len(entries) != 0 {
		t.Fatalf("readback after fault = %v, %v", entries, err)
	}
}

func TestVerifyGeneratesDifferences(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()
	if _, err := simulator.Apply(context.Background(), action); err != nil {
		t.Fatalf("apply: %v", err)
	}
	commandID := enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)

	matched, err := simulator.Verify(context.Background(), commandID, testDevice, []enforcement.ACLEntry{
		{Action: "DENY", Value: "192.0.2.0/24"},
	})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !matched.Matched || len(matched.Differences) != 0 {
		t.Fatalf("expected match, got %+v", matched)
	}

	missing, err := simulator.Verify(context.Background(), commandID, testDevice, []enforcement.ACLEntry{
		{Action: "DENY", Value: "192.0.2.0/24"},
		{Action: "VLAN", Value: "999"},
	})
	if err != nil {
		t.Fatalf("verify missing: %v", err)
	}
	if missing.Matched || len(missing.Differences) != 1 {
		t.Fatalf("expected one missing difference, got %+v", missing)
	}
	if missing.Differences[0].Type != enforcement.DifferenceMissing ||
		missing.Differences[0].Entry != (enforcement.ACLEntry{Action: "VLAN", Value: "999"}) {
		t.Fatalf("unexpected difference: %+v", missing.Differences[0])
	}

	extra, err := simulator.Verify(context.Background(), commandID, testDevice, nil)
	if err != nil {
		t.Fatalf("verify extra: %v", err)
	}
	if extra.Matched || len(extra.Differences) != 1 || extra.Differences[0].Type != enforcement.DifferenceUnexpected {
		t.Fatalf("expected one unexpected difference, got %+v", extra)
	}
}

func TestActionSemantics(t *testing.T) {
	simulator := newSimulator()

	quarantine := baseAction()
	quarantine.ActionType = enforcement.ActionQuarantine
	quarantine.Target = ""
	if _, err := simulator.Apply(context.Background(), quarantine); err != nil {
		t.Fatalf("quarantine: %v", err)
	}

	move := baseAction()
	move.ActionType = enforcement.ActionVLANMove
	move.Target = "42"
	if _, err := simulator.Apply(context.Background(), move); err != nil {
		t.Fatalf("vlan move: %v", err)
	}

	isolate := baseAction()
	isolate.ActionType = enforcement.ActionPortIsolate
	isolate.Target = ""
	if _, err := simulator.Apply(context.Background(), isolate); err != nil {
		t.Fatalf("port isolate: %v", err)
	}

	rateLimit := baseAction()
	rateLimit.ActionType = enforcement.ActionRateLimit
	rateLimit.Target = "20mbit"
	if _, err := simulator.Apply(context.Background(), rateLimit); err != nil {
		t.Fatalf("rate limit: %v", err)
	}

	state := simulator.State(testDevice)
	want := []enforcement.ACLEntry{
		{Action: "RATE_LIMIT", Value: "20mbit"},
		{Action: "SHUTDOWN", Value: "port"},
		{Action: "VLAN", Value: "42"},
		{Action: "VLAN", Value: enforcement.QuarantineVLAN},
	}
	if len(state) != len(want) {
		t.Fatalf("state = %+v, want %+v", state, want)
	}
	for index := range want {
		if state[index] != want[index] {
			t.Fatalf("state[%d] = %+v, want %+v", index, state[index], want[index])
		}
	}
}

func TestRateLimitDefaultAndRollback(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()
	action.ActionType = enforcement.ActionRateLimit
	action.Target = ""

	result, err := simulator.Apply(context.Background(), action)
	if err != nil || !result.OK() || !result.Changed {
		t.Fatalf("apply rate limit = %+v err=%v", result, err)
	}
	entries, err := simulator.Readback(context.Background(), testDevice)
	if err != nil || len(entries) != 1 || entries[0] != (enforcement.ACLEntry{Action: "RATE_LIMIT", Value: "10mbit"}) {
		t.Fatalf("readback = %+v err=%v", entries, err)
	}
	commandID := enforcement.CommandID(action.DeviceIDHash, action.ActionType, action.Target, action.RuleVersion)
	verified, err := simulator.Verify(context.Background(), commandID, testDevice,
		[]enforcement.ACLEntry{{Action: "RATE_LIMIT", Value: "10mbit"}})
	if err != nil || !verified.Matched {
		t.Fatalf("verify = %+v err=%v", verified, err)
	}
	if err := simulator.Rollback(context.Background(), action, nil); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if remaining := simulator.State(testDevice); len(remaining) != 0 {
		t.Fatalf("state after rollback = %+v", remaining)
	}
}

func TestVLANMoveRequiresTarget(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()
	action.ActionType = enforcement.ActionVLANMove
	action.Target = ""

	result, err := simulator.Apply(context.Background(), action)
	if !errors.Is(err, enforcement.ErrInvalidAction) {
		t.Fatalf("err = %v, want ErrInvalidAction", err)
	}
	if result.Status != enforcement.StatusFailed || result.ErrorKind != enforcement.ErrorKindInvalid {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestInvalidActionRejected(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()
	action.TenantID = ""

	result, err := simulator.Apply(context.Background(), action)
	if !errors.Is(err, enforcement.ErrInvalidAction) {
		t.Fatalf("err = %v, want ErrInvalidAction", err)
	}
	if result.Status != enforcement.StatusFailed || result.ErrorKind != enforcement.ErrorKindInvalid {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestRollbackRestoresSnapshotAndClearsCache(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()

	preexisting := baseAction()
	preexisting.Target = "198.51.100.0/24"
	if _, err := simulator.Apply(context.Background(), preexisting); err != nil {
		t.Fatalf("apply preexisting: %v", err)
	}
	snapshot := simulator.State(testDevice)

	if _, err := simulator.Apply(context.Background(), action); err != nil {
		t.Fatalf("apply action: %v", err)
	}
	if len(simulator.State(testDevice)) != 2 {
		t.Fatalf("state before rollback = %+v", simulator.State(testDevice))
	}

	if err := simulator.Rollback(context.Background(), action, snapshot); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	state := simulator.State(testDevice)
	if len(state) != 1 || state[0] != (enforcement.ACLEntry{Action: "DENY", Value: "198.51.100.0/24"}) {
		t.Fatalf("state after rollback = %+v", state)
	}

	if err := simulator.Rollback(context.Background(), action, snapshot); err != nil {
		t.Fatalf("rollback again: %v", err)
	}
	if restated := simulator.State(testDevice); len(restated) != 1 {
		t.Fatalf("repeated rollback changed state: %+v", restated)
	}

	result, err := simulator.Apply(context.Background(), action)
	if err != nil {
		t.Fatalf("reapply after rollback: %v", err)
	}
	if !result.Changed {
		t.Fatal("rollback must clear idempotency cache so reapply takes effect")
	}
	if len(simulator.State(testDevice)) != 2 {
		t.Fatalf("state after reapply = %+v", simulator.State(testDevice))
	}
}

func TestRollbackWithoutSnapshotRemovesDesiredEntry(t *testing.T) {
	simulator := newSimulator()
	action := baseAction()
	other := baseAction()
	other.Target = "203.0.113.0/24"

	if _, err := simulator.Apply(context.Background(), action); err != nil {
		t.Fatalf("apply action: %v", err)
	}
	if _, err := simulator.Apply(context.Background(), other); err != nil {
		t.Fatalf("apply other: %v", err)
	}

	if err := simulator.Rollback(context.Background(), action, nil); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	state := simulator.State(testDevice)
	if len(state) != 1 || state[0] != (enforcement.ACLEntry{Action: "DENY", Value: "203.0.113.0/24"}) {
		t.Fatalf("state after inverse rollback = %+v", state)
	}

	if err := simulator.Rollback(context.Background(), action, nil); err != nil {
		t.Fatalf("repeated rollback: %v", err)
	}
	if restated := simulator.State(testDevice); len(restated) != 1 {
		t.Fatalf("repeated inverse rollback changed state: %+v", restated)
	}
}

func TestRollbackValidationAndContext(t *testing.T) {
	simulator := newSimulator()
	if err := simulator.Rollback(context.Background(), enforcement.Action{}, nil); !errors.Is(err, enforcement.ErrInvalidAction) {
		t.Fatalf("empty device err = %v, want ErrInvalidAction", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := simulator.Rollback(ctx, baseAction(), nil); !errors.Is(err, enforcement.ErrConnectTimeout) {
		t.Fatalf("canceled ctx err = %v, want ErrConnectTimeout", err)
	}
}

func TestCommandIDDeterministic(t *testing.T) {
	first := enforcement.CommandID(testDevice, enforcement.ActionBlock, "192.0.2.0/24", "1")
	again := enforcement.CommandID(testDevice, enforcement.ActionBlock, "192.0.2.0/24", "1")
	other := enforcement.CommandID(testDevice, enforcement.ActionBlock, "198.51.100.0/24", "1")

	if first != again {
		t.Fatalf("command id is not stable: %s vs %s", first, again)
	}
	if first == other {
		t.Fatal("different targets must produce different command ids")
	}
	if !strings.HasPrefix(first, "cmd-") || len(first) != len("cmd-")+32 {
		t.Fatalf("unexpected command id format: %s", first)
	}
}
