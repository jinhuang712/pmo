package e2e

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Read the counts and direct conditions. Neither the related work nor
// references elsewhere in the page should satisfy these assertions.
func dashboardFacts(t *testing.T, p *project, id string) string {
	t.Helper()
	p.pmoOK("dashboard")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "id="+id)
	_, rest, ok := strings.Cut(dom, `<dl class="facts road-facts">`)
	if !ok {
		t.Fatalf("no progress facts for %s", id)
	}
	facts, tail, _ := strings.Cut(rest, "</dl>")
	if strings.HasPrefix(tail, `<section class="delivery-assessment"`) {
		direct, _, _ := strings.Cut(tail, "</section>")
		direct, _, _ = strings.Cut(direct, "<details")
		facts += direct
	}
	// Icon tooltips do not contribute to the visible row label.
	visible := regexp.MustCompile(`<title>[^<]*</title>`).ReplaceAllString(facts, "")
	return strings.Join(strings.Fields(tags.ReplaceAllString(visible, " ")), " ")
}

func TestReleaseProgressAndPublication(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Format --id format --status verified --proof "Reviewed"
add checkpoint Export --id export --status building
add release Edition --id edition --status agreed
add eval Offline --id offline --result missed --value broken --proof "Trial"
add eval Timing --id timing --result missed --value slow --proof "Trial"
link edition waits-for format
link edition ships export
link edition must-pass offline
link edition watches timing
`, "batch")
	p.commitAt(day(1))
	facts := dashboardFacts(t, p, "edition")
	wantAll(t, facts, "not out yet", "Contents verified 0 of 1", "Other prerequisites 1 of 1",
		"Checks passed 0 of 1", "Failed evaluation Offline", "Unfinished checkpoint 2 Export")
	if strings.Contains(facts, "Timing") || strings.Contains(facts, "delivery") {
		t.Fatal(facts)
	}
	p.pmoOK("set", "offline", "result=met", "value=works", "proof=Retest")
	wantAll(t, dashboardFacts(t, p, "edition"), "Checks passed 1 of 1", "Unfinished checkpoint 2 Export")
	p.pmoOK("set", "export", "status=verified", "proof=Tested manually")
	p.commitAt(day(2))
	deliveryCheck(t, p, "edition", 0)
	wantAll(t, dashboardFacts(t, p, "edition"), "not out yet", "No outstanding conditions")
	p.pmoOK("set", "edition", "status=verified", "proof=Published")
	p.commitAt(day(3))
	p.pmoOK("set", "offline", "result=missed", "value=broken", "proof=Regression")
	deliveryCheck(t, p, "edition", 4)
	wantAll(t, dashboardFacts(t, p, "edition"), "Status out", "Failed evaluation Offline", "Proof Published")
	p.pmoOK("set", "edition", "status=archived")
	wantAll(t, dashboardFacts(t, p, "edition"), "Status archived")
	wantAll(t, dashboardFacts(t, p, "export"), "Phase delivery")
}

func TestWaveAndDirectPrerequisites(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module Reports --id reports --path reports
add checkpoint Upstream --id upstream --in reports --status building
add checkpoint Export --id export --in reports --status verified --proof "Exported"
add checkpoint Former --id former --in reports --status archived
add checkpoint Root --id root --status verified --proof "Done"
add milestone Gate --id gate --status agreed
link gate waits-for export
link gate waits-for former
link export waits-for upstream
`, "batch")
	wantAll(t, dashboardFacts(t, p, "gate"), "Direct prerequisites 2 of 2", "Wave checkpoints 2 of 3")
	p.pmoOK("link", "gate", "waits-for", "upstream")
	wantAll(t, dashboardFacts(t, p, "gate"), "Direct prerequisites 2 of 3")
	p.pmoOK("set", "upstream", "status=not-planned")
	wantAll(t, dashboardFacts(t, p, "gate"), "Direct prerequisites 2 of 2")
	dom := dumpDOM(t, filepath.Join(p.dir, "pmo.html"), "")
	wantAll(t, dom, `class="gate-count">2/2<`)
}

