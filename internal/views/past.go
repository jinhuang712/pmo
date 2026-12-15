package views

import (
	"slices"
	"sync"
	"time"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/preset"
)

// Past reads the times of the items from git. It is asked only when a reminder depends on them, since git takes its time.
type Past func() map[string]*history.Times

// past answers what was so at an earlier moment. With no times, as outside git, it knows nothing and says no.
type past struct {
	preset *preset.Preset
	times  func() map[string]*history.Times
}

func newPast(p *preset.Preset, read Past) past {
	return past{preset: p, times: sync.OnceValue(read)}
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

// changed is when the item was last modified in git history, or 0.
func (p past) changed(id string) int64 {
	if t := p.times()[id]; t != nil {
		return t.Changed
	}
	return 0
}

// since is when the item last came to the status, tracing back across contiguous side holds, or 0.
func (p past) since(id, status string) int64 {
	if p.times == nil {
		return 0
	}
	t := p.times()[id]
	if t == nil {
		return 0
	}
	if p.preset != nil && status == p.preset.DoneStatus {
		if m, ok := acceptanceMoveIn(p.preset, t, nil); ok {
			return m.At
		}
		return 0
	}
	var at int64
	for _, m := range t.Moves {
		if m.Status == status {
			at = m.At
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

const (
	hoursPerDay = 24
	ageDays3    = 3
	ageDays7    = 7
	ageDays14   = 14
	ageDays30   = 30
)

// AgeLabels name the five age buckets, from the newest to the oldest, which do not overlap and fix no cutoff of
// their own: a reader judges what is old.
var AgeLabels = []string{"≤3d", "4–7d", "8–14d", "15–30d", ">30d"}

// ageBucket gives the place in AgeLabels of the bucket of a moment, by its age at now.
func ageBucket(at int64, now time.Time) int {
	day := hoursPerDay * time.Hour
	age := now.Sub(time.Unix(at, 0))
	for i, days := range []int{ageDays3, ageDays7, ageDays14, ageDays30} {
		if age <= time.Duration(days)*day {
			return i
		}
	}
	return len(AgeLabels) - 1
}

// stageAt is when an item last came to its status, as git saw it, or when it last changed when git saw no move.
func stageAt(t *history.Times, status string) int64 {
	if t == nil {
		return 0
	}
	for _, m := range slices.Backward(t.Moves) {
		if m.Status == status {
			return m.At
		}
	}
	return t.Changed
}
