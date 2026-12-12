package modelcatalog

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestCatalogRefresh(t *testing.T) {
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) > 1 {
			fmt.Fprint(w, "broken")
			return
		}
		fmt.Fprint(w, `{"openai":{"models":{"m":{"limit":{"context":128000,"output":4096},"cost":{"input":1.25}}}}}`)
	}))
	defer s.Close()
	c := New(t.TempDir())
	c.url = s.URL
	for i, force := range []bool{false, false, true} {
		d, e := c.Refresh(context.Background(), force)
		if (e != nil) != (i == 2) || d["openai"].Models["m"].Limit.Context != 128000 {
			t.Fatal(d, e)
		}
	}
	if hits.Load() != 2 {
		t.Fatal(hits.Load())
	}
}
