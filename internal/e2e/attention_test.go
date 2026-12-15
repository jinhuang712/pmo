package e2e

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The commands that the attention line of the summary names, one for each part that is not zero.
const (
	stageList = "pmo list --status halted,building,claimed --schedulable true --by status --sort stage_since,priority --select stage_since,note"
	evalList  = "pmo list eval --result missed"
	noteList  = "pmo list --note :any --sort priority --select note"
)

func setupAttentionProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	// the store begins empty, so that the items below are work and not what a move brought in
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "the store begins")
	p.pmoInOK(`
add module "Core" --id core --path core
add checkpoint "Alpha" --id alpha --in core
add feature "Blocked goal" --id blocked-goal --in core
plan blocked-goal --in alpha
add issue "Pick cache policy" --id pick-cache --in core --class discussion --priority P0 --note "need owner verdict"
link pick-cache blocks blocked-goal
add feature "Ready feature" --id ready-feat --in core --status claimed --note "benchmark looks good"
add task "Review wording" --id review-wording --priority P1 --note "check CN copy"
add feature "Already verified" --id done-feat --status verified --proof TestDone --note "stale historical note"
add feature "Loose work" --id loose-work --priority P2
add eval "Fast" --id fast-eval --target "< 60s" --value 70s --result missed --proof TestFast
add feature "Halted one" --id halted-one --status halted
`, "batch")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "initial plan")
	return p
}

var attentionRun = regexp.MustCompile(`(?m)^  attention: .* \(run (.*)\)$`)

// attentionCommands gives the line of commands that each attention line of a summary names, as printed.
func attentionCommands(t *testing.T, summary string) []string {
	t.Helper()
	var out []string
	for _, m := range attentionRun.FindAllStringSubmatch(summary, -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		t.Fatalf("no attention line names commands:\n%s", summary)
	}
	return out
}

// runLine runs a line of commands in a shell, exactly as the summary printed it, with this pmo on the PATH.
func runLine(t *testing.T, p *project, line string) result {
	t.Helper()
	r := runEnv(p.dir, []string{pathWithPmo(t)}, "sh", "-c", line)
	if r.code != 0 {
		t.Fatalf("%s: exit %d: %s", line, r.code, r.err)
	}
	return r
}

// TestTheAttentionLineNamesTheListsOfWhatItCounts pins the counts of the attention line and the one line of commands
// that it names, with only the parts that are not zero, and runs that line as the summary printed it.
func TestTheAttentionLineNamesTheListsOfWhatItCounts(t *testing.T) {
	t.Parallel()
	p := setupAttentionProject(t)
	sum := p.pmoOK("summary")
	wantAll(t, sum,
		"  attention: 1 halted, 1 missed eval, 1 noted (run "+stageList+" && "+evalList+" && "+noteList+")\n",
		"  attention: 1 claimed, 2 noted (run "+stageList+" && "+noteList+")\n")
	lines := attentionCommands(t, sum)
	today := time.Now().Format(time.DateOnly)
	stages := "status: claimed (1)\n" +
		"  ready-feat  2  claimed  -  feature  Ready feature  stage_since=" + today + "  note=benchmark looks good\n" +
		"status: halted (1)\n" +
		"  halted-one  3  halted  -  feature  Halted one  stage_since=" + today + "  note=-\n"
	notes := "pick-cache  1  idea  P0  issue  Pick cache policy  note=need owner verdict\n" +
		"review-wording  1  idea  P1  task  Review wording  note=check CN copy\n" +
		"ready-feat  2  claimed  -  feature  Ready feature  note=benchmark looks good\n" +
		"done-feat  1  verified  -  feature  Already verified  note=stale historical note\n"
	if got, want := runLine(t, p, lines[0]).out, stages+"fast-eval  -  -  -  eval  Fast\n"+notes; got != want {
		t.Errorf("%s:\n%s\nwant:\n%s", lines[0], got, want)
	}
	r := runLine(t, p, lines[1])
	if r.out != stages+notes || !strings.Contains(r.err, "clear resolved notes with pmo set <id> note=") {
		t.Errorf("%s:\n%s%s", lines[1], r.out, r.err)
	}
	// Clearing a note takes the item off the list of notes, and leaves the item as it was.
	p.pmoOK("set", "review-wording", "note=")
	if got := runLine(t, p, noteList).out; strings.Contains(got, "review-wording") || !strings.Contains(got, "pick-cache") {
		t.Errorf("a cleared note still listed:\n%s", got)
	}
}

// TestTheStageListLeavesOutGroupsOfFeatures keeps the rule of the count: a group of features that is building is no
// work of its own, so neither the attention line nor the list it names holds it.
func TestTheStageListLeavesOutGroupsOfFeatures(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Alpha" --id alpha
add eval "Fast builds" --id fast-eval --target "< 60s" --value "42s" --result met --proof TestFast
add eval "Clean checks" --id clean-eval --target "0 issues"
link alpha must-pass fast-eval
link alpha must-pass clean-eval
add feature "Container Group" --id container-group --status building
add feature "Future Child" --id future-child --in container-group --status idea
add feature "Leaf Work" --id leaf-work --status building
plan leaf-work --in alpha
`, "batch")
	sum := p.pmoOK("summary")
	wantAll(t, sum, "1 of 2 must-pass evals met", "  attention: 1 building (run "+stageList+")\n")
	got := runLine(t, p, attentionCommands(t, sum)[0]).out
	if strings.Contains(got, "container-group") || !strings.Contains(got, "leaf-work") {
		t.Errorf("expected container-group left out and leaf-work kept:\n%s", got)
	}
}

// TestTheInboxIsGone pins the usage error of the inbox, which names the summary, whose attention line names the lists.
func TestTheInboxIsGone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, args := range [][]string{{"inbox"}, {"inbox", "--in", "core"}, {"help", "inbox"}} {
		r := p.pmo(args...)
		if want := "pmo: inbox is no longer a command; pmo summary counts what needs attention, and its attention line names the commands that list it\n"; r.code != 2 || r.err != want {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
}

// The text of summary shows a few items of each group, and says on its last line what it left out and the command
// that prints it all; --whole holds every item.
func TestSummaryShowsAFewOfEachGroup(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	var batch strings.Builder
	batch.WriteString("add module \"Core\" --id core --path core\n")
	for i := range 12 {
		fmt.Fprintf(&batch, "add feature \"Work %02d\" --id work-%02d --in core --status building --priority P1\n", i, i)
	}
	p.pmoInOK(batch.String(), "batch")
	summary := p.pmoOK("summary", "--in", "core")
	if strings.Count(summary, "  P1  building  ") != 5 || !strings.HasSuffix(summary, "pmo: left out: 7 of 12 open P0/P1 of Core; `pmo summary --in core --whole` prints them all\n") {
		t.Errorf("summary:\n%s", summary)
	}
	if whole := p.pmoOK("summary", "--whole"); strings.Count(whole, "  P1  building  ") != 12 {
		t.Errorf("summary --whole:\n%s", whole)
	}
}
