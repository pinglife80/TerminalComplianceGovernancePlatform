package alerting

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// NotificationAdapter 是告警通知渠道 SPI；实现失败必须返回错误，不能吞错。
type NotificationAdapter interface {
	Name() string
	Send(ctx context.Context, notification Notification) error
}

// LogAdapter 将通知摘要写入日志，作为本地/降级渠道，不包含 L3 明文。
type LogAdapter struct {
	Logger   *log.Logger
	Template NotificationTemplate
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
	subject, body, err := a.Template.Render("log", notification)
	if err != nil {
		return err
	}
	if strings.TrimSpace(body) != "" {
		logger.Print(body)
		return nil
	}
	if strings.TrimSpace(subject) != "" {
		logger.Print(subject)
		return nil
	}
	logger.Printf("alert notification id=%s alert=%s event=%s level=%s state=%s attempts=%d",
		notification.ID, notification.AlertID, notification.EventType,
		notification.AlertLevel, notification.AlertState, notification.Attempts)
	return nil
}

// WebhookAdapter 通过 HTTP POST 发送告警通知；仅返回状态摘要，不记录响应正文。
// Secret 非空时按规范附加 X-TCGP-Timestamp 与 X-TCGP-Signature（HMAC-SHA256(timestamp + "." + payload)）。
type WebhookAdapter struct {
	URL      string
	Client   *http.Client
	Secret   []byte
	Template NotificationTemplate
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
	templateConfigured := strings.TrimSpace(a.Template.Subject) != "" || strings.TrimSpace(a.Template.Body) != ""
	if templateConfigured {
		var object map[string]any
		if len(payload) > 0 {
			if err := json.Unmarshal(payload, &object); err != nil || object == nil {
				return fmt.Errorf("alerting: webhook payload must be a JSON object for template rendering")
			}
		} else {
			object = map[string]any{
				"notification_id": notification.ID, "alert_id": notification.AlertID,
				"event_type": notification.EventType, "level": notification.AlertLevel,
				"state": notification.AlertState, "title": notification.AlertTitle,
			}
		}
		subject, body, err := a.Template.Render("webhook", notification)
		if err != nil {
			return err
		}
		if subject != "" {
			object["subject"] = subject
		}
		if body != "" {
			object["text"] = body
		}
		encoded, err := json.Marshal(object)
		if err != nil {
			return fmt.Errorf("alerting: encode webhook payload: %w", err)
		}
		payload = encoded
	} else if len(payload) == 0 {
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

// ChannelWebhookAdapter 是 SMS/IM 等 HTTP 网关通知渠道适配器（FR-ALT-02 渠道 SPI）。
// 仅发送告警摘要字段（不含 L3 明文）；Secret 非空时附加 X-TCGP-Timestamp/X-TCGP-Signature。
type ChannelWebhookAdapter struct {
	Channel  string
	URL      string
	Client   *http.Client
	Secret   []byte
	Template NotificationTemplate
}

func NewChannelWebhookAdapter(channel, url string, timeout time.Duration) *ChannelWebhookAdapter {
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	return &ChannelWebhookAdapter{
		Channel: channel, URL: url,
		Client: &http.Client{Timeout: timeout, Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}},
	}
}

func (a *ChannelWebhookAdapter) Name() string {
	if a == nil || a.Channel == "" {
		return "channel"
	}
	return a.Channel
}

func (a *ChannelWebhookAdapter) Send(ctx context.Context, notification Notification) error {
	if a == nil || strings.TrimSpace(a.URL) == "" {
		return fmt.Errorf("alerting: %s url is empty", a.Name())
	}
	object := map[string]any{
		"channel": a.Name(), "notification_id": notification.ID, "alert_id": notification.AlertID,
		"event_type": notification.EventType, "level": notification.AlertLevel,
		"state": notification.AlertState, "title": notification.AlertTitle,
		"message": notification.AlertMessage,
	}
	subject, body, err := a.Template.Render(a.Name(), notification)
	if err != nil {
		return err
	}
	if subject != "" {
		object["subject"] = subject
	}
	if body != "" {
		object["message"] = body
	}
	payload, err := json.Marshal(object)
	if err != nil {
		return fmt.Errorf("alerting: encode %s payload: %w", a.Name(), err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.URL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("alerting: build %s request: %w", a.Name(), err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", notification.ID)
	request.Header.Set("X-TCGP-Channel", a.Name())
	if len(a.Secret) > 0 {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		request.Header.Set("X-TCGP-Timestamp", timestamp)
		request.Header.Set("X-TCGP-Signature", "sha256="+hex.EncodeToString(
			hmacSignature(a.Secret, timestamp, payload)))
	}
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 3 * time.Second}
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("alerting: %s request failed: %w", a.Name(), err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("alerting: %s returned HTTP %d", a.Name(), response.StatusCode)
	}
	return nil
}

func hmacSignature(secret []byte, timestamp string, payload []byte) []byte {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(timestamp))
	_, _ = mac.Write([]byte("."))
	_, _ = mac.Write(payload)
	return mac.Sum(nil)
}

// EmailAdapter 通过 SMTP 发送告警摘要邮件（FR-ALT-02），支持 STARTTLS 与 AUTH PLAIN；
// 正文仅包含告警元数据与摘要，不包含 L3 明文或原始报文。
type EmailAdapter struct {
	SMTPAddr string
	From     string
	To       []string
	Username string
	Password string
	Timeout  time.Duration
	Template NotificationTemplate
}

func NewEmailAdapter(addr, from string, to []string, username string, password []byte, timeout time.Duration) *EmailAdapter {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &EmailAdapter{
		SMTPAddr: strings.TrimSpace(addr), From: strings.TrimSpace(from),
		To: append([]string(nil), to...), Username: strings.TrimSpace(username),
		Password: string(password), Timeout: timeout,
	}
}

func (a *EmailAdapter) Name() string { return "email" }

func (a *EmailAdapter) Send(ctx context.Context, notification Notification) error {
	if a == nil || strings.TrimSpace(a.SMTPAddr) == "" || strings.TrimSpace(a.From) == "" || len(a.To) == 0 {
		return errors.New("alerting: email smtp address, from and recipients are required")
	}
	host, _, err := net.SplitHostPort(a.SMTPAddr)
	if err != nil || strings.TrimSpace(host) == "" {
		return errors.New("alerting: email smtp address must be host:port")
	}
	if _, err := mail.ParseAddress(a.From); err != nil || hasControlChars(a.From) {
		return errors.New("alerting: email from address is invalid")
	}
	recipients := make([]string, 0, len(a.To))
	for _, raw := range a.To {
		address := strings.TrimSpace(raw)
		if _, err := mail.ParseAddress(address); err != nil || hasControlChars(address) {
			return errors.New("alerting: email recipient address is invalid")
		}
		recipients = append(recipients, address)
	}
	timeout := a.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", a.SMTPAddr)
	if err != nil {
		return fmt.Errorf("alerting: email connect failed: %w", err)
	}
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("alerting: email handshake failed: %w", err)
	}
	defer func() { _ = client.Close() }()
	if ok, _ := client.Extension("STARTTLS"); ok {
		// NFR-SEC-01 / G-11：SMTP STARTTLS 最低 TLS 1.3。
		if err := client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS13}); err != nil {
			return fmt.Errorf("alerting: email starttls failed: %w", err)
		}
	}
	if a.Username != "" {
		auth := smtp.PlainAuth("", a.Username, a.Password, host)
		if err := client.Auth(auth); err != nil {
			return fmt.Errorf("alerting: email auth failed: %w", err)
		}
	}
	if err := client.Mail(a.From); err != nil {
		return fmt.Errorf("alerting: email sender rejected: %w", err)
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("alerting: email recipient rejected: %w", err)
		}
	}
	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("alerting: email data rejected: %w", err)
	}
	message, err := buildAlertEmailWithTemplate(a.From, recipients, notification, a.Template)
	if err != nil {
		_ = writer.Close()
		return err
	}
	if _, err := writer.Write(message); err != nil {
		_ = writer.Close()
		return fmt.Errorf("alerting: email write failed: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("alerting: email send failed: %w", err)
	}
	_ = client.Quit()
	return nil
}

