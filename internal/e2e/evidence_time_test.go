package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func setupStandingDutiesProject(t *testing.T) *project {
	t.Helper()
	p := newPackedProject(t)
	p.pmoInOK(`
add taskset "Applied before" --id ts-before --on checkpoint
add taskset "Bug only" --id ts-bug --on bug
add checkpoint "Old close" --id old-cp --status building
add checkpoint "Same commit close" --id same-cp --status building
`, "batch")
	p.commitAt(day(1))

	p.pmoInOK("set old-cp status=verified proof=TestOld\nlink old-cp must-pass ts-before result=met\nset same-cp status=verified proof=TestSame\n", "batch")
	p.commitAt(day(2))

	p.pmoInOK(`
add taskset "Added later" --id ts-later --on checkpoint
set ts-bug on=bug,checkpoint
add checkpoint "Open now" --id open-cp --status building
add checkpoint "Reopened now" --id reopened-cp --status building
`, "batch")
	p.commitAt(day(3))
	p.pmoOK("set", "reopened-cp", "status=verified", "proof=TestReopen")
	p.commitAt(day(4))
	p.pmoOK("set", "reopened-cp", "status=building")
	p.commitAt(day(5))
	return p
}

func TestStandingDutiesInPastAssessments(t *testing.T) {
	skipIfPacked(t, "already upgrades to packed form directly")
	t.Parallel()
	p := setupStandingDutiesProject(t)

	remOut := p.pmoOK("check", "--reminders")
	if !strings.Contains(remOut, "same-cp") || strings.Contains(remOut, "old-cp") {
		t.Errorf("unexpected reminders:\n%s", remOut)
	}

	assertCheckGaps(t, p, "old-cp", map[string]string{"ts-later": "after-acceptance", "ts-bug": "after-acceptance"})
	assertCheckGaps(t, p, "same-cp", map[string]string{"ts-before": "at-acceptance", "ts-later": "after-acceptance", "ts-bug": "after-acceptance"})
	assertCheckGaps(t, p, "open-cp", map[string]string{"ts-before": "", "ts-later": ""})
	assertCheckGaps(t, p, "reopened-cp", map[string]string{"ts-before": "", "ts-later": ""})

	if r := p.pmo("check", "old-cp"); r.code != 4 || !strings.Contains(r.out, "(added or broadened after acceptance; applies if closed today)") {
		t.Errorf("check old-cp (code=%d) missing after-acceptance note:\n%s", r.code, r.out)
	}

	nonGit := &project{t: t, dir: t.TempDir()}
	nonGit.pmoOK("init")
	nonGit.pmoInOK("add taskset \"Standing\" --id ts --on checkpoint\nadd checkpoint \"Closed\" --id cp --status verified --proof TestDone\n", "batch")
	assertCheckGaps(t, nonGit, "cp", map[string]string{"ts": "history-unavailable"})
	if ng := nonGit.pmo("check", "cp"); ng.code != 4 || !strings.Contains(ng.out, "(history unavailable)") {
		t.Errorf("non-git check cp (code=%d) missing history unavailable note:\n%s", ng.code, ng.out)
	}

	uncommGit := newProject(t)
	uncommGit.pmoInOK("add checkpoint \"Base\" --id base --status building\n", "batch")
	uncommGit.commitAt(day(1))
	uncommGit.pmoOK("add", "checkpoint", "Agree", "--id", "cp-uncomm", "--status", "verified", "--proof", "TestUncomm")
	if r := uncommGit.pmo("check", "cp-uncomm"); r.code != 0 || r.out != "cp-uncomm  ready\n" {
		t.Fatalf("uncommitted verified check = %+v, want ready", r)
	}
	uncommGit.pmoOK("add", "taskset", "Added uncommitted", "--id", "ts-uncomm", "--on", "checkpoint")
	assertCheckGaps(t, uncommGit, "cp-uncomm", map[string]string{"ts-uncomm": "history-unavailable"})
	if r := uncommGit.pmo("check", "cp-uncomm"); r.code != 4 || !strings.Contains(r.out, "(history unavailable)") {
		t.Errorf("uncommitted standing check (code=%d) missing history unavailable:\n%s", r.code, r.out)
	}
}

func assertCheckGaps(t *testing.T, p *project, id string, wantWhy map[string]string) {
	t.Helper()
	res := p.pmo("check", id, "--json")
	if res.code != 4 {
		t.Fatalf("check %s exit %d, want 4:\n%s%s", id, res.code, res.out, res.err)
	}
	var r engine.Readiness
	if err := json.Unmarshal([]byte(res.out), &r); err != nil {
		t.Fatalf("unmarshal check %s: %v\n%s", id, err, res.out)
	}
	seen := map[string]string{}
	for _, g := range r.Gaps {
		if g.Gap == "taskset" {
			seen[g.ID] = g.Why
		}
	}
	for tsID, want := range wantWhy {
		if got, ok := seen[tsID]; !ok || got != want {
			t.Errorf("%s gap %s = (%v, %q), want %q (all=%+v)", id, tsID, ok, got, want, seen)
		}
	}
}

type evalExpect struct {
	id       string
	code     int
	accepted string
	now      string
}

func setupEvalEvidenceProject(t *testing.T) *project {
	t.Helper()
	p := newPackedProject(t)
	p.pmoInOK(`
add objective "Quality" --id obj
add eval "Speed check" --in obj --id ev-fast --class threshold --target "< 100 ms" --value "Fast on Monday" --result met --proof bench-1
add eval "Fix check" --in obj --id ev-fix --class threshold --target "< 100 ms" --value "Slow before" --result missed --proof bench-1
add checkpoint "Release one" --id cp-one --status building
add checkpoint "Release two" --id cp-two --status building
add checkpoint "Fail to pass" --id cp-fail --status building
link cp-one must-pass ev-fast result=met
link cp-fail must-pass ev-fix result=missed
`, "batch")
	p.commitAt(day(1))

	p.pmoInOK(`
set cp-one status=verified proof=TestOne
set cp-fail status=verified proof=TestFail
add checkpoint "Legacy v1" --id cp-v1 --status verified --proof TestV1
link cp-v1 must-pass ev-fast
add checkpoint "Unavail edit" --id cp-unavail-edit --status verified --proof TestUnavail
link cp-unavail-edit must-pass ev-fix result=met
`, "batch")
	p.commitAt(day(2))

	p.pmoInOK(`
set ev-fast value="99 ms" result=met proof=bench-2
link cp-two must-pass ev-fast result=met
set cp-two status=verified proof=TestTwo
`, "batch")
	p.commitAt(day(3))

	p.pmoInOK("set ev-fast value=\"Slow on Friday\" result=missed proof=bench-3\nset ev-fix value=\"Fast on Tuesday\" result=met proof=bench-3\n", "batch")
	return p
}

