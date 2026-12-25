package ippool_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ippool"
)

const (
	testTenant = "11111111-1111-4111-8111-111111111111"
	testRegion = "22222222-2222-4222-8222-222222222222"
)

var testScope = ippool.Scope{TenantID: testTenant, RegionID: testRegion}

type recordingAudit struct {
	mu      sync.Mutex
	actions []string
	after   []map[string]any
}

func (r *recordingAudit) Record(
	_ context.Context, _ ippool.Scope, _ string, action, _ string,
	_, after map[string]any, _ string, _ time.Time,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.actions = append(r.actions, action)
	r.after = append(r.after, after)
	return nil
}

func fixedClock() time.Time {
	return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
}

func TestIPPoolServiceValidationAndCreate(t *testing.T) {
	ctx := context.Background()
	audit := &recordingAudit{}
	service := ippool.NewService(ippool.NewMemoryStore(), audit, ippool.WithClock(fixedClock))

	pool, err := service.CreatePool(ctx, testScope, ippool.CreateInput{
		Name: "办公网段", CIDR: "192.0.2.55/24", VLAN: "20",
		Description: "办公终端地址池", Actor: "operator-a",
	})
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	if !strings.HasPrefix(pool.PoolID, "pool-") || pool.CIDR != "192.0.2.0/24" ||
		pool.VLAN != "20" || pool.TotalAddresses != 254 || pool.CreatedBy != "operator-a" ||
		pool.UsedAddresses != 0 || pool.Utilization != 0 {
		t.Fatalf("unexpected pool: %+v", pool)
	}
	if len(audit.actions) != 1 || audit.actions[0] != "ip_pool.create" {
		t.Fatalf("audit actions = %v", audit.actions)
	}
	if _, err := service.CreatePool(ctx, testScope, ippool.CreateInput{
		Name: "重复网段", CIDR: "192.0.2.0/24", Actor: "operator-a",
	}); !errors.Is(err, ippool.ErrConflict) {
		t.Fatalf("duplicate cidr err = %v", err)
	}
	if _, err := service.CreatePool(ctx, testScope, ippool.CreateInput{
		Name: "办公网段", CIDR: "198.51.100.0/24", Actor: "operator-a",
	}); !errors.Is(err, ippool.ErrConflict) {
		t.Fatalf("duplicate name err = %v", err)
	}
	third, err := service.CreatePool(ctx, testScope, ippool.CreateInput{
		Name: "点对点", CIDR: "203.0.113.4/31", Actor: "operator-b",
	})
	if err != nil || third.TotalAddresses != 2 {
		t.Fatalf("point-to-point pool = %+v err=%v", third, err)
	}
	listed, err := service.ListPools(ctx, testScope)
	if err != nil || len(listed) != 2 {
		t.Fatalf("list pools = %+v err=%v", listed, err)
	}

	invalidInputs := []ippool.CreateInput{
		{Name: "", CIDR: "192.0.2.0/24", Actor: "a"},
		{Name: "x", CIDR: "not-a-cidr", Actor: "a"},
		{Name: "x", CIDR: "2001:db8::/64", Actor: "a"},
		{Name: "x", CIDR: "10.0.0.0/7", Actor: "a"},
		{Name: "x", CIDR: "192.0.2.0/24", VLAN: "0", Actor: "a"},
		{Name: "x", CIDR: "192.0.2.0/24", VLAN: "4095", Actor: "a"},
		{Name: "x", CIDR: "192.0.2.0/24", VLAN: "abc", Actor: "a"},
		{Name: "x", CIDR: "192.0.2.0/24", Description: strings.Repeat("d", 257), Actor: "a"},
		{Name: strings.Repeat("n", 129), CIDR: "192.0.2.0/24", Actor: "a"},
	}
	for index, input := range invalidInputs {
		if _, err := service.CreatePool(ctx, testScope, input); !errors.Is(err, ippool.ErrInvalid) {
			t.Fatalf("invalid input %d err = %v", index, err)
		}
	}
}

func TestIPPoolHandlerRoutes(t *testing.T) {
	service := ippool.NewService(ippool.NewMemoryStore(), nil, ippool.WithClock(fixedClock))
	handler := ippool.NewPoolsHandler(service)

	request := func(method, body, roles, actor string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/api/v1/ip-pools", strings.NewReader(body))
		req.Header.Set("X-Tenant-Id", testTenant)
		req.Header.Set("X-Region-Id", testRegion)
		req.Header.Set("X-Roles", roles)
		if actor != "" {
			req.Header.Set("X-User-Id", actor)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	empty := request(http.MethodGet, "", "VIEWER", "viewer-1")
	if empty.Code != http.StatusOK || !strings.Contains(empty.Body.String(), `"items":[]`) {
		t.Fatalf("empty list status=%d body=%s", empty.Code, empty.Body.String())
	}
	viewerCreate := request(http.MethodPost,
		`{"name":"办公网段","cidr":"192.0.2.0/24","vlan":"20"}`, "VIEWER", "viewer-1")
	if viewerCreate.Code != http.StatusForbidden {
		t.Fatalf("viewer create status = %d", viewerCreate.Code)
	}
	missingActor := request(http.MethodPost,
		`{"name":"办公网段","cidr":"192.0.2.0/24"}`, "OPERATOR", "")
	if missingActor.Code != http.StatusUnprocessableEntity {
		t.Fatalf("missing actor status = %d", missingActor.Code)
	}
	badJSON := request(http.MethodPost, `{"name":`, "OPERATOR", "operator-1")
	if badJSON.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad json status = %d", badJSON.Code)
	}
	unknownField := request(http.MethodPost,
		`{"name":"办公网段","cidr":"192.0.2.0/24","unknown":1}`, "OPERATOR", "operator-1")
	if unknownField.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown field status = %d", unknownField.Code)
	}
	created := request(http.MethodPost,
		`{"name":"办公网段","cidr":"192.0.2.0/24","vlan":"20","description":"办公"}`, "OPERATOR", "operator-1")
	if created.Code != http.StatusCreated || !strings.Contains(created.Body.String(), `"totalAddresses":254`) {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	conflict := request(http.MethodPost,
		`{"name":"重复","cidr":"192.0.2.0/24"}`, "OPERATOR", "operator-1")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d body=%s", conflict.Code, conflict.Body.String())
	}
	listed := request(http.MethodGet, "", "VIEWER", "viewer-1")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), "pool-") {
		t.Fatalf("list status=%d body=%s", listed.Code, listed.Body.String())
	}
}
