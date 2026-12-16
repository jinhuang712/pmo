package views

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// Incoming is the work of a module that checkpoints of other modules deliver: the open items, each with the checkpoint
// that delivers it, and how many are done. A reader of the road of a module finds it beside the module's own road.
type Incoming struct {
	Open []IncomingItem `json:"open"`
	Done int            `json:"done"`
}

// IncomingItem is an open item of a module and the checkpoint of another module that delivers it.
type IncomingItem struct {
	ID     string        `json:"id"`
	Status string        `json:"status"`
	Title  string        `json:"title"`
	By     CheckpointRef `json:"by"`
}

// CheckpointRef names a checkpoint, with its module, since every module numbers its checkpoints from 1.
type CheckpointRef struct {
	ID          string `json:"id"`
	Module      string `json:"module,omitempty"`
	ModuleTitle string `json:"-"` // for a text that shows no IDs
	Number      string `json:"number"`
	Title       string `json:"title"`
}

// incoming finds the items of a module that a checkpoint of another module delivers, or nil when there are none.
// An item that was put away is not owed, and one that is never done, such as a decision, is a reference and no work:
// both are left out. An eval is done when its result passes, as the checkpoint counts it.
func (s *summarizer) incoming(module string, rows []index.Row) *Incoming {
	var in Incoming
	for _, row := range rows {
		cp, ok := s.deliveredFrom(module, row)
		switch {
		case !ok || s.p.IsAway(row.Status) || !s.road.completes(row):
		case s.p.IsClosed(row.Status) || s.road.isDone(row):
			in.Done++
		default:
			in.Open = append(in.Open, IncomingItem{ID: row.ID, Status: row.Status, Title: row.Title, By: cp})
		}
	}
	if len(in.Open) == 0 && in.Done == 0 {
		return nil
	}
	return &in
}

// deliveredFrom finds the checkpoint of another module that delivers an item, if one does.
func (s *summarizer) deliveredFrom(module string, row index.Row) (CheckpointRef, bool) {
	for _, id := range s.road.in[row.ID] {
		if cp := s.road.byID[id]; cp.Module != module {
			return s.road.checkpointRef(cp), true
		}
	}
	return CheckpointRef{}, false
}

func (r *road) checkpointRef(cp index.Row) CheckpointRef {
	return CheckpointRef{ID: cp.ID, Module: cp.Module, ModuleTitle: r.byID[cp.Module].Title, Number: cp.NumberOrMark(), Title: cp.Title}
}

// writeIncoming says what checkpoints of other modules deliver of a module, with the checkpoint of each open item.
func (sc Scope) writeIncoming(out *strings.Builder, r *Refs, f *Few) {
	in := sc.Incoming
	if in == nil {
		return
	}
	fmt.Fprintf(out, "  incoming: %d open · %d done, delivered by checkpoints of other modules\n", len(in.Open), in.Done)
	for _, it := range in.Open[:f.take(sc.groupName("incoming"), len(in.Open))] {
		fmt.Fprintf(out, "    %s  by %s\n", Cols(r.ID(it.ID), it.Status, it.Title), it.By.text(r))
	}
}

// text names a checkpoint as a line of the one road does: its module, its number and its title.
func (c CheckpointRef) text(r *Refs) string {
	module := r.ID(c.Module)
	if module == "" {
		module = c.ModuleTitle
	}
	parts := []string{module, r.ID(c.Number), c.Title}
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return strings.Join(kept, " ") + r.Bracket(c.ID)
}
