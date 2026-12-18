package history

import (
	"os/exec"
	"testing"
	"time"

	"github.com/jinhuang712/pmo/internal/store"
)

func TestCachedHeadStillSeesUncommittedChanges(t *testing.T) {
	t.Parallel()
	repo := newMergeTestRepo(t)
	const body = "pmo 2\n\n== ship\nkind: checkpoint\n\nstatus: building\n"
	commit := repo.commit(body)
	cur := modelOf(t, body)
	now := time.Now()
	Read(repo.readGit, repo.path, cur, now)
	cur.Items["ship"].Status = "claimed"
	git := func(args ...string) *exec.Cmd {
		if args[0] == "log" {
			t.Errorf("unexpected history walk on unchanged HEAD: %v", args)
		}
		return repo.readGit(args...)
	}
	got := Read(git, repo.path, cur, now)["ship"]
	if got == nil || len(got.Moves) != 2 || got.Moves[0].Commit != commit ||
		got.Moves[1].Status != "claimed" || got.Moves[1].Commit != "" {
		t.Fatalf("cached history with a local edit: %+v", got)
	}
}

// The first version of a store records what a project brought to pmo, so the items in it are marked, and an item
// that a later version adds is not. An incremental walk, which starts after the first version, marks nothing.
func TestTheItemsOfTheFirstVersionAreInitial(t *testing.T) {
	first := modelOf(t, "pmo 2\n\n== old\nkind: feature\n\nstatus: building\n")
	later := modelOf(t, "pmo 2\n\n== old\nkind: feature\n\nstatus: building\n\n== new\nkind: feature\n\nstatus: idea\n")
	w := &walk{times: map[string]*Times{}, last: store.New(), first: true}
	w.step(first, 100, "first")
	w.step(later, 200, "later")
	if old, nw := w.times["old"], w.times["new"]; !old.Initial || old.Added != 100 || nw.Initial || nw.Added != 200 {
		t.Errorf("old %+v, new %+v", old, nw)
	}
	if got := w.times["old"].Moves; len(got) != 1 || got[0].Commit != "first" {
		t.Errorf("old moves = %+v, want commit first", got)
	}
	w.forgetAdded("later")
	if w.times["old"].Initial || w.times["old"].CutCommit != "later" {
		t.Error("a walk that left the oldest versions out does not know the first one")
	}
	inc := &walk{times: map[string]*Times{}, last: first}
	inc.step(later, 200, "later")
	if inc.times["new"].Initial {
		t.Error("a walk that goes on from a kept past starts after the first version")
	}
	if got := inc.times["new"].Moves; len(got) != 1 || got[0].Commit != "later" {
		t.Errorf("new moves = %+v, want commit later", got)
	}
}

func TestClearingProofWhileOnHoldRecordsProofMove(t *testing.T) {
	c1 := modelOf(t, "pmo 2\n\n== cp\nkind: checkpoint\n\nstatus: on-hold\n\nproof: TestT1\n")
	c2 := modelOf(t, "pmo 2\n\n== cp\nkind: checkpoint\n\nstatus: on-hold\n")
	w := &walk{times: map[string]*Times{}, last: store.New(), first: true}
	w.step(c1, 100, "c1")
	w.step(c2, 200, "c2")
	got := w.times["cp"].ProofMoves
	if len(got) != 1 || got[0].Status != "on-hold" || got[0].Proof != "" || got[0].Commit != "c2" {
		t.Fatalf("clearing proof during hold ProofMoves = %+v, want on-hold empty proof at c2", got)
	}
}
