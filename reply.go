package wecomaibot

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/crypto"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/ws"
)

// Feedback 出方向消息携带的反馈标识。长连接文档中所有出方向消息
// （markdown/stream/template_card）的 feedback 字段格式为 {"id": "FEEDBACKID"}，
// id ≤256 字节（utf-8）。用户对该消息反馈时会触发 feedback_event 回调。
//
// 注意：入方向 feedback_event 回调的字段（msg_id/rating）见 EventFeedback，二者语义不同。
type Feedback struct {
	ID string `json:"id"`
}

// StreamOption 配置流式回复的可选参数。
type StreamOption func(*streamConfig)

type streamConfig struct {
	finish   bool
	msgItem  []MixedItem
	feedback *Feedback
	card     *TemplateCard
}

// WithFinish 标记流式消息结束。
func WithFinish(finish bool) StreamOption {
	return func(c *streamConfig) { c.finish = finish }
}

// WithMsgItem 设置结束时附带的图文混排项（仅 finish=true 时生效）。
func WithMsgItem(items ...MixedItem) StreamOption {
	return func(c *streamConfig) { c.msgItem = items }
}

// WithFeedback 设置反馈信息（仅首次回复时设置）。
func WithFeedback(fb *Feedback) StreamOption {
	return func(c *streamConfig) { c.feedback = fb }
}

// WithTemplateCard 为 ReplyStreamWithCard 设置模板卡片（同一消息只能回复一次）。
func WithTemplateCard(card *TemplateCard) StreamOption {
	return func(c *streamConfig) { c.card = card }
}

// NewStreamID 生成一个新的流式消息 ID，用于 ReplyStream / ReplyStreamWithCard。
// 同一次流式回复的多条消息应复用同一个 ID。
func NewStreamID() string {
	return ws.GenerateReqID("stream")
}

func reqIDOf(frame *Frame) (string, error) {
	if frame == nil {
		return "", errors.New("reply: frame is nil")
	}
	if frame.Headers.ReqID == "" {
		return "", errors.New("reply: frame has empty req_id")
	}
	return frame.Headers.ReqID, nil
}

// Reply 发送通用回复消息。
func (c *Client) Reply(frame *Frame, body ReplyBody) error {
	reqID, err := reqIDOf(frame)
	if err != nil {
		return err
	}
	_, err = c.wsManager.SendReply(reqID, body, types.CmdResponse)
	return err
}

// ReplyStream 发送流式文本回复。
//
// 中间内容调用时不带 WithFinish；最终内容调用 WithFinish(true)，
// 可附带 WithMsgItem。首次回复可用 WithFeedback 设置反馈。
func (c *Client) ReplyStream(frame *Frame, streamID, content string, opts ...StreamOption) error {
	reqID, err := reqIDOf(frame)
	if err != nil {
		return err
	}
	cfg := applyStreamOpts(opts)
	body := types.BuildStreamBody(streamID, content, cfg.finish, cfg.msgItem, marshalFeedback(cfg.feedback))
	_, err = c.wsManager.SendReply(reqID, body, types.CmdResponse)
	return err
}

// ReplyWelcome 发送欢迎语回复（用于 enter_chat 等事件，需在 5 秒内回复）。
func (c *Client) ReplyWelcome(frame *Frame, body ReplyBody) error {
	reqID, err := reqIDOf(frame)
	if err != nil {
		return err
	}
	_, err = c.wsManager.SendReply(reqID, body, types.CmdResponseWelcome)
	return err
}

// ReplyTemplateCard 回复模板卡片消息。
func (c *Client) ReplyTemplateCard(frame *Frame, card TemplateCard, feedback *Feedback) error {
	reqID, err := reqIDOf(frame)
	if err != nil {
		return err
	}
	cardObj := card
	if feedback != nil {
		cardObj = cloneWithFeedback(card, feedback)
	}
	body := map[string]any{
		"msgtype":       "template_card",
		"template_card": cardObj,
	}
	_, err = c.wsManager.SendReply(reqID, body, types.CmdResponse)
	return err
}

