# recvLoop 异步分发修复 Implementation Plan

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** 解除 recvLoop 与回复 ack 的自锁，使消息回调在 per-会话有序队列的独立 goroutine 中执行，保证同会话有序、跨会话并发、recvLoop 永不阻塞。

**Architecture:** `recvLoop` 收到回调帧（`CmdCallback`/`CmdEventCallback`）后不再同步调用 `OnMessage`，而是按会话键投递到该会话的入站队列；每个会话键一个 worker goroutine 串行消费回调。控制帧（ack/auth/heartbeat）仍在 recvLoop 内就地处理，保证 ack 能被及时读出。复用 `processReplyQueue` 已验证的"队列空则退出、从 map 删除"的 goroutine 回收模式。

**Tech Stack:** Go、gorilla/websocket、标准库 `sync` / `testing`。

**设计文档：** `docs/plans/2026-06-25-recvloop-async-dispatch-design.md`

---

## 背景速读（执行者必读）

死锁链：`recvLoop`(`internal/ws/conn.go:205`) 单 goroutine 同步跑 `handleFrame → OnMessage → ... → SendReply`(`internal/ws/queue.go:63`)，`SendReply` 阻塞等 ack，而 ack 只能由 recvLoop 自己读出投递(`conn.go:260-270`) → 自锁。修复 = 把回调帧的处理移出 recvLoop 到独立 worker。

关键安全约束：**入站队列满时绝不能阻塞 recvLoop**（阻塞 → recvLoop 停读 ack → worker 的 SendReply 超时 → 死锁重现）。满时丢弃 + WARN。

---

## Task 1: Manager 增加入站队列字段与配置

**Files:**
- Modify: `internal/ws/conn.go`（Manager struct 约 51-58 行区域、NewManager 约 101-114 行）

**Step 1: 在 Manager struct 的"串行回复队列"块后新增入站队列字段**

在 `internal/ws/conn.go` 的 `pendingAcks map[string]chan *types.Frame` 行之后，新增：

```go
	// 入站消息队列（per 会话键有序消费，解除 recvLoop 与回复 ack 自锁）
	inboundMu        sync.Mutex
	inboundQueues    map[string][]types.Frame
	inboundActive    map[string]bool
	maxInboundQueue  int
```

**Step 2: 在 NewManager 的 return 字段中初始化**

在 `NewManager` 返回的 `&Manager{...}` 里，`maxReplyQueueSize: 100,` 之后新增 `maxInboundQueue: 100,`；在 `pendingAcks: make(...)` 之后新增：

```go
		inboundQueues:        make(map[string][]types.Frame),
		inboundActive:        make(map[string]bool),
```

**Step 3: 验证编译**

Run: `go build ./...`
Expected: 通过（字段暂未使用不会报错，因为是 struct 字段）。

**Step 4: Commit**

```bash
git add internal/ws/conn.go
git commit -m "feat(ws): 为 Manager 增加入站消息队列字段"
```

---

## Task 2: 会话键提取函数 + 单元测试（TDD）

**Files:**
- Create: `internal/ws/inbound.go`
- Test: `internal/ws/inbound_test.go`

会话键规则：群聊 `body.chatid` → 单聊 `body.from.userid` → 兜底 `frame.Headers.ReqID`。在 ws 层做轻量 body 顶层解析，不依赖 dispatch。

**Step 1: 写失败测试**

创建 `internal/ws/inbound_test.go`：

```go
package ws

import (
	"testing"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

func TestDispatchKey(t *testing.T) {
	cases := []struct {
		name string
		body string
		req  string
		want string
	}{
		{"群聊取 chatid", `{"chatid":"C1","from":{"userid":"U1"}}`, "R1", "C1"},
		{"单聊取 userid", `{"from":{"userid":"U1"}}`, "R1", "U1"},
		{"无 meta 回退 reqID", `{}`, "R1", "R1"},
		{"body 非法回退 reqID", `not-json`, "R1", "R1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := types.Frame{
				Headers: types.WsFrameHeaders{ReqID: c.req},
				Body:    []byte(c.body),
			}
			if got := dispatchKey(f); got != c.want {
				t.Errorf("dispatchKey = %q, want %q", got, c.want)
			}
		})
	}
}
```

**Step 2: 运行测试确认失败**

Run: `go test ./internal/ws/ -run TestDispatchKey -v`
Expected: 编译失败 `undefined: dispatchKey`。

**Step 3: 实现 dispatchKey**

创建 `internal/ws/inbound.go`：

```go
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
```

**Step 4: 运行测试确认通过**

Run: `go test ./internal/ws/ -run TestDispatchKey -v`
Expected: PASS（4 个子用例全过）。

**Step 5: Commit**

