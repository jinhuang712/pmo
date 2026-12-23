package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/store"
)

// Why a change took a result or a proof off an item that it did not name: what they spoke of is no longer so.
const (
	DroppedByValue  = "value"
	DroppedByTarget = "target"
	DroppedByStatus = "status"
)

// Dropped is the result and the proof that a run took off an item without being asked, each with its text, so that
// the caller can give again what still holds.
type Dropped struct {
	ID     string `json:"id"`
	Result string `json:"result,omitempty"`
	Proof  string `json:"proof,omitempty"`
	Why    string `json:"why"`
}

// recordDropped keeps what followed another field away. A field that the command names is the caller's own doing.
func (s *session) recordDropped(it *store.Item, was store.Item, assigns []Field) {
	d := Dropped{ID: it.ID, Why: DroppedByStatus}
	switch {
	case it.Value != was.Value:
		d.Why = DroppedByValue
	case it.Target != was.Target:
		d.Why = DroppedByTarget
	}
	if it.Result == "" && !fieldGiven(assigns, "result") {
		d.Result = was.Result
	}
	if it.Proof == "" && !fieldGiven(assigns, "proof") {
		d.Proof = was.Proof
	}
	if d.Result != "" || d.Proof != "" {
		s.applied.Dropped = append(s.applied.Dropped, d)
	}
}

// settleDropped leaves out what the run gave anew or removed later on, so that a batch tells only of what is gone.
func (s *session) settleDropped(after *index.Index) error {
	var gone []Dropped
	for _, d := range s.applied.Dropped {
		// Resolve would take the start of another ID for an item that the run removed.
		held, err := after.Holders(d.ID)
		if err != nil {
			return err
		}
		if len(held) == 0 {
			continue // the run removed the item
		}
		if d = d.stillGone(held[0].Row); d.Result != "" || d.Proof != "" {
			gone = append(gone, d)
		}
	}
	s.applied.Dropped = gone
	return nil
}

// stillGone gives what the item, as the run left it, holds no more.
func (d Dropped) stillGone(row index.Row) Dropped {
	d.ID = row.ID
	if row.Result != "" {
		d.Result = ""
	}
	if row.Proof != "" {
		d.Proof = ""
	}
	return d
}
