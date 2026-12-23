package e2e

import (
	"strings"
	"testing"
)

const (
	noteWaitCue  = "a note holds nothing up and the summary does not show it"
	haltWaitCue  = "halted item has no note — if it waits for a person"
	claimWaitCue = "if only a person can prove it"
	waitCommands = `pmo add issue "<what they must do>" --class discussion --id <new> && pmo link <new> blocks `
)

// Work that is claimed or gets a note while nothing blocks it may wait for a person in words alone. The hint then
// gives the two commands that put the wait where the summary names it, and it stays away wherever that cannot be so.
func TestAWaitToldInWordsSaysHowToRecordIt(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Tray" --id tray --status building
add feature "Held" --id held --status building
add task "Loose" --id loose --status building
add feature "Paused" --id paused --status on-hold
add feature "Stuck" --id stuck --status building
add feature "Silent" --id silent --status building
add screen "Panel" --id panel --status building
add feature "Closed" --id closed --status verified --proof seen
add design "A rule" --id a-rule
add issue "Look at it" --id look --class discussion
link look blocks held
`, "batch")
	for _, tc := range []struct {
		name string
		args []string
		cue  string // "" when no hint speaks of a wait
	}{
		{"a note on started work", []string{"set", "tray", "note=waits for a look"}, noteWaitCue},
		{"the same note again", []string{"set", "tray", "note=waits for a look"}, ""},
		{"a note taken away", []string{"set", "tray", "note="}, ""},
		{"a claim", []string{"set", "tray", "status=claimed"}, claimWaitCue},
		{"a claim said twice", []string{"set", "tray", "status=claimed"}, ""},
		{"a note and a stage in one command", []string{"set", "loose", "status=agreed", "note=needs a machine"}, noteWaitCue},
		{"halted by nothing that the plan names", []string{"set", "stuck", "status=halted", "note=no machine"}, noteWaitCue},
		{"halted without a word", []string{"set", "silent", "status=halted"}, haltWaitCue},
		{"a claim of a screen, which waits for a look", []string{"set", "panel", "status=claimed"}, claimWaitCue},
		{"a note on a screen", []string{"set", "panel", "note=waits for a look"}, noteWaitCue},
		{"work that is added with a note", []string{"add", "task", "New", "--id", "new-task", "--note", "waits for a look"}, ""},
		{"a field that tells no wait", []string{"set", "tray", "priority=P1"}, ""},
		{"a note on work that a question blocks", []string{"set", "held", "note=waits for a look"}, ""},
		{"a claim of work that a question blocks", []string{"set", "held", "status=claimed"}, ""},
		{"work halted while a question blocks it", []string{"set", "held", "status=halted", "note="}, ""},
		{"a note on the question itself", []string{"set", "look", "note=asked on Monday"}, ""},
		{"a note on work put on hold", []string{"set", "paused", "note=after the release"}, ""},
		{"a note on closed work", []string{"set", "closed", "note=seen twice"}, ""},
		{"a note on a rule", []string{"set", "a-rule", "note=ask again"}, ""},
	} {
		r := p.pmo(tc.args...)
		if r.code != 0 || strings.Contains(r.err, waitCommands) != (tc.cue != "") || !strings.Contains(r.err, tc.cue) {
			t.Errorf("%s: want the cue %q, got %+v", tc.name, tc.cue, r)
		}
		if tc.cue != "" && !strings.Contains(r.err, waitCommands+tc.args[1]) {
			t.Errorf("%s: the commands do not name the item: %q", tc.name, r.err)
		}
	}
}

// A batch is judged by what it leaves, so a wait recorded in the same batch needs no hint.
func TestABatchThatRecordsTheWaitGetsNoHintOfIt(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.add("feature", "Tray", "--id", "tray", "--status", "building")
	told := `set tray note="waits for a look"` + "\n"
	recorded := told + `add issue "Look at it" --id look --class discussion` + "\nlink look blocks tray\n"
	if r := p.pmoIn(recorded, "batch"); r.code != 0 || strings.Contains(r.err, waitCommands) {
		t.Errorf("a wait that the batch records still has the hint: %+v", r)
	}
	p.pmoOK("unlink", "look", "blocks", "tray")
	if r := p.pmoIn(strings.Replace(told, "a look", "two looks", 1), "batch"); r.code != 0 || !strings.Contains(r.err, waitCommands+"tray") {
		t.Errorf("a wait that a batch only tells has no hint: %+v", r)
	}
}

// The commands of the hint, run as they are printed, make the summary name the wait and go on to other work.
func TestTheCommandsOfTheWaitHintReachTheSummary(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint "First" --id first --status building
add feature "Tray" --id tray --status building
add feature "Ledger" --id ledger --status agreed
plan tray --in first --first
plan ledger --in first --after tray
`, "batch")
	wantAll(t, p.pmoOK("summary"), "next: tray")
	hint := p.pmo("set", "tray", "status=claimed", "note=waits for a look").err
	_, cmds, ok := strings.Cut(strings.TrimSpace(hint), "you cannot reach): ")
	if !ok {
		t.Fatalf("the claim gives no commands: %q", hint)
	}
	cmds = strings.NewReplacer("<what they must do>", "Look at the tray", "<new>", "look").Replace(cmds)
	for cmd := range strings.SplitSeq(cmds, " && ") {
		if r := runLine(t, p, cmd); r.code != 0 {
			t.Fatalf("%s: %+v", cmd, r)
		}
	}
	wantAll(t, p.pmoOK("summary"), "next: ledger", "questions: 1 holds up work:", "Look at the tray — holds up tray")
}

// The list of the notes is where old waits are read. It says how to record one while a note is on open work.
func TestTheListOfNotesSaysHowToRecordAWait(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Closed" --id closed --status verified --proof seen --note "seen twice"
add issue "Look at it" --id look --class discussion --note "asked on Monday"
`, "batch")
	const settled = "pmo: hint: clear resolved notes with pmo set <id> note="
	if r := p.pmo("list", "--note", ":any"); r.err != settled+"\n" {
		t.Errorf("no note is on work that could wait, and the hint is %q", r.err)
	}
	p.add("feature", "Tray", "--id", "tray", "--status", "building", "--note", "waits for a look")
	if r := p.pmo("list", "--note", ":any"); r.err != settled+"; for one that tells of a wait for a person: "+waitCommands+"<id>\n" {
		t.Errorf("a note is on open work, and the hint is %q", r.err)
	}
}
