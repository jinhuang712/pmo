package views

import (
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

type evalGateStatus uint8

const (
	evalGateOK evalGateStatus = iota
	evalGateUnmetAtClosure
	evalGateRegressed
)

func (r *road) unmetEvalAtClosure(row index.Row, was past) bool {
	return r.hasEvalGateStatus(row, was, evalGateUnmetAtClosure)
}

func (r *road) regressedEval(row index.Row, was past) bool {
	return r.hasEvalGateStatus(row, was, evalGateRegressed)
}

func (r *road) hasEvalGateStatus(row index.Row, was past, want evalGateStatus) bool {
	return slices.ContainsFunc(r.pass[row.ID], func(dst string) bool {
		return r.classifyEvalLink(row, dst, was) == want
	})
}

func (r *road) classifyEvalLink(row index.Row, dst string, was past) evalGateStatus {
	target, ok := r.byID[dst]
	if !ok {
		return evalGateOK
	}
	if k, ok := r.p.Kind(target.Kind); !ok || !k.Eval {
		return evalGateOK
	}
	if linkRes := r.passRes[[2]string{row.ID, dst}]; linkRes != "" {
		return r.snapshotEvalStatus(linkRes, target)
	}
	return r.legacyEvalStatus(row, target, was)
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

func (r *road) redundantTag(row index.Row) bool {
	if len(row.Tags) == 0 {
		return false
	}
	own := []string{row.Kind, row.Status, row.Class, row.Priority, row.Effort, row.Result}
	for _, tag := range row.Tags {
		for _, val := range own {
			if val != "" && strings.EqualFold(tag, val) {
				return true
			}
		}
	}
	return false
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
