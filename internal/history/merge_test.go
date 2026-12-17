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

func TestMergeOriginCollapsesIntactHold(t *testing.T) {
	r := newMergeTestRepo(t)
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "-b", "hold"))
	verifyCommit := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: on-hold\n\nfrom: verified\n\nproof: TestMain\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n")

	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "main"))
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n\nsummary: main summary\n")
	mergeCmd := exec.CommandContext(t.Context(), "git", "merge", "--no-commit", "hold")
	mergeCmd.Dir = r.dir
	_ = mergeCmd.Run()
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n\nsummary: main summary\n"
	mergeCommit := r.commit(curBody)

	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	moves := Read(r.readGit, r.path, cur, time.Unix(1000, 0))["ship"].Moves
	if len(moves) != 2 || moves[1].Commit != mergeCommit || moves[1].Origin != verifyCommit {
		t.Fatalf("merged intact-hold Moves = %+v, want Commit=%s Origin=%s", moves, mergeCommit, verifyCommit)
	}
}

func TestMissingStoreBlobMarksNextMoveUnresolved(t *testing.T) {
	r := newMergeTestRepo(t)
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: agreed\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: T1\n")
	blobSHA := r.run(exec.CommandContext(t.Context(), "git", "rev-parse", "HEAD:project.pmo"))
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: T1\n\nsummary: later\n"
	laterCommit := r.commit(curBody)

	objPath := filepath.Join(r.dir, ".git", "objects", blobSHA[:2], blobSHA[2:])
	if err := os.Chmod(objPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(objPath); err != nil {
		t.Fatal(err)
	}
	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	moves := Read(r.readGit, r.path, cur, time.Unix(1000, 0))["ship"].Moves
	if len(moves) != 2 || moves[1].Commit != laterCommit || !moves[1].Unresolved {
		t.Fatalf("moves across deleted blob = %+v, want laterCommit=%s Unresolved=true", moves, laterCommit)
	}
}

func TestShallowMergeWithoutOriginMarksMoveUnresolved(t *testing.T) {
	src := newMergeTestRepo(t)
	src.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	src.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "-b", "tight"))
	src.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n\nsummary: tight\n")
	src.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "main"))
	src.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n")
	src.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "tight"))
	mergeCmd := exec.CommandContext(t.Context(), "git", "merge", "--no-commit", "main")
	mergeCmd.Dir = src.dir
	_ = mergeCmd.Run()
	src.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n\nsummary: tight\n")
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: TestMain\n\nsummary: tight later\n"
	src.commit(curBody)

	shDir := filepath.Join(t.TempDir(), "sh")
	sh := &mergeTestRepo{t: t, dir: shDir, path: filepath.Join(shDir, "project.pmo")}
	src.run(src.readGit("clone", "-q", "--depth=3", "file://"+src.dir, shDir))
	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	moves := Read(sh.readGit, sh.path, cur, time.Unix(1000, 0))["ship"].Moves
	if len(moves) != 1 || !moves[0].Unresolved {
		t.Fatalf("depth-3 merge moves = %+v, want 1 Unresolved merge move", moves)
	}
}

func TestFromBaseHoldDoesNotBorrowPostSplitVerificationOnFirstParent(t *testing.T) {
	r := newMergeTestRepo(t)
	v1 := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n")
	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "-b", "side"))
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: on-hold\n\nfrom: verified\n\nproof: ship-80\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n")

	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "main"))
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-95\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	mergeCmd := exec.CommandContext(t.Context(), "git", "merge", "--no-commit", "side")
	mergeCmd.Dir = r.dir
	_ = mergeCmd.Run()
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n"
	mergeCommit := r.commit(curBody)

	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	moves := Read(r.readGit, r.path, cur, time.Unix(1000, 0))["ship"].Moves
	last := moves[len(moves)-1]
	if last.Commit != mergeCommit || last.Origin != v1 {
		t.Fatalf("merged from-base hold Origin = %+v, want Commit=%s Origin=%s (v1)", last, mergeCommit, v1)
	}
}

func TestFromBaseHoldRewindsPriorMainHold(t *testing.T) {
	r := newMergeTestRepo(t)
	v1 := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: on-hold\n\nfrom: verified\n\nproof: ship-80\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n")

	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "-b", "side"))
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: on-hold\n\nfrom: verified\n\nproof: ship-80\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n")

	r.run(exec.CommandContext(t.Context(), "git", "checkout", "-q", "main"))
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	mergeCmd := exec.CommandContext(t.Context(), "git", "merge", "--no-commit", "side")
	mergeCmd.Dir = r.dir
	_ = mergeCmd.Run()
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n"
	mergeCommit := r.commit(curBody)

	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	moves := Read(r.readGit, r.path, cur, time.Unix(1000, 0))["ship"].Moves
	last := moves[len(moves)-1]
	if last.Commit != mergeCommit || last.Origin != v1 {
		t.Fatalf("merged prior-hold Origin = %+v, want Commit=%s Origin=%s (v1)", last, mergeCommit, v1)
	}
}

func TestMissingIntermediateReopenBlobMarksPreGapVerifiedUnresolved(t *testing.T) {
	r := newMergeTestRepo(t)
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-80\n")
	r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n")
	blobSHA := r.run(exec.CommandContext(t.Context(), "git", "rev-parse", "HEAD:project.pmo"))
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: ship-95\n"
	r.commit(curBody)

	objPath := filepath.Join(r.dir, ".git", "objects", blobSHA[:2], blobSHA[2:])
	if err := os.Chmod(objPath, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(objPath); err != nil {
		t.Fatal(err)
	}
	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	moves := Read(r.readGit, r.path, cur, time.Unix(1000, 0))["ship"].Moves
	if len(moves) == 0 || !moves[len(moves)-1].Unresolved {
		t.Fatalf("missing intermediate reopen blob moves = %+v, want Unresolved=true", moves)
	}
}

func TestUnbornGitRepoReturnsNilHistoryAndInGitTrue(t *testing.T) {
	r := newMergeTestRepo(t)
	curBody := "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: verified\n\nproof: T1\n"
	if err := os.WriteFile(r.path, []byte(curBody), 0o600); err != nil {
		t.Fatal(err)
	}
	cur, err := store.Parse([]byte(curBody))
	if err != nil {
		t.Fatal(err)
	}
	if times := Read(r.readGit, r.path, cur, time.Unix(1000, 0)); times != nil {
		t.Fatalf("unborn git repo Read = %+v, want nil", times)
	}
	if !InGit(r.readGit) {
		t.Fatal("InGit(unborn repo) = false, want true")
	}
	plain := &mergeTestRepo{t: t, dir: t.TempDir()}
	if InGit(plain.readGit) {
		t.Fatal("InGit(plain temp dir) = true, want false")
	}
}
