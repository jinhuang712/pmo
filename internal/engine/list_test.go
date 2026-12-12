package engine_test

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// smallProject holds a module with a feature under it, a feature under none, and an issue.
func smallProject(t *testing.T) *engine.Engine {
	t.Helper()
	e, _ := newProject(t)
	_, err := e.Batch([]engine.Change{
		engine.Add{Kind: "module", Title: "Core", Path: "core"},
		engine.Add{Kind: "feature", Title: "Search the text", Place: engine.Place{In: "core"}, Body: "find words in [[core]]"},
		engine.Add{Kind: "feature", Title: "Loose", Status: "building"},
		engine.Add{Kind: "issue", Title: "A slow page"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestListFilters(t *testing.T) {
	e := smallProject(t)
	rows, err := e.List(engine.ListRequest{Kinds: []string{"feature"}, Statuses: []string{"building"}})
	if err != nil || len(rows) != 1 || rows[0].ID != "loose" {
		t.Errorf("%v %v", rows, err)
	}
	rows, err = e.List(engine.ListRequest{In: "core"})
	if err != nil || len(rows) != 1 || rows[0].ID != "search-the-text" {
		t.Errorf("in: %v %v", rows, err)
	}
	if _, err := e.List(engine.ListRequest{Kinds: []string{"nonsense"}}); err == nil {
		t.Error("a kind the preset does not know")
	}
	if _, err := e.List(engine.ListRequest{Unplanned: true, Checkpoint: "cp"}); err == nil {
		t.Error("--unplanned and --checkpoint should conflict")
	}
}

func TestListUnplannedFiltersLeafWork(t *testing.T) {
	e, _ := newProject(t)
	_, err := e.Batch([]engine.Change{
		engine.Add{Kind: "checkpoint", Title: "Ship 1", ID: "ship-1"},
		engine.Add{Kind: "feature", Title: "Parent group", ID: "grp"},
		engine.Add{Kind: "feature", Title: "Planned leaf", ID: "leaf-plan", Place: engine.Place{In: "grp"}},
		engine.Add{Kind: "feature", Title: "Unplanned leaf", ID: "leaf-open", Place: engine.Place{In: "grp"}},
		engine.Add{Kind: "feature", Title: "Done unplanned", ID: "done-unplanned", Status: "verified", Proof: "TestDone"},
		engine.Add{Kind: "issue", Title: "Open gap", ID: "open-gap"},
		engine.Add{Kind: "screen", Title: "Some screen", ID: "some-screen"},
		engine.Add{Kind: "decision", Title: "A choice", ID: "a-choice"},
		engine.Plan{Refs: []string{"leaf-plan"}, In: "ship-1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	all, err := e.List(engine.ListRequest{Unplanned: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || all[0].ID != "leaf-open" || all[1].ID != "done-unplanned" || all[2].ID != "open-gap" {
		t.Fatalf("unplanned all = %v", all)
	}
	open, err := e.List(engine.ListRequest{Unplanned: true, Open: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 2 || open[0].ID != "leaf-open" || open[1].ID != "open-gap" {
		t.Fatalf("unplanned open = %v", open)
	}
	s, err := e.Summary("")
	if err != nil || len(s.Scopes) != 1 || s.Scopes[0].Unplanned != 2 {
		t.Fatalf("summary unplanned count = %+v, err=%v", s, err)
	}
}

func TestScopedRuleQueriesAndGranularity(t *testing.T) {
	e, _ := newProject(t)
	_, err := e.Batch([]engine.Change{
		engine.Add{Kind: "module", Title: "Engine", ID: "eng", Path: "internal/engine"},
		engine.Add{Kind: "design", Title: "Global coding rule", ID: "global-coding", Tags: []string{"coding"}, Body: "Global body"},
		engine.Add{Kind: "design", Title: "CLI output rule", ID: "cli-rule", Tags: []string{"cli"}, Scopes: []string{"internal/cli/"}, Body: "CLI body"},
		engine.Add{Kind: "design", Title: "Engine purity rule", ID: "eng-rule", Place: engine.Place{In: "eng"}, Body: "Engine body"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := e.Tree(engine.TreeRequest{Kinds: []string{"design"}, For: "internal/cli/read.go"})
	if err != nil || len(tr.Roots) != 2 || tr.Roots[0].ID != "global-coding" || tr.Roots[1].ID != "cli-rule" {
		t.Fatalf("tree --for internal/cli/read.go = %+v, err=%v", tr, err)
	}
	trTag, err := e.Tree(engine.TreeRequest{Kinds: []string{"design"}, Tags: []string{"cli"}})
	if err != nil || len(trTag.Roots) != 1 || trTag.Roots[0].ID != "cli-rule" {
		t.Fatalf("tree --tag cli = %+v, err=%v", trTag, err)
	}
	rows, err := e.List(engine.ListRequest{Kinds: []string{"design"}, For: "internal/engine/add.go", Full: true})
	if err != nil || len(rows) != 2 || rows[0].ID != "eng-rule" || rows[0].Body != "Engine body" || rows[1].ID != "global-coding" {
		t.Fatalf("list --for internal/engine/add.go --full = %+v, err=%v", rows, err)
	}
	if _, err := e.Tree(engine.TreeRequest{For: "../outside"}); err == nil {
		t.Error("invalid --for should fail")
	}
}

func TestTreeGroupsByModule(t *testing.T) {
	e := smallProject(t)
	tr, err := e.Tree(engine.TreeRequest{Kinds: []string{"feature"}, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Groups) != 2 || tr.Groups[0].Module != nil || tr.Groups[1].Module.ID != "core" {
		t.Fatalf("groups %+v", tr.Groups)
	}
	if n := tr.Groups[1].Nodes[0]; n.ID != "search-the-text" || n.Body == "" {
		t.Errorf("node %+v", n)
	}
}

func TestShowGivesWhatStandsAround(t *testing.T) {
	e := smallProject(t)
	it, err := e.Show("core")
	if err != nil {
		t.Fatal(err)
	}
	if len(it.Children) != 1 || len(it.ReferredBy) != 1 || it.ReferredBy[0].ID != "search-the-text" {
		t.Errorf("%+v", it)
	}
}

func TestViewsAnswer(t *testing.T) {
	e := smallProject(t)
	hits, err := e.Find(engine.FindRequest{Text: "words"})
	if err != nil || len(hits) != 1 || hits[0].ID != "search-the-text" {
		t.Errorf("find %v %v", hits, err)
	}
	if b, err := e.Board(engine.BoardRequest{}); err != nil || b.Text(nil) == "" {
		t.Errorf("board %v", err)
	}
	if _, err := e.Board(engine.BoardRequest{By: "colour"}); err == nil {
		t.Error("a board by a field that is not one")
	}
	if s, err := e.Summary("core"); err != nil || len(s.Scopes) != 1 {
		t.Errorf("summary %v %v", s, err)
	}
	if _, err := e.Summary("loose"); err == nil {
		t.Error("a summary of an item that is not a module")
	}
	if _, err := e.Matrix(""); err != nil {
		t.Errorf("matrix %v", err)
	}
}
