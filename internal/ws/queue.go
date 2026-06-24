package ws

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

// marshalBody 将回复体序列化为 JSON。支持 json.RawMessage、实现 Marshaler 的类型
// 以及普通 map/struct。
func marshalBody(body any) (json.RawMessage, error) {
	if raw, ok := body.(json.RawMessage); ok {
		return raw, nil
	}
	return json.Marshal(body)
}

// deliverResult 非阻塞地向回复结果通道投递结果，避免连接断开与超时竞争时阻塞 goroutine。
func deliverResult(ch chan replyResult, res replyResult) {
	select {
	case ch <- res:
	default:
	}
}

// SendReply 通过 WebSocket 发送回复消息（串行队列版本）。
//
// 同一个 req_id 的消息会被放入队列串行发送，每条消息发送后等待服务端回执
// （超时 5 秒）。返回回执帧或错误。
func (m *Manager) SendReply(reqID string, body any, cmd string) (*types.Frame, error) {
	if cmd == "" {
		cmd = types.CmdResponse
	}
	rawBody, err := marshalBody(body)
	if err != nil {
		return nil, err
	}
	frame := types.Frame{
		Cmd:     cmd,
		Headers: types.WsFrameHeaders{ReqID: reqID},
		Body:    rawBody,
	}

	item := &queuedReply{frame: frame, result: make(chan replyResult, 1)}

	m.queueMu.Lock()
	queue := m.replyQueues[reqID]
	if len(queue) >= m.maxReplyQueueSize {
		m.queueMu.Unlock()
		m.log.Warn("Reply queue for reqId " + reqID + " exceeds max size, rejecting new message")
		return nil, errors.New("reply queue for reqId " + reqID + " exceeds max size")
	}
	m.replyQueues[reqID] = append(queue, item)
	startProcessing := len(m.replyQueues[reqID]) == 1 && !m.processing[reqID]
	m.queueMu.Unlock()

	if startProcessing {
		go m.processReplyQueue(reqID)
	}

	res := <-item.result
	return res.frame, res.err
}

func (m *Manager) processReplyQueue(reqID string) {
	m.queueMu.Lock()
	m.processing[reqID] = true
	m.queueMu.Unlock()
	defer func() {
		m.queueMu.Lock()
		delete(m.processing, reqID)
		m.queueMu.Unlock()
	}()

	for {
		m.queueMu.Lock()
		queue := m.replyQueues[reqID]
		if len(queue) == 0 {
			delete(m.replyQueues, reqID)
			m.queueMu.Unlock()
			return
		}
		item := queue[0]
		m.queueMu.Unlock()

		// 在发送前注册回执通道，避免服务端回执先于注册到达而丢失。
		ackCh := make(chan *types.Frame, 1)
		m.queueMu.Lock()
		m.pendingAcks[reqID] = ackCh
		m.queueMu.Unlock()

		// 发送帧
		if err := m.send(item.frame); err != nil {
			m.log.Error("Failed to send reply for reqId " + reqID + ": " + err.Error())
			m.queueMu.Lock()
			delete(m.pendingAcks, reqID)
			m.queueMu.Unlock()
			m.popQueue(reqID)
			deliverResult(item.result, replyResult{err: err})
			continue
		}
		m.log.Debug("Reply message sent via WebSocket, reqId: " + reqID)

		select {
		case ack := <-ackCh:
			m.queueMu.Lock()
			delete(m.pendingAcks, reqID)
			m.queueMu.Unlock()
			m.popQueue(reqID)
			if ack.ErrCode != nil && *ack.ErrCode != 0 {
				deliverResult(item.result, replyResult{err: errors.New("reply ack error: " + ack.ErrMsg)})
			} else {
				m.log.Debug("Reply ack received for reqId: " + reqID)
				deliverResult(item.result, replyResult{frame: ack})
			}
		case <-time.After(m.replyAckTimeout):
			m.queueMu.Lock()
			delete(m.pendingAcks, reqID)
			m.queueMu.Unlock()
			m.log.Warn("Reply ack timeout for reqId: " + reqID)
			m.popQueue(reqID)
			deliverResult(item.result, replyResult{err: errors.New("reply ack timeout for reqId: " + reqID)})
		}
	}
}

func (m *Manager) popQueue(reqID string) {
	m.queueMu.Lock()
	defer m.queueMu.Unlock()
	queue := m.replyQueues[reqID]
	if len(queue) > 0 {
		m.replyQueues[reqID] = queue[1:]
	}
}

// clearPendingMessages 连接断开时清理所有待处理回执与队列。
func (m *Manager) clearPendingMessages(reason string) {
	m.queueMu.Lock()
	defer m.queueMu.Unlock()

	for reqID := range m.pendingAcks {
		delete(m.pendingAcks, reqID)
	}
	for reqID, queue := range m.replyQueues {
		for _, item := range queue {
			deliverResult(item.result, replyResult{err: errors.New(reason)})
		}
		delete(m.replyQueues, reqID)
	}
}
