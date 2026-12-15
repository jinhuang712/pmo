package cli

import (
	"fmt"
	"slices"
	"strings"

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
	hintScreen
	hintLinkFormat
	hintReference
)

const (
	maxBatchHints  = 2
	humanVoiceHint = `talk to the user in plain language — never expose internal IDs, numbers, CLI commands or project.pmo (just say "pmo")`
)

type hintEntry struct {
	kind hintKind
	text string
}

// emitHint keeps a hint of the command, which flushHints says when the command ends. A line of a batch keeps none,
// since the batch gathers the hints of its lines. Nothing turns hints off: --quiet and PMO_QUIET are accepted and
// silence nothing, since a hint is the reminder that lasts when a skill is forgotten.
func (c *call) emitHint(msg string) {
	if c.inBatch || msg == "" {
		return
	}
	c.hints = append(c.hints, msg)
}

// flushHints says the hints of the command on stderr. When the output showed an ID or a number of an item, which an
// agent could pass on to a person, the first line starts with the hint to talk to people in plain language.
func (c *call) flushHints() {
	hints := c.hints
	c.hints = nil
	if c.flushed {
		return
	}
	c.flushed = true
	if c.refs.Shown() {
		if len(hints) == 0 {
			hints = []string{humanVoiceHint}
		} else {
			hints = append([]string{humanVoiceHint + "; " + hints[0]}, hints[1:]...)
		}
	}
	for _, h := range hints {
		_, _ = fmt.Fprintf(c.env.Stderr, "pmo: hint: %s\n", h)
	}
}

func (c *call) emitSummaryHint(s *engine.Summary) {
	// the first line counts the whole project, or the one module that --in names
	if len(s.Scopes) > 0 && s.Scopes[0].Unplanned > 0 {
		sc := s.Scopes[0]
		c.emitHint(fmt.Sprintf("%d unplanned open — run %s", sc.Unplanned, sc.UnplannedCommand(c.refs)))
		return
	}
	c.emitHint(`spotted a gap? log it with pmo add bug|issue|feature "<title>"; pmo help terms tells them apart`)
}

// emitNoteHint is the hint of a list that keeps items by their note: a note is a scratchpad, and one that is settled goes.
func (c *call) emitNoteHint() {
	c.emitHint("clear resolved notes with pmo set <id> note=")
}

type hintContext struct {
	openCheckpoint bool
	planned        map[string]bool
	unmetEvals     map[string]int
	unmetTasksets  map[string][]string
	readyCP        string
	readyGates     []string
	reopened       map[string]string
	// upgrade says that the store's format holds no result on a link, and resultNeedsUpgrade names, for an item as
	// the run named it, the tasksets the run made it pass whose result cannot be recorded until then.
	upgrade            bool
	resultNeedsUpgrade map[string][]string
	// unplanned are the added items that no checkpoint delivers, directly or through an item above them, each with the
	// checkpoint it sits under, if any.
	unplanned map[string]string
	// references are the links that the run made that ask for an item to be done that is never done.
	references []engine.Reference
}

// contextOf is what the hints of a run read from what it did.
func contextOf(applied engine.Applied) hintContext {
	return hintContext{
		openCheckpoint:     applied.HasOpenCheckpoint,
		unmetEvals:         applied.UnmetEvals,
		unmetTasksets:      applied.UnmetTasksets,
		readyCP:            applied.ReadyCheckpoint,
		readyGates:         applied.ReadyCheckpointGates,
		reopened:           applied.Reopened,
		upgrade:            applied.Format > 0 && applied.Format < engine.FormatVersion,
		resultNeedsUpgrade: applied.ResultNeedsUpgrade,
		unplanned:          applied.Unplanned,
		references:         applied.References,
	}
}

func (c *call) emitStepHint(ch engine.Change, res any, applied engine.Applied) {
	ctx := contextOf(applied)
	if h, ok := stepHint(c.p, ch, res, ctx); ok {
		c.emitHint(h.text)
	}
}

func (c *call) emitBatchHints(steps []*step, applied engine.Applied) {
	ctx := contextOf(applied)
	ctx.planned = plannedIDsInBatch(steps, applied.Results)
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
	case engine.Link:
		if h, ok := linkStepHint(c, ctx); ok {
			return h, true
		}
		if l, ok := res.(engine.Linked); ok {
			return referenceHint(ctx, l.From, l.Type, l.To)
		}
	case engine.Plan:
		return planStepHint(p, res, ctx)
	}
	return hintEntry{}, false
}

