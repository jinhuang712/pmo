package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
)

type evalGateStatus uint8

const (
	evalGateOK evalGateStatus = iota
	evalGateUnmetAtClosure
	evalGateRegressed
)

func (r *road) unmetEvalAtClosure(row index.Row, was past, ev *evidenceCache) bool {
	return r.hasEvalGateStatus(row, was, ev, evalGateUnmetAtClosure)
}

func (r *road) regressedEval(row index.Row, was past, ev *evidenceCache) bool {
	return r.hasEvalGateStatus(row, was, ev, evalGateRegressed)
}

func (r *road) hasEvalGateStatus(row index.Row, was past, ev *evidenceCache, want evalGateStatus) bool {
	return slices.ContainsFunc(r.pass[row.ID], func(dst string) bool {
		return r.classifyEvalLink(row, dst, was, ev) == want
	})
}

func (r *road) classifyEvalLink(row index.Row, dst string, was past, ev *evidenceCache) evalGateStatus {
	target, ok := r.byID[dst]
	if !ok {
		return evalGateOK
	}
	if k, ok := r.p.Kind(target.Kind); !ok || !k.Eval {
		return evalGateOK
	}
	if r.pending[[2]string{row.ID, dst}] {
		return evalGateUnmetAtClosure
	}
	linkRes := r.passRes[[2]string{row.ID, dst}]
	if status, handled := r.evalGateFromHistory(row, target, linkRes, ev); handled {
		return status
	}
	if linkRes != "" {
		return r.snapshotEvalStatus(linkRes, target)
	}
	return r.legacyEvalStatus(row, target, was)
}

func (r *road) evalGateFromHistory(row, target index.Row, linkRes string, ev *evidenceCache) (evalGateStatus, bool) {
	if ev == nil || (ev.src.Times == nil && ev.src.InGit == nil) {
		return evalGateOK, false
	}
	e := ev.evalEvidenceFor(row, linkRes, target)
	if e.Context == "late-link" {
		return evalGateOK, true
	}
	if linkRes == "" && !r.evalSatisfied(target) && ev.unmerged() && (!e.Available || (e.Accepted != nil && e.Accepted.Target != e.Now.Target)) {
		return evalGateUnmetAtClosure, true
	}
	if e.Available {
		return r.snapshotEvalStatus(e.Result, target), true
	}
	if r.withholdEvalGateReminder(ev, row.ID, linkRes) {
		return evalGateOK, true
	}
	return evalGateOK, false
}

func (r *road) withholdEvalGateReminder(ev *evidenceCache, id, linkRes string) bool {
	acc, hasGit := ev.acceptanceMove(id)
	if !hasGit {
		return ev.inGit() && linkRes != "" && !r.p.Passes(linkRes)
	}
	return acc == nil || acc.Unresolved || acc.Commit == ""
}

func (r *road) snapshotEvalStatus(linkRes string, target index.Row) evalGateStatus {
	if !r.p.Passes(linkRes) {
		return evalGateUnmetAtClosure
	}
	if !r.evalSatisfied(target) {
		return evalGateRegressed
	}
	return evalGateOK
}

func (r *road) legacyEvalStatus(row, target index.Row, was past) evalGateStatus {
	if r.evalSatisfied(target) {
		return evalGateOK
	}
	curMissed := target.Result != "" && !r.p.Passes(target.Result)
	if curMissed {
		if closedAt := was.since(row.ID, r.p.DoneStatus); closedAt > 0 && was.changed(target.ID) > closedAt {
			return evalGateRegressed
		}
	}
	return evalGateUnmetAtClosure
}

// multiDelivered reports whether two checkpoints deliver an item, in any modules, since the checkpoints of all
// modules are one road and an item has one place on it. A checkpoint that was put away is left out.
func (r *road) multiDelivered(row index.Row) bool {
	return len(r.deliverers(row)) > 1
}

// deliverers names the checkpoints that deliver an item and are not put away, each once, in the order of its links.
func (r *road) deliverers(row index.Row) []string {
	var out []string
	for _, cpID := range r.in[row.ID] {
		cp, ok := r.byID[cpID]
		if slices.Contains(out, cpID) || !ok || cp.Kind != r.p.CheckpointKind() || r.p.IsAway(cp.Status) {
			continue
		}
		out = append(out, cpID)
	}
	return out
}

func (r *road) orphanScreenRule(links []index.LinkRow) rule {
	modules, incoming := map[string]bool{}, map[string]bool{}
	for _, link := range links {
		if src := r.byID[link.Src]; link.Type == "leads-to" && src.Kind == "screen" {
			modules[src.Module] = true
			incoming[link.Dst] = true
		}
	}
	return rule{"screen has no incoming leads-to link (tag entry if it is an entry screen)", func(row index.Row) bool {
		return row.Kind == "screen" && modules[row.Module] && !r.p.IsClosed(row.Status) &&
			(row.Class == "" || row.Class == "screen") && r.byID[row.Parent].Kind != "screen" &&
			!incoming[row.ID] && !slices.Contains(row.Tags, "entry")
	}}
}

// remindBlocked is the reminder of an item verified while an open blocker still blocks it.
const remindBlocked = "verified while a blocker is open"

func (r *road) openBlockerIDs(row index.Row) []string {
	var out []string
	for _, src := range r.stop[row.ID] {
		if r.holds(src) {
			out = append(out, src)
		}
	}
	return out
}

// unpassedTaskset reports whether a verified item left an explicit or applicable standing taskset unpassed.
func (r *road) unpassedTaskset(row index.Row, was past, ev *evidenceCache) bool {
	if was.cameIn(row.ID, r.p.DoneStatus) {
		return false
	}
	tsKind := r.p.TasksetKind()
	if slices.ContainsFunc(r.gates(row.ID, ExplicitGates), func(g GateCheck) bool { return g.Kind == tsKind && !g.Passed }) {
		return true
	}
	return slices.ContainsFunc(r.tasksets, func(ts index.Row) bool {
		return r.standingTasksetUnpassed(row, ts, ev)
	})
}

func (r *road) standingTasksetUnpassed(row, ts index.Row, ev *evidenceCache) bool {
	if slices.Contains(r.pass[row.ID], ts.ID) || !r.standingApplies(ts, row) {
		return false
	}
	return ev.standingDuty(row, ts) != DutyAfterAcceptance
}
