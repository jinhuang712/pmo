package e2e

import (
	"strings"
	"testing"
)

// guessProject is a project with two modules and an item of each kind that the guesses of agents name.
func guessProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`add module "Models" --id models --path models
add module "Runtime" --id runtime --path runtime
add module "Desktop" --id desktop --path desktop
add checkpoint "Ship one" --id ship-1 --in models
add milestone "First light" --id light --in models
add release "v1" --id v1 --in models
add feature "Talk" --id talk --in models --status agreed
add feature "Run" --id run --in runtime --status building
add screen "Panel" --id panel --in desktop
add issue "Slow" --id slow --in runtime --status agreed
add bug "Crash" --id crash --in runtime
add decision "Use Go" --id use-go --in desktop
add eval "Fast" --id fast --in models
add taskset "Review" --id review --in models
add story "First run" --id first-run --in desktop
add doc "Guide" --id guide --path GUIDE.md
add section "Start" --id guide-start --in guide
`, "batch")
	return p
}

// takenGuesses are the guesses that have one meaning, with a part of what each prints.
var takenGuesses = []struct {
	args []string
	want string // a part of stdout
}{
	{[]string{"tree", "roadmap"}, "Ship one"},                                                               // 1
	{[]string{"tree", "roadmap", "--in", "models"}, "First light"},                                          // 2
	{[]string{"tree", "roadmap", "--open"}, "v1"},                                                           // 3
	{[]string{"tree", "road"}, "First light"},                                                               // 4
	{[]string{"tree", "checkpoint", "--open"}, "Ship one"},                                                  // 5
	{[]string{"tree", "--open"}, "Run"},                                                                     // 6
	{[]string{"tree", "milestone", "--open"}, "First light"},                                                // 7
	{[]string{"tree", "screen", "--module", "desktop"}, "Panel"},                                            // 8
	{[]string{"tree", "--kind", "feature"}, "Talk"},                                                         // 9
	{[]string{"list", "decision"}, "use-go"},                                                                // 10
	{[]string{"list", "decision", "--open"}, ""},                                                            // 11
	{[]string{"list", "milestone"}, "light"},                                                                // 12
	{[]string{"list", "checkpoint"}, "ship-1"},                                                              // 13
	{[]string{"list", "--open", "bug"}, "crash"},                                                            // 14
	{[]string{"list", "--open", "issue"}, "slow"},                                                           // 15
	{[]string{"list", "screen"}, "panel"},                                                                   // 16
	{[]string{"list", "eval"}, "fast"},                                                                      // 17
	{[]string{"list", "taskset"}, "review"},                                                                 // 18
	{[]string{"list", "story"}, "first-run"},                                                                // 19
	{[]string{"list", "release", "--quiet"}, "v1"},                                                          // 20
	{[]string{"list", "issue"}, "slow"},                                                                     // 21
	{[]string{"list", "bug"}, "crash"},                                                                      // 22
	{[]string{"list", "decision", "--in", "desktop"}, "use-go"},                                             // 23
	{[]string{"list", "--kind", "issue", "--status", "open"}, "slow"},                                       // 24
	{[]string{"list", "--kind", "feature", "--in", "models,runtime", "--status", "agreed,building"}, "run"}, // 25
	{[]string{"set", "talk", "--status", "claimed"}, "claimed"},                                             // 26
	{[]string{"set", "talk", "--status", "verified", "--proof", "TestTalk"}, "verified"},                    // 27
	{[]string{"set", "slow", "--status", "agreed", "--priority", "P2", "--class", "todo"}, "agreed"},        // 28
	{[]string{"set", "slow", "title", "Slow at start"}, "Slow at start"},                                    // 29
	{[]string{"link", "slow", "shaped-by", "use-go"}, "use-go shapes slow"},                                 // 30
	{[]string{"set", "crash", "parent=models"}, "crash  1  Crash"},                                          // 31
	{[]string{"--version"}, "pmo "},                                                                         // 32
	{[]string{"-v"}, " formats "},                                                                           // 33
}

// The 32 guesses at the shape of a command that agents of three hosts made on a project that uses pmo, which all
// failed in 0.1.10, and the 5 of its second study, which failed in 0.1.11. Each is taken when it has one meaning, and
// refused with the form that pmo takes when it has more.
func TestGuessedCommandShapes(t *testing.T) {
	t.Parallel()
	p := guessProject(t).inProcess()
	for i, tc := range takenGuesses {
		r := p.pmo(tc.args...)
		if r.code != 0 || !strings.Contains(r.out, tc.want) {
			t.Errorf("%d %v: exit %d\n%s%s", i+1, tc.args, r.code, r.out, r.err)
		}
	}
	if got := p.pmoOK("list", "--kind", "feature", "--in", "models,runtime", "--titles"); got != "talk  Talk\nrun  Run\n" {
		t.Errorf("--in with two modules:\n%s", got)
	}
	if !strings.Contains(p.pmoOK("show", "use-go"), "shapes  slow") {
		t.Error("shaped-by did not link use-go shapes slow")
	}
	if !strings.Contains(p.pmoOK("tree", "models", "--titles"), "Crash") {
		t.Error("parent= did not move crash under models")
	}
	refused := []struct {
		args []string
		code int
		want string // a part of stderr that names the right form
	}{
		{[]string{"list", "--kind", "issue,bug", "--status", "agreed,proposed,in_progress,claimed"}, 1, "pmo says idea (not agreed yet) or agreed"}, // 34
		{[]string{"list", "--kind", "feature", "--status", "draft"}, 1, "pmo says idea (not agreed yet) or specced"},                                // 35
		{[]string{"set", "slow", "parent=models", "title=Slower"}, 2, "run `pmo move slow --in models`"},                                            // 36
		{[]string{"link", "slow", "refers", "use-go"}, 2, "[[use-go]] in its body, which `pmo edit slow"},                                           // 37
	}
	for i, tc := range refused {
		r := p.pmo(tc.args...)
		if r.code != tc.code || !strings.Contains(r.err, tc.want) {
			t.Errorf("%d %v: exit %d %q", len(takenGuesses)+i+1, tc.args, r.code, r.err)
		}
	}
}

// A guess with no meaning in pmo still fails, and says what pmo takes.
func TestGuessesWithNoMeaningFailAndNameTheForm(t *testing.T) {
	t.Parallel()
	p := guessProject(t).inProcess()
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"tree", "question"}, 2, `"question" is neither a kind (`},
		{[]string{"list", "nonsense"}, 2, "--in <id> keeps what is under an item"},
		{[]string{"set", "slow", "status=done"}, 1, "claimed (said to be done) or verified (proven)"},
		{[]string{"tree", "feature", "slow", "crash"}, 2, "at most one ID"},
	} {
		if r := p.pmo(tc.args...); r.code != tc.code || !strings.Contains(r.err, tc.want) {
			t.Errorf("%v: exit %d %q", tc.args, r.code, r.err)
		}
	}
	// a tree of an item by its ID is its branch, and in_progress is building, and p1 is P1
	if got := p.pmoOK("tree", "guide", "--titles"); !strings.Contains(got, "Start") {
		t.Errorf("tree guide:\n%s", got)
	}
	if got := p.pmoOK("set", "crash", "status=in_progress", "priority=p1"); got != "crash  building  Crash\n" {
		t.Errorf("set in_progress:\n%s", got)
	}
}