// planStepHint says, of work that a plan put in a checkpoint, when an item of it is never done.
func planStepHint(p *engine.Preset, res any, ctx hintContext) (hintEntry, bool) {
	pl, ok := res.(engine.Planned)
	if !ok {
		return hintEntry{}, false
	}
	for _, r := range pl.Rows {
		if h, ok := referenceHint(ctx, pl.Checkpoint, p.DeliveryLink, r.ID); ok {
			return h, true
		}
	}
	return hintEntry{}, false
}

// referenceHint says, of a link that a step made and that asks for an item to be done that is never done, that the
// link holds nothing back, and how to ask for the work that leads to that item instead.
func referenceHint(ctx hintContext, from, typ, to string) (hintEntry, bool) {
	for _, ref := range ctx.references {
		if ref.From == from && ref.Type == typ && ref.To == to {
			return hintEntry{kind: hintReference, text: fmt.Sprintf("%s is never done, so %s %s %s holds nothing back and nothing waits for it: "+
				"plan the work that leads to it, such as an issue of class discussion for a decision, and ask for an eval or a taskset with must-pass", ref.Never, from, typ, to)}, true
		}
	}
	return hintEntry{}, false
}

// linkStepHint says, when a must-pass link to a taskset is made in a store whose format holds no result on a link,
// that the result of the taskset can be recorded only after an upgrade, and what the upgrade asks of every clone.
func linkStepHint(l engine.Link, ctx hintContext) (hintEntry, bool) {
	ts := ctx.resultNeedsUpgrade[l.From]
	if len(ts) == 0 {
		return hintEntry{}, false
	}
	return hintEntry{
		kind: hintLinkFormat,
		text: fmt.Sprintf("the result of taskset %s is recorded on this link, and the format of this store holds none: %s", ts[0], upgradeStep),
	}, true
}

// upgradeStep says how a store comes to hold a result on a link, and what that asks of every clone of the project.
const upgradeStep = "pmo upgrade first, after which every clone needs a pmo that reads format 2, packed"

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
	if r.Kind == "screen" {
		return hintEntry{kind: hintScreen, text: "attach visuals with --role prototype|built|exploration, link draws/leads-to/used-in, and log rejected options as decisions"}, true
	}
	if !slices.Contains(p.WorkKinds(), r.Kind) {
		return hintEntry{}, false
	}
	if r.Status == p.DoneStatus {
		return addDoneHint(r)
	}
	return addPlanHint(p, r, ctx)
}

func addPlanHint(p *engine.Preset, r engine.Row, ctx hintContext) (hintEntry, bool) {
	if r.Kind == "story" && !p.IsClosed(r.Status) {
		text := "link what the story covers with covers"
		if !ctx.planned[r.ID] {
			text += fmt.Sprintf("; schedule with pmo plan %s --in <checkpoint> when ready", r.ID)
		}
		return hintEntry{kind: hintPlan, text: text}, true
	}
	under, unplanned := ctx.unplanned[r.ID]
	if !ctx.openCheckpoint || !unplanned || r.Status == "" || p.IsClosed(r.Status) {
		return hintEntry{}, false
	}
	text := fmt.Sprintf(`unplanned item — schedule with pmo plan %s --in <checkpoint> when ready`, r.ID)
	if under != "" {
		text = fmt.Sprintf(`unplanned item — it sits under %s, which delivers only what it links; schedule it there with pmo plan %s --in %s`, under, r.ID, under)
	}
	return hintEntry{kind: hintPlan, text: text}, true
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
		text: `rule/doc updated — if this came from a trade-off or ad-hoc refactor, log rejected options (pmo add decision) and the work it leaves (pmo add bug|issue|task)`,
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
		return claimedStepHint(r, ctx), true
	case "halted":
		return haltedStepHint(r)
	case p.DoneStatus:
		return verifiedStepHint(p, r, ctx)
	default:
		return reopenStepHint(r, sp, ctx)
	}
}

