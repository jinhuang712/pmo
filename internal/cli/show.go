package cli

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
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
	if err := c.engine().DeriveShown(items); err != nil {
		return err
	}
	if err := c.readContexts(items, o); err != nil {
		return err
	}
	if err := c.writeShown(items, o); err != nil {
		return err
	}
	c.emitDeliversHint(items)
	return nil
}

// emitDeliversHint names, for a checkpoint that delivers something, the walk along owns that lists its work: the
// delivered items, each followed by the work under it and what that work comes through, with the status of each and
// the module of an item from another module, which the links of show do not say.
func (c *call) emitDeliversHint(items []*engine.Item) {
	for _, it := range items {
		if it.Kind == c.p.CheckpointKind() && slices.ContainsFunc(it.Links, func(l engine.ItemLink) bool {
			return l.Type == c.p.DeliveryLink && l.Direction == "out"
		}) {
			c.emitHint("what it delivers and the work under each item, with its status, its module and what it comes through: pmo list --from " + it.ID + " --follow owns --depth 1 --select owner_via")
			return
		}
	}
}

// writeShown prints the items: one object or an array of them as JSON, or each in full as text. With --select the
// text keeps the first line of each item, which names it, and the lines of the keys named.
func (c *call) writeShown(items []*engine.Item, o cutOptions) error {
	if c.json {
		if len(items) == 1 {
			return c.printJSON(items[0])
		}
		return c.printJSON(items)
	}
	var keep keySet
	if c.selectSet {
		if err := checkKnown(c.selected, nil, jsonKeys(reflect.TypeFor[engine.Item]())); err != nil {
			return err
		}
		keep = keySet(c.selected)
	}
	return c.printCut(o, func(k *cut) {
		for i, it := range items {
			k.mark(it.ID, it.Title, c.refs)
			if i > 0 {
				c.printf("\n")
			}
			c.printShow(it, keep)
		}
	})
}

// keySet is the JSON keys that --select names, and nil when show prints items in full.
type keySet []string

// has says whether one of the keys is kept.
func (s keySet) has(keys ...string) bool {
	return s == nil || slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(s, k) })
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
		if it.ByTitle != "" && !c.refs.Hides() {
			_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %q is the title of %s; its ID names it for certain\n", it.ByTitle, c.named(it.ID))
		}
		if !seen[it.ID] {
			seen[it.ID] = true
			items = append(items, it)
		}
	}
	return items, nil
}

func (c *call) printShow(it *engine.Item, keep keySet) {
	c.printf("%s\n", engine.Cols(c.ref(it.ID), c.num(it.Number), it.Kind))
	c.printFields(it, keep)
	c.printFacts(it, keep)
	switch {
	case !keep.has("parent", "parent_item"):
	case it.ParentItem != nil:
		c.printf("parent:   %s\n", engine.Cols(c.ref(it.ParentItem.ID), c.num(it.ParentItem.Number), it.ParentItem.Title, c.replacedNote(it.ParentItem.Replaced)))
	case it.Parent != "":
		c.printf("parent:   %s\n", engine.Cols(c.ref(it.Parent), "(missing)"))
	}
	c.printRelations(it, keep)
	if it.Context != nil && keep.has("context") {
		c.printContext(it.ID, it.Context)
	}
	if it.Body != "" && keep.has("body") {
		c.printf("\n%s\n", c.body(it.Body))
	}
}

// printRelations prints the children, the links and the items that refer to the item, each when it is kept.
func (c *call) printRelations(it *engine.Item, keep keySet) {
	if keep.has("children") {
		printSection(c, "children:", it.Children, func(r engine.Ref) string {
			return engine.Cols(c.ref(r.ID), c.num(r.Number), orDash(r.Status), r.Title, c.replacedNote(r.Replaced))
		})
	}
	if keep.has("links") {
		printSection(c, "links:", it.Links, func(l engine.ItemLink) string {
			if l.Missing {
				return engine.Cols(l.Type, c.ref(l.ID), "(missing)")
			}
			return engine.Cols(l.Type, c.ref(l.ID), c.num(l.Number), l.Title, c.replacedNote(l.Replaced)) + linkValues(l)
		})
	}
	if keep.has("referred_by") {
		printSection(c, "referred by:", it.ReferredBy, func(r engine.Ref) string {
			return engine.Cols(c.ref(r.ID), c.num(r.Number), r.Title, c.replacedNote(r.Replaced))
		})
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

// shownField is a line of show: its label, its value, and the JSON keys that --select keeps it by.
type shownField struct {
	label, value string
	keys         []string
}

// printFields prints the plain fields of an item, each when it has a value and is kept. The rank, the step and the
// module are printed only when --select names them.
func (c *call) printFields(it *engine.Item, keep keySet) {
	for _, f := range c.shownFields(it) {
		if f.value != "" && keep.has(f.keys...) {
			c.printf("%s%s\n", f.label, f.value)
		}
	}
	if keep == nil {
		return
	}
	for _, f := range []shownField{
		{"rank:     ", it.Rank, []string{"rank"}},
		{"step:     ", it.Step, []string{"step"}},
		{"module:   ", it.Module, []string{"module"}},
	} {
		if f.value != "" && keep.has(f.keys...) {
			c.printf("%s%s\n", f.label, f.value)
		}
	}
}

// printFacts prints the derived facts that apply to the item and are kept, on one line as key=value, in the order
// that help lists them, with - for a fact that applies and has no value.
func (c *call) printFacts(it *engine.Item, keep keySet) {
	var cols []string
	for _, d := range engine.FactDefs {
		if d.Applies(it.Row) && keep.has(d.Name) {
			k, _ := engine.RowKeyOf(d.Name)
			cols = append(cols, d.Name+"="+c.keyText(k, it.Row))
		}
	}
	if len(cols) > 0 {
		c.printf("facts:    %s\n", engine.Cols(cols...))
	}
}

func (c *call) shownFields(it *engine.Item) []shownField {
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
	return []shownField{
		{"title:    ", it.Title, []string{"title"}},
		{"was:      ", strings.Join(it.Was, ", "), []string{"was"}},
		{"summary:  ", it.Summary, []string{"summary"}},
		{"status:   ", status, []string{"status", "from"}},
		{"target:   ", it.Target, []string{"target"}},
		{"value:    ", it.Value, []string{"value"}},
		{"result:   ", result, []string{"result"}},
		{"proof:    ", it.Proof, []string{"proof"}},
		{"note:     ", it.Note, []string{"note"}},
		{"replaced: ", strings.TrimPrefix(c.replacedNote(it.Replaced), "replaced "), []string{"replaced"}},
		{"path:     ", it.Path, []string{"path"}},
		{"priority: ", it.Priority, []string{"priority"}},
		{"class:    ", it.Class, []string{"class"}},
		{"effort:   ", it.Effort, []string{"effort"}},
		{"tags:     ", strings.Join(it.Tags, " "), []string{"tags"}},
		{"scopes:   ", strings.Join(it.Scopes, ", "), []string{"scopes"}},
		{"on:       ", strings.Join(it.On, ", "), []string{"on"}},
		{"files:    ", filesWithRoles(it.Files, it.FileRoles), []string{"files", "file_roles"}},
	}
}
