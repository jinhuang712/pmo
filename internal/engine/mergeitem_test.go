package engine_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestMergeItemEngine(t *testing.T) {
	e, _ := newProject(t)
	c := do[engine.Row](t, e, engine.Add{Kind: "checkpoint", Title: "C1"})
	a := do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Alpha", Tags: []string{"t1"}, Body: "Keep body."})
	b := do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Beta", Tags: []string{"t2"}, Body: "More details."})
	sub := do[engine.Row](t, e, engine.Add{Kind: "task", Title: "Subtask", Place: engine.Place{In: b.ID}})
	note := do[engine.Row](t, e, engine.Add{Kind: "issue", Title: "Ref", Body: "See [[" + b.ID + "]]."})
	do[engine.Linked](t, e, engine.Link{From: c.ID, Type: "delivers", To: b.ID})
	do[engine.Linked](t, e, engine.Link{From: b.ID, Type: "relates", To: a.ID})
	do[engine.Linked](t, e, engine.Link{From: b.ID, Type: "relates", To: note.ID})

	res := do[engine.Merged](t, e, engine.MergeItem{From: b.ID, Into: a.ID})
	if res.From != b.ID || res.Into != a.ID {
		t.Fatalf("merged: %+v", res)
	}
	got, err := e.Show(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(got.Was, b.ID) {
		t.Errorf("Was lacks %s: %v", b.ID, got.Was)
	}
	if strings.Join(got.Tags, ",") != "t1,t2" {
		t.Errorf("tags = %v", got.Tags)
	}
	if got.Body != "Keep body.\n\nMore details." {
		t.Errorf("body = %q", got.Body)
	}
	if len(got.Children) != 1 || got.Children[0].ID != sub.ID {
		t.Errorf("children = %+v", got.Children)
	}
	noteGot, err := e.Show(note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noteGot.Body, "[["+a.ID+"]]") {
		t.Errorf("ref not rewritten: %q", noteGot.Body)
	}
	if byOld, err := e.Show(b.ID); err != nil || byOld.ID != a.ID {
		t.Errorf("former ID lookup failed: %+v err=%v", byOld, err)
	}
}
