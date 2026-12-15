package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
)

// The times of an item come from git: the time of the first commit for an item as that commit left it, the time of
// the last move to its status, or of its last change when git saw no move, and none with no history.
func TestTheTimesOfAnItemComeFromItsHistory(t *testing.T) {
	times := map[string]*history.Times{
		"first": {Added: 100, Changed: 100, Moves: []history.Move{{Status: "idea", At: 100}}, Initial: true},
		"moved": {Added: 100, Changed: 300, Moves: []history.Move{{Status: "idea", At: 100}, {Status: "building", At: 200}}, Initial: true},
		"none":  {Added: 150, Changed: 250},
	}
	b := &factBuilder{}
	b.times = func() map[string]*history.Times { return times }
	for _, c := range []struct {
		row            index.Row
		changed, stage int64
	}{
		{index.Row{ID: "first", Status: "idea"}, 100, 100},
		{index.Row{ID: "moved", Status: "building"}, 300, 200},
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

func orZero(at *int64) int64 {
	if at == nil {
		return 0
	}
	return *at
}
