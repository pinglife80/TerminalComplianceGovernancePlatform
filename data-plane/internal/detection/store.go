package detection

import (
	"context"
	"encoding/json"
	"io"
	"sync"
)

// ResultStore 是区域检测结果的写入点。Save 返回 false 表示该结果已存在，
// 调用方不得重复投递事件。后续由 Postgres 实现替换。
type ResultStore interface {
	Save(ctx context.Context, result Result) (bool, error)
}

// MemoryStore 是进程内幂等存储，用于本地运行与测试。
type MemoryStore struct {
	mu   sync.Mutex
	seen map[string]struct{}
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{seen: make(map[string]struct{})}
}

func (s *MemoryStore) Save(ctx context.Context, result Result) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := result.key()
	if _, exists := s.seen[key]; exists {
		return false, nil
	}
	s.seen[key] = struct{}{}
	return true, nil
}

// Len 返回已保存结果数，供测试与本地排查使用。
func (s *MemoryStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.seen)
}

// WriterStore 以 NDJSON 写出结果并在进程内做幂等去重，
// 与 ingest.WriterSink 的本地受控输出方式保持一致。
type WriterStore struct {
	mu   sync.Mutex
	seen map[string]struct{}
	enc  *json.Encoder
}

func NewWriterStore(w io.Writer) *WriterStore {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	return &WriterStore{seen: make(map[string]struct{}), enc: enc}
}

func (s *WriterStore) Save(ctx context.Context, result Result) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	key := result.key()
	if _, exists := s.seen[key]; exists {
		return false, nil
	}
	if err := s.enc.Encode(result); err != nil {
		return false, err
	}
	s.seen[key] = struct{}{}
	return true, nil
}
