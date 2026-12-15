package merge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/store"
)

const (
	mustPassLink   = "must-pass"
	verifiedStatus = "verified"
	passedResult   = "met"
	missedResult   = "missed"
)

type acceptanceCase struct {
	id               string
	b, o, t, outEval *store.Item
	critEval         *store.Item
	runEval          *store.Item
	base, runModel   *store.Model
	ours, theirs     *store.Model
	outModel         *store.Model
}

// mergeAcceptanceConflicts catches when one branch changes an eval's criterion
// while the other records a run or accepts an item against the old criterion.
// It clears stale results and newly recorded must-pass acceptances so keeping
// the changed criterion leaves them unsupported until reviewed or run again.
func mergeAcceptanceConflicts(base, ours, theirs, out *store.Model) []Conflict {
	var conflicts []Conflict
	for _, id := range out.IDs() {
		if c, ok := acceptanceConflict(id, base, ours, theirs, out); ok {
			conflicts = append(conflicts, c)
		}
	}
	return conflicts
}

func acceptanceConflict(id string, base, ours, theirs, out *store.Model) (Conflict, bool) {
	ac, ok := classifyAcceptanceCase(id, base, ours, theirs, out)
	if !ok {
		return Conflict{}, false
	}
	measured := evalRunRecorded(ac.b, ac.runEval)
	accepting := newlyAcceptingItems(id, ac.base, ac.runModel, ac.outModel)
	if !measured && len(accepting) == 0 {
		return Conflict{}, false
	}
	clearStaleAcceptance(ac.outEval, ac.outModel, id, accepting)
	return buildAcceptanceConflict(ac, accepting), true
}

func classifyAcceptanceCase(id string, base, ours, theirs, out *store.Model) (acceptanceCase, bool) {
	b, o, t, outEval := base.Items[id], ours.Items[id], theirs.Items[id], out.Items[id]
	if b == nil || o == nil || t == nil || outEval == nil || o.Target == t.Target {
		return acceptanceCase{}, false
	}
	ac := acceptanceCase{id: id, b: b, o: o, t: t, outEval: outEval, base: base, ours: ours, theirs: theirs, outModel: out}
	switch {
	case o.Target != b.Target && t.Target == b.Target:
		ac.critEval, ac.runEval, ac.runModel = o, t, theirs
	case t.Target != b.Target && o.Target == b.Target:
		ac.critEval, ac.runEval, ac.runModel = t, o, ours
	default:
		return acceptanceCase{}, false
	}
	return ac, true
}

func evalRunRecorded(b, run *store.Item) bool {
	changed := run.Value != b.Value || run.Result != b.Result || run.Proof != b.Proof
	hasRun := run.Value != "" || run.Result != "" || run.Proof != ""
	return changed && hasRun
}

func newlyAcceptingItems(evalID string, base, runModel, out *store.Model) []string {
	var ids []string
	link := store.Link{Type: mustPassLink, Target: evalID}
	for _, aID := range out.IDs() {
		outItem, runItem := out.Items[aID], runModel.Items[aID]
		if outItem == nil || runItem == nil || !hasLink(outItem, mustPassLink, evalID) || !hasLink(runItem, mustPassLink, evalID) {
			continue
		}
		if acceptedAgainstOld(base.Items[aID], runItem, link) {
			ids = append(ids, aID)
		}
	}
	return ids
}

func acceptedAgainstOld(baseItem, runItem *store.Item, link store.Link) bool {
	runRes := runItem.LinkValue(link, store.ResultKey)
	if runRes != "" && runRes != missedResult {
		if baseItem == nil || runRes != baseItem.LinkValue(link, store.ResultKey) {
			return true
		}
	}
	if runItem.Status != verifiedStatus {
		return false
	}
	return baseItem == nil || baseItem.Status != verifiedStatus || !hasLink(baseItem, link.Type, link.Target)
}

func hasLink(it *store.Item, typ, target string) bool {
	return slices.Contains(it.Links, store.Link{Type: typ, Target: target})
}

func clearStaleAcceptance(outEval *store.Item, out *store.Model, evalID string, accepting []string) {
	outEval.Result = ""
	link := store.Link{Type: mustPassLink, Target: evalID}
	for _, itemID := range accepting {
		if it := out.Items[itemID]; it != nil {
			it.SetLinkValue(link, store.ResultKey, "")
		}
	}
}

func buildAcceptanceConflict(ac acceptanceCase, accepting []string) Conflict {
	var oursAcc, theirsAcc []string
	if ac.runModel == ac.ours {
		oursAcc = accepting
	} else {
		theirsAcc = accepting
	}
	return Conflict{
		ID:     ac.id,
		Field:  "acceptance",
		Base:   describeSide(ac.b, nil),
		Ours:   describeSide(ac.o, oursAcc),
		Theirs: describeSide(ac.t, theirsAcc),
		Note:   acceptanceNote(ac, accepting),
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

func acceptanceNote(ac acceptanceCase, accepting []string) string {
	parts := []string{
		fmt.Sprintf("%s criterion changed (%s -> %s) while the other side", ac.id, quote(ac.b.Target), quote(ac.critEval.Target)),
	}
	var actions []string
	if evalRunRecorded(ac.b, ac.runEval) {
		actions = append(actions, fmt.Sprintf("recorded run %s (%s, proof %s)", quote(ac.runEval.Value), orNone(ac.runEval.Result), quote(ac.runEval.Proof)))
	}
	if len(accepting) > 0 {
		actions = append(actions, "accepted "+strings.Join(accepting, ", "))
	}
	parts = append(parts, strings.Join(actions, " and ")+" against the old criterion; result and new acceptances were cleared until reviewed or run again")
	return strings.Join(parts, " ")
}

func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}
