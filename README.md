# wecom-aibot-go-sdk (Go)

企业微信智能机器人 Go SDK —— 基于 WebSocket 长连接通道，提供消息收发、流式回复、模板卡片、事件回调、文件下载解密等核心能力。

> 本项目是 [wecom-aibot-python-sdk](https://github.com/cywzzk/wecom-aibot-go-sdk)（Python 版）的 Go 等价实现。

## 与 Python 版对比

两个 SDK 在功能覆盖上基本一致，差异主要来自语言特性：

| 维度 | Go SDK | Python SDK |
| --- | --- | --- |
| WebSocket 库 | `gorilla/websocket` | `websockets` |
| HTTP 库 | `net/http`（标准库） | `aiohttp` |
| AES 解密 | `crypto/aes`（标准库） | `cryptography` |
| 异步模型 | goroutine + channel | asyncio + async/await |
| 事件系统 | 类型化回调注册 `client.OnText(func(...))` | EventEmitter `@ws.on('message.text')` |
| 回复体 | 类型安全的 `ReplyBody` 结构体 | `Dict[str, Any]` |
| 流式选项 | 函数式选项 `WithFinish(true)` | 关键字参数 `finish=True` |
| 启动方式 | `client.Run(ctx)` — 传入 `context.Context` 控制生命周期 | `ws_client.run()` 或 `await ws_client.connect()` |
| 消息解析 | 反序列化为类型化结构体（`MsgText`, `MsgImage`） | 保持为 `Dict[str, Any]` |
| 外部依赖 | 1 个（`gorilla/websocket`） | 5 个（websockets, aiohttp, pyee, cryptography, certifi） |

**功能覆盖完全相同：** 消息收发、流式回复、模板卡片、欢迎语、主动推送、文件下载解密、心跳保活、指数退避重连、串行回复队列——两份 SDK 的能力矩阵一致。

## 特性

- **WebSocket 长连接** — 基于 `wss://openws.work.weixin.qq.com` 内置默认地址，开箱即用
- **自动认证** — 连接建立后自动发送认证帧（bot_id + secret）
- **心跳保活** — 自动维护心跳，连续未收到 ack 时自动判定连接异常
- **断线重连** — 指数退避重连策略（1s → 2s → 4s → ... → 30s 上限），支持自定义最大重连次数
- **类型化消息分发** — 自动反序列化为类型安全的结构体并按类型分发（OnText / OnImage / OnVoice / OnFile / OnVideo / OnMixed）
- **流式回复** — 内置流式回复方法，支持 Markdown 和图文混排，使用函数式选项控制行为
- **模板卡片** — 支持回复模板卡片消息、流式+卡片组合回复、更新卡片
- **主动推送** — 支持向指定会话主动发送 Markdown 或模板卡片消息，无需依赖回调帧
- **临时素材上传** — 分片上传 image/voice/video/file 临时素材，自动 init/chunk/finish 返回 media_id
- **事件回调** — 支持进入会话、模板卡片按钮点击、用户反馈等事件
- **串行回复队列** — 同一 req_id 的回复消息串行发送，自动等待回执
- **文件下载解密** — 内置 AES-256-CBC 文件解密，每个图片/文件消息自带独立的 aeskey
- **可插拔日志** — 支持自定义 Logger，内置带时间戳的 DefaultLogger
- **极简依赖** — 仅依赖 `gorilla/websocket`，其余能力均使用 Go 标准库

## 安装

```bash
go get github.com/cywzzk/wecom-aibot-go-sdk
```

**要求：**
- Go >= 1.22

## 快速开始

```go
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	wecomaibot "github.com/cywzzk/wecom-aibot-go-sdk"
)

func main() {
	// 1. 创建客户端实例
	client := wecomaibot.NewClient(wecomaibot.ClientOptions{
		BotID:  os.Getenv("WECHAT_BOT_ID"),
		Secret: os.Getenv("WECHAT_BOT_SECRET"),
	})

	// 2. 监听认证成功
	client.OnAuthenticated(func() { log.Println("认证成功") })

	// 3. 监听文本消息并进行流式回复
	client.OnText(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgText) {
		streamID := wecomaibot.NewStreamID()
		client.ReplyStream(frame, streamID, "正在思考中...")
		time.Sleep(time.Second)
		client.ReplyStream(frame, streamID, "你好！你说的是: \""+msg.Content+"\"",
			wecomaibot.WithFinish(true))
	})

	// 4. 监听进入会话事件（发送欢迎语）
	client.OnEnterChat(func(frame *wecomaibot.Frame, evt *wecomaibot.EventEnterChat) {
		client.ReplyWelcome(frame, wecomaibot.ReplyBody{
			Content: "您好！我是智能助手，有什么可以帮您的吗？",
		})
	})

	// 5. 启动（阻塞直到收到中断信号）
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	log.Println("启动机器人...")
	if err := client.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("运行失败: %v", err)
	}
}
```

## API 文档

### `NewClient`

```go
client := wecomaibot.NewClient(wecomaibot.ClientOptions{
    BotID:               "your-bot-id",
    Secret:              "your-bot-secret",
    ReconnectInterval:   1 * time.Second,   // 可选：重连基础延迟（默认 1s）
    MaxReconnectAttempts: 10,               // 可选：最大重连次数（默认 10，-1 无限）
    HeartbeatInterval:   30 * time.Second,  // 可选：心跳间隔（默认 30s）
    RequestTimeout:      10 * time.Second,  // 可选：HTTP 请求超时（默认 10s）
    WsURL:               "",                // 可选：自定义 WebSocket 地址
    Logger:              myLogger,          // 可选：自定义日志实现
})
```

### Client 方法

#### 连接管理

| 方法 | 说明 |
| --- | --- |
| `Run(ctx context.Context) error` | 建立连接并阻塞直到 ctx 取消 |
| `Connect(ctx context.Context) error` | 仅建立连接，不阻塞 |
| `Close() error` | 主动断开连接 |
| `IsConnected() bool` | 返回当前连接状态 |

#### 消息处理器注册

```go
// 类型化处理器
client.OnText(func(frame *Frame, msg *MsgText))
client.OnImage(func(frame *Frame, msg *MsgImage))
client.OnVoice(func(frame *Frame, msg *MsgVoice))
client.OnFile(func(frame *Frame, msg *MsgFile))
client.OnVideo(func(frame *Frame, msg *MsgVideo))
client.OnMixed(func(frame *Frame, msg *MsgMixed))

// 通配处理器（原始字节）
client.OnMessage(func(frame *Frame, raw []byte))
```

> 所有回调的 `frame.Meta`（`*CallbackMeta`，可能为 nil）携带 body 顶层元信息：
> `MsgID`（排重用）、`AiBotID`、`ChatID`（仅群聊）、`ChatType`（single/group）、`CreateTime`。

#### 事件处理器注册

```go
client.OnEnterChat(func(frame *Frame, evt *EventEnterChat))
client.OnTemplateCardEvent(func(frame *Frame, evt *EventTemplateCard))
client.OnFeedbackEvent(func(frame *Frame, evt *EventFeedback))
client.OnDisconnectedEvent(func(frame *Frame, evt *EventDisconnected))

// 通配处理器（原始字节）
client.OnEvent(func(frame *Frame, raw []byte))
```

> 收到 `disconnected_event` 表示本连接已被新连接顶替，SDK 会自动抑制重连（避免与新连接互踢）。

#### 连接生命周期回调

```go
client.OnConnected(func())
client.OnAuthenticated(func())
client.OnDisconnected(func(reason string))
client.OnReconnecting(func(attempt int))
client.OnError(func(err error))
```

#### 回复 / 发送 / 下载

| 方法 | 说明 |
| --- | --- |
| `Reply(frame, body ReplyBody) error` | 回复消息（通用方法） |
| `ReplyStream(frame, streamID, content string, opts ...StreamOption) error` | 流式文本回复（支持 Markdown） |
| `ReplyWelcome(frame, body ReplyBody) error` | 发送欢迎语（需在 enter_chat 后 5s 内调用） |
| `ReplyTemplateCard(frame, card TemplateCard, feedback *Feedback) error` | 回复模板卡片消息 |
| `ReplyStreamWithCard(frame, streamID, content string, opts ...StreamOption) error` | 流式消息 + 模板卡片组合回复 |
| `UpdateTemplateCard(frame, card TemplateCard, userIds []string) error` | 更新模板卡片（需在 template_card_event 后 5s 内调用） |
| `SendMessage(chatID string, body map[string]any) error` | 主动发送消息（兼容模式，不指定 chat_type） |
| `SendMessageTo(chatID string, chatType ChatType, body map[string]any) error` | 主动发送消息并指定会话类型（单聊/群聊） |
| `UploadMedia(mediaType MediaType, filename string, data []byte) (string, error)` | 分片上传临时素材，返回 media_id（自动 init/chunk/finish） |
| `DownloadFile(url, aesKey string) ([]byte, string, error)` | 下载文件并使用 AES 密钥解密 |

### `ReplyBody` 结构体

```go
type ReplyBody struct {
    MsgType string          // "text"（默认）或 "markdown"
    Content string          // 消息内容
    Raw     json.RawMessage // 透传原始 JSON（设置时忽略 MsgType 和 Content）
}
```

### 流式选项函数

```go
// 标记流式消息结束
wecomaibot.WithFinish(true)

// 附带图文混排内容（finish 时有效）
items := []wecomaibot.MixedItem{...}
wecomaibot.WithMsgItem(items...)

// 设置反馈标识（首次回复时设置，用户反馈会触发 feedback_event 回调）
wecomaibot.WithFeedback(&wecomaibot.Feedback{ID: "FEEDBACKID"})

// 设置模板卡片（ReplyStreamWithCard 使用）
wecomaibot.WithTemplateCard(&card)
```

### `ReplyStreamWithCard` 详细说明

```go
func (c *Client) ReplyStreamWithCard(frame *Frame, streamID, content string, opts ...StreamOption) error
```

所有可选行为通过 `StreamOption` 函数控制：

- `WithFinish(true)` — 标记流式结束
- `WithMsgItem(items...)` — 附带图文混排内容
- `WithFeedback(&Feedback{ID: "..."})` — 设置流式反馈标识
- `WithTemplateCard(&card)` — 设置模板卡片内容（同一消息只能回复一次）

### `SendMessage` 详细说明

主动向指定会话推送消息，无需依赖收到的回调帧。

```go
// 发送 Markdown 消息
client.SendMessage("userid_or_chatid", map[string]any{
    "msgtype": "markdown",
    "markdown": map[string]any{
        "content": "这是一条**主动推送**的消息",
    },
})

// 发送模板卡片消息
client.SendMessage("userid_or_chatid", map[string]any{
    "msgtype": "template_card",
    "template_card": map[string]any{
        "card_type": "text_notice",
        "main_title": map[string]any{"title": "通知"},
    },
})

// 指定会话类型（单聊填 userid，群聊填 chatid）
client.SendMessageTo("userid", wecomaibot.ChatTypeSingle, map[string]any{
    "msgtype":  "markdown",
    "markdown": map[string]any{"content": "单聊消息"},
})
```

### `UploadMedia` 使用示例

分片上传临时素材，返回的 `media_id` 有效期 3 天，可用于主动推送 image/voice/video/file 消息。
内部自动完成 init/chunk/finish 三步串联。

```go
data, _ := os.ReadFile("report.pdf")
mediaID, err := client.UploadMedia(wecomaibot.MediaTypeFile, "report.pdf", data)
if err != nil {
    log.Printf("上传失败: %v", err)
    return
}
// 用 media_id 主动推送文件消息
client.SendMessageTo("userid", wecomaibot.ChatTypeSingle, map[string]any{
    "msgtype": "file",
    "file":    map[string]any{"media_id": mediaID},
})
```

素材类型与大小限制：`MediaTypeImage`（png/jpg/jpeg/gif，≤10MB）、`MediaTypeVoice`（amr，≤2MB）、
`MediaTypeVideo`（mp4，≤10MB）、`MediaTypeFile`（≤20MB）。分片数上限 100，上传频率 30 次/分、1000 次/时。

### `DownloadFile` 使用示例

```go
// aesKey 取自消息体中的 image.aeskey 或 file.aeskey
client.OnImage(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgImage) {
    data, filename, err := client.DownloadFile(msg.URL, msg.AesKey)
    if err != nil {
        log.Printf("下载失败: %v", err)
        return
    }
    log.Printf("文件名: %s, 大小: %d bytes", filename, len(data))
})
```

## 配置选项

| 参数 | 类型 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- | --- |
| `BotID` | `string` | 是 | — | 机器人 ID（企业微信后台获取） |
| `Secret` | `string` | 是 | — | 机器人 Secret（企业微信后台获取） |
| `ReconnectInterval` | `time.Duration` | 否 | `1s` | 重连基础延迟，实际延迟按指数退避递增，上限 30s |
| `MaxReconnectAttempts` | `int` | 否 | `10` | 最大重连次数（`-1` 表示无限重连） |
| `HeartbeatInterval` | `time.Duration` | 否 | `30s` | 心跳间隔 |
| `RequestTimeout` | `time.Duration` | 否 | `10s` | HTTP 请求超时时间 |
| `WsURL` | `string` | 否 | `wss://openws.work.weixin.qq.com` | 自定义 WebSocket 连接地址 |
| `Logger` | `Logger` | 否 | `DefaultLogger` | 自定义日志实例 |

## 消息类型常量

```go
wecomaibot.MsgTypeText   // "text"
wecomaibot.MsgTypeImage  // "image"
wecomaibot.MsgTypeVoice  // "voice"
wecomaibot.MsgTypeFile   // "file"
wecomaibot.MsgTypeVideo  // "video"
wecomaibot.MsgTypeMixed  // "mixed"
```

## 事件类型常量

```go
wecomaibot.EventTypeEnterChat     // "enter_chat"
wecomaibot.EventTypeTemplateCard  // "template_card_event"
wecomaibot.EventTypeFeedback      // "feedback_event"
wecomaibot.EventTypeDisconnected  // "disconnected_event"
```

## 模板卡片类型常量

```go
wecomaibot.CardTextNotice          // "text_notice"
wecomaibot.CardNewsNotice          // "news_notice"
wecomaibot.CardButtonInteraction   // "button_interaction"
wecomaibot.CardVoteInteraction     // "vote_interaction"
wecomaibot.CardMultipleInteraction // "multiple_interaction"
```

## 自定义日志

实现 `Logger` 接口即可自定义日志输出：

```go
type Logger interface {
    Debug(msg string, args ...any)
    Info(msg string, args ...any)
    Warn(msg string, args ...any)
    Error(msg string, args ...any)
}
```

```go
type MyLogger struct {
    log.Logger
}

func (l *MyLogger) Debug(msg string, args ...any) {} // 不输出 debug
func (l *MyLogger) Info(msg string, args ...any)  { l.Printf("[INFO] "+msg, args...) }
func (l *MyLogger) Warn(msg string, args ...any)  { l.Printf("[WARN] "+msg, args...) }
func (l *MyLogger) Error(msg string, args ...any) { l.Printf("[ERROR] "+msg, args...) }
```

## 项目结构

```
wecom-aibot-go-sdk/
├── client.go            # Client 结构体，处理器注册，生命周期管理
├── options.go           # ClientOptions 配置结构体
├── reply.go             # 回复/发送/下载方法，StreamOption 函数
├── types.go             # 类型别名重导出，链接 internal 与公共 API
├── internal/
│   ├── types/           # Frame, Message, Event, Reply, Template 等类型定义
│   ├── ws/              # WebSocket 连接管理器、串行回复队列
│   ├── dispatch/        # 消息/事件解析与分发器
│   ├── api/             # HTTP 文件下载客户端
│   ├── crypto/          # AES-256-CBC 文件解密
│   └── logger/          # Logger 接口 + DefaultLogger 实现
├── examples/
│   └── basic/main.go    # 完整使用示例
└── docs/
    └── plans/           # 设计文档
```

## License

MIT
