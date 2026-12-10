package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBulkUntag(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "One", "--id", "one", "--tag", "cp1,keep,old")
	p.pmoOK("add", "feature", "Two", "--id", "two", "--tag", "cp1,cp2,stay")
	p.pmoOK("add", "feature", "Three", "--id", "three", "--tag", "stay")

	if out := p.pmoOK("untag", "one", "--all"); out != "one  -\n" {
		t.Fatalf("untag --all: %q", out)
	}
	if out := p.pmoOK("untag", "--everywhere", "cp1", "cp2"); out != "two  stay\n" {
		t.Fatalf("untag --everywhere: %q", out)
	}
	if got := p.pmoOK("untag", "--everywhere", "absent", "--json"); got != `{"items":[]}`+"\n" {
		t.Fatalf("absent --everywhere json: %q", got)
	}
	// Bare untag with one arg still exits 2; conflicting/invalid flag combinations fail usage.
	for _, args := range [][]string{{"untag", "two"}, {"untag", "two", "--all", "stay"}, {"untag", "--all", "--everywhere", "stay"}, {"untag", "--everywhere"}} {
		if r := p.pmo(args...); r.code != 2 {
			t.Errorf("%v: exit %d %q, want 2", args, r.code, r.err)
		}
	}
	p.pmoOK("tag", "one", "old", "batch-tag")
	jsonOut := p.pmoInOK2("untag --everywhere batch-tag\nuntag two --all\n", "batch", "--json")
	var got []string
	if err := json.Unmarshal([]byte(jsonOut), &got); err != nil || len(got) != 2 || got[0] != "one  old" || got[1] != "two  -" {
		t.Errorf("batch untag json = %q err=%v", jsonOut, err)
	}
	if strings.Contains(p.pmoOK("list"), "batch-tag") {
		t.Error("batch-tag was not removed")
	}
}
