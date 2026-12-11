package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestRemindersGatesUnitChecks(t *testing.T) {
	t.Parallel()
	m := store.New()
	m.Version = store.FormatVersion
	m.Put(&store.Item{ID: "app", Kind: "module", Title: "App", Path: "docs/app", Rank: "a0"})
	m.Put(&store.Item{ID: "cp1", Kind: "checkpoint", Parent: "app", Title: "CP 1", Status: "verified", Rank: "a0",
		Links: []store.Link{{Type: "delivers", Target: "f1"}, {Type: "must-pass", Target: "e1"}}})
	m.Put(&store.Item{ID: "cp2", Kind: "checkpoint", Parent: "app", Title: "CP 2", Status: "building", Rank: "a1",
		Links: []store.Link{{Type: "delivers", Target: "f1"}}})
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
	if !r.redundantTag(r.byID["f1"]) {
		t.Error("expected redundantTag true when feature has tag feature")
	}
	if got := r.classifyEvalLink(r.byID["cp1"], "e1", past{}); got != evalGateRegressed {
		t.Errorf("expected evalGateRegressed, got %v", got)
	}
}
