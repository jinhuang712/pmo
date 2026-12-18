package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

func TestGitMergeChangedCriterionAndOldResultConflicts(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"tight-into-run", "run-into-tight"} {
		t.Run(into, func(t *testing.T) {
			t.Parallel()
			m, main := newAcceptanceMergeFixture(t)
			m.git("checkout", "-q", "-b", "tight")
			m.pmoOK("set", "speed", "target=50 ms")
			m.git("commit", "-qam", "tighten target to 50 ms")

			m.git("checkout", "-q", main)
			acceptSpeed(m, "cp1", "set speed value=\"80 ms\" result=met proof=run-80", "ship-cp1")
			m.git("commit", "-qam", "pass 80 ms against 100 ms and verify cp1")

			if into == "run-into-tight" {
				m.git("checkout", "-q", "tight")
				mergeBranchStops(t, m, main)
			} else {
				mergeBranchStops(t, m, "tight")
			}
			assertAcceptanceConflictAndResolution(t, m)
		})
	}
}

func TestGitMergeChangedCriterionAndUnrelatedWordingIsClean(t *testing.T) {
	t.Parallel()
	m, main := newAcceptanceMergeFixture(t)
	m.git("checkout", "-q", "-b", "tight")
	m.pmoOK("set", "speed", "target=50 ms")
	m.git("commit", "-qam", "tighten target to 50 ms")

	m.git("checkout", "-q", main)
	m.pmoOK("set", "speed", "summary=Clarify measurement unit")
	m.git("commit", "-qam", "reword summary only")

	m.git("merge", "--no-edit", "tight")
	if show := m.pmoOK("show", "speed"); !strings.Contains(show, "50 ms") || !strings.Contains(show, "Clarify measurement unit") {
		t.Fatalf("control merge lost change:\n%s", show)
	}
	if got := m.pmoOK("conflicts"); !strings.Contains(got, "not unmerged") {
		t.Fatalf("expected clean merge, got:\n%s", got)
	}
}

type acceptanceFixtureCache struct {
	once   sync.Once
	files  []blankFile
	branch string
	err    error
}

var acceptanceFixture acceptanceFixtureCache

func newAcceptanceMergeFixture(t *testing.T) (*project, string) {
	t.Helper()
	return acceptanceFixture.open(t)
}

func (f *acceptanceFixtureCache) open(t *testing.T) (*project, string) {
	t.Helper()
	f.once.Do(func() { f.files, f.branch, f.err = makeAcceptanceMergeBase() })
	if f.err != nil {
		t.Fatalf("acceptance merge fixture: %v", f.err)
	}
	m := &project{t: t, dir: t.TempDir()}
	copyBlankFiles(t, m.dir, f.files)
	return m, f.branch
}

