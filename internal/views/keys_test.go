package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// A key compares its values by its type: a number of the tree part by part, a measure by the number it starts with,
// a word of the preset in its order, and text by bytes.
func TestAKeyComparesByItsType(t *testing.T) {
	p := preset.V1
	for _, c := range []struct {
		key, a, b string
		want      int
	}{
		{"number", "2.9", "2.10", -1},
		{"number", "2", "2.1", -1},
		{"value", "9 ms", "12 ms", -1},
		{"value", "12 ms", "all docs current", -1},
		{"priority", "P0", "P2", -1},
		{"status", "verified", "idea", 1},
		{"title", "Zebra", "apple", -1},
		{"open_waits", "10", "9", 1},
		{"wait_cycle", "false", "true", -1},
	} {
		k, ok := RowKeyOf(c.key)
		if !ok {
			t.Fatalf("no key %s", c.key)
		}
		if got := k.compareValue(p, c.a, c.b); got != c.want {
			t.Errorf("%s: %q against %q gave %d, want %d", c.key, c.a, c.b, got, c.want)
		}
	}
}

// A list field gives each of its values, a field with no value gives none, and tag is the name of tags in a filter.
func TestAKeyGivesTheValuesOfARow(t *testing.T) {
	k, ok := RowKeyOf("tag")
	if !ok || k.Name != "tags" {
		t.Fatalf("tag: %+v %v", k, ok)
	}
	if got := k.Values(index.Row{Tags: []string{"ui", "cli"}}); len(got) != 2 || got[1] != "cli" {
		t.Errorf("tags: %v", got)
	}
	if pr, _ := RowKeyOf("priority"); len(pr.Values(index.Row{})) != 0 {
		t.Errorf("a missing priority has a value")
	}
	if _, ok := RowKeyOf("count"); ok {
		t.Errorf("count is no key of a row")
	}
}
