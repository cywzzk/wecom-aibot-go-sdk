# 企业微信 AI Bot Go SDK 重构设计

> **For Claude:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** 将 Python 版企业微信 AI Bot SDK 重构为 Go 版本，保持功能对等，使用 Go 惯用法。

**Architecture:** 单包对外暴露 `Client` + `internal/` 内部包分层。使用 gorilla/websocket 做长连接，强类型 struct 映射协议，类型化 Handler 注册模式处理消息/事件分发。

**Tech Stack:** Go 1.22+, gorilla/websocket, encoding/json, crypto/aes, context, sync, net/http

**源项目:** `/data/home/yongweichen/code/yongweichen/wecomTeam/wecom-aibot-python-sdk`

---

## 一、设计决策汇总

| 决策项 | 选择 | 理由 |
|---|---|---|
| API 风格 | 回调接口 (Handler 注册模式) | 类型安全，IDE 友好，Go 惯用法 |
| 包结构 | 单包 + internal | 对外简洁，内部可重构 |
| 模块名 | `github.com/cywzzk/wecom-aibot-go-sdk` | 与仓库名一致 |
| WebSocket 库 | `gorilla/websocket` | 最成熟稳定，Go 社区首选 |
| 消息类型 | 强类型 struct | 编译期类型安全 |
| Go 版本 | 1.22+ | 当前稳定版，泛型可用 |
| 实施策略 | 分期实施 | 工程宪法分期原则 |

---

## 二、包结构

```
github.com/cywzzk/wecom-aibot-go-sdk/
├── client.go              # Client struct - 主要公开 API
├── client_test.go
├── options.go             # ClientOptions 配置
├── go.mod
├── go.sum
├── README.md
├── examples/
│   └── basic/
│       └── main.go
├── internal/
│   ├── ws/
│   │   ├── conn.go        # WebSocket 生命周期 (connect/disconnect/reconnect/heartbeat)
│   │   ├── conn_test.go
│   │   ├── frame.go       # Frame 编解码 + 串行回复队列
│   │   └── frame_test.go
│   ├── dispatch/
│   │   ├── dispatch.go    # 消息/事件分发逻辑
│   │   └── dispatch_test.go
│   ├── api/
│   │   ├── http.go        # HTTP 客户端 (文件下载)
│   │   └── http_test.go
│   ├── crypto/
│   │   ├── aes.go         # AES-256-CBC 解密
│   │   └── aes_test.go
│   ├── types/
│   │   ├── frame.go       # WsFrame, WsFrameHeaders
│   │   ├── message.go     # 消息 payload struct (text/image/voice/file/mixed)
│   │   ├── event.go       # 事件 payload struct (enter_chat/template_card/feedback)
│   │   ├── template.go    # 模板卡片类型定义
│   │   └── reply.go       # 回复/响应 struct
│   └── logger/
│       ├── logger.go      # Logger 接口 + 默认实现
│       └── logger_test.go
├── docs/
│   └── plans/
│       └── 2026-06-23-wecom-aibot-go-sdk-design.md  # 本文档
└── LICENSE
```

---

## 三、Client 公开 API

### 3.1 生命周期

```go
type Client struct { /* unexported fields */ }

func NewClient(opts ClientOptions) *Client
func (c *Client) Connect(ctx context.Context) error  // 建立 WebSocket 连接 + 认证
func (c *Client) Close() error                        // 主动断开 (停止重连)
func (c *Client) Run(ctx context.Context) error       // Connect + 阻塞直到 ctx 取消
func (c *Client) IsConnected() bool
```

### 3.2 消息处理（类型化 Handler 注册）

```go
// 具体消息类型
func (c *Client) OnText(fn func(frame *Frame, msg *MsgText))
func (c *Client) OnImage(fn func(frame *Frame, msg *MsgImage))
func (c *Client) OnVoice(fn func(frame *Frame, msg *MsgVoice))
func (c *Client) OnFile(fn func(frame *Frame, msg *MsgFile))
func (c *Client) OnMixed(fn func(frame *Frame, msg *MsgMixed))

// 通配（不区分类型）
func (c *Client) OnMessage(fn func(frame *Frame, raw []byte))
```

