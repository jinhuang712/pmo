package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (p *project) reminders() string {
	p.t.Helper()
	r := p.pmo("check")
	if r.code != 0 {
		p.t.Fatalf("check: exit %d %s", r.code, r.out)
	}
	return strings.ReplaceAll(noHints(r.err), "pmo: reminder: ", "")
}

// What was verified when the store was first committed was done before pmo came. What is verified later needs its proof.
func TestCheckLeavesAloneWhatCameInVerified(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "Old road" --status verified
add feature "Old" --status verified
add feature "Half" --status building
add feature "Later"
link old-road delivers half
`, "batch")
	want := "verified with no proof (1): old\na checkpoint is verified and something it delivers is not (1): old-road\n"
	if got := p.reminders(); got != want {
		t.Errorf("before the first commit nothing tells old from new:\n%s", got)
	}
	base := int(time.Now().Unix()) - 1000
	p.commitAt(base + 100)
	if got := p.reminders(); got != "" {
		t.Errorf("what came in verified is a slip of nobody:\n%s", got)
	}
	p.pmoOK("set", "later", "status=verified")
	if got, want := p.reminders(), "verified with no proof (1): later\n"; got != want {
		t.Errorf("got %swant %s", got, want)
	}
	p.commitAt(base + 200)
	p.pmoOK("set", "old", "status=building")
	p.commitAt(base + 300)
	p.pmoOK("set", "old", "status=verified")
	if got, want := p.reminders(), "verified with no proof (2): old, later\n"; got != want {
		t.Errorf("an item that is verified again needs its proof: got %swant %s", got, want)
	}
}

// A store that was committed empty first brought nothing in: what a later commit adds verified needs its proof, as the
// inbox and history read it.
func TestCheckRemindsOfWhatCameAfterAnEmptyFirstCommit(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	base := int(time.Now().Unix()) - 1000
	p.commitAt(base)
	p.add("feature", "Done")
	p.pmoOK("set", "done", "status=verified")
	p.commitAt(base + 100)
	if got, want := p.reminders(), "verified with no proof (1): done\n"; got != want {
		t.Errorf("got %swant %s", got, want)
	}
}

// A feature that was delivered and got more planned under it later takes nothing from the checkpoint.
func TestAReachedCheckpointOutlivesNewWorkUnderItsFeature(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint "First"
add checkpoint "Second"
add feature "Fly"
add feature "Swim"
link first delivers fly
link second delivers swim
`, "batch")
	base := int(time.Now().Unix()) - 1000
	p.commitAt(base + 100)
	p.pmoInOK("set fly status=verified proof=seen\nset first status=verified\n", "batch")
	p.commitAt(base + 200)
	p.pmoInOK("add feature \"Higher\" --in fly --status agreed\nset fly status=building\n", "batch")
	if got := p.reminders(); got != "" {
		t.Errorf("a feature was opened again after its checkpoint was reached:\n%s", got)
	}
	p.commitAt(base + 300)
	p.pmoOK("set", "second", "status=verified")
	if got, want := p.reminders(), "a checkpoint is verified and something it delivers is not (1): second\n"; got != want {
		t.Errorf("got %swant %s", got, want)
	}
}

