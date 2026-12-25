package alerting

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNotificationTemplatesParseValidateAndRender(t *testing.T) {
	raw := `{
		"default": {"subject": "[TCGP] {{.Level}} {{.Title}}", "body": "{{.Title}}|{{.Message}}|{{.EventType}}|{{.State}}|{{.AlertID}}"},
		"email": {"body": "邮件正文 {{.Message}}"},
		"sms": {"body": "[{{.Level}}] {{.Title}}"}
	}`
	templates, err := ParseNotificationTemplates(raw)
	if err != nil {
		t.Fatalf("parse templates: %v", err)
	}
	if err := templates.Validate(); err != nil {
		t.Fatalf("validate templates: %v", err)
	}
	notification := Notification{
		ID: "notify-1", AlertID: "alt-1", EventType: EventCreated,
		AlertLevel: LevelHigh, AlertState: StateNew,
		AlertTitle: "标题\n含换行", AlertMessage: "消息内容",
		AlertSource: SourcePlatform, AlertKind: "DRILL", Channel: "email",
		Attempts: 1, MaxAttempts: 3,
	}
	email := templates.For("email")
	subject, body, err := email.Render("email", notification)
	if err != nil {
		t.Fatalf("render email: %v", err)
	}
	if subject != "[TCGP] HIGH 标题 含换行" || strings.ContainsAny(subject, "\r\n") {
		t.Fatalf("email subject=%q", subject)
	}
	if body != "邮件正文 消息内容" {
		t.Fatalf("email body=%q", body)
	}
	im := templates.For("im")
	subject, body, err = im.Render("im", notification)
	if err != nil || subject != "[TCGP] HIGH 标题 含换行" || body != "标题\n含换行|消息内容|CREATED|NEW|alt-1" {
		t.Fatalf("im subject=%q body=%q err=%v", subject, body, err)
	}
	empty := NotificationTemplates{}
	subject, body, err = empty.For("email").Render("email", notification)
	if err != nil || subject != "" || body != "" {
		t.Fatalf("empty template render subject=%q body=%q err=%v", subject, body, err)
	}
}

func TestParseNotificationTemplatesRejectsInvalidConfig(t *testing.T) {
	cases := []string{
		`{"unknown": {}}`,
		`{"email": {"body": "{{.Title"}}`,
		`{"email": {"body": "{{.Unknown}}"}}`,
		`{"email": {"subject": "a\r\nb"}}`,
		`{"email": {"body": "{{range .Title}}"}}`,
		`{"email": {"body": "` + strings.Repeat("a", 4001) + `"}}`,
		`{"email": {"body": ""}} {}`,
	}
	for _, raw := range cases {
		if _, err := ParseNotificationTemplates(raw); err == nil {
			t.Fatalf("invalid template config accepted: %s", raw)
		}
	}
	if templates, err := ParseNotificationTemplates("  "); err != nil || templates.Default != nil {
		t.Fatalf("empty config = %+v err=%v", templates, err)
	}
}

func TestEmailAdapterUsesConfiguredTemplate(t *testing.T) {
	notification := Notification{
		ID: "notify-template-1", AlertID: "alt-template-1", EventType: EventCreated,
		AlertLevel: LevelHigh, AlertState: StateNew, AlertTitle: "模板告警",
		AlertMessage: "policy failed",
	}
	message, err := buildAlertEmailWithTemplate(
		"tcgp@example.test", []string{"ops@example.test"}, notification,
		NotificationTemplate{
			Subject: "[{{.Level}}] {{.Title}}",
			Body:    "通知 {{.NotificationID}} 告警 {{.AlertID}} 状态 {{.State}} 消息 {{.Message}}",
		})
	if err != nil {
		t.Fatalf("build email template: %v", err)
	}
	parts := strings.SplitN(string(message), "\r\n\r\n", 2)
	if len(parts) != 2 {
		t.Fatalf("missing mime separator: %s", message)
	}
	header := parts[0]
	encodedSubject := ""
	for _, line := range strings.Split(header, "\r\n") {
		if strings.HasPrefix(line, "Subject: =?UTF-8?B?") {
			encodedSubject = strings.TrimSuffix(strings.TrimPrefix(line, "Subject: =?UTF-8?B?"), "?=")
		}
	}
	decodedSubject, err := base64.StdEncoding.DecodeString(encodedSubject)
	if err != nil || string(decodedSubject) != "[HIGH] 模板告警" {
		t.Fatalf("decoded subject=%q err=%v", decodedSubject, err)
	}
	bodyBytes, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\r\n", "", "\n", "").Replace(parts[1]))
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got := string(bodyBytes); got != "通知 notify-template-1 告警 alt-template-1 状态 NEW 消息 policy failed" {
		t.Fatalf("email body=%q", got)
	}
}

func TestNotificationAdaptersRenderConfiguredTemplates(t *testing.T) {
	var gotWebhook, gotChannel map[string]any
	var mu = make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		if r.Header.Get("X-TCGP-Channel") == "sms" {
			gotChannel = payload
		} else {
			gotWebhook = payload
		}
		mu <- struct{}{}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	notification := Notification{
		ID: "notify-adapter-1", AlertID: "alt-adapter-1", EventType: EventCreated,
		AlertLevel: LevelCritical, AlertState: StateNew, AlertTitle: "模板渠道",
		AlertMessage: "raw message", AlertSource: SourcePlatform, AlertKind: "DRILL",
		Channel: "sms", Attempts: 1, MaxAttempts: 3,
		Payload: []byte(`{"alert_id":"alt-adapter-1","existing":true}`),
	}
	webhook := NewWebhookAdapter(server.URL+"/webhook", time.Second)
	webhook.Template = NotificationTemplate{
		Subject: "主题 {{.Title}}", Body: "正文 {{.Message}}",
	}
	if err := webhook.Send(context.Background(), notification); err != nil {
		t.Fatalf("webhook send: %v", err)
	}
	<-mu
	if gotWebhook["subject"] != "主题 模板渠道" || gotWebhook["text"] != "正文 raw message" ||
		gotWebhook["existing"] != true {
		t.Fatalf("webhook payload=%+v", gotWebhook)
	}
	sms := NewChannelWebhookAdapter("sms", server.URL+"/sms", time.Second)
	sms.Template = NotificationTemplate{Subject: "短信 {{.Level}}", Body: "短信正文 {{.AlertID}}"}
	if err := sms.Send(context.Background(), notification); err != nil {
		t.Fatalf("sms send: %v", err)
	}
	<-mu
	if gotChannel["subject"] != "短信 CRITICAL" || gotChannel["message"] != "短信正文 alt-adapter-1" {
		t.Fatalf("sms payload=%+v", gotChannel)
	}

	var logBuffer bytes.Buffer
	logAdapter := NewLogAdapter(log.New(&logBuffer, "", 0))
	logAdapter.Template = NotificationTemplate{Body: "日志告警 {{.AlertID}} {{.State}}"}
	if err := logAdapter.Send(context.Background(), notification); err != nil {
		t.Fatalf("log send: %v", err)
	}
	if !strings.Contains(logBuffer.String(), "日志告警 alt-adapter-1 NEW") {
		t.Fatalf("log output=%q", logBuffer.String())
	}
}
