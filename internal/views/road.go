package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// The phases of a checkpoint. A phase is read from the work of the checkpoint, so nobody has to keep it up to date.
const (
	PhasePlanning       = "planning"       // no work has started
	PhaseImplementation = "implementation" // some feature is not yet said to be done
	PhaseTesting        = "testing"        // something is not yet proven, something blocks it, or an eval that must pass has not
	PhaseDelivery       = "delivery"       // all of it is proven, and no release has shipped it
	PhaseDelivered      = "delivered"      // a release that is out ships it
)

// Phases are the phases in order.
var Phases = []string{PhasePlanning, PhaseImplementation, PhaseTesting, PhaseDelivery, PhaseDelivered}

// The stages that the rules of the road name.
const (
	stageAgreed  = "agreed"
	stagePicked  = "specced"
	stageStarted = "building"
	stageClaimed = "claimed"
	kindTask     = "task"
)

// road knows what each checkpoint delivers, what blocks it and what ships it.
type road struct {
	p    *preset.Preset
	byID map[string]index.Row
	out  map[string][]string  // what a checkpoint delivers
	stop map[string][]string  // what blocks an item
	hold map[string][]string  // what an item blocks
	ship map[string][]string  // the releases that ship an item
	in   map[string][]string  // the checkpoints that deliver an item
	at   map[[2]string]string // the place of an item in the work of a checkpoint, by checkpoint and item
	drew map[string][]string  // the screens that draw a feature
	pass map[string][]string  // the evals that must pass for a point on the road
	wait map[string][]string  // the points on the roads that a milestone or a release waits for
}

func newRoad(p *preset.Preset, rows []index.Row, links []index.LinkRow) *road {
	r := &road{p: p, byID: map[string]index.Row{}, out: map[string][]string{}, stop: map[string][]string{}, hold: map[string][]string{}, ship: map[string][]string{},
		in: map[string][]string{}, drew: map[string][]string{}, pass: map[string][]string{}, wait: map[string][]string{}, at: map[[2]string]string{}}
	for _, row := range rows {
		r.byID[row.ID] = row
	}
	for _, l := range links {
		switch l.Type {
		case p.DeliveryLink:
			r.out[l.Src] = append(r.out[l.Src], l.Dst)
			r.in[l.Dst] = append(r.in[l.Dst], l.Src)
			r.at[[2]string{l.Src, l.Dst}] = l.Step
		case p.BlockLink:
			r.stop[l.Dst] = append(r.stop[l.Dst], l.Src)
			r.hold[l.Src] = append(r.hold[l.Src], l.Dst)
		case p.ShipLink:
			r.ship[l.Dst] = append(r.ship[l.Dst], l.Src)
		case p.DrawLink:
			r.drew[l.Dst] = append(r.drew[l.Dst], l.Src)
		case p.PassLink:
			r.pass[l.Src] = append(r.pass[l.Src], l.Dst)
		case p.WaitLink:
			r.wait[l.Src] = append(r.wait[l.Src], l.Dst)
		}
	}
	for cp, work := range r.out {
		slices.SortStableFunc(work, func(a, b string) int { return index.CompareWork(r.workRow(cp, a), r.workRow(cp, b)) })
	}
	return r
}

// workRow is an item as the work of a checkpoint holds it: with its place in that work as its step.
func (r *road) workRow(checkpoint, id string) index.Row {
	row := r.byID[id]
	row.Step = r.at[[2]string{checkpoint, id}]
	return row
}

// owed lists what a checkpoint still has to deliver or has delivered. An item that was put away is not owed.
func (r *road) owed(id string) []index.Row {
	var out []index.Row
	for _, dst := range r.out[id] {
		if row, ok := r.byID[dst]; ok && !r.p.IsAway(row.Status) {
			out = append(out, r.workRow(id, dst))
		}
	}
	return out
}

func (r *road) proven(rows []index.Row) int {
	n := 0
	for _, row := range rows {
		if row.Status == r.p.DoneStatus {
			n++
		}
	}
	return n
}

// reached reports whether an item has come as far as a stage. An item beside the main line counts by the stage it left.
func (r *road) reached(row index.Row, stage string) bool {
	at := row.Status
	if row.From != "" {
		at = row.From
	}
	return r.p.StageIndex(at) >= r.p.StageIndex(stage)
}

func (r *road) blocked(id string) bool {
	return slices.ContainsFunc(r.stop[id], func(src string) bool { return !r.p.IsClosed(r.byID[src].Status) })
}

// heldUp lists the open items that an item blocks.
func (r *road) heldUp(id string) []string {
	return slices.DeleteFunc(slices.Clone(r.hold[id]), func(dst string) bool { return r.p.IsClosed(r.byID[dst].Status) })
}

// unmet reports whether an eval that must pass for a point on the road has not passed.
func (r *road) unmet(id string) bool {
	return slices.ContainsFunc(r.pass[id], func(eval string) bool { return !r.evalSatisfied(r.byID[eval]) })
}

// EvalSatisfied reports whether an eval passes, either via an explicit passing result or a recorded measure with proof.
func EvalSatisfied(p *preset.Preset, row index.Row) bool {
	return p.Passes(row.Result) || (row.Class == "measure" && row.Result == "" && row.Value != "" && row.Proof != "")
}

func (r *road) evalSatisfied(row index.Row) bool {
	return EvalSatisfied(r.p, row)
}

func (r *road) featureGroupIDs(rows []index.Row) map[string]bool {
	group := map[string]bool{}
	for _, row := range rows {
		if slices.Contains(r.p.ClassKinds(), row.Kind) {
			group[row.EParent] = true
		}
	}
	return group
}

// ahead reports whether a milestone or a release was called reached while something it waits for is not.
func (r *road) ahead(row index.Row) bool {
	done := r.p.DoneStatus
	return row.Status == done && slices.ContainsFunc(r.wait[row.ID], func(dst string) bool { return r.byID[dst].Status != done })
}

func (r *road) shipped(id string) bool {
	return slices.ContainsFunc(r.ship[id], func(src string) bool { return r.byID[src].Status == r.p.DoneStatus })
}

// phase reads the phase of a checkpoint from its work.
func (r *road) phase(cp index.Row) string {
	owed := r.owed(cp.ID)
	started := func(row index.Row) bool { return r.reached(row, stageStarted) }
	unclaimed := func(row index.Row) bool { return row.Kind != kindTask && !r.reached(row, stageClaimed) }
	switch {
	case r.shipped(cp.ID):
		return PhaseDelivered
	case r.p.IsClosed(cp.Status):
		return PhaseDelivery
	case !slices.ContainsFunc(owed, started):
		return PhasePlanning
	case slices.ContainsFunc(owed, unclaimed):
		return PhaseImplementation
	case r.proven(owed) < len(owed) || r.blocked(cp.ID) || r.unmet(cp.ID):
		return PhaseTesting
	}
	return PhaseDelivery
}
