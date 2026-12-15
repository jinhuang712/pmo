package engine_test

import (
	"errors"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestAddAndSetFollowTheRules(t *testing.T) {
	e, _ := newProject(t)
	r := do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Alpha one", Tags: []string{"#ux"}})
	if r.ID != "alpha-one" || r.Status != "idea" || len(r.Tags) != 1 || r.Tags[0] != "ux" {
		t.Fatalf("added %+v", r)
	}
	r = do[engine.Row](t, e, engine.Set{Ref: "alpha", Fields: []engine.Field{{Name: "status", Value: "verified"}, {Name: "proof", Value: "a run"}}})
	if r.Status != "verified" || r.Proof != "a run" {
		t.Fatalf("set %+v", r)
	}
	// work that is taken up again is no longer proven
	r = do[engine.Row](t, e, engine.Set{Ref: "alpha-one", Fields: []engine.Field{{Name: "status", Value: "building"}}})
	if r.Proof != "" {
		t.Errorf("the proof stayed: %+v", r)
	}
	_, err := e.Do(engine.Set{Ref: "alpha-one", Fields: []engine.Field{{Name: "colour", Value: "red"}}})
	var ee *engine.Error
	if !errors.As(err, &ee) || !ee.Usage {
		t.Errorf("an unknown field: %v", err)
	}
}

func TestBatchWritesNothingWhenAChangeFails(t *testing.T) {
	e, _ := newProject(t)
	_, err := e.Batch([]engine.Change{engine.Add{Kind: "feature", Title: "Same"}, engine.Add{Kind: "feature", Title: "Same"}})
	var se *engine.StepError
	if !errors.As(err, &se) || se.Index != 1 {
		t.Fatalf("want the second change to fail, got %v", err)
	}
	if rows, _ := e.List(engine.ListRequest{}); len(rows) != 0 {
		t.Errorf("a failed batch wrote %v", rows)
	}
	a, err := e.Batch([]engine.Change{engine.Add{Kind: "feature", Title: "One"}, engine.Add{Kind: "feature", Title: "Two", Place: engine.Place{In: "one"}}})
	if err != nil || len(a.Results) != 2 {
		t.Fatalf("%v %v", a, err)
	}
	if two, _ := e.Show("two"); two.Parent != "one" {
		t.Errorf("a change may use an item an earlier one made: %+v", two)
	}
}

func TestTryWritesNothing(t *testing.T) {
	e, _ := newProject(t)
	a, err := e.Try([]engine.Change{engine.Add{Kind: "feature", Title: "One"}})
	if err != nil || a.Results != nil {
		t.Fatalf("%v %v", a, err)
	}
	if rows, _ := e.List(engine.ListRequest{}); len(rows) != 0 {
		t.Errorf("try wrote %v", rows)
	}
}

func TestANewTagCloseToAnOldOneIsNoted(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "One", Tags: []string{"design"}})
	a, err := e.Do(engine.Tag{Ref: "one", Tags: []string{"desing"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.NewTags) != 1 || a.NewTags[0].Tag != "desing" || a.NewTags[0].Near[0].Tag != "design" {
		t.Errorf("notes %+v", a.NewTags)
	}
	if tg, ok := a.Results[0].(engine.Tagged); !ok || len(tg.Tags) != 2 {
		t.Errorf("tagged %+v", a.Results[0])
	}
}

func TestRemoveRefusesWhatIsInUse(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Parent"})
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Child", Place: engine.Place{In: "parent"}})
	if _, err := e.Do(engine.Remove{Ref: "parent"}); err == nil {
		t.Fatal("removed an item with a child")
	}
	if r := do[engine.Removed](t, e, engine.Remove{Ref: "parent", Force: true}); r.ID != "parent" {
		t.Errorf("%+v", r)
	}
}

func TestABrokenRuleIsRefused(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "One"})
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Two"})
	_, err := e.Do(engine.Link{From: "two", Type: "nonsense", To: "one"})
	var r *engine.Refusal
	if !errors.As(err, &r) || len(r.Broken) != 1 || r.Broken[0].ID != "two" {
		t.Fatalf("want a refusal, got %v", err)
	}
}

func TestRenameKeepsTheFormerID(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Old name"})
	r := do[engine.Renamed](t, e, engine.Rename{Ref: "old-name", To: "new-name"})
	if r.From != "old-name" || r.To != "new-name" {
		t.Fatalf("%+v", r)
	}
	it, err := e.Show("old-name")
	if err != nil || it.ID != "new-name" || len(it.Was) != 1 {
		t.Errorf("%+v %v", it, err)
	}
}

func TestPlanPutsWorkInOrder(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "checkpoint", Title: "First cut"})
	for _, title := range []string{"One", "Two", "Three"} {
		do[engine.Row](t, e, engine.Add{Kind: "feature", Title: title})
	}
	do[engine.Planned](t, e, engine.Plan{Refs: []string{"one", "two"}, In: "first-cut"})
	p := do[engine.Planned](t, e, engine.Plan{Refs: []string{"three"}, First: true, In: "first-cut"})
	if p.Checkpoint != "first-cut" || len(p.Rows) != 1 {
		t.Fatalf("%+v", p)
	}
	rows, err := e.List(engine.ListRequest{Walk: engine.Walk{From: []string{"first-cut"}, Follow: []string{"delivers"}, Depth: 1}})
	if err != nil || len(rows) != 3 || rows[0].ID != "three" {
		t.Errorf("work %v %v", rows, err)
	}
}

func TestEditReplacesOnePlace(t *testing.T) {
	e, _ := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "One", Body: "red and blue\n"})
	do[engine.Edited](t, e, engine.Edit{Ref: "one", Old: "red", New: "green"})
	if it, _ := e.Show("one"); it.Body != "green and blue" {
		t.Errorf("body %q", it.Body)
	}
	if _, err := e.Do(engine.Edit{Ref: "one", Old: "red", New: "x"}); err == nil {
		t.Error("replaced a text that is not there")
	}
}
