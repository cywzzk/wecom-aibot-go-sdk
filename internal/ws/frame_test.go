package ws

import (
	"strings"
	"testing"
)

func TestGenerateReqID(t *testing.T) {
	id := GenerateReqID("aibot_subscribe")
	if !strings.HasPrefix(id, "aibot_subscribe_") {
		t.Errorf("missing prefix: %s", id)
	}
	parts := strings.Split(id, "_")
	// 前缀含下划线，格式为 prefix..._{timestamp}_{8hex}，最后两段为时间戳与随机串。
	if len(parts) < 3 {
		t.Fatalf("unexpected format: %s", id)
	}
	last := parts[len(parts)-1]
	if len(last) != 8 {
		t.Errorf("random suffix len = %d, want 8 (%s)", len(last), id)
	}
	ts := parts[len(parts)-2]
	if len(ts) < 10 {
		t.Errorf("timestamp segment too short: %s", ts)
	}
}

func TestGenerateReqIDUnique(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 1000; i++ {
		id := GenerateReqID("ping")
		if seen[id] {
			t.Fatalf("duplicate id generated: %s", id)
		}
		seen[id] = true
	}
}