func TestEvalEvidenceCLIAndDashboard(t *testing.T) {
	skipIfPacked(t, "already upgrades to packed form directly")
	t.Parallel()
	p := setupEvalEvidenceProject(t)

	for _, w := range []evalExpect{
		{"cp-one", 0, "accepted: Fast on Monday (met)", "now: Slow on Friday (missed)"},
		{"cp-two", 0, "accepted: 99 ms (met)", "now: Slow on Friday (missed)"},
		{"cp-fail", 4, "accepted: Slow before (missed)", "now: Fast on Tuesday (met)"},
	} {
		verifyEvalCLI(t, p, w)
	}
	p.pmoOK("link", "cp-unavail-edit", "must-pass", "ev-fix", "result=missed")
	verifyEvalCLI(t, p, evalExpect{"cp-unavail-edit", 4, "passed at acceptance, original value unavailable", "now: Fast on Tuesday (met)"})

	verifyUncommittedEvidenceChecks(t, p)

	p.pmoOK("dashboard")
	pageHTML := p.read("pmo.html")
	for _, want := range []string{`"available":true`, `"value":"Fast on Monday"`, `"value":"99 ms"`, `"available":false`} {
		if !strings.Contains(pageHTML, want) {
			t.Errorf("pmo.html payload missing %s", want)
		}
	}
	if !packedRun() {
		_, rest := splitPage(t, pageHTML)
		checkPageCode(t, rest)
		p.write("check-evidence.html", strings.Replace(pageHTML, "</body>", evidenceDashboardChecks+"</body>", 1))
		dom := runDashboardDOMSized(t, filepath.Join(p.dir, "check-evidence.html"), "panel=roadmap&id=cp-one", "1280,900", `!!document.getElementById("ev-result")`)
		mark := regexp.MustCompile(`<output id="ev-result">([^<]*)</output>`).FindStringSubmatch(dom)
		if len(mark) != 2 || mark[1] != "passed" {
			t.Fatalf("browser evidence check failed: %q\n%s", mark, dom)
		}
	}
	verifyLiveLinkEditsAfterEvidence(t, p)
}

func verifyUncommittedEvidenceChecks(t *testing.T, p *project) {
	t.Helper()
	p.pmoInOK("set ev-fast value=\"80 ms\" result=met proof=bench-4\nadd checkpoint \"Before commit\" --id cp-uncomm --status verified --proof TestUncomm\nadd checkpoint \"Uncomm edited\" --id cp-uncomm-edit --status verified --proof TestUncommEdit\nlink cp-uncomm must-pass ev-fast result=met\nlink cp-uncomm-edit must-pass ev-fast result=met\nset ev-fast value=\"Slow on Friday\" result=missed proof=bench-5\nlink cp-uncomm-edit must-pass ev-fast result=missed\n", "batch")
	verifyEvalCLI(t, p, evalExpect{"cp-uncomm", 0, "acceptance evidence unavailable", "now: Slow on Friday (missed)"})
	verifyEvalCLI(t, p, evalExpect{"cp-uncomm-edit", 4, "acceptance evidence unavailable", "now: Slow on Friday (missed)"})
	if chk := p.pmo("check", "cp-uncomm-edit").out; strings.Contains(chk, "verified while an eval that must pass has not") {
		t.Errorf("uncommitted live link edit emitted contradictory unmet reminder:\n%s", chk)
	}
	p.pmoOK("link", "cp-uncomm-edit", "must-pass", "ev-fast", "result=")
	verifyEvalCLI(t, p, evalExpect{"cp-uncomm-edit", 4, "acceptance evidence unavailable", "now: Slow on Friday (missed)"})
	if chk := p.pmo("check", "cp-uncomm-edit").out; strings.Contains(chk, "verified while an eval that must pass has not") {
		t.Errorf("uncommitted cleared live link emitted contradictory unmet reminder:\n%s", chk)
	}
}

func verifyLiveLinkEditsAfterEvidence(t *testing.T, p *project) {
	t.Helper()
	p.pmoOK("link", "cp-one", "must-pass", "ev-fast", "result=missed")
	verifyEvalCLI(t, p, evalExpect{"cp-one", 4, "accepted: Fast on Monday (met)", "now: Slow on Friday (missed)"})
	if chk := p.pmo("check", "cp-one").out; strings.Contains(chk, "verified while an eval that must pass has not") {
		t.Errorf("committed pass got contradictory unmet reminder after live link edit:\n%s", chk)
	}
	p.pmoOK("link", "cp-one", "must-pass", "ev-fast", "result=")
	verifyEvalCLI(t, p, evalExpect{"cp-one", 4, "accepted: Fast on Monday (met)", "now: Slow on Friday (missed)"})
	if chk := p.pmo("check", "cp-one").out; strings.Contains(chk, "verified while an eval that must pass has not") {
		t.Errorf("committed pass got contradictory unmet reminder after clearing live link:\n%s", chk)
	}
}

