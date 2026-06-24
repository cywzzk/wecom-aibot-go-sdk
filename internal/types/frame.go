package types

import "encoding/json"

// Frame 是 WebSocket 通信的基础帧结构，对应 JSON: { cmd?, headers, body?, errcode?, errmsg? }。
type Frame struct {
	Cmd     string          `json:"cmd,omitempty"`
	Headers WsFrameHeaders  `json:"headers"`
	Body    json.RawMessage `json:"body,omitempty"`
	ErrCode *int            `json:"errcode,omitempty"`
	ErrMsg  string          `json:"errmsg,omitempty"`
}

// WsFrameHeaders 是帧头部。企业微信协议中 req_id 透传用于关联回调与回执。
type WsFrameHeaders struct {
	ReqID  string `json:"req_id,omitempty"`
	ChatID string `json:"chat_id,omitempty"`
	MsgID  string `json:"msg_id,omitempty"`
}

// WebSocket 命令常量（对标 Python WsCmd）。
const (
	// 开发者 → 企业微信
	CmdSubscribe       = "aibot_subscribe"           // 认证订阅
	CmdHeartbeat       = "ping"                      // 心跳
	CmdResponse        = "aibot_respond_msg"         // 回复消息
	CmdResponseWelcome = "aibot_respond_welcome_msg" // 回复欢迎语
	CmdResponseUpdate  = "aibot_respond_update_msg"  // 更新模板卡片
	CmdSendMsg         = "aibot_send_msg"            // 主动发送消息

	// 企业微信 → 开发者
	CmdCallback      = "aibot_msg_callback"   // 消息推送回调
	CmdEventCallback = "aibot_event_callback" // 事件推送回调
)
