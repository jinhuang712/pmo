package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProofAndZombieAudit(t *testing.T) {
	t.Parallel()
	checkZombieAudit(t)
	checkProofAudit(t)
}

const (
	secondsPerDay    = 24 * 3600
	staleZombieDays  = 20
	recentActiveDays = 2
)

func checkZombieAudit(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add feature "Old idea" --id old-idea --status idea
add feature "Old agreed" --id old-agreed --status agreed
add feature "Stale build" --id stale-build --status building
add task "Stale claim" --id stale-claim --status claimed
add feature "Old done" --id old-done --status verified --proof "verified before"
`, "batch")
	now := int(time.Now().Unix())
	p.commitAt(now - staleZombieDays*secondsPerDay)

	p.add("feature", "Fresh build", "--id", "fresh-build", "--status", "building")
	p.commitAt(now - recentActiveDays*secondsPerDay)

	out := p.reminders()
	wantAll(t, out,
		"building item untouched for 14+ days (1): stale-build",
		"claimed item awaiting verification for 14+ days (1): stale-claim",
	)
	for _, quiet := range []string{"old-idea", "old-agreed", "old-done", "fresh-build"} {
		if strings.Contains(out, quiet) {
			t.Errorf("zombie audit unexpectedly flagged %q:\n%s", quiet, out)
		}
	}

	tight := runEnv(p.dir, []string{"PMO_ZOMBIE_DAYS=1"}, pmoBin, "check")
	if tight.code != 0 || !strings.Contains(tight.err, "fresh-build") {
		t.Errorf("PMO_ZOMBIE_DAYS=1 should flag 2d-old building item: %+v", tight)
	}
}

func checkProofAudit(t *testing.T) {
	t.Helper()
	p := newProject(t)
	p.write("app_test.go", "package app\nimport \"testing\"\nfunc TestRealOne(t *testing.T) {}\n")
	if err := os.MkdirAll(filepath.Join(p.dir, "scripts"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("scripts/run.sh", "#!/bin/sh\necho ok\n")
	p.pmoInOK(`
add feature "Good test" --id ok-test --status verified --proof "TestRealOne/subtest"
add feature "Good file" --id ok-file --status verified --proof "checked via scripts/run.sh"
add feature "Good prose" --id ok-prose --status verified --proof "owner checked pmo.html and ./internal/pkg/ on 2026-12-10"
add feature "Bad test" --id bad-test --status verified --proof "TestRenamedAway"
add feature "Bad file" --id bad-file --status verified --proof "ran scripts/deleted.sh"
add objective "Quality" --id qual
add eval "Latency" --id perf-eval --in qual --target "10 ms" --value "8 ms" --result met --proof "TestMissingEvalProof"
`, "batch")

	out := p.reminders()
	wantAll(t, out, "proof names a test or file that was not found (3): bad-test, bad-file, perf-eval")
	for _, okID := range []string{"ok-test", "ok-file", "ok-prose"} {
		if strings.Contains(out, okID) {
			t.Errorf("valid proof item %q false-positived:\n%s", okID, out)
		}
	}
}
