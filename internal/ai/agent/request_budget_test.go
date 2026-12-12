package agent

import (
	"context"
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
	"strings"
	"testing"
)

func TestRequestBudget(t *testing.T) {
	r := llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Text: strings.Repeat("x", 10000)}, {Role: llm.RoleUser, Text: "new"}}}
	var v requestView
	cfg := Config{Limits: modelcatalog.Limits{Context: 1024}}
	if _, _, e := v.prepare(context.Background(), cfg, r, 1, false); e == nil {
		t.Fatal("must not silently drop rounds")
	}
	r.Messages = r.Messages[1:]
	view, s, e := v.prepare(context.Background(), cfg, r, 0, false)
	if e != nil || len(view.Messages) != 1 || s.Used >= s.Budget {
		t.Fatal(s, e)
	}
}
