package ingest

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultRedisDedupPrefix = "tcgp:ingest:dedup:"
	redisDedupDialTimeout   = 2 * time.Second
	redisDedupCommandTimout = 2 * time.Second
)

// RedisDedup 使用 Redis SET NX PX 实现跨副本事件 ID 去重，TTL 与最大重放窗口一致。
// 连接复用单连接并在出错时重连；Release 仅删除本租约 token 对应的键。
type RedisDedup struct {
	addr     string
	password string
	db       int
	prefix   string
	ttl      time.Duration

	mu     sync.Mutex
	conn   net.Conn
	reader *bufio.Reader
}

func NewRedisDedup(addr, password string, db int, prefix string, ttl time.Duration) (*RedisDedup, error) {
	addr = strings.TrimSpace(addr)
	host, port, err := net.SplitHostPort(addr)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return nil, errors.New("ingest: INGEST_DEDUP_REDIS_ADDR must be host:port")
	}
	if db < 0 || db > 15 {
		return nil, errors.New("ingest: INGEST_DEDUP_REDIS_DB must be between 0 and 15")
	}
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if strings.TrimSpace(prefix) == "" {
		prefix = defaultRedisDedupPrefix
	}
	return &RedisDedup{
		addr: addr, password: password, db: db,
		prefix: strings.TrimSpace(prefix), ttl: ttl,
	}, nil
}

func (r *RedisDedup) key(eventID string) string {
	return r.prefix + strings.TrimSpace(eventID)
}

// Acquire 使用 SET key token NX PX ttlMs 原子占用事件 ID。
func (r *RedisDedup) Acquire(ctx context.Context, eventID string) (bool, DedupLease, error) {
	trimmed := strings.TrimSpace(eventID)
	if trimmed == "" {
		return true, nil, nil
	}
	token := newDedupToken()
	ttlMillis := r.ttl.Milliseconds()
	if ttlMillis <= 0 {
		ttlMillis = 1
	}
	reply, err := r.execute(ctx, []string{
		"SET", r.key(trimmed), token, "NX", "PX", strconv.FormatInt(ttlMillis, 10),
	})
	if err != nil {
		return false, nil, err
	}
	if reply == nil {
		return false, nil, nil
	}
	if text, ok := reply.(string); ok && strings.EqualFold(text, "OK") {
		return true, &redisDedupLease{store: r, key: r.key(trimmed), token: token}, nil
	}
	return false, nil, fmt.Errorf("ingest: unexpected redis SET reply %T", reply)
}

func (r *RedisDedup) execute(ctx context.Context, command []string) (any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for attempt := 0; attempt < 2; attempt++ {
		if err := r.ensureConnection(ctx); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(redisDedupCommandTimout)
		if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
			deadline = ctxDeadline
		}
		_ = r.conn.SetDeadline(deadline)
		if err := writeRESPCommand(r.conn, command); err != nil {
			r.closeLocked()
			if attempt == 0 && ctx.Err() == nil {
				continue
			}
			return nil, fmt.Errorf("ingest: redis write failed: %w", err)
		}
		reply, err := readRESPReply(r.reader)
		if err != nil {
			r.closeLocked()
			if attempt == 0 && ctx.Err() == nil {
				continue
			}
			return nil, fmt.Errorf("ingest: redis read failed: %w", err)
		}
		if redisErr, ok := reply.(error); ok {
			return nil, redisErr
		}
		return reply, nil
	}
	return nil, errors.New("ingest: redis command retry exhausted")
}

func (r *RedisDedup) ensureConnection(ctx context.Context) error {
	if r.conn != nil {
		return nil
	}
	dialer := net.Dialer{Timeout: redisDedupDialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		return fmt.Errorf("ingest: dial redis: %w", err)
	}
	reader := bufio.NewReader(conn)
	if r.password != "" {
		if err := writeRESPCommand(conn, []string{"AUTH", r.password}); err != nil {
			_ = conn.Close()
			return fmt.Errorf("ingest: redis auth write: %w", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(redisDedupCommandTimout))
		reply, err := readRESPReply(reader)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("ingest: redis auth failed: %w", err)
		}
		if redisErr, ok := reply.(error); ok {
			_ = conn.Close()
			return redisErr
		}
	}
	if r.db != 0 {
		if err := writeRESPCommand(conn, []string{"SELECT", strconv.Itoa(r.db)}); err != nil {
			_ = conn.Close()
			return fmt.Errorf("ingest: redis select write: %w", err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(redisDedupCommandTimout))
		reply, err := readRESPReply(reader)
		if err != nil {
			_ = conn.Close()
			return fmt.Errorf("ingest: redis select failed: %w", err)
		}
		if redisErr, ok := reply.(error); ok {
			_ = conn.Close()
			return redisErr
		}
	}
	r.conn = conn
	r.reader = reader
	return nil
}

func (r *RedisDedup) closeLocked() {
	if r.conn != nil {
		_ = r.conn.Close()
	}
	r.conn = nil
	r.reader = nil
}

type redisDedupLease struct {
	store *RedisDedup
	key   string
	token string
}

func (l *redisDedupLease) Release(ctx context.Context) error {
	if l == nil || l.store == nil {
		return nil
	}
	current, err := l.store.execute(ctx, []string{"GET", l.key})
	if err != nil {
		return err
	}
	text, ok := current.(string)
	if !ok || text != l.token {
		return nil
	}
	_, err = l.store.execute(ctx, []string{"DEL", l.key})
	return err
}

func writeRESPCommand(conn net.Conn, args []string) error {
	var builder strings.Builder
	builder.WriteString("*")
	builder.WriteString(strconv.Itoa(len(args)))
	builder.WriteString("\r\n")
	for _, arg := range args {
		builder.WriteString("$")
		builder.WriteString(strconv.Itoa(len(arg)))
		builder.WriteString("\r\n")
		builder.WriteString(arg)
		builder.WriteString("\r\n")
	}
	data := []byte(builder.String())
	for len(data) > 0 {
		written, err := conn.Write(data)
		if err != nil {
			return err
		}
		data = data[written:]
	}
	return nil
}

func readRESPReply(reader *bufio.Reader) (any, error) {
	prefix, err := reader.ReadByte()
	if err != nil {
		return nil, err
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	switch prefix {
	case '+':
		return line, nil
	case '-':
		return errors.New(line), nil
	case ':':
		value, err := strconv.ParseInt(line, 10, 64)
		if err != nil {
			return nil, err
		}
		return value, nil
	case '$':
		length, err := strconv.Atoi(line)
		if err != nil {
			return nil, err
		}
		if length < 0 {
			return nil, nil
		}
		payload := make([]byte, length+2)
		if _, err := io.ReadFull(reader, payload); err != nil {
			return nil, err
		}
		return string(payload[:length]), nil
	case '*':
		count, err := strconv.Atoi(line)
		if err != nil {
			return nil, err
		}
		if count < 0 {
			return nil, nil
		}
		items := make([]any, 0, count)
		for index := 0; index < count; index++ {
			item, err := readRESPReply(reader)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("ingest: unsupported redis reply prefix %q", prefix)
	}
}
