package types

import "encoding/json"

// Frame 是 WebSocket 通信的基础帧结构，对应 JSON: { cmd?, headers, body?, errcode?, errmsg? }。
type Frame struct {
	Cmd     string          `json:"cmd,omitempty"`
	Headers WsFrameHeaders  `json:"headers"`
	Body    json.RawMessage `json:"body,omitempty"`
	ErrCode *int            `json:"errcode,omitempty"`
	ErrMsg  string          `json:"errmsg,omitempty"`

	// Meta 为分发器从 body 顶层解析出的回调元信息，仅在消息/事件回调时填充，
	// 不参与帧的 JSON 序列化。
	Meta *CallbackMeta `json:"-"`
}

// CallbackMeta 是消息/事件回调 body 顶层的公共元信息。
//
// 这些字段位于 body（而非 headers），由分发器解析后挂到 Frame.Meta 上，
// 供所有 OnXxx 回调访问，用于群聊判断、消息排重等。
type CallbackMeta struct {
	MsgID      string `json:"msgid,omitempty"`       // 本次回调唯一标志，用于排重
	AiBotID    string `json:"aibotid,omitempty"`     // 机器人 BotID
	ChatID     string `json:"chatid,omitempty"`      // 会话 ID（仅群聊返回）
	ChatType   string `json:"chattype,omitempty"`    // single(单聊)/group(群聊)
	CreateTime int64  `json:"create_time,omitempty"` // 事件时间戳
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

	CmdUploadMediaInit   = "aibot_upload_media_init"   // 分片上传：初始化
	CmdUploadMediaChunk  = "aibot_upload_media_chunk"  // 分片上传：上传分片
	CmdUploadMediaFinish = "aibot_upload_media_finish" // 分片上传：完成

	// 企业微信 → 开发者
	CmdCallback      = "aibot_msg_callback"   // 消息推送回调
	CmdEventCallback = "aibot_event_callback" // 事件推送回调
)
