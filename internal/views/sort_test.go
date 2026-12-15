package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func ids(rows []index.Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.ID
	}
	return out
}

// A missing value comes last whichever way a key sorts, and rows equal on every key keep their order.
func TestASortPutsAMissingValueLastBothWays(t *testing.T) {
	rows := []index.Row{{ID: "a", Priority: "P2"}, {ID: "b"}, {ID: "c", Priority: "P0"}, {ID: "d", Priority: "P2"}}
	for _, c := range []struct {
		words []string
		want  []string
	}{
		{[]string{"priority"}, []string{"c", "a", "d", "b"}},
		{[]string{"-priority"}, []string{"a", "d", "c", "b"}},
		{[]string{"-priority", "-id"}, []string{"d", "a", "c", "b"}},
	} {
		keys, err := ParseSort(c.words)
		if err != nil {
			t.Fatal(err)
		}
		got := slices.Clone(rows)
		SortRows(preset.V1, keys, got)
		if !slices.Equal(ids(got), c.want) {
			t.Errorf("%v: %v, want %v", c.words, ids(got), c.want)
		}
	}
	if _, err := ParseSort([]string{"nope"}); err == nil {
		t.Errorf("an unknown key sorted")
	}
}
