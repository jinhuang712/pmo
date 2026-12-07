package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/merge"
	"github.com/jinhuang712/pmo/internal/store"
)

func (c *call) version() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(map[string]any{"pmo": Version, "format": store.FormatVersion})
	}
	c.printf("pmo %s  format %d\n", Version, store.FormatVersion)
	return nil
}

// mergeFile is the merge driver git calls: it writes the result to the second file.
func (c *call) mergeFile() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 3, 3, "<base> <ours> <theirs>"); err != nil {
		return err
	}
	var data [3][]byte
	for i, p := range pos {
		if data[i], err = os.ReadFile(filepath.Clean(p)); err != nil {
			return fail("%v", err)
		}
	}
	out, conflicts, err := merge.Merge(data[0], data[1], data[2])
	if err != nil {
		return fail("merge-file: %v", err)
	}
	if err := store.WriteAtomic(pos[1], out); err != nil {
		return fail("%v", err)
	}
	for _, cf := range conflicts {
		fmt.Fprintln(c.env.Stderr, cf)
	}
	if len(conflicts) > 0 {
		return &exitError{code: ExitFail, quiet: true}
	}
	return nil
}
