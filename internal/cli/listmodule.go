package cli

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// numberColumn gives the column of a list line that holds the number of an item. In the work of a checkpoint, and in
// a walk from one start, an item of another module than the anchor, the checkpoint or the start, has its module
// before its number, since every module numbers its items from 1: the same number would name two items. The module
// and the number share the column, as in a tree, so that every line has the same columns. A module is named by its
// ID, or by its title where IDs are hidden.
func (c *call) numberColumn(anchor string) (func(engine.Row) string, error) {
	plain := func(r engine.Row) string { return c.num(r.Number) }
	if anchor == "" {
		return plain, nil
	}
	at, err := c.engine().Show(anchor)
	if err != nil {
		return nil, err
	}
	home := at.Module
	if at.Kind == c.p.KindOfRole(engine.RoleModule) {
		home = at.ID
	}
	titles := map[string]string{}
	return func(r engine.Row) string {
		if r.Module == "" || r.Module == home {
			return plain(r)
		}
		name := c.ref(r.Module)
		if name == "" {
			name = c.titleOnce(titles, r.Module)
		}
		return moduleBeforeNumber(name, plain(r))
	}, nil
}

// numberAnchor names the item whose module the numbers of a list are read from: the checkpoint of --checkpoint, or
// the start of a walk from one start. It gives "" for any other list, whose numbers stand alone.
func numberAnchor(checkpoint string, w engine.Walk) string {
	if checkpoint != "" {
		return checkpoint
	}
	if len(w.From) == 1 && len(w.Follow) > 0 {
		return w.From[0]
	}
	return ""
}

// titleOnce reads the title of an item once.
func (c *call) titleOnce(titles map[string]string, id string) string {
	if t, ok := titles[id]; ok {
		return t
	}
	if m, err := c.engine().Show(id); err == nil {
		titles[id] = m.Title
	}
	return titles[id]
}

// named names an item in a note by its ID, whatever form of reference named it, or by its title under --no-ids.
func (c *call) named(ref string) string {
	m, err := c.engine().Show(ref)
	if err != nil {
		return c.ref(ref)
	}
	return cmp.Or(c.ref(m.ID), m.Title)
}

// moduleBeforeNumber puts the name of a module before a number, in one column, or gives the name alone when the
// number is hidden.
func moduleBeforeNumber(module, num string) string {
	if num == "" {
		return module
	}
	return module + " " + num
}

// noteEmptyWork says on stderr why the work of a checkpoint printed nothing: nothing is planned in it, or nothing that
// is planned matches the filters, so that an empty answer is not read as one or the other.
func (c *call) noteEmptyWork(q engine.ListRequest) error {
	all, err := c.engine().List(engine.ListRequest{Checkpoint: q.Checkpoint, Subwork: q.Subwork})
	if err != nil {
		return err
	}
	name := cmp.Or(c.named(q.Checkpoint), "the checkpoint")
	if len(all) == 0 {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: nothing is planned in %s yet: pmo plan <id> --in <checkpoint> puts work in it\n", name)
		return nil
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %s holds %s, and none matches the filters\n", name, plural(len(all), "item", "items"))
	return nil
}

// noteNoWork says on stderr what a list of road work leaves out as no work of its own, among what its other filters
// keep, so that the unplanned and the subwork of a checkpoint start from the full open set: the open items that a
// checkpoint plans only by delivering them, such as screens, and the open groups of features, whose parts are the work.
func (c *call) noteNoWork(q engine.ListRequest, ins []string) error {
	if !q.Unplanned && (q.Checkpoint == "" || !q.Subwork) {
		return nil
	}
	drawn, groups, err := c.noWorkIn(q, ins)
	if err != nil {
		return err
	}
	var parts []string
	for _, kind := range slices.Sorted(maps.Keys(drawn)) {
		parts = append(parts, plural(drawn[kind], "open "+kind+", which a checkpoint plans by delivering it", "open "+kind+"s, which a checkpoint plans by delivering them"))
	}
	for _, kind := range slices.Sorted(maps.Keys(groups)) {
		parts = append(parts, plural(groups[kind], "open group of "+kind+"s", "open groups of "+kind+"s")+", whose parts are the work")
	}
	if len(parts) == 0 {
		return nil
	}
	of := "the unplanned"
	if q.Checkpoint != "" {
		of = "the subwork of " + cmp.Or(c.named(q.Checkpoint), "the checkpoint")
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: left out of %s, as no work of their own: %s\n", of, strings.Join(parts, "; "))
	return nil
}

// noWorkIn counts by kind what the list of q leaves out as no work of its own, in each of the items it is scoped to,
// as --in and --module give them, an item once: those of a kind planned by delivering it, and the groups of features.
func (c *call) noWorkIn(q engine.ListRequest, ins []string) (drawn, groups map[string]int, err error) {
	drawn, groups, seen := map[string]int{}, map[string]int{}, map[string]bool{}
	scopes := ins
	if len(scopes) == 0 {
		scopes = []string{""} // the whole project
	}
	for _, in := range scopes {
		q.In = in
		left, err := c.engine().NoWork(q)
		if err != nil {
			return nil, nil, err
		}
		for _, nw := range left {
			switch {
			case seen[nw.ID]:
			case nw.Group:
				groups[nw.Kind]++
			default:
				drawn[nw.Kind]++
			}
			seen[nw.ID] = true
		}
	}
	return drawn, groups, nil
}

// subworkColumn says, of an item listed as subwork of a checkpoint, the item it comes through: by its ID, or by its
// title under --no-ids. It gives "" for any other item, and the column is left out.
func (c *call) subworkColumn(titles map[string]string, r engine.Row) string {
	if r.SubworkOf == "" {
		return ""
	}
	name := c.ref(r.SubworkOf)
	if name == "" {
		name = c.titleOnce(titles, r.SubworkOf)
	}
	return "subwork of " + name
}