```bash
git add internal/ws/inbound.go internal/ws/inbound_test.go
git commit -m "feat(ws): 新增 dispatchKey 会话键提取"
```

---

## Task 3: 入站队列的入队 / 消费 / 回收逻辑

**Files:**
- Modify: `internal/ws/inbound.go`

复用 `queue.go:processReplyQueue` 的回收模式：worker 循环取队首；队列空 → 从 map 删除并退出。

**Step 1: 在 inbound.go 追加 enqueueInbound / consumeInbound / popInbound / clearInbound**

```go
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
```

**Step 2: 验证编译**

Run: `go build ./...`
Expected: 通过。

**Step 3: Commit**

```bash
git add internal/ws/inbound.go
git commit -m "feat(ws): 实现入站队列入队/消费/回收/清理"
```

---

## Task 4: recvLoop 改为异步分发回调帧

**Files:**
- Modify: `internal/ws/conn.go`（handleFrame 约 238-255 行；handleConnClosed 约 225 行；Disconnect 约 454 行）

**Step 1: 修改 handleFrame 把回调帧改为入队**

将 `internal/ws/conn.go` 中 handleFrame 的回调分支：

```go
	case types.CmdCallback, types.CmdEventCallback:
		if frame.Cmd == types.CmdEventCallback {
			...
		}
		if m.OnMessage != nil {
			m.OnMessage(frame)
		}
		return
```

改为（保留 disconnected_event 的就地处理逻辑，仅把 `OnMessage` 调用换成入队）：

```go
	case types.CmdCallback, types.CmdEventCallback:
		if frame.Cmd == types.CmdEventCallback {
			if evtType, _, err := types.ParseEventType(frame.Body); err == nil &&
				evtType == types.EventTypeDisconnected {
				m.mu.Lock()
				m.manualClose = true
				m.mu.Unlock()
				m.log.Warn("Received disconnected_event: replaced by a new connection, suppressing auto-reconnect")
			}
		}
		m.enqueueInbound(frame)
		return
```

注意：`default` 分支里的 `Received unknown frame → OnMessage(frame)`（约 277-281 行）保持不变（那是空 body 的异常帧，原行为保留）。

**Step 2: 在 handleConnClosed 中清理入站队列**

在 `handleConnClosed` 内 `m.clearPendingMessages(...)` 调用之后，新增一行：

```go
	m.clearInbound()
```

**Step 3: 在 Disconnect 中清理入站队列**

在 `Disconnect` 内 `m.clearPendingMessages("Connection manually closed")` 之后新增：

```go
	m.clearInbound()
```

**Step 4: 验证编译与现有测试**

Run: `go build ./... && go test ./...`
Expected: 通过。

**Step 5: Commit**

```bash
git add internal/ws/conn.go
git commit -m "fix(ws): recvLoop 回调帧改为异步入队，解除 ack 自锁"
```

---

## Task 5: 死锁回归测试（核心验收）

**Files:**
- Test: `internal/ws/inbound_test.go`（追加）

模拟死锁场景：OnMessage 回调内同步等待一个信号（代表 SendReply 等 ack），同时另一路投递 ack 信号。验证回调能完成而非超时——证明回调跑在独立 goroutine、recvLoop 不被阻塞。

> 说明：完整 SendReply 依赖真实 ws.Conn，单测层面用"回调内阻塞等待 channel"模拟 SendReply 等 ack 的语义即可。真实回环留待 examples/basic 手动验证（见 Task 7）。

**Step 1: 追加测试**

```go
func TestEnqueueInboundDoesNotBlockOnCallback(t *testing.T) {
	m := NewManager(logger.NewDefaultLogger(""), Config{})

	released := make(chan struct{})
	done := make(chan struct{})
	m.OnMessage = func(frame types.Frame) {
		<-released // 模拟 SendReply 阻塞等 ack
		close(done)
	}

	frame := types.Frame{
		Cmd:     types.CmdCallback,
		Headers: types.WsFrameHeaders{ReqID: "R1"},
		Body:    []byte(`{"from":{"userid":"U1"}}`),
	}

	// enqueueInbound 必须立即返回（不被回调阻塞）
	doneEnqueue := make(chan struct{})
	go func() { m.enqueueInbound(frame); close(doneEnqueue) }()
	select {
	case <-doneEnqueue:
	case <-time.After(time.Second):
		t.Fatal("enqueueInbound 被回调阻塞，recvLoop 会被卡死")
	}

	close(released)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("回调未在独立 goroutine 中完成")
	}
}
```

在文件 import 中补充 `"time"` 和 `"github.com/cywzzk/wecom-aibot-go-sdk/internal/logger"`。

**Step 2: 运行**

Run: `go test ./internal/ws/ -run TestEnqueueInboundDoesNotBlock -v`
Expected: PASS。

