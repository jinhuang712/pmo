package cli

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
	if r := p.invoke("", "list", "--by", "kind,priority", "--titles"); r.code != 2 || !strings.Contains(r.err, "--by with two keys draws a grid of IDs, and takes no --titles, --summary or --full") {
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
		if r := p.invoke("", c.args...); r.code != 2 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.err)
		}
	}
}

// --sort count orders the groups of --by by their number of items, and -count from the most down; groups of one
// number keep the order of their values, - stays last, the other keys of --sort order the items in each group, a grid
// orders its rows by their totals, and with no groups count is no key.
func TestTheGroupsOrderByTheirNumberOfItems(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--by", "status", "--sort", "count", "--count"}, "status: building (1)\nstatus: idea (3)\n"},
		{[]string{"--by", "status", "--sort", "-count", "--count"}, "status: idea (3)\nstatus: building (1)\n"},
		{[]string{"--by", "priority", "--sort", "count", "--count"}, "priority: P2 (1)\npriority: P0 (2)\npriority: - (1)\n"},
		{[]string{"--by", "status", "--sort", "count,priority", "--titles"}, "status: building (1)\n  delta  Delta\nstatus: idea (3)\n  beta  Beta\n  alpha  Alpha\n  gamma  Gamma\n"},
		{[]string{"--by", "priority", "--sort", "-count", "--count", "--json"}, `{"by":["priority"],"groups":[{"value":"P0","count":2},{"value":"P2","count":1},{"value":"-","count":1}]}` + "\n"},
	} {
		if got := p.pmoOK(append([]string{"list", "feature"}, c.args...)...); got != c.want {
			t.Errorf("%v:\n%s\nwant:\n%s", c.args, got, c.want)
		}
	}
	grid := "            P0           P1  P2     -\n" +
		"----------  -----------  --  -----  -------------\n" +
		"feature     beta, delta  ·   alpha  gamma\n" +
		"checkpoint  ·            ·   ·      first, second\n" +
		"task        ·            d2  d1     ·\n" +
		"module      ·            ·   ·      app\n"
	if got := p.pmoOK("list", "--by", "kind,priority", "--sort", "-count"); got != grid {
		t.Errorf("a grid by its totals:\n%s\nwant:\n%s", got, grid)
	}
	for _, args := range [][]string{{"list", "--sort", "-count"}, {"tree", "--sort", "count"}} {
		if r := p.invoke("", args...); r.code != 2 || !strings.Contains(r.err, "--sort: count is no key of a row: it orders the groups of --by by their number of items") {
			t.Errorf("%v: exit %d\n%s", args, r.code, r.err)
		}
	}
	if r := p.invoke("", "list", "--by", "status", "--sort", "count,-count"); r.code != 2 || !strings.Contains(r.err, "give count once") {
		t.Errorf("count twice: exit %d\n%s", r.code, r.err)
	}
}

// A key that --sort names with a - has its groups from the highest value down, as the rows of a list sort, and - stays
// last; the second key of a grid orders its columns the same way, and a key that --sort does not name keeps its order.
func TestTheGroupsOfAKeySortedDownComeFromTheHighest(t *testing.T) {
	t.Parallel()
	p := sortProject(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--by", "status", "--sort", "-status"}, "status: building (1)\nstatus: idea (3)\n"},
		{[]string{"--by", "status", "--sort", "status"}, "status: idea (3)\nstatus: building (1)\n"},
		{[]string{"--by", "priority", "--sort", "-priority"}, "priority: P2 (1)\npriority: P0 (2)\npriority: - (1)\n"},
		{[]string{"--by", "priority", "--sort", "-status"}, "priority: P0 (2)\npriority: P2 (1)\npriority: - (1)\n"},
		{[]string{"--by", "priority", "--sort", "-priority", "--json"}, `{"by":["priority"],"groups":[{"value":"P2","count":1},{"value":"P0","count":2},{"value":"-","count":1}]}` + "\n"},
	} {
		if got := p.pmoOK(append([]string{"list", "feature", "--count"}, c.args...)...); got != c.want {
			t.Errorf("%v:\n%s\nwant:\n%s", c.args, got, c.want)
		}
	}
}
