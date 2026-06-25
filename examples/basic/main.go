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
	"strings"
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

		// 区分「直接提问」与「引用消息提问」：msg.Quote 为 nil 即直接提问。
		if msg.Quote == nil {
			log.Printf("  类型: 用户直接提问")
		} else {
			log.Printf("  类型: 用户引用消息提问 (引用消息 msgtype=%s)", msg.Quote.MsgType)
			if msg.Quote.MsgType == wecomaibot.MsgTypeText && msg.Quote.Text != nil {
				log.Printf("  被引用文本: %s", msg.Quote.Text.Content)
			}
			// 注意：quote 中不含被引用消息的 msgid/发送者，
			// 若需判断引用的是否为机器人自己的回复，需在应用层与已发回复内容比对。
		}

		// 发送「卡片」可收到一张按钮交互模板卡片，用于验证选项点击回调。
		if strings.TrimSpace(msg.Content) == "卡片" {
			if err := client.ReplyTemplateCard(frame, buildButtonCard(), nil); err != nil {
				log.Printf("模板卡片回复失败: %v", err)
			} else {
				log.Println("已发送模板卡片，请点击卡片中的按钮")
			}
			return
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
		log.Printf("收到模板卡片事件: event_key=%s task_id=%s card_type=%s",
			evt.TemplateCardEvent.EventKey, evt.TemplateCardEvent.TaskID, evt.TemplateCardEvent.CardType)
		// 用户点击选项后，更新卡片以回显被点击的 event_key，验证点击链路。
		// 更新卡片需透传原 task_id，且保持 card_type 与原卡片一致，否则触发 40058。
		if err := client.UpdateTemplateCard(frame, buildResultCard(evt.TemplateCardEvent.EventKey, evt.TemplateCardEvent.TaskID), nil); err != nil {
			log.Printf("模板卡片更新失败: %v", err)
		}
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

// buildButtonCard 构造一张按钮交互卡片，含两个可点击选项。
// task_id 用于标识本张卡片，点击事件与后续 UpdateTemplateCard 都需与之一致。
func buildButtonCard() wecomaibot.TemplateCard {
	return wecomaibot.TemplateCard{
		"card_type": string(wecomaibot.CardButtonInteraction),
		"main_title": map[string]any{
			"title": "请选择一个选项",
			"desc":  "点击下方按钮以验证选项点击回调",
		},
		"task_id": "demo_task_" + time.Now().Format("150405"),
		"button_list": []map[string]any{
			{"text": "选项 A", "style": 1, "key": "option_a"},
			{"text": "选项 B", "style": 2, "key": "option_b"},
		},
	}
}

// buildResultCard 构造点击后的回显卡片，展示用户点击的 event_key。
// 更新卡片必须透传原 task_id，且 card_type 需与原卡片一致（button_interaction）。
func buildResultCard(eventKey, taskID string) wecomaibot.TemplateCard {
	return wecomaibot.TemplateCard{
		"card_type": string(wecomaibot.CardButtonInteraction),
		"main_title": map[string]any{
			"title": "已收到你的选择",
			"desc":  "你点击的选项 key 是: " + eventKey,
		},
		"task_id": taskID,
		"button_list": []map[string]any{
			{"text": "已选择: " + eventKey, "style": 1, "key": eventKey},
		},
	}
}
