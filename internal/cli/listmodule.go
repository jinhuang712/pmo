package cli

import (
	"fmt"

	"github.com/jinhuang712/pmo/internal/engine"
)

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
			name = c.titleOnce(titles, r.Module)
		}
		return moduleBeforeNumber(name, plain(r))
	}, nil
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
	name := c.ref(q.Checkpoint)
	if name == "" {
		name = "the checkpoint"
	}
	if len(all) == 0 {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: nothing is planned in %s yet: pmo plan <id> --in <checkpoint> puts work in it\n", name)
		return nil
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: note: %s holds %s, and none matches the filters\n", name, plural(len(all), "item", "items"))
	return nil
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