func buildAlertEmail(from string, recipients []string, notification Notification) []byte {
	message, _ := buildAlertEmailWithTemplate(from, recipients, notification, NotificationTemplate{})
	return message
}

func buildAlertEmailWithTemplate(
	from string, recipients []string, notification Notification, template NotificationTemplate,
) ([]byte, error) {
	templateSubject, templateBody, err := template.Render("email", notification)
	if err != nil {
		return nil, err
	}
	subject := templateSubject
	if subject == "" {
		subject = sanitizeHeaderValue(fmt.Sprintf("[TCGP] 告警 %s %s (%s)",
			notification.AlertLevel, notification.AlertTitle, notification.EventType))
	}
	body := templateBody
	if body == "" {
		body = fmt.Sprintf(
			"TCGP 平台告警通知（仅摘要，不含 L3 明文）\n"+
				"通知: %s\n告警: %s\n事件: %s\n级别: %s\n状态: %s\n标题: %s\n消息: %s\n",
			notification.ID, notification.AlertID, notification.EventType,
			notification.AlertLevel, notification.AlertState, notification.AlertTitle,
			notification.AlertMessage)
	}
	var builder strings.Builder
	builder.WriteString("From: " + from + "\r\n")
	builder.WriteString("To: " + strings.Join(recipients, ", ") + "\r\n")
	builder.WriteString("Subject: =?UTF-8?B?" + base64.StdEncoding.EncodeToString([]byte(subject)) + "?=\r\n")
	builder.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	builder.WriteString("MIME-Version: 1.0\r\n")
	builder.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	builder.WriteString("Content-Transfer-Encoding: base64\r\n\r\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(body))
	for len(encoded) > 76 {
		builder.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	builder.WriteString(encoded + "\r\n")
	return []byte(builder.String()), nil
}

func hasControlChars(value string) bool {
	for _, ch := range value {
		if ch == '\r' || ch == '\n' || ch < 0x20 || ch == 0x7f {
			return true
		}
	}
	return false
}

// ChainAdapter 按顺序尝试多个通知渠道：前序渠道失败后降级到下一渠道（FR-ALT-02）。
type ChainAdapter struct {
	Adapters []NotificationAdapter
}

func (c *ChainAdapter) Name() string { return "chain" }

func (c *ChainAdapter) Send(ctx context.Context, notification Notification) error {
	if c == nil || len(c.Adapters) == 0 {
		return errors.New("alerting: no notification adapters configured")
	}
	var errs []error
	for _, adapter := range c.Adapters {
		if adapter == nil {
			continue
		}
		if err := adapter.Send(ctx, notification); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", adapter.Name(), err))
			continue
		}
		return nil
	}
	if len(errs) == 0 {
		return errors.New("alerting: no notification adapters configured")
	}
	return errors.Join(errs...)
}

// Select 按升级渠道偏好（逗号分隔）返回仅包含命中渠道的链路；无命中时返回 nil 由调用方回退全局链路。
func (c *ChainAdapter) Select(channels string) NotificationAdapter {
	if c == nil {
		return nil
	}
	allowed := map[string]bool{}
	for _, part := range strings.Split(channels, ",") {
		if name := strings.ToLower(strings.TrimSpace(part)); name != "" {
			allowed[name] = true
		}
	}
	if len(allowed) == 0 {
		return nil
	}
	selected := make([]NotificationAdapter, 0, len(c.Adapters))
	for _, adapter := range c.Adapters {
		if adapter != nil && allowed[strings.ToLower(adapter.Name())] {
			selected = append(selected, adapter)
		}
	}
	if len(selected) == 0 {
		return nil
	}
	return &ChainAdapter{Adapters: selected}
}
