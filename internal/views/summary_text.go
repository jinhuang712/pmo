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
		switch n := c.Next; {
		case n != nil:
			fmt.Fprintf(out, "  next: %s\n", Cols(r.ID(n.ID), cmp.Or(n.Priority, "-"), n.Status, n.Title))
		case c.Unordered > 0:
			fmt.Fprintf(out, "  no next: %s no place in the order of its work; pmo plan <id> --in <checkpoint> --first puts one first\n",
				plural(c.Unordered, "open item has", "open items have"))
		case c.Blocked > 0:
			fmt.Fprintf(out, "  no next: %s blocked; pmo show <id> names what blocks it\n", plural(c.Blocked, "open item is", "open items are"))
		case c.Unmet > 0:
			fmt.Fprintf(out, "  no next: nothing open can be taken up, and %s not passed, which a run measures; pmo set <id> value=<value> result=<result> proof=<run> records one\n",
				plural(c.Unmet, "eval has", "evals have"))
		case c.Paused > 0:
			fmt.Fprintf(out, "  no next: %s on hold or halted; pmo set <id> status=<status> takes one up again\n", plural(c.Paused, "open item is", "open items are"))
		}
	case sc.State == "none open":
		fmt.Fprintf(out, "  checkpoint: none open%s\n", sc.InModules.text())
	default:
		fmt.Fprintf(out, "  checkpoint: no checkpoints%s\n", sc.InModules.text())
	}
}

func (sc Scope) writeText(out *strings.Builder, p *preset.Preset, r *Refs, f *Few) {
	fmt.Fprintf(out, "%s%s\n", sc.Name, r.Bracket(sc.Module))
	sc.writeCheckpoint(out, r)
	out.WriteString(sc.InModules.roadText(r))
	if m := sc.Milestone; m != nil {
		fmt.Fprintf(out, "  milestone: %s %s%s — %d open checkpoints before it\n", m.Mark, m.Title, r.Bracket(m.ID), m.Left)
	}
	sc.writeIncoming(out, r, f)
	for _, r := range sc.Rules {
		sc.writeRule(out, r)
	}
	sc.writeQuestions(out, r, f)
	sc.writeAttention(out, p)
	for _, k := range sc.Kinds {
		parts := make([]string, len(k.Counts))
		for i, c := range k.Counts {
			parts[i] = fmt.Sprintf("%d %s", c.Count, c.Status)
		}
		fmt.Fprintf(out, "  %s: %s\n", k.Kind, strings.Join(parts, " · "))
	}
	if sc.Unplanned > 0 {
		fmt.Fprintf(out, "  unplanned: %d open (run %s)\n", sc.Unplanned, UnplannedListCommand)
	}
	sc.writeMissing(out)
	sc.writeUncovered(out)
	if len(sc.Open) > 0 {
		group := "open " + strings.Join(p.Priorities[:min(2, len(p.Priorities))], "/")
		fmt.Fprintf(out, "  %s:\n", group)
		for _, it := range sc.Open[:f.take(sc.groupName(group), len(sc.Open))] {
			fmt.Fprintf(out, "    %s\n", Cols(r.ID(it.ID), it.Priority, it.Status, it.Title))
		}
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

func (sc Scope) writeAttention(out *strings.Builder, p *preset.Preset) {
	if sc.Attention == nil {
		return
	}
	var parts []string
	parts = appendAttentionCount(parts, sc.Attention.Halted, "halted", "halted")
	parts = appendAttentionCount(parts, sc.Attention.MissedEvals, "missed eval", "missed evals")
	parts = appendAttentionCount(parts, sc.Attention.Building, "building", "building")
	parts = appendAttentionCount(parts, sc.Attention.Claimed, "claimed", "claimed")
	parts = appendAttentionCount(parts, sc.Attention.Noted, "noted", "noted")
	fmt.Fprintf(out, "  attention: %s (run %s)\n", strings.Join(parts, ", "), sc.Attention.commands(p))
}

// The commands that list each part of what needs attention: the work that stands at a stage, the evals that missed,
// and the notes.
const (
	stageListCommand = "pmo list --status halted,building,claimed --schedulable true --by status --sort stage_since,priority --select stage_since,note"
	noteListCommand  = "pmo list --note :any --sort priority --select note"
)

// UnplannedListCommand lists the open work that no checkpoint owns, which the summary counts as unplanned.
const UnplannedListCommand = "pmo list --open --schedulable true --owner :none"

// commands names one line of commands, joined with &&, that lists every part of what needs attention that is not
// zero. An empty list exits 0, so the shell runs each of them.
func (a *AttentionSummary) commands(p *preset.Preset) string {
	var cmds []string
	if a.Halted+a.Building+a.Claimed > 0 {
		cmds = append(cmds, stageListCommand)
	}
	if a.MissedEvals > 0 {
		cmds = append(cmds, "pmo list "+strings.Join(evalKinds(p), ",")+" --result "+strings.Join(p.Results[1:], ","))
	}
	if a.Noted > 0 {
		cmds = append(cmds, noteListCommand)
	}
	return strings.Join(cmds, " && ")
}

// evalKinds names the kinds that are evals, whose result says whether they passed.
func evalKinds(p *preset.Preset) []string {
	var out []string
	for _, k := range p.Kinds {
		if k.Eval {
			out = append(out, k.Name)
		}
	}
	return out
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
		fmt.Fprintf(out, "  missing: %s\n", strings.Join(parts, " · "))
	}
}

func (sc Scope) writeUncovered(out *strings.Builder) {
	if sc.Uncovered == nil {
		return
	}
	parts := appendAttentionCount(nil, sc.Uncovered.Features, "must-have feature", "must-have features")
	if len(parts) > 0 {
		fmt.Fprintf(out, "  uncovered: %s\n", strings.Join(parts, " · "))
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
