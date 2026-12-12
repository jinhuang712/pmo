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
		{ID: "d", Kind: cp, Status: "agreed"},
		{ID: "e", Kind: "feature", Module: "lib", Status: "agreed"},
	}
	m := moduleCheckpoints(p, rows)
	if m == nil || *m != (ModuleCheckpoints{Checkpoints: 3, Open: 2, Modules: 2}) {
		t.Fatalf("got %+v", m)
	}
	if got := m.text(); got != " of its own; 3 in 2 modules, 2 open" {
		t.Errorf("text = %q", got)
	}
	if got := (&ModuleCheckpoints{Checkpoints: 1, Open: 0, Modules: 1}).text(); got != " of its own; 1 in 1 module, 0 open" {
		t.Errorf("text = %q", got)
	}
	if moduleCheckpoints(p, rows[3:]) != nil || (*ModuleCheckpoints)(nil).text() != "" {
		t.Error("with no checkpoint in a module there is nothing to say")
	}
}
