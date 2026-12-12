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
	tab              int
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
	m, _ := s.modelLimits(p, a.modelName)
	old := a.meter.snap
	projection := contextmgr.Projection{Provider: p.ID, Anchor: old.Next, Preview: true}
	_, snap, _ := projection.Project(llm.Request{Model: a.modelName, Messages: a.meter.cp.Apply(a.history), MaxTokens: m.Limit.Output}, m.Limit, !a.noPrune, false)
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
		return fmt.Sprintf("%d%%", min(100, (max(used, 0)*100+window/2)/window))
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
	col := s.usageColor(pct)
	if s.ai.compacting() {
		arc(100, col)
		d.Canvas.RequestFrame()
		return
	}
	if pct < 0 {
		r.X += 5
		r.Y += 1
		d.Canvas.Label("?", r, gfx.TextStyle{Size: 10, Color: s.pal.muted})
		return
	}
	if v.Used > 0 && v.Window > 0 {
		arc(min(360, 360*float32(v.Used)/float32(v.Window)), col)
	}
}

func (s *State) usageColor(pct int) gfx.Color {
	switch {
	case pct >= 95:
		return s.pal.danger
	case pct >= 85:
		return gfx.RGB(235, 128, 30)
	case pct >= 70:
		return s.pal.warning
	default:
		return s.pal.accent
	}
}

func (m *aiMeter) show() {
	m.tab = 0
	m.expanded = false
	m.open = true
}

func (s *State) declareUsagePanel() {
	a := &s.ai
	if !a.meter.open {
		return
	}
	v := s.meterSnapshot()
	m := s.messages.AISettings
	labels := strings.Split(m.UsageLabels, "|")
	tabs := strings.Split(m.UsageTabs, "|")
	dlg := ui.Dialog(ui.DialogSpec{Title: m.UsageCommand, Description: a.modelName, Width: 452, Layer: dialogLayer, Scope: dialogScope, CloseID: hitAIUsageClose})
	dlg.Body(func() {
		ui.Column().FillWidth().Gap(14).Children(func() {
			ui.Choice(&a.meter.tab, []int{0, 1, 2}, func(i int) string { return tabs[i] }).FillWidth()
			gap := float32(9)
			if a.meter.tab == 1 {
				gap = 5
			}
			ui.Column().FillWidth().MinHeight(272).Gap(gap).Children(func() {
				if a.meter.tab == 2 {
					s.declareMeterPreferences(labels[14])
					return
				}
				var u llm.Usage
				for _, r := range a.meter.records {
					u = u.Add(r.Tokens)
				}
				row := func(k, value string) {
					ui.Row().FillWidth().Gap(10).Items(ui.Center).Children(func() {
						ui.Text(k).Color(s.pal.muted).Ellipsis().Grow(1).MinWidth(0).LineHeight(aiSizes.smallLine + 2)
						ui.Text(value).Weight(gfx.WeightMedium).Shrink(0).LineHeight(aiSizes.smallLine + 2)
					})
				}
				divider := func() { ui.Column().FillWidth().Height(1).Background(s.pal.line) }
				if a.meter.tab == 1 {
					for i, n := range []int{v.System, v.Tools, v.Messages, v.Results, v.Summary} {
						row(labels[i+3], groupDigits(n))
					}
					if v.Measured > 0 {
						row(labels[15], groupDigits(v.Measured))
						row(labels[16], groupDigits(v.Used-v.Measured))
					}
					divider()
					for i, n := range []int{u.InputTokens, u.OutputTokens, u.CacheReadTokens, u.CacheWriteTokens} {
						row(labels[i+8], groupDigits(n))
					}
					if !a.hideCost && len(a.meter.records) > 0 {
						divider()
						s.declareModelCosts(row)
					}
					return
				}
				ui.Column().FillWidth().Pad(14).Gap(10).Radius(radius.control).Background(s.pal.surfaceSoft).Children(func() {
					ui.Row().FillWidth().Items(ui.Center).Gap(10).Children(func() {
						ui.Icon(lucideIcons[iconGauge]).Size(16, 16).Color(s.pal.muted)
						ui.Text(labels[0]).Grow(1)
						ui.Text(usageRatio(v.Used, v.Window)).FontSize(aiSizes.title + 4).Weight(gfx.WeightSemibold)
					})
					window, budget := "—", "—"
					if v.Window > 0 {
						window, budget = groupDigits(v.Window), groupDigits(v.Budget)
						ui.Slot().Height(6).FillWidth().Label(labels[0]).Draw(func(d *ui.DrawContext) {
							track := d.Rect
							d.Canvas.Rounded(track, 3, withAlpha(s.pal.muted, 0.24))
							if v.Used > 0 {
								track.Width = min(track.Width, max(3, track.Width*float32(v.Used)/float32(v.Window)))
								d.Canvas.Rounded(track, min(track.Width/2, 3), s.usageColor(usagePercent(v.Used, v.Window)))
							}
						})
					}
					row(labels[1], groupDigits(v.Used)+" / "+window)
					row(labels[2], budget)
				})
				row(labels[12], groupDigits(u.InputTokens+u.OutputTokens))
				if !a.hideCost {
					row(labels[13], s.costText(a.meter.records))
				}
				if cp := a.meter.cp; cp.Count > 0 {
					divider()
					row(s.compactText(8), fmt.Sprintf("%d · %s tokens", cp.Times, groupDigits(cp.Released)))
					icon := iconChevronRight
					if a.meter.expanded {
						icon = iconChevronDown
					}
					if ui.Button(s.compactText(9)).Icon(lucideIcons[icon]).Small().Ghost().Clicked() {
						a.meter.expanded = !a.meter.expanded
					}
					if a.meter.expanded {
						ui.Paragraph(cp.Summary, 8).Color(s.pal.muted)
					}
				}
			})
		})
	})
	dlg.Footer(func() {
		if ui.Button(s.compactText(0)).Icon(lucideIcons[iconChevronsCollapse]).Secondary().Disabled(a.compacting()).Clicked() {
			a.meter.open = false
			ui.After(s.requestAICompact)
		}
		if ui.Button(m.UsageDone).Clicked() {
			a.meter.open = false
		}
	})
	if dlg.Dismissed() {
		a.meter.open = false
	}
}

