package e2e

import (
	"encoding/json"
	"testing"
)

func historyChanges(t *testing.T, p *project, args ...string) []map[string]string {
	t.Helper()
	var rows []map[string]string
	if err := json.Unmarshal([]byte(p.pmoOK(append(args, "--json")...)), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestHistoryMergeShowsOldAndSurvivingAssignments(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint First
add checkpoint Second
add feature Host
add task One --in host
add task Two
plan host --in first
plan two --in second
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("merge", "one", "--into", "two")
	const from = "one (first via host) and two (second)"
	const to = "two (second)"
	const change = "merged " + from + " into " + to
	wantExactly(t, p.pmoOK("diff"), "~ two  "+change)
	p.commitAt(day(2))
	for _, args := range [][]string{{"diff", "HEAD~", "HEAD"}, {"history", "two"}} {
		got := historyChanges(t, p, args...)
		if len(got) == 0 || got[0]["field"] != "merge" || got[0]["from"] != from || got[0]["to"] != to {
			t.Errorf("%v: %v", args, got)
		}
	}
	p.pmoOK("rename", "two", "kept")
	for _, id := range []string{"kept", "two", "one"} {
		wantExactly(t, p.historyOf(id),
			"now  -  renamed from two",
			"1970-01-03  #  "+change,
			"1970-01-02  #  added",
			"1970-01-02  #  planned in second",
		)
	}
}

func TestHistoryMergeKeepsBothDirectAssignments(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint First
add checkpoint Second
add feature One
add feature Two
plan one --in first
plan two --in second
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("merge", "one", "--into", "two")
	const change = "merged one (first) and two (second) into two (first, second)"
	wantExactly(t, p.pmoOK("diff"), "~ two  "+change)
	wantExactly(t, p.historyOf("two"),
		"now  -  "+change,
		"1970-01-02  #  added",
		"1970-01-02  #  planned in second",
	)
	p.pmoOK("plan", "two", "--in", "second")
	wantExactly(t, p.pmoOK("diff"), "~ two  merged one (first) and two (second) into two (second)")
}

func TestHistoryLinkResultsBelongToOneTarget(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "the fixture uses packed stores directly")
	p := newPackedProject(t)
	p.pmoInOK(`
add feature One
add feature Two
add taskset Suite
add eval Speed
link one must-pass suite
link two must-pass suite
link one must-pass speed
link two must-pass speed
`, "batch")
	p.commitAt(day(1))
	p.pmoOK("link", "one", "must-pass", "suite", "result=met")
	wantExactly(t, p.pmoOK("diff"), "~ one  must-pass suite result - → met")
	p.commitAt(day(2))
	p.pmoOK("link", "one", "must-pass", "suite", "result=missed")
	p.commitAt(day(3))
	p.pmoOK("link", "one", "must-pass", "suite", "result=")
	p.pmoOK("set", "speed", "value=10", "result=met", "proof=run")
	wantExactly(t, p.historyOf("one"),
		"now  -  must-pass suite result missed → -",
		"1970-01-04  #  must-pass suite result met → missed",
		"1970-01-03  #  must-pass suite result - → met",
		"1970-01-02  #  added",
		"1970-01-02  #  link + must-pass speed, suite",
	)
	wantExactly(t, p.historyOf("two"), "1970-01-02  #  added", "1970-01-02  #  link + must-pass speed, suite")
	wantExactly(t, p.pmoOK("diff", "HEAD~", "HEAD"), "~ one  must-pass suite result met → missed")
	for _, args := range [][]string{{"diff"}, {"history", "one"}} {
		got := historyChanges(t, p, args...)
		if len(got) == 0 || got[0]["field"] != "link-result" || got[0]["link"] != "must-pass suite" ||
			got[0]["from"] != "missed" || got[0]["to"] != "" {
			t.Errorf("%v: %v", args, got)
		}
	}
}
