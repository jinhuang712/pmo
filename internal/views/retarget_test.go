package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// A body whose link to a heading reaches another item after a write is listed: the first of two equal headings moved
// to another doc leaves its anchor to the second. A body whose links still reach their items, and a write that moves
// nothing, list none.
func TestRetargetedBodiesAreThoseWhoseHeadingChangedHands(t *testing.T) {
	t.Parallel()
	m := store.New()
	m.Version = store.FormatVersion
	m.Put(&store.Item{ID: "log", Kind: "doc", Title: "Changelog", Path: "CHANGELOG.md", Rank: "a0"})
	m.Put(&store.Item{ID: "new-added", Kind: "section", Title: "Added", Parent: "log", Rank: "a0"})
	m.Put(&store.Item{ID: "old-added", Kind: "section", Title: "Added", Parent: "log", Rank: "a1"})
	m.Put(&store.Item{ID: "other", Kind: "doc", Title: "Other", Path: "OTHER.md", Rank: "a1"})
	m.Put(&store.Item{ID: "notes", Kind: "doc", Title: "Notes", Path: "NOTES.md", Rank: "a2"})
	m.Put(&store.Item{ID: "first", Kind: "section", Title: "First", Parent: "notes", Rank: "a0", Body: "[a](CHANGELOG.md#added)"})
	m.Put(&store.Item{ID: "plain", Kind: "section", Title: "Plain", Parent: "notes", Rank: "a1", Body: "[o](OTHER.md#other)"})
	before := buildIndex(t, m)
	same := Write{Before: before, After: buildIndex(t, m), Preset: preset.V1, Dir: t.TempDir()}
	if got, err := RepairLinks(same); err != nil || len(got.Kept) > 0 {
		t.Errorf("a write that moves nothing: %v %v", got, err)
	}
	m.Items["new-added"].Parent = "other"
	moved := Write{Before: before, After: buildIndex(t, m), Preset: preset.V1, Dir: same.Dir}
	if got, err := RepairLinks(moved); err != nil || len(got.Kept) != 1 || got.Bodies["first"] != "[a](OTHER.md#added)" {
		t.Errorf("the first Added moved away: %v %v", got, err)
	}
}
