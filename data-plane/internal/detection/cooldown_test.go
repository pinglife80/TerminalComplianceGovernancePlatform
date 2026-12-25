package detection_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/detection"
)

// STD-RULE 4.4/5：规则 window.cooldown 随 FAIL 结果与事件下发给处置消费端。
func TestRuleCooldownCarriedToFailResultAndEvent(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine := newEngine(t, rules)
	results, err := engine.Evaluate(t.Context(), testEvent())
	if err != nil || len(results) != 1 || results[0].Verdict != detection.VerdictFail {
		t.Fatalf("evaluate fail: results=%+v err=%v", results, err)
	}
	if results[0].CooldownMs != 600000 {
		t.Fatalf("FAIL cooldown_ms=%d, want 600000", results[0].CooldownMs)
	}
	event := detection.NewCloudEvent(results[0])
	if event.Data.CooldownMs != 600000 {
		t.Fatalf("cloud event cooldown_ms=%d, want 600000", event.Data.CooldownMs)
	}
	encoded, err := json.Marshal(event)
	if err != nil || !strings.Contains(string(encoded), `"cooldown_ms":600000`) {
		t.Fatalf("event json missing cooldown_ms: %s err=%v", encoded, err)
	}

	passEvent := testEvent()
	passEvent.Fields["device"].(map[string]any)["type"] = "printer"
	passResults, err := engine.Evaluate(t.Context(), passEvent)
	if err != nil || len(passResults) != 1 || passResults[0].Verdict != detection.VerdictPass {
		t.Fatalf("evaluate pass: results=%+v err=%v", passResults, err)
	}
	if passResults[0].CooldownMs != 0 || detection.NewCloudEvent(passResults[0]).Data.CooldownMs != 0 {
		t.Fatalf("PASS result must not carry cooldown_ms: %+v", passResults[0])
	}
}
