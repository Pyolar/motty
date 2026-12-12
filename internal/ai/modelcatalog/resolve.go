package modelcatalog

import (
	"encoding/json"
	"net/url"
	"strings"
)

type Overrides struct {
	Model
	Mapping   string
	MaxTokens int
}

func Provider(base, id string) string {
	u, _ := url.Parse(base)
	if u != nil {
		switch strings.ToLower(u.Hostname()) {
		case "api.openai.com":
			return "openai"
		case "api.anthropic.com":
			return "anthropic"
		case "api.deepseek.com":
			return "deepseek"
		case "openrouter.ai":
			return "openrouter"
		}
	}
	if base == "" {
		return id
	}
	return ""
}
func Resolve(c Catalog, provider, name string, v Overrides) Model {
	if v.Mapping != "" {
		provider, name, _ = strings.Cut(v.Mapping, "/")
	}
	m := c[provider].Models[name]
	if v.Limit.Context > 0 {
		m.Limit.Context = v.Limit.Context
	}
	if v.Limit.Input > 0 {
		m.Limit.Input = v.Limit.Input
	}
	if v.Limit.Output > 0 {
		m.Limit.Output = v.Limit.Output
	}
	if m.Limit.Context > 0 {
		if v.Limit.Input == 0 {
			m.Limit.Input = min(m.Limit.Input, m.Limit.Context)
		}
		if v.Limit.Output == 0 {
			m.Limit.Output = min(m.Limit.Output, m.Limit.Context)
		}
	}
	m.Cost.FromCatalog = m.Cost.Input != nil || m.Cost.Output != nil
	m.Cost.Manual = v.Cost.Input != nil || v.Cost.Output != nil || v.Cost.Read != nil || v.Cost.Write != nil
	m.Cost = withPrices(m.Cost, v.Cost)
	if m.Cost.Long != nil {
		r := withPrices(*m.Cost.Long, v.Cost)
		m.Cost.Long = &r
	}
	m.Cost.Tiers = append([]PriceTier(nil), m.Cost.Tiers...)
	for i, t := range m.Cost.Tiers {
		r := withPrices(Prices{Input: t.Input, Output: t.Output, Read: t.Read, Write: t.Write}, v.Cost)
		t.Input, t.Output, t.Read, t.Write = r.Input, r.Output, r.Read, r.Write
		m.Cost.Tiers[i] = t
	}
	return m
}

// Provider requires an unambiguous API endpoint. A custom gateway must opt in
// to another provider's limits and rates via an explicit mapping.
func (c Catalog) Provider(base, id string) string {
	if name := Provider(base, id); name != "" {
		return name
	}
	base = strings.TrimRight(base, "/")
	if base == "" {
		return ""
	}
	found := ""
	for key, p := range c {
		if strings.TrimRight(p.API, "/") == base {
			if found != "" {
				return ""
			}
			found = key
		}
	}
	return found
}

type PriceTier struct {
	Input, Output *json.Number
	Read          *json.Number `json:"cache_read"`
	Write         *json.Number `json:"cache_write"`
	Tier          struct {
		Type string
		Size int
	}
}

func (p Prices) At(tokens int) Prices {
	best := 0
	selected := Prices{}
	if p.Long != nil && tokens > 200000 {
		best = 200000
		selected = *p.Long
	}
	for _, t := range p.Tiers {
		if t.Tier.Type == "context" && t.Tier.Size > best && tokens > t.Tier.Size {
			best = t.Tier.Size
			selected = Prices{Input: t.Input, Output: t.Output, Read: t.Read, Write: t.Write}
		}
	}
	p.Long = nil
	p.Tiers = nil
	return withPrices(p, selected)
}
func withPrices(p, over Prices) Prices {
	if over.Input != nil {
		p.Input = over.Input
	}
	if over.Output != nil {
		p.Output = over.Output
	}
	if over.Read != nil {
		p.Read = over.Read
	}
	if over.Write != nil {
		p.Write = over.Write
	}
	return p
}
