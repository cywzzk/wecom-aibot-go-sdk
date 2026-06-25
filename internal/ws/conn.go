package ws

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/logger"
	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
	"github.com/gorilla/websocket"
)

// DefaultWsURL 是 SDK 内置默认 WebSocket 连接地址。
const DefaultWsURL = "wss://openws.work.weixin.qq.com"

// Config 连接管理器配置。
type Config struct {
	WsURL                string
	HeartbeatInterval    time.Duration
	ReconnectBaseDelay   time.Duration
	MaxReconnectAttempts int
}

// Manager 维护与企业微信的 WebSocket 长连接，负责认证、心跳、重连与串行回复队列。
type Manager struct {
	log logger.Logger

	wsURL                string
	heartbeatInterval    time.Duration
	reconnectBaseDelay   time.Duration
	maxReconnectAttempts int
	reconnectMaxDelay    time.Duration
	maxMissedPong        int
	replyAckTimeout      time.Duration
	maxReplyQueueSize    int

	botID  string
	secret string

	mu                sync.Mutex
	conn              *websocket.Conn
	reconnectAttempts int
	missedPong        int
	manualClose       bool

	writeMu sync.Mutex // 串行化对底层连接的写操作

	// 串行回复队列
	queueMu     sync.Mutex
	replyQueues map[string][]*queuedReply
	processing  map[string]bool
	pendingAcks map[string]chan *types.Frame

	// 入站消息队列（per 会话键有序消费，解除 recvLoop 与回复 ack 自锁）
	inboundMu       sync.Mutex
	inboundQueues   map[string][]types.Frame
	inboundActive   map[string]bool
	maxInboundQueue int

	// 心跳生命周期（每次连接重建）
	heartbeatStop chan struct{}

	// 认证结果（供首次 Connect 等待）
	authMu   sync.Mutex
	authWait chan error

	// 回调
	OnConnected     func()
	OnAuthenticated func()
	OnDisconnected  func(reason string)
	OnReconnecting  func(attempt int)
	OnError         func(err error)
	OnMessage       func(frame types.Frame)
}

type queuedReply struct {
	frame  types.Frame
	result chan replyResult
}

type replyResult struct {
	frame *types.Frame
	err   error
}

// NewManager 创建连接管理器。
func NewManager(log logger.Logger, cfg Config) *Manager {
	wsURL := cfg.WsURL
	if wsURL == "" {
		wsURL = DefaultWsURL
	}
	hb := cfg.HeartbeatInterval
	if hb <= 0 {
		hb = 30 * time.Second
	}
	rd := cfg.ReconnectBaseDelay
	if rd <= 0 {
		rd = time.Second
	}
	maxAttempts := cfg.MaxReconnectAttempts
	if maxAttempts == 0 {
		maxAttempts = 10
	}
	return &Manager{
		log:                  log,
		wsURL:                wsURL,
		heartbeatInterval:    hb,
		reconnectBaseDelay:   rd,
		maxReconnectAttempts: maxAttempts,
		reconnectMaxDelay:    30 * time.Second,
		maxMissedPong:        2,
		replyAckTimeout:      5 * time.Second,
		maxReplyQueueSize:    100,
		maxInboundQueue:      100,
		replyQueues:          make(map[string][]*queuedReply),
		processing:           make(map[string]bool),
		pendingAcks:          make(map[string]chan *types.Frame),
		inboundQueues:        make(map[string][]types.Frame),
		inboundActive:        make(map[string]bool),
	}
}

// SetCredentials 设置认证凭证。
func (m *Manager) SetCredentials(botID, secret string) {
	m.botID = botID
	m.secret = secret
}

