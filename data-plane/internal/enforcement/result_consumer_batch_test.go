package enforcement

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/segmentio/kafka-go"
)

type fakeResultSource struct {
	mu       sync.Mutex
	queue    []kafka.Message
	commits  [][]kafka.Message
	commitCh chan []kafka.Message
}

func (f *fakeResultSource) FetchMessage(ctx context.Context) (kafka.Message, error) {
	f.mu.Lock()
	if len(f.queue) > 0 {
		message := f.queue[0]
		f.queue = f.queue[1:]
		f.mu.Unlock()
		return message, nil
	}
	f.mu.Unlock()
	<-ctx.Done()
	return kafka.Message{}, ctx.Err()
}

func (f *fakeResultSource) CommitMessages(_ context.Context, messages ...kafka.Message) error {
	batch := append([]kafka.Message(nil), messages...)
	f.mu.Lock()
	f.commits = append(f.commits, batch)
	f.mu.Unlock()
	select {
	case f.commitCh <- batch:
	default:
	}
	return nil
}

type fakeResultProcessor struct {
	mu      sync.Mutex
	seen    []string
	failFor string
	failed  bool
}

func (p *fakeResultProcessor) ProcessMessage(_ context.Context, payload []byte) (Command, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failFor != "" && string(payload) == p.failFor && !p.failed {
		p.failed = true
		return Command{}, false, errors.New("synthetic failure")
	}
	p.seen = append(p.seen, string(payload))
	return Command{State: StateSucceeded}, true, nil
}

// #150 性能基线：按批量/空闲窗口合并提交 offset，避免逐条提交限制吞吐。
func TestRunResultConsumerBatchesCommitsAfterProcessing(t *testing.T) {
	source := &fakeResultSource{commitCh: make(chan []kafka.Message, 8)}
	for index := 0; index < 5; index++ {
		source.queue = append(source.queue, kafka.Message{Value: []byte(fmt.Sprintf("m%d", index))})
	}
	processor := &fakeResultProcessor{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runResultConsumer(ctx, source, processor, time.Millisecond, 2, 20*time.Millisecond, nil)
	}()
	select {
	case batch := <-source.commitCh:
		if len(batch) == 0 {
			t.Fatal("empty commit batch")
		}
	case <-time.After(time.Second):
		t.Fatal("commit was not called")
	}
	deadline := time.Now().Add(time.Second)
	for {
		processor.mu.Lock()
		seen := len(processor.seen)
		processor.mu.Unlock()
		source.mu.Lock()
		committed := 0
		for _, batch := range source.commits {
			committed += len(batch)
		}
		source.mu.Unlock()
		if seen == 5 && committed == 5 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("seen=%d committed=%d, want 5/5", seen, committed)
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runResultConsumer: %v", err)
	}
}

func TestRunResultConsumerRetriesFailedMessageBeforeAdvancing(t *testing.T) {
	source := &fakeResultSource{commitCh: make(chan []kafka.Message, 4)}
	source.queue = []kafka.Message{{Value: []byte("bad")}, {Value: []byte("ok")}}
	processor := &fakeResultProcessor{failFor: "bad"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- runResultConsumer(ctx, source, processor, time.Millisecond, 10, 10*time.Millisecond, nil)
	}()
	select {
	case batch := <-source.commitCh:
		if len(batch) != 2 || string(batch[0].Value) != "bad" || string(batch[1].Value) != "ok" {
			t.Fatalf("commit batch = %+v", batch)
		}
	case <-time.After(time.Second):
		t.Fatal("commit was not called after retry")
	}
	processor.mu.Lock()
	seen := append([]string(nil), processor.seen...)
	processor.mu.Unlock()
	if len(seen) != 2 || seen[0] != "bad" || seen[1] != "ok" {
		t.Fatalf("processed order = %v", seen)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runResultConsumer: %v", err)
	}
}
