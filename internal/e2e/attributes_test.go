package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// wantFactsInAWrittenDoc checks the line under the heading of a screen, which is in a doc that pmo writes.
func wantFactsInAWrittenDoc(t *testing.T) {
	t.Helper()
	q := newProject(t)
	q.pmoOK("add", "screen", "Home", "--priority", "P1", "--tag", "ux", "--tag", "api")
	if doc := q.read("UIUX.md"); !strings.Contains(doc, "`home` · 💭 idea · P1 · #api #ux\n") {
		t.Errorf("UIUX.md:\n%s", doc)
	}
}

func TestClassEffortAndTagsOnAnItem(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "Push back", "--priority", "P1", "--class", "magical", "--effort", "M", "--tag", "ux", "--tag", "api,core")
	p.add("feature", "Plain one")
	p.add("feature", "Small must", "--class", "must-have", "--effort", "S", "--tag", "api")
	p.add("task", "A task", "--effort", "XL")

	out := p.pmoOK("show", "push-back")
	for _, want := range []string{"priority: P1\n", "class:    magical\n", "effort:   M\n", "tags:     api core ux\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("show lacks %q:\n%s", want, out)
		}
	}
	// the line under the heading of a doc that is written: ID, status, priority, tags
	wantFactsInAWrittenDoc(t)
	// filters: one value, several with a comma, a repeated flag
	ids := func(args ...string) string {
		var got []string
		for line := range strings.SplitSeq(strings.TrimSpace(p.pmoOK(append([]string{"list"}, args...)...)), "\n") {
			if line != "" {
				got = append(got, strings.Fields(line)[0])
			}
		}
		return strings.Join(got, " ")
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--class", "magical"}, "push-back"},
		{[]string{"--class", "magical,must-have"}, "push-back small-must"},
		{[]string{"--class", "magical", "--class", "must-have"}, "push-back small-must"},
		{[]string{"--effort", "S"}, "small-must"},
		{[]string{"--effort", "XL"}, "a-task"},
		{[]string{"--tag", "api"}, "push-back small-must"},
		{[]string{"--tag", "ux,api"}, "push-back small-must"},
		{[]string{"--tag", "ux", "--class", "magical", "--effort", "M"}, "push-back"},
		{[]string{"--tag", "nothing"}, ""},
	} {
		if got := ids(c.args...); got != c.want {
			t.Errorf("list %v: %q, want %q", c.args, got, c.want)
		}
	}
	// --json carries them
	var item map[string]any
	if err := json.Unmarshal([]byte(p.pmoOK("show", "push-back", "--json")), &item); err != nil {
		t.Fatal(err)
	}
	if item["class"] != "magical" || item["effort"] != "M" || !slices.Equal(toStrings(item["tags"]), []string{"api", "core", "ux"}) {
		t.Errorf("json: %v", item)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--json", "--tag", "ux")), &rows); err != nil || len(rows) != 1 || rows[0]["class"] != "magical" {
		t.Errorf("list --json: %v %v", err, rows)
	}
	// set changes them, and an empty value removes them
	p.pmoOK("set", "plain-one", "class=normal", "effort=L")
	p.pmoOK("set", "push-back", "class=", "effort=")
	if out := p.pmoOK("show", "push-back"); strings.Contains(out, "class:") || strings.Contains(out, "effort:") {
		t.Errorf("an empty value removes the field:\n%s", out)
	}
	if out := p.pmoOK("show", "plain-one"); !strings.Contains(out, "class:    normal") || !strings.Contains(out, "effort:   L") {
		t.Errorf("show:\n%s", out)
	}
}

func toStrings(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, x := range list {
		s, _ := x.(string)
		out = append(out, s)
	}
	return out
}

func TestValuesOfTheAttributesAreChecked(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "A feature")
	p.add("task", "A task")
	p.add("doc", "A doc", "--path", "a.md")
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"set", "a-feature", "class=great"}, "class"},
		{[]string{"set", "a-feature", "effort=XXL"}, "effort"},
		{[]string{"add", "feature", "Other", "--class", "great"}, "class"},
		{[]string{"add", "feature", "Other", "--effort", "huge"}, "effort"},
		{[]string{"add", "feature", "Other", "--tag", "Bad_Tag"}, "tag"},
		{[]string{"set", "a-task", "class=magical"}, "takes no class"},
		{[]string{"set", "a-doc", "effort=M"}, "takes no effort"},
		{[]string{"set", "a-doc", "priority=P1"}, "takes no priority"},
		{[]string{"list", "--class", "great"}, "class"},
		{[]string{"list", "--effort", "huge"}, "effort"},
	} {
		if r := p.pmo(c.args...); r.code != 1 || !strings.Contains(r.err, c.want) || !failedOnly(r.out, c.want) {
			t.Errorf("%v: exit %d %q, want a failure mentioning %q", c.args, r.code, r.err, c.want)
		}
	}
	// a hand-edited store with a value the preset rules out is reported by check
	text := strings.Replace(p.storeText(), "title: A feature\n", "title: A feature\n\nclass: bogus\n\neffort: huge\n", 1)
	p.putStore(text)
	r := p.pmo("check")
	if r.code != 4 || !strings.Contains(r.out, "a-feature  unknown-class") || !strings.Contains(r.out, "a-feature  unknown-effort") {
		t.Errorf("check: exit %d %q", r.code, r.out)
	}
}

