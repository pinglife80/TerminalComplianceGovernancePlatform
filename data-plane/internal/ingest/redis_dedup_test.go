package ingest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRedisServer struct {
	listener net.Listener
	mu       sync.Mutex
	data     map[string]string
	ttlMs    map[string]int64
	commands []string
	closed   chan struct{}
}

func newFakeRedisServer(t *testing.T) *fakeRedisServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen fake redis: %v", err)
	}
	server := &fakeRedisServer{
		listener: listener, data: map[string]string{}, ttlMs: map[string]int64{},
		closed: make(chan struct{}),
	}
	go server.serve()
	t.Cleanup(func() {
		_ = listener.Close()
		<-server.closed
	})
	return server
}

func (s *fakeRedisServer) serve() {
	defer close(s.closed)
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		go s.handle(conn)
	}
}

func (s *fakeRedisServer) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	for {
		command, err := readTestRESPCommand(reader)
		if err != nil {
			return
		}
		reply := s.execute(command)
		if _, err := io.WriteString(conn, reply); err != nil {
			return
		}
	}
}

func (s *fakeRedisServer) execute(command []string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(command) == 0 {
		return "-ERR empty\r\n"
	}
	s.commands = append(s.commands, strings.ToUpper(command[0]))
	switch strings.ToUpper(command[0]) {
	case "AUTH", "SELECT":
		return "+OK\r\n"
	case "SET":
		if len(command) < 6 || strings.ToUpper(command[3]) != "NX" || strings.ToUpper(command[4]) != "PX" {
			return "-ERR unsupported SET\r\n"
		}
		if _, exists := s.data[command[1]]; exists {
			return "$-1\r\n"
		}
		ttl, err := strconv.ParseInt(command[5], 10, 64)
		if err != nil {
			return "-ERR invalid ttl\r\n"
		}
		s.data[command[1]] = command[2]
		s.ttlMs[command[1]] = ttl
		return "+OK\r\n"
	case "GET":
		value, exists := s.data[command[1]]
		if !exists {
			return "$-1\r\n"
		}
		return fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
	case "DEL":
		if _, exists := s.data[command[1]]; exists {
			delete(s.data, command[1])
			delete(s.ttlMs, command[1])
			return ":1\r\n"
		}
		return ":0\r\n"
	default:
		return "-ERR unknown command\r\n"
	}
}

func (s *fakeRedisServer) setValue(key, value string) {
	s.mu.Lock()
	s.data[key] = value
	s.mu.Unlock()
}

func (s *fakeRedisServer) value(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	value, ok := s.data[key]
	return value, ok
}

func readTestRESPCommand(reader *bufio.Reader) ([]string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("unexpected RESP array header %q", line)
	}
	count, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, count)
	for index := 0; index < count; index++ {
		lengthLine, err := reader.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lengthLine = strings.TrimSuffix(strings.TrimSuffix(lengthLine, "\n"), "\r")
		if !strings.HasPrefix(lengthLine, "$") {
			return nil, fmt.Errorf("unexpected RESP bulk header %q", lengthLine)
		}
		length, err := strconv.Atoi(lengthLine[1:])
		if err != nil {
			return nil, err
		}
		payload := make([]byte, length+2)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return nil, err
		}
		args = append(args, string(payload[:length]))
	}
	return args, nil
}

func TestRedisDedupAcquireReleaseAndTokenGuard(t *testing.T) {
	server := newFakeRedisServer(t)
	dedup, err := NewRedisDedup(server.listener.Addr().String(), "secret", 2,
		"tcgp:test:dedup:", 24*time.Hour)
	if err != nil {
		t.Fatalf("new redis dedup: %v", err)
	}
	ctx := context.Background()
	acquired, lease, err := dedup.Acquire(ctx, "evt-redis-1")
	if err != nil || !acquired || lease == nil {
		t.Fatalf("first acquire acquired=%t leaseNil=%t err=%v", acquired, lease == nil, err)
	}
	key := "tcgp:test:dedup:evt-redis-1"
	token, ok := server.value(key)
	if !ok || token == "" {
		t.Fatalf("redis key missing token=%q ok=%t", token, ok)
	}
	server.mu.Lock()
	ttlMs := server.ttlMs[key]
	server.mu.Unlock()
	if ttlMs != (24 * time.Hour).Milliseconds() {
		t.Fatalf("redis PX ttl=%d, want %d", ttlMs, (24 * time.Hour).Milliseconds())
	}
	duplicate, duplicateLease, err := dedup.Acquire(ctx, "evt-redis-1")
	if err != nil || duplicate || duplicateLease != nil {
		t.Fatalf("duplicate acquired=%t leaseNil=%t err=%v", duplicate, duplicateLease == nil, err)
	}
	if err := lease.Release(ctx); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, exists := server.value(key); exists {
		t.Fatal("release must delete matching token key")
	}
	acquired, lease, err = dedup.Acquire(ctx, "evt-redis-1")
	if err != nil || !acquired {
		t.Fatalf("reacquire after release acquired=%t err=%v", acquired, err)
	}
	// 其他 worker 替换 token 后，旧租约不得误删。
	server.setValue(key, "other-token")
	if err := lease.Release(ctx); err != nil {
		t.Fatalf("release stale lease: %v", err)
	}
	if value, exists := server.value(key); !exists || value != "other-token" {
		t.Fatalf("stale lease deleted key value=%q exists=%t", value, exists)
	}
}

func TestRedisDedupValidationAndFallbackWhenUnavailable(t *testing.T) {
	if _, err := NewRedisDedup("", "", 0, "", time.Hour); err == nil {
		t.Fatal("empty address must fail validation")
	}
	if _, err := NewRedisDedup("127.0.0.1:6379", "", 16, "", time.Hour); err == nil {
		t.Fatal("out-of-range db must fail validation")
	}
	redis, err := NewRedisDedup("127.0.0.1:1", "", 0, "tcgp:test:", time.Hour)
	if err != nil {
		t.Fatalf("new redis dedup unreachable: %v", err)
	}
	fallback := NewFallbackDedup(redis, NewMemoryDedup(time.Hour, 10))
	acquired, lease, err := fallback.Acquire(context.Background(), "evt-down")
	if err != nil || !acquired || lease == nil {
		t.Fatalf("fallback acquire acquired=%t leaseNil=%t err=%v", acquired, lease == nil, err)
	}
	if acquired, _, err := fallback.Acquire(context.Background(), "evt-down"); err != nil || acquired {
		t.Fatalf("fallback duplicate acquired=%t err=%v", acquired, err)
	}
}
