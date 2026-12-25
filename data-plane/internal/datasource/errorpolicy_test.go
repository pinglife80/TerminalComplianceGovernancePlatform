package datasource

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
)

func TestParseErrorPolicyAndConfigValidation(t *testing.T) {
	cases := []struct {
		name   string
		config map[string]any
		want   ingest.ErrorPolicy
	}{
		{name: "nil", config: nil, want: ingest.ErrorPolicyBlock},
		{name: "default", config: map[string]any{"format": "json"}, want: ingest.ErrorPolicyBlock},
		{name: "skip lowercase", config: map[string]any{"errorPolicy": " skip "}, want: ingest.ErrorPolicySkip},
		{name: "degrade", config: map[string]any{"errorPolicy": "DEGRADE"}, want: ingest.ErrorPolicyDegrade},
		{name: "block", config: map[string]any{"errorPolicy": "BLOCK"}, want: ingest.ErrorPolicyBlock},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseErrorPolicy(tc.config)
			if err != nil || got != tc.want {
				t.Fatalf("ParseErrorPolicy=%q err=%v, want %q", got, err, tc.want)
			}
			if tc.config != nil {
				if err := validateConfig(tc.config); err != nil {
					t.Fatalf("validateConfig rejected valid policy: %v", err)
				}
			}
		})
	}
	for name, config := range map[string]map[string]any{
		"unknown value": {"errorPolicy": "DROP"},
		"non string":    {"errorPolicy": 1},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseErrorPolicy(config); !errors.Is(err, ErrValidation) {
				t.Fatalf("error=%v, want ErrValidation", err)
			}
			if err := validateConfig(config); !errors.Is(err, ErrValidation) {
				t.Fatalf("validateConfig error=%v, want ErrValidation", err)
			}
		})
	}
}

func TestErrorPolicyCacheDefaultsAndReplace(t *testing.T) {
	var nilCache *ErrorPolicyCache
	if nilCache.PolicyFor("source-a") != ingest.ErrorPolicyBlock {
		t.Fatal("nil cache must default to BLOCK")
	}
	cache := NewErrorPolicyCache()
	if cache.PolicyFor("source-a") != ingest.ErrorPolicyBlock {
		t.Fatal("unknown source must default to BLOCK")
	}
	cache.Replace(map[string]ingest.ErrorPolicy{
		"skip-source":    ingest.ErrorPolicySkip,
		"degrade-source": ingest.ErrorPolicyDegrade,
		"bad-source":     ingest.ErrorPolicy("UNKNOWN"),
	})
	if cache.PolicyFor("skip-source") != ingest.ErrorPolicySkip ||
		cache.PolicyFor("degrade-source") != ingest.ErrorPolicyDegrade ||
		cache.PolicyFor("bad-source") != ingest.ErrorPolicyBlock {
		t.Fatalf("cache policies=%+v", cache.policies)
	}
}

func TestPostgresErrorPolicyRefresh_STD_NRM_01(t *testing.T) {
	pool := datasourceIntegrationPool(t)
	ctx := context.Background()
	store := NewPostgresStore(pool)
	scope := randomDatasourceScope(t)
	other := randomDatasourceScope(t)
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	service, err := NewService(store, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("new service: %v", err)
	}
	skipSource, err := service.CreateDatasource(ctx, scope, "operator-1", DatasourceCreateInput{
		Name: "跳过脏数据", Protocol: ProtocolHTTPPull, Mode: ModePull,
		Endpoint: "https://ingest.example.test/skip", SourceID: "source-skip-it",
		Config: map[string]any{"format": "json", "errorPolicy": "SKIP"},
	})
	if err != nil {
		t.Fatalf("create skip datasource: %v", err)
	}
	if _, err := service.CreateDatasource(ctx, scope, "operator-1", DatasourceCreateInput{
		Name: "降级解析", Protocol: ProtocolSyslog, Mode: ModePush, SourceID: "source-degrade-it",
		Config: map[string]any{"errorPolicy": "DEGRADE"},
	}); err != nil {
		t.Fatalf("create degrade datasource: %v", err)
	}
	if _, err := service.CreateDatasource(ctx, scope, "operator-1", DatasourceCreateInput{
		Name: "停用数据源", Protocol: ProtocolSyslog, Mode: ModePush, SourceID: "source-disabled-it",
		Config:  map[string]any{"errorPolicy": "SKIP"},
		Enabled: boolPtr(false),
	}); err != nil {
		t.Fatalf("create disabled datasource: %v", err)
	}

	cache := NewErrorPolicyCache()
	if err := cache.Refresh(ctx, store, scope); err != nil {
		t.Fatalf("refresh cache: %v", err)
	}
	if cache.PolicyFor("source-skip-it") != ingest.ErrorPolicySkip ||
		cache.PolicyFor("source-degrade-it") != ingest.ErrorPolicyDegrade ||
		cache.PolicyFor("source-disabled-it") != ingest.ErrorPolicyBlock ||
		cache.PolicyFor("unknown-source") != ingest.ErrorPolicyBlock {
		t.Fatalf("cached policies=%+v", cache.policies)
	}
	// 跨租户隔离：其他作用域看不到本作用域数据源配置。
	otherCache := NewErrorPolicyCache()
	if err := otherCache.Refresh(ctx, store, other); err != nil {
		t.Fatalf("refresh other cache: %v", err)
	}
	if otherCache.PolicyFor("source-skip-it") != ingest.ErrorPolicyBlock {
		t.Fatalf("other scope policies=%+v", otherCache.policies)
	}
	// 更新为 BLOCK 后刷新立即生效。
	if _, err := service.UpdateDatasource(ctx, scope, skipSource.DatasourceID, "operator-2",
		DatasourceUpdateInput{Config: map[string]any{"format": "json", "errorPolicy": "BLOCK"}}); err != nil {
		t.Fatalf("update datasource policy: %v", err)
	}
	if err := cache.Refresh(ctx, store, scope); err != nil {
		t.Fatalf("refresh updated cache: %v", err)
	}
	if cache.PolicyFor("source-skip-it") != ingest.ErrorPolicyBlock {
		t.Fatalf("updated policy=%q, want BLOCK", cache.PolicyFor("source-skip-it"))
	}
}
