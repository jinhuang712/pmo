package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// linkedProject has a doc in plan/ whose section shows a picture beside it and links to a section by its ID, and a
// doc at the root.
func linkedProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	if err := os.MkdirAll(filepath.Join(p.dir, "plan", "evidence"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("plan/evidence/look.png", "x")
	p.pmoInOK(`
add doc "Notes" --id notes --path plan/NOTES.md
add doc "Top" --id top --path TOP.md
add section "Part" --id part-b --in notes
add section "Other" --id other --in top
add section "Near" --id near --in notes
`, "batch")
	body := "See ![the look](evidence/look.png) and [the part](#part-b).\n"
	if r := p.pmoIn(body, "add", "section", "Looks", "--id", "looks", "--in", "notes", "--body", "-"); r.code != 0 || r.out != "looks  -  Looks\n" {
		t.Fatalf("add with links that hold: %+v", r)
	}
	return p
}

// A move that takes a body to a doc in another folder says on stdout which links it broke, and exits with 0.
func TestAMoveSaysWhichLinkItBroke(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("move", "looks", "--in", "top")
	want := "looks  2.2  Looks\nbroken link in looks: evidence/look.png is not found\nbroken link in looks: #part-b is not found\n"
	if r.code != 0 || r.out != want {
		t.Errorf("move: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	// moving back mends them, and a move that breaks nothing says nothing more
	if r := p.pmo("move", "looks", "--in", "notes"); r.code != 0 || r.out != "looks  1.3  Looks\n" {
		t.Errorf("move back: %+v", r)
	}
	r = p.pmo("move", "looks", "--in", "top", "--json")
	var got struct {
		ID     string `json:"id"`
		Broken []struct {
			ID   string `json:"id"`
			Link string `json:"link"`
		} `json:"broken_links"`
	}
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 {
		t.Fatalf("move --json: exit %d %v\n%s", r.code, err, r.out)
	}
	if got.ID != "looks" || len(got.Broken) != 2 || got.Broken[0].ID != "looks" || got.Broken[0].Link != "evidence/look.png" {
		t.Errorf("move --json = %+v", got)
	}
}

// A merge into an item of another doc breaks the links of the body it takes, and says so; one that breaks none
// prints its line alone.
func TestAMergeSaysWhichLinkItBroke(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("merge", "near", "--into", "looks")
	if r.code != 0 || r.out != "merged near into looks  Looks\n" {
		t.Errorf("a merge that breaks nothing prints one line: %+v", r)
	}
	r = p.pmo("merge", "looks", "--into", "other", "--json")
	want := `{"from":"looks","into":"other","title":"Other","broken_links":[{"id":"other","link":"evidence/look.png"},{"id":"other","link":"#part-b"}]}` + "\n"
	if r.code != 0 || r.out != want {
		t.Errorf("merge --json: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
}

// A rename of an item whose ID a body links to as an anchor breaks the link; a link that was broken already is not
// said again when its item is renamed.
func TestARenameSaysWhichLinkItBroke(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("rename", "part-b", "part-c")
	want := "part-b -> part-c  Part\nbroken link in looks: #part-b is not found\n"
	if r.code != 0 || r.out != want {
		t.Errorf("rename: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	if r := p.pmo("rename", "looks", "seen"); r.code != 0 || r.out != "looks -> seen  Looks\n" {
		t.Errorf("a link broken before is not new: %+v", r)
	}
	r = p.pmo("rename", "part-c", "part-b")
	if r.code != 0 || r.out != "part-c -> part-b  Part\n" {
		t.Errorf("a rename that mends a link says nothing of it: %+v", r)
	}
}

// A batch says after its lines which links the run broke, in text and in JSON.
func TestABatchSaysWhichLinkItBroke(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmoIn("move looks --in top\n", "batch")
	want := "looks  2.2  Looks\nbroken link in looks: evidence/look.png is not found\nbroken link in looks: #part-b is not found\n"
	if r.code != 0 || r.out != want {
		t.Errorf("batch: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	r = p.pmoIn("move looks --in notes\nmove looks --in top\n", "batch", "--json")
	want = `["looks  1.3  Looks","looks  2.2  Looks"]` + "\n"
	if r.code != 0 || r.out != want {
		t.Errorf("a run that leaves the links as they were breaks none: exit %d\n%s", r.code, r.out)
	}
	p.pmoOK("move", "looks", "--in", "notes")
	r = p.pmoIn("move looks --in top\n", "batch", "--json")
	want = `["looks  2.2  Looks","broken link in looks: evidence/look.png is not found","broken link in looks: #part-b is not found"]` + "\n"
	if r.code != 0 || r.out != want {
		t.Errorf("batch --json: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
}
