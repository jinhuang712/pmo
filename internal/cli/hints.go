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
	hintProof
	hintCapture
)

const maxBatchHints = 2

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
		c.emitHint(fmt.Sprintf("rephrase for humans without raw IDs; %d unplanned open — run pmo list --unplanned --open", unplanned))
		return
	}
	c.emitHint(`rephrase for humans without raw IDs; spotted a gap? log it with pmo add issue "<title>"`)
}

func (c *call) emitInboxHint() {
	c.emitHint("decide what needs the user now in plain language; clear resolved notes with pmo set <id> note=")
}

func (c *call) emitReadHint(n int) {
	if n > 0 {
		c.emitHint("rephrase results in plain language without dumping raw IDs/numbers")
	}
}

type hintContext struct {
	openCheckpoint bool
	planned        map[string]bool
}

func (c *call) emitStepHint(ch engine.Change, res any, hasOpenCP bool) {
	if h, ok := stepHint(c.p, ch, res, hintContext{openCheckpoint: hasOpenCP}); ok {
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
	case engine.Set:
		return setStepHint(p, c, res)
	}
	return hintEntry{}, false
}

func addStepHint(p *engine.Preset, res any, ctx hintContext) (hintEntry, bool) {
	r, ok := res.(engine.Row)
	if !ok || !ctx.openCheckpoint || ctx.planned[r.ID] {
		return hintEntry{}, false
	}
	if !slices.Contains(p.WorkKinds(), r.Kind) || r.Status == "" || p.IsClosed(r.Status) {
		return hintEntry{}, false
	}
	return hintEntry{
		kind: hintPlan,
		text: fmt.Sprintf("unplanned item — schedule with pmo plan %s --in <checkpoint> when ready", r.ID),
	}, true
}

func setStepHint(p *engine.Preset, sp engine.Set, res any) (hintEntry, bool) {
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
	case p.DoneStatus:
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
			text: `spotted follow-up tech debt or edge cases? capture in one line: pmo add issue "<title>"`,
		}, true
	}
	return hintEntry{}, false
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
