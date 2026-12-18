package e2e

import (
	"strings"
	"testing"
)

func TestSelfLinksAreRefusedAndOldOnesCanBeRemoved(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
	p.pmoInOK("add checkpoint First\nadd checkpoint Second\nlink first relates second\n", "batch")
	before := p.disk()
	for _, rel := range []string{"blocks", "blocked-by", "waits-for", "awaited-by", "relates"} {
		r := p.pmo("link", "first", rel, "fir", "--json")
		if f := wantFailure(t, r, 1, "refused"); !strings.Contains(f.Message, "itself") {
			t.Errorf("%s: %s", rel, f.Message)
		}
	}
	for _, args := range [][]string{{"batch"}, {"batch", "--dry-run"}} {
		r := p.pmoIn("add task Next\nlink next blocks next\n", args...)
		if r.code != 1 || !failedOnly(r.out, "line 2: refused: next") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if changes := p.changedSince(before); len(changes) != 0 {
		t.Fatalf("refusal changed %v", changes)
	}
	p.putStore(strings.Replace(p.storeText(), "link: relates second", "link: relates first", 1))
	if r := p.pmo("check"); r.code != 4 || !strings.Contains(r.out, "link relates first: an item cannot link to itself") {
		t.Fatalf("existing self-link: %+v", r)
	}
	p.pmoOK("set", "second", "priority=P2")
	p.pmoOK("unlink", "first", "relates", "first")
	p.pmoOK("check")
}
