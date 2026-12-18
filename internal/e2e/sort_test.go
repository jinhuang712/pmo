package e2e

import (
	"strings"
	"testing"
)

// sortProject holds items whose fields and facts differ, with ties, gaps and children: three features of a module,
// one feature at the top with two tasks under it, and two checkpoints, the second waiting for the first.
func sortProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module App --id app --path app
add feature Alpha --id alpha --in app --priority P2 --effort M --tag ui
add feature Beta --id beta --in app --priority P0 --effort S
add feature Gamma --id gamma --in app --effort M --tag ui --tag cli
add feature Delta --id delta --priority P0 --tag cli --status building
add task "Delta one" --id d1 --in delta --priority P2
add task "Delta two" --id d2 --in delta --priority P1
add checkpoint First --id first --status agreed
add checkpoint Second --id second --status agreed
link second waits-for first
plan alpha --in first
plan delta --in second
`, "batch")
	return p.inProcess()
}

// A list sorts by a field in the order of the preset, keeps ties in tree order, and puts a missing value last,
// whichever way it sorts.
func TestTheListSortsByAnyField(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	if got := p.pmoOK("list", "feature", "--sort", "priority", "--titles"); got != "beta  Beta\ndelta  Delta\nalpha  Alpha\ngamma  Gamma\n" {
		t.Errorf("--sort priority:\n%s", got)
	}
	if got := p.pmoOK("list", "feature", "--sort", "-priority", "--titles"); got != "alpha  Alpha\nbeta  Beta\ndelta  Delta\ngamma  Gamma\n" {
		t.Errorf("--sort -priority keeps the missing value last and ties in tree order:\n%s", got)
	}
	want := `[{"id":"beta","effort":"S","priority":"P0"},{"id":"alpha","effort":"M","priority":"P2"},{"id":"gamma","effort":"M"},` +
		`{"id":"d1","priority":"P2"},{"id":"d2","priority":"P1"},{"id":"delta","priority":"P0"}]` + "\n"
	if got := p.pmoOK("list", "--kind", "feature,task", "--sort", "effort,-priority", "--json", "--select", "id,effort,priority"); got != want {
		t.Errorf("--sort effort,-priority:\n%s\nwant:\n%s", got, want)
	}
}

// A list sorts by a fact that pmo derives, which the sort asks for itself.
func TestTheListSortsByADerivedFact(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	if got := p.pmoOK("list", "checkpoint", "--sort", "-open_waits", "--titles"); got != "second  Second\nfirst  First\n" {
		t.Errorf("--sort -open_waits:\n%s", got)
	}
	if got := p.pmoOK("list", "feature", "--sort", "-owner", "--titles", "--select", "owner"); got != "delta  Delta  owner=second\nalpha  Alpha  owner=first\nbeta  Beta  owner=-\ngamma  Gamma  owner=-\n" {
		t.Errorf("--sort -owner:\n%s", got)
	}
	if got := p.pmoOK("list", "checkpoint", "--sort", "road-depth", "--json", "--select", "id,road_depth"); got != `[{"id":"first","road_depth":1},{"id":"second","road_depth":2}]`+"\n" {
		t.Errorf("--sort road-depth in JSON:\n%s", got)
	}
}

// A list sorts before --limit cuts it, so the limit keeps the first of the sorted rows.
func TestTheListSortsBeforeTheLimit(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	r := p.pmo("list", "feature", "--sort", "priority", "--limit", "2", "--titles")
	if r.code != 0 || r.out != "beta  Beta\ndelta  Delta\n" || noHints(r.err) != "pmo: showing 2 of 4\n" {
		t.Errorf("--sort priority --limit 2: exit %d\n%s%s", r.code, r.out, r.err)
	}
}

// A tree sorts its roots and the children of each item, and keeps the hierarchy.
func TestTheTreeSortsTheChildrenOfEachItem(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	want := "🟨 1 Delta  [delta]\n  💭 1.2 Delta two  [d2]\n  💭 1.1 Delta one  [d1]\n" +
		"1 App  [app]\n  💭 2 Beta  [beta]\n  💭 1 Alpha  [alpha]\n  💭 3 Gamma  [gamma]\n" +
		"⬜ 1 First  0 of 1 verified  [first]\n⬜ 2 Second  0 of 1 verified  [second]\n"
	if got := p.pmoOK("tree", "--sort", "priority", "--titles"); got != want {
		t.Errorf("tree --sort priority:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("tree", "checkpoint", "--sort", "-road_depth", "--titles"); got != "⬜ 2 Second  0 of 1 verified  [second]\n⬜ 1 First  0 of 1 verified  [first]\n" {
		t.Errorf("tree checkpoint --sort -road_depth:\n%s", got)
	}
}

// A key that no row has is a usage error that names the keys.
func TestASortByAnUnknownKeyNamesTheKeys(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	for _, cmd := range []string{"list", "tree"} {
		r := p.pmo(cmd, "--sort", "priority,bogus")
		if r.code != 2 || !strings.Contains(r.err, `--sort: no row has the key "bogus"; the keys are id, number, kind, title,`) ||
			!strings.Contains(r.err, "open_waits, road_depth, wait_cycle, open_blockers, owner, owner_via, phase, schedulable, evidence, away, changed, stage_since\n") {
			t.Errorf("%s --sort bogus: exit %d\n%s", cmd, r.code, r.err)
		}
	}
}
