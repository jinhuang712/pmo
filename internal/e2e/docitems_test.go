package e2e

import (
	"strings"
	"testing"
)

// docFixture is a doc item with three sections, made by import.
func docFixture(t *testing.T) *project {
	p := newProject(t)
	p.write("GUIDE.md", "# Guide\n\nIntro text.\n\n## One\nFirst section, said twice: said twice.\nUnique line here.\n\n## Two\nSecond section.\n\n## Three\nThird section.\n")
	p.pmoOK("import", "GUIDE.md")
	return p
}

func TestEditReplacesOneOccurrence(t *testing.T) {
	t.Parallel()
	p := docFixture(t)
	before := p.storeText()
	if out := p.pmoOK("edit", "guide-one", "--old", "Unique line here.", "--new", "A changed line."); out != "guide-one  One\n" {
		t.Fatalf("edit printed %q", out)
	}
	removed, added := changedLines(before, p.storeText())
	if len(removed) != 1 || len(added) != 1 || removed[0] != "Unique line here." || added[0] != "A changed line." {
		t.Errorf("the store must change only inside the body: removed %q added %q", removed, added)
	}
	if doc := p.read("GUIDE.md"); !strings.Contains(doc, "A changed line.") || strings.Contains(doc, "Unique line here.") {
		t.Errorf("the doc on disk must follow:\n%s", doc)
	}
	p.pmoOK("render", "--check")
	// zero occurrences and two occurrences both fail, and change nothing
	stored := p.storeText()
	for _, c := range []struct{ old, want string }{{"no such text", "is not in the body"}, {"said twice", "2 times"}} {
		r := p.pmo("edit", "guide-one", "--old", c.old, "--new", "x")
		if r.code != 1 || !strings.Contains(r.err, c.want) || p.storeText() != stored {
			t.Errorf("--old %q: exit %d %q", c.old, r.code, r.err)
		}
	}
	if r := p.pmo("edit", "guide-one", "--old", "nXYZ", "--new", "x"); r.code != 1 || strings.Contains(r.err, "follows the body") {
		t.Errorf("a single matching character should not locate the mismatch: %+v", r)
	}
	checkEditMisses(t, p)
	// text from stdin, for either flag but not both; an empty --new deletes
	if r := p.pmoIn("Second section.", "edit", "guide-two", "--old", "-", "--new", "Second, rewritten."); r.code != 0 {
		t.Errorf("--old -: %d %s", r.code, r.err)
	}
	if r := p.pmoIn("Third section, longer.\nWith two lines.\n", "edit", "guide-three", "--old", "Third section.", "--new", "-"); r.code != 0 {
		t.Errorf("--new -: %d %s", r.code, r.err)
	}
	if doc := p.read("GUIDE.md"); !strings.Contains(doc, "Second, rewritten.") || !strings.Contains(doc, "Third section, longer.\nWith two lines.") {
		t.Errorf("doc:\n%s", doc)
	}
	p.pmoOK("edit", "guide-two", "--old", ", rewritten.", "--new", "")
	if !strings.Contains(p.read("GUIDE.md"), "\nSecond\n") {
		t.Errorf("an empty --new deletes the text:\n%s", p.read("GUIDE.md"))
	}
	for _, args := range [][]string{
		{"edit", "guide-one", "--old", "-", "--new", "-"},
		{"edit", "guide-one", "--new", "x"},
		{"edit", "guide-one", "--old", "x"},
		{"edit"},
	} {
		if r := p.pmoIn("x", args...); r.code != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.code)
		}
	}
}

func TestEditChecksReferencesInTheNewTextOnly(t *testing.T) {
	t.Parallel()
	p := docFixture(t)
	p.add("feature", "Push back")
	// an unknown reference that is already in the body, from an import, does not stop an edit elsewhere in it
	p.write("REF.md", "# Ref\n\nHas [[unknown-one]] here. Edit target.\n")
	p.pmoOK("import", "REF.md")
	p.pmoOK("edit", "ref", "--old", "Edit target.", "--new", "Edited.")
	if r := p.pmo("edit", "guide-one", "--old", "Unique line here.", "--new", "See [[push]] and [[zzzzzz]]."); r.code != 1 || !strings.Contains(r.err, "zzzzzz") {
		t.Errorf("an unknown reference in the new text is refused: exit %d %q", r.code, r.err)
	}
	p.pmoOK("edit", "guide-one", "--old", "Unique line here.", "--new", "See [[push]] and `[[zzzzzz]]`.")
	if stored := p.storeText(); !strings.Contains(stored, "See [[push-back]] and `[[zzzzzz]]`.") {
		t.Errorf("a reference in the new text is stored with the full ID:\n%s", stored)
	}
}

