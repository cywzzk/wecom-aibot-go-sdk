package dispatch

import (
	"encoding/json"
	"testing"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

type nopLogger struct{}

func (nopLogger) Debug(string, ...any) {}
func (nopLogger) Info(string, ...any)  {}
func (nopLogger) Warn(string, ...any)  {}
func (nopLogger) Error(string, ...any) {}

func mustFrame(t *testing.T, cmd, bodyJSON string) types.Frame {
	t.Helper()
	return types.Frame{
		Cmd:     cmd,
		Headers: types.WsFrameHeaders{ReqID: "req_1"},
		Body:    json.RawMessage(bodyJSON),
	}
}

func TestDispatchText(t *testing.T) {
	d := New(nopLogger{})
	var got *types.MsgText
	var gotFrom types.From
	d.H.OnText = func(f types.Frame, m *types.MsgText) {
		got = m
		gotFrom = m.From
	}

	body := `{"msgtype":"text","from":{"userid":"u123"},"text":{"content":"hello"}}`
	d.Dispatch(mustFrame(t, types.CmdCallback, body))

	if got == nil {
		t.Fatal("OnText not called")
	}
	if got.Content != "hello" {
		t.Errorf("content = %q, want hello", got.Content)
	}
	if gotFrom.UserID != "u123" {
		t.Errorf("from.userid = %q, want u123", gotFrom.UserID)
	}
}

func TestDispatchImage(t *testing.T) {
	d := New(nopLogger{})
	var got *types.MsgImage
	d.H.OnImage = func(f types.Frame, m *types.MsgImage) { got = m }

	body := `{"msgtype":"image","image":{"url":"https://x/y.png","aeskey":"k"}}`
	d.Dispatch(mustFrame(t, types.CmdCallback, body))

	if got == nil || got.URL != "https://x/y.png" || got.AesKey != "k" {
		t.Errorf("image dispatch wrong: %+v", got)
	}
}

func TestDispatchMixed(t *testing.T) {
	d := New(nopLogger{})
	var got *types.MsgMixed
	d.H.OnMixed = func(f types.Frame, m *types.MsgMixed) { got = m }

	body := `{"msgtype":"mixed","mixed":{"msg_item":[{"msgtype":"text","text":{"content":"a"}},{"msgtype":"image","image":{"url":"u"}}]}}`
	d.Dispatch(mustFrame(t, types.CmdCallback, body))

	if got == nil || len(got.MsgItem) != 2 {
		t.Fatalf("mixed items wrong: %+v", got)
	}
	if got.MsgItem[0].Text == nil || got.MsgItem[0].Text.Content != "a" {
		t.Errorf("mixed item 0 text wrong: %+v", got.MsgItem[0])
	}
	if got.MsgItem[1].Image == nil || got.MsgItem[1].Image.URL != "u" {
		t.Errorf("mixed item 1 image wrong: %+v", got.MsgItem[1])
	}
}

func TestDispatchMessageCatchAll(t *testing.T) {
	d := New(nopLogger{})
	called := false
	d.H.OnMessage = func(f types.Frame, raw []byte) { called = true }
	d.Dispatch(mustFrame(t, types.CmdCallback, `{"msgtype":"voice","voice":{"content":"hi"}}`))
	if !called {
		t.Error("OnMessage catch-all not called")
	}
}

func TestDispatchVideo(t *testing.T) {
	d := New(nopLogger{})
	var got *types.MsgVideo
	d.H.OnVideo = func(f types.Frame, m *types.MsgVideo) { got = m }

	body := `{"msgtype":"video","video":{"url":"https://x/y.mp4","aeskey":"k"}}`
	d.Dispatch(mustFrame(t, types.CmdCallback, body))

	if got == nil || got.URL != "https://x/y.mp4" || got.AesKey != "k" {
		t.Errorf("video dispatch wrong: %+v", got)
	}
}

func TestDispatchMeta(t *testing.T) {
	d := New(nopLogger{})
	var gotMeta *types.CallbackMeta
	d.H.OnText = func(f types.Frame, m *types.MsgText) { gotMeta = f.Meta }

	body := `{"msgtype":"text","msgid":"m1","aibotid":"b1","chatid":"c1","chattype":"group","from":{"userid":"u"},"text":{"content":"hi"}}`
	d.Dispatch(mustFrame(t, types.CmdCallback, body))

	if gotMeta == nil {
		t.Fatal("frame.Meta not populated")
	}
	if gotMeta.MsgID != "m1" || gotMeta.AiBotID != "b1" || gotMeta.ChatID != "c1" || gotMeta.ChatType != "group" {
		t.Errorf("meta wrong: %+v", gotMeta)
	}
}

func TestDispatchEnterChat(t *testing.T) {
	d := New(nopLogger{})
	var got *types.EventEnterChat
	d.H.OnEnterChat = func(f types.Frame, e *types.EventEnterChat) { got = e }

	body := `{"msgtype":"event","event":{"eventtype":"enter_chat","chat_id":"c1"}}`
	d.Dispatch(mustFrame(t, types.CmdEventCallback, body))

	if got == nil || got.EventType != types.EventTypeEnterChat {
		t.Fatalf("enter_chat dispatch wrong: %+v", got)
	}
}

func TestDispatchTemplateCardEvent(t *testing.T) {
	d := New(nopLogger{})
	var got *types.EventTemplateCard
	d.H.OnTemplateCard = func(f types.Frame, e *types.EventTemplateCard) { got = e }

	body := `{"msgtype":"event","event":{"eventtype":"template_card_event","template_card_event":{"card_type":"button_interaction","event_key":"k","task_id":"t1"}}}`
	d.Dispatch(mustFrame(t, types.CmdEventCallback, body))

	if got == nil || got.TemplateCardEvent.EventKey != "k" || got.TemplateCardEvent.TaskID != "t1" {
		t.Fatalf("template_card_event dispatch wrong: %+v", got)
	}
}

func TestDispatchDisconnectedEvent(t *testing.T) {
	d := New(nopLogger{})
	var got *types.EventDisconnected
	d.H.OnDisconnected = func(f types.Frame, e *types.EventDisconnected) { got = e }

	body := `{"msgtype":"event","event":{"eventtype":"disconnected_event"}}`
	d.Dispatch(mustFrame(t, types.CmdEventCallback, body))

	if got == nil || got.EventType != types.EventTypeDisconnected {
		t.Fatalf("disconnected_event dispatch wrong: %+v", got)
	}
}

func TestDispatchEmptyBody(t *testing.T) {
	d := New(nopLogger{})
	called := false
	d.H.OnText = func(f types.Frame, m *types.MsgText) { called = true }
	d.Dispatch(types.Frame{Cmd: types.CmdCallback, Body: nil})
	if called {
		t.Error("handler should not be called for empty body")
	}
}
