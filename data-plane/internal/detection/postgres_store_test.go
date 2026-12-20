package detection

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func newPostgresTestResult() Result {
	return Result{
		ResultID:     "result-test",
		TenantID:     "11111111-1111-1111-1111-111111111111",
		RegionID:     "22222222-2222-2222-2222-222222222222",
		DeviceIDHash: strings.Repeat("ab", 32),
		EventID:      "event-test",
		TraceID:      "trace-test",
		RuleID:       "rule-test",
		RuleVersion:  "7",
		Verdict:      VerdictFail,
		RiskLevel:    RiskHigh,
		EvaluatedAt:  time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
	}
}

func TestBuildResultArtifactsDecodesHashAndNormalizesEvidence(t *testing.T) {
	result := newPostgresTestResult()
	result.MatchedEvidence = []string{"device.authorized eq false"}
	artifacts, err := buildResultArtifacts(result)
	if err != nil {
		t.Fatalf("build artifacts: %v", err)
	}
	expectedHash, _ := hex.DecodeString(result.DeviceIDHash)
	if string(artifacts.deviceIDHash) != string(expectedHash) || len(artifacts.deviceIDHash) != 32 {
		t.Fatalf("decoded hash length = %d, want 32", len(artifacts.deviceIDHash))
	}
	if string(artifacts.matchedEvidence) != `["device.authorized eq false"]` {
		t.Fatalf("evidence = %s", artifacts.matchedEvidence)
	}
	var event CloudEvent
	if err := json.Unmarshal(artifacts.payload, &event); err != nil {
		t.Fatalf("decode cloud event: %v", err)
	}
	if event.ID != result.ResultID || event.Type != EventType || event.Source != "region/"+result.RegionID {
		t.Fatalf("unexpected cloud event envelope: %+v", event)
	}
	if event.Data.RuleVersion != result.RuleVersion || event.Data.DeviceIDHash != result.DeviceIDHash {
		t.Fatalf("unexpected cloud event data: %+v", event.Data)
	}
	var headers map[string]string
	if err := json.Unmarshal(artifacts.headers, &headers); err != nil {
		t.Fatalf("decode headers: %v", err)
	}
	if headers["trace_id"] != result.TraceID {
		t.Fatalf("trace_id = %q, want %q", headers["trace_id"], result.TraceID)
	}

	result.MatchedEvidence = nil
	artifacts, err = buildResultArtifacts(result)
	if err != nil {
		t.Fatalf("build artifacts with nil evidence: %v", err)
	}
	if string(artifacts.matchedEvidence) != "[]" {
		t.Fatalf("nil evidence = %s, want []", artifacts.matchedEvidence)
	}
}

func TestBuildResultArtifactsRejectsInvalidHash(t *testing.T) {
	for _, hash := range []string{"", "not-hex", strings.Repeat("00", 31), strings.Repeat("00", 33)} {
		result := newPostgresTestResult()
		result.DeviceIDHash = hash
		if _, err := buildResultArtifacts(result); !errors.Is(err, ErrInvalidDeviceIDHash) {
			t.Fatalf("hash length %d: error = %v, want ErrInvalidDeviceIDHash", len(hash), err)
		}
	}
}

type resultStoreFunc func(context.Context, Result) (bool, error)

func (f resultStoreFunc) Save(ctx context.Context, result Result) (bool, error) {
	return f(ctx, result)
}

func TestRetryStoreStopsWhenContextCancelsBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	enteredBackoff := make(chan struct{})
	calls := 0
	store := NewRetryStore(resultStoreFunc(func(context.Context, Result) (bool, error) {
		calls++
		if calls == 1 {
			close(enteredBackoff)
		}
		return false, errors.New("transient store failure")
	}), 5, time.Hour)
	go func() {
		<-enteredBackoff
		cancel()
	}()

	_, err := store.Save(ctx, newPostgresTestResult())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestRetryStoreBoundsAttempts(t *testing.T) {
	calls := 0
	store := NewRetryStore(resultStoreFunc(func(context.Context, Result) (bool, error) {
		calls++
		return false, errors.New("transient store failure")
	}), 3, 0)
	if _, err := store.Save(context.Background(), newPostgresTestResult()); err == nil {
		t.Fatal("expected retry exhaustion error")
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestRetryStoreDoesNotRetryInvalidHash(t *testing.T) {
	calls := 0
	store := NewRetryStore(resultStoreFunc(func(context.Context, Result) (bool, error) {
		calls++
		return false, ErrInvalidDeviceIDHash
	}), 3, time.Hour)
	if _, err := store.Save(context.Background(), newPostgresTestResult()); !errors.Is(err, ErrInvalidDeviceIDHash) {
		t.Fatalf("error = %v, want ErrInvalidDeviceIDHash", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestExponentialBackoffIsBounded(t *testing.T) {
	if delay := exponentialBackoff(time.Second, 3); delay != 4*time.Second {
		t.Fatalf("third delay = %s, want 4s", delay)
	}
	if delay := exponentialBackoff(time.Duration(1<<62), 20); delay != time.Duration(1<<63-1) {
		t.Fatalf("overflow delay = %d, want max duration", delay)
	}
}
