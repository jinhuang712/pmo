package cli

import (
	"cmp"

	"github.com/jinhuang712/pmo/internal/engine"
)

// numberColumn gives the column of a list line that holds the number of an item. In a walk from one start, an item of
// another module than the anchor, the start, has its module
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

// numberAnchor names the item whose module the numbers of a list are read from: the start of a walk from one start.
// It gives "" for any other list, whose numbers stand alone.
func numberAnchor(w engine.Walk) string {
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
