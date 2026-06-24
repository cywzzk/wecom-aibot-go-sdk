package wecomaibot

import (
	"time"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/logger"
)

// Logger 是 SDK 日志接口，可由调用方自定义实现。
type Logger = logger.Logger

// ClientOptions 配置 Client。
type ClientOptions struct {
	// BotID 企业微信后台获取的机器人 ID（必填）。
	BotID string
	// Secret 企业微信后台获取的机器人 Secret（必填）。
	Secret string
	// ReconnectInterval 重连基础延迟，实际按指数退避递增。默认 1s。
	ReconnectInterval time.Duration
	// MaxReconnectAttempts 最大重连次数。默认 10，设为 -1 表示无限重连。
	MaxReconnectAttempts int
	// HeartbeatInterval 心跳间隔。默认 30s。
	HeartbeatInterval time.Duration
	// RequestTimeout HTTP 请求（文件下载）超时。默认 10s。
	RequestTimeout time.Duration
	// WsURL 自定义 WebSocket 地址。默认 wss://openws.work.weixin.qq.com。
	WsURL string
	// Logger 自定义日志实现。默认输出到 stderr。
	Logger Logger
}
