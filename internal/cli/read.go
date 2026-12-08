package cli

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// checkValues refuses a filter value that the preset does not know.
func checkValues(what string, vals, known []string) error {
	for _, v := range vals {
		found := false
		for _, k := range known {
			found = found || k == v
		}
		if !found {
			return fail("%s %q is not one of: %s", what, v, strings.Join(known, ", "))
		}
	}
	return nil
}

// listFlags are the filters of list.
type listFlags struct {
	kinds, statuses, priorities stringList
	classes, efforts, tags      stringList
	in                          string
}

func (c *call) list() error {
	var lf listFlags
	c.flags()
	c.fs.Var(&lf.kinds, "kind", "keep items of this kind")
	c.fs.Var(&lf.statuses, "status", "keep items with this status")
	c.fs.Var(&lf.priorities, "priority", "keep items with this priority")
	c.fs.Var(&lf.classes, "class", "keep items with this class")
	c.fs.Var(&lf.efforts, "effort", "keep items with this effort")
	c.fs.Var(&lf.tags, "tag", "keep items with this tag")
	c.fs.StringVar(&lf.in, "in", "", "keep the descendants of this item")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 0, "no arguments"); err != nil {
		return err
	}
	if err := lf.validate(c.p); err != nil {
		return err
	}
	return c.read(func(_ string, x *index.Index) error { return c.printList(x, lf) })
}

func (lf listFlags) validate(p *preset.Preset) error {
	for _, chk := range []error{
		checkValues("kind", lf.kinds, p.KindNames()),
		checkValues("status", lf.statuses, p.StatusNames()),
		checkValues("priority", lf.priorities, p.Priorities),
		checkValues("class", lf.classes, p.AllClasses()),
		checkValues("effort", lf.efforts, p.Efforts),
	} {
		if chk != nil {
			return chk
		}
	}
	return nil
}

func (c *call) printList(x *index.Index, lf listFlags) error {
	f := index.Filter{Kinds: lf.kinds, Statuses: lf.statuses, Priorities: lf.priorities, Classes: lf.classes, Efforts: lf.efforts, Tags: lf.tags}
	if lf.in != "" {
		id, err := x.Resolve(lf.in)
		if err != nil {
			return fail("--in: %v", err)
		}
		f.In = id
	}
	rows, err := x.List(f)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(nonNil(rows))
	}
	for _, r := range rows {
		c.printf("%s  %s  %s  %s  %s  %s\n", r.ID, r.NumberOrMark(), orDash(r.Status), orDash(r.Priority), r.Kind, r.Title)
	}
	return nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// treeNode is an item with the items under it, as tree prints them.
type treeNode struct {
	index.Row
	Body     string      `json:"body,omitempty"` // with --full
	Children []*treeNode `json:"children"`
}

// treeAsk is what tree was asked to print.
type treeAsk struct {
	kinds []string // one kind, or none for every kind
	in    string
	full  bool
}

func (c *call) tree() error {
	var ask treeAsk
	c.flags()
	c.fs.StringVar(&ask.in, "in", "", "print only this item and what is under it")
	c.fs.BoolVar(&ask.full, "full", false, "print the body of each item too")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 1, "[<kind>]"); err != nil {
		return err
	}
	if err := checkValues("kind", pos, c.p.KindNames()); err != nil {
		return err
	}
	ask.kinds = pos
	return c.read(func(_ string, x *index.Index) error {
		roots, err := c.gatherTree(x, ask)
		if err != nil {
			return err
		}
		return c.showTree(x, roots, ask)
	})
}

// gatherTree arranges the items that were asked for under their parents.
func (c *call) gatherTree(x *index.Index, ask treeAsk) ([]*treeNode, error) {
	rows, err := c.treeRows(x, index.Filter{Kinds: ask.kinds}, ask.in)
	if err != nil {
		return nil, err
	}
	roots := buildTree(rows)
	if !ask.full {
		return roots, nil
	}
	return roots, fillBodies(x, roots)
}

func (c *call) showTree(x *index.Index, roots []*treeNode, ask treeAsk) error {
	switch {
	case c.json:
		return c.printJSON(nonNil(roots))
	case len(ask.kinds) > 0:
		return c.printByModule(x, roots)
	}
	c.printTree(roots, 0)
	return nil
}

// printByModule prints the tree of one kind: the items under no module first,
// and then the items of each module under a line that names it, since the
// numbers start again in each module.
func (c *call) printByModule(x *index.Index, roots []*treeNode) error {
	order := []string{""}
	groups := map[string][]*treeNode{}
	for _, n := range roots {
		if _, ok := groups[n.Module]; !ok && n.Module != "" {
			order = append(order, n.Module)
		}
		groups[n.Module] = append(groups[n.Module], n)
	}
	for _, module := range order {
		level := 0
		if module != "" {
			m, ok, err := x.Get(module)
			if err != nil || !ok {
				return fail("module %s vanished", module)
			}
			c.printf("%s\n", c.treeLine(m))
			level = 1
		}
		c.printTree(groups[module], level)
	}
	return nil
}

func (c *call) printTree(ns []*treeNode, level int) {
	for _, n := range ns {
		c.printf("%s%s\n", strings.Repeat("  ", level), c.treeLine(n.Row))
		if n.Body != "" {
			c.printf("\n%s\n\n", n.Body)
		}
		c.printTree(n.Children, level+1)
	}
}

// fillBodies gives each item of the tree its body.
func fillBodies(x *index.Index, ns []*treeNode) error {
	for _, n := range ns {
		var err error
		if n.Body, err = x.Body(n.ID); err != nil {
			return err
		}
		if err := fillBodies(x, n.Children); err != nil {
			return err
		}
	}
	return nil
}

// treeRows lists the rows to print, in tree order. With in, it is that item and what is under it.
func (c *call) treeRows(x *index.Index, f index.Filter, in string) ([]index.Row, error) {
	if in == "" {
		return x.List(f)
	}
	id, err := x.Resolve(in)
	if err != nil {
		return nil, fail("--in: %v", err)
	}
	f.In = id
	rows, err := x.List(f)
	if err != nil {
		return nil, err
	}
	top, _, err := x.Get(id)
	if err != nil {
		return nil, err
	}
	if len(f.Kinds) == 0 || top.Kind == f.Kinds[0] {
		rows = append([]index.Row{top}, rows...)
	}
	return rows, nil
}

// buildTree arranges rows, which are in tree order, under their parents. A row whose parent is not among them is a root.
func buildTree(rows []index.Row) []*treeNode {
	nodes := map[string]*treeNode{}
	for _, r := range rows {
		nodes[r.ID] = &treeNode{Row: r, Children: []*treeNode{}}
	}
	var roots []*treeNode
	for _, r := range rows {
		n := nodes[r.ID]
		if p, ok := nodes[r.EParent]; ok && r.EParent != "" && r.EParent != r.ID {
			p.Children = append(p.Children, n)
		} else {
			roots = append(roots, n)
		}
	}
	return roots
}

func (c *call) treeLine(r index.Row) string {
	s := r.Label()
	if mark := r.Mark(c.p); mark != "" {
		s = mark + " " + s
	}
	if r.Summary != "" {
		s += " — " + r.Summary
	}
	return s + "  [" + r.ID + "]"
}