func (s *State) declareModelCosts(row func(string, string)) {
	byModel := map[string][]usage.Record{}
	var keys []string
	for _, r := range s.ai.meter.records {
		k := r.Provider + " / " + r.Model
		if _, ok := byModel[k]; !ok {
			keys = append(keys, k)
		}
		byModel[k] = append(byModel[k], r)
	}
	sort.Strings(keys)
	for _, k := range keys {
		records := byModel[k]
		row(k, s.costText(records))
		if len(keys) == 1 {
			p := records[len(records)-1].Prices
			source := "—"
			switch {
			case p.FromCatalog && p.Manual:
				source = "models.dev + " + s.compactText(15)
			case p.FromCatalog:
				source = "models.dev"
			case p.Manual:
				source = s.compactText(15)
			}
			row(s.compactText(14), source)
		}
	}
}

func (s *State) declareMeterPreferences(costLabel string) {
	a := &s.ai
	toggle := func(label, key string, setting *bool, invert bool) {
		ui.Row().FillWidth().Height(50).Items(ui.Center).Gap(10).Children(func() {
			ui.Text(label).Grow(1).Ellipsis()
			on := s.pageFlag(*setting != invert)
			if ui.Switch(on, "").Label(label).Small().Shrink(0).Changed() {
				value := *on != invert
				ui.After(func() {
					*setting = value
					if setting == &a.cacheOutput && !value && a.outputs != nil {
						a.outputs.Clear()
						a.outputs = nil
					}
					if a.store != nil {
						_ = a.store.SetSetting(key, fmt.Sprint(value))
					}
					if setting == &a.noPrune {
						s.updateAIMeter()
					}
				})
			}
		})
	}
	toggle(s.compactText(11), "ai.no_compact", &a.noCompact, true)
	toggle(s.compactText(10), "ai.no_prune", &a.noPrune, true)
	toggle(s.compactText(16), "ai.cache_output", &a.cacheOutput, false)
	toggle(costLabel, "ai.hide_cost", &a.hideCost, true)
}
