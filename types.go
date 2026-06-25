package wecomaibot

import "github.com/cywzzk/wecom-aibot-go-sdk/internal/types"

// 帧与消息类型从内部 types 包重导出，使调用方仅需依赖本包。
type (
	Frame          = types.Frame
	WsFrameHeaders = types.WsFrameHeaders
	CallbackMeta   = types.CallbackMeta

	MsgType   = types.MsgType
	From      = types.From
	MsgText   = types.MsgText
	MsgImage  = types.MsgImage
	MsgVoice  = types.MsgVoice
	MsgFile   = types.MsgFile
	MsgVideo  = types.MsgVideo
	MsgMixed  = types.MsgMixed
	MixedItem = types.MixedItem
	Quote     = types.Quote

	EventType         = types.EventType
	EventEnterChat    = types.EventEnterChat
	EventTemplateCard = types.EventTemplateCard
	EventFeedback     = types.EventFeedback
	EventDisconnected = types.EventDisconnected

	TemplateCardType = types.TemplateCardType
	TemplateCard     = types.TemplateCard

	ReplyBody = types.ReplyBody
)

// 消息类型常量。
const (
	MsgTypeText  = types.MsgTypeText
	MsgTypeImage = types.MsgTypeImage
	MsgTypeVoice = types.MsgTypeVoice
	MsgTypeFile  = types.MsgTypeFile
	MsgTypeVideo = types.MsgTypeVideo
	MsgTypeMixed = types.MsgTypeMixed
)

// 事件类型常量。
const (
	EventTypeEnterChat    = types.EventTypeEnterChat
	EventTypeTemplateCard = types.EventTypeTemplateCard
	EventTypeFeedback     = types.EventTypeFeedback
	EventTypeDisconnected = types.EventTypeDisconnected
)

// 模板卡片类型常量。
const (
	CardTextNotice          = types.CardTextNotice
	CardNewsNotice          = types.CardNewsNotice
	CardButtonInteraction   = types.CardButtonInteraction
	CardVoteInteraction     = types.CardVoteInteraction
	CardMultipleInteraction = types.CardMultipleInteraction
)
