package e2e

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// day is the moment of noon on a day after 1970-01-01, so that its date is the same in every time zone.
func day(n int) int {
	const secondsADay, noon = 86400, 43200
	return n*secondsADay + noon
}

// historyOf prints the changes of an item, with the short names of the commits put away, since they differ from run to run.
func (p *project) historyOf(id string) string {
	p.t.Helper()
	out := p.pmoOK("history", id)
	return regexp.MustCompile(`(?m)^(\S+)  [0-9a-f]{7}  `).ReplaceAllString(out, "$1  #  ")
}

func wantExactly(t *testing.T, got string, want ...string) {
	t.Helper()
	if got != strings.Join(want, "\n")+"\n" {
		t.Errorf("got:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

// Every change of an item has its words, newest first, by commit.
func TestHistorySaysEveryChangeOfAnItem(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	p.add("feature", "Box")
	p.add("checkpoint", "First step")
	p.add("eval", "Speed")
	commitTwoWithLinks(t, p)
	p.pmoOK("set", "one", "status=building", "title=Uno", "summary=short", "priority=P1", "class=magical", "effort=M")
	p.pmoIn("a body\n", "set", "one", "--body", "-")
	p.commitAt(day(2))
	p.pmoOK("move", "one", "--in", "box")
	p.pmoOK("set", "one", "proof=a run", "note=look")
	p.pmoOK("tag", "one", "model")
	p.pmoOK("link", "one", "must-pass", "speed")
	p.pmoOK("plan", "one", "--in", "first-step")
	p.commitAt(day(3))
	p.pmoOK("move", "one", "--root")
	p.pmoOK("set", "one", "proof=", "note=")
	p.pmoOK("untag", "one", "model")
	p.pmoOK("unlink", "one", "must-pass", "speed")
	p.pmoOK("unlink", "first-step", "delivers", "one")
	p.commitAt(day(4))
	wantExactly(t, p.historyOf("one"),
		"1970-01-05  #  moved to the top",
		"1970-01-05  #  proof cleared",
		"1970-01-05  #  note cleared",
		"1970-01-05  #  tag − model",
		"1970-01-05  #  link − must-pass speed",
		"1970-01-05  #  taken out of first-step",
		"1970-01-04  #  moved under box",
		"1970-01-04  #  proof set",
		"1970-01-04  #  note set",
		"1970-01-04  #  tag + model",
		"1970-01-04  #  link + must-pass speed",
		"1970-01-04  #  planned in first-step",
		"1970-01-03  #  status idea → building",
		`1970-01-03  #  title "One" → "Uno"`,
		"1970-01-03  #  summary changed",
		"1970-01-03  #  body changed",
		"1970-01-03  #  priority - → P1",
		"1970-01-03  #  class - → magical",
		"1970-01-03  #  effort - → M",
		"1970-01-02  #  added",
	)
	// the delivery link is said on the item delivered, and not on the checkpoint
	if got := p.historyOf("first-step"); strings.Contains(got, "delivers") {
		t.Errorf("the checkpoint says the delivery link:\n%s", got)
	}
}

// commitTwoWithLinks commits a new item with its links on the first day, and checks that the links it came with are in its
// history, one line for each kind.
func commitTwoWithLinks(t *testing.T, p *project) {
	t.Helper()
	p.add("issue", "Two")
	p.pmoInOK("link two relates one\nlink two relates box\nplan two --in first-step\n", "batch")
	p.commitAt(day(1))
	wantExactly(t, p.historyOf("two"),
		"1970-01-02  #  added",
		"1970-01-02  #  link + relates box, one",
		"1970-01-02  #  planned in first-step",
	)
}

// An item is followed through a new ID, a removal and what is not committed yet.
func TestHistoryFollowsRenamesAndTheWorkingTree(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	p.commitAt(day(1))
	p.pmoOK("rename", "one", "uno")
	p.commitAt(day(2))
	p.pmoOK("set", "uno", "status=building")
	wantExactly(t, p.historyOf("uno"),
		"now  -  status idea → building",
		"1970-01-03  #  renamed from one",
		"1970-01-02  #  added",
	)
	wantExactly(t, p.historyOf("one"),
		"now  -  status idea → building",
		"1970-01-03  #  renamed from one",
		"1970-01-02  #  added",
	)
	p.pmoOK("rm", "uno")
	p.commitAt(day(3))
	got := p.historyOf("uno")
	if !strings.HasPrefix(got, "1970-01-04  #  removed\n") {
		t.Errorf("a removed item:\n%s", got)
	}
	if r := p.pmo("history", "never-was"); r.code != 1 || !failedOnly(r.out, "never-was") {
		t.Errorf("an ID no item had: exit %d\n%s%s", r.code, r.out, r.err)
	}
}

func TestHistoryLimitAndJSON(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	p.commitAt(day(1))
	p.pmoOK("set", "one", "status=building")
	p.commitAt(day(2))
	p.pmoOK("set", "one", "status=claimed")
	r := p.pmo("history", "one", "--limit", "2")
	if r.code != 0 || strings.Count(r.out, "\n") != 2 || r.err != "pmo: showing 2 of 3\n" {
		t.Errorf("--limit 2: exit %d\n%s%s", r.code, r.out, r.err)
	}
	var lines []map[string]string
	if err := json.Unmarshal([]byte(p.pmoOK("history", "one", "--json")), &lines); err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"date": "now", "commit": "", "change": "status building → claimed", "field": "status", "from": "building", "to": "claimed"},
		{"date": "1970-01-03", "change": "status idea → building", "field": "status", "from": "idea", "to": "building"},
		{"date": "1970-01-02", "change": "added", "field": "item", "from": "", "to": "one"},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %v", lines)
	}
	for i, w := range want {
		if len(lines[i]["commit"]) != 7 && i > 0 {
			t.Errorf("line %d: commit %q", i, lines[i]["commit"])
		}
		for k, v := range w {
			if lines[i][k] != v {
				t.Errorf("line %d: %s = %q; want %q", i, k, lines[i][k], v)
			}
		}
	}
}

// Before the first commit everything is not committed yet, and outside git there is no history to read.
func TestHistoryWithoutCommitsAndOutsideGit(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	if r := p.pmo("history", "one"); r.code != 0 || r.out != "now  -  added\n" {
		t.Errorf("before the first commit: exit %d\n%s%s", r.code, r.out, r.err)
	}
	dir := t.TempDir()
	if r := run(dir, "", pmoBin, "init"); r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	run(dir, "", pmoBin, "add", "feature", "One")
	for _, args := range [][]string{{"history", "one"}, {"diff"}} {
		r := run(dir, "", pmoBin, args...)
		if r.code != 1 || !failedOnly(r.out, "not in a git repository") || !strings.Contains(r.err, "not in a git repository") {
			t.Errorf("%v outside git: exit %d\n%s%s", args, r.code, r.out, r.err)
		}
	}
}

func TestDiffWithAnUnbornHead(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if out := p.pmoOK("diff"); out != "" {
		t.Errorf("an empty first store prints nothing: %q", out)
	}
	p.add("feature", "One")
	wantExactly(t, p.pmoOK("diff"), "+ one  feature  One")
	for _, ref := range []string{"HEAD", "no-such-ref"} {
		r := p.pmo("diff", ref)
		if r.code != 1 || !strings.Contains(r.err, "git knows no commit "+ref) {
			t.Errorf("explicit %s: %+v", ref, r)
		}
	}
}

func TestDiffBetweenCommitsAndTheWorkingTree(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One")
	p.add("feature", "Two")
	p.commitAt(day(1))
	first := strings.TrimSpace(p.git("rev-parse", "HEAD"))
	p.pmoOK("set", "one", "status=building")
	p.pmoOK("rename", "two", "deux")
	p.add("issue", "Three")
	p.commitAt(day(2))
	if out := p.pmoOK("diff"); out != "" {
		t.Errorf("no change prints nothing:\n%s", out)
	}
	wantExactly(t, p.pmoOK("diff", first, "HEAD"),
		"~ one  status idea → building",
		"~ deux  renamed from two",
		"+ three  issue  Three",
	)
	p.pmoOK("rm", "three")
	p.pmoOK("set", "deux", "title=Zwei")
	wantExactly(t, p.pmoOK("diff"),
		`~ deux  title "Two" → "Zwei"`,
		"- three  issue  Three",
	)
	var lines []map[string]string
	if err := json.Unmarshal([]byte(p.pmoOK("diff", "--json")), &lines); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[1]["id"] != "three" || lines[1]["kind"] != "issue" || lines[1]["field"] != "item" || lines[1]["from"] != "three" {
		t.Errorf("--json: %v", lines)
	}
	if r := p.pmo("diff", "no-such-ref"); r.code != 1 || !failedOnly(r.out, "no-such-ref") || !strings.Contains(r.err, "no-such-ref") {
		t.Errorf("an unknown ref: exit %d\n%s%s", r.code, r.out, r.err)
	}
}

// A packed store reads as the text form does, and so does a commit where the store was in text form.
func TestHistoryAndDiffReadPackedStores(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "packs the store itself")
	p := newProject(t)
	p.add("feature", "One")
	p.commitAt(day(1))
	p.pmoOK("upgrade")
	p.pmoOK("set", "one", "status=building")
	p.commitAt(day(2))
	p.pmoOK("set", "one", "status=claimed")
	p.commitAt(day(3))
	wantExactly(t, p.historyOf("one"),
		"1970-01-04  #  status building → claimed",
		"1970-01-03  #  status idea → building",
		"1970-01-02  #  added",
	)
	wantExactly(t, p.pmoOK("diff", "HEAD~2", "HEAD"), "~ one  status idea → claimed")
}

func TestHistoryAndDiffShowWhereATasksetApplies(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("taskset", "Suite", "--on", "feature", "--scope", "internal")
	p.commitAt(day(1))
	p.pmoOK("set", "suite", "on=task,checkpoint", "scope=cmd,specs")
	p.commitAt(day(2))
	wantExactly(t, p.historyOf("suite"),
		"1970-01-03  #  scope − internal",
		"1970-01-03  #  scope + cmd, specs",
		"1970-01-03  #  on − feature",
		"1970-01-03  #  on + checkpoint, task",
		"1970-01-02  #  added",
	)
	wantExactly(t, p.pmoOK("diff", "HEAD~", "HEAD"),
		"~ suite  scope − internal",
		"~ suite  scope + cmd",
		"~ suite  scope + specs",
		"~ suite  on − feature",
		"~ suite  on + checkpoint",
		"~ suite  on + task",
	)
}
