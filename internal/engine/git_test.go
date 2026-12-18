package engine

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHeadLookupDefersToGitWhenTheLocalRefIsUncertain(t *testing.T) {
	t.Setenv("GIT_DIR", "")
	t.Setenv("GIT_COMMON_DIR", "")
	dir := t.TempDir()
	writeHead := func(value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte(value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeHead("ref: refs/heads/../../config")
	if _, state := fastHeadSHA(dir); state != headFallback {
		t.Error("malformed ref treated as a local branch")
	}
	const detached = "1111111111111111111111111111111111111111"
	writeHead(detached)
	if sha, state := fastHeadSHA(dir); state != headExact || sha != detached {
		t.Fatalf("ordinary detached HEAD: %q, %d", sha, state)
	}
	for _, key := range []string{"GIT_DIR", "GIT_COMMON_DIR"} {
		t.Setenv(key, t.TempDir())
		if _, state := fastHeadSHA(dir); state != headFallback {
			t.Errorf("detached HEAD ignored %s", key)
		}
		t.Setenv(key, "")
	}
}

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
