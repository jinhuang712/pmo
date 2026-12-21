package pack

import (
	"bytes"
	"fmt"
	"sync/atomic"
	"testing"
)

// checkReplay replays versions, checks that every file reads back to its
// version, and that the last file is at most limit percent of the text of
// its items.
func checkReplay(t *testing.T, versions []version, limit float64) {
	files := replay(t, versions)
	var bases atomic.Int64
	if err := parallel(len(files), 1, func(lo, hi int) error {
		for k := lo; k < hi; k++ {
			isBase, err := verifyReplayFile(k, files[k], versions[k].items)
			if err != nil {
				return err
			}
			if isBase {
				bases.Add(1)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	last := files[len(files)-1]
	text := itemText(versions[len(versions)-1].items)
	share := 100 * float64(len(last)) / float64(text)
	t.Logf("%d versions, %d bases; last file %d bytes of %d bytes of item text: %.1f%%",
		len(files), bases.Load(), len(last), text, share)
	if share > limit {
		t.Errorf("the last file is %.1f%% of its text, over %.0f%%", share, limit)
	}
}

func verifyReplayFile(k int, data []byte, items []Item) (bool, error) {
	p, err := Read(data)
	if err != nil {
		return false, err
	}
	got, err := p.Items()
	if err != nil {
		return false, err
	}
	want, err := sortItems(items)
	if err != nil {
		return false, err
	}
	if !sameItems(got, want) {
		return false, fmt.Errorf("version %d does not read back", k)
	}
	return len(p.changes) == 0, nil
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
	t.Parallel()
	checkReplay(t, history(t, ownRepo(t)), 36)
}

func TestBenchHistorySize(t *testing.T) {
	checkReplay(t, history(t, benchRepo(t)), 30)
}
