package metrics

import (
	"net/http"
	"sync/atomic"
)

// HTTPMetrics 统计数据面 HTTP 响应状态类，用于接口可用性 SLO（非 5xx 比例）。
// 仅按状态类聚合，标签基数固定，不含路径参数、设备或 L3 明细。
type HTTPMetrics struct {
	total        atomic.Uint64
	serverErrors atomic.Uint64
}

// HTTPSnapshot 是 HTTP 指标只读快照。
type HTTPSnapshot struct {
	Total        uint64 `json:"total"`
	ServerErrors uint64 `json:"server_errors"`
}

// NewHTTPMetrics 创建 HTTP 状态计数。
func NewHTTPMetrics() *HTTPMetrics {
	return &HTTPMetrics{}
}

// Wrap 包装 HTTP 处理器统计每个响应；状态类仅在进程内聚合，不记录请求内容。
func (m *HTTPMetrics) Wrap(next http.Handler) http.Handler {
	if m == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := &httpStatusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		m.total.Add(1)
		if recorder.status >= http.StatusInternalServerError {
			m.serverErrors.Add(1)
		}
	})
}

// Snapshot 返回 HTTP 计数快照。
func (m *HTTPMetrics) Snapshot() HTTPSnapshot {
	if m == nil {
		return HTTPSnapshot{}
	}
	return HTTPSnapshot{Total: m.total.Load(), ServerErrors: m.serverErrors.Load()}
}

type httpStatusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *httpStatusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
