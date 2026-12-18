package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// replacedNote says what replaced a decision or a design rule, and which guidance is current now, by the IDs of the
// items, or by their titles under --no-ids. It gives "" for an item that nothing replaces.
func (c *call) replacedNote(r *engine.Replacement) string {
	if r == nil {
		return ""
	}
	names := func(ids []string) string {
		out := make([]string, len(ids))
		for i, id := range ids {
			out[i] = c.knownName(id)
		}
		return strings.Join(out, " and ")
	}
	note := "replaced by " + names(r.By)
	if len(r.Current) == 0 {
		return note + ", in a loop that leaves no current guidance"
	}
	if names(r.Current) != names(r.By) {
		note += ", now " + names(r.Current)
	}
	if len(r.Current) > 1 {
		note += ", which all stand until one replaces the others"
	}
	if r.Loop {
		note += ", and a chain of it loops"
	}
	return note
}