func makeAcceptanceMergeBase() ([]blankFile, string, error) {
	dir, err := os.MkdirTemp("", "pmo-e2e-acc-")
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := blank.ensure(); err != nil {
		return nil, "", err
	}
	if err := writeBlankFiles(dir, blank.files); err != nil {
		return nil, "", err
	}
	const seed = `
add eval "Speed" --id speed --class threshold --target "100 ms"
add checkpoint "CP 1" --id cp1 --status agreed
add checkpoint "CP 2" --id cp2 --status agreed
add feature "F1" --id f1 --status verified --proof TestF1
add feature "F2" --id f2 --status verified --proof TestF2
link cp1 delivers f1
link cp2 delivers f2
link cp1 must-pass speed
link cp2 must-pass speed
`
	if r := run(dir, seed, pmoBin, "batch"); r.code != 0 {
		return nil, "", fmt.Errorf("batch: exit %d\n%s%s", r.code, r.out, r.err)
	}
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-qm", "base"}} {
		if r := run(dir, "", "git", args...); r.code != 0 {
			return nil, "", fmt.Errorf("git %v: exit %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
	br := run(dir, "", "git", "branch", "--show-current")
	if br.code != 0 {
		return nil, "", fmt.Errorf("git branch: exit %d\n%s%s", br.code, br.out, br.err)
	}
	files, err := snapshotDir(dir)
	return files, strings.TrimSpace(br.out), err
}

// A passing run must be confirmed for its checkpoint before acceptance.
// Version 1 has no link values and exercises the historical fallback.
func acceptSpeed(m *project, cp, run, proof string) {
	m.t.Helper()
	steps := run + "\n"
	if packedRun() {
		steps += "link " + cp + " must-pass speed result=met\n"
	}
	m.pmoInOK(steps+"set "+cp+" status=verified proof="+proof+"\n", "batch")
}

func mergeBranchStops(t *testing.T, m *project, branch string) {
	t.Helper()
	r := run(m.dir, "", "git", "merge", "--no-edit", branch)
	if r.code == 0 {
		t.Fatalf("git merge %s should have stopped on conflict:\n%s", branch, r.out)
	}
	if !strings.Contains(m.git("ls-files", "-u"), "project.pmo") {
		t.Fatalf("project.pmo should be unmerged")
	}
}

func assertAcceptanceConflictAndResolution(t *testing.T, m *project) {
	t.Helper()
	conflicts := m.pmoOK("conflicts")
	for _, want := range []string{"acceptance", "100 ms", "50 ms", "80 ms", "cp1"} {
		if !strings.Contains(conflicts, want) {
			t.Errorf("conflicts lacks %q:\n%s", want, conflicts)
		}
	}
	for _, target := range []string{"cp1", "cp2"} {
		r := m.pmo("check", target)
		if r.code != 4 || !strings.Contains(r.out, "eval  speed") {
			t.Errorf("check %s should report unsupported speed eval after keeping tighter target: %+v", target, r)
		}
	}
	rem := m.reminders()
	if !strings.Contains(rem, "verified while an eval that must pass has not (1): cp1") {
		t.Errorf("check reminders should flag unsupported cp1:\n%s", rem)
	}
	// Resolve conflict keeping the tighter target and settle git merge; cp1 and cp2 stay unsupported until re-run.
	m.git("add", "project.pmo")
	m.git("commit", "-qm", "keep 50 ms target pending re-run")
	if r := m.pmo("check", "cp1"); r.code != 4 {
		t.Errorf("cp1 must remain unsupported after merge resolution without re-run: %+v", r)
	}
}

func TestMeasureEvalTargetChangeClearsProofInSetAndMerge(t *testing.T) {
	t.Parallel()
	m, main := newAcceptanceMergeFixture(t)
	m.pmoInOK("add eval \"Memory\" --id mem --class measure --target \"under 100 MB\"\nlink cp2 must-pass mem\nset mem value=\"80 MB\" proof=mem-1\n", "batch")
	m.git("add", "-A")
	m.git("commit", "-qm", "add measure eval")

	m.git("checkout", "-q", "-b", "tight-mem")
	m.pmoOK("set", "mem", "target=under 40 MB", "value=80 MB")
	if r := m.pmo("check", "cp2"); r.code != 4 || !strings.Contains(r.out, "eval  mem") {
		t.Fatalf("set target+same value without proof on measure eval should leave cp2 not ready: %+v", r)
	}
	m.git("commit", "-qam", "tighten measure target")

	m.git("checkout", "-q", main)
	m.pmoInOK("set mem value=\"60 MB\" proof=mem-2\nset cp2 proof=cp2-done\n", "batch")
	m.git("commit", "-qam", "measure 60 MB under old target")

	mergeBranchStops(t, m, "tight-mem")
	if r := m.pmo("check", "cp2"); r.code != 4 || !strings.Contains(r.out, "eval  mem") {
		t.Errorf("measure merge must leave cp2 not ready after clearing proof: %+v", r)
	}
}

func TestGitMergeBothMeasuredKeepsCritAtomicAndNotReady(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"crit-into-old", "old-into-crit"} {
		t.Run(into, func(t *testing.T) {
			t.Parallel()
			m, main := newAcceptanceMergeFixture(t)
			m.pmoOK("set", "speed", "value=120 ms", "result=missed", "proof=base-p")
			m.git("commit", "-qam", "base missed 120")

			m.git("checkout", "-q", "-b", "crit-new")
			m.pmoOK("set", "speed", "target=50 ms", "value=70 ms", "result=missed", "proof=new-p")
			m.git("commit", "-qam", "new target 50 ms still missed at 70 ms")

			m.git("checkout", "-q", main)
			acceptSpeed(m, "cp2", "set speed value=\"80 ms\" result=met proof=old-p", "cp2-done")
			m.git("commit", "-qam", "old target passed at 80 ms")

			if into == "old-into-crit" {
				m.git("checkout", "-q", "crit-new")
				mergeBranchStops(t, m, main)
			} else {
				mergeBranchStops(t, m, "crit-new")
			}
			if show := m.pmoOK("show", "speed", "--select", "value,result,proof"); !strings.Contains(show, "70 ms") || !strings.Contains(show, "missed") || !strings.Contains(show, "new-p") {
				t.Fatalf("crit side atomic observation corrupted:\n%s", show)
			}
			if r := m.pmo("check", "cp2"); r.code != 4 || !strings.Contains(r.out, "eval  speed") {
				t.Errorf("cp2 must not stay ready after stale met cleared: %+v", r)
			}
		})
	}
}

func TestGitMergeCritSideKeepsValidNewRun(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"crit-into-acc", "acc-into-crit"} {
		t.Run(into, func(t *testing.T) {
			t.Parallel()
			m, main := newAcceptanceMergeFixture(t)
			m.git("checkout", "-q", "-b", "crit-run")
			m.pmoOK("set", "speed", "target=200 ms", "value=150 ms", "result=met", "proof=new-150")
			m.git("commit", "-qam", "new target and valid run")

			m.git("checkout", "-q", main)
			m.pmoOK("set", "cp1", "status=verified", "proof=ship-cp1")
			m.git("commit", "-qam", "accept under old target")

			if into == "acc-into-crit" {
				m.git("checkout", "-q", "crit-run")
				mergeBranchStops(t, m, main)
			} else {
				mergeBranchStops(t, m, "crit-run")
			}
			if strings.Contains(m.storeText(), "result=met") {
				// Confirm speed itself holds met while cp1's must-pass link snapshot was cleared.
				for line := range strings.Lines(m.storeText()) {
					if strings.Contains(line, "cp1") && strings.Contains(line, "result=met") {
						t.Errorf("stale cp1 link result not cleared: %s", line)
					}
				}
			}
			if show := m.pmoOK("show", "speed", "--select", "result,proof"); !strings.Contains(show, "met") || !strings.Contains(show, "new-150") {
				t.Errorf("crit side valid new run lost on merge:\n%s", show)
			}
		})
	}
}

