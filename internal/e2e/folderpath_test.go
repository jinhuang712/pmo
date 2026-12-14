package e2e

import (
	"strings"
	"testing"
)

// A batch that would write one doc at a path that another doc needs as a folder is refused, as a preview and as a
// real run, before anything is saved: no item, no file, and the next write still works.
func TestABatchThatNeedsADocAsAFolderSavesNothing(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "First") // the lock file is made by the first write
	lines := "add doc Guides --path Guides.md\nadd doc Index --path Guides.md/index.md\n"
	const why = "path Guides.md/index.md needs Guides.md to be a folder, where guides is written as a file"
	for _, args := range [][]string{{"batch", "--dry-run"}, {"batch"}} {
		before := p.disk()
		r := p.pmoIn(lines, args...)
		if r.code == 0 || !strings.Contains(r.err, why) {
			t.Fatalf("%v: exit %d\n%s", args, r.code, r.err)
		}
		if changed := p.changedSince(before); len(changed) > 0 {
			t.Fatalf("%v: a refused batch changed %v", args, changed)
		}
	}
	p.pmoOK("add", "feature", "Later")
	if got := p.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}

// A doc whose path needs a file that a person wrote to be a folder is refused before it is saved, with the reason.
func TestADocUnderAHandWrittenFileIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "feature", "First")
	p.write("Guides.md", "# mine\n")
	before := p.disk()
	r := p.pmo("add", "doc", "Index", "--path", "Guides.md/index.md")
	if r.code == 0 || !strings.Contains(r.err, "path Guides.md/index.md needs Guides.md to be a folder, and it is a file") {
		t.Fatalf("exit %d\n%s", r.code, r.err)
	}
	if changed := p.changedSince(before); len(changed) > 0 {
		t.Fatalf("a refused add changed %v", changed)
	}
}

// A doc does not move into a folder at the path of its own file, nor onto the folder that holds its file, in one step:
// the refusal, as a preview and as a real run, changes nothing and names the way on, and the way it names works.
func TestAMoveIntoTheDocsOwnPathNamesTheWayOn(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add doc "Guides" --id guides --path Guides.md
add doc "Nested" --id nested --path Nested.md/index.md
add doc "Other" --id other --path Other.md
`, "batch")
	p.writeEvidence("Plain.d/keep.txt") // a folder of the person
	for _, c := range []struct{ id, path, why string }{
		{"guides", "Guides.md/index.md", "guides: Guides.md is the file of this doc now, and path Guides.md/index.md needs a folder there; use Guides/index.md, or move the doc to an unused path first and then to Guides.md/index.md"},
		{"nested", "Nested.md", "nested: Nested.md is the folder of the file of this doc now, and a doc is a file; move the doc to an unused path first and then to Nested.md"},
		{"other", "Plain.d", "other: Plain.d is a folder, and a doc is a file; give the doc another path"},
	} {
		for _, dry := range []bool{true, false} {
			args := []string{"set", c.id, "path=" + c.path}
			if dry {
				args = append(args, "--dry-run")
			}
			before := p.disk()
			if r := p.pmo(args...); r.code == 0 || !strings.Contains(r.err, "refused: "+c.why) {
				t.Errorf("%v: exit %d\n%s", args, r.code, r.err)
			}
			if changed := p.changedSince(before); len(changed) > 0 {
				t.Errorf("%v: a refused move changed %v", args, changed)
			}
		}
	}
	p.pmoOK("set", "guides", "path=Guides/index.md")
	p.pmoOK("set", "nested", "path=tmp/nested.md")
	p.pmoOK("set", "nested", "path=Nested.md")
	if got := p.pmoOK("check"); got != "" {
		t.Errorf("check after the ways on: %q", got)
	}
}
