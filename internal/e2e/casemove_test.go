package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ignoresCase reports whether the filesystem of a folder takes two spellings of a name for one file, as macOS does.
func ignoresCase(t *testing.T, dir string) bool {
	t.Helper()
	probe := filepath.Join(dir, "case-probe")
	if err := os.WriteFile(probe, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Remove(probe) }()
	_, err := os.Stat(filepath.Join(dir, "CASE-PROBE"))
	return err == nil
}

// docNames lists the entries of a folder that name the doc, in any case, as the folder spells them.
func docNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.EqualFold(e.Name(), "manual.md") {
			out = append(out, e.Name())
		}
	}
	return out
}

// A doc whose path changes only in case is on disk under its new spelling afterwards, with its content, whether the
// filesystem tells the two spellings apart or not: the cleanup of the old path never removes the doc itself.
func TestACaseOnlyMoveKeepsTheDoc(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "doc", "Manual", "--id", "manual", "--path", "manual.md")
	p.pmoIn("The text of the manual.\n", "add", "section", "Intro", "--in", "manual", "--body", "-")
	p.commitAt(1_765_000_000)
	p.pmoOK("set", "manual", "path=MANUAL.md")
	p.commitAt(1_765_000_100)
	if got := docNames(t, p.dir); !slices.Equal(got, []string{"MANUAL.md"}) {
		t.Fatalf("on disk after the move: %v", got)
	}
	if !strings.Contains(p.read("MANUAL.md"), "The text of the manual.") {
		t.Errorf("the doc lost its text:\n%s", p.read("MANUAL.md"))
	}
	if r := p.pmo("render", "--check"); r.code != 0 {
		t.Errorf("render --check after the move: exit %d\n%s", r.code, r.out)
	}
	p.checkOldSpelling()
}

// checkOldSpelling brings back from git a store whose doc has its old spelling, while the file on disk has the new one,
// as a checkout or a merge can. Where the filesystem ignores case, check says the doc is out of date and render gives
// the file the spelling of the store; elsewhere the old spelling is missing and render writes it, removing the other.
func (p *project) checkOldSpelling() {
	p.t.Helper()
	folded := ignoresCase(p.t, p.dir)
	p.git("checkout", "HEAD~1", "--", "project.pmo")
	want := "manual.md  out-of-date"
	if !folded {
		want = "manual.md  missing"
	}
	if r := p.pmo("render", "--check"); r.code != 4 || !strings.Contains(r.out, want) {
		p.t.Errorf("render --check with the old spelling (folded %v): exit %d\n%s\nwant %q", folded, r.code, r.out, want)
	}
	p.pmoOK("render")
	if got := docNames(p.t, p.dir); !slices.Equal(got, []string{"manual.md"}) {
		p.t.Errorf("on disk after render (folded %v): %v", folded, got)
	}
	if !strings.Contains(p.read("manual.md"), "The text of the manual.") {
		p.t.Errorf("the doc lost its text:\n%s", p.read("manual.md"))
	}
}