func TestGitMergeBothChangedTargetClearsAcceptingCheckpoint(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"run-into-tight", "tight-into-run"} {
		t.Run(into, func(t *testing.T) {
			t.Parallel()
			m, main := newAcceptanceMergeFixture(t)
			m.git("checkout", "-q", "-b", "tight-50")
			m.pmoOK("set", "speed", "target=50 ms")
			m.git("commit", "-qam", "target 50 ms")

			m.git("checkout", "-q", main)
			acceptSpeed(m, "cp1", "set speed target=\"80 ms\" value=\"70 ms\" result=met proof=run-70", "done-cp1")
			m.git("commit", "-qam", "target 80 ms and accept cp1")

			if into == "run-into-tight" {
				m.git("checkout", "-q", "tight-50")
				mergeBranchStops(t, m, main)
			} else {
				mergeBranchStops(t, m, "tight-50")
				m.pmoOK("set", "speed", "target=50 ms")
			}
			conflicts := m.pmoOK("conflicts")
			if !strings.Contains(conflicts, "acceptance") || !strings.Contains(conflicts, "cp1") {
				t.Errorf("conflicts missing acceptance naming cp1:\n%s", conflicts)
			}
			if r := m.pmo("check", "cp1"); r.code != 4 || !strings.Contains(r.out, "eval  speed") {
				t.Errorf("cp1 must not remain ready after dual target conflict: %+v", r)
			}
		})
	}
}

type mergeProvCase struct {
	name, into, wantTarget, mainTarget, tightTarget string
	tightArgs                                       []string
	checkDOM                                        bool
}

func TestGitMergeAcceptanceProvenanceSymmetric(t *testing.T) {
	t.Parallel()
	cases := []mergeProvCase{
		{"single-tight-into-main", "tight-into-main", "100 ms", "", "< 50 ms", []string{"set", "speed", "target=< 50 ms"}, false},
		{"single-main-into-tight", "main-into-tight", "100 ms", "", "< 50 ms", []string{"set", "speed", "target=< 50 ms"}, true},
		{"dual-tight-into-main", "tight-into-main", "< 90 ms", "< 90 ms", "< 50 ms", []string{"set", "speed", "target=< 50 ms", "value=40 ms", "result=met", "proof=tight-run"}, false},
		{"dual-main-into-tight", "main-into-tight", "< 90 ms", "< 90 ms", "< 50 ms", []string{"set", "speed", "target=< 50 ms", "value=40 ms", "result=met", "proof=tight-run"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			verifyMergeProvenance(t, tc)
		})
	}
}

