package cli

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestListNamesUseVisibleContextOnly(t *testing.T) {
	rows := []engine.Row{
		{ID: "first", Kind: "task", Title: "Check", EParent: "left", Module: "north"},
		{ID: "second", Kind: "task", Title: "Check", EParent: "right", Module: "south"},
		{ID: "third", Kind: "task", Title: "Check", EParent: "other", Module: "north"},
		{ID: "fourth", Kind: "feature", Title: "Check"},
	}
	c := &call{app: &app{refs: &engine.Refs{Hidden: true}, titles: map[string]string{
		"left": "Gate", "right": "Gate", "other": "Ticket", "north": "Hall", "south": "Box office",
	}}}
	name := c.listNames(rows, granDefault)
	for i, want := range []string{"Hall › Gate › Check", "Box office › Gate › Check", "Ticket › Check", "Check"} {
		if got := name(i); got != want || rows[i].Title != "Check" {
			t.Fatalf("row %d: %q, original %q", i, got, rows[i].Title)
		}
	}
	delete(c.titles, "north")
	delete(c.titles, "south")
	if got := c.listNames(rows, granDefault)(0); got != "Gate › Check (ambiguous)" {
		t.Errorf("missing context: %q", got)
	}
}
