package agent

import (
	"context"
	"errors"
	"motty/internal/ai/contextmgr"
	"motty/internal/ai/llm"
	"strings"
)

// PreflightError means the user's first request never reached the provider.
type PreflightError struct{ Cause error }

func (e *PreflightError) Error() string { return e.Cause.Error() }
func (e *PreflightError) Unwrap() error { return e.Cause }
func thresholds(s contextmgr.Snapshot) (bool, bool) {
	return s.Budget > 0 && s.Used*100 >= 70*s.Budget, s.Budget > 0 && s.Used*100 >= 85*s.Budget
}
func isOverflow(err error) bool {
	var httpErr *llm.HTTPError
	if !errors.As(err, &httpErr) || (httpErr.StatusCode != 400 && httpErr.StatusCode != 413 && httpErr.StatusCode != 422) {
		return false
	}
	msg := strings.ToLower(httpErr.Body)
	for _, m := range []string{"context_length_exceeded", "maximum context length", "prompt is too long", "exceeds the context window", "context window exceeded"} {
		if strings.Contains(msg, m) {
			return true
		}
	}
	return false
}

// requestView is local to one Run. Only its durable prefix may be summarized.
// The live suffix always contains the current question and complete tool groups.
type requestView struct {
	checkpoint contextmgr.Checkpoint
	attempted  bool
}

func (v *requestView) prepare(ctx context.Context, cfg Config, r llm.Request, base int, emergency bool) (llm.Request, contextmgr.Snapshot, error) {
	original := r.Messages
	r.Messages = v.checkpoint.Apply(original)
	r, snap, e := contextmgr.Project(r, cfg.Limits, cfg.AutoPrune, emergency)
	if e != nil {
		return r, snap, e
	}
	_, compact := thresholds(snap)
	if cfg.AutoCompact && (compact || emergency) && !v.attempted && contextmgr.RecentStart(original[:base]) > v.checkpoint.Count {
		v.attempted = true
		cp, err := Compact(ctx, cfg, original[:base], v.checkpoint)
		if err != nil {
			if !emergency && ctx.Err() == nil && snap.Used < snap.Budget {
				return r, snap, nil
			}
			return r, snap, err
		}
		if ctx.Err() != nil {
			return r, snap, ctx.Err()
		}
		if cfg.OnCheckpoint != nil {
			if err = cfg.OnCheckpoint(cp); err != nil {
				return r, snap, err
			}
		}
		v.checkpoint = cp
		r.Messages = original
		return v.prepare(ctx, cfg, r, base, false)
	}
	if emergency || snap.Budget > 0 && snap.Used >= snap.Budget {
		return r, snap, contextmgr.ErrFull
	}
	return r, snap, nil
}
