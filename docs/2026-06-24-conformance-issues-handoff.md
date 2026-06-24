# 企业微信智能机器人长连接 SDK — 文档符合性问题清单与修复交接文档

> 创建日期：2026-06-24
> 用途：在新会话中继承上下文，逐项修复 SDK 与官方文档的不一致问题
> 官方文档：https://developer.work.weixin.qq.com/document/path/101463 （企业微信智能机器人长连接 / WebSocket API 模式）

---

## 一、背景资料

### 1.1 项目概述

本项目（`wecom-aibot-go-sdk`）是企业微信「智能机器人长连接（WebSocket）API 模式」的 Go SDK 实现。

- **模块名**：`github.com/cywzzk/wecom-aibot-go-sdk`
- **Go 版本**：1.22
- **唯一第三方依赖**：`github.com/gorilla/websocket v1.5.3`
- **设计参考**：对标官方 Python SDK / Node.js SDK

### 1.2 长连接协议要点（来自官方文档）

- **连接地址**：`wss://openws.work.weixin.qq.com`
- **凭证**：BotID + Secret（长连接专用，区别于回调地址模式的 Token/EncodingAESKey）
- **无需对消息整体加解密**（区别于 webhook 模式），但多媒体资源（image/file/video）通过每个 URL 独立的 `aeskey` 进行 **AES-256-CBC + PKCS#7** 解密，IV 取 aeskey 解码后前 16 字节
- **通用帧结构**：`{cmd, headers:{req_id}, body, errcode, errmsg}`
- **同一机器人同一时间只能保持一个有效长连接**，新连接会踢掉旧连接并向旧连接推送 `disconnected_event`

### 1.3 关键命令（cmd）一览

| 方向 | cmd | 说明 |
|---|---|---|
| 开发者→企微 | `aibot_subscribe` | 订阅认证（bot_id + secret） |
| 开发者→企微 | `ping` | 心跳（建议 30s） |
| 开发者→企微 | `aibot_respond_msg` | 回复消息（含流式 stream） |
| 开发者→企微 | `aibot_respond_welcome_msg` | 回复欢迎语（enter_chat 后 5s 内） |
| 开发者→企微 | `aibot_respond_update_msg` | 更新模板卡片（5s 内） |
| 开发者→企微 | `aibot_send_msg` | 主动推送消息 |
| 开发者→企微 | `aibot_upload_media_init/chunk/finish` | 分片上传临时素材 |
| 企微→开发者 | `aibot_msg_callback` | 消息推送回调 |
| 企微→开发者 | `aibot_event_callback` | 事件推送回调 |

### 1.4 当前项目文件结构（关键文件）

```
wecom-aibot-go-sdk/
├── client.go                   # Client 主入口、处理器注册、生命周期
├── reply.go                    # 回复/发送/下载方法、Feedback/StreamOption 定义
├── options.go                  # ClientOptions 配置
├── types.go                    # 内部类型 → 公开类型 别名重导出
├── internal/
│   ├── types/
│   │   ├── frame.go            # Frame、WsFrameHeaders、cmd 常量
│   │   ├── message.go          # 接收消息类型 MsgType + MsgText/Image/Voice/File/Mixed
│   │   ├── event.go            # 事件类型 EventType + EventEnterChat/TemplateCard/Feedback
│   │   ├── reply.go            # ReplyBody、BuildStreamBody、BuildStreamWithCardBody
│   │   └── template.go         # TemplateCard 类型
│   ├── ws/
│   │   ├── conn.go             # WebSocket 连接：认证、心跳、重连、收发循环
│   │   ├── frame.go            # GenerateReqID
│   │   └── queue.go            # 串行回复队列、回执等待
│   ├── dispatch/dispatch.go    # 帧解析 + 类型化分发（msgBody 在此定义）
│   ├── crypto/aes.go           # AES-256-CBC 解密
│   ├── api/http.go             # 文件下载 + Content-Disposition 解析
│   └── logger/logger.go        # Logger 接口 + DefaultLogger
└── examples/basic/main.go      # 使用示例
```

