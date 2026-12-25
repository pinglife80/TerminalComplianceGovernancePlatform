package lists

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	redisInvalidatePatternPrefix = "tcgp:lists:invalidate:"
	redisVersionHashPrefix       = "tcgp:lists:versions:"
	redisDialTimeout             = 2 * time.Second
	redisCommandTimeout          = 2 * time.Second
	redisReconnectBackoff        = 500 * time.Millisecond
)

// RedisCacheSync 基于标准库实现的最小 RESP 客户端：
//   - Redis Hash 保存各名单当前版本（tcgp:lists:versions:<tenant>:<region> -> listId=version）；
//   - 名单版本变更时发布失效事件（tcgp:lists:invalidate:<tenant>:<region>），
//     各区域副本订阅事件并清理本地 LRU 索引缓存；
//   - 只传递版本与失效事件，不传输解封后的 L3 明文。
type RedisCacheSync struct {
	addr        string
	password    string
	db          int
	dialTimeout time.Duration
	cmdTimeout  time.Duration
}

// NewRedisCacheSync 校验地址并创建 Redis 版本缓存/失效事件同步器。
func NewRedisCacheSync(addr, password string, db int) (*RedisCacheSync, error) {
	addr = strings.TrimSpace(addr)
	host, port, err := net.SplitHostPort(addr)
	if err != nil || strings.TrimSpace(host) == "" || strings.TrimSpace(port) == "" {
		return nil, fmt.Errorf("%w: LISTS_REDIS_ADDR 必须为 host:port", ErrValidation)
	}
	if db < 0 || db > 15 {
		return nil, fmt.Errorf("%w: LISTS_REDIS_DB 必须在 0..15 之间", ErrValidation)
	}
	return &RedisCacheSync{
		addr: addr, password: password, db: db,
		dialTimeout: redisDialTimeout, cmdTimeout: redisCommandTimeout,
	}, nil
}

// Notify 写入名单版本到 Redis Hash 并发布跨副本失效事件。
func (r *RedisCacheSync) Notify(
	ctx context.Context, tenantID, regionID, listID string, version int64,
) error {
	if r == nil {
		return nil
	}
	versionKey := redisVersionHashPrefix + tenantID + ":" + regionID
	channel := redisInvalidatePatternPrefix + tenantID + ":" + regionID
	payload, err := json.Marshal(map[string]any{"listId": listID, "version": version})
	if err != nil {
		return fmt.Errorf("lists: encode cache invalidation event: %w", err)
	}
	replies, err := r.execute(ctx,
		[]string{"HSET", versionKey, listID, strconv.FormatInt(version, 10)},
		[]string{"PUBLISH", channel, string(payload)},
	)
	if err != nil {
		return err
	}
	if len(replies) < 2 {
		return errors.New("lists: incomplete redis invalidation reply")
	}
	return nil
}

// Run 订阅所有租户/区域的名单失效事件并回调；断线自动重连直到上下文取消。
func (r *RedisCacheSync) Run(
	ctx context.Context, onInvalidate func(tenantID, regionID, listID string, version int64),
) error {
	if r == nil {
		return nil
	}
	if onInvalidate == nil {
		return errors.New("lists: cache invalidation callback is required")
	}
	for {
		if ctx.Err() != nil {
			return nil
		}
		if err := r.subscribeOnce(ctx, onInvalidate); err != nil && ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(redisReconnectBackoff):
			}
			continue
		}
		return nil
	}
}

