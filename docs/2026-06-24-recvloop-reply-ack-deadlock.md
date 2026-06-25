# 流式回复 ack 超时问题 — 背景与根因分析交接文档

> 创建日期：2026-06-24
> 状态：**仅分析，未改动代码**，用于后续会话继承上下文并决策修复方案
> 复现日志：`examples/basic/1.log`
> 相关代码：`internal/ws/conn.go`、`internal/ws/queue.go`、`internal/dispatch/dispatch.go`、`examples/basic/main.go`

---

## 一、现象

运行 `examples/basic` 示例，用户在企业微信端连续发送文本消息（123 / 456 / 789），**企微端只显示「正在思考中..」，永远收不到最终回复**。

进程日志（`1.log`）每条消息都呈现固定模式：

```
22:05:59 收到文本消息 [T28400015A]: 123
[14:05:59] Reply message sent via WebSocket, reqId: GsU2MTQMR2qZ_VsxsvAqFAAA
[14:06:04] Reply ack timeout for reqId: GsU2MTQMR2qZ_VsxsvAqFAAA      ← 整 5 秒后
22:06:04 流式回复失败: reply ack timeout for reqId: GsU2MTQMR2qZ_VsxsvAqFAAA
[14:06:04] Received unknown frame                                     ← 紧接着
[14:06:04] Received invalid message format: empty body                ← 紧接着
```

关键时间特征：`Reply message sent` → `Reply ack timeout` **恰好间隔 5 秒**，等于 `replyAckTimeout`（`conn.go:109` 默认 5s）。说明这不是网络抖动，而是**确定性的内部阻塞**。

---

## 二、根因：`recvLoop` 与回复 ack 自锁

### 2.1 调用链

1. `recvLoop`（`conn.go:205`）在**单个 goroutine** 内循环 `ReadMessage`，并**同步**调用 `handleFrame`。
2. 收到用户消息帧（`aibot_msg_callback`）时，`handleFrame`（`conn.go:251`）**同步**调用 `m.OnMessage(frame)` → `dispatcher.Dispatch` → 业务的 `OnText` 回调（`main.go:32`）。
3. `OnText` 内调用 `client.ReplyStream(...)` → `SendReply`（`queue.go:63`）阻塞在 `res := <-item.result`，等待企微返回 ack。
4. ack 帧**只能由 `recvLoop` 读出**并投递到 `pendingAcks`（`conn.go:261`）。但 `recvLoop` 此刻正卡在第 2 步的回调里，无法继续读取。

→ **`recvLoop` 在等 ack，而 ack 又必须由 `recvLoop` 自己读出 ⇒ 自锁。**

5 秒后 `processReplyQueue` 命中超时分支（`queue.go:118`），`SendReply` 返回 `reply ack timeout`，回调打印「流式回复失败」并 `return`（`main.go:42-44`）。

### 2.2 「unknown frame」与「empty body」的来源

- 回调 `return` 后，`recvLoop` 解锁，立即把**早已到达、积压在 TCP 缓冲中的 ack 帧**读出来。
- 但此时超时分支已删除 `pendingAcks[reqID]`（`queue.go:120`），ack 不再被识别为回执，落入 `default` 分支 → `Received unknown frame`（`conn.go:278`）。
- 该 ack 帧 `body` 为空，被转交 `OnMessage` → `Dispatch` 时命中 `len(frame.Body) == 0` → `Received invalid message format: empty body`（`dispatch.go:62`）。

这两条 WARN 是**死锁的后果**，不是独立问题。

### 2.3 为什么企微端停在「正在思考中..」

- 第一条 `ReplyStream("正在思考中...")` 的 `WriteJSON` **发送成功**（`Reply message sent` 已打印），企微收到并渲染了这条中间内容。
- 但 `SendReply` 阻塞 5 秒后返回 error，回调 `return`，**第二条带 `WithFinish(true)` 的最终内容从未发送**（`main.go:47`）。
- 企微端因此永远停留在中间态「正在思考中..」，等不到 finish 帧。

---

## 三、设计意图 vs 实现的偏差

- 设计文档（`docs/plans/2026-06-23-...:186/239`）预期 `recvLoop` 收到 ack 后通知 replyQueue，回复在独立的 per-req_id consumer goroutine 中串行等待——这本身没问题。
- **缺口在于：业务回调（`OnMessage`/`Dispatch`/`OnText`）是在 `recvLoop` 的 goroutine 内同步执行的**（`conn.go:251`、`client.go:40`）。一旦回调内部发起需要 ack 的同步回复，就会阻塞 `recvLoop` 这条唯一的读链路，导致 ack 永远读不到。
- 也就是说：只要「在消息回调里同步调用 `ReplyStream`/`Reply` 等待 ack」这一最自然的用法，就必然触发死锁。

---

## 四、待决策的修复方向（尚未实施）

> 以下为候选方案，需在后续会话中评估取舍后再动手。

1. **异步分发（最小改动）**：在 `conn.go:251` 将 `m.OnMessage(frame)` 放入独立 goroutine。
   - 优点：改动小，直接解除自锁。
   - 代价：同一会话多条消息处理顺序不再保证；若业务依赖顺序需额外串行化（如 per-chatid 串行队列）。

2. **回调专用分发 goroutine + 有序队列**：`recvLoop` 只负责读帧并按类型投递到 channel，回调由单独的消费 goroutine 处理。
   - 优点：解锁的同时保留顺序语义。
   - 代价：改动较大，需设计回调队列与背压策略。

3. **维持现状 + 文档约束**：要求业务回调内不得同步等待 ack（改用 fire-and-forget 或自行起 goroutine）。
   - 优点：零代码改动。
   - 代价：把陷阱转嫁给使用方，违背「最自然用法应可用」的预期，不推荐作为最终方案。

倾向：方案 1 或 2。需确认业务对「同一会话消息严格有序」的依赖强度后再定。

---

## 五、复现与验证要点（供后续修复时使用）

- **复现**：`examples/basic` 中 `OnText` 同步调用两次 `ReplyStream`（中间 + finish），在企微端发任意文本即可。
- **修复验证标准**：
  - [ ] `Reply ack timeout` 不再出现；`Reply ack received` 正常打印。
  - [ ] `Received unknown frame` / `empty body` WARN 消失。
  - [ ] 企微端能收到「正在思考中..」之后的最终内容（finish 帧下发）。
  - [ ] 若选方案 1，需补充对「同会话消息顺序」的回归验证。
  - [ ] `go build ./...` 与 `go test ./...` 通过。

---

## 六、关键代码位置索引

| 环节 | 位置 |
|---|---|
| `recvLoop` 同步调用 `handleFrame` | `internal/ws/conn.go:205-219` |
| 回调在 recvLoop 内同步触发 | `internal/ws/conn.go:251` |
| ack 投递到 pendingAcks | `internal/ws/conn.go:260-270` |
| ack 超时分支（删除 pendingAcks） | `internal/ws/queue.go:118-125` |
| `SendReply` 阻塞等待 result | `internal/ws/queue.go:63-64` |
| empty body WARN | `internal/dispatch/dispatch.go:61-63` |
| 业务回调同步调用 ReplyStream | `examples/basic/main.go:41-51` |
| OnMessage 绑定 Dispatch | `client.go:40` |
