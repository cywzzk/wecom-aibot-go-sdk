// 企业微信智能机器人 Go SDK 基础使用示例。
//
// 运行前设置环境变量 WECHAT_BOT_ID 与 WECHAT_BOT_SECRET。
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	wecomaibot "github.com/cywzzk/wecom-aibot-go-sdk"
)

func main() {
	client := wecomaibot.NewClient(wecomaibot.ClientOptions{
		BotID:  os.Getenv("WECHAT_BOT_ID"),
		Secret: os.Getenv("WECHAT_BOT_SECRET"),
	})

	// ===== 连接生命周期事件 =====
	client.OnConnected(func() { log.Println("WebSocket 已连接") })
	client.OnAuthenticated(func() { log.Println("认证成功") })
	client.OnDisconnected(func(reason string) { log.Printf("连接已断开: %s", reason) })
	client.OnReconnecting(func(attempt int) { log.Printf("正在进行第 %d 次重连...", attempt) })
	client.OnError(func(err error) { log.Printf("发生错误: %v", err) })

	// ===== 文本消息：流式回复 =====
	client.OnText(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgText) {
		log.Printf("收到文本消息 [%s]: %s", msg.From.UserID, msg.Content)
		if frame.Meta != nil {
			log.Printf("  会话信息: chattype=%s chatid=%s msgid=%s",
				frame.Meta.ChatType, frame.Meta.ChatID, frame.Meta.MsgID)
		}

		streamID := wecomaibot.NewStreamID()
		// 中间内容
		if err := client.ReplyStream(frame, streamID, "正在思考中..."); err != nil {
			log.Printf("流式回复失败: %v", err)
			return
		}
		time.Sleep(time.Second)
		// 最终内容
		if err := client.ReplyStream(frame, streamID, `你好！你说的是: "`+msg.Content+`"`,
			wecomaibot.WithFinish(true)); err != nil {
			log.Printf("流式回复失败: %v", err)
			return
		}
		log.Println("流式回复完成")
	})

	// ===== 图片消息：下载并保存 =====
	client.OnImage(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgImage) {
		log.Printf("收到图片消息: %s", msg.URL)
		if msg.URL == "" {
			return
		}
		data, filename, err := client.DownloadFile(msg.URL, msg.AesKey)
		if err != nil {
			log.Printf("图片下载失败: %v", err)
			return
		}
		saveFile(filename, data)
	})

	// ===== 语音消息 =====
	client.OnVoice(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgVoice) {
		log.Printf("收到语音消息（转文本）: %s", msg.Content)
	})

	// ===== 文件消息：下载并保存 =====
	client.OnFile(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgFile) {
		log.Printf("收到文件消息: %s", msg.URL)
		if msg.URL == "" {
			return
		}
		data, filename, err := client.DownloadFile(msg.URL, msg.AesKey)
		if err != nil {
			log.Printf("文件下载失败: %v", err)
			return
		}
		saveFile(filename, data)
	})

	// ===== 视频消息：下载并保存（仅单聊） =====
	client.OnVideo(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgVideo) {
		log.Printf("收到视频消息: %s", msg.URL)
		if msg.URL == "" {
			return
		}
		data, filename, err := client.DownloadFile(msg.URL, msg.AesKey)
		if err != nil {
			log.Printf("视频下载失败: %v", err)
			return
		}
		saveFile(filename, data)
	})

	// ===== 图文混排消息 =====
	client.OnMixed(func(frame *wecomaibot.Frame, msg *wecomaibot.MsgMixed) {
		log.Printf("收到图文混排消息，包含 %d 个子项", len(msg.MsgItem))
		for i, item := range msg.MsgItem {
			switch item.MsgType {
			case wecomaibot.MsgTypeText:
				if item.Text != nil {
					log.Printf("  [%d] 文本: %s", i, item.Text.Content)
				}
			case wecomaibot.MsgTypeImage:
				if item.Image != nil {
					log.Printf("  [%d] 图片: %s", i, item.Image.URL)
				}
			}
		}
	})

	// ===== 事件：进入会话 → 发送欢迎语 =====
	client.OnEnterChat(func(frame *wecomaibot.Frame, evt *wecomaibot.EventEnterChat) {
		log.Println("用户进入会话")
		if err := client.ReplyWelcome(frame, wecomaibot.ReplyBody{
			Content: "您好！我是智能助手，有什么可以帮您的吗？",
		}); err != nil {
			log.Printf("欢迎语回复失败: %v", err)
		}
	})

	// ===== 事件：模板卡片点击 =====
	client.OnTemplateCardEvent(func(frame *wecomaibot.Frame, evt *wecomaibot.EventTemplateCard) {
		log.Printf("收到模板卡片事件: %s", evt.EventKey)
	})

	// ===== 事件：用户反馈 =====
	client.OnFeedbackEvent(func(frame *wecomaibot.Frame, evt *wecomaibot.EventFeedback) {
		log.Printf("收到用户反馈事件: msg_id=%s rating=%d", evt.MsgID, evt.Rating)
	})

	// ===== 事件：被动下线（被新连接顶替，SDK 已自动抑制重连） =====
	client.OnDisconnectedEvent(func(frame *wecomaibot.Frame, evt *wecomaibot.EventDisconnected) {
		log.Println("收到被动下线事件：本连接已被新连接顶替")
	})

	// ===== 启动（阻塞直到收到中断信号） =====
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	log.Println("启动机器人...")
	if err := client.Run(ctx); err != nil && err != context.Canceled {
		log.Fatalf("运行失败: %v", err)
	}
	log.Println("机器人已停止")
}

func saveFile(filename string, data []byte) {
	if filename == "" {
		filename = "download_" + time.Now().Format("20060102_150405")
	}
	dir, _ := os.Getwd()
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Printf("保存文件失败: %v", err)
		return
	}
	log.Printf("文件已保存到: %s (%d bytes)", path, len(data))
}
