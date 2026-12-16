package cli

import (
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestOwnershipHintsKeepCountsWhenNamesAreCut(t *testing.T) {
	var applied engine.Applied
	applied.HasOpenCheckpoint = true
	applied.Unplanned = map[string]string{"foxtrot": "", "bravo": "", "charlie": "", "delta": "", "echo": "", "alpha": ""}
	applied.Multiple = map[string][]string{"shared": {"one", "two"}, "other": {"first", "second"}}
	got := ownershipHints(applied)
	if len(got) != 2 || !strings.Contains(got[0].text, "multiple checkpoints deliver other (first, second)") ||
		!strings.Contains(got[0].text, "2 items affected") {
		t.Fatalf("conflicts: %+v", got)
	}
	if !strings.Contains(got[1].text, "6 unplanned items (alpha, bravo, charlie, delta, echo, …)") ||
		!strings.Contains(got[1].text, "pmo list --open --schedulable true --owner :none") {
		t.Fatalf("unplanned: %+v", got)
	}
}
