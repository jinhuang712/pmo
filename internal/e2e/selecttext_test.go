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