**Step 3: Commit**

```bash
git add internal/ws/inbound_test.go
git commit -m "test(ws): 入站队列不阻塞 recvLoop 回归测试"
```

---

## Task 6: 同会话有序 + 跨会话并发 + 回收测试

**Files:**
- Test: `internal/ws/inbound_test.go`（追加）

**Step 1: 同会话有序测试**

```go
func TestSameKeyOrdered(t *testing.T) {
	m := NewManager(logger.NewDefaultLogger(""), Config{})

	const n = 50
	var got []string
	var mu sync.Mutex
	done := make(chan struct{})
	m.OnMessage = func(frame types.Frame) {
		mu.Lock()
		got = append(got, string(frame.Body))
		if len(got) == n {
			close(done)
		}
		mu.Unlock()
	}

	for i := 0; i < n; i++ {
		m.enqueueInbound(types.Frame{
			Cmd:     types.CmdCallback,
			Headers: types.WsFrameHeaders{ReqID: "R"},
			Body:    []byte(itoa(i)), // 同 key（reqID=R 兜底），顺序应保持
		})
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("超时")
	}
	for i := 0; i < n; i++ {
		if got[i] != itoa(i) {
			t.Fatalf("第 %d 条乱序: got %s", i, got[i])
		}
	}
}
```

**Step 2: 跨会话并发测试**

```go
func TestDifferentKeysConcurrent(t *testing.T) {
	m := NewManager(logger.NewDefaultLogger(""), Config{})

	bothEntered := make(chan struct{}, 2)
	release := make(chan struct{})
	m.OnMessage = func(frame types.Frame) {
		bothEntered <- struct{}{}
		<-release
	}

	m.enqueueInbound(types.Frame{Cmd: types.CmdCallback,
		Headers: types.WsFrameHeaders{ReqID: "RA"}, Body: []byte(`{"chatid":"A"}`)})
	m.enqueueInbound(types.Frame{Cmd: types.CmdCallback,
		Headers: types.WsFrameHeaders{ReqID: "RB"}, Body: []byte(`{"chatid":"B"}`)})

	// 两个不同 key 的回调应能同时进入（并发）
	for i := 0; i < 2; i++ {
		select {
		case <-bothEntered:
		case <-time.After(time.Second):
			t.Fatal("跨会话未并发执行")
		}
	}
	close(release)
}
```

**Step 3: worker 回收测试**

```go
func TestWorkerCleanupAfterDrain(t *testing.T) {
	m := NewManager(logger.NewDefaultLogger(""), Config{})
	done := make(chan struct{})
	m.OnMessage = func(frame types.Frame) { close(done) }

	m.enqueueInbound(types.Frame{Cmd: types.CmdCallback,
		Headers: types.WsFrameHeaders{ReqID: "RX"}, Body: []byte(`{"chatid":"X"}`)})
	<-done

	// 等 worker 退出后 map 应被清空
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		m.inboundMu.Lock()
		_, q := m.inboundQueues["X"]
		_, a := m.inboundActive["X"]
		m.inboundMu.Unlock()
		if !q && !a {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("worker 退出后未回收 map 项")
}
```

确保 import 含 `"sync"`。

**Step 4: 运行全部 ws 测试**

Run: `go test ./internal/ws/ -v`
Expected: 全部 PASS。

**Step 5: Commit**

```bash
git add internal/ws/inbound_test.go
git commit -m "test(ws): 同会话有序/跨会话并发/worker 回收测试"
```

---

## Task 7: 全量构建测试 + examples 手动验证说明

**Files:**
- 无代码改动（验收）

**Step 1: 全量构建与测试**

Run: `go build ./... && go test ./...`
Expected: 全部通过。

**Step 2: 更新背景文档状态（可选）**

在 `docs/2026-06-24-recvloop-reply-ack-deadlock.md` 顶部状态行追加：「已修复，见 `docs/plans/2026-06-25-recvloop-async-dispatch-design.md`」。

**Step 3: 手动验证清单（需真实企微环境，记录到文档）**

- [ ] `examples/basic` 连发 3 条文本，企微端收到「正在思考中..」后的 finish 内容。
- [ ] 日志中 `Reply ack received` 正常、`Reply ack timeout` 消失。
- [ ] `Received unknown frame` / `empty body` WARN 消失。

**Step 4: Commit（若有文档改动）**

```bash
git add docs/
git commit -m "docs: 标记 recvLoop 自锁问题已修复"
```

---

## 完成标准

- 所有任务 commit 完成。
- `go build ./...` 与 `go test ./...` 通过。
- 死锁回归、同会话有序、跨会话并发、worker 回收测试全绿。
- examples 手动验证清单（真实环境）确认。
