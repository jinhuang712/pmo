package pack

import (
	"bytes"
	"testing"
)

// checkReplay replays versions, checks that every file reads back to its
// version, and that the last file is at most limit percent of the text of
// its items.
func checkReplay(t *testing.T, versions []version, limit float64) {
	files := replay(t, versions)
	bases := 0
	for k, data := range files {
		p, err := Read(data)
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Items()
		if err != nil {
			t.Fatal(err)
		}
		want, _ := sortItems(versions[k].items)
		if !sameItems(got, want) {
			t.Fatalf("version %d does not read back", k)
		}
		if len(p.changes) == 0 {
			bases++
		}
	}
	last := files[len(files)-1]
	text := itemText(versions[len(versions)-1].items)
	share := 100 * float64(len(last)) / float64(text)
	t.Logf("%d versions, %d bases; last file %d bytes of %d bytes of item text: %.1f%%",
		len(files), bases, len(last), text, share)
	if share > limit {
		t.Errorf("the last file is %.1f%% of its text, over %.0f%%", share, limit)
	}
}

func sameItems(a, b []Item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || !bytes.Equal(a[i].Head, b[i].Head) || !bytes.Equal(a[i].Body, b[i].Body) {
			return false
		}
	}
	return true
}

func TestOwnHistorySize(t *testing.T) {
	if testing.Short() {
		t.Skip("replay the repository history in the full suite")
	}
	checkReplay(t, history(t, ownRepo(t)), 36)
}

func TestBenchHistorySize(t *testing.T) {
	checkReplay(t, history(t, benchRepo(t)), 30)
}
