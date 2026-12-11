package engine

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Link adds a relation of a type from one item to another. Adding one that is there changes nothing and is no
// failure. Result or ClearResult updates the result value on a must-pass link in format 2. Its result is a Linked.
type Link struct {
	From, Type, To string
	Result         string
	ClearResult    bool
}

// Unlink removes a relation. Removing one that is not there changes nothing. A target that names no item is still
// removed when the link is there, so that a dangling link can be cleaned up. Its result is a Linked.
type Unlink struct{ From, Type, To string }

// Linked is a relation that was added or removed.
type Linked struct{ From, Type, To, Result string }

// linkOp is what to do with a relation.
type linkOp int

const (
	opLink linkOp = iota
	opUnlink
)

func (l Link) guarded() bool   { return true }
func (l Unlink) guarded() bool { return true }

func (l Link) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	return s.e.linkOrUnlink(m, x, l, opLink)
}

func (l Unlink) apply(s *session, m *store.Model, x *index.Index) (outcome, error) {
	return s.e.linkOrUnlink(m, x, Link{From: l.From, Type: l.Type, To: l.To}, opUnlink)
}

func (e *Engine) linkOrUnlink(m *store.Model, x *index.Index, l Link, op linkOp) (outcome, error) {
	from, err := x.Resolve(l.From)
	if err != nil {
		return nil, fail("%v", err)
	}
	to, err := resolveEnd(x, m.Items[from], l.Type, l.To, op)
	if err != nil {
		return nil, err
	}
	link := store.Link{Type: l.Type, Target: to}
	res := ""
	if op == opLink {
		m.Items[from].AddLink(link)
		if l.Result != "" || l.ClearResult {
			if m.Version < store.FormatVersion {
				return nil, fail("link values require format %d; run pmo upgrade", store.FormatVersion)
			}
			m.Items[from].SetLinkValue(link, store.ResultKey, l.Result)
			res = l.Result
		}
	} else {
		e.unlink(m, from, link)
	}
	return func(*index.Index) (any, error) { return Linked{From: from, Type: l.Type, To: to, Result: res}, nil }, nil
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
	return "", fail("%v", err)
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
		return nil, fail("%v", err)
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
