package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mergeFixture is a repository with a committed store of three features on its main branch.
type mergeFixture struct {
	*project
	main    string
	a, b, c string
}

var mergeSeed = seededProject(func(p *project) mergeFixture {
	var m mergeFixture
	m.a = p.add("feature", "Alpha", "--summary", "the first")
	m.b = p.add("feature", "Beta")
	m.c = p.add("feature", "Gamma")
	p.add("design", "A rule") // the docs of the plan are not written, so a design is what puts a doc in the repository
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "base")
	if st := p.git("status", "--porcelain"); st != "" {
		p.t.Fatalf("the lock file or a generated file is not ignored:\n%s", st)
	}
	m.main = strings.TrimSpace(p.git("branch", "--show-current"))
	return m
})

func newMergeFixture(t *testing.T) *mergeFixture {
	t.Helper()
	p, m := mergeSeed(t)
	m.project = p
	return &m
}

func (m *mergeFixture) commit(msg string) {
	m.git("add", "-A")
	m.git("commit", "-q", "-m", msg)
}

// diverge makes two branches that touch different regions of the docs, and leaves main checked out.
func (m *mergeFixture) diverge() {
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("set", m.a, "status=building")
	m.add("checkpoint", "Added on other")
	m.commit("other")
	m.git("checkout", "-q", m.main)
	m.pmoOK("set", m.c, "priority=P1")
	m.add("feature", "Added on main")
	m.commit("main")
}

func (m *mergeFixture) wantMergedStore() {
	m.t.Helper()
	list := m.pmoOK("list")
	for _, want := range []string{"Added on other", "Added on main", "Alpha", "Beta", m.a + "  1  building  -  feature  Alpha", m.c + "  3  idea  P1  feature  Gamma"} {
		if !strings.Contains(list, want) {
			m.t.Errorf("merged list lacks %q:\n%s", want, list)
		}
	}
	if got := m.pmoOK("check"); got != "" {
		m.t.Errorf("check: %q", got)
	}
	if unmerged := m.git("ls-files", "-u"); unmerged != "" {
		m.t.Errorf("unmerged files:\n%s", unmerged)
	}
	// the docs may differ from the store only by what git could not tell; render settles them
	m.pmoOK("render")
	m.pmoOK("render", "--check")
}

