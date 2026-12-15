package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
)

// sinceFirst stands for a time since the first commit in the table of a test, which no recorded time can be.
const sinceFirst = -1

// The times of an item come from git: since the first commit for an item as that commit left it, the time of the last
// move to its status, or of its last change when git saw no move, and none with no history.
func TestTheTimesOfAnItemComeFromItsHistory(t *testing.T) {
	times := map[string]*history.Times{
		"first": {Added: 100, Changed: 100, Moves: []history.Move{{Status: "idea", At: 100}}, Initial: true},
		"moved": {Added: 100, Changed: 300, Moves: []history.Move{{Status: "idea", At: 100}, {Status: "building", At: 200}}, Initial: true},
		"kept":  {Added: 100, Changed: 300, Moves: []history.Move{{Status: "idea", At: 100}}, Initial: true},
		"none":  {Added: 150, Changed: 250},
	}
	b := &factBuilder{}
	b.times = func() map[string]*history.Times { return times }
	for _, c := range []struct {
		row            index.Row
		changed, stage int64
	}{
		{index.Row{ID: "first", Status: "idea"}, sinceFirst, sinceFirst},
		{index.Row{ID: "moved", Status: "building"}, 300, 200},
		{index.Row{ID: "kept", Status: "idea"}, 300, sinceFirst},
		{index.Row{ID: "none", Status: "idea"}, 250, 250},
		{index.Row{ID: "gone", Status: "idea"}, 0, 0},
	} {
		if got := orZero(b.changed(c.row)); got != c.changed {
			t.Errorf("%s changed %d, want %d", c.row.ID, got, c.changed)
		}
		if got := orZero(b.stageSince(c.row)); got != c.stage {
			t.Errorf("%s stage_since %d, want %d", c.row.ID, got, c.stage)
		}
	}
}

// orZero gives a time as the table of a test writes it: sinceFirst for a time since the first commit, and 0 for none.
func orZero(at *int64, atFirst bool) int64 {
	switch {
	case atFirst:
		return sinceFirst
	case at == nil:
		return 0
	}
	return *at
}
