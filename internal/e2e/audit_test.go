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
	verifyInboxAgeText(t, p, ts)
	verifyInboxAgeJSON(t, p, ts[0])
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

func verifyInboxAgeText(t *testing.T, p *project, ts [5]int) {
	t.Helper()
	txt := p.pmoOK("inbox")
	d := make([]string, len(ts))
	for i, unix := range ts {
		d[i] = time.Unix(int64(unix), 0).Local().Format(time.DateOnly)
	}
	began := time.Unix(int64(ts[0]-bucket7Days*secondsPerDay), 0).Local().Format(time.DateOnly)
	wantAll(t, txt,
		"activity: 1 ≤3d · 1 4–7d · 1 8–14d · 1 15–30d · 3 >30d · 1 since the first commit ("+began+")",
		"building (4: 1 ≤3d · 1 8–14d · 1 >30d · 1 since the first commit ("+began+")):",
		"moved-in  -  building  feature  Moved in  (since the first commit)",
		"old-build  -  building  feature  Old build  (since "+d[0]+")",
		"ten-day-build  -  building  task  Ten day build  (since "+d[2]+")",
		"fresh-build  -  building  feature  Fresh build  (since "+d[4]+")",
		"claimed (2: 1 4–7d · 1 15–30d):",
		"mid-claim  -  claimed  task  Mid claim  (since "+d[1]+")",
		"week-claim  -  claimed  task  Week claim  (since "+d[3]+")",
	)
	if strings.Contains(txt, "Moved in (added") {
		t.Errorf("an item as the first commit left it is no recent work:\n%s", txt)
	}
	if strings.Index(txt, "moved-in") > strings.Index(txt, "old-build") || strings.Index(txt, "old-build") > strings.Index(txt, "ten-day-build") || strings.Index(txt, "ten-day-build") > strings.Index(txt, "fresh-build") {
		t.Errorf("building items should be sorted oldest-first:\n%s", txt)
	}
}

func verifyInboxAgeJSON(t *testing.T, p *project, oldest int) {
	t.Helper()
	var ib struct {
		Activity struct {
			D3, D7, D14, D30, Over30 int
			FirstCommit              int `json:"first_commit"`
		}
		BuildingAge struct{ D3, D7, D14, D30, Over30 int } `json:"building_age"`
		ClaimedAge  struct{ D3, D7, D14, D30, Over30 int } `json:"claimed_age"`
		Building    []struct {
			ID        string
			ChangedAt int64 `json:"changed_at"`
		}
	}
	raw := p.pmoOK("inbox", "--json")
	if err := json.Unmarshal([]byte(raw), &ib); err != nil {
		t.Fatalf("inbox --json: %v\n%s", err, raw)
	}
	if ib.Activity.D3 != 1 || ib.Activity.D7 != 1 || ib.Activity.D14 != 1 || ib.Activity.D30 != 1 || ib.Activity.Over30 != 3 || ib.Activity.FirstCommit != 1 {
		t.Errorf("activity buckets = %+v", ib.Activity)
	}
	if ib.BuildingAge.D3 != 1 || ib.BuildingAge.D14 != 1 || ib.BuildingAge.Over30 != 1 || ib.ClaimedAge.D7 != 1 || ib.ClaimedAge.D30 != 1 {
		t.Errorf("stage buckets building=%+v claimed=%+v", ib.BuildingAge, ib.ClaimedAge)
	}
	if len(ib.Building) != 4 || ib.Building[0].ID != "moved-in" || ib.Building[1].ID != "old-build" || ib.Building[1].ChangedAt != int64(oldest) {
		t.Errorf("building slice = %+v", ib.Building)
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

func TestInboxAgeDatesFollowLocalZone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	firstAt := int(time.Date(2026, 10, 29, 18, 30, 0, 0, time.UTC).Unix())
	laterAt := int(time.Date(2026, 10, 30, 18, 30, 0, 0, time.UTC).Unix())
	p.add("feature", "First day work", "--id", "first-day", "--status", "building")
	p.commitAt(firstAt)
	p.add("task", "Next day work", "--id", "next-day", "--status", "claimed")
	p.commitAt(laterAt)

	for _, zone := range []struct {
		tz, began, later string
	}{
		{"UTC", "2026-10-29", "2026-10-30"},
		{"Asia/Singapore", "2026-10-30", "2026-10-31"},
	} {
		env := []string{"TZ=" + zone.tz}
		txt := runEnv(p.dir, env, pmoBin, "inbox")
		if txt.code != 0 {
			t.Fatalf("TZ=%s inbox: exit %d: %s", zone.tz, txt.code, txt.err)
		}
		wantAll(t, txt.out,
			"since the first commit ("+zone.began+")",
			"next-day  -  claimed  task  Next day work  (since "+zone.later+")",
		)
		raw := runEnv(p.dir, env, pmoBin, "inbox", "--json")
		if raw.code != 0 {
			t.Fatalf("TZ=%s inbox --json: exit %d: %s", zone.tz, raw.code, raw.err)
		}
		var ib struct {
			Claimed []struct {
				ID        string
				ChangedAt int64 `json:"changed_at"`
			}
		}
		if err := json.Unmarshal([]byte(raw.out), &ib); err != nil {
			t.Fatalf("TZ=%s inbox --json unmarshal: %v\n%s", zone.tz, err, raw.out)
		}
		if len(ib.Claimed) != 1 || ib.Claimed[0].ID != "next-day" || ib.Claimed[0].ChangedAt != int64(laterAt) {
			t.Errorf("TZ=%s claimed = %+v, want next-day at %d", zone.tz, ib.Claimed, laterAt)
		}
	}
}
