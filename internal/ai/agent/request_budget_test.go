package agent

import (
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
	"strings"
	"testing"
)

func TestRequestBudget(t *testing.T) {
	r := llm.Request{Messages: []llm.Message{{Role: llm.RoleUser, Text: strings.Repeat("x", 10000)}, {Role: llm.RoleUser, Text: "new"}}}
	view, s, e := prepareRequest(r, modelcatalog.Limits{Context: 1024})
	if e != nil || len(view.Messages) != 1 || len(r.Messages) != 2 || s.Used >= s.Budget {
		t.Fatal(s, e)
	}
	r.Messages = r.Messages[:1]
	if _, _, e = prepareRequest(r, modelcatalog.Limits{Context: 1024}); e == nil {
		t.Fatal("oversize")
	}
}
