package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTheUnplannedAreOpenWorkThatNoCheckpointOwns(t *testing.T) {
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
	gotAll := p.pmoOK("list", "--schedulable", "true", "--owner", ":none")
	wantAll(t, gotAll, "loose-child", "follow-task", "floating-gap", "floating-bug", "closed-loose")
	for _, excluded := range []string{"container", "scheduled-child", "mockup", "keep-simple", "alpha"} {
		if strings.Contains(gotAll, excluded) {
			t.Errorf("the unplanned included %q:\n%s", excluded, gotAll)
		}
	}

	gotOpen := p.pmoOK(unplannedList...)
	if strings.Contains(gotOpen, "closed-loose") {
		t.Errorf("the open unplanned included a closed item:\n%s", gotOpen)
	}
	wantAll(t, gotOpen, "loose-child", "follow-task", "floating-gap", "floating-bug")

	// Planning a parent feature marks both it and child tasks under it as planned.
	gotInWeb := p.pmoOK(append(unplannedList, "--in", "web", "--kind", "bug,feature")...)
	wantAll(t, gotInWeb, "loose-child", "floating-bug")
	if strings.Contains(gotInWeb, "floating-gap") || strings.Contains(gotInWeb, "follow-task") {
		t.Errorf("--in web --kind bug,feature leaked items:\n%s", gotInWeb)
	}

	checkTheSummaryCountsTheUnplanned(t, p, gotOpen)

	// Scheduling an item removes it from the unplanned and decrements summary.
	p.pmoOK("plan", "loose-child", "--in", "alpha")
	afterWeb := p.pmoOK(append(unplannedList, "--in", "web")...)
	if strings.Contains(afterWeb, "loose-child") || strings.Contains(afterWeb, "follow-task") {
		t.Errorf("planned feature and child task remained unplanned:\n%s", afterWeb)
	}
	wantAll(t, afterWeb, "floating-bug")
}

// checkTheSummaryCountsTheUnplanned wants the count of the summary to match the list of the open unplanned per scope,
// and its line to name that list.
func checkTheSummaryCountsTheUnplanned(t *testing.T, p *project, gotOpen string) {
	t.Helper()
	// the line of the project counts the whole project, and the line of web the module, with --in web
	var sum struct {
		Scopes []struct {
			Module    string `json:"module"`
			Unplanned int    `json:"unplanned"`
		} `json:"scopes"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("summary", "--json")), &sum); err != nil {
		t.Fatal(err)
	}
	if len(sum.Scopes) != 2 || sum.Scopes[0].Unplanned != 4 || sum.Scopes[1].Unplanned != 3 {
		t.Fatalf("unexpected summary unplanned counts: %+v", sum.Scopes)
	}
	wantLines(t, p.pmoOK("summary"), "  unplanned in the whole project: 4 open (run pmo list --open --schedulable true --owner :none)",
		"  unplanned: 3 open (run pmo list --open --schedulable true --owner :none --in web)")
	if got := runLine(t, p, "pmo list --open --schedulable true --owner :none").out; got != gotOpen {
		t.Errorf("the line the summary names:\n%s\nwant:\n%s", got, gotOpen)
	}
}

// unplannedList is the read that replaces list --unplanned --open: the open work that a checkpoint plans and no
// checkpoint owns.
var unplannedList = []string{"list", "--open", "--schedulable", "true", "--owner", ":none"}

// TestListUnplannedIsGone pins the usage error of --unplanned, which names the list of general flags that replaces it.
func TestListUnplannedIsGone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	r := p.pmo("list", "--unplanned", "--open")
	if want := "pmo: list: --unplanned is no longer a flag; the open work that no checkpoint owns is pmo list --open --schedulable true --owner :none\n"; r.code != 2 || r.err != want {
		t.Errorf("exit %d, stderr %q", r.code, r.err)
	}
}
