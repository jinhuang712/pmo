package views

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jinhuang712/pmo/internal/preset"
)

// Text writes the summary as plain text.
func (s *Summary) Text(p *preset.Preset, r *Refs) string { return s.TextFew(p, r, nil) }

// TextFew is Text with at most f.N items in each list of a module, the first in its order; f keeps what was left out.
func (s *Summary) TextFew(p *preset.Preset, r *Refs, f *Few) string {
	var out strings.Builder
	for i, sc := range s.Scopes {
		if i > 0 {
			out.WriteString("\n")
		}
		sc.writeText(&out, p, r, f)
	}
	if s.Store != nil && (s.Store.CommitsBehind > 0 || s.Store.WorkCommitsBehind > 0) {
		if out.Len() > 0 {
			out.WriteString("\n")
		}
		writeStoreLag(&out, s.Store)
	}
	return out.String()
}

func writeStoreLag(out *strings.Builder, st *StoreState) {
	switch {
	case st.CommitsBehind > 0 && st.WorkCommitsBehind > st.CommitsBehind:
		fmt.Fprintf(out, "store: %s; %s\n", behindPhrase(st.CommitsBehind, st.LastUpdatedAt), workLagPhrase(st.WorkCommitsBehind, 0))
	case st.CommitsBehind > 0:
		fmt.Fprintf(out, "store: %s\n", behindPhrase(st.CommitsBehind, st.LastUpdatedAt))
	default:
		fmt.Fprintf(out, "store: %s\n", workLagPhrase(st.WorkCommitsBehind, st.WorkUpdatedAt))
	}
}

func behindPhrase(n int, at int64) string {
	unit := "commits"
	if n == 1 {
		unit = "commit"
	}
	if at > 0 {
		return fmt.Sprintf("%d %s behind HEAD (last updated %s)", n, unit, Day(at))
	}
	return fmt.Sprintf("%d %s behind HEAD", n, unit)
}

func workLagPhrase(n int, at int64) string {
	unit := "code commits"
	if n == 1 {
		unit = "code commit"
	}
	if at > 0 {
		return fmt.Sprintf("%d %s since last work-item update (last work update %s)", n, unit, Day(at))
	}
	return fmt.Sprintf("%d %s since last work-item update", n, unit)
}

// Day is the day of a moment as pmo prints every date: in the local time zone of the machine that runs pmo, which TZ
// sets as it does for git. A date is read by a person where pmo runs, and a commit made just after their midnight
// belongs to their new day; the dashboard does the same in the browser.
func Day(unix int64) string {
	return time.Unix(unix, 0).Local().Format(time.DateOnly)
}

// writeCheckpoint says where on the road the project is, and what comes next there.
func (sc Scope) writeCheckpoint(out *strings.Builder, r *Refs) {
	switch {
	case sc.Checkpoint != nil:
		c := sc.Checkpoint
		evalInfo := ""
		if c.Evals > 0 {
			evalInfo = fmt.Sprintf(", %d of %d must-pass evals met", c.EvalsMet, c.Evals)
		}
		tsInfo := ""
		if c.Tasksets > 0 {
			tsInfo = fmt.Sprintf(", %d of %d tasksets passed", c.TasksetsMet, c.Tasksets)
		}
		head := strings.Join(slices.DeleteFunc([]string{c.Mark, r.ID(c.Number), c.Title}, func(s string) bool { return s == "" }), " ")
		fmt.Fprintf(out, "  checkpoint: %s%s — %s, %d of %d delivered items verified%s%s\n", head, r.Bracket(c.ID), c.Phase, c.Done, c.Delivered, evalInfo, tsInfo)
		c.writeNext(out, r)
	case sc.State == "none open":
		fmt.Fprintf(out, "  checkpoint: none open%s\n", sc.InModules.text())
	default:
		fmt.Fprintf(out, "  checkpoint: no checkpoints%s\n", sc.InModules.text())
	}
}

