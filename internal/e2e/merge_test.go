package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mergeFixture is a repository with a committed store of two features on its main branch.
type mergeFixture struct {
	*project
	main string
	a, b string
}

func newMergeFixture(t *testing.T) *mergeFixture {
	p := newProject(t)
	m := &mergeFixture{project: p}
	m.a = p.add("feature", "Alpha", "--summary", "the first")
	m.b = p.add("feature", "Beta")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "base")
	if st := p.git("status", "--porcelain"); st != "" {
		t.Fatalf("the lock file or a generated file is not ignored:\n%s", st)
	}
	m.main = strings.TrimSpace(p.git("branch", "--show-current"))
	return m
}

func (m *mergeFixture) commit(msg string) {
	m.git("add", "-A")
	m.git("commit", "-q", "-m", msg)
}

func TestGitMergesDifferentFieldsAndAddedItemsCleanly(t *testing.T) {
	m := newMergeFixture(t)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("set", m.a, "status=building")
	m.add("feature", "Added on other")
	m.commit("other")
	m.git("checkout", "-q", m.main)
	m.pmoOK("set", m.a, "priority=P1")
	m.add("feature", "Added on main")
	m.commit("main")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code != 0 {
		t.Fatalf("git merge: exit %d\n%s%s", r.code, r.out, r.err)
	}
	list := m.pmoOK("list")
	for _, want := range []string{"Added on other", "Added on main", "Alpha", "Beta"} {
		if !strings.Contains(list, want) {
			t.Errorf("merged list lacks %q:\n%s", want, list)
		}
	}
	if !strings.Contains(list, m.a+"  1  building  P1  feature  Alpha") {
		t.Errorf("both field changes should survive:\n%s", list)
	}
	if got := m.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
	// the merged file is already canonical: a command that changes nothing leaves the bytes alone
	before := m.read("project.pmo")
	m.pmoOK("set", m.a, "status=building")
	if m.read("project.pmo") != before {
		t.Error("the merge result is not canonical")
	}
}

func TestGitMergeConflictOnTheSameField(t *testing.T) {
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
	m := newMergeFixture(t)
	dir := t.TempDir()
	basePath, oursPath, theirsPath := filepath.Join(dir, "base"), filepath.Join(dir, "ours"), filepath.Join(dir, "theirs")
	base := m.read("project.pmo")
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
	merged, err := os.ReadFile(filepath.Clean(oursPath))
	if err != nil {
		t.Fatal(err)
	}
	// ours wins the field in conflict, and their other change (the summary) is applied
	if !strings.Contains(string(merged), "title: Ours\n") || strings.Contains(string(merged), "summary:") {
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
