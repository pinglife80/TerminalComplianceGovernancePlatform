package ingest

import "testing"

func TestMemoryDeadLetterQueueTruncatesSample(t *testing.T) {
	queue := NewMemoryDeadLetterQueue(2, 4)
	queue.Add(DeadLetter{EventID: "e1", RawSample: "123456"})

	items := queue.List()
	if len(items) != 1 {
		t.Fatalf("len = %d, want 1", len(items))
	}
	if items[0].RawSample != "1234" || !items[0].Truncated {
		t.Fatalf("unexpected sample: %+v", items[0])
	}
}

func TestMemoryDeadLetterQueueKeepsNewest(t *testing.T) {
	queue := NewMemoryDeadLetterQueue(2, 16)
	queue.Add(DeadLetter{EventID: "e1"})
	queue.Add(DeadLetter{EventID: "e2"})
	queue.Add(DeadLetter{EventID: "e3"})

	items := queue.List()
	if len(items) != 2 || items[0].EventID != "e2" || items[1].EventID != "e3" {
		t.Fatalf("unexpected items: %+v", items)
	}
}
