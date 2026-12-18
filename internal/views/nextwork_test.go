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

func TestPageActivityIgnoresDeliveredStops(t *testing.T) {
	t.Parallel()
	cp := index.Row{ID: "cp", Kind: "checkpoint", Status: "agreed"}
	rows := []index.Row{cp, {ID: "target", Kind: "release", Status: "building"}}
	for _, kind := range []string{"release", "checkpoint", "milestone", "screen", "feature"} {
		rows[1].Kind = kind
		r := newRoad(preset.V1, rows, []index.LinkRow{{Src: cp.ID, Type: "delivers", Dst: "target"}})
		var it pageItem
		r.stamp(&it, cp, preset.V1, nil, nil)
		if it.Active != (kind == "feature" || kind == "screen") {
			t.Errorf("%s: %+v", kind, it)
		}
	}
}

func TestNextWorkTextUsesSummaryLimits(t *testing.T) {
	t.Parallel()
	a := OpenItem{ID: "first", Title: "First"}
	b := OpenItem{ID: "last", Title: "Last"}
	c := &CheckpointState{
		Planned:      []PlannedItem{{OpenItem: a}, {OpenItem: b}},
		Verify:       []Claim{{OpenItem: a}, {OpenItem: b}},
		PendingStops: []ContextItem{{ID: "stop1", Title: "First"}, {ID: "stop2", Title: "Last"}},
	}
	sc := Scope{Checkpoint: c}
	var out strings.Builder
	f := &Few{N: 1}
	sc.writeNextWork(&out, &Refs{Hidden: true}, f)
	if strings.Contains(out.String(), "Last") || len(f.Left) != 3 {
		t.Fatalf("%q %v", out.String(), f)
	}
	out.Reset()
	sc.writeNextWork(&out, &Refs{Hidden: true}, nil)
	if !strings.Contains(out.String(), "First → Last") || !strings.Contains(out.String(), "verify: Last") ||
		!strings.Contains(out.String(), "pending delivery: Last") {
		t.Fatal(out.String())
	}
}

func TestAssignmentConflictsPreserveClaimsAndExcludeArchivedCheckpoints(t *testing.T) {
	t.Parallel()
	rows := []index.Row{
		{ID: "first", Kind: "checkpoint", Status: "agreed", Title: "First"},
		{ID: "second", Kind: "checkpoint", Status: "verified", Title: "Second", Module: "docs"},
		{ID: "gone", Kind: "checkpoint", Status: "archived", Title: "Gone"},
		{ID: "docs", Kind: "module", Title: "Manuals"},
		{ID: "claim", Kind: "task", Status: "claimed", Title: "Reported"},
		{ID: "shared", Kind: "task", Status: "building", Title: "Shared", Step: "a"},
		{ID: "local", Kind: "task", Status: "agreed", Title: "Local", Step: "b"},
	}
	var links []index.LinkRow
	for _, work := range rows[4:] {
		for _, cp := range rows[:3] {
			if work.ID != "local" || cp.ID != "second" {
				links = append(links, index.LinkRow{Src: cp.ID, Type: "delivers", Dst: work.ID})
			}
		}
	}
	var c CheckpointState
	newRoad(preset.V1, rows, links).nextWork(&c, rows[4:])
	if c.Next == nil || c.Next.ID != "local" || len(c.Verify) != 1 || len(c.AssignmentConflicts) != 2 {
		t.Fatalf("%+v", c)
	}
	sc := Scope{Checkpoint: &c}
	var out strings.Builder
	sc.writeConflicts(&out, &Refs{Hidden: true}, nil)
	if text := out.String(); !strings.Contains(text, "Shared in First, Manuals / Second") || strings.Contains(text, "Gone") {
		t.Fatal(text)
	}
	out.Reset()
	f := &Few{N: 1}
	sc.writeConflicts(&out, nil, f)
	if strings.Contains(out.String(), "Shared") || strings.Contains(out.String(), "Second") || len(f.Left) != 2 {
		t.Fatalf("%s %v", out.String(), f.Left)
	}
}
