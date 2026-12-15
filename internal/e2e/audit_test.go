package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProofAndZombieAudit(t *testing.T) {
	t.Parallel()
	checkHonestAgeGradients(t)
	checkProofAudit(t)
}

const (
	secondsPerDay    = 24 * 3600
	staleOver30Days  = 40
	bucket30Days     = 20
	bucket14Days     = 10
	bucket7Days      = 5
	recentActiveDays = 2
)

func checkHonestAgeGradients(t *testing.T) {
	t.Helper()
	p, ts := seedStagedAgeProject(t)
	if out := p.reminders(); out != "" {
		t.Errorf("pmo check should not invent age warnings, got:\n%s", out)
	}
	if tight := runEnv(p.dir, []string{"PMO_ZOMBIE_DAYS=1"}, pmoBin, "check"); tight.code != 0 || strings.Contains(tight.err, "untouched") {
		t.Errorf("PMO_ZOMBIE_DAYS must not trigger reminders: %+v", tight)
	}
	verifyStageAges(t, p, ts)
}

// seedStagedAgeProject makes a store whose first commit brings in one item, as a project that moves to pmo does, and
// whose later commits add an item at each age.
func seedStagedAgeProject(t *testing.T) (*project, [5]int) {
	t.Helper()
	p := newProject(t)
	now := int(time.Now().Unix())
	p.add("feature", "Moved in", "--id", "moved-in", "--status", "building")
	p.commitAt(now - (staleOver30Days+bucket7Days)*secondsPerDay)
	ts := [5]int{
		now - staleOver30Days*secondsPerDay,
		now - bucket30Days*secondsPerDay,
		now - bucket14Days*secondsPerDay,
		now - bucket7Days*secondsPerDay,
		now - recentActiveDays*secondsPerDay,
	}
	p.pmoInOK(`
add feature "Old idea" --id old-idea --status idea
add feature "Old build" --id old-build --status building
add feature "Old done" --id old-done --status verified --proof "verified before"
`, "batch")
	p.commitAt(ts[0])
	steps := []struct {
		kind, title, id, status string
		at                      int
	}{
		{"task", "Mid claim", "mid-claim", "claimed", ts[1]},
		{"task", "Ten day build", "ten-day-build", "building", ts[2]},
		{"task", "Week claim", "week-claim", "claimed", ts[3]},
		{"feature", "Fresh build", "fresh-build", "building", ts[4]},
	}
	for _, s := range steps {
		p.add(s.kind, s.title, "--id", s.id, "--status", s.status)
		p.commitAt(s.at)
	}
	return p, ts
}

