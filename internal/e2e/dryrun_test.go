package e2e

import (
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
)

// disk is every file under the project, git's own included, with its bytes.
func (p *project) disk() map[string]string {
	p.t.Helper()
	out := map[string]string{}
	root, err := os.OpenRoot(p.dir)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	fsys := root.FS()
	err = fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		out[name] = string(b)
		return nil
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return out
}

// changedSince names the files that are new, gone or different now, outside git's folder.
func (p *project) changedSince(before map[string]string) []string {
	p.t.Helper()
	after := p.disk()
	var out []string
	for name, text := range after {
		if old, ok := before[name]; (!ok || old != text) && !strings.HasPrefix(name, ".git/") {
			out = append(out, name)
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok && !strings.HasPrefix(name, ".git/") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// dryLine splits the last line of stderr of a dry run into the files it names. It fails when the line is not there.
func dryLine(t *testing.T, r result) []string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(r.err, "\n"), "\n")
	last := lines[len(lines)-1]
	const head = "pmo: dry run: nothing written; "
	rest, ok := strings.CutPrefix(last, head)
	if !ok {
		t.Fatalf("stderr does not end with the dry-run line:\n%s", r.err)
	}
	if rest == "no file would change" {
		return nil
	}
	list, ok := strings.CutPrefix(rest, "would write ")
	if !ok {
		t.Fatalf("a dry-run line that says neither: %q", last)
	}
	files := strings.Split(list, ", ")
	slices.Sort(files)
	return files
}

// dryProject has a module with a doc, three features, a checkpoint, a file to hang and a body to edit.
func dryProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoInOK(`
add module App --path docs/app
add doc Notes --path docs/app/NOTES.md --in app
add section Intro --in notes --id notes-intro
add section More --in notes --id notes-more
add feature One --in app
add feature Two --in app
add feature Three --in app
add checkpoint Cp --in app
`, "batch")
	p.write("body.md", "Needs the old text.\n")
	p.pmoOK("set", "one", "--body", "@body.md")
	p.write("pic.png", "x")
	return p
}

// dryCommands are commands that change the store, in the order that they run on dryProject, each with a change that
// also writes a doc when it says so.
var dryCommands = [][]string{
	{"add", "feature", "Fresh", "--in", "app"},
	{"add", "feature", "Fresh json", "--in", "app", "--json"},
	{"set", "notes-intro", "title=Changed intro"},
	{"set", "notes-intro", "title=Changed intro"}, // changes nothing
	{"edit", "one", "--old", "old text", "--new", "new text"},
	{"rename", "two", "second"},
	{"move", "three", "--root"},
	{"order", "one", "second"},
	{"plan", "one", "--in", "cp"},
	{"link", "one", "relates", "second"},
	{"unlink", "one", "relates", "second"},
	{"link", "one", "relates", "second", "--json", "--select", "to"},
	{"tag", "one", "alpha"},
	{"tag", "--rename", "alpha", "beta"},
	{"untag", "one", "beta"},
	{"attach", "notes", "pic.png"},
	{"detach", "notes", "pic.png"},
	{"merge", "three", "--into", "one"},
	{"rm", "notes-more"},
	{"rm", "notes", "--force"},
}

func TestADryRunWritesNothingAndPrintsWhatTheRealRunPrints(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	for _, args := range dryCommands {
		before := p.disk()
		dry := p.pmo(append(slices.Clone(args), "--dry-run")...)
		if dry.code != 0 {
			t.Fatalf("%v --dry-run: exit %d: %s", args, dry.code, dry.err)
		}
		if after := p.disk(); !maps.Equal(before, after) {
			t.Fatalf("%v --dry-run changed %v", args, p.changedSince(before))
		}
		named := dryLine(t, dry)
		actual := p.pmoOK(args...)
		if dry.out != actual {
			t.Errorf("%v: the dry run printed %q, the real run %q", args, dry.out, actual)
		}
		if changed := p.changedSince(before); !slices.Equal(named, changed) {
			t.Errorf("%v: the dry run named %v, the real run changed %v", args, named, changed)
		}
	}
}

func TestADryRunNamesTheDocsThatTheRealRunChanges(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	r := p.pmo("set", "notes-intro", "title=Changed intro", "--dry-run")
	if got, want := dryLine(t, r), []string{"docs/app/NOTES.md", "project.pmo"}; !slices.Equal(got, want) {
		t.Errorf("a doc that changes: %v, want %v", got, want)
	}
	r = p.pmo("rm", "notes", "--force", "--dry-run")
	if got, want := dryLine(t, r), []string{".gitattributes", "docs/app/NOTES.md", "project.pmo"}; !slices.Equal(got, want) {
		t.Errorf("a doc that goes: %v, want %v", got, want)
	}
	if p.pmoOK("set", "notes-intro", "title=Changed intro") == "" {
		t.Fatal("set printed nothing")
	}
	r = p.pmo("set", "notes-intro", "title=Changed intro", "--dry-run", "--quiet")
	if !strings.HasSuffix(r.err, "pmo: dry run: nothing written; no file would change\n") {
		t.Errorf("--quiet hides the line, or a change that changes nothing names a file:\n%s", r.err)
	}
}

