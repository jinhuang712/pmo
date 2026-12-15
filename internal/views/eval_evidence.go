package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func holdProofBefore(p *preset.Preset, t *history.Times, idx int) string {
	proof := t.Moves[idx-1].Proof
	for _, pm := range t.ProofMoves {
		if p.IsSide(pm.Status) && moveAfter(pm, t.Moves[idx-1]) && moveAfter(t.Moves[idx], pm) {
			proof = pm.Proof
		}
	}
	return proof
}

func moveAfter(a, b history.Move) bool {
	if a.Step > 0 || b.Step > 0 {
		return a.Step > b.Step
	}
	return a.At > b.At
}

func latestDoneProofMove(p *preset.Preset, t *history.Times, since history.Move, acceptProof func(history.Move) bool) (history.Move, bool) {
	if acceptProof == nil {
		return history.Move{}, false
	}
	hasSince := since.Step != 0 || since.At != 0
	for _, pm := range slices.Backward(t.ProofMoves) {
		if pm.Status == p.DoneStatus && (!hasSince || moveAfter(pm, since)) && acceptProof(pm) {
			return pm, true
		}
	}
	return history.Move{}, false
}

func (c *evidenceCache) preloadProofCommits(t *history.Times) {
	if t == nil || len(t.ProofMoves) == 0 {
		return
	}
	var commits []string
	for _, pm := range t.ProofMoves {
		if pm.Status == c.p.DoneStatus {
			commits = append(commits, pm.PrevCommit, pm.Commit)
		}
	}
	c.loadCommits(commits)
}

func (c *evidenceCache) isReacceptanceProofMove(id string, pm history.Move) bool {
	if pm.PrevCommit == "" {
		return false
	}
	mPrev := c.storeAt(pm.PrevCommit)
	srcPrev := c.findInModel(mPrev, id)
	if mPrev == nil || srcPrev == nil {
		return false
	}
	if pm.Commit == "" {
		return c.workingTreeReaccepted(id, mPrev, srcPrev)
	}
	mCur := c.storeAt(pm.Commit)
	srcCur := c.findInModel(mCur, id)
	if mCur == nil || srcCur == nil {
		return false
	}
	return c.modelReaccepted(mPrev, srcPrev, mCur, srcCur)
}

type evalTarget struct {
	dst     string
	res     string
	cur     evalSnap
	hasEval bool
}

func (c *evidenceCache) checkReacceptTarget(srcPrev, evPrev *store.Item, tgt evalTarget) (ok, changed bool) {
	passingLink := tgt.res != "" && c.p.Passes(tgt.res)
	linkChanged := passingLink && tgt.res != prevLinkResult(srcPrev, c.p.PassLink, tgt.dst, evPrev)
	if !tgt.hasEval {
		return passingLink, linkChanged
	}
	if !tgt.cur.sat || (tgt.res != "" && !passingLink) {
		return false, false
	}
	return true, linkChanged || evalMeasurementChanged(evPrev, tgt.cur.obs)
}

func evalMeasurementChanged(evPrev *store.Item, obs EvalObs) bool {
	if evPrev == nil {
		return true
	}
	return evPrev.Target == obs.Target && (evPrev.Value != obs.Value || evPrev.Result != obs.Result)
}

func (c *evidenceCache) modelReaccepted(mPrev *store.Model, srcPrev *store.Item, mCur *store.Model, srcCur *store.Item) bool {
	changed := false
	for _, l := range srcCur.Links {
		if l.Type != c.p.PassLink {
			continue
		}
		tgt := evalTarget{dst: l.Target, res: srcCur.LinkValue(l, store.ResultKey)}
		if evCur := c.findInModel(mCur, l.Target); evCur != nil && isEvalKind(c.p, evCur.Kind) {
			tgt.cur, tgt.hasEval = snapOfItem(c.p, evCur), true
		}
		ok, diff := c.checkReacceptTarget(srcPrev, c.findInModel(mPrev, l.Target), tgt)
		if !ok {
			return false
		}
		if diff {
			changed = true
		}
	}
	return changed
}

