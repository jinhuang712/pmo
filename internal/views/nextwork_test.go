package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func TestNextWorkSeparatesClaimsAndSkippedItems(t *testing.T) {
	t.Parallel()
	rows := []index.Row{
		{ID: "paused", Kind: "task", Status: "on-hold", Step: "a"},
		{ID: "claim", Kind: "bug", Status: "claimed", Step: "b", Proof: "reported run"},
		{ID: "another", Kind: "bug", Status: "claimed"},
		{ID: "new", Kind: "task", Status: "agreed", Step: "c"},
		{ID: "later", Kind: "task", Status: "building", Step: "d"},
	}
	r := newRoad(preset.V1, rows, []index.LinkRow{{Src: "paused", Type: "blocks", Dst: "another"}})
	var c CheckpointState
	r.nextWork(&c, rows)
	if c.Next == nil || c.Next.ID != "new" || len(c.Verify) != 1 || c.Verify[0].ID != "claim" || len(c.Verify[0].Needs) != 0 {
		t.Fatalf("verification and next work: %+v", c)
	}
	var ids []string
	for _, it := range c.Planned {
		ids = append(ids, it.ID)
	}
	if !slices.Equal(ids, []string{"paused", "claim", "new", "later"}) {
		t.Fatal(ids)
	}
}

func TestNextWorkUnorderedClaimStillNeedsProof(t *testing.T) {
	t.Parallel()
	rows := []index.Row{{ID: "report", Kind: "bug", Status: "claimed"}}
	r := newRoad(preset.V1, rows, nil)
	var c CheckpointState
	r.nextWork(&c, rows)
	if c.Next != nil || c.Unordered != 0 || len(c.Planned) != 0 || len(c.Verify) != 1 || len(c.Verify[0].Needs) != 1 || c.Verify[0].Needs[0].Type != GapProof {
		t.Fatalf("%+v", c)
	}
}

func TestNextWorkTextUsesSummaryLimits(t *testing.T) {
	t.Parallel()
	a := OpenItem{ID: "first", Title: "First"}
	b := OpenItem{ID: "last", Title: "Last"}
	c := &CheckpointState{
		Planned: []PlannedItem{{OpenItem: a}, {OpenItem: b}},
		Verify:  []Claim{{OpenItem: a}, {OpenItem: b}},
	}
	sc := Scope{Checkpoint: c}
	var out strings.Builder
	f := &Few{N: 1}
	sc.writeNextWork(&out, &Refs{Hidden: true}, f)
	if strings.Contains(out.String(), "Last") || len(f.Left) != 2 {
		t.Fatalf("%q %v", out.String(), f)
	}
	out.Reset()
	sc.writeNextWork(&out, &Refs{Hidden: true}, nil)
	if !strings.Contains(out.String(), "First → Last") || !strings.Contains(out.String(), "verify: Last") {
		t.Fatal(out.String())
	}
}
