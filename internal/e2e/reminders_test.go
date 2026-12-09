package e2e

import (
	"strings"
	"testing"
)

func (p *project) reminders() string {
	p.t.Helper()
	r := p.pmo("check")
	if r.code != 0 {
		p.t.Fatalf("check: exit %d %s", r.code, r.out)
	}
	return strings.ReplaceAll(r.err, "pmo: reminder: ", "")
}

// What was verified when the store was first committed was done before pmo came. What is verified later needs its proof.
func TestCheckLeavesAloneWhatCameInVerified(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Old road" --status verified
add feature "Old" --status verified
add feature "Half" --status building
add feature "Later"
link old-road delivers half
`, "batch")
	want := "verified with no proof (1): old\na checkpoint is verified and something it delivers is not (1): old-road\n"
	if got := p.reminders(); got != want {
		t.Errorf("before the first commit nothing tells old from new:\n%s", got)
	}
	p.commitAt(100)
	if got := p.reminders(); got != "" {
		t.Errorf("what came in verified is a slip of nobody:\n%s", got)
	}
	p.pmoOK("set", "later", "status=verified")
	if got, want := p.reminders(), "verified with no proof (1): later\n"; got != want {
		t.Errorf("got %swant %s", got, want)
	}
	p.commitAt(200)
	p.pmoOK("set", "old", "status=building")
	p.commitAt(300)
	p.pmoOK("set", "old", "status=verified")
	if got, want := p.reminders(), "verified with no proof (2): old, later\n"; got != want {
		t.Errorf("an item that is verified again needs its proof: got %swant %s", got, want)
	}
}

// A feature that was delivered and got more planned under it later takes nothing from the checkpoint.
func TestAReachedCheckpointOutlivesNewWorkUnderItsFeature(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First"
add checkpoint "Second"
add feature "Fly"
add feature "Swim"
link first delivers fly
link second delivers swim
`, "batch")
	p.commitAt(100)
	p.pmoInOK("set fly status=verified proof=seen\nset first status=verified\n", "batch")
	p.commitAt(200)
	p.pmoInOK("add feature \"Higher\" --in fly --status agreed\nset fly status=building\n", "batch")
	if got := p.reminders(); got != "" {
		t.Errorf("a feature was opened again after its checkpoint was reached:\n%s", got)
	}
	p.commitAt(300)
	p.pmoOK("set", "second", "status=verified")
	if got, want := p.reminders(), "a checkpoint is verified and something it delivers is not (1): second\n"; got != want {
		t.Errorf("got %swant %s", got, want)
	}
}