func TestCheckRemindsOfOpenGroupsWithOnlyClosedFeatures(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add checkpoint Release
add feature Editor --status agreed
add feature Formatting --status archived --in editor
add feature Indent --status archived --in formatting
add feature Import --status not-planned --in editor
add feature Empty --status idea
`, "batch")
	const reminder = "a feature group is open but all its features are closed"
	if got := p.reminders(); got != reminder+" (1): editor\n" {
		t.Fatalf("reminders: %q", got)
	}
	wantLines(t, p.pmoOK("check", "--reminders"), reminder+" (1)", "  editor  Editor")
	if got := p.pmoOK("check", "--json"); got != "[]\n" {
		t.Errorf("a reminder changed the check result: %s", got)
	}
	if got := p.pmoOK("list", "--open", "--schedulable", "true", "--owner", ":none", "--titles"); strings.Contains(got, "editor") {
		t.Errorf("an open group became schedulable: %s", got)
	}
	p.pmoOK("set", "indent", "status=on-hold")
	if got := p.reminders(); strings.Contains(got, reminder) {
		t.Errorf("the group still reminds with an open nested feature: %s", got)
	}
	p.pmoOK("set", "indent", "status=archived")
	p.pmoOK("set", "editor", "status=archived")
	if got := p.reminders(); strings.Contains(got, reminder) {
		t.Errorf("the group still reminds after it closes: %s", got)
	}
}

// A path in a body is read from the folder of the doc that its item is written in. A move writes the path again, and
// pmo check names the item when the file it links to is gone, until the body gives a path to a file that is there.
func TestCheckRemindsOfALinkToAFileThatIsMissing(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if err := os.MkdirAll(filepath.Join(p.dir, "plan", "evidence"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("plan/evidence/look.png", "x")
	p.pmoOK("add", "doc", "Notes", "--id", "notes", "--path", "plan/NOTES.md")
	p.pmoOK("add", "doc", "Top", "--id", "top", "--path", "TOP.md")
	body := "See ![the look](evidence/look.png), [the same](evidence/look.png#top) and [the web](https://example.com/x.png).\n\n" +
		"In code it is text: `[none](evidence/none.png)`.\n"
	if r := p.pmoIn(body, "add", "section", "Looks", "--id", "looks", "--in", "notes", "--body", "-"); r.code != 0 {
		t.Fatalf("add: %+v", r)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("the link holds while the section is in the doc of its folder: %+v", r)
	}
	p.pmoOK("move", "looks", "--in", "top")
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("the move wrote the paths again: %+v", r)
	}
	if err := os.Rename(filepath.Join(p.dir, "plan", "evidence"), filepath.Join(p.dir, "evidence")); err != nil {
		t.Fatal(err)
	}
	want := "pmo: reminder: the body links to a file that is missing (1): looks\n"
	if r := p.pmo("check"); r.code != 0 || r.out != "" || noHints(r.err) != want {
		t.Errorf("check after the file moved: exit %d %q\n%s\nwant:\n%s", r.code, r.out, r.err, want)
	}
	if r := p.pmoIn(body, "set", "looks", "--body", "-"); r.code != 0 {
		t.Fatalf("set: %+v", r)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("the body gives the path from its place: %+v", r)
	}
}

// The work of a project with modules is done in its modules. A milestone of the project names the checkpoints it waits for.
func TestAMilestoneOfTheProjectWaitsForCheckpointsOfItsModules(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add module "The harness" --id harness --path docs/harness
add module "The desktop app" --id desktop --path docs/desktop
add checkpoint "Tools" --id tools --in harness --status verified --proof "TestTools"
add checkpoint "Sessions" --id sessions --in harness
add checkpoint "Composer" --id composer --in desktop
add feature "A feature" --id feat --in harness
add milestone "Inside" --id inside --in harness --before sessions
add release "v0.2.0" --id v0-2-0
add milestone "MVP" --id mvp
link mvp waits-for tools
link mvp waits-for composer
link mvp waits-for inside
link v0-2-0 waits-for mvp
`, "batch")
	out := p.pmoOK("show", "mvp")
	for _, w := range []string{"waits-for  tools", "waits-for  composer", "waits-for  inside", "awaited-by  v0-2-0"} {
		if !strings.Contains(out, w) {
			t.Errorf("show mvp lacks %q:\n%s", w, out)
		}
	}
	if out := p.pmoOK("show", "composer"); !strings.Contains(out, "awaited-by  mvp") {
		t.Errorf("the checkpoint must say who waits for it:\n%s", out)
	}
	// Only points on a road can wait for other points.
	for _, bad := range [][]string{{"feat", "tools"}, {"mvp", "harness"}} {
		if r := p.pmo("link", bad[0], "waits-for", bad[1]); r.code != 1 {
			t.Errorf("link %s waits-for %s: exit %d %s", bad[0], bad[1], r.code, r.err)
		}
	}
	if got := p.reminders(); strings.Contains(got, "waits for") {
		t.Errorf("an open milestone is no slip:\n%s", got)
	}
	p.pmoOK("set", "mvp", "status=verified", "proof=the tag")
	if got, want := p.reminders(), "verified while something it waits for is not (1): mvp\n"; !strings.Contains(got, want) {
		t.Errorf("got %swant %s", got, want)
	}
	p.pmoOK("set", "composer", "status=verified", "proof=TestComposer")
	p.pmoOK("set", "inside", "status=verified", "proof=the bar")
	if got := p.reminders(); strings.Contains(got, "waits for") {
		t.Errorf("all it waits for is reached:\n%s", got)
	}
	testCheckpointWaits(t, p)
}

func testCheckpointWaits(t *testing.T, p *project) {
	t.Helper()
	p.pmoInOK("link sessions waits-for tools\nlink composer waits-for sessions\n", "batch")
	if out := p.pmoOK("show", "sessions"); !strings.Contains(out, "waits-for  tools") || !strings.Contains(out, "awaited-by  composer") {
		t.Errorf("show sessions must name both directions of the dependency:\n%s", out)
	}
	if got, want := p.reminders(), "verified while something it waits for is not (1): composer\n"; !strings.Contains(got, want) {
		t.Errorf("got %swant %s", got, want)
	}
	p.pmoOK("set", "sessions", "status=verified", "proof=the tests passed")
	if got := p.reminders(); strings.Contains(got, "waits for") {
		t.Errorf("the checkpoint it waits for is reached:\n%s", got)
	}
	p.pmoOK("link", "tools", "waits-for", "composer")
	if got, want := p.reminders(), "waits-for forms a cycle (4):"; !strings.Contains(got, want) {
		t.Errorf("got %swant %s", got, want)
	}
}

func TestCheckRemindsOfBrokenMarkdownAnchors(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if err := os.MkdirAll(filepath.Join(p.dir, "docs"), 0o750); err != nil {
		t.Fatal(err)
	}
	p.write("docs/EXT.md", "# External\n\n<a id=\"here\"></a>\n\n## Details\n\ntext\n")
	p.pmoInOK(`{"cmd":"add","args":["doc","Notes","--id","notes","--path","docs/NOTES.md"]}
{"cmd":"add","args":["section","Real","--id","notes-real","--in","notes"],"body":"See [ext](EXT.md#details), [id](EXT.md#here), and [self](#notes-real)."}
{"cmd":"add","args":["section","BadSelf","--id","notes-bad","--in","notes"],"body":"Broken [same](#no-such-heading)."}
{"cmd":"add","args":["section","BadExt","--id","notes-ext","--in","notes"],"body":"Broken [ext](EXT.md#missing-anchor)."}
`, "batch", "--jsonl")
	got := p.reminders()
	want := "the body links to a heading or anchor that is missing (2): notes-bad, notes-ext\n"
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
