package e2e

import (
	"strings"
	"testing"
)

// roadFixture is a repository whose store has a checkpoint that delivers three features in order, committed on main.
func roadFixture(t *testing.T, upgraded bool) *mergeFixture {
	t.Helper()
	p := newProject(t)
	if upgraded {
		p.pmoOK("upgrade")
	}
	p.pmoInOK(`
add checkpoint "Near" --id near --status building
add feature "Ant" --id ant --status agreed
add feature "Bee" --id bee --status agreed
add feature "Cat" --id cat --status agreed
add design "A rule" --id a-rule
plan ant bee cat --in near --first
`, "batch")
	m := &mergeFixture{project: p}
	m.commit("base")
	m.main = strings.TrimSpace(p.git("branch", "--show-current"))
	return m
}

// mergeOther merges the branch other into main and fails the test unless git finishes it without help.
func (m *mergeFixture) mergeOther() {
	m.t.Helper()
	if r := run(m.dir, "", "git", "merge", "-q", "--no-edit", "other"); r.code != 0 {
		m.t.Fatalf("git merge: %+v\n%s", r, m.storeText())
	}
	if st := m.git("status", "--porcelain"); st != "" {
		m.t.Errorf("the merge left changes:\n%s", st)
	}
}

func TestPlacesOnLinksMergeAcrossBranches(t *testing.T) {
	t.Parallel()
	m := roadFixture(t, true)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("plan", "cat", "--first")
	m.commit("cat first")
	m.git("checkout", "-q", m.main)
	m.pmoOK("add", "feature", "Dog", "--id", "dog")
	m.pmoOK("plan", "dog", "--in", "near", "--after", "bee")
	m.commit("dog after bee")
	m.mergeOther()
	m.wantWork("near", "cat ant bee dog")
	if got := m.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}

func TestTwoPlacesForOneItemAreAConflict(t *testing.T) {
	t.Parallel()
	m := roadFixture(t, true)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("plan", "cat", "--first")
	m.commit("cat first")
	m.git("checkout", "-q", m.main)
	m.pmoOK("plan", "cat", "--after", "ant")
	m.commit("cat second")
	r := run(m.dir, "", "git", "merge", "-q", "--no-edit", "other")
	if r.code == 0 || !strings.Contains(r.err+r.out, "conflict near link delivers cat step") {
		t.Errorf("git merge: %+v", r)
	}
}

func TestSettingsMergeAcrossBranches(t *testing.T) {
	t.Parallel()
	m := roadFixture(t, true)
	m.pmoOK("docs", "--write", "FEATURES.md")
	m.commit("features")
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("docs", "--write", "ROADMAP.md")
	m.commit("roadmap")
	m.git("checkout", "-q", m.main)
	m.pmoOK("docs", "--no-write", "FEATURES.md")
	m.pmoOK("docs", "--write", "GOALS.md")
	m.commit("goals, and no features")
	// git cannot merge the generated docs and the block of .gitattributes that both sides changed, and pmo render
	// writes them again from the merged store; the store itself merges cleanly
	r := run(m.dir, "", "git", "merge", "-q", "--no-edit", "other")
	if strings.Contains(r.out+r.err, "Merge conflict in project.pmo") {
		t.Fatalf("the store did not merge: %+v", r)
	}
	if unmerged := m.git("ls-files", "--unmerged", "--", "project.pmo", ".gitattributes"); unmerged != "" {
		t.Fatalf("project.pmo or .gitattributes remained unmerged:\n%s", unmerged)
	}
	m.pmoOK("render")
	m.git("add", "-A")
	m.git("commit", "-q", "--no-edit")
	if got := m.storeText(); !strings.HasPrefix(got, "pmo 2\n\nwrite: GOALS.md\n\nwrite: ROADMAP.md\n\n== ") {
		t.Errorf("the settings after the merge:\n%s", got)
	}
	if !m.exists("ROADMAP.md") || m.exists("FEATURES.md") {
		t.Errorf("the docs after the merge: %v", m.docFiles())
	}
	m.pmoOK("render", "--check")
}

// Two branches adding disjoint new docs and enabling disjoint plan docs merge cleanly without .gitattributes conflicts.
func TestConcurrentNewDocsMergeCleanly(t *testing.T) {
	t.Parallel()
	m := roadFixture(t, true)
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("docs", "--write", "ROADMAP.md")
	m.add("doc", "Notes", "--path", "NOTES.md")
	m.commit("notes and roadmap")
	m.git("checkout", "-q", m.main)
	m.pmoOK("docs", "--write", "GOALS.md")
	m.add("doc", "Guide", "--path", "GUIDE.md")
	m.commit("guide and goals")

	m.mergeOther()
	attrs := m.read(".gitattributes")
	for _, want := range []string{"DESIGNS.md merge=pmo-doc", "GUIDE.md merge=pmo-doc", "NOTES.md merge=pmo-doc", "ROADMAP.md merge=pmo-doc"} {
		if !strings.Contains(attrs, want) {
			t.Errorf(".gitattributes missing %q:\n%s", want, attrs)
		}
	}
	m.pmoOK("render", "--check")
}

// An upgrade on one branch and ordinary changes on another merge cleanly, and the result is of version 2.
func TestAnUpgradeMergesWithChangesOfVersion1(t *testing.T) {
	t.Parallel()
	for _, upgradeOnMain := range []bool{false, true} {
		m := roadFixture(t, false)
		m.textOnly("it merges an upgrade on one branch with a store of version 1 on the other")
		m.git("checkout", "-q", "-b", "other")
		if !upgradeOnMain {
			m.pmoOK("upgrade")
		} else {
			m.pmoOK("plan", "cat", "--first")
			m.pmoOK("add", "feature", "Dog", "--id", "dog", "--status", "agreed")
		}
		m.commit("other")
		m.git("checkout", "-q", m.main)
		if upgradeOnMain {
			m.pmoOK("upgrade")
		} else {
			m.pmoOK("plan", "cat", "--first")
			m.pmoOK("add", "feature", "Dog", "--id", "dog", "--status", "agreed")
		}
		m.commit("main")
		m.mergeOther()
		if !m.isPacked() {
			t.Errorf("upgrade on main %v: the merged store is not packed", upgradeOnMain)
		}
		got := m.storeText()
		if !strings.HasPrefix(got, "pmo 2\n") || strings.Contains(got, "\nstep: ") || !strings.Contains(got, "\n== dog\n") {
			t.Errorf("upgrade on main %v: the merged store:\n%s", upgradeOnMain, got)
		}
		m.wantWork("near", "cat ant bee")
		if got := m.pmoOK("check"); got != "" {
			t.Errorf("check: %q", got)
		}
	}
}