func (c *CheckpointState) writeNext(out *strings.Builder, r *Refs) {
	switch n := c.Next; {
	case n != nil:
		fmt.Fprintf(out, "  next: %s\n", Cols(r.ID(n.ID), cmp.Or(n.Priority, "-"), n.Status, n.Title))
	case c.Unordered > 0:
		fmt.Fprintf(out, "  no next: %s no place in the order of its work; pmo plan <id> --in <checkpoint> --first puts one first\n",
			plural(c.Unordered, "open item has", "open items have"))
	case c.Blocked > 0:
		if len(c.Verify) > 0 {
			fmt.Fprintf(out, "  waiting: %s blocked\n", plural(c.Blocked, "open item is", "open items are"))
		} else {
			fmt.Fprintf(out, "  no next: %s blocked; pmo show <id> names what blocks it\n", plural(c.Blocked, "open item is", "open items are"))
		}
	case c.Unmet > 0:
		fmt.Fprintf(out, "  no next: nothing open can be taken up, and %s not passed, which a run measures; pmo set <id> value=<value> result=<result> proof=<run> records one\n",
			plural(c.Unmet, "eval has", "evals have"))
	case c.Paused > 0:
		fmt.Fprintf(out, "  no next: %s on hold or halted; pmo set <id> status=<status> takes one up again\n", plural(c.Paused, "open item is", "open items are"))
	case len(c.AssignmentConflicts) > 0:
		fmt.Fprintf(out, "  no next: %s\n", plural(len(c.AssignmentConflicts), "assignment conflict", "assignment conflicts"))
	case len(c.Verify) == 0 && len(c.PendingStops) > 0:
		fmt.Fprintf(out, "  no next: %s still required\n", plural(len(c.PendingStops), "road stop", "road stops"))
	case len(c.Verify) == 0 && c.Done == c.Delivered:
		out.WriteString("  no next: no open direct work remains\n")
	}
}

func (sc Scope) writeText(out *strings.Builder, p *preset.Preset, r *Refs, f *Few) {
	fmt.Fprintf(out, "%s%s\n", sc.Name, r.Bracket(sc.Module))
	sc.writeCheckpoint(out, r)
	sc.writeNextWork(out, r, f)
	sc.writeSubwork(out, r, f)
	sc.writeEvidence(out, r)
	out.WriteString(sc.InModules.roadText(r))
	if m := sc.Milestone; m != nil {
		fmt.Fprintf(out, "  milestone: %s %s%s — %s before it\n", m.Mark, m.Title, r.Bracket(m.ID), plural(m.Left, "open checkpoint", "open checkpoints"))
	}
	sc.writeIncoming(out, r, f)
	for _, r := range sc.Rules {
		sc.writeRule(out, r)
	}
	sc.writeQuestions(out, r, f)
	sc.writeAttention(out, r)
	for _, k := range sc.Kinds {
		parts := make([]string, len(k.Counts))
		for i, c := range k.Counts {
			parts[i] = fmt.Sprintf("%d %s", c.Count, c.Status)
		}
		fmt.Fprintf(out, "  %s: %s\n", k.Kind, strings.Join(parts, " · "))
	}
	if sc.Unplanned > 0 {
		fmt.Fprintf(out, "  %s: %d open (run %s)\n", sc.label("unplanned"), sc.Unplanned, sc.UnplannedCommand(r))
	}
	if len(sc.AwayOnly) > 0 {
		fmt.Fprintf(out, "  %s (%d):\n", remindAwayOnly, len(sc.AwayOnly))
		sc.writeOpenItems(out, r, f, remindAwayOnly, sc.AwayOnly)
	}
	sc.writeMissing(out)
	sc.writeUncovered(out, r)
	if len(sc.Open) > 0 {
		group := "open " + strings.Join(p.Priorities[:min(2, len(p.Priorities))], "/")
		fmt.Fprintf(out, "  %s:\n", group)
		sc.writeOpenItems(out, r, f, group, sc.Open)
	}
}

func (sc Scope) writeOpenItems(out *strings.Builder, r *Refs, f *Few, group string, items []OpenItem) {
	for _, it := range items[:f.take(sc.groupName(group), len(items))] {
		fmt.Fprintf(out, "    %s\n", Cols(r.ID(it.ID), it.Priority, it.Status, it.Title))
	}
}

func (sc Scope) writeRule(out *strings.Builder, r RuleCount) {
	replaced := ""
	if r.Replaced > 0 {
		replaced = fmt.Sprintf("%d replaced, left out", r.Replaced)
	}
	if r.Count <= 12 && r.Scoped == 0 && len(r.Tags) == 0 {
		if replaced != "" {
			replaced = " (" + replaced + ")"
		}
		fmt.Fprintf(out, "  %s: %d to follow%s, best read in full before any work: pmo tree %s --full\n", r.Kind, r.Count, replaced, r.Kind)
		return
	}
	var notes []string
	if len(r.Tags) > 0 {
		notes = append(notes, "tags: "+strings.Join(r.Tags, ", "))
	}
	if r.Scoped > 0 {
		notes = append(notes, fmt.Sprintf("%d scoped", r.Scoped))
	}
	if replaced != "" {
		notes = append(notes, replaced)
	}
	notes = append(notes, "use --titles, --tag, or --for <path>")
	fmt.Fprintf(out, "  %s: %d to follow (%s): pmo tree %s --full\n", r.Kind, r.Count, strings.Join(notes, "; "), r.Kind)
}

