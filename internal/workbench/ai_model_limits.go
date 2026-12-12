package workbench

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"motty/internal/ai/llm"
	"motty/internal/ai/modelcatalog"
	"motty/internal/ai/store"
)

type aiCatalog struct {
	cache                 *modelcatalog.Cache
	data                  modelcatalog.Catalog
	busy, offline, failed bool
	last                  time.Time
}
type aiLimitsForm struct {
	tab     int
	values  [9]text.Editor
	fields  [9]ui.Field
	invalid bool
}

func (s *State) refreshAICatalog(force bool) {
	c := &s.ai.catalog
	if !force && s.options.Post == nil {
		return
	}
	if c.busy || (!force && time.Since(c.last) < 24*time.Hour) {
		return
	}
	if c.cache == nil {
		path := s.options.AIStorePath
		if path == "" {
			path = s.options.StatePath
		}
		if path == "" {
			return
		}
		c.cache = modelcatalog.New(filepath.Dir(path))
	}
	c.busy = true
	cache := c.cache
	offline := c.offline
	invalidate := s.options.Invalidate
	go func() {
		var d modelcatalog.Catalog
		var e error
		if offline {
			d, e = cache.Offline()
		} else {
			d, e = cache.Refresh(context.Background(), force)
		}
		s.aiPostWithInvalidator(func(st *State) {
			c := &st.ai.catalog
			c.busy = false
			c.failed = e != nil && !offline
			if e == nil {
				c.last = time.Now()
			}
			if d != nil {
				c.data = d
				st.updateAIMeter()
			}
		}, invalidate)
	}()
}

func resolveOutput(v, cap, def int) (int, error) {
	if v < 0 || cap < 0 || cap > 0 && v > cap {
		return 0, errors.New("invalid output limit")
	}
	if v > 0 {
		return v, nil
	}
	if cap > 0 {
		return min(cap, def), nil
	}
	return def, nil
}
func (s *State) modelLimits(p store.Provider, name string) (modelcatalog.Model, int, error) {
	if s.ai.store == nil || store.IsCLIKind(p.Kind) {
		return modelcatalog.Model{}, 0, nil
	}
	v, e := s.ai.store.Overrides(p.ID, name)
	if e != nil {
		return modelcatalog.Model{}, 0, e
	}
	return s.effectiveLimits(p, name, v)
}
func (s *State) effectiveLimits(p store.Provider, name string, v modelcatalog.Overrides) (modelcatalog.Model, int, error) {
	m := modelcatalog.Resolve(s.ai.catalog.data, s.ai.catalog.data.Provider(p.BaseURL, p.ID), name, v)
	def := 0
	if v.Limit.Output > 0 {
		def = v.Limit.Output
	}
	if p.Kind == store.KindAnthropic && m.Limit.Output > 0 {
		def = llm.AnthropicDefaultOutput(s.aiEffectiveReasoningEffort())
	}
	if m.Limit.Context > 0 && v.MaxTokens == 0 && def >= m.Limit.Context {
		def = m.Limit.Context / 4
	}
	n, e := resolveOutput(v.MaxTokens, m.Limit.Output, def)
	if m.Limit.Context > 0 && (n >= m.Limit.Context || m.Limit.Input > m.Limit.Context || m.Limit.Output > m.Limit.Context) {
		e = errors.New("invalid context limit")
	}
	return m, n, e
}

