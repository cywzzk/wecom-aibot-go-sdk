package ws

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

// GenerateReqID 生成唯一请求 ID，格式: {prefix}_{毫秒时间戳}_{8位十六进制随机}。
// 对标 Python utils.generate_req_id。
func GenerateReqID(prefix string) string {
	ts := time.Now().UnixMilli()
	return fmt.Sprintf("%s_%d_%s", prefix, ts, randomHex(8))
}

func randomHex(length int) string {
	b := make([]byte, (length+1)/2)
	if _, err := rand.Read(b); err != nil {
		// 随机源失败时退化为时间戳填充，保证仍能生成 ID。
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (i * 8))
		}
	}
	return hex.EncodeToString(b)[:length]
}
