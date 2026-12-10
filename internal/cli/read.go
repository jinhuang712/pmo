package cli

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func (c *call) list() error {
	var q engine.ListRequest
	var kinds, statuses, priorities, classes, efforts, tags stringList
	c.flags()
	c.fs.Var(&kinds, "kind", "keep items of this kind")
	c.fs.Var(&statuses, "status", "keep items with this status")
	c.fs.Var(&priorities, "priority", "keep items with this priority")
	c.fs.Var(&classes, "class", "keep items with this class")
	c.fs.Var(&efforts, "effort", "keep items with this effort")
	c.fs.Var(&tags, "tag", "keep items with this tag")
	c.fs.StringVar(&q.In, "in", "", "keep the descendants of this item")
	c.fs.StringVar(&q.Checkpoint, "checkpoint", "", "keep what this checkpoint delivers, in the order of its work")
	c.fs.BoolVar(&q.Unplanned, "unplanned", false, "keep work items that no checkpoint delivers")
	c.fs.BoolVar(&q.Open, "open", false, "keep the items that are not done and not put away")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	q.Kinds, q.Statuses, q.Priorities, q.Classes, q.Efforts, q.Tags = kinds, statuses, priorities, classes, efforts, tags
	rows, err := c.engine().List(q)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(rows)
	}
	for _, r := range rows {
		c.printf("%s  %s  %s  %s  %s  %s\n", r.ID, r.NumberOrMark(), orDash(r.Status), orDash(r.Priority), r.Kind, r.Title)
	}
	return nil
}

func (c *call) tree() error {
	var q engine.TreeRequest
	c.flags()
	c.fs.StringVar(&q.In, "in", "", "print only this item and what is under it")
	c.fs.BoolVar(&q.Full, "full", false, "print the body of each item too")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 1, "[<kind>]"); err != nil {
		return err
	}
	q.Kinds = pos
	t, err := c.engine().Tree(q)
	if err != nil {
		return err
	}
	switch {
	case c.json:
		return c.printJSON(t.Roots)
	case len(q.Kinds) > 0:
		c.printByModule(t.Groups)
		return nil
	}
	c.printTree(t.Roots, 0)
	return nil
}

// printByModule prints the tree of one kind: the items under no module first,
// and then the items of each module under a line that names it, since the
// numbers start again in each module.
func (c *call) printByModule(groups []engine.TreeGroup) {
	for _, g := range groups {
		level := 0
		if g.Module != nil {
			c.printf("%s\n", c.treeLine(g.Module))
			level = 1
		}
		c.printTree(g.Nodes, level)
	}
}

func (c *call) printTree(ns []*engine.TreeNode, level int) {
	for _, n := range ns {
		c.printf("%s%s\n", strings.Repeat("  ", level), c.treeLine(n))
		if n.Body != "" {
			c.printf("\n%s\n\n", n.Body)
		}
		c.printTree(n.Children, level+1)
	}
}

func (c *call) treeLine(r *engine.TreeNode) string {
	s := r.Label()
	if mark := r.Mark(c.p); mark != "" {
		s = mark + " " + s
	}
	if r.Summary != "" {
		s += " — " + r.Summary
	}
	if r.Work != nil {
		s += fmt.Sprintf("  %d of %d verified", r.Work.Done, r.Work.Of)
	}
	return s + "  [" + r.ID + "]"
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
