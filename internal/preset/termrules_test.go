package preset_test

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
)

// Every value the preset takes leads to the term it is a value of, so an agent that meets a value finds its card.
func TestEveryValueLeadsToItsTerm(t *testing.T) {
	p := preset.V1
	want := map[string][]string{
		"priority": p.Priorities,
		"effort":   p.Efforts,
		"class":    p.AllClasses(),
		"result":   p.Results,
		"file":     p.FileRoles,
	}
	for _, s := range p.Statuses {
		want["status"] = append(want["status"], s.Name)
	}
	for _, l := range p.LinkTypes {
		want["link"] = append(want["link"], l.Name, l.Inverse)
	}
	for term, values := range want {
		for _, v := range values {
			got, of, ok := p.TermOf(v)
			if _, isTerm := p.Term(v); isTerm {
				continue // a term of its own, such as the class screen, which is also a kind
			}
			if !ok || got.Name != term || of != term {
				t.Errorf("%s: term %q of %q, want %s", v, got.Name, of, term)
			}
		}
	}
	if _, _, ok := p.TermOf("nothing-such"); ok {
		t.Error("an unknown word found a term")
	}
}

// The rules of a term are those the preset keeps: each kind says where it may sit, and each field its values.
func TestTheRulesComeFromThePreset(t *testing.T) {
	p := preset.V1
	for _, k := range p.Kinds {
		if got := p.TermRules(k.Name); len(got) != 1 || got[0] != k.SitRule() {
			t.Errorf("%s: %q", k.Name, got)
		}
	}
	if got := p.TermRules("link"); len(got) != len(p.LinkTypes) {
		t.Errorf("link: %d rules for %d types", len(got), len(p.LinkTypes))
	}
	if got := p.TermRules("status"); len(got) != len(p.Statuses) || !slices.Contains(got, "verified: proven (closed)") {
		t.Errorf("status: %q", got)
	}
	if got := p.TermRules("class"); !slices.Contains(got, "issue: discussion, todo") || !slices.Contains(got, "a feature with no class counts as normal") || !slices.Contains(got, "an issue with no class counts as todo") {
		t.Errorf("class: %q", got)
	}
	if got := p.TermRules("note"); got != nil {
		t.Errorf("note keeps no rule: %q", got)
	}
}

// The relation owned-by, which has no link type, leads to the card of owns, as the inverse of a link leads to its link.
func TestTheInverseOfOwnsLeadsToItsTerm(t *testing.T) {
	got, of, ok := preset.V1.TermOf("owned-by")
	if !ok || got.Name != "owns" || of != "owns" {
		t.Errorf("owned-by: term %q of %q, found %v", got.Name, of, ok)
	}
}