func (sc Scope) writeAttention(out *strings.Builder, r *Refs) {
	if sc.Attention == nil {
		return
	}
	var parts []string
	parts = appendAttentionCount(parts, sc.Attention.Halted, "halted", "halted")
	parts = appendAttentionCount(parts, sc.Attention.MissedEvals, "missed eval", "missed evals")
	parts = appendAttentionCount(parts, sc.Attention.Building, "building", "building")
	parts = appendAttentionCount(parts, sc.Attention.Claimed, "claimed", "claimed")
	parts = appendAttentionCount(parts, sc.Attention.Noted, "noted", "noted")
	fmt.Fprintf(out, "  %s: %s (run %s)\n", sc.label("attention"), strings.Join(parts, ", "), sc.scoped(r, sc.AttentionLists))
}

// label names a line that counts what its command lists: in the block of the items under no module of a project with
// modules it says that the line covers the whole project, every module too, since its other lines count those items
// alone and the blocks must not be added up.
func (sc Scope) label(name string) string {
	if sc.Whole() {
		return name + " in the whole project"
	}
	return name
}

// scoped puts --in <module> after each command of a module's line, so that it lists what the line counts; under
// --no-ids the module is the placeholder <module>. The line of the project lists the whole project.
func (sc Scope) scoped(r *Refs, cmds []string) string {
	out := slices.Clone(cmds)
	if sc.Module != "" {
		in := cmp.Or(r.ID(sc.Module), "<module>")
		for i := range out {
			out[i] += " --in " + in
		}
	}
	return strings.Join(out, " && ")
}

// UnplannedCommand is the command that lists the unplanned work that the line counts.
func (sc Scope) UnplannedCommand(r *Refs) string {
	if sc.UnplannedList == "" {
		return ""
	}
	return sc.scoped(r, []string{sc.UnplannedList})
}

func (sc Scope) writeMissing(out *strings.Builder) {
	if sc.Missing == nil {
		return
	}
	var parts []string
	parts = appendAttentionCount(parts, sc.Missing.Effort, "feature without effort", "features without effort")
	parts = appendAttentionCount(parts, sc.Missing.Priority, "without priority", "without priority")
	parts = appendAttentionCount(parts, sc.Missing.Class, "issue without class", "issues without class")
	parts = appendAttentionCount(parts, sc.Missing.Tags, "untagged", "untagged")
	if len(parts) > 0 {
		fmt.Fprintf(out, "  %s: %s\n", sc.label("missing"), strings.Join(parts, " · "))
	}
}

func (sc Scope) writeUncovered(out *strings.Builder, r *Refs) {
	if sc.Uncovered == nil {
		return
	}
	parts := appendAttentionCount(nil, sc.Uncovered.Features, "must-have feature", "must-have features")
	if len(parts) > 0 {
		fmt.Fprintf(out, "  %s: %s (run %s)\n", sc.label("uncovered"), strings.Join(parts, " · "), sc.scoped(r, []string{sc.UncoveredList}))
	}
}

func appendAttentionCount(parts []string, n int, one, many string) []string {
	if n <= 0 {
		return parts
	}
	label := many
	if n == 1 {
		label = one
	}
	return append(parts, fmt.Sprintf("%d %s", n, label))
}

// groupName names a list of the scope in a line that says what was left out of it.
func (sc Scope) groupName(group string) string {
	if sc.Module == "" {
		return group
	}
	return group + " of " + sc.Name
}

func (sc Scope) writeEvidence(out *strings.Builder, r *Refs) {
	if sc.VerifiedWithGaps <= 0 {
		return
	}
	fmt.Fprintf(out, "  %s: %s with direct gaps today", sc.label("evidence"), plural(sc.VerifiedWithGaps, "verified item", "verified items"))
	var notes []string
	if sc.StandingOnly > 0 {
		notes = append(notes, fmt.Sprintf("%d only in standing checks", sc.StandingOnly))
	}
	if sc.EvidenceList != "" {
		notes = append(notes, "run "+sc.scoped(r, []string{sc.EvidenceList}))
	}
	if len(notes) > 0 {
		fmt.Fprintf(out, " (%s)", strings.Join(notes, "; "))
	}
	out.WriteByte('\n')
}
