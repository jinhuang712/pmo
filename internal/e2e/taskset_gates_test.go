package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTasksetGateOnWorkItemAndReuse(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add taskset "Search suite" --id search-suite --summary "run search tests and semantic relevance check"
add feature "Feature A" --id feat-a
add feature "Feature B" --id feat-b
add issue "Issue C" --id issue-c
link feat-a must-pass search-suite
link feat-b must-pass search-suite
link issue-c must-pass search-suite
`, "batch")

	if r := p.pmo("set", "feat-a", "status=claimed"); r.code != 0 || !strings.Contains(r.err, "required taskset(s) not yet passed for feat-a: search-suite") {
		t.Fatalf("expected taskset wake hint on claimed, got %+v", r)
	}
	if r := p.pmo("set", "feat-a", "status=verified", "proof=TestFeatA"); r.code != 0 || !strings.Contains(r.err, "pmo link feat-a must-pass search-suite result=met") {
		t.Fatalf("expected taskset wake hint on verified without pass, got %+v", r)
	}
	if r := p.pmo("set", "issue-c", "status=verified", "proof=TestIssueC"); r.code != 0 || !strings.Contains(r.err, "search-suite") {
		t.Fatalf("expected taskset wake hint on issue close, got %+v", r)
	}

	if got := p.reminders(); !strings.Contains(got, "verified while a required taskset has not passed (2): feat-a, issue-c") {
		t.Fatalf("expected check reminder for unpassed taskset, got:\n%s", got)
	}

	if !packedRun() {
		if r := p.pmo("link", "feat-a", "must-pass", "search-suite", "result=met"); r.code != 1 || !strings.Contains(r.err, "link values require format 2") {
			t.Fatalf("expected format 2 error in v1 store, got %+v", r)
		}
		p.pmoOK("upgrade")
	}

	// Pass search-suite for feat-a only; feat-b and issue-c stay unpassed independently.
	out := p.pmoOK("link", "feat-a", "must-pass", "search-suite", "result=met")
	if !strings.Contains(out, "feat-a must-pass search-suite  result=met") {
		t.Fatalf("link output unexpected: %q", out)
	}
	showOut := p.pmoOK("show", "feat-a")
	if !strings.Contains(showOut, "must-pass  search-suite") || !strings.Contains(showOut, "result=met") {
		t.Fatalf("show feat-a lacks result=met:\n%s", showOut)
	}
	var showJSON struct {
		Links []struct {
			Type      string            `json:"type"`
			Direction string            `json:"direction"`
			ID        string            `json:"id"`
			Values    map[string]string `json:"values"`
		} `json:"links"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("show", "feat-a", "--json")), &showJSON); err != nil {
		t.Fatal(err)
	}
	foundMet := false
	for _, l := range showJSON.Links {
		if l.Type == "must-pass" && l.ID == "search-suite" && l.Values["result"] == "met" {
			foundMet = true
		}
	}
	if !foundMet {
		t.Fatalf("show --json missing must-pass result=met: %+v", showJSON.Links)
	}

	if got := p.reminders(); strings.Contains(got, "feat-a") || !strings.Contains(got, "issue-c") {
		t.Fatalf("feat-a should clear while issue-c remains unpassed:\n%s", got)
	}
	if r := p.pmo("set", "feat-b", "status=claimed"); r.code != 0 || !strings.Contains(r.err, "search-suite") {
		t.Fatalf("shared taskset passing on feat-a must not satisfy feat-b: %+v", r)
	}

	// Reject bad values or results on non-must-pass links.
	if r := p.pmo("link", "feat-b", "must-pass", "search-suite", "result=bogus"); r.code != 1 {
		t.Errorf("expected refusal for invalid result value: %+v", r)
	}
	if r := p.pmo("link", "feat-a", "relates", "feat-b", "result=met"); r.code != 1 {
		t.Errorf("expected refusal for result on relates link: %+v", r)
	}

	// Clearing result restores unpassed state.
	p.pmoOK("link", "feat-a", "must-pass", "search-suite", "result=")
	if got := p.reminders(); !strings.Contains(got, "feat-a") {
		t.Fatalf("clearing result= should restore reminder on feat-a:\n%s", got)
	}
}

