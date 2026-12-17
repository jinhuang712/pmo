package e2e

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// What a checkpoint delivers stands in a box for each kind, features before stories, issues and tasks, and a bug among
// the issues. In a box the open ones come first, the soonest on top, and of the finished ones the latest.
func TestTheRoadBoxesTheWorkOfACheckpointByKind(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.git("init", "-q")
	p.pmoInOK(`
add checkpoint "First" --id first --status building
add task "A task" --id a-task
add issue "Later issue" --id later-issue --priority P2
add issue "Plain issue" --id plain-issue
add issue "Old fix" --id old-fix
add bug "New fix" --id new-fix
add bug "Soon bug" --id soon-bug --priority P0
add story "A story" --id a-story
add feature "Done feature" --id done-feature --status verified --proof TestOne
add feature "Open feature" --id open-feature --priority P3
link first delivers a-task
link first delivers later-issue
link first delivers plain-issue
link first delivers old-fix
link first delivers new-fix
link first delivers soon-bug
link first delivers a-story
link first delivers done-feature
link first delivers open-feature
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "old-fix", "status=verified", "proof=TestOld")
	p.commitAt(day(2))
	p.pmoOK("set", "new-fix", "status=verified", "proof=TestNew")
	p.commitAt(day(3))
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=roadmap")
	_, road, _ := strings.Cut(dom, `<div class="road">`)
	road, _, _ = strings.Cut(road, `class="road road-behind"`)
	var got []string
	for _, m := range regexp.MustCompile(`class="block is-work place"><h2[^>]*>.*?<span>([^<]+)</span></h2>|class="row[^"]*"[^>]* data-id="([^"]+)"`).FindAllStringSubmatch(road, -1) {
		if m[1] != "" {
			got = append(got, "["+m[1]+"]")
			continue
		}
		got = append(got, m[2])
	}
	want := "first [2 features] open-feature done-feature [1 user story] a-story [5 issues] soon-bug later-issue plain-issue new-fix old-fix [1 task] a-task"
	if s := strings.Join(got, " "); s != want {
		t.Errorf("the boxes of the road are\n%s\nwant\n%s", s, want)
	}
}