func verifyEvalCLI(t *testing.T, p *project, want evalExpect) {
	t.Helper()
	txtRes := p.pmo("check", want.id)
	if txtRes.code != want.code || !strings.Contains(txtRes.out, want.accepted) || !strings.Contains(txtRes.out, want.now) {
		t.Errorf("check %s (code=%d, want %d) missing %q / %q:\n%s", want.id, txtRes.code, want.code, want.accepted, want.now, txtRes.out)
	}
	var r engine.Readiness
	rawRes := p.pmo("check", want.id, "--json")
	if rawRes.code != want.code {
		t.Fatalf("json check %s code=%d, want %d:\n%s%s", want.id, rawRes.code, want.code, rawRes.out, rawRes.err)
	}
	if err := json.Unmarshal([]byte(rawRes.out), &r); err != nil {
		t.Fatalf("json check %s: %v\n%s", want.id, err, rawRes.out)
	}
	if len(r.Evidence) != 1 || (!r.Evidence[0].Changed && r.Evidence[0].Available) {
		t.Fatalf("check %s JSON missing disclosed evidence: %+v", want.id, r.Evidence)
	}
}

func TestHoldResumeShallowAndNonGitEvidence(t *testing.T) {
	skipIfPacked(t, "already upgrades to packed form directly")
	t.Parallel()
	t.Run("hold-resume-and-shallow", func(t *testing.T) {
		t.Parallel()
		p := setupHoldResumeRepo(t)
		assertCheckGaps(t, p, "cp-hold", map[string]string{"ts-during-hold": "after-acceptance"})
		verifyEvalCLI(t, p, evalExpect{"cp-hold", 4, "accepted: 50 ms (met) [proof p-base]", "now: 95 ms (met) [proof p-resumed]"})
		verifyShallowClonesAndSubfolder(t, p)

		// Editing proof before hold -> hold -> plain resume still traces to original acceptance before hold.
		p.pmoOK("set", "cp-hold", "proof=TestHold-edited")
		p.commitAt(day(6))
		p.pmoOK("set", "cp-hold", "status=on-hold")
		p.commitAt(day(7))
		p.pmoOK("add", "taskset", "During hold two", "--id", "ts-hold-two", "--on", "checkpoint")
		p.commitAt(day(8))
		p.pmoOK("set", "cp-hold", "status=verified")
		assertCheckGaps(t, p, "cp-hold", map[string]string{"ts-during-hold": "after-acceptance", "ts-hold-two": "after-acceptance"})
		verifyEvalCLI(t, p, evalExpect{"cp-hold", 4, "accepted: 50 ms (met) [proof p-base]", "now: 95 ms (met) [proof p-resumed]"})
	})
	t.Run("non-git-and-late-link", verifyNonGitAndLateLinkCases)
}

