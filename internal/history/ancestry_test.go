package history

import (
	"os/exec"
	"testing"
)

func TestAncestryAnswersFromOneRunOfGit(t *testing.T) {
	t.Parallel()
	r := newMergeTestRepo(t)
	first := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n")
	r.run(r.readGit("checkout", "-q", "-b", "side"))
	side := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nsummary: side\n")
	r.run(r.readGit("checkout", "-q", "main"))
	r.run(r.readGit("commit", "-q", "--allow-empty", "-m", "main goes on"))
	mainOnly := r.run(r.readGit("rev-parse", "HEAD"))
	r.run(r.readGit("merge", "-q", "--no-ff", "-m", "merge", "side"))
	merged := r.run(r.readGit("rev-parse", "HEAD"))
	r.run(r.readGit("checkout", "-q", "-b", "elsewhere", first))
	away := r.commit("pmo 2\n\n== ship\nkind: checkpoint\n\nsummary: elsewhere\n")
	r.run(r.readGit("checkout", "-q", "main"))

	var runs []string
	a := NewAncestry(func(args ...string) *exec.Cmd {
		runs = append(runs, args[0])
		return r.readGit(args...)
	})
	ask := func(earlier, later string, included, known bool) {
		t.Helper()
		if gotIn, gotKnown := a.Includes(earlier, later); gotIn != included || gotKnown != known {
			t.Errorf("Includes(%.7s, %.7s) = %v, %v; want %v, %v", earlier, later, gotIn, gotKnown, included, known)
		}
	}
	ask(first, merged, true, true)
	ask(side, merged, true, true)
	ask(side, mainOnly, false, true)
	ask(mainOnly, side, false, true)
	ask(merged, first, false, true)
	ask(side, side, true, true)
	if len(runs) != 1 {
		t.Errorf("git ran %v, want one run for every pair up to the commit that is checked out", runs)
	}
	ask(first, away, true, true)
	ask(away, merged, false, true)
	ask("0123456789012345678901234567890123456789", merged, false, false)
}
