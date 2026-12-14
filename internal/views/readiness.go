package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The kinds of gap that stand between an item and its done status. The link ones are named after the link type of the preset.
const (
	GapEval      = "eval"
	GapTaskset   = "taskset"
	GapBlockedBy = "blocked-by"
	GapProof     = "proof"
)

// Gap is one thing that stands between an item and its done status. ID and Title say the other item, and are empty
// for a missing proof.
type Gap struct {
	Gap   string `json:"gap"`
	ID    string `json:"id"`
	Title string `json:"title"`
	// Why says, of a wait that no link records, why the item waits: "place" for a checkpoint before a milestone on its
	// road.
	Why string `json:"why,omitempty"`
}

// Readiness is what stands between one item and its done status. An item with no gap is ready.
type Readiness struct {
	ID    string `json:"id"`
	Ready bool   `json:"ready"`
	Gaps  []Gap  `json:"gaps"`
	// Reminders are what check reminds of about the item. They take nothing from its being ready.
	Reminders []string `json:"reminders,omitempty"`
}

// ReadinessOf says for each item what stands between it and its done status. It asks the same gates as the hints of
// pmo set do, so that "passed" has one meaning.
func ReadinessOf(x *index.Index, p *preset.Preset, ids []string) ([]Readiness, error) {
	g, err := NewGateFinder(x, p)
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	out := make([]Readiness, len(ids))
	for i, id := range ids {
		out[i] = g.readiness(id, links)
	}
	return out, nil
}

func (g *GateFinder) readiness(id string, links []index.LinkRow) Readiness {
	r := g.r
	row := r.byID[id]
	out := Readiness{ID: id, Gaps: []Gap{}}
	tsKind := r.p.TasksetKind()
	for _, ck := range g.UnmetGates(id, AllGates) {
		gap := GapEval
		if tsKind != "" && ck.Kind == tsKind {
			gap = GapTaskset
		}
		out.Gaps = append(out.Gaps, Gap{Gap: gap, ID: ck.ID, Title: ck.Title})
	}
	for _, src := range r.stop[id] {
		if r.holds(src) {
			b := r.byID[src]
			out.Gaps = append(out.Gaps, Gap{Gap: GapBlockedBy, ID: b.ID, Title: b.Title})
		}
	}
	out.Gaps = append(out.Gaps, r.undone(r.p.DeliveryLink, r.out[id])...)
	out.Gaps = append(out.Gaps, r.undone(r.p.ShipLink, shippedBy(r.p, id, links))...)
	out.Gaps = append(out.Gaps, r.waitGaps(id)...)
	if row.Proof == "" && slices.Contains(r.p.BoardKinds(), row.Kind) {
		out.Gaps = append(out.Gaps, Gap{Gap: GapProof, Title: "no proof yet"})
	}
	out.Ready = len(out.Gaps) == 0
	return out
}

// undone lists the items, under the name of a gap, that are not done. An item that was put away is not owed, and
// neither is one that is never done, such as a decision: the link to it is a reference.
func (r *road) undone(gap string, ids []string) []Gap {
	var out []Gap
	seen := map[string]bool{}
	for _, id := range ids {
		row, ok := r.byID[id]
		if !ok || seen[id] || !r.completes(row) || r.isDone(row) || r.p.IsAway(row.Status) {
			continue
		}
		seen[id] = true
		out = append(out, Gap{Gap: gap, ID: row.ID, Title: row.Title})
	}
	return out
}

// waitGaps lists the stops an item waits for that are not done, each marked when it waits for it by its place alone.
func (r *road) waitGaps(id string) []Gap {
	gaps := r.undone(r.p.WaitLink, r.waitsFor(id, WaitRecorded, WaitPlace))
	for i, g := range gaps {
		if !slices.Contains(r.why[[2]string{id, g.ID}], WaitRecorded) {
			gaps[i].Why = WaitPlace
		}
	}
	return gaps
}

// shippedBy lists what the item ships, in the order of its links.
func shippedBy(p *preset.Preset, id string, links []index.LinkRow) []string {
	var out []string
	for _, l := range links {
		if l.Type == p.ShipLink && l.Src == id {
			out = append(out, l.Dst)
		}
	}
	return out
}
