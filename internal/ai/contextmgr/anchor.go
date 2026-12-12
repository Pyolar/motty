package contextmgr

import (
	"crypto/sha256"
	"encoding/json"
	"hash"

	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
)

// Anchor describes the last measured input and its assistant reply. Only
// fingerprints and counts travel through the usage ledger, never prompt text.
type Anchor struct {
	Provider, Model         string
	Window, Count, Measured int
	EstimatedReply          int
	Header, Prefix          [32]byte
	Parts                   Breakdown
	Cuts                    map[int]Cut
}

func header(r llm.Request) [32]byte {
	h := sha256.New()
	enc := json.NewEncoder(h)
	enc.Encode(r.System)
	enc.Encode(r.ReasoningEffort)
	for _, tool := range r.Tools {
		enc.Encode(tool.Name)
		enc.Encode(tool.Description)
		enc.Encode([]byte(tool.Schema))
	}
	return sum(h)
}
func sum(h hash.Hash) (out [32]byte) { copy(out[:], h.Sum(nil)); return }
func prefix(messages []llm.Message, reply *llm.Message) [32]byte {
	h := sha256.New()
	enc := json.NewEncoder(h)
	write := func(m llm.Message) {
		enc.Encode(m.Role)
		enc.Encode(m.Text)
		enc.Encode(m.ToolCallID)
		enc.Encode(len(m.ToolCalls))
		for _, c := range m.ToolCalls {
			enc.Encode(c.ID)
			enc.Encode(c.Name)
			enc.Encode(c.Arguments)
			enc.Encode([]byte(c.ExtraContent))
		}
		enc.Encode(len(m.Thinking))
		for _, t := range m.Thinking {
			enc.Encode(t)
		}
		enc.Encode(len(m.Images))
		for _, i := range m.Images {
			enc.Encode(i.MediaType)
			enc.Encode(sha256.Sum256(i.Data))
		}
	}
	for _, m := range messages {
		write(m)
	}
	if reply != nil {
		write(*reply)
	}
	return sum(h)
}

// InputTokens already includes cache reads and writes in Motty's normalized
// usage. OutputTokens includes provider-reported reasoning where available.
func NewAnchor(provider string, r llm.Request, reply llm.Message, u llm.Usage, s Snapshot) *Anchor {
	if u.InputTokens <= 0 || u.OutputTokens < 0 || u.CacheReadTokens < 0 || u.CacheWriteTokens < 0 || u.CacheReadTokens > u.InputTokens-u.CacheWriteTokens {
		return nil
	}
	if reply.Text == "" && len(reply.ToolCalls) == 0 {
		return nil
	}
	parts := s.Breakdown
	parts.Messages += MessageTokens(reply)
	estimatedReply := 0
	if u.OutputTokens == 0 {
		estimatedReply = MessageTokens(reply)
	}
	return &Anchor{
		Provider: provider, Model: r.Model, Window: s.Window, Count: len(r.Messages) + 1,
		Measured: u.InputTokens + u.OutputTokens, EstimatedReply: estimatedReply,
		Cuts: s.cuts, Header: header(r), Prefix: prefix(r.Messages, &reply), Parts: parts,
	}
}

// Projection validates the exact request header at dispatch. The composer can
// preview the previous header before the next request's tools are assembled.
type Projection struct {
	Anchor   *Anchor
	Provider string
	Preview  bool
}

func (p Projection) measure(r llm.Request, l modelcatalog.Limits) (Snapshot, error) {
	a := p.Anchor
	if a == nil || a.Provider != p.Provider || a.Model != r.Model || a.Window != l.Context || a.Count <= 0 || a.Count > len(r.Messages) || (!p.Preview && a.Header != header(r)) || a.Prefix != prefix(r.Messages[:a.Count], nil) {
		return Measure(r, l)
	}
	extra := Estimate(llm.Request{Messages: r.Messages[a.Count:]})
	b := a.Parts
	b.Messages += extra.Messages
	b.Results += extra.Results
	n, e := requestBudget(r, l)
	return Snapshot{Breakdown: b, Window: l.Context, Budget: n, Model: r.Model, Measured: a.Measured, Used: a.Measured + a.EstimatedReply + extra.Messages + extra.Results}, e
}
