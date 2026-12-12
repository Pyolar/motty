package agent

import (
	"context"
	"motty/internal/ai/contextmgr"
	"motty/internal/ai/llm"
	"strings"
	"testing"
)

type summaryProvider struct {
	llm.Provider
	t *testing.T
}

func (p summaryProvider) Stream(ctx context.Context, r llm.Request) (<-chan llm.Event, error) {
	if len(r.Tools) > 0 || strings.Contains(r.Messages[0].Text, "sensitive") {
		p.t.Fatal("unsafe summary")
	}
	ch := make(chan llm.Event, 2)
	ch <- llm.Event{Kind: llm.EventText, Text: "goal"}
	ch <- llm.Event{Kind: llm.EventDone, Usage: llm.Usage{InputTokens: 100}}
	close(ch)
	return ch, nil
}
func TestManualCompact(t *testing.T) {
	h := []llm.Message{{Role: llm.RoleUser, Text: "token=sensitive " + strings.Repeat("a", 600)}, {Role: llm.RoleAssistant, Text: "ok"}, {Role: llm.RoleUser, Text: "second"}, {Role: llm.RoleAssistant, Text: "ok"}, {Role: llm.RoleUser, Text: "third"}}
	cp, e := Compact(context.Background(), Config{Provider: summaryProvider{t: t}, Model: "m"}, h, contextmgr.Checkpoint{})
	if e != nil || cp.Summary != "goal" || cp.Count != 2 || len(cp.Apply(h)) != 3 || cp.After >= cp.Before {
		t.Fatal(cp, e)
	}
}
