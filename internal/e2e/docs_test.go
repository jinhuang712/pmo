package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWritesRenderTheDocs(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.writtenDocs()
	steps := []struct {
		what string
		args []string
	}{
		{"add", []string{"add", "feature", "Another", "--in", fx.f2}},
		{"set title", []string{"set", fx.f11, "title=Pushing back"}},
		{"set status", []string{"set", fx.f1, "status=building", "priority=P0"}},
		{"move", []string{"move", fx.f2, "--first"}},
		{"link", []string{"link", fx.c1, "delivers", fx.f11}},
		{"link again", []string{"link", fx.f11, "blocks", fx.f1}},
		{"unlink", []string{"unlink", fx.f11, "blocks", fx.f1}},
		{"rm", []string{"rm", fx.c2}},
	}
	for _, s := range steps {
		before := fx.pmoOK(s.args...)
		if strings.Count(before, "\n") != 1 {
			t.Errorf("%s: stdout must stay one line, got %q", s.what, before)
		}
		if r := fx.pmo("render", "--check"); r.code != 0 || r.out != "" {
			t.Fatalf("%s: render --check exit %d %q without a render", s.what, r.code, r.out)
		}
	}
	if !strings.Contains(fx.read("NOTES.md"), "Pushing back") {
		t.Error("the rename is not in the doc")
	}
	// a write leaves a doc alone when its bytes would not change
	info := func(name string) int64 {
		st, err := os.Stat(filepath.Join(fx.dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return st.ModTime().UnixNano()
	}
	plain := info("PLAIN.md")
	fx.pmoOK("set", fx.f2, "summary=only a feature changes")
	if info("PLAIN.md") != plain {
		t.Error("PLAIN.md was rewritten although nothing in it changed")
	}
	// a missing doc comes back with the next write
	if err := os.Remove(filepath.Join(fx.dir, "PLAIN.md")); err != nil {
		t.Fatal(err)
	}
	fx.pmoOK("set", fx.f2, "summary=again")
	if r := fx.pmo("render", "--check"); r.code != 0 {
		t.Errorf("a write should bring a missing doc back: %q", r.out)
	}
}

func TestRefusedWriteLeavesTheDocsAlone(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	fx.writtenDocs()
	before := fx.read("NOTES.md")
	if r := fx.pmo("set", fx.f1, "status=bogus"); r.code != 1 {
		t.Fatalf("exit %d", r.code)
	}
	if fx.read("NOTES.md") != before {
		t.Error("a refused write changed a doc")
	}
}

func TestInitTwiceChangesNothing(t *testing.T) {
	skipIfPacked(t, "init creates its own project with the default format")
	t.Parallel()
	p := &project{t: t, dir: t.TempDir()}
	p.git("init", "-q")
	p.pmoOK("init")
	p.add("feature", "A feature")
	p.add("checkpoint", "A checkpoint")
	p.add("doc", "Notes", "--path", "NOTES.md")
	snapshot := func() string {
		return p.read(".gitattributes") + "|" + p.read(".gitignore") + "|" + p.git("config", "--local", "--list") + "|" + p.storeText()
	}
	first := snapshot()
	if out := p.pmoOK("init"); out != "" {
		t.Errorf("second init printed %q", out)
	}
	if snapshot() != first {
		t.Error("the second init changed something")
	}
	attrs := p.read(".gitattributes")
	for _, want := range []string{packedAttr + "\n", "# pmo: generated docs, do not edit this block\nNOTES.md merge=pmo-doc\n# pmo: end\n"} {
		if strings.Count(attrs, want) != 1 {
			t.Errorf(".gitattributes should hold %q once:\n%s", want, attrs)
		}
	}
	if strings.Count(p.read(".gitignore"), "project.pmo.lock") != 1 {
		t.Error(".gitignore should hold the lock file once")
	}
}

func TestInitDriversUseTheNameOnlyWhenPathFindsThisProgram(t *testing.T) {
	t.Parallel()
	// the binary is not on the PATH: full paths
	p := newProject(t)
	full := "'" + pmoBin + "'"
	if got := strings.TrimSpace(p.git("config", "--get", "merge.pmo.driver")); got != full+" merge-file %O %A %B" {
		t.Errorf("without PATH: %q", got)
	}
	if got := strings.TrimSpace(p.git("config", "--get", "merge.pmo-doc.driver")); got != full+" merge-doc %O %A %B %P" {
		t.Errorf("without PATH: %q", got)
	}

	// the binary directory is on the PATH, behind a symlink: the bare word
	bin := t.TempDir()
	if err := os.Symlink(pmoBin, filepath.Join(bin, "pmo")); err != nil {
		t.Fatal(err)
	}
	path := "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
	q := &project{t: t, dir: t.TempDir()}
	q.git("init", "-q")
	if r := runEnv(q.dir, []string{path}, filepath.Join(bin, "pmo"), "init"); r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	if got := strings.TrimSpace(q.git("config", "--get", "merge.pmo.driver")); got != "pmo merge-file %O %A %B" {
		t.Errorf("with PATH: %q", got)
	}
	if got := strings.TrimSpace(q.git("config", "--get", "merge.pmo-doc.driver")); got != "pmo merge-doc %O %A %B %P" {
		t.Errorf("with PATH: %q", got)
	}

	// a different program called pmo earlier on the PATH is not this one
	other := t.TempDir()
	standIn, err := exec.LookPath("true") // any other program, under the name pmo
	if err != nil {
		t.Skip("no true program")
	}
	if err := os.Symlink(standIn, filepath.Join(other, "pmo")); err != nil {
		t.Fatal(err)
	}
	r := &project{t: t, dir: t.TempDir()}
	r.git("init", "-q")
	if res := runEnv(r.dir, []string{"PATH=" + other + string(os.PathListSeparator) + os.Getenv("PATH")}, pmoBin, "init"); res.code != 0 {
		t.Fatalf("init: %d %s", res.code, res.err)
	}
	if got := strings.TrimSpace(r.git("config", "--get", "merge.pmo.driver")); got != full+" merge-file %O %A %B" {
		t.Errorf("another pmo on the PATH: %q", got)
	}
}

func TestInitRepairsADriverThatPointsNowhere(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, key := range []string{"merge.pmo.driver", "merge.pmo-doc.driver"} {
		p.git("config", key, "'/no/such/dir/pmo' merge-file %O %A %B")
	}
	out := p.pmoOK("init")
	if !strings.Contains(out, "set merge.pmo.driver") || !strings.Contains(out, "set merge.pmo-doc.driver") {
		t.Errorf("init should say it repaired both:\n%s", out)
	}
	if got := p.git("config", "--get", "merge.pmo-doc.driver"); !strings.Contains(got, pmoBin) || !strings.Contains(got, "merge-doc %O %A %B %P") {
		t.Errorf("driver after repair: %q", got)
	}
	if strings.Count(p.read(".gitattributes"), storeAttr()) != 1 {
		t.Error("repair must not duplicate .gitattributes lines")
	}
	if again := p.pmoOK("init"); again != "" {
		t.Errorf("a repaired init is quiet the next time: %q", again)
	}
}

func TestReferencesInsideCodeAreNotReferences(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	body := "Real reference: [[" + fx.f2 + "]].\n\n" +
		"```\n[[zzzzz]]\n```\n\n" +
		"~~~md\nlist [[yyyyy]] here\n~~~\n\n" +
		"Inline `[[zzzzz]]` and ``[[xxxxx]]`` spans.\n"
	if r := fx.pmoIn(body, "set", fx.f1, "--body", "-"); r.code != 0 {
		t.Fatalf("a reference in code must not be checked: exit %d %s", r.code, r.err)
	}
	if got := fx.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
	// the same text in a doc that is written
	fx.pmoInOK(body, "add", "doc", "Notes", "--id", "notes", "--path", "NOTES.md", "--body", "-")
	doc := fx.read("NOTES.md")
	for _, want := range []string{"```\n[[zzzzz]]\n```", "list [[yyyyy]] here", "`[[zzzzz]]`", "``[[xxxxx]]``", "Real reference: *Keeping the context*."} {
		if !strings.Contains(doc, want) {
			t.Errorf("NOTES.md lacks %q:\n%s", want, doc)
		}
	}
	// not a back-reference: nothing refers to zzzzz, and rm of the real target is refused for the real one only
	if r := fx.pmo("show", fx.f2); !strings.Contains(r.out, "referred by:\n  "+fx.f1) {
		t.Errorf("the real reference should count:\n%s", r.out)
	}
	// a reference outside code is still checked
	if r := fx.pmoIn("outside [[zzzzz]]", "set", fx.f1, "--body", "-"); r.code != 1 {
		t.Errorf("a real unknown reference must be refused: exit %d", r.code)
	}
}

func TestMergeDocAlwaysExitsZero(t *testing.T) {
	t.Parallel()
	skipIfPacked(t, "merges Markdown files without a project store")
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	base := write("base", "a\nb\nc\nd\ne\n")
	ours := write("ours", "A\nb\nc\nd\ne\n")
	theirs := write("theirs", "a\nb\nc\nd\nE\n")
	if r := run(dir, "", pmoBin, "merge-doc", base, ours, theirs, "FEATURES.md"); r.code != 0 || r.err != "" {
		t.Fatalf("clean: exit %d %q", r.code, r.err)
	}
	if got, _ := os.ReadFile(filepath.Clean(ours)); string(got) != "A\nb\nc\nd\nE\n" {
		t.Errorf("clean merge wrote %q", got)
	}
	// both sides changed the same line: ours stays, one line on stderr, exit 0
	write("ours", "X\nb\nc\nd\ne\n")
	write("theirs", "Y\nb\nc\nd\ne\n")
	r := run(dir, "", pmoBin, "merge-doc", base, ours, theirs, "ROADMAP.md")
	if r.code != 0 || strings.Count(r.err, "\n") != 1 || !strings.Contains(r.err, "ROADMAP.md is out of date") || !strings.Contains(r.err, "pmo render") {
		t.Errorf("conflict: exit %d %q", r.code, r.err)
	}
	if got, _ := os.ReadFile(filepath.Clean(ours)); string(got) != "X\nb\nc\nd\ne\n" {
		t.Errorf("ours must stay unchanged, got %q", got)
	}
	// an empty or missing base is no failure
	for _, b := range []string{write("empty", ""), filepath.Join(dir, "missing")} {
		write("ours", "same\n")
		write("theirs", "same\n")
		if r := run(dir, "", pmoBin, "merge-doc", b, ours, theirs, "FEATURES.md"); r.code != 0 {
			t.Errorf("base %s: exit %d %q", b, r.code, r.err)
		}
		write("ours", "one\n")
		write("theirs", "two\n")
		if r := run(dir, "", pmoBin, "merge-doc", b, ours, theirs, "FEATURES.md"); r.code != 0 || !strings.Contains(r.err, "out of date") {
			t.Errorf("base %s, both added: exit %d %q", b, r.code, r.err)
		}
	}
}
