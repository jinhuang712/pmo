package cli

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) tree() error {
	var q engine.TreeRequest
	var tags, kinds, sorts stringList
	var countOnly, titlesOnly bool
	var o cutOptions
	var by string
	c.treeFlags(&q, &tags, &kinds, &o)
	queries := c.queryFlags("draw the tree along these relations instead of under the parents, from --from or else from each item that no kept item leads to")
	c.fs.Var(&sorts, "sort", sortUsage+"; a tree sorts the roots and the children of each item")
	c.fs.BoolVar(&q.Walk.Reduce, "reduce", false, "with --follow, draw only the steps that no other path through the kept items gives, such as a wait by place that a chain of waits gives already")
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
	qs, err := queries()
	if err != nil {
		return err
	}
	reduce := q.Walk.Reduce
	q.Facts, q.Derive, q.Walk, q.Sort = qs.facts, qs.derive, qs.walk, sorts
	q.Walk.Reduce = reduce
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
	q.Tags, q.Facts = c.keyFilters(tags, q.Facts)
	q.Full = q.Full || c.selectsBody()
	return c.drawTree(q, mode, o)
}

// drawTree reads the tree that q asks for and prints it, and says on stderr why a walk from one start drew nothing
// but the start.
func (c *call) drawTree(q engine.TreeRequest, mode granularity, o cutOptions) error {
	t, err := c.engine().Tree(q)
	if err != nil {
		return err
	}
	if len(q.Walk.From) == 1 && countTreeNodes(t.Roots) <= len(t.Roots) {
		if err := c.noteEmptyWalk(q.Walk); err != nil {
			return err
		}
	}
	if c.numOf, err = c.numberColumn(numberAnchor("", q.Walk)); err != nil {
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
		err = c.printJSONNested(t.Roots, jsonKeys(reflect.TypeOf(t.Roots)), "children")
	default:
		err = c.printCut(o, func(k *cut) {
			if len(q.Kinds) > 0 && len(q.Walk.Follow) == 0 {
				c.printByModule(k, t.Groups, mode)
				return
			}
			c.labelVia = len(q.Walk.Follow) > 1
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
	s := c.numberedTitle(r)
	if mark := r.Mark(c.p); mark != "" {
		s = mark + " " + s
	}
	if c.labelVia && r.Via != "" {
		s = r.Via + "  " + s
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
	if cols := c.keyCols(r.Row); cols != "" {
		s += "  " + cols
	}
	return s + walkNotes(r)
}

// numberedTitle gives the title of an item in a tree, after its number when it has one to show.
func (c *call) numberedTitle(r *engine.TreeNode) string {
	num := c.num(r.Number)
	if num == "" || r.Number == engine.NoNumber {
		return r.Title
	}
	if c.numOf != nil {
		num = c.numOf(r.Row)
	}
	return num + " " + r.Title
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
