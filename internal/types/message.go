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
}

// MsgImage 图片消息。对应 body.image。URL 为下载地址，AesKey 为解密密钥。
type MsgImage struct {
	URL    string `json:"url"`
	AesKey string `json:"aeskey"`
	From   From   `json:"-"`
}

// MsgVoice 语音消息。对应 body.voice，Content 为 ASR 转写文本。
type MsgVoice struct {
	Content string `json:"content"`
	From    From   `json:"-"`
}

// MsgFile 文件消息。对应 body.file。
type MsgFile struct {
	URL    string `json:"url"`
	AesKey string `json:"aeskey"`
	MD5    string `json:"md5,omitempty"`
	From   From   `json:"-"`
}

// MsgVideo 视频消息。对应 body.video，仅单聊支持。
type MsgVideo struct {
	URL    string `json:"url"`
	AesKey string `json:"aeskey"`
	From   From   `json:"-"`
}

// MsgMixed 图文混排消息。对应 body.mixed。
type MsgMixed struct {
	MsgItem []MixedItem `json:"msg_item"`
	From    From        `json:"-"`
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
