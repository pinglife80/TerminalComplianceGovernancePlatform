package journey

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/tcgp/data-plane/internal/observability"
)

// NewHandler 暴露演示旅程 HTTP 端点，仅在 DEMO_MODE 开启时注册。
func NewHandler(options Options) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		failure := Failure(r.URL.Query().Get("failure"))
		switch failure {
		case FailureNone, FailureCommandRejected, FailureReadbackMismatch:
		default:
			http.Error(w, "unknown failure: "+string(failure), http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		options.TraceID = observability.TraceID(ctx)
		report, err := Run(ctx, options, failure)
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "FAIL", "error": err.Error()})
			return
		}
		if report.Status != "PASS" {
			w.WriteHeader(http.StatusUnprocessableEntity)
		}
		_ = json.NewEncoder(w).Encode(report)
	})
}
