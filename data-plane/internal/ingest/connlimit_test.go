package ingest

import (
	"errors"
	"net"
	"testing"
	"time"
)

// TestLimitedListenerRejectsExcessAndReleasesOnClose_STD_ING_01 覆盖 G2-16 连接上限与关闭释放。
func TestLimitedListenerRejectsExcessAndReleasesOnClose_STD_ING_01(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer raw.Close()
	limited := NewLimitedListener(raw, 2)

	first, err := net.DialTimeout("tcp", raw.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("dial first: %v", err)
	}
	defer first.Close()
	conn1, err := limited.Accept()
	if err != nil {
		t.Fatalf("accept first: %v", err)
	}
	second, err := net.DialTimeout("tcp", raw.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("dial second: %v", err)
	}
	defer second.Close()
	conn2, err := limited.Accept()
	if err != nil {
		t.Fatalf("accept second: %v", err)
	}
	if limited.Active() != 2 {
		t.Fatalf("active = %d, want 2", limited.Active())
	}

	// 第三个连接会被 Accept 内部立即关闭，拒绝计数增加；随后关闭一个已接受连接释放槽位。
	third, err := net.DialTimeout("tcp", raw.Addr().String(), time.Second)
	if err == nil {
		defer third.Close()
	}
	accepted := make(chan net.Conn, 1)
	go func() {
		if conn, acceptErr := limited.Accept(); acceptErr == nil {
			accepted <- conn
		}
	}()
	deadline := time.Now().Add(time.Second)
	for limited.Rejected() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if limited.Rejected() != 1 {
		t.Fatalf("rejected = %d, want 1", limited.Rejected())
	}
	if err := conn1.Close(); err != nil {
		t.Fatalf("close conn1: %v", err)
	}
	fourth, err := net.DialTimeout("tcp", raw.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("dial after release: %v", err)
	}
	defer fourth.Close()
	select {
	case conn := <-accepted:
		if conn == nil {
			t.Fatal("accepted conn is nil")
		}
		_ = conn.Close()
	case <-time.After(2 * time.Second):
		t.Fatal("slot was not released after close")
	}
	_ = conn2.Close()
	if limited.Active() != 0 {
		t.Fatalf("active after close = %d, want 0", limited.Active())
	}
}

func TestLimitedListenerDefaults_STD_ING_01(t *testing.T) {
	limited := NewLimitedListener(&stubListener{}, 0)
	if limited.Limit() != DefaultMaxConnections {
		t.Fatalf("limit = %d, want %d", limited.Limit(), DefaultMaxConnections)
	}
	_, err := limited.Accept()
	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("unexpected accept error = %v", err)
	}
}

type stubListener struct{}

func (*stubListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (*stubListener) Close() error              { return nil }
func (*stubListener) Addr() net.Addr            { return &net.TCPAddr{} }
