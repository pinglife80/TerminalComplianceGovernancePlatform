package alerting

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEmailAdapterSendsAggregateAlertThroughSMTP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen smtp: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	var mu sync.Mutex
	commands := []string{}
	dataMessages := []string{}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		write := func(line string) {
			_, _ = conn.Write([]byte(line + "\r\n"))
		}
		write("220 test ESMTP")
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				done <- nil
				return
			}
			line = strings.TrimRight(line, "\r\n")
			mu.Lock()
			commands = append(commands, line)
			mu.Unlock()
			switch {
			case strings.HasPrefix(line, "EHLO"):
				write("250-test")
				write("250 AUTH PLAIN")
			case strings.HasPrefix(line, "MAIL FROM"):
				write("250 2.1.0 Ok")
			case strings.HasPrefix(line, "RCPT TO"):
				write("250 2.1.5 Ok")
			case line == "DATA":
				write("354 End data with <CR><LF>.<CR><LF>")
				var message strings.Builder
				for {
					dataLine, err := reader.ReadString('\n')
					if err != nil {
						done <- err
						return
					}
					trimmed := strings.TrimRight(dataLine, "\r\n")
					if trimmed == "." {
						break
					}
					message.WriteString(dataLine)
				}
				mu.Lock()
				dataMessages = append(dataMessages, message.String())
				mu.Unlock()
				write("250 2.0.0 Ok")
			case line == "QUIT":
				write("221 2.0.0 Bye")
				done <- nil
				return
			default:
				write("250 2.0.0 Ok")
			}
		}
	}()

	adapter := NewEmailAdapter(
		listener.Addr().String(), "tcgp@example.test",
		[]string{"ops@example.test", "audit@example.test"}, "", nil, 2*time.Second)
	notification := Notification{
		ID: "notify-email-1", AlertID: "alt-email-1", EventType: EventCreated,
		AlertLevel: LevelHigh, AlertState: StateNew, AlertTitle: "高风险告警",
		AlertMessage: "device policy failed",
	}
	if err := adapter.Send(context.Background(), notification); err != nil {
		t.Fatalf("email send: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("smtp server: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("smtp server did not finish")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(commands) == 0 || !containsPrefix(commands, "MAIL FROM:<tcgp@example.test>") ||
		!containsPrefix(commands, "RCPT TO:<ops@example.test>") ||
		!containsPrefix(commands, "RCPT TO:<audit@example.test>") {
		t.Fatalf("unexpected smtp commands: %v", commands)
	}
	if len(dataMessages) != 1 {
		t.Fatalf("expected one data message, got %d", len(dataMessages))
	}
	message := dataMessages[0]
	if !strings.Contains(message, "Subject: =?UTF-8?B?") {
		t.Fatalf("missing encoded subject: %s", message)
	}
	parts := strings.SplitN(message, "\r\n\r\n", 2)
	if len(parts) != 2 {
		t.Fatalf("missing mime separator: %q", message)
	}
	encodedBody := strings.NewReplacer("\r\n", "", "\n", "").Replace(parts[1])
	bodyBytes, err := base64.StdEncoding.DecodeString(encodedBody)
	if err != nil {
		t.Fatalf("decode body: %v", err)
	}
	body := string(bodyBytes)
	if !strings.Contains(body, "notify-email-1") || !strings.Contains(body, "alt-email-1") ||
		!strings.Contains(body, "高风险告警") || !strings.Contains(body, "TCGP") {
		t.Fatalf("unexpected email body: %s", body)
	}
	if invalid := NewEmailAdapter("not-host-port", "bad-from", nil, "", nil, time.Second); invalid.Send(
		context.Background(), notification) == nil {
		t.Fatal("invalid email adapter config accepted")
	}
}

func containsPrefix(values []string, prefix string) bool {
	for _, value := range values {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func TestChannelWebhookAdapterSignsSmsAndImRequests(t *testing.T) {
	for _, channel := range []string{"sms", "im"} {
		t.Run(channel, func(t *testing.T) {
			secret := []byte("local-channel-secret-0123456789")
			var mu sync.Mutex
			var gotChannel, gotTimestamp, gotSignature, gotBody string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				mu.Lock()
				gotChannel = r.Header.Get("X-TCGP-Channel")
				gotTimestamp = r.Header.Get("X-TCGP-Timestamp")
				gotSignature = r.Header.Get("X-TCGP-Signature")
				gotBody = string(body)
				mu.Unlock()
				w.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			adapter := NewChannelWebhookAdapter(channel, server.URL+"/notify", time.Second)
			adapter.Secret = secret
			notification := Notification{
				ID: "notify-channel-1", AlertID: "alt-1", EventType: EventCreated,
				AlertLevel: LevelCritical, AlertState: StateNew, AlertTitle: "认证失败",
				AlertMessage: "message",
			}
			if err := adapter.Send(context.Background(), notification); err != nil {
				t.Fatalf("send: %v", err)
			}
			mu.Lock()
			defer mu.Unlock()
			if gotChannel != channel || !strings.Contains(gotBody, `"channel":"`+channel+`"`) ||
				!strings.Contains(gotBody, `"alert_id":"alt-1"`) {
				t.Fatalf("unexpected request channel=%q body=%s", gotChannel, gotBody)
			}
			mac := hmac.New(sha256.New, secret)
			_, _ = mac.Write([]byte(gotTimestamp))
			_, _ = mac.Write([]byte("."))
			_, _ = mac.Write([]byte(gotBody))
			if gotSignature != "sha256="+hex.EncodeToString(mac.Sum(nil)) {
				t.Fatalf("signature mismatch: %q", gotSignature)
			}
			if (&ChannelWebhookAdapter{Channel: channel}).Send(context.Background(), notification) == nil {
				t.Fatal("empty channel webhook url accepted")
			}
		})
	}
}

type failingNamedAdapter struct {
	name string
	err  error
}

func (a *failingNamedAdapter) Name() string                             { return a.name }
func (a *failingNamedAdapter) Send(context.Context, Notification) error { return a.err }

type succeedingAdapter struct{ calls *int }

func (a *succeedingAdapter) Name() string { return "success" }
func (a *succeedingAdapter) Send(context.Context, Notification) error {
	*a.calls++
	return nil
}

func TestChainAdapterFallsBackToNextChannel(t *testing.T) {
	calls := 0
	chain := &ChainAdapter{Adapters: []NotificationAdapter{
		&failingNamedAdapter{name: "email", err: fmt.Errorf("smtp down")},
		&succeedingAdapter{calls: &calls},
	}}
	if err := chain.Send(context.Background(), Notification{ID: "n1"}); err != nil {
		t.Fatalf("chain send: %v", err)
	}
	if calls != 1 {
		t.Fatalf("expected fallback adapter call, got %d", calls)
	}
	allFail := &ChainAdapter{Adapters: []NotificationAdapter{
		&failingNamedAdapter{name: "sms", err: fmt.Errorf("503")},
		&failingNamedAdapter{name: "log", err: fmt.Errorf("disk")},
	}}
	err := allFail.Send(context.Background(), Notification{ID: "n2"})
	if err == nil || !strings.Contains(err.Error(), "sms") || !strings.Contains(err.Error(), "disk") {
		t.Fatalf("expected joined errors, got %v", err)
	}
	if err := (&ChainAdapter{}).Send(context.Background(), Notification{}); err == nil {
		t.Fatal("empty chain accepted")
	}
}
