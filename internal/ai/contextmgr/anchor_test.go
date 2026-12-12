package contextmgr

import (
	"encoding/json"
	"strings"
	"testing"

	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
)

func TestAnchorPrefixValidation(t *testing.T) {
	l := modelcatalog.Limits{Context: 128000}
	r := llm.Request{Model: "m", System: "system", Tools: []llm.ToolSpec{{Name: "read"}}, Messages: []llm.Message{{Role: llm.RoleUser, Text: "private text", Images: []llm.Image{{Data: []byte{1}}}}}}
	reply := llm.Message{Role: llm.RoleAssistant, Text: "done"}
	snap, _ := Measure(r, l)
	a := NewAnchor("p", r, reply, llm.Usage{InputTokens: 10000, OutputTokens: 20}, snap)
	raw, e := json.Marshal(a)
	if e != nil || strings.Contains(string(raw), "private text") {
		t.Fatal("raw history in ledger")
	}
	var restored Anchor
	if e = json.Unmarshal(raw, &restored); e != nil {
		t.Fatal(e)
	}
	r.Messages = append(r.Messages, reply, llm.Message{Role: llm.RoleUser, Text: "abc"})
	p := Projection{Provider: "p", Anchor: &restored}
	_, s, _ := p.Project(r, l, false, false)
	if s.Measured != 10020 || s.Used != 10025 {
		t.Fatal(s)
	}
	for _, name := range []string{"model", "provider", "system", "tools", "text", "image", "reply", "thinking", "window"} {
		t.Run(name, func(t *testing.T) {
			q := r
			q.Messages = append([]llm.Message(nil), r.Messages...)
			v := p
			limits := l
			switch name {
			case "provider":
				v.Provider = "another"
			case "model":
				q.Model = "new"
			case "system":
				q.System += "!"
			case "tools":
				q.Tools = nil
			case "text":
				q.Messages[0].Text = "changed"
			case "image":
				q.Messages[0].Images = nil
			case "reply":
				q.Messages[1].Text = "different"
			case "thinking":
				q.Messages[1].Thinking = []llm.ThinkingBlock{{Text: "more"}}
			case "window":
				limits.Context = 8192
			}
			_, s, _ := v.Project(q, limits, false, false)
			if s.Measured != 0 || s.Used != Estimate(q).Total() {
				t.Fatal(s)
			}
		})
	}
}
func TestAnchorDiscardedWhenPruningChangesPrefix(t *testing.T) {
	l := modelcatalog.Limits{Context: 128000}
	r := llm.Request{Model: "m", Messages: []llm.Message{{Role: llm.RoleUser, Text: "start"}, {Role: llm.RoleTool, Text: strings.Repeat("x", 6000)}}}
	reply := llm.Message{Role: llm.RoleAssistant, Text: "ok"}
	snap, _ := Measure(r, l)
	p := Projection{Anchor: NewAnchor("", r, reply, llm.Usage{InputTokens: 100000, OutputTokens: 50}, snap)}
	r.Messages = append(r.Messages, reply, llm.Message{Role: llm.RoleUser, Text: "two"}, llm.Message{Role: llm.RoleUser, Text: "three"})
	view, s, _ := p.Project(r, l, true, false)
	if s.Measured != 0 || s.Used != Estimate(view).Total() || len(view.Messages[1].Text) >= 6000 {
		t.Fatal(s)
	}
}

func TestAnchorPartialUsage(t *testing.T) {
	r := llm.Request{Model: "m", Messages: []llm.Message{{Role: llm.RoleUser, Text: "hello"}}}
	l := modelcatalog.Limits{Context: 128000}
	reply := llm.Message{Role: llm.RoleAssistant, Text: "reply"}
	s, _ := Measure(r, l)
	for _, u := range []llm.Usage{{}, {OutputTokens: 50}, {InputTokens: 50, CacheReadTokens: 51}} {
		if a := NewAnchor("", r, reply, u, s); a != nil {
			t.Fatal("unusable count became an anchor")
		}
	}
	a := NewAnchor("", r, reply, llm.Usage{InputTokens: 2000}, s)
	r.Messages = append(r.Messages, reply)
	_, got, _ := (Projection{Anchor: a}).Project(r, l, false, false)
	if got.Measured != 2000 || got.Used != 2000+MessageTokens(reply) {
		t.Fatalf("measured %d, used %d", got.Measured, got.Used)
	}
}
