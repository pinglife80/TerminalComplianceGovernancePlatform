package plugin

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/tcgp/data-plane/internal/ingest"
	"github.com/tcgp/data-plane/internal/ingest/otel"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/encoding"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const maxOTLPRecords = 100000

type otelHTTPPluginConfig struct {
	Addr         string
	GrpcAddr     string
	Token        string
	SourceID     string
	SourceType   string
	MaxBodyBytes int64
	TLS          adapterTLSConfig
}

func parseOTelHTTPPluginConfig(cfg map[string]any) (otelHTTPPluginConfig, error) {
	var config otelHTTPPluginConfig
	var err error
	if config.Addr, err = configString(cfg, "addr", ""); err != nil {
		return config, err
	}
	if config.GrpcAddr, err = configString(cfg, "grpcAddr", ""); err != nil {
		return config, err
	}
	if config.Addr == "" && config.GrpcAddr == "" {
		return config, errors.New("otel_http plugin: addr or grpcAddr is required")
	}
	if config.Token, err = configString(cfg, "token", ""); err != nil {
		return config, err
	}
	if len(config.Token) < 16 || len(config.Token) > 512 {
		return config, errors.New("otel_http plugin: token is required (16-512 characters)")
	}
	if config.SourceID, err = configString(cfg, "sourceId", "otel-http"); err != nil {
		return config, err
	}
	if config.SourceID == "" || len([]rune(config.SourceID)) > 128 {
		return config, errors.New("otel_http plugin: sourceId must be 1-128 characters")
	}
	if config.SourceType, err = configString(cfg, "sourceType", ingest.SourceTypeOTel); err != nil {
		return config, err
	}
	if config.SourceType == "" || len([]rune(config.SourceType)) > 64 {
		return config, errors.New("otel_http plugin: sourceType must be 1-64 characters")
	}
	maxBody, err := configInteger(cfg, "maxBodyBytes", 4<<20)
	if err != nil {
		return config, err
	}
	if maxBody < 1024 || maxBody > 16<<20 {
		return config, errors.New("otel_http plugin: maxBodyBytes must be between 1024 and 16777216")
	}
	config.MaxBodyBytes = int64(maxBody)
	return config, nil
}

// OTelHTTPPlugin 提供 OpenTelemetry OTLP/HTTP JSON 与 Protobuf 以及 OTLP/gRPC 接收端点（FR-ING-03）：
// 处理 logs/metrics，校验 Bearer/专属令牌后将日志记录与指标数据点转换为事件交给管线。
type OTelHTTPPlugin struct {
	logger *log.Logger

	mu          sync.Mutex
	cfg         otelHTTPPluginConfig
	initialized bool
	status      Status
	running     bool
	updateCh    chan struct{}
}

func NewOTelHTTPPlugin(logger *log.Logger) *OTelHTTPPlugin {
	if logger == nil {
		logger = log.Default()
	}
	return &OTelHTTPPlugin{logger: logger, status: StatusRegistered}
}

func (p *OTelHTTPPlugin) Initialize(cfg map[string]any) error {
	parsed, err := parseOTelHTTPPluginConfig(cfg)
	if err != nil {
		return err
	}
	if parsed.TLS, err = parseAdapterTLSConfig(cfg, "otel_http"); err != nil {
		return err
	}
	p.mu.Lock()
	p.cfg = parsed
	p.initialized = true
	p.status = StatusRegistered
	p.mu.Unlock()
	return nil
}

func (p *OTelHTTPPlugin) UpdateConfig(cfg map[string]any) error {
	parsed, err := parseOTelHTTPPluginConfig(cfg)
	if err != nil {
		return err
	}
	if err := ensureAdapterTLSUpdateAllowed(cfg, "otel_http"); err != nil {
		return err
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("otel_http plugin: not initialized")
	}
	parsed.TLS = p.cfg.TLS
	p.cfg = parsed
	if p.running && p.updateCh != nil {
		select {
		case p.updateCh <- struct{}{}:
		default:
		}
	}
	p.mu.Unlock()
	return nil
}

