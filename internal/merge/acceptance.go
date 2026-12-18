package merge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

type mergeContext struct {
	p                       *preset.Preset
	base, ours, theirs, out *store.Model
}

type acceptanceCase struct {
	id               string
	b, o, t, outEval *store.Item
	critEval         *store.Item
	runEval          *store.Item
	runModel         *store.Model
	dualTarget       bool
}

// mergeAcceptanceConflicts catches when one branch changes an eval's criterion
// while the other records a run or accepts an item against the old criterion,
// or when both branches change the criterion differently alongside new runs/acceptances.
func mergeAcceptanceConflicts(base, ours, theirs, out *store.Model) []Conflict {
	mc := mergeContext{p: preset.V1, base: base, ours: ours, theirs: theirs, out: out}
	var conflicts []Conflict
	for _, id := range out.IDs() {
		if c, ok := mc.acceptanceConflict(id); ok {
			conflicts = append(conflicts, c)
		}
	}
	return conflicts
}

type clearPlan struct {
	clearEval    bool
	critMeasured bool
	accepting    []string
}

func (mc mergeContext) acceptanceConflict(id string) (Conflict, bool) {
	ac, ok := mc.classify(id)
	if !ok {
		return Conflict{}, false
	}
	if ac.dualTarget {
		return mc.dualTargetConflict(ac)
	}
	measured := evalRecordedNewRun(ac.b, ac.runEval)
	accepting := mc.newlyAcceptingItems(id, ac.runModel)
	if !measured && len(accepting) == 0 {
		return Conflict{}, false
	}
	critMeasured := evalRecordedNewRun(ac.b, ac.critEval)
	plan := clearPlan{
		clearEval:    !critMeasured,
		critMeasured: critMeasured,
		accepting:    accepting,
	}
	mc.clearSingleAcceptance(ac, plan)
	return mc.buildSingleConflict(ac, plan), true
}

func (mc mergeContext) classify(id string) (acceptanceCase, bool) {
	b, o, t, outEval := mc.base.Items[id], mc.ours.Items[id], mc.theirs.Items[id], mc.out.Items[id]
	if b == nil || o == nil || t == nil || outEval == nil || o.Target == t.Target {
		return acceptanceCase{}, false
	}
	ac := acceptanceCase{id: id, b: b, o: o, t: t, outEval: outEval}
	switch {
	case o.Target != b.Target && t.Target == b.Target:
		ac.critEval, ac.runEval, ac.runModel = o, t, mc.theirs
	case t.Target != b.Target && o.Target == b.Target:
		ac.critEval, ac.runEval, ac.runModel = t, o, mc.ours
	default:
		ac.dualTarget = true
	}
	return ac, true
}

func (mc mergeContext) dualTargetConflict(ac acceptanceCase) (Conflict, bool) {
	oursMeasured := evalRecordedNewRun(ac.b, ac.o)
	theirsMeasured := evalRecordedNewRun(ac.b, ac.t)
	oursAcc := mc.newlyAcceptingItems(ac.id, mc.ours)
	theirsAcc := mc.newlyAcceptingItems(ac.id, mc.theirs)
	if !oursMeasured && !theirsMeasured && len(oursAcc) == 0 && len(theirsAcc) == 0 {
		return Conflict{}, false
	}
	mc.clearEvalResult(ac.outEval)
	mc.clearLinkResults(ac.id, oursAcc)
	mc.clearLinkResults(ac.id, theirsAcc)
	return Conflict{
		ID:     ac.id,
		Field:  "acceptance",
		Base:   describeSide(ac.b, nil),
		Ours:   describeSide(ac.o, oursAcc),
		Theirs: describeSide(ac.t, theirsAcc),
		Note:   mc.dualAcceptanceNote(ac, oursAcc, theirsAcc),
	}, true
}

func evalRecordedNewRun(b, run *store.Item) bool {
	return (run.Value != "" && run.Value != b.Value) ||
		(run.Result != "" && run.Result != b.Result) ||
		(run.Proof != "" && run.Proof != b.Proof)
}

func (mc mergeContext) newlyAcceptingItems(evalID string, runModel *store.Model) []string {
	var ids []string
	link := store.Link{Type: mc.p.PassLink, Target: evalID}
	for _, aID := range mc.out.IDs() {
		outItem, runItem := mc.out.Items[aID], runModel.Items[aID]
		if outItem == nil || runItem == nil || !hasLink(outItem, mc.p.PassLink, evalID) || !hasLink(runItem, mc.p.PassLink, evalID) {
			continue
		}
		if mc.acceptedAgainstOld(mc.base.Items[aID], runItem, link) {
			ids = append(ids, aID)
		}
	}
	return ids
}

func itemAccepted(p *preset.Preset, it *store.Item) bool {
	return it != nil && (it.Status == p.DoneStatus || (p.IsSide(it.Status) && it.From == p.DoneStatus))
}

func (mc mergeContext) acceptedAgainstOld(baseItem, runItem *store.Item, link store.Link) bool {
	runRes := runItem.LinkValue(link, store.ResultKey)
	if runRes != "" && mc.p.Passes(runRes) {
		if baseItem == nil || runRes != baseItem.LinkValue(link, store.ResultKey) {
			return true
		}
	}
	if !itemAccepted(mc.p, runItem) {
		return false
	}
	return !itemAccepted(mc.p, baseItem) || !hasLink(baseItem, link.Type, link.Target)
}

