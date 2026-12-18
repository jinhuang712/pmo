package e2e

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOrderSiblings(t *testing.T) {
	t.Parallel()
	p := newProject(t).inProcess()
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

// ranksIn reads the rank of every item under a parent, by ID.
func ranksIn(t *testing.T, p *project, parent string) map[string]string {
	t.Helper()
	var rows []struct{ ID, Rank string }
	if err := json.Unmarshal([]byte(p.pmoOK("list", "--in", parent, "--json")), &rows); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rows {
		out[r.ID] = r.Rank
	}
	return out
}

// An order of some siblings changes the ranks of those alone, each taking the rank of a slot the named items held, so
// that a sibling it does not name keeps its rank and a branch that edits that sibling merges cleanly; a second run of
// the same order changes nothing at all. Siblings with the same rank still come in the order asked for.
func TestOrderChangesTheRanksOfTheNamedItemsAlone(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "module", "App", "--id", "app", "--path", "app")
	for _, id := range []string{"ca", "cb", "cc", "cd", "ce"} {
		p.pmoOK("add", "checkpoint", strings.ToUpper(id), "--id", id, "--in", "app")
	}
	before := ranksIn(t, p, "app")
	p.pmoOK("order", "cd", "cb")
	after := ranksIn(t, p, "app")
	if after["cb"] != before["cd"] || after["cd"] != before["cb"] {
		t.Errorf("the named items did not swap their slots: before %v, after %v", before, after)
	}
	for _, id := range []string{"ca", "cc", "ce"} {
		if after[id] != before[id] {
			t.Errorf("%s changed its rank from %s to %s though the order did not name it", id, before[id], after[id])
		}
	}
	wantLines(t, p.pmoOK("list", "--in", "app", "--titles"), "ca  CA", "cd  CD", "cc  CC", "cb  CB", "ce  CE")
	text := p.pmoOK("text")
	p.pmoOK("order", "cd", "cb")
	if p.pmoOK("text") != text {
		t.Error("the same order again changed the store")
	}
	// Two siblings with the same rank, as two branches can leave them: the order still holds.
	tied := strings.Replace(text, "rank: "+after["cc"]+"\n", "rank: "+after["ca"]+"\n", 1)
	p.write("tied.pmo", tied)
	p.pmoOK("replace", "tied.pmo")
	p.pmoOK("order", "cc", "ca")
	wantLines(t, p.pmoOK("list", "--in", "app", "--titles"), "cc  CC", "ca  CA", "cd  CD", "cb  CB", "ce  CE")
}
