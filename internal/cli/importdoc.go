package cli

import (
	"fmt"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) importDoc() error {
	var q engine.Import
	c.flags()
	c.fs.StringVar(&q.ID, "id", "", "the ID of the doc; by default it is made from the file name")
	c.fs.StringVar(&q.In, "in", "", "put the doc under this module")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, 1, "<file>"); err != nil {
		return err
	}
	q.File = pos[0]
	done, err := c.engine().Import(q)
	if done != nil {
		c.sayPlanDocsRemoved(done.RemovedPlanDocs)
		c.sayDocsForVersion(done.DocsForVersion, byChange)
	}
	if err != nil {
		return err
	}
	for _, n := range done.Notes {
		fmt.Fprintf(c.env.Stderr, "pmo: note: %s: %s\n", done.Path, n)
	}
	if c.json {
		err = c.printJSON(map[string]any{"id": done.ID, "sections": done.Sections, "path": done.Path})
	} else {
		c.printf("%s  %d sections  %s\n", c.ref(done.ID), done.Sections, done.Path)
	}
	c.sayDryRun()
	return err
}
