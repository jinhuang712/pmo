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
		return "", fail("%w", err)
	}
	it := m.Items[id]
	was := *it
	for _, a := range sp.Fields {
		if err := assignField(it, a.Name, a.Value); err != nil {
			return "", err
		}
	}
	followStatus(e.p, it, was, sp.Fields)
	followValue(it, was, sp.Fields)
	if m.Version >= store.FormatVersion {
		snapshotMustPassEvals(e.p, m, x, it, was)
	}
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
	prev := was.Status
	if p.IsSide(prev) && was.From != "" {
		prev = was.From
	}
	if sentBack(p, prev, it.Status) {
		if s.applied.Reopened == nil {
			s.applied.Reopened = map[string]string{}
		}
		s.applied.Reopened[it.ID] = prev
	}
	if it.Status == "claimed" || it.Status == p.DoneStatus {
		if s.checkGates == nil {
			s.checkGates = map[string]bool{}
		}
		s.checkGates[it.ID] = true
	}
	if it.Status == p.DoneStatus && was.Status != p.DoneStatus && slices.Contains(p.BoardKinds(), it.Kind) {
		s.verifiedWork = append(s.verifiedWork, it.ID)
	}
}

// sentBack reports whether work that was said to be done, or proven, goes back to an open stage on the main line.
func sentBack(p *preset.Preset, was, now string) bool {
	return (was == p.DoneStatus || was == "claimed") && now != was && now != p.DoneStatus && now != "claimed" && !p.IsSide(now)
}

func (s *session) finishHintMeta(after *index.Index) error {
	if after == nil {
		return nil
	}
	s.pruneReopened(after)
	if err := s.collectUnplanned(after); err != nil {
		return err
	}
	if len(s.linked) > 0 {
		refs, err := views.References(after, s.e.p, s.linked)
		if err != nil {
			return err
		}
		s.applied.References = refs
	}
	if len(s.checkGates) == 0 && len(s.verifiedWork) == 0 {
		return nil
	}
	gf, err := views.NewGateFinder(after, s.e.p)
	if err != nil {
		return err
	}
	if err := s.collectUnmetGates(after, gf); err != nil {
		return err
	}
	s.collectReadyCheckpointGates(gf)
	return nil
}

// collectUnplanned records which of the items the run added no checkpoint delivers, directly or through an item above
// them, so that the hint to plan one reads the store as the run left it, as pmo list --open --schedulable true --owner :none does.
func (s *session) collectUnplanned(after *index.Index) error {
	if len(s.added) == 0 || !s.applied.HasOpenCheckpoint {
		return nil
	}
	set, err := views.UnplannedSet(after, s.e.p)
	if err != nil {
		return err
	}
	for _, id := range s.added {
		if !set[id] {
			continue
		}
		if s.applied.Unplanned == nil {
			s.applied.Unplanned = map[string]string{}
		}
		s.applied.Unplanned[id] = s.checkpointAbove(after, id)
	}
	return nil
}

// checkpointAbove names the checkpoint that an item sits under, or "" when its parent is not one.
func (s *session) checkpointAbove(x *index.Index, id string) string {
	r, ok, _ := x.Get(id)
	if !ok || r.EParent == "" {
		return ""
	}
	if up, ok, _ := x.Get(r.EParent); ok && up.Kind == s.e.p.CheckpointKind() {
		return up.ID
	}
	return ""
}

func (s *session) pruneReopened(after *index.Index) {
	for id := range s.applied.Reopened {
		r, ok, err := after.Get(id)
		if err != nil || !ok || s.e.p.IsClosed(r.Status) || s.e.p.IsSide(r.Status) {
			delete(s.applied.Reopened, id)
		}
	}
}

