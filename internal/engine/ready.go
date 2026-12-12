package engine

import (
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/views"
)

// Readiness is what stands between one item and its done status, and Gap is one such thing.
type (
	Readiness = views.Readiness
	Gap       = views.Gap
)

// GapProof is the gap of an item that has no proof yet.
const GapProof = views.GapProof

// Ready says for each item what stands between it and its done status, in the order given and an item once. An item
// of a kind that has no status has no done status, and asking about it is a usage error. Nothing is read of the
// rest of the store, so it audits nothing.
func (e *Engine) Ready(refs []string) ([]Readiness, error) {
	var out []Readiness
	err := e.read(func(_ string, x *index.Index) error {
		ids, err := e.readyIDs(x, refs)
		if err != nil {
			return err
		}
		out, err = views.ReadinessOf(x, e.p, ids)
		return err
	})
	return out, err
}

// readyIDs resolves every reference before anything is asked, so that one that fails ends the run with no answer.
func (e *Engine) readyIDs(x *index.Index, refs []string) ([]string, error) {
	var ids []string
	seen := map[string]bool{}
	for _, ref := range refs {
		id, err := x.Resolve(ref)
		if err != nil {
			return nil, fail("%w", err)
		}
		row, _, err := x.Get(id)
		if err != nil {
			return nil, err
		}
		if k, ok := e.p.Kind(row.Kind); !ok || !k.Status {
			return nil, usageErr("%s is a %s, which has no status to be ready for", id, row.Kind)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}