func (p *OTelHTTPPlugin) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

func (p *OTelHTTPPlugin) Stop(context.Context) error { return nil }

func (p *OTelHTTPPlugin) Start(ctx context.Context, handler ingest.Handler) error {
	if handler == nil {
		return errors.New("otel_http plugin: handler is required")
	}
	p.mu.Lock()
	if !p.initialized {
		p.mu.Unlock()
		return errors.New("otel_http plugin: not initialized")
	}
	p.running = true
	p.status = StatusRunning
	p.updateCh = make(chan struct{}, 1)
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.running = false
		p.status = StatusStopped
		p.mu.Unlock()
	}()
	for {
		p.mu.Lock()
		cfg := p.cfg
		updateCh := p.updateCh
		p.mu.Unlock()
		tlsConfig, err := cfg.TLS.ServerConfig(p.logger)
		if err != nil {
			return err
		}
		errCh := make(chan error, 2)
		stops := make([]func(), 0, 2)
		if cfg.Addr != "" {
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/logs", p.signalHandler(cfg, handler, "logs"))
			mux.HandleFunc("/v1/metrics", p.signalHandler(cfg, handler, "metrics"))
			listener, err := net.Listen("tcp", cfg.Addr)
			if err != nil {
				return err
			}
			if tlsConfig != nil {
				listener = tls.NewListener(listener, tlsConfig.Clone())
			}
			server := &http.Server{
				Addr:              cfg.Addr,
				Handler:           mux,
				ReadHeaderTimeout: 5 * time.Second,
				ReadTimeout:       15 * time.Second,
				WriteTimeout:      15 * time.Second,
				IdleTimeout:       30 * time.Second,
			}
			go func() {
				if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
					errCh <- err
				}
			}()
			stops = append(stops, func() {
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = server.Shutdown(shutdownCtx)
			})
		}
		if cfg.GrpcAddr != "" {
			listener, err := net.Listen("tcp", cfg.GrpcAddr)
			if err != nil {
				for _, stop := range stops {
					stop()
				}
				return err
			}
			if tlsConfig != nil {
				listener = tls.NewListener(listener, tlsConfig.Clone())
			}
			grpcServer := grpc.NewServer(
				grpc.ForceServerCodec(rawGRPCCodec{}),
				grpc.UnknownServiceHandler(p.grpcHandler(cfg, handler)),
				grpc.MaxRecvMsgSize(int(cfg.MaxBodyBytes)),
			)
			go func() {
				if err := grpcServer.Serve(listener); err != nil {
					errCh <- err
				}
			}()
			stops = append(stops, func() {
				done := make(chan struct{})
				go func() {
					grpcServer.GracefulStop()
					close(done)
				}()
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					grpcServer.Stop()
				}
			})
		}
		stopAll := func() {
			for _, stop := range stops {
				stop()
			}
		}
		select {
		case <-ctx.Done():
			stopAll()
			return nil
		case <-updateCh:
			stopAll()
			continue
		case err := <-errCh:
			stopAll()
			return err
		}
	}
}