func verifyMergeProvenance(t *testing.T, tc mergeProvCase) {
	t.Helper()
	m, main := newAcceptanceMergeFixture(t)
	m.git("checkout", "-q", "-b", "tight")
	m.pmoOK(tc.tightArgs...)
	m.git("commit", "-qam", "tight criterion")

	m.git("checkout", "-q", main)
	if tc.mainTarget != "" {
		acceptSpeed(m, "cp1", "set speed target=\""+tc.mainTarget+"\" value=\"80 ms\" result=met proof=main-run", "ship-cp1")
	} else {
		acceptSpeed(m, "cp1", "set speed value=\"80 ms\" result=met proof=main-run", "ship-cp1")
	}
	m.git("commit", "-qam", "verify cp1 on main")

	if tc.into == "main-into-tight" {
		m.git("checkout", "-q", "tight")
		mergeBranchStops(t, m, main)
	} else {
		mergeBranchStops(t, m, "tight")
	}
	if tc.mainTarget != "" {
		m.pmoOK("set", "speed", "target="+tc.tightTarget)
	}
	m.git("add", "project.pmo")
	m.git("commit", "-qm", "resolve merge with cleared acceptance")
	m.pmoOK("set", "speed", "value=165 ms", "result=missed", "proof=later-run")
	m.git("commit", "-qam", "later 165 ms miss")

	verifyEvalCLI(t, m, evalExpect{"cp1", 4, "accepted: 80 ms (met) [target " + tc.wantTarget + "] [proof main-run]", "now: 165 ms (missed) [target " + tc.tightTarget + "] [proof later-run]"})
	var r engine.Readiness
	if err := json.Unmarshal([]byte(m.pmo("check", "cp1", "--json").out), &r); err != nil || len(r.Evidence) != 1 || !r.Evidence[0].Available || r.Evidence[0].Result != "met" {
		t.Fatalf("%s lost historical met: %v %+v", tc.name, err, r.Evidence)
	}
	if tc.checkDOM && !packedRun() {
		assertMergedChromeVerified(t, m)
	}
}

func TestGitMergeIntactHoldSymmetric(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"hold-into-other", "other-into-hold"} {
		t.Run(into, func(t *testing.T) {
			t.Parallel()
			verifyMergedIntactHold(t, into)
		})
	}
}

func verifyMergedIntactHold(t *testing.T, into string) {
	t.Helper()
	m, main := newAcceptanceMergeFixture(t)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("set", "cp1", "summary=Unrelated wording")
	m.git("commit", "-qam", "unrelated edit on cp1")

	m.git("checkout", "-q", main)
	acceptSpeed(m, "cp1", "set speed value=\"80 ms\" result=met proof=main-run", "ship-cp1")
	m.git("commit", "-qam", "verify cp1 at 80 ms")
	m.pmoOK("set", "cp1", "status=on-hold")
	m.git("commit", "-qam", "pause cp1")
	m.pmoOK("set", "speed", "value=140 ms", "result=missed", "proof=hold-miss")
	m.git("commit", "-qam", "miss during hold")
	m.pmoOK("set", "cp1", "status=verified")
	m.git("commit", "-qam", "resume cp1 with proof intact")

	if into == "hold-into-other" {
		m.git("checkout", "-q", "other")
		m.git("merge", "--no-edit", main)
	} else {
		m.git("merge", "--no-edit", "other")
	}
	wantCode := 4
	if packedRun() {
		wantCode = 0
	}
	verifyEvalCLI(t, m, evalExpect{"cp1", wantCode, "accepted: 80 ms (met) [proof main-run]", "now: 140 ms (missed) [proof hold-miss]"})
}

