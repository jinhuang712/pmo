package e2e

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Grouped by checkpoint, the dashboard puts an item where list --checkpoint --subwork does: under the checkpoints that
// deliver it, else under those of the item it sits under. A child planned on its own leaves the group of its parent,
// and the child of an item that two checkpoints deliver is in the group of each, so that neither hides the other. An
// item that only blocks a checkpoint, and its child, are unplanned, as list --unplanned says, and stand under none.
func TestTheDashboardGroupsWorkUnderEveryCheckpointThatOwnsIt(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First stop" --id c1
add checkpoint "Second stop" --id c2
add checkpoint "Third stop" --id c3
add feature "Export" --id ff
add task "Quote titles" --id tt --in ff
add task "Own place" --id own --in ff
add task "Blocker" --id bk
add task "Under the blocker" --id ub --in bk
link bk blocks c1
plan ff --in c1
plan own --in c3
link c2 delivers ff
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=tasks&group=checkpoint")
	body, _, _ := strings.Cut(dom, `<script id="pmo-data"`)
	groups := map[string]string{}
	for _, part := range strings.Split(body, `<h2 class="head place">`)[1:] {
		head, rows, _ := strings.Cut(part, "</h2>") // a checkpoint's head ends "checkpoint: <title>", and the last is "No checkpoint"
		head = tags.ReplaceAllString(head, "")
		if _, title, ok := strings.Cut(head, "checkpoint: "); ok {
			head = title
		}
		groups[head] = rows
	}
	for title, want := range map[string][]string{"First stop": {"tt"}, "Second stop": {"tt"}, "Third stop": {"own"}, "No checkpoint": {"bk", "ub"}} {
		for _, id := range []string{"tt", "own", "bk", "ub"} {
			has := strings.Contains(groups[title], `data-id="`+id+`"`)
			if has != slices.Contains(want, id) {
				t.Errorf("group %s: %s is there: %v, want %v:\n%s", title, id, has, !has, groups[title])
			}
		}
	}
	if got := p.pmoOK("list", "--unplanned", "--open", "--titles"); !strings.Contains(got, "bk  Blocker") || !strings.Contains(got, "ub  Under the blocker") {
		t.Errorf("list --unplanned does not name what the page puts under no checkpoint:\n%s", got)
	}
}

var tags = regexp.MustCompile(`<[^>]*>`)