func (c *evidenceCache) workingTreeReaccepted(id string, mPrev *store.Model, srcPrev *store.Item) bool {
	if c.r == nil {
		return false
	}
	changed := false
	for _, dst := range c.r.pass[id] {
		tgt := evalTarget{dst: dst, res: c.r.passRes[[2]string{id, dst}]}
		if row, ok := c.r.byID[dst]; ok && isEvalKind(c.p, row.Kind) {
			tgt.cur, tgt.hasEval = snapOfRow(c.p, row), true
		}
		ok, diff := c.checkReacceptTarget(srcPrev, c.findInModel(mPrev, dst), tgt)
		if !ok {
			return false
		}
		if diff {
			changed = true
		}
	}
	return changed
}

func prevLinkResult(srcPrev *store.Item, linkType, dstID string, evPrev *store.Item) string {
	if res := srcPrev.LinkValue(store.Link{Type: linkType, Target: dstID}, store.ResultKey); res != "" {
		return res
	}
	if evPrev != nil && evPrev.ID != dstID {
		return srcPrev.LinkValue(store.Link{Type: linkType, Target: evPrev.ID}, store.ResultKey)
	}
	return ""
}

func (c *evidenceCache) evalEvidenceFor(src index.Row, linkRes string, eval index.Row) EvalEvidence {
	now := snapOfRow(c.p, eval)
	ev := EvalEvidence{ID: eval.ID, Title: eval.Title, Result: linkRes, Now: now.obs}
	if !isAcceptedRow(c.p, src) {
		return c.unacceptedEvidence(ev, linkRes, now)
	}
	acc, hasGit := c.acceptanceMove(src.ID)
	if !hasGit || acc == nil {
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	if acc.Commit == "" {
		ev.Available = linkRes == "" || c.p.Passes(linkRes) == now.sat
		ev.Changed = !ev.Available
		return ev
	}
	return c.historicalEvidence(ev, src.ID, linkRes, acc.Commit, now)
}

func (c *evidenceCache) unacceptedEvidence(ev EvalEvidence, linkRes string, now evalSnap) EvalEvidence {
	ev.Available = linkRes == "" || c.p.Passes(linkRes) == now.sat
	ev.Changed = !ev.Available
	if !ev.Available {
		ev.Context = "open"
	}
	return ev
}

func (c *evidenceCache) historicalEvidence(ev EvalEvidence, srcID, linkRes, commit string, now evalSnap) EvalEvidence {
	mAt := c.storeAt(commit)
	srcAt := c.findInModel(mAt, srcID)
	evalAt := c.findInModel(mAt, ev.ID)
	if mAt != nil && srcAt != nil && (evalAt == nil || !hasLinkInModel(srcAt, c.p.PassLink, evalAt.ID)) {
		ev.Context = "late-link"
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	if evalAt == nil {
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	return c.resolvedEvidence(ev, linkRes, now, evalAt)
}

func hasLinkInModel(src *store.Item, linkType, dstID string) bool {
	return slices.Contains(src.Links, store.Link{Type: linkType, Target: dstID})
}

func (c *evidenceCache) unresolvedEvidence(ev EvalEvidence, linkRes string, now evalSnap) EvalEvidence {
	if linkRes != "" && c.p.Passes(linkRes) != now.sat {
		ev.Changed = true
	}
	return ev
}

func (c *evidenceCache) resolvedEvidence(ev EvalEvidence, linkRes string, now evalSnap, evalAt *store.Item) EvalEvidence {
	acc := snapOfItem(c.p, evalAt)
	if linkRes != "" && c.p.Passes(linkRes) != acc.sat {
		ev.Changed = true
		return ev
	}
	ev.Available = true
	ev.Result = linkRes
	if ev.Result == "" {
		ev.Result = outcomeWord(c.p, acc)
	}
	ev.Accepted = &acc.obs
	ev.Changed = acc.obs != now.obs || acc.sat != now.sat
	return ev
}

func snapOfRow(p *preset.Preset, r index.Row) evalSnap {
	return evalSnap{
		obs: EvalObs{Target: r.Target, Value: r.Value, Result: r.Result, Proof: r.Proof},
		sat: EvalSatisfied(p, r),
	}
}

func snapOfItem(p *preset.Preset, it *store.Item) evalSnap {
	return evalSnap{
		obs: EvalObs{Target: it.Target, Value: it.Value, Result: it.Result, Proof: it.Proof},
		sat: p.EvalSatisfied(it.Class, it.Value, it.Result, it.Proof),
	}
}

func outcomeWord(p *preset.Preset, s evalSnap) string {
	if s.sat && len(p.Results) > 0 {
		return p.Results[0]
	}
	if !s.sat && len(p.Results) > 1 {
		return p.Results[1]
	}
	return ""
}
