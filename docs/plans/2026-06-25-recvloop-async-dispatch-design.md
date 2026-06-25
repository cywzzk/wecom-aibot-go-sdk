# recvLoop 与回复 ack 自锁 — 修复设计（异步分发 + per-会话有序队列）

> 创建日期：2026-06-25
> 状态：设计已确认，待实现
> 背景文档：`docs/2026-06-24-recvloop-reply-ack-deadlock.md`
> 相关代码：`internal/ws/conn.go`、`internal/ws/queue.go`、`internal/dispatch/dispatch.go`

---

## 一、问题

`recvLoop`（`conn.go:205`）在单个 goroutine 内同步执行：

```
recvLoop → handleFrame → OnMessage → Dispatch → OnText → ReplyStream → SendReply（阻塞等 ack）
```

`SendReply`（`queue.go:63`）阻塞等待 ack，而 ack 帧只能由 `recvLoop` 自己读出并投递（`conn.go:260`）。recvLoop 此刻卡在回调里 → **自锁**，5 秒后回复超时。

> 注：原设计文档（`docs/plans/2026-06-23-...-design.md:197`）的 goroutine 拓扑中 `dispatch goroutine` 本就独立于 `recvLoop`。当前实现把回调放在 recvLoop 内同步执行，是**实现对设计的偏离**，本次修复使实现回归设计意图。

## 二、目标

1. recvLoop 永不被业务回调阻塞，ack/auth/heartbeat 帧能及时读出。
2. 同一会话（同 chatid / 同 userid）的多条消息严格按到达顺序串行处理。
3. 跨会话并发，互不阻塞。
4. 无 goroutine 泄漏。
5. `go build ./...` 与 `go test ./...` 通过。

## 三、方案：异步分发 + per-会话有序队列

### 3.1 recvLoop 职责收敛

`handleFrame` 中区分两类帧：

- **控制帧**（ack / auth / heartbeat）：保持现状，在 recvLoop 内**就地处理**。这些处理只是 channel 投递或计数器更新，不会阻塞，保证 recvLoop 持续可读，ack 能被及时读出。
- **回调帧**（`CmdCallback` / `CmdEventCallback`）：不再同步调用 `OnMessage`，改为按**会话键**投递到该会话的有序入站队列，由独立 worker goroutine 消费。

### 3.2 会话键（dispatchKey）

按优先级取：

1. 群聊：`frame.Meta.ChatID`（消息回调）
2. 单聊：`frame.Meta` 中的 `from.userid`
3. 兜底：`frame.Headers.ReqID`

> Meta 由 `dispatch.parseMeta` 解析。recvLoop 侧需要在投递前能拿到会话键。由于 Meta 解析发生在 dispatch 层，会话键的提取逻辑放在 ws 层用一个轻量的 body 顶层解析（仅取 chatid / from.userid），避免把 dispatch 的完整解析提前。键取不到时回退到 ReqID，保证总有键可用。

### 3.3 per-会话有序队列（复用现有模式）

复用 `queue.go:processReplyQueue` 已验证的"队列空则退出并从 map 删除"模式，结构对称：

```go
// Manager 新增字段
inboundMu     sync.Mutex
inboundQueues map[string][]types.Frame
inboundActive map[string]bool
```

投递与消费：

```
handleFrame（回调帧）
  → enqueueInbound(key, frame)         // 入队，非阻塞
      若该 key 当前无 worker → go consumeInbound(key)

consumeInbound(key):                    // 每会话一个，串行
  for {
    取队首 frame；队列空则从 map 删除、退出 → goroutine 自然回收
    m.OnMessage(frame)                   // 同步执行业务回调（含 SendReply）
    popInbound(key)
  }
```

worker 内 `SendReply` 阻塞等 ack 时，recvLoop 仍在自由运行读取 ack → 死锁解除。

### 3.4 背压策略（关键安全点）

入站队列设上限（复用 `maxReplyQueueSize` 或新增 `maxInboundQueueSize`，默认 100）。**队列满时绝不阻塞 recvLoop**——非阻塞丢弃该帧并打印 WARN。

> 原因：若满时阻塞 recvLoop，recvLoop 停止读 ack → 同会话 worker 的 SendReply 等 ack 超时 → 死锁重现。背压必须以"丢弃 + 告警"而非"阻塞"实现。

### 3.5 连接断开清理

`handleConnClosed` / `Disconnect` 现已调用 `clearPendingMessages` 清理回复队列。需补充清理入站队列（清空 `inboundQueues`），避免断连后残留帧被新连接的 worker 误处理。worker 通过"队列被清空 → 退出"自然收敛。

## 四、并发模型（修复后）

```
recvLoop goroutine            — 只读帧 + 控制帧就地处理 + 回调帧入队（永不阻塞）
  ├─ ack/auth/heartbeat       → 就地处理
  └─ 回调帧                    → enqueueInbound(key)

consumeInbound goroutine（per 会话键，按需创建/回收）
  └─ 串行 OnMessage → Dispatch → OnXxx → SendReply
                                          └─ 等 ack（recvLoop 此刻仍在读，ack 正常到达）

processReplyQueue goroutine（per req_id，已存在，不变）
  └─ 发送回复帧 + 等 ack
```

## 五、错误处理

- 入站队列满：丢弃 + WARN，不阻塞。
- 会话键取不到：回退 ReqID。
- 连接断开：清空入站队列，worker 自然退出。
- 业务回调 panic：在 `consumeInbound` 内 `recover`，记录日志，不让 worker goroutine 崩溃影响后续消息（新增防护，因为回调现在跑在独立 goroutine）。

## 六、测试

1. **死锁回归测试**：mock 一个回环——recvLoop 收到回调帧 → 回调内 SendReply → mock server 回 ack。验证 ack 正常收到、无 5s 超时。
2. **同会话有序**：同一 key 连续投递 N 帧，回调记录处理顺序，断言严格递增。
3. **跨会话并发**：两个 key 各投递阻塞型回调，验证二者并发而非串行。
4. **背压**：队列灌满，验证超限帧被丢弃且 recvLoop 不阻塞。
5. **worker 回收**：投递后队列处理完，验证 `inboundQueues` / `inboundActive` map 中对应 key 被删除。
6. `go build ./...` + `go test ./...`。

## 七、验收标准（对齐背景文档第五节）

- [ ] `Reply ack timeout` 不再出现；`Reply ack received` 正常打印。
- [ ] `Received unknown frame` / `empty body` WARN 消失。
- [ ] 企微端能收到「正在思考中..」之后的 finish 帧。
- [ ] 同会话消息顺序回归测试通过。
- [ ] `go build ./...` 与 `go test ./...` 通过。
