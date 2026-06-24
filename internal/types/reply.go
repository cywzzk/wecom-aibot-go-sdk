package types

import "encoding/json"

// ReplyBody 描述一条回复消息体。
//
// 最常见场景为文本回复，只需设置 Content（MsgType 默认为 "text"）。
// 设置 MsgType 为 "markdown" 时内容以 markdown 形式发送。
// 如需发送协议未直接支持的结构，使用 Raw 字段透传任意 JSON 对象，
// 此时其它字段被忽略。
type ReplyBody struct {
	MsgType string          // 默认 "text"，可设为 "markdown"
	Content string          // 文本/markdown 内容
	Raw     json.RawMessage // 透传原始 body（设置后忽略其它字段）
}

// MarshalJSON 将 ReplyBody 序列化为企业微信要求的嵌套结构。
func (b ReplyBody) MarshalJSON() ([]byte, error) {
	if len(b.Raw) > 0 {
		return b.Raw, nil
	}
	msgType := b.MsgType
	if msgType == "" {
		msgType = string(MsgTypeText)
	}
	wire := map[string]any{
		"msgtype": msgType,
		msgType:   map[string]string{"content": b.Content},
	}
	return json.Marshal(wire)
}

// streamPayload 是 stream 消息体中 stream 字段的内容。
type streamPayload struct {
	ID       string          `json:"id"`
	Finish   bool            `json:"finish"`
	Content  string          `json:"content"`
	MsgItem  []MixedItem     `json:"msg_item,omitempty"`
	Feedback json.RawMessage `json:"feedback,omitempty"`
}

// BuildStreamBody 构造 msgtype=stream 的回复 body。
// msgItem 仅在 finish=true 时透传；feedback 仅在首次回复时设置。
func BuildStreamBody(streamID, content string, finish bool, msgItem []MixedItem, feedback json.RawMessage) map[string]any {
	s := streamPayload{ID: streamID, Finish: finish, Content: content}
	if finish && len(msgItem) > 0 {
		s.MsgItem = msgItem
	}
	if len(feedback) > 0 {
		s.Feedback = feedback
	}
	return map[string]any{
		"msgtype": "stream",
		"stream":  s,
	}
}

// BuildStreamWithCardBody 构造 msgtype=stream_with_template_card 的回复 body。
func BuildStreamWithCardBody(streamID, content string, finish bool, msgItem []MixedItem, streamFeedback json.RawMessage, card *TemplateCard) map[string]any {
	s := streamPayload{ID: streamID, Finish: finish, Content: content}
	if finish && len(msgItem) > 0 {
		s.MsgItem = msgItem
	}
	if len(streamFeedback) > 0 {
		s.Feedback = streamFeedback
	}
	body := map[string]any{
		"msgtype": "stream_with_template_card",
		"stream":  s,
	}
	if card != nil {
		body["template_card"] = card
	}
	return body
}
