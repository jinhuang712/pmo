package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmptyHistoryRequiresAnUnbornBranchAndNoOtherRefs(t *testing.T) {
	t.Setenv("GIT_DIR", "")
	t.Setenv("GIT_COMMON_DIR", "")
	dir := t.TempDir()
	git := filepath.Join(dir, ".git")
	for _, name := range []string{"refs/heads", "refs/tags"} {
		if err := os.MkdirAll(filepath.Join(git, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(git, "HEAD"), []byte("ref: refs/heads/new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !emptyHistory(dir) {
		t.Fatal("fresh repository should not need a Git lookup")
	}
	for _, name := range []string{"refs/heads/other", "refs/tags/old", "packed-refs", "commondir", "worktrees", "reftable"} {
		path := filepath.Join(git, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if emptyHistory(dir) {
			t.Errorf("must ask Git when %s is present", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_DIR", t.TempDir())
	if emptyHistory(dir) {
		t.Error("must ask Git when another repository is selected")
	}
}
