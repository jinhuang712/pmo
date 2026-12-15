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
		return newEvidence(b.r.p, rows, links, b.r, newProofScanner(src.At.Dir, src.At.Held))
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

// evidenceOf gives the sources of evidence of an item, and nil for one that has no evidence to speak of.
func (b *factBuilder) evidenceOf(row index.Row) *[]string {
	ev := b.evidence()
	if !ev.applies(row) {
		return nil
	}
	out := nonNil(ev.of(row))
	return &out
}

// changed gives when an item last changed, and nil with no history or for an item as the first commit left it.
func (b *factBuilder) changed(row index.Row) *int64 {
	t := b.times()[row.ID]
	if t == nil || t.Changed <= 0 || asFirstCommitted(t) {
		return nil
	}
	return &t.Changed
}

// stageSince gives when an item came to its status, and nil for an item with no status, with no history, or in its
// status since the first commit of the store.
func (b *factBuilder) stageSince(row index.Row) *int64 {
	t := b.times()[row.ID]
	if row.Status == "" || t == nil || inStatusSinceFirstCommit(t, row.Status) {
		return nil
	}
	at := stageAt(t, row.Status)
	if at <= 0 {
		return nil
	}
	return &at
}
