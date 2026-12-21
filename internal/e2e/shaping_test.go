package e2e

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// shapingProject holds three features, two of them idea and one agreed.
func shapingProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	// Only setup runs in process. A caller may need the real working directory for file arguments.
	setup := p.inProcess()
	setup.add("feature", "Alpha thing", "--summary", "first")
	setup.add("feature", "Beta thing", "--summary", "second", "--status", "agreed")
	setup.add("feature", "Gamma thing", "--summary", "third")
	return p
}

func TestShowSeveral(t *testing.T) {
	t.Parallel()
	p := shapingProject(t).inProcess()
	one := func(id string) string { return p.pmoOK("--quiet", "show", id) }
	if got, want := p.pmoOK("--quiet", "show", "alpha-thing", "gamma-thing"), one("alpha-thing")+"\n"+one("gamma-thing"); got != want {
		t.Errorf("two items in text:\n%s\nwant:\n%s", got, want)
	}
	// the order given is the order printed
	if got, want := p.pmoOK("--quiet", "show", "gamma-thing", "alpha-thing"), one("gamma-thing")+"\n"+one("alpha-thing"); got != want {
		t.Errorf("reversed:\n%s\nwant:\n%s", got, want)
	}
	// the same item twice, and by two spellings, is printed once
	if got := p.pmoOK("--quiet", "show", "alpha-thing", "alpha", "alpha-thing"); got != one("alpha-thing") {
		t.Errorf("duplicates:\n%s", got)
	}
	// a failing ID prints none of the items, only the failure
	r := p.pmo("--quiet", "show", "alpha-thing", "no-such-item", "gamma-thing")
	if r.code != 1 || !failedOnly(r.out, "no-such-item") || !strings.Contains(r.err, "no-such-item") {
		t.Errorf("failing ID: exit %d out %q err %q", r.code, r.out, r.err)
	}
	if r := p.pmo("--quiet", "show"); r.code != 2 {
		t.Errorf("no ID: exit %d", r.code)
	}
	// routine show of ordinary items carries no hint
	if r := p.pmo("show", "alpha-thing", "gamma-thing"); r.err != "" {
		t.Errorf("hints: %q", r.err)
	}
}

func TestShowSeveralJSON(t *testing.T) {
	t.Parallel()
	p := shapingProject(t).inProcess()
	a := strings.TrimSpace(p.pmoOK("--quiet", "show", "alpha-thing", "--json"))
	g := strings.TrimSpace(p.pmoOK("--quiet", "show", "gamma-thing", "--json"))
	if !strings.HasPrefix(a, "{") {
		t.Fatalf("one ID must stay an object: %s", a)
	}
	if got := strings.TrimSpace(p.pmoOK("--quiet", "show", "gamma-thing", "alpha-thing", "--json")); got != "["+g+","+a+"]" {
		t.Errorf("two IDs:\n%s", got)
	}
	// duplicates leave one item, which prints as an object again
	if got := strings.TrimSpace(p.pmoOK("--quiet", "show", "alpha-thing", "alpha-thing", "--json")); got != a {
		t.Errorf("duplicates:\n%s", got)
	}
	r := p.pmo("--quiet", "show", "alpha-thing", "nope", "--json")
	if r.code != 1 || r.out != "" {
		t.Errorf("failing ID: exit %d out %q", r.code, r.out)
	}
}

func TestListLimit(t *testing.T) {
	t.Parallel()
	p := shapingProject(t).inProcess()
	all := strings.Split(strings.TrimSpace(p.pmoOK("--quiet", "list")), "\n")
	if len(all) != 3 {
		t.Fatalf("list:\n%v", all)
	}
	r := p.pmo("--quiet", "list", "--limit", "2")
	if r.code != 0 || r.out != strings.Join(all[:2], "\n")+"\n" || noHints(r.err) != "pmo: showing 2 of 3\n" {
		t.Errorf("list --limit 2: exit %d out %q err %q", r.code, r.out, r.err)
	}
	// a limit that cuts nothing says nothing
	for _, n := range []string{"3", "10"} {
		if r := p.pmo("--quiet", "list", "--limit", n); r.out != strings.Join(all, "\n")+"\n" || noHints(r.err) != "" {
			t.Errorf("list --limit %s: out %q err %q", n, r.out, r.err)
		}
	}
	// filters come first
	if r := p.pmo("--quiet", "list", "--status", "idea", "--limit", "1"); strings.Count(r.out, "\n") != 1 || noHints(r.err) != "pmo: showing 1 of 2\n" {
		t.Errorf("filtered: out %q err %q", r.out, r.err)
	}
	// json cuts the array
	r = p.pmo("--quiet", "list", "--limit", "1", "--json", "--select", "id")
	if r.out != `[{"id":"alpha-thing"}]`+"\n" || noHints(r.err) != "pmo: showing 1 of 3\n" {
		t.Errorf("json: out %q err %q", r.out, r.err)
	}
	// --count ignores the limit
	if r := p.pmo("--quiet", "list", "--limit", "1", "--count"); r.out != "3\n" || noHints(r.err) != "" {
		t.Errorf("count: out %q err %q", r.out, r.err)
	}
	if r := p.pmo("--quiet", "list", "--limit", "1", "--count", "--json"); r.out != `{"count":3}`+"\n" {
		t.Errorf("count json: out %q", r.out)
	}
	for _, n := range []string{"0", "-1", "x", "1.5", ""} {
		if r := p.pmo("list", "--limit", n); n != "" && (r.code != 2 || !failedOnly(r.out, "--limit takes a number")) {
			t.Errorf("list --limit %q: exit %d out %q", n, r.code, r.out)
		}
	}
}

