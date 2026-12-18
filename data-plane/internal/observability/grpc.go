package observability

import (
	"context"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const grpcTraceIDKey = "x-trace-id"

// FromGRPC 从入站 gRPC metadata 提取或生成 trace_id，并写入上下文与响应头。
func FromGRPC(ctx context.Context) (context.Context, string) {
	traceID := ""
	if incoming, ok := metadata.FromIncomingContext(ctx); ok {
		if value := firstMetadataValue(incoming, HeaderTraceParent); value != "" {
			traceID = ParseTraceParent(value)
		}
		if traceID == "" {
			candidate := firstMetadataValue(incoming, HeaderTraceID)
			if ValidTraceID(candidate) {
				traceID = candidate
			}
		}
	}
	if traceID == "" {
		traceID = NewTraceID()
	}
	ctx = WithTraceID(ctx, traceID)
	_ = grpc.SetHeader(ctx, metadata.Pairs(grpcTraceIDKey, traceID))
	return ctx, traceID
}

// InjectGRPC 将 trace_id 写入出站 gRPC metadata。
func InjectGRPC(ctx context.Context, traceID string) context.Context {
	if !ValidTraceID(traceID) {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx,
		HeaderTraceParent, TraceParent(traceID),
		grpcTraceIDKey, traceID)
}

// UnaryServerInterceptor 统一处理 gRPC 链路的 trace 透传与访问日志。
func UnaryServerInterceptor(logger *Logger) grpc.UnaryServerInterceptor {
	return func(
		ctx context.Context,
		request any,
		info *grpc.UnaryServerInfo,
		handler grpc.UnaryHandler,
	) (any, error) {
		ctx, _ = FromGRPC(ctx)
		started := time.Now()
		response, err := handler(ctx, request)
		if logger != nil {
			fields := map[string]any{
				"method":      info.FullMethod,
				"duration_ms": time.Since(started).Milliseconds(),
				"error":       err != nil,
			}
			logger.Info(ctx, "grpc request", fields)
		}
		return response, err
	}
}

func firstMetadataValue(incoming metadata.MD, key string) string {
	values := incoming.Get(strings.ToLower(key))
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
