package workbench

import (
	"fmt"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"motty/internal/ai/contextmgr"
	"motty/internal/ai/llm"
	"motty/internal/ai/usage"
	"sort"
	"strings"
)

type aiMeter struct {
	navigated        bool
	cp               contextmgr.Checkpoint
	job              *compactJob
	queued, expanded bool
	snap             contextmgr.Snapshot
	records          []usage.Record
	persisted        int
	selected         int
	dismissed        string
	open             bool
}

func usagePercent(n, window int) int {
	if window <= 0 {
		return -1
	}
	return min(100, n*100/window)
}
func (s *State) updateAIMeter() {
	a := &s.ai
	p, ok := s.aiProviderByID(a.modelProvider)
	if !ok {
		return
	}
	m, n, _ := s.modelLimits(p, a.modelName)
	old := a.meter.snap
	projection := contextmgr.Projection{Provider: p.ID, Anchor: old.Next, Preview: true}
	_, snap, _ := projection.Project(llm.Request{Model: a.modelName, Messages: a.meter.cp.Apply(a.history), MaxTokens: n}, m.Limit, !a.noPrune, false)
	if snap.Measured > 0 {
		snap.Next = old.Next
	} else if old.Model == snap.Model && (old.Next == nil || old.Next.Provider == p.ID) {
		snap.System = old.System
		snap.Tools = old.Tools
	}
	snap.Summary = min(snap.Messages, contextmgr.Tokens(a.meter.cp.Summary))
	snap.Messages -= snap.Summary
	if snap.Measured == 0 {
		snap.Used = snap.Total()
	}
	a.meter.snap = snap
}
func (s *State) flushUsage() {
	a := &s.ai
	m := &a.meter
	if !a.settings.keepHistory || a.store == nil || a.conv == 0 {
		return
	}
	for m.persisted < len(m.records) {
		if e := a.store.RecordUsage(a.conv, m.records[m.persisted]); e != nil {
			a.notice = e.Error()
			return
		}
		m.persisted++
	}
}
func (s *State) restoreUsage() {
	a := &s.ai
	a.meter = aiMeter{}
	a.meter.cp, _ = a.store.Checkpoint(a.conv)
	rr, e := a.store.Usage(a.conv)
	if e != nil {
		a.notice = e.Error()
		return
	}
	a.meter.persisted = len(rr)
	a.meter.records = rr
	for _, r := range rr {
		a.totalUsage = a.totalUsage.Add(r.Tokens)
		if r.Provider == a.modelProvider && r.Model == a.modelName && r.Kind != "compact" {
			a.meter.snap = r.Context
		}
	}
	s.updateAIMeter()
}
func (s *State) costText(records []usage.Record) string {
	if len(records) == 0 {
		return "—"
	}
	var total int64
	complete := true
	for _, r := range records {
		total += r.NanoUSD
		complete = complete && r.Complete
	}
	if !complete && total == 0 {
		return "—"
	}
	label := fmt.Sprintf("≈ $%.4f", float64(total)/1e9)
	if !complete {
		label += " · " + s.messages.AISettings.UsagePartial
	}
	return label
}
func (s *State) meterSnapshot() contextmgr.Snapshot {
	a := &s.ai
	v := a.meter.snap
	for _, att := range a.attachments {
		switch {
		case att.upload:
			v.Messages += 64
		case len(att.file.Image.Data) > 0:
			v.Messages += 2048
		default:
			v.Messages += contextmgr.Tokens(att.file.Text) + 12
		}
	}
	if a.input.RuneCount() > 0 && len(a.commands()) == 0 {
		v.Messages += 4 + contextmgr.Tokens(a.input.String())
	}
	v.Used += v.Messages - a.meter.snap.Messages
	return v
}
func (a *aiState) compacting() bool { return a.meter.job != nil || a.run != nil && a.run.compacting }

