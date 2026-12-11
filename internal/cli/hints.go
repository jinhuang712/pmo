package cli

import (
	"fmt"
	"slices"

	"github.com/jinhuang712/pmo/internal/engine"
)

type hintKind int

const (
	hintPlan hintKind = iota
	hintVerify
	hintEvalGate
	hintHaltNote
	hintReopen
	hintProof
	hintCapture
	hintDecision
)

const (
	maxBatchHints  = 2
	humanVoiceHint = `talk to the user in plain language — never expose internal IDs, numbers, CLI commands or project.pmo (just say "pmo")`
)

type hintEntry struct {
	kind hintKind
	text string
}

func (c *call) emitHint(msg string) {
	if c.quiet || c.inBatch || msg == "" {
		return
	}
	_, _ = fmt.Fprintf(c.env.Stderr, "pmo: hint: %s\n", msg)
}

func (c *call) emitSummaryHint(s *engine.Summary) {
	unplanned := 0
	for _, sc := range s.Scopes {
		unplanned += sc.Unplanned
	}
	if unplanned > 0 {
		c.emitHint(fmt.Sprintf("%s; %d unplanned open — run pmo list --unplanned --open", humanVoiceHint, unplanned))
		return
	}
	c.emitHint(humanVoiceHint + `; spotted a gap? log it with pmo add issue "<title>"`)
}

func (c *call) emitInboxHint() {
	c.emitHint(humanVoiceHint + "; clear resolved notes with pmo set <id> note=")
}

func (c *call) emitReadHint(n int) {
	if n > 0 {
		c.emitHint(humanVoiceHint)
	}
}

type hintContext struct {
	openCheckpoint bool
	planned        map[string]bool
	unmetEvals     map[string]int
	reopened       map[string]bool
}

func (c *call) emitStepHint(ch engine.Change, res any, applied engine.Applied) {
	ctx := hintContext{
		openCheckpoint: applied.HasOpenCheckpoint,
		unmetEvals:     applied.UnmetEvals,
		reopened:       applied.Reopened,
	}
	if h, ok := stepHint(c.p, ch, res, ctx); ok {
		c.emitHint(h.text)
	}
}

func (c *call) emitBatchHints(steps []*step, applied engine.Applied) {
	if c.quiet {
		return
	}
	ctx := hintContext{
		openCheckpoint: applied.HasOpenCheckpoint,
		planned:        plannedIDsInBatch(steps, applied.Results),
		unmetEvals:     applied.UnmetEvals,
		reopened:       applied.Reopened,
	}
	var entries []hintEntry
	for i, st := range steps {
		if i >= len(applied.Results) {
			break
		}
		if h, ok := stepHint(c.p, st.change, applied.Results[i], ctx); ok {
			entries = append(entries, h)
		}
	}
	seen := map[hintKind]bool{}
	emitted := 0
	for _, h := range entries {
		if seen[h.kind] {
			continue
		}
		seen[h.kind] = true
		c.emitHint(h.text)
		emitted++
		if emitted >= maxBatchHints {
			break
		}
	}
}

func plannedIDsInBatch(steps []*step, results []any) map[string]bool {
	out := map[string]bool{}
	n := min(len(steps), len(results))
	for i := range n {
		if _, isPlan := steps[i].change.(engine.Plan); !isPlan {
			continue
		}
		p, ok := results[i].(engine.Planned)
		if !ok {
			continue
		}
		for _, r := range p.Rows {
			out[r.ID] = true
		}
	}
	return out
}

func stepHint(p *engine.Preset, ch engine.Change, res any, ctx hintContext) (hintEntry, bool) {
	switch c := ch.(type) {
	case engine.Add:
		return addStepHint(p, res, ctx)
	case engine.Edit:
		return editStepHint(p, res)
	case engine.Set:
		return setStepHint(p, c, res, ctx)
	}
	return hintEntry{}, false
}

