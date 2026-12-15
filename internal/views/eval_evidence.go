package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/history"
	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

func proofBeforeHold(t *history.Times, j int) string {
	proof := t.Moves[j].Proof
	for _, pm := range t.ProofMoves {
		if moveAfter(pm, t.Moves[j]) && moveAfter(t.Moves[j+1], pm) {
			proof = pm.Proof
		}
	}
	return proof
}

func holdProofUnchanged(t *history.Times, j, idx int) bool {
	want := proofBeforeHold(t, j)
	if t.Moves[idx].Proof != want {
		return false
	}
	for k := j + 1; k < idx; k++ {
		if t.Moves[k].Proof != want {
			return false
		}
	}
	for _, pm := range t.ProofMoves {
		if moveAfter(pm, t.Moves[j+1]) && moveAfter(t.Moves[idx], pm) && pm.Proof != want {
			return false
		}
	}
	return true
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
	if !hasGit {
		return c.noGitEvidence(ev, linkRes, now)
	}
	commit := moveCommit(acc)
	if commit == "" {
		return c.unavailableGitEvidence(ev, src.ID, acc, linkRes, now)
	}
	return c.historicalEvidence(ev, src.ID, linkRes, commit, now)
}

func (c *evidenceCache) noGitEvidence(ev EvalEvidence, linkRes string, now evalSnap) EvalEvidence {
	if linkRes != "" {
		ev.Context = "saved"
	} else {
		ev.Result = ""
	}
	ev.Changed = linkRes != "" && c.p.Passes(linkRes) != now.sat
	return ev
}

func (c *evidenceCache) boundaryCommit(srcID string, acc *history.Move) string {
	if acc == nil {
		if t := c.ensureTimes()[srcID]; t != nil {
			return t.CutCommit
		}
		return ""
	}
	if acc.Unresolved {
		return acc.Commit
	}
	return ""
}

func (c *evidenceCache) unavailableGitEvidence(ev EvalEvidence, srcID string, acc *history.Move, linkRes string, now evalSnap) EvalEvidence {
	if boundary := c.boundaryCommit(srcID, acc); boundary != "" {
		mCut := c.storeAt(boundary)
		if srcCut := c.findInModel(mCut, srcID); mCut != nil && srcCut != nil {
			evalCut := c.findInModel(mCut, ev.ID)
			if evalCut == nil || !hasLinkInModel(srcCut, c.p.PassLink, evalCut.ID) {
				ev.Context = "late-link"
				return c.unresolvedEvidence(ev, linkRes, now)
			}
		}
	}
	ev.Result = ""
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
		ev.Result = ""
		return ev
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
	if linkAt == "" && evalAt.Result == "" && !acc.sat {
		ev.Result = ""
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
