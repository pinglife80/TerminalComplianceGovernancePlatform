package alerting

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

const maxDigestMessageRunes = 4000

// deferredWindowName 从通知载荷提取维护窗口名称；存在该标记表示通知在窗口内被延迟。
func deferredWindowName(notification Notification) string {
	if len(notification.Payload) == 0 {
		return ""
	}
	var payload map[string]any
	if err := json.Unmarshal(notification.Payload, &payload); err != nil {
		return ""
	}
	window, _ := payload["maintenance_window"].(string)
	return strings.TrimSpace(window)
}

// groupDeferredNotifications 按维护窗口名称聚合窗口结束后待补发的通知。
func groupDeferredNotifications(notifications []Notification) map[string][]Notification {
	groups := map[string][]Notification{}
	for _, notification := range notifications {
		window := deferredWindowName(notification)
		if window == "" {
			window = "maintenance"
		}
		groups[window] = append(groups[window], notification)
	}
	return groups
}

// buildDigestNotification 将同一维护窗口内延迟的通知合并为一条摘要通知（系统设计 §5.8：
// 静默窗口内不通知但保留记录，窗口结束补发摘要）。仅包含告警元数据与摘要，不含 L3 明文。
func buildDigestNotification(
	window string, notifications []Notification, now time.Time,
) (Notification, error) {
	if len(notifications) == 0 {
		return Notification{}, fmt.Errorf("alerting: digest requires at least one notification")
	}
	window = strings.TrimSpace(window)
	if window == "" {
		window = "maintenance"
	}
	ordered := append([]Notification(nil), notifications...)
	sort.SliceStable(ordered, func(left, right int) bool {
		if ordered[left].AlertID != ordered[right].AlertID {
			return ordered[left].AlertID < ordered[right].AlertID
		}
		return ordered[left].ID < ordered[right].ID
	})
	ids := make([]string, 0, len(ordered))
	alerts := make([]map[string]any, 0, len(ordered))
	lines := make([]string, 0, len(ordered)+1)
	level := LevelLow
	state := ordered[0].AlertState
	source := ordered[0].AlertSource
	channel := ordered[0].Channel
	maxAttempts := ordered[0].MaxAttempts
	attempts := ordered[0].Attempts
	for _, notification := range ordered {
		ids = append(ids, notification.ID)
		if levelRank(notification.AlertLevel) > levelRank(level) {
			level = notification.AlertLevel
		}
		if notification.Attempts > attempts {
			attempts = notification.Attempts
		}
		if notification.MaxAttempts > maxAttempts {
			maxAttempts = notification.MaxAttempts
		}
		alerts = append(alerts, map[string]any{
			"notification_id": notification.ID,
			"alert_id":        notification.AlertID,
			"event_type":      notification.EventType,
			"level":           notification.AlertLevel,
			"state":           notification.AlertState,
			"title":           notification.AlertTitle,
			"message":         notification.AlertMessage,
			"source":          notification.AlertSource,
			"kind":            notification.AlertKind,
		})
		lines = append(lines, fmt.Sprintf("- [%s] %s (alertId=%s state=%s event=%s) %s",
			notification.AlertLevel, notification.AlertTitle, notification.AlertID,
			notification.AlertState, notification.EventType, notification.AlertMessage))
	}
	digest := sha256.Sum256([]byte(window + "|" + strings.Join(ids, ",")))
	suffix := hex.EncodeToString(digest[:8])
	title := fmt.Sprintf("维护窗口 %s 结束告警摘要 (%d 条)", window, len(ordered))
	message := truncateRunes(
		fmt.Sprintf("TCGP 维护窗口 %s 结束告警摘要（共 %d 条，仅摘要，不含 L3 明文）\n%s",
			window, len(ordered), strings.Join(lines, "\n")),
		maxDigestMessageRunes)
	payload, err := json.Marshal(map[string]any{
		"notification_id":    "digest-" + suffix,
		"alert_id":           "maintenance:" + window,
		"event_type":         string(EventDigest),
		"level":              string(level),
		"state":              string(state),
		"title":              title,
		"message":            message,
		"source":             string(source),
		"kind":               "MAINTENANCE_DIGEST",
		"maintenance_window": window,
		"digest":             true,
		"alert_count":        len(ordered),
		"alerts":             alerts,
	})
	if err != nil {
		return Notification{}, fmt.Errorf("alerting: encode digest payload: %w", err)
	}
	return Notification{
		ID:           "digest-" + suffix,
		AlertID:      "maintenance:" + window,
		AlertTitle:   title,
		AlertLevel:   level,
		AlertState:   state,
		AlertMessage: message,
		AlertSource:  source,
		AlertKind:    "MAINTENANCE_DIGEST",
		EventType:    EventDigest,
		Channel:      channel,
		Attempts:     attempts,
		MaxAttempts:  maxAttempts,
		Payload:      payload,
	}, nil
}

func levelRank(level Level) int {
	switch level {
	case LevelCritical:
		return 4
	case LevelHigh:
		return 3
	case LevelMedium:
		return 2
	case LevelLow:
		return 1
	default:
		return 0
	}
}
