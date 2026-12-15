package e2e

import (
	"strings"
	"testing"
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
			m.pmoOK("set", "speed", "value=80 ms", "result=met", "proof=run-80")
			m.pmoOK("set", "cp1", "status=verified", "proof=ship-cp1")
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

func newAcceptanceMergeFixture(t *testing.T) (*project, string) {
	t.Helper()
	m := newProject(t)
	m.pmoInOK(`
add eval "Speed" --id speed --class threshold --target "100 ms"
add checkpoint "CP 1" --id cp1 --status agreed
add checkpoint "CP 2" --id cp2 --status agreed
add feature "F1" --id f1 --status verified --proof TestF1
add feature "F2" --id f2 --status verified --proof TestF2
link cp1 delivers f1
link cp2 delivers f2
link cp1 must-pass speed
link cp2 must-pass speed
`, "batch")
	m.git("add", "-A")
	m.git("commit", "-qm", "base")
	return m, strings.TrimSpace(m.git("branch", "--show-current"))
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
	m.pmoOK("add", "eval", "Memory", "--id", "mem", "--class", "measure", "--target", "under 100 MB")
	m.pmoOK("link", "cp2", "must-pass", "mem")
	m.pmoOK("set", "mem", "value=80 MB", "proof=mem-1")
	m.git("add", "-A")
	m.git("commit", "-qm", "add measure eval")

	m.git("checkout", "-q", "-b", "tight-mem")
	m.pmoOK("set", "mem", "target=under 40 MB", "value=80 MB")
	if r := m.pmo("check", "cp2"); r.code != 4 || !strings.Contains(r.out, "eval  mem") {
		t.Fatalf("set target+same value without proof on measure eval should leave cp2 not ready: %+v", r)
	}
	m.git("commit", "-qam", "tighten measure target")

	m.git("checkout", "-q", main)
	m.pmoOK("set", "mem", "value=60 MB", "proof=mem-2")
	m.pmoOK("set", "cp2", "proof=cp2-done")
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
			m.pmoOK("set", "speed", "value=80 ms", "result=met", "proof=old-p")
			m.pmoOK("set", "cp2", "status=verified", "proof=cp2-done")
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
			m.pmoOK("set", "speed", "target=80 ms", "value=70 ms", "result=met", "proof=run-70")
			m.pmoOK("set", "cp1", "status=verified", "proof=done-cp1")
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
