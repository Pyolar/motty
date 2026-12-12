// Package contextmgr builds a bounded view of an immutable transcript.
package contextmgr

import (
	"encoding/json"
	"errors"
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
)

var ErrFull = errors.New("context limit exceeded")

func Budget(window, inputCap, reserve int) (int, error) {
	if window <= 0 {
		return 0, nil
	}
	n := window - reserve
	if inputCap > 0 {
		n = min(n, inputCap)
	}
	n -= min((window*3+99)/100, 4096)
	if n <= 0 {
		return 0, ErrFull
	}
	return n, nil
}

type Breakdown struct{ System, Tools, Messages, Results, Summary int }

func (b Breakdown) Total() int { return b.System + b.Tools + b.Messages + b.Results + b.Summary }
func Tokens(s string) int {
	units := 0
	for _, r := range s {
		switch {
		case r > 65535:
			units += 9
		case r > 127:
			units += 5
		case r < '0' || r > 'z':
			units += 2
		default:
			units++
		}
	}
	return (units + 2) / 3
}
func MessageTokens(m llm.Message) int {
	n := 4 + Tokens(m.Text) + Tokens(m.ToolCallID) + len(m.Images)*2048
	for _, c := range m.ToolCalls {
		n += 8 + Tokens(c.Name) + Tokens(c.ID) + Tokens(c.Arguments) + Tokens(string(c.ExtraContent))
	}
	for _, t := range m.Thinking {
		n += Tokens(t.Text) + Tokens(t.Signature) + Tokens(t.Data)
	}
	return n
}
func Estimate(req llm.Request) Breakdown {
	b := Breakdown{System: Tokens(req.System) + 3}
	if len(req.Tools) > 0 {
		data, _ := json.Marshal(req.Tools)
		b.Tools = Tokens(string(data))
	}
	for _, m := range req.Messages {
		n := MessageTokens(m)
		if m.Role == llm.RoleTool {
			b.Results += n
		} else {
			b.Messages += n
		}
	}
	return b
}

type Snapshot struct {
	Breakdown
	Window, Budget, Used int
	Model                string
}

func Measure(req llm.Request, limits modelcatalog.Limits) (Snapshot, error) {
	b := Estimate(req)
	reserve := req.MaxTokens
	if reserve == 0 {
		reserve = min(4096, limits.Context/4)
	}
	n, e := Budget(limits.Context, limits.Input, reserve)
	return Snapshot{b, limits.Context, n, b.Total(), req.Model}, e
}

// Project uses the same tool-result view for the composer and the wire request.
// Truncation never changes the stored transcript or the current tool protocol.
func Project(req llm.Request, limits modelcatalog.Limits, prune, emergency bool) (llm.Request, Snapshot, error) {
	if prune {
		req.Messages = append([]llm.Message(nil), req.Messages...)
		for i, m := range req.Messages {
			if m.Role == llm.RoleTool {
				req.Messages[i].Text = Clip(m.Text, 4096)
			}
		}
	}
	snap, e := Measure(req, limits)
	if e == nil && prune && (emergency || snap.Budget > 0 && snap.Used*100 >= 70*snap.Budget) {
		req.Messages, _ = Prune(req.Messages, 512, nil)
		snap, e = Measure(req, limits)
	}
	return req, snap, e
}
