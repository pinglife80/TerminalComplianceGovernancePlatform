// Package observability 提供 trace 透传、结构化日志与 L3 脱敏能力。
package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	// HeaderTraceParent 是 W3C Trace Context 请求头。
	HeaderTraceParent = "traceparent"
	// HeaderTraceID 是简化 trace 透传请求头，值为 32 位小写十六进制。
	HeaderTraceID = "X-Trace-Id"
)

type traceIDKey struct{}

var (
	traceIDPattern     = regexp.MustCompile(`^[0-9a-f]{32}$`)
	spanIDPattern      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	zeroTraceIDPattern = regexp.MustCompile(`^0+$`)
)

// NewTraceID 生成 32 位小写十六进制 trace_id。
func NewTraceID() string {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		// crypto/rand 失败极罕见，退化为纳秒时间填充，保证链路仍有标识。
		now := time.Now().UnixNano()
		for index := range buffer {
			buffer[index] = byte(now >> (8 * (index % 8)))
		}
	}
	return hex.EncodeToString(buffer[:])
}

// NewSpanID 生成 16 位小写十六进制 span_id。
func NewSpanID() string {
	var buffer [8]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "0000000000000001"
	}
	return hex.EncodeToString(buffer[:])
}

// ValidTraceID 校验 trace_id 是否为非全零的 32 位小写十六进制。
func ValidTraceID(value string) bool {
	return traceIDPattern.MatchString(value) && !zeroTraceIDPattern.MatchString(value)
}

// TraceParent 生成采样开启的 W3C traceparent。
func TraceParent(traceID string) string {
	if !ValidTraceID(traceID) {
		traceID = NewTraceID()
	}
	return "00-" + traceID + "-" + NewSpanID() + "-01"
}

// ParseTraceParent 从 W3C traceparent 中提取合法 trace_id，非法时返回空串。
func ParseTraceParent(value string) string {
	parts := strings.Split(strings.TrimSpace(value), "-")
	if len(parts) != 4 || parts[0] != "00" {
		return ""
	}
	if !spanIDPattern.MatchString(parts[2]) {
		return ""
	}
	if !ValidTraceID(parts[1]) {
		return ""
	}
	return parts[1]
}

// WithTraceID 将 trace_id 写入上下文。
func WithTraceID(ctx context.Context, traceID string) context.Context {
	if !ValidTraceID(traceID) {
		return ctx
	}
	return context.WithValue(ctx, traceIDKey{}, traceID)
}

// TraceID 从上下文读取 trace_id，缺失时返回空串。
func TraceID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	value, _ := ctx.Value(traceIDKey{}).(string)
	return value
}

// ExtractHTTPTraceID 按 traceparent、X-Trace-Id 顺序提取 trace_id。
func ExtractHTTPTraceID(header http.Header) string {
	if traceID := ParseTraceParent(header.Get(HeaderTraceParent)); traceID != "" {
		return traceID
	}
	if traceID := strings.TrimSpace(header.Get(HeaderTraceID)); ValidTraceID(traceID) {
		return traceID
	}
	return ""
}

// InjectHTTP 将 trace_id 写入出站请求头。
func InjectHTTP(header http.Header, traceID string) {
	if !ValidTraceID(traceID) {
		return
	}
	header.Set(HeaderTraceParent, TraceParent(traceID))
	header.Set(HeaderTraceID, traceID)
}

// RequestTraceID 返回请求已有 trace_id，缺失时生成新值。
func RequestTraceID(request *http.Request) string {
	if request == nil {
		return NewTraceID()
	}
	if traceID := ExtractHTTPTraceID(request.Header); traceID != "" {
		return traceID
	}
	return NewTraceID()
}

// Middleware 为每个 HTTP 请求注入 trace_id、回写响应头并输出可关联的访问日志。
func Middleware(logger *Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		traceID := RequestTraceID(r)
		ctx := WithTraceID(r.Context(), traceID)
		w.Header().Set(HeaderTraceID, traceID)
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		started := time.Now()
		next.ServeHTTP(recorder, r.WithContext(ctx))
		if logger != nil {
			logger.Info(ctx, "http request", map[string]any{
				"method":      r.Method,
				"path":        r.URL.Path,
				"status":      recorder.status,
				"duration_ms": time.Since(started).Milliseconds(),
				"remote_addr": r.RemoteAddr,
			})
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}
