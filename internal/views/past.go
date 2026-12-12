package views

import (
	"sync"

	"github.com/jinhuang712/pmo/internal/history"
)

// Past reads the times of the items from git. It is asked only when a reminder depends on them, since git takes its time.
type Past func() map[string]*history.Times

// past answers what was so at an earlier moment. With no times, as outside git, it knows nothing and says no.
type past struct {
	times func() map[string]*history.Times
}

func newPast(read Past) past {
	return past{times: sync.OnceValue(read)}
}

// asFirstCommitted reports whether an item is as the first commit of the store left it. Its moment is the day the
// project came to pmo, or began, and not a moment of work on it: a project that moves to pmo brings hundreds of items
// along in one commit, and they did not all happen that day.
func asFirstCommitted(t *history.Times) bool {
	return t != nil && t.Initial && t.Changed == t.Added
}

// inStatusSinceFirstCommit reports whether an item has had its status since the first commit of the store.
func inStatusSinceFirstCommit(t *history.Times, status string) bool {
	return t != nil && t.Initial && stageAt(t, status) == t.Added
}

// cameIn reports whether the item has had this status since the first commit of the store brought it in. A project that
// moves to pmo brings such items along, and what was done before pmo is not a slip of today. An item that a later
// commit added did not come in so, even when the store was committed empty first.
func (p past) cameIn(id, status string) bool {
	t := p.times()[id]
	switch {
	case t == nil:
		return false
	case t.Added == 0:
		return len(t.Moves) == 0
	}
	return t.Initial && len(t.Moves) == 1 && t.Moves[0].Status == status
}

// added is when the item was first added to git history, or 0.
func (p past) added(id string) int64 {
	if t := p.times()[id]; t != nil {
		return t.Added
	}
	return 0
}

// changed is when the item was last modified in git history, or 0.
func (p past) changed(id string) int64 {
	if t := p.times()[id]; t != nil {
		return t.Changed
	}
	return 0
}

// since is when the item last came to the status, or 0.
func (p past) since(id, status string) int64 {
	var at int64
	if t := p.times()[id]; t != nil {
		for _, m := range t.Moves {
			if m.Status == status {
				at = m.At
			}
		}
	}
	return at
}

// had reports whether the item had the status at a moment.
func (p past) had(id, status string, at int64) bool {
	was := ""
	if t := p.times()[id]; t != nil {
		for _, m := range t.Moves {
			if m.At <= at {
				was = m.Status
			}
		}
	}
	return was == status
}
