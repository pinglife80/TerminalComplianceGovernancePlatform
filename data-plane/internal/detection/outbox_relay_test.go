package detection

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSanitizeOutboxErrorTruncatesAndRedactsCredentials(t *testing.T) {
	err := errors.New("postgres://test-user:url-secret@db.local/database " +
		"password=password-secret token=token-secret " + strings.Repeat("界", 600))
	text := sanitizeOutboxError(err)
	if utf8.RuneCountInString(text) != maxOutboxErrorRunes {
		t.Fatalf("error length = %d, want %d", utf8.RuneCountInString(text), maxOutboxErrorRunes)
	}
	for _, secret := range []string{"url-secret", "password-secret", "token-secret"} {
		if strings.Contains(text, secret) {
			t.Fatalf("sanitized error contains credential %q", secret)
		}
	}
	if !strings.Contains(text, "[redacted]") {
		t.Fatalf("sanitized error lacks redaction marker: %q", text)
	}
}

// #150 性能基线：逐条同步投递不得等待 kafka-go 默认 1s BatchTimeout。
func TestNewKafkaProducerUsesLowBatchTimeout(t *testing.T) {
	producer := NewKafkaProducer([]string{"127.0.0.1:9092"}, "")
	if producer == nil || producer.writer == nil {
		t.Fatal("producer is nil")
	}
	if producer.writer.BatchTimeout != 5*time.Millisecond {
		t.Fatalf("BatchTimeout = %v, want 5ms", producer.writer.BatchTimeout)
	}
	if producer.topic != defaultOutboxTopic {
		t.Fatalf("topic = %q, want %q", producer.topic, defaultOutboxTopic)
	}
	if producer.writer.Transport != nil {
		t.Fatal("plaintext producer must leave Transport nil (typed-nil interface would panic)")
	}
}

func TestSanitizeOutboxErrorRedactsSyntheticL3Values(t *testing.T) {
	text := sanitizeOutboxError(errors.New("device 00:00:5E:00:53:01 at 192.0.2.10"))
	for _, plaintext := range []string{"00:00:5E:00:53:01", "192.0.2.10"} {
		if strings.Contains(text, plaintext) {
			t.Fatalf("sanitized error contains synthetic L3 value %q", plaintext)
		}
	}
}

func TestNewKafkaMessageUsesStableDeviceHashAndTraceHeader(t *testing.T) {
	event := OutboxEvent{
		ID:           "4d23798d-92b2-4f3b-a42d-24e2a1cbde2f",
		DeviceIDHash: strings.Repeat("ab", 32),
		Payload:      json.RawMessage(`{"id":"event-id"}`),
		Headers: map[string]string{
			"trace_id": "trace-test",
			"password": "must-not-be-forwarded",
		},
	}
	message := newKafkaMessage(defaultOutboxTopic, event)
	if string(message.Key) != event.DeviceIDHash {
		t.Fatalf("message key = %q, want %q", message.Key, event.DeviceIDHash)
	}
	if string(message.Key) == event.ID {
		t.Fatal("message key must not use the random outbox ID")
	}
	if string(message.Value) != string(event.Payload) {
		t.Fatalf("message value = %s, want %s", message.Value, event.Payload)
	}
	if message.Topic != "detected.results" {
		t.Fatalf("topic = %q, want detected.results", message.Topic)
	}
	if len(message.Headers) != 1 || message.Headers[0].Key != "trace_id" ||
		string(message.Headers[0].Value) != "trace-test" {
		t.Fatalf("unexpected Kafka headers: %+v", message.Headers)
	}
}