### 1.5 已确认「符合文档」的部分（无需修改，仅作参考）

| 文档要求 | 实现位置 |
|---|---|
| WSS 地址 `wss://openws.work.weixin.qq.com` | `internal/ws/conn.go:17` (`DefaultWsURL`) |
| 订阅 `aibot_subscribe` + bot_id/secret | `internal/ws/conn.go:193` (`sendAuth`) |
| 心跳 `ping`，默认 30s + 连续未 ack 判死 | `internal/ws/conn.go` (`heartbeatLoop`/`sendHeartbeat`) |
| 断线重连（指数退避 1s→30s） | `internal/ws/conn.go:380` (`scheduleReconnect`) |
| 回复 `aibot_respond_msg` / 流式 `stream` + finish | `reply.go:79` (`ReplyStream`) |
| 欢迎语 `aibot_respond_welcome_msg` | `reply.go:91` (`ReplyWelcome`) |
| 更新卡片 `aibot_respond_update_msg` | `reply.go:132` (`UpdateTemplateCard`) |
| 主动推送 `aibot_send_msg` | `reply.go:150` (`SendMessage`) |
| AES-256-CBC + PKCS#7 + IV=key[:16] | `internal/crypto/aes.go` (`DecryptFile`) |

---

## 二、待修复问题清单（共 7 项）

> 按优先级排序：🔴 高 / 🟡 中 / 🟢 低

---

### 问题 1 🔴 出方向 `feedback` 字段格式与文档不符

**严重级别**：高（功能可能直接不生效）

**文档要求**：长连接文档中所有出方向消息（markdown / stream / template_card）的 feedback 字段格式为：
```json
"feedback": { "id": "FEEDBACKID" }
```
即只有一个 `id` 字段（≤256 字节，utf-8），用户对该消息反馈时会触发 `feedback_event` 回调。

**当前实现**（`reply.go:13-17`）：
```go
type Feedback struct {
    MsgFeedbackType string `json:"msg_feedback_type"`
    FromUserID      string `json:"from_userid"`
}
```
这是旧 webhook 模式 / 入方向反馈的字段，与长连接出方向文档的 `{"id": "..."}` 不匹配。

**修复方向**：
- 将出方向 `Feedback` 结构体改为 `{ ID string `json:"id"` }`。
- 注意：入方向 `feedback_event` 回调（`EventFeedback`，`event.go:33-38`）有自己的字段（msg_id/rating），不要与出方向混淆。建议出方向单独定义类型（如 `FeedbackRef{ID string}`），避免语义混乱。
- 检查所有引用 `Feedback` 的位置：`reply.go` 中 `WithFeedback`、`marshalFeedback`、`cloneWithFeedback`、`ReplyTemplateCard`。

**涉及文件**：`reply.go`、`internal/types/reply.go`（BuildStreamBody 的 feedback 参数）

---

### 问题 2 🔴 回调 body 关键字段未类型化暴露（msgid / aibotid / chatid / chattype / create_time）

**严重级别**：高（群聊回复、消息排重均依赖这些字段）

**文档要求**：`aibot_msg_callback` 和 `aibot_event_callback` 的 **body** 中包含：
- `msgid`：本次回调唯一标志，用于排重
- `aibotid`：机器人 BotID
- `chatid`：会话 ID（仅群聊返回）
- `chattype`：`single`（单聊）/ `group`（群聊）
- `create_time`：事件时间戳（事件回调）
- `from.userid`：发送者

**当前实现问题**：
- `dispatch.go:38-46` 的 `msgBody` 只解析了 `msgtype` / `from` 和各消息载荷，**未解析 msgid/aibotid/chatid/chattype**。
- `WsFrameHeaders`（`frame.go`）里有 `chat_id`/`msg_id`，但文档里这些字段在 **body** 而非 headers，位置不符，实际取不到值。
- 结果：开发者回调里拿不到 chatid（无法判断群聊/区分会话）、拿不到 msgid（无法排重）。