func TestARefusalUnderDryRunIsTheRealRefusal(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	for _, c := range [][]string{
		{"link", "one", "delivers", "second"},
		{"link", "one", "delivers", "second", "--json"},
		{"link", "one", "relates", "no-such-item", "--json"},
		{"rename", "one", "two"},
		{"add", "feature", "Dup", "--id", "two"},
	} {
		before := p.disk()
		dry := p.pmo(append(slices.Clone(c), "--dry-run")...)
		if !maps.Equal(before, p.disk()) {
			t.Fatalf("%v --dry-run wrote", c)
		}
		actual := p.pmo(c...)
		if actual.code == 0 {
			t.Fatalf("%v: the real run does not fail", c)
		}
		if dry != actual {
			t.Errorf("%v: the dry run gave %+v, the real run %+v", c, dry, actual)
		}
	}
}

func TestADryBatchOfSeveralLines(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	script := "add feature Four --in app\nset notes-intro \"title=Batch intro\"\nlink four relates one\nrename two second\n"
	for _, flags := range [][]string{{}, {"--json"}} {
		before := p.disk()
		dry := p.pmoIn(script, append([]string{"batch", "--dry-run"}, flags...)...)
		if dry.code != 0 || !maps.Equal(before, p.disk()) {
			t.Fatalf("batch --dry-run %v: exit %d %q, changed %v", flags, dry.code, dry.err, p.changedSince(before))
		}
		if got, want := dryLine(t, dry), []string{"docs/app/NOTES.md", "project.pmo"}; !slices.Equal(got, want) {
			t.Errorf("batch %v named %v, want %v", flags, got, want)
		}
		actual := p.pmoIn(script, append([]string{"batch"}, flags...)...)
		if actual.code != 0 || dry.out != actual.out {
			t.Errorf("batch %v: the dry run printed %q, the real run %q (exit %d)", flags, dry.out, actual.out, actual.code)
		}
		if changed := p.changedSince(before); !slices.Equal(changed, []string{"docs/app/NOTES.md", "project.pmo"}) {
			t.Errorf("batch %v: the real run changed %v", flags, changed)
		}
		// the same lines again fail on the second line, and fail alike
		script = "add feature Five --in app\nlink five delivers one\nadd feature Six\n"
		before = p.disk()
		dry = p.pmoIn(script, append([]string{"batch", "--dry-run"}, flags...)...)
		actual = p.pmoIn(script, append([]string{"batch"}, flags...)...)
		if actual.code != 1 || dry != actual || !maps.Equal(before, p.disk()) {
			t.Errorf("batch %v: the refused batch gave %+v dry and %+v actual", flags, dry, actual)
		}
		script = "add feature Seven --in app\nset notes-intro \"title=Another intro\"\n"
	}
	if r := p.pmoIn("add feature X --dry-run\n", "batch"); r.code != 2 || !strings.Contains(r.err, "unknown flag --dry-run") {
		t.Errorf("a line of a batch takes no --dry-run: exit %d %q", r.code, r.err)
	}
}

func TestADryImportAndReplace(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	p.write("DESIGN.md", sampleDoc)
	before := p.disk()
	dry := p.pmo("import", "DESIGN.md", "--dry-run")
	if dry.code != 0 || !maps.Equal(before, p.disk()) {
		t.Fatalf("import --dry-run: exit %d %q, changed %v", dry.code, dry.err, p.changedSince(before))
	}
	named := dryLine(t, dry)
	actual := p.pmoOK("import", "DESIGN.md")
	if dry.out != actual || !slices.Equal(named, p.changedSince(before)) {
		t.Errorf("import: dry %q naming %v, actual %q changing %v", dry.out, named, actual, p.changedSince(before))
	}
	if r := p.pmo("import", "DESIGN.md", "--dry-run"); r.code != 1 || !strings.Contains(r.err, "already a generated doc") {
		t.Errorf("a refused import: exit %d %q", r.code, r.err)
	}

	other := newProject(t)
	other.pmoInOK("add feature Elsewhere\nadd feature Another\n", "batch")
	p.write("other.pmo", other.storeText())
	before = p.disk()
	dry = p.pmo("replace", "other.pmo", "--dry-run", "--json")
	if dry.code != 0 || !maps.Equal(before, p.disk()) {
		t.Fatalf("replace --dry-run: exit %d %q, changed %v", dry.code, dry.err, p.changedSince(before))
	}
	named = dryLine(t, dry)
	actual = p.pmoOK("replace", "other.pmo", "--json")
	if dry.out != actual || !slices.Equal(named, p.changedSince(before)) {
		t.Errorf("replace: dry %q naming %v, actual %q changing %v", dry.out, named, actual, p.changedSince(before))
	}
}

func TestADryRunLeavesThePageAndTheStoreOfAnotherFolderAlone(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	p.pmoOK("dashboard")
	before := p.disk()
	r := p.pmo("add", "feature", "Fresh", "--dry-run")
	if r.code != 0 || !maps.Equal(before, p.disk()) {
		t.Fatalf("the page or something else was written: %v", p.changedSince(before))
	}
	if !strings.Contains(r.out, "fresh") {
		t.Errorf("printed %q", r.out)
	}
}

func TestOnlyACommandThatChangesTheStoreTakesDryRun(t *testing.T) {
	t.Parallel()
	p := dryProject(t)
	for _, name := range []string{"list", "show", "render", "check", "upgrade", "init", "dashboard"} {
		if r := p.pmo(name, "--dry-run"); r.code != 2 || !strings.Contains(r.err, "unknown flag --dry-run") {
			t.Errorf("%s --dry-run: exit %d %q", name, r.code, r.err)
		}
	}
}
