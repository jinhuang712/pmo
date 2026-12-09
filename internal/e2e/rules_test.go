package e2e

import (
	"strings"
	"testing"
)

// An agent is told at its first look to read the rules, and one call gives it all of them.
func TestTheRulesAreReadInOneCall(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if sum := p.pmoOK("summary"); strings.Contains(sum, "--full") {
		t.Errorf("a project with no rule is told to read them:\n%s", sum)
	}
	p.write("rule.md", "Green is done.\n")
	p.pmoInOK(`
add design "Colour has a meaning" --summary "it says a stage" --body @rule.md
add design "Names are short"
add decision "One file"
`, "batch")
	wantLines(t, p.pmoOK("summary"), "  design: 2 to follow, best read in full before any work: pmo tree design --full")
	want := "1 Colour has a meaning — it says a stage  [colour-has-a-meaning]\n\nGreen is done.\n\n2 Names are short  [names-are-short]\n"
	if got := p.pmoOK("tree", "design", "--full"); got != want {
		t.Errorf("tree design --full:\n%s", got)
	}
	if got := p.pmoOK("tree", "design"); strings.Contains(got, "Green is done.") {
		t.Errorf("tree design prints a body:\n%s", got)
	}
	if got := p.pmoOK("--json", "tree", "design", "--full"); !strings.Contains(got, `"body":"Green is done."`) {
		t.Errorf("the JSON lacks the body:\n%s", got)
	}
}
