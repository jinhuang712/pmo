package cli

import (
	"cmp"
	"fmt"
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
	c.emitReadHint(len(items))
	return nil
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
			k.mark(it.ID)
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
	c.printf("%s  %s  %s\n", it.ID, it.NumberOrMark(), it.Kind)
	c.printFields(it)
	switch {
	case it.ParentItem != nil:
		c.printf("parent:   %s  %s  %s\n", it.ParentItem.ID, it.ParentItem.Number, it.ParentItem.Title)
	case it.Parent != "":
		c.printf("parent:   %s  (missing)\n", it.Parent)
	}
	printSection(c, "children:", it.Children, func(r engine.Ref) string {
		return fmt.Sprintf("%s  %s  %s  %s", r.ID, r.Number, orDash(r.Status), r.Title)
	})
	printSection(c, "links:", it.Links, func(l engine.ItemLink) string {
		if l.Missing {
			return fmt.Sprintf("%s  %s  (missing)", l.Type, l.ID)
		}
		return fmt.Sprintf("%s  %s  %s  %s", l.Type, l.ID, l.Number, l.Title) + linkValues(l)
	})
	printSection(c, "referred by:", it.ReferredBy, func(r engine.Ref) string {
		return fmt.Sprintf("%s  %s  %s", r.ID, r.Number, r.Title)
	})
	if it.Body != "" {
		c.printf("\n%s\n", it.Body)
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
