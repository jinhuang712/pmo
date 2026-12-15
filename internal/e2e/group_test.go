package e2e

import (
	"strings"
	"testing"
)

// A list grouped by one key prints a heading for each value, in the order of the preset, with its items under it in
// the order of the list, the items with no value last under -; with --count it prints the headings alone.
func TestTheListGroupsByOneKey(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	want := "status: idea (3)\n  alpha  1  idea  P2  feature  Alpha\n  beta  2  idea  P0  feature  Beta\n  gamma  3  idea  -  feature  Gamma\n" +
		"status: building (1)\n  delta  1  building  P0  feature  Delta\n"
	if got := p.pmoOK("list", "feature", "--by", "status"); got != want {
		t.Errorf("--by status:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("list", "feature", "--by", "status", "--sort", "priority", "--titles"); got != "status: idea (3)\n  beta  Beta\n  alpha  Alpha\n  gamma  Gamma\nstatus: building (1)\n  delta  Delta\n" {
		t.Errorf("--by status --sort priority:\n%s", got)
	}
	if got := p.pmoOK("list", "feature", "--by", "priority", "--count"); got != "priority: P0 (2)\npriority: P2 (1)\npriority: - (1)\n" {
		t.Errorf("--by priority --count:\n%s", got)
	}
}

// A list key puts an item under each of its values, and a fact groups as a field does; without IDs a group of IDs is
// named by the titles.
func TestTheListGroupsByAListKeyAndAFact(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	if got := p.pmoOK("list", "feature", "--by", "tag", "--titles"); got != "tags: cli (2)\n  gamma  Gamma\n  delta  Delta\ntags: ui (2)\n  alpha  Alpha\n  gamma  Gamma\ntags: - (1)\n  beta  Beta\n" {
		t.Errorf("--by tag:\n%s", got)
	}
	if got := p.pmoOK("list", "feature", "--by", "owner", "--titles"); got != "owner: first (1)\n  alpha  Alpha\nowner: second (1)\n  delta  Delta\nowner: - (2)\n  beta  Beta\n  gamma  Gamma\n" {
		t.Errorf("--by owner:\n%s", got)
	}
	if got := p.pmoOK("--no-ids", "list", "feature", "--by", "owner", "--titles"); got != "owner: First (1)\n  Alpha\nowner: Second (1)\n  Delta\nowner: - (2)\n  Beta\n  Gamma\n" {
		t.Errorf("--no-ids --by owner:\n%s", got)
	}
}

// A list grouped by two keys is a grid as the matrix draws it: rows by the first key, columns by the second, the IDs
// in each cell, or with --count their number.
func TestTheListGroupsByTwoKeysIntoAGrid(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	want := "            P0           P1  P2     -\n" +
		"----------  -----------  --  -----  -------------\n" +
		"module      ·            ·   ·      app\n" +
		"feature     beta, delta  ·   alpha  gamma\n" +
		"checkpoint  ·            ·   ·      first, second\n" +
		"task        ·            d2  d1     ·\n"
	if got := p.pmoOK("list", "--by", "kind,priority"); got != want {
		t.Errorf("--by kind,priority:\n%s\nwant:\n%s", got, want)
	}
	counts := "            P0  P1  P2  -\n" +
		"----------  --  --  --  -\n" +
		"module      ·   ·   ·   1\n" +
		"feature     2   ·   1   1\n" +
		"checkpoint  ·   ·   ·   2\n" +
		"task        ·   1   1   ·\n"
	if got := p.pmoOK("list", "--by", "kind,priority", "--count"); got != counts {
		t.Errorf("--by kind,priority --count:\n%s\nwant:\n%s", got, counts)
	}
	if r := p.pmo("list", "--by", "kind,priority", "--titles"); r.code != 2 || !strings.Contains(r.err, "--by with two keys draws a grid of IDs, and takes no --titles, --summary or --full") {
		t.Errorf("--by of two keys with --titles: exit %d %s", r.code, r.err)
	}
}

// A grouped list in JSON gives its keys and its groups, nested for two keys, each with its value, its count and its
// items cut to the keys that --select names; with --count the groups have no items.
func TestTheGroupedListInJSON(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	want := `{"by":["effort","status"],"groups":[` +
		`{"value":"S","count":1,"groups":[{"value":"idea","count":1,"items":[{"id":"beta"}]}]},` +
		`{"value":"M","count":2,"groups":[{"value":"idea","count":2,"items":[{"id":"alpha"},{"id":"gamma"}]}]},` +
		`{"value":"-","count":1,"groups":[{"value":"building","count":1,"items":[{"id":"delta"}]}]}]}` + "\n"
	if got := p.pmoOK("list", "feature", "--by", "effort,status", "--json", "--select", "id"); got != want {
		t.Errorf("--by effort,status --json:\n%s\nwant:\n%s", got, want)
	}
	count := `{"by":["priority"],"groups":[{"value":"P0","count":2},{"value":"P2","count":1},{"value":"-","count":1}]}` + "\n"
	if got := p.pmoOK("list", "feature", "--by", "priority", "--count", "--json"); got != count {
		t.Errorf("--by priority --count --json:\n%s\nwant:\n%s", got, count)
	}
}

// A key that no row has, a third key, and --by on a tree or on show are usage errors.
func TestAGroupingThatCannotBeMadeIsRefused(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "--by", "bogus"}, `--by: no row has the key "bogus"; the keys are id, number, kind, title,`},
		{[]string{"list", "--by", "kind,status,priority"}, "--by takes one key or two, not 3"},
		{[]string{"tree", "--by", "status"}, "tree: --by is no longer a flag; the checkpoints in the order of their waits are pmo list checkpoint --open --by road_depth --select module"},
		{[]string{"show", "alpha", "--by", "status"}, "show: unknown flag --by"},
	} {
		if r := p.pmo(c.args...); r.code != 2 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.err)
		}
	}
}
