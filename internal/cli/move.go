package cli

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

func planMove(c *call) (*step, error) {
	var pf placeFlags
	var kind string
	c.flags()
	c.fs.StringVar(&kind, "kind", "", "make it an item of this kind on the way")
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
	if pf.empty() {
		return nil, usageErr("move: say where to: --in, --root, --before, --after, --first or --last")
	}
	var id string
	return &step{
		apply: func(m *store.Model, x *index.Index) error {
			var err error
			if id, err = x.Resolve(pos[0]); err != nil {
				return fail("%v", err)
			}
			return c.moveAs(m, x, id, kind, pf)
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

// empty reports whether no flag says where the item goes.
func (pf *placeFlags) empty() bool { return *pf == placeFlags{} }

// changeKind makes an item one of another kind, or leaves it as it is when kind is "". A section has no status, so one that becomes a feature or a task starts at the first.
func (c *call) changeKind(it *store.Item, kind string) error {
	if kind == "" {
		return nil
	}
	if err := assign(it, "kind", kind); err != nil {
		return err
	}
	if k, ok := c.p.Kind(kind); ok && k.Status && it.Status == "" {
		it.Status = c.p.FirstStatus()
	}
	return nil
}

// moveAs moves an item and then makes it one of the kind.
func (c *call) moveAs(m *store.Model, x *index.Index, id, kind string, pf placeFlags) error {
	if err := c.moveItem(m, x, id, pf); err != nil {
		return err
	}
	return c.changeKind(m.Items[id], kind)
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