// Connect 建立连接并阻塞等待认证完成。
//
// 首次拨号失败直接返回错误；连接建立后若中途断开，将在后台按指数退避自动重连。
func (m *Manager) Connect(ctx context.Context) error {
	m.mu.Lock()
	m.manualClose = false
	m.mu.Unlock()

	m.authMu.Lock()
	m.authWait = make(chan error, 1)
	wait := m.authWait
	m.authMu.Unlock()

	if err := m.dial(); err != nil {
		return err
	}

	// 等待认证结果。
	select {
	case err := <-wait:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// dial 建立一次 WebSocket 连接并启动接收循环。
func (m *Manager) dial() error {
	m.cleanupConn()

	m.log.Info("Connecting to WebSocket: " + m.wsURL + "...")
	conn, _, err := websocket.DefaultDialer.Dial(m.wsURL, nil)
	if err != nil {
		m.log.Error("Failed to create WebSocket connection:", err)
		if m.OnError != nil {
			m.OnError(err)
		}
		return err
	}

	m.mu.Lock()
	m.conn = conn
	m.reconnectAttempts = 0
	m.missedPong = 0
	m.mu.Unlock()

	m.log.Info("WebSocket connection established, sending auth...")
	if m.OnConnected != nil {
		m.OnConnected()
	}

	if err := m.sendAuth(); err != nil {
		m.log.Error("Failed to send auth frame:", err)
	}

	go m.recvLoop(conn)
	return nil
}

func (m *Manager) cleanupConn() {
	m.stopHeartbeat()
	m.mu.Lock()
	conn := m.conn
	m.conn = nil
	m.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
}

func (m *Manager) sendAuth() error {
	body, _ := json.Marshal(map[string]string{
		"bot_id": m.botID,
		"secret": m.secret,
	})
	return m.send(types.Frame{
		Cmd:     types.CmdSubscribe,
		Headers: types.WsFrameHeaders{ReqID: GenerateReqID(types.CmdSubscribe)},
		Body:    body,
	})
}

func (m *Manager) recvLoop(conn *websocket.Conn) {
	for {
		_, raw, err := conn.ReadMessage()
		if err != nil {
			m.handleConnClosed(err)
			return
		}
		var frame types.Frame
		if err := json.Unmarshal(raw, &frame); err != nil {
			m.log.Error("Failed to parse WebSocket message:", err)
			continue
		}
		m.handleFrame(frame)
	}
}

func (m *Manager) handleConnClosed(err error) {
	reason := err.Error()
	m.log.Warn("WebSocket connection closed: " + reason)
	m.stopHeartbeat()
	m.clearPendingMessages("WebSocket connection closed (" + reason + ")")
	m.clearInbound()
	if m.OnDisconnected != nil {
		m.OnDisconnected(reason)
	}

	m.mu.Lock()
	manual := m.manualClose
	m.mu.Unlock()
	if !manual {
		go m.scheduleReconnect()
	}
}

func (m *Manager) handleFrame(frame types.Frame) {
	switch frame.Cmd {
	case types.CmdCallback, types.CmdEventCallback:
		if frame.Cmd == types.CmdEventCallback {
			if evtType, _, err := types.ParseEventType(frame.Body); err == nil &&
				evtType == types.EventTypeDisconnected {
				// 被新连接顶替，标记被动下线，避免后续连接关闭时自动重连与新连接互踢。
				m.mu.Lock()
				m.manualClose = true
				m.mu.Unlock()
				m.log.Warn("Received disconnected_event: replaced by a new connection, suppressing auto-reconnect")
			}
		}
		m.enqueueInbound(frame)
		return
	}

	reqID := frame.Headers.ReqID

	// 回复消息回执
	m.queueMu.Lock()
	ackCh, isPending := m.pendingAcks[reqID]
	m.queueMu.Unlock()
	if isPending {
		f := frame
		select {
		case ackCh <- &f:
		default:
		}
		return
	}

	switch {
	case strings.HasPrefix(reqID, types.CmdSubscribe):
		m.handleAuthResponse(frame)
	case strings.HasPrefix(reqID, types.CmdHeartbeat):
		m.handleHeartbeatAck(frame)
	default:
		m.log.Warn("Received unknown frame")
		if m.OnMessage != nil {
			m.OnMessage(frame)
		}
	}
}

func (m *Manager) handleAuthResponse(frame types.Frame) {
	if frame.ErrCode != nil && *frame.ErrCode != 0 {
		err := errors.New("Authentication failed: " + frame.ErrMsg)
		m.log.Error(err.Error())
		m.signalAuth(err)
		if m.OnError != nil {
			m.OnError(err)
		}
		return
	}
	m.log.Info("Authentication successful")
	m.startHeartbeat()
	m.signalAuth(nil)
	if m.OnAuthenticated != nil {
		m.OnAuthenticated()
	}
}

func (m *Manager) signalAuth(err error) {
	m.authMu.Lock()
	wait := m.authWait
	m.authWait = nil
	m.authMu.Unlock()
	if wait != nil {
		select {
		case wait <- err:
		default:
		}
	}
}

func (m *Manager) handleHeartbeatAck(frame types.Frame) {
	if frame.ErrCode != nil && *frame.ErrCode != 0 {
		m.log.Warn("Heartbeat ack error: " + frame.ErrMsg)
		return
	}
	m.mu.Lock()
	m.missedPong = 0
	m.mu.Unlock()
	m.log.Debug("Received heartbeat ack")
}

// ===== 心跳 =====

func (m *Manager) startHeartbeat() {
	m.stopHeartbeat()
	stop := make(chan struct{})
	m.mu.Lock()
	m.heartbeatStop = stop
	m.mu.Unlock()
	go m.heartbeatLoop(stop)
	m.log.Debug("Heartbeat timer started")
}

func (m *Manager) stopHeartbeat() {
	m.mu.Lock()
	stop := m.heartbeatStop
	m.heartbeatStop = nil
	m.mu.Unlock()
	if stop != nil {
		close(stop)
		m.log.Debug("Heartbeat timer stopped")
	}
}

func (m *Manager) heartbeatLoop(stop chan struct{}) {
	ticker := time.NewTicker(m.heartbeatInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			m.sendHeartbeat()
		}
	}
}

func (m *Manager) sendHeartbeat() {
	m.mu.Lock()
	if m.missedPong >= m.maxMissedPong {
		m.mu.Unlock()
		m.log.Warn("No heartbeat ack received for consecutive pings, connection considered dead")
		m.stopHeartbeat()
		m.mu.Lock()
		conn := m.conn
		m.mu.Unlock()
		if conn != nil {
			_ = conn.Close()
		}
		return
	}
	m.missedPong++
	m.mu.Unlock()

	if err := m.send(types.Frame{
		Cmd:     types.CmdHeartbeat,
		Headers: types.WsFrameHeaders{ReqID: GenerateReqID(types.CmdHeartbeat)},
	}); err != nil {
		m.log.Error("Failed to send heartbeat:", err)
		return
	}
	m.log.Debug("Heartbeat sent")
}

// ===== 重连 =====

func (m *Manager) scheduleReconnect() {
	m.mu.Lock()
	if m.maxReconnectAttempts != -1 && m.reconnectAttempts >= m.maxReconnectAttempts {
		m.mu.Unlock()
		m.log.Error("Max reconnect attempts reached, giving up")
		if m.OnError != nil {
			m.OnError(errors.New("Max reconnect attempts exceeded"))
		}
		return
	}
	m.reconnectAttempts++
	attempt := m.reconnectAttempts
	m.mu.Unlock()

	// 指数退避: 1s, 2s, 4s, 8s ... 上限 30s
	delay := m.reconnectBaseDelay * time.Duration(1<<(attempt-1))
	if delay > m.reconnectMaxDelay || delay <= 0 {
		delay = m.reconnectMaxDelay
	}

	m.log.Info("Reconnecting (attempt " + itoa(attempt) + ")...")
	if m.OnReconnecting != nil {
		m.OnReconnecting(attempt)
	}

	time.Sleep(delay)

	m.mu.Lock()
	manual := m.manualClose
	m.mu.Unlock()
	if manual {
		return
	}

	if err := m.dial(); err != nil {
		go m.scheduleReconnect()
	}
}

// ===== 发送 =====

func (m *Manager) send(frame types.Frame) error {
	m.mu.Lock()
	conn := m.conn
	m.mu.Unlock()
	if conn == nil {
		return errors.New("WebSocket not connected, unable to send data")
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	return conn.WriteJSON(frame)
}

// Disconnect 主动断开连接（停止重连与心跳）。
func (m *Manager) Disconnect() {
	m.mu.Lock()
	m.manualClose = true
	conn := m.conn
	m.conn = nil
	m.mu.Unlock()

	m.stopHeartbeat()
	m.clearPendingMessages("Connection manually closed")

	if conn != nil {
		_ = conn.WriteControl(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "Manual disconnect"),
			time.Now().Add(time.Second))
		_ = conn.Close()
	}
	m.log.Info("WebSocket connection manually closed")
}

// IsConnected 返回当前连接状态。
func (m *Manager) IsConnected() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.conn != nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
