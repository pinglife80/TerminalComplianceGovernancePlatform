package ingest

import (
	"context"
	"encoding/json"
	"io"
	"sync"
)

// Sink 是标准化事件的下游写入点，后续替换为 Kafka 生产端。
type Sink interface {
	Emit(ctx context.Context, event NormalizedEvent) error
}

// DiscardSink 用于未配置输出时的空实现，计数仍由 Stats 保留。
type DiscardSink struct{}

func (DiscardSink) Emit(context.Context, NormalizedEvent) error {
	return nil
}

// WriterSink 以 NDJSON 写出标准化事件，供区域本地受控存储消费。
type WriterSink struct {
	mu  sync.Mutex
	enc *json.Encoder
}

func NewWriterSink(w io.Writer) *WriterSink {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &WriterSink{enc: enc}
}

func (s *WriterSink) Emit(ctx context.Context, event NormalizedEvent) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enc.Encode(event)
}
