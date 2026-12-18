package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// short is the short hash that git prints for a commit.
func (m *mergeFixture) short(rev string) string {
	return strings.TrimSpace(m.git("log", "-1", "--format=%h", rev))
}

// stopped makes two branches, other and main, and runs the changes on each, and leaves main checked out.
func (m *mergeFixture) stopped(onOther, onMain func()) {
	m.git("checkout", "-q", "-b", "other")
	onOther()
	m.commit("Change on other")
	m.git("checkout", "-q", m.main)
	onMain()
	m.commit("Change on main")
}

// rebaseStops rebases other onto main and fails the test unless git stops on the store.
func (m *mergeFixture) rebaseStops() {
	m.t.Helper()
	m.git("checkout", "-q", "other")
	if r := run(m.dir, "", "git", "rebase", m.main); r.code == 0 {
		m.t.Fatalf("git rebase should have stopped:\n%s%s", r.out, r.err)
	}
	m.wantUnmerged()
}

func (m *mergeFixture) mergeStops() {
	m.t.Helper()
	if r := run(m.dir, "", "git", "merge", "--no-edit", "other"); r.code == 0 {
		m.t.Fatalf("git merge should have stopped:\n%s%s", r.out, r.err)
	}
	m.wantUnmerged()
}

func (m *mergeFixture) wantUnmerged() {
	m.t.Helper()
	if !strings.Contains(m.git("ls-files", "-u"), "project.pmo") {
		m.t.Fatal("project.pmo should be unmerged")
	}
}

// conflicts runs pmo conflicts, which exits 0 whatever it finds.
func (m *mergeFixture) conflicts(args ...string) string {
	m.t.Helper()
	return m.pmoOK(append([]string{"conflicts"}, args...)...)
}

func wantAll(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("output lacks %q:\n%s", want, got)
		}
	}
}

func TestConflictsOfARebaseNameTheSidesRightly(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(func() { m.pmoOK("set", m.a, "title=Theirs", "status=building") }, func() { m.pmoOK("set", m.a, "title=Ours", "priority=P1") })
	m.rebaseStops()
	got := m.conflicts()
	wantAll(t, got,
		"project.pmo is unmerged in git, with 1 conflict in 1 item",
		"a rebase is stopped",
		"ours    the branch you rebase onto, "+m.main+" ("+m.short(m.main)+" Change on main)",
		"theirs  your commit that is being replayed, from other ("+m.short("REBASE_HEAD")+" Change on other)",
		m.a+"  Ours",
		"  title\n",
		"started from \"Alpha\"",
		"ours         \"Ours\"",
		"theirs       \"Theirs\"")
	if strings.Contains(got, "status") || strings.Contains(got, "priority") {
		t.Errorf("a field that merged by itself is no conflict:\n%s", got)
	}
}

func TestConflictsOfAMergeNameTheSidesRightly(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(func() { m.pmoOK("set", m.a, "title=Theirs") }, func() { m.pmoOK("set", m.a, "title=Ours") })
	m.mergeStops()
	wantAll(t, m.conflicts(),
		"a merge is stopped",
		"ours    the branch you are on, "+m.main+" ("+m.short("HEAD")+" Change on main)",
		"theirs  the branch you merge in, other ("+m.short("MERGE_HEAD")+" Change on other)",
		"started from \"Alpha\"", "ours         \"Ours\"", "theirs       \"Theirs\"")
}

func TestConflictsOfAnItemAddedOnBothSidesWithOneID(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(func() { m.add("feature", "Twin from other", "--id", "twin") }, func() { m.add("feature", "Twin from main", "--id", "twin") })
	m.rebaseStops()
	got := m.conflicts()
	wantAll(t, got, "twin  Twin from main", "item: added on both sides with different content",
		"started from\n      (no such item)", "title: Twin from main", "title: Twin from other")
}

func TestConflictsOfAnItemRemovedOnOneSideAndChangedOnTheOther(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(func() { m.pmoOK("rm", m.b) }, func() { m.pmoOK("set", m.b, "summary=changed on main") })
	m.rebaseStops()
	got := m.conflicts()
	wantAll(t, got, m.b+"  Beta", "item: removed on theirs, changed on ours",
		"title: Beta", "summary: changed on main", "theirs\n      (no such item)")
	// the other way round
	m2 := newMergeFixture(t)
	m2.stopped(func() { m2.pmoOK("set", m2.b, "summary=changed on other") }, func() { m2.pmoOK("rm", m2.b) })
	m2.mergeStops()
	wantAll(t, m2.conflicts(), "item: removed on ours, changed on theirs", "ours\n      (no such item)", "summary: changed on other")
}

