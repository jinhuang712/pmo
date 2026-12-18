package views

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// keepModel has a doc in plan/ whose section links to a picture beside it, to a section of the same doc, to a picture
// that is not there and to the web, and a doc at the root.
func keepModel() *store.Model {
	m := store.New()
	m.Version = store.FormatVersion
	m.Put(&store.Item{ID: "notes", Kind: "doc", Title: "Notes", Path: "plan/NOTES.md", Rank: "a0"})
	m.Put(&store.Item{ID: "top", Kind: "doc", Title: "Top", Path: "TOP.md", Rank: "a1"})
	m.Put(&store.Item{ID: "part", Kind: "section", Title: "Part", Parent: "notes", Rank: "a0"})
	m.Put(&store.Item{
		ID: "looks", Kind: "section", Title: "Looks", Parent: "notes", Rank: "a1",
		Body: "![a](evidence/a%20b.png?v=1) [p](#part) [x](evidence/lost.png) [w](https://e.com/a.png) `[c](evidence/a b.png)`",
	})
	return m
}

func buildIndex(t *testing.T, m *store.Model) *index.Index {
	t.Helper()
	x, err := index.Build(m, preset.V1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { x.Close() })
	return x
}

func TestKeepLinksWritesAgainOnlyTheLinksThatStillReachSomething(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "plan", "evidence"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plan", "evidence", "a b.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := keepModel()
	before := buildIndex(t, m)
	m.Items["looks"].Parent = "top"
	w := Write{Before: before, After: buildIndex(t, m), Preset: preset.V1, Dir: dir, Wrote: []string{"TOP.md", "plan/NOTES.md"}}
	changes, err := RepairLinks(w)
	if err != nil {
		t.Fatal(err)
	}
	want := "![a](plan/evidence/a%20b.png?v=1) [p](plan/NOTES.md#part) [x](evidence/lost.png) [w](https://e.com/a.png) `[c](evidence/a b.png)`"
	if changes.Bodies["looks"] != want {
		t.Errorf("body:\n%s\nwant:\n%s", changes.Bodies["looks"], want)
	}
	kept := changes.Kept
	if len(kept) != 2 || kept[0] != (KeptLink{ID: "looks", Was: "evidence/a%20b.png?v=1", Now: "plan/evidence/a%20b.png?v=1"}) ||
		kept[1] != (KeptLink{ID: "looks", Was: "#part", Now: "plan/NOTES.md#part"}) {
		t.Errorf("kept = %+v", kept)
	}
}

func TestRepairLinksFindsTheFirstLocalLinkOfAProject(t *testing.T) {
	t.Parallel()
	m := store.New()
	m.Put(&store.Item{
		ID: "notes", Kind: "doc", Title: "Notes", Path: "NOTES.md", Rank: "a0",
		Body: "See [[notes]], [web](https://example.com), and `[code](ignored.md)`.",
	})
	before := buildIndex(t, m)
	m = m.Copy()
	m.Items["notes"].Body += "\n\n[guide]: absent.md"
	after := buildIndex(t, m)
	changes, err := RepairLinks(Write{Before: before, After: after, Preset: preset.V1, Dir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(changes.Broken) != 1 || changes.Broken[0].ID != "notes" || changes.Broken[0].Link != "absent.md" {
		t.Errorf("broken = %+v", changes.Broken)
	}
}
