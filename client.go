package wecomaibot

import (
	"context"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/api"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/dispatch"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/logger"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/ws"
)

// Client 是企业微信智能机器人 SDK 的主入口。
type Client struct {
	opts       ClientOptions
	log        logger.Logger
	wsManager  *ws.Manager
	apiClient  *api.Client
	dispatcher *dispatch.Dispatcher
}

// NewClient 根据配置创建 Client。BotID 与 Secret 为必填项。
func NewClient(opts ClientOptions) *Client {
	log := opts.Logger
	if log == nil {
		log = logger.NewDefaultLogger("")
	}

	apiClient := api.NewClient(log, opts.RequestTimeout)

	wsManager := ws.NewManager(log, ws.Config{
		WsURL:                opts.WsURL,
		HeartbeatInterval:    opts.HeartbeatInterval,
		ReconnectBaseDelay:   opts.ReconnectInterval,
		MaxReconnectAttempts: opts.MaxReconnectAttempts,
	})
	wsManager.SetCredentials(opts.BotID, opts.Secret)

	d := dispatch.New(log)
	wsManager.OnMessage = d.Dispatch

	return &Client{
		opts:       opts,
		log:        log,
		wsManager:  wsManager,
		apiClient:  apiClient,
		dispatcher: d,
	}
}

// ===== 生命周期 =====

// Connect 建立 WebSocket 连接并等待认证完成。
func (c *Client) Connect(ctx context.Context) error {
	return c.wsManager.Connect(ctx)
}

// Close 主动断开连接并停止自动重连。
func (c *Client) Close() error {
	c.wsManager.Disconnect()
	return nil
}

// Run 建立连接并阻塞直到 ctx 取消，随后断开连接。
func (c *Client) Run(ctx context.Context) error {
	if err := c.Connect(ctx); err != nil {
		return err
	}
	<-ctx.Done()
	c.wsManager.Disconnect()
	return ctx.Err()
}

// IsConnected 返回当前连接状态。
func (c *Client) IsConnected() bool {
	return c.wsManager.IsConnected()
}

// ===== 消息处理回调注册 =====

// OnText 注册文本消息处理器。
func (c *Client) OnText(fn func(frame *Frame, msg *MsgText)) {
	c.dispatcher.H.OnText = func(f types.Frame, m *types.MsgText) { fn(&f, m) }
}

// OnImage 注册图片消息处理器。
func (c *Client) OnImage(fn func(frame *Frame, msg *MsgImage)) {
	c.dispatcher.H.OnImage = func(f types.Frame, m *types.MsgImage) { fn(&f, m) }
}

// OnVoice 注册语音消息处理器。
func (c *Client) OnVoice(fn func(frame *Frame, msg *MsgVoice)) {
	c.dispatcher.H.OnVoice = func(f types.Frame, m *types.MsgVoice) { fn(&f, m) }
}

// OnFile 注册文件消息处理器。
func (c *Client) OnFile(fn func(frame *Frame, msg *MsgFile)) {
	c.dispatcher.H.OnFile = func(f types.Frame, m *types.MsgFile) { fn(&f, m) }
}

// OnVideo 注册视频消息处理器（仅单聊）。
func (c *Client) OnVideo(fn func(frame *Frame, msg *MsgVideo)) {
	c.dispatcher.H.OnVideo = func(f types.Frame, m *types.MsgVideo) { fn(&f, m) }
}

// OnMixed 注册图文混排消息处理器。
func (c *Client) OnMixed(fn func(frame *Frame, msg *MsgMixed)) {
	c.dispatcher.H.OnMixed = func(f types.Frame, m *types.MsgMixed) { fn(&f, m) }
}

// OnMessage 注册通配消息处理器，raw 为原始 body JSON。
func (c *Client) OnMessage(fn func(frame *Frame, raw []byte)) {
	c.dispatcher.H.OnMessage = func(f types.Frame, raw []byte) { fn(&f, raw) }
}

// ===== 事件处理回调注册 =====

// OnEnterChat 注册进入会话事件处理器。
func (c *Client) OnEnterChat(fn func(frame *Frame, evt *EventEnterChat)) {
	c.dispatcher.H.OnEnterChat = func(f types.Frame, e *types.EventEnterChat) { fn(&f, e) }
}

// OnTemplateCardEvent 注册模板卡片事件处理器。
func (c *Client) OnTemplateCardEvent(fn func(frame *Frame, evt *EventTemplateCard)) {
	c.dispatcher.H.OnTemplateCard = func(f types.Frame, e *types.EventTemplateCard) { fn(&f, e) }
}

// OnFeedbackEvent 注册用户反馈事件处理器。
func (c *Client) OnFeedbackEvent(fn func(frame *Frame, evt *EventFeedback)) {
	c.dispatcher.H.OnFeedback = func(f types.Frame, e *types.EventFeedback) { fn(&f, e) }
}

// OnDisconnectedEvent 注册被动下线事件处理器。收到该事件意味着本连接已被新连接顶替，
// SDK 已自动抑制重连，业务侧可在此做清理或告警。
func (c *Client) OnDisconnectedEvent(fn func(frame *Frame, evt *EventDisconnected)) {
	c.dispatcher.H.OnDisconnected = func(f types.Frame, e *types.EventDisconnected) { fn(&f, e) }
}

// OnEvent 注册通配事件处理器，raw 为原始 body JSON。
func (c *Client) OnEvent(fn func(frame *Frame, raw []byte)) {
	c.dispatcher.H.OnEvent = func(f types.Frame, raw []byte) { fn(&f, raw) }
}

// ===== 连接生命周期事件回调 =====

// OnConnected 注册连接建立回调。
func (c *Client) OnConnected(fn func()) { c.wsManager.OnConnected = fn }

// OnAuthenticated 注册认证成功回调。
func (c *Client) OnAuthenticated(fn func()) { c.wsManager.OnAuthenticated = fn }

// OnDisconnected 注册连接断开回调。
func (c *Client) OnDisconnected(fn func(reason string)) { c.wsManager.OnDisconnected = fn }

// OnReconnecting 注册重连回调，attempt 为重连尝试次数。
func (c *Client) OnReconnecting(fn func(attempt int)) { c.wsManager.OnReconnecting = fn }

// OnError 注册错误回调。
func (c *Client) OnError(fn func(err error)) { c.wsManager.OnError = fn }
