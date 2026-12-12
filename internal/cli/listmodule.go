package cli

import "github.com/jinhuang712/pmo/internal/engine"

// numberColumn gives the column of a list line that holds the number of an item. In the work of a checkpoint, an item
// of another module has its module before its number, since every module numbers its items from 1: the same number
// would name two items. The module and the number share the column, as in a tree, so that every line has the
// same columns. A module is named by its ID, or by its title where IDs are hidden.
func (c *call) numberColumn(checkpoint string) (func(engine.Row) string, error) {
	plain := func(r engine.Row) string { return c.num(r.Number) }
	if checkpoint == "" {
		return plain, nil
	}
	cp, err := c.engine().Show(checkpoint)
	if err != nil {
		return nil, err
	}
	titles := map[string]string{}
	return func(r engine.Row) string {
		if r.Module == "" || r.Module == cp.Module {
			return plain(r)
		}
		name := c.ref(r.Module)
		if name == "" {
			name = c.moduleTitle(titles, r.Module)
		}
		return moduleBeforeNumber(name, plain(r))
	}, nil
}

// moduleTitle reads the title of a module once.
func (c *call) moduleTitle(titles map[string]string, id string) string {
	if t, ok := titles[id]; ok {
		return t
	}
	if m, err := c.engine().Show(id); err == nil {
		titles[id] = m.Title
	}
	return titles[id]
}

// moduleBeforeNumber puts the name of a module before a number, in one column, or gives the name alone when the
// number is hidden.
func moduleBeforeNumber(module, num string) string {
	if num == "" {
		return module
	}
	return module + " " + num
}