func TestReleaseProgressCountsEachRequirementInScope(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add release Edition --id edition
add checkpoint Export --id export --status agreed
add task Changelog --id changelog --status verified --proof "Reviewed"
add checkpoint Obsolete --id obsolete --status archived
add decision Background --id background
add taskset Inspect --id inspect --on release
add eval Signal --id signal --result missed --proof "Observed"
link edition ships export
link edition waits-for export
link edition ships changelog
link edition ships obsolete
link edition ships background
link edition watches signal
`, "batch")
	p.commitAt(day(1))
	facts := dashboardFacts(t, p, "edition")
	wantAll(t, facts, "Contents verified 1 of 2", "Checks passed 0 of 1", "Pending checklist Inspect")
	if strings.Count(facts, "Export") != 1 || strings.Contains(facts, "Other prerequisites") || strings.Contains(facts, "Signal") {
		t.Fatal(facts)
	}
	p.pmoOK("upgrade")
	p.pmoOK("link", "edition", "must-pass", "inspect", "result=met")
	p.write("labels.json", `{"lang":"zh-CN","strings":{"fact.checks":"必过检查","delivery.open":"未完成","delivery.heading":"{reason}的{kind}","kind.checkpoint":"检查点"}}`)
	p.pmoOK("dashboard", "--i18n", "labels.json")
	wantAll(t, dashboardFacts(t, p, "edition"), "必过检查 1 of 1", "未完成的检查点 1 Export")
}

func TestMilestoneWithFailedRequirements(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "milestone layout is independent of store encoding")
	p := newProject(t)
	p.pmoOK("upgrade")
	p.pmoInOK(`
add checkpoint "Check the complete export including every row, each file name and all drawn examples for every available language" --id export --status verified --proof Reviewed
add milestone Approval --id signoff --status agreed --summary "Check the complete export in every language, including every file name and all the examples that appear in the documentation, before approving the release"
add milestone Followup --id watch --status agreed
link watch waits-for signoff
add release "Earlier edition" --id earlier
link watch waits-for earlier
add eval Clarity --id clarity --result missed --value unclear --proof Trial
add eval Size --id size --result missed --value large --proof Measurement
add eval Speed --id speed
add taskset Inspect --id inspect
link signoff must-pass clarity
link signoff must-pass inspect result=missed
link signoff must-pass speed
link signoff watches size
link watch watches size
link watch must-pass inspect result=met
add checkpoint Review --id review --status agreed
add eval Duration --id duration --value "Finished in 12 seconds" --result met --proof Timer
link review must-pass duration
link review must-pass clarity
link review watches size
`, "batch")
	checkProjectPage(t, p, "milestone")
}

func TestReleaseAssessmentNavigation(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "reading position is independent of store encoding")
	p := newProject(t)
	var plan strings.Builder
	plan.WriteString(`
add release Edition --id edition
add milestone Approval --id approve --status agreed
add eval Offline --id offline
add taskset Inspect --id inspect
add issue Format --id format
add issue Language --id language
link edition waits-for approve
link edition must-pass inspect
link edition must-pass offline
`)
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&plan, "add checkpoint \"Prepare reports for period %d with a long title that needs room to wrap\" --id cp-%d --status agreed\n", i, i)
		fmt.Fprintf(&plan, "link edition ships cp-%d\n", i)
	}
	plan.WriteString("link format blocks cp-24\nlink language blocks cp-24\nlink cp-1 blocks cp-24\n")
	p.pmoInOK(plan.String(), "batch")
	checkProjectPage(t, p, "assessment")
}

// Compare the stored publication with the live assessment after an
// upstream merge and again after rechecking only the predecessor.
func TestPageDeliveryAfterUpstreamMerge(t *testing.T) {
	t.Parallel()
	p, _ := mergeWithReopenedPrerequisite(t)
	assertPageGap(t, p, "publish", "prepare", "open")
	p.pmoOK("set", "prepare", "status=verified", "proof=Retested")
	p.commitAt(day(2))
	assertPageGap(t, p, "publish", "prepare", "review")
	p.pmoOK("link", "review", "waits-for", "prepare")
	assertPageGap(t, p, "review", "prepare", "review")
}

func assertPageGap(t *testing.T, p *project, on, id, reason string) {
	t.Helper()
	p.pmoOK("dashboard")
	data, _ := splitPage(t, p.read("pmo.html"))
	var page struct {
		Items []struct {
			ID, Status string
			Delivery   struct {
				Ready bool
				Gaps  []struct{ On, ID, Reason string }
			}
		}
	}
	if err := json.Unmarshal([]byte(data), &page); err != nil {
		t.Fatal(err)
	}
	for _, it := range page.Items {
		if it.ID != "edition" {
			continue
		}
		if it.Delivery.Ready || it.Status != "verified" {
			t.Fatalf("publication or current assessment changed: %+v", it)
		}
		for _, gap := range it.Delivery.Gaps {
			if gap.On == on && gap.ID == id && gap.Reason == reason {
				return
			}
		}
		t.Fatalf("want %s %s %s in %+v", on, id, reason, it.Delivery.Gaps)
	}
	t.Fatal("missing release")
}

func TestPlannedStepsAndCurrentWaits(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "browser layout is independent of the store encoding")
	assertProjectRoadDOM(t, `
add module Reports --id reports --path reports
add checkpoint "Export very long reports with several kinds of totals, heading rows and an explicit date column for each month of the year" --id export --in reports --status agreed
add checkpoint Help --id help-page --in reports --status agreed
add checkpoint Test --id test-export --in reports --status agreed
add checkpoint Choice --id choice --in reports --status on-hold
add checkpoint Translate --id translate --in reports --status agreed
add issue Language --id language --class discussion
link language blocks translate
link test-export waits-for export
add release "April reports for every month including a comparison of individual years and a full set of breakdowns by delivery date" --id april
link april ships export
link april ships help-page
link april ships test-export
link april ships choice
link april ships translate
`, "plan", "")
}
