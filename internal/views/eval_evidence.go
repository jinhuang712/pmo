package views

import (
	"slices"

	"github.com/jinhuang712/pmo/internal/index"
	"github.com/jinhuang712/pmo/internal/preset"
	"github.com/jinhuang712/pmo/internal/store"
)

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
