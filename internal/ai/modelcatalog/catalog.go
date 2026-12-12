// Package modelcatalog downloads public model metadata without provider credentials.
package modelcatalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Limits struct{ Context, Input, Output int }
type Prices struct {
	FromCatalog, Manual bool
	Tiers               []PriceTier `json:"tiers,omitempty"`
	Input, Output       *json.Number
	Read                *json.Number `json:"cache_read"`
	Write               *json.Number `json:"cache_write"`
	Long                *Prices      `json:"context_over_200k,omitempty"`
}
type Model struct {
	Limit Limits
	Cost  Prices
}
type Catalog map[string]struct {
	API    string
	Models map[string]Model
}
type Cache struct {
	mu        sync.Mutex
	path, url string
	data      Catalog
	updated   time.Time
}

func New(dir string) *Cache {
	return &Cache{path: filepath.Join(dir, "models-dev.json"), url: "https://models.dev/api.json"}
}

func decode(b []byte) (Catalog, error) {
	var c Catalog
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if len(c) == 0 {
		return nil, errors.New("empty catalog")
	}
	for _, p := range c {
		for id, m := range p.Models {
			if m.Limit.Context < 0 || m.Limit.Input < 0 || m.Limit.Output < 0 {
				delete(p.Models, id)
			}
		}
	}
	return c, nil
}

func (c *Cache) Refresh(ctx context.Context, force bool) (Catalog, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.data == nil {
		if st, e := os.Stat(c.path); e == nil && st.Size() <= 32<<20 {
			if b, e := os.ReadFile(c.path); e == nil {
				c.data, _ = decode(b)
				c.updated = st.ModTime()
			}
		}
	}
	if !force && c.data != nil && time.Since(c.updated) < 24*time.Hour {
		return c.data, nil
	}
	req, e := http.NewRequestWithContext(ctx, "GET", c.url, nil)
	if e != nil {
		return c.data, e
	}
	resp, e := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if e != nil {
		return c.data, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return c.data, fmt.Errorf("models.dev: %s", resp.Status)
	}
	const maxBytes = 32 << 20
	b, e := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if e != nil {
		return c.data, e
	}
	if len(b) > maxBytes {
		return c.data, errors.New("catalog too large")
	}
	d, e := decode(b)
	if e != nil {
		return c.data, e
	}
	c.data = d
	c.updated = time.Now()
	dir := filepath.Dir(c.path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return d, e
	}
	f, e := os.CreateTemp(dir, ".models-*")
	if e != nil {
		return d, e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	closeErr := f.Close()
	if e != nil {
		return d, e
	}
	if closeErr != nil {
		return d, closeErr
	}
	return d, os.Rename(f.Name(), c.path)
}

// Offline reads the last valid cache, including expired data, without HTTP.
func (c *Cache) Offline() (Catalog, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.data != nil {
		return c.data, nil
	}
	st, e := os.Stat(c.path)
	if e != nil {
		return nil, e
	}
	if st.Size() > 32<<20 {
		return nil, errors.New("catalog too large")
	}
	b, e := os.ReadFile(c.path)
	if e != nil {
		return nil, e
	}
	c.data, e = decode(b)
	if e == nil {
		c.updated = st.ModTime()
	}
	return c.data, e
}
