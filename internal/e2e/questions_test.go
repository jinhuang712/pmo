package e2e

import (
	"strings"
	"testing"
)

func TestQuestionsFollowTheNearestPlacementBeforeFiltering(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add checkpoint First --status agreed
add checkpoint Later
add checkpoint Old --status archived
add feature Parent
add task Child --in parent
plan parent --in later
plan child --in old
add issue "Check override" --class discussion
link check-override blocks child
add task Loose --in later
add issue "Check loose" --class discussion
link check-loose blocks loose
add task Inherited --in parent
add issue "Check later" --class discussion
link check-later blocks inherited
add issue "Check checkpoint" --class discussion
link check-checkpoint blocks later
`, "batch")
	for _, stage := range []string{"archived", "verified", "not-planned"} {
		p.pmoOK("set", "old", "status="+stage, "proof=review")
		out := p.pmoOK("summary")
		wantAll(t, out, "questions: 2 hold up work", "Check override — holds up child", "Check loose — holds up loose")
	}
	p.pmoOK("unlink", "old", "delivers", "child")
	wantAll(t, p.pmoOK("summary"), "questions: 1 holds up work", "Check loose — holds up loose")
	p.pmoOK("set", "first", "status=verified", "proof=review")
	wantAll(t, p.pmoOK("summary", "--json"), `"id":"check-override"`, `"id":"check-loose"`, `"id":"check-later"`, `"id":"check-checkpoint"`)
}

// What waits for the owner is a question that holds up work and that can be answered now.
func TestSummaryNamesTheQuestionsThatHoldUpWork(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Fly" --id fly
add feature "Swim" --id swim
add feature "Done" --id done --status verified --proof seen
add task "Measure" --id measure
add issue "How high" --id how-high --class discussion --priority P2
add issue "How deep" --id how-deep --class discussion
add issue "Only talk" --id only-talk --class discussion --priority P1
add issue "Put aside" --id put-aside --class discussion --status on-hold
add issue "Too early" --id too-early --class discussion
add issue "Too late" --id too-late --class discussion
add issue "Work" --id work --class todo
link how-high blocks fly
link how-high blocks swim
link how-deep blocks swim
link put-aside blocks swim
link too-early blocks swim
link measure blocks too-early
link too-late blocks done
link work blocks fly
`, "batch")
	want := "  questions: 2 hold up work:\n" +
		"    how-high  P2  How high — holds up fly, swim\n    how-deep  -  How deep — holds up swim\n  feature:"
	if got := p.pmoOK("summary"); !strings.Contains(got, want) {
		t.Errorf("summary:\n%s\nwant:\n%s", got, want)
	}
	p.pmoInOK("set how-high status=verified proof=\"the owner: very\"\nset measure status=verified proof=run\nset how-deep status=on-hold\n", "batch")
	if got, want := p.pmoOK("summary"), "  questions: 1 holds up work:\n    too-early  -  Too early — holds up swim\n"; !strings.Contains(got, want) {
		t.Errorf("summary:\n%s\nwant:\n%s", got, want)
	}
}
