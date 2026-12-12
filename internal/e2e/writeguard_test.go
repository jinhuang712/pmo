package e2e

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The store arrives with a clone, and so do the links beside it. A path in it must never make pmo write, remove or read
// a file outside the folder of the store, or write where git keeps its own files, however the path is made.

// outsideDir makes a folder that is no part of the project, and the file in it that must stay as it is.
func outsideDir(t *testing.T) (dir, canary string) {
	t.Helper()
	dir = t.TempDir()
	canary = filepath.Join(dir, "canary.txt")
	if err := os.WriteFile(canary, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, canary
}

func (p *project) link(target, name string) {
	p.t.Helper()
	if err := os.Symlink(target, filepath.Join(p.dir, name)); err != nil {
		p.t.Skipf("no symbolic links here: %v", err)
	}
}

// wantNothingOutside checks that the folder holds only what the test put there.
func wantNothingOutside(t *testing.T, dir string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, e.Name())
	}
	if strings.Join(got, ",") != strings.Join(names, ",") {
		t.Errorf("the folder outside the project holds %v, want %v", got, names)
	}
}

// A doc whose folder is a link that leads out of the project is written nowhere, by render and by a change, and a
// change that makes such a path is refused before the store changes.
func TestADocPathThroughALinkOutOfTheRepositoryIsNeverWritten(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	out, canary := outsideDir(t)
	p.pmoOK("add", "doc", "Notes", "--id", "notes", "--path", "docs/NOTES.md")
	if err := os.RemoveAll(filepath.Join(p.dir, "docs")); err != nil {
		t.Fatal(err)
	}
	p.link(out, "docs")

	r := p.pmo("render")
	if r.code != 1 || !strings.Contains(r.err, "refused: path docs/NOTES.md leaves the repository through the link docs") {
		t.Errorf("render: %+v", r)
	}
	if r := p.pmo("render", "--check"); r.code == 0 || strings.Contains(r.out, "current") {
		t.Errorf("render --check: %+v", r)
	}
	before := p.read("project.pmo")
	if r := p.pmo("add", "doc", "Other", "--id", "other", "--path", "docs/OTHER.md"); r.code != 1 || !strings.Contains(r.err, "leaves the repository") {
		t.Errorf("add through the link: %+v", r)
	}
	if p.read("project.pmo") != before {
		t.Error("the store changed after a refused change")
	}
	r = p.pmo("check")
	if r.code != 0 || !strings.Contains(r.err, "path leaves the folder of the store through a link") || !strings.Contains(r.err, "notes") {
		t.Errorf("check does not name the path: %+v", r)
	}
	wantNothingOutside(t, out, "canary.txt")
	if got, _ := os.ReadFile(filepath.Clean(canary)); string(got) != "mine" {
		t.Errorf("the file outside changed: %q", got)
	}
}

// A generated doc that lies behind a link out of the project is not removed when its item goes.
func TestAStaleDocBehindALinkOutOfTheRepositoryIsNotRemoved(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	out, _ := outsideDir(t)
	p.pmoOK("add", "doc", "Notes", "--id", "notes", "--path", "docs/NOTES.md")
	generated := p.read("docs/NOTES.md")
	if err := os.RemoveAll(filepath.Join(p.dir, "docs")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "NOTES.md"), []byte(generated), 0o600); err != nil {
		t.Fatal(err)
	}
	p.link(out, "docs")
	p.pmoOK("rm", "notes")
	wantNothingOutside(t, out, "NOTES.md", "canary.txt")
}

