package ingest

import (
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultMaxConnections 是 TCP 采集监听器的默认最大并发连接数（G2-16 / FR-ING-04）。
const DefaultMaxConnections = 1024

// ErrConnectionLimit 在连接数达到上限、新连接被拒绝时用于统计与告警。
var ErrConnectionLimit = errors.New("ingest: listener connection limit reached")

// LimitedListener 对 TCP/TLS 采集监听器实施连接级并发上限：
// 达到上限后立即关闭新连接（fail-closed，避免无限占用文件描述符与内存），
// 并通过 Rejected 计数供指标/告警观察。
type LimitedListener struct {
	net.Listener
	max      int
	mu       sync.Mutex
	active   int
	rejected atomic.Int64
	now      func() time.Time
}

// NewLimitedListener 包装监听器；maxConns <= 0 时使用默认上限。
func NewLimitedListener(listener net.Listener, maxConns int) *LimitedListener {
	if maxConns <= 0 {
		maxConns = DefaultMaxConnections
	}
	return &LimitedListener{Listener: listener, max: maxConns, now: time.Now}
}

// Accept 只返回未超过并发上限的连接；超限连接被立即关闭并计数。
func (l *LimitedListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		l.mu.Lock()
		if l.active >= l.max {
			l.rejected.Add(1)
			l.mu.Unlock()
			_ = conn.Close()
			continue
		}
		l.active++
		l.mu.Unlock()
		return &limitedConn{Conn: conn, listener: l}, nil
	}
}

// Active 返回当前已接受且尚未关闭的连接数。
func (l *LimitedListener) Active() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active
}

// Rejected 返回因超过并发上限被拒绝关闭的连接总数。
func (l *LimitedListener) Rejected() int64 {
	return l.rejected.Load()
}

// Limit 返回当前最大并发连接配置。
func (l *LimitedListener) Limit() int {
	return l.max
}

type limitedConn struct {
	net.Conn
	listener *LimitedListener
	once     sync.Once
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		c.listener.mu.Lock()
		if c.listener.active > 0 {
			c.listener.active--
		}
		c.listener.mu.Unlock()
	})
	return err
}
