package views

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// An open checkpoint whose text names an item it delivers restates its links; naming another item, or a closed
// checkpoint's text, does not count.
func TestACheckpointsTextThatNamesItsWorkRestatesItsLinks(t *testing.T) {
	rows := []index.Row{
		{ID: "open", Kind: "checkpoint", Status: "building"},
		{ID: "other", Kind: "checkpoint", Status: "agreed"},
		{ID: "done", Kind: "checkpoint", Status: "verified"},
		{ID: "a", Kind: "feature"},
		{ID: "b", Kind: "feature"},
	}
	links := []index.LinkRow{{Src: "open", Type: "delivers", Dst: "a"}, {Src: "other", Type: "delivers", Dst: "b"}, {Src: "done", Type: "delivers", Dst: "a"}}
	r := newRoad(preset.V1, rows, links)
	f := files{bodies: map[string]string{"open": "Delivers (1):\n\n- [[a]]", "other": "Waits on [[a]] and [[open]].", "done": "Delivered [[a]]."}}
	for id, want := range map[string]bool{"open": true, "other": false, "done": false, "a": false} {
		if got := r.restatesWork(r.byID[id], f); got != want {
			t.Errorf("%s: %v, want %v", id, got, want)
		}
	}
}
