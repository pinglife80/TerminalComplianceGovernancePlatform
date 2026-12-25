package plugin

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/klauspost/compress/snappy"
	"google.golang.org/protobuf/encoding/protowire"
)

func testPromV2Request() []byte {
	symbols := []string{"", "__name__", "request_duration_seconds", "job", "api", "help", "s", "seconds"}
	labels := []uint32{1, 2, 3, 4}
	series := protowire.AppendTag(nil, 1, protowire.BytesType)
	packedLabels := protowire.AppendVarint(nil, uint64(labels[0]))
	for _, ref := range labels[1:] {
		packedLabels = protowire.AppendVarint(packedLabels, uint64(ref))
	}
	series = protowire.AppendBytes(series, packedLabels)
	histogram := protowire.AppendTag(nil, 1, protowire.VarintType)
	histogram = protowire.AppendVarint(histogram, 2)
	histogram = protowire.AppendTag(histogram, 3, protowire.Fixed64Type)
	histogram = protowire.AppendFixed64(histogram, math.Float64bits(3.5))
	histogram = protowire.AppendTag(histogram, 4, protowire.VarintType)
	histogram = protowire.AppendVarint(histogram, protowire.EncodeZigZag(1))
	histogram = protowire.AppendTag(histogram, 11, protowire.BytesType)
	span := protowire.AppendTag(nil, 1, protowire.VarintType)
	span = protowire.AppendVarint(span, protowire.EncodeZigZag(0))
	span = protowire.AppendTag(span, 2, protowire.VarintType)
	span = protowire.AppendVarint(span, 1)
	histogram = protowire.AppendBytes(histogram, span)
	packedDeltas := protowire.AppendVarint(nil, protowire.EncodeZigZag(2))
	histogram = protowire.AppendTag(histogram, 12, protowire.BytesType)
	histogram = protowire.AppendBytes(histogram, packedDeltas)
	histogram = protowire.AppendTag(histogram, 15, protowire.VarintType)
	histogram = protowire.AppendVarint(histogram, uint64(1766656800000))
	series = protowire.AppendTag(series, 3, protowire.BytesType)
	series = protowire.AppendBytes(series, histogram)
	metadata := protowire.AppendTag(nil, 1, protowire.VarintType)
	metadata = protowire.AppendVarint(metadata, 3)
	metadata = protowire.AppendTag(metadata, 3, protowire.VarintType)
	metadata = protowire.AppendVarint(metadata, 5)
	metadata = protowire.AppendTag(metadata, 4, protowire.VarintType)
	metadata = protowire.AppendVarint(metadata, 7)
	series = protowire.AppendTag(series, 5, protowire.BytesType)
	series = protowire.AppendBytes(series, metadata)

	request := make([]byte, 0)
	for _, symbol := range symbols {
		request = protowire.AppendTag(request, 4, protowire.BytesType)
		request = protowire.AppendString(request, symbol)
	}
	request = protowire.AppendTag(request, 5, protowire.BytesType)
	request = protowire.AppendBytes(request, series)
	return snappy.Encode(nil, request)
}

func TestPrometheusWritePluginRemoteWriteV2_STD_ING_03(t *testing.T) {
	addr := freeTCPAddr(t)
	const token = "prometheus-remote-write-token-0123456789"
	handler := &capturePluginHandler{}
	instance := NewPrometheusWritePlugin(nil)
	if err := instance.Initialize(map[string]any{
		"addr": addr, "token": token, "sourceId": "prom-write-v2",
	}); err != nil {
		t.Fatalf("initialize write plugin: %v", err)
	}
	cancel, startErr := startPromWritePlugin(t, instance, handler)
	defer func() {
		cancel()
		select {
		case err := <-startErr:
			if err != nil {
				t.Fatalf("write plugin start returned error: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("write plugin did not stop after cancel")
		}
	}()
	url := "http://" + addr + "/api/v1/prometheus/write"
	waitPromWriteReady(t, url)

	body := testPromV2Request()
	post := func(contentType string) (*http.Response, []byte) {
		request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Encoding", "snappy")
		request.Header.Set("Content-Type", contentType)
		response, err := (&http.Client{Timeout: 2 * time.Second}).Do(request)
		if err != nil {
			t.Fatalf("post remote write v2: %v", err)
		}
		payload, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		return response, payload
	}
	// 无 v2 标识时按 v1 解析并拒绝（v2 字段不在 v1 schema）。
	response, _ := post("")
	if response.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("v2 body without v2 content-type status=%d, want 422", response.StatusCode)
	}
	if handler.count() != 0 {
		t.Fatalf("rejected v2 request must not emit events, got %d", handler.count())
	}
	response, payload := post("application/x-protobuf;proto=io.prometheus.write.v2.Request")
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("valid v2 write status=%d body=%s", response.StatusCode, payload)
	}
	accepted := map[string]any{}
	if err := json.Unmarshal(payload, &accepted); err != nil || accepted["accepted"] != float64(1) {
		t.Fatalf("unexpected accepted response: %s err=%v", payload, err)
	}
	if handler.count() != 1 {
		t.Fatalf("expected 1 event, got %d", handler.count())
	}
	event := snapshotEvents(handler)[0]
	if event.Metadata["format"] != "prometheus_remote_write_v2" || event.SourceID != "prom-write-v2" {
		t.Fatalf("unexpected v2 raw event: %+v", event)
	}
	decoded := decodeEventPayload(t, event)
	if decoded["prometheus.metric"] != "request_duration_seconds" ||
		decoded["prometheus.help"] != "help" || decoded["prometheus.unit"] != "seconds" ||
		decoded["prometheus.metric_type"] != "histogram" ||
		decoded["prometheus.timestamp_ms"] != float64(1766656800000) {
		t.Fatalf("unexpected v2 event payload: %+v", decoded)
	}
	histogram, ok := decoded["prometheus.histogram"].(map[string]any)
	if !ok || histogram["count"] != float64(2) || histogram["sum"] != float64(3.5) ||
		histogram["schema"] != float64(1) || histogram["timestamp_ms"] != float64(1766656800000) {
		t.Fatalf("unexpected histogram payload: %+v", decoded["prometheus.histogram"])
	}
	spans, ok := histogram["positive_spans"].([]any)
	if !ok || len(spans) != 1 || spans[0].(map[string]any)["length"] != float64(1) {
		t.Fatalf("unexpected histogram spans: %+v", histogram["positive_spans"])
	}
	deltas, ok := histogram["positive_deltas"].([]any)
	if !ok || len(deltas) != 1 || deltas[0] != float64(2) {
		t.Fatalf("unexpected histogram deltas: %+v", histogram["positive_deltas"])
	}
}
