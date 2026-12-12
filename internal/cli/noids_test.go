package cli

import (
	"encoding/json"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// A JSON result holds a reference when a key that carries IDs or numbers has a value, at any depth.
func TestHoldsRefReadsTheKeysOfTheJSON(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		`[{"id":"a","title":"A"}]`:                true,
		`{"count":3}`:                             false,
		`{"blocks":[{"items":[{"number":"2"}]}]}`: true,
		`{"number":"-","ids":[]}`:                 false,
		`{"pmo":"0.1.10","formats":[1,2]}`:        false,
	} {
		var v any
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			t.Fatal(err)
		}
		if got := holdsRef(v); got != want {
			t.Errorf("%s: %v, want %v", text, got, want)
		}
	}
}

// --no-ids goes with the reads, is refused with a reason by the commands that need IDs, and never goes with --json.
func TestCheckNoIDs(t *testing.T) {
	t.Parallel()
	hidden := &app{refs: &engine.Refs{Hidden: true}}
	for _, name := range []string{"show", "list", "summary", "tags", "version"} {
		if err := hidden.checkNoIDs(name); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"matrix", "history", "set", "batch"} {
		if err := hidden.checkNoIDs(name); err == nil {
			t.Errorf("%s took --no-ids", name)
		}
	}
	if err := (&app{refs: &engine.Refs{Hidden: true}, json: true}).checkNoIDs("list"); err == nil {
		t.Error("--no-ids went with --json")
	}
	if err := (&app{refs: &engine.Refs{}}).checkNoIDs("matrix"); err != nil {
		t.Errorf("without --no-ids: %v", err)
	}
}
