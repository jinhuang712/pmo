package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDocsUnmanaged lists the Markdown files that pmo does not write: not a doc that pmo writes, not a file that
// .gitignore leaves out, and a file in a nested folder by its path from the folder of the store.
func TestDocsUnmanaged(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("doc", "Notes", "--path", "NOTES.md")
	for _, dir := range []string{"guide/deep", "vendor/lib"} {
		if err := os.MkdirAll(filepath.Join(p.dir, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	p.write(".gitignore", "vendor/\n")
	p.write("CHANGELOG.md", "# Changes\n")
	p.write("guide/deep/Intro.MD", "# Intro\n")
	p.write("vendor/lib/README.md", "# A vendored package\n")
	p.write("guide/notes.txt", "not Markdown\n")
	p.git("add", "CHANGELOG.md")
	p.git("commit", "-q", "-m", "a tracked file")

	r := p.pmo("docs", "--unmanaged")
	if r.code != 0 || r.out != "CHANGELOG.md\nguide/deep/Intro.MD\n" {
		t.Errorf("docs --unmanaged: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.err, "pmo import <file>") {
		t.Errorf("no hint of import: %q", r.err)
	}
	if got := p.pmoOK("docs", "--unmanaged", "--json"); got != `[{"file":"CHANGELOG.md"},{"file":"guide/deep/Intro.MD"}]`+"\n" {
		t.Errorf("json: %s", got)
	}
	// a file brought in is managed from then on
	p.pmoOK("import", "CHANGELOG.md")
	if got := p.pmoOK("docs", "--unmanaged"); got != "guide/deep/Intro.MD\n" {
		t.Errorf("after import: %q", got)
	}
	// a file that git tracks and that is gone from disk is no file on disk
	if err := os.Remove(filepath.Join(p.dir, "guide/deep/Intro.MD")); err != nil {
		t.Fatal(err)
	}
	if r := p.pmo("docs", "--unmanaged"); r.code != 0 || r.out != "" || strings.Contains(r.err, "import") {
		t.Errorf("none left: exit %d out %q err %q", r.code, r.out, r.err)
	}
	if r := p.pmo("docs", "--unmanaged", "--no-dir"); r.code != 2 {
		t.Errorf("two flags at once: exit %d", r.code)
	}
}

// TestDocsUnmanagedOutsideGit refuses, since git says what .gitignore leaves out.
func TestDocsUnmanagedOutsideGit(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	dir := t.TempDir()
	if r := run(dir, "", pmoBin, "init"); r.code != 0 {
		t.Fatalf("init: %s", r.err)
	}
	if r := run(dir, "", pmoBin, "docs", "--unmanaged"); r.code != 1 || !strings.Contains(r.err, "not in a git repository") {
		t.Errorf("outside git: exit %d err %q", r.code, r.err)
	}
}
