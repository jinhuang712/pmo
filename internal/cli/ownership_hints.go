package cli

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jinhuang712/pmo/internal/engine"
)

// Use the final state of the run, so one batch hint accounts for all affected
// work. Keep the full lists available through the ordinary reads.
func ownershipHints(applied engine.Applied) []hintEntry {
	var out []hintEntry
	if ids := slices.Sorted(maps.Keys(applied.Multiple)); len(ids) > 0 {
		id := ids[0]
		text := fmt.Sprintf("multiple checkpoints deliver %s (%s) — choose one with pmo plan %s --in <checkpoint>", id, strings.Join(applied.Multiple[id], ", "), id)
		if len(ids) > 1 {
			text += fmt.Sprintf("; %d items affected, run pmo check for all assignments", len(ids))
		}
		out = append(out, hintEntry{kind: hintConflict, text: text})
	}
	if len(applied.Questions) > 0 {
		text := questionHint(applied.Questions)
		if applied.HasOpenCheckpoint {
			text += fmt.Sprintf("; if the answer is work of its own: pmo plan %s --in <checkpoint>", oneOf(applied.Questions))
		}
		out = append(out, hintEntry{kind: hintWait, text: text})
	}
	if applied.HasOpenCheckpoint && len(applied.Unplanned) > 0 {
		out = append(out, hintEntry{kind: hintPlan, text: unplannedHint(applied.Unplanned)})
	}
	if ids := applied.AwayOnly; len(ids) > 0 {
		text := fmt.Sprintf("%s (%s) now assigned to only archived or dropped checkpoints — review with pmo check --reminders",
			plural(len(ids), "open item", "open items"), briefIDs(ids))
		out = append(out, hintEntry{kind: hintAwayOnly, text: text})
	}
	return out
}

func unplannedHint(items map[string]string) string {
	ids := slices.Sorted(maps.Keys(items))
	if len(ids) == 1 {
		id := ids[0]
		if under := items[id]; under != "" {
			return fmt.Sprintf("unplanned item — it sits under %s, which delivers only what it links; schedule it there with pmo plan %s --in %s", under, id, under)
		}
		return fmt.Sprintf("unplanned item — schedule with pmo plan %s --in <checkpoint> when ready", id)
	}
	return fmt.Sprintf("%d unplanned items (%s) — list all with pmo list --open --schedulable true --owner :none and schedule with pmo plan <id> --in <checkpoint>", len(ids), briefIDs(ids))
}

// questionHint says how a question that no open work waits for comes to stand where the summary names it.
func questionHint(ids []string) string {
	subject := "this question holds"
	if len(ids) > 1 {
		subject = fmt.Sprintf("%d questions (%s) hold", len(ids), briefIDs(ids))
	}
	return fmt.Sprintf("%s nothing up yet — name the work that waits for the answer with pmo link %s blocks <item>, and the summary shows both", subject, oneOf(ids))
}

// oneOf is how a command names one question: by its ID, or by a placeholder when there are several.
func oneOf(ids []string) string {
	if len(ids) == 1 {
		return ids[0]
	}
	return "<question>"
}

func briefIDs(ids []string) string {
	const shown = 5
	names := strings.Join(ids[:min(shown, len(ids))], ", ")
	if len(ids) > shown {
		names += ", …"
	}
	return names
}
