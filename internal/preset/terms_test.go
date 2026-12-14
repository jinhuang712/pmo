package preset_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Every term is whole, has one name, belongs to a group and says how pmo knows it; every kind and every field of an
// item has a term, so that help covers the whole model.
func TestTheTermsCoverTheModel(t *testing.T) {
	seen := map[string]bool{}
	for _, term := range preset.V1.Terms {
		if seen[term.Name] {
			t.Errorf("%s twice", term.Name)
		}
		seen[term.Name] = true
		if !slices.Contains(preset.TermGroups, term.Group) || !slices.Contains([]preset.Fact{preset.Recorded, preset.Derived, preset.Judgement}, term.Fact) {
			t.Errorf("%s: group %q, fact %q", term.Name, term.Group, term.Fact)
		}
		if term.Means == "" || term.Not == "" || term.Source == "" || term.Stored == "" {
			t.Errorf("%s is not whole: %+v", term.Name, term)
		}
	}
	for _, k := range preset.V1.Kinds {
		if !seen[k.Name] {
			t.Errorf("the kind %s has no term", k.Name)
		}
	}
	for _, f := range []string{"title", "summary", "status", "proof", "note", "priority", "class", "effort", "target", "value", "result", "tag", "scope", "on", "file", "parent", "rank", "step", "link", "path"} {
		if !seen[f] {
			t.Errorf("the field %s has no term", f)
		}
	}
}

// placeholder is a word in angle brackets that stands for a value, such as <id>.
var placeholder = regexp.MustCompile(`<[a-z][a-z -]*>`)

// What a term shows of an item is an item as the store keeps it: it reads as a store of version 2.
func TestTheStoredItemsOfTheTermsRead(t *testing.T) {
	for _, term := range preset.V1.Terms {
		if !strings.HasPrefix(term.Stored, "== ") || placeholder.MatchString(term.Stored) {
			continue
		}
		if _, err := store.Parse([]byte("pmo 2\n\n" + term.Stored + "\n")); err != nil {
			t.Errorf("%s: %v\n%s", term.Name, err, term.Stored)
		}
	}
}
