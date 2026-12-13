package e2e

import (
	"strings"
	"testing"
)

// renameMerge is a repository with two features, alpha and beta, committed on main.
type renameMerge struct{ *project }

func newRenameMerge(t *testing.T) (*renameMerge, string) {
	p := newProject(t)
	p.add("feature", "Alpha")
	p.add("feature", "Beta")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "base")
	return &renameMerge{p}, strings.TrimSpace(p.git("branch", "--show-current"))
}

func (m *renameMerge) commit(msg string) {
	m.git("add", "-A")
	m.git("commit", "-q", "-m", msg)
}

func TestGitMergeRenameOnOneBranchEditsAndNewPointersOnTheOther(t *testing.T) {
	t.Parallel()
	m, main := newRenameMerge(t)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("rename", "alpha", "first-feature")
	m.commit("rename")
	m.git("checkout", "-q", main)
	m.pmoOK("set", "alpha", "title=Alpha edited")
	m.pmoOK("link", "beta", "relates", "alpha")
	m.pmoIn("Depends on [[alpha]].", "set", "beta", "--body", "-")
	m.add("feature", "Child", "--in", "alpha")
	m.pmoIn("Read [[alpha]].", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	m.commit("edits")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code != 0 {
		t.Fatalf("git merge: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if unmerged := m.git("ls-files", "-u"); unmerged != "" {
		t.Fatalf("unmerged files:\n%s", unmerged)
	}
	stored := m.storeText()
	for _, want := range []string{
		"== first-feature\n", "title: Alpha edited\n", "was: alpha\n", "link: relates first-feature\n",
		"Depends on [[first-feature]].", "Read [[first-feature]].", "parent: first-feature\n",
	} {
		if !strings.Contains(stored, want) {
			t.Errorf("merged store lacks %q:\n%s", want, stored)
		}
	}
	if strings.Contains(stored, "== alpha\n") || strings.Count(stored, "\n== ") != 4 {
		t.Errorf("one item with the new ID, four items in all:\n%s", stored)
	}
	if got := m.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
	m.pmoOK("render")
	m.pmoOK("render", "--check")
	if doc := m.read("NOTES.md"); !strings.Contains(doc, "Read *Alpha edited*.") || strings.Contains(doc, "`alpha`") {
		t.Errorf("NOTES.md:\n%s", doc)
	}
}

func TestGitMergeSameIDAddedOnBothBranches(t *testing.T) {
	t.Parallel()
	m, main := newRenameMerge(t)
	m.git("checkout", "-q", "-b", "other")
	m.add("feature", "Same Name!")
	m.commit("other")
	m.git("checkout", "-q", main)
	m.add("feature", "Same name")
	m.commit("main")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code == 0 {
		t.Fatalf("git merge must stop:\n%s%s", r.out, r.err)
	}
	for _, want := range []string{`"Same name"`, `"Same Name!"`, "same-name"} {
		if !strings.Contains(r.err, want) {
			t.Errorf("stderr lacks %q:\n%s", want, r.err)
		}
	}
	// one side renames its item and the merge is run again
	m.git("merge", "--abort")
	m.git("checkout", "-q", "other")
	m.pmoOK("rename", "--forget", "same-name", "their-same-name")
	m.commit("rename")
	m.git("checkout", "-q", main)
	r = run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code != 0 {
		t.Fatalf("the second merge: exit %d\n%s%s", r.code, r.out, r.err)
	}
	list := m.pmoOK("list")
	if !strings.Contains(list, "Same name") || !strings.Contains(list, "Same Name!") || strings.Count(list, "\n") != 4 {
		t.Errorf("both items must be there:\n%s", list)
	}
	if got := m.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}

// One branch renames an item to an ID that the other branch gives to a new item. Neither item may be lost without a
// word, whichever branch is merged into the other.
func TestGitMergeRenameOntoAnIDAddedOnTheOtherBranch(t *testing.T) {
	t.Parallel()
	for _, into := range []string{"renamer", "adder"} {
		m, main := newRenameMerge(t)
		m.git("checkout", "-q", "-b", "renamer")
		m.pmoOK("rename", "alpha", "another")
		m.commit("rename")
		m.git("checkout", "-q", main)
		m.git("checkout", "-q", "-b", "adder")
		m.pmoIn("Body of the new one", "add", "feature", "Independent", "--id", "another", "--body", "-")
		m.commit("add")
		m.git("checkout", "-q", into)
		other := map[string]string{"renamer": "adder", "adder": "renamer"}[into]

		r := run(m.dir, "", "git", "merge", "--no-edit", other)
		if r.code == 0 {
			t.Fatalf("into %s: git merge must stop:\n%s%s", into, r.out, r.err)
		}
		for _, want := range []string{"renames alpha to another, an ID that another item holds", `"Alpha"`, `"Independent"`} {
			if !strings.Contains(r.err, want) {
				t.Errorf("into %s: stderr lacks %q:\n%s", into, want, r.err)
			}
		}
		if got := m.pmoOK("conflicts"); !strings.Contains(got, "title: Alpha") || !strings.Contains(got, "Body of the new one") {
			t.Errorf("into %s: conflicts must show both items:\n%s", into, got)
		}
	}
}

func TestGitMergeRenamedDifferentlyOnBothBranches(t *testing.T) {
	t.Parallel()
	m, main := newRenameMerge(t)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("rename", "alpha", "their-name")
	m.commit("other")
	m.git("checkout", "-q", main)
	m.pmoOK("rename", "alpha", "our-name")
	m.commit("main")

	r := run(m.dir, "", "git", "merge", "--no-edit", "other")
	if r.code == 0 {
		t.Fatalf("git merge must stop:\n%s%s", r.out, r.err)
	}
	if want := `conflict our-name id: ours "our-name", theirs "their-name"`; !strings.Contains(r.err, want) {
		t.Errorf("stderr lacks %q:\n%s", want, r.err)
	}
	if unmerged := m.git("ls-files", "-u"); !strings.Contains(unmerged, "project.pmo") {
		t.Errorf("project.pmo should be unmerged:\n%s", unmerged)
	}
	// ours is kept, as one item
	list := m.pmoOK("list")
	if !strings.Contains(list, "our-name") || strings.Contains(list, "their-name") || strings.Count(list, "\n") != 2 {
		t.Errorf("list:\n%s", list)
	}
}

func TestGitMergeSameRenameOnBothBranchesIsClean(t *testing.T) {
	t.Parallel()
	m, main := newRenameMerge(t)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("rename", "alpha", "same-new")
	m.commit("other")
	m.git("checkout", "-q", main)
	m.pmoOK("rename", "alpha", "same-new")
	m.commit("main")
	if r := run(m.dir, "", "git", "merge", "--no-edit", "other"); r.code != 0 {
		t.Fatalf("exit %d\n%s%s", r.code, r.out, r.err)
	}
	if got := m.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}
