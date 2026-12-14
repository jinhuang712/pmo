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

type granularity int

const (
	granDefault granularity = iota
	granCount
	granTitles
	granSummary
	granFull
)

func pickGranularity(cmd string, opts []struct {
	on   bool
	flag string
	mode granularity
},
) (granularity, error) {
	var picked []string
	out := granDefault
	for _, o := range opts {
		if o.on {
			picked = append(picked, o.flag)
			out = o.mode
		}
	}
	if len(picked) > 1 {
		return 0, usageErr("%s: give only one of %s", cmd, strings.Join(picked, ", "))
	}
	return out, nil
}

func (c *call) list() error {
	var q engine.ListRequest
	var kinds, statuses, priorities, classes, efforts, tags, ins, missing stringList
	var countOnly, titlesOnly, showSummary bool
	var limit string
	c.flags()
	c.fs.Var(&ins, "module", "the same as --in")
	c.fs.StringVar(&limit, "limit", "", "print at most this many items; --count ignores it")
	facts := c.factFlags()
	c.fs.Var(&kinds, "kind", "keep items of this kind")
	c.fs.Var(&statuses, "status", "keep items with this status")
	c.fs.Var(&priorities, "priority", "keep items with this priority")
	c.fs.Var(&classes, "class", "keep items with this class")
	c.fs.Var(&efforts, "effort", "keep items with this effort")
	c.fs.Var(&tags, "tag", "keep items with this tag")
	c.fs.StringVar(&q.For, "for", "", "keep items matching this path prefix (plus global items)")
	c.fs.Var(&ins, "in", "keep the descendants of this item; a comma separates several")
	c.fs.StringVar(&q.Checkpoint, "checkpoint", "", "keep what this checkpoint delivers, in the order of its work")
	c.fs.BoolVar(&q.Subwork, "subwork", false, "with --checkpoint, add the subwork it covers through what it delivers, each after the item it comes through")
	c.fs.BoolVar(&q.Unplanned, "unplanned", false, "keep work items that no checkpoint delivers")
	c.fs.BoolVar(&q.Uncovered, "uncovered", false, "keep must-have features that carry no evidence")
	c.fs.BoolVar(&q.Open, "open", false, "keep the items that are not done and not put away")
	c.fs.Var(&missing, "missing", "keep items that lack this field: priority, class, effort, tags or proof")
	c.fs.BoolVar(&countOnly, "count", false, "print only the count of matched items")
	c.fs.BoolVar(&titlesOnly, "titles", false, "print only item IDs and titles")
	c.fs.BoolVar(&showSummary, "summary", false, "print the summary under each item")
	c.fs.BoolVar(&q.Full, "full", false, "print summary and body under each item")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	mode, err := pickGranularity("list", []struct {
		on   bool
		flag string
		mode granularity
	}{
		{countOnly, "--count", granCount},
		{titlesOnly, "--titles", granTitles},
		{showSummary, "--summary", granSummary},
		{q.Full, "--full", granFull},
	})
	if err != nil {
		return err
	}
	q.Classes, q.Efforts, q.Tags, q.Missing, q.Facts, q.Derive = classes, efforts, tags, missingFields(missing), facts(), c.selectedFacts()
	if err := c.readListWords(&q, pos, kinds, statuses, priorities); err != nil {
		return err
	}
	return c.runList(q, ins, mode, limit)
}

// runList reads the rows that q keeps, cuts them to the limit that the flag gave, and prints them.
func (c *call) runList(q engine.ListRequest, ins []string, mode granularity, limit string) error {
	n, err := parseLimit(limit)
	if err != nil {
		return err
	}
	rows, err := c.listIn(q, ins)
	if err != nil {
		return err
	}
	if len(rows) == 0 && q.Checkpoint != "" {
		if err := c.noteEmptyWork(q); err != nil {
			return err
		}
	}
	if err := c.noteNoWork(q, ins); err != nil {
		return err
	}
	if mode != granCount {
		rows = c.cut(rows, n)
	}
	num, err := c.numberColumn(q.Checkpoint)
	if err != nil {
		return err
	}
	return c.writeList(rows, mode, num)
}

// cut keeps the first n rows, where n is 0 for no limit, and says on stderr that it cut some.
func (c *call) cut(rows []engine.Row, n int) []engine.Row {
	if n <= 0 || len(rows) <= n {
		return rows
	}
	c.noteCut(n, len(rows))
	return rows[:n]
}

func (c *call) writeList(rows []engine.Row, mode granularity, num func(engine.Row) string) error {
	if c.json {
		if mode == granCount {
			if err := c.printJSON(countJSON{Count: len(rows)}); err != nil {
				return err
			}
			return nil
		}
		if err := c.printJSON(rows); err != nil {
			return err
		}
		return nil
	}
	if mode == granCount {
		c.printf("%d\n", len(rows))
		return nil
	}
	titles := map[string]string{}
	for _, r := range rows {
		c.writeListRow(r, mode, num, c.subworkColumn(titles, r))
	}
	return nil
}

func (c *call) writeListRow(r engine.Row, mode granularity, num func(engine.Row) string, subwork string) {
	if mode == granTitles {
		c.printf("%s\n", engine.Cols(c.ref(r.ID), r.Title, subwork, c.replacedNote(r.Replaced), c.factCols(r)))
		return
	}
	c.printf("%s\n", engine.Cols(c.ref(r.ID), num(r), orDash(r.Status), orDash(r.Priority), r.Kind, r.Title, subwork, c.replacedNote(r.Replaced), c.factCols(r)))
	if (mode == granSummary || mode == granFull) && r.Summary != "" {
		c.printf("  %s\n", r.Summary)
	}
	if mode == granFull && r.Body != "" {
		c.printf("\n%s\n\n", c.body(r.Body))
	}
}

