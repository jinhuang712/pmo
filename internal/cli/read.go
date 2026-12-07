package cli

import (
	"fmt"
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
	in                          string
}

func (c *call) list() error {
	var lf listFlags
	c.flags()
	c.fs.Var(&lf.kinds, "kind", "keep items of this kind")
	c.fs.Var(&lf.statuses, "status", "keep items with this status")
	c.fs.Var(&lf.priorities, "priority", "keep items with this priority")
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
	} {
		if chk != nil {
			return chk
		}
	}
	return nil
}

func (c *call) printList(x *index.Index, lf listFlags) error {
	f := index.Filter{Kinds: lf.kinds, Statuses: lf.statuses, Priorities: lf.priorities}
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
		c.printf("%s  %s  %s  %s  %s  %s\n", r.ID, r.NumberOrMark(), r.Status, orDash(r.Priority), r.Kind, r.Title)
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
	Children []*treeNode `json:"children"`
}

func (c *call) tree() error {
	var in string
	c.flags()
	c.fs.StringVar(&in, "in", "", "print only this item and what is under it")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 0, 1, "[<kind>]"); err != nil {
		return err
	}
	var f index.Filter
	if len(pos) == 1 {
		if err := checkValues("kind", pos, c.p.KindNames()); err != nil {
			return err
		}
		f.Kinds = pos
	}
	return c.read(func(_ string, x *index.Index) error {
		rows, err := c.treeRows(x, f, in)
		if err != nil {
			return err
		}
		roots := buildTree(rows)
		if c.json {
			return c.printJSON(nonNil(roots))
		}
		c.printTree(roots, 0)
		return nil
	})
}

func (c *call) printTree(ns []*treeNode, level int) {
	for _, n := range ns {
		c.printf("%s%s\n", strings.Repeat("  ", level), c.treeLine(n.Row))
		c.printTree(n.Children, level+1)
	}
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
	s := c.p.Mark(r.Status) + " " + r.NumberOrMark() + " " + r.Title
	if r.Summary != "" {
		s += " — " + r.Summary
	}
	return s + "  [" + r.ID + "]"
}

// showItem is what show prints as JSON.
type showItem struct {
	index.Row
	Was        []string   `json:"was,omitempty"`
	Body       string     `json:"body,omitempty"`
	ParentItem *showRef   `json:"parent_item,omitempty"`
	Children   []showRef  `json:"children"`
	Links      []showLink `json:"links"`
	ReferredBy []showRef  `json:"referred_by"`
}

type showRef struct {
	ID     string `json:"id"`
	Number string `json:"number"`
	Status string `json:"status,omitempty"`
	Title  string `json:"title"`
}

type showLink struct {
	Type      string `json:"type"`
	Direction string `json:"direction"` // "out" or "in"
	showRef
	Missing bool `json:"missing,omitempty"`
}

func refOf(r index.Row) showRef {
	return showRef{ID: r.ID, Number: r.NumberOrMark(), Status: r.Status, Title: r.Title}
}

func (c *call) show() error {
	c.flags()
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return err
	}
	return c.read(func(_ string, x *index.Index) error {
		id, err := x.Resolve(pos[0])
		if err != nil {
			return fail("%v", err)
		}
		it, err := c.gatherShow(x, id)
		if err != nil {
			return err
		}
		if c.json {
			return c.printJSON(it)
		}
		c.printShow(it)
		return nil
	})
}

func (c *call) gatherShow(x *index.Index, id string) (*showItem, error) {
	r, _, err := x.Get(id)
	if err != nil {
		return nil, err
	}
	it := &showItem{Row: r, Children: []showRef{}, Links: []showLink{}, ReferredBy: []showRef{}}
	if it.Body, err = x.Body(id); err != nil {
		return nil, err
	}
	if it.Was, err = x.Was(id); err != nil {
		return nil, err
	}
	if p, ok, err := x.Get(r.Parent); err != nil {
		return nil, err
	} else if ok {
		ref := refOf(p)
		it.ParentItem = &ref
	}
	kids, err := x.Children(id)
	if err != nil {
		return nil, err
	}
	for _, k := range kids {
		it.Children = append(it.Children, refOf(k))
	}
	if err := c.gatherLinks(x, id, it); err != nil {
		return nil, err
	}
	refs, err := x.ReferredBy(id)
	if err != nil {
		return nil, err
	}
	for _, rr := range refs {
		it.ReferredBy = append(it.ReferredBy, refOf(rr))
	}
	return it, nil
}

func (c *call) gatherLinks(x *index.Index, id string, it *showItem) error {
	out, err := x.LinksOut(id)
	if err != nil {
		return err
	}
	in, err := x.LinksIn(id)
	if err != nil {
		return err
	}
	for _, e := range out {
		l := showLink{Type: e.Type, Direction: "out", showRef: refOf(e.Other), Missing: e.Missing()}
		if e.Missing() {
			l.showRef = showRef{ID: e.OtherID}
		}
		it.Links = append(it.Links, l)
	}
	for _, e := range in {
		name := e.Type + "-from"
		if lt, ok := c.p.LinkType(e.Type); ok {
			name = lt.Inverse
		}
		it.Links = append(it.Links, showLink{Type: name, Direction: "in", showRef: refOf(e.Other)})
	}
	return nil
}

func (c *call) printShow(it *showItem) {
	c.printf("%s  %s  %s\n", it.ID, it.NumberOrMark(), it.Kind)
	c.printf("title:    %s\n", it.Title)
	if len(it.Was) > 0 {
		c.printf("was:      %s\n", strings.Join(it.Was, ", "))
	}
	if it.Summary != "" {
		c.printf("summary:  %s\n", it.Summary)
	}
	c.printf("status:   %s %s\n", c.p.Mark(it.Status), it.Status)
	if it.Priority != "" {
		c.printf("priority: %s\n", it.Priority)
	}
	switch {
	case it.ParentItem != nil:
		c.printf("parent:   %s  %s  %s\n", it.ParentItem.ID, it.ParentItem.Number, it.ParentItem.Title)
	case it.Parent != "":
		c.printf("parent:   %s  (missing)\n", it.Parent)
	}
	printSection(c, "children:", it.Children, func(r showRef) string {
		return fmt.Sprintf("%s  %s  %s  %s", r.ID, r.Number, r.Status, r.Title)
	})
	printSection(c, "links:", it.Links, func(l showLink) string {
		if l.Missing {
			return fmt.Sprintf("%s  %s  (missing)", l.Type, l.ID)
		}
		return fmt.Sprintf("%s  %s  %s  %s", l.Type, l.ID, l.Number, l.Title)
	})
	printSection(c, "referred by:", it.ReferredBy, func(r showRef) string {
		return fmt.Sprintf("%s  %s  %s", r.ID, r.Number, r.Title)
	})
	if it.Body != "" {
		c.printf("\n%s\n", it.Body)
	}
}

// printSection prints a heading and one indented line for each row, or nothing when there are no rows.
func printSection[T any](c *call, head string, rows []T, line func(T) string) {
	if len(rows) == 0 {
		return
	}
	c.printf("%s\n", head)
	for _, r := range rows {
		c.printf("  %s\n", line(r))
	}
}
