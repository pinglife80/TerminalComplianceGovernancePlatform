package plugin

import (
	"context"
	"math"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"
)

func otelPluginBytes(message []byte, field uint64, payload []byte) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.BytesType)
	return protowire.AppendBytes(message, payload)
}

func otelPluginString(message []byte, field uint64, value string) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.BytesType)
	return protowire.AppendString(message, value)
}

func otelPluginVarint(message []byte, field uint64, value uint64) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.VarintType)
	return protowire.AppendVarint(message, value)
}

func otelPluginFixed64(message []byte, field uint64, value uint64) []byte {
	message = protowire.AppendTag(message, protowire.Number(field), protowire.Fixed64Type)
	return protowire.AppendFixed64(message, value)
}

func otelPluginLogsProto() []byte {
	record := otelPluginFixed64(nil, 1, 1766656800000000000)
	record = otelPluginVarint(record, 2, 9)
	record = otelPluginString(record, 3, "INFO")
	record = otelPluginBytes(record, 5, otelPluginString(nil, 1, "grpc log"))
	record = otelPluginBytes(record, 6, func() []byte {
		kv := otelPluginString(nil, 1, "host.name")
		return otelPluginBytes(kv, 2, otelPluginString(nil, 1, "edge-grpc"))
	}())
	scopeLogs := otelPluginBytes(nil, 1, otelPluginString(nil, 1, "collector"))
	scopeLogs = otelPluginBytes(scopeLogs, 2, record)
	resourceLogs := otelPluginBytes(nil, 2, scopeLogs)
	return otelPluginBytes(nil, 1, resourceLogs)
}

func otelPluginMetricsProto() []byte {
	point := otelPluginFixed64(nil, 3, 1766656800000000000)
	point = otelPluginFixed64(point, 4, math.Float64bits(0.42))
	gauge := otelPluginBytes(nil, 1, point)
	metric := otelPluginString(nil, 1, "cpu_usage")
	metric = otelPluginString(metric, 3, "1")
	metric = otelPluginBytes(metric, 5, gauge)
	scopeMetrics := otelPluginBytes(nil, 1, otelPluginString(nil, 1, "meter"))
	scopeMetrics = otelPluginBytes(scopeMetrics, 2, metric)
	resourceMetrics := otelPluginBytes(nil, 2, scopeMetrics)
	return otelPluginBytes(nil, 1, resourceMetrics)
}

