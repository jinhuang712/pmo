package e2e

import (
	"path/filepath"
	"strings"
	"testing"
)

// Grouped by checkpoint, the dashboard puts an item where list --checkpoint --subwork does: under the checkpoints that
// deliver it, else under those of the item it sits under. A child planned on its own leaves the group of its parent,
// and the child of an item that two checkpoints deliver is in the group of each, so that neither hides the other.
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
plan ff --in c1
plan own --in c3
link c2 delivers ff
`, "batch")
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "panel=tasks&group=checkpoint")
	body, _, _ := strings.Cut(dom, `<script id="pmo-data"`)
	groups := map[string]string{}
	for _, part := range strings.Split(body, `<h2 class="head place">`)[1:] {
		_, named, _ := strings.Cut(part, `checkpoint: </span>`)
		title, rows, _ := strings.Cut(named, "</span>")
		groups[title] = rows
	}
	for title, want := range map[string][]string{"First stop": {"tt"}, "Second stop": {"tt"}, "Third stop": {"own"}} {
		for _, id := range []string{"tt", "own"} {
			has := strings.Contains(groups[title], `data-id="`+id+`"`)
			if has != (id == want[0]) {
				t.Errorf("group %s: %s is there: %v, want %v:\n%s", title, id, has, !has, groups[title])
			}
		}
	}
}