func verifyShallowClonesAndSubfolder(t *testing.T, p *project) {
	t.Helper()
	t.Run("depths", func(t *testing.T) {
		for _, depth := range []string{"1", "4"} {
			t.Run("depth-"+depth, func(t *testing.T) {
				t.Parallel()
				sh := &project{t: t, dir: t.TempDir()}
				p.withT(t).git("clone", "-q", "--depth="+depth, "file://"+p.dir, sh.dir)
				assertCheckGaps(t, sh, "cp-hold", map[string]string{"ts-during-hold": "history-unavailable"})
				verifyEvalCLI(t, sh, evalExpect{"cp-hold", 4, "acceptance evidence unavailable", "now: 95 ms (met) [target < 100 ms] [proof p-resumed]"})
			})
		}
	})

	deepened := &project{t: t, dir: t.TempDir()}
	p.git("clone", "-q", "--depth=1", "file://"+p.dir, deepened.dir)
	assertCheckGaps(t, deepened, "cp-hold", map[string]string{"ts-during-hold": "history-unavailable"})
	deepened.git("fetch", "-q", "--unshallow")
	assertCheckGaps(t, deepened, "cp-hold", map[string]string{"ts-during-hold": "after-acceptance"})
	verifyEvalCLI(t, deepened, evalExpect{"cp-hold", 4, "accepted: 50 ms (met) [proof p-base]", "now: 95 ms (met) [proof p-resumed]"})

	p2 := newPackedProject(t)
	p2.pmoOK("add", "checkpoint", "Newer", "--id", "cp-new", "--status", "building")
	p2.commitAt(day(1))
	p2.pmoOK("set", "cp-new", "status=verified", "proof=TestNew")
	p2.commitAt(day(2))
	p2.pmoOK("add", "taskset", "After new", "--id", "ts-after-new", "--on", "checkpoint")
	p2.commitAt(day(3))
	d3 := &project{t: t, dir: t.TempDir()}
	p2.git("clone", "-q", "--depth=1", "file://"+p2.dir, d3.dir)
	if err := os.MkdirAll(filepath.Join(d3.dir, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	d3.write("sub/keep.txt", "ok\n")
	d3Sub := &project{t: t, dir: filepath.Join(d3.dir, "sub")}
	assertCheckGaps(t, d3Sub, "cp-new", map[string]string{"ts-after-new": "history-unavailable"})
	d3.git("-C", "sub", "fetch", "-q", "--depth=3")
	assertCheckGaps(t, d3Sub, "cp-new", map[string]string{"ts-after-new": "after-acceptance"})
}

func verifyNonGitAndLateLinkCases(t *testing.T) {
	t.Parallel()
	nonGit := &project{t: t, dir: t.TempDir()}
	nonGit.pmoOK("init")
	nonGit.pmoOK("upgrade")
	nonGit.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p1
add checkpoint "Ship" --id cp --status verified --proof TestShip
add checkpoint "Open" --id cp-open --status building
link cp must-pass ev result=met
link cp-open must-pass ev result=met
set ev value="95 ms" result=met proof=p2
`, "batch")
	verifyEvalCLI(t, nonGit, evalExpect{"cp", 0, "saved as passed, original value unavailable", "now: 95 ms (met) [target < 100 ms] [proof p2]"})
	nonGit.pmoOK("set", "ev", "value=140 ms", "result=missed", "proof=p3")
	verifyEvalCLI(t, nonGit, evalExpect{"cp-open", 0, "saved as passed, original value unavailable", "now: 140 ms (missed) [target < 100 ms] [proof p3]"})
	nonGit.pmoOK("dashboard")
	if !strings.Contains(nonGit.read("pmo.html"), `"available":false`) {
		t.Error("non-git pmo.html missing available=false disclosure")
	}

	verifyLateLinkAndDirectReverify(t)
}

func verifyLateLinkAndDirectReverify(t *testing.T) {
	t.Helper()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p1
add checkpoint "CP" --id cp --status verified --proof T1
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("link", "cp", "must-pass", "ev", "result=met")
	p.commitAt(day(2))
	verifyEvalCLI(t, p, evalExpect{"cp", 0, "saved as passed, not required at acceptance", "now: 50 ms (met) [target < 100 ms] [proof p1]"})

	// Reopen + reverify squashed into one commit without a committed reopen stays at the committed acceptance.
	p2 := newPackedProject(t)
	p2.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p1
add checkpoint "CP" --id cp --status verified --proof T1
link cp must-pass ev result=met
`, "batch")
	p2.commitAt(day(1))
	p2.pmoInOK(`
set cp status=building
set ev value="95 ms" result=met proof=p2
set cp status=verified proof=T2
`, "batch")
	p2.commitAt(day(2))
	p2.pmoOK("set", "ev", "value=120 ms", "result=missed", "proof=p3")
	verifyEvalCLI(t, p2, evalExpect{"cp", 0, "accepted: 50 ms (met) [proof p1]", "now: 120 ms (missed) [proof p3]"})

	// Control: committing status=building before re-verifying moves acceptance to 95 ms.
	p3 := newPackedProject(t)
	p3.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p1
add checkpoint "CP" --id cp --status verified --proof T1
link cp must-pass ev result=met
`, "batch")
	p3.commitAt(day(1))
	p3.pmoOK("set", "cp", "status=building")
	p3.commitAt(day(2))
	p3.pmoInOK(`
set ev value="95 ms" result=met proof=p2
set cp status=verified proof=T2
`, "batch")
	p3.commitAt(day(3))
	p3.pmoOK("set", "ev", "value=120 ms", "result=missed", "proof=p3")
	verifyEvalCLI(t, p3, evalExpect{"cp", 0, "accepted: 95 ms (met) [proof p2]", "now: 120 ms (missed) [proof p3]"})
}

func TestProofWordingAndCommitOrderEvidence(t *testing.T) {
	skipIfPacked(t, "already upgrades to packed form directly")
	t.Parallel()
	t.Run("proof-wording-keeps-acceptance", verifyProofWordingKeepsAcceptance)
	t.Run("wording-sweep", verifyWordingSweepKeepsAcceptance)
	t.Run("multi-eval-partial-remeasure", verifyMultiEvalPartialRemeasureKeepsAcceptance)
	t.Run("loosened-target-with-proof", verifyLoosenedTargetWithProofKeepsAcceptance)
	t.Run("loosened-eval-with-other-remeasure", verifyLoosenedEvalWithOtherRemeasureKeepsAcceptance)
	t.Run("eval-run-and-proof-edit-standing-duty", verifyEvalRunAndProofEditStandingDuty)
	t.Run("edited-link-result-keeps-historical-pass", verifyEditedLinkResultKeepsHistoricalPass)
	t.Run("uncommitted-passing-run", verifyUncommittedPassingRunUnavailable)
	t.Run("shallow-committed-link-edits", verifyShallowCommittedLinkEditsStayNeutral)
	t.Run("hold-clear-proof-resume", verifyHoldClearProofResume)
	t.Run("hold-clear-restore-same-commit", verifyHoldClearRestoreProofNoCollapse)
	t.Run("hold-change-proof-resume-stamps", verifyHoldChangedProofResumeStamps)
	t.Run("hold-intact-control", verifyHoldIntactControl)
	t.Run("tightened-target-omits-unmet-reminder", verifyTightenedTargetOmitsUnmetReminder)
	t.Run("commit-order-same-second", func(t *testing.T) {
		t.Parallel()
		verifyCommitOrderOverridesAuthorDate(t, day(1), day(1), day(1), day(1))
	})
	t.Run("commit-order-reordered-author-date", func(t *testing.T) {
		t.Parallel()
		verifyCommitOrderOverridesAuthorDate(t, day(10), day(3), day(4), day(11))
	})
}

func verifyProofWordingKeepsAcceptance(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p1
add checkpoint "Edited" --id cp --status verified --proof T1
add checkpoint "Control" --id cp-ctrl --status verified --proof TC
link cp must-pass ev result=met
link cp-ctrl must-pass ev result=met
`, "batch")
	p.commitAt(day(1))

	p.pmoInOK("set ev value=\"95 ms\" result=met proof=p2\nadd taskset \"Later duty\" --id ts-later --on checkpoint\n", "batch")
	p.commitAt(day(2))
	p.pmoOK("set", "cp", "proof=T1-worded")
	p.commitAt(day(3))
	for _, id := range []string{"cp", "cp-ctrl"} {
		assertCheckGaps(t, p, id, map[string]string{"ts-later": "after-acceptance"})
		verifyEvalCLI(t, p, evalExpect{id, 4, "accepted: 50 ms (met) [proof p1]", "now: 95 ms (met) [proof p2]"})
	}

	p.pmoOK("set", "ev", "value=140 ms", "result=missed", "proof=p3")
	p.commitAt(day(4))
	p.pmoOK("set", "cp", "proof=T1-worded-again")
	p.commitAt(day(5))
	for _, id := range []string{"cp", "cp-ctrl"} {
		assertCheckGaps(t, p, id, map[string]string{"ts-later": "after-acceptance"})
		verifyEvalCLI(t, p, evalExpect{id, 4, "accepted: 50 ms (met) [proof p1]", "now: 140 ms (missed) [proof p3]"})
	}
}

func verifyWordingSweepKeepsAcceptance(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add checkpoint "Sweep" --id cp --status verified --proof T1
link cp must-pass ev result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoInOK("set ev value=\"95 ms\" result=met proof=run-2\nadd taskset \"Later duty\" --id ts-later --on checkpoint\n", "batch")
	p.commitAt(day(2))

	p.pmoInOK("set ev proof=run-2-worded\nset cp proof=T1-worded\n", "batch")
	p.commitAt(day(3))
	assertCheckGaps(t, p, "cp", map[string]string{"ts-later": "after-acceptance"})
	verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 80 ms (met) [proof run-1]", "now: 95 ms (met) [proof run-2-worded]"})
}

