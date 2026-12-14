package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
)

// Every derived fact has a term in the vocabulary, which says what it means for help and for its flag.
func TestEveryDerivedFactHasATerm(t *testing.T) {
	for _, d := range FactDefs {
		if term, ok := preset.V1.Term(d.Name); !ok || term.Group != "derived" || term.Means == "" {
			t.Errorf("fact %s has no derived term: %+v", d.Name, term)
		}
	}
}
