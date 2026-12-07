package cli

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

func planMove(c *call) (*step, error) {
	var pf placeFlags
	c.flags()
	c.addPlaceFlags(&pf)
	c.addMoveFlags(&pf)
	pos, err := c.parse()
	if err != nil {
		return nil, err
	}
	if err := c.need(pos, 1, 1, "<id>"); err != nil {
		return nil, err
	}
	if err := pf.check("move"); err != nil {
		return nil, err
	}
	if pf.in == "" && pf.before == "" && pf.after == "" && !pf.first && !pf.last && !pf.root {
		return nil, usageErr("move: say where to: --in, --root, --before, --after, --first or --last")
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if id, err = x.Resolve(pos[0]); err != nil {
				return fail("%v", err)
			}
			return c.moveItem(m, x, id, pf)
		},
		show: func(x *index.Index) (string, any, error) {
			r, ok, err := x.Get(id)
			if err != nil || !ok {
				return "", nil, fail("item %s vanished", id)
			}
			return r.ID + "  " + r.NumberOrMark() + "  " + r.Title + "\n", r, nil
		},
	}, nil
}

func (c *call) moveItem(m *store.Model, x *index.Index, id string, pf placeFlags) error {
	it := m.Items[id]
	parent, at, err := pf.resolve(x, m, effectiveParent(m, it))
	if err != nil {
		return err
	}
	if at.sibling == id {
		return fail("an item cannot be placed next to itself")
	}
	if parent != "" && isUnder(m, parent, id) {
		return fail("%s cannot move under itself or under one of its own descendants", id)
	}
	r, err := rankFor(m, parent, id, at)
	if err != nil {
		return err
	}
	it.Parent, it.Rank = parent, r
	return nil
}
