package engine

import (
	"cmp"
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Rename gives an item a new ID. Unless Forget is set, the old ID is kept as a former ID. Its result is a Renamed.
type Rename struct {
	Ref, To string
	Forget  bool
}

// Renamed is an item that has a new ID.
type Renamed struct{ From, To, Title string }

func (r Rename) guarded() bool { return true }

func (r Rename) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	from, err := x.Resolve(r.Ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	title := m.Items[from].Title
	if !store.ValidID(r.To) {
		return nil, fail("%q: %s", r.To, store.IDRules)
	}
	if err := checkFree(x, r.To, from); err != nil {
		return nil, fail("%w", err)
	}
	policy := keepFormer
	if r.Forget {
		policy = forgetFormer
	}
	renameItem(m, from, r.To, policy)
	if s.original == nil {
		s.original = map[string]string{}
	}
	s.original[r.To] = cmp.Or(s.original[from], from)
	delete(s.original, from)
	s.follow(from, r.To, 0)
	return func(*index.Index) (any, error) { return Renamed{From: from, To: r.To, Title: title}, nil }, nil
}

// formerPolicy says whether a rename keeps the old ID as a former ID.
type formerPolicy int

const (
	keepFormer formerPolicy = iota
	forgetFormer
)

// renameItem gives an item a new ID and rewrites every parent, link and
// reference that means it. A pointer that uses a former ID of the item counts.
// Unless the policy is to forget, the old ID is kept as a former ID; renaming back to a
// former ID removes it from the list.
func renameItem(m *store.Model, from, to string, policy formerPolicy) {
	res := m.Resolver()
	it := m.Items[from]
	m.Rewrite(func(ptr string) string {
		if res.Current(ptr) == from {
			return to
		}
		return ptr
	})
	delete(m.Items, from)
	it.ID = to
	it.Was = slices.DeleteFunc(it.Was, func(w string) bool { return w == to })
	if policy == keepFormer && !slices.Contains(it.Was, from) {
		it.Was = append(it.Was, from)
	}
	m.Put(it)
}
