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