func verifyMultiEvalPartialRemeasureKeepsAcceptance(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev1 --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add eval "Memory" --id ev2 --class threshold --target "< 100 MB" --value "20 MB" --result met --proof mem-1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev1 result=met
link cp must-pass ev2 result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "ev1", "value=140 ms", "result=missed", "proof=run-2")
	p.commitAt(day(2))
	p.pmoInOK("set ev2 value=\"15 MB\" result=met proof=mem-2\nset cp proof=T1-worded\n", "batch")
	p.commitAt(day(3))

	txtRes := p.pmo("check", "cp")
	if txtRes.code != 0 || !strings.Contains(txtRes.out, "accepted: 80 ms (met) [proof run-1]") || !strings.Contains(txtRes.out, "now: 140 ms (missed) [proof run-2]") {
		t.Fatalf("multi-eval partial remeasure (code=%d) lost ev1 acceptance:\n%s", txtRes.code, txtRes.out)
	}
}

func verifyLoosenedTargetWithProofKeepsAcceptance(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev1 --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev1 result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "ev1", "value=140 ms", "result=missed", "proof=run-2")
	p.commitAt(day(2))
	p.pmoInOK("set ev1 target=\"< 200 ms\" result=met\nset cp proof=T1-worded\n", "batch")
	p.commitAt(day(3))

	verifyEvalCLI(t, p, evalExpect{"cp", 0, "accepted: 80 ms (met) [target < 100 ms] [proof run-1]", "now: 140 ms (met) [target < 200 ms] [proof run-2]"})
}

func verifyLoosenedEvalWithOtherRemeasureKeepsAcceptance(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev1 --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add eval "Memory" --id ev2 --class threshold --target "< 100 MB" --value "20 MB" --result met --proof mem-1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev1 result=met
link cp must-pass ev2 result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "ev1", "value=140 ms", "result=missed", "proof=run-2")
	p.commitAt(day(2))
	p.pmoInOK("set ev1 target=\"< 200 ms\" result=met\nset ev2 value=\"15 MB\" result=met proof=mem-2\nset cp proof=T1-worded\n", "batch")
	p.commitAt(day(3))
	p.pmoOK("set", "ev1", "value=210 ms", "result=missed", "proof=run-3")
	txtRes := p.pmo("check", "cp")
	if txtRes.code != 0 || !strings.Contains(txtRes.out, "accepted: 80 ms (met) [target < 100 ms] [proof run-1]") || !strings.Contains(txtRes.out, "now: 210 ms (missed) [target < 200 ms] [proof run-3]") {
		t.Fatalf("loosened eval + other remeasure (code=%d) rewrote ev1 acceptance:\n%s", txtRes.code, txtRes.out)
	}
}

func verifyEvalRunAndProofEditStandingDuty(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("add", "taskset", "Later duty", "--id", "ts-later", "--on", "checkpoint")
	p.commitAt(day(2))
	p.pmoInOK("set ev value=\"95 ms\" result=met proof=run-2\nset cp proof=T1-worded\n", "batch")
	p.commitAt(day(3))
	assertCheckGaps(t, p, "cp", map[string]string{"ts-later": "after-acceptance"})
	verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 80 ms (met) [proof run-1]", "now: 95 ms (met) [proof run-2]"})
}

func verifyEditedLinkResultKeepsHistoricalPass(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("link", "cp", "must-pass", "ev", "result=missed")
	verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 80 ms (met) [proof run-1]", "now: 80 ms (met) [proof run-1]"})

	var r engine.Readiness
	raw := p.pmo("check", "cp", "--json")
	if err := json.Unmarshal([]byte(raw.out), &r); err != nil {
		t.Fatalf("json check cp: %v\n%s", err, raw.out)
	}
	if len(r.Evidence) != 1 || !r.Evidence[0].Available || r.Evidence[0].Result != "met" {
		t.Fatalf("edited link json evidence = %+v, want available=true result=met", r.Evidence)
	}
	p.pmoOK("dashboard")
	dataJSON, _ := splitPage(t, p.read("pmo.html"))
	if !strings.Contains(dataJSON, `"available":true`) || !strings.Contains(dataJSON, `"result":"met"`) || !strings.Contains(dataJSON, `"value":"80 ms"`) || strings.Contains(dataJSON, `"available":false`) {
		t.Errorf("pmo.html did not preserve historical pass after editing link result")
	}
}

