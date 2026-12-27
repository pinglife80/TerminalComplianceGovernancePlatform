package identity

import "testing"

func TestObservationFlags(t *testing.T) {
	attested, nat := ObservationFlags(map[string]any{
		"device.attested":      true,
		"network.nat_observed": "true",
	})
	if !attested || !nat {
		t.Fatalf("expected attested and nat flags, got %t/%t", attested, nat)
	}
	attested, nat = ObservationFlags(map[string]any{
		"device":  map[string]any{"attested": "yes"},
		"network": map[string]any{"nat": "false"},
	})
	if !attested || nat {
		t.Fatalf("expected nested attested only, got %t/%t", attested, nat)
	}
	attested, nat = ObservationFlags(map[string]any{"device.attested": "false"})
	if attested || nat {
		t.Fatalf("false flags must stay false, got %t/%t", attested, nat)
	}
}
