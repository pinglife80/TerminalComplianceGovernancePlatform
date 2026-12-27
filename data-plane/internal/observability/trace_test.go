package observability_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tcgp/data-plane/internal/observability"
	"google.golang.org/grpc/metadata"
)

func TestTraceParentRoundTrip(t *testing.T) {
	traceID := observability.NewTraceID()
	traceParent := observability.TraceParent(traceID)
	if parsed := observability.ParseTraceParent(traceParent); parsed != traceID {
		t.Fatalf("parsed trace id = %q, want %q", parsed, traceID)
	}
	if observability.ParseTraceParent("00-00000000000000000000000000000000-1234567890abcdef-01") != "" {
		t.Fatal("all-zero trace id must be rejected")
	}
	if observability.ValidTraceID("not-a-trace") {
		t.Fatal("invalid trace id accepted")
	}
}

func TestHTTPMiddlewarePropagatesTrace(t *testing.T) {
	traceID := observability.NewTraceID()
	var logs bytes.Buffer
	logger := observability.NewLogger(&logs, "data-plane")
	handler := observability.Middleware(logger, http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if got := observability.TraceID(r.Context()); got != traceID {
				t.Fatalf("context trace id = %q, want %q", got, traceID)
			}
			w.WriteHeader(http.StatusNoContent)
		}))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	request.Header.Set(observability.HeaderTraceParent, observability.TraceParent(traceID))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)

	if got := response.Header().Get(observability.HeaderTraceID); got != traceID {
		t.Fatalf("response trace id = %q, want %q", got, traceID)
	}
	if !strings.Contains(logs.String(), `"trace_id":"`+traceID+`"`) {
		t.Fatalf("log missing trace id: %s", logs.String())
	}
}

func TestInjectHTTPPropagatesTraceParentAndXTtraceID(t *testing.T) {
	traceID := observability.NewTraceID()
	header := http.Header{}
	observability.InjectHTTP(header, traceID)

	if got := header.Get(observability.HeaderTraceID); got != traceID {
		t.Fatalf("X-Trace-Id = %q, want %q", got, traceID)
	}
	if got := observability.ParseTraceParent(header.Get(observability.HeaderTraceParent)); got != traceID {
		t.Fatalf("traceparent trace id = %q, want %q", got, traceID)
	}
	if got := observability.ExtractHTTPTraceID(header); got != traceID {
		t.Fatalf("extracted trace id = %q, want %q", got, traceID)
	}

	invalid := http.Header{}
	observability.InjectHTTP(invalid, "not-a-trace")
	if invalid.Get(observability.HeaderTraceID) != "" || invalid.Get(observability.HeaderTraceParent) != "" {
		t.Fatalf("invalid trace id must not inject headers: %v", invalid)
	}
}

func TestGRPCMetadataPropagation(t *testing.T) {
	traceID := observability.NewTraceID()
	incoming := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		observability.HeaderTraceParent, observability.TraceParent(traceID)))

	ctx, got := observability.FromGRPC(incoming)
	if got != traceID {
		t.Fatalf("grpc trace id = %q, want %q", got, traceID)
	}
	if observability.TraceID(ctx) != traceID {
		t.Fatal("trace id not stored in grpc context")
	}

	outgoing, ok := metadata.FromOutgoingContext(observability.InjectGRPC(ctx, traceID))
	if !ok {
		t.Fatal("outgoing metadata missing")
	}
	if values := outgoing.Get(strings.ToLower(observability.HeaderTraceID)); len(values) != 1 || values[0] != traceID {
		t.Fatalf("outgoing trace id = %v, want %s", values, traceID)
	}
}
