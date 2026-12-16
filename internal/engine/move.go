package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/rank"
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
		return nil, fail("%w", err)
	}
	s.checkOwnership = true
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

// Order arranges sibling items in the order given by Refs while leaving any unlisted siblings in their slots.
type Order struct {
	Refs []string
}

// Ordered reports the IDs placed in order by Order.
type Ordered struct{ IDs []string }

func (o Order) guarded() bool { return true }

func (o Order) apply(_ *session, m *store.Model, x *index.Index) (outcome, error) {
	if len(o.Refs) < 2 {
		return nil, fail("order needs two or more items")
	}
	ids, parent, err := resolveOrderIDs(m, x, o.Refs)
	if err != nil {
		return nil, err
	}
	reorderSiblings(m, parent, ids)
	return func(*index.Index) (any, error) { return Ordered{IDs: ids}, nil }, nil
}

func resolveOrderIDs(m *store.Model, x *index.Index, refs []string) ([]string, string, error) {
	ids := make([]string, len(refs))
	seen := map[string]bool{}
	parent := ""
	for i, ref := range refs {
		id, err := x.Resolve(ref)
		if err != nil {
			return nil, "", fail("%w", err)
		}
		if seen[id] {
			return nil, "", fail("%s appears more than once", id)
		}
		seen[id] = true
		p := effectiveParent(m, m.Items[id])
		if i > 0 && p != parent {
			return nil, "", fail("%s and %s do not sit under the same parent", ids[0], id)
		}
		parent = p
		ids[i] = id
	}
	return ids, parent, nil
}

// reorderSiblings puts the items ids in the slots that they hold among their siblings, in the order given. Each takes
// the rank of its slot, so that no other sibling changes and a second run changes nothing. Only when the ranks of the
// slots cannot give that order, as when two siblings hold the same rank, are all the siblings ranked anew.
func reorderSiblings(m *store.Model, parent string, ids []string) {
	all := siblingsOf(m, parent, "")
	var slots []int
	var ranks []string
	for i, it := range all {
		if slices.Contains(ids, it.ID) {
			slots, ranks = append(slots, i), append(ranks, it.Rank)
		}
	}
	for k, idx := range slots {
		all[idx] = m.Items[ids[k]]
		all[idx].Rank = ranks[k]
	}
	if slices.Equal(siblingsOf(m, parent, ""), all) {
		return
	}
	for i, r := range rank.Spread(len(all)) {
		all[i].Rank = r
	}
}