func (r *RedisCacheSync) subscribeOnce(
	ctx context.Context, onInvalidate func(tenantID, regionID, listID string, version int64),
) error {
	conn, err := r.dial(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	reader := bufio.NewReader(conn)
	if err := r.authenticate(ctx, conn, reader); err != nil {
		return err
	}
	if _, err := r.writeAndRead(ctx, conn, reader,
		[]string{"PSUBSCRIBE", redisInvalidatePatternPrefix + "*"}); err != nil {
		return err
	}
	for {
		reply, err := readRESP(reader)
		if err != nil {
			return err
		}
		items, ok := reply.([]any)
		if !ok || len(items) < 4 {
			continue
		}
		kind, _ := items[0].(string)
		if kind != "pmessage" {
			continue
		}
		channel, _ := items[2].(string)
		payload, _ := items[3].(string)
		tenantID, regionID, ok := parseInvalidateChannel(channel)
		if !ok {
			continue
		}
		var event struct {
			ListID  string `json:"listId"`
			Version int64  `json:"version"`
		}
		if err := json.Unmarshal([]byte(payload), &event); err != nil || event.ListID == "" {
			continue
		}
		onInvalidate(tenantID, regionID, event.ListID, event.Version)
	}
}

func parseInvalidateChannel(channel string) (string, string, bool) {
	if !strings.HasPrefix(channel, redisInvalidatePatternPrefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(channel, redisInvalidatePatternPrefix)
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", false
	}
	return parts[0], parts[1], true
}

func (r *RedisCacheSync) dial(ctx context.Context) (net.Conn, error) {
	dialer := net.Dialer{Timeout: r.dialTimeout}
	conn, err := dialer.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		return nil, fmt.Errorf("lists: redis dial: %w", err)
	}
	return conn, nil
}

func (r *RedisCacheSync) authenticate(ctx context.Context, conn net.Conn, reader *bufio.Reader) error {
	if r.password != "" {
		if _, err := r.writeAndRead(ctx, conn, reader, []string{"AUTH", r.password}); err != nil {
			return err
		}
	}
	if r.db > 0 {
		if _, err := r.writeAndRead(ctx, conn, reader, []string{"SELECT", strconv.Itoa(r.db)}); err != nil {
			return err
		}
	}
	return nil
}

func (r *RedisCacheSync) writeAndRead(
	ctx context.Context, conn net.Conn, reader *bufio.Reader, args []string,
) (any, error) {
	deadline := time.Now().Add(r.cmdTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	var buffer bytes.Buffer
	writeRESPCommand(&buffer, args)
	if _, err := conn.Write(buffer.Bytes()); err != nil {
		return nil, fmt.Errorf("lists: redis write: %w", err)
	}
	return readRESP(reader)
}

func (r *RedisCacheSync) execute(ctx context.Context, commands ...[]string) ([]any, error) {
	conn, err := r.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	reader := bufio.NewReader(conn)
	if err := r.authenticate(ctx, conn, reader); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(r.cmdTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	var buffer bytes.Buffer
	for _, command := range commands {
		writeRESPCommand(&buffer, command)
	}
	if _, err := conn.Write(buffer.Bytes()); err != nil {
		return nil, fmt.Errorf("lists: redis write: %w", err)
	}
	replies := make([]any, 0, len(commands))
	for range commands {
		reply, err := readRESP(reader)
		if err != nil {
			return nil, err
		}
		replies = append(replies, reply)
	}
	return replies, nil
}

func writeRESPCommand(buffer *bytes.Buffer, args []string) {
	fmt.Fprintf(buffer, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(buffer, "$%d\r\n%s\r\n", len(arg), arg)
	}
}

func readRESP(reader *bufio.Reader) (any, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return nil, io.ErrUnexpectedEOF
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, fmt.Errorf("lists: redis error: %s", line[1:])
	case ':':
		value, err := strconv.ParseInt(line[1:], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("lists: parse redis integer: %w", err)
		}
		return value, nil
	case '$':
		length, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, fmt.Errorf("lists: parse redis bulk length: %w", err)
		}
		if length < 0 {
			return nil, nil
		}
		buffer := make([]byte, length+2)
		if _, err := io.ReadFull(reader, buffer); err != nil {
			return nil, err
		}
		return string(buffer[:length]), nil
	case '*':
		count, err := strconv.Atoi(line[1:])
		if err != nil {
			return nil, fmt.Errorf("lists: parse redis array length: %w", err)
		}
		if count < 0 {
			return nil, nil
		}
		items := make([]any, 0, count)
		for i := 0; i < count; i++ {
			item, err := readRESP(reader)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	default:
		return nil, fmt.Errorf("lists: unsupported redis reply %q", line)
	}
}
