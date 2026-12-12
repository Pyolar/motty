//go:build !windows

package workbench

import (
	"encoding/json"
	"motty/internal/ai/agent"
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
	"strings"
	"testing"
)

func TestAIContextFlow(t *testing.T) {
	model := &scriptedModel{turn: func(index int, r llm.Request) []llm.Event {
		return []llm.Event{{Kind: llm.EventText, Text: "answer"}, {Kind: llm.EventDone, Usage: llm.Usage{InputTokens: 100, OutputTokens: 10}}}
	}}
	s, _ := assistantSession(t, model)
	a := &s.ai
	a.settings.keepHistory = true
	price := json.Number("1")
	var v modelcatalog.Overrides
	v.Limit.Output = 1024
	v.Limit.Context = 128000
	v.Cost.Input = &price
	v.Cost.Output = &price
	if e := a.store.SaveOverrides("p", "m", v); e != nil {
		t.Fatal(e)
	}
	send := func(q string) {
		ask(s, q, agent.ModeAsk)
		pumpUntil(t, s, "reply", func() bool { return a.run == nil })
	}
	send(strings.Repeat("original text ", 2000))
	send("second")
	send("third")
	if len(a.meter.records) != 3 || a.conv == 0 {
		t.Fatal(len(a.meter.records), a.conv)
	}
	v.Limit.Context = 8192
	if e := a.store.SaveOverrides("p", "m", v); e != nil {
		t.Fatal(e)
	}
	send("fourth")
	if a.meter.cp.Count != 2 || len(a.history) != 8 {
		t.Fatalf("checkpoint %+v history %d notice %s", a.meter.cp, len(a.history), a.notice)
	}
	foundAuto := false
	for _, item := range a.items {
		if item.kind == aiCompacted && item.text == s.messages.AISettings.AutoCompacted && item.text != s.compactText(6) {
			foundAuto = true
		}
	}
	if !foundAuto {
		t.Fatal("missing automatic compaction label")
	}
	s.runCommand("/compact")
	pumpUntil(t, s, "manual compact", func() bool { return a.meter.job == nil })
	if last := a.items[len(a.items)-1]; last.kind != aiCompacted || last.text != s.compactText(6) {
		t.Fatalf("unexpected compaction status: %q", last.text)
	}
	id := a.conv
	s.aiNewConversation()
	s.aiOpenConversation(id)
	// Four answers, two segments for the oversized first round and one manual summary.
	if a.meter.cp.Times != 2 || len(a.meter.records) != 7 || len(a.history) != 8 || !strings.Contains(a.history[0].Text, "original text") {
		t.Fatalf("restored checkpoint %+v records %d messages %d", a.meter.cp, len(a.meter.records), len(a.history))
	}
	s.runCommand("/usage")
	if !a.meter.open || s.costText(a.meter.records) != "≈ $0.0008" {
		t.Fatal(s.costText(a.meter.records))
	}
}

func TestAIContextDraftRecovery(t *testing.T) {
	s, _ := assistantSession(t, &scriptedModel{})
	var v modelcatalog.Overrides
	v.Limit.Output = 512
	v.Limit.Context = 8192
	if e := s.ai.store.SaveOverrides("p", "m", v); e != nil {
		t.Fatal(e)
	}
	draft := strings.Repeat("draft ", 6000)
	ask(s, draft, agent.ModeAsk)
	pumpUntil(t, s, "rejection", func() bool { return s.ai.run == nil })
	if len(s.ai.history) != 0 || s.ai.input.String() != draft {
		t.Fatalf("history %d, draft length %d", len(s.ai.history), s.ai.input.RuneCount())
	}
}

func TestAIContextMeasuredUsage(t *testing.T) {
	model := &scriptedModel{turn: func(index int, r llm.Request) []llm.Event {
		return []llm.Event{{Kind: llm.EventText, Text: "reply"}, {Kind: llm.EventDone, Usage: llm.Usage{InputTokens: 40000, CacheReadTokens: 20000, OutputTokens: 50}}}
	}}
	s, _ := assistantSession(t, model)
	s.ai.settings.keepHistory = true
	v := modelcatalog.Overrides{}
	v.Limit.Context = 128000
	if e := s.ai.store.SaveOverrides("p", "m", v); e != nil {
		t.Fatal(e)
	}
	ask(s, "first", agent.ModeAsk)
	pumpUntil(t, s, "reply", func() bool { return s.ai.run == nil })
	if got := s.meterSnapshot().Used; got != 40050 {
		t.Fatalf("ring %d", got)
	}
	id := s.ai.conv
	s.aiNewConversation()
	s.aiOpenConversation(id)
	if got := s.meterSnapshot().Used; got != 40050 {
		t.Fatalf("restored %d", got)
	}
	s.ai.input.Insert("abc")
	if got := s.meterSnapshot().Used; got != 40055 {
		t.Fatalf("draft %d", got)
	}
}

func TestToolFailureSurvivesHistoryReload(t *testing.T) {
	m := llm.Message{Role: llm.RoleTool, ToolCallID: "cmd", Text: "权限不足", ToolFailed: true}
	got := fromStored(toStored(m))
	if !got.ToolFailed || got.Text != m.Text || got.ToolCallID != m.ToolCallID {
		t.Fatal(got)
	}
}