func claimedStepHint(r engine.Row, ctx hintContext) hintEntry {
	if h, ok := gateHint(r.ID, ctx, gateClaiming); ok {
		return h
	}
	return hintEntry{
		kind: hintVerify,
		text: fmt.Sprintf(`claimed work needs verification — run pmo set %s status=verified proof="<test/run>"; side findings? pmo add bug|issue|feature "<title>"`, r.ID),
	}
}

func haltedStepHint(r engine.Row) (hintEntry, bool) {
	if r.Note != "" {
		return hintEntry{}, false
	}
	return hintEntry{
		kind: hintHaltNote,
		text: fmt.Sprintf(`halted item has no note — record the blocker or trade-off for your next session with pmo set %s note="..."`, r.ID),
	}, true
}

func verifiedStepHint(p *engine.Preset, r engine.Row, ctx hintContext) (hintEntry, bool) {
	if h, ok := gateHint(r.ID, ctx, gateClosing); ok {
		return h, true
	}
	if ctx.readyCP != "" && len(ctx.readyGates) > 0 {
		return hintEntry{
			kind: hintEvalGate,
			text: fmt.Sprintf(`all delivered work in %s is verified — run required gate(s) before closing: %s`, ctx.readyCP, strings.Join(ctx.readyGates, ", ")),
		}, true
	}
	return verifiedSetHint(p, r)
}

// reopenStepHint asks for the reason when claimed or verified work is sent back and the same command gives none, so
// that the next session finds why the attempt failed. It never refuses the change.
func reopenStepHint(r engine.Row, sp engine.Set, ctx hintContext) (hintEntry, bool) {
	from, ok := ctx.reopened[r.ID]
	if !ok {
		return hintEntry{}, false
	}
	cleared, then := "", "re-claim and verify with proof when done"
	if from != "claimed" {
		cleared, then = " (old proof cleared)", "re-verify and check linked evals when done"
	}
	text := fmt.Sprintf("reopened %s item%s — %s", from, cleared, then)
	if !givesNote(sp.Fields) {
		text = fmt.Sprintf(`reopened %s item%s — say why it went back with pmo set %s note="<why>"; %s`, from, cleared, r.ID, then)
	}
	return hintEntry{kind: hintReopen, text: text}, true
}

func givesNote(fields []engine.Field) bool {
	return slices.ContainsFunc(fields, func(f engine.Field) bool { return f.Name == "note" && f.Value != "" })
}

type gatePhase int

const (
	gateClaiming gatePhase = iota
	gateClosing
)

func gateHint(id string, ctx hintContext, phase gatePhase) (hintEntry, bool) {
	ts := ctx.unmetTasksets[id]
	evals := ctx.unmetEvals[id]
	if len(ts) > 0 {
		return tasksetGateHint(id, ts, evals, phase, ctx), true
	}
	if evals > 0 {
		return evalGateHint(id, evals, phase), true
	}
	return hintEntry{}, false
}

func tasksetGateHint(id string, ts []string, evals int, phase gatePhase, ctx hintContext) hintEntry {
	extra := ""
	if evals > 0 {
		extra = fmt.Sprintf(" (+ %d unmet eval(s))", evals)
	}
	verb := "record"
	if phase == gateClaiming {
		verb = "mark"
	}
	record := fmt.Sprintf("pmo link %s must-pass %s result=met", id, ts[0])
	if ctx.upgrade {
		return hintEntry{
			kind: hintEvalGate,
			text: fmt.Sprintf(`required taskset(s) not yet passed for %s%s: %s — run it; the format of this store holds no result on a link, so %s; then %s with %s`, id, extra, strings.Join(ts, ", "), upgradeStep, verb, record),
		}
	}
	return hintEntry{
		kind: hintEvalGate,
		text: fmt.Sprintf(`required taskset(s) not yet passed for %s%s: %s — run and %s with %s`, id, extra, strings.Join(ts, ", "), verb, record),
	}
}

func evalGateHint(id string, evals int, phase gatePhase) hintEntry {
	action := fmt.Sprintf("review them with pmo show %s before closing", id)
	if phase == gateClaiming {
		action = fmt.Sprintf("review with pmo show %s before verifying", id)
	}
	return hintEntry{
		kind: hintEvalGate,
		text: fmt.Sprintf(`%d must-pass eval(s) linked to %s are not yet met — %s`, evals, id, action),
	}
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
		text: `spotted follow-ups or trade-offs? capture with pmo add bug|issue|feature "<title>" or pmo add decision "<title>"`,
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
