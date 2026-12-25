package alerting

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBuildDigestNotificationGroupsByWindowAndSummarizes(t *testing.T) {
	now := time.Date(2026, 12, 24, 18, 30, 0, 0, time.UTC)
	notifications := []Notification{
		{
			ID: "notify-2", AlertID: "alt-2", AlertLevel: LevelCritical,
			AlertState: StateAcknowledged, AlertTitle: "严重 B", AlertMessage: "消息 B",
			EventType: EventRecurred, AlertSource: SourceCapacity, AlertKind: "INGEST_DEAD_LETTER",
			Payload: []byte(`{"maintenance_window":"CHG-1 维护窗口"}`),
		},
		{
			ID: "notify-1", AlertID: "alt-1", AlertLevel: LevelHigh,
			AlertState: StateNew, AlertTitle: "高危 A", AlertMessage: "消息 A",
			EventType: EventCreated, AlertSource: SourceCapacity, AlertKind: "INGEST_DEAD_LETTER",
			Payload: []byte(`{"maintenance_window":"CHG-1 维护窗口"}`),
		},
		{
			ID: "notify-3", AlertID: "alt-3", AlertLevel: LevelLow,
			AlertState: StateNew, AlertTitle: "低危 C", AlertMessage: "消息 C",
			EventType: EventCreated, AlertSource: SourcePlatform,
			Payload: []byte(`{"maintenance_window":"CHG-2 维护窗口"}`),
		},
		{
			ID: "notify-4", AlertID: "alt-4", AlertLevel: LevelMedium,
			AlertState: StateNew, AlertTitle: "无标记", AlertMessage: "消息 D",
			Payload: []byte(`not-json`),
		},
	}
	groups := groupDeferredNotifications(notifications)
	if len(groups) != 3 ||
		len(groups["CHG-1 维护窗口"]) != 2 ||
		len(groups["CHG-2 维护窗口"]) != 1 ||
		len(groups["maintenance"]) != 1 {
		t.Fatalf("digest groups=%+v", groups)
	}
	digest, err := buildDigestNotification("CHG-1 维护窗口", groups["CHG-1 维护窗口"], now)
	if err != nil {
		t.Fatalf("build digest: %v", err)
	}
	if digest.EventType != EventDigest || digest.AlertLevel != LevelCritical ||
		!strings.Contains(digest.AlertTitle, "CHG-1 维护窗口") ||
		!strings.Contains(digest.AlertTitle, "2 条") ||
		!strings.Contains(digest.AlertMessage, "alt-1") ||
		!strings.Contains(digest.AlertMessage, "alt-2") ||
		!strings.Contains(digest.AlertMessage, "高危 A") ||
		!strings.Contains(digest.AlertMessage, "严重 B") {
		t.Fatalf("digest=%+v", digest)
	}
	var payload struct {
		NotificationID    string           `json:"notification_id"`
		AlertCount        int              `json:"alert_count"`
		MaintenanceWindow string           `json:"maintenance_window"`
		Digest            bool             `json:"digest"`
		Alerts            []map[string]any `json:"alerts"`
	}
	if err := json.Unmarshal(digest.Payload, &payload); err != nil {
		t.Fatalf("decode digest payload: %v", err)
	}
	if payload.NotificationID != digest.ID || payload.AlertCount != 2 ||
		payload.MaintenanceWindow != "CHG-1 维护窗口" || !payload.Digest || len(payload.Alerts) != 2 {
		t.Fatalf("digest payload=%+v", payload)
	}
	if payload.Alerts[0]["alert_id"] != "alt-1" || payload.Alerts[1]["alert_id"] != "alt-2" {
		t.Fatalf("digest alerts order=%+v", payload.Alerts)
	}
	repeat, err := buildDigestNotification("CHG-1 维护窗口", groups["CHG-1 维护窗口"], now.Add(time.Minute))
	if err != nil || repeat.ID != digest.ID || repeat.Payload == nil ||
		!strings.Contains(string(repeat.Payload), `"alert_count":2`) {
		t.Fatalf("repeat digest=%+v err=%v", repeat, err)
	}
	if deferredWindowName(Notification{Payload: []byte(`{"maintenance_window":" "}`)}) != "" {
		t.Fatal("blank maintenance window must not be treated as deferred marker")
	}
}