func (p *OTelHTTPPlugin) signalHandler(
	cfg otelHTTPPluginConfig, handler ingest.Handler, signal string,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "VAL_405", "仅支持 POST")
			return
		}
		if !otelHTTPAuthorized(r, cfg.Token) {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "AUTH_401", "OpenTelemetry 写入令牌缺失或无效")
			return
		}
		mediaType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
		format := ""
		switch mediaType {
		case "application/json":
			format = "otlp_json"
		case "application/x-protobuf", "application/protobuf":
			format = "otlp_protobuf"
		default:
			writeError(w, http.StatusUnsupportedMediaType, "VAL_415",
				"仅支持 application/json 或 application/x-protobuf（OTLP/HTTP JSON 与 Protobuf）")
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes))
		if err != nil {
			writeError(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "OTLP 请求体超过大小限制")
			return
		}
		receivedAt := time.Now().UTC()
		remoteAddr := remoteAddress(r)
		var records []map[string]any
		switch signal {
		case "logs":
			if format == "otlp_protobuf" {
				request, err := otel.DecodeLogsProtobuf(body)
				if err != nil {
					writeError(w, http.StatusUnprocessableEntity, "VAL_422", "OTLP 日志报文解析失败")
					return
				}
				records = otel.LogEvents(request, receivedAt, remoteAddr)
			} else {
				request, err := otel.DecodeLogs(body)
				if err != nil {
					writeError(w, http.StatusUnprocessableEntity, "VAL_422", "OTLP 日志报文解析失败")
					return
				}
				records = otel.LogEvents(request, receivedAt, remoteAddr)
			}
		case "metrics":
			if format == "otlp_protobuf" {
				request, err := otel.DecodeMetricsProtobuf(body)
				if err != nil {
					writeError(w, http.StatusUnprocessableEntity, "VAL_422", "OTLP 指标报文解析失败")
					return
				}
				records = otel.MetricEvents(request, receivedAt, remoteAddr)
			} else {
				request, err := otel.DecodeMetrics(body)
				if err != nil {
					writeError(w, http.StatusUnprocessableEntity, "VAL_422", "OTLP 指标报文解析失败")
					return
				}
				records = otel.MetricEvents(request, receivedAt, remoteAddr)
			}
		default:
			writeError(w, http.StatusNotFound, "RES_404", "不支持的 OTLP 信号")
			return
		}
		if len(records) > maxOTLPRecords {
			writeError(w, http.StatusUnprocessableEntity, "VAL_422",
				fmt.Sprintf("OTLP 单次请求最多 %d 条记录", maxOTLPRecords))
			return
		}
		if err := p.deliverRecords(r.Context(), cfg, handler, signal, "otlp-http", format, receivedAt, remoteAddr, records); err != nil {
			writeError(w, http.StatusServiceUnavailable, "DEP_503", "事件进入接入管线失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{})
	}
}

func (p *OTelHTTPPlugin) deliverRecords(
	ctx context.Context, cfg otelHTTPPluginConfig, handler ingest.Handler,
	signal, protocol, format string, receivedAt time.Time, remoteAddr string, records []map[string]any,
) error {
	for _, record := range records {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if source, ok := record["source"].(string); !ok || strings.TrimSpace(source) == "" {
			if remoteAddr != "" {
				record["source"] = remoteAddr
			} else {
				record["source"] = cfg.SourceID
			}
		}
		if _, exists := record["time"]; !exists {
			record["time"] = receivedAt.Format(time.RFC3339Nano)
		}
		encoded, err := json.Marshal(record)
		if err != nil {
			p.logger.Printf("otel_http: encode %s record failed: %v", signal, err)
			continue
		}
		raw := ingest.RawEvent{
			EventID:    ingest.StableEventID(cfg.SourceID, encoded),
			SourceID:   cfg.SourceID,
			SourceType: cfg.SourceType,
			Protocol:   protocol,
			ReceivedAt: receivedAt,
			Payload:    encoded,
			Metadata:   map[string]string{"format": format, "signal": signal},
		}
		if _, err := handler.Handle(ctx, raw); err != nil {
			return fmt.Errorf("pipeline: %w", err)
		}
	}
	return nil
}

func otelHTTPAuthorized(r *http.Request, token string) bool {
	provided := ""
	if authorization := strings.TrimSpace(r.Header.Get("Authorization")); authorization != "" {
		if len(authorization) > 7 && strings.EqualFold(authorization[:7], "bearer ") {
			provided = strings.TrimSpace(authorization[7:])
		}
	}
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-OTel-Token"))
	}
	return provided != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

func grpcOTelAuthorized(ctx context.Context, token string) bool {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return false
	}
	values := append([]string(nil), md.Get("authorization")...)
	values = append(values, md.Get("x-otel-token")...)
	for _, candidate := range values {
		provided := strings.TrimSpace(candidate)
		if len(provided) > 7 && strings.EqualFold(provided[:7], "bearer ") {
			provided = strings.TrimSpace(provided[7:])
		}
		if provided != "" && subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1 {
			return true
		}
	}
	return false
}

