package cli

import (
	"strings"
	"testing"
)

func checkUsageMessage(t *testing.T, want string, calls ...[]string) {
	t.Helper()
	p := &queryProject{t: t, dir: t.TempDir()}
	for _, args := range calls {
		if r := p.invoke("", args...); r.code != 2 || r.err != want {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
}

func requireUsageText(t *testing.T, output string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(output, part) {
			t.Errorf("output lacks %q:\n%s", part, output)
		}
	}
}

// TestTheInboxIsGone pins the usage error of the inbox, which names the summary, whose attention line names the lists.
func TestTheInboxIsGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: inbox is no longer a command; pmo summary counts what needs attention, and its attention line names the commands that list it; the recent changes are pmo list --changed 7d --sort -changed --select changed\n",
		[]string{"inbox"},
		[]string{"inbox", "--in", "core"},
		[]string{"help", "inbox"},
	)
}

func TestComparisonTermsSeparateJudgementFromRecordedFacts(t *testing.T) {
	t.Parallel()
	p := &queryProject{t: t, dir: t.TempDir()}
	for _, term := range []string{"importance", "urgency", "cost", "benefit", "ranking"} {
		requireUsageText(t, p.pmoOK("help", term), term+"  (judgement:")
	}
	requireUsageText(t, p.pmoOK("help", "comparison"), "comparison is a value of class")
	requireUsageText(t, p.pmoOK("help", "priority"), "If priority already reflects urgency")
	requireUsageText(t, p.pmoOK("help", "ranking", "--json"), `"fact":"judgement"`, "--sort effort", "--sort priority")
}

func TestOnlyACommandThatChangesTheStoreTakesDryRun(t *testing.T) {
	t.Parallel()
	p := &queryProject{t: t, dir: t.TempDir()}
	for _, name := range []string{"list", "show", "render", "check", "upgrade", "init", "dashboard"} {
		if r := p.invoke("", name, "--dry-run"); r.code != 2 || !strings.Contains(r.err, "unknown flag --dry-run") {
			t.Errorf("%s --dry-run: exit %d %q", name, r.code, r.err)
		}
	}
}

// TestTheTagsCommandIsGone pins the usage error of tags, with or without --audit, which names the list that counts the
// tags and the check that reminds of them.
func TestTheTagsCommandIsGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: tags is no longer a command; the tags with their counts, the most used first, are pmo list --by tag,kind --count --sort -count, the count of open work with no tag is pmo list --missing tags --count, and pmo check reminds of a tag close to another\n",
		[]string{"tags"},
		[]string{"tags", "--audit"},
		[]string{"tags", "--kind", "task", "--open"},
		[]string{"help", "tags"},
	)
}

func TestSelectMustFollowTheCommand(t *testing.T) {
	t.Parallel()
	p := &queryProject{t: t, dir: t.TempDir()}
	for _, args := range [][]string{
		{"--json", "--select", "store", "version"},
		{"--select=store", "version", "--json"},
		{"--select", "store", "version"},
	} {
		r := p.invoke("", args...)
		if r.code != 2 || !strings.Contains(r.err, "--select goes after the command") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if r := p.invoke("", "--select", "--help"); r.code != 0 || !strings.Contains(r.out, "usage: pmo") {
		t.Errorf("help: %+v", r)
	}
	if r := p.invoke("", "--json", "version", "--select", "pmo"); r.code != 0 || !strings.HasPrefix(r.out, `{"pmo":`) {
		t.Errorf("selection: %+v", r)
	}
}

// TestTheSequenceViewIsGone pins the usage error of tree --by, with sequence and with module, which names the list of
// the checkpoints by road depth.
func TestTheSequenceViewIsGone(t *testing.T) {
	t.Parallel()
	p := &queryProject{t: t, dir: t.TempDir()}
	for _, args := range [][]string{{"tree", "checkpoint", "--by", "sequence"}, {"tree", "checkpoint", "--by", "module"}, {"tree", "checkpoint", "--by", "sequence", "--open", "--titles"}} {
		r := p.invoke("", args...)
		if want := "pmo: tree: --by is no longer a flag; the checkpoints in the order of their waits are pmo list checkpoint --open --by road_depth --select module, and the tree of a kind is drawn by module already: pmo tree checkpoint\n"; r.code != 2 || !strings.HasPrefix(r.err, want) {
			t.Errorf("%v: exit %d, stderr %q", args, r.code, r.err)
		}
	}
}

// The context is part of show, so --context is a usage error that names show alone, with no alias left.
func TestShowContextIsAUsageErrorThatNamesShow(t *testing.T) {
	t.Parallel()
	p := newQueryProject(t, `add task "Quote titles" --id quote`)
	r := p.invoke("", "show", "quote", "--context")
	if r.code != 2 || !strings.Contains(r.err, "show: --context is no longer a flag; the context is part of show now: pmo show <id>") || strings.Contains(r.out, "Quote titles") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", r.code, r.out, r.err)
	}
}

// TestListCheckpointAndSubworkAreGone pins the usage errors of --checkpoint and --subwork, which name the walks that
// replace them.
func TestListCheckpointAndSubworkAreGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: list: --checkpoint is no longer a flag; what a checkpoint delivers, in the order of its work, is pmo list --from <checkpoint> --follow delivers --depth 1, and with the work under it pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via\n",
		[]string{"list", "--checkpoint", "prepare"},
		[]string{"list", "--checkpoint", "prepare", "--subwork"},
	)
	checkUsageMessage(t, "pmo: list: --subwork is no longer a flag; the work of a checkpoint with the work under what it delivers is pmo list --from <checkpoint> --follow owns --depth 1 --select owner_via\n",
		[]string{"list", "--subwork"},
	)
}

// TestListUncoveredIsGone pins the usage error of --uncovered, which names the list of general flags that replaces it.
func TestListUncoveredIsGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: list: --uncovered is no longer a flag; the must-have features with no evidence are pmo list feature --class must-have --away false --evidence :none\n",
		[]string{"list", "--uncovered", "--count"},
	)
}

// TestListUnplannedIsGone pins the usage error of --unplanned, which names the list of general flags that replaces it.
func TestListUnplannedIsGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: list: --unplanned is no longer a flag; the open work that no checkpoint owns is pmo list --open --schedulable true --owner :none\n",
		[]string{"list", "--unplanned", "--open"},
	)
}

// TestTheBoardIsGone pins the usage error of the board, which names the list of the items by stage.
func TestTheBoardIsGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: board is no longer a command; the items by stage are pmo list --open --by status --sort priority, each stage split by a field is --by status,<field>, and with the closed stages too it is the list without --open\n",
		[]string{"board"},
		[]string{"board", "task", "--by", "priority", "--all"},
		[]string{"help", "board"},
	)
}

// TestTheMatrixIsGone pins the usage error of the matrix, which names the list that draws the same grid.
func TestTheMatrixIsGone(t *testing.T) {
	t.Parallel()
	checkUsageMessage(t, "pmo: matrix is no longer a command; the open features by class and effort are pmo list feature --open --schedulable true --by class,effort\n",
		[]string{"matrix"},
		[]string{"matrix", "--in", "app"},
		[]string{"help", "matrix"},
	)
}
