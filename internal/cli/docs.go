package cli

import (
	"fmt"
	"slices"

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
	switch {
	case c.json:
		if err := c.printJSON(results); err != nil {
			return err
		}
	case check:
		c.sayDocsLeft(results)
		c.printStale(results)
	default:
		c.sayDocsLeft(results)
		c.printWritten(results)
	}
	if stale {
		return reported()
	}
	return nil
}

// printStale prints each doc that is not as the store would write it. A doc left as a newer pmo wrote it is said on
// stderr, once.
func (c *call) printStale(results []engine.DocResult) {
	for _, r := range results {
		if r.Action != "current" && r.Action != "left" {
			c.printf("%s  %s\n", r.File, r.Action)
		}
	}
}

// printWritten prints a line for each file that render wrote or removed, and then one line that counts the files
// it left as they were. A project has dozens of docs and a run changes few, so a line for each would bury the change.
func (c *call) printWritten(results []engine.DocResult) {
	same := 0
	for _, r := range results {
		switch r.Action {
		case "left":
			continue // said on stderr: a hook reads these lines, and tells a person to commit each doc that is not unchanged
		case "unchanged":
			same++
			continue
		}
		c.printf("%s  %s\n", r.Action, r.File)
	}
	switch same {
	case 0:
	case 1:
		c.printf("unchanged  1 file\n")
	default:
		c.printf("unchanged  %d files\n", same)
	}
}

// sayDocsLeft says, once, that the docs were left as a newer pmo wrote them, and which versions the two are.
func (c *call) sayDocsLeft(results []engine.DocResult) {
	n, by := 0, ""
	for _, r := range results {
		if r.Action == "left" {
			n, by = n+1, r.By
		}
	}
	if n == 0 {
		return
	}
	docs := "docs"
	if n == 1 {
		docs = "doc"
	}
	fmt.Fprintf(c.env.Stderr, "pmo: left %d %s as pmo %s wrote them; this is pmo %s, which is older and does not write over them: upgrade pmo\n", n, docs, by, Version)
}

func (c *call) check() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return c.checkReady(pos)
	}
	found, err := c.engine().Check()
	if err != nil {
		return err
	}
	for _, r := range found.Reminders {
		if len(r.IDs) > 0 && !r.Files {
			c.refs.Mark()
		}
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
			if p.ID != "" && p.ID[0] != '.' { // .settings is no item
				c.refs.Mark()
			}
			c.printf("%s\n", p)
		}
	}
	if len(problems) > 0 {
		return reported()
	}
	return nil
}

// checkReady says for each item what stands between it and its done status, and ends the command with the code that
// says there is something when any item has a gap.
func (c *call) checkReady(ids []string) error {
	ready, err := c.engine().Ready(ids)
	if err != nil {
		return err
	}
	if err := c.printReadiness(ready); err != nil {
		return err
	}
	if slices.ContainsFunc(ready, func(r engine.Readiness) bool { return !r.Ready }) {
		return reported()
	}
	return nil
}

func (c *call) printReadiness(ready []engine.Readiness) error {
	if !c.json {
		for _, r := range ready {
			c.printReady(r)
		}
		return nil
	}
	if len(ready) == 1 {
		return c.printJSON(ready[0])
	}
	return c.printJSON(ready)
}

func (c *call) printReady(r engine.Readiness) {
	c.refs.Mark()
	if r.Ready {
		c.printf("%s  ready\n", r.ID)
		return
	}
	for _, g := range r.Gaps {
		if g.Gap == engine.GapProof {
			c.printf("%s  %s  -  %s\n", r.ID, g.Gap, g.Title)
			continue
		}
		c.printf("%s  %s  %s  %s\n", r.ID, g.Gap, g.ID, g.Title)
	}
}
