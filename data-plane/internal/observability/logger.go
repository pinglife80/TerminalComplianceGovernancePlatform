package observability

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"
)

// Logger 输出 JSON 结构化日志，统一携带 service 与 trace_id，并对字段做 L3 脱敏。
type Logger struct {
	mu      sync.Mutex
	out     io.Writer
	service string
	now     func() time.Time
}

// NewLogger 创建结构化日志器；out 为空时写入标准错误。
func NewLogger(out io.Writer, service string) *Logger {
	if out == nil {
		out = os.Stderr
	}
	return &Logger{out: out, service: service, now: time.Now}
}

// Info 输出 INFO 级别日志。
func (l *Logger) Info(ctx context.Context, message string, fields map[string]any) {
	l.log(ctx, "INFO", message, fields)
}

// Warn 输出 WARN 级别日志。
func (l *Logger) Warn(ctx context.Context, message string, fields map[string]any) {
	l.log(ctx, "WARN", message, fields)
}

// Error 输出 ERROR 级别日志。
func (l *Logger) Error(ctx context.Context, message string, fields map[string]any) {
	l.log(ctx, "ERROR", message, fields)
}

func (l *Logger) log(ctx context.Context, level, message string, fields map[string]any) {
	entry := map[string]any{
		"time":    l.now().UTC().Format(time.RFC3339Nano),
		"level":   level,
		"service": l.service,
		"msg":     message,
	}
	if traceID := TraceID(ctx); traceID != "" {
		entry["trace_id"] = traceID
	}
	if fields != nil {
		entry["fields"] = RedactMap(fields)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	encoder := json.NewEncoder(l.out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(entry)
}
