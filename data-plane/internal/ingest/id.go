package ingest

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// NewEventID 生成 128 位随机事件 ID，接入端在接收时赋值用于幂等与死信追踪。
func NewEventID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("evt-%d", time.Now().UnixNano())
	}
	return "evt-" + hex.EncodeToString(buf[:])
}
