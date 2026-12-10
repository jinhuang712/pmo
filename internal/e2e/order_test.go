package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOrderSiblings(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "module", "App", "--id", "app", "--path", "app")
	p.pmoOK("add", "checkpoint", "First", "--id", "c1", "--in", "app")
	p.pmoOK("add", "milestone", "M1", "--id", "m1", "--in", "app")
	p.pmoOK("add", "checkpoint", "Second", "--id", "c2", "--in", "app")
	p.pmoOK("add", "checkpoint", "Third", "--id", "c3", "--in", "app")
	p.pmoOK("add", "feature", "Root F", "--id", "rf")

	// Subset reorder moves only the named checkpoints into each other's slots, leaving milestone M1 between slots 1 and 2.
	out := p.pmoOK("order", "c3", "c1", "c2")
	if out != "c3 c1 c2\n" {
		t.Fatalf("order output: %q", out)
	}
	wantLines(t, p.pmoOK("list", "--in", "app"),
		"c3  1  idea  -  checkpoint  Third",
		"m1  -  idea  -  milestone  M1",
		"c1  2  idea  -  checkpoint  First",
		"c2  3  idea  -  checkpoint  Second",
	)
	// Full reorder across all siblings in App including the milestone.
	p.pmoOK("order", "c2", "c1", "m1", "c3")
	wantLines(t, p.pmoOK("list", "--in", "app"),
		"c2  1  idea  -  checkpoint  Second",
		"c1  2  idea  -  checkpoint  First",
		"m1  -  idea  -  milestone  M1",
		"c3  3  idea  -  checkpoint  Third",
	)
	// Refusals: fewer than two IDs, duplicates, and items under different parents.
	if r := p.pmo("order", "c1"); r.code != 2 {
		t.Errorf("single arg: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("order", "c1", "c1"); r.code != 1 || !strings.Contains(r.err, "more than once") {
		t.Errorf("duplicate: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("order", "c1", "rf"); r.code != 1 || !strings.Contains(r.err, "same parent") {
		t.Errorf("different parents: exit %d %q", r.code, r.err)
	}
	// Batch + --json support.
	jsonOut := p.pmoInOK2("order c1 c2\n", "batch", "--json")
	var got []string
	if err := json.Unmarshal([]byte(jsonOut), &got); err != nil || len(got) != 1 || got[0] != "c1 c2" {
		t.Errorf("batch order json = %q err=%v", jsonOut, err)
	}
}