func TestTagAndUntag(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "One", "--tag", "performance", "--tag", "interfaces")
	p.add("feature", "Two")
	r := p.pmo("tag", "two", "ux", "api")
	if r.code != 0 || r.out != "two  api ux\n" || noHints(r.err) != "" {
		t.Fatalf("tag: exit %d %q %q", r.code, r.out, r.err)
	}
	// adding what is there, and removing what is not, change nothing
	stored := p.storeText()
	if r := p.pmo("tag", "two", "ux"); r.out != "two  api ux\n" || p.storeText() != stored {
		t.Errorf("tag again: %q", r.out)
	}
	if r := p.pmo("untag", "two", "missing-tag"); r.out != "two  api ux\n" || p.storeText() != stored {
		t.Errorf("untag of a tag it lacks: %q", r.out)
	}
	if r := p.pmo("untag", "two", "api", "ux"); r.out != "two  -\n" || strings.Contains(p.storeText(), "tag: api") {
		t.Errorf("untag: %q", r.out)
	}
	// a tag that is new and close to another gets a note on stderr, and is added all the same
	for _, c := range []struct{ tag, close string }{
		{"perf0rmance", "performance (1)"},
		{"interface", "interfaces (1)"},
		{"perf", "performance (1)"},
	} {
		r := p.pmo("tag", "two", c.tag)
		if r.code != 0 || !strings.Contains(r.err, "new to the project") || !strings.Contains(r.err, c.close) {
			t.Errorf("tag %s: exit %d stderr %q, want a note naming %q", c.tag, r.code, r.err, c.close)
		}
		if !strings.HasPrefix(r.out, "two  ") || !strings.Contains(r.out, c.tag) {
			t.Errorf("tag %s printed %q", c.tag, r.out)
		}
	}
	// no note for a tag some item has, for one far from all, or for a very short one
	for _, tag := range []string{"performance", "database", "ui"} {
		if r := p.pmo("tag", "two", tag); noHints(r.err) != "" {
			t.Errorf("tag %s: unexpected note %q", tag, r.err)
		}
	}
	// the # of a doc and a comma are accepted; a bad tag is refused
	if r := p.pmo("tag", "two", "#web,mobile"); r.code != 0 || !strings.Contains(r.out, "mobile") || !strings.Contains(r.out, "web") {
		t.Errorf("tag #web,mobile: %d %q", r.code, r.out)
	}
	for _, args := range [][]string{{"tag", "two", "Bad_Tag"}, {"tag", "two", "x"}} {
		if r := p.pmo(args...); r.code != 1 || !strings.Contains(r.err, "tag") {
			t.Errorf("%v: exit %d %q", args, r.code, r.err)
		}
	}
	for _, args := range [][]string{{"tag"}, {"tag", "two"}, {"untag", "two"}} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
	p.pmoOK("render", "--check")
}

func TestNumberedSiblingTagsDoNotWarnAsClose(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Items", "--id", "items")
	for _, tag := range []string{"cp1", "cp2", "cp3", "cp10", "cp12", "phase-1", "phase-2", "phase-10"} {
		if r := p.pmo("tag", "items", tag); r.code != 0 || noHints(r.err) != "" {
			t.Errorf("sibling numbered tag %s: exit %d stderr %q", tag, r.code, r.err)
		}
	}
	// genuine typos still warn even when ending with a digit
	if r := p.pmo("tag", "items", "cq1"); r.code != 0 || !strings.Contains(r.err, "cp1") {
		t.Errorf("typo cq1 expected warning naming cp1, got exit %d %q", r.code, r.err)
	}
}

func TestTagsMergeThroughGitAndClassConflicts(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("feature", "Shared", "--class", "magical")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "base")
	main := strings.TrimSpace(p.git("branch", "--show-current"))
	p.git("checkout", "-q", "-b", "other")
	p.pmoOK("tag", "shared", "from-other")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "other")
	p.git("checkout", "-q", main)
	p.pmoOK("tag", "shared", "from-main")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "main")
	if r := run(p.dir, "", "git", "merge", "--no-edit", "other"); r.code != 0 {
		t.Fatalf("merge: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if out := p.pmoOK("show", "shared"); !strings.Contains(out, "tags:     from-main from-other\n") {
		t.Errorf("both tags must be there:\n%s", out)
	}
	// both branches changed the line under the heading, so the doc is one step behind, and render settles it
	p.pmoOK("render")
	p.pmoOK("render", "--check")

	// a class changed to different values on two branches is a conflict, as any scalar
	q := newProject(t)
	q.add("feature", "Shared", "--class", "magical")
	q.git("add", "-A")
	q.git("commit", "-q", "-m", "base")
	main = strings.TrimSpace(q.git("branch", "--show-current"))
	q.git("checkout", "-q", "-b", "other")
	q.pmoOK("set", "shared", "class=normal")
	q.git("add", "-A")
	q.git("commit", "-q", "-m", "other")
	q.git("checkout", "-q", main)
	q.pmoOK("set", "shared", "class=must-have")
	q.git("add", "-A")
	q.git("commit", "-q", "-m", "main")
	r := run(q.dir, "", "git", "merge", "--no-edit", "other")
	if r.code == 0 || !strings.Contains(r.err, `conflict shared class: ours "must-have", theirs "normal"`) {
		t.Errorf("exit %d\n%s%s", r.code, r.out, r.err)
	}
}