func (c *call) tree() error {
	var q engine.TreeRequest
	var tags, kinds stringList
	var countOnly, titlesOnly bool
	var o cutOptions
	var by string
	c.treeFlags(&q, &tags, &kinds, &o)
	c.fs.StringVar(&by, "by", "", "with the kind checkpoint: module, the outline, or sequence, every checkpoint in one order with now and next")
	c.fs.BoolVar(&countOnly, "count", false, "print only the count of matched items")
	c.fs.BoolVar(&titlesOnly, "titles", false, "print only titles and IDs without summaries")
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.treeWords(&q, append(pos, kinds...)); err != nil {
		return err
	}
	mode, err := pickGranularity("tree", []struct {
		on   bool
		flag string
		mode granularity
	}{
		{countOnly, "--count", granCount},
		{titlesOnly, "--titles", granTitles},
		{q.Full, "--full", granFull},
	})
	if err != nil {
		return err
	}
	if seq, err := c.wantsSequence(by, q, tags, mode); err != nil {
		return err
	} else if seq {
		return c.writeSequence(q, mode, o)
	}
	q.Tags = tags
	t, err := c.engine().Tree(q)
	if err != nil {
		return err
	}
	return c.writeTree(q, t, mode, o)
}

// treeFlags are the flags of a tree that choose its items.
func (c *call) treeFlags(q *engine.TreeRequest, tags, kinds *stringList, o *cutOptions) {
	c.flags()
	c.cutFlags(&o.whole, &o.page)
	c.fs.Var(tags, "tag", "keep items with this tag; the flag may repeat")
	c.fs.Var(kinds, "kind", "the same as a kind named as a word; a comma separates several")
	c.fs.StringVar(&q.For, "for", "", "keep items matching this path prefix (plus global items)")
	c.fs.StringVar(&q.In, "in", "", "print only this item and what is under it")
	c.fs.StringVar(&q.In, "module", "", "the same as --in")
	c.fs.StringVar(&q.In, "under", "", "the same as --in")
	c.fs.BoolVar(&q.Open, "open", false, "keep the items that are not done and not put away")
	c.fs.BoolVar(&q.Full, "full", false, "print the body of each item too")
}

func (c *call) writeTree(q engine.TreeRequest, t *engine.Tree, mode granularity, o cutOptions) error {
	n := countTreeNodes(t.Roots)
	var err error
	switch {
	case mode == granCount:
		err = c.writeCount(n)
	case c.json:
		err = c.printJSON(t.Roots)
	default:
		err = c.printCut(o, func(k *cut) {
			if len(q.Kinds) > 0 {
				c.printByModule(k, t.Groups, mode)
				return
			}
			c.printTree(k, t.Roots, 0, mode)
		})
	}
	if err != nil {
		return err
	}
	return nil
}

// writeCount prints a count, as a number or as JSON.
func (c *call) writeCount(n int) error {
	if c.json {
		return c.printJSON(countJSON{Count: n})
	}
	c.printf("%d\n", n)
	return nil
}

func countTreeNodes(ns []*engine.TreeNode) int {
	n := 0
	for _, node := range ns {
		n += 1 + countTreeNodes(node.Children)
	}
	return n
}

// printByModule prints the tree of one kind: the items under no module first,
// and then the items of each module under a line that names it, since the
// numbers start again in each module.
func (c *call) printByModule(k *cut, groups []engine.TreeGroup, mode granularity) {
	for _, g := range groups {
		level := 0
		if g.Module != nil {
			k.mark(g.Module.ID, g.Module.Title, c.refs)
			c.printf("%s\n", c.treeLine(g.Module, mode))
			level = 1
		}
		c.printTree(k, g.Nodes, level, mode)
	}
}

func (c *call) printTree(k *cut, ns []*engine.TreeNode, level int, mode granularity) {
	for _, n := range ns {
		k.mark(n.ID, n.Title, c.refs)
		c.printf("%s%s\n", strings.Repeat("  ", level), c.treeLine(n, mode))
		if n.Body != "" && n.Replaced == nil { // the text of a replaced rule is a record, and no longer to follow
			c.printf("\n%s\n\n", c.body(n.Body))
		}
		c.printTree(k, n.Children, level+1, mode)
	}
}

func (c *call) treeLine(r *engine.TreeNode, mode granularity) string {
	s := r.Title
	if num := c.num(r.Number); num != "" && r.Number != engine.NoNumber {
		s = num + " " + s
	}
	if mark := r.Mark(c.p); mark != "" {
		s = mark + " " + s
	}
	if mode != granTitles && r.Summary != "" {
		s += " — " + r.Summary
	}
	if r.Work != nil {
		s += fmt.Sprintf("  %d of %d verified", r.Work.Done, r.Work.Of)
	}
	if note := c.replacedNote(r.Replaced); note != "" {
		s += "  " + note
	}
	if id := c.ref(r.ID); id != "" {
		s += "  [" + id + "]"
	}
	return s
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// missingFields reads the fields of --missing, where tag is tags, as summary says them.
func missingFields(words []string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = strings.TrimSpace(strings.ToLower(w))
		if out[i] == "tag" {
			out[i] = "tags"
		}
	}
	return out
}
