package dispatch

import (
	"encoding/json"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/logger"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

// Handlers 保存所有已注册的消息/事件回调。字段为 nil 表示未注册。
type Handlers struct {
	OnText  func(frame types.Frame, msg *types.MsgText)
	OnImage func(frame types.Frame, msg *types.MsgImage)
	OnVoice func(frame types.Frame, msg *types.MsgVoice)
	OnFile  func(frame types.Frame, msg *types.MsgFile)
	OnVideo func(frame types.Frame, msg *types.MsgVideo)
	OnMixed func(frame types.Frame, msg *types.MsgMixed)

	OnMessage func(frame types.Frame, raw []byte)

	OnEnterChat    func(frame types.Frame, evt *types.EventEnterChat)
	OnTemplateCard func(frame types.Frame, evt *types.EventTemplateCard)
	OnFeedback     func(frame types.Frame, evt *types.EventFeedback)
	OnDisconnected func(frame types.Frame, evt *types.EventDisconnected)
	OnEvent        func(frame types.Frame, raw []byte)
}

// Dispatcher 解析 WebSocket 帧并分发到对应的类型化回调。
type Dispatcher struct {
	log logger.Logger
	H   Handlers
}

// New 创建分发器。
func New(log logger.Logger) *Dispatcher {
	return &Dispatcher{log: log}
}

// msgBody 是消息回调 body 的外层结构。各消息类型字段独立嵌套。
type msgBody struct {
	MsgType types.MsgType   `json:"msgtype"`
	From    types.From      `json:"from"`
	Text    json.RawMessage `json:"text"`
	Image   json.RawMessage `json:"image"`
	Voice   json.RawMessage `json:"voice"`
	File    json.RawMessage `json:"file"`
	Video   json.RawMessage `json:"video"`
	Mixed   json.RawMessage `json:"mixed"`
	// Quote 引用内容，与 text/image 等字段同级，仅用户引用消息时存在。
	Quote *types.Quote `json:"quote"`
}

// parseMeta 从回调 body 顶层解析公共元信息，挂到 frame.Meta 上。
func parseMeta(frame *types.Frame) {
	var meta types.CallbackMeta
	if err := json.Unmarshal(frame.Body, &meta); err == nil {
		frame.Meta = &meta
	}
}

// Dispatch 处理一个收到的帧并触发相应回调。
func (d *Dispatcher) Dispatch(frame types.Frame) {
	if len(frame.Body) == 0 {
		d.log.Warn("Received invalid message format: empty body")
		return
	}

	// 打印原始回调 body，便于排查协议字段（如 quote 引用内容）。
	d.log.Debug("Received callback raw body: " + string(frame.Body))

	parseMeta(&frame)

	if frame.Cmd == types.CmdEventCallback {
		d.dispatchEvent(frame)
		return
	}
	d.dispatchMessage(frame)
}

func (d *Dispatcher) dispatchMessage(frame types.Frame) {
	var body msgBody
	if err := json.Unmarshal(frame.Body, &body); err != nil {
		d.log.Error("Failed to handle message:", err)
		return
	}
	if body.MsgType == "" {
		d.log.Warn("Received invalid message format: missing msgtype")
		return
	}

	if d.H.OnMessage != nil {
		d.H.OnMessage(frame, frame.Body)
	}

	switch body.MsgType {
	case types.MsgTypeText:
		if d.H.OnText != nil {
			msg := &types.MsgText{From: body.From, Quote: body.Quote}
			_ = json.Unmarshal(body.Text, msg)
			d.H.OnText(frame, msg)
		}
	case types.MsgTypeImage:
		if d.H.OnImage != nil {
			msg := &types.MsgImage{From: body.From, Quote: body.Quote}
			_ = json.Unmarshal(body.Image, msg)
			d.H.OnImage(frame, msg)
		}
	case types.MsgTypeVoice:
		if d.H.OnVoice != nil {
			msg := &types.MsgVoice{From: body.From, Quote: body.Quote}
			_ = json.Unmarshal(body.Voice, msg)
			d.H.OnVoice(frame, msg)
		}
	case types.MsgTypeFile:
		if d.H.OnFile != nil {
			msg := &types.MsgFile{From: body.From, Quote: body.Quote}
			_ = json.Unmarshal(body.File, msg)
			d.H.OnFile(frame, msg)
		}
	case types.MsgTypeVideo:
		if d.H.OnVideo != nil {
			msg := &types.MsgVideo{From: body.From, Quote: body.Quote}
			_ = json.Unmarshal(body.Video, msg)
			d.H.OnVideo(frame, msg)
		}
	case types.MsgTypeMixed:
		if d.H.OnMixed != nil {
			msg := &types.MsgMixed{From: body.From, Quote: body.Quote}
			_ = json.Unmarshal(body.Mixed, msg)
			d.H.OnMixed(frame, msg)
		}
	default:
		d.log.Debug("Received unhandled message type: " + string(body.MsgType))
	}
}

func (d *Dispatcher) dispatchEvent(frame types.Frame) {
	if d.H.OnEvent != nil {
		d.H.OnEvent(frame, frame.Body)
	}

	eventType, rawEvent, err := types.ParseEventType(frame.Body)
	if err != nil {
		d.log.Debug("Received event callback without parsable eventtype")
		return
	}

	switch eventType {
	case types.EventTypeEnterChat:
		if d.H.OnEnterChat != nil {
			evt := &types.EventEnterChat{}
			_ = json.Unmarshal(rawEvent, evt)
			d.H.OnEnterChat(frame, evt)
		}
	case types.EventTypeTemplateCard:
		if d.H.OnTemplateCard != nil {
			evt := &types.EventTemplateCard{}
			_ = json.Unmarshal(rawEvent, evt)
			d.H.OnTemplateCard(frame, evt)
		}
	case types.EventTypeFeedback:
		if d.H.OnFeedback != nil {
			evt := &types.EventFeedback{}
			_ = json.Unmarshal(rawEvent, evt)
			d.H.OnFeedback(frame, evt)
		}
	case types.EventTypeDisconnected:
		if d.H.OnDisconnected != nil {
			evt := &types.EventDisconnected{}
			_ = json.Unmarshal(rawEvent, evt)
			d.H.OnDisconnected(frame, evt)
		}
	default:
		d.log.Debug("Received unhandled event type: " + string(eventType))
	}
}
