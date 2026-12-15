package e2e

import (
	"strings"
	"testing"
)

// nearMidnight is 2026-12-12 17:30 in UTC, which is 01:30 on 2026-12-13 in UTC+8.
const nearMidnight = 1797096600

// TestDatesFollowTheLocalZone puts one commit made just after midnight in UTC+8 on the same day in the facts of a list and in history,
// and on the day of the zone that TZ names: every date pmo prints is in the local time zone.
func TestDatesFollowTheLocalZone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "the store begins")
	p.add("feature", "Late work", "--status", "claimed")
	p.commitAt(nearMidnight)
	for _, zone := range []struct{ tz, day string }{{"Asia/Shanghai", "2026-12-13"}, {"UTC", "2026-12-12"}} {
		env := []string{"TZ=" + zone.tz}
		list := runEnv(p.dir, env, pmoBin, "list", "--select", "stage_since,changed", "--titles")
		history := runEnv(p.dir, env, pmoBin, "history", "late-work")
		if list.code != 0 || history.code != 0 {
			t.Fatalf("TZ=%s: list exit %d %s, history exit %d %s", zone.tz, list.code, list.err, history.code, history.err)
		}
		if want := "late-work  Late work  stage_since=" + zone.day + "  changed=" + zone.day + "\n"; list.out != want {
			t.Errorf("TZ=%s: list = %q, want %q", zone.tz, list.out, want)
		}
		if !strings.HasPrefix(history.out, zone.day+"  ") {
			t.Errorf("TZ=%s: history does not start with %s:\n%s", zone.tz, zone.day, history.out)
		}
	}
}
