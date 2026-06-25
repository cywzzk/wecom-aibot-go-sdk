package types

import "encoding/json"

// EventType 事件类型。
type EventType string

const (
	EventTypeEnterChat    EventType = "enter_chat"
	EventTypeTemplateCard EventType = "template_card_event"
	EventTypeFeedback     EventType = "feedback_event"
	EventTypeDisconnected EventType = "disconnected_event"
)

// eventEnvelope 是事件回调 body 的外层结构: { msgtype: "event", event: {...} }。
type eventEnvelope struct {
	MsgType string          `json:"msgtype"`
	Event   json.RawMessage `json:"event"`
}

// EventEnterChat 进入会话事件：用户当天首次进入机器人单聊会话。
type EventEnterChat struct {
	EventType EventType `json:"eventtype"`
	ChatID    string    `json:"chat_id,omitempty"`
}

// EventTemplateCard 模板卡片事件：用户点击模板卡片按钮。
// event_key/task_id/card_type 嵌套在内层 template_card_event 对象内。
type EventTemplateCard struct {
	EventType         EventType `json:"eventtype"`
	TemplateCardEvent struct {
		CardType string `json:"card_type,omitempty"`
		EventKey string `json:"event_key,omitempty"`
		TaskID   string `json:"task_id,omitempty"`
	} `json:"template_card_event"`
}

// EventFeedback 用户反馈事件：用户对机器人回复进行反馈。
type EventFeedback struct {
	EventType EventType `json:"eventtype"`
	MsgID     string    `json:"msg_id,omitempty"`
	Rating    int       `json:"rating,omitempty"`
}

// EventDisconnected 被动下线事件：有新连接建立时，系统给旧连接推送该事件并主动断开。
// 收到后不应触发自动重连，否则会与新连接互踢。
type EventDisconnected struct {
	EventType EventType `json:"eventtype"`
}

// ParseEventType 从事件回调 body 中提取 eventtype，并返回内层 event 原始 JSON。
func ParseEventType(body []byte) (EventType, json.RawMessage, error) {
	var env eventEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return "", nil, err
	}
	var head struct {
		EventType EventType `json:"eventtype"`
	}
	if err := json.Unmarshal(env.Event, &head); err != nil {
		return "", env.Event, err
	}
	return head.EventType, env.Event, nil
}
