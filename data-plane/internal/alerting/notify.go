package alerting

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"
)

// NotificationAdapter 是告警通知渠道 SPI；实现失败必须返回错误，不能吞错。
type NotificationAdapter interface {
	Name() string
	Send(ctx context.Context, notification Notification) error
}

// LogAdapter 将通知摘要写入日志，作为本地/降级渠道，不包含 L3 明文。
type LogAdapter struct {
	Logger *log.Logger
}

func NewLogAdapter(logger *log.Logger) *LogAdapter {
	if logger == nil {
		logger = log.Default()
	}
	return &LogAdapter{Logger: logger}
}

func (a *LogAdapter) Name() string { return "log" }

func (a *LogAdapter) Send(_ context.Context, notification Notification) error {
	logger := a.Logger
	if logger == nil {
		logger = log.Default()
	}
	logger.Printf("alert notification id=%s alert=%s event=%s level=%s state=%s attempts=%d",
		notification.ID, notification.AlertID, notification.EventType,
		notification.AlertLevel, notification.AlertState, notification.Attempts)
	return nil
}

// WebhookAdapter 通过 HTTP POST 发送告警通知；仅返回状态摘要，不记录响应正文。
// Secret 非空时按规范附加 X-TCGP-Timestamp 与 X-TCGP-Signature（HMAC-SHA256(timestamp + "." + payload)）。
type WebhookAdapter struct {
	URL    string
	Client *http.Client
	Secret []byte
}

func NewWebhookAdapter(url string, timeout time.Duration) *WebhookAdapter {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &WebhookAdapter{
		URL:    url,
		Client: &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}},
	}
}

func (a *WebhookAdapter) Name() string { return "webhook" }

func (a *WebhookAdapter) Send(ctx context.Context, notification Notification) error {
	if a == nil || a.URL == "" {
		return fmt.Errorf("alerting: webhook url is empty")
	}
	payload := notification.Payload
	if len(payload) == 0 {
		encoded, err := json.Marshal(map[string]any{
			"notification_id": notification.ID, "alert_id": notification.AlertID,
			"event_type": notification.EventType, "level": notification.AlertLevel,
			"state": notification.AlertState, "title": notification.AlertTitle,
		})
		if err != nil {
			return fmt.Errorf("alerting: encode webhook payload: %w", err)
		}
		payload = encoded
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.URL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("alerting: build webhook request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", notification.ID)
	if len(a.Secret) > 0 {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, a.Secret)
		_, _ = mac.Write([]byte(timestamp))
		_, _ = mac.Write([]byte("."))
		_, _ = mac.Write(payload)
		request.Header.Set("X-TCGP-Timestamp", timestamp)
		request.Header.Set("X-TCGP-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("alerting: webhook request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("alerting: webhook returned HTTP %d", response.StatusCode)
	}
	return nil
}
