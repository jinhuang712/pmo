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
	// Why says, of a wait that no link records, why the item waits: "place" when the place of the two on their road
	// makes it.
	Why         string `json:"why,omitempty"`
	Uncommitted bool   `json:"-"`
}

// Readiness is what stands between one item and its done status. An item with no gap is ready.
type Readiness struct {
	ID       string         `json:"id"`
	Ready    bool           `json:"ready"`
	Gaps     []Gap          `json:"gaps"`
	Evidence []EvalEvidence `json:"evidence,omitempty"`
	Subwork  []Subwork      `json:"subwork,omitempty"`
	// Reminders are what check reminds of about the item. They take nothing from its being ready.
	Reminders []string            `json:"reminders,omitempty"`
	Delivery  *DeliveryAssessment `json:"delivery,omitempty"`
}

// ReadinessOf says for each item what stands between it and its done status. It asks the same gates as the hints of
// pmo set do, so that "passed" has one meaning.
func ReadinessOf(x *index.Index, p *preset.Preset, ids []string, src HistorySource) ([]Readiness, error) {
	r, rows, groups, err := readRoad(x, p)
	if err != nil {
		return nil, err
	}
	g := GateFinder{r: r}
	subwork := r.indexSubwork(rows, groups)
	ev := newEvidenceCache(x, p, g.r, src)
	ev.preloadItems(ids)
	out := make([]Readiness, len(ids))
	for i, id := range ids {
		out[i] = g.readiness(id, ev)
		out[i].Subwork = subwork.forItem(id)
	}
	return out, nil
}

func (g *GateFinder) readiness(id string, ev *evidenceCache) Readiness {
	out := Readiness{ID: id, Gaps: []Gap{}, Evidence: g.evalEvidence(id, ev)}
	for _, c := range g.r.conditions(id) {
		if c.Passed {
			continue
		}
		gap := Gap{Gap: c.Type, ID: c.ID, Title: c.Title, Why: c.Why}
		if c.Type == GapTaskset && c.Source == standingSource {
			gap.Why = string(ev.standingDuty(g.r.byID[id], g.r.byID[c.ID]))
			gap.Uncommitted = gap.Why == string(DutyHistoryUnavailable) && ev.uncommittedAcceptance(id)
		}
		if c.Type == GapProof {
			gap.Title = "no proof yet"
		}
		out.Gaps = append(out.Gaps, gap)
	}
	out.Ready = len(out.Gaps) == 0
	return out
}

func (g *GateFinder) evalEvidence(id string, ev *evidenceCache) []EvalEvidence {
	r := g.r
	row := r.byID[id]
	var out []EvalEvidence
	for _, dst := range r.pass[id] {
		target, ok := r.byID[dst]
		if !ok || !isEvalKind(r.p, target.Kind) {
			continue
		}
		if itemEv := ev.evalEvidenceFor(row, r.passRes[[2]string{id, dst}], target); itemEv.Show() {
			out = append(out, itemEv)
		}
	}
	return out
}

const standingSource = "standing"

// Condition is one direct obligation, including those that already pass. Passed
// means exactly what the direct check uses. Later evidence is assessed separately.
type Condition struct {
	Type     string        `json:"type"`
	ID       string        `json:"id,omitempty"`
	Title    string        `json:"title,omitempty"`
	Source   string        `json:"source,omitempty"`
	Status   string        `json:"status,omitempty"`
	Result   string        `json:"result,omitempty"`
	Why      string        `json:"why,omitempty"`
	Passed   bool          `json:"passed"`
	Evidence *EvalEvidence `json:"evidence,omitempty"`
	Failed   bool          `json:"failed,omitempty"`
	Review   string        `json:"review,omitempty"`
	Unknown  string        `json:"unknown,omitempty"`
}

// conditions keeps the direct check, the summary and the delivery walk on the
// same rules. It needs no history. In particular, a resolved blocker stops
// nothing, and the order of two checkpoints adds no wait unless a milestone stands between them.
func (r *road) conditions(id string) []Condition {
	row := r.byID[id]
	out := r.gateConditions(row)
	for _, src := range r.stop[id] {
		if r.holds(src) {
			b := r.byID[src]
			out = append(out, Condition{Type: GapBlockedBy, ID: src, Title: b.Title, Status: b.Status})
		}
	}
	out = r.requireDone(out, id, r.p.DeliveryLink, r.deliveryOrder(id))
	out = r.requireDone(out, id, r.p.ShipLink, r.ships[id])
	out = r.requireDone(out, id, r.p.WaitLink, r.directWaits(id))
	if k, ok := r.p.Kind(row.Kind); ok && k.Board {
		out = append(out, Condition{Type: GapProof, Passed: row.Proof != ""})
	}
	return out
}

func (r *road) gateConditions(row index.Row) []Condition {
	id := row.ID
	out := []Condition{}
	for _, ck := range r.gates(id, AllGates) {
		c := Condition{Type: GapEval, ID: ck.ID, Title: ck.Title, Passed: ck.Passed, Result: ck.Result, Source: r.p.PassLink}
		if ck.Kind == r.p.TasksetKind() {
			c.Type = GapTaskset
			if !slices.Contains(r.pass[id], ck.ID) {
				c.Source = standingSource
			} else if ck.Standing && r.standingApplies(r.byID[ck.ID], row) {
				c.Source += "+" + standingSource
			}
		}
		out = append(out, c)
	}
	return out
}

// An item put away is no longer owed. A link to something that cannot
// complete, such as a decision, is a reference.
func (r *road) requireDone(out []Condition, from, kind string, ids []string) []Condition {
	seen := map[string]bool{}
	for _, id := range ids {
		row, ok := r.byID[id]
		if !ok || seen[id] || !r.completes(row) || r.p.IsAway(row.Status) {
			continue
		}
		seen[id] = true
		c := Condition{Type: kind, ID: id, Title: row.Title, Status: row.Status, Result: row.Result, Passed: r.isDone(row)}
		if kind == r.p.WaitLink && !slices.Contains(r.why[[2]string{from, id}], WaitRecorded) {
			c.Why = WaitPlace
		}
		out = append(out, c)
	}
	return out
}
