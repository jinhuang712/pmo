package e2e

import (
	"strings"
	"testing"
)

// newPackedMergeFixture is the merge fixture with its store packed and committed.
func newPackedMergeFixture(t *testing.T) *mergeFixture {
	t.Helper()
	skipIfPacked(t, "already exercises packed stores directly")
	m := newMergeFixture(t)
	if !m.isPacked() {
		m.pmoOK("upgrade")
		m.commit("Pack the store")
	}
	if got := m.read(".gitattributes"); !strings.HasPrefix(got, "*.pmo binary merge=pmo diff=pmo\n") {
		t.Fatalf(".gitattributes:\n%s", got)
	}
	return m
}

// git sees a packed store as binary, merges it with pmo and shows its diff as text.
func TestGitTakesAPackedStoreAsBinary(t *testing.T) {
	t.Parallel()
	m := newPackedMergeFixture(t)
	got := m.git("check-attr", "binary", "merge", "diff", "text", "--", "project.pmo")
	wantAll(t, got, "binary: set", "merge: pmo", "diff: pmo", "text: unset")
	if drv := m.git("config", "--get", "diff.pmo.textconv"); !strings.HasSuffix(strings.TrimSpace(drv), " text") {
		t.Errorf("diff.pmo.textconv = %q", drv)
	}
}

func TestGitDiffOfAPackedStoreIsText(t *testing.T) {
	t.Parallel()
	m := newPackedMergeFixture(t)
	m.pmoOK("set", m.b, "status=building")
	diff := m.git("diff", "--", "project.pmo")
	wantAll(t, diff, "-status: idea", "+status: building", "title: Beta")
	if strings.Contains(diff, "Binary files") {
		t.Errorf("git diff says binary:\n%s", diff)
	}
	m.commit("Build beta")
	wantAll(t, m.git("log", "-p", "-1", "--", "project.pmo"), "Build beta", "-status: idea", "+status: building")
	wantAll(t, m.git("show", "HEAD", "--", "project.pmo"), "+status: building")
	if raw := m.git("diff", "--no-textconv", "HEAD~1", "HEAD", "--", "project.pmo"); !strings.Contains(raw, "Binary files") {
		t.Errorf("without textconv git must see binary:\n%s", raw)
	}
}

// Two packed branches that change different items merge and rebase without help, and the result is packed.
func TestPackedBranchesMergeAndRebase(t *testing.T) {
	t.Parallel()
	for _, rebase := range []bool{false, true} {
		m := newPackedMergeFixture(t)
		m.diverge()
		if rebase {
			m.git("checkout", "-q", "other")
			m.git("rebase", "-q", m.main)
		} else {
			m.git("merge", "-q", "--no-edit", "other")
		}
		if !m.isPacked() {
			t.Fatalf("rebase %v: the result is not packed", rebase)
		}
		m.wantMergedStore()
	}
}

// A conflict on a packed store is listed by pmo conflicts, settled with the ordinary commands, and the rebase goes on.
func TestAConflictOnAPackedStoreIsSettled(t *testing.T) {
	t.Parallel()
	m := newPackedMergeFixture(t)
	m.stopped(func() { m.pmoOK("set", m.a, "title=Theirs") }, func() { m.pmoOK("set", m.a, "title=Ours") })
	m.rebaseStops()
	if !m.isPacked() {
		t.Fatal("the store that git stopped on is not packed")
	}
	wantAll(t, m.conflicts(), "1 conflict in 1 item", "ours         \"Ours\"", "theirs       \"Theirs\"")
	if r := m.pmo("check"); r.code != 0 || !strings.Contains(r.err, "1 original conflict") {
		t.Errorf("check: %+v", r)
	}
	m.pmoOK("set", m.a, "title=Both")
	m.git("add", "project.pmo")
	if r := runEnv(m.dir, []string{"GIT_EDITOR=true"}, "git", "rebase", "--continue"); r.code != 0 {
		t.Fatalf("rebase --continue: %+v", r)
	}
	if got := m.pmoOK("show", m.a); !strings.Contains(got, "title:    Both") {
		t.Errorf("after the rebase:\n%s", got)
	}
	if !m.isPacked() {
		t.Error("the settled store is not packed")
	}
}
