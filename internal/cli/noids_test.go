package cli

import (
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// --no-ids goes with the reads, is refused with a reason by the commands that need IDs, and never goes with --json.
func TestCheckNoIDs(t *testing.T) {
	t.Parallel()
	hidden := &app{refs: &engine.Refs{Hidden: true}}
	for _, name := range []string{"show", "list", "summary", "version"} {
		if err := hidden.checkNoIDs(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"history", "set", "batch"} {
		if err := hidden.checkNoIDs(name); err == nil {
			t.Errorf("%s took --no-ids", name)
		}
	}
	if err := (&app{refs: &engine.Refs{Hidden: true}, json: true}).checkNoIDs("list"); err == nil {
		t.Error("--no-ids went with --json")
	}
	if err := (&app{refs: &engine.Refs{}}).checkNoIDs("history"); err != nil {
		t.Errorf("without --no-ids: %v", err)
	}
}
