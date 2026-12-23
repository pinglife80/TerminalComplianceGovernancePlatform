package journey

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/enforcement"
	"github.com/tcgp/data-plane/internal/identity"
	"github.com/tcgp/data-plane/internal/l3"
)

type fakeAudit struct {
	mu      sync.Mutex
	records []map[string]any
}

func (f *fakeAudit) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/demo/audit", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Roles") != "ADMIN" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var record map[string]any
		if err := json.NewDecoder(r.Body).Decode(&record); err != nil {
			http.Error(w, "bad body", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.records = append(f.records, record)
		f.mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"recorded":true}`))
	})
	mux.HandleFunc("GET /api/v1/audit", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		records := append([]map[string]any(nil), f.records...)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"total": len(records), "records": records})
	})
	return mux
}

func TestRunCoversHappyAndFailureCases(t *testing.T) {
	audit := &fakeAudit{}
	server := httptest.NewServer(audit.handler())
	t.Cleanup(server.Close)

	kms, err := l3.NewLocalFakeKMSWithHMACKeys(nil, map[string][]byte{
		"tenant-master": []byte("test-hmac-key-00000000000000000000"),
	})
	if err != nil {
		t.Fatalf("new fake KMS: %v", err)
	}
	source, err := l3.NewKMSHMACSaltSource(kms, map[string]string{
		"11111111-1111-4111-8111-111111111111": "tenant-master",
	})
	if err != nil {
		t.Fatalf("new salt source: %v", err)
	}
	deriver, err := identity.NewDeriver([]byte("0123456789abcdef0123456789abcdef"), source)
	if err != nil {
		t.Fatalf("new deriver: %v", err)
	}
	options := Options{
		TenantID:        "11111111-1111-4111-8111-111111111111",
		RegionID:        "22222222-2222-4222-8222-222222222222",
		RulesPath:       "../../../tests/e2e/rules",
		Deriver:         deriver,
		ControlPlaneURL: server.URL,
		Now:             func() time.Time { return time.Date(2026, 12, 19, 8, 0, 0, 0, time.UTC) },
		MaxAttempts:     2,
		BaseBackoff:     time.Millisecond,
	}

	cases := []struct {
		name          string
		failure       Failure
		expectedState enforcement.State
		readback      string
	}{
		{"happy", FailureNone, enforcement.StateSucceeded, "MATCHED"},
		{"command rejected", FailureCommandRejected, enforcement.StateFailed, "MISMATCH"},
		{"readback mismatch", FailureReadbackMismatch, enforcement.StateRolledBack, "MISMATCH"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			report, err := Run(context.Background(), options, tc.failure)
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if report.Status != "PASS" {
				t.Fatalf("status = %s, error = %s", report.Status, report.Error)
			}
			if report.ActionState != tc.expectedState {
				t.Fatalf("action state = %s, want %s", report.ActionState, tc.expectedState)
			}
			if report.Readback != tc.readback {
				t.Fatalf("readback = %s, want %s", report.Readback, tc.readback)
			}
			if !report.AuditVisible {
				t.Fatal("audit record should be visible")
			}
			if len(report.Steps) != 4 {
				t.Fatalf("steps = %d, want 4", len(report.Steps))
			}
			if tc.failure == FailureCommandRejected && report.Attempts != 1 {
				t.Fatalf("attempts = %d, want 1 for non-retryable rejection", report.Attempts)
			}
		})
	}
}

func TestHandlerRejectsUnknownFailure(t *testing.T) {
	handler := NewHandler(Options{})
	request := httptest.NewRequest(http.MethodPost, "/api/v1/demo/journey?failure=unknown", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", recorder.Code)
	}
}
