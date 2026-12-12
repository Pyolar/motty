package workbench

import "testing"

func TestModelLimits(t *testing.T) {
	for _, c := range []struct {
		v, max, def, want int
		bad               bool
	}{{0, 128000, 4096, 4096, false}, {512, 1024, 0, 512, false}, {2048, 1024, 0, 0, true}, {-1, 0, 0, 0, true}, {0, 512, 4096, 512, false}} {
		got, err := resolveOutput(c.v, c.max, c.def)
		if got != c.want || (err != nil) != c.bad {
			t.Errorf("%+v got %d %v", c, got, err)
		}
	}
}
