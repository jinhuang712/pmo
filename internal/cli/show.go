package cli

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

func (c *call) show() error {
	var o cutOptions
	c.flags()
	c.cutFlags(&o.whole, &o.page)
	pos, err := c.parse()
	if err != nil {
		return err
	}
	if err := c.need(pos, 1, -1, "<id>..."); err != nil {
		return err
	}
	items, err := c.showAll(pos)
	if err != nil {
		return err
	}
	if err := c.writeShown(items, o); err != nil {
		return err
	}
	c.emitDeliversHint(items)
	return nil
}

// emitDeliversHint names, for a checkpoint that delivers something, the list of its work: one line for each item,
// with its status and the module of an item from another module, which the links of show do not say.
func (c *call) emitDeliversHint(items []*engine.Item) {
	for _, it := range items {
		if it.Kind == c.p.CheckpointKind() && slices.ContainsFunc(it.Links, func(l engine.ItemLink) bool {
			return l.Type == c.p.DeliveryLink && l.Direction == "out"
		}) {
			c.emitHint("what it delivers, each item with its status and its module: pmo list --checkpoint " + it.ID)
			return
		}
	}
}

// writeShown prints the items: one object or an array of them as JSON, or each in full as text.
func (c *call) writeShown(items []*engine.Item, o cutOptions) error {
	if c.json {
		if len(items) == 1 {
			return c.printJSON(items[0])
		}
		return c.printJSON(items)
	}
	return c.printCut(o, func(k *cut) {
		for i, it := range items {
			k.mark(it.ID, it.Title, c.refs)
			if i > 0 {
				c.printf("\n")
			}
			c.printShow(it)
		}
	})
}

// showAll reads every item before anything is printed, so that one ID that fails prints nothing.
// An item that two of the IDs name is read once, where it first stands.
func (c *call) showAll(ids []string) ([]*engine.Item, error) {
	var items []*engine.Item
	seen := map[string]bool{}
	for _, id := range ids {
		it, err := c.engine().Show(id)
		if err != nil {
			return nil, err
		}
		if !seen[it.ID] {
			seen[it.ID] = true
			items = append(items, it)
		}
	}
	return items, nil
}

func (c *call) printShow(it *engine.Item) {
	c.printf("%s\n", engine.Cols(c.ref(it.ID), c.num(it.Number), it.Kind))
	c.printFields(it)
	switch {
	case it.ParentItem != nil:
		c.printf("parent:   %s\n", engine.Cols(c.ref(it.ParentItem.ID), c.num(it.ParentItem.Number), it.ParentItem.Title))
	case it.Parent != "":
		c.printf("parent:   %s\n", engine.Cols(c.ref(it.Parent), "(missing)"))
	}
	printSection(c, "children:", it.Children, func(r engine.Ref) string {
		return engine.Cols(c.ref(r.ID), c.num(r.Number), orDash(r.Status), r.Title)
	})
	printSection(c, "links:", it.Links, func(l engine.ItemLink) string {
		if l.Missing {
			return engine.Cols(l.Type, c.ref(l.ID), "(missing)")
		}
		return engine.Cols(l.Type, c.ref(l.ID), c.num(l.Number), l.Title) + linkValues(l)
	})
	printSection(c, "referred by:", it.ReferredBy, func(r engine.Ref) string {
		return engine.Cols(c.ref(r.ID), c.num(r.Number), r.Title)
	})
	if it.Body != "" {
		c.printf("\n%s\n", c.body(it.Body))
	}
}

// linkValues writes the values that a link holds as the store does, " step=a0", in the order of their keys.
func linkValues(l engine.ItemLink) string {
	var b strings.Builder
	for _, key := range slices.Sorted(maps.Keys(l.Values)) {
		b.WriteString("  " + key + "=" + l.Values[key])
	}
	return b.String()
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

// printFields prints the plain fields of an item, each when it has a value.
func (c *call) printFields(it *engine.Item) {
	status := ""
	if it.Status != "" {
		status = c.p.Mark(it.Status) + " " + it.Status
		if it.From != "" {
			status += ", after " + it.From
		}
	}
	result := ""
	if k, ok := c.p.Kind(it.Kind); ok && k.Eval {
		result = it.Mark(c.p) + " " + cmp.Or(it.Result, "none")
	}
	for _, f := range []struct{ label, value string }{
		{"title:    ", it.Title},
		{"was:      ", strings.Join(it.Was, ", ")},
		{"summary:  ", it.Summary},
		{"status:   ", status},
		{"target:   ", it.Target},
		{"value:    ", it.Value},
		{"result:   ", result},
		{"proof:    ", it.Proof},
		{"note:     ", it.Note},
		{"path:     ", it.Path},
		{"priority: ", it.Priority},
		{"class:    ", it.Class},
		{"effort:   ", it.Effort},
		{"tags:     ", strings.Join(it.Tags, " ")},
		{"scopes:   ", strings.Join(it.Scopes, ", ")},
		{"on:       ", strings.Join(it.On, ", ")},
		{"files:    ", filesWithRoles(it.Files, it.FileRoles)},
	} {
		if f.value != "" {
			c.printf("%s%s\n", f.label, f.value)
		}
	}
}
