package agent

import (
	"motty/internal/ai/contextmgr"
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
)

func prepareRequest(r llm.Request, l modelcatalog.Limits) (llm.Request, contextmgr.Snapshot, error) {
	s, e := contextmgr.Measure(r, l)
	if e != nil || s.Budget == 0 {
		return r, s, e
	}
	for i, m := range r.Messages {
		if s.Used < s.Budget {
			if m.Role == llm.RoleUser || i == 0 {
				r.Messages = r.Messages[i:]
				s, _ = contextmgr.Measure(r, l)
				return r, s, nil
			}
		}
		s.Used -= contextmgr.MessageTokens(m)
	}
	return r, s, contextmgr.ErrFull
}
