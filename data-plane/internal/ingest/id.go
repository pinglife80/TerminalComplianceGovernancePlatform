package ingest

import (
	"crypto/rand"
	"crypto/sha256"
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

// StableEventID 为未显式提供 event_id 的重传报文生成确定性幂等键。
func StableEventID(sourceID string, payload []byte) string {
	digest := sha256.New()
	_, _ = digest.Write([]byte(sourceID))
	_, _ = digest.Write([]byte{0})
	_, _ = digest.Write(payload)
	return "evt-" + hex.EncodeToString(digest.Sum(nil)[:16])
}
