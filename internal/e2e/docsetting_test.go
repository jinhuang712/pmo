package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func (p *project) exists(name string) bool {
	_, err := os.Stat(filepath.Join(p.dir, name))
	return err == nil
}

// The docs command lists every doc pmo knows, says whether it is written and why.
func TestDocsListsEveryDocAndWhyItIsWritten(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	p.pmoInOK("Notes.", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	want := "GOALS.md      not written  a doc of the plan\n" +
		"FEATURES.md   not written  a doc of the plan\n" +
		"ROADMAP.md    not written  a doc of the plan\n" +
		"RELEASES.md   not written  a doc of the plan\n" +
		"ISSUES.md     not written  a doc of the plan\n" +
		"DECISIONS.md  not written  a doc of the plan\n" +
		"DESIGNS.md    written      the method writes it\n" +
		"UIUX.md       written      the method writes it\n" +
		"STORIES.md    not written  a doc of the plan\n" +
		"NOTES.md      written      written as a doc  [notes]\n"
	if got := p.pmoOK("docs"); got != want {
		t.Errorf("docs:\n%s\nwant:\n%s", got, want)
	}
	if got := p.pmoOK("docs", "--json"); !strings.Contains(got, `{"file":"ROADMAP.md","written":false,"why":"plan"}`) ||
		!strings.Contains(got, `{"file":"NOTES.md","written":true,"why":"item","item":"notes"}`) {
		t.Errorf("docs --json: %s", got)
	}
}

func TestDocsInventoryTracksGeneratedPresetContent(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("upgrade")
	p.pmoOK("add", "module", "App", "--path", "app")
	p.pmoOK("docs", "--dir", "docs")

	wantLines(t, p.pmoOK("docs"), "docs/UIUX.md       not written  no items to write")
	p.wantDocInventory(inventoryDoc{File: "docs/UIUX.md", Why: "method", Written: false}, "docs/UIUX.md", "app/UIUX.md")

	p.pmoOK("add", "screen", "Home")
	p.wantDocInventory(inventoryDoc{File: "docs/UIUX.md", Why: "method", Written: true}, "docs/UIUX.md")
	p.pmoOK("add", "screen", "Settings", "--in", "app")
	p.pmoOK("rm", "home")
	p.wantDocInventory(inventoryDoc{File: "docs/UIUX.md", Why: "method", Written: true}, "app/UIUX.md")
	if p.exists("docs/UIUX.md") {
		t.Error("root UIUX.md remains after the last root screen was removed")
	}
	p.pmoOK("rm", "settings")
	p.wantDocInventory(inventoryDoc{File: "docs/UIUX.md", Why: "method", Written: false}, "docs/UIUX.md", "app/UIUX.md")

	wantLines(t, p.pmoOK("docs", "--write", "FEATURES.md"), "docs/FEATURES.md  not written  no items to write")
	p.wantDocInventory(inventoryDoc{File: "docs/FEATURES.md", Why: "asked", Written: false}, "docs/FEATURES.md", "app/FEATURES.md")
	p.pmoOK("add", "feature", "Search", "--in", "app")
	p.wantDocInventory(inventoryDoc{File: "docs/FEATURES.md", Why: "asked", Written: true}, "app/FEATURES.md")
	p.pmoOK("rm", "search")
	p.wantDocInventory(inventoryDoc{File: "docs/FEATURES.md", Why: "asked", Written: false}, "app/FEATURES.md")
	p.pmoOK("docs", "--no-write", "FEATURES.md")
	p.wantDocInventory(inventoryDoc{File: "docs/FEATURES.md", Why: "plan", Written: false}, "app/FEATURES.md")
}

type inventoryDoc struct {
	File    string `json:"file"`
	Written bool   `json:"written"`
	Why     string `json:"why"`
}

func (p *project) wantDocInventory(want inventoryDoc, paths ...string) {
	p.t.Helper()
	var infos []inventoryDoc
	if err := json.Unmarshal([]byte(p.pmoOK("docs", "--json")), &infos); err != nil {
		p.t.Fatal(err)
	}
	i := slices.IndexFunc(infos, func(d inventoryDoc) bool { return d.File == want.File })
	switch {
	case i < 0:
		p.t.Errorf("inventory is missing %s", want.File)
	case infos[i] != want:
		p.t.Errorf("inventory for %s: %+v, want %+v", want.File, infos[i], want)
	}
	for _, path := range paths {
		if got := p.exists(path); got != want.Written {
			p.t.Errorf("exists(%s) = %v, want %v", path, got, want.Written)
		}
	}
}

func TestADocOfThePlanIsWrittenWhileTheProjectAsksForIt(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	p.pmoOK("upgrade")
	p.pmoOK("link", "a-checkpoint", "delivers", "a-feature")
	p.pmoInOK("See [[a-checkpoint]] and [[app-checkpoint]].", "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	if got := p.read("NOTES.md"); !strings.Contains(got, "See *A checkpoint*") {
		t.Fatalf("NOTES.md links a doc that is not written:\n%s", got)
	}
	if got := p.pmoOK("docs", "--write", "ROADMAP.md"); got != "ROADMAP.md  written      the project asked for it\n" {
		t.Errorf("docs --write: %q", got)
	}
	if !strings.Contains(p.storeText(), "pmo 2\n\nwrite: ROADMAP.md\n\n== ") {
		t.Errorf("the setting is not in the store:\n%s", p.storeText())
	}
	for _, name := range []string{"ROADMAP.md", "docs/app/ROADMAP.md"} {
		if !p.exists(name) {
			t.Errorf("%s was not written", name)
		}
	}
	wantLines(t, p.read("ROADMAP.md"), "# Roadmap")
	if got := p.read(".gitattributes"); !strings.Contains(got, "ROADMAP.md merge=pmo-doc\n") || !strings.Contains(got, "docs/app/ROADMAP.md merge=pmo-doc\n") {
		t.Errorf(".gitattributes does not name the roadmap:\n%s", got)
	}
	notes := p.read("NOTES.md")
	if !strings.Contains(notes, "See [A checkpoint](ROADMAP.md#") || !strings.Contains(notes, "[App checkpoint](docs/app/ROADMAP.md#") {
		t.Errorf("NOTES.md does not link the roadmap:\n%s", notes)
	}
	if p.exists("FEATURES.md") {
		t.Error("a doc of the plan that nobody asked for was written")
	}
	p.pmoOK("render", "--check")
	followsTheStore(t, p)
	stopsBeingWritten(t, p)
}

// followsTheStore holds that a doc of the plan that is written follows the store, and that render --check sees one
// that does not.
func followsTheStore(t *testing.T, p *project) {
	t.Helper()
	p.pmoOK("add", "checkpoint", "Later", "--id", "later")
	wantLines(t, p.read("ROADMAP.md"), "## 2 Later")
	p.write("ROADMAP.md", strings.Replace(p.read("ROADMAP.md"), "Later", "Sooner", 1))
	if r := p.pmo("render", "--check"); r.code != 4 || !strings.Contains(r.out, "ROADMAP.md  out-of-date") {
		t.Errorf("render --check: %+v", r)
	}
	p.pmoOK("render")
	// asking again changes nothing
	before := p.storeText()
	p.pmoOK("docs", "--write", "ROADMAP.md")
	if p.storeText() != before {
		t.Error("asking twice changed the store")
	}
}

// stopsBeingWritten holds that a doc of the plan that the project no longer asks for is removed, with everything
// that named it.
func stopsBeingWritten(t *testing.T, p *project) {
	t.Helper()
	r := p.pmo("docs", "--no-write", "ROADMAP.md")
	if r.code != 0 || r.out != "ROADMAP.md  not written  a doc of the plan\n" || !strings.Contains(r.err, "pmo: removed ROADMAP.md") {
		t.Errorf("docs --no-write: %+v", r)
	}
	for _, name := range []string{"ROADMAP.md", "docs/app/ROADMAP.md"} {
		if p.exists(name) {
			t.Errorf("%s is still there", name)
		}
	}
	if strings.Contains(p.read(".gitattributes"), "ROADMAP") || strings.Contains(p.storeText(), "write:") {
		t.Errorf("the roadmap is still named:\n%s\n%s", p.read(".gitattributes"), p.storeText())
	}
	if got := p.read("NOTES.md"); !strings.Contains(got, "See *A checkpoint*") {
		t.Errorf("NOTES.md still links the roadmap:\n%s", got)
	}
	p.pmoOK("render", "--check")
}

func TestOnlyADocOfThePlanCanBeAskedFor(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	p.pmoOK("upgrade")
	before := p.storeText()
	for _, name := range []string{"DESIGNS.md", "NOTES.md", "docs/app/ROADMAP.md"} {
		if r := p.pmo("docs", "--write", name); r.code != 2 || !strings.Contains(r.err, name+" is not a doc of the plan") {
			t.Errorf("docs --write %s: %+v", name, r)
		}
	}
	if r := p.pmo("docs", "--write", "ROADMAP.md", "--no-write", "FEATURES.md"); r.code != 2 {
		t.Errorf("both flags: %+v", r)
	}
	if p.storeText() != before {
		t.Error("a refused request changed the store")
	}
}

func TestAStoreOfVersion1HasNoSettings(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	p.textOnly("it is about a store of version 1, and a packed store is of version 2")
	before := p.storeText()
	r := p.pmo("docs", "--write", "ROADMAP.md")
	if r.code != 1 || !strings.Contains(r.err, "`pmo upgrade`") {
		t.Errorf("docs --write on version 1: %+v", r)
	}
	if p.storeText() != before || p.exists("ROADMAP.md") {
		t.Error("a refused request changed something")
	}
}

// A file that pmo did not write is never written over, also when the project asks for a doc of its name.
func TestAskingForADocDoesNotWriteOverAHandWrittenFile(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	p.pmoOK("upgrade")
	p.write("ROADMAP.md", "my own roadmap\n")
	if r := p.pmo("docs", "--write", "ROADMAP.md"); r.code != 1 || !strings.Contains(r.err, "ROADMAP.md is a file that pmo did not write") {
		t.Errorf("docs --write over a hand-written file: %+v", r)
	}
	if p.read("ROADMAP.md") != "my own roadmap\n" || strings.Contains(p.storeText(), "write:") {
		t.Error("the refused request changed something")
	}
}

// TestASettingThatAsksForNoDocIsAProblem covers a write that names no doc of the plan: a text that is put back with
// it is refused, a store that holds it fails the check, other work goes on, and --no-write takes it out.
func TestASettingThatAsksForNoDocIsAProblem(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	p.pmoOK("upgrade")
	p.pmoOK("docs", "--write", "ROADMAP.md")
	head, rest, _ := strings.Cut(p.storeText(), "\n")
	bad := head + "\n\nwrite: NOPE.md\n" + rest
	const says = "write: NOPE.md names no doc of the plan"
	p.write("bad.txt", bad)
	if r := p.pmo("replace", "bad.txt"); r.code != 1 || !strings.Contains(r.err, says) {
		t.Errorf("replace with the setting: %+v", r)
	}
	p.write("project.pmo", bad) // a merge can bring it in, so the store holds it here
	if r := p.pmo("check"); r.code != 4 || !strings.Contains(r.out, ".settings  bad-setting  "+says) {
		t.Errorf("check: %+v", r)
	}
	p.add("feature", "Bee")
	if got := p.pmoOK("docs", "--no-write", "NOPE.md"); got != "NOPE.md  not written  no doc of the plan\n" {
		t.Errorf("docs --no-write NOPE.md printed %q", got)
	}
	if r := p.pmo("check"); r.code != 0 {
		t.Errorf("check after the setting left: %+v", r)
	}
	if got := p.pmoOK("docs"); !strings.Contains(got, "ROADMAP.md") || !strings.Contains(got, "the project asked for it") {
		t.Errorf("the other setting did not stay:\n%s", got)
	}
	if r := p.pmo("docs", "--no-write", "NOPE.md"); r.code != 2 || !strings.Contains(r.err, "NOPE.md is not a doc of the plan") {
		t.Errorf("docs --no-write of a name the settings do not hold: %+v", r)
	}
	// A stray write setting containing a comma can still be removed verbatim.
	commaStore := head + "\n\nwrite: notes,old.md\n" + rest
	p.write("project.pmo", commaStore)
	if got := p.pmoOK("docs", "--no-write", "notes,old.md"); got != "notes,old.md  not written  no doc of the plan\n" {
		t.Errorf("docs --no-write literal comma stray setting: %q", got)
	}
}

func TestMethodDocsOutputDir(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	if !packedRun() {
		if r := p.pmo("docs", "--dir", "docs"); r.code != 1 || !strings.Contains(r.err, "`pmo upgrade`") {
			t.Errorf("v1 docs --dir: %+v", r)
		}
		p.pmoOK("upgrade")
	}
	p.add("design", "App rule", "--id", "app-rule", "--in", "app")
	p.pmoInOK("See [[a-rule]].", "add", "doc", "Guide", "--id", "guide", "--path", "GUIDE.md", "--body", "-")
	out := p.pmoOK("docs", "--dir", "docs")
	if !strings.Contains(out, "docs/DESIGNS.md") || p.exists("DESIGNS.md") || !p.exists("docs/DESIGNS.md") {
		t.Fatalf("docs --dir docs failed: exists(DESIGNS.md)=%v exists(docs/DESIGNS.md)=%v\n%s", p.exists("DESIGNS.md"), p.exists("docs/DESIGNS.md"), out)
	}
	if !strings.Contains(p.read("GUIDE.md"), "[A rule](docs/DESIGNS.md#a-rule)") {
		t.Errorf("GUIDE.md link not updated:\n%s", p.read("GUIDE.md"))
	}
	if !strings.Contains(p.read(".gitattributes"), "docs/DESIGNS.md merge=pmo-doc\n") || strings.Contains(p.read(".gitattributes"), "\nDESIGNS.md merge=pmo-doc\n") {
		t.Errorf(".gitattributes not updated:\n%s", p.read(".gitattributes"))
	}
	// module docs keep their own path even when root docs use docs-dir
	if !p.exists("docs/app/DESIGNS.md") || p.exists("docs/docs/app/DESIGNS.md") {
		t.Errorf("module doc paths unexpected: %v", p.docFiles())
	}
	// adding a doc at the new docs-dir path is refused
	if r := p.pmo("add", "doc", "Clash", "--path", "docs/DESIGNS.md"); r.code == 0 {
		t.Error("expected path collision with docs/DESIGNS.md")
	}
	// --no-dir moves docs back to the repo root and removes stale docs/DESIGNS.md
	p.pmoOK("docs", "--no-dir")
	if !p.exists("DESIGNS.md") || p.exists("docs/DESIGNS.md") {
		t.Errorf("--no-dir did not restore root DESIGNS.md: %v", p.docFiles())
	}
	p.pmoOK("render", "--check")
	if got := p.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}

func TestDocsRepeatableWriteFlags(t *testing.T) {
	t.Parallel()
	p := planProject(t)
	if !packedRun() {
		p.pmoOK("upgrade")
	}
	out := p.pmoOK("docs", "--write", "GOALS.md", "--write", "FEATURES.md", "--write", "ROADMAP.md")
	wantLines(t, out,
		"GOALS.md     written      the project asked for it",
		"FEATURES.md  written      the project asked for it",
		"ROADMAP.md   written      the project asked for it",
	)
	for _, f := range []string{"GOALS.md", "FEATURES.md", "ROADMAP.md"} {
		if !p.exists(f) {
			t.Errorf("%s was not written", f)
		}
	}
	var arr []struct {
		File    string `json:"file"`
		Written bool   `json:"written"`
	}
	if err := json.Unmarshal([]byte(p.pmoOK("docs", "--write", "GOALS.md,ROADMAP.md", "--json")), &arr); err != nil || len(arr) != 2 || !arr[0].Written || !arr[1].Written {
		t.Errorf("comma-separated --write --json: err=%v %+v", err, arr)
	}
	before := p.storeText()
	if r := p.pmo("docs", "--write", "RELEASES.md", "--write", "NOPE.md"); r.code != 2 || p.storeText() != before || p.exists("RELEASES.md") {
		t.Errorf("invalid repeatable --write must fail atomically: %+v", r)
	}
	unw := p.pmo("docs", "--no-write", "GOALS.md", "--no-write", "FEATURES.md", "--no-write", "ROADMAP.md")
	if unw.code != 0 || !strings.Contains(unw.err, "removed GOALS.md") || !strings.Contains(unw.err, "removed FEATURES.md") || !strings.Contains(unw.err, "removed ROADMAP.md") {
		t.Errorf("repeatable --no-write: %+v", unw)
	}
	for _, f := range []string{"GOALS.md", "FEATURES.md", "ROADMAP.md"} {
		if p.exists(f) {
			t.Errorf("%s was not removed", f)
		}
	}
	p.pmoOK("render", "--check")
}
