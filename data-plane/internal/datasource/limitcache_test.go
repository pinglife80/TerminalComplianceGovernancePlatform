package datasource

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestLimitCacheReplaceAndValidation_STD_ING_06(t *testing.T) {
	var nilCache *LimitCache
	if _, ok := nilCache.LimitFor("source-a"); ok {
		t.Fatal("nil cache must not resolve limits")
	}
	cache := NewLimitCache()
	if _, ok := cache.LimitFor("source-a"); ok {
		t.Fatal("unknown source must not resolve limit")
	}
	cache.Replace(map[string]ingest.Limit{
		" source-a ": {RatePerSecond: 50, Burst: 100, MaxInFlight: 8},
		"":           {RatePerSecond: 10, Burst: 10, MaxInFlight: 1},
		"bad-rate":   {RatePerSecond: 0, Burst: 10, MaxInFlight: 1},
		"bad-burst":  {RatePerSecond: 10, Burst: 0, MaxInFlight: 1},
		"bad-flight": {RatePerSecond: 10, Burst: 10, MaxInFlight: 0},
	})
	limit, ok := cache.LimitFor("source-a")
	if !ok || limit != (ingest.Limit{RatePerSecond: 50, Burst: 100, MaxInFlight: 8}) {
		t.Fatalf("resolved limit=%+v ok=%v", limit, ok)
	}
	for _, sourceID := range []string{"", "bad-rate", "bad-burst", "bad-flight"} {
		if _, ok := cache.LimitFor(sourceID); ok {
			t.Fatalf("invalid limit for %q must be ignored", sourceID)
		}
	}
	if err := (*LimitCache)(nil).Refresh(context.Background(), NewPostgresStore(nil), Scope{}); !errors.Is(err, ErrValidation) {
		t.Fatalf("nil cache refresh error=%v, want ErrValidation", err)
	}
	if err := cache.Refresh(context.Background(), nil, Scope{}); !errors.Is(err, ErrValidation) {
		t.Fatalf("nil store refresh error=%v, want ErrValidation", err)
	}
}

func TestPostgresLimitCacheRefresh_STD_ING_06(t *testing.T) {
	pool := datasourceIntegrationPool(t)
	ctx := context.Background()
	store := NewPostgresStore(pool)
	scope := randomDatasourceScope(t)
	other := randomDatasourceScope(t)
	now := time.Date(2026, 12, 24, 11, 0, 0, 0, time.UTC)
	service, err := NewService(store, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	rate := 50.0
	burst := 80
	maxInFlight := 6
	limited, err := service.CreateDatasource(ctx, scope, "operator-1", DatasourceCreateInput{
		Name: "限流源", Protocol: ProtocolHTTPPull, Mode: ModePull,
		Endpoint: "https://ingest.example.test/limited", SourceID: "source-limited-it",
		RatePerSecond: &rate, Burst: &burst, MaxInFlight: &maxInFlight,
		Config: map[string]any{"format": "json"},
	})
	if err != nil {
		t.Fatalf("create limited datasource: %v", err)
	}
	if _, err := service.CreateDatasource(ctx, scope, "operator-1", DatasourceCreateInput{
		Name: "停用限流源", Protocol: ProtocolSyslog, Mode: ModePush, SourceID: "source-disabled-limit-it",
		Config: map[string]any{}, Enabled: boolPtr(false),
	}); err != nil {
		t.Fatalf("create disabled datasource: %v", err)
	}
	otherRate := 5.0
	otherBurst := 5
	otherInFlight := 2
	if _, err := service.CreateDatasource(ctx, other, "operator-1", DatasourceCreateInput{
		Name: "其他租户限流源", Protocol: ProtocolSyslog, Mode: ModePush, SourceID: "source-limited-it",
		RatePerSecond: &otherRate, Burst: &otherBurst, MaxInFlight: &otherInFlight,
		Config: map[string]any{},
	}); err != nil {
		t.Fatalf("create other scope datasource: %v", err)
	}

	cache := NewLimitCache()
	if err := cache.Refresh(ctx, store, scope); err != nil {
		t.Fatalf("refresh limit cache: %v", err)
	}
	limit, ok := cache.LimitFor("source-limited-it")
	if !ok || limit != (ingest.Limit{RatePerSecond: 50, Burst: 80, MaxInFlight: 6}) {
		t.Fatalf("cached limit=%+v ok=%v", limit, ok)
	}
	if _, ok := cache.LimitFor("source-disabled-limit-it"); ok {
		t.Fatal("disabled datasource limit must not be cached")
	}
	otherCache := NewLimitCache()
	if err := otherCache.Refresh(ctx, store, other); err != nil {
		t.Fatalf("refresh other limit cache: %v", err)
	}
	if otherLimit, ok := otherCache.LimitFor("source-limited-it"); !ok || otherLimit.RatePerSecond != 5 {
		t.Fatalf("other scope limit=%+v ok=%v (cross-tenant isolation)", otherLimit, ok)
	}
	// 更新数据源限流配置后刷新立即生效。
	newRate := 12.5
	newBurst := 20
	newInFlight := 3
	if _, err := service.UpdateDatasource(ctx, scope, limited.DatasourceID, "operator-2", DatasourceUpdateInput{
		RatePerSecond: &newRate, Burst: &newBurst, MaxInFlight: &newInFlight,
	}); err != nil {
		t.Fatalf("update datasource limit: %v", err)
	}
	if err := cache.Refresh(ctx, store, scope); err != nil {
		t.Fatalf("refresh updated limit cache: %v", err)
	}
	limit, ok = cache.LimitFor("source-limited-it")
	if !ok || limit != (ingest.Limit{RatePerSecond: 12.5, Burst: 20, MaxInFlight: 3}) {
		t.Fatalf("updated cached limit=%+v ok=%v", limit, ok)
	}
}
