package merge

import (
	"reflect"
	"testing"
)

// The hunks of a body hold the lines that conflict, with the lines both sides started from, and nothing else.
func TestHunksHoldOnlyTheLinesThatConflict(t *testing.T) {
	b := "keep one\nline two\nkeep three\nkeep four\nline five\nkeep six"
	o := "keep one\nours two\nkeep three\nkeep four\nours five\nours extra\nkeep six"
	th := "keep one\ntheirs two\nkeep three\nkeep four\n\nkeep six"
	got, err := Hunks(b, o, th)
	if err != nil {
		t.Fatal(err)
	}
	want := []Hunk{
		{Base: []string{"line two"}, Ours: []string{"ours two"}, Theirs: []string{"theirs two"}},
		{Base: []string{"line five"}, Ours: []string{"ours five", "ours extra"}, Theirs: []string{""}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}
}

func TestHunksOfBodiesThatMergeAreNone(t *testing.T) {
	got, err := Hunks("a\nb\nc", "A\nb\nc", "a\nb\nC")
	if err != nil || got != nil {
		t.Errorf("got %v %v", got, err)
	}
}

// A body that one side emptied against a change of the other conflicts with no lines on the one side.
func TestHunksOfABodyThatOneSideEmptied(t *testing.T) {
	got, err := Hunks("one\ntwo", "", "one\nTWO")
	if err != nil || len(got) != 1 || len(got[0].Ours) != 0 || len(got[0].Theirs) == 0 {
		t.Errorf("got %#v %v", got, err)
	}
}

// Every conflict names the item as the result holds it and the value both sides started from.
func TestConflictsCarryTheTitleAndTheStartValue(t *testing.T) {
	fields := func(title, status string) []string {
		return []string{"kind: feature", "title: " + title, "status: " + status, "rank: a"}
	}
	b := file(item("a0000", fields("Start", "idea"), "line one\nline two"))
	o := file(item("a0000", fields("Ours", "idea"), "line one\nours two"))
	th := file(item("a0000", fields("Theirs", "idea"), "line one\ntheirs two"))
	_, cs := run(t, b, o, th)
	if len(cs) != 2 {
		t.Fatalf("conflicts: %v", cs)
	}
	for _, c := range cs {
		if c.Title != "Ours" {
			t.Errorf("title %q", c.Title)
		}
	}
	if c := cs[0]; c.Field != "title" || c.Base != "Start" || c.Ours != "Ours" || c.Theirs != "Theirs" {
		t.Errorf("field conflict %+v", c)
	}
	if c := cs[1]; c.Field != "body" || len(c.Hunks) != 1 || c.Hunks[0].Base[0] != "line two" {
		t.Errorf("body conflict %+v", c)
	}
}

// An item that conflicts as a whole holds the text of each side, and nothing for a side that has none.
func TestItemConflictsHoldTheTextOfEachSide(t *testing.T) {
	b := file(base("a0000"), base("b0000"))
	changed := file(base("a0000"), item("b0000", []string{"kind: feature", "title: T b0000", "status: building", "rank: a"}, ""))
	removed := file(base("a0000"))
	_, cs := run(t, b, changed, removed)
	if len(cs) != 1 || cs[0].Ours == "" || cs[0].Theirs != "" || cs[0].Base == "" || cs[0].Title != "T b0000" {
		t.Fatalf("conflicts: %+v", cs)
	}
	_, cs = run(t, b, removed, changed)
	if len(cs) != 1 || cs[0].Theirs == "" || cs[0].Ours != "" {
		t.Fatalf("conflicts: %+v", cs)
	}
}

// Two sides that renamed one item differently conflict on its ID, and the start value is the ID both came from.
func TestIDConflictCarriesTheIDBothStartedFrom(t *testing.T) {
	_, cs := run(t, file(base("a0000")), file(renamedItem("ours-name")), file(renamedItem("their-name")))
	if len(cs) != 1 || cs[0].Field != "id" || cs[0].Base != "a0000" || cs[0].ID != "ours-name" || cs[0].Title == "" {
		t.Fatalf("conflicts: %+v", cs)
	}
}
