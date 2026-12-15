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

func (c *evidenceCache) evalEvidenceFor(src index.Row, linkRes string, eval index.Row) EvalEvidence {
	now := snapOfRow(c.p, eval)
	ev := EvalEvidence{ID: eval.ID, Title: eval.Title, Result: linkRes, Now: now.obs}
	if !isAcceptedRow(c.p, src) {
		return c.unacceptedEvidence(ev, linkRes, now)
	}
	acc, hasGit := c.acceptanceMove(src.ID)
	if !hasGit || acc == nil || acc.Commit == "" {
		if hasGit && acc == nil {
			return c.shallowCutEvidence(ev, src.ID, linkRes, now)
		}
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	return c.historicalEvidence(ev, src.ID, linkRes, acc.Commit, now)
}

func (c *evidenceCache) shallowCutEvidence(ev EvalEvidence, srcID, linkRes string, now evalSnap) EvalEvidence {
	t := c.ensureTimes()[srcID]
	if t == nil || t.CutCommit == "" {
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	mCut := c.storeAt(t.CutCommit)
	srcCut := c.findInModel(mCut, srcID)
	if mCut == nil || srcCut == nil {
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	evalCut := c.findInModel(mCut, ev.ID)
	if evalCut == nil || !hasLinkInModel(srcCut, c.p.PassLink, evalCut.ID) {
		ev.Context = "late-link"
		return c.unresolvedEvidence(ev, linkRes, now)
	}
	linkCut := srcCut.LinkValue(store.Link{Type: c.p.PassLink, Target: evalCut.ID}, store.ResultKey)
	ev.Result = linkCut
	ev.Changed = (linkCut != "" && c.p.Passes(linkCut) != now.sat) || (linkRes != "" && linkRes != linkCut)
	return ev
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
	linkAt := ""
	if srcAt != nil {
		linkAt = srcAt.LinkValue(store.Link{Type: c.p.PassLink, Target: evalAt.ID}, store.ResultKey)
	}
	return c.resolvedEvidence(ev, linkAt, linkRes, now, evalAt)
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

func (c *evidenceCache) resolvedEvidence(ev EvalEvidence, linkAt, linkRes string, now evalSnap, evalAt *store.Item) EvalEvidence {
	acc := snapOfItem(c.p, evalAt)
	if linkAt != "" && c.p.Passes(linkAt) != acc.sat {
		ev.Result = linkAt
		ev.Changed = true
		return ev
	}
	ev.Available = true
	ev.Result = linkAt
	if ev.Result == "" {
		ev.Result = outcomeWord(c.p, acc)
	}
	ev.Accepted = &acc.obs
	ev.Changed = acc.obs != now.obs || acc.sat != now.sat || (linkRes != "" && linkRes != ev.Result)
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
