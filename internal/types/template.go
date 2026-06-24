package types

// TemplateCardType 模板卡片类型。
type TemplateCardType string

const (
	CardTextNotice          TemplateCardType = "text_notice"
	CardNewsNotice          TemplateCardType = "news_notice"
	CardButtonInteraction   TemplateCardType = "button_interaction"
	CardVoteInteraction     TemplateCardType = "vote_interaction"
	CardMultipleInteraction TemplateCardType = "multiple_interaction"
)

// TemplateCard 表示一张模板卡片。
//
// 模板卡片字段繁多且因 card_type 而异，这里采用与 Python SDK 一致的自由
// map 结构，由调用方按企业微信文档填充对应字段（card_type、source、
// main_title、task_id 等）。
type TemplateCard map[string]any
