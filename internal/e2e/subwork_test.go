package e2e

import (
	"strings"
	"testing"
)

const (
	subworkDirect = "export  1  idea  -  feature  Export"
	subworkChild  = "quote-titles  1.1  building  -  task  Quote titles  subwork of export"
)

// subworkProject has two checkpoints, of which Prepare delivers the feature Export, with the task Quote titles under it.
func subworkProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoOK("add", "checkpoint", "Prepare", "--id", "prepare")
	p.pmoOK("add", "checkpoint", "Review", "--id", "review")
	p.pmoOK("add", "feature", "Export", "--id", "export")
	p.pmoOK("add", "task", "Quote titles", "--id", "quote-titles", "--in", "export", "--status", "building")
	p.pmoOK("plan", "export", "--in", "prepare")
	return p
}

// The subwork of a checkpoint is the work under what it delivers that no checkpoint delivers itself. list --checkpoint
// counts only what the checkpoint delivers, --subwork adds each piece of subwork after the item it comes through, and
// --unplanned leaves it out, so each open item is in one answer once. An empty answer says why it is empty.
func TestTheSubworkOfACheckpointIsListedOnceWithWhereItComesFrom(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare"), subworkDirect)
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork"), subworkDirect, subworkChild)
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--count"), "1")
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork", "--count"), "2")
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork", "--no-ids"),
		"idea  -  feature  Export", "building  -  task  Quote titles  subwork of Export")
	if got := p.pmoOK("list", "--checkpoint", "prepare", "--subwork", "--json", "--select", "id,subwork_of"); got != `[{"id":"export"},{"id":"quote-titles","subwork_of":"export"}]`+"\n" {
		t.Errorf("JSON: %s", got)
	}
	if got := p.pmoOK("list", "--unplanned", "--open", "--json"); got != "[]\n" {
		t.Errorf("unplanned: %s", got)
	}
	if r := p.pmo("list", "--checkpoint", "review"); r.code != 0 || r.out != "" || !strings.Contains(r.err, "pmo: note: nothing is planned in review yet: pmo plan <id> --in <checkpoint> puts work in it") {
		t.Errorf("an empty checkpoint: %+v", r)
	}
	if r := p.pmo("list", "--checkpoint", "prepare", "--subwork", "--kind", "bug"); r.code != 0 || r.out != "" || !strings.Contains(r.err, "pmo: note: prepare holds 2 items, and none matches the filters") {
		t.Errorf("no match: %+v", r)
	}
	if r := p.pmo("list", "--subwork"); r.code != 2 || !strings.Contains(r.err, "--subwork goes with --checkpoint") {
		t.Errorf("--subwork alone: %+v", r)
	}
}

// The subwork of a checkpoint follows the placement of each item: a direct placement takes the child out of the
// checkpoint of its parent until it is taken away, an item that two checkpoints deliver is the subwork of both, and the
// subwork of an item that is verified, or of one in another module, is still found.
func TestTheSubworkOfACheckpointFollowsWhereEachItemIsPlaced(t *testing.T) {
	t.Parallel()
	p := subworkProject(t)

	// Moving the child alone, twice, makes it work of Review itself; taking the place away gives it back to Prepare.
	p.pmoOK("plan", "quote-titles", "--in", "review", "--dry-run")
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork"), subworkDirect, subworkChild)
	p.pmoOK("plan", "quote-titles", "--in", "review")
	p.pmoOK("plan", "quote-titles", "--in", "review")
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork"), subworkDirect)
	wantLines(t, p.pmoOK("list", "--checkpoint", "review", "--subwork"), "quote-titles  1.1  building  -  task  Quote titles")
	p.pmoOK("unlink", "review", "delivers", "quote-titles")
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork"), subworkDirect, subworkChild)

	// Two checkpoints that deliver the parent both show the child.
	p.pmoOK("link", "review", "delivers", "export")
	wantLines(t, p.pmoOK("list", "--checkpoint", "review", "--subwork"), subworkDirect, subworkChild)
	p.pmoOK("unlink", "review", "delivers", "export")

	// A verified parent drops out of the open work; its open child stays, with where it comes from.
	p.pmoOK("set", "export", "status=verified", "proof=a run")
	wantLines(t, p.pmoOK("list", "--checkpoint", "prepare", "--subwork", "--open"), subworkChild)

	// A checkpoint of one module covers the subwork of an item of another.
	p.pmoOK("add", "module", "A", "--id", "ma", "--path", "a")
	p.pmoOK("add", "module", "B", "--id", "mb", "--path", "b")
	p.pmoOK("add", "checkpoint", "A one", "--id", "a-one", "--in", "ma")
	p.pmoOK("add", "feature", "B feature", "--id", "bf", "--in", "mb")
	p.pmoOK("add", "task", "B task", "--id", "bt", "--in", "bf")
	p.pmoOK("plan", "bf", "--in", "a-one")
	wantLines(t, p.pmoOK("list", "--checkpoint", "a-one", "--subwork"),
		"bf  mb 1  idea  -  feature  B feature", "bt  mb 1.1  idea  -  task  B task  subwork of bf")
	if got := p.pmoOK("list", "--unplanned", "--open", "--json"); got != "[]\n" {
		t.Errorf("unplanned after the modules: %s", got)
	}
}

