package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// markReplaced fills, on each row, what replaced it, so that every read that returns a decision or a design rule says
// whether it is still to follow.
func (e *Engine) markReplaced(x *index.Index, rows []index.Row) error {
	rp, err := e.replacements(x)
	if err != nil {
		return err
	}
	for i := range rows {
		if r, ok := rp[rows[i].ID]; ok {
			rows[i].Replaced = &r
		}
	}
	return nil
}

// replacements reads what replaced each decision or design rule that another replaces.
func (e *Engine) replacements(x *index.Index) (map[string]index.Replaced, error) {
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	return views.Replacements(e.p, links), nil
}

// markShownReplaced fills what replaced the item that show prints, and each item it names.
func (e *Engine) markShownReplaced(x *index.Index, it *Item) error {
	rp, err := e.replacements(x)
	if err != nil {
		return err
	}
	mark := func(id string) *index.Replaced {
		if r, ok := rp[id]; ok {
			return &r
		}
		return nil
	}
	it.Replaced = mark(it.ID)
	if it.ParentItem != nil {
		it.ParentItem.Replaced = mark(it.ParentItem.ID)
	}
	for _, refs := range [][]Ref{it.Children, it.ReferredBy} {
		for i := range refs {
			refs[i].Replaced = mark(refs[i].ID)
		}
	}
	for i := range it.Links {
		it.Links[i].Replaced = mark(it.Links[i].ID)
	}
	return nil
}

// ContextRequest asks for the context of an item: the first read, or with Whole every part whole.
type ContextRequest struct {
	Ref   string
	Whole bool
}

// Context reads the context of an item, for a session that takes it up.
func (e *Engine) Context(q ContextRequest) (views.Context, error) {
	var c views.Context
	err := e.read(func(_ string, x *index.Index) error {
		id, err := x.Resolve(q.Ref)
		if err != nil {
			return fail("%w", err)
		}
		if c, err = views.NewQuery(x, e.p, views.FactSource{}).Context(id); err != nil {
			return err
		}
		if !q.Whole {
			c.Bound()
		}
		return nil
	})
	return c, err
}
