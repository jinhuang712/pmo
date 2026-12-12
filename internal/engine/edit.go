package engine

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Edit replaces the one place in the body of an item where Old stands with New. Its result is an Edited.
type Edit struct {
	Ref, Old, New string
}

// Edited is the item whose body was edited.
type Edited struct{ ID, Title, Kind string }

func (ed Edit) guarded() bool { return true }

func (ed Edit) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	id, err := x.Resolve(ed.Ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	it := m.Items[id]
	title, kind := it.Title, it.Kind
	if err := s.replaceOnce(it, x, ed.Old, ed.New); err != nil {
		return nil, err
	}
	return func(*index.Index) (any, error) { return Edited{ID: id, Title: title, Kind: kind}, nil }, nil
}

// replaceOnce replaces the one place in the body of an item where old stands. The references in the new
// text are checked and written with the full ID, as set --body does.
func (s *session) replaceOnce(it *store.Item, x *index.Index, old, text string) error {
	switch n := strings.Count(it.Body, old); {
	case n == 0:
		return fail("the old text is not in the body of %s", it.ID)
	case n > 1:
		return fail("the old text is in the body of %s %d times; give more of it, so that it stands in one place", it.ID, n)
	}
	text, err := s.refs(x, it.ID, text)
	if err != nil {
		return err
	}
	it.Body = store.NormalizeBody(strings.Replace(it.Body, old, text, 1))
	return nil
}