func TestReorderAndRenameSectionsFollowInTheDoc(t *testing.T) {
	t.Parallel()
	p := docFixture(t)
	before := p.storeText()
	p.pmoOK("move", "guide-three", "--before", "guide-one")
	removed, added := changedLines(before, p.storeText())
	if len(removed) != 1 || len(added) != 1 || !strings.HasPrefix(removed[0], "rank: ") || !strings.HasPrefix(added[0], "rank: ") {
		t.Errorf("a move changes the rank of the moved item only: removed %q added %q", removed, added)
	}
	titles, _ := outline(p.read("GUIDE.md"))
	if strings.Join(titles, "|") != "Guide|Three|One|Two" {
		t.Errorf("headings after the move: %v", titles)
	}
	before = p.storeText()
	p.pmoOK("set", "guide-one", "title=First, renamed **bold**")
	removed, added = changedLines(before, p.storeText())
	if len(removed) != 1 || len(added) != 1 || removed[0] != "title: One" || added[0] != "title: First, renamed **bold**" {
		t.Errorf("a rename changes one line: removed %q added %q", removed, added)
	}
	if doc := p.read("GUIDE.md"); !strings.Contains(doc, "<a id=\"guide-one\"></a>\n## First, renamed **bold**") {
		t.Errorf("the title is written as it is:\n%s", doc)
	}
	p.pmoOK("render", "--check")
}

func TestStatuslessKindsTakeNoStatus(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, c := range [][]string{
		{"add", "doc", "A doc", "--path", "a.md", "--status", "agreed"},
		{"add", "module", "A module", "--path", "mod", "--status", "agreed"},
	} {
		r := p.pmo(c...)
		if r.code != 1 || !strings.Contains(r.err, "takes no status") {
			t.Errorf("%v: exit %d %q", c, r.code, r.err)
		}
	}
	if out := p.pmoOK("add", "doc", "A doc", "--path", "a.md"); out != "a-doc  -  A doc\n" {
		t.Errorf("add printed %q", out)
	}
	p.pmoOK("add", "section", "A section", "--in", "a-doc")
	p.add("feature", "A feature")
	if out := p.pmoOK("list"); !strings.Contains(out, "a-doc  1  -  -  doc  A doc") || !strings.Contains(out, "a-feature  1  idea  -  feature  A feature") {
		t.Errorf("list prints - for no status:\n%s", out)
	}
	if out := p.pmoOK("show", "a-doc"); strings.Contains(out, "status:") || !strings.Contains(out, "path:     a.md") {
		t.Errorf("show:\n%s", out)
	}
	if out := p.pmoOK("tree"); !strings.Contains(out, "1 A doc  [a-doc]\n  1.1 A section") || !strings.Contains(out, "💭 1 A feature") {
		t.Errorf("tree prints no mark for a kind without status:\n%s", out)
	}
	if r := p.pmo("set", "a-doc", "status=agreed"); r.code != 1 {
		t.Errorf("set status on a doc: exit %d", r.code)
	}
	// a doc needs a path, and a feature takes none
	if r := p.pmo("add", "doc", "No path"); r.code != 1 || !strings.Contains(r.err, "path is required") {
		t.Errorf("a doc without a path: exit %d %q", r.code, r.err)
	}
	if r := p.pmo("add", "feature", "With path", "--path", "x.md"); r.code != 1 || !strings.Contains(r.err, "takes no path") {
		t.Errorf("a feature with a path: exit %d %q", r.code, r.err)
	}
	// a section sits under a doc or a section only
	if r := p.pmo("add", "section", "Loose"); r.code != 1 || !strings.Contains(r.err, "section may sit") {
		t.Errorf("a section at the root: exit %d %q", r.code, r.err)
	}
}

