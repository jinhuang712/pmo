package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestEvidenceReadsOnlyRequestedProofs(t *testing.T) {
	m := store.New()
	for _, id := range []string{"one", "two", "other"} {
		m.Put(&store.Item{ID: id, Kind: "task", Title: id, Proof: "docs/" + id + ".md"})
	}
	x := buildIndex(t, m)
	var calls int
	src := FactSource{At: Folder{Dir: t.TempDir(), Held: func(paths []string) (map[string]bool, bool) {
		calls++
		if !slices.Equal(paths, []string{"docs/one.md", "docs/two.md"}) {
			t.Errorf("asked for %v", paths)
		}
		return map[string]bool{"docs/one.md": true}, true
	}}}
	rows := []index.Row{{ID: "one", Proof: m.Items["one"].Proof}, {ID: "two", Proof: m.Items["two"].Proof}}
	if err := NewQuery(x, preset.V1, src).Derive(rows, []string{"evidence"}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("asked for proof history %d times, want one batch", calls)
	}
}

// Every derived fact has a term in the vocabulary, which says what it means for help and for its flag.
func TestEveryDerivedFactHasATerm(t *testing.T) {
	for _, d := range FactDefs {
		if term, ok := preset.V1.Term(d.Name); !ok || term.Group != "derived" || term.Means == "" {
			t.Errorf("fact %s has no derived term: %+v", d.Name, term)
		}
	}
}