// A path in .git is refused as a problem of the store and never written, since a file in .git/hooks runs as a program.
func TestADocPathInDotGitIsRefusedAndNeverWritten(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	if r := p.pmo("add", "doc", "Hook", "--id", "hook", "--path", ".git/hooks/pre-push"); r.code != 1 || !strings.Contains(r.err, "is inside .git") {
		t.Errorf("add: %+v", r)
	}
	// A store written by hand, as a clone may bring it, holds the path all the same.
	p.pmoOK("add", "doc", "Hook", "--id", "hook", "--path", "hook.md")
	text := strings.Replace(p.pmoOK("text"), "path: hook.md", "path: .git/hooks/pre-push", 1)
	if !strings.Contains(text, ".git/hooks/pre-push") {
		t.Fatalf("the store has no path to change:\n%s", text)
	}
	p.write("project.pmo", text)
	r := p.pmo("render")
	if r.code != 1 || !strings.Contains(r.err, "refused") || !strings.Contains(r.err, "is inside .git") {
		t.Errorf("render: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(p.dir, ".git", "hooks", "pre-push")); err == nil {
		t.Error("a file was written in .git/hooks")
	}
	if r := p.pmo("check"); r.code != 4 || !strings.Contains(r.out, "path-reserved") {
		t.Errorf("check: %+v", r)
	}
}

// A path that is the store or its lock is reserved too, and so is a doc item at a path of the store.
func TestADocPathThatIsTheStoreIsRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, path := range []string{"project.pmo", "sub/project.pmo.lock"} {
		if r := p.pmo("add", "doc", "Store", "--path", path); r.code != 1 || !strings.Contains(r.err, "is the store or its lock") {
			t.Errorf("%s: %+v", path, r)
		}
	}
}

// A file behind a link out of the project is not attached, and one that a store already holds is not read into the page.
func TestAnAttachmentBehindALinkOutOfTheRepositoryIsNeverReadIntoThePage(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	out, _ := outsideDir(t)
	picture := "\x89PNG\r\n\x1a\nOUTSIDE-BYTES"
	if err := os.WriteFile(filepath.Join(out, "secret.png"), []byte(picture), 0o600); err != nil {
		t.Fatal(err)
	}
	p.pmoOK("add", "design", "Rule", "--id", "rule")
	p.link(filepath.Join(out, "secret.png"), "leak.png")
	if r := p.pmo("attach", "rule", "leak.png"); r.code != 1 || !strings.Contains(r.err, "leaves the repository") {
		t.Errorf("attach: %+v", r)
	}
	p.pmoOK("add", "design", "Other", "--id", "other")
	p.write("shot.png", picture)
	p.pmoOK("attach", "other", "shot.png")
	page := filepath.Join(p.dir, "page.html")
	want := base64.StdEncoding.EncodeToString([]byte(picture))
	p.pmoOK("dashboard", "--out", page)
	if html, err := os.ReadFile(filepath.Clean(page)); err != nil || !strings.Contains(string(html), want) {
		t.Fatalf("the page does not carry a picture that lies in the project, so this test shows nothing: %v", err)
	}
	text := strings.Replace(p.pmoOK("text"), "file: shot.png", "file: leak.png", 1)
	p.write("project.pmo", text)
	p.pmoOK("dashboard", "--out", page)
	html, err := os.ReadFile(filepath.Clean(page))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), want) {
		t.Error("the page carries the bytes of a file outside the project")
	}
	if r := p.pmo("check"); !strings.Contains(r.err, "path leaves the folder of the store through a link") {
		t.Errorf("check does not name the attachment: %+v", r)
	}
}

// The prototype folder of the uiux setting is opened with a root that a link cannot leave.
func TestAPrototypeFolderBehindALinkOutOfTheRepositoryIsRefused(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("upgrade")
	out, _ := outsideDir(t)
	p.link(out, "protos")
	if r := p.pmo("uiux", "--prototype-dir", "protos"); r.code == 0 || !strings.Contains(r.err, "is not a directory under the folder of the store") {
		t.Errorf("uiux: %+v", r)
	}
	wantNothingOutside(t, out, "canary.txt")
}

// The page that is written by default is next to the store, and a link in its place that leads out is refused. A
// file that the caller names with --out is the caller's choice, and may lie anywhere.
func TestTheDashboardIsNeverWrittenThroughALinkButMayGoWhereTheCallerSays(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	out, canary := outsideDir(t)
	p.link(canary, "pmo.html")
	if r := p.pmo("dashboard"); r.code != 1 || !strings.Contains(r.err, "leaves the repository") {
		t.Errorf("dashboard: %+v", r)
	}
	if got, _ := os.ReadFile(filepath.Clean(canary)); string(got) != "mine" {
		t.Errorf("the file outside changed: %q", got)
	}
	named := filepath.Join(out, "board.html")
	p.pmoOK("dashboard", "--out", named)
	if _, err := os.Stat(named); err != nil {
		t.Errorf("--out outside the repository was refused: %v", err)
	}
}
