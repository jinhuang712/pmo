package cli

import (
	"fmt"
	"slices"

	"github.com/jinhuang712/pmo/internal/engine"
)

// recordWait is how a wait for a person comes to stand where the summary names it: a question of its own that blocks
// the work. The ID is chosen, so that both commands go in one call.
const recordWait = `pmo add issue "<what they must do>" --class discussion --id <new> && pmo link <new> blocks %s`

// waitsForPerson says what counts as a wait for a person.
const waitsForPerson = "waits for a person (a choice, a look, a run on a machine you cannot reach): "

// claimedStepHint says what closing needs. A proof that only a person can give is a wait, and while nothing blocks
// the item the summary does not name it.
func claimedStepHint(r engine.Row, ctx hintContext) hintEntry {
	if h, ok := gateHint(r.ID, ctx, gateClaiming); ok {
		return h
	}
	text := fmt.Sprintf(`claimed work needs verification — run pmo set %s status=verified proof="<test/run>"`, r.ID)
	if ctx.unheld[r.ID] {
		text += "; if only a person can prove it (a look, a run on a machine you cannot reach): " + fmt.Sprintf(recordWait, r.ID)
	} else {
		text += `; side findings? pmo add bug|issue|feature "<title>"`
	}
	return hintEntry{kind: hintVerify, text: text}
}

// waitHint says, of work that was given a note while nothing blocks it, how a wait told there is recorded.
func waitHint(r engine.Row, ctx hintContext) (hintEntry, bool) {
	if !ctx.unheld[r.ID] {
		return hintEntry{}, false
	}
	return hintEntry{
		kind: hintWait,
		text: fmt.Sprintf("a note holds nothing up and the summary does not show it — if %s "+waitsForPerson+recordWait, r.ID, r.ID),
	}, true
}

// emitNoteHint is the hint of a list that keeps items by their note: a note is a scratchpad, so one that is settled
// goes, and a wait told in one belongs where it holds the work up.
func (c *call) emitNoteHint(rows []engine.Row) {
	text := "clear resolved notes with pmo set <id> note="
	if slices.ContainsFunc(rows, func(r engine.Row) bool { return engine.CanWait(c.p, r) }) {
		text += "; for one that tells of a wait for a person: " + fmt.Sprintf(recordWait, "<id>")
	}
	c.emitHint(text)
}