func TestFindLimit(t *testing.T) {
	t.Parallel()
	p := shapingProject(t).inProcess()
	r := p.pmo("--quiet", "find", "thing", "--limit", "2")
	if r.code != 0 || strings.Count(r.out, "  feature  ") != 2 || noHints(r.err) != "pmo: showing 2 of 3\n" {
		t.Errorf("find --limit 2: exit %d out %q err %q", r.code, r.out, r.err)
	}
	if r := p.pmo("--quiet", "find", "thing", "--limit", "3"); strings.Count(r.out, "  feature  ") != 3 || noHints(r.err) != "" {
		t.Errorf("find --limit 3: out %q err %q", r.out, r.err)
	}
	r = p.pmo("--quiet", "find", "thing", "--limit", "1", "--json", "--select", "id")
	if r.out != `[{"id":"alpha-thing"}]`+"\n" || noHints(r.err) != "pmo: showing 1 of 3\n" {
		t.Errorf("json: out %q err %q", r.out, r.err)
	}
	if r := p.pmo("find", "thing", "--limit", "0"); r.code != 2 {
		t.Errorf("bad n: exit %d", r.code)
	}
	if r := p.pmo("find", "thing", "--limit", "2", "--whole"); r.code != 2 {
		t.Errorf("limit with whole: exit %d", r.code)
	}
}

func TestFindWholeReturnsAllHits(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	var b strings.Builder
	for i := range 25 {
		fmt.Fprintf(&b, "add task \"Needle item %02d\" --id needle-%02d\n", i, i)
	}
	p.pmoInOK(b.String(), "batch")
	r := p.pmo("find", "Needle")
	if r.code != 0 || strings.Count(r.out, "  task  ") != 20 || noHints(r.err) != "pmo: showing 20 of 25 (--whole prints all)\n" {
		t.Fatalf("default find: code=%d hits=%d err=%q", r.code, strings.Count(r.out, "  task  "), r.err)
	}
	all := p.pmo("find", "Needle", "--whole")
	if all.code != 0 || strings.Count(all.out, "  task  ") != 25 || noHints(all.err) != "" {
		t.Fatalf("find --whole: code=%d hits=%d err=%q", all.code, strings.Count(all.out, "  task  "), all.err)
	}
	var hits []any
	if err := json.Unmarshal([]byte(p.pmoOK("find", "Needle", "--whole", "--json")), &hits); err != nil || len(hits) != 25 {
		t.Errorf("find --whole --json: len=%d err=%v", len(hits), err)
	}
}

func TestSelect(t *testing.T) {
	t.Parallel()
	p := shapingProject(t).inProcess()
	// an object, in the order selected
	if got := p.pmoOK("--quiet", "show", "alpha-thing", "--json", "--select", "status,id"); got != `{"status":"idea","id":"alpha-thing"}`+"\n" {
		t.Errorf("object: %s", got)
	}
	if got := p.pmoOK("--quiet", "show", "alpha-thing", "--json", "--select", "id", "--select", "title"); got != `{"id":"alpha-thing","title":"Alpha thing"}`+"\n" {
		t.Errorf("repeated flag: %s", got)
	}
	// an array, each object cut
	if got := p.pmoOK("--quiet", "list", "--json", "--select", "title,id"); got !=
		`[{"title":"Alpha thing","id":"alpha-thing"},{"title":"Beta thing","id":"beta-thing"},{"title":"Gamma thing","id":"gamma-thing"}]`+"\n" {
		t.Errorf("array: %s", got)
	}
	// a key that one object lacks is left out of that object only
	if got := p.pmoOK("--quiet", "show", "alpha-thing", "beta-thing", "--json", "--select", "id,status"); got != `[{"id":"alpha-thing","status":"idea"},{"id":"beta-thing","status":"agreed"}]`+"\n" {
		t.Errorf("missing key: %s", got)
	}
	p.add("feature", "Delta thing")
	if got := p.pmoOK("--quiet", "show", "delta-thing", "alpha-thing", "--json", "--select", "summary,id"); got != `[{"id":"delta-thing"},{"summary":"first","id":"alpha-thing"}]`+"\n" {
		t.Errorf("key that one object lacks: %s", got)
	}
	// an unknown key is a usage error that lists the keys there are; under --json the error is JSON too
	r := p.pmo("--quiet", "list", "--json", "--select", "id,nope")
	if r.code != 2 || r.out != "" || !strings.Contains(r.err, `"code":"usage"`) || !strings.Contains(r.err, `nope`) || !strings.Contains(r.err, "title") {
		t.Errorf("unknown key: exit %d out %q err %q", r.code, r.out, r.err)
	}
	// without --json it is a usage error, but on show, list and tree
	if r := p.pmo("--quiet", "find", "thing", "--select", "id"); r.code != 2 || !failedOnly(r.out, "--json") || !strings.Contains(r.err, "--json") {
		t.Errorf("no --json: exit %d out %q err %q", r.code, r.out, r.err)
	}
	// an empty result prints as it is, even with a key that nothing has
	if got := p.pmoOK("--quiet", "list", "--status", "archived", "--json", "--select", "id"); got != "[]\n" {
		t.Errorf("empty: %q", got)
	}
	// every command takes it
	if got := p.pmoOK("--quiet", "list", "--count", "--json", "--select", "count"); got != `{"count":4}`+"\n" {
		t.Errorf("count: %q", got)
	}
}
