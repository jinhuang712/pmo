package engine

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Only open work and open screens can wait for a person: not a question, which others wait for, nor what waits by choice, is done, or
// is no work at all.
func TestCanWaitIsForOpenWorkAlone(t *testing.T) {
	t.Parallel()
	p := preset.V1
	for _, tc := range []struct {
		row  index.Row
		want bool
	}{
		{index.Row{Kind: "feature", Status: "building"}, true},
		{index.Row{Kind: "task", Status: "idea"}, true},
		{index.Row{Kind: "bug", Status: "claimed"}, true},
		{index.Row{Kind: "issue", Class: "todo", Status: "agreed"}, true},
		{index.Row{Kind: "feature", Status: "halted"}, true},
		{index.Row{Kind: "screen", Class: "part", Status: "claimed"}, true},
		{index.Row{Kind: "screen", Status: "verified"}, false},
		{index.Row{Kind: "issue", Class: "discussion", Status: "idea"}, false},
		{index.Row{Kind: "feature", Status: "on-hold"}, false},
		{index.Row{Kind: "feature", Status: "verified"}, false},
		{index.Row{Kind: "feature", Status: "not-planned"}, false},
		{index.Row{Kind: "design"}, false},
		{index.Row{Kind: "checkpoint", Status: "building"}, false},
	} {
		if got := CanWait(p, tc.row); got != tc.want {
			t.Errorf("CanWait(%s %s %s) = %v", tc.row.Kind, tc.row.Class, tc.row.Status, got)
		}
	}
}