func TestConflictsOfABodyShowOnlyTheLinesThatConflict(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.pmoIn("line one\nline two\nline three\n", "set", m.a, "--body", "-")
	m.commit("body")
	m.stopped(
		func() { m.pmoIn("line one\ntheirs two\nline three\n", "set", m.a, "--body", "-") },
		func() { m.pmoIn("line one\nours two\nline three\n", "set", m.a, "--body", "-") })
	m.rebaseStops()
	got := m.conflicts()
	wantAll(t, got, "  body, 1 place that both sides changed",
		"started from\n      | line two\n", "ours\n      | ours two\n", "theirs\n      | theirs two\n")
	if strings.Contains(got, "line one") || strings.Contains(got, "line three") {
		t.Errorf("only the lines that conflict belong in it:\n%s", got)
	}
}

func TestConflictsInTwoItems(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(
		func() { m.pmoOK("set", m.a, "title=Alpha theirs"); m.pmoOK("set", m.b, "summary=theirs") },
		func() { m.pmoOK("set", m.a, "title=Alpha ours"); m.pmoOK("set", m.b, "summary=ours") })
	m.rebaseStops()
	got := m.conflicts()
	wantAll(t, got, "with 2 conflicts in 2 items", m.a+"  Alpha ours", m.b+"  Beta", "  summary\n",
		"started from (none)", "\"Alpha theirs\"", "\"theirs\"")
	check := m.pmo("check")
	if check.code != 0 || !strings.Contains(check.err, "2 original conflicts") || !strings.Contains(check.err, m.a+", "+m.b) {
		t.Errorf("check: exit %d %q", check.code, check.err)
	}
}

func TestConflictsAsJSON(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.pmoIn("line one\nline two\n", "set", m.a, "--body", "-")
	m.commit("body")
	m.stopped(
		func() {
			m.pmoOK("set", m.a, "title=Theirs")
			m.pmoIn("line one\ntheirs two\n", "set", m.a, "--body", "-")
		},
		func() { m.pmoOK("set", m.a, "title=Ours"); m.pmoIn("line one\nours two\n", "set", m.a, "--body", "-") })
	m.rebaseStops()
	var got struct {
		Store     string
		Unmerged  bool
		Operation string
		Ours      struct{ Word, Role, Branch, Commit, Subject string }
		Theirs    struct{ Word, Role, Branch, Commit, Subject string }
		Conflicts []struct {
			ID, Title, Field, Base, Ours, Theirs string
			Hunks                                []struct{ Base, Ours, Theirs []string }
		}
	}
	if err := json.Unmarshal([]byte(m.conflicts("--json")), &got); err != nil {
		t.Fatal(err)
	}
	if got.Store != "project.pmo" || !got.Unmerged || got.Operation != "rebase" || len(got.Conflicts) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got.Ours.Word != "ours" || got.Ours.Branch != m.main || got.Ours.Commit != m.short(m.main) || got.Ours.Subject != "Change on main" {
		t.Errorf("ours %+v", got.Ours)
	}
	if got.Theirs.Word != "theirs" || got.Theirs.Branch != "other" || got.Theirs.Subject != "Change on other" {
		t.Errorf("theirs %+v", got.Theirs)
	}
	title, body := got.Conflicts[0], got.Conflicts[1]
	if title.ID != m.a || title.Field != "title" || title.Base != "Alpha" || title.Ours != "Ours" || title.Theirs != "Theirs" || title.Title != "Ours" {
		t.Errorf("title conflict %+v", title)
	}
	if body.Field != "body" || len(body.Hunks) != 1 || body.Hunks[0].Base[0] != "line two" || body.Hunks[0].Ours[0] != "ours two" || body.Hunks[0].Theirs[0] != "theirs two" {
		t.Errorf("body conflict %+v", body)
	}
}

