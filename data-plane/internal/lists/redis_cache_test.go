package lists

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewRedisCacheSyncValidation(t *testing.T) {
	if _, err := NewRedisCacheSync("", "", 0); err == nil {
		t.Fatal("expected error for empty address")
	}
	if _, err := NewRedisCacheSync("redis-only", "", 0); err == nil {
		t.Fatal("expected error for invalid address")
	}
	if _, err := NewRedisCacheSync("127.0.0.1:6379", "", 16); err == nil {
		t.Fatal("expected error for out-of-range db")
	}
	if _, err := NewRedisCacheSync("127.0.0.1:6379", "secret", 3); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRedisCacheSyncNotifyWritesVersionHashAndPublishes(t *testing.T) {
	var mu sync.Mutex
	commands := [][]string{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				for {
					command, err := readTestCommand(reader)
					if err != nil {
						return
					}
					mu.Lock()
					commands = append(commands, command)
					mu.Unlock()
					switch command[0] {
					case "AUTH", "SELECT":
						_, _ = conn.Write([]byte("+OK\r\n"))
					default:
						_, _ = conn.Write([]byte(":1\r\n"))
					}
				}
			}(conn)
		}
	}()

	// 注意：本轮实现不发送 AUTH/SELECT（空密码、db=0），仅验证 HSET/PUBLISH。
	sync, err := NewRedisCacheSync(listener.Addr().String(), "", 0)
	if err != nil {
		t.Fatalf("new sync: %v", err)
	}
	if err := sync.Notify(context.Background(), testTenantA, testRegionA, "lst-1", 7); err != nil {
		t.Fatalf("notify: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(commands) != 2 {
		t.Fatalf("expected 2 redis commands, got %+v", commands)
	}
	hset := commands[0]
	if len(hset) != 4 || hset[0] != "HSET" ||
		hset[1] != "tcgp:lists:versions:"+testTenantA+":"+testRegionA ||
		hset[2] != "lst-1" || hset[3] != "7" {
		t.Fatalf("unexpected HSET command: %+v", hset)
	}
	publish := commands[1]
	if len(publish) != 3 || publish[0] != "PUBLISH" ||
		publish[1] != "tcgp:lists:invalidate:"+testTenantA+":"+testRegionA ||
		!strings.Contains(publish[2], `"listId":"lst-1"`) ||
		!strings.Contains(publish[2], `"version":7`) {
		t.Fatalf("unexpected PUBLISH command: %+v", publish)
	}
}

func TestRedisCacheSyncSubscribeReceivesInvalidation(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				reader := bufio.NewReader(conn)
				command, err := readTestCommand(reader)
				if err != nil || len(command) < 2 || command[0] != "PSUBSCRIBE" {
					return
				}
				// 订阅确认
				_, _ = conn.Write([]byte("*3\r\n$10\r\npsubscribe\r\n" +
					fmt.Sprintf("$%d\r\n%s\r\n", len(command[1]), command[1]) + ":1\r\n"))
				// 推送失效事件
				channel := "tcgp:lists:invalidate:" + testTenantA + ":" + testRegionA
				payload := `{"listId":"lst-9","version":12}`
				message := "*4\r\n$8\r\npmessage\r\n" +
					fmt.Sprintf("$%d\r\n%s\r\n", len(command[1]), command[1]) +
					fmt.Sprintf("$%d\r\n%s\r\n", len(channel), channel) +
					fmt.Sprintf("$%d\r\n%s\r\n", len(payload), payload)
				_, _ = conn.Write([]byte(message))
				buf := make([]byte, 1)
				_, _ = conn.Read(buf)
			}(conn)
		}
	}()

	sync, err := NewRedisCacheSync(listener.Addr().String(), "", 0)
	if err != nil {
		t.Fatalf("new sync: %v", err)
	}
	type invalidated struct {
		tenantID string
		regionID string
		listID   string
		version  int64
	}
	received := make(chan invalidated, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- sync.Run(ctx, func(tenantID, regionID, listID string, version int64) {
			select {
			case received <- invalidated{tenantID, regionID, listID, version}:
			default:
			}
		})
	}()
	select {
	case event := <-received:
		if event.tenantID != testTenantA || event.regionID != testRegionA ||
			event.listID != "lst-9" || event.version != 12 {
			t.Fatalf("unexpected invalidation event: %+v", event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for invalidation event")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("run did not stop after context cancel")
	}
}

func readTestCommand(reader *bufio.Reader) ([]string, error) {
	reply, err := readRESP(reader)
	if err != nil {
		return nil, err
	}
	items, ok := reply.([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected command type %T", reply)
	}
	command := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("unexpected command argument %T", item)
		}
		command = append(command, value)
	}
	return command, nil
}
