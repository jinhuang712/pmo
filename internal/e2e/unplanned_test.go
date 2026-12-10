package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestUnplannedItemsQuery(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module "Web" --path web --id web
add checkpoint "Alpha" --id alpha --in web
add feature "Container" --id container --in web
add feature "Scheduled child" --id scheduled-child --in container
add feature "Loose child" --id loose-child --in container
add feature "Closed loose" --id closed-loose --status not-planned
add issue "Floating gap" --id floating-gap --priority P1
add bug "Floating bug" --id floating-bug --in web --priority P0
add task "Follow-up task" --id follow-task --in loose-child
add screen "Mockup" --id mockup
add design "Keep it simple" --id keep-simple
plan scheduled-child --in alpha
`, "batch")

	// Parent feature group, scheduled child, screen, design and checkpoint are excluded; closed loose stays unless --open.
	gotAll := p.pmoOK("list", "--unplanned")
	wantAll(t, gotAll, "loose-child", "follow-task", "floating-gap", "floating-bug", "closed-loose")
	for _, excluded := range []string{"container", "scheduled-child", "mockup", "keep-simple", "alpha"} {
		if strings.Contains(gotAll, excluded) {
			t.Errorf("list --unplanned included %q:\n%s", excluded, gotAll)
		}
	}

	gotOpen := p.pmoOK("list", "--unplanned", "--open")
	if strings.Contains(gotOpen, "closed-loose") {
		t.Errorf("list --unplanned --open included closed item:\n%s", gotOpen)
	}
	wantAll(t, gotOpen, "loose-child", "follow-task", "floating-gap", "floating-bug")

	// Planning a parent feature marks both it and child tasks under it as planned.
	gotInWeb := p.pmoOK("list", "--unplanned", "--open", "--in", "web", "--kind", "bug,feature")
	wantAll(t, gotInWeb, "loose-child", "floating-bug")
	if strings.Contains(gotInWeb, "floating-gap") || strings.Contains(gotInWeb, "follow-task") {
		t.Errorf("--in web --kind bug,feature leaked items:\n%s", gotInWeb)
	}

	// summary count matches `pmo list --unplanned --open` per scope.
	var sum struct {
		Scopes []struct {
			Module    string `json:"module"`
			Unplanned int    `json:"unplanned"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("summary", "--json")), &sum); err != nil {
		t.Fatal(err)
	}
	if len(sum.Scopes) != 2 || sum.Scopes[0].Unplanned != 1 || sum.Scopes[1].Unplanned != 3 {
		t.Fatalf("unexpected summary unplanned counts: %+v", sum.Scopes)
	}
	sumText := p.pmoOK("summary")
	wantLines(t, sumText, "  unplanned: 1 open", "  unplanned: 3 open")

	// Scheduling an item removes it from --unplanned and decrements summary.
	p.pmoOK("plan", "loose-child", "--in", "alpha")
	afterWeb := p.pmoOK("list", "--unplanned", "--open", "--in", "web")
	if strings.Contains(afterWeb, "loose-child") || strings.Contains(afterWeb, "follow-task") {
		t.Errorf("planned feature and child task remained unplanned:\n%s", afterWeb)
	}
	wantAll(t, afterWeb, "floating-bug")

	if r := p.pmo("list", "--unplanned", "--checkpoint", "alpha"); r.code != 2 {
		t.Errorf("conflicting --unplanned and --checkpoint: exit %d stderr %q", r.code, r.err)
	}
}
