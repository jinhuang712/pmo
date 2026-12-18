package cli

import (
	"fmt"
	"strings"
)

// takesDryRun says whether the command takes --dry-run: a command that changes the store, and that a person runs
// on its own. `skills` takes it for its `install`, which writes files outside the store. A line of a batch does not, since the batch takes it for all its lines.
func (c *call) takesDryRun() bool {
	if c.inBatch {
		return false
	}
	switch c.name {
	case "batch", "import", "replace", "skills":
		return true
	}
	_, ok := batchPlan(c.name)
	return ok
}

// sayDryRun ends a dry run that went well: it says on stderr, whatever --quiet says, that nothing was written and
// which files a real run would write or remove.
func (c *call) sayDryRun() {
	if !c.dry {
		return
	}
	c.flushHints() // the line of the dry run is the last on stderr
	var files []string
	if c.preview != nil {
		files = c.preview.Files()
	}
	if len(files) == 0 {
		_, _ = fmt.Fprintln(c.env.Stderr, "pmo: dry run: nothing written; no file would change")
		return
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: dry run: nothing written; would write %s\n", strings.Join(files, ", "))
}
