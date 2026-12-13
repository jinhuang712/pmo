package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

// keptJSON is the result of a write in JSON, with the links it kept and broke.
type keptJSON struct {
	ID   string `json:"id"`
	Kept []struct {
		ID  string `json:"id"`
		Was string `json:"was"`
		Now string `json:"now"`
	} `json:"kept_links"`
	Broken []struct {
		ID   string `json:"id"`
		Link string `json:"link"`
	} `json:"broken_links"`
}

// A move that takes a body to a doc in another folder writes the paths of its links again, so that they reach the
// same file and the same heading, and says on stdout which links it kept. The rendered doc links to what is there.
func TestAMoveKeepsTheLinksOfItsBody(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("move", "looks", "--in", "top")
	want := "looks  2.2  Looks\n" +
		"kept link in looks: evidence/look.png is now plan/evidence/look.png\n" +
		"kept link in looks: #part-b is now plan/NOTES.md#part-b\n"
	if r.code != 0 || r.out != want {
		t.Errorf("move: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	if doc := p.read("TOP.md"); !strings.Contains(doc, "![the look](plan/evidence/look.png) and [the part](plan/NOTES.md#part-b).") {
		t.Errorf("TOP.md does not link from its own folder:\n%s", doc)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("no link is broken after the move: %+v", r)
	}
	r = p.pmo("move", "looks", "--in", "notes")
	want = "looks  1.3  Looks\n" +
		"kept link in looks: plan/evidence/look.png is now evidence/look.png\n" +
		"kept link in looks: plan/NOTES.md#part-b is now #part-b\n"
	if r.code != 0 || r.out != want {
		t.Errorf("move back: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	r = p.pmo("move", "looks", "--in", "top", "--json")
	var got keptJSON
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 {
		t.Fatalf("move --json: exit %d %v\n%s", r.code, err, r.out)
	}
	if got.ID != "looks" || len(got.Kept) != 2 || len(got.Broken) != 0 || got.Kept[0].ID != "looks" ||
		got.Kept[0].Was != "evidence/look.png" || got.Kept[0].Now != "plan/evidence/look.png" {
		t.Errorf("move --json = %+v", got)
	}
}

// A move of a section to a doc in another folder writes again the links of the other bodies to its anchor.
func TestAMoveKeepsTheLinksOfOtherBodiesToItsAnchor(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("move", "part-b", "--in", "top")
	want := "part-b  2.2  Part\nkept link in looks: #part-b is now ../TOP.md#part-b\n"
	if r.code != 0 || r.out != want {
		t.Errorf("move: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	if doc := p.read("plan/NOTES.md"); !strings.Contains(doc, "[the part](../TOP.md#part-b)") {
		t.Errorf("plan/NOTES.md does not link to the section where it is now:\n%s", doc)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("no link is broken after the move: %+v", r)
	}
}

// A merge into an item of another doc keeps the links of the body it takes; one that breaks none prints its line alone.
func TestAMergeKeepsTheLinksOfTheBodyItTakes(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("merge", "near", "--into", "looks")
	if r.code != 0 || r.out != "merged near into looks  Looks\n" {
		t.Errorf("a merge that breaks nothing prints one line: %+v", r)
	}
	r = p.pmo("merge", "looks", "--into", "other", "--json")
	want := `{"from":"looks","into":"other","title":"Other","kept_links":[` +
		`{"id":"other","was":"evidence/look.png","now":"plan/evidence/look.png"},` +
		`{"id":"other","was":"#part-b","now":"plan/NOTES.md#part-b"}]}` + "\n"
	if r.code != 0 || r.out != want {
		t.Errorf("merge --json: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
}

// A rename of an item whose ID a body links to as an anchor writes the new ID in the link, since the heading has it.
func TestARenameKeepsALinkToItsAnchor(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmo("rename", "part-b", "part-c")
	want := "part-b -> part-c  Part\nkept link in looks: #part-b is now #part-c\n"
	if r.code != 0 || r.out != want {
		t.Errorf("rename: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	if doc := p.read("plan/NOTES.md"); !strings.Contains(doc, "[the part](#part-c)") {
		t.Errorf("plan/NOTES.md does not link to the new anchor:\n%s", doc)
	}
	if r := p.pmo("rename", "looks", "seen"); r.code != 0 || r.out != "looks -> seen  Looks\n" {
		t.Errorf("a rename that breaks nothing prints one line: %+v", r)
	}
}

// A link to what is gone stays as it is written, and the write says that it broke it. A link that was broken before
// the write is left alone, and not named again.
func TestARemovalSaysWhichLinkItBroke(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	body := "See ![the look](evidence/look.png), [the part](#part-b) and [the lost](evidence/lost.png).\n"
	if r := p.pmoIn(body, "set", "looks", "--body", "-"); r.code != 0 {
		t.Fatalf("set: %+v", r)
	}
	r := p.pmo("rm", "part-b", "--json")
	var got keptJSON
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 {
		t.Fatalf("rm --json: exit %d %v\n%s", r.code, err, r.out)
	}
	if len(got.Kept) != 0 || len(got.Broken) != 1 || got.Broken[0].ID != "looks" || got.Broken[0].Link != "#part-b" {
		t.Errorf("rm --json = %+v", got)
	}
	r = p.pmo("move", "looks", "--in", "top")
	want := "looks  2.2  Looks\nkept link in looks: evidence/look.png is now plan/evidence/look.png\n"
	if r.code != 0 || r.out != want {
		t.Errorf("move: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	if doc := p.read("TOP.md"); !strings.Contains(doc, "[the part](#part-b) and [the lost](evidence/lost.png)") {
		t.Errorf("the links broken before are not as they were written:\n%s", doc)
	}
}

// A batch says after its lines which links the run kept, in text and in JSON.
func TestABatchSaysWhichLinksItKept(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	r := p.pmoIn("move looks --in top\n", "batch")
	want := "looks  2.2  Looks\n" +
		"kept link in looks: evidence/look.png is now plan/evidence/look.png\n" +
		"kept link in looks: #part-b is now plan/NOTES.md#part-b\n"
	if r.code != 0 || r.out != want {
		t.Errorf("batch: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
	r = p.pmoIn("move looks --in notes\nmove looks --in top\n", "batch", "--json")
	want = `["looks  1.3  Looks","looks  2.2  Looks"]` + "\n"
	if r.code != 0 || r.out != want {
		t.Errorf("a run that leaves the links as they were keeps none: exit %d\n%s", r.code, r.out)
	}
	r = p.pmoIn("move looks --in notes\n", "batch", "--json")
	want = `["looks  1.3  Looks","kept link in looks: plan/evidence/look.png is now evidence/look.png",` +
		`"kept link in looks: plan/NOTES.md#part-b is now #part-b"]` + "\n"
	if r.code != 0 || r.out != want {
		t.Errorf("batch --json: exit %d\n%s\nwant:\n%s", r.code, r.out, want)
	}
}

// Putting the docs of the method in a folder of their own writes again the links to them, and the links of the bodies
// written in them.
func TestDocsDirKeepsTheLinksToTheDocsItMoves(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if !packedRun() {
		p.pmoOK("upgrade") // a store of version 1 has no settings
	}
	if err := os.MkdirAll(filepath.Join(p.dir, "pics"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("pics/a.png", "x")
	p.pmoOK("add", "doc", "Top", "--id", "top", "--path", "TOP.md")
	if r := p.pmoIn("![A picture](pics/a.png)\n", "add", "design", "Keep it calm", "--id", "calm", "--body", "-"); r.code != 0 {
		t.Fatalf("add design: %+v", r)
	}
	if r := p.pmoIn("See [the rules](DESIGNS.md) and [the first](DESIGNS.md#calm).\n", "add", "section", "Rules", "--id", "rules", "--in", "top", "--body", "-"); r.code != 0 {
		t.Fatalf("add section: %+v", r)
	}
	r := p.pmo("docs", "--dir", "docs")
	want := "kept link in rules: DESIGNS.md is now docs/DESIGNS.md\n" +
		"kept link in rules: DESIGNS.md#calm is now docs/DESIGNS.md#calm\n" +
		"kept link in calm: pics/a.png is now ../pics/a.png\n"
	if r.code != 0 || !strings.HasSuffix(r.out, want) || !strings.Contains(r.out, "docs/DESIGNS.md") {
		t.Errorf("docs --dir: exit %d\n%s\nwant it to end with:\n%s", r.code, r.out, want)
	}
	if doc := p.read("docs/DESIGNS.md"); !strings.Contains(doc, "![A picture](../pics/a.png)") {
		t.Errorf("docs/DESIGNS.md does not show the picture from its folder:\n%s", doc)
	}
	if doc := p.read("TOP.md"); !strings.Contains(doc, "[the rules](docs/DESIGNS.md) and [the first](docs/DESIGNS.md#calm)") {
		t.Errorf("TOP.md does not link to the doc where it is now:\n%s", doc)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("no link is broken after the docs moved: %+v", r)
	}
	r = p.pmo("docs", "--no-dir", "--json")
	var got struct {
		Result []json.RawMessage               `json:"result"`
		Kept   []struct{ ID, Was, Now string } `json:"kept_links"`
	}
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 {
		t.Fatalf("docs --no-dir --json: exit %d %v\n%s", r.code, err, r.out)
	}
	if len(got.Result) == 0 || len(got.Kept) != 3 || got.Kept[0].ID != "rules" || got.Kept[0].Now != "DESIGNS.md" || got.Kept[2].Now != "pics/a.png" {
		t.Errorf("docs --no-dir --json = %+v", got)
	}
}

// replace names on stdout the links in bodies that the content it puts in place breaks.
func TestReplaceSaysWhichLinkItBroke(t *testing.T) {
	t.Parallel()
	p := linkedProject(t)
	p.write("with.pmo", p.storeText())
	p.pmoOK("rm", "part-b")
	p.write("without.pmo", p.storeText())
	p.pmoOK("replace", "with.pmo")
	r := p.pmo("replace", "without.pmo")
	if r.code != 0 || !strings.HasSuffix(r.out, "\nbroken link in looks: #part-b is not found\n") {
		t.Errorf("replace: exit %d\n%s", r.code, r.out)
	}
	p.pmoOK("replace", "with.pmo")
	r = p.pmo("replace", "without.pmo", "--json")
	var got keptJSON
	if err := json.Unmarshal([]byte(r.out), &got); err != nil || r.code != 0 || len(got.Broken) != 1 || got.Broken[0].Link != "#part-b" {
		t.Errorf("replace --json: exit %d %v\n%s", r.code, err, r.out)
	}
}