func TestGitMergeShallowUnresolvedHidesLaterRun(t *testing.T) {
	t.Parallel()
	m, main := newAcceptanceMergeFixture(t)
	m.git("checkout", "-q", "-b", "tight")
	m.pmoOK("set", "speed", "value=40 ms", "result=met", "proof=tight-run")
	m.git("commit", "-qam", "independent 40 ms on tight")

	m.git("checkout", "-q", main)
	acceptSpeed(m, "cp1", "set speed value=\"80 ms\" result=met proof=main-run", "ship-cp1")
	m.git("commit", "-qam", "verify cp1 at 80 ms on main")

	m.git("checkout", "-q", "tight")
	mergeBranchStops(t, m, main)
	m.pmoOK("set", "speed", "value=40 ms", "result=met", "proof=tight-run")
	m.git("add", "project.pmo")
	m.git("commit", "-qm", "merge retaining 40 ms")
	m.pmoOK("set", "speed", "value=165 ms", "result=missed", "proof=later-run")
	m.git("commit", "-qam", "later 165 ms miss")

	sh := &project{t: t, dir: t.TempDir()}
	m.git("clone", "-q", "--depth=3", "file://"+m.dir, sh.dir)
	wantCode := 4
	if packedRun() {
		wantCode = 0
	}
	verifyEvalCLI(t, sh, evalExpect{"cp1", wantCode, "acceptance evidence unavailable", "now: 165 ms (missed) [target 100 ms] [proof later-run]"})
	var r engine.Readiness
	if err := json.Unmarshal([]byte(sh.pmo("check", "cp1", "--json").out), &r); err != nil || len(r.Evidence) != 1 || r.Evidence[0].Available || r.Evidence[0].Result != "" {
		t.Fatalf("depth-3 shallow merge leaked outcome: %v %+v", err, r.Evidence)
	}
	sh.pmoOK("dashboard")
	dataJSON, _ := splitPage(t, sh.read("pmo.html"))
	if strings.Contains(dataJSON, "40 ms") || !strings.Contains(dataJSON, `"available":false`) {
		t.Fatalf("depth-3 shallow merge pmo.html leaked 40 ms or omitted available=false:\n%s", dataJSON)
	}
}

func TestGitMergeFormat1HeldConflict(t *testing.T) {
	t.Parallel()
	m := newProject(t)
	m.textOnly("format 1 held merge")
	m.pmoInOK(`
add eval "Speed" --id speed --class threshold --target "100 ms" --value "80 ms" --result met --proof base-run
add checkpoint "CP 1" --id cp1 --status agreed
link cp1 must-pass speed
`, "batch")
	m.git("add", "-A")
	m.git("commit", "-qm", "base")
	main := strings.TrimSpace(m.git("branch", "--show-current"))
	m.git("checkout", "-q", "-b", "tight")
	m.pmoOK("set", "speed", "target=50 ms")
	m.git("commit", "-qam", "tight target")
	m.git("checkout", "-q", main)
	m.pmoInOK("set cp1 status=verified proof=done-cp1\nset cp1 status=on-hold\n", "batch")
	m.git("commit", "-qam", "accept and pause cp1")
	mergeBranchStops(t, m, "tight")
	if conflicts := m.pmoOK("conflicts"); !strings.Contains(conflicts, "acceptance") || !strings.Contains(conflicts, "cp1") {
		t.Fatalf("format-1 held merge lacked acceptance conflict on cp1:\n%s", conflicts)
	}
}

func assertMergedChromeVerified(t *testing.T, m *project) {
	t.Helper()
	m.pmoOK("dashboard")
	m.write("check-merge.html", strings.Replace(m.read("pmo.html"), "</body>", mergeDOMCheck+"</body>", 1))
	dom := runDashboardDOMSized(t, filepath.Join(m.dir, "check-merge.html"), "panel=roadmap&id=cp1", "1280,900", `!!document.getElementById("ev-result")`)
	if !strings.Contains(dom, `<output id="ev-result">passed</output>`) {
		t.Fatalf("merged chrome DOM check failed:\n%s", dom)
	}
}

const mergeDOMCheck = `<script>
(async () => {
  const one = (s) => document.querySelector(s);
  const check = (ok, msg) => { if (!ok) throw new Error(msg); };
  const tick = () => new Promise((r) => setTimeout(r, 40));
  await tick();
  const row = one('#mid .row[data-id="speed"][data-peek-from="cp1"]');
  const icon = row && row.querySelector(":scope > svg.icon");
  check(icon && icon.classList.contains("st-verified") && row.textContent.includes("accepted: 80 ms (met)"), "row: " + (row && row.outerHTML));
  const tie = one('#side .tie[data-peek="speed"][data-peek-from="cp1"]');
  const tieIcon = tie && tie.querySelector(":scope > svg.icon");
  check(tieIcon && tieIcon.classList.contains("st-verified") && tie.textContent.includes("accepted: 80 ms (met)"), "tie: " + (tie && tie.outerHTML));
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
