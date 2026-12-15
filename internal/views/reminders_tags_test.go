package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func TestTagWordsNameTheWordsOfThePresetAndTheCloseTags(t *testing.T) {
	t.Parallel()
	rows := []index.Row{
		{ID: "a", Kind: "feature", Tags: []string{"file-form", "cp1", "doc"}},
		{ID: "b", Kind: "feature", Tags: []string{"file-format", "cp2"}},
		{ID: "c", Kind: "bug", Tags: []string{"Bug", "ui"}},
	}
	w := newTagWords(preset.V1, rows)
	for _, c := range []struct {
		row           index.Row
		preset, close []string
	}{
		{rows[0], []string{"doc, a kind"}, []string{"file-form near file-format"}},
		{rows[1], nil, []string{"file-format near file-form"}},
		{rows[2], []string{"Bug, a kind"}, nil},
	} {
		if got := w.presetOf(c.row); !slices.Equal(got, c.preset) {
			t.Errorf("%s: words of the preset %v, want %v", c.row.ID, got, c.preset)
		}
		if got := w.nearOf(c.row); !slices.Equal(got, c.close) {
			t.Errorf("%s: close tags %v, want %v", c.row.ID, got, c.close)
		}
	}
	rules, others := w.tagRules()
	if len(rules) != 2 || rules[0].test(rows[1]) || !rules[1].test(rows[1]) || others[remindNearTag] == nil {
		t.Errorf("the rules of the tags: %d, %v", len(rules), others)
	}
}
