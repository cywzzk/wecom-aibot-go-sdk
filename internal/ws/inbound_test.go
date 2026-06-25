package ws

import (
	"testing"

	"github.com/cywzzk/wecom-aibot-go-sdk/internal/types"
)

func TestDispatchKey(t *testing.T) {
	cases := []struct {
		name string
		body string
		req  string
		want string
	}{
		{"群聊取 chatid", `{"chatid":"C1","from":{"userid":"U1"}}`, "R1", "C1"},
		{"单聊取 userid", `{"from":{"userid":"U1"}}`, "R1", "U1"},
		{"无 meta 回退 reqID", `{}`, "R1", "R1"},
		{"body 非法回退 reqID", `not-json`, "R1", "R1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := types.Frame{
				Headers: types.WsFrameHeaders{ReqID: c.req},
				Body:    []byte(c.body),
			}
			if got := dispatchKey(f); got != c.want {
				t.Errorf("dispatchKey = %q, want %q", got, c.want)
			}
		})
	}
}
