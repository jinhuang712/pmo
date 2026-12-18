package e2e

import (
	"slices"
	"testing"
	"time"
)

// A move into pmo brings every item in with its first commit, which is no change of any of them: the recent changes
// name only what a later commit moved, the ages by change put the rest in a group of their own, and the work building
// since the first commit sorts before the work that came to building since.
func TestAMoveIntoPmoIsNoChangeOfTheItemsItBrings(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	now := int(time.Now().Unix())
	p.pmoInOK(`
add task "Built before" --id built-before --status building
add task "Second" --id second
add task "Third" --id third
add task "Fourth" --id fourth
add task "Fifth" --id fifth
`, "batch")
	p.commitAt(now - recentActiveDays*secondsPerDay)
	p.pmoOK("set", "second", "status=building")
	p.commitAt(now - secondsPerDay)
	if got := firstWords(p.pmoOK("list", "--changed", "7d", "--titles")); !slices.Equal(got, []string{"second"}) {
		t.Errorf("changed in the last week: %v, want only the moved one", got)
	}
	if got := p.pmoOK("list", "--by", "changed", "--count"); got != "changed: ≤3d (1)\nchanged: since the first commit (4)\n" {
		t.Errorf("ages by change:\n%s", got)
	}
	if got := firstWords(p.pmoOK("list", "--status", "building", "--sort", "stage_since", "--titles")); !slices.Equal(got, []string{"built-before", "second"}) {
		t.Errorf("building, oldest first: %v", got)
	}
	if got := firstWords(p.pmoOK("list", "--status", "building", "--sort", "-stage_since", "--titles")); !slices.Equal(got, []string{"second", "built-before"}) {
		t.Errorf("building, newest first: %v", got)
	}
}

// Outside git pmo has no times at all: every time is absent, prints -, sorts last either way and goes in the group -.
func TestOutsideGitNoItemHasATime(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.pmoOK("init")
	p.add("task", "One", "--id", "one", "--status", "building")
	p.add("task", "Two", "--id", "two")
	if got := p.pmoOK("list", "--titles", "--sort", "-changed", "--select", "changed,stage_since"); got != "one  One  changed=-  stage_since=-\ntwo  Two  changed=-  stage_since=-\n" {
		t.Errorf("text:\n%s", got)
	}
	if got := p.pmoOK("list", "--by", "stage_since", "--count"); got != "stage_since: - (2)\n" {
		t.Errorf("groups:\n%s", got)
	}
	if got := p.pmoOK("list", "--sort", "id", "--json", "--select", "id,changed,stage_since"); got != `[{"id":"one"},{"id":"two"}]`+"\n" {
		t.Errorf("JSON: %s", got)
	}
	if got := firstWords(p.pmoOK("list", "--changed", ":none", "--titles")); !slices.Equal(got, []string{"one", "two"}) {
		t.Errorf(":none: %v", got)
	}
}