**修复方向**：
- 在 `msgBody`（以及事件解析）中增加 `msgid`/`aibotid`/`chatid`/`chattype`/`create_time` 字段。
- 设计一个统一的 `CallbackMeta`（或扩展 Frame）把这些字段透传给所有 OnXxx 回调，使开发者能在 handler 中访问。
- 确认 `from.userid` 已正确解析（当前 `From` 已解析，OK）。

**涉及文件**：`internal/dispatch/dispatch.go`、`internal/types/frame.go`、`internal/types/message.go`、可能需调整 `client.go` 回调签名

---

### 问题 3 🟡 缺少 `video` 接收消息类型

**严重级别**：中（功能缺失）

**文档要求**（第 4.2 节）：接收消息支持 6 种 msgtype：text / image / mixed / voice / file / **video**。video 结构体含 `{url, aeskey}`，仅支持单聊。

**当前实现**（`message.go:6-12`）：只定义了 text/image/voice/file/mixed，**缺少 video**。`dispatch.go` 的 switch 也无 video 分支。

**修复方向**：
- 在 `message.go` 增加 `MsgTypeVideo MsgType = "video"` 和 `MsgVideo` 结构体（`URL`、`AesKey`，参考 `MsgFile`）。
- `dispatch.go` 的 `msgBody` 增加 `Video json.RawMessage`，switch 增加 video 分支。
- `dispatch.go` Handlers 增加 `OnVideo`，`client.go` 增加 `OnVideo` 注册方法，`types.go` 重导出 `MsgVideo`。

**涉及文件**：`internal/types/message.go`、`internal/dispatch/dispatch.go`、`client.go`、`types.go`

---

### 问题 4 🟡 缺少 `disconnected_event` 事件类型

**严重级别**：中（无法感知被踢下线）

**文档要求**（第 5.2 节）：事件类型支持 enter_chat / template_card_event / feedback_event / **disconnected_event**。当有新连接建立时，系统给旧连接推送 `disconnected_event` 并主动断开。

**当前实现**（`event.go:8-12`）：只定义了 enter_chat / template_card_event / feedback_event，**缺少 disconnected_event**。

**修复方向**：
- 在 `event.go` 增加 `EventTypeDisconnected EventType = "disconnected_event"`，并定义对应结构体（可只含 eventtype）。
- `dispatch.go` 的 `dispatchEvent` switch 增加分支。
- `client.go` 增加 `OnDisconnectedEvent` 注册方法。
- 业务价值：收到该事件意味着本连接已被新连接顶替，SDK 不应再触发重连（否则会与新连接互踢）。需在连接层判断：收到 disconnected_event 后标记为"被动下线"，跳过自动重连。

**涉及文件**：`internal/types/event.go`、`internal/dispatch/dispatch.go`、`client.go`、可能联动 `internal/ws/conn.go`（避免无限互踢重连）

---

### 问题 5 🟡 未实现分片上传临时素材

**严重级别**：中（主动推送 file/image/voice/video 依赖 media_id，当前链路不完整）

**文档要求**（第 9 节）：三步分片上传：
1. `aibot_upload_media_init`：body `{type, filename, total_size, total_chunks, md5?}` → 返回 `upload_id`
2. `aibot_upload_media_chunk`：body `{upload_id, chunk_index, base64_data}`（分片从 0 开始，可乱序，幂等）
3. `aibot_upload_media_finish`：body `{upload_id}` → 返回 `{type, media_id, created_at}`

约束：会话 30 分钟有效；分片 ≤100；图片≤10MB/语音≤2MB/视频≤10MB/文件≤20MB；上传频率 30 次/分、1000 次/时；media_id 有效期 3 天。文件格式：图片 png/jpg/jpeg/gif、语音 amr、视频 mp4。

**当前实现**：完全缺失（grep `upload_media` 无结果）。

**修复方向**：
- 新增方法（建议放 `reply.go` 或新建 `media.go`）：`UploadMedia(type, filename string, data []byte) (mediaID string, err error)`，内部自动分片、init/chunk/finish 串联。
- 需要 `aibot_upload_media_init/chunk/finish` 三个 cmd 常量（加到 `frame.go`）。
- init/finish 的响应 body 含数据（upload_id / media_id），当前 `SendReply` 回执处理是否能拿到 body 需确认（见 `internal/ws/queue.go`）——可能需要扩展回执机制以返回 body 内容，而不只是 errcode。

