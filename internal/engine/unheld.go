package engine

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
	"github.com/jinhuang712/pmo/internal/views"
)

// recordWait keeps an item that this run claimed, halted or gave a new note, since that is where a wait gets told in
// words, or in none.
func (s *session) recordWait(it *store.Item, was store.Item) {
	moved := it.Status != was.Status && (it.Status == stageClaimed || it.Status == stageHalted)
	noted := it.Note != "" && it.Note != was.Note
	if !moved && !noted {
		return
	}
	if s.toldWait == nil {
		s.toldWait = map[string]bool{}
	}
	s.toldWait[it.ID] = true
}

// collectUnheld reports which of those items nothing holds back once the run ends, so that a link made later in the
// same batch counts.
func (s *session) collectUnheld(after *index.Index, gf *views.GateFinder) error {
	for id := range s.toldWait {
		r, ok, err := after.Get(id)
		if err != nil {
			return err
		}
		if !ok || !CanWait(s.e.p, r) || gf.Blocked(id) {
			continue
		}
		if s.applied.Unheld == nil {
			s.applied.Unheld = map[string]bool{}
		}
		s.applied.Unheld[id] = true
	}
	return nil
}

// CanWait reports whether an item is open work, or an open screen, that something could hold up. A question is itself
// what others wait for, and work that was put on hold waits by choice.
func CanWait(p *preset.Preset, r index.Row) bool {
	if p.IsClosed(r.Status) || r.Class == p.AskClass || (p.IsSide(r.Status) && r.Status != stageHalted) {
		return false
	}
	return slices.Contains(p.BoardKinds(), r.Kind)
}
