package history

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func TestMergeNeedsSeveralEarlierItems(t *testing.T) {
	a := modelOf(t, "pmo 2\n\n== old\nkind: issue\n\n== kept\nkind: issue\n")
	b := modelOf(t, "pmo 2\n\n== kept\nkind: issue\n\nwas: old\n")
	c := modelOf(t, "pmo 2\n\n== kept\nkind: issue\n\nwas: old\n\npriority: P1\n")
	d := modelOf(t, "pmo 2\n\n== new\nkind: issue\n\nwas: old\nwas: kept\n\npriority: P1\n")
	for _, step := range []struct {
		before, after *store.Model
		id, want      string
	}{
		{a, b, "kept", "merged kept (-) and old (-) into kept (-)"},
		{b, c, "kept", "priority - → P1"},
		{c, d, "new", "renamed from kept"},
		// There is no way to tell which original item kept its fields.
		{a, d, "new", "merged kept (-) and old (-) into new (-)"},
	} {
		got := wordsOf(NewPair(step.before, step.after, "delivers").Item(step.id))
		if got != step.want {
			t.Errorf("got %q, want %q", got, step.want)
		}
	}
}
