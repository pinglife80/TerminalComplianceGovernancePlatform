package pipeline

import (
	"reflect"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/fingerprint"
	"github.com/tcgp/data-plane/internal/ingest"
)

// FR-IDN-03/§5.3：设备画像属性来自事件显式字段，指纹分类结果优先。
func TestExtractDeviceProfilePrefersClassification(t *testing.T) {
	event := ingest.NormalizedEvent{Fields: map[string]any{
		"device.vendor":     "EventVendor",
		"device.model":      "EventModel",
		"device.os_type":    "event-os",
		"device.os_version": "1.0",
		"device.open_ports": []any{float64(443), "22", float64(443), 8080},
	}}
	profile := extractDeviceProfile(event, &fingerprint.Classification{
		Vendor: "ClassVendor", Model: "ClassModel", OSType: "ClassOS",
	})
	if profile.Vendor != "ClassVendor" || profile.Model != "ClassModel" || profile.OSType != "ClassOS" {
		t.Fatalf("classification priority violated: %+v", profile)
	}
	if profile.OSVersion != "1.0" {
		t.Fatalf("os_version fallback=%q, want 1.0", profile.OSVersion)
	}
	if profile.OpenPorts != "[22,443,8080]" {
		t.Fatalf("open_ports=%q, want [22,443,8080]", profile.OpenPorts)
	}
}

func TestExtractDeviceProfileFallsBackToEventFields(t *testing.T) {
	event := ingest.NormalizedEvent{Fields: map[string]any{
		"vendor":         "  Acme  ",
		"model":          42,
		"device.os.type": "linux",
		"os.version":     "6.8.0",
		"device.ports":   "443, 22;22 8080",
	}}
	profile := extractDeviceProfile(event, nil)
	if profile.Vendor != "Acme" || profile.Model != "42" ||
		profile.OSType != "linux" || profile.OSVersion != "6.8.0" {
		t.Fatalf("profile=%+v", profile)
	}
	if profile.OpenPorts != "[22,443,8080]" {
		t.Fatalf("open_ports=%q, want [22,443,8080]", profile.OpenPorts)
	}
}

func TestExtractDeviceProfileNoOpenPortsLeavesEmpty(t *testing.T) {
	profile := extractDeviceProfile(ingest.NormalizedEvent{Fields: map[string]any{
		"device.open_ports": []any{"not-a-port", -1, 70000},
	}}, nil)
	if profile.OpenPorts != "" {
		t.Fatalf("open_ports=%q, want empty", profile.OpenPorts)
	}
}

func TestExtractDeviceProfileTruncatesLongAttributes(t *testing.T) {
	profile := extractDeviceProfile(ingest.NormalizedEvent{Fields: map[string]any{
		"device.vendor":     strings.Repeat("v", 200),
		"device.os_version": strings.Repeat("o", 100),
	}}, nil)
	if len(profile.Vendor) != 128 || len(profile.OSVersion) != 64 {
		t.Fatalf("vendor=%d osVersion=%d", len(profile.Vendor), len(profile.OSVersion))
	}
}

func TestParseOpenPortsAcceptsJSONStringAndDeduplicates(t *testing.T) {
	cases := []struct {
		name  string
		input any
		want  []int
	}{
		{name: "json array string", input: `[443, 22, 22]`, want: []int{22, 443}},
		{name: "comma separated", input: "8080, 22,443", want: []int{22, 443, 8080}},
		{name: "int slice", input: []int{65535, 0, 443}, want: []int{0, 443, 65535}},
		{name: "string slice", input: []string{"80", "443"}, want: []int{80, 443}},
		{name: "invalid values skipped", input: []any{-5, 65536, "abc", 80.5, 8080}, want: []int{8080}},
		{name: "empty string", input: "  ", want: []int{}},
		{name: "nil", input: nil, want: []int{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseOpenPorts(tc.input)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseOpenPorts(%v)=%v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestParseOpenPortsCapsAt256(t *testing.T) {
	all := make([]int, 0, 300)
	for port := 1; port <= 300; port++ {
		all = append(all, port)
	}
	got := parseOpenPorts(all)
	if len(got) != 256 {
		t.Fatalf("ports=%d, want 256", len(got))
	}
	if got[0] != 1 || got[255] != 256 {
		t.Fatalf("ports head/tail=%d/%d, want 1/256", got[0], got[255])
	}
}
