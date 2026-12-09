package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
)

// A search ranks the items the same with tables made ahead and with tables made at the time, by words and by runs
// of a language without spaces, and gives items of the same rank in the order of their IDs.
func TestSearchTables(t *testing.T) {
	rows := []index.Row{{ID: "cat", Title: "Merge the docs"}, {ID: "ant", Title: "Other", Summary: "merge here"},
		{ID: "bee", Title: "合并 docs"}, {ID: "dog", Title: "Nothing"}}
	bodies := map[string]string{"dog": "a merge in the body", "bee": "合并 merge"}
	for text, want := range map[string][]string{
		"merge":        {"cat", "ant", "bee", "dog"},
		"合并":           {"bee"},
		"merge 合并":     {"bee"},
		"nothing else": nil,
	} {
		ahead := StartSearch()
		got, err := search(rows, bodies, parseQuery(text), ahead)
		ahead.Close()
		if err != nil {
			t.Fatal(err)
		}
		now, err := search(rows, bodies, parseQuery(text), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, now) || !slices.Equal(got, want) {
			t.Errorf("%q: ahead %v, now %v, want %v", text, got, now, want)
		}
	}
}
