package e2e

import (
	"strings"
	"testing"
)

// What waits for the owner is a question that holds up work and that can be answered now.
func TestSummaryNamesTheQuestionsThatHoldUpWork(t *testing.T) {
	t.Parallel()
	p := newProject(t)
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