### 3.3 事件处理

```go
func (c *Client) OnEnterChat(fn func(frame *Frame, evt *EventEnterChat))
func (c *Client) OnTemplateCardEvent(fn func(frame *Frame, evt *EventTemplateCard))
func (c *Client) OnFeedbackEvent(fn func(frame *Frame, evt *EventFeedback))
func (c *Client) OnEvent(fn func(frame *Frame, raw []byte)) // catch-all
```

### 3.4 连接生命周期事件

```go
func (c *Client) OnConnected(fn func())
func (c *Client) OnAuthenticated(fn func())
func (c *Client) OnDisconnected(fn func(reason string))
func (c *Client) OnReconnecting(fn func(attempt int))
func (c *Client) OnError(fn func(err error))
```

### 3.5 回复方法

```go
func (c *Client) Reply(frame *Frame, body ReplyBody) error
func (c *Client) ReplyStream(frame *Frame, streamID, content string, opts ...StreamOption) error
func (c *Client) ReplyWelcome(frame *Frame, body ReplyBody) error
func (c *Client) ReplyTemplateCard(frame *Frame, card TemplateCard, feedback *Feedback) error
func (c *Client) ReplyStreamWithCard(frame *Frame, card *StreamCardParams, content string, opts ...StreamOption) error
func (c *Client) UpdateTemplateCard(frame *Frame, card TemplateCard, userIds []string) error
func (c *Client) SendMessage(chatID string, body ReplyBody) error
func (c *Client) DownloadFile(url, aesKey string) ([]byte, string, error)
```

### 3.6 配置

```go
type ClientOptions struct {
    BotID               string        // 必填 - 企业微信后台 Bot ID
    Secret              string        // 必填 - 企业微信后台 Bot Secret
    ReconnectInterval   time.Duration // 基础重连延迟 (默认 1s, 指数退避)
    MaxReconnectAttempts int          // 最大重连次数 (默认 10, -1 无限)
    HeartbeatInterval   time.Duration // 心跳间隔 (默认 30s)
    RequestTimeout      time.Duration // HTTP 请求超时 (默认 10s)
    WsURL               string        // 自定义 WebSocket URL (默认 wss://openws.work.weixin.qq.com)
    Logger              Logger        // 自定义 Logger (默认 DefaultLogger)
}
```

### 3.7 使用示例

```go
func main() {
    client := wecomaibot.NewClient(wecomaibot.ClientOptions{
        BotID:  os.Getenv("WECHAT_BOT_ID"),
        Secret: os.Getenv("WECHAT_BOT_SECRET"),
    })

    client.OnText(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgText) {
        fmt.Printf("[%s] %s: %s\n", msg.ChatID, msg.From.Name, msg.Content)
        client.Reply(frame, wecomaibot.ReplyBody{
            Content: "收到: " + msg.Content,
        })
    })

    ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
    defer cancel()
    if err := client.Run(ctx); err != nil {
        log.Fatal(err)
    }
}
```

---

## 四、并发模型

### 4.1 Goroutine 拓扑

```
main goroutine (Connect / Run)
  │
  ├─► recvLoop goroutine     — 持续读 WebSocket 帧
  │     │
  │     ├─► 认证帧           — 直接处理，通知 Connect 完成
  │     ├─► pong 帧          — 更新心跳计数器
  │     ├─► ack 帧           — 通知 replyQueue 完成
  │     └─► 消息/事件帧       — 交给 dispatch 分发
  │
  ├─► heartbeatLoop goroutine — 定时 ping (30s)
  │     │  2 次 pong 丢失 → 关闭 ws → 触发重连
  │     └─► ctx.Done() → 退出
  │
  ├─► reconnectLoop (按需创建) — 指数退避重连
  │     1s → 2s → 4s → 8s → 16s → 30s (cap)
  │     手动 Close 时跳过
  │
  └─► dispatch goroutine — 按消息类型路由到注册的 handler
```

### 4.2 同步机制映射