func verifyUncommittedPassingRunUnavailable(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "80 ms" --result met --proof run-1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev result=met
set ev value="95 ms" result=met proof=run-2
`, "batch")
	verifyEvalCLI(t, p, evalExpect{"cp", 0, "acceptance evidence unavailable", "now: 95 ms (met) [target < 100 ms] [proof run-2]"})
	p.pmoOK("dashboard")
	dataJSON, _ := splitPage(t, p.read("pmo.html"))
	if !strings.Contains(dataJSON, `"available":false`) || !strings.Contains(dataJSON, `"value":"95 ms"`) {
		t.Errorf("uncommitted passing run missing unavailable disclosure in pmo.html")
	}

	p.commitAt(day(1))
	if r := p.pmo("check", "cp"); r.code != 0 || r.out != "cp  ready\n" {
		t.Errorf("committed unchanged control = %+v, want only ready", r)
	}
	var committed engine.Readiness
	if err := json.Unmarshal([]byte(p.pmoOK("check", "cp", "--json")), &committed); err != nil {
		t.Fatal(err)
	}
	if len(committed.Evidence) != 0 {
		t.Errorf("committed unchanged control leaked evidence: %+v", committed.Evidence)
	}
}

type shallowCase struct {
	initVal, initRes, editRes, wantRecovered string
	wantCode                                 int
	checkDOM                                 bool
}

func verifyShallowCommittedLinkEditsStayNeutral(t *testing.T) {
	t.Parallel()
	checkShallowDir(t, shallowCase{"80 ms", "met", "missed", "accepted: 80 ms (met) [proof run-1]", 4, true})
	checkShallowDir(t, shallowCase{"140 ms", "missed", "met", "accepted: 140 ms (missed) [proof run-1]", 0, false})
}

func checkShallowDir(t *testing.T, sc shallowCase) {
	t.Helper()
	p := newPackedProject(t)
	p.pmoInOK("add eval \"Speed\" --id ev --class threshold --target \"< 100 ms\" --value \""+sc.initVal+"\" --result "+sc.initRes+" --proof run-1\nadd checkpoint \"Ship\" --id cp --status building\n", "batch")
	p.commitAt(day(1))
	p.pmoInOK("link cp must-pass ev result="+sc.initRes+"\nset cp status=verified proof=T1\n", "batch")
	p.commitAt(day(2))
	p.pmoOK("link", "cp", "must-pass", "ev", "result="+sc.editRes)
	p.commitAt(day(3))

	sh := &project{t: t, dir: t.TempDir()}
	p.git("clone", "-q", "--depth=1", "file://"+p.dir, sh.dir)
	verifyEvalCLI(t, sh, evalExpect{"cp", sc.wantCode, "acceptance evidence unavailable", "now: " + sc.initVal + " (" + sc.initRes + ")"})
	var r engine.Readiness
	if err := json.Unmarshal([]byte(sh.pmo("check", "cp", "--json").out), &r); err != nil || len(r.Evidence) != 1 || r.Evidence[0].Result != "" {
		t.Fatalf("depth-1 shallow json leaked outcome: %v %+v", err, r.Evidence)
	}
	if sc.checkDOM && !packedRun() {
		sh.pmoOK("dashboard")
		sh.write("check-shallow.html", strings.Replace(sh.read("pmo.html"), "</body>", shallowDOMCheck+"</body>", 1))
		dom := runDashboardDOMSized(t, filepath.Join(sh.dir, "check-shallow.html"), "panel=roadmap&id=cp", "1280,900", `!!document.getElementById("ev-result")`)
		if !strings.Contains(dom, `<output id="ev-result">passed</output>`) {
			t.Fatalf("depth-1 shallow DOM check failed:\n%s", dom)
		}
	}
	sh.git("fetch", "-q", "--depth=3")
	verifyEvalCLI(t, sh, evalExpect{"cp", sc.wantCode, sc.wantRecovered, "now: " + sc.initVal + " (" + sc.initRes + ")"})
}

func verifyHoldClearProofResume(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK("add eval \"Speed\" --id ev --class threshold --target \"< 100 ms\" --value \"80 ms\" --result met --proof run-1\nadd checkpoint \"Ship\" --id cp --status verified --proof T1\nlink cp must-pass ev result=met\n", "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "cp", "status=on-hold")
	p.commitAt(day(2))
	p.pmoInOK("set cp proof=\nset ev value=\"140 ms\" result=missed proof=run-2\nadd taskset \"Hold duty\" --id ts-hold --on checkpoint\n", "batch")
	p.commitAt(day(3))
	p.pmoOK("set", "cp", "status=verified")
	p.commitAt(day(4))
	assertCheckGaps(t, p, "cp", map[string]string{"ts-hold": "at-acceptance"})
	r := p.pmo("check", "cp")
	if r.code != 4 || strings.Contains(r.out, "80 ms") || strings.Contains(r.out, "run-1") || !strings.Contains(r.out, "eval  ev") {
		t.Fatalf("cleared-proof hold resume leaked pre-hold acceptance: %+v", r)
	}
	p.pmoOK("set", "ev", "value=95 ms", "result=met", "proof=run-3")
	verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 140 ms (missed) [proof run-2]", "now: 95 ms (met) [proof run-3]"})
	p.pmoOK("dashboard")
	dataJSON, _ := splitPage(t, p.read("pmo.html"))
	if strings.Contains(dataJSON, "80 ms") || !strings.Contains(dataJSON, `"value":"140 ms"`) {
		t.Errorf("hold-clear pmo.html leaked 80 ms or lacked 140 ms:\n%s", dataJSON)
	}
}

func verifyHoldClearRestoreProofNoCollapse(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK("add eval \"Speed\" --id ev --class threshold --target \"< 100 ms\" --value \"80 ms\" --result met --proof run-1\nadd checkpoint \"Ship\" --id cp --status verified --proof T1\nlink cp must-pass ev result=met\n", "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "cp", "status=on-hold")
	p.commitAt(day(2))
	p.pmoInOK("set cp proof=\nset ev value=\"140 ms\" result=missed proof=run-2\nadd taskset \"Hold duty\" --id ts-hold --on checkpoint\nset cp proof=T1\nset cp status=verified\n", "batch")
	assertCheckGaps(t, p, "cp", map[string]string{"ts-hold": "history-unavailable"})
	p.commitAt(day(3))
	assertCheckGaps(t, p, "cp", map[string]string{"ts-hold": "at-acceptance"})
	if r := p.pmo("check", "cp"); r.code != 4 || strings.Contains(r.out, "80 ms") || !strings.Contains(r.out, "eval  ev") {
		t.Fatalf("clear+restore proof between commits revived pre-hold pass: %+v", r)
	}
	p.pmoOK("set", "ev", "value=95 ms", "result=met", "proof=run-3")
	verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 140 ms (missed) [proof run-2]", "now: 95 ms (met) [proof run-3]"})
}

func verifyHoldChangedProofResumeStamps(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK("add eval \"Speed\" --id ev --class threshold --target \"< 100 ms\" --value \"80 ms\" --result met --proof run-1\nadd checkpoint \"Ship\" --id cp --status verified --proof T1\nlink cp must-pass ev result=met\n", "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "cp", "status=on-hold")
	p.commitAt(day(2))
	p.pmoInOK("set cp proof=T2\nset ev value=\"95 ms\" result=met proof=run-2\nset cp status=verified\n", "batch")
	p.commitAt(day(3))
	p.pmoOK("set", "ev", "value=140 ms", "result=missed", "proof=run-3")
	verifyEvalCLI(t, p, evalExpect{"cp", 0, "accepted: 95 ms (met) [proof run-2]", "now: 140 ms (missed) [proof run-3]"})
}

func verifyHoldIntactControl(t *testing.T) {
	t.Parallel()
	p := newPackedProject(t)
	p.pmoInOK("add eval \"Speed\" --id ev --class threshold --target \"< 100 ms\" --value \"80 ms\" --result met --proof run-1\nadd checkpoint \"Ship\" --id cp --status verified --proof T1\nlink cp must-pass ev result=met\n", "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "cp", "status=on-hold")
	p.commitAt(day(2))
	p.pmoInOK("set ev value=\"140 ms\" result=missed proof=run-2\nadd taskset \"Hold duty\" --id ts-hold --on checkpoint\n", "batch")
	p.commitAt(day(3))
	p.pmoOK("set", "cp", "status=verified")
	p.commitAt(day(4))
	assertCheckGaps(t, p, "cp", map[string]string{"ts-hold": "after-acceptance"})
	verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 80 ms (met) [proof run-1]", "now: 140 ms (missed) [proof run-2]"})
}

func verifyTightenedTargetOmitsUnmetReminder(t *testing.T) {
	t.Parallel()
	for _, packed := range []bool{false, true} {
		var p *project
		if packed {
			p = newPackedProject(t)
		} else {
			p = newProject(t)
		}
		p.pmoInOK("add eval \"Speed\" --id ev --class threshold --target \"< 100 ms\" --value \"80 ms\" --result met --proof run-1\nadd checkpoint \"Ship\" --id cp --status verified --proof T1\nlink cp must-pass ev\n", "batch")
		if packed {
			p.pmoOK("link", "cp", "must-pass", "ev", "result=met")
		}
		p.commitAt(day(1))
		p.pmoOK("set", "ev", "target=< 50 ms")
		if packed {
			p.pmoOK("link", "cp", "must-pass", "ev", "result=")
		}
		p.commitAt(day(2))
		verifyEvalCLI(t, p, evalExpect{"cp", 4, "accepted: 80 ms (met) [target < 100 ms] [proof run-1]", "[target < 50 ms]"})
		if chk := p.pmo("check", "cp").out; strings.Contains(chk, "verified while an eval that must pass has not") {
			t.Errorf("packed=%v tightened criterion emitted false unmet-at-closure reminder:\n%s", packed, chk)
		}
	}
}

const shallowDOMCheck = `<script>
(async () => {
  const one = (s) => document.querySelector(s);
  const check = (ok, msg) => { if (!ok) throw new Error(msg); };
  const tick = () => new Promise((r) => setTimeout(r, 40));
  await tick();
  const row = one('#mid .row[data-id="ev"]');
  const rowIcon = row && row.querySelector(":scope > svg.icon");
  check(rowIcon && rowIcon.classList.contains("st-idea") && row.textContent.includes("acceptance evidence unavailable"), "row: " + (row && row.outerHTML));
  const tie = one('#side .tie[data-peek="ev"][data-peek-from="cp"]');
  const tieIcon = tie && tie.querySelector(":scope > svg.icon");
  check(tieIcon && tieIcon.classList.contains("st-idea") && tie.textContent.includes("acceptance evidence unavailable"), "tie: " + (tie && tie.outerHTML));
  tie.dispatchEvent(new MouseEvent("mouseover", { bubbles: true, relatedTarget: document.body }));
  await tick();
  const peek = one(".peek:not([hidden]) .peek-ev-row");
  const peekIcon = peek && peek.querySelector(":scope > svg.icon");
  check(peekIcon && peekIcon.classList.contains("st-idea") && peek.textContent.includes("acceptance evidence unavailable"), "peek: " + (peek && peek.outerHTML));
  const out = document.createElement("output");
  out.id = "ev-result";
  out.textContent = "passed";
  document.body.appendChild(out);
})().catch((err) => {
  const out = document.createElement("output");
  out.id = "ev-result";
  out.textContent = String(err && err.stack || err);
  document.body.appendChild(out);
});
</script>`

func verifyCommitOrderOverridesAuthorDate(t *testing.T, editDay, reopenDay, reverifyDay, failDay int) {
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p1
add checkpoint "Ship" --id cp --status verified --proof T1
link cp must-pass ev result=met
`, "batch")
	p.commitAt(day(1))

	p.pmoOK("set", "cp", "proof=T1-worded")
	p.commitAt(editDay)
	p.pmoOK("set", "cp", "status=building")
	p.commitAt(reopenDay)
	p.pmoInOK(`
set ev value="95 ms" result=met proof=p2
set cp status=verified proof=T2
`, "batch")
	p.commitAt(reverifyDay)
	p.pmoOK("set", "ev", "value=120 ms", "result=missed", "proof=p3")
	p.commitAt(failDay)

	verifyEvalCLI(t, p, evalExpect{"cp", 0, "accepted: 95 ms (met) [proof p2]", "now: 120 ms (missed) [proof p3]"})
}

