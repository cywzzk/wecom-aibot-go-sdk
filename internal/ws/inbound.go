package ws

import (
	"encoding/json"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

// dispatchKey 计算回调帧的会话键，用于 per-会话有序队列。
// 优先级：群聊 chatid > 单聊 from.userid > 兜底 req_id。
func dispatchKey(frame types.Frame) string {
	var head struct {
		ChatID string `json:"chatid"`
		From   struct {
			UserID string `json:"userid"`
		} `json:"from"`
	}
	if len(frame.Body) > 0 {
		if err := json.Unmarshal(frame.Body, &head); err == nil {
			if head.ChatID != "" {
				return head.ChatID
			}
			if head.From.UserID != "" {
				return head.From.UserID
			}
		}
	}
	return frame.Headers.ReqID
}

// enqueueInbound 将回调帧投递到会话键对应的入站队列。
// 队列满时丢弃并告警——绝不阻塞 recvLoop，否则 ack 无法被读出会重现死锁。
func (m *Manager) enqueueInbound(frame types.Frame) {
	key := dispatchKey(frame)

	m.inboundMu.Lock()
	if len(m.inboundQueues[key]) >= m.maxInboundQueue {
		m.inboundMu.Unlock()
		m.log.Warn("Inbound queue for key " + key + " exceeds max size, dropping frame")
		return
	}
	m.inboundQueues[key] = append(m.inboundQueues[key], frame)
	start := !m.inboundActive[key]
	if start {
		m.inboundActive[key] = true
	}
	m.inboundMu.Unlock()

	if start {
		go m.consumeInbound(key)
	}
}

// consumeInbound 串行消费某会话键的入站队列，队列空则退出并回收。
func (m *Manager) consumeInbound(key string) {
	defer func() {
		m.inboundMu.Lock()
		delete(m.inboundActive, key)
		m.inboundMu.Unlock()
	}()

	for {
		m.inboundMu.Lock()
		queue := m.inboundQueues[key]
		if len(queue) == 0 {
			delete(m.inboundQueues, key)
			m.inboundMu.Unlock()
			return
		}
		frame := queue[0]
		m.inboundMu.Unlock()

		m.invokeOnMessage(frame)
		m.popInbound(key)
	}
}

// invokeOnMessage 调用业务回调，recover 防止单条回调 panic 终止 worker。
func (m *Manager) invokeOnMessage(frame types.Frame) {
	defer func() {
		if r := recover(); r != nil {
			m.log.Error("Panic in message handler, recovered")
		}
	}()
	if m.OnMessage != nil {
		m.OnMessage(frame)
	}
}

func (m *Manager) popInbound(key string) {
	m.inboundMu.Lock()
	defer m.inboundMu.Unlock()
	queue := m.inboundQueues[key]
	if len(queue) > 0 {
		m.inboundQueues[key] = queue[1:]
	}
}

// clearInbound 连接断开时清空入站队列，worker 通过队列被清空自然退出。
func (m *Manager) clearInbound() {
	m.inboundMu.Lock()
	defer m.inboundMu.Unlock()
	for key := range m.inboundQueues {
		delete(m.inboundQueues, key)
	}
}
