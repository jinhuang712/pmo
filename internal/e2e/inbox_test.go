package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func setupInboxProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	// the store begins empty, so that the items below are work and not what a move brought in
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "the store begins")
	p.pmoInOK(`
add module "Core" --id core --path core
add checkpoint "Alpha" --id alpha --in core
add feature "Blocked goal" --id blocked-goal --in core
plan blocked-goal --in alpha
add issue "Pick cache policy" --id pick-cache --in core --class discussion --priority P0 --note "need owner verdict"
link pick-cache blocks blocked-goal
add feature "Ready feature" --id ready-feat --in core --status claimed --note "benchmark looks good"
add task "Review wording" --id review-wording --priority P1 --note "check CN copy"
add feature "Already verified" --id done-feat --status verified --proof TestDone --note "stale historical note"
add feature "Loose work" --id loose-work --priority P2
`, "batch")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "initial plan")
	return p
}

func TestInboxAndNodeNotes(t *testing.T) {
	t.Parallel()
	p := setupInboxProject(t)
	checkNoteLifecycle(t, p)
	checkInboxTextAndJSON(t, p)
	checkInboxModuleAndSince(t, p)
	checkInboxGroupDenoisingAndEvals(t)
}

func checkNoteLifecycle(t *testing.T, p *project) {
	t.Helper()
	if got := p.pmoOK("show", "review-wording"); !strings.Contains(got, "note:     check CN copy") {
		t.Errorf("show lacks note:\n%s", got)
	}
	sum := p.pmoOK("summary")
	wantAll(t, sum, "attention: 1 claimed, 2 noted (run pmo inbox)", "attention: 1 noted (run pmo inbox)")
}

func checkInboxTextAndJSON(t *testing.T, p *project) {
	t.Helper()
	txt := p.pmoOK("inbox")
	wantAll(t, txt,
		"activity:", "≤3d",
		"questions (1):", "pick-cache", "note: need owner verdict",
		"claimed (1: 1 ≤3d):", "ready-feat", "note: benchmark looks good", "(since ",
		"noted (1):", "review-wording", "note: check CN copy",
		"unplanned (4):", "loose-work",
		"recent (", "blocked-goal",
	)
	if strings.Contains(txt, "recent (7d") {
		t.Errorf("default inbox should not impose a 7d window:\n%s", txt)
	}
	if strings.Contains(txt, "done-feat") && strings.Contains(txt, "stale historical note") {
		t.Errorf("closed item note surfaced in noted bucket:\n%s", txt)
	}
	var res struct {
		Since     string
		Activity  *struct{ D3 int }
		Questions []struct{ ID, Note string }
		Claimed   []struct {
			ID, Note  string
			ChangedAt int64 `json:"changed_at"`
		}
		ClaimedAge     *struct{ D3 int } `json:"claimed_age"`
		Noted          []struct{ ID, Note string }
		UnplannedTotal int `json:"unplanned_total"`
		Recent         []struct{ ID, Event string }
	}
	if err := json.Unmarshal([]byte(p.pmoOK("inbox", "--json")), &res); err != nil {
		t.Fatal(err)
	}
	if res.Since != "" || res.Activity == nil || res.Activity.D3 == 0 || res.ClaimedAge == nil || res.ClaimedAge.D3 != 1 {
		t.Fatalf("unexpected activity/age JSON: %+v", res)
	}
	if len(res.Questions) != 1 || len(res.Claimed) != 1 || res.Claimed[0].ChangedAt <= 0 || len(res.Noted) != 1 || res.UnplannedTotal != 4 || len(res.Recent) == 0 {
		t.Fatalf("unexpected inbox JSON: %+v", res)
	}
	// Clearing the note removes it from noted while keeping the item itself intact.
	p.pmoOK("set", "review-wording", "note=")
	after := p.pmoOK("inbox")
	if strings.Contains(after, "noted (") || strings.Contains(after, "check CN copy") {
		t.Errorf("cleared note still appeared:\n%s", after)
	}
}

func checkInboxModuleAndSince(t *testing.T, p *project) {
	t.Helper()
	inCore := p.pmoOK("inbox", "--in", "core", "--since", "48h")
	wantAll(t, inCore, "activity:", "pick-cache", "ready-feat", "recent (48h,")
	if strings.Contains(inCore, "loose-work") {
		t.Errorf("inbox --in core leaked root item:\n%s", inCore)
	}
	for _, bad := range [][]string{{"inbox", "--since", "0d"}, {"inbox", "--since", "bad"}, {"inbox", "--in", "ready-feat"}} {
		if r := p.pmo(bad...); r.code == 0 {
			t.Errorf("%v should fail, got %+v", bad, r)
		}
	}
}

func checkInboxGroupDenoisingAndEvals(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Alpha" --id alpha
add eval "Fast builds" --id fast-eval --target "< 60s" --value "42s" --result met --proof TestFast
add eval "Clean checks" --id clean-eval --target "0 issues"
link alpha must-pass fast-eval
link alpha must-pass clean-eval
add feature "Container Group" --id container-group --status building
add feature "Future Child" --id future-child --in container-group --status idea
add feature "Leaf Work" --id leaf-work --status building
plan leaf-work --in alpha
`, "batch")
	sum := p.pmoOK("summary")
	wantAll(t, sum, "1 of 2 must-pass evals met", "attention: 1 building (run pmo inbox)")
	inbox := p.pmoOK("inbox")
	if strings.Contains(inbox, "container-group") || !strings.Contains(inbox, "leaf-work") {
		t.Errorf("expected container-group excluded and leaf-work kept:\n%s", inbox)
	}
}

// The text of inbox and summary shows a few items of each group, and says on its last line what it left out and the
// command that prints it all; --whole and --json hold every item.
func TestInboxAndSummaryShowAFewOfEachGroup(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	var batch strings.Builder
	batch.WriteString("add module \"Core\" --id core --path core\n")
	for i := range 12 {
		fmt.Fprintf(&batch, "add feature \"Work %02d\" --id work-%02d --in core --status building --priority P1\n", i, i)
	}
	p.pmoInOK(batch.String(), "batch")
	inbox := p.pmoOK("inbox")
	if strings.Count(inbox, "  building  feature  ") != 20 || !strings.HasSuffix(inbox, "pmo: left out: 2 of 12 building and 2 of 12 unplanned; `pmo inbox --whole` prints them all\n") {
		t.Errorf("inbox:\n%s", inbox)
	}
	summary := p.pmoOK("summary", "--in", "core")
	if strings.Count(summary, "  P1  building  ") != 5 || !strings.HasSuffix(summary, "pmo: left out: 7 of 12 open P0/P1 of Core; `pmo summary --in core --whole` prints them all\n") {
		t.Errorf("summary:\n%s", summary)
	}
	if whole := p.pmoOK("inbox", "--whole"); strings.Count(whole, "  building  feature  ") != 24 || strings.Contains(whole, "left out") {
		t.Errorf("inbox --whole:\n%s", whole)
	}
	if whole := p.pmoOK("summary", "--whole"); strings.Count(whole, "  P1  building  ") != 12 {
		t.Errorf("summary --whole:\n%s", whole)
	}
	var ib struct{ Building []struct{ ID string } }
	if err := json.Unmarshal([]byte(p.pmoOK("inbox", "--json")), &ib); err != nil || len(ib.Building) != 12 {
		t.Errorf("inbox --json: %v %d", err, len(ib.Building))
	}
}
