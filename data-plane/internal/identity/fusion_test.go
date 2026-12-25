package identity_test

import (
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/identity"
)

func TestSourceWeightMapsDesignWeights(t *testing.T) {
	cases := []struct {
		name                         string
		sourceType, sourceID, source string
		fallback                     float64
		want                         float64
	}{
		{"controller wins", "http_pull", "controller-1", "nac/controller", 0.9, 1.0},
		{"dhcp", "syslog", "dhcpd", "dhcp-server", 0.9, 0.95},
		{"snmp", "syslog", "snmp-trap", "core-sw", 0.9, 0.85},
		{"radius", "syslog", "radius-auth", "nas", 0.9, 0.8},
		{"dns", "syslog", "dns-resolver", "dns1", 0.9, 0.7},
		{"netflow", "http_pull", "netflow-collector", "flow", 0.9, 0.6},
		{"fallback trust", "syslog", "syslog-e2e", "finance-ws", 0.9, 0.9},
		{"default", "syslog", "syslog-e2e", "finance-ws", 0, identity.SourceWeightDefault},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got := identity.SourceWeight(testCase.sourceType, testCase.sourceID, testCase.source, testCase.fallback)
			if got != testCase.want {
				t.Fatalf("SourceWeight = %v, want %v", got, testCase.want)
			}
		})
	}
}

func TestDecayAndEffectiveScore(t *testing.T) {
	if got := identity.Decay(0); got != 1 {
		t.Fatalf("Decay(0) = %v", got)
	}
	if got := identity.Decay(-time.Hour); got != 1 {
		t.Fatalf("Decay(negative) = %v", got)
	}
	if got := identity.Decay(24 * time.Hour); got != 0.5 {
		t.Fatalf("Decay(24h) = %v, want 0.5", got)
	}
	if got := identity.Decay(48 * time.Hour); got != 0.25 {
		t.Fatalf("Decay(48h) = %v, want 0.25", got)
	}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	if got := identity.EffectiveScore(0.8, now.Add(-24*time.Hour), now); got != 0.4 {
		t.Fatalf("EffectiveScore = %v, want 0.4", got)
	}
	if got := identity.EffectiveScore(0.8, time.Time{}, now); got != 0 {
		t.Fatalf("EffectiveScore zero observed = %v, want 0", got)
	}
}

func TestShouldReplaceByWeightDecayAndTime(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time {
		value := now.Add(-d)
		return &value
	}
	// 高可信控制器 1 小时前 0.9×decay ≈ 0.875 > NetFlow 新观测 0.54，保留当前。
	if identity.ShouldReplace(0.9, ago(time.Hour), 0.54, now, now) {
		t.Fatal("recent high-trust binding must not be replaced by lower-trust observation")
	}
	// 48 小时前的高可信绑定衰减到 0.225，NetFlow 新观测 0.54 胜出。
	if !identity.ShouldReplace(0.9, ago(48*time.Hour), 0.54, now, now) {
		t.Fatal("decayed high-trust binding should be replaced by fresh observation")
	}
	// 同分时较新观测胜出。
	if !identity.ShouldReplace(0.54, ago(time.Hour), 0.54, now, now) {
		t.Fatal("same score with newer observation should replace")
	}
	// 同分且当前更新时保留当前。
	if identity.ShouldReplace(0.54, &now, 0.54, now.Add(-time.Hour), now) {
		t.Fatal("same score with older observation must not replace")
	}
	// 同时间同分且基础分相同保留当前，基础分更高时替换。
	if identity.ShouldReplace(0.54, &now, 0.54, now, now) {
		t.Fatal("identical score/time must keep current binding")
	}
	if !identity.ShouldReplace(0.54, &now, 0.6, now, now) {
		t.Fatal("higher base score at same time should replace")
	}
	// 无当前观测时应直接采用新观测。
	if !identity.ShouldReplace(0, nil, 0.1, now, now) {
		t.Fatal("missing current observation should be replaced")
	}
	// 候选基础分无效时不替换。
	if identity.ShouldReplace(0.5, ago(time.Hour), 0, now, now) {
		t.Fatal("zero candidate score must not replace")
	}
}

func TestBaseScoreAndQualityFactor(t *testing.T) {
	if got := identity.QualityFactor(0.9, 0.8); got != 0.9 {
		t.Fatalf("QualityFactor score = %v", got)
	}
	if got := identity.QualityFactor(0, 0.8); got != 0.8 {
		t.Fatalf("QualityFactor fallback trust = %v", got)
	}
	if got := identity.QualityFactor(0, 0); got != 1 {
		t.Fatalf("QualityFactor default = %v", got)
	}
	if got := identity.BaseScore(0.95, 0.9); got != 0.855 {
		t.Fatalf("BaseScore = %v, want 0.855", got)
	}
	if got := identity.BaseScore(2, 3); got != 1 {
		t.Fatalf("BaseScore clamp = %v, want 1", got)
	}
}
