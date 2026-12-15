package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDeadScopeAndUnlinkedHaltedReminders(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if err := os.MkdirAll(filepath.Join(p.dir, "internal/real"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.pmoInOK(`
add design "Real scope rule" --id real-rule --scope internal/real
add design "Dead scope rule" --id dead-rule --scope internal/ghost
add feature "Stuck feature" --id stuck-feat --status halted --note "waiting on API"
add issue "Upstream blocker" --id blocker-issue --status agreed
`, "batch")

	rem := p.reminders()
	wantAll(t, rem,
		"scope names a path that was not found (1): dead-rule",
		"halted with no open blocker (1): stuck-feat",
	)
	if strings.Contains(rem, "real-rule") {
		t.Fatalf("existing scope dir triggered dead-scope reminder:\n%s", rem)
	}

	// Linking an open blocker clears the unlinked-halted reminder; creating the folder clears dead-scope.
	p.pmoOK("link", "blocker-issue", "blocks", "stuck-feat")
	if err := os.MkdirAll(filepath.Join(p.dir, "internal/ghost"), 0o750); err != nil {
		t.Fatal(err)
	}
	if got := p.reminders(); got != "" {
		t.Fatalf("expected all reminders cleared once scope and open blocker exist, got:\n%s", got)
	}

	// Closing the blocker makes stuck-feat unblocked again while still halted.
	p.pmoOK("set", "blocker-issue", "status=verified", "proof=TestBlocker")
	if got := p.reminders(); !strings.Contains(got, "halted with no open blocker (1): stuck-feat") {
		t.Fatalf("closing blocker should surface unlinked-halted reminder again, got:\n%s", got)
	}

	// Removing the dead scope path via set clears dead-scope without touching filesystem.
	if err := os.RemoveAll(filepath.Join(p.dir, "internal/ghost")); err != nil {
		t.Fatal(err)
	}
	if got := p.reminders(); !strings.Contains(got, "scope names a path that was not found (1): dead-rule") {
		t.Fatalf("removing folder should trigger dead-scope reminder, got:\n%s", got)
	}
	p.pmoOK("set", "dead-rule", "scope=")
	if got := p.reminders(); strings.Contains(got, "dead-rule") {
		t.Fatalf("clearing scope should remove dead-scope reminder:\n%s", got)
	}
}

func TestSummaryAndItsListsSurfaceHaltedAndMissedEvals(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	// the store begins empty, so that the items below are work and not what a move brought in
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "the store begins")
	p.pmoInOK(`
add checkpoint "Ship" --id ship
add feature "Stuck work" --id stuck-work --status halted --note "binary hit 11 MB"
add issue "Binary size cap" --id cap-issue --status agreed
link cap-issue blocks stuck-work
add objective "Keep binary tiny" --id obj-size
add eval "Archive under 3 MiB" --id size-eval --in obj-size --target "< 3 MiB" --value "11 MB" --result missed --proof TestSize
add feature "Active build" --id active-build --status building
add task "Ready task" --id ready-task --status claimed
add task "Noted task" --id noted-task --note "check copy"
plan stuck-work active-build ready-task noted-task --in ship
`, "batch")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "initial store")

	assertHaltedAndMissedSummary(t, p)
	assertHaltedAndMissedLists(t, p)
}

func assertHaltedAndMissedSummary(t *testing.T, p *project) {
	t.Helper()
	sum := p.pmoOK("summary")
	if !strings.Contains(sum, "attention: 1 halted, 1 missed eval, 1 building, 1 claimed, 2 noted (run "+stageList+" && "+evalList+" && "+noteList+")") {
		t.Fatalf("summary attention line unexpected:\n%s", sum)
	}
	var sumJSON struct {
		Scopes []struct {
			Attention *struct {
				Halted      int `json:"halted"`
				MissedEvals int `json:"missed_evals"`
				Building    int `json:"building"`
				Claimed     int `json:"claimed"`
				Noted       int `json:"noted"`
			} `json:"attention"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("summary", "--json")), &sumJSON); err != nil {
		t.Fatal(err)
	}
	att := sumJSON.Scopes[0].Attention
	if att == nil || att.Halted != 1 || att.MissedEvals != 1 || att.Building != 1 || att.Claimed != 1 || att.Noted != 2 {
		t.Fatalf("summary --json attention = %+v", att)
	}
}

func assertHaltedAndMissedLists(t *testing.T, p *project) {
	t.Helper()
	today := time.Now().Format(time.DateOnly)
	want := "status: building (1)\n" +
		"  active-build  2  building  -  feature  Active build  stage_since=" + today + "  note=-\n" +
		"status: claimed (1)\n" +
		"  ready-task  1  claimed  -  task  Ready task  stage_since=" + today + "  note=-\n" +
		"status: halted (1)\n" +
		"  stuck-work  1  halted  -  feature  Stuck work  stage_since=" + today + "  note=binary hit 11 MB\n" +
		"size-eval  -  -  -  eval  Archive under 3 MiB\n" +
		"stuck-work  1  halted  -  feature  Stuck work  note=binary hit 11 MB\n" +
		"noted-task  2  idea  -  task  Noted task  note=check copy\n"
	if got := runLine(t, p, attentionCommands(t, p.pmoOK("summary"))[0]).out; got != want {
		t.Fatalf("the lists of the attention line:\n%s\nwant:\n%s", got, want)
	}
}
