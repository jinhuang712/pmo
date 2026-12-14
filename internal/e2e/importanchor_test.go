package e2e

import (
	"strings"
	"testing"
)

// An import of a doc whose title differs from its file name keeps a link to the heading of the title as written, since
// the rendered doc keeps that heading: the back-to-top link opens the top of the doc, and check finds nothing broken.
func TestImportKeepsALinkToTheTitleOfTheDoc(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.write("Guide.md", "# Getting Started\n\nIntro text.\n\n## Install\n\nRun it. [Back to top](#getting-started)\n")
	p.pmoOK("import", "Guide.md")
	doc := p.read("Guide.md")
	if !strings.Contains(doc, "# Getting Started\n") || !strings.Contains(doc, "[Back to top](#getting-started)") {
		t.Errorf("the generated doc:\n%s", doc)
	}
	if r := p.pmo("check"); r.code != 0 || r.err != "" {
		t.Errorf("check after the import: %+v", r)
	}
}

// A link to an anchor that the rendered doc does not hold is called broken: the ID of a doc, of a page or of a lead,
// and the title of a page or a lead, which have no heading. The ID of a section and the title of a doc are anchors.
func TestOnlyTheAnchorsADocHoldsAreWhole(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add doc "Getting Started" --id guide --path Guide.md
add section "Install" --id setup --in guide
add page "Front page" --id front --path FRONT.md
add lead "Opening words" --id opening --in guide
`, "batch")
	whole := "[top](#getting-started) [by id](#setup) [by title](#install)"
	broken := "[doc id](#guide) [lead](#opening) [lead title](#opening-words) [page](FRONT.md#front) [page title](FRONT.md#front-page)"
	p.pmoIn(whole+"\n", "add", "section", "Whole", "--id", "whole", "--in", "guide", "--body", "-")
	r := p.pmoIn(broken+"\n", "add", "section", "Broken", "--id", "broken", "--in", "guide", "--body", "-")
	for _, link := range []string{"#guide", "#opening", "#opening-words", "FRONT.md#front", "FRONT.md#front-page"} {
		if !strings.Contains(r.out, "broken link in broken: "+link+" is not found") {
			t.Errorf("not called broken: %s\n%s", link, r.out)
		}
	}
	if out := p.reminders(); strings.Contains(out, "whole") || !strings.Contains(out, "broken") {
		t.Errorf("reminders:\n%s", out)
	}
}

// A heading that repeats in a doc is numbered as GitHub numbers it: a link to the second "Added" of a changelog, written
// as #added-1, is whole, and one to a third that is not there is broken.
func TestALinkToARepeatedHeadingIsWhole(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.pmoInOK(`
add doc "Changelog" --id changelog --path CHANGELOG.md
add section "0.2.0" --id v020 --in changelog
add section "Added" --id v020-added --in v020
add section "0.1.0" --id v010 --in changelog
add section "Added" --id v010-added --in v010
add doc "Notes" --id notes --path NOTES.md
`, "batch")
	r := p.pmoIn("See [0.1.0](CHANGELOG.md#added-1), [0.2.0](CHANGELOG.md#added) and [none](CHANGELOG.md#added-2).\n",
		"add", "section", "Links", "--id", "links", "--in", "notes", "--body", "-")
	if want := "broken link in links: CHANGELOG.md#added-2 is not found\n"; r.code != 0 || !strings.HasSuffix(r.out, want) || strings.Contains(r.out, "#added-1 is") {
		t.Errorf("add: exit %d\n%s\nwant only %q", r.code, r.out, want)
	}
}