func valuesOf(v modelcatalog.Overrides) (a [9]string) {
	for i, n := range []int{v.Limit.Context, v.Limit.Input, v.Limit.Output, v.MaxTokens} {
		if n > 0 {
			a[i] = strconv.Itoa(n)
		}
	}
	for i, n := range []*json.Number{v.Cost.Input, v.Cost.Output, v.Cost.Read, v.Cost.Write} {
		if n != nil {
			a[4+i] = n.String()
		}
	}
	a[8] = v.Mapping
	return
}
func (s *State) openLimits(p store.Provider, name string) {
	f := &s.ai.cfg.limits
	*f = aiLimitsForm{}
	if s.ai.store == nil {
		return
	}
	v, e := s.ai.store.Overrides(p.ID, name)
	if e != nil {
		f.invalid = true
		return
	}
	for i, val := range valuesOf(v) {
		f.values[i].Insert(val)
	}
}
func (f *aiLimitsForm) parse() (v modelcatalog.Overrides, ok bool) {
	for i, d := range []*int{&v.Limit.Context, &v.Limit.Input, &v.Limit.Output, &v.MaxTokens} {
		raw := strings.TrimSpace(f.values[i].String())
		if raw == "" {
			continue
		}
		n, e := strconv.Atoi(raw)
		if e != nil || n <= 0 || n > 1<<30 {
			return v, false
		}
		*d = n
	}
	for i, d := range []**json.Number{&v.Cost.Input, &v.Cost.Output, &v.Cost.Read, &v.Cost.Write} {
		raw := strings.TrimSpace(f.values[4+i].String())
		if raw == "" {
			continue
		}
		n := json.Number(raw)
		x, e := n.Float64()
		if e != nil || x < 0 || !json.Valid([]byte(raw)) {
			return v, false
		}
		*d = &n
	}
	v.Mapping = strings.TrimSpace(f.values[8].String())
	if v.Mapping != "" {
		a, b, _ := strings.Cut(v.Mapping, "/")
		if a == "" || b == "" {
			return v, false
		}
	}
	return v, true
}

func (s *State) declareLimits() {
	cfg := &s.ai.cfg
	f := &cfg.limits
	c := &s.ai.catalog
	labels := strings.Split(s.messages.AISettings.ContextLabels, "|")
	p, _ := s.aiProviderByID(cfg.reasoningProviderID)
	v, _ := f.parse()
	auto := modelcatalog.Resolve(c.data, c.data.Provider(p.BaseURL, p.ID), cfg.reasoningModelName, modelcatalog.Overrides{Mapping: v.Mapping})
	hints := valuesOf(modelcatalog.Overrides{Model: auto})
	hints[8] = "provider/model"
	ui.Column().FillWidth().Gap(10).Children(func() {
		indices := []int{8, 0, 1, 2, 3}
		if f.tab == 2 {
			indices = []int{4, 5, 6, 7}
		}
		for _, i := range indices {
			ui.Row().FillWidth().Gap(6).Items(ui.Center).Children(func() {
				ui.Text(labels[i]).Width(148).Color(s.pal.muted)
				field := &f.fields[i]
				field.Bind(&f.values[i])
				hint := hints[i]
				if hint == "" {
					hint = s.messages.AISettings.ContextAuto
				}
				ui.TextField(field, labels[i], hint, ui.WithID(hitAIModelLimit.At(i))).FillWidth().Height(30)
				if f.values[i].RuneCount() == 0 {
					ui.Slot().Size(30, 30).Shrink(0)
				} else if ui.Button(s.messages.AISettings.ContextReset+" · "+labels[i]).Icon(lucideIcons[iconRefresh]).IconOnly().Ghost().Size(30, 30).Shrink(0).Tooltip(s.messages.AISettings.ContextReset).Clicked() {
					f.values[i] = text.Editor{}
				}
			})
		}
		ui.Column().FillWidth().Height(1).Background(s.pal.line)
		ui.Row().FillWidth().Gap(8).Items(ui.Center).Children(func() {
			if ui.Switch(&c.offline, labels[9]).Small().Changed() {
				ui.After(func() {
					if s.ai.store != nil {
						_ = s.ai.store.SetSetting("catalog_offline", strconv.FormatBool(c.offline))
						c.last = time.Time{}
					}
					s.refreshAICatalog(false)
				})
			}
			if !c.offline && ui.Button("models.dev").Icon(lucideIcons[iconRefresh]).Small().Ghost().Disabled(c.busy).Clicked() {
				ui.After(func() { s.refreshAICatalog(true) })
			}
			if c.busy {
				ui.Spinner().Size(14, 14)
			} else if c.failed {
				ui.Text(labels[10]).Color(s.pal.warning)
			}
		})
		ui.Paragraph(labels[11], 2).FontSize(aiSizes.small).Color(s.pal.muted)
	})
}