func addStepHint(p *engine.Preset, res any, ctx hintContext) (hintEntry, bool) {
	r, ok := res.(engine.Row)
	if !ok {
		return hintEntry{}, false
	}
	if k, ok := p.Kind(r.Kind); ok && k.Rule {
		return hintEntry{
			kind: hintDecision,
			text: fmt.Sprintf(`new rule added — if this came from a trade-off, log rejected options with pmo add decision "<title>" and link shapes %s`, r.ID),
		}, true
	}
	if !slices.Contains(p.WorkKinds(), r.Kind) {
		return hintEntry{}, false
	}
	if r.Status == p.DoneStatus {
		return addDoneHint(r)
	}
	if !ctx.openCheckpoint || ctx.planned[r.ID] || r.Status == "" || p.IsClosed(r.Status) {
		return hintEntry{}, false
	}
	return hintEntry{
		kind: hintPlan,
		text: fmt.Sprintf(`unplanned item — schedule with pmo plan %s --in <checkpoint> when ready; tell the user in plain language (just say "pmo")`, r.ID),
	}, true
}

func addDoneHint(r engine.Row) (hintEntry, bool) {
	if r.Proof == "" {
		return hintEntry{
			kind: hintProof,
			text: fmt.Sprintf(`attach proof with pmo set %s proof="<test/run>" so verification stays auditable`, r.ID),
		}, true
	}
	return hintEntry{
		kind: hintCapture,
		text: `work logged as verified — if a trade-off was made, record rejected options with pmo add decision "<title>"`,
	}, true
}

func editStepHint(p *engine.Preset, res any) (hintEntry, bool) {
	ed, ok := res.(engine.Edited)
	if !ok {
		return hintEntry{}, false
	}
	k, ok := p.Kind(ed.Kind)
	if !ok || (!k.Rule && !k.IsDocNode()) {
		return hintEntry{}, false
	}
	return hintEntry{
		kind: hintDecision,
		text: `rule/doc updated — if this came from a trade-off or ad-hoc refactor, log rejected options (pmo add decision) and code work (pmo add issue)`,
	}, true
}

func setStepHint(p *engine.Preset, sp engine.Set, res any, ctx hintContext) (hintEntry, bool) {
	r, ok := res.(engine.Row)
	if !ok {
		return hintEntry{}, false
	}
	status, changed := setFieldStatus(sp.Fields)
	if !changed {
		return hintEntry{}, false
	}
	switch status {
	case "claimed":
		return hintEntry{
			kind: hintVerify,
			text: fmt.Sprintf(`claimed work needs verification — run pmo set %s status=verified proof="<test/run>"; side findings? pmo add issue "<title>"`, r.ID),
		}, true
	case "halted":
		if r.Note == "" {
			return hintEntry{
				kind: hintHaltNote,
				text: fmt.Sprintf(`halted item has no note — record the blocker or trade-off for your next session with pmo set %s note="..."`, r.ID),
			}, true
		}
	case p.DoneStatus:
		if n := ctx.unmetEvals[r.ID]; n > 0 {
			return hintEntry{
				kind: hintEvalGate,
				text: fmt.Sprintf(`%d must-pass eval(s) linked to %s are not yet met — review them with pmo show %s before closing`, n, r.ID, r.ID),
			}, true
		}
		return verifiedSetHint(p, r)
	default:
		if ctx.reopened[r.ID] {
			return hintEntry{
				kind: hintReopen,
				text: `reopened verified item (old proof cleared) — re-verify and check linked evals when done`,
			}, true
		}
	}
	return hintEntry{}, false
}

func verifiedSetHint(p *engine.Preset, r engine.Row) (hintEntry, bool) {
	if !slices.Contains(p.BoardKinds(), r.Kind) {
		return hintEntry{}, false
	}
	if r.Proof == "" {
		return hintEntry{
			kind: hintProof,
			text: fmt.Sprintf(`attach proof with pmo set %s proof="<test/run>" so verification stays auditable`, r.ID),
		}, true
	}
	return hintEntry{
		kind: hintCapture,
		text: `spotted follow-ups or trade-offs? capture with pmo add issue "<title>" or pmo add decision "<title>"`,
	}, true
}

func setFieldStatus(fields []engine.Field) (string, bool) {
	val, changed := "", false
	for _, f := range fields {
		if f.Name == "status" {
			val, changed = f.Value, true
		}
	}
	return val, changed
}
