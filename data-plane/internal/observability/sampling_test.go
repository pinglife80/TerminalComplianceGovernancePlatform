package observability

import "testing"

func TestShouldSampleAlwaysKeepsErrorAndSlow(t *testing.T) {
	if !ShouldSample("00000000000000000000000000000001", true, false) {
		t.Fatal("error trace must be sampled")
	}
	if !ShouldSample("00000000000000000000000000000001", false, true) {
		t.Fatal("slow trace must be sampled")
	}
	if ShouldSample("", false, false) {
		t.Fatal("empty normal trace must not be sampled")
	}
}

func TestShouldSampleDeterministicOnePercent(t *testing.T) {
	sampled := 0
	const total = 10000
	for i := 0; i < total; i++ {
		traceID := NewTraceID()
		first := ShouldSample(traceID, false, false)
		if ShouldSample(traceID, false, false) != first {
			t.Fatalf("sampling decision changed for trace %s", traceID)
		}
		if first {
			sampled++
		}
	}
	if sampled == 0 || sampled > total/20 {
		t.Fatalf("expected approximately 1%% sampled, got %d/%d", sampled, total)
	}
}
