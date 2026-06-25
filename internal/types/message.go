package types

// MsgType 消息类型。
type MsgType string

const (
	MsgTypeText  MsgType = "text"
	MsgTypeImage MsgType = "image"
	MsgTypeVoice MsgType = "voice"
	MsgTypeFile  MsgType = "file"
	MsgTypeVideo MsgType = "video"
	MsgTypeMixed MsgType = "mixed"
)

// From 消息发送者信息。对应企业微信回调 body.from。
type From struct {
	UserID   string `json:"userid,omitempty"`
	DeviceID string `json:"deviceid,omitempty"`
}

// MsgText 文本消息。对应 body.text，From 由分发器填充。
type MsgText struct {
	Content string `json:"content"`
	From    From   `json:"-"`
	// Quote 引用内容。用户引用某条消息（含机器人之前的回复）发问时非 nil，否则为 nil。
	Quote *Quote `json:"-"`
}

// MsgImage 图片消息。对应 body.image。URL 为下载地址，AesKey 为解密密钥。
type MsgImage struct {
	URL    string `json:"url"`
	AesKey string `json:"aeskey"`
	From   From   `json:"-"`
	// Quote 引用内容，用户引用消息发问时非 nil。
	Quote *Quote `json:"-"`
}

// MsgVoice 语音消息。对应 body.voice，Content 为 ASR 转写文本。
type MsgVoice struct {
	Content string `json:"content"`
	From    From   `json:"-"`
	// Quote 引用内容，用户引用消息发问时非 nil。
	Quote *Quote `json:"-"`
}

// MsgFile 文件消息。对应 body.file。
type MsgFile struct {
	URL    string `json:"url"`
	AesKey string `json:"aeskey"`
	MD5    string `json:"md5,omitempty"`
	From   From   `json:"-"`
	// Quote 引用内容，用户引用消息发问时非 nil。
	Quote *Quote `json:"-"`
}

// MsgVideo 视频消息。对应 body.video，仅单聊支持。
type MsgVideo struct {
	URL    string `json:"url"`
	AesKey string `json:"aeskey"`
	From   From   `json:"-"`
	// Quote 引用内容，用户引用消息发问时非 nil。
	Quote *Quote `json:"-"`
}

// MsgMixed 图文混排消息。对应 body.mixed。
type MsgMixed struct {
	MsgItem []MixedItem `json:"msg_item"`
	From    From        `json:"-"`
	// Quote 引用内容，用户引用消息发问时非 nil。
	Quote *Quote `json:"-"`
}

// MixedItem 混排消息中的单个子项。其类型由 MsgType 决定，对应字段非空。
type MixedItem struct {
	MsgType MsgType `json:"msgtype"`
	Text    *struct {
		Content string `json:"content"`
	} `json:"text,omitempty"`
	Image *struct {
		URL    string `json:"url"`
		AesKey string `json:"aeskey,omitempty"`
	} `json:"image,omitempty"`
}

// Quote 引用内容。对应 body.quote，与 text/image 等消息字段同级。
// 用户在企业微信里「引用」某条消息（可能是机器人之前的回复）后发问时，回调 body 会带上该字段。
//
// 注意：企业微信协议在 quote 中只下发被引用消息的类型与内容，不含被引用消息的 msgid 与发送者，
// 因此无法仅凭本字段判断被引用的消息是否为机器人自己的回复，需在应用层与已发回复内容比对确认。
type Quote struct {
	// MsgType 被引用消息的类型：text/image/mixed/voice/file/video。
	MsgType MsgType `json:"msgtype"`
	Text    *struct {
		Content string `json:"content"`
	} `json:"text,omitempty"`
	Image *struct {
		URL    string `json:"url"`
		AesKey string `json:"aeskey,omitempty"`
	} `json:"image,omitempty"`
	Voice *struct {
		Content string `json:"content"`
	} `json:"voice,omitempty"`
	File *struct {
		URL    string `json:"url"`
		AesKey string `json:"aeskey,omitempty"`
	} `json:"file,omitempty"`
	Video *struct {
		URL    string `json:"url"`
		AesKey string `json:"aeskey,omitempty"`
	} `json:"video,omitempty"`
	Mixed *struct {
		MsgItem []MixedItem `json:"msg_item"`
	} `json:"mixed,omitempty"`
}