func TestConflictsOfAStoreThatIsNotUnmerged(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	r := m.pmo("conflicts")
	if r.code != 0 || r.out != "the store is not unmerged in git, so no conflict is waiting\n" || r.err != "" {
		t.Errorf("exit %d %q %q", r.code, r.out, r.err)
	}
	var got struct {
		Unmerged  bool
		Conflicts []string
	}
	if err := json.Unmarshal([]byte(m.conflicts("--json")), &got); err != nil || got.Unmerged || got.Conflicts == nil || len(got.Conflicts) != 0 {
		t.Errorf("json: %+v %v", got, err)
	}
	if c := m.pmo("check"); c.code != 0 || c.err != "" {
		t.Errorf("check: exit %d %q", c.code, c.err)
	}
	// outside git there is no unmerged store either
	dir := t.TempDir()
	if r := run(dir, "", pmoBin, "init"); r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if r := run(dir, "", pmoBin, "conflicts"); r.code != 0 || !strings.Contains(r.out, "not unmerged") {
		t.Errorf("outside git: exit %d %q %q", r.code, r.out, r.err)
	}
}

// The agent settles a conflict with the ordinary commands, marks the store as merged and goes on. The list then
// holds nothing, and the rebase is over.
func TestAfterTheAgentSettlesAConflictTheRebaseGoesOn(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(func() { m.pmoOK("set", m.a, "title=Theirs") }, func() { m.pmoOK("set", m.a, "title=Ours") })
	m.rebaseStops()
	m.pmoOK("set", m.a, "title=Settled by the agent")
	// the list is worked out from the three versions, so it holds until git is told
	wantAll(t, m.conflicts(), "1 conflict in 1 item")
	m.git("add", "-A")
	if got := m.conflicts(); !strings.Contains(got, "not unmerged") {
		t.Errorf("after git add: %s", got)
	}
	r := runEnv(m.dir, []string{"GIT_EDITOR=true"}, "git", "rebase", "--continue")
	if r.code != 0 {
		t.Fatalf("git rebase --continue: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if _, err := os.Stat(filepath.Join(m.dir, ".git", "rebase-merge")); err == nil {
		t.Error("the rebase is not over")
	}
	if got := m.conflicts(); !strings.Contains(got, "not unmerged") {
		t.Errorf("after the rebase: %s", got)
	}
	if list := m.pmoOK("list"); !strings.Contains(list, "Settled by the agent") {
		t.Errorf("list:\n%s", list)
	}
}

func TestCheckRemindsOfConflictsAndStaysAReminder(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.stopped(func() { m.pmoOK("set", m.a, "title=Theirs") }, func() { m.pmoOK("set", m.a, "title=Ours") })
	m.rebaseStops()
	r := m.pmo("check")
	want := "pmo: reminder: git holds the store as unmerged with 1 original conflict, which `pmo conflicts` lists (1): " + m.a + "\n"
	if r.code != 0 || r.out != "" || noHints(r.err) != want {
		t.Errorf("exit %d\nstdout %q\nstderr %q\nwant   %q", r.code, r.out, r.err, want)
	}
	m.pmoOK("set", m.a, "title=Settled")
	wantAll(t, m.conflicts(), "the original conflicts", "working tree", "Ours", "Theirs")
	m.git("add", "-A")
	if r := m.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("once git is told: exit %d %q", r.code, r.err)
	}
}

// A store that lies in a folder of the repository works the same way.
func TestConflictsOfAStoreInAFolder(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	root := t.TempDir()
	if r := run(root, "", "git", "init", "-q"); r.code != 0 {
		t.Fatal(r.err)
	}
	dir := filepath.Join(root, "app")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	p := &project{t: t, dir: dir}
	p.pmoOK("init")
	a := p.add("feature", "Alpha")
	m := &mergeFixture{project: p, a: a}
	m.git("add", "-A")
	m.git("commit", "-q", "-m", "base")
	m.main = strings.TrimSpace(m.git("branch", "--show-current"))
	m.stopped(func() { m.pmoOK("set", a, "title=Theirs") }, func() { m.pmoOK("set", a, "title=Ours") })
	m.rebaseStops()
	wantAll(t, m.conflicts(), "app/project.pmo is unmerged in git, with 1 conflict in 1 item",
		"started from \"Alpha\"", "ours         \"Ours\"", "theirs       \"Theirs\"",
		"git add app/project.pmo")
	if r := m.pmo("check"); r.code != 0 || !strings.Contains(r.err, "1 original conflict") {
		t.Errorf("check: exit %d %q", r.code, r.err)
	}
	// from the repository root, the store of the folder is not the one that is asked about
	if r := run(root, "", pmoBin, "conflicts"); r.code == 0 || !strings.Contains(r.err, "project.pmo") {
		t.Errorf("from the root: exit %d %q %q", r.code, r.out, r.err)
	}
}