| 场景 | Python (asyncio) | Go |
|---|---|---|
| Connect 等待认证 | `await authenticate()` | `sync.WaitGroup` / channel |
| 重连等待 | `asyncio.sleep(backoff)` | `time.After()` + `select` |
| 串行回复队列 | `asyncio.Future` + timeout | `chan struct{}` + `context.WithTimeout` |
| 并发安全 | 单线程协程 | `sync.Mutex` |
| 优雅退出 | `asyncio.Event().set()` | `context.Context` + `sync.WaitGroup` |

### 4.3 串行回复队列

企业微信要求同 `req_id` 的回复必须串行发送。

```go
type replyQueue struct {
    mu     sync.Mutex
    queues map[string]chan *queuedReply
}

type queuedReply struct {
    frame *Frame
    done  chan error
}
```

流程:

```
Reply(req_id="abc")
  │
  ▼
queue["abc"] ← {frame, doneCh}        // 入队
  │
  ▼
consumer goroutine (per req_id)
  │
  ├─ ws.WriteJSON(frame)               // 发送
  ├─ select {
  │    case ←doneCh: return nil        // ack 到达
  │    case ←timeout: return err       // 5s 超时
  │  }
  │
  ▼
recvLoop 收到 ack → doneCh ← struct{}  // 通知
```

---

## 五、数据流

```
企业微信服务端
  │  wss://openws.work.weixin.qq.com
  ▼
connManager (gorilla/websocket.Dial + gorilla/websocket.Conn)
  │  JSON frame {cmd, headers, body}
  ▼
recvLoop goroutine
  ├── cmd=="aibot_msg_callback"   → dispatch → OnText/OnImage/...
  ├── cmd=="aibot_event_callback" → dispatch → OnEnterChat/...
  ├── cmd=="ack"                  → replyQueue.doneCh
  └── cmd=="pong"                 → heartbeat reset
```

### WebSocket 协议帧结构 (JSON)

```json
{
  "cmd": "aibot_msg_callback",
  "headers": {
    "req_id": "xxx",
    "chat_id": "xxx",
    "msg_id": "xxx"
  },
  "body": {
    "msg_type": "text",
    "content": "..."
  }
}
```

### 出站命令

| cmd | 用途 |
|---|---|
| `aibot_subscribe` | 认证 (bot_id + secret) |
| `ping` | 心跳 |
| `aibot_respond_msg` | 回复消息 |
| `aibot_respond_welcome_msg` | 回复欢迎语 |
| `aibot_respond_update_msg` | 更新模板卡片 |
| `aibot_send_msg` | 主动推送 |

---

## 六、强类型定义

### 6.1 帧结构

```go
type Frame struct {
    Cmd     string          `json:"cmd"`
    Headers WsFrameHeaders  `json:"headers"`
    Body    json.RawMessage `json:"body"`
}

type WsFrameHeaders struct {
    ReqID  string `json:"req_id,omitempty"`
    ChatID string `json:"chat_id,omitempty"`
    MsgID  string `json:"msg_id,omitempty"`
}
```

### 6.2 消息类型

```go
type MsgType string

const (
    MsgTypeText  MsgType = "text"
    MsgTypeImage MsgType = "image"
    MsgTypeVoice MsgType = "voice"
    MsgTypeFile  MsgType = "file"
    MsgTypeMixed MsgType = "mixed"
)

type MsgText struct {
    Content string `json:"content"`
}

type MsgImage struct {
    URL string `json:"url"`
}

type MsgVoice struct {
    Content string `json:"content"` // ASR 转文字结果
}

type MsgFile struct {
    URL string `json:"url"`
}

type MsgMixed struct {
    MsgItem []MixedItem `json:"msg_item"`
}

type MixedItem struct {
    MsgType MsgType `json:"msg_type"`
    Content string  `json:"content,omitempty"`
    URL     string  `json:"url,omitempty"`
}
```

### 6.3 事件类型

```go
type EventType string

const (
    EventEnterChat       EventType = "enter_chat"
    EventTemplateCard    EventType = "template_card_event"
    EventFeedback        EventType = "feedback_event"
)

type EventEnterChat struct {
    ChatID string `json:"chat_id"`
}

type EventTemplateCard struct {
    CardType TemplateCardType `json:"card_type"`
    EventKey string           `json:"event_key"`
    TaskID   string           `json:"task_id"`
}

type EventFeedback struct {
    MsgID  string `json:"msg_id"`
    Rating int    `json:"rating"`
}
```

