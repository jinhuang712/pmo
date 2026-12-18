package views

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
)

// GateCheck describes an explicit must-pass or standing verification requirement for an item or road stop.
type GateCheck struct {
	ID       string
	Kind     string
	Title    string
	Standing bool
	Result   string
	Passed   bool
}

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
	stageHalted  = "halted"
	kindTask     = "task"
)

// road knows what each checkpoint delivers, what blocks it and what ships it.
type road struct {
	p        *preset.Preset
	byID     map[string]index.Row
	replaced map[string]Replacement // what replaced each decision or design rule that another replaces
	out      map[string][]string    // what a checkpoint delivers
	stop     map[string][]string    // what blocks an item
	hold     map[string][]string    // what an item blocks
	ships    map[string][]string    // what each release ships, in link order
	ship     map[string][]string    // the releases that ship an item
	in       map[string][]string    // the checkpoints that deliver an item
	at       map[[2]string]string   // the place of an item in the work of a checkpoint, by checkpoint and item
	drew     map[string][]string    // the screens that draw a feature
	pass     map[string][]string    // the evals or tasksets that must pass for an item or road stop
	pending  map[[2]string]bool     // required observations awaiting confirmation on this checkpoint
	passRes  map[[2]string]string   // per-link result value on must-pass links, by [src, dst]
	wait     map[string][]string    // the stops on the roads that a checkpoint, milestone or release waits for
	why      map[[2]string][]string // the reasons of each wait, by the stop and the stop it waits for
	tasksets []index.Row            // standing tasksets declaring default applicability via On
}

func newRoad(p *preset.Preset, rows []index.Row, links []index.LinkRow) *road {
	r := &road{
		p: p, byID: make(map[string]index.Row, len(rows)), out: map[string][]string{}, stop: map[string][]string{}, hold: map[string][]string{}, ship: map[string][]string{},
		ships: map[string][]string{}, in: map[string][]string{}, drew: map[string][]string{}, pass: map[string][]string{}, passRes: map[[2]string]string{}, wait: map[string][]string{}, at: map[[2]string]string{},
		why: map[[2]string][]string{}, pending: map[[2]string]bool{}, replaced: Replacements(p, links),
	}
	tsKind := p.TasksetKind()
	for _, row := range rows {
		r.byID[row.ID] = row
		if tsKind != "" && row.Kind == tsKind && len(row.On) > 0 {
			r.tasksets = append(r.tasksets, row)
		}
	}
	for _, l := range links {
		r.readLink(l)
	}
	r.placeWaits(rows)
	for cp, work := range r.out {
		slices.SortStableFunc(work, func(a, b string) int { return index.CompareWork(r.workRow(cp, a), r.workRow(cp, b)) })
	}
	return r
}

// readLink records what one link says of the road.
func (r *road) readLink(l index.LinkRow) {
	p := r.p
	switch l.Type {
	case p.DeliveryLink:
		r.out[l.Src] = append(r.out[l.Src], l.Dst)
		r.in[l.Dst] = append(r.in[l.Dst], l.Src)
		r.at[[2]string{l.Src, l.Dst}] = l.Step
	case p.BlockLink:
		r.stop[l.Dst] = append(r.stop[l.Dst], l.Src)
		r.hold[l.Src] = append(r.hold[l.Src], l.Dst)
	case p.ShipLink:
		r.ships[l.Src] = append(r.ships[l.Src], l.Dst)
		r.ship[l.Dst] = append(r.ship[l.Dst], l.Src)
		if r.isStop(l.Dst) {
			r.addWait(l.Src, l.Dst, WaitShipped)
		}
	case p.DrawLink:
		r.drew[l.Dst] = append(r.drew[l.Dst], l.Src)
	case p.PassLink:
		r.pass[l.Src] = append(r.pass[l.Src], l.Dst)
		if l.Unconfirmed {
			r.pending[[2]string{l.Src, l.Dst}] = true
		} else if l.Result != "" {
			r.passRes[[2]string{l.Src, l.Dst}] = l.Result
		}
	case p.WaitLink:
		r.addWait(l.Src, l.Dst, WaitRecorded)
	}
}

