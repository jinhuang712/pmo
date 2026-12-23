package e2e

import (
	"strings"
	"testing"
)

// A question that holds up open work stands where that work does. It is unplanned only while no open work waits for
// it, and the list, the count of the summary and show say the same.
func TestAQuestionThatHoldsUpWorkIsNotUnplanned(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint "One" --id one --status building
add checkpoint "Two" --id two
add feature "Tray" --id tray
add feature "Ledger" --id ledger
plan tray --in one
plan ledger --in two
add issue "Look at it" --id look --class discussion
`, "batch")
	check := func(when string, unplanned bool) {
		t.Helper()
		listed := strings.Contains(p.pmoOK(unplannedList...), "look  ")
		counted := strings.Contains(p.pmoOK("summary"), "unplanned: 1 open")
		shown := strings.Contains(p.pmoOK("show", "look", "--json"), `"unplanned":true`)
		if listed != unplanned || counted != unplanned || shown != unplanned {
			t.Errorf("%s: listed %v, counted %v, shown %v, want %v", when, listed, counted, shown, unplanned)
		}
	}
	check("nothing waits for it", true)
	p.pmoOK("link", "look", "blocks", "tray")
	p.pmoOK("link", "look", "blocks", "ledger")
	check("work of two checkpoints waits for it", false)
	p.pmoOK("set", "tray", "status=not-planned")
	check("one of the two is put away", false)
	p.pmoOK("set", "ledger", "status=not-planned")
	check("no open work waits for it any more", true)
	p.pmoOK("plan", "look", "--in", "one")
	check("a checkpoint delivers it", false)
	p.pmoOK("set", "tray", "status=building")
	if got := p.pmoOK("list", "issue", "--schedulable", "true", "--owner", "one", "--titles"); got != "look  Look at it\n" {
		t.Errorf("a question that a checkpoint delivers is work of that checkpoint, also while it holds work up: %q", got)
	}
}

// An issue for an agent that blocks work is work itself, so it still needs a place.
func TestATodoThatBlocksWorkIsStillUnplanned(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Tray" --id tray
add issue "Fix the socket" --id socket --class todo
link socket blocks tray
`, "batch")
	if got := p.pmoOK(unplannedList...); !strings.Contains(got, "socket  ") {
		t.Errorf("the unplanned:\n%s", got)
	}
}

// A new question gets no hint to schedule it, which put it among the deliveries of a checkpoint. The hint names the
// link that it lacks, and goes once the same run makes the link.
func TestANewQuestionIsAskedForTheWorkThatWaitsForIt(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoOK("add", "feature", "Tray", "--id", "tray")
	const plan = "; if the answer is work of its own: pmo plan "
	r := p.pmo("add", "issue", "Look at it", "--id", "look", "--class", "discussion")
	if want := "this question holds nothing up yet — if work waits for the answer, pmo link look blocks <item> makes the summary show both\n"; !strings.HasSuffix(r.err, want) {
		t.Errorf("no checkpoint is open: %q, want it to end with %q", r.err, want)
	}
	p.pmoOK("add", "checkpoint", "One", "--id", "one")
	r = p.pmo("add", "issue", "Try it", "--id", "try", "--class", "discussion")
	if !strings.Contains(r.err, "pmo link try blocks <item>") || !strings.Contains(r.err, plan+"try --in <checkpoint>") || strings.Contains(r.err, "unplanned item") {
		t.Errorf("a checkpoint is open: %q", r.err)
	}
	r = p.pmoIn("add issue Ask --id ask --class discussion\nlink ask blocks tray\n", "batch")
	if r.code != 0 || strings.Contains(r.err, "nothing up yet") {
		t.Errorf("the batch makes the link: %+v", r)
	}
	r = p.pmoIn("add issue Who --id who --class discussion\nadd issue Why --id why --class discussion\nadd task Do --id do-it\n", "batch")
	if !strings.Contains(r.err, "2 questions (who, why) hold nothing up yet") || !strings.Contains(r.err, "pmo link <question> blocks <item>") || !strings.Contains(r.err, "unplanned item — schedule with pmo plan do-it") {
		t.Errorf("two questions and a task: %q", r.err)
	}
}
