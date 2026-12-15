package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func TestTheRootCountsTheCheckpointsOfItsModules(t *testing.T) {
	p := preset.V1
	cp := p.CheckpointKind()
	rows := []index.Row{
		{ID: "a", Kind: cp, Module: "app", Status: "building"},
		{ID: "b", Kind: cp, Module: "app", Status: "verified"},
		{ID: "c", Kind: cp, Module: "lib", Status: "agreed"},
		{ID: "d", Kind: cp, Status: "building"},
		{ID: "e", Kind: "feature", Module: "lib", Status: "agreed"},
	}
	m := moduleCheckpoints(p, "proj", rows)
	if m == nil || m.Checkpoints != 3 || m.Open != 2 || m.Modules != 2 {
		t.Fatalf("got %+v", m)
	}
	if got := m.text(); got != " of its own; 3 in 2 modules, 2 open" {
		t.Errorf("text = %q", got)
	}
	if got := (&ModuleCheckpoints{Checkpoints: 1, Open: 0, Modules: 1}).text(); got != " of its own; 1 in 1 module, 0 open" {
		t.Errorf("text = %q", got)
	}
	if got := m.roadText(nil); got != "  road: 2 building at once: app 1, proj 1; in the order of their waits: pmo list checkpoint --open --by road_depth --select module\n" {
		t.Errorf("road = %q", got)
	}
	if got := (&ModuleCheckpoints{}).roadText(&Refs{Hidden: true}); got != "  road: none building at once; in the order of their waits: pmo list checkpoint --open --by road_depth --select module\n" {
		t.Errorf("road = %q", got)
	}
	if moduleCheckpoints(p, "proj", rows[3:]) != nil || (*ModuleCheckpoints)(nil).text() != "" {
		t.Error("with no checkpoint in a module there is nothing to say")
	}
}
