package views

import (
	"slices"
	"sync"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
)

// factSources are what the facts of work read beyond the road, each read once and only when a fact asks for it:
// the sources of evidence, and the times of the items from git.
type factSources struct {
	evidence func() *evidence
	times    func() map[string]*history.Times
}

// source gives the builder what the facts of work read beyond the road.
func (b *factBuilder) source(rows []index.Row, links []index.LinkRow, src FactSource) {
	b.evidence = sync.OnceValue(func() *evidence {
		var ps *proofScanner
		if src.At.Dir != "" {
			ps = newProofScanner(src.At.Dir, src.At.Held)
		}
		return newEvidence(b.r.p, rows, links, b.r, ps)
	})
	b.times = sync.OnceValue(func() map[string]*history.Times {
		if src.Times == nil {
			return nil
		}
		return src.Times()
	})
}

// ownerVia gives the item that a checkpoint delivers and that an owned item is owned through, empty when a
// checkpoint delivers the item itself, and nil for an item that no checkpoint owns.
func (b *factBuilder) ownerVia(row index.Row) *string {
	if slices.Contains(b.r.stopKinds(), row.Kind) {
		return nil
	}
	via, _ := b.r.owner(row.ID)
	switch via {
	case "":
		return nil
	case row.ID:
		via = ""
	}
	return &via
}

// evidenceOf gives the sources of evidence of an item, which every item has, none or some.
func (b *factBuilder) evidenceOf(row index.Row) *[]string {
	out := nonNil(b.evidence().of(row))
	return &out
}

// changed gives when an item last changed, and nil with no history; for an item as the first commit of the store left
// it, nil and true, since that commit is no moment of work on it.
func (b *factBuilder) changed(row index.Row) (*int64, bool) {
	t := b.times()[row.ID]
	switch {
	case t == nil || t.Changed <= 0:
		return nil, false
	case asFirstCommitted(t):
		return nil, true
	}
	return &t.Changed, false
}

// stageSince gives when an item came to its status, and nil for an item with no status or no history; for an item in
// its status since the first commit of the store, nil and true.
func (b *factBuilder) stageSince(row index.Row) (*int64, bool) {
	t := b.times()[row.ID]
	switch {
	case row.Status == "" || t == nil:
		return nil, false
	case inStatusSinceFirstCommit(t, row.Status):
		return nil, true
	}
	at := stageAt(t, row.Status)
	if at <= 0 {
		return nil, false
	}
	return &at, false
}
