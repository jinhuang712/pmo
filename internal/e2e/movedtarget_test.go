package e2e

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// sameNameProject has notes.md in old/ and in new/, with different content, and a doc in old/ whose section links to
// notes.md: the link reaches the notes in old/.
func sameNameProject(t *testing.T) *project {
	t.Helper()
	p := newProject(t)
	for _, dir := range []string{"old", "new"} {
		if err := os.MkdirAll(filepath.Join(p.dir, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	p.write("old/notes.md", "THE NOTES OF OLD\n")
	p.write("new/notes.md", "UNRELATED NOTES OF NEW\n")
	p.pmoInOK(`
add doc "Manual" --id manual --path old/Manual.md
add doc "Guide" --id guide --path new/Guide.md
`, "batch")
	p.pmoIn("See [details](notes.md).\n", "add", "section", "Intro", "--id", "intro", "--in", "manual", "--body", "-")
	return p
}

// detailsLink is the link of the section of sameNameProject, as a generated doc writes it.
var detailsLink = regexp.MustCompile(`\[details\]\(([^)#]+)\)`)

// linkedContent opens the file that the details link reaches in a generated doc, by the path written in the doc alone,
// as a reader of the doc would.
func (p *project) linkedContent(doc string) string {
	p.t.Helper()
	m := detailsLink.FindStringSubmatch(p.read(doc))
	if m == nil {
		p.t.Fatalf("%s has no details link:\n%s", doc, p.read(doc))
	}
	return p.read(path.Join(path.Dir(doc), m[1]))
}

// A doc that moves to a folder that holds another file of the same name keeps its link on the file it reached: the
// link is written again and the write says so, though the old address would still open a file.
func TestAMovedDocKeepsItsLinkOffAFileOfTheSameName(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	r := p.pmo("set", "manual", "path=new/Manual.md")
	if want := "kept link in intro: notes.md is now ../old/notes.md\n"; r.code != 0 || !strings.HasSuffix(r.out, want) {
		t.Errorf("set path: exit %d\n%s\nwant it to end with %q", r.code, r.out, want)
	}
	if got := p.linkedContent("new/Manual.md"); got != "THE NOTES OF OLD\n" {
		t.Errorf("the link opens %q", got)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("check after the move: %+v", r)
	}
	p.pmoOK("render")
	if got := p.linkedContent("new/Manual.md"); got != "THE NOTES OF OLD\n" {
		t.Errorf("a second render changed the link: %q", got)
	}
}

// A section moved into a doc in a folder with another file of the same name keeps its link on the file it reached.
func TestAMovedSectionKeepsItsLinkOffAFileOfTheSameName(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	r := p.pmo("move", "intro", "--in", "guide")
	if want := "kept link in intro: notes.md is now ../old/notes.md\n"; r.code != 0 || !strings.HasSuffix(r.out, want) {
		t.Errorf("move: exit %d\n%s\nwant it to end with %q", r.code, r.out, want)
	}
	if got := p.linkedContent("new/Guide.md"); got != "THE NOTES OF OLD\n" {
		t.Errorf("the link opens %q", got)
	}
}

// A link written on purpose to the other file stays as written: a later write that moves nothing leaves it, and a
// move of the doc keeps it on the file it reaches, as any link.
func TestADeliberateRetargetStays(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	p.pmoOK("set", "manual", "path=new/Manual.md")
	p.pmoOK("edit", "intro", "--old", "../old/notes.md", "--new", "notes.md")
	if got := p.linkedContent("new/Manual.md"); got != "UNRELATED NOTES OF NEW\n" {
		t.Fatalf("the retarget opens %q", got)
	}
	r := p.pmo("set", "manual", "title=Handbook")
	if r.code != 0 || strings.Contains(r.out, "kept link") {
		t.Errorf("a write that moves nothing touched the link: %+v", r)
	}
	if got := p.linkedContent("new/Manual.md"); got != "UNRELATED NOTES OF NEW\n" {
		t.Errorf("the retarget was undone: %q", got)
	}
	r = p.pmo("set", "manual", "path=old/Manual.md")
	if want := "kept link in intro: notes.md is now ../new/notes.md\n"; r.code != 0 || !strings.HasSuffix(r.out, want) {
		t.Errorf("move back: exit %d\n%s\nwant it to end with %q", r.code, r.out, want)
	}
	if got := p.linkedContent("old/Manual.md"); got != "UNRELATED NOTES OF NEW\n" {
		t.Errorf("after the move back the link opens %q", got)
	}
}

func TestAMoveKeepsAnExplicitLinkEditInTheSameBatch(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	for _, file := range []string{"old/other.md", "new/other.md", "old/stay.md", "new/stay.md"} {
		p.write(file, file+"\n")
	}
	p.pmoIn("See [details](notes.md), [stay](stay.md) and `[example](other.md)`.\n", "set", "intro", "--body", "-")
	r := p.pmoIn("set manual path=new/Manual.md\nedit intro --old notes.md --new other.md\n", "batch")
	want := "kept link in intro: stay.md is now ../old/stay.md"
	if r.code != 0 || !strings.Contains(r.out, want) || strings.Contains(r.out, "other.md is now") {
		t.Errorf("batch: %+v", r)
	}
	if got := p.linkedContent("new/Manual.md"); got != "new/other.md\n" {
		t.Errorf("the edited link opens %q", got)
	}
	if doc := p.read("new/Manual.md"); !strings.Contains(doc, "[stay](../old/stay.md)") {
		t.Errorf("the unchanged link moved with the body:\n%s", doc)
	}
}

func TestAMoveDistinguishesAnEditThatReusesAnotherLinkAddress(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	p.write("old/other.md", "old target\n")
	p.write("new/other.md", "new target\n")
	p.pmoInOK("See [details](notes.md) and [earlier](other.md).\n", "set", "intro", "--body", "-")
	p.pmoInOK("edit intro --old notes.md --new other.md\nset manual path=new/Manual.md\n", "batch")
	p.pmoOK("render")
	if got := p.linkedContent("new/Manual.md"); got != "new target\n" {
		t.Fatalf("edited address opens %q", got)
	}
	wantAll(t, p.read("new/Manual.md"), "[details](other.md)", "[earlier](../old/other.md)")
}

func TestAMovedDocKeepsTheFileOfALinkWithAMissingHeading(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	p.write("new/notes.md", "# Top\nUNRELATED NOTES OF NEW\n")
	p.pmoIn("See [details](notes.md?view=full#top).\n", "set", "intro", "--body", "-")
	const reminder = "the body links to a heading or anchor that is missing (1)"
	if before := p.reminders(); !strings.Contains(before, reminder) {
		t.Fatalf("check before move:\n%s", before)
	}
	r := p.pmo("set", "manual", "path=new/Manual.md", "--json")
	want := `"kept_links":[{"id":"intro","was":"notes.md?view=full#top","now":"../old/notes.md?view=full#top"}]`
	if r.code != 0 || !strings.Contains(r.out, want) || strings.Contains(r.out, "broken_links") {
		t.Errorf("set path: %+v", r)
	}
	p.pmoOK("render")
	if doc := p.read("new/Manual.md"); !strings.Contains(doc, "[details](../old/notes.md?view=full#top)") {
		t.Errorf("the link abandoned the file it reached before:\n%s", doc)
	}
	if after := p.reminders(); !strings.Contains(after, reminder) {
		t.Errorf("check after move:\n%s", after)
	}
}

func TestALinkWithAMissingHeadingFollowsItsGeneratedFile(t *testing.T) {
	t.Parallel()
	p := sameNameProject(t)
	p.pmoIn("See [manual][entry].\n\n[entry]: ../old/Manual.md#missing\n", "add", "section", "Links", "--id", "links", "--in", "guide", "--body", "-")
	p.pmoIn("See [manual](Manual.md#missing).\n", "set", "intro", "--body", "-")
	r := p.pmo("set", "manual", "path=new/Handbook.md")
	want := "kept link in links: ../old/Manual.md#missing is now Handbook.md#missing"
	if r.code != 0 || !strings.Contains(r.out, want) || strings.Contains(r.out, "broken link") {
		t.Errorf("set path: %+v", r)
	}
	if doc := p.read("new/Guide.md"); !strings.Contains(doc, "[entry]: Handbook.md#missing") {
		t.Errorf("the link did not follow the moved file:\n%s", doc)
	}
	if doc := p.read("new/Handbook.md"); !strings.Contains(doc, "[manual](Handbook.md#missing)") {
		t.Errorf("the link no longer names the file it reaches:\n%s", doc)
	}
}

// A reference link moves with its doc as an inline one does: its definition keeps reaching the file of the old folder,
// with its title, and a definition whose file is gone is called broken.
func TestAMovedDocKeepsItsReferenceLinks(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	for _, f := range []string{"old/notes.md", "new/notes.md", "old/gone.md"} {
		p.writeEvidence(f)
	}
	p.pmoOK("add", "doc", "Manual", "--id", "manual", "--path", "old/Manual.md")
	p.pmoIn("See [the notes][r] and [gone][g].[^1]\n\n[r]: notes.md\n[g]: gone.md \"a title\"\n[^1]: Note.\n", "add", "section", "Intro", "--id", "intro", "--in", "manual", "--body", "-")
	p.pmoOK("set", "manual", "path=new/Manual.md")
	doc := p.read("new/Manual.md")
	for _, want := range []string{"[r]: ../old/notes.md\n", "[g]: ../old/gone.md \"a title\"\n", "[^1]: Note.\n"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the moved doc lacks %q:\n%s", want, doc)
		}
	}
	p.remove("old/gone.md")
	if out := p.reminders(); !strings.Contains(out, "the body links to a file that is missing (1): intro") {
		t.Errorf("check:\n%s", out)
	}
}

// A link to one of two equal headings follows its section to another doc, and the heading left behind, which takes
// the other's number, keeps its own link: neither link reaches the other section afterwards.
func TestLinksToEqualHeadingsFollowTheirSections(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add doc "Changelog" --id changelog --path CHANGELOG.md
add section "0.2.0" --id v020 --in changelog
add section "Added" --id v020-added --in v020
add section "0.1.0" --id v010 --in changelog
add section "Added" --id v010-added --in v010
add doc "Other" --id other --path sub/Other.md
add doc "Notes" --id notes --path NOTES.md
`, "batch")
	p.pmoIn("See [first](CHANGELOG.md#added) and [second](CHANGELOG.md#added-1).\n", "add", "section", "Links", "--id", "links", "--in", "notes", "--body", "-")
	p.pmoOK("move", "v020-added", "--in", "other")
	notes := p.read("NOTES.md")
	for _, want := range []string{"[first](sub/Other.md#added)", "[second](CHANGELOG.md#added)"} {
		if !strings.Contains(notes, want) {
			t.Errorf("NOTES.md lacks %s:\n%s", want, notes)
		}
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("check: %+v", r)
	}
}

// A link to one of two equal headings in the body of a section follows that heading when a section with the same
// title is put before it and the headings of the body are numbered anew: a heading is known by its item and its place.
func TestLinksToEqualHeadingsInABodyFollowThemOnAReorder(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "doc", "Guide", "--id", "guide", "--path", "Guide.md")
	p.pmoIn("### Added\n\nBODY-ONE\n\n### Added\n\nBODY-TWO\n", "add", "section", "Log", "--id", "log", "--in", "guide", "--body", "-")
	p.pmoIn("ITEM-ADDED\n", "add", "section", "Added", "--id", "item-added", "--in", "guide", "--body", "-")
	p.pmoOK("add", "doc", "Home", "--id", "home", "--path", "Home.md")
	p.pmoIn("[one](Guide.md#added) [two](Guide.md#added-1) [three](Guide.md#added-2)\n", "add", "section", "Links", "--id", "links", "--in", "home", "--body", "-")
	p.pmoOK("order", "item-added", "log")
	if home := p.read("Home.md"); !strings.Contains(home, "[one](Guide.md#added-1) [two](Guide.md#added-2) [three](Guide.md#added)") {
		t.Errorf("Home.md after the reorder:\n%s", home)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("check: %+v", r)
	}
}

// An edit that puts an equal heading before a linked one keeps each link on its own heading, known by its text and
// what stands under it; an edit that removes a linked heading, while an equal one takes its anchor, says that the link
// reaches another heading now, in text and in JSON; and an edit of the text under a heading changes no link.
func TestAnEditOfEqualHeadingsKeepsOrLosesEachLinkAloud(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "doc", "Guide", "--id", "guide", "--path", "Guide.md")
	p.pmoIn("### Added\n\nBODY-ONE\n\n### Added\n\nBODY-TWO\n", "add", "section", "Log", "--id", "log", "--in", "guide", "--body", "-")
	p.pmoOK("add", "doc", "Home", "--id", "home", "--path", "Home.md")
	p.pmoIn("[one](Guide.md#added) [two](Guide.md#added-1)\n", "add", "section", "Links", "--id", "links", "--in", "home", "--body", "-")
	p.pmoOK("edit", "log", "--old", "BODY-ONE", "--new", "BODY-ONE, edited")
	if home := p.read("Home.md"); !strings.Contains(home, "[one](Guide.md#added) [two](Guide.md#added-1)") {
		t.Errorf("an edit under a heading moved a link:\n%s", home)
	}
	p.pmoOK("edit", "log", "--old", "### Added\n\nBODY-ONE, edited", "--new", "### Added\n\nBODY-ZERO\n\n### Added\n\nBODY-ONE, edited")
	if home := p.read("Home.md"); !strings.Contains(home, "[one](Guide.md#added-1) [two](Guide.md#added-2)") {
		t.Errorf("after an equal heading was put first:\n%s", home)
	}
	r := p.pmo("edit", "log", "--old", "### Added\n\nBODY-ONE, edited\n\n", "--new", "", "--json")
	if r.code != 0 || !strings.Contains(r.out, `"lost_links":[{"id":"links","link":"Guide.md#added-1"}]`) {
		t.Errorf("removing a linked heading: exit %d\n%s", r.code, r.out)
	}
}

// Two equal headings with the same text under them are told apart by their order when an edit puts a third before
// them, and a heading that an edit changes and moves at once is gone: its link is said as lost, not kept on another.
func TestEqualHeadingsWithEqualTextAreToldApartByOrder(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "doc", "Guide", "--id", "guide", "--path", "Guide.md")
	p.pmoIn("### Added\n\nSAME\n\n### Added\n\nSAME\n", "add", "section", "Log", "--id", "log", "--in", "guide", "--body", "-")
	p.pmoOK("add", "doc", "Home", "--id", "home", "--path", "Home.md")
	p.pmoIn("[one](Guide.md#added) [two](Guide.md#added-1)\n", "add", "section", "Links", "--id", "links", "--in", "home", "--body", "-")
	p.pmoOK("edit", "log", "--old", "### Added\n\nSAME\n\n### Added", "--new", "### Added\n\nZERO\n\n### Added\n\nSAME\n\n### Added")
	if home := p.read("Home.md"); !strings.Contains(home, "[one](Guide.md#added-1) [two](Guide.md#added-2)") {
		t.Errorf("after an equal heading was put first:\n%s", home)
	}
	p.pmoOK("edit", "links", "--old", "[one]", "--new", "[zero](Guide.md#added) [one]")
	r := p.pmo("edit", "log", "--old", "### Added\n\nZERO\n\n### Added\n\nSAME\n\n### Added\n\nSAME",
		"--new", "### Added\n\nSAME\n\n### Added\n\nSAME\n\n### Added\n\nZERO, changed")
	if r.code != 0 || !strings.Contains(r.out, "lost link in links: Guide.md#added reaches another heading now, since its own is gone") {
		t.Errorf("a heading changed and moved past the others: exit %d\n%s", r.code, r.out)
	}
	if home := p.read("Home.md"); !strings.Contains(home, "[zero](Guide.md#added) [one](Guide.md#added) [two](Guide.md#added-1)") {
		t.Errorf("after a heading changed and moved past the others:\n%s", home)
	}
}

// An edit that swaps two equal headings, with the text under each kept, keeps each link on its own heading.
func TestAnEditThatSwapsEqualHeadingsKeepsEachLink(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoOK("add", "doc", "Guide", "--id", "guide", "--path", "Guide.md")
	p.pmoIn("### Added\n\nBODY-ONE\n\n### Added\n\nBODY-TWO\n", "add", "section", "Log", "--id", "log", "--in", "guide", "--body", "-")
	p.pmoOK("add", "doc", "Home", "--id", "home", "--path", "Home.md")
	p.pmoIn("[one](Guide.md#added) [two](Guide.md#added-1)\n", "add", "section", "Links", "--id", "links", "--in", "home", "--body", "-")
	r := p.pmo("edit", "log", "--old", "BODY-ONE\n\n### Added\n\nBODY-TWO", "--new", "BODY-TWO\n\n### Added\n\nBODY-ONE")
	if r.code != 0 || strings.Contains(r.out, "lost link") {
		t.Errorf("a swap of equal headings: exit %d\n%s", r.code, r.out)
	}
	if home := p.read("Home.md"); !strings.Contains(home, "[one](Guide.md#added-1) [two](Guide.md#added)") {
		t.Errorf("after a swap of equal headings:\n%s", home)
	}
}
