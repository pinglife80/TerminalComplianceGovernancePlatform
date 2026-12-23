package lists

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

func randomID(prefix string) string {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		// crypto/rand 失败属于不可恢复环境错误，回退到 panic 避免生成可预测 ID。
		panic(fmt.Sprintf("lists: random ID generation failed: %v", err))
	}
	if prefix == "" {
		return hex.EncodeToString(buf)
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

func copyTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
