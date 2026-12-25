package detection_test

import (
	"testing"

	"github.com/tcgp/data-plane/internal/detection"
)

// 设备组标识随检测结果与 compliance.result.v1 事件下发，供设备组级策略/急停匹配；不引入 L3 明文。
func TestEnginePropagatesDeviceGroupToResultAndEvent(t *testing.T) {
	rules := loadRules(t, map[string]string{"usb.json": usbRule})
	engine := newEngine(t, rules)
	event := testEvent()
	event.Fields["device"].(map[string]any)["group"] = "finance"
	results, err := engine.Evaluate(t.Context(), event)
	if err != nil || len(results) != 1 {
		t.Fatalf("evaluate: results=%d err=%v", len(results), err)
	}
	if results[0].DeviceGroup != "finance" {
		t.Fatalf("result device group = %q", results[0].DeviceGroup)
	}
	cloudEvent := detection.NewCloudEvent(results[0])
	if cloudEvent.Data.DeviceGroup != "finance" {
		t.Fatalf("event device group = %q", cloudEvent.Data.DeviceGroup)
	}
}