### 6.4 模板卡片类型

```go
type TemplateCardType string

const (
    CardTextNotice         TemplateCardType = "text_notice"
    CardNewsNotice         TemplateCardType = "news_notice"
    CardButtonInteraction  TemplateCardType = "button_interaction"
    CardVoteInteraction    TemplateCardType = "vote_interaction"
    CardMultipleInteraction TemplateCardType = "multiple_interaction"
)
```

### 6.5 回复体

```go
type ReplyBody struct {
    Content string `json:"content,omitempty"`
    // 扩展字段按需添加
}
```

---

## 七、分期实施计划

### Phase 1: 基础链路 (最小可用)

**触发信号:** 单一场景，边界清晰 — 文本消息问答。

| 模块 | 文件 | 内容 | 约代码量 |
|---|---|---|---|
| types | `internal/types/frame.go`, `message.go` | Frame + FrameHeaders + MsgText | ~150 行 |
| ws | `internal/ws/conn.go` | 连接/认证/心跳/重连 | ~350 行 |
| dispatch | `internal/dispatch/dispatch.go` | 消息类型路由 + handler 注册 | ~100 行 |
| logger | `internal/logger/logger.go` | Logger 接口 + DefaultLogger | ~50 行 |
| client | `client.go` | NewClient/Connect/OnText/Reply/Run | ~150 行 |
| options | `options.go` | ClientOptions | ~30 行 |
| go.mod | `go.mod` | 模块定义 + gorilla/websocket | - |
| example | `examples/basic/main.go` | 基础文本问答示例 | ~50 行 |

**验证标准:** `examples/basic/main.go` 可连接机器人、接收文本消息、回复文本。

### Phase 2: 完整消息能力

**触发信号:** 使用方增多，多消息类型需求。

| 模块 | 文件 | 内容 | 约代码量 |
|---|---|---|---|
| types | `internal/types/message.go`, `event.go`, `reply.go` | 全部消息类型 + 事件 + 回复 struct | ~200 行 |
| api | `internal/api/http.go` | HTTP 文件下载 + Content-Disposition | ~80 行 |
| crypto | `internal/crypto/aes.go` | AES-256-CBC 文件解密 | ~60 行 |
| client | `client.go` | OnImage/Voice/File/Mixed + 事件 handler + ReplyStream + DownloadFile | ~150 行 |

**验证标准:** 五种消息类型全覆盖，流式回复跑通。

### Phase 3: 高级特性

**触发信号:** 模板卡片需求、主动推送、稳定性。

| 模块 | 文件 | 内容 | 约代码量 |
|---|---|---|---|
| types | `internal/types/template.go` | 4 种模板卡片 struct | ~200 行 |
| client | `client.go` | ReplyWelcome/ReplyTemplateCard/ReplyStreamWithCard/UpdateTemplateCard/SendMessage | ~100 行 |
| ws | `internal/ws/frame.go` | 串行回复队列 | ~100 行 |
| examples | `examples/basic/main.go` | 完整示例覆盖 | ~200 行 |

---

## 八、测试策略

- **单元测试:** 每个 internal 包独立测试 (mock WebSocket/HTTP)
- **集成测试:** Client 完整链路测试 (需要真实或 mock 服务器)
- **示例测试:** `examples/basic/main.go` 作为可运行验证

Python SDK 当前无自动化测试，Go 版应补上单元测试 (table-driven tests)。

---

## 九、依赖

| 包 | 用途 |
|---|---|
| `github.com/gorilla/websocket` | WebSocket 客户端 |
| `crypto/aes` (标准库) | AES 解密 |
| `crypto/cipher` (标准库) | CBC 模式 |
| `net/http` (标准库) | HTTP 文件下载 |
| `encoding/json` (标准库) | 帧编解码 |
| `context` (标准库) | 超时控制、优雅退出 |
| `sync` (标准库) | 并发安全 |
| `log/slog` (标准库, Go 1.21+) | 结构化日志 |

唯一外部依赖: `gorilla/websocket`。其余全部用标准库。