func TestOTelPluginProtobufAndGRPC_STD_ING_03(t *testing.T) {
	httpAddr := freeTCPAddr(t)
	grpcAddr := freeTCPAddr(t)
	const token = "otel-http-token-0123456789abcdef"
	handler := &capturePluginHandler{}
	instance := NewOTelHTTPPlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": httpAddr, "grpcAddr": grpcAddr, "token": token, "sourceId": "otel-proto",
	}); err != nil {
		t.Fatalf("initialize otel plugin: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- instance.Start(ctx, handler) }()
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("otel plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("otel plugin did not stop after cancel")
		}
	}()
	httpURL := "http://" + httpAddr + "/v1/logs"
	waitOTelReady(t, httpURL)
	waitForCondition(t, 3*time.Second, func() bool {
		conn, err := net.DialTimeout("tcp", grpcAddr, 200*time.Millisecond)
		if err != nil {
			time.Sleep(20 * time.Millisecond)
			return false
		}
		_ = conn.Close()
		return true
	}, "otel gRPC listener did not become ready")

	// HTTP Protobuf logs/metrics 与 JSON 共用语义。
	logsBody := otelPluginLogsProto()
	response, payload := postOTel(t, httpURL, token, "", "application/x-protobuf", logsBody)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("HTTP protobuf logs status=%d body=%s", response.StatusCode, payload)
	}
	if handler.count() != 1 {
		t.Fatalf("expected 1 HTTP protobuf log event, got %d", handler.count())
	}
	first := snapshotEvents(handler)[0]
	if first.Protocol != "otlp-http" || first.Metadata["format"] != "otlp_protobuf" || first.Metadata["signal"] != "logs" {
		t.Fatalf("unexpected HTTP protobuf raw event: %+v", first)
	}
	firstPayload := decodeEventPayload(t, first)
	if firstPayload["message"] != "grpc log" || firstPayload["hostname"] != "edge-grpc" ||
		firstPayload["time"] != "2025-12-25T10:00:00Z" {
		t.Fatalf("unexpected HTTP protobuf log payload: %+v", firstPayload)
	}
	response, payload = postOTel(t, "http://"+httpAddr+"/v1/metrics", token, "", "application/protobuf", otelPluginMetricsProto())
	if response.StatusCode != http.StatusOK {
		t.Fatalf("HTTP protobuf metrics status=%d body=%s", response.StatusCode, payload)
	}
	if handler.count() != 2 {
		t.Fatalf("expected 2 events after HTTP protobuf metrics, got %d", handler.count())
	}

	// gRPC 客户端使用原始编解码器发送 OTLP Protobuf。
	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	conn, err := grpc.DialContext(dialCtx, grpcAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithBlock(),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(RawOTLPGRPCRequestCodec())),
	)
	if err != nil {
		t.Fatalf("dial otel gRPC: %v", err)
	}
	defer conn.Close()
	invoke := func(method string, body []byte, auth string) error {
		callCtx, callCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer callCancel()
		if auth != "" {
			callCtx = metadata.NewOutgoingContext(callCtx, metadata.Pairs("authorization", "Bearer "+auth))
		}
		var response []byte
		return conn.Invoke(callCtx, method, body, &response)
	}
	const logsMethod = "/opentelemetry.proto.collector.logs.v1.LogsService/Export"
	const metricsMethod = "/opentelemetry.proto.collector.metrics.v1.MetricsService/Export"
	if code := status.Code(invoke(logsMethod, logsBody, "")); code != codes.Unauthenticated {
		t.Fatalf("gRPC missing token code=%s, want Unauthenticated", code)
	}
	if code := status.Code(invoke(logsMethod, logsBody, "wrong-token-0123456789")); code != codes.Unauthenticated {
		t.Fatalf("gRPC wrong token code=%s, want Unauthenticated", code)
	}
	if code := status.Code(invoke("/opentelemetry.proto.collector.logs.v1.LogsService/Unknown", logsBody, token)); code != codes.Unimplemented {
		t.Fatalf("gRPC unknown method code=%s, want Unimplemented", code)
	}
	if code := status.Code(invoke(logsMethod, []byte{0x0a, 0x05, 0x01}, token)); code != codes.InvalidArgument {
		t.Fatalf("gRPC invalid protobuf code=%s, want InvalidArgument", code)
	}
	before := handler.count()
	if err := invoke(logsMethod, logsBody, token); err != nil {
		t.Fatalf("gRPC logs export failed: %v", err)
	}
	if handler.count() != before+1 {
		t.Fatalf("gRPC logs event count=%d, want %d", handler.count(), before+1)
	}
	grpcLogEvent := snapshotEvents(handler)[handler.count()-1]
	if grpcLogEvent.Protocol != "otlp-grpc" || grpcLogEvent.Metadata["format"] != "otlp_protobuf" ||
		grpcLogEvent.Metadata["signal"] != "logs" {
		t.Fatalf("unexpected gRPC log raw event: %+v", grpcLogEvent)
	}
	// 使用专属 x-otel-token 元数据同样可鉴权。
	callCtx, callCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer callCancel()
	callCtx = metadata.NewOutgoingContext(callCtx, metadata.Pairs("x-otel-token", token))
	var metricResponse []byte
	if err := conn.Invoke(callCtx, metricsMethod, otelPluginMetricsProto(), &metricResponse); err != nil {
		t.Fatalf("gRPC metrics export failed: %v", err)
	}
	if handler.count() != before+2 {
		t.Fatalf("gRPC metrics event count=%d, want %d", handler.count(), before+2)
	}
	grpcMetricEvent := snapshotEvents(handler)[handler.count()-1]
	if grpcMetricEvent.Protocol != "otlp-grpc" || grpcMetricEvent.Metadata["signal"] != "metrics" {
		t.Fatalf("unexpected gRPC metric raw event: %+v", grpcMetricEvent)
	}
	metricPayload := decodeEventPayload(t, grpcMetricEvent)
	if metricPayload["otel.metric"] != "cpu_usage" || metricPayload["otel.value"] != 0.42 ||
		metricPayload["otel.kind"] != "gauge" {
		t.Fatalf("unexpected gRPC metric payload: %+v", metricPayload)
	}
	if grpcLogEvent.SourceType != ingest.SourceTypeOTel || grpcLogEvent.SourceID != "otel-proto" {
		t.Fatalf("unexpected gRPC source metadata: %+v", grpcLogEvent)
	}
}