func TestGitMergesDifferentRegionsCleanly(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.diverge()
	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code != 0 {
		t.Fatalf("git merge: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if strings.Contains(r.err, "out of date") {
		t.Errorf("the docs merged cleanly, nothing should be out of date: %s", r.err)
	}
	// without any render, the merged docs already match the store
	if c := m.pmo("render", "--check"); c.code != 0 {
		t.Errorf("render --check after a clean merge: exit %d %q", c.code, c.out)
	}
	m.wantMergedStore()
	// the merged file is already canonical: a command that changes nothing leaves the bytes alone
	before := m.storeText()
	m.pmoOK("set", m.a, "status=building")
	if m.storeText() != before {
		t.Error("the merge result is not canonical")
	}
}

func TestGitRebaseDifferentRegionsCleanly(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.diverge()
	m.git("checkout", "-q", "other")
	if r := run(m.dir, "", "git", "rebase", m.main); r.code != 0 {
		t.Fatalf("git rebase: exit %d\n%s%s", r.code, r.out, r.err)
	}
	m.wantMergedStore()
}

// The merge driver alone, as in a repository with hooks of its own, where init writes none.
func TestGitMergeOfTheSameDocLinesLeavesTheDocStaleNotUnmerged(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.git("config", "core.hooksPath", "none")
	m.git("checkout", "-q", "-b", "other")
	m.add("design", "Appended on other")
	m.commit("other")
	m.git("checkout", "-q", m.main)
	m.add("design", "Appended on main")
	m.commit("main")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code != 0 {
		t.Fatalf("git merge must not stop on a doc: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.err, "DESIGNS.md is out of date") || !strings.Contains(r.err, "pmo render") {
		t.Errorf("stderr should say the doc is out of date:\n%s", r.err)
	}
	if unmerged := m.git("ls-files", "-u"); unmerged != "" {
		t.Errorf("unmerged files:\n%s", unmerged)
	}
	if got := m.read("DESIGNS.md"); strings.Contains(got, "<<<<<<<") || !strings.Contains(got, "Appended on main") || strings.Contains(got, "Appended on other") {
		t.Errorf("the doc should be ours, without markers:\n%s", got)
	}
	if c := m.pmo("render", "--check"); c.code != 4 || !strings.HasPrefix(c.out, "DESIGNS.md  out-of-date") {
		t.Errorf("render --check: exit %d %q", c.code, c.out)
	}
	m.pmoOK("render")
	m.pmoOK("render", "--check")
	if got := m.read("DESIGNS.md"); !strings.Contains(got, "Appended on other") || !strings.Contains(got, "Appended on main") {
		t.Errorf("render did not fix the doc:\n%s", got)
	}
}

func TestGitMergeConflictOnTheSameField(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("set", m.a, "title=Theirs")
	m.commit("other")
	m.git("checkout", "-q", m.main)
	m.pmoOK("set", m.a, "title=Ours")
	m.commit("main")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code == 0 {
		t.Fatalf("git merge should have stopped on a conflict:\n%s%s", r.out, r.err)
	}
	if want := "conflict " + m.a + " title: ours \"Ours\", theirs \"Theirs\""; !strings.Contains(r.err, want) {
		t.Errorf("stderr lacks %q:\n%s", want, r.err)
	}
	if unmerged := m.git("ls-files", "-u"); !strings.Contains(unmerged, "project.pmo") {
		t.Errorf("project.pmo should be unmerged:\n%s", unmerged)
	}
	// the file holds ours for the field and is still a valid store
	if list := m.pmoOK("list"); !strings.Contains(list, "Ours") || strings.Contains(list, "Theirs") {
		t.Errorf("list:\n%s", list)
	}
}

func TestMergeFileExitCodeAndStderr(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	dir := t.TempDir()
	basePath, oursPath, theirsPath := filepath.Join(dir, "base"), filepath.Join(dir, "ours"), filepath.Join(dir, "theirs")
	base := m.read("project.pmo") // the files as they are, in either form
	m.pmoOK("set", m.a, "title=Ours")
	ours := m.read("project.pmo")
	m.write("project.pmo", base)
	m.pmoOK("set", m.a, "title=Theirs", "summary=")
	theirs := m.read("project.pmo")
	for path, text := range map[string]string{basePath: base, oursPath: ours, theirsPath: theirs} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	r := run(dir, "", pmoBin, "merge-file", basePath, oursPath, theirsPath)
	if r.code != 1 || r.out != "" {
		t.Fatalf("exit %d, stdout %q", r.code, r.out)
	}
	if r.err != "conflict "+m.a+" title: ours \"Ours\", theirs \"Theirs\"\n" {
		t.Errorf("stderr: %q", r.err)
	}
	merged := run(dir, "", pmoBin, "text", oursPath).out
	// ours wins the field in conflict, and their other change (the summary) is applied
	if !strings.Contains(merged, "title: Ours\n") || strings.Contains(merged, "summary:") {
		t.Errorf("merged:\n%s", merged)
	}
	// a clean merge exits 0 and prints nothing
	if err := os.WriteFile(theirsPath, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := run(dir, "", pmoBin, "merge-file", basePath, oursPath, theirsPath); r.code != 0 || r.err != "" {
		t.Errorf("clean merge: exit %d %q", r.code, r.err)
	}
	// a broken input is a failure and leaves ours alone
	if err := os.WriteFile(theirsPath, []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := run(dir, "", pmoBin, "merge-file", basePath, oursPath, theirsPath); r.code != 1 {
		t.Errorf("broken input: exit %d", r.code)
	}
}

func TestGitMergeBodyConflictLeavesMarkers(t *testing.T) {
	t.Parallel()
	m := newMergeFixture(t)
	m.pmoIn("line one\nline two\n", "set", m.a, "--body", "-")
	m.commit("body")
	m.git("checkout", "-q", "-b", "other")
	m.pmoIn("line one\ntheirs two\n", "set", m.a, "--body", "-")
	m.commit("other")
	m.git("checkout", "-q", m.main)
	m.pmoIn("line one\nours two\n", "set", m.a, "--body", "-")
	m.commit("main")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code == 0 || !strings.Contains(r.err, "conflict "+m.a+" body") {
		t.Fatalf("exit %d\n%s%s", r.code, r.out, r.err)
	}
	if c := m.pmo("check"); c.code != 4 || !strings.Contains(c.out, m.a+"  merge-markers") {
		t.Errorf("check should list the markers: exit %d %q", c.code, c.out)
	}
}
