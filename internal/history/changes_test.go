package history

import (
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/store"
)

func modelOf(t *testing.T, text string) *store.Model {
	t.Helper()
	m, err := store.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func wordsOf(changes []Change) string {
	w := make([]string, len(changes))
	for i, c := range changes {
		w[i] = c.Words()
	}
	return strings.Join(w, "; ")
}

// A renamed item is the same item: its parent, its links and its checkpoint are taken under their new IDs.
func TestAPairTakesRenamesAndSaysTheDeliveryOnTheItem(t *testing.T) {
	a := modelOf(t, "pmo 2\n\n== cp\nkind: checkpoint\n\nlink: delivers one\n\n"+
		"== box\nkind: feature\n\n== one\nkind: feature\n\ntitle: One\n\nparent: box\n\nlink: relates two\n\n"+
		"== two\nkind: feature\n\n== gone\nkind: issue\n")
	b := modelOf(t, "pmo 2\n\n== cp2\nkind: checkpoint\n\nwas: cp\n\nlink: delivers uno\n\n"+
		"== crate\nkind: feature\n\nwas: box\n\n== uno\nkind: feature\n\ntitle: One\n\nwas: one\n\nparent: crate\n\nlink: relates deux\n\n"+
		"== deux\nkind: feature\n\nwas: two\n\n== new\nkind: issue\n")
	p := NewPair(a, b, "delivers")
	for id, want := range map[string]string{
		"uno":  "renamed from one",
		"cp2":  "renamed from cp",
		"new":  "added",
		"gone": "removed",
	} {
		if got := wordsOf(p.Item(id)); got != want {
			t.Errorf("%s: %q; want %q", id, got, want)
		}
	}
	if p.Removed("one") || !p.Removed("gone") {
		t.Error("a renamed item counts as removed, or a removed one does not")
	}
}

func TestEveryChangeHasItsWords(t *testing.T) {
	for want, c := range map[string]Change{
		"moved to the top":          {Field: FieldParent, From: "box"},
		"moved under box":           {Field: FieldParent, To: "box"},
		"proof set":                 {Field: "proof", To: "a run"},
		"note cleared":              {Field: "note", From: "look"},
		"tag − model":               {Field: FieldTag, From: "model"},
		"link + relates two":        {Field: FieldLink, To: "relates two"},
		"planned in cp":             {Field: FieldPlan, To: "cp"},
		"taken out of cp":           {Field: FieldPlan, From: "cp"},
		"priority - → P1":           {Field: "priority", To: "P1"},
		`title "A" → "B"`:           {Field: "title", From: "A", To: "B"},
		"summary changed":           {Field: "summary"},
		"status building → claimed": {Field: "status", From: "building", To: "claimed"},
	} {
		if got := c.Words(); got != want {
			t.Errorf("%+v: %q; want %q", c, got, want)
		}
	}
}

func TestAPairSaysWhereATasksetApplies(t *testing.T) {
	a := modelOf(t, "pmo 1\n\n== suite\nkind: taskset\n\nscope: old\nscope: shared\non: feature\non: task\n")
	b := modelOf(t, "pmo 1\n\n== suite\nkind: taskset\n\nscope: new\nscope: shared\non: checkpoint\non: task\n")
	want := "scope − old; scope + new; on − feature; on + checkpoint"
	if got := wordsOf(NewPair(a, b, "delivers").Item("suite")); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// An item that comes with its links has them in its history, after its being added, as a link made later would be.
func TestAnItemAddedWithLinksHasThemInItsHistory(t *testing.T) {
	a := modelOf(t, "pmo 2\n\n== cp\nkind: checkpoint\n\n== two\nkind: feature\n")
	b := modelOf(t, "pmo 2\n\n== cp\nkind: checkpoint\n\nlink: delivers new\n\n== two\nkind: feature\n\n"+
		"== new\nkind: issue\n\nlink: relates two\n\nlink: blocks cp\n")
	p := NewPair(a, b, "delivers")
	want := "added; link + blocks cp; link + relates two; planned in cp"
	if got := wordsOf(p.withBirth("new")); got != want {
		t.Errorf("%q; want %q", got, want)
	}
	if got := wordsOf(p.Item("new")); got != "added" {
		t.Errorf("diff says %q of a new item; want added alone", got)
	}
}
