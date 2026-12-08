package cli

import (
	"errors"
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

// mergeDoc is the merge driver git calls for a generated doc. A doc can be
// written again from the store, so it never fails: where both sides changed the
// same lines it keeps ours and says the doc is out of date.
func (c *call) mergeDoc() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 4, 4, "<base> <ours> <theirs> <path>"); err != nil {
		return err
	}
	if err := c.mergeDocFiles(pos[0], pos[1], pos[2]); err != nil {
		fmt.Fprintf(c.env.Stderr, "pmo: %s is out of date (%v) until `pmo render` writes it again, which the hooks of `pmo init` do\n", pos[3], err)
		return nil
	}
	return nil
}

func (c *call) mergeDocFiles(basePath, oursPath, theirsPath string) error {
	base, err := os.ReadFile(filepath.Clean(basePath))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	ours, err := os.ReadFile(filepath.Clean(oursPath))
	if err != nil {
		return err
	}
	theirs, err := os.ReadFile(filepath.Clean(theirsPath))
	if err != nil {
		return err
	}
	out, conflict, err := merge.Text(base, ours, theirs)
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("both sides changed the same lines")
	}
	return store.WriteAtomic(oursPath, out)
}
