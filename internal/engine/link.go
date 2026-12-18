package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// Link adds a relation of a type from one item to another. Adding one that is there changes nothing and is no
// failure. Format 2 links can also carry a result, trigger or step. Its result is a Linked.
type Link struct {
	From, Type, To string
	Result         string
	ClearResult    bool
	Trigger        string
	ClearTrigger   bool
	Step           string
	ClearStep      bool
}

// Unlink removes a relation. Removing one that is not there changes nothing. A target that names no item is still
// removed when the link is there, so that a dangling link can be cleaned up. Its result is a Linked.
type Unlink struct{ From, Type, To string }

// Linked is a relation that was added or removed.
type Linked struct{ From, Type, To, Result, Trigger, Step string }

// linkOp is what to do with a relation.
type linkOp int

const (
	opLink linkOp = iota
	opUnlink
)

func (l Link) guarded() bool   { return true }
func (l Unlink) guarded() bool { return true }

func (l Link) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	s.checkOwnership = s.checkOwnership || l.Type == s.e.p.DeliveryLink
	out, err := s.e.linkOrUnlink(m, x, l, opLink)
	if err == nil {
		s.noteResultFormat(m, x, l)
		s.noteLinked(x, l)
	}
	return out, err
}

// noteLinked records a link that the run made, so that the hints can say when it is a reference.
func (s *session) noteLinked(x *index.Index, l Link) {
	from, err := x.Resolve(l.From)
	if err != nil {
		return
	}
	if to, err := x.Resolve(l.To); err == nil {
		s.linked = append(s.linked, Reference{From: from, Type: l.Type, To: to})
	}
}

// noteResultFormat records a must-pass link to a taskset in a store whose format holds no result on a link, so that
// the write can say that the store needs an upgrade before the result of the taskset can be recorded.
func (s *session) noteResultFormat(m *store.Model, x *index.Index, l Link) {
	if l.Type != "must-pass" || m.Version >= store.FormatVersion {
		return
	}
	to, err := x.Resolve(l.To)
	if err != nil || m.Items[to] == nil || m.Items[to].Kind != s.e.p.TasksetKind() {
		return
	}
	if s.applied.ResultNeedsUpgrade == nil {
		s.applied.ResultNeedsUpgrade = map[string][]string{}
	}
	s.applied.ResultNeedsUpgrade[l.From] = append(s.applied.ResultNeedsUpgrade[l.From], to)
}

func (l Unlink) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	s.checkOwnership = s.checkOwnership || l.Type == s.e.p.DeliveryLink
	out, err := s.e.linkOrUnlink(m, x, Link{From: l.From, Type: l.Type, To: l.To}, opUnlink)
	if err != nil || l.Type != s.e.p.WaitLink {
		return out, err
	}
	return out, s.noteWaitKept(x, l)
}

// bothEnds resolves the two ends of a link, and says false when either names no item.
func bothEnds(x *index.Index, from, to string) (string, string, bool) {
	a, err := x.Resolve(from)
	if err != nil {
		return "", "", false
	}
	b, err := x.Resolve(to)
	return a, b, err == nil
}

// noteWaitKept records a wait that an unlink leaves standing, since no link makes it: a milestone waits by its place
// for the stops before it on its road, a checkpoint for the milestones before it, and a release for what it ships, whether or not a link records it too.
func (s *session) noteWaitKept(x *index.Index, l Unlink) error {
	from, to, ok := bothEnds(x, l.From, l.To)
	if !ok {
		return nil // a dangling link that was removed: no item, and so no wait
	}
	why, err := views.UnrecordedWait(x, s.e.p, from, to)
	if why != "" {
		s.applied.WaitsKept = append(s.applied.WaitsKept, KeptWait{From: from, To: to, Why: why})
	}
	return err
}

func (e *Engine) linkOrUnlink(m *store.Model, x *index.Index, l Link, op linkOp) (outcome, error) {
	from, err := x.Resolve(l.From)
	if err != nil {
		return nil, fail("%w", err)
	}
	to, err := resolveEnd(x, m.Items[from], l.Type, l.To, op)
	if err != nil {
		return nil, err
	}
	link := store.Link{Type: l.Type, Target: to}
	res := Linked{From: from, Type: l.Type, To: to}
	if op == opLink {
		if err := e.checkLinkValues(l, m.Version); err != nil {
			return nil, err
		}
		m.Items[from].AddLink(link)
		l.setValues(e.p, x, m.Items[from], m.Items[to], link)
		res.Result, res.Trigger, res.Step = l.Result, l.Trigger, l.Step
	} else {
		e.unlink(m, from, link)
	}
	return func(*index.Index) (any, error) { return res, nil }, nil
}

func (e *Engine) checkLinkValues(l Link, version int) error {
	trigger := l.Trigger != "" || l.ClearTrigger
	step := l.Step != "" || l.ClearStep
	if version < store.FormatVersion && (l.Result != "" || l.ClearResult || trigger || step) {
		return fail("link values require format %d; run pmo upgrade", store.FormatVersion)
	}
	lt, _ := e.p.LinkType(l.Type)
	switch {
	case trigger && !lt.Takes(preset.ValueTrigger):
		return usageErr("link: %s takes no trigger", l.Type)
	case l.Trigger != "" && !store.ValidTrigger(l.Trigger):
		return usageErr("link: trigger must be one word")
	case step && !lt.Takes(preset.ValueStep):
		return usageErr("link: %s takes no step", l.Type)
	case l.Step != "" && !store.ValidRank(l.Step):
		return usageErr("link: step %q must use digits and lowercase letters", l.Step)
	}
	return nil
}

