package views

import (
	"fmt"
	"strings"

	"github.com/jinhuang712/pmo/internal/index"
)

// PlannedItem is a direct delivery with an explicit position. A blocker
// changes what can proceed without moving either item.
type PlannedItem struct {
	OpenItem
	BlockedBy []OpenItem `json:"blocked_by,omitempty"`
}

// Claim is reported work to verify. Needs contains its unmet direct
// conditions, including any requirement to name a proof.
type Claim struct {
	OpenItem
	Needs []Condition `json:"needs,omitempty"`
}

// AssignmentConflict names all the checkpoints that still claim the same work.
type AssignmentConflict struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Checkpoints []CheckpointRef `json:"checkpoints"`
}

func (r *road) recordConflict(state *CheckpointState, row index.Row) bool {
	owners := r.deliverers(row)
	if len(owners) < 2 {
		return false
	}
	conflict := AssignmentConflict{ID: row.ID, Title: row.Title}
	for _, id := range owners {
		conflict.Checkpoints = append(conflict.Checkpoints, r.checkpointRef(r.byID[id]))
	}
	state.AssignmentConflicts = append(state.AssignmentConflicts, conflict)
	return true
}

func (sc Scope) writeConflicts(out *strings.Builder, refs *Refs, f *Few) {
	conflicts := sc.Checkpoint.AssignmentConflicts
	for _, item := range conflicts[:f.take(sc.groupName("assignment conflicts"), len(conflicts))] {
		var names []string
		for _, cp := range item.Checkpoints[:f.take("conflicting checkpoints", len(item.Checkpoints))] {
			name := cp.Title + refs.Bracket(cp.ID)
			if cp.ModuleTitle != "" {
				name = cp.ModuleTitle + " / " + name
			}
			names = append(names, name)
		}
		fmt.Fprintf(out, "  assignment conflict: %s%s in %s\n", item.Title, refs.Bracket(item.ID), strings.Join(names, ", "))
	}
}

func openItem(row index.Row) OpenItem {
	return OpenItem{ID: row.ID, Priority: row.Priority, Status: row.Status, Title: row.Title}
}

func (r *road) plannedItem(row index.Row) PlannedItem {
	item := PlannedItem{OpenItem: openItem(row)}
	for _, id := range r.stop[row.ID] {
		if r.holds(id) {
			item.BlockedBy = append(item.BlockedBy, openItem(r.byID[id]))
		}
	}
	return item
}

func (r *road) claim(row index.Row) Claim {
	c := Claim{OpenItem: openItem(row)}
	for _, cond := range r.conditions(row.ID) {
		if !cond.Passed {
			c.Needs = append(c.Needs, cond)
		}
	}
	return c
}

// nextWork walks the same ordered deliveries as progress. It never
// assigns a step to unordered work, even if verification can proceed.
func (r *road) nextWork(state *CheckpointState, owed []index.Row) {
	var unordered, blocked, unmet, paused int
	for _, row := range owed {
		switch {
		case r.isDone(row):
			continue
		case r.isStop(row.ID):
			state.PendingStops = append(state.PendingStops, ContextItem{ID: row.ID, Kind: row.Kind, Title: row.Title, Status: row.Status})
			continue
		case isEvalKind(r.p, row.Kind):
			unmet++
			continue
		}
		item := r.plannedItem(row)
		if row.Step != "" {
			state.Planned = append(state.Planned, item)
		}
		conflict := r.recordConflict(state, row)
		switch {
		case !r.actionable(row):
			paused++
		case len(item.BlockedBy) > 0:
			blocked++
		case row.Status == stageClaimed:
			state.Verify = append(state.Verify, r.claim(row))
		case conflict:
			// A shared step can belong to another checkpoint after a merge.
			continue
		case row.Step == "":
			unordered++
		case state.Next == nil:
			state.Next = &item.OpenItem
		}
	}
	if state.Next == nil {
		state.noNext(unordered, blocked, unmet, paused)
	}
}

func (state *CheckpointState) noNext(unordered, blocked, unmet, paused int) {
	switch {
	case unordered > 0:
		state.Unordered = unordered
	case blocked > 0:
		state.Blocked = blocked
	case unmet > 0:
		state.Unmet = unmet
	case len(state.Verify) == 0:
		state.Paused = paused
	}
}

// A single unobstructed item is already named by next. Show the order
// where a choice exists or progress depends on a blocker.
func (sc Scope) writeNextWork(out *strings.Builder, refs *Refs, f *Few) {
	c := sc.Checkpoint
	if c == nil {
		return
	}
	sc.writeConflicts(out, refs, f)
	if len(c.Planned) > 1 || len(c.Planned) == 1 && len(c.Planned[0].BlockedBy) > 0 {
		var lines []string
		for _, item := range c.Planned[:f.take(sc.groupName("planned items"), len(c.Planned))] {
			lines = append(lines, item.label(refs, f))
		}
		fmt.Fprintf(out, "  planned: %s\n", strings.Join(lines, " → "))
	}
	for _, claim := range c.Verify[:f.take(sc.groupName("claims"), len(c.Verify))] {
		fmt.Fprintf(out, "  verify: %s%s\n", Cols(refs.ID(claim.ID), claim.Title), claim.needsText(refs, f))
	}
	for _, stop := range c.PendingStops[:f.take(sc.groupName("pending deliveries"), len(c.PendingStops))] {
		fmt.Fprintf(out, "  pending delivery: %s\n", Cols(refs.ID(stop.ID), stop.Kind, stop.Status, stop.Title))
	}
}

func (item PlannedItem) label(refs *Refs, f *Few) string {
	text := item.planName(refs)
	var blockers []string
	for _, b := range item.BlockedBy[:f.take("blockers", len(item.BlockedBy))] {
		blockers = append(blockers, b.planName(refs))
	}
	if len(blockers) > 0 {
		return text + " (blocked by " + strings.Join(blockers, ", ") + ")"
	}
	switch item.Status {
	case stageClaimed:
		return text + " (claimed)"
	case stageHalted, "on-hold":
		return text + " (" + item.Status + ")"
	}
	return text
}

func (item OpenItem) planName(refs *Refs) string {
	if refs.Hides() {
		return item.Title
	}
	return refs.ID(item.ID)
}

func (claim Claim) needsText(refs *Refs, f *Few) string {
	var missing []string
	for _, cond := range claim.Needs[:f.take("unmet conditions", len(claim.Needs))] {
		if cond.Type == GapProof {
			missing = append(missing, "proof")
			continue
		}
		missing = append(missing, cond.Title+refs.Bracket(cond.ID))
	}
	if len(missing) == 0 {
		return ""
	}
	return " — needs " + strings.Join(missing, ", ")
}