// The reasons that a stop waits for another. A link records a wait; a milestone waits by its place for the stops before
// it on its road, and a checkpoint for the milestones before it; a release waits for the stops it ships.
const (
	WaitRecorded = "recorded"
	WaitPlace    = "place"
	WaitShipped  = "shipped"
)

// isStop reports whether an item is a checkpoint, a milestone or a release: a stop that waits and is waited for.
func (r *road) isStop(id string) bool {
	row, ok := r.byID[id]
	return ok && slices.Contains(r.p.RoadStopKinds(), row.Kind)
}

// addWait records that a stop waits for another, for a reason.
func (r *road) addWait(from, to, why string) {
	key := [2]string{from, to}
	if len(r.why[key]) == 0 {
		r.wait[from] = append(r.wait[from], to)
	}
	if !slices.Contains(r.why[key], why) {
		r.why[key] = append(r.why[key], why)
	}
}

// directWaits keeps a prerequisite once even when both its place and a
// recorded link name it. Shipments are checked separately.
func (r *road) directWaits(id string) []string {
	return r.waitsFor(id, WaitRecorded, WaitPlace)
}

// waitsFor lists what a stop waits for for any of the reasons.
func (r *road) waitsFor(id string, reasons ...string) []string {
	return slices.DeleteFunc(slices.Clone(r.wait[id]), func(to string) bool {
		return !slices.ContainsFunc(r.why[[2]string{id, to}], func(w string) bool { return slices.Contains(reasons, w) })
	})
}

// waitsOnlyFor lists what a stop waits for for that reason alone, and for no other.
func (r *road) waitsOnlyFor(id, reason string) []string {
	return slices.DeleteFunc(slices.Clone(r.wait[id]), func(to string) bool {
		return !slices.Equal(r.why[[2]string{id, to}], []string{reason})
	})
}

// placeWaits records what each stop waits for by its place on its road: the road of its module, or the road of the
// project for one at the root. A milestone is a gate, where every wait before it comes together: it waits for every
// checkpoint and milestone before it, back to the start, and a checkpoint waits for every milestone before it. A stop
// that was put away is not waited for.
func (r *road) placeWaits(rows []index.Row) {
	gate, cp := r.p.GateKind(), r.p.CheckpointKind()
	placed := slices.DeleteFunc(slices.Clone(rows), func(row index.Row) bool { return !row.Placed() || (row.Kind != cp && row.Kind != gate) })
	slices.SortStableFunc(placed, func(a, b index.Row) int { return strings.Compare(a.Order, b.Order) })
	stops, gates := map[string][]string{}, map[string][]string{}
	for _, row := range placed {
		before := gates[row.Module]
		if row.Kind == gate {
			before = stops[row.Module]
		}
		for _, id := range before {
			r.addWait(row.ID, id, WaitPlace)
		}
		if r.p.IsAway(row.Status) {
			continue
		}
		stops[row.Module] = append(stops[row.Module], row.ID)
		if row.Kind == gate {
			gates[row.Module] = append(gates[row.Module], row.ID)
		}
	}
}

// workRow is an item as the work of a checkpoint holds it: with its place in that work as its step.
func (r *road) workRow(checkpoint, id string) index.Row {
	row := r.byID[id]
	row.Step = r.at[[2]string{checkpoint, id}]
	return row
}

// owed lists what a checkpoint still has to deliver or has delivered. An item that was put away is not owed, and
// neither is one that is never done, such as a decision: the link to it is a reference.
func (r *road) owed(id string) []index.Row {
	var out []index.Row
	for _, dst := range r.out[id] {
		if row, ok := r.byID[dst]; ok && !r.p.IsAway(row.Status) && r.completes(row) {
			out = append(out, r.workRow(id, dst))
		}
	}
	return out
}