func (l Link) setValues(p *preset.Preset, x *index.Index, it, dst *store.Item, link store.Link) {
	if l.Result != "" || l.ClearResult {
		it.SetLinkValue(link, store.ResultKey, l.Result)
		if link.Type == p.PassLink && (x.SharedEval(it.ID, dst.ID) || it.LinkValue(link, store.ReviewKey) != "") {
			it.SetLinkValue(link, store.ReviewKey, l.review(p, it, dst, link))
		}
	}
	if l.Trigger != "" || l.ClearTrigger {
		it.SetLinkValue(link, store.TriggerKey, l.Trigger)
	}
	if l.Step != "" || l.ClearStep {
		it.SetLinkValue(link, store.StepKey, l.Step)
	}
}

// Bind a confirmation to the run the agent saw, even if a concurrent merge
// supplies a different passing result. Clearing a result keeps a recorded omission.
func (l Link) review(p *preset.Preset, it, dst *store.Item, link store.Link) string {
	if p.Passes(l.Result) && dst.Proof != "" && p.EvalSatisfied(dst.Class, dst.Value, dst.Result, dst.Proof) {
		return dst.ObservationID()
	}
	if p.Passes(l.Result) || l.ClearResult && it.LinkValue(link, store.ReviewKey) == store.PendingReview {
		return store.PendingReview
	}
	return ""
}

// unlink removes a relation. Work that leaves a checkpoint leaves its place in the order there behind.
func (e *Engine) unlink(m *store.Model, from string, l store.Link) {
	if it, ok := m.Items[l.Target]; ok && l.Type == e.p.DeliveryLink {
		m.SetStep(m.Items[from], l, it, "")
	}
	m.Items[from].RemoveLink(l)
}

// resolveEnd finds the item a link points at. When removing, a target that names no item is
// still removed if the link is there, so that a dangling link can be cleaned up.
func resolveEnd(x *index.Index, src *store.Item, typ, ref string, op linkOp) (string, error) {
	id, err := x.Resolve(ref)
	if err == nil {
		return id, nil
	}
	if op == opUnlink && src.HasLink(store.Link{Type: typ, Target: ref}) {
		return ref, nil
	}
	return "", fail("%w", err)
}

// Remove deletes an item. Unless Force is set, nothing may hold it in place; Unlink removes incoming and outgoing
// links cleanly before deleting while still refusing if it has children or is referred to in a body. Its result is a Removed.
type Remove struct {
	Ref    string
	Force  bool
	Unlink bool
}

// Removed is an item that was deleted.
type Removed struct{ ID, Title string }

func (r Remove) guarded() bool { return !r.Force }

func (r Remove) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	id, err := x.Resolve(r.Ref)
	if err != nil {
		return nil, fail("%w", err)
	}
	if !r.Force {
		mode := removeStrict
		if r.Unlink {
			mode = removeUnlink
		}
		if err := checkRemovable(x, id, mode); err != nil {
			return nil, err
		}
		if r.Unlink {
			s.e.unlinkAll(m, id)
			s.checkOwnership = true
		}
	}
	title := m.Items[id].Title
	delete(m.Items, id)
	return func(*index.Index) (any, error) { return Removed{ID: id, Title: title}, nil }, nil
}

type removeMode int

const (
	removeStrict removeMode = iota
	removeUnlink
)

type blockerGroup struct {
	what string
	rows []index.Row
}

// checkRemovable lists what holds an item in place and refuses when there is something.
func checkRemovable(x *index.Index, id string, mode removeMode) error {
	b, err := x.RemovalBlockers(id)
	if err != nil {
		return err
	}
	groups := blockerGroups(b, mode)
	if !anyBlocker(groups) {
		return nil
	}
	var msg strings.Builder
	fmt.Fprintf(&msg, "%s is still in use; remove or change these first, or use --force:", id)
	for _, g := range groups {
		for _, r := range g.rows {
			fmt.Fprintf(&msg, "\n  %s  %s  %s  %s", g.what, r.ID, r.NumberOrMark(), r.Title)
		}
	}
	return fail("%s", msg.String())
}

func blockerGroups(b index.Blockers, mode removeMode) []blockerGroup {
	if mode == removeUnlink {
		return []blockerGroup{{"child", b.Children}, {"referred to by", b.ReferBy}}
	}
	return []blockerGroup{{"child", b.Children}, {"linked from", b.LinkedBy}, {"referred to by", b.ReferBy}}
}

func anyBlocker(groups []blockerGroup) bool {
	return slices.ContainsFunc(groups, func(g blockerGroup) bool { return len(g.rows) > 0 })
}

func (e *Engine) unlinkAll(m *store.Model, id string) {
	for _, l := range slices.Clone(m.Items[id].Links) {
		e.unlink(m, id, l)
	}
	for _, otherID := range m.IDs() {
		for _, l := range slices.Clone(m.Items[otherID].Links) {
			if l.Target == id {
				e.unlink(m, otherID, l)
			}
		}
	}
}
