package e2e

import (
	"maps"
	"strings"
	"testing"
)

func TestGeneratedFrontMatterGuard(t *testing.T) {
	t.Parallel()
	for _, variant := range []string{"long", "crlf"} {
		t.Run(variant, func(t *testing.T) {
			p := newProject(t)
			value := "guide"
			if variant == "long" {
				value = strings.Repeat("a", 70000)
			}
			p.write("guide.md", "---\ntitle: "+value+"\n---\n# Guide\n")
			p.pmoOK("import", "guide.md")
			generated := p.read("guide.md")
			if variant == "crlf" {
				generated = strings.ReplaceAll(generated, "\n", "\r\n")
			}
			p.write("guide.md", generated)
			if r := p.pmo("import", "guide.md"); r.code != 1 || !strings.Contains(r.err, "already a generated doc") {
				t.Errorf("duplicate import: %+v", r)
			}
			p.pmoOK("set", "guide", "title=Updated")
			if !strings.Contains(p.read("guide.md"), "# Updated") {
				t.Error("doc did not refresh")
			}
			p.write("guide.md", generated)
			p.pmoOK("set", "guide", "path=moved.md")
			if p.exists("guide.md") {
				t.Error("stale doc remains")
			}
			p.write("moved.md", "---\r\nx: y\r\n---\r\nmy notes\r\n"+generated)
			p.pmoOK("set", "guide", "path=again.md")
			if !p.exists("moved.md") {
				t.Error("removed hand-written notes")
			}
		})
	}
}

func TestImportRefusesNewerDocWriter(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("design", "Keep it calm", "--id", "calm")
	doc := p.read("DESIGNS.md")
	newer := docVersionLine.ReplaceAllString(doc, "\n<!-- pmo-doc: 99.0.0 -->\n")
	p.write("DESIGNS.md", newer)
	p.write("guide.md", "# Guide\n")
	attrs := p.read(".gitattributes")
	for _, args := range [][]string{{"import", "guide.md", "--dry-run"}, {"import", "guide.md"}} {
		r := p.pmo(args...)
		if r.code != 1 || !strings.Contains(r.err, "99.0.0") || !strings.Contains(r.err, "upgrade") {
			t.Errorf("%v: %+v", args, r)
		}
	}
	if p.read("guide.md") != "# Guide\n" || p.read("DESIGNS.md") != newer || p.read(".gitattributes") != attrs {
		t.Fatal("refusal changed files")
	}
	p.write("DESIGNS.md", doc)
	p.pmoOK("import", "guide.md")
	p.pmoOK("render", "--check")
}

func TestDocUsesExistingFolderSpelling(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("doc", "Manual", "--id", "manual", "path=site/docs/manual.md")
	if !p.exists("site/Docs") {
		p.pmoOK("set", "manual", "path=site/Docs/new.md")
		if !p.exists("site/Docs/new.md") {
			t.Error("missing doc in distinct folder")
		}
		return
	}
	r := p.pmo("set", "manual", "path=site/Docs/new.md")
	if r.code != 1 || !strings.Contains(r.err, "docs") || !p.exists("site/docs/manual.md") || p.exists("site/docs/new.md") {
		t.Fatalf("wrong folder spelling: %+v", r)
	}
	p.pmoOK("set", "manual", "path=site/docs/new.md")
	p.pmoOK("render", "--check")
}

func TestBatchRejectsConflictingNewFolderSpellings(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "doc", "About", "--path", "ABOUT.md")
	p.write("case-probe", "")
	foldsCase := p.exists("CASE-PROBE")
	before := p.disk()
	r := p.pmoIn(`
add doc Guide --path site/Docs/guides/guide.md
add doc Notes --path site/docs/notes/notes.md
`, "batch")
	if foldsCase {
		if r.code != 1 || !strings.Contains(r.err, "Docs") || !strings.Contains(r.err, "docs") {
			t.Errorf("expected a folder spelling refusal: %+v", r)
		}
		if p.exists("site") || !maps.Equal(before, p.disk()) {
			t.Errorf("the refused batch changed the project: %v", p.changedSince(before))
		}
		return
	}
	if r.code != 0 || !p.exists("site/Docs/guides/guide.md") || !p.exists("site/docs/notes/notes.md") {
		t.Fatalf("the distinct folders were not written: %+v", r)
	}
	p.pmoOK("render", "--check")
}

func TestBatchUnicodeDocPaths(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.add("doc", "About", "--id", "about", "path=ABOUT.md")
	p.write("case-probe", "")
	before := p.disk()

	refuse := func(first, second, why string) {
		t.Helper()
		lines := "add doc Guide --path " + first + "\nadd doc Notes --path " + second + "\n"
		r := p.pmoIn(lines, "batch")
		if r.code == 0 || !strings.Contains(r.err, why) {
			t.Fatalf("%s and %s: %+v", first, second, r)
		}
		if changed := p.changedSince(before); len(changed) != 0 {
			t.Fatalf("refused batch changed %v", changed)
		}
	}
	// File paths must be portable. Parent spellings depend on the volume.
	refuse("σ.md", "ς.md", "is held by")
	refuse("σ.md", "ς.md/child.md", "to be a folder")
	if p.exists("CASE-PROBE") {
		refuse("site/σ/guide.md", "site/ς/notes.md", "folder spelling")
	}

	// These names lowercase to the same string, but are distinct under EqualFold.
	p.pmoInOK("add doc Guide --path site/İ/manual.md\nadd doc Notes --path site/i/manual.md\n", "batch")
	p.pmoOK("render", "--check")
}
