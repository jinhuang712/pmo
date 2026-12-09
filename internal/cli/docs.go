package cli

import (
	"fmt"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) render() error {
	var check bool
	c.flags()
	c.fs.BoolVar(&check, "check", false, "write nothing; exit 4 when a doc is out of date")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	sync := c.engine().Render
	if check {
		sync = c.engine().CheckDocs
	}
	results, err := sync()
	if err != nil {
		return err
	}
	return c.reportDocs(results, check)
}

func (c *call) reportDocs(results []engine.DocResult, check bool) error {
	stale := false
	for _, r := range results {
		stale = stale || r.Action == "out-of-date" || r.Action == "missing" || r.Action == "stale"
	}
	if err := c.printDocs(results, check); err != nil {
		return err
	}
	if stale {
		return reported()
	}
	return nil
}

func (c *call) printDocs(results []engine.DocResult, check bool) error {
	if c.json {
		return c.printJSON(results)
	}
	for _, r := range results {
		switch {
		case !check:
			c.printf("%s  %s\n", r.Action, r.File)
		case r.Action != "current":
			c.printf("%s  %s\n", r.File, r.Action)
		}
	}
	return nil
}

func (c *call) check() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	found, err := c.engine().Check()
	if err != nil {
		return err
	}
	for _, r := range found.Reminders {
		fmt.Fprintf(c.env.Stderr, "pmo: reminder: %s\n", r)
	}
	return c.reportProblems(found.Problems)
}

// reportProblems prints the problems, and ends the command with the code that says there are some.
func (c *call) reportProblems(problems []engine.Problem) error {
	if c.json {
		if err := c.printJSON(problems); err != nil {
			return err
		}
	} else {
		for _, p := range problems {
			c.printf("%s\n", p)
		}
	}
	if len(problems) > 0 {
		return reported()
	}
	return nil
}