func TestGitMergeOfTwoEditsInOneDoc(t *testing.T) {
	t.Parallel()
	p := docFixture(t)
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "base")
	main := strings.TrimSpace(p.git("branch", "--show-current"))

	p.git("checkout", "-q", "-b", "other")
	p.pmoOK("edit", "guide-one", "--old", "Unique line here.", "--new", "Changed on the other branch.")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "other")

	p.git("checkout", "-q", main)
	p.pmoOK("edit", "guide-three", "--old", "Third section.", "--new", "Third section, changed on main.")
	p.pmoInOK("A new section on main.", "add", "section", "Four", "--id", "guide-four", "--in", "guide", "--body", "-")
	p.git("add", "-A")
	p.git("commit", "-q", "-m", "main")

	if r := run(p.dir, "", "git", "merge", "--no-edit", "other"); r.code != 0 {
		t.Fatalf("git merge: exit %d\n%s%s", r.code, r.out, r.err)
	}
	if unmerged := p.git("ls-files", "-u"); unmerged != "" {
		t.Fatalf("unmerged files:\n%s", unmerged)
	}
	stored := p.storeText()
	for _, want := range []string{"Changed on the other branch.", "Third section, changed on main.", "A new section on main.", "== guide-four\n"} {
		if !strings.Contains(stored, want) {
			t.Errorf("the merged store lacks %q", want)
		}
	}
	doc := p.read("GUIDE.md")
	for _, want := range []string{"Changed on the other branch.", "Third section, changed on main.", "<a id=\"guide-four\"></a>\n## Four"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the merged doc lacks %q:\n%s", want, doc)
		}
	}
	p.pmoOK("render")
	p.pmoOK("render", "--check")
	if got := p.pmoOK("check"); got != "" {
		t.Errorf("check: %q", got)
	}
}

func TestEditReadsAtFile(t *testing.T) {
	t.Parallel()
	p := docFixture(t)
	p.write("old.txt", "Unique line here.\r\n")
	p.write("new.txt", "Line A.\nLine B.\n")
	p.pmoOK("edit", "guide-one", "--old", "@old.txt", "--new", "@new.txt")
	doc := p.read("GUIDE.md")
	if !strings.Contains(doc, "Line A.\nLine B.") || strings.Contains(doc, "Unique line here.") {
		t.Errorf("doc after @file edit:\n%s", doc)
	}
	p.pmoOK("render", "--check")

	p.write("batch.txt", "Second, from batch.\n")
	p.pmoInOK("edit guide-two --old 'Second section.' --new @batch.txt\n", "batch")
	if doc := p.read("GUIDE.md"); !strings.Contains(doc, "Second, from batch.") || strings.Contains(doc, "@batch.txt") {
		t.Errorf("doc after batch @file edit:\n%s", doc)
	}

	stored := p.storeText()
	if r := p.pmo("edit", "guide-three", "--old", "Third section.", "--new", "@missing.txt"); r.code != 1 || !strings.Contains(r.err, "missing.txt") || p.storeText() != stored {
		t.Errorf("missing @file: exit %d %q", r.code, r.err)
	}

	p.write("empty.txt", "")
	if r := p.pmo("edit", "guide-three", "--old", "@empty.txt", "--new", "x"); r.code != 2 || p.storeText() != stored {
		t.Errorf("empty --old @file: exit %d %q", r.code, r.err)
	}

	p.pmoOK("edit", "guide-three", "--old", "Third section.", "--new", "@empty.txt")
	if doc := p.read("GUIDE.md"); strings.Contains(doc, "Third section.") {
		t.Errorf("doc after deleting with empty @file:\n%s", doc)
	}
}

// A miss of edit names the item that holds the text, and a heading that a doc wrote before it.
func checkEditMisses(t *testing.T, p *project) {
	t.Helper()
	for _, c := range []struct{ id, old, want string }{
		{"guide-one", "First sample", "follows the body up to"},
		{"guide-one", "Second section.", "not in the body of guide-one: the body of guide-two holds it"},
		{"guide-two", "<a id=\"guide-two\"></a>\n## Two\nSecond section.", `it starts with the heading "## Two", which is the title of a section and no part of its body`},
		{"guide-two", "## Two\nSecond section.", "without the heading, the body of guide-two holds it"},
	} {
		if r := p.pmo("edit", c.id, "--old", c.old, "--new", "x"); r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("--old %q: exit %d %q", c.old, r.code, r.err)
		}
	}
}
