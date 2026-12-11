package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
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
	s.recordSetHintMeta(it, was)
	if sp.Body != nil {
		if it.Body, err = s.refs(x, id, store.NormalizeBody(*sp.Body)); err != nil {
			return "", err
		}
	}
	return id, nil
}

func (s *session) recordSetHintMeta(it *store.Item, was store.Item) {
	p := s.e.p
	if was.Status == p.DoneStatus && it.Status != p.DoneStatus && !p.IsSide(it.Status) {
		if s.applied.Reopened == nil {
			s.applied.Reopened = map[string]bool{}
		}
		s.applied.Reopened[it.ID] = true
	}
	if it.Status == p.DoneStatus && (it.Kind == p.CheckpointKind() || it.Kind == p.GateKind()) {
		if s.doneGates == nil {
			s.doneGates = map[string]bool{}
		}
		s.doneGates[it.ID] = true
	}
}

func (s *session) finishHintMeta(after *index.Index) {
	if after == nil {
		return
	}
	s.pruneReopened(after)
	s.collectUnmetEvals(after)
}

func (s *session) pruneReopened(after *index.Index) {
	for id := range s.applied.Reopened {
		r, ok, err := after.Get(id)
		if err != nil || !ok || s.e.p.IsClosed(r.Status) || s.e.p.IsSide(r.Status) {
			delete(s.applied.Reopened, id)
		}
	}
}

func (s *session) collectUnmetEvals(after *index.Index) {
	for id := range s.doneGates {
		r, ok, err := after.Get(id)
		if err != nil || !ok || r.Status != s.e.p.DoneStatus {
			continue
		}
		if unmet := s.e.countUnmetMustPass(after, id); unmet > 0 {
			if s.applied.UnmetEvals == nil {
				s.applied.UnmetEvals = map[string]int{}
			}
			s.applied.UnmetEvals[id] = unmet
		}
	}
}

func (e *Engine) countUnmetMustPass(x *index.Index, id string) int {
	edges, err := x.LinksOut(id)
	if err != nil {
		return 0
	}
	unmet := 0
	for _, ed := range edges {
		if ed.Type == e.p.PassLink && !views.EvalSatisfied(e.p, ed.Other) {
			unmet++
		}
	}
	return unmet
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
