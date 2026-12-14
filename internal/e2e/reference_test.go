package e2e

import (
	"strings"
	"testing"
)

// referenceProject has a checkpoint that delivers a decision first, a feature and an eval that is met, a release that
// ships a design rule, and the design rule blocking the feature.
func referenceProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Cut --id cut --status agreed
add feature Export --id export --status agreed
add decision "Use CSV" --id use-csv
add eval Speed --id speed --value "2 s" --result met --proof run1
add design Rule --id rule
plan export --in cut
plan speed --in cut
add release R --id rr
link rr ships rule
link rule blocks export
`, "batch")
	return p
}

// A delivers, ships or blocks link that asks for an item to be done that is never done, such as a decision or a design
// rule, is a reference: it is never next, never a gap, never a block, and never counted, while the link stays and the
// work of the checkpoint still lists it. An eval counts when its result passes. The write that makes such a link says
// so, and check reminds of each.
func TestALinkToAnItemThatIsNeverDoneHoldsNothingBack(t *testing.T) {
	t.Parallel()
	p := referenceProject(t)
	hint := "use-csv is never done, so cut delivers use-csv holds nothing back and nothing waits for it: plan the work that leads to it, such as an issue of class discussion for a decision, and ask for an eval or a taskset with must-pass"
	if r := p.pmo("plan", "use-csv", "--in", "cut", "--first"); r.code != 0 || !strings.Contains(r.err, hint) {
		t.Errorf("plan a decision: %+v", r)
	}
	wantLines(t, p.pmoOK("list", "--checkpoint", "cut", "--titles"), "use-csv  Use CSV", "export  Export", "speed  Speed")
	sum := p.pmoOK("summary")
	if !strings.Contains(sum, "— planning, 1 of 2 delivered items verified\n") || strings.Contains(sum, "next: use-csv") {
		t.Errorf("summary:\n%s", sum)
	}
	if r := p.pmo("check", "cut"); r.code != 4 || !strings.Contains(r.out, "cut  delivers  export  Export\n") || strings.Contains(r.out, "delivers  use-csv") || strings.Contains(r.out, "delivers  speed") {
		t.Errorf("check cut: %+v", r)
	}
	if r := p.pmo("check", "rr"); r.code != 0 || !strings.HasPrefix(r.out, "rr  ready\n") {
		t.Errorf("check rr: %+v", r)
	}
	if got := p.pmo("check", "export").out; got != "export  proof  -  no proof yet\n" {
		t.Errorf("check export: %s", got)
	}
	want := "pmo: reminder: a delivers, ships or blocks link names an item that is never done, such as a decision or a design rule: pmo reads the link as a reference and holds nothing back on it (3): cut (use-csv), rule (export), rr (rule)"
	if r := p.pmo("check"); !strings.Contains(r.err+r.out, want) {
		t.Errorf("check:\n%s%s", r.out, r.err)
	}
	// An eval that the checkpoint delivers is owed until its result passes.
	p.pmoOK("set", "speed", "result=missed")
	if got := p.pmo("check", "cut").out; !strings.Contains(got, "cut  delivers  speed  Speed\n") {
		t.Errorf("check cut with the eval missed: %s", got)
	}
}
