package e2e

import (
	"strings"
	"testing"
)

// TestSelectSeveralItemsInText reads two fields of several items in one call, in text and in JSON, where one item
// lacks one of the fields: the field is left out of that item, and nothing fails.
func TestSelectSeveralItemsInText(t *testing.T) {
	t.Parallel()
	p := shapingProject(t)
	p.pmoOK("set", "beta-thing", "proof=TestBeta")
	p.write("body.md", "Gamma's body.\n\nTwo paragraphs.\n")
	p.pmoOK("set", "gamma-thing", "--body", "@body.md")

	want := "alpha-thing  1  feature\n" +
		"status:   💭 idea\n" +
		"\n" +
		"beta-thing  2  feature\n" +
		"status:   ⬜ agreed\n" +
		"proof:    TestBeta\n"
	if got := p.pmoOK("show", "alpha-thing", "beta-thing", "--select", "status,proof"); got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("show", "alpha-thing", "beta-thing", "--json", "--select", "status,proof"); got != `[{"status":"idea"},{"status":"agreed","proof":"TestBeta"}]`+"\n" {
		t.Errorf("json, several: %s", got)
	}
	// one item without the key: an object without it, not a failure
	if got := p.pmoOK("show", "alpha-thing", "--json", "--select", "status,proof"); got != `{"status":"idea"}`+"\n" {
		t.Errorf("json, one item that lacks proof: %s", got)
	}
	if got := p.pmoOK("show", "alpha-thing", "--json", "--select", "proof"); got != "{}\n" {
		t.Errorf("json, only a key the item lacks: %s", got)
	}
	// the body alone, under the line that names its item
	if got := p.pmoOK("show", "gamma-thing", "alpha-thing", "--select", "body"); got != "gamma-thing  3  feature\n\nGamma's body.\n\nTwo paragraphs.\n\nalpha-thing  1  feature\n" {
		t.Errorf("body:\n%s", got)
	}
	// a key that no item can have is still a usage error, in text as in JSON
	for _, args := range [][]string{{"show", "alpha-thing", "--select", "stauts"}, {"show", "alpha-thing", "--json", "--select", "stauts"}} {
		if r := p.pmo(args...); r.code != 2 || !strings.Contains(r.err, "stauts") || !strings.Contains(r.err, "proof") {
			t.Errorf("%v: exit %d err %q", args, r.code, r.err)
		}
	}
	// a command other than show, list and tree still needs --json
	if r := p.pmo("find", "thing", "--select", "id"); r.code != 2 || !strings.Contains(r.err, "--json, or with show") {
		t.Errorf("list without --json: exit %d err %q", r.code, r.err)
	}
}

// Selecting body reads the bodies in JSON as it does in text, on list and on tree, at every depth, without --full: an
// item without a body has none to give, and the read of the other keys still leaves them out.
func TestSelectingBodyInJSONReadsTheBodies(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add feature "Parent" --id parent
add task "Child" --id child --in parent
add task "Bare" --id bare --in parent
`, "batch")
	p.write("parent.md", "Parent text.")
	p.write("child.md", "Child text.")
	p.pmoOK("set", "parent", "--body", "@parent.md")
	p.pmoOK("set", "child", "--body", "@child.md")
	if got := p.pmoOK("list", "--json", "--select", "id,body"); got != `[{"id":"parent","body":"Parent text."},{"id":"child","body":"Child text."},{"id":"bare"}]`+"\n" {
		t.Errorf("list:\n%s", got)
	}
	if got := p.pmoOK("list", "--json", "--select", "id"); got != `[{"id":"parent"},{"id":"child"},{"id":"bare"}]`+"\n" {
		t.Errorf("list without body:\n%s", got)
	}
	got := p.pmoOK("tree", "--json", "--select", "id,body,children")
	for _, want := range []string{`"id":"parent","body":"Parent text."`, `"id":"child","body":"Child text."`} {
		if !strings.Contains(got, want) {
			t.Errorf("tree lacks %s:\n%s", want, got)
		}
	}
	if strings.Contains(p.pmoOK("tree", "--json", "--select", "id,children"), "body") {
		t.Errorf("tree without body in the select gives bodies")
	}
}

// A row in JSON keeps its ID beside the keys that --select names, since a row is known by its ID: on list, on tree
// at every depth and on the items of groups. A count, and show, keep only what is named.
func TestARowInJSONKeepsItsIDBesideTheSelectedKeys(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK(`
add feature "Parent" --id parent
add task "Child" --id child --in parent
`, "batch")
	if got := p.pmoOK("list", "--json", "--select", "status"); got != `[{"id":"parent","status":"idea"},{"id":"child","status":"idea"}]`+"\n" {
		t.Errorf("list:\n%s", got)
	}
	if got := p.pmoOK("list", "--json", "--select", "status,id"); got != `[{"status":"idea","id":"parent"},{"status":"idea","id":"child"}]`+"\n" {
		t.Errorf("list that names the ID:\n%s", got)
	}
	if got := p.pmoOK("tree", "--json", "--select", "status,children"); got != `[{"id":"parent","status":"idea","children":[{"id":"child","status":"idea","children":[]}]}]`+"\n" {
		t.Errorf("tree:\n%s", got)
	}
	want := `{"by":["status"],"groups":[{"value":"idea","count":2,"items":[{"id":"parent","kind":"feature"},{"id":"child","kind":"task"}]}]}` + "\n"
	if got := p.pmoOK("list", "--by", "status", "--json", "--select", "kind"); got != want {
		t.Errorf("groups:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("list", "--count", "--json", "--select", "count"); got != `{"count":2}`+"\n" {
		t.Errorf("count:\n%s", got)
	}
	if got := p.pmoOK("show", "parent", "--json", "--select", "status"); got != `{"status":"idea"}`+"\n" {
		t.Errorf("show:\n%s", got)
	}
}
