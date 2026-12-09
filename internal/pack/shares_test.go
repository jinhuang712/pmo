package pack

import (
	"fmt"
	"testing"
)

// TestRebaseShares replays this repository's history and the one of
// PMO_BENCH_REPO with several shares of RebaseShare, and prints what each
// gives: the comment on RebaseShare holds its numbers. It is slow, so it
// runs only when PMO_BENCH_REPO is set.
func TestRebaseShares(t *testing.T) {
	bench := benchRepo(t)
	defer func() { rebaseShare = RebaseShare }()
	for _, dir := range []string{ownRepo(t), bench} {
		versions := history(t, dir)
		texts := make([][]byte, len(versions))
		for k, v := range versions {
			texts[k] = v.text
		}
		textLoose, textPacked := gitCost(t, texts)
		t.Logf("%d versions, from %d to %d bytes of text", len(versions),
			itemText(versions[0].items), itemText(versions[len(versions)-1].items))
		for _, share := range []int{20, 40, 80, 100, 150, 200, 400, neverRebase} {
			rebaseShare = share
			t.Log(shareLine(t, versions, share, textLoose, textPacked))
		}
	}
}

func shareLine(t *testing.T, versions []version, share, textLoose, textPacked int) string {
	files := replay(t, versions)
	bases, worst := 0, 0.0
	for k, data := range files {
		if p, err := Read(data); err == nil && len(p.changes) == 0 {
			bases++
		}
		worst = max(worst, ratio(len(data), itemText(versions[k].items)))
	}
	loose, packed := gitCost(t, files)
	last := len(files) - 1
	return fmt.Sprintf("share %3d%%: %2d bases, largest file %.1f%%, last %.1f%%, git before gc %.2f x, after gc %.2f x",
		share, bases, worst, ratio(len(files[last]), itemText(versions[last].items)),
		float64(loose)/float64(textLoose), float64(packed)/float64(textPacked))
}

// neverRebase is a share that no history here reaches, so the first base stays.
const neverRebase = 100000

func ratio(a, b int) float64 { return 100 * float64(a) / float64(b) }