func (s *session) collectUnmetGates(after *index.Index, gf *views.GateFinder) error {
	tsKind := s.e.p.TasksetKind()
	for id := range s.checkGates {
		if err := s.recordItemGates(after, gf, id, tsKind); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) recordItemGates(after *index.Index, gf *views.GateFinder, id, tsKind string) error {
	r, ok, err := after.Get(id)
	if err != nil {
		return err
	}
	if !ok || (r.Status != "claimed" && r.Status != s.e.p.DoneStatus) {
		return nil
	}
	evals, tasksets := splitUnmetGates(gf.UnmetGates(id, views.AllGates), tsKind)
	s.recordUnmetCounts(id, evals, tasksets)
	return nil
}

func (s *session) recordUnmetCounts(id string, evals int, tasksets []string) {
	if evals > 0 {
		if s.applied.UnmetEvals == nil {
			s.applied.UnmetEvals = map[string]int{}
		}
		s.applied.UnmetEvals[id] = evals
	}
	if len(tasksets) > 0 {
		if s.applied.UnmetTasksets == nil {
			s.applied.UnmetTasksets = map[string][]string{}
		}
		s.applied.UnmetTasksets[id] = tasksets
	}
}

func splitUnmetGates(gates []views.GateCheck, tsKind string) (evals int, tasksets []string) {
	for _, g := range gates {
		if tsKind != "" && g.Kind == tsKind {
			tasksets = append(tasksets, g.ID)
		} else {
			evals++
		}
	}
	return evals, tasksets
}

func (s *session) collectReadyCheckpointGates(gf *views.GateFinder) {
	for _, workID := range s.verifiedWork {
		cpID, unmet := gf.ReadyCheckpointGates(workID)
		if cpID == "" || s.checkGates[cpID] || len(unmet) == 0 {
			continue
		}
		s.applied.ReadyCheckpoint = cpID
		for _, g := range unmet {
			s.applied.ReadyCheckpointGates = append(s.applied.ReadyCheckpointGates, g.ID)
		}
		return
	}
}

// followStatus keeps the fields that depend on the status in step with it. An item that goes beside the main line keeps
// the stage it left, and one that comes back drops it. Work that is taken up again is no longer proven, so its old proof goes.
func followStatus(p *preset.Preset, it *store.Item, was store.Item, assigns []Field) {
	switch {
	case !p.IsSide(it.Status):
		it.From = ""
	case wasVerified(p, was) && it.Proof != was.Proof:
		it.From = ""
	case it.From == "" && !p.IsSide(was.Status):
		it.From = was.Status
	}
	reopened := wasVerified(p, was) && it.Status != p.DoneStatus && !p.IsSide(it.Status)
	if reopened && !fieldGiven(assigns, "proof") {
		it.Proof = ""
	}
}

func fieldGiven(assigns []Field, name string) bool {
	return slices.ContainsFunc(assigns, func(a Field) bool { return a.Name == name })
}

// followValue drops what a new value or a new target leaves behind. The old result judged the old value against the old target,
// and the old proof names the run that gave the old value, so each goes unless the same command gives it anew.
func followValue(it *store.Item, was store.Item, assigns []Field) {
	if (it.Value != was.Value || it.Target != was.Target) && !fieldGiven(assigns, "result") {
		it.Result = ""
	}
	clearedMeasure := it.Target != was.Target && it.Class == "measure"
	if (it.Value != was.Value || clearedMeasure) && !fieldGiven(assigns, "proof") {
		it.Proof = ""
	}
}

func snapshotMustPassEvals(p *preset.Preset, m *store.Model, x *index.Index, it *store.Item, was store.Item) {
	clearLinks := func() {
		forEachMustPassEval(p, m, x, it, func(l store.Link, _ *store.Item) {
			it.SetLinkValue(l, store.ResultKey, "")
		})
	}
	stampLinks := func() {
		forEachMustPassEval(p, m, x, it, func(l store.Link, dst *store.Item) {
			if it.LinkValue(l, store.ResultKey) == "" && p.EvalSatisfied(dst.Class, dst.Value, dst.Result, dst.Proof) {
				it.SetLinkValue(l, store.ResultKey, p.Results[0])
			}
		})
	}
	switch {
	case wasVerified(p, was) && it.Status != p.DoneStatus && !p.IsSide(it.Status):
		clearLinks()
	case wasVerified(p, was) && p.IsSide(it.Status) && it.Proof != was.Proof:
		clearLinks()
	case p.IsSide(was.Status) && wasVerified(p, was) && it.Status == p.DoneStatus && it.Proof != was.Proof:
		clearLinks()
		stampLinks()
	case it.Status == p.DoneStatus && !wasVerified(p, was):
		stampLinks()
	}
}

func wasVerified(p *preset.Preset, was store.Item) bool {
	return was.Status == p.DoneStatus || (p.IsSide(was.Status) && was.From == p.DoneStatus)
}

func forEachMustPassEval(p *preset.Preset, m *store.Model, x *index.Index, it *store.Item, fn func(store.Link, *store.Item)) {
	for _, l := range it.Links {
		if dst := evalTargetForLink(p, m, x, l); dst != nil {
			fn(l, dst)
		}
	}
}

func evalTargetForLink(p *preset.Preset, m *store.Model, x *index.Index, l store.Link) *store.Item {
	if l.Type != p.PassLink {
		return nil
	}
	dst := resolveModelItem(m, x, l.Target)
	if dst == nil {
		return nil
	}
	if k, ok := p.Kind(dst.Kind); ok && k.Eval {
		return dst
	}
	return nil
}

func resolveModelItem(m *store.Model, x *index.Index, ref string) *store.Item {
	if it := m.Items[ref]; it != nil {
		return it
	}
	if id, err := x.Resolve(ref); err == nil {
		return m.Items[id]
	}
	return nil
}

func assignField(it *store.Item, name, value string) error {
	switch name {
	case "scope":
		scopes, err := CleanScopes([]string{value})
		if err != nil {
			return err
		}
		it.Scopes = scopes
		return nil
	case "on":
		on, err := CleanOn([]string{value})
		if err != nil {
			return err
		}
		it.On = on
		return nil
	}
	return assign(it, name, value)
}
