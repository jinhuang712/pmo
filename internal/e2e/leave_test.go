package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const leftAlone = "left alone   docs --unmanaged skips the files it matches"

// leaveProject is a repository of version 2 with Markdown files of every sort that a project leaves out of pmo.
func leaveProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	p.pmoOK("upgrade")
	for _, dir := range []string{"sub", "skills/ui/deep", "eval/tasks/one/files"} {
		if err := os.MkdirAll(filepath.Join(p.dir, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{
		"CLAUDE.md", "sub/CLAUDE.md", "skills/ui/SKILL.md", "skills/ui/deep/SKILL.md",
		"eval/tasks/one/files/a.md", "eval/tasks/b.md", "NOTES.md", "sub/NOTES.md",
	} {
		p.write(f, "# A file\n")
	}
	return p
}

// unmanaged runs docs --unmanaged and gives its lines as one string, and its stderr.
func (p *project) unmanaged() (out, err string) {
	p.t.Helper()
	r := p.pmo("docs", "--unmanaged")
	if r.code != 0 {
		p.t.Fatalf("docs --unmanaged: exit %d\n%s%s", r.code, r.out, r.err)
	}
	return strings.TrimSuffix(strings.ReplaceAll(r.out, "\n", " "), " "), r.err
}

func TestDocsLeaveAddsListsAndTakesOutPatterns(t *testing.T) {
	t.Parallel()
	p := leaveProject(t)
	if got := p.pmoOK("docs", "--leave", "CLAUDE.md"); got != "CLAUDE.md  "+leftAlone+"\n" {
		t.Errorf("--leave: %q", got)
	}
	got := p.pmoOK("docs", "--leave", "skills/*/SKILL.md,eval/tasks/**", "--leave", "/NOTES.md", "--json")
	want := `[{"file":"skills/*/SKILL.md","written":false,"why":"leave"},{"file":"eval/tasks/**","written":false,"why":"leave"},` +
		`{"file":"/NOTES.md","written":false,"why":"leave"}]` + "\n"
	if got != want {
		t.Errorf("--leave --json: %s", got)
	}
	p.pmoOK("docs", "--leave", "CLAUDE.md") // held already: no failure
	if !strings.Contains(p.storeText(), "pmo 2\n\nleave: /NOTES.md\n\nleave: CLAUDE.md\n\nleave: eval/tasks/**\n\nleave: skills/*/SKILL.md\n") {
		t.Errorf("the settings:\n%s", p.storeText())
	}
	wantLines(t, p.pmoOK("docs"), "/NOTES.md          "+leftAlone, "skills/*/SKILL.md  "+leftAlone)
	if got := p.pmoOK("docs", "--json"); !strings.HasSuffix(got, `{"file":"skills/*/SKILL.md","written":false,"why":"leave"}]`+"\n") {
		t.Errorf("docs --json: %s", got)
	}
	if got := p.pmoOK("docs", "--no-leave", "/NOTES.md"); got != "/NOTES.md  listed       docs --unmanaged lists the files it matches again\n" {
		t.Errorf("--no-leave: %q", got)
	}
	if got := p.pmoOK("docs", "--no-leave", "CLAUDE.md", "--json"); got != `{"file":"CLAUDE.md","written":false,"why":"no-leave"}`+"\n" {
		t.Errorf("--no-leave --json: %q", got)
	}
	if strings.Contains(p.storeText(), "leave: CLAUDE.md") || strings.Contains(p.pmoOK("docs"), "/NOTES.md") {
		t.Errorf("a pattern taken out is still held:\n%s", p.storeText())
	}
	r := p.pmo("docs", "--no-leave", "README.md")
	if r.code != 2 || !strings.Contains(r.err, "these are: eval/tasks/**, skills/*/SKILL.md") {
		t.Errorf("--no-leave of one not held: exit %d %q", r.code, r.err)
	}
	for _, bad := range []string{"!CLAUDE.md", "a/../b.md", `a\b.md`} {
		if r := p.pmo("docs", "--leave", bad); r.code != 2 || !strings.Contains(r.err, ".gitignore") {
			t.Errorf("--leave %q: exit %d %q", bad, r.code, r.err)
		}
	}
	if r := p.pmo("docs", "--leave", "a.md", "--unmanaged"); r.code != 2 {
		t.Errorf("two flags at once: exit %d", r.code)
	}
}

// Each form of a pattern leaves out what .gitignore would, and the count of the files left out is said on stderr.
func TestDocsLeaveEachPatternForm(t *testing.T) {
	t.Parallel()
	p := leaveProject(t)
	all := "CLAUDE.md NOTES.md eval/tasks/b.md eval/tasks/one/files/a.md skills/ui/SKILL.md skills/ui/deep/SKILL.md sub/CLAUDE.md sub/NOTES.md"
	if got, err := p.unmanaged(); got != all || strings.Contains(err, "left out") {
		t.Fatalf("no pattern: %q %q", got, err)
	}
	for _, c := range []struct{ pattern, left, note string }{
		{"CLAUDE.md", "NOTES.md eval/tasks/b.md eval/tasks/one/files/a.md skills/ui/SKILL.md skills/ui/deep/SKILL.md sub/NOTES.md", "2 files "},
		{"skills/*/SKILL.md", "CLAUDE.md NOTES.md eval/tasks/b.md eval/tasks/one/files/a.md skills/ui/deep/SKILL.md sub/CLAUDE.md sub/NOTES.md", "1 file "},
		{"eval/tasks/**", "CLAUDE.md NOTES.md skills/ui/SKILL.md skills/ui/deep/SKILL.md sub/CLAUDE.md sub/NOTES.md", "2 files "},
		{"/NOTES.md", "CLAUDE.md eval/tasks/b.md eval/tasks/one/files/a.md skills/ui/SKILL.md skills/ui/deep/SKILL.md sub/CLAUDE.md sub/NOTES.md", "1 file "},
	} {
		p.pmoOK("docs", "--leave", c.pattern)
		got, err := p.unmanaged()
		if got != c.left || !strings.Contains(err, "pmo: note: left out "+c.note+"that a pattern of docs --leave matches") {
			t.Errorf("%s: %q\n%s", c.pattern, got, err)
		}
		p.pmoOK("docs", "--no-leave", c.pattern)
	}
	if got, _ := p.unmanaged(); got != all {
		t.Errorf("every pattern taken out: %q", got)
	}
}

// When every file is left alone, the result is empty: nothing on stdout, [] in JSON, and no hint to import.
func TestDocsLeaveEverythingLeavesAnEmptyResult(t *testing.T) {
	t.Parallel()
	p := leaveProject(t)
	p.pmoOK("docs", "--leave", "*.md")
	r := p.pmo("docs", "--unmanaged")
	if r.code != 0 || r.out != "" || strings.Contains(r.err, "import") || !strings.Contains(r.err, "left out 8 files") {
		t.Errorf("empty: exit %d out %q err %q", r.code, r.out, r.err)
	}
	if r := p.pmo("docs", "--unmanaged", "--json"); r.code != 0 || r.out != "[]\n" || !strings.Contains(r.err, "left out 8 files") {
		t.Errorf("empty --json: exit %d out %q err %q", r.code, r.out, r.err)
	}
}

// A store of version 1 has no settings: --leave is refused as --write is, and --unmanaged lists every file. A packed
// store is of version 2 already.
func TestDocsLeaveOnAStoreOfVersion1(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("CLAUDE.md", "# Agents\n")
	if !packedRun() {
		r := p.pmo("docs", "--leave", "CLAUDE.md")
		if r.code != 1 || !strings.Contains(r.err, "pmo upgrade") || !strings.HasPrefix(p.storeText(), "pmo 1\n") {
			t.Errorf("version 1: exit %d %q", r.code, r.err)
		}
		if got, err := p.unmanaged(); got != "CLAUDE.md" || strings.Contains(err, "left out") {
			t.Errorf("version 1 --unmanaged: %q %q", got, err)
		}
		p.pmoOK("upgrade")
	}
	p.pmoOK("docs", "--leave", "CLAUDE.md")
	if got, _ := p.unmanaged(); got != "" {
		t.Errorf("version 2: %q", got)
	}
}

// A pattern never hides a doc that pmo writes, and render and check act as they did without it.
func TestDocsLeaveChangesNothingButTheList(t *testing.T) {
	t.Parallel()
	p := leaveProject(t)
	p.pmoInOK("Notes.", "add", "doc", "Notes", "--id", "notes", "--path", "DOC.md", "--body", "-")
	p.pmoOK("add", "checkpoint", "Start")
	p.pmoOK("docs", "--write", "ROADMAP.md")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "base")
	before := []result{p.pmo("check"), p.pmo("render", "--check"), p.pmo("render")}
	docs := p.pmoOK("docs")
	p.pmoOK("docs", "--leave", "*.md,**")
	after := []result{p.pmo("check"), p.pmo("render", "--check"), p.pmo("render")}
	for i := range before {
		if before[i] != after[i] {
			t.Errorf("a pattern changed a run:\nbefore %+v\nafter  %+v", before[i], after[i])
		}
	}
	got := p.pmoOK("docs")
	if !strings.HasPrefix(got, docs) || got[len(docs):] != "**            "+leftAlone+"\n*.md          "+leftAlone+"\n" {
		t.Errorf("docs:\n%s\nbefore:\n%s", got, docs)
	}
	wantLines(t, got, "DOC.md        written      written as a doc  [notes]", "ROADMAP.md    written      the project asked for it")
	if !p.exists("DOC.md") || !p.exists("ROADMAP.md") {
		t.Errorf("a doc that pmo writes is gone: %v", p.docFiles())
	}
	if st := p.git("status", "--porcelain", "--", ":!project.pmo"); st != "" {
		t.Errorf("a pattern changed a file besides the store:\n%s", st)
	}
}

// Each pattern that a side adds or takes out is applied in a merge, as a link is.
func TestLeavePatternsMergeAcrossBranches(t *testing.T) {
	t.Parallel()
	m := roadFixture(t, true)
	m.pmoOK("docs", "--leave", "CLAUDE.md")
	m.commit("leave CLAUDE.md")
	m.git("checkout", "-q", "-b", "other")
	m.pmoOK("docs", "--leave", "skills/*/SKILL.md")
	m.commit("leave the skills")
	m.git("checkout", "-q", m.main)
	m.pmoOK("docs", "--leave", "eval/tasks/**")
	m.commit("leave the tasks")
	m.mergeOther()
	want := "pmo 2\n\nleave: CLAUDE.md\n\nleave: eval/tasks/**\n\nleave: skills/*/SKILL.md\n\n== "
	if got := m.storeText(); !strings.HasPrefix(got, want) {
		t.Errorf("both added:\n%s", got)
	}
	m.git("checkout", "-q", "other")
	m.git("merge", "-q", "--no-edit", m.main)
	m.pmoOK("docs", "--no-leave", "CLAUDE.md")
	m.commit("list CLAUDE.md again")
	m.git("checkout", "-q", m.main)
	m.pmoOK("docs", "--leave", "/NOTES.md")
	m.commit("leave NOTES.md")
	m.mergeOther()
	want = "pmo 2\n\nleave: /NOTES.md\n\nleave: eval/tasks/**\n\nleave: skills/*/SKILL.md\n\n== "
	if got := m.storeText(); !strings.HasPrefix(got, want) {
		t.Errorf("one side took one out:\n%s", got)
	}
	if got := m.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}
