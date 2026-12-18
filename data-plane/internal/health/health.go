// Package health 提供数据面健康检查端点。
package health

import (
	"encoding/json"
	"net/http"
	"time"
)

type Response struct {
	Status   string `json:"status"`
	Service  string `json:"service"`
	Version  string `json:"version"`
	RegionID string `json:"region_id"`
	Time     string `json:"time"`
}

func NewHandler(regionID, version string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, Response{
			Status:   "UP",
			Service:  "data-plane",
			Version:  version,
			RegionID: regionID,
			Time:     time.Now().UTC().Format(time.RFC3339),
		})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}
