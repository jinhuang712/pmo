package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

// Set changes fields of an item, or its body. Its result is the Row of the item.
type Set struct {
	Ref string
	// Fields are set in order. An empty value removes a field that is not required.
	Fields []Field
	// Body replaces the body when it is not nil.
	Body *string
}

// Field is a field of an item and the value to give it.
type Field struct{ Name, Value string }

func (sp Set) guarded() bool { return true }

func (sp Set) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	id, err := s.applySet(m, x, sp)
	if err != nil {
		return nil, err
	}
	return func(after *index.Index) (any, error) { return rowOf(after, id) }, nil
}

func (s *session) applySet(m *store.Model, x *index.Index, sp Set) (string, error) {
	e := s.e
	id, err := x.Resolve(sp.Ref)
	if err != nil {
		return "", fail("%v", err)
	}
	it := m.Items[id]
	was := *it
	for _, a := range sp.Fields {
		if err := assignField(it, a.Name, a.Value); err != nil {
			return "", err
		}
	}
	followStatus(e.p, it, was)
	followValue(it, was, sp.Fields)
	if sp.Body != nil {
		if it.Body, err = s.refs(x, id, store.NormalizeBody(*sp.Body)); err != nil {
			return "", err
		}
	}
	return id, nil
}

// followStatus keeps the fields that depend on the status in step with it. An item that goes beside the main line keeps
// the stage it left, and one that comes back drops it. Work that is taken up again is no longer proven, so its old proof goes.
func followStatus(p *preset.Preset, it *store.Item, was store.Item) {
	switch {
	case !p.IsSide(it.Status):
		it.From = ""
	case it.From == "" && !p.IsSide(was.Status):
		it.From = was.Status
	}
	reopened := was.Status == p.DoneStatus && it.Status != p.DoneStatus && !p.IsSide(it.Status)
	if reopened && it.Proof == was.Proof {
		it.Proof = ""
	}
}

// followValue drops what a new value or a new target leaves behind. The old result judged the old value against the old target,
// and the old proof names the run that gave the old value, so each goes unless the same command gives it anew.
func followValue(it *store.Item, was store.Item, assigns []Field) {
	given := func(field string) bool {
		return slices.ContainsFunc(assigns, func(a Field) bool { return a.Name == field })
	}
	if (it.Value != was.Value || it.Target != was.Target) && !given("result") {
		it.Result = ""
	}
	if it.Value != was.Value && !given("proof") {
		it.Proof = ""
	}
}

func assignField(it *store.Item, name, value string) error {
	if name == "scope" {
		scopes, err := CleanScopes([]string{value})
		if err != nil {
			return err
		}
		it.Scopes = scopes
		return nil
	}
	return assign(it, name, value)
}
