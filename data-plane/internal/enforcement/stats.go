package enforcement

import (
	"encoding/json"
	"net/http"
	"sync/atomic"
)

// Stats 记录处置指令的终态计数与回读对账差异；标签基数固定。
type Stats struct {
	succeeded      atomic.Uint64
	failed         atomic.Uint64
	rolledBack     atomic.Uint64
	reconcileDiffs atomic.Uint64
}

// StatsSnapshot 是执行指标的只读快照。
type StatsSnapshot struct {
	Total                     uint64  `json:"total"`
	Succeeded                 uint64  `json:"succeeded"`
	Failed                    uint64  `json:"failed"`
	RolledBack                uint64  `json:"rolled_back"`
	SuccessRate               float64 `json:"success_rate"`
	ReconciliationDifferences uint64  `json:"reconciliation_differences"`
}

func NewStats() *Stats {
	return &Stats{}
}

func (s *Stats) MarkSucceeded()  { s.succeeded.Add(1) }
func (s *Stats) MarkFailed()     { s.failed.Add(1) }
func (s *Stats) MarkRolledBack() { s.rolledBack.Add(1) }
func (s *Stats) MarkReconciliationDiff(count int) {
	if count > 0 {
		s.reconcileDiffs.Add(uint64(count))
	}
}

func (s *Stats) Snapshot() StatsSnapshot {
	succeeded := s.succeeded.Load()
	failed := s.failed.Load()
	rolledBack := s.rolledBack.Load()
	total := succeeded + failed + rolledBack
	rate := 0.0
	if total > 0 {
		rate = float64(succeeded) / float64(total)
	}
	return StatsSnapshot{
		Total:                     total,
		Succeeded:                 succeeded,
		Failed:                    failed,
		RolledBack:                rolledBack,
		SuccessRate:               rate,
		ReconciliationDifferences: s.reconcileDiffs.Load(),
	}
}

type statsResponse struct {
	Enforcement StatsSnapshot `json:"enforcement"`
}

// NewStatsHandler 暴露执行终态计数与对账差异，不返回设备或指令明细。
func NewStatsHandler(stats *Stats) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(statsResponse{Enforcement: stats.Snapshot()})
	})
}
