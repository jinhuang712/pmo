package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jinhuang712/pmo/internal/engine"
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
	sf, found := c.engine().StoreForm()
	if found {
		sf.Path = c.shownPath(sf.Path)
	}
	if c.json {
		out := map[string]any{
			"pmo": shownVersion(), "format": engine.FormatVersion, "formats": engine.FormatVersions(),
			"packed": engine.PackedVersion,
		}
		if found {
			out["store"] = sf
		}
		return c.printJSON(out)
	}
	c.printf("pmo %s  formats", shownVersion())
	for _, v := range engine.FormatVersions() {
		c.printf(" %d", v)
	}
	c.printf("  packed %d\n", engine.PackedVersion)
	return nil
}

// shownPath is a path as a person in the working folder names it, relative to it. The working folder is that of the
// run, or that of the process when the run names none.
func (c *call) shownPath(path string) string {
	dir := c.env.Dir
	if dir == "" {
		dir, _ = os.Getwd()
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return path
	}
	return rel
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
	conflicts, err := engine.MergeStore(pos[0], pos[1], pos[2])
	if me, ok := errors.AsType[*engine.MergeError](err); ok {
		return fail("merge-file: %v", me)
	}
	if err != nil {
		return err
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
// same lines it keeps ours and says the doc is out of date. A file over its limit is the one thing that fails it.
func (c *call) mergeDoc() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 4, 4, "<base> <ours> <theirs> <path>"); err != nil {
		return err
	}
	if err := engine.MergeDoc(pos[0], pos[1], pos[2]); err != nil {
		if engine.IsUsage(err) {
			return err
		}
		fmt.Fprintf(c.env.Stderr, "pmo: %s is out of date (%v) until `pmo render` writes it again, which the hooks of `pmo init` do\n", pos[3], err)
	}
	return nil
}

// mergeAttrs is the merge driver git calls for .gitattributes.
func (c *call) mergeAttrs() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 3, 3, "<base> <ours> <theirs>"); err != nil {
		return err
	}
	clean, err := engine.MergeAttrs(pos[0], pos[1], pos[2])
	if engine.IsUsage(err) {
		return err
	}
	if err != nil {
		return fail("merge-attrs: %v", err)
	}
	if !clean {
		return &exitError{code: ExitFail, quiet: true}
	}
	return nil
}