// The unplanned and the subwork of a checkpoint start from the full open set: what they leave out as no work of its
// own, the open screens and the open groups of features, a note on stderr counts with the reason, and says nothing of
// a kind that the filters leave out.
func TestTheListsOfRoadWorkSayWhatTheyLeaveOut(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint First --id c1
add feature Export --id ff --status agreed
add screen "Export screen" --id sc --class screen
add screen "Export menu" --id scm --class menu --in sc
add screen "Lonely screen" --id ls --class screen
add feature "Loose group" --id lg --status agreed
add feature "Loose part" --id lp --in lg --status agreed
add task "Loose task" --id lt
plan ff sc --in c1
`, "batch")
	r := p.pmo("list", "--unplanned", "--open")
	if want := "pmo: note: left out of the unplanned, as no work of their own: 1 open screen, which a checkpoint plans by delivering it; 1 open group of features, whose parts are the work\n"; r.code != 0 || !strings.Contains(r.err, want) {
		t.Errorf("unplanned: %+v", r)
	}
	if r := p.pmo("list", "--checkpoint", "c1", "--subwork"); r.code != 0 || !strings.Contains(r.err, "pmo: note: left out of the subwork of c1, as no work of their own: 1 open screen, which a checkpoint plans by delivering it\n") {
		t.Errorf("subwork: %+v", r)
	}
	if r := p.pmo("list", "--unplanned", "--kind", "task"); r.code != 0 || strings.Contains(r.err, "note") {
		t.Errorf("a kind that names neither: %+v", r)
	}
	if r := p.pmo("list", "--checkpoint", "c1"); strings.Contains(r.err, "note") {
		t.Errorf("the direct work of a checkpoint leaves nothing out: %+v", r)
	}
}

// The note of what a list of road work leaves out counts only among what the other filters of the list keep: a module,
// a status or a tag that keeps none of the left-out items gives no note, and one module gives its own count alone.
func TestTheNoteOfWhatIsLeftOutFollowsTheFilters(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module Alpha --id ma --path alpha
add module Beta --id mb --path beta
add checkpoint "Alpha one" --id cpa --in ma --status agreed
add screen "Alpha screen" --id sa --in ma --status agreed
add feature "Alpha group" --id ga --in ma --status agreed
add feature "Alpha part" --id ga1 --in ga --status verified
add screen "Beta screen" --id sb --in mb --status agreed
add screen "Delivered" --id sd --in ma --status agreed
add screen "Under delivered" --id sd2 --in sd --status agreed
add feature "Beta work" --id fb --in mb --status agreed
plan sd fb --in cpa
`, "batch")
	noteOf := func(args ...string) string {
		r := p.pmo(args...)
		_, note, _ := strings.Cut(r.err, "pmo: note: ")
		note, _, _ = strings.Cut(note, "\n")
		return note
	}
	for args, want := range map[string]string{
		"list --unplanned --open":                         "left out of the unplanned, as no work of their own: 2 open screens, which a checkpoint plans by delivering them; 1 open group of features, whose parts are the work",
		"list --unplanned --open --module mb":             "left out of the unplanned, as no work of their own: 1 open screen, which a checkpoint plans by delivering it",
		"list --unplanned --open --module ma --module mb": "left out of the unplanned, as no work of their own: 2 open screens, which a checkpoint plans by delivering them; 1 open group of features, whose parts are the work",
		"list --unplanned --status verified":              "",
		"list --unplanned --tag none":                     "",
		"list --checkpoint cpa --subwork":                 "left out of the subwork of cpa, as no work of their own: 1 open screen, which a checkpoint plans by delivering it",
		"list --checkpoint cpa --subwork --module mb":     "",
		"list --checkpoint cp --subwork":                  "left out of the subwork of cpa, as no work of their own: 1 open screen, which a checkpoint plans by delivering it",
	} {
		if got := noteOf(strings.Fields(args)...); got != want {
			t.Errorf("pmo %s: %q, want %q", args, got, want)
		}
	}
}