func TestStandingTasksetAppliesByKindAndScope(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, dir := range []string{"internal/views", "internal/cli"} {
		if err := os.MkdirAll(filepath.Join(p.dir, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if !packedRun() {
		p.pmoOK("upgrade")
	}
	base := int(time.Now().Unix()) - 2000
	p.pmoInOK(`
add checkpoint "Old release" --id old-cp --status verified --proof TestOld
add feature "Old feat" --id old-feat --status verified --proof TestOldFeat
link old-cp delivers old-feat
`, "batch")
	p.commitAt(base + 100)

	p.pmoInOK(`
add taskset "Stage README alignment" --id readme-sync --on checkpoint --summary "verify READMEs match shipped features"
add taskset "Views visual checklist" --id views-check --on feature --scope internal/views --summary "verify dashboard views"
add checkpoint "Current ship" --id cur-cp --status agreed
add feature "Views feature" --id feat-views --scope internal/views --status building
add feature "CLI feature" --id feat-cli --scope internal/cli --status building
link cur-cp delivers feat-views
link cur-cp delivers feat-cli
`, "batch")
	p.commitAt(base + 200)

	// Historical verified checkpoint must NOT be faulted retroactively by the newer standing taskset.
	if got := p.reminders(); strings.Contains(got, "old-cp") {
		t.Fatalf("standing taskset should not retroactively fault old-cp:\n%s", got)
	}

	// Closing feat-cli clears without hitting views-check; closing feat-views triggers scoped standing views-check.
	if r := p.pmo("set", "feat-cli", "status=verified", "proof=TestCLI"); r.code != 0 || strings.Contains(r.err, "views-check") {
		t.Fatalf("feat-cli should not match internal/views standing taskset: %+v", r)
	}
	if r := p.pmo("set", "feat-views", "status=claimed"); r.code != 0 || !strings.Contains(r.err, "views-check") {
		t.Fatalf("feat-views should wake scoped standing taskset views-check on claimed: %+v", r)
	}
	p.pmoOK("link", "feat-views", "must-pass", "views-check", "result=met")

	// Verifying the last delivered item in cur-cp wakes the model about cur-cp's standing readme-sync gate.
	lastWork := p.pmo("set", "feat-views", "status=verified", "proof=TestViews")
	if lastWork.code != 0 || !strings.Contains(lastWork.err, "all delivered work in cur-cp is verified") || !strings.Contains(lastWork.err, "readme-sync") {
		t.Fatalf("expected checkpoint-ready standing gate wake hint, got %+v", lastWork)
	}

	// While readme-sync is unpassed, cur-cp stays in testing and summary reports 0 of 1 tasksets passed.
	sumText := p.pmoOK("summary")
	if !strings.Contains(sumText, "testing, 2 of 2 delivered items verified, 0 of 1 tasksets passed") {
		t.Fatalf("summary unexpected while standing taskset unpassed:\n%s", sumText)
	}
	if r := p.pmo("set", "cur-cp", "status=verified", "proof=TestCur"); r.code != 0 || !strings.Contains(r.err, "readme-sync") {
		t.Fatalf("expected standing taskset hint when closing checkpoint early: %+v", r)
	}
	if got := p.reminders(); !strings.Contains(got, "verified while a required taskset has not passed (1): cur-cp") {
		t.Fatalf("expected check reminder for closed cur-cp missing standing taskset:\n%s", got)
	}

	// Recording pass on cur-cp clears the check reminder and summary shows 1 of 1 tasksets passed (after reopening or inspecting open state).
	p.pmoOK("set", "cur-cp", "status=building")
	p.pmoOK("link", "cur-cp", "must-pass", "readme-sync", "result=met")
	sumPassed := p.pmoOK("summary")
	if !strings.Contains(sumPassed, "delivery, 2 of 2 delivered items verified, 1 of 1 tasksets passed") {
		t.Fatalf("summary did not advance to delivery after taskset passed:\n%s", sumPassed)
	}
	p.pmoOK("set", "cur-cp", "status=verified", "proof=TestCur")
	if got := p.reminders(); got != "" {
		t.Fatalf("expected zero reminders after all standing tasksets passed, got:\n%s", got)
	}
}

func TestDashboardRendersTasksetGatesAndStanding(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "dashboard DOM behavior does not depend on packed store")
	p := newProject(t)
	p.pmoOK("upgrade")
	p.pmoInOK(`
add taskset "Standing release gate" --id stand-gate --on checkpoint --summary "check docs before closing"
add taskset "Explicit met gate" --id met-gate --summary "always verified"
add taskset "Explicit missed gate" --id miss-gate --summary "needs fix"
add checkpoint "Ship 1" --id ship-1 --status building
add feature "Item 1" --id item-1 --status verified --proof TestOne
link ship-1 delivers item-1
link ship-1 must-pass met-gate result=met
link ship-1 must-pass miss-gate result=missed
`, "batch")
	p.pmoOK("dashboard")
	page := filepath.Join(p.dir, "pmo.html")

	roadDOM := dumpDOM(t, page, "panel=roadmap")
	for _, want := range []string{`class="row on-trunk is-check"`, `data-id="stand-gate"`, `data-id="met-gate"`, `data-id="miss-gate"`, `standing`} {
		if !strings.Contains(roadDOM, want) {
			t.Errorf("roadmap DOM lacks %q:\n%s", want, roadDOM)
		}
	}

	tsDOM := dumpDOM(t, page, "id=stand-gate")
	for _, want := range []string{`<dt class="fact-name">Applies to</dt>`, `<code>checkpoint</code>`} {
		if !strings.Contains(tsDOM, want) {
			t.Errorf("taskset inspector lacks %q:\n%s", want, tsDOM)
		}
	}

	cpDOM := dumpDOM(t, page, "id=ship-1")
	for _, want := range []string{`must pass`, `Standing release gate`, `Explicit met gate`, `Explicit missed gate`} {
		if !strings.Contains(cpDOM, want) {
			t.Errorf("checkpoint inspector lacks %q:\n%s", want, cpDOM)
		}
	}

	setsDOM := dumpDOM(t, page, "panel=goals&view=tasksets")
	if !strings.Contains(setsDOM, `on checkpoint`) {
		t.Errorf("tasksets view lacks standing cue 'on checkpoint':\n%s", setsDOM)
	}
	// The kind is taskset, so a person reads taskset in the goals, the legend and an item, and never "task set".
	for name, dom := range map[string]string{"goals": setsDOM, "roadmap": roadDOM, "item": tsDOM, "checkpoint": cpDOM} {
		if strings.Contains(strings.ToLower(dom), "task set") {
			t.Errorf("the %s view says task set:\n%s", name, dom)
		}
	}
	_, legend, _ := strings.Cut(setsDOM, `id="legend"`)
	if !strings.Contains(legend, "taskset") {
		t.Errorf("the legend does not name the taskset symbol:\n%s", legend)
	}
}