func (r *road) proven(rows []index.Row) int {
	n := 0
	for _, row := range rows {
		if r.isDone(row) {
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

// blocked reports whether something still holds an item back. A blocker that is never done, such as a design rule,
// holds nothing back: the link from it is a reference.
func (r *road) blocked(id string) bool {
	return slices.ContainsFunc(r.stop[id], r.holds)
}

// heldUp lists the open items that an item blocks.
func (r *road) heldUp(id string) []string {
	return slices.DeleteFunc(slices.Clone(r.hold[id]), func(dst string) bool { return r.p.IsClosed(r.byID[dst].Status) })
}

// GateScope controls whether standing tasksets are evaluated alongside explicit must-pass links.
type GateScope int

const (
	// ExplicitGates checks only explicit must-pass links on an item or road stop.
	ExplicitGates GateScope = iota
	// AllGates checks explicit must-pass links together with matching standing tasksets.
	AllGates
)

// unmet reports whether any explicit or standing must-pass gate for id has not passed.
func (r *road) unmet(id string) bool {
	row, ok := r.byID[id]
	scope := ExplicitGates
	if ok && !r.p.IsClosed(row.Status) {
		scope = AllGates
	}
	return slices.ContainsFunc(r.gates(id, scope), func(g GateCheck) bool { return !g.Passed })
}

func (r *road) gates(id string, scope GateScope) []GateCheck {
	row, ok := r.byID[id]
	if !ok {
		return nil
	}
	var out []GateCheck
	seen := map[string]bool{}
	for _, dst := range r.pass[id] {
		out = append(out, r.explicitGate(id, dst))
		seen[dst] = true
	}
	if scope != AllGates {
		return out
	}
	for _, ts := range r.tasksets {
		if !seen[ts.ID] && r.standingApplies(ts, row) {
			out = append(out, GateCheck{ID: ts.ID, Kind: ts.Kind, Title: ts.Title, Standing: true})
		}
	}
	return out
}

func (r *road) explicitGate(src, dst string) GateCheck {
	target := r.byID[dst]
	res := r.passRes[[2]string{src, dst}]
	if tsKind := r.p.TasksetKind(); tsKind != "" && target.Kind == tsKind {
		return GateCheck{ID: dst, Kind: target.Kind, Title: target.Title, Standing: len(target.On) > 0, Result: res, Passed: r.p.Passes(res)}
	}
	if r.pending[[2]string{src, dst}] {
		return GateCheck{ID: dst, Kind: target.Kind, Title: target.Title}
	}
	if res != "" {
		return GateCheck{ID: dst, Kind: target.Kind, Title: target.Title, Result: res, Passed: r.p.Passes(res)}
	}
	return GateCheck{ID: dst, Kind: target.Kind, Title: target.Title, Result: target.Result, Passed: r.evalSatisfied(target)}
}

func (r *road) standingApplies(ts, target index.Row) bool {
	return StandingApplies(r.p, ts, target, r.owed(target.ID))
}

// StandingApplies reports whether a standing taskset applies by default to target, considering kind, module, and scope prefixes.
func StandingApplies(p *preset.Preset, ts, target index.Row, targetWork []index.Row) bool {
	if ts.Kind != p.TasksetKind() || !slices.Contains(ts.On, target.Kind) {
		return false
	}
	if ts.Module != "" && target.Module != ts.Module {
		return false
	}
	if len(ts.Scopes) == 0 {
		return true
	}
	if scopesOverlap(ts.Scopes, target.Scopes) {
		return true
	}
	if target.Kind != p.CheckpointKind() || len(target.Scopes) > 0 {
		return false
	}
	return slices.ContainsFunc(targetWork, func(w index.Row) bool {
		return !p.IsAway(w.Status) && scopesOverlap(ts.Scopes, w.Scopes)
	})
}

func scopesOverlap(a, b []string) bool {
	for _, sa := range a {
		for _, sb := range b {
			if sa == sb || strings.HasPrefix(sb, sa+"/") || strings.HasPrefix(sa, sb+"/") {
				return true
			}
		}
	}
	return false
}

// GateFinder resolves explicit and standing verification gates over a store index.
type GateFinder struct {
	r *road
}

// NewGateFinder builds a reusable gate resolver from an index and preset.
func NewGateFinder(x *index.Index, p *preset.Preset) (*GateFinder, error) {
	rows, err := x.List(index.Filter{})
	if err != nil {
		return nil, err
	}
	links, err := x.Links()
	if err != nil {
		return nil, err
	}
	return &GateFinder{r: newRoad(p, rows, links)}, nil
}

// UnmetGates returns explicit and optionally standing gates for id that have not yet passed.
func (g *GateFinder) UnmetGates(id string, scope GateScope) []GateCheck {
	var unmet []GateCheck
	for _, ck := range g.r.gates(id, scope) {
		if !ck.Passed {
			unmet = append(unmet, ck)
		}
	}
	return unmet
}

// ReadyCheckpointGates reports the open delivering checkpoint for workID if all its delivered work is now verified while gates remain unpassed.
func (g *GateFinder) ReadyCheckpointGates(workID string) (string, []GateCheck) {
	for _, cpID := range g.r.in[workID] {
		cp, ok := g.r.byID[cpID]
		if !ok || cp.Kind != g.r.p.CheckpointKind() || g.r.p.IsClosed(cp.Status) {
			continue
		}
		owed := g.r.owed(cpID)
		if len(owed) == 0 || g.r.proven(owed) < len(owed) {
			continue
		}
		if unmet := g.UnmetGates(cpID, AllGates); len(unmet) > 0 {
			return cpID, unmet
		}
	}
	return "", nil
}

// EvalSatisfied reports whether an eval passes, either via an explicit passing result or a recorded measure with proof.
func EvalSatisfied(p *preset.Preset, row index.Row) bool {
	return p.EvalSatisfied(row.Class, row.Value, row.Result, row.Proof)
}

func (r *road) evalSatisfied(row index.Row) bool {
	return EvalSatisfied(r.p, row)
}

func featureGroups(p *preset.Preset, rows []index.Row) map[string]bool {
	classes := p.ClassKinds()
	group := map[string]bool{}
	for _, row := range rows {
		if slices.Contains(classes, row.Kind) && row.EParent != "" {
			group[row.EParent] = true
		}
	}
	return group
}

func (r *road) featureGroupIDs(rows []index.Row) map[string]bool {
	return featureGroups(r.p, rows)
}

// ahead reports whether a checkpoint, milestone or release was called reached while something it waits for is not.
func (r *road) ahead(row index.Row) bool {
	done := r.p.DoneStatus
	return row.Status == done && slices.ContainsFunc(r.wait[row.ID], func(dst string) bool { return r.byID[dst].Status != done })
}

// waitCycle reports whether this road stop can reach itself through waits-for links.
func (r *road) waitCycle(row index.Row) bool {
	if len(r.wait[row.ID]) == 0 {
		return false
	}
	stack := slices.Clone(r.wait[row.ID])
	seen := make(map[string]bool)
	for len(stack) > 0 {
		last := len(stack) - 1
		id := stack[last]
		stack = stack[:last]
		if id == row.ID {
			return true
		}
		if !seen[id] {
			seen[id] = true
			stack = append(stack, r.wait[id]...)
		}
	}
	return false
}

func (r *road) shipped(id string) bool {
	return slices.ContainsFunc(r.ship[id], func(src string) bool { return r.byID[src].Status == r.p.DoneStatus })
}

// phase reads the phase of a checkpoint from its work.
func (r *road) phase(cp index.Row) string {
	owed := r.owed(cp.ID)
	// A delivered stop still counts towards completion, but its own stage
	// cannot start implementation here or keep it running.
	staged := func(row index.Row) bool {
		k, ok := r.p.Kind(row.Kind)
		return !ok || k.Status && !r.isStop(row.ID)
	}
	started := func(row index.Row) bool { return staged(row) && r.reached(row, stageStarted) }
	unclaimed := func(row index.Row) bool { return staged(row) && row.Kind != kindTask && !r.reached(row, stageClaimed) }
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
