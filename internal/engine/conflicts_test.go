package engine_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jinhuang712/pmo/internal/engine"
)

// gitOut runs git in dir and gives its output and its error.
func gitOut(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	out, err := engine.GitCmd(dir, args...).CombinedOutput()
	return string(out), err
}

// gitIn runs git in dir, and fails the test when git fails.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gitOut(t, dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

// gitStops runs git in dir, where a command that stops on a conflict is what the test wants.
func gitStops(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := gitOut(t, dir, args...); err == nil {
		t.Fatalf("git %v should have stopped on a conflict:\n%s", args, out)
	}
}

// retitle gives an item a new title through the engine.
func retitle(t *testing.T, e *engine.Engine, ref, title string) {
	t.Helper()
	do[engine.Row](t, e, engine.Set{Ref: ref, Fields: []engine.Field{{Name: "title", Value: title}}})
}

// diverged is a repository whose two branches gave the same item different titles. The store has no merge driver
// of pmo, so git leaves the store unmerged with its three versions, which is all that the engine reads.
func diverged(t *testing.T) (*engine.Engine, string) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_SYSTEM", "/dev/null")
	for _, v := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(v+"_NAME", "t")
		t.Setenv(v+"_EMAIL", "t@t")
	}
	e, dir := newProject(t)
	do[engine.Row](t, e, engine.Add{Kind: "feature", Title: "Alpha"})
	gitIn(t, dir, "init", "-q", "-b", "main")
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "commit", "-q", "-m", "base")
	gitIn(t, dir, "checkout", "-q", "-b", "other")
	retitle(t, e, "alpha", "Alpha on other")
	gitIn(t, dir, "commit", "-q", "-a", "-m", "Retitle on other")
	gitIn(t, dir, "checkout", "-q", "main")
	retitle(t, e, "alpha", "Alpha on main")
	gitIn(t, dir, "commit", "-q", "-a", "-m", "Retitle on main")
	return e, dir
}

// asTheDriverLeavesIt writes the store file as the merge driver of pmo does when git has stopped: the merge of the
// three versions, with ours where it could not choose. Git alone leaves merge markers in it, which no pmo command reads.
func asTheDriverLeavesIt(t *testing.T, dir string) {
	t.Helper()
	tmp := t.TempDir()
	paths := []string{filepath.Join(tmp, "base"), filepath.Join(dir, "project.pmo"), filepath.Join(tmp, "theirs")}
	for i, stage := range []string{"1", "2", "3"} {
		if err := os.WriteFile(paths[i], []byte(gitIn(t, dir, "show", ":"+stage+":project.pmo")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := engine.MergeStore(paths[0], paths[1], paths[2]); err != nil {
		t.Fatal(err)
	}
}

func TestConflictsOfAStoreThatIsNotUnmerged(t *testing.T) {
	e, _ := newProject(t)
	got, err := e.Conflicts()
	if err != nil || got.Unmerged || len(got.Conflicts) != 0 || got.Conflicts == nil {
		t.Errorf("outside git: %+v %v", got, err)
	}
	e, _ = diverged(t)
	if got, err = e.Conflicts(); err != nil || got.Unmerged || len(got.Conflicts) != 0 {
		t.Errorf("in git, before the merge: %+v %v", got, err)
	}
}

// Once git is told that the store is merged, nothing is waiting.
func TestConflictsEndWhenGitIsToldTheStoreIsMerged(t *testing.T) {
	e, dir := diverged(t)
	gitStops(t, dir, "merge", "--no-edit", "other")
	asTheDriverLeavesIt(t, dir)
	retitle(t, e, "alpha", "Alpha settled")
	gitIn(t, dir, "add", "project.pmo")
	got, err := e.Conflicts()
	if err != nil || got.Unmerged || len(got.Conflicts) != 0 {
		t.Errorf("got %+v %v", got, err)
	}
}

// A side that removed the whole store file leaves no version of its own.
func TestConflictsWhenOneSideRemovedTheStoreFile(t *testing.T) {
	e, dir := diverged(t)
	gitIn(t, dir, "checkout", "-q", "other")
	gitIn(t, dir, "rm", "-q", "project.pmo")
	gitIn(t, dir, "commit", "-q", "-m", "Remove the store")
	gitIn(t, dir, "checkout", "-q", "main")
	gitStops(t, dir, "merge", "--no-edit", "other")
	got, err := e.Conflicts()
	if err != nil || !got.Unmerged || got.Missing != "theirs" {
		t.Fatalf("got %+v %v", got, err)
	}
	if len(got.Conflicts) != 1 || got.Conflicts[0].Field != "item" || got.Conflicts[0].Theirs != "" || got.Conflicts[0].Ours == "" {
		t.Errorf("conflicts %+v", got.Conflicts)
	}
}

func TestCheckRemindsOfConflictsAndStaysAReminder(t *testing.T) {
	e, dir := diverged(t)
	checked, err := e.Check()
	if err != nil || len(checked.Reminders) != 0 {
		t.Fatalf("before: %+v %v", checked, err)
	}
	gitStops(t, dir, "merge", "--no-edit", "other")
	asTheDriverLeavesIt(t, dir)
	checked, err = e.Check()
	if err != nil || len(checked.Problems) != 0 || len(checked.Reminders) != 1 {
		t.Fatalf("after: %+v %v", checked, err)
	}
	if got := checked.Reminders[0].String(); !strings.Contains(got, "1 original conflict") || !strings.Contains(got, "`pmo conflicts`") || !strings.HasSuffix(got, ": alpha") {
		t.Errorf("reminder %q", got)
	}
}
