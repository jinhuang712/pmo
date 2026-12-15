package views

import (
	"slices"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestWaitCycle(t *testing.T) {
	t.Parallel()
	r := road{wait: map[string][]string{
		"a": {"b"}, "b": {"a"},
		"c": {"d"}, "d": {"e"}, "e": {"f", "c"},
		"f": {"g"}, "g": {"h"},
		"feed": {"a", "c"},
		"self": {"self"},
	}}
	for id, want := range map[string]bool{
		"a": true, "b": true, "c": true, "d": true, "e": true,
		"f": false, "g": false, "h": false, "feed": false, "self": true,
	} {
		if got := r.waitCycle(index.Row{ID: id}); got != want {
			t.Errorf("waitCycle(%s) = %v, want %v", id, got, want)
		}
	}
}

func TestOrphanScreensOptInByModule(t *testing.T) {
	rows := []index.Row{
		{ID: "untouched-root", Kind: "screen"},
		{ID: "untouched-module", Kind: "screen", Module: "other"},
		{ID: "main", Kind: "screen", Module: "app", Class: "screen", Tags: []string{"entry"}},
		{ID: "reached", Kind: "screen", Module: "app"},
		{ID: "orphan", Kind: "screen", Module: "app"},
		{ID: "nested", Kind: "screen", Module: "app", Parent: "main"},
		{ID: "menu", Kind: "screen", Module: "app", Class: "menu"},
		{ID: "closed", Kind: "screen", Module: "app", Status: "verified"},
		{ID: "story", Kind: "story", Module: "app"},
	}
	links := []index.LinkRow{{Src: "main", Type: "leads-to", Dst: "reached"}}
	r := newRoad(preset.V1, rows, links)
	got := matchingIDs(rows, r.orphanScreenRule(links).test)
	if !slices.Equal(got, []string{"orphan"}) {
		t.Errorf("orphan screens = %v", got)
	}
	links = append(links, index.LinkRow{Src: "untouched-root", Type: "leads-to", Dst: "reached"})
	got = matchingIDs(rows, r.orphanScreenRule(links).test)
	if !slices.Equal(got, []string{"untouched-root", "orphan"}) {
		t.Errorf("orphan screens with root opted in = %v", got)
	}
}

func TestRemindersGatesUnitChecks(t *testing.T) {
	t.Parallel()
	m := store.New()
	m.Version = store.FormatVersion
	m.Put(&store.Item{ID: "app", Kind: "module", Title: "App", Path: "docs/app", Rank: "a0"})
	m.Put(&store.Item{
		ID: "cp1", Kind: "checkpoint", Parent: "app", Title: "CP 1", Status: "verified", Rank: "a0",
		Links: []store.Link{{Type: "delivers", Target: "f1"}, {Type: "must-pass", Target: "e1"}},
	})
	m.Put(&store.Item{
		ID: "cp2", Kind: "checkpoint", Parent: "app", Title: "CP 2", Status: "building", Rank: "a1",
		Links: []store.Link{{Type: "delivers", Target: "f1"}},
	})
	m.Put(&store.Item{ID: "f1", Kind: "feature", Parent: "app", Title: "F1", Status: "idea", Tags: []string{"feature"}, Rank: "a0"})
	m.Put(&store.Item{ID: "e1", Kind: "eval", Title: "E1", Class: "threshold", Target: "10", Value: "20", Result: "missed", Rank: "a2"})
	m.Items["cp1"].SetLinkValue(store.Link{Type: "must-pass", Target: "e1"}, store.ResultKey, "met")

	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()

	rows, err := x.List(index.Filter{})
	if err != nil {
		t.Fatal(err)
	}
	links, err := x.Links()
	if err != nil {
		t.Fatal(err)
	}
	r := newRoad(preset.V1, rows, links)
	if !r.multiDelivered(r.byID["f1"]) {
		t.Error("expected f1 delivered by multiple checkpoints in app")
	}
	if got := newTagWords(preset.V1, rows).presetOf(r.byID["f1"]); !slices.Equal(got, []string{"feature, a kind"}) {
		t.Errorf("a feature tagged feature: %v", got)
	}
	if got := r.classifyEvalLink(r.byID["cp1"], "e1", past{}); got != evalGateRegressed {
		t.Errorf("expected evalGateRegressed, got %v", got)
	}
}