func usageRatio(used, window int) string {
	switch {
	case window <= 0:
		return "—"
	case used > 0 && used*100 < window:
		return "<1%"
	case used < window && used*100 > 99*window:
		return ">99%"
	default:
		return fmt.Sprintf("%d%%", usagePercent(max(used, 0), window))
	}
}
func (s *State) usageHint() string {
	v := s.meterSnapshot()
	labels := strings.Split(s.messages.AISettings.UsageLabels, "|")
	hint := s.messages.AISettings.UsageCommand + " · " + usageRatio(v.Used, v.Window)
	if v.Window > 0 {
		hint += fmt.Sprintf("\n%s / %s tokens · %s %s", groupDigits(v.Used), groupDigits(v.Window), s.compactText(13), usageRatio(v.Window-v.Used, v.Window))
	}
	if !s.ai.hideCost && len(s.ai.meter.records) > 0 {
		hint += "\n" + labels[13] + " " + s.costText(s.ai.meter.records)
	}
	return hint
}
func (s *State) declareUsageRing() {
	ui.Slot().Size(24, 24).Shrink(0).HitWith(hitAIUsage, "/usage", gfx.HitOptions{Role: gfx.RoleButton, Hint: s.usageHint()}).Draw(s.paintUsageRing)
}
func (s *State) paintUsageRing(d *ui.DrawContext) {
	v := s.meterSnapshot()
	pct := usagePercent(v.Used, v.Window)
	r := gfx.Rect{X: d.Rect.X + 4, Y: d.Rect.Y + 4, Width: 16, Height: 16}
	arc := func(angle float32, col gfx.Color) {
		b := d.Canvas.PathBuilder()
		start := float32(-90)
		if s.ai.compacting() && angle < 360 {
			start += float32(s.now().Seconds() * 360)
		}
		b.Arc(8, 8, 7, start, angle)
		d.Canvas.DrawPath(b.Path(16, 16), r, gfx.PathStyle{Stroke: col, StrokeWidth: 2, Cap: gfx.CapRound})
	}
	arc(360, s.pal.line)
	col := s.pal.accent
	if s.ai.compacting() {
		arc(100, col)
		d.Canvas.RequestFrame()
		return
	}
	switch {
	case pct < 0:
		r.X += 5
		r.Y += 1
		d.Canvas.Label("?", r, gfx.TextStyle{Size: 10, Color: s.pal.muted})
		return
	case pct >= 95:
		col = s.pal.danger
	case pct >= 85:
		col = gfx.RGB(235, 128, 30)
	case pct >= 70:
		col = gfx.RGB(210, 168, 20)
	}
	if v.Used > 0 && v.Window > 0 {
		arc(min(360, 360*float32(v.Used)/float32(v.Window)), col)
	}
}
func (s *State) declareUsagePanel() {
	a := &s.ai
	if !a.meter.open {
		return
	}
	v := s.meterSnapshot()
	labels := strings.Split(s.messages.AISettings.UsageLabels, "|")
	dlg := ui.Dialog(ui.DialogSpec{Title: s.messages.AISettings.UsageCommand, Description: a.modelName, Width: 420, Layer: dialogLayer, Scope: dialogScope, CloseID: hitAIUsageClose})
	dlg.Body(func() {
		ui.Column().FillWidth().Gap(5).Children(func() {
			row := func(k, v string) {
				ui.Row().FillWidth().Gap(8).Children(func() { ui.Text(k).Ellipsis().Grow(1); ui.Text(v).Color(s.pal.text) })
			}
			nums := []int{v.Used, v.Window, v.Budget, v.System, v.Tools, v.Messages, v.Results, v.Summary}
			for i, n := range nums {
				value := groupDigits(n)
				if n == 0 && (i == 1 || i == 2) {
					value = "—"
				}
				row(labels[i], value)
			}
			if v.Measured > 0 {
				row(labels[15], groupDigits(v.Measured))
				row(labels[16], groupDigits(v.Used-v.Measured))
			}
			var u llm.Usage
			byModel := map[string][]usage.Record{}
			for _, r := range a.meter.records {
				u = u.Add(r.Tokens)
				k := r.Provider + " / " + r.Model
				byModel[k] = append(byModel[k], r)
			}
			for i, n := range []int{u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens, u.InputTokens + u.OutputTokens} {
				row(labels[i+8], groupDigits(n))
			}
			if !a.hideCost {
				row(labels[13], s.costText(a.meter.records))
				var keys []string
				for k := range byModel {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				for _, k := range keys {
					row(k, s.costText(byModel[k]))
					if len(byModel) == 1 {
						r := byModel[k][len(byModel[k])-1]
						source := "—"
						if r.Prices.FromCatalog {
							source = "models.dev"
						}
						if r.Prices.Manual {
							if r.Prices.FromCatalog {
								source += " + " + s.compactText(15)
							} else {
								source = s.compactText(15)
							}
						}
						row(s.compactText(14), source)
					}
				}
			}
			if cp := a.meter.cp; cp.Count > 0 {
				row(s.compactText(8), fmt.Sprintf("%d · %s tokens", cp.Times, groupDigits(cp.Released)))
				if ui.Button(s.compactText(9)).Secondary().Clicked() {
					a.meter.expanded = !a.meter.expanded
				}
				if a.meter.expanded {
					ui.Paragraph(cp.Summary, 8)
				}
			}
			if ui.Checkbox(&a.cacheOutput, s.compactText(16)).Changed() {
				ui.After(func() {
					if !a.cacheOutput && a.outputs != nil {
						a.outputs.Clear()
						a.outputs = nil
					}
					if a.store != nil {
						_ = a.store.SetSetting("ai.cache_output", fmt.Sprint(a.cacheOutput))
					}
				})
			}
			if ui.Checkbox(&a.noPrune, s.compactText(10)).Changed() {
				ui.After(func() {
					if a.store != nil {
						_ = a.store.SetSetting("ai.no_prune", fmt.Sprint(a.noPrune))
					}
				})
			}
			if ui.Checkbox(&a.noCompact, s.compactText(11)).Changed() {
				ui.After(func() {
					if a.store != nil {
						_ = a.store.SetSetting("ai.no_compact", fmt.Sprint(a.noCompact))
					}
				})
			}
			if ui.Checkbox(&a.hideCost, labels[14]).Changed() {
				ui.After(func() {
					if a.store != nil {
						_ = a.store.SetSetting("ai.hide_cost", fmt.Sprint(a.hideCost))
					}
				})
			}
		})
	})
	dlg.Footer(func() {
		if ui.Button(s.compactText(0)).Secondary().Clicked() {
			a.meter.open = false
			ui.After(s.requestAICompact)
		}
		if ui.Button("OK").Clicked() {
			a.meter.open = false
		}
	})
	if dlg.Dismissed() {
		a.meter.open = false
	}
}
