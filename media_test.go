package wecomaibot

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

// uploadMockServer 模拟分片上传服务端：init 返回 upload_id，chunk 返回 ack，finish 返回 media_id。
// onChunk 在每次收到 chunk 时回调，便于断言分片内容。
func uploadMockServer(t *testing.T, onChunk func(index int, data []byte)) *httptest.Server {
	t.Helper()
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
				_ = conn.WriteJSON(types.Frame{Headers: frame.Headers, ErrCode: &zero})
			case types.CmdUploadMediaInit:
				_ = conn.WriteJSON(types.Frame{
					Headers: frame.Headers,
					ErrCode: &zero,
					Body:    json.RawMessage(`{"upload_id":"up_123"}`),
				})
			case types.CmdUploadMediaChunk:
				var b struct {
					ChunkIndex int    `json:"chunk_index"`
					Base64Data string `json:"base64_data"`
				}
				_ = json.Unmarshal(frame.Body, &b)
				if onChunk != nil {
					decoded, _ := base64.StdEncoding.DecodeString(b.Base64Data)
					onChunk(b.ChunkIndex, decoded)
				}
				_ = conn.WriteJSON(types.Frame{Headers: frame.Headers, ErrCode: &zero})
			case types.CmdUploadMediaFinish:
				_ = conn.WriteJSON(types.Frame{
					Headers: frame.Headers,
					ErrCode: &zero,
					Body:    json.RawMessage(`{"type":"file","media_id":"media_abc","created_at":1}`),
				})
			}
		}
	}))
}

func connectedClient(t *testing.T, url string) *Client {
	t.Helper()
	client := NewClient(ClientOptions{BotID: "b", Secret: "s", WsURL: wsURL(url)})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Connect(ctx); err != nil {
		t.Fatalf("connect: %v", err)
	}
	return client
}

func TestUploadMedia(t *testing.T) {
	var mu sync.Mutex
	reassembled := make(map[int][]byte)
	srv := uploadMockServer(t, func(index int, data []byte) {
		mu.Lock()
		reassembled[index] = data
		mu.Unlock()
	})
	defer srv.Close()

	client := connectedClient(t, srv.URL)
	defer client.Close()

	payload := make([]byte, 5000)
	for i := range payload {
		payload[i] = byte(i % 251)
	}

	mediaID, err := client.UploadMedia(MediaTypeFile, "test.bin", payload)
	if err != nil {
		t.Fatalf("UploadMedia: %v", err)
	}
	if mediaID != "media_abc" {
		t.Errorf("media_id = %q, want media_abc", mediaID)
	}

	// 重组分片，验证内容完整且顺序正确。
	mu.Lock()
	defer mu.Unlock()
	var got []byte
	for i := 0; i < len(reassembled); i++ {
		chunk, ok := reassembled[i]
		if !ok {
			t.Fatalf("missing chunk %d", i)
		}
		got = append(got, chunk...)
	}
	if len(got) != len(payload) {
		t.Fatalf("reassembled len = %d, want %d", len(got), len(payload))
	}
	for i := range payload {
		if got[i] != payload[i] {
			t.Fatalf("byte %d mismatch", i)
		}
	}
}

func TestUploadMediaValidation(t *testing.T) {
	client := NewClient(ClientOptions{BotID: "b", Secret: "s"})

	if _, err := client.UploadMedia("bogus", "f", []byte("x")); err == nil {
		t.Error("expected error for unknown media type")
	}
	if _, err := client.UploadMedia(MediaTypeImage, "f", nil); err == nil {
		t.Error("expected error for empty data")
	}
	if _, err := client.UploadMedia(MediaTypeVoice, "f", make([]byte, 3*1024*1024)); err == nil {
		t.Error("expected error for oversized voice data")
	}
}
