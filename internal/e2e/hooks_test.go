package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stale gives a project with two branches that changed the same lines of a doc and one that removed the last item of another.
func stale(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK("add design \"One\" --id one\nadd design \"Two\" --id two\nadd screen \"Why\" --id why\n", "batch")
	p.git("add", "-A")
	p.git("commit", "-qm", "base")
	p.git("branch", "side")
	p.pmoInOK("set one title=\"One of main\"\nset why title=\"Why not\"\n", "batch")
	p.git("commit", "-qam", "main")
	p.git("checkout", "-q", "side")
	p.pmoInOK("set two title=\"Two of side\"\n", "batch")
	p.git("commit", "-qam", "side")
	return p
}

// After a merge and after a rebase the docs on disk are those of the merged store, with no command of anybody. The hook says what is left to commit.
func TestGitHooksWriteTheDocsAfterAMergeAndARebase(t *testing.T) {
	t.Parallel()
	for what, args := range map[string][]string{"merge": {"merge", "-q", "--no-edit"}, "rebase": {"rebase", "-q"}} {
		t.Run(what, func(t *testing.T) {
			p := stale(t)
			main := strings.TrimSpace(p.git("for-each-ref", "--format=%(refname:short)", "refs/heads/ma*"))
			r := run(p.dir, "", "git", append(args, main)...)
			if r.code != 0 || !strings.Contains(r.err, "DESIGNS.md after the merge; commit it") {
				t.Errorf("git %s: exit %d\n%s", what, r.code, r.err)
			}
			wantLines(t, p.read("DESIGNS.md"), "## 1 One of main", "## 2 Two of side")
			if r := p.pmo("render", "--check"); r.code != 0 {
				t.Errorf("a doc is behind the store:\n%s", r.out)
			}
		})
	}
}

// A project may keep a store as the data of a test, and one project of a repository may sit in a folder of it.
func TestGitHooksKeepToTheStoresThatInitSetUp(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, dir := range []string{"app", "testdata"} {
		if err := os.Mkdir(filepath.Join(p.dir, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	app := &project{t: t, dir: filepath.Join(p.dir, "app")}
	app.pmoOK("init")
	app.add("design", "In the app", "--id", "in-app")
	p.write("testdata/project.pmo", app.storeText())
	p.git("add", "-A")
	p.git("commit", "-qm", "base")
	p.git("checkout", "-qb", "side")
	p.git("rm", "-q", "app/DESIGNS.md")
	p.git("commit", "-qm", "a doc is gone")
	p.git("checkout", "-q", "-")
	r := run(p.dir, "", "git", "merge", "-q", "side")
	if want := "pmo: wrote app/DESIGNS.md after the merge; commit it\n"; r.code != 0 || r.err != want {
		t.Errorf("git merge: exit %d\n%swant %s", r.code, r.err, want)
	}
	if _, err := os.Stat(filepath.Join(p.dir, "testdata", "DESIGNS.md")); err == nil {
		t.Error("the hook wrote docs for the data of a test")
	}
}

// A hook of somebody else stays as it is, and so does a folder of hooks that belongs to the project.
func TestInitLeavesOtherHooksAlone(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.git("init", "-q")
	hook := filepath.Join(".git", "hooks", "post-merge")
	p.write(hook, "#!/bin/sh\necho mine\n")
	if out := p.pmoOK("init"); strings.Contains(out, "post-merge") || !strings.Contains(out, "wrote the git hook post-rewrite") {
		t.Errorf("init said:\n%s", out)
	}
	if got := p.read(hook); got != "#!/bin/sh\necho mine\n" {
		t.Errorf("the hook changed:\n%s", got)
	}
	if out := p.pmoOK("init"); out != "" {
		t.Errorf("a second init did something:\n%s", out)
	}
	own := &project{t: t, dir: t.TempDir()}
	own.git("init", "-q")
	own.git("config", "core.hooksPath", ".husky")
	out := own.pmoOK("init")
	if !strings.Contains(out, "core.hooksPath is .husky") || !strings.Contains(out, "pmo render") {
		t.Errorf("init with core.hooksPath should explain hook skip, got:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(own.dir, ".husky")); err == nil {
		t.Error("init wrote into the hooks of the project")
	}
}