// ReplyStreamWithCard 发送流式消息 + 模板卡片组合回复。
func (c *Client) ReplyStreamWithCard(frame *Frame, streamID, content string, opts ...StreamOption) error {
	reqID, err := reqIDOf(frame)
	if err != nil {
		return err
	}
	cfg := applyStreamOpts(opts)
	body := types.BuildStreamWithCardBody(streamID, content, cfg.finish, cfg.msgItem, marshalFeedback(cfg.feedback), cfg.card)
	_, err = c.wsManager.SendReply(reqID, body, types.CmdResponse)
	return err
}

// UpdateTemplateCard 更新模板卡片（用于 template_card_event，需在 5 秒内回复）。
// userIds 为要替换卡片的 userid 列表，可为空。card 的 task_id 需与回调一致。
func (c *Client) UpdateTemplateCard(frame *Frame, card TemplateCard, userIds []string) error {
	reqID, err := reqIDOf(frame)
	if err != nil {
		return err
	}
	body := map[string]any{
		"response_type": "update_template_card",
		"template_card": card,
	}
	if len(userIds) > 0 {
		body["userids"] = userIds
	}
	_, err = c.wsManager.SendReply(reqID, body, types.CmdResponseUpdate)
	return err
}

// ChatType 主动推送消息时的会话类型，对应 aibot_send_msg 的 chat_type 字段。
type ChatType uint32

const (
	// ChatTypeCompat 兼容模式（不填/0）：优先按群聊处理。
	ChatTypeCompat ChatType = 0
	// ChatTypeSingle 单聊：chatid 填用户 userid。
	ChatTypeSingle ChatType = 1
	// ChatTypeGroup 群聊：chatid 填群 chatid。
	ChatTypeGroup ChatType = 2
)

// SendMessage 主动向指定会话推送消息。chatID 单聊填用户 userid，群聊填群 chatid。
// body 为原始消息体（如 {"msgtype":"markdown","markdown":{"content":"..."}}）。
//
// 未指定 chat_type（兼容模式）。如需明确单聊/群聊，使用 SendMessageTo。
func (c *Client) SendMessage(chatID string, body map[string]any) error {
	return c.SendMessageTo(chatID, ChatTypeCompat, body)
}

// SendMessageTo 主动推送消息并指定会话类型。chatType 为 ChatTypeSingle/ChatTypeGroup，
// ChatTypeCompat 时不携带 chat_type 字段（与 SendMessage 行为一致）。
func (c *Client) SendMessageTo(chatID string, chatType ChatType, body map[string]any) error {
	reqID := ws.GenerateReqID(types.CmdSendMsg)
	full := map[string]any{"chatid": chatID}
	if chatType != ChatTypeCompat {
		full["chat_type"] = uint32(chatType)
	}
	for k, v := range body {
		full[k] = v
	}
	_, err := c.wsManager.SendReply(reqID, full, types.CmdSendMsg)
	return err
}

// DownloadFile 下载文件并用 AES 密钥解密。aesKey 取自消息中的 image.aeskey 或
// file.aeskey；为空时返回原始数据。返回 (数据, 文件名, error)。
func (c *Client) DownloadFile(url, aesKey string) ([]byte, string, error) {
	data, filename, err := c.apiClient.DownloadFileRaw(context.Background(), url)
	if err != nil {
		return nil, "", err
	}
	if aesKey == "" {
		c.log.Warn("No aes_key provided, returning raw file data")
		return data, filename, nil
	}
	decrypted, err := crypto.DecryptFile(data, aesKey)
	if err != nil {
		return nil, "", err
	}
	return decrypted, filename, nil
}

// ===== 内部辅助 =====

func applyStreamOpts(opts []StreamOption) streamConfig {
	var cfg streamConfig
	for _, o := range opts {
		o(&cfg)
	}
	return cfg
}

func marshalFeedback(fb *Feedback) json.RawMessage {
	if fb == nil {
		return nil
	}
	raw, _ := json.Marshal(fb)
	return raw
}

func cloneWithFeedback(card TemplateCard, fb *Feedback) TemplateCard {
	out := make(TemplateCard, len(card)+1)
	for k, v := range card {
		out[k] = v
	}
	out["feedback"] = fb
	return out
}
