package history

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/store"
)

type mergeTestRepo struct {
	t    *testing.T
	dir  string
	path string
}

func newMergeTestRepo(t *testing.T) *mergeTestRepo {
	t.Helper()
	r := &mergeTestRepo{t: t, dir: t.TempDir()}
	r.path = filepath.Join(r.dir, "project.pmo")
	r.run(exec.CommandContext(t.Context(), "git", "init", "-q", "-b", "main"))
	return r
}

func (r *mergeTestRepo) run(cmd *exec.Cmd) string {
	r.t.Helper()
	cmd.Dir = r.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r *mergeTestRepo) commit(body string) string {
	r.t.Helper()
	if err := os.WriteFile(r.path, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.run(exec.CommandContext(r.t.Context(), "git", "add", "project.pmo"))
	r.run(exec.CommandContext(r.t.Context(), "git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-qm", "step"))
	return r.run(exec.CommandContext(r.t.Context(), "git", "rev-parse", "HEAD"))
}

func (r *mergeTestRepo) readGit(args ...string) *exec.Cmd {
	//nolint:gosec // Test-only git callback invoked by history.Read against t.TempDir().
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.dir
	return cmd
}

func TestMergeMovesResolvesSideBranchVerificationCommit(t *testing.T) {
	r := newMergeTestRepo(t)
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "-b", "tight"))
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n\nsummary: tight target\n")

	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "main"))
	verifyCommit := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n")

	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "tight"))
	mergeCmd := exec.CommandContext(t.Context(), "git", "merge", "--no-commit", "main")
	mergeCmd.Dir = r.dir
	_ = mergeCmd.Run() // both branches changed project.pmo; conflict is resolved below
	r.run(exec.CommandContext(t.Context(), "git", "rev-parse", "-q", "--verify", "MERGE_HEAD"))
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n\nsummary: tight target\n"
	mergeCommit := r.commit(curBody)

	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	times := Read(r.readGit, r.path, cur, time.Unix(1000, 0))
	moves := times["ship"].Moves
	if len(moves) != 2 || moves[1].Status != "verified" || moves[1].Commit != mergeCommit || moves[1].Origin != verifyCommit {
		t.Fatalf("merged ship Moves = %+v, want Commit=%s Origin=%s", moves, mergeCommit, verifyCommit)
	}
}