// verifyStageAges reads the ages that the inbox gave in five buckets from the general reads: the items at a stage by the
// time they came to it, and every item by the time it last changed. An item as the first commit of the store left it
// has no time pmo can tell, and stands in a group of its own, since the first commit, which a sort puts with the oldest.
func verifyStageAges(t *testing.T, p *project, ts [5]int) {
	t.Helper()
	grid := p.pmoOK("list", "--status", "building,claimed", "--by", "status,stage_since", "--count")
	wantGrid := "          ≤3d  4–7d  8–14d  15–30d  >30d  since the first commit\n" +
		"--------  ---  ----  -----  ------  ----  ----------------------\n" +
		"building  1    ·     1      ·       1     1\n" +
		"claimed   ·    1     ·      1       ·     ·\n"
	if grid != wantGrid {
		t.Errorf("stage ages:\n%s\nwant:\n%s", grid, wantGrid)
	}
	activity := p.pmoOK("list", "--by", "changed", "--count")
	if want := "changed: ≤3d (1)\nchanged: 4–7d (1)\nchanged: 8–14d (1)\nchanged: 15–30d (1)\nchanged: >30d (3)\nchanged: since the first commit (1)\n"; activity != want {
		t.Errorf("activity:\n%s\nwant:\n%s", activity, want)
	}
	d := make([]string, len(ts))
	for i, unix := range ts {
		d[i] = time.Unix(int64(unix), 0).Local().Format(time.DateOnly)
	}
	oldest := p.pmoOK("list", "--status", "building", "--sort", "stage_since", "--select", "stage_since", "--titles")
	want := "moved-in  Moved in  stage_since=first commit\n" +
		"old-build  Old build  stage_since=" + d[0] + "\n" +
		"ten-day-build  Ten day build  stage_since=" + d[2] + "\n" +
		"fresh-build  Fresh build  stage_since=" + d[4] + "\n"
	if oldest != want {
		t.Errorf("building, oldest first:\n%s\nwant:\n%s", oldest, want)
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
	p.deleteCommitted("scripts/deleted.sh") // evidence the history held, and that is gone now
	p.pmoInOK(`
add feature "Good test" --id ok-test --status verified --proof "TestRealOne/subtest"
add feature "Good file" --id ok-file --status verified --proof "checked via scripts/run.sh"
add feature "Good prose" --id ok-prose --status verified --proof "owner checked pmo.html and ./internal/pkg/ on 2026-12-10"
add feature "Home file" --id ok-home --status verified --proof "set in ~/.claude/settings.json and read by scripts/run.sh"
add feature "Outside file" --id ok-outside --status verified --proof "ran ../other/tools/check.sh and /etc/hosts.txt"
add feature "Bad test" --id bad-test --status verified --proof "TestRenamedAway"
add feature "Bad file" --id bad-file --status verified --proof "ran scripts/deleted.sh"
add objective "Quality" --id qual
add eval "Latency" --id perf-eval --in qual --target "10 ms" --value "8 ms" --result met --proof "TestMissingEvalProof"
`, "batch")

	p.pmoOK("add", "feature", "Rejected path input", "--id", "rejected-input", "--status", "verified", "--proof", `refused Guides.md/index.md and "never/created.md" and 'draft/nope.txt'`)

	out := p.reminders()
	wantAll(t, out, "proof names a test or file that was not found (3): bad-test (TestRenamedAway), bad-file (scripts/deleted.sh), perf-eval (TestMissingEvalProof)")
	for _, okID := range []string{"ok-test", "ok-file", "ok-prose", "ok-home", "ok-outside", "rejected-input"} {
		if strings.Contains(out, okID) {
			t.Errorf("valid proof item %q false-positived:\n%s", okID, out)
		}
	}
	var rems []struct {
		Text   string              `json:"text"`
		IDs    []string            `json:"ids"`
		Others map[string][]string `json:"others"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("check", "--reminders", "--json")), &rems); err != nil {
		t.Fatalf("check --reminders --json: %v", err)
	}
	if len(rems) != 1 || len(rems[0].Others) != 3 ||
		strings.Join(rems[0].Others["bad-test"], ",") != "TestRenamedAway" ||
		strings.Join(rems[0].Others["bad-file"], ",") != "scripts/deleted.sh" ||
		strings.Join(rems[0].Others["perf-eval"], ",") != "TestMissingEvalProof" {
		t.Fatalf("reminders json = %+v", rems)
	}
}

func TestStageDatesFollowLocalZone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	firstAt := int(time.Date(2026, 10, 29, 18, 30, 0, 0, time.UTC).Unix())
	laterAt := int(time.Date(2026, 10, 30, 18, 30, 0, 0, time.UTC).Unix())
	p.add("feature", "First day work", "--id", "first-day", "--status", "building")
	p.commitAt(firstAt)
	p.add("task", "Next day work", "--id", "next-day", "--status", "claimed")
	p.commitAt(laterAt)

	for _, zone := range []struct{ tz, later string }{{"UTC", "2026-10-30"}, {"Asia/Singapore", "2026-10-31"}} {
		txt := runEnv(p.dir, []string{"TZ=" + zone.tz}, pmoBin, "list", "--status", "claimed", "--select", "stage_since", "--titles")
		if want := "next-day  Next day work  stage_since=" + zone.later + "\n"; txt.code != 0 || txt.out != want {
			t.Errorf("TZ=%s: exit %d: %q, want %q", zone.tz, txt.code, txt.out, want)
		}
	}
}
