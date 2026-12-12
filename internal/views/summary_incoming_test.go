package views

import (
	"strings"
	"testing"
)

// The incoming work of a module names the checkpoint of each open item by its module, number and title, and by the
// module's title where IDs are hidden; a few of them are shown when the text is short.
func TestIncomingWorkNamesItsCheckpoint(t *testing.T) {
	by := CheckpointRef{ID: "events", Module: "harness", ModuleTitle: "The harness", Number: "2", Title: "Events"}
	sc := Scope{Name: "Runtime", Module: "runtime", Incoming: &Incoming{Done: 3, Open: []IncomingItem{
		{ID: "cache", Status: "building", Title: "The cache", By: by},
		{ID: "notices", Status: "agreed", Title: "Notices", By: by},
	}}}
	var out strings.Builder
	f := &Few{N: 1}
	sc.writeIncoming(&out, nil, f)
	want := "  incoming: 2 open · 3 done, delivered by checkpoints of other modules\n    cache  building  The cache  by harness 2 Events [events]\n"
	if out.String() != want || len(f.Left) != 1 {
		t.Errorf("got %q, left %v", out.String(), f.Left)
	}
	if got := by.text(&Refs{Hidden: true}); got != "The harness Events" {
		t.Errorf("hidden: %q", got)
	}
}
