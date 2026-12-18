package e2e

import (
	"slices"
	"strings"
	"testing"
)

// A filter whose value must be an item resolves it as --from does, a full ID or the start of one, and a value that
// names no item fails as not found with the IDs close to it, on list and tree, in place of keeping nothing silently.
// --evidence takes its word proof beside IDs, and refuses a value that is neither.
func TestAFilterByAnItemThatDoesNotExistNamesTheClosestIDs(t *testing.T) {
	t.Parallel()
	fixture := subworkProject(t)
	fixture.pmoOK("add", "checkpoint", "Preview", "--id", "preview")
	p := fixture.inProcess()
	if got := firstWords(p.pmoOK("list", "--owner", "prep", "--titles")); !slices.Equal(got, []string{"export", "quote-titles"}) {
		t.Errorf("--owner by the start of an ID: %v", got)
	}
	if got := firstWords(p.pmoOK("list", "--owner-via", "export", "--titles")); !slices.Equal(got, []string{"quote-titles"}) {
		t.Errorf("--owner-via: %v", got)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "--owner", "prepar-cp"}, "pmo: --owner: close to \"prepar-cp\":\n  prepare  "},
		{[]string{"list", "--owner", "pre"}, "\"pre\" fits several items; give more of the ID"},
		{[]string{"tree", "--owner", "no-such-cp"}, "pmo: --owner: no item has the ID \"no-such-cp\""},
		{[]string{"list", "--owner-via", "exprot"}, "pmo: --owner-via: close to \"exprot\":\n  export  "},
		{[]string{"list", "--evidence", "proofs"}, "no item has the ID \"proofs\"; it takes an ID, proof, :none or :any"},
	} {
		r := p.pmo(c.args...)
		if r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: exit %d\n%s", c.args, r.code, r.err)
		}
	}
	if r := p.pmo("list", "--owner", "nothing-like-it", "--json"); r.code != 1 || !strings.Contains(r.err, `"code":"not-found"`) {
		t.Errorf("JSON: exit %d\n%s", r.code, r.err)
	}
	for _, args := range [][]string{{"--evidence", "proof"}, {"--evidence", ":none"}, {"--owner", ":any"}} {
		if r := p.pmo(append([]string{"list"}, args...)...); r.code != 0 {
			t.Errorf("%v: exit %d\n%s", args, r.code, r.err)
		}
	}
}
