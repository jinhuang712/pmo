package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func TestSubworkPlacementCutsOffTheWholeBranch(t *testing.T) {
	t.Parallel()
	rows := []index.Row{
		{ID: "cp", Kind: "checkpoint", Status: "agreed"},
		{ID: "parent", Kind: "feature", Status: "verified"},
		{ID: "child", Kind: "task", EParent: "parent", Status: "agreed"},
		{ID: "leaf", Kind: "task", EParent: "child", Status: "halted"},
	}
	links := []index.LinkRow{{Src: "cp", Dst: "parent", Type: "delivers"}, {Src: "cp", Dst: "child", Type: "delivers"}}
	road := newRoad(preset.V1, rows, links)
	s := road.indexSubwork(rows, road.featureGroupIDs(rows))
	if got := s.forItem("parent"); len(got) != 0 {
		t.Errorf("explicit child: %+v", got)
	}
	got := s.forItem("cp")
	if len(got) != 1 || got[0].ID != "leaf" || got[0].Parent != "child" || !slices.Equal(got, s.forItem("child")) {
		t.Fatalf("same-checkpoint reassignment: %+v", got)
	}
}

func TestSubworkWithoutAnOwnerAndBoundedText(t *testing.T) {
	t.Parallel()
	rows := []index.Row{
		{ID: "parent", Title: "Report", Kind: "feature", Status: "verified"},
		{ID: "one", Title: "First", Kind: "task", EParent: "parent", Status: "agreed"},
		{ID: "two", Title: "Last", Kind: "task", EParent: "parent", Status: "building"},
	}
	road := newRoad(preset.V1, rows, nil)
	got := road.indexSubwork(rows, nil).forItem("parent")
	if len(got) != 2 || got[0].Checkpoint != "" || got[1].Checkpoint != "" {
		t.Fatalf("unassigned: %+v", got)
	}
	f := &Few{N: 1}
	var out strings.Builder
	Scope{Subwork: got}.writeSubwork(&out, &Refs{Hidden: true}, f)
	if !strings.Contains(out.String(), "First under Report") || strings.Contains(out.String(), "Last") || len(f.Left) != 1 {
		t.Fatalf("%s %v", out.String(), f)
	}
}
