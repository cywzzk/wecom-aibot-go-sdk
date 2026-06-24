package wecomaibot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
	"github.com/gorilla/websocket"
)

func TestReplyBodyMarshalText(t *testing.T) {
	b := ReplyBody{Content: "hi"}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if m["msgtype"] != "text" {
		t.Errorf("msgtype = %v, want text", m["msgtype"])
	}
	text, ok := m["text"].(map[string]any)
	if !ok || text["content"] != "hi" {
		t.Errorf("text body wrong: %v", m)
	}
}

func TestReplyBodyMarshalMarkdown(t *testing.T) {
	b := ReplyBody{MsgType: "markdown", Content: "**bold**"}
	raw, _ := json.Marshal(b)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if m["msgtype"] != "markdown" {
		t.Errorf("msgtype = %v, want markdown", m["msgtype"])
	}
	md, ok := m["markdown"].(map[string]any)
	if !ok || md["content"] != "**bold**" {
		t.Errorf("markdown body wrong: %v", m)
	}
}

func TestReplyBodyMarshalRaw(t *testing.T) {
	b := ReplyBody{Raw: json.RawMessage(`{"custom":true}`)}
	raw, _ := json.Marshal(b)
	if strings.TrimSpace(string(raw)) != `{"custom":true}` {
		t.Errorf("raw passthrough wrong: %s", raw)
	}
}

// upgrader 用于测试 WebSocket 服务端。
var upgrader = websocket.Upgrader{}

// mockServer 模拟企业微信服务端：认证后回 errcode=0，回复消息后回 ack。
func mockServer(t *testing.T, onReply func(frame types.Frame)) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		zero := 0
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var frame types.Frame
			if err := json.Unmarshal(raw, &frame); err != nil {
				continue
			}
			switch frame.Cmd {
			case types.CmdSubscribe, types.CmdHeartbeat:
				ack := types.Frame{Headers: frame.Headers, ErrCode: &zero}
				_ = conn.WriteJSON(ack)
			case types.CmdResponse, types.CmdResponseWelcome, types.CmdResponseUpdate, types.CmdSendMsg:
				if onReply != nil {
					onReply(frame)
				}
				ack := types.Frame{Headers: frame.Headers, ErrCode: &zero}
				_ = conn.WriteJSON(ack)
			}
		}
	}))
}

func wsURL(httpURL string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http")
}

func TestClientConnectAndReply(t *testing.T) {
	var mu sync.Mutex
	var replies []types.Frame
	srv := mockServer(t, func(frame types.Frame) {
		mu.Lock()
		replies = append(replies, frame)
		mu.Unlock()
	})
	defer srv.Close()

	authedCh := make(chan struct{}, 1)
	client := NewClient(ClientOptions{
		BotID:  "bot",
		Secret: "secret",
		WsURL:  wsURL(srv.URL),
	})
	client.OnAuthenticated(func() {
		select {
		case authedCh <- struct{}{}:
		default:
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	select {
	case <-authedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("authentication callback not fired")
	}

	if !client.IsConnected() {
		t.Error("expected IsConnected true")
	}

	frame := &Frame{Headers: WsFrameHeaders{ReqID: "req_abc"}}
	if err := client.Reply(frame, ReplyBody{Content: "pong"}); err != nil {
		t.Fatalf("reply: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(replies) != 1 {
		t.Fatalf("expected 1 reply at server, got %d", len(replies))
	}
	if replies[0].Cmd != types.CmdResponse {
		t.Errorf("reply cmd = %s", replies[0].Cmd)
	}
	if replies[0].Headers.ReqID != "req_abc" {
		t.Errorf("reply req_id = %s", replies[0].Headers.ReqID)
	}
}

func TestClientReceivesTextMessage(t *testing.T) {
	gotCh := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		zero := 0
		// 读认证帧并回 ack
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return
		}
		var auth types.Frame
		_ = json.Unmarshal(raw, &auth)
		_ = conn.WriteJSON(types.Frame{Headers: auth.Headers, ErrCode: &zero})

		// 推送一条文本消息
		body := json.RawMessage(`{"msgtype":"text","from":{"userid":"u1"},"text":{"content":"hello-bot"}}`)
		_ = conn.WriteJSON(types.Frame{
			Cmd:     types.CmdCallback,
			Headers: types.WsFrameHeaders{ReqID: "msg_1"},
			Body:    body,
		})
		// 保持连接
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	client := NewClient(ClientOptions{BotID: "b", Secret: "s", WsURL: wsURL(srv.URL)})
	client.OnText(func(frame *Frame, msg *MsgText) {
		select {
		case gotCh <- msg.Content:
		default:
		}
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	select {
	case content := <-gotCh:
		if content != "hello-bot" {
			t.Errorf("got %q, want hello-bot", content)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("did not receive text message")
	}
}
