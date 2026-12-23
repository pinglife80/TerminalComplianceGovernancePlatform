package lists

import (
	"context"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/l3"
)

const (
	testTenantA = "11111111-1111-4111-8111-111111111111"
	testRegionA = "22222222-2222-4222-8222-222222222222"
	testRegionB = "33333333-3333-4333-8333-333333333333"
	testRegionC = "44444444-4444-4444-8444-444444444444"
	testTenantB = "55555555-5555-4555-8555-555555555555"
)

var testBaseTime = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) Set(value time.Time) {
	c.now = value
}

func (c *fakeClock) Advance(duration time.Duration) {
	c.now = c.now.Add(duration)
}

type testEnv struct {
	service *Service
	store   *MemoryStore
	kms     *l3.LocalFakeKMS
	clock   *fakeClock
	audit   *MemoryAuditLog
}

func scopeA() Scope {
	return Scope{TenantID: testTenantA, RegionID: testRegionA}
}

func newTestEnv(t *testing.T, options Options) *testEnv {
	t.Helper()
	clock := &fakeClock{now: testBaseTime}
	keys := map[string][]byte{
		testRegionA: repeatByte(0x11, 32),
		testRegionB: repeatByte(0x22, 32),
		testRegionC: repeatByte(0x33, 32),
	}
	hmacKeys := map[string][]byte{
		testTenantA: repeatByte(0x44, 32),
		testTenantB: repeatByte(0x55, 32),
	}
	kms, err := l3.NewLocalFakeKMSWithHMACKeys(keys, hmacKeys)
	if err != nil {
		t.Fatalf("create fake KMS: %v", err)
	}
	store := NewMemoryStore()
	audit := NewMemoryAuditLog(clock.Now, randomID)
	options.Now = clock.Now
	options.Audit = audit
	service, err := NewService(store, kms, options)
	if err != nil {
		t.Fatalf("create service: %v", err)
	}
	return &testEnv{service: service, store: store, kms: kms, clock: clock, audit: audit}
}

func repeatByte(value byte, count int) []byte {
	result := make([]byte, count)
	for i := range result {
		result[i] = value
	}
	return result
}

func mustCreateList(t *testing.T, env *testEnv, scope Scope, actor string, input CreateListInput) List {
	t.Helper()
	if input.MatchType == "" {
		input.MatchType = MatchExact
	}
	list, err := env.service.CreateList(context.Background(), scope, actor, input)
	if err != nil {
		t.Fatalf("create list: %v", err)
	}
	return list
}

func mustBatch(t *testing.T, env *testEnv, scope Scope, actor, listID string, mode ImportMode, entries ...EntryInput) BatchResult {
	t.Helper()
	result, err := env.service.AddEntries(context.Background(), scope, actor, BatchRequest{
		ListID: listID, Mode: mode, Entries: entries,
	})
	if err != nil {
		t.Fatalf("batch entries: %v", err)
	}
	return result
}

func mustMatch(t *testing.T, env *testEnv, scope Scope, value string, listIDs ...string) MatchResult {
	t.Helper()
	result, err := env.service.Match(context.Background(), scope, MatchRequest{Value: value, ListIDs: listIDs})
	if err != nil {
		t.Fatalf("match %q: %v", value, err)
	}
	return result
}