func grpcPeerAddress(ctx context.Context) string {
	peerInfo, ok := peer.FromContext(ctx)
	if !ok || peerInfo.Addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(peerInfo.Addr.String()))
	if err != nil {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsUnspecified() {
		return ""
	}
	return ip.String()
}

func (p *OTelHTTPPlugin) grpcHandler(cfg otelHTTPPluginConfig, handler ingest.Handler) grpc.StreamHandler {
	return func(_ any, stream grpc.ServerStream) error {
		method, ok := grpc.MethodFromServerStream(stream)
		if !ok {
			return status.Error(codes.Internal, "missing gRPC method")
		}
		signal := ""
		switch method {
		case "/opentelemetry.proto.collector.logs.v1.LogsService/Export":
			signal = "logs"
		case "/opentelemetry.proto.collector.metrics.v1.MetricsService/Export":
			signal = "metrics"
		default:
			return status.Errorf(codes.Unimplemented, "unsupported OTLP gRPC method %s", method)
		}
		if !grpcOTelAuthorized(stream.Context(), cfg.Token) {
			return status.Error(codes.Unauthenticated, "OpenTelemetry 写入令牌缺失或无效")
		}
		var body []byte
		if err := stream.RecvMsg(&body); err != nil {
			return status.Error(codes.InvalidArgument, "OTLP gRPC 请求读取失败")
		}
		if int64(len(body)) > cfg.MaxBodyBytes {
			return status.Error(codes.ResourceExhausted, "OTLP 请求体超过大小限制")
		}
		receivedAt := time.Now().UTC()
		remoteAddr := grpcPeerAddress(stream.Context())
		var records []map[string]any
		switch signal {
		case "logs":
			request, err := otel.DecodeLogsProtobuf(body)
			if err != nil {
				return status.Error(codes.InvalidArgument, "OTLP 日志报文解析失败")
			}
			records = otel.LogEvents(request, receivedAt, remoteAddr)
		case "metrics":
			request, err := otel.DecodeMetricsProtobuf(body)
			if err != nil {
				return status.Error(codes.InvalidArgument, "OTLP 指标报文解析失败")
			}
			records = otel.MetricEvents(request, receivedAt, remoteAddr)
		}
		if len(records) > maxOTLPRecords {
			return status.Error(codes.InvalidArgument, fmt.Sprintf("OTLP 单次请求最多 %d 条记录", maxOTLPRecords))
		}
		if err := p.deliverRecords(stream.Context(), cfg, handler, signal, "otlp-grpc", "otlp_protobuf", receivedAt, remoteAddr, records); err != nil {
			if errors.Is(err, context.Canceled) {
				return status.Error(codes.Canceled, "请求已取消")
			}
			return status.Error(codes.Unavailable, "事件进入接入管线失败")
		}
		return stream.SendMsg(&rawGRPCResponse{})
	}
}

type rawGRPCResponse struct{}

type rawGRPCCodec struct{}

func (rawGRPCCodec) Name() string { return "proto" }

func (rawGRPCCodec) String() string { return "proto" }

func (rawGRPCCodec) Marshal(value any) ([]byte, error) {
	switch message := value.(type) {
	case *rawGRPCResponse:
		return nil, nil
	case nil:
		return nil, nil
	case *[]byte:
		if message == nil {
			return nil, nil
		}
		return *message, nil
	case []byte:
		return message, nil
	default:
		return nil, fmt.Errorf("otel grpc: unsupported response type %T", value)
	}
}

func (rawGRPCCodec) Unmarshal(data []byte, value any) error {
	target, ok := value.(*[]byte)
	if !ok {
		return fmt.Errorf("otel grpc: unsupported request type %T", value)
	}
	*target = append((*target)[:0], data...)
	return nil
}

// RawOTLPGRPCRequestCodec 返回用于测试客户端调用 OTLP gRPC 原始消息的编解码器。
func RawOTLPGRPCRequestCodec() encoding.Codec { return rawGRPCCodec{} }
