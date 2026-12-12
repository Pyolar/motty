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
	price := func(dst **json.Number, val *json.Number) {
		if val != nil {
			*dst = val
		}
	}
	price(&m.Cost.Input, v.Cost.Input)
	price(&m.Cost.Output, v.Cost.Output)
	price(&m.Cost.Read, v.Cost.Read)
	price(&m.Cost.Write, v.Cost.Write)
	return m
}
