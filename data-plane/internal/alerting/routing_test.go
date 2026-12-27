package alerting

import (
	"context"
	"testing"
)

type namedCaptureAdapter struct {
	name string
	sent *[]string
}

func (a *namedCaptureAdapter) Name() string { return a.name }
func (a *namedCaptureAdapter) Send(_ context.Context, _ Notification) error {
	*a.sent = append(*a.sent, a.name)
	return nil
}

func TestParseEscalationChannels(t *testing.T) {
	first, second, err := ParseEscalationChannels("HIGH=webhook,email/webhook,sms;CRITICAL=webhook,email,sms/primary")
	if err != nil {
		t.Fatalf("parse escalation channels: %v", err)
	}
	if first[LevelHigh] != "webhook,email" || second[LevelHigh] != "webhook,sms" ||
		first[LevelCritical] != "webhook,email,sms" || second[LevelCritical] != "" {
		t.Fatalf("unexpected channels first=%v second=%v", first, second)
	}
	for _, raw := range []string{"HIGH=webhook", "FATAL=webhook/email", "HIGH=webhook,bad/email", "HIGH=email/email;HIGH=sms/email"} {
		if _, _, err := ParseEscalationChannels(raw); err == nil {
			t.Fatalf("invalid escalation channels accepted: %q", raw)
		}
	}
}

func TestChainAdapterSelect(t *testing.T) {
	var sent []string
	chain := &ChainAdapter{Adapters: []NotificationAdapter{
		&namedCaptureAdapter{name: "webhook", sent: &sent},
		&namedCaptureAdapter{name: "email", sent: &sent},
		&namedCaptureAdapter{name: "log", sent: &sent},
	}}
	selected := chain.Select("email,log")
	if selected == nil {
		t.Fatal("expected selected chain")
	}
	if err := selected.Send(context.Background(), Notification{ID: "n1"}); err != nil {
		t.Fatalf("send selected: %v", err)
	}
	if len(sent) != 1 || sent[0] != "email" {
		t.Fatalf("selected chain sent=%v", sent)
	}
	if chain.Select("sms") != nil {
		t.Fatal("unmatched channel must return nil for fallback")
	}
}
