package e2e

import (
	"strings"
	"testing"
)

func TestConfirmSharedMeasurement(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`add checkpoint First --status building
add feature Sample --status verified --proof Inspected
link first delivers sample
add eval Speed --class threshold --target 100ms --value 50ms --result met --proof run-one
link first must-pass speed
set first status=verified proof=Reviewed
`, "batch")
	p.commitAt(day(1))
	p.pmoInOK(`add checkpoint Second --status building
add feature Product --status verified --proof Inspected
link second delivers product
link second waits-for first
link second must-pass speed
`, "batch")
	p.commitAt(day(2))
	wantAll(t, p.pmoOK("summary"), "testing,", "0 of 1 must-pass evals met")
	verifyEvalCLI(t, p, evalExpect{"second", 4, "not confirmed for this checkpoint", "50ms (met) [target 100ms] [proof run-one]"})
	got := deliveryCheck(t, p, "second", 4)
	if len(got.Gaps) != 1 || got.Gaps[0].ID != "speed" || got.Evidence[0].Accepted != nil {
		t.Fatalf("the second checkpoint inherited the first run: %+v", got)
	}
	if !packedRun() {
		if r := p.pmo("link", "second", "must-pass", "speed", "result=met"); r.code != 1 || !strings.Contains(r.err, "format 2") {
			t.Fatalf("legacy format cannot store a confirmation: %+v", r)
		}
		p.pmoOK("upgrade")
		p.pmoOK("dashboard")
		wantAll(t, paneGroups(t, p, "second"), "evals to pass", "not confirmed for this checkpoint", "run-one")
	}
	p.pmoOK("link", "second", "must-pass", "speed", "result=met")
	p.pmoOK("set", "speed", "summary=Clarify the description")
	wantAll(t, p.pmoOK("summary"), "delivery,", "1 of 1 must-pass evals met")
	deliveryCheck(t, p, "second", 0)
	p.pmoOK("set", "speed", "value=60ms", "result=met", "proof=run-two")
	verifyEvalCLI(t, p, evalExpect{"second", 4, "not confirmed for this checkpoint", "run-two"})
	verifyEvalCLI(t, p, evalExpect{"first", 0, "accepted: 50ms (met) [proof run-one]", "now: 60ms (met) [proof run-two]"})
	p.pmoOK("set", "speed", "proof=")
	p.pmoOK("link", "second", "must-pass", "speed", "result=met")
	deliveryCheck(t, p, "second", 4)
	p.pmoInOK("set speed value=45ms result=met proof=run-three\nlink second must-pass speed result=met\nset first status=building\n", "batch")
	if r := deliveryCheck(t, p, "second", 4); len(r.Gaps) != 1 || r.Gaps[0].ID != "first" {
		t.Fatalf("reopening the prerequisite changed the wrong condition: %+v", r.Gaps)
	}
	verifyEvalCLI(t, p, evalExpect{"first", 4, "not confirmed for this checkpoint", "run-three"})
}

func TestSharedMeasurementNeedsConfirmationAtClosure(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "the fixture uses packed stores directly")
	p := newPackedProject(t)
	p.pmoInOK(`add checkpoint First
add checkpoint Second
add eval Speed --class threshold --target 100ms --value 50ms --result met --proof run-one
link first must-pass speed
link second must-pass speed
set first status=verified proof=Reviewed
set speed proof=
link second must-pass speed result=met
set second status=verified proof=Reviewed
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "speed", "proof=run-two")
	for _, cp := range []string{"first", "second"} {
		verifyEvalCLI(t, p, evalExpect{cp, 4, "not confirmed for this checkpoint", "run-two"})
		deliveryCheck(t, p, cp, 4)
	}
	p.pmoInOK("set second status=building\nlink second must-pass speed result=met\nset second status=verified proof=Reviewed\n", "batch")
	p.pmoOK("check", "second")
}

func TestSharedMeasurementMergeKeepsTheReviewedRun(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "the fixture uses packed stores directly")
	p := newPackedProject(t)
	p.pmoInOK(`add checkpoint First
add checkpoint Second
add eval Speed --class measure --value 50ms --proof run-one
link first must-pass speed
link second must-pass speed
`, "batch")
	p.commitAt(day(1))
	main := strings.TrimSpace(p.git("branch", "--show-current"))
	p.git("checkout", "-qb", "confirm")
	p.pmoOK("link", "second", "must-pass", "speed", "result=met")
	p.pmoOK("check", "second")
	p.commitAt(day(2))
	p.git("checkout", "-q", main)
	p.pmoOK("set", "speed", "proof=run-two")
	p.commitAt(day(3))
	p.git("merge", "--no-edit", "confirm")
	verifyEvalCLI(t, p, evalExpect{"second", 4, "not confirmed for this checkpoint", "run-two"})
	p.pmoOK("link", "second", "must-pass", "speed", "result=met")
	p.pmoOK("check", "second")
}
