package engine

import (
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/render"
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
	if err := s.replaceOnce(it, m, x, ed.Old, ed.New); err != nil {
		return nil, err
	}
	return func(*index.Index) (any, error) { return Edited{ID: id, Title: title, Kind: kind}, nil }, nil
}

// replaceOnce replaces the one place in the body of an item where old stands. The references in the new
// text are checked and written with the full ID, as set --body does. Old may be copied from a written doc, where a
// reference stands as a link or a title: when it is not in the body as it is, it is looked for in that form.
func (s *session) replaceOnce(it *store.Item, m *store.Model, x *index.Index, old, text string) error {
	titleOf := func(id string) (string, bool) {
		if o := m.Items[id]; o != nil {
			return o.Title, true
		}
		return "", false
	}
	var start, end int
	var refs map[string]string
	switch n := strings.Count(it.Body, old); {
	case n == 0:
		c, err := findCopied(it, old, titleOf)
		if err != nil {
			return err
		}
		start, end, refs = c.Start, c.End, c.Refs
	case n > 1:
		return fail("the old text is in the body of %s %d times; give more of it, so that it stands in one place", it.ID, n)
	default:
		start = strings.Index(it.Body, old)
		end = start + len(old)
	}
	text, err := s.refs(x, it.ID, render.Unwrite(text, old, refs, titleOf))
	if err != nil {
		return err
	}
	it.Body = store.NormalizeBody(it.Body[:start] + text + it.Body[end:])
	return nil
}

// findCopied finds the one place in the body that old stands for as a doc writes it, or says where old leaves the body.
func findCopied(it *store.Item, old string, titleOf render.TitleOf) (render.Copied, error) {
	found, miss := render.FindCopied(it.Body, old, titleOf)
	switch {
	case len(found) > 1:
		return render.Copied{}, fail("the old text is in the body of %s %d times, as a doc writes it; give more of it, so that it stands in one place", it.ID, len(found))
	case len(found) == 1:
		return found[0], nil
	case miss.Matched == 0:
		return render.Copied{}, fail("the old text is not in the body of %s", it.ID)
	}
	return render.Copied{}, fail("the old text is not in the body of %s: it follows the body up to %q, and then the body has %q where the old text has %q",
		it.ID, tail(old[:miss.Matched]), head(it.Body[miss.At:]), head(old[miss.Matched:]))
}

// quoted is how many characters of a text a message quotes on each side of the place where old leaves the body.
const quoted = 40

// head and tail are a short piece of each end of a text, for a message.
func head(s string) string {
	if r := []rune(s); len(r) > quoted {
		return string(r[:quoted]) + "…"
	}
	return s
}

func tail(s string) string {
	if r := []rune(s); len(r) > quoted {
		return "…" + string(r[len(r)-quoted:])
	}
	return s
}
