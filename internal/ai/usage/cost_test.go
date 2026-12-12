package usage

import (
	"encoding/json"
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
	"testing"
)

func TestSessionCost(t *testing.T) {
	var p modelcatalog.Prices
	if e := json.Unmarshal([]byte(`{"input":1.25,"output":10,"cache_read":0.125}`), &p); e != nil {
		t.Fatal(e)
	}
	u := llm.Usage{InputTokens: 328000, OutputTokens: 12000, CacheReadTokens: 192000}
	if n, ok := Cost(u, p); !ok || n != 314000000 {
		t.Fatal(n, ok)
	}
	p.Read = nil
	if _, ok := Cost(u, p); ok {
		t.Fatal("missing price")
	}
}
