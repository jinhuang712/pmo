package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// droppedKey is the key under which set tells in JSON what it dropped.
const droppedKey = "dropped"

// droppedLines tells on stdout, one line for each item, the result and the proof that a write took off it without
// being asked, with their text. They are part of the result, as the links are: the line of the item does not show
// that they are gone, and what is not committed yet stands nowhere else.
func droppedLines(dropped []engine.Dropped) []string {
	why := map[string]string{
		engine.DroppedByValue:  "its value is new",
		engine.DroppedByTarget: "its target is new",
		engine.DroppedByStatus: "it is open again",
	}
	out := make([]string, 0, len(dropped))
	for _, d := range dropped {
		var what []string
		if d.Result != "" {
			what = append(what, "result "+d.Result)
		}
		if d.Proof != "" {
			what = append(what, fmt.Sprintf("proof %q", d.Proof))
		}
		out = append(out, fmt.Sprintf("dropped from %s, as %s: %s", d.ID, why[d.Why], strings.Join(what, ", ")))
	}
	return out
}
