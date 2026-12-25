package l3

import (
	"strings"
	"testing"
)

func TestDefaultMaskPolicyCompat_STD_DATA_06(t *testing.T) {
	if got := DefaultMaskPolicy().MaskHostname("finance-ws-014-01"); got != "fi***01" {
		t.Fatalf("default hostname mask = %q", got)
	}
	if got := DefaultMaskPolicy().MaskIP("192.0.2.23"); got != "192.0.***.***" {
		t.Fatalf("default ipv4 mask = %q", got)
	}
	if got := DefaultMaskPolicy().MaskIP("2001:db8:0:0:0:0:0:1"); got != "2001:***:***:***:***:***:***:***" {
		t.Fatalf("default ipv6 mask = %q", got)
	}
	if got := DefaultMaskPolicy().MaskMAC("00:00:5E:00:53:01"); got != "00:00:5e:**:**:**" {
		t.Fatalf("default mac mask = %q", got)
	}
	if got := MaskAccount("alice"); got != "a***" {
		t.Fatalf("default account mask = %q", got)
	}
	if got := MaskAccount(""); got != "***" {
		t.Fatalf("default account mask(empty) = %q", got)
	}
}

func TestMaskPolicyCustomAndZeroValue_STD_DATA_06(t *testing.T) {
	policy, err := ParseMaskPolicy("#", 1, 1, 1, 0, 1, 0)
	if err != nil {
		t.Fatalf("parse mask policy: %v", err)
	}
	if got := policy.MaskHostname("finance-ws-014-01"); got != "f#1" {
		t.Fatalf("custom hostname mask = %q", got)
	}
	if got := policy.MaskIP("192.0.2.23"); got != "192.#.#.#" {
		t.Fatalf("custom ipv4 mask = %q", got)
	}
	if got := policy.MaskIP("2001:db8::1"); got != "#:#:#:#" {
		t.Fatalf("custom ipv6 zero keep mask = %q", got)
	}
	if got := policy.MaskMAC("00:00:5e:00:53:01"); got != "00:**:**:**:**:**" {
		t.Fatalf("custom mac mask = %q", got)
	}
	if got := policy.MaskAccount("alice"); got != "#" {
		t.Fatalf("custom account mask = %q", got)
	}

	strict, err := ParseMaskPolicy("REDACTED", 0, 0, 0, 0, 0, 0)
	if err != nil {
		t.Fatalf("parse strict policy: %v", err)
	}
	if got := strict.MaskHostname("finance-ws-014-01"); got != "REDACTED" {
		t.Fatalf("strict hostname mask = %q", got)
	}
	if got := strict.MaskIP("192.0.2.23"); got != "REDACTED.REDACTED.REDACTED.REDACTED" {
		t.Fatalf("strict ipv4 mask = %q", got)
	}
	if got := strict.MaskAccount("alice"); got != "REDACTED" {
		t.Fatalf("strict account mask = %q", got)
	}

	zero := MaskPolicy{}
	if got := zero.MaskHostname("finance-ws-014-01"); got != "fi***01" {
		t.Fatalf("zero value policy should fall back to default, got %q", got)
	}
	if got := zero.MaskIP(""); got != "***" {
		t.Fatalf("zero value policy empty ip = %q", got)
	}
}

func TestParseMaskPolicyRejectsInvalid_STD_DATA_06(t *testing.T) {
	cases := []struct {
		name                                                 string
		placeholder                                          string
		hostPrefix, hostSuffix, ipv4, ipv6, mac, accountChar int
	}{
		{"empty placeholder", "", 2, 2, 2, 1, 3, 1},
		{"too long placeholder", strings.Repeat("x", 17), 2, 2, 2, 1, 3, 1},
		{"space placeholder", "a b", 2, 2, 2, 1, 3, 1},
		{"dot placeholder", "..", 2, 2, 2, 1, 3, 1},
		{"colon placeholder", "::", 2, 2, 2, 1, 3, 1},
		{"negative hostname prefix", "***", -1, 2, 2, 1, 3, 1},
		{"weaker hostname prefix", "***", 3, 2, 2, 1, 3, 1},
		{"weaker hostname suffix", "***", 2, 3, 2, 1, 3, 1},
		{"weaker ipv4", "***", 2, 2, 3, 1, 3, 1},
		{"weaker ipv6", "***", 2, 2, 2, 2, 3, 1},
		{"weaker mac", "***", 2, 2, 2, 1, 4, 1},
		{"weaker account", "***", 2, 2, 2, 1, 3, 2},
	}
	for _, tc := range cases {
		if _, err := ParseMaskPolicy(tc.placeholder, tc.hostPrefix, tc.hostSuffix, tc.ipv4, tc.ipv6, tc.mac, tc.accountChar); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
	if summary := DefaultMaskPolicy().Format(); !strings.Contains(summary, "placeholder=***") ||
		!strings.Contains(summary, "macOctets=3") {
		t.Fatalf("mask policy format = %q", summary)
	}
}
