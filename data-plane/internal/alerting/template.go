package alerting

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/template"
	"unicode/utf8"
)

const (
	maxTemplateSubjectRunes = 256
	maxTemplateBodyRunes    = 4000
)

// NotificationTemplate 定义单个通知渠道的主题与正文模板（FR-ALT-02/系统设计 §5.8）。
// 支持 {{.Title}}、{{.Message}}、{{.Level}}、{{.State}}、{{.EventType}}、{{.AlertID}}、
// {{.NotificationID}}、{{.Source}}、{{.Kind}}、{{.Channel}}、{{.Attempts}}、{{.MaxAttempts}} 占位符。
type NotificationTemplate struct {
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
}

// NotificationTemplates 按渠道覆盖通知模板；未配置的渠道回落到 default，再未配置则使用内置默认模板。
type NotificationTemplates struct {
	Default *NotificationTemplate `json:"default,omitempty"`
	Email   *NotificationTemplate `json:"email,omitempty"`
	Webhook *NotificationTemplate `json:"webhook,omitempty"`
	SMS     *NotificationTemplate `json:"sms,omitempty"`
	IM      *NotificationTemplate `json:"im,omitempty"`
	Log     *NotificationTemplate `json:"log,omitempty"`
}

type notificationTemplateData struct {
	NotificationID string
	AlertID        string
	EventType      string
	Level          string
	State          string
	Title          string
	Message        string
	Source         string
	Kind           string
	Channel        string
	Attempts       int
	MaxAttempts    int
}

func templateData(notification Notification) notificationTemplateData {
	return notificationTemplateData{
		NotificationID: notification.ID,
		AlertID:        notification.AlertID,
		EventType:      string(notification.EventType),
		Level:          string(notification.AlertLevel),
		State:          string(notification.AlertState),
		Title:          notification.AlertTitle,
		Message:        notification.AlertMessage,
		Source:         string(notification.AlertSource),
		Kind:           notification.AlertKind,
		Channel:        notification.Channel,
		Attempts:       notification.Attempts,
		MaxAttempts:    notification.MaxAttempts,
	}
}

// ParseNotificationTemplates 解析并校验通知模板 JSON 配置；空字符串表示使用内置默认模板。
func ParseNotificationTemplates(raw string) (NotificationTemplates, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return NotificationTemplates{}, nil
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	var templates NotificationTemplates
	if err := decoder.Decode(&templates); err != nil {
		return NotificationTemplates{}, fmt.Errorf("alerting: decode notification templates: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return NotificationTemplates{}, errors.New("alerting: notification templates must be a single JSON object")
	}
	if err := templates.Validate(); err != nil {
		return NotificationTemplates{}, err
	}
	return templates, nil
}

// Validate 校验各渠道模板语法、占位符与长度；错误信息包含渠道名便于定位配置。
func (t NotificationTemplates) Validate() error {
	channels := []struct {
		name     string
		template *NotificationTemplate
	}{
		{"default", t.Default}, {"email", t.Email}, {"webhook", t.Webhook},
		{"sms", t.SMS}, {"im", t.IM}, {"log", t.Log},
	}
	for _, channel := range channels {
		if channel.template == nil {
			continue
		}
		if err := channel.template.validate(channel.name); err != nil {
			return err
		}
	}
	return nil
}

func (t *NotificationTemplate) validate(channel string) error {
	if t == nil {
		return nil
	}
	if utf8.RuneCountInString(t.Subject) > maxTemplateSubjectRunes {
		return fmt.Errorf("alerting: %s 通知主题模板不能超过 %d 字符", channel, maxTemplateSubjectRunes)
	}
	if utf8.RuneCountInString(t.Body) > maxTemplateBodyRunes {
		return fmt.Errorf("alerting: %s 通知正文模板不能超过 %d 字符", channel, maxTemplateBodyRunes)
	}
	if hasControlChars(t.Subject) {
		return fmt.Errorf("alerting: %s 通知主题模板不能包含控制字符或换行", channel)
	}
	sample := notificationTemplateData{
		NotificationID: "notify-sample", AlertID: "alt-sample",
		EventType: string(EventCreated), Level: string(LevelHigh), State: string(StateNew),
		Title: "示例告警", Message: "示例消息", Source: string(SourcePlatform),
		Kind: "SAMPLE", Channel: channel, Attempts: 1, MaxAttempts: 3,
	}
	for field, raw := range map[string]string{"subject": t.Subject, "body": t.Body} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if _, err := executeNotificationTemplate(raw, sample); err != nil {
			return fmt.Errorf("alerting: %s 通知%s模板非法: %w", channel, field, err)
		}
	}
	return nil
}

// For 返回指定渠道生效模板（渠道模板优先，缺省字段回落到 default）。
func (t NotificationTemplates) For(channel string) NotificationTemplate {
	var selected *NotificationTemplate
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case "email":
		selected = t.Email
	case "webhook":
		selected = t.Webhook
	case "sms":
		selected = t.SMS
	case "im":
		selected = t.IM
	case "log":
		selected = t.Log
	}
	if selected == nil {
		selected = t.Default
	}
	result := NotificationTemplate{}
	if selected != nil {
		result = *selected
	}
	if t.Default != nil {
		if result.Subject == "" {
			result.Subject = t.Default.Subject
		}
		if result.Body == "" {
			result.Body = t.Default.Body
		}
	}
	return result
}

// Render 按通知数据渲染模板字段；未配置的字段返回空字符串，由渠道适配器使用内置默认格式。
func (t NotificationTemplate) Render(channel string, notification Notification) (subject, body string, err error) {
	data := templateData(notification)
	if strings.TrimSpace(t.Subject) != "" {
		rendered, renderErr := executeNotificationTemplate(t.Subject, data)
		if renderErr != nil {
			return "", "", fmt.Errorf("alerting: render %s notification subject: %w", channel, renderErr)
		}
		subject = sanitizeHeaderValue(rendered)
	}
	if strings.TrimSpace(t.Body) != "" {
		rendered, renderErr := executeNotificationTemplate(t.Body, data)
		if renderErr != nil {
			return "", "", fmt.Errorf("alerting: render %s notification body: %w", channel, renderErr)
		}
		body = rendered
	}
	return subject, body, nil
}

func executeNotificationTemplate(raw string, data notificationTemplateData) (string, error) {
	parsed, err := template.New("notification").Option("missingkey=error").Parse(raw)
	if err != nil {
		return "", err
	}
	var buffer bytes.Buffer
	if err := parsed.Execute(&buffer, data); err != nil {
		return "", err
	}
	return buffer.String(), nil
}

func sanitizeHeaderValue(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, char := range value {
		if char == '\r' || char == '\n' || char < 0x20 || char == 0x7f {
			builder.WriteRune(' ')
			continue
		}
		builder.WriteRune(char)
	}
	return strings.Join(strings.Fields(builder.String()), " ")
}