func setupHoldResumeRepo(t *testing.T) *project {
	t.Helper()
	p := newPackedProject(t)
	p.pmoInOK(`
add eval "Speed" --id ev --class threshold --target "< 100 ms" --value "50 ms" --result met --proof p-base
add checkpoint "Held ship" --id cp-hold --status building
link cp-hold must-pass ev result=met
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("set", "cp-hold", "status=verified", "proof=TestHold")
	p.commitAt(day(2))
	p.pmoOK("set", "cp-hold", "status=on-hold")
	p.commitAt(day(3))
	p.pmoInOK("set ev value=\"90 ms\" result=missed proof=p-mid\nadd taskset \"During hold\" --id ts-during-hold --on checkpoint\n", "batch")
	p.commitAt(day(4))
	p.pmoInOK("set cp-hold status=verified\nset ev value=\"95 ms\" result=met proof=p-resumed\n", "batch")
	p.commitAt(day(5))
	return p
}

const evidenceDashboardChecks = `<script>
(async () => {
  const one = (s) => document.querySelector(s);
  const check = (ok, msg) => { if (!ok) throw new Error(msg); };
  const tick = () => new Promise((r) => setTimeout(r, 40));
  const goto = async (h) => {
    const p = new Promise((r) => window.addEventListener("hashchange", r, { once: true }));
    location.hash = h;
    await p;
    await tick();
  };

  await tick();
  const roadRow = one('#mid .row[data-id="ev-fast"]');
  check(roadRow, "missing roadmap row for ev-fast under cp-one");
  const roadNote = roadRow.querySelector(".row-note");
  const roadNow = roadRow.querySelector(".gate-now-text");
  check(roadNote && roadNote.textContent.includes("accepted: Fast on Monday (met)"), "road note: " + (roadNote && roadNote.textContent));
  check(roadNote.textContent.includes("[proof bench-1]"), "road note omitted accepted proof: " + roadNote.textContent);
  check(!roadNote.textContent.includes("Slow on Friday"), "road note leaks current value beside saved mark: " + roadNote.textContent);
  check(roadNow && roadNow.textContent.includes("now: Slow on Friday (missed)"), "road now badge: " + (roadNow && roadNow.textContent));
  check(roadNow.textContent.includes("[proof bench-5]"), "road now badge omitted current proof: " + roadNow.textContent);

  const tieRow = one('#side .tie[data-peek="ev-fast"][data-peek-from="cp-one"]');
  check(tieRow, "missing checkpoint detail tie for ev-fast");
  check(tieRow.textContent.includes("accepted: Fast on Monday (met)") && tieRow.textContent.includes("[proof bench-1]"), "detail accepted missing proof: " + tieRow.textContent);
  check(tieRow.textContent.includes("now: Slow on Friday (missed)") && tieRow.textContent.includes("[proof bench-5]"), "detail now missing proof: " + tieRow.textContent);

  tieRow.dispatchEvent(new MouseEvent("mouseover", { bubbles: true, relatedTarget: document.body }));
  await tick();
  const peek = one(".peek:not([hidden])");
  check(peek && peek.querySelector(".peek-evidence"), "missing peek-evidence on hover card");
  check(peek.textContent.includes("accepted: Fast on Monday (met)") && peek.textContent.includes("[proof bench-1]"), "peek card accepted: " + peek.textContent);
  check(peek.textContent.includes("now: Slow on Friday (missed)") && peek.textContent.includes("[proof bench-5]"), "peek card now: " + peek.textContent);
  tieRow.dispatchEvent(new MouseEvent("mouseout", { bubbles: true, relatedTarget: document.body }));

  await goto("panel=roadmap&id=cp-v1");
  const v1Row = one('#mid .row[data-id="ev-fast"]');
  check(v1Row && v1Row.querySelector('.st-verified'), "legacy v1 row lead icon must match accepted met: " + (v1Row && v1Row.outerHTML));
  const v1Tie = one('#side .tie[data-peek="ev-fast"][data-peek-from="cp-v1"]');
  v1Tie.dispatchEvent(new MouseEvent("mouseover", { bubbles: true, relatedTarget: document.body }));
  await tick();
  const v1Peek = one(".peek:not([hidden]) .peek-ev-row .st-verified");
  check(v1Peek, "legacy v1 peek card must render passing mark matching accepted result");
  v1Tie.dispatchEvent(new MouseEvent("mouseout", { bubbles: true, relatedTarget: document.body }));

  await goto("panel=roadmap&id=cp-unavail-edit");
  const ueRow = one('#mid .row[data-id="ev-fix"]');
  check(ueRow && ueRow.querySelector(".st-verified") && ueRow.textContent.includes("passed at acceptance, original value unavailable"), "unavailable edited-link road row: " + (ueRow && ueRow.outerHTML));
  const ueTie = one('#side .tie[data-peek="ev-fix"][data-peek-from="cp-unavail-edit"]');
  check(ueTie && ueTie.querySelector(".st-verified"), "unavailable edited-link tie missing passing mark: " + (ueTie && ueTie.outerHTML));
  ueTie.dispatchEvent(new MouseEvent("mouseover", { bubbles: true, relatedTarget: document.body }));
  await tick();
  const uePeek = one(".peek:not([hidden]) .peek-ev-row .st-verified");
  check(uePeek, "unavailable edited-link peek card missing passing mark");
  ueTie.dispatchEvent(new MouseEvent("mouseout", { bubbles: true, relatedTarget: document.body }));

  await goto("panel=roadmap&id=cp-uncomm");
  const unRow = one('#mid .row[data-id="ev-fast"][data-peek-from="cp-uncomm"]');
  check(unRow && unRow.querySelector(":scope > svg.icon.st-idea") && unRow.textContent.includes("acceptance evidence unavailable"), "unavailable road text: " + (unRow && unRow.outerHTML));
  check(unRow.textContent.includes("now: Slow on Friday (missed)"), "unavailable road now missing: " + unRow.textContent);

  await goto("panel=roadmap&id=cp-uncomm-edit");
  const ueUncomm = one('#mid .row[data-id="ev-fast"][data-peek-from="cp-uncomm-edit"]');
  check(ueUncomm && ueUncomm.querySelector(":scope > svg.icon.st-idea") && ueUncomm.textContent.includes("acceptance evidence unavailable"), "uncomm edit row: " + (ueUncomm && ueUncomm.outerHTML));

  await goto("panel=roadmap&id=ev-fix");
  const failTie = one('#side .tie[data-peek="cp-fail"][data-peek-from="ev-fix"]');
  check(failTie && failTie.textContent.includes("accepted: Slow before (missed)"), "eval must-pass-for detail: " + (failTie && failTie.textContent));
  // what the eval comes to now is one fact of the eval, so it stands once in its facts and under none of its checkpoints
  const ownFacts = Array.from(document.querySelectorAll("#side .fact-value")).map((dd) => dd.textContent);
  check(ownFacts.includes("Fast on Tuesday") && ownFacts[0].endsWith("met") && !one("#side .ties").textContent.includes("now: "), "eval now in its own facts: " + ownFacts.join(" | "));

  const out = document.createElement("output");
  out.id = "ev-result";
  out.textContent = "passed";
  document.body.appendChild(out);
})().catch((err) => {
  const out = document.createElement("output");
  out.id = "ev-result";
  out.textContent = String(err && err.stack || err);
  document.body.appendChild(out);
});
</script>`
