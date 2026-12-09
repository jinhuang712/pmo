package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Move changes where an item sits, and makes it an item of Kind on the way when Kind is not empty. Its result is
// the Row of the item.
type Move struct {
	Ref   string
	Kind  string
	Place Place
}

func (mv Move) guarded() bool { return true }

func (mv Move) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	id, err := x.Resolve(mv.Ref)
	if err != nil {
		return nil, fail("%v", err)
	}
	if err := s.e.moveAs(m, x, id, mv.Kind, mv.Place); err != nil {
		return nil, err
	}
	return func(after *index.Index) (any, error) { return rowOf(after, id) }, nil
}

// changeKind makes an item one of another kind, or leaves it as it is when kind is "". A section has no status, so one that becomes a feature or a task starts at the first.
func (e *Engine) changeKind(it *store.Item, kind string) error {
	if kind == "" {
		return nil
	}
	if err := assign(it, "kind", kind); err != nil {
		return err
	}
	if k, ok := e.p.Kind(kind); ok && k.Status && it.Status == "" {
		it.Status = e.p.FirstStatus()
	}
	return nil
}

// moveAs moves an item and then makes it one of the kind.
func (e *Engine) moveAs(m *store.Model, x *index.Index, id, kind string, pf Place) error {
	if err := e.moveItem(m, x, id, pf); err != nil {
		return err
	}
	return e.changeKind(m.Items[id], kind)
}

func (e *Engine) moveItem(m *store.Model, x *index.Index, id string, pf Place) error {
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