**涉及文件**：`internal/types/frame.go`（cmd 常量）、新增上传逻辑文件、`internal/ws/queue.go`（回执返回 body）、`client.go`

---

### 问题 6 🟢 `aibot_send_msg` 的 `chat_type` 未做一等字段封装

**严重级别**：低（易用性）

**文档要求**（第 7 节）：`aibot_send_msg` body 支持 `chat_type`（uint32）：1=单聊（chatid 填 userid）、2=群聊、0/不填=兼容（优先群聊）。

**当前实现**（`reply.go:150`）：`SendMessage(chatID string, body map[string]any)` 只固定塞入 `chatid`，`chat_type` 需调用方自己塞进 body map，未封装、无类型约束。

**修复方向**：
- 可选方案 A：增加 `SendMessage` 的 chat_type 参数或提供 `SendMessageTo(chatID string, chatType int, body ...)`。
- 可选方案 B：提供 `SendMarkdown` / `SendTemplateCard` 等便捷方法，内部处理 chat_type。
- 保持向后兼容，不要破坏现有 `SendMessage` 签名（可新增重载方法）。

**涉及文件**：`reply.go`

---

### 问题 7 🟢 无 msgid 消息排重机制

**严重级别**：低（通常可由应用层处理，但 SDK 提供更友好）

**文档要求**（第 4.1 节）：`body.msgid` 为本次回调唯一性标志，「用于事件排重」。长连接/回调可能重复推送同一消息。

**当前实现**：无任何排重逻辑。

**修复方向**：
- 依赖问题 2 先把 msgid 暴露出来。
- 在 Client 层提供可选的去重器：维护 `msgid → 时间戳` 的有限大小 LRU / 带 TTL 的 map（建议 TTL 10 分钟，与流式超时一致），在 dispatch 前过滤重复 msgid。
- 设为可配置开关（`ClientOptions.EnableDedup`），默认开启或关闭需与用户确认。

**涉及文件**：`internal/dispatch/dispatch.go` 或 `client.go`、`options.go`

---

## 三、修复建议顺序

1. **问题 2**（暴露 body 字段）→ 是问题 7 的前置依赖，且影响面最广，优先做。
2. **问题 1**（feedback 格式）→ 独立、影响功能正确性，尽早修。
3. **问题 3、4**（video / disconnected_event）→ 类型补全，改动小，可一起做。
4. **问题 5**（分片上传）→ 改动较大，需扩展回执机制，单独做。
5. **问题 6、7**（chat_type 封装 / 去重）→ 易用性增强，最后做。

## 四、修复后验证清单

- [ ] `go build ./...` 通过
- [ ] `go test ./...` 全部通过（注意 `internal/crypto`、`internal/dispatch`、`internal/ws`、`internal/api` 均有测试）
- [ ] 为新增类型/方法补充单测（参考 `dispatch_test.go` 的 msgtype 分发测试写法）
- [ ] 更新 `README.md` 功能列表与示例
- [ ] 更新 `examples/basic/main.go`，演示新增的 OnVideo / OnDisconnectedEvent / 上传素材
- [ ] 确认 `types.go` 中新增的公开类型已正确重导出

## 五、注意事项

- 改 `Feedback`（问题 1）时务必区分**入方向**（feedback_event 回调，msg_id/rating）和**出方向**（消息携带的 feedback.id），二者语义不同，不要合并。
- 改回调签名（问题 2）时注意向后兼容，避免破坏现有 `OnText` 等已注册回调的使用方。
- disconnected_event（问题 4）需联动连接层：收到后**不应触发自动重连**，否则与新连接互踢。
- 分片上传（问题 5）的 init/finish 需要拿到响应 **body**，当前 `SendReply` 回执机制可能只校验 errcode，需先确认 `internal/ws/queue.go` 能否返回 body，必要时先扩展。
