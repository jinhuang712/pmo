package views

import (
	"slices"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func TestMakeTagInventoryAndAudit(t *testing.T) {
	t.Parallel()
	m := store.New()
	m.Put(&store.Item{ID: "grp", Kind: "feature", Title: "Group", Status: "idea", Rank: "a0"})
	m.Put(&store.Item{ID: "f1", Kind: "feature", Title: "One", Parent: "grp", Status: "building", Tags: []string{"file-form", "cli"}, Rank: "a0"})
	m.Put(&store.Item{ID: "f2", Kind: "feature", Title: "Two", Parent: "grp", Status: "verified", Tags: []string{"file-format"}, Rank: "a1"})
	m.Put(&store.Item{ID: "b1", Kind: "bug", Title: "Bug", Status: "idea", Tags: []string{"bug"}, Rank: "a1"})
	m.Put(&store.Item{ID: "i1", Kind: "issue", Title: "Open", Status: "idea", Rank: "a2"})
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()

	inv, err := MakeTagInventory(x, preset.V1, TagOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Audit.Distinct != 4 || inv.Audit.SingleUse != 4 || inv.Audit.NearPairs != 1 || inv.Audit.OverlapCount != 1 || inv.Audit.UntaggedOpen != 1 {
		t.Fatalf("unexpected audit: %+v", inv.Audit)
	}
	if !slices.Contains(inv.Tags[0].Overlap, "kind") {
		t.Fatalf("expected kind overlap on bug tag, got %+v", inv.Tags[0])
	}
	txt := inv.Text()
	if !strings.Contains(txt, "4 tags (4 single-use, 1 near pair, 1 built-in overlap); 1 open work item untagged") {
		t.Fatalf("unexpected text:\n%s", txt)
	}
}