func hasLink(it *store.Item, typ, target string) bool {
	return slices.Contains(it.Links, store.Link{Type: typ, Target: target})
}

func (mc mergeContext) clearEvalResult(outEval *store.Item) {
	outEval.Result = ""
	if outEval.Class == "measure" {
		outEval.Proof = ""
	}
}

func (mc mergeContext) clearLinkResults(evalID string, itemIDs []string) {
	link := store.Link{Type: mc.p.PassLink, Target: evalID}
	for _, itemID := range itemIDs {
		if it := mc.out.Items[itemID]; it != nil {
			it.SetLinkValue(link, store.ResultKey, "")
			it.SetLinkValue(link, store.ReviewKey, "")
		}
	}
}

func (mc mergeContext) clearSingleAcceptance(ac acceptanceCase, plan clearPlan) {
	if plan.critMeasured {
		ac.outEval.Value = ac.critEval.Value
		ac.outEval.Result = ac.critEval.Result
		ac.outEval.Proof = ac.critEval.Proof
	} else if plan.clearEval {
		mc.clearEvalResult(ac.outEval)
	}
	mc.clearLinkResults(ac.id, plan.accepting)
}

func (mc mergeContext) buildSingleConflict(ac acceptanceCase, plan clearPlan) Conflict {
	var oursAcc, theirsAcc []string
	if ac.runModel == mc.ours {
		oursAcc = plan.accepting
	} else {
		theirsAcc = plan.accepting
	}
	return Conflict{
		ID:     ac.id,
		Field:  "acceptance",
		Base:   describeSide(ac.b, nil),
		Ours:   describeSide(ac.o, oursAcc),
		Theirs: describeSide(ac.t, theirsAcc),
		Note:   singleAcceptanceNote(ac, plan),
	}
}

func describeSide(it *store.Item, accepting []string) string {
	var parts []string
	parts = append(parts, fmt.Sprintf("target %s", quote(it.Target)))
	if it.Value != "" || it.Result != "" || it.Proof != "" {
		parts = append(parts, fmt.Sprintf("run %s (%s, proof %s)", quote(it.Value), orNone(it.Result), quote(it.Proof)))
	}
	if len(accepting) > 0 {
		parts = append(parts, "accepted by "+strings.Join(accepting, ", "))
	}
	return strings.Join(parts, "; ")
}

func sideActionSummary(base, side *store.Item, accepting []string) string {
	var actions []string
	if evalRecordedNewRun(base, side) {
		actions = append(actions, fmt.Sprintf("recorded run %s (%s, proof %s)", quote(side.Value), orNone(side.Result), quote(side.Proof)))
	}
	if len(accepting) > 0 {
		actions = append(actions, "accepted "+strings.Join(accepting, ", "))
	}
	return strings.Join(actions, " and ")
}

func singleAcceptanceNote(ac acceptanceCase, plan clearPlan) string {
	parts := []string{
		fmt.Sprintf("%s criterion changed (%s -> %s) while the other side", ac.id, quote(ac.runEval.Target), quote(ac.critEval.Target)),
		sideActionSummary(ac.b, ac.runEval, plan.accepting) + " against the old criterion; " + outcomeSentence(ac.outEval, plan),
	}
	return strings.Join(parts, " ")
}

func (mc mergeContext) dualAcceptanceNote(ac acceptanceCase, oursAcc, theirsAcc []string) string {
	var sideNotes []string
	if s := sideActionSummary(ac.b, ac.o, oursAcc); s != "" {
		sideNotes = append(sideNotes, "ours "+s)
	}
	if s := sideActionSummary(ac.b, ac.t, theirsAcc); s != "" {
		sideNotes = append(sideNotes, "theirs "+s)
	}
	plan := clearPlan{
		clearEval: true,
		accepting: append(slices.Clone(oursAcc), theirsAcc...),
	}
	return fmt.Sprintf(
		"%s criteria changed differently on both sides (base %s, ours %s, theirs %s) while %s; %s",
		ac.id, quote(ac.b.Target), quote(ac.o.Target), quote(ac.t.Target),
		strings.Join(sideNotes, " and "), outcomeSentence(ac.outEval, plan),
	)
}

func outcomeSentence(outEval *store.Item, plan clearPlan) string {
	if !plan.clearEval {
		if len(plan.accepting) > 0 {
			return "the merged eval kept the new criterion's run and new acceptances were cleared until reviewed or run again"
		}
		return "the merged eval kept the new criterion's run until reviewed"
	}
	var cleared []string
	if outEval.Class == "measure" {
		cleared = append(cleared, "result and proof")
	} else {
		cleared = append(cleared, "result")
	}
	if len(plan.accepting) > 0 {
		cleared = append(cleared, "new acceptances")
	}
	if len(cleared) == 2 {
		return cleared[0] + " and " + cleared[1] + " were cleared until reviewed or run again"
	}
	return cleared[0] + " were cleared until reviewed or run again"
}

func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}
