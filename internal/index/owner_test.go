package index

import (
	"slices"
	"testing"
)

func TestOwnerKeepsTheNearestDeliveriesAndStopsOnCycles(t *testing.T) {
	parents := map[string]string{"child": "work", "work": "group", "loop": "loop"}
	in := map[string][]string{"work": {"one", "two"}, "group": {"three"}}
	for _, id := range []string{"child", "work", "loop"} {
		via, cps := Owner(id, func(id string) []string { return in[id] }, func(id string) string { return parents[id] })
		want := "work"
		if id == "loop" {
			want = ""
		}
		if via != want || !slices.Equal(cps, in[want]) {
			t.Errorf("owner of %s: %v via %q, want %v via %q", id, cps, via, in[want], want)
		}
	}
}
