package contextmgr

import (
	"motty/internal/ai/llm"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPruneTools(t *testing.T) {
	big := strings.Repeat("日志", 10000)
	src := []llm.Message{{Role: llm.RoleUser}, {Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "x"}}}, {Role: llm.RoleTool, ToolCallID: "x", Text: big}, {Role: llm.RoleUser}, {Role: llm.RoleUser}}
	got, n := Prune(src, 100, nil)
	if n != 1 || len(got) != len(src) || src[2].Text != big || got[2].ToolCallID != "x" || !utf8.ValidString(got[2].Text) || Tokens(got[2].Text) > 100 {
		t.Fatal(n)
	}
	if _, n = Prune(got, 100, nil); n != 0 {
		t.Fatal("not idempotent")
	}
	if _, n = Prune(src, 100, map[string]bool{"x": true}); n != 0 {
		t.Fatal("protected")
	}
}
