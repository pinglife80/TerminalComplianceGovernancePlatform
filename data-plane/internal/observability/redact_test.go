package observability_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/observability"
)

const (
	plainMAC  = "00:00:5E:00:53:01"
	plainIP   = "192.0.2.3"
	plainHost = "server-01"
	plainUser = "alice"
)

func TestRedactMapCoversL3Fields(t *testing.T) {
	redacted := observability.RedactMap(map[string]any{
		"mac":      plainMAC,
		"src_ip":   plainIP,
		"hostname": plainHost,
		"account":  plainUser,
		"message":  "connect " + plainIP + " from " + plainMAC,
		"nested": map[string]any{
			"dst_ip": plainIP,
		},
	})

	encoded := encode(redacted)
	for _, plaintext := range []string{plainMAC, plainIP, plainHost, plainUser} {
		if strings.Contains(encoded, plaintext) {
			t.Fatalf("redacted output contains %q: %s", plaintext, encoded)
		}
	}
	if !strings.Contains(encoded, "00:00:5E:xx:xx:xx") {
		t.Fatalf("MAC OUI not preserved: %s", encoded)
	}
	if !strings.Contains(encoded, "192.0.x.x") {
		t.Fatalf("IP prefix not preserved: %s", encoded)
	}
}

func TestLoggerRedactsAndCarriesTraceID(t *testing.T) {
	var buffer bytes.Buffer
	logger := observability.NewLogger(&buffer, "data-plane")
	traceID := observability.NewTraceID()
	ctx := observability.WithTraceID(context.Background(), traceID)

	logger.Info(ctx, "ingest failed", map[string]any{
		"mac":    plainMAC,
		"src_ip": plainIP,
		"error":  "dial " + plainIP + " failed",
	})

	output := buffer.String()
	if !strings.Contains(output, `"trace_id":"`+traceID+`"`) {
		t.Fatalf("log missing trace id: %s", output)
	}
	for _, plaintext := range []string{plainMAC, plainIP} {
		if strings.Contains(output, plaintext) {
			t.Fatalf("log contains L3 plaintext %q: %s", plaintext, output)
		}
	}
}

func encode(value any) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}
