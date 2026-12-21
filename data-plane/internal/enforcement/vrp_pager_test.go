package enforcement

import (
	"strings"
	"testing"
)

func TestVRPPagerHandlesSplitMoreMarker(t *testing.T) {
	pager := &vrpPager{prompt: vrpPromptPattern}
	chunks := []string{
		"line1\n---- Mo",
		"re ----\nline2\n<DE",
		"MO>\n",
	}
	sawMore := false
	for _, chunk := range chunks {
		if pager.Feed(chunk) {
			sawMore = true
		}
	}
	if !sawMore {
		t.Fatal("expected pager to detect More marker")
	}
	if !pager.Done() {
		t.Fatal("expected prompt to terminate output")
	}
	output := pager.Output()
	if strings.Contains(output, vrpMoreMarker) {
		t.Fatalf("output still contains More marker: %q", output)
	}
	if !strings.Contains(output, "line1") || !strings.Contains(output, "line2") {
		t.Fatalf("output lost content: %q", output)
	}
}

func TestVRPPagerWaitsForPrompt(t *testing.T) {
	pager := &vrpPager{prompt: vrpPromptPattern}
	if pager.Feed("partial output\n") {
		t.Fatal("unexpected More marker")
	}
	if pager.Done() {
		t.Fatal("output without prompt should not be done")
	}
	pager.Feed("<DEMO>\n")
	if !pager.Done() {
		t.Fatal("expected prompt to terminate output")
	}
}
